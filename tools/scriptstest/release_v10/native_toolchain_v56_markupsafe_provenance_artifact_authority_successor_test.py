#!/usr/bin/env python3
"""Native V56 exact MarkupSafe provenance authority checks."""

from __future__ import annotations

import hashlib
import importlib.util
import json
from pathlib import Path
import sys
import unittest


ROOT = Path(__file__).resolve().parents[3]
MODULE = ROOT / "scripts/release/v1_0/native_toolchain_v56_source_capture.py"
V56 = ROOT / "docs/architecture/native_toolchain_capsule_v56.md"
FAILURE = ROOT / "reports/v1_0/provenance/native-toolchain-v55/failed-attempts/HOST_I-V164-e4bc3d39-failure.json"
DIAGNOSTIC = ROOT / "reports/v1_0/provenance/native-toolchain-v55/diagnostics/markupsafe-provenance-artifact-authority-repair-v165.v1.json"


def load_module():
    script_dir = str(MODULE.parent)
    if script_dir not in sys.path:
        sys.path.insert(0, script_dir)
    spec = importlib.util.spec_from_file_location(
        "native_toolchain_v56_source_capture", MODULE
    )
    if spec is None or spec.loader is None:
        raise AssertionError("Native V56 source-capture renderer is unavailable")
    module = importlib.util.module_from_spec(spec)
    sys.modules[spec.name] = module
    spec.loader.exec_module(module)
    return module


class NativeToolchainV56MarkupSafeProvenanceAuthorityTest(unittest.TestCase):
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
        self.assertEqual(len(identities), 194)
        for relative in (self.module.RECIPE_SCHEMA, self.module.REGISTRY_SCHEMA):
            schema = json.loads(self.outputs[relative])
            self.assertFalse(schema["additionalProperties"])
            self.assertIn(schema["$id"], identities)

    def test_only_exact_markupsafe_provenance_bytes_and_digest_change(self):
        rows = self.recipe["acquisition_plan"]["literal_rows"]
        predecessor_rows = self.predecessor_recipe["acquisition_plan"]["literal_rows"]
        changed = {
            row["source_id"]
            for prior, row in zip(predecessor_rows, rows, strict=True)
            if prior != row
        }
        self.assertEqual(changed, {"SL-MARKUPSAFE-3_0_3"})
        self.assertEqual(
            self.recipe["acquisition_plan"]["derivation_rules"],
            self.predecessor_recipe["acquisition_plan"]["derivation_rules"],
        )
        for key in ("command_rows", "test_rows", "lane_rows"):
            self.assertEqual(self.recipe[key], self.predecessor_recipe[key], key)
        source = next(
            row for row in rows
            if row["source_id"] == "SL-MARKUPSAFE-3_0_3"
        )
        predecessor_source = next(
            row for row in predecessor_rows
            if row["source_id"] == "SL-MARKUPSAFE-3_0_3"
        )
        provenance = next(
            row for row in source["authentication_objects"]
            if row["object_id"] == "AUTH-MARKUPSAFE-3_0_3-PROVENANCE"
        )
        predecessor_provenance = next(
            row for row in predecessor_source["authentication_objects"]
            if row["object_id"] == "AUTH-MARKUPSAFE-3_0_3-PROVENANCE"
        )
        self.assertEqual(provenance["bytes"], 9209)
        self.assertEqual(
            provenance["sha256"],
            "43f66187fa869ff07def03bcb3745812d3139e4141a21a1f0908d7effc020315",
        )
        normalized = json.loads(json.dumps(source))
        normalized_provenance = next(
            row for row in normalized["authentication_objects"]
            if row["object_id"] == "AUTH-MARKUPSAFE-3_0_3-PROVENANCE"
        )
        normalized_provenance.update({
            "bytes": predecessor_provenance["bytes"],
            "sha256": predecessor_provenance["sha256"],
            "row_id": predecessor_provenance["row_id"],
        })
        normalized["row_id"] = predecessor_source["row_id"]
        self.assertEqual(normalized, predecessor_source)

    def test_only_capture_consumers_move_to_v42_recipe_role(self):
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
            self.assertEqual(roles, {"native-bootstrap-recipe.v42"})

    def test_v164_failure_exactly_binds_the_received_authority_successor(self):
        failure = json.loads(FAILURE.read_bytes())
        diagnostic = json.loads(DIAGNOSTIC.read_bytes())
        self.assertEqual(
            hashlib.sha256(FAILURE.read_bytes()).hexdigest(),
            "ea775db0cccf8fb119d452d9621b0bef0fc1dff370b4d35e33cc23c09eb54d8d",
        )
        self.assertEqual(failure["source_id"], "SL-MARKUPSAFE-3_0_3")
        self.assertEqual(failure["object_id"], "AUTH-MARKUPSAFE-3_0_3-PROVENANCE")
        self.assertEqual(failure["expected_artifact_bytes"], 9208)
        self.assertEqual(failure["received_artifact_bytes"], 9209)
        self.assertEqual(
            failure["received_artifact_sha256"],
            "43f66187fa869ff07def03bcb3745812d3139e4141a21a1f0908d7effc020315",
        )
        self.assertTrue(failure["receipt_consumed"])
        self.assertFalse(failure["retry_performed"])
        self.assertEqual(failure["response_set_bytes"], 0)
        self.assertEqual(failure["cas_regular_file_count"], 0)
        self.assertFalse(diagnostic["network_read_performed"])
        self.assertEqual(
            diagnostic["selected_successor"]["implementation"],
            "BIND_MARKUPSAFE_PROVENANCE_OBJECT_TO_9209_BYTES_AND_SHA256_43F66187",
        )
        self.assertTrue(diagnostic["selected_successor"]["pep740_validation_remains_required"])
        self.assertFalse(diagnostic["selected_successor"]["network_policy_changed"])
        self.assertFalse(diagnostic["selected_successor"]["authentication_profile_changed"])

    def test_active_surfaces_select_v56_and_replay_v55(self):
        producer = (ROOT / "tools/cmd/capture-native-bootstrap-sources/main.go").read_text()
        runner = (ROOT / "tools/cmd/run-native-bootstrap-source-capture/main.go").read_text()
        verifier = (ROOT / "tools/internal/nativebootstrapverify/verify.go").read_text()
        self.assertIn("contract.ValidateExecutableRecipeV42", producer)
        self.assertIn("contract.ValidateExecutableRecipeV41", producer)
        self.assertIn("received_sha256=%s", producer)
        self.assertIn("native-bootstrap-recipe.v42.json", runner)
        self.assertIn("native-bootstrap-recipe.v41.json", runner)
        self.assertIn("native-toolchain-v56/source-intel", runner)
        self.assertIn('activeDecisionID = "TD-010F-A8-PRODUCT-CAPSULE-V56"', verifier)
        self.assertIn("v55DecisionID", verifier)
        self.assertIn("contract.ValidateExecutableRecipeV42", verifier)
        self.assertIn("contract.ValidateExecutableRecipeV41", verifier)

    def test_v56_authority_document_binds_failure_and_diagnostic(self):
        authority = V56.read_text(encoding="utf-8")
        self.assertIn("TD-010F-A8-PRODUCT-CAPSULE-V56", authority)
        self.assertIn(str(FAILURE.relative_to(ROOT)), authority)
        self.assertIn(str(DIAGNOSTIC.relative_to(ROOT)), authority)
        self.assertIn("pep 740 dsse", authority.lower())


if __name__ == "__main__":
    unittest.main()
