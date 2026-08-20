#!/usr/bin/env python3
"""Product Orchestration V72 trace-authority attestation checks."""

from __future__ import annotations

import copy
import hashlib
import importlib.util
import json
from pathlib import Path
import sys
import unittest


ROOT = Path(__file__).resolve().parents[3]
MODULE = ROOT / "scripts/release/v1_0/product_orchestration_v72.py"
V71_MANIFEST = ROOT / "docs/contracts/release/v1-authority-manifest.v71.json"
V71_MANIFEST_SHA256 = (
    "a01c1ffd657c34e1dbbbc7f67184055154745ecb91f64e61b88dc55a756c5ccd"
)
TASK_ID = "V1-042S"
C5 = ROOT / "docs/contracts/release/control-seal-capture-contract.v5.schema.json"
L3 = ROOT / "docs/contracts/release/control-seal-evidence-launch-receipt.v3.schema.json"
C6_PATH = "docs/contracts/release/control-seal-capture-contract.v6.schema.json"
L4_PATH = "docs/contracts/release/control-seal-evidence-launch-receipt.v4.schema.json"
SUCCESSOR = (
    "docs/architecture/"
    "control_seal_trace_authority_attestation_successor_v1.md"
)


def load_module():
    if not MODULE.is_file():
        raise AssertionError(
            "V72 trace-authority attestation renderer is unavailable"
        )
    spec = importlib.util.spec_from_file_location("product_orchestration_v72", MODULE)
    if spec is None or spec.loader is None:
        raise AssertionError(
            "V72 trace-authority attestation renderer is unavailable"
        )
    module = importlib.util.module_from_spec(spec)
    sys.modules[spec.name] = module
    spec.loader.exec_module(module)
    return module


def io_task(container):
    return next(row for row in container["tasks"] if row["task_id"] == TASK_ID)


def graph_task(container):
    return next(row for row in container["tasks"] if row["id"] == TASK_ID)


class ProductOrchestrationV72V1042STraceAuthorityAttestationTest(
    unittest.TestCase
):
    def test_v71_is_immutable_and_l3_is_controller_forgeable(self):
        self.assertEqual(
            hashlib.sha256(V71_MANIFEST.read_bytes()).hexdigest(),
            V71_MANIFEST_SHA256,
        )
        c5 = json.loads(C5.read_text(encoding="utf-8"))
        channel = c5["properties"]["trace_authority_channel_profile"]["const"]
        self.assertEqual(
            channel["provider_authentication"],
            "EXACT_CONTRACT_BOUND_KERNEL_UCRED_AND_SOCKET_COOKIE",
        )
        self.assertEqual(channel["response_count"], 2)
        self.assertEqual(
            channel["response_record"], "TetraTraceIsolationReceiptV1"
        )
        self.assertNotIn("attestation_public_key", channel)
        self.assertNotIn("finalize_request_record", channel)
        self.assertNotIn("attestation_response_record", channel)

        l3 = json.loads(L3.read_text(encoding="utf-8"))
        required = set(l3["required"])
        self.assertNotIn("trace_finalize_request_hex", required)
        self.assertNotIn("trace_authority_attestation_hex", required)
        self.assertNotIn("trace_authority_signature_ed25519_hex", required)
        self.assertNotIn("trace_authority_public_key_ed25519_hex", required)

        # C5/L3 contains only public byte strings and unkeyed SHA-256 roots.
        # The no-fd4 validator can recompute them, but cannot distinguish a
        # controller-authored transcript from one produced by the fd4 peer.
        encoded = json.dumps(
            {
                "channel": channel,
                "l3_properties": l3["properties"],
            },
            sort_keys=True,
        )
        self.assertNotIn("Ed25519", encoded)
        self.assertNotIn("signature", encoded.lower())

    def test_v72_adds_contract_bound_signed_finalize_attestation(self):
        module = load_module()
        generation = module.load_generation(ROOT)
        module.validate_generation(ROOT, generation)

        c6 = json.loads((ROOT / C6_PATH).read_text(encoding="utf-8"))
        channel = c6["properties"]["trace_authority_channel_profile"]["const"]
        self.assertEqual(
            channel["provider_authentication"],
            "CONTRACT_BOUND_ED25519_TRANSCRIPT_AUTHORITY_AND_KERNEL_ENDPOINT",
        )
        self.assertEqual(
            channel["attestation_signature_algorithm"], "Ed25519"
        )
        self.assertEqual(channel["pidfd_request_count"], 2)
        self.assertEqual(channel["finalize_request_count"], 1)
        self.assertEqual(channel["attestation_response_count"], 1)
        self.assertEqual(
            channel["finalize_request_record"],
            "TetraTraceExchangeFinalizeV1",
        )
        self.assertEqual(
            channel["attestation_response_record"],
            "TetraTraceAuthorityAttestationV1",
        )
        self.assertIn(
            "trace_authority_public_key_ed25519_hex", c6["required"]
        )
        self.assertIn("trace_authority_key_id_sha256", c6["required"])

        l4 = json.loads((ROOT / L4_PATH).read_text(encoding="utf-8"))
        required = set(l4["required"])
        for name in (
            "trace_authority_public_key_ed25519_hex",
            "trace_authority_key_id_sha256",
            "trace_finalize_request_hex",
            "trace_finalize_request_sha256",
            "trace_authority_attestation_hex",
            "trace_authority_attestation_sha256",
            "trace_authority_signature_ed25519_hex",
            "trace_attestation_received_monotonic_ns_u64",
        ):
            self.assertIn(name, required)
        self.assertEqual(
            l4["properties"]["trace_finalize_request_bytes"]["const"], 256
        )
        self.assertEqual(
            l4["properties"]["trace_authority_attestation_bytes"]["const"],
            512,
        )

        detail = graph_task(generation["task_graph"])["authored_task_detail"]
        self.assertIn("E:" + C6_PATH, detail["files"])
        self.assertIn("E:" + L4_PATH, detail["files"])
        self.assertIn("E:" + SUCCESSOR, detail["files"])
        self.assertIn("C6->L4->S3->X3->Y2->V3", detail["implement"][2])
        self.assertNotIn("C5->L3->S3->X3->Y2->V3", detail["implement"][2])

    def test_v72_recomputes_proof_closure_and_preserves_task_commands(self):
        module = load_module()
        generation = module.load_generation(ROOT)
        module.validate_generation(ROOT, generation)
        predecessor = module._V71.load_generation(ROOT)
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
            self.assertEqual(
                commands[command_id], predecessor_commands[command_id]
            )
        paths = {row["locator"]: row for row in task["paths"]}
        for locator in (C6_PATH, L4_PATH, SUCCESSOR):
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
        for locator in (C6_PATH, L4_PATH, SUCCESSOR):
            self.assertIn(locator, inputs)
        self.assertEqual(
            generation["proof_cases"]["expanded_case_count"],
            predecessor["proof_cases"]["expanded_case_count"] + 9,
        )

    def test_v72_rejects_signature_or_finalize_omission(self):
        module = load_module()
        generation = module.load_generation(ROOT)
        for key in (
            "attestation_signature_algorithm",
            "finalize_request_record",
            "attestation_response_record",
        ):
            broken = copy.deepcopy(generation)
            module.TRACE_AUTHORITY_REQUIRED_FIELDS = tuple(
                name
                for name in module.TRACE_AUTHORITY_REQUIRED_FIELDS
                if name != key
            )
            with self.assertRaises(module.ValidationFailure):
                module.validate_generation(ROOT, broken)
            module = load_module()

        broken = copy.deepcopy(generation)
        task = io_task(broken["task_io"])
        task["paths"] = [
            row for row in task["paths"] if row["locator"] != L4_PATH
        ]
        with self.assertRaises(module.ValidationFailure):
            module.validate_generation(ROOT, broken)

    def test_v72_keeps_exact_invalidation_and_single_ready_phase(self):
        module = load_module()
        generation = module.load_generation(ROOT)
        module.validate_generation(ROOT, generation)
        report = module.readiness_report(ROOT, generation)
        self.assertEqual(report["next_ready_phase"], "V1-042S#implementation")
        self.assertEqual(report["invalidated_phase_count"], 178)
        self.assertEqual(report["ready_phase_count"], 1)


if __name__ == "__main__":
    unittest.main()
