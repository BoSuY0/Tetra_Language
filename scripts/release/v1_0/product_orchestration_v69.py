#!/usr/bin/env python3
"""Publish V69 with one coherent V1-042S seccomp producer lineage."""

from __future__ import annotations

import argparse
import copy
import gc
import hashlib
import importlib.util
import json
import os
from pathlib import Path
import re
import shutil
import struct
import tempfile
from typing import Any


class ValidationFailure(RuntimeError):
    """The V69 successor is partial, stale, or authority-incompatible."""


ROOT = Path(__file__).resolve().parents[3]

V68_MODULE_PATH = ROOT / "scripts/release/v1_0/product_orchestration_v68.py"

V68_POINTER = "docs/contracts/release/v1-authority-manifest.v68.json"

V68_POINTER_SHA256 = (
    "035374c7f19700e3f5df579ad2244f50f94eba1367f6bc5dd637eea359077701"
)

TASK_ID = "V1-042S"

SOURCE_PHASE = "V1-042S#implementation"

NEXT_READY_PHASE = SOURCE_PHASE

OLD_RECEIPT_PATH = "reports/v1_0/security/seccomp-compiler-contract.v2.json"

RAW_RECEIPT_PATH = (
    "reports/v1_0/security/"
    "control-seal-seccomp-compiler-contract.v2.json"
)

SYMBOLIC_RECEIPT_PATH = (
    "reports/v1_0/security/"
    "control-seal-seccomp-symbolic-compiler-contract.v2.json"
)

DECISION_PATH = (
    ".workflow/tetra-v1-roadmap-ultra-rearchitecture/decisions/"
    "ADR-CONTROL-SEAL-EVIDENCE-V1.md"
)

DECISION_SHA256 = (
    "9646430c61d92ef9b583d30706811c30e11fe6ad5cec8e94419585732f22e713"
)

PRIOR_SUCCESSOR_PATH = (
    "docs/architecture/"
    "control_seal_seccomp_production_finalization_successor_v1.md"
)

SUCCESSOR_PATH = (
    "docs/architecture/"
    "control_seal_seccomp_producer_lineage_successor_v1.md"
)

OBSOLETE_IMPLEMENTATION_CLAUSE = (
    " Emit a separate raw tetra.seccomp.compiler-contract.v2 receipt for this "
    "control-seal run; bind the raw receipt and 32-object directory to tdd.4, "
    "the three resolved policies to tdd.5, and the final policy receipt to "
    "tdd.6."
)

ACTIVE_PRODUCER_CLAUSE = (
    "Bind the symbolic compiler receipt and 32-object directory to tdd.4, the "
    "three resolved policies to tdd.5, the real pinned-kernel production "
    "compiler receipt to tdd.6, and the independently validated final policy "
    "receipt to tdd.7."
)

IMPLEMENTATION_PRODUCER_ID = "V1-042S.implementation_producer.0"

SEMANTIC_SELECTOR = (
    "^(TestControlSealSuccessor.*|TestControlSealEvidenceV1.*|"
    "TestCaptureWorkerStartV2GoldenIsLiteralAndExact)$"
)

SEMANTIC_TEST_PATH = (
    "tools/scriptstest/release_v10/control_seal_successor_semantic_test.go"
)

STATIC_OUTPUT_PATHS = (
    "docs/contracts/release/control-seal-seccomp-callsite-manifest.v1.json",
    "docs/contracts/release/control-seal-seccomp-policy-template.v3.json",
)

OBJECT_DIRECTORY_PATH = "reports/v1_0/security/seccomp-objects-v2"

RESOLVED_OUTPUT_PATHS = (
    "reports/v1_0/kernel/"
    "control-seal-seccomp-candidate-resolved-policy.v3.json",
    "reports/v1_0/kernel/"
    "control-seal-seccomp-worker-resolved-policy.v3.json",
    "reports/v1_0/kernel/"
    "control-seal-seccomp-controller-resolved-policy.v3.json",
)

FINAL_OUTPUT_PATH = "reports/v1_0/kernel/control-seal-seccomp-final.v1.json"

DIRECTORY_OUTPUT_PATHS = (
    "tools/cmd/capture-terminal-seal",
    "tools/cmd/project-control-seal-archive",
    "tools/cmd/validate-terminal-seal",
    "tools/internal/controlseal",
    "tools/scriptstest/release_v10/testdata/control_seal_v3_runtime",
)

EVIDENCE_OUTPUT_PRODUCERS = {
    SYMBOLIC_RECEIPT_PATH: "V1-042S.tdd.4",
    OBJECT_DIRECTORY_PATH: "V1-042S.tdd.4",
    **{path: "V1-042S.tdd.5" for path in RESOLVED_OUTPUT_PATHS},
    RAW_RECEIPT_PATH: "V1-042S.tdd.6",
    FINAL_OUTPUT_PATH: "V1-042S.tdd.7",
}

IMPLEMENTATION_CLAUSE = (
    " Use one explicit finalization command after symbolic compilation and "
    "final-ELF resolution. Bind the symbolic compiler receipt and 32-object "
    "directory to tdd.4, the three resolved policies to tdd.5, the real "
    "pinned-kernel production compiler receipt to tdd.6, and the independently "
    "validated final policy receipt to tdd.7. The finalizer must consume the "
    "template, callsite manifest, exact object directory, three resolved "
    "policies, symbolic receipt, and independent oracle through named argv "
    "inputs. It must install and verify all 32 materialized programs in fresh "
    "children and bind the negative campaign before it emits PASS."
)

NEGATIVE_CLAUSE = (
    "Do not consume a symbolic compiler receipt as production, overwrite a "
    "symbolic receipt during finalization, infer an undeclared manifest, ELF, "
    "resolved-policy, oracle or kernel input, fabricate kernel installation, "
    "reuse a producer verdict, omit the 32-program installation/negative "
    "campaign, or let the final verifier run before the production receipt."
)

SCOPED_SCHEMA = "tetra.v1.roadmap.proof-cases.v69"

GLOBAL_SCHEMA = "tetra.v1.roadmap.proof-case-manifest.v69"

OUTPUT_ORDER = (
    "docs/contracts/release/v1-roadmap-task-graph.v69.json",
    "docs/contracts/release/v1-roadmap-task-io.v69.json",
    "docs/contracts/release/v1-external-capabilities.v68.json",
    "docs/contracts/release/v1-roadmap-evidence-contracts.v68.json",
    "docs/contracts/release/v1-roadmap-proof-modules.v69.json",
    "docs/contracts/release/v1-roadmap-proof-cases.v69.json",
    "docs/contracts/release/v1-roadmap-invalidation-dag.v71.json",
    "docs/contracts/release/v1-roadmap-coverage.v69.json",
    "docs/contracts/release/v1-roadmap-local-output-catalog.v68.json",
    "docs/contracts/release/v1-roadmap-authority-registry.v69.json",
    "docs/contracts/release/v1-roadmap-output-content-registry.v68.json",
    "docs/contracts/release/v1-roadmap-generation-closure.v67.json",
    (
        "docs/plans/2026-08-20-tetra-v1-product-orchestration-v69-"
        "v1-042s-seccomp-producer-lineage-successor.md"
    ),
    "docs/contracts/release/v1-roadmap-proof-cases-v1-023i.v69.json",
    "docs/contracts/release/v1-authority-manifest.v69.json",
)

ACTIVE_POINTER = OUTPUT_ORDER[-1]

GLOBAL_PROOF_CASES_PATH = OUTPUT_ORDER[5]

SCOPED_PROOF_CASES_PATH = OUTPUT_ORDER[13]

SOURCE_PATHS = (
    V68_POINTER,
    "scripts/release/v1_0/product_orchestration_v68.py",
    "scripts/release/v1_0/validate-v1-roadmap-v68.py",
    (
        "tools/scriptstest/release_v10/"
        "product_orchestration_v68_v1_042s_seccomp_finalization_"
        "successor_test.py"
    ),
    "scripts/release/v1_0/product_orchestration_v69.py",
    "scripts/release/v1_0/validate-v1-roadmap-v69.py",
    (
        "tools/scriptstest/release_v10/"
        "product_orchestration_v69_v1_042s_seccomp_producer_lineage_"
        "successor_test.py"
    ),
    DECISION_PATH,
    PRIOR_SUCCESSOR_PATH,
    SUCCESSOR_PATH,
)

JOURNAL = ".product-orchestration-v69-transaction.json"


def _load_v68_module():
    spec = importlib.util.spec_from_file_location(
        "tetra_product_orchestration_v68_for_v69", V68_MODULE_PATH
    )
    if spec is None or spec.loader is None:
        raise ValidationFailure("Product Orchestration V68 renderer is unavailable")
    module = importlib.util.module_from_spec(spec)
    spec.loader.exec_module(module)
    return module

_V68 = _load_v68_module()
_BASE = _V68._BASE
_PHASE_PROJECTION = _V68._PHASE_PROJECTION

_PATH_REPLACEMENTS = dict(zip(_V68.OUTPUT_ORDER, OUTPUT_ORDER, strict=True))

def _json_bytes(value: Any, *, canonical: bool = False) -> bytes:
    return _V68._json_bytes(value, canonical=canonical)

def _load(root: Path, relative: str) -> dict[str, Any]:
    return _V68._load(root, relative)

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
        ("product-orchestration-v68", "product-orchestration-v69"),
        ("tetra.v1.roadmap.task-graph.v68", "tetra.v1.roadmap.task-graph.v69"),
        ("tetra.v1.roadmap.task-io.v68", "tetra.v1.roadmap.task-io.v69"),
        ("tetra.v1.external-capabilities.v67", "tetra.v1.external-capabilities.v68"),
        (
            "tetra.v1.roadmap.evidence-contracts.v67",
            "tetra.v1.roadmap.evidence-contracts.v68",
        ),
        (
            "tetra.v1.roadmap.proof-registry.v68",
            "tetra.v1.roadmap.proof-registry.v69",
        ),
        (
            "tetra.v1.roadmap.proof-case-manifest.v68",
            "tetra.v1.roadmap.proof-case-manifest.v69",
        ),
        ("tetra.v1.roadmap.proof-cases.v68", SCOPED_SCHEMA),
        ("tetra.v1.invalidation-graph.v70", "tetra.v1.invalidation-graph.v71"),
        ("tetra.v1.roadmap.coverage.v68", "tetra.v1.roadmap.coverage.v69"),
        (
            "tetra.v1.roadmap.local-output-contract-catalog.v67",
            "tetra.v1.roadmap.local-output-contract-catalog.v68",
        ),
        (
            "tetra.v1.roadmap-authority-registry.v68",
            "tetra.v1.roadmap-authority-registry.v69",
        ),
        (
            "tetra.v1.roadmap.output-content-registry.v67",
            "tetra.v1.roadmap.output-content-registry.v68",
        ),
        (
            "tetra.v1.roadmap.generation-closure.v66",
            "tetra.v1.roadmap.generation-closure.v67",
        ),
        ("tetra.v1.authority-manifest.v68", "tetra.v1.authority-manifest.v69"),
    ):
        value = value.replace(old, new)
    return value

def _graph_task(container: dict[str, Any], task_id: str) -> dict[str, Any]:
    return next(row for row in container["tasks"] if row["id"] == task_id)

def _io_task(container: dict[str, Any], task_id: str) -> dict[str, Any]:
    return next(row for row in container["tasks"] if row["task_id"] == task_id)

def _proof_contract(container: dict[str, Any], task_id: str) -> dict[str, Any]:
    return next(
        row for row in container["proof_contracts"] if row["task_id"] == task_id
    )

def _evidence_contract(container: dict[str, Any], task_id: str) -> dict[str, Any]:
    return next(row for row in container["contracts"] if row["task_id"] == task_id)

def _authority_read_path(locator: str) -> dict[str, Any]:
    return _V68._authority_read_path(locator)

def _descendants(
    nodes: list[dict[str, Any]],
    edges: list[dict[str, Any]],
    order: list[str],
    source: str,
) -> list[str]:
    if source not in {row["node_id"] for row in nodes}:
        raise ValidationFailure("V69 invalidation source is absent")
    adjacency: dict[str, list[str]] = {}
    for edge in edges:
        adjacency.setdefault(edge["source"], []).append(edge["target"])
    seen = {source}
    stack = [source]
    while stack:
        for target in adjacency.get(stack.pop(), []):
            if target not in seen:
                seen.add(target)
                stack.append(target)
    return [node for node in order if node in seen]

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

def _raw_receipt_output_path() -> dict[str, Any]:
    return {
        "locator": RAW_RECEIPT_PATH,
        "kind": "file",
        "role": "generated",
        "scope": "exact",
        "access": "write",
        "producer": TASK_ID,
        "baseline_producer": TASK_ID,
        "output_owner": TASK_ID,
        "producer_closure": [TASK_ID],
        "baseline_state": "producer_owned",
        "digest_rule": "sha256-exact-bytes",
        "availability_phase": "evidence",
        "consumption_phase": "evidence",
    }


def _symbolic_receipt_output_path() -> dict[str, Any]:
    row = _raw_receipt_output_path()
    row["locator"] = SYMBOLIC_RECEIPT_PATH
    return row


def _output_edge(locator: str, producer: str) -> dict[str, Any]:
    return {
        "locator": locator,
        "producer_command_id": producer,
        "transform_index": 0,
        "publication_boundary": "PRIVATE_STAGE_BEFORE_INTEGRATION",
    }


def _task_domain_json_schema_id(locator: str) -> str:
    identity = hashlib.sha256(
        TASK_ID.encode("utf-8") + b"\0" + locator.encode("utf-8")
    ).hexdigest()
    return f"urn:tetra:task-domain-json:v1:{TASK_ID}:{identity}"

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
        row
        for row in manifest["cases"]
        if row["source_id"] != family["family_id"]
    ]
    expanded: list[dict[str, Any]] = []
    index = 0
    for selector in selectors:
        selector_sha = hashlib.sha256(selector.encode("utf-8")).hexdigest()
        for binding in family["operator_bindings"]:
            index += 1
            row = copy.deepcopy(templates[binding["mutation_operator_id"]])
            row.update(
                {
                    "case_id": (
                        f"{task_id}.{family['family_id']}.{index:06d}."
                        f"{selector_sha}"
                    ),
                    "task_id": task_id,
                    "selector_id": selector,
                    "selector_sha256": selector_sha,
                    "mutation_operator_id": binding["mutation_operator_id"],
                    "mutation_parameters": copy.deepcopy(
                        binding["mutation_parameters"]
                    ),
                    "fault_point_id": binding["fault_point_id"],
                    "expected_exit_class": binding["expected_exit_class"],
                    "expected_exit_code": binding["expected_exit_code"],
                    "expected_diagnostic_code": binding[
                        "expected_diagnostic_code"
                    ],
                    "expected_verdict": binding["expected_verdict"],
                    "rollback_profile_id": binding["rollback_profile_id"],
                }
            )
            expanded.append(row)
    manifest["cases"] = sorted(
        [*retained, *expanded], key=lambda row: row["case_id"].encode()
    )

def _refresh_local_output_catalog(generation: dict[str, Any]) -> None:
    tasks = [
        *generation["task_io"]["bootstrap_tasks"],
        *generation["task_io"]["tasks"],
    ]
    task_order = {
        task["task_id"]: index for index, task in enumerate(tasks)
    }
    rows: list[dict[str, Any]] = []
    for task in tasks:
        for path in task["paths"]:
            if (
                path.get("output_owner") != task["task_id"]
                or path.get("kind") == "external"
            ):
                continue
            rows.append(
                {
                    "task_id": task["task_id"],
                    "locator": path["locator"],
                    "locator_kind": (
                        "LOCAL_TREE"
                        if path["kind"] == "directory"
                        else "LOCAL_FILE"
                    ),
                    "content_contract_kind": (
                        "TREE" if path["kind"] == "directory" else "BYTES"
                    ),
                    "schema_id": None,
                    "availability_phase": path["availability_phase"],
                }
            )
    rows.sort(
        key=lambda row: (
            task_order[row["task_id"]],
            row["locator"].encode("utf-8"),
        )
    )
    topology = [f"{row['task_id']}|{row['locator']}" for row in rows]
    preimage = bytearray(b"tetra.v1.roadmap.output-topology.v1\0")
    preimage.extend(struct.pack(">I", len(topology)))
    for item in topology:
        encoded = item.encode("utf-8")
        preimage.extend(struct.pack(">I", len(encoded)))
        preimage.extend(encoded)
    counts: dict[str, int] = {}
    for row in rows:
        kind = row["content_contract_kind"]
        counts[kind] = counts.get(kind, 0) + 1
    generation["local_output_catalog"].update(
        {
            "rows": rows,
            "local_output_count": len(rows),
            "contract_kind_counts": counts,
            "local_output_topology_sha256": hashlib.sha256(preimage).hexdigest(),
        }
    )

def _semantic_test_names(root: Path) -> list[str]:
    names: list[str] = []
    for line in (root / SEMANTIC_TEST_PATH).read_text(encoding="utf-8").splitlines():
        if not line.startswith("func Test") or "(" not in line:
            continue
        names.append(line.removeprefix("func ").split("(", 1)[0])
    return names


def _set_option(argv: list[str], option: str, old: str, new: str) -> None:
    if argv.count(option) != 1:
        raise ValidationFailure(f"V69 {option} option cardinality drifted")
    index = argv.index(option) + 1
    if index >= len(argv) or argv[index] != old:
        raise ValidationFailure(f"V69 {option} option value drifted")
    argv[index] = new


def _json_output_claim(
    template: dict[str, Any],
    locator: str,
    producer: str,
    read_inputs: list[str],
) -> dict[str, Any]:
    summary = f"Exact declared output {locator} is valid and producer-bound."
    schema_id = _task_domain_json_schema_id(locator)
    claim = copy.deepcopy(template)
    claim.update(
        {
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
            "predicate_module_id": "DECLARED_JSON_OUTPUT_V1",
            "predicate_parameters": {
                "canonicalization_policy": "RFC8785",
                "digest_rule": "sha256-exact-bytes",
                "duplicate_key_policy": "REJECT_DUPLICATE_KEYS",
                "locator": locator,
                "producer_command_id": producer,
                "schema_document_locator": "NONE",
                "schema_fragment": "NONE",
                "schema_id": schema_id,
                "schema_resolution_class": "PRODUCT_TASK_DOMAIN_VALIDATOR",
                "schema_resolution_id": schema_id,
                "schema_resolution_sha256": (
                    "BOUND_BY_OUTPUT_CONTENT_REGISTRY_V1"
                ),
                "validator_command_ids": [f"{TASK_ID}.domain_validator.0"],
                "validator_source_paths": ["tools/cmd/validate-task-domain"],
            },
        }
    )
    return claim


def _artifact_for_claim(claim: dict[str, Any]) -> dict[str, Any]:
    module = claim["predicate_module_id"]
    if module == "DECLARED_BYTES_OUTPUT_V1":
        content_kind, schema_id = "BYTES", None
    elif module == "DECLARED_EVIDENCE_ENVELOPE_V1":
        content_kind = "EVIDENCE_ENVELOPE"
        schema_id = "tetra.release.evidence-envelope.v1"
    elif module == "DECLARED_JSON_OUTPUT_V1":
        content_kind = "JSON"
        schema_id = claim["predicate_parameters"]["schema_id"]
    elif module == "DECLARED_TREE_OUTPUT_V1":
        content_kind, schema_id = "TREE", None
    else:
        raise ValidationFailure(f"V69 unsupported output predicate: {module}")
    parameters = claim["predicate_parameters"]
    return {
        "locator": claim["output_locator_ids"][0],
        "content_contract_kind": content_kind,
        "schema_id": schema_id,
        "predicate_module_id": module,
        "predicate_parameters_sha256": hashlib.sha256(
            _json_bytes(parameters, canonical=True)
        ).hexdigest(),
        "validator_command_id": f"{TASK_ID}.domain_validator.0",
    }


def _repair_proof_and_evidence(generation: dict[str, Any]) -> None:
    task = _io_task(generation["task_io"], TASK_ID)
    outputs = task["declared_output_locators"]
    read_inputs = sorted(
        [row["locator"] for row in task["paths"] if row["access"] != "write"],
        key=str.encode,
    )
    _V68._V66._V65._V64._V63._regenerate_input_family(generation, TASK_ID)

    proof = _proof_contract(generation["proof_modules"], TASK_ID)
    manifest = next(
        row
        for row in generation["proof_cases"]["task_case_manifests"]
        if row["task_id"] == TASK_ID
    )
    claims_by_locator = {
        row["output_locator_ids"][0]: row
        for row in proof["done_claims"]
        if row["claim_kind"] == "DECLARED_OUTPUT"
    }
    missing = [locator for locator in outputs if locator not in claims_by_locator]
    if missing != [SYMBOLIC_RECEIPT_PATH]:
        raise ValidationFailure("V69 V1-042S output-proof gap is not exact")
    json_template = next(
        row
        for row in claims_by_locator.values()
        if row["predicate_module_id"] == "DECLARED_JSON_OUTPUT_V1"
    )
    claims_by_locator[SYMBOLIC_RECEIPT_PATH] = _json_output_claim(
        json_template,
        SYMBOLIC_RECEIPT_PATH,
        EVIDENCE_OUTPUT_PRODUCERS[SYMBOLIC_RECEIPT_PATH],
        read_inputs,
    )

    for locator, claim in claims_by_locator.items():
        claim["input_locator_ids"] = copy.deepcopy(read_inputs)
        producer = EVIDENCE_OUTPUT_PRODUCERS.get(locator)
        if producer is not None:
            claim["producer_command_ids"] = [producer]
            claim["predicate_parameters"]["producer_command_id"] = producer
        if locator in DIRECTORY_OUTPUT_PATHS:
            claim["predicate_module_id"] = "DECLARED_TREE_OUTPUT_V1"
            claim["predicate_parameters"] = {
                "digest_rule": "canonical-tree-sha256",
                "locator": locator,
                "producer_command_id": IMPLEMENTATION_PRODUCER_ID,
            }
            claim["producer_command_ids"] = [IMPLEMENTATION_PRODUCER_ID]

    claims = [claims_by_locator[locator] for locator in outputs]
    detail = _graph_task(generation["task_graph"], TASK_ID)["authored_task_detail"]
    aggregate = copy.deepcopy(
        next(
            row
            for row in proof["done_claims"]
            if row["claim_kind"] == "TASK_AGGREGATE"
        )
    )
    aggregate.update(
        {
            "summary": detail["done"],
            "provenance_text_sha256": hashlib.sha256(
                detail["done"].encode("utf-8")
            ).hexdigest(),
            "input_locator_ids": copy.deepcopy(read_inputs),
            "output_locator_ids": copy.deepcopy(outputs),
            "producer_command_ids": sorted(
                {
                    command_id
                    for claim in claims
                    for command_id in claim["producer_command_ids"]
                },
                key=str.encode,
            ),
        }
    )
    aggregate["predicate_parameters"]["required_claim_ids"] = sorted(
        (claim["claim_id"] for claim in claims), key=str.encode
    )
    proof["done_claims"] = [*claims, aggregate]

    output_family = next(
        row
        for row in proof["universal_case_families"]
        if row["family_id"] == "U04-OUTPUT"
    )
    _regenerate_family_cases(TASK_ID, output_family, manifest, outputs)
    for row in manifest["cases"]:
        row["evidence_output_locator_ids"] = copy.deepcopy(outputs)
    for row in proof["domain_failure_cases"]:
        row["evidence_output_locator_ids"] = copy.deepcopy(outputs)

    task["evidence_requirements"] = [
        *(claim["summary"] for claim in claims),
        aggregate["summary"],
    ]
    evidence = _evidence_contract(generation["evidence"], TASK_ID)
    old_requirements = {
        row["claim_id"]: row for row in evidence["task_specific_requirements"]
    }
    template_requirement = next(
        row for row in evidence["task_specific_requirements"]
        if row["artifact_validators"]
    )
    requirements: list[dict[str, Any]] = []
    artifacts: list[dict[str, Any]] = []
    for index, claim in enumerate(claims):
        requirement = copy.deepcopy(
            old_requirements.get(claim["claim_id"], template_requirement)
        )
        artifact = _artifact_for_claim(claim)
        requirement.update(
            {
                "id": f"{TASK_ID}.claim-validator.{index}",
                "claim_id": claim["claim_id"],
                "ordered_command_ids": copy.deepcopy(
                    claim["producer_command_ids"]
                ),
                "artifact_validators": [copy.deepcopy(artifact)],
                "pass_predicate": {
                    "predicate_id": claim["predicate_module_id"],
                    "predicate_parameters": copy.deepcopy(
                        claim["predicate_parameters"]
                    ),
                    "expected_verdict": "PASS",
                    "producer_verdict_visible": False,
                },
            }
        )
        requirements.append(requirement)
        artifacts.append(artifact)

    aggregate_requirement = copy.deepcopy(
        old_requirements[aggregate["claim_id"]]
    )
    aggregate_requirement.update(
        {
            "id": f"{TASK_ID}.claim-validator.{len(claims)}",
            "claim_id": aggregate["claim_id"],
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
        }
    )
    requirements.append(aggregate_requirement)
    evidence["claim_ids"] = [
        *(claim["claim_id"] for claim in claims),
        aggregate["claim_id"],
    ]
    evidence["generated_outputs"] = copy.deepcopy(outputs)
    evidence["evidence_requirements"] = copy.deepcopy(
        task["evidence_requirements"]
    )
    evidence["task_specific_requirements"] = requirements
    dispatch = evidence["validator_dispatch"]
    dispatch["artifact_contracts"] = artifacts
    dispatch["pass_predicate"]["required_claim_ids"] = copy.deepcopy(
        evidence["claim_ids"]
    )


def _repair_control_seal_transaction(root: Path, generation: dict[str, Any]) -> None:
    if (
        hashlib.sha256((root / DECISION_PATH).read_bytes()).hexdigest()
        != DECISION_SHA256
    ):
        raise ValidationFailure("recovered control-seal decision bytes drifted")

    graph = _graph_task(generation["task_graph"], TASK_ID)
    detail = graph["authored_task_detail"]
    files = detail["files"]
    if "E:" + SUCCESSOR_PATH in files or "G:" + SYMBOLIC_RECEIPT_PATH in files:
        raise ValidationFailure("V68 already binds the V69 seccomp repair")
    raw_marker = "G:" + RAW_RECEIPT_PATH
    if files.count(raw_marker) != 1:
        raise ValidationFailure("V68 production receipt marker drifted")
    files.insert(files.index(raw_marker), "G:" + SYMBOLIC_RECEIPT_PATH)
    prior_successor = (
        "E:docs/architecture/"
        "control_seal_seccomp_evidence_ownership_successor_v1.md"
    )
    if files.count(prior_successor) != 1:
        raise ValidationFailure("V68 control-seal successor input drifted")
    files.insert(files.index(prior_successor) + 1, "E:" + SUCCESSOR_PATH)

    if len(detail["focused"]) != 7:
        raise ValidationFailure("V68 focused command inventory drifted")
    compile_text = detail["focused"][4]
    if compile_text.count(RAW_RECEIPT_PATH) != 1:
        raise ValidationFailure("V68 symbolic compile output drifted")
    detail["focused"][4] = compile_text.replace(
        RAW_RECEIPT_PATH, SYMBOLIC_RECEIPT_PATH
    )
    final_verify_text = detail["focused"][6]
    if final_verify_text.count(RAW_RECEIPT_PATH) != 1:
        raise ValidationFailure("V68 final verifier input drifted")
    finalize_text = (
        "go run -buildvcs=false ./tools/cmd/compile-seccomp-policy finalize "
        f"--template {STATIC_OUTPUT_PATHS[1]} --callsite-manifest "
        f"{STATIC_OUTPUT_PATHS[0]} --object-dir {OBJECT_DIRECTORY_PATH} "
        f"--candidate {RESOLVED_OUTPUT_PATHS[0]} "
        f"--worker {RESOLVED_OUTPUT_PATHS[1]} "
        f"--controller {RESOLVED_OUTPUT_PATHS[2]} --symbolic-receipt "
        f"{SYMBOLIC_RECEIPT_PATH} --oracle "
        "scripts/release/v1_0/verify-seccomp-program-v2.py --receipt "
        f"{RAW_RECEIPT_PATH}"
    )
    detail["focused"].insert(6, finalize_text)

    if IMPLEMENTATION_CLAUSE in detail["implement"][2]:
        raise ValidationFailure("V68 already carries the V69 implementation")
    old_forbidden = detail["forbidden"]
    detail["implement"][2] += IMPLEMENTATION_CLAUSE
    detail["forbidden"] = old_forbidden + " " + NEGATIVE_CLAUSE
    detail["done"] += (
        " Symbolic compilation, final-ELF resolution, pinned-kernel "
        "finalization, and independent final verification are separate, ordered "
        "producers. No command overwrites an ancestor receipt."
    )

    task = _io_task(generation["task_io"], TASK_ID)
    paths = {row["locator"]: row for row in task["paths"]}
    raw = paths.get(RAW_RECEIPT_PATH)
    if (
        raw is None
        or raw["access"] != "write"
        or raw.get("output_owner") != TASK_ID
        or raw["availability_phase"] != "evidence"
    ):
        raise ValidationFailure("V68 production receipt ownership drifted")
    if SYMBOLIC_RECEIPT_PATH in paths or SUCCESSOR_PATH in paths:
        raise ValidationFailure("V68 contains a partial V69 path repair")
    task["paths"].extend(
        [_symbolic_receipt_output_path(), _authority_read_path(SUCCESSOR_PATH)]
    )
    task["paths"].sort(key=lambda row: row["locator"].encode("utf-8"))
    task["generated_outputs"] = sorted(
        [*task["generated_outputs"], SYMBOLIC_RECEIPT_PATH], key=str.encode
    )
    task["declared_output_locators"] = sorted(
        [*task["declared_output_locators"], SYMBOLIC_RECEIPT_PATH], key=str.encode
    )

    edges = {row["locator"]: row for row in task["command_output_edges"]}
    if SYMBOLIC_RECEIPT_PATH in edges:
        raise ValidationFailure("V68 already has a symbolic receipt edge")
    edges[SYMBOLIC_RECEIPT_PATH] = _output_edge(
        SYMBOLIC_RECEIPT_PATH, f"{TASK_ID}.tdd.4"
    )
    for locator, producer in EVIDENCE_OUTPUT_PRODUCERS.items():
        if locator not in edges:
            continue
        edges[locator]["producer_command_id"] = producer
    task["command_output_edges"] = [
        edges[locator] for locator in task["declared_output_locators"]
    ]

    command_ids = [row["id"] for row in task["commands"]]
    if len(command_ids) != len(set(command_ids)):
        raise ValidationFailure("V69 command identifiers are not unique")
    commands = {row["id"]: row for row in task["commands"]}
    compile_command = commands[f"{TASK_ID}.tdd.4"]
    _set_option(
        compile_command["argv"],
        "--receipt",
        RAW_RECEIPT_PATH,
        SYMBOLIC_RECEIPT_PATH,
    )
    old_final = commands[f"{TASK_ID}.tdd.6"]
    if old_final["argv"][0:2] != [
        "python3",
        "scripts/release/v1_0/verify-seccomp-program-v2.py",
    ]:
        raise ValidationFailure("V68 final verifier command drifted")
    moved_final = copy.deepcopy(old_final)
    moved_final["id"] = f"{TASK_ID}.tdd.7"
    finalize = copy.deepcopy(old_final)
    finalize["id"] = f"{TASK_ID}.tdd.6"
    finalize["argv"] = [
        "go", "run", "-buildvcs=false", "./tools/cmd/compile-seccomp-policy",
        "finalize", "--template", STATIC_OUTPUT_PATHS[1],
        "--callsite-manifest", STATIC_OUTPUT_PATHS[0],
        "--object-dir", OBJECT_DIRECTORY_PATH,
        "--candidate", RESOLVED_OUTPUT_PATHS[0],
        "--worker", RESOLVED_OUTPUT_PATHS[1],
        "--controller", RESOLVED_OUTPUT_PATHS[2],
        "--symbolic-receipt", SYMBOLIC_RECEIPT_PATH,
        "--oracle", "scripts/release/v1_0/verify-seccomp-program-v2.py",
        "--receipt", RAW_RECEIPT_PATH,
    ]
    command_index = task["commands"].index(old_final)
    task["commands"][command_index:command_index + 1] = [finalize, moved_final]

    names = _semantic_test_names(root)
    if len(names) != 14 or [
        name for name in names if re.search(SEMANTIC_SELECTOR, name)
    ] != names:
        raise ValidationFailure("V69 semantic selector inventory drifted")

    if not task["negative_tests"] or task["negative_tests"][0] != old_forbidden:
        raise ValidationFailure("V68 V1-042S negative contract drifted")
    task["negative_tests"][0] = detail["forbidden"]
    proof = _proof_contract(generation["proof_modules"], TASK_ID)
    first_rule = proof["forbidden_rules"][0]
    if first_rule["summary"] != old_forbidden:
        raise ValidationFailure("V68 V1-042S proof negative drifted")
    first_rule["summary"] = detail["forbidden"]
    first_rule["provenance_text_sha256"] = hashlib.sha256(
        detail["forbidden"].encode("utf-8")
    ).hexdigest()
    evidence = _evidence_contract(generation["evidence"], TASK_ID)
    if (
        not evidence["negative_tests"]
        or evidence["negative_tests"][0] != old_forbidden
    ):
        raise ValidationFailure("V68 V1-042S evidence negative drifted")
    evidence["negative_tests"][0] = detail["forbidden"]

    _repair_proof_and_evidence(generation)
    _refresh_local_output_catalog(generation)


def _repair_producer_lineage(generation: dict[str, Any]) -> None:
    detail = _graph_task(generation["task_graph"], TASK_ID)[
        "authored_task_detail"
    ]
    implementation = detail["implement"][2]
    if implementation.count(OBSOLETE_IMPLEMENTATION_CLAUSE) != 1:
        raise ValidationFailure("V68 obsolete producer binding drifted")
    if implementation.count(ACTIVE_PRODUCER_CLAUSE) != 1:
        raise ValidationFailure("V68 active producer binding drifted")
    detail["implement"][2] = implementation.replace(
        OBSOLETE_IMPLEMENTATION_CLAUSE, ""
    )

    files = detail["files"]
    predecessor_marker = "E:" + PRIOR_SUCCESSOR_PATH
    successor_marker = "E:" + SUCCESSOR_PATH
    if files.count(predecessor_marker) != 1 or successor_marker in files:
        raise ValidationFailure("V68 producer-lineage source boundary drifted")
    files.insert(files.index(predecessor_marker) + 1, successor_marker)

    task = _io_task(generation["task_io"], TASK_ID)
    if any(row["locator"] == SUCCESSOR_PATH for row in task["paths"]):
        raise ValidationFailure("V68 already binds the V69 successor input")
    task["paths"].append(_authority_read_path(SUCCESSOR_PATH))
    task["paths"].sort(key=lambda row: row["locator"].encode("utf-8"))
    _V68._V67._V66._V65._V64._V63._regenerate_input_family(
        generation, TASK_ID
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
        "generation": "product-orchestration-v69",
        "task_case_manifests": [copy.deepcopy(manifest)],
    }

def _build_generation(root: Path) -> dict[str, Any]:
    predecessor = _V68.load_generation(root)
    _V68.validate_generation(root, predecessor)
    generation = _replace(copy.deepcopy(predecessor))
    generation["generation"] = "product-orchestration-v69"
    schema_updates = {
        "task_graph": "tetra.v1.roadmap.task-graph.v69",
        "task_io": "tetra.v1.roadmap.task-io.v69",
        "capabilities": "tetra.v1.external-capabilities.v68",
        "evidence": "tetra.v1.roadmap.evidence-contracts.v68",
        "proof_modules": "tetra.v1.roadmap.proof-registry.v69",
        "proof_cases": GLOBAL_SCHEMA,
        "coverage": "tetra.v1.roadmap.coverage.v69",
        "local_output_catalog": (
            "tetra.v1.roadmap.local-output-contract-catalog.v68"
        ),
    }
    for key, schema in schema_updates.items():
        generation[key].update(
            {"schema": schema, "generation": "product-orchestration-v69"}
        )
    _repair_producer_lineage(generation)
    selector_repair = _BASE._refresh_selector_identities(
        generation["proof_cases"]
    )
    if (
        selector_repair["before"]["case_count"] <= 0
        or selector_repair["after"]["case_count"] != 0
        or selector_repair["changed_case_count"]
        != selector_repair["before"]["case_count"]
    ):
        raise ValidationFailure("V69 versioned selector refresh is incomplete")
    _BASE._recompute_proof_closure(generation)
    generation["scoped_proof_cases"] = _proof_cases_for_v1_023i(generation)

    nodes, edges, order = _PHASE_PROJECTION(generation["task_graph"])
    invalidated = _descendants(nodes, edges, order, SOURCE_PHASE)
    generation["invalidation"] = {
        "schema": "tetra.v1.invalidation-graph.v71",
        "generation": "product-orchestration-v69",
        "phase_nodes": nodes,
        "phase_edges": edges,
        "phase_topological_order": order,
        "phase_node_count": len(nodes),
        "phase_edge_count": len(edges),
        "phase_cycle_count": 0,
        "authority_successor_invalidation": {
            "successor_id": "CONTROL_SEAL_SECCOMP_PRODUCER_LINEAGE_SUCCESSOR_V1",
            "owner_task_id": "V1-100",
            "source_phase_id": SOURCE_PHASE,
            "next_ready_phase_id": NEXT_READY_PHASE,
            "reason": "V1_042S_SECCOMP_PRODUCER_LINEAGE_CONTRADICTION",
            "observed_failure_codes": [
                "V1_042S_OBSOLETE_TDD4_PRODUCTION_BINDING",
                "V1_042S_OBSOLETE_TDD6_FINAL_RECEIPT_BINDING",
                "V1_042S_NORMATIVE_PRODUCER_LINEAGE_CONFLICT",
            ],
            "mismatched_task_ids": [TASK_ID],
            "decision_successor_path": SUCCESSOR_PATH,
            "repaired_authority_locators": list(OUTPUT_ORDER),
            "repaired_contract_fields": [
                "control_seal_authored_producer_lineage",
                "control_seal_obsolete_binding_removal",
                "control_seal_proof_input_closure",
                "control_seal_successor_source_binding",
            ],
            "prior_bootstrap_trust_reusable": True,
            "prior_product_implementation_reusable_outside_invalidation": True,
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
        "scoped_proof_cases": _load(root, SCOPED_PROOF_CASES_PATH),
        "native_authority": manifest["native_authority"],
        "transition_policy": manifest["transition_policy"],
        "promotion_policy": manifest["promotion_policy"],
    }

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
        raise ValidationFailure("WK-EXE-02 product runner ownership drifted")
    for task in generation["task_io"]["tasks"]:
        command = next(
            row for row in task["commands"] if row["class"] == "mutation_runner"
        )
        if command["argv"] != _mutation_argv(task["task_id"]):
            raise ValidationFailure(
                f"{task['task_id']} V69 mutation authority is stale"
            )
        paths = {row["locator"]: row for row in task["paths"]}
        if _BASE.STALE_CORPUS_PATH in paths or not _BASE.EXECUTOR_PATHS.issubset(paths):
            raise ValidationFailure(
                f"{task['task_id']} V69 product runner owner path drifted"
            )

def _validate_proof_closure(root: Path, generation: dict[str, Any]) -> None:
    selector_issues = _BASE._selector_identity_issues(generation)
    if selector_issues:
        raise ValidationFailure(
            "V69 selector identity mismatch: " + ", ".join(selector_issues[:8])
        )
    mismatches = _BASE._proof_ref_mismatches(generation)
    if mismatches:
        raise ValidationFailure(
            "V69 proof-reference closure mismatch: "
            + ", ".join(sorted(set(mismatches)))
        )
    recomputed = copy.deepcopy(generation)
    _BASE._recompute_proof_closure(recomputed)
    for key in ("proof_modules", "proof_cases", "task_io", "evidence"):
        if recomputed[key] != generation[key]:
            raise ValidationFailure(f"V69 {key} digest closure drifted")

    predecessor = _V68.load_generation(root)
    old_manifests = {
        row["task_id"]: row
        for row in predecessor["proof_cases"]["task_case_manifests"]
    }
    current_manifests = {
        row["task_id"]: row
        for row in generation["proof_cases"]["task_case_manifests"]
    }
    old_proof = _proof_contract(predecessor["proof_modules"], TASK_ID)
    current_proof = _proof_contract(generation["proof_modules"], TASK_ID)
    old_families = {
        row["family_id"]: row for row in old_proof["universal_case_families"]
    }
    current_families = {
        row["family_id"]: row
        for row in current_proof["universal_case_families"]
    }
    input_delta = (
        len(current_families["U02-INPUT"]["selector_ids"])
        - len(old_families["U02-INPUT"]["selector_ids"])
    )
    output_delta = (
        len(current_families["U04-OUTPUT"]["selector_ids"])
        - len(old_families["U04-OUTPUT"]["selector_ids"])
    )
    if input_delta != 1 or output_delta != 0:
        raise ValidationFailure("V69 V1-042S selector delta is not exact")
    expected_delta = (
        input_delta * len(current_families["U02-INPUT"]["operator_bindings"])
        + output_delta
        * len(current_families["U04-OUTPUT"]["operator_bindings"])
    )
    if expected_delta != 3:
        raise ValidationFailure("V69 V1-042S proof-case delta is not three")
    for task_id, manifest in current_manifests.items():
        expected = len(old_manifests[task_id]["cases"])
        if task_id == TASK_ID:
            expected += expected_delta
        if len(manifest["cases"]) != expected:
            raise ValidationFailure(
                f"V69 {task_id} proof-case cardinality drifted"
            )
    expected_total = (
        predecessor["proof_cases"]["expanded_case_count"] + expected_delta
    )
    if generation["proof_cases"]["expanded_case_count"] != expected_total:
        raise ValidationFailure("V69 global proof-case cardinality drifted")
    proofs = {
        row["task_id"]: row
        for row in generation["proof_modules"]["proof_contracts"]
    }
    for evidence in generation["evidence"]["contracts"]:
        expected = proofs[evidence["task_id"]]["proof_contract_sha256"]
        actual = evidence["validator_dispatch"]["pass_predicate"][
            "proof_contract_sha256"
        ]
        if actual != expected:
            raise ValidationFailure(
                f"{evidence['task_id']} V69 evidence proof hash mismatch"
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
        or scoped.get("generation") != "product-orchestration-v69"
        or scoped.get("product_task_count") != 1
        or scoped.get("bootstrap_task_count") != 0
        or scoped.get("unified_task_count") != 1
        or scoped.get("expanded_case_count") != len(expected["cases"])
        or scoped.get("task_case_manifests") != [expected]
    ):
        raise ValidationFailure("V69 scoped V1-023I registry drifted")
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
            raise ValidationFailure(f"V69 proof input binding drifted: {locator}")
    command = next(
        row for row in task["commands"] if row["id"] == "V1-023I.domain_validator.0"
    )
    proof_index = command["argv"].index("--proof-cases") + 1
    if command["argv"][proof_index] != SCOPED_PROOF_CASES_PATH:
        raise ValidationFailure("V69 V1-023I command lost scoped registry")

def _validate_successor_contract(
    root: Path, generation: dict[str, Any]
) -> None:
    graph_ids = {
        task["id"]
        for task in generation["task_graph"]["tasks"]
        if "E:" + SUCCESSOR_PATH in task["authored_task_detail"]["files"]
    }
    io_ids = {
        task["task_id"]
        for task in generation["task_io"]["tasks"]
        if any(row["locator"] == SUCCESSOR_PATH for row in task["paths"])
    }
    if graph_ids != {TASK_ID} or io_ids != {TASK_ID}:
        raise ValidationFailure("V69 successor input task set is not exact")
    if (
        hashlib.sha256((root / DECISION_PATH).read_bytes()).hexdigest()
        != DECISION_SHA256
    ):
        raise ValidationFailure("V69 control-seal decision source drifted")

    detail = _graph_task(generation["task_graph"], TASK_ID)[
        "authored_task_detail"
    ]
    required_markers = {
        "E:" + DECISION_PATH,
        "E:" + OLD_RECEIPT_PATH,
        "E:" + PRIOR_SUCCESSOR_PATH,
        "E:" + SUCCESSOR_PATH,
        "G:" + SYMBOLIC_RECEIPT_PATH,
        "G:" + RAW_RECEIPT_PATH,
        "G:" + FINAL_OUTPUT_PATH,
    }
    if (
        not required_markers.issubset(detail["files"])
        or "G:" + OLD_RECEIPT_PATH in detail["files"]
        or IMPLEMENTATION_CLAUSE not in detail["implement"][2]
        or OBSOLETE_IMPLEMENTATION_CLAUSE.strip() in detail["implement"][2]
        or detail["implement"][2].count(ACTIVE_PRODUCER_CLAUSE) != 1
        or NEGATIVE_CLAUSE not in detail["forbidden"]
        or len(detail["focused"]) != 8
        or SYMBOLIC_RECEIPT_PATH not in detail["focused"][4]
        or RAW_RECEIPT_PATH in detail["focused"][4]
        or " finalize " not in detail["focused"][6]
        or RAW_RECEIPT_PATH not in detail["focused"][6]
        or RAW_RECEIPT_PATH not in detail["focused"][7]
    ):
        raise ValidationFailure("V69 V1-042S authored contract drifted")

    task = _io_task(generation["task_io"], TASK_ID)
    paths = {row["locator"]: row for row in task["paths"]}
    old_receipt = paths.get(OLD_RECEIPT_PATH)
    if (
        old_receipt is None
        or old_receipt["access"] != "read"
        or old_receipt.get("output_owner") is not None
        or old_receipt["producer"] != "V1-041P"
        or old_receipt["baseline_producer"] != "V1-041P"
    ):
        raise ValidationFailure("V69 V1-041P evidence envelope is not read-only")
    if (
        paths.get(SYMBOLIC_RECEIPT_PATH) != _symbolic_receipt_output_path()
        or paths.get(RAW_RECEIPT_PATH) != _raw_receipt_output_path()
        or paths.get(PRIOR_SUCCESSOR_PATH)
        != _authority_read_path(PRIOR_SUCCESSOR_PATH)
        or paths.get(SUCCESSOR_PATH) != _authority_read_path(SUCCESSOR_PATH)
        or SYMBOLIC_RECEIPT_PATH not in task["generated_outputs"]
        or SYMBOLIC_RECEIPT_PATH not in task["declared_output_locators"]
        or RAW_RECEIPT_PATH not in task["generated_outputs"]
        or RAW_RECEIPT_PATH not in task["declared_output_locators"]
        or not task["negative_tests"]
        or task["negative_tests"][0] != detail["forbidden"]
    ):
        raise ValidationFailure("V69 V1-042S task-I/O boundary drifted")

    old_owners = {
        row["task_id"]
        for row in generation["task_io"]["tasks"]
        for path in row["paths"]
        if path["locator"] == OLD_RECEIPT_PATH and path.get("output_owner")
    }
    raw_owners = {
        row["task_id"]
        for row in generation["task_io"]["tasks"]
        for path in row["paths"]
        if path["locator"] == RAW_RECEIPT_PATH and path.get("output_owner")
    }
    symbolic_owners = {
        row["task_id"]
        for row in generation["task_io"]["tasks"]
        for path in row["paths"]
        if path["locator"] == SYMBOLIC_RECEIPT_PATH
        and path.get("output_owner")
    }
    if (
        old_owners != {"V1-041P"}
        or symbolic_owners != {TASK_ID}
        or raw_owners != {TASK_ID}
        or len({OLD_RECEIPT_PATH, SYMBOLIC_RECEIPT_PATH, RAW_RECEIPT_PATH}) != 3
    ):
        raise ValidationFailure("V69 seccomp receipt owner sets are not disjoint")

    for locator in STATIC_OUTPUT_PATHS:
        row = paths.get(locator, {})
        if (
            row.get("availability_phase") != "implementation"
            or row.get("consumption_phase") != "implementation"
            or row.get("access") != "write"
            or row.get("output_owner") != TASK_ID
        ):
            raise ValidationFailure(
                f"V69 normative seccomp input phase drifted: {locator}"
            )
    for locator in DIRECTORY_OUTPUT_PATHS:
        row = paths.get(locator, {})
        if (
            row.get("kind") != "directory"
            or row.get("scope") != "recursive"
            or row.get("digest_rule") != "canonical-tree-sha256"
            or row.get("access") != "write"
            or row.get("output_owner") != TASK_ID
        ):
            raise ValidationFailure(
                f"V69 control-seal tree boundary drifted: {locator}"
            )

    commands = {row["id"]: row for row in task["commands"]}
    if commands[f"{TASK_ID}.tdd.0"]["argv"] != [
        "python3",
        "scripts/release/v1_0/verify-control-seal-successor.py",
        "--root",
        ".",
    ]:
        raise ValidationFailure("V69 control-seal verifier root option drifted")
    tdd1 = commands[f"{TASK_ID}.tdd.1"]["argv"]
    if (
        tdd1.count("-run") != 1
        or tdd1[tdd1.index("-run") + 1] != SEMANTIC_SELECTOR
    ):
        raise ValidationFailure("V69 control-seal semantic selector drifted")
    semantic_names = _semantic_test_names(root)
    if (
        len(semantic_names) != 14
        or [name for name in semantic_names if re.search(SEMANTIC_SELECTOR, name)]
        != semantic_names
    ):
        raise ValidationFailure("V69 semantic selector is not exhaustive")
    tdd_ids = [
        row["id"]
        for row in task["commands"]
        if row["id"].startswith(f"{TASK_ID}.tdd.")
    ]
    if tdd_ids != [f"{TASK_ID}.tdd.{index}" for index in range(8)]:
        raise ValidationFailure("V69 evidence command order drifted")
    expected_commands = {
        f"{TASK_ID}.tdd.4": [
            "go",
            "run",
            "-buildvcs=false",
            "./tools/cmd/compile-seccomp-policy",
            "compile",
            "--template",
            STATIC_OUTPUT_PATHS[1],
            "--object-dir",
            OBJECT_DIRECTORY_PATH,
            "--receipt",
            SYMBOLIC_RECEIPT_PATH,
        ],
        f"{TASK_ID}.tdd.5": [
            "go",
            "run",
            "-buildvcs=false",
            "./tools/cmd/compile-seccomp-policy",
            "resolve",
            "--template",
            STATIC_OUTPUT_PATHS[1],
            "--callsite-manifest",
            STATIC_OUTPUT_PATHS[0],
            "--object-dir",
            OBJECT_DIRECTORY_PATH,
            "--output-dir",
            "reports/v1_0/kernel",
        ],
        f"{TASK_ID}.tdd.6": [
            "go",
            "run",
            "-buildvcs=false",
            "./tools/cmd/compile-seccomp-policy",
            "finalize",
            "--template",
            STATIC_OUTPUT_PATHS[1],
            "--callsite-manifest",
            STATIC_OUTPUT_PATHS[0],
            "--object-dir",
            OBJECT_DIRECTORY_PATH,
            "--candidate",
            RESOLVED_OUTPUT_PATHS[0],
            "--worker",
            RESOLVED_OUTPUT_PATHS[1],
            "--controller",
            RESOLVED_OUTPUT_PATHS[2],
            "--symbolic-receipt",
            SYMBOLIC_RECEIPT_PATH,
            "--oracle",
            "scripts/release/v1_0/verify-seccomp-program-v2.py",
            "--receipt",
            RAW_RECEIPT_PATH,
        ],
        f"{TASK_ID}.tdd.7": [
            "python3",
            "scripts/release/v1_0/verify-seccomp-program-v2.py",
            "--compiler-receipt",
            RAW_RECEIPT_PATH,
            "--candidate",
            RESOLVED_OUTPUT_PATHS[0],
            "--worker",
            RESOLVED_OUTPUT_PATHS[1],
            "--controller",
            RESOLVED_OUTPUT_PATHS[2],
            "--output",
            FINAL_OUTPUT_PATH,
        ],
    }
    for command_id, expected_argv in expected_commands.items():
        if commands.get(command_id, {}).get("argv") != expected_argv:
            raise ValidationFailure(
                f"V69 seccomp evidence command drifted: {command_id}"
            )

    edges = {
        row["locator"]: row for row in task["command_output_edges"]
    }
    for locator, producer in EVIDENCE_OUTPUT_PRODUCERS.items():
        if edges.get(locator) != _output_edge(locator, producer):
            raise ValidationFailure(
                f"V69 evidence producer edge drifted: {locator}"
            )

    proof = _proof_contract(generation["proof_modules"], TASK_ID)
    evidence = _evidence_contract(generation["evidence"], TASK_ID)
    claims = {
        row["output_locator_ids"][0]: row
        for row in proof["done_claims"]
        if row["claim_kind"] == "DECLARED_OUTPUT"
    }
    if set(claims) != set(task["declared_output_locators"]):
        raise ValidationFailure("V69 V1-042S output-claim set drifted")
    read_inputs = sorted(
        [row["locator"] for row in task["paths"] if row["access"] != "write"],
        key=str.encode,
    )
    if any(
        row["input_locator_ids"] != read_inputs for row in proof["done_claims"]
    ):
        raise ValidationFailure("V69 V1-042S proof input closure drifted")

    for locator in DIRECTORY_OUTPUT_PATHS:
        claim = claims[locator]
        if (
            claim["predicate_module_id"] != "DECLARED_TREE_OUTPUT_V1"
            or claim["producer_command_ids"] != [IMPLEMENTATION_PRODUCER_ID]
            or claim["predicate_parameters"]
            != {
                "digest_rule": "canonical-tree-sha256",
                "locator": locator,
                "producer_command_id": IMPLEMENTATION_PRODUCER_ID,
            }
        ):
            raise ValidationFailure(
                f"V69 control-seal tree proof drifted: {locator}"
            )
    for locator, producer in EVIDENCE_OUTPUT_PRODUCERS.items():
        claim = claims[locator]
        if (
            claim["producer_command_ids"] != [producer]
            or claim["predicate_parameters"].get("producer_command_id")
            != producer
        ):
            raise ValidationFailure(
                f"V69 evidence output proof owner drifted: {locator}"
            )
    for locator in (SYMBOLIC_RECEIPT_PATH, RAW_RECEIPT_PATH):
        receipt_claim = claims[locator]
        if (
            receipt_claim["predicate_module_id"] != "DECLARED_JSON_OUTPUT_V1"
            or receipt_claim["predicate_parameters"].get("schema_id")
            != _task_domain_json_schema_id(locator)
        ):
            raise ValidationFailure(
                f"V69 compiler receipt schema proof drifted: {locator}"
            )

    requirements = {
        row["claim_id"]: row
        for row in evidence["task_specific_requirements"]
    }
    output_claims = [
        claims[locator] for locator in task["declared_output_locators"]
    ]
    for claim in output_claims:
        requirement = requirements.get(claim["claim_id"])
        if (
            requirement is None
            or requirement["ordered_command_ids"]
            != claim["producer_command_ids"]
            or requirement["artifact_validators"]
            != [_artifact_for_claim(claim)]
            or claim["claim_id"] not in evidence["claim_ids"]
        ):
            raise ValidationFailure(
                "V69 evidence requirement drifted: "
                + claim["output_locator_ids"][0]
            )
    if (
        evidence["generated_outputs"] != task["declared_output_locators"]
        or evidence["validator_dispatch"]["artifact_contracts"]
        != [_artifact_for_claim(claim) for claim in output_claims]
        or not evidence["negative_tests"]
        or evidence["negative_tests"][0] != detail["forbidden"]
    ):
        raise ValidationFailure("V69 V1-042S evidence closure drifted")

    families = {
        row["family_id"]: row for row in proof["universal_case_families"]
    }
    if (
        families["U02-INPUT"]["selector_ids"] != read_inputs
        or families["U04-OUTPUT"]["selector_ids"]
        != task["declared_output_locators"]
    ):
        raise ValidationFailure("V69 V1-042S mutation selector closure drifted")
    first_rule = proof["forbidden_rules"][0]
    if (
        first_rule["summary"] != detail["forbidden"]
        or first_rule["provenance_text_sha256"]
        != hashlib.sha256(detail["forbidden"].encode("utf-8")).hexdigest()
    ):
        raise ValidationFailure("V69 V1-042S negative proof closure drifted")

    catalog = {
        (row["task_id"], row["locator"]): row
        for row in generation["local_output_catalog"]["rows"]
    }
    for locator in STATIC_OUTPUT_PATHS:
        if catalog.get((TASK_ID, locator), {}).get(
            "availability_phase"
        ) != "implementation":
            raise ValidationFailure(
                f"V69 normative seccomp catalog phase drifted: {locator}"
            )
    for locator in DIRECTORY_OUTPUT_PATHS:
        if catalog.get((TASK_ID, locator), {}).get(
            "content_contract_kind"
        ) != "TREE":
            raise ValidationFailure(
                f"V69 control-seal tree catalog drifted: {locator}"
            )
    for locator in (SYMBOLIC_RECEIPT_PATH, RAW_RECEIPT_PATH, FINAL_OUTPUT_PATH):
        row = catalog.get((TASK_ID, locator), {})
        if row.get("content_contract_kind") != "BYTES":
            raise ValidationFailure(
                f"V69 control-seal receipt catalog drifted: {locator}"
            )

    _V68._validate_successor_contract(root, generation)

def validate_generation(root: Path, generation: dict[str, Any]) -> None:
    if (
        hashlib.sha256((root / V68_POINTER).read_bytes()).hexdigest()
        != V68_POINTER_SHA256
    ):
        raise ValidationFailure("immutable Product V68 predecessor drift")
    if generation.get("generation") != "product-orchestration-v69":
        raise ValidationFailure("V69 generation identity mismatch")
    expected_schemas = {
        "task_graph": "tetra.v1.roadmap.task-graph.v69",
        "task_io": "tetra.v1.roadmap.task-io.v69",
        "capabilities": "tetra.v1.external-capabilities.v68",
        "evidence": "tetra.v1.roadmap.evidence-contracts.v68",
        "proof_modules": "tetra.v1.roadmap.proof-registry.v69",
        "proof_cases": GLOBAL_SCHEMA,
        "coverage": "tetra.v1.roadmap.coverage.v69",
        "local_output_catalog": (
            "tetra.v1.roadmap.local-output-contract-catalog.v68"
        ),
    }
    for key, schema in expected_schemas.items():
        if generation[key].get("schema") != schema:
            raise ValidationFailure(f"V69 {key} schema mismatch")
        if generation[key].get("generation") != "product-orchestration-v69":
            raise ValidationFailure(f"V69 {key} generation mismatch")
    encoded = json.dumps(generation, ensure_ascii=False, sort_keys=True)
    stale = [
        old
        for old, new in _PATH_REPLACEMENTS.items()
        if old != new and old in encoded
    ]
    if stale:
        raise ValidationFailure(
            "stale V68 authority locator remains: " + ", ".join(stale)
        )
    _validate_proof_closure(root, generation)
    _validate_runner_ownership(generation)
    _validate_scoped_registry(generation)
    _validate_successor_contract(root, generation)
    try:
        _V68._V67._V66._V65._V64._validate_repair(generation)
        _V68._V67._V66._V65._V64._V63._validate_affected_tasks(generation)
        _V68._V67._V66._V65._V64._V63._V62._validate_v1_042_contract(generation)
    except RuntimeError as error:
        raise ValidationFailure(str(error)) from error

    nodes, edges, order = _PHASE_PROJECTION(generation["task_graph"])
    descendants = _descendants(nodes, edges, order, SOURCE_PHASE)
    invalidation = generation["invalidation"]
    successor = invalidation.get("authority_successor_invalidation", {})
    if (
        invalidation.get("schema") != "tetra.v1.invalidation-graph.v71"
        or invalidation.get("generation") != "product-orchestration-v69"
        or invalidation.get("phase_nodes") != nodes
        or invalidation.get("phase_edges") != edges
        or invalidation.get("phase_topological_order") != order
        or invalidation.get("phase_node_count") != len(nodes)
        or invalidation.get("phase_edge_count") != len(edges)
        or invalidation.get("phase_cycle_count") != 0
        or successor.get("successor_id")
        != "CONTROL_SEAL_SECCOMP_PRODUCER_LINEAGE_SUCCESSOR_V1"
        or successor.get("owner_task_id") != "V1-100"
        or successor.get("source_phase_id") != SOURCE_PHASE
        or successor.get("next_ready_phase_id") != NEXT_READY_PHASE
        or successor.get("reason")
        != "V1_042S_SECCOMP_PRODUCER_LINEAGE_CONTRADICTION"
        or successor.get("observed_failure_codes")
        != [
            "V1_042S_OBSOLETE_TDD4_PRODUCTION_BINDING",
            "V1_042S_OBSOLETE_TDD6_FINAL_RECEIPT_BINDING",
            "V1_042S_NORMATIVE_PRODUCER_LINEAGE_CONFLICT",
        ]
        or successor.get("mismatched_task_ids") != [TASK_ID]
        or successor.get("decision_successor_path") != SUCCESSOR_PATH
        or successor.get("repaired_authority_locators")
        != list(OUTPUT_ORDER)
        or successor.get("repaired_contract_fields")
        != [
            "control_seal_authored_producer_lineage",
            "control_seal_obsolete_binding_removal",
            "control_seal_proof_input_closure",
            "control_seal_successor_source_binding",
        ]
        or successor.get("prior_bootstrap_trust_reusable") is not True
        or successor.get(
            "prior_product_implementation_reusable_outside_invalidation"
        )
        is not True
        or successor.get("prior_product_evidence_reusable") is not False
        or successor.get("invalidated_phase_ids") != descendants
        or successor.get("invalidated_phase_count") != len(descendants)
    ):
        raise ValidationFailure("V69 successor invalidation closure mismatch")
    for retained in (
        "V1-023I#implementation",
        "V1-032R#implementation",
        "V1-040#implementation",
        "V1-041#implementation",
        "V1-042#implementation",
        "V1-076A#implementation",
    ):
        if retained in descendants:
            raise ValidationFailure(f"V69 invalidated retained phase {retained}")

def readiness_report(root: Path, generation: dict[str, Any]) -> dict[str, Any]:
    validate_generation(root, generation)
    invalidated = generation["invalidation"][
        "authority_successor_invalidation"
    ]["invalidated_phase_ids"]
    proof = _proof_contract(generation["proof_modules"], TASK_ID)
    return {
        "ready_phase_count": 1,
        "repository_local_phase_ids": [NEXT_READY_PHASE],
        "proof_ref_mismatch_count": len(
            _BASE._proof_ref_mismatches(generation)
        ),
        "selector_identity_mismatch_count": len(
            _BASE._selector_identity_issues(generation)
        ),
        "v1_042s_expanded_proof_case_count": proof["expanded_case_count"],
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
        "# Tetra v1 Product Orchestration V69 seccomp producer-lineage repair\n\n"
        "V69 preserves immutable V68 and completed work outside the V1-042S "
        "descendant closure. It removes only the superseded sentence that still "
        "assigned a production receipt to tdd.4 and the final receipt to tdd.6. "
        "The sole normative lineage now assigns symbolic compilation to tdd.4, "
        "final-ELF resolution to tdd.5, pinned-kernel production finalization "
        "to tdd.6, and independent final verification to tdd.7. Commands, "
        "outputs, negative contracts, and completed predecessor work remain "
        "unchanged. Reintroducing the obsolete prose or projecting only part "
        "of this successor remains forbidden.\n"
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
        "schema": "tetra.v1.roadmap-authority-registry.v69",
        "generation": "product-orchestration-v69",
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
        "schema": "tetra.v1.roadmap.output-content-registry.v68",
        "generation": "product-orchestration-v69",
        "rows": output_rows,
        "row_count": len(output_rows),
    })
    values[OUTPUT_ORDER[12]] = _appendix().encode("utf-8")
    values[SCOPED_PROOF_CASES_PATH] = _json_bytes(generation["scoped_proof_cases"])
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
        "schema": "tetra.v1.roadmap.generation-closure.v67",
        "generation": "product-orchestration-v69",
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
        b"tetra-product-orchestration-v69\0"
        + b"".join(
            bytes.fromhex(row["sha256"])
            for row in [*content_rows, *source_rows]
        )
    ).hexdigest()
    transition = copy.deepcopy(generation["transition_policy"])
    transition.update({
        "authority_repair_owner_task_id": "V1-100",
        "authority_repair_ready_phase_id": NEXT_READY_PHASE,
        "authority_repair_root_phase_ids": [SOURCE_PHASE],
        "prior_bootstrap_trust_reusable": True,
        "prior_product_implementation_reusable_outside_invalidation": True,
        "prior_product_evidence_reusable": False,
    })
    values[ACTIVE_POINTER] = _json_bytes({
        "schema": "tetra.v1.authority-manifest.v69",
        "manifest_version": 69,
        "generation": "product-orchestration-v69",
        "active": True,
        "predecessor": {
            "path": V68_POINTER,
            "sha256": V68_POINTER_SHA256,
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
        raise ValidationFailure("partial or reordered V69 generation")
    manifest = json.loads(outputs[ACTIVE_POINTER])
    for path, row in zip(OUTPUT_ORDER[:-1], manifest["content_rows"], strict=True):
        if row != {
            "path": path,
            "bytes_u64": str(len(outputs[path])),
            "sha256": hashlib.sha256(outputs[path]).hexdigest(),
        }:
            raise ValidationFailure(f"mixed or stale V69 member: {path}")
    for path, row in zip(SOURCE_PATHS, manifest["source_rows"], strict=True):
        payload = (root / path).read_bytes()
        if row != {
            "path": path,
            "bytes_u64": str(len(payload)),
            "sha256": hashlib.sha256(payload).hexdigest(),
        }:
            raise ValidationFailure(f"V69 renderer source binding drift: {path}")
    if outputs[ACTIVE_POINTER] != _json_bytes(manifest, canonical=True):
        raise ValidationFailure("V69 active manifest is not canonical JSON")

def _matches_output(path: Path, expected: bytes) -> bool:
    return _V68._matches_output(path, expected)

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
                "authoritative V69 successor differs: " + ", ".join(stale)
            )
        del outputs
        gc.collect()
        generation = load_generation(root)
        validate_generation(root, generation)
        readiness_report(root, generation)
        return {"mode": "check", "status": "current", "output_count": output_count}
    journal = root / JOURNAL
    if journal.exists():
        raise ValidationFailure("pending V69 transaction requires manual audit")
    stage = Path(
        tempfile.mkdtemp(prefix=".product-orchestration-v69-stage-", dir=root)
    )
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
                "published V69 member differs: " + ", ".join(stale)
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
        description="Product Orchestration V69 control-seal successor renderer"
    )
    modes = parser.add_mutually_exclusive_group()
    modes.add_argument("--check", action="store_true")
    modes.add_argument("--write", action="store_true")
    options = parser.parse_args(arguments)
    try:
        result = run(ROOT, write=options.write)
    except (
        ValidationFailure, OSError, KeyError, StopIteration, TypeError, ValueError
    ) as error:
        print(f"product-orchestration-v69: {error}", file=os.sys.stderr)
        return 1
    print(json.dumps(result, sort_keys=True))
    return 0

if __name__ == "__main__":
    raise SystemExit(main())
