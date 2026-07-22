#!/usr/bin/env python3
"""Bounded successor checks for the common DecisionId scalar repair."""

from __future__ import annotations

import hashlib
import json
from pathlib import Path
import re
import unittest


ROOT = Path(__file__).resolve().parents[3]
V6 = ROOT / "docs/architecture/native_toolchain_capsule_v6.md"
V7 = ROOT / "docs/architecture/native_toolchain_capsule_v7.md"
FREEZE = ROOT / "docs/architecture/ARCHITECTURE_FREEZE.md"
LEDGER = ROOT / "docs/release/v1_0/technical_decision_ledger.md"
V6_SHA256 = "1928ddf48802f3022de69bb98ad4a7543a1b4fc87b400fb83940c27af459e0cb"
V7_SHA256 = "8e1eb2d05c96b390f6024215cf28df2ec603b82e22d5eddb2ff8af6631239b0d"
DECISION_PATTERN = "^[A-Za-z0-9_-]{1,96}$"
DECISION_SCHEMAS = (
    "a8-product-publication-claim.v1.schema.json",
    "a8-product-publication-generation.v1.schema.json",
    "a8-product-publication-pointer.v1.schema.json",
    "a8-product-publication-transaction.v1.schema.json",
    "architecture-decision-binding.v1.schema.json",
    "capture-receipt.v1.schema.json",
    "failure-receipt.v1.schema.json",
    "native-bootstrap-acquire.v1.schema.json",
    "native-bootstrap-capsule.v2.schema.json",
    "native-bootstrap-recipe.v2.schema.json",
    "native-bootstrap-source-lock.v2.schema.json",
    "native-build-receipt.v2.schema.json",
    "native-command-source-registry.v1.schema.json",
    "native-mutation-registry.v1.schema.json",
    "native-patch-set.v1.schema.json",
    "phase-p-matrix.v3.schema.json",
    "qualification.v2.schema.json",
    "rust-metadata-receipt.v1.schema.json",
    "schema-validation-set.v1.schema.json",
    "source-digest-set.v1.schema.json",
    "toolchain-lock.v2.schema.json",
)


class NativeToolchainV7SuccessorTest(unittest.TestCase):
    def test_v6_is_immutable_and_v7_closes_decision_id_counterexample(self):
        self.assertEqual(hashlib.sha256(V6.read_bytes()).hexdigest(), V6_SHA256)
        self.assertEqual(hashlib.sha256(V7.read_bytes()).hexdigest(), V7_SHA256)
        text = V7.read_text(encoding="utf-8")
        for required in (
            "Decision ID: `TD-010F-A8-PRODUCT-CAPSULE-V7`",
            f"Parent SHA-256: `{V6_SHA256}`",
            "DecisionId is a token, not an object identity digest",
            DECISION_PATTERN,
            "21 active Native schemas",
            "TD-010F-A8-PRODUCT-CAPSULE-V7",
        ):
            self.assertIn(required, text)

    def test_all_native_decision_id_schemas_use_the_exact_token_scalar(self):
        schema_root = ROOT / "docs/contracts/release"
        self.assertEqual(len(DECISION_SCHEMAS), 21)
        for name in DECISION_SCHEMAS:
            schema = json.loads((schema_root / name).read_text(encoding="utf-8"))
            self.assertEqual(
                schema["properties"]["decision_id"],
                {"type": "string", "pattern": DECISION_PATTERN},
                name,
            )

    def test_decision_id_boundary_vectors(self):
        pattern = re.compile(DECISION_PATTERN)
        for value in ("A", "_", "-", "A" * 96, "TD-010F-A8-PRODUCT-CAPSULE-V7"):
            self.assertIsNotNone(pattern.fullmatch(value), value)
        for value in ("", "A" * 97, "TD.V7", "TD/V7", "TD V7", "ТD-V7"):
            self.assertIsNone(pattern.fullmatch(value), value)

    def test_freeze_and_ledger_select_only_v7(self):
        freeze = FREEZE.read_text(encoding="utf-8")
        t1 = freeze.split("### T1 — native toolchain", 1)[1].split(
            "### R1 — packaging and release", 1
        )[0]
        self.assertIn("docs/architecture/native_toolchain_capsule_v11.md", t1)
        self.assertNotIn("docs/architecture/native_toolchain_capsule_v7.md", t1)
        ledger = LEDGER.read_text(encoding="utf-8")
        self.assertIn("## TD-025 — Native Toolchain V7 DecisionId scalar repair", ledger)
        self.assertIn(V7_SHA256, ledger)


if __name__ == "__main__":
    unittest.main()
