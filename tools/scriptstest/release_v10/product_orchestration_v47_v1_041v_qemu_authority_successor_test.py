#!/usr/bin/env python3
"""Product Orchestration V47 V1-041V QEMU authority successor checks."""

from __future__ import annotations

import copy
import hashlib
import importlib.util
import json
from pathlib import Path
import subprocess
import unittest


ROOT = Path(__file__).resolve().parents[3]
V46_MANIFEST = ROOT / "docs/contracts/release/v1-authority-manifest.v46.json"
V46_MANIFEST_SHA256 = (
    "bf0b04e66b9343c6575a669de7a699b3b9de0820fe87ee68e5a5efd170c82726"
)
MODULE = ROOT / "scripts/release/v1_0/product_orchestration_v47.py"
VALIDATOR = ROOT / "scripts/release/v1_0/validate-v1-roadmap-v47.py"
TASK_ID = "V1-041V"
CAPABILITY_ID = "CAP-A8-QEMU-11-0-2-TCG-V1"
SOURCE_PHASE = "V1-041V#implementation"
SUCCESSOR = "docs/architecture/linux_trace_isolation_runtime_successor_v1.md"
NATIVE_AUTHORITY = "docs/architecture/native_toolchain_capsule_v17.md"
BACKEND_REGISTRY = "docs/release/v1_0/bootstrap-vmm-backend-registry.v1.json"
QEMU_PATCH = (
    "tools/native-bootstrap/patches/qemu/"
    "0001-bootstrap-deterministic-machine-v1.patch"
)


def load_module():
    if not MODULE.is_file():
        raise AssertionError("V47 renderer is unavailable")
    spec = importlib.util.spec_from_file_location(
        "product_orchestration_v47", MODULE
    )
    if spec is None or spec.loader is None:
        raise AssertionError("V47 renderer is unavailable")
    module = importlib.util.module_from_spec(spec)
    spec.loader.exec_module(module)
    return module


def graph_task(container):
    return next(row for row in container["tasks"] if row["id"] == TASK_ID)


def io_task(container):
    return next(row for row in container["tasks"] if row["task_id"] == TASK_ID)


def descendants(nodes, edges, order, source):
    adjacency = {}
    for edge in edges:
        adjacency.setdefault(edge["source"], []).append(edge["target"])
    seen = {source}
    stack = [source]
    while stack:
        current = stack.pop()
        for target in adjacency.get(current, []):
            if target not in seen:
                seen.add(target)
                stack.append(target)
    return [node for node in order if node in seen]


class ProductOrchestrationV47V1041VQEMUAuthoritySuccessorTest(
    unittest.TestCase
):
    def test_v46_predecessor_bytes_are_immutable(self):
        self.assertEqual(
            hashlib.sha256(V46_MANIFEST.read_bytes()).hexdigest(),
            V46_MANIFEST_SHA256,
        )

    def test_v46_reproduces_missing_qemu_authority(self):
        graph = json.loads(
            (ROOT / "docs/contracts/release/v1-roadmap-task-graph.v46.json")
            .read_text(encoding="utf-8")
        )
        task_io = json.loads(
            (ROOT / "docs/contracts/release/v1-roadmap-task-io.v46.json")
            .read_text(encoding="utf-8")
        )
        capabilities = json.loads(
            (ROOT / "docs/contracts/release/v1-external-capabilities.v45.json")
            .read_text(encoding="utf-8")
        )
        graph_row = graph_task(graph)
        io_row = io_task(task_io)
        integration = next(
            row for row in io_row["commands"]
            if row["id"] == "V1-041V.integration.0"
        )
        self.assertIn("A8-pinned network-denied QEMU", " ".join(
            graph_row["authored_task_detail"]["implement"]
        ))
        self.assertNotIn(
            "TD-010F-A8-PRODUCT-CAPSULE-V17", graph_row["decisions"]
        )
        self.assertEqual(graph_row["evidence_external_requirements"], [])
        self.assertNotIn("--qemu", integration["argv"])
        self.assertEqual(integration["required_capability_ids"], [])
        self.assertFalse(any(
            row["capability_id"] == CAPABILITY_ID
            for row in capabilities["capabilities"]
        ))

    def test_v47_binds_exact_qemu_authority_and_capability(self):
        module = load_module()
        generation = module.load_generation(ROOT)
        module.validate_generation(ROOT, generation)
        graph_row = graph_task(generation["task_graph"])
        io_row = io_task(generation["task_io"])
        paths = {row["locator"]: row for row in io_row["paths"]}
        integration = next(
            row for row in io_row["commands"]
            if row["id"] == "V1-041V.integration.0"
        )

        self.assertIn("V1-000H", graph_row["hard_predecessors"])
        self.assertIn(
            "TD-010F-A8-PRODUCT-CAPSULE-V17", graph_row["decisions"]
        )
        self.assertEqual(
            graph_row["evidence_external_requirements"], [CAPABILITY_ID]
        )
        self.assertEqual(graph_row["external_requirements"], [CAPABILITY_ID])
        for locator in (
            SUCCESSOR,
            NATIVE_AUTHORITY,
            BACKEND_REGISTRY,
            QEMU_PATCH,
            "docs/contracts/release/external-capability-receipt.v1.schema.json",
            CAPABILITY_ID,
        ):
            self.assertIn(locator, paths)
        self.assertEqual(paths[CAPABILITY_ID]["kind"], "external")
        self.assertEqual(
            integration["required_capability_ids"], [CAPABILITY_ID]
        )
        self.assertEqual(
            integration["argv"][integration["argv"].index("--qemu") + 1],
            "${TETRA_QEMU_X86_64}",
        )
        self.assertEqual(
            integration["argv"][
                integration["argv"].index("--capability-receipt") + 1
            ],
            "${TETRA_QEMU_CAPABILITY_RECEIPT}",
        )
        self.assertIn(
            "capability:" + CAPABILITY_ID, io_row["phase_locks"]["evidence"]
        )

        capability = next(
            row for row in generation["capabilities"]["capabilities"]
            if row["capability_id"] == CAPABILITY_ID
        )
        self.assertEqual(capability["consumers"], [TASK_ID])
        self.assertEqual(capability["profile_input"], SUCCESSOR)
        self.assertEqual(
            capability["command_bindings"],
            [{
                "task_id": TASK_ID,
                "phase": "evidence",
                "command_id": "V1-041V.integration.0",
            }],
        )
        self.assertEqual(
            set(capability["credential_names"]),
            {"TETRA_QEMU_CAPABILITY_RECEIPT", "TETRA_QEMU_X86_64"},
        )

    def test_v47_closes_disabled_surface_outcome_semantics(self):
        module = load_module()
        generation = module.load_generation(ROOT)
        detail = graph_task(generation["task_graph"])["authored_task_detail"]
        self.assertIn("ABSENT_BY_PINNED_CONFIG", detail["done"])
        self.assertIn("compiled enabled", detail["done"])
        self.assertIn("ENOSYS", detail["forbidden"])
        self.assertIn("ENOENT", detail["forbidden"])
        self.assertIn("QEMU is not hardware qualification", detail["done"])

    def test_v47_validator_rejects_qemu_binding_regression(self):
        module = load_module()
        generation = module.load_generation(ROOT)
        mutations = []

        candidate = copy.deepcopy(generation)
        graph_task(candidate["task_graph"])[
            "evidence_external_requirements"
        ] = []
        mutations.append(candidate)

        candidate = copy.deepcopy(generation)
        command = next(
            row for row in io_task(candidate["task_io"])["commands"]
            if row["id"] == "V1-041V.integration.0"
        )
        command["argv"][command["argv"].index("${TETRA_QEMU_X86_64}")] = (
            "qemu-system-x86_64"
        )
        mutations.append(candidate)

        candidate = copy.deepcopy(generation)
        next(
            row for row in candidate["capabilities"]["capabilities"]
            if row["capability_id"] == CAPABILITY_ID
        )["receipt_binding"].remove("qemu_executable_sha256")
        mutations.append(candidate)

        candidate = copy.deepcopy(generation)
        graph_task(candidate["task_graph"])["authored_task_detail"]["done"] = (
            "Every forbidden operation returns EPERM."
        )
        mutations.append(candidate)

        for candidate in mutations:
            with self.assertRaises(module.ValidationFailure):
                module.validate_generation(ROOT, candidate)

    def test_v47_invalidates_exact_v1_041v_descendants(self):
        module = load_module()
        generation = module.load_generation(ROOT)
        nodes, edges, order = module._PHASE_PROJECTION(generation["task_graph"])
        expected = descendants(nodes, edges, order, SOURCE_PHASE)
        successor = generation["invalidation"][
            "authority_successor_invalidation"
        ]
        self.assertEqual(successor["source_phase_id"], SOURCE_PHASE)
        self.assertEqual(successor["next_ready_phase_id"], SOURCE_PHASE)
        self.assertEqual(successor["invalidated_phase_ids"], expected)
        self.assertEqual(successor["invalidated_phase_count"], len(expected))
        for retained in (
            "V1-041T#implementation",
            "V1-061#implementation",
            "V1-076A#implementation",
        ):
            self.assertNotIn(retained, expected)

    def test_v47_renderer_and_validator_are_current(self):
        module = load_module()
        self.assertEqual(module.run(ROOT, write=False)["status"], "current")
        completed = subprocess.run(
            ["python3", str(VALIDATOR), "--check"],
            cwd=ROOT,
            check=False,
            text=True,
            capture_output=True,
        )
        self.assertEqual(completed.returncode, 0, completed.stderr)
        report = json.loads(completed.stdout)
        self.assertEqual(report["status"], "PASS")
        self.assertEqual(report["repository_local_phase_ids"], [SOURCE_PHASE])
        self.assertEqual(report["proof_ref_mismatch_count"], 0)
        self.assertEqual(report["qemu_capability_id"], CAPABILITY_ID)


if __name__ == "__main__":
    unittest.main()
