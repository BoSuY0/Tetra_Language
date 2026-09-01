#!/usr/bin/env python3
"""Product Orchestration V114 Actor broker final phase authority checks."""

from __future__ import annotations

import copy
import hashlib
import importlib.util
from pathlib import Path
import sys
import unittest


ROOT = Path(__file__).resolve().parents[3]
MODULE = ROOT / "scripts/release/v1_0/product_orchestration_v114.py"
V113_MANIFEST = ROOT / "docs/contracts/release/v1-authority-manifest.v113.json"
V113_MANIFEST_SHA256 = (
    "16b4b845b3b6c197c2a6023e5587d55f99b434e08bc1ebfe9fff78e62448e345"
)
_MODULE = None
_GENERATION = None


def load_module():
    global _MODULE
    if _MODULE is not None:
        return _MODULE
    spec = importlib.util.spec_from_file_location(
        "product_orchestration_v114",
        MODULE,
    )
    if spec is None or spec.loader is None:
        raise AssertionError("V114 Actor broker final phase renderer is absent")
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


def io_task(generation):
    return next(
        row
        for row in generation["task_io"]["tasks"]
        if row["task_id"] == "V1-074"
    )


def proof_contract(generation):
    return next(
        row
        for row in generation["proof_modules"]["proof_contracts"]
        if row["task_id"] == "V1-074"
    )


class ProductOrchestrationV114Test(unittest.TestCase):
    def test_predecessor_is_exact(self):
        module = load_module()
        self.assertEqual(
            hashlib.sha256(V113_MANIFEST.read_bytes()).hexdigest(),
            V113_MANIFEST_SHA256,
        )
        module.validate_v113_snapshot(ROOT)

    def test_final_outputs_are_evidence_available_and_integration_owned(self):
        module = load_module()
        generation = load_generation()
        module.validate_generation(ROOT, generation)
        task = io_task(generation)
        implementation_outputs = {
            row["locator"]
            for row in task["command_output_edges"]
            if row["producer_command_id"]
            == "V1-074.implementation_producer.0"
        }
        for locator in module.FINAL_OUTPUTS:
            path = next(
                row for row in task["paths"] if row["locator"] == locator
            )
            edge = next(
                row
                for row in task["command_output_edges"]
                if row["locator"] == locator
            )
            catalog = next(
                row
                for row in generation["local_output_catalog"]["rows"]
                if row["task_id"] == "V1-074" and row["locator"] == locator
            )
            self.assertEqual(path["availability_phase"], "evidence")
            self.assertEqual(path["consumption_phase"], "evidence")
            self.assertEqual(
                edge["producer_command_id"],
                "V1-074.integration.1",
            )
            self.assertEqual(catalog["availability_phase"], "evidence")
            self.assertNotIn(locator, implementation_outputs)

    def test_commands_are_supported_and_phase_bound(self):
        module = load_module()
        generation = load_generation()
        task = io_task(generation)
        commands = {row["id"]: row for row in task["commands"]}
        self.assertEqual(commands["V1-074.tdd.1"]["argv"], module.TDD_ARGV)
        self.assertEqual(
            commands["V1-074.integration.1"]["argv"],
            module.INTEGRATION_1_ARGV,
        )
        self.assertEqual(
            commands["V1-074.integration.2"]["argv"],
            module.INTEGRATION_2_ARGV,
        )
        self.assertIn("--publish-root", module.INTEGRATION_1_ARGV)
        self.assertIn("--image-closure", module.INTEGRATION_2_ARGV)
        self.assertNotIn("--archive", module.INTEGRATION_2_ARGV)
        graph = next(
            row
            for row in generation["task_graph"]["tasks"]
            if row["id"] == "V1-074"
        )["authored_task_detail"]
        self.assertEqual(graph["focused"], module.GRAPH_FOCUSED)
        self.assertEqual(graph["integration"], module.GRAPH_INTEGRATION)

    def test_proof_and_evidence_bind_final_materializer(self):
        module = load_module()
        generation = load_generation()
        proof = proof_contract(generation)
        evidence = next(
            row
            for row in generation["evidence"]["contracts"]
            if row["task_id"] == "V1-074"
        )
        for locator in module.FINAL_OUTPUTS:
            claim = next(
                row
                for row in proof["done_claims"]
                if row["output_locator_ids"] == [locator]
            )
            requirement = next(
                row
                for row in evidence["task_specific_requirements"]
                if row["claim_id"] == claim["claim_id"]
            )
            self.assertEqual(
                claim["producer_command_ids"],
                ["V1-074.integration.1"],
            )
            self.assertEqual(
                requirement["ordered_command_ids"],
                ["V1-074.integration.1"],
            )

    def test_invalidation_starts_at_v1_069c_implementation(self):
        generation = load_generation()
        invalidated = generation["invalidation"][
            "authority_successor_invalidation"
        ]["invalidated_phase_ids"]
        self.assertIn("V1-069C#implementation", invalidated)
        self.assertIn("V1-069C#evidence", invalidated)
        self.assertIn("V1-074#implementation", invalidated)
        self.assertIn("V1-074#evidence", invalidated)
        self.assertIn("V1-078#implementation", invalidated)

    def test_phase_edge_and_command_mutations_fail_closed(self):
        module = load_module()
        mutations = []
        phase = load_generation()
        task = io_task(phase)
        next(
            row
            for row in task["paths"]
            if row["locator"] == module.FINAL_OUTPUTS[0]
        )["availability_phase"] = "implementation"
        mutations.append(phase)
        edge = load_generation()
        task = io_task(edge)
        next(
            row
            for row in task["command_output_edges"]
            if row["locator"] == module.FINAL_OUTPUTS[0]
        )["producer_command_id"] = "V1-074.implementation_producer.0"
        mutations.append(edge)
        command = load_generation()
        task = io_task(command)
        next(
            row
            for row in task["commands"]
            if row["id"] == "V1-074.integration.1"
        )["argv"] = module.OLD_INTEGRATION_1_ARGV
        mutations.append(command)
        for generation in mutations:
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
            "external_publication_authorized=false",
            "external_publication_authorized=true",
        )
        with self.assertRaises(module.ValidationFailure):
            module.validate_authority_successor(ROOT, mutated)


if __name__ == "__main__":
    unittest.main()
