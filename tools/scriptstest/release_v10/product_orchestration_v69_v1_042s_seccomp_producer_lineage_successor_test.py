#!/usr/bin/env python3
"""Product Orchestration V69 V1-042S producer-lineage checks."""

from __future__ import annotations

import copy
import hashlib
import importlib.util
import json
from pathlib import Path
import sys
import unittest


ROOT = Path(__file__).resolve().parents[3]
MODULE = ROOT / "scripts/release/v1_0/product_orchestration_v69.py"
V68_MANIFEST = ROOT / "docs/contracts/release/v1-authority-manifest.v68.json"
V68_MANIFEST_SHA256 = (
    "035374c7f19700e3f5df579ad2244f50f94eba1367f6bc5dd637eea359077701"
)
TASK_ID = "V1-042S"
SUCCESSOR = (
    "docs/architecture/"
    "control_seal_seccomp_producer_lineage_successor_v1.md"
)
OBSOLETE_CLAUSE = (
    "Emit a separate raw tetra.seccomp.compiler-contract.v2 receipt for this "
    "control-seal run; bind the raw receipt and 32-object directory to tdd.4, "
    "the three resolved policies to tdd.5, and the final policy receipt to "
    "tdd.6."
)
ACTIVE_CLAUSE = (
    "Bind the symbolic compiler receipt and 32-object directory to tdd.4, the "
    "three resolved policies to tdd.5, the real pinned-kernel production "
    "compiler receipt to tdd.6, and the independently validated final policy "
    "receipt to tdd.7."
)


def load_module():
    if not MODULE.is_file():
        raise AssertionError("V69 producer-lineage renderer is unavailable")
    spec = importlib.util.spec_from_file_location("product_orchestration_v69", MODULE)
    if spec is None or spec.loader is None:
        raise AssertionError("V69 producer-lineage renderer is unavailable")
    module = importlib.util.module_from_spec(spec)
    sys.modules[spec.name] = module
    spec.loader.exec_module(module)
    return module


def io_task(container):
    return next(row for row in container["tasks"] if row["task_id"] == TASK_ID)


def graph_task(container):
    return next(row for row in container["tasks"] if row["id"] == TASK_ID)


def command(task, command_id):
    return next(row for row in task["commands"] if row["id"] == command_id)


class ProductOrchestrationV69V1042SProducerLineageTest(unittest.TestCase):
    def test_v68_is_immutable_and_contains_conflicting_normative_bindings(self):
        self.assertEqual(
            hashlib.sha256(V68_MANIFEST.read_bytes()).hexdigest(),
            V68_MANIFEST_SHA256,
        )
        graph = json.loads(
            (
                ROOT / "docs/contracts/release/v1-roadmap-task-graph.v68.json"
            ).read_text(encoding="utf-8")
        )
        task_io = json.loads(
            (
                ROOT / "docs/contracts/release/v1-roadmap-task-io.v68.json"
            ).read_text(encoding="utf-8")
        )
        implement = graph_task(graph)["authored_task_detail"]["implement"][2]
        self.assertIn(OBSOLETE_CLAUSE, implement)
        self.assertIn(ACTIVE_CLAUSE, implement)
        task = io_task(task_io)
        compile_argv = command(task, f"{TASK_ID}.tdd.4")["argv"]
        finalize_argv = command(task, f"{TASK_ID}.tdd.6")["argv"]
        verify_argv = command(task, f"{TASK_ID}.tdd.7")["argv"]
        self.assertTrue(
            any(
                value.endswith(
                    "control-seal-seccomp-symbolic-compiler-contract.v2.json"
                )
                for value in compile_argv
            )
        )
        self.assertTrue(
            any(
                value.endswith("control-seal-seccomp-compiler-contract.v2.json")
                for value in finalize_argv
            )
        )
        self.assertTrue(
            any(
                value.endswith("control-seal-seccomp-final.v1.json")
                for value in verify_argv
            )
        )

    def test_v69_removes_only_the_obsolete_producer_binding(self):
        module = load_module()
        generation = module.load_generation(ROOT)
        module.validate_generation(ROOT, generation)
        detail = graph_task(generation["task_graph"])["authored_task_detail"]
        implement = detail["implement"][2]
        self.assertNotIn(OBSOLETE_CLAUSE, implement)
        self.assertEqual(implement.count(ACTIVE_CLAUSE), 1)
        self.assertIn("E:" + SUCCESSOR, detail["files"])
        task = io_task(generation["task_io"])
        paths = {row["locator"]: row for row in task["paths"]}
        self.assertEqual(paths[SUCCESSOR]["access"], "read")
        self.assertIsNone(paths[SUCCESSOR]["output_owner"])

    def test_v69_preserves_commands_and_recomputes_input_proof_closure(self):
        module = load_module()
        generation = module.load_generation(ROOT)
        module.validate_generation(ROOT, generation)
        predecessor = module._V68.load_generation(ROOT)
        current_task = io_task(generation["task_io"])
        predecessor_task = io_task(predecessor["task_io"])
        for index in range(8):
            command_id = f"{TASK_ID}.tdd.{index}"
            self.assertEqual(
                command(current_task, command_id)["argv"],
                command(predecessor_task, command_id)["argv"],
            )
        proof = next(
            row
            for row in generation["proof_modules"]["proof_contracts"]
            if row["task_id"] == TASK_ID
        )
        input_family = next(
            row
            for row in proof["universal_case_families"]
            if row["family_id"] == "U02-INPUT"
        )
        self.assertIn(SUCCESSOR, input_family["selector_ids"])
        self.assertTrue(
            all(SUCCESSOR in row["input_locator_ids"] for row in proof["done_claims"])
        )
        self.assertEqual(
            generation["proof_cases"]["expanded_case_count"],
            predecessor["proof_cases"]["expanded_case_count"] + 3,
        )

    def test_v69_rejects_reintroduced_obsolete_producer_text(self):
        module = load_module()
        generation = module.load_generation(ROOT)
        broken = copy.deepcopy(generation)
        detail = graph_task(broken["task_graph"])["authored_task_detail"]
        detail["implement"][2] += " " + OBSOLETE_CLAUSE
        with self.assertRaises(module.ValidationFailure):
            module.validate_generation(ROOT, broken)

    def test_v69_rejects_a_partial_successor_input_projection(self):
        module = load_module()
        generation = module.load_generation(ROOT)
        broken = copy.deepcopy(generation)
        task = io_task(broken["task_io"])
        task["paths"] = [
            row for row in task["paths"] if row["locator"] != SUCCESSOR
        ]
        with self.assertRaises(module.ValidationFailure):
            module.validate_generation(ROOT, broken)


if __name__ == "__main__":
    unittest.main()
