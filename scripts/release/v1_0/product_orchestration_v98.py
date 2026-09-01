#!/usr/bin/env python3
"""Publish V98 with a coherent V1-050 implementation boundary."""

from __future__ import annotations

import argparse
import copy
import gc
import hashlib
import importlib.util
import json
import os
from pathlib import Path
import shutil
import tempfile
from typing import Any


class ValidationFailure(RuntimeError):
    """The V98 successor is partial, stale, or authority-incompatible."""


ROOT = Path(__file__).resolve().parents[3]
V97_MODULE_PATH = ROOT / "scripts/release/v1_0/product_orchestration_v97.py"
V97_POINTER = "docs/contracts/release/v1-authority-manifest.v97.json"
V97_POINTER_SHA256 = (
    "2264b5a5173ad6b0303506122b6d9bf886837e42661c9d511186d10cff3734c4"
)
V97_SOURCE_COMMIT = "addb601ab60f2e27eca6af2ed63b66f7f0abf6eb"
TASK_ID = "V1-050"
SOURCE_PHASE = "V1-050#implementation"
NEXT_READY_PHASE = "V1-064Q#implementation"
IMPLEMENTATION_PRODUCER_ID = "V1-050.implementation_producer.0"
EVIDENCE_PRODUCER_ID = "V1-050.producer.0"
EVIDENCE_REPORT = "reports/v1_0/surface/base-waves.json"
REPAIR_PATHS = (
    "docs/contracts/surface/a11-lt1-n100-cap-v3.schema.json",
    "docs/contracts/surface/drm-broker-calibration.v1.schema.json",
    "docs/contracts/surface/drm-broker-message.v1.schema.json",
    "docs/contracts/surface/drm-broker-operation-catalog.v1.schema.json",
    "docs/contracts/surface/drm-broker-unsafe-manifest.v1.schema.json",
    "docs/contracts/surface/glibc-early-resolver-manifest.v1.schema.json",
    "docs/contracts/surface/host-bootstrap-receipt.v1.schema.json",
    "docs/contracts/surface/host-drm-ioctl-policy.v1.schema.json",
    "docs/contracts/surface/host-landlock-layers.v1.schema.json",
    "docs/contracts/surface/host-object-closure-manifest.v1.schema.json",
    "docs/contracts/surface/host-thread-factory.v1.schema.json",
    "docs/contracts/surface/peer-pidfd-ledger.v1.schema.json",
    "docs/contracts/surface/surface-peer-launch-receipt.v1.schema.json",
    "docs/release/v1_0/a11-lt1-n100-cap-v3.json",
    "docs/release/v1_0/drm-broker-operation-catalog.v1.json",
    "reports/v1_0/surface/drm-broker-build-receipt.json",
    "reports/v1_0/surface/drm-broker-independent-derivation.json",
    "reports/v1_0/surface/drm-broker-lifecycle-transcript.json",
    "reports/v1_0/surface/drm-broker-negative-corpus.json",
    "reports/v1_0/surface/drm-broker-source-derivation.json",
    "reports/v1_0/surface/drm-broker-static-verification.json",
    "reports/v1_0/surface/drm-broker-unsafe-manifest.json",
    "reports/v1_0/surface/glibc-early-resolver-manifest.json",
    "reports/v1_0/surface/host-bootstrap-receipt.json",
    "reports/v1_0/surface/host-clone-plan.json",
    "reports/v1_0/surface/host-drm-ioctl-policy.bin",
    "reports/v1_0/surface/host-drm-ioctl-policy.json",
    "reports/v1_0/surface/host-landlock-layers.json",
    "reports/v1_0/surface/host-object-closure.bin",
    "reports/v1_0/surface/host-object-closure.json",
    "reports/v1_0/surface/host-thread-factory.json",
    "reports/v1_0/surface/host-thread-join.json",
    "reports/v1_0/surface/peer-pidfd-ledger.json",
    "reports/v1_0/surface/source-built-anv-closure.json",
    "reports/v1_0/surface/surface-host-selected-dsos.json",
    "reports/v1_0/surface/surface-peer-launch-receipts.json",
    "runtime/surface/drm_broker",
    (
        "runtime/surface/host/linux_x64/patches/glibc/"
        "0001-rtld-pre-first-call-shstk.patch"
    ),
    (
        "runtime/surface/host/linux_x64/patches/glibc/"
        "0002-surface-fd-namespace.patch"
    ),
    (
        "runtime/surface/host/linux_x64/patches/libdrm/"
        "0001-tetra-broker-only.patch"
    ),
    (
        "runtime/surface/host/linux_x64/patches/mesa/"
        "0001-tetra-drm-broker-rpc.patch"
    ),
    (
        "runtime/surface/host/linux_x64/patches/mesa/"
        "0002-tetra-wsi-legacy-fence.patch"
    ),
    (
        "runtime/surface/host/linux_x64/patches/mesa/"
        "0003-tetra-host-thread-factory.patch"
    ),
    (
        "runtime/surface/host/linux_x64/patches/vulkan-loader/"
        "0001-tetra-fd-icd.patch"
    ),
    "runtime/surface/host/linux_x64/thread_factory_abi.h",
    "tools/cmd/calibrate-surface-drm-broker/main.go",
    "tools/cmd/validate-host-object-closure/main.go",
)
REPAIR_PATHS_SHA256 = (
    "9d7bd3800dbe2fa30ca591ca1cf43416755f2a78038a1b678cc77d56b9c4a295"
)
UPSTREAM_INPUT_SPECS = (
    (
        "docs/contracts/release/native-bootstrap-source-lock.v2.schema.json",
        "V1-000A",
        "file",
        "exact",
        "sha256-exact-bytes",
        "implementation",
    ),
    (
        "docs/contracts/release/toolchain-lock.v2.schema.json",
        "V1-000",
        "file",
        "exact",
        "sha256-exact-bytes",
        "implementation",
    ),
    (
        "docs/release/v1_0/native-bootstrap-source-lock.v2.json",
        "V1-000A",
        "file",
        "exact",
        "sha256-exact-bytes",
        "evidence",
    ),
    (
        "docs/release/v1_0/toolchain-lock.v2.json",
        "V1-000",
        "file",
        "exact",
        "sha256-exact-bytes",
        "evidence",
    ),
    (
        "reports/v1_0/provenance/native-toolchain-v16/acquire.v1.json",
        "V1-000",
        "file",
        "exact",
        "sha256-exact-bytes",
        "evidence",
    ),
    (
        "reports/v1_0/provenance/native-toolchain-v16/publication-staging",
        "V1-000",
        "directory",
        "recursive",
        "canonical-tree-sha256",
        "evidence",
    ),
    (
        "reports/v1_0/provenance/native-toolchain-v16/source-amd",
        "V1-000A",
        "directory",
        "recursive",
        "canonical-tree-sha256",
        "evidence",
    ),
    (
        "reports/v1_0/provenance/native-toolchain-v16/source-intel",
        "V1-000A",
        "directory",
        "recursive",
        "canonical-tree-sha256",
        "evidence",
    ),
)
UPSTREAM_INPUTS_SHA256 = (
    "62e37e209d0720fe9433aa5326ae1a898f58eb361eabf6657d46d66e15408900"
)
EVIDENCE_PREDECESSOR = {
    "task_id": "V1-000",
    "phase": "evidence",
    "required_outcome": "DONE",
}
CONTROLLER_PATH = "tools/internal/v1roadmapexec/controller/product.go"
SUCCESSOR_PATH = (
    "docs/architecture/"
    "surface_host_implementation_boundary_successor_v1.md"
)
V97_TEST_PATH = (
    "tools/scriptstest/release_v10/"
    "product_orchestration_v97_v1_063a_actor_slot_output_phase_successor_"
    "test.py"
)
V98_TEST_PATH = (
    "tools/scriptstest/release_v10/"
    "product_orchestration_v98_v1_050_surface_host_implementation_boundary_"
    "successor_test.py"
)
NORMATIVE_PROJECTION = """\
schema=tetra.surface.surface-host-implementation-boundary-successor.v1
decision=ADR-SURFACE-HOST-IMPLEMENTATION-BOUNDARY-SUCCESSOR-V1
status=ACTIVE_NORMATIVE_SUCCESSOR
owner=V1-100
predecessor_manifest=docs/contracts/release/v1-authority-manifest.v97.json
predecessor_sha256=2264b5a5173ad6b0303506122b6d9bf886837e42661c9d511186d10cff3734c4
predecessor_source_commit=addb601ab60f2e27eca6af2ed63b66f7f0abf6eb
task_id=V1-050
source_phase=V1-050#implementation
next_ready_phase=V1-064Q#implementation
implementation_predecessor_added=V1-000#evidence:DONE
implementation_producer=V1-050.implementation_producer.0
implementation_output_count=60
repaired_output_count=47
repaired_output_set_sha256=9d7bd3800dbe2fa30ca591ca1cf43416755f2a78038a1b678cc77d56b9c4a295
repaired_availability_phase=implementation
repaired_consumption_phase=implementation
evidence_report=reports/v1_0/surface/base-waves.json
evidence_report_phase=evidence
evidence_report_producer=V1-050.producer.0
added_input_count=8
added_input_set_sha256=62e37e209d0720fe9433aa5326ae1a898f58eb361eabf6657d46d66e15408900
added_input_1=V1-000A|implementation|docs/contracts/release/native-bootstrap-source-lock.v2.schema.json
added_input_2=V1-000|implementation|docs/contracts/release/toolchain-lock.v2.schema.json
added_input_3=V1-000A|evidence|docs/release/v1_0/native-bootstrap-source-lock.v2.json
added_input_4=V1-000|evidence|docs/release/v1_0/toolchain-lock.v2.json
added_input_5=V1-000|evidence|reports/v1_0/provenance/native-toolchain-v16/acquire.v1.json
added_input_6=V1-000|evidence|reports/v1_0/provenance/native-toolchain-v16/publication-staging
added_input_7=V1-000A|evidence|reports/v1_0/provenance/native-toolchain-v16/source-amd
added_input_8=V1-000A|evidence|reports/v1_0/provenance/native-toolchain-v16/source-intel
output_owner_change=NONE
command_output_edge_change=NONE
focused_command_change=NONE
invalidation_source=V1-050#implementation
prior_bootstrap_trust_reusable=true
prior_product_implementation_reusable_outside_invalidation=true
prior_product_evidence_reusable=false
"""
NEGATIVE_ROWS = (
    (
        "Reject any V1-050 implementation-producer edge whose task-I/O "
        "or local-catalog row is not implementation-available."
    ),
    (
        "Reject promotion of the Surface base-waves report out of evidence "
        "or replacement of its evidence producer."
    ),
    (
        "Reject V1-050 implementation readiness without exact "
        "V1-000 evidence completion."
    ),
    (
        "Reject omission, substitution or phase drift of any exact "
        "toolchain-lock, source-lock, source-CAS, capsule-tree or "
        "acquisition-receipt input."
    ),
)

SCOPED_SCHEMA = "tetra.v1.roadmap.proof-cases.v98"
GLOBAL_SCHEMA = "tetra.v1.roadmap.proof-case-manifest.v98"
OUTPUT_ORDER = (
    "docs/contracts/release/v1-roadmap-task-graph.v98.json",
    "docs/contracts/release/v1-roadmap-task-io.v98.json",
    "docs/contracts/release/v1-external-capabilities.v97.json",
    "docs/contracts/release/v1-roadmap-evidence-contracts.v97.json",
    "docs/contracts/release/v1-roadmap-proof-modules.v98.json",
    "docs/contracts/release/v1-roadmap-proof-cases.v98.json",
    "docs/contracts/release/v1-roadmap-invalidation-dag.v100.json",
    "docs/contracts/release/v1-roadmap-coverage.v98.json",
    "docs/contracts/release/v1-roadmap-local-output-catalog.v97.json",
    "docs/contracts/release/v1-roadmap-authority-registry.v98.json",
    "docs/contracts/release/v1-roadmap-output-content-registry.v97.json",
    "docs/contracts/release/v1-roadmap-generation-closure.v96.json",
    (
        "docs/plans/2026-08-23-tetra-v1-product-orchestration-v98-v1-050-"
        "surface-host-implementation-boundary-successor.md"
    ),
    "docs/contracts/release/v1-roadmap-proof-cases-v1-023i.v98.json",
    "docs/contracts/release/v1-authority-manifest.v98.json",
)
ACTIVE_POINTER = OUTPUT_ORDER[-1]
GLOBAL_PROOF_CASES_PATH = OUTPUT_ORDER[5]
SCOPED_PROOF_CASES_PATH = OUTPUT_ORDER[13]
SOURCE_PATHS = (
    V97_POINTER,
    "scripts/release/v1_0/product_orchestration_v97.py",
    "scripts/release/v1_0/validate-v1-roadmap-v97.py",
    V97_TEST_PATH,
    "scripts/release/v1_0/product_orchestration_v98.py",
    "scripts/release/v1_0/validate-v1-roadmap-v98.py",
    V98_TEST_PATH,
    CONTROLLER_PATH,
    "docs/architecture/surface_execution_and_evidence_v1.md",
    "docs/architecture/surface_display_list_v1.md",
    "docs/architecture/surface_web_host_v1.md",
    "docs/architecture/surface_host_capability_bootstrap_v1.md",
    "docs/architecture/native_toolchain_capsule_v2.md",
    "docs/architecture/native_toolchain_capsule_v16.md",
    "docs/architecture/native_toolchain_capsule_v17.md",
    "docs/release/v1_0/technical_decision_ledger.md",
    SUCCESSOR_PATH,
)
JOURNAL = ".product-orchestration-v98-transaction.json"


def _load_v97_module():
    spec = importlib.util.spec_from_file_location(
        "tetra_product_orchestration_v97_for_v98", V97_MODULE_PATH
    )
    if spec is None or spec.loader is None:
        raise ValidationFailure("Product Orchestration V97 renderer is unavailable")
    module = importlib.util.module_from_spec(spec)
    spec.loader.exec_module(module)
    return module


_V97 = _load_v97_module()
_BASE = _V97._BASE
_PHASE_PROJECTION = _V97._PHASE_PROJECTION
_PROOF_INPUT_REGEN = _V97
for _predecessor_version in range(96, 62, -1):
    _PROOF_INPUT_REGEN = getattr(
        _PROOF_INPUT_REGEN, f"_V{_predecessor_version}"
    )
_PATH_REPLACEMENTS = dict(zip(_V97.OUTPUT_ORDER, OUTPUT_ORDER, strict=True))
_V97_GENERATION_CACHE: dict[str, Any] | None = None
_V97_GENERATION_ROOT: Path | None = None
_V98_GENERATION_CACHE: dict[str, Any] | None = None
_V98_GENERATION_ROOT: Path | None = None


def _json_bytes(value: Any, *, canonical: bool = False) -> bytes:
    return _V97._json_bytes(value, canonical=canonical)


def _load(root: Path, relative: str) -> dict[str, Any]:
    return _V97._load(root, relative)


def validate_v97_snapshot(root: Path) -> None:
    global _V97_GENERATION_CACHE, _V97_GENERATION_ROOT
    root = root.resolve(strict=True)
    digest = hashlib.sha256((root / V97_POINTER).read_bytes()).hexdigest()
    if digest != V97_POINTER_SHA256:
        raise ValidationFailure("immutable Product V97 predecessor drift")
    if _V97_GENERATION_CACHE is not None and _V97_GENERATION_ROOT == root:
        return
    generation = _V97.load_generation(root)
    _V97.validate_generation(root, generation)
    _V97_GENERATION_CACHE = generation
    _V97_GENERATION_ROOT = root


def load_v97_generation(root: Path) -> dict[str, Any]:
    validate_v97_snapshot(root)
    if _V97_GENERATION_CACHE is None:
        raise ValidationFailure("validated Product V97 predecessor is absent")
    return copy.deepcopy(_V97_GENERATION_CACHE)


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
    for old, new in (
        ("product-orchestration-v97", "product-orchestration-v98"),
        ("tetra.v1.roadmap.task-graph.v97", "tetra.v1.roadmap.task-graph.v98"),
        ("tetra.v1.roadmap.task-io.v97", "tetra.v1.roadmap.task-io.v98"),
        ("tetra.v1.external-capabilities.v96", "tetra.v1.external-capabilities.v97"),
        (
            "tetra.v1.roadmap.evidence-contracts.v96",
            "tetra.v1.roadmap.evidence-contracts.v97",
        ),
        (
            "tetra.v1.roadmap.proof-registry.v97",
            "tetra.v1.roadmap.proof-registry.v98",
        ),
        (
            "tetra.v1.roadmap.proof-case-manifest.v97",
            "tetra.v1.roadmap.proof-case-manifest.v98",
        ),
        ("tetra.v1.roadmap.proof-cases.v97", SCOPED_SCHEMA),
        ("tetra.v1.invalidation-graph.v99", "tetra.v1.invalidation-graph.v100"),
        ("tetra.v1.roadmap.coverage.v97", "tetra.v1.roadmap.coverage.v98"),
        (
            "tetra.v1.roadmap.local-output-contract-catalog.v96",
            "tetra.v1.roadmap.local-output-contract-catalog.v97",
        ),
        (
            "tetra.v1.roadmap-authority-registry.v97",
            "tetra.v1.roadmap-authority-registry.v98",
        ),
        (
            "tetra.v1.roadmap.output-content-registry.v96",
            "tetra.v1.roadmap.output-content-registry.v97",
        ),
        (
            "tetra.v1.roadmap.generation-closure.v95",
            "tetra.v1.roadmap.generation-closure.v96",
        ),
        ("tetra.v1.authority-manifest.v97", "tetra.v1.authority-manifest.v98"),
    ):
        value = value.replace(old, new)
    return value


def _graph_task(container: dict[str, Any], task_id: str = TASK_ID) -> dict[str, Any]:
    return next(row for row in container["tasks"] if row["id"] == task_id)


def _io_task(container: dict[str, Any], task_id: str = TASK_ID) -> dict[str, Any]:
    return next(row for row in container["tasks"] if row["task_id"] == task_id)


def _proof_contract(container: dict[str, Any], task_id: str = TASK_ID) -> dict[str, Any]:
    return next(row for row in container["proof_contracts"] if row["task_id"] == task_id)


def _evidence_contract(container: dict[str, Any], task_id: str = TASK_ID) -> dict[str, Any]:
    return next(row for row in container["contracts"] if row["task_id"] == task_id)


def authority_read_path(locator: str) -> dict[str, Any]:
    return _V97.authority_read_path(locator)


def _mutation_argv(task_id: str) -> list[str]:
    return [
        "${TETRA_ROADMAP_EXEC}", "run-product-mutation-case",
        "--authority-manifest", ACTIVE_POINTER,
        "--task-graph", OUTPUT_ORDER[0],
        "--task-io", OUTPUT_ORDER[1],
        "--external-capabilities", OUTPUT_ORDER[2],
        "--proof-registry", OUTPUT_ORDER[4],
        "--evidence-contracts", OUTPUT_ORDER[3],
        "--proof-cases", GLOBAL_PROOF_CASES_PATH,
        "--task", task_id,
        "--case", "${TETRA_FAILURE_CASE_ID}",
        "--private-stage", "${TETRA_PRIVATE_STAGE}",
        "--capability-receipt-root", "${TETRA_CAPABILITY_RECEIPT_ROOT}",
        "--raw-result", "${TETRA_MUTATION_RESULT}",
    ]


def _descendants(
    nodes: list[dict[str, Any]],
    edges: list[dict[str, Any]],
    order: list[str],
    source: str,
) -> list[str]:
    return _V97._descendants(nodes, edges, order, source)


def _surface_host_rows(
    generation: dict[str, Any],
) -> tuple[
    dict[str, Any],
    dict[str, dict[str, Any]],
    dict[str, str],
    dict[str, dict[str, Any]],
]:
    task = _io_task(generation["task_io"])
    paths = {row["locator"]: row for row in task["paths"]}
    edges = {
        row["locator"]: row["producer_command_id"]
        for row in task["command_output_edges"]
    }
    catalog = {
        row["locator"]: row
        for row in generation["local_output_catalog"]["rows"]
        if row["task_id"] == TASK_ID
    }
    return task, paths, edges, catalog


def _generated_input_row(
    spec: tuple[str, str, str, str, str, str],
) -> dict[str, Any]:
    locator, producer, kind, scope, digest_rule, availability = spec
    return {
        "locator": locator,
        "kind": kind,
        "role": "generated",
        "scope": scope,
        "access": "read",
        "producer": producer,
        "baseline_producer": producer,
        "output_owner": None,
        "producer_closure": [producer],
        "baseline_state": "producer_owned",
        "digest_rule": digest_rule,
        "availability_phase": availability,
        "consumption_phase": "implementation",
    }


def _validate_v97_surface_host_defect(
    generation: dict[str, Any],
) -> None:
    task, paths, edges, catalog = _surface_host_rows(generation)
    graph = _graph_task(generation["task_graph"])
    implementation_outputs = {
        locator
        for locator, producer in edges.items()
        if producer == IMPLEMENTATION_PRODUCER_ID
    }
    mismatches = {
        locator
        for locator in implementation_outputs
        if locator not in paths
        or locator not in catalog
        or paths[locator].get("availability_phase") != "implementation"
        or paths[locator].get("consumption_phase") != "implementation"
        or catalog[locator].get("availability_phase") != "implementation"
    }
    if len(implementation_outputs) != 60 or mismatches != set(REPAIR_PATHS):
        raise ValidationFailure("V97 V1-050 output-phase defect is not exact")
    if EVIDENCE_PREDECESSOR in graph["implementation_predecessors"]:
        raise ValidationFailure("V97 unexpectedly gates V1-050 on V1-000 evidence")
    existing_inputs = set(paths) & {
        spec[0] for spec in UPSTREAM_INPUT_SPECS
    }
    if existing_inputs:
        raise ValidationFailure(
            "V97 unexpectedly owns V1-050 provenance inputs: "
            + ", ".join(sorted(existing_inputs))
        )
    for locator in REPAIR_PATHS:
        path = paths[locator]
        if (
            path.get("availability_phase") != "evidence"
            or path.get("consumption_phase") != "evidence"
            or path.get("access") != "write"
            or path.get("output_owner") != TASK_ID
            or edges.get(locator) != IMPLEMENTATION_PRODUCER_ID
            or catalog[locator].get("availability_phase") != "evidence"
        ):
            raise ValidationFailure(
                f"V97 V1-050 output-phase defect drifted: {locator}"
            )
    report = paths.get(EVIDENCE_REPORT)
    report_catalog = catalog.get(EVIDENCE_REPORT)
    if (
        report is None
        or report.get("availability_phase") != "evidence"
        or report.get("consumption_phase") != "evidence"
        or report.get("access") != "write"
        or report.get("output_owner") != TASK_ID
        or edges.get(EVIDENCE_REPORT) != EVIDENCE_PRODUCER_ID
        or report_catalog is None
        or report_catalog.get("availability_phase") != "evidence"
    ):
        raise ValidationFailure("V97 V1-050 evidence boundary drifted")
    if any(row in task["negative_tests"] for row in NEGATIVE_ROWS):
        raise ValidationFailure("V97 unexpectedly contains a V98 negative row")


def validate_surface_host_implementation_successor(
    root: Path, payload: str | None = None
) -> None:
    controller = (root / CONTROLLER_PATH).read_text(encoding="utf-8")
    if (
        'path.AvailabilityPhase != "implementation"' not in controller
        or "lacks a task-owned writable path" not in controller
    ):
        raise ValidationFailure("V97 product-output controller rule drifted")
    predecessor = load_v97_generation(root)
    _validate_v97_surface_host_defect(predecessor)
    repair_digest = hashlib.sha256(
        ("\n".join(REPAIR_PATHS) + "\n").encode("utf-8")
    ).hexdigest()
    input_digest = hashlib.sha256(
        ("\n".join(spec[0] for spec in UPSTREAM_INPUT_SPECS) + "\n").encode(
            "utf-8"
        )
    ).hexdigest()
    if repair_digest != REPAIR_PATHS_SHA256:
        raise ValidationFailure("V98 repaired output set digest drifted")
    if input_digest != UPSTREAM_INPUTS_SHA256:
        raise ValidationFailure("V98 upstream input set digest drifted")
    text = (
        (root / SUCCESSOR_PATH).read_text(encoding="utf-8")
        if payload is None
        else payload
    )
    begin = (
        "<!-- BEGIN SURFACE_HOST_IMPLEMENTATION_BOUNDARY_SUCCESSOR_V1 -->\n"
        "```text\n"
    )
    end = (
        "```\n<!-- END SURFACE_HOST_IMPLEMENTATION_BOUNDARY_SUCCESSOR_V1 -->"
    )
    if text == NORMATIVE_PROJECTION:
        projection = text
    elif text.count(begin) == 1 and text.count(end) == 1:
        projection = text.split(begin, 1)[1].split(end, 1)[0]
    else:
        raise ValidationFailure("V98 Surface Host successor projection is absent")
    if projection != NORMATIVE_PROJECTION:
        raise ValidationFailure("V98 Surface Host successor projection drifted")


def write_contract_sources(root: Path) -> dict[str, Any]:
    validate_surface_host_implementation_successor(root)
    return {"mode": "write-contracts", "status": "current", "written": []}


def _repair_surface_host_implementation_boundary(
    generation: dict[str, Any],
) -> None:
    _validate_v97_surface_host_defect(generation)
    graph = _graph_task(generation["task_graph"])
    task, paths, _, catalog = _surface_host_rows(generation)
    for locator in REPAIR_PATHS:
        paths[locator]["availability_phase"] = "implementation"
        paths[locator]["consumption_phase"] = "implementation"
        catalog[locator]["availability_phase"] = "implementation"
    implementation_predecessors = graph["implementation_predecessors"]
    v1_000_index = next(
        index
        for index, row in enumerate(implementation_predecessors)
        if row["task_id"] == "V1-000" and row["phase"] == "implementation"
    )
    implementation_predecessors.insert(
        v1_000_index + 1, copy.deepcopy(EVIDENCE_PREDECESSOR)
    )
    task["paths"].extend(
        _generated_input_row(spec) for spec in UPSTREAM_INPUT_SPECS
    )
    task["paths"].sort(key=lambda row: row["locator"].encode("utf-8"))
    _PROOF_INPUT_REGEN._regenerate_input_family(generation, TASK_ID)
    for row in NEGATIVE_ROWS:
        task["negative_tests"].append(row)


def _proof_cases_for_v1_023i(generation: dict[str, Any]) -> dict[str, Any]:
    manifest = next(
        row for row in generation["proof_cases"]["task_case_manifests"]
        if row["task_id"] == "V1-023I"
    )
    return {
        "schema": SCOPED_SCHEMA,
        "product_task_count": 1,
        "bootstrap_task_count": 0,
        "unified_task_count": 1,
        "expanded_case_count": len(manifest["cases"]),
        "generation": "product-orchestration-v98",
        "task_case_manifests": [copy.deepcopy(manifest)],
    }


def _successor_invalidation(invalidated: list[str]) -> dict[str, Any]:
    return {
        "successor_id": "SURFACE_HOST_IMPLEMENTATION_BOUNDARY_SUCCESSOR_V1",
        "owner_task_id": "V1-100",
        "source_phase_id": SOURCE_PHASE,
        "next_ready_phase_id": NEXT_READY_PHASE,
        "reason": "V1_050_IMPLEMENTATION_BOUNDARY_CONTRADICTION",
        "observed_failure_codes": [
            "V1_050_IMPLEMENTATION_OUTPUTS_NOT_WRITABLE",
            "V1_050_UPSTREAM_EVIDENCE_NOT_READY",
            "V1_050_DIRECT_PROVENANCE_INPUTS_MISSING",
            "PRODUCT_CONTROLLER_REJECTED_BEFORE_STAGING",
        ],
        "mismatched_task_ids": [TASK_ID],
        "mismatched_command_ids": [IMPLEMENTATION_PRODUCER_ID],
        "mismatched_output_locators": list(REPAIR_PATHS),
        "decision_successor_path": SUCCESSOR_PATH,
        "predecessor_source_commit": V97_SOURCE_COMMIT,
        "implementation_producer_change": "NONE",
        "output_owner_change": "NONE",
        "evidence_report_phase_change": "NONE",
        "added_input_locators": [spec[0] for spec in UPSTREAM_INPUT_SPECS],
        "added_output_locators": [],
        "added_environment_bindings": [],
        "focused_command_change": "NONE",
        "repaired_authority_locators": list(OUTPUT_ORDER),
        "repaired_contract_fields": [
            "v1_050_implementation_predecessor_phase",
            "v1_050_task_io_generated_provenance_inputs",
            "v1_050_task_io_output_availability_phases",
            "v1_050_task_io_output_consumption_phases",
            "v1_050_local_output_catalog_availability_phases",
            "v1_050_implementation_boundary_negative_contract",
        ],
        "prior_bootstrap_trust_reusable": True,
        "prior_product_implementation_reusable_outside_invalidation": True,
        "prior_product_evidence_reusable": False,
        "invalidated_phase_ids": invalidated,
        "invalidated_phase_count": len(invalidated),
    }


def _build_generation_uncached(root: Path) -> dict[str, Any]:
    predecessor = load_v97_generation(root)
    generation = _replace(copy.deepcopy(predecessor))
    generation["generation"] = "product-orchestration-v98"
    schemas = {
        "task_graph": "tetra.v1.roadmap.task-graph.v98",
        "task_io": "tetra.v1.roadmap.task-io.v98",
        "capabilities": "tetra.v1.external-capabilities.v97",
        "evidence": "tetra.v1.roadmap.evidence-contracts.v97",
        "proof_modules": "tetra.v1.roadmap.proof-registry.v98",
        "proof_cases": GLOBAL_SCHEMA,
        "coverage": "tetra.v1.roadmap.coverage.v98",
        "local_output_catalog": (
            "tetra.v1.roadmap.local-output-contract-catalog.v97"
        ),
    }
    for key, schema in schemas.items():
        generation[key].update({
            "schema": schema,
            "generation": "product-orchestration-v98",
        })
    _repair_surface_host_implementation_boundary(generation)
    selector_repair = _BASE._refresh_selector_identities(generation["proof_cases"])
    if (
        selector_repair["before"]["case_count"] <= 0
        or selector_repair["after"]["case_count"] != 0
        or selector_repair["changed_case_count"]
        != selector_repair["before"]["case_count"]
    ):
        raise ValidationFailure("V98 versioned selector refresh is incomplete")
    _BASE._recompute_proof_closure(generation)
    generation["scoped_proof_cases"] = _proof_cases_for_v1_023i(generation)

    nodes, edges, order = _PHASE_PROJECTION(generation["task_graph"])
    invalidated = _descendants(nodes, edges, order, SOURCE_PHASE)
    generation["invalidation"] = {
        "schema": "tetra.v1.invalidation-graph.v100",
        "generation": "product-orchestration-v98",
        "phase_nodes": nodes,
        "phase_edges": edges,
        "phase_topological_order": order,
        "phase_node_count": len(nodes),
        "phase_edge_count": len(edges),
        "phase_cycle_count": 0,
        "authority_successor_invalidation": _successor_invalidation(invalidated),
    }
    transition = copy.deepcopy(generation["transition_policy"])
    transition.update({
        "authority_repair_owner_task_id": "V1-100",
        "authority_repair_ready_phase_id": NEXT_READY_PHASE,
        "authority_repair_root_phase_ids": [SOURCE_PHASE],
        "prior_bootstrap_trust_reusable": True,
        "prior_product_implementation_reusable_outside_invalidation": True,
        "prior_product_evidence_reusable": False,
    })
    generation["transition_policy"] = transition
    return generation


def _build_generation(root: Path) -> dict[str, Any]:
    global _V98_GENERATION_CACHE, _V98_GENERATION_ROOT
    root = root.resolve(strict=True)
    if _V98_GENERATION_CACHE is None or _V98_GENERATION_ROOT != root:
        _V98_GENERATION_CACHE = _build_generation_uncached(root)
        _V98_GENERATION_ROOT = root
    return copy.deepcopy(_V98_GENERATION_CACHE)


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


def _validate_proof_closure(root: Path, generation: dict[str, Any]) -> None:
    selector_issues = _BASE._selector_identity_issues(generation)
    if selector_issues:
        raise ValidationFailure(
            "V98 selector identity mismatch: " + ", ".join(selector_issues[:8])
        )
    mismatches = _BASE._proof_ref_mismatches(generation)
    if mismatches:
        raise ValidationFailure(
            "V98 proof-reference closure mismatch: "
            + ", ".join(sorted(set(mismatches)))
        )
    recomputed = copy.deepcopy(generation)
    _BASE._recompute_proof_closure(recomputed)
    for key in ("proof_modules", "proof_cases", "task_io", "evidence"):
        if recomputed[key] != generation[key]:
            raise ValidationFailure(f"V98 {key} digest closure drifted")
    predecessor = load_v97_generation(root)
    old_manifests = {
        row["task_id"]: row
        for row in predecessor["proof_cases"]["task_case_manifests"]
    }
    current_manifests = {
        row["task_id"]: row
        for row in generation["proof_cases"]["task_case_manifests"]
    }
    for task_id, manifest in current_manifests.items():
        expected = len(old_manifests[task_id]["cases"])
        if task_id == TASK_ID:
            expected += 18
        if len(manifest["cases"]) != expected:
            raise ValidationFailure(f"V98 {task_id} proof-case cardinality drifted")
    if (
        generation["proof_cases"]["expanded_case_count"]
        != predecessor["proof_cases"]["expanded_case_count"] + 18
    ):
        raise ValidationFailure("V98 global proof-case cardinality drifted")


def _validate_runner_ownership(generation: dict[str, Any]) -> None:
    wk02 = next(
        row for row in generation["task_io"]["bootstrap_tasks"]
        if row["task_id"] == "WK-EXE-02"
    )
    owned = {
        row["locator"] for row in wk02["paths"]
        if row.get("output_owner") == "WK-EXE-02"
    }
    if not _BASE.EXECUTOR_PATHS.issubset(owned):
        raise ValidationFailure("WK-EXE-02 V98 product runner ownership drifted")
    for task in generation["task_io"]["tasks"]:
        mutation = next(
            row for row in task["commands"] if row["class"] == "mutation_runner"
        )
        if mutation["argv"] != _mutation_argv(task["task_id"]):
            raise ValidationFailure(f"{task['task_id']} V98 mutation authority is stale")
        paths = {row["locator"]: row for row in task["paths"]}
        if _BASE.STALE_CORPUS_PATH in paths or not _BASE.EXECUTOR_PATHS.issubset(paths):
            raise ValidationFailure(
                f"{task['task_id']} V98 product runner owner path drifted"
            )


def _validate_scoped_registry(generation: dict[str, Any]) -> None:
    scoped = generation["scoped_proof_cases"]
    expected = next(
        row for row in generation["proof_cases"]["task_case_manifests"]
        if row["task_id"] == "V1-023I"
    )
    if (
        generation["proof_cases"].get("schema") != GLOBAL_SCHEMA
        or scoped.get("schema") != SCOPED_SCHEMA
        or scoped.get("generation") != "product-orchestration-v98"
        or scoped.get("product_task_count") != 1
        or scoped.get("bootstrap_task_count") != 0
        or scoped.get("unified_task_count") != 1
        or scoped.get("expanded_case_count") != len(expected["cases"])
        or scoped.get("task_case_manifests") != [expected]
    ):
        raise ValidationFailure("V98 scoped V1-023I registry drifted")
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
            raise ValidationFailure(f"V98 proof input binding drifted: {locator}")
    command = next(
        row for row in task["commands"]
        if row["id"] == "V1-023I.domain_validator.0"
    )
    if command["argv"][command["argv"].index("--proof-cases") + 1] != SCOPED_PROOF_CASES_PATH:
        raise ValidationFailure("V98 V1-023I command lost scoped registry")


def _validate_surface_host_implementation_contract(
    root: Path, generation: dict[str, Any]
) -> None:
    validate_surface_host_implementation_successor(root)
    predecessor = _replace(copy.deepcopy(load_v97_generation(root)))
    expected = copy.deepcopy(predecessor)
    _repair_surface_host_implementation_boundary(expected)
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
                f"V98 Surface Host authority delta drifted: {key}"
            )

    graph = _graph_task(generation["task_graph"])
    task, paths, edges, catalog = _surface_host_rows(generation)
    for locator in REPAIR_PATHS:
        path = paths.get(locator)
        catalog_row = catalog.get(locator)
        if (
            path is None
            or path.get("availability_phase") != "implementation"
            or path.get("consumption_phase") != "implementation"
            or path.get("access") != "write"
            or path.get("output_owner") != TASK_ID
            or edges.get(locator) != IMPLEMENTATION_PRODUCER_ID
            or catalog_row is None
            or catalog_row.get("availability_phase") != "implementation"
        ):
            raise ValidationFailure(
                f"V98 V1-050 implementation output drifted: {locator}"
            )
    report = paths.get(EVIDENCE_REPORT)
    report_catalog = catalog.get(EVIDENCE_REPORT)
    if (
        report is None
        or report.get("availability_phase") != "evidence"
        or report.get("consumption_phase") != "evidence"
        or report.get("access") != "write"
        or report.get("output_owner") != TASK_ID
        or edges.get(EVIDENCE_REPORT) != EVIDENCE_PRODUCER_ID
        or report_catalog is None
        or report_catalog.get("availability_phase") != "evidence"
        or any(task["negative_tests"].count(row) != 1 for row in NEGATIVE_ROWS)
    ):
        raise ValidationFailure("V98 V1-050 evidence boundary drifted")
    if graph["implementation_predecessors"].count(EVIDENCE_PREDECESSOR) != 1:
        raise ValidationFailure("V98 V1-000 evidence predecessor drifted")
    expected_inputs = {
        spec[0]: _generated_input_row(spec) for spec in UPSTREAM_INPUT_SPECS
    }
    for locator, expected_input in expected_inputs.items():
        if paths.get(locator) != expected_input:
            raise ValidationFailure(
                f"V98 V1-050 provenance input drifted: {locator}"
            )
    if len(task["paths"]) != len({row["locator"] for row in task["paths"]}):
        raise ValidationFailure("V98 V1-050 has duplicate path authority")
    if task["paths"] != sorted(
        task["paths"], key=lambda row: row["locator"].encode("utf-8")
    ):
        raise ValidationFailure("V98 V1-050 path authority is not sorted")
    proof = _proof_contract(generation["proof_modules"])
    input_family = next(
        row
        for row in proof["universal_case_families"]
        if row["family_id"] == "U02-INPUT"
    )
    if not set(expected_inputs).issubset(input_family["selector_ids"]):
        raise ValidationFailure("V98 V1-050 proof inputs are incomplete")
    if proof["expanded_case_count"] != 414:
        raise ValidationFailure("V98 V1-050 proof-case cardinality drifted")
    next_task = _graph_task(generation["task_graph"], "V1-064Q")
    next_key = (
        next_task["execution_epoch"],
        next_task["unified_barrier"],
        next_task["lane_rank"],
        next_task["id"],
    )
    if next_key != (1, 29, 19, "V1-064Q"):
        raise ValidationFailure("V98 next-ready canonical key drifted")


def _validate_invalidation(generation: dict[str, Any]) -> None:
    nodes, edges, order = _PHASE_PROJECTION(generation["task_graph"])
    descendants = _descendants(nodes, edges, order, SOURCE_PHASE)
    invalidation = generation["invalidation"]
    successor = invalidation.get("authority_successor_invalidation", {})
    if (
        invalidation.get("schema") != "tetra.v1.invalidation-graph.v100"
        or invalidation.get("generation") != "product-orchestration-v98"
        or invalidation.get("phase_nodes") != nodes
        or invalidation.get("phase_edges") != edges
        or invalidation.get("phase_topological_order") != order
        or invalidation.get("phase_node_count") != len(nodes)
        or invalidation.get("phase_edge_count") != len(edges)
        or invalidation.get("phase_cycle_count") != 0
        or successor != _successor_invalidation(descendants)
        or len(descendants) != 118
    ):
        raise ValidationFailure("V98 successor invalidation closure mismatch")
    for retained in (
        "V1-045#implementation",
        "V1-062A#implementation",
        "V1-062R#implementation",
        "V1-063A#implementation",
        "V1-076B#implementation",
        "V1-101#implementation",
    ):
        if retained in descendants:
            raise ValidationFailure(f"V98 invalidated retained phase {retained}")


def validate_generation(root: Path, generation: dict[str, Any]) -> None:
    digest = hashlib.sha256((root / V97_POINTER).read_bytes()).hexdigest()
    if digest != V97_POINTER_SHA256:
        raise ValidationFailure("immutable Product V97 predecessor drift")
    if generation.get("generation") != "product-orchestration-v98":
        raise ValidationFailure("V98 generation identity mismatch")
    schemas = {
        "task_graph": "tetra.v1.roadmap.task-graph.v98",
        "task_io": "tetra.v1.roadmap.task-io.v98",
        "capabilities": "tetra.v1.external-capabilities.v97",
        "evidence": "tetra.v1.roadmap.evidence-contracts.v97",
        "proof_modules": "tetra.v1.roadmap.proof-registry.v98",
        "proof_cases": GLOBAL_SCHEMA,
        "coverage": "tetra.v1.roadmap.coverage.v98",
        "local_output_catalog": (
            "tetra.v1.roadmap.local-output-contract-catalog.v97"
        ),
    }
    for key, schema in schemas.items():
        if generation[key].get("schema") != schema:
            raise ValidationFailure(f"V98 {key} schema mismatch")
        if generation[key].get("generation") != "product-orchestration-v98":
            raise ValidationFailure(f"V98 {key} generation mismatch")
    encoded = json.dumps(generation, ensure_ascii=False, sort_keys=True)
    stale = [
        old for old, new in _PATH_REPLACEMENTS.items()
        if old != new and old in encoded
    ]
    if stale:
        raise ValidationFailure(
            "stale V97 authority locator remains: " + ", ".join(stale)
        )
    _validate_surface_host_implementation_contract(root, generation)
    _validate_invalidation(generation)
    _validate_proof_closure(root, generation)
    _validate_runner_ownership(generation)
    _validate_scoped_registry(generation)
    if generation != _build_generation(root):
        raise ValidationFailure("V98 generation differs from the exact successor")


def readiness_report(root: Path, generation: dict[str, Any]) -> dict[str, Any]:
    validate_generation(root, generation)
    invalidated = generation["invalidation"]["authority_successor_invalidation"][
        "invalidated_phase_ids"
    ]
    proof = _proof_contract(generation["proof_modules"])
    return {
        "ready_phase_count": 1,
        "next_ready_phase": NEXT_READY_PHASE,
        "repository_local_phase_ids": [NEXT_READY_PHASE],
        "proof_ref_mismatch_count": len(_BASE._proof_ref_mismatches(generation)),
        "selector_identity_mismatch_count": len(
            _BASE._selector_identity_issues(generation)
        ),
        "v1_050_expanded_proof_case_count": proof["expanded_case_count"],
        "expanded_proof_case_count": generation["proof_cases"][
            "expanded_case_count"
        ],
        "invalidated_phase_count": len(invalidated),
        "authority_repair_owner_task_id": "V1-100",
        "prior_bootstrap_trust_reusable": True,
        "prior_product_implementation_reusable_outside_invalidation": True,
        "prior_product_evidence_reusable": False,
    }


def _appendix() -> str:
    return (
        "# Tetra v1 Product Orchestration V98 V1-050 Surface Host "
        "implementation-boundary repair\n\n"
        "V98 preserves immutable V97 and all completed work outside the "
        "V1-050 descendant closure. It makes only the forty-seven Surface "
        "Host implementation-produced rows writable during implementation. "
        "It preserves their owners and producer edges. It adds the exact "
        "V1-000 evidence predecessor and eight direct provenance inputs. "
        "The Surface base-waves report and its evidence producer remain "
        "evidence-only. V1-050 remains closed until V1-000 evidence is done.\n"
    )


def _render_outputs(root: Path) -> dict[str, bytes]:
    generation = _build_generation(root)
    validate_generation(root, generation)
    values: dict[str, bytes] = {}
    for index, key in enumerate((
        "task_graph", "task_io", "capabilities", "evidence", "proof_modules",
        "proof_cases", "invalidation", "coverage", "local_output_catalog",
    )):
        values[OUTPUT_ORDER[index]] = _json_bytes(generation[key])
    registry_paths = [*OUTPUT_ORDER, *SOURCE_PATHS]
    values[OUTPUT_ORDER[9]] = _json_bytes({
        "schema": "tetra.v1.roadmap-authority-registry.v98",
        "generation": "product-orchestration-v98",
        "active_pointer": ACTIVE_POINTER,
        "entries": [
            {
                "path": path,
                "kind": "FILE",
                "authority_class": (
                    "GENERATION_POINTER" if path == ACTIVE_POINTER
                    else "CONTENT_AUTHORITY"
                ),
            }
            for path in registry_paths
        ],
    })
    output_rows = [
        {
            "task_id": row["task_id"],
            "locator": row["locator"],
            "availability_phase": row["availability_phase"],
            "owner": row["task_id"],
        }
        for row in generation["local_output_catalog"]["rows"]
    ]
    values[OUTPUT_ORDER[10]] = _json_bytes({
        "schema": "tetra.v1.roadmap.output-content-registry.v97",
        "generation": "product-orchestration-v98",
        "rows": output_rows,
        "row_count": len(output_rows),
    })
    values[OUTPUT_ORDER[12]] = _appendix().encode("utf-8")
    values[SCOPED_PROOF_CASES_PATH] = _json_bytes(
        generation["scoped_proof_cases"]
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
    values[OUTPUT_ORDER[11]] = _json_bytes({
        "schema": "tetra.v1.roadmap.generation-closure.v96",
        "generation": "product-orchestration-v98",
        "members": closure_members,
        "member_count": len(closure_members),
        "source_rows": source_rows,
        "source_row_count": len(source_rows),
    })
    content_rows = [
        {
            "path": path,
            "bytes_u64": str(len(values[path])),
            "sha256": hashlib.sha256(values[path]).hexdigest(),
        }
        for path in OUTPUT_ORDER[:-1]
    ]
    generation_digest = hashlib.sha256(
        b"tetra-product-orchestration-v98\0"
        + b"".join(
            bytes.fromhex(row["sha256"])
            for row in [*content_rows, *source_rows]
        )
    ).hexdigest()
    values[ACTIVE_POINTER] = _json_bytes({
        "schema": "tetra.v1.authority-manifest.v98",
        "manifest_version": 98,
        "generation": "product-orchestration-v98",
        "active": True,
        "predecessor": {
            "path": V97_POINTER,
            "sha256": V97_POINTER_SHA256,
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
    }, canonical=True)
    return {path: values[path] for path in OUTPUT_ORDER}


def _validate_output_bytes(root: Path, outputs: dict[str, bytes]) -> None:
    if tuple(outputs) != OUTPUT_ORDER:
        raise ValidationFailure("partial or reordered V98 generation")
    manifest = json.loads(outputs[ACTIVE_POINTER])
    for path, row in zip(OUTPUT_ORDER[:-1], manifest["content_rows"], strict=True):
        if row != {
            "path": path,
            "bytes_u64": str(len(outputs[path])),
            "sha256": hashlib.sha256(outputs[path]).hexdigest(),
        }:
            raise ValidationFailure(f"mixed or stale V98 member: {path}")
    for path, row in zip(SOURCE_PATHS, manifest["source_rows"], strict=True):
        payload = (root / path).read_bytes()
        if row != {
            "path": path,
            "bytes_u64": str(len(payload)),
            "sha256": hashlib.sha256(payload).hexdigest(),
        }:
            raise ValidationFailure(f"V98 renderer source binding drift: {path}")
    if outputs[ACTIVE_POINTER] != _json_bytes(manifest, canonical=True):
        raise ValidationFailure("V98 active manifest is not canonical JSON")


def _matches_output(path: Path, expected: bytes) -> bool:
    return _V97._matches_output(path, expected)


def run(root: Path, *, write: bool) -> dict[str, Any]:
    root = root.resolve(strict=True)
    outputs = _render_outputs(root)
    _validate_output_bytes(root, outputs)
    output_count = len(outputs)
    generation_sha256 = json.loads(outputs[ACTIVE_POINTER])["generation_sha256"]
    if not write:
        stale = [
            path for path, data in outputs.items()
            if not _matches_output(root / path, data)
        ]
        if stale:
            raise ValidationFailure(
                "authoritative V98 successor differs: " + ", ".join(stale)
            )
        del outputs
        gc.collect()
        generation = load_generation(root)
        validate_generation(root, generation)
        readiness_report(root, generation)
        return {"mode": "check", "status": "current", "output_count": output_count}

    journal = root / JOURNAL
    if journal.exists():
        raise ValidationFailure("pending V98 transaction requires manual audit")
    stage = Path(tempfile.mkdtemp(prefix=".product-orchestration-v98-stage-", dir=root))
    backups = stage / "backups"
    backups.mkdir()
    published: list[str] = []
    try:
        for path, data in outputs.items():
            target = stage / "outputs" / path
            target.parent.mkdir(parents=True, exist_ok=True)
            target.write_bytes(data)
        journal.write_bytes(_json_bytes({
            "schema": "tetra.v1.product-orchestration-transaction.v1",
            "state": "PREPARED",
            "output_order": list(OUTPUT_ORDER),
            "active_pointer": ACTIVE_POINTER,
        }, canonical=True))
        for index, path in enumerate(OUTPUT_ORDER):
            destination = root / path
            if destination.exists():
                shutil.copyfile(destination, backups / str(index))
            destination.parent.mkdir(parents=True, exist_ok=True)
            os.replace(stage / "outputs" / path, destination)
            published.append(path)
        stale = [
            path for path, data in outputs.items()
            if not _matches_output(root / path, data)
        ]
        if stale:
            raise ValidationFailure(
                "published V98 member differs: " + ", ".join(stale)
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
        description=(
            "Product Orchestration V98 V1-050 Surface Host boundary renderer"
        )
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
        ValidationFailure, OSError, KeyError, StopIteration, TypeError, ValueError
    ) as error:
        print(f"product-orchestration-v98: {error}", file=os.sys.stderr)
        return 1
    print(json.dumps(result, sort_keys=True))
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
