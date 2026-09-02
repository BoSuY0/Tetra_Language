#!/usr/bin/env python3
"""Render V113 with phase-correct P16 backfill authority."""

from __future__ import annotations

import argparse
import copy
import gc
import hashlib
import importlib.util
import json
import os
from pathlib import Path, PurePosixPath
import shutil
import tempfile
from typing import Any


class ValidationFailure(RuntimeError):
    """The V113 successor is partial, stale, or authority-incompatible."""


ROOT = Path(__file__).resolve().parents[3]
V112_MODULE_PATH = ROOT / "scripts/release/v1_0/product_orchestration_v112.py"
V112_POINTER = "docs/contracts/release/v1-authority-manifest.v112.json"
V112_POINTER_SHA256 = (
    "8da3761823f82484775d738ad61aba9029bf53224eb7c24e54469a0539f45fac"
)
V112_SOURCE_COMMIT = "04f899b9119700a2c074a3045d2b8a42304f1638"
SUCCESSOR_PATH = (
    "docs/architecture/actor_filesystem_backfill_phase_successor_v1.md"
)
TASK_ID = "V1-077"
SOURCE_PHASE_ID = "V1-077#implementation"
BACKFILL = "reports/v1_0/actors/actor-structured-p16-backfill.json"
PREDECESSOR = "reports/v1_0/actors/actor-structured-concurrency.json"
FILESYSTEM_CONTRACT = "docs/contracts/actors/actor-filesystem.v1.json"
SCOPED_SCHEMA = "tetra.v1.roadmap.proof-cases.v113"
GLOBAL_SCHEMA = "tetra.v1.roadmap.proof-case-manifest.v113"
V112_OUTPUT_ORDER = (
    "docs/contracts/release/v1-roadmap-task-graph.v112.json",
    "docs/contracts/release/v1-roadmap-task-io.v112.json",
    "docs/contracts/release/v1-external-capabilities.v111.json",
    "docs/contracts/release/v1-roadmap-evidence-contracts.v111.json",
    "docs/contracts/release/v1-roadmap-proof-modules.v112.json",
    "docs/contracts/release/v1-roadmap-proof-cases.v112.json",
    "docs/contracts/release/v1-roadmap-invalidation-dag.v114.json",
    "docs/contracts/release/v1-roadmap-coverage.v112.json",
    "docs/contracts/release/v1-roadmap-local-output-catalog.v111.json",
    "docs/contracts/release/v1-roadmap-authority-registry.v112.json",
    "docs/contracts/release/v1-roadmap-output-content-registry.v111.json",
    "docs/contracts/release/v1-roadmap-generation-closure.v110.json",
    (
        "docs/plans/2026-08-26-tetra-v1-product-orchestration-v112-"
        "native-prefix-readiness-authority-successor.md"
    ),
    "docs/contracts/release/v1-roadmap-proof-cases-v1-023i.v112.json",
    V112_POINTER,
)
OUTPUT_ORDER = (
    "docs/contracts/release/v1-roadmap-task-graph.v113.json",
    "docs/contracts/release/v1-roadmap-task-io.v113.json",
    "docs/contracts/release/v1-external-capabilities.v112.json",
    "docs/contracts/release/v1-roadmap-evidence-contracts.v112.json",
    "docs/contracts/release/v1-roadmap-proof-modules.v113.json",
    "docs/contracts/release/v1-roadmap-proof-cases.v113.json",
    "docs/contracts/release/v1-roadmap-invalidation-dag.v115.json",
    "docs/contracts/release/v1-roadmap-coverage.v113.json",
    "docs/contracts/release/v1-roadmap-local-output-catalog.v112.json",
    "docs/contracts/release/v1-roadmap-authority-registry.v113.json",
    "docs/contracts/release/v1-roadmap-output-content-registry.v112.json",
    "docs/contracts/release/v1-roadmap-generation-closure.v111.json",
    (
        "docs/plans/2026-08-26-tetra-v1-product-orchestration-v113-"
        "p16-backfill-phase-authority-successor.md"
    ),
    "docs/contracts/release/v1-roadmap-proof-cases-v1-023i.v113.json",
    "docs/contracts/release/v1-authority-manifest.v113.json",
)
ACTIVE_POINTER = OUTPUT_ORDER[-1]
SCOPED_PROOF_CASES_PATH = OUTPUT_ORDER[13]
V112_TEST_PATH = (
    "tools/scriptstest/release_v10/"
    "product_orchestration_v112_native_prefix_readiness_authority_"
    "successor_test.py"
)
V113_TEST_PATH = (
    "tools/scriptstest/release_v10/"
    "product_orchestration_v113_p16_backfill_phase_authority_"
    "successor_test.py"
)
SOURCE_PATHS = tuple(
    sorted(
        (
            V112_POINTER,
            "scripts/release/v1_0/product_orchestration_v112.py",
            "scripts/release/v1_0/validate-v1-roadmap-v112.py",
            V112_TEST_PATH,
            "scripts/release/v1_0/product_orchestration_v113.py",
            "scripts/release/v1_0/validate-v1-roadmap-v113.py",
            V113_TEST_PATH,
            SUCCESSOR_PATH,
            FILESYSTEM_CONTRACT,
        )
    )
)
BACKFILL_SCRIPT = """\
import copy
import hashlib
import json
import os
from pathlib import Path
import subprocess
import sys

EXPECTED_ENVELOPE_KEYS = {
    "abi_bindings",
    "argv",
    "decision_bindings",
    "envelope_root_sha256",
    "environment_bindings",
    "nonclaims",
    "outputs",
    "parent_evidence_sha256",
    "producer_identity",
    "profile_bindings",
    "raw_evidence_root_sha256",
    "run_id",
    "schema",
    "schema_bindings",
    "scoped_input_root_sha256",
    "source_commit",
    "source_tree_sha256",
    "source_worktree_clean",
    "task_id",
    "toolchain_bindings",
    "verdict",
}

def reject_duplicate_keys(pairs):
    value = {}
    for key, item in pairs:
        if key in value:
            raise ValueError("duplicate JSON key: " + key)
        value[key] = item
    return value

def canonical_bytes(value):
    return json.dumps(
        value, ensure_ascii=False, separators=(",", ":"), sort_keys=True
    ).encode("utf-8")

def is_sha256(value):
    return (
        isinstance(value, str)
        and len(value) == 64
        and all(character in "0123456789abcdef" for character in value)
    )

if len(sys.argv) != 4:
    raise SystemExit("expected predecessor, filesystem contract, and output")
subprocess.run(
    [
        "go", "test", "-buildvcs=false", "./compiler/...",
        "-run", "BlockingIO|PathPermission", "-count=1",
    ],
    check=True,
)
predecessor_path = Path(sys.argv[1])
contract_path = Path(sys.argv[2])
output_path = Path(sys.argv[3])
predecessor_raw = predecessor_path.read_bytes()
predecessor = json.loads(predecessor_raw, object_pairs_hook=reject_duplicate_keys)
if (
    set(predecessor) != EXPECTED_ENVELOPE_KEYS
    or predecessor.get("schema") != "tetra.release.evidence-envelope.v1"
    or predecessor.get("task_id") != "V1-066E"
    or predecessor.get("producer_identity") != "V1-066E/producer"
    or predecessor.get("source_worktree_clean") is not True
    or predecessor.get("verdict") != "PASS"
):
    raise SystemExit("V1-066E evidence envelope is not accepted")
if predecessor_raw != canonical_bytes(predecessor):
    raise SystemExit("V1-066E evidence envelope is not canonical JSON")
if not all(
    is_sha256(predecessor.get(field))
    for field in (
        "source_tree_sha256",
        "scoped_input_root_sha256",
        "raw_evidence_root_sha256",
        "envelope_root_sha256",
    )
):
    raise SystemExit("V1-066E evidence digest field is invalid")
if (
    not isinstance(predecessor.get("source_commit"), str)
    or len(predecessor["source_commit"]) != 40
    or any(
        character not in "0123456789abcdef"
        for character in predecessor["source_commit"]
    )
):
    raise SystemExit("V1-066E source commit is invalid")
root_input = copy.deepcopy(predecessor)
expected_root = root_input["envelope_root_sha256"]
root_input["envelope_root_sha256"] = "0" * 64
observed_root = hashlib.sha256(
    b"tetra-evidence-envelope-v1\\0" + canonical_bytes(root_input)
).hexdigest()
if observed_root != expected_root:
    raise SystemExit("V1-066E evidence envelope root is invalid")
contract_raw = contract_path.read_bytes()
contract = json.loads(contract_raw, object_pairs_hook=reject_duplicate_keys)
if (
    contract.get("schema") != "tetra.actor.filesystem.v1"
    or contract.get("task_id") != "V1-077"
    or contract.get("structured_backfill", {}).get("provisional_report")
    != sys.argv[1]
    or contract.get("structured_backfill", {}).get("backfill") != sys.argv[3]
    or contract.get("structured_backfill", {}).get("provisional_report_mutable")
    is not False
):
    raise SystemExit("filesystem backfill contract is not accepted")
operations = ["OPENAT2", "PREAD", "PWRITE", "FSYNC", "FSTAT", "CLOSE"]
contract_operations = [row.get("name") for row in contract.get("operations", [])]
if contract_operations != operations:
    raise SystemExit("filesystem operation set drifted")
document = {
    "filesystem_contract": {
        "locator": sys.argv[2],
        "sha256": hashlib.sha256(contract_raw).hexdigest(),
    },
    "nonclaims": [
        "FILESYSTEM_IO_ROWS_ONLY",
        "NO_RESTAMP_OR_REPLACEMENT_OF_V1_066E",
    ],
    "predecessor": {
        "locator": sys.argv[1],
        "sha256": hashlib.sha256(predecessor_raw).hexdigest(),
        "state": "IMMUTABLE_INPUT",
    },
    "predecessor_mutated": False,
    "row_count": len(operations),
    "rows": [
        {
            "operation": operation,
            "ordinal_u64": str(ordinal),
            "scope": "FILESYSTEM_IO",
        }
        for ordinal, operation in enumerate(operations, start=1)
    ],
    "schema": "tetra.actors.actor-structured-p16-backfill.v1",
    "status": "COMPLETE",
    "task_id": "V1-077",
}
encoded = json.dumps(
    document, ensure_ascii=False, separators=(",", ":"), sort_keys=True
).encode("utf-8")
if predecessor_path.read_bytes() != predecessor_raw:
    raise SystemExit("V1-066E evidence changed during backfill")
descriptor = os.open(
    output_path,
    os.O_CLOEXEC | os.O_CREAT | os.O_EXCL | os.O_WRONLY,
    0o600,
)
with os.fdopen(descriptor, "wb") as output:
    output.write(encoded)
    output.flush()
    os.fsync(output.fileno())
"""
OLD_INTEGRATION_ARGV = [
    "go", "test", "-buildvcs=false", "./compiler/...",
    "-run", "BlockingIO|PathPermission", "-count=1",
]
INTEGRATION_ARGV = [
    "python3", "-c", BACKFILL_SCRIPT,
    PREDECESSOR, FILESYSTEM_CONTRACT, BACKFILL,
]
OLD_INTEGRATION_ARGV_SHA256 = hashlib.sha256(
    json.dumps(
        OLD_INTEGRATION_ARGV,
        ensure_ascii=False,
        separators=(",", ":"),
        sort_keys=True,
    ).encode("utf-8")
).hexdigest()
INTEGRATION_ARGV_SHA256 = hashlib.sha256(
    json.dumps(
        INTEGRATION_ARGV,
        ensure_ascii=False,
        separators=(",", ":"),
        sort_keys=True,
    ).encode("utf-8")
).hexdigest()
OLD_GRAPH_INTEGRATION = [
    "go test -buildvcs=false ./compiler/... -run "
    "'BlockingIO|PathPermission' -count=1"
]
GRAPH_INTEGRATION = [
    "python3 -c <phase-correct-p16-backfill> "
    f"{PREDECESSOR} {FILESYSTEM_CONTRACT} {BACKFILL}"
]
OLD_GRAPH_INTEGRATION_SHA256 = hashlib.sha256(
    json.dumps(
        OLD_GRAPH_INTEGRATION,
        ensure_ascii=False,
        separators=(",", ":"),
        sort_keys=True,
    ).encode("utf-8")
).hexdigest()
GRAPH_INTEGRATION_SHA256 = hashlib.sha256(
    json.dumps(
        GRAPH_INTEGRATION,
        ensure_ascii=False,
        separators=(",", ":"),
        sort_keys=True,
    ).encode("utf-8")
).hexdigest()
REPAIR_ROWS = (
    (TASK_ID, "backfill.availability_phase", "implementation", "evidence"),
    (
        TASK_ID,
        "backfill.producer_command_id",
        "V1-077.implementation_producer.0",
        "V1-077.integration.0",
    ),
    (
        TASK_ID,
        "integration.0.argv_sha256",
        OLD_INTEGRATION_ARGV_SHA256,
        INTEGRATION_ARGV_SHA256,
    ),
    (
        TASK_ID,
        "task_graph.integration_detail_sha256",
        OLD_GRAPH_INTEGRATION_SHA256,
        GRAPH_INTEGRATION_SHA256,
    ),
    (
        TASK_ID,
        "local_catalog.availability_phase",
        "implementation",
        "evidence",
    ),
    (
        TASK_ID,
        "proof_claim.producer_command_id",
        "V1-077.implementation_producer.0",
        "V1-077.integration.0",
    ),
    (
        TASK_ID,
        "evidence_requirement.producer_command_id",
        "V1-077.implementation_producer.0",
        "V1-077.integration.0",
    ),
    (
        TASK_ID,
        "proof_aggregate.producer_command_ids",
        "V1-077.implementation_producer.0,V1-077.producer.0",
        (
            "V1-077.implementation_producer.0,V1-077.integration.0,"
            "V1-077.producer.0"
        ),
    ),
    (
        TASK_ID,
        "evidence_aggregate.ordered_command_ids",
        "V1-077.implementation_producer.0,V1-077.producer.0",
        (
            "V1-077.implementation_producer.0,V1-077.integration.0,"
            "V1-077.producer.0"
        ),
    ),
)
REPAIR_ROWS_SHA256 = (
    "1b75f019ca5b41a11f67ee022533fc78a8e283f50eb04d334f7c51152dd5f639"
)
JOURNAL = ".product-orchestration-v113-transaction.json"


def _load_v112_module():
    spec = importlib.util.spec_from_file_location(
        "tetra_product_orchestration_v112_for_v113", V112_MODULE_PATH
    )
    if spec is None or spec.loader is None:
        raise ValidationFailure("Product Orchestration V112 renderer is unavailable")
    module = importlib.util.module_from_spec(spec)
    spec.loader.exec_module(module)
    return module


_V112 = _load_v112_module()
_BASE = _V112._BASE
_PHASE_PROJECTION = _V112._PHASE_PROJECTION
_DESCENDANTS = _V112._DESCENDANTS
_PATH_REPLACEMENTS = dict(zip(V112_OUTPUT_ORDER, OUTPUT_ORDER, strict=True))
_V112_GENERATION_CACHE: dict[str, Any] | None = None
_V112_GENERATION_ROOT: Path | None = None
_V113_GENERATION_CACHE: dict[str, Any] | None = None
_V113_GENERATION_ROOT: Path | None = None


def _json_bytes(value: Any, *, canonical: bool = False) -> bytes:
    return _V112._json_bytes(value, canonical=canonical)


def _load(root: Path, relative: str) -> dict[str, Any]:
    return _V112._load(root, relative)


def _replace(value: Any) -> Any:
    if isinstance(value, dict):
        for key in tuple(value):
            value[key] = _replace(value[key])
        return value
    if isinstance(value, list):
        for index in range(len(value)):
            value[index] = _replace(value[index])
        return value
    if not isinstance(value, str):
        return value
    for old, new in _PATH_REPLACEMENTS.items():
        value = value.replace(old, new)
    replacements = (
        ("product-orchestration-v112", "product-orchestration-v113"),
        ("tetra.v1.roadmap.task-graph.v112", "tetra.v1.roadmap.task-graph.v113"),
        ("tetra.v1.roadmap.task-io.v112", "tetra.v1.roadmap.task-io.v113"),
        ("tetra.v1.external-capabilities.v111", "tetra.v1.external-capabilities.v112"),
        (
            "tetra.v1.roadmap.evidence-contracts.v111",
            "tetra.v1.roadmap.evidence-contracts.v112",
        ),
        (
            "tetra.v1.roadmap.proof-registry.v112",
            "tetra.v1.roadmap.proof-registry.v113",
        ),
        (
            "tetra.v1.roadmap.proof-case-manifest.v112",
            "tetra.v1.roadmap.proof-case-manifest.v113",
        ),
        ("tetra.v1.roadmap.proof-cases.v112", SCOPED_SCHEMA),
        ("tetra.v1.invalidation-graph.v114", "tetra.v1.invalidation-graph.v115"),
        ("tetra.v1.roadmap.coverage.v112", "tetra.v1.roadmap.coverage.v113"),
        (
            "tetra.v1.roadmap.local-output-contract-catalog.v111",
            "tetra.v1.roadmap.local-output-contract-catalog.v112",
        ),
        (
            "tetra.v1.roadmap-authority-registry.v112",
            "tetra.v1.roadmap-authority-registry.v113",
        ),
        (
            "tetra.v1.roadmap.output-content-registry.v111",
            "tetra.v1.roadmap.output-content-registry.v112",
        ),
        (
            "tetra.v1.roadmap.generation-closure.v110",
            "tetra.v1.roadmap.generation-closure.v111",
        ),
        ("tetra.v1.authority-manifest.v112", "tetra.v1.authority-manifest.v113"),
    )
    for old, new in replacements:
        value = value.replace(old, new)
    return value


def _validate_source_inventory(root: Path) -> None:
    if tuple(sorted(SOURCE_PATHS)) != SOURCE_PATHS:
        raise ValidationFailure("V113 source inventory is not sorted")
    if len(set(SOURCE_PATHS)) != len(SOURCE_PATHS):
        raise ValidationFailure("V113 source inventory has duplicate paths")
    for path in SOURCE_PATHS:
        pure = PurePosixPath(path)
        if (
            not path
            or "\\" in path
            or pure.is_absolute()
            or ".." in pure.parts
            or str(pure) != path
            or not (root / path).is_file()
        ):
            raise ValidationFailure(f"V113 source path is invalid: {path}")


def _path_set_digest() -> str:
    payload = "".join(path + "\n" for path in SOURCE_PATHS).encode("utf-8")
    return hashlib.sha256(payload).hexdigest()


def _source_content_set_digest(root: Path) -> str:
    digest = hashlib.sha256(b"tetra-v113-source-content-set\0")
    for path in SOURCE_PATHS:
        digest.update(path.encode("utf-8"))
        digest.update(b"\0")
        digest.update(hashlib.sha256((root / path).read_bytes()).digest())
    return digest.hexdigest()


def _repair_rows_digest() -> str:
    payload = "".join(
        "\t".join(row) + "\n" for row in REPAIR_ROWS
    ).encode("utf-8")
    return hashlib.sha256(payload).hexdigest()


def validate_v112_snapshot(root: Path) -> None:
    global _V112_GENERATION_CACHE, _V112_GENERATION_ROOT
    root = root.resolve(strict=True)
    if hashlib.sha256((root / V112_POINTER).read_bytes()).hexdigest() != (
        V112_POINTER_SHA256
    ):
        raise ValidationFailure("immutable Product V112 predecessor drift")
    if _V112_GENERATION_CACHE is not None and _V112_GENERATION_ROOT == root:
        return
    generation = _V112.load_generation(root)
    _V112.validate_generation(root, generation)
    _V112_GENERATION_CACHE = generation
    _V112_GENERATION_ROOT = root


def load_v112_generation(root: Path) -> dict[str, Any]:
    validate_v112_snapshot(root)
    if _V112_GENERATION_CACHE is None:
        raise ValidationFailure("validated Product V112 predecessor is absent")
    return copy.deepcopy(_V112_GENERATION_CACHE)


def _io_task(container: dict[str, Any], task_id: str) -> dict[str, Any]:
    return next(row for row in container["tasks"] if row["task_id"] == task_id)


def _graph_task(container: dict[str, Any], task_id: str) -> dict[str, Any]:
    return next(row for row in container["tasks"] if row["id"] == task_id)


def _extract_projection(text: str, marker: str) -> str:
    begin = f"<!-- BEGIN {marker} -->\n```text\n"
    end = f"```\n<!-- END {marker} -->"
    if text.count(begin) != 1 or text.count(end) != 1:
        raise ValidationFailure(f"V113 decision projection is absent: {marker}")
    return text.split(begin, 1)[1].split(end, 1)[0]


def _normative_projection() -> str:
    return "\n".join(
        (
            (
                "schema=tetra.v1.actor-filesystem-backfill-phase-authority-"
                "successor.v1"
            ),
            "decision=ADR-ACTOR-FILESYSTEM-BACKFILL-PHASE-SUCCESSOR-V1",
            "status=ACTIVE_NORMATIVE_SUCCESSOR",
            "owner=V1-100",
            f"predecessor_manifest={V112_POINTER}",
            f"predecessor_sha256={V112_POINTER_SHA256}",
            f"predecessor_source_commit={V112_SOURCE_COMMIT}",
            f"root_phase={SOURCE_PHASE_ID}",
            f"affected_task={TASK_ID}",
            f"backfill_locator={BACKFILL}",
            f"predecessor_evidence_locator={PREDECESSOR}",
            f"filesystem_contract_locator={FILESYSTEM_CONTRACT}",
            "backfill_availability_phase=evidence",
            "backfill_producer_command=V1-077.integration.0",
            f"integration_argv_sha256={INTEGRATION_ARGV_SHA256}",
            f"repair_row_count={len(REPAIR_ROWS)}",
            "repair_row_serialization=owner<TAB>field<TAB>before<TAB>after<LF>",
            f"repair_row_set_sha256={REPAIR_ROWS_SHA256}",
            "predecessor_bytes_must_remain_unchanged=true",
            "prior_product_implementation_reusable_outside_invalidation=true",
            "prior_product_evidence_reusable=false",
            "external_publication_authorized=false",
            "",
        )
    )


def _repair_rows_projection() -> str:
    return "".join("\t".join(row) + "\n" for row in REPAIR_ROWS)


def validate_authority_successor(root: Path, payload: str | None = None) -> None:
    _validate_source_inventory(root)
    if _repair_rows_digest() != REPAIR_ROWS_SHA256:
        raise ValidationFailure("V113 repair-row digest drifted")
    try:
        compile(BACKFILL_SCRIPT, "<v1-077-phase-correct-backfill>", "exec")
    except SyntaxError as error:
        raise ValidationFailure("V113 backfill command is invalid Python") from error
    predecessor = load_v112_generation(root)
    if predecessor["transition_policy"].get(
        "authority_repair_ready_phase_id"
    ) != "V1-000A#implementation":
        raise ValidationFailure("V112 readiness precondition drifted")
    task = _io_task(predecessor["task_io"], TASK_ID)
    path = next(row for row in task["paths"] if row["locator"] == BACKFILL)
    integration = next(
        row
        for row in task["commands"]
        if row["id"] == f"{TASK_ID}.integration.0"
    )
    edge = next(
        row
        for row in task["command_output_edges"]
        if row["locator"] == BACKFILL
    )
    catalog = next(
        row
        for row in predecessor["local_output_catalog"]["rows"]
        if row["task_id"] == TASK_ID and row["locator"] == BACKFILL
    )
    proof = next(
        row
        for row in predecessor["proof_modules"]["proof_contracts"]
        if row["task_id"] == TASK_ID
    )
    claim = next(
        row for row in proof["done_claims"] if row["output_locator_ids"] == [BACKFILL]
    )
    aggregate = next(
        row for row in proof["done_claims"] if row["claim_kind"] == "TASK_AGGREGATE"
    )
    evidence = next(
        row
        for row in predecessor["evidence"]["contracts"]
        if row["task_id"] == TASK_ID
    )
    requirement = next(
        row
        for row in evidence["task_specific_requirements"]
        if row["claim_id"] == claim["claim_id"]
    )
    aggregate_requirement = next(
        row
        for row in evidence["task_specific_requirements"]
        if row["claim_id"] == aggregate["claim_id"]
    )
    graph_detail = _graph_task(predecessor["task_graph"], TASK_ID)[
        "authored_task_detail"
    ]
    old_producers = [
        "V1-077.implementation_producer.0",
        "V1-077.producer.0",
    ]
    if (
        path.get("availability_phase") != "implementation"
        or path.get("consumption_phase") != "evidence"
        or integration["argv"] != OLD_INTEGRATION_ARGV
        or integration.get("execution_phase") != "evidence"
        or edge.get("producer_command_id")
        != "V1-077.implementation_producer.0"
        or catalog.get("availability_phase") != "implementation"
        or claim.get("producer_command_ids")
        != ["V1-077.implementation_producer.0"]
        or claim.get("predicate_parameters", {}).get("producer_command_id")
        != "V1-077.implementation_producer.0"
        or requirement.get("ordered_command_ids")
        != ["V1-077.implementation_producer.0"]
        or requirement.get("pass_predicate", {})
        .get("predicate_parameters", {})
        .get("producer_command_id")
        != "V1-077.implementation_producer.0"
        or aggregate.get("producer_command_ids") != old_producers
        or aggregate_requirement.get("ordered_command_ids") != old_producers
        or graph_detail.get("integration") != OLD_GRAPH_INTEGRATION
    ):
        raise ValidationFailure("V112 V1-077 backfill precondition drifted")
    contract = _load(root, FILESYSTEM_CONTRACT)
    if (
        contract.get("schema") != "tetra.actor.filesystem.v1"
        or contract.get("task_id") != TASK_ID
        or contract.get("structured_backfill", {}).get("provisional_report")
        != PREDECESSOR
        or contract.get("structured_backfill", {}).get("backfill") != BACKFILL
        or contract.get("structured_backfill", {}).get(
            "digest_binding_phase"
        )
        != "evidence after V1-066E evidence output exists"
    ):
        raise ValidationFailure("V1-077 filesystem backfill contract drifted")
    text = (
        (root / SUCCESSOR_PATH).read_text(encoding="utf-8")
        if payload is None
        else payload
    )
    if (
        _extract_projection(
            text, "ACTOR_FILESYSTEM_BACKFILL_PHASE_AUTHORITY_SUCCESSOR_V1"
        )
        != _normative_projection()
    ):
        raise ValidationFailure("V113 normative successor projection drifted")
    if (
        _extract_projection(
            text, "ACTOR_FILESYSTEM_BACKFILL_PHASE_AUTHORITY_REPAIR_ROWS_V1"
        )
        != _repair_rows_projection()
    ):
        raise ValidationFailure("V113 repair-row projection drifted")


def write_contract_sources(root: Path) -> dict[str, Any]:
    validate_authority_successor(root)
    return {"mode": "write-contracts", "status": "current", "written": []}


def _set_generation_identity(generation: dict[str, Any]) -> None:
    generation["generation"] = "product-orchestration-v113"
    schemas = {
        "task_graph": "tetra.v1.roadmap.task-graph.v113",
        "task_io": "tetra.v1.roadmap.task-io.v113",
        "capabilities": "tetra.v1.external-capabilities.v112",
        "evidence": "tetra.v1.roadmap.evidence-contracts.v112",
        "proof_modules": "tetra.v1.roadmap.proof-registry.v113",
        "proof_cases": GLOBAL_SCHEMA,
        "coverage": "tetra.v1.roadmap.coverage.v113",
        "local_output_catalog": (
            "tetra.v1.roadmap.local-output-contract-catalog.v112"
        ),
    }
    for key, schema in schemas.items():
        generation[key].update(
            {"schema": schema, "generation": "product-orchestration-v113"}
        )


def _repair_task_contract(generation: dict[str, Any]) -> None:
    task = _io_task(generation["task_io"], TASK_ID)
    path = next(row for row in task["paths"] if row["locator"] == BACKFILL)
    path["availability_phase"] = "evidence"
    integration = next(
        row
        for row in task["commands"]
        if row["id"] == f"{TASK_ID}.integration.0"
    )
    integration["argv"] = copy.deepcopy(INTEGRATION_ARGV)
    edge = next(
        row
        for row in task["command_output_edges"]
        if row["locator"] == BACKFILL
    )
    edge["producer_command_id"] = f"{TASK_ID}.integration.0"
    graph_detail = _graph_task(generation["task_graph"], TASK_ID)[
        "authored_task_detail"
    ]
    graph_detail["integration"] = copy.deepcopy(GRAPH_INTEGRATION)
    catalog = next(
        row
        for row in generation["local_output_catalog"]["rows"]
        if row["task_id"] == TASK_ID and row["locator"] == BACKFILL
    )
    catalog["availability_phase"] = "evidence"

    proof = next(
        row
        for row in generation["proof_modules"]["proof_contracts"]
        if row["task_id"] == TASK_ID
    )
    claim = next(
        row for row in proof["done_claims"] if row["output_locator_ids"] == [BACKFILL]
    )
    integration_id = f"{TASK_ID}.integration.0"
    claim["producer_command_ids"] = [integration_id]
    claim["predicate_parameters"]["producer_command_id"] = integration_id
    output_claims = [
        row for row in proof["done_claims"] if row["claim_kind"] == "DECLARED_OUTPUT"
    ]
    aggregate = next(
        row for row in proof["done_claims"] if row["claim_kind"] == "TASK_AGGREGATE"
    )
    aggregate["producer_command_ids"] = sorted(
        {
            command_id
            for output_claim in output_claims
            for command_id in output_claim["producer_command_ids"]
        }
    )

    evidence = next(
        row
        for row in generation["evidence"]["contracts"]
        if row["task_id"] == TASK_ID
    )
    requirement = next(
        row
        for row in evidence["task_specific_requirements"]
        if row["claim_id"] == claim["claim_id"]
    )
    requirement["ordered_command_ids"] = [integration_id]
    requirement["pass_predicate"]["predicate_parameters"][
        "producer_command_id"
    ] = integration_id
    parameters_digest = hashlib.sha256(
        _json_bytes(
            requirement["pass_predicate"]["predicate_parameters"],
            canonical=True,
        )
    ).hexdigest()
    for artifact in requirement["artifact_validators"]:
        artifact["predicate_parameters_sha256"] = parameters_digest
    dispatch_artifact = next(
        row
        for row in evidence["validator_dispatch"]["artifact_contracts"]
        if row["locator"] == BACKFILL
    )
    dispatch_artifact["predicate_parameters_sha256"] = parameters_digest
    aggregate_requirement = next(
        row
        for row in evidence["task_specific_requirements"]
        if row["claim_id"] == aggregate["claim_id"]
    )
    aggregate_requirement["ordered_command_ids"] = copy.deepcopy(
        aggregate["producer_command_ids"]
    )


def _scoped_proof_cases(generation: dict[str, Any]) -> dict[str, Any]:
    manifest = next(
        row
        for row in generation["proof_cases"]["task_case_manifests"]
        if row["task_id"] == "V1-023I"
    )
    return {
        "schema": SCOPED_SCHEMA,
        "product_task_count": 1,
        "bootstrap_task_count": 0,
        "unified_task_count": 1,
        "expanded_case_count": len(manifest["cases"]),
        "generation": "product-orchestration-v113",
        "task_case_manifests": [copy.deepcopy(manifest)],
    }


def _successor_invalidation(root: Path, invalidated: list[str]) -> dict[str, Any]:
    return {
        "successor_id": (
            "ACTOR_FILESYSTEM_BACKFILL_PHASE_AUTHORITY_SUCCESSOR_V1"
        ),
        "owner_task_id": "V1-100",
        "source_phase_id": SOURCE_PHASE_ID,
        "source_phase_ids": [SOURCE_PHASE_ID],
        "next_ready_phase_id": SOURCE_PHASE_ID,
        "reason": "P16_BACKFILL_EVIDENCE_INPUT_UNAVAILABLE_DURING_IMPLEMENTATION",
        "observed_failure_codes": [
            "V1_077_IMPLEMENTATION_PREDECESSOR_EVIDENCE_ABSENT",
            "V1_077_BACKFILL_PREFLIGHT_INPUT_ABSENT",
        ],
        "mismatched_task_ids": [TASK_ID],
        "mismatched_command_ids": [
            f"{TASK_ID}.implementation_producer.0",
            f"{TASK_ID}.integration.0",
        ],
        "mismatched_output_locators": [BACKFILL],
        "mismatched_output_rows": [
            {"task_id": TASK_ID, "locator": BACKFILL}
        ],
        "decision_successor_path": SUCCESSOR_PATH,
        "predecessor_source_commit": V112_SOURCE_COMMIT,
        "predecessor_authority_sha256": V112_POINTER_SHA256,
        "source_binding_count": len(SOURCE_PATHS),
        "source_path_set_sha256": _path_set_digest(),
        "source_content_set_sha256": _source_content_set_digest(root),
        "implementation_producer_change": "REMOVE_EVIDENCE_DERIVED_BACKFILL",
        "output_owner_change": "NONE",
        "consumption_phase_change": "NONE",
        "availability_phase_change": "IMPLEMENTATION_TO_EVIDENCE",
        "evidence_producer_change": "BIND_BACKFILL_TO_INTEGRATION",
        "publication_boundary_change": "NONE",
        "added_input_locators": [],
        "added_output_locators": [],
        "added_environment_bindings": [],
        "focused_command_change": "INTEGRATION_EMITS_PHASE_CORRECT_BACKFILL",
        "readiness_root_change": "V1_000A_TO_V1_077",
        "repaired_authority_locators": list(OUTPUT_ORDER),
        "repaired_contract_fields": [
            "task_graph_integration_detail",
            "task_io_backfill_availability_phase",
            "task_io_backfill_producer_edge",
            "task_io_integration_argv",
            "local_output_catalog_backfill_availability_phase",
            "proof_backfill_producer_command_id",
            "proof_aggregate_producer_command_ids",
            "evidence_backfill_producer_command_id",
            "evidence_aggregate_ordered_command_ids",
            "authority_successor_invalidation_root",
            "transition_policy_authority_repair_ready_phase",
        ],
        "repair_row_count": len(REPAIR_ROWS),
        "repair_row_set_sha256": REPAIR_ROWS_SHA256,
        "external_publication_authorized": False,
        "prior_bootstrap_trust_reusable": True,
        "prior_product_implementation_reusable_outside_invalidation": True,
        "prior_product_evidence_reusable": False,
        "invalidated_phase_ids": invalidated,
        "invalidated_phase_count": len(invalidated),
    }


def _build_generation_uncached(root: Path) -> dict[str, Any]:
    validate_authority_successor(root)
    predecessor = load_v112_generation(root)
    generation = _replace(copy.deepcopy(predecessor))
    _set_generation_identity(generation)
    _repair_task_contract(generation)
    selector_repair = _BASE._refresh_selector_identities(
        generation["proof_cases"]
    )
    if selector_repair["after"]["case_count"] != 0:
        raise ValidationFailure("V113 versioned selector refresh is incomplete")
    _BASE._recompute_proof_closure(generation)
    generation["scoped_proof_cases"] = _scoped_proof_cases(generation)
    nodes, edges, order = _PHASE_PROJECTION(generation["task_graph"])
    invalidated = _DESCENDANTS(nodes, edges, order, SOURCE_PHASE_ID)
    generation["invalidation"] = {
        "schema": "tetra.v1.invalidation-graph.v115",
        "generation": "product-orchestration-v113",
        "phase_nodes": nodes,
        "phase_edges": edges,
        "phase_topological_order": order,
        "phase_node_count": len(nodes),
        "phase_edge_count": len(edges),
        "phase_cycle_count": 0,
        "authority_successor_invalidation": _successor_invalidation(
            root, invalidated
        ),
    }
    transition = copy.deepcopy(generation["transition_policy"])
    transition.update(
        {
            "authority_repair_owner_task_id": "V1-100",
            "authority_repair_ready_phase_id": SOURCE_PHASE_ID,
            "authority_repair_root_phase_ids": [SOURCE_PHASE_ID],
            "predecessor_authority_sha256": V112_POINTER_SHA256,
            "prior_bootstrap_trust_reusable": True,
            "prior_product_implementation_reusable_outside_invalidation": True,
            "prior_product_evidence_reusable": False,
        }
    )
    generation["transition_policy"] = transition
    return generation


def _build_generation(root: Path) -> dict[str, Any]:
    global _V113_GENERATION_CACHE, _V113_GENERATION_ROOT
    root = root.resolve(strict=True)
    if _V113_GENERATION_CACHE is None or _V113_GENERATION_ROOT != root:
        _V113_GENERATION_CACHE = _build_generation_uncached(root)
        _V113_GENERATION_ROOT = root
    return copy.deepcopy(_V113_GENERATION_CACHE)


def load_generation(root: Path) -> dict[str, Any]:
    manifest = _load(root, ACTIVE_POINTER)
    return {
        "generation": manifest["generation"],
        "task_graph": _load(root, OUTPUT_ORDER[0]),
        "task_io": _load(root, OUTPUT_ORDER[1]),
        "capabilities": _load(root, OUTPUT_ORDER[2]),
        "evidence": _load(root, OUTPUT_ORDER[3]),
        "proof_modules": _load(root, OUTPUT_ORDER[4]),
        "proof_cases": _load(root, OUTPUT_ORDER[5]),
        "invalidation": _load(root, OUTPUT_ORDER[6]),
        "coverage": _load(root, OUTPUT_ORDER[7]),
        "local_output_catalog": _load(root, OUTPUT_ORDER[8]),
        "scoped_proof_cases": _load(root, SCOPED_PROOF_CASES_PATH),
        "native_authority": manifest["native_authority"],
        "transition_policy": manifest["transition_policy"],
        "promotion_policy": manifest["promotion_policy"],
    }


def _validate_repair(generation: dict[str, Any]) -> None:
    task = _io_task(generation["task_io"], TASK_ID)
    path = next(row for row in task["paths"] if row["locator"] == BACKFILL)
    integration = next(
        row
        for row in task["commands"]
        if row["id"] == f"{TASK_ID}.integration.0"
    )
    edge = next(
        row
        for row in task["command_output_edges"]
        if row["locator"] == BACKFILL
    )
    implementation_edges = {
        row["locator"]
        for row in task["command_output_edges"]
        if row["producer_command_id"] == f"{TASK_ID}.implementation_producer.0"
    }
    catalog = next(
        row
        for row in generation["local_output_catalog"]["rows"]
        if row["task_id"] == TASK_ID and row["locator"] == BACKFILL
    )
    graph_detail = _graph_task(generation["task_graph"], TASK_ID)[
        "authored_task_detail"
    ]
    proof = next(
        row
        for row in generation["proof_modules"]["proof_contracts"]
        if row["task_id"] == TASK_ID
    )
    claim = next(
        row for row in proof["done_claims"] if row["output_locator_ids"] == [BACKFILL]
    )
    aggregate = next(
        row for row in proof["done_claims"] if row["claim_kind"] == "TASK_AGGREGATE"
    )
    evidence = next(
        row
        for row in generation["evidence"]["contracts"]
        if row["task_id"] == TASK_ID
    )
    requirement = next(
        row
        for row in evidence["task_specific_requirements"]
        if row["claim_id"] == claim["claim_id"]
    )
    aggregate_requirement = next(
        row
        for row in evidence["task_specific_requirements"]
        if row["claim_id"] == aggregate["claim_id"]
    )
    producer_ids = [
        "V1-077.implementation_producer.0",
        "V1-077.integration.0",
        "V1-077.producer.0",
    ]
    parameters_digest = hashlib.sha256(
        _json_bytes(
            requirement["pass_predicate"]["predicate_parameters"],
            canonical=True,
        )
    ).hexdigest()
    dispatch_artifact = next(
        row
        for row in evidence["validator_dispatch"]["artifact_contracts"]
        if row["locator"] == BACKFILL
    )
    if (
        path.get("availability_phase") != "evidence"
        or path.get("consumption_phase") != "evidence"
        or integration.get("argv") != INTEGRATION_ARGV
        or integration.get("execution_phase") != "evidence"
        or edge.get("producer_command_id") != "V1-077.integration.0"
        or edge.get("publication_boundary")
        != "PRIVATE_STAGE_BEFORE_INTEGRATION"
        or BACKFILL in implementation_edges
        or catalog.get("availability_phase") != "evidence"
        or graph_detail.get("integration") != GRAPH_INTEGRATION
        or claim.get("producer_command_ids") != ["V1-077.integration.0"]
        or claim.get("predicate_parameters", {}).get("producer_command_id")
        != "V1-077.integration.0"
        or aggregate.get("producer_command_ids") != producer_ids
        or requirement.get("ordered_command_ids") != ["V1-077.integration.0"]
        or requirement.get("pass_predicate", {})
        .get("predicate_parameters", {})
        .get("producer_command_id")
        != "V1-077.integration.0"
        or any(
            row.get("predicate_parameters_sha256") != parameters_digest
            for row in requirement["artifact_validators"]
        )
        or dispatch_artifact.get("predicate_parameters_sha256")
        != parameters_digest
        or aggregate_requirement.get("ordered_command_ids") != producer_ids
    ):
        raise ValidationFailure("V113 V1-077 phase-correct backfill drifted")
    transition = generation["transition_policy"]
    if (
        transition.get("authority_repair_ready_phase_id") != SOURCE_PHASE_ID
        or transition.get("authority_repair_root_phase_ids")
        != [SOURCE_PHASE_ID]
    ):
        raise ValidationFailure("V113 transition readiness root drifted")
    incompatible = (
        _V112._V111._V110._V109._V108._controller_incompatible_edges(
            generation["task_io"]
        )
    )
    if incompatible:
        raise ValidationFailure("V113 retains a controller-incompatible output")


def _validate_proof_closure(generation: dict[str, Any]) -> None:
    selector_issues = _BASE._selector_identity_issues(generation)
    if selector_issues:
        raise ValidationFailure(
            "V113 selector identity mismatch: " + ", ".join(selector_issues[:8])
        )
    mismatches = _BASE._proof_ref_mismatches(generation)
    if mismatches:
        raise ValidationFailure(
            "V113 proof-reference closure mismatch: "
            + ", ".join(sorted(set(mismatches)))
        )
    recomputed = copy.deepcopy(generation)
    _BASE._recompute_proof_closure(recomputed)
    for key in ("proof_modules", "proof_cases", "task_io", "evidence"):
        if recomputed[key] != generation[key]:
            raise ValidationFailure(f"V113 {key} digest closure drifted")
    predecessor = load_v112_generation(ROOT)
    if (
        generation["proof_cases"]["expanded_case_count"]
        != predecessor["proof_cases"]["expanded_case_count"]
    ):
        raise ValidationFailure("V113 proof-case cardinality drifted")


def validate_generation(root: Path, generation: dict[str, Any]) -> None:
    validate_v112_snapshot(root)
    if generation.get("generation") != "product-orchestration-v113":
        raise ValidationFailure("V113 generation identity mismatch")
    schemas = {
        "task_graph": "tetra.v1.roadmap.task-graph.v113",
        "task_io": "tetra.v1.roadmap.task-io.v113",
        "capabilities": "tetra.v1.external-capabilities.v112",
        "evidence": "tetra.v1.roadmap.evidence-contracts.v112",
        "proof_modules": "tetra.v1.roadmap.proof-registry.v113",
        "proof_cases": GLOBAL_SCHEMA,
        "coverage": "tetra.v1.roadmap.coverage.v113",
        "local_output_catalog": (
            "tetra.v1.roadmap.local-output-contract-catalog.v112"
        ),
    }
    for key, schema in schemas.items():
        if generation[key].get("schema") != schema:
            raise ValidationFailure(f"V113 {key} schema mismatch")
        if generation[key].get("generation") != "product-orchestration-v113":
            raise ValidationFailure(f"V113 {key} generation mismatch")
    _validate_repair(generation)
    _validate_proof_closure(generation)
    nodes, edges, order = _PHASE_PROJECTION(generation["task_graph"])
    invalidated = _DESCENDANTS(nodes, edges, order, SOURCE_PHASE_ID)
    invalidation = generation["invalidation"]
    if (
        invalidation.get("schema") != "tetra.v1.invalidation-graph.v115"
        or invalidation.get("generation") != "product-orchestration-v113"
        or invalidation.get("phase_nodes") != nodes
        or invalidation.get("phase_edges") != edges
        or invalidation.get("phase_topological_order") != order
        or invalidation.get("phase_node_count") != len(nodes)
        or invalidation.get("phase_edge_count") != len(edges)
        or invalidation.get("phase_cycle_count") != 0
        or invalidation.get("authority_successor_invalidation")
        != _successor_invalidation(root, invalidated)
    ):
        raise ValidationFailure("V113 invalidation closure mismatch")
    scoped = generation["scoped_proof_cases"]
    scoped_manifest = next(
        row
        for row in generation["proof_cases"]["task_case_manifests"]
        if row["task_id"] == "V1-023I"
    )
    if (
        scoped.get("schema") != SCOPED_SCHEMA
        or scoped.get("generation") != "product-orchestration-v113"
        or scoped.get("task_case_manifests") != [scoped_manifest]
    ):
        raise ValidationFailure("V113 scoped proof registry drifted")
    if generation != _build_generation(root):
        raise ValidationFailure("V113 generation differs from exact successor")


def readiness_report(root: Path, generation: dict[str, Any]) -> dict[str, Any]:
    validate_generation(root, generation)
    invalidated = generation["invalidation"]["authority_successor_invalidation"][
        "invalidated_phase_ids"
    ]
    return {
        "ready_phase_count": 1,
        "next_ready_phase": SOURCE_PHASE_ID,
        "repository_local_phase_ids": [SOURCE_PHASE_ID],
        "proof_ref_mismatch_count": len(_BASE._proof_ref_mismatches(generation)),
        "selector_identity_mismatch_count": len(
            _BASE._selector_identity_issues(generation)
        ),
        "expanded_proof_case_count": generation["proof_cases"][
            "expanded_case_count"
        ],
        "repair_row_count": len(REPAIR_ROWS),
        "invalidated_phase_count": len(invalidated),
        "authority_repair_owner_task_id": "V1-100",
        "source_binding_count": len(SOURCE_PATHS),
        "prior_bootstrap_trust_reusable": True,
        "prior_product_implementation_reusable_outside_invalidation": True,
        "prior_product_evidence_reusable": False,
        "external_publication_authorized": False,
    }


def _appendix() -> str:
    return (
        "# Tetra v1 Product Orchestration V113 P16 backfill phase repair\n\n"
        "V113 preserves immutable V112.\n"
        "It moves the P16 structured backfill to the evidence phase.\n"
        "The V1-077 integration command creates the backfill only after V1-066E evidence exists.\n"
        "The command binds the unchanged predecessor digest and rejects predecessor mutation.\n"
        "V1-077 implementation remains the next repository-local phase.\n"
        "This successor does not authorize external publication.\n"
    )


def _render_outputs(root: Path) -> dict[str, bytes]:
    generation = _build_generation(root)
    validate_generation(root, generation)
    values: dict[str, bytes] = {}
    keys = (
        "task_graph",
        "task_io",
        "capabilities",
        "evidence",
        "proof_modules",
        "proof_cases",
        "invalidation",
        "coverage",
        "local_output_catalog",
    )
    for index, key in enumerate(keys):
        values[OUTPUT_ORDER[index]] = _json_bytes(
            generation[key], canonical=True
        )
    registry_paths = [*OUTPUT_ORDER, *SOURCE_PATHS]
    values[OUTPUT_ORDER[9]] = _json_bytes(
        {
            "schema": "tetra.v1.roadmap-authority-registry.v113",
            "generation": "product-orchestration-v113",
            "active_pointer": ACTIVE_POINTER,
            "entries": [
                {
                    "path": path,
                    "kind": "FILE",
                    "authority_class": (
                        "GENERATION_POINTER"
                        if path == ACTIVE_POINTER
                        else "CONTENT_AUTHORITY"
                    ),
                }
                for path in registry_paths
            ],
        },
        canonical=True,
    )
    output_rows = [
        {
            "task_id": row["task_id"],
            "locator": row["locator"],
            "availability_phase": row["availability_phase"],
            "owner": row["task_id"],
        }
        for row in generation["local_output_catalog"]["rows"]
    ]
    values[OUTPUT_ORDER[10]] = _json_bytes(
        {
            "schema": "tetra.v1.roadmap.output-content-registry.v112",
            "generation": "product-orchestration-v113",
            "rows": output_rows,
            "row_count": len(output_rows),
        },
        canonical=True,
    )
    values[OUTPUT_ORDER[12]] = _appendix().encode("utf-8")
    values[SCOPED_PROOF_CASES_PATH] = _json_bytes(
        generation["scoped_proof_cases"], canonical=True
    )
    source_rows = [
        {
            "path": path,
            "bytes_u64": str((root / path).stat().st_size),
            "sha256": hashlib.sha256((root / path).read_bytes()).hexdigest(),
        }
        for path in SOURCE_PATHS
    ]
    closure_paths = [*OUTPUT_ORDER[:11], OUTPUT_ORDER[12], OUTPUT_ORDER[13]]
    closure_members = [
        {
            "path": path,
            "bytes_u64": str(len(values[path])),
            "sha256": hashlib.sha256(values[path]).hexdigest(),
        }
        for path in closure_paths
    ]
    values[OUTPUT_ORDER[11]] = _json_bytes(
        {
            "schema": "tetra.v1.roadmap.generation-closure.v111",
            "generation": "product-orchestration-v113",
            "members": closure_members,
            "member_count": len(closure_members),
            "source_rows": source_rows,
            "source_row_count": len(source_rows),
        },
        canonical=True,
    )
    content_rows = [
        {
            "path": path,
            "bytes_u64": str(len(values[path])),
            "sha256": hashlib.sha256(values[path]).hexdigest(),
        }
        for path in OUTPUT_ORDER[:-1]
    ]
    generation_digest = hashlib.sha256(
        b"tetra-product-orchestration-v113\0"
        + b"".join(
            bytes.fromhex(row["sha256"])
            for row in [*content_rows, *source_rows]
        )
    ).hexdigest()
    values[ACTIVE_POINTER] = _json_bytes(
        {
            "schema": "tetra.v1.authority-manifest.v113",
            "manifest_version": 113,
            "generation": "product-orchestration-v113",
            "active": True,
            "predecessor": {
                "path": V112_POINTER,
                "sha256": V112_POINTER_SHA256,
                "state": "IMMUTABLE_REPLAY_INPUT",
            },
            "native_authority": generation["native_authority"],
            "content_rows": content_rows,
            "content_row_count": len(content_rows),
            "source_rows": source_rows,
            "source_row_count": len(source_rows),
            "generation_sha256": generation_digest,
            "pointer_publish_policy": "ACTIVE_MANIFEST_REPLACED_LAST",
            "transition_policy": generation["transition_policy"],
            "promotion_policy": generation["promotion_policy"],
        },
        canonical=True,
    )
    return {path: values[path] for path in OUTPUT_ORDER}


def _validate_output_bytes(root: Path, outputs: dict[str, bytes]) -> None:
    if tuple(outputs) != OUTPUT_ORDER:
        raise ValidationFailure("partial or reordered V113 generation")
    for path, payload in outputs.items():
        if path == OUTPUT_ORDER[12]:
            continue
        value = json.loads(payload)
        if payload != _json_bytes(value, canonical=True):
            raise ValidationFailure(f"noncanonical V113 JSON member: {path}")
    manifest = json.loads(outputs[ACTIVE_POINTER])
    for path, row in zip(
        OUTPUT_ORDER[:-1], manifest["content_rows"], strict=True
    ):
        expected = {
            "path": path,
            "bytes_u64": str(len(outputs[path])),
            "sha256": hashlib.sha256(outputs[path]).hexdigest(),
        }
        if row != expected:
            raise ValidationFailure(f"mixed or stale V113 member: {path}")
    for path, row in zip(SOURCE_PATHS, manifest["source_rows"], strict=True):
        payload = (root / path).read_bytes()
        expected = {
            "path": path,
            "bytes_u64": str(len(payload)),
            "sha256": hashlib.sha256(payload).hexdigest(),
        }
        if row != expected:
            raise ValidationFailure(f"V113 renderer source binding drift: {path}")


def _matches_output(path: Path, expected: bytes) -> bool:
    return _V112._matches_output(path, expected)


def run(root: Path, *, write: bool) -> dict[str, Any]:
    root = root.resolve(strict=True)
    outputs = _render_outputs(root)
    _validate_output_bytes(root, outputs)
    output_count = len(outputs)
    generation_sha256 = json.loads(outputs[ACTIVE_POINTER])["generation_sha256"]
    if not write:
        stale = [
            path
            for path, data in outputs.items()
            if not _matches_output(root / path, data)
        ]
        if stale:
            raise ValidationFailure(
                "authoritative V113 successor differs: " + ", ".join(stale)
            )
        del outputs
        gc.collect()
        generation = load_generation(root)
        validate_generation(root, generation)
        readiness_report(root, generation)
        return {"mode": "check", "status": "current", "output_count": output_count}
    journal = root / JOURNAL
    if journal.exists():
        raise ValidationFailure("pending V113 transaction requires manual audit")
    stage = Path(
        tempfile.mkdtemp(prefix=".product-orchestration-v113-stage-", dir=root)
    )
    backups = stage / "backups"
    backups.mkdir()
    published: list[str] = []
    try:
        for path, data in outputs.items():
            target = stage / "outputs" / path
            target.parent.mkdir(parents=True, exist_ok=True)
            target.write_bytes(data)
        journal.write_bytes(
            _json_bytes(
                {
                    "schema": "tetra.v1.product-orchestration-transaction.v1",
                    "state": "PREPARED",
                    "output_order": list(OUTPUT_ORDER),
                    "active_pointer": ACTIVE_POINTER,
                },
                canonical=True,
            )
        )
        for index, path in enumerate(OUTPUT_ORDER):
            destination = root / path
            if destination.exists():
                shutil.copyfile(destination, backups / str(index))
            destination.parent.mkdir(parents=True, exist_ok=True)
            os.replace(stage / "outputs" / path, destination)
            published.append(path)
        stale = [
            path
            for path, data in outputs.items()
            if not _matches_output(root / path, data)
        ]
        if stale:
            raise ValidationFailure(
                "published V113 member differs: " + ", ".join(stale)
            )
        del outputs
        gc.collect()
        generation = load_generation(root)
        validate_generation(root, generation)
        readiness_report(root, generation)
        journal.unlink()
        return {
            "mode": "write",
            "status": "published",
            "output_count": output_count,
            "generation_sha256": generation_sha256,
        }
    except BaseException:
        for path in reversed(published):
            index = OUTPUT_ORDER.index(path)
            destination = root / path
            backup = backups / str(index)
            if backup.exists():
                os.replace(backup, destination)
            elif destination.exists():
                destination.unlink()
        if journal.exists():
            journal.unlink()
        raise
    finally:
        shutil.rmtree(stage, ignore_errors=True)


def main(arguments: list[str] | None = None) -> int:
    parser = argparse.ArgumentParser(
        description="Product Orchestration V113 P16 backfill phase renderer"
    )
    modes = parser.add_mutually_exclusive_group()
    modes.add_argument("--check", action="store_true")
    modes.add_argument("--write", action="store_true")
    modes.add_argument("--write-contracts", action="store_true")
    options = parser.parse_args(arguments)
    try:
        if options.write_contracts:
            result = write_contract_sources(ROOT)
        else:
            result = run(ROOT, write=options.write)
    except (
        ValidationFailure,
        OSError,
        KeyError,
        StopIteration,
        TypeError,
        ValueError,
    ) as error:
        print(f"product-orchestration-v113: {error}", file=os.sys.stderr)
        return 1
    print(json.dumps(result, sort_keys=True))
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
