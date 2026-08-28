#!/usr/bin/env python3
"""Native V40 Wayland SigV4 redirect authority checks."""

from __future__ import annotations

import importlib.util
import json
from pathlib import Path
import sys
import unittest


ROOT = Path(__file__).resolve().parents[3]
MODULE = ROOT / "scripts/release/v1_0/native_toolchain_v40_source_capture.py"
V40 = ROOT / "docs/architecture/native_toolchain_capsule_v40.md"
SUCCESSOR = ROOT / "docs/architecture/native_source_capture_wayland_sigv4_redirect_authority_successor_v1.md"
FAILURE = ROOT / "reports/v1_0/provenance/native-toolchain-v39/failed-attempts/HOST_I-V148-6350a49c-failure.json"
DIAGNOSTIC = ROOT / "reports/v1_0/provenance/native-toolchain-v39/diagnostics/wayland-sigv4-redirect-query-v149.v1.json"


def load_module():
    script_dir = str(MODULE.parent)
    if script_dir not in sys.path:
        sys.path.insert(0, script_dir)
    spec = importlib.util.spec_from_file_location(
        "native_toolchain_v40_source_capture", MODULE
    )
    if spec is None or spec.loader is None:
        raise AssertionError("Native V40 source-capture renderer is unavailable")
    module = importlib.util.module_from_spec(spec)
    sys.modules[spec.name] = module
    spec.loader.exec_module(module)
    return module


class NativeToolchainV40WaylandSigV4RedirectAuthorityTest(unittest.TestCase):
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

    def test_only_capture_consumers_move_to_v26_recipe_role(self):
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
            self.assertEqual(roles, {"native-bootstrap-recipe.v26"})

    def test_v148_failure_is_sealed_and_successor_is_nonqualifying(self):
        failure = json.loads(FAILURE.read_bytes())
        diagnostic = json.loads(DIAGNOSTIC.read_bytes())
        self.assertEqual(
            failure["capture_attempt_id"],
            "6350a49c5216473f20de8708b3184e2a3f736371b53d3e71ef2cab030f8013f7",
        )
        self.assertTrue(failure["failure_message"].startswith(
            "SOURCE_SIGNATURE_INVALID: HTTP listed redirect identity mismatch: "
        ))
        self.assertTrue(failure["receipt_consumed"])
        self.assertFalse(failure["retry_performed"])
        self.assertFalse(failure["amd_capture_started"])
        self.assertEqual(failure["cas_regular_file_count"], 0)
        self.assertTrue(failure["redirect_visible_tuple_matches_expected"])
        self.assertFalse(failure["redirect_query_presence_observed"])
        self.assertFalse(diagnostic["observed_failure"]["hidden_mismatch_component_observed"])
        self.assertEqual(
            diagnostic["selected_successor"]["acceptance_scope"],
            "ONLY_SL_WAYLAND_1_25_REDIRECT_1_EXACT_FROZEN_VISIBLE_TUPLE_PLUS_AWS_SIGV4_V1_QUERY",
        )
        self.assertFalse(diagnostic["network_read_performed"])
        self.assertFalse(diagnostic["promotion_evidence"])
        self.assertFalse(diagnostic["qualification_evidence"])
        successor = SUCCESSOR.read_text(encoding="utf-8")
        self.assertIn("HOST_I-V148-ATTEMPT-69715f8c", successor)
        self.assertIn("separate Product V149", successor)
        self.assertIn("one fresh independently verified", successor)

    def test_active_surfaces_select_v40_and_replay_v39(self):
        producer = (ROOT / "tools/cmd/capture-native-bootstrap-sources/main.go").read_text()
        runner = (ROOT / "tools/cmd/run-native-bootstrap-source-capture/main.go").read_text()
        verifier = (ROOT / "tools/internal/nativebootstrapverify/verify.go").read_text()
        self.assertIn("contract.ValidateExecutableRecipeV26", producer)
        self.assertIn("contract.ValidateExecutableRecipeV25", producer)
        self.assertIn("validWaylandObjectStorageRedirectQuery", producer)
        self.assertIn("destination_query_profile", producer)
        self.assertIn("native-bootstrap-recipe.v26.json", runner)
        self.assertIn("native-toolchain-v40/source-intel", runner)
        self.assertIn('activeDecisionID = "TD-010F-A8-PRODUCT-CAPSULE-V40"', verifier)
        self.assertIn("contract.ValidateExecutableRecipeV26", verifier)
        self.assertIn("v39DecisionID", verifier)

    def test_v40_authority_document_binds_failure_and_diagnostic(self):
        authority = V40.read_text(encoding="utf-8")
        self.assertIn("TD-010F-A8-PRODUCT-CAPSULE-V40", authority)
        self.assertIn(str(FAILURE.relative_to(ROOT)), authority)
        self.assertIn(str(DIAGNOSTIC.relative_to(ROOT)), authority)


if __name__ == "__main__":
    unittest.main()
