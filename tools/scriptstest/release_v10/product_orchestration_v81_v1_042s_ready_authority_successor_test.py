#!/usr/bin/env python3
"""Product Orchestration V81 CaptureReady authority-closure checks."""

from __future__ import annotations

import copy
import hashlib
import importlib.util
import json
from pathlib import Path
import sys
import unittest


ROOT = Path(__file__).resolve().parents[3]
MODULE = ROOT / "scripts/release/v1_0/product_orchestration_v81.py"
V80_MANIFEST = ROOT / "docs/contracts/release/v1-authority-manifest.v80.json"
V80_MANIFEST_SHA256 = (
    "33d8dbb9ac88cc10fe3103eec4159bfdda2c450192b9ca5cbf1509540a33107a"
)
TASK_ID = "V1-042S"
C14_PATH = "docs/contracts/release/control-seal-capture-contract.v14.schema.json"
C15_PATH = "docs/contracts/release/control-seal-capture-contract.v15.schema.json"
L10_PATH = (
    "docs/contracts/release/"
    "control-seal-evidence-launch-receipt.v10.schema.json"
)
L11_PATH = (
    "docs/contracts/release/"
    "control-seal-evidence-launch-receipt.v11.schema.json"
)
SUCCESSOR = (
    "docs/architecture/"
    "control_seal_capture_ready_authority_successor_v1.md"
)


def load_module():
    if not MODULE.is_file():
        raise AssertionError("V81 CaptureReady authority renderer is unavailable")
    spec = importlib.util.spec_from_file_location(
        "product_orchestration_v81", MODULE
    )
    if spec is None or spec.loader is None:
        raise AssertionError("V81 CaptureReady authority renderer is unavailable")
    module = importlib.util.module_from_spec(spec)
    sys.modules[spec.name] = module
    spec.loader.exec_module(module)
    return module


def io_task(container):
    return next(row for row in container["tasks"] if row["task_id"] == TASK_ID)


def graph_task(container):
    return next(row for row in container["tasks"] if row["id"] == TASK_ID)


class ProductOrchestrationV81CaptureReadyAuthorityTest(unittest.TestCase):
    def test_v80_is_immutable_and_has_no_independent_dynamic_ready_source(self):
        self.assertEqual(
            hashlib.sha256(V80_MANIFEST.read_bytes()).hexdigest(),
            V80_MANIFEST_SHA256,
        )
        c14 = json.loads((ROOT / C14_PATH).read_text(encoding="utf-8"))
        self.assertNotIn("capture_ready_authority_profile", c14["properties"])
        argv = c14["properties"]["producer_argv"]["const"]
        self.assertEqual(argv[-4:], [
            "--output-fd", "18", "--current-executable-fd", "19",
        ])
        self.assertNotIn("--capture-ready-authority-fd", argv)

        l10 = json.loads((ROOT / L10_PATH).read_text(encoding="utf-8"))
        self.assertNotIn("capture_ready_hex", l10["properties"])
        self.assertNotIn("capture_ready_replay_profile", l10["properties"])
        for field in (
            "control_page_sha256",
            "evidence_page_sha256",
            "plan_extent_sha256",
            "terminal_state_sha256",
            "control_page_base",
            "evidence_page_base",
            "plan_extent_base",
        ):
            self.assertNotIn(field, l10["properties"])

    def test_v81_separates_preaccept_authority_from_deferred_claim_replay(self):
        module = load_module()
        generation = module.load_generation(ROOT)
        module.validate_generation(ROOT, generation)

        c15 = json.loads((ROOT / C15_PATH).read_text(encoding="utf-8"))
        authority = c15["properties"][
            "capture_ready_authority_profile"
        ]["const"]
        self.assertEqual(authority, module.CAPTURE_READY_AUTHORITY_PROFILE)
        self.assertEqual(
            authority["candidate_terminal_claim_fields"],
            module.CANDIDATE_TERMINAL_CLAIM_FIELDS,
        )
        self.assertEqual(
            authority["fixed_structural_fields"]["terminal_control_u64"],
            "65548",
        )
        self.assertEqual(
            authority["terminal_state_digest_preimage"],
            [
                "DOMAIN",
                "TERMINAL_CONTROL_U64LE",
                "MEMORY_ROOT_GENERATION_U64LE",
                "LIFECYCLE_GENERATION_U64LE",
                "TERMINAL_EVIDENCE_SEQUENCE_U64LE",
                "TERMINAL_DEADLINE_MONOTONIC_NS_U64LE",
                "CONTROL_PAGE_SHA32",
                "EVIDENCE_PAGE_SHA32",
                "PLAN_EXTENT_SHA32",
            ],
        )
        self.assertEqual(
            authority["pre_accept_dynamic_claim_equality"],
            "FORBIDDEN",
        )
        self.assertEqual(
            authority["accepted_meaning"],
            "AUTHENTICATED_BOUNDED_TERMINAL_CLAIM",
        )
        self.assertEqual(
            authority["promotion_boundary"],
            "AFTER_S3_TWO_PASS_AND_L11_INDEPENDENT_REPLAY",
        )
        self.assertEqual(
            c15["properties"]["producer_argv"]["const"][0],
            "tetra-control-seal-capture-v15",
        )
        self.assertEqual(
            c15["properties"]["validator_argv"]["const"][0],
            "tetra-control-seal-verify-v15",
        )

        l11 = json.loads((ROOT / L11_PATH).read_text(encoding="utf-8"))
        self.assertEqual(
            l11["properties"]["capture_ready_hex"],
            {"type": "string", "pattern": "^[0-9a-f]{1024}$"},
        )
        replay = l11["properties"]["capture_ready_replay_profile"]["const"]
        self.assertEqual(replay, module.CAPTURE_READY_REPLAY_PROFILE)
        self.assertEqual(
            replay["ready_wire_source"],
            "EXACT_512_BYTES_FROM_CAPTURE_READY_HEX",
        )
        self.assertEqual(
            replay["independent_capture_source"],
            "EXACT_S3_STOPPED_WORKER_TWO_PASS_BYTES_AND_PROC_METADATA",
        )
        self.assertEqual(
            replay["candidate_claim_as_preaccept_controller_authority"],
            "FORBIDDEN",
        )
        self.assertEqual(
            replay["promotion_before_replay"],
            "FORBIDDEN",
        )

        detail = graph_task(generation["task_graph"])["authored_task_detail"]
        for path in (C15_PATH, L11_PATH, SUCCESSOR):
            self.assertIn("E:" + path, detail["files"])
        self.assertIn("C15->L11->S3->X3->Y2->V3", detail["implement"][2])
        self.assertNotIn("C14->L10->S3->X3->Y2->V3", detail["implement"][2])

    def test_v81_recomputes_proof_and_invalidation_closure(self):
        module = load_module()
        generation = module.load_generation(ROOT)
        module.validate_generation(ROOT, generation)
        predecessor = module._V80.load_generation(ROOT)
        task = io_task(generation["task_io"])
        paths = {row["locator"]: row for row in task["paths"]}
        for locator in (C15_PATH, L11_PATH, SUCCESSOR):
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
        for locator in (C15_PATH, L11_PATH, SUCCESSOR):
            self.assertIn(locator, inputs)
        self.assertEqual(
            generation["proof_cases"]["expanded_case_count"],
            predecessor["proof_cases"]["expanded_case_count"] + 9,
        )
        report = module.readiness_report(ROOT, generation)
        self.assertEqual(report["next_ready_phase"], "V1-042S#implementation")
        self.assertEqual(report["invalidated_phase_count"], 178)
        self.assertEqual(report["ready_phase_count"], 1)

    def test_v81_rejects_false_preaccept_ready_authority(self):
        module = load_module()
        generation = module.load_generation(ROOT)
        broken = copy.deepcopy(generation)
        task = io_task(broken["task_io"])
        task["paths"] = [
            row for row in task["paths"] if row["locator"] != L11_PATH
        ]
        with self.assertRaises(module.ValidationFailure):
            module.validate_generation(ROOT, broken)

        module = load_module()
        generation = module.load_generation(ROOT)
        broken_authority = copy.deepcopy(module.CAPTURE_READY_AUTHORITY_PROFILE)
        broken_authority["pre_accept_dynamic_claim_equality"] = "SELF_REPORTED"
        module.CAPTURE_READY_AUTHORITY_PROFILE = broken_authority
        with self.assertRaises(module.ValidationFailure):
            module.validate_generation(ROOT, generation)

        module = load_module()
        generation = module.load_generation(ROOT)
        broken_replay = copy.deepcopy(module.CAPTURE_READY_REPLAY_PROFILE)
        broken_replay["ready_wire_source"] = "DIGEST_ONLY"
        module.CAPTURE_READY_REPLAY_PROFILE = broken_replay
        with self.assertRaises(module.ValidationFailure):
            module.validate_generation(ROOT, generation)


if __name__ == "__main__":
    unittest.main()
