#!/usr/bin/env python3
"""Product V166 bounded cryptographic MarkupSafe provenance checks."""

from __future__ import annotations

import hashlib
import importlib.util
import json
from pathlib import Path
import sys
import unittest


ROOT = Path(__file__).resolve().parents[3]
MODULE = ROOT / "scripts/release/v1_0/product_orchestration_v166.py"
STABLE_CORE_SHA256 = "9a5673890f36887ec0f26e7d3875fcdd7f53e96519ab1f0f9556cd7d3f8e911b"


def load_module():
    spec = importlib.util.spec_from_file_location("product_orchestration_v166_test", MODULE)
    if spec is None or spec.loader is None:
        raise AssertionError("Product V166 renderer is unavailable")
    module = importlib.util.module_from_spec(spec)
    sys.modules[spec.name] = module
    spec.loader.exec_module(module)
    return module


class ProductOrchestrationV166BoundedCryptographicSuccessorTest(unittest.TestCase):
    @classmethod
    def setUpClass(cls):
        cls.module = load_module()
        cls.outputs = cls.module._render_outputs(ROOT)
        cls.manifest = json.loads(cls.outputs[cls.module.ACTIVE_POINTER])

    def test_rendered_generation_is_current_and_closed(self):
        for relative, payload in self.outputs.items():
            self.assertEqual((ROOT / relative).read_bytes(), payload, relative)
        self.assertEqual(self.manifest["generation"], "product-orchestration-v166")
        self.assertEqual(self.manifest["manifest_version"], 166)
        self.assertEqual(self.manifest["content_row_count"], 14)
        self.assertEqual(
            json.loads(self.outputs[self.module.OUTPUT_ORDER[6]])["schema"],
            "tetra.v1.invalidation-graph.v167",
        )

    def test_v165_failure_is_consumed_and_preserved_as_limited_prefix(self):
        failure_path = ROOT / self.module.FAILURE_PATH
        failure = json.loads(failure_path.read_bytes())
        self.assertEqual(
            hashlib.sha256(failure_path.read_bytes()).hexdigest(),
            "87b3ed28b954255176587491faf72d434d63a6d4f942df05034c691e07183993",
        )
        self.assertEqual(failure["capability_receipt_attempt_id"], self.module.ATTEMPT_ID)
        self.assertEqual(failure["capture_attempt_id"], self.module.CAPTURE_ATTEMPT_ID)
        self.assertEqual(failure["failure_class"], "SOURCE_ARTIFACT_SIZE_MISMATCH")
        self.assertEqual(failure["expected_artifact_bytes"], 9209)
        self.assertEqual(failure["received_artifact_bytes"], 9210)
        self.assertEqual(
            failure["received_artifact_sha256"],
            "0ab9c9e2a6c31699ad6d3d910386fef9fae0eeff4e0b45a186e5e6407296f388",
        )
        self.assertTrue(failure["network_capture_started"])
        self.assertEqual(failure["response_set_bytes"], 0)
        self.assertEqual(failure["cas_regular_file_count"], 0)
        self.assertTrue(failure["receipt_consumed"])
        self.assertFalse(failure["retry_performed"])
        self.assertFalse(failure["amd_capture_started"])
        self.assertFalse(failure["source_url_observed"])
        self.assertFalse(failure["query_values_recorded"])
        self.assertFalse(failure["payload_bytes_recorded"])

    def test_v166_rejects_exact_prefix_rebinding_and_selects_safe_successor(self):
        diagnostic = json.loads((ROOT / self.module.DIAGNOSTIC_PATH).read_bytes())
        observed = diagnostic["observed_failures"]
        root_cause = diagnostic["root_cause"]
        successor = diagnostic["selected_successor"]
        self.assertFalse(observed["whole_response_bytes_known"])
        self.assertFalse(observed["whole_response_sha256_known"])
        self.assertFalse(root_cause["exact_digest_rebinding_safe"])
        self.assertEqual(root_cause["pep740_dynamic_field"], "REKOR_INCLUSION_PROOF")
        self.assertEqual(successor["decision_id"], "TD-010F-A8-PRODUCT-CAPSULE-V57")
        self.assertEqual(successor["maximum_provenance_bytes"], 16777216)
        self.assertEqual(successor["stable_core_sha256"], STABLE_CORE_SHA256)
        self.assertTrue(successor["authentication_profile_changed"])
        self.assertFalse(successor["payload_validation_weakened"])
        self.assertFalse(successor["network_policy_changed"])
        self.assertFalse(successor["source_archive_bytes_or_digest_changed"])
        self.assertFalse(diagnostic["network_read_performed"])
        self.assertFalse(diagnostic["promotion_evidence"])
        self.assertFalse(diagnostic["qualification_evidence"])

    def test_transition_appends_only_the_v165_attempt(self):
        transition = self.manifest["transition_policy"]
        self.assertEqual(
            transition["authority_repair_consumed_attempt_ids"],
            self.module.CONSUMED_ATTEMPT_IDS,
        )
        self.assertEqual(len(self.module.CONSUMED_ATTEMPT_IDS), 48)
        self.assertEqual(self.module.CONSUMED_ATTEMPT_IDS[-1], self.module.ATTEMPT_ID)
        self.assertEqual(
            self.module.CONSUMED_ATTEMPT_IDS[:-1],
            self.module._V165.CONSUMED_ATTEMPT_IDS,
        )
        self.assertFalse(transition["authority_repair_current_task_capture_authorized"])
        self.assertTrue(transition["authority_repair_fresh_receipt_required"])

    def test_native_v57_recipe_registry_and_kit_are_active(self):
        self.assertEqual(self.manifest["native_authority"]["path"], self.module.NATIVE_AUTHORITY_PATH)
        self.assertEqual(
            self.manifest["native_authority"]["sha256"],
            self.module.NATIVE_AUTHORITY_SHA256,
        )
        self.assertEqual(self.module._digest(ROOT / self.module.RECIPE_PATH), self.module.RECIPE_SHA256)
        self.assertEqual(self.module._digest(ROOT / self.module.REGISTRY_PATH), self.module.REGISTRY_SHA256)
        self.assertNotEqual(self.module.RECIPE_ID, self.module._V165.RECIPE_ID)
        self.assertNotEqual(self.module.REGISTRY_ID, self.module._V165.REGISTRY_ID)
        recipe = json.loads((ROOT / self.module.RECIPE_PATH).read_bytes())
        markupsafe = next(
            row for row in recipe["acquisition_plan"]["literal_rows"]
            if row["source_id"] == "SL-MARKUPSAFE-3_0_3"
        )
        provenance = next(
            row for row in markupsafe["authentication_objects"]
            if row["object_id"] == "AUTH-MARKUPSAFE-3_0_3-PROVENANCE"
        )
        self.assertEqual(provenance["bytes"], 16777216)
        self.assertEqual(provenance["sha256"], STABLE_CORE_SHA256)
        self.assertEqual(
            provenance["kind"], "PEP_740_PROVENANCE_DYNAMIC_INCLUSION_PROOF"
        )
        self.assertEqual(
            markupsafe["authentication_mode"],
            "PEP_740_DSSE_REKOR_FULCIO_CT_STABLE_CORE_V1",
        )
        renderer = self.module._load_module(
            ROOT / self.module.KIT_LAUNCHER_PATH,
            "native_source_capture_kit_v57_product_v166_test",
        )
        launcher = renderer.render_run_site().decode()
        packager = renderer.render_package_evidence().decode()
        self.assertIn(self.module.INTEL_OUTPUT, launcher)
        self.assertIn(self.module.AMD_OUTPUT, launcher)
        self.assertIn("tetra-v166-$site-evidence.tar.gz", packager)
        self.assertNotIn("native-toolchain-v56/source-intel", launcher)
        self.assertNotIn("native-toolchain-v56/source-amd", launcher)


if __name__ == "__main__":
    unittest.main()
