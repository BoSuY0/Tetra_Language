#!/usr/bin/env python3
"""Product V169 derived Debian snapshot redirect successor checks."""

from __future__ import annotations

import hashlib
import importlib.util
import json
from pathlib import Path
import sys
import unittest


ROOT = Path(__file__).resolve().parents[3]
MODULE = ROOT / "scripts/release/v1_0/product_orchestration_v169.py"


def load_module():
    spec = importlib.util.spec_from_file_location("product_orchestration_v169_test", MODULE)
    if spec is None or spec.loader is None:
        raise AssertionError("Product V169 renderer is unavailable")
    module = importlib.util.module_from_spec(spec)
    sys.modules[spec.name] = module
    spec.loader.exec_module(module)
    return module


class ProductOrchestrationV169DerivedDebianRedirectTest(unittest.TestCase):
    @classmethod
    def setUpClass(cls):
        cls.module = load_module()
        cls.outputs = cls.module._render_outputs(ROOT)
        cls.manifest = json.loads(cls.outputs[cls.module.ACTIVE_POINTER])

    def test_rendered_generation_is_current_and_closed(self):
        for relative, payload in self.outputs.items():
            self.assertEqual((ROOT / relative).read_bytes(), payload, relative)
        self.assertEqual(self.manifest["generation"], "product-orchestration-v169")
        self.assertEqual(self.manifest["manifest_version"], 169)
        self.assertEqual(self.manifest["content_row_count"], 14)
        self.assertEqual(
            json.loads(self.outputs[self.module.OUTPUT_ORDER[6]])["schema"],
            "tetra.v1.roadmap.invalidation-dag.v170",
        )

    def test_v168_failure_is_consumed_and_preserved(self):
        failure_path = ROOT / self.module.FAILURE_PATH
        failure = json.loads(failure_path.read_bytes())
        self.assertEqual(
            hashlib.sha256(failure_path.read_bytes()).hexdigest(),
            "038413d430f423e0504b07d064997a3cc58d36e5a7254be2b2fc4767612d9485",
        )
        self.assertEqual(failure["capability_receipt_attempt_id"], self.module.ATTEMPT_ID)
        self.assertEqual(failure["capture_attempt_id"], self.module.CAPTURE_ATTEMPT_ID)
        self.assertEqual(failure["failure_class"], "SOURCE_SIGNATURE_INVALID")
        self.assertEqual(
            failure["analyzed_failure_kind"],
            "SNAPSHOT_DEBIAN_UNLISTED_302_OBJECT_REDIRECT",
        )
        self.assertIn("HTTP unlisted redirect", failure["failure_message"])
        self.assertIn("status=302", failure["failure_message"])
        self.assertEqual(failure["response_set_bytes"], 0)
        self.assertEqual(failure["cas_regular_file_count"], 0)
        self.assertTrue(failure["receipt_consumed"])
        self.assertFalse(failure["retry_performed"])
        self.assertFalse(failure["amd_capture_started"])

    def test_v169_binds_only_the_bounded_snapshot_redirect(self):
        diagnostic = json.loads((ROOT / self.module.DIAGNOSTIC_PATH).read_bytes())
        root_cause = diagnostic["root_cause"]
        successor = diagnostic["selected_successor"]
        self.assertEqual(
            root_cause["signed_index_authority"],
            "INITIAL_PATH_PLUS_EXACT_SIZE_PLUS_SHA256",
        )
        self.assertFalse(root_cause["safe_generic_redirect_following"])
        self.assertEqual(successor["decision_id"], "TD-010F-A8-PRODUCT-CAPSULE-V60")
        self.assertEqual(
            successor["package_redirect_policy"],
            "EXACT_SNAPSHOT_FILE_SHA1_BASENAME_V1",
        )
        self.assertFalse(successor["literal_source_rows_changed"])
        self.assertFalse(successor["network_policy_changed"])
        self.assertFalse(successor["signed_debian_index_bytes_or_digest_changed"])
        self.assertFalse(diagnostic["promotion_evidence"])
        self.assertFalse(diagnostic["qualification_evidence"])

    def test_transition_appends_only_the_v168_attempt(self):
        transition = self.manifest["transition_policy"]
        self.assertEqual(
            transition["authority_repair_consumed_attempt_ids"],
            self.module.CONSUMED_ATTEMPT_IDS,
        )
        self.assertEqual(len(self.module.CONSUMED_ATTEMPT_IDS), 51)
        self.assertEqual(self.module.CONSUMED_ATTEMPT_IDS[-1], self.module.ATTEMPT_ID)
        self.assertEqual(
            self.module.CONSUMED_ATTEMPT_IDS[:-1],
            self.module._V168.CONSUMED_ATTEMPT_IDS,
        )
        self.assertFalse(transition["authority_repair_current_task_capture_authorized"])
        self.assertTrue(transition["authority_repair_fresh_receipt_required"])

    def test_native_v60_recipe_registry_and_kit_are_active(self):
        self.assertEqual(self.manifest["native_authority"]["path"], self.module.NATIVE_AUTHORITY_PATH)
        self.assertEqual(
            self.manifest["native_authority"]["sha256"],
            self.module.NATIVE_AUTHORITY_SHA256,
        )
        self.assertEqual(self.module._digest(ROOT / self.module.RECIPE_PATH), self.module.RECIPE_SHA256)
        self.assertEqual(self.module._digest(ROOT / self.module.REGISTRY_PATH), self.module.REGISTRY_SHA256)
        self.assertNotEqual(self.module.RECIPE_ID, self.module._V168.RECIPE_ID)
        self.assertNotEqual(self.module.REGISTRY_ID, self.module._V168.REGISTRY_ID)
        recipe = json.loads((ROOT / self.module.RECIPE_PATH).read_bytes())
        predecessor = json.loads((ROOT / self.module._V168.RECIPE_PATH).read_bytes())
        plan = recipe["acquisition_plan"]
        self.assertEqual(plan["literal_rows"], predecessor["acquisition_plan"]["literal_rows"])
        self.assertEqual(
            plan["derivation_rules"][0]["parameters"][-1],
            "package_redirect_policy=EXACT_SNAPSHOT_FILE_SHA1_BASENAME_V1",
        )
        renderer = self.module._load_module(
            ROOT / self.module.KIT_LAUNCHER_PATH,
            "native_source_capture_kit_v60_product_v169_test",
        )
        launcher = renderer.render_run_site().decode()
        packager = renderer.render_package_evidence().decode()
        self.assertIn(self.module.INTEL_OUTPUT, launcher)
        self.assertIn(self.module.AMD_OUTPUT, launcher)
        self.assertIn("tetra-v169-$site-evidence.tar.gz", packager)
        self.assertNotIn("native-toolchain-v59/source-intel", launcher)
        self.assertNotIn("native-toolchain-v59/source-amd", launcher)


if __name__ == "__main__":
    unittest.main()
