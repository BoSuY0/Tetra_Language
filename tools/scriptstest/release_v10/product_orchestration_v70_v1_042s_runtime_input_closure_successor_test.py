#!/usr/bin/env python3
"""Product Orchestration V70 V1-042S runtime-input closure checks."""

from __future__ import annotations

import copy
import hashlib
import importlib.util
import json
from pathlib import Path
import sys
import unittest


ROOT = Path(__file__).resolve().parents[3]
MODULE = ROOT / "scripts/release/v1_0/product_orchestration_v70.py"
V69_MANIFEST = ROOT / "docs/contracts/release/v1-authority-manifest.v69.json"
V69_MANIFEST_SHA256 = (
    "853439bde51d2c30702e3c4fdb7d5f8305fdf8324e5d8d1c83a6ce2b14c58804"
)
TASK_ID = "V1-042S"
C3 = ROOT / "docs/contracts/release/control-seal-capture-contract.v3.schema.json"
C4_PATH = "docs/contracts/release/control-seal-capture-contract.v4.schema.json"
SUCCESSOR = (
    "docs/architecture/"
    "control_seal_runtime_input_closure_successor_v1.md"
)

PRODUCER_ARGV = [
    "tetra-control-seal-capture-v4",
    "--contract-fd", "3",
    "--trace-authority-fd", "4",
    "--candidate-elf-fd", "5",
    "--worker-elf-fd", "6",
    "--controller-elf-fd", "7",
    "--policy-template-fd", "8",
    "--callsite-manifest-fd", "9",
    "--compiler-receipt-fd", "10",
    "--seccomp-object-bundle-fd", "11",
    "--candidate-policy-fd", "12",
    "--worker-policy-fd", "13",
    "--controller-policy-fd", "14",
    "--seccomp-final-fd", "15",
    "--rtm-manifest-fd", "16",
    "--rtm-link-evidence-fd", "17",
    "--output-fd", "18",
]

VALIDATOR_ARGV = [
    "tetra-control-seal-verify-v4",
    "--raw-evidence-fd", "3",
    "--contract-fd", "4",
    "--candidate-elf-fd", "5",
    "--worker-elf-fd", "6",
    "--controller-elf-fd", "7",
    "--policy-template-fd", "8",
    "--callsite-manifest-fd", "9",
    "--compiler-receipt-fd", "10",
    "--seccomp-object-bundle-fd", "11",
    "--candidate-policy-fd", "12",
    "--worker-policy-fd", "13",
    "--controller-policy-fd", "14",
    "--seccomp-final-fd", "15",
    "--rtm-manifest-fd", "16",
    "--rtm-link-evidence-fd", "17",
    "--verdict-fd", "18",
]


def load_module():
    if not MODULE.is_file():
        raise AssertionError("V70 runtime-input closure renderer is unavailable")
    spec = importlib.util.spec_from_file_location("product_orchestration_v70", MODULE)
    if spec is None or spec.loader is None:
        raise AssertionError("V70 runtime-input closure renderer is unavailable")
    module = importlib.util.module_from_spec(spec)
    sys.modules[spec.name] = module
    spec.loader.exec_module(module)
    return module


def io_task(container):
    return next(row for row in container["tasks"] if row["task_id"] == TASK_ID)


def graph_task(container):
    return next(row for row in container["tasks"] if row["id"] == TASK_ID)


class ProductOrchestrationV70V1042SRuntimeInputClosureTest(unittest.TestCase):
    def test_v69_is_immutable_and_c3_has_no_executable_policy_or_verifier_inputs(self):
        self.assertEqual(
            hashlib.sha256(V69_MANIFEST.read_bytes()).hexdigest(),
            V69_MANIFEST_SHA256,
        )
        schema = json.loads(C3.read_text(encoding="utf-8"))
        producer = schema["properties"]["producer_argv"]["const"]
        validator = schema["properties"]["validator_argv"]["const"]
        self.assertEqual(
            producer,
            [
                "tetra-control-seal-capture-v3",
                "--contract-fd", "3",
                "--trace-receipt-fd", "4",
                "--output-fd", "5",
            ],
        )
        self.assertEqual(
            validator,
            [
                "tetra-control-seal-verify-v3",
                "--raw-evidence-fd", "3",
                "--verdict-fd", "4",
            ],
        )
        missing_producer = {
            "--candidate-elf-fd",
            "--worker-elf-fd",
            "--controller-elf-fd",
            "--seccomp-final-fd",
            "--rtm-link-evidence-fd",
        }
        missing_validator = missing_producer | {"--callsite-manifest-fd"}
        self.assertTrue(missing_producer.isdisjoint(producer))
        self.assertTrue(missing_validator.isdisjoint(validator))

        manifest = json.loads(
            (
                ROOT
                / "docs/contracts/release/"
                "control-seal-seccomp-callsite-manifest.v1.json"
            ).read_text(encoding="utf-8")
        )
        owners = {
            (row["elf_owner"]["path"], row["elf_owner"]["sha256"])
            for row in manifest["roles"]
        }
        self.assertEqual(len(owners), 1)
        owner_path, _ = next(iter(owners))
        self.assertIn("testdata/control_seal_v3_runtime", owner_path)

    def test_v70_adds_one_closed_descriptor_only_runtime_input_contract(self):
        module = load_module()
        generation = module.load_generation(ROOT)
        module.validate_generation(ROOT, generation)
        schema = json.loads((ROOT / C4_PATH).read_text(encoding="utf-8"))
        self.assertEqual(
            schema["properties"]["producer_argv"]["const"], PRODUCER_ARGV
        )
        self.assertEqual(
            schema["properties"]["validator_argv"]["const"], VALIDATOR_ARGV
        )
        self.assertEqual(
            schema["properties"]["runtime_input_closure_profile"]["const"][
                "descriptor_count"
            ],
            14,
        )
        self.assertEqual(
            schema["properties"]["trace_authority_channel_profile"]["const"][
                "transport"
            ],
            "AF_UNIX_SOCK_SEQPACKET_CLOEXEC_PASSCRED_SCM_RIGHTS",
        )

        detail = graph_task(generation["task_graph"])["authored_task_detail"]
        self.assertIn("E:" + C4_PATH, detail["files"])
        self.assertIn("E:" + SUCCESSOR, detail["files"])
        self.assertIn("C4->L2->S3->X3->Y2->V3", detail["implement"][2])
        self.assertNotIn("C3->L2->S3->X3->Y2->V3", detail["implement"][2])
        self.assertIn("acceptance-runtime", detail["residual_nonclaims"][0])

    def test_v70_recomputes_exact_input_proof_closure_and_preserves_commands(self):
        module = load_module()
        generation = module.load_generation(ROOT)
        module.validate_generation(ROOT, generation)
        predecessor = module._V69.load_generation(ROOT)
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
        for locator in (C4_PATH, SUCCESSOR):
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
        self.assertIn(C4_PATH, input_family["selector_ids"])
        self.assertIn(SUCCESSOR, input_family["selector_ids"])
        self.assertTrue(
            all(
                C4_PATH in row["input_locator_ids"]
                and SUCCESSOR in row["input_locator_ids"]
                for row in proof["done_claims"]
            )
        )
        self.assertEqual(
            generation["proof_cases"]["expanded_case_count"],
            predecessor["proof_cases"]["expanded_case_count"] + 6,
        )

    def test_v70_rejects_partial_runtime_input_argv(self):
        module = load_module()
        generation = module.load_generation(ROOT)
        broken = copy.deepcopy(generation)
        module.RUNTIME_INPUT_REQUIRED_OPTIONS = tuple(
            option
            for option in module.RUNTIME_INPUT_REQUIRED_OPTIONS
            if option != "--controller-elf-fd"
        )
        with self.assertRaises(module.ValidationFailure):
            module.validate_generation(ROOT, broken)

    def test_v70_rejects_a_partial_successor_input_projection(self):
        module = load_module()
        generation = module.load_generation(ROOT)
        broken = copy.deepcopy(generation)
        task = io_task(broken["task_io"])
        task["paths"] = [
            row for row in task["paths"] if row["locator"] != C4_PATH
        ]
        with self.assertRaises(module.ValidationFailure):
            module.validate_generation(ROOT, broken)


if __name__ == "__main__":
    unittest.main()
