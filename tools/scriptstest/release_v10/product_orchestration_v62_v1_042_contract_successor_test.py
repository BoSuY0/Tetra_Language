#!/usr/bin/env python3
"""Product Orchestration V62 V1-042 contract-successor checks."""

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
MODULE = ROOT / "scripts/release/v1_0/product_orchestration_v62.py"
VALIDATOR = ROOT / "scripts/release/v1_0/validate-v1-roadmap-v62.py"
V61_MANIFEST = ROOT / "docs/contracts/release/v1-authority-manifest.v61.json"
V61_GRAPH = ROOT / "docs/contracts/release/v1-roadmap-task-graph.v61.json"
V61_IO = ROOT / "docs/contracts/release/v1-roadmap-task-io.v61.json"
V61_MANIFEST_SHA256 = (
    "723c707f6c518d2ea3920187a1e416482928bc475cb43ad08fe27cc2ecd4eae2"
)
TASK_ID = "V1-042"
SOURCE_PHASE = "V1-042#implementation"
ISLAND_CONTRACT = "docs/architecture/island_runtime_v1.md"
CURRENT_CONTRACT_PHRASES = (
    "8,388,608-byte row extent",
    "8,392,704-byte dedicated mapping",
    "527,168 logical bytes",
    "536,576 page bytes",
    "4,096-byte control page",
    "4,096-byte evidence page",
    "528,384-byte PlanV5 extent",
)
STALE_CONTRACT_PHRASES = (
    "ISLAND (65,536 x 64)",
    "StorageV1 788,416 in one dedicated 790,528-byte RW/NX zero-fill extent",
)
ZERO_TEST_NEGATIVE = (
    "Do not accept a focused or integration gate that executes zero owned "
    "V1-042 tests."
)


def load_module():
    spec = importlib.util.spec_from_file_location(
        "product_orchestration_v62", MODULE
    )
    if spec is None or spec.loader is None:
        raise AssertionError("V62 renderer is unavailable")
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


class ProductOrchestrationV62V1042ContractSuccessorTest(unittest.TestCase):
    def test_v61_is_immutable_and_contains_the_reproduced_conflicts(self):
        self.assertEqual(
            hashlib.sha256(V61_MANIFEST.read_bytes()).hexdigest(),
            V61_MANIFEST_SHA256,
        )
        graph = json.loads(V61_GRAPH.read_text(encoding="utf-8"))
        task = graph_task(graph)
        implementation = "\n".join(task["authored_task_detail"]["implement"])
        self.assertNotIn("TD-004-I", task["decisions"])
        for phrase in STALE_CONTRACT_PHRASES:
            self.assertIn(phrase, implementation)
        for phrase in CURRENT_CONTRACT_PHRASES:
            self.assertNotIn(phrase, implementation)

        task_io = json.loads(V61_IO.read_text(encoding="utf-8"))
        row = io_task(task_io)
        self.assertNotIn(
            ISLAND_CONTRACT, {item["locator"] for item in row["paths"]}
        )
        self.assertFalse(
            any(ZERO_TEST_NEGATIVE in item for item in row["negative_tests"])
        )

    def test_v62_binds_the_current_island_and_split_lifecycle_contracts(self):
        module = load_module()
        generation = module.load_generation(ROOT)
        module.validate_generation(ROOT, generation)
        task = graph_task(generation["task_graph"])
        detail = task["authored_task_detail"]
        implementation = "\n".join(detail["implement"])
        self.assertIn("TD-004-I", task["decisions"])
        for phrase in CURRENT_CONTRACT_PHRASES:
            self.assertIn(phrase, implementation)
        for phrase in STALE_CONTRACT_PHRASES:
            self.assertNotIn(phrase, implementation)
        self.assertIn(ZERO_TEST_NEGATIVE, detail["forbidden"])

        row = io_task(generation["task_io"])
        paths = {item["locator"]: item for item in row["paths"]}
        island = paths[ISLAND_CONTRACT]
        self.assertEqual(island["access"], "read")
        self.assertEqual(island["scope"], "exact")
        self.assertEqual(island["consumption_phase"], "implementation")
        self.assertTrue(
            any(ZERO_TEST_NEGATIVE in item for item in row["negative_tests"])
        )

    def test_v62_rejects_contract_input_negative_and_invalidation_drift(self):
        module = load_module()
        generation = module.load_generation(ROOT)
        mutations = (
            lambda value: graph_task(value["task_graph"])["decisions"].remove(
                "TD-004-I"
            ),
            lambda value: io_task(value["task_io"]).__setitem__(
                "paths",
                [
                    row
                    for row in io_task(value["task_io"])["paths"]
                    if row["locator"] != ISLAND_CONTRACT
                ],
            ),
            lambda value: io_task(value["task_io"])["negative_tests"].__setitem__(
                0,
                io_task(value["task_io"])["negative_tests"][0].replace(
                    " " + ZERO_TEST_NEGATIVE, ""
                ),
            ),
            lambda value: value["invalidation"][
                "authority_successor_invalidation"
            ]["invalidated_phase_ids"].append("V1-041#implementation"),
        )
        for mutate in mutations:
            broken = copy.deepcopy(generation)
            mutate(broken)
            with self.assertRaises(module.ValidationFailure):
                module.validate_generation(ROOT, broken)

    def test_v62_invalidates_exact_descendants_and_is_current(self):
        module = load_module()
        generation = module.load_generation(ROOT)
        successor = generation["invalidation"]["authority_successor_invalidation"]
        expected = descendants(generation["invalidation"], SOURCE_PHASE)
        self.assertEqual(successor["source_phase_id"], SOURCE_PHASE)
        self.assertEqual(successor["next_ready_phase_id"], SOURCE_PHASE)
        self.assertEqual(successor["invalidated_phase_ids"], expected)
        self.assertEqual(successor["invalidated_phase_count"], len(expected))
        for retained in (
            "V1-023I#implementation",
            "V1-024#implementation",
            "V1-025#implementation",
            "V1-041#implementation",
        ):
            self.assertNotIn(retained, expected)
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
