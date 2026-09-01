#!/usr/bin/env python3
"""Product Orchestration V32 V1-100 actionlint-binding authority checks."""

from __future__ import annotations

import hashlib
import importlib.util
import json
from pathlib import Path
import subprocess
import sys
import unittest


ROOT = Path(__file__).resolve().parents[3]
MODULE = ROOT / "scripts/release/v1_0/product_orchestration_v32.py"
VALIDATOR = ROOT / "scripts/release/v1_0/validate-v1-roadmap-v32.py"
V31_MANIFEST = ROOT / "docs/contracts/release/v1-authority-manifest.v31.json"
V31_MANIFEST_SHA256 = (
    "856afc5e0fa1975515eba353787bb84faa944dc28ca20d7b814c9f9a0de5d157"
)
ACTIONLINT_BINDING = "TETRA_ACTIONLINT"


def load_module():
    spec = importlib.util.spec_from_file_location("product_orchestration_v32", MODULE)
    if spec is None or spec.loader is None:
        raise AssertionError("V32 renderer is unavailable")
    module = importlib.util.module_from_spec(spec)
    sys.modules[spec.name] = module
    spec.loader.exec_module(module)
    return module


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


class ProductOrchestrationV32V1100ActionlintAuthorityTest(unittest.TestCase):
    def test_v31_predecessor_bytes_are_immutable(self):
        self.assertEqual(
            hashlib.sha256(V31_MANIFEST.read_bytes()).hexdigest(),
            V31_MANIFEST_SHA256,
        )

    def test_v31_exposes_ambient_v1_100_implementation_actionlint(self):
        task_io = json.loads(
            (ROOT / "docs/contracts/release/v1-roadmap-task-io.v31.json").read_text()
        )
        task = next(row for row in task_io["tasks"] if row["task_id"] == "V1-100")
        command = next(row for row in task["commands"] if row["id"] == "V1-100.tdd.4")
        self.assertEqual(command["argv"], ["actionlint"])
        self.assertEqual(command["execution_phase"], "implementation")
        self.assertEqual(command["environment_refs"], [])

    def test_v32_binds_actionlint_and_preserves_local_implementation_frontier(self):
        module = load_module()
        generation = module.load_generation(ROOT)
        module.validate_generation(ROOT, generation)
        task_io = generation["task_io"]
        self.assertEqual(task_io["environment_bindings"][ACTIONLINT_BINDING], {
            "type": "absolute-path",
            "source": "typed-task-parameter",
            "required": True,
            "empty_allowed": False,
        })
        task = next(row for row in task_io["tasks"] if row["task_id"] == "V1-100")
        command = next(row for row in task["commands"] if row["id"] == "V1-100.tdd.4")
        self.assertEqual(command["argv"], ["${TETRA_ACTIONLINT}"])
        self.assertEqual(command["environment_refs"], [ACTIONLINT_BINDING])
        self.assertEqual(command["execution_phase"], "evidence")
        implementation = [
            row for row in task["commands"] if row["execution_phase"] == "implementation"
        ]
        self.assertEqual(
            [row["id"] for row in implementation],
            ["V1-100.implementation_producer.0", "V1-100.tdd.0", "V1-100.tdd.1"],
        )

    def test_v32_reopens_v1_100_and_only_its_descendant_closure(self):
        module = load_module()
        generation = module.load_generation(ROOT)
        module.validate_generation(ROOT, generation)
        successor = generation["invalidation"]["authority_successor_invalidation"]
        self.assertEqual(successor["owner_task_id"], "V1-100")
        self.assertEqual(successor["source_phase_id"], "V1-100#implementation")
        self.assertEqual(successor["next_ready_phase_id"], "V1-100#implementation")
        self.assertEqual(
            successor["observed_failure_code"],
            "AMBIENT_ACTIONLINT_UNAVAILABLE",
        )
        self.assertTrue(successor["prior_bootstrap_trust_reusable"])
        self.assertFalse(successor["prior_product_evidence_reusable"])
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
        self.assertIn("V1-100#implementation", successor["invalidated_phase_ids"])
        self.assertIn("V1-103#implementation", successor["invalidated_phase_ids"])

    def test_v32_validator_and_renderer_are_current(self):
        for command in (
            [sys.executable, str(MODULE), "--check"],
            [sys.executable, str(VALIDATOR), "--check"],
        ):
            completed = subprocess.run(
                command, cwd=ROOT, check=False, text=True, capture_output=True
            )
            self.assertEqual(completed.returncode, 0, completed.stdout + completed.stderr)

    def test_active_pointer_is_complete_and_published_last(self):
        module = load_module()
        self.assertEqual(module.ACTIVE_POINTER, module.OUTPUT_ORDER[-1])
        manifest = json.loads((ROOT / module.ACTIVE_POINTER).read_text())
        self.assertEqual(manifest["manifest_version"], 32)
        self.assertEqual(manifest["generation"], "product-orchestration-v32")
        self.assertEqual(manifest["predecessor"]["path"], module.V31_POINTER)
        self.assertEqual(manifest["predecessor"]["sha256"], V31_MANIFEST_SHA256)


if __name__ == "__main__":
    unittest.main()
