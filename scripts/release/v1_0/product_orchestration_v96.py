#!/usr/bin/env python3
"""Publish V96 with a coherent V1-045 numerical evidence pipeline."""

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
    """The V96 successor is partial, stale, or authority-incompatible."""


ROOT = Path(__file__).resolve().parents[3]
V95_MODULE_PATH = ROOT / "scripts/release/v1_0/product_orchestration_v95.py"
V95_POINTER = "docs/contracts/release/v1-authority-manifest.v95.json"
V95_POINTER_SHA256 = (
    "a3912848ed51821934c2972c0bafe25b78a3a7477ac4e67fd7645628f2e758dc"
)
V95_SOURCE_COMMIT = "b2f74f8a73bae6003b9c8b0a457fc732b392afac"
TASK_ID = "V1-045"
SOURCE_PHASE = "V1-045#implementation"
NEXT_READY_PHASE = SOURCE_PHASE
IMPLEMENTATION_PRODUCER_ID = "V1-045.implementation_producer.0"
CALIBRATION_COMMAND_ID = "V1-045.tdd.0"
MEASUREMENT_COMMAND_ID = "V1-045.tdd.1"
VALIDATION_COMMAND_ID = "V1-045.tdd.2"
INTEGRATION_COMMAND_ID = "V1-045.integration.0"
NUMERICAL_REPORT = "reports/v1_0/memory/numerical-closure.json"
ENVELOPE_REPORT = "reports/v1_0/kernel/pre-actor-closure.json"
ENVELOPE_PRODUCER_ID = "V1-045.producer.0"
PROFILE_PATH = "docs/release/v1_0/perf-profile-linux-x64.v1.json"
MEASUREMENT_PLAN_REF = "${TETRA_MEMORY_MEASUREMENT_PLAN}"
RAW_ROOT_REF = "${TETRA_RAW_EVIDENCE}"
CAMPAIGN_DIR_REF = RAW_ROOT_REF + "/v1-045-memory-campaign"
CAMPAIGN_REF = CAMPAIGN_DIR_REF + "/campaign.json"
CALIBRATION_PREFLIGHT_REF = (
    RAW_ROOT_REF + "/v1-045-memory-calibration-preflight.json"
)
CONTROLLER_PATH = "tools/internal/v1roadmapexec/controller/product.go"
SUCCESSOR_PATH = (
    "docs/architecture/"
    "memory_numerical_closure_evidence_pipeline_successor_v1.md"
)
V95_TEST_PATH = (
    "tools/scriptstest/release_v10/"
    "product_orchestration_v95_v1_062r_actor_program_registry_output_"
    "phase_successor_test.py"
)
V96_TEST_PATH = (
    "tools/scriptstest/release_v10/"
    "product_orchestration_v96_v1_045_numerical_closure_producer_phase_"
    "successor_test.py"
)
NORMATIVE_PROJECTION = """\
schema=tetra.memory.numerical-closure-evidence-pipeline-successor.v1
decision=ADR-MEMORY-NUMERICAL-CLOSURE-EVIDENCE-PIPELINE-SUCCESSOR-V1
status=ACTIVE_NORMATIVE_SUCCESSOR
owner=V1-100
predecessor_manifest=docs/contracts/release/v1-authority-manifest.v95.json
predecessor_sha256=a3912848ed51821934c2972c0bafe25b78a3a7477ac4e67fd7645628f2e758dc
predecessor_source_commit=b2f74f8a73bae6003b9c8b0a457fc732b392afac
task_id=V1-045
source_phase=V1-045#implementation
next_ready_phase=V1-045#implementation
implementation_producer=V1-045.implementation_producer.0
implementation_stage_outputs=0
numerical_report=reports/v1_0/memory/numerical-closure.json
numerical_report_availability_phase=evidence
numerical_report_consumption_phase=evidence
numerical_report_producer=V1-045.tdd.2
envelope_report=reports/v1_0/kernel/pre-actor-closure.json
envelope_report_producer=V1-045.producer.0
measurement_plan_parameter=TETRA_MEMORY_MEASUREMENT_PLAN:absolute-path
raw_campaign_root=TETRA_RAW_EVIDENCE/v1-045-memory-campaign
calibration_cli=profile+phase+out
measurement_cli=profile+plan+raw-dir+out
validation_cli=profile+campaign+explicit-noclobber-report-sink
integration_selector=EXACT_PACKAGES_WITHOUT_RUN_FILTER
focused_command_change=STALE_V95_TO_CURRENT_V1_026_CLI
invalidation_source=V1-045#implementation
prior_bootstrap_trust_reusable=true
prior_product_implementation_reusable_outside_invalidation=true
prior_product_evidence_reusable=false
"""
NEGATIVE_ROWS = (
    (
        "Reject a V1-045 numerical report edge to the implementation "
        "producer or any implementation-phase numerical report row."
    ),
    (
        "Reject a numerical campaign without an absolute immutable "
        "measurement plan and a fresh raw directory outside the repository."
    ),
    (
        "Reject stale performance CLI flags, a validator sink without "
        "no-clobber behavior, or a report not produced by V1-045.tdd.2."
    ),
    (
        "Reject a V1-045 integration command whose run filter can select "
        "zero intended Kernel or Memory tests."
    ),
)

CALIBRATION_ARGV = [
    "go", "run", "-buildvcs=false", "./tools/cmd/perf-env-calibrate",
    "--profile", PROFILE_PATH,
    "--phase", "pre",
    "--out", CALIBRATION_PREFLIGHT_REF,
]
MEASUREMENT_ARGV = [
    "go", "run", "-buildvcs=false", "./tools/cmd/measure-memory-closure-v2",
    "--profile", PROFILE_PATH,
    "--plan", MEASUREMENT_PLAN_REF,
    "--raw-dir", CAMPAIGN_DIR_REF,
    "--out", CAMPAIGN_REF,
]
VALIDATION_SCRIPT = (
    "set -euo pipefail; set -o noclobber; "
    "exec go run -buildvcs=false "
    "./tools/cmd/validate-performance-campaign "
    "--profile \"$1\" --campaign \"$2\" > \"$3\""
)
VALIDATION_ARGV = [
    "bash", "-c", VALIDATION_SCRIPT,
    "v1-045-validate-performance-campaign",
    PROFILE_PATH, CAMPAIGN_REF, NUMERICAL_REPORT,
]
INTEGRATION_ARGV = [
    "go", "test", "-buildvcs=false",
    "./compiler/internal/buildruntime/memrt",
    "./compiler/internal/buildruntime/execkernel",
    "./compiler/internal/runtimeabi",
    "./compiler/tests/runtimeabi",
    "-count=1",
]
FOCUSED_DETAIL = [
    (
        "go run -buildvcs=false ./tools/cmd/perf-env-calibrate "
        "--profile docs/release/v1_0/perf-profile-linux-x64.v1.json "
        "--phase pre --out <raw-evidence>/"
        "v1-045-memory-calibration-preflight.json"
    ),
    (
        "go run -buildvcs=false ./tools/cmd/measure-memory-closure-v2 "
        "--profile docs/release/v1_0/perf-profile-linux-x64.v1.json "
        "--plan <measurement-plan> --raw-dir "
        "<raw-evidence>/v1-045-memory-campaign --out "
        "<raw-evidence>/v1-045-memory-campaign/campaign.json"
    ),
    (
        "bash -c <explicit-noclobber-validator-sink> "
        "docs/release/v1_0/perf-profile-linux-x64.v1.json "
        "<raw-evidence>/v1-045-memory-campaign/campaign.json "
        "reports/v1_0/memory/numerical-closure.json"
    ),
]
INTEGRATION_DETAIL = [" ".join(INTEGRATION_ARGV)]

SCOPED_SCHEMA = "tetra.v1.roadmap.proof-cases.v96"
GLOBAL_SCHEMA = "tetra.v1.roadmap.proof-case-manifest.v96"
OUTPUT_ORDER = (
    "docs/contracts/release/v1-roadmap-task-graph.v96.json",
    "docs/contracts/release/v1-roadmap-task-io.v96.json",
    "docs/contracts/release/v1-external-capabilities.v95.json",
    "docs/contracts/release/v1-roadmap-evidence-contracts.v95.json",
    "docs/contracts/release/v1-roadmap-proof-modules.v96.json",
    "docs/contracts/release/v1-roadmap-proof-cases.v96.json",
    "docs/contracts/release/v1-roadmap-invalidation-dag.v98.json",
    "docs/contracts/release/v1-roadmap-coverage.v96.json",
    "docs/contracts/release/v1-roadmap-local-output-catalog.v95.json",
    "docs/contracts/release/v1-roadmap-authority-registry.v96.json",
    "docs/contracts/release/v1-roadmap-output-content-registry.v95.json",
    "docs/contracts/release/v1-roadmap-generation-closure.v94.json",
    (
        "docs/plans/2026-08-22-tetra-v1-product-orchestration-v96-v1-045-"
        "memory-numerical-closure-evidence-pipeline-successor.md"
    ),
    "docs/contracts/release/v1-roadmap-proof-cases-v1-023i.v96.json",
    "docs/contracts/release/v1-authority-manifest.v96.json",
)
ACTIVE_POINTER = OUTPUT_ORDER[-1]
GLOBAL_PROOF_CASES_PATH = OUTPUT_ORDER[5]
SCOPED_PROOF_CASES_PATH = OUTPUT_ORDER[13]
SOURCE_PATHS = (
    V95_POINTER,
    "scripts/release/v1_0/product_orchestration_v95.py",
    "scripts/release/v1_0/validate-v1-roadmap-v95.py",
    V95_TEST_PATH,
    "scripts/release/v1_0/product_orchestration_v96.py",
    "scripts/release/v1_0/validate-v1-roadmap-v96.py",
    V96_TEST_PATH,
    CONTROLLER_PATH,
    "tools/cmd/perf-env-calibrate/main.go",
    "tools/cmd/measure-memory-closure-v2/main.go",
    "tools/cmd/validate-performance-campaign/main.go",
    "tools/cmd/validate-performance-campaign/campaignv1/contract.go",
    PROFILE_PATH,
    "docs/plans/2026-07-09-memory-closure-v2-design.md",
    "docs/plans/2026-07-09-memory-closure-v2-implementation-plan.md",
    SUCCESSOR_PATH,
)
JOURNAL = ".product-orchestration-v96-transaction.json"


def _load_v95_module():
    spec = importlib.util.spec_from_file_location(
        "tetra_product_orchestration_v95_for_v96", V95_MODULE_PATH
    )
    if spec is None or spec.loader is None:
        raise ValidationFailure("Product Orchestration V95 renderer is unavailable")
    module = importlib.util.module_from_spec(spec)
    spec.loader.exec_module(module)
    return module


_V95 = _load_v95_module()
_BASE = _V95._BASE
_PHASE_PROJECTION = _V95._PHASE_PROJECTION
_PATH_REPLACEMENTS = dict(zip(_V95.OUTPUT_ORDER, OUTPUT_ORDER, strict=True))
_V95_GENERATION_CACHE: dict[str, Any] | None = None
_V95_GENERATION_ROOT: Path | None = None
_V96_GENERATION_CACHE: dict[str, Any] | None = None
_V96_GENERATION_ROOT: Path | None = None


def _json_bytes(value: Any, *, canonical: bool = False) -> bytes:
    return _V95._json_bytes(value, canonical=canonical)


def _load(root: Path, relative: str) -> dict[str, Any]:
    return _V95._load(root, relative)


def validate_v95_snapshot(root: Path) -> None:
    global _V95_GENERATION_CACHE, _V95_GENERATION_ROOT
    root = root.resolve(strict=True)
    digest = hashlib.sha256((root / V95_POINTER).read_bytes()).hexdigest()
    if digest != V95_POINTER_SHA256:
        raise ValidationFailure("immutable Product V95 predecessor drift")
    if _V95_GENERATION_CACHE is not None and _V95_GENERATION_ROOT == root:
        return
    generation = _V95.load_generation(root)
    _V95.validate_generation(root, generation)
    _V95_GENERATION_CACHE = generation
    _V95_GENERATION_ROOT = root


def load_v95_generation(root: Path) -> dict[str, Any]:
    validate_v95_snapshot(root)
    if _V95_GENERATION_CACHE is None:
        raise ValidationFailure("validated Product V95 predecessor is absent")
    return copy.deepcopy(_V95_GENERATION_CACHE)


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
        ("product-orchestration-v95", "product-orchestration-v96"),
        ("tetra.v1.roadmap.task-graph.v95", "tetra.v1.roadmap.task-graph.v96"),
        ("tetra.v1.roadmap.task-io.v95", "tetra.v1.roadmap.task-io.v96"),
        ("tetra.v1.external-capabilities.v94", "tetra.v1.external-capabilities.v95"),
        (
            "tetra.v1.roadmap.evidence-contracts.v94",
            "tetra.v1.roadmap.evidence-contracts.v95",
        ),
        (
            "tetra.v1.roadmap.proof-registry.v95",
            "tetra.v1.roadmap.proof-registry.v96",
        ),
        (
            "tetra.v1.roadmap.proof-case-manifest.v95",
            "tetra.v1.roadmap.proof-case-manifest.v96",
        ),
        ("tetra.v1.roadmap.proof-cases.v95", SCOPED_SCHEMA),
        ("tetra.v1.invalidation-graph.v97", "tetra.v1.invalidation-graph.v98"),
        ("tetra.v1.roadmap.coverage.v95", "tetra.v1.roadmap.coverage.v96"),
        (
            "tetra.v1.roadmap.local-output-contract-catalog.v94",
            "tetra.v1.roadmap.local-output-contract-catalog.v95",
        ),
        (
            "tetra.v1.roadmap-authority-registry.v95",
            "tetra.v1.roadmap-authority-registry.v96",
        ),
        (
            "tetra.v1.roadmap.output-content-registry.v94",
            "tetra.v1.roadmap.output-content-registry.v95",
        ),
        (
            "tetra.v1.roadmap.generation-closure.v93",
            "tetra.v1.roadmap.generation-closure.v94",
        ),
        ("tetra.v1.authority-manifest.v95", "tetra.v1.authority-manifest.v96"),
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
    return _V95.authority_read_path(locator)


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
    return _V95._descendants(nodes, edges, order, source)


def validate_numerical_pipeline_successor(
    root: Path, payload: str | None = None
) -> None:
    controller = (root / CONTROLLER_PATH).read_text(encoding="utf-8")
    if (
        'path.AvailabilityPhase != "implementation"' not in controller
        or "lacks a task-owned writable path" not in controller
    ):
        raise ValidationFailure("V95 product-output controller rule drifted")
    predecessor = load_v95_generation(root)
    task = _io_task(predecessor["task_io"])
    commands = {row["id"]: row for row in task["commands"]}
    paths = {row["locator"]: row for row in task["paths"]}
    edges = {
        row["locator"]: row["producer_command_id"]
        for row in task["command_output_edges"]
    }
    catalog = {
        row["locator"]: row
        for row in predecessor["local_output_catalog"]["rows"]
        if row["task_id"] == TASK_ID
    }
    report = paths.get(NUMERICAL_REPORT)
    report_catalog = catalog.get(NUMERICAL_REPORT)
    if (
        report is None
        or report.get("availability_phase") != "evidence"
        or report.get("consumption_phase") != "evidence"
        or report.get("access") != "write"
        or report.get("output_owner") != TASK_ID
        or edges.get(NUMERICAL_REPORT) != IMPLEMENTATION_PRODUCER_ID
        or report_catalog is None
        or report_catalog.get("availability_phase") != "evidence"
    ):
        raise ValidationFailure("V95 V1-045 output-edge contradiction is absent")
    stale_argv = {
        CALIBRATION_COMMAND_ID: [
            "go", "run", "-buildvcs=false", "./tools/cmd/perf-env-calibrate",
            "--profile", PROFILE_PATH,
            "--out", "${TETRA_REPORT}/calibration",
        ],
        MEASUREMENT_COMMAND_ID: [
            "go", "run", "-buildvcs=false",
            "./tools/cmd/measure-memory-closure-v2",
            "--profile", PROFILE_PATH,
            "--out", "${TETRA_REPORT}/memory",
        ],
        VALIDATION_COMMAND_ID: [
            "go", "run", "-buildvcs=false",
            "./tools/cmd/validate-performance-campaign",
            "--report-dir", "${TETRA_REPORT}",
        ],
        INTEGRATION_COMMAND_ID: [
            "go", "test", "-buildvcs=false", "./compiler/...",
            "-run", "Kernel.*Memory|Memory.*Parallel", "-count=1",
        ],
    }
    if any(commands[key]["argv"] != value for key, value in stale_argv.items()):
        raise ValidationFailure("V95 V1-045 stale command defect is absent")
    source_requirements = {
        "tools/cmd/perf-env-calibrate/main.go": (
            'phase := flag.String("phase"',
            "required: --phase pre|post --out FILE",
        ),
        "tools/cmd/measure-memory-closure-v2/main.go": (
            'planPath := flag.String("plan"',
            'rawDir := flag.String("raw-dir"',
            "required: --plan FILE --raw-dir DIR --out FILE",
        ),
        "tools/cmd/validate-performance-campaign/main.go": (
            'campaignPath := flag.String("campaign"',
            "use exactly one of --campaign FILE or --fixture memory-red",
        ),
    }
    for locator, required in source_requirements.items():
        source = (root / locator).read_text(encoding="utf-8")
        if any(token not in source for token in required):
            raise ValidationFailure(f"current performance CLI drifted: {locator}")
    text = (
        (root / SUCCESSOR_PATH).read_text(encoding="utf-8")
        if payload is None
        else payload
    )
    begin = (
        "<!-- BEGIN MEMORY_NUMERICAL_CLOSURE_EVIDENCE_PIPELINE_SUCCESSOR_V1 -->\n"
        "```text\n"
    )
    end = (
        "```\n<!-- END MEMORY_NUMERICAL_CLOSURE_EVIDENCE_PIPELINE_SUCCESSOR_V1 -->"
    )
    if text == NORMATIVE_PROJECTION:
        projection = text
    elif text.count(begin) == 1 and text.count(end) == 1:
        projection = text.split(begin, 1)[1].split(end, 1)[0]
    else:
        raise ValidationFailure("V96 numerical-pipeline projection is absent")
    if projection != NORMATIVE_PROJECTION:
        raise ValidationFailure("V96 numerical-pipeline projection drifted")


def write_contract_sources(root: Path) -> dict[str, Any]:
    validate_numerical_pipeline_successor(root)
    return {"mode": "write-contracts", "status": "current", "written": []}


def _repair_numerical_evidence_pipeline(generation: dict[str, Any]) -> None:
    graph = _graph_task(generation["task_graph"])
    detail = graph["authored_task_detail"]
    detail["focused"] = copy.deepcopy(FOCUSED_DETAIL)
    detail["integration"] = copy.deepcopy(INTEGRATION_DETAIL)
    calibrator_file = "G:tools/cmd/perf-env-calibrate"
    if calibrator_file not in detail["files"]:
        detail["files"].insert(1, calibrator_file)

    environment_bindings = generation["task_io"]["environment_bindings"]
    if "TETRA_MEMORY_MEASUREMENT_PLAN" in environment_bindings:
        raise ValidationFailure("V95 already binds the V96 measurement plan")
    environment_bindings["TETRA_MEMORY_MEASUREMENT_PLAN"] = {
        "empty_allowed": False,
        "required": True,
        "source": "typed-task-parameter",
        "type": "absolute-path",
    }
    task = _io_task(generation["task_io"])
    commands = {row["id"]: row for row in task["commands"]}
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
    report = paths.get(NUMERICAL_REPORT)
    report_catalog = catalog.get(NUMERICAL_REPORT)
    if (
        report is None
        or report.get("availability_phase") != "evidence"
        or report.get("consumption_phase") != "evidence"
        or report.get("access") != "write"
        or report.get("output_owner") != TASK_ID
        or edges.get(NUMERICAL_REPORT) != IMPLEMENTATION_PRODUCER_ID
        or report_catalog is None
        or report_catalog.get("availability_phase") != "evidence"
    ):
        raise ValidationFailure("V95 V1-045 output-edge contradiction is absent")
    envelope = paths.get(ENVELOPE_REPORT)
    envelope_catalog = catalog.get(ENVELOPE_REPORT)
    if (
        envelope is None
        or envelope.get("availability_phase") != "evidence"
        or envelope.get("consumption_phase") != "evidence"
        or envelope.get("access") != "write"
        or envelope.get("output_owner") != TASK_ID
        or edges.get(ENVELOPE_REPORT) != ENVELOPE_PRODUCER_ID
        or envelope_catalog is None
        or envelope_catalog.get("availability_phase") != "evidence"
    ):
        raise ValidationFailure("V95 V1-045 envelope boundary drifted")
    commands[CALIBRATION_COMMAND_ID]["argv"] = copy.deepcopy(CALIBRATION_ARGV)
    commands[CALIBRATION_COMMAND_ID]["environment_refs"] = [
        "TETRA_RAW_EVIDENCE"
    ]
    commands[MEASUREMENT_COMMAND_ID]["argv"] = copy.deepcopy(MEASUREMENT_ARGV)
    commands[MEASUREMENT_COMMAND_ID]["environment_refs"] = [
        "TETRA_MEMORY_MEASUREMENT_PLAN",
        "TETRA_RAW_EVIDENCE",
    ]
    commands[VALIDATION_COMMAND_ID]["argv"] = copy.deepcopy(VALIDATION_ARGV)
    commands[VALIDATION_COMMAND_ID]["environment_refs"] = [
        "TETRA_RAW_EVIDENCE"
    ]
    commands[INTEGRATION_COMMAND_ID]["argv"] = copy.deepcopy(INTEGRATION_ARGV)
    edge = next(
        row for row in task["command_output_edges"]
        if row["locator"] == NUMERICAL_REPORT
    )
    edge["producer_command_id"] = VALIDATION_COMMAND_ID
    for row in NEGATIVE_ROWS:
        if row in task["negative_tests"]:
            raise ValidationFailure("V95 already contains a V96 negative row")
        task["negative_tests"].append(row)

    proof = _proof_contract(generation["proof_modules"])
    numerical_claim = next(
        row for row in proof["done_claims"]
        if row["output_locator_ids"] == [NUMERICAL_REPORT]
    )
    numerical_claim["producer_command_ids"] = [VALIDATION_COMMAND_ID]
    numerical_claim["predicate_parameters"]["producer_command_id"] = (
        VALIDATION_COMMAND_ID
    )
    aggregate = next(
        row for row in proof["done_claims"]
        if row["claim_kind"] == "TASK_AGGREGATE"
    )
    aggregate["producer_command_ids"] = sorted([
        ENVELOPE_PRODUCER_ID,
        VALIDATION_COMMAND_ID,
    ])

    evidence = _evidence_contract(generation["evidence"])
    requirement = next(
        row for row in evidence["task_specific_requirements"]
        if row["claim_id"] == numerical_claim["claim_id"]
    )
    requirement["ordered_command_ids"] = [VALIDATION_COMMAND_ID]
    requirement["pass_predicate"]["predicate_parameters"][
        "producer_command_id"
    ] = VALIDATION_COMMAND_ID
    aggregate_requirement = next(
        row for row in evidence["task_specific_requirements"]
        if row["claim_id"] == "TASK.V1-045.DONE"
    )
    aggregate_requirement["ordered_command_ids"] = sorted([
        ENVELOPE_PRODUCER_ID,
        VALIDATION_COMMAND_ID,
    ])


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
        "generation": "product-orchestration-v96",
        "task_case_manifests": [copy.deepcopy(manifest)],
    }


def _build_generation_uncached(root: Path) -> dict[str, Any]:
    predecessor = load_v95_generation(root)
    generation = _replace(copy.deepcopy(predecessor))
    generation["generation"] = "product-orchestration-v96"
    schemas = {
        "task_graph": "tetra.v1.roadmap.task-graph.v96",
        "task_io": "tetra.v1.roadmap.task-io.v96",
        "capabilities": "tetra.v1.external-capabilities.v95",
        "evidence": "tetra.v1.roadmap.evidence-contracts.v95",
        "proof_modules": "tetra.v1.roadmap.proof-registry.v96",
        "proof_cases": GLOBAL_SCHEMA,
        "coverage": "tetra.v1.roadmap.coverage.v96",
        "local_output_catalog": (
            "tetra.v1.roadmap.local-output-contract-catalog.v95"
        ),
    }
    for key, schema in schemas.items():
        generation[key].update({
            "schema": schema,
            "generation": "product-orchestration-v96",
        })
    _repair_numerical_evidence_pipeline(generation)
    selector_repair = _BASE._refresh_selector_identities(generation["proof_cases"])
    if (
        selector_repair["before"]["case_count"] <= 0
        or selector_repair["after"]["case_count"] != 0
        or selector_repair["changed_case_count"]
        != selector_repair["before"]["case_count"]
    ):
        raise ValidationFailure("V96 versioned selector refresh is incomplete")
    _BASE._recompute_proof_closure(generation)
    generation["scoped_proof_cases"] = _proof_cases_for_v1_023i(generation)

    nodes, edges, order = _PHASE_PROJECTION(generation["task_graph"])
    invalidated = _descendants(nodes, edges, order, SOURCE_PHASE)
    generation["invalidation"] = {
        "schema": "tetra.v1.invalidation-graph.v98",
        "generation": "product-orchestration-v96",
        "phase_nodes": nodes,
        "phase_edges": edges,
        "phase_topological_order": order,
        "phase_node_count": len(nodes),
        "phase_edge_count": len(edges),
        "phase_cycle_count": 0,
        "authority_successor_invalidation": {
            "successor_id": (
                "MEMORY_NUMERICAL_CLOSURE_EVIDENCE_PIPELINE_SUCCESSOR_V1"
            ),
            "owner_task_id": "V1-100",
            "source_phase_id": SOURCE_PHASE,
            "next_ready_phase_id": NEXT_READY_PHASE,
            "reason": "V1_045_NUMERICAL_EVIDENCE_PIPELINE_CONTRADICTION",
            "observed_failure_codes": [
                "V1_045_EVIDENCE_OUTPUT_BOUND_TO_IMPLEMENTATION",
                "PRODUCT_CONTROLLER_REJECTED_BEFORE_STAGING",
                "V1_045_CALIBRATION_PHASE_ARGUMENT_MISSING",
                "V1_045_MEASUREMENT_PLAN_AND_RAW_DIR_MISSING",
                "V1_045_VALIDATOR_REPORT_DIR_ARGUMENT_UNSUPPORTED",
                "V1_045_INTEGRATION_SELECTOR_MATCHES_ZERO_INTENDED_TESTS",
            ],
            "mismatched_task_ids": [TASK_ID],
            "mismatched_command_ids": [
                IMPLEMENTATION_PRODUCER_ID,
                CALIBRATION_COMMAND_ID,
                MEASUREMENT_COMMAND_ID,
                VALIDATION_COMMAND_ID,
                INTEGRATION_COMMAND_ID,
            ],
            "mismatched_output_locators": [NUMERICAL_REPORT],
            "decision_successor_path": SUCCESSOR_PATH,
            "predecessor_source_commit": V95_SOURCE_COMMIT,
            "implementation_producer_change": "NONE",
            "output_owner_change": "NONE",
            "evidence_report_phase_change": "NONE",
            "added_input_locators": [],
            "added_output_locators": [],
            "added_environment_bindings": [
                "TETRA_MEMORY_MEASUREMENT_PLAN"
            ],
            "focused_command_change": (
                "STALE_V95_TO_CURRENT_V1_026_CLI_AND_EXACT_PACKAGES"
            ),
            "repaired_authority_locators": list(OUTPUT_ORDER),
            "repaired_contract_fields": [
                "v1_045_numerical_report_command_output_edge",
                "v1_045_calibration_command_argv",
                "v1_045_measurement_command_argv",
                "v1_045_validation_command_argv",
                "v1_045_integration_command_argv",
                "v1_045_measurement_plan_environment_binding",
                "v1_045_output_proof_producer_binding",
                "v1_045_output_evidence_producer_binding",
                "v1_045_numerical_pipeline_negative_contract",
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


def _build_generation(root: Path) -> dict[str, Any]:
    global _V96_GENERATION_CACHE, _V96_GENERATION_ROOT
    root = root.resolve(strict=True)
    if _V96_GENERATION_CACHE is None or _V96_GENERATION_ROOT != root:
        _V96_GENERATION_CACHE = _build_generation_uncached(root)
        _V96_GENERATION_ROOT = root
    return copy.deepcopy(_V96_GENERATION_CACHE)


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
            "V96 selector identity mismatch: " + ", ".join(selector_issues[:8])
        )
    mismatches = _BASE._proof_ref_mismatches(generation)
    if mismatches:
        raise ValidationFailure(
            "V96 proof-reference closure mismatch: "
            + ", ".join(sorted(set(mismatches)))
        )
    recomputed = copy.deepcopy(generation)
    _BASE._recompute_proof_closure(recomputed)
    for key in ("proof_modules", "proof_cases", "task_io", "evidence"):
        if recomputed[key] != generation[key]:
            raise ValidationFailure(f"V96 {key} digest closure drifted")
    predecessor = load_v95_generation(root)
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
        if len(manifest["cases"]) != expected:
            raise ValidationFailure(f"V96 {task_id} proof-case cardinality drifted")
    if (
        generation["proof_cases"]["expanded_case_count"]
        != predecessor["proof_cases"]["expanded_case_count"]
    ):
        raise ValidationFailure("V96 global proof-case cardinality drifted")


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
        raise ValidationFailure("WK-EXE-02 V96 product runner ownership drifted")
    for task in generation["task_io"]["tasks"]:
        mutation = next(
            row for row in task["commands"] if row["class"] == "mutation_runner"
        )
        if mutation["argv"] != _mutation_argv(task["task_id"]):
            raise ValidationFailure(f"{task['task_id']} V96 mutation authority is stale")
        paths = {row["locator"]: row for row in task["paths"]}
        if _BASE.STALE_CORPUS_PATH in paths or not _BASE.EXECUTOR_PATHS.issubset(paths):
            raise ValidationFailure(
                f"{task['task_id']} V96 product runner owner path drifted"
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
        or scoped.get("generation") != "product-orchestration-v96"
        or scoped.get("product_task_count") != 1
        or scoped.get("bootstrap_task_count") != 0
        or scoped.get("unified_task_count") != 1
        or scoped.get("expanded_case_count") != len(expected["cases"])
        or scoped.get("task_case_manifests") != [expected]
    ):
        raise ValidationFailure("V96 scoped V1-023I registry drifted")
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
            raise ValidationFailure(f"V96 proof input binding drifted: {locator}")
    command = next(
        row for row in task["commands"]
        if row["id"] == "V1-023I.domain_validator.0"
    )
    if command["argv"][command["argv"].index("--proof-cases") + 1] != SCOPED_PROOF_CASES_PATH:
        raise ValidationFailure("V96 V1-023I command lost scoped registry")


def _validate_numerical_pipeline_contract(
    root: Path, generation: dict[str, Any]
) -> None:
    validate_numerical_pipeline_successor(root)
    predecessor = _replace(copy.deepcopy(load_v95_generation(root)))
    expected = copy.deepcopy(predecessor)
    _repair_numerical_evidence_pipeline(expected)
    current_graph = {
        row["id"]: row for row in generation["task_graph"]["tasks"]
    }
    old_graph = {row["id"]: row for row in predecessor["task_graph"]["tasks"]}
    current_io = {
        row["task_id"]: row for row in generation["task_io"]["tasks"]
    }
    def without_proof_ref(row: dict[str, Any]) -> dict[str, Any]:
        value = copy.deepcopy(row)
        value.pop("proof_contract_ref", None)
        return value

    if {
        key: value for key, value in current_graph.items() if key != TASK_ID
    } != {
        key: value for key, value in old_graph.items() if key != TASK_ID
    }:
        raise ValidationFailure("V96 changed graph authority outside V1-045")
    expected_graph = {
        row["id"]: row for row in expected["task_graph"]["tasks"]
    }
    if current_graph[TASK_ID] != expected_graph[TASK_ID]:
        raise ValidationFailure("V96 V1-045 graph delta is not exact")
    if (
        {
            key: without_proof_ref(value)
            for key, value in current_io.items()
        }
        != {
            key: without_proof_ref(value)
            for key, value in {
                row["task_id"]: row
                for row in expected["task_io"]["tasks"]
            }.items()
        }
    ):
        raise ValidationFailure("V96 V1-045 task-I/O delta is not exact")
    if (
        generation["task_io"]["environment_bindings"]
        != expected["task_io"]["environment_bindings"]
    ):
        raise ValidationFailure("V96 environment-binding delta is not exact")
    task = current_io[TASK_ID]
    if generation["local_output_catalog"] != predecessor["local_output_catalog"]:
        raise ValidationFailure("V96 local-output catalog delta is not exact")

    commands = {row["id"]: row for row in task["commands"]}
    paths = {row["locator"]: row for row in task["paths"]}
    edges = {
        row["locator"]: row["producer_command_id"]
        for row in task["command_output_edges"]
    }
    if (
        paths[NUMERICAL_REPORT]["availability_phase"] != "evidence"
        or paths[NUMERICAL_REPORT]["consumption_phase"] != "evidence"
        or paths[NUMERICAL_REPORT]["output_owner"] != TASK_ID
        or edges.get(NUMERICAL_REPORT) != VALIDATION_COMMAND_ID
        or paths[ENVELOPE_REPORT]["availability_phase"] != "evidence"
        or paths[ENVELOPE_REPORT]["consumption_phase"] != "evidence"
        or edges.get(ENVELOPE_REPORT) != ENVELOPE_PRODUCER_ID
        or commands[CALIBRATION_COMMAND_ID]["argv"] != CALIBRATION_ARGV
        or commands[CALIBRATION_COMMAND_ID]["environment_refs"]
        != ["TETRA_RAW_EVIDENCE"]
        or commands[MEASUREMENT_COMMAND_ID]["argv"] != MEASUREMENT_ARGV
        or commands[MEASUREMENT_COMMAND_ID]["environment_refs"]
        != ["TETRA_MEMORY_MEASUREMENT_PLAN", "TETRA_RAW_EVIDENCE"]
        or commands[VALIDATION_COMMAND_ID]["argv"] != VALIDATION_ARGV
        or commands[VALIDATION_COMMAND_ID]["environment_refs"]
        != ["TETRA_RAW_EVIDENCE"]
        or commands[INTEGRATION_COMMAND_ID]["argv"] != INTEGRATION_ARGV
        or any(
            row["producer_command_id"] == IMPLEMENTATION_PRODUCER_ID
            for row in task["command_output_edges"]
        )
        or any(task["negative_tests"].count(row) != 1 for row in NEGATIVE_ROWS)
    ):
        raise ValidationFailure("V96 V1-045 executable pipeline drifted")

    proof = _proof_contract(generation["proof_modules"])
    numerical_claim = next(
        row for row in proof["done_claims"]
        if row["output_locator_ids"] == [NUMERICAL_REPORT]
    )
    aggregate = next(
        row for row in proof["done_claims"]
        if row["claim_kind"] == "TASK_AGGREGATE"
    )
    evidence = _evidence_contract(generation["evidence"])
    requirement = next(
        row for row in evidence["task_specific_requirements"]
        if row["claim_id"] == numerical_claim["claim_id"]
    )
    aggregate_requirement = next(
        row for row in evidence["task_specific_requirements"]
        if row["claim_id"] == "TASK.V1-045.DONE"
    )
    expected_producers = sorted([
        ENVELOPE_PRODUCER_ID,
        VALIDATION_COMMAND_ID,
    ])
    if (
        numerical_claim["producer_command_ids"] != [VALIDATION_COMMAND_ID]
        or numerical_claim["predicate_parameters"]["producer_command_id"]
        != VALIDATION_COMMAND_ID
        or aggregate["producer_command_ids"] != expected_producers
        or requirement["ordered_command_ids"] != [VALIDATION_COMMAND_ID]
        or requirement["pass_predicate"]["predicate_parameters"][
            "producer_command_id"
        ]
        != VALIDATION_COMMAND_ID
        or aggregate_requirement["ordered_command_ids"] != expected_producers
    ):
        raise ValidationFailure("V96 V1-045 proof/evidence producer drifted")


def _validate_invalidation(generation: dict[str, Any]) -> None:
    nodes, edges, order = _PHASE_PROJECTION(generation["task_graph"])
    descendants = _descendants(nodes, edges, order, SOURCE_PHASE)
    invalidation = generation["invalidation"]
    successor = invalidation.get("authority_successor_invalidation", {})
    if (
        invalidation.get("schema") != "tetra.v1.invalidation-graph.v98"
        or invalidation.get("generation") != "product-orchestration-v96"
        or invalidation.get("phase_nodes") != nodes
        or invalidation.get("phase_edges") != edges
        or invalidation.get("phase_topological_order") != order
        or invalidation.get("phase_node_count") != len(nodes)
        or invalidation.get("phase_edge_count") != len(edges)
        or invalidation.get("phase_cycle_count") != 0
        or successor.get("successor_id")
        != "MEMORY_NUMERICAL_CLOSURE_EVIDENCE_PIPELINE_SUCCESSOR_V1"
        or successor.get("owner_task_id") != "V1-100"
        or successor.get("source_phase_id") != SOURCE_PHASE
        or successor.get("next_ready_phase_id") != NEXT_READY_PHASE
        or successor.get("reason")
        != "V1_045_NUMERICAL_EVIDENCE_PIPELINE_CONTRADICTION"
        or successor.get("observed_failure_codes")
        != [
            "V1_045_EVIDENCE_OUTPUT_BOUND_TO_IMPLEMENTATION",
            "PRODUCT_CONTROLLER_REJECTED_BEFORE_STAGING",
            "V1_045_CALIBRATION_PHASE_ARGUMENT_MISSING",
            "V1_045_MEASUREMENT_PLAN_AND_RAW_DIR_MISSING",
            "V1_045_VALIDATOR_REPORT_DIR_ARGUMENT_UNSUPPORTED",
            "V1_045_INTEGRATION_SELECTOR_MATCHES_ZERO_INTENDED_TESTS",
        ]
        or successor.get("mismatched_task_ids") != [TASK_ID]
        or successor.get("mismatched_command_ids")
        != [
            IMPLEMENTATION_PRODUCER_ID,
            CALIBRATION_COMMAND_ID,
            MEASUREMENT_COMMAND_ID,
            VALIDATION_COMMAND_ID,
            INTEGRATION_COMMAND_ID,
        ]
        or successor.get("mismatched_output_locators") != [NUMERICAL_REPORT]
        or successor.get("decision_successor_path") != SUCCESSOR_PATH
        or successor.get("predecessor_source_commit") != V95_SOURCE_COMMIT
        or successor.get("implementation_producer_change") != "NONE"
        or successor.get("output_owner_change") != "NONE"
        or successor.get("evidence_report_phase_change") != "NONE"
        or successor.get("added_input_locators") != []
        or successor.get("added_output_locators") != []
        or successor.get("added_environment_bindings")
        != ["TETRA_MEMORY_MEASUREMENT_PLAN"]
        or successor.get("focused_command_change")
        != "STALE_V95_TO_CURRENT_V1_026_CLI_AND_EXACT_PACKAGES"
        or successor.get("repaired_authority_locators") != list(OUTPUT_ORDER)
        or successor.get("repaired_contract_fields")
        != [
            "v1_045_numerical_report_command_output_edge",
            "v1_045_calibration_command_argv",
            "v1_045_measurement_command_argv",
            "v1_045_validation_command_argv",
            "v1_045_integration_command_argv",
            "v1_045_measurement_plan_environment_binding",
            "v1_045_output_proof_producer_binding",
            "v1_045_output_evidence_producer_binding",
            "v1_045_numerical_pipeline_negative_contract",
        ]
        or successor.get("invalidated_phase_ids") != descendants
        or successor.get("invalidated_phase_count") != len(descendants)
        or len(descendants) != 176
        or successor.get("prior_bootstrap_trust_reusable") is not True
        or successor.get("prior_product_implementation_reusable_outside_invalidation")
        is not True
        or successor.get("prior_product_evidence_reusable") is not False
    ):
        raise ValidationFailure("V96 successor invalidation closure mismatch")
    for retained in (
        "V1-044#implementation",
        "V1-062A#implementation",
        "V1-062R#implementation",
        "V1-076B#implementation",
        "V1-101#implementation",
    ):
        if retained in descendants:
            raise ValidationFailure(f"V96 invalidated retained phase {retained}")


def validate_generation(root: Path, generation: dict[str, Any]) -> None:
    digest = hashlib.sha256((root / V95_POINTER).read_bytes()).hexdigest()
    if digest != V95_POINTER_SHA256:
        raise ValidationFailure("immutable Product V95 predecessor drift")
    if generation.get("generation") != "product-orchestration-v96":
        raise ValidationFailure("V96 generation identity mismatch")
    schemas = {
        "task_graph": "tetra.v1.roadmap.task-graph.v96",
        "task_io": "tetra.v1.roadmap.task-io.v96",
        "capabilities": "tetra.v1.external-capabilities.v95",
        "evidence": "tetra.v1.roadmap.evidence-contracts.v95",
        "proof_modules": "tetra.v1.roadmap.proof-registry.v96",
        "proof_cases": GLOBAL_SCHEMA,
        "coverage": "tetra.v1.roadmap.coverage.v96",
        "local_output_catalog": (
            "tetra.v1.roadmap.local-output-contract-catalog.v95"
        ),
    }
    for key, schema in schemas.items():
        if generation[key].get("schema") != schema:
            raise ValidationFailure(f"V96 {key} schema mismatch")
        if generation[key].get("generation") != "product-orchestration-v96":
            raise ValidationFailure(f"V96 {key} generation mismatch")
    encoded = json.dumps(generation, ensure_ascii=False, sort_keys=True)
    stale = [
        old for old, new in _PATH_REPLACEMENTS.items()
        if old != new and old in encoded
    ]
    if stale:
        raise ValidationFailure(
            "stale V95 authority locator remains: " + ", ".join(stale)
        )
    _validate_numerical_pipeline_contract(root, generation)
    _validate_invalidation(generation)
    _validate_proof_closure(root, generation)
    _validate_runner_ownership(generation)
    _validate_scoped_registry(generation)
    if generation != _build_generation(root):
        raise ValidationFailure("V96 generation differs from the exact successor")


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
        "v1_045_expanded_proof_case_count": proof["expanded_case_count"],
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
        "# Tetra v1 Product Orchestration V96 V1-045 numerical evidence "
        "pipeline repair\n\n"
        "V96 preserves immutable V95 and all completed work outside the "
        "V1-045 descendant closure. It keeps both closure reports "
        "evidence-only. It binds the numerical report to the validator, adds "
        "the immutable measurement-plan parameter, updates each performance "
        "CLI invocation, and replaces the zero-test integration selector with "
        "the exact affected packages.\n"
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
        "schema": "tetra.v1.roadmap-authority-registry.v96",
        "generation": "product-orchestration-v96",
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
        "schema": "tetra.v1.roadmap.output-content-registry.v95",
        "generation": "product-orchestration-v96",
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
        "schema": "tetra.v1.roadmap.generation-closure.v94",
        "generation": "product-orchestration-v96",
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
        b"tetra-product-orchestration-v96\0"
        + b"".join(
            bytes.fromhex(row["sha256"])
            for row in [*content_rows, *source_rows]
        )
    ).hexdigest()
    values[ACTIVE_POINTER] = _json_bytes({
        "schema": "tetra.v1.authority-manifest.v96",
        "manifest_version": 96,
        "generation": "product-orchestration-v96",
        "active": True,
        "predecessor": {
            "path": V95_POINTER,
            "sha256": V95_POINTER_SHA256,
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
        raise ValidationFailure("partial or reordered V96 generation")
    manifest = json.loads(outputs[ACTIVE_POINTER])
    for path, row in zip(OUTPUT_ORDER[:-1], manifest["content_rows"], strict=True):
        if row != {
            "path": path,
            "bytes_u64": str(len(outputs[path])),
            "sha256": hashlib.sha256(outputs[path]).hexdigest(),
        }:
            raise ValidationFailure(f"mixed or stale V96 member: {path}")
    for path, row in zip(SOURCE_PATHS, manifest["source_rows"], strict=True):
        payload = (root / path).read_bytes()
        if row != {
            "path": path,
            "bytes_u64": str(len(payload)),
            "sha256": hashlib.sha256(payload).hexdigest(),
        }:
            raise ValidationFailure(f"V96 renderer source binding drift: {path}")
    if outputs[ACTIVE_POINTER] != _json_bytes(manifest, canonical=True):
        raise ValidationFailure("V96 active manifest is not canonical JSON")


def _matches_output(path: Path, expected: bytes) -> bool:
    return _V95._matches_output(path, expected)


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
                "authoritative V96 successor differs: " + ", ".join(stale)
            )
        del outputs
        gc.collect()
        generation = load_generation(root)
        validate_generation(root, generation)
        readiness_report(root, generation)
        return {"mode": "check", "status": "current", "output_count": output_count}

    journal = root / JOURNAL
    if journal.exists():
        raise ValidationFailure("pending V96 transaction requires manual audit")
    stage = Path(tempfile.mkdtemp(prefix=".product-orchestration-v96-stage-", dir=root))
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
                "published V96 member differs: " + ", ".join(stale)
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
        description="Product Orchestration V96 V1-045 numerical pipeline renderer"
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
        print(f"product-orchestration-v96: {error}", file=os.sys.stderr)
        return 1
    print(json.dumps(result, sort_keys=True))
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
