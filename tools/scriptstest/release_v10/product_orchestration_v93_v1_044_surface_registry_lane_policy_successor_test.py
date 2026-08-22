#!/usr/bin/env python3
"""Product Orchestration V93 Surface registry lane-policy checks."""

from __future__ import annotations

import copy
import hashlib
import importlib.util
import json
from pathlib import Path
import subprocess
import sys
import unittest


ROOT = Path(__file__).resolve().parents[3]
MODULE = ROOT / "scripts/release/v1_0/product_orchestration_v93.py"
VALIDATOR = ROOT / "scripts/release/v1_0/validate-v1-roadmap-v93.py"
V92_MANIFEST = ROOT / "docs/contracts/release/v1-authority-manifest.v92.json"
V92_MANIFEST_SHA256 = (
    "c80c92a30f8d8389d87d52fe74ae650c618a9af479bad235fd30d410789fe307"
)
TASK_ID = "V1-044"
SOURCE_PHASE = "V1-044#implementation"
KERNEL_ARCHITECTURE = ROOT / "docs/architecture/execution_kernel_v1.md"
SURFACE_ARCHITECTURE = ROOT / "docs/architecture/surface_execution_and_evidence_v1.md"
SUCCESSOR_PATH = (
    "docs/architecture/surface_program_registry_lane_policy_successor_v1.md"
)
EXPECTED_CASE_DELTA = 3


def load_module():
    if not MODULE.is_file():
        raise AssertionError("V93 Surface registry lane-policy renderer is absent")
    spec = importlib.util.spec_from_file_location("product_orchestration_v93", MODULE)
    if spec is None or spec.loader is None:
        raise AssertionError("V93 Surface registry lane-policy renderer is absent")
    module = importlib.util.module_from_spec(spec)
    sys.modules[spec.name] = module
    spec.loader.exec_module(module)
    return module


def io_task(container, task_id=TASK_ID):
    return next(row for row in container["tasks"] if row["task_id"] == task_id)


def graph_task(container, task_id=TASK_ID):
    return next(row for row in container["tasks"] if row["id"] == task_id)


class ProductOrchestrationV93V1044SurfaceRegistryLanePolicyTest(unittest.TestCase):
    def test_v92_predecessor_is_immutable(self):
        self.assertEqual(
            hashlib.sha256(V92_MANIFEST.read_bytes()).hexdigest(),
            V92_MANIFEST_SHA256,
        )

    def test_v92_kernel_grammar_and_surface_fragment_are_contradictory(self):
        kernel = KERNEL_ARCHITECTURE.read_text(encoding="utf-8")
        surface = SURFACE_ARCHITECTURE.read_text(encoding="utf-8")
        self.assertIn(
            "lane_policy|lanes=1|lanes=2|lanes=3|lanes=4",
            kernel,
        )
        self.assertIn(
            "entry|00000001|1|58ec85cdab3a7c347fc25de04c6ccfbaf12eed085e6a15bf0e74e2f2bccab3a2|lanes=1..4",
            surface,
        )
        self.assertNotIn("lane_policy|lanes=1..4", kernel)

    def test_v93_adds_only_the_lane_policy_successor_input(self):
        module = load_module()
        generation = module.load_generation(ROOT)
        module.validate_generation(ROOT, generation)
        predecessor = module.load_v92_generation(ROOT)
        current = io_task(generation["task_io"])
        old = module._replace(copy.deepcopy(io_task(predecessor["task_io"])))
        paths = {row["locator"]: row for row in current["paths"]}
        old_paths = {row["locator"]: row for row in old["paths"]}
        self.assertEqual(
            {key: value for key, value in paths.items() if key != SUCCESSOR_PATH},
            old_paths,
        )
        self.assertEqual(
            paths[SUCCESSOR_PATH], module.authority_read_path(SUCCESSOR_PATH)
        )
        self.assertEqual(
            current["declared_output_locators"], old["declared_output_locators"]
        )
        self.assertEqual(current["command_output_edges"], old["command_output_edges"])
        self.assertEqual(current["commands"], old["commands"])
        detail = graph_task(generation["task_graph"])["authored_task_detail"]
        self.assertIn("E:" + SUCCESSOR_PATH, detail["files"])
        self.assertIn(module.IMPLEMENTATION_CLAUSE, detail["implement"][2])

    def test_v93_proof_delta_and_invalidation_are_exact(self):
        module = load_module()
        generation = module.load_generation(ROOT)
        predecessor = module.load_v92_generation(ROOT)
        old_manifest = next(
            row
            for row in predecessor["proof_cases"]["task_case_manifests"]
            if row["task_id"] == TASK_ID
        )
        current_manifest = next(
            row
            for row in generation["proof_cases"]["task_case_manifests"]
            if row["task_id"] == TASK_ID
        )
        self.assertEqual(
            len(current_manifest["cases"]),
            len(old_manifest["cases"]) + EXPECTED_CASE_DELTA,
        )
        self.assertEqual(
            generation["proof_cases"]["expanded_case_count"],
            predecessor["proof_cases"]["expanded_case_count"]
            + EXPECTED_CASE_DELTA,
        )
        invalidation = generation["invalidation"][
            "authority_successor_invalidation"
        ]
        self.assertEqual(invalidation["source_phase_id"], SOURCE_PHASE)
        self.assertEqual(invalidation["next_ready_phase_id"], SOURCE_PHASE)
        self.assertEqual(invalidation["invalidated_phase_count"], 178)

    def test_v93_rejects_range_token_and_missing_successor_input(self):
        module = load_module()
        with self.assertRaises(module.ValidationFailure):
            module.validate_lane_policy_successor(
                ROOT,
                payload=module.NORMATIVE_PROJECTION.replace(
                    "surface_registry_lane_policy=lanes=4",
                    "surface_registry_lane_policy=lanes=1..4",
                ),
            )
        generation = module.load_generation(ROOT)
        broken = copy.deepcopy(generation)
        task = io_task(broken["task_io"])
        task["paths"] = [
            row for row in task["paths"] if row["locator"] != SUCCESSOR_PATH
        ]
        with self.assertRaises(module.ValidationFailure):
            module.validate_generation(ROOT, broken)

    def test_v93_renderer_and_validator_report_current(self):
        for command in (
            [sys.executable, "-B", str(MODULE), "--check"],
            [sys.executable, "-B", str(VALIDATOR), "--check"],
        ):
            completed = subprocess.run(
                command,
                cwd=ROOT,
                check=False,
                text=True,
                capture_output=True,
            )
            self.assertEqual(
                completed.returncode,
                0,
                msg=completed.stdout + completed.stderr,
            )
            self.assertEqual(json.loads(completed.stdout)["status"], "current")


if __name__ == "__main__":
    unittest.main()
