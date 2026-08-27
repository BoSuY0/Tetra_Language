#!/usr/bin/env python3
"""Native V29 exact GNU post-expiry primary successor checks."""

from __future__ import annotations

import hashlib
import importlib.util
import json
from pathlib import Path
import sys
import unittest


ROOT = Path(__file__).resolve().parents[3]
MODULE = ROOT / "scripts/release/v1_0/native_toolchain_v29_source_capture.py"
V28 = ROOT / "docs/architecture/native_toolchain_capsule_v28.md"
V29 = ROOT / "docs/architecture/native_toolchain_capsule_v29.md"
FAILURE = ROOT / (
    "reports/v1_0/provenance/native-toolchain-v28/failed-attempts/"
    "HOST_I-V130-33620805-failure.json"
)
DIAGNOSTIC = ROOT / (
    "reports/v1_0/provenance/native-toolchain-v28/diagnostics/"
    "gnu-expired-primary-v131.v1.json"
)
V28_SHA256 = "710507f2aa711b40be0f237e79fe2c4fa1750195096192a8a849735ae48ec34f"
FAILURE_SHA256 = "dad292f0a8bced6bfaebbfc25aacb82b85acb06ec09a4ddc0dcb444df2a1b2de"
DIAGNOSTIC_SHA256 = "be922d3abd9a212264cea77158da16ab2f7e9ef6791a3e9e62dccd5c8b18c499"
EXACT_MODE = "OPENPGP_DETACHED_EXACT_POST_EXPIRY_PRIMARY_V1"


def load_module():
    script_dir = str(MODULE.parent)
    if script_dir not in sys.path:
        sys.path.insert(0, script_dir)
    spec = importlib.util.spec_from_file_location(
        "native_toolchain_v29_source_capture", MODULE
    )
    if spec is None or spec.loader is None:
        raise AssertionError("Native V29 source-capture renderer is unavailable")
    module = importlib.util.module_from_spec(spec)
    sys.modules[spec.name] = module
    spec.loader.exec_module(module)
    return module


class NativeToolchainV29GNUExpiredPrimarySuccessorTest(unittest.TestCase):
    @classmethod
    def setUpClass(cls):
        cls.module = load_module()
        cls.outputs = cls.module.render(ROOT)
        cls.recipe = json.loads(cls.outputs[cls.module.RECIPE])
        cls.registry = json.loads(cls.outputs[cls.module.REGISTRY])
        cls.predecessor = json.loads((ROOT / cls.module.PREDECESSOR_RECIPE).read_bytes())

    def test_predecessor_failure_diagnostic_and_authority_are_frozen(self):
        self.assertEqual(hashlib.sha256(V28.read_bytes()).hexdigest(), V28_SHA256)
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
        authority = V29.read_text(encoding="utf-8")
        self.assertIn("Decision ID: `TD-010F-A8-PRODUCT-CAPSULE-V29`", authority)
        self.assertIn(f"Parent SHA-256: `{V28_SHA256}`", authority)
        self.assertIn(f"`{FAILURE_SHA256}`", authority)
        self.assertIn(f"`{DIAGNOSTIC_SHA256}`", authority)

    def test_v130_failure_is_consumed_and_not_retried(self):
        failure = json.loads(FAILURE.read_bytes())
        self.assertEqual(failure["failure_class"], "SOURCE_SIGNATURE_INVALID")
        self.assertEqual(
            failure["failure_message"],
            "OpenPGP primary key certification invalid at signing time",
        )
        self.assertTrue(failure["network_capture_started"])
        self.assertTrue(failure["receipt_consumed"])
        self.assertFalse(failure["retry_performed"])
        self.assertEqual(failure["http_response_set_bytes"], 0)
        self.assertEqual(failure["cas_regular_file_count"], 0)
        self.assertFalse(failure["external_upload_performed"])

    def test_receipt_free_diagnostic_identifies_both_exact_blockers(self):
        diagnostic = json.loads(DIAGNOSTIC.read_bytes())
        self.assertEqual(diagnostic["purpose"], "REPAIR_DIAGNOSIS_ONLY")
        self.assertFalse(diagnostic["qualification_evidence"])
        self.assertFalse(diagnostic["promotion_evidence"])
        self.assertFalse(diagnostic["receipt_present"])
        self.assertFalse(diagnostic["external_upload_performed"])
        rows = {row["source_id"]: row for row in diagnostic["offline_authority_scan"]["rows"]}
        self.assertEqual(rows["SL-GCC-16_1"]["authority_result"], "PASS")
        self.assertEqual(rows["SL-BINUTILS-2_46_1"]["authority_result"], "PASS")
        self.assertEqual(rows["SL-MPFR-4_2_2"]["authority_result"], "PASS")
        for source_id in ("SL-GMP-6_3", "SL-MPC-1_3_1"):
            self.assertEqual(
                rows[source_id]["authority_result"],
                "PRIMARY_EXPIRED_AT_SIGNATURE_TIME",
            )
        self.assertEqual(
            diagnostic["root_cause"]["next_blocker_if_only_gmp_is_repaired"],
            "SL-MPC-1_3_1",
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

    def test_only_gmp_and_mpc_literal_rows_change(self):
        predecessor_rows = {
            row["source_id"]: row
            for row in self.predecessor["acquisition_plan"]["literal_rows"]
        }
        current_rows = {
            row["source_id"]: row
            for row in self.recipe["acquisition_plan"]["literal_rows"]
        }
        self.assertEqual(set(current_rows), set(predecessor_rows))
        changed = {
            source_id
            for source_id in current_rows
            if current_rows[source_id] != predecessor_rows[source_id]
        }
        self.assertEqual(changed, {"SL-GMP-6_3", "SL-MPC-1_3_1"})
        for source_id in changed:
            before = dict(predecessor_rows[source_id])
            after = dict(current_rows[source_id])
            before.pop("row_id")
            after.pop("row_id")
            self.assertEqual(before.pop("authentication_mode"), "OPENPGP_DETACHED_V1")
            self.assertEqual(after.pop("authentication_mode"), EXACT_MODE)
            self.assertEqual(after, before)

    def test_v29_preserves_derivation_and_executable_topology(self):
        predecessor_plan = self.predecessor["acquisition_plan"]
        current_plan = self.recipe["acquisition_plan"]
        self.assertEqual(current_plan["derivation_rules"], predecessor_plan["derivation_rules"])
        self.assertEqual(self.recipe["command_rows"], self.predecessor["command_rows"])
        self.assertEqual(self.recipe["test_rows"], self.predecessor["test_rows"])
        self.assertEqual(self.recipe["lane_rows"], self.predecessor["lane_rows"])

    def test_only_capture_consumers_move_to_v15_recipe_role(self):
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
        self.assertEqual(recipe_roles[2], {"native-bootstrap-recipe.v15"})
        self.assertEqual(recipe_roles[11], {"native-bootstrap-recipe.v2"})
        self.assertEqual(recipe_roles[14], {"native-bootstrap-recipe.v15"})

    def test_active_identities_and_destination_set_are_exact(self):
        self.assertEqual(self.recipe["decision_id"], self.module.DECISION)
        self.assertEqual(
            self.recipe["recipe_id"],
            "a8fe995d87ed31612a5994482b85a68ca3c4f73595b152bdf8d1aef3336b0bc5",
        )
        self.assertEqual(
            self.registry["registry_id"],
            "f7971cbcf320fdb428fd26226fa3bcb26c2c756d48129c76192988028f3459fd",
        )
        self.assertEqual(
            self.registry["rows"][2]["row_id"],
            "4e1610033cf8c8589f43e3cbc6fcaf51488048ee13cfca1416850960f1c9a5ef",
        )
        self.assertEqual(
            self.registry["rows"][14]["row_id"],
            "08ff0fe59d769055757c2bf3d412c5924ef3a8a825f18b6424bc84c352a6e037",
        )
        self.assertEqual(
            self.module.destination_set(self.recipe),
            "38cd61657eec53f5c5edfcc49e166702ec65251aa577e7893fa7c629118ae4ce",
        )

    def test_producer_policy_is_exact_and_generic_expiry_stays_forbidden(self):
        source = (ROOT / "tools/cmd/capture-native-bootstrap-sources/main.go").read_text()
        regression = (
            ROOT / "tools/cmd/capture-native-bootstrap-sources/main_test.go"
        ).read_text()
        runner = (
            ROOT / "tools/cmd/run-native-bootstrap-source-capture/main.go"
        ).read_text()
        self.assertIn("allowExactGNULegacyPostExpiryPrimary", source)
        self.assertIn(EXACT_MODE, source)
        self.assertIn("TestGNULegacyPostExpiryPrimaryPolicyIsExact", regression)
        self.assertIn("allowSigningSubkeyExpiry: allowBinutilsPostExpiry", source)
        self.assertIn("OpenPGP primary key certification invalid at signing time", source)
        self.assertIn("native-bootstrap-recipe.v15.json", runner)
        self.assertIn("native-toolchain-v29/source-intel", runner)
        self.assertIn("native-toolchain-v29/source-amd", runner)


if __name__ == "__main__":
    unittest.main()
