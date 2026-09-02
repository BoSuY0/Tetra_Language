#!/usr/bin/env python3
"""Product Orchestration V26 product-mutation binding checks."""

from __future__ import annotations

import hashlib
import importlib.util
import json
from pathlib import Path
import subprocess
import sys
import unittest


ROOT = Path(__file__).resolve().parents[3]
MODULE = ROOT / "scripts/release/v1_0/product_orchestration_v26.py"
VALIDATOR = ROOT / "scripts/release/v1_0/validate-v1-roadmap-v26.py"
V25_MANIFEST = ROOT / "docs/contracts/release/v1-authority-manifest.v25.json"
V25_MANIFEST_SHA256 = (
    "d1d3451ab91584dfb00f85c758ff6f2e3692f612a76f934ed7c6e95ebacfb658"
)


def load_module():
    if not MODULE.is_file():
        raise AssertionError("V26 renderer is unavailable")
    spec = importlib.util.spec_from_file_location(
        "product_orchestration_v26", MODULE
    )
    if spec is None or spec.loader is None:
        raise AssertionError("V26 renderer is unavailable")
    module = importlib.util.module_from_spec(spec)
    sys.modules[spec.name] = module
    spec.loader.exec_module(module)
    return module


class ProductOrchestrationV26MutationBindingTest(unittest.TestCase):
    def test_v25_predecessor_bytes_are_immutable(self):
        self.assertEqual(
            hashlib.sha256(V25_MANIFEST.read_bytes()).hexdigest(),
            V25_MANIFEST_SHA256,
        )

    def test_v25_reproduces_missing_proof_input_and_stale_dispatch_hash(self):
        task_io = json.loads(
            (ROOT / "docs/contracts/release/v1-roadmap-task-io.v25.json").read_text()
        )
        evidence = json.loads(
            (
                ROOT
                / "docs/contracts/release/v1-roadmap-evidence-contracts.v24.json"
            ).read_text()
        )
        missing = 0
        for task in task_io["tasks"]:
            command = next(
                row for row in task["commands"]
                if row["class"] == "mutation_runner"
            )
            if "--proof-registry" not in command["argv"]:
                missing += 1
        stale = sum(
            row["validator_dispatch"]["pass_predicate"][
                "proof_contract_sha256"
            ]
            != row["proof_contract_ref"]["proof_contract_sha256"]
            for row in evidence["contracts"]
        )
        self.assertEqual(missing, 140)
        self.assertEqual(stale, 140)

    def test_v26_binds_full_proof_authority_to_every_product_runner(self):
        module = load_module()
        generation = module.load_generation(ROOT)
        module.validate_generation(ROOT, generation)
        proof_path = module.OUTPUT_ORDER[4]
        for task in generation["task_io"]["tasks"]:
            command = next(
                row for row in task["commands"]
                if row["class"] == "mutation_runner"
            )
            index = command["argv"].index("--proof-registry")
            self.assertEqual(command["argv"][index + 1], proof_path)
            self.assertEqual(command["id"], task["task_id"] + ".mutation_runner.0")
            self.assertEqual(command["argv"].count("--proof-registry"), 1)

    def test_v26_closes_evidence_dispatch_proof_hashes(self):
        module = load_module()
        generation = module.load_generation(ROOT)
        proofs = {
            row["task_id"]: row["proof_contract_sha256"]
            for row in generation["proof_modules"]["proof_contracts"]
        }
        self.assertEqual(len(proofs), 146)
        self.assertTrue(all(
            row["proof_contract_ref"]["proof_contract_sha256"]
            == proofs[row["task_id"]]
            == row["validator_dispatch"]["pass_predicate"][
                "proof_contract_sha256"
            ]
            for row in generation["evidence"]["contracts"]
        ))

    def test_v26_validator_and_renderer_are_current(self):
        for command in (
            [sys.executable, str(MODULE), "--check"],
            [sys.executable, str(VALIDATOR), "--check"],
        ):
            completed = subprocess.run(
                command,
                cwd=ROOT,
                check=False,
                text=True,
                capture_output=True,
            )
            self.assertEqual(
                completed.returncode,
                0,
                completed.stdout + completed.stderr,
            )

    def test_active_pointer_is_complete_and_published_last(self):
        module = load_module()
        self.assertEqual(module.ACTIVE_POINTER, module.OUTPUT_ORDER[-1])
        manifest = json.loads((ROOT / module.ACTIVE_POINTER).read_text())
        self.assertEqual(manifest["manifest_version"], 26)
        self.assertEqual(manifest["generation"], "product-orchestration-v26")
        self.assertEqual(manifest["predecessor"]["path"], module.V25_POINTER)
        self.assertEqual(
            manifest["predecessor"]["sha256"], V25_MANIFEST_SHA256
        )


if __name__ == "__main__":
    unittest.main()
