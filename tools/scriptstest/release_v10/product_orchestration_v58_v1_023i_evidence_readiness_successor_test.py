#!/usr/bin/env python3
"""Product Orchestration V58 V1-023I evidence-readiness successor checks."""

from __future__ import annotations

import copy
import hashlib
import importlib.util
import json
from pathlib import Path
import subprocess
import sys
import unittest


ROOT = Path(__file__).resolve().parents[3]
MODULE = ROOT / "scripts/release/v1_0/product_orchestration_v58.py"
VALIDATOR = ROOT / "scripts/release/v1_0/validate-v1-roadmap-v58.py"
V57_MANIFEST = ROOT / "docs/contracts/release/v1-authority-manifest.v57.json"
V57_INVALIDATION = ROOT / "docs/contracts/release/v1-roadmap-invalidation-dag.v59.json"
V57_MANIFEST_SHA256 = (
    "ae7ae8499ea3e1c35d4fb6a6d6fb92062ac26599e2473227b60d400b0d48fc5b"
)
SOURCE_PHASE = "V1-023I#evidence"
WAITING_PREDECESSOR = "V1-023B#evidence"
NEXT_READY_PHASE = "V1-024#implementation"


def load_module():
    spec = importlib.util.spec_from_file_location("product_orchestration_v58", MODULE)
    if spec is None or spec.loader is None:
        raise AssertionError("V58 renderer is unavailable")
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
        for target in adjacency.get(stack.pop(), []):
            if target not in seen:
                seen.add(target)
                stack.append(target)
    return [
        node for node in invalidation["phase_topological_order"] if node in seen
    ]


class ProductOrchestrationV58V1023IEvidenceReadinessSuccessorTest(
    unittest.TestCase
):
    def test_v57_is_immutable_and_exposes_false_ready_evidence(self):
        self.assertEqual(
            hashlib.sha256(V57_MANIFEST.read_bytes()).hexdigest(),
            V57_MANIFEST_SHA256,
        )
        invalidation = json.loads(V57_INVALIDATION.read_text(encoding="utf-8"))
        successor = invalidation["authority_successor_invalidation"]
        self.assertEqual(successor["next_ready_phase_id"], SOURCE_PHASE)
        self.assertIn(
            {
                "source": WAITING_PREDECESSOR,
                "target": SOURCE_PHASE,
                "required_outcome": "DONE",
            },
            invalidation["phase_edges"],
        )
        for locator in (
            "reports/v1_0/memory/language-api.json",
            "reports/v1_0/memory/memrt-v2-contracts.json",
            "reports/v1_0/memory/memrt-v2-runtime.json",
        ):
            self.assertFalse((ROOT / locator).exists())

    def test_v58_waits_evidence_and_selects_canonical_local_frontier(self):
        module = load_module()
        generation = module.load_generation(ROOT)
        module.validate_generation(ROOT, generation)
        successor = generation["invalidation"]["authority_successor_invalidation"]
        self.assertEqual(successor["source_phase_id"], SOURCE_PHASE)
        self.assertEqual(successor["next_ready_phase_id"], NEXT_READY_PHASE)
        self.assertEqual(
            successor["waiting_predecessor_phase_ids"], [WAITING_PREDECESSOR]
        )
        task = next(
            row for row in generation["task_graph"]["tasks"]
            if row["id"] == "V1-024"
        )
        self.assertEqual(task["execution_epoch"], 1)
        self.assertEqual(task["unified_barrier"], 22)
        self.assertEqual(task["lane_rank"], 67)
        self.assertEqual(task["hard_predecessors"], ["V1-023I"])
        self.assertEqual(task["external_requirements"], [])

    def test_v58_rejects_false_ready_and_implementation_invalidation(self):
        module = load_module()
        generation = module.load_generation(ROOT)
        mutations = (
            lambda value: value["invalidation"]["authority_successor_invalidation"]
            .update({"next_ready_phase_id": SOURCE_PHASE}),
            lambda value: value["invalidation"]["authority_successor_invalidation"]
            .update({"waiting_predecessor_phase_ids": []}),
            lambda value: value["invalidation"]["authority_successor_invalidation"]
            ["invalidated_phase_ids"].append("V1-023I#implementation"),
        )
        for mutate in mutations:
            broken = copy.deepcopy(generation)
            mutate(broken)
            with self.assertRaises(module.ValidationFailure):
                module.validate_generation(ROOT, broken)

    def test_v58_invalidates_exact_evidence_descendants_and_is_current(self):
        module = load_module()
        generation = module.load_generation(ROOT)
        successor = generation["invalidation"]["authority_successor_invalidation"]
        expected = descendants(generation["invalidation"], SOURCE_PHASE)
        self.assertEqual(successor["invalidated_phase_ids"], expected)
        self.assertNotIn("V1-023I#implementation", expected)
        self.assertTrue(successor["prior_product_implementation_reusable"])
        self.assertFalse(successor["prior_product_evidence_reusable"])
        for argv in (
            [sys.executable, str(MODULE), "--check"],
            [sys.executable, str(VALIDATOR), "--check"],
        ):
            completed = subprocess.run(
                argv, cwd=ROOT, check=False, text=True, capture_output=True
            )
            self.assertEqual(
                completed.returncode, 0, completed.stdout + completed.stderr
            )


if __name__ == "__main__":
    unittest.main()
