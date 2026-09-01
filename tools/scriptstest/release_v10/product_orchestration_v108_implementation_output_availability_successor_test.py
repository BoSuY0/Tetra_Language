#!/usr/bin/env python3
"""Product Orchestration V108 implementation-output checks."""

from __future__ import annotations

import copy
from collections import Counter
import hashlib
import importlib.util
import json
import os
from pathlib import Path, PurePosixPath
import subprocess
import sys
import tempfile
import unittest


ROOT = Path(__file__).resolve().parents[3]
MODULE = ROOT / "scripts/release/v1_0/product_orchestration_v108.py"
VALIDATOR = ROOT / "scripts/release/v1_0/validate-v1-roadmap-v108.py"
V107_TASK_IO = ROOT / "docs/contracts/release/v1-roadmap-task-io.v107.json"
V107_MANIFEST = ROOT / "docs/contracts/release/v1-authority-manifest.v107.json"
V107_MANIFEST_SHA256 = (
    "ff6bf1c282b02d9585f880912bd91f2202f0df38a326e928b1b75a26844e16eb"
)
REPAIR_ROWS_SHA256 = (
    "69775d136178d87327c152a00083d7b1c5b69f17190309d11662ae6d7a7b1b92"
)
EXPECTED_COUNTS = {
    "V1-066A": 9,
    "V1-067": 1,
    "V1-068F": 3,
    "V1-068T": 9,
    "V1-069C": 9,
    "V1-073A": 4,
    "V1-073E": 1,
    "V1-074": 6,
    "V1-075": 1,
    "V1-077": 1,
    "V1-080": 1,
    "V1-084H": 1,
    "V1-104": 2,
    "V1-113": 2,
    "V1-133": 2,
    "V1-135A": 3,
    "V1-135B": 13,
    "V1-142": 2,
    "V1-144A": 3,
    "V1-144B": 13,
    "V1-145": 1,
    "V1-146": 1,
}
SCOPE_LAYOUT = "compiler/internal/actorsrt/task_scope_layout_v1.go"
SCOPE_REPORT = "reports/v1_0/actors/actor-structured-contracts.json"
_MODULE = None
_GENERATION = None
_EXECUTION_RESULTS = None


def load_module():
    global _MODULE
    if _MODULE is not None:
        return _MODULE
    if not MODULE.is_file():
        raise AssertionError("V108 implementation-output renderer is absent")
    spec = importlib.util.spec_from_file_location(
        "product_orchestration_v108", MODULE
    )
    if spec is None or spec.loader is None:
        raise AssertionError("V108 implementation-output renderer is absent")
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


def io_task(container, task_id):
    return next(row for row in container["tasks"] if row["task_id"] == task_id)


def controller_mismatches(task_io):
    rows = set()
    for task in task_io["tasks"]:
        task_id = task["task_id"]
        producer = f"{task_id}.implementation_producer.0"
        paths = {}
        for path in task["paths"]:
            pure = PurePosixPath(path["locator"])
            valid_locator = (
                path["locator"]
                and "\\" not in path["locator"]
                and not pure.is_absolute()
                and ".." not in pure.parts
                and str(pure) == path["locator"]
            )
            if (
                path.get("access") in ("write", "read_write")
                and path.get("availability_phase") == "implementation"
                and (
                    path.get("producer") == task_id
                    or task_id in path.get("producer_closure", [])
                )
                and path.get("output_owner") == task_id
                and path.get("kind") in ("file", "directory")
                and valid_locator
            ):
                paths[path["locator"]] = path
            elif (
                path.get("access") in ("write", "read_write")
                and path.get("availability_phase") == "implementation"
                and (
                    path.get("producer") == task_id
                    or task_id in path.get("producer_closure", [])
                )
                and path.get("output_owner") == task_id
            ):
                rows.add((task_id, path["locator"]))
        for edge in task["command_output_edges"]:
            if edge["producer_command_id"] != producer:
                continue
            valid = (
                edge["locator"] in paths
                and edge.get("publication_boundary")
                == "PRIVATE_STAGE_BEFORE_INTEGRATION"
            )
            if not valid:
                rows.add((task_id, edge["locator"]))
    return tuple(sorted(rows))


def row_digest(rows):
    payload = "".join(f"{task_id}\t{locator}\n" for task_id, locator in rows)
    return hashlib.sha256(payload.encode("utf-8")).hexdigest()


def descendants(invalidation, sources):
    adjacency = {}
    for edge in invalidation["phase_edges"]:
        adjacency.setdefault(edge["source"], []).append(edge["target"])
    seen = set(sources)
    stack = list(sources)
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


def execute_tasks():
    global _EXECUTION_RESULTS
    if _EXECUTION_RESULTS is not None:
        return _EXECUTION_RESULTS
    cache_root = ROOT / ".cache"
    cache_root.mkdir(exist_ok=True)
    with tempfile.TemporaryDirectory(
        prefix=".v1-066a-v108-controller-", dir=cache_root
    ) as environment_root:
        environment = os.environ.copy()
        environment["GOCACHE"] = str(Path(environment_root) / "gocache")
        environment["GOTMPDIR"] = str(Path(environment_root) / "gotmp")
        Path(environment["GOCACHE"]).mkdir()
        Path(environment["GOTMPDIR"]).mkdir()
        executable = Path(environment_root) / "v1-roadmap-exec"
        build = subprocess.run(
            [
                "go",
                "build",
                "-buildvcs=false",
                "-o",
                str(executable),
                "./tools/cmd/v1-roadmap-exec",
            ],
            cwd=ROOT,
            env=environment,
            check=False,
            text=True,
            capture_output=True,
        )
        if build.returncode != 0:
            _EXECUTION_RESULTS = {"build": build}
            return _EXECUTION_RESULTS
        with tempfile.TemporaryDirectory(
            prefix=".v108-controller-stage-", dir=ROOT.parent
        ) as stage_root:
            results = {}
            for task_id in ("V1-066A", "V1-135B", "V1-144B"):
                command = [
                    str(executable),
                    "execute-task",
                    "--task",
                    task_id,
                    "--graph",
                    "docs/contracts/release/v1-roadmap-task-graph.v108.json",
                    "--task-io",
                    "docs/contracts/release/v1-roadmap-task-io.v108.json",
                    "--proof-registry",
                    "docs/contracts/release/v1-roadmap-proof-modules.v108.json",
                    "--private-stage",
                    str(Path(stage_root) / task_id / "private-stage"),
                ]
                results[task_id] = subprocess.run(
                    command,
                    cwd=ROOT,
                    env=environment,
                    check=False,
                    text=True,
                    capture_output=True,
                )
            _EXECUTION_RESULTS = results
            return _EXECUTION_RESULTS


class ProductOrchestrationV108ImplementationOutputTest(unittest.TestCase):
    def test_v107_is_immutable_and_has_the_exact_controller_mismatch_set(self):
        self.assertEqual(
            hashlib.sha256(V107_MANIFEST.read_bytes()).hexdigest(),
            V107_MANIFEST_SHA256,
        )
        task_io = json.loads(V107_TASK_IO.read_text(encoding="utf-8"))
        rows = controller_mismatches(task_io)
        self.assertEqual(len(rows), 88)
        self.assertEqual(Counter(task_id for task_id, _ in rows), EXPECTED_COUNTS)
        self.assertEqual(row_digest(rows), REPAIR_ROWS_SHA256)

    def test_v108_applies_only_the_exact_controller_repairs(self):
        module = load_module()
        generation = load_generation()
        module.validate_generation(ROOT, generation)
        predecessor = module._replace(
            copy.deepcopy(module.load_v107_generation(ROOT))
        )
        catalog_before = {
            (row["task_id"], row["locator"]): row
            for row in predecessor["local_output_catalog"]["rows"]
        }
        catalog_after = {
            (row["task_id"], row["locator"]): row
            for row in generation["local_output_catalog"]["rows"]
        }
        for task_id, locator in module.LOCAL_IMPLEMENTATION_ROWS:
            before_task = io_task(predecessor["task_io"], task_id)
            after_task = io_task(generation["task_io"], task_id)
            before_paths = {row["locator"]: row for row in before_task["paths"]}
            after_paths = {row["locator"]: row for row in after_task["paths"]}
            expected_path = copy.deepcopy(before_paths[locator])
            expected_path["availability_phase"] = "implementation"
            self.assertEqual(after_paths[locator], expected_path)
            expected_catalog = copy.deepcopy(catalog_before[(task_id, locator)])
            expected_catalog["availability_phase"] = "implementation"
            self.assertEqual(catalog_after[(task_id, locator)], expected_catalog)
            before_edge = next(
                row
                for row in before_task["command_output_edges"]
                if row["locator"] == locator
            )
            after_edge = next(
                row
                for row in after_task["command_output_edges"]
                if row["locator"] == locator
            )
            self.assertEqual(after_edge, before_edge)
        for task_id, locator in module.PUBLICATION_RECORD_ROWS:
            before_task = io_task(predecessor["task_io"], task_id)
            after_task = io_task(generation["task_io"], task_id)
            before_path = next(
                row for row in before_task["paths"] if row["locator"] == locator
            )
            after_path = next(
                row for row in after_task["paths"] if row["locator"] == locator
            )
            self.assertEqual(after_path, before_path)
            self.assertEqual(
                catalog_after[(task_id, locator)],
                catalog_before[(task_id, locator)],
            )
        for task_id, locator in module.PUBLICATION_EFFECT_ROWS:
            before_task = io_task(predecessor["task_io"], task_id)
            after_task = io_task(generation["task_io"], task_id)
            before_path = next(
                row for row in before_task["paths"] if row["locator"] == locator
            )
            expected_path = copy.deepcopy(before_path)
            expected_path["availability_phase"] = "evidence"
            expected_path["consumption_phase"] = "evidence"
            after_path = next(
                row for row in after_task["paths"] if row["locator"] == locator
            )
            self.assertEqual(after_path, expected_path)
            self.assertNotIn((task_id, locator), catalog_after)
        for task_id, locator in module.PUBLICATION_EDGE_ROWS:
            before_task = io_task(predecessor["task_io"], task_id)
            after_task = io_task(generation["task_io"], task_id)
            before_edge = next(
                row
                for row in before_task["command_output_edges"]
                if row["locator"] == locator
            )
            expected_edge = copy.deepcopy(before_edge)
            expected_edge["producer_command_id"] = f"{task_id}.tdd.0"
            after_edge = next(
                row
                for row in after_task["command_output_edges"]
                if row["locator"] == locator
            )
            self.assertEqual(after_edge, expected_edge)
        for task_id in module.AFFECTED_TASK_IDS:
            before = io_task(predecessor["task_io"], task_id)
            after = io_task(generation["task_io"], task_id)
            self.assertEqual(
                after["commands"],
                before["commands"],
            )
            expected = [*before["negative_tests"], module._negative_row(task_id)]
            self.assertEqual(after["negative_tests"], expected)

    def test_v108_removes_every_controller_mismatch(self):
        module = load_module()
        generation = load_generation()
        module.validate_generation(ROOT, generation)
        self.assertEqual(controller_mismatches(generation["task_io"]), ())
        scope = io_task(generation["task_io"], "V1-066A")
        paths = {row["locator"]: row for row in scope["paths"]}
        edges = {
            row["locator"]: row["producer_command_id"]
            for row in scope["command_output_edges"]
        }
        self.assertEqual(paths[SCOPE_LAYOUT]["availability_phase"], "implementation")
        self.assertEqual(paths[SCOPE_LAYOUT]["consumption_phase"], "evidence")
        self.assertEqual(paths[SCOPE_LAYOUT]["output_owner"], "V1-066A")
        self.assertEqual(
            edges[SCOPE_LAYOUT], "V1-066A.implementation_producer.0"
        )
        self.assertEqual(paths[SCOPE_REPORT]["availability_phase"], "evidence")
        self.assertEqual(edges[SCOPE_REPORT], "V1-066A.producer.0")

    def test_v108_keeps_publication_out_of_implementation(self):
        module = load_module()
        generation = load_generation()
        module.validate_generation(ROOT, generation)
        for task_id in module.PUBLICATION_TASK_IDS:
            task = io_task(generation["task_io"], task_id)
            implementation_edges = [
                row
                for row in task["command_output_edges"]
                if row["producer_command_id"]
                == f"{task_id}.implementation_producer.0"
            ]
            self.assertEqual(implementation_edges, [])
            for task_row, locator in module.PUBLICATION_EDGE_ROWS:
                if task_row != task_id:
                    continue
                edge = next(
                    row
                    for row in task["command_output_edges"]
                    if row["locator"] == locator
                )
                self.assertEqual(edge["producer_command_id"], f"{task_id}.tdd.0")
                self.assertEqual(
                    edge["publication_boundary"],
                    "AUTHENTICATED_EXTERNAL_COMMIT_OBSERVED",
                )
        report = module.readiness_report(ROOT, generation)
        self.assertFalse(report["external_publication_authorized"])
        results = execute_tasks()
        if "build" in results:
            build = results["build"]
            self.fail(build.stdout + build.stderr)
        for task_id in module.PUBLICATION_TASK_IDS:
            completed = results[task_id]
            self.assertEqual(
                completed.returncode,
                0,
                completed.stdout + completed.stderr,
            )

    def test_v108_rejects_repair_boundary_drift(self):
        module = load_module()
        generation = load_generation()
        module.validate_generation(ROOT, generation)
        mutations = (
            lambda value: next(
                row
                for row in io_task(value["task_io"], "V1-066A")["paths"]
                if row["locator"] == SCOPE_LAYOUT
            ).update({"availability_phase": "evidence"}),
            lambda value: next(
                row
                for row in io_task(value["task_io"], "V1-066A")["paths"]
                if row["locator"] == SCOPE_LAYOUT
            ).update({"consumption_phase": "implementation"}),
            lambda value: next(
                row
                for row in value["local_output_catalog"]["rows"]
                if row["task_id"] == "V1-066A"
                and row["locator"] == SCOPE_LAYOUT
            ).update({"availability_phase": "evidence"}),
            lambda value: next(
                row
                for row in io_task(value["task_io"], "V1-066A")["paths"]
                if row["locator"] == SCOPE_LAYOUT
            ).update({"output_owner": "V1-067"}),
            lambda value: next(
                row
                for row in io_task(value["task_io"], "V1-066A")[
                    "command_output_edges"
                ]
                if row["locator"] == SCOPE_LAYOUT
            ).update({"producer_command_id": "V1-066A.producer.0"}),
            lambda value: next(
                row
                for row in io_task(value["task_io"], "V1-135B")["paths"]
                if row["locator"]
                == "publication-effect://rc/01/authorization-signature"
            ).update({"availability_phase": "implementation"}),
            lambda value: next(
                row
                for row in io_task(value["task_io"], "V1-144B")[
                    "command_output_edges"
                ]
                if row["locator"]
                == "publication-effect://final/01/authorization-signature"
            ).update(
                {"producer_command_id": "V1-144B.implementation_producer.0"}
            ),
        )
        for mutate in mutations:
            broken = copy.deepcopy(generation)
            mutate(broken)
            with self.assertRaises(module.ValidationFailure):
                module.validate_generation(ROOT, broken)

    def test_v108_invalidates_the_exact_union_of_implementation_descendants(self):
        module = load_module()
        generation = load_generation()
        module.validate_generation(ROOT, generation)
        invalidation = generation["invalidation"]
        successor = invalidation["authority_successor_invalidation"]
        expected = descendants(invalidation, module.SOURCE_PHASE_IDS)
        self.assertEqual(successor["owner_task_id"], "V1-100")
        self.assertEqual(successor["source_phase_ids"], list(module.SOURCE_PHASE_IDS))
        self.assertEqual(successor["next_ready_phase_id"], module.NEXT_READY_PHASE)
        self.assertEqual(successor["invalidated_phase_ids"], expected)
        self.assertEqual(successor["invalidated_phase_count"], len(expected))

    def test_v108_controller_accepts_v1_066a_implementation_outputs(self):
        results = execute_tasks()
        if "build" in results:
            build = results["build"]
            self.fail(build.stdout + build.stderr)
        completed = results["V1-066A"]
        diagnostic = completed.stdout + completed.stderr
        self.assertNotIn(
            "lacks a task-owned writable path",
            diagnostic,
        )

    def test_v108_renderer_validator_and_pointer_are_current(self):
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
                ROOT / "docs/contracts/release/v1-authority-manifest.v108.json"
            ).read_text(encoding="utf-8")
        )
        self.assertTrue(manifest["active"])
        self.assertEqual(manifest["manifest_version"], 108)
        self.assertEqual(manifest["predecessor"]["path"], module.V107_POINTER)
        self.assertEqual(
            manifest["predecessor"]["sha256"], V107_MANIFEST_SHA256
        )


if __name__ == "__main__":
    unittest.main()
