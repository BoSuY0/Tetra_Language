#!/usr/bin/env python3
"""Bounded successor checks for the V13 OpenPGP authority repair."""

from __future__ import annotations

import hashlib
from pathlib import Path
import unittest


ROOT = Path(__file__).resolve().parents[3]
V12 = ROOT / "docs/architecture/native_toolchain_capsule_v12.md"
V13 = ROOT / "docs/architecture/native_toolchain_capsule_v13.md"
FREEZE = ROOT / "docs/architecture/ARCHITECTURE_FREEZE.md"
LEDGER = ROOT / "docs/release/v1_0/technical_decision_ledger.md"
V12_SHA256 = "0d3030298f17c5fbe34eb962c53394cc749d8b0f650ae8b78b0cbbd3ff85c7d5"


class NativeToolchainV13SuccessorTest(unittest.TestCase):
    def test_v12_is_immutable_and_v13_closes_openpgp_counterexample(self):
        self.assertEqual(hashlib.sha256(V12.read_bytes()).hexdigest(), V12_SHA256)
        text = V13.read_text(encoding="utf-8")
        for required in (
            "Decision ID: `TD-010F-A8-PRODUCT-CAPSULE-V13`",
            f"Parent SHA-256: `{V12_SHA256}`",
            "OPENPGP_THRESHOLD_2_SIGNED_INDEX_V1",
            "https://keys.openpgp.org",
            "abd27810314816128f5a246f111bed8b016e0dc32be35beebd307afe49c746d2",
            "0ce28d0b02f2e36286be047e1c76558421c8b6324f729462a753cf6cb20fe368",
            "dc7248ab0846553112af0b21221bab3ac88b5baf1287f7ede8c36aac5e1fabb0",
            "c4b5a174b7630982839d63ab10ae64fa10acc3956fdb4dcbcc0fa704c7e9e9dd",
        ):
            self.assertIn(required, text)
        t1 = FREEZE.read_text(encoding="utf-8").split(
            "### T1 — native toolchain", 1
        )[1].split("### R1 — packaging and release", 1)[0]
        self.assertIn("docs/architecture/native_toolchain_capsule_v13.md", t1)
        self.assertNotIn("docs/architecture/native_toolchain_capsule_v12.md", t1)
        self.assertIn(
            "## TD-031 — Native Toolchain V13 exact OpenPGP authority separation",
            LEDGER.read_text(encoding="utf-8"),
        )


if __name__ == "__main__":
    unittest.main()
