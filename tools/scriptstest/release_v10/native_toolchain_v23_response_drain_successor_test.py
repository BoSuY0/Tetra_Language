#!/usr/bin/env python3
"""Native V23 smart-HTTP response-drain successor checks."""

from __future__ import annotations

import hashlib
import importlib.util
import json
from pathlib import Path
import sys
import unittest


ROOT = Path(__file__).resolve().parents[3]
MODULE = ROOT / "scripts/release/v1_0/native_toolchain_v23_source_capture.py"
V22 = ROOT / "docs/architecture/native_toolchain_capsule_v22.md"
V23 = ROOT / "docs/architecture/native_toolchain_capsule_v23.md"
FAILURE = ROOT / (
    "reports/v1_0/provenance/native-toolchain-v22/failed-attempts/"
    "HOST_I-V124-d238272b-failure.json"
)
V22_SHA256 = "2b7c30d8a01a4c38aa999e0be891af9fb3cd7c666d60b72c4bd6e8a16eb2b991"
FAILURE_SHA256 = "3c90a14b0366194afbc6dde0c91acd16548d1a5ce13c359a0e5a2dc4cbb9b416"


def load_module():
    script_dir = str(MODULE.parent)
    if script_dir not in sys.path:
        sys.path.insert(0, script_dir)
    spec = importlib.util.spec_from_file_location(
        "native_toolchain_v23_source_capture", MODULE
    )
    if spec is None or spec.loader is None:
        raise AssertionError("Native V23 source-capture renderer is unavailable")
    module = importlib.util.module_from_spec(spec)
    sys.modules[spec.name] = module
    spec.loader.exec_module(module)
    return module


class NativeToolchainV23ResponseDrainSuccessorTest(unittest.TestCase):
    @classmethod
    def setUpClass(cls):
        cls.module = load_module()
        cls.outputs = cls.module.render(ROOT)
        cls.recipe = json.loads(cls.outputs[cls.module.RECIPE])
        cls.registry = json.loads(cls.outputs[cls.module.REGISTRY])
        cls.predecessor = json.loads((ROOT / cls.module.PREDECESSOR_RECIPE).read_bytes())

    def test_predecessor_failure_and_authority_are_frozen(self):
        self.assertEqual(hashlib.sha256(V22.read_bytes()).hexdigest(), V22_SHA256)
        self.assertEqual(hashlib.sha256(FAILURE.read_bytes()).hexdigest(), FAILURE_SHA256)
        self.assertEqual(
            hashlib.sha256((ROOT / self.module.PREDECESSOR_RECIPE).read_bytes()).hexdigest(),
            self.module.PREDECESSOR_RECIPE_SHA256,
        )
        self.assertEqual(
            hashlib.sha256((ROOT / self.module.PREDECESSOR_REGISTRY).read_bytes()).hexdigest(),
            self.module.PREDECESSOR_REGISTRY_SHA256,
        )
        authority = V23.read_text(encoding="utf-8")
        self.assertIn("Decision ID: `TD-010F-A8-PRODUCT-CAPSULE-V23`", authority)
        self.assertIn(f"Parent SHA-256: `{V22_SHA256}`", authority)
        self.assertIn(f"`{FAILURE_SHA256}`", authority)

    def test_v124_failure_is_consumed_and_not_retried(self):
        failure = json.loads(FAILURE.read_bytes())
        self.assertEqual(failure["failure_class"], "SOURCE_SIGNATURE_INVALID")
        self.assertEqual(
            failure["failure_message"],
            "Git smart-HTTP response body not fully consumed",
        )
        self.assertTrue(failure["network_capture_started"])
        self.assertTrue(failure["receipt_consumed"])
        self.assertFalse(failure["retry_performed"])
        self.assertEqual(failure["http_response_set_bytes"], 0)
        self.assertEqual(failure["cas_regular_file_count"], 0)
        self.assertFalse(failure["external_upload_performed"])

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

    def test_v23_preserves_every_source_and_derivation_identity(self):
        predecessor_plan = self.predecessor["acquisition_plan"]
        current_plan = self.recipe["acquisition_plan"]
        self.assertEqual(current_plan["literal_rows"], predecessor_plan["literal_rows"])
        self.assertEqual(
            current_plan["derivation_rules"], predecessor_plan["derivation_rules"]
        )
        self.assertEqual(self.recipe["command_rows"], self.predecessor["command_rows"])
        self.assertEqual(self.recipe["test_rows"], self.predecessor["test_rows"])
        self.assertEqual(self.recipe["lane_rows"], self.predecessor["lane_rows"])

    def test_only_capture_consumers_move_to_v9_recipe_role(self):
        recipe_roles = {
            row["ordinal"]: {
                item["schema_role"]
                for collection in ("inputs", "outputs")
                for item in row[collection]
                if item["object_kind"] == "RECIPE"
            }
            for row in self.registry["rows"]
        }
        self.assertEqual(recipe_roles[1], {"native-bootstrap-recipe.v2"})
        self.assertEqual(recipe_roles[2], {"native-bootstrap-recipe.v9"})
        self.assertEqual(recipe_roles[11], {"native-bootstrap-recipe.v2"})
        self.assertEqual(recipe_roles[14], {"native-bootstrap-recipe.v9"})

    def test_active_identities_and_destination_set_are_exact(self):
        self.assertEqual(self.recipe["decision_id"], self.module.DECISION)
        self.assertEqual(
            self.recipe["recipe_id"],
            "dfbe9029adac48d1a9ffba6869d2306b667a6ec23ca8fcb0d18bca2433a8b326",
        )
        self.assertEqual(
            self.registry["registry_id"],
            "104b48dc9813648fbef20d27f228bd5e97f317bc1882e4974f0021d0dac167ab",
        )
        self.assertEqual(
            self.registry["rows"][2]["row_id"],
            "9b0ded5a8b177fbd3b086f5c0384b75be922175cca19080379ad361bcf59fc75",
        )
        self.assertEqual(
            self.registry["rows"][14]["row_id"],
            "2b219d39b443bc292bbf72241a7da045dcae9c1239ff469d1507d4902c660210",
        )
        self.assertEqual(
            self.module.destination_set(self.recipe),
            "182dcdd6f378e5fa030e07f361d5a9f0ad5a38bf05b807a9768375718128f8e8",
        )


if __name__ == "__main__":
    unittest.main()
