#!/usr/bin/env python3
"""Product Orchestration V60 V1-024 example-ownership successor checks."""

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
MODULE = ROOT / "scripts/release/v1_0/product_orchestration_v60.py"
VALIDATOR = ROOT / "scripts/release/v1_0/validate-v1-roadmap-v60.py"
V59_MANIFEST = ROOT / "docs/contracts/release/v1-authority-manifest.v59.json"
V59_IO = ROOT / "docs/contracts/release/v1-roadmap-task-io.v59.json"
V59_MANIFEST_SHA256 = (
    "a5808d2eb58a7a52ea56485b264d360ddde2bf5c328eec391773f7af46882789"
)
TASK_ID = "V1-024"
SOURCE_PHASE = "V1-024#implementation"
EXAMPLE_PATHS = (
    "examples/memory/islands/islands_double_free.tetra",
    "examples/microservices/compiler_island_generic_pack/app/main.tetra",
    "examples/microservices/memory/islands/core/memory_island_alias_region_service.tetra",
    "examples/microservices/memory/islands/core/memory_island_generic_box_region_service.tetra",
    "examples/microservices/memory/islands/optional/memory_island_optional_generic_box_service.tetra",
    "examples/microservices/memory/islands/optional/memory_island_optional_struct_box_service.tetra",
)


def load_module():
    spec = importlib.util.spec_from_file_location("product_orchestration_v60", MODULE)
    if spec is None or spec.loader is None:
        raise AssertionError("V60 renderer is unavailable")
    module = importlib.util.module_from_spec(spec)
    sys.modules[spec.name] = module
    spec.loader.exec_module(module)
    return module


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


class ProductOrchestrationV60V1024ExampleOwnershipSuccessorTest(
    unittest.TestCase
):
    def test_v59_is_immutable_and_cannot_write_required_examples(self):
        self.assertEqual(
            hashlib.sha256(V59_MANIFEST.read_bytes()).hexdigest(),
            V59_MANIFEST_SHA256,
        )
        task_io = json.loads(V59_IO.read_text(encoding="utf-8"))
        paths = {row["locator"] for row in io_task(task_io)["paths"]}
        self.assertTrue(set(EXAMPLE_PATHS).isdisjoint(paths))
        for path in EXAMPLE_PATHS:
            self.assertIn("free(", (ROOT / path).read_text(encoding="utf-8"))

    def test_v60_owns_exact_required_example_migration(self):
        module = load_module()
        generation = module.load_generation(ROOT)
        module.validate_generation(ROOT, generation)
        task = io_task(generation["task_io"])
        paths = {row["locator"]: row for row in task["paths"]}
        edges = {row["locator"] for row in task["command_output_edges"]}
        for path in EXAMPLE_PATHS:
            row = paths[path]
            self.assertEqual(row["scope"], "exact")
            self.assertEqual(row["access"], "read_write")
            self.assertEqual(row["output_owner"], TASK_ID)
            self.assertEqual(row["availability_phase"], "implementation")
            self.assertIn(path, edges)

    def test_v60_rejects_partial_example_ownership(self):
        module = load_module()
        generation = module.load_generation(ROOT)
        broken = copy.deepcopy(generation)
        task = io_task(broken["task_io"])
        task["paths"] = [
            row for row in task["paths"]
            if row["locator"] != EXAMPLE_PATHS[0]
        ]
        with self.assertRaises(module.ValidationFailure):
            module.validate_generation(ROOT, broken)

    def test_v60_invalidates_exact_descendants_and_is_current(self):
        module = load_module()
        generation = module.load_generation(ROOT)
        successor = generation["invalidation"]["authority_successor_invalidation"]
        expected = descendants(generation["invalidation"], SOURCE_PHASE)
        self.assertEqual(successor["source_phase_id"], SOURCE_PHASE)
        self.assertEqual(successor["next_ready_phase_id"], SOURCE_PHASE)
        self.assertEqual(successor["invalidated_phase_ids"], expected)
        self.assertNotIn("V1-023I#implementation", expected)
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
