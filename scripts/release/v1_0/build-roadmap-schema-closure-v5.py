#!/usr/bin/env python3
"""P432 fully input-bound HistoricalV1 capture successor.

The bootstrap is intentionally stdlib-only.  It verifies every local executable
and template byte through a retained repository descriptor before executing the
already verified schema-store helper from memory.  The externally supplied
entrypoint digest is the A8 authority boundary; this file cannot self-authorize.
"""

from __future__ import annotations

import sys as _bootstrap_sys

if __name__ == "__main__":
    _bootstrap_flags = _bootstrap_sys.flags
    if not (
        _bootstrap_flags.isolated and _bootstrap_flags.safe_path
        and _bootstrap_flags.dont_write_bytecode and _bootstrap_flags.no_site
    ):
        raise SystemExit(
            "authoritative producer requires isolated runtime: python3 -I -S -B"
        )

import argparse
from contextlib import contextmanager
import ctypes
from dataclasses import dataclass
import errno
import fcntl
import hashlib
import json
import os
from pathlib import Path, PurePosixPath
import stat
from types import ModuleType
from typing import Any, Iterator


ENTRYPOINT_PATH = "scripts/release/v1_0/build-roadmap-schema-closure-v5.py"
HELPER_PATH = "scripts/release/v1_0/roadmap_schema_stores_v2.py"
RECEIPT_PATH = (
    "docs/contracts/release/archive/"
    "v1-roadmap-historical-capture-receipt.v4.json"
)
RECEIPT_SCHEMA_PATH = (
    "docs/contracts/release/archive/"
    "v1-roadmap-historical-capture-receipt.v4.schema.json"
)
MANIFEST_PATH = (
    "docs/contracts/release/archive/"
    "v1-roadmap-historical-schema-store.v5.json"
)
MANIFEST_SCHEMA_PATH = (
    "docs/contracts/release/archive/"
    "v1-roadmap-historical-schema-store.v5.schema.json"
)
PREDECESSOR_RECEIPT_SCHEMA_PATH = (
    "docs/contracts/release/archive/"
    "v1-roadmap-historical-capture-receipt.v3.schema.json"
)
PREDECESSOR_RECEIPT_PATH = (
    "docs/contracts/release/archive/"
    "v1-roadmap-historical-capture-receipt.v3.json"
)
PREDECESSOR_MANIFEST_SCHEMA_PATH = (
    "docs/contracts/release/archive/"
    "v1-roadmap-historical-schema-store.v4.schema.json"
)
PREDECESSOR_MANIFEST_PATH = (
    "docs/contracts/release/archive/"
    "v1-roadmap-historical-schema-store.v4.json"
)
PUBLICATION_LOCK_PATH = (
    ".workflow/tetra-v1-roadmap-ultra-rearchitecture/"
    ".authority-publication.v1.lock"
)
PUBLICATION_LOCK_BYTES = b"tetra.authority-publication-lock.v1\n"
CAS_PREFIX = "docs/contracts/release/archive/roadmap-schema-v1/objects/sha256"
CAS_LOCK_PATH = f"{CAS_PREFIX}/.historical-capture-create.v1.lock"
CAS_LOCK_BYTES = b"tetra.roadmap.historical-capture-create-lock.v1\n"
SOURCE_MODE = 0o644
OBJECT_MODE = 0o444
MAX_INPUT_BYTES = 32 * 1024 * 1024
MAX_CONTROLLER_BYTES = 8 * 1024 * 1024
ARCHIVE_BYTE_LIMIT = 234881024
AT_EMPTY_PATH = 0x1000

EXPECTED_PREDECESSOR_RECEIPT_SHA = (
    "a009a31d26da93955a1f27b4f422b51f4fdef9bc2bf4ea3fb3d0a2c5f7dbba48"
)
EXPECTED_PREDECESSOR_MANIFEST_SHA = (
    "03f7802446ea9252649268c782fbc1166ae20a6c6e973f2a715eecf3e86561a3"
)
EXPECTED_PREDECESSOR_RECEIPT_ID = (
    "07f89f92feb3abe4817d3ad12e2813369a942040f8cdb71f2fabfa2a4a415c4d"
)
EXPECTED_PREDECESSOR_STORE_ID = (
    "940029d7cb58eb48b6a45c11746e3fd1da7a09106ef2144c02e43a0827a2ff6b"
)

# The first digest is intentionally external.  The helper digest is replaced
# only by a new versioned successor if P433 changes its final accepted bytes.
EXECUTABLE_INPUTS = (
    ("ENTRYPOINT", ENTRYPOINT_PATH, SOURCE_MODE, "EXTERNAL_A8_AUTHORITY"),
    (
        "SCHEMA_STORE_HELPER",
        HELPER_PATH,
        SOURCE_MODE,
        "f8aca13db8a4e3c4268f38f9d6c4fbd61d8819d970e89c2c4ac3e279ea4d8eb7",
    ),
)
TEMPLATE_INPUTS = (
    (
        "PREDECESSOR_RECEIPT_SCHEMA", PREDECESSOR_RECEIPT_SCHEMA_PATH,
        SOURCE_MODE,
        "12b3cccbffae2f016f0371817880ec4da0d8208027be54f23d373888aa31aaa8",
    ),
    (
        "PREDECESSOR_RECEIPT", PREDECESSOR_RECEIPT_PATH, OBJECT_MODE,
        EXPECTED_PREDECESSOR_RECEIPT_SHA,
    ),
    (
        "PREDECESSOR_MANIFEST_SCHEMA", PREDECESSOR_MANIFEST_SCHEMA_PATH,
        SOURCE_MODE,
        "39f8d06f230a7c3c9a53d1288a089c34535ee2828d988a5fbc555b782b2949a1",
    ),
    (
        "PREDECESSOR_MANIFEST", PREDECESSOR_MANIFEST_PATH, OBJECT_MODE,
        EXPECTED_PREDECESSOR_MANIFEST_SHA,
    ),
)

RECEIPT_KEYS = (
    "schema", "candidate_generation", "predecessor_capture_receipt_id",
    "predecessor_capture_receipt_raw_sha256",
    "failed_candidate_manifest_raw_sha256", "controller_identity_id",
    "initial_controller_source_set_id", "final_controller_source_set_id",
    "template_input_set_id", "producer_input_set_id", "capture_result_set_id",
    "entrypoint_authority_sha256", "capture_context_id", "archive_root_id",
    "initial_source_set_id", "final_source_set_id", "archive_object_set_id",
    "member_count", "fixture_count", "absence_count", "object_count",
    "payload_bytes_u64", "source_mode_profile_id", "shared_lease_set_id",
    "cas_lock_anchor_id", "durability_steps", "result", "nonclaims",
    "capture_receipt_id",
)
MANIFEST_KEYS = (
    "schema", "mode", "generation", "member_count", "members",
    "fixture_count", "fixtures", "absence_count", "absence_rows",
    "archive_root_id", "source_manifest_id", "archive_object_set_id",
    "member_set_id", "fixture_set_id", "absence_set_id", "capture_receipt_id",
    "capture_receipt_raw_sha256", "capture_receipt_schema",
    "failed_candidate_receipt_sha256", "failed_candidate_manifest_sha256",
    "controller_source_set_id", "template_input_set_id", "producer_input_set_id",
    "capture_result_set_id", "entrypoint_authority_sha256", "nonclaims",
    "store_id",
)


def sha(payload: bytes) -> str:
    return hashlib.sha256(payload).hexdigest()


def _normalized(relative: str) -> str:
    parsed = PurePosixPath(relative)
    if (
        not relative or parsed.is_absolute() or parsed.as_posix() != relative
        or ".." in parsed.parts or "\\" in relative or "\x00" in relative
    ):
        raise RuntimeError(f"non-normalized path: {relative!r}")
    return relative


def _stable_identity(info: os.stat_result) -> tuple[int, ...]:
    return (
        info.st_dev, info.st_ino, info.st_mode, info.st_nlink, info.st_size,
        info.st_mtime_ns, info.st_ctime_ns,
    )


def _open_parent(root_fd: int, relative: str) -> tuple[int, str]:
    parts = _normalized(relative).split("/")
    parent = os.dup(root_fd)
    try:
        for component in parts[:-1]:
            next_fd = os.open(
                component,
                os.O_RDONLY | os.O_DIRECTORY | os.O_NOFOLLOW | os.O_CLOEXEC,
                dir_fd=parent,
            )
            os.close(parent)
            parent = next_fd
        return parent, parts[-1]
    except BaseException:
        os.close(parent)
        raise


def _capture_regular_at(
    root_fd: int,
    relative: str,
    required_mode: int,
    maximum_bytes: int = MAX_INPUT_BYTES,
) -> tuple[bytes, os.stat_result]:
    parent, name = _open_parent(root_fd, relative)
    descriptor = -1
    try:
        descriptor = os.open(
            name, os.O_RDONLY | os.O_NOFOLLOW | os.O_CLOEXEC, dir_fd=parent
        )
        before = os.fstat(descriptor)
        if (
            not stat.S_ISREG(before.st_mode)
            or stat.S_IMODE(before.st_mode) != required_mode
            or before.st_nlink != 1 or before.st_size <= 0
            or before.st_size > maximum_bytes or os.listxattr(descriptor)
        ):
            raise RuntimeError(
                f"input mode/type/xattr/nlink/size mismatch: {relative}"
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
            or os.listxattr(descriptor) or len(payload) != before.st_size
        ):
            raise RuntimeError(f"input changed during descriptor read: {relative}")
        return bytes(payload), after
    finally:
        if descriptor >= 0:
            os.close(descriptor)
        os.close(parent)


def _capture_pinned(
    root_fd: int,
    relative: str,
    mode: int,
    expected_sha: str,
    maximum_bytes: int,
) -> tuple[bytes, os.stat_result]:
    payload, info = _capture_regular_at(root_fd, relative, mode, maximum_bytes)
    if sha(payload) != expected_sha:
        raise RuntimeError(f"input digest mismatch: {relative}")
    return payload, info


def _json_bytes(value: Any) -> bytes:
    return (json.dumps(value, ensure_ascii=False, indent=2) + "\n").encode("utf-8")


def _strict_json(payload: bytes, label: str) -> Any:
    def reject_float(_: str) -> None:
        raise RuntimeError(f"floating-point JSON forbidden in {label}")

    def pairs(rows: list[tuple[str, Any]]) -> dict[str, Any]:
        result: dict[str, Any] = {}
        for key, value in rows:
            if key in result:
                raise RuntimeError(f"duplicate key in {label}: {key}")
            result[key] = value
        return result

    if payload.startswith(b"\xef\xbb\xbf"):
        raise RuntimeError(f"BOM forbidden in {label}")
    try:
        value = json.loads(
            payload.decode("utf-8", errors="strict"), object_pairs_hook=pairs,
            parse_float=reject_float, parse_constant=reject_float,
        )
    except (UnicodeDecodeError, json.JSONDecodeError) as error:
        raise RuntimeError(f"invalid JSON in {label}: {error}") from error
    return value


@dataclass(frozen=True)
class Bootstrap:
    stores: ModuleType
    controller_rows: tuple[dict[str, Any], ...]
    template_rows: tuple[dict[str, Any], ...]
    template_values: tuple[Any, ...]
    controller_source_set_id: str
    controller_identity_id: str
    template_input_set_id: str
    entrypoint_authority_sha256: str


def _logical_template_id(role: str, value: Any) -> str:
    if role.endswith("_SCHEMA"):
        if not isinstance(value, dict) or not isinstance(value.get("$id"), str):
            raise RuntimeError(f"template schema logical identity missing: {role}")
        return value["$id"]
    key = "capture_receipt_id" if role == "PREDECESSOR_RECEIPT" else "store_id"
    if not isinstance(value, dict) or not isinstance(value.get(key), str):
        raise RuntimeError(f"template instance logical identity missing: {role}")
    return value[key]


def _verify_and_bootstrap(root_fd: int, entrypoint_authority_sha256: str) -> Bootstrap:
    if (
        len(entrypoint_authority_sha256) != 64
        or any(character not in "0123456789abcdef" for character in entrypoint_authority_sha256)
    ):
        raise RuntimeError("entrypoint authority is not a lowercase SHA-256")
    retained = os.dup(root_fd)
    try:
        executable_payloads: dict[str, bytes] = {}
        controller_rows: list[dict[str, Any]] = []
        for ordinal, (role, relative, mode, pinned_sha) in enumerate(
            EXECUTABLE_INPUTS, 1
        ):
            expected = (
                entrypoint_authority_sha256
                if pinned_sha == "EXTERNAL_A8_AUTHORITY" else pinned_sha
            )
            try:
                payload, _ = _capture_pinned(
                    retained, relative, mode, expected, MAX_CONTROLLER_BYTES
                )
            except RuntimeError as error:
                if role == "ENTRYPOINT" and "digest mismatch" in str(error):
                    raise RuntimeError("entrypoint authority digest mismatch") from error
                raise
            executable_payloads[relative] = payload
            controller_rows.append({
                "schema": "tetra.roadmap.historical-capture-controller-source.v1",
                "ordinal": ordinal, "role": role, "path": relative,
                "mode_u32": mode, "bytes_u64": len(payload), "sha256": expected,
            })

        template_rows: list[dict[str, Any]] = []
        template_values: list[Any] = []
        for ordinal, (role, relative, mode, expected) in enumerate(
            TEMPLATE_INPUTS, 1
        ):
            payload, _ = _capture_pinned(
                retained, relative, mode, expected, MAX_INPUT_BYTES
            )
            value = _strict_json(payload, relative)
            template_values.append(value)
            template_rows.append({
                "schema": "tetra.roadmap.historical-capture-template-input.v1",
                "ordinal": ordinal, "role": role, "path": relative,
                "mode_u32": mode, "bytes_u64": len(payload), "sha256": expected,
                "logical_id": _logical_template_id(role, value),
            })

        helper = ModuleType("tetra_p432_verified_schema_store_helper")
        helper.__file__ = HELPER_PATH
        _bootstrap_sys.modules[helper.__name__] = helper
        try:
            exec(
                compile(executable_payloads[HELPER_PATH], HELPER_PATH, "exec"),
                helper.__dict__,
            )
        finally:
            _bootstrap_sys.modules.pop(helper.__name__, None)
        controller_source_set_id = helper.framed_set_id(
            "tetra.roadmap.historical-capture-controller-source-set.v1",
            controller_rows,
        )
        controller_identity_id = helper.object_id(
            "tetra.roadmap.historical-capture-controller-identity.v4",
            {
                "entrypoint_path": ENTRYPOINT_PATH,
                "entrypoint_sha256": entrypoint_authority_sha256,
                "controller_source_set_id": controller_source_set_id,
            },
        )
        template_input_set_id = helper.framed_set_id(
            "tetra.roadmap.historical-capture-template-input-set.v1",
            template_rows,
        )
        return Bootstrap(
            helper, tuple(controller_rows), tuple(template_rows),
            tuple(template_values), controller_source_set_id,
            controller_identity_id, template_input_set_id,
            entrypoint_authority_sha256,
        )
    finally:
        os.close(retained)


def _directory_identity(descriptor: int) -> dict[str, int]:
    info = os.fstat(descriptor)
    if not stat.S_ISDIR(info.st_mode):
        raise RuntimeError("lease descriptor is not a directory")
    return {
        "device_u64": info.st_dev, "inode_u64": info.st_ino,
        "mode_u32": stat.S_IMODE(info.st_mode),
    }


def _regular_identity(info: os.stat_result) -> dict[str, int]:
    return {
        "device_u64": info.st_dev, "inode_u64": info.st_ino,
        "mode_u32": stat.S_IMODE(info.st_mode),
    }


def _mount_root_fd(root_fd: int) -> int:
    current = os.dup(root_fd)
    current_info = os.fstat(current)
    while True:
        parent = os.open(
            "..", os.O_RDONLY | os.O_DIRECTORY | os.O_NOFOLLOW | os.O_CLOEXEC,
            dir_fd=current,
        )
        parent_info = os.fstat(parent)
        if parent_info.st_dev != current_info.st_dev:
            os.close(parent)
            return current
        if (parent_info.st_dev, parent_info.st_ino) == (
            current_info.st_dev, current_info.st_ino,
        ):
            os.close(parent)
            return current
        os.close(current)
        current = parent
        current_info = parent_info


def _open_lock_at(
    root_fd: int, relative: str, payload: bytes, mode: int
) -> tuple[int, dict[str, int]]:
    parent, name = _open_parent(root_fd, relative)
    try:
        descriptor = os.open(
            name, os.O_RDWR | os.O_NOFOLLOW | os.O_CLOEXEC, dir_fd=parent
        )
    finally:
        os.close(parent)
    try:
        before = os.fstat(descriptor)
        if (
            not stat.S_ISREG(before.st_mode)
            or stat.S_IMODE(before.st_mode) != mode or before.st_nlink != 1
            or os.listxattr(descriptor) or before.st_size != len(payload)
        ):
            raise RuntimeError(f"unsafe lock identity: {relative}")
        os.lseek(descriptor, 0, os.SEEK_SET)
        observed = os.read(descriptor, len(payload) + 1)
        after = os.fstat(descriptor)
        if (
            observed != payload or _stable_identity(before) != _stable_identity(after)
            or os.listxattr(descriptor)
        ):
            raise RuntimeError(f"lock payload or identity mismatch: {relative}")
        return descriptor, _regular_identity(after)
    except BaseException:
        os.close(descriptor)
        raise


@dataclass
class CaptureLeases:
    publication_fd: int
    mount_fd: int
    repository_fd: int
    cas_fd: int
    publication_identity: dict[str, int]
    mount_identity: dict[str, int]
    repository_identity: dict[str, int]
    cas_identity: dict[str, int]
    active: list[bool]

    def checkpoint(self, phase: str) -> None:
        if self.active != [True, True, True, True]:
            raise RuntimeError(f"lease released before {phase}")
        if _regular_identity(os.fstat(self.publication_fd)) != self.publication_identity:
            raise RuntimeError(f"publication lease changed before {phase}")
        if _directory_identity(self.mount_fd) != self.mount_identity:
            raise RuntimeError(f"mount lease changed before {phase}")
        if _directory_identity(self.repository_fd) != self.repository_identity:
            raise RuntimeError(f"repository lease changed before {phase}")
        if _regular_identity(os.fstat(self.cas_fd)) != self.cas_identity:
            raise RuntimeError(f"CAS lease changed before {phase}")

    def shared_lease_set_id(self, stores: ModuleType) -> str:
        rows = [
            {"ordinal": 1, "role": "AUTHORITY_PUBLICATION", "lock_kind": "LOCK_SH", "blocking": False, "identity": self.publication_identity},
            {"ordinal": 2, "role": "MOUNT_ROOT", "lock_kind": "LOCK_SH", "blocking": False, "identity": self.mount_identity},
            {"ordinal": 3, "role": "RETAINED_REPOSITORY_ROOT", "lock_kind": "LOCK_SH", "blocking": False, "identity": self.repository_identity},
        ]
        return stores.object_id("tetra.roadmap.historical-shared-lease-set.v1", rows)

    def cas_lock_anchor_id(self, stores: ModuleType) -> str:
        return stores.object_id(
            "tetra.roadmap.historical-cas-lock-anchor.v1",
            {"path": CAS_LOCK_PATH, "payload_sha256": sha(CAS_LOCK_BYTES),
             "identity": self.cas_identity},
        )


@contextmanager
def _capture_leases(root_fd: int) -> Iterator[CaptureLeases]:
    publication_fd = mount_fd = repository_fd = cas_fd = -1
    active = [False, False, False, False]
    try:
        publication_fd, publication_identity = _open_lock_at(
            root_fd, PUBLICATION_LOCK_PATH, PUBLICATION_LOCK_BYTES, 0o644
        )
        fcntl.flock(publication_fd, fcntl.LOCK_SH | fcntl.LOCK_NB)
        active[0] = True
        mount_fd = _mount_root_fd(root_fd)
        fcntl.flock(mount_fd, fcntl.LOCK_SH | fcntl.LOCK_NB)
        active[1] = True
        repository_fd = os.dup(root_fd)
        fcntl.flock(repository_fd, fcntl.LOCK_SH | fcntl.LOCK_NB)
        active[2] = True
        cas_fd, cas_identity = _open_lock_at(
            root_fd, CAS_LOCK_PATH, CAS_LOCK_BYTES, 0o600
        )
        fcntl.flock(cas_fd, fcntl.LOCK_EX | fcntl.LOCK_NB)
        active[3] = True
        leases = CaptureLeases(
            publication_fd, mount_fd, repository_fd, cas_fd,
            publication_identity, _directory_identity(mount_fd),
            _directory_identity(repository_fd), cas_identity, active,
        )
        leases.checkpoint("capture entry")
        yield leases
        leases.checkpoint("reverse release")
    finally:
        for index, descriptor in (
            (3, cas_fd), (2, repository_fd), (1, mount_fd), (0, publication_fd)
        ):
            if descriptor >= 0:
                if active[index]:
                    fcntl.flock(descriptor, fcntl.LOCK_UN)
                    active[index] = False
                os.close(descriptor)


def _verify_existing_at(root_fd: int, relative: str, payload: bytes, mode: int) -> None:
    observed, _ = _capture_regular_at(root_fd, relative, mode, len(payload))
    if observed != payload:
        raise RuntimeError(f"foreign create-once object preserved: {relative}")


def _anonymous_publish_at(root_fd: int, relative: str, payload: bytes, mode: int) -> str:
    parent, name = _open_parent(root_fd, relative)
    try:
        try:
            existing = os.open(
                name, os.O_RDONLY | os.O_NOFOLLOW | os.O_CLOEXEC, dir_fd=parent
            )
        except FileNotFoundError:
            existing = -1
        if existing >= 0:
            os.close(existing)
            _verify_existing_at(root_fd, relative, payload, mode)
            return "EEXIST_EQUAL"

        anonymous_fd = os.open(
            ".", os.O_TMPFILE | os.O_RDWR | os.O_CLOEXEC, mode, dir_fd=parent
        )
        try:
            os.fchmod(anonymous_fd, mode)
            offset = 0
            while offset < len(payload):
                written = os.write(anonymous_fd, payload[offset:])
                if written <= 0:
                    raise RuntimeError("anonymous publication write made no progress")
                offset += written
            os.lseek(anonymous_fd, 0, os.SEEK_SET)
            captured = bytearray()
            while len(captured) <= len(payload):
                chunk = os.read(
                    anonymous_fd, min(1024 * 1024, len(payload) + 1 - len(captured))
                )
                if not chunk:
                    break
                captured.extend(chunk)
            if bytes(captured) != payload:
                raise RuntimeError("anonymous inode reread differs")
            os.fsync(anonymous_fd)
            libc = ctypes.CDLL(None, use_errno=True)
            result = libc.linkat(
                anonymous_fd, ctypes.c_char_p(b""), parent,
                ctypes.c_char_p(name.encode("utf-8")), AT_EMPTY_PATH,
            )
            if result != 0:
                error = ctypes.get_errno()
                if error != errno.EEXIST:
                    raise OSError(error, os.strerror(error), relative)
                outcome = "EEXIST_EQUAL"
            else:
                outcome = "LINKED_NEW"
            os.fsync(parent)
            _verify_existing_at(root_fd, relative, payload, mode)
            return outcome
        finally:
            os.close(anonymous_fd)
    finally:
        os.close(parent)


def _sha_schema() -> dict[str, Any]:
    return {"type": "string", "pattern": "^[0-9a-f]{64}$"}


def _closed_schema(
    schema_id: str, title: str, required: tuple[str, ...], properties: dict[str, Any]
) -> dict[str, Any]:
    return {
        "$schema": "https://json-schema.org/draft/2020-12/schema",
        "$id": schema_id, "title": title, "type": "object",
        "additionalProperties": False, "required": list(required),
        "properties": properties,
    }


RECEIPT_NONCLAIMS = [
    "PREDECESSOR_V3_RECEIPT_IS_NON_AUTHORITATIVE",
    "PREDECESSOR_V4_MANIFEST_IS_NON_AUTHORITATIVE",
    "NO_LOCAL_IMPORT_BEFORE_INPUT_VERIFICATION",
    "NO_NAMED_STAGE",
    "NO_CURRENT_STORE_CONVERSION",
    "NO_RELEASE_PROMOTION",
]
MANIFEST_NONCLAIMS = [
    "NO_MUTABLE_CANONICAL_REPLAY",
    "PREDECESSOR_V4_MANIFEST_IS_NON_AUTHORITATIVE",
    "NO_LOCAL_IMPORT_BEFORE_INPUT_VERIFICATION",
    "NO_NAMED_STAGE",
    "NO_CURRENT_STORE_CONVERSION",
    "NO_RELEASE_PROMOTION",
]
DURABILITY_STEPS = [
    "EXECUTABLE_INPUT_CAPTURE", "TEMPLATE_INPUT_CAPTURE", "SOURCE_CAPTURE",
    "OBJECTS_DURABLE", "SOURCE_RECAPTURE_EQUAL", "INPUT_RECAPTURE_EQUAL",
    "RECEIPT_DURABLE", "MANIFEST_DURABLE",
]


def _receipt_schema() -> bytes:
    sha_schema = _sha_schema()
    properties: dict[str, Any] = {key: sha_schema for key in RECEIPT_KEYS}
    properties.update({
        "schema": {"const": "tetra.roadmap.historical-capture-receipt.v4"},
        "candidate_generation": {"const": 4},
        "predecessor_capture_receipt_id": {"const": EXPECTED_PREDECESSOR_RECEIPT_ID},
        "predecessor_capture_receipt_raw_sha256": {"const": EXPECTED_PREDECESSOR_RECEIPT_SHA},
        "failed_candidate_manifest_raw_sha256": {"const": EXPECTED_PREDECESSOR_MANIFEST_SHA},
        "member_count": {"const": 6}, "fixture_count": {"const": 1},
        "absence_count": {"const": 0}, "object_count": {"const": 7},
        "payload_bytes_u64": {"type": "integer", "minimum": 7, "maximum": ARCHIVE_BYTE_LIMIT},
        "durability_steps": {"const": DURABILITY_STEPS},
        "result": {"const": "PASS"}, "nonclaims": {"const": RECEIPT_NONCLAIMS},
    })
    return _json_bytes(_closed_schema(
        "https://tetra.invalid/schema/v1/roadmap-historical-capture-receipt.v4",
        "Tetra HistoricalV1 fully input-bound capture receipt v4",
        RECEIPT_KEYS, properties,
    ))


def _manifest_schema(predecessor_schema: dict[str, Any]) -> bytes:
    schema = json.loads(json.dumps(predecessor_schema))
    schema["$id"] = "https://tetra.invalid/schema/v1/roadmap-historical-schema-store.v5"
    schema["title"] = "Tetra roadmap immutable HistoricalV1 schema store v5"
    schema["required"] = list(MANIFEST_KEYS)
    properties = schema["properties"]
    properties["schema"] = {"const": "tetra.v1.roadmap.historical-schema-store.v5"}
    properties["capture_receipt_schema"] = {
        "const": "tetra.roadmap.historical-capture-receipt.v4"
    }
    properties["failed_candidate_receipt_sha256"] = {
        "const": EXPECTED_PREDECESSOR_RECEIPT_SHA
    }
    properties["failed_candidate_manifest_sha256"] = {
        "const": EXPECTED_PREDECESSOR_MANIFEST_SHA
    }
    for key in (
        "template_input_set_id", "producer_input_set_id", "capture_result_set_id",
        "entrypoint_authority_sha256",
    ):
        properties[key] = _sha_schema()
    properties["nonclaims"] = {"const": MANIFEST_NONCLAIMS}
    return _json_bytes(schema)


def _capture_cas(
    root_fd: int, stores: ModuleType, manifest: dict[str, Any]
) -> tuple[list[dict[str, Any]], int]:
    object_rows: list[dict[str, Any]] = []
    payload_bytes = 0
    rows = [*manifest["members"], *manifest["fixtures"]]
    for ordinal, row in enumerate(rows, 1):
        expected_path = (
            f"{CAS_PREFIX}/{row['payload_sha256'][:2]}/"
            f"{row['payload_sha256'][2:]}.blob"
        )
        if row["archive_object_path"] != expected_path:
            raise RuntimeError("historical CAS path/digest mismatch")
        payload, info = _capture_pinned(
            root_fd, expected_path, OBJECT_MODE, row["payload_sha256"],
            MAX_INPUT_BYTES,
        )
        if len(payload) != row["payload_bytes_u64"]:
            raise RuntimeError("historical CAS size mismatch")
        payload_bytes += len(payload)
        role = "SCHEMA_MEMBER" if ordinal <= 6 else "JSON_RESOLUTION_FIXTURE"
        object_row = {
            "schema": "tetra.roadmap.historical-archive-object.v1",
            "ordinal": ordinal, "role": role,
            "original_path": row["original_path"],
            "source_observation_id": row["source_observation_id"],
            "payload_bytes_u64": len(payload), "payload_sha256": sha(payload),
            "cas_path": expected_path, "cas_mode_u32": OBJECT_MODE,
            "cas_anchor_id": stores.object_id(
                "tetra.roadmap.historical-cas-object-anchor.v1",
                {"path": expected_path, "device_u64": info.st_dev,
                 "inode_u64": info.st_ino,
                 "mode_u32": stat.S_IMODE(info.st_mode)},
            ),
        }
        object_row["object_id"] = stores.historical_archive_object_id(object_row)
        if object_row["object_id"] != row["archive_object_id"]:
            raise RuntimeError("historical archive object identity mismatch")
        object_rows.append(object_row)
    if payload_bytes > ARCHIVE_BYTE_LIMIT:
        raise RuntimeError("historical CAS aggregate exceeds bound")
    return object_rows, payload_bytes


def _capture_sources(
    root_fd: int, stores: ModuleType, manifest: dict[str, Any]
) -> list[dict[str, Any]]:
    specifications = [
        (
            index, "MEMBER", row["original_path"], row["schema_id"],
            row["source_observation_id"],
        )
        for index, row in enumerate(manifest["members"], 1)
    ]
    fixture = manifest["fixtures"][0]
    specifications.append((
        7, "FIXTURE", fixture["original_path"], fixture["schema_identity"],
        fixture["source_observation_id"],
    ))
    rows: list[dict[str, Any]] = []
    for ordinal, role, relative, schema_identity, expected_observation in specifications:
        payload, info = _capture_regular_at(
            root_fd, relative, SOURCE_MODE, MAX_INPUT_BYTES
        )
        source_anchor_id = stores.object_id(
            "tetra.roadmap.historical-source-anchor.v1",
            {"path": relative, "device_u64": info.st_dev,
             "inode_u64": info.st_ino,
             "mode_u32": stat.S_IMODE(info.st_mode)},
        )
        observation = {
            "ordinal": ordinal, "role": role, "original_path": relative,
            "schema_identity": schema_identity,
            "source_anchor_id": source_anchor_id,
            "source_mode_u32": stat.S_IMODE(info.st_mode),
            "payload_bytes_u64": len(payload), "payload_sha256": sha(payload),
        }
        observation["observation_id"] = stores.object_id(
            "tetra.roadmap.historical-source-observation.v1", observation
        )
        if observation["observation_id"] != expected_observation:
            raise RuntimeError(f"historical source observation mismatch: {relative}")
        rows.append(observation)
    source_set_id = stores.framed_set_id(
        "tetra.roadmap.historical-v1-source-set.v1", rows
    )
    if source_set_id != manifest["source_manifest_id"]:
        raise RuntimeError("historical live source set mismatch")
    return rows


def _validate_generated_pairs(
    stores: ModuleType, outputs: dict[str, bytes]
) -> None:
    for schema_path, instance_path in (
        (RECEIPT_SCHEMA_PATH, RECEIPT_PATH),
        (MANIFEST_SCHEMA_PATH, MANIFEST_PATH),
    ):
        schema = _strict_json(outputs[schema_path], schema_path)
        instance = _strict_json(outputs[instance_path], instance_path)
        try:
            stores._validate_with_exact_draft_engine(schema, instance)
        except Exception as error:
            raise RuntimeError(
                f"generated exact Draft validation rejected: {instance_path}: {error}"
            ) from error


def _rebind_rows(
    stores: ModuleType, predecessor: dict[str, Any], receipt_id: str
) -> tuple[list[dict[str, Any]], list[dict[str, Any]]]:
    members: list[dict[str, Any]] = []
    for source in predecessor["members"]:
        row = dict(source)
        row["capture_receipt_id"] = receipt_id
        row.pop("member_id")
        row["member_id"] = stores.object_id(
            "tetra.roadmap.historical-member.v1", row
        )
        members.append(row)
    fixtures: list[dict[str, Any]] = []
    for source in predecessor["fixtures"]:
        row = dict(source)
        row["capture_receipt_id"] = receipt_id
        row.pop("fixture_id")
        row["fixture_id"] = stores.object_id(
            "tetra.roadmap.historical-fixture.v1", row
        )
        fixtures.append(row)
    return members, fixtures


def _build_with_session(
    root_fd: int, bootstrap: Bootstrap, leases: CaptureLeases
) -> tuple[dict[str, bytes], dict[str, Any]]:
    stores = bootstrap.stores
    receipt_schema, predecessor_receipt, manifest_schema, predecessor_manifest = (
        bootstrap.template_values
    )
    if (
        predecessor_receipt.get("capture_receipt_id")
        != EXPECTED_PREDECESSOR_RECEIPT_ID
        or predecessor_manifest.get("store_id") != EXPECTED_PREDECESSOR_STORE_ID
        or predecessor_manifest.get("capture_receipt_id")
        != EXPECTED_PREDECESSOR_RECEIPT_ID
        or predecessor_manifest.get("capture_receipt_raw_sha256")
        != EXPECTED_PREDECESSOR_RECEIPT_SHA
    ):
        raise RuntimeError("immediate predecessor logical binding mismatch")

    source_rows = _capture_sources(root_fd, stores, predecessor_manifest)
    object_rows, payload_bytes = _capture_cas(root_fd, stores, predecessor_manifest)
    archive_object_set_id = stores.framed_set_id(
        "tetra.roadmap.historical-archive-object-set.v1", object_rows
    )
    if archive_object_set_id != predecessor_manifest["archive_object_set_id"]:
        raise RuntimeError("historical archive object set mismatch")
    capture_result_set_id = stores.object_id(
        "tetra.roadmap.historical-capture-result-set.v1",
        {
            "archive_root_id": predecessor_manifest["archive_root_id"],
            "source_manifest_id": predecessor_manifest["source_manifest_id"],
            "archive_object_set_id": archive_object_set_id,
            "member_set_id": predecessor_manifest["member_set_id"],
            "fixture_set_id": predecessor_manifest["fixture_set_id"],
            "absence_set_id": predecessor_manifest["absence_set_id"],
            "member_count": 6, "fixture_count": 1, "absence_count": 0,
            "object_count": 7, "payload_bytes_u64": payload_bytes,
        },
    )
    shared_lease_set_id = leases.shared_lease_set_id(stores)
    cas_lock_anchor_id = leases.cas_lock_anchor_id(stores)
    producer_input_set_id = stores.object_id(
        "tetra.roadmap.historical-capture-producer-input-set.v1",
        {
            "entrypoint_authority_sha256": bootstrap.entrypoint_authority_sha256,
            "controller_source_set_id": bootstrap.controller_source_set_id,
            "controller_identity_id": bootstrap.controller_identity_id,
            "template_input_set_id": bootstrap.template_input_set_id,
            "predecessor_capture_receipt_id": EXPECTED_PREDECESSOR_RECEIPT_ID,
            "predecessor_manifest_store_id": EXPECTED_PREDECESSOR_STORE_ID,
            "historical_source_set_id": predecessor_manifest["source_manifest_id"],
            "archive_object_set_id": archive_object_set_id,
            "shared_lease_set_id": shared_lease_set_id,
            "cas_lock_anchor_id": cas_lock_anchor_id,
        },
    )
    capture_context_id = stores.object_id(
        "tetra.roadmap.historical-capture-context.v4",
        {
            "producer_input_set_id": producer_input_set_id,
            "capture_result_set_id": capture_result_set_id,
            "archive_root_id": predecessor_manifest["archive_root_id"],
            "shared_lease_set_id": shared_lease_set_id,
            "cas_lock_anchor_id": cas_lock_anchor_id,
        },
    )
    receipt = dict(zip(RECEIPT_KEYS, (
        "tetra.roadmap.historical-capture-receipt.v4", 4,
        EXPECTED_PREDECESSOR_RECEIPT_ID, EXPECTED_PREDECESSOR_RECEIPT_SHA,
        EXPECTED_PREDECESSOR_MANIFEST_SHA, bootstrap.controller_identity_id,
        bootstrap.controller_source_set_id, bootstrap.controller_source_set_id,
        bootstrap.template_input_set_id, producer_input_set_id,
        capture_result_set_id, bootstrap.entrypoint_authority_sha256,
        capture_context_id, predecessor_manifest["archive_root_id"],
        predecessor_manifest["source_manifest_id"],
        predecessor_manifest["source_manifest_id"], archive_object_set_id,
        6, 1, 0, 7, payload_bytes,
        predecessor_receipt["source_mode_profile_id"], shared_lease_set_id,
        cas_lock_anchor_id, DURABILITY_STEPS, "PASS", RECEIPT_NONCLAIMS, "",
    )))
    receipt.pop("capture_receipt_id")
    receipt["capture_receipt_id"] = stores.object_id(
        "tetra.roadmap.historical-capture-receipt.v4", receipt
    )
    receipt_bytes = _json_bytes(receipt)
    members, fixtures = _rebind_rows(
        stores, predecessor_manifest, receipt["capture_receipt_id"]
    )
    manifest = dict(zip(MANIFEST_KEYS, (
        "tetra.v1.roadmap.historical-schema-store.v5", "HISTORICAL_V1", 1, 6,
        members, 1, fixtures, 0, [], predecessor_manifest["archive_root_id"],
        predecessor_manifest["source_manifest_id"], archive_object_set_id,
        stores.framed_set_id("tetra.roadmap.historical-member-set.v1", members),
        stores.framed_set_id("tetra.roadmap.historical-fixture-set.v1", fixtures),
        predecessor_manifest["absence_set_id"], receipt["capture_receipt_id"],
        sha(receipt_bytes), receipt["schema"], EXPECTED_PREDECESSOR_RECEIPT_SHA,
        EXPECTED_PREDECESSOR_MANIFEST_SHA, bootstrap.controller_source_set_id,
        bootstrap.template_input_set_id, producer_input_set_id,
        capture_result_set_id, bootstrap.entrypoint_authority_sha256,
        MANIFEST_NONCLAIMS, "",
    )))
    manifest.pop("store_id")
    manifest["store_id"] = stores.object_id(
        "tetra.v1.roadmap.historical-schema-store.v5", manifest
    )
    manifest_bytes = _json_bytes(manifest)
    outputs = {
        RECEIPT_SCHEMA_PATH: _receipt_schema(), RECEIPT_PATH: receipt_bytes,
        MANIFEST_SCHEMA_PATH: _manifest_schema(manifest_schema),
        MANIFEST_PATH: manifest_bytes,
    }
    _validate_generated_pairs(stores, outputs)
    if _capture_sources(root_fd, stores, predecessor_manifest) != source_rows:
        raise RuntimeError("historical source recapture differs before publication")
    recaptured_objects, recaptured_bytes = _capture_cas(
        root_fd, stores, predecessor_manifest
    )
    if recaptured_objects != object_rows or recaptured_bytes != payload_bytes:
        raise RuntimeError("historical CAS recapture differs before publication")
    leases.checkpoint("candidate construction")
    return outputs, {
        "controller_source_set_id": bootstrap.controller_source_set_id,
        "controller_identity_id": bootstrap.controller_identity_id,
        "template_input_set_id": bootstrap.template_input_set_id,
        "producer_input_set_id": producer_input_set_id,
        "capture_result_set_id": capture_result_set_id,
        "capture_context_id": capture_context_id,
        "receipt_id": receipt["capture_receipt_id"],
        "store_id": manifest["store_id"],
        "_source_rows": source_rows,
        "_object_rows": object_rows,
        "_payload_bytes_u64": payload_bytes,
        "_predecessor_manifest": predecessor_manifest,
    }


@contextmanager
def _session(root_fd: int, authority: str) -> Iterator[tuple[int, Bootstrap, CaptureLeases]]:
    retained = os.dup(root_fd)
    try:
        bootstrap = _verify_and_bootstrap(retained, authority)
        with _capture_leases(retained) as leases:
            yield retained, bootstrap, leases
    finally:
        os.close(retained)


def _build_candidate(
    root_fd: int, entrypoint_authority_sha256: str
) -> tuple[dict[str, bytes], dict[str, Any]]:
    with _session(root_fd, entrypoint_authority_sha256) as session:
        retained, bootstrap, leases = session
        return _build_with_session(retained, bootstrap, leases)


def _recapture_equal(root_fd: int, authority: str, initial: Bootstrap) -> None:
    final = _verify_and_bootstrap(root_fd, authority)
    if (
        final.controller_rows != initial.controller_rows
        or final.template_rows != initial.template_rows
        or final.controller_source_set_id != initial.controller_source_set_id
        or final.template_input_set_id != initial.template_input_set_id
    ):
        raise RuntimeError("executable/template recapture differs")


def _run(root_fd: int, authority: str, write: bool) -> dict[str, Any]:
    with _session(root_fd, authority) as session:
        retained, bootstrap, leases = session
        outputs, evidence = _build_with_session(retained, bootstrap, leases)
        _recapture_equal(retained, authority, bootstrap)
        if write:
            for relative in (RECEIPT_SCHEMA_PATH, MANIFEST_SCHEMA_PATH):
                _anonymous_publish_at(retained, relative, outputs[relative], SOURCE_MODE)
            _anonymous_publish_at(
                retained, RECEIPT_PATH, outputs[RECEIPT_PATH], OBJECT_MODE
            )
            leases.checkpoint("receipt durability")
            _anonymous_publish_at(
                retained, MANIFEST_PATH, outputs[MANIFEST_PATH], OBJECT_MODE
            )
            leases.checkpoint("manifest durability")
        else:
            for relative, payload in outputs.items():
                mode = SOURCE_MODE if relative.endswith(".schema.json") else OBJECT_MODE
                _verify_existing_at(retained, relative, payload, mode)
        source_rows = _capture_sources(
            retained, bootstrap.stores, evidence["_predecessor_manifest"]
        )
        object_rows, payload_bytes = _capture_cas(
            retained, bootstrap.stores, evidence["_predecessor_manifest"]
        )
        if (
            source_rows != evidence["_source_rows"]
            or object_rows != evidence["_object_rows"]
            or payload_bytes != evidence["_payload_bytes_u64"]
        ):
            raise RuntimeError("terminal source/CAS recapture differs")
        _recapture_equal(retained, authority, bootstrap)
        leases.checkpoint("terminal recapture")
        return evidence


def _require_isolated_runtime() -> None:
    flags = _bootstrap_sys.flags
    if not (
        flags.isolated and flags.safe_path and flags.dont_write_bytecode
        and flags.no_site
    ):
        raise SystemExit(
            "authoritative producer requires isolated runtime: python3 -I -S -B"
        )


def main() -> int:
    _require_isolated_runtime()
    parser = argparse.ArgumentParser()
    parser.add_argument(
        "--root", type=Path, default=Path(__file__).resolve().parents[3]
    )
    parser.add_argument("--entrypoint-sha256", required=True)
    parser.add_argument("--write", action="store_true")
    parser.add_argument("--check", action="store_true")
    arguments = parser.parse_args()
    if arguments.write == arguments.check:
        raise SystemExit("select exactly one of --write or --check")
    root_fd = os.open(
        arguments.root, os.O_RDONLY | os.O_DIRECTORY | os.O_NOFOLLOW | os.O_CLOEXEC
    )
    try:
        evidence = _run(
            root_fd, arguments.entrypoint_sha256, write=arguments.write
        )
    finally:
        os.close(root_fd)
    print(
        "PASS receipt_v4=1 manifest_v5=1 "
        f"controller={evidence['controller_source_set_id']} "
        f"store={evidence['store_id']}"
    )
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
