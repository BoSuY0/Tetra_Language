#!/usr/bin/env python3
"""Independent identity and transport checks for NativeCommandSourceRegistryV1."""

from __future__ import annotations

import copy
import hashlib
import json
from pathlib import Path
import struct
import unittest


ROOT = Path(__file__).resolve().parents[3]
REGISTRY = ROOT / "docs/release/v1_0/native-command-source-registry.v1.json"
PAIRS = (
    ("bind-rust-stage0", "tools/cmd/bind-rust-stage0/main.go"),
    ("build-native-bootstrap-capsule", "tools/cmd/build-native-bootstrap-capsule/main.go"),
    ("capture-native-bootstrap-sources", "tools/cmd/capture-native-bootstrap-sources/main.go"),
    ("capture-rust-bootstrap-metadata", "tools/cmd/capture-rust-bootstrap-metadata/main.go"),
    ("derive-rust-source-tree", "tools/cmd/derive-rust-source-tree/main.go"),
    ("derive-rust-vendored-closure", "tools/cmd/derive-rust-vendored-closure/main.go"),
    ("manifest-native-bootstrap-patches", "tools/cmd/manifest-native-bootstrap-patches/main.go"),
    ("publish-a8-product-binding", "tools/cmd/publish-a8-product-binding/main.go"),
    ("qualify-native-bootstrap-capsule", "tools/cmd/qualify-native-bootstrap-capsule/main.go"),
    ("run-rust-compiler-repair-corpus", "tools/cmd/run-rust-compiler-repair-corpus/main.go"),
    ("validate-a8-product-binding", "tools/cmd/validate-a8-product-binding/main.go"),
    ("validate-native-bootstrap-capsule", "tools/cmd/validate-native-bootstrap-capsule/main.go"),
    ("verify-native-bootstrap-acquire", "tools/cmd/verify-native-bootstrap-acquire/main.go"),
    ("verify-rust-source-tree-v1.py", "scripts/release/v1_0/verify-rust-source-tree-v1.py"),
    ("verify-native-bootstrap-capture", "tools/cmd/verify-native-bootstrap-capture/main.go"),
)


def canonical(value: object) -> bytes:
    return json.dumps(value, ensure_ascii=False, sort_keys=True, separators=(",", ":")).encode()


def identity(domain: str, value: dict[str, object], key: str) -> str:
    body = {name: item for name, item in value.items() if name != key}
    payload = canonical(body)
    return hashlib.sha256(domain.encode() + b"\0" + struct.pack(">Q", len(payload)) + payload).hexdigest()


class NativeCommandSourceRegistryV1Test(unittest.TestCase):
    def test_exact_pair_map_nested_identities_and_transport_equality(self):
        value = json.loads(REGISTRY.read_text(encoding="utf-8"))
        self.assertEqual(value["decision_id"], "TD-010F-A8-PRODUCT-CAPSULE-V12")
        self.assertEqual(value["row_count"], 15)
        self.assertEqual(value["evidence_state"], "STATIC_EXPECTATION")
        self.assertEqual(value["evidence_count"], 0)
        self.assertIsNone(value["g0_producer"])
        self.assertIsNone(value["g0_authority"])
        self.assertIsNone(value["source_digest_set"])
        self.assertEqual(
            tuple((row["executable_id"], row["source"]["source_entry"]) for row in value["rows"]),
            PAIRS,
        )
        self.assertEqual(value["ordered_rows_sha256"], hashlib.sha256(canonical(value["rows"])).hexdigest())
        self.assertEqual(
            value["executable_id_set_sha256"],
            hashlib.sha256(canonical(sorted(row["executable_id"] for row in value["rows"]))).hexdigest(),
        )
        self.assertEqual(
            value["source_path_set_sha256"],
            hashlib.sha256(canonical(sorted(row["source"]["source_entry"] for row in value["rows"]))).hexdigest(),
        )
        self.assertEqual(
            value["pair_map_sha256"],
            hashlib.sha256(canonical([
                {"executable_id": row["executable_id"], "source_path": row["source"]["source_entry"]}
                for row in value["rows"]
            ])).hexdigest(),
        )
        self.assertEqual(value["rows"][2]["inputs"][0]["schema_role"], "native-bootstrap-recipe.v3")
        self.assertEqual(value["rows"][2]["outputs"][1]["schema_role"], "capture-receipt.v2")
        for ordinal, row in enumerate(value["rows"]):
            self.assertEqual(row["ordinal"], ordinal)
            self.assertEqual(
                row["row_id"], identity("tetra.release.native-command-source-row.v1", row, "row_id")
            )
            fd_triples = {
                (item["fd"], item["direction"], item["access_mode"])
                for item in row["fd_map"]
            }
            for transport in row["transport_bindings"]:
                self.assertEqual(
                    transport["binding_id"],
                    identity("tetra.release.transport-binding.v1", transport, "binding_id"),
                )
                arm_triples = {
                    (item["fd"], item["direction"], item["access_mode"])
                    for item in transport["arms"]
                }
                self.assertEqual(arm_triples, fd_triples)
                for arm in transport["arms"]:
                    self.assertEqual(
                        arm["arm_id"], identity("tetra.release.transport-arm.v1", arm, "arm_id")
                    )
        self.assertEqual(
            value["registry_id"],
            identity("tetra.release.native-command-source-registry.v1", value, "registry_id"),
        )
        self.assertEqual(
            value["rows"][4]["argv"][0]["argv"][-1],
            "--archive-profile=RUST_1_97_1_SOURCE_V2",
        )
        self.assertEqual(
            value["rows"][13]["argv"][0]["argv"][-1],
            "--archive-profile=LARGE_SOURCE_V1",
        )

    def test_transport_or_pair_mutations_change_identity(self):
        value = json.loads(REGISTRY.read_text(encoding="utf-8"))
        original = value["registry_id"]
        mutations = []
        bad = copy.deepcopy(value)
        bad["rows"][0]["transport_bindings"][0]["arms"].pop()
        mutations.append(bad)
        bad = copy.deepcopy(value)
        bad["rows"][13]["source"]["source_entry"] = "scripts/release/v1_0/other.py"
        mutations.append(bad)
        for mutated in mutations:
            self.assertNotEqual(
                identity("tetra.release.native-command-source-registry.v1", mutated, "registry_id"),
                original,
            )


if __name__ == "__main__":
    unittest.main()
