#!/usr/bin/env python3
"""Product Orchestration V46 V1-076A producer-phase successor checks."""

from __future__ import annotations

import copy
import hashlib
import importlib.util
import json
from pathlib import Path
import subprocess
import tempfile
import unittest


ROOT = Path(__file__).resolve().parents[3]
V45_MANIFEST = ROOT / "docs/contracts/release/v1-authority-manifest.v45.json"
V45_MANIFEST_SHA256 = (
    "517180a1ffc7fcae91ad29e1f9afcd57a7f7ee5e7f778afe88aceeccf4bcd13f"
)
MODULE = ROOT / "scripts/release/v1_0/product_orchestration_v46.py"
VALIDATOR = ROOT / "scripts/release/v1_0/validate-v1-roadmap-v46.py"
TASK_ID = "V1-076A"
IMPLEMENTATION_PRODUCER = "V1-076A.implementation_producer.0"
GENERATOR_PRODUCER = "V1-076A.tdd.1"
SOURCE_PHASE = "V1-076A#implementation"

IMPLEMENTATION_LOCATORS = {
    "compiler/internal/surfacetextabi",
    "compiler/internal/surfacetextabi/generate.go",
    "compiler/internal/surfacetextabi/generate_test.go",
    "tools/cmd/generate-surface-text-v1",
    "tools/cmd/generate-surface-text-v1/main.go",
    "tools/cmd/generate-surface-text-v1/main_test.go",
    "tools/cmd/validate-surface-text-inputs",
    "tools/cmd/validate-surface-text-inputs/main.go",
}

GENERATOR_LOCATORS = {
    "compiler/internal/runtimeabi/surface_text_v1.go",
    "compiler/internal/surfaceassets/text",
    "compiler/internal/surfaceassets/text/dejavu_sans_v1.ttf",
    "compiler/internal/surfaceassets/text/text-profile.v1.json",
    "compiler/internal/surfaceassets/text/unicode17_v1.bin",
    "compiler/tests/surface/testdata/text_v1",
    "compiler/tests/surface/testdata/text_v1/manifest.v1.json",
    "compiler/tests/surface/testdata/text_v1/oracle.v1.bin",
    "docs/contracts/surface/a11-text-ime-environment-profile.v1.json",
    "docs/contracts/surface/text-editing-physical-abi.v1.json",
    "docs/contracts/surface/web-semantic-mirror-physical-abi.v1.json",
}


def load_module():
    if not MODULE.is_file():
        raise AssertionError("V46 renderer is unavailable")
    spec = importlib.util.spec_from_file_location(
        "product_orchestration_v46", MODULE
    )
    if spec is None or spec.loader is None:
        raise AssertionError("V46 renderer is unavailable")
    module = importlib.util.module_from_spec(spec)
    spec.loader.exec_module(module)
    return module


def task(container):
    return next(row for row in container["tasks"] if row["task_id"] == TASK_ID)


def proof(container):
    return next(
        row for row in container["proof_contracts"]
        if row["task_id"] == TASK_ID
    )


def evidence(container):
    return next(
        row for row in container["contracts"] if row["task_id"] == TASK_ID
    )


def descendants(nodes, edges, order, source):
    adjacency = {}
    for edge in edges:
        adjacency.setdefault(edge["source"], []).append(edge["target"])
    seen = {source}
    stack = [source]
    while stack:
        current = stack.pop()
        for target in adjacency.get(current, []):
            if target not in seen:
                seen.add(target)
                stack.append(target)
    return [node for node in order if node in seen]


class ProductOrchestrationV46V1076AGenerationSuccessorTest(unittest.TestCase):
    def test_v45_predecessor_bytes_are_immutable(self):
        self.assertEqual(
            hashlib.sha256(V45_MANIFEST.read_bytes()).hexdigest(),
            V45_MANIFEST_SHA256,
        )

    def test_v45_reproduces_live_implementation_edge_rejection(self):
        executable = ROOT / ".cache/v1-roadmap-exec-v45"
        self.assertTrue(executable.is_file())
        with tempfile.TemporaryDirectory(prefix="tetra-v46-red-") as directory:
            completed = subprocess.run(
                [
                    str(executable),
                    "execute-task",
                    "--task", TASK_ID,
                    "--graph", "docs/contracts/release/v1-roadmap-task-graph.v45.json",
                    "--task-io", "docs/contracts/release/v1-roadmap-task-io.v45.json",
                    "--proof-registry", "docs/contracts/release/v1-roadmap-proof-modules.v45.json",
                    "--private-stage", str(Path(directory) / "stage"),
                ],
                cwd=ROOT,
                check=False,
                text=True,
                capture_output=True,
            )
        self.assertNotEqual(completed.returncode, 0)
        self.assertIn(
            'implementation output edge "compiler/internal/runtimeabi/surface_text_v1.go" '
            "lacks a task-owned writable path",
            completed.stderr,
        )

    def test_v45_misbinds_generator_outputs_to_implementation(self):
        task_io = json.loads(
            (ROOT / "docs/contracts/release/v1-roadmap-task-io.v45.json")
            .read_text(encoding="utf-8")
        )
        row = task(task_io)
        paths = {item["locator"]: item for item in row["paths"]}
        edges = {item["locator"]: item for item in row["command_output_edges"]}
        self.assertEqual(
            {
                locator for locator in GENERATOR_LOCATORS
                if paths[locator]["availability_phase"] != "implementation"
                and edges[locator]["producer_command_id"] == IMPLEMENTATION_PRODUCER
            },
            GENERATOR_LOCATORS
            - {
                "compiler/internal/surfaceassets/text",
                "compiler/tests/surface/testdata/text_v1",
            },
        )
        self.assertTrue(
            all(
                edges[locator]["producer_command_id"] == IMPLEMENTATION_PRODUCER
                for locator in GENERATOR_LOCATORS
            )
        )

    def test_v46_separates_source_and_generator_producers(self):
        module = load_module()
        generation = module.load_generation(ROOT)
        module.validate_generation(ROOT, generation)
        row = task(generation["task_io"])
        paths = {item["locator"]: item for item in row["paths"]}
        edges = {item["locator"]: item for item in row["command_output_edges"]}
        catalog = {
            item["locator"]: item
            for item in generation["local_output_catalog"]["rows"]
            if item["task_id"] == TASK_ID
        }
        for locator in IMPLEMENTATION_LOCATORS:
            self.assertEqual(paths[locator]["availability_phase"], "implementation")
            self.assertEqual(paths[locator]["consumption_phase"], "implementation")
            self.assertEqual(edges[locator]["producer_command_id"], IMPLEMENTATION_PRODUCER)
            self.assertEqual(catalog[locator]["availability_phase"], "implementation")
        for locator in GENERATOR_LOCATORS:
            self.assertEqual(paths[locator]["availability_phase"], "evidence")
            self.assertEqual(paths[locator]["consumption_phase"], "evidence")
            self.assertEqual(edges[locator]["producer_command_id"], GENERATOR_PRODUCER)
            self.assertEqual(catalog[locator]["availability_phase"], "evidence")

    def test_v46_repairs_proof_and_evidence_producer_closure(self):
        module = load_module()
        generation = module.load_generation(ROOT)
        contract = proof(generation["proof_modules"])
        claims = {
            row["predicate_parameters"].get("locator"): row
            for row in contract["done_claims"]
            if row["claim_kind"] == "DECLARED_OUTPUT"
        }
        requirements = {
            row["claim_id"]: row
            for row in evidence(generation["evidence"])["task_specific_requirements"]
        }
        for locator in GENERATOR_LOCATORS:
            claim = claims[locator]
            self.assertEqual(claim["producer_command_ids"], [GENERATOR_PRODUCER])
            self.assertEqual(
                claim["predicate_parameters"]["producer_command_id"],
                GENERATOR_PRODUCER,
            )
            requirement = requirements[claim["claim_id"]]
            self.assertEqual(requirement["ordered_command_ids"], [GENERATOR_PRODUCER])
            self.assertEqual(
                requirement["pass_predicate"]["predicate_parameters"][
                    "producer_command_id"
                ],
                GENERATOR_PRODUCER,
            )

    def test_v46_validator_rejects_producer_or_phase_regression(self):
        module = load_module()
        generation = module.load_generation(ROOT)
        for mutation in ("producer", "phase"):
            candidate = copy.deepcopy(generation)
            row = task(candidate["task_io"])
            if mutation == "producer":
                next(
                    item for item in row["command_output_edges"]
                    if item["locator"] == "compiler/internal/runtimeabi/surface_text_v1.go"
                )["producer_command_id"] = IMPLEMENTATION_PRODUCER
            else:
                next(
                    item for item in row["paths"]
                    if item["locator"] == "compiler/internal/surfaceassets/text"
                )["availability_phase"] = "implementation"
            with self.assertRaises(module.ValidationFailure):
                module.validate_generation(ROOT, candidate)

    def test_v46_invalidates_exact_v1_076a_descendants(self):
        module = load_module()
        generation = module.load_generation(ROOT)
        nodes, edges, order = module._PHASE_PROJECTION(generation["task_graph"])
        expected = descendants(nodes, edges, order, SOURCE_PHASE)
        successor = generation["invalidation"]["authority_successor_invalidation"]
        self.assertEqual(successor["source_phase_id"], SOURCE_PHASE)
        self.assertEqual(successor["next_ready_phase_id"], SOURCE_PHASE)
        self.assertEqual(successor["invalidated_phase_ids"], expected)
        self.assertEqual(successor["invalidated_phase_count"], len(expected))

    def test_v46_renderer_and_validator_are_current(self):
        module = load_module()
        self.assertEqual(module.run(ROOT, write=False)["status"], "current")
        completed = subprocess.run(
            ["python3", str(VALIDATOR), "--check"],
            cwd=ROOT,
            check=False,
            text=True,
            capture_output=True,
        )
        self.assertEqual(completed.returncode, 0, completed.stderr)
        report = json.loads(completed.stdout)
        self.assertEqual(report["status"], "PASS")
        self.assertEqual(report["repository_local_phase_ids"], [SOURCE_PHASE])
        self.assertEqual(report["proof_ref_mismatch_count"], 0)


if __name__ == "__main__":
    unittest.main()
