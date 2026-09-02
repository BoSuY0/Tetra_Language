#!/usr/bin/env python3
"""Product Orchestration V112 native-prefix readiness authority checks."""

from __future__ import annotations

import copy
import hashlib
import importlib.util
from pathlib import Path
import sys
import unittest


ROOT = Path(__file__).resolve().parents[3]
MODULE = ROOT / "scripts/release/v1_0/product_orchestration_v112.py"
V111_MANIFEST = ROOT / "docs/contracts/release/v1-authority-manifest.v111.json"
V111_MANIFEST_SHA256 = (
    "f454228f0e870ed3d38b95ebadff0d8802daa691768b5f0f8929916d293e9782"
)
_MODULE = None
_GENERATION = None


def load_module():
    global _MODULE
    if _MODULE is not None:
        return _MODULE
    spec = importlib.util.spec_from_file_location(
        "product_orchestration_v112", MODULE
    )
    if spec is None or spec.loader is None:
        raise AssertionError("V112 native-prefix readiness renderer is absent")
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


def graph_task(container, task_id):
    return next(row for row in container["tasks"] if row["id"] == task_id)


class ProductOrchestrationV112Test(unittest.TestCase):
    def test_predecessor_is_exact(self):
        module = load_module()
        self.assertEqual(
            hashlib.sha256(V111_MANIFEST.read_bytes()).hexdigest(),
            V111_MANIFEST_SHA256,
        )
        module.validate_v111_snapshot(ROOT)

    def test_readiness_root_is_v1_000a_implementation(self):
        module = load_module()
        generation = load_generation()
        report = module.readiness_report(ROOT, generation)
        self.assertEqual(report["next_ready_phase"], "V1-000A#implementation")
        self.assertEqual(
            report["repository_local_phase_ids"], ["V1-000A#implementation"]
        )

    def test_v1_000a_implementation_has_no_preconditions(self):
        generation = load_generation()
        task = graph_task(generation["task_graph"], "V1-000A")
        self.assertEqual(task["implementation_predecessors"], [])
        self.assertEqual(task["implementation_external_requirements"], [])

    def test_invalidation_reaches_v1_050(self):
        generation = load_generation()
        invalidated = generation["invalidation"][
            "authority_successor_invalidation"
        ]["invalidated_phase_ids"]
        self.assertIn("V1-000A#implementation", invalidated)
        self.assertIn("V1-050#implementation", invalidated)
        self.assertIn("V1-050#evidence", invalidated)

    def test_transition_root_mutation_fails_closed(self):
        module = load_module()
        generation = load_generation()
        generation["transition_policy"]["authority_repair_ready_phase_id"] = (
            "V1-050#implementation"
        )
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
