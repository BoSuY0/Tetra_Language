#!/usr/bin/env python3
"""Product Orchestration V53 V1-023A focused-test ownership checks."""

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
MODULE = ROOT / "scripts/release/v1_0/product_orchestration_v53.py"
VALIDATOR = ROOT / "scripts/release/v1_0/validate-v1-roadmap-v53.py"
V52_TASK_IO = ROOT / "docs/contracts/release/v1-roadmap-task-io.v52.json"
V52_MANIFEST = ROOT / "docs/contracts/release/v1-authority-manifest.v52.json"
V52_MANIFEST_SHA256 = (
    "3ac5c508e93683bdb934fd5d71eaaf17e534abcfd0526eb2349809a158e07177"
)
TASK_ID = "V1-023A"
SOURCE_PHASE = "V1-023A#implementation"
IMPLEMENTATION_PRODUCER = "V1-023A.implementation_producer.0"
FOCUSED_COMMAND_ID = "V1-023A.tdd.1"
TEST_PATHS = (
    "compiler/internal/format/tobj/memory_runtime_v2_contract_test.go",
    "compiler/internal/callabi/memory_runtime_v2_contract_test.go",
)
NEGATIVE_ROW = (
    "Reject a focused V1-023A proof command that selects zero MemoryRuntimeV2 "
    "or stale-memrt tests."
)


def load_module():
    spec = importlib.util.spec_from_file_location(
        "product_orchestration_v53", MODULE
    )
    if spec is None or spec.loader is None:
        raise AssertionError("V53 renderer is unavailable")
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
    outside_cache = Path("/home/tetra/.cache")
    outside_cache.mkdir(exist_ok=True)
    with tempfile.TemporaryDirectory(
        prefix="tetra-v1-023a-focused-owner-", dir=outside_cache
    ) as root:
        environment = os.environ.copy()
        environment["GOCACHE"] = str(
            ROOT / ".cache" / "go-build-v1-023a-v53-controller"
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


class ProductOrchestrationV53V1023AFocusedTestOwnershipSuccessorTest(
    unittest.TestCase
):
    def test_v52_is_immutable_and_focused_gate_selects_zero_tests(self):
        self.assertEqual(
            hashlib.sha256(V52_MANIFEST.read_bytes()).hexdigest(),
            V52_MANIFEST_SHA256,
        )
        task_io = json.loads(V52_TASK_IO.read_text(encoding="utf-8"))
        row = io_task(task_io)
        paths = {item["locator"] for item in row["paths"]}
        for locator in TEST_PATHS:
            self.assertNotIn(locator, paths)
        command = next(
            item for item in row["commands"] if item["id"] == FOCUSED_COMMAND_ID
        )
        environment = os.environ.copy()
        environment["GOCACHE"] = str(
            ROOT / ".cache" / "go-build-v1-023a-v53-red"
        )
        completed = subprocess.run(
            command["argv"], cwd=ROOT, env=environment, check=False,
            text=True, capture_output=True,
        )
        combined = completed.stdout + completed.stderr
        self.assertEqual(completed.returncode, 0, combined)
        self.assertEqual(combined.count("[no tests to run]"), 2, combined)

    def test_v53_assigns_exact_focused_tests_to_v1_023a(self):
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
        authored = next(
            item for item in generation["task_graph"]["tasks"]
            if item["id"] == TASK_ID
        )["authored_task_detail"]["files"]
        for locator in TEST_PATHS:
            path = paths[locator]
            self.assertEqual(path["role"], "new")
            self.assertEqual(path["access"], "write")
            self.assertEqual(path["output_owner"], TASK_ID)
            self.assertEqual(path["availability_phase"], "implementation")
            self.assertEqual(path["consumption_phase"], "implementation")
            self.assertEqual(edges[locator], IMPLEMENTATION_PRODUCER)
            self.assertEqual(catalog[locator]["availability_phase"], "implementation")
            self.assertIn("N:" + locator, authored)
            self.assertIn(
                f"Exact declared output {locator} is valid and producer-bound.",
                row["evidence_requirements"],
            )
        self.assertIn(NEGATIVE_ROW, row["negative_tests"])

    def test_v53_rejects_path_catalog_edge_and_authored_file_drift(self):
        module = load_module()
        generation = module.load_generation(ROOT)
        mutations = (
            lambda value: next(
                item for item in io_task(value["task_io"])["paths"]
                if item["locator"] == TEST_PATHS[0]
            ).update({"output_owner": None}),
            lambda value: next(
                item for item in value["local_output_catalog"]["rows"]
                if item["task_id"] == TASK_ID and item["locator"] == TEST_PATHS[0]
            ).update({"availability_phase": "evidence"}),
            lambda value: next(
                item for item in io_task(value["task_io"])["command_output_edges"]
                if item["locator"] == TEST_PATHS[1]
            ).update({"producer_command_id": "V1-023A.producer.0"}),
            lambda value: next(
                item for item in value["task_graph"]["tasks"]
                if item["id"] == TASK_ID
            )["authored_task_detail"]["files"].remove("N:" + TEST_PATHS[1]),
        )
        for mutate in mutations:
            broken = copy.deepcopy(generation)
            mutate(broken)
            with self.assertRaises(module.ValidationFailure):
                module.validate_generation(ROOT, broken)

    def test_v53_controller_passes_output_ownership_preflight(self):
        completed = execute_task(53)
        combined = completed.stdout + completed.stderr
        self.assertNotIn("lacks a task-owned writable path", combined)

    def test_v53_invalidates_exactly_v1_023a_descendants(self):
        module = load_module()
        generation = module.load_generation(ROOT)
        successor = generation["invalidation"]["authority_successor_invalidation"]
        expected = descendants(generation["invalidation"], SOURCE_PHASE)
        self.assertEqual(successor["owner_task_id"], "V1-100")
        self.assertEqual(successor["source_phase_id"], SOURCE_PHASE)
        self.assertEqual(successor["next_ready_phase_id"], SOURCE_PHASE)
        self.assertEqual(successor["invalidated_phase_ids"], expected)
        self.assertEqual(successor["invalidated_phase_count"], len(expected))
        for retained in (
            "V1-021#implementation", "V1-022#implementation",
            "V1-033#implementation", "V1-041#implementation",
        ):
            self.assertNotIn(retained, expected)

    def test_v53_renderer_validator_and_pointer_are_current(self):
        module = load_module()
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
            (ROOT / "docs/contracts/release/v1-authority-manifest.v53.json")
            .read_text(encoding="utf-8")
        )
        self.assertTrue(manifest["active"])
        self.assertEqual(manifest["manifest_version"], 53)
        self.assertEqual(manifest["predecessor"]["path"], module.V52_POINTER)
        self.assertEqual(manifest["predecessor"]["sha256"], V52_MANIFEST_SHA256)


if __name__ == "__main__":
    unittest.main()
