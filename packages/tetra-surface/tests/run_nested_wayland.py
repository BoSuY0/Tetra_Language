"""Run local test clients in an isolated nested Wayland compositor."""

import argparse
import json
import os
from pathlib import Path
import selectors
import signal
import subprocess
import time


def find_sockets(compositor, want_ipc):
    deadline = time.monotonic() + 15
    rest = b""
    wayland_prefix = b"listening on Wayland socket: "
    ipc_prefix = b"IPC listening on: "
    wayland = ipc = None
    recent = []
    with selectors.DefaultSelector() as watcher:
        watcher.register(compositor.stdout, selectors.EVENT_READ)
        while watcher.select(max(0, deadline - time.monotonic())):
            data = os.read(compositor.stdout.fileno(), 8192)
            if not data:
                break
            rest += data
            while b"\n" in rest:
                line, rest = rest.split(b"\n", 1)
                recent = (recent + [line.decode(errors="replace")])[-10:]
                if wayland_prefix in line:
                    wayland = line.split(wayland_prefix, 1)[1].decode()
                if ipc_prefix in line:
                    ipc = line.split(ipc_prefix, 1)[1].decode()
                if wayland and (ipc or not want_ipc):
                    return wayland, ipc
            if time.monotonic() >= deadline:
                break
    raise RuntimeError("the isolated compositor did not create its sockets:\n" + "\n".join(recent))


def fractional_scale(env, ipc):
    socket = Path(ipc)
    runtime = Path(env["XDG_RUNTIME_DIR"]).resolve()
    if socket.parent.resolve() != runtime or not socket.is_socket():
        raise RuntimeError("nested compositor IPC socket is outside its runtime directory")
    control = dict(env, NIRI_SOCKET=ipc)
    outputs = json.loads(subprocess.check_output(["niri", "msg", "--json", "outputs"], env=control))
    if len(outputs) != 1:
        raise RuntimeError(f"expected one nested output, got {len(outputs)}")
    subprocess.run(["niri", "msg", "output", next(iter(outputs)), "scale", "1.25"],
                   env=control, check=True, timeout=10)


def proc_kib(pid, name, field):
    for line in Path(f"/proc/{pid}/{name}").read_text().splitlines():
        if line.startswith(f"{field}:"):
            _, count, unit = line.split()
            if unit == "kB":
                return int(count)
    raise RuntimeError(f"no {field} reading for process {pid}")


def timeout(_signal, _frame):
    raise TimeoutError("hosted Wayland client timed out")


def run_rss_check(client, env, expected_samples, resize=None):
    signal.signal(signal.SIGALRM, timeout)
    signal.alarm(600 if expected_samples else 30)
    samples = []
    with subprocess.Popen([client], env=env) as proc:
        try:
            while True:
                _, status = os.waitpid(proc.pid, os.WUNTRACED)
                if not os.WIFSTOPPED(status):
                    proc.returncode = os.waitstatus_to_exitcode(status)
                    if proc.returncode:
                        raise RuntimeError(f"Wayland client exited {proc.returncode}")
                    break
                if os.WSTOPSIG(status) != signal.SIGSTOP or len(samples) > expected_samples:
                    raise RuntimeError("unexpected Wayland client stop")
                if resize is not None:
                    resize()
                    resize = None
                    proc.send_signal(signal.SIGCONT)
                    continue
                rss = proc_kib(proc.pid, "smaps_rollup", "Rss")
                peak = proc_kib(proc.pid, "status", "VmHWM")
                samples.append((rss, peak, time.monotonic()))
                print(f"Wayland sample {len(samples)}: RSS {rss} KiB, VmHWM {peak} KiB", flush=True)
                proc.send_signal(signal.SIGCONT)
        finally:
            signal.alarm(0)
            if proc.returncode is None:
                proc.kill()
    # The final stop is the Memory teardown evidence point, after the window closes.
    # It may have a smaller RSS than the samples while the window was open.
    if len(samples) not in (expected_samples, expected_samples + 1):
        raise RuntimeError(
            f"Wayland client yielded {len(samples)} samples, want {expected_samples}"
        )
    if resize is not None:
        raise RuntimeError("the Wayland client did not reach its resize point")
    if not expected_samples:
        return
    warm_rss, warm_peak, start = samples[0]
    growth = max(rss for rss, _, _ in samples[:expected_samples]) - warm_rss
    peak_growth = max(peak for _, peak, _ in samples) - warm_peak
    if max(growth, peak_growth) > 1024:
        raise RuntimeError(f"Wayland RSS grew {growth} KiB; VmHWM grew {peak_growth} KiB")
    elapsed = samples[expected_samples - 1][2] - start
    print(f"Wayland RSS growth: {growth} KiB; VmHWM growth: {peak_growth} KiB; "
          f"sample interval: {elapsed:.1f} s", flush=True)


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("clients", nargs="+")
    parser.add_argument("--rss-samples", type=int, default=0)
    parser.add_argument("--fractional", action="store_true")
    args = parser.parse_args()
    if args.rss_samples < 0 or ((args.rss_samples or args.fractional) and len(args.clients) != 1):
        parser.error("RSS sampling and resize require one client")
    with subprocess.Popen(
        ["niri", "--config", "/dev/null"],
        stdout=subprocess.PIPE,
        stderr=subprocess.STDOUT,
        env=dict(os.environ, RUST_LOG="niri=info", NO_COLOR="1"),
    ) as compositor:
        try:
            wayland, ipc = find_sockets(compositor, args.fractional)
            env = dict(os.environ, WAYLAND_DISPLAY=wayland)
            if args.rss_samples or args.fractional:
                resize = (lambda: fractional_scale(env, ipc)) if args.fractional else None
                run_rss_check(args.clients[0], env, args.rss_samples, resize)
            else:
                for client in args.clients:
                    subprocess.run([client], env=env, check=True, timeout=30)
        finally:
            if compositor.poll() is None:
                compositor.terminate()


if __name__ == "__main__":
    main()
