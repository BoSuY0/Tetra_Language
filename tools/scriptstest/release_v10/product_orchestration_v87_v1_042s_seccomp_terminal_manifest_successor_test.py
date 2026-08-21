#!/usr/bin/env python3
"""Product Orchestration V87 seccomp terminal-manifest checks."""

from __future__ import annotations

import copy
import hashlib
import importlib.util
import json
from pathlib import Path
import sys
import unittest


ROOT = Path(__file__).resolve().parents[3]
MODULE = ROOT / "scripts/release/v1_0/product_orchestration_v87.py"
V86_MANIFEST = ROOT / "docs/contracts/release/v1-authority-manifest.v86.json"
V86_MANIFEST_SHA256 = (
    "c7c4b7b71ea4d1de5cb4af4cb0db63ac4e4d2f25e79a1c93c71648bc80339af5"
)
TASK_ID = "V1-042S"
OLD_SCHEMA = (
    "docs/contracts/release/"
    "control-seal-seccomp-callsite-manifest.v1.schema.json"
)
NEW_SCHEMA = (
    "docs/contracts/release/"
    "control-seal-seccomp-callsite-manifest.v2.schema.json"
)
SUCCESSOR = (
    "docs/architecture/"
    "control_seal_seccomp_terminal_manifest_successor_v1.md"
)
C17 = "docs/contracts/release/control-seal-capture-contract.v17.schema.json"


def load_module():
    if not MODULE.is_file():
        raise AssertionError("V87 seccomp terminal-manifest renderer is unavailable")
    spec = importlib.util.spec_from_file_location(
        "product_orchestration_v87", MODULE
    )
    if spec is None or spec.loader is None:
        raise AssertionError("V87 seccomp terminal-manifest renderer is unavailable")
    module = importlib.util.module_from_spec(spec)
    sys.modules[spec.name] = module
    spec.loader.exec_module(module)
    return module


def io_task(container):
    return next(row for row in container["tasks"] if row["task_id"] == TASK_ID)


def graph_task(container):
    return next(row for row in container["tasks"] if row["id"] == TASK_ID)


def role_items(schema):
    return schema["properties"]["roles"]["prefixItems"]


def role_message_counts(schema):
    return [
        row["allOf"][1]["properties"]["message_tuple_count"]["const"]
        for row in role_items(schema)
    ]


class ProductOrchestrationV87SeccompTerminalManifestTest(unittest.TestCase):
    def test_v86_is_immutable_and_binds_the_incompatible_v1_schema(self):
        self.assertEqual(
            hashlib.sha256(V86_MANIFEST.read_bytes()).hexdigest(),
            V86_MANIFEST_SHA256,
        )
        old_schema = json.loads((ROOT / OLD_SCHEMA).read_text(encoding="utf-8"))
        self.assertEqual(role_message_counts(old_schema), [8, 9, 10])

        c17 = json.loads((ROOT / C17).read_text(encoding="utf-8"))
        terminal = c17["properties"]["terminal_channel_profile"]["const"]
        actor_counts = {
            actor: sum(
                row["actor"] == actor for row in terminal["callsite_rows"]
            )
            for actor in ("CANDIDATE", "WORKER")
        }
        self.assertEqual(actor_counts, {"CANDIDATE": 10, "WORKER": 9})
        self.assertEqual(len(terminal["controller_callsite_rows"]), 12)

        predecessor = load_module()._V86.load_generation(ROOT)
        paths = {
            row["locator"]: row for row in io_task(predecessor["task_io"])["paths"]
        }
        self.assertIn(OLD_SCHEMA, paths)
        self.assertNotIn(NEW_SCHEMA, paths)

    def test_v87_adds_the_exact_v2_validation_schema(self):
        module = load_module()
        generation = module.load_generation(ROOT)
        module.validate_generation(ROOT, generation)

        schema = json.loads((ROOT / NEW_SCHEMA).read_text(encoding="utf-8"))
        self.assertEqual(schema, module.render_manifest_schema_v2(ROOT))
        self.assertEqual(role_message_counts(schema), [10, 9, 12])
        self.assertEqual(
            schema["$defs"]["role"]["properties"]["message_tuple_count"]["enum"],
            [9, 10, 12],
        )
        self.assertEqual(
            schema["properties"]["schema"]["const"],
            "tetra.control-seal.seccomp-callsite-manifest.v1",
        )
        self.assertEqual(schema["properties"]["abi"]["const"], 1)

        detail = graph_task(generation["task_graph"])["authored_task_detail"]
        self.assertIn("E:" + NEW_SCHEMA, detail["files"])
        self.assertIn("E:" + SUCCESSOR, detail["files"])
        self.assertNotIn("G:" + OLD_SCHEMA, detail["files"])

        paths = {
            row["locator"]: row
            for row in io_task(generation["task_io"])["paths"]
        }
        self.assertIn(NEW_SCHEMA, paths)
        self.assertIn(SUCCESSOR, paths)
        self.assertNotIn(OLD_SCHEMA, paths)

    def test_v87_recomputes_proof_and_exact_invalidation_closure(self):
        module = load_module()
        generation = module.load_generation(ROOT)
        module.validate_generation(ROOT, generation)
        predecessor = module._V86.load_generation(ROOT)
        self.assertEqual(
            generation["proof_cases"]["expanded_case_count"],
            predecessor["proof_cases"]["expanded_case_count"] + 3,
        )
        report = module.readiness_report(ROOT, generation)
        self.assertEqual(report["next_ready_phase"], "V1-042S#implementation")
        self.assertEqual(report["invalidated_phase_count"], 178)
        self.assertEqual(report["ready_phase_count"], 1)

    def test_v87_rejects_partial_or_false_terminal_manifest_authority(self):
        module = load_module()
        generation = module.load_generation(ROOT)
        broken = copy.deepcopy(generation)
        task = io_task(broken["task_io"])
        task["paths"] = [
            row for row in task["paths"] if row["locator"] != NEW_SCHEMA
        ]
        with self.assertRaises(module.ValidationFailure):
            module.validate_generation(ROOT, broken)

        schema = module.render_manifest_schema_v2(ROOT)
        role_items(schema)[2]["allOf"][1]["properties"][
            "message_tuple_count"
        ]["const"] = 10
        with self.assertRaises(module.ValidationFailure):
            module.validate_manifest_schema_v2(ROOT, schema)


if __name__ == "__main__":
    unittest.main()
