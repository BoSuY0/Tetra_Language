#!/usr/bin/env python3
"""Product Orchestration V56 V1-023I proof-scope successor checks."""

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
MODULE = ROOT / "scripts/release/v1_0/product_orchestration_v56.py"
VALIDATOR = ROOT / "scripts/release/v1_0/validate-v1-roadmap-v56.py"
V55_TASK_IO = ROOT / "docs/contracts/release/v1-roadmap-task-io.v55.json"
V55_PROOF_CASES = ROOT / "docs/contracts/release/v1-roadmap-proof-cases.v55.json"
V55_MANIFEST = ROOT / "docs/contracts/release/v1-authority-manifest.v55.json"
V55_MANIFEST_SHA256 = (
    "ec9dc1972ba88dfe29ff8d3052decd38f0c055f38fa18b8ec83b92f98c44e41b"
)
TASK_ID = "V1-023I"
SOURCE_PHASE = "V1-023I#evidence"
DEFAULT_CANONICAL_LIMIT = 16 * 1024 * 1024


def load_module():
    spec = importlib.util.spec_from_file_location("product_orchestration_v56", MODULE)
    if spec is None or spec.loader is None:
        raise AssertionError("V56 renderer is unavailable")
    module = importlib.util.module_from_spec(spec)
    sys.modules[spec.name] = module
    spec.loader.exec_module(module)
    return module


def io_task(container, task_id=TASK_ID):
    return next(row for row in container["tasks"] if row["task_id"] == task_id)


def command_argument(command, name):
    index = command["argv"].index(name)
    return command["argv"][index + 1]


def descendants(invalidation, source):
    adjacency = {}
    for edge in invalidation["phase_edges"]:
        adjacency.setdefault(edge["source"], []).append(edge["target"])
    seen = {source}
    stack = [source]
    while stack:
        for target in adjacency.get(stack.pop(), []):
            if target not in seen:
                seen.add(target)
                stack.append(target)
    return [
        node for node in invalidation["phase_topological_order"] if node in seen
    ]


class ProductOrchestrationV56V1023IProofScopeSuccessorTest(unittest.TestCase):
    def test_v55_is_immutable_and_exposes_oversized_domain_input(self):
        self.assertEqual(
            hashlib.sha256(V55_MANIFEST.read_bytes()).hexdigest(),
            V55_MANIFEST_SHA256,
        )
        self.assertGreater(V55_PROOF_CASES.stat().st_size, DEFAULT_CANONICAL_LIMIT)
        task_io = json.loads(V55_TASK_IO.read_text(encoding="utf-8"))
        domain = next(
            row for row in io_task(task_io)["commands"]
            if row["id"] == "V1-023I.domain_validator.0"
        )
        self.assertEqual(
            command_argument(domain, "--proof-cases"),
            "docs/contracts/release/v1-roadmap-proof-cases.v55.json",
        )

    def test_v56_scopes_only_domain_validation_and_preserves_mutation_authority(self):
        module = load_module()
        generation = module.load_generation(ROOT)
        module.validate_generation(ROOT, generation)
        row = io_task(generation["task_io"])
        domain = next(
            command for command in row["commands"]
            if command["id"] == "V1-023I.domain_validator.0"
        )
        mutation = next(
            command for command in row["commands"]
            if command["id"] == "V1-023I.mutation_runner.0"
        )
        self.assertEqual(
            command_argument(domain, "--proof-cases"), module.SCOPED_PROOF_CASES_PATH
        )
        self.assertEqual(
            command_argument(mutation, "--proof-cases"), module.GLOBAL_PROOF_CASES_PATH
        )
        paths = {item["locator"]: item for item in row["paths"]}
        for locator in (
            module.GLOBAL_PROOF_CASES_PATH, module.SCOPED_PROOF_CASES_PATH
        ):
            self.assertEqual(paths[locator]["access"], "read")
            self.assertEqual(paths[locator]["producer"], "authority-baseline")
            self.assertIsNone(paths[locator]["output_owner"])

        scoped_path = ROOT / module.SCOPED_PROOF_CASES_PATH
        global_path = ROOT / module.GLOBAL_PROOF_CASES_PATH
        self.assertLess(scoped_path.stat().st_size, DEFAULT_CANONICAL_LIMIT)
        self.assertGreater(global_path.stat().st_size, DEFAULT_CANONICAL_LIMIT)
        scoped = json.loads(scoped_path.read_text(encoding="utf-8"))
        global_cases = json.loads(global_path.read_text(encoding="utf-8"))
        self.assertEqual(scoped["product_task_count"], 1)
        self.assertEqual(scoped["bootstrap_task_count"], 0)
        self.assertEqual(scoped["unified_task_count"], 1)
        self.assertEqual(len(scoped["task_case_manifests"]), 1)
        expected = next(
            item for item in global_cases["task_case_manifests"]
            if item["task_id"] == TASK_ID
        )
        self.assertEqual(scoped["task_case_manifests"][0], expected)
        self.assertEqual(scoped["expanded_case_count"], len(expected["cases"]))

    def test_v56_rejects_scope_command_and_manifest_mutations(self):
        module = load_module()
        generation = module.load_generation(ROOT)
        mutations = (
            lambda value: next(
                command for command in io_task(value["task_io"])["commands"]
                if command["id"] == "V1-023I.domain_validator.0"
            )["argv"].__setitem__(
                next(
                    index for index, argument in enumerate(next(
                        command for command in io_task(value["task_io"])["commands"]
                        if command["id"] == "V1-023I.domain_validator.0"
                    )["argv"])
                    if argument == module.SCOPED_PROOF_CASES_PATH
                ),
                module.GLOBAL_PROOF_CASES_PATH,
            ),
            lambda value: value["scoped_proof_cases"]["task_case_manifests"][0]
            .update({"task_id": "V1-023B"}),
            lambda value: value["scoped_proof_cases"]["task_case_manifests"]
            .append(copy.deepcopy(
                value["scoped_proof_cases"]["task_case_manifests"][0]
            )),
        )
        for mutate in mutations:
            broken = copy.deepcopy(generation)
            mutate(broken)
            with self.assertRaises(module.ValidationFailure):
                module.validate_generation(ROOT, broken)

    def test_v56_invalidates_exact_evidence_descendants_and_is_current(self):
        module = load_module()
        generation = module.load_generation(ROOT)
        successor = generation["invalidation"]["authority_successor_invalidation"]
        expected = descendants(generation["invalidation"], SOURCE_PHASE)
        self.assertEqual(successor["owner_task_id"], "V1-100")
        self.assertEqual(successor["source_phase_id"], SOURCE_PHASE)
        self.assertEqual(successor["next_ready_phase_id"], SOURCE_PHASE)
        self.assertEqual(successor["invalidated_phase_ids"], expected)
        self.assertTrue(successor["prior_product_implementation_reusable"])
        self.assertFalse(successor["prior_product_evidence_reusable"])
        self.assertNotIn("V1-023I#implementation", expected)
        for argv in (
            [sys.executable, str(MODULE), "--check"],
            [sys.executable, str(VALIDATOR), "--check"],
        ):
            completed = subprocess.run(
                argv, cwd=ROOT, check=False, text=True, capture_output=True
            )
            self.assertEqual(
                completed.returncode, 0, completed.stdout + completed.stderr
            )


if __name__ == "__main__":
    unittest.main()
