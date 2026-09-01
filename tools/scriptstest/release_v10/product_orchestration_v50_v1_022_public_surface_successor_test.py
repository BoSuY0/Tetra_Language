#!/usr/bin/env python3
"""Product Orchestration V50 V1-022 public-surface successor checks."""

from __future__ import annotations

import copy
import hashlib
import importlib.util
import json
from pathlib import Path
import subprocess
import sys
import unittest


ROOT = Path(__file__).resolve().parents[3]
MODULE = ROOT / "scripts/release/v1_0/product_orchestration_v50.py"
VALIDATOR = ROOT / "scripts/release/v1_0/validate-v1-roadmap-v50.py"
V49_GRAPH = ROOT / "docs/contracts/release/v1-roadmap-task-graph.v49.json"
V49_TASK_IO = ROOT / "docs/contracts/release/v1-roadmap-task-io.v49.json"
V49_MANIFEST = ROOT / "docs/contracts/release/v1-authority-manifest.v49.json"
V49_MANIFEST_SHA256 = (
    "d1b2c1c974037830cd15ff4d29dc308d326cff55e81bbd36adb6a70a8d6bda26"
)
SOURCE_PHASE = "V1-022#implementation"
V1_022_OUTPUTS = (
    "__rt/actors_i386.tetra",
    "__rt/actors_poc_sysv.tetra",
    "__rt/actors_poc_win64.tetra",
    "__rt/actors_sysv.tetra",
    "__rt/actors_win64.tetra",
    "docs/user/platform/standard_library_guide.md",
    "docs/user/standard_library_guide.md",
    "lib/core/io/io.tetra",
    "tools/cmd/verify-docs/main_test.go",
    "tools/internal/verifydocs/memory_contract_docs.go",
)
EXAMPLES_PATH = "examples"


def load_module():
    spec = importlib.util.spec_from_file_location("product_orchestration_v50", MODULE)
    if spec is None or spec.loader is None:
        raise AssertionError("V50 renderer is unavailable")
    module = importlib.util.module_from_spec(spec)
    sys.modules[spec.name] = module
    spec.loader.exec_module(module)
    return module


def graph_task(container, task_id):
    return next(row for row in container["tasks"] if row["id"] == task_id)


def io_task(container, task_id):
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


class ProductOrchestrationV50V1022PublicSurfaceSuccessorTest(unittest.TestCase):
    def test_v49_is_immutable_and_reproduces_the_ownership_gap(self):
        self.assertEqual(
            hashlib.sha256(V49_MANIFEST.read_bytes()).hexdigest(),
            V49_MANIFEST_SHA256,
        )
        graph = json.loads(V49_GRAPH.read_text(encoding="utf-8"))
        task_io = json.loads(V49_TASK_IO.read_text(encoding="utf-8"))
        v1_022_graph = graph_task(graph, "V1-022")
        v1_022_io = io_task(task_io, "V1-022")
        writable = {
            row["locator"] for row in v1_022_io["paths"]
            if row["access"] in {"write", "read_write"}
        }
        self.assertIn(
            "docs/examples expose only the frozen API",
            v1_022_graph["authored_task_detail"]["done"],
        )
        self.assertEqual(sorted(set(V1_022_OUTPUTS) & writable), [])
        v1_023i_io = io_task(task_io, "V1-023I")
        self.assertNotIn(EXAMPLES_PATH, {
            row["locator"] for row in v1_023i_io["paths"]
        })
        validator = (
            ROOT / "tools/internal/verifydocs/memory_contract_docs.go"
        ).read_text(encoding="utf-8")
        self.assertIn("`core.alloc_bytes(size: i32) -> ptr`", validator)

    def test_v50_assigns_exact_current_surface_outputs_to_v1_022(self):
        module = load_module()
        generation = module.load_generation(ROOT)
        module.validate_generation(ROOT, generation)
        row = io_task(generation["task_io"], "V1-022")
        paths = {item["locator"]: item for item in row["paths"]}
        edges = {
            item["locator"]: item["producer_command_id"]
            for item in row["command_output_edges"]
        }
        catalog = {
            item["locator"]: item
            for item in generation["local_output_catalog"]["rows"]
            if item["task_id"] == "V1-022"
        }
        for locator in V1_022_OUTPUTS:
            self.assertEqual(paths[locator]["access"], "read_write")
            self.assertEqual(paths[locator]["output_owner"], "V1-022")
            self.assertEqual(paths[locator]["availability_phase"], "implementation")
            self.assertEqual(paths[locator]["consumption_phase"], "implementation")
            self.assertEqual(
                edges[locator], "V1-022.implementation_producer.0"
            )
            self.assertEqual(catalog[locator]["availability_phase"], "implementation")
            self.assertIn(locator, row["declared_output_locators"])

    def test_v50_binds_runnable_example_migration_to_v1_023i(self):
        module = load_module()
        generation = module.load_generation(ROOT)
        row = io_task(generation["task_io"], "V1-023I")
        paths = {item["locator"]: item for item in row["paths"]}
        example = paths[EXAMPLES_PATH]
        self.assertEqual(example["kind"], "directory")
        self.assertEqual(example["scope"], "recursive")
        self.assertEqual(example["access"], "read_write")
        self.assertEqual(example["output_owner"], "V1-023I")
        self.assertEqual(example["producer_closure"], [
            "authority-baseline", "V1-023I",
        ])
        self.assertIn(EXAMPLES_PATH, row["declared_output_locators"])
        self.assertIn(
            {
                "locator": EXAMPLES_PATH,
                "producer_command_id": "V1-023I.implementation_producer.0",
                "transform_index": 0,
                "publication_boundary": "PRIVATE_STAGE_BEFORE_INTEGRATION",
            },
            row["command_output_edges"],
        )
        done = graph_task(
            generation["task_graph"], "V1-023I"
        )["authored_task_detail"]["done"]
        self.assertIn("runnable repository examples expose only the frozen API", done)
        v1_094 = io_task(generation["task_io"], "V1-094")
        v1_094_examples = next(
            item for item in v1_094["paths"] if item["locator"] == EXAMPLES_PATH
        )
        self.assertEqual(v1_094_examples["producer_closure"], [
            "authority-baseline", "V1-023I", "V1-080",
        ])

    def test_v50_v1_022_contract_is_precise_about_current_and_deferred_surfaces(self):
        module = load_module()
        generation = module.load_generation(ROOT)
        detail = graph_task(
            generation["task_graph"], "V1-022"
        )["authored_task_detail"]
        self.assertNotIn("docs/examples expose only", detail["done"])
        self.assertIn("current user guides and core doctests expose only", detail["done"])
        self.assertIn("runnable repository examples remain closed until V1-023I", detail["done"])
        self.assertIn(
            "Reject a V1-022 proof that claims current docs or runtime mirrors "
            "without owning their exact mutable paths.",
            io_task(generation["task_io"], "V1-022")["negative_tests"],
        )

    def test_v50_rejects_owner_example_and_successor_drift(self):
        module = load_module()
        generation = module.load_generation(ROOT)
        for mutate in (
            lambda value: next(
                item for item in io_task(value["task_io"], "V1-022")["paths"]
                if item["locator"] == V1_022_OUTPUTS[0]
            ).update({"access": "read"}),
            lambda value: next(
                item for item in io_task(value["task_io"], "V1-023I")["paths"]
                if item["locator"] == EXAMPLES_PATH
            ).update({"output_owner": None}),
            lambda value: graph_task(
                value["task_graph"], "V1-023I"
            )["authored_task_detail"].update({"done": "runtime only"}),
        ):
            broken = copy.deepcopy(generation)
            mutate(broken)
            with self.assertRaises(module.ValidationFailure):
                module.validate_generation(ROOT, broken)

    def test_v50_invalidates_exactly_v1_022_descendants(self):
        module = load_module()
        generation = module.load_generation(ROOT)
        successor = generation["invalidation"]["authority_successor_invalidation"]
        expected = descendants(generation["invalidation"], SOURCE_PHASE)
        self.assertEqual(successor["owner_task_id"], "V1-100")
        self.assertEqual(successor["source_phase_id"], SOURCE_PHASE)
        self.assertEqual(successor["next_ready_phase_id"], SOURCE_PHASE)
        self.assertEqual(successor["invalidated_phase_ids"], expected)
        self.assertEqual(successor["invalidated_phase_count"], 218)
        self.assertEqual(len(expected), 218)
        for retained in (
            "V1-032R#implementation", "V1-041P#implementation",
            "V1-041T#implementation", "V1-041V#implementation",
            "V1-041S#implementation", "V1-061#implementation",
            "V1-076A#implementation",
        ):
            self.assertNotIn(retained, expected)

    def test_v50_renderer_validator_and_active_pointer_are_current(self):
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
        self.assertEqual(manifest["schema"], "tetra.v1.authority-manifest.v50")
        self.assertEqual(manifest["manifest_version"], 50)
        self.assertEqual(manifest["generation"], "product-orchestration-v50")
        self.assertEqual(manifest["predecessor"]["path"], module.V49_POINTER)
        self.assertEqual(manifest["predecessor"]["sha256"], V49_MANIFEST_SHA256)


if __name__ == "__main__":
    unittest.main()
