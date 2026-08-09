#!/usr/bin/env python3
"""Product Orchestration V34 V1-031 compiler ownership checks."""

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
MODULE = ROOT / "scripts/release/v1_0/product_orchestration_v34.py"
VALIDATOR = ROOT / "scripts/release/v1_0/validate-v1-roadmap-v34.py"
V33_MANIFEST = ROOT / "docs/contracts/release/v1-authority-manifest.v33.json"
V33_MANIFEST_SHA256 = (
    "4ee0e831818b548bf39cf9e13b409300ad1f5cc320ba3c361c2b658dc94b5453"
)
COMPILER = "compiler"
FACADE = "compiler/compiler_facade.go"


def load_module():
    spec = importlib.util.spec_from_file_location("product_orchestration_v34", MODULE)
    if spec is None or spec.loader is None:
        raise AssertionError("V34 renderer is unavailable")
    module = importlib.util.module_from_spec(spec)
    sys.modules[spec.name] = module
    spec.loader.exec_module(module)
    return module


def task(container, task_id):
    return next(row for row in container["tasks"] if row["task_id"] == task_id)


def graph_task(container, task_id):
    return next(row for row in container["tasks"] if row["id"] == task_id)


def descendants(invalidation, source):
    adjacency = {}
    for edge in invalidation["phase_edges"]:
        adjacency.setdefault(edge["source"], []).append(edge["target"])
    seen = {source}
    stack = [source]
    while stack:
        node = stack.pop()
        for target in adjacency.get(node, []):
            if target not in seen:
                seen.add(target)
                stack.append(target)
    return [
        node for node in invalidation["phase_topological_order"] if node in seen
    ]


class ProductOrchestrationV34V1031CompilerOwnershipTest(unittest.TestCase):
    def test_v33_predecessor_bytes_are_immutable(self):
        self.assertEqual(
            hashlib.sha256(V33_MANIFEST.read_bytes()).hexdigest(),
            V33_MANIFEST_SHA256,
        )

    def test_v33_reproduces_missing_frontend_output_ownership(self):
        task_io = json.loads(
            (ROOT / "docs/contracts/release/v1-roadmap-task-io.v33.json").read_text()
        )
        graph = json.loads(
            (ROOT / "docs/contracts/release/v1-roadmap-task-graph.v33.json").read_text()
        )
        v1_031 = task(task_io, "V1-031")
        locators = {row["locator"] for row in v1_031["paths"]}
        self.assertNotIn(COMPILER, locators)
        self.assertNotIn(FACADE, locators)
        implement = "\n".join(
            graph_task(graph, "V1-031")["authored_task_detail"]["implement"]
        )
        self.assertIn("IntegerLiteralV1", implement)
        self.assertIn("formatter preserves the selected base", implement)
        self.assertIn("func FormatSource", (ROOT / FACADE).read_text())
        downstream = next(
            row for row in task(task_io, "V1-032")["paths"]
            if row["locator"] == COMPILER
        )
        self.assertIn("V1-031", downstream["producer_closure"])

    def test_v34_assigns_compiler_and_formatter_updates_to_v1_031(self):
        module = load_module()
        generation = module.load_generation(ROOT)
        module.validate_generation(ROOT, generation)
        v1_031 = task(generation["task_io"], "V1-031")
        paths = {row["locator"]: row for row in v1_031["paths"]}
        self.assertEqual(paths[COMPILER]["role"], "existing_modify")
        self.assertEqual(paths[COMPILER]["access"], "read_write")
        self.assertEqual(paths[COMPILER]["output_owner"], "V1-031")
        self.assertEqual(
            paths[COMPILER]["producer_closure"],
            ["authority-baseline", "V1-030", "V1-031"],
        )
        self.assertEqual(paths[FACADE]["role"], "existing_modify")
        self.assertEqual(paths[FACADE]["access"], "read_write")
        self.assertEqual(paths[FACADE]["output_owner"], "V1-031")
        self.assertEqual(
            paths[FACADE]["producer_closure"],
            ["authority-baseline", "V1-030", "V1-031"],
        )
        for locator in (COMPILER, FACADE):
            self.assertIn(locator, v1_031["declared_output_locators"])
            edge = next(
                row for row in v1_031["command_output_edges"]
                if row["locator"] == locator
            )
            self.assertEqual(
                edge["producer_command_id"],
                "V1-031.implementation_producer.0",
            )

    def test_v34_updates_downstream_facade_producer_closure(self):
        module = load_module()
        generation = module.load_generation(ROOT)
        module.validate_generation(ROOT, generation)
        for task_id in ("V1-032", "V1-034", "V1-063B", "V1-065"):
            row = next(
                item for item in task(generation["task_io"], task_id)["paths"]
                if item["locator"] == FACADE
            )
            self.assertIn("V1-031", row["producer_closure"])
            self.assertLess(
                row["producer_closure"].index("V1-031"),
                row["producer_closure"].index(task_id),
            )

    def test_v34_rejects_removed_output_or_stale_successor_closure(self):
        module = load_module()
        generation = module.load_generation(ROOT)
        broken = copy.deepcopy(generation)
        v1_031 = task(broken["task_io"], "V1-031")
        v1_031["declared_output_locators"].remove(FACADE)
        with self.assertRaises(module.ValidationFailure):
            module.validate_generation(ROOT, broken)

        broken = copy.deepcopy(generation)
        row = next(
            item for item in task(broken["task_io"], "V1-032")["paths"]
            if item["locator"] == FACADE
        )
        row["producer_closure"].remove("V1-031")
        with self.assertRaises(module.ValidationFailure):
            module.validate_generation(ROOT, broken)

    def test_v34_reopens_only_v1_031_descendants(self):
        module = load_module()
        generation = module.load_generation(ROOT)
        module.validate_generation(ROOT, generation)
        successor = generation["invalidation"]["authority_successor_invalidation"]
        self.assertEqual(successor["owner_task_id"], "V1-100")
        self.assertEqual(successor["source_phase_id"], "V1-031#implementation")
        self.assertEqual(successor["next_ready_phase_id"], "V1-031#implementation")
        self.assertEqual(
            successor["observed_failure_code"],
            "V1_031_FRONTEND_OUTPUT_CLOSURE_MISSING",
        )
        self.assertEqual(
            successor["invalidated_phase_ids"],
            descendants(generation["invalidation"], successor["source_phase_id"]),
        )
        for retained in (
            "V1-000#implementation",
            "V1-100#implementation",
            "V1-020#implementation",
            "V1-030#implementation",
        ):
            self.assertNotIn(retained, successor["invalidated_phase_ids"])

    def test_v34_validator_and_renderer_are_current(self):
        for command in (
            [sys.executable, str(MODULE), "--check"],
            [sys.executable, str(VALIDATOR), "--check"],
        ):
            completed = subprocess.run(
                command, cwd=ROOT, check=False, text=True, capture_output=True
            )
            self.assertEqual(completed.returncode, 0, completed.stdout + completed.stderr)

    def test_active_pointer_is_published_last(self):
        module = load_module()
        self.assertEqual(module.ACTIVE_POINTER, module.OUTPUT_ORDER[-1])
        manifest = json.loads((ROOT / module.ACTIVE_POINTER).read_text())
        self.assertEqual(manifest["manifest_version"], 34)
        self.assertEqual(manifest["generation"], "product-orchestration-v34")
        self.assertEqual(manifest["predecessor"]["path"], module.V33_POINTER)
        self.assertEqual(manifest["predecessor"]["sha256"], V33_MANIFEST_SHA256)


if __name__ == "__main__":
    unittest.main()
