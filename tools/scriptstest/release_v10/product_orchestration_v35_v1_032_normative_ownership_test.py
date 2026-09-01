#!/usr/bin/env python3
"""Product Orchestration V35 V1-032 normative ownership checks."""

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
MODULE = ROOT / "scripts/release/v1_0/product_orchestration_v35.py"
VALIDATOR = ROOT / "scripts/release/v1_0/validate-v1-roadmap-v35.py"
V34_MANIFEST = ROOT / "docs/contracts/release/v1-authority-manifest.v34.json"
V34_MANIFEST_SHA256 = (
    "ee23849b5ce0ee1d49d02ca1ebd31183b61ad3628be5e750dad1e95d590a17f8"
)
FLOW_SPEC = "docs/spec/flow_syntax_v1.md"
V34_SOURCE_COMMIT = "fb29d3a2b84aabf2efe98d880d0963f6dd94b667"


def load_module():
    spec = importlib.util.spec_from_file_location("product_orchestration_v35", MODULE)
    if spec is None or spec.loader is None:
        raise AssertionError("V35 renderer is unavailable")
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


class ProductOrchestrationV35V1032NormativeOwnershipTest(unittest.TestCase):
    def test_v34_predecessor_bytes_are_immutable(self):
        self.assertEqual(
            hashlib.sha256(V34_MANIFEST.read_bytes()).hexdigest(),
            V34_MANIFEST_SHA256,
        )

    def test_v34_reproduces_unreachable_normative_done_claim(self):
        task_io = json.loads(
            (ROOT / "docs/contracts/release/v1-roadmap-task-io.v34.json").read_text()
        )
        graph = json.loads(
            (ROOT / "docs/contracts/release/v1-roadmap-task-graph.v34.json").read_text()
        )
        v1_032 = task(task_io, "V1-032")
        flow = next(row for row in v1_032["paths"] if row["locator"] == FLOW_SPEC)
        self.assertEqual(flow["role"], "existing_read")
        self.assertEqual(flow["access"], "read")
        self.assertIsNone(flow["output_owner"])
        self.assertNotIn(FLOW_SPEC, v1_032["declared_output_locators"])
        done = graph_task(graph, "V1-032")["authored_task_detail"]["done"]
        self.assertIn("normative specs contain no post-v1 deferral", done)
        baseline = subprocess.run(
            ["git", "show", f"{V34_SOURCE_COMMIT}:{FLOW_SPEC}"],
            cwd=ROOT,
            check=True,
            text=True,
            capture_output=True,
        )
        text = " ".join(baseline.stdout.split())
        self.assertIn("structured concurrency remains post-v1", text)
        self.assertIn(
            "distributed actors, and structured concurrency are planned for later",
            text,
        )

    def test_v35_assigns_the_normative_flow_output_to_v1_032(self):
        module = load_module()
        generation = module.load_generation(ROOT)
        module.validate_generation(ROOT, generation)
        v1_032 = task(generation["task_io"], "V1-032")
        flow = next(row for row in v1_032["paths"] if row["locator"] == FLOW_SPEC)
        self.assertEqual(flow["role"], "existing_modify")
        self.assertEqual(flow["access"], "read_write")
        self.assertEqual(flow["output_owner"], "V1-032")
        self.assertEqual(flow["producer_closure"], ["authority-baseline", "V1-032"])
        self.assertIn(FLOW_SPEC, v1_032["declared_output_locators"])
        edge = next(
            row for row in v1_032["command_output_edges"]
            if row["locator"] == FLOW_SPEC
        )
        self.assertEqual(
            edge["producer_command_id"],
            "V1-032.implementation_producer.0",
        )

    def test_v35_updates_every_downstream_flow_producer_closure(self):
        module = load_module()
        generation = module.load_generation(ROOT)
        module.validate_generation(ROOT, generation)
        for task_id in ("V1-067", "V1-068F", "V1-087", "V1-094"):
            row = next(
                item for item in task(generation["task_io"], task_id)["paths"]
                if item["locator"] == FLOW_SPEC
            )
            self.assertEqual(row["producer_closure"].count("V1-032"), 1)
            self.assertLess(
                row["producer_closure"].index("V1-032"),
                row["producer_closure"].index(task_id),
            )

    def test_v35_rejects_removed_output_or_stale_successor_closure(self):
        module = load_module()
        generation = module.load_generation(ROOT)
        broken = copy.deepcopy(generation)
        task(broken["task_io"], "V1-032")["declared_output_locators"].remove(
            FLOW_SPEC
        )
        with self.assertRaises(module.ValidationFailure):
            module.validate_generation(ROOT, broken)

        broken = copy.deepcopy(generation)
        row = next(
            item for item in task(broken["task_io"], "V1-067")["paths"]
            if item["locator"] == FLOW_SPEC
        )
        row["producer_closure"].remove("V1-032")
        with self.assertRaises(module.ValidationFailure):
            module.validate_generation(ROOT, broken)

    def test_v35_reopens_only_v1_032_descendants(self):
        module = load_module()
        generation = module.load_generation(ROOT)
        module.validate_generation(ROOT, generation)
        successor = generation["invalidation"]["authority_successor_invalidation"]
        self.assertEqual(successor["owner_task_id"], "V1-100")
        self.assertEqual(successor["source_phase_id"], "V1-032#implementation")
        self.assertEqual(successor["next_ready_phase_id"], "V1-032#implementation")
        self.assertEqual(
            successor["observed_failure_code"],
            "V1_032_NORMATIVE_SPEC_OUTPUT_OWNERSHIP_MISSING",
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
            "V1-031#implementation",
        ):
            self.assertNotIn(retained, successor["invalidated_phase_ids"])

    def test_normative_flow_spec_has_no_mandatory_structured_task_deferral(self):
        text = (ROOT / FLOW_SPEC).read_text()
        self.assertNotIn("structured concurrency remains post-v1", text)
        self.assertNotIn(
            "distributed actors, and structured concurrency are planned for later",
            text,
        )
        self.assertIn("actor_language_api_v1.md", text)

    def test_v35_validator_and_renderer_are_current(self):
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
        self.assertEqual(manifest["schema"], "tetra.v1.authority-manifest.v38")
        self.assertEqual(manifest["manifest_version"], 35)
        self.assertEqual(manifest["generation"], "product-orchestration-v35")
        self.assertEqual(manifest["predecessor"]["path"], module.V34_POINTER)
        self.assertEqual(manifest["predecessor"]["sha256"], V34_MANIFEST_SHA256)


if __name__ == "__main__":
    unittest.main()
