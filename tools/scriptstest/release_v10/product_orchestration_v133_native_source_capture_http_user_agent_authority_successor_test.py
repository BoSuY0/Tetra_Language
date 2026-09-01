#!/usr/bin/env python3
"""Product Orchestration V133 exact HTTP user-agent successor checks."""

from __future__ import annotations

import hashlib
import importlib.util
import json
from pathlib import Path
import sys
import unittest


ROOT = Path(__file__).resolve().parents[3]
MODULE = ROOT / "scripts/release/v1_0/product_orchestration_v133.py"


def load_module():
    spec = importlib.util.spec_from_file_location("product_orchestration_v133_test", MODULE)
    if spec is None or spec.loader is None:
        raise AssertionError("V133 renderer is unavailable")
    module = importlib.util.module_from_spec(spec)
    sys.modules[spec.name] = module
    spec.loader.exec_module(module)
    return module


class ProductOrchestrationV133HTTPUserAgentSuccessorTest(unittest.TestCase):
    @classmethod
    def setUpClass(cls):
        cls.module = load_module()
        cls.generation = cls.module._build_generation(ROOT)
        cls.outputs = cls.module._render_outputs(ROOT)

    def test_predecessor_and_native_authority_are_exact(self):
        self.assertEqual(
            hashlib.sha256((ROOT / self.module.V132_POINTER).read_bytes()).hexdigest(),
            self.module.V132_POINTER_SHA256,
        )
        self.assertEqual(
            hashlib.sha256((ROOT / self.module.NATIVE_AUTHORITY_PATH).read_bytes()).hexdigest(),
            self.module.NATIVE_AUTHORITY_SHA256,
        )
        self.assertEqual(
            self.generation["native_authority"],
            {
                "decision_id": "TD-010F-A8-PRODUCT-CAPSULE-V31",
                "integration_state": "ACTIVE_EXACT_HTTP_USER_AGENT_REPAIR",
                "path": self.module.NATIVE_AUTHORITY_PATH,
                "sha256": self.module.NATIVE_AUTHORITY_SHA256,
            },
        )

    def test_fifteen_attempts_are_consumed_and_recovery_is_fresh(self):
        transition = self.generation["transition_policy"]
        self.assertEqual(len(self.module.CONSUMED_ATTEMPT_IDS), 15)
        self.assertEqual(
            transition["authority_repair_consumed_attempt_ids"],
            self.module.CONSUMED_ATTEMPT_IDS,
        )
        self.assertTrue(transition["authority_repair_fresh_receipt_required"])
        invalidation = self.generation["invalidation"]["authority_successor_invalidation"]
        self.assertEqual(invalidation["failed_attempt_receipt_state"], "ALL_FIFTEEN_CONSUMED")
        self.assertEqual(invalidation["latest_failed_attempt_terminal_context_state"], "EMITTED_QUERY_FREE")
        self.assertFalse(invalidation["external_publication_authorized"])

    def test_v1_000a_commands_bind_native_v31_outputs(self):
        task = next(row for row in self.generation["task_io"]["tasks"] if row["task_id"] == "V1-000A")
        commands = {row["id"]: row for row in task["commands"]}
        self.assertEqual(commands["V1-000A.tdd.1"]["argv"], self.module.TDD_1)
        self.assertEqual(commands["V1-000A.tdd.2"]["argv"], self.module.TDD_2)
        self.assertEqual(commands["V1-000A.tdd.3"]["argv"], self.module.TDD_3)
        joined = "\n".join(task["evidence_requirements"])
        self.assertIn("Tetra-Native-Source-Capture/1.0", joined)
        self.assertIn("Recipe V17", joined)
        self.assertIn("fifteen preserved HOST_I failures", joined)

    def test_capability_binds_exact_user_agent_generation(self):
        capability = next(
            row for row in self.generation["capabilities"]["capabilities"]
            if row["capability_id"] == self.module.CAPABILITY_ID
        )
        self.assertIn("exact V31 recipe V17", capability["dispatch_requirement"])
        self.assertIn("Tetra-Native-Source-Capture/1.0", capability["dispatch_requirement"])
        self.assertIn("query-free bounded HTTP terminal failure context", capability["dispatch_requirement"])
        self.assertIn("terminal-diagnostic-query-disclosure", capability["invalidation"])
        self.assertIn("http-user-agent-drift", capability["invalidation"])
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
        self.assertEqual(manifest["manifest_version"], 133)
        self.assertEqual(manifest["generation"], "product-orchestration-v133")
        self.assertEqual(
            manifest["predecessor"],
            {
                "path": self.module.V132_POINTER,
                "sha256": self.module.V132_POINTER_SHA256,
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
        self.assertEqual(report["waiting_external_capability_ids"], [self.module.CAPABILITY_ID])
        self.assertFalse(report["external_publication_authorized"])

    def test_authority_contract_and_source_inventory_are_exact(self):
        self.module.validate_authority_successor(ROOT)
        self.module._validate_source_semantics(ROOT)
        self.assertEqual(self.module._repair_rows_digest(), self.module.REPAIR_ROWS_SHA256)
        self.assertEqual(self.module._path_set_digest(), self.module.SOURCE_PATH_SET_SHA256)
        self.assertIn("scripts/release/v1_0/product_orchestration_v133.py", self.module.SOURCE_PATHS)
        self.assertIn(self.module.V132_FAILURE_PATH, self.module.SOURCE_PATHS)
        self.assertIn(self.module.HTTP_USER_AGENT_DIAGNOSTIC_PATH, self.module.SOURCE_PATHS)


if __name__ == "__main__":
    unittest.main()
