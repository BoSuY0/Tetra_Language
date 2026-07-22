#!/usr/bin/env python3
"""Render and validate the active Product Orchestration successor generation.

The historical roadmap generation is an immutable input.  This module derives a
phase-aware successor, validates the complete staged set, and publishes the
active manifest last.
"""

from __future__ import annotations

import copy
import argparse
import hashlib
import json
import os
from pathlib import Path
import re
import shutil
import struct
import tempfile
from typing import Any


class ValidationFailure(RuntimeError):
    """The successor generation is incomplete or internally inconsistent."""


HISTORICAL_DIGESTS = {
    "docs/contracts/release/v1-roadmap-task-graph.v1.json": "370fe635dd9887ae6d31dc9d8a156f50f3e1e87053e105f770ea5f9e071cbae8",
    "docs/contracts/release/v1-roadmap-task-io.v1.json": "4b7ec5e5d1dcd8136bd3a663bd0108451802be622484edf265aefd21633ba15a",
    "docs/contracts/release/v1-external-capabilities.v1.json": "d4c4da04530cf8bf23cd605d0ea22b4d6abd8899b58502b7d4116edf271c31a8",
    "docs/contracts/release/v1-roadmap-evidence-contracts.v1.json": "87ec592877e0f3cec04ba66676542a059ff730ec39c77ab325beb68f5239b877",
    "docs/contracts/release/v1-roadmap-proof-modules.v1.json": "e5afc4d96a9a21f4e55194e54e7e5ae5e6d757e16dc079d59e5a88ffa1a87d3a",
    "docs/contracts/release/v1-roadmap-proof-cases.v1.json": "04d148cd88656629cbd30616381d7e49903ea6e3215c53f10362efb1e7e0ff84",
    "docs/contracts/release/v1-roadmap-invalidation-dag.v1.json": "e6f7875859f26fc1a62d639f6c5dad7d0705aebe9521a0ae46bbbde60b5ae881",
    "docs/contracts/release/v1-roadmap-coverage.v2.json": "d1b00ec2e931cebcda6f73bbfae5dd93396a11243cf209de30a3af82c812b0a7",
    "docs/contracts/release/v1-authority-manifest.v1.json": "dcd8a7be75ce14e68e7cdd221549eff9700223b7dc61c0274a560476dd08ef0c",
    "docs/contracts/release/v1-authority-block-registry.v1.json": "9eb15407bbe0c70426ea4adcb6943a8a210204f6fa2e7e72115b14540fe07622",
}

OUTPUT_ORDER = (
    "docs/contracts/release/v1-roadmap-execution-kernel.v5.schema.json",
    "docs/contracts/release/v1-roadmap-task-graph.v2.json",
    "docs/contracts/release/v1-roadmap-task-io.v2.json",
    "docs/contracts/release/v1-external-capabilities.v2.json",
    "docs/contracts/release/v1-roadmap-evidence-contracts.v2.json",
    "docs/contracts/release/v1-roadmap-proof-modules.v2.json",
    "docs/contracts/release/v1-roadmap-proof-cases.v2.json",
    "docs/contracts/release/v1-roadmap-invalidation-dag.v2.json",
    "docs/contracts/release/v1-roadmap-coverage.v3.json",
    "docs/contracts/release/v1-roadmap-authority-registry.v2.json",
    "docs/contracts/release/v1-roadmap-output-content-registry.v2.json",
    "docs/contracts/release/v1-roadmap-local-output-catalog.v2.schema.json",
    "docs/contracts/release/v1-roadmap-local-output-catalog.v2.json",
    "docs/contracts/release/v1-roadmap-json-resolution.v3.schema.json",
    "docs/contracts/release/v1-roadmap-json-resolution.v3.json",
    "docs/contracts/release/v1-roadmap-publication-effects.v2.schema.json",
    "docs/contracts/release/v1-roadmap-publication-effects.v2.json",
    "docs/contracts/release/v1-authority-block-registry.v2.schema.json",
    "docs/contracts/release/v1-authority-block-registry.v2.json",
    "docs/contracts/release/v1-roadmap-schema-store.v1.json",
    "docs/contracts/release/v1-roadmap-generation-closure.v1.json",
    "docs/plans/2026-07-22-tetra-v1-product-orchestration-dependency-dag.md",
    "docs/plans/2026-07-13-tetra-v1-release-state-master-roadmap.md",
    "docs/release/v1_0/technical_decision_ledger.md",
    "docs/contracts/release/v1-authority-manifest.v2.json",
)

ACTIVE_POINTER = OUTPUT_ORDER[-1]
SOURCE_PATHS = (
    ".workflow/tetra-v1-roadmap-ultra-rearchitecture/render_roadmap.py",
    ".workflow/tetra-v1-roadmap-ultra-rearchitecture/product_orchestration.py",
    "scripts/release/v1_0/validate-v1-roadmap.py",
    "tools/scriptstest/release_v10/product_orchestration_successor_test.py",
    *HISTORICAL_DIGESTS,
)
JOURNAL = ".workflow/tetra-v1-roadmap-ultra-rearchitecture/.product-orchestration-transaction.v1.json"
MARKER_BEGIN = "<!-- PRODUCT_ORCHESTRATION_V2_BEGIN -->"
MARKER_END = "<!-- PRODUCT_ORCHESTRATION_V2_END -->"
LOCAL_STATES = (
    "PENDING", "LOCAL_READY", "LOCAL_RUNNING", "IMPLEMENTATION_DONE", "FAILED_LOCAL",
)
EVIDENCE_STATES = (
    "EVIDENCE_PENDING", "NOT_REQUIRED", "WAITING_EXTERNAL_CAPABILITY",
    "WAITING_EXTERNAL_GATE", "EVIDENCE_READY", "EVIDENCE_RUNNING",
    "EVIDENCE_ACCEPTED", "FAILED_EVIDENCE",
)
EVIDENCE_COMMAND_CLASSES = {
    "producer", "proof_engine_a", "proof_engine_b", "domain_validator",
    "seal_verifier", "integration",
}
PATH_REPLACEMENTS = {
    "docs/contracts/release/v1-roadmap-task-graph.v1.json": "docs/contracts/release/v1-roadmap-task-graph.v2.json",
    "docs/contracts/release/v1-roadmap-task-io.v1.json": "docs/contracts/release/v1-roadmap-task-io.v2.json",
    "docs/contracts/release/v1-external-capabilities.v1.json": "docs/contracts/release/v1-external-capabilities.v2.json",
    "docs/contracts/release/v1-roadmap-evidence-contracts.v1.json": "docs/contracts/release/v1-roadmap-evidence-contracts.v2.json",
    "docs/contracts/release/v1-roadmap-proof-modules.v1.json": "docs/contracts/release/v1-roadmap-proof-modules.v2.json",
    "docs/contracts/release/v1-roadmap-proof-cases.v1.json": "docs/contracts/release/v1-roadmap-proof-cases.v2.json",
    "docs/contracts/release/v1-roadmap-invalidation-dag.v1.json": "docs/contracts/release/v1-roadmap-invalidation-dag.v2.json",
    "docs/contracts/release/v1-roadmap-coverage.v2.json": "docs/contracts/release/v1-roadmap-coverage.v3.json",
    "docs/contracts/release/v1-authority-manifest.v1.json": "docs/contracts/release/v1-authority-manifest.v2.json",
}
V1_000A_SUPPORT_OUTPUTS = (
    ("tools/internal/nativebootstrapcapture/contract.go", "file"),
    ("tools/internal/nativebootstrapcapture/contract_test.go", "file"),
    ("tools/cmd/capture-native-bootstrap-sources/main_test.go", "file"),
    ("tools/cmd/capture-native-bootstrap-sources/testdata/valid/go-bootstrap.tar.gz", "file"),
    ("tools/cmd/capture-native-bootstrap-sources/testdata/valid/source-lock.json", "file"),
    ("tools/cmd/capture-native-bootstrap-sources/testdata/valid/capability-intel.json", "file"),
    ("tools/cmd/capture-native-bootstrap-sources/testdata/valid/authentication-matrix.json", "file"),
    ("tools/cmd/capture-native-bootstrap-sources/testdata/negative/capability-credential.json", "file"),
    ("tools/cmd/capture-native-bootstrap-sources/testdata/negative/authentication-mode-downgrade.json", "file"),
    ("tools/cmd/verify-native-bootstrap-capture/main_test.go", "file"),
    ("tools/cmd/verify-native-bootstrap-capture/testdata/negative/source-lock.json", "file"),
    ("tools/cmd/verify-native-bootstrap-capture/testdata/negative/capture-intel.json", "file"),
    ("tools/cmd/verify-native-bootstrap-capture/testdata/negative/capture-amd-lease-alias.json", "file"),
)
EXTERNAL_OBSERVATION_COMMANDS = {
    "V1-000A.tdd.1", "V1-000A.tdd.2",
    "V1-000H.tdd.1", "V1-000H.tdd.2", "V1-000H.tdd.3", "V1-000H.tdd.4",
    "V1-000B.tdd.1",
    "V1-004E.tdd.0", "V1-004E.tdd.1",
    "V1-011.tdd.0", "V1-011.tdd.1", "V1-011.tdd.2", "V1-011.tdd.3",
    "V1-051.tdd.1", "V1-052.tdd.1",
    "V1-053.tdd.0", "V1-053.tdd.1", "V1-053.tdd.2", "V1-053.tdd.3",
    "V1-076D.integration.0", "V1-076E.integration.0", "V1-087S.tdd.1",
    "V1-114E.tdd.0", "V1-111E.tdd.0", "V1-123.tdd.2",
    "V1-135A.tdd.0", "V1-135B.tdd.0", "V1-144A.tdd.0", "V1-144B.tdd.0",
}


def _json_bytes(value: Any, *, canonical: bool = False) -> bytes:
    if canonical:
        return json.dumps(
            value, ensure_ascii=False, allow_nan=False, sort_keys=True,
            separators=(",", ":"),
        ).encode("utf-8")
    return (json.dumps(value, ensure_ascii=True, indent=2) + "\n").encode("utf-8")


def _load(root: Path, relative: str) -> dict[str, Any]:
    value = json.loads((root / relative).read_text(encoding="utf-8"))
    if not isinstance(value, dict):
        raise ValidationFailure(f"JSON root is not an object: {relative}")
    return value


def _replace_paths(value: Any) -> Any:
    if isinstance(value, dict):
        return {key: _replace_paths(item) for key, item in value.items()}
    if isinstance(value, list):
        return [_replace_paths(item) for item in value]
    if isinstance(value, str):
        for old, new in PATH_REPLACEMENTS.items():
            value = value.replace(old, new)
    return value


def _strip_generated_appendix(text: str) -> str:
    pattern = re.compile(
        r"\n?" + re.escape(MARKER_BEGIN) + r".*?" + re.escape(MARKER_END) + r"\n?",
        re.DOTALL,
    )
    base = pattern.sub("\n", text).rstrip("\n")
    return base + "\n"


def _appendix(kind: str) -> str:
    if kind == "roadmap":
        body = """## Product Orchestration successor generation

The active Product Orchestration authority is generation `product-orchestration-v2`.
It preserves all 140 public product task IDs and the six accepted bootstrap tasks,
while materializing separate implementation and evidence nodes. Repository-local
implementation continues when an unrelated evidence command waits for an external
capability. `DONE` is derived only from `IMPLEMENTATION_DONE` plus `NOT_REQUIRED`
or `EVIDENCE_ACCEPTED`.

The bootstrap boundary is `WK-EXE-06 -> V1-000A#implementation` with outcome
`BOOTSTRAP_TRUST_READY`. The historical V1 graph and its generation remain replay
inputs and are not active scheduling authority.
"""
    elif kind == "dag":
        body = """## Active phase projection

The machine authority is `docs/contracts/release/v1-roadmap-task-graph.v2.json`.
Every product task materializes `<ID>#implementation` and `<ID>#evidence`;
bootstrap tasks remain accepted implementation nodes. Evidence waits do not close
the independent local implementation frontier.
"""
    else:
        body = """## TD-017 — Product Orchestration phase successor

- **Provenance:** authorized repair prompt SHA-256 `c88e1cf22b0df8f672140db8374f87f6ae4078dabf14b59b3f81f8af39414642`.
- **Decision:** activate a versioned phase DAG with command-scoped capabilities and immutable historical replay.
- **Ownership:** `V1-000A#implementation` owns the shared external-capability receipt schema; `V1-004` consumes it.
- **Invariant:** local readiness never depends on external evidence capability; promotion requires accepted evidence ancestry.
- **Compatibility:** public 140-product and six-bootstrap task identities are unchanged.
- **Historical G8:** retained as `DEFERRED_AUTHORING_PROJECTION`; it grants no active gate.
- **Migration:** successor files are published as one generation and `v1-authority-manifest.v2.json` is replaced last.
- **Rejected:** task-wide capability locks, fixture promotion, same-version byte edits, and bootstrap substitution through `V1-000`.
- **Negative proof:** mutation tests reject wrong owner, local capability binding, local-only promotion, phase-set drift, and non-scheduler transitions.
"""
    return f"\n{MARKER_BEGIN}\n{body.rstrip()}\n{MARKER_END}\n"


def _phase_edge(task_id: str, phase: str, outcome: str) -> dict[str, str]:
    return {"task_id": task_id, "phase": phase, "required_outcome": outcome}


def _build_graph(root: Path) -> dict[str, Any]:
    graph = _replace_paths(_load(root, "docs/contracts/release/v1-roadmap-task-graph.v1.json"))
    graph["schema"] = "tetra.v1.roadmap.task-graph.v3"
    graph["phase_model"] = "STATIC_TWO_PHASE_PRODUCT_V1"
    graph["local_states"] = list(LOCAL_STATES)
    graph["evidence_states"] = list(EVIDENCE_STATES)
    graph["done_derivation"] = (
        "IMPLEMENTATION_DONE_AND_(NOT_REQUIRED_OR_EVIDENCE_ACCEPTED)"
    )
    graph["selection_algorithm"] = (
        "Select REPAIR_REQUIRED first, then every LOCAL_READY node by the canonical "
        "selection key, then every EVIDENCE_READY node. A waiting evidence node does "
        "not stop a non-empty local frontier. Product implementation begins only at "
        "WK-EXE-06 -> V1-000A#implementation after BOOTSTRAP_TRUST_READY."
    )
    graph["scheduler_states"] = list(LOCAL_STATES + EVIDENCE_STATES)
    graph["bootstrap_boundary"] = {
        "from": "WK-EXE-06",
        "from_phase": "implementation",
        "to": "V1-000A",
        "to_phase": "implementation",
        "kind": "BOOTSTRAP_TRUST_READY",
        "required_receipt": "BootstrapTrustBundleV2",
    }
    for row in graph["bootstrap_tasks"]:
        row["implementation_predecessors"] = [
            _phase_edge(item, "implementation", "IMPLEMENTATION_DONE")
            for item in row["hard_predecessors"]
        ]
        row["evidence_predecessors"] = []
    for row in graph["tasks"]:
        row["implementation_predecessors"] = [
            _phase_edge(item, "implementation", "IMPLEMENTATION_DONE")
            for item in row["hard_predecessors"]
        ]
        row["evidence_predecessors"] = [
            _phase_edge(row["id"], "implementation", "IMPLEMENTATION_DONE"),
            *[
                _phase_edge(item, "evidence", "DONE")
                for item in row["hard_predecessors"]
            ],
        ]
        row["bootstrap_predecessors"] = []
        row["implementation_external_requirements"] = []
        row["evidence_external_requirements"] = list(row["external_requirements"])
        row["done_derivation"] = graph["done_derivation"]
        if row["id"] == "V1-000A":
            row["bootstrap_predecessors"] = [
                _phase_edge("WK-EXE-06", "implementation", "BOOTSTRAP_TRUST_READY")
            ]
            files = row["authored_task_detail"]["files"]
            receipt = "docs/contracts/release/external-capability-receipt.v1.schema.json"
            if f"N:{receipt}" not in files:
                files.append(f"N:{receipt}")
            for locator, _ in V1_000A_SUPPORT_OUTPUTS:
                if f"N:{locator}" not in files:
                    files.append(f"N:{locator}")
    graph["materialized_phase_node_count"] = 286
    return graph


def _command_is_evidence(task_id: str, command: dict[str, Any]) -> bool:
    if command["class"] == "tdd":
        argv = command["argv"]
        is_go_test = len(argv) >= 2 and argv[0] == "go" and argv[1] == "test"
        is_compiler_test = len(argv) >= 2 and argv[0] == "${TETRA_COMPILER}" and argv[1] == "test"
        if is_go_test or is_compiler_test or (argv and argv[0] == "actionlint"):
            return False
        return True
    return command["class"] in EVIDENCE_COMMAND_CLASSES


def _build_task_io(root: Path, graph: dict[str, Any]) -> dict[str, Any]:
    value = _replace_paths(_load(root, "docs/contracts/release/v1-roadmap-task-io.v1.json"))
    value["schema"] = "tetra.v1.roadmap.task-io.v2"
    graph_by_id = {row["id"]: row for row in graph["tasks"]}
    evidence = _load(root, "docs/contracts/release/v1-roadmap-evidence-contracts.v1.json")
    evidence_outputs = {
        row["task_id"]: set(row["generated_outputs"] + [row["evidence_artifact"]])
        for row in evidence["contracts"]
    }
    root_evidence_instances = {
        "docs/release/v1_0/native-bootstrap-source-lock.v2.json",
        "docs/release/v1_0/source-authentication-matrix.v1.json",
        "docs/release/v1_0/trust/sigstore-trusted-root.v1.json",
    }
    receipt = "docs/contracts/release/external-capability-receipt.v1.schema.json"
    rows = {row["task_id"]: row for row in value["tasks"]}
    # The historical V1 bytes contain one orphan parser residue. It is absent
    # from V1-090's authored graph detail and has no producer or command edge.
    rows["V1-090"]["paths"] = [
        item for item in rows["V1-090"]["paths"]
        if item["locator"] not in {"t", "tetra"}
    ]
    root_row = rows["V1-000A"]
    downstream = rows["V1-004"]
    if not any(item["locator"] == receipt for item in root_row["paths"]):
        root_row["paths"].append({
            "locator": receipt, "kind": "file", "role": "new", "scope": "exact",
            "access": "write", "producer": "V1-000A", "baseline_producer": None,
            "output_owner": "V1-000A", "producer_closure": ["V1-000A"],
            "baseline_state": "must_be_absent", "digest_rule": "sha256-exact-bytes",
        })
    if receipt not in root_row["generated_outputs"]:
        root_row["generated_outputs"].append(receipt)
    if receipt not in root_row["declared_output_locators"]:
        root_row["declared_output_locators"].append(receipt)
    for locator, kind in V1_000A_SUPPORT_OUTPUTS:
        if not any(item["locator"] == locator for item in root_row["paths"]):
            root_row["paths"].append({
                "locator": locator, "kind": kind, "role": "new", "scope": "exact",
                "access": "write", "producer": "V1-000A", "baseline_producer": None,
                "output_owner": "V1-000A", "producer_closure": ["V1-000A"],
                "baseline_state": "must_be_absent", "digest_rule": "sha256-exact-bytes",
            })
        if locator not in root_row["generated_outputs"]:
            root_row["generated_outputs"].append(locator)
        if locator not in root_row["declared_output_locators"]:
            root_row["declared_output_locators"].append(locator)
    for item in downstream["paths"]:
        if item["locator"] == receipt:
            item.update({
                "role": "generated", "access": "read", "producer": "V1-000A",
                "baseline_producer": "V1-000A", "output_owner": None,
                "producer_closure": ["V1-000A"], "baseline_state": "producer_owned",
            })
    downstream["generated_outputs"] = [x for x in downstream["generated_outputs"] if x != receipt]
    downstream["declared_output_locators"] = [x for x in downstream["declared_output_locators"] if x != receipt]

    root_commands = {command["id"]: command for command in root_row["commands"]}
    root_commands["V1-000A.tdd.0"]["argv"] = [
        "go", "test", "-buildvcs=false", "./tools/internal/nativebootstrapcapture",
        "./tools/cmd/capture-native-bootstrap-sources",
        "./tools/cmd/verify-native-bootstrap-capture", "-count=1",
    ]
    for site, stage_ref, capability_ref in (
        ("intel", "TETRA_INTEL_STAGE", "TETRA_INTEL_CAPABILITY_RECEIPT"),
        ("amd", "TETRA_AMD_STAGE", "TETRA_AMD_CAPABILITY_RECEIPT"),
    ):
        command = root_commands[f"V1-000A.tdd.{1 if site == 'intel' else 2}"]
        command["argv"] = [
            "go", "run", "-buildvcs=false",
            "./tools/cmd/capture-native-bootstrap-sources/main.go",
            "--mode", "live", "--site", site,
            "--source-lock", "docs/release/v1_0/native-bootstrap-source-lock.v2.json",
            "--capability-receipt", "${" + capability_ref + "}",
            "--authentication-matrix", "docs/release/v1_0/source-authentication-matrix.v1.json",
            "--ca-bundle", "${TETRA_FROZEN_CA_BUNDLE}",
            "--cas-root", "${" + stage_ref + "}/cas",
            "--out", "${" + stage_ref + "}/capture.json",
        ]
        command["environment_refs"] = [capability_ref, "TETRA_FROZEN_CA_BUNDLE", stage_ref]
    root_commands["V1-000A.tdd.3"]["argv"] = [
        "go", "run", "-buildvcs=false",
        "./tools/cmd/verify-native-bootstrap-capture/main.go",
        "--source-lock", "docs/release/v1_0/native-bootstrap-source-lock.v2.json",
        "--intel", "${TETRA_INTEL_STAGE}/capture.json",
        "--amd", "${TETRA_AMD_STAGE}/capture.json",
        "--out", "${TETRA_REPORT}/native-bootstrap-pair-verdict.json",
    ]

    owner_phase: dict[str, str] = {}
    for row in value["tasks"]:
        task_id = row["task_id"]
        requirements = list(graph_by_id[task_id]["evidence_external_requirements"])
        for command in row["commands"]:
            phase = "evidence" if _command_is_evidence(task_id, command) else "implementation"
            command["execution_phase"] = phase
            # A lease authorizes only the external observation command. Offline
            # comparison, proof, sealing and mutation replay consume immutable
            # receipts and must remain runnable after the lease is revoked.
            command["required_capability_ids"] = (
                requirements if command["id"] in EXTERNAL_OBSERVATION_COMMANDS else []
            )
        row["phase_locks"] = {
            "implementation": [x for x in row["locks"] if not x.startswith("capability:")],
            "evidence": list(row["locks"]),
        }
        for item in row["paths"]:
            phase = "implementation"
            if item.get("output_owner") == task_id and (
                item["locator"] in evidence_outputs.get(task_id, set())
                or task_id == "V1-000A" and item["locator"] in root_evidence_instances
            ):
                phase = "evidence"
            item["availability_phase"] = phase
            if item.get("output_owner") == task_id:
                owner_phase[item["locator"]] = phase
    for row in value["tasks"]:
        for item in row["paths"]:
            item["consumption_phase"] = owner_phase.get(
                item["locator"], "evidence" if item["kind"] == "external" else "implementation",
            )
    for row in value["bootstrap_tasks"]:
        for command in row["commands"]:
            command["execution_phase"] = "implementation"
            command["required_capability_ids"] = []
        for item in row["paths"]:
            item["availability_phase"] = "implementation"
            item["consumption_phase"] = "implementation"
        row["phase_locks"] = {"implementation": list(row["locks"]), "evidence": []}
    value["graph_sha256"] = "DERIVED_BY_GENERATION_CLOSURE"
    return value


def _build_capabilities(root: Path, task_io: dict[str, Any]) -> dict[str, Any]:
    value = _replace_paths(_load(root, "docs/contracts/release/v1-external-capabilities.v1.json"))
    value["schema"] = "tetra.v1.external-capabilities.v2"
    command_bindings: dict[str, list[dict[str, str]]] = {}
    for row in task_io["tasks"]:
        for command in row["commands"]:
            for capability in command["required_capability_ids"]:
                command_bindings.setdefault(capability, []).append({
                    "task_id": row["task_id"], "phase": "evidence",
                    "command_id": command["id"],
                })
    for row in value["capabilities"]:
        row["execution_phase"] = "evidence"
        row["command_bindings"] = command_bindings.get(row["capability_id"], [])
    value["dispatch_rule"] = (
        "Capabilities are checked per evidence command. Missing capability changes only "
        "that evidence attempt to WAITING_EXTERNAL_CAPABILITY and never closes a runnable "
        "repository-local implementation node."
    )
    return value


def _build_evidence(root: Path, task_io: dict[str, Any]) -> dict[str, Any]:
    value = _replace_paths(_load(root, "docs/contracts/release/v1-roadmap-evidence-contracts.v1.json"))
    value["schema"] = "tetra.v1.roadmap.evidence-contracts.v2"
    value["task_io_sha256"] = "DERIVED_BY_GENERATION_CLOSURE"
    value["phase_rule"] = "EVIDENCE_ONLY_AFTER_IMPLEMENTATION_DONE"
    value["promotion_rule"] = "ALL_DECLARED_EVIDENCE_ANCESTORS_ACCEPTED"
    for row in value["contracts"]:
        row["execution_phase"] = "evidence"
        row["implementation_fixture_policy"] = "TEST_ONLY_NOT_PROMOTION_EVIDENCE"
    for row in value["bootstrap_contracts"]:
        row["execution_phase"] = "implementation"
    return value


def _build_proofs(root: Path) -> tuple[dict[str, Any], dict[str, Any]]:
    modules = _replace_paths(_load(root, "docs/contracts/release/v1-roadmap-proof-modules.v1.json"))
    cases = _replace_paths(_load(root, "docs/contracts/release/v1-roadmap-proof-cases.v1.json"))
    modules["schema"] = "tetra.v1.roadmap.proof-registry.v3"
    cases["schema"] = "tetra.v1.roadmap.proof-case-manifest.v3"
    for row in modules["proof_contracts"]:
        row["execution_phase"] = "implementation" if row["task_id"].startswith("WK-") else "evidence"
        row["role_separation"] = "PRODUCER_VALIDATOR_SEAL_ROLES_DISJOINT"
    for row in cases["task_case_manifests"]:
        row["execution_phase"] = "implementation" if row["task_id"].startswith("WK-") else "evidence"
    return modules, cases


def _phase_projection(graph: dict[str, Any]) -> tuple[list[dict[str, str]], list[dict[str, str]], list[str]]:
    nodes = [
        {"node_id": f"{row['id']}#implementation", "task_id": row["id"], "phase": "implementation"}
        for row in graph["bootstrap_tasks"]
    ]
    nodes.extend(
        {"node_id": f"{row['id']}#{phase}", "task_id": row["id"], "phase": phase}
        for row in graph["tasks"] for phase in ("implementation", "evidence")
    )
    edges: list[dict[str, str]] = []
    for row in graph["bootstrap_tasks"]:
        for edge in row["implementation_predecessors"]:
            edges.append({
                "source": f"{edge['task_id']}#{edge['phase']}",
                "target": f"{row['id']}#implementation",
                "required_outcome": edge["required_outcome"],
            })
    for row in graph["tasks"]:
        for edge in row["bootstrap_predecessors"] + row["implementation_predecessors"]:
            edges.append({
                "source": f"{edge['task_id']}#{edge['phase']}",
                "target": f"{row['id']}#implementation",
                "required_outcome": edge["required_outcome"],
            })
        for edge in row["evidence_predecessors"]:
            edges.append({
                "source": f"{edge['task_id']}#{edge['phase']}",
                "target": f"{row['id']}#evidence",
                "required_outcome": edge["required_outcome"],
            })
    node_ids = {row["node_id"] for row in nodes}
    indegree = {node: 0 for node in node_ids}
    outgoing = {node: [] for node in node_ids}
    for edge in edges:
        if edge["source"] not in node_ids or edge["target"] not in node_ids:
            raise ValidationFailure(f"phase edge has absent endpoint: {edge}")
        indegree[edge["target"]] += 1
        outgoing[edge["source"]].append(edge["target"])
    ready = sorted(node for node, degree in indegree.items() if degree == 0)
    order = []
    while ready:
        node = ready.pop(0)
        order.append(node)
        for target in sorted(outgoing[node]):
            indegree[target] -= 1
            if indegree[target] == 0:
                ready.append(target)
                ready.sort()
    if len(order) != len(nodes):
        raise ValidationFailure("materialized phase DAG contains a cycle")
    return nodes, edges, order


def _build_kernel_schema() -> dict[str, Any]:
    phase_edge = {
        "type": "object", "additionalProperties": False,
        "required": ["task_id", "phase", "required_outcome"],
        "properties": {
            "task_id": {"type": "string", "pattern": "^(?:V1-[0-9A-Z]+|WK-EXE-0[1-6])$"},
            "phase": {"enum": ["implementation", "evidence"]},
            "required_outcome": {"type": "string", "minLength": 1},
        },
    }
    return {
        "$schema": "https://json-schema.org/draft/2020-12/schema",
        "$id": "https://tetra.invalid/schema/v1/roadmap-execution-kernel.v5",
        "title": "Tetra v1 Product Orchestration execution kernel v5",
        "schema": "tetra.v1.roadmap.execution-kernel.v5",
        "$defs": {
            "LocalState": {"enum": list(LOCAL_STATES)},
            "EvidenceState": {"enum": list(EVIDENCE_STATES)},
            "ExecutionPhase": {"enum": ["implementation", "evidence"]},
            "PhaseEdge": phase_edge,
            "PhaseAttempt": {
                "type": "object", "additionalProperties": False,
                "required": ["attempt_id", "task_id", "local_state", "evidence_state", "scheduler_receipt"],
                "properties": {
                    "attempt_id": {"type": "string", "minLength": 1},
                    "task_id": {"type": "string", "minLength": 1},
                    "local_state": {"$ref": "#/$defs/LocalState"},
                    "evidence_state": {"$ref": "#/$defs/EvidenceState"},
                    "scheduler_receipt": {"type": "string", "minLength": 1},
                },
            },
            "DoneDerivation": {
                "const": "IMPLEMENTATION_DONE_AND_(NOT_REQUIRED_OR_EVIDENCE_ACCEPTED)"
            },
        },
        "transition_policy": {
            "scheduler_only": True,
            "monotonic_within_attempt": True,
            "retry_requires_new_attempt_id": True,
            "preserve_prior_receipts": True,
        },
    }


def _version_catalog(root: Path, name: str, schema: str) -> dict[str, Any]:
    value = _replace_paths(_load(root, name))
    value["schema"] = schema
    value["generation"] = "product-orchestration-v2"
    return value


def _build_generation(root: Path) -> dict[str, Any]:
    graph = _build_graph(root)
    task_io = _build_task_io(root, graph)
    capabilities = _build_capabilities(root, task_io)
    evidence = _build_evidence(root, task_io)
    proofs, proof_cases = _build_proofs(root)
    phase_nodes, phase_edges, phase_order = _phase_projection(graph)
    invalidation = _replace_paths(_load(root, "docs/contracts/release/v1-roadmap-invalidation-dag.v1.json"))
    invalidation.update({
        "schema": "tetra.v1.invalidation-graph.v4",
        "phase_nodes": phase_nodes, "phase_edges": phase_edges,
        "phase_topological_order": phase_order,
        "phase_node_count": len(phase_nodes), "phase_edge_count": len(phase_edges),
        "phase_cycle_count": 0, "phase_forward_contradiction_count": 0,
    })
    coverage = _version_catalog(
        root, "docs/contracts/release/v1-roadmap-coverage.v2.json",
        "tetra.v1.roadmap.coverage.v3",
    )
    coverage["phase_coverage"] = {
        row["id"]: [f"{row['id']}#implementation", f"{row['id']}#evidence"]
        for row in graph["tasks"]
    }
    local_catalog = _version_catalog(
        root, "docs/contracts/release/v1-roadmap-local-output-catalog.v1.json",
        "tetra.v1.roadmap.local-output-contract-catalog.v2",
    )
    receipt = "docs/contracts/release/external-capability-receipt.v1.schema.json"
    for row in local_catalog["rows"]:
        if row["task_id"] == "V1-004" and row["locator"] == receipt:
            row["task_id"] = "V1-000A"
    phases = {
        (row["task_id"], item["locator"]): item["availability_phase"]
        for row in task_io["tasks"] for item in row["paths"]
        if item.get("output_owner") == row["task_id"]
    }
    for row in local_catalog["rows"]:
        row["availability_phase"] = phases.get((row["task_id"], row["locator"]), "implementation")
    catalog_locators = {(row["task_id"], row["locator"]) for row in local_catalog["rows"]}
    for locator, kind in V1_000A_SUPPORT_OUTPUTS:
        if ("V1-000A", locator) not in catalog_locators:
            local_catalog["rows"].append({
                "task_id": "V1-000A", "locator": locator,
                "locator_kind": "LOCAL_TREE" if kind == "directory" else "LOCAL_FILE",
                "content_contract_kind": "TREE" if kind == "directory" else "BYTES",
                "schema_id": None, "availability_phase": "implementation",
            })
    task_order = {
        task_id: index for index, task_id in enumerate([
            *(row["id"] for row in graph["bootstrap_tasks"]),
            *(row["id"] for row in graph["tasks"]),
        ])
    }
    local_catalog["rows"].sort(
        key=lambda row: (task_order[row["task_id"]], row["locator"].encode("utf-8"))
    )
    local_catalog["local_output_count"] = len(local_catalog["rows"])
    counts: dict[str, int] = {}
    topology = []
    for row in local_catalog["rows"]:
        kind = row["content_contract_kind"]
        counts[kind] = counts.get(kind, 0) + 1
        topology.append(f"{row['task_id']}|{row['locator']}")
    preimage = bytearray(b"tetra.v1.roadmap.output-topology.v1\0")
    preimage.extend(struct.pack(">I", len(topology)))
    for item in topology:
        encoded = item.encode("utf-8")
        preimage.extend(struct.pack(">I", len(encoded)))
        preimage.extend(encoded)
    local_catalog["local_output_topology_sha256"] = hashlib.sha256(preimage).hexdigest()
    local_catalog["contract_kind_counts"] = counts
    json_resolution = _version_catalog(
        root, "docs/contracts/release/v1-roadmap-json-resolution.v2.json",
        "tetra.v1.roadmap.json-resolution.v3",
    )
    json_resolution["active_schema_store"] = "docs/contracts/release/v1-roadmap-schema-store.v1.json"
    publication = _version_catalog(
        root, "docs/contracts/release/v1-roadmap-publication-effects.v1.json",
        "tetra.v1.roadmap.publication-effects.v2",
    )
    for row in publication["rows"]:
        row["execution_phase"] = "evidence"
        row["availability_phase"] = "evidence"
    transition_policy = {
        "scheduler_only": True, "monotonic_within_attempt": True,
        "retry_requires_new_attempt_id": True, "preserve_prior_receipts": True,
        "reject_backward_transition": True, "reject_reused_attempt_id": True,
    }
    promotion_policy = {
        "require_implementation_done": True,
        "require_evidence_accepted_ancestors": True,
        "fixtures_are_test_only": True,
        "local_only_promotion_forbidden": True,
    }
    return {
        "task_graph": graph, "task_io": task_io, "capabilities": capabilities,
        "evidence": evidence, "proof_modules": proofs, "proof_cases": proof_cases,
        "invalidation": invalidation, "coverage": coverage,
        "local_output_catalog": local_catalog, "json_resolution": json_resolution,
        "publication_effects": publication, "transition_policy": transition_policy,
        "promotion_policy": promotion_policy,
    }


def _simple_schema(schema_id: str, schema_const: str) -> dict[str, Any]:
    return {
        "$schema": "https://json-schema.org/draft/2020-12/schema", "$id": schema_id,
        "type": "object", "required": ["schema"],
        "properties": {"schema": {"const": schema_const}},
    }


def _render_outputs(root: Path) -> dict[str, bytes]:
    for relative, expected in HISTORICAL_DIGESTS.items():
        actual = hashlib.sha256((root / relative).read_bytes()).hexdigest()
        if actual != expected:
            raise ValidationFailure(f"historical generation drift: {relative}")
    generation = _build_generation(root)
    validate_generation(root, generation)
    values: dict[str, bytes] = {}
    values[OUTPUT_ORDER[0]] = _json_bytes(_build_kernel_schema())
    mapping = {
        OUTPUT_ORDER[1]: "task_graph", OUTPUT_ORDER[2]: "task_io",
        OUTPUT_ORDER[3]: "capabilities", OUTPUT_ORDER[4]: "evidence",
        OUTPUT_ORDER[5]: "proof_modules", OUTPUT_ORDER[6]: "proof_cases",
        OUTPUT_ORDER[7]: "invalidation", OUTPUT_ORDER[8]: "coverage",
        OUTPUT_ORDER[12]: "local_output_catalog", OUTPUT_ORDER[14]: "json_resolution",
        OUTPUT_ORDER[16]: "publication_effects",
    }
    for path, key in mapping.items():
        values[path] = _json_bytes(generation[key])
    values[OUTPUT_ORDER[11]] = _json_bytes(_simple_schema(
        "https://tetra.invalid/schema/v1/roadmap-local-output-catalog.v2",
        "tetra.v1.roadmap.local-output-contract-catalog.v2",
    ))
    values[OUTPUT_ORDER[13]] = _json_bytes(_simple_schema(
        "https://tetra.invalid/schema/v1/roadmap-json-resolution.v3",
        "tetra.v1.roadmap.json-resolution.v3",
    ))
    values[OUTPUT_ORDER[15]] = _json_bytes(_simple_schema(
        "https://tetra.invalid/schema/v1/roadmap-publication-effects.v2",
        "tetra.v1.roadmap.publication-effects.v2",
    ))
    values[OUTPUT_ORDER[17]] = _json_bytes(_simple_schema(
        "https://tetra.invalid/schema/v1/authority-block-registry.v2",
        "tetra.v1.authority-block-registry.v2",
    ))

    authority_paths = [*OUTPUT_ORDER, *SOURCE_PATHS]
    registry = {
        "schema": "tetra.v1.roadmap-authority-registry.v4",
        "generation": "product-orchestration-v2", "active_pointer": ACTIVE_POINTER,
        "entries": [{
            "path": path, "kind": "FILE",
            "authority_class": "GENERATION_POINTER" if path == ACTIVE_POINTER else "CONTENT_AUTHORITY",
        } for path in authority_paths],
    }
    values[OUTPUT_ORDER[9]] = _json_bytes(registry)
    output_rows = []
    for task in generation["task_io"]["tasks"]:
        for row in task["paths"]:
            if row.get("output_owner") == task["task_id"]:
                output_rows.append({
                    "task_id": task["task_id"], "locator": row["locator"],
                    "availability_phase": row["availability_phase"],
                    "owner": task["task_id"],
                })
    output_rows.sort(key=lambda row: (row["task_id"], row["locator"]))
    values[OUTPUT_ORDER[10]] = _json_bytes({
        "schema": "tetra.v1.roadmap.output-content-registry.v3",
        "generation": "product-orchestration-v2", "rows": output_rows,
        "row_count": len(output_rows),
    })
    block = copy.deepcopy(_load(root, "docs/contracts/release/v1-authority-block-registry.v1.json"))
    block.update({
        "schema": "tetra.v1.authority-block-registry.v2", "registry_version": 2,
        "registry_generation": "4",
        "predecessor": {"path": "docs/contracts/release/v1-authority-block-registry.v1.json",
                        "raw_sha256": HISTORICAL_DIGESTS["docs/contracts/release/v1-authority-block-registry.v1.json"],
                        "state": "CHAINED_IMMUTABLE"},
        "schema_binding": {"path": OUTPUT_ORDER[17], "raw_sha256": "GENERATION_CLOSURE_BOUND"},
    })
    values[OUTPUT_ORDER[18]] = _json_bytes(block, canonical=True)
    values[OUTPUT_ORDER[19]] = _json_bytes({
        "schema": "tetra.v1.roadmap.schema-store.v1",
        "generation": "product-orchestration-v2",
        "schemas": [{"path": path} for path in OUTPUT_ORDER if path.endswith(".schema.json")],
    })
    dag_path = root / OUTPUT_ORDER[21]
    base_dag = _strip_generated_appendix(
        dag_path.read_text(encoding="utf-8")
        if dag_path.exists()
        else "# Tetra v1 Product Orchestration dependency projection\n"
    )
    base_roadmap = _strip_generated_appendix((root / OUTPUT_ORDER[22]).read_text(encoding="utf-8"))
    base_ledger = _strip_generated_appendix((root / OUTPUT_ORDER[23]).read_text(encoding="utf-8"))
    values[OUTPUT_ORDER[21]] = (base_dag.rstrip("\n") + _appendix("dag")).encode("utf-8")
    values[OUTPUT_ORDER[22]] = (base_roadmap.rstrip("\n") + _appendix("roadmap")).encode("utf-8")
    values[OUTPUT_ORDER[23]] = (base_ledger.rstrip("\n") + _appendix("ledger")).encode("utf-8")
    closure_members = []
    for path in OUTPUT_ORDER[:20] + OUTPUT_ORDER[21:24]:
        data = values[path]
        closure_members.append({"path": path, "bytes_u64": str(len(data)),
                                "sha256": hashlib.sha256(data).hexdigest()})
    source_rows = [{
        "path": path,
        "bytes_u64": str((root / path).stat().st_size),
        "sha256": hashlib.sha256((root / path).read_bytes()).hexdigest(),
    } for path in SOURCE_PATHS]
    closure = {
        "schema": "tetra.v1.roadmap.generation-closure.v1",
        "generation": "product-orchestration-v2", "members": closure_members,
        "member_count": len(closure_members), "source_rows": source_rows,
        "source_row_count": len(source_rows),
    }
    values[OUTPUT_ORDER[20]] = _json_bytes(closure)
    manifest_rows = []
    for path in OUTPUT_ORDER[:-1]:
        data = values[path]
        manifest_rows.append({"path": path, "bytes_u64": str(len(data)),
                              "sha256": hashlib.sha256(data).hexdigest()})
    generation_digest = hashlib.sha256(
        b"tetra-product-orchestration-v2\0" + b"".join(
            bytes.fromhex(row["sha256"]) for row in [*manifest_rows, *source_rows]
        )
    ).hexdigest()
    manifest = {
        "schema": "tetra.v1.authority-manifest.v5",
        "manifest_version": 2, "generation": "product-orchestration-v2",
        "active": True, "historical_generation": "v1-immutable-replay",
        "content_rows": manifest_rows, "content_row_count": len(manifest_rows),
        "source_rows": source_rows, "source_row_count": len(source_rows),
        "generation_sha256": generation_digest,
        "pointer_publish_policy": "ACTIVE_MANIFEST_REPLACED_LAST",
        "transition_policy": generation["transition_policy"],
        "promotion_policy": generation["promotion_policy"],
    }
    values[ACTIVE_POINTER] = _json_bytes(manifest, canonical=True)
    if tuple(values) != OUTPUT_ORDER:
        values = {path: values[path] for path in OUTPUT_ORDER}
    return values


def load_generation(root: Path) -> dict[str, Any]:
    result = {
        "task_graph": _load(root, OUTPUT_ORDER[1]), "task_io": _load(root, OUTPUT_ORDER[2]),
        "capabilities": _load(root, OUTPUT_ORDER[3]), "evidence": _load(root, OUTPUT_ORDER[4]),
        "proof_modules": _load(root, OUTPUT_ORDER[5]), "proof_cases": _load(root, OUTPUT_ORDER[6]),
        "invalidation": _load(root, OUTPUT_ORDER[7]), "coverage": _load(root, OUTPUT_ORDER[8]),
        "local_output_catalog": _load(root, OUTPUT_ORDER[12]),
    }
    manifest = _load(root, ACTIVE_POINTER)
    result["transition_policy"] = manifest["transition_policy"]
    result["promotion_policy"] = manifest["promotion_policy"]
    return result


def validate_generation(root: Path, generation: dict[str, Any]) -> None:
    graph = generation["task_graph"]
    task_io = generation["task_io"]
    if graph.get("schema") != "tetra.v1.roadmap.task-graph.v3":
        raise ValidationFailure("successor graph schema mismatch")
    if task_io.get("schema") != "tetra.v1.roadmap.task-io.v2":
        raise ValidationFailure("successor task-I/O schema mismatch")
    tasks = graph.get("tasks")
    bootstrap = graph.get("bootstrap_tasks")
    io_tasks = task_io.get("tasks")
    if not isinstance(tasks, list) or len(tasks) != 140:
        raise ValidationFailure("product phase set drift")
    if not isinstance(bootstrap, list) or len(bootstrap) != 6:
        raise ValidationFailure("bootstrap phase set drift")
    product_ids = {row["id"] for row in tasks}
    io_ids = {row["task_id"] for row in io_tasks}
    historical_ids = {
        row["id"] for row in _load(root, "docs/contracts/release/v1-roadmap-task-graph.v1.json")["tasks"]
    }
    if product_ids != historical_ids or io_ids != historical_ids:
        raise ValidationFailure("public task identity set drift")
    root_task = next(row for row in tasks if row["id"] == "V1-000A")
    expected_boundary = [_phase_edge("WK-EXE-06", "implementation", "BOOTSTRAP_TRUST_READY")]
    if root_task.get("bootstrap_predecessors") != expected_boundary:
        raise ValidationFailure("bootstrap substitution or boundary mismatch")
    nodes, edges, order = _phase_projection(graph)
    if len(nodes) != 286 or len(order) != 286:
        raise ValidationFailure("phase materialization drift or cycle")
    positions = {node: index for index, node in enumerate(order)}
    if any(positions[edge["source"]] >= positions[edge["target"]] for edge in edges):
        raise ValidationFailure("phase forward contradiction")
    rows = {row["task_id"]: row for row in io_tasks}
    receipt = "docs/contracts/release/external-capability-receipt.v1.schema.json"
    root_paths = {row["locator"]: row for row in rows["V1-000A"]["paths"]}
    v1004_paths = {row["locator"]: row for row in rows["V1-004"]["paths"]}
    if (
        root_paths.get(receipt, {}).get("output_owner") != "V1-000A"
        or root_paths[receipt].get("availability_phase") != "implementation"
        or v1004_paths.get(receipt, {}).get("producer") != "V1-000A"
        or v1004_paths[receipt].get("output_owner") is not None
    ):
        raise ValidationFailure("external receipt schema ownership mismatch")
    all_io_rows = [*task_io.get("bootstrap_tasks", []), *io_tasks]
    owned_outputs = {
        (row["task_id"], path["locator"])
        for row in all_io_rows for path in row["paths"]
        if path.get("output_owner") == row["task_id"] and path.get("kind") != "external"
    }
    catalog_outputs = {
        (row["task_id"], row["locator"])
        for row in generation.get("local_output_catalog", {}).get("rows", [])
    }
    if catalog_outputs != owned_outputs:
        raise ValidationFailure("local output catalog ownership closure mismatch")
    for row in io_tasks:
        for command in row["commands"]:
            phase = command.get("execution_phase")
            required = command.get("required_capability_ids")
            if phase not in {"implementation", "evidence"} or not isinstance(required, list):
                raise ValidationFailure("command phase binding absent")
            if phase == "implementation" and required:
                raise ValidationFailure("capability leaked into local authoring")
        for path in row["paths"]:
            if path["locator"] in {"t", "tetra"}:
                raise ValidationFailure("historical orphan locator leaked into successor")
            if path.get("availability_phase") not in {"implementation", "evidence"}:
                raise ValidationFailure("output availability phase absent")
            if path.get("consumption_phase") not in {"implementation", "evidence"}:
                raise ValidationFailure("output consumption phase absent")
    policy = generation.get("transition_policy", {})
    if policy.get("scheduler_only") is not True or policy.get("monotonic_within_attempt") is not True:
        raise ValidationFailure("non-scheduler or backward transition enabled")
    if policy.get("retry_requires_new_attempt_id") is not True or policy.get("preserve_prior_receipts") is not True:
        raise ValidationFailure("attempt reuse or receipt loss enabled")
    promotion = generation.get("promotion_policy", {})
    if (
        promotion.get("require_implementation_done") is not True
        or promotion.get("require_evidence_accepted_ancestors") is not True
        or promotion.get("fixtures_are_test_only") is not True
        or promotion.get("local_only_promotion_forbidden") is not True
    ):
        raise ValidationFailure("local-only or fixture promotion enabled")
    modules = generation.get("proof_modules", {})
    for contract in modules.get("proof_contracts", []):
        expected = "implementation" if contract["task_id"].startswith("WK-") else "evidence"
        if contract.get("execution_phase") != expected:
            raise ValidationFailure("proof role leaked across phases")
    capabilities = generation.get("capabilities", {})
    for capability in capabilities.get("capabilities", []):
        if capability.get("execution_phase") != "evidence":
            raise ValidationFailure("capability registry permits local binding")
        bindings = capability.get("command_bindings")
        if not isinstance(bindings, list) or any(row.get("phase") != "evidence" for row in bindings):
            raise ValidationFailure("capability command binding mismatch")
        if capability.get("capability_id") == "CAP-NATIVE-SOURCE-CAPTURE-V1":
            command_ids = {row.get("command_id") for row in bindings}
            if command_ids != {"V1-000A.tdd.1", "V1-000A.tdd.2"}:
                raise ValidationFailure("native source lease escaped capture commands")


def _validate_output_bytes(root: Path, outputs: dict[str, bytes]) -> None:
    if tuple(outputs) != OUTPUT_ORDER:
        raise ValidationFailure("partial or reordered successor generation")
    manifest = json.loads(outputs[ACTIVE_POINTER])
    rows = manifest.get("content_rows")
    if not isinstance(rows, list) or len(rows) != len(OUTPUT_ORDER) - 1:
        raise ValidationFailure("active manifest closure is partial")
    for path, row in zip(OUTPUT_ORDER[:-1], rows, strict=True):
        if row["path"] != path or row["sha256"] != hashlib.sha256(outputs[path]).hexdigest():
            raise ValidationFailure(f"mixed or stale successor member: {path}")
    source_rows = manifest.get("source_rows")
    if not isinstance(source_rows, list) or len(source_rows) != len(SOURCE_PATHS):
        raise ValidationFailure("renderer source closure is partial")
    for path, row in zip(SOURCE_PATHS, source_rows, strict=True):
        payload = (root / path).read_bytes()
        if (
            row.get("path") != path
            or row.get("bytes_u64") != str(len(payload))
            or row.get("sha256") != hashlib.sha256(payload).hexdigest()
        ):
            raise ValidationFailure(f"renderer source binding drift: {path}")
    if outputs[ACTIVE_POINTER] != _json_bytes(manifest, canonical=True):
        raise ValidationFailure("active pointer is not canonical JSON")


def run(root: Path, *, write: bool) -> dict[str, Any]:
    root = root.resolve(strict=True)
    outputs = _render_outputs(root)
    _validate_output_bytes(root, outputs)
    if not write:
        stale = [path for path, data in outputs.items() if not (root / path).is_file() or (root / path).read_bytes() != data]
        if stale:
            raise ValidationFailure("authoritative successor differs: " + ", ".join(stale))
        validate_generation(root, load_generation(root))
        return {"mode": "check", "status": "current", "output_count": len(outputs)}
    journal = root / JOURNAL
    if journal.exists():
        raise ValidationFailure("pending successor transaction requires manual audit")
    stage = Path(tempfile.mkdtemp(prefix=".product-orchestration-stage-", dir=root / ".workflow"))
    backups = stage / "backups"
    backups.mkdir()
    published: list[str] = []
    try:
        for path, data in outputs.items():
            target = stage / "outputs" / path
            target.parent.mkdir(parents=True, exist_ok=True)
            target.write_bytes(data)
        staged_generation = {
            "task_graph": json.loads(outputs[OUTPUT_ORDER[1]]),
            "task_io": json.loads(outputs[OUTPUT_ORDER[2]]),
            "capabilities": json.loads(outputs[OUTPUT_ORDER[3]]),
            "evidence": json.loads(outputs[OUTPUT_ORDER[4]]),
            "proof_modules": json.loads(outputs[OUTPUT_ORDER[5]]),
            "proof_cases": json.loads(outputs[OUTPUT_ORDER[6]]),
            "invalidation": json.loads(outputs[OUTPUT_ORDER[7]]),
            "coverage": json.loads(outputs[OUTPUT_ORDER[8]]),
            "local_output_catalog": json.loads(outputs[OUTPUT_ORDER[12]]),
            "transition_policy": json.loads(outputs[ACTIVE_POINTER])["transition_policy"],
            "promotion_policy": json.loads(outputs[ACTIVE_POINTER])["promotion_policy"],
        }
        validate_generation(root, staged_generation)
        journal.write_bytes(_json_bytes({
            "schema": "tetra.v1.product-orchestration-transaction.v1",
            "state": "PREPARED", "output_order": list(OUTPUT_ORDER),
            "active_pointer": ACTIVE_POINTER,
        }, canonical=True))
        for index, path in enumerate(OUTPUT_ORDER):
            destination = root / path
            if destination.exists():
                backup = backups / str(index)
                backup.write_bytes(destination.read_bytes())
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
    parser = argparse.ArgumentParser(description="Product Orchestration successor renderer")
    modes = parser.add_mutually_exclusive_group()
    modes.add_argument("--check", action="store_true")
    modes.add_argument("--write", action="store_true")
    options = parser.parse_args(arguments)
    try:
        result = run(Path(__file__).resolve().parents[2], write=options.write)
    except ValidationFailure as error:
        print(f"product-orchestration: {error}", file=os.sys.stderr)
        return 1
    print(json.dumps(result, sort_keys=True))
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
