#!/usr/bin/env python3
"""Product Orchestration V96 V1-045 producer-phase successor checks."""

from __future__ import annotations

import copy
import hashlib
import importlib.util
import json
import os
from pathlib import Path
import subprocess
import sys
import tempfile
import unittest


ROOT = Path(__file__).resolve().parents[3]
MODULE = ROOT / "scripts/release/v1_0/product_orchestration_v96.py"
VALIDATOR = ROOT / "scripts/release/v1_0/validate-v1-roadmap-v96.py"
V95_TASK_IO = ROOT / "docs/contracts/release/v1-roadmap-task-io.v95.json"
V95_MANIFEST = ROOT / "docs/contracts/release/v1-authority-manifest.v95.json"
V95_MANIFEST_SHA256 = (
    "a3912848ed51821934c2972c0bafe25b78a3a7477ac4e67fd7645628f2e758dc"
)
TASK_ID = "V1-045"
SOURCE_PHASE = "V1-045#implementation"
IMPLEMENTATION_PRODUCER = "V1-045.implementation_producer.0"
MEASUREMENT_PRODUCER = "V1-045.tdd.1"
VALIDATION_PRODUCER = "V1-045.tdd.2"
NUMERICAL_REPORT = "reports/v1_0/memory/numerical-closure.json"
ENVELOPE_REPORT = "reports/v1_0/kernel/pre-actor-closure.json"
ENVELOPE_PRODUCER = "V1-045.producer.0"
PROFILE = "docs/release/v1_0/perf-profile-linux-x64.v1.json"
MEASUREMENT_PLAN = "${TETRA_MEMORY_MEASUREMENT_PLAN}"
RAW_ROOT = "${TETRA_RAW_EVIDENCE}"
CAMPAIGN_DIR = RAW_ROOT + "/v1-045-memory-campaign"
CAMPAIGN = CAMPAIGN_DIR + "/campaign.json"
CALIBRATION_PREFLIGHT = RAW_ROOT + "/v1-045-memory-calibration-preflight.json"
CALIBRATION_ARGV = [
    "go",
    "run",
    "-buildvcs=false",
    "./tools/cmd/perf-env-calibrate",
    "--profile",
    PROFILE,
    "--phase",
    "pre",
    "--out",
    CALIBRATION_PREFLIGHT,
]
MEASUREMENT_ARGV = [
    "go",
    "run",
    "-buildvcs=false",
    "./tools/cmd/measure-memory-closure-v2",
    "--profile",
    PROFILE,
    "--plan",
    MEASUREMENT_PLAN,
    "--raw-dir",
    CAMPAIGN_DIR,
    "--out",
    CAMPAIGN,
]
VALIDATION_SCRIPT = (
    "set -euo pipefail; set -o noclobber; "
    "exec go run -buildvcs=false "
    "./tools/cmd/validate-performance-campaign "
    "--profile \"$1\" --campaign \"$2\" > \"$3\""
)
VALIDATION_ARGV = [
    "bash",
    "-c",
    VALIDATION_SCRIPT,
    "v1-045-validate-performance-campaign",
    PROFILE,
    CAMPAIGN,
    NUMERICAL_REPORT,
]
INTEGRATION_ARGV = [
    "go",
    "test",
    "-buildvcs=false",
    "./compiler/internal/buildruntime/memrt",
    "./compiler/internal/buildruntime/execkernel",
    "./compiler/internal/runtimeabi",
    "./compiler/tests/runtimeabi",
    "-count=1",
]
_MODULE = None
_GENERATION = None


def load_module():
    global _MODULE
    if _MODULE is not None:
        return _MODULE
    if not MODULE.is_file():
        raise AssertionError("V96 V1-045 producer-phase renderer is absent")
    spec = importlib.util.spec_from_file_location(
        "product_orchestration_v96", MODULE
    )
    if spec is None or spec.loader is None:
        raise AssertionError("V96 V1-045 producer-phase renderer is absent")
    module = importlib.util.module_from_spec(spec)
    sys.modules[spec.name] = module
    spec.loader.exec_module(module)
    _MODULE = module
    return module


def load_generation():
    global _GENERATION
    if _GENERATION is None:
        _GENERATION = load_module().load_generation(ROOT)
    return _GENERATION


def io_task(container, task_id=TASK_ID):
    return next(row for row in container["tasks"] if row["task_id"] == task_id)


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
        node
        for node in invalidation["phase_topological_order"]
        if node in seen
    ]


def execute_task(version):
    environment = os.environ.copy()
    environment["GOCACHE"] = str(
        ROOT / ".cache" / "go-build-v1-045-v96-controller"
    )
    environment["GOTMPDIR"] = str(
        ROOT / ".cache" / "go-tmp-v1-045-v96-controller"
    )
    Path(environment["GOCACHE"]).mkdir(parents=True, exist_ok=True)
    Path(environment["GOTMPDIR"]).mkdir(parents=True, exist_ok=True)
    with tempfile.TemporaryDirectory(
        prefix=".v1-045-v96-controller-", dir=ROOT.parent
    ) as temp_root:
        command = [
            "go",
            "run",
            "-buildvcs=false",
            "./tools/cmd/v1-roadmap-exec",
            "execute-task",
            "--task",
            TASK_ID,
            "--graph",
            (
                "docs/contracts/release/"
                f"v1-roadmap-task-graph.v{version}.json"
            ),
            "--task-io",
            (
                "docs/contracts/release/"
                f"v1-roadmap-task-io.v{version}.json"
            ),
            "--proof-registry",
            (
                "docs/contracts/release/"
                f"v1-roadmap-proof-modules.v{version}.json"
            ),
            "--private-stage",
            str(Path(temp_root) / "private-stage"),
        ]
        return subprocess.run(
            command,
            cwd=ROOT,
            env=environment,
            check=False,
            text=True,
            capture_output=True,
        )


def claim_for_output(contract, locator):
    return next(
        claim
        for claim in contract["done_claims"]
        if claim["claim_kind"] == "DECLARED_OUTPUT"
        and claim["output_locator_ids"] == [locator]
    )


def requirement_for_claim(contract, claim_id):
    return next(
        row
        for row in contract["task_specific_requirements"]
        if row["claim_id"] == claim_id
    )


class ProductOrchestrationV96V1045ProducerPhaseSuccessorTest(
    unittest.TestCase
):
    def test_v95_is_immutable_and_reproduces_the_live_defect(self):
        self.assertEqual(
            hashlib.sha256(V95_MANIFEST.read_bytes()).hexdigest(),
            V95_MANIFEST_SHA256,
        )
        task_io = json.loads(V95_TASK_IO.read_text(encoding="utf-8"))
        row = io_task(task_io)
        paths = {item["locator"]: item for item in row["paths"]}
        edges = {
            item["locator"]: item["producer_command_id"]
            for item in row["command_output_edges"]
        }
        self.assertEqual(
            paths[NUMERICAL_REPORT]["availability_phase"], "evidence"
        )
        self.assertEqual(
            paths[NUMERICAL_REPORT]["consumption_phase"], "evidence"
        )
        self.assertEqual(edges[NUMERICAL_REPORT], IMPLEMENTATION_PRODUCER)
        completed = execute_task(95)
        self.assertNotEqual(completed.returncode, 0)
        self.assertIn(
            f'implementation output edge "{NUMERICAL_REPORT}" '
            "lacks a task-owned writable path",
            completed.stdout + completed.stderr,
        )

    def test_v96_binds_the_exact_executable_numerical_evidence_pipeline(self):
        module = load_module()
        generation = load_generation()
        module.validate_generation(ROOT, generation)
        row = io_task(generation["task_io"])
        commands = {item["id"]: item for item in row["commands"]}
        paths = {item["locator"]: item for item in row["paths"]}
        edges = {
            item["locator"]: item["producer_command_id"]
            for item in row["command_output_edges"]
        }
        catalog = {
            item["locator"]: item
            for item in generation["local_output_catalog"]["rows"]
            if item["task_id"] == TASK_ID
        }
        self.assertEqual(
            paths[NUMERICAL_REPORT]["availability_phase"],
            "evidence",
        )
        self.assertEqual(
            paths[NUMERICAL_REPORT]["consumption_phase"],
            "evidence",
        )
        self.assertEqual(
            catalog[NUMERICAL_REPORT]["availability_phase"],
            "evidence",
        )
        self.assertEqual(edges[NUMERICAL_REPORT], VALIDATION_PRODUCER)
        self.assertEqual(
            paths[ENVELOPE_REPORT]["availability_phase"], "evidence"
        )
        self.assertEqual(
            paths[ENVELOPE_REPORT]["consumption_phase"], "evidence"
        )
        self.assertEqual(
            catalog[ENVELOPE_REPORT]["availability_phase"],
            "evidence",
        )
        self.assertEqual(edges[ENVELOPE_REPORT], ENVELOPE_PRODUCER)
        self.assertEqual(
            generation["task_io"]["environment_bindings"][
                "TETRA_MEMORY_MEASUREMENT_PLAN"
            ],
            {
                "empty_allowed": False,
                "required": True,
                "source": "typed-task-parameter",
                "type": "absolute-path",
            },
        )
        self.assertEqual(commands["V1-045.tdd.0"]["argv"], CALIBRATION_ARGV)
        self.assertEqual(
            commands["V1-045.tdd.0"]["environment_refs"],
            ["TETRA_RAW_EVIDENCE"],
        )
        self.assertEqual(commands[MEASUREMENT_PRODUCER]["argv"], MEASUREMENT_ARGV)
        self.assertEqual(
            commands[MEASUREMENT_PRODUCER]["environment_refs"],
            ["TETRA_MEMORY_MEASUREMENT_PLAN", "TETRA_RAW_EVIDENCE"],
        )
        self.assertEqual(commands[VALIDATION_PRODUCER]["argv"], VALIDATION_ARGV)
        self.assertEqual(
            commands[VALIDATION_PRODUCER]["environment_refs"],
            ["TETRA_RAW_EVIDENCE"],
        )
        self.assertEqual(
            commands["V1-045.integration.0"]["argv"],
            INTEGRATION_ARGV,
        )
        self.assertNotIn("-run", commands["V1-045.integration.0"]["argv"])

        proof = proof_contract(generation["proof_modules"])
        claim = claim_for_output(proof, NUMERICAL_REPORT)
        self.assertEqual(claim["producer_command_ids"], [VALIDATION_PRODUCER])
        aggregate = next(
            item
            for item in proof["done_claims"]
            if item["claim_kind"] == "TASK_AGGREGATE"
        )
        self.assertEqual(
            aggregate["producer_command_ids"],
            [ENVELOPE_PRODUCER, VALIDATION_PRODUCER],
        )

        evidence = evidence_contract(generation["evidence"])
        requirement = requirement_for_claim(evidence, claim["claim_id"])
        self.assertEqual(
            requirement["ordered_command_ids"],
            [VALIDATION_PRODUCER],
        )
        aggregate_requirement = next(
            item
            for item in evidence["task_specific_requirements"]
            if item["claim_id"] == "TASK.V1-045.DONE"
        )
        self.assertEqual(
            aggregate_requirement["ordered_command_ids"],
            [ENVELOPE_PRODUCER, VALIDATION_PRODUCER],
        )
        detail = next(
            item
            for item in generation["task_graph"]["tasks"]
            if item["id"] == TASK_ID
        )["authored_task_detail"]
        encoded_detail = json.dumps(detail, sort_keys=True)
        for stale in ("--report-dir", "<report>/memory", "Memory.*Parallel"):
            self.assertNotIn(stale, encoded_detail)
        self.assertEqual(
            detail["integration"],
            [" ".join(INTEGRATION_ARGV)],
        )

    def test_v96_rejects_edge_phase_proof_and_evidence_drift(self):
        module = load_module()
        generation = load_generation()
        proof = proof_contract(generation["proof_modules"])
        output_claim_id = claim_for_output(proof, NUMERICAL_REPORT)["claim_id"]
        mutations = (
            lambda value: next(
                item
                for item in io_task(value["task_io"])["command_output_edges"]
                if item["locator"] == NUMERICAL_REPORT
            ).update({"producer_command_id": IMPLEMENTATION_PRODUCER}),
            lambda value: next(
                item
                for item in io_task(value["task_io"])["paths"]
                if item["locator"] == NUMERICAL_REPORT
            ).update({"availability_phase": "implementation"}),
            lambda value: next(
                item
                for item in value["local_output_catalog"]["rows"]
                if item["task_id"] == TASK_ID
                and item["locator"] == NUMERICAL_REPORT
            ).update({"availability_phase": "implementation"}),
            lambda value: claim_for_output(
                proof_contract(value["proof_modules"]), NUMERICAL_REPORT
            ).update({"producer_command_ids": [IMPLEMENTATION_PRODUCER]}),
            lambda value: requirement_for_claim(
                evidence_contract(value["evidence"]), output_claim_id
            ).update({"ordered_command_ids": [IMPLEMENTATION_PRODUCER]}),
            lambda value: next(
                item
                for item in io_task(value["task_io"])["command_output_edges"]
                if item["locator"] == ENVELOPE_REPORT
            ).update({"producer_command_id": MEASUREMENT_PRODUCER}),
            lambda value: next(
                item
                for item in io_task(value["task_io"])["commands"]
                if item["id"] == "V1-045.tdd.0"
            ).update({"argv": ["go", "run", "./tools/cmd/perf-env-calibrate"]}),
            lambda value: next(
                item
                for item in io_task(value["task_io"])["commands"]
                if item["id"] == MEASUREMENT_PRODUCER
            ).update({"argv": ["go", "run", "./tools/cmd/measure-memory-closure-v2"]}),
            lambda value: next(
                item
                for item in io_task(value["task_io"])["commands"]
                if item["id"] == VALIDATION_PRODUCER
            ).update({"argv": ["go", "run", "./tools/cmd/validate-performance-campaign"]}),
            lambda value: next(
                item
                for item in io_task(value["task_io"])["commands"]
                if item["id"] == "V1-045.integration.0"
            ).update(
                {
                    "argv": [
                        "go",
                        "test",
                        "-buildvcs=false",
                        "./compiler/...",
                        "-run",
                        "Kernel.*Memory|Memory.*Parallel",
                        "-count=1",
                    ]
                }
            ),
        )
        for mutate in mutations:
            broken = copy.deepcopy(generation)
            mutate(broken)
            with self.assertRaises(module.ValidationFailure):
                module.validate_generation(ROOT, broken)

        broken = copy.deepcopy(generation)
        del broken["task_io"]["environment_bindings"][
            "TETRA_MEMORY_MEASUREMENT_PLAN"
        ]
        with self.assertRaises(module.ValidationFailure):
            module.validate_generation(ROOT, broken)

    def test_v96_implementation_stage_is_empty_and_succeeds(self):
        module = load_module()
        generation = load_generation()
        module.validate_generation(ROOT, generation)
        completed = execute_task(96)
        self.assertEqual(
            completed.returncode,
            0,
            completed.stdout + completed.stderr,
        )
        receipt = json.loads(completed.stdout)
        self.assertEqual(receipt["task_id"], TASK_ID)
        self.assertEqual(receipt["outputs"], [])

    def test_v96_invalidates_exactly_v1_045_descendants(self):
        module = load_module()
        generation = load_generation()
        successor = generation["invalidation"][
            "authority_successor_invalidation"
        ]
        expected = descendants(generation["invalidation"], SOURCE_PHASE)
        self.assertEqual(successor["owner_task_id"], "V1-100")
        self.assertEqual(successor["source_phase_id"], SOURCE_PHASE)
        self.assertEqual(successor["next_ready_phase_id"], SOURCE_PHASE)
        self.assertEqual(successor["invalidated_phase_ids"], expected)
        self.assertEqual(successor["invalidated_phase_count"], 176)
        self.assertIn("V1-045#evidence", expected)
        for retained in (
            "V1-044#implementation",
            "V1-062A#implementation",
            "V1-062R#implementation",
            "V1-076B#implementation",
            "V1-101#implementation",
        ):
            self.assertNotIn(retained, expected)

    def test_v96_renderer_validator_and_pointer_are_current(self):
        module = load_module()
        self.assertEqual(module.ACTIVE_POINTER, module.OUTPUT_ORDER[-1])
        for argv in (
            [sys.executable, "-B", str(MODULE), "--check"],
            [sys.executable, "-B", str(VALIDATOR), "--check"],
        ):
            completed = subprocess.run(
                argv,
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
        manifest = json.loads(
            (
                ROOT
                / "docs/contracts/release/v1-authority-manifest.v96.json"
            ).read_text(encoding="utf-8")
        )
        self.assertTrue(manifest["active"])
        self.assertEqual(manifest["manifest_version"], 96)
        self.assertEqual(manifest["predecessor"]["path"], module.V95_POINTER)
        self.assertEqual(
            manifest["predecessor"]["sha256"], V95_MANIFEST_SHA256
        )


if __name__ == "__main__":
    unittest.main()
