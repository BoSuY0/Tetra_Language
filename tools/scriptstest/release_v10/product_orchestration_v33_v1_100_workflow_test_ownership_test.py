#!/usr/bin/env python3
"""Product Orchestration V33 V1-100 workflow-test ownership checks."""

from __future__ import annotations

import hashlib
import importlib.util
import json
from pathlib import Path
import subprocess
import sys
import unittest


ROOT = Path(__file__).resolve().parents[3]
MODULE = ROOT / "scripts/release/v1_0/product_orchestration_v33.py"
VALIDATOR = ROOT / "scripts/release/v1_0/validate-v1-roadmap-v33.py"
V32_MANIFEST = ROOT / "docs/contracts/release/v1-authority-manifest.v32.json"
V32_MANIFEST_SHA256 = (
    "3d1724d439e35207a8efe761bb95ef423a2c92d1c3f7d55d3ad3715b128fb55b"
)
WORKFLOW_TESTS = "tools/scriptstest/workflows"


def load_module():
    spec = importlib.util.spec_from_file_location("product_orchestration_v33", MODULE)
    if spec is None or spec.loader is None:
        raise AssertionError("V33 renderer is unavailable")
    module = importlib.util.module_from_spec(spec)
    sys.modules[spec.name] = module
    spec.loader.exec_module(module)
    return module


def task(container, task_id):
    return next(row for row in container["tasks"] if row["task_id"] == task_id)


def descendants(invalidation, source):
    adjacency = {}
    for edge in invalidation["phase_edges"]:
        adjacency.setdefault(edge["source"], []).append(edge["target"])
    seen = {source}
    stack = [source]
    while stack:
        node = stack.pop()
        for target in adjacency.get(node, []):
            if target not in seen:
                seen.add(target)
                stack.append(target)
    return [
        node for node in invalidation["phase_topological_order"] if node in seen
    ]


class ProductOrchestrationV33V1100WorkflowTestOwnershipTest(unittest.TestCase):
    def test_v32_predecessor_bytes_are_immutable(self):
        self.assertEqual(
            hashlib.sha256(V32_MANIFEST.read_bytes()).hexdigest(),
            V32_MANIFEST_SHA256,
        )

    def test_v32_reproduces_read_only_workflow_integration_tests(self):
        task_io = json.loads(
            (ROOT / "docs/contracts/release/v1-roadmap-task-io.v32.json").read_text()
        )
        row = next(
            item
            for item in task(task_io, "V1-100")["paths"]
            if item["locator"] == WORKFLOW_TESTS
        )
        self.assertEqual(row["role"], "existing_read")
        self.assertEqual(row["access"], "read")
        self.assertIsNone(row["output_owner"])

    def test_v33_assigns_workflow_test_updates_to_v1_100(self):
        module = load_module()
        generation = module.load_generation(ROOT)
        module.validate_generation(ROOT, generation)
        task_row = task(generation["task_io"], "V1-100")
        path_row = next(
            item for item in task_row["paths"] if item["locator"] == WORKFLOW_TESTS
        )
        self.assertEqual(path_row["role"], "existing_modify")
        self.assertEqual(path_row["access"], "read_write")
        self.assertEqual(path_row["output_owner"], "V1-100")
        self.assertEqual(
            path_row["producer_closure"], ["authority-baseline", "V1-100"]
        )
        self.assertIn(WORKFLOW_TESTS, task_row["declared_output_locators"])
        edge = next(
            item
            for item in task_row["command_output_edges"]
            if item["locator"] == WORKFLOW_TESTS
        )
        self.assertEqual(edge["producer_command_id"], "V1-100.implementation_producer.0")

    def test_v33_preserves_pinned_actionlint_evidence_binding(self):
        module = load_module()
        generation = module.load_generation(ROOT)
        module.validate_generation(ROOT, generation)
        task_row = task(generation["task_io"], "V1-100")
        command = next(
            row for row in task_row["commands"] if row["id"] == "V1-100.tdd.4"
        )
        self.assertEqual(command["argv"], ["${TETRA_ACTIONLINT}"])
        self.assertEqual(command["environment_refs"], ["TETRA_ACTIONLINT"])
        self.assertEqual(command["execution_phase"], "evidence")

    def test_v33_reopens_only_v1_100_descendants(self):
        module = load_module()
        generation = module.load_generation(ROOT)
        module.validate_generation(ROOT, generation)
        successor = generation["invalidation"]["authority_successor_invalidation"]
        self.assertEqual(successor["owner_task_id"], "V1-100")
        self.assertEqual(successor["source_phase_id"], "V1-100#implementation")
        self.assertEqual(successor["next_ready_phase_id"], "V1-100#implementation")
        self.assertEqual(
            successor["observed_failure_code"],
            "STALE_WORKFLOW_PIN_TEST_OWNERSHIP",
        )
        self.assertEqual(
            successor["invalidated_phase_ids"],
            descendants(generation["invalidation"], successor["source_phase_id"]),
        )
        for retained in (
            "V1-000#implementation",
            "V1-003#implementation",
            "V1-101#implementation",
            "V1-004#implementation",
        ):
            self.assertNotIn(retained, successor["invalidated_phase_ids"])

    def test_v33_validator_and_renderer_are_current(self):
        for command in (
            [sys.executable, str(MODULE), "--check"],
            [sys.executable, str(VALIDATOR), "--check"],
        ):
            completed = subprocess.run(
                command, cwd=ROOT, check=False, text=True, capture_output=True
            )
            self.assertEqual(completed.returncode, 0, completed.stdout + completed.stderr)

    def test_active_pointer_is_published_last(self):
        module = load_module()
        self.assertEqual(module.ACTIVE_POINTER, module.OUTPUT_ORDER[-1])
        manifest = json.loads((ROOT / module.ACTIVE_POINTER).read_text())
        self.assertEqual(manifest["manifest_version"], 33)
        self.assertEqual(manifest["generation"], "product-orchestration-v33")
        self.assertEqual(manifest["predecessor"]["path"], module.V32_POINTER)
        self.assertEqual(manifest["predecessor"]["sha256"], V32_MANIFEST_SHA256)


if __name__ == "__main__":
    unittest.main()
