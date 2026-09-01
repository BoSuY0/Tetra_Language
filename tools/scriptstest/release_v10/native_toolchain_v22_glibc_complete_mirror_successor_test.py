#!/usr/bin/env python3
"""Native V22 complete glibc smart-HTTP mirror successor checks."""

from __future__ import annotations

import hashlib
import importlib.util
import json
from pathlib import Path
import sys
import unittest


ROOT = Path(__file__).resolve().parents[3]
MODULE = ROOT / "scripts/release/v1_0/native_toolchain_v22_source_capture.py"
V21 = ROOT / "docs/architecture/native_toolchain_capsule_v21.md"
V22 = ROOT / "docs/architecture/native_toolchain_capsule_v22.md"
FAILURE = ROOT / (
    "reports/v1_0/provenance/native-toolchain-v21/failed-attempts/"
    "HOST_I-V123-3cc995ff-failure.json"
)
DIAGNOSTIC = ROOT / (
    "reports/v1_0/provenance/native-toolchain-v21/diagnostics/"
    "glibc-smart-http-mirror-v124.v1.json"
)
V21_SHA256 = "beb8a988d075b5309373e8b36544fb2ccbf349a185369761857c5de3096b74c1"
FAILURE_SHA256 = "576a756ad48b3d52b99dc644348dfb8a53423188952bb94d9b12a3cf85841ae7"
DIAGNOSTIC_SHA256 = "17fa99e32d2a4a254ea80794c7523914a201e317b61fac162cc0a97ec12e96d0"


def load_module():
    script_dir = str(MODULE.parent)
    if script_dir not in sys.path:
        sys.path.insert(0, script_dir)
    spec = importlib.util.spec_from_file_location(
        "native_toolchain_v22_source_capture", MODULE
    )
    if spec is None or spec.loader is None:
        raise AssertionError("Native V22 source-capture renderer is unavailable")
    module = importlib.util.module_from_spec(spec)
    sys.modules[spec.name] = module
    spec.loader.exec_module(module)
    return module


class NativeToolchainV22GlibcCompleteMirrorSuccessorTest(unittest.TestCase):
    @classmethod
    def setUpClass(cls):
        cls.module = load_module()
        cls.outputs = cls.module.render(ROOT)
        cls.recipe = json.loads(cls.outputs[cls.module.RECIPE])
        cls.registry = json.loads(cls.outputs[cls.module.REGISTRY])
        cls.predecessor = json.loads((ROOT / cls.module.PREDECESSOR_RECIPE).read_bytes())

    def test_predecessor_failure_diagnostic_and_authority_are_frozen(self):
        self.assertEqual(hashlib.sha256(V21.read_bytes()).hexdigest(), V21_SHA256)
        self.assertEqual(hashlib.sha256(FAILURE.read_bytes()).hexdigest(), FAILURE_SHA256)
        self.assertEqual(
            hashlib.sha256(DIAGNOSTIC.read_bytes()).hexdigest(), DIAGNOSTIC_SHA256
        )
        self.assertEqual(
            hashlib.sha256((ROOT / self.module.PREDECESSOR_RECIPE).read_bytes()).hexdigest(),
            self.module.PREDECESSOR_RECIPE_SHA256,
        )
        self.assertEqual(
            hashlib.sha256((ROOT / self.module.PREDECESSOR_REGISTRY).read_bytes()).hexdigest(),
            self.module.PREDECESSOR_REGISTRY_SHA256,
        )
        authority = V22.read_text(encoding="utf-8")
        self.assertIn("Decision ID: `TD-010F-A8-PRODUCT-CAPSULE-V22`", authority)
        self.assertIn(f"Parent SHA-256: `{V21_SHA256}`", authority)
        self.assertIn(f"`{FAILURE_SHA256}`", authority)
        self.assertIn(f"`{DIAGNOSTIC_SHA256}`", authority)

    def test_v123_failure_is_consumed_and_not_retried(self):
        failure = json.loads(FAILURE.read_bytes())
        self.assertEqual(failure["failure_class"], "SOURCE_SIGNATURE_INVALID")
        self.assertIn("not our ref 1c9988e", failure["failure_message"])
        self.assertTrue(failure["network_capture_started"])
        self.assertTrue(failure["receipt_consumed"])
        self.assertFalse(failure["retry_performed"])
        self.assertEqual(failure["http_response_set_bytes"], 0)
        self.assertEqual(failure["cas_regular_file_count"], 0)

    def test_diagnostic_is_not_promotion_evidence(self):
        diagnostic = json.loads(DIAGNOSTIC.read_bytes())
        self.assertEqual(diagnostic["purpose"], "REPAIR_DIAGNOSIS_ONLY")
        self.assertFalse(diagnostic["qualification_evidence"])
        self.assertFalse(diagnostic["promotion_evidence"])
        self.assertFalse(diagnostic["receipt_present"])
        self.assertEqual(
            diagnostic["selected_successor_transport"],
            "https://gitlab.com/x86-glibc/glibc.git",
        )
        self.assertEqual(len(diagnostic["observations"]), 6)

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

    def test_complete_mirror_preserves_frozen_vcs_and_archive_identity(self):
        predecessor = next(
            row for row in self.predecessor["acquisition_plan"]["literal_rows"]
            if row["source_id"] == self.module.GLIBC_SOURCE_ID
        )
        glibc = next(
            row for row in self.recipe["acquisition_plan"]["literal_rows"]
            if row["source_id"] == self.module.GLIBC_SOURCE_ID
        )
        self.assertEqual(predecessor["vcs_repository"], "https://github.com/bminor/glibc.git")
        self.assertEqual(glibc["vcs_repository"], "https://gitlab.com/x86-glibc/glibc.git")
        self.assertEqual(glibc["initial_origin"], "https://gitlab.com")
        self.assertEqual(glibc["initial_path"], "/x86-glibc/glibc.git")
        self.assertEqual(glibc["terminal_host"], "gitlab.com")
        self.assertEqual(glibc["terminal_path"], "/x86-glibc/glibc.git")
        for key in (
            "source_id", "tag_object", "vcs_ref", "peeled_commit", "tree",
            "sha256", "expected_size", "filename", "version",
        ):
            self.assertEqual(glibc[key], predecessor[key], key)

    def test_only_capture_consumers_move_to_v8_recipe_role(self):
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
        self.assertEqual(recipe_roles[2], {"native-bootstrap-recipe.v8"})
        self.assertEqual(recipe_roles[11], {"native-bootstrap-recipe.v2"})
        self.assertEqual(recipe_roles[14], {"native-bootstrap-recipe.v8"})

    def test_active_identities_and_destination_set_are_exact(self):
        self.assertEqual(self.recipe["decision_id"], self.module.DECISION)
        self.assertEqual(
            self.recipe["recipe_id"],
            "d2771200550f3d1011f737fe7fe568d7c89244884fd03d3f339a6adf4b2ba33f",
        )
        self.assertEqual(
            self.registry["registry_id"],
            "c51d1738a1ff8c47c09b1dadc380e48a3f73aece242799b8e6563060f42498a9",
        )
        self.assertEqual(
            self.registry["rows"][2]["row_id"],
            "957112cbb380597bee0203f6b258c2d2732c6862a6a305a22ed8a46e4b9d3950",
        )
        self.assertEqual(
            self.registry["rows"][14]["row_id"],
            "13ed5125b850a5c7ada816ec50b11769f556299891f81dc5bd712ae3ccce8860",
        )
        self.assertEqual(
            self.module.destination_set(self.recipe),
            "dec5d658f402883fd9339fe702168f6c126a0451d36f45cea82480015181c8e5",
        )


if __name__ == "__main__":
    unittest.main()
