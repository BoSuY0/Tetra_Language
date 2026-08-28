#!/usr/bin/env python3
"""Native V35 exact Go download redirect authority successor checks."""

from __future__ import annotations

import importlib.util
import json
from pathlib import Path
import sys
import unittest


ROOT = Path(__file__).resolve().parents[3]
MODULE = ROOT / "scripts/release/v1_0/native_toolchain_v35_source_capture.py"
V35 = ROOT / "docs/architecture/native_toolchain_capsule_v35.md"
SUCCESSOR = ROOT / "docs/architecture/native_source_capture_go_download_redirect_authority_successor_v1.md"
FAILURE = ROOT / "reports/v1_0/provenance/native-toolchain-v34/failed-attempts/HOST_I-V142-797ac7d7-failure.json"
DIAGNOSTIC = ROOT / "reports/v1_0/provenance/native-toolchain-v34/diagnostics/go-download-redirect-v143.v1.json"
GO_SOURCE_IDS = {
    "SL-GO-1_17_13",
    "SL-GO-1_20_14",
    "SL-GO-1_22_12",
    "SL-GO-1_24_6",
    "SL-GO-1_26_5",
}


def load_module():
    script_dir = str(MODULE.parent)
    if script_dir not in sys.path:
        sys.path.insert(0, script_dir)
    spec = importlib.util.spec_from_file_location(
        "native_toolchain_v35_source_capture", MODULE
    )
    if spec is None or spec.loader is None:
        raise AssertionError("Native V35 source-capture renderer is unavailable")
    module = importlib.util.module_from_spec(spec)
    sys.modules[spec.name] = module
    spec.loader.exec_module(module)
    return module


class NativeToolchainV35GoDownloadRedirectAuthoritySuccessorTest(unittest.TestCase):
    @classmethod
    def setUpClass(cls):
        cls.module = load_module()
        cls.outputs = cls.module.render(ROOT)
        cls.recipe = json.loads(cls.outputs[cls.module.RECIPE])
        cls.registry = json.loads(cls.outputs[cls.module.REGISTRY])
        cls.predecessor = json.loads(
            (ROOT / cls.module.PREDECESSOR_RECIPE).read_bytes()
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

    def test_only_later_go_rows_gain_exact_redirect_authority(self):
        before_rows = self.predecessor["acquisition_plan"]["literal_rows"]
        after_rows = self.recipe["acquisition_plan"]["literal_rows"]
        changed = {
            current["source_id"]
            for prior, current in zip(before_rows, after_rows, strict=True)
            if prior != current
        }
        self.assertEqual(changed, GO_SOURCE_IDS)
        for prior, current in zip(before_rows, after_rows, strict=True):
            if current["source_id"] not in GO_SOURCE_IDS:
                self.assertEqual(current, prior)
                continue
            basename = current["filename"]
            self.assertEqual(current["initial_origin"], "https://go.dev")
            self.assertEqual(current["initial_path"], f"/dl/{basename}")
            self.assertEqual(current["redirect_count"], 1)
            self.assertEqual(len(current["redirects"]), 1)
            redirect = current["redirects"][0]
            self.assertEqual(redirect["ordinal"], 0)
            self.assertEqual(redirect["status"], 302)
            self.assertEqual(redirect["source_host"], "go.dev")
            self.assertEqual(redirect["destination_host"], "dl.google.com")
            self.assertEqual(redirect["destination_path"], f"/go/{basename}")
            self.assertEqual(current["terminal_host"], "dl.google.com")
            self.assertEqual(current["terminal_path"], f"/go/{basename}")
            for key in (
                "expected_size",
                "sha256",
                "authentication_mode",
                "authentication_objects",
                "command_rows",
            ):
                if key in current:
                    self.assertEqual(current[key], prior[key], key)
        self.assertEqual(
            self.recipe["acquisition_plan"]["derivation_rules"],
            self.predecessor["acquisition_plan"]["derivation_rules"],
        )
        for key in ("command_rows", "test_rows", "lane_rows"):
            self.assertEqual(self.recipe[key], self.predecessor[key], key)

    def test_only_capture_consumers_move_to_v21_recipe_role(self):
        predecessor = json.loads((ROOT / self.module.PREDECESSOR_REGISTRY).read_bytes())
        changed = {
            row["ordinal"]
            for prior, row in zip(predecessor["rows"], self.registry["rows"], strict=True)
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
            self.assertEqual(roles, {"native-bootstrap-recipe.v21"})

    def test_v142_failure_is_sealed_and_successor_is_nonqualifying(self):
        failure = json.loads(FAILURE.read_bytes())
        diagnostic = json.loads(DIAGNOSTIC.read_bytes())
        self.assertEqual(failure["capture_attempt_id"], "797ac7d738218a7ed917e3af033ededca458b30924179e22c9efd6642d157ced")
        self.assertEqual(failure["failure_message"], "unlisted redirect for SL-GO-1_17_13")
        self.assertTrue(failure["receipt_consumed"])
        self.assertFalse(failure["retry_performed"])
        self.assertEqual(failure["cas_regular_file_count"], 0)
        self.assertFalse(diagnostic["network_read_performed"])
        self.assertFalse(diagnostic["promotion_evidence"])
        self.assertFalse(diagnostic["qualification_evidence"])
        successor = SUCCESSOR.read_text(encoding="utf-8")
        self.assertIn("HOST_I-V142-ATTEMPT-2bfb5f92-a695-4df7-b65b-3f9804cb1ace", successor)
        self.assertIn("future Intel capture needs separate", successor)
        self.assertIn("one fresh receipt", successor)

    def test_active_surfaces_select_v35(self):
        producer = (ROOT / "tools/cmd/capture-native-bootstrap-sources/main.go").read_text()
        runner = (ROOT / "tools/cmd/run-native-bootstrap-source-capture/main.go").read_text()
        verifier = (ROOT / "tools/internal/nativebootstrapverify/verify.go").read_text()
        self.assertIn("contract.ValidateExecutableRecipeV21", producer)
        self.assertIn("native-bootstrap-recipe.v21.json", runner)
        self.assertIn("native-toolchain-v35/source-intel", runner)
        self.assertIn("native-toolchain-v35/source-amd", runner)
        self.assertIn('activeDecisionID = "TD-010F-A8-PRODUCT-CAPSULE-V35"', verifier)
        self.assertIn("contract.ValidateExecutableRecipeV21", verifier)

    def test_v35_authority_document_binds_failure_and_diagnostic(self):
        authority = V35.read_text(encoding="utf-8")
        self.assertIn("TD-010F-A8-PRODUCT-CAPSULE-V35", authority)
        self.assertIn(str(FAILURE.relative_to(ROOT)), authority)
        self.assertIn(str(DIAGNOSTIC.relative_to(ROOT)), authority)


if __name__ == "__main__":
    unittest.main()
