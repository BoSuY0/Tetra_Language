#!/usr/bin/env python3
"""Product V148 listed-redirect diagnostic authority checks."""

from __future__ import annotations

import importlib.util
import json
from pathlib import Path
import sys
import unittest


ROOT = Path(__file__).resolve().parents[3]
MODULE = ROOT / "scripts/release/v1_0/product_orchestration_v148.py"


def load_module():
    spec = importlib.util.spec_from_file_location("product_orchestration_v148_test", MODULE)
    if spec is None or spec.loader is None:
        raise AssertionError("Product V148 renderer is unavailable")
    module = importlib.util.module_from_spec(spec)
    sys.modules[spec.name] = module
    spec.loader.exec_module(module)
    return module


class ProductOrchestrationV148ListedRedirectDiagnosticAuthorityTest(unittest.TestCase):
    @classmethod
    def setUpClass(cls):
        cls.module = load_module()
        cls.outputs = cls.module._render_outputs(ROOT)
        cls.manifest = json.loads(cls.outputs[cls.module.ACTIVE_POINTER])

    def test_rendered_generation_is_current_and_closed(self):
        for relative, payload in self.outputs.items():
            self.assertEqual((ROOT / relative).read_bytes(), payload, relative)
        self.assertEqual(self.manifest["generation"], "product-orchestration-v148")
        self.assertEqual(self.manifest["manifest_version"], 148)
        self.assertEqual(self.manifest["content_row_count"], 14)

    def test_v147_failure_is_consumed_and_preserved_fail_closed(self):
        failure = json.loads((ROOT / self.module.FAILURE_PATH).read_bytes())
        self.assertEqual(failure["capability_receipt_attempt_id"], self.module.ATTEMPT_ID)
        self.assertEqual(failure["failure_class"], "SOURCE_SIGNATURE_INVALID")
        self.assertEqual(
            failure["failure_message"],
            "SOURCE_SIGNATURE_INVALID: redirect identity mismatch",
        )
        self.assertTrue(failure["network_capture_started"])
        self.assertTrue(failure["capture_output_created"])
        self.assertEqual(failure["response_set_bytes"], 0)
        self.assertEqual(failure["cas_regular_file_count"], 0)
        self.assertTrue(failure["receipt_consumed"])
        self.assertFalse(failure["retry_performed"])
        self.assertFalse(failure["amd_capture_started"])

    def test_transition_appends_only_the_v147_attempt(self):
        transition = self.manifest["transition_policy"]
        self.assertEqual(
            transition["authority_repair_consumed_attempt_ids"],
            self.module.CONSUMED_ATTEMPT_IDS,
        )
        self.assertEqual(len(self.module.CONSUMED_ATTEMPT_IDS), 30)
        self.assertEqual(self.module.CONSUMED_ATTEMPT_IDS[-1], self.module.ATTEMPT_ID)
        self.assertFalse(transition["authority_repair_current_task_capture_authorized"])
        self.assertTrue(transition["authority_repair_fresh_receipt_required"])

    def test_native_v39_authority_and_recipe_are_active(self):
        self.assertEqual(self.manifest["native_authority"]["path"], self.module.NATIVE_AUTHORITY_PATH)
        self.assertEqual(self.manifest["native_authority"]["sha256"], self.module.NATIVE_AUTHORITY_SHA256)
        self.assertEqual(
            self.module._digest(ROOT / self.module.RECIPE_PATH),
            self.module.RECIPE_SHA256,
        )
        self.assertEqual(
            self.module._digest(ROOT / self.module.REGISTRY_PATH),
            self.module.REGISTRY_SHA256,
        )
        self.assertNotEqual(self.module.RECIPE_ID, self.module._V147.RECIPE_ID)
        self.assertNotEqual(self.module.REGISTRY_ID, self.module._V147.REGISTRY_ID)
        self.assertNotEqual(
            self.module.DESTINATION_SET_SHA256,
            self.module._V147.DESTINATION_SET_SHA256,
        )

    def test_authoritative_kit_launcher_matches_active_v39_roots(self):
        launcher = self.module._load_module(
            ROOT / self.module.KIT_LAUNCHER_PATH,
            "native_source_capture_kit_v39_product_v148_test",
        ).render_run_site().decode()
        self.assertIn(self.module.INTEL_OUTPUT, launcher)
        self.assertIn(self.module.AMD_OUTPUT, launcher)
        self.assertNotIn("native-toolchain-v38/source-intel", launcher)
        self.assertNotIn("native-toolchain-v38/source-amd", launcher)


if __name__ == "__main__":
    unittest.main()
