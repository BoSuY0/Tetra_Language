#!/usr/bin/env python3
"""Product Orchestration V98 V1-050 implementation-boundary checks."""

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
MODULE = ROOT / "scripts/release/v1_0/product_orchestration_v98.py"
VALIDATOR = ROOT / "scripts/release/v1_0/validate-v1-roadmap-v98.py"
V97_TASK_IO = ROOT / "docs/contracts/release/v1-roadmap-task-io.v97.json"
V97_MANIFEST = ROOT / "docs/contracts/release/v1-authority-manifest.v97.json"
V97_MANIFEST_SHA256 = (
    "2264b5a5173ad6b0303506122b6d9bf886837e42661c9d511186d10cff3734c4"
)
TASK_ID = "V1-050"
SOURCE_PHASE = "V1-050#implementation"
NEXT_READY_PHASE = "V1-064Q#implementation"
IMPLEMENTATION_PRODUCER = "V1-050.implementation_producer.0"
EVIDENCE_PRODUCER = "V1-050.producer.0"
EVIDENCE_REPORT = "reports/v1_0/surface/base-waves.json"
REPAIR_PATHS = (
    "docs/contracts/surface/a11-lt1-n100-cap-v3.schema.json",
    "docs/contracts/surface/drm-broker-calibration.v1.schema.json",
    "docs/contracts/surface/drm-broker-message.v1.schema.json",
    "docs/contracts/surface/drm-broker-operation-catalog.v1.schema.json",
    "docs/contracts/surface/drm-broker-unsafe-manifest.v1.schema.json",
    "docs/contracts/surface/glibc-early-resolver-manifest.v1.schema.json",
    "docs/contracts/surface/host-bootstrap-receipt.v1.schema.json",
    "docs/contracts/surface/host-drm-ioctl-policy.v1.schema.json",
    "docs/contracts/surface/host-landlock-layers.v1.schema.json",
    "docs/contracts/surface/host-object-closure-manifest.v1.schema.json",
    "docs/contracts/surface/host-thread-factory.v1.schema.json",
    "docs/contracts/surface/peer-pidfd-ledger.v1.schema.json",
    "docs/contracts/surface/surface-peer-launch-receipt.v1.schema.json",
    "docs/release/v1_0/a11-lt1-n100-cap-v3.json",
    "docs/release/v1_0/drm-broker-operation-catalog.v1.json",
    "reports/v1_0/surface/drm-broker-build-receipt.json",
    "reports/v1_0/surface/drm-broker-independent-derivation.json",
    "reports/v1_0/surface/drm-broker-lifecycle-transcript.json",
    "reports/v1_0/surface/drm-broker-negative-corpus.json",
    "reports/v1_0/surface/drm-broker-source-derivation.json",
    "reports/v1_0/surface/drm-broker-static-verification.json",
    "reports/v1_0/surface/drm-broker-unsafe-manifest.json",
    "reports/v1_0/surface/glibc-early-resolver-manifest.json",
    "reports/v1_0/surface/host-bootstrap-receipt.json",
    "reports/v1_0/surface/host-clone-plan.json",
    "reports/v1_0/surface/host-drm-ioctl-policy.bin",
    "reports/v1_0/surface/host-drm-ioctl-policy.json",
    "reports/v1_0/surface/host-landlock-layers.json",
    "reports/v1_0/surface/host-object-closure.bin",
    "reports/v1_0/surface/host-object-closure.json",
    "reports/v1_0/surface/host-thread-factory.json",
    "reports/v1_0/surface/host-thread-join.json",
    "reports/v1_0/surface/peer-pidfd-ledger.json",
    "reports/v1_0/surface/source-built-anv-closure.json",
    "reports/v1_0/surface/surface-host-selected-dsos.json",
    "reports/v1_0/surface/surface-peer-launch-receipts.json",
    "runtime/surface/drm_broker",
    (
        "runtime/surface/host/linux_x64/patches/glibc/"
        "0001-rtld-pre-first-call-shstk.patch"
    ),
    (
        "runtime/surface/host/linux_x64/patches/glibc/"
        "0002-surface-fd-namespace.patch"
    ),
    (
        "runtime/surface/host/linux_x64/patches/libdrm/"
        "0001-tetra-broker-only.patch"
    ),
    (
        "runtime/surface/host/linux_x64/patches/mesa/"
        "0001-tetra-drm-broker-rpc.patch"
    ),
    (
        "runtime/surface/host/linux_x64/patches/mesa/"
        "0002-tetra-wsi-legacy-fence.patch"
    ),
    (
        "runtime/surface/host/linux_x64/patches/mesa/"
        "0003-tetra-host-thread-factory.patch"
    ),
    (
        "runtime/surface/host/linux_x64/patches/vulkan-loader/"
        "0001-tetra-fd-icd.patch"
    ),
    "runtime/surface/host/linux_x64/thread_factory_abi.h",
    "tools/cmd/calibrate-surface-drm-broker/main.go",
    "tools/cmd/validate-host-object-closure/main.go",
)
UPSTREAM_INPUTS = {
    "docs/contracts/release/native-bootstrap-source-lock.v2.schema.json": (
        "V1-000A",
        "file",
        "exact",
        "sha256-exact-bytes",
        "implementation",
    ),
    "docs/contracts/release/toolchain-lock.v2.schema.json": (
        "V1-000",
        "file",
        "exact",
        "sha256-exact-bytes",
        "implementation",
    ),
    "docs/release/v1_0/native-bootstrap-source-lock.v2.json": (
        "V1-000A",
        "file",
        "exact",
        "sha256-exact-bytes",
        "evidence",
    ),
    "docs/release/v1_0/toolchain-lock.v2.json": (
        "V1-000",
        "file",
        "exact",
        "sha256-exact-bytes",
        "evidence",
    ),
    "reports/v1_0/provenance/native-toolchain-v16/acquire.v1.json": (
        "V1-000",
        "file",
        "exact",
        "sha256-exact-bytes",
        "evidence",
    ),
    "reports/v1_0/provenance/native-toolchain-v16/publication-staging": (
        "V1-000",
        "directory",
        "recursive",
        "canonical-tree-sha256",
        "evidence",
    ),
    "reports/v1_0/provenance/native-toolchain-v16/source-amd": (
        "V1-000A",
        "directory",
        "recursive",
        "canonical-tree-sha256",
        "evidence",
    ),
    "reports/v1_0/provenance/native-toolchain-v16/source-intel": (
        "V1-000A",
        "directory",
        "recursive",
        "canonical-tree-sha256",
        "evidence",
    ),
}
PREDECESSOR = {
    "task_id": "V1-000",
    "phase": "evidence",
    "required_outcome": "DONE",
}
NEGATIVE_ROWS = (
    (
        "Reject any V1-050 implementation-producer edge whose task-I/O "
        "or local-catalog row is not implementation-available."
    ),
    (
        "Reject promotion of the Surface base-waves report out of evidence "
        "or replacement of its evidence producer."
    ),
    (
        "Reject V1-050 implementation readiness without exact "
        "V1-000 evidence completion."
    ),
    (
        "Reject omission, substitution or phase drift of any exact "
        "toolchain-lock, source-lock, source-CAS, capsule-tree or "
        "acquisition-receipt input."
    ),
)
_MODULE = None
_GENERATION = None


def load_module():
    global _MODULE
    if _MODULE is not None:
        return _MODULE
    if not MODULE.is_file():
        raise AssertionError("V98 V1-050 implementation renderer is absent")
    spec = importlib.util.spec_from_file_location(
        "product_orchestration_v98", MODULE
    )
    if spec is None or spec.loader is None:
        raise AssertionError("V98 V1-050 implementation renderer is absent")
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


def graph_task(container, task_id=TASK_ID):
    return next(row for row in container["tasks"] if row["id"] == task_id)


def expected_input(locator, fields):
    producer, kind, scope, digest_rule, availability = fields
    return {
        "locator": locator,
        "kind": kind,
        "role": "generated",
        "scope": scope,
        "access": "read",
        "producer": producer,
        "baseline_producer": producer,
        "output_owner": None,
        "producer_closure": [producer],
        "baseline_state": "producer_owned",
        "digest_rule": digest_rule,
        "availability_phase": availability,
        "consumption_phase": "implementation",
    }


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
        ROOT / ".cache" / "go-build-v1-050-v98-controller"
    )
    environment["GOTMPDIR"] = str(
        ROOT / ".cache" / "go-tmp-v1-050-v98-controller"
    )
    Path(environment["GOCACHE"]).mkdir(parents=True, exist_ok=True)
    Path(environment["GOTMPDIR"]).mkdir(parents=True, exist_ok=True)
    with tempfile.TemporaryDirectory(
        prefix=".v1-050-v98-controller-", dir=ROOT.parent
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
            f"docs/contracts/release/v1-roadmap-task-graph.v{version}.json",
            "--task-io",
            f"docs/contracts/release/v1-roadmap-task-io.v{version}.json",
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


class ProductOrchestrationV98V1050ImplementationBoundaryTest(
    unittest.TestCase
):
    def test_v97_is_immutable_and_reproduces_the_live_defect(self):
        self.assertEqual(
            hashlib.sha256(V97_MANIFEST.read_bytes()).hexdigest(),
            V97_MANIFEST_SHA256,
        )
        task_io = json.loads(V97_TASK_IO.read_text(encoding="utf-8"))
        row = io_task(task_io)
        paths = {item["locator"]: item for item in row["paths"]}
        edges = {
            item["locator"]: item["producer_command_id"]
            for item in row["command_output_edges"]
        }
        implementation_outputs = {
            locator
            for locator, producer in edges.items()
            if producer == IMPLEMENTATION_PRODUCER
        }
        mismatches = {
            locator
            for locator in implementation_outputs
            if paths[locator]["availability_phase"] != "implementation"
            or paths[locator]["consumption_phase"] != "implementation"
        }
        self.assertEqual(len(implementation_outputs), 60)
        self.assertEqual(mismatches, set(REPAIR_PATHS))
        completed = execute_task(97)
        self.assertNotEqual(completed.returncode, 0)
        self.assertIn(
            f'implementation output edge "{REPAIR_PATHS[0]}" '
            "lacks a task-owned writable path",
            completed.stdout + completed.stderr,
        )

    def test_v98_assigns_only_implementation_outputs_to_implementation(self):
        module = load_module()
        generation = load_generation()
        module.validate_generation(ROOT, generation)
        row = io_task(generation["task_io"])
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
        for locator in REPAIR_PATHS:
            self.assertEqual(
                paths[locator]["availability_phase"], "implementation"
            )
            self.assertEqual(
                paths[locator]["consumption_phase"], "implementation"
            )
            self.assertEqual(paths[locator]["output_owner"], TASK_ID)
            self.assertEqual(edges[locator], IMPLEMENTATION_PRODUCER)
            self.assertEqual(
                catalog[locator]["availability_phase"], "implementation"
            )
        self.assertEqual(paths[EVIDENCE_REPORT]["availability_phase"], "evidence")
        self.assertEqual(paths[EVIDENCE_REPORT]["consumption_phase"], "evidence")
        self.assertEqual(edges[EVIDENCE_REPORT], EVIDENCE_PRODUCER)
        self.assertEqual(
            catalog[EVIDENCE_REPORT]["availability_phase"], "evidence"
        )

    def test_v98_requires_exact_upstream_evidence_and_inputs(self):
        module = load_module()
        generation = load_generation()
        module.validate_generation(ROOT, generation)
        task = graph_task(generation["task_graph"])
        self.assertEqual(
            task["implementation_predecessors"].count(PREDECESSOR), 1
        )
        paths = {
            item["locator"]: item
            for item in io_task(generation["task_io"])["paths"]
        }
        for locator, fields in UPSTREAM_INPUTS.items():
            self.assertEqual(paths.get(locator), expected_input(locator, fields))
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
        self.assertTrue(set(UPSTREAM_INPUTS).issubset(inputs))
        for negative in NEGATIVE_ROWS:
            self.assertEqual(
                io_task(generation["task_io"])["negative_tests"].count(negative),
                1,
            )

    def test_v98_rejects_output_predecessor_and_input_drift(self):
        module = load_module()
        generation = load_generation()
        mutations = (
            lambda value: next(
                item
                for item in io_task(value["task_io"])["paths"]
                if item["locator"] == REPAIR_PATHS[0]
            ).update({"availability_phase": "evidence"}),
            lambda value: next(
                item
                for item in value["local_output_catalog"]["rows"]
                if item["task_id"] == TASK_ID
                and item["locator"] == REPAIR_PATHS[-1]
            ).update({"availability_phase": "evidence"}),
            lambda value: next(
                item
                for item in io_task(value["task_io"])["paths"]
                if item["locator"] == EVIDENCE_REPORT
            ).update({"availability_phase": "implementation"}),
            lambda value: graph_task(value["task_graph"])[
                "implementation_predecessors"
            ].remove(PREDECESSOR),
            lambda value: next(
                item
                for item in io_task(value["task_io"])["paths"]
                if item["locator"]
                == "docs/release/v1_0/toolchain-lock.v2.json"
            ).update({"producer": "authority-baseline"}),
            lambda value: next(
                item
                for item in io_task(value["task_io"])["paths"]
                if item["locator"].endswith("/source-amd")
            ).update({"scope": "exact"}),
        )
        for mutate in mutations:
            broken = copy.deepcopy(generation)
            mutate(broken)
            with self.assertRaises(module.ValidationFailure):
                module.validate_generation(ROOT, broken)

    def test_v98_removes_every_output_ownership_preflight_defect(self):
        module = load_module()
        generation = load_generation()
        module.validate_generation(ROOT, generation)
        completed = execute_task(98)
        diagnostic = completed.stdout + completed.stderr
        self.assertNotEqual(completed.returncode, 0)
        for locator in REPAIR_PATHS:
            self.assertNotIn(
                f'implementation output edge "{locator}" '
                "lacks a task-owned writable path",
                diagnostic,
            )

    def test_v98_invalidates_only_v1_050_descendants(self):
        module = load_module()
        generation = load_generation()
        successor = generation["invalidation"][
            "authority_successor_invalidation"
        ]
        expected = descendants(generation["invalidation"], SOURCE_PHASE)
        self.assertEqual(successor["owner_task_id"], "V1-100")
        self.assertEqual(successor["source_phase_id"], SOURCE_PHASE)
        self.assertEqual(successor["next_ready_phase_id"], NEXT_READY_PHASE)
        self.assertEqual(successor["invalidated_phase_ids"], expected)
        self.assertEqual(successor["invalidated_phase_count"], 118)
        for retained in (
            "V1-045#implementation",
            "V1-062A#implementation",
            "V1-062R#implementation",
            "V1-063A#implementation",
            "V1-076B#implementation",
            "V1-101#implementation",
        ):
            self.assertNotIn(retained, expected)

    def test_v98_renderer_validator_and_pointer_are_current(self):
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
                ROOT / "docs/contracts/release/v1-authority-manifest.v98.json"
            ).read_text(encoding="utf-8")
        )
        self.assertTrue(manifest["active"])
        self.assertEqual(manifest["manifest_version"], 98)
        self.assertEqual(manifest["predecessor"]["path"], module.V97_POINTER)
        self.assertEqual(
            manifest["predecessor"]["sha256"], V97_MANIFEST_SHA256
        )


if __name__ == "__main__":
    unittest.main()
