#!/usr/bin/env python3
"""Product Orchestration V44 selector-identity successor checks."""

from __future__ import annotations

import copy
import hashlib
import importlib.util
import json
from collections import Counter
from pathlib import Path
import subprocess
import sys
import unittest


ROOT = Path(__file__).resolve().parents[3]
MODULE = ROOT / "scripts/release/v1_0/product_orchestration_v44.py"
VALIDATOR = ROOT / "scripts/release/v1_0/validate-v1-roadmap-v44.py"
V43_PROOF_CASES = (
    ROOT / "docs/contracts/release/v1-roadmap-proof-cases.v43.json"
)
V43_MANIFEST = ROOT / "docs/contracts/release/v1-authority-manifest.v43.json"
V43_MANIFEST_SHA256 = (
    "d79838799192be1635b885f51c6dba453dc24ca88d517dadd0de3ee117061c4f"
)


def load_module():
    if not MODULE.is_file():
        raise AssertionError("V44 renderer is unavailable")
    spec = importlib.util.spec_from_file_location(
        "product_orchestration_v44", MODULE
    )
    if spec is None or spec.loader is None:
        raise AssertionError("V44 renderer is unavailable")
    module = importlib.util.module_from_spec(spec)
    sys.modules[spec.name] = module
    spec.loader.exec_module(module)
    return module


def selector_mismatches(proof_cases):
    mismatches = []
    for manifest in proof_cases["task_case_manifests"]:
        for case in manifest["cases"]:
            expected = hashlib.sha256(
                case["selector_id"].encode("utf-8")
            ).hexdigest()
            if case["selector_sha256"] != expected:
                mismatches.append((manifest["task_id"], case, expected))
    return mismatches


def descendants(invalidation, source):
    adjacency = {}
    for edge in invalidation["phase_edges"]:
        adjacency.setdefault(edge["source"], []).append(edge["target"])
    seen = {source}
    stack = [source]
    while stack:
        node = stack.pop()
        for target in adjacency.get(node, []):
            if target not in seen:
                seen.add(target)
                stack.append(target)
    return [
        node
        for node in invalidation["phase_topological_order"]
        if node in seen
    ]


class ProductOrchestrationV44SelectorIdentitySuccessorTest(unittest.TestCase):
    def test_v43_predecessor_bytes_are_immutable(self):
        self.assertEqual(
            hashlib.sha256(V43_MANIFEST.read_bytes()).hexdigest(),
            V43_MANIFEST_SHA256,
        )

    def test_v43_reproduces_global_stale_selector_identity(self):
        proof_cases = json.loads(V43_PROOF_CASES.read_text(encoding="utf-8"))
        mismatches = selector_mismatches(proof_cases)
        per_task = Counter(task_id for task_id, _, _ in mismatches)
        selectors = Counter(case["selector_id"] for _, case, _ in mismatches)
        self.assertEqual(len(mismatches), 2946)
        self.assertEqual(len(per_task), 140)
        self.assertEqual(Counter(per_task.values()), Counter({21: 138, 24: 2}))
        self.assertEqual(len(selectors), 8)
        self.assertTrue(
            all(
                case["source_kind"] == "UNIVERSAL_FAMILY"
                and case["case_id"].endswith("." + case["selector_sha256"])
                and not case["case_id"].endswith("." + expected)
                for _, case, expected in mismatches
            )
        )

    def test_v44_refreshes_every_selector_hash_and_universal_case_id(self):
        module = load_module()
        generation = module.load_generation(ROOT)
        module.validate_generation(ROOT, generation)
        self.assertEqual(selector_mismatches(generation["proof_cases"]), [])
        all_case_ids = []
        for manifest in generation["proof_cases"]["task_case_manifests"]:
            case_ids = [case["case_id"] for case in manifest["cases"]]
            self.assertEqual(len(case_ids), len(set(case_ids)))
            all_case_ids.extend(case_ids)
            for case in manifest["cases"]:
                if case["source_kind"] == "UNIVERSAL_FAMILY":
                    self.assertTrue(
                        case["case_id"].endswith(
                            "." + case["selector_sha256"]
                        ),
                        case["case_id"],
                    )
        self.assertEqual(len(all_case_ids), len(set(all_case_ids)))

    def test_v44_validator_rejects_hash_and_case_id_drift(self):
        module = load_module()
        generation = module.load_generation(ROOT)
        task_manifest = next(
            row
            for row in generation["proof_cases"]["task_case_manifests"]
            if row["task_id"] == "V1-041P"
        )
        universal = next(
            row
            for row in task_manifest["cases"]
            if row["source_kind"] == "UNIVERSAL_FAMILY"
        )

        stale_hash = copy.deepcopy(generation)
        stale_manifest = next(
            row
            for row in stale_hash["proof_cases"]["task_case_manifests"]
            if row["task_id"] == "V1-041P"
        )
        stale_case = next(
            row for row in stale_manifest["cases"]
            if row["case_id"] == universal["case_id"]
        )
        stale_case["selector_sha256"] = "0" * 64
        with self.assertRaisesRegex(
            module.ValidationFailure, "selector identity"
        ):
            module.validate_generation(ROOT, stale_hash)

        stale_id = copy.deepcopy(generation)
        stale_manifest = next(
            row
            for row in stale_id["proof_cases"]["task_case_manifests"]
            if row["task_id"] == "V1-041P"
        )
        stale_case = next(
            row for row in stale_manifest["cases"]
            if row["case_id"] == universal["case_id"]
        )
        stale_case["case_id"] = stale_case["case_id"].rsplit(".", 1)[0] + "." + (
            "f" * 64
        )
        with self.assertRaisesRegex(
            module.ValidationFailure, "selector identity"
        ):
            module.validate_generation(ROOT, stale_id)

    def test_v44_invalidates_exact_product_evidence_closure(self):
        module = load_module()
        generation = module.load_generation(ROOT)
        invalidation = generation["invalidation"]
        successor = invalidation["authority_successor_invalidation"]
        self.assertEqual(successor["owner_task_id"], "V1-100")
        self.assertEqual(successor["source_phase_id"], "V1-000A#evidence")
        self.assertEqual(
            successor["next_ready_phase_id"], "V1-041T#implementation"
        )
        self.assertEqual(
            successor["invalidated_phase_ids"],
            descendants(invalidation, successor["source_phase_id"]),
        )
        self.assertEqual(successor["invalidated_phase_count"], 140)
        self.assertTrue(
            all(
                phase.endswith("#evidence")
                for phase in successor["invalidated_phase_ids"]
            )
        )
        self.assertNotIn(
            "V1-041P#implementation", successor["invalidated_phase_ids"]
        )
        self.assertFalse(successor["prior_product_evidence_reusable"])
        self.assertTrue(successor["prior_product_implementation_reusable"])

    def test_v44_renderer_and_validator_are_current(self):
        for argv in (
            [sys.executable, str(MODULE), "--check"],
            [sys.executable, str(VALIDATOR), "--check"],
        ):
            completed = subprocess.run(
                argv, cwd=ROOT, check=False, text=True, capture_output=True
            )
            self.assertEqual(
                completed.returncode,
                0,
                completed.stdout + completed.stderr,
            )


if __name__ == "__main__":
    unittest.main()
