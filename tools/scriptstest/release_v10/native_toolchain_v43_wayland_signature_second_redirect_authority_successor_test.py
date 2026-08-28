#!/usr/bin/env python3
"""Native V43 Wayland signature second-redirect authority checks."""

from __future__ import annotations

import importlib.util
import json
from pathlib import Path
import sys
import unittest


ROOT = Path(__file__).resolve().parents[3]
MODULE = ROOT / "scripts/release/v1_0/native_toolchain_v43_source_capture.py"
V43 = ROOT / "docs/architecture/native_toolchain_capsule_v43.md"
SUCCESSOR = ROOT / "docs/architecture/native_source_capture_wayland_signature_second_redirect_authority_successor_v1.md"
FAILURE = ROOT / "reports/v1_0/provenance/native-toolchain-v42/failed-attempts/HOST_I-V151-ed51a74f-failure.json"
DIAGNOSTIC = ROOT / "reports/v1_0/provenance/native-toolchain-v42/diagnostics/wayland-signature-second-redirect-v152.v1.json"


def load_module():
    script_dir = str(MODULE.parent)
    if script_dir not in sys.path:
        sys.path.insert(0, script_dir)
    spec = importlib.util.spec_from_file_location(
        "native_toolchain_v43_source_capture", MODULE
    )
    if spec is None or spec.loader is None:
        raise AssertionError("Native V43 source-capture renderer is unavailable")
    module = importlib.util.module_from_spec(spec)
    sys.modules[spec.name] = module
    spec.loader.exec_module(module)
    return module


class NativeToolchainV43WaylandSignatureSecondRedirectAuthorityTest(unittest.TestCase):
    @classmethod
    def setUpClass(cls):
        cls.module = load_module()
        cls.outputs = cls.module.render(ROOT)
        cls.recipe = json.loads(cls.outputs[cls.module.RECIPE])
        cls.registry = json.loads(cls.outputs[cls.module.REGISTRY])
        cls.predecessor_recipe = json.loads(
            (ROOT / cls.module.PREDECESSOR_RECIPE).read_bytes()
        )
        cls.predecessor_registry = json.loads(
            (ROOT / cls.module.PREDECESSOR_REGISTRY).read_bytes()
        )

    def test_rendered_files_are_current_and_schema_closed(self):
        for relative, payload in self.outputs.items():
            self.assertEqual((ROOT / relative).read_bytes(), payload, str(relative))
        identity_registry = json.loads(
            (ROOT / "tools/internal/nativebootstrapcontract/identity-registry.json").read_bytes()
        )
        for relative in (self.module.RECIPE_SCHEMA, self.module.REGISTRY_SCHEMA):
            schema = json.loads(self.outputs[relative])
            self.assertFalse(schema["additionalProperties"], str(relative))
            self.assertIn(schema["$id"], identity_registry, str(relative))

    def test_acquisition_and_executable_topology_are_unchanged(self):
        self.assertEqual(
            self.recipe["acquisition_plan"]["literal_rows"],
            self.predecessor_recipe["acquisition_plan"]["literal_rows"],
        )
        self.assertEqual(
            self.recipe["acquisition_plan"]["derivation_rules"],
            self.predecessor_recipe["acquisition_plan"]["derivation_rules"],
        )
        for key in ("command_rows", "test_rows", "lane_rows"):
            self.assertEqual(self.recipe[key], self.predecessor_recipe[key], key)

    def test_only_capture_consumers_move_to_v29_recipe_role(self):
        changed = {
            row["ordinal"]
            for prior, row in zip(
                self.predecessor_registry["rows"], self.registry["rows"], strict=True
            )
            if prior != row
        }
        self.assertEqual(changed, {2, 14})
        for ordinal in changed:
            roles = {
                item["schema_role"]
                for collection in ("inputs", "outputs")
                for item in self.registry["rows"][ordinal][collection]
                if item["object_kind"] == "RECIPE"
            }
            self.assertEqual(roles, {"native-bootstrap-recipe.v29"})

    def test_v151_failure_is_sealed_and_successor_is_nonqualifying(self):
        failure = json.loads(FAILURE.read_bytes())
        diagnostic = json.loads(DIAGNOSTIC.read_bytes())
        self.assertEqual(
            failure["capture_attempt_id"],
            "ed51a74f01d2c59df920900a7b5d7191dee7f741b411bcaf4ae962ea80e9db6d",
        )
        self.assertTrue(failure["failure_message"].startswith(
            "SOURCE_SIGNATURE_INVALID: HTTP unlisted redirect: "
        ))
        self.assertTrue(failure["receipt_consumed"])
        self.assertFalse(failure["retry_performed"])
        self.assertFalse(failure["amd_capture_started"])
        self.assertEqual(failure["cas_regular_file_count"], 0)
        self.assertEqual(failure["object_id"], "SIG-WAYLAND-1_25")
        self.assertEqual(failure["redirect_ordinal"], 1)
        self.assertEqual(failure["expected_redirect_count"], 1)
        self.assertEqual(
            failure["redirect_destination_identity"],
            "https://fsn1.your-objectstorage.com/fdo-gitlab-uploads/%40hashed/89/aa/89aa1e580023722db67646e8149eb246c748e180e34a1cf679ab0b41a416d904/3adc293987ec20e30e523a705a8ddeed/wayland-1.25.0.tar.xz.sig",
        )
        self.assertEqual(
            diagnostic["selected_successor"]["acceptance_scope"],
            "ONLY_SIG_WAYLAND_1_25_FOR_SL_WAYLAND_1_25_FROM_THE_EXACT_FROZEN_SIGNATURE_URL_THROUGH_THE_EXACT_GITLAB_UPLOAD_302_AND_THE_EXACT_OBJECT_STORAGE_302_WITH_NO_QUERY_USERINFO_OR_FRAGMENT",
        )
        self.assertFalse(diagnostic["network_read_performed"])
        self.assertFalse(diagnostic["promotion_evidence"])
        self.assertFalse(diagnostic["qualification_evidence"])
        successor = SUCCESSOR.read_text(encoding="utf-8")
        self.assertIn("HOST_I-V151-ATTEMPT-64dd9f07", successor)
        self.assertIn("separate Product V152", successor)
        self.assertIn("one fresh independently verified", " ".join(successor.split()))

    def test_active_surfaces_replay_v43_as_historical(self):
        producer = (ROOT / "tools/cmd/capture-native-bootstrap-sources/main.go").read_text()
        runner = (ROOT / "tools/cmd/run-native-bootstrap-source-capture/main.go").read_text()
        verifier = (ROOT / "tools/internal/nativebootstrapverify/verify.go").read_text()
        self.assertIn("contract.ValidateExecutableRecipeV29", producer)
        self.assertIn("contract.ValidateExecutableRecipeV28", producer)
        self.assertIn("waylandSignatureRedirect", producer)
        self.assertIn("native-bootstrap-recipe.v29.json", runner)
        self.assertIn("native-toolchain-v43/source-intel", runner)
        self.assertIn('activeDecisionID = "TD-010F-A8-PRODUCT-CAPSULE-V44"', verifier)
        self.assertIn("contract.ValidateExecutableRecipeV29", verifier)
        self.assertIn("v43DecisionID", verifier)
        self.assertIn("v42DecisionID", verifier)

    def test_v43_authority_document_binds_failure_and_diagnostic(self):
        authority = V43.read_text(encoding="utf-8")
        self.assertIn("TD-010F-A8-PRODUCT-CAPSULE-V43", authority)
        self.assertIn(str(FAILURE.relative_to(ROOT)), authority)
        self.assertIn(str(DIAGNOSTIC.relative_to(ROOT)), authority)


if __name__ == "__main__":
    unittest.main()
