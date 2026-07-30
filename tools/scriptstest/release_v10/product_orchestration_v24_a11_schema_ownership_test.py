#!/usr/bin/env python3
"""Product Orchestration V24 A11 schema-ownership checks."""

from __future__ import annotations

import hashlib
import importlib.util
import json
from pathlib import Path
import subprocess
import sys
import unittest


ROOT = Path(__file__).resolve().parents[3]
MODULE = ROOT / "scripts/release/v1_0/product_orchestration_v24.py"
VALIDATOR = ROOT / "scripts/release/v1_0/validate-v1-roadmap-v24.py"
V23_MANIFEST = ROOT / "docs/contracts/release/v1-authority-manifest.v23.json"
V23_MANIFEST_SHA256 = (
    "2cba1c05fc515bce4a4d6465bc032eb363c0d94a051abea6fcf046e307a8fe5e"
)
CAPABILITY_SCHEMA = (
    "docs/contracts/release/external-capability-receipt.v1.schema.json"
)


def load_module():
    spec = importlib.util.spec_from_file_location(
        "product_orchestration_v24", MODULE
    )
    if spec is None or spec.loader is None:
        raise AssertionError("V24 renderer is unavailable")
    module = importlib.util.module_from_spec(spec)
    sys.modules[spec.name] = module
    spec.loader.exec_module(module)
    return module


class ProductOrchestrationV24A11SchemaOwnershipTest(unittest.TestCase):
    def test_v23_predecessor_bytes_are_immutable(self):
        self.assertEqual(
            hashlib.sha256(V23_MANIFEST.read_bytes()).hexdigest(),
            V23_MANIFEST_SHA256,
        )

    def test_v23_exposes_stale_v1_004_output_claim(self):
        task_io = json.loads(
            (
                ROOT / "docs/contracts/release/v1-roadmap-task-io.v23.json"
            ).read_text()
        )
        row = next(
            item for item in task_io["tasks"] if item["task_id"] == "V1-004"
        )
        path = next(
            item for item in row["paths"]
            if item["locator"] == CAPABILITY_SCHEMA
        )
        self.assertEqual(path["producer"], "V1-000A")
        self.assertIsNone(path["output_owner"])
        self.assertNotIn(CAPABILITY_SCHEMA, row["declared_output_locators"])
        self.assertTrue(any(
            edge["locator"] == CAPABILITY_SCHEMA
            for edge in row["command_output_edges"]
        ))

    def test_v24_removes_v1_004_output_ownership(self):
        module = load_module()
        generation = module.load_generation(ROOT)
        module.validate_generation(ROOT, generation)
        graph = next(
            item for item in generation["task_graph"]["tasks"]
            if item["id"] == "V1-004"
        )
        self.assertIn(
            f"G:{CAPABILITY_SCHEMA}",
            graph["authored_task_detail"]["files"],
        )
        self.assertNotIn(
            f"N:{CAPABILITY_SCHEMA}",
            graph["authored_task_detail"]["files"],
        )
        task_io = next(
            item for item in generation["task_io"]["tasks"]
            if item["task_id"] == "V1-004"
        )
        self.assertNotIn(CAPABILITY_SCHEMA, task_io["declared_output_locators"])
        self.assertFalse(any(
            edge["locator"] == CAPABILITY_SCHEMA
            for edge in task_io["command_output_edges"]
        ))
        self.assertFalse(any(
            CAPABILITY_SCHEMA in requirement
            for requirement in task_io["evidence_requirements"]
        ))

    def test_v24_closes_proof_evidence_and_cases(self):
        module = load_module()
        generation = module.load_generation(ROOT)
        proof = next(
            item for item in generation["proof_modules"]["proof_contracts"]
            if item["task_id"] == "V1-004"
        )
        self.assertFalse(any(
            CAPABILITY_SCHEMA in claim.get("output_locator_ids", [])
            for claim in proof["done_claims"]
        ))
        family = next(
            item for item in proof["universal_case_families"]
            if item["family_id"] == "U04-OUTPUT"
        )
        self.assertNotIn(CAPABILITY_SCHEMA, family["selector_ids"])
        self.assertEqual(family["expected_expanded_case_count"], 48)
        cases = next(
            item for item in generation["proof_cases"]["task_case_manifests"]
            if item["task_id"] == "V1-004"
        )
        self.assertEqual(cases["expanded_case_count"], 199)
        self.assertFalse(any(
            case.get("selector_id") == CAPABILITY_SCHEMA
            or CAPABILITY_SCHEMA in case["evidence_output_locator_ids"]
            for case in cases["cases"]
        ))
        evidence = next(
            item for item in generation["evidence"]["contracts"]
            if item["task_id"] == "V1-004"
        )
        self.assertFalse(any(
            artifact["locator"] == CAPABILITY_SCHEMA
            for artifact in evidence["validator_dispatch"]["artifact_contracts"]
        ))

    def test_v24_repairs_v1_004e_producer_provenance(self):
        module = load_module()
        generation = module.load_generation(ROOT)
        task_io = next(
            item for item in generation["task_io"]["tasks"]
            if item["task_id"] == "V1-004E"
        )
        path = next(
            item for item in task_io["paths"]
            if item["locator"] == CAPABILITY_SCHEMA
        )
        self.assertEqual(path["producer"], "V1-000A")
        self.assertEqual(path["baseline_producer"], "V1-000A")
        self.assertEqual(path["producer_closure"], ["V1-000A"])
        self.assertIsNone(path["output_owner"])

    def test_v24_validator_and_renderer_are_current(self):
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
        self.assertEqual(manifest["manifest_version"], 24)
        self.assertEqual(manifest["generation"], "product-orchestration-v24")
        self.assertEqual(manifest["predecessor"]["path"], module.V23_POINTER)
        self.assertEqual(
            manifest["predecessor"]["sha256"], V23_MANIFEST_SHA256
        )


if __name__ == "__main__":
    unittest.main()
