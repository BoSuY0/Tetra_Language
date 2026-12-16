#!/usr/bin/env python3
"""Measure the spawned native Actor workload after warm-up on Linux x86-64."""

import argparse
import hashlib
import json
import os
import platform
import select
import signal
import subprocess
import tempfile
import time
from pathlib import Path

from run import wait_child


SOURCE = Path(__file__).resolve().with_name("actor_soak.tetra")
ACTORS = 10_240
WORKERS = 4
WARMUP_SECONDS = 15
SAMPLE_SECONDS = 300
MAX_GROWTH_KIB = 1024


def digest(path):
    with path.open("rb") as handle:
        sha = hashlib.sha256()
        for chunk in iter(lambda: handle.read(1024 * 1024), b""):
            sha.update(chunk)
        return sha.hexdigest()


def wait_ready(proc, output):
    line = b""
    deadline = time.monotonic() + 30
    while not line.endswith(b"\n") and len(line) < 64:
        left = deadline - time.monotonic()
        if left <= 0 or not select.select([proc.stdout], [], [], left)[0]:
            raise RuntimeError("workload did not become ready in 30 seconds")
        part = os.read(proc.stdout.fileno(), 64 - len(line))
        if not part:
            break
        output.write(part)
        line += part
    if line != b"ready\n":
        raise RuntimeError("workload exited or produced invalid output before ready")


def snapshot(pid):
    proc = Path("/proc") / str(pid)
    fields = {}
    for line in (proc / "status").read_text(encoding="ascii").splitlines():
        key, _, value = line.partition(":")
        if key in {"VmRSS", "VmHWM", "Threads"}:
            fields[key] = int(value.split()[0])
    rss, hwm, threads = (fields.get(key, 0) for key in ("VmRSS", "VmHWM", "Threads"))
    if rss <= 0 or hwm < rss or threads < WORKERS:
        raise RuntimeError("workload lacks valid RSS data or all four Actor workers")
    # The process name can contain spaces or parentheses. CPU fields follow its closing ')'.
    stats = (proc / "stat").read_text(encoding="ascii").rsplit(") ", 1)[1].split()
    return rss, hwm, threads, int(stats[11]) + int(stats[12])


def measure(proc, samples, all_samples):
    # Reject an early exit without waiting the rest of the warm-up.
    try:
        proc.wait(timeout=WARMUP_SECONDS)
    except subprocess.TimeoutExpired:
        pass
    else:
        raise RuntimeError("workload exited during warm-up")
    samples.write("elapsed_ms\trss_kib\thigh_water_kib\tthreads\tcpu_ticks\n")
    start = time.monotonic_ns()
    for second in range(SAMPLE_SECONDS + 1):
        if second == 0:
            elapsed = 0
        else:
            target = start + second * 1_000_000_000
            time.sleep(max(0, target - time.monotonic_ns()) / 1_000_000_000)
            elapsed = (time.monotonic_ns() - start) // 1_000_000
        sample = (elapsed, *snapshot(proc.pid))
        all_samples.append(sample)
        samples.write("\t".join(map(str, sample)) + "\n")
        samples.flush()


def summarize(samples):
    first = samples[0]
    last = samples[-1]
    return {
        "sample_count": len(samples),
        "elapsed_ms": last[0] - first[0],
        "rss_start_kib": first[1],
        "rss_peak_kib": max(sample[1] for sample in samples),
        "rss_end_kib": last[1],
        "high_water_start_kib": first[2],
        "high_water_end_kib": last[2],
        "threads_min": min(sample[3] for sample in samples),
        "cpu_seconds": (last[4] - first[4]) / os.sysconf("SC_CLK_TCK"),
    }


def shutdown_timeout(_signum, _frame):
    raise TimeoutError("workload shutdown exceeded 45 seconds after measurement")


def finish_workload(proc):
    previous = signal.signal(signal.SIGALRM, shutdown_timeout)
    signal.setitimer(signal.ITIMER_REAL, 45)
    try:
        sample = wait_child(proc, "tetra", time.monotonic())
        if sample["peak_rss_kib"] is None:
            raise RuntimeError("actor runtime did not stop for teardown evidence")
    finally:
        signal.setitimer(signal.ITIMER_REAL, 0)
        signal.signal(signal.SIGALRM, previous)


def run_workload(executable, report, record, samples):
    with (report / "workload.stdout").open("xb") as output, \
         (report / "workload.stderr").open("xb") as errors, \
         (report / "rss.tsv").open("x", encoding="ascii") as rss:
        with subprocess.Popen([executable], stdin=subprocess.DEVNULL, stdout=subprocess.PIPE,
                              stderr=errors) as proc:
            try:
                wait_ready(proc, output)
                measure(proc, rss, samples)
                finish_workload(proc)
                record["runtime_evidence_stop_resumed"] = True
            finally:
                if proc.poll() is None:
                    proc.kill()
                    proc.wait()
                record["workload_exit"] = proc.returncode
                tail = proc.stdout.read()
                output.write(tail)
    if record["workload_exit"] != 0 or tail != b"done\n":
        raise RuntimeError("workload did not collect every Actor result and shut down cleanly")


def run(compiler, report):
    if platform.system() != "Linux" or platform.machine() != "x86_64":
        raise RuntimeError("this workload requires Linux x86-64")
    report.mkdir(mode=0o700)
    record = {
        "schema": "tetra.actor.native-soak.v1",
        "promotion_evidence": False,
        "actors": ACTORS,
        "workers": WORKERS,
        "warmup_seconds": WARMUP_SECONDS,
        "sample_seconds": SAMPLE_SECONDS,
        "max_growth_kib": MAX_GROWTH_KIB,
        "compiler_sha256": digest(compiler),
        "status": "FAIL",
    }
    samples = []
    try:
        with tempfile.TemporaryDirectory(prefix="tetra-actor-soak.", dir="/var/tmp") as tmp:
            source = Path(tmp) / SOURCE.name
            source.write_bytes(SOURCE.read_bytes())
            record["source_sha256"] = digest(source)
            executable = Path(tmp) / "actor-soak"
            command = [compiler, "build", "--target=linux-x64", "-O2", "--runtime=builtin",
                       "--memory-runtime-v2", f"--actor-workers={WORKERS}",
                       f"--actor-limit={ACTORS + 1}", "--actor-mailbox-depth=12288",
                       "-o", executable, source]
            record["build_args"] = list(map(str, command[1:]))
            with (report / "build.log").open("xb") as log:
                subprocess.run(command, cwd=tmp, stdout=log, stderr=subprocess.STDOUT,
                               check=True, timeout=60)
            record["binary_sha256"] = digest(executable)
            run_workload(executable, report, record, samples)
        summary = summarize(samples)
        if (summary["rss_peak_kib"] - summary["rss_start_kib"] > MAX_GROWTH_KIB or
                summary["high_water_end_kib"] - summary["high_water_start_kib"] > MAX_GROWTH_KIB):
            raise RuntimeError(f"workload RSS grew more than {MAX_GROWTH_KIB} KiB after warm-up")
        record["status"] = "PASS"
    except (OSError, RuntimeError, subprocess.SubprocessError) as error:
        record["error"] = str(error)
    finally:
        if samples:
            record["rss"] = summarize(samples)
        with (report / "native-actor-soak.json").open("x", encoding="ascii") as output:
            json.dump(record, output, sort_keys=True, indent=2)
            output.write("\n")
    print(json.dumps(record, sort_keys=True))
    return 0 if record["status"] == "PASS" else 1


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("compiler", type=Path)
    parser.add_argument("report", type=Path)
    args = parser.parse_args()
    raise SystemExit(run(args.compiler.resolve(strict=True), args.report.resolve()))
