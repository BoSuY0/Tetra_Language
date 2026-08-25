#!/usr/bin/env python3
"""Product Orchestration V110 Surface Host authority checks."""

from __future__ import annotations

import copy
import hashlib
import importlib.util
from pathlib import Path
import sys
import unittest


ROOT = Path(__file__).resolve().parents[3]
MODULE = ROOT / "scripts/release/v1_0/product_orchestration_v110.py"
V109_MANIFEST = ROOT / "docs/contracts/release/v1-authority-manifest.v109.json"
V109_MANIFEST_SHA256 = (
    "91efe579a5736587a596b0fed5da2eb7c067dbbb28af5f11197b8f3929c6f3cd"
)
_MODULE = None
_GENERATION = None


def load_module():
    global _MODULE
    if _MODULE is not None:
        return _MODULE
    spec = importlib.util.spec_from_file_location(
        "product_orchestration_v110", MODULE
    )
    if spec is None or spec.loader is None:
        raise AssertionError("V110 Surface Host authority renderer is absent")
    module = importlib.util.module_from_spec(spec)
    sys.modules[spec.name] = module
    spec.loader.exec_module(module)
    _MODULE = module
    return module


def load_generation():
    global _GENERATION
    if _GENERATION is None:
        _GENERATION = load_module()._build_generation(ROOT)
    return copy.deepcopy(_GENERATION)


def io_task(container, task_id):
    return next(row for row in container["tasks"] if row["task_id"] == task_id)


class ProductOrchestrationV110Test(unittest.TestCase):
    def test_predecessor_is_exact_immutable_content(self):
        module = load_module()
        self.assertEqual(
            hashlib.sha256(V109_MANIFEST.read_bytes()).hexdigest(),
            V109_MANIFEST_SHA256,
        )
        module.validate_v109_snapshot(ROOT)
        predecessor = module.load_v109_generation(ROOT)
        self.assertEqual(predecessor["generation"], "product-orchestration-v109")

    def test_v1_050_owns_final_launcher_output(self):
        module = load_module()
        generation = load_generation()
        module.validate_generation(ROOT, generation)
        task = io_task(generation["task_io"], "V1-050")
        paths = {row["locator"]: row for row in task["paths"]}
        row = paths[module.LAUNCHER_PATH]
        self.assertEqual(row["access"], "read_write")
        self.assertEqual(row["output_owner"], "V1-050")
        self.assertEqual(row["producer"], "V1-050")
        self.assertEqual(row["producer_closure"], ["V1-041", "V1-050"])
        self.assertIn(module.LAUNCHER_PATH, task["declared_output_locators"])
        edge = next(
            row
            for row in task["command_output_edges"]
            if row["locator"] == module.LAUNCHER_PATH
        )
        self.assertEqual(
            edge["producer_command_id"],
            "V1-050.implementation_producer.0",
        )

    def test_v1_075_consumes_td_010c_and_exact_smoke_argv(self):
        module = load_module()
        generation = load_generation()
        task = io_task(generation["task_io"], "V1-075")
        paths = {row["locator"]: row for row in task["paths"]}
        self.assertIn(module.SURFACE_AUTHORITY_PATH, paths)
        self.assertEqual(paths[module.LAUNCHER_PATH]["producer"], "V1-050")
        command = next(
            row
            for row in task["commands"]
            if row["id"] == "V1-075.integration.0"
        )
        self.assertEqual(
            command["argv"],
            [
                "bash",
                module.SMOKE_PATH,
                "--report-dir",
                "${TETRA_REPORT}",
            ],
        )
        graph = next(
            row
            for row in generation["task_graph"]["tasks"]
            if row["id"] == "V1-075"
        )
        detail = graph["authored_task_detail"]["implement"][2]
        self.assertIn("HostCapabilityAdoptionV1", detail)
        self.assertNotIn("fd4 sealed ticket", detail)

    def test_missing_launcher_output_fails_closed(self):
        module = load_module()
        generation = load_generation()
        task = io_task(generation["task_io"], "V1-050")
        task["declared_output_locators"].remove(module.LAUNCHER_PATH)
        with self.assertRaises(module.ValidationFailure):
            module.validate_generation(ROOT, generation)

    def test_positional_smoke_argument_fails_closed(self):
        module = load_module()
        generation = load_generation()
        task = io_task(generation["task_io"], "V1-075")
        command = next(
            row
            for row in task["commands"]
            if row["id"] == "V1-075.integration.0"
        )
        command["argv"] = ["bash", module.SMOKE_PATH, "${TETRA_REPORT}"]
        with self.assertRaises(module.ValidationFailure):
            module.validate_generation(ROOT, generation)

    def test_decision_projection_mutation_fails_closed(self):
        module = load_module()
        text = (ROOT / module.SUCCESSOR_PATH).read_text(encoding="utf-8")
        mutated = text.replace(
            "predecessor_replay=IMMUTABLE_CONTENT_ROWS_ONLY",
            "predecessor_replay=RENDER_CURRENT_ROOT",
        )
        with self.assertRaises(module.ValidationFailure):
            module.validate_authority_successor(ROOT, mutated)


if __name__ == "__main__":
    unittest.main()
