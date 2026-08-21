#!/usr/bin/env python3
"""Product Orchestration V74 execution-identity closure checks."""

from __future__ import annotations

import copy
import hashlib
import importlib.util
import json
from pathlib import Path
import sys
import unittest


ROOT = Path(__file__).resolve().parents[3]
MODULE = ROOT / "scripts/release/v1_0/product_orchestration_v74.py"
V73_MANIFEST = ROOT / "docs/contracts/release/v1-authority-manifest.v73.json"
V73_MANIFEST_SHA256 = (
    "933faa5ef7a984b51eaf89c802f2bf55aef94bb89a49a71f34d0da0ee13ec000"
)
C7 = ROOT / "docs/contracts/release/control-seal-capture-contract.v7.schema.json"
C7_SHA256 = "77250155984bbdea1dfaf14f1a0f39aba90ca73128beefbbe79cd2f6980e15cb"
TASK_ID = "V1-042S"
C8_PATH = "docs/contracts/release/control-seal-capture-contract.v8.schema.json"
SUCCESSOR = (
    "docs/architecture/"
    "control_seal_execution_identity_closure_successor_v1.md"
)
BOUND_FIELDS = (
    "attempt_binding_sha256",
    "execution_generation_id",
    "head_commit",
    "source_tree_sha256",
    "capture_producer_binding_sha256",
    "validator_executable_binding_sha256",
)


def load_module():
    if not MODULE.is_file():
        raise AssertionError("V74 execution-identity renderer is unavailable")
    spec = importlib.util.spec_from_file_location("product_orchestration_v74", MODULE)
    if spec is None or spec.loader is None:
        raise AssertionError("V74 execution-identity renderer is unavailable")
    module = importlib.util.module_from_spec(spec)
    sys.modules[spec.name] = module
    spec.loader.exec_module(module)
    return module


def io_task(container):
    return next(row for row in container["tasks"] if row["task_id"] == TASK_ID)


def graph_task(container):
    return next(row for row in container["tasks"] if row["id"] == TASK_ID)


class ProductOrchestrationV74ExecutionIdentityTest(unittest.TestCase):
    def test_v73_is_immutable_and_cannot_bind_required_runtime_identities(self):
        self.assertEqual(
            hashlib.sha256(V73_MANIFEST.read_bytes()).hexdigest(),
            V73_MANIFEST_SHA256,
        )
        self.assertEqual(hashlib.sha256(C7.read_bytes()).hexdigest(), C7_SHA256)
        c7 = json.loads(C7.read_text(encoding="utf-8"))
        for field in BOUND_FIELDS:
            self.assertNotIn(field, c7["required"])
            self.assertNotIn(field, c7["properties"])
        self.assertNotIn("dirty", c7["required"])
        self.assertNotIn("execution_identity_closure_profile", c7["required"])

    def test_v74_binds_attempt_generation_provenance_and_both_executables(self):
        module = load_module()
        generation = module.load_generation(ROOT)
        module.validate_generation(ROOT, generation)

        c8 = json.loads((ROOT / C8_PATH).read_text(encoding="utf-8"))
        self.assertEqual(
            c8["properties"]["schema"]["const"],
            "tetra.v1.control-seal-capture-contract.v8",
        )
        for field in BOUND_FIELDS:
            self.assertIn(field, c8["required"])
            self.assertIn(field, c8["properties"])
        self.assertEqual(c8["properties"]["dirty"], {"const": False})
        profile = c8["properties"][
            "execution_identity_closure_profile"
        ]["const"]
        self.assertEqual(profile, module.EXECUTION_IDENTITY_PROFILE)
        self.assertEqual(
            profile["capture_producer_runtime_check"],
            "SHA256_EXACT_CURRENT_EXECUTABLE_BYTES_EQUALS_CAPTURE_PRODUCER_BINDING",
        )
        self.assertEqual(
            profile["controller_runtime_check"],
            "SHA256_EXACT_CURRENT_EXECUTABLE_BYTES_EQUALS_CONTROLLER_ELF_SHA256",
        )
        self.assertEqual(
            profile["validator_runtime_check"],
            "SHA256_EXACT_CURRENT_EXECUTABLE_BYTES_EQUALS_VALIDATOR_EXECUTABLE_BINDING",
        )
        self.assertEqual(profile["path_fallback"], "FORBIDDEN")
        self.assertEqual(profile["repository_discovery"], "FORBIDDEN")
        self.assertEqual(profile["capture_producer_executable_fd"], 19)
        self.assertEqual(profile["validator_executable_fd"], 19)
        self.assertEqual(
            profile["executable_launch"],
            "EXECVEAT_FD19_EMPTY_PATH_AT_EMPTY_PATH",
        )

        self.assertEqual(
            c8["properties"]["producer_argv"]["const"][0],
            "tetra-control-seal-capture-v8",
        )
        self.assertEqual(
            c8["properties"]["validator_argv"]["const"][0],
            "tetra-control-seal-verify-v8",
        )
        closure = c8["properties"]["runtime_input_closure_profile"]["const"]
        self.assertEqual(closure["descriptor_count"], 15)
        self.assertEqual(closure["static_input_descriptor_count"], 14)
        self.assertEqual(closure["last_fd"], 19)
        executable = next(row for row in closure["rows"] if row["fd"] == 19)
        self.assertEqual(executable["role"], "CURRENT_EXECUTABLE")
        self.assertEqual(executable["kind"], "SEALED_REGULAR")
        self.assertEqual(
            c8["properties"]["producer_argv"]["const"][-2:],
            ["--current-executable-fd", "19"],
        )
        self.assertEqual(
            c8["properties"]["validator_argv"]["const"][-2:],
            ["--current-executable-fd", "19"],
        )
        detail = graph_task(generation["task_graph"])["authored_task_detail"]
        self.assertIn("E:" + C8_PATH, detail["files"])
        self.assertIn("E:" + SUCCESSOR, detail["files"])
        self.assertIn("C8->L4->S3->X3->Y2->V3", detail["implement"][2])
        self.assertNotIn("C7->L4->S3->X3->Y2->V3", detail["implement"][2])
        for field in BOUND_FIELDS:
            self.assertIn(field, detail["implement"][2])

    def test_v74_recomputes_proof_closure_and_preserves_commands(self):
        module = load_module()
        generation = module.load_generation(ROOT)
        module.validate_generation(ROOT, generation)
        predecessor = module._V73.load_generation(ROOT)
        task = io_task(generation["task_io"])
        predecessor_task = io_task(predecessor["task_io"])
        commands = {row["id"]: row["argv"] for row in task["commands"]}
        predecessor_commands = {
            row["id"]: row["argv"] for row in predecessor_task["commands"]
        }
        for command_id in [
            *(f"{TASK_ID}.tdd.{index}" for index in range(8)),
            f"{TASK_ID}.integration.0",
        ]:
            self.assertEqual(commands[command_id], predecessor_commands[command_id])

        paths = {row["locator"]: row for row in task["paths"]}
        for locator in (C8_PATH, SUCCESSOR):
            self.assertEqual(paths[locator]["access"], "read")
            self.assertIsNone(paths[locator]["output_owner"])
        proof = next(
            row
            for row in generation["proof_modules"]["proof_contracts"]
            if row["task_id"] == TASK_ID
        )
        inputs = next(
            row
            for row in proof["universal_case_families"]
            if row["family_id"] == "U02-INPUT"
        )["selector_ids"]
        for locator in (C8_PATH, SUCCESSOR):
            self.assertIn(locator, inputs)
        self.assertEqual(
            generation["proof_cases"]["expanded_case_count"],
            predecessor["proof_cases"]["expanded_case_count"] + 6,
        )

    def test_v74_rejects_missing_identity_or_unbound_runtime_check(self):
        module = load_module()
        generation = module.load_generation(ROOT)

        broken = copy.deepcopy(generation)
        task = io_task(broken["task_io"])
        task["paths"] = [
            row for row in task["paths"] if row["locator"] != C8_PATH
        ]
        with self.assertRaises(module.ValidationFailure):
            module.validate_generation(ROOT, broken)

        module = load_module()
        generation = module.load_generation(ROOT)
        broken_profile = copy.deepcopy(module.EXECUTION_IDENTITY_PROFILE)
        broken_profile["validator_runtime_check"] = "SELF_REPORTED"
        module.EXECUTION_IDENTITY_PROFILE = broken_profile
        with self.assertRaises(module.ValidationFailure):
            module.validate_generation(ROOT, generation)

        module = load_module()
        generation = module.load_generation(ROOT)
        broken = copy.deepcopy(generation)
        detail = graph_task(broken["task_graph"])["authored_task_detail"]
        detail["implement"][2] = detail["implement"][2].replace(
            "validator_executable_binding_sha256", "validator identity"
        )
        with self.assertRaises(module.ValidationFailure):
            module.validate_generation(ROOT, broken)

        c8 = json.loads((ROOT / C8_PATH).read_text(encoding="utf-8"))
        closure = c8["properties"]["runtime_input_closure_profile"]["const"]
        closure["rows"] = [row for row in closure["rows"] if row["fd"] != 19]
        original_load = module._load
        try:
            module._load = lambda root, relative: (
                copy.deepcopy(c8)
                if relative == C8_PATH
                else original_load(root, relative)
            )
            with self.assertRaises(module.ValidationFailure):
                module.validate_generation(ROOT, generation)
        finally:
            module._load = original_load

    def test_v74_keeps_exact_invalidation_and_single_ready_phase(self):
        module = load_module()
        generation = module.load_generation(ROOT)
        module.validate_generation(ROOT, generation)
        report = module.readiness_report(ROOT, generation)
        self.assertEqual(report["next_ready_phase"], "V1-042S#implementation")
        self.assertEqual(report["invalidated_phase_count"], 178)
        self.assertEqual(report["ready_phase_count"], 1)


if __name__ == "__main__":
    unittest.main()
