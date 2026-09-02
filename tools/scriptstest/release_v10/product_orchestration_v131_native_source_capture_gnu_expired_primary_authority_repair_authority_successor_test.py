#!/usr/bin/env python3
"""Product Orchestration V131 exact GNU expired-primary repair checks."""

from __future__ import annotations

import copy
import hashlib
import importlib.util
import json
from pathlib import Path
import sys
import unittest


ROOT = Path(__file__).resolve().parents[3]
MODULE = ROOT / "scripts/release/v1_0/product_orchestration_v131.py"
V130_MANIFEST = ROOT / "docs/contracts/release/v1-authority-manifest.v130.json"
_MODULE = None
_GENERATION = None


def load_module():
    global _MODULE
    if _MODULE is None:
        spec = importlib.util.spec_from_file_location("product_orchestration_v131", MODULE)
        if spec is None or spec.loader is None:
            raise AssertionError("V131 renderer is absent")
        module = importlib.util.module_from_spec(spec)
        sys.modules[spec.name] = module
        spec.loader.exec_module(module)
        _MODULE = module
    return _MODULE


def load_generation():
    global _GENERATION
    if _GENERATION is None:
        _GENERATION = load_module()._build_generation(ROOT)
    return copy.deepcopy(_GENERATION)


class ProductOrchestrationV131Test(unittest.TestCase):
    def test_predecessor_and_frozen_sets_are_exact(self):
        module = load_module()
        self.assertEqual(
            hashlib.sha256(V130_MANIFEST.read_bytes()).hexdigest(),
            module.V130_POINTER_SHA256,
        )
        module.validate_v130_snapshot(ROOT)
        module.validate_authority_successor(ROOT)
        self.assertEqual(module._path_set_digest(), module.SOURCE_PATH_SET_SHA256)
        self.assertEqual(module._repair_rows_digest(), module.REPAIR_ROWS_SHA256)
        self.assertEqual(len(module.REPAIR_ROWS), 10)
        self.assertEqual(len(module.CONSUMED_ATTEMPT_IDS), 13)

    def test_capture_commands_use_v29_fd_launcher(self):
        module = load_module()
        generation = load_generation()
        task = next(
            row for row in generation["task_io"]["tasks"]
            if row["task_id"] == module.TASK_ID
        )
        commands = {row["id"]: row for row in task["commands"]}
        self.assertEqual(commands["V1-000A.tdd.1"]["argv"], module.TDD_1)
        self.assertEqual(commands["V1-000A.tdd.2"]["argv"], module.TDD_2)
        self.assertEqual(commands["V1-000A.tdd.3"]["argv"], module.TDD_3)
        for command_id in ("V1-000A.tdd.1", "V1-000A.tdd.2", "V1-000A.tdd.3"):
            argv = commands[command_id]["argv"]
            self.assertNotIn("--mode", argv)
            self.assertNotIn("--source-lock", argv)
            self.assertTrue(all("native-toolchain-v28" not in item for item in argv))
            self.assertTrue(any("native-toolchain-v29" in item for item in argv))

    def test_capability_requires_exact_v29_authority_and_independent_sites(self):
        module = load_module()
        generation = load_generation()
        capability = next(
            row for row in generation["capabilities"]["capabilities"]
            if row["capability_id"] == module.CAPABILITY_ID
        )
        self.assertEqual(capability["kind"], "two-site-fd-only-literal-source-capture")
        self.assertIn("no proxy", capability["dispatch_requirement"])
        self.assertIn("exact required-fingerprint OpenPGP entity selection", capability["dispatch_requirement"])
        self.assertIn("primary signing capability required for direct primary signatures", capability["dispatch_requirement"])
        self.assertIn("exact GMP, MPC and preserved Binutils tuples", capability["dispatch_requirement"])
        self.assertIn("no new subkey-expiry exception", capability["dispatch_requirement"])
        self.assertIn("exact GCC 16.1 legacy-signature tuple", capability["dispatch_requirement"])
        self.assertIn("independence_domain", capability["receipt_binding"])
        self.assertIn("fixture-receipt", capability["invalidation"])
        self.assertIn("descriptor-access-drift", capability["invalidation"])
        self.assertIn("fresh receipt", capability["freshness"])
        self.assertIn("recipe V15", capability["profile_input"])

    def test_invalidation_waits_at_v1_000a_evidence(self):
        module = load_module()
        generation = load_generation()
        invalidation = generation["invalidation"]["authority_successor_invalidation"]
        self.assertEqual(invalidation["source_phase_id"], "V1-000A#evidence")
        self.assertEqual(invalidation["failed_attempt_receipt_state"], "ALL_THIRTEEN_CONSUMED")
        self.assertEqual(invalidation["mismatched_command_ids"], [])
        self.assertEqual(
            invalidation["producer_change"],
            "EXACT_GMP_AND_MPC_POST_EXPIRY_PRIMARY_TUPLES_WITH_GENERIC_EXPIRY_FORBIDDEN",
        )
        self.assertEqual(
            invalidation["latest_failed_capture_attempt_id"],
            "3362080509523f57c62e42acf785ab8f96513e2aad00c0404308c451cef8e252",
        )
        self.assertEqual(invalidation["failed_attempt_ids"], module.CONSUMED_ATTEMPT_IDS)
        self.assertEqual(
            invalidation["waiting_external_capability_ids"],
            [module.CAPABILITY_ID],
        )
        report = module.readiness_report(ROOT, generation)
        self.assertEqual(report["ready_phase_count"], 0)
        self.assertFalse(report["external_publication_authorized"])

    def test_command_and_authority_scope_mutations_fail_closed(self):
        module = load_module()
        command_mutation = load_generation()
        task = next(
            row for row in command_mutation["task_io"]["tasks"]
            if row["task_id"] == module.TASK_ID
        )
        next(
            row for row in task["commands"] if row["id"] == "V1-000A.tdd.1"
        )["argv"].append("--retry")
        with self.assertRaises(module.ValidationFailure):
            module.validate_generation(ROOT, command_mutation)
        capability_mutation = load_generation()
        capability = next(
            row for row in capability_mutation["capabilities"]["capabilities"]
            if row["capability_id"] == module.CAPABILITY_ID
        )
        capability["dispatch_requirement"] = capability["dispatch_requirement"].replace(
            "exact required-fingerprint OpenPGP entity selection",
            "whole keyring validation",
        )
        with self.assertRaises(module.ValidationFailure):
            module.validate_generation(ROOT, capability_mutation)

    def test_manifest_is_v131_and_predecessor_bound(self):
        module = load_module()
        outputs = module._render_outputs(ROOT)
        manifest = json.loads(outputs[module.ACTIVE_POINTER])
        self.assertEqual(manifest["manifest_version"], 131)
        self.assertEqual(manifest["predecessor"]["path"], module.V130_POINTER)
        self.assertEqual(manifest["predecessor"]["sha256"], module.V130_POINTER_SHA256)
        source_paths = {row["path"] for row in manifest["source_rows"]}
        self.assertIn(module.V130_FAILURE_PATH, source_paths)
        self.assertIn(module.EXPIRED_PRIMARY_DIAGNOSTIC_PATH, source_paths)
        self.assertIn(
            "scripts/release/v1_0/native_toolchain_v29_source_capture.py",
            source_paths,
        )
        self.assertEqual(
            manifest["native_authority"],
            {
                "decision_id": "TD-010F-A8-PRODUCT-CAPSULE-V29",
                "integration_state": "ACTIVE_GNU_EXPIRED_PRIMARY_AUTHORITY_REPAIR",
                "path": module.NATIVE_AUTHORITY_PATH,
                "sha256": module.NATIVE_AUTHORITY_SHA256,
            },
        )

    def test_recipe_and_diagnostic_bind_exact_gnu_expired_primary_repair(self):
        module = load_module()
        recipe = json.loads((ROOT / module.RECIPE_PATH).read_bytes())
        self.assertEqual(recipe["decision_id"], "TD-010F-A8-PRODUCT-CAPSULE-V29")
        self.assertEqual(recipe["recipe_id"], module.RECIPE_ID)
        diagnostic = json.loads((ROOT / module.EXPIRED_PRIMARY_DIAGNOSTIC_PATH).read_bytes())
        self.assertEqual(diagnostic["purpose"], "REPAIR_DIAGNOSIS_ONLY")
        self.assertFalse(diagnostic["qualification_evidence"])
        self.assertFalse(diagnostic["promotion_evidence"])
        self.assertFalse(diagnostic["receipt_present"])
        rows = {row["source_id"]: row for row in diagnostic["offline_authority_scan"]["rows"]}
        self.assertEqual(rows[module.GMP_SOURCE_ID]["primary_fingerprint"], module.GMP_PRIMARY_FINGERPRINT)
        self.assertEqual(rows[module.MPC_SOURCE_ID]["primary_fingerprint"], module.MPC_PRIMARY_FINGERPRINT)
        self.assertEqual(diagnostic["root_cause"]["next_blocker_if_only_gmp_is_repaired"], module.MPC_SOURCE_ID)
        self.assertEqual(diagnostic["selected_successor"]["generic_post_expiry_policy"], "FORBIDDEN")

    def test_producer_binds_exact_gnu_expired_primary_policy(self):
        module = load_module()
        source = (ROOT / "tools/cmd/capture-native-bootstrap-sources/main.go").read_text()
        regression = (
            ROOT / "tools/cmd/capture-native-bootstrap-sources/main_test.go"
        ).read_text()
        self.assertIn("selectOpenPGPAuthorityEntity", source)
        self.assertIn("openpgppacket.NewOpaqueReader", source)
        self.assertIn("resolveOpenPGPAuthoritySigningFingerprint", source)
        self.assertIn("allowExactBinutilsPostExpirySubkey", source)
        self.assertIn("allowExactGNULegacyPostExpiryPrimary", source)
        self.assertIn(module.GNU_EXPIRED_PRIMARY_AUTHENTICATION_MODE, source)
        self.assertIn("allowSigningSubkeyExpiry", source)
        self.assertIn("policy.allowPrimaryKeyExpiry, true", source)
        self.assertIn("policy.allowPrimaryKeyExpiry, false", source)
        self.assertIn("parsedSignature.hashAlgorithm == 2 && !policy.allowSHA1", source)
        self.assertIn("allowLegacyGCCSHA1Signature", source)
        self.assertIn("OPENPGP_DETACHED_EXACT_SHA1_LEGACY_V1", source)
        self.assertIn(
            "TestVerifyDetachedOpenPGPIgnoresUnrelatedMalformedSubkeyBinding",
            regression,
        )
        self.assertIn("TestVerifyDetachedOpenPGPReaderRejectsSHA1UnlessExplicit", regression)
        self.assertIn("TestLegacyGCCSHA1PolicyIsExact", regression)
        self.assertIn("TestVerifyDetachedOpenPGPPrimaryAuthorityAcceptsBoundSigningSubkey", regression)
        self.assertIn("TestVerifyDetachedOpenPGPCertifyOnlyPrimaryAcceptsBoundSigningSubkey", regression)
        self.assertIn("TestVerifyDetachedOpenPGPPostExpirySubkeyRequiresExplicitPolicy", regression)
        self.assertIn("TestBinutilsPostExpirySubkeyPolicyIsExact", regression)
        self.assertIn("TestGNULegacyPostExpiryPrimaryPolicyIsExact", regression)


if __name__ == "__main__":
    unittest.main()
