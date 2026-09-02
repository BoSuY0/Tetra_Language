#!/usr/bin/env python3
"""Publish V92 with real V1-044 Surface production integration authority."""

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
    """The V92 successor is partial, stale, or authority-incompatible."""


ROOT = Path(__file__).resolve().parents[3]
V91_MODULE_PATH = ROOT / "scripts/release/v1_0/product_orchestration_v91.py"
V91_POINTER = "docs/contracts/release/v1-authority-manifest.v91.json"
V91_POINTER_SHA256 = (
    "f0ede9006da2762f7668b27cebac5259d9123d985800828331e7f399f9d002d1"
)
V91_SOURCE_COMMIT = "c0d67c7060dea2d9f43e1b46a2532b7e64b0132f"
TASK_ID = "V1-044"
SOURCE_PHASE = "V1-044#implementation"
NEXT_READY_PHASE = SOURCE_PHASE
BASE_DISPLAY_ARCHITECTURE = "docs/architecture/surface_display_list_v1.md"
EXECUTION_KERNEL_ARCHITECTURE = "docs/architecture/execution_kernel_v1.md"
SURFACE_EXECUTION_ARCHITECTURE = (
    "docs/architecture/surface_execution_and_evidence_v1.md"
)
SUCCESSOR_PATH = (
    "docs/architecture/"
    "surface_persistent_worker_production_integration_successor_v1.md"
)
COMPILER_OUTPUT = "compiler"
IMPLEMENTATION_PRODUCER = f"{TASK_ID}.implementation_producer.0"
V91_TEST_PATH = (
    "tools/scriptstest/release_v10/"
    "product_orchestration_v91_v1_042s_validator_regression_snapshot_"
    "successor_test.py"
)
V92_TEST_PATH = (
    "tools/scriptstest/release_v10/"
    "product_orchestration_v92_v1_044_surface_persistent_worker_"
    "production_integration_successor_test.py"
)

NORMATIVE_PROJECTION = """\
schema=tetra.surface.persistent-worker-production-integration-successor.v1
decision=ADR-SURFACE-PERSISTENT-WORKER-PRODUCTION-INTEGRATION-SUCCESSOR-V1
status=ACTIVE_NORMATIVE_SUCCESSOR
owner=V1-100
predecessor_manifest=docs/contracts/release/v1-authority-manifest.v91.json
predecessor_sha256=f0ede9006da2762f7668b27cebac5259d9123d985800828331e7f399f9d002d1
predecessor_source_commit=c0d67c7060dea2d9f43e1b46a2532b7e64b0132f
task_id=V1-044
source_phase=V1-044#implementation
next_ready_phase=V1-044#implementation
observed_tetra_result=0_of_0
zero_test_selector=FORBIDDEN
production_worker_owner=EXECUTION_KERNEL_V1_ONLY
production_dispatch=COMPILER_GENERATED_CLOSED_SWITCH
production_dispatch_registry=NONEMPTY_SURFACE_ENTRY_SET
surface_capability=REQUIRED_WHEN_SURFACE_REGISTRY_LINKED
physical_workers=ONE_KERNEL_PRE_READY_PERSISTENT_SET
go_surfaceplan_pool=MODEL_AND_NEGATIVE_ORACLE_ONLY
canonical_rasterizer=TETRA
lane_framebuffer_pointer=FORBIDDEN
lane_destination=GUARDED_PRIVATE_OUTPUT_SCRATCH_ONLY
coordinator_copy=VALIDATED_EXACT_NONOVERLAPPING_SPANS_AFTER_JOIN
sequential_fallback_after_admission=FORBIDDEN
runtime_callback_jit_or_dlopen=FORBIDDEN
added_input=docs/architecture/execution_kernel_v1.md
added_input=docs/architecture/surface_execution_and_evidence_v1.md
added_input=docs/architecture/surface_persistent_worker_production_integration_successor_v1.md
added_output=compiler
focused_command_1=go test -buildvcs=false ./compiler -run SurfacePersistentKernel -count=1
focused_command_2=go test -buildvcs=false ./compiler/internal/buildruntime/execkernel -run SurfacePersistent|SurfaceDispatch -count=1
focused_command_3=go test -buildvcs=false ./compiler/internal/surfaceplan -run Persistent|Scratch -count=1
invalidation_source=V1-044#implementation
prior_bootstrap_trust_reusable=true
prior_product_implementation_reusable_outside_invalidation=true
prior_product_evidence_reusable=false
"""

IMPLEMENTATION_CLAUSE = (
    " Apply ADR-SURFACE-PERSISTENT-WORKER-PRODUCTION-INTEGRATION-"
    "SUCCESSOR-V1 exactly. Make the native Execution Kernel the only product "
    "worker owner, emit a nonempty compiler-generated closed Surface dispatch "
    "registry, and execute the Tetra rasterizer on pre-READY physical workers. "
    "Keep the Go surfaceplan pool as a planner and negative oracle only."
)
NEGATIVE_CLAUSE = (
    " Reject a zero-test selector, a planner-only or Go-goroutine product "
    "executor, an empty Surface dispatch registry, a hidden callback or JIT, "
    "a missing native Surface capability, a framebuffer pointer in a lane, "
    "or a sequential/full-frame fallback after admission."
)
DONE_SUFFIX = (
    " The real Tetra presenter compiles with a nonempty closed Surface dispatch "
    "registry; the one native Kernel advertises and opens Surface, uses its "
    "persistent physical workers, and completes submit/join/cancel without a "
    "Go pool, framebuffer lane pointer or post-admission sequential fallback."
)

FOCUSED_ARGV = (
    [
        "go", "test", "-buildvcs=false", "./compiler", "-run",
        "SurfacePersistentKernel", "-count=1",
    ],
    [
        "go", "test", "-buildvcs=false",
        "./compiler/internal/buildruntime/execkernel", "-run",
        "SurfacePersistent|SurfaceDispatch", "-count=1",
    ],
    [
        "go", "test", "-buildvcs=false", "./compiler/internal/surfaceplan",
        "-run", "Persistent|Scratch", "-count=1",
    ],
)
ADDED_INPUTS = (
    EXECUTION_KERNEL_ARCHITECTURE,
    SURFACE_EXECUTION_ARCHITECTURE,
    SUCCESSOR_PATH,
)
EXPECTED_CASE_DELTA = 19

SCOPED_SCHEMA = "tetra.v1.roadmap.proof-cases.v92"
GLOBAL_SCHEMA = "tetra.v1.roadmap.proof-case-manifest.v92"
OUTPUT_ORDER = (
    "docs/contracts/release/v1-roadmap-task-graph.v92.json",
    "docs/contracts/release/v1-roadmap-task-io.v92.json",
    "docs/contracts/release/v1-external-capabilities.v91.json",
    "docs/contracts/release/v1-roadmap-evidence-contracts.v91.json",
    "docs/contracts/release/v1-roadmap-proof-modules.v92.json",
    "docs/contracts/release/v1-roadmap-proof-cases.v92.json",
    "docs/contracts/release/v1-roadmap-invalidation-dag.v94.json",
    "docs/contracts/release/v1-roadmap-coverage.v92.json",
    "docs/contracts/release/v1-roadmap-local-output-catalog.v91.json",
    "docs/contracts/release/v1-roadmap-authority-registry.v92.json",
    "docs/contracts/release/v1-roadmap-output-content-registry.v91.json",
    "docs/contracts/release/v1-roadmap-generation-closure.v90.json",
    (
        "docs/plans/2026-08-22-tetra-v1-product-orchestration-v92-v1-044-"
        "surface-persistent-worker-production-integration-successor.md"
    ),
    "docs/contracts/release/v1-roadmap-proof-cases-v1-023i.v92.json",
    "docs/contracts/release/v1-authority-manifest.v92.json",
)
ACTIVE_POINTER = OUTPUT_ORDER[-1]
GLOBAL_PROOF_CASES_PATH = OUTPUT_ORDER[5]
SCOPED_PROOF_CASES_PATH = OUTPUT_ORDER[13]
SOURCE_PATHS = (
    V91_POINTER,
    "scripts/release/v1_0/product_orchestration_v91.py",
    "scripts/release/v1_0/validate-v1-roadmap-v91.py",
    V91_TEST_PATH,
    "scripts/release/v1_0/product_orchestration_v92.py",
    "scripts/release/v1_0/validate-v1-roadmap-v92.py",
    V92_TEST_PATH,
    BASE_DISPLAY_ARCHITECTURE,
    EXECUTION_KERNEL_ARCHITECTURE,
    SURFACE_EXECUTION_ARCHITECTURE,
    SUCCESSOR_PATH,
)
JOURNAL = ".product-orchestration-v92-transaction.json"


def _load_v91_module():
    spec = importlib.util.spec_from_file_location(
        "tetra_product_orchestration_v91_for_v92", V91_MODULE_PATH
    )
    if spec is None or spec.loader is None:
        raise ValidationFailure("Product Orchestration V91 renderer is unavailable")
    module = importlib.util.module_from_spec(spec)
    spec.loader.exec_module(module)
    return module


_V91 = _load_v91_module()
_BASE = _V91._BASE
_V63 = _V91._V63
_V67 = _V91._V67
_PHASE_PROJECTION = _V91._PHASE_PROJECTION
_PATH_REPLACEMENTS = dict(zip(_V91.OUTPUT_ORDER, OUTPUT_ORDER, strict=True))


def _json_bytes(value: Any, *, canonical: bool = False) -> bytes:
    return _V91._json_bytes(value, canonical=canonical)


def _load(root: Path, relative: str) -> dict[str, Any]:
    return _V91._load(root, relative)


def validate_v91_snapshot(root: Path) -> None:
    if hashlib.sha256((root / V91_POINTER).read_bytes()).hexdigest() != V91_POINTER_SHA256:
        raise ValidationFailure("immutable Product V91 predecessor drift")
    generation = _V91.load_generation(root)
    _V91.validate_generation(root, generation)


def load_v91_generation(root: Path) -> dict[str, Any]:
    validate_v91_snapshot(root)
    return _V91.load_generation(root)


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
        ("product-orchestration-v91", "product-orchestration-v92"),
        ("tetra.v1.roadmap.task-graph.v91", "tetra.v1.roadmap.task-graph.v92"),
        ("tetra.v1.roadmap.task-io.v91", "tetra.v1.roadmap.task-io.v92"),
        ("tetra.v1.external-capabilities.v90", "tetra.v1.external-capabilities.v91"),
        (
            "tetra.v1.roadmap.evidence-contracts.v90",
            "tetra.v1.roadmap.evidence-contracts.v91",
        ),
        ("tetra.v1.roadmap.proof-registry.v91", "tetra.v1.roadmap.proof-registry.v92"),
        (
            "tetra.v1.roadmap.proof-case-manifest.v91",
            "tetra.v1.roadmap.proof-case-manifest.v92",
        ),
        ("tetra.v1.roadmap.proof-cases.v91", SCOPED_SCHEMA),
        ("tetra.v1.invalidation-graph.v93", "tetra.v1.invalidation-graph.v94"),
        ("tetra.v1.roadmap.coverage.v91", "tetra.v1.roadmap.coverage.v92"),
        (
            "tetra.v1.roadmap.local-output-contract-catalog.v90",
            "tetra.v1.roadmap.local-output-contract-catalog.v91",
        ),
        (
            "tetra.v1.roadmap-authority-registry.v91",
            "tetra.v1.roadmap-authority-registry.v92",
        ),
        (
            "tetra.v1.roadmap.output-content-registry.v90",
            "tetra.v1.roadmap.output-content-registry.v91",
        ),
        (
            "tetra.v1.roadmap.generation-closure.v89",
            "tetra.v1.roadmap.generation-closure.v90",
        ),
        ("tetra.v1.authority-manifest.v91", "tetra.v1.authority-manifest.v92"),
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
    return _V91._authority_read_path(locator)


def compiler_output_path() -> dict[str, Any]:
    return {
        "locator": COMPILER_OUTPUT,
        "kind": "directory",
        "role": "existing_modify",
        "scope": "recursive",
        "access": "read_write",
        "producer": TASK_ID,
        "baseline_producer": "authority-baseline",
        "output_owner": TASK_ID,
        "producer_closure": [
            "authority-baseline", "V1-030", "V1-040", "V1-020", "V1-031",
            "V1-032", "V1-032R", "V1-041S", "V1-022", "V1-021", "V1-033",
            "V1-041", "V1-023A", "V1-023B", "V1-023I", "V1-024", "V1-025",
            "V1-034", "V1-042", "V1-042S", "V1-043", TASK_ID,
        ],
        "baseline_state": "must_exist_with_producer_closure",
        "digest_rule": "canonical-tree-sha256",
        "availability_phase": "implementation",
        "consumption_phase": "implementation",
    }


def compiler_output_edge() -> dict[str, Any]:
    return {
        "locator": COMPILER_OUTPUT,
        "producer_command_id": IMPLEMENTATION_PRODUCER,
        "transform_index": 0,
        "publication_boundary": "PRIVATE_STAGE_BEFORE_INTEGRATION",
    }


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
    return _V91._descendants(nodes, edges, order, source)


def validate_surface_successor(root: Path, payload: str | None = None) -> None:
    kernel = (root / EXECUTION_KERNEL_ARCHITECTURE).read_text(encoding="utf-8")
    surface = (root / SURFACE_EXECUTION_ARCHITECTURE).read_text(encoding="utf-8")
    if "__tetra_exec_v1_dispatch" not in kernel:
        raise ValidationFailure("Execution Kernel dispatch contract drifted")
    if "Execution Kernel is the only owner of Surface execution workers." not in surface:
        raise ValidationFailure("Surface worker-owner contract drifted")
    text = (
        (root / SUCCESSOR_PATH).read_text(encoding="utf-8")
        if payload is None
        else payload
    )
    begin = (
        "<!-- BEGIN SURFACE_PERSISTENT_WORKER_PRODUCTION_INTEGRATION_"
        "SUCCESSOR_V1 -->\n```text\n"
    )
    end = (
        "```\n<!-- END SURFACE_PERSISTENT_WORKER_PRODUCTION_INTEGRATION_"
        "SUCCESSOR_V1 -->"
    )
    if text == NORMATIVE_PROJECTION:
        projection = text
    elif text.count(begin) == 1 and text.count(end) == 1:
        projection = text.split(begin, 1)[1].split(end, 1)[0]
    else:
        raise ValidationFailure("V92 Surface successor projection is absent")
    if projection != NORMATIVE_PROJECTION:
        raise ValidationFailure("V92 Surface successor projection drifted")


def write_contract_sources(root: Path) -> dict[str, Any]:
    validate_surface_successor(root)
    return {"mode": "write-contracts", "status": "current", "written": []}


def _rebuild_task_claims(
    generation: dict[str, Any], old_forbidden: str, old_done: str
) -> None:
    task = _io_task(generation["task_io"])
    detail = _graph_task(generation["task_graph"])["authored_task_detail"]
    proof = _proof_contract(generation["proof_modules"])
    evidence = _evidence_contract(generation["evidence"])
    read_inputs = sorted(
        (row["locator"] for row in task["paths"] if row["access"] != "write"),
        key=str.encode,
    )
    paths = {row["locator"]: row for row in task["paths"]}
    edge_commands = {
        row["locator"]: row["producer_command_id"]
        for row in task["command_output_edges"]
    }
    old_claims = proof["done_claims"]
    tree_template = next(
        row for row in old_claims
        if row["predicate_module_id"] == "DECLARED_TREE_OUTPUT_V1"
    )
    bytes_template = next(
        row for row in old_claims
        if row["predicate_module_id"] == "DECLARED_BYTES_OUTPUT_V1"
    )
    envelope_template = next(
        row for row in old_claims
        if row["predicate_module_id"] == "DECLARED_EVIDENCE_ENVELOPE_V1"
    )
    aggregate = copy.deepcopy(next(
        row for row in old_claims if row["claim_kind"] == "TASK_AGGREGATE"
    ))
    claims: list[dict[str, Any]] = []
    for locator in task["declared_output_locators"]:
        path = paths[locator]
        producer = edge_commands[locator]
        if path["availability_phase"] == "evidence":
            claim = copy.deepcopy(envelope_template)
            predicate = "DECLARED_EVIDENCE_ENVELOPE_V1"
            parameters = copy.deepcopy(claim["predicate_parameters"])
            parameters.update({
                "digest_rule": path["digest_rule"],
                "locator": locator,
                "producer_command_id": producer,
            })
        elif path["kind"] == "directory":
            claim = copy.deepcopy(tree_template)
            predicate = "DECLARED_TREE_OUTPUT_V1"
            parameters = {
                "digest_rule": path["digest_rule"],
                "locator": locator,
                "producer_command_id": producer,
            }
        else:
            claim = copy.deepcopy(bytes_template)
            predicate = "DECLARED_BYTES_OUTPUT_V1"
            parameters = {
                "digest_rule": path["digest_rule"],
                "locator": locator,
                "producer_command_id": producer,
            }
        summary = f"Exact declared output {locator} is valid and producer-bound."
        claim.update({
            "claim_id": (
                f"TASK.{TASK_ID}.OUTPUT."
                + hashlib.sha256(locator.encode("utf-8")).hexdigest()
            ),
            "summary": summary,
            "provenance_text_sha256": hashlib.sha256(
                summary.encode("utf-8")
            ).hexdigest(),
            "producer_command_ids": [producer],
            "input_locator_ids": copy.deepcopy(read_inputs),
            "output_locator_ids": [locator],
            "predicate_module_id": predicate,
            "predicate_parameters": parameters,
        })
        claims.append(claim)

    aggregate.update({
        "summary": detail["done"],
        "provenance_text_sha256": hashlib.sha256(
            detail["done"].encode("utf-8")
        ).hexdigest(),
        "producer_command_ids": sorted(
            {
                command
                for claim in claims
                for command in claim["producer_command_ids"]
            },
            key=str.encode,
        ),
        "input_locator_ids": copy.deepcopy(read_inputs),
        "output_locator_ids": copy.deepcopy(task["declared_output_locators"]),
    })
    aggregate["predicate_parameters"]["required_claim_ids"] = sorted(
        (row["claim_id"] for row in claims), key=str.encode
    )
    proof["done_claims"] = [*claims, aggregate]
    if proof["forbidden_rules"][0]["summary"] != old_forbidden:
        raise ValidationFailure("V91 V1-044 proof negative contract drifted")
    proof["forbidden_rules"][0]["summary"] = detail["forbidden"]
    proof["forbidden_rules"][0]["provenance_text_sha256"] = hashlib.sha256(
        detail["forbidden"].encode("utf-8")
    ).hexdigest()

    manifest = next(
        row for row in generation["proof_cases"]["task_case_manifests"]
        if row["task_id"] == TASK_ID
    )
    output_family = next(
        row for row in proof["universal_case_families"]
        if row["family_id"] == "U04-OUTPUT"
    )
    _V67._regenerate_family_cases(
        TASK_ID, output_family, manifest, task["declared_output_locators"]
    )
    for row in manifest["cases"]:
        row["evidence_output_locator_ids"] = copy.deepcopy(
            task["declared_output_locators"]
        )
    for row in proof["domain_failure_cases"]:
        row["evidence_output_locator_ids"] = copy.deepcopy(
            task["declared_output_locators"]
        )

    if evidence["negative_tests"][0] != old_forbidden:
        raise ValidationFailure("V91 V1-044 evidence text contract drifted")
    evidence["negative_tests"][0] = detail["forbidden"]
    requirements: list[dict[str, Any]] = []
    artifacts: list[dict[str, Any]] = []
    old_requirements = {
        row["claim_id"]: row for row in evidence["task_specific_requirements"]
    }
    template_requirement = next(
        row for row in evidence["task_specific_requirements"]
        if row["artifact_validators"]
    )
    for index, claim in enumerate(claims):
        requirement = copy.deepcopy(
            old_requirements.get(claim["claim_id"], template_requirement)
        )
        artifact = _V67._artifact_for_claim(claim)
        requirement.update({
            "id": f"{TASK_ID}.claim-validator.{index}",
            "claim_id": claim["claim_id"],
            "claim_contract_sha256": hashlib.sha256(
                _BASE._canonical_bytes(claim)
            ).hexdigest(),
            "ordered_command_ids": copy.deepcopy(claim["producer_command_ids"]),
            "artifact_validators": [copy.deepcopy(artifact)],
            "pass_predicate": {
                "predicate_id": claim["predicate_module_id"],
                "predicate_parameters": copy.deepcopy(
                    claim["predicate_parameters"]
                ),
                "expected_verdict": "PASS",
                "producer_verdict_visible": False,
            },
        })
        requirements.append(requirement)
        artifacts.append(artifact)
    aggregate_requirement = copy.deepcopy(
        old_requirements[aggregate["claim_id"]]
    )
    aggregate_requirement.update({
        "id": f"{TASK_ID}.claim-validator.{len(claims)}",
        "claim_id": aggregate["claim_id"],
        "claim_contract_sha256": hashlib.sha256(
            _BASE._canonical_bytes(aggregate)
        ).hexdigest(),
        "ordered_command_ids": copy.deepcopy(
            aggregate["producer_command_ids"]
        ),
        "artifact_validators": [],
        "pass_predicate": {
            "predicate_id": "TASK_AGGREGATE_V1",
            "predicate_parameters": copy.deepcopy(
                aggregate["predicate_parameters"]
            ),
            "expected_verdict": "PASS",
            "producer_verdict_visible": False,
        },
    })
    requirements.append(aggregate_requirement)
    evidence["claim_ids"] = [
        *(row["claim_id"] for row in claims), aggregate["claim_id"]
    ]
    task["evidence_requirements"] = [
        *(row["summary"] for row in claims), detail["done"]
    ]
    evidence["task_specific_requirements"] = requirements
    evidence["validator_dispatch"]["artifact_contracts"] = artifacts
    evidence["validator_dispatch"]["pass_predicate"][
        "required_claim_ids"
    ] = copy.deepcopy(evidence["claim_ids"])
    _V67._refresh_local_output_catalog(generation)


def _repair_surface_contract(generation: dict[str, Any]) -> None:
    detail = _graph_task(generation["task_graph"])["authored_task_detail"]
    files = detail["files"]
    base_marker = "E:" + BASE_DISPLAY_ARCHITECTURE
    new_markers = ["E:" + locator for locator in ADDED_INPUTS]
    if files.count(base_marker) != 1 or any(marker in files for marker in new_markers):
        raise ValidationFailure("V91 V1-044 architecture input boundary drifted")
    insert_at = files.index(base_marker) + 1
    files[insert_at:insert_at] = new_markers
    old_forbidden = detail["forbidden"]
    old_done = detail["done"]
    if (
        IMPLEMENTATION_CLAUSE in detail["implement"][2]
        or NEGATIVE_CLAUSE in old_forbidden
        or DONE_SUFFIX in old_done
    ):
        raise ValidationFailure("V91 V1-044 successor text already present")
    detail["implement"][2] += IMPLEMENTATION_CLAUSE
    detail["focused"] = [" ".join(argv) for argv in FOCUSED_ARGV]
    detail["forbidden"] = old_forbidden + NEGATIVE_CLAUSE
    detail["done"] = old_done + DONE_SUFFIX

    task = _io_task(generation["task_io"])
    path_ids = {row["locator"] for row in task["paths"]}
    if COMPILER_OUTPUT in path_ids or any(locator in path_ids for locator in ADDED_INPUTS):
        raise ValidationFailure("V91 V1-044 production ownership is not the expected gap")
    task["paths"].extend(authority_read_path(locator) for locator in ADDED_INPUTS)
    task["paths"].append(compiler_output_path())
    task["paths"].sort(key=lambda row: row["locator"].encode("utf-8"))
    task["declared_output_locators"].append(COMPILER_OUTPUT)
    task["declared_output_locators"].sort(key=str.encode)
    task["command_output_edges"].append(compiler_output_edge())
    task["command_output_edges"].sort(
        key=lambda row: row["locator"].encode("utf-8")
    )

    commands = task["commands"]
    tdd_indexes = [index for index, row in enumerate(commands) if row["class"] == "tdd"]
    if len(tdd_indexes) != 2:
        raise ValidationFailure("V91 V1-044 focused command boundary drifted")
    insert_index = tdd_indexes[0]
    template = copy.deepcopy(commands[insert_index])
    commands[:] = [row for row in commands if row["class"] != "tdd"]
    replacements: list[dict[str, Any]] = []
    for index, argv in enumerate(FOCUSED_ARGV):
        command = copy.deepcopy(template)
        command.update({
            "argv": copy.deepcopy(argv),
            "environment": {},
            "environment_refs": [],
            "id": f"{TASK_ID}.tdd.{index}",
        })
        replacements.append(command)
    commands[insert_index:insert_index] = replacements
    if task["negative_tests"][0] != old_forbidden:
        raise ValidationFailure("V91 V1-044 task negative contract drifted")
    task["negative_tests"][0] = detail["forbidden"]

    _V63._regenerate_input_family(generation, TASK_ID)
    proof = _proof_contract(generation["proof_modules"])
    manifest = next(
        row for row in generation["proof_cases"]["task_case_manifests"]
        if row["task_id"] == TASK_ID
    )
    command_family = next(
        row for row in proof["universal_case_families"]
        if row["family_id"] == "U03-COMMAND"
    )
    command_ids = sorted(
        (row["id"] for row in task["commands"] if row["class"] != "mutation_runner"),
        key=str.encode,
    )
    _V67._regenerate_family_cases(
        TASK_ID, command_family, manifest, command_ids
    )
    _rebuild_task_claims(generation, old_forbidden, old_done)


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
        "generation": "product-orchestration-v92",
        "task_case_manifests": [copy.deepcopy(manifest)],
    }


def _build_generation(root: Path) -> dict[str, Any]:
    predecessor = load_v91_generation(root)
    generation = _replace(copy.deepcopy(predecessor))
    generation["generation"] = "product-orchestration-v92"
    schemas = {
        "task_graph": "tetra.v1.roadmap.task-graph.v92",
        "task_io": "tetra.v1.roadmap.task-io.v92",
        "capabilities": "tetra.v1.external-capabilities.v91",
        "evidence": "tetra.v1.roadmap.evidence-contracts.v91",
        "proof_modules": "tetra.v1.roadmap.proof-registry.v92",
        "proof_cases": GLOBAL_SCHEMA,
        "coverage": "tetra.v1.roadmap.coverage.v92",
        "local_output_catalog": (
            "tetra.v1.roadmap.local-output-contract-catalog.v91"
        ),
    }
    for key, schema in schemas.items():
        generation[key].update({
            "schema": schema,
            "generation": "product-orchestration-v92",
        })
    _repair_surface_contract(generation)
    selector_repair = _BASE._refresh_selector_identities(generation["proof_cases"])
    if (
        selector_repair["before"]["case_count"] <= 0
        or selector_repair["after"]["case_count"] != 0
        or selector_repair["changed_case_count"]
        != selector_repair["before"]["case_count"]
    ):
        raise ValidationFailure("V92 versioned selector refresh is incomplete")
    _BASE._recompute_proof_closure(generation)
    generation["scoped_proof_cases"] = _proof_cases_for_v1_023i(generation)

    nodes, edges, order = _PHASE_PROJECTION(generation["task_graph"])
    invalidated = _descendants(nodes, edges, order, SOURCE_PHASE)
    generation["invalidation"] = {
        "schema": "tetra.v1.invalidation-graph.v94",
        "generation": "product-orchestration-v92",
        "phase_nodes": nodes,
        "phase_edges": edges,
        "phase_topological_order": order,
        "phase_node_count": len(nodes),
        "phase_edge_count": len(edges),
        "phase_cycle_count": 0,
        "authority_successor_invalidation": {
            "successor_id": (
                "SURFACE_PERSISTENT_WORKER_PRODUCTION_INTEGRATION_SUCCESSOR_V1"
            ),
            "owner_task_id": "V1-100",
            "source_phase_id": SOURCE_PHASE,
            "next_ready_phase_id": NEXT_READY_PHASE,
            "reason": "V1_044_PRODUCT_EXECUTOR_AND_FOCUSED_PROOF_MISSING",
            "observed_failure_codes": [
                "V1_044_TETRA_SELECTOR_EXECUTED_ZERO_TESTS",
                "V1_044_GO_WORKER_POOL_HAS_NO_PRODUCTION_CALLER",
                "V1_044_PRESENTER_REMAINS_SEQUENTIAL",
                "EXECUTION_KERNEL_SURFACE_CAPABILITY_ABSENT",
                "EXECUTION_KERNEL_SURFACE_PROVIDER_UNAVAILABLE",
                "COMPILER_SURFACE_DISPATCH_REGISTRY_ABSENT",
                "V1_044_COMPILER_OUTPUT_OWNERSHIP_ABSENT",
            ],
            "mismatched_task_ids": [TASK_ID],
            "decision_successor_path": SUCCESSOR_PATH,
            "predecessor_source_commit": V91_SOURCE_COMMIT,
            "zero_test_selector": "FORBIDDEN",
            "go_surfaceplan_pool_role": "MODEL_AND_NEGATIVE_ORACLE_ONLY",
            "added_input_locators": list(ADDED_INPUTS),
            "added_output_locators": [COMPILER_OUTPUT],
            "replacement_focused_commands": [
                copy.deepcopy(argv) for argv in FOCUSED_ARGV
            ],
            "repaired_authority_locators": list(OUTPUT_ORDER),
            "repaired_contract_fields": [
                "v1_044_compiler_recursive_output_ownership",
                "v1_044_nonempty_focused_test_selectors",
                "v1_044_compiler_generated_surface_dispatch",
                "v1_044_native_execution_kernel_surface_provider",
                "v1_044_tetra_rasterizer_production_path",
                "v1_044_proof_evidence_output_closure",
            ],
            "prior_bootstrap_trust_reusable": True,
            "prior_product_implementation_reusable_outside_invalidation": True,
            "prior_product_evidence_reusable": False,
            "invalidated_phase_ids": invalidated,
            "invalidated_phase_count": len(invalidated),
        },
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
            "V92 selector identity mismatch: " + ", ".join(selector_issues[:8])
        )
    mismatches = _BASE._proof_ref_mismatches(generation)
    if mismatches:
        raise ValidationFailure(
            "V92 proof-reference closure mismatch: "
            + ", ".join(sorted(set(mismatches)))
        )
    recomputed = copy.deepcopy(generation)
    _BASE._recompute_proof_closure(recomputed)
    for key in ("proof_modules", "proof_cases", "task_io", "evidence"):
        if recomputed[key] != generation[key]:
            raise ValidationFailure(f"V92 {key} digest closure drifted")
    predecessor = load_v91_generation(root)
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
            expected += EXPECTED_CASE_DELTA
        if len(manifest["cases"]) != expected:
            raise ValidationFailure(f"V92 {task_id} proof-case cardinality drifted")
    if (
        generation["proof_cases"]["expanded_case_count"]
        != predecessor["proof_cases"]["expanded_case_count"] + EXPECTED_CASE_DELTA
    ):
        raise ValidationFailure("V92 global proof-case cardinality drifted")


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
        raise ValidationFailure("WK-EXE-02 V92 product runner ownership drifted")
    for task in generation["task_io"]["tasks"]:
        command = next(
            row for row in task["commands"] if row["class"] == "mutation_runner"
        )
        if command["argv"] != _mutation_argv(task["task_id"]):
            raise ValidationFailure(f"{task['task_id']} V92 mutation authority is stale")
        paths = {row["locator"]: row for row in task["paths"]}
        if _BASE.STALE_CORPUS_PATH in paths or not _BASE.EXECUTOR_PATHS.issubset(paths):
            raise ValidationFailure(
                f"{task['task_id']} V92 product runner owner path drifted"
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
        or scoped.get("generation") != "product-orchestration-v92"
        or scoped.get("product_task_count") != 1
        or scoped.get("bootstrap_task_count") != 0
        or scoped.get("unified_task_count") != 1
        or scoped.get("expanded_case_count") != len(expected["cases"])
        or scoped.get("task_case_manifests") != [expected]
    ):
        raise ValidationFailure("V92 scoped V1-023I registry drifted")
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
            raise ValidationFailure(f"V92 proof input binding drifted: {locator}")
    command = next(
        row for row in task["commands"]
        if row["id"] == "V1-023I.domain_validator.0"
    )
    index = command["argv"].index("--proof-cases") + 1
    if command["argv"][index] != SCOPED_PROOF_CASES_PATH:
        raise ValidationFailure("V92 V1-023I command lost scoped registry")


def _validate_surface_contract(root: Path, generation: dict[str, Any]) -> None:
    validate_surface_successor(root)
    predecessor = _replace(copy.deepcopy(load_v91_generation(root)))
    current_graph = {
        row["id"]: row for row in generation["task_graph"]["tasks"]
    }
    old_graph = {row["id"]: row for row in predecessor["task_graph"]["tasks"]}
    current_io = {
        row["task_id"]: row for row in generation["task_io"]["tasks"]
    }
    old_io = {row["task_id"]: row for row in predecessor["task_io"]["tasks"]}
    def without_proof_ref(row: dict[str, Any]) -> dict[str, Any]:
        value = copy.deepcopy(row)
        value.pop("proof_contract_ref", None)
        return value

    if (
        {key: value for key, value in current_graph.items() if key != TASK_ID}
        != {key: value for key, value in old_graph.items() if key != TASK_ID}
        or {
            key: without_proof_ref(value)
            for key, value in current_io.items()
            if key != TASK_ID
        }
        != {
            key: without_proof_ref(value)
            for key, value in old_io.items()
            if key != TASK_ID
        }
    ):
        raise ValidationFailure("V92 changed a task outside V1-044")
    task = current_io[TASK_ID]
    old_task = old_io[TASK_ID]
    paths = {row["locator"]: row for row in task["paths"]}
    old_paths = {row["locator"]: row for row in old_task["paths"]}
    if (
        {
            key: value for key, value in paths.items()
            if key not in (*ADDED_INPUTS, COMPILER_OUTPUT)
        }
        != old_paths
    ):
        raise ValidationFailure("V92 V1-044 path delta is not exact")
    for locator in ADDED_INPUTS:
        if paths.get(locator) != authority_read_path(locator):
            raise ValidationFailure(f"V92 architecture input drifted: {locator}")
    if paths.get(COMPILER_OUTPUT) != compiler_output_path():
        raise ValidationFailure("V92 compiler output ownership drifted")
    if (
        set(task["declared_output_locators"])
        != set(old_task["declared_output_locators"]) | {COMPILER_OUTPUT}
    ):
        raise ValidationFailure("V92 declared output delta is not exact")
    edges = {row["locator"]: row for row in task["command_output_edges"]}
    old_edges = {
        row["locator"]: row for row in old_task["command_output_edges"]
    }
    if (
        {key: value for key, value in edges.items() if key != COMPILER_OUTPUT}
        != old_edges
        or edges.get(COMPILER_OUTPUT) != compiler_output_edge()
    ):
        raise ValidationFailure("V92 compiler producer edge drifted")
    tdd = [row for row in task["commands"] if row["class"] == "tdd"]
    if [row["argv"] for row in tdd] != list(FOCUSED_ARGV):
        raise ValidationFailure("V92 focused Surface commands drifted")
    if any("${TETRA_COMPILER}" in row["argv"] for row in task["commands"]):
        raise ValidationFailure("V92 retained a false-green Tetra selector")
    non_tdd = [row for row in task["commands"] if row["class"] != "tdd"]
    old_non_tdd = [row for row in old_task["commands"] if row["class"] != "tdd"]
    if non_tdd != old_non_tdd:
        raise ValidationFailure("V92 changed a non-focused V1-044 command")
    detail = current_graph[TASK_ID]["authored_task_detail"]
    if (
        detail["focused"] != [" ".join(argv) for argv in FOCUSED_ARGV]
        or IMPLEMENTATION_CLAUSE not in detail["implement"][2]
        or NEGATIVE_CLAUSE not in detail["forbidden"]
        or DONE_SUFFIX not in detail["done"]
        or any("E:" + locator not in detail["files"] for locator in ADDED_INPUTS)
        or task["negative_tests"][0] != detail["forbidden"]
    ):
        raise ValidationFailure("V92 authored Surface contract drifted")
    proof = _proof_contract(generation["proof_modules"])
    read_inputs = sorted(
        (row["locator"] for row in task["paths"] if row["access"] != "write"),
        key=str.encode,
    )
    if any(row["input_locator_ids"] != read_inputs for row in proof["done_claims"]):
        raise ValidationFailure("V92 V1-044 proof input closure drifted")
    output_claims = [
        row for row in proof["done_claims"]
        if row["claim_kind"] == "DECLARED_OUTPUT"
    ]
    if [row["output_locator_ids"][0] for row in output_claims] != task[
        "declared_output_locators"
    ]:
        raise ValidationFailure("V92 V1-044 output proof closure drifted")
    compiler_claim = next(
        row for row in output_claims
        if row["output_locator_ids"] == [COMPILER_OUTPUT]
    )
    if (
        compiler_claim["predicate_module_id"] != "DECLARED_TREE_OUTPUT_V1"
        or compiler_claim["producer_command_ids"] != [IMPLEMENTATION_PRODUCER]
    ):
        raise ValidationFailure("V92 compiler output proof drifted")
    evidence = _evidence_contract(generation["evidence"])
    if evidence["negative_tests"][0] != detail["forbidden"]:
        raise ValidationFailure("V92 proof/evidence text projection drifted")
    catalog = {
        (row["task_id"], row["locator"])
        for row in generation["local_output_catalog"]["rows"]
    }
    if (TASK_ID, COMPILER_OUTPUT) not in catalog:
        raise ValidationFailure("V92 local output catalog omits compiler")
    downstream = _io_task(generation["task_io"], "V1-045")
    compiler_read = next(
        row for row in downstream["paths"] if row["locator"] == COMPILER_OUTPUT
    )
    if compiler_read["producer"] != TASK_ID or TASK_ID not in compiler_read[
        "producer_closure"
    ]:
        raise ValidationFailure("V92 downstream compiler lineage drifted")


def _validate_invalidation(generation: dict[str, Any]) -> None:
    nodes, edges, order = _PHASE_PROJECTION(generation["task_graph"])
    descendants = _descendants(nodes, edges, order, SOURCE_PHASE)
    invalidation = generation["invalidation"]
    successor = invalidation.get("authority_successor_invalidation", {})
    if (
        invalidation.get("schema") != "tetra.v1.invalidation-graph.v94"
        or invalidation.get("generation") != "product-orchestration-v92"
        or invalidation.get("phase_nodes") != nodes
        or invalidation.get("phase_edges") != edges
        or invalidation.get("phase_topological_order") != order
        or invalidation.get("phase_node_count") != len(nodes)
        or invalidation.get("phase_edge_count") != len(edges)
        or invalidation.get("phase_cycle_count") != 0
        or successor.get("successor_id")
        != "SURFACE_PERSISTENT_WORKER_PRODUCTION_INTEGRATION_SUCCESSOR_V1"
        or successor.get("owner_task_id") != "V1-100"
        or successor.get("source_phase_id") != SOURCE_PHASE
        or successor.get("next_ready_phase_id") != NEXT_READY_PHASE
        or successor.get("added_input_locators") != list(ADDED_INPUTS)
        or successor.get("added_output_locators") != [COMPILER_OUTPUT]
        or successor.get("invalidated_phase_ids") != descendants
        or successor.get("invalidated_phase_count") != len(descendants)
        or successor.get("prior_bootstrap_trust_reusable") is not True
        or successor.get("prior_product_implementation_reusable_outside_invalidation")
        is not True
        or successor.get("prior_product_evidence_reusable") is not False
    ):
        raise ValidationFailure("V92 successor invalidation closure mismatch")
    for retained in (
        "V1-023I#implementation", "V1-032R#implementation",
        "V1-040#implementation", "V1-041P#implementation",
        "V1-041#implementation", "V1-042#implementation",
        "V1-042S#implementation", "V1-043#implementation",
        "V1-076A#implementation",
    ):
        if retained in descendants:
            raise ValidationFailure(f"V92 invalidated retained phase {retained}")


def validate_generation(root: Path, generation: dict[str, Any]) -> None:
    if hashlib.sha256((root / V91_POINTER).read_bytes()).hexdigest() != V91_POINTER_SHA256:
        raise ValidationFailure("immutable Product V91 predecessor drift")
    if generation.get("generation") != "product-orchestration-v92":
        raise ValidationFailure("V92 generation identity mismatch")
    schemas = {
        "task_graph": "tetra.v1.roadmap.task-graph.v92",
        "task_io": "tetra.v1.roadmap.task-io.v92",
        "capabilities": "tetra.v1.external-capabilities.v91",
        "evidence": "tetra.v1.roadmap.evidence-contracts.v91",
        "proof_modules": "tetra.v1.roadmap.proof-registry.v92",
        "proof_cases": GLOBAL_SCHEMA,
        "coverage": "tetra.v1.roadmap.coverage.v92",
        "local_output_catalog": (
            "tetra.v1.roadmap.local-output-contract-catalog.v91"
        ),
    }
    for key, schema in schemas.items():
        if generation[key].get("schema") != schema:
            raise ValidationFailure(f"V92 {key} schema mismatch")
        if generation[key].get("generation") != "product-orchestration-v92":
            raise ValidationFailure(f"V92 {key} generation mismatch")
    encoded = json.dumps(generation, ensure_ascii=False, sort_keys=True)
    stale = [
        old for old, new in _PATH_REPLACEMENTS.items()
        if old != new and old in encoded
    ]
    if stale:
        raise ValidationFailure(
            "stale V91 authority locator remains: " + ", ".join(stale)
        )
    _validate_proof_closure(root, generation)
    _validate_runner_ownership(generation)
    _validate_scoped_registry(generation)
    _validate_surface_contract(root, generation)
    _validate_invalidation(generation)
    if generation != _build_generation(root):
        raise ValidationFailure("V92 generation differs from the exact successor")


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
        "v1_044_expanded_proof_case_count": proof["expanded_case_count"],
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
        "# Tetra v1 Product Orchestration V92 Surface production integration\n\n"
        "V92 preserves immutable V91 and completed work outside the V1-044 "
        "descendant closure. It adds the compiler output already required by "
        "the V1-045 producer lineage. It replaces the zero-test selector with "
        "task-owned compiler, native Kernel and planner checks. V1-044 remains "
        "the next ready phase.\n"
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
        "schema": "tetra.v1.roadmap-authority-registry.v92",
        "generation": "product-orchestration-v92",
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
        "schema": "tetra.v1.roadmap.output-content-registry.v91",
        "generation": "product-orchestration-v92",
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
        "schema": "tetra.v1.roadmap.generation-closure.v90",
        "generation": "product-orchestration-v92",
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
        b"tetra-product-orchestration-v92\0"
        + b"".join(
            bytes.fromhex(row["sha256"])
            for row in [*content_rows, *source_rows]
        )
    ).hexdigest()
    values[ACTIVE_POINTER] = _json_bytes({
        "schema": "tetra.v1.authority-manifest.v92",
        "manifest_version": 92,
        "generation": "product-orchestration-v92",
        "active": True,
        "predecessor": {
            "path": V91_POINTER,
            "sha256": V91_POINTER_SHA256,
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
        raise ValidationFailure("partial or reordered V92 generation")
    manifest = json.loads(outputs[ACTIVE_POINTER])
    for path, row in zip(OUTPUT_ORDER[:-1], manifest["content_rows"], strict=True):
        if row != {
            "path": path,
            "bytes_u64": str(len(outputs[path])),
            "sha256": hashlib.sha256(outputs[path]).hexdigest(),
        }:
            raise ValidationFailure(f"mixed or stale V92 member: {path}")
    for path, row in zip(SOURCE_PATHS, manifest["source_rows"], strict=True):
        payload = (root / path).read_bytes()
        if row != {
            "path": path,
            "bytes_u64": str(len(payload)),
            "sha256": hashlib.sha256(payload).hexdigest(),
        }:
            raise ValidationFailure(f"V92 renderer source binding drift: {path}")
    if outputs[ACTIVE_POINTER] != _json_bytes(manifest, canonical=True):
        raise ValidationFailure("V92 active manifest is not canonical JSON")


def _matches_output(path: Path, expected: bytes) -> bool:
    return _V91._matches_output(path, expected)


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
                "authoritative V92 successor differs: " + ", ".join(stale)
            )
        del outputs
        gc.collect()
        generation = load_generation(root)
        validate_generation(root, generation)
        readiness_report(root, generation)
        return {"mode": "check", "status": "current", "output_count": output_count}

    journal = root / JOURNAL
    if journal.exists():
        raise ValidationFailure("pending V92 transaction requires manual audit")
    stage = Path(tempfile.mkdtemp(prefix=".product-orchestration-v92-stage-", dir=root))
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
                "published V92 member differs: " + ", ".join(stale)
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
        description="Product Orchestration V92 Surface production successor renderer"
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
        print(f"product-orchestration-v92: {error}", file=os.sys.stderr)
        return 1
    print(json.dumps(result, sort_keys=True))
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
