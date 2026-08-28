#!/usr/bin/env python3
"""Product Orchestration V140 Rust signed-manifest size recovery authority checks."""

from __future__ import annotations

import hashlib
import importlib.util
import json
from pathlib import Path
import sys
import unittest


ROOT = Path(__file__).resolve().parents[3]
MODULE = ROOT / "scripts/release/v1_0/product_orchestration_v140.py"


def load_module():
    spec = importlib.util.spec_from_file_location("product_orchestration_v140_test", MODULE)
    if spec is None or spec.loader is None:
        raise AssertionError("V140 renderer is unavailable")
    module = importlib.util.module_from_spec(spec)
    sys.modules[spec.name] = module
    spec.loader.exec_module(module)
    return module


class ProductOrchestrationV140RustSignedManifestSizeSuccessorTest(unittest.TestCase):
    @classmethod
    def setUpClass(cls):
        cls.module = load_module()
        cls.generation = cls.module._build_generation(ROOT)
        cls.outputs = cls.module._render_outputs(ROOT)

    def test_predecessor_and_native_v33_authority_are_exact(self):
        self.assertEqual(
            hashlib.sha256((ROOT / self.module.V139_POINTER).read_bytes()).hexdigest(),
            self.module.V139_POINTER_SHA256,
        )
        self.assertEqual(
            hashlib.sha256((ROOT / self.module.NATIVE_AUTHORITY_PATH).read_bytes()).hexdigest(),
            self.module.NATIVE_AUTHORITY_SHA256,
        )
        self.assertEqual(
            self.generation["native_authority"],
            {
                "decision_id": "TD-010F-A8-PRODUCT-CAPSULE-V33",
                "integration_state": "ACTIVE_RUST_SIGNED_CHANNEL_MANIFEST_SIZE_RECOVERY",
                "path": self.module.NATIVE_AUTHORITY_PATH,
                "sha256": self.module.NATIVE_AUTHORITY_SHA256,
            },
        )

    def test_twenty_two_attempts_are_consumed_and_current_task_capture_is_forbidden(self):
        transition = self.generation["transition_policy"]
        self.assertEqual(len(self.module.CONSUMED_ATTEMPT_IDS), 22)
        self.assertEqual(
            transition["authority_repair_consumed_attempt_ids"],
            self.module.CONSUMED_ATTEMPT_IDS,
        )
        self.assertTrue(transition["authority_repair_fresh_receipt_required"])
        self.assertFalse(transition["authority_repair_current_task_capture_authorized"])
        self.assertTrue(transition["authority_repair_future_separate_authority_required"])
        invalidation = self.generation["invalidation"]["authority_successor_invalidation"]
        self.assertEqual(
            invalidation["failed_attempt_receipt_state"],
            "ALL_TWENTY_TWO_CONSUMED",
        )
        self.assertEqual(
            invalidation["capture_command_change"],
            "NONE_KEEP_V33_RECIPE_V19_REGISTRY_V18_DESTINATION_SET_AND_OUTPUT_ROOTS",
        )
        self.assertEqual(
            invalidation["producer_change"],
            "SIGNED_CHANNEL_MANIFEST_EXPECTED_BYTES_USE_SELECTED_DATA_OBJECT",
        )
        self.assertFalse(invalidation["external_publication_authorized"])

    def test_v1_000a_commands_bind_native_v33_outputs(self):
        task = next(
            row
            for row in self.generation["task_io"]["tasks"]
            if row["task_id"] == "V1-000A"
        )
        commands = {row["id"]: row for row in task["commands"]}
        self.assertEqual(commands["V1-000A.tdd.1"]["argv"], self.module.TDD_1)
        self.assertEqual(commands["V1-000A.tdd.2"]["argv"], self.module.TDD_2)
        self.assertEqual(commands["V1-000A.tdd.3"]["argv"], self.module.TDD_3)
        joined = "\n".join(task["evidence_requirements"])
        self.assertIn("recipe V19", joined)
        self.assertIn("twenty-two preserved HOST_I failures", joined)
        self.assertIn("SL-RUST-1_90_0", joined)
        self.assertIn("selected MANIFEST authentication object", joined)
        self.assertIn("pair verifier selects V33", joined)
        self.assertIn("AMD must not start until Intel succeeds", joined)

    def test_capability_binds_v33_and_future_capture_boundary(self):
        capability = next(
            row
            for row in self.generation["capabilities"]["capabilities"]
            if row["capability_id"] == self.module.CAPABILITY_ID
        )
        self.assertIn("exact V33 recipe V19", capability["dispatch_requirement"])
        self.assertIn("current task's one-attempt allowance is exhausted", capability["freshness"])
        self.assertIn("selected MANIFEST authentication object", capability["dispatch_requirement"])
        self.assertIn("AMD waits for Intel success", capability["freshness"])
        self.assertIn("gnu-mirror-locator-drift", capability["invalidation"])
        self.assertIn("signed-channel-manifest-byte-authority-drift", capability["invalidation"])
        self.assertEqual(
            capability["receipt_binding"],
            [
                "site_id",
                "independence_domain",
                "destination_set_sha256",
                "recipe_id",
                "command_registry_id",
                "network_policy",
                "credential_absence_proof",
                "repository_absence_proof",
                "single_dns_resolution",
            ],
        )

    def test_manifest_is_complete_canonical_and_predecessor_bound(self):
        self.assertEqual(tuple(self.outputs), self.module.OUTPUT_ORDER)
        manifest = json.loads(self.outputs[self.module.ACTIVE_POINTER])
        self.assertEqual(manifest["manifest_version"], 140)
        self.assertEqual(manifest["generation"], "product-orchestration-v140")
        self.assertEqual(
            manifest["predecessor"],
            {
                "path": self.module.V139_POINTER,
                "sha256": self.module.V139_POINTER_SHA256,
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

    def test_readiness_waits_for_real_external_capture(self):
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
        self.assertEqual(
            self.module._repair_rows_digest(),
            self.module.REPAIR_ROWS_SHA256,
        )
        self.assertEqual(
            self.module._path_set_digest(),
            self.module.SOURCE_PATH_SET_SHA256,
        )
        self.assertIn(self.module.V138_FAILURE_PATH, self.module.SOURCE_PATHS)
        self.assertIn(self.module.V139_FAILURE_PATH, self.module.SOURCE_PATHS)
        self.assertIn(self.module.GNU_MIRROR_DIAGNOSTIC_PATH, self.module.SOURCE_PATHS)
        self.assertIn(self.module.RUST_MANIFEST_DIAGNOSTIC_PATH, self.module.SOURCE_PATHS)
        self.assertIn(self.module.RECIPE_PATH, self.module.SOURCE_PATHS)
        self.assertIn(self.module.REGISTRY_PATH, self.module.SOURCE_PATHS)

    def test_producer_repair_is_bound_without_native_authority_change(self):
        producer = ROOT / "tools/cmd/capture-native-bootstrap-sources/main.go"
        producer_test = ROOT / "tools/cmd/capture-native-bootstrap-sources/main_test.go"
        self.assertEqual(
            hashlib.sha256(producer.read_bytes()).hexdigest(),
            "e4c8dc7d982c601f8a79ca7714725c3e34ed4f980aa3701eba962b1d72b18f16",
        )
        self.assertEqual(
            hashlib.sha256(producer_test.read_bytes()).hexdigest(),
            "e13b87846f8da54596f8e4b20a8b7600764d0750192a95f4190f1edef8c709bb",
        )
        invalidation = self.generation["invalidation"]["authority_successor_invalidation"]
        self.assertEqual(
            invalidation["latest_failed_attempt_source_identity_state"],
            "SL_RUST_1_90_0_OBSERVED",
        )
        self.assertEqual(
            invalidation["latest_failed_attempt_signed_payload_counts_state"],
            "CONSUMED_948974_EXPECTED_USED_272348992",
        )


if __name__ == "__main__":
    unittest.main()
