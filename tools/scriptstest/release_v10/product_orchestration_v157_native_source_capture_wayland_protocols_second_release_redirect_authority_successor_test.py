#!/usr/bin/env python3
"""Product V157 Wayland protocols second release redirect recovery checks."""

from __future__ import annotations

import importlib.util
import json
from pathlib import Path
import sys
import unittest


ROOT = Path(__file__).resolve().parents[3]
MODULE = ROOT / "scripts/release/v1_0/product_orchestration_v157.py"


def load_module():
    spec = importlib.util.spec_from_file_location("product_orchestration_v157_test", MODULE)
    if spec is None or spec.loader is None:
        raise AssertionError("Product V157 renderer is unavailable")
    module = importlib.util.module_from_spec(spec)
    sys.modules[spec.name] = module
    spec.loader.exec_module(module)
    return module


class ProductOrchestrationV157WaylandProtocolsSecondReleaseRedirectTest(unittest.TestCase):
    @classmethod
    def setUpClass(cls):
        cls.module = load_module()
        cls.outputs = cls.module._render_outputs(ROOT)
        cls.manifest = json.loads(cls.outputs[cls.module.ACTIVE_POINTER])

    def test_rendered_generation_is_current_and_closed(self):
        for relative, payload in self.outputs.items():
            self.assertEqual((ROOT / relative).read_bytes(), payload, relative)
        self.assertEqual(self.manifest["generation"], "product-orchestration-v157")
        self.assertEqual(self.manifest["manifest_version"], 157)
        self.assertEqual(self.manifest["content_row_count"], 14)

    def test_v156_failure_is_consumed_and_preserved_fail_closed(self):
        failure = json.loads((ROOT / self.module.FAILURE_PATH).read_bytes())
        self.assertEqual(failure["capability_receipt_attempt_id"], self.module.ATTEMPT_ID)
        self.assertEqual(failure["capture_attempt_id"], self.module.CAPTURE_ATTEMPT_ID)
        self.assertEqual(failure["failure_class"], "SOURCE_SIGNATURE_INVALID")
        self.assertEqual(
            failure["analyzed_failure_kind"],
            "WAYLAND_PROTOCOLS_SECOND_DOWNLOAD_REDIRECT_IS_UNLISTED",
        )
        self.assertTrue(failure["network_capture_started"])
        self.assertTrue(failure["capture_output_created"])
        self.assertEqual(failure["response_set_bytes"], 0)
        self.assertEqual(failure["cas_regular_file_count"], 0)
        self.assertTrue(failure["receipt_consumed"])
        self.assertFalse(failure["retry_performed"])
        self.assertFalse(failure["amd_capture_started"])
        self.assertEqual(failure["source_id"], "SL-WAYLAND-PROTOCOLS-1_49")
        self.assertEqual(failure["object_id"], "SL-WAYLAND-PROTOCOLS-1_49")
        self.assertEqual(failure["redirect_ordinal"], 1)
        self.assertEqual(failure["expected_redirect_count"], 1)
        self.assertEqual(failure["redirect_status_observed"], 302)
        self.assertFalse(failure["destination_query_present"])
        self.assertFalse(failure["destination_userinfo_present"])
        self.assertFalse(failure["destination_fragment_present"])

    def test_v157_selects_only_the_exact_second_protocols_archive_redirect(self):
        diagnostic = json.loads((ROOT / self.module.DIAGNOSTIC_PATH).read_bytes())
        successor = diagnostic["selected_successor"]
        self.assertEqual(successor["decision_id"], "TD-010F-A8-PRODUCT-CAPSULE-V48")
        self.assertEqual(
            successor["implementation"],
            "ADD_ONE_EXACT_SECOND_LISTED_302_REDIRECT_TO_THE_NATIVE_V48_RECIPE_ARCHIVE_ROW",
        )
        self.assertEqual(
            successor["acceptance_scope"],
            "ONLY_SL_WAYLAND_PROTOCOLS_1_49_ARCHIVE_EXACT_PROJECT_2891_UPLOAD_TO_EXACT_OBJECT_STORAGE_PATH",
        )
        self.assertEqual(
            successor["payload_validation"],
            "UNCHANGED_FROZEN_150612_BYTES_SHA256_AND_OPENPGP_VERIFICATION",
        )
        self.assertFalse(successor["signature_redirect_inferred"])
        self.assertFalse(diagnostic["network_read_performed"])

    def test_transition_appends_only_the_v156_attempt(self):
        transition = self.manifest["transition_policy"]
        self.assertEqual(
            transition["authority_repair_consumed_attempt_ids"],
            self.module.CONSUMED_ATTEMPT_IDS,
        )
        self.assertEqual(len(self.module.CONSUMED_ATTEMPT_IDS), 39)
        self.assertEqual(self.module.CONSUMED_ATTEMPT_IDS[-1], self.module.ATTEMPT_ID)
        self.assertEqual(self.module.CONSUMED_ATTEMPT_IDS[:-1], self.module._V156.CONSUMED_ATTEMPT_IDS)
        self.assertFalse(transition["authority_repair_current_task_capture_authorized"])
        self.assertTrue(transition["authority_repair_fresh_receipt_required"])

    def test_native_v48_authority_recipe_and_kit_are_active(self):
        self.assertEqual(self.manifest["native_authority"]["path"], self.module.NATIVE_AUTHORITY_PATH)
        self.assertEqual(
            self.manifest["native_authority"]["sha256"],
            self.module.NATIVE_AUTHORITY_SHA256,
        )
        self.assertEqual(self.module._digest(ROOT / self.module.RECIPE_PATH), self.module.RECIPE_SHA256)
        self.assertEqual(self.module._digest(ROOT / self.module.REGISTRY_PATH), self.module.REGISTRY_SHA256)
        self.assertNotEqual(self.module.RECIPE_ID, self.module._V156.RECIPE_ID)
        self.assertNotEqual(self.module.REGISTRY_ID, self.module._V156.REGISTRY_ID)
        self.assertNotEqual(self.module.DESTINATION_SET_SHA256, self.module._V156.DESTINATION_SET_SHA256)
        renderer = self.module._load_module(
            ROOT / self.module.KIT_LAUNCHER_PATH,
            "native_source_capture_kit_v48_product_v157_test",
        )
        launcher = renderer.render_run_site().decode()
        packager = renderer.render_package_evidence().decode()
        self.assertIn(self.module.INTEL_OUTPUT, launcher)
        self.assertIn(self.module.AMD_OUTPUT, launcher)
        self.assertIn(self.module.INTEL_OUTPUT, packager)
        self.assertIn(self.module.AMD_OUTPUT, packager)
        self.assertIn("tetra-v157-$site-evidence.tar.gz", packager)
        self.assertNotIn("native-toolchain-v47/source-intel", launcher)
        self.assertNotIn("native-toolchain-v47/source-amd", launcher)
        self.assertNotIn("native-toolchain-v47/", packager)


if __name__ == "__main__":
    unittest.main()
