#!/usr/bin/env python3
"""Native Toolchain V3 Product Orchestration successor contract tests."""

from __future__ import annotations

import copy
import importlib.util
import json
from pathlib import Path
import subprocess
import sys
import unittest


ROOT = Path(__file__).resolve().parents[3]
MODULE = ROOT / "scripts/release/v1_0/product_orchestration_v3.py"
VALIDATOR = ROOT / "scripts/release/v1_0/validate-v1-roadmap-v3.py"

REQUIRED_OUTPUTS = (
    "docs/contracts/release/v1-roadmap-execution-kernel.v6.schema.json",
    "docs/contracts/release/v1-roadmap-task-graph.v3.json",
    "docs/contracts/release/v1-roadmap-task-io.v3.json",
    "docs/contracts/release/v1-external-capabilities.v3.json",
    "docs/contracts/release/v1-roadmap-evidence-contracts.v3.json",
    "docs/contracts/release/v1-roadmap-proof-modules.v3.json",
    "docs/contracts/release/v1-roadmap-proof-cases.v3.json",
    "docs/contracts/release/v1-roadmap-invalidation-dag.v3.json",
    "docs/contracts/release/v1-roadmap-coverage.v4.json",
    "docs/contracts/release/v1-roadmap-authority-registry.v3.json",
    "docs/contracts/release/v1-roadmap-output-content-registry.v3.json",
    "docs/contracts/release/v1-roadmap-local-output-catalog.v3.schema.json",
    "docs/contracts/release/v1-roadmap-local-output-catalog.v3.json",
    "docs/contracts/release/v1-roadmap-json-resolution.v4.schema.json",
    "docs/contracts/release/v1-roadmap-json-resolution.v4.json",
    "docs/contracts/release/v1-roadmap-publication-effects.v3.schema.json",
    "docs/contracts/release/v1-roadmap-publication-effects.v3.json",
    "docs/contracts/release/v1-authority-block-registry.v3.schema.json",
    "docs/contracts/release/v1-authority-block-registry.v3.json",
    "docs/contracts/release/v1-roadmap-schema-store.v2.json",
    "docs/contracts/release/v1-roadmap-generation-closure.v2.json",
    "docs/plans/2026-07-22-tetra-v1-product-orchestration-v3-dependency-dag.md",
    "docs/plans/2026-07-13-tetra-v1-release-state-master-roadmap.md",
    "docs/release/v1_0/technical_decision_ledger.md",
    "docs/contracts/release/v1-authority-manifest.v3.json",
)


def load_module():
    spec = importlib.util.spec_from_file_location("product_orchestration_v3", MODULE)
    if spec is None or spec.loader is None:
        raise AssertionError("Native V3 successor module is unavailable")
    module = importlib.util.module_from_spec(spec)
    sys.modules[spec.name] = module
    spec.loader.exec_module(module)
    return module


class ProductOrchestrationV3SuccessorTest(unittest.TestCase):
    def test_canonical_v3_validator_reports_superseded_live_ledger(self):
        self.assertTrue(VALIDATOR.is_file())
        result = subprocess.run(
            [sys.executable, str(VALIDATOR), "--check"],
            cwd=ROOT, check=False, text=True, capture_output=True,
        )
        self.assertEqual(result.returncode, 1, result.stderr)
        report = json.loads(result.stdout)
        self.assertEqual(report["status"], "FAIL")
        self.assertEqual(
            report["error"],
            "manifest byte count mismatch: docs/release/v1_0/technical_decision_ledger.md",
        )
        self.assertFalse(report["promotion_contract_valid"])

    def test_successor_output_set_and_static_contract(self):
        self.assertTrue(MODULE.is_file())
        for relative in REQUIRED_OUTPUTS:
            self.assertTrue((ROOT / relative).is_file(), relative)
        module = load_module()
        generation = module.load_generation(ROOT)
        module.validate_generation(ROOT, generation)
        self.assertEqual(generation["generation"], "product-orchestration-v3")
        self.assertEqual(generation["native_authority"]["decision_id"],
                         "TD-010F-A8-PRODUCT-CAPSULE-V3")
        self.assertEqual(generation["native_authority"]["sha256"],
                         "91d26921ffe945ed877abb7f44832d2ccd74a8ac5930880de77a445c14351694")

        graph = generation["task_graph"]
        task_io = generation["task_io"]
        self.assertEqual(graph["schema"], "tetra.v1.roadmap.task-graph.v4")
        self.assertEqual(task_io["schema"], "tetra.v1.roadmap.task-io.v3")
        self.assertEqual(len(graph["tasks"]), 140)
        self.assertEqual(len(graph["bootstrap_tasks"]), 6)
        self.assertEqual(
            {row["id"] for row in graph["tasks"]},
            {row["task_id"] for row in task_io["tasks"]},
        )

        rows = {row["id"]: row for row in graph["tasks"]}
        self.assertIn(
            {"task_id": "V1-000", "phase": "implementation",
             "required_outcome": "IMPLEMENTATION_DONE"},
            rows["V1-000A"]["evidence_predecessors"],
        )
        positions = {node: index for index, node in enumerate(
            generation["invalidation"]["phase_topological_order"]
        )}
        self.assertLess(positions["V1-000#implementation"],
                        positions["V1-000A#evidence"])
        self.assertLess(positions["V1-000A#evidence"],
                        positions["V1-000H#evidence"])
        self.assertLess(positions["V1-000H#evidence"],
                        positions["V1-000B#evidence"])
        self.assertLess(positions["V1-000B#evidence"],
                        positions["V1-000#evidence"])

    def test_native_v3_g0_reservations_are_exact(self):
        module = load_module()
        generation = module.load_generation(ROOT)
        rows = {row["task_id"]: row for row in generation["task_io"]["tasks"]}
        owned = {
            path["locator"]
            for task_id in module.NATIVE_V3_TASKS
            for path in rows[task_id]["paths"]
            if path.get("output_owner") == task_id
            and path.get("availability_phase") == "implementation"
        }
        self.assertEqual(owned & set(module.NATIVE_V3_SCHEMA_PATHS),
                         set(module.NATIVE_V3_SCHEMA_PATHS))
        self.assertEqual(owned & set(module.NATIVE_V3_COMMAND_SOURCE_PATHS),
                         set(module.NATIVE_V3_COMMAND_SOURCE_PATHS))
        self.assertEqual(owned & set(module.NATIVE_V3_PATCH_PATHS),
                         set(module.NATIVE_V3_PATCH_PATHS))
        self.assertEqual(owned & set(module.NATIVE_V3_STATIC_INSTANCE_PATHS),
                         set(module.NATIVE_V3_STATIC_INSTANCE_PATHS))
        self.assertEqual(len(module.NATIVE_V3_SCHEMA_PATHS), 90)
        self.assertEqual(len(module.NATIVE_V3_COMMAND_SOURCE_PATHS), 14)
        self.assertEqual(len(module.NATIVE_V3_PATCH_PATHS), 3)

        evidence_owned = {
            path["locator"]: (task_id, path["availability_phase"])
            for task_id in module.NATIVE_V3_TASKS
            for path in rows[task_id]["paths"]
            if path.get("output_owner") == task_id
            and path["locator"] in module.NATIVE_V3_EVIDENCE_PATHS
        }
        self.assertEqual(set(evidence_owned), set(module.NATIVE_V3_EVIDENCE_PATHS))
        self.assertTrue(all(phase == "evidence" for _, phase in evidence_owned.values()))
        self.assertEqual(
            set(module.NATIVE_V3_EVIDENCE_PATHS),
            {
                "reports/v1_0/provenance/native-toolchain-v3/source-intel",
                "reports/v1_0/provenance/native-toolchain-v3/source-amd",
                "reports/v1_0/provenance/native-toolchain-v3/phase-c",
                "reports/v1_0/provenance/native-toolchain-v3/phase-p",
                "reports/v1_0/provenance/native-toolchain-v3/negative",
                "reports/v1_0/provenance/native-toolchain-v3/publication-staging",
                "reports/v1_0/provenance/native-toolchain-v3/qualification.v2.json",
                "reports/v1_0/provenance/native-toolchain-v3/acquire.v1.json",
                "reports/v1_0/provenance/native-toolchain-v3/architecture-review-set.v1.json",
                "reports/v1_0/provenance/native-toolchain-v3/production-review-set.v1.json",
                "reports/v1_0/provenance/native-toolchain-v3/acceptance-receipt.v1.json",
                "reports/v1_0/provenance/native-toolchain-v3/publication-transaction-receipt.v1.json",
                "docs/release/v1_0/native-bootstrap-source-lock.v2.json",
                "docs/release/v1_0/toolchain-lock.v2.json",
            },
        )

        obsolete = {
            "docs/contracts/release/native-bootstrap-capsule.v1.schema.json",
            "docs/contracts/release/native-bootstrap-recipe.v1.schema.json",
            "docs/contracts/release/rust-source-bootstrap.v1.schema.json",
        }
        self.assertFalse(owned & obsolete)
        for task_id in module.NATIVE_V3_TASKS:
            for command in rows[task_id]["commands"]:
                if command["execution_phase"] == "implementation":
                    self.assertEqual(command["required_capability_ids"], [])

    def test_native_v3_mutations_fail_closed(self):
        module = load_module()
        generation = module.load_generation(ROOT)
        mutations = []

        bad = copy.deepcopy(generation)
        bad["native_authority"]["sha256"] = "0" * 64
        mutations.append(bad)

        bad = copy.deepcopy(generation)
        root = next(row for row in bad["task_graph"]["tasks"]
                    if row["id"] == "V1-000A")
        root["evidence_predecessors"] = [edge for edge in root["evidence_predecessors"]
                                         if edge["task_id"] != "V1-000"]
        mutations.append(bad)

        bad = copy.deepcopy(generation)
        row = next(row for row in bad["task_io"]["tasks"]
                   if row["task_id"] == "V1-000B")
        path = next(path for path in row["paths"]
                    if path["locator"] == module.NATIVE_V3_PATCH_PATHS[0])
        path["output_owner"] = "V1-000A"
        mutations.append(bad)

        for index, mutated in enumerate(mutations):
            with self.assertRaises(module.ValidationFailure, msg=str(index)):
                module.validate_generation(ROOT, mutated)


if __name__ == "__main__":
    unittest.main()
