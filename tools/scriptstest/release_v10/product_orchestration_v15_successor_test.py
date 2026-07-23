#!/usr/bin/env python3
"""Product Orchestration V15 successor checks."""

from __future__ import annotations

import hashlib
import importlib.util
import json
from pathlib import Path
import subprocess
import sys
import unittest


ROOT = Path(__file__).resolve().parents[3]
MODULE = ROOT / "scripts/release/v1_0/product_orchestration_v15.py"
VALIDATOR = ROOT / "scripts/release/v1_0/validate-v1-roadmap-v15.py"
V14_MANIFEST = ROOT / "docs/contracts/release/v1-authority-manifest.v14.json"
V14_MANIFEST_SHA256 = "b2405cf0aa9898c410726cd1e50033fd1d1aed191e5cb11c3dc7e3d7ea3b49d3"


def load_module():
    spec = importlib.util.spec_from_file_location("product_orchestration_v15", MODULE)
    if spec is None or spec.loader is None:
        raise AssertionError("V15 renderer is unavailable")
    module = importlib.util.module_from_spec(spec)
    sys.modules[spec.name] = module
    spec.loader.exec_module(module)
    return module


class ProductOrchestrationV15SuccessorTest(unittest.TestCase):
    def test_v14_predecessor_bytes_are_immutable(self):
        self.assertEqual(
            hashlib.sha256(V14_MANIFEST.read_bytes()).hexdigest(),
            V14_MANIFEST_SHA256,
        )

    def test_v15_validator_accepts_published_generation(self):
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

    def test_v15_generation_binds_p339_publication_boundary(self):
        module = load_module()
        generation = module.load_generation(ROOT)
        module.validate_generation(ROOT, generation)
        self.assertEqual(generation["generation"], "product-orchestration-v15")
        self.assertEqual(
            generation["native_authority"]["decision_id"],
            "TD-010F-A8-PRODUCT-CAPSULE-V15",
        )
        rows = {row["task_id"]: row for row in generation["task_io"]["tasks"]}
        locators = {path["locator"] for path in rows["V1-000"]["paths"]}
        for expected in (
            "docs/contracts/release/descriptor-identity.v2.schema.json",
            "docs/contracts/release/publication-root-capability.v2.schema.json",
            "docs/contracts/release/a8-product-publication-lock.v2.schema.json",
            "docs/contracts/release/a8-product-journal-entry.v2.schema.json",
            "docs/contracts/release/a8-product-publication-transaction.v2.schema.json",
            "docs/release/v1_0/native-command-source-registry.v2.json",
            "tools/cmd/publish-a8-product-binding/main.go",
        ):
            self.assertIn(expected, locators)
        evidence = {
            path["locator"] for path in rows["V1-000"]["paths"]
            if path["availability_phase"] == "evidence"
        }
        self.assertIn(
            "reports/v1_0/provenance/native-toolchain-v15/"
            "publication-transaction-receipt.v2.json",
            evidence,
        )
        self.assertFalse(
            any("native-toolchain-v14/" in locator for locator in evidence)
        )
        manifest = json.loads((ROOT / module.ACTIVE_POINTER).read_text())
        self.assertEqual(manifest["manifest_version"], 15)
        self.assertEqual(manifest["predecessor"]["path"], module.V14_POINTER)


if __name__ == "__main__":
    unittest.main()
