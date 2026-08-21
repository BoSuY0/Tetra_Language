#!/usr/bin/env python3
"""Product Orchestration V82 CaptureReady observation-closure checks."""

from __future__ import annotations

import copy
import hashlib
import importlib.util
import json
from pathlib import Path
import sys
import unittest


ROOT = Path(__file__).resolve().parents[3]
MODULE = ROOT / "scripts/release/v1_0/product_orchestration_v82.py"
V81_MANIFEST = ROOT / "docs/contracts/release/v1-authority-manifest.v81.json"
V81_MANIFEST_SHA256 = (
    "dcf8c9b8dde8357a0b73005ab274eccdf8b5a6f37153c78eab5c074ea3ac183b"
)
TASK_ID = "V1-042S"
L11_PATH = (
    "docs/contracts/release/"
    "control-seal-evidence-launch-receipt.v11.schema.json"
)
L12_PATH = (
    "docs/contracts/release/"
    "control-seal-evidence-launch-receipt.v12.schema.json"
)
SUCCESSOR = (
    "docs/architecture/"
    "control_seal_capture_ready_observation_successor_v1.md"
)

OBSERVATION_FIELDS = {
    "capture_ready_payload_bytes",
    "capture_ready_rights_count",
    "capture_ready_credentials_cmsg_count",
    "capture_ready_receive_flags",
    "capture_ready_message_flags",
    "capture_ready_credential_pid",
    "capture_ready_credential_uid",
    "capture_ready_credential_gid",
    "capture_ready_candidate_pidfd_identity_sha256",
    "capture_ready_candidate_starttime_ticks_u64",
    "capture_ready_candidate_trace_state_sha256",
}


def load_module():
    if not MODULE.is_file():
        raise AssertionError("V82 CaptureReady observation renderer is unavailable")
    spec = importlib.util.spec_from_file_location(
        "product_orchestration_v82", MODULE
    )
    if spec is None or spec.loader is None:
        raise AssertionError("V82 CaptureReady observation renderer is unavailable")
    module = importlib.util.module_from_spec(spec)
    sys.modules[spec.name] = module
    spec.loader.exec_module(module)
    return module


def io_task(container):
    return next(row for row in container["tasks"] if row["task_id"] == TASK_ID)


def graph_task(container):
    return next(row for row in container["tasks"] if row["id"] == TASK_ID)


class ProductOrchestrationV82CaptureReadyObservationTest(unittest.TestCase):
    def test_v81_is_immutable_and_lacks_ready_kernel_observation_preimage(self):
        self.assertEqual(
            hashlib.sha256(V81_MANIFEST.read_bytes()).hexdigest(),
            V81_MANIFEST_SHA256,
        )
        l11 = json.loads((ROOT / L11_PATH).read_text(encoding="utf-8"))
        self.assertTrue(OBSERVATION_FIELDS.isdisjoint(l11["properties"]))
        replay = l11["properties"]["capture_ready_replay_profile"]["const"]
        self.assertIn(
            "REPLAY_L11_KERNEL_IDENTITY_TRACE_AND_TIMING",
            replay["replay_order"],
        )
        self.assertNotIn("kernel_observation_fields", replay)
        self.assertNotIn("reauthentication_digest_preimage", replay)

    def test_v82_preserves_the_complete_ready_observation_preimage(self):
        module = load_module()
        generation = module.load_generation(ROOT)
        module.validate_generation(ROOT, generation)

        l12 = json.loads((ROOT / L12_PATH).read_text(encoding="utf-8"))
        self.assertTrue(OBSERVATION_FIELDS.issubset(l12["properties"]))
        self.assertEqual(
            l12["properties"]["capture_ready_payload_bytes"], {"const": 512}
        )
        self.assertEqual(
            l12["properties"]["capture_ready_rights_count"], {"const": 0}
        )
        self.assertEqual(
            l12["properties"]["capture_ready_credentials_cmsg_count"],
            {"const": 1},
        )
        self.assertEqual(
            l12["properties"]["capture_ready_receive_flags"],
            {"const": "MSG_CMSG_CLOEXEC"},
        )
        self.assertEqual(
            l12["properties"]["capture_ready_message_flags"], {"const": 0}
        )
        replay = l12["properties"]["capture_ready_replay_profile"]["const"]
        self.assertEqual(replay, module.CAPTURE_READY_REPLAY_PROFILE_V2)
        self.assertEqual(
            replay["kernel_observation_fields"],
            module.CAPTURE_READY_KERNEL_OBSERVATION_FIELDS,
        )
        self.assertEqual(
            replay["reauthentication_digest_preimage"],
            module.CAPTURE_READY_REAUTHENTICATION_PREIMAGE,
        )
        self.assertEqual(
            replay["credential_equality_chain"],
            [
                "L12_CAPTURE_READY_SCM_CREDENTIALS",
                "C15_BOOTSTRAPPED_CANDIDATE_PID_UID_GID",
                "L12_CANDIDATE_TRACE_HELLO_SCM_CREDENTIALS",
                "L12_CANDIDATE_TRACE_REQUEST_SCM_CREDENTIALS",
            ],
        )
        self.assertEqual(
            replay["promotion_before_observation_replay"], "FORBIDDEN"
        )

        detail = graph_task(generation["task_graph"])["authored_task_detail"]
        for path in (L12_PATH, SUCCESSOR):
            self.assertIn("E:" + path, detail["files"])
        self.assertIn("C15->L12->S3->X3->Y2->V3", detail["implement"][2])
        self.assertNotIn("C15->L11->S3->X3->Y2->V3", detail["implement"][2])

    def test_v82_recomputes_proof_and_exact_invalidation_closure(self):
        module = load_module()
        generation = module.load_generation(ROOT)
        module.validate_generation(ROOT, generation)
        predecessor = module._V81.load_generation(ROOT)
        task = io_task(generation["task_io"])
        paths = {row["locator"]: row for row in task["paths"]}
        for locator in (L12_PATH, SUCCESSOR):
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
        for locator in (L12_PATH, SUCCESSOR):
            self.assertIn(locator, inputs)
        self.assertEqual(
            generation["proof_cases"]["expanded_case_count"],
            predecessor["proof_cases"]["expanded_case_count"] + 6,
        )
        report = module.readiness_report(ROOT, generation)
        self.assertEqual(report["next_ready_phase"], "V1-042S#implementation")
        self.assertEqual(report["invalidated_phase_count"], 178)
        self.assertEqual(report["ready_phase_count"], 1)

    def test_v82_rejects_digest_only_or_incomplete_observation_replay(self):
        module = load_module()
        generation = module.load_generation(ROOT)
        broken = copy.deepcopy(generation)
        task = io_task(broken["task_io"])
        task["paths"] = [
            row for row in task["paths"] if row["locator"] != L12_PATH
        ]
        with self.assertRaises(module.ValidationFailure):
            module.validate_generation(ROOT, broken)

        module = load_module()
        generation = module.load_generation(ROOT)
        broken_replay = copy.deepcopy(module.CAPTURE_READY_REPLAY_PROFILE_V2)
        broken_replay["kernel_observation_fields"] = [
            field
            for field in broken_replay["kernel_observation_fields"]
            if field != "capture_ready_credential_pid"
        ]
        module.CAPTURE_READY_REPLAY_PROFILE_V2 = broken_replay
        with self.assertRaises(module.ValidationFailure):
            module.validate_generation(ROOT, generation)

        module = load_module()
        generation = module.load_generation(ROOT)
        broken_replay = copy.deepcopy(module.CAPTURE_READY_REPLAY_PROFILE_V2)
        broken_replay["ready_observation_source"] = "PRODUCER_DIGEST_ONLY"
        module.CAPTURE_READY_REPLAY_PROFILE_V2 = broken_replay
        with self.assertRaises(module.ValidationFailure):
            module.validate_generation(ROOT, generation)


if __name__ == "__main__":
    unittest.main()
