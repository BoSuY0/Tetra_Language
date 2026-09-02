#!/usr/bin/env python3
"""Product Orchestration V113 P16 backfill phase authority checks."""

from __future__ import annotations

import copy
import hashlib
import importlib.util
import json
import os
from pathlib import Path
import stat
import subprocess
import sys
import tempfile
import unittest


ROOT = Path(__file__).resolve().parents[3]
MODULE = ROOT / "scripts/release/v1_0/product_orchestration_v113.py"
V112_MANIFEST = ROOT / "docs/contracts/release/v1-authority-manifest.v112.json"
V112_MANIFEST_SHA256 = (
    "8da3761823f82484775d738ad61aba9029bf53224eb7c24e54469a0539f45fac"
)
_MODULE = None
_GENERATION = None


def load_module():
    global _MODULE
    if _MODULE is not None:
        return _MODULE
    spec = importlib.util.spec_from_file_location(
        "product_orchestration_v113", MODULE
    )
    if spec is None or spec.loader is None:
        raise AssertionError("V113 P16 backfill phase renderer is absent")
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
        if row["task_id"] == "V1-077"
    )


def backfill_claim(generation):
    proof = next(
        row
        for row in generation["proof_modules"]["proof_contracts"]
        if row["task_id"] == "V1-077"
    )
    return next(
        row
        for row in proof["done_claims"]
        if row["output_locator_ids"] == [load_module().BACKFILL]
    )


class ProductOrchestrationV113Test(unittest.TestCase):
    def test_predecessor_is_exact(self):
        module = load_module()
        self.assertEqual(
            hashlib.sha256(V112_MANIFEST.read_bytes()).hexdigest(),
            V112_MANIFEST_SHA256,
        )
        module.validate_v112_snapshot(ROOT)

    def test_backfill_is_evidence_available_and_integration_owned(self):
        module = load_module()
        generation = load_generation()
        module.validate_generation(ROOT, generation)
        task = io_task(generation)
        path = next(row for row in task["paths"] if row["locator"] == module.BACKFILL)
        edge = next(
            row
            for row in task["command_output_edges"]
            if row["locator"] == module.BACKFILL
        )
        self.assertEqual(path["availability_phase"], "evidence")
        self.assertEqual(path["consumption_phase"], "evidence")
        self.assertEqual(edge["producer_command_id"], "V1-077.integration.0")

    def test_integration_argv_is_direct_and_digest_bound(self):
        module = load_module()
        task = io_task(load_generation())
        command = next(
            row for row in task["commands"] if row["id"] == "V1-077.integration.0"
        )
        self.assertEqual(command["argv"], module.INTEGRATION_ARGV)
        self.assertFalse(command["shell"])
        self.assertEqual(command["execution_phase"], "evidence")
        script = command["argv"][2]
        compile(script, "<v1-077-phase-correct-backfill>", "exec")
        for marker in (
            "tetra-evidence-envelope-v1\\0",
            "predecessor_path.read_bytes() != predecessor_raw",
            "os.O_EXCL",
            '"OPENAT2", "PREAD", "PWRITE", "FSYNC", "FSTAT", "CLOSE"',
        ):
            self.assertIn(marker, script)

    def test_backfill_script_writes_exact_rows_and_preserves_predecessor(self):
        module = load_module()
        with tempfile.TemporaryDirectory() as temporary:
            root = Path(temporary)
            fake_bin = root / "bin"
            fake_bin.mkdir()
            fake_go = fake_bin / "go"
            fake_go.write_text("#!/bin/sh\nexit 0\n", encoding="utf-8")
            fake_go.chmod(0o755)
            predecessor = {
                "abi_bindings": [{"id": "abi", "sha256": "1" * 64}],
                "argv": ["capture-task-evidence"],
                "decision_bindings": [
                    {"id": "decision", "sha256": "2" * 64}
                ],
                "envelope_root_sha256": "0" * 64,
                "environment_bindings": [
                    {"id": "environment", "sha256": "3" * 64}
                ],
                "nonclaims": ["not final release authority"],
                "outputs": [
                    {
                        "bytes_u64": "1",
                        "kind": "FILE",
                        "locator": module.PREDECESSOR,
                        "sha256": "4" * 64,
                    }
                ],
                "parent_evidence_sha256": [],
                "producer_identity": "V1-066E/producer",
                "profile_bindings": [
                    {"id": "profile", "sha256": "5" * 64}
                ],
                "raw_evidence_root_sha256": "6" * 64,
                "run_id": "v1-066e-test",
                "schema": "tetra.release.evidence-envelope.v1",
                "schema_bindings": [
                    {"id": "schema", "sha256": "7" * 64}
                ],
                "scoped_input_root_sha256": "8" * 64,
                "source_commit": "9" * 40,
                "source_tree_sha256": "a" * 64,
                "source_worktree_clean": True,
                "task_id": "V1-066E",
                "toolchain_bindings": [
                    {"id": "toolchain", "sha256": "b" * 64}
                ],
                "verdict": "PASS",
            }
            root_input = copy.deepcopy(predecessor)
            encoded_root = json.dumps(
                root_input,
                ensure_ascii=False,
                separators=(",", ":"),
                sort_keys=True,
            ).encode("utf-8")
            predecessor["envelope_root_sha256"] = hashlib.sha256(
                b"tetra-evidence-envelope-v1\0" + encoded_root
            ).hexdigest()
            predecessor_path = root / "predecessor.json"
            predecessor_raw = json.dumps(
                predecessor,
                ensure_ascii=False,
                separators=(",", ":"),
                sort_keys=True,
            ).encode("utf-8")
            predecessor_path.write_bytes(predecessor_raw)
            output_path = root / "backfill.json"
            contract = json.loads(
                (ROOT / module.FILESYSTEM_CONTRACT).read_bytes()
            )
            contract["structured_backfill"]["provisional_report"] = str(
                predecessor_path
            )
            contract["structured_backfill"]["backfill"] = str(output_path)
            contract_path = root / "filesystem-contract.json"
            contract_path.write_text(json.dumps(contract), encoding="utf-8")
            environment = dict(os.environ)
            environment["PATH"] = str(fake_bin) + os.pathsep + environment["PATH"]
            subprocess.run(
                [
                    sys.executable,
                    "-c",
                    module.BACKFILL_SCRIPT,
                    str(predecessor_path),
                    str(contract_path),
                    str(output_path),
                ],
                check=True,
                cwd=ROOT,
                env=environment,
            )
            output = json.loads(output_path.read_bytes())
            self.assertEqual(
                [row["operation"] for row in output["rows"]],
                ["OPENAT2", "PREAD", "PWRITE", "FSYNC", "FSTAT", "CLOSE"],
            )
            self.assertEqual(
                output["predecessor"]["sha256"],
                hashlib.sha256(predecessor_raw).hexdigest(),
            )
            self.assertEqual(predecessor_path.read_bytes(), predecessor_raw)
            self.assertEqual(stat.S_IMODE(output_path.stat().st_mode), 0o600)

    def test_implementation_producer_does_not_own_backfill(self):
        module = load_module()
        task = io_task(load_generation())
        outputs = {
            row["locator"]
            for row in task["command_output_edges"]
            if row["producer_command_id"]
            == "V1-077.implementation_producer.0"
        }
        self.assertNotIn(module.BACKFILL, outputs)

    def test_proof_and_evidence_bind_integration_producer(self):
        generation = load_generation()
        claim = backfill_claim(generation)
        self.assertEqual(claim["producer_command_ids"], ["V1-077.integration.0"])
        self.assertEqual(
            claim["predicate_parameters"]["producer_command_id"],
            "V1-077.integration.0",
        )
        evidence = next(
            row
            for row in generation["evidence"]["contracts"]
            if row["task_id"] == "V1-077"
        )
        requirement = next(
            row
            for row in evidence["task_specific_requirements"]
            if row["claim_id"] == claim["claim_id"]
        )
        self.assertEqual(
            requirement["ordered_command_ids"], ["V1-077.integration.0"]
        )

    def test_invalidation_contains_implementation_and_evidence(self):
        generation = load_generation()
        invalidated = generation["invalidation"][
            "authority_successor_invalidation"
        ]["invalidated_phase_ids"]
        self.assertIn("V1-077#implementation", invalidated)
        self.assertIn("V1-077#evidence", invalidated)
        self.assertIn("V1-078#implementation", invalidated)

    def test_phase_edge_and_script_mutations_fail_closed(self):
        module = load_module()
        mutations = []
        phase = load_generation()
        task = io_task(phase)
        next(row for row in task["paths"] if row["locator"] == module.BACKFILL)[
            "availability_phase"
        ] = "implementation"
        mutations.append(phase)
        edge = load_generation()
        task = io_task(edge)
        next(
            row
            for row in task["command_output_edges"]
            if row["locator"] == module.BACKFILL
        )["producer_command_id"] = "V1-077.implementation_producer.0"
        mutations.append(edge)
        script = load_generation()
        task = io_task(script)
        next(
            row for row in task["commands"] if row["id"] == "V1-077.integration.0"
        )["argv"][2] += "\n# mutated"
        mutations.append(script)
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
