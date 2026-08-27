#!/usr/bin/env python3
"""Product Orchestration V128 exact OpenPGP authority-scope repair checks."""

from __future__ import annotations

import copy
import hashlib
import importlib.util
import json
from pathlib import Path
import sys
import unittest


ROOT = Path(__file__).resolve().parents[3]
MODULE = ROOT / "scripts/release/v1_0/product_orchestration_v128.py"
V127_MANIFEST = ROOT / "docs/contracts/release/v1-authority-manifest.v127.json"
_MODULE = None
_GENERATION = None


def load_module():
    global _MODULE
    if _MODULE is None:
        spec = importlib.util.spec_from_file_location("product_orchestration_v128", MODULE)
        if spec is None or spec.loader is None:
            raise AssertionError("V128 renderer is absent")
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


class ProductOrchestrationV128Test(unittest.TestCase):
    def test_predecessor_and_frozen_sets_are_exact(self):
        module = load_module()
        self.assertEqual(
            hashlib.sha256(V127_MANIFEST.read_bytes()).hexdigest(),
            module.V127_POINTER_SHA256,
        )
        module.validate_v127_snapshot(ROOT)
        module.validate_authority_successor(ROOT)
        self.assertEqual(module._path_set_digest(), module.SOURCE_PATH_SET_SHA256)
        self.assertEqual(module._repair_rows_digest(), module.REPAIR_ROWS_SHA256)
        self.assertEqual(len(module.REPAIR_ROWS), 8)
        self.assertEqual(len(module.CONSUMED_ATTEMPT_IDS), 10)

    def test_capture_commands_use_v26_fd_launcher(self):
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
            self.assertTrue(all("native-toolchain-v25" not in item for item in argv))
            self.assertTrue(any("native-toolchain-v26" in item for item in argv))

    def test_capability_requires_exact_v26_authority_and_independent_sites(self):
        module = load_module()
        generation = load_generation()
        capability = next(
            row for row in generation["capabilities"]["capabilities"]
            if row["capability_id"] == module.CAPABILITY_ID
        )
        self.assertEqual(capability["kind"], "two-site-fd-only-literal-source-capture")
        self.assertIn("no proxy", capability["dispatch_requirement"])
        self.assertIn("exact required-fingerprint OpenPGP entity selection", capability["dispatch_requirement"])
        self.assertIn("exact GCC 16.1 legacy-signature tuple", capability["dispatch_requirement"])
        self.assertIn("independence_domain", capability["receipt_binding"])
        self.assertIn("fixture-receipt", capability["invalidation"])
        self.assertIn("descriptor-access-drift", capability["invalidation"])
        self.assertIn("fresh receipt", capability["freshness"])
        self.assertIn("recipe V12", capability["profile_input"])

    def test_invalidation_waits_at_v1_000a_evidence(self):
        module = load_module()
        generation = load_generation()
        invalidation = generation["invalidation"]["authority_successor_invalidation"]
        self.assertEqual(invalidation["source_phase_id"], "V1-000A#evidence")
        self.assertEqual(invalidation["failed_attempt_receipt_state"], "ALL_TEN_CONSUMED")
        self.assertEqual(invalidation["mismatched_command_ids"], [])
        self.assertEqual(
            invalidation["producer_change"],
            "EXACT_REQUIRED_FINGERPRINT_ENTITY_SELECTION_BEFORE_FULL_SELECTED_ENTITY_VALIDATION",
        )
        self.assertEqual(
            invalidation["latest_failed_capture_attempt_id"],
            "43ba99b487544f05403b24ec271174357a5afae48f171187516e171c56abc88f",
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

    def test_manifest_is_v128_and_predecessor_bound(self):
        module = load_module()
        outputs = module._render_outputs(ROOT)
        manifest = json.loads(outputs[module.ACTIVE_POINTER])
        self.assertEqual(manifest["manifest_version"], 128)
        self.assertEqual(manifest["predecessor"]["path"], module.V127_POINTER)
        self.assertEqual(manifest["predecessor"]["sha256"], module.V127_POINTER_SHA256)
        source_paths = {row["path"] for row in manifest["source_rows"]}
        self.assertIn(module.V127_FAILURE_PATH, source_paths)
        self.assertIn(module.AUTHORITY_DIAGNOSTIC_PATH, source_paths)
        self.assertIn(
            "scripts/release/v1_0/native_toolchain_v26_source_capture.py",
            source_paths,
        )
        self.assertEqual(
            manifest["native_authority"],
            {
                "decision_id": "TD-010F-A8-PRODUCT-CAPSULE-V26",
                "integration_state": "ACTIVE_EXACT_OPENPGP_AUTHORITY_SCOPE_REPAIR",
                "path": module.NATIVE_AUTHORITY_PATH,
                "sha256": module.NATIVE_AUTHORITY_SHA256,
            },
        )

    def test_recipe_and_diagnostic_bind_exact_authority_scope(self):
        module = load_module()
        recipe = json.loads((ROOT / module.RECIPE_PATH).read_bytes())
        self.assertEqual(recipe["decision_id"], "TD-010F-A8-PRODUCT-CAPSULE-V26")
        self.assertEqual(recipe["recipe_id"], module.RECIPE_ID)
        diagnostic = json.loads((ROOT / module.AUTHORITY_DIAGNOSTIC_PATH).read_bytes())
        self.assertEqual(diagnostic["purpose"], "REPAIR_DIAGNOSIS_ONLY")
        self.assertFalse(diagnostic["qualification_evidence"])
        self.assertFalse(diagnostic["promotion_evidence"])
        self.assertFalse(diagnostic["receipt_present"])
        self.assertEqual(
            diagnostic["observed_keyring"]["required_signer_occurrence_count"],
            1,
        )
        self.assertFalse(
            diagnostic["observed_parser_failure"]["first_invalid_binding_is_required_primary"]
        )
        self.assertEqual(
            diagnostic["selected_successor"]["authority_selection"],
            "OPAQUE_PACKET_ENTITY_SELECTION_BY_EXACT_REQUIRED_FINGERPRINT",
        )

    def test_producer_selects_target_entity_and_keeps_exact_sha1_scope(self):
        source = (ROOT / "tools/cmd/capture-native-bootstrap-sources/main.go").read_text()
        regression = (
            ROOT / "tools/cmd/capture-native-bootstrap-sources/main_test.go"
        ).read_text()
        self.assertIn("selectOpenPGPAuthorityEntity", source)
        self.assertIn("openpgppacket.NewOpaqueReader", source)
        self.assertIn("parsedSignature.hashAlgorithm == 2 && !policy.allowSHA1", source)
        self.assertIn("allowLegacyGCCSHA1Signature", source)
        self.assertIn("OPENPGP_DETACHED_EXACT_SHA1_LEGACY_V1", source)
        self.assertIn(
            "TestVerifyDetachedOpenPGPIgnoresUnrelatedMalformedSubkeyBinding",
            regression,
        )
        self.assertIn("TestVerifyDetachedOpenPGPReaderRejectsSHA1UnlessExplicit", regression)
        self.assertIn("TestLegacyGCCSHA1PolicyIsExact", regression)


if __name__ == "__main__":
    unittest.main()
