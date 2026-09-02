#!/usr/bin/env python3
"""Product Orchestration V117 P20 Actor campaign authority checks."""

from __future__ import annotations

import copy
import hashlib
import importlib.util
import json
from pathlib import Path
import sys
import unittest


ROOT = Path(__file__).resolve().parents[3]
MODULE = ROOT / "scripts/release/v1_0/product_orchestration_v117.py"
V116_MANIFEST = ROOT / "docs/contracts/release/v1-authority-manifest.v116.json"
V116_MANIFEST_SHA256 = (
    "61c84ddf287598d9bf907449b1c593a433118cbc697b779a31d6f10e78480627"
)
_MODULE = None
_GENERATION = None


def load_module():
    global _MODULE
    if _MODULE is not None:
        return _MODULE
    spec = importlib.util.spec_from_file_location(
        "product_orchestration_v117",
        MODULE,
    )
    if spec is None or spec.loader is None:
        raise AssertionError("V117 Actor campaign authority renderer is absent")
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


class ProductOrchestrationV117Test(unittest.TestCase):
    def test_predecessor_is_exact(self):
        module = load_module()
        self.assertEqual(
            hashlib.sha256(V116_MANIFEST.read_bytes()).hexdigest(),
            V116_MANIFEST_SHA256,
        )
        module.validate_v116_snapshot(ROOT)

    def test_source_inventory_and_repair_rows_are_exact(self):
        module = load_module()
        module.validate_authority_successor(ROOT)
        self.assertEqual(module._path_set_digest(), module.SOURCE_PATH_SET_SHA256)
        self.assertEqual(module._repair_rows_digest(), module.REPAIR_ROWS_SHA256)
        self.assertEqual(len(module.REPAIR_ROWS), 16)
        for path in module.SOURCE_PATHS:
            self.assertTrue((ROOT / path).is_file(), path)

    def test_actor_campaign_profile_and_validator_are_bound(self):
        module = load_module()
        module._validate_source_semantics(ROOT)
        profile = json.loads((ROOT / module.ACTOR_PROFILE_PATH).read_bytes())
        self.assertEqual(profile["campaign"]["paired_blocks"], 30)
        self.assertEqual(profile["campaign"]["warmups"], 3)
        self.assertEqual(
            profile["workloads"][2]["production_implementation"],
            "TETRA_ACTOR_BROKER_MTLS_V1",
        )
        self.assertTrue(profile["workloads"][2]["dedup_required"])

    def test_v1_082_uses_live_actor_campaign_routes(self):
        module = load_module()
        generation = load_generation()
        task = io_task(generation, "V1-082")
        commands = {row["id"]: row for row in task["commands"]}
        self.assertEqual(commands["V1-082.tdd.0"]["argv"], module.V1_082_TDD_0)
        self.assertEqual(commands["V1-082.tdd.1"]["argv"], module.V1_082_TDD_1)
        self.assertEqual(
            commands["V1-082.integration.0"]["argv"],
            module.V1_082_INTEGRATION_0,
        )
        self.assertEqual(
            commands["V1-082.tdd.0"]["environment_refs"],
            ["TETRA_RAW_EVIDENCE", "TETRA_REPORT"],
        )
        detail = graph_task(generation, "V1-082")["authored_task_detail"]
        self.assertEqual(detail["focused"], module.V1_082_FOCUSED)
        self.assertIn("G:" + module.ACTOR_PROFILE_PATH, detail["files"])
        self.assertIn("G:" + module.ACTOR_SCHEMA_PATH, detail["files"])
        self.assertNotIn(
            "G:docs/release/v1_0/perf-profile-linux-x64.v1.json",
            detail["files"],
        )

    def test_validation_only_receipt_has_validator_owner(self):
        generation = load_generation()
        task = io_task(generation, "V1-082")
        edge = next(
            row
            for row in task["command_output_edges"]
            if row["locator"]
            == "reports/v1_0/actors/v1-082-validation-receipt.json"
        )
        self.assertEqual(edge["producer_command_id"], "V1-082.tdd.1")
        evidence = next(
            row
            for row in generation["evidence"]["contracts"]
            if row["task_id"] == "V1-082"
        )
        requirement = next(
            row
            for row in evidence["task_specific_requirements"]
            if row["pass_predicate"]["predicate_parameters"].get("locator")
            == "reports/v1_0/actors/v1-082-validation-receipt.json"
        )
        self.assertEqual(requirement["ordered_command_ids"], ["V1-082.tdd.1"])
        self.assertEqual(
            requirement["pass_predicate"]["predicate_parameters"][
                "producer_command_id"
            ],
            "V1-082.tdd.1",
        )

    def test_invalidation_starts_at_methodology_roots(self):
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

    def test_command_profile_and_receipt_owner_mutations_fail_closed(self):
        module = load_module()
        command_mutation = load_generation()
        command = next(
            row
            for row in io_task(command_mutation, "V1-082")["commands"]
            if row["id"] == "V1-082.tdd.0"
        )
        command["argv"] = module.V1_082_OLD_TDD_0

        profile_mutation = load_generation()
        detail = graph_task(profile_mutation, "V1-082")["authored_task_detail"]
        detail["files"].append(
            "G:docs/release/v1_0/perf-profile-linux-x64.v1.json"
        )

        owner_mutation = load_generation()
        edge = next(
            row
            for row in io_task(owner_mutation, "V1-082")["command_output_edges"]
            if row["locator"]
            == "reports/v1_0/actors/v1-082-validation-receipt.json"
        )
        edge["producer_command_id"] = "V1-082.producer.0"

        for generation in (command_mutation, profile_mutation, owner_mutation):
            with self.subTest():
                with self.assertRaises(module.ValidationFailure):
                    module.validate_generation(ROOT, generation)

    def test_rendered_manifest_is_v117_and_predecessor_bound(self):
        module = load_module()
        outputs = module._render_outputs(ROOT)
        self.assertEqual(tuple(outputs), module.OUTPUT_ORDER)
        manifest = json.loads(outputs[module.ACTIVE_POINTER])
        self.assertEqual(manifest["manifest_version"], 117)
        self.assertEqual(manifest["generation"], "product-orchestration-v117")
        self.assertEqual(manifest["predecessor"]["path"], module.V116_POINTER)
        self.assertEqual(
            manifest["predecessor"]["sha256"],
            module.V116_POINTER_SHA256,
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
