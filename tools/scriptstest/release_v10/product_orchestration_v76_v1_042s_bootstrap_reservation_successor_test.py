#!/usr/bin/env python3
"""Product Orchestration V76 bootstrap-reservation closure checks."""

from __future__ import annotations

import copy
import hashlib
import importlib.util
import json
from pathlib import Path
import sys
import unittest


ROOT = Path(__file__).resolve().parents[3]
MODULE = ROOT / "scripts/release/v1_0/product_orchestration_v76.py"
V75_MANIFEST = ROOT / "docs/contracts/release/v1-authority-manifest.v75.json"
V75_MANIFEST_SHA256 = (
    "e7c48fb7d72660dedcd85c22dabc5aa21183fdcdf78865398579aae17db7504d"
)
TASK_ID = "V1-042S"
C9_PATH = "docs/contracts/release/control-seal-capture-contract.v9.schema.json"
C10_PATH = "docs/contracts/release/control-seal-capture-contract.v10.schema.json"
L5_PATH = (
    "docs/contracts/release/"
    "control-seal-evidence-launch-receipt.v5.schema.json"
)
L6_PATH = (
    "docs/contracts/release/"
    "control-seal-evidence-launch-receipt.v6.schema.json"
)
SUCCESSOR = (
    "docs/architecture/"
    "control_seal_bootstrap_reservation_successor_v1.md"
)
REPLAY_FIELD = "bootstrap_reservation_replay_profile"


def load_module():
    if not MODULE.is_file():
        raise AssertionError("V76 bootstrap-reservation renderer is unavailable")
    spec = importlib.util.spec_from_file_location(
        "product_orchestration_v76", MODULE
    )
    if spec is None or spec.loader is None:
        raise AssertionError("V76 bootstrap-reservation renderer is unavailable")
    module = importlib.util.module_from_spec(spec)
    sys.modules[spec.name] = module
    spec.loader.exec_module(module)
    return module


def io_task(container):
    return next(row for row in container["tasks"] if row["task_id"] == TASK_ID)


def graph_task(container):
    return next(row for row in container["tasks"] if row["id"] == TASK_ID)


class ProductOrchestrationV76BootstrapReservationTest(unittest.TestCase):
    def test_v75_is_immutable_and_contains_the_causal_contradiction(self):
        self.assertEqual(
            hashlib.sha256(V75_MANIFEST.read_bytes()).hexdigest(),
            V75_MANIFEST_SHA256,
        )
        c9 = json.loads((ROOT / C9_PATH).read_text(encoding="utf-8"))
        properties = c9["properties"]
        bootstrap = properties["bootstrap_capability_record_profile"]["const"]
        profile = properties["digest_preimage_profiles"]["const"][
            "bootstrap_adopted_subset"
        ]
        lifecycle = properties["lifecycle_order"]["const"]
        self.assertEqual(
            bootstrap["transaction"], "PREPARE_BOTH_ACK_BOTH_COMMIT_BOTH"
        )
        self.assertEqual(bootstrap["use_before_commit"], "FORBIDDEN")
        self.assertIn("PRE_DUP3_EBADF_I32LE", profile["reservation_preimage"])
        self.assertLess(
            lifecycle.index("BOOTSTRAP_CAPABILITIES_PREPARED"),
            lifecycle.index("BOOTSTRAP_CAPABILITIES_COMMITTED"),
        )
        self.assertLess(
            lifecycle.index("BOOTSTRAP_CAPABILITIES_COMMITTED"),
            lifecycle.index("CANDIDATE_RECEIPT_SINK_ADOPTED"),
        )

    def test_v76_splits_prepare_reservation_from_post_commit_adoption(self):
        module = load_module()
        generation = module.load_generation(ROOT)
        module.validate_generation(ROOT, generation)

        c10 = json.loads((ROOT / C10_PATH).read_text(encoding="utf-8"))
        self.assertEqual(
            c10["properties"]["schema"]["const"],
            "tetra.v1.control-seal-capture-contract.v10",
        )
        profile = c10["properties"]["digest_preimage_profiles"]["const"][
            "bootstrap_adopted_subset"
        ]
        self.assertEqual(profile, module.RESERVATION_PROFILE)
        self.assertEqual(
            profile["reservation_domain"],
            "tetra.control-seal.candidate-private-sink-reservation.v2\0",
        )
        self.assertEqual(
            profile["reservation_preimage"],
            [
                "DOMAIN",
                "ATTEMPT32",
                "GENERATION32",
                "FD_199_U32LE",
                "PRE_PREPARE_EBADF_I32LE",
                "PRE_PREPARE_FCNTL_CALLSITE_SHA32",
            ],
        )
        self.assertNotIn("PRE_DUP3_EBADF_I32LE", profile["reservation_preimage"])
        self.assertEqual(
            profile["candidate_extension"],
            "PRIVATE_SINK_RESERVATION_SHA32||CANDIDATE_FD3_BINDING32",
        )
        self.assertEqual(
            profile["adoption_domain"],
            "tetra.control-seal.candidate-receipt-sink-adoption.v1\0",
        )
        self.assertEqual(
            profile["adoption_preimage"],
            [
                "DOMAIN",
                "ATTEMPT32",
                "GENERATION32",
                "PRIVATE_SINK_RESERVATION_SHA32",
                "BOOTSTRAP_COMMIT_SHA32",
                "SINK_OBJECT_ID32",
                "RECEIPT_SEAL_READBACK_SHA32",
                "C5_R2_PROGRAM_SHA32",
                "PRE_DUP3_FCNTL_CALLSITE_SHA32",
                "DUP3_198_TO_199_CALLSITE_SHA32",
                "CLOSE_198_CALLSITE_SHA32",
                "SOURCE_FD_198_U32LE",
                "TARGET_FD_199_U32LE",
                "EXPECTED_EBADF_I32LE",
            ],
        )
        self.assertEqual(
            profile["adoption_completion"],
            "AFTER_CONTROLLER_RO_RECEIPT_SEAL_READBACK",
        )

        l6 = json.loads((ROOT / L6_PATH).read_text(encoding="utf-8"))
        self.assertEqual(
            l6["properties"]["schema"]["const"],
            "tetra.v1.control-seal-evidence-launch-receipt.v6",
        )
        self.assertEqual(
            l6["properties"][REPLAY_FIELD]["const"], module.L6_REPLAY_PROFILE
        )
        self.assertIn(REPLAY_FIELD, l6["required"])

        detail = graph_task(generation["task_graph"])["authored_task_detail"]
        for path in (C10_PATH, L6_PATH, SUCCESSOR):
            self.assertIn("E:" + path, detail["files"])
        implementation = detail["implement"][2]
        self.assertIn("C10->L6->S3->X3->Y2->V3", implementation)
        self.assertNotIn("C9->L5->S3->X3->Y2->V3", implementation)
        self.assertIn("CandidatePrivateSinkReservationV2", implementation)
        self.assertIn("CandidateReceiptSinkAdoptionV1", implementation)

    def test_v76_recomputes_proof_closure_without_command_drift(self):
        module = load_module()
        generation = module.load_generation(ROOT)
        module.validate_generation(ROOT, generation)
        predecessor = module._V75.load_generation(ROOT)
        task = io_task(generation["task_io"])
        predecessor_task = io_task(predecessor["task_io"])
        commands = {row["id"]: row["argv"] for row in task["commands"]}
        predecessor_commands = {
            row["id"]: row["argv"] for row in predecessor_task["commands"]
        }
        for command_id in [
            *(f"{TASK_ID}.tdd.{index}" for index in range(8)),
            f"{TASK_ID}.integration.0",
        ]:
            self.assertEqual(commands[command_id], predecessor_commands[command_id])

        paths = {row["locator"]: row for row in task["paths"]}
        for locator in (C10_PATH, L6_PATH, SUCCESSOR):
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
        for locator in (C10_PATH, L6_PATH, SUCCESSOR):
            self.assertIn(locator, inputs)
        self.assertEqual(
            generation["proof_cases"]["expanded_case_count"],
            predecessor["proof_cases"]["expanded_case_count"] + 9,
        )

    def test_v76_rejects_future_prepare_claim_or_incomplete_adoption(self):
        module = load_module()
        generation = module.load_generation(ROOT)

        broken = copy.deepcopy(generation)
        task = io_task(broken["task_io"])
        task["paths"] = [
            row for row in task["paths"] if row["locator"] != C10_PATH
        ]
        with self.assertRaises(module.ValidationFailure):
            module.validate_generation(ROOT, broken)

        module = load_module()
        generation = module.load_generation(ROOT)
        broken_profile = copy.deepcopy(module.RESERVATION_PROFILE)
        broken_profile["reservation_preimage"].append("PRE_DUP3_EBADF_I32LE")
        module.RESERVATION_PROFILE = broken_profile
        with self.assertRaises(module.ValidationFailure):
            module.validate_generation(ROOT, generation)

        module = load_module()
        generation = module.load_generation(ROOT)
        broken_profile = copy.deepcopy(module.RESERVATION_PROFILE)
        broken_profile["adoption_preimage"].remove("RECEIPT_SEAL_READBACK_SHA32")
        module.RESERVATION_PROFILE = broken_profile
        with self.assertRaises(module.ValidationFailure):
            module.validate_generation(ROOT, generation)

    def test_v76_keeps_exact_invalidation_and_single_ready_phase(self):
        module = load_module()
        generation = module.load_generation(ROOT)
        module.validate_generation(ROOT, generation)
        report = module.readiness_report(ROOT, generation)
        self.assertEqual(report["next_ready_phase"], "V1-042S#implementation")
        self.assertEqual(report["invalidated_phase_count"], 178)
        self.assertEqual(report["ready_phase_count"], 1)


if __name__ == "__main__":
    unittest.main()
