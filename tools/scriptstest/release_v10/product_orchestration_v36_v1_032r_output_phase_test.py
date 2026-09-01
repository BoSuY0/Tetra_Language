#!/usr/bin/env python3
"""Product Orchestration V36 V1-032R output-phase checks."""

from __future__ import annotations

import copy
import hashlib
import importlib.util
import json
from pathlib import Path
import subprocess
import sys
import tempfile
import unittest


ROOT = Path(__file__).resolve().parents[3]
MODULE = ROOT / "scripts/release/v1_0/product_orchestration_v36.py"
VALIDATOR = ROOT / "scripts/release/v1_0/validate-v1-roadmap-v36.py"
V35_MANIFEST = ROOT / "docs/contracts/release/v1-authority-manifest.v35.json"
V35_MANIFEST_SHA256 = (
    "1f9bcb5c97dedf7a991f7586517b3c99fce892d429f4938946297b743b829aab"
)
RUNTIME_SCHEMA = "docs/schemas/tetra.runtime-object-manifest.v1.schema.json"
RUNTIME_INVENTORY = "reports/v1_0/compiler/runtime-object-manifest.json"
IMPLEMENTATION_PRODUCER = "V1-032R.implementation_producer.0"


def load_module():
    spec = importlib.util.spec_from_file_location("product_orchestration_v36", MODULE)
    if spec is None or spec.loader is None:
        raise AssertionError("V36 renderer is unavailable")
    module = importlib.util.module_from_spec(spec)
    sys.modules[spec.name] = module
    spec.loader.exec_module(module)
    return module


def task(container, task_id):
    return next(row for row in container["tasks"] if row["task_id"] == task_id)


def descendants(invalidation, source):
    adjacency = {}
    for edge in invalidation["phase_edges"]:
        adjacency.setdefault(edge["source"], []).append(edge["target"])
    seen = {source}
    stack = [source]
    while stack:
        node = stack.pop()
        for target in adjacency.get(node, []):
            if target not in seen:
                seen.add(target)
                stack.append(target)
    return [
        node for node in invalidation["phase_topological_order"] if node in seen
    ]


def execute_task(authority_version):
    with tempfile.TemporaryDirectory(prefix="tetra-v1-032r-output-phase-") as stage:
        command = [
            "go", "run", "-buildvcs=false", "./tools/cmd/v1-roadmap-exec",
            "execute-task", "--task", "V1-032R",
            "--graph", f"docs/contracts/release/v1-roadmap-task-graph.v{authority_version}.json",
            "--task-io", f"docs/contracts/release/v1-roadmap-task-io.v{authority_version}.json",
            "--proof-registry", f"docs/contracts/release/v1-roadmap-proof-modules.v{authority_version}.json",
            "--private-stage", str(Path(stage) / "private-stage"),
        ]
        return subprocess.run(
            command, cwd=ROOT, check=False, text=True, capture_output=True
        )


class ProductOrchestrationV36V1032ROutputPhaseTest(unittest.TestCase):
    def test_v35_predecessor_bytes_are_immutable(self):
        self.assertEqual(
            hashlib.sha256(V35_MANIFEST.read_bytes()).hexdigest(),
            V35_MANIFEST_SHA256,
        )

    def test_v35_reproduces_implementation_producer_phase_mismatch(self):
        task_io = json.loads(
            (ROOT / "docs/contracts/release/v1-roadmap-task-io.v35.json").read_text()
        )
        row = task(task_io, "V1-032R")
        paths = {item["locator"]: item for item in row["paths"]}
        edges = {item["locator"]: item for item in row["command_output_edges"]}
        for locator in (RUNTIME_SCHEMA, RUNTIME_INVENTORY):
            self.assertEqual(paths[locator]["availability_phase"], "evidence")
            self.assertEqual(paths[locator]["consumption_phase"], "evidence")
            self.assertEqual(edges[locator]["producer_command_id"], IMPLEMENTATION_PRODUCER)

        completed = execute_task(35)
        self.assertNotEqual(completed.returncode, 0)
        self.assertIn(
            f'implementation output edge "{RUNTIME_SCHEMA}" lacks a task-owned writable path',
            completed.stdout + completed.stderr,
        )

    def test_v36_assigns_both_product_outputs_to_implementation(self):
        module = load_module()
        generation = module.load_generation(ROOT)
        module.validate_generation(ROOT, generation)
        row = task(generation["task_io"], "V1-032R")
        paths = {item["locator"]: item for item in row["paths"]}
        edges = {item["locator"]: item for item in row["command_output_edges"]}
        for locator in (RUNTIME_SCHEMA, RUNTIME_INVENTORY):
            self.assertEqual(paths[locator]["availability_phase"], "implementation")
            self.assertEqual(paths[locator]["consumption_phase"], "implementation")
            self.assertEqual(paths[locator]["output_owner"], "V1-032R")
            self.assertEqual(edges[locator]["producer_command_id"], IMPLEMENTATION_PRODUCER)

        catalog = {
            item["locator"]: item
            for item in generation["local_output_catalog"]["rows"]
            if item["task_id"] == "V1-032R"
        }
        for locator in (RUNTIME_SCHEMA, RUNTIME_INVENTORY):
            self.assertEqual(catalog[locator]["availability_phase"], "implementation")

    def test_v36_rejects_stale_phase_or_producer_binding(self):
        module = load_module()
        generation = module.load_generation(ROOT)

        broken = copy.deepcopy(generation)
        row = task(broken["task_io"], "V1-032R")
        next(
            item for item in row["paths"] if item["locator"] == RUNTIME_SCHEMA
        )["availability_phase"] = "evidence"
        with self.assertRaises(module.ValidationFailure):
            module.validate_generation(ROOT, broken)

        broken = copy.deepcopy(generation)
        row = task(broken["task_io"], "V1-032R")
        next(
            item for item in row["command_output_edges"]
            if item["locator"] == RUNTIME_INVENTORY
        )["producer_command_id"] = "V1-032R.producer.0"
        with self.assertRaises(module.ValidationFailure):
            module.validate_generation(ROOT, broken)

    def test_v36_controller_no_longer_rejects_the_phase_contract(self):
        completed = execute_task(36)
        combined = completed.stdout + completed.stderr
        self.assertNotIn("lacks a task-owned writable path", combined)

    def test_v36_reopens_only_v1_032r_descendants(self):
        module = load_module()
        generation = module.load_generation(ROOT)
        module.validate_generation(ROOT, generation)
        successor = generation["invalidation"]["authority_successor_invalidation"]
        self.assertEqual(successor["owner_task_id"], "V1-100")
        self.assertEqual(successor["source_phase_id"], "V1-032R#implementation")
        self.assertEqual(successor["next_ready_phase_id"], "V1-032R#implementation")
        self.assertEqual(
            successor["observed_failure_code"],
            "V1_032R_IMPLEMENTATION_OUTPUT_PHASE_MISMATCH",
        )
        self.assertEqual(
            successor["invalidated_phase_ids"],
            descendants(generation["invalidation"], successor["source_phase_id"]),
        )
        for retained in (
            "V1-000#implementation",
            "V1-100#implementation",
            "V1-020#implementation",
            "V1-030#implementation",
            "V1-031#implementation",
            "V1-032#implementation",
        ):
            self.assertNotIn(retained, successor["invalidated_phase_ids"])

    def test_v36_validator_and_renderer_are_current(self):
        for command in (
            [sys.executable, str(MODULE), "--check"],
            [sys.executable, str(VALIDATOR), "--check"],
        ):
            completed = subprocess.run(
                command, cwd=ROOT, check=False, text=True, capture_output=True
            )
            self.assertEqual(completed.returncode, 0, completed.stdout + completed.stderr)

    def test_active_pointer_is_published_last(self):
        module = load_module()
        self.assertEqual(module.ACTIVE_POINTER, module.OUTPUT_ORDER[-1])
        manifest = json.loads((ROOT / module.ACTIVE_POINTER).read_text())
        self.assertEqual(manifest["schema"], "tetra.v1.authority-manifest.v38")
        self.assertEqual(manifest["manifest_version"], 36)
        self.assertEqual(manifest["generation"], "product-orchestration-v36")
        self.assertEqual(manifest["predecessor"]["path"], module.V35_POINTER)
        self.assertEqual(manifest["predecessor"]["sha256"], V35_MANIFEST_SHA256)


if __name__ == "__main__":
    unittest.main()
