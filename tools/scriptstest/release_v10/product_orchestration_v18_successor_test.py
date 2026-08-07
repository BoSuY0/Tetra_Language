#!/usr/bin/env python3
"""Product Orchestration V18 authority-repair successor checks."""

from __future__ import annotations

import hashlib
import importlib.util
import json
from pathlib import Path
import subprocess
import sys
import unittest


ROOT = Path(__file__).resolve().parents[3]
MODULE = ROOT / "scripts/release/v1_0/product_orchestration_v18.py"
VALIDATOR = ROOT / "scripts/release/v1_0/validate-v1-roadmap-v18.py"
V17_MANIFEST = ROOT / "docs/contracts/release/v1-authority-manifest.v17.json"
V17_MANIFEST_SHA256 = (
    "07216f59c1ef2a427029ec0f32445ec385eb963e496b952c5872b7b64f9d898b"
)
SURFACE_AUTHORITY = (
    ROOT
    / "docs/contracts/release/v1-011-surface-import-authority.v1.json"
)
TOOLCHAIN_LOCK = "docs/release/v1_0/toolchain-lock.v2.json"


def load_module():
    spec = importlib.util.spec_from_file_location(
        "product_orchestration_v18", MODULE
    )
    if spec is None or spec.loader is None:
        raise AssertionError("V18 renderer is unavailable")
    module = importlib.util.module_from_spec(spec)
    sys.modules[spec.name] = module
    spec.loader.exec_module(module)
    return module


class ProductOrchestrationV18SuccessorTest(unittest.TestCase):
    def test_v17_predecessor_bytes_are_immutable(self):
        self.assertEqual(
            hashlib.sha256(V17_MANIFEST.read_bytes()).hexdigest(),
            V17_MANIFEST_SHA256,
        )

    def test_v18_validator_accepts_published_generation(self):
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
        self.assertEqual(report["surface_import_row_count"], 414)

    def test_v1_003_is_blocked_on_v1_000_evidence_and_reads_its_lock(self):
        module = load_module()
        generation = module.load_generation(ROOT)
        module.validate_generation(ROOT, generation)
        graph = {row["id"]: row for row in generation["task_graph"]["tasks"]}
        task_io = {
            row["task_id"]: row for row in generation["task_io"]["tasks"]
        }
        self.assertIn(
            {
                "task_id": "V1-000",
                "phase": "evidence",
                "required_outcome": "DONE",
            },
            graph["V1-003"]["implementation_predecessors"],
        )
        lock_rows = [
            row
            for row in task_io["V1-003"]["paths"]
            if row["locator"] == TOOLCHAIN_LOCK
        ]
        self.assertEqual(len(lock_rows), 1)
        self.assertEqual(lock_rows[0]["access"], "read")
        self.assertEqual(lock_rows[0]["producer"], "V1-000")
        self.assertEqual(lock_rows[0]["availability_phase"], "evidence")
        self.assertEqual(lock_rows[0]["consumption_phase"], "implementation")
        phase_edges = {
            (edge["source"], edge["target"])
            for edge in generation["invalidation"]["phase_edges"]
        }
        self.assertIn(
            ("V1-000#evidence", "V1-003#implementation"),
            phase_edges,
        )

    def test_v1_011_write_authority_is_bijective_with_frozen_import(self):
        module = load_module()
        generation = module.load_generation(ROOT)
        authority = json.loads(SURFACE_AUTHORITY.read_text(encoding="utf-8"))
        included = {
            row["path"] for row in authority["rows"] if row["included"]
        }
        task = next(
            row
            for row in generation["task_io"]["tasks"]
            if row["task_id"] == "V1-011"
        )
        writes = {
            row["locator"]
            for row in task["paths"]
            if (
                row.get("producer") == "V1-011"
                and row.get("output_owner") is None
                and row.get("access") == "read_write"
            )
        }
        self.assertEqual(writes, included)
        self.assertNotIn("GOAL.md", writes)
        self.assertIn(
            "docs/contracts/release/v1-011-surface-import-authority.v1.json",
            {row["locator"] for row in task["paths"]},
        )

    def test_active_pointer_selects_v18_only(self):
        module = load_module()
        manifest = json.loads((ROOT / module.ACTIVE_POINTER).read_text())
        self.assertEqual(manifest["manifest_version"], 18)
        self.assertEqual(manifest["generation"], "product-orchestration-v18")
        self.assertEqual(manifest["predecessor"]["path"], module.V17_POINTER)


if __name__ == "__main__":
    unittest.main()

