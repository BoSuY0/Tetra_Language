#!/usr/bin/env python3
"""Product Orchestration V102 canonical JSON successor checks."""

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
MODULE = ROOT / "scripts/release/v1_0/product_orchestration_v102.py"
VALIDATOR = ROOT / "scripts/release/v1_0/validate-v1-roadmap-v102.py"
V101_MANIFEST = ROOT / "docs/contracts/release/v1-authority-manifest.v101.json"
V101_MANIFEST_SHA256 = (
    "a105ac9ee27918d48cf37a8f703eb2cccde69936d853789e79a2a718b481cd93"
)
_MODULE = None
_GENERATION = None
_OUTPUTS = None


def load_module():
    global _MODULE
    if _MODULE is not None:
        return _MODULE
    spec = importlib.util.spec_from_file_location(
        "product_orchestration_v102_test", MODULE
    )
    if spec is None or spec.loader is None:
        raise AssertionError("V102 canonical JSON renderer is absent")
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


class ProductOrchestrationV102CanonicalJSONSuccessorTest(unittest.TestCase):
    def test_v101_is_immutable_and_has_the_exact_json_defect(self):
        module = load_module()
        self.assertEqual(
            hashlib.sha256(V101_MANIFEST.read_bytes()).hexdigest(),
            V101_MANIFEST_SHA256,
        )
        module.load_v101_generation(ROOT)
        module._validate_v101_json_defect(ROOT)
        self.assertEqual(len(module.V101_NONCANONICAL_OUTPUTS), 13)
        self.assertEqual(len(module.V1_002_JSON_PATHS), 5)
        self.assertEqual(
            module._path_set_digest(module.V101_NONCANONICAL_OUTPUTS),
            module.V101_NONCANONICAL_OUTPUTS_SHA256,
        )
        self.assertEqual(
            module._path_set_digest(module.V1_002_JSON_PATHS),
            module.V1_002_JSON_PATHS_SHA256,
        )

    def test_v102_adds_only_the_exact_v1_002_contract_delta(self):
        module = load_module()
        generation = build_generation()
        module.validate_generation(ROOT, generation)
        predecessor = module._replace(
            copy.deepcopy(module.load_v101_generation(ROOT))
        )
        expected = copy.deepcopy(predecessor)
        module._repair_canonical_json_contract(expected)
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
        ):
            self.assertEqual(generation[key], expected[key], key)
        task = next(
            row
            for row in generation["task_io"]["tasks"]
            if row["task_id"] == module.TASK_ID
        )
        self.assertEqual(task["negative_tests"].count(module.NEGATIVE_ROW), 1)
        for relative in module.V1_002_JSON_PATHS:
            path = ROOT / relative
            self.assertEqual(path.read_bytes(), module._canonical_file_bytes(path))

    def test_v102_renders_every_json_member_as_strict_canonical_json(self):
        module = load_module()
        outputs = render_outputs()
        module._validate_output_bytes(ROOT, outputs)
        self.assertEqual(tuple(outputs), module.OUTPUT_ORDER)
        for path, payload in outputs.items():
            if path == module.OUTPUT_ORDER[12]:
                self.assertTrue(payload.startswith(b"# Tetra v1"))
                continue
            decoded = json.loads(payload)
            self.assertEqual(payload, module._json_bytes(decoded, canonical=True))

    def test_v102_invalidates_the_exact_v1_002_descendant_closure(self):
        module = load_module()
        generation = build_generation()
        nodes, edges, order = module._PHASE_PROJECTION(generation["task_graph"])
        expected = module._descendants(
            nodes, edges, order, module.SOURCE_PHASE
        )
        successor = generation["invalidation"][
            "authority_successor_invalidation"
        ]
        self.assertEqual(successor["source_phase_ids"], [module.SOURCE_PHASE])
        self.assertEqual(successor["next_ready_phase_id"], module.NEXT_READY_PHASE)
        self.assertEqual(successor["invalidated_phase_ids"], expected)
        self.assertEqual(successor["invalidated_phase_count"], 252)
        self.assertEqual(expected[0], "V1-002#implementation")

    def test_v102_renderer_validator_and_pointer_are_current(self):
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
                ROOT / "docs/contracts/release/v1-authority-manifest.v102.json"
            ).read_bytes()
        )
        self.assertTrue(manifest["active"])
        self.assertEqual(manifest["manifest_version"], 102)
        self.assertEqual(manifest["predecessor"]["path"], module.V101_POINTER)
        self.assertEqual(
            manifest["predecessor"]["sha256"], V101_MANIFEST_SHA256
        )


if __name__ == "__main__":
    unittest.main()
