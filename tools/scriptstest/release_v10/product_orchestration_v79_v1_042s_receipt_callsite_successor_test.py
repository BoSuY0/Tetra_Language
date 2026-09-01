#!/usr/bin/env python3
"""Product Orchestration V79 receipt-readback callsite closure checks."""

from __future__ import annotations

import copy
import hashlib
import importlib.util
import json
from pathlib import Path
import sys
import unittest


ROOT = Path(__file__).resolve().parents[3]
MODULE = ROOT / "scripts/release/v1_0/product_orchestration_v79.py"
V78_MANIFEST = ROOT / "docs/contracts/release/v1-authority-manifest.v78.json"
V78_MANIFEST_SHA256 = (
    "1432228d3f7d28a28ea7b39bf7e563682a614bc9704e04110854810cb328c020"
)
TASK_ID = "V1-042S"
C12_PATH = "docs/contracts/release/control-seal-capture-contract.v12.schema.json"
C13_PATH = "docs/contracts/release/control-seal-capture-contract.v13.schema.json"
L8_PATH = (
    "docs/contracts/release/"
    "control-seal-evidence-launch-receipt.v8.schema.json"
)
L9_PATH = (
    "docs/contracts/release/"
    "control-seal-evidence-launch-receipt.v9.schema.json"
)
MANIFEST_PATH = (
    "docs/contracts/release/control-seal-seccomp-callsite-manifest.v1.json"
)
SUCCESSOR = (
    "docs/architecture/"
    "control_seal_receipt_readback_callsite_binding_successor_v1.md"
)
CALLSITE_IDS = [
    "C7_RECEIPT_READBACK_BEFORE_FSTAT",
    "C7_RECEIPT_READBACK_PREAD64",
    "C7_RECEIPT_READBACK_AFTER_FSTAT",
    "C7_RECEIPT_READBACK_GET_SEALS",
]


def load_module():
    if not MODULE.is_file():
        raise AssertionError("V79 receipt-callsite renderer is unavailable")
    spec = importlib.util.spec_from_file_location(
        "product_orchestration_v79", MODULE
    )
    if spec is None or spec.loader is None:
        raise AssertionError("V79 receipt-callsite renderer is unavailable")
    module = importlib.util.module_from_spec(spec)
    sys.modules[spec.name] = module
    spec.loader.exec_module(module)
    return module


def io_task(container):
    return next(row for row in container["tasks"] if row["task_id"] == TASK_ID)


def graph_task(container):
    return next(row for row in container["tasks"] if row["id"] == TASK_ID)


class ProductOrchestrationV79ReceiptCallsiteTest(unittest.TestCase):
    def test_v78_is_immutable_and_callsite_digest_is_underdetermined(self):
        self.assertEqual(
            hashlib.sha256(V78_MANIFEST.read_bytes()).hexdigest(),
            V78_MANIFEST_SHA256,
        )
        c12 = json.loads((ROOT / C12_PATH).read_text(encoding="utf-8"))
        self.assertNotIn(
            "receipt_seal_readback_callsite_binding_profile",
            c12["properties"],
        )
        profile = c12["properties"][
            "receipt_seal_readback_record_profile"
        ]["const"]
        self.assertIn(
            "C7_R2_CALLSITES_RECOMPUTED_FROM_STATIC_MANIFEST",
            profile["receipt_invariants"],
        )
        self.assertNotIn("callsite_digest_domain", profile)
        self.assertNotIn("callsite_digest_preimage", profile)

        manifest = json.loads(
            (ROOT / MANIFEST_PATH).read_text(encoding="utf-8")
        )
        controller = next(
            row for row in manifest["roles"] if row["role"] == "controller"
        )
        ids = {row["id"] for row in controller["callsites"]}
        self.assertTrue(set(CALLSITE_IDS).isdisjoint(ids))

    def test_v79_defines_exact_callsite_digest_preimage_and_mapping(self):
        module = load_module()
        generation = module.load_generation(ROOT)
        module.validate_generation(ROOT, generation)

        c13 = json.loads((ROOT / C13_PATH).read_text(encoding="utf-8"))
        binding = c13["properties"][
            "receipt_seal_readback_callsite_binding_profile"
        ]["const"]
        self.assertEqual(binding, module.CALLSITE_BINDING_PROFILE)
        self.assertEqual(
            binding["digest_domain"],
            "tetra.control-seal.receipt-readback-callsite.v1\0",
        )
        self.assertEqual(
            binding["digest_preimage"],
            [
                "DOMAIN",
                "C7_R2_PROGRAM_SHA32",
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
        self.assertEqual([row["operation_ordinal_u32"] for row in rows], [0, 1, 2, 3])
        self.assertEqual([row["syscall_nr_u32"] for row in rows], [5, 17, 5, 72])
        self.assertEqual(
            [row["record_field"] for row in rows],
            [
                "before_fstat_callsite_sha256",
                "pread64_callsite_sha256",
                "after_fstat_callsite_sha256",
                "seal_readback_callsite_sha256",
            ],
        )
        self.assertEqual(
            c13["properties"]["producer_argv"]["const"][0],
            "tetra-control-seal-capture-v13",
        )
        self.assertEqual(
            c13["properties"]["validator_argv"]["const"][0],
            "tetra-control-seal-verify-v13",
        )

        l9 = json.loads((ROOT / L9_PATH).read_text(encoding="utf-8"))
        replay = l9["properties"][
            "bootstrap_reservation_replay_profile"
        ]["const"]
        self.assertEqual(replay, module.L9_REPLAY_PROFILE)
        self.assertEqual(
            replay["receipt_readback_callsite_binding_profile"],
            "ControlSealReceiptReadbackCallsiteBindingV1",
        )
        self.assertEqual(
            replay["receipt_readback_callsite_source"],
            "EXACT_C13_RUNTIME_INPUT_CLOSURE",
        )

        detail = graph_task(generation["task_graph"])["authored_task_detail"]
        for path in (C13_PATH, L9_PATH, SUCCESSOR):
            self.assertIn("E:" + path, detail["files"])
        self.assertIn("C13->L9->S3->X3->Y2->V3", detail["implement"][2])
        self.assertNotIn("C12->L8->S3->X3->Y2->V3", detail["implement"][2])

    def test_v79_recomputes_proof_and_invalidation_closure(self):
        module = load_module()
        generation = module.load_generation(ROOT)
        module.validate_generation(ROOT, generation)
        predecessor = module._V78.load_generation(ROOT)
        task = io_task(generation["task_io"])
        paths = {row["locator"]: row for row in task["paths"]}
        for locator in (C13_PATH, L9_PATH, SUCCESSOR):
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
        for locator in (C13_PATH, L9_PATH, SUCCESSOR):
            self.assertIn(locator, inputs)
        self.assertEqual(
            generation["proof_cases"]["expanded_case_count"],
            predecessor["proof_cases"]["expanded_case_count"] + 9,
        )
        report = module.readiness_report(ROOT, generation)
        self.assertEqual(report["next_ready_phase"], "V1-042S#implementation")
        self.assertEqual(report["invalidated_phase_count"], 178)
        self.assertEqual(report["ready_phase_count"], 1)

    def test_v79_rejects_unbound_or_ambiguous_callsite_profiles(self):
        module = load_module()
        generation = module.load_generation(ROOT)
        broken = copy.deepcopy(generation)
        task = io_task(broken["task_io"])
        task["paths"] = [
            row for row in task["paths"] if row["locator"] != L9_PATH
        ]
        with self.assertRaises(module.ValidationFailure):
            module.validate_generation(ROOT, broken)

        module = load_module()
        generation = module.load_generation(ROOT)
        broken_binding = copy.deepcopy(module.CALLSITE_BINDING_PROFILE)
        broken_binding["digest_preimage"] = ["DOMAIN", "C7_R2_PROGRAM_SHA32"]
        module.CALLSITE_BINDING_PROFILE = broken_binding
        with self.assertRaises(module.ValidationFailure):
            module.validate_generation(ROOT, generation)

        module = load_module()
        generation = module.load_generation(ROOT)
        broken_binding = copy.deepcopy(module.CALLSITE_BINDING_PROFILE)
        broken_binding["callsites"][1]["manifest_callsite_id"] = CALLSITE_IDS[0]
        module.CALLSITE_BINDING_PROFILE = broken_binding
        with self.assertRaises(module.ValidationFailure):
            module.validate_generation(ROOT, generation)

        module = load_module()
        generation = module.load_generation(ROOT)
        broken_replay = copy.deepcopy(module.L9_REPLAY_PROFILE)
        broken_replay["receipt_readback_callsite_source"] = "RECORD_SELF_REPORT"
        module.L9_REPLAY_PROFILE = broken_replay
        with self.assertRaises(module.ValidationFailure):
            module.validate_generation(ROOT, generation)


if __name__ == "__main__":
    unittest.main()
