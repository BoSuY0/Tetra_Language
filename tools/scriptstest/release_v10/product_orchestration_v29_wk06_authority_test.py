#!/usr/bin/env python3
"""Product Orchestration V29 WK-EXE-06 authority-repair checks."""

from __future__ import annotations

import hashlib
import importlib.util
import json
from pathlib import Path
import subprocess
import sys
import tempfile
import unittest


ROOT = Path(__file__).resolve().parents[3]
MODULE = ROOT / "scripts/release/v1_0/product_orchestration_v29.py"
VALIDATOR = ROOT / "scripts/release/v1_0/validate-v1-roadmap-v29.py"
V28_MANIFEST = ROOT / "docs/contracts/release/v1-authority-manifest.v28.json"
V28_MANIFEST_SHA256 = (
    "588177d82330f6e48a889a60ff7fb02235e349f274769214fca10e5173bb8c27"
)
LEGACY_BUNDLE = (
    ".workflow/tetra-v1-roadmap-ultra-rearchitecture/execution-kernel/"
    "bootstrap-trust-bundle.v1.json"
)
ACTIVE_BUNDLE = (
    ".workflow/tetra-v1-roadmap-ultra-rearchitecture/execution-kernel/"
    "bootstrap-trust-bundle.v2.json"
)
ACTIVE_INPUTS = (
    ".workflow/tetra-v1-roadmap-ultra-rearchitecture/execution-kernel/"
    "bootstrap-trust-inputs.v1.json"
)
ACTIVE_RECEIPT = (
    ".workflow/tetra-v1-roadmap-ultra-rearchitecture/execution-kernel/"
    "wk-exe-06-freeze-receipt.v2.json"
)


def load_module():
    spec = importlib.util.spec_from_file_location("product_orchestration_v29", MODULE)
    if spec is None or spec.loader is None:
        raise AssertionError("V29 renderer is unavailable")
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


class ProductOrchestrationV29WK06AuthorityTest(unittest.TestCase):
    def test_v28_predecessor_bytes_are_immutable(self):
        self.assertEqual(
            hashlib.sha256(V28_MANIFEST.read_bytes()).hexdigest(),
            V28_MANIFEST_SHA256,
        )

    def test_v28_reproduces_the_wk06_runner_contract_mismatch(self):
        task_io = json.loads(
            (ROOT / "docs/contracts/release/v1-roadmap-task-io.v28.json").read_text()
        )
        wk06 = next(row for row in task_io["bootstrap_tasks"] if row["task_id"] == "WK-EXE-06")
        paths = {row["locator"]: row for row in wk06["paths"]}
        self.assertEqual(paths[LEGACY_BUNDLE]["role"], "generated")
        self.assertNotIn(ACTIVE_BUNDLE, paths)
        self.assertNotIn(ACTIVE_INPUTS, paths)
        self.assertNotIn(ACTIVE_RECEIPT, paths)

    def test_v29_reopens_wk02_and_every_descendant(self):
        module = load_module()
        generation = module.load_generation(ROOT)
        module.validate_generation(ROOT, generation)
        successor = generation["invalidation"]["authority_successor_invalidation"]
        self.assertEqual(successor["owner_task_id"], "WK-EXE-02")
        self.assertEqual(successor["source_phase_id"], "WK-EXE-02#implementation")
        self.assertEqual(successor["next_ready_phase_id"], "WK-EXE-02#implementation")
        self.assertEqual(
            successor["observed_failure_code"],
            "BOOTSTRAP_TASK_IO_ROLE_MISMATCH",
        )
        self.assertFalse(successor["prior_bootstrap_trust_reusable"])
        self.assertFalse(successor["prior_product_evidence_reusable"])
        self.assertEqual(
            successor["invalidated_phase_ids"],
            descendants(generation["invalidation"], successor["source_phase_id"]),
        )
        self.assertNotIn("WK-EXE-01#implementation", successor["invalidated_phase_ids"])
        self.assertIn("WK-EXE-06#implementation", successor["invalidated_phase_ids"])
        self.assertIn("V1-004#implementation", successor["invalidated_phase_ids"])

    def test_v29_wk06_contract_matches_the_v4_runner(self):
        module = load_module()
        generation = module.load_generation(ROOT)
        wk06 = next(
            row for row in generation["task_io"]["bootstrap_tasks"]
            if row["task_id"] == "WK-EXE-06"
        )
        paths = {row["locator"]: row for row in wk06["paths"]}
        self.assertNotIn(LEGACY_BUNDLE, paths)
        self.assertEqual(paths[ACTIVE_BUNDLE]["role"], "capture_output")
        self.assertEqual(paths[ACTIVE_INPUTS]["role"], "capture_member")
        self.assertEqual(paths[ACTIVE_RECEIPT]["role"], "post_capture_activation_pointer")
        capture = next(row for row in wk06["commands"] if row["class"] == "capture_producer")
        self.assertEqual(capture["argv"][-1], ACTIVE_BUNDLE)
        self.assertIn(ACTIVE_INPUTS, wk06["declared_output_locators"])
        self.assertNotIn(
            ACTIVE_RECEIPT,
            {row["locator"] for row in wk06["command_output_edges"]},
        )
        graph_wk06 = next(
            row for row in generation["task_graph"]["bootstrap_tasks"]
            if row["id"] == "WK-EXE-06"
        )
        self.assertEqual(graph_wk06["authored_task_detail"]["artifact"], ACTIVE_BUNDLE)
        self.assertEqual(
            graph_wk06["proof_ownership"]["boundary_receipt"],
            "BootstrapTrustBundleV2+BootstrapFreezeReceiptV2",
        )

    def test_v29_runner_and_proof_sources_bind_active_authority(self):
        controller = (
            ROOT / "tools/internal/v1roadmapexec/controller/capture.go"
        ).read_text()
        capture = (ROOT / "tools/internal/v1roadmapexec/capture/main.go").read_text()
        freeze = (
            ROOT / "tools/internal/v1roadmapexec/freeze/coordinator.go"
        ).read_text()
        for text in (controller, capture, freeze):
            self.assertIn("v1-authority-manifest.v29.json", text)
        self.assertIn("v1-roadmap-task-io.v29.json", controller)
        self.assertIn("v1-roadmap-proof-modules.v29.json", capture)
        self.assertIn("v1-roadmap-proof-cases.v29.json", capture)

    def test_v29_validator_and_renderer_are_current(self):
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
        self.assertEqual(manifest["manifest_version"], 29)
        self.assertEqual(manifest["generation"], "product-orchestration-v29")
        self.assertEqual(manifest["predecessor"]["path"], module.V28_POINTER)
        self.assertEqual(manifest["predecessor"]["sha256"], V28_MANIFEST_SHA256)


if __name__ == "__main__":
    unittest.main()
