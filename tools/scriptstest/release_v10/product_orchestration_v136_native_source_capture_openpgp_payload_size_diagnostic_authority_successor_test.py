#!/usr/bin/env python3
"""Product Orchestration V136 OpenPGP payload-size diagnostic checks."""

from __future__ import annotations

import hashlib
import importlib.util
import json
from pathlib import Path
import sys
import unittest


ROOT = Path(__file__).resolve().parents[3]
MODULE = ROOT / "scripts/release/v1_0/product_orchestration_v136.py"


def load_module():
    spec = importlib.util.spec_from_file_location("product_orchestration_v136_test", MODULE)
    if spec is None or spec.loader is None:
        raise AssertionError("V136 renderer is unavailable")
    module = importlib.util.module_from_spec(spec)
    sys.modules[spec.name] = module
    spec.loader.exec_module(module)
    return module


class ProductOrchestrationV136OpenPGPPayloadSizeDiagnosticSuccessorTest(unittest.TestCase):
    @classmethod
    def setUpClass(cls):
        cls.module = load_module()
        cls.generation = cls.module._build_generation(ROOT)
        cls.outputs = cls.module._render_outputs(ROOT)

    def test_predecessor_and_native_authority_are_exact(self):
        self.assertEqual(
            hashlib.sha256((ROOT / self.module.V135_POINTER).read_bytes()).hexdigest(),
            self.module.V135_POINTER_SHA256,
        )
        self.assertEqual(
            hashlib.sha256((ROOT / self.module.NATIVE_AUTHORITY_PATH).read_bytes()).hexdigest(),
            self.module.NATIVE_AUTHORITY_SHA256,
        )
        self.assertEqual(
            self.generation["native_authority"],
            {
                "decision_id": "TD-010F-A8-PRODUCT-CAPSULE-V32",
                "integration_state": "ACTIVE_OPENPGP_PAYLOAD_SIZE_DIAGNOSTIC",
                "path": self.module.NATIVE_AUTHORITY_PATH,
                "sha256": self.module.NATIVE_AUTHORITY_SHA256,
            },
        )

    def test_eighteen_attempts_are_consumed_and_recovery_is_fresh(self):
        transition = self.generation["transition_policy"]
        self.assertEqual(len(self.module.CONSUMED_ATTEMPT_IDS), 18)
        self.assertEqual(
            transition["authority_repair_consumed_attempt_ids"],
            self.module.CONSUMED_ATTEMPT_IDS,
        )
        self.assertTrue(transition["authority_repair_fresh_receipt_required"])
        invalidation = self.generation["invalidation"]["authority_successor_invalidation"]
        self.assertEqual(invalidation["failed_attempt_receipt_state"], "ALL_EIGHTEEN_CONSUMED")
        self.assertEqual(
            invalidation["latest_failed_attempt_source_identity_state"],
            "UNKNOWN_NOT_EMITTED",
        )
        self.assertEqual(
            invalidation["latest_failed_attempt_capture_class"],
            "SOURCE_ARTIFACT_SIZE_MISMATCH",
        )
        self.assertEqual(
            invalidation["latest_failed_attempt_analysis"],
            "OPENPGP_SIGNED_PAYLOAD_SIZE_MISMATCH",
        )
        self.assertEqual(
            invalidation["latest_failed_attempt_signed_payload_counts_state"],
            "UNKNOWN_NOT_EMITTED",
        )
        self.assertFalse(invalidation["external_publication_authorized"])

    def test_v1_000a_commands_bind_native_v32_outputs(self):
        task = next(
            row for row in self.generation["task_io"]["tasks"]
            if row["task_id"] == "V1-000A"
        )
        commands = {row["id"]: row for row in task["commands"]}
        self.assertEqual(commands["V1-000A.tdd.1"]["argv"], self.module.TDD_1)
        self.assertEqual(commands["V1-000A.tdd.2"]["argv"], self.module.TDD_2)
        self.assertEqual(commands["V1-000A.tdd.3"]["argv"], self.module.TDD_3)
        joined = "\n".join(task["evidence_requirements"])
        self.assertIn("recipe V18", joined)
        self.assertIn("eighteen preserved HOST_I failures", joined)
        self.assertIn("SOURCE_ARTIFACT_SIZE_MISMATCH", joined)
        self.assertIn("no source ID or signed-payload byte counts", joined)
        self.assertIn("acceptance semantics are unchanged", joined)
        self.assertIn("pair verifier selects V32", joined)

    def test_capability_keeps_exact_v32_generation_and_requires_freshness(self):
        capability = next(
            row for row in self.generation["capabilities"]["capabilities"]
            if row["capability_id"] == self.module.CAPABILITY_ID
        )
        self.assertIn("exact V32 recipe V18", capability["dispatch_requirement"])
        self.assertIn("exact MRustC commit and tree", capability["dispatch_requirement"])
        self.assertIn("mrustc-vcs-identity-drift", capability["invalidation"])
        self.assertIn("pair-verifier-authority-drift", capability["invalidation"])
        self.assertIn("transient-network-read-failure-consumed-receipt", capability["invalidation"])
        self.assertIn(
            "openpgp-payload-size-failure-consumed-receipt",
            capability["invalidation"],
        )
        self.assertIn(
            "source-ID-bound OpenPGP payload-size failure context",
            capability["dispatch_requirement"],
        )
        self.assertIn("V135 OpenPGP payload-size failure", capability["freshness"])
        self.assertEqual(
            capability["receipt_binding"],
            [
                "site_id", "independence_domain", "destination_set_sha256", "recipe_id",
                "command_registry_id", "network_policy", "credential_absence_proof",
                "repository_absence_proof", "single_dns_resolution",
            ],
        )

    def test_manifest_is_complete_canonical_and_predecessor_bound(self):
        self.assertEqual(tuple(self.outputs), self.module.OUTPUT_ORDER)
        manifest = json.loads(self.outputs[self.module.ACTIVE_POINTER])
        self.assertEqual(manifest["manifest_version"], 136)
        self.assertEqual(manifest["generation"], "product-orchestration-v136")
        self.assertEqual(
            manifest["predecessor"],
            {
                "path": self.module.V135_POINTER,
                "sha256": self.module.V135_POINTER_SHA256,
                "state": "IMMUTABLE_REPLAY_INPUT",
            },
        )
        self.assertEqual(manifest["content_row_count"], 14)
        self.assertEqual(manifest["source_row_count"], len(self.module.SOURCE_PATHS))
        for path, payload in self.outputs.items():
            if path != self.module.OUTPUT_ORDER[12]:
                self.assertEqual(
                    payload,
                    json.dumps(
                        json.loads(payload),
                        ensure_ascii=False,
                        sort_keys=True,
                        separators=(",", ":"),
                    ).encode(),
                    path,
                )

    def test_readiness_waits_only_for_real_external_capture(self):
        report = self.module.readiness_report(ROOT, self.generation)
        self.assertEqual(report["ready_phase_count"], 0)
        self.assertEqual(report["next_ready_phase"], "V1-000A#evidence")
        self.assertEqual(
            report["waiting_external_capability_ids"],
            [self.module.CAPABILITY_ID],
        )
        self.assertFalse(report["external_publication_authorized"])

    def test_authority_contract_and_source_inventory_are_exact(self):
        self.module.validate_authority_successor(ROOT)
        self.module._validate_source_semantics(ROOT)
        self.assertEqual(self.module._repair_rows_digest(), self.module.REPAIR_ROWS_SHA256)
        self.assertEqual(self.module._path_set_digest(), self.module.SOURCE_PATH_SET_SHA256)
        self.assertIn("scripts/release/v1_0/product_orchestration_v136.py", self.module.SOURCE_PATHS)
        self.assertIn(self.module.V135_POINTER, self.module.SOURCE_PATHS)
        self.assertIn(self.module.V133_FAILURE_PATH, self.module.SOURCE_PATHS)
        self.assertIn(self.module.MRUSTC_DIAGNOSTIC_PATH, self.module.SOURCE_PATHS)
        self.assertIn(self.module.V134_FAILURE_PATH, self.module.SOURCE_PATHS)
        self.assertIn(self.module.NETWORK_DIAGNOSTIC_PATH, self.module.SOURCE_PATHS)
        self.assertIn(self.module.V135_FAILURE_PATH, self.module.SOURCE_PATHS)
        self.assertIn(self.module.OPENPGP_DIAGNOSTIC_PATH, self.module.SOURCE_PATHS)


if __name__ == "__main__":
    unittest.main()
