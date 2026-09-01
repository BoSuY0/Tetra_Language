#!/usr/bin/env python3
"""Product Orchestration V109 actor-relation evidence authority checks."""

from __future__ import annotations

import copy
import hashlib
import importlib.util
from pathlib import Path
import sys
import unittest


ROOT = Path(__file__).resolve().parents[3]
MODULE = ROOT / "scripts/release/v1_0/product_orchestration_v109.py"
V108_MANIFEST = ROOT / "docs/contracts/release/v1-authority-manifest.v108.json"
V108_MANIFEST_SHA256 = (
    "04c89e2e43c407fec33584dae50d3f100ac119e7ae5f3f468a5e1388bc5b8b37"
)
REPAIR_ROWS = (
    (
        "file",
        "scripts/release/v1_0/actor-system-messages-linux-x64-smoke.sh",
    ),
    ("directory", "tools/cmd/validate-actor-system-messages"),
)
REPAIR_ROWS_SHA256 = (
    "1e09761f0a761e90278c52dc088f13fdf2f36308371966144952b989fdf6f871"
)
_MODULE = None
_GENERATION = None


def load_module():
    global _MODULE
    if _MODULE is not None:
        return _MODULE
    spec = importlib.util.spec_from_file_location(
        "product_orchestration_v109", MODULE
    )
    if spec is None or spec.loader is None:
        raise AssertionError("V109 actor-relation evidence renderer is absent")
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


def io_task(container, task_id):
    return next(row for row in container["tasks"] if row["task_id"] == task_id)


class ProductOrchestrationV109Test(unittest.TestCase):
    def test_predecessor_and_repair_rows_are_exact(self):
        self.assertEqual(
            hashlib.sha256(V108_MANIFEST.read_bytes()).hexdigest(),
            V108_MANIFEST_SHA256,
        )
        payload = "".join(
            f"{kind}\t{locator}\n" for kind, locator in REPAIR_ROWS
        ).encode("utf-8")
        self.assertEqual(hashlib.sha256(payload).hexdigest(), REPAIR_ROWS_SHA256)
        predecessor = load_module().load_v108_generation(ROOT)
        task = io_task(predecessor["task_io"], "V1-067")
        paths = {row["locator"]: row for row in task["paths"]}
        for kind, locator in REPAIR_ROWS:
            with self.subTest(locator=locator):
                self.assertEqual(paths[locator]["kind"], kind)
                self.assertEqual(paths[locator]["access"], "read")
                self.assertIsNone(paths[locator]["output_owner"])

    def test_successor_repairs_only_bound_v1_067_outputs(self):
        module = load_module()
        generation = load_generation()
        module.validate_generation(ROOT, generation)
        task = io_task(generation["task_io"], "V1-067")
        paths = {row["locator"]: row for row in task["paths"]}
        edges = {
            row["locator"]: row for row in task["command_output_edges"]
        }
        catalog = {
            (row["task_id"], row["locator"]): row
            for row in generation["local_output_catalog"]["rows"]
        }
        for kind, locator in REPAIR_ROWS:
            with self.subTest(locator=locator):
                self.assertEqual(paths[locator]["kind"], kind)
                self.assertEqual(paths[locator]["access"], "read_write")
                self.assertEqual(paths[locator]["output_owner"], "V1-067")
                self.assertIn("V1-067", paths[locator]["producer_closure"])
                self.assertIn(locator, task["declared_output_locators"])
                self.assertEqual(
                    edges[locator]["producer_command_id"],
                    "V1-067.implementation_producer.0",
                )
                self.assertEqual(
                    edges[locator]["publication_boundary"],
                    "PRIVATE_STAGE_BEFORE_INTEGRATION",
                )
                self.assertEqual(
                    catalog[("V1-067", locator)]["availability_phase"],
                    "implementation",
                )
        self.assertEqual(module._BASE._selector_identity_issues(generation), [])
        self.assertEqual(module._BASE._proof_ref_mismatches(generation), [])
        proof = next(
            row
            for row in generation["proof_modules"]["proof_contracts"]
            if row["task_id"] == "V1-067"
        )
        evidence = next(
            row
            for row in generation["evidence"]["contracts"]
            if row["task_id"] == "V1-067"
        )
        self.assertEqual(proof["expanded_case_count"], 250)
        self.assertEqual(len(proof["done_claims"]), 22)
        self.assertEqual(len(evidence["claim_ids"]), 22)
        self.assertEqual(
            len(evidence["validator_dispatch"]["artifact_contracts"]), 21
        )

    def test_missing_repair_output_fails_closed(self):
        module = load_module()
        generation = load_generation()
        task = io_task(generation["task_io"], "V1-067")
        task["declared_output_locators"].remove(REPAIR_ROWS[0][1])
        with self.assertRaises(module.ValidationFailure):
            module.validate_generation(ROOT, generation)

    def test_wrong_repair_owner_fails_closed(self):
        module = load_module()
        generation = load_generation()
        task = io_task(generation["task_io"], "V1-067")
        path = next(
            row for row in task["paths"] if row["locator"] == REPAIR_ROWS[1][1]
        )
        path["output_owner"] = "V1-068T"
        with self.assertRaises(module.ValidationFailure):
            module.validate_generation(ROOT, generation)

    def test_decision_projection_mutation_fails_closed(self):
        module = load_module()
        text = (ROOT / module.SUCCESSOR_PATH).read_text(encoding="utf-8")
        mutated = text.replace(
            "integration_argv_change=NONE",
            "integration_argv_change=UNBOUND",
        )
        with self.assertRaises(module.ValidationFailure):
            module.validate_authority_successor(ROOT, mutated)


if __name__ == "__main__":
    unittest.main()
