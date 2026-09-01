#!/usr/bin/env python3
"""Product Orchestration V92 Surface production-integration checks."""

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
MODULE = ROOT / "scripts/release/v1_0/product_orchestration_v92.py"
VALIDATOR = ROOT / "scripts/release/v1_0/validate-v1-roadmap-v92.py"
V91_MANIFEST = ROOT / "docs/contracts/release/v1-authority-manifest.v91.json"
V91_MANIFEST_SHA256 = (
    "f0ede9006da2762f7668b27cebac5259d9123d985800828331e7f399f9d002d1"
)
TASK_ID = "V1-044"
SOURCE_PHASE = "V1-044#implementation"
COMPILER_OUTPUT = "compiler"
SUCCESSOR_PATH = (
    "docs/architecture/"
    "surface_persistent_worker_production_integration_successor_v1.md"
)
ADDED_INPUTS = (
    "docs/architecture/execution_kernel_v1.md",
    "docs/architecture/surface_execution_and_evidence_v1.md",
    SUCCESSOR_PATH,
)
FOCUSED_COMMANDS = (
    [
        "go",
        "test",
        "-buildvcs=false",
        "./compiler",
        "-run",
        "SurfacePersistentKernel",
        "-count=1",
    ],
    [
        "go",
        "test",
        "-buildvcs=false",
        "./compiler/internal/buildruntime/execkernel",
        "-run",
        "SurfacePersistent|SurfaceDispatch",
        "-count=1",
    ],
    [
        "go",
        "test",
        "-buildvcs=false",
        "./compiler/internal/surfaceplan",
        "-run",
        "Persistent|Scratch",
        "-count=1",
    ],
)
EXPECTED_CASE_DELTA = 19


def load_module():
    if not MODULE.is_file():
        raise AssertionError("V92 Surface production-integration renderer is absent")
    spec = importlib.util.spec_from_file_location("product_orchestration_v92", MODULE)
    if spec is None or spec.loader is None:
        raise AssertionError("V92 Surface production-integration renderer is absent")
    module = importlib.util.module_from_spec(spec)
    sys.modules[spec.name] = module
    spec.loader.exec_module(module)
    return module


def io_task(container, task_id=TASK_ID):
    return next(row for row in container["tasks"] if row["task_id"] == task_id)


def graph_task(container, task_id=TASK_ID):
    return next(row for row in container["tasks"] if row["id"] == task_id)


class ProductOrchestrationV92V1044SurfaceProductionIntegrationTest(
    unittest.TestCase
):
    def test_v91_predecessor_is_immutable(self):
        self.assertEqual(
            hashlib.sha256(V91_MANIFEST.read_bytes()).hexdigest(),
            V91_MANIFEST_SHA256,
        )

    def test_v92_adds_exact_production_ownership_and_real_focused_commands(self):
        module = load_module()
        generation = module.load_generation(ROOT)
        module.validate_generation(ROOT, generation)
        predecessor = module.load_v91_generation(ROOT)
        current = io_task(generation["task_io"])
        old = module._replace(copy.deepcopy(io_task(predecessor["task_io"])))
        current_paths = {row["locator"]: row for row in current["paths"]}
        old_paths = {row["locator"]: row for row in old["paths"]}
        self.assertEqual(
            {
                key: value
                for key, value in current_paths.items()
                if key not in (*ADDED_INPUTS, COMPILER_OUTPUT)
            },
            old_paths,
        )
        for locator in ADDED_INPUTS:
            self.assertEqual(
                current_paths[locator], module.authority_read_path(locator)
            )
        self.assertEqual(
            current_paths[COMPILER_OUTPUT], module.compiler_output_path()
        )
        self.assertEqual(
            sorted(set(current["declared_output_locators"]) - set(old["declared_output_locators"])),
            [COMPILER_OUTPUT],
        )
        current_edges = {
            row["locator"]: row for row in current["command_output_edges"]
        }
        self.assertEqual(
            current_edges[COMPILER_OUTPUT], module.compiler_output_edge()
        )
        tdd = [row for row in current["commands"] if row["class"] == "tdd"]
        self.assertEqual([row["argv"] for row in tdd], list(FOCUSED_COMMANDS))
        self.assertFalse(
            any("${TETRA_COMPILER}" in row["argv"] for row in current["commands"])
        )
        detail = graph_task(generation["task_graph"])["authored_task_detail"]
        self.assertEqual(detail["focused"], [" ".join(row) for row in FOCUSED_COMMANDS])
        self.assertIn("E:" + SUCCESSOR_PATH, detail["files"])
        self.assertIn(module.IMPLEMENTATION_CLAUSE, detail["implement"][2])

    def test_v92_proof_delta_and_invalidation_are_exact(self):
        module = load_module()
        generation = module.load_generation(ROOT)
        predecessor = module.load_v91_generation(ROOT)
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
        self.assertEqual(invalidation["added_output_locators"], [COMPILER_OUTPUT])

    def test_v92_rejects_false_green_and_missing_compiler_ownership(self):
        module = load_module()
        with self.assertRaises(module.ValidationFailure):
            module.validate_surface_successor(
                ROOT,
                payload=module.NORMATIVE_PROJECTION.replace(
                    "zero_test_selector=FORBIDDEN",
                    "zero_test_selector=ALLOWED",
                ),
            )
        generation = module.load_generation(ROOT)
        broken = copy.deepcopy(generation)
        task = io_task(broken["task_io"])
        task["paths"] = [
            row for row in task["paths"] if row["locator"] != COMPILER_OUTPUT
        ]
        with self.assertRaises(module.ValidationFailure):
            module.validate_generation(ROOT, broken)
        broken = copy.deepcopy(generation)
        task = io_task(broken["task_io"])
        tdd = next(row for row in task["commands"] if row["class"] == "tdd")
        tdd["argv"] = [
            "${TETRA_COMPILER}",
            "test",
            "lib/core/surface_renderer.tetra",
            "lib/core/surface_presenter_v2.tetra",
        ]
        with self.assertRaises(module.ValidationFailure):
            module.validate_generation(ROOT, broken)

    def test_v92_renderer_and_validator_report_current(self):
        for command in (
            [sys.executable, str(MODULE), "--check"],
            [sys.executable, str(VALIDATOR), "--check"],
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
