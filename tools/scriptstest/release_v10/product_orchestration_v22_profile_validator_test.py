#!/usr/bin/env python3
"""Product Orchestration V22 V1-003 validator-ownership checks."""

from __future__ import annotations

import hashlib
import importlib.util
import json
from pathlib import Path
import subprocess
import sys
import unittest


ROOT = Path(__file__).resolve().parents[3]
MODULE = ROOT / "scripts/release/v1_0/product_orchestration_v22.py"
VALIDATOR = ROOT / "scripts/release/v1_0/validate-v1-roadmap-v22.py"
V21_MANIFEST = ROOT / "docs/contracts/release/v1-authority-manifest.v21.json"
V21_MANIFEST_SHA256 = (
    "1f3e6c561b39a93067e339d883b850f516d20a7e82c68581cdd8a70f3186ee88"
)
PROFILE_VALIDATOR = "tools/cmd/validate-v1-profiles"


def load_module():
    spec = importlib.util.spec_from_file_location(
        "product_orchestration_v22", MODULE
    )
    if spec is None or spec.loader is None:
        raise AssertionError("V22 renderer is unavailable")
    module = importlib.util.module_from_spec(spec)
    sys.modules[spec.name] = module
    spec.loader.exec_module(module)
    return module


class ProductOrchestrationV22ProfileValidatorTest(unittest.TestCase):
    def test_v21_predecessor_bytes_are_immutable(self):
        self.assertEqual(
            hashlib.sha256(V21_MANIFEST.read_bytes()).hexdigest(),
            V21_MANIFEST_SHA256,
        )

    def test_v21_exposes_missing_machine_validator_output(self):
        task_io = json.loads(
            (
                ROOT
                / "docs/contracts/release/v1-roadmap-task-io.v21.json"
            ).read_text()
        )
        row = next(
            item for item in task_io["tasks"] if item["task_id"] == "V1-003"
        )
        self.assertNotIn(PROFILE_VALIDATOR, row["declared_output_locators"])
        self.assertFalse(
            any(path["locator"] == PROFILE_VALIDATOR for path in row["paths"])
        )

    def test_v22_assigns_profile_validator_to_v1_003(self):
        module = load_module()
        generation = module.load_generation(ROOT)
        module.validate_generation(ROOT, generation)
        task_io = {
            row["task_id"]: row for row in generation["task_io"]["tasks"]
        }["V1-003"]
        path = next(
            row for row in task_io["paths"]
            if row["locator"] == PROFILE_VALIDATOR
        )
        self.assertEqual(path["role"], "new")
        self.assertEqual(path["kind"], "directory")
        self.assertEqual(path["access"], "write")
        self.assertEqual(path["output_owner"], "V1-003")
        self.assertEqual(path["baseline_state"], "must_be_absent")
        self.assertIn(PROFILE_VALIDATOR, task_io["declared_output_locators"])
        self.assertIn(
            {
                "locator": PROFILE_VALIDATOR,
                "producer_command_id": "V1-003.implementation_producer.0",
                "transform_index": 0,
                "publication_boundary": "PRIVATE_STAGE_BEFORE_INTEGRATION",
            },
            task_io["command_output_edges"],
        )

    def test_v22_closes_profile_validator_proof_and_evidence(self):
        module = load_module()
        generation = module.load_generation(ROOT)
        proof = next(
            row
            for row in generation["proof_modules"]["proof_contracts"]
            if row["task_id"] == "V1-003"
        )
        claim_id = "TASK.V1-003.OUTPUT." + hashlib.sha256(
            PROFILE_VALIDATOR.encode()
        ).hexdigest()
        claim = next(
            row for row in proof["done_claims"] if row["claim_id"] == claim_id
        )
        self.assertEqual(claim["predicate_module_id"], "DECLARED_TREE_OUTPUT_V1")
        self.assertEqual(claim["output_locator_ids"], [PROFILE_VALIDATOR])
        aggregate = next(
            row
            for row in proof["done_claims"]
            if row["claim_kind"] == "TASK_AGGREGATE"
        )
        self.assertIn(claim_id, aggregate["predicate_parameters"][
            "required_claim_ids"
        ])
        contract = next(
            row
            for row in generation["evidence"]["contracts"]
            if row["task_id"] == "V1-003"
        )
        self.assertIn(claim_id, contract["claim_ids"])
        artifact = next(
            row
            for row in contract["validator_dispatch"]["artifact_contracts"]
            if row["locator"] == PROFILE_VALIDATOR
        )
        self.assertEqual(artifact["content_contract_kind"], "TREE")
        self.assertEqual(artifact["predicate_module_id"], "DECLARED_TREE_OUTPUT_V1")

    def test_v22_expands_profile_validator_failure_cases(self):
        module = load_module()
        generation = module.load_generation(ROOT)
        proof = next(
            row
            for row in generation["proof_modules"]["proof_contracts"]
            if row["task_id"] == "V1-003"
        )
        family = next(
            row
            for row in proof["universal_case_families"]
            if row["family_id"] == "U04-OUTPUT"
        )
        self.assertIn(PROFILE_VALIDATOR, family["selector_ids"])
        self.assertEqual(family["expected_expanded_case_count"], 15)
        manifest = next(
            row
            for row in generation["proof_cases"]["task_case_manifests"]
            if row["task_id"] == "V1-003"
        )
        cases = [
            row for row in manifest["cases"]
            if row["source_id"] == "U04-OUTPUT"
            and row["selector_id"] == PROFILE_VALIDATOR
        ]
        self.assertEqual(len(cases), 3)
        self.assertTrue(
            all(
                PROFILE_VALIDATOR in row["evidence_output_locator_ids"]
                for row in manifest["cases"]
            )
        )

    def test_v22_preserves_proof_refs_and_local_frontier(self):
        module = load_module()
        report = module.readiness_report(ROOT, module.load_generation(ROOT))
        self.assertEqual(report["repository_local_phase_ids"], [
            "V1-003#implementation"
        ])
        self.assertEqual(report["proof_ref_mismatch_count"], 0)
        self.assertEqual(report["profile_validator_output_count"], 1)

    def test_v22_validator_and_renderer_are_current(self):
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
        self.assertEqual(report["profile_validator_output_count"], 1)

    def test_active_pointer_is_complete_and_published_last(self):
        module = load_module()
        self.assertEqual(module.ACTIVE_POINTER, module.OUTPUT_ORDER[-1])
        manifest = json.loads((ROOT / module.ACTIVE_POINTER).read_text())
        self.assertEqual(manifest["manifest_version"], 22)
        self.assertEqual(manifest["generation"], "product-orchestration-v22")
        self.assertEqual(manifest["predecessor"]["path"], module.V21_POINTER)
        self.assertEqual(
            manifest["predecessor"]["sha256"], V21_MANIFEST_SHA256
        )


if __name__ == "__main__":
    unittest.main()
