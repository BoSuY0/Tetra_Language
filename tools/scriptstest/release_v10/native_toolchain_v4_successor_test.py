#!/usr/bin/env python3
"""Bounded successor checks for the Rust 1.97.1 archive-profile repair."""

from __future__ import annotations

import hashlib
from pathlib import Path
import unittest


ROOT = Path(__file__).resolve().parents[3]
V3 = ROOT / "docs/architecture/native_toolchain_capsule_v3.md"
V4 = ROOT / "docs/architecture/native_toolchain_capsule_v4.md"
FREEZE = ROOT / "docs/architecture/ARCHITECTURE_FREEZE.md"
LEDGER = ROOT / "docs/release/v1_0/technical_decision_ledger.md"
V3_SHA256 = "91d26921ffe945ed877abb7f44832d2ccd74a8ac5930880de77a445c14351694"


class NativeToolchainV4SuccessorTest(unittest.TestCase):
    def test_v3_is_immutable_and_v4_closes_the_exact_counterexample(self):
        self.assertEqual(hashlib.sha256(V3.read_bytes()).hexdigest(), V3_SHA256)
        self.assertTrue(V4.is_file())
        text = V4.read_text(encoding="utf-8")
        for required in (
            "Decision ID: `TD-010F-A8-PRODUCT-CAPSULE-V4`",
            f"Parent SHA-256: `{V3_SHA256}`",
            "RUST_1_97_1_SOURCE_V1",
            "entry_count=323914",
            "regular_count=281339",
            "directory_count=42427",
            "symlink_count=148",
            "hardlink_group_count=0",
            "path_list_sha256=a0e326ac8fb1bc5aefa7748c0dcb86b1bbb76fff72d007d5f66d6c155c63c02b",
            "archive_bytes=242787896",
            "archive_sha256=0ed06fdaffd4722a7702e0b4eebfafc897ab8f513e8e1b247cdd7e5c6df6ded2",
            "entry_cap=323914",
            "path_bytes=240",
            "one_file_bytes=2147483648",
            "expanded_bytes=34359738368",
            "--archive-profile=RUST_1_97_1_SOURCE_V1",
        ):
            self.assertIn(required, text)
        self.assertNotIn("redefine LARGE_SOURCE_V1", text)

    def test_freeze_and_ledger_select_only_v4_as_current_native_authority(self):
        freeze = FREEZE.read_text(encoding="utf-8")
        t1 = freeze.split("### T1 — native toolchain", 1)[1].split(
            "### R1 — packaging and release", 1
        )[0]
        self.assertIn("docs/architecture/native_toolchain_capsule_v14.md", t1)
        self.assertNotIn("docs/architecture/native_toolchain_capsule_v4.md", t1)
        ledger = LEDGER.read_text(encoding="utf-8")
        self.assertIn("## TD-022 — Native Toolchain V4 Rust archive profile", ledger)
        self.assertIn("TD-010F-A8-PRODUCT-CAPSULE-V4", ledger)
        self.assertIn(V3_SHA256, ledger)


if __name__ == "__main__":
    unittest.main()
