#!/usr/bin/env python3
"""Product Orchestration V55 V1-023I owner-fixture successor checks."""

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
MODULE = ROOT / "scripts/release/v1_0/product_orchestration_v55.py"
VALIDATOR = ROOT / "scripts/release/v1_0/validate-v1-roadmap-v55.py"
V54_TASK_IO = ROOT / "docs/contracts/release/v1-roadmap-task-io.v54.json"
V54_MANIFEST = ROOT / "docs/contracts/release/v1-authority-manifest.v54.json"
V54_MANIFEST_SHA256 = (
    "2a5347ae55826cc856ef7c577607f6c950006c7a1154f70bf43f8046afafcb95"
)
TASK_ID = "V1-023I"
SOURCE_PHASE = "V1-023I#implementation"
GATE_PATH = "scripts/release/memory/memory-core-v2-gate.sh"
TEST_PATH = "compiler/tests/memory/memory_core_v2_gate_test.go"
FIXTURE_PATH = "compiler/tests/fixtures/memory_owner_return_v1.tetra"


def load_module():
    spec = importlib.util.spec_from_file_location("product_orchestration_v55", MODULE)
    if spec is None or spec.loader is None:
        raise AssertionError("V55 renderer is unavailable")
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
        prefix="tetra-v1-023i-owner-gate-", dir=outside_cache
    ) as root:
        environment = os.environ.copy()
        environment["GOCACHE"] = str(
            ROOT / ".cache" / "go-build-v1-023i-v55-controller"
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


class ProductOrchestrationV55V1023IOwnerFixtureGateSuccessorTest(
    unittest.TestCase
):
    def test_v54_is_immutable_and_exposes_exact_gate_conflict(self):
        self.assertEqual(
            hashlib.sha256(V54_MANIFEST.read_bytes()).hexdigest(),
            V54_MANIFEST_SHA256,
        )
        task_io = json.loads(V54_TASK_IO.read_text(encoding="utf-8"))
        row = io_task(task_io)
        gate = next(item for item in row["paths"] if item["locator"] == GATE_PATH)
        self.assertEqual(gate["access"], "read")
        self.assertIsNone(gate["output_owner"])
        self.assertNotIn(TEST_PATH, row["declared_output_locators"])
        integration = next(
            item for item in row["commands"] if item["id"] == "V1-023I.integration.0"
        )
        self.assertEqual(
            integration["argv"],
            [
                "bash", GATE_PATH, "--report-dir", "${TETRA_REPORT}",
                "--fixture", FIXTURE_PATH,
            ],
        )

    def test_v55_assigns_exact_gate_and_negative_test(self):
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
        for locator, access in ((GATE_PATH, "read_write"), (TEST_PATH, "write")):
            self.assertEqual(paths[locator]["access"], access)
            self.assertEqual(paths[locator]["output_owner"], TASK_ID)
            self.assertEqual(edges[locator], "V1-023I.implementation_producer.0")
            self.assertEqual(catalog[locator]["content_contract_kind"], "BYTES")
            self.assertIn(locator, row["declared_output_locators"])
        self.assertIn(module.NEGATIVE_ROW, row["negative_tests"])
        detail = next(
            item for item in generation["task_graph"]["tasks"]
            if item["id"] == TASK_ID
        )["authored_task_detail"]
        self.assertIn("E:" + GATE_PATH, detail["files"])
        self.assertIn("N:" + TEST_PATH, detail["files"])
        self.assertIn(FIXTURE_PATH, detail["implement"][2])

    def test_v55_rejects_gate_proof_and_execution_contract_mutations(self):
        module = load_module()
        generation = module.load_generation(ROOT)
        mutations = (
            lambda value: next(
                item for item in io_task(value["task_io"])["paths"]
                if item["locator"] == GATE_PATH
            ).update({"output_owner": None}),
            lambda value: next(
                item for item in value["local_output_catalog"]["rows"]
                if item["task_id"] == TASK_ID and item["locator"] == TEST_PATH
            ).update({"availability_phase": "evidence"}),
            lambda value: next(
                item for item in value["proof_modules"]["proof_contracts"]
                if item["task_id"] == TASK_ID
            )["universal_case_families"][3]["selector_ids"].remove(GATE_PATH),
            lambda value: next(
                item for item in value["task_graph"]["tasks"]
                if item["id"] == TASK_ID
            )["authored_task_detail"]["implement"].__setitem__(
                2,
                next(
                    item for item in value["task_graph"]["tasks"]
                    if item["id"] == TASK_ID
                )["authored_task_detail"]["implement"][2].replace(
                    FIXTURE_PATH, "compiler/tests/fixtures/substitute.tetra"
                ),
            ),
        )
        for mutate in mutations:
            broken = copy.deepcopy(generation)
            mutate(broken)
            with self.assertRaises(module.ValidationFailure):
                module.validate_generation(ROOT, broken)

    def test_v55_controller_passes_exact_output_ownership_preflight(self):
        completed = execute_task(55)
        combined = completed.stdout + completed.stderr
        self.assertNotIn("lacks a task-owned writable path", combined)

    def test_v55_invalidates_exactly_v1_023i_descendants(self):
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
            "V1-012#implementation", "V1-023A#implementation",
            "V1-023B#implementation", "V1-041#implementation",
        ):
            self.assertNotIn(retained, expected)

    def test_v55_renderer_validator_and_pointer_are_current(self):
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
            (ROOT / "docs/contracts/release/v1-authority-manifest.v55.json")
            .read_text(encoding="utf-8")
        )
        self.assertTrue(manifest["active"])
        self.assertEqual(manifest["manifest_version"], 55)
        self.assertEqual(manifest["predecessor"]["path"], module.V54_POINTER)
        self.assertEqual(manifest["predecessor"]["sha256"], V54_MANIFEST_SHA256)


if __name__ == "__main__":
    unittest.main()
