#!/usr/bin/env python3
"""Render V108 with controller-compatible implementation outputs."""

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
    """The V108 successor is partial, stale, or authority-incompatible."""


ROOT = Path(__file__).resolve().parents[3]
V107_MODULE_PATH = ROOT / "scripts/release/v1_0/product_orchestration_v107.py"
V107_POINTER = "docs/contracts/release/v1-authority-manifest.v107.json"
V107_POINTER_SHA256 = (
    "ff6bf1c282b02d9585f880912bd91f2202f0df38a326e928b1b75a26844e16eb"
)
V107_SOURCE_COMMIT = "b4442bbe654687f7a9840600df7cf192c3c0336d"
CONTROLLER_PATH = "tools/internal/v1roadmapexec/controller/product.go"
SUCCESSOR_PATH = (
    "docs/architecture/implementation_output_availability_successor_v1.md"
)
V107_TEST_PATH = (
    "tools/scriptstest/release_v10/"
    "product_orchestration_v107_v1_065_actor_language_api_output_phase_"
    "successor_test.py"
)
V108_TEST_PATH = (
    "tools/scriptstest/release_v10/"
    "product_orchestration_v108_implementation_output_availability_"
    "successor_test.py"
)
REPAIR_ROWS = (
    (
        "V1-066A",
        "compiler/internal/actorsrt/task_scope_io_binding_v1.go",
    ),
    (
        "V1-066A",
        "compiler/internal/actorsrt/task_scope_layout_v1.go",
    ),
    (
        "V1-066A",
        "docs/contracts/actors/task-result-transfer-plan.v1.json",
    ),
    (
        "V1-066A",
        "docs/contracts/actors/task-scope-completion-bitmap-layout.v1.json",
    ),
    (
        "V1-066A",
        "docs/contracts/actors/task-scope-io-binding-layout.v1.json",
    ),
    (
        "V1-066A",
        "docs/contracts/actors/task-scope-kernel-descriptor-index.v1.json",
    ),
    (
        "V1-066A",
        "docs/contracts/actors/task-scope-layout.v1.json",
    ),
    (
        "V1-066A",
        "docs/contracts/actors/task-scope-membership-layout.v1.json",
    ),
    (
        "V1-066A",
        "docs/contracts/actors/task-scope-source-api.v1.json",
    ),
    (
        "V1-067",
        "compiler/internal/runtimeabi/actor_relations_v1.go",
    ),
    (
        "V1-068F",
        "compiler/internal/buildruntime/actors/"
        "supervisor_factory_dispatch_linux_x64.go",
    ),
    (
        "V1-068F",
        "compiler/internal/runtimeabi/supervisor_factory_registry_v1.go",
    ),
    (
        "V1-068F",
        "docs/contracts/actors/supervisor-factory-registry.v1.json",
    ),
    (
        "V1-068T",
        "compiler/internal/actorsrt/actor_terminal_abi_v1.go",
    ),
    (
        "V1-068T",
        "compiler/internal/actorsrt/actor_terminal_proof_v1.go",
    ),
    (
        "V1-068T",
        "compiler/internal/actorsrt/actor_terminal_proof_v1_test.go",
    ),
    (
        "V1-068T",
        "compiler/internal/actorterminalabi/generate.go",
    ),
    (
        "V1-068T",
        "compiler/internal/actorterminalabi/generate_test.go",
    ),
    (
        "V1-068T",
        "compiler/internal/buildruntime/execkernel/"
        "actor_terminal_teardown_linux_x64.go",
    ),
    (
        "V1-068T",
        "compiler/internal/buildruntime/execkernel/"
        "actor_terminal_teardown_linux_x64_test.go",
    ),
    (
        "V1-068T",
        "docs/contracts/actors/actor-terminal-proof.v1.json",
    ),
    (
        "V1-068T",
        "docs/contracts/actors/actor-terminal-proof.v1.schema.json",
    ),
    (
        "V1-069C",
        "compiler/internal/actorbroker/native/patches/glibc/"
        "0005-relink-liveness-note.patch",
    ),
    (
        "V1-069C",
        "docs/contracts/actors/actor-broker-image-closure.v1.json",
    ),
    (
        "V1-069C",
        "docs/contracts/release/actor-broker-native-build.v1.schema.json",
    ),
    (
        "V1-069C",
        "docs/contracts/release/actor-broker-relink.v1.schema.json",
    ),
    (
        "V1-069C",
        "reports/v1_0/actor/broker-native-substrate-rehearsal.json",
    ),
    (
        "V1-069C",
        "reports/v1_0/actor/broker-relink-producer.json",
    ),
    (
        "V1-069C",
        "reports/v1_0/actors/actor-broker-toolchain-closure.json",
    ),
    (
        "V1-069C",
        "tools/cmd/build-actor-broker-native/main.go",
    ),
    (
        "V1-069C",
        "tools/cmd/validate-actor-broker-relink/main.go",
    ),
    (
        "V1-073A",
        "docs/contracts/actors/remote-entry-causal-manifest.v1.schema.json",
    ),
    (
        "V1-073A",
        "docs/contracts/actors/remote-semantic-execution-fixtures.v1.json",
    ),
    (
        "V1-073A",
        "docs/contracts/actors/"
        "remote-semantic-execution-fixtures.v1.schema.json",
    ),
    (
        "V1-073A",
        "docs/contracts/actors/remote-semantic-outcome.v1.schema.json",
    ),
    (
        "V1-073E",
        "docs/contracts/actors/remote-entry-causal-manifest.v1.json",
    ),
    (
        "V1-074",
        "reports/v1_0/actors/actor-broker-link.map",
    ),
    (
        "V1-074",
        "reports/v1_0/actors/actor-broker-relink.json",
    ),
    (
        "V1-074",
        "reports/v1_0/actors/actor-broker-selected-objects.json",
    ),
    (
        "V1-074",
        "reports/v1_0/actors/actor-broker-source-offer.json",
    ),
    (
        "V1-074",
        "reports/v1_0/actors/tetra-actor-broker",
    ),
    (
        "V1-074",
        "reports/v1_0/actors/tetra-actor-broker-relink-v1.tar.gz",
    ),
    (
        "V1-075",
        "reports/v1_0/surface/surface-drm-broker-integration.json",
    ),
    (
        "V1-077",
        "reports/v1_0/actors/actor-structured-p16-backfill.json",
    ),
    (
        "V1-080",
        "docs/contracts/actors/actor-program-target-note-v2.json",
    ),
    (
        "V1-084H",
        "reports/v1_0/surface/surface-drm-broker-latency.json",
    ),
    (
        "V1-104",
        "reports/v1_0/actor/broker-relink-independent.json",
    ),
    (
        "V1-104",
        "tools/cmd/verify-actor-broker-relink-independent/main.go",
    ),
    (
        "V1-113",
        "docs/release/v1_0/generated_candidate_checklist.md",
    ),
    (
        "V1-113",
        "docs/release/v1_0/generated_handoff.md",
    ),
    (
        "V1-133",
        "reports/v1_0/rc/<version>/reviews/architecture-review.json",
    ),
    (
        "V1-133",
        "reports/v1_0/rc/<version>/reviews/release-review.json",
    ),
    (
        "V1-135A",
        "reports/v1_0/rc/<version>/a7-no-go-record.json",
    ),
    (
        "V1-135A",
        "reports/v1_0/rc/<version>/a7-record.json",
    ),
    (
        "V1-135A",
        "reports/v1_0/rc/<version>/a7-undecided-record.json",
    ),
    (
        "V1-135B",
        "reports/v1_0/rc/<version>/authenticated-destination-preflight.json",
    ),
    (
        "V1-135B",
        "reports/v1_0/rc/<version>/public-receipt-archive-binding.json",
    ),
    (
        "V1-135B",
        "reports/v1_0/rc/<version>/public-signed-receipt.json",
    ),
    (
        "V1-135B",
        "reports/v1_0/rc/<version>/publication-authorization.json",
    ),
    (
        "V1-142",
        "reports/v1_0/final/reviews/architecture-review.json",
    ),
    (
        "V1-142",
        "reports/v1_0/final/reviews/release-review.json",
    ),
    (
        "V1-144A",
        "reports/v1_0/final/a7-final-no-go-record.json",
    ),
    (
        "V1-144A",
        "reports/v1_0/final/a7-final-record.json",
    ),
    (
        "V1-144A",
        "reports/v1_0/final/a7-final-undecided-record.json",
    ),
    (
        "V1-144B",
        "reports/v1_0/final/authenticated-destination-preflight.json",
    ),
    (
        "V1-144B",
        "reports/v1_0/final/public-receipt-archive-binding.json",
    ),
    (
        "V1-144B",
        "reports/v1_0/final/public-signed-receipt.json",
    ),
    (
        "V1-144B",
        "reports/v1_0/final/publication-authorization.json",
    ),
    (
        "V1-145",
        "reports/v1_0/final/release-public-projection.json",
    ),
    (
        "V1-146",
        "reports/v1_0/final/offline-handoff-receipt.json",
    ),
)
EVIDENCE_AVAILABLE_ROWS = REPAIR_ROWS
PUBLICATION_EFFECT_ROWS = (
    ("V1-135B", "publication-effect://rc/01/authorization-signature"),
    ("V1-135B", "publication-effect://rc/02/dual-archive-sidecar"),
    ("V1-135B", "publication-effect://rc/03/visibility-and-settings"),
    ("V1-135B", "publication-effect://rc/04/annotated-tag"),
    ("V1-135B", "publication-effect://rc/05/draft-release-assets"),
    ("V1-135B", "publication-effect://rc/06/ghcr-semantic-manifest"),
    ("V1-135B", "publication-effect://rc/07/oci-manifest-signature"),
    ("V1-135B", "publication-effect://rc/08/immutable-release-publish"),
    ("V1-135B", "publication-effect://rc/09/supplemental-attestations"),
    ("V1-144B", "publication-effect://final/01/authorization-signature"),
    ("V1-144B", "publication-effect://final/02/dual-archive-sidecar"),
    ("V1-144B", "publication-effect://final/03/annotated-tag"),
    ("V1-144B", "publication-effect://final/04/draft-release-assets"),
    ("V1-144B", "publication-effect://final/05/ghcr-semantic-manifest"),
    ("V1-144B", "publication-effect://final/06/oci-manifest-signature"),
    ("V1-144B", "publication-effect://final/07/immutable-release-publish"),
    ("V1-144B", "publication-effect://final/08/supplemental-attestations"),
    ("V1-144B", "publication-effect://final/09/homebrew-tap-fast-forward"),
)
PUBLICATION_TASK_IDS = ("V1-135B", "V1-144B")
PUBLICATION_RECORD_ROWS = tuple(
    row for row in EVIDENCE_AVAILABLE_ROWS if row[0] in PUBLICATION_TASK_IDS
)
LOCAL_IMPLEMENTATION_ROWS = tuple(
    row for row in EVIDENCE_AVAILABLE_ROWS if row[0] not in PUBLICATION_TASK_IDS
)
PUBLICATION_EDGE_ROWS = tuple(
    sorted((*PUBLICATION_EFFECT_ROWS, *PUBLICATION_RECORD_ROWS))
)
CONTROLLER_INCOMPATIBLE_ROWS = tuple(
    sorted((*EVIDENCE_AVAILABLE_ROWS, *PUBLICATION_EFFECT_ROWS))
)
REPAIR_ROWS = CONTROLLER_INCOMPATIBLE_ROWS
REPAIR_ROWS_SHA256 = (
    "69775d136178d87327c152a00083d7b1c5b69f17190309d11662ae6d7a7b1b92"
)
LOCAL_IMPLEMENTATION_ROWS_SHA256 = (
    "77ecaeb117782d4b57b8420f3e76425a9c949b181c9f9f6fd43cbf8d14ed09fb"
)
PUBLICATION_EFFECT_ROWS_SHA256 = (
    "0618dc641a8c37541cc519ddfdc7a3c64dee437e1cd3ceae310040e5a2cddc74"
)
PUBLICATION_EDGE_ROWS_SHA256 = (
    "7c985cf5169bf5c1bfc5bcbab3d7af2af8b40016f692315b64da512f1a5a2321"
)
AFFECTED_TASK_IDS = tuple(sorted({task_id for task_id, _ in REPAIR_ROWS}))
SOURCE_PHASE_IDS = tuple(
    f"{task_id}#implementation" for task_id in AFFECTED_TASK_IDS
)
NEXT_READY_PHASE = "V1-066A#implementation"
SCOPED_SCHEMA = "tetra.v1.roadmap.proof-cases.v108"
GLOBAL_SCHEMA = "tetra.v1.roadmap.proof-case-manifest.v108"
OUTPUT_ORDER = (
    "docs/contracts/release/v1-roadmap-task-graph.v108.json",
    "docs/contracts/release/v1-roadmap-task-io.v108.json",
    "docs/contracts/release/v1-external-capabilities.v107.json",
    "docs/contracts/release/v1-roadmap-evidence-contracts.v107.json",
    "docs/contracts/release/v1-roadmap-proof-modules.v108.json",
    "docs/contracts/release/v1-roadmap-proof-cases.v108.json",
    "docs/contracts/release/v1-roadmap-invalidation-dag.v110.json",
    "docs/contracts/release/v1-roadmap-coverage.v108.json",
    "docs/contracts/release/v1-roadmap-local-output-catalog.v107.json",
    "docs/contracts/release/v1-roadmap-authority-registry.v108.json",
    "docs/contracts/release/v1-roadmap-output-content-registry.v107.json",
    "docs/contracts/release/v1-roadmap-generation-closure.v106.json",
    (
        "docs/plans/2026-08-25-tetra-v1-product-orchestration-v108-"
        "implementation-output-availability-successor.md"
    ),
    "docs/contracts/release/v1-roadmap-proof-cases-v1-023i.v108.json",
    "docs/contracts/release/v1-authority-manifest.v108.json",
)
ACTIVE_POINTER = OUTPUT_ORDER[-1]
GLOBAL_PROOF_CASES_PATH = OUTPUT_ORDER[5]
SCOPED_PROOF_CASES_PATH = OUTPUT_ORDER[13]
SOURCE_PATHS = tuple(
    sorted(
        (
            V107_POINTER,
            "scripts/release/v1_0/product_orchestration_v107.py",
            "scripts/release/v1_0/validate-v1-roadmap-v107.py",
            V107_TEST_PATH,
            "scripts/release/v1_0/product_orchestration_v108.py",
            "scripts/release/v1_0/validate-v1-roadmap-v108.py",
            V108_TEST_PATH,
            CONTROLLER_PATH,
            SUCCESSOR_PATH,
            "docs/architecture/actor_runtime_v1.md",
            "docs/release/v1_0/technical_decision_ledger.md",
        )
    )
)
JOURNAL = ".product-orchestration-v108-transaction.json"


def _load_v107_module():
    spec = importlib.util.spec_from_file_location(
        "tetra_product_orchestration_v107_for_v108", V107_MODULE_PATH
    )
    if spec is None or spec.loader is None:
        raise ValidationFailure("Product Orchestration V107 renderer is unavailable")
    module = importlib.util.module_from_spec(spec)
    spec.loader.exec_module(module)
    return module


_V107 = _load_v107_module()
_BASE = _V107._BASE
_PHASE_PROJECTION = _V107._PHASE_PROJECTION
_PATH_REPLACEMENTS = dict(zip(_V107.OUTPUT_ORDER, OUTPUT_ORDER, strict=True))
_V107_GENERATION_CACHE: dict[str, Any] | None = None
_V107_GENERATION_ROOT: Path | None = None
_V108_GENERATION_CACHE: dict[str, Any] | None = None
_V108_GENERATION_ROOT: Path | None = None


def _json_bytes(value: Any, *, canonical: bool = False) -> bytes:
    return _V107._json_bytes(value, canonical=canonical)


def _load(root: Path, relative: str) -> dict[str, Any]:
    return _V107._load(root, relative)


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
        ("product-orchestration-v107", "product-orchestration-v108"),
        ("tetra.v1.roadmap.task-graph.v107", "tetra.v1.roadmap.task-graph.v108"),
        ("tetra.v1.roadmap.task-io.v107", "tetra.v1.roadmap.task-io.v108"),
        ("tetra.v1.external-capabilities.v106", "tetra.v1.external-capabilities.v107"),
        (
            "tetra.v1.roadmap.evidence-contracts.v106",
            "tetra.v1.roadmap.evidence-contracts.v107",
        ),
        (
            "tetra.v1.roadmap.proof-registry.v107",
            "tetra.v1.roadmap.proof-registry.v108",
        ),
        (
            "tetra.v1.roadmap.proof-case-manifest.v107",
            "tetra.v1.roadmap.proof-case-manifest.v108",
        ),
        ("tetra.v1.roadmap.proof-cases.v107", SCOPED_SCHEMA),
        ("tetra.v1.invalidation-graph.v109", "tetra.v1.invalidation-graph.v110"),
        ("tetra.v1.roadmap.coverage.v107", "tetra.v1.roadmap.coverage.v108"),
        (
            "tetra.v1.roadmap.local-output-contract-catalog.v106",
            "tetra.v1.roadmap.local-output-contract-catalog.v107",
        ),
        (
            "tetra.v1.roadmap-authority-registry.v107",
            "tetra.v1.roadmap-authority-registry.v108",
        ),
        (
            "tetra.v1.roadmap.output-content-registry.v106",
            "tetra.v1.roadmap.output-content-registry.v107",
        ),
        (
            "tetra.v1.roadmap.generation-closure.v105",
            "tetra.v1.roadmap.generation-closure.v106",
        ),
        ("tetra.v1.authority-manifest.v107", "tetra.v1.authority-manifest.v108"),
    )
    for old, new in replacements:
        value = value.replace(old, new)
    return value


def _validate_source_inventory(root: Path) -> None:
    if tuple(sorted(SOURCE_PATHS)) != SOURCE_PATHS:
        raise ValidationFailure("V108 source inventory is not sorted")
    if len(set(SOURCE_PATHS)) != len(SOURCE_PATHS):
        raise ValidationFailure("V108 source inventory has duplicate paths")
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
            raise ValidationFailure(f"V108 source path is invalid: {path}")


def _path_set_digest() -> str:
    payload = "".join(path + "\n" for path in SOURCE_PATHS).encode("utf-8")
    return hashlib.sha256(payload).hexdigest()


def _source_content_set_digest(root: Path) -> str:
    digest = hashlib.sha256(b"tetra-v108-source-content-set\0")
    for path in SOURCE_PATHS:
        digest.update(path.encode("utf-8"))
        digest.update(b"\0")
        digest.update(hashlib.sha256((root / path).read_bytes()).digest())
    return digest.hexdigest()


def _repair_rows_digest(rows: tuple[tuple[str, str], ...]) -> str:
    payload = "".join(
        f"{task_id}\t{locator}\n" for task_id, locator in rows
    ).encode("utf-8")
    return hashlib.sha256(payload).hexdigest()


def validate_v107_snapshot(root: Path) -> None:
    global _V107_GENERATION_CACHE, _V107_GENERATION_ROOT
    root = root.resolve(strict=True)
    digest = hashlib.sha256((root / V107_POINTER).read_bytes()).hexdigest()
    if digest != V107_POINTER_SHA256:
        raise ValidationFailure("immutable Product V107 predecessor drift")
    if _V107_GENERATION_CACHE is not None and _V107_GENERATION_ROOT == root:
        return
    generation = _V107.load_generation(root)
    _V107.validate_generation(root, generation)
    _V107_GENERATION_CACHE = generation
    _V107_GENERATION_ROOT = root


def load_v107_generation(root: Path) -> dict[str, Any]:
    validate_v107_snapshot(root)
    if _V107_GENERATION_CACHE is None:
        raise ValidationFailure("validated Product V107 predecessor is absent")
    return copy.deepcopy(_V107_GENERATION_CACHE)


def _io_task(container: dict[str, Any], task_id: str) -> dict[str, Any]:
    return next(row for row in container["tasks"] if row["task_id"] == task_id)


def _graph_task(container: dict[str, Any], task_id: str) -> dict[str, Any]:
    return next(row for row in container["tasks"] if row["id"] == task_id)


def _proof_contract(container: dict[str, Any], task_id: str) -> dict[str, Any]:
    return next(
        row for row in container["proof_contracts"] if row["task_id"] == task_id
    )


def _negative_row(task_id: str) -> str:
    return (
        f"Reject any {task_id} implementation-producer edge that is not a "
        "private repository output, and reject any publication edge that is "
        "not bound to its evidence-phase publisher."
    )


def _valid_repository_locator(locator: str) -> bool:
    pure = PurePosixPath(locator)
    return bool(
        locator
        and "\\" not in locator
        and not pure.is_absolute()
        and ".." not in pure.parts
        and str(pure) == locator
    )


def _controller_incompatible_edges(
    task_io: dict[str, Any]
) -> tuple[tuple[str, str], ...]:
    incompatible: set[tuple[str, str]] = set()
    for task in task_io["tasks"]:
        task_id = task["task_id"]
        producer_id = f"{task_id}.implementation_producer.0"
        paths: dict[str, dict[str, Any]] = {}
        for path in task["paths"]:
            if (
                path.get("access") not in ("write", "read_write")
                or path.get("availability_phase") != "implementation"
                or (
                    path.get("producer") != task_id
                    and task_id not in path.get("producer_closure", [])
                )
                or path.get("output_owner") != task_id
            ):
                continue
            if (
                not _valid_repository_locator(path["locator"])
                or path.get("kind") not in ("file", "directory")
            ):
                incompatible.add((task_id, path["locator"]))
                continue
            paths[path["locator"]] = path
        for edge in task["command_output_edges"]:
            if edge["producer_command_id"] != producer_id:
                continue
            if (
                edge["locator"] not in paths
                or edge.get("publication_boundary")
                != "PRIVATE_STAGE_BEFORE_INTEGRATION"
            ):
                incompatible.add((task_id, edge["locator"]))
    return tuple(sorted(incompatible))


def _validate_v107_state_defect(generation: dict[str, Any]) -> None:
    incompatible = _controller_incompatible_edges(generation["task_io"])
    if incompatible != REPAIR_ROWS:
        raise ValidationFailure("V107 implementation-output issue set drifted")
    if len(REPAIR_ROWS) != 88 or len(AFFECTED_TASK_IDS) != 22:
        raise ValidationFailure("V108 repair cardinality drifted")
    if _repair_rows_digest(REPAIR_ROWS) != REPAIR_ROWS_SHA256:
        raise ValidationFailure("V108 repair-row digest drifted")
    if (
        len(LOCAL_IMPLEMENTATION_ROWS) != 62
        or _repair_rows_digest(LOCAL_IMPLEMENTATION_ROWS)
        != LOCAL_IMPLEMENTATION_ROWS_SHA256
        or len(PUBLICATION_EFFECT_ROWS) != 18
        or _repair_rows_digest(PUBLICATION_EFFECT_ROWS)
        != PUBLICATION_EFFECT_ROWS_SHA256
        or len(PUBLICATION_EDGE_ROWS) != 26
        or _repair_rows_digest(PUBLICATION_EDGE_ROWS)
        != PUBLICATION_EDGE_ROWS_SHA256
    ):
        raise ValidationFailure("V108 repair partition drifted")
    catalog = {
        (row["task_id"], row["locator"]): row
        for row in generation["local_output_catalog"]["rows"]
    }
    for task_id, locator in LOCAL_IMPLEMENTATION_ROWS:
        task = _io_task(generation["task_io"], task_id)
        paths = {row["locator"]: row for row in task["paths"]}
        path = paths.get(locator)
        edge = next(
            (
                row
                for row in task["command_output_edges"]
                if row["locator"] == locator
                and row["producer_command_id"]
                == f"{task_id}.implementation_producer.0"
            ),
            None,
        )
        catalog_row = catalog.get((task_id, locator))
        if (
            path is None
            or path.get("availability_phase") != "evidence"
            or path.get("consumption_phase") != "evidence"
            or path.get("access") not in ("write", "read_write")
            or (
                path.get("producer") != task_id
                and task_id not in path.get("producer_closure", [])
            )
            or path.get("output_owner") != task_id
            or edge is None
            or edge.get("publication_boundary")
            != "PRIVATE_STAGE_BEFORE_INTEGRATION"
            or catalog_row is None
            or catalog_row.get("availability_phase") != "evidence"
        ):
            raise ValidationFailure(
                f"V107 implementation-output defect drifted: {task_id} {locator}"
            )
    for task_id, locator in PUBLICATION_RECORD_ROWS:
        task = _io_task(generation["task_io"], task_id)
        path = next(row for row in task["paths"] if row["locator"] == locator)
        edge = next(
            row
            for row in task["command_output_edges"]
            if row["locator"] == locator
        )
        catalog_row = catalog.get((task_id, locator))
        if (
            path.get("availability_phase") != "evidence"
            or path.get("consumption_phase") != "evidence"
            or path.get("access") not in ("write", "read_write")
            or path.get("output_owner") != task_id
            or edge.get("producer_command_id")
            != f"{task_id}.implementation_producer.0"
            or edge.get("publication_boundary")
            != "AUTHENTICATED_EXTERNAL_COMMIT_OBSERVED"
            or catalog_row is None
            or catalog_row.get("availability_phase") != "evidence"
        ):
            raise ValidationFailure(
                f"V107 publication record boundary drifted: {task_id} {locator}"
            )
    for task_id, locator in PUBLICATION_EFFECT_ROWS:
        task = _io_task(generation["task_io"], task_id)
        path = next(row for row in task["paths"] if row["locator"] == locator)
        edge = next(
            row
            for row in task["command_output_edges"]
            if row["locator"] == locator
        )
        if (
            path.get("availability_phase") != "implementation"
            or path.get("consumption_phase") != "implementation"
            or path.get("access") not in ("write", "read_write")
            or path.get("kind") != "external"
            or path.get("output_owner") != task_id
            or edge.get("producer_command_id")
            != f"{task_id}.implementation_producer.0"
            or edge.get("publication_boundary")
            != "AUTHENTICATED_EXTERNAL_COMMIT_OBSERVED"
            or (task_id, locator) in catalog
        ):
            raise ValidationFailure(
                f"V107 publication effect boundary drifted: {task_id} {locator}"
            )
    for task_id in PUBLICATION_TASK_IDS:
        publisher = next(
            row
            for row in _io_task(generation["task_io"], task_id)["commands"]
            if row["id"] == f"{task_id}.tdd.0"
        )
        if publisher.get("execution_phase") != "evidence":
            raise ValidationFailure(f"V107 publication command drifted: {task_id}")
    for task_id in AFFECTED_TASK_IDS:
        task = _io_task(generation["task_io"], task_id)
        if _negative_row(task_id) in task["negative_tests"]:
            raise ValidationFailure(
                f"V107 unexpectedly contains a V108 negative row: {task_id}"
            )


def _normative_projection() -> str:
    return "\n".join(
        (
            "schema=tetra.v1.implementation-output-controller-successor.v1",
            "decision=ADR-IMPLEMENTATION-OUTPUT-CONTROLLER-SUCCESSOR-V1",
            "status=ACTIVE_NORMATIVE_SUCCESSOR",
            "owner=V1-100",
            f"predecessor_manifest={V107_POINTER}",
            f"predecessor_sha256={V107_POINTER_SHA256}",
            f"predecessor_source_commit={V107_SOURCE_COMMIT}",
            "controller_contract=WK-EXE-02",
            f"controller_source={CONTROLLER_PATH}",
            "controller_incompatible_output_count=88",
            "affected_task_count=22",
            "repair_row_serialization=task_id<TAB>locator<LF>",
            f"repaired_output_set_sha256={REPAIR_ROWS_SHA256}",
            "local_implementation_output_count=62",
            (
                "local_output_set_sha256="
                f"{LOCAL_IMPLEMENTATION_ROWS_SHA256}"
            ),
            "local_task_io_availability_change=evidence->implementation",
            "local_catalog_availability_change=evidence->implementation",
            "publication_effect_path_count=18",
            (
                "publication_effect_path_set_sha256="
                f"{PUBLICATION_EFFECT_ROWS_SHA256}"
            ),
            "publication_effect_availability_change=implementation->evidence",
            "publication_effect_consumption_change=implementation->evidence",
            "publication_edge_rebind_count=26",
            f"publication_edge_set_sha256={PUBLICATION_EDGE_ROWS_SHA256}",
            "publication_edge_change=implementation_producer->tdd",
            "publication_boundary_change=NONE",
            "access_change=NONE",
            "output_owner_change=NONE",
            "focused_command_change=NONE",
            "source_phase_count=22",
            f"next_ready_phase={NEXT_READY_PHASE}",
            "prior_bootstrap_trust_reusable=true",
            "prior_product_implementation_reusable_outside_invalidation=true",
            "prior_product_evidence_reusable=false",
            "external_publication_authorized=false",
            "",
        )
    )


def _repair_rows_projection() -> str:
    return "".join(f"{task_id}\t{locator}\n" for task_id, locator in REPAIR_ROWS)


def _extract_projection(text: str, marker: str) -> str:
    begin = f"<!-- BEGIN {marker} -->\n```text\n"
    end = f"```\n<!-- END {marker} -->"
    if text.count(begin) != 1 or text.count(end) != 1:
        raise ValidationFailure(f"V108 decision projection is absent: {marker}")
    return text.split(begin, 1)[1].split(end, 1)[0]


def validate_implementation_output_controller_successor(
    root: Path, payload: str | None = None
) -> None:
    _validate_source_inventory(root)
    controller = (root / CONTROLLER_PATH).read_text(encoding="utf-8")
    if (
        'path.AvailabilityPhase != "implementation"' not in controller
        or "lacks a task-owned writable path" not in controller
    ):
        raise ValidationFailure("product-output controller rule drifted")
    predecessor = load_v107_generation(root)
    _validate_v107_state_defect(predecessor)
    text = (
        (root / SUCCESSOR_PATH).read_text(encoding="utf-8")
        if payload is None
        else payload
    )
    if (
        _extract_projection(
            text, "IMPLEMENTATION_OUTPUT_CONTROLLER_SUCCESSOR_V1"
        )
        != _normative_projection()
    ):
        raise ValidationFailure("V108 normative successor projection drifted")
    if (
        _extract_projection(
            text, "IMPLEMENTATION_OUTPUT_CONTROLLER_REPAIR_ROWS_V1"
        )
        != _repair_rows_projection()
    ):
        raise ValidationFailure("V108 exact repair-row projection drifted")


def write_contract_sources(root: Path) -> dict[str, Any]:
    validate_implementation_output_controller_successor(root)
    return {"mode": "write-contracts", "status": "current", "written": []}


def _repair_output_contract(generation: dict[str, Any]) -> None:
    _validate_v107_state_defect(generation)
    catalog = {
        (row["task_id"], row["locator"]): row
        for row in generation["local_output_catalog"]["rows"]
    }
    for task_id, locator in LOCAL_IMPLEMENTATION_ROWS:
        task = _io_task(generation["task_io"], task_id)
        path = next(row for row in task["paths"] if row["locator"] == locator)
        path["availability_phase"] = "implementation"
        catalog[(task_id, locator)]["availability_phase"] = "implementation"
    for task_id, locator in PUBLICATION_EFFECT_ROWS:
        task = _io_task(generation["task_io"], task_id)
        path = next(row for row in task["paths"] if row["locator"] == locator)
        path["availability_phase"] = "evidence"
        path["consumption_phase"] = "evidence"
    for task_id, locator in PUBLICATION_EDGE_ROWS:
        task = _io_task(generation["task_io"], task_id)
        edge = next(
            row
            for row in task["command_output_edges"]
            if row["locator"] == locator
        )
        edge["producer_command_id"] = f"{task_id}.tdd.0"
    for task_id in AFFECTED_TASK_IDS:
        _io_task(generation["task_io"], task_id)["negative_tests"].append(
            _negative_row(task_id)
        )


def _set_generation_identity(generation: dict[str, Any]) -> None:
    generation["generation"] = "product-orchestration-v108"
    schemas = {
        "task_graph": "tetra.v1.roadmap.task-graph.v108",
        "task_io": "tetra.v1.roadmap.task-io.v108",
        "capabilities": "tetra.v1.external-capabilities.v107",
        "evidence": "tetra.v1.roadmap.evidence-contracts.v107",
        "proof_modules": "tetra.v1.roadmap.proof-registry.v108",
        "proof_cases": GLOBAL_SCHEMA,
        "coverage": "tetra.v1.roadmap.coverage.v108",
        "local_output_catalog": (
            "tetra.v1.roadmap.local-output-contract-catalog.v107"
        ),
    }
    for key, schema in schemas.items():
        generation[key].update(
            {"schema": schema, "generation": "product-orchestration-v108"}
        )


def _proof_cases_for_v1_023i(generation: dict[str, Any]) -> dict[str, Any]:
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
        "generation": "product-orchestration-v108",
        "task_case_manifests": [copy.deepcopy(manifest)],
    }


def _descendants(
    nodes: list[dict[str, Any]],
    edges: list[dict[str, Any]],
    order: list[str],
    source: str,
) -> list[str]:
    return _V107._descendants(nodes, edges, order, source)


def _union_descendants(
    nodes: list[dict[str, Any]],
    edges: list[dict[str, Any]],
    order: list[str],
) -> list[str]:
    seen: set[str] = set()
    for source in SOURCE_PHASE_IDS:
        seen.update(_descendants(nodes, edges, order, source))
    return [phase_id for phase_id in order if phase_id in seen]


def _successor_invalidation(
    root: Path, invalidated: list[str]
) -> dict[str, Any]:
    return {
        "successor_id": "IMPLEMENTATION_OUTPUT_CONTROLLER_SUCCESSOR_V1",
        "owner_task_id": "V1-100",
        "source_phase_id": NEXT_READY_PHASE,
        "source_phase_ids": list(SOURCE_PHASE_IDS),
        "next_ready_phase_id": NEXT_READY_PHASE,
        "reason": "IMPLEMENTATION_OUTPUT_CONTROLLER_CONTRADICTION",
        "observed_failure_codes": [
            "IMPLEMENTATION_OUTPUT_NOT_IMPLEMENTATION_AVAILABLE",
            "EXTERNAL_PUBLICATION_EDGE_BOUND_TO_IMPLEMENTATION_PRODUCER",
            "PRODUCT_CONTROLLER_REJECTED_BEFORE_STAGING",
        ],
        "mismatched_task_ids": list(AFFECTED_TASK_IDS),
        "mismatched_command_ids": [
            f"{task_id}.implementation_producer.0"
            for task_id in AFFECTED_TASK_IDS
        ],
        "mismatched_output_locators": [
            locator for _, locator in REPAIR_ROWS
        ],
        "mismatched_output_rows": [
            {"task_id": task_id, "locator": locator}
            for task_id, locator in REPAIR_ROWS
        ],
        "decision_successor_path": SUCCESSOR_PATH,
        "predecessor_source_commit": V107_SOURCE_COMMIT,
        "predecessor_authority_sha256": V107_POINTER_SHA256,
        "source_binding_count": len(SOURCE_PATHS),
        "source_path_set_sha256": _path_set_digest(),
        "source_content_set_sha256": _source_content_set_digest(root),
        "implementation_producer_change": "PUBLICATION_EDGES_TO_TDD",
        "output_owner_change": "NONE",
        "consumption_phase_change": "PUBLICATION_EFFECTS_TO_EVIDENCE",
        "evidence_producer_change": "PUBLICATION_TDD_BOUND",
        "publication_boundary_change": "NONE",
        "added_input_locators": [],
        "added_output_locators": [],
        "added_environment_bindings": [],
        "focused_command_change": "NONE",
        "repaired_authority_locators": list(OUTPUT_ORDER),
        "repaired_contract_fields": [
            "local_task_io_implementation_output_availability_phase",
            "local_output_catalog_implementation_output_availability_phase",
            "publication_effect_task_io_phase",
            "publication_command_output_edge_producer",
            "implementation_output_controller_negative_contract",
        ],
        "controller_incompatible_output_count": len(REPAIR_ROWS),
        "local_implementation_output_count": len(LOCAL_IMPLEMENTATION_ROWS),
        "publication_effect_path_count": len(PUBLICATION_EFFECT_ROWS),
        "publication_edge_rebind_count": len(PUBLICATION_EDGE_ROWS),
        "repaired_output_set_sha256": REPAIR_ROWS_SHA256,
        "external_publication_authorized": False,
        "prior_bootstrap_trust_reusable": True,
        "prior_product_implementation_reusable_outside_invalidation": True,
        "prior_product_evidence_reusable": False,
        "invalidated_phase_ids": invalidated,
        "invalidated_phase_count": len(invalidated),
    }


def _build_generation_uncached(root: Path) -> dict[str, Any]:
    predecessor = load_v107_generation(root)
    generation = _replace(copy.deepcopy(predecessor))
    _set_generation_identity(generation)
    _repair_output_contract(generation)
    selector_repair = _BASE._refresh_selector_identities(
        generation["proof_cases"]
    )
    if (
        selector_repair["before"]["case_count"] <= 0
        or selector_repair["after"]["case_count"] != 0
        or selector_repair["changed_case_count"]
        != selector_repair["before"]["case_count"]
    ):
        raise ValidationFailure("V108 versioned selector refresh is incomplete")
    _BASE._recompute_proof_closure(generation)
    generation["scoped_proof_cases"] = _proof_cases_for_v1_023i(generation)

    nodes, edges, order = _PHASE_PROJECTION(generation["task_graph"])
    invalidated = _union_descendants(nodes, edges, order)
    generation["invalidation"] = {
        "schema": "tetra.v1.invalidation-graph.v110",
        "generation": "product-orchestration-v108",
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
            "predecessor_authority_sha256": V107_POINTER_SHA256,
            "prior_bootstrap_trust_reusable": True,
            "prior_product_implementation_reusable_outside_invalidation": True,
            "prior_product_evidence_reusable": False,
        }
    )
    generation["transition_policy"] = transition
    return generation


def _build_generation(root: Path) -> dict[str, Any]:
    global _V108_GENERATION_CACHE, _V108_GENERATION_ROOT
    root = root.resolve(strict=True)
    if _V108_GENERATION_CACHE is None or _V108_GENERATION_ROOT != root:
        _V108_GENERATION_CACHE = _build_generation_uncached(root)
        _V108_GENERATION_ROOT = root
    return copy.deepcopy(_V108_GENERATION_CACHE)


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


def _mutation_argv(task_id: str) -> list[str]:
    return [
        "${TETRA_ROADMAP_EXEC}",
        "run-product-mutation-case",
        "--authority-manifest",
        ACTIVE_POINTER,
        "--task-graph",
        OUTPUT_ORDER[0],
        "--task-io",
        OUTPUT_ORDER[1],
        "--external-capabilities",
        OUTPUT_ORDER[2],
        "--proof-registry",
        OUTPUT_ORDER[4],
        "--evidence-contracts",
        OUTPUT_ORDER[3],
        "--proof-cases",
        GLOBAL_PROOF_CASES_PATH,
        "--task",
        task_id,
        "--case",
        "${TETRA_FAILURE_CASE_ID}",
        "--private-stage",
        "${TETRA_PRIVATE_STAGE}",
        "--capability-receipt-root",
        "${TETRA_CAPABILITY_RECEIPT_ROOT}",
        "--raw-result",
        "${TETRA_MUTATION_RESULT}",
    ]


def _validate_successor_delta(root: Path, generation: dict[str, Any]) -> None:
    validate_implementation_output_controller_successor(root)
    expected = _replace(copy.deepcopy(load_v107_generation(root)))
    _set_generation_identity(expected)
    _repair_output_contract(expected)
    _BASE._refresh_selector_identities(expected["proof_cases"])
    _BASE._recompute_proof_closure(expected)
    for key in (
        "task_graph",
        "task_io",
        "capabilities",
        "evidence",
        "proof_modules",
        "proof_cases",
        "coverage",
        "local_output_catalog",
    ):
        if generation[key] != expected[key]:
            raise ValidationFailure(
                f"V108 implementation-output authority delta drifted: {key}"
            )
    if _controller_incompatible_edges(generation["task_io"]):
        raise ValidationFailure("V108 retains a controller-incompatible output")
    catalog = {
        (row["task_id"], row["locator"]): row
        for row in generation["local_output_catalog"]["rows"]
    }
    for task_id, locator in LOCAL_IMPLEMENTATION_ROWS:
        task = _io_task(generation["task_io"], task_id)
        path = next(row for row in task["paths"] if row["locator"] == locator)
        edge = next(
            row
            for row in task["command_output_edges"]
            if row["locator"] == locator
            and row["producer_command_id"]
            == f"{task_id}.implementation_producer.0"
        )
        if (
            path.get("availability_phase") != "implementation"
            or path.get("consumption_phase") != "evidence"
            or path.get("access") not in ("write", "read_write")
            or path.get("output_owner") != task_id
            or edge.get("publication_boundary")
            != "PRIVATE_STAGE_BEFORE_INTEGRATION"
            or catalog[(task_id, locator)].get("availability_phase")
            != "implementation"
        ):
            raise ValidationFailure(
                f"V108 implementation-output repair drifted: {task_id} {locator}"
            )
    for task_id, locator in PUBLICATION_RECORD_ROWS:
        task = _io_task(generation["task_io"], task_id)
        path = next(row for row in task["paths"] if row["locator"] == locator)
        edge = next(
            row
            for row in task["command_output_edges"]
            if row["locator"] == locator
        )
        if (
            path.get("availability_phase") != "evidence"
            or path.get("consumption_phase") != "evidence"
            or edge.get("producer_command_id") != f"{task_id}.tdd.0"
            or edge.get("publication_boundary")
            != "AUTHENTICATED_EXTERNAL_COMMIT_OBSERVED"
            or catalog[(task_id, locator)].get("availability_phase")
            != "evidence"
        ):
            raise ValidationFailure(
                f"V108 publication record repair drifted: {task_id} {locator}"
            )
    for task_id, locator in PUBLICATION_EFFECT_ROWS:
        task = _io_task(generation["task_io"], task_id)
        path = next(row for row in task["paths"] if row["locator"] == locator)
        edge = next(
            row
            for row in task["command_output_edges"]
            if row["locator"] == locator
        )
        if (
            path.get("availability_phase") != "evidence"
            or path.get("consumption_phase") != "evidence"
            or path.get("kind") != "external"
            or edge.get("producer_command_id") != f"{task_id}.tdd.0"
            or edge.get("publication_boundary")
            != "AUTHENTICATED_EXTERNAL_COMMIT_OBSERVED"
            or (task_id, locator) in catalog
        ):
            raise ValidationFailure(
                f"V108 publication effect repair drifted: {task_id} {locator}"
            )
    for task_id in PUBLICATION_TASK_IDS:
        task = _io_task(generation["task_io"], task_id)
        implementation_edges = [
            row
            for row in task["command_output_edges"]
            if row["producer_command_id"]
            == f"{task_id}.implementation_producer.0"
        ]
        if implementation_edges:
            raise ValidationFailure(
                f"V108 publication implementation edge remains: {task_id}"
            )
    for task_id in AFFECTED_TASK_IDS:
        task = _io_task(generation["task_io"], task_id)
        if task["negative_tests"].count(_negative_row(task_id)) != 1:
            raise ValidationFailure(
                f"V108 implementation-output negative contract drifted: {task_id}"
            )
    next_task = _graph_task(generation["task_graph"], "V1-066A")
    next_key = (
        next_task["execution_epoch"],
        next_task["unified_barrier"],
        next_task["lane_rank"],
        next_task["id"],
    )
    if next_key != (1, 32, 24, "V1-066A"):
        raise ValidationFailure("V108 next-ready canonical key drifted")


def _validate_proof_closure(root: Path, generation: dict[str, Any]) -> None:
    selector_issues = _BASE._selector_identity_issues(generation)
    if selector_issues:
        raise ValidationFailure(
            "V108 selector identity mismatch: " + ", ".join(selector_issues[:8])
        )
    mismatches = _BASE._proof_ref_mismatches(generation)
    if mismatches:
        raise ValidationFailure(
            "V108 proof-reference closure mismatch: "
            + ", ".join(sorted(set(mismatches)))
        )
    recomputed = copy.deepcopy(generation)
    _BASE._recompute_proof_closure(recomputed)
    for key in ("proof_modules", "proof_cases", "task_io", "evidence"):
        if recomputed[key] != generation[key]:
            raise ValidationFailure(f"V108 {key} digest closure drifted")
    predecessor = load_v107_generation(root)
    old_manifests = {
        row["task_id"]: row
        for row in predecessor["proof_cases"]["task_case_manifests"]
    }
    current_manifests = {
        row["task_id"]: row
        for row in generation["proof_cases"]["task_case_manifests"]
    }
    for task_id, manifest in current_manifests.items():
        if len(manifest["cases"]) != len(old_manifests[task_id]["cases"]):
            raise ValidationFailure(f"V108 {task_id} proof-case cardinality drifted")
    if (
        generation["proof_cases"]["expanded_case_count"]
        != predecessor["proof_cases"]["expanded_case_count"]
    ):
        raise ValidationFailure("V108 global proof-case cardinality drifted")


def _validate_runner_ownership(generation: dict[str, Any]) -> None:
    wk02 = next(
        row
        for row in generation["task_io"]["bootstrap_tasks"]
        if row["task_id"] == "WK-EXE-02"
    )
    owned = {
        row["locator"]
        for row in wk02["paths"]
        if row.get("output_owner") == "WK-EXE-02"
    }
    if not _BASE.EXECUTOR_PATHS.issubset(owned):
        raise ValidationFailure("WK-EXE-02 V108 product runner ownership drifted")
    for task in generation["task_io"]["tasks"]:
        mutation = next(
            row for row in task["commands"] if row["class"] == "mutation_runner"
        )
        if mutation["argv"] != _mutation_argv(task["task_id"]):
            raise ValidationFailure(
                f"{task['task_id']} V108 mutation authority is stale"
            )
        paths = {row["locator"]: row for row in task["paths"]}
        if (
            _BASE.STALE_CORPUS_PATH in paths
            or not _BASE.EXECUTOR_PATHS.issubset(paths)
        ):
            raise ValidationFailure(
                f"{task['task_id']} V108 product runner owner path drifted"
            )


def _validate_scoped_registry(generation: dict[str, Any]) -> None:
    scoped = generation["scoped_proof_cases"]
    expected = next(
        row
        for row in generation["proof_cases"]["task_case_manifests"]
        if row["task_id"] == "V1-023I"
    )
    if (
        generation["proof_cases"].get("schema") != GLOBAL_SCHEMA
        or scoped.get("schema") != SCOPED_SCHEMA
        or scoped.get("generation") != "product-orchestration-v108"
        or scoped.get("product_task_count") != 1
        or scoped.get("bootstrap_task_count") != 0
        or scoped.get("unified_task_count") != 1
        or scoped.get("expanded_case_count") != len(expected["cases"])
        or scoped.get("task_case_manifests") != [expected]
    ):
        raise ValidationFailure("V108 scoped V1-023I registry drifted")
    task = _io_task(generation["task_io"], "V1-023I")
    paths = {row["locator"]: row for row in task["paths"]}
    for locator in (SCOPED_PROOF_CASES_PATH, GLOBAL_PROOF_CASES_PATH):
        row = paths.get(locator)
        if (
            row is None
            or row["access"] != "read"
            or row["producer"] != "authority-baseline"
            or row.get("output_owner") is not None
        ):
            raise ValidationFailure(f"V108 proof input binding drifted: {locator}")
    command = next(
        row
        for row in task["commands"]
        if row["id"] == "V1-023I.domain_validator.0"
    )
    proof_path = command["argv"][command["argv"].index("--proof-cases") + 1]
    if proof_path != SCOPED_PROOF_CASES_PATH:
        raise ValidationFailure("V108 V1-023I command lost scoped registry")


def _validate_invalidation(root: Path, generation: dict[str, Any]) -> None:
    nodes, edges, order = _PHASE_PROJECTION(generation["task_graph"])
    invalidated = _union_descendants(nodes, edges, order)
    invalidation = generation["invalidation"]
    successor = invalidation.get("authority_successor_invalidation", {})
    if (
        invalidation.get("schema") != "tetra.v1.invalidation-graph.v110"
        or invalidation.get("generation") != "product-orchestration-v108"
        or invalidation.get("phase_nodes") != nodes
        or invalidation.get("phase_edges") != edges
        or invalidation.get("phase_topological_order") != order
        or invalidation.get("phase_node_count") != len(nodes)
        or invalidation.get("phase_edge_count") != len(edges)
        or invalidation.get("phase_cycle_count") != 0
        or successor != _successor_invalidation(root, invalidated)
    ):
        raise ValidationFailure("V108 successor invalidation closure mismatch")
    if any(source not in invalidated for source in SOURCE_PHASE_IDS):
        raise ValidationFailure("V108 invalidation omits a repair root")


def validate_generation(root: Path, generation: dict[str, Any]) -> None:
    digest = hashlib.sha256((root / V107_POINTER).read_bytes()).hexdigest()
    if digest != V107_POINTER_SHA256:
        raise ValidationFailure("immutable Product V107 predecessor drift")
    if generation.get("generation") != "product-orchestration-v108":
        raise ValidationFailure("V108 generation identity mismatch")
    schemas = {
        "task_graph": "tetra.v1.roadmap.task-graph.v108",
        "task_io": "tetra.v1.roadmap.task-io.v108",
        "capabilities": "tetra.v1.external-capabilities.v107",
        "evidence": "tetra.v1.roadmap.evidence-contracts.v107",
        "proof_modules": "tetra.v1.roadmap.proof-registry.v108",
        "proof_cases": GLOBAL_SCHEMA,
        "coverage": "tetra.v1.roadmap.coverage.v108",
        "local_output_catalog": (
            "tetra.v1.roadmap.local-output-contract-catalog.v107"
        ),
    }
    for key, schema in schemas.items():
        if generation[key].get("schema") != schema:
            raise ValidationFailure(f"V108 {key} schema mismatch")
        if generation[key].get("generation") != "product-orchestration-v108":
            raise ValidationFailure(f"V108 {key} generation mismatch")
    encoded = json.dumps(generation, ensure_ascii=False, sort_keys=True)
    stale = [
        old
        for old, new in _PATH_REPLACEMENTS.items()
        if old != new and old in encoded
    ]
    if stale:
        raise ValidationFailure(
            "stale V107 authority locator remains: " + ", ".join(stale)
        )
    _validate_successor_delta(root, generation)
    _validate_invalidation(root, generation)
    _validate_proof_closure(root, generation)
    _validate_runner_ownership(generation)
    _validate_scoped_registry(generation)
    if generation != _build_generation(root):
        raise ValidationFailure("V108 generation differs from the exact successor")


def readiness_report(root: Path, generation: dict[str, Any]) -> dict[str, Any]:
    validate_generation(root, generation)
    invalidated = generation["invalidation"]["authority_successor_invalidation"][
        "invalidated_phase_ids"
    ]
    proof = _proof_contract(generation["proof_modules"], "V1-066A")
    return {
        "ready_phase_count": 1,
        "next_ready_phase": NEXT_READY_PHASE,
        "repository_local_phase_ids": [NEXT_READY_PHASE],
        "proof_ref_mismatch_count": len(_BASE._proof_ref_mismatches(generation)),
        "selector_identity_mismatch_count": len(
            _BASE._selector_identity_issues(generation)
        ),
        "v1_066a_expanded_proof_case_count": proof["expanded_case_count"],
        "expanded_proof_case_count": generation["proof_cases"][
            "expanded_case_count"
        ],
        "controller_incompatible_output_count": len(REPAIR_ROWS),
        "local_implementation_output_count": len(LOCAL_IMPLEMENTATION_ROWS),
        "publication_effect_path_count": len(PUBLICATION_EFFECT_ROWS),
        "publication_edge_rebind_count": len(PUBLICATION_EDGE_ROWS),
        "affected_task_count": len(AFFECTED_TASK_IDS),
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
        "# Tetra v1 Product Orchestration V108 output controller repair\n\n"
        "V108 preserves immutable V107 and completed work outside the union of\n"
        "the 22 affected implementation descendant closures. It makes 62\n"
        "repository outputs available during implementation. It binds 26\n"
        "publication outputs to their evidence-phase publishers. It moves 18\n"
        "external-effect paths to evidence. It preserves owners, commands, and\n"
        "publication boundaries. V1-066A remains the next canonical\n"
        "repository-local implementation phase. This successor does not\n"
        "authorize external publication.\n"
    )


def _render_outputs(root: Path) -> dict[str, bytes]:
    generation = _build_generation(root)
    validate_generation(root, generation)
    values: dict[str, bytes] = {}
    for index, key in enumerate(
        (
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
    ):
        values[OUTPUT_ORDER[index]] = _json_bytes(
            generation[key], canonical=True
        )
    registry_paths = [*OUTPUT_ORDER, *SOURCE_PATHS]
    values[OUTPUT_ORDER[9]] = _json_bytes(
        {
            "schema": "tetra.v1.roadmap-authority-registry.v108",
            "generation": "product-orchestration-v108",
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
            "schema": "tetra.v1.roadmap.output-content-registry.v107",
            "generation": "product-orchestration-v108",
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
            "schema": "tetra.v1.roadmap.generation-closure.v106",
            "generation": "product-orchestration-v108",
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
        b"tetra-product-orchestration-v108\0"
        + b"".join(
            bytes.fromhex(row["sha256"])
            for row in [*content_rows, *source_rows]
        )
    ).hexdigest()
    values[ACTIVE_POINTER] = _json_bytes(
        {
            "schema": "tetra.v1.authority-manifest.v108",
            "manifest_version": 108,
            "generation": "product-orchestration-v108",
            "active": True,
            "predecessor": {
                "path": V107_POINTER,
                "sha256": V107_POINTER_SHA256,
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
        raise ValidationFailure("partial or reordered V108 generation")
    for path, payload in outputs.items():
        if path == OUTPUT_ORDER[12]:
            continue
        value = json.loads(payload)
        if payload != _json_bytes(value, canonical=True):
            raise ValidationFailure(f"noncanonical V108 JSON member: {path}")
    manifest = json.loads(outputs[ACTIVE_POINTER])
    for path, row in zip(
        OUTPUT_ORDER[:-1], manifest["content_rows"], strict=True
    ):
        if row != {
            "path": path,
            "bytes_u64": str(len(outputs[path])),
            "sha256": hashlib.sha256(outputs[path]).hexdigest(),
        }:
            raise ValidationFailure(f"mixed or stale V108 member: {path}")
    for path, row in zip(SOURCE_PATHS, manifest["source_rows"], strict=True):
        payload = (root / path).read_bytes()
        if row != {
            "path": path,
            "bytes_u64": str(len(payload)),
            "sha256": hashlib.sha256(payload).hexdigest(),
        }:
            raise ValidationFailure(f"V108 renderer source binding drift: {path}")
    if outputs[ACTIVE_POINTER] != _json_bytes(manifest, canonical=True):
        raise ValidationFailure("V108 active manifest is not canonical JSON")


def _matches_output(path: Path, expected: bytes) -> bool:
    return _V107._matches_output(path, expected)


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
                "authoritative V108 successor differs: " + ", ".join(stale)
            )
        del outputs
        gc.collect()
        generation = load_generation(root)
        validate_generation(root, generation)
        readiness_report(root, generation)
        return {"mode": "check", "status": "current", "output_count": output_count}

    journal = root / JOURNAL
    if journal.exists():
        raise ValidationFailure("pending V108 transaction requires manual audit")
    stage = Path(
        tempfile.mkdtemp(prefix=".product-orchestration-v108-stage-", dir=root)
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
                "published V108 member differs: " + ", ".join(stale)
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
        description="Product Orchestration V108 output-availability renderer"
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
        print(f"product-orchestration-v108: {error}", file=os.sys.stderr)
        return 1
    print(json.dumps(result, sort_keys=True))
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
