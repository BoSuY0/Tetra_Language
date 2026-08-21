#!/usr/bin/env python3
"""Product Orchestration V83 CaptureReady credential-role checks."""

from __future__ import annotations

import copy
import hashlib
import importlib.util
import json
from pathlib import Path
import sys
import unittest


ROOT = Path(__file__).resolve().parents[3]
MODULE = ROOT / "scripts/release/v1_0/product_orchestration_v83.py"
V82_MANIFEST = ROOT / "docs/contracts/release/v1-authority-manifest.v82.json"
V82_MANIFEST_SHA256 = (
    "0c5acdfe7bcec3b19a5a6d4b191dd7e6593a6f691690f13621f914f86895adb3"
)
TASK_ID = "V1-042S"
L12_PATH = (
    "docs/contracts/release/"
    "control-seal-evidence-launch-receipt.v12.schema.json"
)
L13_PATH = (
    "docs/contracts/release/"
    "control-seal-evidence-launch-receipt.v13.schema.json"
)
SUCCESSOR = (
    "docs/architecture/"
    "control_seal_capture_ready_credential_role_successor_v1.md"
)


def load_module():
    if not MODULE.is_file():
        raise AssertionError("V83 CaptureReady credential-role renderer is unavailable")
    spec = importlib.util.spec_from_file_location(
        "product_orchestration_v83", MODULE
    )
    if spec is None or spec.loader is None:
        raise AssertionError("V83 CaptureReady credential-role renderer is unavailable")
    module = importlib.util.module_from_spec(spec)
    sys.modules[spec.name] = module
    spec.loader.exec_module(module)
    return module


def io_task(container):
    return next(row for row in container["tasks"] if row["task_id"] == TASK_ID)


def graph_task(container):
    return next(row for row in container["tasks"] if row["id"] == TASK_ID)


class ProductOrchestrationV83CaptureReadyCredentialRoleTest(unittest.TestCase):
    def test_v82_is_immutable_and_conflates_candidate_and_controller_packets(self):
        self.assertEqual(
            hashlib.sha256(V82_MANIFEST.read_bytes()).hexdigest(),
            V82_MANIFEST_SHA256,
        )
        l12 = json.loads((ROOT / L12_PATH).read_text(encoding="utf-8"))
        replay = l12["properties"]["capture_ready_replay_profile"]["const"]
        self.assertEqual(
            replay["credential_equality_chain"],
            [
                "L12_CAPTURE_READY_SCM_CREDENTIALS",
                "C15_BOOTSTRAPPED_CANDIDATE_PID_UID_GID",
                "L12_CANDIDATE_TRACE_HELLO_SCM_CREDENTIALS",
                "L12_CANDIDATE_TRACE_REQUEST_SCM_CREDENTIALS",
            ],
        )
        socket_source = (
            ROOT / "tools/internal/controlseal/trace_authority_socket_linux_x64.go"
        ).read_text(encoding="utf-8")
        ready_source = (
            ROOT / "tools/internal/controlseal/capture_ready_v15_linux_x64.go"
        ).read_text(encoding="utf-8")
        self.assertIn(
            "Credentials:  []PeerIdentity{controller}",
            socket_source,
        )
        self.assertIn(
            "PID: uint32(bootstrap.Candidate.Process.Pid)",
            ready_source,
        )

    def test_v83_separates_candidate_ready_from_controller_trace_request(self):
        module = load_module()
        generation = module.load_generation(ROOT)
        module.validate_generation(ROOT, generation)

        l13 = json.loads((ROOT / L13_PATH).read_text(encoding="utf-8"))
        replay = l13["properties"]["capture_ready_replay_profile"]["const"]
        self.assertEqual(replay, module.CAPTURE_READY_REPLAY_PROFILE_V3)
        self.assertEqual(
            replay["credential_equality_chain"],
            [
                "L13_CAPTURE_READY_SCM_CREDENTIALS",
                "C15_BOOTSTRAPPED_CANDIDATE_PID_UID_GID",
                "L13_CANDIDATE_TRACE_HELLO_SCM_CREDENTIALS",
            ],
        )
        self.assertEqual(
            replay["trace_request_credential_role"],
            "CONTROLLER_NOT_CANDIDATE",
        )
        self.assertEqual(
            replay["trace_request_credential_replay"],
            "EXACT_SIGNED_TRACE_TRANSCRIPT_CONTROLLER_CREDENTIAL",
        )

        detail = graph_task(generation["task_graph"])["authored_task_detail"]
        for path in (L13_PATH, SUCCESSOR):
            self.assertIn("E:" + path, detail["files"])
        self.assertIn("C15->L13->S3->X3->Y2->V3", detail["implement"][2])
        self.assertNotIn("C15->L12->S3->X3->Y2->V3", detail["implement"][2])

    def test_v83_recomputes_proof_and_exact_invalidation_closure(self):
        module = load_module()
        generation = module.load_generation(ROOT)
        module.validate_generation(ROOT, generation)
        predecessor = module._V82.load_generation(ROOT)
        task = io_task(generation["task_io"])
        paths = {row["locator"]: row for row in task["paths"]}
        for locator in (L13_PATH, SUCCESSOR):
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
        for locator in (L13_PATH, SUCCESSOR):
            self.assertIn(locator, inputs)
        self.assertEqual(
            generation["proof_cases"]["expanded_case_count"],
            predecessor["proof_cases"]["expanded_case_count"] + 6,
        )
        report = module.readiness_report(ROOT, generation)
        self.assertEqual(report["next_ready_phase"], "V1-042S#implementation")
        self.assertEqual(report["invalidated_phase_count"], 178)
        self.assertEqual(report["ready_phase_count"], 1)

    def test_v83_rejects_candidate_controller_credential_conflation(self):
        module = load_module()
        generation = module.load_generation(ROOT)
        broken = copy.deepcopy(generation)
        task = io_task(broken["task_io"])
        task["paths"] = [
            row for row in task["paths"] if row["locator"] != L13_PATH
        ]
        with self.assertRaises(module.ValidationFailure):
            module.validate_generation(ROOT, broken)

        module = load_module()
        generation = module.load_generation(ROOT)
        broken_replay = copy.deepcopy(module.CAPTURE_READY_REPLAY_PROFILE_V3)
        broken_replay["credential_equality_chain"].append(
            "L13_CANDIDATE_TRACE_REQUEST_SCM_CREDENTIALS"
        )
        module.CAPTURE_READY_REPLAY_PROFILE_V3 = broken_replay
        with self.assertRaises(module.ValidationFailure):
            module.validate_generation(ROOT, generation)


if __name__ == "__main__":
    unittest.main()
