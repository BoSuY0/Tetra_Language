#!/usr/bin/env python3
"""Product Orchestration V63 shared-digest-cascade successor checks."""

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
MODULE = ROOT / "scripts/release/v1_0/product_orchestration_v63.py"
VALIDATOR = ROOT / "scripts/release/v1_0/validate-v1-roadmap-v63.py"
V62_MANIFEST = ROOT / "docs/contracts/release/v1-authority-manifest.v62.json"
V62_GRAPH = ROOT / "docs/contracts/release/v1-roadmap-task-graph.v62.json"
V62_IO = ROOT / "docs/contracts/release/v1-roadmap-task-io.v62.json"
V62_MANIFEST_SHA256 = (
    "ff6c1c946993efda2b5036e3dc6106613ae6294546aa5715e0323bd414127592"
)
SUCCESSOR_PATH = (
    "docs/architecture/shared_runtime_digest_cascade_authority_successor_v1.md"
)
ROOT_PHASES = (
    "V1-040#implementation",
    "V1-076A#implementation",
    "V1-032R#implementation",
)
CASCADE_NEGATIVE = (
    "Reject a mixed shared-digest cascade, any predecessor digest alias, or "
    "TOBJ/runtime-trust output not regenerated atomically from the exact "
    "successor values."
)

CASCADE_DIGESTS = {
    "45d7d2795cf0d0be67ee86f4852180673fc91f8800e2135be5ad9d3e83cadce0": "5d8e286ed8f554087e17df0961d736543e05126dda8d370e480b876bb00c7e0f",
    "f6cf13a0bfaa446e13209be0f9312269723dd025b1cf4cc77a17e9a20bcf16ee": "2f6799bd477f351a531f97122f9869141313a87db690dd0ed9e73e201cf7aee4",
    "d5b0dca3d8dbf32a4bb9514adf1fb0c8f1115f02eba964b2103ad349b4db5a66": "a2e08ad10360a80e0e8a70a32f5d3a02e32ec577036fd17a13e0d002bc7a80fd",
    "0a8f824b968890c1940997f07e946b55d5dfe5d6fe4a7cf4e44cb927bee60c51": "799907b9c19a18d5d442f9bbe2702afe2372d55dfe9c98f6a71185a92818cf31",
    "ef171655c76f3b48ba906cf541c6d622bf7b6ee18c2a1d4a41f8235e5c4e9227": "2b3b4e11ee3b719c7a039099bdc1018d6a2e29d4ac20e7811aa632d3b48eb852",
    "8a1912413d9fce0891630563e9777f5439818bc8b681f190740f780743493361": "8cb9cb7e3db7c95286d85394043827449295ad893c4e0961bf97160ea5c04414",
    "a6c7b94180961bcdc1662f8f9c547084ec0a1bc5da6874de6f1f1aedfef89dce": "0932b646eb3446b2d0ed257ff6177a000b4ebccb75337f6b1cfd0fea4ae7c8a3",
    "c071fee43c2ad3d082c319495ef56fbb22222d54b557f3da78b01dbed09a9c84": "55e6b472fdee3235568d09e4cc49a81e44d65a26fa574a03e0131fcb614d6aa0",
    "b6c761cb61a5201f11af220e773386311123b77c2d05512e68e62a6535b85048": "a49a971e815989f9881f573f6c41d3535bef8ce230cf0a50ce207c51d034ee06",
    "39bb0d75e6a7b5ae7f2df6a373fc0ede999636e15186af2698d55522f15bbc37": "a41a813644264ad00487c940b8d0cb986c4db6a6cf188de3eefba12745668404",
    "3a887690bf41c20123d46afec8f1dfdf10dc9885705dbbe63a28d6233d077c7d": "09bf882f9b35f6001fa138e33b21ab9754c8fd8f11ce827e20e6d47ade253736",
    "dd55e740e9109601792e6c3fd7a7d3afb53ed94c484520796b7a4d19b54eb9c3": "8665d29a0a7028d6b7ac996c17a1ebc78724620019ff191e557515d57592d71e",
    "445b80b3222433a66280f3a30b8530d9c6209d9dd1e685acd69b891e92c20dd9": "2884fb9ef341881805f908f955fb5c7107dc6b38d1e9b50ce061591fb65cf9a9",
    "c5551d50ec52a00dc65061a69325e450d9b17918bd66bd817996b3818919396d": "2dc4ba34e8a91e8ee9bd3776a72e08577696ee5cee88ed25447a65a57ec044d8",
    "c0af2b45eb58f91707dfda21e31ccaa0f128fad658b0a2e3e3b585d0dfb6aa33": "e4c96c549e46bbf59a11aa6b1dc043b6975c836cbea7608aa1bb320958c76260",
    "e0dc9d42494c07fa044a3db32c9929dfc2ab3b82266680641b1612b369fe6d9a": "13ea3bb87b0e0c2009a2adccd1527b2b8f3745891efc096673548b5c5df931f4",
    "417e431fc4f2f678347339a8240d536fd3e87c689e9e8f60b487f4185f25b320": "4c22118a369662423e855d40eb52dd3d493b7325a65f47e28f8de09d58f00415",
    "b2b37268d87a8bc0f9af0cf1624420a40edca650b3b8038e45f7f4ec38b590d9": "b4cb3583d3293f9aea64528901734c39b9130dc00f06fd96a6054890a20b0e39",
    "1ef6d8dda30c488d5e88339bba8268368f541f5add95f67d6d86d71f503cd9f0": "6353d7d351ad72e2d3c3311867f9fa66576feb880d777c402aa116b155a91aa2",
    "377b5544bbb6d24e6ff783af57a438a0f72bd1795239c4cffea7d0d2bb5f03af": "605110d7ae26d41787b439bdd8df62e41d66cc9df482970a61139d20758fecfa",
    "8ff9f22028681c83e0d140c18ad15fa505b896076856b9069c424d55acca64dc": "b09a3bf59ada83c5637203ffdf2ce57c7a6a7e95720850d156d4269d7541e136",
    "58ec85cdab3a7c347fc25de04c6ccfbaf12eed085e6a15bf0e74e2f2bccab3a2": "5fc432fe6125a0068cf51f89c11c95f18f6c4dbf462e963bc37eb6b0db6ad1ad",
    "9927d3dc8ffce6208fb842ffdeedcaa8a9af77008bf31687de89c6761922f974": "e122a79fab60b8b9da2870a5f4cc98257fa8c43f2c1be9c1ac5272a62ef0c7c2",
    "32eb15790579ccdf007deaabe7dd14327d79d5280650ea753a19ea3c7f40f09c": "e8f4b5e4a01b474e1cd6a7c264a3dd5bc0bd7af54e0ccf25ea5e4851b29fbda0",
}

AFFECTED_TASK_IDS = {
    "V1-023A", "V1-032R", "V1-040", "V1-041", "V1-042", "V1-043",
    "V1-063A", "V1-066A", "V1-067", "V1-068F", "V1-069A", "V1-071",
    "V1-072", "V1-073", "V1-073R", "V1-076A", "V1-076B", "V1-087S",
}


def load_module():
    spec = importlib.util.spec_from_file_location("product_orchestration_v63", MODULE)
    if spec is None or spec.loader is None:
        raise AssertionError("V63 renderer is unavailable")
    module = importlib.util.module_from_spec(spec)
    sys.modules[spec.name] = module
    spec.loader.exec_module(module)
    return module


def graph_task(container, task_id):
    return next(row for row in container["tasks"] if row["id"] == task_id)


def io_task(container, task_id):
    return next(row for row in container["tasks"] if row["task_id"] == task_id)


def affected_digests(value):
    encoded = json.dumps(value, sort_keys=True)
    return {old for old in CASCADE_DIGESTS if old in encoded}


def descendants_union(invalidation, sources):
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
        node for node in invalidation["phase_topological_order"] if node in seen
    ]


class ProductOrchestrationV63SharedDigestCascadeSuccessorTest(unittest.TestCase):
    def test_v62_is_immutable_and_reproduces_the_mixed_digest_authority(self):
        self.assertEqual(
            hashlib.sha256(V62_MANIFEST.read_bytes()).hexdigest(),
            V62_MANIFEST_SHA256,
        )
        for relative in (
            "docs/architecture/memory_language_api_v1.md",
            "docs/architecture/execution_kernel_v1.md",
            "docs/architecture/execution_kernel_memrt_binding_v1.md",
            "docs/architecture/actor_task_program_registry_v1.md",
        ):
            self.assertIn(
                "PENDING_SHARED_DIGEST_CASCADE",
                (ROOT / relative).read_text(encoding="utf-8"),
            )
        graph = json.loads(V62_GRAPH.read_text(encoding="utf-8"))
        affected = {
            task["id"] for task in graph["tasks"] if affected_digests(task)
        }
        self.assertEqual(affected, AFFECTED_TASK_IDS)
        task_io = json.loads(V62_IO.read_text(encoding="utf-8"))
        for task_id in affected:
            task = graph_task(graph, task_id)
            for old in affected_digests(task):
                encoded = json.dumps(task, sort_keys=True)
                self.assertIn(old, encoded)
                self.assertNotIn(CASCADE_DIGESTS[old], encoded)
            self.assertNotIn("E:" + SUCCESSOR_PATH, task["authored_task_detail"]["files"])
            self.assertNotIn(
                SUCCESSOR_PATH,
                {row["locator"] for row in io_task(task_io, task_id)["paths"]},
            )
        tobj = (ROOT / "compiler/internal/format/tobj/contract_digests_v1.go").read_text()
        for old in (
            "c5551d50ec52a00dc65061a69325e450d9b17918bd66bd817996b3818919396d",
            "c0af2b45eb58f91707dfda21e31ccaa0f128fad658b0a2e3e3b585d0dfb6aa33",
            "b2b37268d87a8bc0f9af0cf1624420a40edca650b3b8038e45f7f4ec38b590d9",
            "377b5544bbb6d24e6ff783af57a438a0f72bd1795239c4cffea7d0d2bb5f03af",
        ):
            self.assertIn(old, tobj)
        inventory = json.loads(
            (ROOT / "docs/contracts/runtime/runtime-object-trust-manifest.v1.json").read_text()
        )
        expected = {
            9: "c5551d50ec52a00dc65061a69325e450d9b17918bd66bd817996b3818919396d",
            11: "c0af2b45eb58f91707dfda21e31ccaa0f128fad658b0a2e3e3b585d0dfb6aa33",
            18: "b2b37268d87a8bc0f9af0cf1624420a40edca650b3b8038e45f7f4ec38b590d9",
            22: "377b5544bbb6d24e6ff783af57a438a0f72bd1795239c4cffea7d0d2bb5f03af",
        }
        for declaration in inventory["declarations"]:
            rows = {
                row["kind"]: row["digest"].removeprefix("sha256:")
                for row in declaration["object_contract_rows"]
            }
            self.assertEqual({kind: rows[kind] for kind in expected}, expected)

    def test_v63_recomputes_literal_lf_blocks_and_binds_every_affected_task(self):
        module = load_module()
        self.assertEqual(module.recompute_architecture_cascade(ROOT), CASCADE_DIGESTS)
        generation = module.load_generation(ROOT)
        module.validate_generation(ROOT, generation)
        for task_id in AFFECTED_TASK_IDS:
            task = graph_task(generation["task_graph"], task_id)
            encoded = json.dumps(task, sort_keys=True)
            self.assertFalse(affected_digests(task))
            self.assertTrue(any(new in encoded for new in CASCADE_DIGESTS.values()))
            self.assertIn("E:" + SUCCESSOR_PATH, task["authored_task_detail"]["files"])
            paths = {
                row["locator"]: row
                for row in io_task(generation["task_io"], task_id)["paths"]
            }
            self.assertEqual(paths[SUCCESSOR_PATH]["access"], "read")
            self.assertEqual(paths[SUCCESSOR_PATH]["scope"], "exact")
        root_graph = graph_task(generation["task_graph"], "V1-032R")
        root_io = io_task(generation["task_io"], "V1-032R")
        self.assertIn(CASCADE_NEGATIVE, root_graph["authored_task_detail"]["forbidden"])
        self.assertIn(CASCADE_NEGATIVE, root_io["negative_tests"][0])
        implementation = "\n".join(root_graph["authored_task_detail"]["implement"])
        for phrase in (
            "kinds 9 and 14..17",
            "kind 11",
            "kind 18",
            "kind 22",
            "kind 23",
            "kind 24",
            "kind 25",
            "kind 26",
            "kind 32",
            "regenerate all four Linux RTM declarations",
        ):
            self.assertIn(phrase, implementation)

    def test_v63_rejects_digest_input_negative_and_invalidation_drift(self):
        module = load_module()
        generation = module.load_generation(ROOT)
        old_process = "c0af2b45eb58f91707dfda21e31ccaa0f128fad658b0a2e3e3b585d0dfb6aa33"
        new_process = CASCADE_DIGESTS[old_process]
        mutations = (
            lambda value: io_task(value["task_io"], "V1-032R").__setitem__(
                "paths",
                [
                    row for row in io_task(value["task_io"], "V1-032R")["paths"]
                    if row["locator"] != SUCCESSOR_PATH
                ],
            ),
            lambda value: graph_task(value["task_graph"], "V1-042")["authored_task_detail"]["implement"].__setitem__(
                2,
                graph_task(value["task_graph"], "V1-042")["authored_task_detail"]["implement"][2].replace(
                    new_process, old_process
                ),
            ),
            lambda value: graph_task(value["task_graph"], "V1-032R")["authored_task_detail"].__setitem__(
                "forbidden",
                graph_task(value["task_graph"], "V1-032R")["authored_task_detail"]["forbidden"].replace(
                    " " + CASCADE_NEGATIVE, ""
                ),
            ),
            lambda value: value["invalidation"]["authority_successor_invalidation"]["invalidated_phase_ids"].append(
                "V1-001#implementation"
            ),
        )
        for mutate in mutations:
            broken = copy.deepcopy(generation)
            mutate(broken)
            with self.assertRaises(module.ValidationFailure):
                module.validate_generation(ROOT, broken)

    def test_v63_invalidates_the_exact_multi_root_union_and_is_current(self):
        module = load_module()
        generation = module.load_generation(ROOT)
        successor = generation["invalidation"]["authority_successor_invalidation"]
        expected = descendants_union(generation["invalidation"], ROOT_PHASES)
        self.assertEqual(successor["source_phase_ids"], list(ROOT_PHASES))
        self.assertEqual(successor["source_phase_id"], ROOT_PHASES[0])
        self.assertEqual(successor["next_ready_phase_id"], ROOT_PHASES[0])
        self.assertEqual(successor["invalidated_phase_ids"], expected)
        self.assertEqual(successor["invalidated_phase_count"], len(expected))
        self.assertEqual(len(expected), 230)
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


if __name__ == "__main__":
    unittest.main()
