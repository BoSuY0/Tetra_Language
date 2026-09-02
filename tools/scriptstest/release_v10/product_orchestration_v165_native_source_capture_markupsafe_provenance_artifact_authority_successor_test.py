#!/usr/bin/env python3
"""Product V165 MarkupSafe provenance artifact authority successor checks."""

from __future__ import annotations

import hashlib
import importlib.util
import json
from pathlib import Path
import sys
import unittest


ROOT = Path(__file__).resolve().parents[3]
MODULE = ROOT / "scripts/release/v1_0/product_orchestration_v165.py"


def load_module():
    spec = importlib.util.spec_from_file_location("product_orchestration_v165_test", MODULE)
    if spec is None or spec.loader is None:
        raise AssertionError("Product V165 renderer is unavailable")
    module = importlib.util.module_from_spec(spec)
    sys.modules[spec.name] = module
    spec.loader.exec_module(module)
    return module


class ProductOrchestrationV165MarkupSafeProvenanceAuthoritySuccessorTest(unittest.TestCase):
    @classmethod
    def setUpClass(cls):
        cls.module = load_module()
        cls.outputs = cls.module._render_outputs(ROOT)
        cls.manifest = json.loads(cls.outputs[cls.module.ACTIVE_POINTER])

    def test_rendered_generation_is_current_and_closed(self):
        for relative, payload in self.outputs.items():
            self.assertEqual((ROOT / relative).read_bytes(), payload, relative)
        self.assertEqual(self.manifest["generation"], "product-orchestration-v165")
        self.assertEqual(self.manifest["manifest_version"], 165)
        self.assertEqual(self.manifest["content_row_count"], 14)
        self.assertEqual(
            json.loads(self.outputs[self.module.OUTPUT_ORDER[6]])["schema"],
            "tetra.v1.invalidation-graph.v166",
        )

    def test_v164_failure_is_consumed_and_preserved_fail_closed(self):
        failure_path = ROOT / self.module.FAILURE_PATH
        failure = json.loads(failure_path.read_bytes())
        self.assertEqual(
            hashlib.sha256(failure_path.read_bytes()).hexdigest(),
            "ea775db0cccf8fb119d452d9621b0bef0fc1dff370b4d35e33cc23c09eb54d8d",
        )
        self.assertEqual(failure["capability_receipt_attempt_id"], self.module.ATTEMPT_ID)
        self.assertEqual(failure["capture_attempt_id"], self.module.CAPTURE_ATTEMPT_ID)
        self.assertEqual(failure["failure_class"], "SOURCE_ARTIFACT_SIZE_MISMATCH")
        self.assertEqual(
            failure["failure_message"],
            "SOURCE_ARTIFACT_SIZE_MISMATCH: source artifact size mismatch: "
            "source_id=SL-MARKUPSAFE-3_0_3 "
            "object_id=AUTH-MARKUPSAFE-3_0_3-PROVENANCE "
            "expected_bytes=9208 received_bytes=9209 "
            "received_sha256=43f66187fa869ff07def03bcb3745812d3139e4141a21a1f0908d7effc020315",
        )
        self.assertTrue(failure["network_capture_started"])
        self.assertTrue(failure["capture_output_created"])
        self.assertEqual(failure["response_set_bytes"], 0)
        self.assertEqual(failure["cas_regular_file_count"], 0)
        self.assertTrue(failure["receipt_consumed"])
        self.assertFalse(failure["retry_performed"])
        self.assertFalse(failure["amd_capture_started"])
        self.assertEqual(failure["source_id"], "SL-MARKUPSAFE-3_0_3")
        self.assertEqual(failure["object_id"], "AUTH-MARKUPSAFE-3_0_3-PROVENANCE")
        self.assertEqual(failure["expected_artifact_bytes"], 9208)
        self.assertEqual(failure["received_artifact_bytes"], 9209)
        self.assertEqual(
            failure["expected_artifact_sha256"],
            "826b5d3da9af488e8d4100ba99cdf202a876a5040f9c050e47d6d451f42507b9",
        )
        self.assertEqual(
            failure["received_artifact_sha256"],
            "43f66187fa869ff07def03bcb3745812d3139e4141a21a1f0908d7effc020315",
        )
        self.assertTrue(failure["source_id_observed"])
        self.assertTrue(failure["object_id_observed"])
        self.assertTrue(failure["expected_artifact_bytes_observed"])
        self.assertTrue(failure["received_artifact_bytes_observed"])
        self.assertFalse(failure["source_url_observed"])
        self.assertFalse(failure["query_values_recorded"])
        self.assertFalse(failure["payload_bytes_recorded"])

    def test_v165_selects_exact_native_v56_authority_successor(self):
        diagnostic = json.loads((ROOT / self.module.DIAGNOSTIC_PATH).read_bytes())
        successor = diagnostic["selected_successor"]
        self.assertEqual(successor["decision_id"], "TD-010F-A8-PRODUCT-CAPSULE-V56")
        self.assertEqual(
            successor["implementation"],
            "BIND_MARKUPSAFE_PROVENANCE_OBJECT_TO_9209_BYTES_AND_SHA256_43F66187",
        )
        self.assertTrue(successor["pep740_validation_remains_required"])
        self.assertTrue(successor["new_capture_required_for_cryptographic_acceptance"])
        self.assertFalse(successor["authentication_profile_changed"])
        self.assertFalse(successor["network_policy_changed"])
        self.assertFalse(successor["payload_validation_changed"])
        self.assertFalse(successor["source_identity_changed"])
        self.assertFalse(successor["source_url_or_path_changed"])
        self.assertFalse(diagnostic["network_read_performed"])
        self.assertFalse(diagnostic["promotion_evidence"])
        self.assertFalse(diagnostic["qualification_evidence"])

    def test_transition_appends_only_the_v164_attempt(self):
        transition = self.manifest["transition_policy"]
        self.assertEqual(
            transition["authority_repair_consumed_attempt_ids"],
            self.module.CONSUMED_ATTEMPT_IDS,
        )
        self.assertEqual(len(self.module.CONSUMED_ATTEMPT_IDS), 47)
        self.assertEqual(self.module.CONSUMED_ATTEMPT_IDS[-1], self.module.ATTEMPT_ID)
        self.assertEqual(
            self.module.CONSUMED_ATTEMPT_IDS[:-1],
            self.module._V164.CONSUMED_ATTEMPT_IDS,
        )
        self.assertFalse(transition["authority_repair_current_task_capture_authorized"])
        self.assertTrue(transition["authority_repair_fresh_receipt_required"])

    def test_native_v56_authority_recipe_and_kit_are_active(self):
        self.assertEqual(self.manifest["native_authority"]["path"], self.module.NATIVE_AUTHORITY_PATH)
        self.assertEqual(
            self.manifest["native_authority"]["sha256"],
            self.module.NATIVE_AUTHORITY_SHA256,
        )
        self.assertEqual(self.module._digest(ROOT / self.module.RECIPE_PATH), self.module.RECIPE_SHA256)
        self.assertEqual(self.module._digest(ROOT / self.module.REGISTRY_PATH), self.module.REGISTRY_SHA256)
        self.assertNotEqual(self.module.RECIPE_ID, self.module._V164.RECIPE_ID)
        self.assertNotEqual(self.module.REGISTRY_ID, self.module._V164.REGISTRY_ID)
        self.assertNotEqual(self.module.DESTINATION_SET_SHA256, self.module._V164.DESTINATION_SET_SHA256)
        recipe = json.loads((ROOT / self.module.RECIPE_PATH).read_bytes())
        markupsafe = next(
            row for row in recipe["acquisition_plan"]["literal_rows"]
            if row["source_id"] == "SL-MARKUPSAFE-3_0_3"
        )
        provenance = next(
            row for row in markupsafe["authentication_objects"]
            if row["object_id"] == "AUTH-MARKUPSAFE-3_0_3-PROVENANCE"
        )
        self.assertEqual(provenance["bytes"], 9209)
        self.assertEqual(
            provenance["sha256"],
            "43f66187fa869ff07def03bcb3745812d3139e4141a21a1f0908d7effc020315",
        )
        self.assertEqual(
            markupsafe["authentication_mode"],
            "PEP_740_DSSE_REKOR_FULCIO_CT_V1",
        )
        renderer = self.module._load_module(
            ROOT / self.module.KIT_LAUNCHER_PATH,
            "native_source_capture_kit_v56_product_v165_test",
        )
        launcher = renderer.render_run_site().decode()
        packager = renderer.render_package_evidence().decode()
        self.assertIn(self.module.INTEL_OUTPUT, launcher)
        self.assertIn(self.module.AMD_OUTPUT, launcher)
        self.assertIn("tetra-v165-$site-evidence.tar.gz", packager)
        self.assertNotIn("native-toolchain-v55/source-intel", launcher)
        self.assertNotIn("native-toolchain-v55/source-amd", launcher)


if __name__ == "__main__":
    unittest.main()
