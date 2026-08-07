#!/usr/bin/env python3
"""Bounded successor checks for the V12 live-bootstrap mirror repair."""

from __future__ import annotations

import hashlib
from pathlib import Path
import unittest


ROOT = Path(__file__).resolve().parents[3]
V11 = ROOT / "docs/architecture/native_toolchain_capsule_v11.md"
V12 = ROOT / "docs/architecture/native_toolchain_capsule_v12.md"
FREEZE = ROOT / "docs/architecture/ARCHITECTURE_FREEZE.md"
LEDGER = ROOT / "docs/release/v1_0/technical_decision_ledger.md"
V11_SHA256 = "b196a9f23abb1c9c5e8e954087939981cc3a67b362bbdb00c173680e5e814aaf"


class NativeToolchainV12SuccessorTest(unittest.TestCase):
    def test_v11_is_immutable_and_v12_closes_mirror_counterexample(self):
        self.assertEqual(hashlib.sha256(V11.read_bytes()).hexdigest(), V11_SHA256)
        text = V12.read_text(encoding="utf-8")
        for required in (
            "Decision ID: `TD-010F-A8-PRODUCT-CAPSULE-V12`",
            f"Parent SHA-256: `{V11_SHA256}`",
            "mirror_origin=https://live-bootstrap.stikonas.eu",
            "mirror_policy=EXACT_HTTPS_CONTENT_MIRROR_V1",
            "exactly 283 rows",
            "No HTTP acquisition",
        ):
            self.assertIn(required, text)
        t1 = FREEZE.read_text(encoding="utf-8").split(
            "### T1 — native toolchain", 1
        )[1].split("### R1 — packaging and release", 1)[0]
        self.assertIn("docs/architecture/native_toolchain_capsule_v14.md", t1)
        self.assertNotIn("docs/architecture/native_toolchain_capsule_v11.md", t1)
        self.assertIn(
            "## TD-030 — Native Toolchain V12 exact live-bootstrap content mirror",
            LEDGER.read_text(encoding="utf-8"),
        )


if __name__ == "__main__":
    unittest.main()
