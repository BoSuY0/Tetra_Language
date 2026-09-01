#!/usr/bin/env python3
"""Product Orchestration V67 V1-042S authority-repair checks."""

from __future__ import annotations

import copy
import hashlib
import importlib.util
import json
from pathlib import Path
import re
import subprocess
import sys
import unittest


ROOT = Path(__file__).resolve().parents[3]
MODULE = ROOT / "scripts/release/v1_0/product_orchestration_v67.py"
VALIDATOR = ROOT / "scripts/release/v1_0/validate-v1-roadmap-v67.py"
V66_IO = ROOT / "docs/contracts/release/v1-roadmap-task-io.v66.json"
V66_MANIFEST = ROOT / "docs/contracts/release/v1-authority-manifest.v66.json"
V66_MANIFEST_SHA256 = (
    "555befeb276d1f52afad9fec1c236aca7c04bd0dc351b4f0baa483621e02b492"
)
TASK_ID = "V1-042S"
SOURCE_PHASE = "V1-042S#implementation"
OLD_RECEIPT = "reports/v1_0/security/seccomp-compiler-contract.v2.json"
RAW_RECEIPT = (
    "reports/v1_0/security/"
    "control-seal-seccomp-compiler-contract.v2.json"
)
DECISION_PATH = (
    ".workflow/tetra-v1-roadmap-ultra-rearchitecture/decisions/"
    "ADR-CONTROL-SEAL-EVIDENCE-V1.md"
)
DECISION_SHA256 = (
    "9646430c61d92ef9b583d30706811c30e11fe6ad5cec8e94419585732f22e713"
)
SUCCESSOR_PATH = (
    "docs/architecture/"
    "control_seal_seccomp_evidence_ownership_successor_v1.md"
)
SEMANTIC_SELECTOR = (
    "^(TestControlSealSuccessor.*|TestControlSealEvidenceV1.*|"
    "TestCaptureWorkerStartV2GoldenIsLiteralAndExact)$"
)
SEMANTIC_TEST_PATH = (
    ROOT / "tools/scriptstest/release_v10/control_seal_successor_semantic_test.go"
)
STATIC_OUTPUTS = (
    "docs/contracts/release/control-seal-seccomp-callsite-manifest.v1.json",
    "docs/contracts/release/control-seal-seccomp-policy-template.v3.json",
)
OBJECTS = "reports/v1_0/security/seccomp-objects-v2"
RESOLVED_OUTPUTS = (
    "reports/v1_0/kernel/"
    "control-seal-seccomp-candidate-resolved-policy.v3.json",
    "reports/v1_0/kernel/"
    "control-seal-seccomp-worker-resolved-policy.v3.json",
    "reports/v1_0/kernel/"
    "control-seal-seccomp-controller-resolved-policy.v3.json",
)
FINAL_OUTPUT = "reports/v1_0/kernel/control-seal-seccomp-final.v1.json"
DIRECTORY_OUTPUTS = (
    "tools/cmd/capture-terminal-seal",
    "tools/cmd/project-control-seal-archive",
    "tools/cmd/validate-terminal-seal",
    "tools/internal/controlseal",
    "tools/scriptstest/release_v10/testdata/control_seal_v3_runtime",
)


def load_module():
    if not MODULE.is_file():
        raise AssertionError("V67 control-seal authority renderer is unavailable")
    spec = importlib.util.spec_from_file_location("product_orchestration_v67", MODULE)
    if spec is None or spec.loader is None:
        raise AssertionError("V67 control-seal authority renderer is unavailable")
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


def command(task, command_id):
    return next(row for row in task["commands"] if row["id"] == command_id)


def option_value(argv, option):
    return argv[argv.index(option) + 1]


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


def semantic_test_names():
    return re.findall(
        r"^func (Test[A-Za-z0-9_]+)\(",
        SEMANTIC_TEST_PATH.read_text(encoding="utf-8"),
        flags=re.MULTILINE,
    )


class ProductOrchestrationV67V1042SAuthoritySuccessorTest(unittest.TestCase):
    def test_v66_is_immutable_and_contains_the_reproduced_contradictions(self):
        self.assertEqual(
            hashlib.sha256(V66_MANIFEST.read_bytes()).hexdigest(),
            V66_MANIFEST_SHA256,
        )
        task_io = json.loads(V66_IO.read_text(encoding="utf-8"))
        task = io_task(task_io)
        paths = {row["locator"]: row for row in task["paths"]}
        edges = {
            row["locator"]: row["producer_command_id"]
            for row in task["command_output_edges"]
        }

        compile_argv = command(task, f"{TASK_ID}.tdd.4")["argv"]
        verify_argv = command(task, f"{TASK_ID}.tdd.6")["argv"]
        self.assertEqual(option_value(compile_argv, "--receipt"), OLD_RECEIPT)
        self.assertEqual(
            option_value(verify_argv, "--compiler-receipt"), OLD_RECEIPT
        )
        self.assertEqual(paths[OLD_RECEIPT]["access"], "read")
        self.assertIsNone(paths[OLD_RECEIPT]["output_owner"])

        self.assertIn("--repo", command(task, f"{TASK_ID}.tdd.0")["argv"])
        old_selector = command(task, f"{TASK_ID}.tdd.1")["argv"][
            command(task, f"{TASK_ID}.tdd.1")["argv"].index("-run") + 1
        ]
        self.assertEqual(old_selector, "^TestControlSealSuccessorSemantic$")
        self.assertEqual(
            [name for name in semantic_test_names() if re.search(old_selector, name)],
            [],
        )

        for locator in STATIC_OUTPUTS:
            self.assertEqual(paths[locator]["availability_phase"], "evidence")
        for locator in (OBJECTS, *RESOLVED_OUTPUTS, FINAL_OUTPUT):
            self.assertEqual(edges[locator], f"{TASK_ID}.implementation_producer.0")
        for locator in DIRECTORY_OUTPUTS:
            self.assertEqual(paths[locator]["kind"], "file")

        manifest = json.loads(V66_MANIFEST.read_text(encoding="utf-8"))
        self.assertNotIn(
            DECISION_PATH,
            {row["path"] for row in manifest["source_rows"]},
        )
        self.assertIn(DECISION_PATH, paths)

    def test_v67_binds_one_disjoint_phase_correct_control_seal_transaction(self):
        module = load_module()
        generation = module.load_generation(ROOT)
        module.validate_generation(ROOT, generation)
        task = io_task(generation["task_io"])
        paths = {row["locator"]: row for row in task["paths"]}
        edges = {
            row["locator"]: row["producer_command_id"]
            for row in task["command_output_edges"]
        }

        self.assertEqual(paths[OLD_RECEIPT]["access"], "read")
        self.assertIsNone(paths[OLD_RECEIPT]["output_owner"])
        self.assertEqual(paths[RAW_RECEIPT], module._raw_receipt_output_path())
        self.assertIn(RAW_RECEIPT, task["generated_outputs"])
        self.assertIn(RAW_RECEIPT, task["declared_output_locators"])

        self.assertEqual(edges[RAW_RECEIPT], f"{TASK_ID}.tdd.4")
        self.assertEqual(edges[OBJECTS], f"{TASK_ID}.tdd.4")
        for locator in RESOLVED_OUTPUTS:
            self.assertEqual(edges[locator], f"{TASK_ID}.tdd.5")
        self.assertEqual(edges[FINAL_OUTPUT], f"{TASK_ID}.tdd.6")

        for locator in STATIC_OUTPUTS:
            self.assertEqual(paths[locator]["availability_phase"], "implementation")
            self.assertEqual(paths[locator]["consumption_phase"], "implementation")
        for locator in DIRECTORY_OUTPUTS:
            self.assertEqual(paths[locator]["kind"], "directory")
            self.assertEqual(paths[locator]["scope"], "recursive")
            self.assertEqual(paths[locator]["digest_rule"], "canonical-tree-sha256")

        tdd0 = command(task, f"{TASK_ID}.tdd.0")["argv"]
        self.assertEqual(
            tdd0,
            [
                "python3",
                "scripts/release/v1_0/verify-control-seal-successor.py",
                "--root",
                ".",
            ],
        )
        tdd1 = command(task, f"{TASK_ID}.tdd.1")["argv"]
        selector = tdd1[tdd1.index("-run") + 1]
        self.assertEqual(selector, SEMANTIC_SELECTOR)
        names = semantic_test_names()
        self.assertEqual(len(names), 14)
        self.assertEqual(
            [name for name in names if re.search(selector, name)],
            names,
        )
        compile_argv = command(task, f"{TASK_ID}.tdd.4")["argv"]
        verify_argv = command(task, f"{TASK_ID}.tdd.6")["argv"]
        self.assertEqual(option_value(compile_argv, "--receipt"), RAW_RECEIPT)
        self.assertEqual(
            option_value(verify_argv, "--compiler-receipt"), RAW_RECEIPT
        )

        detail = graph_task(generation["task_graph"])["authored_task_detail"]
        self.assertIn("E:" + SUCCESSOR_PATH, detail["files"])
        self.assertIn("G:" + RAW_RECEIPT, detail["files"])
        self.assertIn(module.IMPLEMENTATION_CLAUSE, detail["implement"][2])
        self.assertIn(module.NEGATIVE_CLAUSE, detail["forbidden"])
        self.assertIn(SUCCESSOR_PATH, paths)

        proof = proof_contract(generation["proof_modules"])
        claims = {
            row["output_locator_ids"][0]: row
            for row in proof["done_claims"]
            if row["claim_kind"] == "DECLARED_OUTPUT"
        }
        for locator in DIRECTORY_OUTPUTS:
            self.assertEqual(
                claims[locator]["predicate_module_id"],
                "DECLARED_TREE_OUTPUT_V1",
            )
        expected_producers = {
            RAW_RECEIPT: f"{TASK_ID}.tdd.4",
            OBJECTS: f"{TASK_ID}.tdd.4",
            **{locator: f"{TASK_ID}.tdd.5" for locator in RESOLVED_OUTPUTS},
            FINAL_OUTPUT: f"{TASK_ID}.tdd.6",
        }
        for locator, producer in expected_producers.items():
            self.assertEqual(claims[locator]["producer_command_ids"], [producer])
            self.assertEqual(
                claims[locator]["predicate_parameters"]["producer_command_id"],
                producer,
            )
        raw_claim = claims[RAW_RECEIPT]
        self.assertEqual(raw_claim["predicate_module_id"], "DECLARED_JSON_OUTPUT_V1")
        self.assertEqual(
            raw_claim["predicate_parameters"]["schema_id"],
            module._task_domain_json_schema_id(RAW_RECEIPT),
        )

        evidence = evidence_contract(generation["evidence"])
        requirements = {
            row["claim_id"]: row for row in evidence["task_specific_requirements"]
        }
        for locator, producer in expected_producers.items():
            requirement = requirements[claims[locator]["claim_id"]]
            self.assertEqual(requirement["ordered_command_ids"], [producer])
            self.assertEqual(
                requirement["artifact_validators"][0]["locator"], locator
            )

        catalog = {
            (row["task_id"], row["locator"]): row
            for row in generation["local_output_catalog"]["rows"]
        }
        for locator in STATIC_OUTPUTS:
            self.assertEqual(
                catalog[(TASK_ID, locator)]["availability_phase"],
                "implementation",
            )
        for locator in DIRECTORY_OUTPUTS:
            self.assertEqual(
                catalog[(TASK_ID, locator)]["content_contract_kind"], "TREE"
            )

        self.assertEqual(
            hashlib.sha256((ROOT / DECISION_PATH).read_bytes()).hexdigest(),
            DECISION_SHA256,
        )
        self.assertIn(DECISION_PATH, module.SOURCE_PATHS)
        self.assertIn(SUCCESSOR_PATH, module.SOURCE_PATHS)

    def test_v67_rejects_partial_phase_owner_kind_and_selector_mutations(self):
        module = load_module()
        generation = module.load_generation(ROOT)
        mutations = (
            lambda value: io_task(value["task_io"])["paths"].__setitem__(
                slice(None),
                [
                    row
                    for row in io_task(value["task_io"])["paths"]
                    if row["locator"] != RAW_RECEIPT
                ],
            ),
            lambda value: command(
                io_task(value["task_io"]), f"{TASK_ID}.tdd.4"
            )["argv"].__setitem__(
                command(io_task(value["task_io"]), f"{TASK_ID}.tdd.4")[
                    "argv"
                ].index("--receipt")
                + 1,
                OLD_RECEIPT,
            ),
            lambda value: next(
                row
                for row in io_task(value["task_io"])["command_output_edges"]
                if row["locator"] == OBJECTS
            ).update({"producer_command_id": f"{TASK_ID}.implementation_producer.0"}),
            lambda value: next(
                row
                for row in io_task(value["task_io"])["paths"]
                if row["locator"] == DIRECTORY_OUTPUTS[0]
            ).update({"kind": "file"}),
            lambda value: next(
                row
                for row in io_task(value["task_io"])["paths"]
                if row["locator"] == STATIC_OUTPUTS[0]
            ).update({"availability_phase": "evidence"}),
            lambda value: command(
                io_task(value["task_io"]), f"{TASK_ID}.tdd.1"
            )["argv"].__setitem__(
                command(io_task(value["task_io"]), f"{TASK_ID}.tdd.1")[
                    "argv"
                ].index("-run")
                + 1,
                "^TestControlSealSuccessorSemantic$",
            ),
        )
        for mutate in mutations:
            broken = copy.deepcopy(generation)
            mutate(broken)
            with self.assertRaises(module.ValidationFailure):
                module.validate_generation(ROOT, broken)

    def test_v67_invalidates_exactly_v1_042s_descendants(self):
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
        self.assertNotIn("V1-042#implementation", expected)

    def test_v67_renderer_validator_and_pointer_are_current(self):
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
            (ROOT / "docs/contracts/release/v1-authority-manifest.v67.json")
            .read_text(encoding="utf-8")
        )
        self.assertTrue(manifest["active"])
        self.assertEqual(manifest["manifest_version"], 67)
        self.assertEqual(manifest["predecessor"]["path"], module.V66_POINTER)
        self.assertEqual(
            manifest["predecessor"]["sha256"], V66_MANIFEST_SHA256
        )


if __name__ == "__main__":
    unittest.main()
