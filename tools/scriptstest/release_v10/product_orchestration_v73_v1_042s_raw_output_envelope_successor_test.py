#!/usr/bin/env python3
"""Product Orchestration V73 raw-output envelope successor checks."""

from __future__ import annotations

import copy
import hashlib
import importlib.util
import json
from pathlib import Path
import sys
import unittest


ROOT = Path(__file__).resolve().parents[3]
MODULE = ROOT / "scripts/release/v1_0/product_orchestration_v73.py"
V72_MANIFEST = ROOT / "docs/contracts/release/v1-authority-manifest.v72.json"
V72_MANIFEST_SHA256 = (
    "3154f994ab91dd073c0cc34f00a70cae632bf76aa1ef3fa3bed69ee93332e0f1"
)
TASK_ID = "V1-042S"
DECISION = (
    ROOT
    / ".workflow/tetra-v1-roadmap-ultra-rearchitecture/decisions/"
    "ADR-CONTROL-SEAL-EVIDENCE-V1.md"
)
C6 = ROOT / "docs/contracts/release/control-seal-capture-contract.v6.schema.json"
C7_PATH = "docs/contracts/release/control-seal-capture-contract.v7.schema.json"
SUCCESSOR = (
    "docs/architecture/"
    "control_seal_raw_output_envelope_successor_v1.md"
)


def load_module():
    if not MODULE.is_file():
        raise AssertionError("V73 raw-output envelope renderer is unavailable")
    spec = importlib.util.spec_from_file_location("product_orchestration_v73", MODULE)
    if spec is None or spec.loader is None:
        raise AssertionError("V73 raw-output envelope renderer is unavailable")
    module = importlib.util.module_from_spec(spec)
    sys.modules[spec.name] = module
    spec.loader.exec_module(module)
    return module


def io_task(container):
    return next(row for row in container["tasks"] if row["task_id"] == TASK_ID)


def graph_task(container):
    return next(row for row in container["tasks"] if row["id"] == TASK_ID)


def option_value(argv, option):
    return argv[argv.index(option) + 1]


class ProductOrchestrationV73V1042SRawOutputEnvelopeTest(unittest.TestCase):
    def test_v72_is_immutable_and_has_no_distinct_y2_output_format(self):
        self.assertEqual(
            hashlib.sha256(V72_MANIFEST.read_bytes()).hexdigest(),
            V72_MANIFEST_SHA256,
        )
        c6 = json.loads(C6.read_text(encoding="utf-8"))
        closure = c6["properties"]["runtime_input_closure_profile"]["const"]
        raw_bundle = c6["properties"]["raw_bundle_profile"]["const"]
        producer_argv = c6["properties"]["producer_argv"]["const"]
        validator_argv = c6["properties"]["validator_argv"]["const"]

        self.assertEqual(closure["producer_output_fd"], 18)
        self.assertEqual(option_value(producer_argv, "--output-fd"), "18")
        self.assertEqual(option_value(validator_argv, "--raw-evidence-fd"), "3")
        self.assertEqual(raw_bundle["object_count"], 14)
        self.assertEqual(raw_bundle["bundle_bytes_u64"], "3510272")
        self.assertNotIn(
            "raw_evidence_output_envelope_profile", c6["properties"]
        )

        decision_text = " ".join(
            DECISION.read_text(encoding="utf-8").split()
        )
        self.assertIn(
            "Y2 and V3 are not members of the bundle: Y2 authenticates the "
            "sealed bundle and V3 evaluates Y2 afterward.",
            decision_text,
        )

    def test_v73_adds_exact_single_fd_raw_bundle_and_y2_envelope(self):
        module = load_module()
        generation = module.load_generation(ROOT)
        module.validate_generation(ROOT, generation)

        c7 = json.loads((ROOT / C7_PATH).read_text(encoding="utf-8"))
        self.assertEqual(
            c7["properties"]["schema"]["const"],
            "tetra.v1.control-seal-capture-contract.v7",
        )
        self.assertIn("raw_evidence_output_envelope_profile", c7["required"])
        envelope = c7["properties"][
            "raw_evidence_output_envelope_profile"
        ]["const"]
        self.assertEqual(envelope, module.RAW_OUTPUT_ENVELOPE_PROFILE)
        self.assertEqual(envelope["name"], "ControlSealRawEvidenceOutputEnvelopeV1")
        self.assertEqual(envelope["abi"], 1)
        self.assertEqual(envelope["header_bytes"], 4096)
        self.assertEqual(envelope["total_bytes_u64"], "3579904")
        self.assertEqual(envelope["raw_bundle_offset_u64"], "4096")
        self.assertEqual(envelope["raw_bundle_bytes_u64"], "3510272")
        self.assertEqual(envelope["y2_offset_u64"], "3514368")
        self.assertEqual(envelope["y2_slot_bytes_u64"], "65536")
        self.assertEqual(
            envelope["root_digest_domain"],
            "tetra.control-seal.raw-output-envelope.v1\u0000",
        )
        self.assertEqual(envelope["producer_fd"], 18)
        self.assertEqual(envelope["validator_fd"], 3)
        self.assertEqual(envelope["path_fallback"], "FORBIDDEN")
        self.assertEqual(envelope["y2_tail"], "ZERO")

        closure = c7["properties"]["runtime_input_closure_profile"]["const"]
        self.assertEqual(
            closure["producer_output_format"],
            "ControlSealRawEvidenceOutputEnvelopeV1",
        )
        self.assertEqual(closure["validator_input_fd"], 3)
        self.assertEqual(
            closure["validator_input_format"],
            "ControlSealRawEvidenceOutputEnvelopeV1",
        )
        producer = c7["properties"]["producer_argv"]["const"]
        validator = c7["properties"]["validator_argv"]["const"]
        self.assertEqual(producer[0], "tetra-control-seal-capture-v7")
        self.assertEqual(validator[0], "tetra-control-seal-verify-v7")

        detail = graph_task(generation["task_graph"])["authored_task_detail"]
        self.assertIn("E:" + C7_PATH, detail["files"])
        self.assertIn("E:" + SUCCESSOR, detail["files"])
        self.assertIn("C7->L4->S3->X3->Y2->V3", detail["implement"][2])
        self.assertNotIn("C6->L4->S3->X3->Y2->V3", detail["implement"][2])
        self.assertIn(
            "ControlSealRawEvidenceOutputEnvelopeV1", detail["implement"][2]
        )

    def test_v73_recomputes_proof_closure_and_preserves_task_commands(self):
        module = load_module()
        generation = module.load_generation(ROOT)
        module.validate_generation(ROOT, generation)
        predecessor = module._V72.load_generation(ROOT)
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
        for locator in (C7_PATH, SUCCESSOR):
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
        for locator in (C7_PATH, SUCCESSOR):
            self.assertIn(locator, inputs)
        self.assertEqual(
            generation["proof_cases"]["expanded_case_count"],
            predecessor["proof_cases"]["expanded_case_count"] + 6,
        )

    def test_v73_rejects_envelope_omission_or_layout_mutation(self):
        module = load_module()
        generation = module.load_generation(ROOT)

        broken = copy.deepcopy(generation)
        task = io_task(broken["task_io"])
        task["paths"] = [
            row for row in task["paths"] if row["locator"] != C7_PATH
        ]
        with self.assertRaises(module.ValidationFailure):
            module.validate_generation(ROOT, broken)

        module = load_module()
        generation = module.load_generation(ROOT)
        broken_profile = copy.deepcopy(module.RAW_OUTPUT_ENVELOPE_PROFILE)
        broken_profile["y2_offset_u64"] = "3514369"
        module.RAW_OUTPUT_ENVELOPE_PROFILE = broken_profile
        with self.assertRaises(module.ValidationFailure):
            module.validate_generation(ROOT, generation)

        module = load_module()
        generation = module.load_generation(ROOT)
        broken = copy.deepcopy(generation)
        detail = graph_task(broken["task_graph"])["authored_task_detail"]
        detail["implement"][2] = detail["implement"][2].replace(
            "ControlSealRawEvidenceOutputEnvelopeV1", "raw output"
        )
        with self.assertRaises(module.ValidationFailure):
            module.validate_generation(ROOT, broken)

    def test_v73_keeps_exact_invalidation_and_single_ready_phase(self):
        module = load_module()
        generation = module.load_generation(ROOT)
        module.validate_generation(ROOT, generation)
        report = module.readiness_report(ROOT, generation)
        self.assertEqual(report["next_ready_phase"], "V1-042S#implementation")
        self.assertEqual(report["invalidated_phase_count"], 178)
        self.assertEqual(report["ready_phase_count"], 1)


if __name__ == "__main__":
    unittest.main()
