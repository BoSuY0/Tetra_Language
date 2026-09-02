#!/usr/bin/env python3
"""Native V18 source-capture repair successor checks."""

from __future__ import annotations

import hashlib
import importlib.util
import json
from pathlib import Path
import sys
import unittest


ROOT = Path(__file__).resolve().parents[3]
MODULE = ROOT / "scripts/release/v1_0/native_toolchain_v18_source_capture.py"
V17 = ROOT / "docs/architecture/native_toolchain_capsule_v17.md"
V18 = ROOT / "docs/architecture/native_toolchain_capsule_v18.md"
V17_SHA256 = "47efc5f506adfac45c022e075e5240a86014beb4d4d16c8062e869fbfa68db9e"


def load_module():
    script_dir = str(MODULE.parent)
    if script_dir not in sys.path:
        sys.path.insert(0, script_dir)
    spec = importlib.util.spec_from_file_location(
        "native_toolchain_v18_source_capture", MODULE
    )
    if spec is None or spec.loader is None:
        raise AssertionError("Native V18 source-capture renderer is unavailable")
    module = importlib.util.module_from_spec(spec)
    sys.modules[spec.name] = module
    spec.loader.exec_module(module)
    return module


class NativeToolchainV18SourceCaptureSuccessorTest(unittest.TestCase):
    @classmethod
    def setUpClass(cls):
        cls.module = load_module()
        cls.outputs = cls.module.render(ROOT)
        cls.recipe = json.loads(cls.outputs[cls.module.RECIPE])
        cls.registry = json.loads(cls.outputs[cls.module.REGISTRY])

    def test_predecessors_and_authority_parent_are_frozen(self):
        self.assertEqual(
            hashlib.sha256((ROOT / self.module.PREDECESSOR_RECIPE).read_bytes()).hexdigest(),
            self.module.PREDECESSOR_RECIPE_SHA256,
        )
        self.assertEqual(
            hashlib.sha256((ROOT / self.module.PREDECESSOR_REGISTRY).read_bytes()).hexdigest(),
            self.module.PREDECESSOR_REGISTRY_SHA256,
        )
        self.assertEqual(hashlib.sha256(V17.read_bytes()).hexdigest(), V17_SHA256)
        authority = V18.read_text(encoding="utf-8")
        self.assertIn("Decision ID: `TD-010F-A8-PRODUCT-CAPSULE-V18`", authority)
        self.assertIn(f"Parent SHA-256: `{V17_SHA256}`", authority)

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

    def test_recipe_binds_exact_debian_snapshot_redirects(self):
        rows = {
            row["source_id"]: row
            for row in self.recipe["acquisition_plan"]["literal_rows"]
        }
        for source_id, (filename, initial_path, terminal_path) in self.module.DEBIAN_ROWS.items():
            row = rows[source_id]
            self.assertEqual(row["filename"], filename)
            self.assertEqual(row["initial_path"], initial_path)
            self.assertEqual(row["terminal_path"], terminal_path)
            self.assertEqual(row["redirect_count"], 1)
            self.assertEqual(row["redirects"][0]["status"], 302)
            self.assertEqual(row["redirects"][0]["destination_path"], terminal_path)
        rule = next(
            row
            for row in self.recipe["acquisition_plan"]["derivation_rules"]
            if row["kind"] == "DEBIAN_SIGNED_DEPENDENCY_CLOSURE_V1"
        )
        self.assertIn("inrelease_redirect_status=302", rule["parameters"])
        self.assertIn(
            "inrelease_terminal_path=" + self.module.INRELEASE_TERMINAL,
            rule["parameters"],
        )

    def test_only_capture_consumers_move_to_v5_recipe_role(self):
        roles = {
            row["ordinal"]: {
                item["schema_role"]
                for item in row["inputs"]
                if item["object_kind"] == "RECIPE"
            }
            for row in self.registry["rows"]
        }
        self.assertEqual(roles[1], {"native-bootstrap-recipe.v2"})
        self.assertEqual(roles[2], {"native-bootstrap-recipe.v5"})
        self.assertEqual(roles[11], {"native-bootstrap-recipe.v2"})
        self.assertEqual(roles[14], {"native-bootstrap-recipe.v5"})

    def test_active_identities_and_destination_set_are_exact(self):
        self.assertEqual(self.recipe["decision_id"], self.module.DECISION)
        self.assertEqual(
            self.recipe["recipe_id"],
            "f3ec2ce10a21d1e80e1ded9ca3c312f7788a2ff44a436f0d63d43ff90896c35c",
        )
        self.assertEqual(
            self.registry["registry_id"],
            "8e64b15157270b3efcafbd865fdd8107252a581f76c29d1eb3c9a1107a53a669",
        )
        self.assertEqual(
            self.module.destination_set(self.recipe),
            "80d2154ebca24b6ccd5e0515c6d258bc13d34b59c0c6386e81e5cd33ad6427db",
        )


if __name__ == "__main__":
    unittest.main()
