#!/usr/bin/env python3
"""Product Orchestration V14 successor checks."""

from __future__ import annotations

import hashlib
import importlib.util
import json
from pathlib import Path
import subprocess
import sys
import unittest


ROOT = Path(__file__).resolve().parents[3]
MODULE = ROOT / "scripts/release/v1_0/product_orchestration_v14.py"
VALIDATOR = ROOT / "scripts/release/v1_0/validate-v1-roadmap-v14.py"
V13_MANIFEST = ROOT / "docs/contracts/release/v1-authority-manifest.v13.json"
V13_MANIFEST_SHA256 = "4a8a21f5fc6bc7defe74b88568292477ad35b9583cb4ed9a951f801d1664f544"


def load_module():
    spec = importlib.util.spec_from_file_location("product_orchestration_v14", MODULE)
    if spec is None or spec.loader is None:
        raise AssertionError("V14 renderer is unavailable")
    module = importlib.util.module_from_spec(spec)
    sys.modules[spec.name] = module
    spec.loader.exec_module(module)
    return module


class ProductOrchestrationV14SuccessorTest(unittest.TestCase):
    def test_v13_predecessor_bytes_are_immutable(self):
        self.assertEqual(hashlib.sha256(V13_MANIFEST.read_bytes()).hexdigest(), V13_MANIFEST_SHA256)

    def test_v14_validator_accepts_published_generation(self):
        result = subprocess.run(
            [sys.executable, str(VALIDATOR), "--check"], cwd=ROOT,
            check=False, text=True, capture_output=True,
        )
        self.assertEqual(result.returncode, 0, result.stdout + result.stderr)
        report = json.loads(result.stdout)
        self.assertEqual(report["status"], "PASS")
        self.assertEqual(report["product_task_count"], 140)
        self.assertEqual(report["bootstrap_task_count"], 6)
        self.assertEqual(report["phase_cycle_count"], 0)

    def test_v14_generation_binds_capture_plan_boundary(self):
        module = load_module()
        generation = module.load_generation(ROOT)
        module.validate_generation(ROOT, generation)
        self.assertEqual(generation["generation"], "product-orchestration-v14")
        self.assertEqual(generation["native_authority"]["decision_id"], "TD-010F-A8-PRODUCT-CAPSULE-V14")
        rows = {row["task_id"]: row for row in generation["task_io"]["tasks"]}
        locators = {path["locator"] for path in rows["V1-000A"]["paths"]}
        for expected in (
            "docs/contracts/release/native-bootstrap-acquisition-plan.v1.schema.json",
            "docs/contracts/release/native-bootstrap-recipe.v3.schema.json",
            "docs/contracts/release/capture-receipt.v2.schema.json",
            "tools/cmd/verify-native-bootstrap-capture/main.go",
        ):
            self.assertIn(expected, locators)
        build_locators = {path["locator"] for path in rows["V1-000B"]["paths"]}
        self.assertIn("docs/release/v1_0/native-bootstrap-acquisition-plan.v1.json", build_locators)
        self.assertIn("docs/release/v1_0/native-bootstrap-recipe.v3.json", build_locators)
        self.assertNotIn("docs/release/v1_0/native-bootstrap-recipe.v2.json", build_locators)
        manifest = json.loads((ROOT / module.ACTIVE_POINTER).read_text())
        self.assertEqual(manifest["manifest_version"], 14)
        self.assertEqual(manifest["predecessor"]["path"], module.V13_POINTER)


if __name__ == "__main__":
    unittest.main()
