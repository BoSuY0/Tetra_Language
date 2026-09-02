#!/usr/bin/env python3
"""Render V110 with current Surface Host authority and immutable replay."""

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
    """The V110 successor is partial, stale, or authority-incompatible."""


ROOT = Path(__file__).resolve().parents[3]
V109_MODULE_PATH = ROOT / "scripts/release/v1_0/product_orchestration_v109.py"
V109_POINTER = "docs/contracts/release/v1-authority-manifest.v109.json"
V109_POINTER_SHA256 = (
    "91efe579a5736587a596b0fed5da2eb7c067dbbb28af5f11197b8f3929c6f3cd"
)
V109_SOURCE_COMMIT = "24385f3bc54c7c45a9716f7c0f99c0e662780698"
SUCCESSOR_PATH = "docs/architecture/surface_host_authority_successor_v1.md"
SURFACE_AUTHORITY_PATH = (
    "docs/architecture/surface_host_capability_bootstrap_v1.md"
)
LEDGER_PATH = "docs/release/v1_0/technical_decision_ledger.md"
LAUNCHER_PATH = (
    "compiler/internal/buildruntime/execkernel/surface_host_launcher.go"
)
SMOKE_PATH = (
    "scripts/release/surface/surface-linux-x64-real-window-smoke.sh"
)
ROOT_TASK_ID = "V1-050"
BRIDGE_TASK_ID = "V1-075"
SOURCE_PHASE_ID = "V1-050#implementation"
SCOPED_SCHEMA = "tetra.v1.roadmap.proof-cases.v110"
GLOBAL_SCHEMA = "tetra.v1.roadmap.proof-case-manifest.v110"
V109_OUTPUT_ORDER = (
    "docs/contracts/release/v1-roadmap-task-graph.v109.json",
    "docs/contracts/release/v1-roadmap-task-io.v109.json",
    "docs/contracts/release/v1-external-capabilities.v108.json",
    "docs/contracts/release/v1-roadmap-evidence-contracts.v108.json",
    "docs/contracts/release/v1-roadmap-proof-modules.v109.json",
    "docs/contracts/release/v1-roadmap-proof-cases.v109.json",
    "docs/contracts/release/v1-roadmap-invalidation-dag.v111.json",
    "docs/contracts/release/v1-roadmap-coverage.v109.json",
    "docs/contracts/release/v1-roadmap-local-output-catalog.v108.json",
    "docs/contracts/release/v1-roadmap-authority-registry.v109.json",
    "docs/contracts/release/v1-roadmap-output-content-registry.v108.json",
    "docs/contracts/release/v1-roadmap-generation-closure.v107.json",
    (
        "docs/plans/2026-08-25-tetra-v1-product-orchestration-v109-"
        "actor-relation-evidence-authority-successor.md"
    ),
    "docs/contracts/release/v1-roadmap-proof-cases-v1-023i.v109.json",
    V109_POINTER,
)
OUTPUT_ORDER = (
    "docs/contracts/release/v1-roadmap-task-graph.v110.json",
    "docs/contracts/release/v1-roadmap-task-io.v110.json",
    "docs/contracts/release/v1-external-capabilities.v109.json",
    "docs/contracts/release/v1-roadmap-evidence-contracts.v109.json",
    "docs/contracts/release/v1-roadmap-proof-modules.v110.json",
    "docs/contracts/release/v1-roadmap-proof-cases.v110.json",
    "docs/contracts/release/v1-roadmap-invalidation-dag.v112.json",
    "docs/contracts/release/v1-roadmap-coverage.v110.json",
    "docs/contracts/release/v1-roadmap-local-output-catalog.v109.json",
    "docs/contracts/release/v1-roadmap-authority-registry.v110.json",
    "docs/contracts/release/v1-roadmap-output-content-registry.v109.json",
    "docs/contracts/release/v1-roadmap-generation-closure.v108.json",
    (
        "docs/plans/2026-08-25-tetra-v1-product-orchestration-v110-"
        "surface-host-authority-successor.md"
    ),
    "docs/contracts/release/v1-roadmap-proof-cases-v1-023i.v110.json",
    "docs/contracts/release/v1-authority-manifest.v110.json",
)
ACTIVE_POINTER = OUTPUT_ORDER[-1]
GLOBAL_PROOF_CASES_PATH = OUTPUT_ORDER[5]
SCOPED_PROOF_CASES_PATH = OUTPUT_ORDER[13]
V109_TEST_PATH = (
    "tools/scriptstest/release_v10/"
    "product_orchestration_v109_actor_relation_evidence_authority_"
    "successor_test.py"
)
V110_TEST_PATH = (
    "tools/scriptstest/release_v10/"
    "product_orchestration_v110_surface_host_authority_successor_test.py"
)
SOURCE_PATHS = tuple(
    sorted(
        (
            V109_POINTER,
            "scripts/release/v1_0/product_orchestration_v109.py",
            "scripts/release/v1_0/validate-v1-roadmap-v109.py",
            V109_TEST_PATH,
            "scripts/release/v1_0/product_orchestration_v110.py",
            "scripts/release/v1_0/validate-v1-roadmap-v110.py",
            V110_TEST_PATH,
            SUCCESSOR_PATH,
            SURFACE_AUTHORITY_PATH,
            LEDGER_PATH,
        )
    )
)
REPAIR_ROWS = (
    (
        "AUTHORITY",
        "predecessor_replay",
        "recursive_current_root",
        "immutable_v109_content_rows",
    ),
    (
        ROOT_TASK_ID,
        f"output:{LAUNCHER_PATH}",
        "absent",
        ROOT_TASK_ID,
    ),
    (
        BRIDGE_TASK_ID,
        f"input:{SURFACE_AUTHORITY_PATH}",
        "absent",
        "read",
    ),
    (
        BRIDGE_TASK_ID,
        f"input:{LAUNCHER_PATH}",
        "producer:V1-041",
        f"producer:{ROOT_TASK_ID}",
    ),
    (
        BRIDGE_TASK_ID,
        "command:integration",
        "positional_report",
        "--report-dir",
    ),
    (
        BRIDGE_TASK_ID,
        "detail:native_topology",
        "fd3_fd4_ticket_fd5_elf",
        "TD-010C_capability_adoption",
    ),
)
REPAIR_ROWS_SHA256 = (
    "da392f3cd678f2f36b80060431f6a6b083c8ca2ae45dd97cc28c3413928cb80e"
)
JOURNAL = ".product-orchestration-v110-transaction.json"


def _load_v109_module():
    spec = importlib.util.spec_from_file_location(
        "tetra_product_orchestration_v109_for_v110", V109_MODULE_PATH
    )
    if spec is None or spec.loader is None:
        raise ValidationFailure("Product Orchestration V109 renderer is unavailable")
    module = importlib.util.module_from_spec(spec)
    spec.loader.exec_module(module)
    return module


_V109 = _load_v109_module()
_BASE = _V109._BASE
_PHASE_PROJECTION = _V109._PHASE_PROJECTION
_DESCENDANTS = _V109._V108._descendants
_PATH_REPLACEMENTS = dict(zip(V109_OUTPUT_ORDER, OUTPUT_ORDER, strict=True))
_V109_GENERATION_CACHE: dict[str, Any] | None = None
_V109_GENERATION_ROOT: Path | None = None
_V110_GENERATION_CACHE: dict[str, Any] | None = None
_V110_GENERATION_ROOT: Path | None = None


def _json_bytes(value: Any, *, canonical: bool = False) -> bytes:
    return _V109._json_bytes(value, canonical=canonical)


def _load(root: Path, relative: str) -> dict[str, Any]:
    with (root / relative).open("r", encoding="utf-8") as handle:
        value = json.load(handle)
    if not isinstance(value, dict):
        raise ValidationFailure(f"V110 JSON object required: {relative}")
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
        ("product-orchestration-v109", "product-orchestration-v110"),
        ("tetra.v1.roadmap.task-graph.v109", "tetra.v1.roadmap.task-graph.v110"),
        ("tetra.v1.roadmap.task-io.v109", "tetra.v1.roadmap.task-io.v110"),
        ("tetra.v1.external-capabilities.v108", "tetra.v1.external-capabilities.v109"),
        (
            "tetra.v1.roadmap.evidence-contracts.v108",
            "tetra.v1.roadmap.evidence-contracts.v109",
        ),
        (
            "tetra.v1.roadmap.proof-registry.v109",
            "tetra.v1.roadmap.proof-registry.v110",
        ),
        (
            "tetra.v1.roadmap.proof-case-manifest.v109",
            "tetra.v1.roadmap.proof-case-manifest.v110",
        ),
        ("tetra.v1.roadmap.proof-cases.v109", SCOPED_SCHEMA),
        ("tetra.v1.invalidation-graph.v111", "tetra.v1.invalidation-graph.v112"),
        ("tetra.v1.roadmap.coverage.v109", "tetra.v1.roadmap.coverage.v110"),
        (
            "tetra.v1.roadmap.local-output-contract-catalog.v108",
            "tetra.v1.roadmap.local-output-contract-catalog.v109",
        ),
        (
            "tetra.v1.roadmap-authority-registry.v109",
            "tetra.v1.roadmap-authority-registry.v110",
        ),
        (
            "tetra.v1.roadmap.output-content-registry.v108",
            "tetra.v1.roadmap.output-content-registry.v109",
        ),
        (
            "tetra.v1.roadmap.generation-closure.v107",
            "tetra.v1.roadmap.generation-closure.v108",
        ),
        ("tetra.v1.authority-manifest.v109", "tetra.v1.authority-manifest.v110"),
    )
    for old, new in replacements:
        value = value.replace(old, new)
    return value


def _validate_source_inventory(root: Path) -> None:
    if tuple(sorted(SOURCE_PATHS)) != SOURCE_PATHS:
        raise ValidationFailure("V110 source inventory is not sorted")
    if len(set(SOURCE_PATHS)) != len(SOURCE_PATHS):
        raise ValidationFailure("V110 source inventory has duplicate paths")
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
            raise ValidationFailure(f"V110 source path is invalid: {path}")


def _path_set_digest() -> str:
    payload = "".join(path + "\n" for path in SOURCE_PATHS).encode("utf-8")
    return hashlib.sha256(payload).hexdigest()


def _source_content_set_digest(root: Path) -> str:
    digest = hashlib.sha256(b"tetra-v110-source-content-set\0")
    for path in SOURCE_PATHS:
        digest.update(path.encode("utf-8"))
        digest.update(b"\0")
        digest.update(hashlib.sha256((root / path).read_bytes()).digest())
    return digest.hexdigest()


def _repair_rows_digest() -> str:
    payload = "".join(
        "\t".join(row) + "\n" for row in REPAIR_ROWS
    ).encode("utf-8")
    return hashlib.sha256(payload).hexdigest()


def validate_v109_snapshot(root: Path) -> None:
    global _V109_GENERATION_CACHE, _V109_GENERATION_ROOT
    root = root.resolve(strict=True)
    pointer = root / V109_POINTER
    if hashlib.sha256(pointer.read_bytes()).hexdigest() != V109_POINTER_SHA256:
        raise ValidationFailure("immutable Product V109 predecessor drift")
    if _V109_GENERATION_CACHE is not None and _V109_GENERATION_ROOT == root:
        return
    manifest = _load(root, V109_POINTER)
    if (
        manifest.get("schema") != "tetra.v1.authority-manifest.v109"
        or manifest.get("generation") != "product-orchestration-v109"
        or manifest.get("active") is not True
        or manifest.get("content_row_count") != len(V109_OUTPUT_ORDER) - 1
        or [row.get("path") for row in manifest.get("content_rows", [])]
        != list(V109_OUTPUT_ORDER[:-1])
    ):
        raise ValidationFailure("immutable Product V109 manifest shape drift")
    for row in [*manifest["content_rows"], *manifest["source_rows"]]:
        path = row.get("path")
        if not isinstance(path, str) or not (root / path).is_file():
            raise ValidationFailure(f"immutable V109 member is absent: {path}")
        payload = (root / path).read_bytes()
        if row != {
            "path": path,
            "bytes_u64": str(len(payload)),
            "sha256": hashlib.sha256(payload).hexdigest(),
        }:
            raise ValidationFailure(f"immutable V109 member drift: {path}")
    expected_generation_digest = hashlib.sha256(
        b"tetra-product-orchestration-v109\0"
        + b"".join(
            bytes.fromhex(row["sha256"])
            for row in [*manifest["content_rows"], *manifest["source_rows"]]
        )
    ).hexdigest()
    if manifest.get("generation_sha256") != expected_generation_digest:
        raise ValidationFailure("immutable V109 generation digest drift")
    generation = {
        "generation": manifest["generation"],
        "task_graph": _load(root, V109_OUTPUT_ORDER[0]),
        "task_io": _load(root, V109_OUTPUT_ORDER[1]),
        "capabilities": _load(root, V109_OUTPUT_ORDER[2]),
        "evidence": _load(root, V109_OUTPUT_ORDER[3]),
        "proof_modules": _load(root, V109_OUTPUT_ORDER[4]),
        "proof_cases": _load(root, V109_OUTPUT_ORDER[5]),
        "invalidation": _load(root, V109_OUTPUT_ORDER[6]),
        "coverage": _load(root, V109_OUTPUT_ORDER[7]),
        "local_output_catalog": _load(root, V109_OUTPUT_ORDER[8]),
        "scoped_proof_cases": _load(root, V109_OUTPUT_ORDER[13]),
        "native_authority": manifest["native_authority"],
        "transition_policy": manifest["transition_policy"],
        "promotion_policy": manifest["promotion_policy"],
    }
    _V109_GENERATION_CACHE = generation
    _V109_GENERATION_ROOT = root


def load_v109_generation(root: Path) -> dict[str, Any]:
    validate_v109_snapshot(root)
    if _V109_GENERATION_CACHE is None:
        raise ValidationFailure("validated Product V109 predecessor is absent")
    return copy.deepcopy(_V109_GENERATION_CACHE)


def _io_task(container: dict[str, Any], task_id: str) -> dict[str, Any]:
    return next(row for row in container["tasks"] if row["task_id"] == task_id)


def _graph_task(container: dict[str, Any], task_id: str) -> dict[str, Any]:
    return next(row for row in container["tasks"] if row["id"] == task_id)


def _proof_contract(container: dict[str, Any], task_id: str) -> dict[str, Any]:
    return next(
        row for row in container["proof_contracts"] if row["task_id"] == task_id
    )


def _evidence_contract(container: dict[str, Any], task_id: str) -> dict[str, Any]:
    return next(row for row in container["contracts"] if row["task_id"] == task_id)


def _extract_projection(text: str, marker: str) -> str:
    begin = f"<!-- BEGIN {marker} -->\n```text\n"
    end = f"```\n<!-- END {marker} -->"
    if text.count(begin) != 1 or text.count(end) != 1:
        raise ValidationFailure(f"V110 decision projection is absent: {marker}")
    return text.split(begin, 1)[1].split(end, 1)[0]


def _normative_projection() -> str:
    return "\n".join(
        (
            "schema=tetra.v1.surface-host-authority-successor.v1",
            "decision=ADR-SURFACE-HOST-AUTHORITY-SUCCESSOR-V1",
            "status=ACTIVE_NORMATIVE_SUCCESSOR",
            "owner=V1-100",
            f"predecessor_manifest={V109_POINTER}",
            f"predecessor_sha256={V109_POINTER_SHA256}",
            f"predecessor_source_commit={V109_SOURCE_COMMIT}",
            f"root_phase={SOURCE_PHASE_ID}",
            f"affected_tasks={ROOT_TASK_ID},{BRIDGE_TASK_ID}",
            "topology_authority=TD-010C-SURFACE-NATIVE-TOPOLOGY-V1",
            f"repair_row_count={len(REPAIR_ROWS)}",
            "repair_row_serialization=owner<TAB>field<TAB>before<TAB>after<LF>",
            f"repair_row_set_sha256={REPAIR_ROWS_SHA256}",
            "predecessor_replay=IMMUTABLE_CONTENT_ROWS_ONLY",
            "launcher_output_owner=V1-050",
            "bridge_topology=HOST_CAPABILITY_ADOPTION_V1",
            "integration_argv=--report-dir:${TETRA_REPORT}",
            "prior_product_implementation_reusable_outside_invalidation=true",
            "prior_product_evidence_reusable=false",
            "external_publication_authorized=false",
            "",
        )
    )


def _repair_rows_projection() -> str:
    return "".join("\t".join(row) + "\n" for row in REPAIR_ROWS)


def validate_authority_successor(root: Path, payload: str | None = None) -> None:
    _validate_source_inventory(root)
    if _repair_rows_digest() != REPAIR_ROWS_SHA256:
        raise ValidationFailure("V110 repair-row digest drifted")
    predecessor = load_v109_generation(root)
    root_task = _io_task(predecessor["task_io"], ROOT_TASK_ID)
    if (
        LAUNCHER_PATH in {row["locator"] for row in root_task["paths"]}
        or LAUNCHER_PATH in root_task["declared_output_locators"]
    ):
        raise ValidationFailure("V109 V1-050 launcher-output precondition drifted")
    bridge_task = _io_task(predecessor["task_io"], BRIDGE_TASK_ID)
    bridge_paths = {row["locator"]: row for row in bridge_task["paths"]}
    launcher = bridge_paths.get(LAUNCHER_PATH)
    if (
        launcher is None
        or launcher.get("access") != "read"
        or launcher.get("producer") != "V1-041"
        or SURFACE_AUTHORITY_PATH in bridge_paths
    ):
        raise ValidationFailure("V109 V1-075 topology-input precondition drifted")
    integration = next(
        row
        for row in bridge_task["commands"]
        if row["id"] == f"{BRIDGE_TASK_ID}.integration.0"
    )
    if integration["argv"] != ["bash", SMOKE_PATH, "${TETRA_REPORT}"]:
        raise ValidationFailure("V109 V1-075 integration mismatch disappeared")
    authored = _graph_task(predecessor["task_graph"], BRIDGE_TASK_ID)[
        "authored_task_detail"
    ]
    if "fd4 sealed ticket" not in authored["implement"][2]:
        raise ValidationFailure("V109 V1-075 stale topology precondition drifted")
    text = (
        (root / SUCCESSOR_PATH).read_text(encoding="utf-8")
        if payload is None
        else payload
    )
    if (
        _extract_projection(text, "SURFACE_HOST_AUTHORITY_SUCCESSOR_V1")
        != _normative_projection()
    ):
        raise ValidationFailure("V110 normative successor projection drifted")
    if (
        _extract_projection(text, "SURFACE_HOST_AUTHORITY_REPAIR_ROWS_V1")
        != _repair_rows_projection()
    ):
        raise ValidationFailure("V110 repair-row projection drifted")


def write_contract_sources(root: Path) -> dict[str, Any]:
    validate_authority_successor(root)
    return {"mode": "write-contracts", "status": "current", "written": []}


def _output_claim(
    template: dict[str, Any], task_id: str, locator: str, read_inputs: list[str]
) -> dict[str, Any]:
    producer = f"{task_id}.implementation_producer.0"
    summary = f"Exact declared output {locator} is valid and producer-bound."
    claim = copy.deepcopy(template)
    claim.update(
        {
            "claim_id": (
                f"TASK.{task_id}.OUTPUT."
                + hashlib.sha256(locator.encode("utf-8")).hexdigest()
            ),
            "summary": summary,
            "provenance_text_sha256": hashlib.sha256(
                summary.encode("utf-8")
            ).hexdigest(),
            "producer_command_ids": [producer],
            "input_locator_ids": copy.deepcopy(read_inputs),
            "output_locator_ids": [locator],
            "predicate_module_id": "DECLARED_BYTES_OUTPUT_V1",
            "predicate_parameters": {
                "digest_rule": "sha256-exact-bytes",
                "locator": locator,
                "producer_command_id": producer,
            },
        }
    )
    return claim


def _artifact_for_claim(task_id: str, claim: dict[str, Any]) -> dict[str, Any]:
    parameters = claim["predicate_parameters"]
    return {
        "locator": claim["output_locator_ids"][0],
        "content_contract_kind": "BYTES",
        "schema_id": None,
        "predicate_module_id": "DECLARED_BYTES_OUTPUT_V1",
        "predicate_parameters_sha256": hashlib.sha256(
            _json_bytes(parameters, canonical=True)
        ).hexdigest(),
        "validator_command_id": f"{task_id}.domain_validator.0",
    }


def _refresh_task_claim_inputs(generation: dict[str, Any], task_id: str) -> None:
    task = _io_task(generation["task_io"], task_id)
    read_inputs = sorted(
        row["locator"] for row in task["paths"] if row["access"] != "write"
    )
    proof = _proof_contract(generation["proof_modules"], task_id)
    for claim in proof["done_claims"]:
        claim["input_locator_ids"] = copy.deepcopy(read_inputs)


def _repair_v1_050_output_contract(generation: dict[str, Any]) -> None:
    task_id = ROOT_TASK_ID
    task = _io_task(generation["task_io"], task_id)
    task["paths"].append(
        {
            "access": "read_write",
            "availability_phase": "implementation",
            "baseline_producer": "V1-041",
            "baseline_state": "must_exist_with_producer_closure",
            "consumption_phase": "implementation",
            "digest_rule": "sha256-exact-bytes",
            "kind": "file",
            "locator": LAUNCHER_PATH,
            "output_owner": task_id,
            "producer": task_id,
            "producer_closure": ["V1-041", task_id],
            "role": "existing_modify",
            "scope": "exact",
        }
    )
    task["paths"].sort(key=lambda row: row["locator"])
    task["declared_output_locators"].append(LAUNCHER_PATH)
    task["declared_output_locators"].sort()
    task["command_output_edges"].append(
        {
            "locator": LAUNCHER_PATH,
            "producer_command_id": f"{task_id}.implementation_producer.0",
            "publication_boundary": "PRIVATE_STAGE_BEFORE_INTEGRATION",
            "transform_index": 0,
        }
    )
    task["command_output_edges"].sort(key=lambda row: row["locator"])
    generation["local_output_catalog"]["rows"].append(
        {
            "availability_phase": "implementation",
            "content_contract_kind": "BYTES",
            "locator": LAUNCHER_PATH,
            "locator_kind": "LOCAL_FILE",
            "schema_id": None,
            "task_id": task_id,
        }
    )
    generation["local_output_catalog"]["rows"].sort(
        key=lambda row: (row["task_id"], row["locator"])
    )
    graph = _graph_task(generation["task_graph"], task_id)
    detail = graph["authored_task_detail"]
    file_row = f"I:{LAUNCHER_PATH}"
    if file_row not in detail["files"]:
        detail["files"].append(file_row)
    detail["implement"][2] = (
        "Source-build the private glibc, LLVM/Mesa/Wayland/Vulkan Host closure "
        "and the memory-safe Rust SurfaceDrmBrokerV1 from "
        "SURFACE_HOST_NATIVE. Replace the predecessor fd3/fd4-ticket/fd5 "
        "launcher with the TD-010C initial closure: null fds 0..2, "
        "authenticated bootstrap fd3, closed fd4, Host PIE fd5, object "
        "manifest fd6, closure fds 64..63+N, and exact LC_ALL=C, LANG=C, "
        "TZ=UTC environment. Admit the post-trace HostCapabilityAdoptionV1 "
        "rights at 192..198 and prove the HostBootstrapReceiptV1 READY "
        "boundary. The broker is the sole real render-fd 196 owner; Host "
        "fd196 is a pointer-free bounded SOCK_SEQPACKET channel. Derive the "
        "closed object, early-resolver, thread-factory, peer-pidfd, stacked "
        "F1/F2 Landlock, eight-row DRM operation and ioctl-policy authorities "
        "twice, then execute the bounded asynchronous fairness/cancel/crash/"
        "ABA/TOCTOU corpus before publishing the joint generation."
    )
    detail["forbidden"] = detail["forbidden"].rstrip(".") + (
        "; do not retain fd4 launch-ticket authority, ambient XDG/Wayland/"
        "D-Bus environment discovery or a V1-041-owned final launcher."
    )
    task["negative_tests"].append(
        "Reject fd4 launch-ticket authority, ambient Host environment rows, "
        "a V1-041-owned final launcher, missing fd6 closure authority or a "
        "capability-adoption record outside the post-trace boundary."
    )

    outputs = task["declared_output_locators"]
    read_inputs = sorted(
        row["locator"] for row in task["paths"] if row["access"] != "write"
    )
    proof = _proof_contract(generation["proof_modules"], task_id)
    evidence = _evidence_contract(generation["evidence"], task_id)
    manifest = next(
        row
        for row in generation["proof_cases"]["task_case_manifests"]
        if row["task_id"] == task_id
    )
    claims_by_locator = {
        row["output_locator_ids"][0]: row
        for row in proof["done_claims"]
        if row["claim_kind"] == "DECLARED_OUTPUT"
    }
    template = next(
        row
        for row in claims_by_locator.values()
        if row["predicate_module_id"] == "DECLARED_BYTES_OUTPUT_V1"
    )
    claims_by_locator[LAUNCHER_PATH] = _output_claim(
        template, task_id, LAUNCHER_PATH, read_inputs
    )
    for claim in claims_by_locator.values():
        claim["input_locator_ids"] = copy.deepcopy(read_inputs)
    if set(claims_by_locator) != set(outputs):
        raise ValidationFailure("V110 V1-050 output-claim closure is incomplete")
    claims = [claims_by_locator[locator] for locator in outputs]
    aggregate = copy.deepcopy(
        next(
            row
            for row in proof["done_claims"]
            if row["claim_kind"] == "TASK_AGGREGATE"
        )
    )
    aggregate["input_locator_ids"] = copy.deepcopy(read_inputs)
    aggregate["output_locator_ids"] = copy.deepcopy(outputs)
    aggregate["producer_command_ids"] = sorted(
        {
            command_id
            for claim in claims
            for command_id in claim["producer_command_ids"]
        }
    )
    aggregate["predicate_parameters"]["required_claim_ids"] = sorted(
        claim["claim_id"] for claim in claims
    )
    proof["done_claims"] = [*claims, aggregate]
    output_family = next(
        row
        for row in proof["universal_case_families"]
        if row["family_id"] == "U04-OUTPUT"
    )
    _V109._V106._regenerate_output_family_cases(
        task_id, output_family, manifest, outputs
    )
    for row in manifest["cases"]:
        row["evidence_output_locator_ids"] = copy.deepcopy(outputs)
    for row in proof["domain_failure_cases"]:
        row["evidence_output_locator_ids"] = copy.deepcopy(outputs)
    task["evidence_requirements"] = [
        *(claim["summary"] for claim in claims),
        aggregate["summary"],
    ]
    old_requirements = {
        row["claim_id"]: row for row in evidence["task_specific_requirements"]
    }
    template_requirement = next(
        row
        for row in evidence["task_specific_requirements"]
        if row["artifact_validators"]
    )
    requirements: list[dict[str, Any]] = []
    artifacts: list[dict[str, Any]] = []
    for index, claim in enumerate(claims):
        requirement = copy.deepcopy(
            old_requirements.get(claim["claim_id"], template_requirement)
        )
        if claim["output_locator_ids"] == [LAUNCHER_PATH]:
            artifact = _artifact_for_claim(task_id, claim)
        else:
            artifact = copy.deepcopy(requirement["artifact_validators"][0])
        requirement.update(
            {
                "id": f"{task_id}.claim-validator.{index}",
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
    aggregate_requirement = copy.deepcopy(old_requirements[aggregate["claim_id"]])
    aggregate_requirement.update(
        {
            "id": f"{task_id}.claim-validator.{len(claims)}",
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
    evidence["task_specific_requirements"] = requirements
    dispatch = evidence["validator_dispatch"]
    dispatch["artifact_contracts"] = artifacts
    dispatch["pass_predicate"]["required_claim_ids"] = copy.deepcopy(
        evidence["claim_ids"]
    )


def _repair_v1_075_contract(generation: dict[str, Any]) -> None:
    task_id = BRIDGE_TASK_ID
    task = _io_task(generation["task_io"], task_id)
    root_task = _io_task(generation["task_io"], ROOT_TASK_ID)
    authority_row = copy.deepcopy(
        next(
            row
            for row in root_task["paths"]
            if row["locator"] == SURFACE_AUTHORITY_PATH
        )
    )
    task["paths"].append(authority_row)
    launcher = next(
        row for row in task["paths"] if row["locator"] == LAUNCHER_PATH
    )
    launcher.update(
        {
            "baseline_producer": ROOT_TASK_ID,
            "baseline_state": "producer_owned",
            "producer": ROOT_TASK_ID,
            "producer_closure": ["V1-041", ROOT_TASK_ID],
        }
    )
    task["paths"].sort(key=lambda row: row["locator"])
    integration = next(
        row
        for row in task["commands"]
        if row["id"] == f"{task_id}.integration.0"
    )
    integration["argv"] = [
        "bash",
        SMOKE_PATH,
        "--report-dir",
        "${TETRA_REPORT}",
    ]
    task["negative_tests"] = [
        row.replace("peer/ticket replay", "peer/capability-adoption replay")
        for row in task["negative_tests"]
    ]
    graph = _graph_task(generation["task_graph"], task_id)
    detail = graph["authored_task_detail"]
    authority_file = f"E:{SURFACE_AUTHORITY_PATH}"
    if authority_file not in detail["files"]:
        detail["files"].append(authority_file)
    detail["done"] = detail["done"].replace(
        "peer/ticket replay", "peer/capability-adoption replay"
    )
    detail["integration"] = [
        "bash scripts/release/surface/"
        "surface-linux-x64-real-window-smoke.sh --report-dir <report>"
    ]
    detail["implement"][2] = (
        "Implement P14 Actor-to-Host bridge against the sole digest-bound "
        "external Surface Host that V1-050 launches and constrains. Consume "
        "the TD-010C initial image closure, authenticated fd3 bootstrap, "
        "TetraTraceIsolationReceiptV1, single-shot HostCapabilityAdoptionV1 "
        "for targets 192..198 and HostBootstrapReceiptV1; reject a launch "
        "ticket, ambient XDG/Wayland/D-Bus environment row or preconnected "
        "peer. Bind pidfd peer identity, executable/image-closure digest, "
        "capability manifest, launcher transcript, protocol generation, "
        "PrivacyDescriptorV1 digest, frame lease and bounded packet/deadline "
        "fields before allocation. The internal SurfaceFrameLeaseV1 bytes "
        "32..39 carry the generation-tagged TransientDataFdLeaseV1 handle, "
        "never a raw fd. Reserve one of the eight frame or sixteen GPU lease "
        "rows and exact byte/fd-table credits before memfd creation; the "
        "big-endian SurfaceFrameLeaseWireV1 keeps width@32/height@36 and never "
        "serializes that internal handle or any raw fd. Seal and validate "
        "length/data/privacy digests before SEND_RESERVED. Use only "
        "SURFACE_CONTROL2 or SURFACE_BULK3 with the exact ancillary/rights "
        "policy. Reactor claim publishes SEND_ENTERED and performs one "
        "sendmsg: negative return is NOT_TRANSFERRED/CLOSED, full success is "
        "REMOTE_OWNED until authenticated Host ACK or reap, and positive "
        "short is ownership-uncertain so the Host is killed/reaped before "
        "release. Route every runtime IPC operation through the Kernel "
        "reactor/native-I/O descriptors. Host lifecycle is ABSENT to SPAWNING "
        "to AUTHENTICATING to READY to DRAINING to DEAD once; after READY "
        "death is permanent typed failure and no restart/relaunch exists. "
        "Consume every V1-050 Host/broker output and prove joint launch, exact "
        "peer identity, asynchronous completion/cancel/fairness, crash-"
        "generation revocation and shutdown; a raw render fd in Host or any "
        "broker restart is fatal."
    )
    _refresh_task_claim_inputs(generation, task_id)


def _set_generation_identity(generation: dict[str, Any]) -> None:
    generation["generation"] = "product-orchestration-v110"
    schemas = {
        "task_graph": "tetra.v1.roadmap.task-graph.v110",
        "task_io": "tetra.v1.roadmap.task-io.v110",
        "capabilities": "tetra.v1.external-capabilities.v109",
        "evidence": "tetra.v1.roadmap.evidence-contracts.v109",
        "proof_modules": "tetra.v1.roadmap.proof-registry.v110",
        "proof_cases": GLOBAL_SCHEMA,
        "coverage": "tetra.v1.roadmap.coverage.v110",
        "local_output_catalog": (
            "tetra.v1.roadmap.local-output-contract-catalog.v109"
        ),
    }
    for key, schema in schemas.items():
        generation[key].update(
            {"schema": schema, "generation": "product-orchestration-v110"}
        )


def _scoped_proof_cases(generation: dict[str, Any]) -> dict[str, Any]:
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
        "generation": "product-orchestration-v110",
        "task_case_manifests": [copy.deepcopy(manifest)],
    }


def _successor_invalidation(root: Path, invalidated: list[str]) -> dict[str, Any]:
    return {
        "successor_id": "SURFACE_HOST_AUTHORITY_SUCCESSOR_V1",
        "owner_task_id": "V1-100",
        "source_phase_id": SOURCE_PHASE_ID,
        "source_phase_ids": [SOURCE_PHASE_ID],
        "next_ready_phase_id": SOURCE_PHASE_ID,
        "reason": "SURFACE_HOST_AUTHORITY_AND_PREDECESSOR_REPLAY_CONTRADICTION",
        "observed_failure_codes": [
            "IMMUTABLE_PREDECESSOR_REPLAY_REVALIDATES_MUTABLE_HISTORY",
            "V1_050_LAUNCHER_OUTPUT_OWNERSHIP_MISSING",
            "V1_075_INTEGRATION_ARGUMENT_REJECTED",
            "V1_075_PREDECESSOR_TOPOLOGY_SUPERSEDED_BY_TD_010C",
        ],
        "mismatched_task_ids": [ROOT_TASK_ID, BRIDGE_TASK_ID],
        "mismatched_command_ids": [f"{BRIDGE_TASK_ID}.integration.0"],
        "mismatched_output_locators": [LAUNCHER_PATH],
        "mismatched_output_rows": [
            {"task_id": ROOT_TASK_ID, "locator": LAUNCHER_PATH}
        ],
        "decision_successor_path": SUCCESSOR_PATH,
        "predecessor_source_commit": V109_SOURCE_COMMIT,
        "predecessor_authority_sha256": V109_POINTER_SHA256,
        "source_binding_count": len(SOURCE_PATHS),
        "source_path_set_sha256": _path_set_digest(),
        "source_content_set_sha256": _source_content_set_digest(root),
        "implementation_producer_change": "ADD_V1_050_LAUNCHER_OUTPUT_EDGE",
        "output_owner_change": "V1_041_BASELINE_TO_V1_050_FINAL",
        "consumption_phase_change": "NONE",
        "evidence_producer_change": "NONE",
        "publication_boundary_change": "NONE",
        "added_input_locators": [SURFACE_AUTHORITY_PATH],
        "added_output_locators": [LAUNCHER_PATH],
        "added_environment_bindings": [],
        "focused_command_change": "NONE",
        "integration_argv_change": "ADD_REPORT_DIR_FLAG",
        "predecessor_replay_change": "IMMUTABLE_CONTENT_ROWS_ONLY",
        "repaired_authority_locators": list(OUTPUT_ORDER),
        "repaired_contract_fields": [
            "predecessor_snapshot_validation",
            "task_graph_surface_topology_detail",
            "task_io_launcher_output_owner",
            "task_io_surface_authority_input",
            "task_io_integration_argv",
            "proof_output_claim_closure",
            "local_output_catalog_rows",
        ],
        "repair_row_count": len(REPAIR_ROWS),
        "repair_row_set_sha256": REPAIR_ROWS_SHA256,
        "external_publication_authorized": False,
        "prior_bootstrap_trust_reusable": True,
        "prior_product_implementation_reusable_outside_invalidation": True,
        "prior_product_evidence_reusable": False,
        "invalidated_phase_ids": invalidated,
        "invalidated_phase_count": len(invalidated),
    }


def _build_generation_uncached(root: Path) -> dict[str, Any]:
    validate_authority_successor(root)
    predecessor = load_v109_generation(root)
    generation = _replace(copy.deepcopy(predecessor))
    _set_generation_identity(generation)
    _repair_v1_050_output_contract(generation)
    _repair_v1_075_contract(generation)
    selector_repair = _BASE._refresh_selector_identities(
        generation["proof_cases"]
    )
    if selector_repair["after"]["case_count"] != 0:
        raise ValidationFailure("V110 versioned selector refresh is incomplete")
    _BASE._recompute_proof_closure(generation)
    generation["scoped_proof_cases"] = _scoped_proof_cases(generation)
    nodes, edges, order = _PHASE_PROJECTION(generation["task_graph"])
    invalidated = _DESCENDANTS(nodes, edges, order, SOURCE_PHASE_ID)
    generation["invalidation"] = {
        "schema": "tetra.v1.invalidation-graph.v112",
        "generation": "product-orchestration-v110",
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
            "authority_repair_ready_phase_id": SOURCE_PHASE_ID,
            "authority_repair_root_phase_ids": [SOURCE_PHASE_ID],
            "predecessor_authority_sha256": V109_POINTER_SHA256,
            "predecessor_replay_policy": "IMMUTABLE_CONTENT_ROWS_ONLY",
            "prior_bootstrap_trust_reusable": True,
            "prior_product_implementation_reusable_outside_invalidation": True,
            "prior_product_evidence_reusable": False,
        }
    )
    generation["transition_policy"] = transition
    return generation


def _build_generation(root: Path) -> dict[str, Any]:
    global _V110_GENERATION_CACHE, _V110_GENERATION_ROOT
    root = root.resolve(strict=True)
    if _V110_GENERATION_CACHE is None or _V110_GENERATION_ROOT != root:
        _V110_GENERATION_CACHE = _build_generation_uncached(root)
        _V110_GENERATION_ROOT = root
    return copy.deepcopy(_V110_GENERATION_CACHE)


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


def _validate_repair(generation: dict[str, Any]) -> None:
    root_task = _io_task(generation["task_io"], ROOT_TASK_ID)
    root_paths = {row["locator"]: row for row in root_task["paths"]}
    launcher = root_paths.get(LAUNCHER_PATH)
    edge = next(
        (
            row
            for row in root_task["command_output_edges"]
            if row["locator"] == LAUNCHER_PATH
        ),
        None,
    )
    catalog = {
        (row["task_id"], row["locator"]): row
        for row in generation["local_output_catalog"]["rows"]
    }
    if (
        launcher is None
        or launcher.get("access") != "read_write"
        or launcher.get("output_owner") != ROOT_TASK_ID
        or launcher.get("producer") != ROOT_TASK_ID
        or launcher.get("producer_closure") != ["V1-041", ROOT_TASK_ID]
        or launcher.get("role") != "existing_modify"
        or LAUNCHER_PATH not in root_task["declared_output_locators"]
        or edge is None
        or edge.get("producer_command_id")
        != f"{ROOT_TASK_ID}.implementation_producer.0"
        or catalog.get((ROOT_TASK_ID, LAUNCHER_PATH), {}).get(
            "availability_phase"
        )
        != "implementation"
    ):
        raise ValidationFailure("V110 V1-050 launcher ownership repair drifted")
    bridge = _io_task(generation["task_io"], BRIDGE_TASK_ID)
    bridge_paths = {row["locator"]: row for row in bridge["paths"]}
    bridge_launcher = bridge_paths.get(LAUNCHER_PATH)
    integration = next(
        row
        for row in bridge["commands"]
        if row["id"] == f"{BRIDGE_TASK_ID}.integration.0"
    )
    if (
        SURFACE_AUTHORITY_PATH not in bridge_paths
        or bridge_launcher is None
        or bridge_launcher.get("producer") != ROOT_TASK_ID
        or bridge_launcher.get("baseline_producer") != ROOT_TASK_ID
        or integration["argv"]
        != ["bash", SMOKE_PATH, "--report-dir", "${TETRA_REPORT}"]
    ):
        raise ValidationFailure("V110 V1-075 authority repair drifted")
    detail = _graph_task(generation["task_graph"], BRIDGE_TASK_ID)[
        "authored_task_detail"
    ]
    if (
        "fd4 sealed ticket" in detail["implement"][2]
        or "HostCapabilityAdoptionV1" not in detail["implement"][2]
    ):
        raise ValidationFailure("V110 V1-075 topology detail drifted")
    for task_id in (ROOT_TASK_ID, BRIDGE_TASK_ID):
        task = _io_task(generation["task_io"], task_id)
        read_inputs = sorted(
            row["locator"]
            for row in task["paths"]
            if row["access"] != "write"
        )
        proof = _proof_contract(generation["proof_modules"], task_id)
        if any(
            claim["input_locator_ids"] != read_inputs
            for claim in proof["done_claims"]
        ):
            raise ValidationFailure(f"V110 {task_id} proof input closure drifted")
    incompatible = _V109._V108._controller_incompatible_edges(
        generation["task_io"]
    )
    if incompatible:
        raise ValidationFailure("V110 retains a controller-incompatible output")
    root_graph = _graph_task(generation["task_graph"], ROOT_TASK_ID)
    root_key = (
        root_graph["execution_epoch"],
        root_graph["unified_barrier"],
        root_graph["lane_rank"],
    )
    if root_key != (1, 28, 83):
        raise ValidationFailure("V110 V1-050 canonical epoch drifted")


def _validate_proof_closure(generation: dict[str, Any]) -> None:
    selector_issues = _BASE._selector_identity_issues(generation)
    if selector_issues:
        raise ValidationFailure(
            "V110 selector identity mismatch: " + ", ".join(selector_issues[:8])
        )
    mismatches = _BASE._proof_ref_mismatches(generation)
    if mismatches:
        raise ValidationFailure(
            "V110 proof-reference closure mismatch: "
            + ", ".join(sorted(set(mismatches)))
        )
    recomputed = copy.deepcopy(generation)
    _BASE._recompute_proof_closure(recomputed)
    for key in ("proof_modules", "proof_cases", "task_io", "evidence"):
        if recomputed[key] != generation[key]:
            raise ValidationFailure(f"V110 {key} digest closure drifted")
    predecessor = load_v109_generation(ROOT)
    if (
        generation["proof_cases"]["expanded_case_count"]
        != predecessor["proof_cases"]["expanded_case_count"] + 3
    ):
        raise ValidationFailure("V110 proof-case cardinality drifted")


def validate_generation(root: Path, generation: dict[str, Any]) -> None:
    validate_v109_snapshot(root)
    if generation.get("generation") != "product-orchestration-v110":
        raise ValidationFailure("V110 generation identity mismatch")
    schemas = {
        "task_graph": "tetra.v1.roadmap.task-graph.v110",
        "task_io": "tetra.v1.roadmap.task-io.v110",
        "capabilities": "tetra.v1.external-capabilities.v109",
        "evidence": "tetra.v1.roadmap.evidence-contracts.v109",
        "proof_modules": "tetra.v1.roadmap.proof-registry.v110",
        "proof_cases": GLOBAL_SCHEMA,
        "coverage": "tetra.v1.roadmap.coverage.v110",
        "local_output_catalog": (
            "tetra.v1.roadmap.local-output-contract-catalog.v109"
        ),
    }
    for key, schema in schemas.items():
        if generation[key].get("schema") != schema:
            raise ValidationFailure(f"V110 {key} schema mismatch")
        if generation[key].get("generation") != "product-orchestration-v110":
            raise ValidationFailure(f"V110 {key} generation mismatch")
    _validate_repair(generation)
    _validate_proof_closure(generation)
    nodes, edges, order = _PHASE_PROJECTION(generation["task_graph"])
    invalidated = _DESCENDANTS(nodes, edges, order, SOURCE_PHASE_ID)
    invalidation = generation["invalidation"]
    if (
        invalidation.get("schema") != "tetra.v1.invalidation-graph.v112"
        or invalidation.get("generation") != "product-orchestration-v110"
        or invalidation.get("phase_nodes") != nodes
        or invalidation.get("phase_edges") != edges
        or invalidation.get("phase_topological_order") != order
        or invalidation.get("phase_node_count") != len(nodes)
        or invalidation.get("phase_edge_count") != len(edges)
        or invalidation.get("phase_cycle_count") != 0
        or invalidation.get("authority_successor_invalidation")
        != _successor_invalidation(root, invalidated)
    ):
        raise ValidationFailure("V110 invalidation closure mismatch")
    scoped = generation["scoped_proof_cases"]
    scoped_manifest = next(
        row
        for row in generation["proof_cases"]["task_case_manifests"]
        if row["task_id"] == "V1-023I"
    )
    if (
        scoped.get("schema") != SCOPED_SCHEMA
        or scoped.get("generation") != "product-orchestration-v110"
        or scoped.get("task_case_manifests") != [scoped_manifest]
    ):
        raise ValidationFailure("V110 scoped proof registry drifted")
    if generation != _build_generation(root):
        raise ValidationFailure("V110 generation differs from exact successor")


def readiness_report(root: Path, generation: dict[str, Any]) -> dict[str, Any]:
    validate_generation(root, generation)
    invalidated = generation["invalidation"]["authority_successor_invalidation"][
        "invalidated_phase_ids"
    ]
    return {
        "ready_phase_count": 1,
        "next_ready_phase": SOURCE_PHASE_ID,
        "repository_local_phase_ids": [SOURCE_PHASE_ID],
        "proof_ref_mismatch_count": len(_BASE._proof_ref_mismatches(generation)),
        "selector_identity_mismatch_count": len(
            _BASE._selector_identity_issues(generation)
        ),
        "expanded_proof_case_count": generation["proof_cases"][
            "expanded_case_count"
        ],
        "repair_row_count": len(REPAIR_ROWS),
        "invalidated_phase_count": len(invalidated),
        "authority_repair_owner_task_id": "V1-100",
        "source_binding_count": len(SOURCE_PATHS),
        "predecessor_replay_policy": "IMMUTABLE_CONTENT_ROWS_ONLY",
        "prior_bootstrap_trust_reusable": True,
        "prior_product_implementation_reusable_outside_invalidation": True,
        "prior_product_evidence_reusable": False,
        "external_publication_authorized": False,
    }


def _appendix() -> str:
    return (
        "# Tetra v1 Product Orchestration V110 Surface Host authority repair\n\n"
        "V110 preserves immutable V109 by validating its bound content rows, "
        "not by recomputing mutable historical sources. It makes V1-050 own "
        "the final TD-010C Surface Host launcher, makes V1-075 consume the "
        "current capability-bootstrap authority, and repairs the real-window "
        "smoke argument. V1-050 implementation is the next canonical "
        "repository-local phase. This successor does not authorize external "
        "publication.\n"
    )


def _render_outputs(root: Path) -> dict[str, bytes]:
    generation = _build_generation(root)
    validate_generation(root, generation)
    values: dict[str, bytes] = {}
    keys = (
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
    for index, key in enumerate(keys):
        values[OUTPUT_ORDER[index]] = _json_bytes(
            generation[key], canonical=True
        )
    registry_paths = [*OUTPUT_ORDER, *SOURCE_PATHS]
    values[OUTPUT_ORDER[9]] = _json_bytes(
        {
            "schema": "tetra.v1.roadmap-authority-registry.v110",
            "generation": "product-orchestration-v110",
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
            "schema": "tetra.v1.roadmap.output-content-registry.v109",
            "generation": "product-orchestration-v110",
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
            "schema": "tetra.v1.roadmap.generation-closure.v108",
            "generation": "product-orchestration-v110",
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
        b"tetra-product-orchestration-v110\0"
        + b"".join(
            bytes.fromhex(row["sha256"])
            for row in [*content_rows, *source_rows]
        )
    ).hexdigest()
    values[ACTIVE_POINTER] = _json_bytes(
        {
            "schema": "tetra.v1.authority-manifest.v110",
            "manifest_version": 110,
            "generation": "product-orchestration-v110",
            "active": True,
            "predecessor": {
                "path": V109_POINTER,
                "sha256": V109_POINTER_SHA256,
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
        raise ValidationFailure("partial or reordered V110 generation")
    for path, payload in outputs.items():
        if path == OUTPUT_ORDER[12]:
            continue
        value = json.loads(payload)
        if payload != _json_bytes(value, canonical=True):
            raise ValidationFailure(f"noncanonical V110 JSON member: {path}")
    manifest = json.loads(outputs[ACTIVE_POINTER])
    for path, row in zip(
        OUTPUT_ORDER[:-1], manifest["content_rows"], strict=True
    ):
        expected = {
            "path": path,
            "bytes_u64": str(len(outputs[path])),
            "sha256": hashlib.sha256(outputs[path]).hexdigest(),
        }
        if row != expected:
            raise ValidationFailure(f"mixed or stale V110 member: {path}")
    for path, row in zip(SOURCE_PATHS, manifest["source_rows"], strict=True):
        payload = (root / path).read_bytes()
        expected = {
            "path": path,
            "bytes_u64": str(len(payload)),
            "sha256": hashlib.sha256(payload).hexdigest(),
        }
        if row != expected:
            raise ValidationFailure(f"V110 renderer source binding drift: {path}")


def _matches_output(path: Path, expected: bytes) -> bool:
    return _V109._matches_output(path, expected)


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
                "authoritative V110 successor differs: " + ", ".join(stale)
            )
        del outputs
        gc.collect()
        generation = load_generation(root)
        validate_generation(root, generation)
        readiness_report(root, generation)
        return {"mode": "check", "status": "current", "output_count": output_count}
    journal = root / JOURNAL
    if journal.exists():
        raise ValidationFailure("pending V110 transaction requires manual audit")
    stage = Path(
        tempfile.mkdtemp(prefix=".product-orchestration-v110-stage-", dir=root)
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
                "published V110 member differs: " + ", ".join(stale)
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
        description="Product Orchestration V110 Surface Host authority renderer"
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
        print(f"product-orchestration-v110: {error}", file=os.sys.stderr)
        return 1
    print(json.dumps(result, sort_keys=True))
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
