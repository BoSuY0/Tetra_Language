#!/usr/bin/env python3
"""Product Orchestration V42 V1-041P W2-cap successor checks."""

from __future__ import annotations

import importlib.util
import json
from pathlib import Path
import subprocess
import sys
import unittest


ROOT = Path(__file__).resolve().parents[3]
MODULE = ROOT / "scripts/release/v1_0/product_orchestration_v42.py"
VALIDATOR = ROOT / "scripts/release/v1_0/validate-v1-roadmap-v42.py"
V41_TASK_GRAPH = ROOT / "docs/contracts/release/v1-roadmap-task-graph.v41.json"
V41_TASK_IO = ROOT / "docs/contracts/release/v1-roadmap-task-io.v41.json"
V2_DECISION = ROOT / "docs/architecture/seccomp_policy_compiler_v2.md"
SUCCESSOR = ROOT / "docs/architecture/seccomp_policy_compiler_v2_w2_cap_successor_v1.md"


def load_module():
    spec = importlib.util.spec_from_file_location("product_orchestration_v42", MODULE)
    if spec is None or spec.loader is None:
        raise AssertionError("V42 renderer is unavailable")
    module = importlib.util.module_from_spec(spec)
    sys.modules[spec.name] = module
    spec.loader.exec_module(module)
    return module


def io_task(container, task_id):
    return next(row for row in container["tasks"] if row["task_id"] == task_id)


def graph_task(container, task_id):
    return next(row for row in container["tasks"] if row["id"] == task_id)


class ProductOrchestrationV42V1041PW2CapSuccessorTest(unittest.TestCase):
    def test_v41_reproduces_the_unreachable_w2_cap(self):
        decision = V2_DECISION.read_text(encoding="utf-8")
        successor = SUCCESSOR.read_text(encoding="utf-8")
        task_graph = json.loads(V41_TASK_GRAPH.read_text(encoding="utf-8"))
        task_io = json.loads(V41_TASK_IO.read_text(encoding="utf-8"))
        self.assertIn("B0=3072 C1=2048 W2=1024 R2=1536", decision)
        self.assertIn("W2 instruction cap: 1024 -> 2048", successor)
        self.assertNotIn(
            "E:" + str(SUCCESSOR.relative_to(ROOT)),
            graph_task(task_graph, "V1-041P")["authored_task_detail"]["files"],
        )
        self.assertFalse(
            any(
                row["locator"] == str(SUCCESSOR.relative_to(ROOT))
                for row in io_task(task_io, "V1-041P")["paths"]
            )
        )

    def test_v42_binds_the_active_successor_without_relabeling_v2(self):
        module = load_module()
        generation = module.load_generation(ROOT)
        module.validate_generation(ROOT, generation)
        successor_path = str(SUCCESSOR.relative_to(ROOT))
        graph = graph_task(generation["task_graph"], "V1-041P")
        self.assertIn("E:" + successor_path, graph["authored_task_detail"]["files"])
        path = next(
            row for row in io_task(generation["task_io"], "V1-041P")["paths"]
            if row["locator"] == successor_path
        )
        self.assertEqual(path["access"], "read")
        self.assertEqual(path["producer"], "authority-baseline")
        self.assertTrue(
            any("W2 cap" in row and "2048" in row
                for row in io_task(generation["task_io"], "V1-041P")["negative_tests"])
        )

    def test_v42_invalidates_the_full_v1_041p_implementation_closure(self):
        module = load_module()
        generation = module.load_generation(ROOT)
        successor = generation["invalidation"]["authority_successor_invalidation"]
        self.assertEqual(successor["owner_task_id"], "V1-100")
        self.assertEqual(successor["source_phase_id"], "V1-041P#implementation")
        self.assertEqual(successor["next_ready_phase_id"], "V1-041P#implementation")
        self.assertEqual(successor["superseded_instruction_cap"], 1024)
        self.assertEqual(successor["active_instruction_cap"], 2048)
        self.assertEqual(successor["observed_full_instruction_count"], 1706)
        self.assertEqual(successor["observed_reduced_instruction_count"], 1234)
        invalidated = set(successor["invalidated_phase_ids"])
        self.assertIn("V1-041P#implementation", invalidated)
        self.assertIn("V1-041P#evidence", invalidated)
        for retained in (
            "V1-000#implementation",
            "V1-100#implementation",
            "V1-032R#implementation",
            "V1-101T#implementation",
            "V1-040#implementation",
            "V1-060#implementation",
        ):
            self.assertNotIn(retained, invalidated)

    def test_v42_renderer_and_validator_are_current(self):
        for argv in (
            [sys.executable, str(MODULE), "--check"],
            [sys.executable, str(VALIDATOR), "--check"],
        ):
            completed = subprocess.run(
                argv, cwd=ROOT, check=False, text=True, capture_output=True
            )
            self.assertEqual(completed.returncode, 0, completed.stdout + completed.stderr)


if __name__ == "__main__":
    unittest.main()
