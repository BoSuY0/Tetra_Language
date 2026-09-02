#!/usr/bin/env python3
"""Product Orchestration V52 V1-023A output-phase successor checks."""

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
MODULE = ROOT / "scripts/release/v1_0/product_orchestration_v52.py"
VALIDATOR = ROOT / "scripts/release/v1_0/validate-v1-roadmap-v52.py"
V51_TASK_IO = ROOT / "docs/contracts/release/v1-roadmap-task-io.v51.json"
V51_MANIFEST = ROOT / "docs/contracts/release/v1-authority-manifest.v51.json"
V51_MANIFEST_SHA256 = (
    "dd75a9cbc44518396496c95b40e8990c97b3f41c657d411147dee99e114d586c"
)
TASK_ID = "V1-023A"
SOURCE_PHASE = "V1-023A#implementation"
IMPLEMENTATION_PRODUCER = "V1-023A.implementation_producer.0"
REPORT_PATH = "reports/v1_0/memory/memrt-v2-contracts.json"
REPAIR_PATHS = (
    "compiler/internal/runtimeabi/memrt_worker_tls_control_v1.go",
    "compiler/internal/runtimeabi/memrt_worker_tls_control_v1_test.go",
    "docs/contracts/memory/memory-domain-binding-layout.v1.json",
    "docs/contracts/memory/memory-domain-owner-layout.v1.json",
    "docs/contracts/memory/memory-runtime-v2-full-provider.v1.json",
    "docs/contracts/memory/memrt-allocator-authority-layout.v1.json",
    "docs/contracts/memory/memrt-lifecycle-binding.v1.json",
    "docs/contracts/memory/memrt-process-root-layout.v2.json",
    "docs/contracts/memory/memrt-typed-owner-directory-layout.v2.json",
    "docs/contracts/memory/memrt-worker-tls-control.v1.json",
)


def load_module():
    spec = importlib.util.spec_from_file_location(
        "product_orchestration_v52", MODULE
    )
    if spec is None or spec.loader is None:
        raise AssertionError("V52 renderer is unavailable")
    module = importlib.util.module_from_spec(spec)
    sys.modules[spec.name] = module
    spec.loader.exec_module(module)
    return module


def io_task(container, task_id=TASK_ID):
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
    cache_root = Path("/home/tetra/.cache")
    cache_root.mkdir(exist_ok=True)
    with tempfile.TemporaryDirectory(
        prefix="tetra-v1-023a-output-phase-", dir=cache_root
    ) as root:
        environment = os.environ.copy()
        environment["GOCACHE"] = str(
            ROOT / ".cache" / "go-build-v1-023a-v52-controller"
        )
        command = [
            "go", "run", "-buildvcs=false", "./tools/cmd/v1-roadmap-exec",
            "execute-task", "--task", TASK_ID,
            "--graph", f"docs/contracts/release/v1-roadmap-task-graph.v{version}.json",
            "--task-io", f"docs/contracts/release/v1-roadmap-task-io.v{version}.json",
            "--proof-registry",
            f"docs/contracts/release/v1-roadmap-proof-modules.v{version}.json",
            "--private-stage", str(Path(root) / "private-stage"),
        ]
        return subprocess.run(
            command, cwd=ROOT, env=environment, check=False,
            text=True, capture_output=True,
        )


class ProductOrchestrationV52V1023AOutputPhaseSuccessorTest(unittest.TestCase):
    def test_v51_is_immutable_and_reproduces_the_live_defect(self):
        self.assertEqual(
            hashlib.sha256(V51_MANIFEST.read_bytes()).hexdigest(),
            V51_MANIFEST_SHA256,
        )
        task_io = json.loads(V51_TASK_IO.read_text(encoding="utf-8"))
        row = io_task(task_io)
        paths = {item["locator"]: item for item in row["paths"]}
        edges = {
            item["locator"]: item["producer_command_id"]
            for item in row["command_output_edges"]
        }
        for locator in REPAIR_PATHS:
            self.assertEqual(paths[locator]["availability_phase"], "evidence")
            self.assertEqual(paths[locator]["consumption_phase"], "evidence")
            self.assertEqual(edges[locator], IMPLEMENTATION_PRODUCER)
        completed = execute_task(51)
        self.assertNotEqual(completed.returncode, 0)
        self.assertIn(
            f'implementation output edge "{REPAIR_PATHS[0]}" '
            "lacks a task-owned writable path",
            completed.stdout + completed.stderr,
        )

    def test_v52_assigns_only_contract_outputs_to_implementation(self):
        module = load_module()
        generation = module.load_generation(ROOT)
        module.validate_generation(ROOT, generation)
        row = io_task(generation["task_io"])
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
        for locator in REPAIR_PATHS:
            self.assertEqual(paths[locator]["availability_phase"], "implementation")
            self.assertEqual(paths[locator]["consumption_phase"], "implementation")
            self.assertEqual(paths[locator]["output_owner"], TASK_ID)
            self.assertEqual(edges[locator], IMPLEMENTATION_PRODUCER)
            self.assertEqual(catalog[locator]["availability_phase"], "implementation")
        self.assertEqual(paths[REPORT_PATH]["availability_phase"], "evidence")
        self.assertEqual(paths[REPORT_PATH]["consumption_phase"], "evidence")
        self.assertEqual(edges[REPORT_PATH], "V1-023A.producer.0")
        self.assertEqual(catalog[REPORT_PATH]["availability_phase"], "evidence")

    def test_v52_rejects_path_catalog_producer_and_report_drift(self):
        module = load_module()
        generation = module.load_generation(ROOT)
        mutations = (
            lambda value: next(
                item for item in io_task(value["task_io"])["paths"]
                if item["locator"] == REPAIR_PATHS[0]
            ).update({"availability_phase": "evidence"}),
            lambda value: next(
                item for item in value["local_output_catalog"]["rows"]
                if item["task_id"] == TASK_ID
                and item["locator"] == REPAIR_PATHS[1]
            ).update({"availability_phase": "evidence"}),
            lambda value: next(
                item for item in io_task(value["task_io"])["command_output_edges"]
                if item["locator"] == REPAIR_PATHS[2]
            ).update({"producer_command_id": "V1-023A.producer.0"}),
            lambda value: next(
                item for item in io_task(value["task_io"])["paths"]
                if item["locator"] == REPORT_PATH
            ).update({"availability_phase": "implementation"}),
        )
        for mutate in mutations:
            broken = copy.deepcopy(generation)
            mutate(broken)
            with self.assertRaises(module.ValidationFailure):
                module.validate_generation(ROOT, broken)

    def test_v52_controller_passes_output_ownership_preflight(self):
        completed = execute_task(52)
        combined = completed.stdout + completed.stderr
        self.assertNotIn("lacks a task-owned writable path", combined)

    def test_v52_invalidates_exactly_v1_023a_descendants(self):
        module = load_module()
        generation = module.load_generation(ROOT)
        successor = generation["invalidation"]["authority_successor_invalidation"]
        expected = descendants(generation["invalidation"], SOURCE_PHASE)
        self.assertEqual(successor["owner_task_id"], "V1-100")
        self.assertEqual(successor["source_phase_id"], SOURCE_PHASE)
        self.assertEqual(successor["next_ready_phase_id"], SOURCE_PHASE)
        self.assertEqual(successor["invalidated_phase_ids"], expected)
        self.assertIn(SOURCE_PHASE, expected)
        for retained in (
            "V1-021#implementation", "V1-022#implementation",
            "V1-033#implementation", "V1-041#implementation",
        ):
            self.assertNotIn(retained, expected)

    def test_v52_renderer_validator_and_pointer_are_current(self):
        module = load_module()
        self.assertEqual(module.ACTIVE_POINTER, module.OUTPUT_ORDER[-1])
        for argv in (
            [sys.executable, str(MODULE), "--check"],
            [sys.executable, str(VALIDATOR), "--check"],
        ):
            completed = subprocess.run(
                argv, cwd=ROOT, check=False, text=True, capture_output=True
            )
            self.assertEqual(
                completed.returncode, 0, completed.stdout + completed.stderr
            )
        manifest = json.loads(
            (ROOT / "docs/contracts/release/v1-authority-manifest.v52.json")
            .read_text(encoding="utf-8")
        )
        self.assertTrue(manifest["active"])
        self.assertEqual(manifest["manifest_version"], 52)
        self.assertEqual(manifest["predecessor"]["path"], module.V51_POINTER)
        self.assertEqual(manifest["predecessor"]["sha256"], V51_MANIFEST_SHA256)


if __name__ == "__main__":
    unittest.main()
