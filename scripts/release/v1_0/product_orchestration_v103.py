#!/usr/bin/env python3
"""Publish the V103 Memory CallABI raw-bounds authority successor."""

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
    """The V103 successor is partial, stale, or authority-incompatible."""


ROOT = Path(__file__).resolve().parents[3]
V102_MODULE_PATH = ROOT / "scripts/release/v1_0/product_orchestration_v102.py"
V103_SOURCES_MODULE_PATH = (
    ROOT / "scripts/release/v1_0/product_orchestration_v103_sources.py"
)
V102_POINTER = "docs/contracts/release/v1-authority-manifest.v102.json"
V102_POINTER_SHA256 = (
    "9486fd65599a9f04f4873535f9e042894a91db852e18885595bb4ec08e710b9a"
)
PREDECESSOR_CALL_ABI_SHA256 = (
    "b20981d996e1cae64c91e0fdb9a17f7aadcb07addae7e01eccc4990eaee9075e"
)
SUCCESSOR_CALL_ABI_SHA256 = (
    "a3528d2dd68563f9976dc4e3c297a1fda5a92e360363bf220c5e1ba337877064"
)
SOURCE_PHASE = "V1-013#implementation"
NEXT_READY_PHASE = SOURCE_PHASE
TASK_ID = "V1-013"
SUCCESSOR_PATH = "docs/architecture/memory_callabi_raw_bounds_successor_v1.md"
SCOPED_SCHEMA = "tetra.v1.roadmap.proof-cases.v103"
GLOBAL_SCHEMA = "tetra.v1.roadmap.proof-case-manifest.v103"
OUTPUT_ORDER = (
    "docs/contracts/release/v1-roadmap-task-graph.v103.json",
    "docs/contracts/release/v1-roadmap-task-io.v103.json",
    "docs/contracts/release/v1-external-capabilities.v102.json",
    "docs/contracts/release/v1-roadmap-evidence-contracts.v102.json",
    "docs/contracts/release/v1-roadmap-proof-modules.v103.json",
    "docs/contracts/release/v1-roadmap-proof-cases.v103.json",
    "docs/contracts/release/v1-roadmap-invalidation-dag.v105.json",
    "docs/contracts/release/v1-roadmap-coverage.v103.json",
    "docs/contracts/release/v1-roadmap-local-output-catalog.v102.json",
    "docs/contracts/release/v1-roadmap-authority-registry.v103.json",
    "docs/contracts/release/v1-roadmap-output-content-registry.v102.json",
    "docs/contracts/release/v1-roadmap-generation-closure.v101.json",
    (
        "docs/plans/2026-08-24-tetra-v1-product-orchestration-v103-"
        "memory-callabi-successor.md"
    ),
    "docs/contracts/release/v1-roadmap-proof-cases-v1-023i.v103.json",
    "docs/contracts/release/v1-authority-manifest.v103.json",
)
ACTIVE_POINTER = OUTPUT_ORDER[-1]
GLOBAL_PROOF_CASES_PATH = OUTPUT_ORDER[5]
SCOPED_PROOF_CASES_PATH = OUTPUT_ORDER[13]
JOURNAL = ".product-orchestration-v103-transaction.json"
BOUND_SOURCE_SHA256 = {
    "compiler/internal/callabi/linux_x64_v3.go": (
        "7cfd45cd7d0b4ff195d16ff5bf70417970853620a7f174d4f2bf47ea0e796b30"
    ),
    "compiler/internal/physicalabi/linux_x64.go": (
        "b3e5e294ebe63fed19a4fe3c7c6083497a48ec4ad37ac2356e8ffd5b92251a82"
    ),
    "compiler/internal/lower/lower_callables.go": (
        "cca31261bbb57f7640427efb105292c37e29dfd39ffbdd1fa57d9016245c2601"
    ),
    "compiler/internal/lower/lower_core.go": (
        "f0399b64b7269e05186a562fdcf6d2743f0a9d96d6d6cea3688945409b90aa74"
    ),
    "compiler/internal/lower/lower_expressions.go": (
        "c50e0a4e1156c2dd3425320a97d4583e3df0990a587b1269b9d3b9614560678d"
    ),
    "compiler/internal/lower/lower_owner_token_abi.go": (
        "eae1cdaefe7b599dccc392897b92c5066e7b1a331c0b07340017509bc99c6059"
    ),
    "compiler/internal/buildruntime/actors/actor_dispatch.go": (
        "71b8750b910fb679353d7aa971f0927639d191ed3337db32eddf19d20f945707"
    ),
    "compiler/internal/callabi/callabi_v3_test.go": (
        "bc9daf8b32006a2a069b4c5e7730ef0e560e546ea62014bf2820d2eb63996e19"
    ),
    "compiler/internal/physicalabi/linux_x64_test.go": (
        "c56f324727d4eae0165de174739b2dcf5b6de9fa6f941f0029d9ac98c53ed657"
    ),
    "compiler/internal/lower/callabi_v3_test.go": (
        "397c1ee5e0e82a2e743a2ae62dbf3505ded65bf4e86a4d5410f09a9ea9aa300f"
    ),
}


def _load_module(path: Path, name: str):
    spec = importlib.util.spec_from_file_location(name, path)
    if spec is None or spec.loader is None:
        raise ValidationFailure(f"required V103 module is unavailable: {path}")
    module = importlib.util.module_from_spec(spec)
    spec.loader.exec_module(module)
    return module


_V102 = _load_module(
    V102_MODULE_PATH,
    "tetra_product_orchestration_v102_for_v103",
)
_SOURCES = _load_module(
    V103_SOURCES_MODULE_PATH,
    "tetra_product_orchestration_v103_sources",
)
_BASE = _V102._BASE
_PHASE_PROJECTION = _V102._PHASE_PROJECTION
SOURCE_PATHS = tuple(_SOURCES.SOURCE_PATHS)
PREDECESSOR_SOURCE_COMMIT = _SOURCES.PREDECESSOR_SOURCE_COMMIT
_PATH_REPLACEMENTS = dict(zip(_V102.OUTPUT_ORDER, OUTPUT_ORDER, strict=True))
_V102_GENERATION_CACHE: dict[str, Any] | None = None
_V102_GENERATION_ROOT: Path | None = None
_V103_GENERATION_CACHE: dict[str, Any] | None = None
_V103_GENERATION_ROOT: Path | None = None


def _json_bytes(value: Any, *, canonical: bool = False) -> bytes:
    return _V102._json_bytes(value, canonical=canonical)


def _load(root: Path, relative: str) -> dict[str, Any]:
    return _V102._load(root, relative)


def _bytes_row(path: str, payload: bytes) -> dict[str, str]:
    return {
        "path": path,
        "bytes_u64": str(len(payload)),
        "sha256": hashlib.sha256(payload).hexdigest(),
    }


def _safe_source_path(path: str) -> bool:
    pure = PurePosixPath(path)
    return (
        bool(path)
        and "\\" not in path
        and not pure.is_absolute()
        and ".." not in pure.parts
        and str(pure) == path
    )


def _validate_source_inventory(root: Path) -> None:
    if tuple(sorted(SOURCE_PATHS)) != SOURCE_PATHS:
        raise ValidationFailure("V103 source inventory is not sorted")
    if len(set(SOURCE_PATHS)) != len(SOURCE_PATHS):
        raise ValidationFailure("V103 source inventory has duplicate paths")
    required = {
        V102_POINTER,
        "scripts/release/v1_0/product_orchestration_v102.py",
        "scripts/release/v1_0/validate-v1-roadmap-v102.py",
        (
            "tools/scriptstest/release_v10/"
            "product_orchestration_v102_canonical_json_successor_test.py"
        ),
        "scripts/release/v1_0/product_orchestration_v103.py",
        "scripts/release/v1_0/product_orchestration_v103_sources.py",
        "scripts/release/v1_0/validate-v1-roadmap-v103.py",
        (
            "tools/scriptstest/release_v10/"
            "product_orchestration_v103_memory_callabi_successor_test.py"
        ),
        SUCCESSOR_PATH,
        "docs/generated/manifest.json",
    }
    missing = sorted(required.difference(SOURCE_PATHS))
    if missing:
        raise ValidationFailure(
            "V103 required source bindings are absent: " + ", ".join(missing)
        )
    for path in SOURCE_PATHS:
        if not _safe_source_path(path) or not (root / path).is_file():
            raise ValidationFailure(f"V103 source path is invalid: {path}")


def _path_set_digest(paths: tuple[str, ...]) -> str:
    payload = "".join(path + "\n" for path in paths).encode("utf-8")
    return hashlib.sha256(payload).hexdigest()


def _source_content_set_digest(root: Path) -> str:
    digest = hashlib.sha256(b"tetra-v103-source-content-set\0")
    for path in SOURCE_PATHS:
        digest.update(path.encode("utf-8"))
        digest.update(b"\0")
        digest.update(hashlib.sha256((root / path).read_bytes()).digest())
    return digest.hexdigest()


def validate_v102_snapshot(root: Path) -> None:
    global _V102_GENERATION_CACHE, _V102_GENERATION_ROOT
    root = root.resolve(strict=True)
    raw = (root / V102_POINTER).read_bytes()
    if hashlib.sha256(raw).hexdigest() != V102_POINTER_SHA256:
        raise ValidationFailure("immutable Product V102 predecessor drift")
    manifest = json.loads(raw)
    if raw != _json_bytes(manifest, canonical=True):
        raise ValidationFailure("immutable Product V102 predecessor is not canonical")
    if (
        manifest.get("schema") != "tetra.v1.authority-manifest.v102"
        or manifest.get("manifest_version") != 102
        or not manifest.get("active")
        or manifest.get("content_row_count") != len(_V102.OUTPUT_ORDER) - 1
        or len(manifest.get("content_rows", [])) != len(_V102.OUTPUT_ORDER) - 1
    ):
        raise ValidationFailure("immutable Product V102 identity drift")
    for path, row in zip(
        _V102.OUTPUT_ORDER[:-1],
        manifest["content_rows"],
        strict=True,
    ):
        payload = (root / path).read_bytes()
        if row != _bytes_row(path, payload):
            raise ValidationFailure(f"immutable Product V102 content drift: {path}")
    if _V102_GENERATION_CACHE is not None and _V102_GENERATION_ROOT == root:
        return
    generation = _V102.load_generation(root)
    if (
        generation.get("generation") != "product-orchestration-v102"
        or generation["task_graph"].get("schema")
        != "tetra.v1.roadmap.task-graph.v102"
        or generation["task_io"].get("schema")
        != "tetra.v1.roadmap.task-io.v102"
        or generation["proof_modules"].get("schema")
        != "tetra.v1.roadmap.proof-registry.v102"
        or generation["proof_cases"].get("schema")
        != "tetra.v1.roadmap.proof-case-manifest.v102"
    ):
        raise ValidationFailure("immutable Product V102 generation identity drift")
    _V102_GENERATION_CACHE = generation
    _V102_GENERATION_ROOT = root


def load_v102_generation(root: Path) -> dict[str, Any]:
    validate_v102_snapshot(root)
    if _V102_GENERATION_CACHE is None:
        raise ValidationFailure("validated Product V102 predecessor is absent")
    return copy.deepcopy(_V102_GENERATION_CACHE)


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
        ("product-orchestration-v102", "product-orchestration-v103"),
        ("tetra.v1.roadmap.task-graph.v102", "tetra.v1.roadmap.task-graph.v103"),
        ("tetra.v1.roadmap.task-io.v102", "tetra.v1.roadmap.task-io.v103"),
        ("tetra.v1.external-capabilities.v101", "tetra.v1.external-capabilities.v102"),
        (
            "tetra.v1.roadmap.evidence-contracts.v101",
            "tetra.v1.roadmap.evidence-contracts.v102",
        ),
        (
            "tetra.v1.roadmap.proof-registry.v102",
            "tetra.v1.roadmap.proof-registry.v103",
        ),
        (
            "tetra.v1.roadmap.proof-case-manifest.v102",
            "tetra.v1.roadmap.proof-case-manifest.v103",
        ),
        ("tetra.v1.roadmap.proof-cases.v102", SCOPED_SCHEMA),
        ("tetra.v1.invalidation-graph.v104", "tetra.v1.invalidation-graph.v105"),
        ("tetra.v1.roadmap.coverage.v102", "tetra.v1.roadmap.coverage.v103"),
        (
            "tetra.v1.roadmap.local-output-contract-catalog.v101",
            "tetra.v1.roadmap.local-output-contract-catalog.v102",
        ),
        (
            "tetra.v1.roadmap-authority-registry.v102",
            "tetra.v1.roadmap-authority-registry.v103",
        ),
        (
            "tetra.v1.roadmap.output-content-registry.v101",
            "tetra.v1.roadmap.output-content-registry.v102",
        ),
        (
            "tetra.v1.roadmap.generation-closure.v100",
            "tetra.v1.roadmap.generation-closure.v101",
        ),
        ("tetra.v1.authority-manifest.v102", "tetra.v1.authority-manifest.v103"),
    ):
        value = value.replace(old, new)
    return value


def _io_task(container: dict[str, Any], task_id: str) -> dict[str, Any]:
    return next(row for row in container["tasks"] if row["task_id"] == task_id)


def _proof_contract(container: dict[str, Any], task_id: str) -> dict[str, Any]:
    return next(row for row in container["proof_contracts"] if row["task_id"] == task_id)


def _mutation_argv(task_id: str) -> list[str]:
    return [
        "$" "{TETRA_ROADMAP_EXEC}",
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
        "$" "{TETRA_FAILURE_CASE_ID}",
        "--private-stage",
        "$" "{TETRA_PRIVATE_STAGE}",
        "--capability-receipt-root",
        "$" "{TETRA_CAPABILITY_RECEIPT_ROOT}",
        "--raw-result",
        "$" "{TETRA_MUTATION_RESULT}",
    ]


def _descendants(
    nodes: list[dict[str, Any]],
    edges: list[dict[str, Any]],
    order: list[str],
    source: str,
) -> list[str]:
    return _V102._descendants(nodes, edges, order, source)


def validate_memory_callabi_successor(root: Path) -> None:
    validate_v102_snapshot(root)
    _validate_source_inventory(root)
    text = (root / SUCCESSOR_PATH).read_text(encoding="utf-8")
    tick = chr(96)
    required_rows = (
        (
            f"{tick}{V102_POINTER}{tick} with exact SHA-256\n"
            f"{tick}{V102_POINTER_SHA256}{tick}"
        ),
        (
            "Predecessor hidden-call-ABI SHA-256:\n"
            f"{tick}{PREDECESSOR_CALL_ABI_SHA256}{tick}"
        ),
        (
            "Canonical successor hidden-call-ABI SHA-256:\n"
            f"{tick}{SUCCESSOR_CALL_ABI_SHA256}{tick}"
        ),
        (
            "V103 invalidates the exact closure rooted\n"
            f"at {tick}V1-013#implementation{tick}"
        ),
        "It does not\nauthorize external publication.",
    )
    for row in required_rows:
        if row not in text:
            raise ValidationFailure(f"V103 successor decision row drifted: {row}")
    begin = "Canonical successor preimage:\n\n" + tick * 3 + "text\n"
    end = tick * 3 + "\n<!-- TETRA-AUTHORITY-DIGEST-V1"
    if text.count(begin) != 1 or text.count(end) != 1:
        raise ValidationFailure("V103 canonical successor preimage is absent")
    preimage = text.split(begin, 1)[1].split(end, 1)[0]
    if hashlib.sha256(preimage.encode("utf-8")).hexdigest() != SUCCESSOR_CALL_ABI_SHA256:
        raise ValidationFailure("V103 canonical successor preimage digest drifted")
    for path, expected in BOUND_SOURCE_SHA256.items():
        observed = hashlib.sha256((root / path).read_bytes()).hexdigest()
        binding = f"{tick}{path}{tick}:\n  {tick}{expected}{tick}"
        if observed != expected or binding not in text:
            raise ValidationFailure(f"V103 exact source review binding drifted: {path}")


def write_contract_sources(root: Path) -> dict[str, Any]:
    validate_memory_callabi_successor(root)
    return {"mode": "write-contracts", "status": "current", "written": []}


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
        "generation": "product-orchestration-v103",
        "task_case_manifests": [copy.deepcopy(manifest)],
    }


def _successor_invalidation(root: Path, invalidated: list[str]) -> dict[str, Any]:
    return {
        "successor_id": "MEMORY_CALLABI_RAW_BOUNDS_SUCCESSOR_V1",
        "owner_task_id": "V1-100",
        "source_phase_id": SOURCE_PHASE,
        "source_phase_ids": [SOURCE_PHASE],
        "next_ready_phase_id": NEXT_READY_PHASE,
        "reason": "MEMORY_CALLABI_RAW_BOUNDS_TRANSPORT_CONTRADICTION",
        "observed_failure_codes": [
            "TETRA_MEMRT_RAW_BOUNDS_ABI_MISMATCH",
            "TETRA_MEMRT_RAW_BOUNDS_RUNTIME_MISMATCH",
        ],
        "mismatched_task_ids": [TASK_ID],
        "mismatched_command_ids": [],
        "mismatched_output_locators": [],
        "decision_successor_path": SUCCESSOR_PATH,
        "predecessor_source_commit": PREDECESSOR_SOURCE_COMMIT,
        "predecessor_memory_callabi_sha256": PREDECESSOR_CALL_ABI_SHA256,
        "successor_memory_callabi_sha256": SUCCESSOR_CALL_ABI_SHA256,
        "fixed_point_successor_count": 16,
        "source_binding_count": len(SOURCE_PATHS),
        "source_path_set_sha256": _path_set_digest(SOURCE_PATHS),
        "source_content_set_sha256": _source_content_set_digest(root),
        "locator_change": "NONE",
        "access_change": "NONE",
        "producer_change": "NONE",
        "output_owner_change": "NONE",
        "availability_phase_change": "NONE",
        "consumption_phase_change": "NONE",
        "added_input_locators": [],
        "added_output_locators": [],
        "added_environment_bindings": [],
        "focused_command_change": "NONE",
        "repaired_authority_locators": list(OUTPUT_ORDER),
        "repaired_contract_fields": [
            "memory_callabi_raw_bounds_transport",
            "fixed_point_digest_projection",
            "complete_changed_source_binding",
        ],
        "prior_bootstrap_trust_reusable": True,
        "prior_product_implementation_reusable_outside_invalidation": True,
        "prior_product_evidence_reusable": False,
        "invalidated_phase_ids": invalidated,
        "invalidated_phase_count": len(invalidated),
    }


def _build_generation_uncached(root: Path) -> dict[str, Any]:
    validate_memory_callabi_successor(root)
    predecessor = load_v102_generation(root)
    generation = _replace(copy.deepcopy(predecessor))
    generation["generation"] = "product-orchestration-v103"
    schemas = {
        "task_graph": "tetra.v1.roadmap.task-graph.v103",
        "task_io": "tetra.v1.roadmap.task-io.v103",
        "capabilities": "tetra.v1.external-capabilities.v102",
        "evidence": "tetra.v1.roadmap.evidence-contracts.v102",
        "proof_modules": "tetra.v1.roadmap.proof-registry.v103",
        "proof_cases": GLOBAL_SCHEMA,
        "coverage": "tetra.v1.roadmap.coverage.v103",
        "local_output_catalog": (
            "tetra.v1.roadmap.local-output-contract-catalog.v102"
        ),
    }
    for key, schema in schemas.items():
        generation[key].update(
            {"schema": schema, "generation": "product-orchestration-v103"}
        )
    selector_repair = _BASE._refresh_selector_identities(generation["proof_cases"])
    if (
        selector_repair["before"]["case_count"] <= 0
        or selector_repair["after"]["case_count"] != 0
        or selector_repair["changed_case_count"]
        != selector_repair["before"]["case_count"]
    ):
        raise ValidationFailure("V103 versioned selector refresh is incomplete")
    _BASE._recompute_proof_closure(generation)
    generation["scoped_proof_cases"] = _proof_cases_for_v1_023i(generation)
    nodes, edges, order = _PHASE_PROJECTION(generation["task_graph"])
    invalidated = _descendants(nodes, edges, order, SOURCE_PHASE)
    if len(invalidated) != 250 or invalidated[0] != NEXT_READY_PHASE:
        raise ValidationFailure("V103 Memory CallABI invalidation closure drifted")
    generation["invalidation"] = {
        "schema": "tetra.v1.invalidation-graph.v105",
        "generation": "product-orchestration-v103",
        "phase_nodes": nodes,
        "phase_edges": edges,
        "phase_topological_order": order,
        "phase_node_count": len(nodes),
        "phase_edge_count": len(edges),
        "phase_cycle_count": 0,
        "authority_successor_invalidation": _successor_invalidation(root, invalidated),
    }
    transition = copy.deepcopy(generation["transition_policy"])
    transition.update(
        {
            "authority_repair_owner_task_id": "V1-100",
            "authority_repair_ready_phase_id": NEXT_READY_PHASE,
            "authority_repair_root_phase_ids": [SOURCE_PHASE],
            "predecessor_memory_callabi_sha256": PREDECESSOR_CALL_ABI_SHA256,
            "successor_memory_callabi_sha256": SUCCESSOR_CALL_ABI_SHA256,
            "prior_bootstrap_trust_reusable": True,
            "prior_product_implementation_reusable_outside_invalidation": True,
            "prior_product_evidence_reusable": False,
        }
    )
    generation["transition_policy"] = transition
    return generation


def _build_generation(root: Path) -> dict[str, Any]:
    global _V103_GENERATION_CACHE, _V103_GENERATION_ROOT
    root = root.resolve(strict=True)
    if _V103_GENERATION_CACHE is None or _V103_GENERATION_ROOT != root:
        _V103_GENERATION_CACHE = _build_generation_uncached(root)
        _V103_GENERATION_ROOT = root
    return copy.deepcopy(_V103_GENERATION_CACHE)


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


def _validate_contract_delta(root: Path, generation: dict[str, Any]) -> None:
    expected = _replace(copy.deepcopy(load_v102_generation(root)))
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
        "native_authority",
        "promotion_policy",
    ):
        if generation[key] != expected[key]:
            raise ValidationFailure(f"V103 unexpected Product contract delta: {key}")


def _validate_proof_closure(root: Path, generation: dict[str, Any]) -> None:
    selector_issues = _BASE._selector_identity_issues(generation)
    if selector_issues:
        raise ValidationFailure(
            "V103 selector identity mismatch: " + ", ".join(selector_issues[:8])
        )
    mismatches = _BASE._proof_ref_mismatches(generation)
    if mismatches:
        raise ValidationFailure(
            "V103 proof-reference closure mismatch: "
            + ", ".join(sorted(set(mismatches)))
        )
    recomputed = copy.deepcopy(generation)
    _BASE._recompute_proof_closure(recomputed)
    for key in ("proof_modules", "proof_cases", "task_io", "evidence"):
        if recomputed[key] != generation[key]:
            raise ValidationFailure(f"V103 {key} digest closure drifted")
    predecessor = load_v102_generation(root)
    old_manifests = {
        row["task_id"]: row
        for row in predecessor["proof_cases"]["task_case_manifests"]
    }
    for manifest in generation["proof_cases"]["task_case_manifests"]:
        if len(manifest["cases"]) != len(old_manifests[manifest["task_id"]]["cases"]):
            raise ValidationFailure(
                f"V103 {manifest['task_id']} proof-case cardinality drifted"
            )
    if (
        generation["proof_cases"]["expanded_case_count"]
        != predecessor["proof_cases"]["expanded_case_count"]
    ):
        raise ValidationFailure("V103 global proof-case cardinality drifted")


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
        raise ValidationFailure("WK-EXE-02 V103 product runner ownership drifted")
    for task in generation["task_io"]["tasks"]:
        mutation = next(
            row for row in task["commands"] if row["class"] == "mutation_runner"
        )
        if mutation["argv"] != _mutation_argv(task["task_id"]):
            raise ValidationFailure(f"{task['task_id']} V103 mutation authority is stale")
        paths = {row["locator"]: row for row in task["paths"]}
        if _BASE.STALE_CORPUS_PATH in paths or not _BASE.EXECUTOR_PATHS.issubset(paths):
            raise ValidationFailure(
                f"{task['task_id']} V103 product runner owner path drifted"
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
        or scoped.get("generation") != "product-orchestration-v103"
        or scoped.get("product_task_count") != 1
        or scoped.get("bootstrap_task_count") != 0
        or scoped.get("unified_task_count") != 1
        or scoped.get("expanded_case_count") != len(expected["cases"])
        or scoped.get("task_case_manifests") != [expected]
    ):
        raise ValidationFailure("V103 scoped V1-023I registry drifted")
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
            raise ValidationFailure(f"V103 proof input binding drifted: {locator}")
    command = next(
        row
        for row in task["commands"]
        if row["id"] == "V1-023I.domain_validator.0"
    )
    proof_path = command["argv"][command["argv"].index("--proof-cases") + 1]
    if proof_path != SCOPED_PROOF_CASES_PATH:
        raise ValidationFailure("V103 V1-023I command lost scoped registry")


def _validate_invalidation(root: Path, generation: dict[str, Any]) -> None:
    nodes, edges, order = _PHASE_PROJECTION(generation["task_graph"])
    invalidated = _descendants(nodes, edges, order, SOURCE_PHASE)
    invalidation = generation["invalidation"]
    successor = invalidation.get("authority_successor_invalidation", {})
    if (
        invalidation.get("schema") != "tetra.v1.invalidation-graph.v105"
        or invalidation.get("generation") != "product-orchestration-v103"
        or invalidation.get("phase_nodes") != nodes
        or invalidation.get("phase_edges") != edges
        or invalidation.get("phase_topological_order") != order
        or invalidation.get("phase_node_count") != len(nodes)
        or invalidation.get("phase_edge_count") != len(edges)
        or invalidation.get("phase_cycle_count") != 0
        or successor != _successor_invalidation(root, invalidated)
        or len(invalidated) != 250
        or invalidated[0] != NEXT_READY_PHASE
    ):
        raise ValidationFailure("V103 successor invalidation closure mismatch")
    for retained in (
        "V1-001#implementation",
        "V1-002#implementation",
        "V1-003#implementation",
        "V1-011#implementation",
        "V1-012#implementation",
        "V1-100#implementation",
        "V1-101#implementation",
    ):
        if retained in invalidated:
            raise ValidationFailure(f"V103 invalidated retained phase {retained}")


def validate_generation(root: Path, generation: dict[str, Any]) -> None:
    validate_memory_callabi_successor(root)
    if generation.get("generation") != "product-orchestration-v103":
        raise ValidationFailure("V103 generation identity mismatch")
    schemas = {
        "task_graph": "tetra.v1.roadmap.task-graph.v103",
        "task_io": "tetra.v1.roadmap.task-io.v103",
        "capabilities": "tetra.v1.external-capabilities.v102",
        "evidence": "tetra.v1.roadmap.evidence-contracts.v102",
        "proof_modules": "tetra.v1.roadmap.proof-registry.v103",
        "proof_cases": GLOBAL_SCHEMA,
        "coverage": "tetra.v1.roadmap.coverage.v103",
        "local_output_catalog": (
            "tetra.v1.roadmap.local-output-contract-catalog.v102"
        ),
    }
    for key, schema in schemas.items():
        if generation[key].get("schema") != schema:
            raise ValidationFailure(f"V103 {key} schema mismatch")
        if generation[key].get("generation") != "product-orchestration-v103":
            raise ValidationFailure(f"V103 {key} generation mismatch")
    stale_probe = copy.deepcopy(generation)
    stale_probe["invalidation"]["authority_successor_invalidation"][
        "repaired_authority_locators"
    ] = []
    encoded = json.dumps(stale_probe, ensure_ascii=False, sort_keys=True)
    stale = [
        old
        for old, new in _PATH_REPLACEMENTS.items()
        if old != new and old in encoded
    ]
    if stale:
        raise ValidationFailure(
            "stale V102 authority locator remains: " + ", ".join(stale)
        )
    _validate_contract_delta(root, generation)
    _validate_invalidation(root, generation)
    _validate_proof_closure(root, generation)
    _validate_runner_ownership(generation)
    _validate_scoped_registry(generation)
    if generation != _build_generation(root):
        raise ValidationFailure("V103 generation differs from the exact successor")


def readiness_report(root: Path, generation: dict[str, Any]) -> dict[str, Any]:
    validate_generation(root, generation)
    invalidated = generation["invalidation"]["authority_successor_invalidation"][
        "invalidated_phase_ids"
    ]
    proof = _proof_contract(generation["proof_modules"], TASK_ID)
    return {
        "ready_phase_count": 1,
        "next_ready_phase": NEXT_READY_PHASE,
        "repository_local_phase_ids": [NEXT_READY_PHASE],
        "proof_ref_mismatch_count": len(_BASE._proof_ref_mismatches(generation)),
        "selector_identity_mismatch_count": len(
            _BASE._selector_identity_issues(generation)
        ),
        "v1_013_expanded_proof_case_count": proof["expanded_case_count"],
        "expanded_proof_case_count": generation["proof_cases"][
            "expanded_case_count"
        ],
        "invalidated_phase_count": len(invalidated),
        "authority_repair_owner_task_id": "V1-100",
        "source_binding_count": len(SOURCE_PATHS),
        "prior_bootstrap_trust_reusable": True,
        "prior_product_implementation_reusable_outside_invalidation": True,
        "prior_product_evidence_reusable": False,
    }


def _appendix() -> str:
    return (
        "# Tetra v1 Product Orchestration V103 Memory CallABI successor\n\n"
        "V103 preserves immutable V102. It replaces the hidden Memory CallABI\n"
        "with the raw-pointer bounds successor. It binds the complete changed\n"
        f"source set of {len(SOURCE_PATHS)} files. The V1-013 implementation\n"
        "closure contains 250 phases. V1-013 is the next repository-local\n"
        "implementation phase. External publication is not authorized.\n"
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
        values[OUTPUT_ORDER[index]] = _json_bytes(generation[key], canonical=True)
    registry_paths = [*OUTPUT_ORDER, *SOURCE_PATHS]
    values[OUTPUT_ORDER[9]] = _json_bytes(
        {
            "schema": "tetra.v1.roadmap-authority-registry.v103",
            "generation": "product-orchestration-v103",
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
            "schema": "tetra.v1.roadmap.output-content-registry.v102",
            "generation": "product-orchestration-v103",
            "rows": output_rows,
            "row_count": len(output_rows),
        },
        canonical=True,
    )
    values[OUTPUT_ORDER[12]] = _appendix().encode("utf-8")
    values[SCOPED_PROOF_CASES_PATH] = _json_bytes(
        generation["scoped_proof_cases"],
        canonical=True,
    )
    source_rows = [
        _bytes_row(path, (root / path).read_bytes()) for path in SOURCE_PATHS
    ]
    closure_paths = [*OUTPUT_ORDER[:11], OUTPUT_ORDER[12], OUTPUT_ORDER[13]]
    closure_members = [_bytes_row(path, values[path]) for path in closure_paths]
    values[OUTPUT_ORDER[11]] = _json_bytes(
        {
            "schema": "tetra.v1.roadmap.generation-closure.v101",
            "generation": "product-orchestration-v103",
            "members": closure_members,
            "member_count": len(closure_members),
            "source_rows": source_rows,
            "source_row_count": len(source_rows),
        },
        canonical=True,
    )
    content_rows = [_bytes_row(path, values[path]) for path in OUTPUT_ORDER[:-1]]
    generation_digest = hashlib.sha256(
        b"tetra-product-orchestration-v103\0"
        + b"".join(
            bytes.fromhex(row["sha256"])
            for row in [*content_rows, *source_rows]
        )
    ).hexdigest()
    values[ACTIVE_POINTER] = _json_bytes(
        {
            "schema": "tetra.v1.authority-manifest.v103",
            "manifest_version": 103,
            "generation": "product-orchestration-v103",
            "active": True,
            "predecessor": {
                "path": V102_POINTER,
                "sha256": V102_POINTER_SHA256,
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
        raise ValidationFailure("partial or reordered V103 generation")
    for path, payload in outputs.items():
        if path == OUTPUT_ORDER[12]:
            continue
        value = json.loads(payload)
        if payload != _json_bytes(value, canonical=True):
            raise ValidationFailure(f"noncanonical V103 JSON member: {path}")
    manifest = json.loads(outputs[ACTIVE_POINTER])
    for path, row in zip(OUTPUT_ORDER[:-1], manifest["content_rows"], strict=True):
        if row != _bytes_row(path, outputs[path]):
            raise ValidationFailure(f"mixed or stale V103 member: {path}")
    for path, row in zip(SOURCE_PATHS, manifest["source_rows"], strict=True):
        if row != _bytes_row(path, (root / path).read_bytes()):
            raise ValidationFailure(f"V103 renderer source binding drift: {path}")
    if outputs[ACTIVE_POINTER] != _json_bytes(manifest, canonical=True):
        raise ValidationFailure("V103 active manifest is not canonical JSON")


def _matches_output(path: Path, expected: bytes) -> bool:
    return _V102._matches_output(path, expected)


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
                "authoritative V103 successor differs: " + ", ".join(stale)
            )
        del outputs
        gc.collect()
        generation = load_generation(root)
        validate_generation(root, generation)
        readiness_report(root, generation)
        return {"mode": "check", "status": "current", "output_count": output_count}

    journal = root / JOURNAL
    if journal.exists():
        raise ValidationFailure("pending V103 transaction requires manual audit")
    stage = Path(
        tempfile.mkdtemp(prefix=".product-orchestration-v103-stage-", dir=root)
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
                "published V103 member differs: " + ", ".join(stale)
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
        description="Product Orchestration V103 Memory CallABI renderer"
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
        print(f"product-orchestration-v103: {error}", file=os.sys.stderr)
        return 1
    print(json.dumps(result, sort_keys=True))
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
