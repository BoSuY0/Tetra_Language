#!/usr/bin/env python3
"""Product Orchestration V124 complete glibc mirror repair checks."""

from __future__ import annotations

import copy
import hashlib
import importlib.util
import json
from pathlib import Path
import sys
import unittest

ROOT = Path(__file__).resolve().parents[3]
MODULE = ROOT / "scripts/release/v1_0/product_orchestration_v124.py"
V123_MANIFEST = ROOT / "docs/contracts/release/v1-authority-manifest.v123.json"
_MODULE = None
_GENERATION = None


def load_module():
    global _MODULE
    if _MODULE is None:
        spec = importlib.util.spec_from_file_location("product_orchestration_v124", MODULE)
        if spec is None or spec.loader is None:
            raise AssertionError("V124 renderer is absent")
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


class ProductOrchestrationV124Test(unittest.TestCase):
    def test_predecessor_and_frozen_sets_are_exact(self):
        module = load_module()
        self.assertEqual(
            hashlib.sha256(V123_MANIFEST.read_bytes()).hexdigest(),
            module.V123_POINTER_SHA256,
        )
        module.validate_v123_snapshot(ROOT)
        module.validate_authority_successor(ROOT)
        self.assertEqual(module._path_set_digest(), module.SOURCE_PATH_SET_SHA256)
        self.assertEqual(module._repair_rows_digest(), module.REPAIR_ROWS_SHA256)
        self.assertEqual(len(module.REPAIR_ROWS), 8)

    def test_capture_commands_use_v22_fd_launcher(self):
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
            self.assertNotIn("--mode", commands[command_id]["argv"])
            self.assertNotIn("--source-lock", commands[command_id]["argv"])
            self.assertTrue(
                all("native-toolchain-v21" not in argument for argument in commands[command_id]["argv"])
            )
            self.assertTrue(
                any("native-toolchain-v22" in argument for argument in commands[command_id]["argv"])
            )

    def test_capability_requires_real_no_proxy_independent_sites(self):
        module = load_module()
        generation = load_generation()
        capability = next(
            row for row in generation["capabilities"]["capabilities"]
            if row["capability_id"] == module.CAPABILITY_ID
        )
        self.assertEqual(capability["kind"], "two-site-fd-only-literal-source-capture")
        self.assertIn("no proxy", capability["dispatch_requirement"])
        self.assertIn("independence_domain", capability["receipt_binding"])
        self.assertIn("fixture-receipt", capability["invalidation"])
        self.assertIn("descriptor-access-drift", capability["invalidation"])
        self.assertIn("fresh receipt", capability["freshness"])
        self.assertIn("recipe V8", capability["profile_input"])
        self.assertIn("complete glibc mirror", capability["profile_input"])

    def test_invalidation_waits_at_v1_000a_evidence(self):
        module = load_module()
        generation = load_generation()
        invalidation = generation["invalidation"]["authority_successor_invalidation"]
        self.assertEqual(invalidation["source_phase_id"], "V1-000A#evidence")
        self.assertEqual(
            invalidation["observed_failure_codes"],
            ["SEALED_INPUT_ACCESS_INVALID", "SOURCE_SIGNATURE_INVALID", "SOURCE_ARTIFACT_DIGEST_MISMATCH"],
        )
        self.assertTrue(invalidation["latest_failed_attempt_network_started"])
        self.assertEqual(invalidation["latest_failed_attempt_response_set_state"], "EMPTY")
        self.assertEqual(invalidation["latest_failed_attempt_cas_state"], "EMPTY")
        self.assertEqual(invalidation["failed_attempt_receipt_state"], "ALL_SIX_CONSUMED")
        self.assertEqual(invalidation["mismatched_command_ids"], [])
        self.assertEqual(
            invalidation["producer_change"],
            "GLIBC_SMART_HTTP_TRANSPORT_TO_COMPLETE_GITLAB_MIRROR",
        )
        self.assertEqual(
            invalidation["latest_failed_capture_attempt_id"],
            "3cc995ffc9f90e0473b2d1c492a0d90dd3c9c1fe8e33a52d9da8b19d56287d42",
        )
        self.assertEqual(invalidation["failed_attempt_ids"], module.CONSUMED_ATTEMPT_IDS)
        self.assertEqual(invalidation["waiting_external_capability_ids"], [module.CAPABILITY_ID])
        report = module.readiness_report(ROOT, generation)
        self.assertEqual(report["ready_phase_count"], 0)
        self.assertEqual(report["waiting_external_capability_ids"], [module.CAPABILITY_ID])
        self.assertFalse(report["external_publication_authorized"])

    def test_command_and_proxy_mutations_fail_closed(self):
        module = load_module()
        command_mutation = load_generation()
        task = next(
            row for row in command_mutation["task_io"]["tasks"]
            if row["task_id"] == module.TASK_ID
        )
        next(row for row in task["commands"] if row["id"] == "V1-000A.tdd.1")["argv"].append("--retry")
        with self.assertRaises(module.ValidationFailure):
            module.validate_generation(ROOT, command_mutation)
        capability_mutation = load_generation()
        capability = next(
            row for row in capability_mutation["capabilities"]["capabilities"]
            if row["capability_id"] == module.CAPABILITY_ID
        )
        capability["dispatch_requirement"] = capability["dispatch_requirement"].replace("no proxy", "proxy-only")
        with self.assertRaises(module.ValidationFailure):
            module.validate_generation(ROOT, capability_mutation)

    def test_manifest_is_v124_and_predecessor_bound(self):
        module = load_module()
        outputs = module._render_outputs(ROOT)
        manifest = json.loads(outputs[module.ACTIVE_POINTER])
        self.assertEqual(manifest["manifest_version"], 124)
        self.assertEqual(manifest["predecessor"]["path"], module.V123_POINTER)
        self.assertEqual(manifest["predecessor"]["sha256"], module.V123_POINTER_SHA256)
        source_paths = {row["path"] for row in manifest["source_rows"]}
        self.assertIn(module.RUNNER_PATH, source_paths)
        self.assertIn(module.V123_FAILURE_PATH, source_paths)
        self.assertIn(module.GLIBC_DIAGNOSTIC_PATH, source_paths)
        self.assertIn("scripts/release/v1_0/native_toolchain_v22_source_capture.py", source_paths)
        self.assertEqual(
            manifest["native_authority"],
            {
                "decision_id": "TD-010F-A8-PRODUCT-CAPSULE-V22",
                "integration_state": "ACTIVE_COMPLETE_GLIBC_SMART_HTTP_MIRROR_REPAIR",
                "path": module.NATIVE_AUTHORITY_PATH,
                "sha256": module.NATIVE_AUTHORITY_SHA256,
            },
        )

    def test_recipe_and_diagnostic_bind_complete_glibc_mirror(self):
        module = load_module()
        recipe = json.loads((ROOT / module.RECIPE_PATH).read_bytes())
        glibc = next(
            row for row in recipe["acquisition_plan"]["literal_rows"]
            if row["source_id"] == "SL-GLIBC-GIT-1C9988E"
        )
        self.assertEqual(glibc["vcs_repository"], "https://gitlab.com/x86-glibc/glibc.git")
        self.assertEqual(glibc["tag_object"], "5d3654a1b7dccb7959df975ab26868612dbcd24e")
        self.assertEqual(glibc["peeled_commit"], "1c9988e52540c844928c6d93ff45305adc2c24a0")
        self.assertEqual(glibc["tree"], "0fa358553eb3ed41bbebeea5ea153b53b63b75d3")
        self.assertEqual(glibc["expected_size"], 284293120)
        self.assertEqual(glibc["sha256"], "59cbf8ee4222ab5e0f87fe1cc27852cd881e05ac22c535c9c566bca899aa6870")
        diagnostic = json.loads((ROOT / module.GLIBC_DIAGNOSTIC_PATH).read_bytes())
        self.assertEqual(diagnostic["purpose"], "REPAIR_DIAGNOSIS_ONLY")
        self.assertFalse(diagnostic["qualification_evidence"])
        self.assertFalse(diagnostic["promotion_evidence"])


if __name__ == "__main__":
    unittest.main()
