#!/usr/bin/env python3
"""Product Orchestration V61 V1-024 CLI-regression ownership checks."""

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
MODULE = ROOT / "scripts/release/v1_0/product_orchestration_v61.py"
VALIDATOR = ROOT / "scripts/release/v1_0/validate-v1-roadmap-v61.py"
V60_MANIFEST = ROOT / "docs/contracts/release/v1-authority-manifest.v60.json"
V60_IO = ROOT / "docs/contracts/release/v1-roadmap-task-io.v60.json"
V60_MANIFEST_SHA256 = (
    "c74538640e5c6bd53178f6e61998ccca588b80b1f6502b5fc4588233ea394b71"
)
TASK_ID = "V1-024"
SOURCE_PHASE = "V1-024#implementation"
CLI_REGRESSION_PATH = "cli/cmd/tetra/tetra_suite_test.go"


def load_module():
    spec = importlib.util.spec_from_file_location("product_orchestration_v61", MODULE)
    if spec is None or spec.loader is None:
        raise AssertionError("V61 renderer is unavailable")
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


class ProductOrchestrationV61V1024CLIRegressionOwnershipSuccessorTest(
    unittest.TestCase
):
    def test_v60_is_immutable_and_cannot_repair_cli_regressions(self):
        self.assertEqual(
            hashlib.sha256(V60_MANIFEST.read_bytes()).hexdigest(),
            V60_MANIFEST_SHA256,
        )
        task_io = json.loads(V60_IO.read_text(encoding="utf-8"))
        paths = {row["locator"] for row in io_task(task_io)["paths"]}
        self.assertNotIn(CLI_REGRESSION_PATH, paths)

    def test_v61_owns_only_the_exact_cli_regression_file(self):
        module = load_module()
        generation = module.load_generation(ROOT)
        module.validate_generation(ROOT, generation)
        task = io_task(generation["task_io"])
        paths = {row["locator"]: row for row in task["paths"]}
        row = paths[CLI_REGRESSION_PATH]
        self.assertEqual(row["scope"], "exact")
        self.assertEqual(row["access"], "read_write")
        self.assertEqual(row["output_owner"], TASK_ID)
        self.assertEqual(row["availability_phase"], "implementation")
        self.assertIn(
            CLI_REGRESSION_PATH,
            {row["locator"] for row in task["command_output_edges"]},
        )
        self.assertNotIn(
            "cli",
            {row["locator"] for row in task["paths"]},
        )

    def test_v61_rejects_missing_cli_regression_ownership(self):
        module = load_module()
        generation = module.load_generation(ROOT)
        broken = copy.deepcopy(generation)
        task = io_task(broken["task_io"])
        task["paths"] = [
            row for row in task["paths"]
            if row["locator"] != CLI_REGRESSION_PATH
        ]
        with self.assertRaises(module.ValidationFailure):
            module.validate_generation(ROOT, broken)

    def test_v61_invalidates_exact_descendants_and_is_current(self):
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
