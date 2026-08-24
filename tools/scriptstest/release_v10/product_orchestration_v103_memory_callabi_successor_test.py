#!/usr/bin/env python3
"""Product Orchestration V103 Memory CallABI successor checks."""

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
MODULE = ROOT / "scripts/release/v1_0/product_orchestration_v103.py"
VALIDATOR = ROOT / "scripts/release/v1_0/validate-v1-roadmap-v103.py"
V102_MANIFEST = ROOT / "docs/contracts/release/v1-authority-manifest.v102.json"
V102_MANIFEST_SHA256 = (
    "9486fd65599a9f04f4873535f9e042894a91db852e18885595bb4ec08e710b9a"
)
_MODULE = None
_GENERATION = None
_OUTPUTS = None


def load_module():
    global _MODULE
    if _MODULE is not None:
        return _MODULE
    spec = importlib.util.spec_from_file_location(
        "product_orchestration_v103_test",
        MODULE,
    )
    if spec is None or spec.loader is None:
        raise AssertionError("V103 Memory CallABI renderer is absent")
    module = importlib.util.module_from_spec(spec)
    sys.modules[spec.name] = module
    spec.loader.exec_module(module)
    _MODULE = module
    return module


def build_generation():
    global _GENERATION
    if _GENERATION is None:
        _GENERATION = load_module()._build_generation(ROOT)
    return _GENERATION


def render_outputs():
    global _OUTPUTS
    if _OUTPUTS is None:
        _OUTPUTS = load_module()._render_outputs(ROOT)
    return _OUTPUTS


def git_paths(*arguments: str) -> set[str]:
    completed = subprocess.run(
        ["git", *arguments],
        cwd=ROOT,
        check=True,
        text=True,
        capture_output=True,
    )
    return {line for line in completed.stdout.splitlines() if line}


class ProductOrchestrationV103MemoryCallABISuccessorTest(unittest.TestCase):
    def test_v102_is_the_exact_immutable_predecessor(self):
        module = load_module()
        self.assertEqual(
            hashlib.sha256(V102_MANIFEST.read_bytes()).hexdigest(),
            V102_MANIFEST_SHA256,
        )
        module.validate_v102_snapshot(ROOT)

    def test_v103_binds_the_complete_changed_source_set(self):
        module = load_module()
        module._validate_source_inventory(ROOT)
        lineage = {
            module.V102_POINTER,
            "scripts/release/v1_0/product_orchestration_v102.py",
            "scripts/release/v1_0/validate-v1-roadmap-v102.py",
            (
                "tools/scriptstest/release_v10/"
                "product_orchestration_v102_canonical_json_successor_test.py"
            ),
        }
        expected = git_paths(
            "diff",
            "--name-only",
            module.PREDECESSOR_SOURCE_COMMIT,
            "--",
        )
        expected.update(git_paths("ls-files", "--others", "--exclude-standard"))
        expected.update(lineage)
        expected.difference_update(module.OUTPUT_ORDER)
        self.assertEqual(set(module.SOURCE_PATHS), expected)
        self.assertEqual(
            len(module.SOURCE_PATHS),
            len(set(module.SOURCE_PATHS)),
        )

    def test_v103_adds_only_the_version_and_invalidation_delta(self):
        module = load_module()
        generation = build_generation()
        module.validate_generation(ROOT, generation)
        expected = module._replace(
            copy.deepcopy(module.load_v102_generation(ROOT))
        )
        module._BASE._refresh_selector_identities(expected["proof_cases"])
        module._BASE._recompute_proof_closure(expected)
        for key in (
            "task_graph",
            "task_io",
            "capabilities",
            "evidence",
            "proof_modules",
            "proof_cases",
            "coverage",
            "local_output_catalog",
            "native_authority",
            "promotion_policy",
        ):
            self.assertEqual(generation[key], expected[key], key)

    def test_v103_invalidates_the_exact_v1_013_descendant_closure(self):
        module = load_module()
        generation = build_generation()
        nodes, edges, order = module._PHASE_PROJECTION(generation["task_graph"])
        expected = module._descendants(
            nodes,
            edges,
            order,
            module.SOURCE_PHASE,
        )
        successor = generation["invalidation"][
            "authority_successor_invalidation"
        ]
        self.assertEqual(successor["source_phase_ids"], [module.SOURCE_PHASE])
        self.assertEqual(successor["next_ready_phase_id"], module.NEXT_READY_PHASE)
        self.assertEqual(successor["invalidated_phase_ids"], expected)
        self.assertEqual(successor["invalidated_phase_count"], 250)
        self.assertEqual(expected[0], "V1-013#implementation")
        self.assertFalse(successor["prior_product_evidence_reusable"])

    def test_v103_renders_canonical_mixed_generation_closed_bytes(self):
        module = load_module()
        outputs = render_outputs()
        module._validate_output_bytes(ROOT, outputs)
        self.assertEqual(tuple(outputs), module.OUTPUT_ORDER)
        manifest = json.loads(outputs[module.ACTIVE_POINTER])
        self.assertEqual(manifest["manifest_version"], 103)
        self.assertEqual(manifest["predecessor"], {
            "path": module.V102_POINTER,
            "sha256": V102_MANIFEST_SHA256,
            "state": "IMMUTABLE_REPLAY_INPUT",
        })
        self.assertEqual(
            manifest["source_row_count"],
            len(module.SOURCE_PATHS),
        )
        for path, payload in outputs.items():
            if path == module.OUTPUT_ORDER[12]:
                self.assertTrue(payload.startswith(b"# Tetra v1"))
                continue
            self.assertEqual(
                payload,
                module._json_bytes(json.loads(payload), canonical=True),
            )

    def test_v103_renderer_validator_and_pointer_are_current(self):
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
        manifest = json.loads((ROOT / module.ACTIVE_POINTER).read_bytes())
        self.assertTrue(manifest["active"])
        self.assertEqual(manifest["manifest_version"], 103)
        self.assertEqual(manifest["predecessor"]["path"], module.V102_POINTER)
        self.assertEqual(
            manifest["predecessor"]["sha256"],
            V102_MANIFEST_SHA256,
        )


if __name__ == "__main__":
    unittest.main()
