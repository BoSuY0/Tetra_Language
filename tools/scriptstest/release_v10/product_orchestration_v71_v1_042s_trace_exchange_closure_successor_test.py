#!/usr/bin/env python3
"""Product Orchestration V71 trace-exchange closure checks."""

from __future__ import annotations

import copy
import hashlib
import importlib.util
import json
from pathlib import Path
import sys
import unittest


ROOT = Path(__file__).resolve().parents[3]
MODULE = ROOT / "scripts/release/v1_0/product_orchestration_v71.py"
V70_MANIFEST = ROOT / "docs/contracts/release/v1-authority-manifest.v70.json"
V70_MANIFEST_SHA256 = (
    "c3519ffa21feceb83f85d48c88d1770deb0fd498fa24b359ce6d9bfc82c08b68"
)
TASK_ID = "V1-042S"
C4 = ROOT / "docs/contracts/release/control-seal-capture-contract.v4.schema.json"
L2 = ROOT / "docs/contracts/release/control-seal-evidence-launch-receipt.v2.schema.json"
C5_PATH = "docs/contracts/release/control-seal-capture-contract.v5.schema.json"
L3_PATH = "docs/contracts/release/control-seal-evidence-launch-receipt.v3.schema.json"
SUCCESSOR = (
    "docs/architecture/control_seal_trace_exchange_closure_successor_v1.md"
)


def load_module():
    if not MODULE.is_file():
        raise AssertionError("V71 trace-exchange closure renderer is unavailable")
    spec = importlib.util.spec_from_file_location("product_orchestration_v71", MODULE)
    if spec is None or spec.loader is None:
        raise AssertionError("V71 trace-exchange closure renderer is unavailable")
    module = importlib.util.module_from_spec(spec)
    sys.modules[spec.name] = module
    spec.loader.exec_module(module)
    return module


def io_task(container):
    return next(row for row in container["tasks"] if row["task_id"] == TASK_ID)


def graph_task(container):
    return next(row for row in container["tasks"] if row["id"] == TASK_ID)


class ProductOrchestrationV71V1042STraceExchangeClosureTest(unittest.TestCase):
    def test_v70_is_immutable_and_c4_endpoint_claim_is_not_replayable(self):
        self.assertEqual(
            hashlib.sha256(V70_MANIFEST.read_bytes()).hexdigest(),
            V70_MANIFEST_SHA256,
        )
        c4 = json.loads(C4.read_text(encoding="utf-8"))
        channel = c4["properties"]["trace_authority_channel_profile"]["const"]
        self.assertEqual(
            channel["provider_authentication"],
            "EXACT_CONTRACT_BOUND_KERNEL_UCRED_AND_EXECUTABLE_IDENTITY",
        )
        self.assertNotIn("identity_digest_domain", channel)
        self.assertNotIn("socket_cookie_source", channel)
        producer = c4["properties"]["producer_argv"]["const"]
        validator = c4["properties"]["validator_argv"]["const"]
        self.assertIn("--trace-authority-fd", producer)
        self.assertNotIn("--trace-authority-fd", validator)

        l2 = json.loads(L2.read_text(encoding="utf-8"))
        required = set(l2["required"])
        self.assertNotIn("trace_authority_identity_sha256", required)
        self.assertNotIn("trace_request_pair_sha256", required)
        self.assertNotIn("trace_exchange_sha256", required)
        self.assertNotIn("trace_request_candidate_hex", required)
        self.assertNotIn("trace_request_worker_hex", required)

    def test_v71_adds_exact_endpoint_identity_and_replayable_exchange(self):
        module = load_module()
        generation = module.load_generation(ROOT)
        module.validate_generation(ROOT, generation)
        c5 = json.loads((ROOT / C5_PATH).read_text(encoding="utf-8"))
        channel = c5["properties"]["trace_authority_channel_profile"]["const"]
        self.assertEqual(
            channel["provider_authentication"],
            "EXACT_CONTRACT_BOUND_KERNEL_UCRED_AND_SOCKET_COOKIE",
        )
        self.assertEqual(
            channel["identity_digest_domain"],
            "tetra.control-seal.trace-authority-endpoint.v1\x00",
        )
        self.assertEqual(channel["socket_cookie_source"], "SO_COOKIE_U64")
        self.assertEqual(channel["request_response_binding"], [
            "RESPONSE_ATTEMPT_EQUALS_REQUEST_ATTEMPT",
            "RESPONSE_PROCESS_IDENTITY_EQUALS_REQUEST_PIDFD_IDENTITY",
            "BOTH_REQUEST_CREDENTIALS_EQUAL_CONTROLLER_CREDENTIAL",
            "BOTH_RESPONSE_CREDENTIALS_EQUAL_ENDPOINT_PEER_CREDENTIAL",
            "RESPONSE_FOLLOWS_BOUND_REQUEST",
        ])

        l3 = json.loads((ROOT / L3_PATH).read_text(encoding="utf-8"))
        required = set(l3["required"])
        for name in (
            "trace_authority_identity_sha256",
            "trace_authority_peer_pid",
            "trace_authority_peer_uid",
            "trace_authority_peer_gid",
            "trace_authority_socket_cookie_u64",
            "trace_request_candidate_hex",
            "trace_request_worker_hex",
            "trace_request_pair_sha256",
            "trace_exchange_rights_counts",
            "trace_exchange_credentials_cmsg_counts",
            "candidate_trace_request_credential_pid",
            "candidate_trace_response_credential_pid",
            "worker_trace_request_credential_pid",
            "worker_trace_response_credential_pid",
            "trace_exchange_sha256",
        ):
            self.assertIn(name, required)
        self.assertEqual(
            l3["properties"]["trace_request_count"]["const"], 2
        )
        self.assertEqual(
            l3["properties"]["trace_request_pair_bytes"]["const"], 256
        )
        self.assertEqual(
            l3["properties"]["trace_exchange_rights_counts"]["const"],
            [1, 0, 1, 0],
        )

        detail = graph_task(generation["task_graph"])["authored_task_detail"]
        self.assertIn("E:" + C5_PATH, detail["files"])
        self.assertIn("E:" + L3_PATH, detail["files"])
        self.assertIn("E:" + SUCCESSOR, detail["files"])
        self.assertIn("C5->L3->S3->X3->Y2->V3", detail["implement"][2])
        self.assertNotIn("C4->L2->S3->X3->Y2->V3", detail["implement"][2])

    def test_v71_recomputes_input_proof_closure_and_preserves_commands(self):
        module = load_module()
        generation = module.load_generation(ROOT)
        module.validate_generation(ROOT, generation)
        predecessor = module._V70.load_generation(ROOT)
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
        for locator in (C5_PATH, L3_PATH, SUCCESSOR):
            self.assertEqual(paths[locator]["access"], "read")
            self.assertIsNone(paths[locator]["output_owner"])
        proof = next(
            row
            for row in generation["proof_modules"]["proof_contracts"]
            if row["task_id"] == TASK_ID
        )
        input_family = next(
            row
            for row in proof["universal_case_families"]
            if row["family_id"] == "U02-INPUT"
        )
        for locator in (C5_PATH, L3_PATH, SUCCESSOR):
            self.assertIn(locator, input_family["selector_ids"])
        self.assertEqual(
            generation["proof_cases"]["expanded_case_count"],
            predecessor["proof_cases"]["expanded_case_count"] + 9,
        )

    def test_v71_rejects_endpoint_identity_or_exchange_omission(self):
        module = load_module()
        generation = module.load_generation(ROOT)
        for key in ("identity_digest_domain", "socket_cookie_source"):
            broken = copy.deepcopy(generation)
            module.TRACE_AUTHORITY_REQUIRED_FIELDS = tuple(
                name for name in module.TRACE_AUTHORITY_REQUIRED_FIELDS if name != key
            )
            with self.assertRaises(module.ValidationFailure):
                module.validate_generation(ROOT, broken)
            module = load_module()

        broken = copy.deepcopy(generation)
        task = io_task(broken["task_io"])
        task["paths"] = [
            row for row in task["paths"] if row["locator"] != L3_PATH
        ]
        with self.assertRaises(module.ValidationFailure):
            module.validate_generation(ROOT, broken)

    def test_v71_keeps_exact_invalidation_and_single_ready_phase(self):
        module = load_module()
        generation = module.load_generation(ROOT)
        module.validate_generation(ROOT, generation)
        report = module.readiness_report(ROOT, generation)
        self.assertEqual(report["next_ready_phase"], "V1-042S#implementation")
        self.assertEqual(report["invalidated_phase_count"], 178)
        self.assertEqual(report["ready_phase_count"], 1)


if __name__ == "__main__":
    unittest.main()
