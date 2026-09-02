#!/usr/bin/env python3
"""Product Orchestration V40 V1-041P output-phase checks."""

from __future__ import annotations

import importlib.util
import json
from pathlib import Path
import subprocess
import sys
import unittest


ROOT = Path(__file__).resolve().parents[3]
MODULE = ROOT / "scripts/release/v1_0/product_orchestration_v40.py"
VALIDATOR = ROOT / "scripts/release/v1_0/validate-v1-roadmap-v40.py"
V39_TASK_IO = ROOT / "docs/contracts/release/v1-roadmap-task-io.v39.json"
SCHEMA_LOCATORS = (
    "docs/contracts/release/control-seal-seccomp-callsite-manifest.v1.schema.json",
    "docs/contracts/release/control-seal-seccomp-final.v1.schema.json",
    "docs/contracts/release/seccomp-policy-template.v3.schema.json",
    "docs/contracts/release/seccomp-resolved-policy.v3.schema.json",
)


def load_module():
    spec = importlib.util.spec_from_file_location("product_orchestration_v40", MODULE)
    if spec is None or spec.loader is None:
        raise AssertionError("V40 renderer is unavailable")
    module = importlib.util.module_from_spec(spec)
    sys.modules[spec.name] = module
    spec.loader.exec_module(module)
    return module


def io_task(container, task_id):
    return next(row for row in container["tasks"] if row["task_id"] == task_id)


def path_row(task, locator):
    return next(row for row in task["paths"] if row["locator"] == locator)


class ProductOrchestrationV40V1041POutputPhaseTest(unittest.TestCase):
    def test_v39_reproduces_implementation_producer_phase_contradiction(self):
        task_io = json.loads(V39_TASK_IO.read_text(encoding="utf-8"))
        task = io_task(task_io, "V1-041P")
        edges = {
            row["locator"]: row["producer_command_id"]
            for row in task["command_output_edges"]
        }
        for locator in SCHEMA_LOCATORS:
            row = path_row(task, locator)
            self.assertEqual(row["availability_phase"], "evidence")
            self.assertEqual(row["consumption_phase"], "evidence")
            self.assertEqual(
                edges[locator], "V1-041P.implementation_producer.0"
            )

    def test_v40_makes_all_compiler_schemas_implementation_outputs(self):
        module = load_module()
        generation = module.load_generation(ROOT)
        module.validate_generation(ROOT, generation)
        task = io_task(generation["task_io"], "V1-041P")
        catalog = {
            (row["task_id"], row["locator"]): row
            for row in generation["local_output_catalog"]["rows"]
        }
        for locator in SCHEMA_LOCATORS:
            row = path_row(task, locator)
            self.assertEqual(row["availability_phase"], "implementation")
            self.assertEqual(row["consumption_phase"], "implementation")
            self.assertEqual(
                catalog[("V1-041P", locator)]["availability_phase"],
                "implementation",
            )

    def test_v40_invalidates_the_v1_041p_implementation_closure_only(self):
        module = load_module()
        generation = module.load_generation(ROOT)
        successor = generation["invalidation"]["authority_successor_invalidation"]
        self.assertEqual(successor["owner_task_id"], "V1-100")
        self.assertEqual(successor["source_phase_id"], "V1-041P#implementation")
        self.assertEqual(successor["next_ready_phase_id"], "V1-041P#implementation")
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

    def test_v40_renderer_and_validator_are_current(self):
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
