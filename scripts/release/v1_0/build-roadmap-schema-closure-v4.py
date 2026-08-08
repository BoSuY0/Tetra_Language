#!/usr/bin/env python3
"""P428 transitive-source-bound HistoricalV1 capture successor."""

from __future__ import annotations

import argparse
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


def _load_module(name: str, path: Path):
    spec = importlib.util.spec_from_file_location(name, path)
    if spec is None or spec.loader is None:
        raise RuntimeError(f"cannot load controller dependency {path}")
    module = importlib.util.module_from_spec(spec)
    sys.modules[spec.name] = module
    spec.loader.exec_module(module)
    return module


BASE = _load_module(
    "p425_preserved_capture_candidate",
    HERE / "build-roadmap-schema-closure-v3.py",
)
P422 = BASE.P422

RECEIPT_PATH = (
    "docs/contracts/release/archive/"
    "v1-roadmap-historical-capture-receipt.v3.json"
)
RECEIPT_SCHEMA_PATH = RECEIPT_PATH.replace(".json", ".schema.json")
MANIFEST_PATH = (
    "docs/contracts/release/archive/"
    "v1-roadmap-historical-schema-store.v4.json"
)
MANIFEST_SCHEMA_PATH = MANIFEST_PATH.replace(".json", ".schema.json")
FAILED_RECEIPT_PATH = BASE.RECEIPT_PATH
FAILED_MANIFEST_PATH = BASE.MANIFEST_PATH
EXPECTED_FAILED_RECEIPT_SHA = (
    "c39900d20a186db74361210e803103ac04e08ff7cb2973011c9b9ed34b53e522"
)
EXPECTED_FAILED_MANIFEST_SHA = (
    "36f91061b0fb0d35f74f3b8f74d7cc1a0347dc51d9e95afe44e2392547aeb2fb"
)
CONTROLLER_SOURCES = (
    (
        "ENTRYPOINT",
        "scripts/release/v1_0/build-roadmap-schema-closure-v4.py",
    ),
    (
        "CAPTURE_PREDECESSOR",
        "scripts/release/v1_0/build-roadmap-schema-closure-v3.py",
    ),
    (
        "SCHEMA_STORE_HELPER",
        "scripts/release/v1_0/roadmap_schema_stores_v2.py",
    ),
    (
        "LEASE_HELPER",
        "scripts/release/v1_0/build-roadmap-schema-closure-v2.py",
    ),
)


def _json_bytes(value: Any) -> bytes:
    return (json.dumps(value, ensure_ascii=False, indent=2) + "\n").encode()


def _require_failed_candidates(root: Path) -> None:
    observed = (
        stores.sha((root / FAILED_RECEIPT_PATH).read_bytes()),
        stores.sha((root / FAILED_MANIFEST_PATH).read_bytes()),
    )
    expected = (EXPECTED_FAILED_RECEIPT_SHA, EXPECTED_FAILED_MANIFEST_SHA)
    if observed != expected:
        raise RuntimeError(
            f"immediate failed-candidate preservation mismatch: {observed} != {expected}"
        )


def _controller_source_rows(root: Path) -> list[dict[str, Any]]:
    rows: list[dict[str, Any]] = []
    for ordinal, (role, relative) in enumerate(CONTROLLER_SOURCES, 1):
        path = root / relative
        descriptor = os.open(path, os.O_RDONLY | os.O_NOFOLLOW | os.O_CLOEXEC)
        try:
            before = os.fstat(descriptor)
            if (
                not stat.S_ISREG(before.st_mode)
                or stat.S_IMODE(before.st_mode) != 0o644
                or os.listxattr(descriptor)
                or before.st_size <= 0
                or before.st_size > 8 * 1024 * 1024
            ):
                raise RuntimeError(
                    f"controller source mode/type/xattr mismatch: {relative}"
                )
            payload = bytearray()
            while len(payload) <= 8 * 1024 * 1024:
                chunk = os.read(descriptor, min(1024 * 1024, 8 * 1024 * 1024 + 1))
                if not chunk:
                    break
                payload.extend(chunk)
            after = os.fstat(descriptor)
            identity_before = (
                before.st_dev, before.st_ino, before.st_mode, before.st_size,
            )
            identity_after = (
                after.st_dev, after.st_ino, after.st_mode, after.st_size,
            )
            if identity_before != identity_after or len(payload) != before.st_size:
                raise RuntimeError(f"controller source changed during read: {relative}")
        finally:
            os.close(descriptor)
        rows.append({
            "schema": "tetra.roadmap.historical-capture-controller-source.v1",
            "ordinal": ordinal,
            "role": role,
            "path": relative,
            "mode_u32": 0o644,
            "bytes_u64": len(payload),
            "sha256": stores.sha(bytes(payload)),
        })
    return rows


def _controller_source_set_id(rows: list[dict[str, Any]]) -> str:
    return stores.framed_set_id(
        "tetra.roadmap.historical-capture-controller-source-set.v1", rows
    )


def _controller_identity_id(rows: list[dict[str, Any]]) -> str:
    source_set_id = _controller_source_set_id(rows)
    return stores.object_id(
        "tetra.roadmap.historical-capture-controller-identity.v3",
        {
            "entrypoint_path": rows[0]["path"],
            "entrypoint_sha256": rows[0]["sha256"],
            "controller_source_set_id": source_set_id,
        },
    )


def _receipt_schema() -> bytes:
    sha_schema = {"type": "string", "pattern": "^[0-9a-f]{64}$"}
    keys = [
        "schema", "candidate_generation", "predecessor_capture_receipt_id",
        "predecessor_capture_receipt_raw_sha256",
        "failed_candidate_manifest_raw_sha256", "controller_identity_id",
        "initial_controller_source_set_id", "final_controller_source_set_id",
        "capture_context_id", "archive_root_id", "initial_source_set_id",
        "final_source_set_id", "archive_object_set_id", "member_count",
        "fixture_count", "absence_count", "object_count", "payload_bytes_u64",
        "source_mode_profile_id", "shared_lease_set_id", "cas_lock_anchor_id",
        "durability_steps", "result", "nonclaims", "capture_receipt_id",
    ]
    return _json_bytes(P422._closed_schema(
        "https://tetra.invalid/schema/v1/"
        "roadmap-historical-capture-receipt.v3",
        "Tetra HistoricalV1 transitive-bound capture receipt v3",
        keys,
        {
            "schema": {"const": "tetra.roadmap.historical-capture-receipt.v3"},
            "candidate_generation": {"const": 3},
            "predecessor_capture_receipt_id": sha_schema,
            "predecessor_capture_receipt_raw_sha256": {
                "const": EXPECTED_FAILED_RECEIPT_SHA,
            },
            "failed_candidate_manifest_raw_sha256": {
                "const": EXPECTED_FAILED_MANIFEST_SHA,
            },
            "controller_identity_id": sha_schema,
            "initial_controller_source_set_id": sha_schema,
            "final_controller_source_set_id": sha_schema,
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
                "CONTROLLER_SOURCE_CAPTURE", "SOURCE_CAPTURE",
                "OBJECTS_DURABLE", "SOURCE_RECAPTURE_EQUAL",
                "CONTROLLER_SOURCE_RECAPTURE_EQUAL", "RECEIPT_DURABLE",
            ]},
            "result": {"const": "PASS"},
            "nonclaims": {
                "const": [
                    "FAILED_V2_RECEIPT_IS_NON_AUTHORITATIVE",
                    "FAILED_V3_MANIFEST_IS_NON_AUTHORITATIVE",
                    "NO_CURRENT_STORE_CONVERSION",
                    "NO_RELEASE_PROMOTION",
                ],
            },
            "capture_receipt_id": sha_schema,
        },
    ))


def _manifest_schema(root: Path) -> bytes:
    base = json.loads(
        (root / "docs/contracts/release/archive/"
         "v1-roadmap-historical-schema-store.v3.schema.json").read_text()
    )
    base["$id"] = (
        "https://tetra.invalid/schema/v1/roadmap-historical-schema-store.v4"
    )
    base["title"] = "Tetra roadmap immutable HistoricalV1 schema store v4"
    base["properties"]["schema"]["const"] = (
        "tetra.v1.roadmap.historical-schema-store.v4"
    )
    insertion = base["required"].index("nonclaims")
    base["required"].insert(insertion, "controller_source_set_id")
    base["properties"]["controller_source_set_id"] = {
        "type": "string", "pattern": "^[0-9a-f]{64}$",
    }
    base["properties"]["capture_receipt_schema"] = {
        "const": "tetra.roadmap.historical-capture-receipt.v3",
    }
    base["properties"]["failed_candidate_receipt_sha256"] = {
        "const": EXPECTED_FAILED_RECEIPT_SHA,
    }
    base["properties"]["failed_candidate_manifest_sha256"] = {
        "const": EXPECTED_FAILED_MANIFEST_SHA,
    }
    return _json_bytes(base)


def _rebind_rows(
    predecessor: dict[str, Any], receipt_id: str,
) -> tuple[list[dict[str, Any]], list[dict[str, Any]]]:
    members = []
    for predecessor_row in predecessor["members"]:
        row = dict(predecessor_row)
        row["capture_receipt_id"] = receipt_id
        row.pop("member_id")
        row["member_id"] = stores.object_id(
            "tetra.roadmap.historical-member.v1", row
        )
        members.append(row)
    fixtures = []
    for predecessor_row in predecessor["fixtures"]:
        row = dict(predecessor_row)
        row["capture_receipt_id"] = receipt_id
        row.pop("fixture_id")
        row["fixture_id"] = stores.object_id(
            "tetra.roadmap.historical-fixture.v1", row
        )
        fixtures.append(row)
    return members, fixtures


def _build(root: Path, lease) -> tuple[dict[str, bytes], dict[str, Any]]:
    _require_failed_candidates(root)
    initial_controller_rows = _controller_source_rows(root)
    controller_source_set_id = _controller_source_set_id(initial_controller_rows)
    controller_identity_id = _controller_identity_id(initial_controller_rows)

    predecessor_outputs, predecessor_evidence = BASE._build(root, lease)
    predecessor_receipt = json.loads(predecessor_outputs[BASE.RECEIPT_PATH])
    predecessor_manifest = json.loads(predecessor_outputs[BASE.MANIFEST_PATH])
    _require_failed_candidates(root)

    final_controller_rows = _controller_source_rows(root)
    final_controller_source_set_id = _controller_source_set_id(
        final_controller_rows
    )
    if final_controller_rows != initial_controller_rows:
        raise RuntimeError("controller source recapture differs")

    context_id = stores.object_id(
        "tetra.roadmap.historical-capture-context.v3",
        {
            "historical_source_set_id": predecessor_manifest["source_manifest_id"],
            "controller_source_set_id": controller_source_set_id,
            "archive_root_id": predecessor_manifest["archive_root_id"],
            "shared_lease_set_id": predecessor_receipt["shared_lease_set_id"],
            "cas_lock_anchor_id": predecessor_receipt["cas_lock_anchor_id"],
        },
    )
    receipt = {
        "schema": "tetra.roadmap.historical-capture-receipt.v3",
        "candidate_generation": 3,
        "predecessor_capture_receipt_id": predecessor_receipt[
            "capture_receipt_id"
        ],
        "predecessor_capture_receipt_raw_sha256": EXPECTED_FAILED_RECEIPT_SHA,
        "failed_candidate_manifest_raw_sha256": EXPECTED_FAILED_MANIFEST_SHA,
        "controller_identity_id": controller_identity_id,
        "initial_controller_source_set_id": controller_source_set_id,
        "final_controller_source_set_id": final_controller_source_set_id,
        "capture_context_id": context_id,
        "archive_root_id": predecessor_manifest["archive_root_id"],
        "initial_source_set_id": predecessor_manifest["source_manifest_id"],
        "final_source_set_id": predecessor_manifest["source_manifest_id"],
        "archive_object_set_id": predecessor_manifest["archive_object_set_id"],
        "member_count": 6,
        "fixture_count": 1,
        "absence_count": 0,
        "object_count": 7,
        "payload_bytes_u64": predecessor_receipt["payload_bytes_u64"],
        "source_mode_profile_id": predecessor_receipt["source_mode_profile_id"],
        "shared_lease_set_id": predecessor_receipt["shared_lease_set_id"],
        "cas_lock_anchor_id": predecessor_receipt["cas_lock_anchor_id"],
        "durability_steps": [
            "CONTROLLER_SOURCE_CAPTURE", "SOURCE_CAPTURE", "OBJECTS_DURABLE",
            "SOURCE_RECAPTURE_EQUAL", "CONTROLLER_SOURCE_RECAPTURE_EQUAL",
            "RECEIPT_DURABLE",
        ],
        "result": "PASS",
        "nonclaims": [
            "FAILED_V2_RECEIPT_IS_NON_AUTHORITATIVE",
            "FAILED_V3_MANIFEST_IS_NON_AUTHORITATIVE",
            "NO_CURRENT_STORE_CONVERSION",
            "NO_RELEASE_PROMOTION",
        ],
    }
    receipt["capture_receipt_id"] = stores.object_id(
        "tetra.roadmap.historical-capture-receipt.v3", receipt
    )
    receipt_bytes = _json_bytes(receipt)

    schema_outputs = {
        RECEIPT_SCHEMA_PATH: _receipt_schema(),
        MANIFEST_SCHEMA_PATH: _manifest_schema(root),
    }
    for relative, payload in schema_outputs.items():
        BASE._anonymous_publish(root / relative, payload, BASE.SOURCE_MODE)
    BASE._anonymous_publish(root / RECEIPT_PATH, receipt_bytes, BASE.OBJECT_MODE)
    lease.checkpoint("v3 transitive-bound receipt durability")

    members, fixtures = _rebind_rows(
        predecessor_manifest, receipt["capture_receipt_id"]
    )
    manifest = {
        "schema": "tetra.v1.roadmap.historical-schema-store.v4",
        "mode": "HISTORICAL_V1",
        "generation": 1,
        "member_count": 6,
        "members": members,
        "fixture_count": 1,
        "fixtures": fixtures,
        "absence_count": 0,
        "absence_rows": [],
        "archive_root_id": predecessor_manifest["archive_root_id"],
        "source_manifest_id": predecessor_manifest["source_manifest_id"],
        "archive_object_set_id": predecessor_manifest["archive_object_set_id"],
        "member_set_id": stores.framed_set_id(
            "tetra.roadmap.historical-member-set.v1", members
        ),
        "fixture_set_id": stores.framed_set_id(
            "tetra.roadmap.historical-fixture-set.v1", fixtures
        ),
        "absence_set_id": predecessor_manifest["absence_set_id"],
        "capture_receipt_id": receipt["capture_receipt_id"],
        "capture_receipt_raw_sha256": stores.sha(receipt_bytes),
        "capture_receipt_schema": receipt["schema"],
        "failed_candidate_receipt_sha256": EXPECTED_FAILED_RECEIPT_SHA,
        "failed_candidate_manifest_sha256": EXPECTED_FAILED_MANIFEST_SHA,
        "controller_source_set_id": controller_source_set_id,
        "nonclaims": [
            "NO_MUTABLE_CANONICAL_REPLAY",
            "NO_CURRENT_STORE_CONVERSION",
            "NO_RELEASE_PROMOTION",
        ],
    }
    manifest["store_id"] = stores.object_id(
        "tetra.v1.roadmap.historical-schema-store.v4", manifest
    )
    manifest_bytes = _json_bytes(manifest)
    BASE._anonymous_publish(root / MANIFEST_PATH, manifest_bytes, BASE.OBJECT_MODE)
    lease.checkpoint("v4 historical manifest durability")

    if _controller_source_rows(root) != initial_controller_rows:
        raise RuntimeError("controller source changed before manifest durability")
    _require_failed_candidates(root)
    return {
        **schema_outputs,
        RECEIPT_PATH: receipt_bytes,
        MANIFEST_PATH: manifest_bytes,
    }, {
        "controller_source_set_id": controller_source_set_id,
        "cas_outcomes": predecessor_evidence["cas_outcomes"],
    }


def main() -> int:
    parser = argparse.ArgumentParser()
    parser.add_argument(
        "--root", type=Path, default=Path(__file__).resolve().parents[3]
    )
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
                raise SystemExit(
                    "v4 successor outputs stale: " + ", ".join(stale)
                )
    print(
        "PASS receipt_v3=1 manifest_v4=1 controller_sources=4 "
        f"cas={','.join(evidence['cas_outcomes'])}"
    )
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
