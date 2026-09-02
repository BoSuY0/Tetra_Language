#!/usr/bin/env python3
"""Render V114 with phase-correct final Actor broker materialization."""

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
    """The V114 successor is partial, stale, or authority-incompatible."""


ROOT = Path(__file__).resolve().parents[3]
V113_MODULE_PATH = ROOT / "scripts/release/v1_0/product_orchestration_v113.py"
V113_POINTER = "docs/contracts/release/v1-authority-manifest.v113.json"
V113_POINTER_SHA256 = (
    "16b4b845b3b6c197c2a6023e5587d55f99b434e08bc1ebfe9fff78e62448e345"
)
V113_SOURCE_COMMIT = "249ded250cb60e495ef91033258c665e52334723"
SUCCESSOR_PATH = (
    "docs/architecture/actor_broker_final_materialization_phase_successor_v1.md"
)
TASK_ID = "V1-074"
SOURCE_PHASE_ID = "V1-069C#implementation"
IMAGE_CLOSURE = "reports/v1_0/actors/actor-broker-image-closure.json"
RELINK_PROOF = "reports/v1_0/actor/broker-relink-producer.json"
FINAL_OUTPUTS = (
    "reports/v1_0/actors/tetra-actor-broker",
    "reports/v1_0/actors/actor-broker-selected-objects.json",
    "reports/v1_0/actors/actor-broker-link.map",
    "reports/v1_0/actors/actor-broker-relink.json",
    "reports/v1_0/actors/actor-broker-source-offer.json",
    "reports/v1_0/actors/tetra-actor-broker-relink-v1.tar.gz",
)
SCOPED_SCHEMA = "tetra.v1.roadmap.proof-cases.v114"
GLOBAL_SCHEMA = "tetra.v1.roadmap.proof-case-manifest.v114"
V113_OUTPUT_ORDER = (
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
    V113_POINTER,
)
OUTPUT_ORDER = (
    "docs/contracts/release/v1-roadmap-task-graph.v114.json",
    "docs/contracts/release/v1-roadmap-task-io.v114.json",
    "docs/contracts/release/v1-external-capabilities.v113.json",
    "docs/contracts/release/v1-roadmap-evidence-contracts.v113.json",
    "docs/contracts/release/v1-roadmap-proof-modules.v114.json",
    "docs/contracts/release/v1-roadmap-proof-cases.v114.json",
    "docs/contracts/release/v1-roadmap-invalidation-dag.v116.json",
    "docs/contracts/release/v1-roadmap-coverage.v114.json",
    "docs/contracts/release/v1-roadmap-local-output-catalog.v113.json",
    "docs/contracts/release/v1-roadmap-authority-registry.v114.json",
    "docs/contracts/release/v1-roadmap-output-content-registry.v113.json",
    "docs/contracts/release/v1-roadmap-generation-closure.v112.json",
    (
        "docs/plans/2026-08-26-tetra-v1-product-orchestration-v114-"
        "actor-broker-final-materialization-phase-authority-successor.md"
    ),
    "docs/contracts/release/v1-roadmap-proof-cases-v1-023i.v114.json",
    "docs/contracts/release/v1-authority-manifest.v114.json",
)
ACTIVE_POINTER = OUTPUT_ORDER[-1]
SCOPED_PROOF_CASES_PATH = OUTPUT_ORDER[13]
V113_TEST_PATH = (
    "tools/scriptstest/release_v10/"
    "product_orchestration_v113_p16_backfill_phase_authority_"
    "successor_test.py"
)
V114_TEST_PATH = (
    "tools/scriptstest/release_v10/"
    "product_orchestration_v114_actor_broker_final_materialization_"
    "phase_authority_successor_test.py"
)
SOURCE_PATHS = tuple(
    sorted(
        (
            V113_POINTER,
            "scripts/release/v1_0/product_orchestration_v113.py",
            "scripts/release/v1_0/validate-v1-roadmap-v113.py",
            V113_TEST_PATH,
            "scripts/release/v1_0/product_orchestration_v114.py",
            "scripts/release/v1_0/validate-v1-roadmap-v114.py",
            V114_TEST_PATH,
            SUCCESSOR_PATH,
            "tools/cmd/build-actor-broker/main.go",
            "tools/cmd/build-actor-broker/main_test.go",
        )
    )
)


def _constant_digest(value: Any) -> str:
    return hashlib.sha256(
        json.dumps(
            value,
            ensure_ascii=False,
            separators=(",", ":"),
            sort_keys=True,
        ).encode("utf-8")
    ).hexdigest()


OLD_TDD_ARGV = [
    "go",
    "test",
    "-buildvcs=false",
    "./tools/...",
    "-run",
    "BrokerAggregate",
    "-count=1",
]
TDD_ARGV = [
    "go",
    "test",
    "-buildvcs=false",
    "./tools/cmd/build-actor-broker",
    "-run",
    "BrokerAggregate",
    "-count=1",
]
OLD_INTEGRATION_1_ARGV = [
    "go",
    "run",
    "-buildvcs=false",
    "./tools/cmd/build-actor-broker",
    "--lock",
    "docs/release/v1_0/toolchain-lock.v2.json",
    "--phase",
    "final",
    "--network",
    "deny",
    "--double-clean",
    "--out",
    "${TETRA_EVIDENCE_ROOT}/actors/final-broker",
]
INTEGRATION_1_ARGV = [
    *OLD_INTEGRATION_1_ARGV,
    "--publish-root",
    "reports/v1_0/actors",
]
OLD_INTEGRATION_2_ARGV = [
    "go",
    "run",
    "-buildvcs=false",
    "./tools/cmd/validate-actor-broker-relink",
    "--archive",
    FINAL_OUTPUTS[5],
    "--network",
    "deny",
    "--double-clean",
    "--expected",
    FINAL_OUTPUTS[0],
]
INTEGRATION_2_ARGV = [
    "go",
    "run",
    "-buildvcs=false",
    "./tools/cmd/validate-actor-broker-relink",
    "--image-closure",
    IMAGE_CLOSURE,
    "--relink-proof",
    RELINK_PROOF,
    "--elf",
    FINAL_OUTPUTS[0],
]
OLD_GRAPH_FOCUSED = [
    "go test -race -buildvcs=false ./cli/internal/actornet -run "
    "'BrokerLauncher|BrokerDeploy|BrokerDrain' -count=1",
    "go test -buildvcs=false ./tools/... -run 'BrokerAggregate' -count=1",
    (
        "go test -buildvcs=false ./tools/cmd/build-actor-broker "
        "./tools/cmd/validate-actor-broker-relink -count=1"
    ),
]
GRAPH_FOCUSED = [
    OLD_GRAPH_FOCUSED[0],
    (
        "go test -buildvcs=false ./tools/cmd/build-actor-broker "
        "-run 'BrokerAggregate' -count=1"
    ),
    OLD_GRAPH_FOCUSED[2],
]
OLD_GRAPH_INTEGRATION = [
    (
        "go test -buildvcs=false ./cli/internal/actornet "
        "-run 'BrokerLauncherIntegration' -count=20"
    ),
    (
        "go run -buildvcs=false ./tools/cmd/build-actor-broker "
        "--lock docs/release/v1_0/toolchain-lock.v2.json --phase final "
        "--network deny --double-clean "
        "--out ${TETRA_EVIDENCE_ROOT}/actors/final-broker"
    ),
    (
        "go run -buildvcs=false ./tools/cmd/validate-actor-broker-relink "
        "--archive reports/v1_0/actors/tetra-actor-broker-relink-v1.tar.gz "
        "--network deny --double-clean "
        "--expected reports/v1_0/actors/tetra-actor-broker"
    ),
]
GRAPH_INTEGRATION = [
    OLD_GRAPH_INTEGRATION[0],
    OLD_GRAPH_INTEGRATION[1] + " --publish-root reports/v1_0/actors",
    (
        "go run -buildvcs=false ./tools/cmd/validate-actor-broker-relink "
        f"--image-closure {IMAGE_CLOSURE} --relink-proof {RELINK_PROOF} "
        f"--elf {FINAL_OUTPUTS[0]}"
    ),
]


def _repair_rows() -> tuple[tuple[str, str, str, str], ...]:
    rows: list[tuple[str, str, str, str]] = []
    for locator in FINAL_OUTPUTS:
        rows.extend(
            (
                (
                    TASK_ID,
                    f"output[{locator}].availability_phase",
                    "implementation",
                    "evidence",
                ),
                (
                    TASK_ID,
                    f"output[{locator}].producer_command_id",
                    "V1-074.implementation_producer.0",
                    "V1-074.integration.1",
                ),
                (
                    TASK_ID,
                    f"catalog[{locator}].availability_phase",
                    "implementation",
                    "evidence",
                ),
                (
                    TASK_ID,
                    f"proof[{locator}].producer_command_id",
                    "V1-074.implementation_producer.0",
                    "V1-074.integration.1",
                ),
                (
                    TASK_ID,
                    f"evidence[{locator}].producer_command_id",
                    "V1-074.implementation_producer.0",
                    "V1-074.integration.1",
                ),
            )
        )
    rows.extend(
        (
            (
                TASK_ID,
                "tdd.1.argv_sha256",
                _constant_digest(OLD_TDD_ARGV),
                _constant_digest(TDD_ARGV),
            ),
            (
                TASK_ID,
                "integration.1.argv_sha256",
                _constant_digest(OLD_INTEGRATION_1_ARGV),
                _constant_digest(INTEGRATION_1_ARGV),
            ),
            (
                TASK_ID,
                "integration.2.argv_sha256",
                _constant_digest(OLD_INTEGRATION_2_ARGV),
                _constant_digest(INTEGRATION_2_ARGV),
            ),
            (
                TASK_ID,
                "task_graph.focused_sha256",
                _constant_digest(OLD_GRAPH_FOCUSED),
                _constant_digest(GRAPH_FOCUSED),
            ),
            (
                TASK_ID,
                "task_graph.integration_sha256",
                _constant_digest(OLD_GRAPH_INTEGRATION),
                _constant_digest(GRAPH_INTEGRATION),
            ),
            (
                TASK_ID,
                "proof_aggregate.producer_command_ids",
                "V1-074.implementation_producer.0,V1-074.producer.0",
                (
                    "V1-074.implementation_producer.0,V1-074.integration.1,"
                    "V1-074.producer.0"
                ),
            ),
            (
                TASK_ID,
                "evidence_aggregate.ordered_command_ids",
                "V1-074.implementation_producer.0,V1-074.producer.0",
                (
                    "V1-074.implementation_producer.0,V1-074.integration.1,"
                    "V1-074.producer.0"
                ),
            ),
        )
    )
    return tuple(sorted(rows))


REPAIR_ROWS = _repair_rows()
REPAIR_ROWS_SHA256 = (
    "dfb97071d5ba1ab488f5ff3e5a3dc75e3b87a78988ccd729223ec704f416366d"
)
JOURNAL = ".product-orchestration-v114-transaction.json"


def _load_v113_module():
    spec = importlib.util.spec_from_file_location(
        "tetra_product_orchestration_v113_for_v114", V113_MODULE_PATH
    )
    if spec is None or spec.loader is None:
        raise ValidationFailure("Product Orchestration V113 renderer is unavailable")
    module = importlib.util.module_from_spec(spec)
    spec.loader.exec_module(module)
    return module


_V113 = _load_v113_module()
_BASE = _V113._BASE
_PHASE_PROJECTION = _V113._PHASE_PROJECTION
_DESCENDANTS = _V113._DESCENDANTS
_PATH_REPLACEMENTS = dict(zip(V113_OUTPUT_ORDER, OUTPUT_ORDER, strict=True))
_V113_GENERATION_CACHE: dict[str, Any] | None = None
_V113_GENERATION_ROOT: Path | None = None
_V114_GENERATION_CACHE: dict[str, Any] | None = None
_V114_GENERATION_ROOT: Path | None = None


def _json_bytes(value: Any, *, canonical: bool = False) -> bytes:
    return _V113._json_bytes(value, canonical=canonical)


def _load(root: Path, relative: str) -> dict[str, Any]:
    return _V113._load(root, relative)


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
        ("product-orchestration-v113", "product-orchestration-v114"),
        ("tetra.v1.roadmap.task-graph.v113", "tetra.v1.roadmap.task-graph.v114"),
        ("tetra.v1.roadmap.task-io.v113", "tetra.v1.roadmap.task-io.v114"),
        ("tetra.v1.external-capabilities.v112", "tetra.v1.external-capabilities.v113"),
        (
            "tetra.v1.roadmap.evidence-contracts.v112",
            "tetra.v1.roadmap.evidence-contracts.v113",
        ),
        (
            "tetra.v1.roadmap.proof-registry.v113",
            "tetra.v1.roadmap.proof-registry.v114",
        ),
        (
            "tetra.v1.roadmap.proof-case-manifest.v113",
            "tetra.v1.roadmap.proof-case-manifest.v114",
        ),
        ("tetra.v1.roadmap.proof-cases.v113", SCOPED_SCHEMA),
        ("tetra.v1.invalidation-graph.v115", "tetra.v1.invalidation-graph.v116"),
        ("tetra.v1.roadmap.coverage.v113", "tetra.v1.roadmap.coverage.v114"),
        (
            "tetra.v1.roadmap.local-output-contract-catalog.v112",
            "tetra.v1.roadmap.local-output-contract-catalog.v113",
        ),
        (
            "tetra.v1.roadmap-authority-registry.v113",
            "tetra.v1.roadmap-authority-registry.v114",
        ),
        (
            "tetra.v1.roadmap.output-content-registry.v112",
            "tetra.v1.roadmap.output-content-registry.v113",
        ),
        (
            "tetra.v1.roadmap.generation-closure.v111",
            "tetra.v1.roadmap.generation-closure.v112",
        ),
        ("tetra.v1.authority-manifest.v113", "tetra.v1.authority-manifest.v114"),
    )
    for old, new in replacements:
        value = value.replace(old, new)
    return value


def _validate_source_inventory(root: Path) -> None:
    if tuple(sorted(SOURCE_PATHS)) != SOURCE_PATHS:
        raise ValidationFailure("V114 source inventory is not sorted")
    if len(set(SOURCE_PATHS)) != len(SOURCE_PATHS):
        raise ValidationFailure("V114 source inventory has duplicate paths")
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
            raise ValidationFailure(f"V114 source path is invalid: {path}")


def _path_set_digest() -> str:
    payload = "".join(path + "\n" for path in SOURCE_PATHS).encode("utf-8")
    return hashlib.sha256(payload).hexdigest()


def _source_content_set_digest(root: Path) -> str:
    digest = hashlib.sha256(b"tetra-v114-source-content-set\0")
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


def validate_v113_snapshot(root: Path) -> None:
    global _V113_GENERATION_CACHE, _V113_GENERATION_ROOT
    root = root.resolve(strict=True)
    if hashlib.sha256((root / V113_POINTER).read_bytes()).hexdigest() != (
        V113_POINTER_SHA256
    ):
        raise ValidationFailure("immutable Product V113 predecessor drift")
    if _V113_GENERATION_CACHE is not None and _V113_GENERATION_ROOT == root:
        return
    generation = _V113.load_generation(root)
    _V113.validate_generation(root, generation)
    _V113_GENERATION_CACHE = generation
    _V113_GENERATION_ROOT = root


def load_v113_generation(root: Path) -> dict[str, Any]:
    validate_v113_snapshot(root)
    if _V113_GENERATION_CACHE is None:
        raise ValidationFailure("validated Product V113 predecessor is absent")
    return copy.deepcopy(_V113_GENERATION_CACHE)


def _io_task(container: dict[str, Any], task_id: str) -> dict[str, Any]:
    return next(row for row in container["tasks"] if row["task_id"] == task_id)


def _graph_task(container: dict[str, Any], task_id: str) -> dict[str, Any]:
    return next(row for row in container["tasks"] if row["id"] == task_id)


def _extract_projection(text: str, marker: str) -> str:
    begin = f"<!-- BEGIN {marker} -->\n```text\n"
    end = f"```\n<!-- END {marker} -->"
    if text.count(begin) != 1 or text.count(end) != 1:
        raise ValidationFailure(f"V114 decision projection is absent: {marker}")
    return text.split(begin, 1)[1].split(end, 1)[0]



def _normative_projection() -> str:
    return "\n".join(
        (
            (
                "schema=tetra.v1.actor-broker-final-materialization-phase-"
                "authority-successor.v1"
            ),
            (
                "decision=ADR-ACTOR-BROKER-FINAL-MATERIALIZATION-PHASE-"
                "SUCCESSOR-V1"
            ),
            "status=ACTIVE_NORMATIVE_SUCCESSOR",
            "owner=V1-100",
            f"predecessor_manifest={V113_POINTER}",
            f"predecessor_sha256={V113_POINTER_SHA256}",
            f"predecessor_source_commit={V113_SOURCE_COMMIT}",
            f"root_phase={SOURCE_PHASE_ID}",
            f"affected_task={TASK_ID}",
            f"final_output_count={len(FINAL_OUTPUTS)}",
            f"final_output_order_sha256={_constant_digest(list(FINAL_OUTPUTS))}",
            "final_output_availability_phase=evidence",
            "final_output_producer_command=V1-074.integration.1",
            f"tdd_argv_sha256={_constant_digest(TDD_ARGV)}",
            (
                "final_materialization_argv_sha256="
                f"{_constant_digest(INTEGRATION_1_ARGV)}"
            ),
            (
                "final_validation_argv_sha256="
                f"{_constant_digest(INTEGRATION_2_ARGV)}"
            ),
            "locked_producer_owner=V1-069C",
            "locked_producer_phase_parameter=TETRA_PRODUCT_PHASE",
            "clean_root_count=2",
            "network_policy=NO_SOCKET",
            "independent_archive_replay_owner=V1-104",
            f"repair_row_count={len(REPAIR_ROWS)}",
            "repair_row_serialization=owner<TAB>field<TAB>before<TAB>after<LF>",
            f"repair_row_set_sha256={REPAIR_ROWS_SHA256}",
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
        raise ValidationFailure("V114 repair-row digest drifted")
    predecessor = load_v113_generation(root)
    if predecessor["transition_policy"].get(
        "authority_repair_ready_phase_id"
    ) != "V1-077#implementation":
        raise ValidationFailure("V113 readiness precondition drifted")
    task = _io_task(predecessor["task_io"], TASK_ID)
    commands = {row["id"]: row for row in task["commands"]}
    graph_detail = _graph_task(predecessor["task_graph"], TASK_ID)[
        "authored_task_detail"
    ]
    proof = next(
        row
        for row in predecessor["proof_modules"]["proof_contracts"]
        if row["task_id"] == TASK_ID
    )
    aggregate = next(
        row for row in proof["done_claims"] if row["claim_kind"] == "TASK_AGGREGATE"
    )
    evidence = next(
        row
        for row in predecessor["evidence"]["contracts"]
        if row["task_id"] == TASK_ID
    )
    aggregate_requirement = next(
        row
        for row in evidence["task_specific_requirements"]
        if row["claim_id"] == aggregate["claim_id"]
    )
    old_producers = [
        "V1-074.implementation_producer.0",
        "V1-074.producer.0",
    ]
    if (
        commands["V1-074.tdd.1"]["argv"] != OLD_TDD_ARGV
        or commands["V1-074.tdd.1"].get("execution_phase") != "implementation"
        or commands["V1-074.integration.1"]["argv"] != OLD_INTEGRATION_1_ARGV
        or commands["V1-074.integration.1"].get("execution_phase") != "evidence"
        or commands["V1-074.integration.2"]["argv"] != OLD_INTEGRATION_2_ARGV
        or commands["V1-074.integration.2"].get("execution_phase") != "evidence"
        or graph_detail.get("focused") != OLD_GRAPH_FOCUSED
        or graph_detail.get("integration") != OLD_GRAPH_INTEGRATION
        or aggregate.get("producer_command_ids") != old_producers
        or aggregate_requirement.get("ordered_command_ids") != old_producers
    ):
        raise ValidationFailure("V113 V1-074 command precondition drifted")
    for locator in FINAL_OUTPUTS:
        output_path = next(
            row for row in task["paths"] if row["locator"] == locator
        )
        edge = next(
            row
            for row in task["command_output_edges"]
            if row["locator"] == locator
        )
        catalog = next(
            row
            for row in predecessor["local_output_catalog"]["rows"]
            if row["task_id"] == TASK_ID and row["locator"] == locator
        )
        claim = next(
            row
            for row in proof["done_claims"]
            if row["output_locator_ids"] == [locator]
        )
        requirement = next(
            row
            for row in evidence["task_specific_requirements"]
            if row["claim_id"] == claim["claim_id"]
        )
        if (
            output_path.get("availability_phase") != "implementation"
            or output_path.get("consumption_phase") != "evidence"
            or edge.get("producer_command_id")
            != "V1-074.implementation_producer.0"
            or catalog.get("availability_phase") != "implementation"
            or claim.get("producer_command_ids")
            != ["V1-074.implementation_producer.0"]
            or claim.get("predicate_parameters", {}).get(
                "producer_command_id"
            )
            != "V1-074.implementation_producer.0"
            or requirement.get("ordered_command_ids")
            != ["V1-074.implementation_producer.0"]
            or requirement.get("pass_predicate", {})
            .get("predicate_parameters", {})
            .get("producer_command_id")
            != "V1-074.implementation_producer.0"
        ):
            raise ValidationFailure(
                f"V113 V1-074 output precondition drifted: {locator}"
            )
    builder = (root / "tools/cmd/build-actor-broker/main.go").read_text(
        encoding="utf-8"
    )
    builder_tests = (
        root / "tools/cmd/build-actor-broker/main_test.go"
    ).read_text(encoding="utf-8")
    for marker in (
        'case "final":',
        '"${TETRA_PRODUCT_PHASE}"',
        '"publish-root"',
        "two clean roots produced different final broker artifacts",
        "NO_INDEPENDENT_RELINK_REPLAY",
        "NO_EXTERNAL_PUBLICATION",
    ):
        if marker not in builder:
            raise ValidationFailure(f"V114 final builder marker is absent: {marker}")
    for marker in (
        "TestBrokerAggregateFinalMaterializesEqualClosedSet",
        "TestBrokerAggregateFinalRejectsDifferentCleanRoots",
        "TestBrokerAggregateFinalLaneIsClosed",
    ):
        if marker not in builder_tests:
            raise ValidationFailure(f"V114 final builder test is absent: {marker}")
    text = (
        (root / SUCCESSOR_PATH).read_text(encoding="utf-8")
        if payload is None
        else payload
    )
    if (
        _extract_projection(
            text,
            "ACTOR_BROKER_FINAL_MATERIALIZATION_PHASE_AUTHORITY_SUCCESSOR_V1",
        )
        != _normative_projection()
    ):
        raise ValidationFailure("V114 normative successor projection drifted")
    if (
        _extract_projection(
            text,
            "ACTOR_BROKER_FINAL_MATERIALIZATION_PHASE_AUTHORITY_REPAIR_ROWS_V1",
        )
        != _repair_rows_projection()
    ):
        raise ValidationFailure("V114 repair-row projection drifted")

def write_contract_sources(root: Path) -> dict[str, Any]:
    validate_authority_successor(root)
    return {"mode": "write-contracts", "status": "current", "written": []}


def _set_generation_identity(generation: dict[str, Any]) -> None:
    generation["generation"] = "product-orchestration-v114"
    schemas = {
        "task_graph": "tetra.v1.roadmap.task-graph.v114",
        "task_io": "tetra.v1.roadmap.task-io.v114",
        "capabilities": "tetra.v1.external-capabilities.v113",
        "evidence": "tetra.v1.roadmap.evidence-contracts.v113",
        "proof_modules": "tetra.v1.roadmap.proof-registry.v114",
        "proof_cases": GLOBAL_SCHEMA,
        "coverage": "tetra.v1.roadmap.coverage.v114",
        "local_output_catalog": (
            "tetra.v1.roadmap.local-output-contract-catalog.v113"
        ),
    }
    for key, schema in schemas.items():
        generation[key].update(
            {"schema": schema, "generation": "product-orchestration-v114"}
        )



def _repair_task_contract(generation: dict[str, Any]) -> None:
    task = _io_task(generation["task_io"], TASK_ID)
    commands = {row["id"]: row for row in task["commands"]}
    commands["V1-074.tdd.1"]["argv"] = copy.deepcopy(TDD_ARGV)
    commands["V1-074.integration.1"]["argv"] = copy.deepcopy(
        INTEGRATION_1_ARGV
    )
    commands["V1-074.integration.2"]["argv"] = copy.deepcopy(
        INTEGRATION_2_ARGV
    )
    graph_detail = _graph_task(generation["task_graph"], TASK_ID)[
        "authored_task_detail"
    ]
    graph_detail["focused"] = copy.deepcopy(GRAPH_FOCUSED)
    graph_detail["integration"] = copy.deepcopy(GRAPH_INTEGRATION)

    proof = next(
        row
        for row in generation["proof_modules"]["proof_contracts"]
        if row["task_id"] == TASK_ID
    )
    evidence = next(
        row
        for row in generation["evidence"]["contracts"]
        if row["task_id"] == TASK_ID
    )
    integration_id = "V1-074.integration.1"
    for locator in FINAL_OUTPUTS:
        output_path = next(
            row for row in task["paths"] if row["locator"] == locator
        )
        output_path["availability_phase"] = "evidence"
        edge = next(
            row
            for row in task["command_output_edges"]
            if row["locator"] == locator
        )
        edge["producer_command_id"] = integration_id
        catalog = next(
            row
            for row in generation["local_output_catalog"]["rows"]
            if row["task_id"] == TASK_ID and row["locator"] == locator
        )
        catalog["availability_phase"] = "evidence"
        claim = next(
            row
            for row in proof["done_claims"]
            if row["output_locator_ids"] == [locator]
        )
        claim["producer_command_ids"] = [integration_id]
        claim["predicate_parameters"]["producer_command_id"] = integration_id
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
            if row["locator"] == locator
        )
        dispatch_artifact["predicate_parameters_sha256"] = parameters_digest

    output_claims = [
        row
        for row in proof["done_claims"]
        if row["claim_kind"] == "DECLARED_OUTPUT"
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
        "generation": "product-orchestration-v114",
        "task_case_manifests": [copy.deepcopy(manifest)],
    }



def _successor_invalidation(root: Path, invalidated: list[str]) -> dict[str, Any]:
    return {
        "successor_id": (
            "ACTOR_BROKER_FINAL_MATERIALIZATION_PHASE_AUTHORITY_SUCCESSOR_V1"
        ),
        "owner_task_id": "V1-100",
        "source_phase_id": SOURCE_PHASE_ID,
        "source_phase_ids": [SOURCE_PHASE_ID],
        "next_ready_phase_id": SOURCE_PHASE_ID,
        "reason": "FINAL_BROKER_OUTPUTS_REQUIRE_EVIDENCE_PHASE_MATERIALIZATION",
        "observed_failure_codes": [
            "V1_074_IMPLEMENTATION_FINAL_OUTPUTS_ABSENT",
            "V1_074_FINAL_PHASE_UNSUPPORTED",
            "V1_074_RELINK_VALIDATOR_ARGV_UNSUPPORTED",
            "V1_074_BROKER_AGGREGATE_TEST_SELECTOR_EMPTY",
        ],
        "mismatched_task_ids": [TASK_ID],
        "mismatched_command_ids": [
            "V1-074.implementation_producer.0",
            "V1-074.tdd.1",
            "V1-074.integration.1",
            "V1-074.integration.2",
        ],
        "mismatched_output_locators": list(FINAL_OUTPUTS),
        "mismatched_output_rows": [
            {"task_id": TASK_ID, "locator": locator}
            for locator in FINAL_OUTPUTS
        ],
        "decision_successor_path": SUCCESSOR_PATH,
        "predecessor_source_commit": V113_SOURCE_COMMIT,
        "predecessor_authority_sha256": V113_POINTER_SHA256,
        "source_binding_count": len(SOURCE_PATHS),
        "source_path_set_sha256": _path_set_digest(),
        "source_content_set_sha256": _source_content_set_digest(root),
        "implementation_producer_change": "REMOVE_FINAL_EVIDENCE_ARTIFACTS",
        "output_owner_change": "NONE",
        "consumption_phase_change": "NONE",
        "availability_phase_change": "IMPLEMENTATION_TO_EVIDENCE",
        "evidence_producer_change": "BIND_FINAL_OUTPUTS_TO_INTEGRATION_1",
        "publication_boundary_change": "NONE",
        "added_input_locators": [],
        "added_output_locators": [],
        "added_environment_bindings": [],
        "focused_command_change": "BIND_NONEMPTY_BROKER_AGGREGATE_TEST_PACKAGE",
        "integration_command_change": (
            "FINAL_MATERIALIZATION_AND_SUPPORTED_RELINK_VALIDATOR_INTERFACE"
        ),
        "readiness_root_change": "V1_077_TO_V1_069C",
        "repaired_authority_locators": list(OUTPUT_ORDER),
        "repaired_contract_fields": [
            "task_graph_focused_detail",
            "task_graph_integration_detail",
            "task_io_final_output_availability_phase",
            "task_io_final_output_producer_edges",
            "task_io_tdd_1_argv",
            "task_io_integration_1_argv",
            "task_io_integration_2_argv",
            "local_output_catalog_final_output_availability_phase",
            "proof_final_output_producer_command_ids",
            "proof_aggregate_producer_command_ids",
            "evidence_final_output_producer_command_ids",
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
    predecessor = load_v113_generation(root)
    generation = _replace(copy.deepcopy(predecessor))
    _set_generation_identity(generation)
    _repair_task_contract(generation)
    selector_repair = _BASE._refresh_selector_identities(
        generation["proof_cases"]
    )
    if selector_repair["after"]["case_count"] != 0:
        raise ValidationFailure("V114 versioned selector refresh is incomplete")
    _BASE._recompute_proof_closure(generation)
    generation["scoped_proof_cases"] = _scoped_proof_cases(generation)
    nodes, edges, order = _PHASE_PROJECTION(generation["task_graph"])
    invalidated = _DESCENDANTS(nodes, edges, order, SOURCE_PHASE_ID)
    generation["invalidation"] = {
        "schema": "tetra.v1.invalidation-graph.v116",
        "generation": "product-orchestration-v114",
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
            "predecessor_authority_sha256": V113_POINTER_SHA256,
            "prior_bootstrap_trust_reusable": True,
            "prior_product_implementation_reusable_outside_invalidation": True,
            "prior_product_evidence_reusable": False,
        }
    )
    generation["transition_policy"] = transition
    return generation


def _build_generation(root: Path) -> dict[str, Any]:
    global _V114_GENERATION_CACHE, _V114_GENERATION_ROOT
    root = root.resolve(strict=True)
    if _V114_GENERATION_CACHE is None or _V114_GENERATION_ROOT != root:
        _V114_GENERATION_CACHE = _build_generation_uncached(root)
        _V114_GENERATION_ROOT = root
    return copy.deepcopy(_V114_GENERATION_CACHE)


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
    commands = {row["id"]: row for row in task["commands"]}
    graph_detail = _graph_task(generation["task_graph"], TASK_ID)[
        "authored_task_detail"
    ]
    implementation_edges = {
        row["locator"]
        for row in task["command_output_edges"]
        if row["producer_command_id"] == "V1-074.implementation_producer.0"
    }
    proof = next(
        row
        for row in generation["proof_modules"]["proof_contracts"]
        if row["task_id"] == TASK_ID
    )
    aggregate = next(
        row for row in proof["done_claims"] if row["claim_kind"] == "TASK_AGGREGATE"
    )
    evidence = next(
        row
        for row in generation["evidence"]["contracts"]
        if row["task_id"] == TASK_ID
    )
    producer_ids = [
        "V1-074.implementation_producer.0",
        "V1-074.integration.1",
        "V1-074.producer.0",
    ]
    aggregate_requirement = next(
        row
        for row in evidence["task_specific_requirements"]
        if row["claim_id"] == aggregate["claim_id"]
    )
    if (
        commands["V1-074.tdd.1"].get("argv") != TDD_ARGV
        or commands["V1-074.tdd.1"].get("execution_phase") != "implementation"
        or commands["V1-074.integration.1"].get("argv") != INTEGRATION_1_ARGV
        or commands["V1-074.integration.1"].get("execution_phase") != "evidence"
        or commands["V1-074.integration.2"].get("argv") != INTEGRATION_2_ARGV
        or commands["V1-074.integration.2"].get("execution_phase") != "evidence"
        or graph_detail.get("focused") != GRAPH_FOCUSED
        or graph_detail.get("integration") != GRAPH_INTEGRATION
        or aggregate.get("producer_command_ids") != producer_ids
        or aggregate_requirement.get("ordered_command_ids") != producer_ids
    ):
        raise ValidationFailure("V114 V1-074 command repair drifted")
    for locator in FINAL_OUTPUTS:
        output_path = next(
            row for row in task["paths"] if row["locator"] == locator
        )
        edge = next(
            row
            for row in task["command_output_edges"]
            if row["locator"] == locator
        )
        catalog = next(
            row
            for row in generation["local_output_catalog"]["rows"]
            if row["task_id"] == TASK_ID and row["locator"] == locator
        )
        claim = next(
            row
            for row in proof["done_claims"]
            if row["output_locator_ids"] == [locator]
        )
        requirement = next(
            row
            for row in evidence["task_specific_requirements"]
            if row["claim_id"] == claim["claim_id"]
        )
        parameters_digest = hashlib.sha256(
            _json_bytes(
                requirement["pass_predicate"]["predicate_parameters"],
                canonical=True,
            )
        ).hexdigest()
        dispatch_artifact = next(
            row
            for row in evidence["validator_dispatch"]["artifact_contracts"]
            if row["locator"] == locator
        )
        if (
            output_path.get("availability_phase") != "evidence"
            or output_path.get("consumption_phase") != "evidence"
            or edge.get("producer_command_id") != "V1-074.integration.1"
            or edge.get("publication_boundary")
            != "PRIVATE_STAGE_BEFORE_INTEGRATION"
            or locator in implementation_edges
            or catalog.get("availability_phase") != "evidence"
            or claim.get("producer_command_ids") != ["V1-074.integration.1"]
            or claim.get("predicate_parameters", {}).get(
                "producer_command_id"
            )
            != "V1-074.integration.1"
            or requirement.get("ordered_command_ids")
            != ["V1-074.integration.1"]
            or requirement.get("pass_predicate", {})
            .get("predicate_parameters", {})
            .get("producer_command_id")
            != "V1-074.integration.1"
            or any(
                row.get("predicate_parameters_sha256") != parameters_digest
                for row in requirement["artifact_validators"]
            )
            or dispatch_artifact.get("predicate_parameters_sha256")
            != parameters_digest
        ):
            raise ValidationFailure(
                f"V114 V1-074 output repair drifted: {locator}"
            )
    transition = generation["transition_policy"]
    if (
        transition.get("authority_repair_ready_phase_id") != SOURCE_PHASE_ID
        or transition.get("authority_repair_root_phase_ids")
        != [SOURCE_PHASE_ID]
    ):
        raise ValidationFailure("V114 transition readiness root drifted")
    incompatible = (
        _V113._V112._V111._V110._V109._V108._controller_incompatible_edges(
            generation["task_io"]
        )
    )
    if incompatible:
        raise ValidationFailure("V114 retains a controller-incompatible output")

def _validate_proof_closure(generation: dict[str, Any]) -> None:
    selector_issues = _BASE._selector_identity_issues(generation)
    if selector_issues:
        raise ValidationFailure(
            "V114 selector identity mismatch: " + ", ".join(selector_issues[:8])
        )
    mismatches = _BASE._proof_ref_mismatches(generation)
    if mismatches:
        raise ValidationFailure(
            "V114 proof-reference closure mismatch: "
            + ", ".join(sorted(set(mismatches)))
        )
    recomputed = copy.deepcopy(generation)
    _BASE._recompute_proof_closure(recomputed)
    for key in ("proof_modules", "proof_cases", "task_io", "evidence"):
        if recomputed[key] != generation[key]:
            raise ValidationFailure(f"V114 {key} digest closure drifted")
    predecessor = load_v113_generation(ROOT)
    if (
        generation["proof_cases"]["expanded_case_count"]
        != predecessor["proof_cases"]["expanded_case_count"]
    ):
        raise ValidationFailure("V114 proof-case cardinality drifted")


def validate_generation(root: Path, generation: dict[str, Any]) -> None:
    validate_v113_snapshot(root)
    if generation.get("generation") != "product-orchestration-v114":
        raise ValidationFailure("V114 generation identity mismatch")
    schemas = {
        "task_graph": "tetra.v1.roadmap.task-graph.v114",
        "task_io": "tetra.v1.roadmap.task-io.v114",
        "capabilities": "tetra.v1.external-capabilities.v113",
        "evidence": "tetra.v1.roadmap.evidence-contracts.v113",
        "proof_modules": "tetra.v1.roadmap.proof-registry.v114",
        "proof_cases": GLOBAL_SCHEMA,
        "coverage": "tetra.v1.roadmap.coverage.v114",
        "local_output_catalog": (
            "tetra.v1.roadmap.local-output-contract-catalog.v113"
        ),
    }
    for key, schema in schemas.items():
        if generation[key].get("schema") != schema:
            raise ValidationFailure(f"V114 {key} schema mismatch")
        if generation[key].get("generation") != "product-orchestration-v114":
            raise ValidationFailure(f"V114 {key} generation mismatch")
    _validate_repair(generation)
    _validate_proof_closure(generation)
    nodes, edges, order = _PHASE_PROJECTION(generation["task_graph"])
    invalidated = _DESCENDANTS(nodes, edges, order, SOURCE_PHASE_ID)
    invalidation = generation["invalidation"]
    if (
        invalidation.get("schema") != "tetra.v1.invalidation-graph.v116"
        or invalidation.get("generation") != "product-orchestration-v114"
        or invalidation.get("phase_nodes") != nodes
        or invalidation.get("phase_edges") != edges
        or invalidation.get("phase_topological_order") != order
        or invalidation.get("phase_node_count") != len(nodes)
        or invalidation.get("phase_edge_count") != len(edges)
        or invalidation.get("phase_cycle_count") != 0
        or invalidation.get("authority_successor_invalidation")
        != _successor_invalidation(root, invalidated)
    ):
        raise ValidationFailure("V114 invalidation closure mismatch")
    scoped = generation["scoped_proof_cases"]
    scoped_manifest = next(
        row
        for row in generation["proof_cases"]["task_case_manifests"]
        if row["task_id"] == "V1-023I"
    )
    if (
        scoped.get("schema") != SCOPED_SCHEMA
        or scoped.get("generation") != "product-orchestration-v114"
        or scoped.get("task_case_manifests") != [scoped_manifest]
    ):
        raise ValidationFailure("V114 scoped proof registry drifted")
    if generation != _build_generation(root):
        raise ValidationFailure("V114 generation differs from exact successor")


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
        "# Tetra v1 Product Orchestration V114 Actor broker final phase repair\n\n"
        "V114 preserves immutable V113.\n"
        "It moves six final V1-074 broker artifacts to the evidence phase.\n"
        "V1-074 integration command 1 binds their locked two-root producer.\n"
        "The final builder requires an explicit canonical publication root.\n"
        "V1-074 integration command 2 uses the supported V1-069C validator interface.\n"
        "V1-104 retains independent relink archive replay authority.\n"
        "V1-069C implementation is the next repository-local phase.\n"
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
            "schema": "tetra.v1.roadmap-authority-registry.v114",
            "generation": "product-orchestration-v114",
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
            "schema": "tetra.v1.roadmap.output-content-registry.v113",
            "generation": "product-orchestration-v114",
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
            "schema": "tetra.v1.roadmap.generation-closure.v112",
            "generation": "product-orchestration-v114",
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
        b"tetra-product-orchestration-v114\0"
        + b"".join(
            bytes.fromhex(row["sha256"])
            for row in [*content_rows, *source_rows]
        )
    ).hexdigest()
    values[ACTIVE_POINTER] = _json_bytes(
        {
            "schema": "tetra.v1.authority-manifest.v114",
            "manifest_version": 114,
            "generation": "product-orchestration-v114",
            "active": True,
            "predecessor": {
                "path": V113_POINTER,
                "sha256": V113_POINTER_SHA256,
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
        raise ValidationFailure("partial or reordered V114 generation")
    for path, payload in outputs.items():
        if path == OUTPUT_ORDER[12]:
            continue
        value = json.loads(payload)
        if payload != _json_bytes(value, canonical=True):
            raise ValidationFailure(f"noncanonical V114 JSON member: {path}")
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
            raise ValidationFailure(f"mixed or stale V114 member: {path}")
    for path, row in zip(SOURCE_PATHS, manifest["source_rows"], strict=True):
        payload = (root / path).read_bytes()
        expected = {
            "path": path,
            "bytes_u64": str(len(payload)),
            "sha256": hashlib.sha256(payload).hexdigest(),
        }
        if row != expected:
            raise ValidationFailure(f"V114 renderer source binding drift: {path}")


def _matches_output(path: Path, expected: bytes) -> bool:
    return _V113._matches_output(path, expected)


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
                "authoritative V114 successor differs: " + ", ".join(stale)
            )
        del outputs
        gc.collect()
        generation = load_generation(root)
        validate_generation(root, generation)
        readiness_report(root, generation)
        return {"mode": "check", "status": "current", "output_count": output_count}
    journal = root / JOURNAL
    if journal.exists():
        raise ValidationFailure("pending V114 transaction requires manual audit")
    stage = Path(
        tempfile.mkdtemp(prefix=".product-orchestration-v114-stage-", dir=root)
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
                "published V114 member differs: " + ", ".join(stale)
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
        description="Product Orchestration V114 Actor broker final phase renderer"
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
        print(f"product-orchestration-v114: {error}", file=os.sys.stderr)
        return 1
    print(json.dumps(result, sort_keys=True))
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
