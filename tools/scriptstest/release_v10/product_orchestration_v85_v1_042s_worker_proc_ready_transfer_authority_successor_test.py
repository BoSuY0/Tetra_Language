#!/usr/bin/env python3
"""Product Orchestration V85 worker-ready transfer-authority checks."""

from __future__ import annotations

import copy
import hashlib
import importlib.util
import json
from pathlib import Path
import sys
import unittest


ROOT = Path(__file__).resolve().parents[3]
MODULE = ROOT / "scripts/release/v1_0/product_orchestration_v85.py"
V84_MANIFEST = ROOT / "docs/contracts/release/v1-authority-manifest.v84.json"
V84_MANIFEST_SHA256 = (
    "78f6ff0396c1fcb5c4ea053066363b40f36f1768f154692db16d0c5db59a0928"
)
TASK_ID = "V1-042S"
C15_PATH = "docs/contracts/release/control-seal-capture-contract.v15.schema.json"
C16_PATH = "docs/contracts/release/control-seal-capture-contract.v16.schema.json"
SUCCESSOR = (
    "docs/architecture/"
    "control_seal_worker_proc_ready_transfer_authority_successor_v1.md"
)


def load_module():
    if not MODULE.is_file():
        raise AssertionError("V85 worker-ready transfer renderer is unavailable")
    spec = importlib.util.spec_from_file_location(
        "product_orchestration_v85", MODULE
    )
    if spec is None or spec.loader is None:
        raise AssertionError("V85 worker-ready transfer renderer is unavailable")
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


class ProductOrchestrationV85WorkerProcReadyTransferAuthorityTest(
    unittest.TestCase
):
    def test_v84_is_immutable_and_controller_cannot_observe_transfer_digest(self):
        self.assertEqual(
            hashlib.sha256(V84_MANIFEST.read_bytes()).hexdigest(),
            V84_MANIFEST_SHA256,
        )
        c15 = json.loads((ROOT / C15_PATH).read_text(encoding="utf-8"))
        transfer = profile(c15, "proc_transfer_profile")
        activation = profile(c15, "worker_activation_profile")
        ready_names = [row["name"] for row in transfer["worker_proc_ready_layout"]]
        activation_names = [row["name"] for row in activation["record_layout"]]
        self.assertIn("proc_transfer_sha256", activation_names)
        self.assertNotIn("proc_transfer_sha256", ready_names)
        self.assertEqual(ready_names[10], "worker_filter_sha256")

        terminal = profile(c15, "terminal_channel_profile")
        direct_transfer_rows = [
            row
            for row in terminal["callsite_rows"]
            if row["message"] == "CaptureFdTransferV1"
        ]
        self.assertEqual(
            [(row["actor"], row["operation"], row["fd"]) for row in direct_transfer_rows],
            [("CANDIDATE", "SENDMSG", 196), ("WORKER", "RECVMSG", 199)],
        )
        self.assertNotIn(
            "CANDIDATE_FD196_RECV_PROC_TRANSFER",
            terminal["controller_callsite_rows"],
        )
        self.assertNotIn(
            "WORKER_FD199_RECV_PROC_TRANSFER",
            terminal["controller_callsite_rows"],
        )

    def test_v85_exposes_transfer_digest_without_relay_or_activation_change(self):
        module = load_module()
        generation = module.load_generation(ROOT)
        module.validate_generation(ROOT, generation)

        c16 = json.loads((ROOT / C16_PATH).read_text(encoding="utf-8"))
        transfer = profile(c16, "proc_transfer_profile")
        activation = profile(c16, "worker_activation_profile")
        ready = transfer["worker_proc_ready_layout"]
        self.assertEqual(transfer["worker_proc_ready_abi"], 2)
        self.assertEqual(ready[0]["name"], "magic:T4CSWPR2")
        self.assertEqual(ready[10], {
            "offset": 184,
            "type": "u8[32]",
            "name": "proc_transfer_sha256",
        })
        self.assertEqual(
            transfer["worker_proc_ready_digest_domain"],
            "tetra.control-seal.worker-proc-ready.v2\0",
        )
        self.assertEqual(activation, module._C15_ACTIVATION_PROFILE)

        terminal = profile(c16, "terminal_channel_profile")
        ready_rows = [
            row for row in terminal["callsite_rows"]
            if row["ordinal"] == 15
        ]
        self.assertEqual(len(ready_rows), 1)
        self.assertEqual(ready_rows[0]["message"], "WorkerProcReadyV2")
        self.assertEqual(
            terminal["controller_callsite_rows"],
            module._C15_CONTROLLER_CALLSITE_ROWS,
        )

        detail = graph_task(generation["task_graph"])["authored_task_detail"]
        for path in (C16_PATH, SUCCESSOR):
            self.assertIn("E:" + path, detail["files"])
        self.assertIn("C16->L13->S3->X3->Y2->V3", detail["implement"][2])
        self.assertNotIn("C15->L13->S3->X3->Y2->V3", detail["implement"][2])

    def test_v85_recomputes_proof_and_exact_invalidation_closure(self):
        module = load_module()
        generation = module.load_generation(ROOT)
        module.validate_generation(ROOT, generation)
        predecessor = module._V84.load_generation(ROOT)
        task = io_task(generation["task_io"])
        paths = {row["locator"]: row for row in task["paths"]}
        for locator in (C16_PATH, SUCCESSOR):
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
        for locator in (C16_PATH, SUCCESSOR):
            self.assertIn(locator, inputs)
        self.assertEqual(
            generation["proof_cases"]["expanded_case_count"],
            predecessor["proof_cases"]["expanded_case_count"] + 6,
        )
        report = module.readiness_report(ROOT, generation)
        self.assertEqual(report["next_ready_phase"], "V1-042S#implementation")
        self.assertEqual(report["invalidated_phase_count"], 178)
        self.assertEqual(report["ready_phase_count"], 1)

    def test_v85_rejects_partial_or_false_transfer_authority(self):
        module = load_module()
        generation = module.load_generation(ROOT)
        broken = copy.deepcopy(generation)
        task = io_task(broken["task_io"])
        task["paths"] = [
            row for row in task["paths"] if row["locator"] != C16_PATH
        ]
        with self.assertRaises(module.ValidationFailure):
            module.validate_generation(ROOT, broken)

        rendered = json.loads(module.render_contract_sources(ROOT)[C16_PATH])
        transfer = profile(rendered, "proc_transfer_profile")
        transfer["worker_proc_ready_layout"][10]["name"] = "worker_filter_sha256"
        with self.assertRaises(module.ValidationFailure):
            module.validate_capture_contract_v16(ROOT, rendered)


if __name__ == "__main__":
    unittest.main()
