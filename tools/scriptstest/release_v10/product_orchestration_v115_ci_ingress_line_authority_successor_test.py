#!/usr/bin/env python3
"""Product Orchestration V115 CI ingress and line authority checks."""

from __future__ import annotations

import copy
import hashlib
import importlib.util
import json
from pathlib import Path
import sys
import unittest


ROOT = Path(__file__).resolve().parents[3]
MODULE = ROOT / "scripts/release/v1_0/product_orchestration_v115.py"
V114_MANIFEST = ROOT / "docs/contracts/release/v1-authority-manifest.v114.json"
V114_MANIFEST_SHA256 = (
    "caa42021c223ecec0ad63229f138129271618d7cc8aa5c8680f9c366d50da940"
)
_MODULE = None
_GENERATION = None


def load_module():
    global _MODULE
    if _MODULE is not None:
        return _MODULE
    spec = importlib.util.spec_from_file_location(
        "product_orchestration_v115",
        MODULE,
    )
    if spec is None or spec.loader is None:
        raise AssertionError("V115 CI ingress and line authority renderer is absent")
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


class ProductOrchestrationV115Test(unittest.TestCase):
    def test_predecessor_is_exact(self):
        module = load_module()
        self.assertEqual(
            hashlib.sha256(V114_MANIFEST.read_bytes()).hexdigest(),
            V114_MANIFEST_SHA256,
        )
        module.validate_v114_snapshot(ROOT)

    def test_source_inventory_and_repair_rows_are_exact(self):
        module = load_module()
        module.validate_authority_successor(ROOT)
        self.assertEqual(module._path_set_digest(), module.SOURCE_PATH_SET_SHA256)
        self.assertEqual(module._repair_rows_digest(), module.REPAIR_ROWS_SHA256)
        self.assertEqual(len(module.REPAIR_ROWS), 23)
        for path in module.SOURCE_PATHS:
            self.assertTrue((ROOT / path).is_file(), path)

    def test_strict_json_ingress_has_no_local_bypass(self):
        module = load_module()
        module._validate_source_semantics(ROOT)
        banned = ("json.NewDecoder", "json.Unmarshal", ".DisallowUnknownFields")
        for path in module.STRICT_INGRESS_PATHS:
            text = (ROOT / path).read_text(encoding="utf-8")
            for token in banned:
                self.assertNotIn(token, text, f"{token} in {path}")

    def test_immutable_plans_and_exact_fixture_are_bound(self):
        module = load_module()
        for path, digest in zip(
            module.PLAN_PATHS,
            module.PLAN_SHA256,
            strict=True,
        ):
            self.assertEqual(hashlib.sha256((ROOT / path).read_bytes()).hexdigest(), digest)
        fixture = json.loads(
            (
                ROOT
                / "docs/contracts/release/v1-line-length-exact-fixtures.v1.json"
            ).read_bytes()
        )
        self.assertGreaterEqual(fixture["generation_u64"], 2)

    def test_runtime_trust_outputs_and_inputs_are_current(self):
        module = load_module()
        module._validate_source_semantics(ROOT)
        inventory_path = (
            ROOT / "docs/contracts/runtime/runtime-object-trust-manifest.v1.json"
        )
        generated_path = (
            ROOT
            / "compiler/internal/runtimeobjecttrust/generated_linux_x64_v1.go"
        )
        denials_path = (
            ROOT / "compiler/internal/runtimeobjecttrust/generated_denials_v1.go"
        )
        self.assertEqual(
            hashlib.sha256(inventory_path.read_bytes()).hexdigest(),
            "f97929cfddae814d4ac2b1514936b6923dceeafbf2669a1174074f108acd87f7",
        )
        self.assertEqual(
            hashlib.sha256(generated_path.read_bytes()).hexdigest(),
            "54f36941546e717ffef5de041b85c27f5cdf162913c2d7651e975840ecf45870",
        )
        self.assertEqual(
            hashlib.sha256(denials_path.read_bytes()).hexdigest(),
            "6c55260acaaa153e3d3c7985abab52b162f88d771a8b0ab9156ff6550372577a",
        )

    def test_v1_042_runtime_trust_transaction_is_closed(self):
        module = load_module()
        generation = load_generation()
        detail = graph_task(generation, "V1-042")["authored_task_detail"]
        self.assertIn(
            module.RUNTIME_TRUST_IMPLEMENTATION_CLAUSE,
            detail["implement"][2],
        )
        self.assertNotIn(
            module.OLD_RUNTIME_TRUST_IMPLEMENTATION_CLAUSE,
            detail["implement"][2],
        )
        for value in module.RUNTIME_TRUST_TASK_FILES:
            self.assertIn(value, detail["files"])

    def test_v1_101_security_validator_scope_is_closed(self):
        module = load_module()
        generation = load_generation()
        detail = graph_task(generation, "V1-101")["authored_task_detail"]
        for value in module.SECURITY_TASK_FILES:
            self.assertIn(value, detail["files"])
        validator = (
            ROOT / "tools/cmd/validate-security-privacy-v1/main.go"
        ).read_text(encoding="utf-8")
        self.assertIn("usesInputMessageTruncationV1", validator)

    def test_v1_114_command_and_file_scope_are_repaired(self):
        module = load_module()
        generation = load_generation()
        task = io_task(generation, "V1-114")
        command = next(
            row for row in task["commands"] if row["id"] == "V1-114.tdd.0"
        )
        self.assertEqual(command["argv"], module.TDD_ARGV)
        detail = graph_task(generation, "V1-114")["authored_task_detail"]
        self.assertEqual(detail["focused"], module.GRAPH_FOCUSED)
        for value in module.LINE_AUTHORITY_TASK_FILES:
            self.assertIn(value, detail["files"])

    def test_invalidation_starts_at_v1_068_implementation(self):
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
        self.assertIn("V1-042#implementation", invalidation["invalidated_phase_ids"])
        self.assertIn("V1-068#implementation", invalidation["invalidated_phase_ids"])
        self.assertIn("V1-101#implementation", invalidation["invalidated_phase_ids"])
        self.assertIn("V1-114#evidence", invalidation["invalidated_phase_ids"])
        self.assertEqual(
            generation["transition_policy"]["authority_repair_ready_phase_id"],
            module.NEXT_READY_PHASE,
        )

    def test_command_and_line_scope_mutations_fail_closed(self):
        module = load_module()
        command_mutation = load_generation()
        command = next(
            row
            for row in io_task(command_mutation, "V1-114")["commands"]
            if row["id"] == "V1-114.tdd.0"
        )
        command["argv"] = module.OLD_TDD_ARGV
        file_mutation = load_generation()
        detail = graph_task(file_mutation, "V1-114")["authored_task_detail"]
        detail["files"].remove(module.LINE_AUTHORITY_TASK_FILES[0])
        runtime_mutation = load_generation()
        detail = graph_task(runtime_mutation, "V1-042")["authored_task_detail"]
        detail["implement"][2] = detail["implement"][2].replace(
            module.RUNTIME_TRUST_IMPLEMENTATION_CLAUSE,
            module.OLD_RUNTIME_TRUST_IMPLEMENTATION_CLAUSE,
        )
        security_mutation = load_generation()
        detail = graph_task(security_mutation, "V1-101")["authored_task_detail"]
        detail["files"].remove(module.SECURITY_TASK_FILES[0])
        for generation in (
            command_mutation,
            file_mutation,
            runtime_mutation,
            security_mutation,
        ):
            with self.subTest():
                with self.assertRaises(module.ValidationFailure):
                    module.validate_generation(ROOT, generation)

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
