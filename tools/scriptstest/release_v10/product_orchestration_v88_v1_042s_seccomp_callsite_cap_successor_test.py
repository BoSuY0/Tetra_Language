#!/usr/bin/env python3
"""Product Orchestration V88 seccomp callsite-cap checks."""

from __future__ import annotations

import copy
import hashlib
import importlib.util
import json
from pathlib import Path
import sys
import unittest


ROOT = Path(__file__).resolve().parents[3]
MODULE = ROOT / "scripts/release/v1_0/product_orchestration_v88.py"
V87_MANIFEST = ROOT / "docs/contracts/release/v1-authority-manifest.v87.json"
V87_MANIFEST_SHA256 = (
    "66eb9d10dc3d83258f0eceb7a884856ef8784beb1d744c5957e27b6a82c4298d"
)
V87_TASK_GRAPH = ROOT / "docs/contracts/release/v1-roadmap-task-graph.v87.json"
V87_TASK_IO = ROOT / "docs/contracts/release/v1-roadmap-task-io.v87.json"
BASE_ARCHITECTURE = ROOT / "docs/architecture/seccomp_policy_compiler_v2.md"
TASK_ID = "V1-042S"
SUCCESSOR = (
    "docs/architecture/"
    "seccomp_policy_compiler_v2_callsite_cap_successor_v1.md"
)


def load_module():
    if not MODULE.is_file():
        raise AssertionError("V88 seccomp callsite-cap renderer is unavailable")
    spec = importlib.util.spec_from_file_location(
        "product_orchestration_v88", MODULE
    )
    if spec is None or spec.loader is None:
        raise AssertionError("V88 seccomp callsite-cap renderer is unavailable")
    module = importlib.util.module_from_spec(spec)
    sys.modules[spec.name] = module
    spec.loader.exec_module(module)
    return module


def io_task(container):
    return next(row for row in container["tasks"] if row["task_id"] == TASK_ID)


def graph_task(container):
    return next(row for row in container["tasks"] if row["id"] == TASK_ID)


class ProductOrchestrationV88SeccompCallsiteCapTest(unittest.TestCase):
    def test_v87_is_immutable_and_retains_the_impossible_256_cap(self):
        self.assertEqual(
            hashlib.sha256(V87_MANIFEST.read_bytes()).hexdigest(),
            V87_MANIFEST_SHA256,
        )
        base = BASE_ARCHITECTURE.read_text(encoding="utf-8")
        self.assertIn("callsites                          <= 256", base)

        graph = json.loads(V87_TASK_GRAPH.read_text(encoding="utf-8"))
        task_io = json.loads(V87_TASK_IO.read_text(encoding="utf-8"))
        self.assertNotIn(
            "E:" + SUCCESSOR,
            graph_task(graph)["authored_task_detail"]["files"],
        )
        self.assertNotIn(
            SUCCESSOR,
            {row["locator"] for row in io_task(task_io)["paths"]},
        )

    def test_v88_adds_only_the_exact_272_callsite_successor(self):
        module = load_module()
        generation = module.load_generation(ROOT)
        module.validate_generation(ROOT, generation)
        module.validate_callsite_cap_successor(ROOT)

        self.assertEqual(module.CALLSITE_CAP, 272)
        self.assertEqual(sum(module.CALLSITE_INVENTORY.values()), 272)
        self.assertEqual(
            module.CALLSITE_INVENTORY,
            {
                "C1_C4_BASE": 8,
                "C5_C7_TERMINAL_AND_BASE": 34,
                "C5_NON_MESSAGE": 73,
                "C6_NON_MESSAGE": 36,
                "C7_NON_MESSAGE": 112,
                "HOST": 9,
            },
        )

        detail = graph_task(generation["task_graph"])["authored_task_detail"]
        self.assertIn("E:" + SUCCESSOR, detail["files"])
        paths = {
            row["locator"]: row for row in io_task(generation["task_io"])["paths"]
        }
        self.assertIn(SUCCESSOR, paths)

    def test_v88_recomputes_proof_and_exact_invalidation_closure(self):
        module = load_module()
        generation = module.load_generation(ROOT)
        module.validate_generation(ROOT, generation)
        predecessor = module._V87.load_generation(ROOT)
        self.assertEqual(
            generation["proof_cases"]["expanded_case_count"],
            predecessor["proof_cases"]["expanded_case_count"] + 3,
        )
        report = module.readiness_report(ROOT, generation)
        self.assertEqual(report["next_ready_phase"], "V1-042S#implementation")
        self.assertEqual(report["invalidated_phase_count"], 178)
        self.assertEqual(report["ready_phase_count"], 1)

    def test_v88_rejects_partial_or_widened_callsite_cap_authority(self):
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
        widened = successor_text.replace("callsite_cap=272", "callsite_cap=273")
        self.assertNotEqual(successor_text, widened)
        with self.assertRaises(module.ValidationFailure):
            module.validate_callsite_cap_successor(ROOT, widened)


if __name__ == "__main__":
    unittest.main()
