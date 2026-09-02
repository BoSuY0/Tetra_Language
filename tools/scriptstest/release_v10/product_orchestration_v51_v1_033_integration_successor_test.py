#!/usr/bin/env python3
"""Product Orchestration V51 V1-033 integration successor checks."""

from __future__ import annotations

import copy
import hashlib
import importlib.util
import json
from pathlib import Path
import re
import subprocess
import sys
import unittest


ROOT = Path(__file__).resolve().parents[3]
MODULE = ROOT / "scripts/release/v1_0/product_orchestration_v51.py"
VALIDATOR = ROOT / "scripts/release/v1_0/validate-v1-roadmap-v51.py"
V50_TASK_IO = ROOT / "docs/contracts/release/v1-roadmap-task-io.v50.json"
V50_MANIFEST = ROOT / "docs/contracts/release/v1-authority-manifest.v50.json"
V50_MANIFEST_SHA256 = (
    "60bde0645c939ebb538fb9b101a7f72619ae6eae0dba7a357f4e142b872a2b85"
)
VERIFY_DOCS = ROOT / "tools/cmd/verify-docs"
SOURCE_PHASE = "V1-033#evidence"
READY_PHASE = "V1-033#implementation"
OLD_INTEGRATION_ARGV = [
    "go", "test", "-buildvcs=false", "./tools/cmd/verify-docs",
    "-run", "Safety|Privacy", "-count=1",
]
NEW_INTEGRATION_ARGV = [
    "go", "test", "-buildvcs=false", "./tools/cmd/verify-docs", "-count=1",
]


def load_module():
    spec = importlib.util.spec_from_file_location(
        "product_orchestration_v51", MODULE
    )
    if spec is None or spec.loader is None:
        raise AssertionError("V51 renderer is unavailable")
    module = importlib.util.module_from_spec(spec)
    sys.modules[spec.name] = module
    spec.loader.exec_module(module)
    return module


def io_task(container, task_id):
    return next(row for row in container["tasks"] if row["task_id"] == task_id)


def command(task, command_id):
    return next(row for row in task["commands"] if row["id"] == command_id)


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


class ProductOrchestrationV51V1033IntegrationSuccessorTest(unittest.TestCase):
    def test_v50_is_immutable_and_reproduces_zero_test_filter(self):
        self.assertEqual(
            hashlib.sha256(V50_MANIFEST.read_bytes()).hexdigest(),
            V50_MANIFEST_SHA256,
        )
        task_io = json.loads(V50_TASK_IO.read_text(encoding="utf-8"))
        task = io_task(task_io, "V1-033")
        self.assertEqual(
            command(task, "V1-033.integration.0")["argv"],
            OLD_INTEGRATION_ARGV,
        )
        source = "\n".join(
            path.read_text(encoding="utf-8")
            for path in sorted(VERIFY_DOCS.rglob("*_test.go"))
        )
        names = re.findall(r"^func (Test[^ (]+)", source, flags=re.MULTILINE)
        self.assertFalse([name for name in names if re.search(r"Safety|Privacy", name)])

    def test_v51_runs_complete_docs_verifier_suite(self):
        module = load_module()
        generation = module.load_generation(ROOT)
        module.validate_generation(ROOT, generation)
        task = io_task(generation["task_io"], "V1-033")
        self.assertEqual(
            command(task, "V1-033.integration.0")["argv"],
            NEW_INTEGRATION_ARGV,
        )
        self.assertIn(
            "Reject an evidence integration filter that selects zero tests.",
            task["negative_tests"],
        )

    def test_v51_rejects_integration_command_drift(self):
        module = load_module()
        generation = module.load_generation(ROOT)
        broken = copy.deepcopy(generation)
        command(
            io_task(broken["task_io"], "V1-033"),
            "V1-033.integration.0",
        )["argv"] = OLD_INTEGRATION_ARGV
        with self.assertRaises(module.ValidationFailure):
            module.validate_generation(ROOT, broken)

    def test_v51_invalidates_only_v1_033_evidence_descendants(self):
        module = load_module()
        generation = module.load_generation(ROOT)
        successor = generation["invalidation"]["authority_successor_invalidation"]
        expected = descendants(generation["invalidation"], SOURCE_PHASE)
        self.assertEqual(successor["owner_task_id"], "V1-100")
        self.assertEqual(successor["source_phase_id"], SOURCE_PHASE)
        self.assertEqual(successor["next_ready_phase_id"], READY_PHASE)
        self.assertEqual(successor["invalidated_phase_ids"], expected)
        self.assertIn(SOURCE_PHASE, expected)
        self.assertNotIn(READY_PHASE, expected)

    def test_v51_renderer_validator_and_pointer_are_current(self):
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
        manifest = json.loads(
            (ROOT / "docs/contracts/release/v1-authority-manifest.v51.json")
            .read_text(encoding="utf-8")
        )
        self.assertTrue(manifest["active"])
        self.assertEqual(manifest["manifest_version"], 51)


if __name__ == "__main__":
    unittest.main()
