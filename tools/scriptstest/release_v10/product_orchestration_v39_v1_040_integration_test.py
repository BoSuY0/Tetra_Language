#!/usr/bin/env python3
"""Product Orchestration V39 V1-040 integration-contract checks."""

from __future__ import annotations

import importlib.util
import json
from pathlib import Path
import re
import subprocess
import sys
import unittest


ROOT = Path(__file__).resolve().parents[3]
MODULE = ROOT / "scripts/release/v1_0/product_orchestration_v39.py"
VALIDATOR = ROOT / "scripts/release/v1_0/validate-v1-roadmap-v39.py"
V38_TASK_IO = ROOT / "docs/contracts/release/v1-roadmap-task-io.v38.json"
SURFACE_VALIDATORS = ROOT / "tools/validators/surface"

OLD_INTEGRATION_ARGV = [
    "go",
    "test",
    "-buildvcs=false",
    "./tools/validators/surface/...",
    "-run",
    "Prepared|Span",
    "-count=1",
]
NEW_INTEGRATION_ARGV = [
    "go",
    "test",
    "-buildvcs=false",
    "./compiler/internal/surfaceplan",
    "./tools/validators/surface/...",
    "-count=1",
]


def load_module():
    spec = importlib.util.spec_from_file_location("product_orchestration_v39", MODULE)
    if spec is None or spec.loader is None:
        raise AssertionError("V39 renderer is unavailable")
    module = importlib.util.module_from_spec(spec)
    sys.modules[spec.name] = module
    spec.loader.exec_module(module)
    return module


def io_task(container, task_id):
    return next(row for row in container["tasks"] if row["task_id"] == task_id)


def command(task, command_id):
    return next(row for row in task["commands"] if row["id"] == command_id)


def path_row(task, locator):
    return next(row for row in task["paths"] if row["locator"] == locator)


class ProductOrchestrationV39V1040IntegrationTest(unittest.TestCase):
    def test_v38_reproduces_noop_filter_and_impossible_path_kind(self):
        task_io = json.loads(V38_TASK_IO.read_text(encoding="utf-8"))
        task = io_task(task_io, "V1-040")
        self.assertEqual(command(task, "V1-040.integration.0")["argv"], OLD_INTEGRATION_ARGV)
        validator_tests = "\n".join(
            source.read_text(encoding="utf-8")
            for source in sorted(SURFACE_VALIDATORS.rglob("*_test.go"))
        )
        names = re.findall(r"^func (Test[^ (]+)", validator_tests, flags=re.MULTILINE)
        self.assertFalse([name for name in names if re.search(r"Prepared|Span", name)])
        row = path_row(task, "tools/validators/surface")
        self.assertEqual(row["kind"], "file")
        self.assertTrue(SURFACE_VALIDATORS.is_dir())

    def test_v39_runs_product_and_full_validator_suites_with_directory_binding(self):
        module = load_module()
        generation = module.load_generation(ROOT)
        module.validate_generation(ROOT, generation)
        task = io_task(generation["task_io"], "V1-040")
        self.assertEqual(command(task, "V1-040.integration.0")["argv"], NEW_INTEGRATION_ARGV)
        row = path_row(task, "tools/validators/surface")
        self.assertEqual(
            {key: row[key] for key in ("kind", "scope", "access", "digest_rule")},
            {
                "kind": "directory",
                "scope": "recursive",
                "access": "read",
                "digest_rule": "canonical-tree-sha256",
            },
        )

    def test_v39_invalidates_only_v1_040_evidence_descendants(self):
        module = load_module()
        generation = module.load_generation(ROOT)
        successor = generation["invalidation"]["authority_successor_invalidation"]
        self.assertEqual(successor["owner_task_id"], "V1-100")
        self.assertEqual(successor["source_phase_id"], "V1-040#evidence")
        self.assertEqual(successor["next_ready_phase_id"], "V1-041P#implementation")
        invalidated = set(successor["invalidated_phase_ids"])
        self.assertIn("V1-040#evidence", invalidated)
        self.assertNotIn("V1-040#implementation", invalidated)

    def test_v39_renderer_and_validator_are_current(self):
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
