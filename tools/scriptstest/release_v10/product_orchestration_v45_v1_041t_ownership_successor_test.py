#!/usr/bin/env python3
"""Product Orchestration V45 V1-041T ownership successor checks."""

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
MODULE = ROOT / "scripts/release/v1_0/product_orchestration_v45.py"
VALIDATOR = ROOT / "scripts/release/v1_0/validate-v1-roadmap-v45.py"
V44_MANIFEST = ROOT / "docs/contracts/release/v1-authority-manifest.v44.json"
V44_MANIFEST_SHA256 = (
    "cd395291f1fc7c16b185a7b03c292e975f85d426d445fdd7ee1e383583117cf6"
)
V44_SOURCE_COMMIT = "0aeba817b1bea6add81612688d5602fb480c9dca"
TASK_ID = "V1-041T"
P113_PATH = (
    ".workflow/tetra-v1-roadmap-ultra-rearchitecture/decisions/"
    "P113-linux-trace-isolation-v1.md"
)
P113_BYTES = 8827
P113_SHA256 = "dd3a72662ed5c64dfd8db5bc41b546e455b6639e10f87ef1570104f20ac552ba"
IMPLEMENTATION_LOCATORS = {
    "docs/contracts/release/trace-isolation-hook-manifest.v1.schema.json",
    "docs/contracts/release/trace-isolation-receipt.v1.schema.json",
    "runtime/kernel/linux_x64/configs/linux-6.18.38-tetra-v1.config",
    "runtime/kernel/linux_x64/patches/linux-6.18.38-tetra-trace-isolation.patch",
}
EVIDENCE_BUILD_LOCATORS = {
    "reports/v1_0/security/bzImage-tetra-trace-v1",
    "reports/v1_0/security/trace-isolation-initramfs.v1.cpio",
}


def load_module():
    if not MODULE.is_file():
        raise AssertionError("V45 renderer is unavailable")
    spec = importlib.util.spec_from_file_location(
        "product_orchestration_v45", MODULE
    )
    if spec is None or spec.loader is None:
        raise AssertionError("V45 renderer is unavailable")
    module = importlib.util.module_from_spec(spec)
    sys.modules[spec.name] = module
    spec.loader.exec_module(module)
    return module


def task(container, task_id=TASK_ID):
    return next(row for row in container["tasks"] if row["task_id"] == task_id)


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


class ProductOrchestrationV45V1041TOwnershipSuccessorTest(unittest.TestCase):
    def test_v44_predecessor_bytes_are_immutable(self):
        self.assertEqual(
            hashlib.sha256(V44_MANIFEST.read_bytes()).hexdigest(),
            V44_MANIFEST_SHA256,
        )

    def test_v44_reproduces_six_output_edge_phase_conflicts(self):
        task_io = json.loads(
            (ROOT / "docs/contracts/release/v1-roadmap-task-io.v44.json")
            .read_text(encoding="utf-8")
        )
        row = task(task_io)
        paths = {item["locator"]: item for item in row["paths"]}
        conflicts = {
            edge["locator"]
            for edge in row["command_output_edges"]
            if edge["producer_command_id"]
            == "V1-041T.implementation_producer.0"
            and paths[edge["locator"]]["availability_phase"] != "implementation"
        }
        self.assertEqual(
            conflicts, IMPLEMENTATION_LOCATORS | EVIDENCE_BUILD_LOCATORS
        )

    def test_v44_source_commit_omits_required_p113_authority(self):
        completed = subprocess.run(
            ["git", "cat-file", "-e", f"{V44_SOURCE_COMMIT}:{P113_PATH}"],
            cwd=ROOT,
            check=False,
            text=True,
            capture_output=True,
        )
        self.assertNotEqual(completed.returncode, 0)
        task_io = json.loads(
            (ROOT / "docs/contracts/release/v1-roadmap-task-io.v44.json")
            .read_text(encoding="utf-8")
        )
        path = next(
            item for item in task(task_io)["paths"]
            if item["locator"] == P113_PATH
        )
        self.assertEqual(path["baseline_state"], "must_exist")
        self.assertEqual(path["access"], "read")
        manifest = json.loads(V44_MANIFEST.read_text(encoding="utf-8"))
        self.assertNotIn(P113_PATH, {row["path"] for row in manifest["source_rows"]})

    def test_v45_restores_exact_p113_authority(self):
        module = load_module()
        path = ROOT / P113_PATH
        self.assertEqual(path.stat().st_size, P113_BYTES)
        self.assertEqual(hashlib.sha256(path.read_bytes()).hexdigest(), P113_SHA256)
        manifest = json.loads((ROOT / module.ACTIVE_POINTER).read_text())
        source = {row["path"]: row for row in manifest["source_rows"]}
        self.assertEqual(source[P113_PATH]["bytes_u64"], str(P113_BYTES))
        self.assertEqual(source[P113_PATH]["sha256"], P113_SHA256)

    def test_v45_assigns_normative_sources_to_implementation(self):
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
            self.assertEqual(
                edges[locator]["producer_command_id"],
                "V1-041T.implementation_producer.0",
            )
            self.assertEqual(catalog[locator]["availability_phase"], "implementation")

    def test_v45_binds_build_products_to_the_real_integration_command(self):
        module = load_module()
        generation = module.load_generation(ROOT)
        row = task(generation["task_io"])
        paths = {item["locator"]: item for item in row["paths"]}
        edges = {item["locator"]: item for item in row["command_output_edges"]}
        proof = next(
            item for item in generation["proof_modules"]["proof_contracts"]
            if item["task_id"] == TASK_ID
        )
        evidence = next(
            item for item in generation["evidence"]["contracts"]
            if item["task_id"] == TASK_ID
        )
        claims = {
            item["predicate_parameters"].get("locator"): item
            for item in proof["done_claims"]
            if item["claim_kind"] == "DECLARED_OUTPUT"
        }
        requirements = {
            item["pass_predicate"]["predicate_parameters"].get("locator"): item
            for item in evidence["task_specific_requirements"]
        }
        for locator in EVIDENCE_BUILD_LOCATORS:
            self.assertEqual(paths[locator]["availability_phase"], "evidence")
            self.assertEqual(
                edges[locator]["producer_command_id"], "V1-041T.integration.0"
            )
            self.assertEqual(
                claims[locator]["producer_command_ids"], ["V1-041T.integration.0"]
            )
            self.assertEqual(
                claims[locator]["predicate_parameters"]["producer_command_id"],
                "V1-041T.integration.0",
            )
            self.assertEqual(
                requirements[locator]["ordered_command_ids"],
                ["V1-041T.integration.0"],
            )
            self.assertEqual(
                requirements[locator]["pass_predicate"]["predicate_parameters"]
                ["producer_command_id"],
                "V1-041T.integration.0",
            )

    def test_v45_validator_rejects_phase_and_producer_regression(self):
        module = load_module()
        generation = module.load_generation(ROOT)

        phase_drift = copy.deepcopy(generation)
        row = task(phase_drift["task_io"])
        path = next(
            item for item in row["paths"]
            if item["locator"] in IMPLEMENTATION_LOCATORS
        )
        path["availability_phase"] = "evidence"
        with self.assertRaisesRegex(module.ValidationFailure, "V1-041T ownership"):
            module.validate_generation(ROOT, phase_drift)

        producer_drift = copy.deepcopy(generation)
        row = task(producer_drift["task_io"])
        edge = next(
            item for item in row["command_output_edges"]
            if item["locator"] in EVIDENCE_BUILD_LOCATORS
        )
        edge["producer_command_id"] = "V1-041T.implementation_producer.0"
        with self.assertRaisesRegex(module.ValidationFailure, "V1-041T ownership"):
            module.validate_generation(ROOT, producer_drift)

    def test_v45_refreshes_selector_identity_and_proof_closure(self):
        module = load_module()
        generation = module.load_generation(ROOT)
        self.assertEqual(module._selector_identity_issues(generation), [])
        self.assertEqual(module._proof_ref_mismatches(generation), [])

    def test_v45_invalidates_exact_v1_041t_descendants(self):
        module = load_module()
        generation = module.load_generation(ROOT)
        invalidation = generation["invalidation"]
        successor = invalidation["authority_successor_invalidation"]
        self.assertEqual(successor["owner_task_id"], "V1-100")
        self.assertEqual(successor["source_phase_id"], "V1-041T#implementation")
        self.assertEqual(successor["next_ready_phase_id"], "V1-041T#implementation")
        self.assertEqual(
            successor["invalidated_phase_ids"],
            descendants(invalidation, successor["source_phase_id"]),
        )
        self.assertEqual(successor["invalidated_phase_count"], 204)
        self.assertNotIn(
            "V1-041P#implementation", successor["invalidated_phase_ids"]
        )

    def test_v45_renderer_and_validator_are_current(self):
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
