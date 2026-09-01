#!/usr/bin/env python3
"""Product Orchestration V75 launch-context closure checks."""

from __future__ import annotations

import copy
import hashlib
import importlib.util
import json
from pathlib import Path
import sys
import unittest


ROOT = Path(__file__).resolve().parents[3]
MODULE = ROOT / "scripts/release/v1_0/product_orchestration_v75.py"
V74_MANIFEST = ROOT / "docs/contracts/release/v1-authority-manifest.v74.json"
V74_MANIFEST_SHA256 = (
    "a22cc70f870259426fdf11119aa4d0b701d512d32ba9872178820120719bd256"
)
TASK_ID = "V1-042S"
C8_PATH = "docs/contracts/release/control-seal-capture-contract.v8.schema.json"
C9_PATH = "docs/contracts/release/control-seal-capture-contract.v9.schema.json"
L4_PATH = (
    "docs/contracts/release/"
    "control-seal-evidence-launch-receipt.v4.schema.json"
)
L5_PATH = (
    "docs/contracts/release/"
    "control-seal-evidence-launch-receipt.v5.schema.json"
)
SUCCESSOR = (
    "docs/architecture/"
    "control_seal_pre_trace_launch_context_successor_v1.md"
)
CONTEXT_FIELDS = (
    "controller_identity_sha256",
    "receipt_sink_policy_sha256",
    "capture_ready_callsite_sha256",
    "pre_trace_launch_context_profile",
    "final_elf_set_profile",
)
L5_CONTEXT_FIELDS = (
    "candidate_launch_context_hex",
    "candidate_launch_context_sha256",
    "worker_launch_context_hex",
    "worker_launch_context_sha256",
    "launch_context_pair_sha256",
    "launch_context_exchange_order",
    "launch_context_rights_counts",
    "candidate_launch_context_sent_monotonic_ns_u64",
    "candidate_trace_hello_received_monotonic_ns_u64",
    "worker_launch_context_sent_monotonic_ns_u64",
    "worker_trace_hello_received_monotonic_ns_u64",
    "launch_context_retry_count",
    "candidate_trace_hello_hex",
    "candidate_trace_hello_sha256",
    "worker_trace_hello_hex",
    "worker_trace_hello_sha256",
    "candidate_trace_hello_credential_pid",
    "candidate_trace_hello_credential_uid",
    "candidate_trace_hello_credential_gid",
    "worker_trace_hello_credential_pid",
    "worker_trace_hello_credential_uid",
    "worker_trace_hello_credential_gid",
)


def load_module():
    if not MODULE.is_file():
        raise AssertionError("V75 launch-context renderer is unavailable")
    spec = importlib.util.spec_from_file_location("product_orchestration_v75", MODULE)
    if spec is None or spec.loader is None:
        raise AssertionError("V75 launch-context renderer is unavailable")
    module = importlib.util.module_from_spec(spec)
    sys.modules[spec.name] = module
    spec.loader.exec_module(module)
    return module


def io_task(container):
    return next(row for row in container["tasks"] if row["task_id"] == TASK_ID)


def graph_task(container):
    return next(row for row in container["tasks"] if row["id"] == TASK_ID)


class ProductOrchestrationV75LaunchContextTest(unittest.TestCase):
    def test_v74_is_immutable_and_has_no_child_source_for_c8_attempt(self):
        self.assertEqual(
            hashlib.sha256(V74_MANIFEST.read_bytes()).hexdigest(),
            V74_MANIFEST_SHA256,
        )
        c8 = json.loads((ROOT / C8_PATH).read_text(encoding="utf-8"))
        closure = c8["properties"]["runtime_input_closure_profile"]["const"]
        self.assertEqual(
            closure["child_initial_descriptor_policy"],
            "IMMUTABLE_IMAGE_CLOSURE_PLUS_DISTINCT_FD3_ONLY",
        )
        for field in CONTEXT_FIELDS:
            self.assertNotIn(field, c8["required"])
            self.assertNotIn(field, c8["properties"])
        l4 = json.loads((ROOT / L4_PATH).read_text(encoding="utf-8"))
        for field in L5_CONTEXT_FIELDS:
            self.assertNotIn(field, l4["required"])
            self.assertNotIn(field, l4["properties"])

    def test_v75_closes_exact_pre_trace_context_and_final_elf_set(self):
        module = load_module()
        generation = module.load_generation(ROOT)
        module.validate_generation(ROOT, generation)

        c9 = json.loads((ROOT / C9_PATH).read_text(encoding="utf-8"))
        self.assertEqual(
            c9["properties"]["schema"]["const"],
            "tetra.v1.control-seal-capture-contract.v9",
        )
        for field in CONTEXT_FIELDS:
            self.assertIn(field, c9["required"])
            self.assertIn(field, c9["properties"])
        self.assertEqual(
            c9["properties"]["pre_trace_launch_context_profile"]["const"],
            module.PRE_TRACE_LAUNCH_CONTEXT_PROFILE,
        )
        self.assertEqual(
            c9["properties"]["final_elf_set_profile"]["const"],
            module.FINAL_ELF_SET_PROFILE,
        )
        profile = module.PRE_TRACE_LAUNCH_CONTEXT_PROFILE
        self.assertEqual(profile["record_bytes"], 256)
        self.assertEqual(profile["controller_to_child_packet_order"], [
            "CANDIDATE_CONTEXT",
            "WORKER_CONTEXT",
            "CANDIDATE_HELLO",
            "WORKER_HELLO",
        ])
        self.assertEqual(profile["rights_count"], 0)
        self.assertEqual(profile["child_attempt_source"], "EXACT_CONTEXT_OFFSET_32")
        self.assertEqual(
            module.FINAL_ELF_SET_PROFILE["digest_domain"],
            "tetra.control-seal.final-elf-set.v2\0",
        )
        self.assertEqual(
            module.FINAL_ELF_SET_PROFILE["role_order"],
            ["CANDIDATE:5", "WORKER:6", "CONTROLLER:7"],
        )

        l5 = json.loads((ROOT / L5_PATH).read_text(encoding="utf-8"))
        self.assertEqual(
            l5["properties"]["schema"]["const"],
            "tetra.v1.control-seal-evidence-launch-receipt.v5",
        )
        for field in L5_CONTEXT_FIELDS:
            self.assertIn(field, l5["required"])
            self.assertIn(field, l5["properties"])

        detail = graph_task(generation["task_graph"])["authored_task_detail"]
        self.assertIn("E:" + C9_PATH, detail["files"])
        self.assertIn("E:" + L5_PATH, detail["files"])
        self.assertIn("E:" + SUCCESSOR, detail["files"])
        implementation = detail["implement"][2]
        self.assertIn("C9->L5->S3->X3->Y2->V3", implementation)
        self.assertNotIn("C8->L4->S3->X3->Y2->V3", implementation)
        self.assertIn("ControlSealPreTraceLaunchContextV1", implementation)
        self.assertIn("ControlSealFinalELFSetV2", implementation)

    def test_v75_recomputes_proof_closure_without_command_drift(self):
        module = load_module()
        generation = module.load_generation(ROOT)
        module.validate_generation(ROOT, generation)
        predecessor = module._V74.load_generation(ROOT)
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
        for locator in (C9_PATH, L5_PATH, SUCCESSOR):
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
        for locator in (C9_PATH, L5_PATH, SUCCESSOR):
            self.assertIn(locator, inputs)
        self.assertEqual(
            generation["proof_cases"]["expanded_case_count"],
            predecessor["proof_cases"]["expanded_case_count"] + 9,
        )

    def test_v75_rejects_missing_context_or_opaque_final_elf_set(self):
        module = load_module()
        generation = module.load_generation(ROOT)

        broken = copy.deepcopy(generation)
        task = io_task(broken["task_io"])
        task["paths"] = [
            row for row in task["paths"] if row["locator"] != C9_PATH
        ]
        with self.assertRaises(module.ValidationFailure):
            module.validate_generation(ROOT, broken)

        module = load_module()
        generation = module.load_generation(ROOT)
        broken_profile = copy.deepcopy(module.FINAL_ELF_SET_PROFILE)
        broken_profile["digest_preimage"] = ["OPAQUE_ASSERTION"]
        module.FINAL_ELF_SET_PROFILE = broken_profile
        with self.assertRaises(module.ValidationFailure):
            module.validate_generation(ROOT, generation)

    def test_v75_keeps_exact_invalidation_and_single_ready_phase(self):
        module = load_module()
        generation = module.load_generation(ROOT)
        module.validate_generation(ROOT, generation)
        report = module.readiness_report(ROOT, generation)
        self.assertEqual(report["next_ready_phase"], "V1-042S#implementation")
        self.assertEqual(report["invalidated_phase_count"], 178)
        self.assertEqual(report["ready_phase_count"], 1)


if __name__ == "__main__":
    unittest.main()
