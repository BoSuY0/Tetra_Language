#!/usr/bin/env python3
"""Product V171 transport-observation number successor checks."""

from __future__ import annotations

import hashlib
import importlib.util
import json
from pathlib import Path
import sys
import unittest


ROOT = Path(__file__).resolve().parents[3]
MODULE = ROOT / "scripts/release/v1_0/product_orchestration_v171.py"


def load_module():
    spec = importlib.util.spec_from_file_location("product_orchestration_v171_test", MODULE)
    if spec is None or spec.loader is None:
        raise AssertionError("Product V171 renderer is unavailable")
    module = importlib.util.module_from_spec(spec)
    sys.modules[spec.name] = module
    spec.loader.exec_module(module)
    return module


class ProductOrchestrationV171TransportObservationNumberTest(unittest.TestCase):
    @classmethod
    def setUpClass(cls):
        cls.module = load_module()
        cls.outputs = cls.module._render_outputs(ROOT)
        cls.manifest = json.loads(cls.outputs[cls.module.ACTIVE_POINTER])

    def test_rendered_generation_is_current_and_closed(self):
        for relative, payload in self.outputs.items():
            self.assertEqual((ROOT / relative).read_bytes(), payload, relative)
        self.assertEqual(self.manifest["generation"], "product-orchestration-v171")
        self.assertEqual(self.manifest["manifest_version"], 171)
        self.assertEqual(self.manifest["content_row_count"], 14)
        self.assertEqual(
            json.loads(self.outputs[self.module.OUTPUT_ORDER[6]])["schema"],
            "tetra.v1.roadmap.invalidation-dag.v172",
        )

    def test_v170_failure_is_consumed_and_preserved(self):
        failure_path = ROOT / self.module.FAILURE_PATH
        failure = json.loads(failure_path.read_bytes())
        self.assertEqual(
            hashlib.sha256(failure_path.read_bytes()).hexdigest(),
            "a5c59a388a5d2c886a16fff13243ad79d2290adedeb041b9cd4c31abb4c017fc",
        )
        self.assertEqual(failure["capability_receipt_attempt_id"], self.module.ATTEMPT_ID)
        self.assertEqual(failure["capture_attempt_id"], self.module.CAPTURE_ATTEMPT_ID)
        self.assertEqual(failure["failure_class"], "SOURCE_ATTESTATION_INVALID")
        self.assertEqual(
            failure["analyzed_failure_kind"],
            "TRANSPORT_OBSERVATION_ROW_NUMERIC_TYPE_MISMATCH",
        )
        self.assertEqual(
            failure["failure_message"],
            "SOURCE_ATTESTATION_INVALID: TRANSPORT_OBSERVATION_MISMATCH",
        )
        self.assertEqual(failure["response_set_bytes"], 0)
        self.assertEqual(failure["cas_regular_file_count"], 0)
        self.assertTrue(failure["receipt_consumed"])
        self.assertFalse(failure["retry_performed"])
        self.assertFalse(failure["amd_capture_started"])

    def test_v171_binds_canonical_transport_observation_numbers(self):
        diagnostic = json.loads((ROOT / self.module.DIAGNOSTIC_PATH).read_bytes())
        root_cause = diagnostic["root_cause"]
        successor = diagnostic["selected_successor"]
        self.assertTrue(root_cause["all_reindex_sites_affected"])
        self.assertEqual(
            root_cause["final_validator_numeric_type"],
            "ENCODING_JSON_NUMBER_ONLY",
        )
        self.assertEqual(successor["decision_id"], "TD-010F-A8-PRODUCT-CAPSULE-V62")
        self.assertTrue(successor["central_reindex_helper"])
        self.assertEqual(
            successor["ordinal_field"], "JSON_NUMBER_CANONICAL_UNSIGNED_DECIMAL"
        )
        self.assertEqual(
            successor["attempt_field"], "JSON_NUMBER_CANONICAL_UNSIGNED_DECIMAL"
        )
        self.assertTrue(successor["row_identity_recomputed_after_canonical_reindex"])
        self.assertFalse(successor["receipt_reuse_permitted"])
        self.assertFalse(successor["literal_source_rows_changed"])
        self.assertFalse(successor["network_policy_changed"])
        self.assertFalse(diagnostic["promotion_evidence"])
        self.assertFalse(diagnostic["qualification_evidence"])

    def test_transition_appends_only_the_v170_attempt(self):
        transition = self.manifest["transition_policy"]
        self.assertEqual(
            transition["authority_repair_consumed_attempt_ids"],
            self.module.CONSUMED_ATTEMPT_IDS,
        )
        self.assertEqual(len(self.module.CONSUMED_ATTEMPT_IDS), 53)
        self.assertEqual(self.module.CONSUMED_ATTEMPT_IDS[-1], self.module.ATTEMPT_ID)
        self.assertEqual(
            self.module.CONSUMED_ATTEMPT_IDS[:-1],
            self.module._V170.CONSUMED_ATTEMPT_IDS,
        )
        self.assertFalse(transition["authority_repair_current_task_capture_authorized"])
        self.assertTrue(transition["authority_repair_fresh_receipt_required"])

    def test_native_v62_recipe_registry_and_kit_are_active(self):
        self.assertEqual(self.manifest["native_authority"]["path"], self.module.NATIVE_AUTHORITY_PATH)
        self.assertEqual(
            self.manifest["native_authority"]["sha256"],
            self.module.NATIVE_AUTHORITY_SHA256,
        )
        self.assertEqual(self.module._digest(ROOT / self.module.RECIPE_PATH), self.module.RECIPE_SHA256)
        self.assertEqual(self.module._digest(ROOT / self.module.REGISTRY_PATH), self.module.REGISTRY_SHA256)
        self.assertNotEqual(self.module.RECIPE_ID, self.module._V170.RECIPE_ID)
        self.assertNotEqual(self.module.REGISTRY_ID, self.module._V170.REGISTRY_ID)
        recipe = json.loads((ROOT / self.module.RECIPE_PATH).read_bytes())
        predecessor = json.loads((ROOT / self.module._V170.RECIPE_PATH).read_bytes())
        self.assertEqual(
            recipe["acquisition_plan"]["literal_rows"],
            predecessor["acquisition_plan"]["literal_rows"],
        )
        self.assertEqual(
            recipe["acquisition_plan"]["derivation_rules"],
            predecessor["acquisition_plan"]["derivation_rules"],
        )
        renderer = self.module._load_module(
            ROOT / self.module.KIT_LAUNCHER_PATH,
            "native_source_capture_kit_v62_product_v171_test",
        )
        launcher = renderer.render_run_site().decode()
        packager = renderer.render_package_evidence().decode()
        self.assertIn(self.module.INTEL_OUTPUT, launcher)
        self.assertIn(self.module.AMD_OUTPUT, launcher)
        self.assertIn("tetra-v171-$site-evidence.tar.gz", packager)
        self.assertNotIn("native-toolchain-v61/source-intel", launcher)
        self.assertNotIn("native-toolchain-v61/source-amd", launcher)


if __name__ == "__main__":
    unittest.main()
