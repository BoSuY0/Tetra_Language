#!/usr/bin/env python3
"""Product Orchestration V54 V1-023A contract-runner successor checks."""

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
MODULE = ROOT / "scripts/release/v1_0/product_orchestration_v54.py"
VALIDATOR = ROOT / "scripts/release/v1_0/validate-v1-roadmap-v54.py"
V53_GRAPH = ROOT / "docs/contracts/release/v1-roadmap-task-graph.v53.json"
V53_TASK_IO = ROOT / "docs/contracts/release/v1-roadmap-task-io.v53.json"
V53_MANIFEST = ROOT / "docs/contracts/release/v1-authority-manifest.v53.json"
V53_MANIFEST_SHA256 = (
    "e1400fafe1c66eb0e873f47c22893d130f1015fbb2eaff0fcbddb616418c1bed"
)
TASK_ID = "V1-023A"
SOURCE_PHASE = "V1-023A#implementation"
IMPLEMENTATION_PRODUCER = "V1-023A.implementation_producer.0"
VALIDATOR_DIR = "compiler/cmd/validate-memory-report"
VALIDATOR_OUTPUTS = (
    "compiler/cmd/validate-memory-report/main.go",
    "compiler/cmd/validate-memory-report/memory_runtime_v2_contracts_test.go",
)
CURRENT_LAYOUT_PHRASES = (
    "527,168-byte combined logical extent",
    "536,576-byte combined page extent",
    "4,096-byte control page",
    "4,096-byte evidence page",
    "528,384-byte PlanV5 extent",
)
NEGATIVE_ROWS = (
    "Reject a V1-023A integration runner that lacks the exact --contracts-only "
    "evidence-envelope and generated-contract validation ABI.",
    "Reject superseded monolithic 788,416-byte storage, a six-slot domain move, "
    "or a 24-byte move entry in the frozen v3 provider.",
)


def load_module():
    spec = importlib.util.spec_from_file_location(
        "product_orchestration_v54", MODULE
    )
    if spec is None or spec.loader is None:
        raise AssertionError("V54 renderer is unavailable")
    module = importlib.util.module_from_spec(spec)
    sys.modules[spec.name] = module
    spec.loader.exec_module(module)
    return module


def io_task(container, task_id=TASK_ID):
    return next(row for row in container["tasks"] if row["task_id"] == task_id)


def graph_task(container, task_id=TASK_ID):
    return next(row for row in container["tasks"] if row["id"] == task_id)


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
        prefix="tetra-v1-023a-contract-runner-", dir=outside_cache
    ) as root:
        environment = os.environ.copy()
        environment["GOCACHE"] = str(
            ROOT / ".cache" / "go-build-v1-023a-v54-controller"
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


class ProductOrchestrationV54V1023AContractRunnerSuccessorTest(
    unittest.TestCase
):
    def test_v53_is_immutable_and_exposes_exact_contract_conflicts(self):
        self.assertEqual(
            hashlib.sha256(V53_MANIFEST.read_bytes()).hexdigest(),
            V53_MANIFEST_SHA256,
        )
        graph = json.loads(V53_GRAPH.read_text(encoding="utf-8"))
        detail = graph_task(graph)["authored_task_detail"]
        implementation = detail["implement"][2]
        self.assertIn("788,416-byte static storage", implementation)
        for phrase in CURRENT_LAYOUT_PHRASES:
            self.assertNotIn(phrase, implementation)
        self.assertIn("old seven-argument domain move", detail["forbidden"])

        task_io = json.loads(V53_TASK_IO.read_text(encoding="utf-8"))
        row = io_task(task_io)
        validator = next(
            item for item in row["paths"] if item["locator"] == VALIDATOR_DIR
        )
        self.assertEqual(validator["access"], "read")
        self.assertIsNone(validator["output_owner"])
        integration = next(
            item for item in row["commands"]
            if item["id"] == "V1-023A.integration.0"
        )
        self.assertIn("--contracts-only", integration["argv"])
        for locator in VALIDATOR_OUTPUTS:
            self.assertNotIn(locator, row["declared_output_locators"])

    def test_v54_repairs_layout_domain_move_and_exact_runner_ownership(self):
        module = load_module()
        generation = module.load_generation(ROOT)
        module.validate_generation(ROOT, generation)
        detail = graph_task(generation["task_graph"])["authored_task_detail"]
        implementation = detail["implement"][2]
        self.assertNotIn("788,416-byte static storage", implementation)
        for phrase in CURRENT_LAYOUT_PHRASES:
            self.assertIn(phrase, implementation)
        self.assertNotIn("old seven-argument domain move", detail["forbidden"])
        self.assertIn("old six-slot domain move", detail["forbidden"])
        self.assertIn("24-byte move entry", detail["forbidden"])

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
        for index, locator in enumerate(VALIDATOR_OUTPUTS):
            path = paths[locator]
            self.assertEqual(path["access"], "read_write" if index == 0 else "write")
            self.assertEqual(path["output_owner"], TASK_ID)
            self.assertEqual(path["availability_phase"], "implementation")
            self.assertEqual(edges[locator], IMPLEMENTATION_PRODUCER)
            self.assertEqual(catalog[locator]["content_contract_kind"], "BYTES")
            self.assertIn(locator, row["declared_output_locators"])
        for negative in NEGATIVE_ROWS:
            self.assertIn(negative, row["negative_tests"])
        authored = detail["files"]
        self.assertIn("E:" + VALIDATOR_OUTPUTS[0], authored)
        self.assertIn("N:" + VALIDATOR_OUTPUTS[1], authored)

        v1_025 = io_task(generation["task_io"], "V1-025")
        later_validator = next(
            item for item in v1_025["paths"]
            if item["locator"] == VALIDATOR_DIR
        )
        self.assertEqual(
            later_validator["producer_closure"],
            ["authority-baseline", TASK_ID, "V1-025"],
        )

    def test_v54_rejects_runner_layout_and_downstream_closure_mutations(self):
        module = load_module()
        generation = module.load_generation(ROOT)
        mutations = (
            lambda value: next(
                item for item in io_task(value["task_io"])["paths"]
                if item["locator"] == VALIDATOR_OUTPUTS[0]
            ).update({"output_owner": None}),
            lambda value: next(
                item for item in value["local_output_catalog"]["rows"]
                if item["task_id"] == TASK_ID
                and item["locator"] == VALIDATOR_OUTPUTS[1]
            ).update({"availability_phase": "evidence"}),
            lambda value: graph_task(value["task_graph"])[
                "authored_task_detail"
            ]["implement"].__setitem__(
                2,
                graph_task(value["task_graph"])["authored_task_detail"][
                    "implement"
                ][2].replace(
                    "527,168-byte combined logical extent",
                    "788,416-byte static storage",
                ),
            ),
            lambda value: next(
                item for item in io_task(value["task_io"], "V1-025")["paths"]
                if item["locator"] == VALIDATOR_DIR
            )["producer_closure"].remove(TASK_ID),
        )
        for mutate in mutations:
            broken = copy.deepcopy(generation)
            mutate(broken)
            with self.assertRaises(module.ValidationFailure):
                module.validate_generation(ROOT, broken)

    def test_v54_controller_passes_exact_output_ownership_preflight(self):
        completed = execute_task(54)
        combined = completed.stdout + completed.stderr
        self.assertNotIn("lacks a task-owned writable path", combined)

    def test_v54_invalidates_exactly_v1_023a_descendants(self):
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

    def test_v54_renderer_validator_and_pointer_are_current(self):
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
            (ROOT / "docs/contracts/release/v1-authority-manifest.v54.json")
            .read_text(encoding="utf-8")
        )
        self.assertTrue(manifest["active"])
        self.assertEqual(manifest["manifest_version"], 54)
        self.assertEqual(manifest["predecessor"]["path"], module.V53_POINTER)
        self.assertEqual(manifest["predecessor"]["sha256"], V53_MANIFEST_SHA256)


if __name__ == "__main__":
    unittest.main()
