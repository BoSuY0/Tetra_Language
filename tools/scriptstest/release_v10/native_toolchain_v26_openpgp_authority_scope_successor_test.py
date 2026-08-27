#!/usr/bin/env python3
"""Native V26 exact OpenPGP authority-scope successor checks."""

from __future__ import annotations

import hashlib
import importlib.util
import json
from pathlib import Path
import sys
import unittest


ROOT = Path(__file__).resolve().parents[3]
MODULE = ROOT / "scripts/release/v1_0/native_toolchain_v26_source_capture.py"
V25 = ROOT / "docs/architecture/native_toolchain_capsule_v25.md"
V26 = ROOT / "docs/architecture/native_toolchain_capsule_v26.md"
FAILURE = ROOT / (
    "reports/v1_0/provenance/native-toolchain-v25/failed-attempts/"
    "HOST_I-V127-43ba99b4-failure.json"
)
DIAGNOSTIC = ROOT / (
    "reports/v1_0/provenance/native-toolchain-v25/diagnostics/"
    "gnu-keyring-target-selection-v128.v1.json"
)
V25_SHA256 = "fefc1b94934a523a31ec091605e104720e17849ade7036c68c66b67f34f00267"
FAILURE_SHA256 = "c148706539060bd6fef4a663cb6270751e93c1a42820c6a0f254c041f534d371"
DIAGNOSTIC_SHA256 = "55112a6cba5f61025caa39858294ed6f09fbc0d79ba8400ab2e0546e70fdfefb"


def load_module():
    script_dir = str(MODULE.parent)
    if script_dir not in sys.path:
        sys.path.insert(0, script_dir)
    spec = importlib.util.spec_from_file_location(
        "native_toolchain_v26_source_capture", MODULE
    )
    if spec is None or spec.loader is None:
        raise AssertionError("Native V26 source-capture renderer is unavailable")
    module = importlib.util.module_from_spec(spec)
    sys.modules[spec.name] = module
    spec.loader.exec_module(module)
    return module


class NativeToolchainV26OpenPGPAuthorityScopeSuccessorTest(unittest.TestCase):
    @classmethod
    def setUpClass(cls):
        cls.module = load_module()
        cls.outputs = cls.module.render(ROOT)
        cls.recipe = json.loads(cls.outputs[cls.module.RECIPE])
        cls.registry = json.loads(cls.outputs[cls.module.REGISTRY])
        cls.predecessor = json.loads((ROOT / cls.module.PREDECESSOR_RECIPE).read_bytes())

    def test_predecessor_failure_diagnostic_and_authority_are_frozen(self):
        self.assertEqual(hashlib.sha256(V25.read_bytes()).hexdigest(), V25_SHA256)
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
        authority = V26.read_text(encoding="utf-8")
        self.assertIn("Decision ID: `TD-010F-A8-PRODUCT-CAPSULE-V26`", authority)
        self.assertIn(f"Parent SHA-256: `{V25_SHA256}`", authority)
        self.assertIn(f"`{FAILURE_SHA256}`", authority)

    def test_v127_failure_is_consumed_and_not_retried(self):
        failure = json.loads(FAILURE.read_bytes())
        self.assertEqual(failure["failure_class"], "SOURCE_SIGNATURE_INVALID")
        self.assertEqual(failure["failure_message"], "OpenPGP subkey binding signature invalid")
        self.assertTrue(failure["network_capture_started"])
        self.assertTrue(failure["receipt_consumed"])
        self.assertFalse(failure["retry_performed"])
        self.assertEqual(failure["http_response_set_bytes"], 0)
        self.assertEqual(failure["cas_regular_file_count"], 0)
        self.assertFalse(failure["external_upload_performed"])

    def test_receipt_free_diagnostic_proves_unrelated_binding_failure(self):
        diagnostic = json.loads(DIAGNOSTIC.read_bytes())
        self.assertEqual(diagnostic["purpose"], "REPAIR_DIAGNOSIS_ONLY")
        self.assertFalse(diagnostic["qualification_evidence"])
        self.assertFalse(diagnostic["promotion_evidence"])
        self.assertFalse(diagnostic["receipt_present"])
        self.assertFalse(diagnostic["external_upload_performed"])
        keyring = diagnostic["observed_keyring"]
        failure = diagnostic["observed_parser_failure"]
        self.assertEqual(keyring["gpg_public_key_count"], 612)
        self.assertEqual(keyring["required_signer_occurrence_count"], 1)
        self.assertEqual(keyring["required_signer_kind"], "PRIMARY_KEY")
        self.assertFalse(failure["first_invalid_binding_is_required_primary"])
        self.assertFalse(failure["first_invalid_binding_is_required_subkey"])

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

    def test_v26_preserves_every_v25_source_and_topology_row(self):
        predecessor_plan = self.predecessor["acquisition_plan"]
        current_plan = self.recipe["acquisition_plan"]
        self.assertEqual(current_plan["derivation_rules"], predecessor_plan["derivation_rules"])
        self.assertEqual(self.recipe["command_rows"], self.predecessor["command_rows"])
        self.assertEqual(self.recipe["test_rows"], self.predecessor["test_rows"])
        self.assertEqual(self.recipe["lane_rows"], self.predecessor["lane_rows"])
        self.assertEqual(current_plan["literal_rows"], predecessor_plan["literal_rows"])

    def test_only_capture_consumers_move_to_v12_recipe_role(self):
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
        self.assertEqual(recipe_roles[2], {"native-bootstrap-recipe.v12"})
        self.assertEqual(recipe_roles[11], {"native-bootstrap-recipe.v2"})
        self.assertEqual(recipe_roles[14], {"native-bootstrap-recipe.v12"})

    def test_active_identities_and_destination_set_are_exact(self):
        self.assertEqual(self.recipe["decision_id"], self.module.DECISION)
        self.assertEqual(
            self.recipe["recipe_id"],
            "63469703fba95bda8d0e6112a29a5df140b4358aa516fef80035e496dc44c3e4",
        )
        self.assertEqual(
            self.registry["registry_id"],
            "eebbe5ef6f43ae1fded6ef834b7a3d2c387d9499e2288433446e1085f1916d71",
        )
        self.assertEqual(
            self.registry["rows"][2]["row_id"],
            "e5db740eecec8cc97ecdd2d9deef837413ea30911a6a345d13f2b9eaddc8e3e3",
        )
        self.assertEqual(
            self.registry["rows"][14]["row_id"],
            "9955414f16d88f081c150cadc490b650eebe11412ec297f9d7613a6b293217f0",
        )
        self.assertEqual(
            self.module.destination_set(self.recipe),
            "71fa2e73e017f48d79c0b3bca55468fba22000383d27313b301b59afce10d20f",
        )

    def test_producer_selects_exact_entity_and_keeps_sha1_scope(self):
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
        self.assertIn(
            "TestVerifyDetachedOpenPGPIgnoresUnrelatedMalformedSubkeyBinding",
            regression,
        )


if __name__ == "__main__":
    unittest.main()
