#!/usr/bin/env python3
"""Publish V37 with the current V1-032R runtime-trust contract."""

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
    """The V37 successor is partial, stale, or authority-incompatible."""


ROOT = Path(__file__).resolve().parents[3]
V36_MODULE_PATH = ROOT / "scripts/release/v1_0/product_orchestration_v36.py"
V36_POINTER = "docs/contracts/release/v1-authority-manifest.v36.json"
V36_POINTER_SHA256 = (
    "75b91ab4165da392e60103bcd10ced32e7ab0d7b0665673998f84a60678b04ca"
)
LEGACY_RUNTIME_SCHEMA = "docs/schemas/tetra.runtime-object-manifest.v1.schema.json"
LEGACY_RUNTIME_INVENTORY = "reports/v1_0/compiler/runtime-object-manifest.json"
RTM_GENERATOR = "tools/cmd/generate-runtime-object-trust-manifest"
RTM_VALIDATOR = "tools/cmd/validate-runtime-object-trust-manifest"
RTM_INVENTORY_SCHEMA = (
    "docs/schemas/tetra.runtime-object-trust-manifest.v1.schema.json"
)
RTM_EVIDENCE_SCHEMA = (
    "docs/schemas/tetra.runtime-object-trust-evidence.v1.schema.json"
)
RTM_INVENTORY = "docs/contracts/runtime/runtime-object-trust-manifest.v1.json"
RTM_LINK_STANDALONE = "docs/contracts/runtime/rtm-link-standalone-v1.json"
RTM_LINK_COMBINED = "docs/contracts/runtime/rtm-link-combined-v1.json"
IMPLEMENTATION_PRODUCER = "V1-032R.implementation_producer.0"
RTM_OUTPUTS = (
    RTM_GENERATOR,
    RTM_VALIDATOR,
    RTM_INVENTORY_SCHEMA,
    RTM_EVIDENCE_SCHEMA,
    RTM_INVENTORY,
)
RTM_EVIDENCE_OUTPUTS = (RTM_LINK_STANDALONE, RTM_LINK_COMBINED)


def _load_v36_module():
    spec = importlib.util.spec_from_file_location(
        "tetra_product_orchestration_v36_for_v37", V36_MODULE_PATH
    )
    if spec is None or spec.loader is None:
        raise ValidationFailure("Product Orchestration V36 renderer is unavailable")
    module = importlib.util.module_from_spec(spec)
    spec.loader.exec_module(module)
    return module


_V36 = _load_v36_module()
_PHASE_PROJECTION = _V36._PHASE_PROJECTION
_DIGESTS = _V36._DIGESTS

OUTPUT_ORDER = (
    "docs/contracts/release/v1-roadmap-task-graph.v37.json",
    "docs/contracts/release/v1-roadmap-task-io.v37.json",
    "docs/contracts/release/v1-external-capabilities.v36.json",
    "docs/contracts/release/v1-roadmap-evidence-contracts.v36.json",
    "docs/contracts/release/v1-roadmap-proof-modules.v37.json",
    "docs/contracts/release/v1-roadmap-proof-cases.v37.json",
    "docs/contracts/release/v1-roadmap-invalidation-dag.v37.json",
    "docs/contracts/release/v1-roadmap-coverage.v37.json",
    "docs/contracts/release/v1-roadmap-local-output-catalog.v36.json",
    "docs/contracts/release/v1-roadmap-authority-registry.v36.json",
    "docs/contracts/release/v1-roadmap-output-content-registry.v36.json",
    "docs/contracts/release/v1-roadmap-generation-closure.v35.json",
    "docs/plans/2026-08-09-tetra-v1-product-orchestration-v37-v1-032r-rtm-contract.md",
    "docs/contracts/release/v1-authority-manifest.v37.json",
)
ACTIVE_POINTER = OUTPUT_ORDER[-1]
SOURCE_PATHS = (
    V36_POINTER,
    "scripts/release/v1_0/product_orchestration_v36.py",
    "scripts/release/v1_0/validate-v1-roadmap-v36.py",
    (
        "tools/scriptstest/release_v10/"
        "product_orchestration_v36_v1_032r_output_phase_test.py"
    ),
    "docs/architecture/runtime_object_trust_manifest_v1.md",
    "scripts/release/v1_0/product_orchestration_v37.py",
    "scripts/release/v1_0/validate-v1-roadmap-v37.py",
    (
        "tools/scriptstest/release_v10/"
        "product_orchestration_v37_v1_032r_rtm_contract_test.py"
    ),
)
JOURNAL = ".product-orchestration-v37-transaction.json"
_PATH_REPLACEMENTS = dict(zip(_V36.OUTPUT_ORDER, OUTPUT_ORDER, strict=True))


def _json_bytes(value: Any, *, canonical: bool = False) -> bytes:
    return _V36._json_bytes(value, canonical=canonical)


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
        ("product-orchestration-v36", "product-orchestration-v37"),
        ("tetra.v1.roadmap.task-graph.v36", "tetra.v1.roadmap.task-graph.v37"),
        ("tetra.v1.roadmap.task-io.v36", "tetra.v1.roadmap.task-io.v37"),
        ("tetra.v1.external-capabilities.v35", "tetra.v1.external-capabilities.v36"),
        (
            "tetra.v1.roadmap.evidence-contracts.v35",
            "tetra.v1.roadmap.evidence-contracts.v36",
        ),
        ("tetra.v1.roadmap.proof-registry.v36", "tetra.v1.roadmap.proof-registry.v37"),
        (
            "tetra.v1.roadmap.proof-case-manifest.v36",
            "tetra.v1.roadmap.proof-case-manifest.v37",
        ),
        ("tetra.v1.invalidation-graph.v38", "tetra.v1.invalidation-graph.v39"),
        ("tetra.v1.roadmap.coverage.v36", "tetra.v1.roadmap.coverage.v37"),
        (
            "tetra.v1.roadmap.local-output-contract-catalog.v35",
            "tetra.v1.roadmap.local-output-contract-catalog.v36",
        ),
    )
    for old, new in replacements:
        value = value.replace(old, new)
    return value


def _task(container: dict[str, Any], task_id: str) -> dict[str, Any]:
    return next(row for row in container["tasks"] if row["task_id"] == task_id)


def _graph_task(container: dict[str, Any], task_id: str) -> dict[str, Any]:
    return next(row for row in container["tasks"] if row["id"] == task_id)


def _proof_contract(container: dict[str, Any], task_id: str) -> dict[str, Any]:
    return next(row for row in container["proof_contracts"] if row["task_id"] == task_id)


def _case_manifest(container: dict[str, Any], task_id: str) -> dict[str, Any]:
    return next(
        row for row in container["task_case_manifests"] if row["task_id"] == task_id
    )


def _evidence_contract(container: dict[str, Any], task_id: str) -> dict[str, Any]:
    return next(row for row in container["contracts"] if row["task_id"] == task_id)


def _descendants(
    nodes: list[dict[str, Any]],
    edges: list[dict[str, Any]],
    order: list[str],
    source: str,
) -> list[str]:
    node_ids = {row["node_id"] for row in nodes}
    if source not in node_ids:
        raise ValidationFailure("V37 invalidation source is absent")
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
        OUTPUT_ORDER[5],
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


def _output_claim(
    template: dict[str, Any], locator: str, producer: str, kind: str,
) -> dict[str, Any]:
    summary = f"Exact declared output {locator} is valid and producer-bound."
    claim = copy.deepcopy(template)
    claim.update({
        "claim_id": (
            "TASK.V1-032R.OUTPUT."
            + hashlib.sha256(locator.encode("utf-8")).hexdigest()
        ),
        "summary": summary,
        "provenance_text_sha256": hashlib.sha256(summary.encode()).hexdigest(),
        "producer_command_ids": [producer],
        "output_locator_ids": [locator],
    })
    if kind == "TREE":
        claim.update({
            "predicate_module_id": "DECLARED_TREE_OUTPUT_V1",
            "predicate_parameters": {
                "digest_rule": "canonical-tree-sha256",
                "locator": locator,
                "producer_command_id": producer,
            },
        })
        return claim
    if kind == "BYTES":
        claim.update({
            "predicate_module_id": "DECLARED_BYTES_OUTPUT_V1",
            "predicate_parameters": {
                "digest_rule": "sha256-exact-bytes",
                "locator": locator,
                "producer_command_id": producer,
            },
        })
        return claim
    schema_locator = (
        locator if locator in (RTM_INVENTORY_SCHEMA, RTM_EVIDENCE_SCHEMA)
        else RTM_INVENTORY_SCHEMA if locator == RTM_INVENTORY
        else RTM_EVIDENCE_SCHEMA
    )
    schema_id = (
        "https://json-schema.org/draft/2020-12/schema"
        if locator in (RTM_INVENTORY_SCHEMA, RTM_EVIDENCE_SCHEMA)
        else (
            "https://tetra-lang.dev/schemas/"
            "tetra.runtime-object-trust-manifest.v1.schema.json"
            if locator == RTM_INVENTORY
            else (
                "https://tetra-lang.dev/schemas/"
                "tetra.runtime-object-trust-evidence.v1.schema.json"
            )
        )
    )
    schema_document_locator = locator if schema_id.startswith(
        "https://json-schema.org/"
    ) else schema_locator
    schema_resolution_class = (
        "DRAFT202012_SCHEMA_DOCUMENT"
        if schema_document_locator == locator
        else "PRODUCT_SCHEMA_DOCUMENT"
    )
    schema_resolution_id = (
        "tetra.p74.exact-draft2020-12-engine.v1"
        if schema_document_locator == locator
        else schema_id
    )
    claim.update({
        "predicate_module_id": "DECLARED_JSON_OUTPUT_V1",
        "predicate_parameters": {
            "canonicalization_policy": "RFC8785",
            "digest_rule": "sha256-exact-bytes",
            "duplicate_key_policy": "REJECT_DUPLICATE_KEYS",
            "locator": locator,
            "producer_command_id": producer,
            "schema_document_locator": schema_document_locator,
            "schema_fragment": "#",
            "schema_id": schema_id,
            "schema_resolution_class": schema_resolution_class,
            "schema_resolution_id": schema_resolution_id,
            "schema_resolution_sha256": "BOUND_BY_OUTPUT_CONTENT_REGISTRY_V1",
            "validator_command_ids": ["V1-032R.domain_validator.0"],
            "validator_source_paths": (
                [
                    "scripts/release/v1_0/p74_exact_draft202012_v1.py",
                    "tools/cmd/validate-task-domain",
                ]
                if schema_document_locator == locator
                else ["tools/cmd/validate-task-domain"]
            ),
        },
    })
    return claim


def _repair_v1_032r_rtm_contract(generation: dict[str, Any]) -> None:
    graph = _graph_task(generation["task_graph"], "V1-032R")
    detail = graph["authored_task_detail"]
    implementation = detail["implement"][2]
    stale_layout = (
        "For linux-x64 only, emit the immutable 256-byte lifecycle profile "
        "plus the dedicated zero-filled 790,528-byte RW/NX ELF NOBITS extent "
        "containing authority256 and storage788416."
    )
    if stale_layout not in implementation:
        raise ValidationFailure("V36 superseded V1-032R lifecycle layout is absent")
    current_layout = (
        "For linux-x64 only, emit the exact 256-byte lifecycle profile and "
        "512-byte teardown configuration in RData, plus three page-disjoint "
        "zero-filled RW/NX ELF NOBITS objects with a 527,168-byte combined "
        "logical extent and 536,576-byte combined page extent: a 4,096-byte "
        "control page containing authority256 and mutable192, a 4,096-byte "
        "evidence page with logical extent 1,344, and a 528,384-byte PlanV5 "
        "extent with logical extent 525,376."
    )
    implementation = implementation.replace(stale_layout, current_layout)
    implementation = implementation.replace(
        "Ordinary TOBJ, cache and LTO inputs may never name those three "
        "reserved symbols.",
        "Ordinary TOBJ, cache and LTO inputs may never name any of the eight "
        "permanently reserved lifecycle symbols.",
    )
    trust_anchor = (
        "Only internally generated memrt/coordinator objects whose complete "
        "bytes and sorted privileged relocation sites match the TD-003-RTM "
        "manifest receive linker-injected access; module names and requirement "
        "bits are not provenance."
    )
    trust_replacement = (
        "Embed and verify at compiler startup the exact binary RTM ABI with a "
        "192-byte header, four 448-byte Linux entries, and 112-byte privileged "
        "sites, plus 192-byte zero-entry denial manifests for every non-Linux "
        "target. Create exactly two unexported single-use role permits per "
        "invocation, bind each permit to its marker pointer, target, profile, "
        "role and manifest entry, and consume and place the provider and "
        "coordinator units exactly once before closing the registry. Only "
        "internally generated memrt/coordinator objects whose complete private "
        "pre-injection TOBJ bytes, sections, table, ordinary relocations, "
        "declaration, closed targets and sorted privileged sites match the "
        "TD-003-RTM manifest receive linker-injected access; module names, "
        "requirement bits, matching bytes without the exact permit, cache "
        "origin and serialized fields are not provenance."
    )
    if trust_anchor not in implementation:
        raise ValidationFailure("V36 V1-032R RTM trust anchor is absent")
    implementation = implementation.replace(trust_anchor, trust_replacement)
    detail["implement"][2] = implementation
    detail["done"] = detail["done"].replace(
        "Linux-x64 lifecycle NOBITS bytes start zero, non-Linux lifecycle "
        "inputs reject, capability-union digests match exact emitted bytes, "
        "and only a manifest-authenticated internal object can receive a "
        "privileged lifecycle relocation.",
        "Linux-x64 emits three disjoint zero-start NOBITS VMAs with exact "
        "527,168 logical and 536,576 page-extent bytes; every non-Linux target "
        "uses an exact zero-entry denial RTM. Capability-union digests match "
        "exact emitted bytes, both same-profile trusted roles consume distinct "
        "single-use permits and placements, and only a manifest-authenticated "
        "private internal unit can receive a privileged lifecycle relocation.",
    )

    obsolete_authored = {
        "N:compiler/internal/linker/runtime_object_manifest_v1.go",
        "N:compiler/internal/linker/runtime_object_manifest_v1_test.go",
        f"N:{LEGACY_RUNTIME_SCHEMA}",
        f"G:{LEGACY_RUNTIME_INVENTORY}",
    }
    authored = detail["files"]
    if not obsolete_authored.issubset(set(authored)):
        raise ValidationFailure("V36 legacy RTM authored outputs are incomplete")
    detail["files"] = [row for row in authored if row not in obsolete_authored]
    detail["files"].extend([
        "N:compiler/internal/runtimeobjecttrust/manifest.go",
        "G:compiler/internal/runtimeobjecttrust/generated_linux_x64_v1.go",
        "G:compiler/internal/runtimeobjecttrust/generated_denials_v1.go",
        "N:compiler/internal/linker/linkcore/runtime_trust.go",
        "N:compiler/internal/linker/linkcore/runtime_trust_test.go",
        "N:compiler/internal/buildruntime/runtime_trusted_units.go",
        "N:compiler/testdata/runtime_object_trust",
        f"N:{RTM_GENERATOR}",
        f"N:{RTM_VALIDATOR}",
        f"N:{RTM_INVENTORY_SCHEMA}",
        f"N:{RTM_EVIDENCE_SCHEMA}",
        f"G:{RTM_INVENTORY}",
        f"G:{RTM_LINK_STANDALONE}",
        f"G:{RTM_LINK_COMBINED}",
    ])

    task = _task(generation["task_io"], "V1-032R")
    obsolete_outputs = {
        "compiler/internal/linker/runtime_object_manifest_v1.go",
        "compiler/internal/linker/runtime_object_manifest_v1_test.go",
        LEGACY_RUNTIME_SCHEMA,
        LEGACY_RUNTIME_INVENTORY,
    }
    existing_paths = {row["locator"] for row in task["paths"]}
    if not obsolete_outputs.issubset(existing_paths):
        raise ValidationFailure("V36 legacy RTM task-I/O outputs are incomplete")
    task["paths"] = [
        row for row in task["paths"] if row["locator"] not in obsolete_outputs
    ]
    for locator in (RTM_GENERATOR, RTM_VALIDATOR):
        task["paths"].append({
            "locator": locator,
            "kind": "directory",
            "role": "new",
            "scope": "recursive",
            "access": "write",
            "producer": "V1-032R",
            "baseline_producer": None,
            "output_owner": "V1-032R",
            "producer_closure": ["V1-032R"],
            "baseline_state": "must_be_absent",
            "digest_rule": "canonical-tree-sha256",
            "availability_phase": "implementation",
            "consumption_phase": "implementation",
        })
    for locator in (RTM_INVENTORY_SCHEMA, RTM_EVIDENCE_SCHEMA):
        task["paths"].append({
            "locator": locator,
            "kind": "file",
            "role": "new",
            "scope": "exact",
            "access": "write",
            "producer": "V1-032R",
            "baseline_producer": None,
            "output_owner": "V1-032R",
            "producer_closure": ["V1-032R"],
            "baseline_state": "must_be_absent",
            "digest_rule": "sha256-exact-bytes",
            "availability_phase": "implementation",
            "consumption_phase": "implementation",
        })
    for locator, phase in (
        (RTM_INVENTORY, "implementation"),
        (RTM_LINK_STANDALONE, "evidence"),
        (RTM_LINK_COMBINED, "evidence"),
    ):
        task["paths"].append({
            "locator": locator,
            "kind": "file",
            "role": "generated",
            "scope": "exact",
            "access": "write",
            "producer": "V1-032R",
            "baseline_producer": "V1-032R",
            "output_owner": "V1-032R",
            "producer_closure": ["V1-032R"],
            "baseline_state": "producer_owned",
            "digest_rule": "sha256-exact-bytes",
            "availability_phase": phase,
            "consumption_phase": phase,
        })
    task["paths"].sort(key=lambda row: row["locator"].encode())

    outputs = [
        locator for locator in task["declared_output_locators"]
        if locator not in obsolete_outputs
    ]
    outputs.extend((*RTM_OUTPUTS, *RTM_EVIDENCE_OUTPUTS))
    task["declared_output_locators"] = sorted(set(outputs), key=str.encode)
    edges = {
        row["locator"]: row for row in task["command_output_edges"]
        if row["locator"] not in obsolete_outputs
    }
    for locator in RTM_OUTPUTS:
        edges[locator] = {
            "locator": locator,
            "producer_command_id": IMPLEMENTATION_PRODUCER,
            "transform_index": 0,
            "publication_boundary": "PRIVATE_STAGE_BEFORE_INTEGRATION",
        }
    for locator, producer in (
        (RTM_LINK_STANDALONE, "V1-032R.producer.1"),
        (RTM_LINK_COMBINED, "V1-032R.producer.2"),
    ):
        edges[locator] = {
            "locator": locator,
            "producer_command_id": producer,
            "transform_index": 0,
            "publication_boundary": "PRIVATE_STAGE_BEFORE_INTEGRATION",
        }
    task["command_output_edges"] = [
        edges[locator] for locator in task["declared_output_locators"]
    ]

    commands = {row["id"]: row for row in task["commands"]}
    if "V1-032R.producer.1" in commands or "V1-032R.producer.2" in commands:
        raise ValidationFailure("V36 already contains RTM link evidence producers")
    insert_at = next(
        index for index, row in enumerate(task["commands"])
        if row["id"] == "V1-032R.domain_validator.0"
    )
    producers = []
    for suffix, profile, env_name, output in (
        ("1", "standalone", "TETRA_STANDALONE_OUTPUT", RTM_LINK_STANDALONE),
        ("2", "kernel-combined", "TETRA_COMBINED_OUTPUT", RTM_LINK_COMBINED),
    ):
        producers.append({
            "class": "producer",
            "shell": False,
            "argv": [
                "go", "run", "-buildvcs=false",
                "./tools/cmd/validate-runtime-object-trust-manifest",
                "--inventory", RTM_INVENTORY,
                "--binary", "${" + env_name + "}",
                "--target", "linux-x64",
                "--profile", profile,
                "--evidence", output,
            ],
            "environment": {},
            "environment_refs": [env_name],
            "cwd_ref": "task_worktree",
            "expected_exit": [0],
            "timeout_seconds": 3600,
            "id": f"V1-032R.producer.{suffix}",
            "execution_phase": "evidence",
            "required_capability_ids": [],
        })
    task["commands"][insert_at:insert_at] = producers

    proof = _proof_contract(generation["proof_modules"], "V1-032R")
    existing_claims = {
        row["output_locator_ids"][0]: row
        for row in proof["done_claims"]
        if row["claim_kind"] == "DECLARED_OUTPUT"
        and row["output_locator_ids"][0] not in obsolete_outputs
    }
    tree_template = next(
        row for row in existing_claims.values()
        if row["predicate_module_id"] == "DECLARED_TREE_OUTPUT_V1"
    )
    bytes_template = next(
        row for row in existing_claims.values()
        if row["predicate_module_id"] == "DECLARED_BYTES_OUTPUT_V1"
    )
    json_template = next(
        row for row in proof["done_claims"]
        if row["claim_kind"] == "DECLARED_OUTPUT"
        and row["predicate_module_id"] == "DECLARED_JSON_OUTPUT_V1"
    )
    output_kinds = {
        RTM_GENERATOR: "TREE",
        RTM_VALIDATOR: "TREE",
        RTM_INVENTORY_SCHEMA: "JSON",
        RTM_EVIDENCE_SCHEMA: "JSON",
        RTM_INVENTORY: "JSON",
        RTM_LINK_STANDALONE: "JSON",
        RTM_LINK_COMBINED: "JSON",
    }
    producer_by_output = {
        **{locator: IMPLEMENTATION_PRODUCER for locator in RTM_OUTPUTS},
        RTM_LINK_STANDALONE: "V1-032R.producer.1",
        RTM_LINK_COMBINED: "V1-032R.producer.2",
    }
    templates = {"TREE": tree_template, "BYTES": bytes_template, "JSON": json_template}
    for locator, kind in output_kinds.items():
        existing_claims[locator] = _output_claim(
            templates[kind], locator, producer_by_output[locator], kind
        )
    claims = [existing_claims[locator] for locator in task["declared_output_locators"]]
    aggregate = copy.deepcopy(next(
        row for row in proof["done_claims"] if row["claim_kind"] == "TASK_AGGREGATE"
    ))
    aggregate["summary"] = detail["done"]
    aggregate["provenance_text_sha256"] = hashlib.sha256(
        detail["done"].encode()
    ).hexdigest()
    aggregate["output_locator_ids"] = copy.deepcopy(task["declared_output_locators"])
    aggregate["producer_command_ids"] = sorted(set(
        command for row in claims for command in row["producer_command_ids"]
    ))
    aggregate["predicate_parameters"]["required_claim_ids"] = sorted(
        row["claim_id"] for row in claims
    )
    aggregate["predicate_parameters"]["required_command_ids"] = sorted(
        row["id"] for row in task["commands"]
        if row["class"] != "mutation_runner"
    )
    proof["done_claims"] = [*claims, aggregate]

    manifest = _case_manifest(generation["proof_cases"], "V1-032R")
    family = next(
        row for row in proof["universal_case_families"]
        if row["family_id"] == "U04-OUTPUT"
    )
    _V36._V35._V34._V33._V32._V31._V30._V29._regenerate_family_cases(
        "V1-032R", family, manifest, task["declared_output_locators"]
    )
    for case in manifest["cases"]:
        case["evidence_output_locator_ids"] = copy.deepcopy(
            task["declared_output_locators"]
        )
    for case in proof["domain_failure_cases"]:
        case["evidence_output_locator_ids"] = copy.deepcopy(
            task["declared_output_locators"]
        )

    task["evidence_requirements"] = [
        *(row["summary"] for row in claims), aggregate["summary"]
    ]
    evidence = _evidence_contract(generation["evidence"], "V1-032R")
    old_requirements = {
        row["claim_id"]: row for row in evidence["task_specific_requirements"]
    }
    requirement_templates = {
        row["artifact_validators"][0]["content_contract_kind"]: row
        for row in evidence["task_specific_requirements"]
        if row["artifact_validators"]
    }
    requirements: list[dict[str, Any]] = []
    artifacts: list[dict[str, Any]] = []
    for index, output_claim in enumerate(claims):
        locator = output_claim["output_locator_ids"][0]
        parameters = output_claim["predicate_parameters"]
        kind = (
            "TREE" if output_claim["predicate_module_id"] == "DECLARED_TREE_OUTPUT_V1"
            else "BYTES" if output_claim["predicate_module_id"] == "DECLARED_BYTES_OUTPUT_V1"
            else "JSON"
        )
        requirement = copy.deepcopy(
            old_requirements.get(
                output_claim["claim_id"], requirement_templates[kind]
            )
        )
        if output_claim["claim_id"] in old_requirements:
            artifact = copy.deepcopy(requirement["artifact_validators"][0])
        else:
            artifact = {
                "locator": locator,
                "content_contract_kind": kind,
                "schema_id": (
                    parameters.get("schema_id") if kind == "JSON" else None
                ),
                "predicate_module_id": output_claim["predicate_module_id"],
                "predicate_parameters_sha256": hashlib.sha256(
                    _json_bytes(parameters, canonical=True)
                ).hexdigest(),
                "validator_command_id": "V1-032R.domain_validator.0",
            }
        requirement.update({
            "id": f"V1-032R.claim-validator.{index}",
            "claim_id": output_claim["claim_id"],
            "ordered_command_ids": copy.deepcopy(
                output_claim["producer_command_ids"]
            ),
            "artifact_validators": [copy.deepcopy(artifact)],
            "pass_predicate": {
                "predicate_id": output_claim["predicate_module_id"],
                "predicate_parameters": copy.deepcopy(parameters),
                "expected_verdict": "PASS",
                "producer_verdict_visible": False,
            },
        })
        requirements.append(requirement)
        artifacts.append(artifact)
    aggregate_requirement = copy.deepcopy(old_requirements[aggregate["claim_id"]])
    aggregate_requirement.update({
        "id": f"V1-032R.claim-validator.{len(claims)}",
        "claim_id": aggregate["claim_id"],
        "ordered_command_ids": copy.deepcopy(aggregate["producer_command_ids"]),
        "artifact_validators": [],
        "pass_predicate": {
            "predicate_id": "TASK_AGGREGATE_V1",
            "predicate_parameters": copy.deepcopy(aggregate["predicate_parameters"]),
            "expected_verdict": "PASS",
            "producer_verdict_visible": False,
        },
    })
    requirements.append(aggregate_requirement)
    evidence["claim_ids"] = [
        *(row["claim_id"] for row in claims), aggregate["claim_id"]
    ]
    evidence["evidence_requirements"] = copy.deepcopy(task["evidence_requirements"])
    evidence["task_specific_requirements"] = requirements
    dispatch = evidence["validator_dispatch"]
    dispatch["artifact_contracts"] = artifacts
    dispatch["pass_predicate"]["required_claim_ids"] = copy.deepcopy(
        evidence["claim_ids"]
    )

    catalog = generation["local_output_catalog"]
    catalog["rows"] = [
        row for row in catalog["rows"]
        if not (row["task_id"] == "V1-032R" and row["locator"] in obsolete_outputs)
    ]
    for locator in (*RTM_OUTPUTS, *RTM_EVIDENCE_OUTPUTS):
        catalog["rows"].append({
            "task_id": "V1-032R",
            "locator": locator,
            "locator_kind": "LOCAL_TREE" if locator in (RTM_GENERATOR, RTM_VALIDATOR) else "LOCAL_FILE",
            "content_contract_kind": "TREE" if locator in (RTM_GENERATOR, RTM_VALIDATOR) else "BYTES",
            "schema_id": None,
            "availability_phase": (
                "evidence" if locator in RTM_EVIDENCE_OUTPUTS else "implementation"
            ),
        })
    catalog["rows"].sort(
        key=lambda row: (row["task_id"].encode(), row["locator"].encode())
    )
    if "row_count" in catalog:
        catalog["row_count"] = len(catalog["rows"])


def _build_generation(root: Path) -> dict[str, Any]:
    predecessor = _V36.load_generation(root)
    _V36.validate_generation(root, predecessor)
    generation = _replace(copy.deepcopy(predecessor))
    generation["generation"] = "product-orchestration-v37"
    generation["task_graph"].update({
        "schema": "tetra.v1.roadmap.task-graph.v37",
        "generation": "product-orchestration-v37",
    })
    generation["task_io"].update({
        "schema": "tetra.v1.roadmap.task-io.v37",
        "generation": "product-orchestration-v37",
    })
    generation["capabilities"]["schema"] = "tetra.v1.external-capabilities.v36"
    generation["evidence"]["schema"] = "tetra.v1.roadmap.evidence-contracts.v36"
    generation["proof_modules"]["schema"] = "tetra.v1.roadmap.proof-registry.v37"
    generation["proof_cases"]["schema"] = (
        "tetra.v1.roadmap.proof-case-manifest.v37"
    )
    generation["coverage"].update({
        "schema": "tetra.v1.roadmap.coverage.v37",
        "generation": "product-orchestration-v37",
    })
    generation["local_output_catalog"].update({
        "schema": "tetra.v1.roadmap.local-output-contract-catalog.v36",
        "generation": "product-orchestration-v37",
    })
    _repair_v1_032r_rtm_contract(generation)
    _V36._V35._V34._V33._V32._V31._V30._V29._V28._V27._repair_domain_fixture_baselines(
        generation
    )
    _V36._V35._V34._V33._V32._V31._V30._V29._V28._V27._V26._V25._V24._V23._V22._V21._recompute_proof_closure(
        generation
    )
    _V36._V35._V34._V33._V32._V31._V30._V29._V28._V27._close_dispatch_proof_hashes(
        generation
    )

    nodes, edges, order = _PHASE_PROJECTION(generation["task_graph"])
    source = "V1-032R#implementation"
    invalidated = _descendants(nodes, edges, order, source)
    generation["invalidation"] = {
        "schema": "tetra.v1.invalidation-graph.v39",
        "generation": "product-orchestration-v37",
        "phase_nodes": nodes,
        "phase_edges": edges,
        "phase_topological_order": order,
        "phase_node_count": len(nodes),
        "phase_edge_count": len(edges),
        "phase_cycle_count": 0,
        "authority_successor_invalidation": {
            "successor_id": "V1_032R_RTM_CONTRACT_REPAIR_V1",
            "owner_task_id": "V1-100",
            "source_phase_id": source,
            "next_ready_phase_id": source,
            "reason": "V1_032R_AUTHORITY_CONFLICTS_WITH_TD_003_RTM",
            "observed_failure_code": "V1_032R_SUPERSEDED_RTM_LAYOUT_AND_OUTPUTS",
            "mismatched_task_id": "V1-032R",
            "mismatched_output_locators": [
                LEGACY_RUNTIME_SCHEMA,
                LEGACY_RUNTIME_INVENTORY,
            ],
            "prior_bootstrap_trust_reusable": True,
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


def validate_generation(root: Path, generation: dict[str, Any]) -> None:
    if hashlib.sha256((root / V36_POINTER).read_bytes()).hexdigest() != V36_POINTER_SHA256:
        raise ValidationFailure("immutable Product V36 predecessor drift")
    _V36.validate_generation(root, _V36.load_generation(root))
    if generation.get("generation") != "product-orchestration-v37":
        raise ValidationFailure("V37 generation identity mismatch")
    expected_schemas = {
        "task_graph": "tetra.v1.roadmap.task-graph.v37",
        "task_io": "tetra.v1.roadmap.task-io.v37",
        "capabilities": "tetra.v1.external-capabilities.v36",
        "evidence": "tetra.v1.roadmap.evidence-contracts.v36",
        "proof_modules": "tetra.v1.roadmap.proof-registry.v37",
        "proof_cases": "tetra.v1.roadmap.proof-case-manifest.v37",
        "coverage": "tetra.v1.roadmap.coverage.v37",
        "local_output_catalog": "tetra.v1.roadmap.local-output-contract-catalog.v36",
    }
    for key, schema in expected_schemas.items():
        if generation[key].get("schema") != schema:
            raise ValidationFailure(f"V37 {key} schema mismatch")
    mismatches = (
        _V36._V35._V34._V33._V32._V31._V30._V29._V28._V27._proof_ref_mismatches(
            generation
        )
    )
    if mismatches:
        raise ValidationFailure(
            "V37 proof-reference closure mismatch: "
            + ", ".join(sorted(set(mismatches)))
        )
    encoded = json.dumps(generation, ensure_ascii=False, sort_keys=True)
    stale = [path for path in _V36.OUTPUT_ORDER[:-1] if path in encoded]
    if stale:
        raise ValidationFailure("stale V36 authority locator remains: " + ", ".join(stale))
    for task_row in generation["task_io"]["tasks"]:
        command = next(
            row for row in task_row["commands"] if row["class"] == "mutation_runner"
        )
        if command["argv"] != _mutation_argv(task_row["task_id"]):
            raise ValidationFailure(f"{task_row['task_id']} active authority binding is stale")

    task = _task(generation["task_io"], "V1-032R")
    paths = {row["locator"]: row for row in task["paths"]}
    edges = {row["locator"]: row for row in task["command_output_edges"]}
    commands = {row["id"]: row for row in task["commands"]}
    for locator in RTM_OUTPUTS:
        path = paths.get(locator)
        edge = edges.get(locator)
        if (
            path is None
            or path.get("availability_phase") != "implementation"
            or path.get("consumption_phase") != "implementation"
            or path.get("output_owner") != "V1-032R"
            or edge is None
            or edge.get("producer_command_id") != IMPLEMENTATION_PRODUCER
            or commands[IMPLEMENTATION_PRODUCER]["execution_phase"] != "implementation"
        ):
            raise ValidationFailure(f"V1-032R output phase/producer mismatch: {locator}")
    for locator, producer in (
        (RTM_LINK_STANDALONE, "V1-032R.producer.1"),
        (RTM_LINK_COMBINED, "V1-032R.producer.2"),
    ):
        path = paths.get(locator)
        edge = edges.get(locator)
        if (
            path is None
            or path.get("availability_phase") != "evidence"
            or path.get("consumption_phase") != "evidence"
            or path.get("output_owner") != "V1-032R"
            or edge is None
            or edge.get("producer_command_id") != producer
            or commands.get(producer, {}).get("execution_phase") != "evidence"
        ):
            raise ValidationFailure(f"V1-032R evidence output mismatch: {locator}")
    for locator in (
        LEGACY_RUNTIME_SCHEMA,
        LEGACY_RUNTIME_INVENTORY,
        "compiler/internal/linker/runtime_object_manifest_v1.go",
        "compiler/internal/linker/runtime_object_manifest_v1_test.go",
    ):
        if locator in paths or locator in task["declared_output_locators"]:
            raise ValidationFailure(f"legacy V1-032R RTM output remains: {locator}")
    catalog = {
        row["locator"]: row
        for row in generation["local_output_catalog"]["rows"]
        if row["task_id"] == "V1-032R"
    }
    for locator in RTM_OUTPUTS:
        if catalog.get(locator, {}).get("availability_phase") != "implementation":
            raise ValidationFailure(f"V1-032R output catalog phase mismatch: {locator}")
    for locator in RTM_EVIDENCE_OUTPUTS:
        if catalog.get(locator, {}).get("availability_phase") != "evidence":
            raise ValidationFailure(f"V1-032R evidence catalog phase mismatch: {locator}")
    proof = _proof_contract(generation["proof_modules"], "V1-032R")
    output_claims = {
        row["output_locator_ids"][0]: row
        for row in proof["done_claims"]
        if row["claim_kind"] == "DECLARED_OUTPUT"
    }
    for locator in RTM_OUTPUTS:
        if output_claims.get(locator, {}).get("producer_command_ids") != [
            IMPLEMENTATION_PRODUCER
        ]:
            raise ValidationFailure(f"V1-032R output proof producer mismatch: {locator}")
    for locator, producer in (
        (RTM_LINK_STANDALONE, "V1-032R.producer.1"),
        (RTM_LINK_COMBINED, "V1-032R.producer.2"),
    ):
        if output_claims.get(locator, {}).get("producer_command_ids") != [producer]:
            raise ValidationFailure(f"V1-032R evidence proof producer mismatch: {locator}")
    detail = _graph_task(
        generation["task_graph"], "V1-032R"
    )["authored_task_detail"]
    implementation = "\n".join(detail["implement"])
    if "790,528-byte RW/NX ELF NOBITS extent" in implementation:
        raise ValidationFailure("V1-032R retains superseded monolithic lifecycle extent")
    for phrase in (
        "527,168-byte combined logical extent",
        "536,576-byte combined page extent",
        "192-byte header, four 448-byte Linux entries, and 112-byte privileged sites",
        "two unexported single-use role permits",
    ):
        if phrase not in implementation:
            raise ValidationFailure(f"V1-032R current RTM contract is missing: {phrase}")

    nodes, phase_edges, order = _PHASE_PROJECTION(generation["task_graph"])
    source = "V1-032R#implementation"
    descendants = _descendants(nodes, phase_edges, order, source)
    invalidation = generation["invalidation"]
    successor = invalidation.get("authority_successor_invalidation", {})
    if (
        invalidation["phase_nodes"] != nodes
        or invalidation["phase_edges"] != phase_edges
        or invalidation["phase_topological_order"] != order
        or invalidation["phase_cycle_count"] != 0
        or invalidation["schema"] != "tetra.v1.invalidation-graph.v39"
        or successor.get("owner_task_id") != "V1-100"
        or successor.get("source_phase_id") != source
        or successor.get("next_ready_phase_id") != source
        or successor.get("observed_failure_code")
        != "V1_032R_SUPERSEDED_RTM_LAYOUT_AND_OUTPUTS"
        or successor.get("mismatched_output_locators")
        != [LEGACY_RUNTIME_SCHEMA, LEGACY_RUNTIME_INVENTORY]
        or successor.get("prior_bootstrap_trust_reusable") is not True
        or successor.get("prior_product_evidence_reusable") is not False
        or successor.get("invalidated_phase_ids") != descendants
        or successor.get("invalidated_phase_count") != len(descendants)
    ):
        raise ValidationFailure("V37 successor invalidation closure mismatch")
    for retained in (
        "V1-000#implementation",
        "V1-100#implementation",
        "V1-020#implementation",
        "V1-030#implementation",
        "V1-031#implementation",
        "V1-032#implementation",
    ):
        if retained in descendants:
            raise ValidationFailure(f"V37 invalidates valid predecessor {retained}")


def readiness_report(root: Path, generation: dict[str, Any]) -> dict[str, Any]:
    validate_generation(root, generation)
    return {
        "ready_phase_count": 1,
        "repository_local_phase_ids": ["V1-032R#implementation"],
        "waiting_external_capabilities": [
            "CAP-NATIVE-SOURCE-CAPTURE-V1",
            _DIGESTS.CAPABILITY_V2,
            "CAP-SURFACE-INPUT-SNAPSHOT-V1",
        ],
        "proof_ref_mismatch_count": len(
            _V36._V35._V34._V33._V32._V31._V30._V29._V28._V27._proof_ref_mismatches(
                generation
            )
        ),
        "v1_032r_rtm_contract": "TD-003-RTM-CURRENT",
        "authority_repair_owner_task_id": "V1-100",
        "prior_bootstrap_trust_reusable": True,
        "prior_product_evidence_reusable": False,
    }


def _appendix() -> str:
    return (
        "# Tetra v1 Product Orchestration V37 V1-032R RTM-contract repair\n\n"
        "V37 preserves immutable V36, the acquire-validated bootstrap trust "
        "boundary, and every completed predecessor implementation through "
        "V1-032. V36 still requires a superseded monolithic 790,528-byte "
        "lifecycle extent and a non-authorizing inventory, while its exact "
        "TD-003-RTM input requires three page-disjoint NOBITS objects, embedded "
        "positive and denial binary manifests, exact declarations and sites, "
        "and two invocation-local single-use role permits. V37 replaces the "
        "legacy schema and inventory outputs with the current RTM generator, "
        "validator, schemas, inventory and two profile evidence outputs, "
        "recomputes every dependent proof and authority digest, and invalidates "
        "only descendants of V1-032R#implementation. No compatibility fallback, "
        "stale restamp, simulated capability, or evidence promotion is admitted.\n"
    )


def _render_outputs(root: Path) -> dict[str, bytes]:
    generation = _build_generation(root)
    validate_generation(root, generation)
    values: dict[str, bytes] = {}
    for index, key in enumerate((
        "task_graph",
        "task_io",
        "capabilities",
        "evidence",
        "proof_modules",
        "proof_cases",
        "invalidation",
        "coverage",
        "local_output_catalog",
    )):
        values[OUTPUT_ORDER[index]] = _json_bytes(generation[key])

    registry_paths = [*OUTPUT_ORDER, *SOURCE_PATHS]
    values[OUTPUT_ORDER[9]] = _json_bytes({
        "schema": "tetra.v1.roadmap-authority-registry.v37",
        "generation": "product-orchestration-v37",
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
        "schema": "tetra.v1.roadmap.output-content-registry.v36",
        "generation": "product-orchestration-v37",
        "rows": output_rows,
        "row_count": len(output_rows),
    })
    values[OUTPUT_ORDER[12]] = _appendix().encode("utf-8")

    source_rows = [
        {
            "path": path,
            "bytes_u64": str((root / path).stat().st_size),
            "sha256": hashlib.sha256((root / path).read_bytes()).hexdigest(),
        }
        for path in SOURCE_PATHS
    ]
    closure_paths = [*OUTPUT_ORDER[:11], OUTPUT_ORDER[12]]
    closure_members = [
        {
            "path": path,
            "bytes_u64": str(len(values[path])),
            "sha256": hashlib.sha256(values[path]).hexdigest(),
        }
        for path in closure_paths
    ]
    values[OUTPUT_ORDER[11]] = _json_bytes({
        "schema": "tetra.v1.roadmap.generation-closure.v35",
        "generation": "product-orchestration-v37",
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
        b"tetra-product-orchestration-v37\0"
        + b"".join(
            bytes.fromhex(row["sha256"])
            for row in [*content_rows, *source_rows]
        )
    ).hexdigest()
    transition = copy.deepcopy(generation["transition_policy"])
    transition.update({
        "authority_repair_owner_task_id": "V1-100",
        "authority_repair_ready_phase_id": "V1-032R#implementation",
        "prior_bootstrap_trust_reusable": True,
        "prior_product_evidence_reusable": False,
    })
    values[ACTIVE_POINTER] = _json_bytes({
        "schema": "tetra.v1.authority-manifest.v39",
        "manifest_version": 37,
        "generation": "product-orchestration-v37",
        "active": True,
        "predecessor": {
            "path": V36_POINTER,
            "sha256": V36_POINTER_SHA256,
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
        raise ValidationFailure("partial or reordered V37 generation")
    manifest = json.loads(outputs[ACTIVE_POINTER])
    for path, row in zip(OUTPUT_ORDER[:-1], manifest["content_rows"], strict=True):
        if row != {
            "path": path,
            "bytes_u64": str(len(outputs[path])),
            "sha256": hashlib.sha256(outputs[path]).hexdigest(),
        }:
            raise ValidationFailure(f"mixed or stale V37 member: {path}")
    for path, row in zip(SOURCE_PATHS, manifest["source_rows"], strict=True):
        payload = (root / path).read_bytes()
        if row != {
            "path": path,
            "bytes_u64": str(len(payload)),
            "sha256": hashlib.sha256(payload).hexdigest(),
        }:
            raise ValidationFailure(f"V37 renderer source binding drift: {path}")
    if outputs[ACTIVE_POINTER] != _json_bytes(manifest, canonical=True):
        raise ValidationFailure("V37 active manifest is not canonical JSON")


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
                "authoritative V37 successor differs: " + ", ".join(stale)
            )
        del outputs
        gc.collect()
        generation = load_generation(root)
        validate_generation(root, generation)
        readiness_report(root, generation)
        return {"mode": "check", "status": "current", "output_count": output_count}

    journal = root / JOURNAL
    if journal.exists():
        raise ValidationFailure("pending V37 transaction requires manual audit")
    stage = Path(tempfile.mkdtemp(prefix=".product-orchestration-v37-stage-", dir=root))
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
            raise ValidationFailure("published V37 member differs: " + ", ".join(stale))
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
        description="Product Orchestration V37 V1-032R output-phase renderer"
    )
    modes = parser.add_mutually_exclusive_group()
    modes.add_argument("--check", action="store_true")
    modes.add_argument("--write", action="store_true")
    options = parser.parse_args(arguments)
    try:
        result = run(ROOT, write=options.write)
    except (ValidationFailure, OSError, KeyError, StopIteration, TypeError, ValueError) as error:
        print(f"product-orchestration-v37: {error}", file=os.sys.stderr)
        return 1
    print(json.dumps(result, sort_keys=True))
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
