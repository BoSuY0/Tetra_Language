#!/usr/bin/env python3
"""Product Orchestration V16 successor checks."""

from __future__ import annotations

import hashlib
import importlib.util
import json
from pathlib import Path
import subprocess
import sys
import unittest


ROOT = Path(__file__).resolve().parents[3]
MODULE = ROOT / "scripts/release/v1_0/product_orchestration_v16.py"
VALIDATOR = ROOT / "scripts/release/v1_0/validate-v1-roadmap-v16.py"
V15_MANIFEST = ROOT / "docs/contracts/release/v1-authority-manifest.v15.json"
V15_MANIFEST_SHA256 = (
    "71d6233b860b8d9b89d226cba065b9eae991c85493a1399884625617f03f834d"
)


def load_module():
    spec = importlib.util.spec_from_file_location(
        "product_orchestration_v16", MODULE
    )
    if spec is None or spec.loader is None:
        raise AssertionError("V16 renderer is unavailable")
    module = importlib.util.module_from_spec(spec)
    sys.modules[spec.name] = module
    spec.loader.exec_module(module)
    return module


class ProductOrchestrationV16SuccessorTest(unittest.TestCase):
    def test_v15_predecessor_bytes_are_immutable(self):
        self.assertEqual(
            hashlib.sha256(V15_MANIFEST.read_bytes()).hexdigest(),
            V15_MANIFEST_SHA256,
        )

    def test_v16_validator_accepts_published_generation(self):
        result = subprocess.run(
            [sys.executable, str(VALIDATOR), "--check"],
            cwd=ROOT,
            check=False,
            text=True,
            capture_output=True,
        )
        self.assertEqual(result.returncode, 0, result.stdout + result.stderr)
        report = json.loads(result.stdout)
        self.assertEqual(report["status"], "PASS")
        self.assertEqual(report["product_task_count"], 140)
        self.assertEqual(report["bootstrap_task_count"], 6)
        self.assertEqual(report["phase_cycle_count"], 0)

    def test_v16_generation_binds_recipe_successor_without_evidence_claims(self):
        module = load_module()
        generation = module.load_generation(ROOT)
        module.validate_generation(ROOT, generation)
        self.assertEqual(generation["generation"], "product-orchestration-v16")
        self.assertEqual(
            generation["native_authority"]["decision_id"],
            "TD-010F-A8-PRODUCT-CAPSULE-V16",
        )
        rows = {row["task_id"]: row for row in generation["task_io"]["tasks"]}
        build_locators = {path["locator"] for path in rows["V1-000B"]["paths"]}
        self.assertIn(
            "docs/contracts/release/native-bootstrap-recipe.v4.schema.json",
            build_locators,
        )
        self.assertIn(
            "docs/release/v1_0/native-bootstrap-recipe.v4.json",
            build_locators,
        )
        registry_locators = {
            path["locator"] for path in rows["V1-000"]["paths"]
        }
        self.assertIn(
            "docs/release/v1_0/native-command-source-registry.v3.json",
            registry_locators,
        )
        evidence = {
            path["locator"]
            for task_id in module.NATIVE_TASKS
            for path in rows[task_id]["paths"]
            if path["availability_phase"] == "evidence"
        }
        self.assertFalse(any("native-toolchain-v15/" in path for path in evidence))
        manifest = json.loads((ROOT / module.ACTIVE_POINTER).read_text())
        self.assertEqual(manifest["manifest_version"], 16)
        self.assertEqual(manifest["predecessor"]["path"], module.V15_POINTER)


if __name__ == "__main__":
    unittest.main()
