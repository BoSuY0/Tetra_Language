#!/usr/bin/env python3
"""Product Orchestration V27 execution-kernel ownership checks."""

from __future__ import annotations

import hashlib
import importlib.util
import json
from pathlib import Path
import subprocess
import sys
import unittest


ROOT = Path(__file__).resolve().parents[3]
MODULE = ROOT / "scripts/release/v1_0/product_orchestration_v27.py"
VALIDATOR = ROOT / "scripts/release/v1_0/validate-v1-roadmap-v27.py"
V26_MANIFEST = ROOT / "docs/contracts/release/v1-authority-manifest.v26.json"
V26_MANIFEST_SHA256 = (
    "059099fe2acbc6b1b66aa45e94875ba088628c88cb436c3f51a271b1ef4ceb9c"
)
EXECUTOR_PATHS = {
    "tools/cmd/v1-roadmap-exec",
    "tools/internal/v1roadmapexec/controller",
}
STALE_CORPUS_PATH = "tools/roadmapexec/mutation-corpus"
CAPABILITY_AUTHORITY_PATH = (
    "docs/contracts/release/v1-external-capabilities.v26.json"
)
AUTHORITY_MANIFEST_PATH = "docs/contracts/release/v1-authority-manifest.v27.json"


def load_module():
    if not MODULE.is_file():
        raise AssertionError("V27 renderer is unavailable")
    spec = importlib.util.spec_from_file_location(
        "product_orchestration_v27", MODULE
    )
    if spec is None or spec.loader is None:
        raise AssertionError("V27 renderer is unavailable")
    module = importlib.util.module_from_spec(spec)
    sys.modules[spec.name] = module
    spec.loader.exec_module(module)
    return module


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
    order = list(invalidation["phase_topological_order"])
    return [node for node in order if node in seen]


class ProductOrchestrationV27ExecutionOwnerTest(unittest.TestCase):
    def test_v26_predecessor_bytes_are_immutable(self):
        self.assertEqual(
            hashlib.sha256(V26_MANIFEST.read_bytes()).hexdigest(),
            V26_MANIFEST_SHA256,
        )

    def test_v26_reproduces_wrong_wk_exe_05_product_runner_owner(self):
        task_io = json.loads(
            (ROOT / "docs/contracts/release/v1-roadmap-task-io.v26.json").read_text()
        )
        wrong_commands = 0
        wrong_paths = 0
        for task in task_io["tasks"]:
            command = next(
                row for row in task["commands"]
                if row["class"] == "mutation_runner"
            )
            if command["argv"][:4] == [
                "go", "run", "-buildvcs=false",
                "./tools/roadmapexec/mutation-corpus",
            ]:
                wrong_commands += 1
            if any(
                row["locator"] == STALE_CORPUS_PATH
                and row["producer"] == "WK-EXE-05"
                for row in task["paths"]
            ):
                wrong_paths += 1
        self.assertEqual(wrong_commands, 140)
        self.assertEqual(wrong_paths, 119)

    def test_v26_reproduces_product_case_phase_mismatch(self):
        task_io = json.loads(
            (ROOT / "docs/contracts/release/v1-roadmap-task-io.v26.json")
            .read_text()
        )
        proof_cases = json.loads(
            (ROOT / "docs/contracts/release/v1-roadmap-proof-cases.v26.json")
            .read_text()
        )
        case_phases = {
            row["task_id"]: row["execution_phase"]
            for row in proof_cases["task_case_manifests"]
        }
        mismatches = 0
        for task in task_io["tasks"]:
            command = next(
                row for row in task["commands"]
                if row["class"] == "mutation_runner"
            )
            mismatches += command["execution_phase"] != case_phases[task["task_id"]]
        self.assertEqual(mismatches, 140)

    def test_v26_reproduces_stale_domain_graph_fixture_baselines(self):
        graph = json.loads(
            (ROOT / "docs/contracts/release/v1-roadmap-task-graph.v26.json")
            .read_text()
        )
        proofs = json.loads(
            (ROOT / "docs/contracts/release/v1-roadmap-proof-modules.v26.json")
            .read_text()
        )
        graph_rows = {
            row.get("id", row.get("task_id")): row
            for row in [*graph["bootstrap_tasks"], *graph["tasks"]]
        }
        stale = 0
        for proof in proofs["proof_contracts"]:
            baseline = hashlib.sha256(
                json.dumps(
                    graph_rows[proof["task_id"]],
                    ensure_ascii=False,
                    sort_keys=True,
                    separators=(",", ":"),
                ).encode()
            ).hexdigest()
            stale += sum(
                row["fixture_binding"]["kind"] == "STATIC_GRAPH_FIXTURE"
                and row["fixture_binding"]["baseline_sha256"] != baseline
                for row in proof["domain_failure_cases"]
            )
        self.assertEqual(stale, 278)

    def test_v27_domain_graph_fixtures_bind_current_graph_rows(self):
        module = load_module()
        generation = module.load_generation(ROOT)
        graph_rows = {
            row.get("id", row.get("task_id")): row
            for row in [
                *generation["task_graph"]["bootstrap_tasks"],
                *generation["task_graph"]["tasks"],
            ]
        }
        for proof in generation["proof_modules"]["proof_contracts"]:
            baseline = hashlib.sha256(
                json.dumps(
                    graph_rows[proof["task_id"]],
                    ensure_ascii=False,
                    sort_keys=True,
                    separators=(",", ":"),
                ).encode()
            ).hexdigest()
            for case in proof["domain_failure_cases"]:
                if case["fixture_binding"]["kind"] == "STATIC_GRAPH_FIXTURE":
                    self.assertEqual(
                        case["fixture_binding"]["baseline_sha256"], baseline
                    )

    def test_v27_binds_every_product_runner_to_wk_exe_02_executor(self):
        module = load_module()
        generation = module.load_generation(ROOT)
        module.validate_generation(ROOT, generation)
        for task in generation["task_io"]["tasks"]:
            task_id = task["task_id"]
            command = next(
                row for row in task["commands"]
                if row["class"] == "mutation_runner"
            )
            self.assertEqual(
                command["argv"][:2],
                ["${TETRA_ROADMAP_EXEC}", "run-product-mutation-case"],
            )
            self.assertEqual(command["id"], task_id + ".mutation_runner.0")
            self.assertEqual(command["execution_phase"], "evidence")
            self.assertEqual(command["environment_refs"], [
                "TETRA_CAPABILITY_RECEIPT_ROOT",
                "TETRA_FAILURE_CASE_ID",
                "TETRA_MUTATION_RESULT",
                "TETRA_PRIVATE_STAGE",
                "TETRA_ROADMAP_EXEC",
            ])
            paths = {row["locator"]: row for row in task["paths"]}
            self.assertNotIn(STALE_CORPUS_PATH, paths)
            self.assertEqual(set(paths).intersection(EXECUTOR_PATHS), EXECUTOR_PATHS)
            self.assertIn(CAPABILITY_AUTHORITY_PATH, paths)
            self.assertIn(AUTHORITY_MANIFEST_PATH, paths)
            for locator in EXECUTOR_PATHS:
                self.assertEqual(paths[locator]["access"], "read")
                self.assertEqual(paths[locator]["producer"], "WK-EXE-02")
                self.assertEqual(paths[locator]["baseline_producer"], "WK-EXE-02")

    def test_v27_proof_inputs_follow_the_correct_owner(self):
        module = load_module()
        generation = module.load_generation(ROOT)
        for proof in generation["proof_modules"]["proof_contracts"]:
            if not proof["task_id"].startswith("V1-"):
                continue
            u02 = next(
                row for row in proof["universal_case_families"]
                if row["family_id"] == "U02-INPUT"
            )
            self.assertNotIn(STALE_CORPUS_PATH, u02["selector_ids"])
            self.assertTrue(EXECUTOR_PATHS.issubset(u02["selector_ids"]))
            self.assertIn(CAPABILITY_AUTHORITY_PATH, u02["selector_ids"])
            self.assertIn(AUTHORITY_MANIFEST_PATH, u02["selector_ids"])
            for claim in proof["done_claims"]:
                self.assertNotIn(STALE_CORPUS_PATH, claim["input_locator_ids"])
                self.assertTrue(EXECUTOR_PATHS.issubset(claim["input_locator_ids"]))
                self.assertIn(
                    CAPABILITY_AUTHORITY_PATH, claim["input_locator_ids"]
                )
                self.assertIn(AUTHORITY_MANIFEST_PATH, claim["input_locator_ids"])

    def test_v27_reopens_wk_exe_02_and_invalidates_every_descendant(self):
        module = load_module()
        generation = module.load_generation(ROOT)
        invalidation = generation["invalidation"]
        successor = invalidation["authority_successor_invalidation"]
        self.assertEqual(successor["owner_task_id"], "WK-EXE-02")
        self.assertEqual(successor["source_phase_id"], "WK-EXE-02#implementation")
        self.assertEqual(successor["next_ready_phase_id"], "WK-EXE-02#implementation")
        self.assertFalse(successor["prior_bootstrap_trust_reusable"])
        self.assertFalse(successor["prior_product_evidence_reusable"])
        self.assertEqual(
            successor["invalidated_phase_ids"],
            descendants(invalidation, successor["source_phase_id"]),
        )
        self.assertIn("WK-EXE-06#implementation", successor["invalidated_phase_ids"])
        self.assertIn("V1-004#implementation", successor["invalidated_phase_ids"])
        self.assertIn("V1-143#evidence", successor["invalidated_phase_ids"])
        self.assertEqual(
            module.readiness_report(ROOT, generation)["repository_local_phase_ids"],
            ["WK-EXE-02#implementation"],
        )

    def test_wk_exe_02_owns_both_implementation_paths(self):
        module = load_module()
        generation = module.load_generation(ROOT)
        row = next(
            item for item in generation["task_io"]["bootstrap_tasks"]
            if item["task_id"] == "WK-EXE-02"
        )
        owned = {
            item["locator"] for item in row["paths"]
            if item.get("output_owner") == "WK-EXE-02"
        }
        self.assertTrue(EXECUTOR_PATHS.issubset(owned))

    def test_v27_validator_and_renderer_are_current(self):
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
        self.assertEqual(manifest["manifest_version"], 27)
        self.assertEqual(manifest["generation"], "product-orchestration-v27")
        self.assertEqual(manifest["predecessor"]["path"], module.V26_POINTER)
        self.assertEqual(
            manifest["predecessor"]["sha256"], V26_MANIFEST_SHA256
        )


if __name__ == "__main__":
    unittest.main()
