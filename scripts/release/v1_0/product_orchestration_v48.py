#!/usr/bin/env python3
"""Publish V48 with a bootable, authority-bound V1-041V runtime harness."""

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
    """The V48 successor is partial, stale, or authority-incompatible."""


ROOT = Path(__file__).resolve().parents[3]
V47_MODULE_PATH = ROOT / "scripts/release/v1_0/product_orchestration_v47.py"
V47_POINTER = "docs/contracts/release/v1-authority-manifest.v47.json"
V47_POINTER_SHA256 = (
    "a9b3f2956bf588b4e98ec71d0258826073715f4ab58a8b77b7002a8033e649b7"
)
TASK_ID = "V1-041V"
SOURCE_PHASE = "V1-041V#implementation"
NEXT_READY_PHASE = SOURCE_PHASE
CAPABILITY_ID = "CAP-A8-QEMU-11-0-2-TCG-V1"
DECISION_ID = "TD-010F-A8-PRODUCT-CAPSULE-V17"
SUCCESSOR_PATH = (
    "docs/architecture/linux_trace_isolation_runtime_harness_successor_v1.md"
)
NATIVE_AUTHORITY_PATH = "docs/architecture/native_toolchain_capsule_v17.md"
BACKEND_REGISTRY_PATH = (
    "docs/release/v1_0/bootstrap-vmm-backend-registry.v1.json"
)
QEMU_PATCH_PATH = (
    "tools/native-bootstrap/patches/qemu/"
    "0001-bootstrap-deterministic-machine-v1.patch"
)
CAPABILITY_RECEIPT_SCHEMA_PATH = (
    "docs/contracts/release/external-capability-receipt.v1.schema.json"
)
QEMU_SOURCE_BYTES = 141403712
QEMU_SOURCE_SHA256 = (
    "3745f6ea88e2e87fe0dc838b2b1d4e0a770bf48e01a1d5a186842a1fff76ccf5"
)
QEMU_SOURCE_ROOT_SHA256 = (
    "0060d97571aff2a77caa602c20f835d90cf0d0e48fb86bbca639bd0f5e0f1767"
)
QEMU_PATCH_SHA256 = (
    "5d93880c7e91c390fa79ca81544702f493214b8950e7cce4af0d263fce5d140e"
)
QEMU_REGISTRY_ROW_ID = (
    "2deef43adb22a507185611cb879d47ad9226165308238333720b083edc2eb5b4"
)
QEMU_REGISTRY_SHA256 = (
    "e995a4809baeb885abf65970ce5b447c6d3c928b9b544c662e9ab61750a0fa75"
)
QEMU_ENVIRONMENT_BINDINGS = (
    "TETRA_QEMU_CAPABILITY_RECEIPT",
    "TETRA_QEMU_X86_64",
)
KERNEL_PATH = "reports/v1_0/security/bzImage-tetra-trace-v1"
BASE_INITRAMFS_PATH = (
    "reports/v1_0/security/trace-isolation-initramfs.v1.cpio"
)
CONFIG_PATH = "runtime/kernel/linux_x64/configs/linux-6.18.38-tetra-v1.config"
TOOLCHAIN_LOCK_PATH = "docs/release/v1_0/toolchain-lock.v2.json"
CAPABILITY_PROFILE = "a8-qemu-11.0.2-tcg-trace-isolation-v1"
MACHINE_PROFILE_SHA256 = (
    "612796d195d76b25f6921e38edbd3240e98da123dfa77f367e5798e197ddfe69"
)
IMPLEMENTATION_TEXT = (
    "Boot the exact V1-041T kernel with the exact V1-041T initramfs retained "
    "as an immutable prefix and a deterministic V1-041V-owned runtime newc "
    "overlay selected only by rdinit=/runtime/init. Bind the base, overlay, "
    "combined initramfs, controller, six role fixtures and ToolchainLockV2 "
    "digests. Use the A8-pinned network-denied QEMU 11.0.2 TCG machine "
    "selected by CAP-A8-QEMU-11-0-2-TCG-V1 and the exact 347-byte machine "
    "profile. Verify the capability lease, TD-010F decision, source archive, "
    "source root, backend registry row, deterministic-machine patch, machine "
    "profile, TCG-only mode, network absence and SHA-256 of the opened "
    "executable before boot. Authenticate boot ID/config/kernel/build receipt "
    "and run every protected role fixture. For each fresh process accept one "
    "exact 64-byte TetraTraceHelloV1, take two complete external kernel-state "
    "samples with BEGIN2-END1 at least 100,000,000 ns and END2-BEGIN1 at most "
    "1,000,000,000 ns, no retry, then emit the exact 512-byte receipt before "
    "releasing any sensitive capability. Run the full external-denial, "
    "self-fatal, re-exec, fork, stale-mm, proc-mem, coredump, perf, pidfd, "
    "kcmp, seccomp and shutdown corpus."
)
DONE_TEXT = (
    "Two fresh boots produce independently valid raw receipts and transcripts "
    "for every role; positive self-read and child inheritance cases pass. "
    "Every compiled enabled protected-target denial returns EPERM without "
    "target death; every isolated outgoing trace or dumpability attempt returns "
    "EPERM and kills only that caller group. Surfaces compiled out by the "
    "pinned config are recorded as ABSENT_BY_PINNED_CONFIG with the specified "
    "ENOSYS or ENOENT observation; absence is never converted into success, "
    "skipped coverage or an emulated EPERM result. Old-mm and write capabilities "
    "never read or mutate protected memory. An independent verifier recomputes "
    "all capability, executable, receipt, timing, negative-set and boot identity "
    "hashes. QEMU is not hardware qualification and this result remains "
    "nonpromotable as product-hardware proof."
)
FORBIDDEN_TEXT = (
    "Do not reuse a process, boot, receipt or historical report; retry a sample; "
    "observe approximately rather than at-least 100 ms; release fds before "
    "receipt; use Yama, ptrace, process_vm or root capability as the positive "
    "read path; kill a protected target for an external denial; resolve QEMU "
    "from PATH; use an unbound executable, fixture receipt, KVM or guest "
    "networking; translate ENOSYS or ENOENT into EPERM; or treat QEMU proof as "
    "final product hardware proof."
)


def _load_v47_module():
    spec = importlib.util.spec_from_file_location(
        "tetra_product_orchestration_v47_for_v48", V47_MODULE_PATH
    )
    if spec is None or spec.loader is None:
        raise ValidationFailure("Product Orchestration V47 renderer is unavailable")
    module = importlib.util.module_from_spec(spec)
    spec.loader.exec_module(module)
    return module


_V47 = _load_v47_module()
_BASE = _V47._BASE
_PHASE_PROJECTION = _V47._PHASE_PROJECTION
_DIGESTS = _V47._DIGESTS

OUTPUT_ORDER = (
    "docs/contracts/release/v1-roadmap-task-graph.v48.json",
    "docs/contracts/release/v1-roadmap-task-io.v48.json",
    "docs/contracts/release/v1-external-capabilities.v47.json",
    "docs/contracts/release/v1-roadmap-evidence-contracts.v47.json",
    "docs/contracts/release/v1-roadmap-proof-modules.v48.json",
    "docs/contracts/release/v1-roadmap-proof-cases.v48.json",
    "docs/contracts/release/v1-roadmap-invalidation-dag.v48.json",
    "docs/contracts/release/v1-roadmap-coverage.v48.json",
    "docs/contracts/release/v1-roadmap-local-output-catalog.v47.json",
    "docs/contracts/release/v1-roadmap-authority-registry.v48.json",
    "docs/contracts/release/v1-roadmap-output-content-registry.v47.json",
    "docs/contracts/release/v1-roadmap-generation-closure.v46.json",
    (
        "docs/plans/2026-08-10-tetra-v1-product-orchestration-v48-"
        "v1-041v-runtime-harness.md"
    ),
    "docs/contracts/release/v1-authority-manifest.v48.json",
)
ACTIVE_POINTER = OUTPUT_ORDER[-1]
SOURCE_PATHS = (
    V47_POINTER,
    "scripts/release/v1_0/product_orchestration_v47.py",
    "scripts/release/v1_0/validate-v1-roadmap-v47.py",
    (
        "tools/scriptstest/release_v10/"
        "product_orchestration_v47_v1_041v_qemu_authority_successor_test.py"
    ),
    "scripts/release/v1_0/product_orchestration_v48.py",
    "scripts/release/v1_0/validate-v1-roadmap-v48.py",
    (
        "tools/scriptstest/release_v10/"
        "product_orchestration_v48_v1_041v_runtime_harness_successor_test.py"
    ),
    SUCCESSOR_PATH,
)
JOURNAL = ".product-orchestration-v48-transaction.json"
_PATH_REPLACEMENTS = dict(zip(_V47.OUTPUT_ORDER, OUTPUT_ORDER, strict=True))


def _json_bytes(value: Any, *, canonical: bool = False) -> bytes:
    return _V47._json_bytes(value, canonical=canonical)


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
        ("product-orchestration-v47", "product-orchestration-v48"),
        ("tetra.v1.roadmap.task-graph.v47", "tetra.v1.roadmap.task-graph.v48"),
        ("tetra.v1.roadmap.task-io.v47", "tetra.v1.roadmap.task-io.v48"),
        ("tetra.v1.external-capabilities.v46", "tetra.v1.external-capabilities.v47"),
        (
            "tetra.v1.roadmap.evidence-contracts.v46",
            "tetra.v1.roadmap.evidence-contracts.v47",
        ),
        ("tetra.v1.roadmap.proof-registry.v47", "tetra.v1.roadmap.proof-registry.v48"),
        (
            "tetra.v1.roadmap.proof-case-manifest.v47",
            "tetra.v1.roadmap.proof-case-manifest.v48",
        ),
        ("tetra.v1.invalidation-graph.v49", "tetra.v1.invalidation-graph.v50"),
        ("tetra.v1.roadmap.coverage.v47", "tetra.v1.roadmap.coverage.v48"),
        (
            "tetra.v1.roadmap.local-output-contract-catalog.v46",
            "tetra.v1.roadmap.local-output-contract-catalog.v47",
        ),
    )
    for old, new in replacements:
        value = value.replace(old, new)
    return value


def _graph_task(
    container: dict[str, Any], task_id: str = TASK_ID
) -> dict[str, Any]:
    return next(row for row in container["tasks"] if row["id"] == task_id)


def _io_task(
    container: dict[str, Any], task_id: str = TASK_ID
) -> dict[str, Any]:
    return next(row for row in container["tasks"] if row["task_id"] == task_id)


def _proof(container: dict[str, Any], task_id: str = TASK_ID) -> dict[str, Any]:
    return next(
        row for row in container["proof_contracts"]
        if row["task_id"] == task_id
    )


def _evidence(container: dict[str, Any], task_id: str = TASK_ID) -> dict[str, Any]:
    return next(row for row in container["contracts"] if row["task_id"] == task_id)


def _descendants(
    nodes: list[dict[str, Any]],
    edges: list[dict[str, Any]],
    order: list[str],
    source: str,
) -> list[str]:
    node_ids = {row["node_id"] for row in nodes}
    if source not in node_ids:
        raise ValidationFailure("V48 invalidation source is absent")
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


def _proof_ref_mismatches(generation: dict[str, Any]) -> list[str]:
    return _V47._proof_ref_mismatches(generation)


def _selector_identity_issues(generation: dict[str, Any]) -> list[str]:
    return _V47._selector_identity_issues(generation)


def _mutation_argv(task_id: str) -> list[str]:
    return [
        "${TETRA_ROADMAP_EXEC}",
        "run-product-mutation-case",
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
        task_id = task["task_id"]
        command = next(
            row for row in task["commands"] if row["class"] == "mutation_runner"
        )
        if command["argv"] != _mutation_argv(task_id):
            raise ValidationFailure(f"{task_id} active mutation authority is stale")
        paths = {row["locator"]: row for row in task["paths"]}
        if (
            _BASE.STALE_CORPUS_PATH in paths
            or not _BASE.EXECUTOR_PATHS.issubset(paths)
        ):
            raise ValidationFailure(f"{task_id} product runner owner path drifted")
        for locator in _BASE.EXECUTOR_PATHS:
            row = paths[locator]
            if (
                row["access"] != "read"
                or row["producer"] != "WK-EXE-02"
                or row["baseline_producer"] != "WK-EXE-02"
                or row.get("output_owner") is not None
            ):
                raise ValidationFailure(
                    f"{task_id} product runner ownership binding is invalid"
                )


def _read_path(
    locator: str,
    *,
    producer: str = "authority-baseline",
    availability_phase: str = "implementation",
    consumption_phase: str = "implementation",
) -> dict[str, Any]:
    authority = producer == "authority-baseline"
    return {
        "locator": locator,
        "kind": "file",
        "role": "existing_read" if authority else "generated",
        "scope": "exact",
        "access": "read",
        "producer": producer,
        "baseline_producer": producer,
        "output_owner": None,
        "producer_closure": [producer],
        "baseline_state": "must_exist" if authority else "producer_owned",
        "digest_rule": "sha256-exact-bytes",
        "availability_phase": availability_phase,
        "consumption_phase": consumption_phase,
    }


def _external_path() -> dict[str, Any]:
    return {
        "locator": CAPABILITY_ID,
        "kind": "external",
        "role": "external",
        "scope": "exact",
        "access": "read",
        "producer": CAPABILITY_ID,
        "baseline_producer": CAPABILITY_ID,
        "output_owner": None,
        "producer_closure": [CAPABILITY_ID],
        "baseline_state": "capability_registry",
        "digest_rule": "capability-receipt-sha256",
        "availability_phase": "implementation",
        "consumption_phase": "evidence",
    }


def _qemu_capability() -> dict[str, Any]:
    return {
        "capability_id": CAPABILITY_ID,
        "kind": "pinned-network-denied-qemu-tcg-runtime",
        "probe_task": TASK_ID,
        "consumers": [TASK_ID],
        "profile_input": SUCCESSOR_PATH,
        "profile_producer": "V1-100 authority successor",
        "receipt_profile": CAPABILITY_PROFILE,
        "machine_profile_sha256": MACHINE_PROFILE_SHA256,
        "dispatch_requirement": (
            "one exclusive single-attempt lease for the exact QEMU 11.0.2 TCG "
            "executable whose opened bytes, source archive, source root, backend "
            "registry row, deterministic-machine patch and exact 347-byte "
            "machine profile match TD-010F-A8-PRODUCT-CAPSULE-V17; the exact "
            "V1-041T initramfs is an immutable prefix of the V1-041V runtime "
            "overlay and guest networking is absent"
        ),
        "lease_mode": "single_attempt_exclusive_emulator_lease",
        "receipt_binding": [
            "authority_decision_id",
            "source_lock_id",
            "qemu_version",
            "qemu_source_bytes_u64",
            "qemu_source_sha256",
            "backend_registry_row_id",
            "backend_registry_sha256",
            "qemu_patch_sha256",
            "qemu_source_root_sha256",
            "qemu_executable_sha256",
            "machine_profile_sha256",
            "tcg_only",
            "network_absent",
            "lease_id",
            "attempt_id",
        ],
        "receipt_schema": CAPABILITY_RECEIPT_SCHEMA_PATH,
        "credential_names": list(QEMU_ENVIRONMENT_BINDINGS),
        "authorization_classes": ["external-compute-lease"],
        "network_destination_set": "none",
        "freshness": (
            "one V1-041V evidence attempt; lease, opened executable, machine "
            "profile and boot campaign remain identical through both fresh boots"
        ),
        "invalidation": [
            "lease-expiry-or-attempt-change",
            "qemu-executable-or-source-root-change",
            "backend-registry-row-or-patch-change",
            "machine-profile-or-acceleration-change",
            "guest-network-presence",
        ],
        "failure_codes": [
            "CAPABILITY_ABSENT",
            "CAPABILITY_EXPIRED",
            "CAPABILITY_PROFILE_MISMATCH",
            "QEMU_EXECUTABLE_DIGEST_MISMATCH",
            "QEMU_BACKEND_AUTHORITY_MISMATCH",
            "QEMU_TCG_OR_NETWORK_POLICY_MISMATCH",
        ],
        "missing_behavior": "WAITING_EXTERNAL_CAPABILITY",
        "execution_phase": "evidence",
        "command_bindings": [{
            "task_id": TASK_ID,
            "phase": "evidence",
            "command_id": "V1-041V.integration.0",
        }],
    }


def _repair_v1_041v_runtime_harness(generation: dict[str, Any]) -> None:
    graph = _graph_task(generation["task_graph"])
    if (
        graph["hard_predecessors"] != ["V1-000H", "V1-041T"]
        or graph["unified_hard_predecessors"] != ["V1-000H", "V1-041T"]
        or DECISION_ID not in graph["decisions"]
        or graph["external_requirements"] != [CAPABILITY_ID]
        or graph["evidence_external_requirements"] != [CAPABILITY_ID]
        or generation["task_graph"]["product_hard_edge_count"] != 307
        or generation["task_graph"]["unified_hard_edge_count"] != 313
    ):
        raise ValidationFailure("V47 V1-041V predecessor authority drifted")

    detail = graph["authored_task_detail"]
    file_entries = (
        "E:" + SUCCESSOR_PATH,
        "G:" + KERNEL_PATH,
        "G:" + BASE_INITRAMFS_PATH,
        "G:" + CONFIG_PATH,
        "G:" + TOOLCHAIN_LOCK_PATH,
    )
    if any(entry in detail["files"] for entry in file_entries):
        raise ValidationFailure("V47 unexpectedly binds a runtime harness input")
    detail["files"].extend(file_entries)
    if not detail["implement"][2].startswith(
        "Boot the exact V1-041T image in the A8-pinned network-denied QEMU"
    ):
        raise ValidationFailure("V47 V1-041V runtime defect is not exact")
    detail["implement"][2] = IMPLEMENTATION_TEXT

    task_io = generation["task_io"]
    task = _io_task(task_io)
    paths = {row["locator"] for row in task["paths"]}
    new_paths = (
        _read_path(SUCCESSOR_PATH),
        _read_path(
            KERNEL_PATH,
            producer="V1-041T",
            availability_phase="evidence",
            consumption_phase="evidence",
        ),
        _read_path(
            BASE_INITRAMFS_PATH,
            producer="V1-041T",
            availability_phase="evidence",
            consumption_phase="evidence",
        ),
        _read_path(
            CONFIG_PATH,
            producer="V1-041T",
            consumption_phase="evidence",
        ),
        _read_path(
            TOOLCHAIN_LOCK_PATH,
            producer="V1-000",
            availability_phase="evidence",
            consumption_phase="evidence",
        ),
    )
    if any(row["locator"] in paths for row in new_paths):
        raise ValidationFailure("V47 unexpectedly declares a runtime harness path")
    task["paths"].extend(new_paths)
    task["paths"].sort(key=lambda row: row["locator"].encode("utf-8"))
    build_receipt = next(
        row for row in task["paths"]
        if row["locator"] == "reports/v1_0/security/trace-isolation-build.json"
    )
    if build_receipt["producer"] != "V1-041T":
        raise ValidationFailure("V47 trace build receipt producer drifted")
    build_receipt["availability_phase"] = "evidence"
    task["negative_tests"].append(
        "Reject a missing, substituted, reordered or non-prefix V1-041T base "
        "initramfs; an unbound runtime overlay/controller/role binary; a machine "
        "profile other than the exact 347-byte V48 profile; or rdinit fallback "
        "to the V1-041T boot sentinel."
    )

    capabilities = generation["capabilities"]
    matches = [
        row for row in capabilities["capabilities"]
        if row["capability_id"] == CAPABILITY_ID
    ]
    if len(matches) != 1:
        raise ValidationFailure("V47 QEMU capability is absent or ambiguous")
    matches[0].clear()
    matches[0].update(_qemu_capability())


def _build_generation(root: Path) -> dict[str, Any]:
    predecessor = _V47.load_generation(root)
    _V47.validate_generation(root, predecessor)
    generation = _replace(copy.deepcopy(predecessor))
    generation["generation"] = "product-orchestration-v48"
    generation["task_graph"].update({
        "schema": "tetra.v1.roadmap.task-graph.v48",
        "generation": "product-orchestration-v48",
    })
    generation["task_io"].update({
        "schema": "tetra.v1.roadmap.task-io.v48",
        "generation": "product-orchestration-v48",
    })
    generation["capabilities"]["schema"] = "tetra.v1.external-capabilities.v47"
    generation["evidence"]["schema"] = "tetra.v1.roadmap.evidence-contracts.v47"
    generation["proof_modules"]["schema"] = "tetra.v1.roadmap.proof-registry.v48"
    generation["proof_cases"]["schema"] = (
        "tetra.v1.roadmap.proof-case-manifest.v48"
    )
    generation["coverage"].update({
        "schema": "tetra.v1.roadmap.coverage.v48",
        "generation": "product-orchestration-v48",
    })
    generation["local_output_catalog"].update({
        "schema": "tetra.v1.roadmap.local-output-contract-catalog.v47",
        "generation": "product-orchestration-v48",
    })

    selector_repair = _BASE._refresh_selector_identities(generation["proof_cases"])
    if (
        selector_repair["before"]["case_count"]
        != _BASE.EXPECTED_STALE_CASE_COUNT
        or selector_repair["after"]["case_count"] != 0
        or selector_repair["changed_case_count"]
        != _BASE.EXPECTED_STALE_CASE_COUNT
    ):
        raise ValidationFailure("V48 versioned selector refresh is incomplete")
    _repair_v1_041v_runtime_harness(generation)
    _BASE._recompute_proof_closure(generation)

    nodes, edges, order = _PHASE_PROJECTION(generation["task_graph"])
    invalidated = _descendants(nodes, edges, order, SOURCE_PHASE)
    generation["invalidation"] = {
        "schema": "tetra.v1.invalidation-graph.v50",
        "generation": "product-orchestration-v48",
        "phase_nodes": nodes,
        "phase_edges": edges,
        "phase_topological_order": order,
        "phase_node_count": len(nodes),
        "phase_edge_count": len(edges),
        "phase_cycle_count": 0,
        "authority_successor_invalidation": {
            "successor_id": "V1_041V_RUNTIME_HARNESS_SUCCESSOR_V1",
            "owner_task_id": "V1-100",
            "source_phase_id": SOURCE_PHASE,
            "next_ready_phase_id": NEXT_READY_PHASE,
            "reason": "V1_041V_RUNTIME_IMAGE_INPUT_AND_PROFILE_AUTHORITY_ABSENT",
            "observed_failure_code": "TRACE_RUNTIME_HARNESS_UNBOOTABLE",
            "mismatched_task_id": TASK_ID,
            "capability_id": CAPABILITY_ID,
            "decision_id": DECISION_ID,
            "qemu_backend_registry_row_id": QEMU_REGISTRY_ROW_ID,
            "qemu_source_sha256": QEMU_SOURCE_SHA256,
            "qemu_source_root_sha256": QEMU_SOURCE_ROOT_SHA256,
            "qemu_patch_sha256": QEMU_PATCH_SHA256,
            "machine_profile_sha256": MACHINE_PROFILE_SHA256,
            "kernel_path": KERNEL_PATH,
            "base_initramfs_path": BASE_INITRAMFS_PATH,
            "runtime_init": "/runtime/init",
            "compiled_out_outcome": "ABSENT_BY_PINNED_CONFIG",
            "decision_successor_path": SUCCESSOR_PATH,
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


def _validate_v1_041v_runtime_harness(
    root: Path, generation: dict[str, Any]
) -> None:
    graph = _graph_task(generation["task_graph"])
    parent = _graph_task(generation["task_graph"], "V1-000H")
    expected_implementation_parent = {
        "task_id": "V1-000H",
        "phase": "implementation",
        "required_outcome": "IMPLEMENTATION_DONE",
    }
    if (
        graph["hard_predecessors"] != ["V1-000H", "V1-041T"]
        or graph["unified_hard_predecessors"] != ["V1-000H", "V1-041T"]
        or graph["implementation_predecessors"].count(
            expected_implementation_parent
        ) != 1
        or DECISION_ID not in graph["decisions"]
        or graph["external_requirements"] != [CAPABILITY_ID]
        or graph["implementation_external_requirements"] != []
        or graph["evidence_external_requirements"] != [CAPABILITY_ID]
        or parent["next_tasks"].count({"task": TASK_ID, "outcome": "DONE"}) != 1
        or generation["task_graph"]["product_hard_edge_count"] != 307
        or generation["task_graph"]["unified_hard_edge_count"] != 313
    ):
        raise ValidationFailure("V1-041V QEMU graph authority mismatch")

    detail = graph["authored_task_detail"]
    expected_file_entries = (
        "E:" + SUCCESSOR_PATH,
        "E:" + NATIVE_AUTHORITY_PATH,
        "G:" + BACKEND_REGISTRY_PATH,
        "G:" + QEMU_PATCH_PATH,
        "G:" + CAPABILITY_RECEIPT_SCHEMA_PATH,
        "G:" + KERNEL_PATH,
        "G:" + BASE_INITRAMFS_PATH,
        "G:" + CONFIG_PATH,
        "G:" + TOOLCHAIN_LOCK_PATH,
        "X:" + CAPABILITY_ID,
    )
    if (
        any(detail["files"].count(entry) != 1 for entry in expected_file_entries)
        or detail["implement"][2] != IMPLEMENTATION_TEXT
        or detail["done"] != DONE_TEXT
        or detail["forbidden"] != FORBIDDEN_TEXT
        or "ABSENT_BY_PINNED_CONFIG" not in detail["done"]
        or "QEMU is not hardware qualification" not in detail["done"]
        or "immutable prefix" not in detail["implement"][2]
        or "rdinit=/runtime/init" not in detail["implement"][2]
    ):
        raise ValidationFailure("V1-041V runtime harness authored contract mismatch")

    task_io = generation["task_io"]
    task = _io_task(task_io)
    paths = {row["locator"]: row for row in task["paths"]}
    expected_paths = {
        SUCCESSOR_PATH: _read_path(SUCCESSOR_PATH),
        NATIVE_AUTHORITY_PATH: _read_path(NATIVE_AUTHORITY_PATH),
        BACKEND_REGISTRY_PATH: _read_path(
            BACKEND_REGISTRY_PATH, producer="V1-000H"
        ),
        QEMU_PATCH_PATH: _read_path(QEMU_PATCH_PATH, producer="V1-000H"),
        CAPABILITY_RECEIPT_SCHEMA_PATH: _read_path(
            CAPABILITY_RECEIPT_SCHEMA_PATH, producer="V1-000A"
        ),
        KERNEL_PATH: _read_path(
            KERNEL_PATH,
            producer="V1-041T",
            availability_phase="evidence",
            consumption_phase="evidence",
        ),
        BASE_INITRAMFS_PATH: _read_path(
            BASE_INITRAMFS_PATH,
            producer="V1-041T",
            availability_phase="evidence",
            consumption_phase="evidence",
        ),
        CONFIG_PATH: _read_path(
            CONFIG_PATH,
            producer="V1-041T",
            consumption_phase="evidence",
        ),
        TOOLCHAIN_LOCK_PATH: _read_path(
            TOOLCHAIN_LOCK_PATH,
            producer="V1-000",
            availability_phase="evidence",
            consumption_phase="evidence",
        ),
        CAPABILITY_ID: _external_path(),
    }
    if any(paths.get(locator) != row for locator, row in expected_paths.items()):
        raise ValidationFailure("V1-041V runtime harness task-I/O path mismatch")
    build_receipt = paths.get(
        "reports/v1_0/security/trace-isolation-build.json", {}
    )
    if (
        build_receipt.get("producer") != "V1-041T"
        or build_receipt.get("availability_phase") != "evidence"
        or build_receipt.get("consumption_phase") != "evidence"
    ):
        raise ValidationFailure("V1-041V build receipt phase binding mismatch")
    expected_binding = {
        "type": "absolute-path",
        "source": "typed-task-parameter",
        "required": True,
        "empty_allowed": False,
    }
    if any(
        task_io["environment_bindings"].get(name) != expected_binding
        for name in QEMU_ENVIRONMENT_BINDINGS
    ):
        raise ValidationFailure("V1-041V QEMU environment binding mismatch")
    capability_lock = "capability:" + CAPABILITY_ID
    if (
        task["locks"]
        != [capability_lock, "lane:security-trace-boot"]
        or task["phase_locks"]["implementation"]
        != ["lane:security-trace-boot"]
        or task["phase_locks"]["evidence"]
        != [capability_lock, "lane:security-trace-boot"]
    ):
        raise ValidationFailure("V1-041V QEMU phase lock mismatch")
    integration = next(
        row for row in task["commands"]
        if row["id"] == "V1-041V.integration.0"
    )
    expected_argv = [
        "bash",
        "scripts/release/v1_0/boot-trace-isolation-kernel.sh",
        "--qemu",
        "${TETRA_QEMU_X86_64}",
        "--capability-receipt",
        "${TETRA_QEMU_CAPABILITY_RECEIPT}",
        "--network",
        "deny",
        "--build-receipt",
        "reports/v1_0/security/trace-isolation-build.json",
        "--fresh-boots",
        "2",
        "--out",
        "${TETRA_EVIDENCE_ROOT}/security/trace-isolation-runtime",
    ]
    if (
        integration["argv"] != expected_argv
        or integration["environment_refs"]
        != [
            "TETRA_EVIDENCE_ROOT",
            "TETRA_QEMU_CAPABILITY_RECEIPT",
            "TETRA_QEMU_X86_64",
        ]
        or integration["required_capability_ids"] != [CAPABILITY_ID]
        or not any(
            "ABSENT_BY_PINNED_CONFIG" in row for row in task["negative_tests"]
        )
        or not any(
            "non-prefix V1-041T base initramfs" in row
            for row in task["negative_tests"]
        )
    ):
        raise ValidationFailure("V1-041V QEMU command/negative binding mismatch")

    capabilities = generation["capabilities"]
    matches = [
        row for row in capabilities["capabilities"]
        if row["capability_id"] == CAPABILITY_ID
    ]
    if (
        capabilities["capability_count"] != 16
        or len(capabilities["capabilities"]) != 16
        or matches != [_qemu_capability()]
    ):
        raise ValidationFailure("V1-041V runtime capability contract mismatch")

    if (
        hashlib.sha256((root / BACKEND_REGISTRY_PATH).read_bytes()).hexdigest()
        != QEMU_REGISTRY_SHA256
        or hashlib.sha256((root / QEMU_PATCH_PATH).read_bytes()).hexdigest()
        != QEMU_PATCH_SHA256
    ):
        raise ValidationFailure("V1-041V pinned QEMU authority bytes drifted")
    registry = _load(root, BACKEND_REGISTRY_PATH)
    rows = [row for row in registry["rows"] if row["row_id"] == QEMU_REGISTRY_ROW_ID]
    if len(rows) != 1:
        raise ValidationFailure("V1-041V pinned QEMU backend row is absent")
    qemu = rows[0]
    if (
        registry.get("decision_id") != DECISION_ID
        or qemu.get("backend_id") != "qemu-tcg-11.0.2"
        or qemu.get("version") != "11.0.2"
        or qemu.get("execution_core") != "TCG"
        or qemu.get("hardware_acceleration") is not False
        or qemu.get("source_archive")
        != {
            "bytes": QEMU_SOURCE_BYTES,
            "sha256": QEMU_SOURCE_SHA256,
            "source_id": "SL-QEMU-11_0_2",
            "url": "https://download.qemu.org/qemu-11.0.2.tar.xz",
        }
        or qemu.get("source_root_sha256") != QEMU_SOURCE_ROOT_SHA256
        or qemu.get("patch")
        != {"path": QEMU_PATCH_PATH, "sha256": QEMU_PATCH_SHA256}
    ):
        raise ValidationFailure("V1-041V pinned QEMU backend identity mismatch")


def validate_generation(root: Path, generation: dict[str, Any]) -> None:
    if hashlib.sha256((root / V47_POINTER).read_bytes()).hexdigest() != V47_POINTER_SHA256:
        raise ValidationFailure("immutable Product V47 predecessor drift")
    if generation.get("generation") != "product-orchestration-v48":
        raise ValidationFailure("V48 generation identity mismatch")
    expected_schemas = {
        "task_graph": "tetra.v1.roadmap.task-graph.v48",
        "task_io": "tetra.v1.roadmap.task-io.v48",
        "capabilities": "tetra.v1.external-capabilities.v47",
        "evidence": "tetra.v1.roadmap.evidence-contracts.v47",
        "proof_modules": "tetra.v1.roadmap.proof-registry.v48",
        "proof_cases": "tetra.v1.roadmap.proof-case-manifest.v48",
        "coverage": "tetra.v1.roadmap.coverage.v48",
        "local_output_catalog": "tetra.v1.roadmap.local-output-contract-catalog.v47",
    }
    for key, schema in expected_schemas.items():
        if generation[key].get("schema") != schema:
            raise ValidationFailure(f"V48 {key} schema mismatch")

    selector_issues = _selector_identity_issues(generation)
    if selector_issues:
        raise ValidationFailure(
            "V48 selector identity mismatch: " + ", ".join(selector_issues[:8])
        )
    _BASE._validate_proof_digests(generation)
    mismatches = _proof_ref_mismatches(generation)
    if mismatches:
        raise ValidationFailure(
            "V48 proof-reference closure mismatch: "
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
                f"{evidence['task_id']} V48 evidence dispatch proof hash mismatch"
            )

    encoded = json.dumps(generation, ensure_ascii=False, sort_keys=True)
    stale = [
        old for old, new in zip(_V47.OUTPUT_ORDER, OUTPUT_ORDER, strict=True)
        if old != new and old in encoded
    ]
    if stale:
        raise ValidationFailure("stale V47 authority locator remains: " + ", ".join(stale))
    _validate_runner_ownership(generation)
    _validate_v1_041v_runtime_harness(root, generation)

    nodes, edges, order = _PHASE_PROJECTION(generation["task_graph"])
    descendants = _descendants(nodes, edges, order, SOURCE_PHASE)
    invalidation = generation["invalidation"]
    successor = invalidation.get("authority_successor_invalidation", {})
    if (
        invalidation["phase_nodes"] != nodes
        or invalidation["phase_edges"] != edges
        or invalidation["phase_topological_order"] != order
        or invalidation["phase_cycle_count"] != 0
        or invalidation["schema"] != "tetra.v1.invalidation-graph.v50"
        or successor.get("successor_id")
        != "V1_041V_RUNTIME_HARNESS_SUCCESSOR_V1"
        or successor.get("owner_task_id") != "V1-100"
        or successor.get("source_phase_id") != SOURCE_PHASE
        or successor.get("next_ready_phase_id") != NEXT_READY_PHASE
        or successor.get("reason")
        != "V1_041V_RUNTIME_IMAGE_INPUT_AND_PROFILE_AUTHORITY_ABSENT"
        or successor.get("observed_failure_code")
        != "TRACE_RUNTIME_HARNESS_UNBOOTABLE"
        or successor.get("mismatched_task_id") != TASK_ID
        or successor.get("capability_id") != CAPABILITY_ID
        or successor.get("decision_id") != DECISION_ID
        or successor.get("qemu_backend_registry_row_id")
        != QEMU_REGISTRY_ROW_ID
        or successor.get("qemu_source_sha256") != QEMU_SOURCE_SHA256
        or successor.get("qemu_source_root_sha256")
        != QEMU_SOURCE_ROOT_SHA256
        or successor.get("qemu_patch_sha256") != QEMU_PATCH_SHA256
        or successor.get("machine_profile_sha256") != MACHINE_PROFILE_SHA256
        or successor.get("kernel_path") != KERNEL_PATH
        or successor.get("base_initramfs_path") != BASE_INITRAMFS_PATH
        or successor.get("runtime_init") != "/runtime/init"
        or successor.get("compiled_out_outcome")
        != "ABSENT_BY_PINNED_CONFIG"
        or successor.get("decision_successor_path") != SUCCESSOR_PATH
        or successor.get("prior_bootstrap_trust_reusable") is not True
        or successor.get("prior_product_evidence_reusable") is not False
        or successor.get("invalidated_phase_ids") != descendants
        or successor.get("invalidated_phase_count") != len(descendants)
    ):
        raise ValidationFailure("V48 successor invalidation closure mismatch")
    for required in ("V1-041V#implementation", "V1-041V#evidence"):
        if required not in descendants:
            raise ValidationFailure(f"V48 invalidation omits {required}")
    for retained in (
        "V1-041T#implementation",
        "V1-061#implementation",
        "V1-076A#implementation",
    ):
        if retained in descendants:
            raise ValidationFailure(f"V48 invalidation incorrectly includes {retained}")


def validate_predecessor(root: Path) -> None:
    if hashlib.sha256((root / V47_POINTER).read_bytes()).hexdigest() != V47_POINTER_SHA256:
        raise ValidationFailure("immutable Product V47 predecessor drift")
    _V47.validate_generation(root, _V47.load_generation(root))


def readiness_report(root: Path, generation: dict[str, Any]) -> dict[str, Any]:
    validate_generation(root, generation)
    return {
        "ready_phase_count": 1,
        "repository_local_phase_ids": [NEXT_READY_PHASE],
        "waiting_external_capabilities": [
            CAPABILITY_ID,
            "CAP-NATIVE-SOURCE-CAPTURE-V1",
            _DIGESTS.CAPABILITY_V2,
            "CAP-SURFACE-INPUT-SNAPSHOT-V1",
        ],
        "proof_ref_mismatch_count": len(_proof_ref_mismatches(generation)),
        "selector_identity_mismatch_count": len(
            _selector_identity_issues(generation)
        ),
        "qemu_capability_id": CAPABILITY_ID,
        "qemu_backend_registry_row_id": QEMU_REGISTRY_ROW_ID,
        "machine_profile_sha256": MACHINE_PROFILE_SHA256,
        "runtime_init": "/runtime/init",
        "compiled_out_outcome": "ABSENT_BY_PINNED_CONFIG",
        "authority_repair_owner_task_id": "V1-100",
        "prior_bootstrap_trust_reusable": True,
        "prior_product_evidence_reusable": False,
    }


def _appendix() -> str:
    return (
        "# Tetra v1 Product Orchestration V48 V1-041V runtime harness repair\n\n"
        "V48 preserves immutable V47, bootstrap trust, and completed product "
        "implementations through V1-041T, V1-061 and V1-076A. V47 supplies no "
        "kernel or initramfs read edge to V1-041V, its V1-041T initramfs is only "
        "a role-1 boot sentinel, and its capability leaves machine-profile bytes "
        "unfrozen. V48 binds the exact V1-041T kernel and base initramfs, an "
        "immutable-prefix V1-041V runtime overlay selected by rdinit, the "
        "evidence-produced ToolchainLockV2 and the exact 347-byte QEMU profile. "
        "It refreshes selector identities, recomputes every dependent authority "
        "and proof digest, and invalidates exactly the transitive closure from "
        "V1-041V#implementation. No V1-041T artifact is edited and no sentinel, "
        "fixture, fallback or simulated capability is promoted as evidence.\n"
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
        "schema": "tetra.v1.roadmap-authority-registry.v48",
        "generation": "product-orchestration-v48",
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
        "schema": "tetra.v1.roadmap.output-content-registry.v47",
        "generation": "product-orchestration-v48",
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
        "schema": "tetra.v1.roadmap.generation-closure.v46",
        "generation": "product-orchestration-v48",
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
        b"tetra-product-orchestration-v48\0"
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
        "prior_product_evidence_reusable": False,
    })
    values[ACTIVE_POINTER] = _json_bytes({
        "schema": "tetra.v1.authority-manifest.v48",
        "manifest_version": 48,
        "generation": "product-orchestration-v48",
        "active": True,
        "predecessor": {
            "path": V47_POINTER,
            "sha256": V47_POINTER_SHA256,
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
        raise ValidationFailure("partial or reordered V48 generation")
    manifest = json.loads(outputs[ACTIVE_POINTER])
    for path, row in zip(OUTPUT_ORDER[:-1], manifest["content_rows"], strict=True):
        if row != {
            "path": path,
            "bytes_u64": str(len(outputs[path])),
            "sha256": hashlib.sha256(outputs[path]).hexdigest(),
        }:
            raise ValidationFailure(f"mixed or stale V48 member: {path}")
    for path, row in zip(SOURCE_PATHS, manifest["source_rows"], strict=True):
        payload = (root / path).read_bytes()
        if row != {
            "path": path,
            "bytes_u64": str(len(payload)),
            "sha256": hashlib.sha256(payload).hexdigest(),
        }:
            raise ValidationFailure(f"V48 renderer source binding drift: {path}")
    if outputs[ACTIVE_POINTER] != _json_bytes(manifest, canonical=True):
        raise ValidationFailure("V48 active manifest is not canonical JSON")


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
                "authoritative V48 successor differs: " + ", ".join(stale)
            )
        del outputs
        gc.collect()
        generation = load_generation(root)
        validate_generation(root, generation)
        readiness_report(root, generation)
        return {"mode": "check", "status": "current", "output_count": output_count}

    journal = root / JOURNAL
    if journal.exists():
        raise ValidationFailure("pending V48 transaction requires manual audit")
    stage = Path(tempfile.mkdtemp(prefix=".product-orchestration-v48-stage-", dir=root))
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
            raise ValidationFailure("published V48 member differs: " + ", ".join(stale))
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
        description="Product Orchestration V48 V1-041V QEMU authority renderer"
    )
    modes = parser.add_mutually_exclusive_group()
    modes.add_argument("--check", action="store_true")
    modes.add_argument("--write", action="store_true")
    options = parser.parse_args(arguments)
    try:
        result = run(ROOT, write=options.write)
    except (ValidationFailure, OSError, KeyError, StopIteration, TypeError, ValueError) as error:
        print(f"product-orchestration-v48: {error}", file=os.sys.stderr)
        return 1
    print(json.dumps(result, sort_keys=True))
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
