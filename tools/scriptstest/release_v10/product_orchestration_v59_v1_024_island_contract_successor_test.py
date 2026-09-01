#!/usr/bin/env python3
"""Product Orchestration V59 V1-024 Island-contract successor checks."""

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
MODULE = ROOT / "scripts/release/v1_0/product_orchestration_v59.py"
VALIDATOR = ROOT / "scripts/release/v1_0/validate-v1-roadmap-v59.py"
V58_MANIFEST = ROOT / "docs/contracts/release/v1-authority-manifest.v58.json"
V58_GRAPH = ROOT / "docs/contracts/release/v1-roadmap-task-graph.v58.json"
V58_IO = ROOT / "docs/contracts/release/v1-roadmap-task-io.v58.json"
ISLAND_CONTRACT = ROOT / "docs/architecture/island_runtime_v1.md"
V58_MANIFEST_SHA256 = (
    "2d23ab080e8579a9aaaa14c301273f72922b19dfdb7fb990620d826d766f87b5"
)
TASK_ID = "V1-024"
SOURCE_PHASE = "V1-024#implementation"
NEXT_READY_PHASE = SOURCE_PHASE
ISLAND_LAYOUT_SHA256 = (
    "aaa5757729f33dcdf1d33a88e735364d91da88e4239d9e0564fd629b393cf993"
)


def load_module():
    spec = importlib.util.spec_from_file_location("product_orchestration_v59", MODULE)
    if spec is None or spec.loader is None:
        raise AssertionError("V59 renderer is unavailable")
    module = importlib.util.module_from_spec(spec)
    sys.modules[spec.name] = module
    spec.loader.exec_module(module)
    return module


def graph_task(container):
    return next(row for row in container["tasks"] if row["id"] == TASK_ID)


def io_task(container):
    return next(row for row in container["tasks"] if row["task_id"] == TASK_ID)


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


class ProductOrchestrationV59V1024IslandContractSuccessorTest(
    unittest.TestCase
):
    def test_v58_is_immutable_and_contradicts_td_004_i(self):
        self.assertEqual(
            hashlib.sha256(V58_MANIFEST.read_bytes()).hexdigest(),
            V58_MANIFEST_SHA256,
        )
        graph = json.loads(V58_GRAPH.read_text(encoding="utf-8"))
        task = graph_task(graph)
        detail = "\n".join(task["authored_task_detail"]["implement"])
        self.assertIn("IslandOwnerSlotV1", detail)
        self.assertIn("4,194,304-byte", detail)
        self.assertIn("live-borrow count", detail)
        self.assertNotIn("TD-004-I", task["decisions"])
        task_io = json.loads(V58_IO.read_text(encoding="utf-8"))
        self.assertNotIn(
            "docs/architecture/island_runtime_v1.md",
            {row["locator"] for row in io_task(task_io)["paths"]},
        )
        contract = ISLAND_CONTRACT.read_text(encoding="utf-8")
        self.assertIn("IslandOwnerSlotV2|size=128", contract)
        self.assertIn("This contract replaces", contract)
        self.assertIn("`live_borrows`", contract)

    def test_v59_binds_exact_td_004_i_island_contract(self):
        module = load_module()
        generation = module.load_generation(ROOT)
        module.validate_generation(ROOT, generation)
        task = graph_task(generation["task_graph"])
        self.assertIn("TD-004-I", task["decisions"])
        detail = task["authored_task_detail"]
        text = "\n".join(detail["implement"])
        for token in (
            "IslandOwnerSlotV2",
            "8,388,608-byte",
            "128-byte rows",
            "operation_gate",
            ISLAND_LAYOUT_SHA256,
        ):
            self.assertIn(token, text)
        self.assertNotIn("IslandOwnerSlotV1", text)
        self.assertNotIn("live-borrow count", text)
        self.assertIn(
            "E:docs/architecture/island_runtime_v1.md", detail["files"]
        )
        paths = {
            row["locator"]: row for row in io_task(generation["task_io"])["paths"]
        }
        row = paths["docs/architecture/island_runtime_v1.md"]
        self.assertEqual(row["access"], "read")
        self.assertEqual(row["consumption_phase"], "implementation")

    def test_v59_rejects_stale_island_contract_and_invalidation(self):
        module = load_module()
        generation = module.load_generation(ROOT)
        mutations = (
            lambda value: graph_task(value["task_graph"])["decisions"].remove(
                "TD-004-I"
            ),
            lambda value: graph_task(value["task_graph"])["authored_task_detail"][
                "implement"
            ].__setitem__(2, "IslandOwnerSlotV1 live-borrow count"),
            lambda value: value["invalidation"]["authority_successor_invalidation"][
                "invalidated_phase_ids"
            ].append("V1-023I#implementation"),
        )
        for mutate in mutations:
            broken = copy.deepcopy(generation)
            mutate(broken)
            with self.assertRaises(module.ValidationFailure):
                module.validate_generation(ROOT, broken)

    def test_v59_invalidates_exact_descendants_and_is_current(self):
        module = load_module()
        generation = module.load_generation(ROOT)
        successor = generation["invalidation"]["authority_successor_invalidation"]
        expected = descendants(generation["invalidation"], SOURCE_PHASE)
        self.assertEqual(successor["source_phase_id"], SOURCE_PHASE)
        self.assertEqual(successor["next_ready_phase_id"], NEXT_READY_PHASE)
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
