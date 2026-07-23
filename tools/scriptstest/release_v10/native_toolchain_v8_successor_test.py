#!/usr/bin/env python3
"""Bounded successor tests for the exact Rust vendored-closure profile."""

from __future__ import annotations

import hashlib
import json
from pathlib import Path
import unittest


ROOT = Path(__file__).resolve().parents[3]
V7 = ROOT / "docs/architecture/native_toolchain_capsule_v7.md"
V8 = ROOT / "docs/architecture/native_toolchain_capsule_v8.md"
FREEZE = ROOT / "docs/architecture/ARCHITECTURE_FREEZE.md"
LEDGER = ROOT / "docs/release/v1_0/technical_decision_ledger.md"
SCHEMAS = ROOT / "docs/contracts/release"
REGISTRY = ROOT / "docs/release/v1_0/native-command-source-registry.v1.json"
V7_SHA256 = "8e1eb2d05c96b390f6024215cf28df2ec603b82e22d5eddb2ff8af6631239b0d"
V8_SHA256 = "054e066cae1bb905b8e4794936517921952b16f13a6db2869d0a98993a96b2a5"


class NativeToolchainV8SuccessorTest(unittest.TestCase):
    def test_v7_is_immutable_and_v8_closes_exact_vendor_counterexamples(self):
        self.assertEqual(hashlib.sha256(V7.read_bytes()).hexdigest(), V7_SHA256)
        self.assertEqual(hashlib.sha256(V8.read_bytes()).hexdigest(), V8_SHA256)
        text = V8.read_text(encoding="utf-8")
        for required in (
            "Decision ID: `TD-010F-A8-PRODUCT-CAPSULE-V8`",
            f"Parent SHA-256: `{V7_SHA256}`",
            "package_count=1975",
            "build_script_count=312",
            "checksum_count=118053",
            "patch_count=0",
            "forbidden_lookup_count=5",
            "2fc7d7e24420af6aaa8edb2d6d55e2311388b7ffb63674aaafd2deb1041f869f",
            "RUST_1_97_1_VENDOR_CLOSURE_V1",
        ):
            self.assertIn(required, text)

    def test_exact_schema_bounds_and_declaration_scalars(self):
        closure = json.loads(
            (SCHEMAS / "rust-vendored-closure.v1.schema.json").read_text()
        )["properties"]
        exact = {
            "package": 1975,
            "build_script": 312,
            "checksum": 118053,
            "patch": 0,
            "forbidden_lookup": 5,
        }
        plurals = {
            "package": "packages",
            "build_script": "build_scripts",
            "checksum": "checksums",
            "patch": "patches",
            "forbidden_lookup": "forbidden_lookups",
        }
        for stem, count in exact.items():
            self.assertEqual(closure[stem + "_count"]["const"], count)
            self.assertEqual(closure[plurals[stem]]["minItems"], count)
            self.assertEqual(closure[plurals[stem]]["maxItems"], count)

        build = json.loads(
            (SCHEMAS / "rust-build-script-row.v1.schema.json").read_text()
        )["properties"]
        for key in ("declared_inputs", "declared_outputs"):
            self.assertEqual(build[key]["items"]["type"], "string")

        checksum = json.loads(
            (SCHEMAS / "rust-vendor-checksum-row.v1.schema.json").read_text()
        )["properties"]
        self.assertEqual(checksum["cargo_checksum"], {
            "type": "string", "pattern": "^[0-9a-f]{64}$",
        })
        forbidden = json.loads(
            (SCHEMAS / "forbidden-lookup-row.v1.schema.json").read_text()
        )["properties"]
        self.assertEqual(forbidden["expected_errno"], {
            "type": "string", "enum": ["EACCES", "ENOENT"],
        })

    def test_registry_advances_only_outer_decision_authority(self):
        registry = json.loads(REGISTRY.read_text())
        self.assertEqual(registry["decision_id"], "TD-010F-A8-PRODUCT-CAPSULE-V13")
        row = registry["rows"][5]
        self.assertEqual(row["row_id"], "df2ea8638ae717c71855fadcaf5a9ed7b4ade584e15fb8f5ba8f7d106282be18")
        self.assertEqual(row["argv"][0]["argv"], [
            "tools/cmd/derive-rust-vendored-closure",
            "--source-tree-fd=3",
            "--tree-manifest-fd=4",
            "--cargo-lock-path=Cargo.lock",
            "--vendor-root=vendor",
            "--closure-fd=5",
            "--receipt-fd=6",
        ])

    def test_freeze_and_ledger_select_only_v8(self):
        freeze = FREEZE.read_text(encoding="utf-8")
        t1 = freeze.split("### T1 — native toolchain", 1)[1].split(
            "### R1 — packaging and release", 1
        )[0]
        self.assertIn("docs/architecture/native_toolchain_capsule_v13.md", t1)
        self.assertNotIn("docs/architecture/native_toolchain_capsule_v8.md", t1)
        ledger = LEDGER.read_text(encoding="utf-8")
        self.assertIn("## TD-026 — Native Toolchain V8 exact vendored closure", ledger)
        self.assertIn(V8_SHA256, ledger)


if __name__ == "__main__":
    unittest.main()
