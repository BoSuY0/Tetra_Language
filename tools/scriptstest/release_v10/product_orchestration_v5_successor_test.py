#!/usr/bin/env python3
"""Product Orchestration V5 successor checks."""

from __future__ import annotations

import hashlib
import importlib.util
import json
from pathlib import Path
import subprocess
import sys
import unittest


ROOT = Path(__file__).resolve().parents[3]
MODULE = ROOT / "scripts/release/v1_0/product_orchestration_v5.py"
VALIDATOR = ROOT / "scripts/release/v1_0/validate-v1-roadmap-v5.py"
V4_MANIFEST = ROOT / "docs/contracts/release/v1-authority-manifest.v4.json"
V4_MANIFEST_SHA256 = "4e21b8beb4bcaee79e6f326b0ec3536bbe29ad4f3138cc42ebbf87332fe10305"
V5_AUTHORITY_SHA256 = "7f229a62964568b65aa10cc4afea969dd30d33d01c84fe0f1ae167e88ac86db3"


def load_module():
    spec = importlib.util.spec_from_file_location("product_orchestration_v5", MODULE)
    if spec is None or spec.loader is None:
        raise AssertionError("V5 renderer is unavailable")
    module = importlib.util.module_from_spec(spec)
    sys.modules[spec.name] = module
    spec.loader.exec_module(module)
    return module


class ProductOrchestrationV5SuccessorTest(unittest.TestCase):
    def test_v4_predecessor_bytes_are_immutable(self):
        self.assertEqual(hashlib.sha256(V4_MANIFEST.read_bytes()).hexdigest(), V4_MANIFEST_SHA256)
        manifest = json.loads(V4_MANIFEST.read_text(encoding="utf-8"))
        live_documents = {
            "docs/plans/2026-07-13-tetra-v1-release-state-master-roadmap.md",
            "docs/release/v1_0/technical_decision_ledger.md",
        }
        for row in manifest["content_rows"]:
            if row["path"] in live_documents:
                continue
            payload = (ROOT / row["path"]).read_bytes()
            self.assertEqual(hashlib.sha256(payload).hexdigest(), row["sha256"], row["path"])

    def test_v5_validator_accepts_the_published_generation(self):
        self.assertTrue(VALIDATOR.is_file())
        result = subprocess.run(
            [sys.executable, str(VALIDATOR), "--check"], cwd=ROOT,
            check=False, text=True, capture_output=True,
        )
        self.assertEqual(result.returncode, 0, result.stdout + result.stderr)
        report = json.loads(result.stdout)
        self.assertEqual(report["status"], "PASS")
        self.assertEqual(report["product_task_count"], 140)
        self.assertEqual(report["bootstrap_task_count"], 6)
        self.assertEqual(report["phase_node_count"], 286)
        self.assertEqual(report["phase_cycle_count"], 0)

    def test_v5_generation_binds_exact_authority_and_profile(self):
        self.assertTrue(MODULE.is_file())
        module = load_module()
        for relative in module.OUTPUT_ORDER:
            self.assertTrue((ROOT / relative).is_file(), relative)
        generation = module.load_generation(ROOT)
        module.validate_generation(ROOT, generation)
        self.assertEqual(generation["generation"], "product-orchestration-v5")
        self.assertEqual(generation["native_authority"], {
            "decision_id": "TD-010F-A8-PRODUCT-CAPSULE-V5",
            "path": "docs/architecture/native_toolchain_capsule_v5.md",
            "sha256": V5_AUTHORITY_SHA256,
            "integration_state": "ACTIVE_IMPLEMENTABILITY_SUCCESSOR",
        })
        self.assertEqual(len(generation["task_graph"]["tasks"]), 140)
        self.assertEqual(len(generation["task_graph"]["bootstrap_tasks"]), 6)
        self.assertEqual(generation["invalidation"]["phase_node_count"], 286)
        dag = (ROOT / module.OUTPUT_ORDER[21]).read_text(encoding="utf-8")
        self.assertIn("RUST_1_97_1_SOURCE_V2", dag)
        rows = {row["task_id"]: row for row in generation["task_io"]["tasks"]}
        evidence = {
            path["locator"]
            for task_id in module.NATIVE_TASKS
            for path in rows[task_id]["paths"]
            if path.get("availability_phase") == "evidence"
        }
        self.assertTrue(any(path.startswith("reports/v1_0/provenance/native-toolchain-v5/") for path in evidence))
        self.assertFalse(any(path.startswith("reports/v1_0/provenance/native-toolchain-v4/") for path in evidence))

        manifest = json.loads((ROOT / module.ACTIVE_POINTER).read_text(encoding="utf-8"))
        self.assertEqual(manifest["predecessor"]["path"], module.V4_POINTER)
        self.assertEqual(manifest["predecessor"]["sha256"], V4_MANIFEST_SHA256)
        self.assertEqual(manifest["manifest_version"], 5)


if __name__ == "__main__":
    unittest.main()
