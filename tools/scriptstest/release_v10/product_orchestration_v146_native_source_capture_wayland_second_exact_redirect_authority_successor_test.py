#!/usr/bin/env python3
"""Product Orchestration V146 second exact Wayland redirect checks."""

from __future__ import annotations

import hashlib
import importlib.util
import json
from pathlib import Path
import sys
import unittest


ROOT = Path(__file__).resolve().parents[3]
MODULE = ROOT / "scripts/release/v1_0/product_orchestration_v146.py"


def load_module():
    spec = importlib.util.spec_from_file_location(
        "product_orchestration_v146_test", MODULE
    )
    if spec is None or spec.loader is None:
        raise AssertionError("V146 renderer is unavailable")
    module = importlib.util.module_from_spec(spec)
    sys.modules[spec.name] = module
    spec.loader.exec_module(module)
    return module


class ProductOrchestrationV146WaylandSecondExactRedirectSuccessorTest(
    unittest.TestCase
):
    @classmethod
    def setUpClass(cls):
        cls.module = load_module()
        cls.generation = cls.module._build_generation(ROOT)
        cls.outputs = cls.module._render_outputs(ROOT)

    def test_predecessor_and_native_v38_authority_are_exact(self):
        self.assertEqual(
            hashlib.sha256(
                (ROOT / self.module.V145_POINTER).read_bytes()
            ).hexdigest(),
            self.module.V145_POINTER_SHA256,
        )
        self.assertEqual(
            hashlib.sha256(
                (ROOT / self.module.NATIVE_AUTHORITY_PATH).read_bytes()
            ).hexdigest(),
            self.module.NATIVE_AUTHORITY_SHA256,
        )
        self.assertEqual(
            self.generation["native_authority"],
            {
                "decision_id": "TD-010F-A8-PRODUCT-CAPSULE-V38",
                "integration_state": (
                    "ACTIVE_SECOND_EXACT_WAYLAND_REDIRECT_AUTHORITY_RECOVERY"
                ),
                "path": self.module.NATIVE_AUTHORITY_PATH,
                "sha256": self.module.NATIVE_AUTHORITY_SHA256,
            },
        )

    def test_twenty_eight_attempts_are_consumed_and_capture_is_forbidden(self):
        transition = self.generation["transition_policy"]
        self.assertEqual(len(self.module.CONSUMED_ATTEMPT_IDS), 28)
        self.assertEqual(
            transition["authority_repair_consumed_attempt_ids"],
            self.module.CONSUMED_ATTEMPT_IDS,
        )
        self.assertTrue(transition["authority_repair_fresh_receipt_required"])
        self.assertFalse(
            transition["authority_repair_current_task_capture_authorized"]
        )
        self.assertTrue(
            transition["authority_repair_future_separate_authority_required"]
        )
        invalidation = self.generation["invalidation"][
            "authority_successor_invalidation"
        ]
        self.assertEqual(
            invalidation["failed_attempt_receipt_state"],
            "ALL_TWENTY_EIGHT_CONSUMED",
        )
        self.assertEqual(
            invalidation["producer_change"],
            "KEEP_SANITIZED_UNLISTED_REDIRECT_CONTEXT",
        )
        self.assertEqual(
            invalidation["recipe_change"],
            "V24_ONE_ADDITIONAL_EXACT_WAYLAND_REDIRECT_TUPLE",
        )
        self.assertFalse(invalidation["external_publication_authorized"])

    def test_v1_000a_commands_advance_to_native_v38_outputs(self):
        task = next(
            row
            for row in self.generation["task_io"]["tasks"]
            if row["task_id"] == "V1-000A"
        )
        commands = {row["id"]: row for row in task["commands"]}
        self.assertEqual(commands["V1-000A.tdd.0"]["argv"], self.module.TDD_0)
        self.assertEqual(commands["V1-000A.tdd.1"]["argv"], self.module.TDD_1)
        self.assertEqual(commands["V1-000A.tdd.2"]["argv"], self.module.TDD_2)
        self.assertEqual(commands["V1-000A.tdd.3"]["argv"], self.module.TDD_3)
        self.assertNotEqual(
            self.module.INTEL_OUTPUT, self.module.PREDECESSOR_INTEL_OUTPUT
        )
        joined = "\n".join(task["evidence_requirements"])
        self.assertIn("twenty-eight preserved HOST_I failures", joined)
        self.assertIn("object-storage destination", joined)
        self.assertIn("pair verifier selects V38", joined)
        self.assertIn("AMD must not start until Intel succeeds", joined)

    def test_capability_binds_v38_second_redirect_and_future_boundary(self):
        capability = next(
            row
            for row in self.generation["capabilities"]["capabilities"]
            if row["capability_id"] == self.module.CAPABILITY_ID
        )
        self.assertIn("exact V38 recipe V24", capability["dispatch_requirement"])
        self.assertIn(
            "exact observed second status-302 redirect",
            capability["dispatch_requirement"],
        )
        self.assertIn("object-storage host/path", capability["dispatch_requirement"])
        self.assertIn(
            "current task's one-attempt allowance is exhausted",
            capability["freshness"],
        )
        self.assertIn("AMD waits for Intel success", capability["freshness"])
        self.assertIn(
            "wayland-second-exact-redirect-authority-drift",
            capability["invalidation"],
        )

    def test_manifest_is_complete_canonical_and_predecessor_bound(self):
        self.assertEqual(tuple(self.outputs), self.module.OUTPUT_ORDER)
        manifest = json.loads(self.outputs[self.module.ACTIVE_POINTER])
        self.assertEqual(manifest["manifest_version"], 146)
        self.assertEqual(manifest["generation"], "product-orchestration-v146")
        self.assertEqual(
            manifest["predecessor"],
            {
                "path": self.module.V145_POINTER,
                "sha256": self.module.V145_POINTER_SHA256,
                "state": "IMMUTABLE_REPLAY_INPUT",
            },
        )
        self.assertEqual(manifest["content_row_count"], 14)
        self.assertEqual(
            manifest["source_row_count"], len(self.module.SOURCE_PATHS)
        )

    def test_readiness_waits_for_new_external_intel_authority(self):
        report = self.module.readiness_report(ROOT, self.generation)
        self.assertEqual(report["ready_phase_count"], 0)
        self.assertEqual(report["next_ready_phase"], "V1-000A#evidence")
        self.assertEqual(
            report["waiting_external_capability_ids"],
            [self.module.CAPABILITY_ID],
        )
        self.assertFalse(report["external_publication_authorized"])

    def test_authority_contract_failure_and_diagnostic_are_exact(self):
        self.module.validate_authority_successor(ROOT)
        self.module._validate_source_semantics(ROOT)
        self.assertEqual(
            self.module._repair_rows_digest(), self.module.REPAIR_ROWS_SHA256
        )
        self.assertEqual(
            self.module._path_set_digest(), self.module.SOURCE_PATH_SET_SHA256
        )
        self.assertIn(self.module.V145_FAILURE_PATH, self.module.SOURCE_PATHS)
        self.assertIn(
            self.module.WAYLAND_REDIRECT_DIAGNOSTIC_PATH,
            self.module.SOURCE_PATHS,
        )
        self.assertEqual(
            hashlib.sha256(
                (ROOT / self.module.V145_FAILURE_PATH).read_bytes()
            ).hexdigest(),
            "72f1872f5c7d6a572de00ea3f128a7be9c9e553d9065e4a09aaeba90fe58f910",
        )
        self.assertEqual(
            hashlib.sha256(
                (ROOT / self.module.WAYLAND_REDIRECT_DIAGNOSTIC_PATH).read_bytes()
            ).hexdigest(),
            "160c9e66858e0df5f42272f75414567495a4609d9a936cc9e4a087d7365ffbcf",
        )


if __name__ == "__main__":
    unittest.main()
