#!/usr/bin/env python3
"""Product Orchestration V41 V1-041P semantic-oracle input checks."""

from __future__ import annotations

import importlib.util
import json
from pathlib import Path
import subprocess
import sys
import unittest


ROOT = Path(__file__).resolve().parents[3]
MODULE = ROOT / "scripts/release/v1_0/product_orchestration_v41.py"
VALIDATOR = ROOT / "scripts/release/v1_0/validate-v1-roadmap-v41.py"
V40_TASK_IO = ROOT / "docs/contracts/release/v1-roadmap-task-io.v40.json"


def load_module():
    spec = importlib.util.spec_from_file_location("product_orchestration_v41", MODULE)
    if spec is None or spec.loader is None:
        raise AssertionError("V41 renderer is unavailable")
    module = importlib.util.module_from_spec(spec)
    sys.modules[spec.name] = module
    spec.loader.exec_module(module)
    return module


def io_task(container, task_id):
    return next(row for row in container["tasks"] if row["task_id"] == task_id)


def command_row(task, command_id):
    return next(row for row in task["commands"] if row["id"] == command_id)


class ProductOrchestrationV41V1041PSemanticOracleInputTest(unittest.TestCase):
    def test_v40_reproduces_missing_semantic_template_input(self):
        task_io = json.loads(V40_TASK_IO.read_text(encoding="utf-8"))
        command = command_row(io_task(task_io, "V1-041P"), "V1-041P.tdd.1")
        self.assertIn("--semantic", command["argv"])
        self.assertNotIn("--template", command["argv"])
        self.assertNotIn("TETRA_SECCOMP_TEMPLATE", command["environment_refs"])

    def test_v41_binds_the_exact_template_to_semantic_replay(self):
        module = load_module()
        generation = module.load_generation(ROOT)
        module.validate_generation(ROOT, generation)
        command = command_row(
            io_task(generation["task_io"], "V1-041P"), "V1-041P.tdd.1"
        )
        self.assertEqual(command["argv"], module.NEW_ORACLE_ARGV)
        self.assertEqual(
            command["environment_refs"], module.NEW_ORACLE_ENVIRONMENT_REFS
        )

    def test_v41_invalidates_only_the_v1_041p_evidence_closure(self):
        module = load_module()
        generation = module.load_generation(ROOT)
        successor = generation["invalidation"]["authority_successor_invalidation"]
        self.assertEqual(successor["owner_task_id"], "V1-100")
        self.assertEqual(successor["source_phase_id"], "V1-041P#evidence")
        self.assertEqual(successor["next_ready_phase_id"], "V1-041P#implementation")
        invalidated = set(successor["invalidated_phase_ids"])
        self.assertIn("V1-041P#evidence", invalidated)
        self.assertNotIn("V1-041P#implementation", invalidated)
        for retained in (
            "V1-000#implementation",
            "V1-100#implementation",
            "V1-032R#implementation",
            "V1-101T#implementation",
            "V1-040#implementation",
            "V1-060#implementation",
        ):
            self.assertNotIn(retained, invalidated)

    def test_v41_renderer_and_validator_are_current(self):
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
