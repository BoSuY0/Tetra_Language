#!/usr/bin/env python3
"""Product Orchestration V25 proof-case identity successor checks."""

from __future__ import annotations

import hashlib
import importlib.util
import json
from pathlib import Path
import subprocess
import sys
import unittest


ROOT = Path(__file__).resolve().parents[3]
MODULE = ROOT / "scripts/release/v1_0/product_orchestration_v25.py"
VALIDATOR = ROOT / "scripts/release/v1_0/validate-v1-roadmap-v25.py"
V24_MANIFEST = ROOT / "docs/contracts/release/v1-authority-manifest.v24.json"
V24_MANIFEST_SHA256 = (
    "98b2f91e71fb4ef759c96c8abc70a5e57bad1965df6371e584c131eaef56b701"
)


def load_module():
    if not MODULE.is_file():
        raise AssertionError("V25 renderer is unavailable")
    spec = importlib.util.spec_from_file_location(
        "product_orchestration_v25", MODULE
    )
    if spec is None or spec.loader is None:
        raise AssertionError("V25 renderer is unavailable")
    module = importlib.util.module_from_spec(spec)
    sys.modules[spec.name] = module
    spec.loader.exec_module(module)
    return module


class ProductOrchestrationV25ProofCaseIdentityTest(unittest.TestCase):
    def test_v24_predecessor_bytes_are_immutable(self):
        self.assertEqual(
            hashlib.sha256(V24_MANIFEST.read_bytes()).hexdigest(),
            V24_MANIFEST_SHA256,
        )

    def test_v24_reproduces_cross_task_case_identity(self):
        registry = json.loads(
            (
                ROOT / "docs/contracts/release/v1-roadmap-proof-cases.v24.json"
            ).read_text()
        )
        manifest = next(
            row
            for row in registry["task_case_manifests"]
            if row["task_id"] == "V1-004"
        )
        bad = [
            row
            for row in manifest["cases"]
            if not row["case_id"].startswith("V1-004.")
        ]
        self.assertEqual(len(bad), 48)
        self.assertTrue(all(
            row["case_id"].startswith("V1-003.U04-OUTPUT.")
            and row["task_id"] == "V1-004"
            for row in bad
        ))

    def test_v25_repairs_every_case_identity_and_runner_binding(self):
        module = load_module()
        generation = module.load_generation(ROOT)
        module.validate_generation(ROOT, generation)
        for manifest in generation["proof_cases"]["task_case_manifests"]:
            task_id = manifest["task_id"]
            expected_runner = (
                f"RETROSPECTIVE:{task_id}:CORPUS-WK-EXE-05:"
                "ACCEPT-WK-EXE-06"
                if task_id.startswith("WK-EXE-")
                else f"IN-TASK:{task_id}"
            )
            self.assertTrue(manifest["cases"])
            self.assertTrue(all(
                row["task_id"] == task_id
                and row["case_id"].startswith(task_id + ".")
                and row["runner_binding_id"] == expected_runner
                for row in manifest["cases"]
            ))

    def test_v25_changes_only_v1_004_case_identity_semantics(self):
        module = load_module()
        predecessor = module._V24.load_generation(ROOT)
        successor = module.load_generation(ROOT)
        old_manifests = {
            row["task_id"]: row
            for row in predecessor["proof_cases"]["task_case_manifests"]
        }
        new_manifests = {
            row["task_id"]: row
            for row in successor["proof_cases"]["task_case_manifests"]
        }
        self.assertEqual(set(old_manifests), set(new_manifests))
        changed = [
            task_id
            for task_id in sorted(old_manifests)
            if module._normalized_manifest(old_manifests[task_id])
            != module._normalized_manifest(new_manifests[task_id])
        ]
        self.assertEqual(changed, ["V1-004"])

    def test_v25_validator_and_renderer_are_current(self):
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
        self.assertEqual(manifest["manifest_version"], 25)
        self.assertEqual(manifest["generation"], "product-orchestration-v25")
        self.assertEqual(manifest["predecessor"]["path"], module.V24_POINTER)
        self.assertEqual(
            manifest["predecessor"]["sha256"], V24_MANIFEST_SHA256
        )


if __name__ == "__main__":
    unittest.main()
