#!/usr/bin/env python3
"""Product Orchestration V57 V1-023I proof-identity successor checks."""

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
MODULE = ROOT / "scripts/release/v1_0/product_orchestration_v57.py"
VALIDATOR = ROOT / "scripts/release/v1_0/validate-v1-roadmap-v57.py"
V56_MANIFEST = ROOT / "docs/contracts/release/v1-authority-manifest.v56.json"
V56_SCOPED = ROOT / "docs/contracts/release/v1-roadmap-proof-cases-v1-023i.v56.json"
V56_MANIFEST_SHA256 = (
    "d32532658dbe73254990f1e97b06cf4bec6541b20bfd937fa063448e37510608"
)
TASK_ID = "V1-023I"
SOURCE_PHASE = "V1-023I#evidence"
VALIDATOR_SCHEMA_PREFIX = "tetra.v1.roadmap.proof-cases.v"


def load_module():
    spec = importlib.util.spec_from_file_location("product_orchestration_v57", MODULE)
    if spec is None or spec.loader is None:
        raise AssertionError("V57 renderer is unavailable")
    module = importlib.util.module_from_spec(spec)
    sys.modules[spec.name] = module
    spec.loader.exec_module(module)
    return module


def io_task(container):
    return next(row for row in container["tasks"] if row["task_id"] == TASK_ID)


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


class ProductOrchestrationV57V1023IProofIdentitySuccessorTest(unittest.TestCase):
    def test_v56_is_immutable_and_exposes_decoder_identity_mismatch(self):
        self.assertEqual(
            hashlib.sha256(V56_MANIFEST.read_bytes()).hexdigest(),
            V56_MANIFEST_SHA256,
        )
        scoped = json.loads(V56_SCOPED.read_text(encoding="utf-8"))
        self.assertEqual(
            scoped["schema"], "tetra.v1.roadmap.proof-case-manifest.v56"
        )
        self.assertFalse(scoped["schema"].startswith(VALIDATOR_SCHEMA_PREFIX))

    def test_v57_binds_decoder_identity_only_to_scoped_registry(self):
        module = load_module()
        generation = module.load_generation(ROOT)
        module.validate_generation(ROOT, generation)
        scoped = generation["scoped_proof_cases"]
        complete = generation["proof_cases"]
        self.assertEqual(scoped["schema"], "tetra.v1.roadmap.proof-cases.v57")
        self.assertEqual(
            complete["schema"], "tetra.v1.roadmap.proof-case-manifest.v57"
        )
        self.assertTrue(scoped["schema"].startswith(VALIDATOR_SCHEMA_PREFIX))
        self.assertFalse(complete["schema"].startswith(VALIDATOR_SCHEMA_PREFIX))
        self.assertEqual(len(scoped["task_case_manifests"]), 1)
        expected = next(
            row for row in complete["task_case_manifests"]
            if row["task_id"] == TASK_ID
        )
        self.assertEqual(scoped["task_case_manifests"][0], expected)

        task = io_task(generation["task_io"])
        domain = next(
            row for row in task["commands"]
            if row["id"] == "V1-023I.domain_validator.0"
        )
        mutation = next(
            row for row in task["commands"]
            if row["id"] == "V1-023I.mutation_runner.0"
        )
        self.assertEqual(
            command_argument(domain, "--proof-cases"), module.SCOPED_PROOF_CASES_PATH
        )
        self.assertEqual(
            command_argument(mutation, "--proof-cases"), module.GLOBAL_PROOF_CASES_PATH
        )

    def test_v57_rejects_scoped_and_complete_identity_substitution(self):
        module = load_module()
        generation = module.load_generation(ROOT)
        mutations = (
            lambda value: value["scoped_proof_cases"].update({
                "schema": "tetra.v1.roadmap.proof-case-manifest.v57"
            }),
            lambda value: value["proof_cases"].update({
                "schema": "tetra.v1.roadmap.proof-cases.v57"
            }),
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

    def test_v57_invalidates_exact_evidence_descendants_and_is_current(self):
        module = load_module()
        generation = module.load_generation(ROOT)
        successor = generation["invalidation"]["authority_successor_invalidation"]
        expected = descendants(generation["invalidation"], SOURCE_PHASE)
        self.assertEqual(successor["owner_task_id"], "V1-100")
        self.assertEqual(successor["source_phase_id"], SOURCE_PHASE)
        self.assertEqual(successor["next_ready_phase_id"], SOURCE_PHASE)
        self.assertEqual(successor["invalidated_phase_ids"], expected)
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
