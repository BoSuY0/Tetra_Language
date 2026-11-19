#!/usr/bin/env python3
import time

START = time.monotonic_ns()
LIMIT = 300_000_000_000

import hashlib
import json
import os
from pathlib import Path
import platform
import signal
import subprocess
import sys
import tempfile


def run() -> int:
    if sys.argv[1:] != ["--cold-exact"]:
        print("verify full --cold-exact cannot be combined with other options", file=sys.stderr)
        return 4
    root = Path(__file__).resolve().parents[2]
    profile_bytes = (root / "scripts/ci/test-exact-cold.json").read_bytes()
    profile = json.loads(profile_bytes)
    if profile.get("schema") != "tetra.verify.exact-cold.v1":
        raise ValueError("invalid exact profile schema")
    problems = list(profile["unresolved"])
    if platform.system() != "Linux" or platform.machine() != "x86_64":
        problems.append("exact cold verification requires Linux amd64")
    for name in ("graphify-out/graph.json", ".codegraph", ".codegraph-tool"):
        if not (root / name).exists():
            problems.append(f"checkout-bound graph prerequisite missing: {name}")
    socket = root / ".cache/v/1/.cache/a-1234567890/docs/socket"
    if len(os.fsencode(socket)) >= 108:
        problems.append(f"sealed slot exceeds Unix socket path limit: {socket}")
    adapter = root / "scripts/ci/verify-exact-admission"
    if adapter.is_symlink() or not adapter.is_file() or not os.access(adapter, os.X_OK):
        problems.append("kernel-backed exact admission and live-only routing are not wired to "
                        "a verified compiler-provenance launcher")
    if problems:
        for problem in problems:
            print(f"verify exact cold incomplete: {problem}", file=sys.stderr)
        return 4
    with tempfile.TemporaryDirectory(prefix="verify-exact-launch-", dir=root / ".cache") as scratch:
        output = Path(scratch) / "run-path"
        args = [str(adapter), str(START), str(START + LIMIT), str(output)]
        remaining = (START + LIMIT - time.monotonic_ns()) / 1e9
        if remaining <= 0:
            return 124
        with subprocess.Popen(args, cwd=root, start_new_session=True) as process:
            try:
                code = process.wait(timeout=remaining)
            except (subprocess.TimeoutExpired, KeyboardInterrupt):
                if process.poll() is None:
                    os.killpg(process.pid, signal.SIGTERM)
                try:
                    process.wait(timeout=5)
                except subprocess.TimeoutExpired:
                    os.killpg(process.pid, signal.SIGKILL)
                    process.wait()
                return 124
        if code != 0:
            return code if code > 0 else 128 - code
        run_path = Path(output.read_text().strip()).resolve(strict=True)
        if run_path.parent != (root / ".cache/verify/runs").resolve(strict=True):
            raise ValueError("exact receipt is outside the canonical run directory")
        result = json.loads((run_path / "full.json").read_bytes())
        receipt = json.loads((run_path / "receipt.json").read_bytes())
        evidence = result["exact_admission"]
        for field, artifact in (
            ("scope_ledger_sha256", "exact-scopes.json"),
            ("compiler_ledger_sha256", "exact-compiler-ledger.jsonl"),
            ("compiler_inventory_sha256", "exact-compiler-inventory.json"),
        ):
            with (run_path / artifact).open("rb") as stream:
                if evidence[field] != hashlib.file_digest(stream, "sha256").hexdigest():
                    raise ValueError(f"exact receipt evidence changed: {artifact}")
        if not (result["complete"] and result["cold"] and result["everything_ran_fresh"]
                and result["exact_profile_sha256"] == hashlib.sha256(profile_bytes).hexdigest()
                and result["exact_final_controls"] == [
                    "exact.final.go-toolchain-path", "exact.final.go-launcher-path"]
                and not result.get("anchor") and evidence["complete"]
                and not evidence["cpu_leaks"] and not evidence["swap_pages"]
                and not evidence["live_descendants"] and 1 <= evidence["compiler_peak"] <= 4
                and result["run"] == receipt["run"] == run_path.name
                and receipt["status"] == "passed" and receipt["check_class"] == "cold-exact"):
            raise ValueError("missing or incomplete exact receipt")
        return 0


def main() -> int:
    try:
        code = run()
    except (OSError, ValueError, KeyError, TypeError) as error:
        print(f"verify exact cold incomplete: {error}", file=sys.stderr)
        code = 2
    elapsed = time.monotonic_ns() - START
    if elapsed > LIMIT and code == 0:
        code = 124
    print(json.dumps({"schema": "tetra.verify.exact-cold.clock.v1",
                      "elapsed_ns": elapsed, "exit": code}), flush=True)
    return code


if __name__ == "__main__":
    sys.exit(main())
