#!/usr/bin/env python3
"""Fail-closed tests for the V1 toolchain-lock bootstrap wrapper."""

from __future__ import annotations

import json
from pathlib import Path
import re
import shutil
import struct
import subprocess
import tempfile
import unittest
import hashlib


ROOT = Path(__file__).resolve().parents[3]
SCRIPT = ROOT / "tools/bootstrap/v1-toolchain.sh"
SCHEMA = ROOT / "docs/contracts/release/toolchain-lock.v2.schema.json"
SCHEMA_PREFIX = "https://tetra-lang.org/schemas/release/"
IDENTITY_COMMENT = re.compile(
    r"Identity domain (?P<domain>[^;]+); outer ID key (?P<key>[a-z0-9_]+);"
)
LANES = (
    "GO_RELEASE_TOOLS",
    "TETRA_NATIVE",
    "LINUX_TRACE_KERNEL_NATIVE",
    "SURFACE_HOST_NATIVE",
    "ACTOR_BROKER_NATIVE",
)


def canonical(value: object) -> bytes:
    if value is None:
        return b"null"
    if value is True:
        return b"true"
    if value is False:
        return b"false"
    if isinstance(value, int):
        return str(value).encode("ascii")
    if isinstance(value, str):
        return json.dumps(value, ensure_ascii=False, separators=(",", ":")).encode()
    if isinstance(value, list):
        return b"[" + b",".join(canonical(item) for item in value) + b"]"
    if isinstance(value, dict):
        rows = []
        for key in sorted(value, key=lambda item: item.encode("utf-16-be")):
            rows.append(canonical(key) + b":" + canonical(value[key]))
        return b"{" + b",".join(rows) + b"}"
    raise AssertionError(type(value))


def framed_digest(domain: str, value: object) -> str:
    payload = canonical(value)
    frame = domain.encode() + b"\0" + struct.pack(">Q", len(payload)) + payload
    return hashlib.sha256(frame).hexdigest()


class FixtureBuilder:
    def __init__(self) -> None:
        self.root = SCHEMA.parent
        self.cache: dict[str, dict[str, object]] = {}

    def load(self, name: str) -> dict[str, object]:
        if name not in self.cache:
            self.cache[name] = json.loads((self.root / name).read_text(encoding="utf-8"))
        return self.cache[name]

    def resolve(self, reference: str, current: str) -> tuple[dict[str, object], str]:
        if reference.startswith(SCHEMA_PREFIX):
            reference = reference[len(SCHEMA_PREFIX):]
        name, _, fragment = reference.partition("#")
        name = name or current
        value: object = self.load(name)
        if fragment:
            for token in fragment.removeprefix("/").split("/"):
                value = value[token.replace("~1", "/").replace("~0", "~")]  # type: ignore[index]
        return value, name  # type: ignore[return-value]

    def string(self, schema: dict[str, object]) -> str:
        pattern = schema.get("pattern")
        candidates = [
            "A", "PASS", "FAIL", "NONE", "NO_PUBLICATION", "0",
            "a", "A/A", "urn:A", "https://example.invalid/A",
            "0" * 40, "0" * 64,
        ]
        minimum = int(schema.get("minLength", 0))
        maximum = int(schema.get("maxLength", 4096))
        if pattern == "^[0-9a-f]{64}$":
            return "0" * 64
        if pattern == "^[0-9a-f]{40}$":
            return "0" * 40
        for candidate in candidates:
            if minimum <= len(candidate) <= maximum and (
                pattern is None or re.search(str(pattern), candidate)
            ):
                return candidate
        raise AssertionError(f"no string fixture for {schema}")

    def build(self, schema: dict[str, object], current: str) -> object:
        if "$ref" in schema:
            target, target_name = self.resolve(str(schema["$ref"]), current)
            return self.build(target, target_name)
        if "const" in schema:
            return schema["const"]
        if "enum" in schema:
            return schema["enum"][0]  # type: ignore[index]
        if "oneOf" in schema and schema.get("type") != "object" and "properties" not in schema:
            return self.build(schema["oneOf"][0], current)  # type: ignore[index]
        kind = schema.get("type")
        if kind == "object" or (kind is None and "properties" in schema):
            properties = schema.get("properties", {})
            value = {
                key: self.build(properties[key], current)  # type: ignore[index]
                for key in schema.get("required", [])  # type: ignore[union-attr]
            }
            if "oneOf" in schema:
                branch = schema["oneOf"][0]  # type: ignore[index]
                for key, child_schema in branch.get("properties", {}).items():
                    value[key] = self.build(child_schema, current)
            comment = str(schema.get("$comment", ""))
            match = IDENTITY_COMMENT.search(comment)
            if match is not None:
                key = match.group("key")
                body = dict(value)
                body.pop(key, None)
                value[key] = framed_digest(match.group("domain"), body)
            return value
        if kind == "array":
            count = int(schema.get("minItems", 0))
            items = schema["items"]  # type: ignore[index]
            if schema.get("uniqueItems") and isinstance(items, dict) and "enum" in items:
                return list(items["enum"][:count])  # type: ignore[index]
            return [
                self.build(items, current)  # type: ignore[arg-type]
                for _ in range(count)
            ]
        if kind == "string":
            return self.string(schema)
        if kind in ("integer", "number"):
            return int(schema.get("minimum", 0))
        if kind == "boolean":
            return False
        if kind == "null":
            return None
        raise AssertionError(f"unsupported fixture schema: {schema}")

    def identity(self, value: dict[str, object], schema_name: str) -> None:
        schema = self.load(schema_name)
        match = IDENTITY_COMMENT.search(str(schema["$comment"]))
        assert match is not None
        body = dict(value)
        body.pop(match.group("key"), None)
        value[match.group("key")] = framed_digest(match.group("domain"), body)

    def lock(self) -> dict[str, object]:
        lock = self.build(self.load(SCHEMA.name), SCHEMA.name)
        assert isinstance(lock, dict)
        lanes = []
        lane_schema = self.load("toolchain-lane-row.v2.schema.json")
        for ordinal, lane_kind in enumerate(LANES):
            lane = self.build(lane_schema, "toolchain-lane-row.v2.schema.json")
            assert isinstance(lane, dict)
            lane["ordinal"] = ordinal
            lane["lane_kind"] = lane_kind
            lane["capsule_generation"] = 1
            lane["network_policy"] = "NO_SOCKET"
            for count_key, array_key in (
                ("capsule_member_count", "capsule_members"),
                ("product_materializer_count", "product_materializers"),
                ("direct_consumer_count", "direct_consumers"),
                ("source_input_count", "source_inputs"),
                ("semantic_input_count", "semantic_inputs"),
                ("output_count", "outputs"),
                ("invalidation_descendant_count", "invalidation_descendants"),
            ):
                lane[count_key] = len(lane[array_key])  # type: ignore[arg-type]
            self.identity(lane, "toolchain-lane-row.v2.schema.json")
            lanes.append(lane)
        lock["schema_version"] = 2
        lock["capsule_generation"] = 1
        lock["lane_count"] = 5
        lock["lanes"] = lanes
        lock["ordered_rows_sha256"] = framed_digest(
            "tetra.release.toolchain-lock.v2.ordered-rows",
            lanes,
        )
        self.identity(lock, SCHEMA.name)
        return lock


class V1ToolchainTest(unittest.TestCase):
    def run_wrapper(self, *args: str) -> subprocess.CompletedProcess[str]:
        return subprocess.run(
            ["bash", str(SCRIPT), *args],
            cwd=ROOT,
            text=True,
            stdout=subprocess.PIPE,
            stderr=subprocess.PIPE,
            check=False,
        )

    def test_missing_lock_fails_closed(self):
        result = self.run_wrapper(
            "--verify-lock", "does-not-exist.json",
            "--schema", str(SCHEMA),
            "--expected-lanes", "5",
        )
        self.assertNotEqual(result.returncode, 0)
        self.assertIn("lock", result.stderr.lower())

    def test_duplicate_json_key_is_rejected_before_schema_validation(self):
        with tempfile.TemporaryDirectory() as directory:
            lock = Path(directory) / "lock.json"
            lock.write_text(
                '{"schema":"x","schema":"y"}',
                encoding="utf-8",
            )
            result = self.run_wrapper(
                "--verify-lock", str(lock),
                "--schema", str(SCHEMA),
                "--expected-lanes", "5",
            )
        self.assertNotEqual(result.returncode, 0)
        self.assertIn("duplicate", result.stderr.lower())

    def test_noncanonical_json_is_rejected(self):
        with tempfile.TemporaryDirectory() as directory:
            lock = Path(directory) / "lock.json"
            lock.write_text(
                json.dumps({"schema": "invalid"}, indent=2),
                encoding="utf-8",
            )
            result = self.run_wrapper(
                "--verify-lock", str(lock),
                "--schema", str(SCHEMA),
                "--expected-lanes", "5",
            )
        self.assertNotEqual(result.returncode, 0)
        self.assertIn("canonical", result.stderr.lower())

    def test_non_i_json_surrogate_fails_with_a_bounded_contract_error(self):
        with tempfile.TemporaryDirectory() as directory:
            lock = Path(directory) / "lock.json"
            lock.write_bytes(b'{"schema":"\\ud800"}')
            result = self.run_wrapper(
                "--verify-lock", str(lock),
                "--schema", str(SCHEMA),
                "--expected-lanes", "5",
            )
        self.assertEqual(result.returncode, 23)
        self.assertNotIn("Traceback", result.stderr)
        self.assertIn("unicode", result.stderr.lower())

    def test_finite_five_lane_lock_passes_complete_schema_and_identity_replay(self):
        lock_value = FixtureBuilder().lock()
        with tempfile.TemporaryDirectory() as directory:
            lock = Path(directory) / "lock.json"
            lock.write_bytes(canonical(lock_value))
            result = self.run_wrapper(
                "--verify-lock", str(lock),
                "--schema", str(SCHEMA),
                "--expected-lanes", "5",
            )
        self.assertEqual(result.returncode, 0, result.stderr)
        self.assertEqual(result.stdout.strip(), lock_value["lock_id"])

    def test_lane_reorder_and_claim_blind_rehash_are_rejected(self):
        builder = FixtureBuilder()
        for mutation in ("reorder", "rehash"):
            with self.subTest(mutation=mutation), tempfile.TemporaryDirectory() as directory:
                lock_value = builder.lock()
                lanes = lock_value["lanes"]
                assert isinstance(lanes, list)
                lanes[0], lanes[1] = lanes[1], lanes[0]
                if mutation == "rehash":
                    lock_value["ordered_rows_sha256"] = framed_digest(
                        "tetra.release.toolchain-lock.v2.ordered-rows",
                        lanes,
                    )
                    builder.identity(lock_value, SCHEMA.name)
                lock = Path(directory) / "lock.json"
                lock.write_bytes(canonical(lock_value))
                result = self.run_wrapper(
                    "--verify-lock", str(lock),
                    "--schema", str(SCHEMA),
                    "--expected-lanes", "5",
                )
            self.assertNotEqual(result.returncode, 0)
            self.assertRegex(result.stderr.lower(), r"(identity|lane)")

    def test_referenced_schema_drift_is_rejected(self):
        lock_value = FixtureBuilder().lock()
        with tempfile.TemporaryDirectory() as directory:
            schema_root = Path(directory) / "schemas"
            shutil.copytree(SCHEMA.parent, schema_root)
            unused_item = schema_root / "qualification-gate-row.v2.schema.json"
            unused_item.write_bytes(unused_item.read_bytes() + b"\n")
            lock = Path(directory) / "lock.json"
            lock.write_bytes(canonical(lock_value))
            result = self.run_wrapper(
                "--verify-lock", str(lock),
                "--schema", str(schema_root / SCHEMA.name),
                "--expected-lanes", "5",
            )
        self.assertNotEqual(result.returncode, 0)
        self.assertIn("digest", result.stderr.lower())

    def test_exec_uses_only_the_locked_environment(self):
        builder = FixtureBuilder()
        lock_value = builder.lock()
        lanes = lock_value["lanes"]
        assert isinstance(lanes, list)
        lane = lanes[0]
        assert isinstance(lane, dict)
        environment = {
            "ordinal": 0,
            "name": "PATH",
            "value": "/usr/bin",
            "row_id": "0" * 64,
        }
        builder.identity(environment, "environment-row.v1.schema.json")
        lane["environment"] = [environment]
        lane["argv"] = ["true"]
        builder.identity(lane, "toolchain-lane-row.v2.schema.json")
        lock_value["ordered_rows_sha256"] = framed_digest(
            "tetra.release.toolchain-lock.v2.ordered-rows",
            lanes,
        )
        builder.identity(lock_value, SCHEMA.name)
        with tempfile.TemporaryDirectory() as directory:
            lock = Path(directory) / "lock.json"
            lock.write_bytes(canonical(lock_value))
            result = self.run_wrapper(
                "--exec", "--lock", str(lock), "--lane", "GO_RELEASE_TOOLS",
                "--", "true",
            )
        self.assertEqual(result.returncode, 0, result.stderr)

    def test_unknown_mode_is_rejected(self):
        result = self.run_wrapper("--unknown")
        self.assertNotEqual(result.returncode, 0)
        self.assertIn("usage", result.stderr.lower())


if __name__ == "__main__":
    unittest.main()
