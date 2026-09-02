#!/usr/bin/env python3
"""Product V147 source-capture kit output-root authority checks."""

from __future__ import annotations

import importlib.util
import json
from pathlib import Path
import sys
import unittest


ROOT = Path(__file__).resolve().parents[3]
MODULE = ROOT / "scripts/release/v1_0/product_orchestration_v147.py"


def load_module():
    spec = importlib.util.spec_from_file_location("product_orchestration_v147_test", MODULE)
    if spec is None or spec.loader is None:
        raise AssertionError("Product V147 renderer is unavailable")
    module = importlib.util.module_from_spec(spec)
    sys.modules[spec.name] = module
    spec.loader.exec_module(module)
    return module


class ProductOrchestrationV147KitOutputRootAuthorityTest(unittest.TestCase):
    @classmethod
    def setUpClass(cls):
        cls.module = load_module()
        cls.outputs = cls.module._render_outputs(ROOT)
        cls.manifest = json.loads(cls.outputs[cls.module.ACTIVE_POINTER])

    def test_rendered_generation_is_current_and_closed(self):
        for relative, payload in self.outputs.items():
            self.assertEqual((ROOT / relative).read_bytes(), payload, relative)
        self.assertEqual(self.manifest["generation"], "product-orchestration-v147")
        self.assertEqual(self.manifest["manifest_version"], 147)
        self.assertEqual(self.manifest["content_row_count"], 14)

    def test_v146_failure_is_consumed_before_network(self):
        failure = json.loads((ROOT / self.module.FAILURE_PATH).read_bytes())
        self.assertEqual(failure["capability_receipt_attempt_id"], self.module.ATTEMPT_ID)
        self.assertEqual(failure["failure_class"], "REPOSITORY_LOCATOR_MISMATCH")
        self.assertFalse(failure["network_capture_started"])
        self.assertFalse(failure["capture_output_created"])
        self.assertTrue(failure["receipt_consumed"])
        self.assertFalse(failure["retry_performed"])
        self.assertFalse(failure["amd_capture_started"])

    def test_transition_appends_only_the_v146_attempt(self):
        transition = self.manifest["transition_policy"]
        self.assertEqual(
            transition["authority_repair_consumed_attempt_ids"],
            self.module.CONSUMED_ATTEMPT_IDS,
        )
        self.assertEqual(len(self.module.CONSUMED_ATTEMPT_IDS), 29)
        self.assertEqual(self.module.CONSUMED_ATTEMPT_IDS[-1], self.module.ATTEMPT_ID)
        self.assertFalse(transition["authority_repair_current_task_capture_authorized"])
        self.assertTrue(transition["authority_repair_fresh_receipt_required"])

    def test_native_v38_authority_and_recipe_are_unchanged(self):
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
        self.assertEqual(self.module.RECIPE_ID, self.module._V146.RECIPE_ID)
        self.assertEqual(self.module.REGISTRY_ID, self.module._V146.REGISTRY_ID)
        self.assertEqual(self.module.DESTINATION_SET_SHA256, self.module._V146.DESTINATION_SET_SHA256)

    def test_authoritative_kit_launcher_matches_active_v38_roots(self):
        launcher = self.module._load_module(
            ROOT / self.module.KIT_LAUNCHER_PATH,
            "native_source_capture_kit_v38_product_v147_test",
        ).render_run_site().decode()
        self.assertIn(self.module.INTEL_OUTPUT, launcher)
        self.assertIn(self.module.AMD_OUTPUT, launcher)
        self.assertNotIn("native-toolchain-v37/source-intel", launcher)
        self.assertNotIn("native-toolchain-v37/source-amd", launcher)


if __name__ == "__main__":
    unittest.main()
