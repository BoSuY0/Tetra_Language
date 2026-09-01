#!/usr/bin/env python3
"""Product Orchestration V86 receipt-readback barrier checks."""

from __future__ import annotations

import copy
import hashlib
import importlib.util
import json
from pathlib import Path
import sys
import unittest


ROOT = Path(__file__).resolve().parents[3]
MODULE = ROOT / "scripts/release/v1_0/product_orchestration_v86.py"
V85_MANIFEST = ROOT / "docs/contracts/release/v1-authority-manifest.v85.json"
V85_MANIFEST_SHA256 = (
    "c5189a1269c4e6b80933aa582468fd895387351920d495e78427dec6bcf65a43"
)
TASK_ID = "V1-042S"
C16_PATH = "docs/contracts/release/control-seal-capture-contract.v16.schema.json"
C17_PATH = "docs/contracts/release/control-seal-capture-contract.v17.schema.json"
L13_PATH = (
    "docs/contracts/release/control-seal-evidence-launch-receipt.v13.schema.json"
)
L14_PATH = (
    "docs/contracts/release/control-seal-evidence-launch-receipt.v14.schema.json"
)
SUCCESSOR = (
    "docs/architecture/"
    "control_seal_receipt_readback_barrier_successor_v1.md"
)


def load_module():
    if not MODULE.is_file():
        raise AssertionError("V86 receipt-readback barrier renderer is unavailable")
    spec = importlib.util.spec_from_file_location(
        "product_orchestration_v86", MODULE
    )
    if spec is None or spec.loader is None:
        raise AssertionError("V86 receipt-readback barrier renderer is unavailable")
    module = importlib.util.module_from_spec(spec)
    sys.modules[spec.name] = module
    spec.loader.exec_module(module)
    return module


def io_task(container):
    return next(row for row in container["tasks"] if row["task_id"] == TASK_ID)


def graph_task(container):
    return next(row for row in container["tasks"] if row["id"] == TASK_ID)


def profile(schema, name):
    return schema["properties"][name]["const"]


class ProductOrchestrationV86ReceiptReadbackBarrierTest(unittest.TestCase):
    def test_v85_is_immutable_and_c16_has_no_receipt_readback_barrier(self):
        self.assertEqual(
            hashlib.sha256(V85_MANIFEST.read_bytes()).hexdigest(),
            V85_MANIFEST_SHA256,
        )
        c16 = json.loads((ROOT / C16_PATH).read_text(encoding="utf-8"))
        terminal = profile(c16, "terminal_channel_profile")
        messages = [row["message"] for row in terminal["callsite_rows"]]
        self.assertNotIn("CandidateReceiptSealedV1", messages)
        self.assertNotIn("ControllerReceiptReadbackAcceptedV1", messages)
        self.assertEqual(
            terminal["message_order"][8:12],
            [
                "WORKER_COMMIT",
                "CANDIDATE_FD3_CLOSE_PROOF",
                "CANDIDATE_RECEIPT_SEAL_READBACK",
                "CANDIDATE_PROC_TRANSFER",
            ],
        )
        lifecycle = profile(c16, "lifecycle_order")
        self.assertLess(
            lifecycle.index("CANDIDATE_CONTROL_FD3_CLOSED_PROVED"),
            lifecycle.index("CANDIDATE_RECEIPT_SEALED_READBACK"),
        )
        readback = profile(c16, "receipt_seal_readback_record_profile")
        self.assertEqual(
            readback["observation_boundary"],
            "AFTER_BOTH_COMMIT_SENDS_BEFORE_FIRST_CANDIDATE_PROC_OPEN",
        )
        controller_rows = terminal["controller_callsite_rows"]
        self.assertLess(
            controller_rows.index("CANDIDATE_FD3_SEND_COMMIT"),
            controller_rows.index("WORKER_FD3_SEND_COMMIT"),
        )
        commit_index = controller_rows.index("WORKER_FD3_SEND_COMMIT")
        self.assertEqual(
            controller_rows[commit_index + 1],
            "WORKER_FD3_RECV_WORKER_PROC_READY",
        )

    def test_v86_adds_exact_two_packet_receipt_readback_barrier(self):
        module = load_module()
        generation = module.load_generation(ROOT)
        module.validate_generation(ROOT, generation)

        c17 = json.loads((ROOT / C17_PATH).read_text(encoding="utf-8"))
        barrier = profile(c17, "receipt_readback_barrier_profile")
        self.assertEqual(barrier, module.RECEIPT_READBACK_BARRIER_PROFILE_V1)
        terminal = profile(c17, "terminal_channel_profile")
        self.assertEqual(
            terminal["controller_callsite_rows"][6:9],
            [
                "WORKER_FD3_SEND_COMMIT",
                "CANDIDATE_FD3_SEND_COMMIT",
                "CANDIDATE_FD3_RECV_RECEIPT_SEALED",
            ],
        )
        candidate_rows = terminal["callsite_rows"][:10]
        self.assertEqual(
            [row["message"] for row in candidate_rows[5:7]],
            ["CandidateReceiptSealedV1", "ControllerReceiptReadbackAcceptedV1"],
        )
        self.assertEqual(
            [row["operation"] for row in candidate_rows[5:7]],
            ["SENDMSG", "RECVMSG"],
        )
        self.assertEqual(
            [row["rights_count"] for row in candidate_rows[5:7]], [0, 0]
        )
        lifecycle = profile(c17, "lifecycle_order")
        self.assertLess(
            lifecycle.index("CONTROLLER_RECEIPT_READBACK_ACCEPTED"),
            lifecycle.index("CANDIDATE_CONTROL_FD3_CLOSED_PROVED"),
        )
        self.assertLess(
            lifecycle.index("CANDIDATE_CONTROL_FD3_CLOSED_PROVED"),
            lifecycle.index("PROC_VIEWS_OPENED"),
        )
        self.assertEqual(
            profile(c17, "closure_profile")[
                "candidate_control_fd_closed_before_proc_open"
            ],
            True,
        )
        self.assertNotIn(
            "candidate_control_fd_closed_before_receipt_use",
            profile(c17, "closure_profile"),
        )

        l14 = json.loads((ROOT / L14_PATH).read_text(encoding="utf-8"))
        self.assertEqual(
            profile(l14, "bootstrap_capability_packet_order")[-2:],
            ["WORKER_COMMIT", "CANDIDATE_COMMIT"],
        )
        self.assertEqual(
            profile(l14, "receipt_readback_barrier_replay_profile"),
            module.RECEIPT_READBACK_BARRIER_REPLAY_PROFILE_V1,
        )
        for field in module.RECEIPT_READBACK_BARRIER_EVIDENCE_FIELDS:
            self.assertIn(field, l14["properties"])
            self.assertIn(field, l14["required"])

        detail = graph_task(generation["task_graph"])["authored_task_detail"]
        for path in (C17_PATH, L14_PATH, SUCCESSOR):
            self.assertIn("E:" + path, detail["files"])
        self.assertIn("C17->L14->S3->X3->Y2->V3", detail["implement"][2])
        self.assertNotIn("C16->L13->S3->X3->Y2->V3", detail["implement"][2])

    def test_v86_recomputes_proof_and_exact_invalidation_closure(self):
        module = load_module()
        generation = module.load_generation(ROOT)
        module.validate_generation(ROOT, generation)
        predecessor = module._V85.load_generation(ROOT)
        task = io_task(generation["task_io"])
        paths = {row["locator"]: row for row in task["paths"]}
        for locator in (C17_PATH, L14_PATH, SUCCESSOR):
            self.assertEqual(paths[locator]["access"], "read")
            self.assertIsNone(paths[locator]["output_owner"])
        self.assertEqual(
            generation["proof_cases"]["expanded_case_count"],
            predecessor["proof_cases"]["expanded_case_count"] + 9,
        )
        report = module.readiness_report(ROOT, generation)
        self.assertEqual(report["next_ready_phase"], "V1-042S#implementation")
        self.assertEqual(report["invalidated_phase_count"], 178)
        self.assertEqual(report["ready_phase_count"], 1)

    def test_v86_rejects_partial_or_false_barrier_authority(self):
        module = load_module()
        generation = module.load_generation(ROOT)
        broken = copy.deepcopy(generation)
        task = io_task(broken["task_io"])
        task["paths"] = [
            row for row in task["paths"] if row["locator"] != L14_PATH
        ]
        with self.assertRaises(module.ValidationFailure):
            module.validate_generation(ROOT, broken)

        rendered = module.render_contract_sources(ROOT)
        c17 = json.loads(rendered[C17_PATH])
        terminal = profile(c17, "terminal_channel_profile")
        terminal["callsite_rows"][5]["rights_count"] = 1
        with self.assertRaises(module.ValidationFailure):
            module.validate_capture_contract_v17(ROOT, c17)

        l14 = json.loads(rendered[L14_PATH])
        l14["properties"]["candidate_receipt_sealed_rights_count"] = {
            "const": 1
        }
        with self.assertRaises(module.ValidationFailure):
            module.validate_launch_receipt_v14(ROOT, l14)


if __name__ == "__main__":
    unittest.main()
