#!/usr/bin/env python3
"""Product Orchestration V127 exact GCC legacy-signature repair checks."""

from __future__ import annotations

import copy
import hashlib
import importlib.util
import json
from pathlib import Path
import sys
import unittest


ROOT = Path(__file__).resolve().parents[3]
MODULE = ROOT / "scripts/release/v1_0/product_orchestration_v127.py"
V126_MANIFEST = ROOT / "docs/contracts/release/v1-authority-manifest.v126.json"
_MODULE = None
_GENERATION = None


def load_module():
    global _MODULE
    if _MODULE is None:
        spec = importlib.util.spec_from_file_location("product_orchestration_v127", MODULE)
        if spec is None or spec.loader is None:
            raise AssertionError("V127 renderer is absent")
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


class ProductOrchestrationV127Test(unittest.TestCase):
    def test_predecessor_and_frozen_sets_are_exact(self):
        module = load_module()
        self.assertEqual(
            hashlib.sha256(V126_MANIFEST.read_bytes()).hexdigest(),
            module.V126_POINTER_SHA256,
        )
        module.validate_v126_snapshot(ROOT)
        module.validate_authority_successor(ROOT)
        self.assertEqual(module._path_set_digest(), module.SOURCE_PATH_SET_SHA256)
        self.assertEqual(module._repair_rows_digest(), module.REPAIR_ROWS_SHA256)
        self.assertEqual(len(module.REPAIR_ROWS), 8)
        self.assertEqual(len(module.CONSUMED_ATTEMPT_IDS), 9)

    def test_capture_commands_use_v25_fd_launcher(self):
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
            self.assertTrue(all("native-toolchain-v24" not in item for item in argv))
            self.assertTrue(any("native-toolchain-v25" in item for item in argv))

    def test_capability_requires_exact_v25_no_proxy_independent_sites(self):
        module = load_module()
        generation = load_generation()
        capability = next(
            row for row in generation["capabilities"]["capabilities"]
            if row["capability_id"] == module.CAPABILITY_ID
        )
        self.assertEqual(capability["kind"], "two-site-fd-only-literal-source-capture")
        self.assertIn("no proxy", capability["dispatch_requirement"])
        self.assertIn("exact GCC 16.1 legacy-signature tuple", capability["dispatch_requirement"])
        self.assertIn("independence_domain", capability["receipt_binding"])
        self.assertIn("fixture-receipt", capability["invalidation"])
        self.assertIn("descriptor-access-drift", capability["invalidation"])
        self.assertIn("fresh receipt", capability["freshness"])
        self.assertIn("recipe V11", capability["profile_input"])

    def test_invalidation_waits_at_v1_000a_evidence(self):
        module = load_module()
        generation = load_generation()
        invalidation = generation["invalidation"]["authority_successor_invalidation"]
        self.assertEqual(invalidation["source_phase_id"], "V1-000A#evidence")
        self.assertEqual(invalidation["failed_attempt_receipt_state"], "ALL_NINE_CONSUMED")
        self.assertEqual(invalidation["mismatched_command_ids"], [])
        self.assertEqual(
            invalidation["producer_change"],
            "EXACT_GCC_LEGACY_SHA1_TUPLE_EXCEPTION_WITH_GENERIC_SHA1_FORBIDDEN",
        )
        self.assertEqual(
            invalidation["latest_failed_capture_attempt_id"],
            "0c2680c07c97cce76c7fdef0d460562eb3185c225a2564ebb7c2e52202d097ba",
        )
        self.assertEqual(invalidation["failed_attempt_ids"], module.CONSUMED_ATTEMPT_IDS)
        self.assertEqual(
            invalidation["waiting_external_capability_ids"],
            [module.CAPABILITY_ID],
        )
        report = module.readiness_report(ROOT, generation)
        self.assertEqual(report["ready_phase_count"], 0)
        self.assertFalse(report["external_publication_authorized"])

    def test_command_and_generic_sha1_mutations_fail_closed(self):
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
            "generic OpenPGP SHA-1 forbidden",
            "generic OpenPGP SHA-1 permitted",
        )
        with self.assertRaises(module.ValidationFailure):
            module.validate_generation(ROOT, capability_mutation)

    def test_manifest_is_v127_and_predecessor_bound(self):
        module = load_module()
        outputs = module._render_outputs(ROOT)
        manifest = json.loads(outputs[module.ACTIVE_POINTER])
        self.assertEqual(manifest["manifest_version"], 127)
        self.assertEqual(manifest["predecessor"]["path"], module.V126_POINTER)
        self.assertEqual(manifest["predecessor"]["sha256"], module.V126_POINTER_SHA256)
        source_paths = {row["path"] for row in manifest["source_rows"]}
        self.assertIn(module.V126_FAILURE_PATH, source_paths)
        self.assertIn(module.GCC_DIAGNOSTIC_PATH, source_paths)
        self.assertIn(
            "scripts/release/v1_0/native_toolchain_v25_source_capture.py",
            source_paths,
        )
        self.assertEqual(
            manifest["native_authority"],
            {
                "decision_id": "TD-010F-A8-PRODUCT-CAPSULE-V25",
                "integration_state": "ACTIVE_EXACT_GCC_LEGACY_SIGNATURE_REPAIR",
                "path": module.NATIVE_AUTHORITY_PATH,
                "sha256": module.NATIVE_AUTHORITY_SHA256,
            },
        )

    def test_recipe_and_diagnostic_bind_exact_gcc_tuple(self):
        module = load_module()
        recipe = json.loads((ROOT / module.RECIPE_PATH).read_bytes())
        gcc = next(
            row for row in recipe["acquisition_plan"]["literal_rows"]
            if row["source_id"] == module.GCC_SOURCE_ID
        )
        signature = next(
            item for item in gcc["authentication_objects"]
            if item["object_id"] == "SIG-GCC-16_1"
        )
        self.assertEqual(gcc["authentication_mode"], module.GCC_AUTHENTICATION_MODE)
        self.assertEqual(gcc["expected_size"], module.GCC_ARCHIVE_BYTES)
        self.assertEqual(gcc["sha256"], module.GCC_ARCHIVE_SHA256)
        self.assertEqual(signature["bytes"], module.GCC_SIGNATURE_BYTES)
        self.assertEqual(signature["sha256"], module.GCC_SIGNATURE_SHA256)
        self.assertEqual(
            signature["signer_fingerprint"],
            module.GCC_SIGNER_FINGERPRINT,
        )
        diagnostic = json.loads((ROOT / module.GCC_DIAGNOSTIC_PATH).read_bytes())
        self.assertEqual(diagnostic["purpose"], "REPAIR_DIAGNOSIS_ONLY")
        self.assertFalse(diagnostic["qualification_evidence"])
        self.assertFalse(diagnostic["promotion_evidence"])
        self.assertFalse(diagnostic["receipt_present"])
        self.assertEqual(diagnostic["detached_signature_inventory"]["sha1_count"], 1)
        self.assertEqual(
            diagnostic["detached_signature_inventory"]["sha1_source_ids"],
            [module.GCC_SOURCE_ID],
        )

    def test_producer_keeps_generic_rejection_and_exact_exception(self):
        source = (ROOT / "tools/cmd/capture-native-bootstrap-sources/main.go").read_text()
        regression = (
            ROOT / "tools/cmd/capture-native-bootstrap-sources/main_test.go"
        ).read_text()
        self.assertIn("parsedSignature.hashAlgorithm == 2 && !policy.allowSHA1", source)
        self.assertIn("allowLegacyGCCSHA1Signature", source)
        self.assertIn("OPENPGP_DETACHED_EXACT_SHA1_LEGACY_V1", source)
        self.assertIn(
            "TestVerifyDetachedOpenPGPReaderRejectsSHA1UnlessExplicit",
            regression,
        )
        self.assertIn("TestLegacyGCCSHA1PolicyIsExact", regression)


if __name__ == "__main__":
    unittest.main()
