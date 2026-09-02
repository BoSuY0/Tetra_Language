#!/usr/bin/env python3
"""Product Orchestration V111 release-gate command authority checks."""

from __future__ import annotations

import copy
import hashlib
import importlib.util
from pathlib import Path
import sys
import unittest


ROOT = Path(__file__).resolve().parents[3]
MODULE = ROOT / "scripts/release/v1_0/product_orchestration_v111.py"
V110_MANIFEST = ROOT / "docs/contracts/release/v1-authority-manifest.v110.json"
V110_MANIFEST_SHA256 = (
    "bdd9efb6a0adcd7cf3c96bc2958f5c6cd9229de06baac437effd363bd5c925b0"
)
_MODULE = None
_GENERATION = None


def load_module():
    global _MODULE
    if _MODULE is not None:
        return _MODULE
    spec = importlib.util.spec_from_file_location(
        "product_orchestration_v111", MODULE
    )
    if spec is None or spec.loader is None:
        raise AssertionError("V111 release-gate command renderer is absent")
    module = importlib.util.module_from_spec(spec)
    sys.modules[spec.name] = module
    spec.loader.exec_module(module)
    _MODULE = module
    return module


def load_generation():
    global _GENERATION
    if _GENERATION is None:
        _GENERATION = load_module()._build_generation(ROOT)
    return copy.deepcopy(_GENERATION)


def io_task(container):
    return next(row for row in container["tasks"] if row["task_id"] == "V1-050")


class ProductOrchestrationV111Test(unittest.TestCase):
    def test_predecessor_is_exact(self):
        module = load_module()
        self.assertEqual(
            hashlib.sha256(V110_MANIFEST.read_bytes()).hexdigest(),
            V110_MANIFEST_SHA256,
        )
        module.validate_v110_snapshot(ROOT)

    def test_integration_argv_matches_bound_script(self):
        module = load_module()
        generation = load_generation()
        module.validate_generation(ROOT, generation)
        task = io_task(generation["task_io"])
        command = next(
            row
            for row in task["commands"]
            if row["id"] == "V1-050.integration.0"
        )
        self.assertEqual(
            command["argv"],
            [
                "bash",
                module.RELEASE_GATE_PATH,
                "--report-dir",
                "${TETRA_REPORT}",
            ],
        )

    def test_unsupported_argument_fails_closed(self):
        module = load_module()
        generation = load_generation()
        task = io_task(generation["task_io"])
        command = next(
            row
            for row in task["commands"]
            if row["id"] == "V1-050.integration.0"
        )
        command["argv"].append("--no-promote")
        with self.assertRaises(module.ValidationFailure):
            module.validate_generation(ROOT, generation)

    def test_decision_projection_mutation_fails_closed(self):
        module = load_module()
        text = (ROOT / module.SUCCESSOR_PATH).read_text(encoding="utf-8")
        mutated = text.replace(
            "external_publication_authorized=false",
            "external_publication_authorized=true",
        )
        with self.assertRaises(module.ValidationFailure):
            module.validate_authority_successor(ROOT, mutated)


if __name__ == "__main__":
    unittest.main()
