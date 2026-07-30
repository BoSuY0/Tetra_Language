#!/usr/bin/env python3
"""Product Orchestration V20 output-phase successor checks."""

from __future__ import annotations

import hashlib
import importlib.util
import json
from pathlib import Path
import subprocess
import sys
import unittest


ROOT = Path(__file__).resolve().parents[3]
MODULE = ROOT / "scripts/release/v1_0/product_orchestration_v20.py"
VALIDATOR = ROOT / "scripts/release/v1_0/validate-v1-roadmap-v20.py"
V19_MANIFEST = ROOT / "docs/contracts/release/v1-authority-manifest.v19.json"
V19_MANIFEST_SHA256 = (
    "8676c0b0748f306f91d75ff77bd39e1470c9feeb44f9b59e60c9619b2d23805c"
)
TOOLCHAIN_LOCK = "docs/release/v1_0/toolchain-lock.v2.json"


def load_module():
    spec = importlib.util.spec_from_file_location(
        "product_orchestration_v20", MODULE
    )
    if spec is None or spec.loader is None:
        raise AssertionError("V20 renderer is unavailable")
    module = importlib.util.module_from_spec(spec)
    sys.modules[spec.name] = module
    spec.loader.exec_module(module)
    return module


class ProductOrchestrationV20SuccessorTest(unittest.TestCase):
    def test_v19_predecessor_bytes_are_immutable(self):
        self.assertEqual(
            hashlib.sha256(V19_MANIFEST.read_bytes()).hexdigest(),
            V19_MANIFEST_SHA256,
        )

    def test_v20_moves_toolchain_lock_gate_to_v1_003_evidence(self):
        module = load_module()
        generation = module.load_generation(ROOT)
        module.validate_generation(ROOT, generation)
        graph = {
            row["id"]: row for row in generation["task_graph"]["tasks"]
        }
        task_io = {
            row["task_id"]: row for row in generation["task_io"]["tasks"]
        }
        implementation_gate = {
            "task_id": "V1-000",
            "phase": "evidence",
            "required_outcome": "DONE",
        }
        evidence_gate = {
            "task_id": "V1-000",
            "phase": "evidence",
            "required_outcome": "DONE",
        }
        self.assertNotIn(
            implementation_gate,
            graph["V1-003"]["implementation_predecessors"],
        )
        self.assertIn(
            evidence_gate,
            graph["V1-003"]["evidence_predecessors"],
        )
        lock_rows = [
            row
            for row in task_io["V1-003"]["paths"]
            if row["locator"] == TOOLCHAIN_LOCK
        ]
        self.assertEqual(len(lock_rows), 1)
        self.assertEqual(lock_rows[0]["availability_phase"], "evidence")
        self.assertEqual(lock_rows[0]["consumption_phase"], "evidence")
        self.assertEqual(lock_rows[0]["producer"], "V1-000")
        self.assertEqual(lock_rows[0]["access"], "read")

    def test_v20_phase_projection_contains_only_causal_lock_edge(self):
        module = load_module()
        generation = module.load_generation(ROOT)
        edges = generation["invalidation"]["phase_edges"]
        self.assertNotIn(
            {
                "source": "V1-000#evidence",
                "target": "V1-003#implementation",
                "required_outcome": "DONE",
            },
            edges,
        )
        self.assertIn(
            {
                "source": "V1-000#evidence",
                "target": "V1-003#evidence",
                "required_outcome": "DONE",
            },
            edges,
        )
        self.assertEqual(generation["invalidation"]["phase_cycle_count"], 0)
        self.assertEqual(generation["invalidation"]["phase_node_count"], 286)

    def test_v1_003_implementation_remains_local_and_capability_free(self):
        module = load_module()
        generation = module.load_generation(ROOT)
        graph = {
            row["id"]: row for row in generation["task_graph"]["tasks"]
        }
        task_io = {
            row["task_id"]: row for row in generation["task_io"]["tasks"]
        }
        self.assertEqual(
            graph["V1-003"]["implementation_external_requirements"], []
        )
        implementation_commands = [
            row
            for row in task_io["V1-003"]["commands"]
            if row["execution_phase"] == "implementation"
        ]
        self.assertTrue(implementation_commands)
        self.assertTrue(
            all(not row["required_capability_ids"] for row in implementation_commands)
        )
        self.assertTrue(
            all(
                TOOLCHAIN_LOCK not in " ".join(row["argv"])
                for row in implementation_commands
            )
        )

    def test_v20_preserves_public_ids_and_dynamic_host_v2(self):
        module = load_module()
        generation = module.load_generation(ROOT)
        graph = generation["task_graph"]
        self.assertEqual(len(graph["tasks"]), 140)
        self.assertEqual(len(graph["bootstrap_tasks"]), 6)
        capabilities = {
            row["capability_id"]
            for row in generation["capabilities"]["capabilities"]
        }
        self.assertIn("CAP-NATIVE-BOOTSTRAP-HOST-PAIR-V2", capabilities)
        self.assertNotIn("CAP-NATIVE-BOOTSTRAP-HOST-PAIR-V1", capabilities)
        self.assertFalse(
            (
                ROOT
                / "docs/release/v1_0/toolchain-lock.v2.json"
            ).exists()
        )

    def test_v20_validator_reports_local_authoring_frontier(self):
        completed = subprocess.run(
            [sys.executable, str(VALIDATOR), "--check"],
            cwd=ROOT,
            check=False,
            text=True,
            capture_output=True,
        )
        self.assertEqual(
            completed.returncode, 0, completed.stdout + completed.stderr
        )
        report = json.loads(completed.stdout)
        self.assertEqual(report["status"], "PASS")
        self.assertEqual(report["product_task_count"], 140)
        self.assertEqual(report["bootstrap_task_count"], 6)
        self.assertEqual(report["phase_cycle_count"], 0)
        self.assertIn(
            "V1-003#implementation",
            report["repository_local_phase_ids"],
        )
        self.assertEqual(report["fabricated_toolchain_lock_count"], 0)

    def test_active_pointer_is_complete_and_published_last(self):
        module = load_module()
        self.assertEqual(module.ACTIVE_POINTER, module.OUTPUT_ORDER[-1])
        manifest = json.loads((ROOT / module.ACTIVE_POINTER).read_text())
        self.assertEqual(manifest["manifest_version"], 20)
        self.assertEqual(manifest["generation"], "product-orchestration-v20")
        self.assertEqual(manifest["predecessor"]["path"], module.V19_POINTER)
        self.assertEqual(
            manifest["predecessor"]["sha256"], V19_MANIFEST_SHA256
        )
        self.assertEqual(
            [row["path"] for row in manifest["content_rows"]],
            list(module.OUTPUT_ORDER[:-1]),
        )

    def test_v20_cascades_direct_authority_bindings(self):
        module = load_module()
        generation = module.load_generation(ROOT)
        self.assertEqual(
            generation["task_graph"]["schema"],
            "tetra.v1.roadmap.task-graph.v20",
        )
        self.assertEqual(
            generation["task_io"]["schema"],
            "tetra.v1.roadmap.task-io.v20",
        )
        encoded = json.dumps(generation, sort_keys=True)
        self.assertNotIn("v1-roadmap-task-graph.v19.json", encoded)
        self.assertNotIn("v1-roadmap-task-io.v19.json", encoded)
        manifest = json.loads((ROOT / module.ACTIVE_POINTER).read_text())
        source_paths = {row["path"] for row in manifest["source_rows"]}
        self.assertIn(
            "scripts/release/v1_0/product_orchestration_v20.py",
            source_paths,
        )
        self.assertIn(
            "tools/scriptstest/release_v10/"
            "product_orchestration_v20_successor_test.py",
            source_paths,
        )

    def test_v20_rejects_partial_or_stale_generation(self):
        module = load_module()
        outputs = module._render_outputs(ROOT)
        partial = dict(outputs)
        partial.pop(module.OUTPUT_ORDER[0])
        with self.assertRaises(module.ValidationFailure):
            module._validate_output_bytes(ROOT, partial)
        stale = dict(outputs)
        stale[module.OUTPUT_ORDER[1]] += b"\n"
        with self.assertRaises(module.ValidationFailure):
            module._validate_output_bytes(ROOT, stale)


if __name__ == "__main__":
    unittest.main()
