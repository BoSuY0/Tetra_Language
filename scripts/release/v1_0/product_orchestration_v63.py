#!/usr/bin/env python3
"""Publish V63 with the exact shared runtime digest cascade."""

from __future__ import annotations

import argparse
import copy
import gc
import hashlib
import importlib.util
import json
import os
from pathlib import Path
import re
import shutil
import tempfile
from typing import Any


class ValidationFailure(RuntimeError):
    """The V63 successor is partial, stale, or authority-incompatible."""


ROOT = Path(__file__).resolve().parents[3]
V62_MODULE_PATH = ROOT / "scripts/release/v1_0/product_orchestration_v62.py"
V62_POINTER = "docs/contracts/release/v1-authority-manifest.v62.json"
V62_POINTER_SHA256 = (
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
NEXT_READY_PHASE = ROOT_PHASES[0]
AFFECTED_TASK_IDS = {
    "V1-023A", "V1-032R", "V1-040", "V1-041", "V1-042", "V1-043",
    "V1-063A", "V1-066A", "V1-067", "V1-068F", "V1-069A", "V1-071",
    "V1-072", "V1-073", "V1-073R", "V1-076A", "V1-076B", "V1-087S",
}
CASCADE_NEGATIVE = (
    "Reject a mixed shared-digest cascade, any predecessor digest alias, or "
    "TOBJ/runtime-trust output not regenerated atomically from the exact "
    "successor values."
)
EXPECTED_EXPANDED_CASE_COUNT = 28699
EXPECTED_ROOT_CASE_COUNT = 300
SCOPED_SCHEMA = "tetra.v1.roadmap.proof-cases.v63"
GLOBAL_SCHEMA = "tetra.v1.roadmap.proof-case-manifest.v63"
HEX64 = re.compile(r"(?<![0-9a-f])[0-9a-f]{64}(?![0-9a-f])")


def _load_v62_module():
    spec = importlib.util.spec_from_file_location(
        "tetra_product_orchestration_v62_for_v63", V62_MODULE_PATH
    )
    if spec is None or spec.loader is None:
        raise ValidationFailure("Product Orchestration V62 renderer is unavailable")
    module = importlib.util.module_from_spec(spec)
    spec.loader.exec_module(module)
    return module


_V62 = _load_v62_module()
_BASE = _V62._BASE
_PHASE_PROJECTION = _V62._PHASE_PROJECTION
_DIGESTS = _V62._DIGESTS

OUTPUT_ORDER = (
    "docs/contracts/release/v1-roadmap-task-graph.v63.json",
    "docs/contracts/release/v1-roadmap-task-io.v63.json",
    "docs/contracts/release/v1-external-capabilities.v62.json",
    "docs/contracts/release/v1-roadmap-evidence-contracts.v62.json",
    "docs/contracts/release/v1-roadmap-proof-modules.v63.json",
    "docs/contracts/release/v1-roadmap-proof-cases.v63.json",
    "docs/contracts/release/v1-roadmap-invalidation-dag.v65.json",
    "docs/contracts/release/v1-roadmap-coverage.v63.json",
    "docs/contracts/release/v1-roadmap-local-output-catalog.v62.json",
    "docs/contracts/release/v1-roadmap-authority-registry.v63.json",
    "docs/contracts/release/v1-roadmap-output-content-registry.v62.json",
    "docs/contracts/release/v1-roadmap-generation-closure.v61.json",
    (
        "docs/plans/2026-08-13-tetra-v1-product-orchestration-v63-"
        "shared-digest-cascade-successor.md"
    ),
    "docs/contracts/release/v1-roadmap-proof-cases-v1-023i.v63.json",
    "docs/contracts/release/v1-authority-manifest.v63.json",
)
ACTIVE_POINTER = OUTPUT_ORDER[-1]
GLOBAL_PROOF_CASES_PATH = OUTPUT_ORDER[5]
SCOPED_PROOF_CASES_PATH = OUTPUT_ORDER[13]
SOURCE_PATHS = (
    V62_POINTER,
    "scripts/release/v1_0/product_orchestration_v62.py",
    "scripts/release/v1_0/validate-v1-roadmap-v62.py",
    (
        "tools/scriptstest/release_v10/"
        "product_orchestration_v62_v1_042_contract_successor_test.py"
    ),
    "scripts/release/v1_0/product_orchestration_v63.py",
    "scripts/release/v1_0/validate-v1-roadmap-v63.py",
    (
        "tools/scriptstest/release_v10/"
        "product_orchestration_v63_shared_digest_cascade_successor_test.py"
    ),
    SUCCESSOR_PATH,
)
JOURNAL = ".product-orchestration-v63-transaction.json"
_PATH_REPLACEMENTS = dict(zip(_V62.OUTPUT_ORDER, OUTPUT_ORDER, strict=True))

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

SEED_REPLACEMENTS = {
    "cb0820dcc35ca7e9dac240c189bdcf65296c137bcf2091bd97593e49636a021b": "591668f1d210e217c10f75cf769453a8b49746b8eceb10d17fc1d10831dcd4aa",
    "3779b2d5506eec219ac5930b2e6c765efc60d8d56fd6589c12c429b58e32c7d6": "e54f5bbbe295b85a038be1785324a869b55d45b3141c6ceae9d675e85034c95e",
    "5ffd186a6b202c7de1b7792b340dfbabcc556d929c7a5b7d712f6f2b81f03461": "ff1955e100fcdfecafe53c6154d6aa0cddadf400c2cc32ab6056c5d2beea4927",
    "19949f8745317b4f996512c92198aa2b98c4260d51a1e9991927869877de5607": "c846939b1700003f0730eeb9baf1a4db15ebaefa5050eaba4da3519523a26997",
    "16c0c2948fb7d6516c199d191320ed2968419c5c559d4329462202ca42cc9ba7": "c846939b1700003f0730eeb9baf1a4db15ebaefa5050eaba4da3519523a26997",
    "c1841aee2c1ab03cfb9e1af55e57f3bef112595e056a305bac62dcad8edfd698": "7388830e6fa9f9604bf27fcd935db87bb25f2e93cbc1f536717709b7d8a05c61",
    "70716c0b6f3a6f646e5e0471961a7240d34730108bdc909f1174c805e2295952": "8732b91f5bdbbeb2bb5ed82ae86d5355139fc76729b5d0713bcd7dde0b834b4a",
    "b0a530765d19bc75f220b658c5952c81be54554d9bbda58f7e93595af0bc52f9": "6d939bb4dc0bd3e41fd4c0c9b8c28c21fa6d564f93f9c0f427c7d78750a9d3df",
    "b284953b62534e7bb3c0562e84420b63ec8d6892bbba949eb3d80756a6cdfcb4": "91baf082ea2cf652bf8bb26c8254469ea360f6afdddbe0498a1bfec2f1ff6ab0",
    "be7df5a9f43b62dedec1eaadd0dd0f3d0af7c027dbe2f47b3ea5d666cfc019d3": "2911bd27be13c5ab40a0d7240aec8221af5bdec5fd90e9b1a9da555d85bcee44",
    "61ea9f8bd140ec2d5f10ddda82f087f9b74f853338fcd38d1f390b1518fb5e30": "f260351010a4f36f0718448eed8aaa60fa98767a3e3d666bdd4bc96862630363",
    "8d693511acb82d4348d9b98c86008a6af81eca1c3b2b1c86f70903e9ede0245a": "560b491822f05ba21e95e2b4b3d142c78ebb3f3002a9afce23a6c9522e325641",
    "0434fe54d70762e1a8b515d282bf29a19d06e70944aabe29c139eacb3b303cdf": "133018c09f953254c0db0fd2d4d5d0665526a3d2d6ee8a04a335fa55711a4cdb",
    "e42ccc00bace28fe844ccff407c4bf6605845f7e457dc1977e3c4d28636662b2": "c1320254029143649b2d599b046028b17dd0174f969feb0ed423bd9d633cf6fd",
}

LEGACY_ALIASES = {
    "1ef6d8dda30c488d5e88339bba8268368f541f5add95f67d6d86d71f503cd9f0": (
        "878db85fd3656e80a0897caab6d6f5ead19f6ff4580d351fba5f8e34e1cdf4cf",
        "8acc2776af02eb2a294ae9527de82b3cffee54ffd103c5bfef84894e24794384",
    ),
    "377b5544bbb6d24e6ff783af57a438a0f72bd1795239c4cffea7d0d2bb5f03af": (
        "65f45aa3bda51a9df3daa76d398e729e71acdab78cb5e35aa32c49986a09405c",
        "4dd6dbdbb541c4b03dc9564b06e65d8ef080c8510350637fbd56cac39b5643fc",
    ),
    "39bb0d75e6a7b5ae7f2df6a373fc0ede999636e15186af2698d55522f15bbc37": (
        "b5ce0e2a76a2020b7ef1dd0dd55e3e8291f8e69ed6649ba0923b09fc3ea6076c",
    ),
    "3a887690bf41c20123d46afec8f1dfdf10dc9885705dbbe63a28d6233d077c7d": (
        "bbe8a09823bb2b0d4588099fd72329bf375210347451774498629809eeace462",
    ),
    "8ff9f22028681c83e0d140c18ad15fa505b896076856b9069c424d55acca64dc": (
        "58fe0a00e80baf84fb7b0cc4f50921321503a9b7d121c98611ad78c3c4b4b109",
    ),
    "d5b0dca3d8dbf32a4bb9514adf1fb0c8f1115f02eba964b2103ad349b4db5a66": (
        "240a50c24537d12d0b975704415ab860afb6bedddedbb1dcf945728dcf256597",
    ),
    "c5551d50ec52a00dc65061a69325e450d9b17918bd66bd817996b3818919396d": (
        "3fe03a53c2a723b5325b3a06b3ec963880cbd613974702bff9a159e406e8d42f",
        "61b543a8915c53d8942166c17ed38aa0bd01aad76005ea0b1ccf6694261e3b49",
    ),
    "c0af2b45eb58f91707dfda21e31ccaa0f128fad658b0a2e3e3b585d0dfb6aa33": (
        "91990a71b1b9e50dcf6327ce5bd2e8372b8980236913d4b4af4cf0babc4ea54c",
        "1e7c3311b2e6ae01d2c091178ce67f1926c12d6cba0e43010b3b231b8b1776d6",
    ),
    "e0dc9d42494c07fa044a3db32c9929dfc2ab3b82266680641b1612b369fe6d9a": (
        "8870a744aea722cd61eda94c8ed8bf13718a3d50df734581d0b019c0fd674cfd",
    ),
    "417e431fc4f2f678347339a8240d536fd3e87c689e9e8f60b487f4185f25b320": (
        "ff869a001064e805044e98fcc896d4aa9bca9942e4df90bb2a9ca990ce59226e",
    ),
}

CASCADE_IMPLEMENTATION = (
    " Apply the shared digest cascade as one quiet-source transaction. Set "
    "TOBJ kinds 9 and 14..17 to "
    "2dc4ba34e8a91e8ee9bd3776a72e08577696ee5cee88ed25447a65a57ec044d8, "
    "kind 11 to e4c96c549e46bbf59a11aa6b1dc043b6975c836cbea7608aa1bb320958c76260, "
    "kind 18 to b4cb3583d3293f9aea64528901734c39b9130dc00f06fd96a6054890a20b0e39, "
    "kind 22 to 605110d7ae26d41787b439bdd8df62e41d66cc9df482970a61139d20758fecfa, "
    "kind 23 to 5fc432fe6125a0068cf51f89c11c95f18f6c4dbf462e963bc37eb6b0db6ad1ad, "
    "kind 24 to 5d8e286ed8f554087e17df0961d736543e05126dda8d370e480b876bb00c7e0f, "
    "kind 25 to b09a3bf59ada83c5637203ffdf2ce57c7a6a7e95720850d156d4269d7541e136, "
    "kind 26 to 09bf882f9b35f6001fa138e33b21ab9754c8fd8f11ce827e20e6d47ade253736, "
    "and kind 32 to a49a971e815989f9881f573f6c41d3535bef8ce230cf0a50ce207c51d034ee06. "
    "Update the worker-maintenance and typed-owner-bind symbol digests to "
    "13ea3bb87b0e0c2009a2adccd1527b2b8f3745891efc096673548b5c5df931f4 "
    "and 4c22118a369662423e855d40eb52dd3d493b7325a65f47e28f8de09d58f00415. "
    "Then regenerate all four Linux RTM declarations, object-table images, "
    "entry and declaration digests, inventory, and embedded Go from the same "
    "source revision before any selection test can pass."
)


def _json_bytes(value: Any, *, canonical: bool = False) -> bytes:
    return _V62._json_bytes(value, canonical=canonical)


def _load(root: Path, relative: str) -> dict[str, Any]:
    return _V62._load(root, relative)


def _replace(value: Any) -> Any:
    if isinstance(value, dict):
        for key in tuple(value):
            value[key] = _replace(value[key])
        return value
    if isinstance(value, list):
        for index in range(len(value)):
            value[index] = _replace(value[index])
        return value
    if not isinstance(value, str):
        return value
    for old, new in _PATH_REPLACEMENTS.items():
        value = value.replace(old, new)
    replacements = (
        ("product-orchestration-v62", "product-orchestration-v63"),
        ("tetra.v1.roadmap.task-graph.v62", "tetra.v1.roadmap.task-graph.v63"),
        ("tetra.v1.roadmap.task-io.v62", "tetra.v1.roadmap.task-io.v63"),
        ("tetra.v1.external-capabilities.v61", "tetra.v1.external-capabilities.v62"),
        (
            "tetra.v1.roadmap.evidence-contracts.v61",
            "tetra.v1.roadmap.evidence-contracts.v62",
        ),
        (
            "tetra.v1.roadmap.proof-registry.v62",
            "tetra.v1.roadmap.proof-registry.v63",
        ),
        (
            "tetra.v1.roadmap.proof-case-manifest.v62",
            "tetra.v1.roadmap.proof-case-manifest.v63",
        ),
        ("tetra.v1.roadmap.proof-cases.v62", SCOPED_SCHEMA),
        ("tetra.v1.invalidation-graph.v64", "tetra.v1.invalidation-graph.v65"),
        ("tetra.v1.roadmap.coverage.v62", "tetra.v1.roadmap.coverage.v63"),
        (
            "tetra.v1.roadmap.local-output-contract-catalog.v61",
            "tetra.v1.roadmap.local-output-contract-catalog.v62",
        ),
        (
            "tetra.v1.roadmap.output-content-registry.v61",
            "tetra.v1.roadmap.output-content-registry.v62",
        ),
        (
            "tetra.v1.roadmap.generation-closure.v60",
            "tetra.v1.roadmap.generation-closure.v61",
        ),
        ("tetra.v1.authority-manifest.v62", "tetra.v1.authority-manifest.v63"),
    )
    for old, new in replacements:
        value = value.replace(old, new)
    return value


def _replace_digests(value: Any) -> Any:
    if isinstance(value, dict):
        return {key: _replace_digests(item) for key, item in value.items()}
    if isinstance(value, list):
        return [_replace_digests(item) for item in value]
    if not isinstance(value, str):
        return value
    for old, new in CASCADE_DIGESTS.items():
        value = value.replace(old, new)
    return value


def _graph_task(container: dict[str, Any], task_id: str) -> dict[str, Any]:
    return next(row for row in container["tasks"] if row["id"] == task_id)


def _io_task(container: dict[str, Any], task_id: str) -> dict[str, Any]:
    return next(row for row in container["tasks"] if row["task_id"] == task_id)


def _authority_blocks(root: Path) -> list[tuple[str, str]]:
    blocks: list[tuple[str, str]] = []
    for path in sorted((root / "docs/architecture").glob("*.md")):
        lines = path.read_text(encoding="utf-8").splitlines(keepends=True)
        for index, line in enumerate(lines):
            if line != "```text\n":
                continue
            end = index + 1
            while end < len(lines) and lines[end] != "```\n":
                end += 1
            if (
                end >= len(lines)
                or end + 1 >= len(lines)
                or not lines[end + 1].startswith("<!-- TETRA-AUTHORITY-DIGEST-V1")
            ):
                continue
            cursor = end + 1
            digest = None
            while cursor < len(lines) and "-->" not in lines[cursor]:
                if lines[cursor].startswith("payload_sha256="):
                    digest = lines[cursor].split("=", 1)[1].strip()
                cursor += 1
            if digest is None:
                continue
            preimage = "".join(lines[index + 1 : end])
            if hashlib.sha256(preimage.encode("utf-8")).hexdigest() != digest:
                raise ValidationFailure(
                    f"architecture digest tag drift: {path.relative_to(root)}:{index + 2}"
                )
            blocks.append((digest, preimage))
    if len(blocks) != 90:
        raise ValidationFailure(f"architecture canonical block count is {len(blocks)}, want 90")
    return blocks


def recompute_architecture_cascade(root: Path) -> dict[str, str]:
    replacements = dict(SEED_REPLACEMENTS)
    changed: dict[str, str] = {}
    for _ in range(32):
        changed = {}
        for old, preimage in _authority_blocks(root):
            projected = HEX64.sub(
                lambda match: replacements.get(match.group(), match.group()),
                preimage,
            )
            new = hashlib.sha256(projected.encode("utf-8")).hexdigest()
            if new != old:
                changed[old] = new
        additions = dict(changed)
        for canonical_old, aliases in LEGACY_ALIASES.items():
            new = additions.get(canonical_old, replacements.get(canonical_old))
            if new is not None:
                additions.update({alias: new for alias in aliases})
        delta = {
            old: new
            for old, new in additions.items()
            if replacements.get(old) != new
        }
        replacements.update(delta)
        if not delta:
            return changed
    raise ValidationFailure("shared digest cascade did not converge")


def _authority_read_path(locator: str) -> dict[str, Any]:
    return _V62._authority_read_path(locator)


def _mutation_argv(task_id: str) -> list[str]:
    return [
        "${TETRA_ROADMAP_EXEC}", "run-product-mutation-case",
        "--authority-manifest", ACTIVE_POINTER,
        "--task-graph", OUTPUT_ORDER[0],
        "--task-io", OUTPUT_ORDER[1],
        "--external-capabilities", OUTPUT_ORDER[2],
        "--proof-registry", OUTPUT_ORDER[4],
        "--evidence-contracts", OUTPUT_ORDER[3],
        "--proof-cases", GLOBAL_PROOF_CASES_PATH,
        "--task", task_id,
        "--case", "${TETRA_FAILURE_CASE_ID}",
        "--private-stage", "${TETRA_PRIVATE_STAGE}",
        "--capability-receipt-root", "${TETRA_CAPABILITY_RECEIPT_ROOT}",
        "--raw-result", "${TETRA_MUTATION_RESULT}",
    ]


def _affected_digest_ids(task_graph: dict[str, Any]) -> set[str]:
    affected = set()
    for task in task_graph["tasks"]:
        encoded = json.dumps(task, sort_keys=True)
        if any(old in encoded for old in CASCADE_DIGESTS):
            affected.add(task["id"])
    return affected


def _insert_architecture_input(files: list[str]) -> None:
    authored = "E:" + SUCCESSOR_PATH
    if authored in files:
        raise ValidationFailure("V62 already binds the shared-cascade successor")
    architecture = [
        index for index, item in enumerate(files)
        if item.startswith("E:docs/architecture/")
    ]
    if not architecture:
        raise ValidationFailure("affected task has no architecture input boundary")
    files.insert(architecture[-1] + 1, authored)


def _regenerate_input_family(generation: dict[str, Any], task_id: str) -> None:
    task = _io_task(generation["task_io"], task_id)
    read_inputs = sorted(
        [row["locator"] for row in task["paths"] if row["access"] != "write"],
        key=str.encode,
    )
    proof = next(
        row for row in generation["proof_modules"]["proof_contracts"]
        if row["task_id"] == task_id
    )
    for claim in proof["done_claims"]:
        claim["input_locator_ids"] = copy.deepcopy(read_inputs)
    family = next(
        row for row in proof["universal_case_families"]
        if row["family_id"] == "U02-INPUT"
    )
    manifest = next(
        row for row in generation["proof_cases"]["task_case_manifests"]
        if row["task_id"] == task_id
    )
    _V62._V61._V60._V59._V58._V57._V56._V55._V54._regenerate_family_cases(
        task_id, family, manifest, read_inputs
    )


def _repair_shared_digest_cascade(generation: dict[str, Any]) -> None:
    if _affected_digest_ids(generation["task_graph"]) != AFFECTED_TASK_IDS:
        raise ValidationFailure("V62 affected shared-cascade task set drifted")
    for task_id in sorted(AFFECTED_TASK_IDS, key=str.encode):
        task = _graph_task(generation["task_graph"], task_id)
        repaired = _replace_digests(task)
        task.clear()
        task.update(repaired)
        _insert_architecture_input(task["authored_task_detail"]["files"])

        task_io = _io_task(generation["task_io"], task_id)
        if any(row["locator"] == SUCCESSOR_PATH for row in task_io["paths"]):
            raise ValidationFailure(f"V62 {task_id} already binds the successor path")
        task_io["paths"].append(_authority_read_path(SUCCESSOR_PATH))
        task_io["paths"].sort(key=lambda row: row["locator"].encode())
        _regenerate_input_family(generation, task_id)

    root_graph = _graph_task(generation["task_graph"], "V1-032R")
    detail = root_graph["authored_task_detail"]
    if CASCADE_IMPLEMENTATION.strip() in detail["implement"][2]:
        raise ValidationFailure("V62 already carries the shared-cascade implementation")
    detail["implement"][2] += CASCADE_IMPLEMENTATION
    old_forbidden = detail["forbidden"]
    if CASCADE_NEGATIVE in old_forbidden:
        raise ValidationFailure("V62 already carries the shared-cascade negative")
    detail["forbidden"] = old_forbidden + " " + CASCADE_NEGATIVE

    root_io = _io_task(generation["task_io"], "V1-032R")
    if not root_io["negative_tests"] or root_io["negative_tests"][0] != old_forbidden:
        raise ValidationFailure("V62 V1-032R primary negative contract drifted")
    root_io["negative_tests"][0] = detail["forbidden"]

    proof = next(
        row for row in generation["proof_modules"]["proof_contracts"]
        if row["task_id"] == "V1-032R"
    )
    first_rule = proof["forbidden_rules"][0]
    if first_rule["summary"] != old_forbidden:
        raise ValidationFailure("V62 V1-032R proof negative contract drifted")
    first_rule["summary"] = detail["forbidden"]
    first_rule["provenance_text_sha256"] = hashlib.sha256(
        detail["forbidden"].encode("utf-8")
    ).hexdigest()

    evidence = next(
        row for row in generation["evidence"]["contracts"]
        if row["task_id"] == "V1-032R"
    )
    if not evidence["negative_tests"] or evidence["negative_tests"][0] != old_forbidden:
        raise ValidationFailure("V62 V1-032R evidence negative contract drifted")
    evidence["negative_tests"][0] = detail["forbidden"]


def _proof_cases_for_v1_023i(generation: dict[str, Any]) -> dict[str, Any]:
    manifest = next(
        row for row in generation["proof_cases"]["task_case_manifests"]
        if row["task_id"] == "V1-023I"
    )
    return {
        "schema": SCOPED_SCHEMA,
        "product_task_count": 1,
        "bootstrap_task_count": 0,
        "unified_task_count": 1,
        "expanded_case_count": len(manifest["cases"]),
        "generation": "product-orchestration-v63",
        "task_case_manifests": [copy.deepcopy(manifest)],
    }


def _descendants_union(
    nodes: list[dict[str, Any]],
    edges: list[dict[str, Any]],
    order: list[str],
    sources: tuple[str, ...],
) -> list[str]:
    node_ids = {row["node_id"] for row in nodes}
    if any(source not in node_ids for source in sources):
        raise ValidationFailure("V63 invalidation source is absent")
    adjacency: dict[str, list[str]] = {}
    for edge in edges:
        adjacency.setdefault(edge["source"], []).append(edge["target"])
    seen = set(sources)
    stack = list(sources)
    while stack:
        for target in adjacency.get(stack.pop(), []):
            if target not in seen:
                seen.add(target)
                stack.append(target)
    return [node for node in order if node in seen]


def _build_generation(root: Path) -> dict[str, Any]:
    predecessor = _V62.load_generation(root)
    _V62.validate_generation(root, predecessor)
    generation = _replace(copy.deepcopy(predecessor))
    generation["generation"] = "product-orchestration-v63"
    schema_updates = {
        "task_graph": "tetra.v1.roadmap.task-graph.v63",
        "task_io": "tetra.v1.roadmap.task-io.v63",
        "capabilities": "tetra.v1.external-capabilities.v62",
        "evidence": "tetra.v1.roadmap.evidence-contracts.v62",
        "proof_modules": "tetra.v1.roadmap.proof-registry.v63",
        "proof_cases": GLOBAL_SCHEMA,
        "coverage": "tetra.v1.roadmap.coverage.v63",
        "local_output_catalog": (
            "tetra.v1.roadmap.local-output-contract-catalog.v62"
        ),
    }
    for key, schema in schema_updates.items():
        generation[key].update({
            "schema": schema,
            "generation": "product-orchestration-v63",
        })
    _repair_shared_digest_cascade(generation)
    selector_repair = _BASE._refresh_selector_identities(generation["proof_cases"])
    if selector_repair["after"]["case_count"] != 0:
        raise ValidationFailure("V63 versioned selector refresh is incomplete")
    _BASE._recompute_proof_closure(generation)
    generation["scoped_proof_cases"] = _proof_cases_for_v1_023i(generation)

    nodes, edges, order = _PHASE_PROJECTION(generation["task_graph"])
    invalidated = _descendants_union(nodes, edges, order, ROOT_PHASES)
    generation["invalidation"] = {
        "schema": "tetra.v1.invalidation-graph.v65",
        "generation": "product-orchestration-v63",
        "phase_nodes": nodes,
        "phase_edges": edges,
        "phase_topological_order": order,
        "phase_node_count": len(nodes),
        "phase_edge_count": len(edges),
        "phase_cycle_count": 0,
        "authority_successor_invalidation": {
            "successor_id": "SHARED_RUNTIME_DIGEST_CASCADE_SUCCESSOR_V1",
            "owner_task_id": "V1-100",
            "source_phase_id": ROOT_PHASES[0],
            "source_phase_ids": list(ROOT_PHASES),
            "next_ready_phase_id": NEXT_READY_PHASE,
            "reason": "PENDING_SHARED_DIGEST_CASCADE_UNRESOLVED",
            "observed_failure_code": "TASK_ARCHITECTURE_CONTRACT_MISMATCH",
            "mismatched_task_ids": sorted(AFFECTED_TASK_IDS, key=str.encode),
            "decision_successor_path": SUCCESSOR_PATH,
            "active_decision_ids": ["TD-003-O", "TD-003-RTM", "TD-004"],
            "added_input_locators": [SUCCESSOR_PATH],
            "repaired_authority_locators": [OUTPUT_ORDER[0], OUTPUT_ORDER[1]],
            "repaired_contract_fields": [
                "literal_lf_digest_cascade",
                "tobj_static_digest_rows",
                "runtime_trust_regeneration",
                "successor_input_closure",
                "mixed_cascade_negative",
            ],
            "cascade_digest_rows": [
                {"superseded_sha256": old, "active_sha256": new}
                for old, new in sorted(CASCADE_DIGESTS.items())
            ],
            "prior_bootstrap_trust_reusable": True,
            "prior_product_implementation_reusable_outside_invalidation": True,
            "prior_product_evidence_reusable": False,
            "invalidated_phase_ids": invalidated,
            "invalidated_phase_count": len(invalidated),
        },
    }
    return generation


def load_generation(root: Path) -> dict[str, Any]:
    manifest = _load(root, ACTIVE_POINTER)
    return {
        "generation": manifest["generation"],
        "task_graph": _load(root, OUTPUT_ORDER[0]),
        "task_io": _load(root, OUTPUT_ORDER[1]),
        "capabilities": _load(root, OUTPUT_ORDER[2]),
        "evidence": _load(root, OUTPUT_ORDER[3]),
        "proof_modules": _load(root, OUTPUT_ORDER[4]),
        "proof_cases": _load(root, OUTPUT_ORDER[5]),
        "invalidation": _load(root, OUTPUT_ORDER[6]),
        "coverage": _load(root, OUTPUT_ORDER[7]),
        "local_output_catalog": _load(root, OUTPUT_ORDER[8]),
        "scoped_proof_cases": _load(root, SCOPED_PROOF_CASES_PATH),
        "native_authority": manifest["native_authority"],
        "transition_policy": manifest["transition_policy"],
        "promotion_policy": manifest["promotion_policy"],
    }


def _validate_proof_digests(generation: dict[str, Any]) -> None:
    proofs = {
        row["task_id"]: row
        for row in generation["proof_modules"]["proof_contracts"]
    }
    cases = {
        row["task_id"]: row
        for row in generation["proof_cases"]["task_case_manifests"]
    }
    if set(proofs) != set(cases):
        raise ValidationFailure("V63 proof/case task closure mismatch")
    total = 0
    for task_id, proof in proofs.items():
        manifest = cases[task_id]
        case_digest = _DIGESTS._case_manifest_digest(manifest)
        projected = copy.deepcopy(proof)
        contract_digest = projected.pop("proof_contract_sha256")
        expected_contract = _DIGESTS._task_digest(
            b"tetra.v1.roadmap.task-proof-contract.v1\0", task_id, projected
        )
        if (
            manifest["expanded_case_count"] != len(manifest["cases"])
            or manifest["expanded_case_manifest_sha256"] != case_digest
            or proof["expanded_case_count"] != len(manifest["cases"])
            or proof["expanded_case_manifest_sha256"] != case_digest
            or contract_digest != expected_contract
        ):
            raise ValidationFailure(f"{task_id} V63 proof digest closure mismatch")
        total += len(manifest["cases"])
    if (
        total != EXPECTED_EXPANDED_CASE_COUNT
        or generation["proof_cases"]["expanded_case_count"] != total
        or len(cases["V1-032R"]["cases"]) != EXPECTED_ROOT_CASE_COUNT
    ):
        raise ValidationFailure(
            f"V63 expanded proof-case count is {total}, "
            f"want {EXPECTED_EXPANDED_CASE_COUNT}"
        )


def _validate_runner_ownership(generation: dict[str, Any]) -> None:
    wk02 = next(
        row for row in generation["task_io"]["bootstrap_tasks"]
        if row["task_id"] == "WK-EXE-02"
    )
    owned = {
        row["locator"] for row in wk02["paths"]
        if row.get("output_owner") == "WK-EXE-02"
    }
    if not _BASE.EXECUTOR_PATHS.issubset(owned):
        raise ValidationFailure("WK-EXE-02 product runner ownership drifted")
    for task in generation["task_io"]["tasks"]:
        command = next(
            row for row in task["commands"] if row["class"] == "mutation_runner"
        )
        if command["argv"] != _mutation_argv(task["task_id"]):
            raise ValidationFailure(
                f"{task['task_id']} V63 mutation authority is stale"
            )
        paths = {row["locator"]: row for row in task["paths"]}
        if (
            _BASE.STALE_CORPUS_PATH in paths
            or not _BASE.EXECUTOR_PATHS.issubset(paths)
        ):
            raise ValidationFailure(
                f"{task['task_id']} V63 product runner owner path drifted"
            )


def _validate_scoped_registry(generation: dict[str, Any]) -> None:
    if generation["proof_cases"].get("schema") != GLOBAL_SCHEMA:
        raise ValidationFailure("V63 complete mutation registry identity drifted")
    scoped = generation["scoped_proof_cases"]
    expected = next(
        row for row in generation["proof_cases"]["task_case_manifests"]
        if row["task_id"] == "V1-023I"
    )
    if (
        scoped.get("schema") != SCOPED_SCHEMA
        or scoped.get("generation") != "product-orchestration-v63"
        or scoped.get("product_task_count") != 1
        or scoped.get("bootstrap_task_count") != 0
        or scoped.get("unified_task_count") != 1
        or scoped.get("expanded_case_count") != len(expected["cases"])
        or scoped.get("task_case_manifests") != [expected]
    ):
        raise ValidationFailure("V63 scoped V1-023I registry drifted")
    task = _io_task(generation["task_io"], "V1-023I")
    paths = {row["locator"]: row for row in task["paths"]}
    for locator in (SCOPED_PROOF_CASES_PATH, GLOBAL_PROOF_CASES_PATH):
        row = paths.get(locator)
        if (
            row is None
            or row["access"] != "read"
            or row["producer"] != "authority-baseline"
            or row.get("output_owner") is not None
        ):
            raise ValidationFailure(f"V63 proof input binding drifted: {locator}")
    domain = next(
        row for row in task["commands"]
        if row["id"] == "V1-023I.domain_validator.0"
    )
    proof_index = domain["argv"].index("--proof-cases") + 1
    if domain["argv"][proof_index] != SCOPED_PROOF_CASES_PATH:
        raise ValidationFailure("V63 V1-023I command lost scoped registry")


def _validate_affected_tasks(generation: dict[str, Any]) -> None:
    if recompute_architecture_cascade(ROOT) != CASCADE_DIGESTS:
        raise ValidationFailure("V63 literal-LF architecture cascade drifted")
    successor_graph_ids = set()
    successor_io_ids = set()
    new_digests = set(CASCADE_DIGESTS.values())
    for task in generation["task_graph"]["tasks"]:
        encoded = json.dumps(task, sort_keys=True)
        if any(old in encoded for old in CASCADE_DIGESTS):
            raise ValidationFailure(f"{task['id']} retains a predecessor digest")
        files = task["authored_task_detail"]["files"]
        if "E:" + SUCCESSOR_PATH in files:
            successor_graph_ids.add(task["id"])
            if not any(new in encoded for new in new_digests):
                raise ValidationFailure(f"{task['id']} lacks an active cascade digest")
    for task in generation["task_io"]["tasks"]:
        paths = {row["locator"]: row for row in task["paths"]}
        if SUCCESSOR_PATH in paths:
            successor_io_ids.add(task["task_id"])
            if paths[SUCCESSOR_PATH] != _authority_read_path(SUCCESSOR_PATH):
                raise ValidationFailure(
                    f"{task['task_id']} V63 successor input binding drifted"
                )
            read_inputs = sorted(
                [row["locator"] for row in task["paths"] if row["access"] != "write"],
                key=str.encode,
            )
            proof = next(
                row for row in generation["proof_modules"]["proof_contracts"]
                if row["task_id"] == task["task_id"]
            )
            if any(
                claim.get("input_locator_ids") != read_inputs
                for claim in proof["done_claims"]
            ):
                raise ValidationFailure(
                    f"{task['task_id']} V63 proof input closure drifted"
                )
            family = next(
                row for row in proof["universal_case_families"]
                if row["family_id"] == "U02-INPUT"
            )
            if family["selector_ids"] != read_inputs:
                raise ValidationFailure(
                    f"{task['task_id']} V63 mutation input closure drifted"
                )
    if successor_graph_ids != AFFECTED_TASK_IDS or successor_io_ids != AFFECTED_TASK_IDS:
        raise ValidationFailure("V63 successor input task set is not exact")

    root_graph = _graph_task(generation["task_graph"], "V1-032R")
    detail = root_graph["authored_task_detail"]
    if (
        CASCADE_IMPLEMENTATION.strip() not in detail["implement"][2]
        or CASCADE_NEGATIVE not in detail["forbidden"]
    ):
        raise ValidationFailure("V63 V1-032R cascade contract drifted")
    root_io = _io_task(generation["task_io"], "V1-032R")
    if not root_io["negative_tests"] or root_io["negative_tests"][0] != detail["forbidden"]:
        raise ValidationFailure("V63 V1-032R negative closure drifted")
    proof = next(
        row for row in generation["proof_modules"]["proof_contracts"]
        if row["task_id"] == "V1-032R"
    )
    if proof["forbidden_rules"][0]["summary"] != detail["forbidden"]:
        raise ValidationFailure("V63 V1-032R proof negative drifted")
    evidence = next(
        row for row in generation["evidence"]["contracts"]
        if row["task_id"] == "V1-032R"
    )
    if evidence["negative_tests"][0] != detail["forbidden"]:
        raise ValidationFailure("V63 V1-032R evidence negative drifted")


def validate_generation(root: Path, generation: dict[str, Any]) -> None:
    if hashlib.sha256((root / V62_POINTER).read_bytes()).hexdigest() != V62_POINTER_SHA256:
        raise ValidationFailure("immutable Product V62 predecessor drift")
    if generation.get("generation") != "product-orchestration-v63":
        raise ValidationFailure("V63 generation identity mismatch")
    expected_schemas = {
        "task_graph": "tetra.v1.roadmap.task-graph.v63",
        "task_io": "tetra.v1.roadmap.task-io.v63",
        "capabilities": "tetra.v1.external-capabilities.v62",
        "evidence": "tetra.v1.roadmap.evidence-contracts.v62",
        "proof_modules": "tetra.v1.roadmap.proof-registry.v63",
        "proof_cases": GLOBAL_SCHEMA,
        "coverage": "tetra.v1.roadmap.coverage.v63",
        "local_output_catalog": (
            "tetra.v1.roadmap.local-output-contract-catalog.v62"
        ),
    }
    for key, schema in expected_schemas.items():
        if generation[key].get("schema") != schema:
            raise ValidationFailure(f"V63 {key} schema mismatch")
    selector_issues = _BASE._selector_identity_issues(generation)
    if selector_issues:
        raise ValidationFailure(
            "V63 selector identity mismatch: " + ", ".join(selector_issues[:8])
        )
    _validate_proof_digests(generation)
    mismatches = _BASE._proof_ref_mismatches(generation)
    if mismatches:
        raise ValidationFailure(
            "V63 proof-reference closure mismatch: "
            + ", ".join(sorted(set(mismatches)))
        )
    proofs = {
        row["task_id"]: row
        for row in generation["proof_modules"]["proof_contracts"]
    }
    for evidence in generation["evidence"]["contracts"]:
        proof_sha = proofs[evidence["task_id"]]["proof_contract_sha256"]
        actual = evidence["validator_dispatch"]["pass_predicate"][
            "proof_contract_sha256"
        ]
        if actual != proof_sha:
            raise ValidationFailure(
                f"{evidence['task_id']} V63 evidence proof hash mismatch"
            )
    encoded = json.dumps(generation, ensure_ascii=False, sort_keys=True)
    stale = [
        old for old, new in _PATH_REPLACEMENTS.items()
        if old != new and old in encoded
    ]
    if stale:
        raise ValidationFailure(
            "stale V62 authority locator remains: " + ", ".join(stale)
        )
    _validate_runner_ownership(generation)
    _validate_scoped_registry(generation)
    _validate_affected_tasks(generation)
    _V62._validate_v1_042_contract(generation)

    nodes, edges, order = _PHASE_PROJECTION(generation["task_graph"])
    invalidated = _descendants_union(nodes, edges, order, ROOT_PHASES)
    invalidation = generation["invalidation"]
    successor = invalidation.get("authority_successor_invalidation", {})
    expected_rows = [
        {"superseded_sha256": old, "active_sha256": new}
        for old, new in sorted(CASCADE_DIGESTS.items())
    ]
    if (
        invalidation.get("schema") != "tetra.v1.invalidation-graph.v65"
        or invalidation.get("phase_nodes") != nodes
        or invalidation.get("phase_edges") != edges
        or invalidation.get("phase_topological_order") != order
        or invalidation.get("phase_cycle_count") != 0
        or successor.get("successor_id")
        != "SHARED_RUNTIME_DIGEST_CASCADE_SUCCESSOR_V1"
        or successor.get("owner_task_id") != "V1-100"
        or successor.get("source_phase_id") != ROOT_PHASES[0]
        or successor.get("source_phase_ids") != list(ROOT_PHASES)
        or successor.get("next_ready_phase_id") != NEXT_READY_PHASE
        or successor.get("reason") != "PENDING_SHARED_DIGEST_CASCADE_UNRESOLVED"
        or successor.get("observed_failure_code")
        != "TASK_ARCHITECTURE_CONTRACT_MISMATCH"
        or successor.get("mismatched_task_ids")
        != sorted(AFFECTED_TASK_IDS, key=str.encode)
        or successor.get("decision_successor_path") != SUCCESSOR_PATH
        or successor.get("added_input_locators") != [SUCCESSOR_PATH]
        or successor.get("cascade_digest_rows") != expected_rows
        or successor.get("prior_bootstrap_trust_reusable") is not True
        or successor.get("prior_product_implementation_reusable_outside_invalidation")
        is not True
        or successor.get("prior_product_evidence_reusable") is not False
        or successor.get("invalidated_phase_ids") != invalidated
        or successor.get("invalidated_phase_count") != len(invalidated)
        or len(invalidated) != 230
    ):
        raise ValidationFailure("V63 successor invalidation closure mismatch")
    for retained in (
        "V1-001#implementation",
        "V1-013#implementation",
        "V1-032#implementation",
        "V1-101#implementation",
    ):
        if retained in invalidated:
            raise ValidationFailure(f"V63 invalidated retained phase {retained}")


def readiness_report(root: Path, generation: dict[str, Any]) -> dict[str, Any]:
    validate_generation(root, generation)
    invalidated = generation["invalidation"]["authority_successor_invalidation"][
        "invalidated_phase_ids"
    ]
    return {
        "ready_phase_count": 1,
        "repository_local_phase_ids": [NEXT_READY_PHASE],
        "proof_ref_mismatch_count": len(_BASE._proof_ref_mismatches(generation)),
        "selector_identity_mismatch_count": len(
            _BASE._selector_identity_issues(generation)
        ),
        "v1_032r_expanded_proof_case_count": EXPECTED_ROOT_CASE_COUNT,
        "expanded_proof_case_count": generation["proof_cases"][
            "expanded_case_count"
        ],
        "invalidated_phase_count": len(invalidated),
        "invalidation_root_count": len(ROOT_PHASES),
        "affected_task_count": len(AFFECTED_TASK_IDS),
        "cascade_digest_count": len(CASCADE_DIGESTS),
        "authority_repair_owner_task_id": "V1-100",
        "prior_bootstrap_trust_reusable": True,
        "prior_product_implementation_reusable_outside_invalidation": True,
        "prior_product_evidence_reusable": False,
    }


def _appendix() -> str:
    return (
        "# Tetra v1 Product Orchestration V63 shared digest cascade successor\n\n"
        "V63 preserves immutable V62 and computes the complete 24-block "
        "literal-LF shared digest cascade. It binds every affected task to the "
        "successor decision, replaces only authored stale digest literals, "
        "requires atomic TOBJ and runtime-trust regeneration, and adds a mixed-"
        "cascade negative. The minimal invalidation is the exact descendant "
        "union of V1-040, V1-076A, and V1-032R implementation. The next "
        "canonical local phase is `V1-040#implementation`. No compatibility "
        "alias, evidence restamp, or external publication is added.\n"
    )


def _render_outputs(root: Path) -> dict[str, bytes]:
    generation = _build_generation(root)
    validate_generation(root, generation)
    values: dict[str, bytes] = {}
    for index, key in enumerate((
        "task_graph", "task_io", "capabilities", "evidence", "proof_modules",
        "proof_cases", "invalidation", "coverage", "local_output_catalog",
    )):
        values[OUTPUT_ORDER[index]] = _json_bytes(generation[key])
    registry_paths = [*OUTPUT_ORDER, *SOURCE_PATHS]
    values[OUTPUT_ORDER[9]] = _json_bytes({
        "schema": "tetra.v1.roadmap-authority-registry.v63",
        "generation": "product-orchestration-v63",
        "active_pointer": ACTIVE_POINTER,
        "entries": [
            {
                "path": path,
                "kind": "FILE",
                "authority_class": (
                    "GENERATION_POINTER"
                    if path == ACTIVE_POINTER
                    else "CONTENT_AUTHORITY"
                ),
            }
            for path in registry_paths
        ],
    })
    output_rows = [
        {
            "task_id": row["task_id"],
            "locator": row["locator"],
            "availability_phase": row["availability_phase"],
            "owner": row["task_id"],
        }
        for row in generation["local_output_catalog"]["rows"]
    ]
    values[OUTPUT_ORDER[10]] = _json_bytes({
        "schema": "tetra.v1.roadmap.output-content-registry.v62",
        "generation": "product-orchestration-v63",
        "rows": output_rows,
        "row_count": len(output_rows),
    })
    values[OUTPUT_ORDER[12]] = _appendix().encode("utf-8")
    values[SCOPED_PROOF_CASES_PATH] = _json_bytes(
        generation["scoped_proof_cases"]
    )
    source_rows = [
        {
            "path": path,
            "bytes_u64": str((root / path).stat().st_size),
            "sha256": hashlib.sha256((root / path).read_bytes()).hexdigest(),
        }
        for path in SOURCE_PATHS
    ]
    closure_paths = [*OUTPUT_ORDER[:11], OUTPUT_ORDER[12], OUTPUT_ORDER[13]]
    closure_members = [
        {
            "path": path,
            "bytes_u64": str(len(values[path])),
            "sha256": hashlib.sha256(values[path]).hexdigest(),
        }
        for path in closure_paths
    ]
    values[OUTPUT_ORDER[11]] = _json_bytes({
        "schema": "tetra.v1.roadmap.generation-closure.v61",
        "generation": "product-orchestration-v63",
        "members": closure_members,
        "member_count": len(closure_members),
        "source_rows": source_rows,
        "source_row_count": len(source_rows),
    })
    content_rows = [
        {
            "path": path,
            "bytes_u64": str(len(values[path])),
            "sha256": hashlib.sha256(values[path]).hexdigest(),
        }
        for path in OUTPUT_ORDER[:-1]
    ]
    generation_digest = hashlib.sha256(
        b"tetra-product-orchestration-v63\0"
        + b"".join(
            bytes.fromhex(row["sha256"])
            for row in [*content_rows, *source_rows]
        )
    ).hexdigest()
    transition = copy.deepcopy(generation["transition_policy"])
    transition.update({
        "authority_repair_owner_task_id": "V1-100",
        "authority_repair_ready_phase_id": NEXT_READY_PHASE,
        "authority_repair_root_phase_ids": list(ROOT_PHASES),
        "prior_bootstrap_trust_reusable": True,
        "prior_product_implementation_reusable_outside_invalidation": True,
        "prior_product_evidence_reusable": False,
    })
    values[ACTIVE_POINTER] = _json_bytes({
        "schema": "tetra.v1.authority-manifest.v63",
        "manifest_version": 63,
        "generation": "product-orchestration-v63",
        "active": True,
        "predecessor": {
            "path": V62_POINTER,
            "sha256": V62_POINTER_SHA256,
            "state": "IMMUTABLE_REPLAY_INPUT",
        },
        "native_authority": generation["native_authority"],
        "content_rows": content_rows,
        "content_row_count": len(content_rows),
        "source_rows": source_rows,
        "source_row_count": len(source_rows),
        "generation_sha256": generation_digest,
        "pointer_publish_policy": "ACTIVE_MANIFEST_REPLACED_LAST",
        "transition_policy": transition,
        "promotion_policy": generation["promotion_policy"],
    }, canonical=True)
    return {path: values[path] for path in OUTPUT_ORDER}


def _validate_output_bytes(root: Path, outputs: dict[str, bytes]) -> None:
    if tuple(outputs) != OUTPUT_ORDER:
        raise ValidationFailure("partial or reordered V63 generation")
    manifest = json.loads(outputs[ACTIVE_POINTER])
    for path, row in zip(OUTPUT_ORDER[:-1], manifest["content_rows"], strict=True):
        if row != {
            "path": path,
            "bytes_u64": str(len(outputs[path])),
            "sha256": hashlib.sha256(outputs[path]).hexdigest(),
        }:
            raise ValidationFailure(f"mixed or stale V63 member: {path}")
    for path, row in zip(SOURCE_PATHS, manifest["source_rows"], strict=True):
        payload = (root / path).read_bytes()
        if row != {
            "path": path,
            "bytes_u64": str(len(payload)),
            "sha256": hashlib.sha256(payload).hexdigest(),
        }:
            raise ValidationFailure(f"V63 renderer source binding drift: {path}")
    if outputs[ACTIVE_POINTER] != _json_bytes(manifest, canonical=True):
        raise ValidationFailure("V63 active manifest is not canonical JSON")


def _matches_output(path: Path, expected: bytes) -> bool:
    return _V62._matches_output(path, expected)


def run(root: Path, *, write: bool) -> dict[str, Any]:
    root = root.resolve(strict=True)
    outputs = _render_outputs(root)
    _validate_output_bytes(root, outputs)
    output_count = len(outputs)
    generation_sha256 = json.loads(outputs[ACTIVE_POINTER])["generation_sha256"]
    if not write:
        stale = [
            path for path, data in outputs.items()
            if not _matches_output(root / path, data)
        ]
        if stale:
            raise ValidationFailure(
                "authoritative V63 successor differs: " + ", ".join(stale)
            )
        del outputs
        gc.collect()
        generation = load_generation(root)
        validate_generation(root, generation)
        readiness_report(root, generation)
        return {"mode": "check", "status": "current", "output_count": output_count}
    journal = root / JOURNAL
    if journal.exists():
        raise ValidationFailure("pending V63 transaction requires manual audit")
    stage = Path(tempfile.mkdtemp(prefix=".product-orchestration-v63-stage-", dir=root))
    backups = stage / "backups"
    backups.mkdir()
    published: list[str] = []
    try:
        for path, data in outputs.items():
            target = stage / "outputs" / path
            target.parent.mkdir(parents=True, exist_ok=True)
            target.write_bytes(data)
        journal.write_bytes(_json_bytes({
            "schema": "tetra.v1.product-orchestration-transaction.v1",
            "state": "PREPARED",
            "output_order": list(OUTPUT_ORDER),
            "active_pointer": ACTIVE_POINTER,
        }, canonical=True))
        for index, path in enumerate(OUTPUT_ORDER):
            destination = root / path
            if destination.exists():
                shutil.copyfile(destination, backups / str(index))
            destination.parent.mkdir(parents=True, exist_ok=True)
            os.replace(stage / "outputs" / path, destination)
            published.append(path)
        stale = [
            path for path, data in outputs.items()
            if not _matches_output(root / path, data)
        ]
        if stale:
            raise ValidationFailure(
                "published V63 member differs: " + ", ".join(stale)
            )
        del outputs
        gc.collect()
        generation = load_generation(root)
        validate_generation(root, generation)
        readiness_report(root, generation)
        journal.unlink()
        return {
            "mode": "write",
            "status": "published",
            "output_count": output_count,
            "generation_sha256": generation_sha256,
        }
    except BaseException:
        for path in reversed(published):
            index = OUTPUT_ORDER.index(path)
            destination = root / path
            backup = backups / str(index)
            if backup.exists():
                os.replace(backup, destination)
            elif destination.exists():
                destination.unlink()
        if journal.exists():
            journal.unlink()
        raise
    finally:
        shutil.rmtree(stage, ignore_errors=True)


def main(arguments: list[str] | None = None) -> int:
    parser = argparse.ArgumentParser(
        description="Product Orchestration V63 shared digest cascade renderer"
    )
    modes = parser.add_mutually_exclusive_group()
    modes.add_argument("--check", action="store_true")
    modes.add_argument("--write", action="store_true")
    options = parser.parse_args(arguments)
    try:
        result = run(ROOT, write=options.write)
    except (
        ValidationFailure, OSError, KeyError, StopIteration, TypeError, ValueError
    ) as error:
        print(f"product-orchestration-v63: {error}", file=os.sys.stderr)
        return 1
    print(json.dumps(result, sort_keys=True))
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
