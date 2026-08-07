#!/usr/bin/env python3
"""Product Orchestration V23 actionlint toolchain-binding checks."""

from __future__ import annotations

import hashlib
import importlib.util
import json
from pathlib import Path
import subprocess
import sys
import unittest


ROOT = Path(__file__).resolve().parents[3]
MODULE = ROOT / "scripts/release/v1_0/product_orchestration_v23.py"
VALIDATOR = ROOT / "scripts/release/v1_0/validate-v1-roadmap-v23.py"
V22_MANIFEST = ROOT / "docs/contracts/release/v1-authority-manifest.v22.json"
V22_MANIFEST_SHA256 = (
    "672b641a4648f2f903f126f0718027139be34fb74c39330c0181b2be6031a322"
)
ACTIONLINT_BINDING = "TETRA_ACTIONLINT"


def load_module():
    spec = importlib.util.spec_from_file_location(
        "product_orchestration_v23", MODULE
    )
    if spec is None or spec.loader is None:
        raise AssertionError("V23 renderer is unavailable")
    module = importlib.util.module_from_spec(spec)
    sys.modules[spec.name] = module
    spec.loader.exec_module(module)
    return module


class ProductOrchestrationV23ActionlintBindingTest(unittest.TestCase):
    def test_v22_predecessor_bytes_are_immutable(self):
        self.assertEqual(
            hashlib.sha256(V22_MANIFEST.read_bytes()).hexdigest(),
            V22_MANIFEST_SHA256,
        )

    def test_v22_exposes_ambient_implementation_actionlint(self):
        task_io = json.loads(
            (
                ROOT / "docs/contracts/release/v1-roadmap-task-io.v22.json"
            ).read_text()
        )
        row = next(
            item for item in task_io["tasks"] if item["task_id"] == "V1-003"
        )
        command = next(
            item for item in row["commands"] if item["id"] == "V1-003.tdd.1"
        )
        self.assertEqual(command["argv"], ["actionlint"])
        self.assertEqual(command["execution_phase"], "implementation")
        self.assertEqual(command["environment_refs"], [])
        self.assertNotIn(ACTIONLINT_BINDING, task_io["environment_bindings"])

    def test_v23_binds_actionlint_to_evidence_toolchain(self):
        module = load_module()
        generation = module.load_generation(ROOT)
        module.validate_generation(ROOT, generation)
        task_io = generation["task_io"]
        binding = task_io["environment_bindings"][ACTIONLINT_BINDING]
        self.assertEqual(binding, {
            "type": "absolute-path",
            "source": "typed-task-parameter",
            "required": True,
            "empty_allowed": False,
        })
        row = next(
            item for item in task_io["tasks"] if item["task_id"] == "V1-003"
        )
        command = next(
            item for item in row["commands"] if item["id"] == "V1-003.tdd.1"
        )
        self.assertEqual(command["argv"], ["${TETRA_ACTIONLINT}"])
        self.assertEqual(command["execution_phase"], "evidence")
        self.assertEqual(command["environment_refs"], [ACTIONLINT_BINDING])
        self.assertEqual(command["required_capability_ids"], [])

    def test_v23_preserves_local_implementation_frontier(self):
        module = load_module()
        generation = module.load_generation(ROOT)
        row = next(
            item
            for item in generation["task_io"]["tasks"]
            if item["task_id"] == "V1-003"
        )
        implementation = [
            command for command in row["commands"]
            if command["execution_phase"] == "implementation"
        ]
        self.assertTrue(implementation)
        self.assertFalse(any(
            command["argv"] in (["actionlint"], ["${TETRA_ACTIONLINT}"])
            for command in implementation
        ))
        lock_path = next(
            path for path in row["paths"]
            if path["locator"] == "docs/release/v1_0/toolchain-lock.v2.json"
        )
        self.assertEqual(lock_path["availability_phase"], "evidence")
        self.assertEqual(lock_path["consumption_phase"], "evidence")
        report = module.readiness_report(ROOT, generation)
        self.assertEqual(report["repository_local_phase_ids"], [
            "V1-003#implementation"
        ])
        self.assertEqual(report["proof_ref_mismatch_count"], 0)
        self.assertEqual(report["actionlint_binding_count"], 1)

    def test_v23_validator_and_renderer_are_current(self):
        for command in (
            [sys.executable, str(MODULE), "--check"],
            [sys.executable, str(VALIDATOR), "--check"],
        ):
            completed = subprocess.run(
                command,
                cwd=ROOT,
                check=False,
                text=True,
                capture_output=True,
            )
            self.assertEqual(
                completed.returncode,
                0,
                completed.stdout + completed.stderr,
            )

    def test_active_pointer_is_complete_and_published_last(self):
        module = load_module()
        self.assertEqual(module.ACTIVE_POINTER, module.OUTPUT_ORDER[-1])
        manifest = json.loads((ROOT / module.ACTIVE_POINTER).read_text())
        self.assertEqual(manifest["manifest_version"], 23)
        self.assertEqual(manifest["generation"], "product-orchestration-v23")
        self.assertEqual(manifest["predecessor"]["path"], module.V22_POINTER)
        self.assertEqual(
            manifest["predecessor"]["sha256"], V22_MANIFEST_SHA256
        )


if __name__ == "__main__":
    unittest.main()
