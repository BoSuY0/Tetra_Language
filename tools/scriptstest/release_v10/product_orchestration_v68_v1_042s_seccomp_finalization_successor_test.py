#!/usr/bin/env python3
"""Product Orchestration V68 V1-042S seccomp finalization checks."""

from __future__ import annotations

import copy
import hashlib
import importlib.util
import json
from pathlib import Path
import sys
import unittest


ROOT = Path(__file__).resolve().parents[3]
MODULE = ROOT / "scripts/release/v1_0/product_orchestration_v68.py"
V67_MANIFEST = ROOT / "docs/contracts/release/v1-authority-manifest.v67.json"
V67_MANIFEST_SHA256 = (
    "586b08406d622f453d8a009d7e275bfe53052c949967febd77197be02d43998b"
)
TASK_ID = "V1-042S"
SYMBOLIC_RECEIPT = (
    "reports/v1_0/security/"
    "control-seal-seccomp-symbolic-compiler-contract.v2.json"
)
PRODUCTION_RECEIPT = (
    "reports/v1_0/security/control-seal-seccomp-compiler-contract.v2.json"
)
FINAL_RECEIPT = "reports/v1_0/kernel/control-seal-seccomp-final.v1.json"
MANIFEST = "docs/contracts/release/control-seal-seccomp-callsite-manifest.v1.json"
TEMPLATE = "docs/contracts/release/control-seal-seccomp-policy-template.v3.json"
OBJECTS = "reports/v1_0/security/seccomp-objects-v2"
RESOLVED = "reports/v1_0/kernel"
CANDIDATE = (
    RESOLVED + "/control-seal-seccomp-candidate-resolved-policy.v3.json"
)
WORKER = RESOLVED + "/control-seal-seccomp-worker-resolved-policy.v3.json"
CONTROLLER = (
    RESOLVED + "/control-seal-seccomp-controller-resolved-policy.v3.json"
)
SUCCESSOR = (
    "docs/architecture/"
    "control_seal_seccomp_production_finalization_successor_v1.md"
)


def load_module():
    if not MODULE.is_file():
        raise AssertionError("V68 seccomp finalization renderer is unavailable")
    spec = importlib.util.spec_from_file_location("product_orchestration_v68", MODULE)
    if spec is None or spec.loader is None:
        raise AssertionError("V68 seccomp finalization renderer is unavailable")
    module = importlib.util.module_from_spec(spec)
    sys.modules[spec.name] = module
    spec.loader.exec_module(module)
    return module


def io_task(container):
    return next(row for row in container["tasks"] if row["task_id"] == TASK_ID)


def graph_task(container):
    return next(row for row in container["tasks"] if row["id"] == TASK_ID)


def command(task, command_id):
    return next(row for row in task["commands"] if row["id"] == command_id)


def option_value(argv, option):
    return argv[argv.index(option) + 1]


class ProductOrchestrationV68V1042SSeccompFinalizationTest(unittest.TestCase):
    def test_v67_is_immutable_and_its_evidence_chain_is_impossible(self):
        self.assertEqual(
            hashlib.sha256(V67_MANIFEST.read_bytes()).hexdigest(),
            V67_MANIFEST_SHA256,
        )
        task_io = json.loads(
            (ROOT / "docs/contracts/release/v1-roadmap-task-io.v67.json").read_text(
                encoding="utf-8"
            )
        )
        task = io_task(task_io)
        compile_argv = command(task, f"{TASK_ID}.tdd.4")["argv"]
        final_argv = command(task, f"{TASK_ID}.tdd.6")["argv"]
        self.assertEqual(
            option_value(compile_argv, "--receipt"), PRODUCTION_RECEIPT
        )
        self.assertEqual(
            option_value(final_argv, "--compiler-receipt"), PRODUCTION_RECEIPT
        )
        compiler_source = (
            ROOT / "tools/cmd/compile-seccomp-policy/main.go"
        ).read_text(encoding="utf-8")
        verifier_source = (
            ROOT / "scripts/release/v1_0/verify-seccomp-program-v2.py"
        ).read_text(encoding="utf-8")
        self.assertIn('Status:       "COMPILED"', compiler_source)
        self.assertIn('EvidenceMode: "SYMBOLIC_COMPILE_ONLY"', compiler_source)
        self.assertIn('receipt["status"] != "PASS"', verifier_source)
        self.assertIn(
            'receipt["evidence_mode"] != "REAL_PINNED_KERNEL"', verifier_source
        )
        self.assertNotIn(
            "finalize",
            [row["argv"][4] for row in task["commands"] if len(row["argv"]) > 4],
        )

    def test_v68_adds_one_explicit_non_overwriting_finalization_transaction(self):
        module = load_module()
        generation = module.load_generation(ROOT)
        module.validate_generation(ROOT, generation)
        task = io_task(generation["task_io"])
        paths = {row["locator"]: row for row in task["paths"]}
        edges = {
            row["locator"]: row["producer_command_id"]
            for row in task["command_output_edges"]
        }

        compile_argv = command(task, f"{TASK_ID}.tdd.4")["argv"]
        resolve_argv = command(task, f"{TASK_ID}.tdd.5")["argv"]
        finalize_argv = command(task, f"{TASK_ID}.tdd.6")["argv"]
        verify_argv = command(task, f"{TASK_ID}.tdd.7")["argv"]

        self.assertEqual(option_value(compile_argv, "--receipt"), SYMBOLIC_RECEIPT)
        self.assertEqual(compile_argv[4], "compile")
        self.assertEqual(resolve_argv[4], "resolve")
        self.assertEqual(finalize_argv[4], "finalize")
        self.assertEqual(option_value(finalize_argv, "--template"), TEMPLATE)
        self.assertEqual(
            option_value(finalize_argv, "--callsite-manifest"), MANIFEST
        )
        self.assertEqual(option_value(finalize_argv, "--object-dir"), OBJECTS)
        self.assertEqual(option_value(finalize_argv, "--candidate"), CANDIDATE)
        self.assertEqual(option_value(finalize_argv, "--worker"), WORKER)
        self.assertEqual(option_value(finalize_argv, "--controller"), CONTROLLER)
        self.assertNotIn("--resolved-dir", finalize_argv)
        self.assertEqual(
            option_value(finalize_argv, "--symbolic-receipt"), SYMBOLIC_RECEIPT
        )
        self.assertEqual(
            option_value(finalize_argv, "--receipt"), PRODUCTION_RECEIPT
        )
        self.assertEqual(
            option_value(verify_argv, "--compiler-receipt"), PRODUCTION_RECEIPT
        )
        self.assertEqual(option_value(verify_argv, "--output"), FINAL_RECEIPT)

        self.assertEqual(edges[SYMBOLIC_RECEIPT], f"{TASK_ID}.tdd.4")
        self.assertEqual(edges[OBJECTS], f"{TASK_ID}.tdd.4")
        self.assertEqual(edges[PRODUCTION_RECEIPT], f"{TASK_ID}.tdd.6")
        self.assertEqual(edges[FINAL_RECEIPT], f"{TASK_ID}.tdd.7")
        for locator in (SYMBOLIC_RECEIPT, PRODUCTION_RECEIPT, FINAL_RECEIPT):
            self.assertEqual(paths[locator]["availability_phase"], "evidence")
            self.assertEqual(paths[locator]["output_owner"], TASK_ID)

        detail = graph_task(generation["task_graph"])["authored_task_detail"]
        self.assertIn("E:" + SUCCESSOR, detail["files"])
        self.assertIn("G:" + SYMBOLIC_RECEIPT, detail["files"])
        self.assertIn("G:" + PRODUCTION_RECEIPT, detail["files"])
        self.assertIn("G:" + FINAL_RECEIPT, detail["files"])
        self.assertIn("explicit finalization", detail["implement"][2])
        self.assertIn("symbolic compiler receipt as production", detail["forbidden"])

    def test_v68_recomputes_all_dependent_authority_projections(self):
        module = load_module()
        generation = module.load_generation(ROOT)
        module.validate_generation(ROOT, generation)
        task = io_task(generation["task_io"])
        expected = {
            SYMBOLIC_RECEIPT: f"{TASK_ID}.tdd.4",
            OBJECTS: f"{TASK_ID}.tdd.4",
            PRODUCTION_RECEIPT: f"{TASK_ID}.tdd.6",
            FINAL_RECEIPT: f"{TASK_ID}.tdd.7",
        }
        proof = next(
            row
            for row in generation["proof_modules"]["proof_contracts"]
            if row["task_id"] == TASK_ID
        )
        claims = {
            row["output_locator_ids"][0]: row
            for row in proof["done_claims"]
            if row["claim_kind"] == "DECLARED_OUTPUT"
        }
        for locator, producer in expected.items():
            self.assertEqual(claims[locator]["producer_command_ids"], [producer])
            self.assertEqual(
                claims[locator]["predicate_parameters"]["producer_command_id"],
                producer,
            )
        catalog = {
            (row["task_id"], row["locator"]): row
            for row in generation["local_output_catalog"]["rows"]
        }
        for locator in expected:
            self.assertEqual(catalog[(TASK_ID, locator)]["task_id"], TASK_ID)
        successor = generation["invalidation"]["authority_successor_invalidation"]
        self.assertEqual(
            successor["source_phase_id"], "V1-042S#implementation"
        )
        self.assertIn(
            "V1_042S_SYMBOLIC_RECEIPT_CONSUMED_AS_PRODUCTION",
            successor["observed_failure_codes"],
        )

    def test_v68_rejects_a_finalizer_that_overwrites_the_symbolic_receipt(self):
        module = load_module()
        generation = module.load_generation(ROOT)
        broken = copy.deepcopy(generation)
        task = io_task(broken["task_io"])
        finalize_argv = command(task, f"{TASK_ID}.tdd.6")["argv"]
        receipt_index = finalize_argv.index("--receipt") + 1
        finalize_argv[receipt_index] = SYMBOLIC_RECEIPT
        with self.assertRaises(module.ValidationFailure):
            module.validate_generation(ROOT, broken)

    def test_v68_rejects_hidden_policy_input_or_final_verifier_reordering(self):
        module = load_module()
        generation = module.load_generation(ROOT)

        hidden_input = copy.deepcopy(generation)
        task = io_task(hidden_input["task_io"])
        finalize_argv = command(task, f"{TASK_ID}.tdd.6")["argv"]
        candidate_index = finalize_argv.index("--candidate")
        del finalize_argv[candidate_index : candidate_index + 2]
        with self.assertRaises(module.ValidationFailure):
            module.validate_generation(ROOT, hidden_input)

        reordered = copy.deepcopy(generation)
        task = io_task(reordered["task_io"])
        tdd6_index = next(
            index
            for index, row in enumerate(task["commands"])
            if row["id"] == f"{TASK_ID}.tdd.6"
        )
        tdd7_index = next(
            index
            for index, row in enumerate(task["commands"])
            if row["id"] == f"{TASK_ID}.tdd.7"
        )
        task["commands"][tdd6_index], task["commands"][tdd7_index] = (
            task["commands"][tdd7_index],
            task["commands"][tdd6_index],
        )
        with self.assertRaises(module.ValidationFailure):
            module.validate_generation(ROOT, reordered)


if __name__ == "__main__":
    unittest.main()
