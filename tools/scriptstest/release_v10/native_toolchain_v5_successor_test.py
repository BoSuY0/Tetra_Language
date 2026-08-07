#!/usr/bin/env python3
"""Bounded successor checks for exact Rust casefold and root-row repair."""

from __future__ import annotations

import hashlib
import json
from pathlib import Path
import unittest


ROOT = Path(__file__).resolve().parents[3]
V4 = ROOT / "docs/architecture/native_toolchain_capsule_v4.md"
V5 = ROOT / "docs/architecture/native_toolchain_capsule_v5.md"
FREEZE = ROOT / "docs/architecture/ARCHITECTURE_FREEZE.md"
LEDGER = ROOT / "docs/release/v1_0/technical_decision_ledger.md"
V4_SHA256 = "3e299a5c6470e188d7822452f38c123612bb293e0c2857a0839b76bc1fdd935d"
V5_SHA256 = "7f229a62964568b65aa10cc4afea969dd30d33d01c84fe0f1ae167e88ac86db3"
PAIR_SHA256 = "dbab6c15eb7718bf6900b5b0a64fc322f947f72209bde0248860aa212a3e8a4b"
PAIRS = [
    ["src/tools/rustfmt/tests/source/reorder_modules/ABCD", "src/tools/rustfmt/tests/source/reorder_modules/abcd"],
    ["src/tools/rustfmt/tests/source/reorder_modules/ZYXW", "src/tools/rustfmt/tests/source/reorder_modules/zyxw"],
    ["src/tools/rustfmt/tests/target/reorder_modules/ABCD", "src/tools/rustfmt/tests/target/reorder_modules/abcd"],
    ["src/tools/rustfmt/tests/target/reorder_modules/ZYXW", "src/tools/rustfmt/tests/target/reorder_modules/zyxw"],
    ["vendor/windows-sys-0.61.0/README.md", "vendor/windows-sys-0.61.0/readme.md"],
    ["vendor/windows-link-0.2.0/README.md", "vendor/windows-link-0.2.0/readme.md"],
    ["src/tools/rustfmt/tests/source/reorder_modules/ABCD/mod.rs", "src/tools/rustfmt/tests/source/reorder_modules/abcd/mod.rs"],
    ["src/tools/rustfmt/tests/target/reorder_modules/ABCD/mod.rs", "src/tools/rustfmt/tests/target/reorder_modules/abcd/mod.rs"],
    ["src/tools/rustfmt/tests/source/reorder_modules/ZYXW/mod.rs", "src/tools/rustfmt/tests/source/reorder_modules/zyxw/mod.rs"],
    ["src/tools/rustfmt/tests/target/reorder_modules/ZYXW/mod.rs", "src/tools/rustfmt/tests/target/reorder_modules/zyxw/mod.rs"],
]


class NativeToolchainV5SuccessorTest(unittest.TestCase):
    def test_v4_is_immutable_and_v5_closes_exact_counterexamples(self):
        self.assertEqual(hashlib.sha256(V4.read_bytes()).hexdigest(), V4_SHA256)
        self.assertEqual(hashlib.sha256(V5.read_bytes()).hexdigest(), V5_SHA256)
        text = V5.read_text(encoding="utf-8")
        self.assertIn("Decision ID: `TD-010F-A8-PRODUCT-CAPSULE-V5`", text)
        self.assertIn(f"Parent SHA-256: `{V4_SHA256}`", text)
        self.assertIn("RUST_1_97_1_SOURCE_V2", text)
        self.assertIn("path `.`", text)
        self.assertIn(PAIR_SHA256, text)
        for left, right in PAIRS:
            self.assertIn(f"{left} | {right}", text)
        payload = json.dumps(PAIRS, sort_keys=True, separators=(",", ":")).encode()
        self.assertEqual(hashlib.sha256(payload).hexdigest(), PAIR_SHA256)

    def test_freeze_and_ledger_select_only_v5(self):
        freeze = FREEZE.read_text(encoding="utf-8")
        t1 = freeze.split("### T1 — native toolchain", 1)[1].split(
            "### R1 — packaging and release", 1
        )[0]
        self.assertIn("docs/architecture/native_toolchain_capsule_v14.md", t1)
        self.assertNotIn("docs/architecture/native_toolchain_capsule_v5.md", t1)
        ledger = LEDGER.read_text(encoding="utf-8")
        self.assertIn("## TD-023 — Native Toolchain V5 exact collision and root-row profile", ledger)
        self.assertIn(V5_SHA256, ledger)
        self.assertIn(PAIR_SHA256, ledger)


if __name__ == "__main__":
    unittest.main()
