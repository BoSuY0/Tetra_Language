#!/usr/bin/env python3
"""Native V25 exact GCC legacy-signature successor checks."""

from __future__ import annotations

import copy
import hashlib
import importlib.util
import json
from pathlib import Path
import sys
import unittest


ROOT = Path(__file__).resolve().parents[3]
MODULE = ROOT / "scripts/release/v1_0/native_toolchain_v25_source_capture.py"
V24 = ROOT / "docs/architecture/native_toolchain_capsule_v24.md"
V25 = ROOT / "docs/architecture/native_toolchain_capsule_v25.md"
FAILURE = ROOT / (
    "reports/v1_0/provenance/native-toolchain-v24/failed-attempts/"
    "HOST_I-V126-0c2680c0-failure.json"
)
DIAGNOSTIC = ROOT / (
    "reports/v1_0/provenance/native-toolchain-v24/diagnostics/"
    "gcc-sha1-signature-v127.v1.json"
)
V24_SHA256 = "8a08a4e72d8a232db62dfd482f3ac47ceed9a1ac1dc2d9bd4a913e21b283f708"
FAILURE_SHA256 = "f6540c797d2e65fbda01ca2c1f395adba9c2980aae6037b4886d0a808faea665"
DIAGNOSTIC_SHA256 = "951bfd87802b8ce503b72db17b3998de30e11db3e146b3e5a2bea2d93cb58d12"


def load_module():
    script_dir = str(MODULE.parent)
    if script_dir not in sys.path:
        sys.path.insert(0, script_dir)
    spec = importlib.util.spec_from_file_location(
        "native_toolchain_v25_source_capture", MODULE
    )
    if spec is None or spec.loader is None:
        raise AssertionError("Native V25 source-capture renderer is unavailable")
    module = importlib.util.module_from_spec(spec)
    sys.modules[spec.name] = module
    spec.loader.exec_module(module)
    return module


class NativeToolchainV25GCCLegacySignatureSuccessorTest(unittest.TestCase):
    @classmethod
    def setUpClass(cls):
        cls.module = load_module()
        cls.outputs = cls.module.render(ROOT)
        cls.recipe = json.loads(cls.outputs[cls.module.RECIPE])
        cls.registry = json.loads(cls.outputs[cls.module.REGISTRY])
        cls.predecessor = json.loads((ROOT / cls.module.PREDECESSOR_RECIPE).read_bytes())

    def test_predecessor_failure_diagnostic_and_authority_are_frozen(self):
        self.assertEqual(hashlib.sha256(V24.read_bytes()).hexdigest(), V24_SHA256)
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
        authority = V25.read_text(encoding="utf-8")
        self.assertIn("Decision ID: `TD-010F-A8-PRODUCT-CAPSULE-V25`", authority)
        self.assertIn(f"Parent SHA-256: `{V24_SHA256}`", authority)
        self.assertIn(f"`{FAILURE_SHA256}`", authority)

    def test_v126_failure_is_consumed_and_not_retried(self):
        failure = json.loads(FAILURE.read_bytes())
        self.assertEqual(failure["failure_class"], "SOURCE_SIGNATURE_INVALID")
        self.assertEqual(failure["failure_message"], "OpenPGP SHA-1 signature forbidden")
        self.assertTrue(failure["network_capture_started"])
        self.assertTrue(failure["receipt_consumed"])
        self.assertFalse(failure["retry_performed"])
        self.assertEqual(failure["http_response_set_bytes"], 0)
        self.assertEqual(failure["cas_regular_file_count"], 0)
        self.assertFalse(failure["external_upload_performed"])

    def test_receipt_free_diagnostic_proves_one_scoped_sha1_tuple(self):
        diagnostic = json.loads(DIAGNOSTIC.read_bytes())
        self.assertEqual(diagnostic["purpose"], "REPAIR_DIAGNOSIS_ONLY")
        self.assertFalse(diagnostic["qualification_evidence"])
        self.assertFalse(diagnostic["promotion_evidence"])
        self.assertFalse(diagnostic["receipt_present"])
        self.assertFalse(diagnostic["external_upload_performed"])
        inventory = diagnostic["detached_signature_inventory"]
        self.assertEqual(inventory["signature_count"], 19)
        self.assertEqual(inventory["sha1_count"], 1)
        self.assertEqual(inventory["sha1_source_ids"], [self.module.GCC_SOURCE_ID])
        self.assertTrue(inventory["all_non_gcc_sha1_absent"])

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

    def test_v25_changes_only_the_gcc_authentication_mode_and_bound_ids(self):
        predecessor_plan = self.predecessor["acquisition_plan"]
        current_plan = self.recipe["acquisition_plan"]
        self.assertEqual(current_plan["derivation_rules"], predecessor_plan["derivation_rules"])
        self.assertEqual(self.recipe["command_rows"], self.predecessor["command_rows"])
        self.assertEqual(self.recipe["test_rows"], self.predecessor["test_rows"])
        self.assertEqual(self.recipe["lane_rows"], self.predecessor["lane_rows"])
        predecessor_rows = {row["source_id"]: row for row in predecessor_plan["literal_rows"]}
        current_rows = {row["source_id"]: row for row in current_plan["literal_rows"]}
        self.assertEqual(set(current_rows), set(predecessor_rows))
        changed = []
        for source_id, current in current_rows.items():
            predecessor = predecessor_rows[source_id]
            if current == predecessor:
                continue
            changed.append(source_id)
            self.assertEqual(source_id, self.module.GCC_SOURCE_ID)
            normalized = copy.deepcopy(current)
            normalized["row_id"] = predecessor["row_id"]
            normalized["authentication_mode"] = predecessor["authentication_mode"]
            self.assertEqual(normalized, predecessor)
            self.assertEqual(current["authentication_mode"], self.module.GCC_MODE)
            self.assertEqual(current["authentication_objects"], predecessor["authentication_objects"])
        self.assertEqual(changed, [self.module.GCC_SOURCE_ID])

    def test_only_capture_consumers_move_to_v11_recipe_role(self):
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
        self.assertEqual(recipe_roles[2], {"native-bootstrap-recipe.v11"})
        self.assertEqual(recipe_roles[11], {"native-bootstrap-recipe.v2"})
        self.assertEqual(recipe_roles[14], {"native-bootstrap-recipe.v11"})

    def test_active_identities_and_destination_set_are_exact(self):
        self.assertEqual(self.recipe["decision_id"], self.module.DECISION)
        self.assertEqual(
            self.recipe["recipe_id"],
            "06ecd9ed439e351cba31d7a2eb52a8360e53918c749ed37f979660bc6a9285ba",
        )
        self.assertEqual(
            self.registry["registry_id"],
            "8503db739af3ac6c603d572c5f78f20b497c1beb5f8620184d372c2e8de5e578",
        )
        self.assertEqual(
            self.registry["rows"][2]["row_id"],
            "7afeaf233f0b806a917373691beee9d2323d0479ecf144080a1114e1d1aa6072",
        )
        self.assertEqual(
            self.registry["rows"][14]["row_id"],
            "3e1f7268b3f7da17517672e0b6d24416d7fc0837c97397816617c92513b88916",
        )
        self.assertEqual(
            self.module.destination_set(self.recipe),
            "9ac02ad768b8129639a997feeafe2afefcf1bcfec3640683078880801c0c06da",
        )

    def test_producer_keeps_sha1_generic_rejection_and_exact_exception(self):
        source = (ROOT / "tools/cmd/capture-native-bootstrap-sources/main.go").read_text()
        regression = (
            ROOT / "tools/cmd/capture-native-bootstrap-sources/main_test.go"
        ).read_text()
        self.assertIn("parsedSignature.hashAlgorithm == 2 && !policy.allowSHA1", source)
        self.assertIn("allowLegacyGCCSHA1Signature", source)
        self.assertIn("OPENPGP_DETACHED_EXACT_SHA1_LEGACY_V1", source)
        self.assertIn("TestVerifyDetachedOpenPGPReaderRejectsSHA1UnlessExplicit", regression)
        self.assertIn("TestLegacyGCCSHA1PolicyIsExact", regression)


if __name__ == "__main__":
    unittest.main()
