#!/usr/bin/env python3
"""Native V59 exact live-bootstrap archive-root checks."""

from __future__ import annotations

import hashlib
import importlib.util
import json
from pathlib import Path
import sys
import unittest


ROOT = Path(__file__).resolve().parents[3]
MODULE = ROOT / "scripts/release/v1_0/native_toolchain_v59_source_capture.py"
V59 = ROOT / "docs/architecture/native_toolchain_capsule_v59.md"
FAILURE = ROOT / "reports/v1_0/provenance/native-toolchain-v58/failed-attempts/HOST_I-V167-bace5c4c-failure.json"
DIAGNOSTIC = ROOT / "reports/v1_0/provenance/native-toolchain-v58/diagnostics/live-bootstrap-archive-root-successor-v168.v1.json"
ARCHIVE_ROOT = "live-bootstrap-9a268c4c39cae952b268bc86da342be2175f03d4"


def load_module():
    script_dir = str(MODULE.parent)
    if script_dir not in sys.path:
        sys.path.insert(0, script_dir)
    spec = importlib.util.spec_from_file_location(
        "native_toolchain_v59_source_capture", MODULE
    )
    if spec is None or spec.loader is None:
        raise AssertionError("Native V59 source-capture renderer is unavailable")
    module = importlib.util.module_from_spec(spec)
    sys.modules[spec.name] = module
    spec.loader.exec_module(module)
    return module


class NativeToolchainV59LiveBootstrapArchiveRootTest(unittest.TestCase):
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
        self.assertEqual(len(identities), 204)
        for relative in (self.module.RECIPE_SCHEMA, self.module.REGISTRY_SCHEMA):
            schema = json.loads(self.outputs[relative])
            self.assertFalse(schema["additionalProperties"])
            self.assertIn(schema["$id"], identities)

    def test_only_live_bootstrap_rule_gains_exact_bound_root(self):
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
        self.assertEqual(changed, {1})
        prior_rule = predecessor["derivation_rules"][1]
        rule = plan["derivation_rules"][1]
        self.assertEqual(rule["parameters"][:-1], prior_rule["parameters"])
        self.assertEqual(rule["parameters"][-1], "archive_root=" + ARCHIVE_ROOT)
        self.assertEqual(rule["parameter_count"], 7)
        self.assertEqual(rule["maximum_output_rows"], 283)
        for key in ("command_rows", "test_rows", "lane_rows"):
            self.assertEqual(self.recipe[key], self.predecessor_recipe[key], key)

    def test_only_capture_consumers_move_to_v45_recipe_role(self):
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
            self.assertEqual(roles, {"native-bootstrap-recipe.v45"})

    def test_v167_failure_and_preserved_archive_prove_the_root_cause(self):
        failure = json.loads(FAILURE.read_bytes())
        diagnostic = json.loads(DIAGNOSTIC.read_bytes())
        self.assertEqual(
            hashlib.sha256(FAILURE.read_bytes()).hexdigest(),
            "cd11d7c60624aad3818913337310174509860a00eaaeb83368167c17d025628a",
        )
        self.assertEqual(
            failure["failure_message"],
            "CAPTURE_PLAN_EXPANSION_MISMATCH: live-bootstrap manifest absent",
        )
        self.assertTrue(failure["receipt_consumed"])
        self.assertFalse(failure["retry_performed"])
        self.assertFalse(failure["amd_capture_started"])
        self.assertEqual(failure["response_set_bytes"], 0)
        archive = diagnostic["preserved_archive"]
        self.assertEqual(archive["archive_bytes"], 627054)
        self.assertEqual(
            archive["archive_sha256"],
            "382fc4f0b4fc6617935c6173f82260e7a705332d6e825200be90f1fa81116214",
        )
        self.assertEqual(archive["regular_file_count"], 734)
        self.assertEqual(archive["single_archive_root"], ARCHIVE_ROOT)
        self.assertEqual(
            archive["manifest_archive_path"], ARCHIVE_ROOT + "/steps/manifest"
        )
        self.assertFalse(diagnostic["root_cause"]["safe_generic_prefix_inference"])
        self.assertTrue(diagnostic["validation"]["focused_offline_replay_passed"])
        self.assertEqual(diagnostic["validation"]["derived_source_row_count"], 283)

    def test_active_surfaces_select_v59_and_replay_v58(self):
        producer = (ROOT / "tools/cmd/capture-native-bootstrap-sources/main.go").read_text()
        derivation = (ROOT / "tools/cmd/capture-native-bootstrap-sources/derivation.go").read_text()
        runner = (ROOT / "tools/cmd/run-native-bootstrap-source-capture/main.go").read_text()
        verifier = (ROOT / "tools/internal/nativebootstrapverify/verify.go").read_text()
        contract = (ROOT / "tools/internal/nativebootstrapcontract/recipe.go").read_text()
        self.assertIn("contract.ValidateExecutableRecipeV45", producer)
        self.assertIn("contract.ValidateExecutableRecipeV44", producer)
        self.assertIn("stripArchiveRoot", derivation)
        self.assertIn(ARCHIVE_ROOT, derivation)
        self.assertIn("native-bootstrap-recipe.v45.json", runner)
        self.assertIn("native-bootstrap-recipe.v44.json", runner)
        self.assertIn("native-toolchain-v59/source-intel", runner)
        self.assertIn('"TD-010F-A8-PRODUCT-CAPSULE-V59"', verifier)
        self.assertIn('"TD-010F-A8-PRODUCT-CAPSULE-V58"', verifier)
        self.assertIn("contract.ValidateExecutableRecipeV45", verifier)
        self.assertIn("contract.ValidateExecutableRecipeV44", verifier)
        self.assertIn("ValidateExecutableRecipeV45", contract)
        self.assertIn("ValidateExecutableRecipeV44", contract)

    def test_v59_authority_document_binds_exact_archive_root(self):
        authority = V59.read_text(encoding="utf-8")
        self.assertIn("TD-010F-A8-PRODUCT-CAPSULE-V59", authority)
        self.assertIn(str(FAILURE.relative_to(ROOT)), authority)
        self.assertIn(str(DIAGNOSTIC.relative_to(ROOT)), authority)
        self.assertIn(ARCHIVE_ROOT, authority)
        self.assertIn("283 source rows", authority)
        self.assertIn("do not infer or accept an arbitrary prefix", authority)


if __name__ == "__main__":
    unittest.main()
