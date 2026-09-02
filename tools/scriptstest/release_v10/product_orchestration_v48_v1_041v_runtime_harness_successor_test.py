#!/usr/bin/env python3
"""Product Orchestration V48 V1-041V runtime harness successor checks."""

from __future__ import annotations

import copy
import hashlib
import importlib.util
import json
from pathlib import Path
import subprocess
import unittest


ROOT = Path(__file__).resolve().parents[3]
V47_MANIFEST = ROOT / "docs/contracts/release/v1-authority-manifest.v47.json"
V47_MANIFEST_SHA256 = (
    "a9b3f2956bf588b4e98ec71d0258826073715f4ab58a8b77b7002a8033e649b7"
)
MODULE = ROOT / "scripts/release/v1_0/product_orchestration_v48.py"
VALIDATOR = ROOT / "scripts/release/v1_0/validate-v1-roadmap-v48.py"
TASK_ID = "V1-041V"
SOURCE_PHASE = "V1-041V#implementation"
CAPABILITY_ID = "CAP-A8-QEMU-11-0-2-TCG-V1"
SUCCESSOR = (
    "docs/architecture/linux_trace_isolation_runtime_harness_successor_v1.md"
)
KERNEL = "reports/v1_0/security/bzImage-tetra-trace-v1"
INITRAMFS = "reports/v1_0/security/trace-isolation-initramfs.v1.cpio"
CONFIG = "runtime/kernel/linux_x64/configs/linux-6.18.38-tetra-v1.config"
TOOLCHAIN = "docs/release/v1_0/toolchain-lock.v2.json"
PROFILE = "a8-qemu-11.0.2-tcg-trace-isolation-v1"
PROFILE_SHA256 = (
    "612796d195d76b25f6921e38edbd3240e98da123dfa77f367e5798e197ddfe69"
)


def load_module():
    if not MODULE.is_file():
        raise AssertionError("V48 renderer is unavailable")
    spec = importlib.util.spec_from_file_location(
        "product_orchestration_v48", MODULE
    )
    if spec is None or spec.loader is None:
        raise AssertionError("V48 renderer is unavailable")
    module = importlib.util.module_from_spec(spec)
    spec.loader.exec_module(module)
    return module


def graph_task(container):
    return next(row for row in container["tasks"] if row["id"] == TASK_ID)


def io_task(container):
    return next(row for row in container["tasks"] if row["task_id"] == TASK_ID)


def descendants(nodes, edges, order, source):
    adjacency = {}
    for edge in edges:
        adjacency.setdefault(edge["source"], []).append(edge["target"])
    seen = {source}
    stack = [source]
    while stack:
        current = stack.pop()
        for target in adjacency.get(current, []):
            if target not in seen:
                seen.add(target)
                stack.append(target)
    return [node for node in order if node in seen]


class ProductOrchestrationV48V1041VRuntimeHarnessSuccessorTest(
    unittest.TestCase
):
    def test_v47_predecessor_bytes_are_immutable(self):
        self.assertEqual(
            hashlib.sha256(V47_MANIFEST.read_bytes()).hexdigest(),
            V47_MANIFEST_SHA256,
        )

    def test_v47_reproduces_unbootable_runtime_contract(self):
        task_io = json.loads(
            (ROOT / "docs/contracts/release/v1-roadmap-task-io.v47.json")
            .read_text(encoding="utf-8")
        )
        graph = json.loads(
            (ROOT / "docs/contracts/release/v1-roadmap-task-graph.v47.json")
            .read_text(encoding="utf-8")
        )
        paths = {row["locator"] for row in io_task(task_io)["paths"]}
        for required in (KERNEL, INITRAMFS, CONFIG, TOOLCHAIN):
            self.assertNotIn(required, paths)
        self.assertIn(
            "Boot the exact V1-041T image",
            " ".join(graph_task(graph)["authored_task_detail"]["implement"]),
        )
        sentinel = (
            ROOT
            / "tools/scriptstest/release_v10/testdata/trace_isolation/"
            "trace_isolation_init.c"
        ).read_text(encoding="utf-8")
        self.assertIn("TETRA_TRACE_BOOT_READY", sentinel)
        self.assertNotIn("execve", sentinel)
        old_successor = (
            ROOT / "docs/architecture/linux_trace_isolation_runtime_successor_v1.md"
        ).read_text(encoding="utf-8")
        self.assertNotIn(PROFILE_SHA256, old_successor)

    def test_v48_binds_runtime_inputs_overlay_and_exact_profile(self):
        module = load_module()
        generation = module.load_generation(ROOT)
        module.validate_generation(ROOT, generation)
        graph = graph_task(generation["task_graph"])
        task = io_task(generation["task_io"])
        paths = {row["locator"]: row for row in task["paths"]}
        for required in (SUCCESSOR, KERNEL, INITRAMFS, CONFIG, TOOLCHAIN):
            self.assertIn(required, paths)
        self.assertEqual(paths[KERNEL]["producer"], "V1-041T")
        self.assertEqual(paths[KERNEL]["consumption_phase"], "evidence")
        self.assertEqual(paths[INITRAMFS]["producer"], "V1-041T")
        self.assertEqual(paths[TOOLCHAIN]["producer"], "V1-000")
        implementation = graph["authored_task_detail"]["implement"][2]
        self.assertIn("exact V1-041T kernel", implementation)
        self.assertIn("immutable prefix", implementation)
        self.assertIn("rdinit=/runtime/init", implementation)
        self.assertNotIn("Boot the exact V1-041T image", implementation)

        capability = next(
            row for row in generation["capabilities"]["capabilities"]
            if row["capability_id"] == CAPABILITY_ID
        )
        self.assertEqual(capability["profile_input"], SUCCESSOR)
        self.assertEqual(capability["receipt_profile"], PROFILE)
        self.assertEqual(capability["machine_profile_sha256"], PROFILE_SHA256)
        self.assertEqual(
            generation["capabilities"]["schema"],
            "tetra.v1.external-capabilities.v47",
        )

    def test_v48_validator_rejects_runtime_input_or_profile_regression(self):
        module = load_module()
        generation = module.load_generation(ROOT)
        mutations = []

        candidate = copy.deepcopy(generation)
        io_task(candidate["task_io"])["paths"] = [
            row for row in io_task(candidate["task_io"])["paths"]
            if row["locator"] != KERNEL
        ]
        mutations.append(candidate)

        candidate = copy.deepcopy(generation)
        graph_task(candidate["task_graph"])["authored_task_detail"]["implement"][2] = (
            "Boot the exact V1-041T image."
        )
        mutations.append(candidate)

        candidate = copy.deepcopy(generation)
        next(
            row for row in candidate["capabilities"]["capabilities"]
            if row["capability_id"] == CAPABILITY_ID
        )["machine_profile_sha256"] = "0" * 64
        mutations.append(candidate)

        for candidate in mutations:
            with self.assertRaises(module.ValidationFailure):
                module.validate_generation(ROOT, candidate)

    def test_v48_invalidates_exact_v1_041v_descendants(self):
        module = load_module()
        generation = module.load_generation(ROOT)
        nodes, edges, order = module._PHASE_PROJECTION(generation["task_graph"])
        expected = descendants(nodes, edges, order, SOURCE_PHASE)
        successor = generation["invalidation"][
            "authority_successor_invalidation"
        ]
        self.assertEqual(successor["source_phase_id"], SOURCE_PHASE)
        self.assertEqual(successor["next_ready_phase_id"], SOURCE_PHASE)
        self.assertEqual(successor["invalidated_phase_ids"], expected)
        self.assertEqual(successor["invalidated_phase_count"], len(expected))
        for retained in (
            "V1-041T#implementation",
            "V1-061#implementation",
            "V1-076A#implementation",
        ):
            self.assertNotIn(retained, expected)

    def test_v48_renderer_and_validator_are_current(self):
        module = load_module()
        self.assertEqual(module.run(ROOT, write=False)["status"], "current")
        completed = subprocess.run(
            ["python3", str(VALIDATOR), "--check"],
            cwd=ROOT,
            check=False,
            text=True,
            capture_output=True,
        )
        self.assertEqual(completed.returncode, 0, completed.stderr)
        report = json.loads(completed.stdout)
        self.assertEqual(report["status"], "PASS")
        self.assertEqual(report["repository_local_phase_ids"], [SOURCE_PHASE])
        self.assertEqual(report["proof_ref_mismatch_count"], 0)
        self.assertEqual(report["machine_profile_sha256"], PROFILE_SHA256)


if __name__ == "__main__":
    unittest.main()
