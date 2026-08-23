#!/usr/bin/env python3
"""Product Orchestration V99 V1-064Q output-phase checks."""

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
MODULE = ROOT / "scripts/release/v1_0/product_orchestration_v99.py"
VALIDATOR = ROOT / "scripts/release/v1_0/validate-v1-roadmap-v99.py"
V98_TASK_IO = ROOT / "docs/contracts/release/v1-roadmap-task-io.v98.json"
V98_CATALOG = (
    ROOT / "docs/contracts/release/v1-roadmap-local-output-catalog.v97.json"
)
V98_MANIFEST = ROOT / "docs/contracts/release/v1-authority-manifest.v98.json"
V98_MANIFEST_SHA256 = (
    "93dc5efc9f13b4a2c4a570be66f8f5ad8a23a1d20de6420c872daa46ca9baee1"
)
TASK_ID = "V1-064Q"
SOURCE_PHASE = "V1-064Q#implementation"
NEXT_READY_PHASE = SOURCE_PHASE
IMPLEMENTATION_PRODUCER = "V1-064Q.implementation_producer.0"
EVIDENCE_PRODUCER = "V1-064Q.producer.0"
REPAIR_PATH = "docs/contracts/actors/actor-scheduler-queue.v1.json"
EVIDENCE_REPORT = "reports/v1_0/actors/actor-scheduler-queue.json"
NEGATIVE_ROWS = (
    (
        "Reject any V1-064Q implementation-producer edge whose task-I/O "
        "or local-catalog row is not implementation-available."
    ),
    (
        "Reject promotion of the Actor scheduler queue report out of "
        "evidence or replacement of its evidence producer."
    ),
)
_MODULE = None
_GENERATION = None


def load_module():
    global _MODULE
    if _MODULE is not None:
        return _MODULE
    if not MODULE.is_file():
        raise AssertionError("V99 V1-064Q output-phase renderer is absent")
    spec = importlib.util.spec_from_file_location(
        "product_orchestration_v99", MODULE
    )
    if spec is None or spec.loader is None:
        raise AssertionError("V99 V1-064Q output-phase renderer is absent")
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
        ROOT / ".cache" / "go-build-v1-064q-v99-controller"
    )
    environment["GOTMPDIR"] = str(
        ROOT / ".cache" / "go-tmp-v1-064q-v99-controller"
    )
    Path(environment["GOCACHE"]).mkdir(parents=True, exist_ok=True)
    Path(environment["GOTMPDIR"]).mkdir(parents=True, exist_ok=True)
    with tempfile.TemporaryDirectory(
        prefix=".v1-064q-v99-controller-", dir=ROOT.parent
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
            f"docs/contracts/release/v1-roadmap-task-graph.v{version}.json",
            "--task-io",
            f"docs/contracts/release/v1-roadmap-task-io.v{version}.json",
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


class ProductOrchestrationV99V1064QOutputPhaseTest(unittest.TestCase):
    def test_v98_is_immutable_and_reproduces_the_live_defect(self):
        self.assertEqual(
            hashlib.sha256(V98_MANIFEST.read_bytes()).hexdigest(),
            V98_MANIFEST_SHA256,
        )
        task_io = json.loads(V98_TASK_IO.read_text(encoding="utf-8"))
        catalog = json.loads(V98_CATALOG.read_text(encoding="utf-8"))
        row = io_task(task_io)
        paths = {item["locator"]: item for item in row["paths"]}
        edges = {
            item["locator"]: item["producer_command_id"]
            for item in row["command_output_edges"]
        }
        catalog_rows = {
            item["locator"]: item
            for item in catalog["rows"]
            if item["task_id"] == TASK_ID
        }
        self.assertEqual(paths[REPAIR_PATH]["availability_phase"], "evidence")
        self.assertEqual(paths[REPAIR_PATH]["consumption_phase"], "evidence")
        self.assertEqual(
            catalog_rows[REPAIR_PATH]["availability_phase"], "evidence"
        )
        self.assertEqual(edges[REPAIR_PATH], IMPLEMENTATION_PRODUCER)
        completed = execute_task(98)
        self.assertNotEqual(completed.returncode, 0)
        self.assertIn(
            f'implementation output edge "{REPAIR_PATH}" '
            "lacks a task-owned writable path",
            completed.stdout + completed.stderr,
        )

    def test_v99_repairs_only_the_generated_contract_output_phase(self):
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
        self.assertEqual(paths[EVIDENCE_REPORT]["availability_phase"], "evidence")
        self.assertEqual(paths[EVIDENCE_REPORT]["consumption_phase"], "evidence")
        self.assertEqual(edges[EVIDENCE_REPORT], EVIDENCE_PRODUCER)
        self.assertEqual(
            catalog[EVIDENCE_REPORT]["availability_phase"], "evidence"
        )

    def test_v99_adds_exact_negative_contracts(self):
        module = load_module()
        generation = load_generation()
        module.validate_generation(ROOT, generation)
        rows = io_task(generation["task_io"])["negative_tests"]
        for negative in NEGATIVE_ROWS:
            self.assertEqual(rows.count(negative), 1)

    def test_v99_rejects_output_and_evidence_boundary_drift(self):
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
                for item in io_task(value["task_io"])["paths"]
                if item["locator"] == EVIDENCE_REPORT
            ).update({"availability_phase": "implementation"}),
            lambda value: next(
                item
                for item in io_task(value["task_io"])["command_output_edges"]
                if item["locator"] == REPAIR_PATH
            ).update({"producer_command_id": EVIDENCE_PRODUCER}),
        )
        for mutate in mutations:
            broken = copy.deepcopy(generation)
            mutate(broken)
            with self.assertRaises(module.ValidationFailure):
                module.validate_generation(ROOT, broken)

    def test_v99_removes_the_output_ownership_preflight_defect(self):
        module = load_module()
        generation = load_generation()
        module.validate_generation(ROOT, generation)
        completed = execute_task(99)
        diagnostic = completed.stdout + completed.stderr
        self.assertNotEqual(completed.returncode, 0)
        self.assertNotIn(
            f'implementation output edge "{REPAIR_PATH}" '
            "lacks a task-owned writable path",
            diagnostic,
        )

    def test_v99_invalidates_only_v1_064q_descendants(self):
        module = load_module()
        generation = load_generation()
        successor = generation["invalidation"][
            "authority_successor_invalidation"
        ]
        expected = descendants(generation["invalidation"], SOURCE_PHASE)
        self.assertEqual(successor["owner_task_id"], "V1-100")
        self.assertEqual(successor["source_phase_id"], SOURCE_PHASE)
        self.assertEqual(successor["next_ready_phase_id"], NEXT_READY_PHASE)
        self.assertEqual(successor["invalidated_phase_ids"], expected)
        self.assertEqual(successor["invalidated_phase_count"], 164)
        for retained in (
            "V1-045#implementation",
            "V1-062A#implementation",
            "V1-062R#implementation",
            "V1-063A#implementation",
            "V1-063B#implementation",
            "V1-076B#implementation",
            "V1-101#implementation",
        ):
            self.assertNotIn(retained, expected)

    def test_v99_renderer_validator_and_pointer_are_current(self):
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
                ROOT / "docs/contracts/release/v1-authority-manifest.v99.json"
            ).read_text(encoding="utf-8")
        )
        self.assertTrue(manifest["active"])
        self.assertEqual(manifest["manifest_version"], 99)
        self.assertEqual(manifest["predecessor"]["path"], module.V98_POINTER)
        self.assertEqual(
            manifest["predecessor"]["sha256"], V98_MANIFEST_SHA256
        )


if __name__ == "__main__":
    unittest.main()
