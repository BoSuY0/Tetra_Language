#!/usr/bin/env python3
"""Product Orchestration V97 V1-063A output-phase successor checks."""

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
MODULE = ROOT / "scripts/release/v1_0/product_orchestration_v97.py"
VALIDATOR = ROOT / "scripts/release/v1_0/validate-v1-roadmap-v97.py"
V96_TASK_IO = ROOT / "docs/contracts/release/v1-roadmap-task-io.v96.json"
V96_MANIFEST = ROOT / "docs/contracts/release/v1-authority-manifest.v96.json"
V96_MANIFEST_SHA256 = (
    "245d26b9e06c7742c516b87e621c5ff09701cf71e23f41e36c4fc6b68f7332b1"
)
TASK_ID = "V1-063A"
SOURCE_PHASE = "V1-063A#implementation"
IMPLEMENTATION_PRODUCER = "V1-063A.implementation_producer.0"
EVIDENCE_PRODUCER = "V1-063A.producer.0"
EVIDENCE_REPORT = "reports/v1_0/actors/actor-slot-lifetime.json"
REPAIR_PATHS = (
    "compiler/internal/actorsrt/actor_shadow_context_v1.go",
    "compiler/internal/actorsrt/actor_shadow_context_v1_test.go",
    "compiler/internal/actorsrt/actor_slot_v1.go",
    "docs/contracts/actors/actor-shadow-context-layout.v1.json",
    "docs/contracts/actors/actor-slot-layout.v1.json",
    "docs/contracts/actors/actor-task-owned-region-layout.v1.json",
    "docs/contracts/actors/task-join-waiter-layout.v1.json",
    "reports/v1_0/actors/actor-shadow-context-lifecycle.json",
)
NEGATIVE_ROWS = (
    (
        "Reject any V1-063A implementation-producer edge whose task-I/O "
        "or local-catalog row is not implementation-available."
    ),
    (
        "Reject promotion of the ActorSlot lifetime evidence report out of "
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
        raise AssertionError("V97 V1-063A output-phase renderer is absent")
    spec = importlib.util.spec_from_file_location(
        "product_orchestration_v97", MODULE
    )
    if spec is None or spec.loader is None:
        raise AssertionError("V97 V1-063A output-phase renderer is absent")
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
        ROOT / ".cache" / "go-build-v1-063a-v97-controller"
    )
    environment["GOTMPDIR"] = str(
        ROOT / ".cache" / "go-tmp-v1-063a-v97-controller"
    )
    Path(environment["GOCACHE"]).mkdir(parents=True, exist_ok=True)
    Path(environment["GOTMPDIR"]).mkdir(parents=True, exist_ok=True)
    with tempfile.TemporaryDirectory(
        prefix=".v1-063a-v97-controller-", dir=ROOT.parent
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


class ProductOrchestrationV97V1063AOutputPhaseSuccessorTest(
    unittest.TestCase
):
    def test_v96_is_immutable_and_reproduces_the_live_defect(self):
        self.assertEqual(
            hashlib.sha256(V96_MANIFEST.read_bytes()).hexdigest(),
            V96_MANIFEST_SHA256,
        )
        task_io = json.loads(V96_TASK_IO.read_text(encoding="utf-8"))
        row = io_task(task_io)
        paths = {item["locator"]: item for item in row["paths"]}
        edges = {
            item["locator"]: item["producer_command_id"]
            for item in row["command_output_edges"]
        }
        mismatches = {
            locator
            for locator in REPAIR_PATHS
            if paths[locator]["availability_phase"] == "evidence"
            and paths[locator]["consumption_phase"] == "evidence"
            and edges[locator] == IMPLEMENTATION_PRODUCER
        }
        self.assertEqual(mismatches, set(REPAIR_PATHS))
        completed = execute_task(96)
        self.assertNotEqual(completed.returncode, 0)
        self.assertIn(
            f'implementation output edge "{REPAIR_PATHS[0]}" '
            "lacks a task-owned writable path",
            completed.stdout + completed.stderr,
        )

    def test_v97_assigns_only_product_outputs_to_implementation(self):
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
        for locator in REPAIR_PATHS:
            self.assertEqual(
                paths[locator]["availability_phase"], "implementation"
            )
            self.assertEqual(
                paths[locator]["consumption_phase"], "implementation"
            )
            self.assertEqual(paths[locator]["output_owner"], TASK_ID)
            self.assertEqual(edges[locator], IMPLEMENTATION_PRODUCER)
            self.assertEqual(
                catalog[locator]["availability_phase"], "implementation"
            )
        self.assertEqual(
            paths[EVIDENCE_REPORT]["availability_phase"], "evidence"
        )
        self.assertEqual(
            paths[EVIDENCE_REPORT]["consumption_phase"], "evidence"
        )
        self.assertEqual(edges[EVIDENCE_REPORT], EVIDENCE_PRODUCER)
        self.assertEqual(
            catalog[EVIDENCE_REPORT]["availability_phase"], "evidence"
        )
        for row in NEGATIVE_ROWS:
            count = io_task(generation["task_io"])["negative_tests"].count(row)
            self.assertEqual(count, 1)

    def test_v97_rejects_path_catalog_producer_and_report_drift(self):
        module = load_module()
        generation = load_generation()
        mutations = (
            lambda value: next(
                item
                for item in io_task(value["task_io"])["paths"]
                if item["locator"] == REPAIR_PATHS[0]
            ).update({"availability_phase": "evidence"}),
            lambda value: next(
                item
                for item in value["local_output_catalog"]["rows"]
                if item["task_id"] == TASK_ID
                and item["locator"] == REPAIR_PATHS[-1]
            ).update({"availability_phase": "evidence"}),
            lambda value: next(
                item
                for item in io_task(value["task_io"])["command_output_edges"]
                if item["locator"] == REPAIR_PATHS[1]
            ).update({"producer_command_id": EVIDENCE_PRODUCER}),
            lambda value: next(
                item
                for item in io_task(value["task_io"])["paths"]
                if item["locator"] == EVIDENCE_REPORT
            ).update({"availability_phase": "implementation"}),
        )
        for mutate in mutations:
            broken = copy.deepcopy(generation)
            mutate(broken)
            with self.assertRaises(module.ValidationFailure):
                module.validate_generation(ROOT, broken)

    def test_v97_removes_every_output_ownership_preflight_defect(self):
        module = load_module()
        generation = load_generation()
        module.validate_generation(ROOT, generation)
        completed = execute_task(97)
        diagnostic = completed.stdout + completed.stderr
        for locator in REPAIR_PATHS:
            self.assertNotIn(
                f'implementation output edge "{locator}" '
                "lacks a task-owned writable path",
                diagnostic,
            )

    def test_v97_invalidates_exactly_v1_063a_descendants(self):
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
        self.assertEqual(successor["invalidated_phase_count"], 170)
        for retained in (
            "V1-045#implementation",
            "V1-050#implementation",
            "V1-062A#implementation",
            "V1-062R#implementation",
            "V1-076B#implementation",
            "V1-101#implementation",
        ):
            self.assertNotIn(retained, expected)

    def test_v97_renderer_validator_and_pointer_are_current(self):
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
                / "docs/contracts/release/v1-authority-manifest.v97.json"
            ).read_text(encoding="utf-8")
        )
        self.assertTrue(manifest["active"])
        self.assertEqual(manifest["manifest_version"], 97)
        self.assertEqual(manifest["predecessor"]["path"], module.V96_POINTER)
        self.assertEqual(
            manifest["predecessor"]["sha256"], V96_MANIFEST_SHA256
        )


if __name__ == "__main__":
    unittest.main()
