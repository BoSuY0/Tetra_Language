"""Linux actor timers and descriptor waits. No host compiler or network required."""

from contextlib import ExitStack, contextmanager
import os
from pathlib import Path
import select
import signal
import subprocess as sp
import sys
import tempfile
import time


IO = r"""
func tick() -> Int
uses io, runtime:
    if core.sleep_ms(20) != 0:
        return 1
    print("turn\n")
    return 0

async func child() -> Int uses runtime:
    let _delay = core.sleep_ms(2)
    return 42

async func probe(cap: cap.io) -> Int
uses actors, io, runtime, tasks:
    let other = core.spawn("tick")
    let first = core.wait_fd({ready}, 1, core.deadline_ms(2000), cap)
    if first <= 0 || first & 1 == 0:
        return 1
    if core.wait_fd({ready}, 1, -1, cap) != 1:
        return 2
    let start = core.time_now_ms()
    if core.wait_fd({pending}, 1, core.deadline_ms(20), cap) != -110:
        return 3
    if core.time_now_ms() - start < 20:
        return 4
    if core.wait_fd({ready}, 8, -1, cap) != -22:
        return 5
    if core.wait_fd({blocking}, 1, core.deadline_ms(30), cap) != -22:
        return 6
    let closed = core.wait_fd({closed}, 1, core.deadline_ms(1000), cap)
    if closed <= 0 || closed & 16 == 0:
        return 7
    if core.wait_fd({pending}, 1, -2, cap) != -22:
        return 8
    if core.wait_fd({writer}, 4, -1, cap) != 4:
        return 9
    if core.wait_fd(-1, 1, -1, cap) != -9:
        return 10
    if core.actor_wait(other).reason != 0:
        return 11
    let scope = core.task_scope_open(-1)
    let job = core.start_async(scope, child())
    let result = await job
    if core.task_scope_close(scope) != 0:
        return 12
    match result:
    case FutureResult<Int>.ready(value):
        return value - 42
    case _:
        return 13

async func main() -> Int
uses actors, capability, io, runtime, tasks:
    unsafe:
        return await probe(core.cap_io())
"""

SIGNALS = r"""
func main() -> Int
uses io, runtime:
    print("ready\n")
    return core.sleep_ms(5000)
"""

CLOCK = """
func main() -> Int uses runtime:
    let start = core.time_now_ms()
    let after = core.deadline_ms(75)
    if core.sleep_until(after) != 0:
        return 1
    if core.time_now_ms() - start < 75 || !core.timer_ready(after):
        return 2
    return 0
"""


def build(cc, directory, source, *flags):
    path = directory / "main.t4"
    path.write_text(source)
    exe = directory / "program"
    cmd = [cc, "build", *flags, "-o", exe, path]
    result = sp.run(cmd, capture_output=True, timeout=10, env={"PATH": ""})
    assert result.returncode == 0, (flags, result)
    return exe


@contextmanager
def spawn(exe, *fds):
    with sp.Popen([exe], env={}, pass_fds=fds, stdin=sp.DEVNULL,
                  stdout=sp.PIPE, stderr=sp.PIPE) as process:
        try:
            yield process
        finally:
            if process.poll() is None:
                process.kill()
                process.wait(timeout=2)


def message(process, expected):
    assert select.select([process.stdout], [], [], 3)[0], "actor progress timeout"
    actual = process.stdout.readline()
    assert actual == expected, (actual, process.poll())


def finish(process, status=0):
    out, err = process.communicate(timeout=4)
    assert (out, err, process.returncode) == (b"", b"", status), (out, err, process.returncode)


def descriptors(cc, work, *flags):
    with ExitStack() as stack:
        def pipe(blocking=False, closed=False):
            rd, wr = os.pipe2(os.O_CLOEXEC | (0 if blocking else os.O_NONBLOCK))
            stack.callback(os.close, rd)
            if closed:
                os.close(wr)
            else:
                stack.callback(os.close, wr)
            return rd, wr

        ready, trigger = pipe()
        pending, writer = pipe()
        blocking, _ = pipe(blocking=True)
        closed, _ = pipe(closed=True)
        source = IO.format(ready=ready, pending=pending, blocking=blocking, closed=closed,
                           writer=writer)
        exe = build(cc, work, source, *flags)
        with spawn(exe, ready, pending, blocking, closed, writer) as process:
            message(process, b"turn\n")
            assert os.write(trigger, b"x") == 1
            finish(process)


def timers(cc, work):
    for flags in [[], ["--deterministic-clock"]]:
        exe = build(cc, work, CLOCK, "-O3", *flags)
        started = time.monotonic()
        with spawn(exe) as process:
            finish(process)
        if not flags:
            assert time.monotonic() - started >= 0.074


def darwin(cc, work):
    # On a Linux build host, verify the Mach-O and its actual libSystem bindings.
    sample = IO.format(ready=3, pending=4, blocking=5, closed=6, writer=7)
    exe = build(cc, work, sample, "-O3", "--target=macos-x64")
    data = exe.read_bytes()
    assert data[:8] == bytes.fromhex("cffaedfe07000001")
    assert int.from_bytes(data[12:16], "little") == 2
    cmd = ["llvm-objdump", "--macho", "--dyld-info", exe]
    report = sp.run(cmd, capture_output=True, timeout=10, check=True)
    for name in (b"_kevent", b"_kqueue", b"_fcntl", b"_close", b"_clock_gettime_nsec_np"):
        assert name in report.stdout, name


def signals(cc, work):
    exe = build(cc, work, SIGNALS, "-O3")
    for sig in (signal.SIGTERM, signal.SIGINT):
        with spawn(exe) as process:
            message(process, b"ready\n")
            info = Path(f"/proc/{process.pid}")
            assert len(list((info / "task").iterdir())) >= 2
            rows = []
            for line in (info / "maps").read_text().splitlines():
                extent, mode, *_ = line.split()
                lo, hi = (int(x, 16) for x in extent.split("-"))
                rows.append((lo, hi, mode))
            guarded = {b[1] - b[0] for a, b, c in zip(rows, rows[1:], rows[2:])
                       if a[2] == c[2] == "---p" and b[2] == "rw-p"
                       and a[1] == b[0] and b[1] == c[0]}
            assert {65536, 131072} <= guarded, guarded
            process.send_signal(sig)
            finish(process, 128 + sig)


if __name__ == "__main__":
    compiler, scratch = sys.argv[1:]
    with tempfile.TemporaryDirectory(dir=scratch) as temp:
        root = Path(temp).resolve()
        timers(compiler, root)
        for opt in ("-O0", "-O3"):
            for workers in ("1", "2"):
                descriptors(compiler, root, opt, "--actor-workers=" + workers)
        signals(compiler, root)
        darwin(compiler, root)
    print("Actor reactor: Linux timers, descriptors, stacks, signals and Darwin bindings passed")
