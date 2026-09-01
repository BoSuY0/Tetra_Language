#!/usr/bin/env python3
"""Native V38 second exact Wayland redirect authority checks."""

from __future__ import annotations

import importlib.util
import json
from pathlib import Path
import sys
import unittest


ROOT = Path(__file__).resolve().parents[3]
MODULE = ROOT / "scripts/release/v1_0/native_toolchain_v38_source_capture.py"
V38 = ROOT / "docs/architecture/native_toolchain_capsule_v38.md"
SUCCESSOR = ROOT / "docs/architecture/native_source_capture_wayland_second_exact_redirect_authority_successor_v1.md"
FAILURE = ROOT / "reports/v1_0/provenance/native-toolchain-v37/failed-attempts/HOST_I-V145-ed7ba2d1-failure.json"
DIAGNOSTIC = ROOT / "reports/v1_0/provenance/native-toolchain-v37/diagnostics/wayland-second-exact-redirect-v146.v1.json"


def load_module():
    script_dir = str(MODULE.parent)
    if script_dir not in sys.path:
        sys.path.insert(0, script_dir)
    spec = importlib.util.spec_from_file_location(
        "native_toolchain_v38_source_capture", MODULE
    )
    if spec is None or spec.loader is None:
        raise AssertionError("Native V38 source-capture renderer is unavailable")
    module = importlib.util.module_from_spec(spec)
    sys.modules[spec.name] = module
    spec.loader.exec_module(module)
    return module


class NativeToolchainV38WaylandSecondExactRedirectAuthorityTest(unittest.TestCase):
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

    def test_only_wayland_archive_acquisition_row_changes(self):
        before = self.predecessor_recipe["acquisition_plan"]["literal_rows"]
        after = self.recipe["acquisition_plan"]["literal_rows"]
        changed = {
            row["source_id"]
            for prior, row in zip(before, after, strict=True)
            if prior != row
        }
        self.assertEqual(changed, {"SL-WAYLAND-1_25"})
        self.assertEqual(
            self.recipe["acquisition_plan"]["derivation_rules"],
            self.predecessor_recipe["acquisition_plan"]["derivation_rules"],
        )
        for key in ("command_rows", "test_rows", "lane_rows"):
            self.assertEqual(self.recipe[key], self.predecessor_recipe[key], key)

    def test_second_wayland_redirect_tuple_is_exact(self):
        wayland = next(
            row
            for row in self.recipe["acquisition_plan"]["literal_rows"]
            if row["source_id"] == "SL-WAYLAND-1_25"
        )
        self.assertEqual(wayland["redirect_count"], 2)
        redirect = wayland["redirects"][1]
        self.assertEqual(
            {
                key: redirect[key]
                for key in (
                    "ordinal",
                    "status",
                    "source_host",
                    "destination_host",
                    "destination_path",
                )
            },
            {
                "ordinal": 1,
                "status": 302,
                "source_host": "gitlab.freedesktop.org",
                "destination_host": "fsn1.your-objectstorage.com",
                "destination_path": "/fdo-gitlab-uploads/%40hashed/89/aa/89aa1e580023722db67646e8149eb246c748e180e34a1cf679ab0b41a416d904/188c2b7990519dc7c24e3a474a18d3a0/wayland-1.25.0.tar.xz",
            },
        )
        self.assertEqual(wayland["terminal_host"], redirect["destination_host"])
        self.assertEqual(wayland["terminal_path"], redirect["destination_path"])
        prior = next(
            row
            for row in self.predecessor_recipe["acquisition_plan"]["literal_rows"]
            if row["source_id"] == "SL-WAYLAND-1_25"
        )
        for key in (
            "initial_origin",
            "initial_path",
            "expected_size",
            "sha256",
            "authentication_mode",
            "authentication_objects",
        ):
            self.assertEqual(wayland[key], prior[key], key)

    def test_only_capture_consumers_move_to_v24_recipe_role(self):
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
            self.assertEqual(roles, {"native-bootstrap-recipe.v24"})

    def test_v145_failure_is_sealed_and_successor_is_nonqualifying(self):
        failure = json.loads(FAILURE.read_bytes())
        diagnostic = json.loads(DIAGNOSTIC.read_bytes())
        self.assertEqual(
            failure["capture_attempt_id"],
            "ed7ba2d165e2a603ced675f3cc1a33fc41e0fc262dbcf97ecafe67021e755898",
        )
        self.assertEqual(failure["redirect_ordinal"], 1)
        self.assertEqual(failure["redirect_status"], 302)
        self.assertEqual(
            failure["redirect_destination_path"],
            "/fdo-gitlab-uploads/%40hashed/89/aa/89aa1e580023722db67646e8149eb246c748e180e34a1cf679ab0b41a416d904/188c2b7990519dc7c24e3a474a18d3a0/wayland-1.25.0.tar.xz",
        )
        self.assertTrue(failure["receipt_consumed"])
        self.assertFalse(failure["retry_performed"])
        self.assertFalse(failure["amd_capture_started"])
        self.assertEqual(failure["cas_regular_file_count"], 0)
        self.assertFalse(diagnostic["network_read_performed"])
        self.assertFalse(diagnostic["promotion_evidence"])
        self.assertFalse(diagnostic["qualification_evidence"])
        successor = SUCCESSOR.read_text(encoding="utf-8")
        self.assertIn("HOST_I-V145-ATTEMPT-069bd9b9", successor)
        self.assertIn("separate Product V146 authority", successor)
        self.assertIn("one fresh independently verified", successor)

    def test_active_surfaces_select_v38_and_replay_v37(self):
        producer = (ROOT / "tools/cmd/capture-native-bootstrap-sources/main.go").read_text()
        runner = (ROOT / "tools/cmd/run-native-bootstrap-source-capture/main.go").read_text()
        verifier = (ROOT / "tools/internal/nativebootstrapverify/verify.go").read_text()
        self.assertIn("contract.ValidateExecutableRecipeV24", producer)
        self.assertIn("contract.ValidateExecutableRecipeV23", producer)
        self.assertIn("native-bootstrap-recipe.v24.json", runner)
        self.assertIn("native-toolchain-v38/source-intel", runner)
        self.assertIn('activeDecisionID = "TD-010F-A8-PRODUCT-CAPSULE-V38"', verifier)
        self.assertIn("contract.ValidateExecutableRecipeV24", verifier)
        self.assertIn("v37DecisionID", verifier)

    def test_v38_authority_document_binds_failure_and_diagnostic(self):
        authority = V38.read_text(encoding="utf-8")
        self.assertIn("TD-010F-A8-PRODUCT-CAPSULE-V38", authority)
        self.assertIn(str(FAILURE.relative_to(ROOT)), authority)
        self.assertIn(str(DIAGNOSTIC.relative_to(ROOT)), authority)


if __name__ == "__main__":
    unittest.main()
