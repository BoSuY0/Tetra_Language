#!/usr/bin/env python3
"""Publish V29 with the active WK-EXE-06 V4 trust-chain contract."""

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
    """The V29 successor is partial, stale, or authority-incompatible."""


ROOT = Path(__file__).resolve().parents[3]
V28_MODULE_PATH = ROOT / "scripts/release/v1_0/product_orchestration_v28.py"
V28_POINTER = "docs/contracts/release/v1-authority-manifest.v28.json"
V28_POINTER_SHA256 = (
    "588177d82330f6e48a889a60ff7fb02235e349f274769214fca10e5173bb8c27"
)

LEGACY_BUNDLE = (
    ".workflow/tetra-v1-roadmap-ultra-rearchitecture/execution-kernel/"
    "bootstrap-trust-bundle.v1.json"
)
LEGACY_RECEIPT = (
    ".workflow/tetra-v1-roadmap-ultra-rearchitecture/execution-kernel/"
    "wk-exe-06-freeze-receipt.v1.json"
)
TRUST_INPUTS = (
    ".workflow/tetra-v1-roadmap-ultra-rearchitecture/execution-kernel/"
    "bootstrap-trust-inputs.v1.json"
)
TRUST_BUNDLE = (
    ".workflow/tetra-v1-roadmap-ultra-rearchitecture/execution-kernel/"
    "bootstrap-trust-bundle.v2.json"
)
FREEZE_RECEIPT = (
    ".workflow/tetra-v1-roadmap-ultra-rearchitecture/execution-kernel/"
    "wk-exe-06-freeze-receipt.v2.json"
)
SOURCE_LEDGER = (
    ".workflow/tetra-v1-roadmap-ultra-rearchitecture/execution-kernel/"
    "source-digest-ledger.v1.json"
)
CAPSULE_MANIFEST = (
    ".workflow/tetra-v1-roadmap-ultra-rearchitecture/execution-kernel/"
    "tool-capsule.v1.json"
)
VERIFICATION_REPORT = (
    ".workflow/tetra-v1-roadmap-ultra-rearchitecture/execution-kernel/"
    "verification-report.v1.json"
)
CAPSULE_TREE = "tools/roadmapexec/capsule"
FREEZE_SOURCE = "tools/internal/v1roadmapexec/freeze"
KERNEL_V4_SCHEMA = "docs/contracts/release/v1-roadmap-execution-kernel.v4.schema.json"
KERNEL_V4_SHA256 = (
    "a16dd5162e7907398631f69c7afff6869d46c80aa1335b41f8de3dcd1355086c"
)


def _load_v28_module():
    spec = importlib.util.spec_from_file_location(
        "tetra_product_orchestration_v28", V28_MODULE_PATH
    )
    if spec is None or spec.loader is None:
        raise ValidationFailure("Product Orchestration V28 renderer is unavailable")
    module = importlib.util.module_from_spec(spec)
    spec.loader.exec_module(module)
    return module


_V28 = _load_v28_module()
_PHASE_PROJECTION = _V28._PHASE_PROJECTION
_DIGESTS = _V28._DIGESTS

OUTPUT_ORDER = (
    "docs/contracts/release/v1-roadmap-task-graph.v29.json",
    "docs/contracts/release/v1-roadmap-task-io.v29.json",
    "docs/contracts/release/v1-external-capabilities.v28.json",
    "docs/contracts/release/v1-roadmap-evidence-contracts.v28.json",
    "docs/contracts/release/v1-roadmap-proof-modules.v29.json",
    "docs/contracts/release/v1-roadmap-proof-cases.v29.json",
    "docs/contracts/release/v1-roadmap-invalidation-dag.v29.json",
    "docs/contracts/release/v1-roadmap-coverage.v29.json",
    "docs/contracts/release/v1-roadmap-local-output-catalog.v28.json",
    "docs/contracts/release/v1-roadmap-authority-registry.v28.json",
    "docs/contracts/release/v1-roadmap-output-content-registry.v28.json",
    "docs/contracts/release/v1-roadmap-generation-closure.v27.json",
    "docs/plans/2026-08-09-tetra-v1-product-orchestration-v29-wk06-v4.md",
    "docs/contracts/release/v1-authority-manifest.v29.json",
)
ACTIVE_POINTER = OUTPUT_ORDER[-1]
SOURCE_PATHS = (
    V28_POINTER,
    "scripts/release/v1_0/product_orchestration_v28.py",
    "scripts/release/v1_0/validate-v1-roadmap-v28.py",
    "tools/scriptstest/release_v10/product_orchestration_v28_bootstrap_replay_test.py",
    "scripts/release/v1_0/product_orchestration_v29.py",
    "scripts/release/v1_0/validate-v1-roadmap-v29.py",
    "tools/scriptstest/release_v10/product_orchestration_v29_wk06_authority_test.py",
    "docs/plans/2026-07-22-wk-exe-06-trust-bundle-v4-successor-design.md",
    KERNEL_V4_SCHEMA,
    "tools/cmd/v1-roadmap-exec/main.go",
    "tools/internal/v1roadmapexec/controller/capture.go",
    "tools/internal/v1roadmapexec/controller/capture_test.go",
    "tools/internal/v1roadmapexec/capture/main.go",
    "tools/internal/v1roadmapexec/freeze/coordinator.go",
    "tools/internal/v1roadmapexec/freeze/freeze.go",
    "tools/internal/v1roadmapexec/freeze/release.go",
)
JOURNAL = ".product-orchestration-v29-transaction.json"
_PATH_REPLACEMENTS = dict(zip(_V28.OUTPUT_ORDER, OUTPUT_ORDER, strict=True))


def _json_bytes(value: Any, *, canonical: bool = False) -> bytes:
    return _V28._json_bytes(value, canonical=canonical)


def _canonical_bytes(value: Any) -> bytes:
    return json.dumps(
        value, ensure_ascii=False, sort_keys=True, separators=(",", ":")
    ).encode("utf-8")


def _load(root: Path, relative: str) -> dict[str, Any]:
    value = json.loads((root / relative).read_text(encoding="utf-8"))
    if not isinstance(value, dict):
        raise ValidationFailure(f"JSON root is not an object: {relative}")
    return value


def _replace(value: Any) -> Any:
    if isinstance(value, dict):
        return {key: _replace(item) for key, item in value.items()}
    if isinstance(value, list):
        return [_replace(item) for item in value]
    if not isinstance(value, str):
        return value
    for old, new in _PATH_REPLACEMENTS.items():
        value = value.replace(old, new)
    replacements = (
        ("product-orchestration-v28", "product-orchestration-v29"),
        ("tetra.v1.roadmap.task-graph.v28", "tetra.v1.roadmap.task-graph.v29"),
        ("tetra.v1.roadmap.task-io.v28", "tetra.v1.roadmap.task-io.v29"),
        ("tetra.v1.external-capabilities.v27", "tetra.v1.external-capabilities.v28"),
        ("tetra.v1.roadmap.evidence-contracts.v27", "tetra.v1.roadmap.evidence-contracts.v28"),
        ("tetra.v1.roadmap.proof-registry.v28", "tetra.v1.roadmap.proof-registry.v29"),
        ("tetra.v1.roadmap.proof-case-manifest.v28", "tetra.v1.roadmap.proof-case-manifest.v29"),
        ("tetra.v1.roadmap.coverage.v28", "tetra.v1.roadmap.coverage.v29"),
        ("tetra.v1.roadmap.local-output-contract-catalog.v27", "tetra.v1.roadmap.local-output-contract-catalog.v28"),
        (LEGACY_BUNDLE, TRUST_BUNDLE),
        (LEGACY_RECEIPT, FREEZE_RECEIPT),
        ("BootstrapTrustBundleV1+ExecutionGenerationV1", "BootstrapTrustBundleV2+BootstrapFreezeReceiptV2"),
        ("BootstrapTrustBundleV1", "BootstrapTrustBundleV2"),
        ("BootstrapFreezeReceiptV1", "BootstrapFreezeReceiptV2"),
    )
    for old, new in replacements:
        value = value.replace(old, new)
    return value


def _contract(container: dict[str, Any], key: str, task_id: str) -> dict[str, Any]:
    return next(row for row in container[key] if row["task_id"] == task_id)


def _graph_task(graph: dict[str, Any], task_id: str) -> dict[str, Any]:
    return next(
        row for row in [*graph["bootstrap_tasks"], *graph["tasks"]]
        if row.get("id", row.get("task_id")) == task_id
    )


def _output_path(template: dict[str, Any], locator: str, kind: str, role: str) -> dict[str, Any]:
    row = copy.deepcopy(template)
    row.update({
        "locator": locator,
        "kind": kind,
        "role": role,
        "scope": "recursive" if kind == "directory" else "exact",
        "access": "write",
        "producer": "WK-EXE-06",
        "baseline_producer": "WK-EXE-06",
        "output_owner": "WK-EXE-06",
        "producer_closure": ["WK-EXE-06"],
        "baseline_state": "producer_owned",
        "digest_rule": (
            "canonical-tree-sha256" if kind == "directory"
            else "sha256-exact-bytes"
        ),
        "availability_phase": "implementation",
        "consumption_phase": "implementation",
    })
    return row


def _activation_command(command_id: str, command: str) -> dict[str, Any]:
    last_flag = "--out" if command == "release-bootstrap-trust-ready" else "--receipt"
    return {
        "class": "activation_publisher" if command.startswith("release-") else "activation_acquirer",
        "shell": False,
        "argv": [
            "${TETRA_ROADMAP_EXEC}", command,
            "--trust-inputs", "${TETRA_BOOTSTRAP_TRUST_INPUTS}",
            "--trust-bundle", "${TETRA_BOOTSTRAP_TRUST_BUNDLE}",
            "--proof-seal", "${TETRA_BOOTSTRAP_SEAL}",
            last_flag, "${TETRA_BOOTSTRAP_FREEZE_RECEIPT}",
        ],
        "environment": {},
        "environment_refs": sorted([
            "TETRA_BOOTSTRAP_FREEZE_RECEIPT",
            "TETRA_BOOTSTRAP_SEAL",
            "TETRA_BOOTSTRAP_TRUST_BUNDLE",
            "TETRA_BOOTSTRAP_TRUST_INPUTS",
            "TETRA_ROADMAP_EXEC",
        ]),
        "cwd_ref": "task_worktree",
        "expected_exit": [0],
        "timeout_seconds": 3600,
        "id": command_id,
        "execution_phase": "implementation",
        "required_capability_ids": [],
    }


def _repair_wk06_graph(graph: dict[str, Any]) -> None:
    task = _graph_task(graph, "WK-EXE-06")
    detail = task["authored_task_detail"]
    files = [
        item for item in detail["files"]
        if LEGACY_BUNDLE not in item and LEGACY_RECEIPT not in item
    ]
    required = [
        f"G:{TRUST_INPUTS}",
        f"G:{TRUST_BUNDLE}",
        f"G:{FREEZE_RECEIPT}",
        f"N:{FREEZE_SOURCE}",
    ]
    for item in required:
        if item not in files:
            files.append(item)
    detail["files"] = files
    detail["artifact"] = TRUST_BUNDLE
    detail["done"] = (
        "Two disjoint clean builds are byte-identical; the capsule dependency "
        "set is closed; both engines accept every prior raw claim; the "
        "claim-blind seal accepts; BootstrapTrustInputsV1 and "
        "BootstrapTrustBundleV2 bind the immutable members; only a durable "
        "BootstrapFreezeReceiptV2 that passes acquire validation publishes "
        "BOOTSTRAP_TRUST_READY."
    )
    detail["implement"][2] = (
        "Build every controller/proof/broker/proxy executable twice in disjoint "
        "clean roots from the pinned capsule recipe; require byte equality and "
        "complete dependency closure. Replay all prior raw receipts through "
        "both engines, seal the mutation report, emit BootstrapTrustInputsV1, "
        "capture BootstrapTrustBundleV2, then durably publish and acquire-"
        "validate exactly one BootstrapFreezeReceiptV2."
    )
    task["proof_ownership"]["boundary_receipt"] = (
        "BootstrapTrustBundleV2+BootstrapFreezeReceiptV2"
    )


def _repair_wk06_io(task_io: dict[str, Any]) -> None:
    task = _contract(task_io, "bootstrap_tasks", "WK-EXE-06")
    paths = {row["locator"]: row for row in task["paths"]}
    bundle_template = paths.pop(TRUST_BUNDLE)
    receipt_template = paths.pop(FREEZE_RECEIPT)
    member_template = paths[SOURCE_LEDGER]
    member_locators = {
        SOURCE_LEDGER, CAPSULE_MANIFEST, VERIFICATION_REPORT, CAPSULE_TREE,
    }
    for locator in member_locators:
        paths[locator]["role"] = "capture_member"
    paths[TRUST_INPUTS] = _output_path(
        member_template, TRUST_INPUTS, "file", "capture_member"
    )
    paths[TRUST_BUNDLE] = _output_path(
        bundle_template, TRUST_BUNDLE, "file", "capture_output"
    )
    paths[FREEZE_RECEIPT] = _output_path(
        receipt_template, FREEZE_RECEIPT, "file",
        "post_capture_activation_pointer",
    )
    paths[FREEZE_SOURCE] = _output_path(
        paths[CAPSULE_TREE], FREEZE_SOURCE, "directory", "capture_member"
    )
    task["paths"] = sorted(paths.values(), key=lambda row: row["locator"].encode())

    capture = next(row for row in task["commands"] if row["class"] == "capture_producer")
    out_index = capture["argv"].index("--out") + 1
    capture["argv"][out_index] = TRUST_BUNDLE
    task["commands"] = [
        row for row in task["commands"]
        if row["class"] not in {"activation_publisher", "activation_acquirer"}
    ]
    task["commands"].extend([
        _activation_command(
            "WK-EXE-06.activation_publisher.0",
            "release-bootstrap-trust-ready",
        ),
        _activation_command(
            "WK-EXE-06.activation_acquirer.0",
            "acquire-bootstrap-trust-ready",
        ),
    ])

    task["command_output_edges"] = [
        edge for edge in task["command_output_edges"]
        if edge["locator"] != FREEZE_RECEIPT
    ]
    edge_by_locator = {
        edge["locator"]: edge for edge in task["command_output_edges"]
    }
    for locator in (TRUST_INPUTS, FREEZE_SOURCE):
        edge_by_locator[locator] = {
            "locator": locator,
            "producer_command_id": "WK-EXE-06.implementation_producer.0",
            "transform_index": 0,
            "publication_boundary": "RETROSPECTIVE_BOOTSTRAP_PROVISIONAL",
        }
    task["command_output_edges"] = sorted(
        edge_by_locator.values(), key=lambda row: row["locator"].encode()
    )
    declared = sorted(
        row["locator"] for row in task["paths"]
        if row.get("output_owner") == "WK-EXE-06"
    )
    task["declared_output_locators"] = declared
    task["generated_outputs"] = [
        locator for locator in declared
        if locator.startswith(".workflow/")
    ]
    task["proof_ownership"]["boundary_receipt"] = (
        "BootstrapTrustBundleV2+BootstrapFreezeReceiptV2"
    )
    task["negative_tests"] = [
        "Reject reordered, duplicated, omitted, future or self-referential trust-input members.",
        "Reject trust-input, bundle, generation, proof-vector, proof-seal, release-sequence or acquire-sequence drift.",
        "Reject a bundle or activation pointer in the capture-member set and reject any activation pointer published before the durable bundle.",
        "Reject producer PASS without independent proof agreement, claim-blind seal acceptance and acquire validation.",
    ]


def _schema_contract(locator: str) -> tuple[str, str]:
    definitions = {
        SOURCE_LEDGER: (
            "BootstrapSourceDigestLedgerV1",
            "tetra.v1.roadmap-bootstrap-source-digest-ledger.v1",
        ),
        CAPSULE_MANIFEST: ("ToolCapsuleV1", "tetra.v1.tool-capsule.v1"),
        VERIFICATION_REPORT: (
            "BootstrapVerificationReportV2",
            "tetra.v1.roadmap-bootstrap-verification-report.v2",
        ),
        TRUST_INPUTS: (
            "BootstrapTrustInputsV1",
            "tetra.v1.roadmap-bootstrap-trust-inputs.v1",
        ),
        TRUST_BUNDLE: (
            "BootstrapTrustBundleV2",
            "tetra.v1.roadmap-bootstrap-trust-bundle.v2",
        ),
        FREEZE_RECEIPT: (
            "BootstrapFreezeReceiptV2",
            "tetra.v1.roadmap-bootstrap-freeze-receipt.v2",
        ),
    }
    return definitions[locator]


def _json_predicate(locator: str, producer: str) -> dict[str, Any]:
    definition, schema_id = _schema_contract(locator)
    return {
        "canonicalization_policy": "RFC8785",
        "digest_rule": "sha256-exact-bytes",
        "duplicate_key_policy": "REJECT_DUPLICATE_KEYS",
        "locator": locator,
        "producer_command_id": producer,
        "schema_document_locator": KERNEL_V4_SCHEMA,
        "schema_fragment": f"#/$defs/{definition}",
        "schema_id": schema_id,
        "schema_resolution_class": "BOOTSTRAP_KERNEL_DEFINITION",
        "schema_resolution_id": (
            "https://tetra.invalid/schema/v1/roadmap-execution-kernel.v4"
            f"#/$defs/{definition}"
        ),
        "schema_resolution_sha256": KERNEL_V4_SHA256,
        "validator_command_ids": [
            "WK-EXE-06.proof_engine_a.0",
            "WK-EXE-06.proof_engine_b.0",
        ],
        "validator_source_paths": [
            "tools/internal/v1roadmapexec",
            "tools/roadmapexec/engine-b",
        ],
    }


def _regenerate_family_cases(
    task_id: str,
    family: dict[str, Any],
    manifest: dict[str, Any],
    selectors: list[str],
) -> None:
    templates: dict[str, dict[str, Any]] = {}
    for row in manifest["cases"]:
        if row["source_id"] == family["family_id"]:
            templates.setdefault(row["mutation_operator_id"], row)
    operator_ids = {
        row["mutation_operator_id"] for row in family["operator_bindings"]
    }
    if set(templates) != operator_ids:
        raise ValidationFailure(
            f"{task_id} {family['family_id']} operator templates are incomplete"
        )
    family["selector_ids"] = list(selectors)
    family["expected_expanded_case_count"] = (
        len(selectors) * len(family["operator_bindings"])
    )
    retained = [
        row for row in manifest["cases"]
        if row["source_id"] != family["family_id"]
    ]
    expanded: list[dict[str, Any]] = []
    index = 0
    for selector in selectors:
        selector_sha = hashlib.sha256(selector.encode("utf-8")).hexdigest()
        for binding in family["operator_bindings"]:
            index += 1
            row = copy.deepcopy(templates[binding["mutation_operator_id"]])
            row.update({
                "case_id": (
                    f"{task_id}.{family['family_id']}.{index:06d}.{selector_sha}"
                ),
                "task_id": task_id,
                "selector_id": selector,
                "selector_sha256": selector_sha,
                "mutation_operator_id": binding["mutation_operator_id"],
                "mutation_parameters": copy.deepcopy(binding["mutation_parameters"]),
                "fault_point_id": binding["fault_point_id"],
                "expected_exit_class": binding["expected_exit_class"],
                "expected_exit_code": binding["expected_exit_code"],
                "expected_diagnostic_code": binding["expected_diagnostic_code"],
                "expected_verdict": binding["expected_verdict"],
                "rollback_profile_id": binding["rollback_profile_id"],
            })
            expanded.append(row)
    manifest["cases"] = sorted(
        [*retained, *expanded], key=lambda row: row["case_id"].encode()
    )


def _repair_wk06_proof_and_evidence(generation: dict[str, Any]) -> None:
    task = _contract(generation["task_io"], "bootstrap_tasks", "WK-EXE-06")
    proof = _contract(generation["proof_modules"], "proof_contracts", "WK-EXE-06")
    manifest = _contract(
        generation["proof_cases"], "task_case_manifests", "WK-EXE-06"
    )
    evidence = _contract(
        generation["evidence"], "bootstrap_contracts", "WK-EXE-06"
    )
    declared = task["declared_output_locators"]
    read_inputs = sorted(
        row["locator"] for row in task["paths"] if row["access"] == "read"
    )
    edge_commands = {
        edge["locator"]: edge["producer_command_id"]
        for edge in task["command_output_edges"]
    }
    edge_commands[FREEZE_RECEIPT] = "WK-EXE-06.activation_publisher.0"

    json_template = next(
        row for row in proof["done_claims"]
        if row["claim_kind"] == "DECLARED_OUTPUT"
        and row["predicate_module_id"] == "DECLARED_JSON_OUTPUT_V1"
    )
    tree_template = next(
        row for row in proof["done_claims"]
        if row["claim_kind"] == "DECLARED_OUTPUT"
        and row["predicate_module_id"] == "DECLARED_TREE_OUTPUT_V1"
    )
    aggregate = copy.deepcopy(next(
        row for row in proof["done_claims"]
        if row["claim_kind"] == "TASK_AGGREGATE"
    ))
    claims: list[dict[str, Any]] = []
    for locator in declared:
        tree = locator in {CAPSULE_TREE, FREEZE_SOURCE}
        claim = copy.deepcopy(tree_template if tree else json_template)
        producer = edge_commands[locator]
        claim_id = (
            "TASK.WK-EXE-06.OUTPUT."
            + hashlib.sha256(locator.encode("utf-8")).hexdigest()
        )
        summary = f"Exact declared output {locator} is valid and producer-bound."
        claim.update({
            "claim_id": claim_id,
            "summary": summary,
            "provenance_text_sha256": hashlib.sha256(summary.encode()).hexdigest(),
            "producer_command_ids": [producer],
            "input_locator_ids": read_inputs,
            "output_locator_ids": [locator],
            "predicate_module_id": (
                "DECLARED_TREE_OUTPUT_V1" if tree else "DECLARED_JSON_OUTPUT_V1"
            ),
            "predicate_parameters": (
                {
                    "digest_rule": "canonical-tree-sha256",
                    "locator": locator,
                    "producer_command_id": producer,
                }
                if tree else _json_predicate(locator, producer)
            ),
        })
        claims.append(claim)
    required_commands = [
        row["id"] for row in task["commands"]
        if row["class"] != "mutation_runner"
    ]
    aggregate_summary = (
        "Every WK-EXE-06 capture member and bundle is producer-bound; the "
        "activation pointer is published only after independent proof and is "
        "accepted only after transitive acquire validation."
    )
    aggregate.update({
        "summary": aggregate_summary,
        "provenance_text_sha256": hashlib.sha256(
            aggregate_summary.encode()
        ).hexdigest(),
        "producer_command_ids": sorted(set(
            command for claim in claims for command in claim["producer_command_ids"]
        )),
        "input_locator_ids": read_inputs,
        "output_locator_ids": declared,
    })
    aggregate["predicate_parameters"]["required_claim_ids"] = sorted(
        claim["claim_id"] for claim in claims
    )
    aggregate["predicate_parameters"]["required_command_ids"] = required_commands
    proof["done_claims"] = [*claims, aggregate]

    families = {
        row["family_id"]: row for row in proof["universal_case_families"]
    }
    _regenerate_family_cases("WK-EXE-06", families["U02-INPUT"], manifest, read_inputs)
    _regenerate_family_cases(
        "WK-EXE-06", families["U03-COMMAND"], manifest, required_commands
    )
    _regenerate_family_cases(
        "WK-EXE-06", families["U04-OUTPUT"], manifest, declared
    )
    _regenerate_family_cases(
        "WK-EXE-06", families["U08-BEFORE-LOCAL-COMMIT"], manifest,
        [f"BEFORE_LOCAL_COMMIT:{command}" for command in required_commands],
    )
    _regenerate_family_cases(
        "WK-EXE-06", families["U08-AFTER-LOCAL-COMMIT"], manifest,
        [f"AFTER_LOCAL_COMMIT:{command}" for command in required_commands],
    )
    for case in manifest["cases"]:
        case["evidence_output_locator_ids"] = declared
    for case in proof["domain_failure_cases"]:
        case["evidence_output_locator_ids"] = declared

    task["evidence_requirements"] = [
        *(claim["summary"] for claim in claims),
        aggregate_summary,
    ]
    evidence.update({
        "claim_ids": [*(claim["claim_id"] for claim in claims), aggregate["claim_id"]],
        "evidence_artifact": TRUST_BUNDLE,
        "generated_outputs": [
            locator for locator in declared if locator.startswith(".workflow/")
        ],
        "negative_tests": copy.deepcopy(task["negative_tests"]),
        "evidence_requirements": copy.deepcopy(task["evidence_requirements"]),
    })
    evidence["proof_ownership"]["boundary_receipt"] = (
        "BootstrapTrustBundleV2+BootstrapFreezeReceiptV2"
    )
    requirement_template = evidence["task_specific_requirements"][0]
    requirements: list[dict[str, Any]] = []
    artifacts: list[dict[str, Any]] = []
    for index, claim in enumerate(claims):
        locator = claim["output_locator_ids"][0]
        tree = locator in {CAPSULE_TREE, FREEZE_SOURCE}
        parameters = claim["predicate_parameters"]
        artifact = {
            "locator": locator,
            "content_contract_kind": "TREE" if tree else "JSON",
            "schema_id": None if tree else parameters["schema_id"],
            "predicate_module_id": claim["predicate_module_id"],
            "predicate_parameters_sha256": hashlib.sha256(
                _canonical_bytes(parameters)
            ).hexdigest(),
            "validator_command_id": "WK-EXE-06.seal_verifier.0",
        }
        requirement = copy.deepcopy(requirement_template)
        requirement.update({
            "id": f"WK-EXE-06.claim-validator.{index}",
            "claim_id": claim["claim_id"],
            "claim_contract_sha256": hashlib.sha256(
                _canonical_bytes(claim)
            ).hexdigest(),
            "ordered_command_ids": claim["producer_command_ids"],
            "artifact_validators": [copy.deepcopy(artifact)],
            "pass_predicate": {
                "predicate_id": claim["predicate_module_id"],
                "predicate_parameters": copy.deepcopy(parameters),
                "expected_verdict": "PASS",
                "producer_verdict_visible": False,
            },
        })
        requirements.append(requirement)
        artifacts.append(artifact)
    requirements.append({
        "id": f"WK-EXE-06.claim-validator.{len(claims)}",
        "claim_id": aggregate["claim_id"],
        "claim_contract_sha256": hashlib.sha256(
            _canonical_bytes(aggregate)
        ).hexdigest(),
        "ordered_command_ids": aggregate["producer_command_ids"],
        "artifact_validators": [],
        "pass_predicate": {
            "predicate_id": "TASK_AGGREGATE_V1",
            "predicate_parameters": copy.deepcopy(aggregate["predicate_parameters"]),
            "expected_verdict": "PASS",
            "producer_verdict_visible": False,
        },
    })
    evidence["task_specific_requirements"] = requirements
    dispatch = evidence["validator_dispatch"]
    dispatch["ordered_task_command_ids"] = required_commands
    dispatch["artifact_contracts"] = artifacts
    dispatch["pass_predicate"]["required_claim_ids"] = evidence["claim_ids"]


def _repair_local_output_catalog(generation: dict[str, Any]) -> None:
    catalog = generation["local_output_catalog"]
    retained = [row for row in catalog["rows"] if row["task_id"] != "WK-EXE-06"]
    task = _contract(generation["task_io"], "bootstrap_tasks", "WK-EXE-06")
    kinds = {row["locator"]: row["kind"] for row in task["paths"]}
    rows = []
    for locator in task["declared_output_locators"]:
        tree = kinds[locator] == "directory"
        rows.append({
            "task_id": "WK-EXE-06",
            "locator": locator,
            "locator_kind": "LOCAL_TREE" if tree else "LOCAL_FILE",
            "content_contract_kind": "TREE" if tree else "BYTES",
            "schema_id": None,
            "availability_phase": "implementation",
        })
    catalog["rows"] = sorted(
        [*retained, *rows],
        key=lambda row: (row["task_id"].encode(), row["locator"].encode()),
    )
    if "row_count" in catalog:
        catalog["row_count"] = len(catalog["rows"])


def _descendants(
    nodes: list[dict[str, Any]],
    edges: list[dict[str, Any]],
    order: list[str],
    source: str,
) -> list[str]:
    node_ids = {row["node_id"] for row in nodes}
    if source not in node_ids:
        raise ValidationFailure("V29 invalidation source is absent")
    adjacency: dict[str, list[str]] = {}
    for edge in edges:
        adjacency.setdefault(edge["source"], []).append(edge["target"])
    seen = {source}
    stack = [source]
    while stack:
        node = stack.pop()
        for target in adjacency.get(node, []):
            if target not in seen:
                seen.add(target)
                stack.append(target)
    return [node for node in order if node in seen]


def _build_generation(root: Path) -> dict[str, Any]:
    generation = _replace(copy.deepcopy(_V28.load_generation(root)))
    generation["generation"] = "product-orchestration-v29"
    generation["task_graph"].update({
        "schema": "tetra.v1.roadmap.task-graph.v29",
        "generation": "product-orchestration-v29",
    })
    generation["task_io"].update({
        "schema": "tetra.v1.roadmap.task-io.v29",
        "generation": "product-orchestration-v29",
    })
    generation["capabilities"]["schema"] = "tetra.v1.external-capabilities.v28"
    generation["evidence"]["schema"] = "tetra.v1.roadmap.evidence-contracts.v28"
    generation["proof_modules"]["schema"] = "tetra.v1.roadmap.proof-registry.v29"
    generation["proof_cases"]["schema"] = "tetra.v1.roadmap.proof-case-manifest.v29"
    generation["coverage"].update({
        "schema": "tetra.v1.roadmap.coverage.v29",
        "generation": "product-orchestration-v29",
    })
    generation["local_output_catalog"].update({
        "schema": "tetra.v1.roadmap.local-output-contract-catalog.v28",
        "generation": "product-orchestration-v29",
    })
    _repair_wk06_graph(generation["task_graph"])
    _repair_wk06_io(generation["task_io"])
    _repair_wk06_proof_and_evidence(generation)
    _repair_local_output_catalog(generation)
    _V28._V27._repair_domain_fixture_baselines(generation)
    _V28._V27._V26._V25._V24._V23._V22._V21._recompute_proof_closure(generation)
    _V28._V27._close_dispatch_proof_hashes(generation)
    nodes, edges, order = _PHASE_PROJECTION(generation["task_graph"])
    source = "WK-EXE-02#implementation"
    invalidated = _descendants(nodes, edges, order, source)
    generation["invalidation"] = {
        "schema": "tetra.v1.invalidation-graph.v31",
        "generation": "product-orchestration-v29",
        "phase_nodes": nodes,
        "phase_edges": edges,
        "phase_topological_order": order,
        "phase_node_count": len(nodes),
        "phase_edge_count": len(edges),
        "phase_cycle_count": 0,
        "authority_successor_invalidation": {
            "successor_id": "WK_EXE_06_V4_TASK_IO_AUTHORITY_REPAIR_V1",
            "owner_task_id": "WK-EXE-02",
            "source_phase_id": source,
            "next_ready_phase_id": source,
            "reason": "WK_EXE_06_V4_RUNNER_TASK_IO_ROLE_CONTRACT_MISMATCH",
            "observed_failure_code": "BOOTSTRAP_TASK_IO_ROLE_MISMATCH",
            "mismatched_task_id": "WK-EXE-06",
            "mismatched_publication_roles": [
                "capture_member",
                "capture_output",
                "post_capture_activation_pointer",
            ],
            "prior_bootstrap_trust_reusable": False,
            "prior_product_evidence_reusable": False,
            "invalidated_phase_ids": invalidated,
            "invalidated_phase_count": len(invalidated),
        },
    }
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
        "native_authority": manifest["native_authority"],
        "transition_policy": manifest["transition_policy"],
        "promotion_policy": manifest["promotion_policy"],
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
        "--proof-cases", OUTPUT_ORDER[5],
        "--task", task_id,
        "--case", "${TETRA_FAILURE_CASE_ID}",
        "--private-stage", "${TETRA_PRIVATE_STAGE}",
        "--capability-receipt-root", "${TETRA_CAPABILITY_RECEIPT_ROOT}",
        "--raw-result", "${TETRA_MUTATION_RESULT}",
    ]


def validate_generation(root: Path, generation: dict[str, Any]) -> None:
    if hashlib.sha256((root / V28_POINTER).read_bytes()).hexdigest() != V28_POINTER_SHA256:
        raise ValidationFailure("immutable Product V28 predecessor drift")
    _V28.validate_generation(root, _V28.load_generation(root))
    if generation.get("generation") != "product-orchestration-v29":
        raise ValidationFailure("V29 generation identity mismatch")
    expected_schemas = {
        "task_graph": "tetra.v1.roadmap.task-graph.v29",
        "task_io": "tetra.v1.roadmap.task-io.v29",
        "capabilities": "tetra.v1.external-capabilities.v28",
        "evidence": "tetra.v1.roadmap.evidence-contracts.v28",
        "proof_modules": "tetra.v1.roadmap.proof-registry.v29",
        "proof_cases": "tetra.v1.roadmap.proof-case-manifest.v29",
        "coverage": "tetra.v1.roadmap.coverage.v29",
        "local_output_catalog": "tetra.v1.roadmap.local-output-contract-catalog.v28",
    }
    for key, schema in expected_schemas.items():
        if generation[key].get("schema") != schema:
            raise ValidationFailure(f"V29 {key} schema mismatch")
    mismatches = _V28._V27._proof_ref_mismatches(generation)
    if mismatches:
        raise ValidationFailure(
            "V29 proof-reference closure mismatch: "
            + ", ".join(sorted(set(mismatches)))
        )
    encoded = json.dumps(generation, ensure_ascii=False, sort_keys=True)
    stale = [path for path in _V28.OUTPUT_ORDER[:-1] if path in encoded]
    if stale:
        raise ValidationFailure("stale V28 authority locator remains: " + ", ".join(stale))
    if LEGACY_BUNDLE in encoded or LEGACY_RECEIPT in encoded:
        raise ValidationFailure("legacy WK-EXE-06 trust-chain locator remains")

    for task in generation["task_io"]["tasks"]:
        command = next(row for row in task["commands"] if row["class"] == "mutation_runner")
        if command["argv"] != _mutation_argv(task["task_id"]):
            raise ValidationFailure(f"{task['task_id']} active authority binding is stale")

    wk06 = _contract(generation["task_io"], "bootstrap_tasks", "WK-EXE-06")
    paths = {row["locator"]: row for row in wk06["paths"]}
    expected_roles = {
        SOURCE_LEDGER: "capture_member",
        CAPSULE_MANIFEST: "capture_member",
        VERIFICATION_REPORT: "capture_member",
        TRUST_INPUTS: "capture_member",
        CAPSULE_TREE: "capture_member",
        FREEZE_SOURCE: "capture_member",
        TRUST_BUNDLE: "capture_output",
        FREEZE_RECEIPT: "post_capture_activation_pointer",
    }
    for locator, role in expected_roles.items():
        if paths.get(locator, {}).get("role") != role:
            raise ValidationFailure(f"WK-EXE-06 publication role mismatch: {locator}")
    capture = next(row for row in wk06["commands"] if row["class"] == "capture_producer")
    if capture["argv"][-1] != TRUST_BUNDLE:
        raise ValidationFailure("WK-EXE-06 capture output is stale")
    edge_locators = {row["locator"] for row in wk06["command_output_edges"]}
    if FREEZE_RECEIPT in edge_locators:
        raise ValidationFailure("WK-EXE-06 activation pointer is a capture output")
    declared = sorted(expected_roles)
    if wk06["declared_output_locators"] != declared:
        raise ValidationFailure("WK-EXE-06 declared output closure mismatch")
    graph = _graph_task(generation["task_graph"], "WK-EXE-06")
    if (
        graph["authored_task_detail"]["artifact"] != TRUST_BUNDLE
        or graph["proof_ownership"]["boundary_receipt"]
        != "BootstrapTrustBundleV2+BootstrapFreezeReceiptV2"
    ):
        raise ValidationFailure("WK-EXE-06 graph boundary is stale")

    proofs = {
        row["task_id"]: row for row in generation["proof_modules"]["proof_contracts"]
    }
    cases = {
        row["task_id"]: row for row in generation["proof_cases"]["task_case_manifests"]
    }
    proof = proofs["WK-EXE-06"]
    output_claims = [
        row for row in proof["done_claims"] if row["claim_kind"] == "DECLARED_OUTPUT"
    ]
    if [row["output_locator_ids"][0] for row in output_claims] != declared:
        raise ValidationFailure("WK-EXE-06 proof output closure mismatch")
    family = next(
        row for row in proof["universal_case_families"]
        if row["family_id"] == "U04-OUTPUT"
    )
    if family["selector_ids"] != declared:
        raise ValidationFailure("WK-EXE-06 output mutation closure mismatch")
    case_ids = [row["case_id"] for row in cases["WK-EXE-06"]["cases"]]
    if len(case_ids) != len(set(case_ids)):
        raise ValidationFailure("WK-EXE-06 proof case identity collision")
    evidence = _contract(generation["evidence"], "bootstrap_contracts", "WK-EXE-06")
    if (
        evidence["evidence_artifact"] != TRUST_BUNDLE
        or evidence["claim_ids"] != [
            *(row["claim_id"] for row in output_claims),
            "TASK.WK-EXE-06.DONE",
        ]
    ):
        raise ValidationFailure("WK-EXE-06 evidence closure mismatch")
    catalog = sorted(
        row["locator"] for row in generation["local_output_catalog"]["rows"]
        if row["task_id"] == "WK-EXE-06"
    )
    if catalog != declared:
        raise ValidationFailure("WK-EXE-06 local-output catalog mismatch")

    graph_rows = {
        row.get("id", row.get("task_id")): row
        for row in [
            *generation["task_graph"]["bootstrap_tasks"],
            *generation["task_graph"]["tasks"],
        ]
    }
    for task_id, task_proof in proofs.items():
        baseline = hashlib.sha256(
            _json_bytes(graph_rows[task_id], canonical=True)
        ).hexdigest()
        for case in task_proof["domain_failure_cases"]:
            fixture = case["fixture_binding"]
            if fixture["kind"] == "STATIC_GRAPH_FIXTURE" and fixture["baseline_sha256"] != baseline:
                raise ValidationFailure(f"{task_id} domain fixture baseline is stale")

    source_expectations = {
        "tools/internal/v1roadmapexec/controller/capture.go": (
            "v1-roadmap-task-io.v29.json", "v1-authority-manifest.v29.json"
        ),
        "tools/internal/v1roadmapexec/capture/main.go": (
            "v1-roadmap-proof-modules.v29.json", "v1-roadmap-proof-cases.v29.json",
            "v1-authority-manifest.v29.json",
        ),
        "tools/internal/v1roadmapexec/freeze/coordinator.go": (
            "v1-roadmap-task-io.v29.json", "v1-authority-manifest.v29.json"
        ),
    }
    for path, needles in source_expectations.items():
        text = (root / path).read_text(encoding="utf-8")
        if any(needle not in text for needle in needles):
            raise ValidationFailure(f"active runner source binding is stale: {path}")

    nodes, edges, order = _PHASE_PROJECTION(generation["task_graph"])
    source = "WK-EXE-02#implementation"
    descendants = _descendants(nodes, edges, order, source)
    invalidation = generation["invalidation"]
    successor = invalidation.get("authority_successor_invalidation", {})
    if (
        invalidation["phase_nodes"] != nodes
        or invalidation["phase_edges"] != edges
        or invalidation["phase_topological_order"] != order
        or invalidation["phase_cycle_count"] != 0
        or successor.get("owner_task_id") != "WK-EXE-02"
        or successor.get("source_phase_id") != source
        or successor.get("next_ready_phase_id") != source
        or successor.get("observed_failure_code") != "BOOTSTRAP_TASK_IO_ROLE_MISMATCH"
        or successor.get("prior_bootstrap_trust_reusable") is not False
        or successor.get("prior_product_evidence_reusable") is not False
        or successor.get("invalidated_phase_ids") != descendants
        or successor.get("invalidated_phase_count") != len(descendants)
    ):
        raise ValidationFailure("V29 successor invalidation closure mismatch")


def readiness_report(root: Path, generation: dict[str, Any]) -> dict[str, Any]:
    validate_generation(root, generation)
    return {
        "ready_phase_count": 1,
        "repository_local_phase_ids": ["WK-EXE-02#implementation"],
        "waiting_external_capabilities": [
            "CAP-NATIVE-SOURCE-CAPTURE-V1",
            _DIGESTS.CAPABILITY_V2,
        ],
        "proof_ref_mismatch_count": len(
            _V28._V27._proof_ref_mismatches(generation)
        ),
        "authority_repair_owner_task_id": "WK-EXE-02",
        "prior_bootstrap_trust_reusable": False,
        "prior_product_evidence_reusable": False,
    }


def _appendix() -> str:
    return (
        "# Tetra v1 Product Orchestration V29 WK-EXE-06 V4 projection\n\n"
        "V29 preserves immutable V28 and repairs the active execution-kernel "
        "authority at its earliest owner. WK-EXE-06 now exposes the exact "
        "capture-member, capture-output and post-capture activation-pointer "
        "roles required by the V4 runner. The exact descendant closure from "
        "WK-EXE-02 is invalidated; no affected bootstrap trust or product "
        "evidence is reusable.\n"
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
        "schema": "tetra.v1.roadmap-authority-registry.v30",
        "generation": "product-orchestration-v29",
        "active_pointer": ACTIVE_POINTER,
        "entries": [{
            "path": path,
            "kind": "FILE",
            "authority_class": (
                "GENERATION_POINTER" if path == ACTIVE_POINTER
                else "CONTENT_AUTHORITY"
            ),
        } for path in registry_paths],
    })
    output_rows = [{
        "task_id": row["task_id"],
        "locator": row["locator"],
        "availability_phase": row["availability_phase"],
        "owner": row["task_id"],
    } for row in generation["local_output_catalog"]["rows"]]
    values[OUTPUT_ORDER[10]] = _json_bytes({
        "schema": "tetra.v1.roadmap.output-content-registry.v28",
        "generation": "product-orchestration-v29",
        "rows": output_rows,
        "row_count": len(output_rows),
    })
    values[OUTPUT_ORDER[12]] = _appendix().encode("utf-8")
    source_rows = [{
        "path": path,
        "bytes_u64": str((root / path).stat().st_size),
        "sha256": hashlib.sha256((root / path).read_bytes()).hexdigest(),
    } for path in SOURCE_PATHS]
    closure_paths = [*OUTPUT_ORDER[:11], OUTPUT_ORDER[12]]
    closure_members = [{
        "path": path,
        "bytes_u64": str(len(values[path])),
        "sha256": hashlib.sha256(values[path]).hexdigest(),
    } for path in closure_paths]
    values[OUTPUT_ORDER[11]] = _json_bytes({
        "schema": "tetra.v1.roadmap.generation-closure.v27",
        "generation": "product-orchestration-v29",
        "members": closure_members,
        "member_count": len(closure_members),
        "source_rows": source_rows,
        "source_row_count": len(source_rows),
    })
    content_rows = [{
        "path": path,
        "bytes_u64": str(len(values[path])),
        "sha256": hashlib.sha256(values[path]).hexdigest(),
    } for path in OUTPUT_ORDER[:-1]]
    generation_digest = hashlib.sha256(
        b"tetra-product-orchestration-v29\0"
        + b"".join(bytes.fromhex(row["sha256"]) for row in [*content_rows, *source_rows])
    ).hexdigest()
    transition = copy.deepcopy(generation["transition_policy"])
    transition.update({
        "authority_repair_owner_task_id": "WK-EXE-02",
        "authority_repair_ready_phase_id": "WK-EXE-02#implementation",
        "prior_bootstrap_trust_reusable": False,
        "prior_product_evidence_reusable": False,
    })
    values[ACTIVE_POINTER] = _json_bytes({
        "schema": "tetra.v1.authority-manifest.v32",
        "manifest_version": 29,
        "generation": "product-orchestration-v29",
        "active": True,
        "predecessor": {
            "path": V28_POINTER,
            "sha256": V28_POINTER_SHA256,
            "state": "IMMUTABLE_REPLAY_INPUT",
        },
        "native_authority": generation["native_authority"],
        "content_rows": content_rows,
        "content_row_count": len(content_rows),
        "source_rows": source_rows,
        "source_row_count": len(source_rows),
        "generation_sha256": generation_digest,
        "pointer_publish_policy": "ACTIVE_MANIFEST_REPLACED_LAST",
        "transition_policy": transition,
        "promotion_policy": generation["promotion_policy"],
    }, canonical=True)
    return {path: values[path] for path in OUTPUT_ORDER}


def _validate_output_bytes(root: Path, outputs: dict[str, bytes]) -> None:
    if tuple(outputs) != OUTPUT_ORDER:
        raise ValidationFailure("partial or reordered V29 generation")
    manifest = json.loads(outputs[ACTIVE_POINTER])
    for path, row in zip(OUTPUT_ORDER[:-1], manifest["content_rows"], strict=True):
        if row != {
            "path": path,
            "bytes_u64": str(len(outputs[path])),
            "sha256": hashlib.sha256(outputs[path]).hexdigest(),
        }:
            raise ValidationFailure(f"mixed or stale V29 member: {path}")
    for path, row in zip(SOURCE_PATHS, manifest["source_rows"], strict=True):
        payload = (root / path).read_bytes()
        if row != {
            "path": path,
            "bytes_u64": str(len(payload)),
            "sha256": hashlib.sha256(payload).hexdigest(),
        }:
            raise ValidationFailure(f"V29 renderer source binding drift: {path}")
    if outputs[ACTIVE_POINTER] != _json_bytes(manifest, canonical=True):
        raise ValidationFailure("V29 active manifest is not canonical JSON")


def _matches_output(path: Path, expected: bytes) -> bool:
    try:
        if path.stat().st_size != len(expected):
            return False
        digest = hashlib.sha256()
        with path.open("rb") as source:
            while chunk := source.read(1024 * 1024):
                digest.update(chunk)
        return digest.digest() == hashlib.sha256(expected).digest()
    except OSError:
        return False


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
                "authoritative V29 successor differs: " + ", ".join(stale)
            )
        del outputs
        gc.collect()
        generation = load_generation(root)
        validate_generation(root, generation)
        readiness_report(root, generation)
        return {"mode": "check", "status": "current", "output_count": output_count}

    journal = root / JOURNAL
    if journal.exists():
        raise ValidationFailure("pending V29 transaction requires manual audit")
    stage = Path(tempfile.mkdtemp(prefix=".product-orchestration-v29-stage-", dir=root))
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
            raise ValidationFailure("published V29 member differs: " + ", ".join(stale))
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
        description="Product Orchestration V29 WK-EXE-06 V4 renderer"
    )
    modes = parser.add_mutually_exclusive_group()
    modes.add_argument("--check", action="store_true")
    modes.add_argument("--write", action="store_true")
    options = parser.parse_args(arguments)
    try:
        result = run(ROOT, write=options.write)
    except (ValidationFailure, OSError, KeyError, TypeError, ValueError) as error:
        print(f"product-orchestration-v29: {error}", file=os.sys.stderr)
        return 1
    print(json.dumps(result, sort_keys=True))
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
