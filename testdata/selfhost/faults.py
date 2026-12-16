"""Linux x64 fault ABI. Exercise actual guards, threads, frames and exit statuses."""

import os
from pathlib import Path
import resource
import signal
import subprocess as sp
import sys
import tempfile

from reactor import build, message, spawn


SIGNALS = r"""
func wait_for_signal() -> Int uses io:
    print("ready\n")
    var i = 0
    while i >= 0:
        i = (i + 1) & 255
    return i

func main() -> Int uses io:
    return wait_for_signal() + 1
"""

BOUNDS = """
func index(i: Int) -> Int:
    var items: [3]Int = [0, 1, 2]
    {action}
    return items[1]

func main() -> Int:
    return index({argument}) + 1
"""

PANIC = """
func fail() -> Int uses io:
    core.panic("fixture stopped")
    return 0

func main() -> Int uses io:
    return fail() + 1
"""

ALLOCATION = """
func make(n: Int) -> Int uses alloc, mem:
    let data = core.make_u8(n)
    let first = data[0] as Int
    drop(data)
    return first

func main() -> Int uses alloc, mem:
    return make(536870912) + 1
"""

RECURSE = """
func descend(n: Int) -> Int:
    if n == 0:
        return 0
    return n + descend(n - 1)

"""

PRIMARY = RECURSE + """
func main() -> Int uses runtime:
    return descend(20000) + core.time_now_ms()
"""

WORKER = RECURSE + """
func job() -> Int:
    return descend(20000)

func main() -> Int uses actors, runtime:
    let _child = core.spawn("job")
    let end = core.deadline_ms(2000)
    while core.time_now_ms() < end:
        let _time = core.time_now_ms()
    return 1
"""

THREAD = RECURSE + """
func consume_stack() -> Int uses mem:
    return descend(120000)

func main() -> Int uses alloc, mem, tasks:
    let scope = core.task_scope_open(-1)
    let job = core.start_thread(scope, consume_stack())
    let code = core.join_thread(scope, job)
    return code.error + core.task_scope_close(scope)
"""

FRAME = """
func copy(seed: Int) -> Int:
    var values: [18000]Int = [""" + "0," * 17999 + """0]
    values[17999] = seed
    return values[17999]

func main() -> Int uses runtime:
    return copy(core.time_now_ms())
"""

DYNAMIC = """
extern "C":
    func getpid() -> Int

"""
LOADER = DYNAMIC + FRAME.replace("uses runtime:", "uses runtime, link:").replace(
    "    return copy(core.time_now_ms())",
    """    unsafe:
        if getpid() <= 0 || core.time_now_ms() < 0:
            return 1
    return copy(42)""")

OVERFLOW = DYNAMIC + RECURSE + """
func main() -> Int uses link, runtime:
    unsafe:
        if getpid() <= 0:
            return 1
    return descend(500000) + core.time_now_ms()
"""


def limit():
    address_space = 256 * 1024 * 1024
    resource.setrlimit(resource.RLIMIT_AS, (address_space, address_space))
    resource.setrlimit(resource.RLIMIT_CORE, (0, 0))


def trace(output, title, function, caller=True):
    rows = output.splitlines()
    assert rows and rows[0] == b"tetra: " + title, rows
    assert 1 < len(rows) <= 33 and rows[1].startswith(b"  at " + function + b" +0x"), rows
    if caller:
        assert rows[2].startswith(b"  at main +0x"), rows
    for row in rows[1:]:
        address = row.rsplit(b" +0x", 1)[1]
        assert len(address) == 16 and int(address, 16) >= 0, row


def signals(cc, root, level):
    exe = build(cc, root, SIGNALS, level, "-g")
    for sig, title in (
        (signal.SIGINT, b"interrupt"), (signal.SIGTERM, b"termination"),
        (signal.SIGABRT, b"abort"), (signal.SIGBUS, b"bus error"),
        (signal.SIGSEGV, b"invalid memory access"),
    ):
        with spawn(exe) as child:
            message(child, b"ready\n")
            child.send_signal(sig)
            out, err = child.communicate(timeout=4)
            assert child.returncode == 128 + sig and not out, (child.returncode, out, err)
            trace(err, title + b" (" + sig.name.encode() + b")", b"wait_for_signal")


def arena(cc, root, level):
    # A process-lifetime allocation needs no release list. It may grow past
    # the old static 64 MiB boundary, but not past the OS address-space cap.
    source = ALLOCATION.replace("    drop(data)\n", "")
    for option in ("--allocator=arena", "--legacy-memory-runtime"):
        for size, code in ((75497472, 1), (536870912, 2)):
            exe = build(cc, root, source.replace("536870912", str(size)), level, option)
            result = sp.run([exe], capture_output=True, timeout=5, env={}, preexec_fn=limit)
            expected = b"tetra: process heap mmap allocation failed\n" if code == 2 else b""
            assert result.returncode == code and result.stderr == expected, result
            assert not result.stdout, result


def traps(cc, root, level):
    def check(source, status, title, name, *flags):
        exe = build(cc, root, source, level, *flags)
        result = sp.run([exe], capture_output=True, timeout=5, env={}, preexec_fn=limit)
        assert result.returncode == status and not result.stdout, (source[:256], result)
        trace(result.stderr, title, name, status != 139)

    for action, argument in (("let _read = items[i]", 3), ("items[i] = 1", -1),
                             ("items[i] += 1", 3)):
        check(BOUNDS.format(action=action, argument=argument), 1, b"bounds trap", b"index")
    check(PANIC, 101, b"panic: fixture stopped", b"fail")
    check(ALLOCATION, 2, b"out of memory", b"make", "--memory-runtime-v2")
    guard = b"actor stack guard page fault"
    check(PRIMARY, 139, guard, b"descend")
    check(FRAME, 139, guard, b"copy")
    # Host libraries can legitimately need more stack than an actor.
    # Verify a large frame, then the lower guard of the enlarged mapping.
    exe = build(cc, root, LOADER, level, "-lc")
    result = sp.run([exe], capture_output=True, timeout=5, env={}, preexec_fn=limit)
    assert result.returncode == 42 and not result.stderr, result
    check(OVERFLOW, 139, guard, b"descend", "-lc")
    check(THREAD, 139, b"worker stack guard page fault", b"descend")
    if len(os.sched_getaffinity(0)) > 1:
        check(WORKER, 139, guard, b"descend")
        check(WORKER, 139, guard, b"descend", "--actor-workers=2")
    # The large literal must be a real array on an ordinary process stack.
    normal = FRAME.replace("uses runtime:", ":").replace("core.time_now_ms()", "42")
    exe = build(cc, root, normal, level)
    result = sp.run([exe], capture_output=True, timeout=5, env={})
    assert result.returncode == 42 and not result.stderr, result


if __name__ == "__main__":
    compiler, scratch = sys.argv[1:]
    with tempfile.TemporaryDirectory(dir=scratch) as temp:
        directory = Path(temp).resolve()
        for opt in ("-O0", "-O3"):
            signals(compiler, directory, opt)
            traps(compiler, directory, opt)
            arena(compiler, directory, opt)
    print("Linux faults: stack probes, threads, signals, traps and symbolized callers passed")
