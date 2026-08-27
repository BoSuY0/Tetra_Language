#!/usr/bin/env python3
"""Native V28 certify-only primary-authority successor checks."""

from __future__ import annotations

import hashlib
import importlib.util
import json
from pathlib import Path
import sys
import unittest


ROOT = Path(__file__).resolve().parents[3]
MODULE = ROOT / "scripts/release/v1_0/native_toolchain_v28_source_capture.py"
V27 = ROOT / "docs/architecture/native_toolchain_capsule_v27.md"
V28 = ROOT / "docs/architecture/native_toolchain_capsule_v28.md"
FAILURE = ROOT / (
    "reports/v1_0/provenance/native-toolchain-v27/failed-attempts/"
    "HOST_I-V129-5cbf8cee-failure.json"
)
DIAGNOSTIC = ROOT / (
    "reports/v1_0/provenance/native-toolchain-v27/diagnostics/"
    "binutils-certify-only-primary-v130.v1.json"
)
V27_SHA256 = "79e33c5c53f0e54dab577d609bf18709a04f6e7def143b9bdc2e4d2dc7b335de"
FAILURE_SHA256 = "a63d776f3fb1a788a86b4280b8c59a82c610f7600643c9e9749248cdea165ef8"
DIAGNOSTIC_SHA256 = "8f781ab86b65dae5f9898b1d84f9d36fe94142082a01f9bbc86ce85ffec31079"


def load_module():
    script_dir = str(MODULE.parent)
    if script_dir not in sys.path:
        sys.path.insert(0, script_dir)
    spec = importlib.util.spec_from_file_location(
        "native_toolchain_v28_source_capture", MODULE
    )
    if spec is None or spec.loader is None:
        raise AssertionError("Native V28 source-capture renderer is unavailable")
    module = importlib.util.module_from_spec(spec)
    sys.modules[spec.name] = module
    spec.loader.exec_module(module)
    return module


class NativeToolchainV28CertifyOnlyPrimarySuccessorTest(unittest.TestCase):
    @classmethod
    def setUpClass(cls):
        cls.module = load_module()
        cls.outputs = cls.module.render(ROOT)
        cls.recipe = json.loads(cls.outputs[cls.module.RECIPE])
        cls.registry = json.loads(cls.outputs[cls.module.REGISTRY])
        cls.predecessor = json.loads((ROOT / cls.module.PREDECESSOR_RECIPE).read_bytes())

    def test_predecessor_failure_diagnostic_and_authority_are_frozen(self):
        self.assertEqual(hashlib.sha256(V27.read_bytes()).hexdigest(), V27_SHA256)
        self.assertEqual(hashlib.sha256(FAILURE.read_bytes()).hexdigest(), FAILURE_SHA256)
        self.assertEqual(
            hashlib.sha256(DIAGNOSTIC.read_bytes()).hexdigest(), DIAGNOSTIC_SHA256
        )
        self.assertEqual(
            hashlib.sha256((ROOT / self.module.PREDECESSOR_RECIPE).read_bytes()).hexdigest(),
            self.module.PREDECESSOR_RECIPE_SHA256,
        )
        self.assertEqual(
            hashlib.sha256((ROOT / self.module.PREDECESSOR_REGISTRY).read_bytes()).hexdigest(),
            self.module.PREDECESSOR_REGISTRY_SHA256,
        )
        authority = V28.read_text(encoding="utf-8")
        self.assertIn("Decision ID: `TD-010F-A8-PRODUCT-CAPSULE-V28`", authority)
        self.assertIn(f"Parent SHA-256: `{V27_SHA256}`", authority)
        self.assertIn(f"`{FAILURE_SHA256}`", authority)

    def test_v129_failure_is_consumed_and_not_retried(self):
        failure = json.loads(FAILURE.read_bytes())
        self.assertEqual(failure["failure_class"], "SOURCE_SIGNATURE_INVALID")
        self.assertEqual(
            failure["failure_message"], "OpenPGP primary key is not signing-capable"
        )
        self.assertTrue(failure["network_capture_started"])
        self.assertTrue(failure["receipt_consumed"])
        self.assertFalse(failure["retry_performed"])
        self.assertEqual(failure["http_response_set_bytes"], 0)
        self.assertEqual(failure["cas_regular_file_count"], 0)
        self.assertFalse(failure["external_upload_performed"])

    def test_receipt_free_diagnostic_proves_certify_only_primary_failure(self):
        diagnostic = json.loads(DIAGNOSTIC.read_bytes())
        self.assertEqual(diagnostic["purpose"], "REPAIR_DIAGNOSIS_ONLY")
        self.assertFalse(diagnostic["qualification_evidence"])
        self.assertFalse(diagnostic["promotion_evidence"])
        self.assertFalse(diagnostic["receipt_present"])
        self.assertFalse(diagnostic["external_upload_performed"])
        policy = diagnostic["observed_policy_path"]
        failure = diagnostic["observed_failure"]
        self.assertEqual(
            policy["pinned_primary_authority_fingerprint"],
            "5EF3A41171BB77E6110ED2D01F3D03348DB1A3E2",
        )
        self.assertEqual(
            policy["actual_signer_fingerprint"],
            "25A6BB88DD9B764C6B5541C2738409F520DF9190",
        )
        self.assertEqual(policy["actual_detached_signer"], "BOUND_SIGNING_SUBKEY")
        self.assertEqual(
            failure["failure_message"], "OpenPGP primary key is not signing-capable"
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

    def test_v28_preserves_v27_literal_derivation_and_topology_rows(self):
        predecessor_plan = self.predecessor["acquisition_plan"]
        current_plan = self.recipe["acquisition_plan"]
        self.assertEqual(current_plan["derivation_rules"], predecessor_plan["derivation_rules"])
        self.assertEqual(self.recipe["command_rows"], self.predecessor["command_rows"])
        self.assertEqual(self.recipe["test_rows"], self.predecessor["test_rows"])
        self.assertEqual(self.recipe["lane_rows"], self.predecessor["lane_rows"])
        self.assertEqual(current_plan["literal_rows"], predecessor_plan["literal_rows"])

    def test_only_capture_consumers_move_to_v14_recipe_role(self):
        recipe_roles = {
            row["ordinal"]: {
                item["schema_role"]
                for collection in ("inputs", "outputs")
                for item in row[collection]
                if item["object_kind"] == "RECIPE"
            }
            for row in self.registry["rows"]
        }
        self.assertEqual(recipe_roles[1], {"native-bootstrap-recipe.v2"})
        self.assertEqual(recipe_roles[2], {"native-bootstrap-recipe.v14"})
        self.assertEqual(recipe_roles[11], {"native-bootstrap-recipe.v2"})
        self.assertEqual(recipe_roles[14], {"native-bootstrap-recipe.v14"})

    def test_active_identities_and_destination_set_are_exact(self):
        self.assertEqual(self.recipe["decision_id"], self.module.DECISION)
        self.assertEqual(
            self.recipe["recipe_id"],
            "7a473e7332b95cbddb8f7d77476d968fb74b0b273f81b249aa2348c5f7dec642",
        )
        self.assertEqual(
            self.registry["registry_id"],
            "4771be2c933709f591f9ee1cc4c3e8831d375e23c48aff125aca0a394c3ead70",
        )
        self.assertEqual(
            self.registry["rows"][2]["row_id"],
            "42574f1f556b19cabdd3fa23d4fbb6d9d6d5274ac7e5375fde99855508bc707b",
        )
        self.assertEqual(
            self.registry["rows"][14]["row_id"],
            "e578f69a19a81f9b08926aea30e2efb9df669ab2cdeb9d92d51409ca5c163792",
        )
        self.assertEqual(
            self.module.destination_set(self.recipe),
            "0d4e1280269865c935d20384687897b5f4108280e1ed307cf43abd895d13d587",
        )

    def test_producer_separates_primary_authority_and_signer_capability(self):
        source = (ROOT / "tools/cmd/capture-native-bootstrap-sources/main.go").read_text()
        regression = (
            ROOT / "tools/cmd/capture-native-bootstrap-sources/main_test.go"
        ).read_text()
        self.assertIn("parsedSignature.hashAlgorithm == 2 && !policy.allowSHA1", source)
        self.assertIn("allowLegacyGCCSHA1Signature", source)
        self.assertIn("OPENPGP_DETACHED_EXACT_SHA1_LEGACY_V1", source)
        self.assertIn("TestVerifyDetachedOpenPGPReaderRejectsSHA1UnlessExplicit", regression)
        self.assertIn("TestLegacyGCCSHA1PolicyIsExact", regression)
        self.assertIn("selectOpenPGPAuthorityEntity", source)
        self.assertIn("resolveOpenPGPAuthoritySigningFingerprint", source)
        self.assertIn("allowExactBinutilsPostExpirySubkey", source)
        self.assertIn("OPENPGP_DETACHED_EXACT_POST_EXPIRY_SUBKEY_V1", source)
        self.assertIn(
            "TestVerifyDetachedOpenPGPIgnoresUnrelatedMalformedSubkeyBinding",
            regression,
        )
        self.assertIn(
            "TestVerifyDetachedOpenPGPPrimaryAuthorityAcceptsBoundSigningSubkey",
            regression,
        )
        self.assertIn(
            "TestVerifyDetachedOpenPGPCertifyOnlyPrimaryAcceptsBoundSigningSubkey",
            regression,
        )
        self.assertIn("policy.allowPrimaryKeyExpiry, true", source)
        self.assertIn("policy.allowPrimaryKeyExpiry, false", source)
        self.assertIn("TestBinutilsPostExpirySubkeyPolicyIsExact", regression)


if __name__ == "__main__":
    unittest.main()
