#!/usr/bin/env python3
"""Publish the Product Orchestration generation bound to Native Toolchain V3.

Generation V2 is immutable replay input.  This renderer performs the mechanical
authority repair required by TD-010F: public task identities remain unchanged,
the native G0 artifacts are assigned to the existing native task chain, and the
active manifest is replaced last.
"""

from __future__ import annotations

import argparse
import copy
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
    """The V3 successor is partial, inconsistent, or authority-incompatible."""


ROOT = Path(__file__).resolve().parents[3]
V2_MODULE = ROOT / ".workflow/tetra-v1-roadmap-ultra-rearchitecture/product_orchestration.py"
NATIVE_AUTHORITY_PATH = "docs/architecture/native_toolchain_capsule_v3.md"
NATIVE_AUTHORITY_SHA256 = "91d26921ffe945ed877abb7f44832d2ccd74a8ac5930880de77a445c14351694"
NATIVE_V3_TASKS = ("V1-000A", "V1-000H", "V1-000B", "V1-000")


def _native_schema_paths() -> tuple[str, ...]:
    text = (ROOT / NATIVE_AUTHORITY_PATH).read_text(encoding="utf-8")
    section = text.split(
        "The complete dedicated identity-schema set has exactly 90 paths:", 1
    )[1].split("The ordinal order equals section 13.", 1)[0]
    paths = tuple(re.findall(
        r"^\d+\. (docs/contracts/release/\S+\.schema\.json)$", section, re.MULTILINE
    ))
    if len(paths) != 90 or len(set(paths)) != 90:
        raise ValidationFailure("Native V3 schema path set is not exactly 90 unique paths")
    return paths


NATIVE_V3_SCHEMA_PATHS = _native_schema_paths()
NATIVE_V3_COMMAND_SOURCE_PATHS = (
    "tools/cmd/bind-rust-stage0/main.go",
    "tools/cmd/build-native-bootstrap-capsule/main.go",
    "tools/cmd/capture-native-bootstrap-sources/main.go",
    "tools/cmd/capture-rust-bootstrap-metadata/main.go",
    "tools/cmd/derive-rust-source-tree/main.go",
    "tools/cmd/derive-rust-vendored-closure/main.go",
    "tools/cmd/manifest-native-bootstrap-patches/main.go",
    "tools/cmd/publish-a8-product-binding/main.go",
    "tools/cmd/qualify-native-bootstrap-capsule/main.go",
    "tools/cmd/run-rust-compiler-repair-corpus/main.go",
    "tools/cmd/validate-a8-product-binding/main.go",
    "tools/cmd/validate-native-bootstrap-capsule/main.go",
    "tools/cmd/verify-native-bootstrap-acquire/main.go",
    "scripts/release/v1_0/verify-rust-source-tree-v1.py",
)
NATIVE_V3_PATCH_PATHS = (
    "tools/native-bootstrap/patches/rust/0001-hermetic-vendor-only.patch",
    "tools/native-bootstrap/patches/rust/0002-reproducible-bootstrap-paths.patch",
    "tools/native-bootstrap/patches/rust/0003-causal-stage0-only.patch",
)
NATIVE_V3_STATIC_INSTANCE_PATHS = (
    "docs/release/v1_0/rust-repair-corpus.v1.json",
    "docs/release/v1_0/native-bootstrap-patch-set.v1.json",
    "docs/release/v1_0/native-bootstrap-recipe.v2.json",
    "docs/release/v1_0/native-bootstrap-phase-p-matrix.v3.json",
    "docs/release/v1_0/native-command-source-registry.v1.json",
    "docs/release/v1_0/native-toolchain-mutation-registry.v1.json",
    "docs/release/v1_0/a8-technical-gate-record.v2.json",
)
NATIVE_V3_EVIDENCE_PATHS = (
    "reports/v1_0/provenance/native-toolchain-v3/source-intel",
    "reports/v1_0/provenance/native-toolchain-v3/source-amd",
    "reports/v1_0/provenance/native-toolchain-v3/phase-c",
    "reports/v1_0/provenance/native-toolchain-v3/phase-p",
    "reports/v1_0/provenance/native-toolchain-v3/negative",
    "reports/v1_0/provenance/native-toolchain-v3/publication-staging",
    "reports/v1_0/provenance/native-toolchain-v3/qualification.v2.json",
    "reports/v1_0/provenance/native-toolchain-v3/acquire.v1.json",
    "reports/v1_0/provenance/native-toolchain-v3/architecture-review-set.v1.json",
    "reports/v1_0/provenance/native-toolchain-v3/production-review-set.v1.json",
    "reports/v1_0/provenance/native-toolchain-v3/acceptance-receipt.v1.json",
    "reports/v1_0/provenance/native-toolchain-v3/publication-transaction-receipt.v1.json",
    "docs/release/v1_0/native-bootstrap-source-lock.v2.json",
    "docs/release/v1_0/toolchain-lock.v2.json",
)

OUTPUT_ORDER = (
    "docs/contracts/release/v1-roadmap-execution-kernel.v6.schema.json",
    "docs/contracts/release/v1-roadmap-task-graph.v3.json",
    "docs/contracts/release/v1-roadmap-task-io.v3.json",
    "docs/contracts/release/v1-external-capabilities.v3.json",
    "docs/contracts/release/v1-roadmap-evidence-contracts.v3.json",
    "docs/contracts/release/v1-roadmap-proof-modules.v3.json",
    "docs/contracts/release/v1-roadmap-proof-cases.v3.json",
    "docs/contracts/release/v1-roadmap-invalidation-dag.v3.json",
    "docs/contracts/release/v1-roadmap-coverage.v4.json",
    "docs/contracts/release/v1-roadmap-authority-registry.v3.json",
    "docs/contracts/release/v1-roadmap-output-content-registry.v3.json",
    "docs/contracts/release/v1-roadmap-local-output-catalog.v3.schema.json",
    "docs/contracts/release/v1-roadmap-local-output-catalog.v3.json",
    "docs/contracts/release/v1-roadmap-json-resolution.v4.schema.json",
    "docs/contracts/release/v1-roadmap-json-resolution.v4.json",
    "docs/contracts/release/v1-roadmap-publication-effects.v3.schema.json",
    "docs/contracts/release/v1-roadmap-publication-effects.v3.json",
    "docs/contracts/release/v1-authority-block-registry.v3.schema.json",
    "docs/contracts/release/v1-authority-block-registry.v3.json",
    "docs/contracts/release/v1-roadmap-schema-store.v2.json",
    "docs/contracts/release/v1-roadmap-generation-closure.v2.json",
    "docs/plans/2026-07-22-tetra-v1-product-orchestration-v3-dependency-dag.md",
    "docs/plans/2026-07-13-tetra-v1-release-state-master-roadmap.md",
    "docs/release/v1_0/technical_decision_ledger.md",
    "docs/contracts/release/v1-authority-manifest.v3.json",
)
ACTIVE_POINTER = OUTPUT_ORDER[-1]
V2_POINTER = "docs/contracts/release/v1-authority-manifest.v2.json"
SOURCE_PATHS = (
    V2_POINTER,
    ".workflow/tetra-v1-roadmap-ultra-rearchitecture/product_orchestration.py",
    "scripts/release/v1_0/product_orchestration_v3.py",
    "scripts/release/v1_0/validate-v1-roadmap-v3.py",
    "tools/scriptstest/release_v10/product_orchestration_v3_successor_test.py",
    "docs/architecture/ARCHITECTURE_FREEZE.md",
    NATIVE_AUTHORITY_PATH,
)
JOURNAL = ".workflow/tetra-v1-roadmap-ultra-rearchitecture/.product-orchestration-v3-transaction.json"
MARKER_BEGIN = "<!-- PRODUCT_ORCHESTRATION_V3_BEGIN -->"
MARKER_END = "<!-- PRODUCT_ORCHESTRATION_V3_END -->"

_PATH_REPLACEMENTS = {
    "docs/contracts/release/v1-roadmap-task-graph.v2.json": OUTPUT_ORDER[1],
    "docs/contracts/release/v1-roadmap-task-io.v2.json": OUTPUT_ORDER[2],
    "docs/contracts/release/v1-external-capabilities.v2.json": OUTPUT_ORDER[3],
    "docs/contracts/release/v1-roadmap-evidence-contracts.v2.json": OUTPUT_ORDER[4],
    "docs/contracts/release/v1-roadmap-proof-modules.v2.json": OUTPUT_ORDER[5],
    "docs/contracts/release/v1-roadmap-proof-cases.v2.json": OUTPUT_ORDER[6],
    "docs/contracts/release/v1-roadmap-invalidation-dag.v2.json": OUTPUT_ORDER[7],
    "docs/contracts/release/v1-roadmap-coverage.v3.json": OUTPUT_ORDER[8],
    "docs/contracts/release/v1-roadmap-authority-registry.v2.json": OUTPUT_ORDER[9],
    "docs/contracts/release/v1-roadmap-output-content-registry.v2.json": OUTPUT_ORDER[10],
    "docs/contracts/release/v1-roadmap-local-output-catalog.v2.schema.json": OUTPUT_ORDER[11],
    "docs/contracts/release/v1-roadmap-local-output-catalog.v2.json": OUTPUT_ORDER[12],
    "docs/contracts/release/v1-roadmap-json-resolution.v3.schema.json": OUTPUT_ORDER[13],
    "docs/contracts/release/v1-roadmap-json-resolution.v3.json": OUTPUT_ORDER[14],
    "docs/contracts/release/v1-roadmap-publication-effects.v2.schema.json": OUTPUT_ORDER[15],
    "docs/contracts/release/v1-roadmap-publication-effects.v2.json": OUTPUT_ORDER[16],
    "docs/contracts/release/v1-authority-block-registry.v2.schema.json": OUTPUT_ORDER[17],
    "docs/contracts/release/v1-authority-block-registry.v2.json": OUTPUT_ORDER[18],
    "docs/contracts/release/v1-roadmap-schema-store.v1.json": OUTPUT_ORDER[19],
    "docs/contracts/release/v1-roadmap-generation-closure.v1.json": OUTPUT_ORDER[20],
    "docs/contracts/release/v1-authority-manifest.v2.json": ACTIVE_POINTER,
    "docs/architecture/native_toolchain_capsule_v2.md": NATIVE_AUTHORITY_PATH,
}


def _load_v2_module():
    spec = importlib.util.spec_from_file_location("tetra_product_orchestration_v2", V2_MODULE)
    if spec is None or spec.loader is None:
        raise ValidationFailure("Product Orchestration V2 renderer is unavailable")
    module = importlib.util.module_from_spec(spec)
    spec.loader.exec_module(module)
    return module


_V2 = _load_v2_module()


def _json_bytes(value: Any, *, canonical: bool = False) -> bytes:
    return _V2._json_bytes(value, canonical=canonical)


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
    if isinstance(value, str):
        for old, new in _PATH_REPLACEMENTS.items():
            value = value.replace(old, new)
    return value


def _owned_path(task_id: str, locator: str, *, kind: str = "file") -> dict[str, Any]:
    return {
        "locator": locator,
        "kind": kind,
        "role": "new",
        "scope": "recursive" if kind == "directory" else "exact",
        "access": "write",
        "producer": task_id,
        "baseline_producer": None,
        "output_owner": task_id,
        "producer_closure": [task_id],
        "baseline_state": "must_be_absent",
        "digest_rule": "canonical-tree-sha256" if kind == "directory" else "sha256-exact-bytes",
        "availability_phase": "implementation",
        "consumption_phase": "implementation",
    }


def _owned_evidence_path(task_id: str, locator: str) -> dict[str, Any]:
    kind = "directory" if not Path(locator).suffix else "file"
    row = _owned_path(task_id, locator, kind=kind)
    row.update({
        "role": "generated", "access": "write",
        "baseline_producer": task_id, "baseline_state": "producer_owned",
        "availability_phase": "evidence", "consumption_phase": "evidence",
    })
    return row


def _native_assignments() -> dict[str, tuple[str, ...]]:
    return {
        "V1-000A": (
            *NATIVE_V3_SCHEMA_PATHS[:35],
            *(NATIVE_V3_COMMAND_SOURCE_PATHS[index] for index in (0, 2, 3, 4, 5, 13)),
        ),
        "V1-000H": (),
        "V1-000B": (
            *NATIVE_V3_SCHEMA_PATHS[35:59],
            *(NATIVE_V3_COMMAND_SOURCE_PATHS[index] for index in (1, 6, 8, 9, 11)),
            *NATIVE_V3_PATCH_PATHS,
            *NATIVE_V3_STATIC_INSTANCE_PATHS[:4],
        ),
        "V1-000": (
            *NATIVE_V3_SCHEMA_PATHS[59:],
            *(NATIVE_V3_COMMAND_SOURCE_PATHS[index] for index in (7, 10, 12)),
            *NATIVE_V3_STATIC_INSTANCE_PATHS[4:],
        ),
    }


def _native_evidence_assignments() -> dict[str, tuple[str, ...]]:
    return {
        "V1-000A": (
            NATIVE_V3_EVIDENCE_PATHS[0], NATIVE_V3_EVIDENCE_PATHS[1],
            NATIVE_V3_EVIDENCE_PATHS[12],
        ),
        "V1-000H": (),
        "V1-000B": (
            NATIVE_V3_EVIDENCE_PATHS[2], NATIVE_V3_EVIDENCE_PATHS[3],
            NATIVE_V3_EVIDENCE_PATHS[4], NATIVE_V3_EVIDENCE_PATHS[6],
        ),
        "V1-000": (
            NATIVE_V3_EVIDENCE_PATHS[5], *NATIVE_V3_EVIDENCE_PATHS[7:12],
            NATIVE_V3_EVIDENCE_PATHS[13],
        ),
    }


def _is_obsolete_native_output(task_id: str, locator: str) -> bool:
    if task_id in {"V1-000A", "V1-000B"}:
        return locator != "docs/contracts/release/external-capability-receipt.v1.schema.json"
    if task_id == "V1-000":
        markers = ("native-bootstrap", "toolchain-lock.v2", "verify-native-bootstrap-acquire")
        return any(marker in locator for marker in markers)
    return False


def _output_locators(task_io: dict[str, Any], task_id: str) -> list[str]:
    row = next(item for item in task_io["tasks"] if item["task_id"] == task_id)
    return sorted(
        path["locator"] for path in row["paths"]
        if path.get("output_owner") == task_id and path.get("kind") != "external"
    )


def _claim_id(task_id: str, locator: str) -> str:
    return f"TASK.{task_id}.OUTPUT.{hashlib.sha256(locator.encode()).hexdigest()}"


def _repair_native_proofs(generation: dict[str, Any]) -> None:
    task_io = generation["task_io"]
    modules = generation["proof_modules"]
    evidence = generation["evidence"]
    cases = generation["proof_cases"]
    for task_id in NATIVE_V3_TASKS:
        locators = _output_locators(task_io, task_id)
        proof = next(row for row in modules["proof_contracts"] if row["task_id"] == task_id)
        old_output = next(row for row in proof["done_claims"] if row["claim_kind"] == "DECLARED_OUTPUT")
        old_aggregate = next(row for row in proof["done_claims"] if row["claim_kind"] == "TASK_AGGREGATE")
        claims = []
        for locator in locators:
            claim = copy.deepcopy(old_output)
            claim_id = _claim_id(task_id, locator)
            claim["claim_id"] = claim_id
            claim["summary"] = f"Exact declared output {locator} is valid and producer-bound."
            claim["provenance_text_sha256"] = hashlib.sha256(claim["summary"].encode()).hexdigest()
            claim["producer_command_ids"] = [f"{task_id}.implementation_producer.0"]
            claim["input_locator_ids"] = [
                NATIVE_AUTHORITY_PATH, OUTPUT_ORDER[1], OUTPUT_ORDER[2], OUTPUT_ORDER[4],
                OUTPUT_ORDER[5], OUTPUT_ORDER[6], "tools/roadmapexec/mutation-corpus",
            ]
            claim["output_locator_ids"] = [locator]
            parameters = claim["predicate_parameters"]
            parameters["locator"] = locator
            parameters["producer_command_id"] = f"{task_id}.implementation_producer.0"
            parameters["schema_document_locator"] = locator if locator.endswith(".schema.json") else "NONE"
            parameters["schema_fragment"] = "#" if locator.endswith(".schema.json") else "NONE"
            claims.append(claim)
        aggregate = copy.deepcopy(old_aggregate)
        aggregate["output_locator_ids"] = locators
        aggregate["input_locator_ids"] = [NATIVE_AUTHORITY_PATH, OUTPUT_ORDER[1], OUTPUT_ORDER[2]]
        aggregate["predicate_parameters"]["required_claim_ids"] = sorted(
            claim["claim_id"] for claim in claims
        )
        aggregate["summary"] = (
            "All Native Toolchain V3 task-owned outputs are producer-bound and the task's "
            "independent evidence requirements remain fail-closed."
        )
        aggregate["provenance_text_sha256"] = hashlib.sha256(aggregate["summary"].encode()).hexdigest()
        proof["done_claims"] = [*claims, aggregate]
        semantic = _json_bytes({"task_id": task_id, "locators": locators}, canonical=True)
        proof["task_semantic_sha256"] = hashlib.sha256(semantic).hexdigest()
        contract_view = copy.deepcopy(proof)
        contract_view.pop("proof_contract_sha256", None)
        proof["proof_contract_sha256"] = hashlib.sha256(_json_bytes(contract_view, canonical=True)).hexdigest()

        contract = next(row for row in evidence["contracts"] if row["task_id"] == task_id)
        contract["claim_ids"] = [*(claim["claim_id"] for claim in claims), f"TASK.{task_id}.DONE"]
        contract["generated_outputs"] = locators
        template = contract["task_specific_requirements"][0]
        requirements = []
        for index, (locator, claim) in enumerate(zip(locators, claims, strict=True)):
            requirement = copy.deepcopy(template)
            requirement["id"] = f"{task_id}.claim-validator.{index}"
            requirement["claim_id"] = claim["claim_id"]
            requirement["claim_contract_sha256"] = hashlib.sha256(
                _json_bytes(claim, canonical=True)
            ).hexdigest()
            validator = requirement["artifact_validators"][0]
            validator["locator"] = locator
            validator["content_contract_kind"] = (
                "JSON" if locator.endswith(".json") or locator.endswith(".schema.json") else "BYTES"
            )
            requirements.append(requirement)
        contract["task_specific_requirements"] = requirements

        manifest = next(row for row in cases["task_case_manifests"] if row["task_id"] == task_id)
        for case in manifest["cases"]:
            case["evidence_output_locator_ids"] = locators
        manifest["task_semantic_sha256"] = proof["task_semantic_sha256"]
        manifest["expanded_case_manifest_sha256"] = hashlib.sha256(
            _json_bytes(manifest["cases"], canonical=True)
        ).hexdigest()


def _build_generation(root: Path) -> dict[str, Any]:
    generation = _replace(_V2.load_generation(root))
    graph = generation["task_graph"]
    task_io = generation["task_io"]
    graph["schema"] = "tetra.v1.roadmap.task-graph.v4"
    task_io["schema"] = "tetra.v1.roadmap.task-io.v3"
    generation["capabilities"]["schema"] = "tetra.v1.external-capabilities.v3"
    generation["evidence"]["schema"] = "tetra.v1.roadmap.evidence-contracts.v3"
    generation["proof_modules"]["schema"] = "tetra.v1.roadmap.proof-registry.v4"
    generation["proof_cases"]["schema"] = "tetra.v1.roadmap.proof-case-manifest.v4"
    generation["coverage"]["schema"] = "tetra.v1.roadmap.coverage.v4"
    generation["local_output_catalog"]["schema"] = "tetra.v1.roadmap.local-output-contract-catalog.v3"
    generation["generation"] = "product-orchestration-v3"
    generation["native_authority"] = {
        "decision_id": "TD-010F-A8-PRODUCT-CAPSULE-V3",
        "path": NATIVE_AUTHORITY_PATH,
        "sha256": NATIVE_AUTHORITY_SHA256,
        "integration_state": "ACTIVE_MECHANICAL_SUCCESSOR",
    }

    root_task = next(row for row in graph["tasks"] if row["id"] == "V1-000A")
    predecessor = {
        "task_id": "V1-000", "phase": "implementation",
        "required_outcome": "IMPLEMENTATION_DONE",
    }
    if predecessor not in root_task["evidence_predecessors"]:
        root_task["evidence_predecessors"].append(predecessor)

    assignments = _native_assignments()
    all_new = {locator for locators in assignments.values() for locator in locators}
    evidence_assignments = _native_evidence_assignments()
    all_new.update(
        locator for locators in evidence_assignments.values() for locator in locators
    )
    for row in task_io["tasks"]:
        task_id = row["task_id"]
        row["paths"] = [
            path for path in row["paths"]
            if path["locator"] not in all_new
            and not (
                path.get("output_owner") == task_id
                and _is_obsolete_native_output(task_id, path["locator"])
            )
        ]
        for command in row["commands"]:
            if command["execution_phase"] == "implementation":
                command["required_capability_ids"] = []
        if task_id in assignments:
            existing = {path["locator"] for path in row["paths"]}
            row["paths"].extend(
                _owned_path(task_id, locator) for locator in assignments[task_id]
                if locator not in existing
            )
            existing.update(assignments[task_id])
            row["paths"].extend(
                _owned_evidence_path(task_id, locator)
                for locator in evidence_assignments[task_id]
                if locator not in existing
            )
            row["paths"].sort(key=lambda path: path["locator"].encode("utf-8"))
            row["declared_output_locators"] = _output_locators(task_io, task_id)
            row["generated_outputs"] = _output_locators(task_io, task_id)

    nodes, edges, order = _V2._phase_projection(graph)
    generation["invalidation"].update({
        "schema": "tetra.v1.invalidation-graph.v5",
        "phase_nodes": nodes, "phase_edges": edges,
        "phase_topological_order": order,
        "phase_node_count": len(nodes), "phase_edge_count": len(edges),
        "phase_cycle_count": 0, "phase_forward_contradiction_count": 0,
    })

    rows = []
    task_order = {
        task_id: index for index, task_id in enumerate([
            *(row["task_id"] for row in task_io["bootstrap_tasks"]),
            *(row["task_id"] for row in task_io["tasks"]),
        ])
    }
    for task in [*task_io["bootstrap_tasks"], *task_io["tasks"]]:
        for path in task["paths"]:
            if path.get("output_owner") != task["task_id"] or path.get("kind") == "external":
                continue
            rows.append({
                "task_id": task["task_id"], "locator": path["locator"],
                "locator_kind": "LOCAL_TREE" if path["kind"] == "directory" else "LOCAL_FILE",
                "content_contract_kind": "TREE" if path["kind"] == "directory" else "BYTES",
                "schema_id": None, "availability_phase": path["availability_phase"],
            })
    rows.sort(key=lambda row: (task_order[row["task_id"]], row["locator"].encode("utf-8")))
    topology = [f"{row['task_id']}|{row['locator']}" for row in rows]
    preimage = bytearray(b"tetra.v1.roadmap.output-topology.v1\0")
    preimage.extend(struct.pack(">I", len(topology)))
    for item in topology:
        encoded = item.encode()
        preimage.extend(struct.pack(">I", len(encoded)))
        preimage.extend(encoded)
    counts: dict[str, int] = {}
    for row in rows:
        counts[row["content_contract_kind"]] = counts.get(row["content_contract_kind"], 0) + 1
    generation["local_output_catalog"].update({
        "generation": "product-orchestration-v3", "rows": rows,
        "local_output_count": len(rows), "contract_kind_counts": counts,
        "local_output_topology_sha256": hashlib.sha256(preimage).hexdigest(),
    })
    _repair_native_proofs(generation)
    return generation


def load_generation(root: Path) -> dict[str, Any]:
    result = {
        "task_graph": _load(root, OUTPUT_ORDER[1]),
        "task_io": _load(root, OUTPUT_ORDER[2]),
        "capabilities": _load(root, OUTPUT_ORDER[3]),
        "evidence": _load(root, OUTPUT_ORDER[4]),
        "proof_modules": _load(root, OUTPUT_ORDER[5]),
        "proof_cases": _load(root, OUTPUT_ORDER[6]),
        "invalidation": _load(root, OUTPUT_ORDER[7]),
        "coverage": _load(root, OUTPUT_ORDER[8]),
        "local_output_catalog": _load(root, OUTPUT_ORDER[12]),
    }
    manifest = _load(root, ACTIVE_POINTER)
    result.update({
        "generation": manifest["generation"],
        "native_authority": manifest["native_authority"],
        "transition_policy": manifest["transition_policy"],
        "promotion_policy": manifest["promotion_policy"],
    })
    return result


def validate_generation(root: Path, generation: dict[str, Any]) -> None:
    if hashlib.sha256((root / NATIVE_AUTHORITY_PATH).read_bytes()).hexdigest() != NATIVE_AUTHORITY_SHA256:
        raise ValidationFailure("Native Toolchain V3 authority digest drift")
    if generation.get("generation") != "product-orchestration-v3":
        raise ValidationFailure("generation identity mismatch")
    authority = generation.get("native_authority", {})
    if authority.get("decision_id") != "TD-010F-A8-PRODUCT-CAPSULE-V3":
        raise ValidationFailure("Native V3 decision binding mismatch")
    if authority.get("path") != NATIVE_AUTHORITY_PATH or authority.get("sha256") != NATIVE_AUTHORITY_SHA256:
        raise ValidationFailure("Native V3 authority binding mismatch")
    graph = generation["task_graph"]
    task_io = generation["task_io"]
    if graph.get("schema") != "tetra.v1.roadmap.task-graph.v4":
        raise ValidationFailure("V3 task graph schema mismatch")
    if task_io.get("schema") != "tetra.v1.roadmap.task-io.v3":
        raise ValidationFailure("V3 task I/O schema mismatch")
    if len(graph.get("tasks", [])) != 140 or len(graph.get("bootstrap_tasks", [])) != 6:
        raise ValidationFailure("public task identity cardinality drift")
    if {row["id"] for row in graph["tasks"]} != {row["task_id"] for row in task_io["tasks"]}:
        raise ValidationFailure("task graph/task I/O identity mismatch")
    root_task = next(row for row in graph["tasks"] if row["id"] == "V1-000A")
    boundary = {
        "task_id": "V1-000", "phase": "implementation",
        "required_outcome": "IMPLEMENTATION_DONE",
    }
    if root_task["evidence_predecessors"].count(boundary) != 1:
        raise ValidationFailure("Native V3 G0 lifecycle predecessor mismatch")
    nodes, edges, order = _V2._phase_projection(graph)
    if len(nodes) != 286 or len(order) != 286:
        raise ValidationFailure("phase projection cardinality drift or cycle")
    positions = {node: index for index, node in enumerate(order)}
    if any(positions[edge["source"]] >= positions[edge["target"]] for edge in edges):
        raise ValidationFailure("phase projection forward contradiction")
    rows = {row["task_id"]: row for row in task_io["tasks"]}
    owned_pairs: set[tuple[str, str]] = set()
    native_reserved = {
        locator for locators in _native_assignments().values() for locator in locators
    }
    native_owner_by_locator: dict[str, str] = {}
    for task in [*task_io["bootstrap_tasks"], *task_io["tasks"]]:
        for command in task["commands"]:
            if command["execution_phase"] == "implementation" and command["required_capability_ids"]:
                raise ValidationFailure("external capability leaked into implementation command")
        for path in task["paths"]:
            if path.get("output_owner") == task["task_id"] and path.get("kind") != "external":
                owned_pairs.add((task["task_id"], path["locator"]))
                if path["locator"] in native_reserved:
                    prior = native_owner_by_locator.setdefault(path["locator"], task["task_id"])
                    if prior != task["task_id"]:
                        raise ValidationFailure(f"duplicate Native V3 output owner: {path['locator']}")
    expected = _native_assignments()
    for task_id, locators in expected.items():
        owned = {
            path["locator"] for path in rows[task_id]["paths"]
            if path.get("output_owner") == task_id and path["availability_phase"] == "implementation"
        }
        if not set(locators) <= owned:
            raise ValidationFailure(f"Native V3 G0 reservation incomplete for {task_id}")
    for task_id, locators in _native_evidence_assignments().items():
        owned = {
            path["locator"] for path in rows[task_id]["paths"]
            if path.get("output_owner") == task_id and path["availability_phase"] == "evidence"
        }
        if not set(locators) <= owned:
            raise ValidationFailure(f"Native V3 evidence reservation incomplete for {task_id}")
    if any(native_owner_by_locator.get(path) != "V1-000B" for path in NATIVE_V3_PATCH_PATHS):
        raise ValidationFailure("Native V3 Rust patch ownership mismatch")
    catalog = {
        (row["task_id"], row["locator"])
        for row in generation["local_output_catalog"]["rows"]
    }
    if catalog != owned_pairs:
        raise ValidationFailure("local output catalog ownership closure mismatch")
    proof_rows = {row["task_id"]: row for row in generation["proof_modules"]["proof_contracts"]}
    evidence_rows = {row["task_id"]: row for row in generation["evidence"]["contracts"]}
    case_rows = {row["task_id"]: row for row in generation["proof_cases"]["task_case_manifests"]}
    for task_id in NATIVE_V3_TASKS:
        locators = _output_locators(task_io, task_id)
        proof_locators = sorted(
            claim["output_locator_ids"][0]
            for claim in proof_rows[task_id]["done_claims"]
            if claim["claim_kind"] == "DECLARED_OUTPUT"
        )
        if proof_locators != locators or evidence_rows[task_id]["generated_outputs"] != locators:
            raise ValidationFailure(f"Native V3 proof/evidence locator closure mismatch for {task_id}")
        for case in case_rows[task_id]["cases"]:
            if case["evidence_output_locator_ids"] != locators:
                raise ValidationFailure(f"Native V3 proof case locator closure mismatch for {task_id}")
    _V2.validate_generation(root, {
        **generation,
        "task_graph": {**graph, "schema": "tetra.v1.roadmap.task-graph.v3"},
        "task_io": {**task_io, "schema": "tetra.v1.roadmap.task-io.v2"},
    })


def _schema(schema_id: str, schema_const: str) -> dict[str, Any]:
    return _V2._simple_schema(schema_id, schema_const)


def _strip_v3(text: str) -> str:
    return re.sub(
        r"\n?" + re.escape(MARKER_BEGIN) + r".*?" + re.escape(MARKER_END) + r"\n?",
        "\n", text, flags=re.DOTALL,
    ).rstrip("\n") + "\n"


def _appendix(kind: str) -> str:
    if kind == "dag":
        body = (
            "## Native Toolchain V3 phase projection\n\n"
            "Product Orchestration generation `product-orchestration-v3` preserves all "
            "140 product and six bootstrap task identities. Static G0 outputs are owned by "
            "`V1-000A#implementation -> V1-000H#implementation -> V1-000B#implementation "
            "-> V1-000#implementation`; evidence promotion follows `V1-000A -> V1-000H "
            "-> V1-000B -> V1-000`.\n"
        )
    elif kind == "roadmap":
        body = (
            "## Product Orchestration V3 authority\n\n"
            "The active scheduling generation is `product-orchestration-v3`, bound to "
            "`TD-010F-A8-PRODUCT-CAPSULE-V3`. Historical V1 and V2 generations remain "
            "immutable replay inputs and grant no active Native Toolchain authority.\n"
        )
    else:
        body = (
            "## TD-018 — Native Toolchain V3 Product Orchestration integration\n\n"
            f"- **Authority:** `{NATIVE_AUTHORITY_PATH}` SHA-256 `{NATIVE_AUTHORITY_SHA256}`.\n"
            "- **Decision:** mechanically bind the existing native task chain to the exact "
            "90 schemas, 14 command sources, three Rust patches, and fixed G0 instances.\n"
            "- **Compatibility:** preserve 140+6 identities, two-phase semantics, command-scoped "
            "capabilities, and immutable historical replay.\n"
            "- **Publication:** stage and validate the whole generation; replace the V3 manifest last.\n"
        )
    return f"\n{MARKER_BEGIN}\n{body.rstrip()}\n{MARKER_END}\n"


def _render_outputs(root: Path) -> dict[str, bytes]:
    if hashlib.sha256((root / NATIVE_AUTHORITY_PATH).read_bytes()).hexdigest() != NATIVE_AUTHORITY_SHA256:
        raise ValidationFailure("Native V3 architecture bytes are not frozen authority")
    generation = _build_generation(root)
    validate_generation(root, generation)
    values: dict[str, bytes] = {}
    kernel = _replace(_V2._build_kernel_schema())
    kernel.update({
        "$id": "https://tetra.invalid/schema/v1/roadmap-execution-kernel.v6",
        "title": "Tetra v1 Product Orchestration execution kernel v6",
        "schema": "tetra.v1.roadmap.execution-kernel.v6",
    })
    values[OUTPUT_ORDER[0]] = _json_bytes(kernel)
    mapping = {
        1: "task_graph", 2: "task_io", 3: "capabilities", 4: "evidence",
        5: "proof_modules", 6: "proof_cases", 7: "invalidation", 8: "coverage",
        12: "local_output_catalog",
    }
    for index, key in mapping.items():
        values[OUTPUT_ORDER[index]] = _json_bytes(generation[key])
    values[OUTPUT_ORDER[11]] = _json_bytes(_schema(
        "https://tetra.invalid/schema/v1/roadmap-local-output-catalog.v3",
        "tetra.v1.roadmap.local-output-contract-catalog.v3",
    ))
    json_resolution = _replace(_load(root, "docs/contracts/release/v1-roadmap-json-resolution.v3.json"))
    json_resolution.update({
        "schema": "tetra.v1.roadmap.json-resolution.v4",
        "generation": "product-orchestration-v3",
        "active_schema_store": OUTPUT_ORDER[19],
    })
    values[OUTPUT_ORDER[13]] = _json_bytes(_schema(
        "https://tetra.invalid/schema/v1/roadmap-json-resolution.v4",
        "tetra.v1.roadmap.json-resolution.v4",
    ))
    values[OUTPUT_ORDER[14]] = _json_bytes(json_resolution)
    publication = _replace(_load(root, "docs/contracts/release/v1-roadmap-publication-effects.v2.json"))
    publication.update({
        "schema": "tetra.v1.roadmap.publication-effects.v3",
        "generation": "product-orchestration-v3",
    })
    values[OUTPUT_ORDER[15]] = _json_bytes(_schema(
        "https://tetra.invalid/schema/v1/roadmap-publication-effects.v3",
        "tetra.v1.roadmap.publication-effects.v3",
    ))
    values[OUTPUT_ORDER[16]] = _json_bytes(publication)
    values[OUTPUT_ORDER[17]] = _json_bytes(_schema(
        "https://tetra.invalid/schema/v1/authority-block-registry.v3",
        "tetra.v1.authority-block-registry.v3",
    ))
    block = copy.deepcopy(_load(root, "docs/contracts/release/v1-authority-block-registry.v2.json"))
    block.update({
        "schema": "tetra.v1.authority-block-registry.v3",
        "registry_version": 3, "registry_generation": "5",
        "predecessor": {
            "path": "docs/contracts/release/v1-authority-block-registry.v2.json",
            "raw_sha256": hashlib.sha256(
                (root / "docs/contracts/release/v1-authority-block-registry.v2.json").read_bytes()
            ).hexdigest(),
            "state": "CHAINED_IMMUTABLE",
        },
        "schema_binding": {"path": OUTPUT_ORDER[17], "raw_sha256": "GENERATION_CLOSURE_BOUND"},
    })
    values[OUTPUT_ORDER[18]] = _json_bytes(block, canonical=True)
    values[OUTPUT_ORDER[19]] = _json_bytes({
        "schema": "tetra.v1.roadmap.schema-store.v2",
        "generation": "product-orchestration-v3",
        "schemas": [{"path": path} for path in OUTPUT_ORDER if path.endswith(".schema.json")],
    })
    registry_paths = [*OUTPUT_ORDER, *SOURCE_PATHS]
    values[OUTPUT_ORDER[9]] = _json_bytes({
        "schema": "tetra.v1.roadmap-authority-registry.v5",
        "generation": "product-orchestration-v3", "active_pointer": ACTIVE_POINTER,
        "entries": [{
            "path": path, "kind": "FILE",
            "authority_class": "GENERATION_POINTER" if path == ACTIVE_POINTER else "CONTENT_AUTHORITY",
        } for path in registry_paths],
    })
    output_rows = [{
        "task_id": row["task_id"], "locator": row["locator"],
        "availability_phase": row["availability_phase"], "owner": row["task_id"],
    } for row in generation["local_output_catalog"]["rows"]]
    values[OUTPUT_ORDER[10]] = _json_bytes({
        "schema": "tetra.v1.roadmap.output-content-registry.v4",
        "generation": "product-orchestration-v3", "rows": output_rows,
        "row_count": len(output_rows),
    })
    dag_path = root / OUTPUT_ORDER[21]
    dag = dag_path.read_text(encoding="utf-8") if dag_path.exists() else "# Tetra v1 Product Orchestration V3 dependency projection\n"
    values[OUTPUT_ORDER[21]] = (_strip_v3(dag).rstrip("\n") + _appendix("dag")).encode()
    # These two files are content-bound members of immutable generation V2.
    # V3 closes over their exact predecessor bytes; V3-specific prose lives in
    # the new versioned DAG document so historical replay remains byte-stable.
    values[OUTPUT_ORDER[22]] = (root / OUTPUT_ORDER[22]).read_bytes()
    values[OUTPUT_ORDER[23]] = (root / OUTPUT_ORDER[23]).read_bytes()
    closure_members = [{
        "path": path, "bytes_u64": str(len(values[path])),
        "sha256": hashlib.sha256(values[path]).hexdigest(),
    } for path in OUTPUT_ORDER[:20] + OUTPUT_ORDER[21:24]]
    source_rows = [{
        "path": path, "bytes_u64": str((root / path).stat().st_size),
        "sha256": hashlib.sha256((root / path).read_bytes()).hexdigest(),
    } for path in SOURCE_PATHS]
    values[OUTPUT_ORDER[20]] = _json_bytes({
        "schema": "tetra.v1.roadmap.generation-closure.v2",
        "generation": "product-orchestration-v3", "members": closure_members,
        "member_count": len(closure_members), "source_rows": source_rows,
        "source_row_count": len(source_rows),
    })
    manifest_rows = [{
        "path": path, "bytes_u64": str(len(values[path])),
        "sha256": hashlib.sha256(values[path]).hexdigest(),
    } for path in OUTPUT_ORDER[:-1]]
    digest = hashlib.sha256(
        b"tetra-product-orchestration-v3\0" + b"".join(
            bytes.fromhex(row["sha256"]) for row in [*manifest_rows, *source_rows]
        )
    ).hexdigest()
    values[ACTIVE_POINTER] = _json_bytes({
        "schema": "tetra.v1.authority-manifest.v6", "manifest_version": 3,
        "generation": "product-orchestration-v3", "active": True,
        "predecessor": {
            "path": V2_POINTER,
            "sha256": hashlib.sha256((root / V2_POINTER).read_bytes()).hexdigest(),
            "state": "IMMUTABLE_REPLAY_INPUT",
        },
        "native_authority": generation["native_authority"],
        "content_rows": manifest_rows, "content_row_count": len(manifest_rows),
        "source_rows": source_rows, "source_row_count": len(source_rows),
        "generation_sha256": digest,
        "pointer_publish_policy": "ACTIVE_MANIFEST_REPLACED_LAST",
        "transition_policy": generation["transition_policy"],
        "promotion_policy": generation["promotion_policy"],
    }, canonical=True)
    return {path: values[path] for path in OUTPUT_ORDER}


def _validate_output_bytes(root: Path, outputs: dict[str, bytes]) -> None:
    if tuple(outputs) != OUTPUT_ORDER:
        raise ValidationFailure("partial or reordered Product Orchestration V3 generation")
    manifest = json.loads(outputs[ACTIVE_POINTER])
    for path, row in zip(OUTPUT_ORDER[:-1], manifest["content_rows"], strict=True):
        if row["path"] != path or row["sha256"] != hashlib.sha256(outputs[path]).hexdigest():
            raise ValidationFailure(f"mixed or stale V3 generation member: {path}")
    for path, row in zip(SOURCE_PATHS, manifest["source_rows"], strict=True):
        payload = (root / path).read_bytes()
        if row != {"path": path, "bytes_u64": str(len(payload)), "sha256": hashlib.sha256(payload).hexdigest()}:
            raise ValidationFailure(f"V3 renderer source binding drift: {path}")
    if outputs[ACTIVE_POINTER] != _json_bytes(manifest, canonical=True):
        raise ValidationFailure("V3 active manifest is not canonical JSON")


def run(root: Path, *, write: bool) -> dict[str, Any]:
    root = root.resolve(strict=True)
    outputs = _render_outputs(root)
    _validate_output_bytes(root, outputs)
    if not write:
        stale = [
            path for path, data in outputs.items()
            if not (root / path).is_file() or (root / path).read_bytes() != data
        ]
        if stale:
            raise ValidationFailure("authoritative V3 successor differs: " + ", ".join(stale))
        validate_generation(root, load_generation(root))
        return {"mode": "check", "status": "current", "output_count": len(outputs)}
    journal = root / JOURNAL
    if journal.exists():
        raise ValidationFailure("pending V3 transaction requires manual audit")
    stage = Path(tempfile.mkdtemp(prefix=".product-orchestration-v3-stage-", dir=root / ".workflow"))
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
            "state": "PREPARED", "output_order": list(OUTPUT_ORDER),
            "active_pointer": ACTIVE_POINTER,
        }, canonical=True))
        for index, path in enumerate(OUTPUT_ORDER):
            destination = root / path
            if destination.exists():
                (backups / str(index)).write_bytes(destination.read_bytes())
            destination.parent.mkdir(parents=True, exist_ok=True)
            os.replace(stage / "outputs" / path, destination)
            published.append(path)
        journal.unlink()
        validate_generation(root, load_generation(root))
        return {
            "mode": "write", "status": "published", "output_count": len(outputs),
            "generation_sha256": json.loads(outputs[ACTIVE_POINTER])["generation_sha256"],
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
    parser = argparse.ArgumentParser(description="Native Toolchain V3 Product Orchestration renderer")
    modes = parser.add_mutually_exclusive_group()
    modes.add_argument("--check", action="store_true")
    modes.add_argument("--write", action="store_true")
    options = parser.parse_args(arguments)
    try:
        result = run(ROOT, write=options.write)
    except ValidationFailure as error:
        print(f"product-orchestration-v3: {error}", file=os.sys.stderr)
        return 1
    print(json.dumps(result, sort_keys=True))
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
