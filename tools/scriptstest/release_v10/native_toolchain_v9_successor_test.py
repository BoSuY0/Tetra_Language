#!/usr/bin/env python3
"""Bounded successor checks for the fd-only Native capture closure."""

from __future__ import annotations

import hashlib
import json
from pathlib import Path
import unittest


ROOT = Path(__file__).resolve().parents[3]
V8 = ROOT / "docs/architecture/native_toolchain_capsule_v8.md"
V9 = ROOT / "docs/architecture/native_toolchain_capsule_v9.md"
FREEZE = ROOT / "docs/architecture/ARCHITECTURE_FREEZE.md"
LEDGER = ROOT / "docs/release/v1_0/technical_decision_ledger.md"
SCHEMAS = ROOT / "docs/contracts/release"
REGISTRY = ROOT / "docs/release/v1_0/native-command-source-registry.v1.json"
V8_SHA256 = "054e066cae1bb905b8e4794936517921952b16f13a6db2869d0a98993a96b2a5"
V9_SHA256 = "ffd342bd597cd88029debcb8563a04d21328c0c88e3ec25de4181a73bdc49011"


class NativeToolchainV9SuccessorTest(unittest.TestCase):
    def test_v8_is_immutable_and_v9_closes_capture_inputs(self):
        self.assertEqual(hashlib.sha256(V8.read_bytes()).hexdigest(), V8_SHA256)
        self.assertEqual(hashlib.sha256(V9.read_bytes()).hexdigest(), V9_SHA256)
        text = V9.read_text(encoding="utf-8")
        for required in (
            "Decision ID: `TD-010F-A8-PRODUCT-CAPSULE-V9`",
            f"Parent SHA-256: `{V8_SHA256}`",
            "SourceCASV1",
            "HttpResponseSetV1",
            "extraction_manifest=null",
            "publish fd8 response set; publish",
            "fd7 receipt last",
        ):
            self.assertIn(required, text)

    def test_active_schemas_form_one_fd_only_success_closure(self):
        recipe = json.loads((SCHEMAS / "native-bootstrap-recipe.v2.schema.json").read_text())
        self.assertIn("generation", recipe["required"])
        self.assertIn("command_registry", recipe["required"])
        self.assertEqual(recipe["properties"]["source_rows"]["items"], {
            "$ref": "native-bootstrap-source-row.v2.schema.json"
        })
        self.assertEqual(recipe["properties"]["command_registry"], {
            "$ref": "native-command-source-registry.v1.schema.json"
        })
        source = json.loads((SCHEMAS / "capture-source-row.v1.schema.json").read_text())
        extraction = source["properties"]["extraction_manifest"]["oneOf"]
        self.assertEqual(extraction[0], {"type": "null"})
        self.assertEqual(extraction[1], {"$ref": "object-binding.v1.schema.json"})
        receipt = json.loads((SCHEMAS / "capture-receipt.v1.schema.json").read_text())
        self.assertEqual(receipt["properties"]["cas_root"], {
            "$ref": "object-binding.v1.schema.json"
        })
        self.assertIn("response_set_id", receipt["required"])
        for name, schema, key in (
            ("source-cas.v1.schema.json", "https://tetra-lang.org/schemas/release/source-cas.v1.schema.json", "cas_id"),
            ("http-response-set.v1.schema.json", "https://tetra-lang.org/schemas/release/http-response-set.v1.schema.json", "response_set_id"),
        ):
            value = json.loads((SCHEMAS / name).read_text())
            self.assertEqual(value["properties"]["schema"]["const"], schema)
            self.assertIn(key, value["required"])

    def test_registry_advances_outer_decision_without_row_drift(self):
        value = json.loads(REGISTRY.read_text())
        self.assertEqual(value["decision_id"], "TD-010F-A8-PRODUCT-CAPSULE-V9")
        row = value["rows"][2]
        self.assertEqual(row["row_id"], "6a467b34a5d3b38645d36a78c92c0bdf5e0dba0cf091f38669cde0bd6431bb56")
        self.assertEqual(row["fd_map"][0]["fd"], 3)
        self.assertEqual(row["fd_map"][-1]["fd"], 8)

    def test_freeze_and_ledger_select_only_v9(self):
        freeze = FREEZE.read_text(encoding="utf-8")
        t1 = freeze.split("### T1 — native toolchain", 1)[1].split(
            "### R1 — packaging and release", 1
        )[0]
        self.assertIn("docs/architecture/native_toolchain_capsule_v9.md", t1)
        self.assertNotIn("docs/architecture/native_toolchain_capsule_v8.md", t1)
        ledger = LEDGER.read_text(encoding="utf-8")
        self.assertIn("## TD-027 — Native Toolchain V9 fd-only capture closure", ledger)
        self.assertIn(V9_SHA256, ledger)


if __name__ == "__main__":
    unittest.main()
