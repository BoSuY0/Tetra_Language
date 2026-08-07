#!/usr/bin/python3
"""Closed WK-EXE-05 mutation, crash, and isolation campaign."""

import argparse
import hashlib
import json
import os
from pathlib import Path
import subprocess
import sys
import tempfile


CORPUS_RELATIVE = Path(
    ".workflow/tetra-v1-roadmap-ultra-rearchitecture/execution-kernel/"
    "mutation-corpus.v1.json"
)
WORKER_RELATIVE = Path("tools/roadmapexec/mutation-corpus/recovery_worker.go")
CORPUS_DOMAIN = b"tetra-bootstrap-mutation-corpus-v1\x00"
FREEZE_COMMITMENT_DOMAIN = b"tetra-bootstrap-generation-commitment-v2\x00"
MAX_CHILD_OUTPUT = 65536


class CampaignFailure(Exception):
    pass


def reject_duplicates(pairs):
    result = {}
    for key, value in pairs:
        if key in result:
            raise CampaignFailure("DUPLICATE_JSON_KEY")
        result[key] = value
    return result


def canonical(value):
    return json.dumps(
        value, ensure_ascii=False, allow_nan=False, sort_keys=True, separators=(",", ":")
    ).encode("utf-8")


def load_corpus(stage_root):
    path = stage_root / CORPUS_RELATIVE
    payload = path.read_bytes()
    value = json.loads(payload, object_pairs_hook=reject_duplicates)
    if payload != canonical(value) + b"\n":
        raise CampaignFailure("MUTATION_CORPUS_NOT_CANONICAL")
    supplied = value.get("corpus_root_sha256")
    projected = dict(value)
    projected["corpus_root_sha256"] = "0" * 64
    calculated = hashlib.sha256(CORPUS_DOMAIN + canonical(projected)).hexdigest()
    if supplied != calculated:
        raise CampaignFailure("MUTATION_CORPUS_ROOT_MISMATCH")
    cases = value.get("cases")
    if (
        value.get("schema") != "tetra.v1.bootstrap-mutation-corpus.v1"
        or value.get("task_id") != "WK-EXE-05"
        or value.get("runner_argv")
        != [
            "python3",
            "-I",
            "-S",
            "tools/scriptstest/release_v10/roadmap_execution_kernel_test.py",
            "--suite",
            "all",
        ]
        or set(value)
        != {"cases", "corpus_root_sha256", "runner_argv", "schema", "task_id"}
        or not isinstance(cases, list)
        or len(cases) != 85
    ):
        raise CampaignFailure("MUTATION_CORPUS_IDENTITY_MISMATCH")
    if cases != expected_cases():
        raise CampaignFailure("MUTATION_CASE_MANIFEST_MISMATCH")
    return value


def expected_case(identifier, classification, code, checkpoint, postcondition):
    return {
        "checkpoint": checkpoint,
        "class": classification,
        "expected_exit": 23 if classification == "EXCEPTION" else 137,
        "failure_code": code,
        "id": identifier,
        "postcondition": postcondition,
    }


def expected_cases():
    result = []
    exception_points = [
        (f"exception-stage-{index:02d}", f"STAGE_EXCEPTION_{index:02d}")
        for index in range(1, 17)
    ]
    exception_points.append(("exception-journal-prepared", "JOURNAL_PREPARED_EXCEPTION"))
    exception_points.extend(
        (f"exception-prepublish-{index:02d}", f"PREPUBLISH_EXCEPTION_{index:02d}")
        for index in range(1, 17)
    )
    exception_points.extend(
        (
            ("exception-pointer-before", "POINTER_BEFORE_EXCEPTION"),
            ("exception-pointer-after", "POINTER_AFTER_EXCEPTION"),
        )
    )
    exception_points.extend(
        (f"exception-postreplace-{index:02d}", f"POSTREPLACE_EXCEPTION_{index:02d}")
        for index in range(1, 17)
    )
    for index, (checkpoint, code) in enumerate(exception_points, 1):
        result.append(
            expected_case(
                f"EXCEPTION-{index:03d}",
                "EXCEPTION",
                code,
                checkpoint,
                "CANONICAL_STATE_UNCHANGED_V1",
            )
        )
    death_points = [
        (f"death-stage-{index:02d}", f"STAGE_DEATH_{index:02d}")
        for index in range(1, 17)
    ]
    death_points.append(("death-journal-prepared", "JOURNAL_PREPARED_DEATH"))
    death_points.extend(
        (f"death-prepublish-{index:02d}", f"PREPUBLISH_DEATH_{index:02d}")
        for index in range(1, 17)
    )
    for index, (checkpoint, code) in enumerate(death_points, 1):
        result.append(
            expected_case(
                f"PRECOMMIT-DEATH-{index:03d}",
                "PRECOMMIT_DEATH",
                code,
                checkpoint,
                "ALL_OLD_AUTHORITY_V1",
            )
        )
    result.append(
        expected_case(
            "POST-POINTER-DEATH-001",
            "POST_POINTER_DEATH",
            "POST_POINTER_PROCESS_KILLED",
            "death-post-pointer",
            "ALL_NEW_AUTHORITY_V1",
        )
    )
    return result


def invoke(argv, expected, timeout=10):
    process = subprocess.Popen(
        argv,
        stdin=subprocess.DEVNULL,
        stdout=subprocess.PIPE,
        stderr=subprocess.PIPE,
        start_new_session=True,
    )
    try:
        stdout, stderr = process.communicate(timeout=timeout)
    except subprocess.TimeoutExpired:
        os.killpg(process.pid, 9)
        process.communicate()
        raise
    exit_code = process.returncode
    if exit_code < 0:
        exit_code = 128 + (-exit_code)
    if (
        exit_code != expected
        or len(stdout) > MAX_CHILD_OUTPUT
        or len(stderr) > MAX_CHILD_OUTPUT
    ):
        raise CampaignFailure(
            "CHILD_RESULT_MISMATCH:"
            + str(exit_code)
            + ":"
            + stderr[:256].decode("utf-8", "replace")
        )
    try:
        os.killpg(process.pid, 0)
    except ProcessLookupError:
        pass
    except PermissionError as error:
        raise CampaignFailure("DESCENDANT_GROUP_UNPROVEN") from error
    else:
        raise CampaignFailure("DESCENDANT_GROUP_SURVIVED")


def expected_generation(item):
    classification = item["class"]
    if classification == "POST_POINTER_DEATH":
        return "new"
    if classification == "EXCEPTION" and item["checkpoint"] in (
        "exception-pointer-after",
        "exception-postreplace-16",
    ):
        return "new"
    return "old"


def go_environment(cache):
    return {
        "GOCACHE": str(cache),
        "GIT_CONFIG_GLOBAL": "/dev/null",
        "GIT_CONFIG_NOSYSTEM": "1",
        "HOME": "/nonexistent",
        "LC_ALL": "C",
        "PATH": "/usr/bin:/bin",
        "TZ": "UTC",
    }


def generation_commitment(ledger, capsule, report, vector):
    values = []
    for value in (ledger, capsule, report, vector):
        if not isinstance(value, str) or len(value) != 64 or value != value.lower():
            raise CampaignFailure("FREEZE_DIGEST_INVALID")
        try:
            decoded = bytes.fromhex(value)
        except ValueError as error:
            raise CampaignFailure("FREEZE_DIGEST_INVALID") from error
        if len(decoded) != 32:
            raise CampaignFailure("FREEZE_DIGEST_INVALID")
        values.append(decoded)
    return hashlib.sha256(FREEZE_COMMITMENT_DOMAIN + b"".join(values)).hexdigest()


def load_canonical_json(path):
    payload = path.read_bytes()
    value = json.loads(payload, object_pairs_hook=reject_duplicates)
    if payload != canonical(value) + b"\n":
        raise CampaignFailure("FREEZE_OUTPUT_NOT_CANONICAL:" + str(path))
    return value, hashlib.sha256(payload).hexdigest()


def classify_freeze_output_set(present):
    member_keys = {"ledger", "capsule", "report", "inputs", "capsule_tree"}
    if not any(present.values()):
        return "ABSENT_PRE_INTEGRATION"
    if all(present.get(key, False) for key in member_keys) and not present.get("bundle", False):
        return "MEMBERS_DURABLE_PRE_CAPTURE"
    if all(present.values()):
        return "COMPLETE"
    raise CampaignFailure("FREEZE_OUTPUT_SET_PARTIAL")


def run_freeze_suite(repo_root):
    schema_path = repo_root / "docs/contracts/release/v1-roadmap-execution-kernel.v4.schema.json"
    schema = json.loads(schema_path.read_text(encoding="utf-8"), object_pairs_hook=reject_duplicates)
    definitions = schema.get("$defs", {})
    report = definitions.get("BootstrapVerificationReportV2", {}).get("properties", {})
    receipt = definitions.get("BootstrapFreezeReceiptV2", {}).get("properties", {})
    inputs_schema = definitions.get("BootstrapTrustInputsV1", {}).get("properties", {})
    bundle_schema = definitions.get("BootstrapTrustBundleV2", {}).get("properties", {})
    if (
        report.get("exception_checkpoint_count", {}).get("const") != 51
        or report.get("precommit_death_checkpoint_count", {}).get("const") != 33
        or report.get("post_pointer_death_case_count", {}).get("const") != 1
        or receipt.get("boundary_state", {}).get("const") != "BOOTSTRAP_TRUST_READY"
        or receipt.get("product_dispatch_enabled", {}).get("const") is not True
        or inputs_schema.get("schema", {}).get("const") != "tetra.v1.roadmap-bootstrap-trust-inputs.v1"
        or bundle_schema.get("schema", {}).get("const") != "tetra.v1.roadmap-bootstrap-trust-bundle.v2"
    ):
        raise CampaignFailure("FREEZE_SUCCESSOR_SCHEMA_MISMATCH")
    vector = generation_commitment("11" * 32, "22" * 32, "33" * 32, "44" * 32)
    if vector != "05ea6fdb284fddaaa65244a90405de03c7d44861f475000c55e5d1a8cf1221c2":
        raise CampaignFailure("FREEZE_COMMITMENT_VECTOR_MISMATCH")

    root = repo_root / CORPUS_RELATIVE.parent
    paths = {
        "ledger": root / "source-digest-ledger.v1.json",
        "capsule": root / "tool-capsule.v1.json",
        "report": root / "verification-report.v1.json",
        "inputs": root / "bootstrap-trust-inputs.v1.json",
        "bundle": root / "bootstrap-trust-bundle.v2.json",
    }
    present = {key: path.exists() for key, path in paths.items()}
    capsule_tree = repo_root / "tools/roadmapexec/capsule"
    present["capsule_tree"] = capsule_tree.exists()
    artifact_state = classify_freeze_output_set(present)
    if artifact_state == "ABSENT_PRE_INTEGRATION":
        return {"artifact_state": artifact_state, "schema": "tetra.v1.bootstrap-freeze-test-summary.v1", "verdict": "PASS"}

    ledger, ledger_sha = load_canonical_json(paths["ledger"])
    capsule, capsule_sha = load_canonical_json(paths["capsule"])
    verification, report_sha = load_canonical_json(paths["report"])
    inputs, inputs_sha = load_canonical_json(paths["inputs"])
    if (
        ledger.get("schema") != "tetra.v1.roadmap-bootstrap-source-digest-ledger.v1"
        or capsule.get("schema") != "tetra.v1.tool-capsule.v1"
        or len(capsule.get("executables", [])) < 8
        or verification.get("schema") != "tetra.v1.roadmap-bootstrap-verification-report.v2"
        or verification.get("source_digest_ledger_sha256") != ledger_sha
        or verification.get("tool_capsule_sha256") != capsule_sha
        or inputs.get("schema") != "tetra.v1.roadmap-bootstrap-trust-inputs.v1"
    ):
        raise CampaignFailure("FREEZE_OUTPUT_BINDING_MISMATCH")
    entries = inputs.get("entries", [])
    if len(entries) != 6 or [row.get("sequence_u64") for row in entries] != ["1", "2", "3", "4", "5", "6"]:
        raise CampaignFailure("FREEZE_TRUST_INPUT_ORDER_MISMATCH")
    if [row.get("sha256") for row in entries[:3]] != [ledger_sha, capsule_sha, report_sha]:
        raise CampaignFailure("FREEZE_TRUST_INPUT_BINDING_MISMATCH")
    if any("freeze-receipt" in row.get("locator", "") for row in entries):
        raise CampaignFailure("FREEZE_FUTURE_POINTER_INPUT_FORBIDDEN")
    object_ids = {row.get("object_id") for row in capsule.get("objects", [])}
    if len(object_ids) != len(capsule.get("objects", [])):
        raise CampaignFailure("FREEZE_CAPSULE_OBJECT_DUPLICATE")
    for executable in capsule.get("executables", []):
        closure = (
            executable.get("dependency_object_ids", [])
            + executable.get("subprocess_executable_ids", [])
            + executable.get("configuration_object_ids", [])
            + [executable.get("ca_bundle_object_id")]
        )
        if executable.get("interpreter_or_loader_id") is not None:
            closure.append(executable["interpreter_or_loader_id"])
        if any(item not in object_ids for item in closure):
            raise CampaignFailure("FREEZE_CAPSULE_CLOSURE_MISSING")
    if artifact_state == "MEMBERS_DURABLE_PRE_CAPTURE":
        return {"artifact_state": artifact_state, "schema": "tetra.v1.bootstrap-freeze-test-summary.v1", "verdict": "PASS"}

    bundle, _ = load_canonical_json(paths["bundle"])
    if (
        bundle.get("schema") != "tetra.v1.roadmap-bootstrap-trust-bundle.v2"
        or bundle.get("trust_inputs_sha256") != inputs_sha
        or bundle.get("trust_input_root_sha256") != inputs.get("trust_input_root_sha256")
    ):
        raise CampaignFailure("FREEZE_OUTPUT_BINDING_MISMATCH")
    return {"artifact_state": artifact_state, "schema": "tetra.v1.bootstrap-freeze-test-summary.v1", "verdict": "PASS"}


def build_recovery_worker(stage_root, repo_root):
    staged_source = stage_root / WORKER_RELATIVE
    repository_source = repo_root / WORKER_RELATIVE
    if (
        not staged_source.is_file()
        or staged_source.is_symlink()
        or not repository_source.is_file()
        or repository_source.is_symlink()
        or staged_source.read_bytes() != repository_source.read_bytes()
    ):
        raise CampaignFailure("MUTATION_WORKER_INVALID")
    recovery_source = repo_root / "tools/internal/v1roadmapexec/recovery/recovery.go"
    binding = hashlib.sha256(
        staged_source.read_bytes() + recovery_source.read_bytes()
    ).hexdigest()
    worker = Path(
        "/home/tetra/.cache/tetra-language/wk-exe-05-recovery-worker-" + binding[:16]
    )
    cache = Path("/home/tetra/.cache/tetra-language/go-build-wk-exe-05-harness")
    cache.mkdir(mode=0o700, parents=True, exist_ok=True)
    completed = subprocess.run(
        [
            "/usr/bin/go",
            "build",
            "-trimpath",
            "-buildvcs=false",
            "-o",
            str(worker),
            str(repository_source),
        ],
        cwd=repo_root,
        stdin=subprocess.DEVNULL,
        stdout=subprocess.PIPE,
        stderr=subprocess.PIPE,
        timeout=300,
        check=False,
        env=go_environment(cache),
        start_new_session=True,
    )
    if (
        completed.returncode != 0
        or completed.stdout
        or len(completed.stderr) > MAX_CHILD_OUTPUT
        or not worker.is_file()
        or worker.is_symlink()
        or worker.stat().st_mode & 0o111 == 0
    ):
        raise CampaignFailure(
            "MUTATION_WORKER_BUILD_REJECTED:"
            + str(completed.returncode)
            + ":"
            + completed.stderr[:256].decode("utf-8", "replace")
        )
    return worker


def run_mutation_cases(stage_root, repo_root, corpus):
    worker = build_recovery_worker(stage_root, repo_root)
    seen = set()
    counts = {"EXCEPTION": 0, "PRECOMMIT_DEATH": 0, "POST_POINTER_DEATH": 0}
    for item in corpus["cases"]:
        identifier = item.get("id")
        checkpoint = item.get("checkpoint")
        classification = item.get("class")
        if (
            not isinstance(identifier, str)
            or identifier in seen
            or not isinstance(checkpoint, str)
            or classification not in counts
            or item.get("expected_exit") not in (23, 137)
        ):
            raise CampaignFailure("MUTATION_CASE_INVALID")
        seen.add(identifier)
        try:
            with tempfile.TemporaryDirectory(prefix="tetra-wk-exe-05-") as temporary:
                base = Path(temporary) / "campaign"
                invoke(
                    [str(worker), "--action", "prepare", "--base", str(base)],
                    0,
                )
                kind = "exception" if classification == "EXCEPTION" else "death"
                invoke(
                    [
                        str(worker),
                        "--action",
                        "run",
                        "--base",
                        str(base),
                        "--kind",
                        kind,
                        "--checkpoint",
                        checkpoint,
                    ],
                    item["expected_exit"],
                )
                invoke(
                    [
                        str(worker),
                        "--action",
                        "recover",
                        "--base",
                        str(base),
                        "--expect",
                        expected_generation(item),
                    ],
                    0,
                )
                if (base / "transaction").exists():
                    raise CampaignFailure("TRANSACTION_ROOT_SURVIVED")
        except CampaignFailure as error:
            raise CampaignFailure(identifier + ":" + str(error)) from error
        counts[classification] += 1
    if counts != {"EXCEPTION": 51, "PRECOMMIT_DEATH": 33, "POST_POINTER_DEATH": 1}:
        raise CampaignFailure("MUTATION_CASE_COUNT_MISMATCH")
    return counts


def run_security_suites(repo_root):
    go = Path("/usr/bin/go")
    if not go.is_file():
        raise CampaignFailure("GO_TOOLCHAIN_ABSENT")
    cache = Path("/home/tetra/.cache/tetra-language/go-build-wk-exe-05-harness")
    cache.mkdir(mode=0o700, parents=True, exist_ok=True)
    environment = go_environment(cache)
    commands = (
        (
            str(go),
            "test",
            "-buildvcs=false",
            "./tools/internal/v1roadmapexec/runner",
            "-run",
            "ConfinementSpecRejects|ConfinementProbe|QuotaABI|ReadOnlyBind|Seccomp",
            "-count=1",
        ),
        (
            str(go),
            "test",
            "-buildvcs=false",
            "./tools/internal/v1roadmapexec/broker",
            "./tools/internal/v1roadmapexec/proxy",
            "./tools/internal/v1roadmapexec/recovery",
            "./tools/internal/v1roadmapexec/gitcapture",
            "./tools/internal/v1roadmapexec/scheduler",
            "-count=1",
        ),
    )
    for command in commands:
        completed = subprocess.run(
            command,
            cwd=repo_root,
            stdin=subprocess.DEVNULL,
            stdout=subprocess.PIPE,
            stderr=subprocess.PIPE,
            timeout=300,
            check=False,
            env=environment,
            start_new_session=True,
        )
        combined = completed.stdout + completed.stderr
        if (
            completed.returncode != 0
            or b"SKIP" in combined
            or b"[no tests to run]" in combined
            or len(combined) > MAX_CHILD_OUTPUT
        ):
            raise CampaignFailure(
                "SECURITY_SUITE_REJECTED:"
                + str(completed.returncode)
                + ":"
                + combined[:256].decode("utf-8", "replace")
            )


def stage_root_from_script():
    script = Path(__file__).resolve()
    if script.is_symlink():
        raise CampaignFailure("HARNESS_SYMLINK_FORBIDDEN")
    return script.parents[3]


def main():
    parser = argparse.ArgumentParser()
    parser.add_argument("--suite", choices=("mutation", "freeze", "all"), required=True)
    args = parser.parse_args()
    try:
        repo_root = Path.cwd().resolve()
        if args.suite == "freeze":
            sys.stdout.buffer.write(canonical(run_freeze_suite(repo_root)) + b"\n")
            return 0
        stage_root = stage_root_from_script()
        corpus = load_corpus(stage_root)
        counts = run_mutation_cases(stage_root, repo_root, corpus)
        if args.suite == "all":
            run_security_suites(repo_root)
        summary = {
            "corpus_root_sha256": corpus["corpus_root_sha256"],
            "exception_count": counts["EXCEPTION"],
            "failure_codes": [],
            "post_pointer_death_count": counts["POST_POINTER_DEATH"],
            "precommit_death_count": counts["PRECOMMIT_DEATH"],
            "schema": "tetra.v1.bootstrap-mutation-summary.v1",
            "task_id": "WK-EXE-05",
            "verdict": "PASS",
        }
        sys.stdout.buffer.write(canonical(summary) + b"\n")
        return 0
    except (CampaignFailure, OSError, ValueError, subprocess.TimeoutExpired) as error:
        sys.stderr.write("MUTATION_CAMPAIGN_REJECTED:" + str(error) + "\n")
        return 23


if __name__ == "__main__":
    sys.exit(main())
