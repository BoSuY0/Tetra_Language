#!/usr/bin/env python3
"""Product Orchestration V116 remote and relation authority checks."""

from __future__ import annotations

import copy
import hashlib
import importlib.util
import json
from pathlib import Path
import sys
import unittest


ROOT = Path(__file__).resolve().parents[3]
MODULE = ROOT / "scripts/release/v1_0/product_orchestration_v116.py"
V115_MANIFEST = ROOT / "docs/contracts/release/v1-authority-manifest.v115.json"
V115_MANIFEST_SHA256 = (
    "9ca0be5cdf62b6df4f563f6ed2fd49a3f81a9f915fea217a73cca3aebe463ca4"
)
_MODULE = None
_GENERATION = None


def load_module():
    global _MODULE
    if _MODULE is not None:
        return _MODULE
    spec = importlib.util.spec_from_file_location(
        "product_orchestration_v116",
        MODULE,
    )
    if spec is None or spec.loader is None:
        raise AssertionError("V116 remote and relation authority renderer is absent")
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


def io_task(generation, task_id):
    return next(
        row
        for row in generation["task_io"]["tasks"]
        if row["task_id"] == task_id
    )


def graph_task(generation, task_id):
    return next(
        row for row in generation["task_graph"]["tasks"] if row["id"] == task_id
    )


class ProductOrchestrationV116Test(unittest.TestCase):
    def test_predecessor_is_exact(self):
        module = load_module()
        self.assertEqual(
            hashlib.sha256(V115_MANIFEST.read_bytes()).hexdigest(),
            V115_MANIFEST_SHA256,
        )
        module.validate_v115_snapshot(ROOT)

    def test_source_inventory_and_repair_rows_are_exact(self):
        module = load_module()
        module.validate_authority_successor(ROOT)
        self.assertEqual(module._path_set_digest(), module.SOURCE_PATH_SET_SHA256)
        self.assertEqual(module._repair_rows_digest(), module.REPAIR_ROWS_SHA256)
        self.assertEqual(len(module.REPAIR_ROWS), 10)
        for path in module.SOURCE_PATHS:
            self.assertTrue((ROOT / path).is_file(), path)

    def test_relation_control_claim_precedes_mutable_record_reads(self):
        module = load_module()
        module._validate_source_semantics(ROOT)
        text = (
            ROOT / "compiler/internal/actorsrt/relations_v1.go"
        ).read_text(encoding="utf-8")
        function = text.split(
            "func (runtimeState *RelationRuntimeV1) terminalizeMonitorV1(", 1
        )[1].split(
            "func (runtimeState *RelationRuntimeV1) terminalizeDetachedNodeWatchV1(",
            1,
        )[0]
        self.assertLess(
            function.index("record.Control.CompareAndSwap(active, claimed)"),
            function.index("record.OwnerRef.RouteIndex"),
        )

    def test_v1_073a_uses_current_foundation_authority(self):
        module = load_module()
        generation = load_generation()
        task = io_task(generation, "V1-073A")
        commands = {row["id"]: row["argv"] for row in task["commands"]}
        self.assertEqual(commands["V1-073A.tdd.0"], module.V1_073A_TDD_0)
        self.assertEqual(commands["V1-073A.tdd.1"], module.V1_073A_TDD_1)
        detail = graph_task(generation, "V1-073A")["authored_task_detail"]
        self.assertEqual(detail["focused"], module.V1_073A_FOCUSED)
        self.assertIn("E:" + module.FOUNDATION_TEST_PATH, detail["files"])

    def test_v1_073e_uses_current_go_closure_authority(self):
        module = load_module()
        generation = load_generation()
        task = io_task(generation, "V1-073E")
        commands = {row["id"]: row["argv"] for row in task["commands"]}
        self.assertEqual(commands["V1-073E.tdd.0"], module.V1_073E_TDD_0)
        self.assertEqual(commands["V1-073E.tdd.1"], module.V1_073E_TDD_1)
        integration = commands["V1-073E.integration.0"]
        self.assertEqual(integration, module.V1_073E_INTEGRATION_0)
        self.assertIn("--go-only", integration)
        self.assertNotIn("--manifest", integration)
        detail = graph_task(generation, "V1-073E")["authored_task_detail"]
        self.assertEqual(detail["focused"], module.V1_073E_FOCUSED)

    def test_invalidation_starts_at_all_remote_relation_roots(self):
        module = load_module()
        generation = load_generation()
        invalidation = generation["invalidation"][
            "authority_successor_invalidation"
        ]
        self.assertEqual(invalidation["source_phase_id"], module.SOURCE_PHASE_ID)
        self.assertEqual(
            invalidation["source_phase_ids"],
            list(module.SOURCE_PHASE_IDS),
        )
        for phase_id in module.SOURCE_PHASE_IDS:
            self.assertIn(phase_id, invalidation["invalidated_phase_ids"])
        self.assertEqual(
            generation["transition_policy"]["authority_repair_ready_phase_id"],
            module.NEXT_READY_PHASE,
        )

    def test_command_and_file_scope_mutations_fail_closed(self):
        module = load_module()
        command_mutation = load_generation()
        command = next(
            row
            for row in io_task(command_mutation, "V1-073A")["commands"]
            if row["id"] == "V1-073A.tdd.0"
        )
        command["argv"] = module.V1_073A_OLD_TDD_0

        file_mutation = load_generation()
        detail = graph_task(file_mutation, "V1-073A")["authored_task_detail"]
        detail["files"].remove("E:" + module.FOUNDATION_TEST_PATH)

        integration_mutation = load_generation()
        command = next(
            row
            for row in io_task(integration_mutation, "V1-073E")["commands"]
            if row["id"] == "V1-073E.integration.0"
        )
        command["argv"] = module.V1_073E_OLD_INTEGRATION_0

        for generation in (
            command_mutation,
            file_mutation,
            integration_mutation,
        ):
            with self.subTest():
                with self.assertRaises(module.ValidationFailure):
                    module.validate_generation(ROOT, generation)

    def test_rendered_manifest_is_v116_and_predecessor_bound(self):
        module = load_module()
        outputs = module._render_outputs(ROOT)
        self.assertEqual(tuple(outputs), module.OUTPUT_ORDER)
        manifest = json.loads(outputs[module.ACTIVE_POINTER])
        self.assertEqual(manifest["manifest_version"], 116)
        self.assertEqual(manifest["generation"], "product-orchestration-v116")
        self.assertEqual(manifest["predecessor"]["path"], module.V115_POINTER)
        self.assertEqual(
            manifest["predecessor"]["sha256"],
            module.V115_POINTER_SHA256,
        )

    def test_external_publication_is_not_authorized(self):
        module = load_module()
        generation = load_generation()
        report = module.readiness_report(ROOT, generation)
        self.assertFalse(report["external_publication_authorized"])
        invalidation = generation["invalidation"][
            "authority_successor_invalidation"
        ]
        self.assertFalse(invalidation["external_publication_authorized"])

    def test_decision_projection_mutation_fails_closed(self):
        module = load_module()
        text = (ROOT / module.SUCCESSOR_PATH).read_text(encoding="utf-8")
        mutated = text.replace(
            "external_publication=NOT_AUTHORIZED",
            "external_publication=AUTHORIZED",
        )
        with self.assertRaises(module.ValidationFailure):
            module.validate_authority_successor(ROOT, mutated)


if __name__ == "__main__":
    unittest.main()
