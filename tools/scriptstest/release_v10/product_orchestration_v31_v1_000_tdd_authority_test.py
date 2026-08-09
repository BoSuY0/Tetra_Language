#!/usr/bin/env python3
"""Product Orchestration V31 V1-000 TDD-command authority checks."""

from __future__ import annotations

import hashlib
import importlib.util
import json
import os
from pathlib import Path
import subprocess
import sys
import unittest


ROOT = Path(__file__).resolve().parents[3]
MODULE = ROOT / "scripts/release/v1_0/product_orchestration_v31.py"
VALIDATOR = ROOT / "scripts/release/v1_0/validate-v1-roadmap-v31.py"
V30_MANIFEST = ROOT / "docs/contracts/release/v1-authority-manifest.v30.json"
V30_MANIFEST_SHA256 = (
    "7b6a8b492cece2a755f59323df4dc9045d7450529a150bca3d15121da05c4de4"
)
BROKEN_ARGV = [
    "go",
    "test",
    "-buildvcs=false",
    "./tools/cmd/verify-native-bootstrap-acquire/main.go",
    "-count=1",
]
FIXED_ARGV = [
    "go",
    "test",
    "-buildvcs=false",
    "./tools/cmd/verify-native-bootstrap-acquire",
    "-count=1",
]


def load_module():
    spec = importlib.util.spec_from_file_location("product_orchestration_v31", MODULE)
    if spec is None or spec.loader is None:
        raise AssertionError("V31 renderer is unavailable")
    module = importlib.util.module_from_spec(spec)
    sys.modules[spec.name] = module
    spec.loader.exec_module(module)
    return module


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


def command_environment():
    environment = os.environ.copy()
    cache_root = Path(
        environment.get("XDG_CACHE_HOME", Path.home() / ".cache")
    ) / "tetra-language/go-build-v1-000-v31-authority-test"
    cache_root.mkdir(parents=True, exist_ok=True)
    environment["GOCACHE"] = str(cache_root)
    return environment


class ProductOrchestrationV31V1000TddAuthorityTest(unittest.TestCase):
    def test_v30_predecessor_bytes_are_immutable(self):
        self.assertEqual(
            hashlib.sha256(V30_MANIFEST.read_bytes()).hexdigest(),
            V30_MANIFEST_SHA256,
        )

    def test_v30_reproduces_named_file_test_discovery_gap(self):
        task_io = json.loads(
            (ROOT / "docs/contracts/release/v1-roadmap-task-io.v30.json").read_text()
        )
        task = next(row for row in task_io["tasks"] if row["task_id"] == "V1-000")
        command = next(row for row in task["commands"] if row["id"] == "V1-000.tdd.0")
        self.assertEqual(command["argv"], BROKEN_ARGV)
        completed = subprocess.run(
            command["argv"],
            cwd=ROOT,
            check=False,
            text=True,
            capture_output=True,
            env=command_environment(),
        )
        self.assertEqual(completed.returncode, 0, completed.stdout + completed.stderr)
        self.assertIn("[no test files]", completed.stdout + completed.stderr)

    def test_v31_uses_package_abi_and_executes_the_exact_tests(self):
        module = load_module()
        generation = module.load_generation(ROOT)
        module.validate_generation(ROOT, generation)
        task = next(
            row for row in generation["task_io"]["tasks"]
            if row["task_id"] == "V1-000"
        )
        command = next(row for row in task["commands"] if row["id"] == "V1-000.tdd.0")
        self.assertEqual(command["argv"], FIXED_ARGV)
        completed = subprocess.run(
            command["argv"],
            cwd=ROOT,
            check=False,
            text=True,
            capture_output=True,
            env=command_environment(),
        )
        output = completed.stdout + completed.stderr
        self.assertEqual(completed.returncode, 0, output)
        self.assertNotIn("[no test files]", output)
        listed = subprocess.run(
            [*command["argv"][:-1], "-list", "Test.*"],
            cwd=ROOT,
            check=False,
            text=True,
            capture_output=True,
            env=command_environment(),
        )
        self.assertEqual(listed.returncode, 0, listed.stdout + listed.stderr)
        self.assertIn("TestParseOptionsRequiresExactProfile", listed.stdout)
        self.assertIn("TestTopologicalRejectsCycle", listed.stdout)

    def test_v31_reopens_v1_000_and_only_its_descendant_closure(self):
        module = load_module()
        generation = module.load_generation(ROOT)
        module.validate_generation(ROOT, generation)
        successor = generation["invalidation"]["authority_successor_invalidation"]
        self.assertEqual(successor["owner_task_id"], "V1-000")
        self.assertEqual(successor["source_phase_id"], "V1-000#implementation")
        self.assertEqual(successor["next_ready_phase_id"], "V1-000#implementation")
        self.assertEqual(
            successor["observed_failure_code"],
            "GO_TEST_NAMED_FILE_NO_TESTS",
        )
        self.assertTrue(successor["prior_bootstrap_trust_reusable"])
        self.assertFalse(successor["prior_product_evidence_reusable"])
        self.assertEqual(
            successor["invalidated_phase_ids"],
            descendants(generation["invalidation"], successor["source_phase_id"]),
        )
        for retained in (
            "V1-000A#implementation",
            "V1-000H#implementation",
            "V1-000B#implementation",
        ):
            self.assertNotIn(retained, successor["invalidated_phase_ids"])
        self.assertIn("V1-000#implementation", successor["invalidated_phase_ids"])
        self.assertIn("V1-004#implementation", successor["invalidated_phase_ids"])

    def test_v31_validator_and_renderer_are_current(self):
        for command in (
            [sys.executable, str(MODULE), "--check"],
            [sys.executable, str(VALIDATOR), "--check"],
        ):
            completed = subprocess.run(
                command, cwd=ROOT, check=False, text=True, capture_output=True
            )
            self.assertEqual(completed.returncode, 0, completed.stdout + completed.stderr)

    def test_active_pointer_is_complete_and_published_last(self):
        module = load_module()
        self.assertEqual(module.ACTIVE_POINTER, module.OUTPUT_ORDER[-1])
        manifest = json.loads((ROOT / module.ACTIVE_POINTER).read_text())
        self.assertEqual(manifest["manifest_version"], 31)
        self.assertEqual(manifest["generation"], "product-orchestration-v31")
        self.assertEqual(manifest["predecessor"]["path"], module.V30_POINTER)
        self.assertEqual(manifest["predecessor"]["sha256"], V30_MANIFEST_SHA256)


if __name__ == "__main__":
    unittest.main()
