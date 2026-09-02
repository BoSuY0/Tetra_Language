#!/usr/bin/env python3
"""Product V168 live-bootstrap archive-root successor checks."""

from __future__ import annotations

import hashlib
import importlib.util
import json
from pathlib import Path
import sys
import unittest


ROOT = Path(__file__).resolve().parents[3]
MODULE = ROOT / "scripts/release/v1_0/product_orchestration_v168.py"
ARCHIVE_ROOT = "live-bootstrap-9a268c4c39cae952b268bc86da342be2175f03d4"


def load_module():
    spec = importlib.util.spec_from_file_location("product_orchestration_v168_test", MODULE)
    if spec is None or spec.loader is None:
        raise AssertionError("Product V168 renderer is unavailable")
    module = importlib.util.module_from_spec(spec)
    sys.modules[spec.name] = module
    spec.loader.exec_module(module)
    return module


class ProductOrchestrationV168LiveBootstrapArchiveRootTest(unittest.TestCase):
    @classmethod
    def setUpClass(cls):
        cls.module = load_module()
        cls.outputs = cls.module._render_outputs(ROOT)
        cls.manifest = json.loads(cls.outputs[cls.module.ACTIVE_POINTER])

    def test_rendered_generation_is_current_and_closed(self):
        for relative, payload in self.outputs.items():
            self.assertEqual((ROOT / relative).read_bytes(), payload, relative)
        self.assertEqual(self.manifest["generation"], "product-orchestration-v168")
        self.assertEqual(self.manifest["manifest_version"], 168)
        self.assertEqual(self.manifest["content_row_count"], 14)
        self.assertEqual(
            json.loads(self.outputs[self.module.OUTPUT_ORDER[6]])["schema"],
            "tetra.v1.invalidation-graph.v169",
        )

    def test_v167_failure_is_consumed_and_preserved(self):
        failure_path = ROOT / self.module.FAILURE_PATH
        failure = json.loads(failure_path.read_bytes())
        self.assertEqual(
            hashlib.sha256(failure_path.read_bytes()).hexdigest(),
            "cd11d7c60624aad3818913337310174509860a00eaaeb83368167c17d025628a",
        )
        self.assertEqual(failure["capability_receipt_attempt_id"], self.module.ATTEMPT_ID)
        self.assertEqual(failure["capture_attempt_id"], self.module.CAPTURE_ATTEMPT_ID)
        self.assertEqual(failure["failure_class"], "RUST_SOURCE_IDENTITY_MISMATCH")
        self.assertEqual(
            failure["failure_message"],
            "CAPTURE_PLAN_EXPANSION_MISMATCH: live-bootstrap manifest absent",
        )
        self.assertEqual(failure["response_set_bytes"], 0)
        self.assertEqual(failure["cas_regular_file_count"], 0)
        self.assertTrue(failure["receipt_consumed"])
        self.assertFalse(failure["retry_performed"])
        self.assertFalse(failure["amd_capture_started"])

    def test_v168_binds_exact_archive_root_and_offline_replay(self):
        diagnostic = json.loads((ROOT / self.module.DIAGNOSTIC_PATH).read_bytes())
        archive = diagnostic["preserved_archive"]
        successor = diagnostic["selected_successor"]
        self.assertEqual(archive["archive_bytes"], 627054)
        self.assertEqual(
            archive["archive_sha256"],
            "382fc4f0b4fc6617935c6173f82260e7a705332d6e825200be90f1fa81116214",
        )
        self.assertEqual(archive["regular_file_count"], 734)
        self.assertEqual(archive["single_archive_root"], ARCHIVE_ROOT)
        self.assertEqual(successor["archive_root"], ARCHIVE_ROOT)
        self.assertEqual(successor["decision_id"], "TD-010F-A8-PRODUCT-CAPSULE-V59")
        self.assertFalse(diagnostic["root_cause"]["safe_generic_prefix_inference"])
        self.assertTrue(diagnostic["validation"]["focused_offline_replay_passed"])
        self.assertEqual(diagnostic["validation"]["derived_source_row_count"], 283)
        self.assertFalse(diagnostic["network_read_performed"])

    def test_transition_appends_only_the_v167_attempt(self):
        transition = self.manifest["transition_policy"]
        self.assertEqual(
            transition["authority_repair_consumed_attempt_ids"],
            self.module.CONSUMED_ATTEMPT_IDS,
        )
        self.assertEqual(len(self.module.CONSUMED_ATTEMPT_IDS), 50)
        self.assertEqual(self.module.CONSUMED_ATTEMPT_IDS[-1], self.module.ATTEMPT_ID)
        self.assertEqual(
            self.module.CONSUMED_ATTEMPT_IDS[:-1],
            self.module._V167.CONSUMED_ATTEMPT_IDS,
        )
        self.assertFalse(transition["authority_repair_current_task_capture_authorized"])
        self.assertTrue(transition["authority_repair_fresh_receipt_required"])

    def test_native_v59_recipe_registry_and_kit_are_active(self):
        self.assertEqual(self.manifest["native_authority"]["path"], self.module.NATIVE_AUTHORITY_PATH)
        self.assertEqual(
            self.manifest["native_authority"]["sha256"],
            self.module.NATIVE_AUTHORITY_SHA256,
        )
        self.assertEqual(self.module._digest(ROOT / self.module.RECIPE_PATH), self.module.RECIPE_SHA256)
        self.assertEqual(self.module._digest(ROOT / self.module.REGISTRY_PATH), self.module.REGISTRY_SHA256)
        self.assertNotEqual(self.module.RECIPE_ID, self.module._V167.RECIPE_ID)
        self.assertNotEqual(self.module.REGISTRY_ID, self.module._V167.REGISTRY_ID)
        recipe = json.loads((ROOT / self.module.RECIPE_PATH).read_bytes())
        predecessor = json.loads((ROOT / self.module._V167.RECIPE_PATH).read_bytes())
        plan = recipe["acquisition_plan"]
        self.assertEqual(plan["literal_rows"], predecessor["acquisition_plan"]["literal_rows"])
        self.assertEqual(plan["derivation_rules"][1]["parameters"][-1], "archive_root=" + ARCHIVE_ROOT)
        renderer = self.module._load_module(
            ROOT / self.module.KIT_LAUNCHER_PATH,
            "native_source_capture_kit_v59_product_v168_test",
        )
        launcher = renderer.render_run_site().decode()
        packager = renderer.render_package_evidence().decode()
        self.assertIn(self.module.INTEL_OUTPUT, launcher)
        self.assertIn(self.module.AMD_OUTPUT, launcher)
        self.assertIn("tetra-v168-$site-evidence.tar.gz", packager)
        self.assertNotIn("native-toolchain-v58/source-intel", launcher)
        self.assertNotIn("native-toolchain-v58/source-amd", launcher)


if __name__ == "__main__":
    unittest.main()
