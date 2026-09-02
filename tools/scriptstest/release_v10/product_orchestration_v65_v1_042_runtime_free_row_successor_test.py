#!/usr/bin/env python3
"""Product Orchestration V65 Runtime owner FREE-row successor checks."""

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
MODULE = ROOT / "scripts/release/v1_0/product_orchestration_v65.py"
VALIDATOR = ROOT / "scripts/release/v1_0/validate-v1-roadmap-v65.py"
V64_GRAPH = ROOT / "docs/contracts/release/v1-roadmap-task-graph.v64.json"
V64_MANIFEST = ROOT / "docs/contracts/release/v1-authority-manifest.v64.json"
V64_MANIFEST_SHA256 = (
    "62d8c30a5aca1ee90c7631440494fed630a25ff42f3c6f23b0d5fd5077890172"
)
SOURCE_PHASE = "V1-042#implementation"
SUCCESSOR_PATH = (
    "docs/architecture/kernel_memrt_runtime_free_row_successor_v1.md"
)
AFFECTED_TASK_IDS = {
    "V1-042",
    "V1-043",
    "V1-063A",
    "V1-068F",
    "V1-073",
}


def load_module():
    if not MODULE.is_file():
        raise AssertionError("V65 Runtime FREE-row successor renderer is unavailable")
    spec = importlib.util.spec_from_file_location("product_orchestration_v65", MODULE)
    if spec is None or spec.loader is None:
        raise AssertionError("V65 Runtime FREE-row successor renderer is unavailable")
    module = importlib.util.module_from_spec(spec)
    sys.modules[spec.name] = module
    spec.loader.exec_module(module)
    return module


def graph_task(container, task_id):
    return next(row for row in container["tasks"] if row["id"] == task_id)


def io_task(container, task_id):
    return next(row for row in container["tasks"] if row["task_id"] == task_id)


def proof_contract(container, task_id):
    return next(
        row for row in container["proof_contracts"] if row["task_id"] == task_id
    )


def evidence_contract(container, task_id):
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


class ProductOrchestrationV65V1042RuntimeFreeRowSuccessorTest(
    unittest.TestCase
):
    def test_v64_is_immutable_and_contains_the_runtime_row_contradiction(self):
        self.assertEqual(
            hashlib.sha256(V64_MANIFEST.read_bytes()).hexdigest(),
            V64_MANIFEST_SHA256,
        )
        graph = json.loads(V64_GRAPH.read_text(encoding="utf-8"))
        implementation = graph_task(graph, "V1-042")["authored_task_detail"][
            "implement"
        ][2]
        self.assertIn("Initialize all five RuntimeDomainOwnerSlotV1 rows", implementation)
        self.assertIn(
            "load their class digests only from the final linker's TD-003-O union",
            implementation,
        )
        self.assertIn("leave handles two through five unpublished", implementation)
        for task_id, handle in (
            ("V1-043", "handle two"),
            ("V1-063A", "handle three"),
            ("V1-068F", "handle five"),
            ("V1-073", "handle four"),
        ):
            later = graph_task(graph, task_id)["authored_task_detail"]["implement"][2]
            self.assertIn(handle, later)
            self.assertIn("TD-003-O union", later)

    def test_v65_binds_the_exact_canonical_free_row_contract(self):
        module = load_module()
        generation = module.load_generation(ROOT)
        module.validate_generation(ROOT, generation)
        successor_graph_ids = set()
        successor_io_ids = set()
        for task in generation["task_graph"]["tasks"]:
            if "E:" + SUCCESSOR_PATH in task["authored_task_detail"]["files"]:
                successor_graph_ids.add(task["id"])
        for task in generation["task_io"]["tasks"]:
            paths = {row["locator"]: row for row in task["paths"]}
            if SUCCESSOR_PATH in paths:
                successor_io_ids.add(task["task_id"])
                self.assertEqual(
                    paths[SUCCESSOR_PATH], module._authority_read_path(SUCCESSOR_PATH)
                )
        self.assertEqual(successor_graph_ids, AFFECTED_TASK_IDS)
        self.assertEqual(successor_io_ids, AFFECTED_TASK_IDS)

        root_detail = graph_task(generation["task_graph"], "V1-042")[
            "authored_task_detail"
        ]
        self.assertIn(module.ROOT_IMPLEMENTATION_CLAUSE, root_detail["implement"][2])
        self.assertIn(module.HANDOFF_IMPLEMENTATION_CLAUSE, root_detail["implement"][2])
        self.assertIn(module.ROOT_NEGATIVE, root_detail["forbidden"])
        self.assertIn(module.HANDOFF_NEGATIVE, root_detail["forbidden"])
        for task_id in sorted(AFFECTED_TASK_IDS, key=str.encode):
            detail = graph_task(generation["task_graph"], task_id)[
                "authored_task_detail"
            ]
            task = io_task(generation["task_io"], task_id)
            proof = proof_contract(generation["proof_modules"], task_id)
            evidence = evidence_contract(generation["evidence"], task_id)
            self.assertIn(module.NEGATIVE_BY_TASK[task_id], detail["forbidden"])
            self.assertEqual(task["negative_tests"][0], detail["forbidden"])
            self.assertEqual(proof["forbidden_rules"][0]["summary"], detail["forbidden"])
            self.assertEqual(evidence["negative_tests"][0], detail["forbidden"])
            read_inputs = sorted(
                [row["locator"] for row in task["paths"] if row["access"] != "write"],
                key=str.encode,
            )
            self.assertTrue(
                all(
                    claim["input_locator_ids"] == read_inputs
                    for claim in proof["done_claims"]
                )
            )
            family = next(
                row
                for row in proof["universal_case_families"]
                if row["family_id"] == "U02-INPUT"
            )
            self.assertEqual(family["selector_ids"], read_inputs)
        for task_id, clause in module.ACTIVATION_CLAUSES.items():
            detail = graph_task(generation["task_graph"], task_id)[
                "authored_task_detail"
            ]
            self.assertIn(clause, detail["implement"][2])

    def test_v65_rejects_free_row_contract_and_input_closure_mutations(self):
        module = load_module()
        generation = module.load_generation(ROOT)
        mutations = (
            lambda value: graph_task(value["task_graph"], "V1-042")[
                "authored_task_detail"
            ]["implement"].__setitem__(
                2,
                graph_task(value["task_graph"], "V1-042")[
                    "authored_task_detail"
                ]["implement"][2].replace(module.ROOT_IMPLEMENTATION_CLAUSE, ""),
            ),
            lambda value: graph_task(value["task_graph"], "V1-043")[
                "authored_task_detail"
            ].update({"forbidden": "accept a noncanonical Runtime row"}),
            lambda value: next(
                row
                for row in io_task(value["task_io"], "V1-063A")["paths"]
                if row["locator"] == SUCCESSOR_PATH
            ).update({"access": "write"}),
            lambda value: proof_contract(value["proof_modules"], "V1-068F")
            ["universal_case_families"]
            [
                next(
                    index
                    for index, row in enumerate(
                        proof_contract(value["proof_modules"], "V1-068F")[
                            "universal_case_families"
                        ]
                    )
                    if row["family_id"] == "U02-INPUT"
                )
            ]
            .update({"selector_ids": []}),
        )
        for mutate in mutations:
            broken = copy.deepcopy(generation)
            mutate(broken)
            with self.assertRaises(module.ValidationFailure):
                module.validate_generation(ROOT, broken)

    def test_v65_invalidates_exactly_v1_042_descendants(self):
        module = load_module()
        generation = module.load_generation(ROOT)
        invalidation = generation["invalidation"]
        successor = invalidation["authority_successor_invalidation"]
        expected = descendants(invalidation, SOURCE_PHASE)
        self.assertEqual(successor["owner_task_id"], "V1-100")
        self.assertEqual(successor["source_phase_id"], SOURCE_PHASE)
        self.assertEqual(successor["next_ready_phase_id"], SOURCE_PHASE)
        self.assertEqual(successor["invalidated_phase_ids"], expected)
        self.assertEqual(successor["invalidated_phase_count"], len(expected))
        self.assertEqual(successor["decision_successor_path"], SUCCESSOR_PATH)
        for retained in (
            "V1-023I#implementation",
            "V1-032R#implementation",
            "V1-040#implementation",
            "V1-041#implementation",
            "V1-076A#implementation",
        ):
            self.assertNotIn(retained, expected)

    def test_v65_renderer_validator_and_pointer_are_current(self):
        module = load_module()
        self.assertEqual(module.ACTIVE_POINTER, module.OUTPUT_ORDER[-1])
        for argv in (
            [sys.executable, str(MODULE), "--check"],
            [sys.executable, str(VALIDATOR), "--check"],
        ):
            completed = subprocess.run(
                argv, cwd=ROOT, check=False, text=True, capture_output=True
            )
            self.assertEqual(
                completed.returncode, 0, completed.stdout + completed.stderr
            )
        manifest = json.loads(
            (ROOT / "docs/contracts/release/v1-authority-manifest.v65.json")
            .read_text(encoding="utf-8")
        )
        self.assertTrue(manifest["active"])
        self.assertEqual(manifest["manifest_version"], 65)
        self.assertEqual(manifest["predecessor"]["path"], module.V64_POINTER)
        self.assertEqual(manifest["predecessor"]["sha256"], V64_MANIFEST_SHA256)


if __name__ == "__main__":
    unittest.main()
