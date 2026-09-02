#!/usr/bin/env python3
"""Product Orchestration V38 V1-032R runner-binding checks."""

from __future__ import annotations

import importlib.util
import json
from pathlib import Path
import subprocess
import sys
import unittest


ROOT = Path(__file__).resolve().parents[3]
MODULE = ROOT / "scripts/release/v1_0/product_orchestration_v38.py"
VALIDATOR = ROOT / "scripts/release/v1_0/validate-v1-roadmap-v38.py"
V37_TASK_IO = ROOT / "docs/contracts/release/v1-roadmap-task-io.v37.json"

STALE_GENERATED_OUTPUTS = (
    "docs/schemas/tetra.runtime-object-manifest.v1.schema.json",
    "reports/v1_0/compiler/runtime-object-manifest.json",
)
CURRENT_GENERATED_OUTPUTS = (
    "docs/contracts/runtime/rtm-link-combined-v1.json",
    "docs/contracts/runtime/rtm-link-standalone-v1.json",
    "docs/contracts/runtime/runtime-object-trust-manifest.v1.json",
    "reports/v1_0/compiler/object-format-v8.json",
)
OUTPUT_BINDINGS = ("TETRA_COMBINED_OUTPUT", "TETRA_STANDALONE_OUTPUT")


def load_module():
    spec = importlib.util.spec_from_file_location("product_orchestration_v38", MODULE)
    if spec is None or spec.loader is None:
        raise AssertionError("V38 renderer is unavailable")
    module = importlib.util.module_from_spec(spec)
    sys.modules[spec.name] = module
    spec.loader.exec_module(module)
    return module


def io_task(container, task_id):
    return next(row for row in container["tasks"] if row["task_id"] == task_id)


class ProductOrchestrationV38V1032RRunnerBindingsTest(unittest.TestCase):
    def test_v37_reproduces_stale_generated_outputs_and_untyped_references(self):
        task_io = json.loads(V37_TASK_IO.read_text())
        task = io_task(task_io, "V1-032R")
        self.assertEqual(
            task["generated_outputs"],
            [
                "docs/schemas/tetra.runtime-object-manifest.v1.schema.json",
                "reports/v1_0/compiler/object-format-v8.json",
                "reports/v1_0/compiler/runtime-object-manifest.json",
            ],
        )
        for locator in STALE_GENERATED_OUTPUTS:
            self.assertIn(locator, task["generated_outputs"])
            self.assertNotIn(locator, task["declared_output_locators"])
        for binding in OUTPUT_BINDINGS:
            self.assertNotIn(binding, task_io["environment_bindings"])
            self.assertTrue(
                any(binding in command["environment_refs"] for command in task["commands"])
            )

    def test_v38_binds_exact_generated_outputs_and_absolute_product_paths(self):
        module = load_module()
        generation = module.load_generation(ROOT)
        module.validate_generation(ROOT, generation)
        task_io = generation["task_io"]
        task = io_task(task_io, "V1-032R")

        self.assertEqual(tuple(task["generated_outputs"]), CURRENT_GENERATED_OUTPUTS)
        self.assertFalse(set(STALE_GENERATED_OUTPUTS) & set(task["generated_outputs"]))
        for locator in CURRENT_GENERATED_OUTPUTS:
            self.assertIn(locator, task["declared_output_locators"])
            self.assertEqual(
                next(row for row in task["paths"] if row["locator"] == locator)["role"],
                "generated",
            )
        for binding in OUTPUT_BINDINGS:
            self.assertEqual(
                task_io["environment_bindings"][binding],
                {
                    "type": "absolute-path",
                    "source": "typed-task-parameter",
                    "required": True,
                    "empty_allowed": False,
                },
            )
        declared_bindings = set(task_io["environment_bindings"])
        commands = {row["id"]: row for row in task["commands"]}
        for command_id, binding in (
            ("V1-032R.producer.1", "TETRA_STANDALONE_OUTPUT"),
            ("V1-032R.producer.2", "TETRA_COMBINED_OUTPUT"),
        ):
            self.assertEqual(commands[command_id]["environment_refs"], [binding])
            self.assertIn(binding, declared_bindings)

    def test_v38_invalidates_exact_v1_032r_descendants_and_retains_predecessors(self):
        module = load_module()
        generation = module.load_generation(ROOT)
        successor = generation["invalidation"]["authority_successor_invalidation"]
        self.assertEqual(successor["owner_task_id"], "V1-100")
        self.assertEqual(successor["source_phase_id"], "V1-032R#implementation")
        self.assertEqual(successor["next_ready_phase_id"], "V1-032R#implementation")
        self.assertEqual(
            successor["observed_failure_code"],
            "V1_032R_RUNNER_BINDINGS_AND_GENERATED_OUTPUTS_STALE",
        )
        invalidated = set(successor["invalidated_phase_ids"])
        self.assertIn("V1-032R#implementation", invalidated)
        for retained in (
            "V1-000#implementation",
            "V1-100#implementation",
            "V1-020#implementation",
            "V1-030#implementation",
            "V1-031#implementation",
            "V1-032#implementation",
        ):
            self.assertNotIn(retained, invalidated)

    def test_v38_renderer_and_validator_are_current(self):
        for command in (
            [sys.executable, str(MODULE), "--check"],
            [sys.executable, str(VALIDATOR), "--check"],
        ):
            completed = subprocess.run(
                command, cwd=ROOT, check=False, text=True, capture_output=True
            )
            self.assertEqual(completed.returncode, 0, completed.stdout + completed.stderr)


if __name__ == "__main__":
    unittest.main()
