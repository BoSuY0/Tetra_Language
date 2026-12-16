"""Run unmodified Tetra applications with the native compiler and the reference seed."""
from pathlib import Path
import os
import subprocess
import sys

sys.path.insert(0, str(Path(__file__).resolve().parents[2] / "benchmarks" / "native"))
import run as harness


def build(compiler, directory, name, source, native):
    binary = directory / name
    args = [compiler, "build", "-O3", "-o", binary, harness.SOURCE / source]
    env = os.environ.copy()
    if native:
        env["PATH"] = str(directory / "empty")
        args.extend(["-I", str(harness.ROOT)])
    subprocess.run(args, check=True, timeout=30, env=env)
    return binary


def main(seed, compiler, directory):
    binaries = {
        "tetra": build(compiler, directory, "native-bench", "main.t4", True),
        "tetra-default": build(seed, directory, "seed-bench", "main.t4", False),
    }
    for case in ("matrix", "json", "hash_table", "sort", "siphash", "echo"):
        data = harness.json_input() if case == "json" else b""
        harness.apply_sample(directory, binaries, case, 2, data, 10, tuple(binaries))
        print("PASS", case)
    for case in ("island_http", "ecs", "async_tasks"):
        binary = build(compiler, directory, "native-" + case, case + ".t4", True)
        data = harness.http_requests() if case == "island_http" else b""
        # These protocols have independent Python oracles in the benchmark harness.
        harness.apply_sample(directory, {"tetra": binary}, case, 2, data, 10, ("tetra",))
        print("PASS", case)


if __name__ == "__main__":
    main(sys.argv[1], sys.argv[2], Path(sys.argv[3]))
