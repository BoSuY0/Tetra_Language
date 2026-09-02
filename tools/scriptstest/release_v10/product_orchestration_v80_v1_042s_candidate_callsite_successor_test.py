#!/usr/bin/env python3
"""Product Orchestration V80 candidate-sink callsite closure checks."""

from __future__ import annotations

import copy
import hashlib
import importlib.util
import json
from pathlib import Path
import sys
import unittest


ROOT = Path(__file__).resolve().parents[3]
MODULE = ROOT / "scripts/release/v1_0/product_orchestration_v80.py"
V79_MANIFEST = ROOT / "docs/contracts/release/v1-authority-manifest.v79.json"
V79_MANIFEST_SHA256 = (
    "058d907ee2f01b628d361f6e6ae07a3ef5cfb63c82eda6204fb1110bf7ea96b6"
)
TASK_ID = "V1-042S"
C13_PATH = "docs/contracts/release/control-seal-capture-contract.v13.schema.json"
C14_PATH = "docs/contracts/release/control-seal-capture-contract.v14.schema.json"
L9_PATH = (
    "docs/contracts/release/"
    "control-seal-evidence-launch-receipt.v9.schema.json"
)
L10_PATH = (
    "docs/contracts/release/"
    "control-seal-evidence-launch-receipt.v10.schema.json"
)
MANIFEST_PATH = (
    "docs/contracts/release/control-seal-seccomp-callsite-manifest.v1.json"
)
SUCCESSOR = (
    "docs/architecture/"
    "control_seal_candidate_sink_callsite_binding_successor_v1.md"
)
CALLSITE_IDS = [
    "C5_ADOPTION_TUPLES_00",
    "C5_ADOPTION_TUPLES_00",
    "C5_ADOPTION_TUPLES_01",
    "C5_ADOPTION_TUPLES_02",
]


def load_module():
    if not MODULE.is_file():
        raise AssertionError("V80 candidate-callsite renderer is unavailable")
    spec = importlib.util.spec_from_file_location(
        "product_orchestration_v80", MODULE
    )
    if spec is None or spec.loader is None:
        raise AssertionError("V80 candidate-callsite renderer is unavailable")
    module = importlib.util.module_from_spec(spec)
    sys.modules[spec.name] = module
    spec.loader.exec_module(module)
    return module


def io_task(container):
    return next(row for row in container["tasks"] if row["task_id"] == TASK_ID)


def graph_task(container):
    return next(row for row in container["tasks"] if row["id"] == TASK_ID)


class ProductOrchestrationV80CandidateCallsiteTest(unittest.TestCase):
    def test_v79_is_immutable_and_candidate_digests_are_underdetermined(self):
        self.assertEqual(
            hashlib.sha256(V79_MANIFEST.read_bytes()).hexdigest(),
            V79_MANIFEST_SHA256,
        )
        c13 = json.loads((ROOT / C13_PATH).read_text(encoding="utf-8"))
        self.assertNotIn(
            "candidate_sink_callsite_binding_profile",
            c13["properties"],
        )
        receipt_binding = c13["properties"][
            "receipt_seal_readback_callsite_binding_profile"
        ]["const"]
        self.assertEqual(receipt_binding["selected_program"], "C7_R2")
        self.assertEqual(receipt_binding["role"], "CONTROLLER")

        l9 = json.loads((ROOT / L9_PATH).read_text(encoding="utf-8"))
        replay = l9["properties"][
            "bootstrap_reservation_replay_profile"
        ]["const"]
        self.assertEqual(
            replay["prepare_digest_profile"],
            "CandidatePrivateSinkReservationV2",
        )
        self.assertEqual(
            replay["post_commit_digest_profile"],
            "CandidateReceiptSinkAdoptionV2",
        )
        self.assertNotIn("candidate_sink_callsite_binding_profile", replay)
        self.assertNotIn("candidate_sink_callsite_source", replay)
        self.assertNotIn("candidate_sink_callsite_digest_preimage", replay)
        for field in (
            "candidate_private_sink_reservation_sha256",
            "candidate_receipt_sink_adoption_sha256",
        ):
            self.assertEqual(
                l9["properties"][field],
                {"$ref": "roadmap-execution-kernel#/$defs/Sha256"},
            )

        manifest = json.loads(
            (ROOT / MANIFEST_PATH).read_text(encoding="utf-8")
        )
        candidate = next(
            row for row in manifest["roles"] if row["role"] == "candidate"
        )
        ids = {row["id"] for row in candidate["callsites"]}
        self.assertTrue(set(CALLSITE_IDS).issubset(ids))

    def test_v80_defines_exact_candidate_callsite_preimage_and_mapping(self):
        module = load_module()
        generation = module.load_generation(ROOT)
        module.validate_generation(ROOT, generation)

        c14 = json.loads((ROOT / C14_PATH).read_text(encoding="utf-8"))
        binding = c14["properties"][
            "candidate_sink_callsite_binding_profile"
        ]["const"]
        self.assertEqual(
            binding,
            module.CANDIDATE_SINK_CALLSITE_BINDING_PROFILE,
        )
        self.assertEqual(
            binding["digest_domain"],
            "tetra.control-seal.candidate-sink-callsite.v1\0",
        )
        self.assertEqual(
            binding["digest_preimage"],
            [
                "DOMAIN",
                "C5_R2_PROGRAM_SHA32",
                "TERMINAL_CALLSITE_MANIFEST_SHA32",
                "OPERATION_ORDINAL_U32LE",
                "SYSCALL_NR_U32LE",
                "CALLSITE_ID_LENGTH_U32LE",
                "CALLSITE_ID_ASCII",
                "ELF_SHA32",
                "LOAD_BIAS_U64LE",
                "POST_IP_U64LE",
                "SYSCALL_OPCODE_BYTES_0F05",
            ],
        )
        rows = binding["callsites"]
        self.assertEqual(
            [row["manifest_callsite_id"] for row in rows],
            CALLSITE_IDS,
        )
        self.assertEqual(
            [row["operation_ordinal_u32"] for row in rows],
            [0, 1, 2, 3],
        )
        self.assertEqual(
            [row["syscall_nr_u32"] for row in rows],
            [72, 72, 292, 3],
        )
        self.assertEqual(
            [row["record_field"] for row in rows],
            [
                "candidate_private_sink_reservation.pre_prepare_fcntl_callsite_sha256",
                "candidate_receipt_sink_adoption.pre_dup3_fcntl_callsite_sha256",
                "candidate_receipt_sink_adoption.dup3_callsite_sha256",
                "candidate_receipt_sink_adoption.close_source_callsite_sha256",
            ],
        )
        self.assertEqual(
            binding["resolved_post_ip_policy"],
            "THREE_DISTINCT_WITH_TWO_ORDERED_INVOCATIONS_OF_SHARED_FCNTL_SITE",
        )
        self.assertEqual(
            c14["properties"]["producer_argv"]["const"][0],
            "tetra-control-seal-capture-v14",
        )
        self.assertEqual(
            c14["properties"]["validator_argv"]["const"][0],
            "tetra-control-seal-verify-v14",
        )

        l10 = json.loads((ROOT / L10_PATH).read_text(encoding="utf-8"))
        replay = l10["properties"][
            "bootstrap_reservation_replay_profile"
        ]["const"]
        self.assertEqual(replay, module.L10_REPLAY_PROFILE)
        self.assertEqual(
            replay["candidate_sink_callsite_binding_profile"],
            "ControlSealCandidateSinkCallsiteBindingV1",
        )
        self.assertEqual(
            replay["candidate_sink_callsite_source"],
            "EXACT_C14_RUNTIME_INPUT_CLOSURE",
        )
        self.assertEqual(
            replay["candidate_sink_shared_fcntl_invocation_count"],
            2,
        )

        detail = graph_task(generation["task_graph"])["authored_task_detail"]
        for path in (C14_PATH, L10_PATH, SUCCESSOR):
            self.assertIn("E:" + path, detail["files"])
        self.assertIn("C14->L10->S3->X3->Y2->V3", detail["implement"][2])
        self.assertNotIn("C13->L9->S3->X3->Y2->V3", detail["implement"][2])

    def test_v80_recomputes_proof_and_invalidation_closure(self):
        module = load_module()
        generation = module.load_generation(ROOT)
        module.validate_generation(ROOT, generation)
        predecessor = module._V79.load_generation(ROOT)
        task = io_task(generation["task_io"])
        paths = {row["locator"]: row for row in task["paths"]}
        for locator in (C14_PATH, L10_PATH, SUCCESSOR):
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
        for locator in (C14_PATH, L10_PATH, SUCCESSOR):
            self.assertIn(locator, inputs)
        self.assertEqual(
            generation["proof_cases"]["expanded_case_count"],
            predecessor["proof_cases"]["expanded_case_count"] + 9,
        )
        report = module.readiness_report(ROOT, generation)
        self.assertEqual(report["next_ready_phase"], "V1-042S#implementation")
        self.assertEqual(report["invalidated_phase_count"], 178)
        self.assertEqual(report["ready_phase_count"], 1)

    def test_v80_rejects_ambiguous_candidate_callsite_profiles(self):
        module = load_module()
        generation = module.load_generation(ROOT)
        broken = copy.deepcopy(generation)
        task = io_task(broken["task_io"])
        task["paths"] = [
            row for row in task["paths"] if row["locator"] != L10_PATH
        ]
        with self.assertRaises(module.ValidationFailure):
            module.validate_generation(ROOT, broken)

        module = load_module()
        generation = module.load_generation(ROOT)
        broken_binding = copy.deepcopy(
            module.CANDIDATE_SINK_CALLSITE_BINDING_PROFILE
        )
        broken_binding["digest_preimage"] = ["DOMAIN", "C5_R2_PROGRAM_SHA32"]
        module.CANDIDATE_SINK_CALLSITE_BINDING_PROFILE = broken_binding
        with self.assertRaises(module.ValidationFailure):
            module.validate_generation(ROOT, generation)

        module = load_module()
        generation = module.load_generation(ROOT)
        broken_binding = copy.deepcopy(
            module.CANDIDATE_SINK_CALLSITE_BINDING_PROFILE
        )
        broken_binding["callsites"][1]["manifest_callsite_id"] = (
            "C5_ADOPTION_TUPLES_01"
        )
        module.CANDIDATE_SINK_CALLSITE_BINDING_PROFILE = broken_binding
        with self.assertRaises(module.ValidationFailure):
            module.validate_generation(ROOT, generation)

        module = load_module()
        generation = module.load_generation(ROOT)
        broken_replay = copy.deepcopy(module.L10_REPLAY_PROFILE)
        broken_replay["candidate_sink_callsite_source"] = "DIGEST_SELF_REPORT"
        module.L10_REPLAY_PROFILE = broken_replay
        with self.assertRaises(module.ValidationFailure):
            module.validate_generation(ROOT, generation)


if __name__ == "__main__":
    unittest.main()
