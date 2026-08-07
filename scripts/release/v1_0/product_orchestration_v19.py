#!/usr/bin/env python3
"""Publish Product Orchestration V19 with dynamic x86-64 bootstrap hosts."""

from __future__ import annotations

import argparse
import copy
import hashlib
import importlib.util
import json
import os
from pathlib import Path
import shutil
import struct
import tempfile
from typing import Any


class ValidationFailure(RuntimeError):
    """The V19 successor is partial, stale, or authority-incompatible."""


ROOT = Path(__file__).resolve().parents[3]
V18_MODULE_PATH = ROOT / "scripts/release/v1_0/product_orchestration_v18.py"
V18_POINTER = "docs/contracts/release/v1-authority-manifest.v18.json"
V18_POINTER_SHA256 = (
    "deebb88663381d240e67c1620d63b97110b7eba25d0ea7f26a8cb188b3b4dbf3"
)
NATIVE_AUTHORITY_PATH = "docs/architecture/native_toolchain_capsule_v17.md"
NATIVE_AUTHORITY_SHA256 = (
    "47efc5f506adfac45c022e075e5240a86014beb4d4d16c8062e869fbfa68db9e"
)
CAPABILITY_V1 = "CAP-NATIVE-BOOTSTRAP-HOST-PAIR-V1"
CAPABILITY_V2 = "CAP-NATIVE-BOOTSTRAP-HOST-PAIR-V2"
NATIVE_TASKS = ("V1-000A", "V1-000H", "V1-000B", "V1-000")


def _load_v18_module():
    spec = importlib.util.spec_from_file_location(
        "tetra_product_orchestration_v18", V18_MODULE_PATH
    )
    if spec is None or spec.loader is None:
        raise ValidationFailure("Product Orchestration V18 renderer is unavailable")
    module = importlib.util.module_from_spec(spec)
    spec.loader.exec_module(module)
    return module


_V18 = _load_v18_module()
_V17 = _V18._V17
_PHASE_PROJECTION = _V18._PHASE_PROJECTION

OUTPUT_ORDER = (
    "docs/contracts/release/v1-roadmap-execution-kernel.v22.schema.json",
    "docs/contracts/release/v1-roadmap-task-graph.v19.json",
    "docs/contracts/release/v1-roadmap-task-io.v19.json",
    "docs/contracts/release/v1-external-capabilities.v18.json",
    "docs/contracts/release/v1-roadmap-evidence-contracts.v18.json",
    "docs/contracts/release/v1-roadmap-proof-modules.v19.json",
    "docs/contracts/release/v1-roadmap-proof-cases.v19.json",
    "docs/contracts/release/v1-roadmap-invalidation-dag.v19.json",
    "docs/contracts/release/v1-roadmap-coverage.v19.json",
    "docs/contracts/release/v1-roadmap-authority-registry.v18.json",
    "docs/contracts/release/v1-roadmap-output-content-registry.v18.json",
    "docs/contracts/release/v1-roadmap-local-output-catalog.v18.schema.json",
    "docs/contracts/release/v1-roadmap-local-output-catalog.v18.json",
    "docs/contracts/release/v1-roadmap-json-resolution.v19.schema.json",
    "docs/contracts/release/v1-roadmap-json-resolution.v19.json",
    "docs/contracts/release/v1-roadmap-publication-effects.v18.schema.json",
    "docs/contracts/release/v1-roadmap-publication-effects.v18.json",
    "docs/contracts/release/v1-authority-block-registry.v18.schema.json",
    "docs/contracts/release/v1-authority-block-registry.v18.json",
    "docs/contracts/release/v1-roadmap-schema-store.v17.json",
    "docs/contracts/release/v1-roadmap-generation-closure.v17.json",
    "docs/plans/2026-07-30-tetra-v1-product-orchestration-v19-dependency-dag.md",
    "docs/plans/2026-07-13-tetra-v1-release-state-master-roadmap.md",
    "docs/release/v1_0/technical_decision_ledger.md",
    "docs/contracts/release/v1-authority-manifest.v19.json",
)
ACTIVE_POINTER = OUTPUT_ORDER[-1]
SOURCE_PATHS = (
    V18_POINTER,
    "scripts/release/v1_0/product_orchestration_v18.py",
    "scripts/release/v1_0/product_orchestration_v19.py",
    "scripts/release/v1_0/validate-v1-roadmap-v19.py",
    "scripts/release/v1_0/native_toolchain_v17_dynamic_hosts.py",
    "tools/scriptstest/release_v10/product_orchestration_v19_successor_test.py",
    "tools/scriptstest/release_v10/native_toolchain_v17_dynamic_hosts_test.py",
    "docs/plans/2026-07-30-dynamic-x86-64-bootstrap-hosts-design.md",
    "docs/plans/2026-07-30-dynamic-x86-64-bootstrap-hosts-implementation-plan.md",
    NATIVE_AUTHORITY_PATH,
    "docs/contracts/release/bootstrap-host-observation.v1.schema.json",
    "docs/contracts/release/heterogeneous-bootstrap-host-profile.v2.schema.json",
    "docs/contracts/release/vmm-backend-registry.v1.schema.json",
    "docs/contracts/release/dynamic-bootstrap-host-pair-selection.v1.schema.json",
    "docs/contracts/release/bootstrap-vmm-feasibility.v2.schema.json",
    "docs/release/v1_0/bootstrap-vmm-backend-registry.v1.json",
    "docs/release/v1_0/dynamic-heterogeneous-bootstrap-host-profile.v2.json",
    "internal/strictjson/strictjson.go",
    "internal/strictjson/strictjson_test.go",
    "tools/internal/dynamicbootstrap/contract.go",
    "tools/internal/dynamicbootstrap/contract_test.go",
    "tools/cmd/select-dynamic-bootstrap-host-pair/main.go",
    "tools/cmd/select-dynamic-bootstrap-host-pair/main_test.go",
    "tools/cmd/qualify-heterogeneous-bootstrap-hosts/main.go",
    "tools/cmd/qualify-heterogeneous-bootstrap-hosts/main_test.go",
)
JOURNAL = ".product-orchestration-v19-transaction.json"

_PATH_REPLACEMENTS = {
    _V18.OUTPUT_ORDER[0]: OUTPUT_ORDER[0],
    _V18.OUTPUT_ORDER[1]: OUTPUT_ORDER[1],
    _V18.OUTPUT_ORDER[2]: OUTPUT_ORDER[2],
    _V17.OUTPUT_ORDER[3]: OUTPUT_ORDER[3],
    _V17.OUTPUT_ORDER[4]: OUTPUT_ORDER[4],
    _V17.OUTPUT_ORDER[5]: OUTPUT_ORDER[5],
    _V17.OUTPUT_ORDER[6]: OUTPUT_ORDER[6],
    _V18.OUTPUT_ORDER[3]: OUTPUT_ORDER[7],
    _V17.OUTPUT_ORDER[8]: OUTPUT_ORDER[8],
    _V17.OUTPUT_ORDER[9]: OUTPUT_ORDER[9],
    _V17.OUTPUT_ORDER[10]: OUTPUT_ORDER[10],
    _V17.OUTPUT_ORDER[11]: OUTPUT_ORDER[11],
    _V17.OUTPUT_ORDER[12]: OUTPUT_ORDER[12],
    _V17.OUTPUT_ORDER[13]: OUTPUT_ORDER[13],
    _V17.OUTPUT_ORDER[14]: OUTPUT_ORDER[14],
    _V17.OUTPUT_ORDER[15]: OUTPUT_ORDER[15],
    _V17.OUTPUT_ORDER[16]: OUTPUT_ORDER[16],
    _V17.OUTPUT_ORDER[17]: OUTPUT_ORDER[17],
    _V17.OUTPUT_ORDER[18]: OUTPUT_ORDER[18],
    _V17.OUTPUT_ORDER[19]: OUTPUT_ORDER[19],
    _V17.OUTPUT_ORDER[20]: OUTPUT_ORDER[20],
    _V18.OUTPUT_ORDER[4]: OUTPUT_ORDER[21],
    _V18.ACTIVE_POINTER: ACTIVE_POINTER,
}

_H_IMPLEMENTATION_OUTPUTS = (
    ("docs/contracts/release/deterministic-bootstrap-machine.v1.schema.json", "file"),
    ("docs/contracts/release/bootstrap-host-observation.v1.schema.json", "file"),
    ("docs/contracts/release/heterogeneous-bootstrap-host-profile.v2.schema.json", "file"),
    ("docs/contracts/release/vmm-backend-registry.v1.schema.json", "file"),
    ("docs/contracts/release/dynamic-bootstrap-host-pair-selection.v1.schema.json", "file"),
    ("docs/contracts/release/bootstrap-vmm-feasibility.v2.schema.json", "file"),
    ("docs/release/v1_0/bootstrap-vmm-backend-registry.v1.json", "file"),
    ("docs/release/v1_0/dynamic-heterogeneous-bootstrap-host-profile.v2.json", "file"),
    ("tools/internal/dynamicbootstrap", "directory"),
    ("tools/cmd/select-dynamic-bootstrap-host-pair", "directory"),
    ("tools/cmd/qualify-heterogeneous-bootstrap-hosts", "directory"),
    (
        "tools/native-bootstrap/patches/qemu/"
        "0001-bootstrap-deterministic-machine-v1.patch",
        "file",
    ),
    (
        "tools/native-bootstrap/patches/bochs/"
        "0001-bootstrap-deterministic-machine-v1.patch",
        "file",
    ),
)
_H_EVIDENCE_OUTPUTS = (
    "reports/v1_0/provenance/dynamic-bootstrap-host-pair-selection.v1.json",
    "reports/v1_0/provenance/bootstrap-vmm-cross-transcript.v2.json",
    "reports/v1_0/provenance/bootstrap-vmm-feasibility-host-0-seed-a.json",
    "reports/v1_0/provenance/bootstrap-vmm-feasibility-host-0-seed-b.json",
    "reports/v1_0/provenance/bootstrap-vmm-feasibility-host-1-seed-a.json",
    "reports/v1_0/provenance/bootstrap-vmm-feasibility-host-1-seed-b.json",
    "reports/v1_0/provenance/dynamic-bootstrap-host-pair.v2.json",
)


def _json_bytes(value: Any, *, canonical: bool = False) -> bytes:
    return _V17._json_bytes(value, canonical=canonical)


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
    value = value.replace("product-orchestration-v18", "product-orchestration-v19")
    value = value.replace("product-orchestration-v17", "product-orchestration-v19")
    value = value.replace(CAPABILITY_V1, CAPABILITY_V2)
    value = value.replace(
        "docs/architecture/native_toolchain_capsule_v16.md",
        NATIVE_AUTHORITY_PATH,
    )
    for stale, replacement in (
        ("intel-qemu", "HOST_0"),
        ("amd-bochs", "HOST_1"),
        ("Intel N100", "physical x86-64 HOST_0"),
        ("AMD Zen-4", "physical x86-64 HOST_1"),
        ("AMD Zen 4", "physical x86-64 HOST_1"),
        ("AMD-Zen-4", "physical x86-64 HOST_1"),
        ("Intel/AMD", "HOST_0/HOST_1"),
    ):
        value = value.replace(stale, replacement)
    return value


def _owned_path(
    task_id: str,
    locator: str,
    *,
    kind: str = "file",
    phase: str = "implementation",
) -> dict[str, Any]:
    row = _V17._native_base()._owned_path(task_id, locator, kind=kind)
    row["availability_phase"] = phase
    row["consumption_phase"] = phase
    return row


def _external_path() -> dict[str, Any]:
    return {
        "locator": CAPABILITY_V2,
        "kind": "external",
        "role": "external",
        "scope": "exact",
        "access": "read",
        "producer": CAPABILITY_V2,
        "baseline_producer": CAPABILITY_V2,
        "output_owner": None,
        "producer_closure": [CAPABILITY_V2],
        "baseline_state": "capability_registry",
        "digest_rule": "capability-receipt-sha256",
        "availability_phase": "implementation",
        "consumption_phase": "evidence",
    }


def _command(
    command_id: str,
    argv: list[str],
    *,
    phase: str,
    environment_refs: list[str],
    capability: bool,
    timeout: int = 3600,
) -> dict[str, Any]:
    return {
        "id": command_id,
        "class": "tdd",
        "argv": argv,
        "cwd_ref": "task_worktree",
        "environment": {},
        "environment_refs": environment_refs,
        "required_capability_ids": [CAPABILITY_V2] if capability else [],
        "execution_phase": phase,
        "expected_exit": [0],
        "timeout_seconds": timeout,
        "shell": False,
    }


def _repair_host_task_graph(graph: dict[str, Any]) -> None:
    rows = {row["id"]: row for row in graph["tasks"]}
    host = rows["V1-000H"]
    build = rows["V1-000B"]
    for row in (host, build):
        row["external_requirements"] = [CAPABILITY_V2]
        row["evidence_external_requirements"] = [CAPABILITY_V2]
        if "TD-010F-A8-PRODUCT-CAPSULE-V17" not in row["decisions"]:
            row["decisions"].append("TD-010F-A8-PRODUCT-CAPSULE-V17")

    host["title"] = "Qualify dynamic physical x86-64 bootstrap hosts"
    host["authored_task_detail"].update({
        "files": [
            f"E:{NATIVE_AUTHORITY_PATH}",
            "G:docs/release/v1_0/native-bootstrap-source-lock.v2.json",
            "G:reports/v1_0/provenance/native-bootstrap-source-cas-root.json",
            *[f"N:{path}" for path, _ in _H_IMPLEMENTATION_OUTPUTS],
            *[f"G:{path}" for path in _H_EVIDENCE_OUTPUTS],
            f"X:{CAPABILITY_V2}",
        ],
        "implement": [
            "Verify all hard predecessors and recompute every declared input and decision digest.",
            "Validate exactly two independently leased physical x86-64 host observations; CPU vendor, family and model are recorded but never whitelisted. Require long mode, SSE2, no hypervisor bit, TPM 2.0 measured boot, IOMMU, at least 16 GiB RAM, disjoint machine, TPM, lease, kernel, harness, storage and backing-root ancestry.",
            "Select HOST_0 and HOST_1 by ascending observation SHA-256 and bind distinct append-only-registry backends by stable ordinal. Run both seeds on each slot with one vCPU, jobs=1, 8 GiB guest RAM, a 64 GiB output cap, at most 2^44 instructions, at least 4,525,000 instructions/s and at most 45 days per cell.",
            "Forbid cross-cell cache or output transfer, cross-decode both backend transcripts independently, compare raw trees, and destroy every output and cache before sealing evidence.",
            "Run the focused and integration checks, preserve raw results, commit by Lore protocol, and seal only a passing clean integration artifact.",
        ],
        "focused": [
            "go test -buildvcs=false ./tools/internal/dynamicbootstrap ./tools/cmd/select-dynamic-bootstrap-host-pair ./tools/cmd/qualify-heterogeneous-bootstrap-hosts -count=1",
            "go run -buildvcs=false ./tools/cmd/select-dynamic-bootstrap-host-pair --host-observation <host-0-observation> --host-observation <host-1-observation> --backend-registry docs/release/v1_0/bootstrap-vmm-backend-registry.v1.json --capability-receipt <capability-receipt> --out <selection>",
            "go run -buildvcs=false ./tools/cmd/qualify-heterogeneous-bootstrap-hosts --selection <selection> --slot HOST_0 --seed a --destroy-output --out <report>",
            "go run -buildvcs=false ./tools/cmd/qualify-heterogeneous-bootstrap-hosts --selection <selection> --slot HOST_0 --seed b --destroy-output --out <report>",
            "go run -buildvcs=false ./tools/cmd/qualify-heterogeneous-bootstrap-hosts --selection <selection> --slot HOST_1 --seed a --destroy-output --out <report>",
            "go run -buildvcs=false ./tools/cmd/qualify-heterogeneous-bootstrap-hosts --selection <selection> --slot HOST_1 --seed b --destroy-output --out <report>",
        ],
        "artifact": _H_EVIDENCE_OUTPUTS[-1],
        "done": (
            "The deterministic selection and all four complete qualification "
            "cells pass every identity, resource, rate, time, destruction and "
            "independent transcript-decoding gate."
        ),
        "forbidden": (
            "Do not admit virtual CPUs, ARM/RISC-V, missing x86-64/SSE2 features, "
            "aliased host identities, unregistered or source-related backends, "
            "cross-cell state, retained output, raised caps, KVM, Firecracker, "
            "host Go, gccgo or binary Go."
        ),
    })
    build_detail = build["authored_task_detail"]
    build_detail["files"] = [
        (
            f"X:{CAPABILITY_V2}"
            if item.startswith("X:CAP-NATIVE-BOOTSTRAP-HOST-PAIR-")
            else item.replace(
                "reports/v1_0/provenance/heterogeneous-bootstrap-host-pair.json",
                _H_EVIDENCE_OUTPUTS[-1],
            )
        )
        for item in build_detail["files"]
    ]
    build_detail["implement"][2] = (
        "Build eight disjoint phase-C trees and eight phase-P product trees "
        "across the freshly leased HOST_0/HOST_1 selection. Revalidate "
        f"{CAPABILITY_V2}, its observation, registry, independence and lease "
        "bindings; never reuse V1-000H compute authority or transfer cache/output "
        "between cells."
    )


def _repair_host_task_io(task_io: dict[str, Any]) -> None:
    rows = {row["task_id"]: row for row in task_io["tasks"]}
    host = rows["V1-000H"]
    build = rows["V1-000B"]
    for row in (host, build):
        row["paths"] = [
            path for path in row["paths"]
            if path.get("kind") != "external"
        ]
        row["paths"].append(_external_path())

    host["paths"] = [
        path for path in host["paths"]
        if path.get("output_owner") != "V1-000H"
    ]
    host["paths"].extend(
        _owned_path("V1-000H", path, kind=kind)
        for path, kind in _H_IMPLEMENTATION_OUTPUTS
    )
    host["paths"].extend(
        _owned_path("V1-000H", path, phase="evidence")
        for path in _H_EVIDENCE_OUTPUTS
    )
    host["paths"].sort(key=lambda row: row["locator"].encode("utf-8"))

    retained = [
        command for command in host["commands"]
        if not command["id"].startswith("V1-000H.tdd.")
    ]
    insertion = next(
        index + 1
        for index, command in enumerate(retained)
        if command["id"] == "V1-000H.implementation_producer.0"
    )
    tdd_commands = [
        _command(
            "V1-000H.tdd.0",
            [
                "go", "test", "-buildvcs=false",
                "./tools/internal/dynamicbootstrap",
                "./tools/cmd/select-dynamic-bootstrap-host-pair",
                "./tools/cmd/qualify-heterogeneous-bootstrap-hosts",
                "-count=1",
            ],
            phase="implementation",
            environment_refs=[],
            capability=False,
        ),
        _command(
            "V1-000H.tdd.1",
            [
                "go", "run", "-buildvcs=false",
                "./tools/cmd/select-dynamic-bootstrap-host-pair",
                "--host-observation", "${TETRA_HOST_OBSERVATION_0}",
                "--host-observation", "${TETRA_HOST_OBSERVATION_1}",
                "--backend-registry",
                "docs/release/v1_0/bootstrap-vmm-backend-registry.v1.json",
                "--capability-receipt", "${TETRA_BOOTSTRAP_HOST_CAPABILITY}",
                "--out", "${TETRA_BOOTSTRAP_HOST_PAIR_SELECTION}",
            ],
            phase="evidence",
            environment_refs=[
                "TETRA_BOOTSTRAP_HOST_CAPABILITY",
                "TETRA_BOOTSTRAP_HOST_PAIR_SELECTION",
                "TETRA_HOST_OBSERVATION_0",
                "TETRA_HOST_OBSERVATION_1",
            ],
            capability=True,
        ),
    ]
    for index, (slot, seed, report) in enumerate((
        ("HOST_0", "a", _H_EVIDENCE_OUTPUTS[2]),
        ("HOST_0", "b", _H_EVIDENCE_OUTPUTS[3]),
        ("HOST_1", "a", _H_EVIDENCE_OUTPUTS[4]),
        ("HOST_1", "b", _H_EVIDENCE_OUTPUTS[5]),
    ), start=2):
        tdd_commands.append(_command(
            f"V1-000H.tdd.{index}",
            [
                "go", "run", "-buildvcs=false",
                "./tools/cmd/qualify-heterogeneous-bootstrap-hosts",
                "--selection", "${TETRA_BOOTSTRAP_HOST_PAIR_SELECTION}",
                "--slot", slot,
                "--seed", seed,
                "--destroy-output",
                "--out", report,
            ],
            phase="evidence",
            environment_refs=["TETRA_BOOTSTRAP_HOST_PAIR_SELECTION"],
            capability=True,
            timeout=45 * 24 * 60 * 60,
        ))
    host["commands"] = [
        *retained[:insertion], *tdd_commands, *retained[insertion:]
    ]

    for command in build["commands"]:
        if command["id"] == "V1-000B.tdd.1":
            command["required_capability_ids"] = [CAPABILITY_V2]

    for name in (
        "TETRA_HOST_OBSERVATION_0",
        "TETRA_HOST_OBSERVATION_1",
        "TETRA_BOOTSTRAP_HOST_CAPABILITY",
        "TETRA_BOOTSTRAP_HOST_PAIR_SELECTION",
    ):
        task_io["environment_bindings"][name] = {
            "type": "absolute-path",
            "source": "typed-task-parameter",
            "required": True,
            "empty_allowed": False,
        }
    task_io["environment_bindings"] = dict(sorted(
        task_io["environment_bindings"].items(),
        key=lambda item: item[0].encode("utf-8"),
    ))
    task_io["network_destination_sets"].pop(
        "native-bootstrap-host-pair-v1", None
    )
    task_io["network_destination_sets"][
        "dynamic-x86_64-bootstrap-host-pair-v2"
    ] = [{
        "transport": "external-lease",
        "authority": CAPABILITY_V2,
        "resource": (
            "two-physical-x86-64-host-observations-and-two-distinct-"
            "append-only-registry-backends-only"
        ),
    }]

    command_by_output = {
        path: "V1-000H.implementation_producer.0"
        for path, _ in _H_IMPLEMENTATION_OUTPUTS
    }
    command_by_output.update({
        _H_EVIDENCE_OUTPUTS[0]: "V1-000H.tdd.1",
        _H_EVIDENCE_OUTPUTS[1]: "V1-000H.producer.0",
        _H_EVIDENCE_OUTPUTS[2]: "V1-000H.tdd.2",
        _H_EVIDENCE_OUTPUTS[3]: "V1-000H.tdd.3",
        _H_EVIDENCE_OUTPUTS[4]: "V1-000H.tdd.4",
        _H_EVIDENCE_OUTPUTS[5]: "V1-000H.tdd.5",
        _H_EVIDENCE_OUTPUTS[6]: "V1-000H.producer.0",
    })
    host["command_output_edges"] = [{
        "locator": locator,
        "producer_command_id": command,
        "transform_index": 0,
        "publication_boundary": "PRIVATE_STAGE_BEFORE_INTEGRATION",
    } for locator, command in sorted(
        command_by_output.items(), key=lambda item: item[0].encode("utf-8")
    )]
    for row in (host, build):
        outputs = sorted(
            path["locator"] for path in row["paths"]
            if (
                path.get("output_owner") == row["task_id"]
                and path.get("kind") != "external"
            )
        )
        row["declared_output_locators"] = outputs
        row["generated_outputs"] = list(outputs)


def _repair_capability_registry(capabilities: dict[str, Any]) -> None:
    old = next(
        row for row in capabilities["capabilities"]
        if row["capability_id"] == CAPABILITY_V2
    )
    old.update({
        "capability_id": CAPABILITY_V2,
        "kind": "dynamic-physical-x86_64-measured-host-pair",
        "probe_task": "V1-000H",
        "consumers": ["V1-000B", "V1-000H"],
        "profile_input": (
            "TD-010F-A8-PRODUCT-CAPSULE-V17 dynamic physical x86-64 "
            "host-pair profile"
        ),
        "profile_producer": "external measured-host lease authority",
        "dispatch_requirement": (
            "exactly two independently leased physical x86-64 hosts satisfying "
            "TPM 2.0, measured boot, IOMMU, RAM and isolation gates; vendor, "
            "family and model are unrestricted; machine, TPM, lease, kernel, "
            "harness, storage, backing roots and backend source roots are disjoint"
        ),
        "lease_mode": "two_disjoint_exclusive_physical_host_leases",
        "receipt_binding": [
            "host_0_observation_sha256",
            "host_1_observation_sha256",
            "host_0_tpm_quote_sha256",
            "host_1_tpm_quote_sha256",
            "host_0_backing_root_id",
            "host_1_backing_root_id",
            "backend_registry_sha256",
            "independence_proof_sha256",
            "lease_pair_sha256",
        ],
        "network_destination_set": "dynamic-x86_64-bootstrap-host-pair-v2",
        "freshness": (
            "one closed four-cell qualification campaign; observations, "
            "selection and both leases remain valid through destruction"
        ),
        "invalidation": [
            "lease-expiry",
            "host-observation-or-TPM-change",
            "backend-registry-or-source-root-change",
            "kernel-or-harness-ancestry-alias",
            "storage-or-backing-root-alias",
            "observation-slot-or-seed-cell-substitution",
        ],
        "failure_codes": [
            "CAPABILITY_ABSENT",
            "CAPABILITY_EXPIRED",
            "CAPABILITY_PROFILE_MISMATCH",
            "BOOTSTRAP_HOST_OBSERVATION_INVALID",
            "BOOTSTRAP_HOST_PAIR_ALIAS",
            "BOOTSTRAP_BACKEND_REGISTRY_MISMATCH",
        ],
        "command_bindings": [
            {
                "task_id": "V1-000H",
                "phase": "evidence",
                "command_id": f"V1-000H.tdd.{index}",
            }
            for index in range(1, 6)
        ] + [{
            "task_id": "V1-000B",
            "phase": "evidence",
            "command_id": "V1-000B.tdd.1",
        }],
    })
    capabilities["capability_count"] = len(capabilities["capabilities"])


def _framed_digest(domain: bytes, value: Any) -> str:
    encoded = _canonical_bytes(value)
    return hashlib.sha256(
        domain + struct.pack(">Q", len(encoded)) + encoded
    ).hexdigest()


def _task_digest(domain: bytes, task_id: str, value: Any) -> str:
    task = task_id.encode("utf-8")
    encoded = _canonical_bytes(value)
    return hashlib.sha256(
        domain
        + struct.pack(">I", len(task))
        + task
        + struct.pack(">Q", len(encoded))
        + encoded
    ).hexdigest()


def _case_manifest_digest(manifest: dict[str, Any]) -> str:
    return _task_digest(
        b"tetra.v1.roadmap.task-proof-case-manifest.v1\0",
        manifest["task_id"],
        {
            "task_id": manifest["task_id"],
            "task_semantic_sha256": manifest["task_semantic_sha256"],
            "cases": manifest["cases"],
        },
    )


def _register_dynamic_mutation_operators(proof_modules: dict[str, Any]) -> str:
    operators = proof_modules["proof_profile"]["mutation_operators"]
    known = {row["mutation_operator_id"] for row in operators}
    definitions = {
        "OBSERVATION_SWAP": [{
            "name": "slot_pair",
            "value_type": "STRING",
            "required": True,
            "maximum_items": 0,
            "maximum_utf8_bytes": 4096,
        }],
        "LEASE_SUBSTITUTE": [{
            "name": "replacement_sha256",
            "value_type": "SHA256",
            "required": True,
            "maximum_items": 0,
            "maximum_utf8_bytes": 4096,
        }],
        "BACKEND_SUBSTITUTE": [{
            "name": "replacement_sha256",
            "value_type": "SHA256",
            "required": True,
            "maximum_items": 0,
            "maximum_utf8_bytes": 4096,
        }],
    }
    for operator_id, parameter_fields in definitions.items():
        if operator_id in known:
            continue
        operators.append({
            "mutation_operator_id": operator_id,
            "target_kind_ids": [
                "CAPABILITY_RECEIPT",
                "COMMAND_RESULT",
                "GRAPH_ROW",
                "LOCATOR",
                "PREDECESSOR",
                "ROLE_BINDING",
                "SEMANTIC_AXIS",
                "STATE",
            ],
            "parameter_fields": parameter_fields,
            "maximum_steps": 64,
            "maximum_mutated_bytes_u64": "4096",
            "failure_atomicity": "PRIVATE_STAGE_CREATE_ONLY",
        })
    operators.sort(key=lambda row: row["mutation_operator_id"].encode("utf-8"))
    profile = proof_modules["proof_profile"]
    projected = copy.deepcopy(profile)
    projected.pop("proof_profile_sha256", None)
    digest = _framed_digest(
        b"tetra.v1.roadmap.proof-profile.v1\0", projected
    )
    profile["proof_profile_sha256"] = digest
    return digest


def _repair_native_proofs(generation: dict[str, Any]) -> None:
    task_io = generation["task_io"]
    proof_modules = generation["proof_modules"]
    evidence = generation["evidence"]
    proof_cases = generation["proof_cases"]
    profile_digest = _register_dynamic_mutation_operators(proof_modules)
    io_rows = {row["task_id"]: row for row in task_io["tasks"]}
    module_rows = {
        row["task_id"]: row for row in proof_modules["proof_contracts"]
    }
    evidence_rows = {
        row["task_id"]: row for row in evidence["contracts"]
    }
    case_rows = {
        row["task_id"]: row
        for row in proof_cases["task_case_manifests"]
    }
    selector_sha = hashlib.sha256(CAPABILITY_V2.encode("utf-8")).hexdigest()

    for task_id in NATIVE_TASKS:
        io_row = io_rows[task_id]
        locators = sorted(
            path["locator"] for path in io_row["paths"]
            if (
                path.get("output_owner") == task_id
                and path.get("kind") != "external"
            )
        )
        edge_commands = {
            edge["locator"]: edge["producer_command_id"]
            for edge in io_row["command_output_edges"]
        }
        proof = module_rows[task_id]
        old_output = next(
            row for row in proof["done_claims"]
            if row["claim_kind"] == "DECLARED_OUTPUT"
        )
        old_aggregate = next(
            row for row in proof["done_claims"]
            if row["claim_kind"] == "TASK_AGGREGATE"
        )
        claims = []
        for locator in locators:
            claim = copy.deepcopy(old_output)
            claim_id = (
                f"TASK.{task_id}.OUTPUT."
                f"{hashlib.sha256(locator.encode('utf-8')).hexdigest()}"
            )
            producer = edge_commands.get(
                locator, f"{task_id}.implementation_producer.0"
            )
            claim.update({
                "claim_id": claim_id,
                "summary": (
                    f"Exact declared output {locator} is valid and producer-bound."
                ),
                "producer_command_ids": [producer],
                "input_locator_ids": [
                    NATIVE_AUTHORITY_PATH,
                    OUTPUT_ORDER[1],
                    OUTPUT_ORDER[2],
                    OUTPUT_ORDER[4],
                    OUTPUT_ORDER[5],
                    OUTPUT_ORDER[6],
                    "tools/roadmapexec/mutation-corpus",
                ],
                "output_locator_ids": [locator],
            })
            claim["provenance_text_sha256"] = hashlib.sha256(
                claim["summary"].encode("utf-8")
            ).hexdigest()
            parameters = claim["predicate_parameters"]
            parameters["locator"] = locator
            parameters["producer_command_id"] = producer
            parameters["schema_document_locator"] = (
                locator if locator.endswith(".schema.json") else "NONE"
            )
            parameters["schema_fragment"] = (
                "#" if locator.endswith(".schema.json") else "NONE"
            )
            claims.append(claim)
        aggregate = copy.deepcopy(old_aggregate)
        aggregate["output_locator_ids"] = locators
        aggregate["input_locator_ids"] = [
            NATIVE_AUTHORITY_PATH, OUTPUT_ORDER[1], OUTPUT_ORDER[2],
        ]
        aggregate["predicate_parameters"]["required_claim_ids"] = sorted(
            claim["claim_id"] for claim in claims
        )
        aggregate["summary"] = (
            "All Native Toolchain V17 task-owned outputs are producer-bound and "
            "independent evidence requirements remain fail-closed."
        )
        aggregate["provenance_text_sha256"] = hashlib.sha256(
            aggregate["summary"].encode("utf-8")
        ).hexdigest()
        proof["done_claims"] = [*claims, aggregate]
        semantic = {
            "task_id": task_id,
            "locators": locators,
            "capability": (
                CAPABILITY_V2
                if task_id in {"V1-000H", "V1-000B"}
                else None
            ),
        }
        proof["task_semantic_sha256"] = hashlib.sha256(
            _canonical_bytes(semantic)
        ).hexdigest()

        contract = evidence_rows[task_id]
        contract["claim_ids"] = [
            *(claim["claim_id"] for claim in claims),
            f"TASK.{task_id}.DONE",
        ]
        contract["generated_outputs"] = locators
        template = contract["task_specific_requirements"][0]
        requirements = []
        for index, (locator, claim) in enumerate(
            zip(locators, claims, strict=True)
        ):
            requirement = copy.deepcopy(template)
            requirement["id"] = f"{task_id}.claim-validator.{index}"
            requirement["claim_id"] = claim["claim_id"]
            requirement["claim_contract_sha256"] = hashlib.sha256(
                _canonical_bytes(claim)
            ).hexdigest()
            validator = requirement["artifact_validators"][0]
            validator["locator"] = locator
            validator["content_contract_kind"] = (
                "JSON"
                if locator.endswith(".json") or locator.endswith(".schema.json")
                else "BYTES"
            )
            requirements.append(requirement)
        contract["task_specific_requirements"] = requirements

        manifest = case_rows[task_id]
        for case in manifest["cases"]:
            case["evidence_output_locator_ids"] = locators
        manifest["task_semantic_sha256"] = proof["task_semantic_sha256"]

    for task_id in ("V1-000H", "V1-000B"):
        proof = module_rows[task_id]
        family = next(
            row for row in proof["universal_case_families"]
            if row["family_id"] == "U09-EXTERNAL-CAPABILITY"
        )
        family["selector_ids"] = [CAPABILITY_V2]
        base = family["operator_bindings"][0]
        additions = (
            (
                "OBSERVATION_SWAP",
                {"slot_pair": "HOST_0,HOST_1"},
            ),
            (
                "LEASE_SUBSTITUTE",
                {"replacement_sha256": "1" * 64},
            ),
            (
                "BACKEND_SUBSTITUTE",
                {"replacement_sha256": "2" * 64},
            ),
        )
        known = {
            row["mutation_operator_id"] for row in family["operator_bindings"]
        }
        for operator_id, parameters in additions:
            if operator_id in known:
                continue
            row = copy.deepcopy(base)
            row["mutation_operator_id"] = operator_id
            row["mutation_parameters"] = parameters
            family["operator_bindings"].append(row)
        family["expected_expanded_case_count"] = len(
            family["operator_bindings"]
        )
        family["case_id_rule"] = (
            f"{task_id}.<family-id>.<index6>.<full-selector-sha256>"
        )

        manifest = case_rows[task_id]
        template = next(
            row for row in manifest["cases"]
            if row["source_id"] == "U09-EXTERNAL-CAPABILITY"
        )
        retained_cases = [
            row for row in manifest["cases"]
            if row["source_id"] != "U09-EXTERNAL-CAPABILITY"
        ]
        capability_cases = []
        for index, binding in enumerate(
            family["operator_bindings"], start=1
        ):
            case = copy.deepcopy(template)
            case.update({
                "case_id": (
                    f"{task_id}.U09-EXTERNAL-CAPABILITY."
                    f"{index:06d}.{selector_sha}"
                ),
                "selector_id": CAPABILITY_V2,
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
            })
            capability_cases.append(case)
        manifest["cases"] = sorted(
            [*retained_cases, *capability_cases],
            key=lambda row: row["case_id"].encode("utf-8"),
        )

    proof_cases["expanded_case_count"] = 0
    for manifest in proof_cases["task_case_manifests"]:
        manifest["expanded_case_count"] = len(manifest["cases"])
        manifest["expanded_case_manifest_sha256"] = _case_manifest_digest(
            manifest
        )
        proof_cases["expanded_case_count"] += len(manifest["cases"])
        proof = module_rows[manifest["task_id"]]
        proof["task_semantic_sha256"] = manifest["task_semantic_sha256"]
        proof["expanded_case_count"] = len(manifest["cases"])
        proof["expanded_case_manifest_sha256"] = manifest[
            "expanded_case_manifest_sha256"
        ]

    for proof in proof_modules["proof_contracts"]:
        proof["proof_profile_sha256"] = profile_digest
        projected = copy.deepcopy(proof)
        projected.pop("proof_contract_sha256", None)
        proof["proof_contract_sha256"] = _task_digest(
            b"tetra.v1.roadmap.task-proof-contract.v1\0",
            proof["task_id"],
            projected,
        )


def _repair_local_output_catalog(generation: dict[str, Any]) -> None:
    task_io = generation["task_io"]
    task_order = {
        task_id: index
        for index, task_id in enumerate([
            *(row["task_id"] for row in task_io["bootstrap_tasks"]),
            *(row["task_id"] for row in task_io["tasks"]),
        ])
    }
    rows = []
    for task in [*task_io["bootstrap_tasks"], *task_io["tasks"]]:
        for path in task["paths"]:
            if (
                path.get("output_owner") != task["task_id"]
                or path.get("kind") == "external"
            ):
                continue
            rows.append({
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
            })
    rows.sort(key=lambda row: (
        task_order[row["task_id"]],
        row["locator"].encode("utf-8"),
    ))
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
    generation["local_output_catalog"].update({
        "rows": rows,
        "local_output_count": len(rows),
        "contract_kind_counts": counts,
        "local_output_topology_sha256": hashlib.sha256(preimage).hexdigest(),
        "generation": "product-orchestration-v19",
    })


def _build_generation(root: Path) -> dict[str, Any]:
    generation = _replace(_V18.load_generation(root))
    generation["generation"] = "product-orchestration-v19"
    generation["native_authority"] = {
        "decision_id": "TD-010F-A8-PRODUCT-CAPSULE-V17",
        "path": NATIVE_AUTHORITY_PATH,
        "sha256": NATIVE_AUTHORITY_SHA256,
        "integration_state": "ACTIVE_DYNAMIC_X86_64_HOST_PAIR",
    }
    graph = generation["task_graph"]
    task_io = generation["task_io"]
    graph.update({
        "schema": "tetra.v1.roadmap.task-graph.v19",
        "generation": "product-orchestration-v19",
    })
    task_io.update({
        "schema": "tetra.v1.roadmap.task-io.v19",
        "generation": "product-orchestration-v19",
    })
    generation["capabilities"].update({
        "schema": "tetra.v1.external-capabilities.v18",
    })
    generation["evidence"].update({
        "schema": "tetra.v1.roadmap.evidence-contracts.v18",
    })
    generation["proof_modules"].update({
        "schema": "tetra.v1.roadmap.proof-registry.v19",
    })
    generation["proof_cases"].update({
        "schema": "tetra.v1.roadmap.proof-case-manifest.v19",
    })
    generation["coverage"].update({
        "schema": "tetra.v1.roadmap.coverage.v19",
    })
    generation["local_output_catalog"].update({
        "schema": "tetra.v1.roadmap.local-output-contract-catalog.v18",
    })
    _repair_host_task_graph(graph)
    _repair_host_task_io(task_io)
    _repair_capability_registry(generation["capabilities"])
    _repair_native_proofs(generation)
    _repair_local_output_catalog(generation)
    nodes, edges, order = _PHASE_PROJECTION(graph)
    generation["invalidation"] = {
        "schema": "tetra.v1.invalidation-graph.v21",
        "generation": "product-orchestration-v19",
        "phase_nodes": nodes,
        "phase_edges": edges,
        "phase_topological_order": order,
        "phase_node_count": len(nodes),
        "phase_edge_count": len(edges),
        "phase_cycle_count": 0,
    }
    return generation


def load_generation(root: Path) -> dict[str, Any]:
    manifest = _load(root, ACTIVE_POINTER)
    return {
        "generation": manifest["generation"],
        "task_graph": _load(root, OUTPUT_ORDER[1]),
        "task_io": _load(root, OUTPUT_ORDER[2]),
        "capabilities": _load(root, OUTPUT_ORDER[3]),
        "evidence": _load(root, OUTPUT_ORDER[4]),
        "proof_modules": _load(root, OUTPUT_ORDER[5]),
        "proof_cases": _load(root, OUTPUT_ORDER[6]),
        "invalidation": _load(root, OUTPUT_ORDER[7]),
        "coverage": _load(root, OUTPUT_ORDER[8]),
        "local_output_catalog": _load(root, OUTPUT_ORDER[12]),
        "native_authority": manifest["native_authority"],
        "transition_policy": manifest["transition_policy"],
        "promotion_policy": manifest["promotion_policy"],
    }


def validate_generation(root: Path, generation: dict[str, Any]) -> None:
    if hashlib.sha256((root / V18_POINTER).read_bytes()).hexdigest() != (
        V18_POINTER_SHA256
    ):
        raise ValidationFailure("immutable Product V18 predecessor drift")
    if hashlib.sha256((root / NATIVE_AUTHORITY_PATH).read_bytes()).hexdigest() != (
        NATIVE_AUTHORITY_SHA256
    ):
        raise ValidationFailure("Native Toolchain V17 authority digest drift")
    _V18.validate_generation(root, _V18.load_generation(root))
    if generation.get("generation") != "product-orchestration-v19":
        raise ValidationFailure("V19 generation identity mismatch")
    if generation.get("native_authority") != {
        "decision_id": "TD-010F-A8-PRODUCT-CAPSULE-V17",
        "path": NATIVE_AUTHORITY_PATH,
        "sha256": NATIVE_AUTHORITY_SHA256,
        "integration_state": "ACTIVE_DYNAMIC_X86_64_HOST_PAIR",
    }:
        raise ValidationFailure("Native Toolchain V17 authority binding mismatch")
    graph = generation["task_graph"]
    task_io = generation["task_io"]
    if graph.get("schema") != "tetra.v1.roadmap.task-graph.v19":
        raise ValidationFailure("V19 task graph schema mismatch")
    if task_io.get("schema") != "tetra.v1.roadmap.task-io.v19":
        raise ValidationFailure("V19 task I/O schema mismatch")
    if len(graph.get("tasks", [])) != 140 or len(
        graph.get("bootstrap_tasks", [])
    ) != 6:
        raise ValidationFailure("public task identity cardinality drift")
    if {row["id"] for row in graph["tasks"]} != {
        row["task_id"] for row in task_io["tasks"]
    }:
        raise ValidationFailure("task graph/task I/O identity mismatch")

    capabilities = {
        row["capability_id"]: row
        for row in generation["capabilities"]["capabilities"]
    }
    if CAPABILITY_V1 in capabilities or CAPABILITY_V2 not in capabilities:
        raise ValidationFailure("active host capability was not replaced by V2")
    expected_bindings = [
        "host_0_observation_sha256",
        "host_1_observation_sha256",
        "host_0_tpm_quote_sha256",
        "host_1_tpm_quote_sha256",
        "host_0_backing_root_id",
        "host_1_backing_root_id",
        "backend_registry_sha256",
        "independence_proof_sha256",
        "lease_pair_sha256",
    ]
    if capabilities[CAPABILITY_V2]["receipt_binding"] != expected_bindings:
        raise ValidationFailure("V2 capability binding is not generic and complete")

    graph_rows = {row["id"]: row for row in graph["tasks"]}
    io_rows = {row["task_id"]: row for row in task_io["tasks"]}
    for task_id in ("V1-000H", "V1-000B"):
        if graph_rows[task_id]["evidence_external_requirements"] != [
            CAPABILITY_V2
        ]:
            raise ValidationFailure(f"{task_id} graph capability mismatch")
        external = [
            row for row in io_rows[task_id]["paths"]
            if row["kind"] == "external"
        ]
        if external != [_external_path()]:
            raise ValidationFailure(f"{task_id} task-I/O capability mismatch")
    host_commands = {
        row["id"]: row for row in io_rows["V1-000H"]["commands"]
    }
    if set(
        row_id for row_id in host_commands
        if row_id.startswith("V1-000H.tdd.")
    ) != {f"V1-000H.tdd.{index}" for index in range(6)}:
        raise ValidationFailure("V1-000H dynamic command matrix is incomplete")
    if host_commands["V1-000H.tdd.1"]["argv"].count(
        "--host-observation"
    ) != 2:
        raise ValidationFailure("selector must receive exactly two observations")
    slot_seed = set()
    for index in range(2, 6):
        argv = host_commands[f"V1-000H.tdd.{index}"]["argv"]
        slot_seed.add((
            argv[argv.index("--slot") + 1],
            argv[argv.index("--seed") + 1],
        ))
    if slot_seed != {
        ("HOST_0", "a"), ("HOST_0", "b"),
        ("HOST_1", "a"), ("HOST_1", "b"),
    }:
        raise ValidationFailure("qualification slot/seed matrix mismatch")
    active_host_contract = json.dumps({
        "graph": [graph_rows["V1-000H"], graph_rows["V1-000B"]],
        "io": [io_rows["V1-000H"], io_rows["V1-000B"]],
    }, ensure_ascii=False, sort_keys=True)
    for stale in (
        CAPABILITY_V1, "intel-qemu", "amd-bochs", "Intel N100", "AMD Zen",
    ):
        if stale in active_host_contract:
            raise ValidationFailure(f"stale static host alias in V19: {stale}")

    nodes, edges, order = _PHASE_PROJECTION(graph)
    if len(nodes) != 286 or len(order) != 286:
        raise ValidationFailure("phase projection cardinality drift or cycle")
    positions = {node: index for index, node in enumerate(order)}
    if any(
        positions[edge["source"]] >= positions[edge["target"]]
        for edge in edges
    ):
        raise ValidationFailure("phase projection forward contradiction")
    invalidation = generation["invalidation"]
    if (
        invalidation.get("phase_nodes") != nodes
        or invalidation.get("phase_edges") != edges
        or invalidation.get("phase_topological_order") != order
        or invalidation.get("phase_cycle_count") != 0
    ):
        raise ValidationFailure("V19 invalidation projection mismatch")

    owned_pairs = {
        (task["task_id"], path["locator"])
        for task in [*task_io["bootstrap_tasks"], *task_io["tasks"]]
        for path in task["paths"]
        if (
            path.get("output_owner") == task["task_id"]
            and path.get("kind") != "external"
        )
    }
    catalog_pairs = {
        (row["task_id"], row["locator"])
        for row in generation["local_output_catalog"]["rows"]
    }
    if owned_pairs != catalog_pairs:
        raise ValidationFailure("V19 local output ownership closure mismatch")

    modules = {
        row["task_id"]: row
        for row in generation["proof_modules"]["proof_contracts"]
    }
    cases = {
        row["task_id"]: row
        for row in generation["proof_cases"]["task_case_manifests"]
    }
    registered = {
        row["mutation_operator_id"]
        for row in generation["proof_modules"]["proof_profile"][
            "mutation_operators"
        ]
    }
    for required in (
        "OBSERVATION_SWAP", "LEASE_SUBSTITUTE", "BACKEND_SUBSTITUTE",
    ):
        if required not in registered:
            raise ValidationFailure(f"V19 mutation operator absent: {required}")
    for task_id in ("V1-000H", "V1-000B"):
        family = next(
            row for row in modules[task_id]["universal_case_families"]
            if row["family_id"] == "U09-EXTERNAL-CAPABILITY"
        )
        if family["selector_ids"] != [CAPABILITY_V2]:
            raise ValidationFailure(f"{task_id} proof selector is stale")
        capability_cases = [
            row for row in cases[task_id]["cases"]
            if row["source_id"] == "U09-EXTERNAL-CAPABILITY"
        ]
        if (
            len(capability_cases) != len(family["operator_bindings"])
            or any(row["selector_id"] != CAPABILITY_V2 for row in capability_cases)
        ):
            raise ValidationFailure(f"{task_id} capability cases are incomplete")
        locators = sorted(
            path["locator"] for path in io_rows[task_id]["paths"]
            if path.get("output_owner") == task_id
        )
        if any(
            row["evidence_output_locator_ids"] != locators
            for row in cases[task_id]["cases"]
        ):
            raise ValidationFailure(f"{task_id} proof output closure mismatch")
    profile = generation["proof_modules"]["proof_profile"]
    projected_profile = copy.deepcopy(profile)
    profile_digest = projected_profile.pop("proof_profile_sha256")
    if profile_digest != _framed_digest(
        b"tetra.v1.roadmap.proof-profile.v1\0", projected_profile
    ):
        raise ValidationFailure("V19 proof profile digest mismatch")
    for task_id, proof in modules.items():
        manifest = cases[task_id]
        manifest_digest = _case_manifest_digest(manifest)
        if (
            manifest["expanded_case_manifest_sha256"] != manifest_digest
            or proof["expanded_case_manifest_sha256"] != manifest_digest
        ):
            raise ValidationFailure(
                f"{task_id} proof case-manifest digest mismatch"
            )
        projected_proof = copy.deepcopy(proof)
        contract_digest = projected_proof.pop("proof_contract_sha256")
        if contract_digest != _task_digest(
            b"tetra.v1.roadmap.task-proof-contract.v1\0",
            task_id,
            projected_proof,
        ):
            raise ValidationFailure(f"{task_id} proof contract digest mismatch")


def readiness_report(root: Path, generation: dict[str, Any]) -> dict[str, Any]:
    required_live_outputs = [
        root / _H_EVIDENCE_OUTPUTS[0],
        root / _H_EVIDENCE_OUTPUTS[-1],
        root / "reports/v1_0/provenance/native-toolchain-v16/qualification.v2.json",
    ]
    live_outputs = [path for path in required_live_outputs if path.is_file()]
    ready = 0
    if live_outputs:
        raise ValidationFailure(
            "unvalidated live Native receipts exist outside V19 readiness input"
        )
    return {
        "ready_phase_count": ready,
        "waiting_external_capabilities": [
            "CAP-NATIVE-SOURCE-CAPTURE-V1",
            CAPABILITY_V2,
        ],
        "stale_native_receipts_reused": False,
    }


def _schema(schema_id: str, schema_const: str) -> dict[str, Any]:
    return _V17._schema(schema_id, schema_const)


def _appendix() -> str:
    return (
        "# Tetra v1 Product Orchestration V19 dependency projection\n\n"
        "V19 preserves immutable Product V18 and Native V16 bytes, binds Native "
        "Toolchain V17, and replaces the active static Intel/AMD host capability "
        "with a deterministic two-host physical x86-64 selection. CPU vendor, "
        "family and model are unrestricted; independence, TPM, IOMMU, RAM, "
        "isolation, backend-source, rate, resource and destruction gates remain "
        "fail-closed. No live lease, observation, qualification, source-capture, "
        "review or publication evidence is fabricated; the roadmap remains "
        "waiting on genuine external capabilities.\n"
    )


def _render_outputs(root: Path) -> dict[str, bytes]:
    generation = _build_generation(root)
    validate_generation(root, generation)
    values: dict[str, bytes] = {}
    kernel = _replace(_load(root, _V18.OUTPUT_ORDER[0]))
    kernel.update({
        "$id": "https://tetra.invalid/schema/v1/roadmap-execution-kernel.v22",
        "title": "Tetra v1 Product Orchestration execution kernel v22",
        "schema": "tetra.v1.roadmap.execution-kernel.v22",
    })
    values[OUTPUT_ORDER[0]] = _json_bytes(kernel)
    mapping = {
        1: "task_graph",
        2: "task_io",
        3: "capabilities",
        4: "evidence",
        5: "proof_modules",
        6: "proof_cases",
        7: "invalidation",
        8: "coverage",
        12: "local_output_catalog",
    }
    for index, key in mapping.items():
        values[OUTPUT_ORDER[index]] = _json_bytes(generation[key])
    values[OUTPUT_ORDER[11]] = _json_bytes(_schema(
        "https://tetra.invalid/schema/v1/roadmap-local-output-catalog.v18",
        "tetra.v1.roadmap.local-output-contract-catalog.v18",
    ))
    json_resolution = _replace(_load(root, _V17.OUTPUT_ORDER[14]))
    json_resolution.update({
        "schema": "tetra.v1.roadmap.json-resolution.v19",
        "generation": "product-orchestration-v19",
        "active_schema_store": OUTPUT_ORDER[19],
    })
    values[OUTPUT_ORDER[13]] = _json_bytes(_schema(
        "https://tetra.invalid/schema/v1/roadmap-json-resolution.v19",
        "tetra.v1.roadmap.json-resolution.v19",
    ))
    values[OUTPUT_ORDER[14]] = _json_bytes(json_resolution)
    publication = _replace(_load(root, _V17.OUTPUT_ORDER[16]))
    publication.update({
        "schema": "tetra.v1.roadmap.publication-effects.v18",
        "generation": "product-orchestration-v19",
    })
    values[OUTPUT_ORDER[15]] = _json_bytes(_schema(
        "https://tetra.invalid/schema/v1/roadmap-publication-effects.v18",
        "tetra.v1.roadmap.publication-effects.v18",
    ))
    values[OUTPUT_ORDER[16]] = _json_bytes(publication)
    values[OUTPUT_ORDER[17]] = _json_bytes(_schema(
        "https://tetra.invalid/schema/v1/authority-block-registry.v18",
        "tetra.v1.authority-block-registry.v18",
    ))
    block = _replace(copy.deepcopy(_load(root, _V17.OUTPUT_ORDER[18])))
    block.update({
        "schema": "tetra.v1.authority-block-registry.v18",
        "registry_version": 18,
        "registry_generation": "18",
        "predecessor": {
            "path": _V17.OUTPUT_ORDER[18],
            "raw_sha256": hashlib.sha256(
                (root / _V17.OUTPUT_ORDER[18]).read_bytes()
            ).hexdigest(),
            "state": "CHAINED_IMMUTABLE",
        },
        "schema_binding": {
            "path": OUTPUT_ORDER[17],
            "raw_sha256": "GENERATION_CLOSURE_BOUND",
        },
    })
    values[OUTPUT_ORDER[18]] = _json_bytes(block, canonical=True)
    values[OUTPUT_ORDER[19]] = _json_bytes({
        "schema": "tetra.v1.roadmap.schema-store.v17",
        "generation": "product-orchestration-v19",
        "schemas": [
            {"path": path}
            for path in OUTPUT_ORDER
            if path.endswith(".schema.json")
        ],
    })
    registry_paths = [*OUTPUT_ORDER, *SOURCE_PATHS]
    values[OUTPUT_ORDER[9]] = _json_bytes({
        "schema": "tetra.v1.roadmap-authority-registry.v20",
        "generation": "product-orchestration-v19",
        "active_pointer": ACTIVE_POINTER,
        "entries": [{
            "path": path,
            "kind": "FILE",
            "authority_class": (
                "GENERATION_POINTER"
                if path == ACTIVE_POINTER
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
        "schema": "tetra.v1.roadmap.output-content-registry.v18",
        "generation": "product-orchestration-v19",
        "rows": output_rows,
        "row_count": len(output_rows),
    })
    values[OUTPUT_ORDER[21]] = _appendix().encode("utf-8")
    values[OUTPUT_ORDER[22]] = (root / OUTPUT_ORDER[22]).read_bytes()
    values[OUTPUT_ORDER[23]] = (root / OUTPUT_ORDER[23]).read_bytes()
    closure_members = [{
        "path": path,
        "bytes_u64": str(len(values[path])),
        "sha256": hashlib.sha256(values[path]).hexdigest(),
    } for path in OUTPUT_ORDER[:20] + OUTPUT_ORDER[21:24]]
    source_rows = [{
        "path": path,
        "bytes_u64": str((root / path).stat().st_size),
        "sha256": hashlib.sha256((root / path).read_bytes()).hexdigest(),
    } for path in SOURCE_PATHS]
    values[OUTPUT_ORDER[20]] = _json_bytes({
        "schema": "tetra.v1.roadmap.generation-closure.v17",
        "generation": "product-orchestration-v19",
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
    digest = hashlib.sha256(
        b"tetra-product-orchestration-v19\0"
        + b"".join(
            bytes.fromhex(row["sha256"])
            for row in [*content_rows, *source_rows]
        )
    ).hexdigest()
    values[ACTIVE_POINTER] = _json_bytes({
        "schema": "tetra.v1.authority-manifest.v22",
        "manifest_version": 19,
        "generation": "product-orchestration-v19",
        "active": True,
        "predecessor": {
            "path": V18_POINTER,
            "sha256": V18_POINTER_SHA256,
            "state": "IMMUTABLE_REPLAY_INPUT",
        },
        "native_authority": generation["native_authority"],
        "content_rows": content_rows,
        "content_row_count": len(content_rows),
        "source_rows": source_rows,
        "source_row_count": len(source_rows),
        "generation_sha256": digest,
        "pointer_publish_policy": "ACTIVE_MANIFEST_REPLACED_LAST",
        "transition_policy": generation["transition_policy"],
        "promotion_policy": generation["promotion_policy"],
    }, canonical=True)
    return {path: values[path] for path in OUTPUT_ORDER}


def _validate_output_bytes(root: Path, outputs: dict[str, bytes]) -> None:
    if tuple(outputs) != OUTPUT_ORDER:
        raise ValidationFailure("partial or reordered V19 generation")
    manifest = json.loads(outputs[ACTIVE_POINTER])
    for path, row in zip(
        OUTPUT_ORDER[:-1], manifest["content_rows"], strict=True
    ):
        if row != {
            "path": path,
            "bytes_u64": str(len(outputs[path])),
            "sha256": hashlib.sha256(outputs[path]).hexdigest(),
        }:
            raise ValidationFailure(f"mixed or stale V19 member: {path}")
    for path, row in zip(SOURCE_PATHS, manifest["source_rows"], strict=True):
        payload = (root / path).read_bytes()
        if row != {
            "path": path,
            "bytes_u64": str(len(payload)),
            "sha256": hashlib.sha256(payload).hexdigest(),
        }:
            raise ValidationFailure(f"V19 renderer source binding drift: {path}")
    if outputs[ACTIVE_POINTER] != _json_bytes(manifest, canonical=True):
        raise ValidationFailure("V19 active manifest is not canonical JSON")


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
            raise ValidationFailure(
                "authoritative V19 successor differs: " + ", ".join(stale)
            )
        generation = load_generation(root)
        validate_generation(root, generation)
        readiness_report(root, generation)
        return {
            "mode": "check",
            "status": "current",
            "output_count": len(outputs),
        }

    journal = root / JOURNAL
    if journal.exists():
        raise ValidationFailure("pending V19 transaction requires manual audit")
    stage = Path(tempfile.mkdtemp(
        prefix=".product-orchestration-v19-stage-", dir=root
    ))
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
                (backups / str(index)).write_bytes(destination.read_bytes())
            destination.parent.mkdir(parents=True, exist_ok=True)
            os.replace(stage / "outputs" / path, destination)
            published.append(path)
        journal.unlink()
        generation = load_generation(root)
        validate_generation(root, generation)
        readiness_report(root, generation)
        return {
            "mode": "write",
            "status": "published",
            "output_count": len(outputs),
            "generation_sha256": json.loads(
                outputs[ACTIVE_POINTER]
            )["generation_sha256"],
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
        description="Product Orchestration V19 dynamic-host renderer"
    )
    modes = parser.add_mutually_exclusive_group()
    modes.add_argument("--check", action="store_true")
    modes.add_argument("--write", action="store_true")
    options = parser.parse_args(arguments)
    try:
        result = run(ROOT, write=options.write)
    except (
        ValidationFailure,
        OSError,
        KeyError,
        TypeError,
        ValueError,
    ) as error:
        print(f"product-orchestration-v19: {error}", file=os.sys.stderr)
        return 1
    print(json.dumps(result, sort_keys=True))
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
