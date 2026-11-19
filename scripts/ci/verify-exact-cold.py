#!/usr/bin/env python3
import time

START = time.monotonic_ns()
LIMIT = 300_000_000_000

import hashlib
import fcntl
import json
import os
from pathlib import Path
import platform
import re
import secrets
import signal
import subprocess
import sys
import tempfile


def signal_child(fd, signum):
    try:
        signal.pidfd_send_signal(fd, signum)
    except ProcessLookupError:
        pass


def checked_teardown(scratch, run_key, before_deadline):
    raw = (Path(scratch) / "scope-teardown.json").read_bytes()
    cleanup = json.loads(raw)
    uid = os.geteuid()
    unit = "tetraverify-exact-" + run_key.replace("-", "") + ".scope"
    scope = (Path("/sys/fs/cgroup/user.slice") / f"user-{uid}.slice" /
             f"user@{uid}.service" / "app.slice" / unit)
    if not (cleanup["schema"] == "tetra.verify.exact-control.v1"
            and cleanup["id"] == "exact.control.scope-teardown"
            and cleanup["run_key"] == run_key and cleanup["scope_removed"]
            and cleanup["anchor_wait_status"] == 0 and cleanup["anchor_exited"]
            and cleanup["scope_inode"] > 0 and cleanup["control_cpus"]
            and START <= cleanup["started_ns"] <= cleanup["ended_ns"]
            and (not before_deadline or cleanup["ended_ns"] <= START + LIMIT)
            and cleanup["cold_start_ns"] == START and cleanup["deadline_ns"] == START + LIMIT
            and not os.path.lexists(scope)):
        raise ValueError("owned exact scope removal and reaping were not proved")
    return raw


def source_commit(root):
    directory = root / ".git"
    if directory.is_file():
        pointer = directory.read_text().strip()
        if not pointer.startswith("gitdir: "):
            raise ValueError("exact source has an invalid Git directory pointer")
        directory = (root / pointer.removeprefix("gitdir: ")).resolve(strict=True)
    head = (directory / "HEAD").read_text().strip()
    if head.startswith("ref: "):
        ref = head.removeprefix("ref: ")
        if not ref.startswith("refs/heads/") or any(
                part in ("", ".", "..") for part in ref.split("/")):
            raise ValueError("exact source has an unsupported Git head reference")
        common_file = directory / "commondir"
        common = ((directory / common_file.read_text().strip()).resolve(strict=True)
                  if common_file.is_file() else directory)
        loose = common / ref
        if loose.is_file():
            head = loose.read_text().strip()
        else:
            with (common / "packed-refs").open() as pack:
                head = next((line.split()[0] for line in pack
                             if line.rstrip().endswith(" " + ref)), "")
    if not re.fullmatch("[0-9a-f]{40}", head):
        raise ValueError("exact source does not resolve to one Git commit")
    return head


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
    if not (root / ".codegraph-tool").is_dir():
        problems.append("checkout-bound graph prerequisite missing: .codegraph-tool")
    for name in ("graphify-out", ".codegraph"):
        if os.path.lexists(root / name):
            problems.append(f"exact graph output must start absent: {name}")
    socket = root / ".cache/v/1/.cache/a-1234567890/docs/socket"
    if len(os.fsencode(socket)) >= 108:
        problems.append(f"sealed slot exceeds Unix socket path limit: {socket}")
    adapter = root / "scripts/ci/verify-exact-keeper.py"
    policy = root / "scripts/ci/test-exact-admission.json"
    if any(item.is_symlink() or not item.is_file() for item in (adapter, policy)):
        problems.append("kernel-backed exact admission and live-only routing are not wired to "
                        "a verified compiler-provenance launcher")
    if problems:
        for problem in problems:
            print(f"verify exact cold incomplete: {problem}", file=sys.stderr)
        return 4
    if not hasattr(os, "pidfd_open") or not hasattr(signal, "pidfd_send_signal"):
        raise ValueError("checked exact cleanup authority is unavailable")
    scratch = tempfile.mkdtemp(prefix="verify-exact-launch-", dir=root / ".cache")
    output = Path(scratch) / "run-path"
    source = source_commit(root)
    data = adapter.read_bytes()
    if not 0 < len(data) <= 1 << 20:
        raise ValueError("exact keeper source is not bounded")
    source_fd = os.memfd_create("tetra-exact-keeper", os.MFD_CLOEXEC | os.MFD_ALLOW_SEALING)
    try:
        with os.fdopen(os.dup(source_fd), "wb") as stream:
            stream.write(data)
        fcntl.fcntl(source_fd, fcntl.F_ADD_SEALS,
                    fcntl.F_SEAL_WRITE | fcntl.F_SEAL_GROW |
                    fcntl.F_SEAL_SHRINK | fcntl.F_SEAL_SEAL)
        run_key = time.strftime("%Y%m%dT%H%M%S", time.gmtime()) + "-" + secrets.token_hex(8)
        args = ["/usr/bin/python3", "-I", "-B", f"/proc/self/fd/{source_fd}",
                str(root), scratch, run_key, source, str(START),
                str(START + LIMIT), str(output)]
        remaining = (START + LIMIT - time.monotonic_ns()) / 1e9
        if remaining <= 0:
            return 124
        with subprocess.Popen(args, cwd=root, start_new_session=True,
                              pass_fds=(source_fd,)) as process:
            fd = os.pidfd_open(process.pid)
            try:
                code = process.wait(timeout=remaining)
            except (subprocess.TimeoutExpired, KeyboardInterrupt):
                signal_child(fd, signal.SIGTERM)
                try:
                    process.wait(timeout=8)
                except subprocess.TimeoutExpired:
                    signal_child(fd, signal.SIGKILL)
                    process.wait(timeout=2)
                try:
                    checked_teardown(scratch, run_key, False)
                except (OSError, ValueError, LookupError, TypeError) as error:
                    print(f"exact timeout, scope cleanup unproved: {error}; receipts: {scratch}",
                          file=sys.stderr)
                    return 2
                print(f"exact timeout, keeper reaped and owned scope gone: {scratch}",
                      file=sys.stderr)
                return 124
            finally:
                os.close(fd)
    finally:
        os.close(source_fd)
    if code != 0:
        print(f"exact refusal: retained custody receipts in {scratch}", file=sys.stderr)
        return code if code > 0 else 128 - code
    run_path = Path(output.read_text().strip()).resolve(strict=True)
    if (run_path.parent != (root / ".cache/verify/runs").resolve(strict=True) or
            run_path.name != run_key):
        raise ValueError("exact receipt is outside the canonical run directory")
    result = json.loads((run_path / "full.json").read_bytes())
    receipt = json.loads((run_path / "receipt.json").read_bytes())
    evidence = result["exact_admission"]
    raw_scopes = (run_path / "exact-scopes.json").read_bytes()
    if evidence["scope_ledger_sha256"] != hashlib.sha256(raw_scopes).hexdigest():
        raise ValueError("exact scope receipt changed after validation")
    scopes = json.loads(raw_scopes)
    first = scopes["jobs"][0]["ExactMeter"]
    boot = first["bootstrap"]
    if not (first["job"] == "exact.setup.verifier-bootstrap" and first["run_key"] == run_key
            and first["admitted"] == 1 and first["released"] == 2
            and boot == scopes["summary"]["bootstrap"]
            and boot["cold_start_ns"] == START and boot["deadline_ns"] == START + LIMIT):
        raise ValueError("scope evidence does not start on the current cold clock")
    if scopes["compiler_ledger_sha256"] != evidence["compiler_ledger_sha256"] or (
            scopes["compiler_inventory_sha256"] != evidence["compiler_inventory_sha256"]):
        raise ValueError("metered compiler ledger digest does not match the exact receipt")
    raw_cleanup = checked_teardown(scratch, run_key, True)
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
    with (run_path / "exact-scope-teardown.json").open("xb") as stream:
        stream.write(raw_cleanup)
    return 0


def main() -> int:
    try:
        code = run()
    except (OSError, ValueError, LookupError, TypeError) as error:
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
