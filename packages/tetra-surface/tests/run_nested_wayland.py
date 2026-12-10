"""Run local test clients in an isolated nested Wayland compositor."""

import argparse
import os
from pathlib import Path
import selectors
import signal
import subprocess
import time


def find_socket(compositor):
    deadline = time.monotonic() + 15
    rest = b""
    prefix = b"listening on Wayland socket: "
    with selectors.DefaultSelector() as watcher:
        watcher.register(compositor.stdout, selectors.EVENT_READ)
        while watcher.select(max(0, deadline - time.monotonic())):
            data = os.read(compositor.stdout.fileno(), 8192)
            if not data:
                break
            rest += data
            while b"\n" in rest:
                line, rest = rest.split(b"\n", 1)
                if prefix in line:
                    return line.split(prefix, 1)[1].decode()
            if time.monotonic() >= deadline:
                break
    raise RuntimeError("the isolated compositor did not create a Wayland socket")


def proc_kib(pid, name, field):
    for line in Path(f"/proc/{pid}/{name}").read_text().splitlines():
        if line.startswith(f"{field}:"):
            _, count, unit = line.split()
            if unit == "kB":
                return int(count)
    raise RuntimeError(f"no {field} reading for process {pid}")


def timeout(_signal, _frame):
    raise TimeoutError("hosted Wayland client timed out")


def run_rss_check(client, env, expected_samples):
    signal.signal(signal.SIGALRM, timeout)
    signal.alarm(600)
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
                rss = proc_kib(proc.pid, "smaps_rollup", "Rss")
                peak = proc_kib(proc.pid, "status", "VmHWM")
                samples.append((rss, peak))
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
    warm_rss, warm_peak = samples[0]
    growth = max(rss for rss, _ in samples[:expected_samples]) - warm_rss
    peak_growth = max(peak for _, peak in samples) - warm_peak
    if max(growth, peak_growth) > 1024:
        raise RuntimeError(f"Wayland RSS grew {growth} KiB; VmHWM grew {peak_growth} KiB")


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("clients", nargs="+")
    parser.add_argument("--rss-samples", type=int, default=0)
    args = parser.parse_args()
    if args.rss_samples < 0 or (args.rss_samples and len(args.clients) != 1):
        parser.error("RSS sampling requires one client and a positive sample count")
    with subprocess.Popen(
        ["niri", "--config", "/dev/null"],
        stdout=subprocess.PIPE,
        stderr=subprocess.STDOUT,
        env=dict(os.environ, RUST_LOG="niri=info"),
    ) as compositor:
        try:
            env = dict(os.environ, WAYLAND_DISPLAY=find_socket(compositor))
            if args.rss_samples:
                run_rss_check(args.clients[0], env, args.rss_samples)
            else:
                for client in args.clients:
                    subprocess.run([client], env=env, check=True, timeout=30)
        finally:
            if compositor.poll() is None:
                compositor.terminate()


if __name__ == "__main__":
    main()
