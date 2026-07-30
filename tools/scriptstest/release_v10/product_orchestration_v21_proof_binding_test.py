#!/usr/bin/env python3
"""Product Orchestration V21 proof-binding successor checks."""

from __future__ import annotations

import hashlib
import importlib.util
import json
from pathlib import Path
import subprocess
import sys
import unittest


ROOT = Path(__file__).resolve().parents[3]
MODULE = ROOT / "scripts/release/v1_0/product_orchestration_v21.py"
VALIDATOR = ROOT / "scripts/release/v1_0/validate-v1-roadmap-v21.py"
V20_MANIFEST = ROOT / "docs/contracts/release/v1-authority-manifest.v20.json"
V20_MANIFEST_SHA256 = (
    "654378268a54446632f0ba8f545b3a817310ff818f577dddff9e49afc214113b"
)


def load_module():
    spec = importlib.util.spec_from_file_location(
        "product_orchestration_v21", MODULE
    )
    if spec is None or spec.loader is None:
        raise AssertionError("V21 renderer is unavailable")
    module = importlib.util.module_from_spec(spec)
    sys.modules[spec.name] = module
    spec.loader.exec_module(module)
    return module


def proof_refs(generation):
    return {
        row["task_id"]: {
            "task_id": row["task_id"],
            "task_semantic_sha256": row["task_semantic_sha256"],
            "proof_contract_sha256": row["proof_contract_sha256"],
            "expanded_case_count": row["expanded_case_count"],
            "expanded_case_manifest_sha256": row[
                "expanded_case_manifest_sha256"
            ],
        }
        for row in generation["proof_modules"]["proof_contracts"]
    }


class ProductOrchestrationV21ProofBindingTest(unittest.TestCase):
    def test_v20_predecessor_bytes_are_immutable(self):
        self.assertEqual(
            hashlib.sha256(V20_MANIFEST.read_bytes()).hexdigest(),
            V20_MANIFEST_SHA256,
        )

    def test_v20_exposes_the_repaired_failure(self):
        task_io = json.loads(
            (
                ROOT
                / "docs/contracts/release/v1-roadmap-task-io.v20.json"
            ).read_text()
        )
        proofs = json.loads(
            (
                ROOT
                / "docs/contracts/release/v1-roadmap-proof-modules.v20.json"
            ).read_text()
        )
        expected = proof_refs({"proof_modules": proofs})
        mismatches = [
            row["task_id"]
            for row in [*task_io["bootstrap_tasks"], *task_io["tasks"]]
            if row["proof_contract_ref"] != expected[row["task_id"]]
        ]
        self.assertEqual(len(mismatches), 146)

    def test_v21_closes_all_task_io_and_evidence_proof_refs(self):
        module = load_module()
        generation = module.load_generation(ROOT)
        module.validate_generation(ROOT, generation)
        expected = proof_refs(generation)
        task_io_rows = [
            *generation["task_io"]["bootstrap_tasks"],
            *generation["task_io"]["tasks"],
        ]
        evidence_rows = [
            *generation["evidence"]["bootstrap_contracts"],
            *generation["evidence"]["contracts"],
        ]
        self.assertEqual(len(task_io_rows), 146)
        self.assertEqual(len(evidence_rows), 146)
        self.assertTrue(
            all(
                row["proof_contract_ref"] == expected[row["task_id"]]
                for row in task_io_rows
            )
        )
        self.assertTrue(
            all(
                row["proof_contract_ref"] == expected[row["task_id"]]
                for row in evidence_rows
            )
        )

    def test_v21_removes_stale_direct_authority_locators(self):
        module = load_module()
        encoded = json.dumps(module.load_generation(ROOT), sort_keys=True)
        for stale in (
            "v1-roadmap-task-graph.v17.json",
            "v1-roadmap-task-graph.v19.json",
            "v1-roadmap-task-graph.v20.json",
            "v1-roadmap-task-io.v17.json",
            "v1-roadmap-task-io.v19.json",
            "v1-roadmap-task-io.v20.json",
            "v1-roadmap-evidence-contracts.v19.json",
            "v1-roadmap-proof-modules.v20.json",
            "v1-roadmap-proof-cases.v20.json",
        ):
            self.assertNotIn(stale, encoded)
        for current in (
            "v1-roadmap-task-graph.v21.json",
            "v1-roadmap-task-io.v21.json",
            "v1-roadmap-evidence-contracts.v20.json",
            "v1-roadmap-proof-modules.v21.json",
            "v1-roadmap-proof-cases.v21.json",
        ):
            self.assertIn(current, encoded)

    def test_v21_preserves_v1_003_local_frontier(self):
        module = load_module()
        report = module.readiness_report(ROOT, module.load_generation(ROOT))
        self.assertEqual(report["repository_local_phase_ids"], [
            "V1-003#implementation"
        ])
        self.assertEqual(report["proof_ref_mismatch_count"], 0)
        self.assertEqual(report["stale_direct_authority_locator_count"], 0)

    def test_v21_validator_and_renderer_are_current(self):
        module = load_module()
        rendered = subprocess.run(
            [sys.executable, str(MODULE), "--check"],
            cwd=ROOT,
            check=False,
            text=True,
            capture_output=True,
        )
        self.assertEqual(
            rendered.returncode, 0, rendered.stdout + rendered.stderr
        )
        checked = subprocess.run(
            [sys.executable, str(VALIDATOR), "--check"],
            cwd=ROOT,
            check=False,
            text=True,
            capture_output=True,
        )
        self.assertEqual(
            checked.returncode, 0, checked.stdout + checked.stderr
        )
        report = json.loads(checked.stdout)
        self.assertEqual(report["status"], "PASS")
        self.assertEqual(report["unified_task_count"], 146)
        self.assertEqual(report["proof_ref_mismatch_count"], 0)

    def test_active_pointer_is_complete_and_published_last(self):
        module = load_module()
        self.assertEqual(module.ACTIVE_POINTER, module.OUTPUT_ORDER[-1])
        manifest = json.loads((ROOT / module.ACTIVE_POINTER).read_text())
        self.assertEqual(manifest["manifest_version"], 21)
        self.assertEqual(manifest["generation"], "product-orchestration-v21")
        self.assertEqual(manifest["predecessor"]["path"], module.V20_POINTER)
        self.assertEqual(
            manifest["predecessor"]["sha256"], V20_MANIFEST_SHA256
        )
        self.assertEqual(
            [row["path"] for row in manifest["content_rows"]],
            list(module.OUTPUT_ORDER[:-1]),
        )

    def test_v21_rejects_partial_or_stale_generation(self):
        module = load_module()
        outputs = module._render_outputs(ROOT)
        partial = dict(outputs)
        partial.pop(module.OUTPUT_ORDER[0])
        with self.assertRaises(module.ValidationFailure):
            module._validate_output_bytes(ROOT, partial)
        stale = dict(outputs)
        stale[module.OUTPUT_ORDER[0]] += b"\n"
        with self.assertRaises(module.ValidationFailure):
            module._validate_output_bytes(ROOT, stale)


if __name__ == "__main__":
    unittest.main()
