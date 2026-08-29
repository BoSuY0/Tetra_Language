#!/usr/bin/env python3
"""Native V60 bounded derived Debian snapshot redirect checks."""

from __future__ import annotations

import hashlib
import importlib.util
import json
from pathlib import Path
import sys
import unittest


ROOT = Path(__file__).resolve().parents[3]
MODULE = ROOT / "scripts/release/v1_0/native_toolchain_v60_source_capture.py"
V60 = ROOT / "docs/architecture/native_toolchain_capsule_v60.md"
FAILURE = ROOT / "reports/v1_0/provenance/native-toolchain-v59/failed-attempts/HOST_I-V168-eb5902a3-failure.json"
DIAGNOSTIC = ROOT / "reports/v1_0/provenance/native-toolchain-v59/diagnostics/derived-debian-snapshot-redirect-successor-v169.v1.json"
POLICY = "EXACT_SNAPSHOT_FILE_SHA1_BASENAME_V1"


def load_module():
    script_dir = str(MODULE.parent)
    if script_dir not in sys.path:
        sys.path.insert(0, script_dir)
    spec = importlib.util.spec_from_file_location(
        "native_toolchain_v60_source_capture", MODULE
    )
    if spec is None or spec.loader is None:
        raise AssertionError("Native V60 source-capture renderer is unavailable")
    module = importlib.util.module_from_spec(spec)
    sys.modules[spec.name] = module
    spec.loader.exec_module(module)
    return module


class NativeToolchainV60DerivedDebianSnapshotRedirectTest(unittest.TestCase):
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
        identities = json.loads(
            (ROOT / "tools/internal/nativebootstrapcontract/identity-registry.json").read_bytes()
        )
        self.assertEqual(len(identities), 202)
        for relative in (self.module.RECIPE_SCHEMA, self.module.REGISTRY_SCHEMA):
            schema = json.loads(self.outputs[relative])
            self.assertFalse(schema["additionalProperties"])
            self.assertIn(schema["$id"], identities)

    def test_only_debian_rule_gains_the_bounded_redirect_policy(self):
        plan = self.recipe["acquisition_plan"]
        predecessor = self.predecessor_recipe["acquisition_plan"]
        self.assertEqual(plan["literal_rows"], predecessor["literal_rows"])
        changed = {
            row["ordinal"]
            for prior, row in zip(
                predecessor["derivation_rules"], plan["derivation_rules"], strict=True
            )
            if prior != row
        }
        self.assertEqual(changed, {0})
        prior_rule = predecessor["derivation_rules"][0]
        rule = plan["derivation_rules"][0]
        self.assertEqual(rule["parameters"][:-1], prior_rule["parameters"])
        self.assertEqual(
            rule["parameters"][-1], "package_redirect_policy=" + POLICY
        )
        self.assertEqual(rule["parameter_count"], 9)
        self.assertEqual(
            plan["derivation_rules"][1], predecessor["derivation_rules"][1]
        )
        for key in ("command_rows", "test_rows", "lane_rows"):
            self.assertEqual(self.recipe[key], self.predecessor_recipe[key], key)

    def test_only_capture_consumers_move_to_v46_recipe_role(self):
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
            self.assertEqual(roles, {"native-bootstrap-recipe.v46"})

    def test_v168_failure_is_sealed_and_diagnosis_is_canonical(self):
        failure_raw = FAILURE.read_bytes()
        failure = json.loads(failure_raw)
        diagnostic_raw = DIAGNOSTIC.read_bytes()
        diagnostic = json.loads(diagnostic_raw)
        self.assertEqual(
            hashlib.sha256(failure_raw).hexdigest(),
            "038413d430f423e0504b07d064997a3cc58d36e5a7254be2b2fc4767612d9485",
        )
        self.assertIn("HTTP unlisted redirect", failure["failure_message"])
        self.assertEqual(failure["failure_class"], "SOURCE_SIGNATURE_INVALID")
        self.assertTrue(failure["receipt_consumed"])
        self.assertFalse(failure["retry_performed"])
        self.assertFalse(failure["amd_capture_started"])
        self.assertEqual(failure["response_set_bytes"], 0)
        self.assertEqual(
            diagnostic_raw,
            json.dumps(diagnostic, sort_keys=True, separators=(",", ":")).encode()
            + b"\n",
        )
        self.assertFalse(diagnostic["root_cause"]["safe_generic_redirect_following"])
        self.assertEqual(
            diagnostic["selected_successor"]["package_redirect_policy"], POLICY
        )

    def test_active_surfaces_select_v60_and_retain_v59(self):
        producer = (ROOT / "tools/cmd/capture-native-bootstrap-sources/main.go").read_text()
        expansion = (ROOT / "tools/cmd/capture-native-bootstrap-sources/expansion.go").read_text()
        runner = (ROOT / "tools/cmd/run-native-bootstrap-source-capture/main.go").read_text()
        replay = (ROOT / "tools/internal/nativebootstrapverify/plan_replay.go").read_text()
        verifier = (ROOT / "tools/internal/nativebootstrapverify/verify.go").read_text()
        contract = (ROOT / "tools/internal/nativebootstrapcontract/recipe.go").read_text()
        self.assertIn("contract.ValidateExecutableRecipeV46", producer)
        self.assertIn("contract.ValidateExecutableRecipeV45", producer)
        self.assertIn("validateDerivedDebianSnapshotRedirect", producer)
        self.assertIn("downloadDerivedDebianSnapshotExpected", expansion)
        self.assertIn("native-bootstrap-recipe.v46.json", runner)
        self.assertIn("native-bootstrap-recipe.v45.json", runner)
        self.assertIn("native-toolchain-v60/source-intel", runner)
        self.assertIn("replayDerivedDebianSnapshotRedirect", replay)
        self.assertIn('"TD-010F-A8-PRODUCT-CAPSULE-V60"', verifier)
        self.assertIn('"TD-010F-A8-PRODUCT-CAPSULE-V59"', verifier)
        self.assertIn("contract.ValidateExecutableRecipeV46", verifier)
        self.assertIn("contract.ValidateExecutableRecipeV45", verifier)
        self.assertIn("ValidateExecutableRecipeV46", contract)
        self.assertIn("ValidateExecutableRecipeV45", contract)

    def test_v60_authority_document_binds_the_exact_profile(self):
        authority = V60.read_text(encoding="utf-8")
        self.assertIn("TD-010F-A8-PRODUCT-CAPSULE-V60", authority)
        self.assertIn(str(FAILURE.relative_to(ROOT)), authority)
        self.assertIn(str(DIAGNOSTIC.relative_to(ROOT)), authority)
        self.assertIn(POLICY, authority)
        self.assertIn("40 lowercase hexadecimal characters", authority)
        self.assertIn("source-disjoint verifier", authority)


if __name__ == "__main__":
    unittest.main()
