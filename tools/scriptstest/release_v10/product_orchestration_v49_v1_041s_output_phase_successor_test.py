#!/usr/bin/env python3
"""Product Orchestration V49 V1-041S output-phase successor checks."""

from __future__ import annotations

import copy
import hashlib
import importlib.util
import json
import os
from pathlib import Path
import subprocess
import sys
import tempfile
import unittest


ROOT = Path(__file__).resolve().parents[3]
MODULE = ROOT / "scripts/release/v1_0/product_orchestration_v49.py"
VALIDATOR = ROOT / "scripts/release/v1_0/validate-v1-roadmap-v49.py"
V48_TASK_IO = ROOT / "docs/contracts/release/v1-roadmap-task-io.v48.json"
V48_MANIFEST = ROOT / "docs/contracts/release/v1-authority-manifest.v48.json"
V48_MANIFEST_SHA256 = (
    "548dbc6013392b7c4260115c2e4a3240bb89cfa2b28357afadfe46d154100168"
)
TASK_ID = "V1-041S"
SOURCE_PHASE = "V1-041S#implementation"
CONTRACT_PATH = "docs/contracts/runtime/kernel-linux-x64-substrate.v1.json"
REPORT_PATH = "reports/v1_0/kernel/kernel-linux-x64-substrate.json"
IMPLEMENTATION_PRODUCER = "V1-041S.implementation_producer.0"


def load_module():
    spec = importlib.util.spec_from_file_location("product_orchestration_v49", MODULE)
    if spec is None or spec.loader is None:
        raise AssertionError("V49 renderer is unavailable")
    module = importlib.util.module_from_spec(spec)
    sys.modules[spec.name] = module
    spec.loader.exec_module(module)
    return module


def task(container, task_id=TASK_ID):
    return next(row for row in container["tasks"] if row["task_id"] == task_id)


def descendants(invalidation, source):
    adjacency = {}
    for edge in invalidation["phase_edges"]:
        adjacency.setdefault(edge["source"], []).append(edge["target"])
    seen = {source}
    stack = [source]
    while stack:
        for target in adjacency.get(stack.pop(), []):
            if target not in seen:
                seen.add(target)
                stack.append(target)
    return [
        node for node in invalidation["phase_topological_order"] if node in seen
    ]


def execute_task(version):
    with tempfile.TemporaryDirectory(prefix="tetra-v1-041s-output-phase-") as root:
        environment = os.environ.copy()
        environment["GOCACHE"] = str(
            ROOT / ".cache" / "go-build-v1-041s-v49-controller"
        )
        command = [
            "go", "run", "-buildvcs=false", "./tools/cmd/v1-roadmap-exec",
            "execute-task", "--task", TASK_ID,
            "--graph", f"docs/contracts/release/v1-roadmap-task-graph.v{version}.json",
            "--task-io", f"docs/contracts/release/v1-roadmap-task-io.v{version}.json",
            "--proof-registry", f"docs/contracts/release/v1-roadmap-proof-modules.v{version}.json",
            "--private-stage", str(Path(root) / "private-stage"),
        ]
        return subprocess.run(
            command, cwd=ROOT, env=environment, check=False,
            text=True, capture_output=True,
        )


class ProductOrchestrationV49V1041SOutputPhaseSuccessorTest(unittest.TestCase):
    def test_v48_predecessor_is_immutable_and_reproduces_the_live_defect(self):
        self.assertEqual(
            hashlib.sha256(V48_MANIFEST.read_bytes()).hexdigest(),
            V48_MANIFEST_SHA256,
        )
        task_io = json.loads(V48_TASK_IO.read_text(encoding="utf-8"))
        row = task(task_io)
        paths = {item["locator"]: item for item in row["paths"]}
        edges = {
            item["locator"]: item["producer_command_id"]
            for item in row["command_output_edges"]
        }
        self.assertEqual(paths[CONTRACT_PATH]["availability_phase"], "evidence")
        self.assertEqual(paths[CONTRACT_PATH]["consumption_phase"], "evidence")
        self.assertEqual(edges[CONTRACT_PATH], IMPLEMENTATION_PRODUCER)
        completed = execute_task(48)
        self.assertNotEqual(completed.returncode, 0)
        self.assertIn(
            f'implementation output edge "{CONTRACT_PATH}" lacks a task-owned writable path',
            completed.stdout + completed.stderr,
        )

    def test_v49_assigns_only_the_normative_contract_to_implementation(self):
        module = load_module()
        generation = module.load_generation(ROOT)
        module.validate_generation(ROOT, generation)
        row = task(generation["task_io"])
        paths = {item["locator"]: item for item in row["paths"]}
        edges = {
            item["locator"]: item["producer_command_id"]
            for item in row["command_output_edges"]
        }
        catalog = {
            item["locator"]: item
            for item in generation["local_output_catalog"]["rows"]
            if item["task_id"] == TASK_ID
        }
        self.assertEqual(paths[CONTRACT_PATH]["availability_phase"], "implementation")
        self.assertEqual(paths[CONTRACT_PATH]["consumption_phase"], "implementation")
        self.assertEqual(paths[CONTRACT_PATH]["output_owner"], TASK_ID)
        self.assertEqual(edges[CONTRACT_PATH], IMPLEMENTATION_PRODUCER)
        self.assertEqual(catalog[CONTRACT_PATH]["availability_phase"], "implementation")
        self.assertEqual(paths[REPORT_PATH]["availability_phase"], "evidence")
        self.assertEqual(paths[REPORT_PATH]["consumption_phase"], "evidence")
        self.assertEqual(edges[REPORT_PATH], "V1-041S.producer.0")
        self.assertEqual(catalog[REPORT_PATH]["availability_phase"], "evidence")

    def test_v49_rejects_phase_catalog_and_producer_drift(self):
        module = load_module()
        generation = module.load_generation(ROOT)
        for mutate in (
            lambda value: next(
                item for item in task(value["task_io"])["paths"]
                if item["locator"] == CONTRACT_PATH
            ).update({"availability_phase": "evidence"}),
            lambda value: next(
                item for item in value["local_output_catalog"]["rows"]
                if item["task_id"] == TASK_ID and item["locator"] == CONTRACT_PATH
            ).update({"availability_phase": "evidence"}),
            lambda value: next(
                item for item in task(value["task_io"])["command_output_edges"]
                if item["locator"] == CONTRACT_PATH
            ).update({"producer_command_id": "V1-041S.producer.0"}),
        ):
            broken = copy.deepcopy(generation)
            mutate(broken)
            with self.assertRaises(module.ValidationFailure):
                module.validate_generation(ROOT, broken)

    def test_v49_controller_passes_output_ownership_preflight(self):
        completed = execute_task(49)
        combined = completed.stdout + completed.stderr
        self.assertNotIn("lacks a task-owned writable path", combined)

    def test_v49_invalidates_exactly_two_hundred_v1_041s_descendants(self):
        module = load_module()
        generation = module.load_generation(ROOT)
        successor = generation["invalidation"]["authority_successor_invalidation"]
        expected = descendants(generation["invalidation"], SOURCE_PHASE)
        self.assertEqual(successor["owner_task_id"], "V1-100")
        self.assertEqual(successor["source_phase_id"], SOURCE_PHASE)
        self.assertEqual(successor["next_ready_phase_id"], SOURCE_PHASE)
        self.assertEqual(successor["invalidated_phase_ids"], expected)
        self.assertEqual(successor["invalidated_phase_count"], 200)
        for retained in (
            "V1-032R#implementation", "V1-041P#implementation",
            "V1-041T#implementation", "V1-041V#implementation",
            "V1-061#implementation", "V1-076A#implementation",
        ):
            self.assertNotIn(retained, expected)

    def test_v49_renderer_validator_and_active_pointer_are_current(self):
        module = load_module()
        self.assertEqual(module.ACTIVE_POINTER, module.OUTPUT_ORDER[-1])
        for command in (
            [sys.executable, str(MODULE), "--check"],
            [sys.executable, str(VALIDATOR), "--check"],
        ):
            completed = subprocess.run(
                command, cwd=ROOT, check=False, text=True, capture_output=True
            )
            self.assertEqual(completed.returncode, 0, completed.stdout + completed.stderr)
        manifest = json.loads((ROOT / module.ACTIVE_POINTER).read_text())
        self.assertEqual(manifest["schema"], "tetra.v1.authority-manifest.v49")
        self.assertEqual(manifest["manifest_version"], 49)
        self.assertEqual(manifest["generation"], "product-orchestration-v49")
        self.assertEqual(manifest["predecessor"]["path"], module.V48_POINTER)
        self.assertEqual(manifest["predecessor"]["sha256"], V48_MANIFEST_SHA256)


if __name__ == "__main__":
    unittest.main()
