#!/usr/bin/env python3
"""Native V46 Wayland signature PGP content-type authority checks."""

from __future__ import annotations

import hashlib
import importlib.util
import json
from pathlib import Path
import sys
import unittest


ROOT = Path(__file__).resolve().parents[3]
MODULE = ROOT / "scripts/release/v1_0/native_toolchain_v46_source_capture.py"
V46 = ROOT / "docs/architecture/native_toolchain_capsule_v46.md"
FAILURE = ROOT / "reports/v1_0/provenance/native-toolchain-v45/failed-attempts/HOST_I-V154-5a08c632-failure.json"
DIAGNOSTIC = ROOT / "reports/v1_0/provenance/native-toolchain-v45/diagnostics/wayland-signature-pgp-content-type-v155.v1.json"


def load_module():
    script_dir = str(MODULE.parent)
    if script_dir not in sys.path:
        sys.path.insert(0, script_dir)
    spec = importlib.util.spec_from_file_location(
        "native_toolchain_v46_source_capture", MODULE
    )
    if spec is None or spec.loader is None:
        raise AssertionError("Native V46 source-capture renderer is unavailable")
    module = importlib.util.module_from_spec(spec)
    sys.modules[spec.name] = module
    spec.loader.exec_module(module)
    return module


class NativeToolchainV46WaylandSignaturePGPContentTypeAuthorityTest(unittest.TestCase):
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

    def test_only_capture_consumers_move_to_v32_recipe_role(self):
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
            self.assertEqual(roles, {"native-bootstrap-recipe.v32"})

    def test_v154_failure_is_exactly_preserved_and_nonqualifying(self):
        failure = json.loads(FAILURE.read_bytes())
        diagnostic = json.loads(DIAGNOSTIC.read_bytes())
        self.assertEqual(
            hashlib.sha256(FAILURE.read_bytes()).hexdigest(),
            "c21e33d6fe7edb7d8871bc65e4cec1aeaa41b394f02ea8faf0a396de86b5dd6f",
        )
        self.assertEqual(
            failure["capture_attempt_id"],
            "5a08c6326b33145b8867c4076b4b99b378d8cfe00f3412478c1b5cf9a82711e3",
        )
        self.assertTrue(failure["receipt_consumed"])
        self.assertFalse(failure["retry_performed"])
        self.assertFalse(failure["amd_capture_started"])
        self.assertEqual(failure["cas_regular_file_count"], 0)
        self.assertEqual(failure["destination_query_profile"], "OTHER")
        self.assertEqual(failure["destination_query_pair_count"], 8)
        self.assertEqual(failure["destination_query_key_count"], 8)
        self.assertTrue(failure["destination_query_exact_key_set"])
        self.assertEqual(failure["destination_query_base_sigv4_profile"], "VALID")
        self.assertEqual(
            failure["destination_query_content_disposition_profile"],
            "ATTACHMENT_SIGNATURE_FILENAME",
        )
        self.assertEqual(
            failure["destination_query_content_type_profile"],
            "APPLICATION_PGP_SIGNATURE",
        )
        self.assertEqual(
            failure["destination_query_key_set_sha256"],
            "b2719c5e7363895b48a1905348bb64ce60e93e87fc3eb4ec01299cacabd6fcf9",
        )
        self.assertFalse(failure["destination_query_values_recorded"])
        self.assertFalse(diagnostic["network_read_performed"])
        self.assertFalse(diagnostic["promotion_evidence"])
        self.assertFalse(diagnostic["qualification_evidence"])

    def test_active_surfaces_select_v46_and_replay_v45(self):
        producer = (ROOT / "tools/cmd/capture-native-bootstrap-sources/main.go").read_text()
        runner = (ROOT / "tools/cmd/run-native-bootstrap-source-capture/main.go").read_text()
        verifier = (ROOT / "tools/internal/nativebootstrapverify/verify.go").read_text()
        self.assertIn("contract.ValidateExecutableRecipeV32", producer)
        self.assertIn("contract.ValidateExecutableRecipeV31", producer)
        self.assertIn("contract.ValidateExecutableRecipeV30", producer)
        self.assertIn("AWS_SIGV4_SIGNATURE_RESPONSE_OVERRIDES_V1", producer)
        self.assertIn("destination_query_content_type_profile", producer)
        self.assertIn("native-bootstrap-recipe.v32.json", runner)
        self.assertIn("native-bootstrap-recipe.v31.json", runner)
        self.assertIn("native-toolchain-v46/source-intel", runner)
        self.assertIn('activeDecisionID = "TD-010F-A8-PRODUCT-CAPSULE-V46"', verifier)
        self.assertIn("contract.ValidateExecutableRecipeV32", verifier)
        self.assertIn("contract.ValidateExecutableRecipeV31", verifier)
        self.assertIn("v45DecisionID", verifier)

    def test_v46_authority_document_binds_failure_and_diagnostic(self):
        authority = V46.read_text(encoding="utf-8")
        self.assertIn("TD-010F-A8-PRODUCT-CAPSULE-V46", authority)
        self.assertIn(str(FAILURE.relative_to(ROOT)), authority)
        self.assertIn(str(DIAGNOSTIC.relative_to(ROOT)), authority)
        self.assertIn("raw presigned query values were not recorded", authority.lower())


if __name__ == "__main__":
    unittest.main()
