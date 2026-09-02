#!/usr/bin/env python3
"""Native V27 primary-authority signing-subkey successor checks."""

from __future__ import annotations

import hashlib
import importlib.util
import json
from pathlib import Path
import sys
import unittest


ROOT = Path(__file__).resolve().parents[3]
MODULE = ROOT / "scripts/release/v1_0/native_toolchain_v27_source_capture.py"
V26 = ROOT / "docs/architecture/native_toolchain_capsule_v26.md"
V27 = ROOT / "docs/architecture/native_toolchain_capsule_v27.md"
FAILURE = ROOT / (
    "reports/v1_0/provenance/native-toolchain-v26/failed-attempts/"
    "HOST_I-V128-353db23f-failure.json"
)
DIAGNOSTIC = ROOT / (
    "reports/v1_0/provenance/native-toolchain-v26/diagnostics/"
    "binutils-primary-subkey-v129.v1.json"
)
V26_SHA256 = "9461790406e42db2c27407171a3c84039c1d3d86528086ecb92cbf3c5104ffbd"
FAILURE_SHA256 = "f541452587e8d9ff5bf1da85341756bd68d5030be2acf73ec0c042116e49b134"
DIAGNOSTIC_SHA256 = "17888c52298e9e59c29c10b438124909352459bb45dc37ec7d46b0a08c8fdc34"


def load_module():
    script_dir = str(MODULE.parent)
    if script_dir not in sys.path:
        sys.path.insert(0, script_dir)
    spec = importlib.util.spec_from_file_location(
        "native_toolchain_v27_source_capture", MODULE
    )
    if spec is None or spec.loader is None:
        raise AssertionError("Native V27 source-capture renderer is unavailable")
    module = importlib.util.module_from_spec(spec)
    sys.modules[spec.name] = module
    spec.loader.exec_module(module)
    return module


class NativeToolchainV27PrimaryAuthoritySubkeySuccessorTest(unittest.TestCase):
    @classmethod
    def setUpClass(cls):
        cls.module = load_module()
        cls.outputs = cls.module.render(ROOT)
        cls.recipe = json.loads(cls.outputs[cls.module.RECIPE])
        cls.registry = json.loads(cls.outputs[cls.module.REGISTRY])
        cls.predecessor = json.loads((ROOT / cls.module.PREDECESSOR_RECIPE).read_bytes())

    def test_predecessor_failure_diagnostic_and_authority_are_frozen(self):
        self.assertEqual(hashlib.sha256(V26.read_bytes()).hexdigest(), V26_SHA256)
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
        authority = V27.read_text(encoding="utf-8")
        self.assertIn("Decision ID: `TD-010F-A8-PRODUCT-CAPSULE-V27`", authority)
        self.assertIn(f"Parent SHA-256: `{V26_SHA256}`", authority)
        self.assertIn(f"`{FAILURE_SHA256}`", authority)

    def test_v128_failure_is_consumed_and_not_retried(self):
        failure = json.loads(FAILURE.read_bytes())
        self.assertEqual(failure["failure_class"], "SOURCE_SIGNATURE_INVALID")
        self.assertEqual(failure["failure_message"], "OpenPGP signature packet absent")
        self.assertTrue(failure["network_capture_started"])
        self.assertTrue(failure["receipt_consumed"])
        self.assertFalse(failure["retry_performed"])
        self.assertEqual(failure["http_response_set_bytes"], 0)
        self.assertEqual(failure["cas_regular_file_count"], 0)
        self.assertFalse(failure["external_upload_performed"])

    def test_receipt_free_diagnostic_proves_primary_subkey_filter_failure(self):
        diagnostic = json.loads(DIAGNOSTIC.read_bytes())
        self.assertEqual(diagnostic["purpose"], "REPAIR_DIAGNOSIS_ONLY")
        self.assertFalse(diagnostic["qualification_evidence"])
        self.assertFalse(diagnostic["promotion_evidence"])
        self.assertFalse(diagnostic["receipt_present"])
        self.assertFalse(diagnostic["external_upload_performed"])
        authority = diagnostic["observed_authority"]
        signature = diagnostic["observed_signature"]
        failure = diagnostic["observed_parser_failure"]
        self.assertEqual(
            authority["required_primary_fingerprint"],
            "5EF3A41171BB77E6110ED2D01F3D03348DB1A3E2",
        )
        self.assertTrue(authority["issuer_is_bound_signing_subkey"])
        self.assertEqual(
            authority["issuer_subkey_fingerprint"], signature["issuer_fingerprint"]
        )
        self.assertLess(
            authority["issuer_subkey_expiration_time_unix"],
            signature["creation_time_unix"],
        )
        self.assertTrue(failure["signature_packet_actually_present"])
        self.assertTrue(failure["signature_packet_was_skipped"])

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

    def test_v27_preserves_v26_except_exact_binutils_mode(self):
        predecessor_plan = self.predecessor["acquisition_plan"]
        current_plan = self.recipe["acquisition_plan"]
        self.assertEqual(current_plan["derivation_rules"], predecessor_plan["derivation_rules"])
        self.assertEqual(self.recipe["command_rows"], self.predecessor["command_rows"])
        self.assertEqual(self.recipe["test_rows"], self.predecessor["test_rows"])
        self.assertEqual(self.recipe["lane_rows"], self.predecessor["lane_rows"])
        predecessor_rows = {
            row["source_id"]: row for row in predecessor_plan["literal_rows"]
        }
        current_rows = {row["source_id"]: row for row in current_plan["literal_rows"]}
        self.assertEqual(set(current_rows), set(predecessor_rows))
        for source_id in current_rows:
            if source_id != "SL-BINUTILS-2_46_1":
                self.assertEqual(current_rows[source_id], predecessor_rows[source_id])
                continue
            predecessor = dict(predecessor_rows[source_id])
            current = dict(current_rows[source_id])
            self.assertEqual(predecessor.pop("authentication_mode"), "OPENPGP_DETACHED_V1")
            self.assertEqual(
                current.pop("authentication_mode"),
                "OPENPGP_DETACHED_EXACT_POST_EXPIRY_SUBKEY_V1",
            )
            predecessor.pop("row_id")
            current.pop("row_id")
            self.assertEqual(current, predecessor)

    def test_only_capture_consumers_move_to_v13_recipe_role(self):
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
        self.assertEqual(recipe_roles[2], {"native-bootstrap-recipe.v13"})
        self.assertEqual(recipe_roles[11], {"native-bootstrap-recipe.v2"})
        self.assertEqual(recipe_roles[14], {"native-bootstrap-recipe.v13"})

    def test_active_identities_and_destination_set_are_exact(self):
        self.assertEqual(self.recipe["decision_id"], self.module.DECISION)
        self.assertEqual(
            self.recipe["recipe_id"],
            "0c62fd50d7b46c992948aeee405b030070fb59323a01e27846a6126190c93614",
        )
        self.assertEqual(
            self.registry["registry_id"],
            "80eaf0efb6c410e1c045a08a78d099612285604e0c2ab58ccafb9a5d5fb466f3",
        )
        self.assertEqual(
            self.registry["rows"][2]["row_id"],
            "065ee0e87f71fe1e06dd095132b46e1a71f4993e77ca189d4d355cd09e39a6c3",
        )
        self.assertEqual(
            self.registry["rows"][14]["row_id"],
            "cd1820b7dafa88e8bc30584ff51498a0db03c75935742d36e89b1fc4c6ad9856",
        )
        self.assertEqual(
            self.module.destination_set(self.recipe),
            "c2a082f4de4bdeb7a007766a107814fab03c2e2562d2702b054478f6b0d21f54",
        )

    def test_producer_resolves_primary_subkey_and_keeps_exact_exceptions(self):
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
        self.assertIn("TestBinutilsPostExpirySubkeyPolicyIsExact", regression)


if __name__ == "__main__":
    unittest.main()
