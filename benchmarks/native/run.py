#!/usr/bin/env python3
"""Compare sustained native workloads using the same inputs and operation counts."""

import argparse
import contextlib
import json
import math
import os
from pathlib import Path
import random
import signal
import socket
import statistics
import struct
import subprocess
import tempfile
import time


SOURCE = Path(__file__).resolve().parent
ROOT = SOURCE.parents[1]
CASES = {"matrix": 1, "json": 2, "hash_table": 3, "sort": 4, "siphash": 5, "echo": 6}
PILOTS = {"matrix": 10, "json": 250, "hash_table": 12, "sort": 20, "siphash": 400, "echo": 300}
LANGUAGES = ("tetra", "clang", "rust")
SEED = 0x46DE8AC1
MASK64 = (1 << 64) - 1
CHUNK = 65536


def header(case, repeats, size=0):
    return struct.pack("<BIII", CASES[case], repeats, SEED, size)


def json_input():
    rng = random.Random(SEED)
    values = [rng.randrange(-999999, 1000000) for _ in range(1536)]
    values[0:3] = [0, -999999, 999999]
    return ("[\n" + ",\t".join(map(str, values)) + "\n]\n").encode()


def json_digest(data, repeats):
    values = json.loads(data)
    digest = SEED
    for i in range(repeats):
        digest ^= i
        for value in values:
            digest = ((digest * 1099511628211) & MASK64) ^ (value + 999999)
    return digest


def build(directory):
    outputs = {language: directory / language for language in LANGUAGES}
    cc, rustc = os.environ.get("CLANG", "clang"), os.environ.get("RUSTC", "rustc")
    object_cache = directory / "objects"
    object_cache.mkdir()
    env = {
        **os.environ, "TMPDIR": str(directory), "TETRA_VERIFY_IMAGE_ROOT": str(ROOT),
        "TETRA_VERIFY_CACHE_ROOT": str(object_cache),
    }
    commands = (
        [str(ROOT / "tetra"), "build", "-O2", "--target", "linux-x64",
         "-o", str(outputs["tetra"]), str(SOURCE / "main.t4")],
        [cc, "-O2", "-std=c11", "-Wall", "-Wextra", "-Werror",
         "-o", str(outputs["clang"]), str(SOURCE / "main.c")],
        [rustc, "-O", "--edition=2021", "-Dwarnings",
         "-o", str(outputs["rust"]), str(SOURCE / "main.rs")],
    )
    for command in commands:
        result = subprocess.run(command, cwd=ROOT, env=env, capture_output=True,
                                text=True, check=False)
        if result.returncode:
            raise RuntimeError(f"{command[0]} failed: {result.stderr or result.stdout}")
    versions = {
        "tetra": subprocess.check_output([str(ROOT / "tetra"), "version"], text=True).splitlines()[0],
        "clang": subprocess.check_output([cc, "--version"], text=True).splitlines()[0],
        "rust": subprocess.check_output([rustc, "--version"], text=True).splitlines()[0],
    }
    return outputs, versions


@contextlib.contextmanager
def child(path, stdin, stdout):
    proc = subprocess.Popen([path], stdin=stdin, stdout=stdout)
    try:
        yield proc
    finally:
        if proc.returncode is None:
            proc.kill()
            proc.wait()


def wait_child(proc, language, require_evidence_stop=False):
    resumed = False
    while True:
        _, status, usage = os.wait4(proc.pid, os.WUNTRACED)
        if not os.WIFSTOPPED(status):
            proc.returncode = os.waitstatus_to_exitcode(status)
            if require_evidence_stop and not resumed:
                raise RuntimeError(f"{language} exited without its runtime evidence stop")
            return proc.returncode, usage.ru_utime + usage.ru_stime
        if language != "tetra" or resumed or os.WSTOPSIG(status) != signal.SIGSTOP:
            raise RuntimeError(f"{language} stopped with signal {os.WSTOPSIG(status)}")
        # The Linux Tetra memory runtime pauses at its teardown handshake.
        # Continue this child once so it can finish its own cleanup.
        proc.send_signal(signal.SIGCONT)
        resumed = True


def compute_sample(directory, binary, language, case, repeats, json_data=b""):
    with tempfile.TemporaryFile(dir=directory) as inp, tempfile.TemporaryFile(dir=directory) as out:
        inp.write(header(case, repeats, len(json_data)))
        inp.write(json_data)
        inp.seek(0)
        start = time.monotonic()
        with child(binary, inp, out) as proc:
            code, cpu = wait_child(proc, language)
        elapsed = time.monotonic() - start
        out.seek(0)
        digest = out.read(9)
        return code, digest, cpu, elapsed


def recv_exact(sock, buf):
    view = memoryview(buf)
    while view:
        n = sock.recv_into(view)
        if n == 0:
            raise RuntimeError("unexpected EOF from echo service")
        view = view[n:]


def echo_sample(binary, language, repeats):
    # The harness accepts an ephemeral TCP connection and passes that socket
    # to the native echo service. It runs the same client for every language.
    with socket.socket() as listener, socket.socket() as client:
        listener.bind(("127.0.0.1", 0))
        listener.listen(1)
        client.settimeout(20)
        client.connect(listener.getsockname())
        peer, _ = listener.accept()
        client.setsockopt(socket.IPPROTO_TCP, socket.TCP_NODELAY, 1)
        peer.setsockopt(socket.IPPROTO_TCP, socket.TCP_NODELAY, 1)
        start = time.monotonic()
        with peer, child(binary, peer, peer) as proc:
            peer.close()
            client.sendall(header("echo", repeats))
            data = bytearray(random.Random(SEED).randbytes(CHUNK))
            reply = bytearray(CHUNK)
            for i in range(repeats):
                struct.pack_into("<Q", data, 0, i)
                client.sendall(data)
                recv_exact(client, reply)
                if reply != data:
                    raise RuntimeError(f"{language} failed echo verification at request {i}")
            client.shutdown(socket.SHUT_WR)
            code, cpu = wait_child(proc, language)
            if client.recv(1):
                raise RuntimeError(f"{language} sent unexpected bytes after echo")
        return code, b"", cpu, time.monotonic() - start


def timeout(_signum, _frame):
    raise TimeoutError("benchmark sample exceeded the time limit")


def measure(directory, binary, name, case, repeats, data, seconds):
    signal.setitimer(signal.ITIMER_REAL, seconds)
    try:
        if case == "echo":
            return echo_sample(binary, name, repeats)
        return compute_sample(directory, binary, name, case, repeats, data)
    finally:
        signal.setitimer(signal.ITIMER_REAL, 0)


def apply_sample(directory, binaries, case, repeats, data, timeout_seconds, order=LANGUAGES):
    samples = {}
    outputs = {}
    for name in order:
        code, digest, cpu, elapsed = measure(
            directory, binaries[name], name, case, repeats, data, timeout_seconds
        )
        if code != 0 or (case != "echo" and len(digest) != 8):
            raise RuntimeError(f"{case}: {name} exit {code}, digest {digest.hex()}")
        outputs[name] = digest
        samples[name] = {"cpu_s": cpu, "elapsed_s": elapsed}
    if len(set(outputs.values())) != 1:
        raise RuntimeError(f"{case}: checksum mismatch: { {n: d.hex() for n, d in outputs.items()} }")
    digest = int.from_bytes(outputs["tetra"], "little")
    if case == "json" and repeats <= 2 and digest != json_digest(data, repeats):
        raise RuntimeError("json: digest disagrees with the reference parser")
    return samples, digest


def validate_invalid_json(directory, binaries, seconds):
    for invalid in (b"", b"[01]", b"[-01]", b"[1,]", b"[-]", b"[1000000]", b"[] []"):
        for name, binary in binaries.items():
            code, digest, _, _ = measure(directory, binary, name, "json", 1, invalid, seconds)
            if code != 2 or digest:
                raise RuntimeError(f"{name} accepted invalid JSON: {invalid}")


def calibrate(directory, binaries, case, data, minimum, seconds):
    # Measure the comparison binaries first. A slower compiler should not
    # increase the count. The final run still enforces the floor on all three.
    repeats = PILOTS[case]
    while True:
        times = []
        for name in ("clang", "rust"):
            code, _, cpu, _ = measure(directory, binaries[name], name, case, repeats, data, seconds)
            if code != 0:
                raise RuntimeError(f"{case}: {name} calibration exited {code}")
            times.append(cpu)
        fastest = min(times)
        if fastest >= 0.1:
            return max(repeats, math.ceil(repeats * minimum * 1.2 / fastest))
        repeats *= max(2, min(25, math.ceil(0.12 / max(fastest, 0.0001))))


def run_case(directory, binaries, case, options):
    data = json_input() if case == "json" else b""
    repeats = 2 if options.quick else calibrate(
        directory, binaries, case, data, options.min_cpu, options.timeout
    )
    while True:
        if repeats >= 1 << 31:
            raise RuntimeError(f"{case}: calibration exceeded the input limit")
        runs = []
        for i in range(1 if options.quick else options.samples):
            order = LANGUAGES[i % 3:] + LANGUAGES[:i % 3]
            samples, checksum = apply_sample(directory, binaries, case, repeats, data, options.timeout, order)
            runs.append(samples)
        fastest = min(row["cpu_s"] for run in runs for row in run.values())
        if options.quick or fastest >= options.min_cpu:
            return {"case": case, "repeats": repeats, "checksum": f"{checksum:016x}", "samples": runs}
        repeats = math.ceil(repeats * max(1.2, options.min_cpu / max(fastest, 0.0001) * 1.15))


def print_case(result, quick):
    case, repeats = result["case"], result["repeats"]
    if quick:
        print(f"{case}: verified ({result['checksum']})", flush=True)
        return
    scale = CHUNK if case == "echo" else 1
    units = "MiB" if case == "echo" else "rounds"
    if case == "echo":
        scale /= 1024 ** 2
    clang_rate = 0
    for name in ("clang", "rust", "tetra"):
        seconds = statistics.median(run[name]["cpu_s"] for run in result["samples"])
        rate = repeats * scale / seconds
        if name == "clang":
            clang_rate = rate
        print(f"{case:10} {name:5}  {seconds:8.3f} s CPU  {rate:11.1f} {units}/s "
              f" {rate / clang_rate:7.1%} of clang", flush=True)


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("cases", nargs="*", help=", ".join(CASES))
    parser.add_argument("--min-cpu", type=float, default=2.0, help="minimum CPU seconds per sample")
    parser.add_argument("--samples", type=int, default=3, help="samples per language and case")
    parser.add_argument("--timeout", type=float, default=300, help="maximum wall seconds per sample")
    parser.add_argument("--quick", action="store_true", help="check parity without reporting speed")
    parser.add_argument("--json", type=Path, help="write separate machine-readable results")
    options = parser.parse_args()
    cases = options.cases or list(CASES)
    if any(case not in CASES for case in cases):
        parser.error("unknown benchmark case")
    if (options.samples < 1 or not math.isfinite(options.min_cpu)
            or not math.isfinite(options.timeout) or options.min_cpu < 1
            or options.timeout <= options.min_cpu):
        parser.error("require at least one sample, one CPU second, and a larger wall timeout")
    cache = ROOT / ".cache"
    cache.mkdir(exist_ok=True)
    signal.signal(signal.SIGALRM, timeout)
    with tempfile.TemporaryDirectory(prefix="native-bench-", dir=cache) as work:
        directory = Path(work)
        binaries, versions = build(directory)
        if options.quick and "json" in cases:
            validate_invalid_json(directory, binaries, options.timeout)
        results = []
        for case in cases:
            result = run_case(directory, binaries, case, options)
            results.append(result)
            print_case(result, options.quick)
        if options.json:
            options.json.write_text(json.dumps({
                "versions": versions, "target": "linux-x64", "minimum_cpu_s": options.min_cpu,
                "quick": options.quick, "results": results,
            }, indent=2) + "\n", encoding="utf-8")


if __name__ == "__main__":
    try:
        main()
    except (OSError, RuntimeError) as err:
        raise SystemExit(err)
