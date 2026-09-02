#!/usr/bin/env python3
"""Product Orchestration V89 seccomp C1/R2 cap checks."""

from __future__ import annotations

import copy
import hashlib
import importlib.util
import json
from pathlib import Path
import sys
import unittest


ROOT = Path(__file__).resolve().parents[3]
MODULE = ROOT / "scripts/release/v1_0/product_orchestration_v89.py"
V88_MANIFEST = ROOT / "docs/contracts/release/v1-authority-manifest.v88.json"
V88_MANIFEST_SHA256 = (
    "e2ce268fb7d9f67cbe6059d26eec637b994caf390edd06498851393de4e5710f"
)
V88_TASK_GRAPH = ROOT / "docs/contracts/release/v1-roadmap-task-graph.v88.json"
V88_TASK_IO = ROOT / "docs/contracts/release/v1-roadmap-task-io.v88.json"
ACTIVE_R2_SUCCESSOR = (
    ROOT / "docs/architecture/seccomp_policy_compiler_v2_r2_cap_successor_v1.md"
)
TASK_ID = "V1-042S"
SUCCESSOR = (
    "docs/architecture/"
    "seccomp_policy_compiler_v2_c1_r2_cap_successor_v1.md"
)


def load_module():
    if not MODULE.is_file():
        raise AssertionError("V89 seccomp C1/R2 cap renderer is unavailable")
    spec = importlib.util.spec_from_file_location(
        "product_orchestration_v89", MODULE
    )
    if spec is None or spec.loader is None:
        raise AssertionError("V89 seccomp C1/R2 cap renderer is unavailable")
    module = importlib.util.module_from_spec(spec)
    sys.modules[spec.name] = module
    spec.loader.exec_module(module)
    return module


def io_task(container):
    return next(row for row in container["tasks"] if row["task_id"] == TASK_ID)


def graph_task(container):
    return next(row for row in container["tasks"] if row["id"] == TASK_ID)


class ProductOrchestrationV89SeccompC1R2CapTest(unittest.TestCase):
    def test_v88_is_immutable_and_retains_the_impossible_2048_caps(self):
        self.assertEqual(
            hashlib.sha256(V88_MANIFEST.read_bytes()).hexdigest(),
            V88_MANIFEST_SHA256,
        )
        r2 = ACTIVE_R2_SUCCESSOR.read_text(encoding="utf-8")
        self.assertIn(
            "B0=3072 C1=2048 W2=2048 R2=2048",
            r2,
        )

        graph = json.loads(V88_TASK_GRAPH.read_text(encoding="utf-8"))
        task_io = json.loads(V88_TASK_IO.read_text(encoding="utf-8"))
        self.assertNotIn(
            "E:" + SUCCESSOR,
            graph_task(graph)["authored_task_detail"]["files"],
        )
        self.assertNotIn(
            SUCCESSOR,
            {row["locator"] for row in io_task(task_io)["paths"]},
        )

    def test_v89_adds_only_the_exact_3072_c1_r2_successor(self):
        module = load_module()
        generation = module.load_generation(ROOT)
        module.validate_generation(ROOT, generation)
        module.validate_c1_r2_cap_successor(ROOT)

        self.assertEqual(
            module.INSTRUCTION_CAPS,
            {
                "B0": 3072,
                "C1": 3072,
                "W2": 2048,
                "R2": 3072,
                "H0": 4096,
                "H1": 4096,
                "H2": 4096,
                "H3": 4096,
            },
        )
        self.assertEqual(module.C7_DYNAMIC_NODE_LOWER_BOUND, 653)
        self.assertEqual(module.C7_FACTORED_INSTRUCTION_COUNT, 3010)

        detail = graph_task(generation["task_graph"])["authored_task_detail"]
        self.assertIn("E:" + SUCCESSOR, detail["files"])
        paths = {
            row["locator"]: row for row in io_task(generation["task_io"])["paths"]
        }
        self.assertIn(SUCCESSOR, paths)

    def test_v89_recomputes_proof_and_exact_invalidation_closure(self):
        module = load_module()
        generation = module.load_generation(ROOT)
        module.validate_generation(ROOT, generation)
        predecessor = module._V88.load_generation(ROOT)
        self.assertEqual(
            generation["proof_cases"]["expanded_case_count"],
            predecessor["proof_cases"]["expanded_case_count"] + 3,
        )
        report = module.readiness_report(ROOT, generation)
        self.assertEqual(report["next_ready_phase"], "V1-042S#implementation")
        self.assertEqual(report["invalidated_phase_count"], 178)
        self.assertEqual(report["ready_phase_count"], 1)

    def test_v89_rejects_partial_or_widened_instruction_cap_authority(self):
        module = load_module()
        generation = module.load_generation(ROOT)
        broken = copy.deepcopy(generation)
        task = io_task(broken["task_io"])
        task["paths"] = [
            row for row in task["paths"] if row["locator"] != SUCCESSOR
        ]
        with self.assertRaises(module.ValidationFailure):
            module.validate_generation(ROOT, broken)

        successor_text = (ROOT / SUCCESSOR).read_text(encoding="utf-8")
        widened = successor_text.replace("C1_3072", "C1_3073")
        self.assertNotEqual(successor_text, widened)
        with self.assertRaises(module.ValidationFailure):
            module.validate_c1_r2_cap_successor(ROOT, widened)


if __name__ == "__main__":
    unittest.main()
