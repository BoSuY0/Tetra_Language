#!/usr/bin/env python3
"""Product Orchestration V95 V1-062R output-phase successor checks."""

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
MODULE = ROOT / "scripts/release/v1_0/product_orchestration_v95.py"
VALIDATOR = ROOT / "scripts/release/v1_0/validate-v1-roadmap-v95.py"
V94_TASK_IO = ROOT / "docs/contracts/release/v1-roadmap-task-io.v94.json"
V94_MANIFEST = ROOT / "docs/contracts/release/v1-authority-manifest.v94.json"
V94_MANIFEST_SHA256 = (
    "4f3e0b4c50f37ce5479eaae741de497184e8bd70d4833fd9c7c174d6ca7ea32e"
)
TASK_ID = "V1-062R"
SOURCE_PHASE = "V1-062R#implementation"
IMPLEMENTATION_PRODUCER = "V1-062R.implementation_producer.0"
REPAIR_PATH = "docs/contracts/actors/actor-program-registry.v1.json"
REPORT_PATH = "reports/v1_0/actors/actor-program-registry.json"
_MODULE = None
_GENERATION = None


def load_module():
    global _MODULE
    if _MODULE is not None:
        return _MODULE
    if not MODULE.is_file():
        raise AssertionError("V95 V1-062R output-phase renderer is absent")
    spec = importlib.util.spec_from_file_location(
        "product_orchestration_v95", MODULE
    )
    if spec is None or spec.loader is None:
        raise AssertionError("V95 V1-062R output-phase renderer is absent")
    module = importlib.util.module_from_spec(spec)
    sys.modules[spec.name] = module
    spec.loader.exec_module(module)
    _MODULE = module
    return module


def load_generation():
    global _GENERATION
    if _GENERATION is None:
        _GENERATION = load_module().load_generation(ROOT)
    return _GENERATION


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
        node
        for node in invalidation["phase_topological_order"]
        if node in seen
    ]


def execute_task(version):
    environment = os.environ.copy()
    environment["GOCACHE"] = str(
        ROOT / ".cache" / "go-build-v1-062r-v95-controller-red"
    )
    environment["GOTMPDIR"] = str(
        ROOT / ".cache" / "go-tmp-v1-062r-v95-controller-red"
    )
    Path(environment["GOCACHE"]).mkdir(parents=True, exist_ok=True)
    Path(environment["GOTMPDIR"]).mkdir(parents=True, exist_ok=True)
    with tempfile.TemporaryDirectory(
        prefix=".v1-062r-v95-controller-red-", dir=ROOT.parent
    ) as temp_root:
        command = [
            "go",
            "run",
            "-buildvcs=false",
            "./tools/cmd/v1-roadmap-exec",
            "execute-task",
            "--task",
            TASK_ID,
            "--graph",
            (
                "docs/contracts/release/"
                f"v1-roadmap-task-graph.v{version}.json"
            ),
            "--task-io",
            (
                "docs/contracts/release/"
                f"v1-roadmap-task-io.v{version}.json"
            ),
            "--proof-registry",
            (
                "docs/contracts/release/"
                f"v1-roadmap-proof-modules.v{version}.json"
            ),
            "--private-stage",
            str(Path(temp_root) / "private-stage"),
        ]
        return subprocess.run(
            command,
            cwd=ROOT,
            env=environment,
            check=False,
            text=True,
            capture_output=True,
        )


class ProductOrchestrationV95V1062ROutputPhaseSuccessorTest(
    unittest.TestCase
):
    def test_v94_is_immutable_and_reproduces_the_live_defect(self):
        self.assertEqual(
            hashlib.sha256(V94_MANIFEST.read_bytes()).hexdigest(),
            V94_MANIFEST_SHA256,
        )
        task_io = json.loads(V94_TASK_IO.read_text(encoding="utf-8"))
        row = io_task(task_io)
        paths = {item["locator"]: item for item in row["paths"]}
        edges = {
            item["locator"]: item["producer_command_id"]
            for item in row["command_output_edges"]
        }
        self.assertEqual(paths[REPAIR_PATH]["availability_phase"], "evidence")
        self.assertEqual(paths[REPAIR_PATH]["consumption_phase"], "evidence")
        self.assertEqual(edges[REPAIR_PATH], IMPLEMENTATION_PRODUCER)
        completed = execute_task(94)
        self.assertNotEqual(completed.returncode, 0)
        self.assertIn(
            f'implementation output edge "{REPAIR_PATH}" '
            "lacks a task-owned writable path",
            completed.stdout + completed.stderr,
        )

    def test_v95_assigns_only_the_contract_output_to_implementation(self):
        module = load_module()
        generation = load_generation()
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
        self.assertEqual(
            paths[REPAIR_PATH]["availability_phase"], "implementation"
        )
        self.assertEqual(
            paths[REPAIR_PATH]["consumption_phase"], "implementation"
        )
        self.assertEqual(paths[REPAIR_PATH]["output_owner"], TASK_ID)
        self.assertEqual(edges[REPAIR_PATH], IMPLEMENTATION_PRODUCER)
        self.assertEqual(
            catalog[REPAIR_PATH]["availability_phase"], "implementation"
        )
        self.assertEqual(paths[REPORT_PATH]["availability_phase"], "evidence")
        self.assertEqual(paths[REPORT_PATH]["consumption_phase"], "evidence")
        self.assertEqual(edges[REPORT_PATH], "V1-062R.producer.0")
        self.assertEqual(catalog[REPORT_PATH]["availability_phase"], "evidence")

    def test_v95_rejects_path_catalog_producer_and_report_drift(self):
        module = load_module()
        generation = load_generation()
        mutations = (
            lambda value: next(
                item
                for item in io_task(value["task_io"])["paths"]
                if item["locator"] == REPAIR_PATH
            ).update({"availability_phase": "evidence"}),
            lambda value: next(
                item
                for item in io_task(value["task_io"])["paths"]
                if item["locator"] == REPAIR_PATH
            ).update({"consumption_phase": "evidence"}),
            lambda value: next(
                item
                for item in value["local_output_catalog"]["rows"]
                if item["task_id"] == TASK_ID
                and item["locator"] == REPAIR_PATH
            ).update({"availability_phase": "evidence"}),
            lambda value: next(
                item
                for item in io_task(value["task_io"])["command_output_edges"]
                if item["locator"] == REPAIR_PATH
            ).update({"producer_command_id": "V1-062R.producer.0"}),
            lambda value: next(
                item
                for item in io_task(value["task_io"])["paths"]
                if item["locator"] == REPORT_PATH
            ).update({"availability_phase": "implementation"}),
        )
        for mutate in mutations:
            broken = copy.deepcopy(generation)
            mutate(broken)
            with self.assertRaises(module.ValidationFailure):
                module.validate_generation(ROOT, broken)

    def test_v95_removes_the_output_ownership_preflight_defect(self):
        module = load_module()
        generation = load_generation()
        module.validate_generation(ROOT, generation)
        row = io_task(generation["task_io"])
        path = next(
            item for item in row["paths"] if item["locator"] == REPAIR_PATH
        )
        edge = next(
            item
            for item in row["command_output_edges"]
            if item["locator"] == REPAIR_PATH
        )
        self.assertEqual(path["availability_phase"], "implementation")
        self.assertEqual(path["access"], "write")
        self.assertEqual(path["output_owner"], TASK_ID)
        self.assertEqual(edge["producer_command_id"], IMPLEMENTATION_PRODUCER)
        completed = execute_task(95)
        self.assertNotIn(
            f'implementation output edge "{REPAIR_PATH}" '
            "lacks a task-owned writable path",
            completed.stdout + completed.stderr,
        )

    def test_v95_invalidates_exactly_v1_062r_descendants(self):
        module = load_module()
        generation = load_generation()
        successor = generation["invalidation"][
            "authority_successor_invalidation"
        ]
        expected = descendants(generation["invalidation"], SOURCE_PHASE)
        self.assertEqual(successor["owner_task_id"], "V1-100")
        self.assertEqual(successor["source_phase_id"], SOURCE_PHASE)
        self.assertEqual(successor["next_ready_phase_id"], SOURCE_PHASE)
        self.assertEqual(successor["invalidated_phase_ids"], expected)
        self.assertEqual(successor["invalidated_phase_count"], 172)
        for retained in (
            "V1-044#implementation",
            "V1-045#implementation",
            "V1-062A#implementation",
            "V1-076B#implementation",
            "V1-101#implementation",
        ):
            self.assertNotIn(retained, expected)

    def test_v95_renderer_validator_and_pointer_are_current(self):
        module = load_module()
        self.assertEqual(module.ACTIVE_POINTER, module.OUTPUT_ORDER[-1])
        for argv in (
            [sys.executable, "-B", str(MODULE), "--check"],
            [sys.executable, "-B", str(VALIDATOR), "--check"],
        ):
            completed = subprocess.run(
                argv,
                cwd=ROOT,
                check=False,
                text=True,
                capture_output=True,
            )
            self.assertEqual(
                completed.returncode,
                0,
                completed.stdout + completed.stderr,
            )
        manifest = json.loads(
            (
                ROOT
                / "docs/contracts/release/v1-authority-manifest.v95.json"
            ).read_text(encoding="utf-8")
        )
        self.assertTrue(manifest["active"])
        self.assertEqual(manifest["manifest_version"], 95)
        self.assertEqual(manifest["predecessor"]["path"], module.V94_POINTER)
        self.assertEqual(
            manifest["predecessor"]["sha256"], V94_MANIFEST_SHA256
        )


if __name__ == "__main__":
    unittest.main()
