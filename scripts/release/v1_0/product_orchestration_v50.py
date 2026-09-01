#!/usr/bin/env python3
"""Publish V50 with coherent V1-022 public-surface ownership."""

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
    """The V50 successor is partial, stale, or authority-incompatible."""


ROOT = Path(__file__).resolve().parents[3]
V49_MODULE_PATH = ROOT / "scripts/release/v1_0/product_orchestration_v49.py"
V49_POINTER = "docs/contracts/release/v1-authority-manifest.v49.json"
V49_POINTER_SHA256 = (
    "d1b2c1c974037830cd15ff4d29dc308d326cff55e81bbd36adb6a70a8d6bda26"
)
TASK_ID = "V1-022"
RUNTIME_TASK_ID = "V1-023I"
SOURCE_PHASE = "V1-022#implementation"
NEXT_READY_PHASE = SOURCE_PHASE
IMPLEMENTATION_PRODUCER_ID = "V1-022.implementation_producer.0"
RUNTIME_IMPLEMENTATION_PRODUCER_ID = "V1-023I.implementation_producer.0"
EXAMPLES_PATH = "examples"
V1_022_OUTPUT_ROWS = {
    "__rt/actors_i386.tetra": ("V1-011", ["V1-011", "V1-022"]),
    "__rt/actors_poc_sysv.tetra": ("V1-011", ["V1-011", "V1-022"]),
    "__rt/actors_poc_win64.tetra": ("V1-011", ["V1-011", "V1-022"]),
    "__rt/actors_sysv.tetra": ("V1-011", ["V1-011", "V1-022"]),
    "__rt/actors_win64.tetra": ("V1-011", ["V1-011", "V1-022"]),
    "docs/user/platform/standard_library_guide.md": (
        "authority-baseline", ["authority-baseline", "V1-022"],
    ),
    "docs/user/standard_library_guide.md": (
        "authority-baseline", ["authority-baseline", "V1-022"],
    ),
    "lib/core/io/io.tetra": (
        "authority-baseline", ["authority-baseline", "V1-022"],
    ),
    "tools/cmd/verify-docs/main_test.go": (
        "authority-baseline",
        ["authority-baseline", "V1-001", "V1-002", "V1-022"],
    ),
    "tools/internal/verifydocs/memory_contract_docs.go": (
        "authority-baseline", ["authority-baseline", "V1-002", "V1-022"],
    ),
}
SUCCESSOR_PATH = (
    "docs/architecture/memory_language_public_surface_successor_v1.md"
)
EXPECTED_EXPANDED_CASE_COUNT = 28_591


def _load_v49_module():
    spec = importlib.util.spec_from_file_location(
        "tetra_product_orchestration_v49_for_v50", V49_MODULE_PATH
    )
    if spec is None or spec.loader is None:
        raise ValidationFailure("Product Orchestration V49 renderer is unavailable")
    module = importlib.util.module_from_spec(spec)
    spec.loader.exec_module(module)
    return module


_V49 = _load_v49_module()
_BASE = _V49._BASE
_PHASE_PROJECTION = _V49._PHASE_PROJECTION
_DIGESTS = _V49._DIGESTS
_V29 = (
    _V49._V48._V47._V46._V45._V44._V43._V42._V41._V40._V39._V38._V37
    ._V36._V35._V34._V33._V32._V31._V30._V29
)

OUTPUT_ORDER = (
    "docs/contracts/release/v1-roadmap-task-graph.v50.json",
    "docs/contracts/release/v1-roadmap-task-io.v50.json",
    "docs/contracts/release/v1-external-capabilities.v49.json",
    "docs/contracts/release/v1-roadmap-evidence-contracts.v49.json",
    "docs/contracts/release/v1-roadmap-proof-modules.v50.json",
    "docs/contracts/release/v1-roadmap-proof-cases.v50.json",
    "docs/contracts/release/v1-roadmap-invalidation-dag.v50.json",
    "docs/contracts/release/v1-roadmap-coverage.v50.json",
    "docs/contracts/release/v1-roadmap-local-output-catalog.v49.json",
    "docs/contracts/release/v1-roadmap-authority-registry.v50.json",
    "docs/contracts/release/v1-roadmap-output-content-registry.v49.json",
    "docs/contracts/release/v1-roadmap-generation-closure.v48.json",
    "docs/plans/2026-08-10-tetra-v1-product-orchestration-v50-v1-022-public-surface.md",
    "docs/contracts/release/v1-authority-manifest.v50.json",
)
ACTIVE_POINTER = OUTPUT_ORDER[-1]
SOURCE_PATHS = (
    V49_POINTER,
    "scripts/release/v1_0/product_orchestration_v49.py",
    "scripts/release/v1_0/validate-v1-roadmap-v49.py",
    (
        "tools/scriptstest/release_v10/"
        "product_orchestration_v49_v1_041s_output_phase_successor_test.py"
    ),
    "scripts/release/v1_0/product_orchestration_v50.py",
    "scripts/release/v1_0/validate-v1-roadmap-v50.py",
    (
        "tools/scriptstest/release_v10/"
        "product_orchestration_v50_v1_022_public_surface_successor_test.py"
    ),
    SUCCESSOR_PATH,
)
JOURNAL = ".product-orchestration-v50-transaction.json"
_PATH_REPLACEMENTS = dict(zip(_V49.OUTPUT_ORDER, OUTPUT_ORDER, strict=True))


def _json_bytes(value: Any, *, canonical: bool = False) -> bytes:
    return _V49._json_bytes(value, canonical=canonical)


def _load(root: Path, relative: str) -> dict[str, Any]:
    value = json.loads((root / relative).read_text(encoding="utf-8"))
    if not isinstance(value, dict):
        raise ValidationFailure(f"JSON root is not an object: {relative}")
    return value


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
        ("product-orchestration-v49", "product-orchestration-v50"),
        ("tetra.v1.roadmap.task-graph.v49", "tetra.v1.roadmap.task-graph.v50"),
        ("tetra.v1.roadmap.task-io.v49", "tetra.v1.roadmap.task-io.v50"),
        ("tetra.v1.external-capabilities.v48", "tetra.v1.external-capabilities.v49"),
        ("tetra.v1.roadmap.evidence-contracts.v48", "tetra.v1.roadmap.evidence-contracts.v49"),
        ("tetra.v1.roadmap.proof-registry.v49", "tetra.v1.roadmap.proof-registry.v50"),
        ("tetra.v1.roadmap.proof-case-manifest.v49", "tetra.v1.roadmap.proof-case-manifest.v50"),
        ("tetra.v1.invalidation-graph.v51", "tetra.v1.invalidation-graph.v52"),
        ("tetra.v1.roadmap.coverage.v49", "tetra.v1.roadmap.coverage.v50"),
        ("tetra.v1.roadmap.local-output-contract-catalog.v48", "tetra.v1.roadmap.local-output-contract-catalog.v49"),
    )
    for old, new in replacements:
        value = value.replace(old, new)
    return value


def _io_task(container: dict[str, Any], task_id: str = TASK_ID) -> dict[str, Any]:
    return next(row for row in container["tasks"] if row["task_id"] == task_id)


def _descendants(
    nodes: list[dict[str, Any]],
    edges: list[dict[str, Any]],
    order: list[str],
    source: str,
) -> list[str]:
    if source not in {row["node_id"] for row in nodes}:
        raise ValidationFailure("V50 invalidation source is absent")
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
        "--proof-cases", OUTPUT_ORDER[5],
        "--task", task_id,
        "--case", "${TETRA_FAILURE_CASE_ID}",
        "--private-stage", "${TETRA_PRIVATE_STAGE}",
        "--capability-receipt-root", "${TETRA_CAPABILITY_RECEIPT_ROOT}",
        "--raw-result", "${TETRA_MUTATION_RESULT}",
    ]


def _graph_task(container: dict[str, Any], task_id: str) -> dict[str, Any]:
    return next(row for row in container["tasks"] if row["id"] == task_id)


def _proof_contract(container: dict[str, Any], task_id: str) -> dict[str, Any]:
    return next(
        row for row in container["proof_contracts"] if row["task_id"] == task_id
    )


def _case_manifest(container: dict[str, Any], task_id: str) -> dict[str, Any]:
    return next(
        row for row in container["task_case_manifests"]
        if row["task_id"] == task_id
    )


def _evidence_contract(container: dict[str, Any], task_id: str) -> dict[str, Any]:
    return next(row for row in container["contracts"] if row["task_id"] == task_id)


def _path_row(
    locator: str,
    *,
    producer: str,
    producer_closure: list[str],
    kind: str = "file",
    digest_rule: str = "sha256-exact-bytes",
) -> dict[str, Any]:
    return {
        "locator": locator,
        "kind": kind,
        "role": "existing_modify",
        "scope": "recursive" if kind == "directory" else "exact",
        "access": "read_write",
        "producer": producer,
        "baseline_producer": "authority-baseline",
        "output_owner": None,
        "producer_closure": producer_closure,
        "baseline_state": "must_exist_with_producer_closure"
        if kind == "directory" else "must_exist",
        "digest_rule": digest_rule,
        "availability_phase": "implementation",
        "consumption_phase": "implementation",
    }


def _implementation_edge(locator: str, producer_id: str) -> dict[str, Any]:
    return {
        "locator": locator,
        "producer_command_id": producer_id,
        "transform_index": 0,
        "publication_boundary": "PRIVATE_STAGE_BEFORE_INTEGRATION",
    }


def _insert_producer(
    closure: list[str],
    producer: str,
    order: dict[str, tuple[int, int, int, str]],
) -> None:
    if producer in closure:
        return
    source_order = order[producer]
    for index, candidate in enumerate(closure):
        if candidate in order and order[candidate] > source_order:
            closure.insert(index, producer)
            return
    closure.append(producer)


def _propagate_v1_022_tool_closure(generation: dict[str, Any]) -> None:
    graph_rows = generation["task_graph"]["tasks"]
    order = {
        row["id"]: (
            row["execution_epoch"], row["unified_barrier"],
            row["lane_rank"], row["id"],
        )
        for row in graph_rows
    }
    changed = set(V1_022_OUTPUT_ROWS)
    for task in generation["task_io"]["tasks"]:
        task_id = task["task_id"]
        if task_id == TASK_ID or order[task_id] <= order[TASK_ID]:
            continue
        for path in task["paths"]:
            locator = path["locator"]
            consumes_changed_path = locator in changed or (
                path["scope"] == "recursive"
                and any(item.startswith(locator.rstrip("/") + "/") for item in changed)
            )
            if not consumes_changed_path:
                continue
            _insert_producer(path["producer_closure"], TASK_ID, order)
            if path["producer"] == "V1-002" and path["scope"] == "recursive":
                path["producer"] = TASK_ID


def _add_output_proof_closure(
    generation: dict[str, Any],
    task_id: str,
    outputs: dict[str, tuple[str, str, str, str]],
) -> None:
    task = _io_task(generation["task_io"], task_id)
    producer_id = f"{task_id}.implementation_producer.0"
    existing_edges = {
        row["locator"]: row for row in task["command_output_edges"]
    }
    for locator in outputs:
        if locator in task["declared_output_locators"] or locator in existing_edges:
            raise ValidationFailure(f"V49 already declares repaired output {locator}")
        existing_edges[locator] = _implementation_edge(locator, producer_id)
    task["declared_output_locators"] = sorted(
        [*task["declared_output_locators"], *outputs], key=str.encode
    )
    task["command_output_edges"] = [
        existing_edges[locator] for locator in task["declared_output_locators"]
    ]

    proof = _proof_contract(generation["proof_modules"], task_id)
    existing_claims = {
        row["output_locator_ids"][0]: row
        for row in proof["done_claims"]
        if row["claim_kind"] == "DECLARED_OUTPUT"
    }
    templates = {
        row["predicate_module_id"]: row for row in existing_claims.values()
    }
    for locator, (predicate, digest_rule, _content_kind, _locator_kind) in (
        outputs.items()
    ):
        template = templates.get(predicate)
        if template is None:
            raise ValidationFailure(
                f"{task_id} lacks a {predicate} output-claim template"
            )
        summary = f"Exact declared output {locator} is valid and producer-bound."
        claim = copy.deepcopy(template)
        claim.update({
            "claim_id": (
                f"TASK.{task_id}.OUTPUT."
                + hashlib.sha256(locator.encode("utf-8")).hexdigest()
            ),
            "summary": summary,
            "provenance_text_sha256": hashlib.sha256(
                summary.encode("utf-8")
            ).hexdigest(),
            "producer_command_ids": [producer_id],
            "output_locator_ids": [locator],
            "predicate_module_id": predicate,
            "predicate_parameters": {
                "digest_rule": digest_rule,
                "locator": locator,
                "producer_command_id": producer_id,
            },
        })
        existing_claims[locator] = claim

    input_locators = [
        row["locator"] for row in task["paths"]
        if row["role"] != "new"
        and not (
            row["role"] == "generated"
            and row["access"] in {"write", "read_write"}
            and row.get("output_owner") == task_id
        )
    ]
    claims = [
        existing_claims[locator] for locator in task["declared_output_locators"]
    ]
    for claim in claims:
        claim["input_locator_ids"] = copy.deepcopy(input_locators)
    aggregate = copy.deepcopy(next(
        row for row in proof["done_claims"] if row["claim_kind"] == "TASK_AGGREGATE"
    ))
    done = _graph_task(
        generation["task_graph"], task_id
    )["authored_task_detail"]["done"]
    aggregate.update({
        "summary": done,
        "provenance_text_sha256": hashlib.sha256(
            done.encode("utf-8")
        ).hexdigest(),
        "input_locator_ids": copy.deepcopy(input_locators),
        "output_locator_ids": copy.deepcopy(task["declared_output_locators"]),
        "producer_command_ids": sorted(set(
            command for row in claims for command in row["producer_command_ids"]
        )),
    })
    aggregate["predicate_parameters"]["required_claim_ids"] = sorted(
        row["claim_id"] for row in claims
    )
    proof["done_claims"] = [*claims, aggregate]

    manifest = _case_manifest(generation["proof_cases"], task_id)
    family = next(
        row for row in proof["universal_case_families"]
        if row["family_id"] == "U04-OUTPUT"
    )
    _V29._regenerate_family_cases(
        task_id, family, manifest, task["declared_output_locators"]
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
        *(row["summary"] for row in claims), aggregate["summary"],
    ]
    evidence = _evidence_contract(generation["evidence"], task_id)
    old_requirements = {
        row["claim_id"]: row for row in evidence["task_specific_requirements"]
    }
    requirements: list[dict[str, Any]] = []
    artifacts: list[dict[str, Any]] = []
    for index, output_claim in enumerate(claims):
        locator = output_claim["output_locator_ids"][0]
        parameters = output_claim["predicate_parameters"]
        previous = old_requirements.get(output_claim["claim_id"])
        if previous is not None:
            requirement = copy.deepcopy(previous)
            artifact = copy.deepcopy(requirement["artifact_validators"][0])
        else:
            requirement = copy.deepcopy(next(
                row for row in evidence["task_specific_requirements"]
                if row["artifact_validators"]
            ))
            _predicate, _digest, content_kind, _locator_kind = outputs[locator]
            artifact = {
                "locator": locator,
                "content_contract_kind": content_kind,
                "schema_id": None,
                "predicate_module_id": output_claim["predicate_module_id"],
                "predicate_parameters_sha256": hashlib.sha256(
                    _json_bytes(parameters, canonical=True)
                ).hexdigest(),
                "validator_command_id": f"{task_id}.domain_validator.0",
            }
        requirement.update({
            "id": f"{task_id}.claim-validator.{index}",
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
    aggregate_requirement = copy.deepcopy(
        old_requirements[aggregate["claim_id"]]
    )
    aggregate_requirement.update({
        "id": f"{task_id}.claim-validator.{len(claims)}",
        "ordered_command_ids": copy.deepcopy(aggregate["producer_command_ids"]),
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
        *(row["claim_id"] for row in claims), aggregate["claim_id"],
    ]
    evidence["evidence_requirements"] = copy.deepcopy(
        task["evidence_requirements"]
    )
    evidence["task_specific_requirements"] = requirements
    evidence["validator_dispatch"]["artifact_contracts"] = artifacts
    evidence["validator_dispatch"]["pass_predicate"][
        "required_claim_ids"
    ] = copy.deepcopy(evidence["claim_ids"])

    catalog = generation["local_output_catalog"]
    for locator, (_predicate, _digest, content_kind, locator_kind) in outputs.items():
        if any(
            row["task_id"] == task_id and row["locator"] == locator
            for row in catalog["rows"]
        ):
            raise ValidationFailure(f"V49 catalog already owns {locator}")
        catalog["rows"].append({
            "task_id": task_id,
            "locator": locator,
            "locator_kind": locator_kind,
            "content_contract_kind": content_kind,
            "schema_id": None,
            "availability_phase": "implementation",
        })
    catalog["rows"].sort(
        key=lambda row: (row["task_id"].encode(), row["locator"].encode())
    )
    if "row_count" in catalog:
        catalog["row_count"] = len(catalog["rows"])


def _repair_v1_022_public_surface(generation: dict[str, Any]) -> None:
    graph = _graph_task(generation["task_graph"], TASK_ID)
    detail = graph["authored_task_detail"]
    old_done = detail["done"]
    if "docs/examples expose only the frozen API" not in old_done:
        raise ValidationFailure("V49 V1-022 public-surface overclaim is absent")
    detail["done"] = old_done.replace(
        "docs/examples expose only the frozen API",
        "current user guides and core doctests expose only the frozen API; "
        "runnable repository examples remain closed until V1-023I",
    )
    detail["implement"][1] += (
        " Treat current user guides, core doctests and mirrored runtime sources "
        "as exact implementation outputs; defer runnable repository example "
        "migration to the runtime-owning V1-023I successor."
    )
    for locator in V1_022_OUTPUT_ROWS:
        entry = f"E:{locator}"
        if entry in detail["files"]:
            raise ValidationFailure(f"V49 already assigns V1-022 file {locator}")
        detail["files"].append(entry)

    task = _io_task(generation["task_io"], TASK_ID)
    existing = {row["locator"] for row in task["paths"]}
    if set(V1_022_OUTPUT_ROWS) & existing:
        raise ValidationFailure("V49 V1-022 exact output gap no longer reproduces")
    for locator, (producer, closure) in V1_022_OUTPUT_ROWS.items():
        row = _path_row(
            locator, producer=producer, producer_closure=copy.deepcopy(closure)
        )
        row["output_owner"] = TASK_ID
        task["paths"].append(row)
    task["paths"].sort(key=lambda row: row["locator"].encode())
    task["negative_tests"] = [
        *task["negative_tests"],
        "Reject a V1-022 proof that claims current docs or runtime mirrors "
        "without owning their exact mutable paths.",
        "Reject a current user guide or core doctest that exposes the removed "
        "public core.alloc_bytes compatibility surface.",
    ]
    outputs = {
        locator: (
            "DECLARED_BYTES_OUTPUT_V1", "sha256-exact-bytes",
            "BYTES", "LOCAL_FILE",
        )
        for locator in V1_022_OUTPUT_ROWS
    }
    _add_output_proof_closure(generation, TASK_ID, outputs)
    _propagate_v1_022_tool_closure(generation)


def _repair_v1_023i_example_successor(generation: dict[str, Any]) -> None:
    graph = _graph_task(generation["task_graph"], RUNTIME_TASK_ID)
    detail = graph["authored_task_detail"]
    if "runnable repository examples expose only the frozen API" in detail["done"]:
        raise ValidationFailure("V49 already assigns runnable example migration")
    detail["done"] += (
        " All runnable repository examples expose only the frozen API and no "
        "public core.alloc_bytes compatibility surface remains."
    )
    detail["implement"][1] += (
        " Migrate every runnable repository example from the removed bare-pointer "
        "allocator to the frozen raw owner API only after provider-backed owner "
        "return execution is available."
    )
    detail["files"].append(f"E:{EXAMPLES_PATH}")
    detail["forbidden"] += (
        " Do not leave a public core.alloc_bytes call in runnable examples or "
        "simulate owner-return behavior before the provider is bound."
    )

    task = _io_task(generation["task_io"], RUNTIME_TASK_ID)
    if any(row["locator"] == EXAMPLES_PATH for row in task["paths"]):
        raise ValidationFailure("V49 V1-023I examples gap no longer reproduces")
    example_path = _path_row(
        EXAMPLES_PATH,
        producer=RUNTIME_TASK_ID,
        producer_closure=["authority-baseline", RUNTIME_TASK_ID],
        kind="directory",
        digest_rule="canonical-tree-sha256",
    )
    example_path["output_owner"] = RUNTIME_TASK_ID
    task["paths"].append(example_path)
    task["paths"].sort(key=lambda row: row["locator"].encode())
    task["negative_tests"] = [
        *task["negative_tests"],
        "Reject any runnable repository example that retains public "
        "core.alloc_bytes or bypasses raw.Allocation ownership.",
    ]
    _add_output_proof_closure(generation, RUNTIME_TASK_ID, {
        EXAMPLES_PATH: (
            "DECLARED_TREE_OUTPUT_V1", "canonical-tree-sha256",
            "TREE", "LOCAL_TREE",
        ),
    })

    v1_094 = _io_task(generation["task_io"], "V1-094")
    downstream = next(
        row for row in v1_094["paths"] if row["locator"] == EXAMPLES_PATH
    )
    if downstream["producer_closure"] != ["authority-baseline", "V1-080"]:
        raise ValidationFailure("V49 V1-094 examples closure drifted")
    downstream["producer_closure"] = [
        "authority-baseline", RUNTIME_TASK_ID, "V1-080",
    ]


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
        raise ValidationFailure("WK-EXE-02 product runner ownership drifted")
    for task in generation["task_io"]["tasks"]:
        command = next(
            row for row in task["commands"] if row["class"] == "mutation_runner"
        )
        if command["argv"] != _mutation_argv(task["task_id"]):
            raise ValidationFailure(f"{task['task_id']} active mutation authority is stale")
        paths = {row["locator"]: row for row in task["paths"]}
        if _BASE.STALE_CORPUS_PATH in paths or not _BASE.EXECUTOR_PATHS.issubset(paths):
            raise ValidationFailure(f"{task['task_id']} product runner owner path drifted")
        for locator in _BASE.EXECUTOR_PATHS:
            row = paths[locator]
            if (
                row["access"] != "read"
                or row["producer"] != "WK-EXE-02"
                or row["baseline_producer"] != "WK-EXE-02"
                or row.get("output_owner") is not None
            ):
                raise ValidationFailure(
                    f"{task['task_id']} product runner ownership binding is invalid"
                )


def _build_generation(root: Path) -> dict[str, Any]:
    predecessor = _V49.load_generation(root)
    _V49.validate_generation(root, predecessor)
    generation = _replace(copy.deepcopy(predecessor))
    generation["generation"] = "product-orchestration-v50"
    generation["task_graph"].update({
        "schema": "tetra.v1.roadmap.task-graph.v50",
        "generation": "product-orchestration-v50",
    })
    generation["task_io"].update({
        "schema": "tetra.v1.roadmap.task-io.v50",
        "generation": "product-orchestration-v50",
    })
    generation["capabilities"]["schema"] = "tetra.v1.external-capabilities.v49"
    generation["evidence"]["schema"] = "tetra.v1.roadmap.evidence-contracts.v49"
    generation["proof_modules"]["schema"] = "tetra.v1.roadmap.proof-registry.v50"
    generation["proof_cases"]["schema"] = "tetra.v1.roadmap.proof-case-manifest.v50"
    generation["coverage"].update({
        "schema": "tetra.v1.roadmap.coverage.v50",
        "generation": "product-orchestration-v50",
    })
    generation["local_output_catalog"].update({
        "schema": "tetra.v1.roadmap.local-output-contract-catalog.v49",
        "generation": "product-orchestration-v50",
    })
    selector_repair = _BASE._refresh_selector_identities(generation["proof_cases"])
    if (
        selector_repair["before"]["case_count"] != _BASE.EXPECTED_STALE_CASE_COUNT
        or selector_repair["after"]["case_count"] != 0
        or selector_repair["changed_case_count"] != _BASE.EXPECTED_STALE_CASE_COUNT
    ):
        raise ValidationFailure("V50 versioned selector refresh is incomplete")
    _repair_v1_022_public_surface(generation)
    _repair_v1_023i_example_successor(generation)
    _BASE._recompute_proof_closure(generation)

    nodes, edges, order = _PHASE_PROJECTION(generation["task_graph"])
    invalidated = _descendants(nodes, edges, order, SOURCE_PHASE)
    generation["invalidation"] = {
        "schema": "tetra.v1.invalidation-graph.v52",
        "generation": "product-orchestration-v50",
        "phase_nodes": nodes,
        "phase_edges": edges,
        "phase_topological_order": order,
        "phase_node_count": len(nodes),
        "phase_edge_count": len(edges),
        "phase_cycle_count": 0,
        "authority_successor_invalidation": {
            "successor_id": "V1_022_PUBLIC_SURFACE_OWNERSHIP_SUCCESSOR_V1",
            "owner_task_id": "V1-100",
            "source_phase_id": SOURCE_PHASE,
            "next_ready_phase_id": NEXT_READY_PHASE,
            "reason": "V1_022_PUBLIC_SURFACE_CLAIM_LACKS_OWNED_OUTPUTS",
            "observed_failure_code": "TASK_DONE_CLAIM_PATH_OWNERSHIP_MISMATCH",
            "mismatched_task_id": TASK_ID,
            "mismatched_command_ids": [
                IMPLEMENTATION_PRODUCER_ID,
                RUNTIME_IMPLEMENTATION_PRODUCER_ID,
            ],
            "v1_022_owned_path_locators": sorted(
                V1_022_OUTPUT_ROWS, key=str.encode
            ),
            "v1_023i_owned_path_locators": [EXAMPLES_PATH],
            "decision_successor_path": SUCCESSOR_PATH,
            "prior_bootstrap_trust_reusable": True,
            "prior_product_implementation_reusable": True,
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


def _validate_proof_digests(generation: dict[str, Any]) -> None:
    proofs = {
        row["task_id"]: row
        for row in generation["proof_modules"]["proof_contracts"]
    }
    cases = {
        row["task_id"]: row
        for row in generation["proof_cases"]["task_case_manifests"]
    }
    if set(proofs) != set(cases):
        raise ValidationFailure("V50 proof/case task closure mismatch")
    total = 0
    for task_id, proof in proofs.items():
        manifest = cases[task_id]
        case_digest = _DIGESTS._case_manifest_digest(manifest)
        projected = copy.deepcopy(proof)
        contract_digest = projected.pop("proof_contract_sha256")
        expected_contract = _DIGESTS._task_digest(
            b"tetra.v1.roadmap.task-proof-contract.v1\0",
            task_id,
            projected,
        )
        if (
            manifest["expanded_case_count"] != len(manifest["cases"])
            or manifest["expanded_case_manifest_sha256"] != case_digest
            or proof["expanded_case_count"] != len(manifest["cases"])
            or proof["expanded_case_manifest_sha256"] != case_digest
            or contract_digest != expected_contract
        ):
            raise ValidationFailure(f"{task_id} V50 proof digest closure mismatch")
        total += len(manifest["cases"])
    if (
        total != EXPECTED_EXPANDED_CASE_COUNT
        or generation["proof_cases"]["expanded_case_count"] != total
    ):
        raise ValidationFailure(
            f"V50 expanded proof-case count is {total}, "
            f"want {EXPECTED_EXPANDED_CASE_COUNT}"
        )


def validate_generation(root: Path, generation: dict[str, Any]) -> None:
    if hashlib.sha256((root / V49_POINTER).read_bytes()).hexdigest() != V49_POINTER_SHA256:
        raise ValidationFailure("immutable Product V49 predecessor drift")
    if generation.get("generation") != "product-orchestration-v50":
        raise ValidationFailure("V50 generation identity mismatch")
    expected_schemas = {
        "task_graph": "tetra.v1.roadmap.task-graph.v50",
        "task_io": "tetra.v1.roadmap.task-io.v50",
        "capabilities": "tetra.v1.external-capabilities.v49",
        "evidence": "tetra.v1.roadmap.evidence-contracts.v49",
        "proof_modules": "tetra.v1.roadmap.proof-registry.v50",
        "proof_cases": "tetra.v1.roadmap.proof-case-manifest.v50",
        "coverage": "tetra.v1.roadmap.coverage.v50",
        "local_output_catalog": "tetra.v1.roadmap.local-output-contract-catalog.v49",
    }
    for key, schema in expected_schemas.items():
        if generation[key].get("schema") != schema:
            raise ValidationFailure(f"V50 {key} schema mismatch")

    selector_issues = _BASE._selector_identity_issues(generation)
    if selector_issues:
        raise ValidationFailure(
            "V50 selector identity mismatch: " + ", ".join(selector_issues[:8])
        )
    _validate_proof_digests(generation)
    mismatches = _BASE._proof_ref_mismatches(generation)
    if mismatches:
        raise ValidationFailure(
            "V50 proof-reference closure mismatch: "
            + ", ".join(sorted(set(mismatches)))
        )
    proofs = {
        row["task_id"]: row
        for row in generation["proof_modules"]["proof_contracts"]
    }
    for evidence in generation["evidence"]["contracts"]:
        proof_sha = proofs[evidence["task_id"]]["proof_contract_sha256"]
        if evidence["validator_dispatch"]["pass_predicate"]["proof_contract_sha256"] != proof_sha:
            raise ValidationFailure(
                f"{evidence['task_id']} V50 evidence dispatch proof hash mismatch"
            )

    encoded = json.dumps(generation, ensure_ascii=False, sort_keys=True)
    stale = [
        old for old, new in zip(_V49.OUTPUT_ORDER, OUTPUT_ORDER, strict=True)
        if old != new and old in encoded
    ]
    if stale:
        raise ValidationFailure("stale V49 authority locator remains: " + ", ".join(stale))
    _validate_runner_ownership(generation)
    _V49._V48._validate_v1_041v_runtime_harness(root, generation)

    task = _io_task(generation["task_io"], TASK_ID)
    paths = {row["locator"]: row for row in task["paths"]}
    edges = {
        row["locator"]: row["producer_command_id"]
        for row in task["command_output_edges"]
    }
    catalog = {
        (row["task_id"], row["locator"]): row
        for row in generation["local_output_catalog"]["rows"]
    }
    for locator in V1_022_OUTPUT_ROWS:
        path = paths.get(locator, {})
        catalog_row = catalog.get((TASK_ID, locator), {})
        if {
            "kind": path.get("kind"),
            "scope": path.get("scope"),
            "access": path.get("access"),
            "owner": path.get("output_owner"),
            "availability": path.get("availability_phase"),
            "consumption": path.get("consumption_phase"),
            "edge": edges.get(locator),
            "catalog": catalog_row.get("availability_phase"),
        } != {
            "kind": "file",
            "scope": "exact",
            "access": "read_write",
            "owner": TASK_ID,
            "availability": "implementation",
            "consumption": "implementation",
            "edge": IMPLEMENTATION_PRODUCER_ID,
            "catalog": "implementation",
        }:
            raise ValidationFailure(f"V1-022 public-surface output drift: {locator}")
        if locator not in task["declared_output_locators"]:
            raise ValidationFailure(f"V1-022 output is undeclared: {locator}")
    done = _graph_task(
        generation["task_graph"], TASK_ID
    )["authored_task_detail"]["done"]
    if (
        "docs/examples expose only" in done
        or "current user guides and core doctests expose only" not in done
        or "runnable repository examples remain closed until V1-023I" not in done
        or "Reject a V1-022 proof that claims current docs or runtime mirrors "
        "without owning their exact mutable paths." not in task["negative_tests"]
    ):
        raise ValidationFailure("V1-022 public-surface successor text drifted")

    runtime_task = _io_task(generation["task_io"], RUNTIME_TASK_ID)
    runtime_paths = {
        row["locator"]: row for row in runtime_task["paths"]
    }
    runtime_edges = {
        row["locator"]: row["producer_command_id"]
        for row in runtime_task["command_output_edges"]
    }
    example = runtime_paths.get(EXAMPLES_PATH, {})
    runtime_done = _graph_task(
        generation["task_graph"], RUNTIME_TASK_ID
    )["authored_task_detail"]["done"]
    if {
        "kind": example.get("kind"),
        "scope": example.get("scope"),
        "access": example.get("access"),
        "owner": example.get("output_owner"),
        "closure": example.get("producer_closure"),
        "edge": runtime_edges.get(EXAMPLES_PATH),
        "catalog": catalog.get(
            (RUNTIME_TASK_ID, EXAMPLES_PATH), {}
        ).get("availability_phase"),
    } != {
        "kind": "directory",
        "scope": "recursive",
        "access": "read_write",
        "owner": RUNTIME_TASK_ID,
        "closure": ["authority-baseline", RUNTIME_TASK_ID],
        "edge": RUNTIME_IMPLEMENTATION_PRODUCER_ID,
        "catalog": "implementation",
    } or "runnable repository examples expose only the frozen API" not in runtime_done:
        raise ValidationFailure("V1-023I runnable-example successor drifted")
    v1_094 = _io_task(generation["task_io"], "V1-094")
    v1_094_examples = next(
        row for row in v1_094["paths"] if row["locator"] == EXAMPLES_PATH
    )
    if v1_094_examples["producer_closure"] != [
        "authority-baseline", RUNTIME_TASK_ID, "V1-080",
    ]:
        raise ValidationFailure("V1-094 examples producer closure is stale")

    graph_order = {
        row["id"]: (
            row["execution_epoch"], row["unified_barrier"],
            row["lane_rank"], row["id"],
        )
        for row in generation["task_graph"]["tasks"]
    }
    changed = set(V1_022_OUTPUT_ROWS)
    for row in generation["task_io"]["tasks"]:
        if row["task_id"] == TASK_ID or graph_order[row["task_id"]] <= graph_order[TASK_ID]:
            continue
        for path in row["paths"]:
            consumes = path["locator"] in changed or (
                path["scope"] == "recursive"
                and any(
                    locator.startswith(path["locator"].rstrip("/") + "/")
                    for locator in changed
                )
            )
            if consumes and TASK_ID not in path["producer_closure"]:
                raise ValidationFailure(
                    f"{row['task_id']} transitive V1-022 producer closure is stale"
                )

    nodes, phase_edges, order = _PHASE_PROJECTION(generation["task_graph"])
    descendants = _descendants(nodes, phase_edges, order, SOURCE_PHASE)
    invalidation = generation["invalidation"]
    successor = invalidation.get("authority_successor_invalidation", {})
    if (
        invalidation["phase_nodes"] != nodes
        or invalidation["phase_edges"] != phase_edges
        or invalidation["phase_topological_order"] != order
        or invalidation["phase_cycle_count"] != 0
        or invalidation["schema"] != "tetra.v1.invalidation-graph.v52"
        or successor.get("successor_id")
        != "V1_022_PUBLIC_SURFACE_OWNERSHIP_SUCCESSOR_V1"
        or successor.get("owner_task_id") != "V1-100"
        or successor.get("source_phase_id") != SOURCE_PHASE
        or successor.get("next_ready_phase_id") != NEXT_READY_PHASE
        or successor.get("reason")
        != "V1_022_PUBLIC_SURFACE_CLAIM_LACKS_OWNED_OUTPUTS"
        or successor.get("observed_failure_code")
        != "TASK_DONE_CLAIM_PATH_OWNERSHIP_MISMATCH"
        or successor.get("mismatched_task_id") != TASK_ID
        or successor.get("mismatched_command_ids") != [
            IMPLEMENTATION_PRODUCER_ID, RUNTIME_IMPLEMENTATION_PRODUCER_ID,
        ]
        or successor.get("v1_022_owned_path_locators") != sorted(
            V1_022_OUTPUT_ROWS, key=str.encode
        )
        or successor.get("v1_023i_owned_path_locators") != [EXAMPLES_PATH]
        or successor.get("decision_successor_path") != SUCCESSOR_PATH
        or successor.get("prior_bootstrap_trust_reusable") is not True
        or successor.get("prior_product_implementation_reusable") is not True
        or successor.get("prior_product_evidence_reusable") is not False
        or successor.get("invalidated_phase_ids") != descendants
        or successor.get("invalidated_phase_count") != 218
        or len(descendants) != 218
    ):
        raise ValidationFailure("V50 successor invalidation closure mismatch")
    for retained in (
        "V1-032R#implementation", "V1-041P#implementation",
        "V1-041T#implementation", "V1-041V#implementation",
        "V1-041S#implementation",
        "V1-061#implementation", "V1-076A#implementation",
    ):
        if retained in descendants:
            raise ValidationFailure(f"V50 invalidates valid predecessor {retained}")


def validate_predecessor(root: Path) -> None:
    if hashlib.sha256((root / V49_POINTER).read_bytes()).hexdigest() != V49_POINTER_SHA256:
        raise ValidationFailure("immutable Product V49 predecessor drift")
    _V49.validate_generation(root, _V49.load_generation(root))


def readiness_report(root: Path, generation: dict[str, Any]) -> dict[str, Any]:
    validate_generation(root, generation)
    return {
        "ready_phase_count": 1,
        "repository_local_phase_ids": [NEXT_READY_PHASE],
        "waiting_external_capabilities": [
            _V49._V48.CAPABILITY_ID,
            "CAP-NATIVE-SOURCE-CAPTURE-V1",
            _DIGESTS.CAPABILITY_V2,
            "CAP-SURFACE-INPUT-SNAPSHOT-V1",
        ],
        "proof_ref_mismatch_count": len(_BASE._proof_ref_mismatches(generation)),
        "selector_identity_mismatch_count": len(
            _BASE._selector_identity_issues(generation)
        ),
        "v1_022_exact_public_surface_output_count": len(V1_022_OUTPUT_ROWS),
        "v1_023i_runnable_example_successor": EXAMPLES_PATH,
        "expanded_proof_case_count": EXPECTED_EXPANDED_CASE_COUNT,
        "invalidated_phase_count": 218,
        "authority_repair_owner_task_id": "V1-100",
        "prior_bootstrap_trust_reusable": True,
        "prior_product_implementation_reusable": True,
        "prior_product_evidence_reusable": False,
    }


def _appendix() -> str:
    return (
        "# Tetra v1 Product Orchestration V50 V1-022 public-surface repair\n\n"
        "V50 preserves immutable V49, bootstrap trust, and every completed "
        "predecessor implementation. V49 requires V1-022 to prove that docs and "
        "examples expose only the frozen Memory API, but gives it no writable "
        "ownership for the current user guides, core doctest or root runtime "
        "mirrors, and gives V1-023I no ownership for the runnable example tree. "
        "V50 assigns ten exact current-surface outputs to V1-022, propagates their "
        "producer closure, and assigns runnable example migration to V1-023I, "
        "where provider-backed owner-return execution opens. It expands the "
        "closed output mutation corpus, refreshes selectors, recomputes every "
        "dependent authority and proof digest, and invalidates exactly 218 "
        "descendants from V1-022#implementation. No public alloc_bytes alias, "
        "compatibility producer, stale restamp, simulated capability or evidence "
        "promotion is admitted.\n"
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
        "schema": "tetra.v1.roadmap-authority-registry.v50",
        "generation": "product-orchestration-v50",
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
        "schema": "tetra.v1.roadmap.output-content-registry.v49",
        "generation": "product-orchestration-v50",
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
        "schema": "tetra.v1.roadmap.generation-closure.v48",
        "generation": "product-orchestration-v50",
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
        b"tetra-product-orchestration-v50\0"
        + b"".join(
            bytes.fromhex(row["sha256"])
            for row in [*content_rows, *source_rows]
        )
    ).hexdigest()
    transition = copy.deepcopy(generation["transition_policy"])
    transition.update({
        "authority_repair_owner_task_id": "V1-100",
        "authority_repair_ready_phase_id": NEXT_READY_PHASE,
        "prior_bootstrap_trust_reusable": True,
        "prior_product_implementation_reusable": True,
        "prior_product_evidence_reusable": False,
    })
    values[ACTIVE_POINTER] = _json_bytes({
        "schema": "tetra.v1.authority-manifest.v50",
        "manifest_version": 50,
        "generation": "product-orchestration-v50",
        "active": True,
        "predecessor": {
            "path": V49_POINTER,
            "sha256": V49_POINTER_SHA256,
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
        raise ValidationFailure("partial or reordered V50 generation")
    manifest = json.loads(outputs[ACTIVE_POINTER])
    for path, row in zip(OUTPUT_ORDER[:-1], manifest["content_rows"], strict=True):
        if row != {
            "path": path,
            "bytes_u64": str(len(outputs[path])),
            "sha256": hashlib.sha256(outputs[path]).hexdigest(),
        }:
            raise ValidationFailure(f"mixed or stale V50 member: {path}")
    for path, row in zip(SOURCE_PATHS, manifest["source_rows"], strict=True):
        payload = (root / path).read_bytes()
        if row != {
            "path": path,
            "bytes_u64": str(len(payload)),
            "sha256": hashlib.sha256(payload).hexdigest(),
        }:
            raise ValidationFailure(f"V50 renderer source binding drift: {path}")
    if outputs[ACTIVE_POINTER] != _json_bytes(manifest, canonical=True):
        raise ValidationFailure("V50 active manifest is not canonical JSON")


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
                "authoritative V50 successor differs: " + ", ".join(stale)
            )
        del outputs
        gc.collect()
        generation = load_generation(root)
        validate_generation(root, generation)
        readiness_report(root, generation)
        return {"mode": "check", "status": "current", "output_count": output_count}

    journal = root / JOURNAL
    if journal.exists():
        raise ValidationFailure("pending V50 transaction requires manual audit")
    stage = Path(tempfile.mkdtemp(prefix=".product-orchestration-v50-stage-", dir=root))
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
            raise ValidationFailure("published V50 member differs: " + ", ".join(stale))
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
        description="Product Orchestration V50 V1-022 public-surface renderer"
    )
    modes = parser.add_mutually_exclusive_group()
    modes.add_argument("--check", action="store_true")
    modes.add_argument("--write", action="store_true")
    options = parser.parse_args(arguments)
    try:
        result = run(ROOT, write=options.write)
    except (ValidationFailure, OSError, KeyError, StopIteration, TypeError, ValueError) as error:
        print(f"product-orchestration-v50: {error}", file=os.sys.stderr)
        return 1
    print(json.dumps(result, sort_keys=True))
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
