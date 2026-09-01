#!/usr/bin/env python3
"""Native V48 exact second Wayland protocols release redirect checks."""

from __future__ import annotations

import hashlib
import importlib.util
import json
from pathlib import Path
import sys
import unittest


ROOT = Path(__file__).resolve().parents[3]
MODULE = ROOT / "scripts/release/v1_0/native_toolchain_v48_source_capture.py"
V48 = ROOT / "docs/architecture/native_toolchain_capsule_v48.md"
FAILURE = ROOT / "reports/v1_0/provenance/native-toolchain-v47/failed-attempts/HOST_I-V156-9e0c57ee-failure.json"
DIAGNOSTIC = ROOT / "reports/v1_0/provenance/native-toolchain-v47/diagnostics/wayland-protocols-second-release-redirect-v157.v1.json"


def load_module():
    script_dir = str(MODULE.parent)
    if script_dir not in sys.path:
        sys.path.insert(0, script_dir)
    spec = importlib.util.spec_from_file_location(
        "native_toolchain_v48_source_capture", MODULE
    )
    if spec is None or spec.loader is None:
        raise AssertionError("Native V48 source-capture renderer is unavailable")
    module = importlib.util.module_from_spec(spec)
    sys.modules[spec.name] = module
    spec.loader.exec_module(module)
    return module


class NativeToolchainV48WaylandProtocolsSecondReleaseRedirectTest(unittest.TestCase):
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

    def test_only_wayland_protocols_archive_gains_the_exact_second_redirect(self):
        before = {
            row["source_id"]: row
            for row in self.predecessor_recipe["acquisition_plan"]["literal_rows"]
        }
        after = {
            row["source_id"]: row
            for row in self.recipe["acquisition_plan"]["literal_rows"]
        }
        changed = {source_id for source_id in before if before[source_id] != after[source_id]}
        self.assertEqual(changed, {"SL-WAYLAND-PROTOCOLS-1_49"})
        source = after["SL-WAYLAND-PROTOCOLS-1_49"]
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

    def test_only_capture_consumers_move_to_v34_recipe_role(self):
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
            self.assertEqual(roles, {"native-bootstrap-recipe.v34"})

    def test_v156_failure_is_exactly_preserved_and_nonqualifying(self):
        failure = json.loads(FAILURE.read_bytes())
        diagnostic = json.loads(DIAGNOSTIC.read_bytes())
        self.assertEqual(
            hashlib.sha256(FAILURE.read_bytes()).hexdigest(),
            "7b894864090df7319d8562e25eabb81b3ec497ee13641bb00f9a9680d0168bdf",
        )
        self.assertEqual(
            failure["capture_attempt_id"],
            "9e0c57eeefaeb0ec34bd9e2673deb30edcf532603931aad6bf479ac8a8fe3daf",
        )
        self.assertTrue(failure["receipt_consumed"])
        self.assertFalse(failure["retry_performed"])
        self.assertFalse(failure["amd_capture_started"])
        self.assertEqual(failure["response_set_bytes"], 0)
        self.assertEqual(failure["cas_regular_file_count"], 0)
        self.assertEqual(failure["source_id"], "SL-WAYLAND-PROTOCOLS-1_49")
        self.assertEqual(failure["object_id"], "SL-WAYLAND-PROTOCOLS-1_49")
        self.assertEqual(failure["redirect_ordinal"], 1)
        self.assertEqual(failure["expected_redirect_count"], 1)
        self.assertEqual(failure["redirect_status_observed"], 302)
        self.assertFalse(failure["destination_query_present"])
        self.assertFalse(diagnostic["network_read_performed"])
        self.assertFalse(diagnostic["promotion_evidence"])
        self.assertFalse(diagnostic["qualification_evidence"])
        self.assertFalse(diagnostic["selected_successor"]["signature_redirect_inferred"])

    def test_active_surfaces_select_v48_and_replay_v47(self):
        producer = (ROOT / "tools/cmd/capture-native-bootstrap-sources/main.go").read_text()
        runner = (ROOT / "tools/cmd/run-native-bootstrap-source-capture/main.go").read_text()
        verifier = (ROOT / "tools/internal/nativebootstrapverify/verify.go").read_text()
        self.assertIn("contract.ValidateExecutableRecipeV34", producer)
        self.assertIn("contract.ValidateExecutableRecipeV33", producer)
        self.assertIn("contract.ValidateExecutableRecipeV32", producer)
        self.assertIn("contract.ValidateExecutableRecipeV31", producer)
        self.assertIn("native-bootstrap-recipe.v34.json", runner)
        self.assertIn("native-bootstrap-recipe.v33.json", runner)
        self.assertIn("native-bootstrap-recipe.v32.json", runner)
        self.assertIn("native-toolchain-v48/source-intel", runner)
        self.assertIn('activeDecisionID = "TD-010F-A8-PRODUCT-CAPSULE-V48"', verifier)
        self.assertIn("contract.ValidateExecutableRecipeV34", verifier)
        self.assertIn("contract.ValidateExecutableRecipeV33", verifier)
        self.assertIn("contract.ValidateExecutableRecipeV32", verifier)
        self.assertIn("v47DecisionID", verifier)

    def test_v48_authority_document_binds_failure_and_diagnostic(self):
        authority = V48.read_text(encoding="utf-8")
        self.assertIn("TD-010F-A8-PRODUCT-CAPSULE-V48", authority)
        self.assertIn(str(FAILURE.relative_to(ROOT)), authority)
        self.assertIn(str(DIAGNOSTIC.relative_to(ROOT)), authority)
        self.assertIn("signature row was not involved", authority.lower())


if __name__ == "__main__":
    unittest.main()
