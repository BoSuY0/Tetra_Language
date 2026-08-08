#!/usr/bin/env python3
"""P425 anonymous-publication successor for HistoricalV1 schema capture."""

from __future__ import annotations

import argparse
import ctypes
import errno
import importlib.util
import json
import os
from pathlib import Path
import stat
import sys
from typing import Any

HERE = Path(__file__).resolve().parent
sys.path.insert(0, str(HERE))
import roadmap_schema_stores_v2 as stores  # noqa: E402


def _load_p422():
    path = HERE / "build-roadmap-schema-closure-v2.py"
    spec = importlib.util.spec_from_file_location("p422_preserved_lease", path)
    if spec is None or spec.loader is None:
        raise RuntimeError("cannot load preserved P422 lease implementation")
    module = importlib.util.module_from_spec(spec)
    sys.modules[spec.name] = module
    spec.loader.exec_module(module)
    return module


P422 = _load_p422()
RECEIPT_PATH = (
    "docs/contracts/release/archive/"
    "v1-roadmap-historical-capture-receipt.v2.json"
)
RECEIPT_SCHEMA_PATH = RECEIPT_PATH.replace(".json", ".schema.json")
MANIFEST_PATH = (
    "docs/contracts/release/archive/"
    "v1-roadmap-historical-schema-store.v3.json"
)
MANIFEST_SCHEMA_PATH = MANIFEST_PATH.replace(".json", ".schema.json")
CURRENT_RESULT_SCHEMA_PATH = (
    "docs/contracts/release/"
    "v1-roadmap-current-validation-result.v1.schema.json"
)
HISTORICAL_RESULT_SCHEMA_PATH = (
    "docs/contracts/release/"
    "v1-roadmap-historical-replay-result.v1.schema.json"
)
FAILED_RECEIPT_PATH = (
    "docs/contracts/release/archive/"
    "v1-roadmap-historical-capture-receipt.v1.json"
)
FAILED_MANIFEST_PATH = (
    "docs/contracts/release/archive/"
    "v1-roadmap-historical-schema-store.v2.json"
)
EXPECTED_FAILED_RECEIPT_SHA = (
    "ecf788b4a55d767f283acefa5447bb3198238b3a10e853a0122a6c808e14c398"
)
EXPECTED_FAILED_MANIFEST_SHA = (
    "26b77b733f73d948be64e7a2486806780a8da11bd5a4fa129f94325fa0fdedcd"
)
SOURCE_MODE = 0o644
OBJECT_MODE = 0o444
AT_EMPTY_PATH = 0x1000
LIBC = ctypes.CDLL(None, use_errno=True)


def _json_bytes(value: Any) -> bytes:
    return (json.dumps(value, ensure_ascii=False, indent=2) + "\n").encode()


def _failed_candidate_digests(root: Path) -> tuple[str, str]:
    return (
        stores.sha((root / FAILED_RECEIPT_PATH).read_bytes()),
        stores.sha((root / FAILED_MANIFEST_PATH).read_bytes()),
    )


def _require_failed_candidates(root: Path) -> None:
    observed = _failed_candidate_digests(root)
    expected = (EXPECTED_FAILED_RECEIPT_SHA, EXPECTED_FAILED_MANIFEST_SHA)
    if observed != expected:
        raise RuntimeError(
            f"failed-candidate preservation mismatch: {observed} != {expected}"
        )


def _verify_existing(path: Path, payload: bytes, mode: int) -> None:
    info = path.lstat()
    if (
        not stat.S_ISREG(info.st_mode)
        or stat.S_IMODE(info.st_mode) != mode
        or os.listxattr(path, follow_symlinks=False)
        or path.read_bytes() != payload
    ):
        raise RuntimeError(f"foreign create-once object preserved: {path}")


def _anonymous_publish(path: Path, payload: bytes, mode: int) -> str:
    """Publish one unnamed inode using O_TMPFILE and linkat(AT_EMPTY_PATH)."""
    path.parent.mkdir(parents=True, exist_ok=True)
    if path.exists() or path.is_symlink():
        _verify_existing(path, payload, mode)
        return "EEXIST_EQUAL"
    parent_fd = os.open(path.parent, os.O_RDONLY | os.O_DIRECTORY | os.O_CLOEXEC)
    anonymous_fd = -1
    try:
        anonymous_fd = os.open(
            path.parent,
            os.O_TMPFILE | os.O_RDWR | os.O_CLOEXEC,
            mode,
        )
        os.fchmod(anonymous_fd, mode)
        offset = 0
        while offset < len(payload):
            written = os.write(anonymous_fd, payload[offset:])
            if written <= 0:
                raise RuntimeError("anonymous publication write made no progress")
            offset += written
        os.lseek(anonymous_fd, 0, os.SEEK_SET)
        captured = bytearray()
        while len(captured) < len(payload) + 1:
            chunk = os.read(anonymous_fd, min(1024 * 1024, len(payload) + 1))
            if not chunk:
                break
            captured.extend(chunk)
        if bytes(captured) != payload:
            raise RuntimeError("anonymous inode rehash bytes differ")
        os.fsync(anonymous_fd)
        result = LIBC.linkat(
            anonymous_fd,
            ctypes.c_char_p(b""),
            parent_fd,
            ctypes.c_char_p(path.name.encode()),
            AT_EMPTY_PATH,
        )
        if result != 0:
            error = ctypes.get_errno()
            if error != errno.EEXIST:
                raise OSError(error, os.strerror(error), str(path))
            _verify_existing(path, payload, mode)
            outcome = "EEXIST_EQUAL"
        else:
            outcome = "LINKED_NEW"
        os.fsync(parent_fd)
        _verify_existing(path, payload, mode)
        return outcome
    finally:
        if anonymous_fd >= 0:
            os.close(anonymous_fd)
        os.close(parent_fd)


def _anchor(path: Path, relative: str, domain: str) -> str:
    info = path.stat(follow_symlinks=False)
    return stores.object_id(
        domain,
        {
            "path": relative,
            "device_u64": info.st_dev,
            "inode_u64": info.st_ino,
            "mode_u32": stat.S_IMODE(info.st_mode),
        },
    )


def _capture_sources(root: Path) -> list[dict[str, Any]]:
    paths = [*stores.HISTORICAL_MEMBER_PATHS, stores.HISTORICAL_FIXTURE_PATH]
    rows: list[dict[str, Any]] = []
    for ordinal, relative in enumerate(paths, 1):
        path = root / relative
        info = path.lstat()
        if (
            not stat.S_ISREG(info.st_mode)
            or stat.S_IMODE(info.st_mode) != SOURCE_MODE
            or os.listxattr(path, follow_symlinks=False)
        ):
            raise RuntimeError(f"historical source mode/type/xattr mismatch: {relative}")
        payload = path.read_bytes()
        if not payload or len(payload) > 33554432:
            raise RuntimeError(f"historical source size invalid: {relative}")
        document = stores.strict_json(payload)
        schema_identity = (
            document.get("$id") if ordinal <= 6 else document.get("schema")
        )
        row = {
            "ordinal": ordinal,
            "role": "MEMBER" if ordinal <= 6 else "FIXTURE",
            "original_path": relative,
            "schema_identity": schema_identity,
            "source_anchor_id": _anchor(
                path, relative, "tetra.roadmap.historical-source-anchor.v1"
            ),
            "source_mode_u32": SOURCE_MODE,
            "payload_bytes_u64": len(payload),
            "payload_sha256": stores.sha(payload),
        }
        row["observation_id"] = stores.object_id(
            "tetra.roadmap.historical-source-observation.v1", row
        )
        row["_payload"] = payload
        rows.append(row)
    return rows


def _public_row(row: dict[str, Any]) -> dict[str, Any]:
    return {key: value for key, value in row.items() if not key.startswith("_")}


def _schemas() -> dict[str, bytes]:
    sha_schema = {"type": "string", "pattern": "^[0-9a-f]{64}$"}
    receipt_keys = [
        "schema", "candidate_generation", "predecessor_capture_receipt_id",
        "controller_identity_id", "capture_context_id", "archive_root_id",
        "initial_source_set_id", "final_source_set_id",
        "archive_object_set_id", "member_count", "fixture_count",
        "absence_count", "object_count", "payload_bytes_u64",
        "source_mode_profile_id", "shared_lease_set_id", "cas_lock_anchor_id",
        "durability_steps", "result", "nonclaims", "capture_receipt_id",
    ]
    receipt = P422._closed_schema(
        "https://tetra.invalid/schema/v1/"
        "roadmap-historical-capture-receipt.v2",
        "Tetra HistoricalV1 anonymous-publication capture receipt v2",
        receipt_keys,
        {
            "schema": {"const": "tetra.roadmap.historical-capture-receipt.v2"},
            "candidate_generation": {"const": 2},
            "predecessor_capture_receipt_id": sha_schema,
            "controller_identity_id": sha_schema,
            "capture_context_id": sha_schema,
            "archive_root_id": sha_schema,
            "initial_source_set_id": sha_schema,
            "final_source_set_id": sha_schema,
            "archive_object_set_id": sha_schema,
            "member_count": {"const": 6},
            "fixture_count": {"const": 1},
            "absence_count": {"const": 0},
            "object_count": {"const": 7},
            "payload_bytes_u64": {
                "type": "integer", "minimum": 7, "maximum": 234881024,
            },
            "source_mode_profile_id": sha_schema,
            "shared_lease_set_id": sha_schema,
            "cas_lock_anchor_id": sha_schema,
            "durability_steps": {"const": [
                "SOURCE_CAPTURE", "OBJECTS_DURABLE",
                "SOURCE_RECAPTURE_EQUAL", "RECEIPT_DURABLE",
            ]},
            "result": {"const": "PASS"},
            "nonclaims": {
                "type": "array", "minItems": 4, "uniqueItems": True,
                "items": {"type": "string"},
            },
            "capture_receipt_id": sha_schema,
        },
    )
    current_result_keys = [
        "schema", "current_store_id", "aggregate_schema_id", "instance_path",
        "instance_sha256", "validated_semantic_id", "result",
        "promotion_eligible", "seal_eligible", "result_id",
    ]
    current_result = P422._closed_schema(
        "https://tetra.invalid/schema/v1/roadmap-current-validation-result.v1",
        "Tetra CurrentV2 validation result v1",
        current_result_keys,
        {
            "schema": {"const": "tetra.v1.roadmap.current-validation-result.v1"},
            "current_store_id": sha_schema,
            "aggregate_schema_id": {"type": "string", "minLength": 1},
            "instance_path": {"type": "string", "minLength": 1},
            "instance_sha256": sha_schema,
            "validated_semantic_id": sha_schema,
            "result": {"const": "PASS"},
            "promotion_eligible": {"const": True},
            "seal_eligible": {"const": True},
            "result_id": sha_schema,
        },
    )
    historical_result_keys = [
        "schema", "historical_store_id", "archive_object_id", "original_path",
        "instance_sha256", "aggregate_schema_id", "replay_result",
        "diagnostic_set_sha256", "promotion_eligible", "seal_eligible",
        "result_id",
    ]
    historical_result = P422._closed_schema(
        "https://tetra.invalid/schema/v1/roadmap-historical-replay-result.v1",
        "Tetra HistoricalV1 replay result v1",
        historical_result_keys,
        {
            "schema": {"const": "tetra.v1.roadmap.historical-replay-result.v1"},
            "historical_store_id": sha_schema,
            "archive_object_id": sha_schema,
            "original_path": {"type": "string", "minLength": 1},
            "instance_sha256": sha_schema,
            "aggregate_schema_id": {"type": "string", "minLength": 1},
            "replay_result": {"const": "PASS"},
            "diagnostic_set_sha256": sha_schema,
            "promotion_eligible": {"const": False},
            "seal_eligible": {"const": False},
            "result_id": sha_schema,
        },
    )
    return {
        RECEIPT_SCHEMA_PATH: _json_bytes(receipt),
        CURRENT_RESULT_SCHEMA_PATH: _json_bytes(current_result),
        HISTORICAL_RESULT_SCHEMA_PATH: _json_bytes(historical_result),
    }


def _manifest_schema() -> bytes:
    base = json.loads(
        (Path(__file__).resolve().parents[3] /
         "docs/contracts/release/archive/"
         "v1-roadmap-historical-schema-store.v2.schema.json").read_text()
    )
    base["$id"] = (
        "https://tetra.invalid/schema/v1/roadmap-historical-schema-store.v3"
    )
    base["title"] = "Tetra roadmap immutable HistoricalV1 schema store v3"
    base["properties"]["schema"]["const"] = (
        "tetra.v1.roadmap.historical-schema-store.v3"
    )
    base["required"].insert(-2, "capture_receipt_schema")
    base["required"].insert(-2, "failed_candidate_receipt_sha256")
    base["required"].insert(-2, "failed_candidate_manifest_sha256")
    base["properties"]["capture_receipt_schema"] = {
        "const": "tetra.roadmap.historical-capture-receipt.v2"
    }
    base["properties"]["failed_candidate_receipt_sha256"] = {
        "const": EXPECTED_FAILED_RECEIPT_SHA
    }
    base["properties"]["failed_candidate_manifest_sha256"] = {
        "const": EXPECTED_FAILED_MANIFEST_SHA
    }
    return _json_bytes(base)


def _build(root: Path, lease) -> tuple[dict[str, bytes], dict[str, Any]]:
    _require_failed_candidates(root)
    initial = _capture_sources(root)
    source_rows = [_public_row(row) for row in initial]
    source_set_id = stores.framed_set_id(
        "tetra.roadmap.historical-v1-source-set.v1", source_rows
    )
    source_mode_profile_id = stores.object_id(
        "tetra.roadmap.historical-source-mode-profile.v1",
        {"required_mode_u32": SOURCE_MODE, "source_count": 7},
    )
    cas_root = root / stores.CAS_PREFIX
    cas_root.mkdir(parents=True, exist_ok=True)
    archive_root_anchor_id = _anchor(
        cas_root, stores.CAS_PREFIX,
        "tetra.roadmap.historical-archive-root-anchor.v1",
    )
    archive_root = {
        "schema": "tetra.roadmap.historical-archive-root.v1",
        "root_anchor_id": archive_root_anchor_id,
        "layout": "SHA256_SPLIT_2_62_V1",
        "object_prefix": stores.CAS_PREFIX + "/",
        "object_mode_u32": OBJECT_MODE,
        "cas_lock_anchor_id": lease.cas_lock_anchor_id(),
        "cas_lock_payload_sha256": stores.sha(P422.CAS_LOCK_BYTES),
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
    archive_root_id = stores.object_id(
        "tetra.roadmap.historical-archive-root.v1", archive_root
    )
    archive_root["archive_root_id"] = archive_root_id
    object_rows = []
    outcomes = []
    for row in initial:
        digest = row["payload_sha256"]
        relative = f"{stores.CAS_PREFIX}/{digest[:2]}/{digest[2:]}.blob"
        outcome = _anonymous_publish(root / relative, row["_payload"], OBJECT_MODE)
        outcomes.append(outcome)
        object_row = {
            "schema": "tetra.roadmap.historical-archive-object.v1",
            "ordinal": row["ordinal"],
            "role": "SCHEMA_MEMBER" if row["ordinal"] <= 6 else "JSON_RESOLUTION_FIXTURE",
            "original_path": row["original_path"],
            "source_observation_id": row["observation_id"],
            "payload_bytes_u64": row["payload_bytes_u64"],
            "payload_sha256": digest,
            "cas_path": relative,
            "cas_mode_u32": OBJECT_MODE,
            "cas_anchor_id": _anchor(
                root / relative, relative,
                "tetra.roadmap.historical-cas-object-anchor.v1",
            ),
        }
        object_row["object_id"] = stores.historical_archive_object_id(object_row)
        object_rows.append(object_row)
    lease.checkpoint("v3 CAS durability")
    final = _capture_sources(root)
    if [_public_row(row) for row in final] != source_rows:
        raise RuntimeError("v3 historical source recapture differs")
    lease.checkpoint("v3 source recapture")
    object_set_id = stores.framed_set_id(
        "tetra.roadmap.historical-archive-object-set.v1", object_rows
    )
    old_receipt = json.loads((root / FAILED_RECEIPT_PATH).read_text())
    controller_identity_id = stores.object_id(
        "tetra.roadmap.historical-capture-controller-identity.v2",
        {
            "path": "scripts/release/v1_0/build-roadmap-schema-closure-v3.py",
            "sha256": stores.sha(Path(__file__).read_bytes()),
            "lease_dependency_sha256": stores.sha(
                (HERE / "build-roadmap-schema-closure-v2.py").read_bytes()
            ),
        },
    )
    context_id = stores.object_id(
        "tetra.roadmap.historical-capture-context.v2",
        {
            "source_set_id": source_set_id,
            "source_mode_profile_id": source_mode_profile_id,
            "archive_root_id": archive_root_id,
            "shared_lease_set_id": lease.shared_lease_set_id(),
            "cas_lock_anchor_id": lease.cas_lock_anchor_id(),
        },
    )
    receipt = {
        "schema": "tetra.roadmap.historical-capture-receipt.v2",
        "candidate_generation": 2,
        "predecessor_capture_receipt_id": old_receipt["capture_receipt_id"],
        "controller_identity_id": controller_identity_id,
        "capture_context_id": context_id,
        "archive_root_id": archive_root_id,
        "initial_source_set_id": source_set_id,
        "final_source_set_id": source_set_id,
        "archive_object_set_id": object_set_id,
        "member_count": 6,
        "fixture_count": 1,
        "absence_count": 0,
        "object_count": 7,
        "payload_bytes_u64": sum(row["payload_bytes_u64"] for row in source_rows),
        "source_mode_profile_id": source_mode_profile_id,
        "shared_lease_set_id": lease.shared_lease_set_id(),
        "cas_lock_anchor_id": lease.cas_lock_anchor_id(),
        "durability_steps": [
            "SOURCE_CAPTURE", "OBJECTS_DURABLE", "SOURCE_RECAPTURE_EQUAL",
            "RECEIPT_DURABLE",
        ],
        "result": "PASS",
        "nonclaims": [
            "FAILED_V1_RECEIPT_IS_NON_AUTHORITATIVE",
            "FAILED_V2_MANIFEST_IS_NON_AUTHORITATIVE",
            "NO_CURRENT_STORE_CONVERSION",
            "NO_RELEASE_PROMOTION",
        ],
    }
    receipt["capture_receipt_id"] = stores.object_id(
        "tetra.roadmap.historical-capture-receipt.v2", receipt
    )
    receipt_bytes = _json_bytes(receipt)
    schema_outputs = _schemas()
    schema_outputs[MANIFEST_SCHEMA_PATH] = _manifest_schema()
    for relative, payload in schema_outputs.items():
        _anonymous_publish(root / relative, payload, SOURCE_MODE)
    _anonymous_publish(root / RECEIPT_PATH, receipt_bytes, OBJECT_MODE)
    lease.checkpoint("v2 receipt durability")

    members = []
    closures = [
        stores.schema_member(root, path, "v1")
        for path in stores.HISTORICAL_MEMBER_PATHS
    ]
    for index, (source, closure, archive) in enumerate(
        zip(source_rows[:6], closures, object_rows[:6]), 1
    ):
        member = {
            "ordinal": index,
            "original_path": source["original_path"],
            "schema_id": closure["schema_id"],
            "root_schema_identity": closure["root_schema_identity"],
            "source_observation_id": source["observation_id"],
            "archive_object_id": archive["object_id"],
            "archive_object_path": archive["cas_path"],
            "payload_bytes_u64": source["payload_bytes_u64"],
            "payload_sha256": source["payload_sha256"],
            "capture_receipt_id": receipt["capture_receipt_id"],
            "resolved_ref_set_id": closure["resolved_ref_set_id"],
            "retained_definition_set_id": closure["retained_definition_set_id"],
            "advanced_definition_set_id": closure["advanced_definition_set_id"],
        }
        member["member_id"] = stores.object_id(
            "tetra.roadmap.historical-member.v1", member
        )
        members.append(member)
    source = source_rows[6]
    archive = object_rows[6]
    fixture = {
        "ordinal": 1,
        "original_path": source["original_path"],
        "schema_identity": source["schema_identity"],
        "source_observation_id": source["observation_id"],
        "archive_object_id": archive["object_id"],
        "archive_object_path": archive["cas_path"],
        "payload_bytes_u64": source["payload_bytes_u64"],
        "payload_sha256": source["payload_sha256"],
        "capture_receipt_id": receipt["capture_receipt_id"],
        "semantic_id": stores.object_id(
            "tetra.roadmap.historical-json-resolution-fixture.v1",
            stores.strict_json(initial[6]["_payload"]),
        ),
    }
    fixture["fixture_id"] = stores.object_id(
        "tetra.roadmap.historical-fixture.v1", fixture
    )
    manifest = {
        "schema": "tetra.v1.roadmap.historical-schema-store.v3",
        "mode": "HISTORICAL_V1",
        "generation": 1,
        "member_count": 6,
        "members": members,
        "fixture_count": 1,
        "fixtures": [fixture],
        "absence_count": 0,
        "absence_rows": [],
        "archive_root_id": archive_root_id,
        "source_manifest_id": source_set_id,
        "archive_object_set_id": object_set_id,
        "member_set_id": stores.framed_set_id(
            "tetra.roadmap.historical-member-set.v1", members
        ),
        "fixture_set_id": stores.framed_set_id(
            "tetra.roadmap.historical-fixture-set.v1", [fixture]
        ),
        "absence_set_id": stores.framed_set_id(
            "tetra.roadmap.historical-absence-set.v1", []
        ),
        "capture_receipt_id": receipt["capture_receipt_id"],
        "capture_receipt_raw_sha256": stores.sha(receipt_bytes),
        "capture_receipt_schema": receipt["schema"],
        "failed_candidate_receipt_sha256": EXPECTED_FAILED_RECEIPT_SHA,
        "failed_candidate_manifest_sha256": EXPECTED_FAILED_MANIFEST_SHA,
        "nonclaims": [
            "NO_MUTABLE_CANONICAL_REPLAY",
            "NO_CURRENT_STORE_CONVERSION",
            "NO_RELEASE_PROMOTION",
        ],
    }
    manifest["store_id"] = stores.object_id(
        "tetra.v1.roadmap.historical-schema-store.v3", manifest
    )
    manifest_bytes = _json_bytes(manifest)
    _anonymous_publish(root / MANIFEST_PATH, manifest_bytes, OBJECT_MODE)
    lease.checkpoint("v3 historical manifest durability")
    _require_failed_candidates(root)
    return {
        **schema_outputs,
        RECEIPT_PATH: receipt_bytes,
        MANIFEST_PATH: manifest_bytes,
    }, {"cas_outcomes": outcomes, "source_mode_profile_id": source_mode_profile_id}


def main() -> int:
    parser = argparse.ArgumentParser()
    parser.add_argument("--root", type=Path, default=Path(__file__).resolve().parents[3])
    parser.add_argument("--write", action="store_true")
    parser.add_argument("--check", action="store_true")
    args = parser.parse_args()
    if args.write == args.check:
        raise SystemExit("select exactly one of --write or --check")
    root = args.root.resolve(strict=True)
    with P422._capture_leases(root) as lease:
        outputs, evidence = _build(root, lease)
        if args.check:
            stale = [
                relative for relative, payload in outputs.items()
                if not (root / relative).is_file()
                or (root / relative).read_bytes() != payload
            ]
            if stale:
                raise SystemExit("v3 successor outputs stale: " + ", ".join(stale))
    print(
        "PASS receipt_v2=1 manifest_v3=1 sources=7 mode=0644 "
        f"cas={','.join(evidence['cas_outcomes'])}"
    )
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
