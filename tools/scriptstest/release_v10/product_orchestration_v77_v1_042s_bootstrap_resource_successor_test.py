#!/usr/bin/env python3
"""Product Orchestration V77 bootstrap-resource closure checks."""

from __future__ import annotations

import copy
import hashlib
import importlib.util
import json
from pathlib import Path
import sys
import unittest


ROOT = Path(__file__).resolve().parents[3]
MODULE = ROOT / "scripts/release/v1_0/product_orchestration_v77.py"
V76_MANIFEST = ROOT / "docs/contracts/release/v1-authority-manifest.v76.json"
V76_MANIFEST_SHA256 = (
    "bc6b524bcd8d1d572bfa36c01dadb6ea3f1a758850480401d6cd0791e7f736d5"
)
TASK_ID = "V1-042S"
C10_PATH = "docs/contracts/release/control-seal-capture-contract.v10.schema.json"
C11_PATH = "docs/contracts/release/control-seal-capture-contract.v11.schema.json"
L6_PATH = (
    "docs/contracts/release/"
    "control-seal-evidence-launch-receipt.v6.schema.json"
)
L7_PATH = (
    "docs/contracts/release/"
    "control-seal-evidence-launch-receipt.v7.schema.json"
)
SUCCESSOR = (
    "docs/architecture/"
    "control_seal_bootstrap_resource_materialization_successor_v1.md"
)


def load_module():
    if not MODULE.is_file():
        raise AssertionError("V77 bootstrap-resource renderer is unavailable")
    spec = importlib.util.spec_from_file_location(
        "product_orchestration_v77", MODULE
    )
    if spec is None or spec.loader is None:
        raise AssertionError("V77 bootstrap-resource renderer is unavailable")
    module = importlib.util.module_from_spec(spec)
    sys.modules[spec.name] = module
    spec.loader.exec_module(module)
    return module


def io_task(container):
    return next(row for row in container["tasks"] if row["task_id"] == TASK_ID)


def graph_task(container):
    return next(row for row in container["tasks"] if row["id"] == TASK_ID)


class ProductOrchestrationV77BootstrapResourceTest(unittest.TestCase):
    def test_v76_is_immutable_and_leaves_resource_replay_underdetermined(self):
        self.assertEqual(
            hashlib.sha256(V76_MANIFEST.read_bytes()).hexdigest(),
            V76_MANIFEST_SHA256,
        )
        c10 = json.loads((ROOT / C10_PATH).read_text(encoding="utf-8"))
        l6 = json.loads((ROOT / L6_PATH).read_text(encoding="utf-8"))
        identity = c10["properties"]["digest_preimage_profiles"]["const"][
            "bootstrap_descriptor_identity"
        ]
        self.assertEqual(
            identity["class_extension"],
            "CLASS_U32LE||FLAGS_U32LE||PRIMARY_SHA32||SECONDARY_SHA32",
        )
        self.assertNotIn("bootstrap_resource_materialization_profile", c10["properties"])
        self.assertNotIn("bootstrap_capability_envelope_hex", l6["properties"])
        self.assertNotIn("bootstrap_resource_receipt_hex", l6["properties"])

    def test_v77_closes_exact_resource_bytes_and_identity_extensions(self):
        module = load_module()
        generation = module.load_generation(ROOT)
        module.validate_generation(ROOT, generation)

        c11 = json.loads((ROOT / C11_PATH).read_text(encoding="utf-8"))
        profile = c11["properties"][
            "bootstrap_resource_materialization_profile"
        ]["const"]
        self.assertEqual(profile, module.RESOURCE_PROFILE)
        self.assertEqual(profile["record_bytes"], 1536)
        self.assertEqual(profile["raw_object_count"], 8)
        self.assertEqual(profile["descriptor_row_count"], 9)
        self.assertEqual(profile["class_flags_u32"], 0)
        self.assertEqual(
            [row["ordinal"] for row in profile["object_extensions"]],
            list(range(9)),
        )
        self.assertEqual(
            profile["object_extensions"][5],
            {
                "ordinal": 5,
                "class": "IMMUTABLE_FILE",
                "primary": "RTM_LINK_EVIDENCE_SHA32",
                "secondary": "CAPTURE_CONTRACT_SHA32",
            },
        )

        l7 = json.loads((ROOT / L7_PATH).read_text(encoding="utf-8"))
        self.assertEqual(
            l7["properties"]["schema"]["const"],
            "tetra.v1.control-seal-evidence-launch-receipt.v7",
        )
        for field in module.L7_RESOURCE_FIELDS:
            self.assertIn(field, l7["required"])
            self.assertIn(field, l7["properties"])
        self.assertEqual(
            l7["properties"]["bootstrap_resource_replay_profile"]["const"],
            module.L7_REPLAY_PROFILE,
        )

        detail = graph_task(generation["task_graph"])["authored_task_detail"]
        for path in (C11_PATH, L7_PATH, SUCCESSOR):
            self.assertIn("E:" + path, detail["files"])
        self.assertIn("C11->L7->S3->X3->Y2->V3", detail["implement"][2])
        self.assertNotIn("C10->L6->S3->X3->Y2->V3", detail["implement"][2])

    def test_v77_recomputes_proof_and_invalidation_closure(self):
        module = load_module()
        generation = module.load_generation(ROOT)
        module.validate_generation(ROOT, generation)
        predecessor = module._V76.load_generation(ROOT)
        task = io_task(generation["task_io"])
        paths = {row["locator"]: row for row in task["paths"]}
        for locator in (C11_PATH, L7_PATH, SUCCESSOR):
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
        for locator in (C11_PATH, L7_PATH, SUCCESSOR):
            self.assertIn(locator, inputs)
        self.assertEqual(
            generation["proof_cases"]["expanded_case_count"],
            predecessor["proof_cases"]["expanded_case_count"] + 9,
        )
        report = module.readiness_report(ROOT, generation)
        self.assertEqual(report["next_ready_phase"], "V1-042S#implementation")
        self.assertEqual(report["invalidated_phase_count"], 178)
        self.assertEqual(report["ready_phase_count"], 1)

    def test_v77_rejects_missing_bytes_and_self_reported_extensions(self):
        module = load_module()
        generation = module.load_generation(ROOT)

        broken = copy.deepcopy(generation)
        task = io_task(broken["task_io"])
        task["paths"] = [
            row for row in task["paths"] if row["locator"] != L7_PATH
        ]
        with self.assertRaises(module.ValidationFailure):
            module.validate_generation(ROOT, broken)

        module = load_module()
        generation = module.load_generation(ROOT)
        broken_profile = copy.deepcopy(module.RESOURCE_PROFILE)
        broken_profile["object_extensions"][1]["primary"] = "SELF_REPORTED_SHA32"
        module.RESOURCE_PROFILE = broken_profile
        with self.assertRaises(module.ValidationFailure):
            module.validate_generation(ROOT, generation)

        module = load_module()
        generation = module.load_generation(ROOT)
        broken_profile = copy.deepcopy(module.L7_REPLAY_PROFILE)
        broken_profile["envelope_source"] = "DIGEST_ONLY"
        module.L7_REPLAY_PROFILE = broken_profile
        with self.assertRaises(module.ValidationFailure):
            module.validate_generation(ROOT, generation)


if __name__ == "__main__":
    unittest.main()
