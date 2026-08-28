#!/usr/bin/env python3
"""Native V41 Wayland SigV4 response-override authority checks."""

from __future__ import annotations

import importlib.util
import json
from pathlib import Path
import sys
import unittest


ROOT = Path(__file__).resolve().parents[3]
MODULE = ROOT / "scripts/release/v1_0/native_toolchain_v41_source_capture.py"
V41 = ROOT / "docs/architecture/native_toolchain_capsule_v41.md"
SUCCESSOR = ROOT / "docs/architecture/native_source_capture_wayland_sigv4_response_overrides_authority_successor_v1.md"
FAILURE = ROOT / "reports/v1_0/provenance/native-toolchain-v40/failed-attempts/HOST_I-V149-d68f596f-failure.json"
DIAGNOSTIC = ROOT / "reports/v1_0/provenance/native-toolchain-v40/diagnostics/wayland-sigv4-response-overrides-v150.v1.json"


def load_module():
    script_dir = str(MODULE.parent)
    if script_dir not in sys.path:
        sys.path.insert(0, script_dir)
    spec = importlib.util.spec_from_file_location(
        "native_toolchain_v41_source_capture", MODULE
    )
    if spec is None or spec.loader is None:
        raise AssertionError("Native V41 source-capture renderer is unavailable")
    module = importlib.util.module_from_spec(spec)
    sys.modules[spec.name] = module
    spec.loader.exec_module(module)
    return module


class NativeToolchainV41WaylandSigV4ResponseOverridesAuthorityTest(unittest.TestCase):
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

    def test_only_capture_consumers_move_to_v27_recipe_role(self):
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
            self.assertEqual(roles, {"native-bootstrap-recipe.v27"})

    def test_v149_failure_is_sealed_and_successor_is_nonqualifying(self):
        failure = json.loads(FAILURE.read_bytes())
        diagnostic = json.loads(DIAGNOSTIC.read_bytes())
        self.assertEqual(
            failure["capture_attempt_id"],
            "d68f596f8aff48076ecbc36d117a0e0d7ac9b075551677bd9bbb87b264a7eb2c",
        )
        self.assertTrue(failure["failure_message"].startswith(
            "SOURCE_SIGNATURE_INVALID: HTTP listed redirect identity mismatch: "
        ))
        self.assertTrue(failure["receipt_consumed"])
        self.assertFalse(failure["retry_performed"])
        self.assertFalse(failure["amd_capture_started"])
        self.assertEqual(failure["cas_regular_file_count"], 0)
        self.assertTrue(failure["redirect_visible_tuple_matches_expected"])
        self.assertTrue(failure["redirect_query_presence_observed"])
        self.assertEqual(failure["redirect_query_pair_count_observed"], 8)
        self.assertEqual(failure["redirect_query_key_count_observed"], 8)
        self.assertEqual(
            failure["redirect_query_key_set_sha256_observed"],
            "b2719c5e7363895b48a1905348bb64ce60e93e87fc3eb4ec01299cacabd6fcf9",
        )
        self.assertEqual(diagnostic["offline_key_set_inference"]["result"], "EXACT_DIGEST_MATCH")
        self.assertEqual(
            diagnostic["selected_successor"]["acceptance_scope"],
            "ONLY_SL_WAYLAND_1_25_REDIRECT_1_EXACT_FROZEN_VISIBLE_TUPLE_PLUS_EITHER_STRICT_SIX_KEY_SIGV4_OR_STRICT_EIGHT_KEY_RESPONSE_OVERRIDE_PROFILE",
        )
        self.assertFalse(diagnostic["network_read_performed"])
        self.assertFalse(diagnostic["promotion_evidence"])
        self.assertFalse(diagnostic["qualification_evidence"])
        successor = SUCCESSOR.read_text(encoding="utf-8")
        self.assertIn("HOST_I-V149-ATTEMPT-43e020f7", successor)
        self.assertIn("separate Product V150", successor)
        self.assertIn("one fresh independently verified", " ".join(successor.split()))

    def test_active_surfaces_select_v43_and_replay_v42_v41(self):
        producer = (ROOT / "tools/cmd/capture-native-bootstrap-sources/main.go").read_text()
        runner = (ROOT / "tools/cmd/run-native-bootstrap-source-capture/main.go").read_text()
        verifier = (ROOT / "tools/internal/nativebootstrapverify/verify.go").read_text()
        self.assertIn("contract.ValidateExecutableRecipeV29", producer)
        self.assertIn("contract.ValidateExecutableRecipeV28", producer)
        self.assertIn("contract.ValidateExecutableRecipeV27", producer)
        self.assertIn("contract.ValidateExecutableRecipeV26", producer)
        self.assertIn("validWaylandObjectStorageRedirectQuery", producer)
        self.assertIn("destination_query_profile", producer)
        self.assertIn("native-bootstrap-recipe.v29.json", runner)
        self.assertIn("native-toolchain-v43/source-intel", runner)
        self.assertIn("native-bootstrap-recipe.v28.json", runner)
        self.assertIn("native-toolchain-v42/source-intel", runner)
        self.assertIn('activeDecisionID = "TD-010F-A8-PRODUCT-CAPSULE-V43"', verifier)
        self.assertIn("contract.ValidateExecutableRecipeV29", verifier)
        self.assertIn("contract.ValidateExecutableRecipeV28", verifier)
        self.assertIn("contract.ValidateExecutableRecipeV27", verifier)
        self.assertIn("v42DecisionID", verifier)
        self.assertIn("v41DecisionID", verifier)
        self.assertIn("v40DecisionID", verifier)

    def test_v41_authority_document_binds_failure_and_diagnostic(self):
        authority = V41.read_text(encoding="utf-8")
        self.assertIn("TD-010F-A8-PRODUCT-CAPSULE-V41", authority)
        self.assertIn(str(FAILURE.relative_to(ROOT)), authority)
        self.assertIn(str(DIAGNOSTIC.relative_to(ROOT)), authority)


if __name__ == "__main__":
    unittest.main()
