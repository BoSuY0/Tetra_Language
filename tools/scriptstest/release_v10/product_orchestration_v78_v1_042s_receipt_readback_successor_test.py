#!/usr/bin/env python3
"""Product Orchestration V78 receipt-readback closure checks."""

from __future__ import annotations

import copy
import hashlib
import importlib.util
import json
from pathlib import Path
import sys
import unittest


ROOT = Path(__file__).resolve().parents[3]
MODULE = ROOT / "scripts/release/v1_0/product_orchestration_v78.py"
V77_MANIFEST = ROOT / "docs/contracts/release/v1-authority-manifest.v77.json"
V77_MANIFEST_SHA256 = (
    "ad939daaa00ab58f276f073caea0815f0200ad624a64df9fd489515e872836d9"
)
TASK_ID = "V1-042S"
C11_PATH = "docs/contracts/release/control-seal-capture-contract.v11.schema.json"
C12_PATH = "docs/contracts/release/control-seal-capture-contract.v12.schema.json"
L7_PATH = (
    "docs/contracts/release/"
    "control-seal-evidence-launch-receipt.v7.schema.json"
)
L8_PATH = (
    "docs/contracts/release/"
    "control-seal-evidence-launch-receipt.v8.schema.json"
)
SUCCESSOR = "docs/architecture/control_seal_receipt_readback_successor_v1.md"


def load_module():
    if not MODULE.is_file():
        raise AssertionError("V78 receipt-readback renderer is unavailable")
    spec = importlib.util.spec_from_file_location(
        "product_orchestration_v78", MODULE
    )
    if spec is None or spec.loader is None:
        raise AssertionError("V78 receipt-readback renderer is unavailable")
    module = importlib.util.module_from_spec(spec)
    sys.modules[spec.name] = module
    spec.loader.exec_module(module)
    return module


def io_task(container):
    return next(row for row in container["tasks"] if row["task_id"] == TASK_ID)


def graph_task(container):
    return next(row for row in container["tasks"] if row["id"] == TASK_ID)


class ProductOrchestrationV78ReceiptReadbackTest(unittest.TestCase):
    def test_v77_is_immutable_and_leaves_stat_digests_underdetermined(self):
        self.assertEqual(
            hashlib.sha256(V77_MANIFEST.read_bytes()).hexdigest(),
            V77_MANIFEST_SHA256,
        )
        c11 = json.loads((ROOT / C11_PATH).read_text(encoding="utf-8"))
        profiles = c11["properties"]["digest_preimage_profiles"]["const"]
        readback = profiles["proc_transfer"]
        self.assertEqual(
            readback["receipt_seal_readback_preimage"][-2:],
            ["BEFORE_FSTAT_SHA32", "AFTER_FSTAT_SHA32"],
        )
        self.assertNotIn("receipt_seal_readback_record_profile", c11["properties"])
        l7 = json.loads((ROOT / L7_PATH).read_text(encoding="utf-8"))
        self.assertNotIn("candidate_receipt_seal_readback_hex", l7["properties"])

    def test_v78_defines_exact_readback_bytes_and_v2_digest_profiles(self):
        module = load_module()
        generation = module.load_generation(ROOT)
        module.validate_generation(ROOT, generation)

        c12 = json.loads((ROOT / C12_PATH).read_text(encoding="utf-8"))
        profile = c12["properties"]["receipt_seal_readback_record_profile"][
            "const"
        ]
        self.assertEqual(profile, module.READBACK_PROFILE)
        self.assertEqual(profile["record_bytes"], 768)
        self.assertEqual(profile["stat_observation_bytes"], 64)
        self.assertEqual(profile["flags_u32"], 255)
        self.assertEqual(profile["magic"], "T4CSRBR2")
        self.assertEqual(
            profile["digest_domain"],
            "tetra.control-seal.receipt-seal-readback.v2\0",
        )
        self.assertEqual(
            profile["digest_preimage"],
            "DOMAIN||EXACT_CONTROL_SEAL_RECEIPT_SEAL_READBACK_V2_768",
        )
        self.assertEqual(profile["self_reported_stat_digest"], "FORBIDDEN")

        profiles = c12["properties"]["digest_preimage_profiles"]["const"]
        adopted = profiles["bootstrap_adopted_subset"]
        self.assertEqual(
            adopted["adoption_domain"],
            "tetra.control-seal.candidate-receipt-sink-adoption.v2\0",
        )
        self.assertIn("RECEIPT_SEAL_READBACK_V2_SHA32", adopted["adoption_preimage"])
        self.assertNotIn("RECEIPT_SEAL_READBACK_SHA32", adopted["adoption_preimage"])
        readback = profiles["proc_transfer"]
        self.assertEqual(
            readback["receipt_seal_readback_preimage"],
            "DOMAIN||EXACT_CONTROL_SEAL_RECEIPT_SEAL_READBACK_V2_768",
        )
        self.assertEqual(
            readback["receipt_seal_readback_profile"],
            "ControlSealReceiptSealReadbackV2",
        )

        l8 = json.loads((ROOT / L8_PATH).read_text(encoding="utf-8"))
        self.assertEqual(
            l8["properties"]["schema"]["const"],
            "tetra.v1.control-seal-evidence-launch-receipt.v8",
        )
        self.assertIn("candidate_receipt_seal_readback_hex", l8["required"])
        self.assertEqual(
            l8["properties"]["candidate_receipt_seal_readback_hex"]["pattern"],
            "^[0-9a-f]{1536}$",
        )
        self.assertEqual(
            l8["properties"]["bootstrap_reservation_replay_profile"]["const"],
            module.L8_REPLAY_PROFILE,
        )

        detail = graph_task(generation["task_graph"])["authored_task_detail"]
        for path in (C12_PATH, L8_PATH, SUCCESSOR):
            self.assertIn("E:" + path, detail["files"])
        self.assertIn("C12->L8->S3->X3->Y2->V3", detail["implement"][2])
        self.assertNotIn("C11->L7->S3->X3->Y2->V3", detail["implement"][2])

    def test_v78_recomputes_proof_and_invalidation_closure(self):
        module = load_module()
        generation = module.load_generation(ROOT)
        module.validate_generation(ROOT, generation)
        predecessor = module._V77.load_generation(ROOT)
        task = io_task(generation["task_io"])
        paths = {row["locator"]: row for row in task["paths"]}
        for locator in (C12_PATH, L8_PATH, SUCCESSOR):
            self.assertEqual(paths[locator]["access"], "read")
            self.assertIsNone(paths[locator]["output_owner"])
        proof = next(
            row
            for row in generation["proof_modules"]["proof_contracts"]
            if row["task_id"] == TASK_ID
        )
        inputs = next(
            row
            for row in proof["universal_case_families"]
            if row["family_id"] == "U02-INPUT"
        )["selector_ids"]
        for locator in (C12_PATH, L8_PATH, SUCCESSOR):
            self.assertIn(locator, inputs)
        self.assertEqual(
            generation["proof_cases"]["expanded_case_count"],
            predecessor["proof_cases"]["expanded_case_count"] + 9,
        )
        report = module.readiness_report(ROOT, generation)
        self.assertEqual(report["next_ready_phase"], "V1-042S#implementation")
        self.assertEqual(report["invalidated_phase_count"], 178)
        self.assertEqual(report["ready_phase_count"], 1)

    def test_v78_rejects_digest_only_and_self_reported_readback(self):
        module = load_module()
        generation = module.load_generation(ROOT)
        broken = copy.deepcopy(generation)
        task = io_task(broken["task_io"])
        task["paths"] = [
            row for row in task["paths"] if row["locator"] != L8_PATH
        ]
        with self.assertRaises(module.ValidationFailure):
            module.validate_generation(ROOT, broken)

        module = load_module()
        generation = module.load_generation(ROOT)
        broken_profile = copy.deepcopy(module.READBACK_PROFILE)
        broken_profile["self_reported_stat_digest"] = "ALLOWED"
        module.READBACK_PROFILE = broken_profile
        with self.assertRaises(module.ValidationFailure):
            module.validate_generation(ROOT, generation)

        module = load_module()
        generation = module.load_generation(ROOT)
        broken_replay = copy.deepcopy(module.L8_REPLAY_PROFILE)
        broken_replay["receipt_readback_source"] = "DIGEST_ONLY"
        module.L8_REPLAY_PROFILE = broken_replay
        with self.assertRaises(module.ValidationFailure):
            module.validate_generation(ROOT, generation)


if __name__ == "__main__":
    unittest.main()
