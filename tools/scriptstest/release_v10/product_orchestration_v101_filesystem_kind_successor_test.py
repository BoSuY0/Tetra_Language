#!/usr/bin/env python3
"""Product Orchestration V101 filesystem-kind successor checks."""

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
MODULE = ROOT / "scripts/release/v1_0/product_orchestration_v101.py"
VALIDATOR = ROOT / "scripts/release/v1_0/validate-v1-roadmap-v101.py"
V100_MANIFEST = ROOT / "docs/contracts/release/v1-authority-manifest.v100.json"
V100_MANIFEST_SHA256 = (
    "4386ac3d38691e8efe145b71578322753c57392a9af8405315f51decfcf19e83"
)
_MODULE = None
_GENERATION = None


def load_module():
    global _MODULE
    if _MODULE is not None:
        return _MODULE
    spec = importlib.util.spec_from_file_location(
        "product_orchestration_v101_test", MODULE
    )
    if spec is None or spec.loader is None:
        raise AssertionError("V101 filesystem-kind renderer is absent")
    module = importlib.util.module_from_spec(spec)
    sys.modules[spec.name] = module
    spec.loader.exec_module(module)
    _MODULE = module
    return module


def load_generation():
    global _GENERATION
    if _GENERATION is None:
        _GENERATION = load_module().load_generation(ROOT)
    return _GENERATION


def io_row(container, task_id, locator):
    task = next(row for row in container["tasks"] if row["task_id"] == task_id)
    return task, next(row for row in task["paths"] if row["locator"] == locator)


def invalidation_union(module, generation):
    nodes, edges, order = module._PHASE_PROJECTION(generation["task_graph"])
    selected = set()
    for source in module.ROOT_PHASES:
        selected.update(module._descendants(nodes, edges, order, source))
    return [phase for phase in order if phase in selected]


class ProductOrchestrationV101FilesystemKindSuccessorTest(unittest.TestCase):
    def test_v100_is_immutable_and_has_the_exact_live_kind_defect(self):
        module = load_module()
        self.assertEqual(
            hashlib.sha256(V100_MANIFEST.read_bytes()).hexdigest(),
            V100_MANIFEST_SHA256,
        )
        predecessor = module.load_v100_generation(ROOT)
        module._validate_v100_filesystem_defect(ROOT, predecessor)
        self.assertEqual(len(module.REPAIR_ROWS), 22)
        self.assertEqual(len(module.AFFECTED_TASK_IDS), 19)
        self.assertEqual(len({row[1] for row in module.REPAIR_ROWS}), 13)
        self.assertEqual(
            hashlib.sha256(module._repair_payload()).hexdigest(),
            module.REPAIR_ROWS_SHA256,
        )

    def test_v101_repairs_only_the_exact_type_tuples(self):
        module = load_module()
        generation = load_generation()
        module.validate_generation(ROOT, generation)
        predecessor = module._replace(
            copy.deepcopy(module.load_v100_generation(ROOT))
        )
        for task_id, locator, old, new in module.REPAIR_ROWS:
            task, row = io_row(generation["task_io"], task_id, locator)
            _, prior = io_row(predecessor["task_io"], task_id, locator)
            self.assertEqual(module._kind_tuple(prior), old)
            self.assertEqual(module._kind_tuple(row), new)
            self.assertEqual(module._actual_kind_tuple(ROOT / locator), new)
            for field in row:
                if field not in {"kind", "scope", "digest_rule"}:
                    self.assertEqual(row[field], prior[field])
            negative = next(
                text
                for owner, text in module.NEGATIVE_ROWS
                if owner == task_id and locator in text
            )
            self.assertEqual(task["negative_tests"].count(negative), 1)

    def test_v101_rejects_repaired_tuple_drift(self):
        module = load_module()
        generation = load_generation()
        mutations = (
            ("V1-069A", "compiler/actorwire", "kind", "file"),
            ("V1-069A", "compiler/actorwire", "scope", "exact"),
            (
                "V1-069A",
                "compiler/actorwire",
                "digest_rule",
                "sha256-exact-bytes",
            ),
            ("V1-010", ".git", "kind", "directory"),
        )
        for task_id, locator, field, value in mutations:
            broken = copy.deepcopy(generation)
            _, row = io_row(broken["task_io"], task_id, locator)
            row[field] = value
            with self.assertRaises(module.ValidationFailure):
                module.validate_generation(ROOT, broken)

    def test_v101_invalidates_the_exact_multi_root_union(self):
        module = load_module()
        generation = load_generation()
        expected = invalidation_union(module, generation)
        successor = generation["invalidation"][
            "authority_successor_invalidation"
        ]
        self.assertEqual(successor["owner_task_id"], "V1-100")
        self.assertEqual(successor["source_phase_ids"], list(module.ROOT_PHASES))
        self.assertEqual(successor["next_ready_phase_id"], module.NEXT_READY_PHASE)
        self.assertEqual(successor["invalidated_phase_ids"], expected)
        self.assertEqual(successor["invalidated_phase_count"], 258)
        self.assertEqual(expected[0], "V1-002#implementation")
        for retained in (
            "V1-001#implementation",
            "V1-003#implementation",
            "V1-100#implementation",
            "V1-101#implementation",
        ):
            self.assertNotIn(retained, expected)

    def test_v101_renderer_validator_and_pointer_are_current(self):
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
                ROOT / "docs/contracts/release/v1-authority-manifest.v101.json"
            ).read_text(encoding="utf-8")
        )
        self.assertTrue(manifest["active"])
        self.assertEqual(manifest["manifest_version"], 101)
        self.assertEqual(manifest["predecessor"]["path"], module.V100_POINTER)
        self.assertEqual(
            manifest["predecessor"]["sha256"], V100_MANIFEST_SHA256
        )


if __name__ == "__main__":
    unittest.main()
