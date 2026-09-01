#!/usr/bin/env python3
"""Native V49 exact Wayland protocols signed-query authority checks."""

from __future__ import annotations

import hashlib
import importlib.util
import json
from pathlib import Path
import sys
import unittest


ROOT = Path(__file__).resolve().parents[3]
MODULE = ROOT / "scripts/release/v1_0/native_toolchain_v49_source_capture.py"
V49 = ROOT / "docs/architecture/native_toolchain_capsule_v49.md"
FAILURE = ROOT / "reports/v1_0/provenance/native-toolchain-v48/failed-attempts/HOST_I-V157-915c0065-failure.json"
DIAGNOSTIC = ROOT / "reports/v1_0/provenance/native-toolchain-v48/diagnostics/wayland-protocols-signed-query-v158.v1.json"


def load_module():
    script_dir = str(MODULE.parent)
    if script_dir not in sys.path:
        sys.path.insert(0, script_dir)
    spec = importlib.util.spec_from_file_location(
        "native_toolchain_v49_source_capture", MODULE
    )
    if spec is None or spec.loader is None:
        raise AssertionError("Native V49 source-capture renderer is unavailable")
    module = importlib.util.module_from_spec(spec)
    sys.modules[spec.name] = module
    spec.loader.exec_module(module)
    return module


class NativeToolchainV49WaylandProtocolsSignedQueryTest(unittest.TestCase):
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
        identity_registry = json.loads(
            (ROOT / "tools/internal/nativebootstrapcontract/identity-registry.json").read_bytes()
        )
        for relative in (self.module.RECIPE_SCHEMA, self.module.REGISTRY_SCHEMA):
            schema = json.loads(self.outputs[relative])
            self.assertFalse(schema["additionalProperties"], str(relative))
            self.assertIn(schema["$id"], identity_registry, str(relative))

    def test_source_rows_and_exact_second_redirect_are_unchanged(self):
        before = self.predecessor_recipe["acquisition_plan"]["literal_rows"]
        after = self.recipe["acquisition_plan"]["literal_rows"]
        self.assertEqual(after, before)
        source = next(row for row in after if row["source_id"] == "SL-WAYLAND-PROTOCOLS-1_49")
        self.assertEqual(source["redirect_count"], 2)
        self.assertEqual(
            source["redirects"],
            [
                {
                    "destination_host": "gitlab.freedesktop.org",
                    "destination_path": "/-/project/2891/uploads/7ed597f0cad076a17fe36f8860596f8c/wayland-protocols-1.49.tar.xz",
                    "ordinal": 0,
                    "row_id": "ff0cae04dc71b59807f4e51d1c4316a736203c67c33d0432c8adf43c0a4a647d",
                    "source_host": "gitlab.freedesktop.org",
                    "status": 302,
                },
                {
                    "destination_host": "fsn1.your-objectstorage.com",
                    "destination_path": "/fdo-gitlab-uploads/%40hashed/09/c2/09c2a7bba8d858ad8cdcef6f5376da964432a866098797690c22fd25468a560f/7ed597f0cad076a17fe36f8860596f8c/wayland-protocols-1.49.tar.xz",
                    "ordinal": 1,
                    "row_id": "8d4ac3c85e753dd40ba0b5757efb2d228263a91d7e136ea273f0aafceca0ffb5",
                    "source_host": "gitlab.freedesktop.org",
                    "status": 302,
                },
            ],
        )
        self.assertEqual(source["terminal_host"], "fsn1.your-objectstorage.com")
        self.assertEqual(
            source["terminal_path"],
            "/fdo-gitlab-uploads/%40hashed/09/c2/09c2a7bba8d858ad8cdcef6f5376da964432a866098797690c22fd25468a560f/7ed597f0cad076a17fe36f8860596f8c/wayland-protocols-1.49.tar.xz",
        )
        self.assertEqual(
            self.recipe["acquisition_plan"]["derivation_rules"],
            self.predecessor_recipe["acquisition_plan"]["derivation_rules"],
        )
        for key in ("command_rows", "test_rows", "lane_rows"):
            self.assertEqual(self.recipe[key], self.predecessor_recipe[key], key)

    def test_only_capture_consumers_move_to_v35_recipe_role(self):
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
            self.assertEqual(roles, {"native-bootstrap-recipe.v35"})

    def test_v157_failure_is_exactly_preserved_and_nonqualifying(self):
        failure = json.loads(FAILURE.read_bytes())
        diagnostic = json.loads(DIAGNOSTIC.read_bytes())
        self.assertEqual(
            hashlib.sha256(FAILURE.read_bytes()).hexdigest(),
            "4e6bf5ba377a975adfb3cbe52c3a9bed615871c22295bf701c04079cadd74d6f",
        )
        self.assertEqual(
            failure["capture_attempt_id"],
            "915c006534ba121ae9bb70c2f80741ddae8326cd96415b7a7a4c851ee77e3e33",
        )
        self.assertTrue(failure["receipt_consumed"])
        self.assertFalse(failure["retry_performed"])
        self.assertFalse(failure["amd_capture_started"])
        self.assertEqual(failure["response_set_bytes"], 0)
        self.assertEqual(failure["cas_regular_file_count"], 0)
        self.assertEqual(failure["source_id"], "SL-WAYLAND-PROTOCOLS-1_49")
        self.assertEqual(failure["object_id"], "SL-WAYLAND-PROTOCOLS-1_49")
        self.assertEqual(failure["redirect_ordinal"], 1)
        self.assertEqual(failure["expected_redirect_count"], 2)
        self.assertEqual(failure["redirect_status_observed"], 302)
        self.assertTrue(failure["destination_query_present"])
        self.assertEqual(failure["destination_query_profile"], "OTHER")
        self.assertEqual(failure["destination_query_pair_count"], 8)
        self.assertEqual(failure["destination_query_key_count"], 8)
        self.assertEqual(
            failure["destination_query_key_set_sha256"],
            "b2719c5e7363895b48a1905348bb64ce60e93e87fc3eb4ec01299cacabd6fcf9",
        )
        self.assertFalse(diagnostic["network_read_performed"])
        self.assertFalse(diagnostic["promotion_evidence"])
        self.assertFalse(diagnostic["qualification_evidence"])
        self.assertFalse(diagnostic["selected_successor"]["signature_row_changed"])
        self.assertEqual(
            diagnostic["selected_successor"]["predecessor_behavior"],
            "NATIVE_V48_REMAINS_FAIL_CLOSED_FOR_THIS_QUERY_PROFILE",
        )

    def test_active_surfaces_select_v49_and_replay_v48(self):
        producer = (ROOT / "tools/cmd/capture-native-bootstrap-sources/main.go").read_text()
        runner = (ROOT / "tools/cmd/run-native-bootstrap-source-capture/main.go").read_text()
        verifier = (ROOT / "tools/internal/nativebootstrapverify/verify.go").read_text()
        self.assertIn("contract.ValidateExecutableRecipeV35", producer)
        self.assertIn("contract.ValidateExecutableRecipeV34", producer)
        self.assertIn("contract.ValidateExecutableRecipeV33", producer)
        self.assertIn("contract.ValidateExecutableRecipeV32", producer)
        self.assertIn("contract.ValidateExecutableRecipeV31", producer)
        self.assertIn("native-bootstrap-recipe.v35.json", runner)
        self.assertIn("native-bootstrap-recipe.v34.json", runner)
        self.assertIn("native-bootstrap-recipe.v33.json", runner)
        self.assertIn("native-bootstrap-recipe.v32.json", runner)
        self.assertIn("native-toolchain-v49/source-intel", runner)
        self.assertIn('activeDecisionID = "TD-010F-A8-PRODUCT-CAPSULE-V49"', verifier)
        self.assertIn("contract.ValidateExecutableRecipeV35", verifier)
        self.assertIn("contract.ValidateExecutableRecipeV34", verifier)
        self.assertIn("contract.ValidateExecutableRecipeV33", verifier)
        self.assertIn("contract.ValidateExecutableRecipeV32", verifier)
        self.assertIn("v48DecisionID", verifier)

    def test_v49_authority_document_binds_failure_and_diagnostic(self):
        authority = V49.read_text(encoding="utf-8")
        self.assertIn("TD-010F-A8-PRODUCT-CAPSULE-V49", authority)
        self.assertIn(str(FAILURE.relative_to(ROOT)), authority)
        self.assertIn(str(DIAGNOSTIC.relative_to(ROOT)), authority)
        self.assertIn("row stays unchanged", authority.lower())


if __name__ == "__main__":
    unittest.main()
