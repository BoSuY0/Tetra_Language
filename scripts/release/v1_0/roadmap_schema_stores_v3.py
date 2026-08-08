#!/usr/bin/env python3
"""Closed Current-v2 and immutable Historical-v5 roadmap schema stores.

This module deliberately exposes two typed constructors.  Current-v2 and
Historical-v5 bytes are never selected through a mode switch inferred from an
input document.
"""

from __future__ import annotations

from contextlib import contextmanager
from dataclasses import dataclass
import hashlib
import json
import os
from pathlib import Path, PurePosixPath
import re
import stat
import struct
import threading
from types import MappingProxyType
from typing import Any, Iterable, Iterator


SHA_RE = re.compile(r"^[0-9a-f]{64}$")
MAX_JSON_BYTES = 32 * 1024 * 1024
P74_ENGINE_SHA256 = (
    "b60794ed4e7fc9b2328c86e9e787fd264fd078886eb87354449f676cbe45c28f"
)
CURRENT_MEMBER_PATHS = (
    "docs/contracts/release/v1-roadmap-execution-kernel.v2.schema.json",
    "docs/contracts/release/v1-roadmap-execution-receipts.v2.schema.json",
    "docs/contracts/release/v1-roadmap-json-resolution.v2.schema.json",
    "docs/contracts/release/v1-roadmap-output-content-registry.v2.schema.json",
    "docs/contracts/release/v1-roadmap-proof-cases.v2.schema.json",
    "docs/contracts/release/v1-roadmap-proof-registry.v2.schema.json",
)
HISTORICAL_MEMBER_PATHS = tuple(path.replace(".v2.", ".v1.") for path in CURRENT_MEMBER_PATHS)
CURRENT_SEMANTIC_PATH = "docs/contracts/release/v1-roadmap-json-resolution.v2.json"
HISTORICAL_FIXTURE_PATH = "docs/contracts/release/v1-roadmap-json-resolution.v1.json"
CAS_PREFIX = "docs/contracts/release/archive/roadmap-schema-v1/objects/sha256"
CURRENT_SCHEMA = "tetra.v1.roadmap.current-schema-store.v1"
CURRENT_MANIFEST_SCHEMA_SHA256 = (
    "3e5e6cfe1e6d765fb60774e378c21dc02bb869650b6ccac3812631372acbc508"
)
HISTORICAL_SCHEMA = "tetra.v1.roadmap.historical-schema-store.v5"
HISTORICAL_MANIFEST_SCHEMA_SHA256 = (
    "3b0b1987ec3675cfdc2cee71a24704ad5201473ce62f2bba801a683cadbf91e3"
)
HISTORICAL_MANIFEST_SHA256 = (
    "44f988e355237f7d04a70a11f8830e07364206097c0b46ad949b4165401e9f58"
)
HISTORICAL_STORE_ID = (
    "4a82ab250300192196681efeef374a9a7f93759dcf47514af691904922fd5e2b"
)
HISTORICAL_RECEIPT_SHA256 = (
    "ced869944bbd1d1125d8aec16d48328403ce35af860eaa9a5954c2b3cdb66241"
)
HISTORICAL_RECEIPT_SCHEMA_SHA256 = (
    "34da4065c8f5202c9493e9078b77e38c242c21d10d0d3f237d55ed6cd92021b4"
)
HISTORICAL_RECEIPT_PATH = (
    "docs/contracts/release/archive/"
    "v1-roadmap-historical-capture-receipt.v4.json"
)
HISTORICAL_PREDECESSOR_RECEIPT_PATH = (
    "docs/contracts/release/archive/"
    "v1-roadmap-historical-capture-receipt.v3.json"
)
HISTORICAL_PREDECESSOR_MANIFEST_PATH = (
    "docs/contracts/release/archive/"
    "v1-roadmap-historical-schema-store.v4.json"
)
HISTORICAL_CONTROLLER_SOURCES = (
    ("ENTRYPOINT", "scripts/release/v1_0/build-roadmap-schema-closure-v5.py"),
    (
        "SCHEMA_STORE_HELPER",
        "scripts/release/v1_0/roadmap_schema_stores_v2.py",
    ),
)
HISTORICAL_TEMPLATE_INPUTS = (
    (
        "PREDECESSOR_RECEIPT_SCHEMA",
        "docs/contracts/release/archive/"
        "v1-roadmap-historical-capture-receipt.v3.schema.json",
        0o644,
        "12b3cccbffae2f016f0371817880ec4da0d8208027be54f23d373888aa31aaa8",
    ),
    (
        "PREDECESSOR_RECEIPT",
        HISTORICAL_PREDECESSOR_RECEIPT_PATH,
        0o444,
        "a009a31d26da93955a1f27b4f422b51f4fdef9bc2bf4ea3fb3d0a2c5f7dbba48",
    ),
    (
        "PREDECESSOR_MANIFEST_SCHEMA",
        "docs/contracts/release/archive/"
        "v1-roadmap-historical-schema-store.v4.schema.json",
        0o644,
        "39f8d06f230a7c3c9a53d1288a089c34535ee2828d988a5fbc555b782b2949a1",
    ),
    (
        "PREDECESSOR_MANIFEST",
        HISTORICAL_PREDECESSOR_MANIFEST_PATH,
        0o444,
        "03f7802446ea9252649268c782fbc1166ae20a6c6e973f2a715eecf3e86561a3",
    ),
)


class SchemaStoreError(ValueError):
    """A stable fail-closed schema-store error."""


def _reject_float(_: str) -> None:
    raise SchemaStoreError("floating-point JSON numbers are forbidden")


def _object_pairs(pairs: list[tuple[str, Any]]) -> dict[str, Any]:
    result: dict[str, Any] = {}
    for key, value in pairs:
        if key in result:
            raise SchemaStoreError(f"duplicate JSON key: {key}")
        result[key] = value
    return result


def strict_json(data: bytes) -> Any:
    if len(data) > MAX_JSON_BYTES:
        raise SchemaStoreError("JSON input exceeds 32 MiB")
    if data.startswith(b"\xef\xbb\xbf"):
        raise SchemaStoreError("JSON BOM is forbidden")
    try:
        text = data.decode("utf-8", errors="strict")
        value = json.loads(
            text,
            object_pairs_hook=_object_pairs,
            parse_float=_reject_float,
            parse_constant=_reject_float,
        )
    except (UnicodeDecodeError, json.JSONDecodeError) as exc:
        raise SchemaStoreError(f"invalid JSON: {exc}") from exc

    def depth(node: Any, level: int = 0) -> None:
        if level > 128:
            raise SchemaStoreError("JSON depth exceeds 128")
        if isinstance(node, dict):
            for key, child in node.items():
                if not isinstance(key, str):
                    raise SchemaStoreError("non-string object key")
                depth(child, level + 1)
        elif isinstance(node, list):
            for child in node:
                depth(child, level + 1)
        elif isinstance(node, int) and not (-(2**53) + 1 <= node <= 2**53 - 1):
            raise SchemaStoreError("non-I-JSON integer")

    depth(value)
    return value


def jcs(value: Any) -> bytes:
    """Return bounded RFC 8785 bytes for the integer-only Tetra profile."""

    output = bytearray()

    def append(payload: bytes) -> None:
        if len(payload) > MAX_JSON_BYTES - len(output):
            raise SchemaStoreError("JCS output exceeds 32 MiB")
        output.extend(payload)

    def string(value: str) -> None:
        append(b'"')
        escapes = {
            '"': '\\"', "\\": "\\\\", "\b": "\\b", "\t": "\\t",
            "\n": "\\n", "\f": "\\f", "\r": "\\r",
        }
        for character in value:
            codepoint = ord(character)
            if 0xD800 <= codepoint <= 0xDFFF:
                raise SchemaStoreError("unpaired surrogate is forbidden")
            if character in escapes:
                append(escapes[character].encode("ascii"))
            elif codepoint <= 0x1F:
                append(f"\\u{codepoint:04x}".encode("ascii"))
            else:
                append(character.encode("utf-8"))
        append(b'"')

    def utf16_key(value: str) -> bytes:
        try:
            return value.encode("utf-16-be", errors="strict")
        except UnicodeEncodeError as exc:
            raise SchemaStoreError("unpaired surrogate object key") from exc

    def encode(node: Any, depth: int = 0) -> None:
        if depth > 128:
            raise SchemaStoreError("JCS depth exceeds 128")
        if node is None:
            append(b"null")
            return
        if node is True:
            append(b"true")
            return
        if node is False:
            append(b"false")
            return
        if isinstance(node, int) and not isinstance(node, bool):
            if not (-(2**53) + 1 <= node <= 2**53 - 1):
                raise SchemaStoreError("non-I-JSON integer")
            append(str(node).encode("ascii"))
            return
        if isinstance(node, float):
            raise SchemaStoreError("floating-point JCS numbers are forbidden")
        if isinstance(node, str):
            string(node)
            return
        if isinstance(node, (list, tuple)):
            append(b"[")
            for index, item in enumerate(node):
                if index:
                    append(b",")
                encode(item, depth + 1)
            append(b"]")
            return
        if isinstance(node, (dict, MappingProxyType)):
            if any(not isinstance(key, str) for key in node):
                raise SchemaStoreError("non-string JCS object key")
            keys = sorted(node, key=utf16_key)
            append(b"{")
            for index, key in enumerate(keys):
                if index:
                    append(b",")
                string(key)
                append(b":")
                encode(node[key], depth + 1)
            append(b"}")
            return
        raise SchemaStoreError(f"non-JSON JCS value: {type(node).__name__}")

    encode(value)
    return bytes(output)


def sha(data: bytes) -> str:
    return hashlib.sha256(data).hexdigest()


def object_id(domain: str, value: Any) -> str:
    payload = jcs(value)
    return sha(domain.encode("ascii") + b"\0" + struct.pack(">Q", len(payload)) + payload)


def framed_set_id(domain: str, rows: list[dict[str, Any]]) -> str:
    preimage = domain.encode("ascii") + b"\0" + struct.pack(">I", len(rows))
    for row in rows:
        payload = jcs(row)
        preimage += struct.pack(">I", len(payload)) + payload
    return sha(preimage)


def historical_archive_object_id(row: dict[str, Any]) -> str:
    role = row["role"].encode("utf-8")
    path = row["original_path"].encode("utf-8")
    return sha(
        b"tetra.roadmap.historical-archive-object.v1\0"
        + struct.pack(">I", len(role)) + role
        + struct.pack(">I", len(path)) + path
        + struct.pack(">Q", row["payload_bytes_u64"])
        + bytes.fromhex(row["payload_sha256"])
    )


def normalized_path(path: str) -> str:
    parsed = PurePosixPath(path)
    if path != parsed.as_posix() or parsed.is_absolute() or ".." in parsed.parts:
        raise SchemaStoreError(f"non-normalized path: {path}")
    if not path or "\\" in path or "\x00" in path:
        raise SchemaStoreError(f"invalid path: {path!r}")
    return path


def _fd_root(fd: int) -> Path:
    try:
        target = Path(os.readlink(f"/proc/self/fd/{fd}"))
    except OSError as exc:
        raise SchemaStoreError(f"invalid root descriptor: {exc}") from exc
    if not target.is_dir():
        raise SchemaStoreError("root descriptor is not a directory")
    return target


def _retain_root_fd(fd: int) -> int:
    try:
        retained = os.dup(fd)
        info = os.fstat(retained)
    except OSError as exc:
        raise SchemaStoreError(f"cannot retain repository root: {exc}") from exc
    if not stat.S_ISDIR(info.st_mode):
        os.close(retained)
        raise SchemaStoreError("repository root descriptor is not a directory")
    return retained


def _stable_identity(info: os.stat_result) -> tuple[int, ...]:
    return (
        info.st_dev, info.st_ino, info.st_mode, info.st_nlink, info.st_size,
        info.st_mtime_ns, info.st_ctime_ns,
    )


def _capture_regular_at(
    root_fd: int,
    relative: str,
    required_mode: int,
    maximum_bytes: int = 32 * 1024 * 1024,
) -> tuple[bytes, os.stat_result]:
    """Read one stable regular file through a no-follow component walk."""

    normalized_path(relative)
    components = relative.split("/")
    parent = os.dup(root_fd)
    descriptor = -1
    try:
        for component in components[:-1]:
            next_fd = os.open(
                component,
                os.O_RDONLY | os.O_DIRECTORY | os.O_NOFOLLOW | os.O_CLOEXEC,
                dir_fd=parent,
            )
            os.close(parent)
            parent = next_fd
        descriptor = os.open(
            components[-1],
            os.O_RDONLY | os.O_NOFOLLOW | os.O_CLOEXEC,
            dir_fd=parent,
        )
        before = os.fstat(descriptor)
        if (
            not stat.S_ISREG(before.st_mode)
            or stat.S_IMODE(before.st_mode) != required_mode
            or before.st_nlink != 1
            or before.st_size <= 0
            or before.st_size > maximum_bytes
            or os.listxattr(descriptor)
        ):
            raise SchemaStoreError(
                f"store input type/mode/xattr/nlink/size mismatch: {relative}"
            )
        payload = bytearray()
        while len(payload) <= maximum_bytes:
            chunk = os.read(
                descriptor, min(1024 * 1024, maximum_bytes + 1 - len(payload))
            )
            if not chunk:
                break
            payload.extend(chunk)
        after = os.fstat(descriptor)
        if (
            _stable_identity(before) != _stable_identity(after)
            or os.listxattr(descriptor)
            or len(payload) != before.st_size
        ):
            raise SchemaStoreError(f"store input changed during read: {relative}")
        return bytes(payload), after
    except OSError as exc:
        raise SchemaStoreError(f"descriptor read failed for {relative}: {exc}") from exc
    finally:
        if descriptor >= 0:
            os.close(descriptor)
        os.close(parent)


def _read_regular_at(
    root_fd: int,
    relative: str,
    required_mode: int,
    maximum_bytes: int = 32 * 1024 * 1024,
) -> bytes:
    return _capture_regular_at(
        root_fd, relative, required_mode, maximum_bytes
    )[0]


def _read_regular(root: Path, relative: str, required_mode: int = 0o644) -> bytes:
    root_fd = os.open(root, os.O_RDONLY | os.O_DIRECTORY | os.O_CLOEXEC)
    try:
        return _read_regular_at(root_fd, relative, required_mode)
    finally:
        os.close(root_fd)


def _directory_identity_at(root_fd: int, relative: str) -> os.stat_result:
    normalized_path(relative)
    descriptor = os.dup(root_fd)
    try:
        for component in relative.split("/"):
            next_fd = os.open(
                component,
                os.O_RDONLY | os.O_DIRECTORY | os.O_NOFOLLOW | os.O_CLOEXEC,
                dir_fd=descriptor,
            )
            os.close(descriptor)
            descriptor = next_fd
        info = os.fstat(descriptor)
        if not stat.S_ISDIR(info.st_mode):
            raise SchemaStoreError(f"not a stable directory: {relative}")
        return info
    except OSError as exc:
        raise SchemaStoreError(f"directory traversal failed: {relative}: {exc}") from exc
    finally:
        os.close(descriptor)


def _historical_controller_source_rows_at(root_fd: int) -> list[dict[str, Any]]:
    rows: list[dict[str, Any]] = []
    for ordinal, (role, relative) in enumerate(HISTORICAL_CONTROLLER_SOURCES, 1):
        payload = _read_regular_at(root_fd, relative, 0o644, 8 * 1024 * 1024)
        rows.append({
            "schema": "tetra.roadmap.historical-capture-controller-source.v1",
            "ordinal": ordinal,
            "role": role,
            "path": relative,
            "mode_u32": 0o644,
            "bytes_u64": len(payload),
            "sha256": sha(payload),
        })
    return rows


def _historical_controller_source_rows(root: Path) -> list[dict[str, Any]]:
    root_fd = os.open(root, os.O_RDONLY | os.O_DIRECTORY | os.O_CLOEXEC)
    try:
        return _historical_controller_source_rows_at(root_fd)
    finally:
        os.close(root_fd)


def _walk(node: Any, pointer: str = "") -> Iterable[tuple[str, Any]]:
    yield pointer, node
    if isinstance(node, dict):
        for key in sorted(node):
            escaped = key.replace("~", "~0").replace("/", "~1")
            yield from _walk(node[key], f"{pointer}/{escaped}")
    elif isinstance(node, list):
        for index, child in enumerate(node):
            yield from _walk(child, f"{pointer}/{index}")


def _closure_ids(document: Any, generation: str) -> tuple[str, str, str]:
    refs: list[dict[str, Any]] = []
    retained: list[dict[str, Any]] = []
    advanced: list[dict[str, Any]] = []
    for pointer, node in _walk(document):
        if not isinstance(node, dict):
            continue
        for keyword in ("$ref", "$dynamicRef"):
            if keyword in node:
                reference = node[keyword]
                if not isinstance(reference, str):
                    raise SchemaStoreError("non-string schema reference")
                if generation == "v2" and re.search(
                    r"roadmap-(execution-kernel|execution-receipts|json-resolution|"
                    r"output-content-registry|proof-cases|proof-registry)\.v1(?:[.#/]|$)",
                    reference,
                ):
                    raise SchemaStoreError(f"v2 aggregate back-edge: {reference}")
                refs.append({"pointer": pointer, "keyword": keyword, "reference": reference})
        if pointer.startswith("/$defs/") and pointer.count("/") == 2:
            row = {"pointer": pointer, "fragment_sha256": sha(jcs(node))}
            (retained if re.search(r"V1$", pointer) else advanced).append(row)
    refs.sort(key=lambda row: (row["pointer"], row["keyword"], row["reference"]))
    retained.sort(key=lambda row: row["pointer"])
    advanced.sort(key=lambda row: row["pointer"])
    return (
        object_id("tetra.roadmap.resolved-reference-set.v1", refs),
        object_id("tetra.roadmap.retained-definition-set.v1", retained),
        object_id("tetra.roadmap.advanced-definition-set.v1", advanced),
    )


def _topology_constants(document: Any) -> dict[str, list[int]]:
    keys = (
        "product_task_count",
        "product_hard_edge_count",
        "unified_task_count",
        "unified_hard_edge_count",
    )
    values: dict[str, list[int]] = {key: [] for key in keys}
    for _, node in _walk(document):
        if not isinstance(node, dict):
            continue
        props = node.get("properties")
        if not isinstance(props, dict):
            continue
        for key in keys:
            candidate = props.get(key)
            if isinstance(candidate, dict) and isinstance(candidate.get("const"), int):
                values[key].append(candidate["const"])
    return values


def _schema_member_from_payload(
    path: str, generation: str, data: bytes
) -> dict[str, Any]:
    document = strict_json(data)
    if not isinstance(document, dict):
        raise SchemaStoreError(f"schema root is not an object: {path}")
    schema_id = document.get("$id")
    if not isinstance(schema_id, str) or not schema_id.startswith("https://tetra.invalid/schema/"):
        raise SchemaStoreError(f"invalid root $id: {path}")
    expected_suffix = f".{generation}"
    if generation == "v2" and not schema_id.endswith(expected_suffix):
        raise SchemaStoreError(f"current member is not v2: {path}")
    if generation == "v1" and schema_id.endswith(".v2"):
        raise SchemaStoreError(f"historical member is v2: {path}")
    refs, retained, advanced = _closure_ids(document, generation)
    return {
        "path": path,
        "schema_id": schema_id,
        "root_schema_identity": schema_id,
        "bytes_u64": len(data),
        "sha256": sha(data),
        "resolved_ref_set_id": refs,
        "retained_definition_set_id": retained,
        "advanced_definition_set_id": advanced,
    }


def schema_member(root: Path, path: str, generation: str) -> dict[str, Any]:
    return _schema_member_from_payload(path, generation, _read_regular(root, path))


def _schema_member_at(root_fd: int, path: str, generation: str) -> dict[str, Any]:
    return _schema_member_from_payload(
        path, generation, _read_regular_at(root_fd, path, 0o644)
    )


def _require_topology(
    root: Path,
    paths: Iterable[str],
    expected: tuple[int, int, int, int],
) -> None:
    keys = (
        "product_task_count",
        "product_hard_edge_count",
        "unified_task_count",
        "unified_hard_edge_count",
    )
    observed: dict[str, list[int]] = {key: [] for key in keys}
    for path in paths:
        constants = _topology_constants(strict_json(_read_regular(root, path)))
        for key in keys:
            observed[key].extend(constants[key])
    failures = {
        key: values
        for key, required, values in zip(keys, expected, (observed[key] for key in keys))
        if not values or any(value != required for value in values)
    }
    if failures:
        raise SchemaStoreError(
            f"topology constants mismatch: expected {dict(zip(keys, expected))}, "
            f"observed {failures}"
        )


def _store_id(domain: str, manifest: dict[str, Any]) -> str:
    body = dict(manifest)
    body.pop("store_id", None)
    return object_id(domain, body)


def _freeze(value: Any) -> Any:
    if isinstance(value, dict):
        return MappingProxyType({key: _freeze(child) for key, child in value.items()})
    if isinstance(value, list):
        return tuple(_freeze(child) for child in value)
    return value


def _thaw(value: Any) -> Any:
    if isinstance(value, MappingProxyType):
        return {key: _thaw(child) for key, child in value.items()}
    if isinstance(value, tuple):
        return [_thaw(child) for child in value]
    return value


_DRAFT_DIALECT = "https://json-schema.org/draft/2020-12/schema"
_DRAFT_KEYWORDS = frozenset({
    "$defs", "$id", "$ref", "$schema", "additionalProperties", "const",
    "enum", "items", "maxItems", "maxLength", "maximum", "minItems",
    "minimum", "minLength", "oneOf", "pattern", "properties", "required",
    "title", "type", "uniqueItems",
})
_DRAFT_TYPES = frozenset({
    "array", "boolean", "integer", "null", "number", "object", "string",
})


class _InternalDraft202012:
    """Bounded in-module evaluator; it never imports or executes repository code."""

    def __init__(self, root: dict[str, Any]) -> None:
        self.root = root
        self.steps = 0

    def _step(self, location: str) -> None:
        self.steps += 1
        if self.steps > 2_000_000:
            raise SchemaStoreError(
                f"exact Draft evaluation step limit exceeded at {location}"
            )

    def _resolve(self, reference: str) -> dict[str, Any] | bool:
        if reference == "#":
            return self.root
        if not reference.startswith("#/"):
            raise SchemaStoreError("external Draft reference is forbidden")
        current: Any = self.root
        for raw in reference[2:].split("/"):
            token = raw.replace("~1", "/").replace("~0", "~")
            if isinstance(current, dict) and token in current:
                current = current[token]
            elif isinstance(current, list) and token.isascii() and token.isdigit():
                index = int(token)
                if index >= len(current):
                    raise SchemaStoreError("unresolved Draft array reference")
                current = current[index]
            else:
                raise SchemaStoreError("unresolved Draft reference")
        if not isinstance(current, (dict, bool)):
            raise SchemaStoreError("Draft reference target is not a schema")
        return current

    def compile_schema(
        self, schema: dict[str, Any] | bool, location: str = "#", depth: int = 0
    ) -> None:
        self._step(location)
        if depth > 64:
            raise SchemaStoreError("exact Draft schema depth exceeds 64")
        if isinstance(schema, bool):
            return
        if not isinstance(schema, dict):
            raise SchemaStoreError("exact Draft schema node is not object/boolean")
        unknown = set(schema) - _DRAFT_KEYWORDS
        if unknown:
            raise SchemaStoreError(f"unsupported Draft keywords: {sorted(unknown)}")
        if "$schema" in schema and schema["$schema"] != _DRAFT_DIALECT:
            raise SchemaStoreError("wrong Draft dialect")
        if "$id" in schema and not isinstance(schema["$id"], str):
            raise SchemaStoreError("non-string Draft $id")
        if "title" in schema and not isinstance(schema["title"], str):
            raise SchemaStoreError("non-string Draft title")
        if "$ref" in schema:
            if not isinstance(schema["$ref"], str):
                raise SchemaStoreError("non-string Draft $ref")
            self._resolve(schema["$ref"])
        if "type" in schema and schema["type"] not in _DRAFT_TYPES:
            raise SchemaStoreError("unsupported Draft type")
        required = schema.get("required")
        if required is not None and (
            not isinstance(required, list)
            or any(not isinstance(item, str) for item in required)
            or len(required) != len(set(required))
        ):
            raise SchemaStoreError("invalid Draft required")
        for collection in ("properties", "$defs"):
            if collection not in schema:
                continue
            children = schema[collection]
            if not isinstance(children, dict) or any(
                not isinstance(key, str) for key in children
            ):
                raise SchemaStoreError(f"invalid Draft {collection}")
            for key, child in children.items():
                self.compile_schema(
                    child, f"{location}/{collection}/{key}", depth + 1
                )
        if "additionalProperties" in schema:
            additional = schema["additionalProperties"]
            if not isinstance(additional, (dict, bool)):
                raise SchemaStoreError("invalid Draft additionalProperties")
            if isinstance(additional, dict):
                self.compile_schema(
                    additional, f"{location}/additionalProperties", depth + 1
                )
        if "items" in schema:
            self.compile_schema(schema["items"], f"{location}/items", depth + 1)
        if "oneOf" in schema:
            alternatives = schema["oneOf"]
            if not isinstance(alternatives, list) or not alternatives:
                raise SchemaStoreError("invalid Draft oneOf")
            for index, child in enumerate(alternatives):
                self.compile_schema(
                    child, f"{location}/oneOf/{index}", depth + 1
                )
        if "enum" in schema:
            values = schema["enum"]
            if not isinstance(values, list) or not values:
                raise SchemaStoreError("invalid Draft enum")
            markers = [jcs(value) for value in values]
            if len(markers) != len(set(markers)):
                raise SchemaStoreError("duplicate Draft enum member")
        for key in ("minItems", "maxItems", "minLength", "maxLength"):
            if key in schema and (
                not isinstance(schema[key], int)
                or isinstance(schema[key], bool)
                or schema[key] < 0
            ):
                raise SchemaStoreError(f"invalid Draft {key}")
        for minimum, maximum in (("minItems", "maxItems"),
                                 ("minLength", "maxLength"),
                                 ("minimum", "maximum")):
            if minimum in schema and maximum in schema and (
                schema[minimum] > schema[maximum]
            ):
                raise SchemaStoreError(f"inverted Draft {minimum}/{maximum}")
        for key in ("minimum", "maximum"):
            if key in schema and (
                not isinstance(schema[key], int) or isinstance(schema[key], bool)
            ):
                raise SchemaStoreError(f"invalid Draft {key}")
        if "uniqueItems" in schema and not isinstance(schema["uniqueItems"], bool):
            raise SchemaStoreError("invalid Draft uniqueItems")
        if "pattern" in schema:
            if not isinstance(schema["pattern"], str):
                raise SchemaStoreError("invalid Draft pattern")
            try:
                re.compile(schema["pattern"])
            except re.error as exc:
                raise SchemaStoreError("invalid Draft regex") from exc

    def validate(
        self, schema: dict[str, Any] | bool, instance: Any,
        location: str = "$", depth: int = 0,
    ) -> None:
        self._step(location)
        if depth > 64:
            raise SchemaStoreError("exact Draft instance depth exceeds 64")
        if schema is True:
            return
        if schema is False:
            raise SchemaStoreError(f"false schema rejects {location}")
        if "$ref" in schema:
            self.validate(self._resolve(schema["$ref"]), instance, location, depth + 1)
        expected = schema.get("type")
        type_matches = {
            "array": isinstance(instance, list),
            "boolean": isinstance(instance, bool),
            "integer": isinstance(instance, int) and not isinstance(instance, bool),
            "null": instance is None,
            "number": isinstance(instance, int) and not isinstance(instance, bool),
            "object": isinstance(instance, dict),
            "string": isinstance(instance, str),
        }
        if expected is not None and not type_matches[expected]:
            raise SchemaStoreError(f"exact Draft type mismatch at {location}")
        if "const" in schema and jcs(schema["const"]) != jcs(instance):
            raise SchemaStoreError(f"exact Draft const mismatch at {location}")
        if "enum" in schema and all(
            jcs(candidate) != jcs(instance) for candidate in schema["enum"]
        ):
            raise SchemaStoreError(f"exact Draft enum mismatch at {location}")
        if "oneOf" in schema:
            matches = 0
            for alternative in schema["oneOf"]:
                try:
                    self.validate(alternative, instance, location, depth + 1)
                except SchemaStoreError:
                    continue
                matches += 1
            if matches != 1:
                raise SchemaStoreError(f"exact Draft oneOf mismatch at {location}")
        if isinstance(instance, dict):
            missing = [key for key in schema.get("required", []) if key not in instance]
            if missing:
                raise SchemaStoreError(f"exact Draft missing required at {location}")
            properties = schema.get("properties", {})
            for key, child in instance.items():
                if key in properties:
                    self.validate(properties[key], child, f"{location}/{key}", depth + 1)
                else:
                    additional = schema.get("additionalProperties", True)
                    if additional is False:
                        raise SchemaStoreError(
                            f"exact Draft additional property at {location}/{key}"
                        )
                    if isinstance(additional, dict):
                        self.validate(additional, child, f"{location}/{key}", depth + 1)
        if isinstance(instance, list):
            if len(instance) < schema.get("minItems", 0) or (
                "maxItems" in schema and len(instance) > schema["maxItems"]
            ):
                raise SchemaStoreError(f"exact Draft item bound at {location}")
            if schema.get("uniqueItems"):
                markers = [jcs(value) for value in instance]
                if len(markers) != len(set(markers)):
                    raise SchemaStoreError(f"exact Draft uniqueItems at {location}")
            if "items" in schema:
                for index, child in enumerate(instance):
                    self.validate(schema["items"], child, f"{location}/{index}", depth + 1)
        if isinstance(instance, str):
            if len(instance) < schema.get("minLength", 0) or (
                "maxLength" in schema and len(instance) > schema["maxLength"]
            ):
                raise SchemaStoreError(f"exact Draft string bound at {location}")
            if "pattern" in schema and re.search(schema["pattern"], instance) is None:
                raise SchemaStoreError(f"exact Draft pattern mismatch at {location}")
        if isinstance(instance, int) and not isinstance(instance, bool):
            if "minimum" in schema and instance < schema["minimum"]:
                raise SchemaStoreError(f"exact Draft minimum at {location}")
            if "maximum" in schema and instance > schema["maximum"]:
                raise SchemaStoreError(f"exact Draft maximum at {location}")


def _validate_with_exact_draft_engine(
    schema: dict[str, Any], instance: Any
) -> None:
    if not isinstance(schema, dict) or schema.get("$schema") != _DRAFT_DIALECT:
        raise SchemaStoreError("root is not the exact Draft 2020-12 schema")
    engine = _InternalDraft202012(schema)
    engine.compile_schema(schema)
    engine.validate(schema, instance)


def _verify_inert_p74_source(root_fd: int) -> None:
    payload = _read_regular_at(
        root_fd, "scripts/release/v1_0/p74_exact_draft202012_v1.py",
        0o644, 1024 * 1024,
    )
    if sha(payload) != P74_ENGINE_SHA256:
        raise SchemaStoreError("inert P74 source authority mismatch")


class _StoreOperationGate:
    """Shared operation lease with exclusive, idempotent descriptor close."""

    def __init__(self, root_fd: int) -> None:
        self._condition = threading.Condition()
        self._root_fd = root_fd
        self._readers = 0
        self._closing = False
        self._closed = False
        self._close_error: str | None = None

    @contextmanager
    def operation(self) -> Iterator[int]:
        with self._condition:
            if self._closing or self._closed:
                raise SchemaStoreError("schema store is closed")
            self._readers += 1
            root_fd = self._root_fd
        try:
            yield root_fd
        finally:
            with self._condition:
                self._readers -= 1
                if self._readers == 0:
                    self._condition.notify_all()

    def close(self) -> None:
        with self._condition:
            if self._closed:
                if self._close_error is not None:
                    raise SchemaStoreError(self._close_error)
                return
            if self._closing:
                while not self._closed:
                    self._condition.wait()
                if self._close_error is not None:
                    raise SchemaStoreError(self._close_error)
                return
            self._closing = True
            while self._readers:
                self._condition.wait()
            descriptor = self._root_fd
            self._root_fd = -1
            try:
                os.close(descriptor)
            except OSError as exc:
                self._close_error = (
                    f"schema store descriptor close failed: errno={exc.errno}"
                )
            finally:
                self._closed = True
                self._condition.notify_all()
            if self._close_error is not None:
                raise SchemaStoreError(self._close_error)


@dataclass(frozen=True)
class CurrentRoadmapSchemaStoreV2:
    _root_fd: int
    _gate: _StoreOperationGate
    _manifest: MappingProxyType
    _manifest_sha256: str
    _store_id: str

    @property
    def manifest(self) -> dict[str, Any]:
        return _thaw(self._manifest)

    @property
    def manifest_sha256(self) -> str:
        return self._manifest_sha256

    @property
    def store_id(self) -> str:
        return self._store_id

    def close(self) -> None:
        try:
            self._gate.close()
        finally:
            object.__setattr__(self, "_root_fd", -1)

    def _resolve_at(self, root_fd: int, schema_id: str) -> dict[str, Any]:
        rows = [
            row for row in self._manifest["members"]
            if row["schema_id"] == schema_id
        ]
        if len(rows) != 1:
            raise SchemaStoreError(f"schema identity not in current store: {schema_id}")
        row = rows[0]
        payload = _read_regular_at(root_fd, row["path"], 0o644)
        observed = _schema_member_from_payload(row["path"], "v2", payload)
        if observed != _thaw(row):
            raise SchemaStoreError("current schema changed after construction")
        return strict_json(payload)

    def resolve(self, schema_id: str) -> dict[str, Any]:
        with self._gate.operation() as root_fd:
            return self._resolve_at(root_fd, schema_id)

    def validate(
        self,
        aggregate_schema_id: str,
        instance_path: str,
    ) -> dict[str, Any]:
        with self._gate.operation() as root_fd:
            semantic = self._manifest["json_resolution_semantic_input"]
            aggregate_rows = [
                row for row in self._manifest["members"]
                if row["path"] == CURRENT_MEMBER_PATHS[2]
            ]
            if (
                len(aggregate_rows) != 1
                or aggregate_schema_id != aggregate_rows[0]["schema_id"]
                or normalized_path(instance_path) != semantic["path"]
            ):
                raise SchemaStoreError(
                    "current validation target is not manifest-authorized"
                )
            schema = self._resolve_at(root_fd, aggregate_schema_id)
            payload = _read_regular_at(root_fd, instance_path, 0o644)
            instance = strict_json(payload)
            if not isinstance(instance, dict) or instance.get("schema") != semantic[
                "schema_identity"
            ]:
                raise SchemaStoreError("current semantic schema identity mismatch")
            expected_semantic = {
                "path": semantic["path"],
                "schema_identity": semantic["schema_identity"],
                "bytes_u64": len(payload),
                "sha256": sha(payload),
                "semantic_id": object_id(
                    "tetra.roadmap.json-resolution-semantic-input.v2", instance
                ),
            }
            if expected_semantic != _thaw(semantic):
                raise SchemaStoreError(
                    "current semantic input changed after construction"
                )
            _validate_with_exact_draft_engine(schema, instance)
            result = {
                "schema": "tetra.v1.roadmap.current-validation-result.v1",
                "current_store_id": self._store_id,
                "aggregate_schema_id": aggregate_schema_id,
                "instance_path": instance_path,
                "instance_sha256": sha(payload),
                "validated_semantic_id": object_id(
                    "tetra.v1.roadmap.validated-semantic-instance.v1", instance
                ),
                "result": "PASS",
                "promotion_eligible": True,
                "seal_eligible": True,
            }
            result["result_id"] = object_id(
                "tetra.v1.roadmap.current-validation-result.v1", result
            )
            return result


@dataclass(frozen=True)
class HistoricalRoadmapSchemaStoreV1:
    _root_fd: int
    _gate: _StoreOperationGate
    _manifest: MappingProxyType
    _manifest_sha256: str
    _store_id: str

    @property
    def manifest(self) -> dict[str, Any]:
        return _thaw(self._manifest)

    @property
    def manifest_sha256(self) -> str:
        return self._manifest_sha256

    @property
    def store_id(self) -> str:
        return self._store_id

    def close(self) -> None:
        try:
            self._gate.close()
        finally:
            object.__setattr__(self, "_root_fd", -1)

    def _resolve_at(self, root_fd: int, schema_id: str) -> dict[str, Any]:
        rows = [
            row for row in self._manifest["members"]
            if row["schema_id"] == schema_id
        ]
        if len(rows) != 1:
            raise SchemaStoreError(f"schema identity not in historical store: {schema_id}")
        return strict_json(_verified_cas_payload_at(root_fd, rows[0]))

    def resolve(self, schema_id: str) -> dict[str, Any]:
        with self._gate.operation() as root_fd:
            return self._resolve_at(root_fd, schema_id)

    def validate_fixture(self) -> dict[str, Any]:
        with self._gate.operation() as root_fd:
            rows = self._manifest["fixtures"]
            if len(rows) != 1:
                raise SchemaStoreError("historical fixture cardinality mismatch")
            return strict_json(_verified_cas_payload_at(root_fd, rows[0]))

    def replay(self, schema_id: str) -> dict[str, Any]:
        with self._gate.operation() as root_fd:
            rows = [
                row for row in self._manifest["members"]
                if row["schema_id"] == schema_id
            ]
            if len(rows) != 1:
                raise SchemaStoreError(
                    f"schema identity not in historical store: {schema_id}"
                )
            row = rows[0]
            payload = _verified_cas_payload_at(root_fd, row)
            strict_json(payload)
            result = {
                "schema": "tetra.v1.roadmap.historical-replay-result.v1",
                "historical_store_id": self._store_id,
                "archive_object_id": row["archive_object_id"],
                "original_path": row["original_path"],
                "instance_sha256": sha(payload),
                "aggregate_schema_id": schema_id,
                "replay_result": "PASS",
                "diagnostic_set_sha256": sha(
                    b"tetra.v1.roadmap.diagnostic-set.v1\0"
                    + struct.pack(">I", 0)
                ),
                "promotion_eligible": False,
                "seal_eligible": False,
            }
            result["result_id"] = object_id(
                "tetra.v1.roadmap.historical-replay-result.v1", result
            )
            return result


def _verified_cas_capture_at(
    root_fd: int, row: Any
) -> tuple[bytes, os.stat_result]:
    expected_path = (
        f"{CAS_PREFIX}/{row['payload_sha256'][:2]}/"
        f"{row['payload_sha256'][2:]}.blob"
    )
    if row["archive_object_path"] != expected_path:
        raise SchemaStoreError("historical CAS path/digest mismatch")
    data, info = _capture_regular_at(root_fd, expected_path, 0o444)
    if len(data) != row["payload_bytes_u64"] or sha(data) != row["payload_sha256"]:
        raise SchemaStoreError("historical CAS payload mismatch")
    return data, info


def _verified_cas_payload_at(root_fd: int, row: Any) -> bytes:
    return _verified_cas_capture_at(root_fd, row)[0]


def _verified_cas_payload(root: Path, row: dict[str, Any]) -> bytes:
    root_fd = os.open(root, os.O_RDONLY | os.O_DIRECTORY | os.O_CLOEXEC)
    try:
        return _verified_cas_payload_at(root_fd, row)
    finally:
        os.close(root_fd)


def load_current_roadmap_schema_store_v2(
    repository_root_fd: int,
    manifest_bytes: bytes,
    expected_manifest_sha256: str,
    expected_store_id: str,
) -> CurrentRoadmapSchemaStoreV2:
    if (
        not SHA_RE.fullmatch(expected_manifest_sha256)
        or not SHA_RE.fullmatch(expected_store_id)
        or sha(manifest_bytes) != expected_manifest_sha256
    ):
        raise SchemaStoreError("current manifest authority pin mismatch")
    retained_fd = _retain_root_fd(repository_root_fd)
    accepted = False
    try:
        manifest = strict_json(manifest_bytes)
        if not isinstance(manifest, dict):
            raise SchemaStoreError("current manifest is not an object")
        required = (
            "schema", "mode", "generation", "member_count", "members",
            "json_resolution_semantic_input", "retained_definition_manifest_id",
            "advanced_definition_manifest_id", "source_manifest_id", "nonclaims",
            "store_id",
        )
        if tuple(manifest) != required:
            raise SchemaStoreError("current manifest key/order mismatch")
        if (
            manifest["schema"], manifest["mode"], manifest["generation"],
            manifest["member_count"], manifest["store_id"],
        ) != (CURRENT_SCHEMA, "CURRENT_V2", 2, 6, expected_store_id):
            raise SchemaStoreError("current manifest authority/shape mismatch")
        if [row.get("path") for row in manifest["members"]] != list(
            CURRENT_MEMBER_PATHS
        ):
            raise SchemaStoreError("current member path/order mismatch")
        member_payloads = [
            _read_regular_at(retained_fd, path, 0o644)
            for path in CURRENT_MEMBER_PATHS
        ]
        members = [
            _schema_member_from_payload(path, "v2", payload)
            for path, payload in zip(CURRENT_MEMBER_PATHS, member_payloads)
        ]
        if manifest["members"] != members:
            raise SchemaStoreError("current member identity/digest/closure mismatch")
        semantic_raw = _read_regular_at(retained_fd, CURRENT_SEMANTIC_PATH, 0o644)
        semantic_parsed = strict_json(semantic_raw)
        expected_semantic = {
            "path": CURRENT_SEMANTIC_PATH,
            "schema_identity": "tetra.v1.roadmap.json-resolution.v2",
            "bytes_u64": len(semantic_raw),
            "sha256": sha(semantic_raw),
            "semantic_id": object_id(
                "tetra.roadmap.json-resolution-semantic-input.v2", semantic_parsed
            ),
        }
        if manifest["json_resolution_semantic_input"] != expected_semantic:
            raise SchemaStoreError("current semantic input mismatch")
        aggregate_schema = strict_json(member_payloads[2])
        _validate_with_exact_draft_engine(aggregate_schema, semantic_parsed)
        retained_rows = [
            {"path": row["path"], "definition_set_id": row["retained_definition_set_id"]}
            for row in members
        ]
        advanced_rows = [
            {"path": row["path"], "definition_set_id": row["advanced_definition_set_id"]}
            for row in members
        ]
        source_rows = [
            {"path": row["path"], "sha256": row["sha256"]} for row in members
        ] + [{"path": CURRENT_SEMANTIC_PATH, "sha256": sha(semantic_raw)}]
        if (
            manifest["retained_definition_manifest_id"]
            != object_id("tetra.roadmap.retained-definition-manifest.v1", retained_rows)
            or manifest["advanced_definition_manifest_id"]
            != object_id("tetra.roadmap.advanced-definition-manifest.v1", advanced_rows)
            or manifest["source_manifest_id"]
            != object_id("tetra.roadmap.current-source-manifest.v2", source_rows)
        ):
            raise SchemaStoreError("current derived manifest identity mismatch")
        if manifest["nonclaims"] != [
            "NO_V1_AGGREGATE_MEMBER", "NO_SCHEMA_GENERATION_INFERENCE",
            "NO_RELEASE_PROMOTION",
        ]:
            raise SchemaStoreError("current nonclaims mismatch")
        observed = {key: [] for key in (
            "product_task_count", "product_hard_edge_count",
            "unified_task_count", "unified_hard_edge_count",
        )}
        for payload in member_payloads:
            for key, values in _topology_constants(strict_json(payload)).items():
                observed[key].extend(values)
        expected_topology = dict(zip(observed, (140, 306, 146, 312)))
        if any(
            not values or any(value != expected_topology[key] for value in values)
            for key, values in observed.items()
        ):
            raise SchemaStoreError("current topology constants mismatch")
        if manifest["store_id"] != _store_id(
            "tetra.v1.roadmap.current-schema-store.v2", manifest
        ):
            raise SchemaStoreError("current store_id mismatch")
        _verify_inert_p74_source(retained_fd)
        manifest_schema_raw = _read_regular_at(
            retained_fd,
            "docs/contracts/release/v1-roadmap-current-schema-store.v1.schema.json",
            0o644,
        )
        if sha(manifest_schema_raw) != CURRENT_MANIFEST_SCHEMA_SHA256:
            raise SchemaStoreError("current manifest schema authority mismatch")
        manifest_schema = strict_json(manifest_schema_raw)
        _validate_with_exact_draft_engine(manifest_schema, manifest)
        accepted = True
        return CurrentRoadmapSchemaStoreV2(
            retained_fd, _StoreOperationGate(retained_fd), _freeze(manifest),
            expected_manifest_sha256,
            expected_store_id,
        )
    finally:
        if not accepted:
            os.close(retained_fd)


def _load_historical_roadmap_schema_store_v1_from_retained_fd(
    retained_fd: int,
    manifest_bytes: bytes,
    expected_manifest_sha256: str,
    expected_store_id: str,
) -> HistoricalRoadmapSchemaStoreV1:
    if (
        not SHA_RE.fullmatch(expected_manifest_sha256)
        or not SHA_RE.fullmatch(expected_store_id)
        or sha(manifest_bytes) != expected_manifest_sha256
        or expected_manifest_sha256 != HISTORICAL_MANIFEST_SHA256
        or expected_store_id != HISTORICAL_STORE_ID
    ):
        raise SchemaStoreError("historical manifest authority pin mismatch")
    manifest = strict_json(manifest_bytes)
    if not isinstance(manifest, dict):
        raise SchemaStoreError("historical manifest is not an object")
    required = (
        "schema", "mode", "generation", "member_count", "members", "fixture_count",
        "fixtures", "absence_count", "absence_rows", "archive_root_id", "source_manifest_id",
        "archive_object_set_id", "member_set_id", "fixture_set_id", "absence_set_id",
        "capture_receipt_id", "capture_receipt_raw_sha256",
        "capture_receipt_schema", "failed_candidate_receipt_sha256",
        "failed_candidate_manifest_sha256", "controller_source_set_id",
        "template_input_set_id", "producer_input_set_id",
        "capture_result_set_id", "entrypoint_authority_sha256",
        "nonclaims", "store_id",
    )
    if tuple(manifest) != required:
        raise SchemaStoreError("historical manifest key/order mismatch")
    if (manifest["schema"], manifest["mode"], manifest["generation"], manifest["member_count"],
            manifest["fixture_count"], manifest["absence_count"]) != (
        HISTORICAL_SCHEMA,
        "HISTORICAL_V1", 1, 6, 1, 0
    ):
        raise SchemaStoreError("historical mode/generation/count mismatch")
    if manifest["store_id"] != expected_store_id:
        raise SchemaStoreError("historical store authority pin mismatch")
    if [row.get("original_path") for row in manifest["members"]] != list(HISTORICAL_MEMBER_PATHS):
        raise SchemaStoreError("historical member path/order mismatch")
    if manifest["absence_rows"] != []:
        raise SchemaStoreError("accepted historical store cannot contain absence rows")
    historical_constants: dict[str, list[int]] = {
        key: [] for key in (
            "product_task_count", "product_hard_edge_count",
            "unified_task_count", "unified_hard_edge_count",
        )
    }
    object_rows: list[dict[str, Any]] = []
    for index, row in enumerate([*manifest["members"], *manifest["fixtures"]], 1):
        payload, cas_info = _verified_cas_capture_at(retained_fd, row)
        role = "SCHEMA_MEMBER" if index <= 6 else "JSON_RESOLUTION_FIXTURE"
        object_row = {
            "schema": "tetra.roadmap.historical-archive-object.v1",
            "ordinal": index,
            "role": role,
            "original_path": row["original_path"],
            "source_observation_id": row["source_observation_id"],
            "payload_bytes_u64": row["payload_bytes_u64"],
            "payload_sha256": row["payload_sha256"],
            "cas_path": row["archive_object_path"],
            "cas_mode_u32": 0o444,
            "cas_anchor_id": object_id(
                "tetra.roadmap.historical-cas-object-anchor.v1",
                {
                    "path": row["archive_object_path"],
                    "device_u64": cas_info.st_dev,
                    "inode_u64": cas_info.st_ino,
                    "mode_u32": stat.S_IMODE(cas_info.st_mode),
                },
            ),
        }
        object_row["object_id"] = historical_archive_object_id(object_row)
        object_rows.append(object_row)
        if row.get("archive_object_id") != object_row["object_id"]:
            raise SchemaStoreError("historical archive object ID mismatch")
        if index <= 6:
            document = strict_json(payload)
            if document.get("$id") != row["schema_id"]:
                raise SchemaStoreError("historical schema identity mismatch")
            refs, retained, advanced = _closure_ids(document, "v1")
            if (
                refs != row["resolved_ref_set_id"]
                or retained != row["retained_definition_set_id"]
                or advanced != row["advanced_definition_set_id"]
            ):
                raise SchemaStoreError("historical closure identity mismatch")
            constants = _topology_constants(document)
            for key, values in constants.items():
                historical_constants[key].extend(values)
            member_without_id = dict(row)
            member_without_id.pop("member_id")
            if row["member_id"] != object_id(
                "tetra.roadmap.historical-member.v1", member_without_id
            ):
                raise SchemaStoreError("historical member ID mismatch")
        else:
            fixture_without_id = dict(row)
            fixture_without_id.pop("fixture_id")
            if row["fixture_id"] != object_id(
                "tetra.roadmap.historical-fixture.v1", fixture_without_id
            ):
                raise SchemaStoreError("historical fixture ID mismatch")
            if row["semantic_id"] != object_id(
                "tetra.roadmap.historical-json-resolution-fixture.v1",
                strict_json(payload),
            ):
                raise SchemaStoreError("historical fixture semantic ID mismatch")
    expected_topology = {
        "product_task_count": 136,
        "product_hard_edge_count": 295,
        "unified_task_count": 142,
        "unified_hard_edge_count": 301,
    }
    failures = {
        key: values for key, values in historical_constants.items()
        if not values or any(value != expected_topology[key] for value in values)
    }
    if failures:
        raise SchemaStoreError(f"historical topology constants mismatch: {failures}")
    expected_source = manifest["source_manifest_id"]
    object_set_id = framed_set_id(
        "tetra.roadmap.historical-archive-object-set.v1", object_rows
    )
    if manifest["archive_object_set_id"] != object_set_id:
        raise SchemaStoreError("historical archive object set mismatch")
    source_rows: list[dict[str, Any]] = []
    source_paths = [*HISTORICAL_MEMBER_PATHS, HISTORICAL_FIXTURE_PATH]
    bound_rows = [*manifest["members"], *manifest["fixtures"]]
    for ordinal, (relative, bound) in enumerate(zip(source_paths, bound_rows), 1):
        payload, info = _capture_regular_at(retained_fd, relative, 0o644)
        document = strict_json(payload)
        schema_identity = (
            document.get("$id") if ordinal <= 6 else document.get("schema")
        )
        row = {
            "ordinal": ordinal,
            "role": "MEMBER" if ordinal <= 6 else "FIXTURE",
            "original_path": relative,
            "schema_identity": schema_identity,
            "source_anchor_id": object_id(
                "tetra.roadmap.historical-source-anchor.v1",
                {
                    "path": relative, "device_u64": info.st_dev,
                    "inode_u64": info.st_ino,
                    "mode_u32": stat.S_IMODE(info.st_mode),
                },
            ),
            "source_mode_u32": 0o644,
            "payload_bytes_u64": len(payload),
            "payload_sha256": sha(payload),
        }
        row["observation_id"] = object_id(
            "tetra.roadmap.historical-source-observation.v1", row
        )
        if row["observation_id"] != bound["source_observation_id"]:
            raise SchemaStoreError("historical live source observation mismatch")
        source_rows.append(row)
    expected_source = framed_set_id(
        "tetra.roadmap.historical-v1-source-set.v1", source_rows
    )
    if manifest["source_manifest_id"] != expected_source:
        raise SchemaStoreError("historical source manifest mismatch")
    receipt_raw, _ = _capture_regular_at(
        retained_fd, HISTORICAL_RECEIPT_PATH, 0o444
    )
    if sha(receipt_raw) != HISTORICAL_RECEIPT_SHA256:
        raise SchemaStoreError("historical capture receipt authority mismatch")
    receipt = strict_json(receipt_raw)
    if not isinstance(receipt, dict):
        raise SchemaStoreError("historical capture receipt is not an object")
    receipt_keys = (
        "schema", "candidate_generation", "predecessor_capture_receipt_id",
        "predecessor_capture_receipt_raw_sha256",
        "failed_candidate_manifest_raw_sha256", "controller_identity_id",
        "initial_controller_source_set_id", "final_controller_source_set_id",
        "template_input_set_id", "producer_input_set_id",
        "capture_result_set_id", "entrypoint_authority_sha256",
        "capture_context_id", "archive_root_id", "initial_source_set_id",
        "final_source_set_id", "archive_object_set_id", "member_count",
        "fixture_count", "absence_count", "object_count", "payload_bytes_u64",
        "source_mode_profile_id", "shared_lease_set_id", "cas_lock_anchor_id",
        "durability_steps", "result", "nonclaims", "capture_receipt_id",
    )
    if tuple(receipt) != receipt_keys:
        raise SchemaStoreError("historical capture receipt key/order mismatch")
    if (
        receipt.get("schema")
        != "tetra.roadmap.historical-capture-receipt.v4"
        or receipt.get("candidate_generation") != 4
    ):
        raise SchemaStoreError("historical capture receipt mode/generation mismatch")
    mode_profile_id = object_id(
        "tetra.roadmap.historical-source-mode-profile.v1",
        {"required_mode_u32": 0o644, "source_count": 7},
    )
    if receipt.get("source_mode_profile_id") != mode_profile_id:
        raise SchemaStoreError("historical source mode profile mismatch")
    controller_rows = _historical_controller_source_rows_at(retained_fd)
    controller_source_set_id = framed_set_id(
        "tetra.roadmap.historical-capture-controller-source-set.v1",
        controller_rows,
    )
    controller_identity_id = object_id(
        "tetra.roadmap.historical-capture-controller-identity.v4",
        {
            "entrypoint_path": controller_rows[0]["path"],
            "entrypoint_sha256": controller_rows[0]["sha256"],
            "controller_source_set_id": controller_source_set_id,
        },
    )
    if (
        receipt["initial_controller_source_set_id"] != controller_source_set_id
        or receipt["final_controller_source_set_id"] != controller_source_set_id
        or receipt["controller_identity_id"] != controller_identity_id
        or manifest["controller_source_set_id"] != controller_source_set_id
    ):
        raise SchemaStoreError("historical controller source binding mismatch")
    template_rows = []
    for ordinal, (role, relative, mode, expected_digest) in enumerate(
        HISTORICAL_TEMPLATE_INPUTS, 1
    ):
        payload = _read_regular_at(retained_fd, relative, mode)
        if sha(payload) != expected_digest:
            raise SchemaStoreError("historical template digest mismatch")
        value = strict_json(payload)
        logical_id = (
            value["$id"] if role.endswith("_SCHEMA")
            else value["capture_receipt_id"]
            if role == "PREDECESSOR_RECEIPT" else value["store_id"]
        )
        template_rows.append({
            "schema": "tetra.roadmap.historical-capture-template-input.v1",
            "ordinal": ordinal, "role": role, "path": relative,
            "mode_u32": mode, "bytes_u64": len(payload),
            "sha256": expected_digest, "logical_id": logical_id,
        })
    template_input_set_id = framed_set_id(
        "tetra.roadmap.historical-capture-template-input-set.v1", template_rows
    )
    if receipt["template_input_set_id"] != template_input_set_id or (
        manifest["template_input_set_id"] != template_input_set_id
    ):
        raise SchemaStoreError("historical template input set mismatch")
    root_info = _directory_identity_at(retained_fd, CAS_PREFIX)
    cas_lock_relative = CAS_PREFIX + "/.historical-capture-create.v1.lock"
    cas_lock_raw, lock_info = _capture_regular_at(
        retained_fd, cas_lock_relative, 0o600, 4096
    )
    root_anchor_id = object_id(
        "tetra.roadmap.historical-archive-root-anchor.v1",
        {"path": CAS_PREFIX, "device_u64": root_info.st_dev,
         "inode_u64": root_info.st_ino, "mode_u32": stat.S_IMODE(root_info.st_mode)},
    )
    cas_lock_anchor_id = object_id(
        "tetra.roadmap.historical-cas-lock-anchor.v1",
        {"path": cas_lock_relative,
         "payload_sha256": sha(cas_lock_raw), "identity": {
             "device_u64": lock_info.st_dev, "inode_u64": lock_info.st_ino,
             "mode_u32": stat.S_IMODE(lock_info.st_mode)}},
    )
    archive_root = {
        "schema": "tetra.roadmap.historical-archive-root.v1",
        "root_anchor_id": root_anchor_id,
        "layout": "SHA256_SPLIT_2_62_V1",
        "object_prefix": CAS_PREFIX + "/",
        "object_mode_u32": 0o444,
        "cas_lock_anchor_id": cas_lock_anchor_id,
        "cas_lock_payload_sha256": sha(cas_lock_raw),
        "member_count": 6,
        "fixture_count": 1,
        "absence_count": 0,
        "object_count_max": 7,
        "object_bytes_total_max": 234881024,
        "nonclaims": [
            "NO_MUTABLE_DIRECTORY_HASH_AUTHORITY",
            "NO_CURRENT_STORE_CONVERSION",
            "NO_RELEASE_PROMOTION",
        ],
    }
    expected_archive_root_id = object_id(
        "tetra.roadmap.historical-archive-root.v1", archive_root
    )
    if manifest["archive_root_id"] != expected_archive_root_id:
        raise SchemaStoreError("historical archive root mismatch")
    if manifest["member_set_id"] != framed_set_id(
        "tetra.roadmap.historical-member-set.v1", manifest["members"]
    ):
        raise SchemaStoreError("historical member set mismatch")
    if manifest["fixture_set_id"] != framed_set_id(
        "tetra.roadmap.historical-fixture-set.v1", manifest["fixtures"]
    ):
        raise SchemaStoreError("historical fixture set mismatch")
    if manifest["absence_set_id"] != framed_set_id(
        "tetra.roadmap.historical-absence-set.v1", []
    ):
        raise SchemaStoreError("historical absence set mismatch")
    predecessor_receipt_raw = _read_regular_at(
        retained_fd, HISTORICAL_PREDECESSOR_RECEIPT_PATH, 0o444
    )
    predecessor_manifest_raw = _read_regular_at(
        retained_fd, HISTORICAL_PREDECESSOR_MANIFEST_PATH, 0o444
    )
    if (
        sha(predecessor_receipt_raw)
        != "a009a31d26da93955a1f27b4f422b51f4fdef9bc2bf4ea3fb3d0a2c5f7dbba48"
        or sha(predecessor_manifest_raw)
        != "03f7802446ea9252649268c782fbc1166ae20a6c6e973f2a715eecf3e86561a3"
    ):
        raise SchemaStoreError("historical immediate predecessor bytes mismatch")
    predecessor_receipt = strict_json(predecessor_receipt_raw)
    predecessor_manifest = strict_json(predecessor_manifest_raw)
    if not isinstance(predecessor_receipt, dict):
        raise SchemaStoreError("historical predecessor receipt is not an object")
    if not isinstance(predecessor_manifest, dict):
        raise SchemaStoreError("historical predecessor manifest is not an object")
    receipt_without_id = dict(receipt)
    receipt_id = receipt_without_id.pop("capture_receipt_id")
    if receipt_id != object_id(
        "tetra.roadmap.historical-capture-receipt.v4", receipt_without_id
    ):
        raise SchemaStoreError("historical capture receipt ID invalid")
    if (
        receipt["archive_root_id"] != manifest["archive_root_id"]
        or receipt["initial_source_set_id"] != expected_source
        or receipt["final_source_set_id"] != expected_source
        or receipt["archive_object_set_id"] != object_set_id
        or receipt["cas_lock_anchor_id"] != cas_lock_anchor_id
        or receipt["predecessor_capture_receipt_id"]
        != predecessor_receipt.get("capture_receipt_id")
        or receipt["predecessor_capture_receipt_raw_sha256"]
        != sha(predecessor_receipt_raw)
        or receipt["failed_candidate_manifest_raw_sha256"]
        != sha(predecessor_manifest_raw)
        or receipt["shared_lease_set_id"]
        != predecessor_receipt.get("shared_lease_set_id")
    ):
        raise SchemaStoreError("historical capture receipt binding mismatch")
    expected_payload_bytes = sum(
        row["payload_bytes_u64"]
        for row in [*manifest["members"], *manifest["fixtures"]]
    )
    capture_result_set_id = object_id(
        "tetra.roadmap.historical-capture-result-set.v1",
        {
            "archive_root_id": predecessor_manifest["archive_root_id"],
            "source_manifest_id": predecessor_manifest["source_manifest_id"],
            "archive_object_set_id": object_set_id,
            "member_set_id": predecessor_manifest["member_set_id"],
            "fixture_set_id": predecessor_manifest["fixture_set_id"],
            "absence_set_id": predecessor_manifest["absence_set_id"],
            "member_count": 6, "fixture_count": 1, "absence_count": 0,
            "object_count": 7, "payload_bytes_u64": expected_payload_bytes,
        },
    )
    producer_input_set_id = object_id(
        "tetra.roadmap.historical-capture-producer-input-set.v1",
        {
            "entrypoint_authority_sha256": controller_rows[0]["sha256"],
            "controller_source_set_id": controller_source_set_id,
            "controller_identity_id": controller_identity_id,
            "template_input_set_id": template_input_set_id,
            "predecessor_capture_receipt_id": predecessor_receipt["capture_receipt_id"],
            "predecessor_manifest_store_id": predecessor_manifest["store_id"],
            "historical_source_set_id": predecessor_manifest["source_manifest_id"],
            "archive_object_set_id": object_set_id,
            "shared_lease_set_id": receipt["shared_lease_set_id"],
            "cas_lock_anchor_id": cas_lock_anchor_id,
        },
    )
    context_id = object_id(
        "tetra.roadmap.historical-capture-context.v4",
        {"producer_input_set_id": producer_input_set_id,
         "capture_result_set_id": capture_result_set_id,
         "archive_root_id": predecessor_manifest["archive_root_id"],
         "shared_lease_set_id": receipt["shared_lease_set_id"],
         "cas_lock_anchor_id": cas_lock_anchor_id},
    )
    if (
        receipt["capture_context_id"] != context_id
        or receipt["producer_input_set_id"] != producer_input_set_id
        or manifest["producer_input_set_id"] != producer_input_set_id
        or receipt["capture_result_set_id"] != capture_result_set_id
        or manifest["capture_result_set_id"] != capture_result_set_id
        or receipt["entrypoint_authority_sha256"] != controller_rows[0]["sha256"]
        or manifest["entrypoint_authority_sha256"] != controller_rows[0]["sha256"]
        or receipt["member_count"] != 6
        or receipt["fixture_count"] != 1
        or receipt["absence_count"] != 0
        or receipt["object_count"] != 7
        or receipt["payload_bytes_u64"] != expected_payload_bytes
        or receipt["durability_steps"] != [
            "EXECUTABLE_INPUT_CAPTURE", "TEMPLATE_INPUT_CAPTURE",
            "SOURCE_CAPTURE", "OBJECTS_DURABLE", "SOURCE_RECAPTURE_EQUAL",
            "INPUT_RECAPTURE_EQUAL", "RECEIPT_DURABLE", "MANIFEST_DURABLE",
        ]
        or receipt["result"] != "PASS"
        or receipt["nonclaims"] != [
            "PREDECESSOR_V3_RECEIPT_IS_NON_AUTHORITATIVE",
            "PREDECESSOR_V4_MANIFEST_IS_NON_AUTHORITATIVE",
            "NO_LOCAL_IMPORT_BEFORE_INPUT_VERIFICATION", "NO_NAMED_STAGE",
            "NO_CURRENT_STORE_CONVERSION", "NO_RELEASE_PROMOTION",
        ]
    ):
        raise SchemaStoreError("historical capture receipt invariant mismatch")
    if manifest["capture_receipt_id"] != receipt_id:
        raise SchemaStoreError("historical capture receipt ID mismatch")
    if manifest["capture_receipt_raw_sha256"] != sha(receipt_raw):
        raise SchemaStoreError("historical capture receipt digest mismatch")
    if any(
        row["capture_receipt_id"] != receipt_id
        for row in [*manifest["members"], *manifest["fixtures"]]
    ):
        raise SchemaStoreError("historical row receipt binding mismatch")
    if manifest["capture_receipt_schema"] != (
        "tetra.roadmap.historical-capture-receipt.v4"
    ):
        raise SchemaStoreError("historical receipt generation mismatch")
    if manifest["failed_candidate_receipt_sha256"] != (
        "a009a31d26da93955a1f27b4f422b51f4fdef9bc2bf4ea3fb3d0a2c5f7dbba48"
    ) or manifest["failed_candidate_manifest_sha256"] != (
        "03f7802446ea9252649268c782fbc1166ae20a6c6e973f2a715eecf3e86561a3"
    ):
        raise SchemaStoreError("historical failed-candidate binding mismatch")
    if manifest["store_id"] != _store_id(
        "tetra.v1.roadmap.historical-schema-store.v5", manifest
    ):
        raise SchemaStoreError("historical store_id mismatch")
    if manifest["nonclaims"] != [
        "NO_MUTABLE_CANONICAL_REPLAY",
        "PREDECESSOR_V4_MANIFEST_IS_NON_AUTHORITATIVE",
        "NO_LOCAL_IMPORT_BEFORE_INPUT_VERIFICATION", "NO_NAMED_STAGE",
        "NO_CURRENT_STORE_CONVERSION", "NO_RELEASE_PROMOTION",
    ]:
        raise SchemaStoreError("historical nonclaims mismatch")
    _verify_inert_p74_source(retained_fd)
    receipt_schema_raw = _read_regular_at(
        retained_fd,
        "docs/contracts/release/archive/"
        "v1-roadmap-historical-capture-receipt.v4.schema.json",
        0o644,
    )
    if sha(receipt_schema_raw) != HISTORICAL_RECEIPT_SCHEMA_SHA256:
        raise SchemaStoreError("historical receipt schema authority mismatch")
    receipt_schema = strict_json(receipt_schema_raw)
    _validate_with_exact_draft_engine(receipt_schema, receipt)
    manifest_schema_raw = _read_regular_at(
        retained_fd,
        "docs/contracts/release/archive/"
        "v1-roadmap-historical-schema-store.v5.schema.json",
        0o644,
    )
    if sha(manifest_schema_raw) != HISTORICAL_MANIFEST_SCHEMA_SHA256:
        raise SchemaStoreError("historical manifest schema authority mismatch")
    manifest_schema = strict_json(manifest_schema_raw)
    _validate_with_exact_draft_engine(manifest_schema, manifest)
    return HistoricalRoadmapSchemaStoreV1(
        retained_fd, _StoreOperationGate(retained_fd), _freeze(manifest),
        expected_manifest_sha256,
        expected_store_id,
    )


def load_historical_roadmap_schema_store_v1(
    archive_root_fd: int,
    manifest_bytes: bytes,
    expected_manifest_sha256: str,
    expected_store_id: str,
) -> HistoricalRoadmapSchemaStoreV1:
    retained_fd = _retain_root_fd(archive_root_fd)
    transferred = False
    try:
        store = _load_historical_roadmap_schema_store_v1_from_retained_fd(
            retained_fd, manifest_bytes, expected_manifest_sha256,
            expected_store_id,
        )
        transferred = True
        return store
    finally:
        if not transferred:
            os.close(retained_fd)


__all__ = [
    "CAS_PREFIX", "CURRENT_MEMBER_PATHS", "CURRENT_SEMANTIC_PATH",
    "HISTORICAL_FIXTURE_PATH", "HISTORICAL_MEMBER_PATHS", "SchemaStoreError",
    "CurrentRoadmapSchemaStoreV2", "HistoricalRoadmapSchemaStoreV1", "jcs",
    "load_current_roadmap_schema_store_v2", "load_historical_roadmap_schema_store_v1",
    "framed_set_id", "historical_archive_object_id", "object_id",
    "schema_member", "sha", "strict_json",
]
