#!/usr/bin/env python3
"""Successor checks for contextual in-root Rust symlink targets."""

from __future__ import annotations

import hashlib
from pathlib import Path
import unittest


ROOT = Path(__file__).resolve().parents[3]
V5 = ROOT / "docs/architecture/native_toolchain_capsule_v5.md"
V6 = ROOT / "docs/architecture/native_toolchain_capsule_v6.md"
FREEZE = ROOT / "docs/architecture/ARCHITECTURE_FREEZE.md"
LEDGER = ROOT / "docs/release/v1_0/technical_decision_ledger.md"
V5_SHA256 = "7f229a62964568b65aa10cc4afea969dd30d33d01c84fe0f1ae167e88ac86db3"
V6_SHA256 = "1928ddf48802f3022de69bb98ad4a7543a1b4fc87b400fb83940c27af459e0cb"


class NativeToolchainV6SuccessorTest(unittest.TestCase):
    def test_v5_is_immutable_and_v6_closes_link_counterexample(self):
        self.assertEqual(hashlib.sha256(V5.read_bytes()).hexdigest(), V5_SHA256)
        self.assertEqual(hashlib.sha256(V6.read_bytes()).hexdigest(), V6_SHA256)
        text = V6.read_text(encoding="utf-8")
        for required in (
            "Decision ID: `TD-010F-A8-PRODUCT-CAPSULE-V6`",
            f"Parent SHA-256: `{V5_SHA256}`",
            "Exactly 134 raw targets contain `..`",
            "zero are absolute",
            "94 directories and 54 regular files",
            "RUST_1_97_1_SOURCE_V2",
            "link_target=../../LICENSE-APACHE",
            "resolved=src/tools/cargo/LICENSE-APACHE",
        ):
            self.assertIn(required, text)

    def test_freeze_and_ledger_select_only_v6(self):
        freeze = FREEZE.read_text(encoding="utf-8")
        t1 = freeze.split("### T1 — native toolchain", 1)[1].split(
            "### R1 — packaging and release", 1
        )[0]
        self.assertIn("docs/architecture/native_toolchain_capsule_v11.md", t1)
        self.assertNotIn("docs/architecture/native_toolchain_capsule_v6.md", t1)
        ledger = LEDGER.read_text(encoding="utf-8")
        self.assertIn("## TD-024 — Native Toolchain V6 contextual symlink targets", ledger)
        self.assertIn(V6_SHA256, ledger)


if __name__ == "__main__":
    unittest.main()
