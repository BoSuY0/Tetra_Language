#!/usr/bin/env python3
import time

START = time.monotonic_ns()
LIMIT = 300_000_000_000

import argparse
import hashlib
import json
import os
from pathlib import Path
import platform
import re
import runpy
import stat
import sys
import tempfile


def load_policy(path, expected):
    if not re.fullmatch("[0-9a-f]{64}", expected):
        raise ValueError("supply the reviewed exactKeeperPolicy SHA-256")
    fd = os.open(path, os.O_RDONLY | os.O_NOFOLLOW | os.O_NONBLOCK)
    with os.fdopen(fd, "rb") as stream:
        info = os.fstat(stream.fileno())
        if not stat.S_ISREG(info.st_mode) or not 0 < info.st_size <= 32768:
            raise ValueError("keeper control policy is not a small regular file")
        raw = stream.read(32769)
    if hashlib.sha256(raw).hexdigest() != expected:
        raise ValueError("keeper control policy differs from the reviewed bytes")
    return raw


def check_meter(scratch, mode, run):
    raw = (scratch / "keeper-control-meter.json").read_bytes()
    meter = json.loads(raw)
    jobs = [item["ExactMeter"] for item in meter["jobs"]]
    wanted = [
        ("exact.setup.verifier-bootstrap", "keeper-work", "work", 1, 2),
        ("exact.control.keeper-inert-work", "keeper-work", "work", 3, 4),
        ("exact.control.keeper-inert-quiet", "keeper-quiet", "quiet", 6, 7),
    ]
    if not (meter["schema"] == "tetra.verify.keeper-control-meter.v1"
            and meter["mode"] == mode and meter["run_key"] == run and meter["reconciled"]
            and meter["summary"]["scope_removed"] and meter["summary"]["quiet_barrier"] == 5
            and [(j["job"], j["lane"], j["phase"], j["admitted"], j["released"])
                 for j in jobs] == wanted
            and all(j["run_key"] == run for j in jobs)):
        raise ValueError("keeper control did not reconcile the declared live job roster")
    boot = jobs[0]["bootstrap"]
    if not (boot == meter["summary"]["bootstrap"] and boot["cold_start_ns"] == START
            and boot["deadline_ns"] == START + LIMIT):
        raise ValueError("keeper control lost the original live job-1 evidence")
    return raw, boot


def check_negative_copies(scratch, checked_teardown, raw, run, keeper_pid):
    passed = []
    for name in ("missing-verifier-wait-status", "changed-scope-inode", "only-pending-receipt"):
        case = scratch / name
        case.mkdir(mode=0o700)
        for item in ("bootstrap-proof.json", "bootstrap-custody.json"):
            (case / item).write_bytes((scratch / item).read_bytes())
        terminal = json.loads(raw)
        if name == "missing-verifier-wait-status":
            del terminal["verifier"]["wait_status"]
        if name == "changed-scope-inode":
            terminal["scope"]["scope_inode"] += 1
        file = "scope-teardown.pending" if name == "only-pending-receipt" else "scope-teardown.json"
        (case / file).write_text(json.dumps(terminal))
        try:
            checked_teardown(case, run, keeper_pid, False, start_ns=START, limit_ns=LIMIT)
        except KeyError as error:
            if name != "missing-verifier-wait-status" or error.args != ("wait_status",):
                raise
        except ValueError as error:
            if name != "changed-scope-inode" or "owned exact scope" not in str(error):
                raise
        except FileNotFoundError as error:
            if name != "only-pending-receipt" or Path(error.filename).name != "scope-teardown.json":
                raise
        else:
            raise ValueError(f"keeper control accepted terminal receipt mutation: {name}")
        passed.append(name)
    return passed


def main():
    parser = argparse.ArgumentParser(description="Run the isolated real keeper bootstrap control")
    parser.add_argument("--after-grant", action="store_true", required=True)
    parser.add_argument("--source", required=True)
    parser.add_argument("--policy", required=True, type=Path)
    parser.add_argument("--policy-sha256", required=True)
    parser.add_argument("--late-failure", action="store_true")
    args = parser.parse_args()
    root = Path(__file__).resolve().parents[2]
    if platform.system() != "Linux" or platform.machine() != "x86_64":
        raise ValueError("keeper control needs Linux amd64")
    shared = runpy.run_path(str(root / "scripts/ci/verify-exact-cold.py"))
    keeper_path = root / "scripts/ci/verify-exact-keeper.py"
    keeper = runpy.run_path(str(keeper_path))
    if (args.source != shared["source_commit"](root)
            or not re.fullmatch("[0-9a-f]{40}", args.source)):
        raise ValueError("checkout does not match the reviewed control source")
    if os.path.lexists(root / "scripts/ci/test-exact-admission.json"):
        raise ValueError("keeper control must not coexist with a production admission policy")
    profile = json.loads((root / "scripts/ci/test-exact-cold.json").read_bytes())
    if not profile["unresolved"]:
        raise ValueError("keeper control expects the production profile to remain unresolved")
    raw_policy = load_policy(args.policy, args.policy_sha256)
    scratch = Path(tempfile.mkdtemp(prefix="verify-exact-keeper-control-", dir=root / ".cache"))
    print(f"Test-owned keeper control receipts: {scratch}", flush=True)
    (scratch / "keeper-control-policy.json").write_bytes(raw_policy)
    mode = "keeper-control-late-failure" if args.late_failure else "keeper-control"
    expected_exit = 42 if args.late_failure else 0
    code, run, keeper_pid = shared["launch_keeper"](
        root, str(scratch), keeper_path, START, LIMIT, mode)
    if code != expected_exit or keeper_pid is None:
        raise ValueError(f"keeper exited {code}; expected test arm exit {expected_exit}")
    meter, boot = check_meter(scratch, mode, run)
    checked = shared["checked_teardown"]
    terminal = checked(scratch, run, keeper_pid, not args.late_failure, boot,
                       start_ns=START, limit_ns=LIMIT)
    receipt = json.loads(terminal)
    child = receipt["verifier"]
    proof = (scratch / "bootstrap-proof.json").read_bytes()
    if not (receipt["acknowledged"] and child["wait_status"] == expected_exit
            and receipt["scope"]["scope_launcher_wait_status"] == 0
            and receipt["ended_ns"] <= START + LIMIT
            and boot["proof_sha256"] == hashlib.sha256(proof).hexdigest()):
        raise ValueError("test arm did not prove expected direct-child status and original custody")
    negatives = check_negative_copies(scratch, checked, terminal, run, keeper_pid)
    if args.late_failure:
        try:
            checked(scratch, run, keeper_pid, True, boot, start_ns=START, limit_ns=LIMIT)
        except ValueError as error:
            if "on the original clock" not in str(error):
                raise
        else:
            raise ValueError("real nonzero verifier exit accepted as successful cleanup")
    if (time.monotonic_ns() >= START + LIMIT or os.path.lexists(scratch / "run-path")):
        raise ValueError("keeper-control deadline expired or a production pointer was produced")
    result = dict(schema="tetra.verify.keeper-control.v1", run_key=run, mode=mode,
                  status="expected-verifier-failure" if args.late_failure else "passed",
                  source=args.source, policy_sha256=args.policy_sha256, verifier_exit=expected_exit,
                  meter_sha256=hashlib.sha256(meter).hexdigest(),
                  teardown_sha256=hashlib.sha256(terminal).hexdigest(),
                  clock_start_ns=START, clock_deadline_ns=START + LIMIT,
                  observed_elapsed_ns=time.monotonic_ns() - START,
                  receipt_fixture_rejections=negatives)
    receipt_path = scratch / "keeper-control-result.json"
    keeper["atomic_receipt"](receipt_path, result)
    if time.monotonic_ns() >= START + LIMIT:
        receipt_path.unlink()
        raise ValueError("keeper-only receipt publication exceeded its original clock")
    print(json.dumps(result, separators=(",", ":")), flush=True)
    return 0


if __name__ == "__main__":
    try:
        sys.exit(main())
    except (OSError, ValueError, LookupError, TypeError) as error:
        print(f"verify keeper control incomplete: {error}", file=sys.stderr)
        sys.exit(4)
