#!/usr/bin/env python3
"""Product Orchestration V19 dynamic-host successor checks."""

from __future__ import annotations

import hashlib
import importlib.util
import json
from pathlib import Path
import struct
import subprocess
import sys
import unittest


ROOT = Path(__file__).resolve().parents[3]
MODULE = ROOT / "scripts/release/v1_0/product_orchestration_v19.py"
VALIDATOR = ROOT / "scripts/release/v1_0/validate-v1-roadmap-v19.py"
V18_MANIFEST = ROOT / "docs/contracts/release/v1-authority-manifest.v18.json"
V18_MANIFEST_SHA256 = (
    "deebb88663381d240e67c1620d63b97110b7eba25d0ea7f26a8cb188b3b4dbf3"
)
V16_AUTHORITY = ROOT / "docs/architecture/native_toolchain_capsule_v16.md"
V16_AUTHORITY_SHA256 = (
    "b1d118c9783cccd132244b90458535e00b258e55db1b7828186146788a9080d8"
)
CAPABILITY_V1 = "CAP-NATIVE-BOOTSTRAP-HOST-PAIR-V1"
CAPABILITY_V2 = "CAP-NATIVE-BOOTSTRAP-HOST-PAIR-V2"


def canonical(value):
    return json.dumps(
        value, ensure_ascii=False, sort_keys=True, separators=(",", ":")
    ).encode()


def framed_digest(domain, value):
    payload = canonical(value)
    return hashlib.sha256(
        domain + struct.pack(">Q", len(payload)) + payload
    ).hexdigest()


def task_digest(domain, task_id, value):
    task = task_id.encode()
    payload = canonical(value)
    return hashlib.sha256(
        domain
        + struct.pack(">I", len(task))
        + task
        + struct.pack(">Q", len(payload))
        + payload
    ).hexdigest()


def load_module():
    spec = importlib.util.spec_from_file_location(
        "product_orchestration_v19", MODULE
    )
    if spec is None or spec.loader is None:
        raise AssertionError("V19 renderer is unavailable")
    module = importlib.util.module_from_spec(spec)
    sys.modules[spec.name] = module
    spec.loader.exec_module(module)
    return module


class ProductOrchestrationV19SuccessorTest(unittest.TestCase):
    def test_v16_and_v18_predecessor_bytes_are_immutable(self):
        self.assertEqual(
            hashlib.sha256(V16_AUTHORITY.read_bytes()).hexdigest(),
            V16_AUTHORITY_SHA256,
        )
        self.assertEqual(
            hashlib.sha256(V18_MANIFEST.read_bytes()).hexdigest(),
            V18_MANIFEST_SHA256,
        )

    def test_v19_validator_accepts_complete_published_generation(self):
        completed = subprocess.run(
            [sys.executable, str(VALIDATOR), "--check"],
            cwd=ROOT,
            check=False,
            text=True,
            capture_output=True,
        )
        self.assertEqual(
            completed.returncode, 0, completed.stdout + completed.stderr
        )
        report = json.loads(completed.stdout)
        self.assertEqual(report["status"], "PASS")
        self.assertEqual(report["product_task_count"], 140)
        self.assertEqual(report["bootstrap_task_count"], 6)
        self.assertEqual(report["phase_node_count"], 286)
        self.assertEqual(report["phase_cycle_count"], 0)
        self.assertEqual(report["host_capability"], CAPABILITY_V2)
        self.assertEqual(report["ready_phase_count"], 0)

    def test_v19_replaces_only_active_host_capability_with_dynamic_v2(self):
        module = load_module()
        generation = module.load_generation(ROOT)
        module.validate_generation(ROOT, generation)
        capabilities = {
            row["capability_id"]: row
            for row in generation["capabilities"]["capabilities"]
        }
        self.assertNotIn(CAPABILITY_V1, capabilities)
        capability = capabilities[CAPABILITY_V2]
        self.assertEqual(
            capability["profile_input"],
            "TD-010F-A8-PRODUCT-CAPSULE-V17 dynamic physical x86-64 host-pair profile",
        )
        self.assertEqual(
            capability["receipt_binding"],
            [
                "host_0_observation_sha256",
                "host_1_observation_sha256",
                "host_0_tpm_quote_sha256",
                "host_1_tpm_quote_sha256",
                "host_0_backing_root_id",
                "host_1_backing_root_id",
                "backend_registry_sha256",
                "independence_proof_sha256",
                "lease_pair_sha256",
            ],
        )
        historical = json.loads(V18_MANIFEST.read_text(encoding="utf-8"))
        self.assertEqual(historical["manifest_version"], 18)

    def test_v1_000h_and_v1_000b_use_selection_slots_and_no_cpu_aliases(self):
        module = load_module()
        generation = module.load_generation(ROOT)
        graph = {
            row["id"]: row for row in generation["task_graph"]["tasks"]
        }
        task_io = {
            row["task_id"]: row for row in generation["task_io"]["tasks"]
        }
        for task_id in ("V1-000H", "V1-000B"):
            self.assertEqual(
                graph[task_id]["evidence_external_requirements"],
                [CAPABILITY_V2],
            )
            self.assertEqual(
                [
                    path["locator"]
                    for path in task_io[task_id]["paths"]
                    if path["kind"] == "external"
                ],
                [CAPABILITY_V2],
            )
        commands = task_io["V1-000H"]["commands"]
        selector = next(
            row for row in commands if row["id"] == "V1-000H.tdd.1"
        )
        self.assertEqual(
            selector["argv"].count("--host-observation"), 2
        )
        qualifiers = [
            row
            for row in commands
            if row["id"] in {
                "V1-000H.tdd.2",
                "V1-000H.tdd.3",
                "V1-000H.tdd.4",
                "V1-000H.tdd.5",
            }
        ]
        self.assertEqual(len(qualifiers), 4)
        self.assertEqual(
            {
                (
                    row["argv"][row["argv"].index("--slot") + 1],
                    row["argv"][row["argv"].index("--seed") + 1],
                )
                for row in qualifiers
            },
            {
                ("HOST_0", "a"),
                ("HOST_0", "b"),
                ("HOST_1", "a"),
                ("HOST_1", "b"),
            },
        )
        active = json.dumps(
            {
                "graph": [graph["V1-000H"], graph["V1-000B"]],
                "io": [task_io["V1-000H"], task_io["V1-000B"]],
            },
            sort_keys=True,
        )
        for stale in (
            CAPABILITY_V1,
            "intel-qemu",
            "amd-bochs",
            "Intel N100",
            "AMD Zen",
        ):
            self.assertNotIn(stale, active)

    def test_v19_proofs_bind_v2_mutation_selectors_and_new_outputs(self):
        module = load_module()
        generation = module.load_generation(ROOT)
        modules = {
            row["task_id"]: row
            for row in generation["proof_modules"]["proof_contracts"]
        }
        cases = {
            row["task_id"]: row
            for row in generation["proof_cases"]["task_case_manifests"]
        }
        task_io = {
            row["task_id"]: row for row in generation["task_io"]["tasks"]
        }
        selector_sha = hashlib.sha256(CAPABILITY_V2.encode()).hexdigest()
        required_operators = {
            "OMIT",
            "EXPIRE",
            "DIGEST_SUBSTITUTE",
            "REPLAY",
            "OBSERVATION_SWAP",
            "LEASE_SUBSTITUTE",
            "BACKEND_SUBSTITUTE",
        }
        for task_id in ("V1-000H", "V1-000B"):
            family = next(
                row
                for row in modules[task_id]["universal_case_families"]
                if row["family_id"] == "U09-EXTERNAL-CAPABILITY"
            )
            self.assertEqual(family["selector_ids"], [CAPABILITY_V2])
            self.assertTrue(
                required_operators
                <= {
                    row["mutation_operator_id"]
                    for row in family["operator_bindings"]
                }
            )
            capability_cases = [
                row
                for row in cases[task_id]["cases"]
                if row["source_id"] == "U09-EXTERNAL-CAPABILITY"
            ]
            self.assertTrue(capability_cases)
            self.assertTrue(
                all(row["selector_id"] == CAPABILITY_V2 for row in capability_cases)
            )
            self.assertTrue(
                all(
                    row["selector_sha256"] == selector_sha
                    and row["case_id"].endswith(selector_sha)
                    for row in capability_cases
                )
            )
            outputs = sorted(
                path["locator"]
                for path in task_io[task_id]["paths"]
                if path.get("output_owner") == task_id
            )
            self.assertTrue(
                all(
                    row["evidence_output_locator_ids"] == outputs
                    for row in cases[task_id]["cases"]
                )
            )
        h_outputs = {
            path["locator"]
            for path in task_io["V1-000H"]["paths"]
            if path.get("output_owner") == "V1-000H"
        }
        self.assertIn(
            "docs/contracts/release/bootstrap-host-observation.v1.schema.json",
            h_outputs,
        )
        self.assertIn(
            "docs/contracts/release/bootstrap-vmm-feasibility.v2.schema.json",
            h_outputs,
        )
        self.assertIn(
            "tools/cmd/select-dynamic-bootstrap-host-pair", h_outputs
        )

    def test_v19_proof_profile_contract_and_case_digests_are_closed(self):
        module = load_module()
        generation = module.load_generation(ROOT)
        proof_modules = generation["proof_modules"]
        profile = dict(proof_modules["proof_profile"])
        actual_profile = profile.pop("proof_profile_sha256")
        expected_profile = framed_digest(
            b"tetra.v1.roadmap.proof-profile.v1\0", profile
        )
        self.assertEqual(actual_profile, expected_profile)
        manifests = {
            row["task_id"]: row
            for row in generation["proof_cases"]["task_case_manifests"]
        }
        for proof in proof_modules["proof_contracts"]:
            task_id = proof["task_id"]
            manifest = manifests[task_id]
            expected_cases = task_digest(
                b"tetra.v1.roadmap.task-proof-case-manifest.v1\0",
                task_id,
                {
                    "task_id": task_id,
                    "task_semantic_sha256": manifest[
                        "task_semantic_sha256"
                    ],
                    "cases": manifest["cases"],
                },
            )
            self.assertEqual(
                manifest["expanded_case_manifest_sha256"], expected_cases
            )
            self.assertEqual(
                proof["expanded_case_manifest_sha256"], expected_cases
            )
            projected = dict(proof)
            actual_contract = projected.pop("proof_contract_sha256")
            self.assertEqual(
                actual_contract,
                task_digest(
                    b"tetra.v1.roadmap.task-proof-contract.v1\0",
                    task_id,
                    projected,
                ),
            )

    def test_active_pointer_is_complete_and_published_last(self):
        module = load_module()
        self.assertEqual(module.ACTIVE_POINTER, module.OUTPUT_ORDER[-1])
        manifest = json.loads((ROOT / module.ACTIVE_POINTER).read_text())
        self.assertEqual(manifest["manifest_version"], 19)
        self.assertEqual(manifest["generation"], "product-orchestration-v19")
        self.assertEqual(manifest["predecessor"]["path"], module.V18_POINTER)
        self.assertEqual(
            manifest["predecessor"]["sha256"], V18_MANIFEST_SHA256
        )
        self.assertEqual(
            [row["path"] for row in manifest["content_rows"]],
            list(module.OUTPUT_ORDER[:-1]),
        )
        self.assertEqual(
            manifest["native_authority"]["decision_id"],
            "TD-010F-A8-PRODUCT-CAPSULE-V17",
        )


if __name__ == "__main__":
    unittest.main()
