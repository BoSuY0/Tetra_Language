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
CASES = {
    "matrix": 1, "json": 2, "hash_table": 3, "sort": 4, "siphash": 5, "echo": 6, "island_http": 7,
    "async_tasks": 8, "ecs": 9,
}
PILOTS = {
    "matrix": 10, "json": 250, "hash_table": 12, "sort": 20, "siphash": 400, "echo": 300,
    "island_http": 600, "async_tasks": 4, "ecs": 16,
}
LANGUAGES = ("tetra", "clang-O2", "clang-O3", "rust")
NETWORK_CASES = ("echo", "island_http")
SEED = 0x46DE8AC1
MASK64 = (1 << 64) - 1
CHUNK = 65536
HTTP_REQUEST = b"POST /ingest HTTP/1.1\r\nHost: localhost\r\nContent-Length: "
HTTP_RESPONSE = b"HTTP/1.1 200 OK\r\nContent-Length: 8\r\n\r\n"
HTTP_BODY_COUNT = 32
ASYNC_TASK_COUNT = 100_000
ENTITY_COUNT = 1_000_000
DEFAULT_TIMEOUT = 300
CASE_TIMEOUTS = {"async_tasks": 900}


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


def async_digest(repeats):
    digest = SEED
    for round_index in range(repeats):
        for index in range(ASYNC_TASK_COUNT):
            first = ((SEED + round_index + index) * 48271 + 1) % 2147483647
            result = (first * 48271 + 7) % 2147483647
            digest = ((digest ^ result) * 1099511628211) & MASK64
    return digest


def ecs_digest(repeats):
    digest = SEED
    for index in range(ENTITY_COUNT):
        key = (SEED + index * 2654435761) & 0xFFFFFFFF
        x, y = key & 0xFFFF, key >> 16
        dx, dy = (key & 7) - 3, ((key >> 8) & 7) - 3
        for _ in range(repeats):
            x = (x + dx + (y % 8)) % 65536
            y = (y + dy + (x % 4)) % 65536
        position, stamp = x | (y << 16), (key << 32) | index
        digest = ((digest ^ (position + stamp)) * 1099511628211 + (key >> 24)) & MASK64
    return digest


def build(directory, cpu, cases, matrix_peers=False):
    outputs = {language: directory / language for language in LANGUAGES}
    cc, rustc = os.environ.get("CLANG", "clang"), os.environ.get("RUSTC", "rustc")
    object_cache = directory / "objects"
    object_cache.mkdir()
    env = {
        **os.environ, "TMPDIR": str(directory), "TETRA_VERIFY_IMAGE_ROOT": str(ROOT),
        "TETRA_VERIFY_CACHE_ROOT": str(object_cache),
    }
    tetra = [str(ROOT / "tetra"), "build", "-O3", f"--cpu={cpu}", "--target", "linux-x64"]

    def clang_commands(source, paths):
        return ([cc, level, "-std=c11", "-Wall", "-Wextra", "-Werror",
                 "-o", str(paths[f"clang{level}"]), str(SOURCE / source)]
                for level in ("-O2", "-O3"))

    commands = []
    if any(case not in ("async_tasks", "island_http", "ecs") for case in cases):
        commands.append(tetra + ["-o", str(outputs["tetra"]), str(SOURCE / "main.t4")])
    if any(case != "async_tasks" for case in cases):
        commands.extend([
            *clang_commands("main.c", outputs),
            [rustc, "-O", "--edition=2021", "-Dwarnings",
             "-o", str(outputs["rust"]), str(SOURCE / "main.rs")],
        ])
    for case in ("island_http", "ecs"):
        if case in cases:
            outputs[f"tetra-{case}"] = directory / f"tetra-{case}"
            commands.append(tetra + [
                "--allocator=global", "-o", str(outputs[f"tetra-{case}"]),
                str(SOURCE / f"{case}.t4"),
            ])
    if "async_tasks" in cases:
        target_dir = directory / "tokio-target"
        async_paths = {name: directory / f"{name}-async" for name in LANGUAGES}
        async_paths["rust"] = target_dir / "release" / "tetra-native-async-comparison"
        outputs["async_tasks"] = async_paths
        env["RUSTC"] = rustc
        commands.extend([
            tetra + ["--allocator=global", "--actor-workers=1", "-o", str(async_paths["tetra"]),
                     str(SOURCE / "async_tasks.t4")],
            *clang_commands("async_tasks.c", async_paths),
            [os.environ.get("CARGO", "cargo"), "build", "--release", "--locked", "--offline",
             "--manifest-path", str(SOURCE / "tokio_async" / "Cargo.toml"),
             "--target-dir", str(target_dir)],
        ])
    if matrix_peers:
        cxx, zig = os.environ.get("CXX", "clang++"), os.environ.get("ZIG", "zig")
        go = os.environ.get("GO", "go")
        for name in ("tetra-default", "cpp", "zig", "go"):
            outputs[name] = directory / name
        for key in ("GOCACHE", "GOTMPDIR"):
            folder = directory / key.lower()
            folder.mkdir(mode=0o700)
            env[key] = str(folder)
        env["ZIG_GLOBAL_CACHE_DIR"] = str(directory / "zig-global")
        env["ZIG_LOCAL_CACHE_DIR"] = str(directory / "zig-local")
        commands.extend([
            [str(ROOT / "tetra"), "build", "-o", str(outputs["tetra-default"]),
             str(SOURCE / "main.t4")],
            [cxx, "-O3", "-std=c++20", "-Wall", "-Wextra", "-Werror",
             "-o", str(outputs["cpp"]), str(SOURCE / "matrix.cpp")],
            [zig, "build-exe", "-O", "ReleaseFast", "-mcpu=baseline",
             f"-femit-bin={outputs['zig']}", str(SOURCE / "matrix.zig")],
            [go, "build", "-p=4", "-o", str(outputs["go"]),
             str(SOURCE / "go_matrix" / "main_linux.go")],
        ])
    for command in commands:
        result = subprocess.run(command, cwd=ROOT, env=env, capture_output=True,
                                text=True, check=False)
        if result.returncode:
            raise RuntimeError(f"{command[0]} failed: {result.stderr or result.stdout}")
    versions = {
        "tetra": subprocess.check_output(
            [str(ROOT / "tetra"), "version"], text=True).splitlines()[0],
        "clang": subprocess.check_output([cc, "--version"], text=True).splitlines()[0],
        "rust": subprocess.check_output([rustc, "--version"], text=True).splitlines()[0],
    }
    if matrix_peers:
        versions["cpp"] = subprocess.check_output([cxx, "--version"], text=True).splitlines()[0]
        versions["zig"] = subprocess.check_output([zig, "version"], text=True).strip()
        versions["go"] = subprocess.check_output([go, "version"], env=env, text=True).strip()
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


def peak_rss_kib(pid):
    # wait4.ru_maxrss can include the Python address space inherited before exec.
    # VmHWM measures only the current executable's address space.
    for line in Path(f"/proc/{pid}/status").read_text().splitlines():
        if line.startswith("VmHWM:"):
            _, count, unit = line.split()
            if unit == "kB":
                return int(count)
    raise RuntimeError(f"process {pid} has no VmHWM in KiB")


def wait_child(proc, language, start):
    peak = None
    stops = 0
    while True:
        _, status, usage = os.wait4(proc.pid, os.WUNTRACED)
        if not os.WIFSTOPPED(status):
            proc.returncode = os.waitstatus_to_exitcode(status)
            if proc.returncode == 0 and peak is None:
                raise RuntimeError(f"{language} exited without its RSS measurement stop")
            return {
                "cpu_s": usage.ru_utime + usage.ru_stime,
                "elapsed_s": time.monotonic() - start,
                "peak_rss_kib": peak,
            }
        limit = 2 if language in ("tetra", "tetra-default") else 1
        if os.WSTOPSIG(status) != signal.SIGSTOP or stops >= limit:
            raise RuntimeError(f"{language} stopped with signal {os.WSTOPSIG(status)}")
        # Tetra's memory runtime can also stop during teardown. Include that peak.
        peak = max(peak or 0, peak_rss_kib(proc.pid))
        proc.send_signal(signal.SIGCONT)
        stops += 1


def compute_sample(directory, binary, language, case, repeats, json_data=b""):
    with tempfile.TemporaryFile(dir=directory) as inp, tempfile.TemporaryFile(dir=directory) as out:
        inp.write(header(case, repeats, len(json_data)))
        inp.write(json_data)
        inp.seek(0)
        start = time.monotonic()
        with child(binary, inp, out) as proc:
            sample = wait_child(proc, language, start)
        out.seek(0)
        digest = out.read(9)
        return proc.returncode, digest, sample


def recv_exact(sock, buf):
    view = memoryview(buf)
    while view:
        n = sock.recv_into(view)
        if n == 0:
            raise RuntimeError("unexpected EOF from native service")
        view = view[n:]


@contextlib.contextmanager
def tcp_service(binary):
    # The harness accepts an ephemeral TCP connection and passes that socket
    # to the native service. It runs the same client for every language.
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
            yield proc, client, start


def finish_tcp_sample(proc, client, language, start):
    client.shutdown(socket.SHUT_WR)
    sample = wait_child(proc, language, start)
    if client.recv(1):
        raise RuntimeError(f"{language} sent unexpected bytes after its last response")
    return sample


def echo_sample(binary, language, repeats):
    with tcp_service(binary) as (proc, client, start):
        client.sendall(header("echo", repeats))
        data = bytearray(random.Random(SEED).randbytes(CHUNK))
        reply = bytearray(CHUNK)
        for i in range(repeats):
            struct.pack_into("<Q", data, 0, i)
            client.sendall(data)
            recv_exact(client, reply)
            if reply != data:
                raise RuntimeError(f"{language} failed echo verification at request {i}")
        sample = finish_tcp_sample(proc, client, language, start)
    return proc.returncode, b"", sample


def http_requests():
    rng = random.Random(SEED)
    requests = []
    for _ in range(HTTP_BODY_COUNT):
        values = [rng.randrange(-999999, 1000000) for _ in range(rng.randrange(128, 1024))]
        body = ("[\n" + ", ".join(map(str, values)) + "\n]\n").encode()
        prefix = HTTP_REQUEST + f"{len(body):04d}\r\n\r\n".encode()
        split = rng.randrange(1, len(body))
        digest = json_digest(body, 1)
        expected = HTTP_RESPONSE + digest.to_bytes(8, "little")
        requests.append((prefix + body[:split], body[split:], expected))
    return requests


def island_http_sample(binary, language, repeats, requests):
    latency = []
    reply = bytearray(len(HTTP_RESPONSE) + 8)
    with tcp_service(binary) as (proc, client, start):
        client.sendall(header("island_http", repeats))
        for i in range(repeats):
            first, second, expected = requests[i % len(requests)]
            sent = time.monotonic_ns()
            client.sendall(first)
            client.sendall(second)
            recv_exact(client, reply)
            latency.append(time.monotonic_ns() - sent)
            if reply != expected:
                raise RuntimeError(f"{language} failed HTTP response verification at request {i}")
        sample = finish_tcp_sample(proc, client, language, start)
    p99_index = (99 * len(latency) + 99) // 100 - 1
    sample["p99_latency_ns"] = sorted(latency)[p99_index]
    return proc.returncode, b"", sample


def timeout(_signum, _frame):
    raise TimeoutError("benchmark sample exceeded the time limit")


@contextlib.contextmanager
def sample_deadline(seconds):
    signal.setitimer(signal.ITIMER_REAL, seconds)
    try:
        yield
    finally:
        signal.setitimer(signal.ITIMER_REAL, 0)


def measure(directory, binary, name, case, repeats, data, seconds):
    with sample_deadline(seconds):
        if case == "echo":
            return echo_sample(binary, name, repeats)
        if case == "island_http":
            return island_http_sample(binary, name, repeats, data)
        return compute_sample(directory, binary, name, case, repeats, data)


def apply_sample(directory, binaries, case, repeats, data, timeout_seconds, order=LANGUAGES):
    samples = {}
    outputs = {}
    for name in order:
        code, digest, sample = measure(
            directory, binaries[name], name, case, repeats, data, timeout_seconds
        )
        if code != 0 or (case not in NETWORK_CASES and len(digest) != 8):
            raise RuntimeError(f"{case}: {name} exit {code}, digest {digest.hex()}")
        outputs[name] = digest
        samples[name] = sample
    if len(set(outputs.values())) != 1:
        checksums = {name: digest.hex() for name, digest in outputs.items()}
        raise RuntimeError(f"{case}: checksum mismatch: {checksums}")
    digest = int.from_bytes(outputs["tetra"], "little")
    if case == "json" and repeats <= 2 and digest != json_digest(data, repeats):
        raise RuntimeError("json: digest disagrees with the reference parser")
    if case == "async_tasks" and repeats <= 2 and digest != async_digest(repeats):
        raise RuntimeError("async_tasks: digest disagrees with the reference calculation")
    if case == "ecs" and repeats <= 2 and digest != ecs_digest(repeats):
        raise RuntimeError("ecs: digest disagrees with the reference simulation")
    return samples, digest


def validate_invalid_json(directory, binaries, seconds):
    for invalid in (b"", b"[01]", b"[-01]", b"[1,]", b"[-]", b"[1000000]", b"[] []"):
        for name in LANGUAGES:
            code, digest, _ = measure(directory, binaries[name], name, "json", 1, invalid, seconds)
            if code != 2 or digest:
                raise RuntimeError(f"{name} accepted invalid JSON: {invalid}")


def validate_invalid_http(binaries, seconds):
    for invalid in (b"x000\r\n\r\n", b"0010\r\n\r\n[]", b"0004\r\n\r\n[1,]"):
        for name in LANGUAGES:
            with sample_deadline(seconds):
                with tcp_service(binaries[name]) as (proc, client, start):
                    client.sendall(header("island_http", 1) + HTTP_REQUEST + invalid)
                    finish_tcp_sample(proc, client, name, start)
                    if proc.returncode != 2:
                        raise RuntimeError(f"{name} accepted an invalid HTTP request")


def calibrate(directory, binaries, case, data, minimum, seconds, languages):
    # Measure the comparison binaries first. A slower compiler should not
    # increase the count. The final run enforces the floor on all compilers.
    repeats = PILOTS[case]
    while True:
        times = []
        for name in languages[1:]:
            code, _, sample = measure(directory, binaries[name], name, case, repeats, data, seconds)
            if code != 0:
                raise RuntimeError(f"{case}: {name} calibration exited {code}")
            times.append(sample["cpu_s"])
        fastest = min(times)
        if fastest >= 0.1:
            return max(repeats, math.ceil(repeats * minimum * 1.2 / fastest))
        repeats *= max(2, min(25, math.ceil(0.12 / max(fastest, 0.0001))))


def run_case(directory, binaries, case, options, seconds):
    languages = tuple(binaries) if options.matrix_peers else LANGUAGES
    if case == "island_http":
        data, quick_repeats = http_requests(), HTTP_BODY_COUNT
    else:
        data, quick_repeats = (json_input() if case == "json" else b""), 2
    repeats = quick_repeats if options.quick else calibrate(
        directory, binaries, case, data, options.min_cpu, seconds, languages)
    while True:
        if repeats >= 1 << 31:
            raise RuntimeError(f"{case}: calibration exceeded the input limit")
        runs = []
        for i in range(1 if options.quick else options.samples):
            offset = i % len(languages)
            order = languages[offset:] + languages[:offset]
            samples, checksum = apply_sample(
                directory, binaries, case, repeats, data, seconds, order
            )
            runs.append(samples)
        fastest = min(row["cpu_s"] for run in runs for row in run.values())
        if options.quick or fastest >= options.min_cpu:
            return {
                "case": case, "repeats": repeats, "checksum": f"{checksum:016x}", "samples": runs,
            }
        repeats = math.ceil(repeats * max(1.2, options.min_cpu / max(fastest, 0.0001) * 1.15))


def print_case(result, quick):
    case, repeats = result["case"], result["repeats"]
    if quick:
        if case in NETWORK_CASES:
            print(f"{case}: responses verified", flush=True)
        else:
            print(f"{case}: verified ({result['checksum']})", flush=True)
        return
    scale = {"echo": CHUNK, "async_tasks": ASYNC_TASK_COUNT, "ecs": ENTITY_COUNT}.get(case, 1)
    units = {
        "echo": "MiB", "island_http": "requests", "async_tasks": "tasks", "ecs": "entities",
    }.get(case, "rounds")
    if case == "echo":
        scale /= 1024 ** 2
    clang_rate = 0
    for name in (*tuple(result["samples"][0])[1:], "tetra"):
        seconds = statistics.median(run[name]["cpu_s"] for run in result["samples"])
        peak = statistics.median(run[name]["peak_rss_kib"] for run in result["samples"])
        rate = repeats * scale / seconds
        if name == "clang-O2":
            clang_rate = rate
        latency = ""
        if case == "island_http":
            p99 = statistics.median(run[name]["p99_latency_ns"] for run in result["samples"])
            latency = f"  {p99 / 1000:8.1f} us p99 latency"
        print(f"{case:11} {name:8} {seconds:8.3f} s CPU  {rate:11.1f} {units}/s  "
              f"{rate / clang_rate:7.1%} of clang-O2  {peak / 1024:7.2f} MiB peak RSS"
              f"{latency}", flush=True)


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("cases", nargs="*", help=", ".join(CASES))
    parser.add_argument("--cpu", default="baseline", help="Tetra CPU tier, for example native")
    parser.add_argument("--min-cpu", type=float, default=2.0, help="minimum CPU seconds per sample")
    parser.add_argument("--samples", type=int, default=3, help="samples per language and case")
    parser.add_argument("--timeout", type=float,
                        help="wall seconds per sample (default 300, or 900 for async_tasks)")
    parser.add_argument("--quick", action="store_true", help="check parity without reporting speed")
    parser.add_argument("--matrix-peers", action="store_true",
                        help="also check default Tetra, C++, Zig and Go on the matrix case")
    parser.add_argument("--json", type=Path, help="write separate machine-readable results")
    options = parser.parse_args()
    cases = options.cases or list(CASES)
    if options.matrix_peers and (cases != ["matrix"] or options.cpu != "baseline"):
        parser.error("--matrix-peers requires just matrix on the baseline CPU tier")
    if any(case not in CASES for case in cases):
        parser.error("unknown benchmark case")
    timeouts = {case: CASE_TIMEOUTS.get(case, DEFAULT_TIMEOUT) if options.timeout is None
                else options.timeout for case in cases}
    if (options.samples < 1 or not math.isfinite(options.min_cpu)
            or options.min_cpu < 2 or any(not math.isfinite(seconds) or seconds <= options.min_cpu
                                         for seconds in timeouts.values())):
        parser.error("require at least one sample, two CPU seconds, and a larger wall timeout")
    cache = ROOT / ".cache"
    cache.mkdir(exist_ok=True)
    signal.signal(signal.SIGALRM, timeout)
    with tempfile.TemporaryDirectory(prefix="native-bench-", dir=cache) as work:
        directory = Path(work)
        binaries, versions = build(directory, options.cpu, cases, options.matrix_peers)
        if options.quick and "json" in cases:
            validate_invalid_json(directory, binaries, timeouts["json"])
        results = []
        for case in cases:
            selected = binaries
            if case in ("island_http", "ecs"):
                selected = {**binaries, "tetra": binaries[f"tetra-{case}"]}
            if case == "island_http" and options.quick:
                validate_invalid_http(selected, timeouts[case])
            if case == "async_tasks":
                selected = binaries[case]
            result = run_case(directory, selected, case, options, timeouts[case])
            results.append(result)
            print_case(result, options.quick)
        if options.json:
            options.json.write_text(json.dumps({
                "versions": versions, "target": "linux-x64", "tetra_cpu": options.cpu,
                "minimum_cpu_s": options.min_cpu,
                "quick": options.quick, "results": results,
            }, indent=2) + "\n", encoding="utf-8")


if __name__ == "__main__":
    try:
        main()
    except (OSError, RuntimeError) as err:
        raise SystemExit(err)
