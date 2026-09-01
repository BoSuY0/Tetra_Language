#!/usr/bin/env python3
"""Product Orchestration V107 V1-065 output-phase checks."""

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
MODULE = ROOT / "scripts/release/v1_0/product_orchestration_v107.py"
VALIDATOR = ROOT / "scripts/release/v1_0/validate-v1-roadmap-v107.py"
V106_TASK_IO = ROOT / "docs/contracts/release/v1-roadmap-task-io.v106.json"
V106_CATALOG = (
    ROOT / "docs/contracts/release/v1-roadmap-local-output-catalog.v105.json"
)
V106_MANIFEST = ROOT / "docs/contracts/release/v1-authority-manifest.v106.json"
V106_MANIFEST_SHA256 = (
    "d1e8533c7580c6912270d38953d09be9924567b30f11f87d3ca2ebc8421d1f77"
)
TASK_ID = "V1-065"
SOURCE_PHASE = "V1-065#implementation"
NEXT_READY_PHASE = SOURCE_PHASE
IMPLEMENTATION_PRODUCER = "V1-065.implementation_producer.0"
EVIDENCE_PRODUCER = "V1-065.producer.0"
REPAIR_PATH = "docs/contracts/actors/actor-language-api.v1.json"
EVIDENCE_REPORT = "reports/v1_0/actors/actor-mailbox-memory.json"
NEGATIVE_ROWS = (
    (
        "Reject any V1-065 implementation-producer edge whose task-I/O "
        "or local-catalog row is not implementation-available."
    ),
    (
        "Reject promotion of the Actor language API contract out of "
        "implementation, or promotion of the Actor mailbox memory report "
        "out of evidence or replacement of either producer."
    ),
)
_MODULE = None
_GENERATION = None


def load_module():
    global _MODULE
    if _MODULE is not None:
        return _MODULE
    if not MODULE.is_file():
        raise AssertionError("V107 V1-065 output-phase renderer is absent")
    spec = importlib.util.spec_from_file_location(
        "product_orchestration_v107", MODULE
    )
    if spec is None or spec.loader is None:
        raise AssertionError("V107 V1-065 output-phase renderer is absent")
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
        ROOT / ".cache" / "go-build-v1-065-v107-controller"
    )
    environment["GOTMPDIR"] = str(
        ROOT / ".cache" / "go-tmp-v1-065-v107-controller"
    )
    Path(environment["GOCACHE"]).mkdir(parents=True, exist_ok=True)
    Path(environment["GOTMPDIR"]).mkdir(parents=True, exist_ok=True)
    with tempfile.TemporaryDirectory(
        prefix=".v1-065-v107-controller-", dir=ROOT.parent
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


class ProductOrchestrationV107V1065OutputPhaseTest(unittest.TestCase):
    def test_v106_is_immutable_and_reproduces_the_live_defect(self):
        self.assertEqual(
            hashlib.sha256(V106_MANIFEST.read_bytes()).hexdigest(),
            V106_MANIFEST_SHA256,
        )
        task_io = json.loads(V106_TASK_IO.read_text(encoding="utf-8"))
        catalog = json.loads(V106_CATALOG.read_text(encoding="utf-8"))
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
        completed = execute_task(106)
        self.assertNotEqual(completed.returncode, 0)
        self.assertIn(
            f'implementation output edge "{REPAIR_PATH}" '
            "lacks a task-owned writable path",
            completed.stdout + completed.stderr,
        )

    def test_v107_repairs_only_the_actor_language_api_output_phase(self):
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

    def test_v107_adds_exact_negative_contracts(self):
        module = load_module()
        generation = load_generation()
        module.validate_generation(ROOT, generation)
        rows = io_task(generation["task_io"])["negative_tests"]
        for negative in NEGATIVE_ROWS:
            self.assertEqual(rows.count(negative), 1)

    def test_v107_rejects_output_and_evidence_boundary_drift(self):
        module = load_module()
        generation = load_generation()
        module.validate_generation(ROOT, generation)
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
            lambda value: next(
                item
                for item in io_task(value["task_io"])["command_output_edges"]
                if item["locator"] == EVIDENCE_REPORT
            ).update({"producer_command_id": IMPLEMENTATION_PRODUCER}),
        )
        for mutate in mutations:
            broken = copy.deepcopy(generation)
            mutate(broken)
            with self.assertRaises(module.ValidationFailure):
                module.validate_generation(ROOT, broken)

    def test_v107_removes_the_output_ownership_preflight_defect(self):
        module = load_module()
        generation = load_generation()
        module.validate_generation(ROOT, generation)
        completed = execute_task(107)
        diagnostic = completed.stdout + completed.stderr
        self.assertNotIn(
            f'implementation output edge "{REPAIR_PATH}" '
            "lacks a task-owned writable path",
            diagnostic,
        )

    def test_v107_invalidates_only_v1_065_descendants(self):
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
        self.assertEqual(successor["invalidated_phase_count"], 156)
        for retained in (
            "V1-064S#implementation",
            "V1-068P#implementation",
            "V1-069A#implementation",
            "V1-083#implementation",
            "V1-101#implementation",
        ):
            self.assertNotIn(retained, expected)

    def test_v107_renderer_validator_and_pointer_are_current(self):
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
                ROOT / "docs/contracts/release/v1-authority-manifest.v107.json"
            ).read_text(encoding="utf-8")
        )
        self.assertTrue(manifest["active"])
        self.assertEqual(manifest["manifest_version"], 107)
        self.assertEqual(manifest["predecessor"]["path"], module.V106_POINTER)
        self.assertEqual(
            manifest["predecessor"]["sha256"], V106_MANIFEST_SHA256
        )


if __name__ == "__main__":
    unittest.main()
