#!/usr/bin/env python3
"""Product Orchestration V84 activation-observation authority checks."""

from __future__ import annotations

import copy
import hashlib
import importlib.util
import json
from pathlib import Path
import sys
import unittest


ROOT = Path(__file__).resolve().parents[3]
MODULE = ROOT / "scripts/release/v1_0/product_orchestration_v84.py"
V83_MANIFEST = ROOT / "docs/contracts/release/v1-authority-manifest.v83.json"
V83_MANIFEST_SHA256 = (
    "5cec6d27687bb4abee04aa205e19401384a2ee34526dea5b08152b6d9a2b35c3"
)
TASK_ID = "V1-042S"
SUCCESSOR = (
    "docs/architecture/"
    "control_seal_capture_activation_observation_successor_v1.md"
)


def load_module():
    if not MODULE.is_file():
        raise AssertionError("V84 activation-observation renderer is unavailable")
    spec = importlib.util.spec_from_file_location(
        "product_orchestration_v84", MODULE
    )
    if spec is None or spec.loader is None:
        raise AssertionError("V84 activation-observation renderer is unavailable")
    module = importlib.util.module_from_spec(spec)
    sys.modules[spec.name] = module
    spec.loader.exec_module(module)
    return module


def io_task(container):
    return next(row for row in container["tasks"] if row["task_id"] == TASK_ID)


def graph_task(container):
    return next(row for row in container["tasks"] if row["id"] == TASK_ID)


class ProductOrchestrationV84CaptureActivationObservationTest(unittest.TestCase):
    def test_v83_is_immutable_and_leaves_two_activation_preimages_undefined(self):
        self.assertEqual(
            hashlib.sha256(V83_MANIFEST.read_bytes()).hexdigest(),
            V83_MANIFEST_SHA256,
        )
        sources = "\n".join(
            path.read_text(encoding="utf-8")
            for path in (
                ROOT / "docs/architecture/execution_kernel_v1.md",
                ROOT / "docs/architecture/release_evidence_v1.md",
                ROOT / "docs/architecture/runtime_object_trust_manifest_v1.md",
                ROOT / "docs/contracts/release/control-seal-capture-contract.v15.schema.json",
                ROOT / "docs/contracts/release/control-seal-snapshot-receipt.v3.schema.json",
            )
        )
        self.assertIn("stop_observation_sha256", sources)
        self.assertIn("snapshot_container_authority_binding_sha256", sources)
        self.assertNotIn(
            "tetra.control-seal.initial-wstopped-observation.v1\\0", sources
        )
        self.assertNotIn(
            "tetra.control-seal.snapshot-container-authority-binding.v1\\0",
            sources,
        )

    def test_v84_defines_both_exact_replayable_preimages(self):
        module = load_module()
        generation = module.load_generation(ROOT)
        module.validate_generation(ROOT, generation)
        successor = (ROOT / SUCCESSOR).read_text(encoding="utf-8")
        self.assertIn(module.STOP_OBSERVATION_DOMAIN_TEXT, successor)
        self.assertIn(module.SNAPSHOT_AUTHORITY_DOMAIN_TEXT, successor)
        self.assertIn("capture_deadline_monotonic_ns_u64le - 30000000000", successor)
        self.assertIn("WSTOPPED|WNOWAIT", successor)
        self.assertIn("nine fixed snapshot layout rows", successor)

        detail = graph_task(generation["task_graph"])["authored_task_detail"]
        self.assertIn("E:" + SUCCESSOR, detail["files"])
        self.assertIn(module.IMPLEMENTATION_CLAUSE, detail["implement"][2])
        self.assertIn(module.NEGATIVE_CLAUSE, detail["forbidden"])
        self.assertIn(module.DONE_SUFFIX, detail["done"])

    def test_v84_recomputes_proof_and_exact_invalidation_closure(self):
        module = load_module()
        generation = module.load_generation(ROOT)
        module.validate_generation(ROOT, generation)
        predecessor = module._V83.load_generation(ROOT)
        task = io_task(generation["task_io"])
        paths = {row["locator"]: row for row in task["paths"]}
        self.assertEqual(paths[SUCCESSOR]["access"], "read")
        self.assertIsNone(paths[SUCCESSOR]["output_owner"])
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
        self.assertIn(SUCCESSOR, inputs)
        self.assertEqual(
            generation["proof_cases"]["expanded_case_count"],
            predecessor["proof_cases"]["expanded_case_count"] + 3,
        )
        report = module.readiness_report(ROOT, generation)
        self.assertEqual(report["next_ready_phase"], "V1-042S#implementation")
        self.assertEqual(report["invalidated_phase_count"], 178)
        self.assertEqual(report["ready_phase_count"], 1)

    def test_v84_rejects_partial_activation_observation_authority(self):
        module = load_module()
        generation = module.load_generation(ROOT)
        broken = copy.deepcopy(generation)
        task = io_task(broken["task_io"])
        task["paths"] = [
            row for row in task["paths"] if row["locator"] != SUCCESSOR
        ]
        with self.assertRaises(module.ValidationFailure):
            module.validate_generation(ROOT, broken)

        broken = copy.deepcopy(generation)
        detail = graph_task(broken["task_graph"])["authored_task_detail"]
        detail["implement"][2] = detail["implement"][2].replace(
            module.IMPLEMENTATION_CLAUSE, ""
        )
        with self.assertRaises(module.ValidationFailure):
            module.validate_generation(ROOT, broken)


if __name__ == "__main__":
    unittest.main()
