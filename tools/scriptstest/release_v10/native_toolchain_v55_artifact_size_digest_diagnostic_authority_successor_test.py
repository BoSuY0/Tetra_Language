#!/usr/bin/env python3
"""Native V55 artifact-size digest diagnostic checks."""

from __future__ import annotations

import hashlib
import importlib.util
import json
from pathlib import Path
import sys
import unittest


ROOT = Path(__file__).resolve().parents[3]
MODULE = ROOT / "scripts/release/v1_0/native_toolchain_v55_source_capture.py"
V55 = ROOT / "docs/architecture/native_toolchain_capsule_v55.md"
FAILURE = ROOT / "reports/v1_0/provenance/native-toolchain-v54/failed-attempts/HOST_I-V163-4d2d6e58-failure.json"
DIAGNOSTIC = ROOT / "reports/v1_0/provenance/native-toolchain-v54/diagnostics/source-artifact-digest-diagnostic-v164.v1.json"


def load_module():
    script_dir = str(MODULE.parent)
    if script_dir not in sys.path:
        sys.path.insert(0, script_dir)
    spec = importlib.util.spec_from_file_location(
        "native_toolchain_v55_source_capture", MODULE
    )
    if spec is None or spec.loader is None:
        raise AssertionError("Native V55 source-capture renderer is unavailable")
    module = importlib.util.module_from_spec(spec)
    sys.modules[spec.name] = module
    spec.loader.exec_module(module)
    return module


class NativeToolchainV55ArtifactSizeDigestDiagnosticTest(unittest.TestCase):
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
        self.assertEqual(len(identities), 192)
        for relative in (self.module.RECIPE_SCHEMA, self.module.REGISTRY_SCHEMA):
            schema = json.loads(self.outputs[relative])
            self.assertFalse(schema["additionalProperties"])
            self.assertIn(schema["$id"], identities)

    def test_every_acquisition_and_acceptance_row_is_unchanged(self):
        self.assertEqual(
            self.recipe["acquisition_plan"]["literal_rows"],
            self.predecessor_recipe["acquisition_plan"]["literal_rows"],
        )
        self.assertEqual(
            self.recipe["acquisition_plan"]["derivation_rules"],
            self.predecessor_recipe["acquisition_plan"]["derivation_rules"],
        )
        for key in ("command_rows", "test_rows", "lane_rows"):
            self.assertEqual(self.recipe[key], self.predecessor_recipe[key], key)
        source = next(
            row for row in self.recipe["acquisition_plan"]["literal_rows"]
            if row["source_id"] == "SL-MARKUPSAFE-3_0_3"
        )
        provenance = next(
            row for row in source["authentication_objects"]
            if row["object_id"] == "AUTH-MARKUPSAFE-3_0_3-PROVENANCE"
        )
        self.assertEqual(provenance["bytes"], 9208)
        self.assertEqual(
            provenance["sha256"],
            "826b5d3da9af488e8d4100ba99cdf202a876a5040f9c050e47d6d451f42507b9",
        )

    def test_only_capture_consumers_move_to_v41_recipe_role(self):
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
            self.assertEqual(roles, {"native-bootstrap-recipe.v41"})

    def test_v163_failure_requires_received_digest_before_authority_repair(self):
        failure = json.loads(FAILURE.read_bytes())
        diagnostic = json.loads(DIAGNOSTIC.read_bytes())
        self.assertEqual(
            hashlib.sha256(FAILURE.read_bytes()).hexdigest(),
            "ebb7bd7f8ef634874979cb406ba4abf8b45ccd48986c18a35dedf5b04b6724fa",
        )
        self.assertEqual(failure["source_id"], "SL-MARKUPSAFE-3_0_3")
        self.assertEqual(failure["object_id"], "AUTH-MARKUPSAFE-3_0_3-PROVENANCE")
        self.assertEqual(failure["expected_artifact_bytes"], 9208)
        self.assertEqual(failure["received_artifact_bytes"], 9209)
        self.assertTrue(failure["receipt_consumed"])
        self.assertFalse(failure["retry_performed"])
        self.assertEqual(failure["response_set_bytes"], 0)
        self.assertEqual(failure["cas_regular_file_count"], 0)
        self.assertFalse(diagnostic["network_read_performed"])
        self.assertEqual(
            diagnostic["selected_successor"]["implementation"],
            "ADD_SANITIZED_RECEIVED_SHA256_TO_STAGE_READER_SIZE_MISMATCH",
        )
        self.assertFalse(
            diagnostic["selected_successor"]["network_or_payload_authority_changed"]
        )

    def test_active_surfaces_select_v55_and_replay_v54(self):
        producer = (ROOT / "tools/cmd/capture-native-bootstrap-sources/main.go").read_text()
        runner = (ROOT / "tools/cmd/run-native-bootstrap-source-capture/main.go").read_text()
        verifier = (ROOT / "tools/internal/nativebootstrapverify/verify.go").read_text()
        self.assertIn("contract.ValidateExecutableRecipeV41", producer)
        self.assertIn("contract.ValidateExecutableRecipeV40", producer)
        self.assertIn("received_sha256=%s", producer)
        self.assertIn("native-bootstrap-recipe.v41.json", runner)
        self.assertIn("native-bootstrap-recipe.v40.json", runner)
        self.assertIn("native-toolchain-v55/source-intel", runner)
        self.assertIn('activeDecisionID = "TD-010F-A8-PRODUCT-CAPSULE-V55"', verifier)
        self.assertIn("v54DecisionID", verifier)
        self.assertIn("contract.ValidateExecutableRecipeV41", verifier)
        self.assertIn("contract.ValidateExecutableRecipeV40", verifier)

    def test_v55_authority_document_binds_failure_and_diagnostic(self):
        authority = V55.read_text(encoding="utf-8")
        self.assertIn("TD-010F-A8-PRODUCT-CAPSULE-V55", authority)
        self.assertIn(str(FAILURE.relative_to(ROOT)), authority)
        self.assertIn(str(DIAGNOSTIC.relative_to(ROOT)), authority)
        self.assertIn("does not add a url", authority.lower())


if __name__ == "__main__":
    unittest.main()
