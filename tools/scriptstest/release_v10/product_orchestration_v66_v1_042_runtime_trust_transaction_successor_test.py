#!/usr/bin/env python3
"""Product Orchestration V66 V1-042 RTM transaction successor checks."""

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
MODULE = ROOT / "scripts/release/v1_0/product_orchestration_v66.py"
VALIDATOR = ROOT / "scripts/release/v1_0/validate-v1-roadmap-v66.py"
V65_IO = ROOT / "docs/contracts/release/v1-roadmap-task-io.v65.json"
V65_MANIFEST = ROOT / "docs/contracts/release/v1-authority-manifest.v65.json"
V65_MANIFEST_SHA256 = (
    "9305465ed7f83ad43771d9471233aa71a57839a7034d9bd9bc6689bc8d655005"
)
TASK_ID = "V1-042"
SOURCE_PHASE = "V1-042#implementation"
INVENTORY_PATH = "docs/contracts/runtime/runtime-object-trust-manifest.v1.json"
SUCCESSOR_PATH = (
    "docs/architecture/kernel_memrt_runtime_trust_transaction_successor_v1.md"
)


def load_module():
    if not MODULE.is_file():
        raise AssertionError("V66 RTM transaction successor renderer is unavailable")
    spec = importlib.util.spec_from_file_location("product_orchestration_v66", MODULE)
    if spec is None or spec.loader is None:
        raise AssertionError("V66 RTM transaction successor renderer is unavailable")
    module = importlib.util.module_from_spec(spec)
    sys.modules[spec.name] = module
    spec.loader.exec_module(module)
    return module


def io_task(container, task_id):
    return next(row for row in container["tasks"] if row["task_id"] == task_id)


def graph_task(container, task_id):
    return next(row for row in container["tasks"] if row["id"] == task_id)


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


class ProductOrchestrationV66V1042RuntimeTrustTransactionSuccessorTest(
    unittest.TestCase
):
    def test_v65_is_immutable_and_omits_the_atomic_inventory_output(self):
        self.assertEqual(
            hashlib.sha256(V65_MANIFEST.read_bytes()).hexdigest(),
            V65_MANIFEST_SHA256,
        )
        task_io = json.loads(V65_IO.read_text(encoding="utf-8"))
        task = io_task(task_io, TASK_ID)
        self.assertNotIn(
            INVENTORY_PATH,
            {row["locator"] for row in task["paths"]},
        )
        self.assertNotIn(INVENTORY_PATH, task["declared_output_locators"])

    def test_v66_binds_one_atomic_v1_042_inventory_transaction(self):
        module = load_module()
        generation = module.load_generation(ROOT)
        module.validate_generation(ROOT, generation)
        detail = graph_task(generation["task_graph"], TASK_ID)[
            "authored_task_detail"
        ]
        self.assertIn("G:" + INVENTORY_PATH, detail["files"])
        self.assertIn("E:" + SUCCESSOR_PATH, detail["files"])
        self.assertIn(module.IMPLEMENTATION_CLAUSE, detail["implement"][2])
        self.assertIn(module.NEGATIVE_CLAUSE, detail["forbidden"])

        task = io_task(generation["task_io"], TASK_ID)
        paths = {row["locator"]: row for row in task["paths"]}
        self.assertEqual(paths[INVENTORY_PATH], module._inventory_output_path())
        self.assertEqual(paths[SUCCESSOR_PATH], module._authority_read_path(SUCCESSOR_PATH))
        self.assertIn(INVENTORY_PATH, task["generated_outputs"])
        self.assertIn(INVENTORY_PATH, task["declared_output_locators"])
        edge = next(
            row for row in task["command_output_edges"]
            if row["locator"] == INVENTORY_PATH
        )
        self.assertEqual(edge, module._inventory_output_edge())

        proof = proof_contract(generation["proof_modules"], TASK_ID)
        claim = next(
            row for row in proof["done_claims"]
            if row.get("output_locator_ids") == [INVENTORY_PATH]
        )
        self.assertEqual(
            claim["producer_command_ids"], [module.IMPLEMENTATION_PRODUCER_ID]
        )
        evidence = evidence_contract(generation["evidence"], TASK_ID)
        self.assertIn(claim["claim_id"], evidence["claim_ids"])
        catalog = {
            (row["task_id"], row["locator"]): row
            for row in generation["local_output_catalog"]["rows"]
        }
        self.assertEqual(
            catalog[(TASK_ID, INVENTORY_PATH)]["availability_phase"],
            "implementation",
        )

    def test_v66_rejects_partial_rtm_output_and_proof_mutations(self):
        module = load_module()
        generation = module.load_generation(ROOT)
        mutations = (
            lambda value: io_task(value["task_io"], TASK_ID)["paths"].__setitem__(
                slice(None),
                [
                    row
                    for row in io_task(value["task_io"], TASK_ID)["paths"]
                    if row["locator"] != INVENTORY_PATH
                ],
            ),
            lambda value: next(
                row
                for row in io_task(value["task_io"], TASK_ID)[
                    "command_output_edges"
                ]
                if row["locator"] == INVENTORY_PATH
            ).update({"producer_command_id": "V1-042.producer.0"}),
            lambda value: proof_contract(value["proof_modules"], TASK_ID)[
                "done_claims"
            ].__setitem__(
                slice(None),
                [
                    row
                    for row in proof_contract(value["proof_modules"], TASK_ID)[
                        "done_claims"
                    ]
                    if row.get("output_locator_ids") != [INVENTORY_PATH]
                ],
            ),
        )
        for mutate in mutations:
            broken = copy.deepcopy(generation)
            mutate(broken)
            with self.assertRaises(module.ValidationFailure):
                module.validate_generation(ROOT, broken)

    def test_v66_invalidates_exactly_v1_042_descendants(self):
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
        self.assertNotIn("V1-032R#implementation", expected)

    def test_v66_renderer_validator_and_pointer_are_current(self):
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
            (ROOT / "docs/contracts/release/v1-authority-manifest.v66.json")
            .read_text(encoding="utf-8")
        )
        self.assertTrue(manifest["active"])
        self.assertEqual(manifest["manifest_version"], 66)
        self.assertEqual(manifest["predecessor"]["path"], module.V65_POINTER)
        self.assertEqual(
            manifest["predecessor"]["sha256"], V65_MANIFEST_SHA256
        )


if __name__ == "__main__":
    unittest.main()
