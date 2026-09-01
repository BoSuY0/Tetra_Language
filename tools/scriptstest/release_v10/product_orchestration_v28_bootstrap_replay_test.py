#!/usr/bin/env python3
"""Product Orchestration V28 stale-bootstrap replay checks."""

from __future__ import annotations

import hashlib
import importlib.util
import json
from pathlib import Path
import subprocess
import sys
import unittest


ROOT = Path(__file__).resolve().parents[3]
MODULE = ROOT / "scripts/release/v1_0/product_orchestration_v28.py"
VALIDATOR = ROOT / "scripts/release/v1_0/validate-v1-roadmap-v28.py"
V27_MANIFEST = ROOT / "docs/contracts/release/v1-authority-manifest.v27.json"
V27_MANIFEST_SHA256 = (
    "0e370f6e8d032194b17e8cc4375e78d510b95bc50df1d3fd1d2643c57e520c66"
)
STALE_WK01_SOURCE_COMMIT = "4611e6928e7a23a894d105b24ac9acc520bc51eb"
WK01_OUTPUTS = (
    "tools/internal/v1roadmapexec/canonical",
    "tools/internal/v1roadmapexec/model",
)


def load_module():
    spec = importlib.util.spec_from_file_location("product_orchestration_v28", MODULE)
    if spec is None or spec.loader is None:
        raise AssertionError("V28 renderer is unavailable")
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
    return [node for node in invalidation["phase_topological_order"] if node in seen]


class ProductOrchestrationV28BootstrapReplayTest(unittest.TestCase):
    def test_v27_predecessor_bytes_are_immutable(self):
        self.assertEqual(
            hashlib.sha256(V27_MANIFEST.read_bytes()).hexdigest(),
            V27_MANIFEST_SHA256,
        )

    def test_v27_reproduces_omitted_wk_exe_01_invalidation(self):
        invalidation = json.loads(
            (ROOT / "docs/contracts/release/v1-roadmap-invalidation-dag.v27.json").read_text()
        )
        successor = invalidation["authority_successor_invalidation"]
        self.assertEqual(successor["source_phase_id"], "WK-EXE-02#implementation")
        self.assertNotIn("WK-EXE-01#implementation", successor["invalidated_phase_ids"])
        completed = subprocess.run(
            ["/usr/bin/git", "diff", "--quiet", STALE_WK01_SOURCE_COMMIT, "--", *WK01_OUTPUTS],
            cwd=ROOT,
            check=False,
        )
        self.assertEqual(completed.returncode, 1)

    def test_v28_reopens_wk_exe_01_and_every_descendant(self):
        module = load_module()
        generation = module.load_generation(ROOT)
        module.validate_generation(ROOT, generation)
        successor = generation["invalidation"]["authority_successor_invalidation"]
        self.assertEqual(successor["owner_task_id"], "WK-EXE-01")
        self.assertEqual(successor["source_phase_id"], "WK-EXE-01#implementation")
        self.assertEqual(successor["next_ready_phase_id"], "WK-EXE-01#implementation")
        self.assertEqual(successor["observed_failure_code"], "TASK_INPUT_DIGEST_MISMATCH")
        self.assertEqual(successor["mismatched_output_locators"], list(WK01_OUTPUTS))
        self.assertFalse(successor["prior_bootstrap_trust_reusable"])
        self.assertFalse(successor["prior_product_evidence_reusable"])
        self.assertEqual(
            successor["invalidated_phase_ids"],
            descendants(generation["invalidation"], successor["source_phase_id"]),
        )
        self.assertIn("WK-EXE-02#implementation", successor["invalidated_phase_ids"])
        self.assertIn("V1-004#implementation", successor["invalidated_phase_ids"])

    def test_v28_rebinds_product_commands_to_active_manifest(self):
        module = load_module()
        generation = module.load_generation(ROOT)
        for task in generation["task_io"]["tasks"]:
            command = next(row for row in task["commands"] if row["class"] == "mutation_runner")
            self.assertIn(module.ACTIVE_POINTER, command["argv"])
            self.assertNotIn(module._V27.ACTIVE_POINTER, command["argv"])

    def test_v28_validator_and_renderer_are_current(self):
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
        self.assertEqual(manifest["manifest_version"], 28)
        self.assertEqual(manifest["generation"], "product-orchestration-v28")
        self.assertEqual(manifest["predecessor"]["path"], module.V27_POINTER)
        self.assertEqual(manifest["predecessor"]["sha256"], V27_MANIFEST_SHA256)


if __name__ == "__main__":
    unittest.main()
