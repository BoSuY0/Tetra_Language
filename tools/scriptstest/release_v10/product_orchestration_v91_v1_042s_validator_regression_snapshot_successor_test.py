#!/usr/bin/env python3
"""Product Orchestration V91 validator-regression snapshot checks."""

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
MODULE = ROOT / "scripts/release/v1_0/product_orchestration_v91.py"
VALIDATOR = ROOT / "scripts/release/v1_0/validate-v1-roadmap-v91.py"
V90_MANIFEST = ROOT / "docs/contracts/release/v1-authority-manifest.v90.json"
V90_MANIFEST_SHA256 = (
    "6533091ffc380d88f1c31f737f0590f7087f74292670987f25edaddaae5a198a"
)
V90_SOURCE_COMMIT = "5bb8f137560ac0577c423f8d9cb523da91bc64ba"
V89_SOURCE_COMMIT = "55a59813c31beecda8f7693dd5edbb30af7a8259"
TASK_ID = "V1-042S"
SOURCE_PHASE = "V1-042S#implementation"
SCHEMA_PATH = "docs/contracts/release/seccomp-policy-template.v3.schema.json"
ORACLE_PATH = "scripts/release/v1_0/verify-seccomp-program-v2.py"
V90_TEST_PATH = (
    "tools/scriptstest/release_v10/"
    "product_orchestration_v90_v1_042s_seccomp_validator_ownership_"
    "successor_test.py"
)
SUCCESSOR_PATH = (
    "docs/architecture/"
    "control_seal_seccomp_validator_regression_snapshot_successor_v1.md"
)


def load_module():
    if not MODULE.is_file():
        raise AssertionError(
            "V91 validator-regression snapshot renderer is unavailable"
        )
    spec = importlib.util.spec_from_file_location("product_orchestration_v91", MODULE)
    if spec is None or spec.loader is None:
        raise AssertionError(
            "V91 validator-regression snapshot renderer is unavailable"
        )
    module = importlib.util.module_from_spec(spec)
    sys.modules[spec.name] = module
    spec.loader.exec_module(module)
    return module


def git_blob(commit: str, path: str) -> bytes:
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


def io_task(container, task_id=TASK_ID):
    return next(row for row in container["tasks"] if row["task_id"] == task_id)


def graph_task(container, task_id=TASK_ID):
    return next(row for row in container["tasks"] if row["id"] == task_id)


class ProductOrchestrationV91V1042SValidatorRegressionSnapshotTest(
    unittest.TestCase
):
    def test_v90_manifest_and_original_test_source_are_immutable(self):
        self.assertEqual(
            hashlib.sha256(V90_MANIFEST.read_bytes()).hexdigest(),
            V90_MANIFEST_SHA256,
        )
        manifest = json.loads(V90_MANIFEST.read_text(encoding="utf-8"))
        row = next(
            item for item in manifest["source_rows"]
            if item["path"] == V90_TEST_PATH
        )
        original = git_blob(V90_SOURCE_COMMIT, V90_TEST_PATH)
        self.assertEqual(str(len(original)), row["bytes_u64"])
        self.assertEqual(hashlib.sha256(original).hexdigest(), row["sha256"])

    def test_v90_regression_uses_v89_snapshot_not_active_outputs(self):
        source = (ROOT / V90_TEST_PATH).read_text(encoding="utf-8")
        self.assertIn(f'V89_SOURCE_COMMIT = "{V89_SOURCE_COMMIT}"', source)
        self.assertIn(f'V90_SOURCE_COMMIT = "{V90_SOURCE_COMMIT}"', source)
        self.assertIn("git_blob(V89_SOURCE_COMMIT, SCHEMA_PATH)", source)
        self.assertIn("git_blob(V89_SOURCE_COMMIT, ORACLE_PATH)", source)
        self.assertIn("git_blob(V90_SOURCE_COMMIT, V90_TEST_PATH)", source)
        self.assertNotIn("schema = json.loads((ROOT / SCHEMA_PATH)", source)
        self.assertNotIn("oracle = (ROOT / ORACLE_PATH).read_text", source)
        self.assertNotIn('[sys.executable, str(MODULE), "--check"]', source)

    def test_v91_preserves_outputs_and_adds_only_successor_input(self):
        module = load_module()
        generation = module.load_generation(ROOT)
        module.validate_generation(ROOT, generation)
        predecessor = module.load_v90_generation(ROOT)
        current = io_task(generation["task_io"])
        old = module._replace(copy.deepcopy(io_task(predecessor["task_io"])))
        current_paths = {row["locator"]: row for row in current["paths"]}
        old_paths = {row["locator"]: row for row in old["paths"]}
        self.assertEqual(
            {
                key: value
                for key, value in current_paths.items()
                if key != SUCCESSOR_PATH
            },
            old_paths,
        )
        self.assertEqual(
            current_paths[SUCCESSOR_PATH], module.authority_read_path(SUCCESSOR_PATH)
        )
        self.assertEqual(
            current["declared_output_locators"],
            old["declared_output_locators"],
        )
        self.assertEqual(current["command_output_edges"], old["command_output_edges"])
        for locator in (SCHEMA_PATH, ORACLE_PATH):
            self.assertEqual(current_paths[locator]["output_owner"], TASK_ID)
            self.assertEqual(current_paths[locator]["access"], "read_write")
        detail = graph_task(generation["task_graph"])["authored_task_detail"]
        self.assertIn("E:" + SUCCESSOR_PATH, detail["files"])
        self.assertIn(module.IMPLEMENTATION_CLAUSE, detail["implement"][2])

    def test_v91_proof_delta_and_invalidation_are_exact(self):
        module = load_module()
        generation = module.load_generation(ROOT)
        predecessor = module.load_v90_generation(ROOT)
        old_manifest = next(
            row for row in predecessor["proof_cases"]["task_case_manifests"]
            if row["task_id"] == TASK_ID
        )
        current_manifest = next(
            row for row in generation["proof_cases"]["task_case_manifests"]
            if row["task_id"] == TASK_ID
        )
        self.assertEqual(len(current_manifest["cases"]), len(old_manifest["cases"]) + 3)
        self.assertEqual(
            generation["proof_cases"]["expanded_case_count"],
            predecessor["proof_cases"]["expanded_case_count"] + 3,
        )
        invalidation = generation["invalidation"]["authority_successor_invalidation"]
        self.assertEqual(invalidation["source_phase_id"], SOURCE_PHASE)
        self.assertEqual(invalidation["next_ready_phase_id"], SOURCE_PHASE)
        self.assertEqual(invalidation["invalidated_phase_count"], 178)

    def test_v91_rejects_mutable_snapshot_and_missing_input(self):
        module = load_module()
        with self.assertRaises(module.ValidationFailure):
            module.validate_regression_snapshot_successor(
                ROOT,
                payload=module.NORMATIVE_PROJECTION.replace(
                    f"historical_source_commit={V89_SOURCE_COMMIT}",
                    "historical_source_commit=WORKTREE",
                ),
            )
        generation = module.load_generation(ROOT)
        broken = copy.deepcopy(generation)
        task = io_task(broken["task_io"])
        task["paths"] = [
            row for row in task["paths"] if row["locator"] != SUCCESSOR_PATH
        ]
        with self.assertRaises(module.ValidationFailure):
            module.validate_generation(ROOT, broken)

    def test_v91_renderer_and_validator_report_current(self):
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
                msg=completed.stdout + completed.stderr,
            )
            self.assertEqual(json.loads(completed.stdout)["status"], "current")


if __name__ == "__main__":
    unittest.main()
