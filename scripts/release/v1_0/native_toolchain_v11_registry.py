#!/usr/bin/env python3
"""Render the V11 native command/source registry successor deterministically."""

from __future__ import annotations

import argparse
import copy
import hashlib
import json
from pathlib import Path
import struct


ROOT = Path(__file__).resolve().parents[3]
REGISTRY = ROOT / "docs/release/v1_0/native-command-source-registry.v1.json"
DECISION_ID = "TD-010F-A8-PRODUCT-CAPSULE-V11"
V10_REGISTRY_ID = "289c585e03649e18831830053419105638647e19c48daddc3c104d9a9a01e9c1"


def canonical(value: object) -> bytes:
    return json.dumps(value, ensure_ascii=False, sort_keys=True, separators=(",", ":")).encode()


def digest(value: object) -> str:
    return hashlib.sha256(canonical(value)).hexdigest()


def identity(domain: str, value: dict[str, object], key: str) -> str:
    body = {name: item for name, item in value.items() if name != key}
    payload = canonical(body)
    return hashlib.sha256(
        domain.encode() + b"\0" + struct.pack(">Q", len(payload)) + payload
    ).hexdigest()


def object_token(kind: str) -> str:
    return hashlib.sha256(("tetra.release.object-kind.v1\0" + kind).encode()).hexdigest()


def identify(domain: str, value: dict[str, object], key: str) -> dict[str, object]:
    value[key] = "0" * 64
    value[key] = identity(domain, value, key)
    return value


def io_row(ordinal: int, name: str, kind: str, schema: str, fd: int, access: str) -> dict[str, object]:
    return identify("tetra.release.command-io-row.v1", {
        "ordinal": ordinal,
        "name": name,
        "object_kind": kind,
        "schema_role": schema,
        "fd": fd,
        "access": access,
        "owner": "verify-native-bootstrap-capture",
    }, "row_id")


def fd_row(fd: int, direction: str, kind: str) -> dict[str, object]:
    read = direction == "READ"
    return identify("tetra.release.fd-map-row.v1", {
        "fd": fd,
        "direction": direction,
        "object_kind": kind,
        "object_id": object_token(kind),
        "required_seals": ["SEALED"] if read and kind not in {"INTEL_CAS_ROOT", "AMD_CAS_ROOT"} else [],
        "access_mode": "READ_ONLY" if read else "WRITE_ONLY",
    }, "row_id")


def transport_arm(fd: int, direction: str, kind: str, argv_index: int, flag: str) -> dict[str, object]:
    return identify("tetra.release.transport-arm.v1", {
        "kind": "ARGV_FD_FLAG",
        "fd": fd,
        "direction": direction,
        "access_mode": "READ_ONLY" if direction == "READ" else "WRITE_ONLY",
        "object_kinds": [kind],
        "argv_index": argv_index,
        "flag_name": flag,
    }, "arm_id")


def build_verifier_row(template: dict[str, object]) -> dict[str, object]:
    row = copy.deepcopy(template)
    source = "tools/cmd/verify-native-bootstrap-capture/main.go"
    executable = "tools/cmd/verify-native-bootstrap-capture"
    argv = [
        executable,
        "--intel-receipt-fd=3",
        "--amd-receipt-fd=4",
        "--recipe-fd=5",
        "--intel-cas-root-fd=6",
        "--amd-cas-root-fd=7",
        "--source-lock-fd=8",
        "--authentication-matrix-fd=9",
        "--trusted-root-fd=10",
        "--receipt-fd=11",
    ]
    specs = [
        (3, "READ", "INTEL_CAPTURE_RECEIPT", "capture-receipt.v2", "INTEL_CAPTURE_RECEIPT"),
        (4, "READ", "AMD_CAPTURE_RECEIPT", "capture-receipt.v2", "AMD_CAPTURE_RECEIPT"),
        (5, "READ", "RECIPE", "native-bootstrap-recipe.v3", "RECIPE"),
        (6, "READ", "INTEL_CAS_ROOT", "source-cas.v1", "INTEL_CAS_ROOT"),
        (7, "READ", "AMD_CAS_ROOT", "source-cas.v1", "AMD_CAS_ROOT"),
        (8, "WRITE", "SOURCE_LOCK", "native-bootstrap-source-lock.v2", "SOURCE_LOCK"),
        (9, "WRITE", "AUTHENTICATION_MATRIX", "source-authentication-matrix.v1", "AUTHENTICATION_MATRIX"),
        (10, "WRITE", "TRUSTED_ROOT", "sigstore-trusted-root.v1", "TRUSTED_ROOT"),
        (11, "WRITE", "VERIFICATION_RECEIPT", "validation-report.v1", "VERIFICATION_RECEIPT"),
    ]
    row.update({
        "ordinal": 14,
        "executable_id": "verify-native-bootstrap-capture",
        "role": "INDEPENDENT_VERIFIER",
        "binding_union": "GO",
        "source": {
            "source_entry": source,
            "kind": "REGULAR_FILE",
            "mode": 420,
            "materialization_state": "G0_REQUIRED",
        },
        "executable": {
            "executable_kind": "GO_EXECUTABLE",
            "executable_path": executable,
            "authority_kind": "A8_AUTHORING_GO_BUILD",
            "go": {
                "source_entry": source,
                "package_path": executable,
                "builder_role": "ACCEPTED_A8_AUTHORING_GO_BUILDER",
                "builder_fd": 3,
                "output_fd": 4,
                "build_argv": ["go", "build", "-trimpath", "-buildvcs=false", "-mod=readonly", "-o", "/proc/self/fd/4", "./" + executable],
                "build_environment": copy.deepcopy(template["environment"]),
                "network_policy": "DENY",
                "workspace_policy": "EMPTY",
                "materialization_state": "G0_REQUIRED",
            },
            "python": None,
        },
        "cwd": "EMPTY_SANDBOX_ROOT",
        "environment": copy.deepcopy(template["environment"]),
        "mount_mirror": "FDS_ONLY_NO_REPOSITORY_NO_NETWORK",
        "fd_map": [fd_row(fd, direction, kind) for fd, direction, kind, _schema, _name in specs],
        "inputs": [
            io_row(index, name, kind, schema, fd, "READ_ONLY")
            for index, (fd, direction, kind, schema, name) in enumerate(specs)
            if direction == "READ"
        ],
        "outputs": [
            io_row(index, name, kind, schema, fd, "WRITE_NEW")
            for index, (fd, direction, kind, schema, name) in enumerate(specs[5:])
        ],
        "schema_roles": [
            "capture-receipt.v2",
            "native-bootstrap-recipe.v3",
            "native-bootstrap-source-lock.v2",
            "sigstore-trusted-root.v1",
            "source-authentication-matrix.v1",
            "source-cas.v1",
            "validation-report.v1",
        ],
        "failure_classes": [
            "CAPTURE_AUTHENTICATION_MISMATCH",
            "CAPTURE_CAS_MISMATCH",
            "CAPTURE_OUTPUT_PUBLICATION_FAILED",
            "CAPTURE_PLAN_EXPANSION_MISMATCH",
            "CAPTURE_SITE_IDENTITY_MISMATCH",
            "CAPTURE_TRANSPORT_NOT_DISJOINT",
            "NATIVE_SCHEMA_MISMATCH",
        ],
    })
    profile = identify("tetra.release.argv-profile.v1", {
        "ordinal": 0,
        "profile_id": "DEFAULT",
        "argv": argv,
        "substitution_count": 0,
        "substitutions": [],
    }, "row_id")
    row["argv"] = [profile]
    arms = [
        transport_arm(fd, direction, kind, index + 1, argv[index + 1].split("=", 1)[0])
        for index, (fd, direction, kind, _schema, _name) in enumerate(specs)
    ]
    row["transport_bindings"] = [identify("tetra.release.transport-binding.v1", {
        "profile_id": "DEFAULT",
        "arm_count": len(arms),
        "arms": arms,
    }, "binding_id")]
    return identify("tetra.release.native-command-source-row.v1", row, "row_id")


def render(current: dict[str, object]) -> dict[str, object]:
    if current.get("decision_id") not in {"TD-010F-A8-PRODUCT-CAPSULE-V10", DECISION_ID}:
        raise ValueError("registry predecessor is neither V10 nor V11")
    if current.get("decision_id") == "TD-010F-A8-PRODUCT-CAPSULE-V10" and current.get("registry_id") != V10_REGISTRY_ID:
        raise ValueError("V10 registry identity drift")
    value = copy.deepcopy(current)
    rows = copy.deepcopy(value["rows"][:14])
    capture = rows[2]
    capture["inputs"][0]["schema_role"] = "native-bootstrap-recipe.v3"
    capture["inputs"][0] = identify("tetra.release.command-io-row.v1", capture["inputs"][0], "row_id")
    capture["outputs"][1]["schema_role"] = "capture-receipt.v2"
    capture["outputs"][1] = identify("tetra.release.command-io-row.v1", capture["outputs"][1], "row_id")
    capture["schema_roles"] = ["capture-receipt.v2", "failure-receipt.v1", "http-response-set.v1"]
    capture["failure_classes"] = [
        "CAPTURE_AUTHENTICATION_MISMATCH",
        "CAPTURE_PLAN_EXPANSION_MISMATCH",
        "NATIVE_SCHEMA_MISMATCH",
        "RUST_MANIFEST_SIGNATURE_INVALID",
        "RUST_SOURCE_IDENTITY_MISMATCH",
        "SOURCE_ARTIFACT_DIGEST_MISMATCH",
        "SOURCE_ARTIFACT_SIZE_MISMATCH",
        "SOURCE_ATTESTATION_INVALID",
        "SOURCE_CAPTURE_PUBLICATION_FAILED",
        "SOURCE_SIGNATURE_INVALID",
    ]
    rows[2] = identify("tetra.release.native-command-source-row.v1", capture, "row_id")
    rows.append(build_verifier_row(rows[1]))
    pairs = [
        {"executable_id": row["executable_id"], "source_path": row["source"]["source_entry"]}
        for row in rows
    ]
    value.update({
        "decision_id": DECISION_ID,
        "row_count": 15,
        "rows": rows,
        "ordered_rows_sha256": digest(rows),
        "executable_id_set_sha256": digest(sorted(row["executable_id"] for row in rows)),
        "source_path_set_sha256": digest(sorted(row["source"]["source_entry"] for row in rows)),
        "pair_map_sha256": digest(pairs),
        "limits": {**value["limits"], "row_count": 15},
    })
    return identify("tetra.release.native-command-source-registry.v1", value, "registry_id")


def main() -> int:
    parser = argparse.ArgumentParser()
    mode = parser.add_mutually_exclusive_group(required=True)
    mode.add_argument("--write", action="store_true")
    mode.add_argument("--check", action="store_true")
    args = parser.parse_args()
    current = json.loads(REGISTRY.read_text(encoding="utf-8"))
    rendered = json.dumps(render(current), ensure_ascii=False, indent=2) + "\n"
    if args.write:
        REGISTRY.write_text(rendered, encoding="utf-8")
        return 0
    if REGISTRY.read_text(encoding="utf-8") != rendered:
        raise SystemExit("native command/source registry is not the canonical V11 rendering")
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
