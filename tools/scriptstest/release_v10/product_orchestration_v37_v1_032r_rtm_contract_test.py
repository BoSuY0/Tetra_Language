#!/usr/bin/env python3
"""Product Orchestration V37 V1-032R RTM-contract checks."""

from __future__ import annotations

import importlib.util
import json
from pathlib import Path
import subprocess
import sys
import unittest


ROOT = Path(__file__).resolve().parents[3]
MODULE = ROOT / "scripts/release/v1_0/product_orchestration_v37.py"
VALIDATOR = ROOT / "scripts/release/v1_0/validate-v1-roadmap-v37.py"
ARCHITECTURE = ROOT / "docs/architecture/runtime_object_trust_manifest_v1.md"

REQUIRED_OUTPUTS = (
    "tools/cmd/generate-runtime-object-trust-manifest",
    "tools/cmd/validate-runtime-object-trust-manifest",
    "docs/schemas/tetra.runtime-object-trust-manifest.v1.schema.json",
    "docs/schemas/tetra.runtime-object-trust-evidence.v1.schema.json",
    "docs/contracts/runtime/runtime-object-trust-manifest.v1.json",
)


def load_module():
    spec = importlib.util.spec_from_file_location("product_orchestration_v37", MODULE)
    if spec is None or spec.loader is None:
        raise AssertionError("V37 renderer is unavailable")
    module = importlib.util.module_from_spec(spec)
    sys.modules[spec.name] = module
    spec.loader.exec_module(module)
    return module


def graph_task(container, task_id):
    return next(row for row in container["tasks"] if row["id"] == task_id)


def io_task(container, task_id):
    return next(row for row in container["tasks"] if row["task_id"] == task_id)


class ProductOrchestrationV37V1032RRTMContractTest(unittest.TestCase):
    def test_v36_reproduces_superseded_lifecycle_and_missing_rtm_outputs(self):
        graph = json.loads(
            (ROOT / "docs/contracts/release/v1-roadmap-task-graph.v36.json").read_text()
        )
        detail = graph_task(graph, "V1-032R")["authored_task_detail"]
        implementation = "\n".join(detail["implement"])
        self.assertIn("790,528-byte RW/NX ELF NOBITS extent", implementation)
        self.assertNotIn("536,576-byte combined page extent", implementation)

        task_io = json.loads(
            (ROOT / "docs/contracts/release/v1-roadmap-task-io.v36.json").read_text()
        )
        locators = {row["locator"] for row in io_task(task_io, "V1-032R")["paths"]}
        for locator in REQUIRED_OUTPUTS:
            self.assertNotIn(locator, locators)

        architecture = ARCHITECTURE.read_text()
        self.assertIn("combined logical bytes 527,168", architecture)
        self.assertIn("combined\n  page extents 536,576", architecture)

    def test_v37_binds_current_rtm_contract_and_owned_outputs(self):
        module = load_module()
        generation = module.load_generation(ROOT)
        module.validate_generation(ROOT, generation)

        detail = graph_task(
            generation["task_graph"], "V1-032R"
        )["authored_task_detail"]
        implementation = "\n".join(detail["implement"])
        self.assertNotIn("790,528-byte RW/NX ELF NOBITS extent", implementation)
        for phrase in (
            "527,168-byte combined logical extent",
            "536,576-byte combined page extent",
            "192-byte header, four 448-byte Linux entries, and 112-byte privileged sites",
            "two unexported single-use role permits",
        ):
            self.assertIn(phrase, implementation)

        row = io_task(generation["task_io"], "V1-032R")
        paths = {item["locator"]: item for item in row["paths"]}
        for locator in REQUIRED_OUTPUTS:
            self.assertEqual(paths[locator]["output_owner"], "V1-032R")
            self.assertEqual(paths[locator]["availability_phase"], "implementation")
            self.assertIn(locator, row["declared_output_locators"])

    def test_v37_renderer_and_validator_are_current(self):
        for command in (
            [sys.executable, str(MODULE), "--check"],
            [sys.executable, str(VALIDATOR), "--check"],
        ):
            completed = subprocess.run(
                command, cwd=ROOT, check=False, text=True, capture_output=True
            )
            self.assertEqual(completed.returncode, 0, completed.stdout + completed.stderr)


if __name__ == "__main__":
    unittest.main()
