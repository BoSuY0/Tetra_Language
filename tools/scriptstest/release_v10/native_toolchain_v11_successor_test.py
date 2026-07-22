#!/usr/bin/env python3
"""Bounded successor checks for the V11 two-site capture-plan repair."""

from __future__ import annotations

import hashlib
import json
from pathlib import Path
import unittest


ROOT = Path(__file__).resolve().parents[3]
V10 = ROOT / "docs/architecture/native_toolchain_capsule_v10.md"
V11 = ROOT / "docs/architecture/native_toolchain_capsule_v11.md"
FREEZE = ROOT / "docs/architecture/ARCHITECTURE_FREEZE.md"
LEDGER = ROOT / "docs/release/v1_0/technical_decision_ledger.md"
SCHEMAS = ROOT / "docs/contracts/release"
REGISTRY = ROOT / "docs/release/v1_0/native-command-source-registry.v1.json"
V10_SHA256 = "42cccf9b04ab9fedb098902b168c9a8c02b5d3007dc7f3fd350f742378f0ea28"


class NativeToolchainV11SuccessorTest(unittest.TestCase):
    def test_v10_is_immutable_and_v11_selects_noncyclic_capture(self):
        self.assertEqual(hashlib.sha256(V10.read_bytes()).hexdigest(), V10_SHA256)
        text = V11.read_text(encoding="utf-8")
        for required in (
            "Decision ID: `TD-010F-A8-PRODUCT-CAPSULE-V11`",
            f"Parent SHA-256: `{V10_SHA256}`",
            "NativeBootstrapAcquisitionPlanV1",
            "NativeBootstrapRecipeV3",
            "NativeBootstrapCaptureReceiptV2",
            "verify-native-bootstrap-capture",
            "AUDIT_BYTES_VERIFIED",
            "V1_000A_AUTHENTICATED",
        ):
            self.assertIn(required, text)
        freeze = FREEZE.read_text(encoding="utf-8")
        t1 = freeze.split("### T1 — native toolchain", 1)[1].split(
            "### R1 — packaging and release", 1
        )[0]
        self.assertIn("docs/architecture/native_toolchain_capsule_v12.md", t1)
        self.assertNotIn("docs/architecture/native_toolchain_capsule_v10.md", t1)
        ledger = LEDGER.read_text(encoding="utf-8")
        self.assertIn("## TD-029 — Native Toolchain V11 noncyclic capture plan", ledger)

    def test_new_schemas_close_static_derived_and_observed_roles(self):
        plan = json.loads((SCHEMAS / "native-bootstrap-acquisition-plan.v1.schema.json").read_text())
        self.assertFalse(plan["additionalProperties"])
        self.assertEqual(plan["properties"]["literal_rows"]["items"], {
            "$ref": "native-bootstrap-source-row.v2.schema.json"
        })
        rule = plan["$defs"]["SourceDerivationRuleV1"]
        refs = [item["$ref"].rsplit("/", 1)[-1] for item in rule["oneOf"]]
        self.assertEqual(refs, ["DebianRule", "LiveBootstrapRule", "NormalizedGitArchiveRule"])
        self.assertEqual(
            [plan["$defs"][name]["allOf"][1]["properties"]["kind"]["const"] for name in refs],
            ["DEBIAN_SIGNED_DEPENDENCY_CLOSURE_V1", "LIVE_BOOTSTRAP_REACHABLE_SOURCE_CLOSURE_V1", "NORMALIZED_GIT_ARCHIVE_V1"],
        )

        recipe = json.loads((SCHEMAS / "native-bootstrap-recipe.v3.schema.json").read_text())
        self.assertIn("acquisition_plan", recipe["required"])
        self.assertNotIn("source_rows", recipe["properties"])
        self.assertEqual(recipe["properties"]["acquisition_plan"], {
            "$ref": "native-bootstrap-acquisition-plan.v1.schema.json"
        })

        receipt = json.loads((SCHEMAS / "capture-receipt.v2.schema.json").read_text())
        self.assertIn("candidate_source_lock", receipt["required"])
        self.assertEqual(receipt["properties"]["recipe"], {
            "$ref": "native-bootstrap-recipe.v3.schema.json"
        })
        self.assertEqual(receipt["properties"]["candidate_source_lock"], {
            "$ref": "native-bootstrap-source-lock.v2.schema.json"
        })

    def test_registry_has_exact_fd_only_pair_verifier_row(self):
        registry = json.loads(REGISTRY.read_text())
        self.assertEqual(registry["decision_id"], "TD-010F-A8-PRODUCT-CAPSULE-V12")
        self.assertEqual(registry["row_count"], 15)
        self.assertEqual(len(registry["rows"]), 15)
        row = registry["rows"][14]
        self.assertEqual(row["ordinal"], 14)
        self.assertEqual(row["executable_id"], "verify-native-bootstrap-capture")
        self.assertEqual(row["role"], "INDEPENDENT_VERIFIER")
        self.assertEqual([value["fd"] for value in row["fd_map"]], list(range(3, 12)))
        self.assertEqual([value["direction"] for value in row["fd_map"]],
                         ["READ"] * 5 + ["WRITE"] * 4)
        self.assertEqual(row["argv"][0]["argv"], [
            "tools/cmd/verify-native-bootstrap-capture",
            "--intel-receipt-fd=3", "--amd-receipt-fd=4",
            "--recipe-fd=5", "--intel-cas-root-fd=6", "--amd-cas-root-fd=7",
            "--source-lock-fd=8", "--authentication-matrix-fd=9",
            "--trusted-root-fd=10", "--receipt-fd=11",
        ])
        self.assertEqual(row["failure_classes"], [
            "CAPTURE_AUTHENTICATION_MISMATCH",
            "CAPTURE_CAS_MISMATCH",
            "CAPTURE_OUTPUT_PUBLICATION_FAILED",
            "CAPTURE_PLAN_EXPANSION_MISMATCH",
            "CAPTURE_SITE_IDENTITY_MISMATCH",
            "CAPTURE_TRANSPORT_NOT_DISJOINT",
            "NATIVE_SCHEMA_MISMATCH",
        ])
        capture = registry["rows"][2]
        self.assertIn("CAPTURE_PLAN_EXPANSION_MISMATCH", capture["failure_classes"])
        self.assertIn("CAPTURE_AUTHENTICATION_MISMATCH", capture["failure_classes"])
        self.assertIn("NATIVE_SCHEMA_MISMATCH", capture["failure_classes"])

    def test_pair_verifier_source_has_no_legacy_path_interface(self):
        source = (ROOT / "tools/cmd/verify-native-bootstrap-capture/main.go").read_text()
        self.assertIn("nativebootstrapverify.Verify", source)
        self.assertIn("--intel-receipt-fd=3", V11.read_text())
        for forbidden in ('flags.String("source-lock"', 'flags.String("intel"', 'flags.String("amd"', 'flags.String("out"'):
            self.assertNotIn(forbidden, source)


if __name__ == "__main__":
    unittest.main()
