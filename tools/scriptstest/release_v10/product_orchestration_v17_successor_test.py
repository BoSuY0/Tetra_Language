#!/usr/bin/env python3
"""Product Orchestration V17 successor checks."""

from __future__ import annotations

import hashlib
import importlib.util
import json
from pathlib import Path
import subprocess
import sys
import unittest


ROOT = Path(__file__).resolve().parents[3]
MODULE = ROOT / "scripts/release/v1_0/product_orchestration_v17.py"
VALIDATOR = ROOT / "scripts/release/v1_0/validate-v1-roadmap-v17.py"
V16_MANIFEST = ROOT / "docs/contracts/release/v1-authority-manifest.v16.json"
V16_MANIFEST_SHA256 = (
    "49b03caa0491458a24d8ec6677108f31a42d2e6986dd4f1309f75d952e671148"
)
NATIVE_TASKS = ("V1-000A", "V1-000H", "V1-000B", "V1-000")


def load_module():
    spec = importlib.util.spec_from_file_location(
        "product_orchestration_v17", MODULE
    )
    if spec is None or spec.loader is None:
        raise AssertionError("V17 renderer is unavailable")
    module = importlib.util.module_from_spec(spec)
    sys.modules[spec.name] = module
    spec.loader.exec_module(module)
    return module


class ProductOrchestrationV17SuccessorTest(unittest.TestCase):
    def test_v16_predecessor_bytes_are_immutable(self):
        self.assertEqual(
            hashlib.sha256(V16_MANIFEST.read_bytes()).hexdigest(),
            V16_MANIFEST_SHA256,
        )

    def test_v17_validator_accepts_published_generation(self):
        result = subprocess.run(
            [sys.executable, str(VALIDATOR), "--check"],
            cwd=ROOT,
            check=False,
            text=True,
            capture_output=True,
        )
        self.assertEqual(result.returncode, 0, result.stdout + result.stderr)
        report = json.loads(result.stdout)
        self.assertEqual(report["status"], "PASS")
        self.assertEqual(report["product_task_count"], 140)
        self.assertEqual(report["bootstrap_task_count"], 6)
        self.assertEqual(report["phase_cycle_count"], 0)

    def test_native_command_output_edges_resolve_in_their_command_phase(self):
        module = load_module()
        generation = module.load_generation(ROOT)
        module.validate_generation(ROOT, generation)
        rows = {
            row["task_id"]: row for row in generation["task_io"]["tasks"]
        }
        for task_id in NATIVE_TASKS:
            row = rows[task_id]
            paths = {path["locator"]: path for path in row["paths"]}
            commands = {command["id"]: command for command in row["commands"]}
            for edge in row["command_output_edges"]:
                self.assertIn(edge["locator"], paths)
                self.assertIn(edge["producer_command_id"], commands)
                self.assertEqual(
                    paths[edge["locator"]]["availability_phase"],
                    commands[edge["producer_command_id"]]["execution_phase"],
                )

        v1_000 = rows["V1-000"]
        implementation_edges = {
            edge["locator"]
            for edge in v1_000["command_output_edges"]
            if edge["producer_command_id"] == "V1-000.implementation_producer.0"
        }
        self.assertNotIn(
            "docs/release/v1_0/toolchain-lock.v2.json",
            implementation_edges,
        )
        self.assertNotIn(
            "reports/v1_0/provenance/native-bootstrap-acquire.json",
            implementation_edges,
        )
        self.assertTrue(
            all((ROOT / locator).exists() for locator in implementation_edges)
        )

        manifest = json.loads((ROOT / module.ACTIVE_POINTER).read_text())
        self.assertEqual(manifest["manifest_version"], 17)
        self.assertEqual(manifest["predecessor"]["path"], module.V16_POINTER)


if __name__ == "__main__":
    unittest.main()
