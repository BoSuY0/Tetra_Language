#!/usr/bin/env python3
"""Bounded successor checks for source-row absence unions."""

from __future__ import annotations

import hashlib
import json
from pathlib import Path
import unittest


ROOT = Path(__file__).resolve().parents[3]
V9 = ROOT / "docs/architecture/native_toolchain_capsule_v9.md"
V10 = ROOT / "docs/architecture/native_toolchain_capsule_v10.md"
FREEZE = ROOT / "docs/architecture/ARCHITECTURE_FREEZE.md"
SCHEMAS = ROOT / "docs/contracts/release"
V9_SHA256 = "ffd342bd597cd88029debcb8563a04d21328c0c88e3ec25de4181a73bdc49011"
V10_SHA256 = "42cccf9b04ab9fedb098902b168c9a8c02b5d3007dc7f3fd350f742378f0ea28"


class NativeToolchainV10SuccessorTest(unittest.TestCase):
    def test_v9_is_immutable_and_v10_is_exact_successor(self):
        self.assertEqual(hashlib.sha256(V9.read_bytes()).hexdigest(), V9_SHA256)
        self.assertEqual(hashlib.sha256(V10.read_bytes()).hexdigest(), V10_SHA256)
        text = V10.read_text(encoding="utf-8")
        self.assertIn("Decision ID: `TD-010F-A8-PRODUCT-CAPSULE-V10`", text)
        self.assertIn(f"Parent SHA-256: `{V9_SHA256}`", text)

    def test_source_row_schema_encodes_coupled_absence_arms(self):
        schema = json.loads((SCHEMAS / "native-bootstrap-source-row.v2.schema.json").read_text())
        properties = schema["properties"]
        self.assertEqual(properties["selected_row_size"]["oneOf"][0], {"type": "null"})
        self.assertEqual(properties["selected_row_sha256"]["oneOf"][0], {"type": "null"})
        self.assertEqual(properties["index_path"]["oneOf"][0], {"const": ""})
        self.assertEqual(properties["vcs_repository"]["oneOf"][0], {"const": ""})
        for key in ("tag_object", "peeled_commit", "tree"):
            self.assertEqual(properties[key]["oneOf"][0], {"const": ""})
        self.assertEqual(len(schema["allOf"]), 4)

    def test_signer_free_object_and_freeze_select_v11_successor(self):
        schema = json.loads((SCHEMAS / "authentication-object.v1.schema.json").read_text())
        self.assertEqual(schema["properties"]["signer_fingerprint"]["minLength"], 0)
        freeze = FREEZE.read_text(encoding="utf-8")
        block = freeze.split("### T1 — native toolchain", 1)[1].split(
            "### R1 — packaging and release", 1
        )[0]
        self.assertIn("docs/architecture/native_toolchain_capsule_v13.md", block)
        self.assertNotIn("docs/architecture/native_toolchain_capsule_v10.md", block)
        self.assertNotIn("docs/architecture/native_toolchain_capsule_v9.md", block)


if __name__ == "__main__":
    unittest.main()
