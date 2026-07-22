#!/usr/bin/env python3
"""Independent identity and frozen-inventory checks for Native row 5."""

from __future__ import annotations

import hashlib
import json
import os
from pathlib import Path
import struct
import unittest


EXPECTED_COUNTS = (1975, 312, 118053, 0, 5)
PACKAGE_ARRAY_SHA256 = "13a733a8da68d2fb09e98945ec8f46a317681b6f770defd45f582e5e6a6286f3"
CHECKSUM_TRIPLE_SHA256 = "2fc7d7e24420af6aaa8edb2d6d55e2311388b7ffb63674aaafd2deb1041f869f"
BUILD_PATH_SHA256 = "d5c4fb6d8437f0380d0531069bac607afa80b0c2c57bf760fd357279c9f8692a"


def canonical(value: object) -> bytes:
    return json.dumps(
        value, ensure_ascii=False, sort_keys=True, separators=(",", ":"), allow_nan=False
    ).encode()


def identity(domain: str, value: dict[str, object], key: str) -> str:
    payload = canonical({name: item for name, item in value.items() if name != key})
    return hashlib.sha256(
        domain.encode() + b"\0" + struct.pack(">Q", len(payload)) + payload
    ).hexdigest()


class DeriveRustVendoredClosureV1Test(unittest.TestCase):
    def test_exact_closure_when_evidence_path_is_supplied(self):
        supplied = os.environ.get("TETRA_RUST_VENDOR_CLOSURE")
        if not supplied:
            self.skipTest("set TETRA_RUST_VENDOR_CLOSURE for exact row 5 replay")
        path = Path(supplied)
        raw = path.read_bytes()
        value = json.loads(raw)
        self.assertEqual(raw, canonical(value))
        self.assertEqual(value["schema"], "https://tetra-lang.org/schemas/release/rust-vendored-closure.v1.schema.json")
        self.assertEqual(value["source_id"], "SL-RUST-1_97_1")
        self.assertEqual(value["vendor_root"], "vendor")
        self.assertEqual(
            (
                value["package_count"], value["build_script_count"],
                value["checksum_count"], value["patch_count"],
                value["forbidden_lookup_count"],
            ),
            EXPECTED_COUNTS,
        )
        self.assertEqual(
            value["closure_id"],
            identity("tetra.release.rust-vendored-closure.v1", value, "closure_id"),
        )
        domains = (
            ("packages", "tetra.release.rust-vendor-package-row.v1"),
            ("build_scripts", "tetra.release.rust-build-script-row.v1"),
            ("checksums", "tetra.release.rust-vendor-checksum-row.v1"),
            ("forbidden_lookups", "tetra.release.forbidden-lookup-row.v1"),
        )
        for field, domain in domains:
            for ordinal, row in enumerate(value[field]):
                self.assertEqual(row["ordinal"], ordinal, (field, ordinal))
                self.assertEqual(row["row_id"], identity(domain, row, "row_id"), (field, ordinal))
        package_directories = []
        checksum_rows_by_package: list[list[dict[str, object]]] = [
            [] for _ in value["packages"]
        ]
        for package in value["packages"]:
            source = package["source"]
            self.assertEqual(
                source["binding_id"],
                identity("tetra.release.source-file-binding.v1", source, "binding_id"),
            )
            package_directories.append(source["path"].split("/")[1])
        triples = []
        for row in value["checksums"]:
            self.assertEqual(row["sha256"], row["cargo_checksum"])
            checksum_rows_by_package[row["package_ordinal"]].append(row)
            triples.append([
                package_directories[row["package_ordinal"]], row["path"], row["cargo_checksum"]
            ])
        for package, rows in zip(value["packages"], checksum_rows_by_package, strict=True):
            payload = canonical(rows)
            manifest_id = hashlib.sha256(
                b"tetra.release.rust-vendor-directory-manifest.v1\0"
                + struct.pack(">Q", len(payload)) + payload
            ).hexdigest()
            self.assertEqual(package["directory_manifest_id"], manifest_id)
        build_paths = [
            package_directories[row["package_ordinal"]] + "/" + row["path"]
            for row in value["build_scripts"]
        ]
        self.assertEqual(hashlib.sha256(canonical(package_directories)).hexdigest(), PACKAGE_ARRAY_SHA256)
        self.assertEqual(hashlib.sha256(canonical(triples)).hexdigest(), CHECKSUM_TRIPLE_SHA256)
        self.assertEqual(hashlib.sha256(canonical(build_paths)).hexdigest(), BUILD_PATH_SHA256)
        self.assertEqual(
            [row["token"] for row in value["forbidden_lookups"]],
            [".cargo/config.toml", "CARGO_HOME", "git+", "https://", "registry+"],
        )


if __name__ == "__main__":
    unittest.main()
