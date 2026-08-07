#!/usr/bin/env python3
"""Product Orchestration V13 successor checks."""

from __future__ import annotations

import hashlib
import importlib.util
import json
from pathlib import Path
import subprocess
import sys
import unittest


ROOT = Path(__file__).resolve().parents[3]
MODULE = ROOT / "scripts/release/v1_0/product_orchestration_v13.py"
VALIDATOR = ROOT / "scripts/release/v1_0/validate-v1-roadmap-v13.py"
V12_MANIFEST = ROOT / "docs/contracts/release/v1-authority-manifest.v12.json"
V12_MANIFEST_SHA256 = "1c133f00a0d17ce12f42809f60bfaca9e16ec1a91b6676d8a1bcbf379d9cc520"
V13_MANIFEST = ROOT / "docs/contracts/release/v1-authority-manifest.v13.json"
V13_MANIFEST_SHA256 = "4a8a21f5fc6bc7defe74b88568292477ad35b9583cb4ed9a951f801d1664f544"


def load_module():
    spec = importlib.util.spec_from_file_location("product_orchestration_v13", MODULE)
    if spec is None or spec.loader is None:
        raise AssertionError("V13 renderer is unavailable")
    module = importlib.util.module_from_spec(spec)
    sys.modules[spec.name] = module
    spec.loader.exec_module(module)
    return module


class ProductOrchestrationV13SuccessorTest(unittest.TestCase):
    def test_v12_predecessor_bytes_are_immutable(self):
        self.assertEqual(hashlib.sha256(V12_MANIFEST.read_bytes()).hexdigest(), V12_MANIFEST_SHA256)

    def test_v13_manifest_is_immutable_historical_predecessor(self):
        self.assertEqual(hashlib.sha256(V13_MANIFEST.read_bytes()).hexdigest(), V13_MANIFEST_SHA256)
        manifest = json.loads(V13_MANIFEST.read_text())
        self.assertEqual(manifest["generation"], "product-orchestration-v13")
        self.assertEqual(manifest["manifest_version"], 13)
        self.assertEqual(manifest["content_row_count"], 24)

    def test_v13_generation_binds_capture_plan_boundary(self):
        module = load_module()
        generation = module.load_generation(ROOT)
        module.validate_generation(ROOT, generation)
        self.assertEqual(generation["generation"], "product-orchestration-v13")
        self.assertEqual(generation["native_authority"]["decision_id"], "TD-010F-A8-PRODUCT-CAPSULE-V13")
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
        self.assertEqual(manifest["manifest_version"], 13)
        self.assertEqual(manifest["predecessor"]["path"], module.V12_POINTER)


if __name__ == "__main__":
    unittest.main()
