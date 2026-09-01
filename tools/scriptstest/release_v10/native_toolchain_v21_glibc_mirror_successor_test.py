#!/usr/bin/env python3
"""Native V21 glibc smart-HTTP mirror successor checks."""

from __future__ import annotations

import hashlib
import importlib.util
import json
from pathlib import Path
import sys
import unittest


ROOT = Path(__file__).resolve().parents[3]
MODULE = ROOT / "scripts/release/v1_0/native_toolchain_v21_source_capture.py"
V20 = ROOT / "docs/architecture/native_toolchain_capsule_v20.md"
V21 = ROOT / "docs/architecture/native_toolchain_capsule_v21.md"
FAILURE = ROOT / (
    "reports/v1_0/provenance/native-toolchain-v20/failed-attempts/"
    "HOST_I-V122-1779bb04-failure.json"
)
V20_SHA256 = "d03e45ac0137e733d6e51acc074dae98bb91c442cf32ed1708beecf3e4b6f605"
FAILURE_SHA256 = "e52c875a841d3d206e5654ff956e9ce707d66073cd512442f3f7a0a8ec877b78"


def load_module():
    script_dir = str(MODULE.parent)
    if script_dir not in sys.path:
        sys.path.insert(0, script_dir)
    spec = importlib.util.spec_from_file_location(
        "native_toolchain_v21_source_capture", MODULE
    )
    if spec is None or spec.loader is None:
        raise AssertionError("Native V21 source-capture renderer is unavailable")
    module = importlib.util.module_from_spec(spec)
    sys.modules[spec.name] = module
    spec.loader.exec_module(module)
    return module


class NativeToolchainV21GlibcMirrorSuccessorTest(unittest.TestCase):
    @classmethod
    def setUpClass(cls):
        cls.module = load_module()
        cls.outputs = cls.module.render(ROOT)
        cls.recipe = json.loads(cls.outputs[cls.module.RECIPE])
        cls.registry = json.loads(cls.outputs[cls.module.REGISTRY])
        cls.predecessor = json.loads((ROOT / cls.module.PREDECESSOR_RECIPE).read_bytes())

    def test_predecessor_failure_and_authority_parent_are_frozen(self):
        self.assertEqual(hashlib.sha256(V20.read_bytes()).hexdigest(), V20_SHA256)
        self.assertEqual(hashlib.sha256(FAILURE.read_bytes()).hexdigest(), FAILURE_SHA256)
        self.assertEqual(
            hashlib.sha256((ROOT / self.module.PREDECESSOR_RECIPE).read_bytes()).hexdigest(),
            self.module.PREDECESSOR_RECIPE_SHA256,
        )
        self.assertEqual(
            hashlib.sha256((ROOT / self.module.PREDECESSOR_REGISTRY).read_bytes()).hexdigest(),
            self.module.PREDECESSOR_REGISTRY_SHA256,
        )
        authority = V21.read_text(encoding="utf-8")
        self.assertIn("Decision ID: `TD-010F-A8-PRODUCT-CAPSULE-V21`", authority)
        self.assertIn(f"Parent SHA-256: `{V20_SHA256}`", authority)
        self.assertIn(f"`{FAILURE_SHA256}`", authority)

    def test_v122_failure_is_consumed_and_not_retried(self):
        failure = json.loads(FAILURE.read_bytes())
        self.assertEqual(failure["failure_class"], "SOURCE_SIGNATURE_INVALID")
        self.assertIn("status code: 429", failure["failure_message"])
        self.assertTrue(failure["network_capture_started"])
        self.assertTrue(failure["receipt_consumed"])
        self.assertFalse(failure["retry_performed"])
        self.assertEqual(failure["http_response_set_bytes"], 0)
        self.assertEqual(failure["cas_regular_file_count"], 0)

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

    def test_glibc_mirror_preserves_frozen_vcs_and_archive_identity(self):
        predecessor = next(
            row for row in self.predecessor["acquisition_plan"]["literal_rows"]
            if row["source_id"] == self.module.GLIBC_SOURCE_ID
        )
        glibc = next(
            row for row in self.recipe["acquisition_plan"]["literal_rows"]
            if row["source_id"] == self.module.GLIBC_SOURCE_ID
        )
        self.assertEqual(predecessor["vcs_repository"], "https://sourceware.org/git/glibc.git")
        self.assertEqual(glibc["vcs_repository"], "https://github.com/bminor/glibc.git")
        self.assertEqual(glibc["initial_origin"], "https://github.com")
        self.assertEqual(glibc["initial_path"], "/bminor/glibc.git")
        self.assertEqual(glibc["terminal_host"], "github.com")
        self.assertEqual(glibc["terminal_path"], "/bminor/glibc.git")
        for key in (
            "source_id", "tag_object", "vcs_ref", "peeled_commit", "tree",
            "sha256", "expected_size", "filename", "version",
        ):
            self.assertEqual(glibc[key], predecessor[key], key)

    def test_only_capture_consumers_move_to_v7_recipe_role(self):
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
        self.assertEqual(recipe_roles[2], {"native-bootstrap-recipe.v7"})
        self.assertEqual(recipe_roles[11], {"native-bootstrap-recipe.v2"})
        self.assertEqual(recipe_roles[14], {"native-bootstrap-recipe.v7"})

    def test_active_identities_and_destination_set_are_exact(self):
        self.assertEqual(self.recipe["decision_id"], self.module.DECISION)
        self.assertEqual(
            self.recipe["recipe_id"],
            "9fbf2cf5f48909ffc105a85ed80c8350c97c2b68181635a83c7ff7f52e288f23",
        )
        self.assertEqual(
            self.registry["registry_id"],
            "56f93c6d239b9d13799a5e44cd6d716dd3b586a65153e72be501db247b72f8ca",
        )
        self.assertEqual(
            self.registry["rows"][2]["row_id"],
            "0338dd6d268f67421ce619c48484fc2a893da29041249ea99a90d830c63dfe84",
        )
        self.assertEqual(
            self.registry["rows"][14]["row_id"],
            "e60fdd8e73c1d81bd9fd4064721fc3988bbd8d92f1599d383048812283003b7e",
        )
        self.assertEqual(
            self.module.destination_set(self.recipe),
            "b8594d76effbe30096c53146ccf6153750fb30d3f1c44da367516004d6ba5b7d",
        )


if __name__ == "__main__":
    unittest.main()
