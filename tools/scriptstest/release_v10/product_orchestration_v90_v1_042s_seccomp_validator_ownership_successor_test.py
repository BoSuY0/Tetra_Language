#!/usr/bin/env python3
"""Product Orchestration V90 seccomp-validator ownership checks."""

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
MODULE = ROOT / "scripts/release/v1_0/product_orchestration_v90.py"
V90_MANIFEST = ROOT / "docs/contracts/release/v1-authority-manifest.v90.json"
V89_MANIFEST = ROOT / "docs/contracts/release/v1-authority-manifest.v89.json"
V89_IO = ROOT / "docs/contracts/release/v1-roadmap-task-io.v89.json"
V89_PROOF = ROOT / "docs/contracts/release/v1-roadmap-proof-modules.v89.json"
V89_CASES = ROOT / "docs/contracts/release/v1-roadmap-proof-cases.v89.json"
V89_MANIFEST_SHA256 = (
    "3bcdc2eb3c28dba5e4bed9e213cde4587af177b6f510943bc38b67f2bd659b85"
)
V89_SOURCE_COMMIT = "55a59813c31beecda8f7693dd5edbb30af7a8259"
V90_SOURCE_COMMIT = "5bb8f137560ac0577c423f8d9cb523da91bc64ba"
V90_MANIFEST_SHA256 = (
    "6533091ffc380d88f1c31f737f0590f7087f74292670987f25edaddaae5a198a"
)
TASK_ID = "V1-042S"
BASELINE_TASK_ID = "V1-041P"
SOURCE_PHASE = "V1-042S#implementation"
SCHEMA_PATH = "docs/contracts/release/seccomp-policy-template.v3.schema.json"
ORACLE_PATH = "scripts/release/v1_0/verify-seccomp-program-v2.py"
OWNED_PATHS = (SCHEMA_PATH, ORACLE_PATH)
SUCCESSOR_PATH = (
    "docs/architecture/"
    "control_seal_seccomp_validator_ownership_successor_v1.md"
)
V90_TEST_PATH = (
    "tools/scriptstest/release_v10/"
    "product_orchestration_v90_v1_042s_seccomp_validator_ownership_"
    "successor_test.py"
)


def load_module():
    if not MODULE.is_file():
        raise AssertionError("V90 seccomp-validator ownership renderer is unavailable")
    spec = importlib.util.spec_from_file_location("product_orchestration_v90", MODULE)
    if spec is None or spec.loader is None:
        raise AssertionError("V90 seccomp-validator ownership renderer is unavailable")
    module = importlib.util.module_from_spec(spec)
    sys.modules[spec.name] = module
    spec.loader.exec_module(module)
    return module


def io_task(container, task_id=TASK_ID):
    return next(row for row in container["tasks"] if row["task_id"] == task_id)


def graph_task(container, task_id=TASK_ID):
    return next(row for row in container["tasks"] if row["id"] == task_id)


def proof_contract(container, task_id=TASK_ID):
    return next(
        row for row in container["proof_contracts"] if row["task_id"] == task_id
    )


def evidence_contract(container, task_id=TASK_ID):
    return next(row for row in container["contracts"] if row["task_id"] == task_id)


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


def git_blob(commit, path):
    completed = subprocess.run(
        ["git", "show", f"{commit}:{path}"],
        cwd=ROOT,
        check=False,
        capture_output=True,
    )
    if completed.returncode != 0:
        raise AssertionError(
            f"git blob unavailable: {commit}:{path}: {completed.stderr!r}"
        )
    return completed.stdout


class ProductOrchestrationV90V1042SSeccompValidatorOwnershipTest(
    unittest.TestCase
):
    def test_v89_is_immutable_and_reproduces_exact_ownership_contradiction(self):
        self.assertEqual(
            hashlib.sha256(V89_MANIFEST.read_bytes()).hexdigest(),
            V89_MANIFEST_SHA256,
        )
        task_io = json.loads(V89_IO.read_text(encoding="utf-8"))
        baseline_paths = {
            row["locator"]: row for row in io_task(task_io, BASELINE_TASK_ID)["paths"]
        }
        active_paths = {row["locator"]: row for row in io_task(task_io)["paths"]}
        for locator in OWNED_PATHS:
            self.assertEqual(baseline_paths[locator]["access"], "write")
            self.assertEqual(
                baseline_paths[locator]["output_owner"], BASELINE_TASK_ID
            )
        self.assertNotIn(SCHEMA_PATH, active_paths)
        self.assertEqual(active_paths[ORACLE_PATH]["access"], "read")
        self.assertIsNone(active_paths[ORACLE_PATH]["output_owner"])
        self.assertEqual(active_paths[ORACLE_PATH]["producer"], BASELINE_TASK_ID)

        schema = json.loads(git_blob(V89_SOURCE_COMMIT, SCHEMA_PATH))
        self.assertEqual(schema["properties"]["callsites"]["maxItems"], 256)
        oracle = git_blob(V89_SOURCE_COMMIT, ORACLE_PATH).decode("utf-8")
        self.assertIn(
            "CAPS = {0: 3072, 1: 2048, 2: 2048, 3: 2048, "
            "4: 4096, 5: 4096, 6: 4096, 7: 4096}",
            oracle,
        )
        self.assertIn(
            'callsites_raw = array_value(value["callsites"], 1, 256, "callsites")',
            oracle,
        )
        self.assertIn(
            "callsite_cap=272",
            (
                ROOT
                / "docs/architecture/"
                "seccomp_policy_compiler_v2_callsite_cap_successor_v1.md"
            ).read_text(encoding="utf-8"),
        )
        self.assertIn(
            "instruction_caps=B0_3072,C1_3072,W2_2048,R2_3072",
            (
                ROOT
                / "docs/architecture/"
                "seccomp_policy_compiler_v2_c1_r2_cap_successor_v1.md"
            ).read_text(encoding="utf-8"),
        )

    def test_v90_assigns_only_exact_validator_paths_to_v1_042s(self):
        module = load_module()
        generation = module.load_generation(ROOT)
        module.validate_generation(ROOT, generation)
        current = io_task(generation["task_io"])
        current_paths = {row["locator"]: row for row in current["paths"]}
        edges = {
            row["locator"]: row for row in current["command_output_edges"]
        }
        baseline = io_task(generation["task_io"], BASELINE_TASK_ID)
        v89_baseline = io_task(
            json.loads(V89_IO.read_text(encoding="utf-8")), BASELINE_TASK_ID
        )
        v89_baseline_paths = {
            row["locator"]: row for row in v89_baseline["paths"]
        }
        baseline_paths = {row["locator"]: row for row in baseline["paths"]}
        for locator in OWNED_PATHS:
            self.assertEqual(current_paths[locator], module._owned_path(locator))
            self.assertEqual(edges[locator], module._output_edge(locator))
            self.assertIn(locator, current["declared_output_locators"])
            self.assertEqual(baseline_paths[locator], v89_baseline_paths[locator])

        self.assertNotIn(
            "docs/contracts/release",
            {
                row["locator"]
                for row in current["paths"]
                if row.get("output_owner") == TASK_ID
            },
        )
        detail = graph_task(generation["task_graph"])["authored_task_detail"]
        self.assertIn("E:" + SUCCESSOR_PATH, detail["files"])
        for locator in OWNED_PATHS:
            self.assertIn("E:" + locator, detail["files"])
        self.assertIn(module.IMPLEMENTATION_CLAUSE, detail["implement"][2])
        self.assertIn(module.NEGATIVE_CLAUSE, detail["forbidden"])
        self.assertIn(module.DONE_SUFFIX, detail["done"])

    def test_v90_projects_output_proof_evidence_and_catalog_closure(self):
        module = load_module()
        generation = module.load_generation(ROOT)
        task = io_task(generation["task_io"])
        proof = proof_contract(generation["proof_modules"])
        claims = {
            row["output_locator_ids"][0]: row
            for row in proof["done_claims"]
            if row["claim_kind"] == "DECLARED_OUTPUT"
        }
        self.assertEqual(
            claims[SCHEMA_PATH]["predicate_module_id"], "DECLARED_JSON_OUTPUT_V1"
        )
        self.assertEqual(
            claims[ORACLE_PATH]["predicate_module_id"], "DECLARED_BYTES_OUTPUT_V1"
        )
        for locator in OWNED_PATHS:
            claim = claims[locator]
            self.assertEqual(
                claim["producer_command_ids"],
                [f"{TASK_ID}.implementation_producer.0"],
            )
            self.assertEqual(
                claim["predicate_parameters"]["producer_command_id"],
                f"{TASK_ID}.implementation_producer.0",
            )

        evidence = evidence_contract(generation["evidence"])
        requirements = {
            row["claim_id"]: row for row in evidence["task_specific_requirements"]
        }
        for locator in OWNED_PATHS:
            requirement = requirements[claims[locator]["claim_id"]]
            self.assertEqual(
                requirement["ordered_command_ids"],
                [f"{TASK_ID}.implementation_producer.0"],
            )
            self.assertEqual(
                requirement["artifact_validators"][0]["locator"], locator
            )

        catalog = {
            (row["task_id"], row["locator"])
            for row in generation["local_output_catalog"]["rows"]
        }
        for locator in OWNED_PATHS:
            self.assertIn((TASK_ID, locator), catalog)

        output_family = next(
            row
            for row in proof["universal_case_families"]
            if row["family_id"] == "U04-OUTPUT"
        )
        self.assertEqual(
            output_family["selector_ids"], task["declared_output_locators"]
        )
        old_proof = proof_contract(
            json.loads(V89_PROOF.read_text(encoding="utf-8"))
        )
        old_cases = json.loads(V89_CASES.read_text(encoding="utf-8"))
        old_manifest = next(
            row
            for row in old_cases["task_case_manifests"]
            if row["task_id"] == TASK_ID
        )
        current_manifest = next(
            row
            for row in generation["proof_cases"]["task_case_manifests"]
            if row["task_id"] == TASK_ID
        )
        output_operators = len(output_family["operator_bindings"])
        input_family = next(
            row
            for row in proof["universal_case_families"]
            if row["family_id"] == "U02-INPUT"
        )
        old_input_family = next(
            row
            for row in old_proof["universal_case_families"]
            if row["family_id"] == "U02-INPUT"
        )
        expected_delta = (
            len(OWNED_PATHS) * output_operators
            + (
                len(input_family["selector_ids"])
                - len(old_input_family["selector_ids"])
            )
            * len(input_family["operator_bindings"])
        )
        self.assertEqual(
            len(current_manifest["cases"]),
            len(old_manifest["cases"]) + expected_delta,
        )
        self.assertEqual(
            proof["expanded_case_count"],
            old_proof["expanded_case_count"] + expected_delta,
        )
        self.assertEqual(
            generation["proof_cases"]["expanded_case_count"],
            old_cases["expanded_case_count"] + expected_delta,
        )

    def test_v90_rejects_partial_broad_and_wrong_producer_ownership(self):
        module = load_module()
        generation = module.load_generation(ROOT)
        mutations = (
            lambda value: io_task(value["task_io"])["paths"].__setitem__(
                slice(None),
                [
                    row
                    for row in io_task(value["task_io"])["paths"]
                    if row["locator"] != SCHEMA_PATH
                ],
            ),
            lambda value: next(
                row
                for row in io_task(value["task_io"])["paths"]
                if row["locator"] == ORACLE_PATH
            ).update({"locator": "scripts/release/v1_0"}),
            lambda value: next(
                row
                for row in io_task(value["task_io"])["command_output_edges"]
                if row["locator"] == SCHEMA_PATH
            ).update({"producer_command_id": f"{TASK_ID}.tdd.4"}),
        )
        for mutate in mutations:
            broken = copy.deepcopy(generation)
            mutate(broken)
            with self.assertRaises(module.ValidationFailure):
                module.validate_generation(ROOT, broken)

    def test_v90_invalidates_only_v1_042s_descendants(self):
        module = load_module()
        generation = module.load_generation(ROOT)
        invalidation = generation["invalidation"]
        successor = invalidation["authority_successor_invalidation"]
        expected = descendants(invalidation, SOURCE_PHASE)
        self.assertEqual(successor["source_phase_id"], SOURCE_PHASE)
        self.assertEqual(successor["next_ready_phase_id"], SOURCE_PHASE)
        self.assertEqual(successor["invalidated_phase_ids"], expected)
        self.assertEqual(successor["invalidated_phase_count"], len(expected))
        self.assertNotIn("V1-041P#implementation", expected)

    def test_v90_pointer_and_generated_snapshot_are_immutable(self):
        module = load_module()
        self.assertEqual(module.ACTIVE_POINTER, module.OUTPUT_ORDER[-1])
        manifest_raw = V90_MANIFEST.read_bytes()
        self.assertEqual(
            hashlib.sha256(manifest_raw).hexdigest(), V90_MANIFEST_SHA256
        )
        manifest = json.loads(manifest_raw)
        for row in manifest["content_rows"]:
            payload = (ROOT / row["path"]).read_bytes()
            self.assertEqual(str(len(payload)), row["bytes_u64"])
            self.assertEqual(hashlib.sha256(payload).hexdigest(), row["sha256"])
        source_row = next(
            row for row in manifest["source_rows"]
            if row["path"] == V90_TEST_PATH
        )
        original = git_blob(V90_SOURCE_COMMIT, V90_TEST_PATH)
        self.assertEqual(str(len(original)), source_row["bytes_u64"])
        self.assertEqual(
            hashlib.sha256(original).hexdigest(), source_row["sha256"]
        )
        self.assertTrue(manifest["active"])
        self.assertEqual(manifest["manifest_version"], 90)
        self.assertEqual(manifest["predecessor"]["path"], module.V89_POINTER)
        self.assertEqual(
            manifest["predecessor"]["sha256"], V89_MANIFEST_SHA256
        )


if __name__ == "__main__":
    unittest.main()
