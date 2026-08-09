#!/usr/bin/env python3
"""Materialize the closed CurrentV2 and immutable HistoricalV1 schema stores."""

from __future__ import annotations

import argparse
from contextlib import contextmanager
import errno
from dataclasses import dataclass
import fcntl
import hashlib
import json
import os
from pathlib import Path
import stat
import sys
import tempfile
from typing import Any

sys.path.insert(0, str(Path(__file__).resolve().parent))
from roadmap_schema_stores_v2 import (  # noqa: E402
    CAS_PREFIX,
    CURRENT_MEMBER_PATHS,
    CURRENT_SEMANTIC_PATH,
    HISTORICAL_FIXTURE_PATH,
    HISTORICAL_MEMBER_PATHS,
    framed_set_id,
    historical_archive_object_id,
    jcs,
    load_current_roadmap_schema_store_v2,
    load_historical_roadmap_schema_store_v1,
    object_id,
    schema_member,
    sha,
    strict_json,
)


CURRENT_MANIFEST_PATH = "docs/contracts/release/v1-roadmap-current-schema-store.v1.json"
CURRENT_MANIFEST_SCHEMA_PATH = (
    "docs/contracts/release/v1-roadmap-current-schema-store.v1.schema.json"
)
HISTORICAL_MANIFEST_PATH = (
    "docs/contracts/release/archive/v1-roadmap-historical-schema-store.v2.json"
)
HISTORICAL_MANIFEST_SCHEMA_PATH = (
    "docs/contracts/release/archive/v1-roadmap-historical-schema-store.v2.schema.json"
)
SCHEMA_CLOSURE_PATH = "docs/contracts/release/v1-roadmap-schema-closure.v1.schema.json"
REFERENCE_RESOLUTION_PATH = (
    "docs/contracts/release/v1-roadmap-reference-resolution.v1.schema.json"
)
DEFINITION_SET_PATH = "docs/contracts/release/v1-roadmap-definition-set.v1.schema.json"
ROW_ABI_GOLDEN_PATH = (
    "docs/contracts/release/testdata/roadmap-row-abi-v1-to-v2.golden.v1.json"
)
ADVANCED_ABI_GOLDEN_PATH = (
    "docs/contracts/release/testdata/roadmap-advanced-abi-v2.golden.v1.json"
)
REFERENCE_GOLDEN_PATH = (
    "docs/contracts/release/testdata/roadmap-reference-resolution-v2.golden.v1.json"
)
DEFINITION_GOLDEN_PATH = (
    "docs/contracts/release/testdata/roadmap-definition-sets-v2.golden.v1.json"
)
CAPTURE_RECEIPT_PATH = (
    "docs/contracts/release/archive/"
    "v1-roadmap-historical-capture-receipt.v1.json"
)
CAPTURE_RECEIPT_SCHEMA_PATH = (
    "docs/contracts/release/archive/"
    "v1-roadmap-historical-capture-receipt.v1.schema.json"
)
PUBLICATION_LOCK_PATH = (
    ".workflow/tetra-v1-roadmap-ultra-rearchitecture/"
    ".authority-publication.v1.lock"
)
PUBLICATION_LOCK_BYTES = b"tetra.authority-publication-lock.v1\n"
CAS_LOCK_PATH = f"{CAS_PREFIX}/.historical-capture-create.v1.lock"
CAS_LOCK_BYTES = b"tetra.roadmap.historical-capture-create-lock.v1\n"


def _identity(info: os.stat_result) -> dict[str, int]:
    return {
        "device_u64": info.st_dev,
        "inode_u64": info.st_ino,
        "mode_u32": stat.S_IMODE(info.st_mode),
    }


@dataclass
class CaptureLeaseSet:
    root: Path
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
        pairs = (
            (self.publication_fd, self.publication_identity),
            (self.mount_fd, self.mount_identity),
            (self.repository_fd, self.repository_identity),
            (self.cas_fd, self.cas_identity),
        )
        if any(_identity(os.fstat(fd)) != expected for fd, expected in pairs):
            raise RuntimeError(f"lease identity changed before {phase}")
        publication = self.root / PUBLICATION_LOCK_PATH
        if (
            _identity(publication.stat(follow_symlinks=False))
            != self.publication_identity
            or publication.read_bytes() != PUBLICATION_LOCK_BYTES
        ):
            raise RuntimeError(f"publication lock substituted before {phase}")

    def shared_lease_set_id(self) -> str:
        rows = [
            {"ordinal": 1, "role": "AUTHORITY_PUBLICATION", "lock_kind": "LOCK_SH", "blocking": False, "identity": self.publication_identity},
            {"ordinal": 2, "role": "MOUNT_ROOT", "lock_kind": "LOCK_SH", "blocking": False, "identity": self.mount_identity},
            {"ordinal": 3, "role": "RETAINED_REPOSITORY_ROOT", "lock_kind": "LOCK_SH", "blocking": False, "identity": self.repository_identity},
        ]
        return object_id("tetra.roadmap.historical-shared-lease-set.v1", rows)

    def cas_lock_anchor_id(self) -> str:
        return object_id(
            "tetra.roadmap.historical-cas-lock-anchor.v1",
            {"path": CAS_LOCK_PATH, "payload_sha256": sha(CAS_LOCK_BYTES), "identity": self.cas_identity},
        )

    def release_repository_early_for_test(self) -> None:
        fcntl.flock(self.repository_fd, fcntl.LOCK_UN)
        self.active[2] = False


def _open_lock(path: Path, expected: bytes, mode: int) -> int:
    path.parent.mkdir(parents=True, exist_ok=True)
    try:
        descriptor = os.open(path, os.O_RDWR | os.O_CREAT | os.O_EXCL | os.O_NOFOLLOW, mode)
    except FileExistsError:
        descriptor = os.open(path, os.O_RDWR | os.O_NOFOLLOW)
    info = os.fstat(descriptor)
    if (
        not stat.S_ISREG(info.st_mode)
        or stat.S_IMODE(info.st_mode) != mode
        or info.st_nlink != 1
        or os.listxattr(descriptor)
    ):
        os.close(descriptor)
        raise RuntimeError(f"unsafe lock identity: {path}")
    os.lseek(descriptor, 0, os.SEEK_SET)
    current = os.read(descriptor, len(expected) + 1)
    if current == b"":
        os.write(descriptor, expected)
        os.fsync(descriptor)
        parent_fd = os.open(path.parent, os.O_RDONLY | os.O_DIRECTORY)
        try:
            os.fsync(parent_fd)
        finally:
            os.close(parent_fd)
    elif current != expected:
        os.close(descriptor)
        raise RuntimeError(f"lock payload mismatch: {path}")
    return descriptor


def _mount_root(root: Path) -> Path:
    device = root.stat().st_dev
    candidate = root
    for parent in root.parents:
        if parent.stat().st_dev != device:
            break
        candidate = parent
    return candidate


@contextmanager
def _capture_leases(root: Path):
    publication_fd = mount_fd = repository_fd = cas_fd = -1
    active = [False, False, False, False]
    try:
        publication_fd = _open_lock(
            root / PUBLICATION_LOCK_PATH, PUBLICATION_LOCK_BYTES, 0o644
        )
        fcntl.flock(publication_fd, fcntl.LOCK_SH | fcntl.LOCK_NB)
        active[0] = True
        mount_fd = os.open(_mount_root(root), os.O_RDONLY | os.O_DIRECTORY)
        fcntl.flock(mount_fd, fcntl.LOCK_SH | fcntl.LOCK_NB)
        active[1] = True
        repository_fd = os.open(root, os.O_RDONLY | os.O_DIRECTORY)
        fcntl.flock(repository_fd, fcntl.LOCK_SH | fcntl.LOCK_NB)
        active[2] = True
        cas_fd = _open_lock(root / CAS_LOCK_PATH, CAS_LOCK_BYTES, 0o600)
        fcntl.flock(cas_fd, fcntl.LOCK_EX | fcntl.LOCK_NB)
        active[3] = True
        lease = CaptureLeaseSet(
            root, publication_fd, mount_fd, repository_fd, cas_fd,
            _identity(os.fstat(publication_fd)), _identity(os.fstat(mount_fd)),
            _identity(os.fstat(repository_fd)), _identity(os.fstat(cas_fd)), active,
        )
        lease.checkpoint("capture entry")
        yield lease
        lease.checkpoint("reverse release")
    finally:
        for index, descriptor in ((3, cas_fd), (2, repository_fd), (1, mount_fd), (0, publication_fd)):
            if descriptor >= 0:
                if active[index]:
                    fcntl.flock(descriptor, fcntl.LOCK_UN)
                    active[index] = False
                os.close(descriptor)


def _json_bytes(value: Any) -> bytes:
    return (json.dumps(value, ensure_ascii=False, indent=2) + "\n").encode("utf-8")


def _sha_schema() -> dict[str, Any]:
    return {"type": "string", "pattern": "^[0-9a-f]{64}$"}


def _closed_schema(schema_id: str, title: str, required: list[str], properties: dict[str, Any], defs: dict[str, Any] | None = None) -> dict[str, Any]:
    value: dict[str, Any] = {
        "$schema": "https://json-schema.org/draft/2020-12/schema",
        "$id": schema_id,
        "title": title,
        "type": "object",
        "additionalProperties": False,
        "required": required,
        "properties": properties,
    }
    if defs:
        value["$defs"] = defs
    return value


def _member_schema(current: bool) -> dict[str, Any]:
    path_key = "path" if current else "original_path"
    required = [
        path_key, "schema_id", "root_schema_identity", "bytes_u64", "sha256",
        "resolved_ref_set_id", "retained_definition_set_id", "advanced_definition_set_id",
    ]
    properties: dict[str, Any] = {
        path_key: {"type": "string", "minLength": 1},
        "schema_id": {"type": "string", "minLength": 1},
        "root_schema_identity": {"type": "string", "minLength": 1},
        "bytes_u64": {"type": "integer", "minimum": 1},
        "sha256": _sha_schema(),
        "resolved_ref_set_id": _sha_schema(),
        "retained_definition_set_id": _sha_schema(),
        "advanced_definition_set_id": _sha_schema(),
    }
    if not current:
        required = [
            "ordinal", "original_path", "schema_id", "root_schema_identity",
            "source_observation_id", "archive_object_id", "archive_object_path",
            "payload_bytes_u64", "payload_sha256", "capture_receipt_id",
            "resolved_ref_set_id", "retained_definition_set_id",
            "advanced_definition_set_id", "member_id",
        ]
        properties = {
            "ordinal": {"type": "integer", "minimum": 1, "maximum": 6},
            "original_path": {"type": "string", "minLength": 1},
            "schema_id": {"type": "string", "minLength": 1},
            "root_schema_identity": {"type": "string", "minLength": 1},
            "source_observation_id": _sha_schema(),
            "archive_object_id": _sha_schema(),
            "archive_object_path": {"type": "string", "minLength": 1},
            "payload_bytes_u64": {"type": "integer", "minimum": 1},
            "payload_sha256": _sha_schema(),
            "capture_receipt_id": _sha_schema(),
            "resolved_ref_set_id": _sha_schema(),
            "retained_definition_set_id": _sha_schema(),
            "advanced_definition_set_id": _sha_schema(),
            "member_id": _sha_schema(),
        }
    return {"type": "object", "additionalProperties": False, "required": required, "properties": properties}


def _manifest_schemas() -> dict[str, Any]:
    current_required = [
        "schema", "mode", "generation", "member_count", "members",
        "json_resolution_semantic_input", "retained_definition_manifest_id",
        "advanced_definition_manifest_id", "source_manifest_id", "nonclaims", "store_id",
    ]
    semantic_required = ["path", "schema_identity", "bytes_u64", "sha256", "semantic_id"]
    current = _closed_schema(
        "https://tetra.invalid/schema/v1/roadmap-current-schema-store.v1",
        "Tetra roadmap CurrentV2 closed schema store",
        current_required,
        {
            "schema": {"const": "tetra.v1.roadmap.current-schema-store.v1"},
            "mode": {"const": "CURRENT_V2"},
            "generation": {"const": 2},
            "member_count": {"const": 6},
            "members": {"type": "array", "minItems": 6, "maxItems": 6, "items": {"$ref": "#/$defs/CurrentMemberV2"}},
            "json_resolution_semantic_input": {"type": "object", "additionalProperties": False, "required": semantic_required, "properties": {
                "path": {"const": CURRENT_SEMANTIC_PATH}, "schema_identity": {"const": "tetra.v1.roadmap.json-resolution.v2"},
                "bytes_u64": {"type": "integer", "minimum": 1}, "sha256": _sha_schema(), "semantic_id": _sha_schema(),
            }},
            "retained_definition_manifest_id": _sha_schema(), "advanced_definition_manifest_id": _sha_schema(),
            "source_manifest_id": _sha_schema(), "nonclaims": {"type": "array", "minItems": 3, "uniqueItems": True, "items": {"type": "string"}},
            "store_id": _sha_schema(),
        },
        {"CurrentMemberV2": _member_schema(True)},
    )

    historical_required = [
        "schema", "mode", "generation", "member_count", "members", "fixture_count",
        "fixtures", "absence_count", "absence_rows", "archive_root_id", "source_manifest_id",
        "archive_object_set_id", "member_set_id", "fixture_set_id", "absence_set_id",
        "capture_receipt_id", "capture_receipt_raw_sha256", "nonclaims", "store_id",
    ]
    fixture_required = [
        "ordinal", "original_path", "schema_identity", "source_observation_id",
        "archive_object_id", "archive_object_path", "payload_bytes_u64", "payload_sha256",
        "capture_receipt_id", "semantic_id", "fixture_id",
    ]
    historical = _closed_schema(
        "https://tetra.invalid/schema/v1/roadmap-historical-schema-store.v2",
        "Tetra roadmap immutable HistoricalV1 schema store",
        historical_required,
        {
            "schema": {"const": "tetra.v1.roadmap.historical-schema-store.v2"},
            "mode": {"const": "HISTORICAL_V1"}, "generation": {"const": 1},
            "member_count": {"const": 6},
            "members": {"type": "array", "minItems": 6, "maxItems": 6, "items": {"$ref": "#/$defs/HistoricalMemberV1"}},
            "fixture_count": {"const": 1},
            "fixtures": {"type": "array", "minItems": 1, "maxItems": 1, "items": {"type": "object", "additionalProperties": False, "required": fixture_required, "properties": {
                "ordinal": {"const": 1}, "original_path": {"const": HISTORICAL_FIXTURE_PATH}, "schema_identity": {"const": "tetra.v1.roadmap.json-resolution.v1"},
                "source_observation_id": _sha_schema(), "archive_object_id": _sha_schema(), "archive_object_path": {"type": "string"},
                "payload_bytes_u64": {"type": "integer", "minimum": 1}, "payload_sha256": _sha_schema(), "capture_receipt_id": _sha_schema(),
                "semantic_id": _sha_schema(), "fixture_id": _sha_schema(),
            }}},
            "absence_count": {"const": 0}, "absence_rows": {"const": []},
            "archive_root_id": _sha_schema(), "source_manifest_id": _sha_schema(), "archive_object_set_id": _sha_schema(),
            "member_set_id": _sha_schema(), "fixture_set_id": _sha_schema(), "absence_set_id": _sha_schema(),
            "capture_receipt_id": _sha_schema(), "capture_receipt_raw_sha256": _sha_schema(),
            "nonclaims": {"type": "array", "minItems": 3, "uniqueItems": True, "items": {"type": "string"}}, "store_id": _sha_schema(),
        },
        {"HistoricalMemberV1": _member_schema(False)},
    )
    receipt_required = [
        "schema", "controller_identity_id", "capture_context_id",
        "archive_root_id", "initial_source_set_id", "final_source_set_id",
        "archive_object_set_id", "member_count", "fixture_count",
        "absence_count", "object_count", "payload_bytes_u64",
        "shared_lease_set_id", "cas_lock_anchor_id", "durability_steps",
        "result", "nonclaims", "capture_receipt_id",
    ]
    receipt = _closed_schema(
        "https://tetra.invalid/schema/v1/"
        "roadmap-historical-capture-receipt.v1",
        "Tetra roadmap HistoricalV1 durable capture receipt",
        receipt_required,
        {
            "schema": {"const": "tetra.roadmap.historical-capture-receipt.v1"},
            "controller_identity_id": _sha_schema(),
            "capture_context_id": _sha_schema(),
            "archive_root_id": _sha_schema(),
            "initial_source_set_id": _sha_schema(),
            "final_source_set_id": _sha_schema(),
            "archive_object_set_id": _sha_schema(),
            "member_count": {"const": 6},
            "fixture_count": {"const": 1},
            "absence_count": {"const": 0},
            "object_count": {"const": 7},
            "payload_bytes_u64": {
                "type": "integer", "minimum": 7, "maximum": 234881024,
            },
            "shared_lease_set_id": _sha_schema(),
            "cas_lock_anchor_id": _sha_schema(),
            "durability_steps": {"const": [
                "SOURCE_CAPTURE", "OBJECTS_DURABLE",
                "SOURCE_RECAPTURE_EQUAL", "RECEIPT_DURABLE",
            ]},
            "result": {"const": "PASS"},
            "nonclaims": {
                "type": "array", "minItems": 3, "uniqueItems": True,
                "items": {"type": "string"},
            },
            "capture_receipt_id": _sha_schema(),
        },
    )
    return {
        CURRENT_MANIFEST_SCHEMA_PATH: current,
        HISTORICAL_MANIFEST_SCHEMA_PATH: historical,
        CAPTURE_RECEIPT_SCHEMA_PATH: receipt,
    }


def _closure_schemas() -> dict[str, Any]:
    row = {"type": "object", "additionalProperties": False, "required": ["ordinal", "document_id", "resolved_ref_set_id", "retained_definition_set_id", "advanced_definition_set_id", "outgoing_document_count", "outgoing_document_ids", "member_closure_id"], "properties": {
        "ordinal": {"type": "integer", "minimum": 1}, "document_id": _sha_schema(), "resolved_ref_set_id": _sha_schema(),
        "retained_definition_set_id": _sha_schema(), "advanced_definition_set_id": _sha_schema(), "outgoing_document_count": {"type": "integer", "minimum": 0},
        "outgoing_document_ids": {"type": "array", "uniqueItems": True, "items": _sha_schema()}, "member_closure_id": _sha_schema(),
    }}
    closure = _closed_schema("https://tetra.invalid/schema/v1/roadmap-schema-closure.v1", "Tetra roadmap schema closure", ["schema", "document_count", "members", "schema_closure_id"], {
        "schema": {"const": "tetra.v1.roadmap.schema-closure.v1"}, "document_count": {"type": "integer", "minimum": 1, "maximum": 6},
        "members": {"type": "array", "minItems": 1, "maxItems": 6, "items": row}, "schema_closure_id": _sha_schema(),
    })
    reference = _closed_schema("https://tetra.invalid/schema/v1/roadmap-reference-resolution.v1", "Tetra roadmap reference-resolution golden", ["schema", "current_document_count", "historical_document_count", "current_rows", "historical_rows", "golden_id"], {
        "schema": {"const": "tetra.v1.roadmap.reference-resolution-golden.v1"}, "current_document_count": {"const": 6}, "historical_document_count": {"const": 6},
        "current_rows": {"type": "array", "minItems": 6, "maxItems": 6}, "historical_rows": {"type": "array", "minItems": 6, "maxItems": 6}, "golden_id": _sha_schema(),
    })
    definition = _closed_schema("https://tetra.invalid/schema/v1/roadmap-definition-set.v1", "Tetra roadmap definition-set golden", ["schema", "retained_rows", "advanced_rows", "retained_definition_set_id", "advanced_definition_set_id", "golden_id"], {
        "schema": {"const": "tetra.v1.roadmap.definition-sets-golden.v1"}, "retained_rows": {"type": "array"}, "advanced_rows": {"type": "array"},
        "retained_definition_set_id": _sha_schema(), "advanced_definition_set_id": _sha_schema(), "golden_id": _sha_schema(),
    })
    return {SCHEMA_CLOSURE_PATH: closure, REFERENCE_RESOLUTION_PATH: reference, DEFINITION_SET_PATH: definition}


def _cas_path(digest: str) -> str:
    return f"{CAS_PREFIX}/{digest[:2]}/{digest[2:]}.blob"


def _install_cas(root: Path, relative: str, payload: bytes) -> None:
    destination = root / relative
    destination.parent.mkdir(parents=True, exist_ok=True)
    if destination.exists():
        info = destination.lstat()
        if not stat.S_ISREG(info.st_mode) or stat.S_IMODE(info.st_mode) != 0o444 or destination.read_bytes() != payload:
            raise RuntimeError(f"foreign CAS object: {relative}")
        return
    fd, temporary = tempfile.mkstemp(prefix=".capture-", dir=destination.parent)
    try:
        os.write(fd, payload)
        os.fsync(fd)
        os.fchmod(fd, 0o444)
        os.close(fd)
        fd = -1
        try:
            os.link(temporary, destination)
        except FileExistsError:
            if destination.read_bytes() != payload:
                raise RuntimeError(f"concurrent foreign CAS object: {relative}")
        directory_fd = os.open(destination.parent, os.O_RDONLY | os.O_DIRECTORY)
        try:
            os.fsync(directory_fd)
        finally:
            os.close(directory_fd)
    finally:
        if fd >= 0:
            os.close(fd)
        try:
            os.unlink(temporary)
        except FileNotFoundError:
            pass


def _source_row(
    root: Path,
    path: str,
    ordinal: int,
    role: str,
    schema_identity: str,
) -> tuple[bytes, os.stat_result, dict[str, Any]]:
    source = root / path
    info = source.stat(follow_symlinks=False)
    if not stat.S_ISREG(info.st_mode):
        raise RuntimeError(f"historical source is not regular: {path}")
    payload = source.read_bytes()
    source_anchor_id = object_id(
        "tetra.roadmap.historical-source-anchor.v1",
        {"path": path, "device_u64": info.st_dev, "inode_u64": info.st_ino,
         "mode_u32": stat.S_IMODE(info.st_mode)},
    )
    observation = {
        "ordinal": ordinal,
        "role": role,
        "original_path": path,
        "schema_identity": schema_identity,
        "source_anchor_id": source_anchor_id,
        "source_mode_u32": stat.S_IMODE(info.st_mode),
        "payload_bytes_u64": len(payload),
        "payload_sha256": sha(payload),
    }
    observation["observation_id"] = object_id(
        "tetra.roadmap.historical-source-observation.v1", observation
    )
    return payload, info, observation


def _build(
    root: Path,
    lease: CaptureLeaseSet,
    fault: str = "NONE",
) -> dict[str, bytes]:
    outputs: dict[str, bytes] = {}
    outputs.update({path: _json_bytes(value) for path, value in _manifest_schemas().items()})
    outputs.update({path: _json_bytes(value) for path, value in _closure_schemas().items()})

    current_members = [schema_member(root, path, "v2") for path in CURRENT_MEMBER_PATHS]
    current_source_rows = [{"path": row["path"], "sha256": row["sha256"]} for row in current_members]
    semantic_payload = (root / CURRENT_SEMANTIC_PATH).read_bytes()
    semantic_value = strict_json(semantic_payload)
    semantic = {"path": CURRENT_SEMANTIC_PATH, "schema_identity": "tetra.v1.roadmap.json-resolution.v2", "bytes_u64": len(semantic_payload), "sha256": sha(semantic_payload), "semantic_id": object_id("tetra.roadmap.json-resolution-semantic-input.v2", semantic_value)}

    reference_current = [{"ordinal": index, "path": row["path"], "resolved_ref_set_id": row["resolved_ref_set_id"]} for index, row in enumerate(current_members, 1)]
    historical_schema_rows = [schema_member(root, path, "v1") for path in HISTORICAL_MEMBER_PATHS]
    reference_historical = [{"ordinal": index, "path": row["path"], "resolved_ref_set_id": row["resolved_ref_set_id"]} for index, row in enumerate(historical_schema_rows, 1)]
    reference_golden = {"schema": "tetra.v1.roadmap.reference-resolution-golden.v1", "current_document_count": 6, "historical_document_count": 6, "current_rows": reference_current, "historical_rows": reference_historical}
    reference_golden["golden_id"] = object_id("tetra.roadmap.reference-resolution-golden.v1", reference_golden)

    retained_rows = [{"path": row["path"], "definition_set_id": row["retained_definition_set_id"]} for row in current_members]
    advanced_rows = [{"path": row["path"], "definition_set_id": row["advanced_definition_set_id"]} for row in current_members]
    definition_golden = {"schema": "tetra.v1.roadmap.definition-sets-golden.v1", "retained_rows": retained_rows, "advanced_rows": advanced_rows,
        "retained_definition_set_id": object_id("tetra.roadmap.retained-definition-manifest.v1", retained_rows),
        "advanced_definition_set_id": object_id("tetra.roadmap.advanced-definition-manifest.v1", advanced_rows)}
    definition_golden["golden_id"] = object_id("tetra.roadmap.definition-sets-golden.v1", definition_golden)

    row_abi = {"schema": "tetra.v1.roadmap.row-abi-v1-to-v2-golden.v1", "predecessor_schema_digests": [{"path": row["path"], "sha256": row["sha256"]} for row in historical_schema_rows],
        "successor_schema_digests": current_source_rows, "ordered_definition_rows": retained_rows,
        "digest_vector_rows": [{"domain": "tetra.v1.roadmap.task-semantic.v1", "compatibility": "BYTE_IDENTICAL"}, {"domain": "tetra.v1.roadmap.proof-profile.v1", "compatibility": "BYTE_IDENTICAL"}],
        "compatibility_result": "PASS"}
    row_abi["golden_id"] = object_id("tetra.roadmap.row-abi-v1-to-v2-golden.v1", row_abi)
    advanced_abi = {"schema": "tetra.v1.roadmap.advanced-abi-v2-golden.v1", "rows": advanced_rows, "admitted_delta": "ONLY_P258_SECTIONS_13_1_THROUGH_13_5", "compatibility_result": "PASS"}
    advanced_abi["golden_id"] = object_id("tetra.roadmap.advanced-abi-v2-golden.v1", advanced_abi)

    outputs[REFERENCE_GOLDEN_PATH] = _json_bytes(reference_golden)
    outputs[DEFINITION_GOLDEN_PATH] = _json_bytes(definition_golden)
    outputs[ROW_ABI_GOLDEN_PATH] = _json_bytes(row_abi)
    outputs[ADVANCED_ABI_GOLDEN_PATH] = _json_bytes(advanced_abi)

    current = {"schema": "tetra.v1.roadmap.current-schema-store.v1", "mode": "CURRENT_V2", "generation": 2, "member_count": 6, "members": current_members,
        "json_resolution_semantic_input": semantic, "retained_definition_manifest_id": definition_golden["retained_definition_set_id"],
        "advanced_definition_manifest_id": definition_golden["advanced_definition_set_id"],
        "source_manifest_id": object_id("tetra.roadmap.current-source-manifest.v2", [*current_source_rows, {"path": semantic["path"], "sha256": semantic["sha256"]}]),
        "nonclaims": ["NO_V1_AGGREGATE_MEMBER", "NO_SCHEMA_GENERATION_INFERENCE", "NO_RELEASE_PROMOTION"], "store_id": ""}
    body = dict(current); body.pop("store_id")
    current["store_id"] = object_id("tetra.v1.roadmap.current-schema-store.v2", body)
    outputs[CURRENT_MANIFEST_PATH] = _json_bytes(current)

    capture_specs = [
        (index, "MEMBER", path, historical_schema_rows[index - 1]["schema_id"])
        for index, path in enumerate(HISTORICAL_MEMBER_PATHS, 1)
    ] + [(7, "FIXTURE", HISTORICAL_FIXTURE_PATH,
          "tetra.v1.roadmap.json-resolution.v1")]
    captures: list[tuple[str, bytes, os.stat_result, dict[str, Any]]] = []
    for ordinal, role, path, schema_identity in capture_specs:
        payload, info, observation = _source_row(
            root, path, ordinal, role, schema_identity
        )
        captures.append((path, payload, info, observation))
        _install_cas(root, _cas_path(sha(payload)), payload)
    lease.checkpoint("CAS durability")
    source_rows = [item[3] for item in captures]
    source_manifest_id = framed_set_id(
        "tetra.roadmap.historical-v1-source-set.v1", source_rows
    )
    cas_root_info = (root / CAS_PREFIX).stat(follow_symlinks=False)
    archive_root_anchor_id = object_id(
        "tetra.roadmap.historical-archive-root-anchor.v1",
        {"path": CAS_PREFIX, "device_u64": cas_root_info.st_dev,
         "inode_u64": cas_root_info.st_ino,
         "mode_u32": stat.S_IMODE(cas_root_info.st_mode)},
    )
    archive_root = {
        "schema": "tetra.roadmap.historical-archive-root.v1",
        "root_anchor_id": archive_root_anchor_id,
        "layout": "SHA256_SPLIT_2_62_V1",
        "object_prefix": CAS_PREFIX + "/",
        "object_mode_u32": 0o444,
        "cas_lock_anchor_id": lease.cas_lock_anchor_id(),
        "cas_lock_payload_sha256": sha(CAS_LOCK_BYTES),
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
    archive_root_id = object_id(
        "tetra.roadmap.historical-archive-root.v1", archive_root
    )
    archive_root["archive_root_id"] = archive_root_id
    object_rows = []
    for index, (path, payload, _, observation) in enumerate(captures, 1):
        cas_path = _cas_path(sha(payload))
        cas_info = (root / cas_path).stat(follow_symlinks=False)
        row = {
            "schema": "tetra.roadmap.historical-archive-object.v1",
            "ordinal": index,
            "role": "SCHEMA_MEMBER" if index <= 6 else "JSON_RESOLUTION_FIXTURE",
            "original_path": path,
            "source_observation_id": observation["observation_id"],
            "payload_bytes_u64": len(payload),
            "payload_sha256": sha(payload),
            "cas_path": cas_path,
            "cas_mode_u32": 0o444,
            "cas_anchor_id": object_id(
                "tetra.roadmap.historical-cas-object-anchor.v1",
                {"path": cas_path, "identity": _identity(cas_info)},
            ),
        }
        row["object_id"] = historical_archive_object_id(row)
        object_rows.append(row)
    archive_object_set_id = framed_set_id(
        "tetra.roadmap.historical-archive-object-set.v1", object_rows
    )
    controller_identity_id = object_id(
        "tetra.roadmap.historical-capture-controller-identity.v1",
        {"path": "scripts/release/v1_0/build-roadmap-schema-closure-v2.py",
         "sha256": sha(Path(__file__).read_bytes())},
    )
    capture_context_id = object_id(
        "tetra.roadmap.historical-capture-context.v1",
        {"source_inventory_id": source_manifest_id,
         "archive_root_id": archive_root_id,
         "shared_lease_set_id": lease.shared_lease_set_id(),
         "cas_lock_anchor_id": lease.cas_lock_anchor_id()},
    )
    capture_payload = {
        "schema": "tetra.roadmap.historical-capture-receipt.v1",
        "controller_identity_id": controller_identity_id,
        "capture_context_id": capture_context_id,
        "archive_root_id": archive_root_id,
        "initial_source_set_id": source_manifest_id,
        "final_source_set_id": source_manifest_id,
        "archive_object_set_id": archive_object_set_id,
        "member_count": 6,
        "fixture_count": 1,
        "absence_count": 0,
        "object_count": 7,
        "payload_bytes_u64": sum(len(item[1]) for item in captures),
        "shared_lease_set_id": lease.shared_lease_set_id(),
        "cas_lock_anchor_id": lease.cas_lock_anchor_id(),
        "durability_steps": [
            "SOURCE_CAPTURE", "OBJECTS_DURABLE", "SOURCE_RECAPTURE_EQUAL",
            "RECEIPT_DURABLE",
        ],
        "result": "PASS",
        "nonclaims": [
            "NO_LOCK_INFERENCE_FROM_RECEIPT",
            "NO_CURRENT_STORE_CONVERSION",
            "NO_RELEASE_PROMOTION",
        ],
    }
    capture_receipt_id = object_id(
        "tetra.roadmap.historical-capture-receipt.v1", capture_payload
    )
    capture_payload["capture_receipt_id"] = capture_receipt_id
    capture_receipt_bytes = _json_bytes(capture_payload)
    capture_receipt_raw_sha256 = sha(capture_receipt_bytes)
    outputs[CAPTURE_RECEIPT_PATH] = capture_receipt_bytes

    members = []
    for index, ((path, payload, _, observation), closure) in enumerate(zip(captures[:6], historical_schema_rows), 1):
        row = {"ordinal": index, "original_path": path, "schema_id": closure["schema_id"], "root_schema_identity": closure["root_schema_identity"],
            "source_observation_id": observation["observation_id"], "archive_object_id": object_rows[index - 1]["object_id"],
            "archive_object_path": _cas_path(sha(payload)), "payload_bytes_u64": len(payload), "payload_sha256": sha(payload), "capture_receipt_id": capture_receipt_id,
            "resolved_ref_set_id": closure["resolved_ref_set_id"], "retained_definition_set_id": closure["retained_definition_set_id"], "advanced_definition_set_id": closure["advanced_definition_set_id"]}
        row["member_id"] = object_id("tetra.roadmap.historical-member.v1", row)
        members.append(row)
    fixture_path, fixture_payload, _, fixture_observation = captures[6]
    fixture = {"ordinal": 1, "original_path": fixture_path, "schema_identity": "tetra.v1.roadmap.json-resolution.v1", "source_observation_id": fixture_observation["observation_id"],
        "archive_object_id": object_rows[6]["object_id"], "archive_object_path": _cas_path(sha(fixture_payload)),
        "payload_bytes_u64": len(fixture_payload), "payload_sha256": sha(fixture_payload), "capture_receipt_id": capture_receipt_id,
        "semantic_id": object_id("tetra.roadmap.historical-json-resolution-fixture.v1", strict_json(fixture_payload))}
    fixture["fixture_id"] = object_id("tetra.roadmap.historical-fixture.v1", fixture)
    member_set_id = framed_set_id("tetra.roadmap.historical-member-set.v1", members)
    fixture_set_id = framed_set_id("tetra.roadmap.historical-fixture-set.v1", [fixture])
    absence_set_id = framed_set_id("tetra.roadmap.historical-absence-set.v1", [])
    historical = {"schema": "tetra.v1.roadmap.historical-schema-store.v2", "mode": "HISTORICAL_V1", "generation": 1, "member_count": 6, "members": members,
        "fixture_count": 1, "fixtures": [fixture], "absence_count": 0, "absence_rows": [], "archive_root_id": archive_root_id,
        "source_manifest_id": source_manifest_id, "archive_object_set_id": archive_object_set_id, "member_set_id": member_set_id,
        "fixture_set_id": fixture_set_id, "absence_set_id": absence_set_id, "capture_receipt_id": capture_receipt_id,
        "capture_receipt_raw_sha256": capture_receipt_raw_sha256,
        "nonclaims": ["NO_MUTABLE_CANONICAL_REPLAY", "NO_CURRENT_STORE_CONVERSION", "NO_RELEASE_PROMOTION"], "store_id": ""}
    body = dict(historical); body.pop("store_id")
    historical["store_id"] = object_id("tetra.v1.roadmap.historical-schema-store.v2", body)
    outputs[HISTORICAL_MANIFEST_PATH] = _json_bytes(historical)

    if fault == "SOURCE_DRIFT_AFTER_CAPTURE":
        source = root / captures[0][0]
        source.write_bytes(captures[0][1] + b"\n")
    for path, payload, info, _ in captures:
        final = (root / path).stat(follow_symlinks=False)
        if (final.st_dev, final.st_ino, final.st_size) != (info.st_dev, info.st_ino, info.st_size) or (root / path).read_bytes() != payload:
            raise RuntimeError(f"historical source drift during capture: {path}")
    lease.checkpoint("source recapture")
    return outputs


def _write_atomic(path: Path, data: bytes) -> None:
    path.parent.mkdir(parents=True, exist_ok=True)
    fd, temporary = tempfile.mkstemp(prefix=f".{path.name}.", dir=path.parent)
    try:
        os.write(fd, data); os.fsync(fd); os.close(fd); fd = -1
        os.replace(temporary, path)
        directory_fd = os.open(path.parent, os.O_RDONLY | os.O_DIRECTORY)
        try: os.fsync(directory_fd)
        finally: os.close(directory_fd)
    finally:
        if fd >= 0: os.close(fd)
        try: os.unlink(temporary)
        except FileNotFoundError: pass


def _write_create_once(path: Path, data: bytes) -> None:
    path.parent.mkdir(parents=True, exist_ok=True)
    try:
        descriptor = os.open(
            path, os.O_WRONLY | os.O_CREAT | os.O_EXCL | os.O_NOFOLLOW, 0o444
        )
    except FileExistsError:
        if not path.is_file() or path.is_symlink() or path.read_bytes() != data:
            raise RuntimeError(f"foreign create-once artifact preserved: {path}")
        return
    try:
        os.write(descriptor, data)
        os.fsync(descriptor)
    finally:
        os.close(descriptor)
    parent_fd = os.open(path.parent, os.O_RDONLY | os.O_DIRECTORY)
    try:
        os.fsync(parent_fd)
    finally:
        os.close(parent_fd)


def main() -> int:
    parser = argparse.ArgumentParser()
    parser.add_argument("--root", type=Path, default=Path(__file__).resolve().parents[3])
    mode = parser.add_mutually_exclusive_group(required=True)
    mode.add_argument("--write", action="store_true")
    mode.add_argument("--check", action="store_true")
    parser.add_argument(
        "--fault",
        choices=("NONE", "EARLY_RELEASE", "SOURCE_DRIFT_AFTER_CAPTURE"),
        default="NONE",
        help=argparse.SUPPRESS,
    )
    args = parser.parse_args()
    root = args.root.resolve(strict=True)
    with _capture_leases(root) as lease:
        outputs = _build(root, lease, args.fault)
        if args.fault == "EARLY_RELEASE":
            lease.release_repository_early_for_test()
        lease.checkpoint("capture receipt publication")
        if args.write:
            for relative, data in outputs.items():
                if relative in {CAPTURE_RECEIPT_PATH, HISTORICAL_MANIFEST_PATH}:
                    continue
                _write_atomic(root / relative, data)
            _write_create_once(root / CAPTURE_RECEIPT_PATH, outputs[CAPTURE_RECEIPT_PATH])
            lease.checkpoint("capture receipt durability")
            _write_atomic(root / HISTORICAL_MANIFEST_PATH, outputs[HISTORICAL_MANIFEST_PATH])
            lease.checkpoint("historical manifest durability")
        else:
            mismatches = [
                relative for relative, data in outputs.items()
                if not (root / relative).is_file()
                or (root / relative).read_bytes() != data
            ]
            if mismatches:
                raise SystemExit(
                    "schema-store outputs stale: " + ", ".join(mismatches)
                )
        root_fd = os.open(root, os.O_RDONLY | os.O_DIRECTORY)
        try:
            current_raw = (root / CURRENT_MANIFEST_PATH).read_bytes()
            current_store_id = json.loads(current_raw)["store_id"]
            load_current_roadmap_schema_store_v2(
                root_fd, current_raw, sha(current_raw), current_store_id
            )
            historical_raw = (root / HISTORICAL_MANIFEST_PATH).read_bytes()
            historical_store_id = json.loads(historical_raw)["store_id"]
            load_historical_roadmap_schema_store_v1(
                root_fd, historical_raw, sha(historical_raw), historical_store_id
            )
        finally:
            os.close(root_fd)
    print(f"PASS current_members=6 historical_members=6 fixtures=1 outputs={len(outputs)}")
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
