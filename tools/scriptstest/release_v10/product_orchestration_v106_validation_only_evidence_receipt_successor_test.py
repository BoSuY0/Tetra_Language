#!/usr/bin/env python3
"""Product Orchestration V106 validation-only receipt successor checks."""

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
MODULE = ROOT / "scripts/release/v1_0/product_orchestration_v106.py"
VALIDATOR = ROOT / "scripts/release/v1_0/validate-v1-roadmap-v106.py"
V105_MANIFEST = ROOT / "docs/contracts/release/v1-authority-manifest.v105.json"
V105_MANIFEST_SHA256 = (
    "2bdd428e77e06a4d46beadca4a0d4243a11b391d16c10e85f3e56d163c0b8e3b"
)
_MODULE = None
_GENERATION = None
_OUTPUTS = None


def load_module():
    global _MODULE
    if _MODULE is not None:
        return _MODULE
    spec = importlib.util.spec_from_file_location(
        "product_orchestration_v106_test",
        MODULE,
    )
    if spec is None or spec.loader is None:
        raise AssertionError("V106 validation receipt renderer is absent")
    module = importlib.util.module_from_spec(spec)
    sys.modules[spec.name] = module
    spec.loader.exec_module(module)
    _MODULE = module
    return module


def build_generation():
    global _GENERATION
    if _GENERATION is None:
        _GENERATION = load_module()._build_generation(ROOT)
    return _GENERATION


def render_outputs():
    global _OUTPUTS
    if _OUTPUTS is None:
        _OUTPUTS = load_module()._render_outputs(ROOT)
    return _OUTPUTS


def git_paths(*arguments: str) -> set[str]:
    completed = subprocess.run(
        ["git", *arguments],
        cwd=ROOT,
        check=True,
        text=True,
        capture_output=True,
    )
    return {line for line in completed.stdout.splitlines() if line}


class ProductOrchestrationV106ValidationOnlyEvidenceReceiptSuccessorTest(
    unittest.TestCase
):
    def test_v105_is_the_exact_immutable_predecessor(self):
        module = load_module()
        self.assertEqual(
            hashlib.sha256(V105_MANIFEST.read_bytes()).hexdigest(),
            V105_MANIFEST_SHA256,
        )
        module.validate_v105_snapshot(ROOT)

    def test_v106_binds_the_complete_successor_source_delta(self):
        module = load_module()
        module._validate_source_inventory(ROOT)
        expected = git_paths(
            "diff",
            "--name-only",
            module.PREDECESSOR_SOURCE_COMMIT,
            "--",
        )
        expected.update(git_paths("ls-files", "--others", "--exclude-standard"))
        expected.add(module.V105_POINTER)
        expected.difference_update(module.OUTPUT_ORDER)
        self.assertEqual(set(module.SOURCE_PATHS), expected)
        self.assertEqual(len(module.SOURCE_PATHS), len(set(module.SOURCE_PATHS)))

    def test_v106_repairs_each_envelope_only_contract_without_weakening_v1(self):
        module = load_module()
        generation = build_generation()
        module.validate_generation(ROOT, generation)
        catalog = {
            (row["task_id"], row["locator"]): row
            for row in generation["local_output_catalog"]["rows"]
        }
        for task_id in module.REPAIRED_TASK_IDS:
            receipt = module.VALIDATION_RECEIPT_LOCATORS[task_id]
            schema_id = module._task_domain_json_schema_id(task_id, receipt)
            task = module._io_task(generation["task_io"], task_id)
            evidence = module._evidence_contract(generation["evidence"], task_id)
            proof = module._proof_contract(generation["proof_modules"], task_id)
            artifacts = {
                row["locator"]: row
                for row in evidence["validator_dispatch"]["artifact_contracts"]
            }
            claims = {
                row["output_locator_ids"][0]: row
                for row in proof["done_claims"]
                if row["claim_kind"] == "DECLARED_OUTPUT"
            }
            self.assertIn(receipt, task["declared_output_locators"])
            self.assertEqual(artifacts[receipt]["content_contract_kind"], "JSON")
            self.assertEqual(artifacts[receipt]["schema_id"], schema_id)
            self.assertEqual(
                artifacts[receipt]["predicate_module_id"],
                "DECLARED_JSON_OUTPUT_V1",
            )
            self.assertEqual(
                claims[receipt]["producer_command_ids"],
                [f"{task_id}.producer.0"],
            )
            self.assertEqual(catalog[(task_id, receipt)]["schema_id"], schema_id)
            envelope = artifacts[evidence["evidence_artifact"]]
            self.assertEqual(
                envelope["content_contract_kind"],
                "EVIDENCE_ENVELOPE",
            )
            self.assertEqual(
                evidence["envelope_schema"],
                "tetra.release.evidence-envelope.v1",
            )

    def test_v106_rejects_validation_receipt_schema_mutation(self):
        module = load_module()
        generation = copy.deepcopy(build_generation())
        task_id = module.REPAIRED_TASK_IDS[0]
        receipt = module.VALIDATION_RECEIPT_LOCATORS[task_id]
        evidence = module._evidence_contract(generation["evidence"], task_id)
        artifact = next(
            row
            for row in evidence["validator_dispatch"]["artifact_contracts"]
            if row["locator"] == receipt
        )
        artifact["schema_id"] = "urn:tetra:mutated"
        with self.assertRaises(module.ValidationFailure):
            module._validate_repaired_tasks(generation)

    def test_v106_invalidates_the_exact_v1_012_descendant_closure(self):
        module = load_module()
        generation = build_generation()
        nodes, edges, order = module._PHASE_PROJECTION(generation["task_graph"])
        expected = module._descendants(nodes, edges, order, module.SOURCE_PHASE)
        successor = generation["invalidation"][
            "authority_successor_invalidation"
        ]
        self.assertEqual(successor["source_phase_ids"], [module.SOURCE_PHASE])
        self.assertEqual(successor["next_ready_phase_id"], module.NEXT_READY_PHASE)
        self.assertEqual(successor["invalidated_phase_ids"], expected)
        self.assertEqual(successor["invalidated_phase_count"], 252)
        self.assertEqual(expected[0], "V1-012#implementation")
        self.assertEqual(
            successor["mismatched_task_ids"],
            list(module.REPAIRED_TASK_IDS),
        )
        self.assertFalse(successor["prior_product_evidence_reusable"])

    def test_v106_renders_canonical_mixed_generation_closed_bytes(self):
        module = load_module()
        outputs = render_outputs()
        module._validate_output_bytes(ROOT, outputs)
        self.assertEqual(tuple(outputs), module.OUTPUT_ORDER)
        manifest = json.loads(outputs[module.ACTIVE_POINTER])
        self.assertEqual(manifest["manifest_version"], 106)
        self.assertEqual(
            manifest["predecessor"],
            {
                "path": module.V105_POINTER,
                "sha256": V105_MANIFEST_SHA256,
                "state": "IMMUTABLE_REPLAY_INPUT",
            },
        )
        self.assertEqual(manifest["source_row_count"], len(module.SOURCE_PATHS))
        for path, payload in outputs.items():
            if path == module.OUTPUT_ORDER[12]:
                self.assertTrue(payload.startswith(b"# Tetra v1"))
                continue
            self.assertEqual(
                payload,
                module._json_bytes(json.loads(payload), canonical=True),
            )

    def test_v106_renderer_validator_and_pointer_are_current(self):
        module = load_module()
        self.assertEqual(module.ACTIVE_POINTER, module.OUTPUT_ORDER[-1])
        for argv in (
            [sys.executable, "-B", str(MODULE), "--check"],
            [sys.executable, "-B", str(VALIDATOR), "--check"],
        ):
            completed = subprocess.run(
                argv,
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
        manifest = json.loads((ROOT / module.ACTIVE_POINTER).read_bytes())
        self.assertTrue(manifest["active"])
        self.assertEqual(manifest["manifest_version"], 106)
        self.assertEqual(manifest["predecessor"]["path"], module.V105_POINTER)
        self.assertEqual(
            manifest["predecessor"]["sha256"],
            V105_MANIFEST_SHA256,
        )


if __name__ == "__main__":
    unittest.main()
