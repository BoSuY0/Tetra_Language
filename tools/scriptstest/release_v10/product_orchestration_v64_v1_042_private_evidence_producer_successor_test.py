#!/usr/bin/env python3
"""Product Orchestration V64 V1-042 private evidence successor checks."""

from __future__ import annotations

import copy
import hashlib
import importlib.util
import json
import os
from pathlib import Path
import subprocess
import sys
import tempfile
import unittest


ROOT = Path(__file__).resolve().parents[3]
MODULE = ROOT / "scripts/release/v1_0/product_orchestration_v64.py"
VALIDATOR = ROOT / "scripts/release/v1_0/validate-v1-roadmap-v64.py"
V63_TASK_IO = ROOT / "docs/contracts/release/v1-roadmap-task-io.v63.json"
V63_PROOF = ROOT / "docs/contracts/release/v1-roadmap-proof-modules.v63.json"
V63_EVIDENCE = ROOT / "docs/contracts/release/v1-roadmap-evidence-contracts.v62.json"
V63_MANIFEST = ROOT / "docs/contracts/release/v1-authority-manifest.v63.json"
V63_MANIFEST_SHA256 = (
    "064dfedcd3ac54ec1495aeaa2fabf5a12f5c5e86cb45b3857c09f2ca6b1e3534"
)
TASK_ID = "V1-042"
SOURCE_PHASE = "V1-042#implementation"
IMPLEMENTATION_PRODUCER = "V1-042.implementation_producer.0"
EVIDENCE_PRODUCER = "V1-042.producer.0"
PUBLIC_REPORT = "reports/v1_0/kernel/memrt-binding.json"
PRIVATE_REPORT = "reports/v1_0/kernel/memrt-teardown-private.json"


def load_module():
    spec = importlib.util.spec_from_file_location("product_orchestration_v64", MODULE)
    if spec is None or spec.loader is None:
        raise AssertionError("V64 renderer is unavailable")
    module = importlib.util.module_from_spec(spec)
    sys.modules[spec.name] = module
    spec.loader.exec_module(module)
    return module


def io_task(container, task_id=TASK_ID):
    return next(row for row in container["tasks"] if row["task_id"] == task_id)


def proof_contract(container):
    return next(row for row in container["proof_contracts"] if row["task_id"] == TASK_ID)


def evidence_contract(container):
    return next(row for row in container["contracts"] if row["task_id"] == TASK_ID)


def output_claim(proof, locator):
    return next(
        row
        for row in proof["done_claims"]
        if row["claim_kind"] == "DECLARED_OUTPUT"
        and row["output_locator_ids"] == [locator]
    )


def artifact_requirement(evidence, locator):
    return next(
        row
        for row in evidence["task_specific_requirements"]
        if row["artifact_validators"]
        and row["artifact_validators"][0]["locator"] == locator
    )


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


def execute_task(version):
    with tempfile.TemporaryDirectory(
        prefix="v1-042-v64-controller-", dir=ROOT.parent
    ) as temporary:
        environment = os.environ.copy()
        environment["GOCACHE"] = str(ROOT / ".cache" / "go-build-v1-042-v64-controller")
        command = [
            "go", "run", "-buildvcs=false", "./tools/cmd/v1-roadmap-exec",
            "execute-task", "--task", TASK_ID,
            "--graph", f"docs/contracts/release/v1-roadmap-task-graph.v{version}.json",
            "--task-io", f"docs/contracts/release/v1-roadmap-task-io.v{version}.json",
            "--proof-registry",
            f"docs/contracts/release/v1-roadmap-proof-modules.v{version}.json",
            "--private-stage", str(Path(temporary) / "private-stage"),
        ]
        return subprocess.run(
            command, cwd=ROOT, env=environment, check=False,
            text=True, capture_output=True,
        )


class ProductOrchestrationV64V1042PrivateEvidenceProducerSuccessorTest(
    unittest.TestCase
):
    def test_v63_is_immutable_and_reproduces_the_live_ownership_defect(self):
        self.assertEqual(
            hashlib.sha256(V63_MANIFEST.read_bytes()).hexdigest(),
            V63_MANIFEST_SHA256,
        )
        task_io = json.loads(V63_TASK_IO.read_text(encoding="utf-8"))
        task = io_task(task_io)
        paths = {row["locator"]: row for row in task["paths"]}
        edges = {
            row["locator"]: row["producer_command_id"]
            for row in task["command_output_edges"]
        }
        self.assertEqual(paths[PRIVATE_REPORT]["availability_phase"], "evidence")
        self.assertEqual(paths[PRIVATE_REPORT]["consumption_phase"], "evidence")
        self.assertEqual(edges[PRIVATE_REPORT], IMPLEMENTATION_PRODUCER)
        proof = proof_contract(json.loads(V63_PROOF.read_text(encoding="utf-8")))
        evidence = evidence_contract(
            json.loads(V63_EVIDENCE.read_text(encoding="utf-8"))
        )
        self.assertEqual(
            output_claim(proof, PRIVATE_REPORT)["producer_command_ids"],
            [IMPLEMENTATION_PRODUCER],
        )
        self.assertEqual(
            artifact_requirement(evidence, PRIVATE_REPORT)["ordered_command_ids"],
            [IMPLEMENTATION_PRODUCER],
        )
        completed = execute_task(63)
        self.assertNotEqual(completed.returncode, 0)
        self.assertIn(
            f'implementation output edge "{PRIVATE_REPORT}" '
            "lacks a task-owned writable path",
            completed.stdout + completed.stderr,
        )

    def test_v64_keeps_both_reports_evidence_only_and_producer_bound(self):
        module = load_module()
        generation = module.load_generation(ROOT)
        module.validate_generation(ROOT, generation)
        task = io_task(generation["task_io"])
        paths = {row["locator"]: row for row in task["paths"]}
        edges = {
            row["locator"]: row["producer_command_id"]
            for row in task["command_output_edges"]
        }
        catalog = {
            row["locator"]: row
            for row in generation["local_output_catalog"]["rows"]
            if row["task_id"] == TASK_ID
        }
        proof = proof_contract(generation["proof_modules"])
        evidence = evidence_contract(generation["evidence"])
        for locator in (PUBLIC_REPORT, PRIVATE_REPORT):
            self.assertEqual(paths[locator]["availability_phase"], "evidence")
            self.assertEqual(paths[locator]["consumption_phase"], "evidence")
            self.assertEqual(paths[locator]["output_owner"], TASK_ID)
            self.assertEqual(edges[locator], EVIDENCE_PRODUCER)
            self.assertEqual(catalog[locator]["availability_phase"], "evidence")
            claim = output_claim(proof, locator)
            requirement = artifact_requirement(evidence, locator)
            self.assertEqual(claim["producer_command_ids"], [EVIDENCE_PRODUCER])
            self.assertEqual(
                claim["predicate_parameters"]["producer_command_id"],
                EVIDENCE_PRODUCER,
            )
            self.assertEqual(requirement["ordered_command_ids"], [EVIDENCE_PRODUCER])
            self.assertEqual(
                requirement["pass_predicate"]["predicate_parameters"][
                    "producer_command_id"
                ],
                EVIDENCE_PRODUCER,
            )

    def test_v64_rejects_report_phase_edge_claim_and_requirement_drift(self):
        module = load_module()
        generation = module.load_generation(ROOT)
        mutations = (
            lambda value: next(
                row for row in io_task(value["task_io"])["paths"]
                if row["locator"] == PRIVATE_REPORT
            ).update({"availability_phase": "implementation"}),
            lambda value: next(
                row for row in io_task(value["task_io"])["command_output_edges"]
                if row["locator"] == PRIVATE_REPORT
            ).update({"producer_command_id": IMPLEMENTATION_PRODUCER}),
            lambda value: output_claim(
                proof_contract(value["proof_modules"]), PRIVATE_REPORT
            ).update({"producer_command_ids": [IMPLEMENTATION_PRODUCER]}),
            lambda value: artifact_requirement(
                evidence_contract(value["evidence"]), PRIVATE_REPORT
            ).update({"ordered_command_ids": [IMPLEMENTATION_PRODUCER]}),
        )
        for mutate in mutations:
            broken = copy.deepcopy(generation)
            mutate(broken)
            with self.assertRaises(module.ValidationFailure):
                module.validate_generation(ROOT, broken)

    def test_v64_controller_passes_implementation_output_ownership_preflight(self):
        completed = execute_task(64)
        combined = completed.stdout + completed.stderr
        self.assertNotIn("lacks a task-owned writable path", combined)

    def test_v64_invalidates_exactly_v1_042_descendants(self):
        module = load_module()
        generation = module.load_generation(ROOT)
        invalidation = generation["invalidation"]
        successor = invalidation["authority_successor_invalidation"]
        expected = descendants(invalidation, SOURCE_PHASE)
        self.assertEqual(successor["owner_task_id"], "V1-100")
        self.assertEqual(successor["source_phase_id"], SOURCE_PHASE)
        self.assertEqual(successor["next_ready_phase_id"], SOURCE_PHASE)
        self.assertEqual(successor["invalidated_phase_ids"], expected)
        self.assertEqual(successor["invalidated_phase_count"], len(expected))
        for retained in (
            "V1-023I#implementation",
            "V1-032R#implementation",
            "V1-040#implementation",
            "V1-041#implementation",
            "V1-076A#implementation",
        ):
            self.assertNotIn(retained, expected)

    def test_v64_renderer_validator_and_pointer_are_current(self):
        module = load_module()
        self.assertEqual(module.ACTIVE_POINTER, module.OUTPUT_ORDER[-1])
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
        manifest = json.loads(
            (ROOT / "docs/contracts/release/v1-authority-manifest.v64.json")
            .read_text(encoding="utf-8")
        )
        self.assertTrue(manifest["active"])
        self.assertEqual(manifest["manifest_version"], 64)
        self.assertEqual(manifest["predecessor"]["path"], module.V63_POINTER)
        self.assertEqual(manifest["predecessor"]["sha256"], V63_MANIFEST_SHA256)


if __name__ == "__main__":
    unittest.main()
