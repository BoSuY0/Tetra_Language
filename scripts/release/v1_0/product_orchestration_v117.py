#!/usr/bin/env python3
"""Render V117 with fail-closed P20 Actor campaign authority."""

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
    """The V117 successor is partial, stale, or authority-incompatible."""


ROOT = Path(__file__).resolve().parents[3]
V116_MODULE_PATH = ROOT / "scripts/release/v1_0/product_orchestration_v116.py"
V116_POINTER = "docs/contracts/release/v1-authority-manifest.v116.json"
V116_POINTER_SHA256 = (
    "61c84ddf287598d9bf907449b1c593a433118cbc697b779a31d6f10e78480627"
)
V116_SOURCE_COMMIT = "dd7423a286c80ca8f583c07681b418d2862440b5"
SUCCESSOR_PATH = "docs/architecture/actor_parity_campaign_authority_successor_v1.md"
ACTOR_PROFILE_PATH = (
    "docs/contracts/benchmarks/actor-parity-campaign-profile.v1.json"
)
ACTOR_SCHEMA_PATH = (
    "docs/contracts/benchmarks/actor-parity-campaign.v1.schema.json"
)
SOURCE_PHASE_IDS = (
    "V1-026#implementation",
    "V1-081#implementation",
    "V1-082#implementation",
)
SOURCE_PHASE_ID = SOURCE_PHASE_IDS[0]
NEXT_READY_PHASE = "V1-000A#implementation"
AFFECTED_TASK_IDS = (
    "V1-026",
    "V1-081",
    "V1-082",
)
SCOPED_SCHEMA = "tetra.v1.roadmap.proof-cases.v117"
GLOBAL_SCHEMA = "tetra.v1.roadmap.proof-case-manifest.v117"
V116_OUTPUT_ORDER = (
    "docs/contracts/release/v1-roadmap-task-graph.v116.json",
    "docs/contracts/release/v1-roadmap-task-io.v116.json",
    "docs/contracts/release/v1-external-capabilities.v115.json",
    "docs/contracts/release/v1-roadmap-evidence-contracts.v115.json",
    "docs/contracts/release/v1-roadmap-proof-modules.v116.json",
    "docs/contracts/release/v1-roadmap-proof-cases.v116.json",
    "docs/contracts/release/v1-roadmap-invalidation-dag.v118.json",
    "docs/contracts/release/v1-roadmap-coverage.v116.json",
    "docs/contracts/release/v1-roadmap-local-output-catalog.v115.json",
    "docs/contracts/release/v1-roadmap-authority-registry.v116.json",
    "docs/contracts/release/v1-roadmap-output-content-registry.v115.json",
    "docs/contracts/release/v1-roadmap-generation-closure.v114.json",
    (
        "docs/plans/2026-08-26-tetra-v1-product-orchestration-v116-"
        "remote-relation-authority-successor.md"
    ),
    "docs/contracts/release/v1-roadmap-proof-cases-v1-023i.v116.json",
    V116_POINTER,
)
OUTPUT_ORDER = (
    "docs/contracts/release/v1-roadmap-task-graph.v117.json",
    "docs/contracts/release/v1-roadmap-task-io.v117.json",
    "docs/contracts/release/v1-external-capabilities.v116.json",
    "docs/contracts/release/v1-roadmap-evidence-contracts.v116.json",
    "docs/contracts/release/v1-roadmap-proof-modules.v117.json",
    "docs/contracts/release/v1-roadmap-proof-cases.v117.json",
    "docs/contracts/release/v1-roadmap-invalidation-dag.v119.json",
    "docs/contracts/release/v1-roadmap-coverage.v117.json",
    "docs/contracts/release/v1-roadmap-local-output-catalog.v116.json",
    "docs/contracts/release/v1-roadmap-authority-registry.v117.json",
    "docs/contracts/release/v1-roadmap-output-content-registry.v116.json",
    "docs/contracts/release/v1-roadmap-generation-closure.v115.json",
    (
        "docs/plans/2026-08-26-tetra-v1-product-orchestration-v117-"
        "actor-parity-campaign-authority-successor.md"
    ),
    "docs/contracts/release/v1-roadmap-proof-cases-v1-023i.v117.json",
    "docs/contracts/release/v1-authority-manifest.v117.json",
)
ACTIVE_POINTER = OUTPUT_ORDER[-1]
SCOPED_PROOF_CASES_PATH = OUTPUT_ORDER[13]
V116_TEST_PATH = (
    "tools/scriptstest/release_v10/"
    "product_orchestration_v116_remote_relation_authority_successor_test.py"
)
V117_TEST_PATH = (
    "tools/scriptstest/release_v10/"
    "product_orchestration_v117_actor_parity_campaign_authority_successor_test.py"
)
SOURCE_PATHS = tuple(
    sorted(
        (
            V116_POINTER,
            "scripts/release/v1_0/product_orchestration_v116.py",
            "scripts/release/v1_0/validate-v1-roadmap-v116.py",
            V116_TEST_PATH,
            "scripts/release/v1_0/product_orchestration_v117.py",
            "scripts/release/v1_0/validate-v1-roadmap-v117.py",
            V117_TEST_PATH,
            SUCCESSOR_PATH,
            ACTOR_PROFILE_PATH,
            ACTOR_SCHEMA_PATH,
            "docs/contracts/benchmarks/actor-parity.v1.json",
            "docs/architecture/actor_distribution_v1.md",
            "docs/release/v1_0/technical_decision_ledger.md",
            "tools/cmd/measure-actor-parity/main.go",
            "tools/cmd/measure-actor-parity/main_test.go",
            "tools/cmd/validate-performance-campaign/main.go",
            "tools/cmd/validate-performance-campaign/actorv1/contract.go",
            "tools/cmd/validate-performance-campaign/actorv1/validate.go",
            "tools/cmd/validate-performance-campaign/actorv1/validate_test.go",
            "tools/cmd/validate-performance-campaign/campaignv1/validate.go",
        )
    )
)

V1_082_OLD_TDD_0 = [
    "go", "run", "-buildvcs=false", "./tools/cmd/measure-actor-parity",
    "--profile", "docs/release/v1_0/perf-profile-linux-x64.v1.json",
    "--out", "${TETRA_REPORT}",
]
V1_082_TDD_0 = [
    "go", "run", "-buildvcs=false", "./tools/cmd/measure-actor-parity",
    "--campaign-profile", ACTOR_PROFILE_PATH,
    "--raw-root", "${TETRA_RAW_EVIDENCE}/p20-actor-parity",
    "--out", "${TETRA_REPORT}",
]
V1_082_OLD_TDD_1 = [
    "go", "run", "-buildvcs=false", "./tools/cmd/validate-performance-campaign",
    "--report-dir", "${TETRA_REPORT}",
]
V1_082_TDD_1 = [
    "go", "run", "-buildvcs=false", "./tools/cmd/validate-performance-campaign",
    "--actor-profile", ACTOR_PROFILE_PATH,
    "--campaign", "${TETRA_REPORT}",
    "--receipt", "reports/v1_0/actors/v1-082-validation-receipt.json",
]
V1_082_OLD_INTEGRATION_0 = [
    "go", "test", "-buildvcs=false", "./tools/cmd/measure-actor-parity",
    "-run", "Negative|Histogram", "-count=1",
]
V1_082_INTEGRATION_0 = [
    "go", "test", "-buildvcs=false",
    "./tools/cmd/measure-actor-parity",
    "./tools/cmd/validate-performance-campaign/...",
    "-run", "Campaign|Actor|Histogram", "-count=1",
]
V1_082_OLD_FOCUSED = [
    "go run -buildvcs=false ./tools/cmd/measure-actor-parity --profile docs/release/v1_0/perf-profile-linux-x64.v1.json --out <report>",
    "go run -buildvcs=false ./tools/cmd/validate-performance-campaign --report-dir <report>",
]
V1_082_FOCUSED = [
    (
        "go run -buildvcs=false ./tools/cmd/measure-actor-parity "
        f"--campaign-profile {ACTOR_PROFILE_PATH} --raw-root <raw-root> --out <campaign>"
    ),
    (
        "go run -buildvcs=false ./tools/cmd/validate-performance-campaign "
        f"--actor-profile {ACTOR_PROFILE_PATH} --campaign <campaign> "
        "--receipt reports/v1_0/actors/v1-082-validation-receipt.json"
    ),
]
REPAIR_ROWS_SHA256 = "d507f6d0c2525fa25a770413dc51474d3e2754945079b996559263c783e0eb2c"
SOURCE_PATH_SET_SHA256 = "e7d0c8b6598960c683757e96a2ea6b6ecbd872a7f85b7eb676e7506f37a81893"
JOURNAL = ".product-orchestration-v117-transaction.json"


def _load_v116_module():
    spec = importlib.util.spec_from_file_location(
        "tetra_product_orchestration_v116_for_v117", V116_MODULE_PATH
    )
    if spec is None or spec.loader is None:
        raise ValidationFailure("Product Orchestration V116 renderer is unavailable")
    module = importlib.util.module_from_spec(spec)
    spec.loader.exec_module(module)
    return module


_V116 = _load_v116_module()
_BASE = _V116._BASE
_PHASE_PROJECTION = _V116._PHASE_PROJECTION
_DESCENDANTS = _V116._DESCENDANTS
_PATH_REPLACEMENTS = dict(zip(V116_OUTPUT_ORDER, OUTPUT_ORDER, strict=True))
_V116_GENERATION_CACHE: dict[str, Any] | None = None
_V116_GENERATION_ROOT: Path | None = None
_V117_GENERATION_CACHE: dict[str, Any] | None = None
_V117_GENERATION_ROOT: Path | None = None


def _json_bytes(value: Any, *, canonical: bool = False) -> bytes:
    return _V116._json_bytes(value, canonical=canonical)


def _constant_digest(value: Any) -> str:
    return hashlib.sha256(
        json.dumps(
            value,
            ensure_ascii=False,
            separators=(",", ":"),
            sort_keys=True,
        ).encode("utf-8")
    ).hexdigest()


def _repair_rows() -> tuple[tuple[str, str, str, str], ...]:
    rows = list(
        (
            ("V1-082", "tdd.0.argv_sha256", _constant_digest(V1_082_OLD_TDD_0), _constant_digest(V1_082_TDD_0)),
            ("V1-082", "tdd.1.argv_sha256", _constant_digest(V1_082_OLD_TDD_1), _constant_digest(V1_082_TDD_1)),
            ("V1-082", "integration.0.argv_sha256", _constant_digest(V1_082_OLD_INTEGRATION_0), _constant_digest(V1_082_INTEGRATION_0)),
            ("V1-082", "task_graph.focused_sha256", _constant_digest(V1_082_OLD_FOCUSED), _constant_digest(V1_082_FOCUSED)),
            ("V1-082", "task_graph.profile", "docs/release/v1_0/perf-profile-linux-x64.v1.json", ACTOR_PROFILE_PATH),
            ("V1-082", "task_graph.campaign_schema", "ABSENT", ACTOR_SCHEMA_PATH),
            ("V1-082", "task_graph.validator", "MEMORY_ONLY", "ACTOR_CAMPAIGN_SUBTYPE"),
            ("V1-082", "task_graph.fixture_claim", "PERFORMANCE_ROUTE_AMBIGUOUS", "FIXTURE_MODELS_FORBIDDEN"),
            ("V1-082", "task_io.validation_receipt_owner", "V1-082.producer.0", "V1-082.tdd.1"),
            ("V1-082", "task_io.raw_root_binding", "ABSENT", "TETRA_RAW_EVIDENCE"),
            ("V1-082", "campaign.counterbalance", "THREE_LANGUAGE_ORDER_UNFROZEN", "SIX_PERMUTATIONS_REPEAT_FIVE"),
            ("V1-082", "campaign.latency", "UTILITY_ONLY", "FIXED_BUCKETS_AT_LEAST_ONE_MILLION"),
            ("V1-082", "campaign.mtls_implementation", "TRANSCRIPT_MODEL", "TETRA_ACTOR_BROKER_MTLS_V1"),
            ("V1-082", "campaign.dedup", "UNBOUND", "ENABLED_AND_EVENT_COUNT_BOUND"),
            ("V1-026", "validator.actor_campaign", "ABSENT", "STRICT_INDEPENDENT_VALIDATOR"),
            ("V1-081", "fixture_scope", "AMBIGUOUS_PRODUCER_REUSE", "FIXTURE_EQUIVALENCE_ONLY"),
        )
    )
    return tuple(sorted(rows))


REPAIR_ROWS = _repair_rows()


def _repair_rows_digest() -> str:
    raw = "".join("\t".join(row) + "\n" for row in REPAIR_ROWS).encode()
    return hashlib.sha256(raw).hexdigest()


def _path_set_digest() -> str:
    raw = "".join(path + "\n" for path in SOURCE_PATHS).encode()
    return hashlib.sha256(raw).hexdigest()


def _source_content_set_digest(root: Path) -> str:
    digest = hashlib.sha256(b"tetra-v117-source-content-set\0")
    for path in SOURCE_PATHS:
        digest.update(path.encode())
        digest.update(b"\0")
        digest.update(hashlib.sha256((root / path).read_bytes()).digest())
    return digest.hexdigest()


def _validate_source_inventory(root: Path) -> None:
    if tuple(sorted(SOURCE_PATHS)) != SOURCE_PATHS:
        raise ValidationFailure("V117 source inventory is not sorted")
    if len(set(SOURCE_PATHS)) != len(SOURCE_PATHS):
        raise ValidationFailure("V117 source inventory has duplicate paths")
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
            raise ValidationFailure(f"V117 source path is invalid: {path}")


def _extract_projection(text: str, marker: str) -> str:
    begin = f"<!-- BEGIN {marker} -->\n```text\n"
    end = f"```\n<!-- END {marker} -->"
    if text.count(begin) != 1 or text.count(end) != 1:
        raise ValidationFailure(f"V117 decision projection is absent: {marker}")
    return text.split(begin, 1)[1].split(end, 1)[0]


def _normative_projection() -> str:
    return "\n".join(
        (
            "schema=tetra.v1.actor-parity-campaign-authority-successor.v1",
            "decision=ADR-ACTOR-PARITY-CAMPAIGN-AUTHORITY-SUCCESSOR-V1",
            "status=ACTIVE_NORMATIVE_SUCCESSOR",
            "owner=V1-100",
            f"predecessor_manifest={V116_POINTER}",
            f"predecessor_sha256={V116_POINTER_SHA256}",
            f"predecessor_source_commit={V116_SOURCE_COMMIT}",
            f"root_phases={','.join(SOURCE_PHASE_IDS)}",
            f"next_ready_phase={NEXT_READY_PHASE}",
            f"actor_profile={ACTOR_PROFILE_PATH}",
            f"actor_campaign_schema={ACTOR_SCHEMA_PATH}",
            "campaign_schema=tetra.performance.campaign.v1",
            "fixture_scope=FIXTURE_EQUIVALENCE_ONLY",
            "memory_profile_for_actor_campaign=FORBIDDEN",
            "campaign_producer=LIVE_CAUSAL_RAW_OBSERVATIONS_REQUIRED",
            "campaign_validator=STRICT_INDEPENDENT_ACTOR_SUBTYPE",
            "validation_receipt_owner=VALIDATOR_ONLY",
            "counterbalance=SIX_PERMUTATIONS_REPEAT_FIVE",
            "comparison=TETRA_VS_C_AND_RUST_BASELINES",
            "paired_blocks=30",
            "latency_events_min=1000000",
            "mtls_implementation=TETRA_ACTOR_BROKER_MTLS_V1",
            "mtls_dedup=REQUIRED_ENABLED_AND_COUNT_BOUND",
            "external_publication=NOT_AUTHORIZED",
            f"source_path_count={len(SOURCE_PATHS)}",
            f"source_path_set_sha256={SOURCE_PATH_SET_SHA256}",
            f"repair_row_count={len(REPAIR_ROWS)}",
            f"repair_row_set_sha256={REPAIR_ROWS_SHA256}",
            "",
        )
    )


def _repair_rows_projection() -> str:
    return "".join("|".join(row) + "\n" for row in REPAIR_ROWS)


def _decision_text() -> str:
    return (
        "# P20 Actor parity campaign authority successor\n\n"
        "V117 preserves immutable V116.\n"
        "It separates the P20 Actor campaign from the Memory campaign profile.\n"
        "V1-081 remains fixture equivalence only and cannot produce performance evidence.\n"
        "The P20 campaign uses causal raw observations and thirty counterbalanced blocks.\n"
        "It uses fixed latency buckets and an independent validation-only receipt.\n"
        "The mTLS row uses the production Actor broker implementation with dedup enabled.\n"
        "V1-026, V1-081, and V1-082 implementation are the invalidation roots.\n"
        "V1-000A remains the next repository-local phase.\n"
        "No external publication is authorized.\n\n"
        "<!-- BEGIN TETRA_V1_ACTOR_PARITY_CAMPAIGN_AUTHORITY_SUCCESSOR_V1 -->\n"
        "```text\n"
        + _normative_projection()
        + "```\n"
        "<!-- END TETRA_V1_ACTOR_PARITY_CAMPAIGN_AUTHORITY_SUCCESSOR_V1 -->\n\n"
        "<!-- BEGIN TETRA_V1_ACTOR_PARITY_CAMPAIGN_REPAIR_ROWS_V1 -->\n"
        "```text\n"
        + _repair_rows_projection()
        + "```\n"
        "<!-- END TETRA_V1_ACTOR_PARITY_CAMPAIGN_REPAIR_ROWS_V1 -->\n"
    )


def write_contract_sources(root: Path) -> dict[str, Any]:
    path = root / SUCCESSOR_PATH
    path.parent.mkdir(parents=True, exist_ok=True)
    path.write_text(_decision_text(), encoding="utf-8")
    return {"mode": "write-contracts", "path": SUCCESSOR_PATH}


def validate_authority_successor(root: Path, payload: str | None = None) -> None:
    _validate_source_inventory(root)
    if _repair_rows_digest() != REPAIR_ROWS_SHA256:
        raise ValidationFailure("V117 repair-row digest drift")
    if _path_set_digest() != SOURCE_PATH_SET_SHA256:
        raise ValidationFailure("V117 source path-set digest drift")
    text = payload if payload is not None else (root / SUCCESSOR_PATH).read_text()
    if text != _decision_text():
        raise ValidationFailure("V117 decision bytes differ from the renderer")
    if _extract_projection(
        text, "TETRA_V1_ACTOR_PARITY_CAMPAIGN_AUTHORITY_SUCCESSOR_V1"
    ) != _normative_projection():
        raise ValidationFailure("V117 normative projection drift")
    if _extract_projection(
        text, "TETRA_V1_ACTOR_PARITY_CAMPAIGN_REPAIR_ROWS_V1"
    ) != _repair_rows_projection():
        raise ValidationFailure("V117 repair-row projection drift")


def validate_v116_snapshot(root: Path) -> None:
    global _V116_GENERATION_CACHE, _V116_GENERATION_ROOT
    root = root.resolve(strict=True)
    if hashlib.sha256((root / V116_POINTER).read_bytes()).hexdigest() != (
        V116_POINTER_SHA256
    ):
        raise ValidationFailure("immutable Product V116 predecessor drift")
    if _V116_GENERATION_CACHE is not None and _V116_GENERATION_ROOT == root:
        return
    generation = _V116.load_generation(root)
    _V116.validate_generation(root, generation)
    _V116_GENERATION_CACHE = generation
    _V116_GENERATION_ROOT = root


def load_v116_generation(root: Path) -> dict[str, Any]:
    validate_v116_snapshot(root)
    if _V116_GENERATION_CACHE is None:
        raise ValidationFailure("validated Product V116 predecessor is absent")
    return copy.deepcopy(_V116_GENERATION_CACHE)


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
        ("product-orchestration-v116", "product-orchestration-v117"),
        ("tetra.v1.roadmap.task-graph.v116", "tetra.v1.roadmap.task-graph.v117"),
        ("tetra.v1.roadmap.task-io.v116", "tetra.v1.roadmap.task-io.v117"),
        ("tetra.v1.external-capabilities.v115", "tetra.v1.external-capabilities.v116"),
        (
            "tetra.v1.roadmap.evidence-contracts.v115",
            "tetra.v1.roadmap.evidence-contracts.v116",
        ),
        (
            "tetra.v1.roadmap.proof-registry.v116",
            "tetra.v1.roadmap.proof-registry.v117",
        ),
        (
            "tetra.v1.roadmap.proof-case-manifest.v116",
            "tetra.v1.roadmap.proof-case-manifest.v117",
        ),
        ("tetra.v1.roadmap.proof-cases.v116", SCOPED_SCHEMA),
        ("tetra.v1.invalidation-graph.v118", "tetra.v1.invalidation-graph.v119"),
        ("tetra.v1.roadmap.coverage.v116", "tetra.v1.roadmap.coverage.v117"),
        (
            "tetra.v1.roadmap.local-output-contract-catalog.v115",
            "tetra.v1.roadmap.local-output-contract-catalog.v116",
        ),
        (
            "tetra.v1.roadmap-authority-registry.v116",
            "tetra.v1.roadmap-authority-registry.v117",
        ),
        (
            "tetra.v1.roadmap.output-content-registry.v115",
            "tetra.v1.roadmap.output-content-registry.v116",
        ),
        (
            "tetra.v1.roadmap.generation-closure.v114",
            "tetra.v1.roadmap.generation-closure.v115",
        ),
        ("tetra.v1.authority-manifest.v116", "tetra.v1.authority-manifest.v117"),
    )
    for old, new in replacements:
        value = value.replace(old, new)
    return value


def _io_task(container: dict[str, Any], task_id: str) -> dict[str, Any]:
    return next(row for row in container["tasks"] if row["task_id"] == task_id)


def _graph_task(container: dict[str, Any], task_id: str) -> dict[str, Any]:
    return next(row for row in container["tasks"] if row["id"] == task_id)


def _set_generation_identity(generation: dict[str, Any]) -> None:
    generation["generation"] = "product-orchestration-v117"
    schemas = {
        "task_graph": "tetra.v1.roadmap.task-graph.v117",
        "task_io": "tetra.v1.roadmap.task-io.v117",
        "capabilities": "tetra.v1.external-capabilities.v116",
        "evidence": "tetra.v1.roadmap.evidence-contracts.v116",
        "proof_modules": "tetra.v1.roadmap.proof-registry.v117",
        "proof_cases": GLOBAL_SCHEMA,
        "coverage": "tetra.v1.roadmap.coverage.v117",
        "local_output_catalog": (
            "tetra.v1.roadmap.local-output-contract-catalog.v116"
        ),
    }
    for key, schema in schemas.items():
        generation[key].update(
            {"schema": schema, "generation": "product-orchestration-v117"}
        )


def _repair_task_contract(generation: dict[str, Any]) -> None:
    task = _io_task(generation["task_io"], "V1-082")
    command_repairs = {
        "V1-082.tdd.0": (V1_082_OLD_TDD_0, V1_082_TDD_0),
        "V1-082.tdd.1": (V1_082_OLD_TDD_1, V1_082_TDD_1),
        "V1-082.integration.0": (
            V1_082_OLD_INTEGRATION_0,
            V1_082_INTEGRATION_0,
        ),
    }
    for command_id, (old, new) in command_repairs.items():
        command = next(row for row in task["commands"] if row["id"] == command_id)
        if command["argv"] != old:
            raise ValidationFailure(f"V117 predecessor {command_id} drift")
        command["argv"] = copy.deepcopy(new)
    tdd0 = next(row for row in task["commands"] if row["id"] == "V1-082.tdd.0")
    if tdd0["environment_refs"] != ["TETRA_REPORT"]:
        raise ValidationFailure("V117 predecessor V1-082 raw-root binding drift")
    tdd0["environment_refs"] = ["TETRA_RAW_EVIDENCE", "TETRA_REPORT"]
    receipt_edge = next(
        row
        for row in task["command_output_edges"]
        if row["locator"] == "reports/v1_0/actors/v1-082-validation-receipt.json"
    )
    if receipt_edge["producer_command_id"] != "V1-082.producer.0":
        raise ValidationFailure("V117 predecessor validation-receipt owner drift")
    receipt_edge["producer_command_id"] = "V1-082.tdd.1"

    detail = _graph_task(generation["task_graph"], "V1-082")["authored_task_detail"]
    if detail["focused"] != V1_082_OLD_FOCUSED:
        raise ValidationFailure("V117 predecessor V1-082 focused detail drift")
    detail["focused"] = copy.deepcopy(V1_082_FOCUSED)
    old_profile = "G:docs/release/v1_0/perf-profile-linux-x64.v1.json"
    if detail["files"].count(old_profile) != 1:
        raise ValidationFailure("V117 predecessor V1-082 profile scope drift")
    detail["files"].remove(old_profile)
    for path in (
        "G:" + ACTOR_PROFILE_PATH,
        "G:" + ACTOR_SCHEMA_PATH,
        "G:docs/contracts/benchmarks/actor-parity.v1.json",
        "G:tools/cmd/validate-performance-campaign/actorv1/validate.go",
    ):
        if path not in detail["files"]:
            detail["files"].append(path)
    detail["implement"][2] = (
        "Run live causal P20 campaigns with the V1-081 semantic fixture as a parity "
        "precondition only; independently recompute TD-012 throughput and fixed-bucket "
        "p99 while the mTLS row uses the production Actor broker with dedup enabled."
    )
    detail["forbidden"] = (
        "Do not use fixture models, the Memory profile, disabled dedup, a different mTLS "
        "implementation, producer-authored verdicts, threshold waivers or general claims."
    )
    detail["done"] = (
        "Thirty counterbalanced paired blocks and at least one million latency events meet "
        "every frozen ratio with calibrated raw fixed buckets and identical checksum/transcript "
        "digests. The validation-only receipt binds clean source, raw evidence, contract and "
        "producer. The mTLS row uses the production Actor broker with dedup enabled."
    )

    old_path = next(
        row
        for row in task["paths"]
        if row["locator"] == "docs/release/v1_0/perf-profile-linux-x64.v1.json"
    )
    task["paths"].remove(old_path)
    profile_path = copy.deepcopy(old_path)
    profile_path.update(
        {
            "locator": ACTOR_PROFILE_PATH,
            "baseline_producer": "V1-100",
            "producer": "V1-100",
            "producer_closure": ["V1-100"],
        }
    )
    schema_path = copy.deepcopy(profile_path)
    schema_path["locator"] = ACTOR_SCHEMA_PATH
    fixture_path = copy.deepcopy(profile_path)
    fixture_path.update(
        {
            "locator": "docs/contracts/benchmarks/actor-parity.v1.json",
            "baseline_producer": "V1-081",
            "producer": "V1-081",
            "producer_closure": ["V1-081"],
        }
    )
    task["paths"].extend((profile_path, schema_path, fixture_path))
    task["paths"].sort(key=lambda row: (row["locator"], row["access"], row["role"]))

    evidence = next(
        row for row in generation["evidence"]["contracts"] if row["task_id"] == "V1-082"
    )
    for requirement in evidence["task_specific_requirements"]:
        predicate = requirement["pass_predicate"]["predicate_parameters"]
        if predicate.get("locator") != "reports/v1_0/actors/v1-082-validation-receipt.json":
            continue
        requirement["ordered_command_ids"] = ["V1-082.tdd.1"]
        predicate["producer_command_id"] = "V1-082.tdd.1"
        for artifact in requirement["artifact_validators"]:
            artifact["validator_command_id"] = "V1-082.domain_validator.0"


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
        "generation": "product-orchestration-v117",
        "task_case_manifests": [copy.deepcopy(manifest)],
    }


def _successor_invalidation(root: Path, invalidated: list[str]) -> dict[str, Any]:
    return {
        "successor_id": "ACTOR_PARITY_CAMPAIGN_AUTHORITY_SUCCESSOR_V1",
        "owner_task_id": "V1-100",
        "source_phase_id": SOURCE_PHASE_ID,
        "source_phase_ids": list(SOURCE_PHASE_IDS),
        "next_ready_phase_id": NEXT_READY_PHASE,
        "reason": "P20_ACTOR_CAMPAIGN_PROFILE_PRODUCER_VALIDATOR_GAPS",
        "observed_failure_codes": [
            "ACTOR_CAMPAIGN_USED_MEMORY_PROFILE",
            "VALIDATOR_REPORT_DIR_FLAG_UNSUPPORTED",
            "FIXTURE_MODELS_MISROUTED_AS_PERFORMANCE_PRODUCER",
            "CAMPAIGN_SELECTOR_PROVED_ONLY_UTILITY_FUNCTIONS",
            "VALIDATION_RECEIPT_OWNED_BY_PRODUCER",
            "PRODUCTION_MTLS_IMPLEMENTATION_UNBOUND",
            "MTLS_DEDUP_STATE_UNBOUND",
        ],
        "mismatched_task_ids": list(AFFECTED_TASK_IDS),
        "mismatched_command_ids": [
            "V1-082.tdd.0",
            "V1-082.tdd.1",
            "V1-082.integration.0",
        ],
        "mismatched_output_locators": [
            "reports/v1_0/actors/v1-082-validation-receipt.json"
        ],
        "mismatched_output_rows": [
            "V1-082.command_output_edges.validation_receipt_owner"
        ],
        "decision_successor_path": SUCCESSOR_PATH,
        "predecessor_source_commit": V116_SOURCE_COMMIT,
        "predecessor_authority_sha256": V116_POINTER_SHA256,
        "source_binding_count": len(SOURCE_PATHS),
        "source_path_set_sha256": _path_set_digest(),
        "source_content_set_sha256": _source_content_set_digest(root),
        "campaign_profile_change": "ACTOR_SPECIFIC_PROFILE_SEPARATE_FROM_MEMORY",
        "campaign_schema_change": "STRICT_ACTOR_SUBTYPE_OF_TETRA_PERFORMANCE_CAMPAIGN_V1",
        "campaign_validator_change": "INDEPENDENT_FIXED_BUCKET_AND_RATIO_RECOMPUTATION",
        "fixture_scope_change": "V1_081_FIXTURE_EQUIVALENCE_ONLY",
        "mtls_change": "PRODUCTION_BROKER_SAME_IMPLEMENTATION_DEDUP_ENABLED",
        "focused_command_change": "LIVE_PRODUCER_THEN_VALIDATOR_ONLY_RECEIPT",
        "repaired_authority_locators": list(OUTPUT_ORDER),
        "repaired_contract_fields": [
            "task_graph_v1_082_profile_schema_and_focused_detail",
            "task_graph_v1_082_live_campaign_nonclaims",
            "task_io_v1_082_tdd_and_integration_argv",
            "task_io_v1_082_raw_root_binding",
            "task_io_v1_082_validation_receipt_owner",
            "actor_campaign_profile_and_schema",
            "actor_campaign_independent_validator",
            "actor_campaign_fixed_histogram_and_thresholds",
            "actor_campaign_production_mtls_dedup_binding",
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


def _invalidated_phases(
    nodes: list[dict[str, Any]],
    edges: list[dict[str, Any]],
    order: list[str],
) -> list[str]:
    invalidated: set[str] = set()
    for source in SOURCE_PHASE_IDS:
        invalidated.update(_DESCENDANTS(nodes, edges, order, source))
    return [phase for phase in order if phase in invalidated]


def _validate_source_semantics(root: Path) -> None:
    expected = {
        ACTOR_PROFILE_PATH: "76a4881458ce89da424edd005211a441390cbaf1030b0ded75c70a248b95583d",
        ACTOR_SCHEMA_PATH: "4d3613a063ef064335714371671b9a3ca53f086eb0a5ad6f196c0a7fd0ec6e94",
    }
    for path, digest in expected.items():
        if hashlib.sha256((root / path).read_bytes()).hexdigest() != digest:
            raise ValidationFailure(f"V117 Actor campaign source digest drift: {path}")
    profile = json.loads((root / ACTOR_PROFILE_PATH).read_bytes())
    if (
        profile.get("schema") != "tetra.performance.actor-parity-profile.v1"
        or profile.get("campaign_schema_sha256") != expected[ACTOR_SCHEMA_PATH]
        or profile.get("fixture_profile_sha256")
        != "8dd84eeb94af7b287338cdae8e4ed91bb44f5f04fe335e3b56e97c35a597e4dc"
        or profile["campaign"].get("paired_blocks") != 30
        or profile["campaign"].get("warmups") != 3
        or profile["campaign"].get("baseline_languages") != ["c", "rust"]
        or profile["campaign"].get("candidate_language") != "tetra"
        or profile["workloads"][2].get("production_implementation")
        != "TETRA_ACTOR_BROKER_MTLS_V1"
        or profile["workloads"][2].get("dedup_required") is not True
    ):
        raise ValidationFailure("V117 Actor campaign profile semantics drift")
    validator = (
        root / "tools/cmd/validate-performance-campaign/actorv1/contract.go"
    ).read_text() + (
        root / "tools/cmd/validate-performance-campaign/actorv1/validate.go"
    ).read_text()
    for fragment in (
        "SIX_PERMUTATION_COUNTERBALANCE_REPEAT_FIVE_V1",
        "latency histogram does not contain the required events",
        "production mTLS run did not preserve dedup and runtime identity",
        "THROUGHPUT_FLOOR_NOT_MET",
        "P99_CEILING_EXCEEDED",
    ):
        if fragment not in validator:
            raise ValidationFailure(f"V117 Actor campaign validator drift: {fragment}")


def _build_generation_uncached(root: Path) -> dict[str, Any]:
    validate_authority_successor(root)
    predecessor = load_v116_generation(root)
    generation = _replace(copy.deepcopy(predecessor))
    _set_generation_identity(generation)
    _repair_task_contract(generation)
    selector_repair = _BASE._refresh_selector_identities(
        generation["proof_cases"]
    )
    if selector_repair["after"]["case_count"] != 0:
        raise ValidationFailure("V117 versioned selector refresh is incomplete")
    _BASE._recompute_proof_closure(generation)
    generation["scoped_proof_cases"] = _scoped_proof_cases(generation)
    nodes, edges, order = _PHASE_PROJECTION(generation["task_graph"])
    invalidated = _invalidated_phases(nodes, edges, order)
    generation["invalidation"] = {
        "schema": "tetra.v1.invalidation-graph.v119",
        "generation": "product-orchestration-v117",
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
            "authority_repair_ready_phase_id": NEXT_READY_PHASE,
            "authority_repair_root_phase_ids": list(SOURCE_PHASE_IDS),
            "predecessor_authority_sha256": V116_POINTER_SHA256,
            "prior_bootstrap_trust_reusable": True,
            "prior_product_implementation_reusable_outside_invalidation": True,
            "prior_product_evidence_reusable": False,
        }
    )
    generation["transition_policy"] = transition
    return generation


def _build_generation(root: Path) -> dict[str, Any]:
    global _V117_GENERATION_CACHE, _V117_GENERATION_ROOT
    root = root.resolve(strict=True)
    if _V117_GENERATION_CACHE is None or _V117_GENERATION_ROOT != root:
        _V117_GENERATION_CACHE = _build_generation_uncached(root)
        _V117_GENERATION_ROOT = root
    return copy.deepcopy(_V117_GENERATION_CACHE)


def load_generation(root: Path) -> dict[str, Any]:
    manifest = json.loads((root / ACTIVE_POINTER).read_bytes())
    return {
        "generation": manifest["generation"],
        "task_graph": json.loads((root / OUTPUT_ORDER[0]).read_bytes()),
        "task_io": json.loads((root / OUTPUT_ORDER[1]).read_bytes()),
        "capabilities": json.loads((root / OUTPUT_ORDER[2]).read_bytes()),
        "evidence": json.loads((root / OUTPUT_ORDER[3]).read_bytes()),
        "proof_modules": json.loads((root / OUTPUT_ORDER[4]).read_bytes()),
        "proof_cases": json.loads((root / OUTPUT_ORDER[5]).read_bytes()),
        "invalidation": json.loads((root / OUTPUT_ORDER[6]).read_bytes()),
        "coverage": json.loads((root / OUTPUT_ORDER[7]).read_bytes()),
        "local_output_catalog": json.loads((root / OUTPUT_ORDER[8]).read_bytes()),
        "scoped_proof_cases": json.loads(
            (root / SCOPED_PROOF_CASES_PATH).read_bytes()
        ),
        "native_authority": manifest["native_authority"],
        "transition_policy": manifest["transition_policy"],
        "promotion_policy": manifest["promotion_policy"],
    }


def _validate_repair(root: Path, generation: dict[str, Any]) -> None:
    task = _io_task(generation["task_io"], "V1-082")
    expected = {
        "V1-082.tdd.0": V1_082_TDD_0,
        "V1-082.tdd.1": V1_082_TDD_1,
        "V1-082.integration.0": V1_082_INTEGRATION_0,
    }
    for command_id, argv in expected.items():
        command = next(row for row in task["commands"] if row["id"] == command_id)
        if command["argv"] != argv:
            raise ValidationFailure(f"V117 {command_id} repair drift")
    tdd0 = next(row for row in task["commands"] if row["id"] == "V1-082.tdd.0")
    if tdd0["environment_refs"] != ["TETRA_RAW_EVIDENCE", "TETRA_REPORT"]:
        raise ValidationFailure("V117 V1-082 raw-root environment binding drift")
    receipt_edge = next(
        row
        for row in task["command_output_edges"]
        if row["locator"] == "reports/v1_0/actors/v1-082-validation-receipt.json"
    )
    if receipt_edge["producer_command_id"] != "V1-082.tdd.1":
        raise ValidationFailure("V117 validation-only receipt owner drift")
    detail = _graph_task(generation["task_graph"], "V1-082")["authored_task_detail"]
    required_files = {
        "G:" + ACTOR_PROFILE_PATH,
        "G:" + ACTOR_SCHEMA_PATH,
        "G:docs/contracts/benchmarks/actor-parity.v1.json",
        "G:tools/cmd/validate-performance-campaign/actorv1/validate.go",
    }
    if (
        detail["focused"] != V1_082_FOCUSED
        or not required_files.issubset(detail["files"])
        or "G:docs/release/v1_0/perf-profile-linux-x64.v1.json" in detail["files"]
        or "production Actor broker with dedup enabled" not in detail["done"]
        or "fixture models" not in detail["forbidden"]
    ):
        raise ValidationFailure("V117 V1-082 Actor campaign task scope drift")
    locators = {row["locator"] for row in task["paths"]}
    if (
        ACTOR_PROFILE_PATH not in locators
        or ACTOR_SCHEMA_PATH not in locators
        or "docs/contracts/benchmarks/actor-parity.v1.json" not in locators
        or "docs/release/v1_0/perf-profile-linux-x64.v1.json" in locators
    ):
        raise ValidationFailure("V117 V1-082 Actor campaign path closure drift")
    evidence = next(
        row for row in generation["evidence"]["contracts"] if row["task_id"] == "V1-082"
    )
    receipt_requirement = next(
        row
        for row in evidence["task_specific_requirements"]
        if row["pass_predicate"]["predicate_parameters"].get("locator")
        == "reports/v1_0/actors/v1-082-validation-receipt.json"
    )
    if (
        receipt_requirement["ordered_command_ids"] != ["V1-082.tdd.1"]
        or receipt_requirement["pass_predicate"]["predicate_parameters"].get(
            "producer_command_id"
        )
        != "V1-082.tdd.1"
    ):
        raise ValidationFailure("V117 V1-082 receipt proof ownership drift")
    transition = generation["transition_policy"]
    if (
        transition.get("authority_repair_ready_phase_id") != NEXT_READY_PHASE
        or transition.get("authority_repair_root_phase_ids")
        != list(SOURCE_PHASE_IDS)
    ):
        raise ValidationFailure("V117 transition readiness drift")
    _validate_source_semantics(root)


def _validate_proof_closure(generation: dict[str, Any]) -> None:
    selector_issues = _BASE._selector_identity_issues(generation)
    if selector_issues:
        raise ValidationFailure(
            "V117 selector identity mismatch: " + ", ".join(selector_issues[:8])
        )
    mismatches = _BASE._proof_ref_mismatches(generation)
    if mismatches:
        raise ValidationFailure(
            "V117 proof-reference closure mismatch: "
            + ", ".join(sorted(set(mismatches)))
        )
    recomputed = copy.deepcopy(generation)
    _BASE._recompute_proof_closure(recomputed)
    for key in ("proof_modules", "proof_cases", "task_io", "evidence"):
        if recomputed[key] != generation[key]:
            raise ValidationFailure(f"V117 {key} digest closure drift")
    predecessor = load_v116_generation(ROOT)
    if (
        generation["proof_cases"]["expanded_case_count"]
        != predecessor["proof_cases"]["expanded_case_count"]
    ):
        raise ValidationFailure("V117 proof-case cardinality drift")


def validate_generation(root: Path, generation: dict[str, Any]) -> None:
    validate_v116_snapshot(root)
    if generation.get("generation") != "product-orchestration-v117":
        raise ValidationFailure("V117 generation identity mismatch")
    schemas = {
        "task_graph": "tetra.v1.roadmap.task-graph.v117",
        "task_io": "tetra.v1.roadmap.task-io.v117",
        "capabilities": "tetra.v1.external-capabilities.v116",
        "evidence": "tetra.v1.roadmap.evidence-contracts.v116",
        "proof_modules": "tetra.v1.roadmap.proof-registry.v117",
        "proof_cases": GLOBAL_SCHEMA,
        "coverage": "tetra.v1.roadmap.coverage.v117",
        "local_output_catalog": (
            "tetra.v1.roadmap.local-output-contract-catalog.v116"
        ),
    }
    for key, schema in schemas.items():
        if generation[key].get("schema") != schema:
            raise ValidationFailure(f"V117 {key} schema mismatch")
        if generation[key].get("generation") != "product-orchestration-v117":
            raise ValidationFailure(f"V117 {key} generation mismatch")
    _validate_repair(root, generation)
    _validate_proof_closure(generation)
    nodes, edges, order = _PHASE_PROJECTION(generation["task_graph"])
    invalidated = _invalidated_phases(nodes, edges, order)
    invalidation = generation["invalidation"]
    if (
        invalidation.get("schema") != "tetra.v1.invalidation-graph.v119"
        or invalidation.get("generation") != "product-orchestration-v117"
        or invalidation.get("phase_nodes") != nodes
        or invalidation.get("phase_edges") != edges
        or invalidation.get("phase_topological_order") != order
        or invalidation.get("phase_node_count") != len(nodes)
        or invalidation.get("phase_edge_count") != len(edges)
        or invalidation.get("phase_cycle_count") != 0
        or invalidation.get("authority_successor_invalidation")
        != _successor_invalidation(root, invalidated)
    ):
        raise ValidationFailure("V117 invalidation closure mismatch")
    scoped = generation["scoped_proof_cases"]
    scoped_manifest = next(
        row
        for row in generation["proof_cases"]["task_case_manifests"]
        if row["task_id"] == "V1-023I"
    )
    if (
        scoped.get("schema") != SCOPED_SCHEMA
        or scoped.get("generation") != "product-orchestration-v117"
        or scoped.get("task_case_manifests") != [scoped_manifest]
    ):
        raise ValidationFailure("V117 scoped proof registry drift")
    if generation != _build_generation(root):
        raise ValidationFailure("V117 generation differs from exact successor")


def readiness_report(root: Path, generation: dict[str, Any]) -> dict[str, Any]:
    validate_generation(root, generation)
    invalidated = generation["invalidation"]["authority_successor_invalidation"][
        "invalidated_phase_ids"
    ]
    return {
        "ready_phase_count": 1,
        "next_ready_phase": NEXT_READY_PHASE,
        "repository_local_phase_ids": [NEXT_READY_PHASE],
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
        "# Tetra v1 Product Orchestration V117 P20 Actor campaign authority repair\n\n"
        "V117 preserves immutable V116.\n"
        "The Actor campaign uses its own frozen profile and strict campaign subtype.\n"
        "V1-081 remains fixture-equivalence evidence only.\n"
        "The independent validator owns the validation-only receipt.\n"
        "Thirty counterbalanced blocks and fixed latency buckets are mandatory.\n"
        "The mTLS row binds the production Actor broker with dedup enabled.\n"
        "V1-026, V1-081, and V1-082 implementation are the invalidation roots.\n"
        "V1-000A implementation remains the next repository-local phase.\n"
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
            "schema": "tetra.v1.roadmap-authority-registry.v117",
            "generation": "product-orchestration-v117",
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
            "schema": "tetra.v1.roadmap.output-content-registry.v116",
            "generation": "product-orchestration-v117",
            "rows": output_rows,
            "row_count": len(output_rows),
        },
        canonical=True,
    )
    values[OUTPUT_ORDER[12]] = _appendix().encode()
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
            "schema": "tetra.v1.roadmap.generation-closure.v115",
            "generation": "product-orchestration-v117",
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
        b"tetra-product-orchestration-v117\0"
        + b"".join(
            bytes.fromhex(row["sha256"])
            for row in [*content_rows, *source_rows]
        )
    ).hexdigest()
    values[ACTIVE_POINTER] = _json_bytes(
        {
            "schema": "tetra.v1.authority-manifest.v117",
            "manifest_version": 117,
            "generation": "product-orchestration-v117",
            "active": True,
            "predecessor": {
                "path": V116_POINTER,
                "sha256": V116_POINTER_SHA256,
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


def _matches_output(path: Path, expected: bytes) -> bool:
    return _V116._matches_output(path, expected)


def _validate_output_bytes(root: Path, outputs: dict[str, bytes]) -> None:
    if tuple(outputs) != OUTPUT_ORDER:
        raise ValidationFailure("partial or reordered V117 generation")
    for path, payload in outputs.items():
        if path == OUTPUT_ORDER[12]:
            continue
        value = json.loads(payload)
        if payload != _json_bytes(value, canonical=True):
            raise ValidationFailure(f"noncanonical V117 JSON member: {path}")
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
            raise ValidationFailure(f"mixed or stale V117 member: {path}")
    for path, row in zip(SOURCE_PATHS, manifest["source_rows"], strict=True):
        payload = (root / path).read_bytes()
        expected = {
            "path": path,
            "bytes_u64": str(len(payload)),
            "sha256": hashlib.sha256(payload).hexdigest(),
        }
        if row != expected:
            raise ValidationFailure(f"V117 renderer source binding drift: {path}")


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
                "authoritative V117 successor differs: " + ", ".join(stale)
            )
        del outputs
        gc.collect()
        generation = load_generation(root)
        validate_generation(root, generation)
        readiness_report(root, generation)
        return {"mode": "check", "status": "current", "output_count": output_count}
    journal = root / JOURNAL
    if journal.exists():
        raise ValidationFailure("pending V117 transaction requires manual audit")
    stage = Path(
        tempfile.mkdtemp(prefix=".product-orchestration-v117-stage-", dir=root)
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
                "published V117 member differs: " + ", ".join(stale)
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
        description="Product Orchestration V117 P20 Actor campaign renderer"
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
        print(f"product-orchestration-v117: {error}", file=os.sys.stderr)
        return 1
    print(json.dumps(result, sort_keys=True))
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
