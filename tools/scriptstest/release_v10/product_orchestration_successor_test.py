#!/usr/bin/env python3
"""Product Orchestration successor contract and mutation tests."""

from __future__ import annotations

import copy
import hashlib
import importlib.util
import json
from pathlib import Path
import sys
import unittest


ROOT = Path(__file__).resolve().parents[3]
WORKFLOW = ROOT / ".workflow/tetra-v1-roadmap-ultra-rearchitecture"
MODULE = WORKFLOW / "product_orchestration.py"

HISTORICAL_DIGESTS = {
    "docs/contracts/release/v1-roadmap-task-graph.v1.json": "370fe635dd9887ae6d31dc9d8a156f50f3e1e87053e105f770ea5f9e071cbae8",
    "docs/contracts/release/v1-roadmap-task-io.v1.json": "4b7ec5e5d1dcd8136bd3a663bd0108451802be622484edf265aefd21633ba15a",
    "docs/contracts/release/v1-external-capabilities.v1.json": "d4c4da04530cf8bf23cd605d0ea22b4d6abd8899b58502b7d4116edf271c31a8",
    "docs/contracts/release/v1-roadmap-evidence-contracts.v1.json": "87ec592877e0f3cec04ba66676542a059ff730ec39c77ab325beb68f5239b877",
    "docs/contracts/release/v1-roadmap-proof-modules.v1.json": "e5afc4d96a9a21f4e55194e54e7e5ae5e6d757e16dc079d59e5a88ffa1a87d3a",
    "docs/contracts/release/v1-roadmap-proof-cases.v1.json": "04d148cd88656629cbd30616381d7e49903ea6e3215c53f10362efb1e7e0ff84",
    "docs/contracts/release/v1-roadmap-invalidation-dag.v1.json": "e6f7875859f26fc1a62d639f6c5dad7d0705aebe9521a0ae46bbbde60b5ae881",
    "docs/contracts/release/v1-roadmap-coverage.v2.json": "d1b00ec2e931cebcda6f73bbfae5dd93396a11243cf209de30a3af82c812b0a7",
    "docs/contracts/release/v1-authority-manifest.v1.json": "dcd8a7be75ce14e68e7cdd221549eff9700223b7dc61c0274a560476dd08ef0c",
    "docs/contracts/release/v1-authority-block-registry.v1.json": "9eb15407bbe0c70426ea4adcb6943a8a210204f6fa2e7e72115b14540fe07622",
}

REQUIRED_OUTPUTS = (
    "docs/contracts/release/v1-roadmap-execution-kernel.v5.schema.json",
    "docs/contracts/release/v1-roadmap-task-graph.v2.json",
    "docs/contracts/release/v1-roadmap-task-io.v2.json",
    "docs/contracts/release/v1-external-capabilities.v2.json",
    "docs/contracts/release/v1-roadmap-evidence-contracts.v2.json",
    "docs/contracts/release/v1-roadmap-proof-modules.v2.json",
    "docs/contracts/release/v1-roadmap-proof-cases.v2.json",
    "docs/contracts/release/v1-roadmap-invalidation-dag.v2.json",
    "docs/contracts/release/v1-roadmap-coverage.v3.json",
    "docs/contracts/release/v1-roadmap-authority-registry.v2.json",
    "docs/contracts/release/v1-roadmap-output-content-registry.v2.json",
    "docs/contracts/release/v1-roadmap-local-output-catalog.v2.json",
    "docs/contracts/release/v1-roadmap-json-resolution.v3.json",
    "docs/contracts/release/v1-roadmap-publication-effects.v2.json",
    "docs/contracts/release/v1-roadmap-schema-store.v1.json",
    "docs/contracts/release/v1-roadmap-generation-closure.v1.json",
    "docs/contracts/release/v1-authority-block-registry.v2.json",
    "docs/contracts/release/v1-authority-manifest.v2.json",
)


def load_module():
    spec = importlib.util.spec_from_file_location("product_orchestration", MODULE)
    if spec is None or spec.loader is None:
        raise AssertionError("successor module is unavailable")
    module = importlib.util.module_from_spec(spec)
    sys.modules[spec.name] = module
    spec.loader.exec_module(module)
    return module


class ProductOrchestrationSuccessorTest(unittest.TestCase):
    def test_historical_generation_is_byte_immutable(self):
        for relative, expected in HISTORICAL_DIGESTS.items():
            actual = hashlib.sha256((ROOT / relative).read_bytes()).hexdigest()
            self.assertEqual(actual, expected, relative)

    def test_successor_output_set_and_static_contract(self):
        for relative in REQUIRED_OUTPUTS:
            self.assertTrue((ROOT / relative).is_file(), relative)
        module = load_module()
        generation = module.load_generation(ROOT)
        module.validate_generation(ROOT, generation)

        graph = generation["task_graph"]
        task_io = generation["task_io"]
        self.assertEqual(graph["schema"], "tetra.v1.roadmap.task-graph.v3")
        self.assertEqual(task_io["schema"], "tetra.v1.roadmap.task-io.v2")
        self.assertEqual(len(graph["tasks"]), 140)
        self.assertEqual(len(graph["bootstrap_tasks"]), 6)
        self.assertEqual(
            {row["id"] for row in graph["tasks"]},
            {row["task_id"] for row in task_io["tasks"]},
        )
        root = next(row for row in graph["tasks"] if row["id"] == "V1-000A")
        self.assertEqual(root["bootstrap_predecessors"], [{
            "task_id": "WK-EXE-06",
            "phase": "implementation",
            "required_outcome": "BOOTSTRAP_TRUST_READY",
        }])
        self.assertNotIn("V1-000", json.dumps(root["bootstrap_predecessors"]))
        self.assertFalse(any(
            path["locator"] in {"t", "tetra"}
            for row in task_io["tasks"] for path in row["paths"]
        ), "historical orphan locator leaked into active task-I/O")
        manifest = json.loads((ROOT / "docs/contracts/release/v1-authority-manifest.v2.json").read_text())
        source_paths = [row["path"] for row in manifest["source_rows"]]
        self.assertEqual(
            source_paths[:4],
            [
                ".workflow/tetra-v1-roadmap-ultra-rearchitecture/render_roadmap.py",
                ".workflow/tetra-v1-roadmap-ultra-rearchitecture/product_orchestration.py",
                "scripts/release/v1_0/validate-v1-roadmap.py",
                "tools/scriptstest/release_v10/product_orchestration_successor_test.py",
            ],
        )
        self.assertEqual(set(source_paths[4:]), set(HISTORICAL_DIGESTS))

    def test_v1_000a_phase_ownership_and_command_scoping(self):
        generation = load_module().load_generation(ROOT)
        rows = {row["task_id"]: row for row in generation["task_io"]["tasks"]}
        root = rows["V1-000A"]
        downstream = rows["V1-004"]
        schema = "docs/contracts/release/external-capability-receipt.v1.schema.json"
        owned = {row["locator"]: row for row in root["paths"]}
        consumed = {row["locator"]: row for row in downstream["paths"]}
        self.assertEqual(owned[schema]["output_owner"], "V1-000A")
        self.assertEqual(owned[schema]["availability_phase"], "implementation")
        self.assertEqual(consumed[schema]["producer"], "V1-000A")
        self.assertIsNone(consumed[schema]["output_owner"])
        catalog = generation["local_output_catalog"]
        schema_rows = [
            row for row in catalog["rows"] if row["locator"] == schema
        ]
        self.assertEqual([row["task_id"] for row in schema_rows], ["V1-000A"])
        implementation = [
            row for row in root["commands"]
            if row["execution_phase"] == "implementation"
        ]
        evidence = [
            row for row in root["commands"]
            if row["execution_phase"] == "evidence"
        ]
        self.assertTrue(implementation)
        self.assertTrue(evidence)
        self.assertTrue(all(not row["required_capability_ids"] for row in implementation))
        capability_commands = {
            row["id"] for row in evidence if row["required_capability_ids"]
        }
        self.assertEqual(
            capability_commands, {"V1-000A.tdd.1", "V1-000A.tdd.2"}
        )
        self.assertTrue(all(
            row["required_capability_ids"] == ["CAP-NATIVE-SOURCE-CAPTURE-V1"]
            for row in evidence if row["id"] in capability_commands
        ))

    def test_phase_mutations_fail_closed(self):
        module = load_module()
        generation = module.load_generation(ROOT)
        mutations = []

        bad = copy.deepcopy(generation)
        command = bad["task_io"]["tasks"][0]["commands"][0]
        command["execution_phase"] = "implementation"
        command["required_capability_ids"] = ["CAP-NATIVE-SOURCE-CAPTURE-V1"]
        mutations.append(bad)

        bad = copy.deepcopy(generation)
        row = next(x for x in bad["task_io"]["tasks"] if x["task_id"] == "V1-004")
        path = next(x for x in row["paths"] if x["locator"].endswith("external-capability-receipt.v1.schema.json"))
        path["output_owner"] = "V1-004"
        mutations.append(bad)

        bad = copy.deepcopy(generation)
        root = next(x for x in bad["task_graph"]["tasks"] if x["id"] == "V1-000A")
        root["bootstrap_predecessors"][0]["task_id"] = "V1-000"
        mutations.append(bad)

        bad = copy.deepcopy(generation)
        bad["transition_policy"]["scheduler_only"] = False
        mutations.append(bad)

        bad = copy.deepcopy(generation)
        bad["promotion_policy"]["require_evidence_accepted_ancestors"] = False
        mutations.append(bad)

        for index, mutated in enumerate(mutations):
            with self.assertRaises(module.ValidationFailure, msg=str(index)):
                module.validate_generation(ROOT, mutated)


if __name__ == "__main__":
    unittest.main()
