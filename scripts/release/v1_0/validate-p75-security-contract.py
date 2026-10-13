#!/usr/bin/env python3
"""Validate the exact Tetra v1 security-authority architecture graph."""

from __future__ import annotations

import argparse
import ctypes
import errno
import fcntl
import hashlib
import json
import os
import re
import stat
import sys
from collections import defaultdict, deque
from pathlib import Path
from typing import Any


_EXECUTED_SOURCE_FD = -1
_EXECUTED_SOURCE_STAT: os.stat_result | None = None
_EXECUTED_SOURCE_ERRNO: int | None = None
try:
    _EXECUTED_SOURCE_FD = os.open(
        os.path.abspath(__file__),
        os.O_RDONLY
        | os.O_CLOEXEC
        | os.O_NOFOLLOW
        | os.O_NONBLOCK,
    )
    _EXECUTED_SOURCE_STAT = os.fstat(_EXECUTED_SOURCE_FD)
except OSError as error:
    _EXECUTED_SOURCE_ERRNO = error.errno


REPORT_SCHEMA = (
    "tetra.release.security-architecture-validation-report.v2"
)
FAILURE_SCHEMA = (
    "tetra.release.security-architecture-validation-failure.v1"
)
GRAPH_SCHEMA_VALUE = "tetra.v1.security-authority-graph.v2"
GRAPH_PATH = (
    "docs/contracts/release/v1-security-authority-graph.v1.json"
)
GRAPH_SCHEMA_PATH = (
    "docs/contracts/release/"
    "v1-security-authority-graph.v1.schema.json"
)
GRAPH_CONTRACT_PATH = (
    "docs/architecture/security_authority_graph_v1.md"
)
REPORT_SCHEMA_PATH = (
    "docs/contracts/release/"
    "v1-security-architecture-validation-report.v2.schema.json"
)
TASK_GRAPH_PATH = (
    "docs/contracts/release/v1-roadmap-task-graph.v1.json"
)
VALIDATOR_PATH = (
    "scripts/release/v1_0/validate-p75-security-contract.py"
)
TEST_PATH = (
    "tools/scriptstest/release_v10/p75_security_contract_test.go"
)
AUTHORITY_REGISTRY_PATH = (
    "docs/contracts/release/v1-authority-block-registry.v1.json"
)
AUTHORITY_REGISTRY_SCHEMA_PATH = (
    "docs/contracts/release/"
    "v1-authority-block-registry.v1.schema.json"
)
AUTHORITY_REGISTRY_ARCHIVE_PATH = (
    "docs/contracts/release/archive/"
    "v1-authority-block-registry.v1.generation-3.jcs"
)
AUTHORITY_REGISTRY_ARCHIVE_SHA256 = (
    "9eb15407bbe0c70426ea4adcb6943a8a"
    "210204f6fa2e7e72115b14540fe07622"
)
AUTHORITY_PUBLICATION_LOCK_PATH = (
    ".workflow/tetra-v1-roadmap-ultra-rearchitecture/"
    ".authority-publication.v1.lock"
)
AUTHORITY_PUBLICATION_LOCK_BYTES = (
    b"tetra.authority-publication-lock.v1\n"
)


WORKER_GEOMETRY_PATH = (
    "docs/architecture/broker_worker_stack_geometry_v1.md"
)

# Generation 4 adds the approved process-root send_typed authority successor.
EXPECTED_AUTHORITY_REGISTRY_SHA256 = (
    "7e0fefef500cc06c29c227e484f36faa0"
    "48f681be15a6f83209418b4b2ed1a81"
)
EXPECTED_AUTHORITY_REGISTRY_SCHEMA_SHA256 = (
    "2a37bea9e636b3bd70f894d821e7798c"
    "1a44bbba10b3aa66c5e770968d599bd5"
)
AUTHORITY_REGISTRY_SCHEMA_VALUE = (
    "tetra.v1.authority-block-registry.v1"
)
AUTHORITY_REGISTRY_GENERATION = "4"
AUTHORITY_DOCUMENT_COUNT = 27
AUTHORITY_LIVE_COUNT = 101
AUTHORITY_TOMBSTONE_COUNT = 4
AUTHORITY_ENTRY_COUNT = 105
AUTHORITY_RENDERER_BINDING_COUNT = 33
AUTHORITY_GRAPH_INTERSECTION_COUNT = 10
AUTHORITY_BINDING_COUNT = 3
AUTHORITY_MANIFEST_BYTES = AUTHORITY_LIVE_COUNT * 130
AUTHORITY_REGISTRY_BYTES = 49779
AUTHORITY_REGISTRY_SCHEMA_BYTES = 6725
AUTHORITY_REGISTRY_ARCHIVE_BYTES = 49211

AUTHORITY_TAG_OPENER = b"<!-- TETRA-AUTHORITY-DIGEST-V1\n"
AUTHORITY_TAG_ENTRY_PREFIX = b"entry_id="
AUTHORITY_TAG_PAYLOAD_PREFIX = b"payload_sha256="
AUTHORITY_TAG_CLOSER = b"-->\n"
AUTHORITY_FIRST_LINE = re.compile(
    rb"^(?:schema=)?tetra\.[A-Za-z0-9_.|=-]+$"
)
AUTHORITY_FENCE_OPENER = re.compile(
    rb"^```([A-Za-z0-9._+-]*)\n$"
)

AUTHORITY_ROOT_KEYS = {
    "document_count",
    "documents",
    "entries",
    "historical_prohibited_entry_count",
    "limits",
    "live_entry_count",
    "normalization",
    "predecessor",
    "registry_generation",
    "registry_version",
    "renderer_digest_binding_count",
    "renderer_digest_bindings",
    "schema",
    "schema_binding",
}
AUTHORITY_DOCUMENT_KEYS = {
    "historical_prohibited_entry_count",
    "live_entry_count",
    "path",
    "scan_policy",
}
AUTHORITY_ENTRY_KEYS = {
    "authority_class",
    "entry_id_sha256",
    "fence_info",
    "lifecycle",
    "path",
    "selector_lines",
    "verification",
}
AUTHORITY_VERIFICATION_KEYS = {
    "ADJACENT_LABELED_SHA256_V1": {"mode"},
    "ADJACENT_LABELED_SHA256_PLUS_SECURITY_GRAPH_V1": {
        "envelope_marker",
        "graph_node_id",
        "graph_path",
        "mode",
    },
    "ADJACENT_LABELED_SHA256_PLUS_SECURITY_BINDING_V3": {
        "binding_policy",
        "mode",
    },
    "MUST_BE_ABSENT_V1": {
        "mode",
        "rejection_evidence_path",
        "replacement_entry_id_sha256",
    },
}

EXPECTED_GRAPH_SHA256 = (
    "78e06c10073c744547744b934f8d8162"
    "0deda49b64e72b857eb8c2a2d48b2843"
)
EXPECTED_GRAPH_SCHEMA_SHA256 = (
    "bf70df5ccc9b1e59aff689152f851364"
    "9761d21e16843a669c4664cbccc15d89"
)
EXPECTED_REPORT_SCHEMA_SHA256 = (
    "1fcdea090474762f143b7f8f7ac115e7"
    "b074aa30ec2db7b58cc3be6aee2b596f"
)
EXPECTED_AUTHORITY_SHA256 = (
    "46e41395a17ea4d9cd3fb17f09d9665b"
    "71efd47eaf6c32574d6a0d8c6b2f85e6"
)
EXPECTED_GRAPH_VALUE_SHA256 = (
    "66e5839cd4f3697b851f72f451d746d3"
    "f359674b116467f18c6f4e55f122e9cd"
)
GRAPH_VALUE_BYTES = 9804
EXPECTED_GRAPH_CONTRACT_PROJECTION_SHA256 = (
    "246dd92ab1785c99f16fc024f118277f"
    "9e09414f5c516c562bc7b2f9e52ba4cf"
)
GRAPH_CONTRACT_PROJECTION_BYTES = 1091

MAX_SOURCE_BYTES = 16 * 1024 * 1024
MAX_GRAPH_BYTES = 256 * 1024
MAX_SCHEMA_BYTES = 1024 * 1024
MAX_PATH_BYTES = 1024
MAX_MARKER_BYTES = 256
NODE_COUNT = 18
EDGE_COUNT = 37
JSON_DEPTH_CAP = 16

SYS_OPENAT2_X86_64 = 437
SYS_RENAMEAT2_X86_64 = 316
RESOLVE_NO_XDEV = 0x01
RESOLVE_NO_MAGICLINKS = 0x02
RESOLVE_NO_SYMLINKS = 0x04
RESOLVE_BENEATH = 0x08
RESOLVE_FLAGS = (
    RESOLVE_NO_XDEV
    | RESOLVE_NO_MAGICLINKS
    | RESOLVE_NO_SYMLINKS
    | RESOLVE_BENEATH
)
O_PATH = getattr(os, "O_PATH", 0o10000000)
RENAME_NOREPLACE = 0x01

HEX64 = re.compile(r"^[0-9a-f]{64}$")
TOKEN = re.compile(r"^[A-Z][A-Z0-9_]*$")
OWNER_TASK = re.compile(r"^V1-[0-9]{3}[A-Z]?$")
PARENT_ROW = re.compile(
    r"^parent\.([A-Z][A-Z0-9_]*)"
    r"\.projection_sha256=([0-9a-f]{64})$"
)

SECCOMP_V2_REQUIRED_ROWS = frozenset({
    "schema=tetra.security.seccomp-policy-compiler.v2",
    "decision=ADR-SECCOMP-COMPILER-V2",
    "variants=0,1,2,3,4,5,6,7",
    "program_objects=32",
    "candidate_terminal_program=C5_R2_CONTROL_CANDIDATE_V1",
    "worker_terminal_program=C6_W2_CONTROL_WORKER_V1",
    "controller_terminal_program=C7_R2_CONTROL_CONTROLLER_V1",
    "unused_terminal_leaves=C5_W2,C6_R2,C7_W2_KILL_ONLY_NO_ALLOW",
    "candidate_message_source=C5_TERMINAL_MSG_TUPLES_EXACT_8",
    "worker_message_source=C6_TERMINAL_MSG_TUPLES_EXACT_9",
    "controller_message_source=C7_TERMINAL_MSG_TUPLES_EXACT_10",
    "generic_R_SENDMSG_R_RECVMSG=FORBIDDEN_FOR_VARIANTS_5_6_7",
    (
        "worker_proc_mem=22_UNIQUE_PREAD64_TWO_PASSES_"
        "1073152_BYTES_NO_RETRY"
    ),
    (
        "post_proc_open_alias_creation=FORBIDDEN_EXCEPT_"
        "C5M05_SINGLE_TRANSFER"
    ),
    "historical_20_object_bundle=REJECTED_NO_ADAPTER",
})

ROOT_KEYS = {
    "architecture_state",
    "claim_scope",
    "edges",
    "nodes",
    "schema",
}
NODE_KEYS = {
    "decision_id",
    "id",
    "implementation_owner_task",
    "marker",
    "owner_output_ordinal",
    "path",
    "projection_bytes",
    "projection_sha256",
}
EDGE_KEYS = {"consumer", "producer", "purpose"}
SUCCESS_KEYS = {
    "architecture_authority_sha256",
    "architecture_graph_sha256",
    "authority_count",
    "authority_edge_count",
    "capture_a_sha256",
    "capture_b_sha256",
    "claim_scope",
    "code",
    "detail",
    "implementation_evidence",
    "input_sha256",
    "runtime_evidence",
    "schema",
    "status",
}


class ValidationError(RuntimeError):
    """One stable fail-closed architecture validation error."""

    def __init__(self, code: str, detail: str) -> None:
        super().__init__(f"{code}: {detail}")
        self.code = code
        self.detail = detail


class FailClosedArgumentParser(argparse.ArgumentParser):
    """Convert invalid command lines into the canonical failure ABI."""

    def error(self, message: str) -> None:
        del message
        raise ValidationError(
            "P75A204_UNSAFE_PATH",
            "invalid command line",
        )


class OpenHow(ctypes.Structure):
    """Linux openat2 ABI."""

    _fields_ = [
        ("flags", ctypes.c_uint64),
        ("mode", ctypes.c_uint64),
        ("resolve", ctypes.c_uint64),
    ]


_LIBC = ctypes.CDLL(None, use_errno=True)
_LIBC.syscall.restype = ctypes.c_long


def require(
    condition: bool,
    code: str,
    detail: str,
) -> None:
    if not condition:
        raise ValidationError(code, detail)


def sha256(raw: bytes) -> str:
    return hashlib.sha256(raw).hexdigest()


def canonical_json(value: Any) -> bytes:
    return json.dumps(
        value,
        ensure_ascii=False,
        sort_keys=True,
        separators=(",", ":"),
    ).encode("utf-8")


def domain_hash(domain: bytes, value: bytes) -> str:
    preimage = domain + len(value).to_bytes(8, "big") + value
    return sha256(preimage)


def frame(label: str, value: bytes | str) -> bytes:
    label_raw = label.encode("utf-8")
    value_raw = value.encode("utf-8") if isinstance(value, str) else value
    return (
        len(label_raw).to_bytes(2, "big")
        + label_raw
        + len(value_raw).to_bytes(8, "big")
        + value_raw
    )


def reject_duplicate_pairs(
    pairs: list[tuple[str, Any]],
) -> dict[str, Any]:
    value: dict[str, Any] = {}
    for key, item in pairs:
        if key in value:
            raise ValueError(f"duplicate key {key}")
        value[key] = item
    return value


def reject_float(raw: str) -> None:
    raise ValueError(f"float is forbidden: {raw}")


def parse_json(
    raw: bytes,
    code: str,
    label: str,
    forbid_null: bool = False,
) -> Any:
    try:
        value = json.loads(
            raw,
            object_pairs_hook=reject_duplicate_pairs,
            parse_float=reject_float,
            parse_constant=reject_float,
        )
    except (UnicodeDecodeError, ValueError, json.JSONDecodeError) as error:
        raise ValidationError(code, f"invalid JSON {label}") from error

    def walk(item: Any, depth: int) -> None:
        require(
            depth <= JSON_DEPTH_CAP,
            code,
            f"JSON depth exceeds {JSON_DEPTH_CAP}: {label}",
        )
        if item is None:
            require(not forbid_null, code, f"null is forbidden: {label}")
        elif isinstance(item, dict):
            for key, child in item.items():
                require(
                    isinstance(key, str),
                    code,
                    f"non-string key: {label}",
                )
                walk(child, depth + 1)
        elif isinstance(item, list):
            for child in item:
                walk(child, depth + 1)
        else:
            require(
                isinstance(item, (str, int, bool)),
                code,
                f"invalid scalar: {label}",
            )

    walk(value, 1)
    return value


def authority_entry_id(path_value: str, selectors: list[str]) -> str:
    path_raw = path_value.encode("ascii")
    preimage = bytearray(b"TETRA_AUTHORITY_BLOCK_ENTRY_V1\x00")
    preimage += len(path_raw).to_bytes(4, "big")
    preimage += path_raw
    preimage += len(selectors).to_bytes(4, "big")
    for selector in selectors:
        selector_raw = selector.encode("ascii")
        preimage += len(selector_raw).to_bytes(4, "big")
        preimage += selector_raw
    return sha256(bytes(preimage))


def validate_authority_registry(
    registry_raw: bytes,
    schema_raw: bytes,
) -> dict[str, Any]:
    require(
        sha256(registry_raw) == EXPECTED_AUTHORITY_REGISTRY_SHA256
        and sha256(schema_raw)
        == EXPECTED_AUTHORITY_REGISTRY_SCHEMA_SHA256
        and len(registry_raw) == AUTHORITY_REGISTRY_BYTES
        and len(schema_raw) == AUTHORITY_REGISTRY_SCHEMA_BYTES,
        "P75A214_AUTHORITY_REGISTRY",
        "exact authority registry generation",
    )
    registry = parse_json(
        registry_raw,
        "P75A214_AUTHORITY_REGISTRY",
        AUTHORITY_REGISTRY_PATH,
        forbid_null=True,
    )
    schema = parse_json(
        schema_raw,
        "P75A214_AUTHORITY_REGISTRY",
        AUTHORITY_REGISTRY_SCHEMA_PATH,
        forbid_null=True,
    )
    require(
        canonical_json(registry) == registry_raw
        and canonical_json(schema) == schema_raw,
        "P75A214_AUTHORITY_REGISTRY",
        "registry and schema must be exact JCS without terminal LF",
    )
    require(
        isinstance(registry, dict)
        and set(registry) == AUTHORITY_ROOT_KEYS
        and registry["schema"] == AUTHORITY_REGISTRY_SCHEMA_VALUE
        and registry["registry_version"] == 1
        and registry["registry_generation"]
        == AUTHORITY_REGISTRY_GENERATION,
        "P75A214_AUTHORITY_REGISTRY",
        "registry root identity",
    )
    require(
        registry["predecessor"]
        == {
            "archive_path": (
                AUTHORITY_REGISTRY_ARCHIVE_PATH
            ),
            "raw_sha256": (
                "9eb15407bbe0c70426ea4adcb6943a8a"
                "210204f6fa2e7e72115b14540fe07622"
            ),
            "state": "CHAINED",
        }
        and registry["schema_binding"]
        == {
            "path": AUTHORITY_REGISTRY_SCHEMA_PATH,
            "raw_sha256": EXPECTED_AUTHORITY_REGISTRY_SCHEMA_SHA256,
        },
        "P75A214_AUTHORITY_REGISTRY",
        "registry generation chain or schema binding",
    )
    require(
        isinstance(schema, dict)
        and schema.get("$schema")
        == "https://json-schema.org/draft/2020-12/schema"
        and schema.get("$id")
        == (
            "https://tetra-language.dev/contracts/release/"
            "v1-authority-block-registry.v1.schema.json"
        )
        and schema.get("type") == "object"
        and schema.get("additionalProperties") is False,
        "P75A214_AUTHORITY_REGISTRY",
        "registry schema identity",
    )

    documents = registry["documents"]
    entries = registry["entries"]
    bindings = registry["renderer_digest_bindings"]
    require(
        isinstance(documents, list)
        and len(documents) == AUTHORITY_DOCUMENT_COUNT
        and registry["document_count"] == AUTHORITY_DOCUMENT_COUNT
        and isinstance(entries, list)
        and len(entries) == AUTHORITY_ENTRY_COUNT
        and registry["live_entry_count"] == AUTHORITY_LIVE_COUNT
        and registry["historical_prohibited_entry_count"]
        == AUTHORITY_TOMBSTONE_COUNT
        and isinstance(bindings, list)
        and len(bindings) == AUTHORITY_RENDERER_BINDING_COUNT
        and registry["renderer_digest_binding_count"]
        == AUTHORITY_RENDERER_BINDING_COUNT,
        "P75A214_AUTHORITY_REGISTRY",
        "registry exact cardinality",
    )

    document_by_path: dict[str, dict[str, Any]] = {}
    document_paths: list[str] = []
    for document in documents:
        require(
            isinstance(document, dict)
            and set(document) == AUTHORITY_DOCUMENT_KEYS
            and document["scan_policy"]
            == "CLOSED_WORLD_AUTHORITY_FENCES_V1",
            "P75A214_AUTHORITY_REGISTRY",
            "document row",
        )
        path_value = normalized_relative(
            document["path"],
            "P75A214_AUTHORITY_REGISTRY",
        )
        require(
            path_value.isascii()
            and len(path_value.encode("ascii")) <= 256
            and path_value not in document_by_path,
            "P75A214_AUTHORITY_REGISTRY",
            "document path",
        )
        document_paths.append(path_value)
        document_by_path[path_value] = document
    require(
        document_paths == sorted(document_paths),
        "P75A214_AUTHORITY_REGISTRY",
        "document ordering",
    )

    entry_by_id: dict[str, dict[str, Any]] = {}
    live_by_path: defaultdict[str, int] = defaultdict(int)
    tombstone_by_path: defaultdict[str, int] = defaultdict(int)
    class_counts: defaultdict[str, int] = defaultdict(int)
    order_rows: list[tuple[str, str, str]] = []
    for entry in entries:
        require(
            isinstance(entry, dict)
            and set(entry) == AUTHORITY_ENTRY_KEYS
            and entry["path"] in document_by_path
            and entry["fence_info"] == "text",
            "P75A214_AUTHORITY_REGISTRY",
            "entry row",
        )
        selectors = entry["selector_lines"]
        require(
            isinstance(selectors, list)
            and 1 <= len(selectors) <= 4
            and len(selectors) == len(set(selectors))
            and all(
                isinstance(item, str)
                and item.isascii()
                and 1 <= len(item.encode("ascii")) <= 160
                and all(0x20 <= ord(byte) <= 0x7E for byte in item)
                for item in selectors
            )
            and AUTHORITY_FIRST_LINE.fullmatch(
                selectors[0].encode("ascii")
            )
            is not None,
            "P75A214_AUTHORITY_REGISTRY",
            "selector grammar",
        )
        entry_id = entry["entry_id_sha256"]
        require(
            isinstance(entry_id, str)
            and HEX64.fullmatch(entry_id) is not None
            and entry_id == authority_entry_id(entry["path"], selectors)
            and entry_id not in entry_by_id,
            "P75A214_AUTHORITY_REGISTRY",
            "derived entry identity",
        )
        verification = entry["verification"]
        require(
            isinstance(verification, dict)
            and verification.get("mode") in AUTHORITY_VERIFICATION_KEYS
            and set(verification)
            == AUTHORITY_VERIFICATION_KEYS[verification["mode"]],
            "P75A214_AUTHORITY_REGISTRY",
            "verification union",
        )
        lifecycle = entry["lifecycle"]
        authority_class = entry["authority_class"]
        require(
            (
                lifecycle == "LIVE_REQUIRED"
                and authority_class
                in {
                    "CANONICAL_PREIMAGE",
                    "SECURITY_GRAPH_PROJECTION",
                    "SECURITY_DEPENDENCY_BINDING",
                }
            )
            or (
                lifecycle == "HISTORICAL_PROHIBITED"
                and authority_class == "HISTORICAL_REJECTION"
            ),
            "P75A214_AUTHORITY_REGISTRY",
            "entry lifecycle/class",
        )
        if lifecycle == "LIVE_REQUIRED":
            live_by_path[entry["path"]] += 1
        else:
            tombstone_by_path[entry["path"]] += 1
        class_counts[authority_class] += 1
        order_rows.append(
            (
                entry["path"],
                "\n".join(selectors) + "\n",
                lifecycle,
            )
        )
        entry_by_id[entry_id] = entry
    require(
        order_rows == sorted(order_rows)
        and class_counts
        == {
            "CANONICAL_PREIMAGE": 88,
            "HISTORICAL_REJECTION": 4,
            "SECURITY_DEPENDENCY_BINDING": 3,
            "SECURITY_GRAPH_PROJECTION": 10,
        },
        "P75A214_AUTHORITY_REGISTRY",
        "entry ordering or class cardinality",
    )
    for path_value, document in document_by_path.items():
        require(
            document["live_entry_count"] == live_by_path[path_value]
            and document["historical_prohibited_entry_count"]
            == tombstone_by_path[path_value],
            "P75A214_AUTHORITY_REGISTRY",
            "per-document cardinality",
        )
    for entry in entries:
        if entry["lifecycle"] != "HISTORICAL_PROHIBITED":
            continue
        replacement = entry_by_id.get(
            entry["verification"]["replacement_entry_id_sha256"]
        )
        require(
            replacement is not None
            and replacement["path"] == entry["path"]
            and replacement["lifecycle"] == "LIVE_REQUIRED"
            and replacement["authority_class"]
            in {
                "SECURITY_DEPENDENCY_BINDING",
                "SECURITY_GRAPH_PROJECTION",
            },
            "P75A214_AUTHORITY_REGISTRY",
            "tombstone replacement",
        )
    tokens: list[str] = []
    for binding in bindings:
        require(
            isinstance(binding, dict)
            and set(binding) == {"entry_id_sha256", "token"}
            and isinstance(binding["token"], str)
            and TOKEN.fullmatch(binding["token"]) is not None
            and binding["entry_id_sha256"] in entry_by_id
            and entry_by_id[binding["entry_id_sha256"]]["lifecycle"]
            == "LIVE_REQUIRED",
            "P75A214_AUTHORITY_REGISTRY",
            "renderer binding",
        )
        tokens.append(binding["token"])
    require(
        tokens == sorted(tokens) and len(tokens) == len(set(tokens)),
        "P75A214_AUTHORITY_REGISTRY",
        "renderer binding order",
    )
    return registry


def parse_authority_fences(
    raw: bytes,
) -> list[dict[str, Any]]:
    blocks: list[dict[str, Any]] = []
    active = False
    info = b""
    payload_start = 0
    offset = 0
    for line in raw.splitlines(keepends=True):
        fence_like = line.startswith(b"```") or line.startswith(b"~~~")
        if not fence_like:
            offset += len(line)
            continue
        require(
            not line.startswith(b"~~~"),
            "P75A215_AUTHORITY_TAG",
            "tilde authority fence",
        )
        if not active:
            match = AUTHORITY_FENCE_OPENER.fullmatch(line)
            require(
                match is not None,
                "P75A215_AUTHORITY_TAG",
                "non-exact authority fence opener",
            )
            active = True
            info = match.group(1)
            payload_start = offset + len(line)
        else:
            require(
                line == b"```\n",
                "P75A215_AUTHORITY_TAG",
                "non-exact authority fence closer",
            )
            blocks.append({
                "closer_end": offset + len(line),
                "info": info,
                "payload": raw[payload_start:offset],
            })
            active = False
        offset += len(line)
    require(
        not active,
        "P75A215_AUTHORITY_TAG",
        "unclosed authority fence",
    )
    return blocks


def render_authority_tag(entry_id: str, digest: str) -> bytes:
    return (
        AUTHORITY_TAG_OPENER
        + AUTHORITY_TAG_ENTRY_PREFIX
        + entry_id.encode("ascii")
        + b"\n"
        + AUTHORITY_TAG_PAYLOAD_PREFIX
        + digest.encode("ascii")
        + b"\n"
        + AUTHORITY_TAG_CLOSER
    )


def validate_authority_tag_inventory(
    raw: bytes,
    expected_ids: set[str],
) -> None:
    lines = raw.splitlines(keepends=True)
    seen: set[str] = set()
    index = 0
    while index < len(lines):
        line = lines[index]
        if b"TETRA-AUTHORITY-DIGEST-V1" not in line:
            index += 1
            continue
        require(
            line == AUTHORITY_TAG_OPENER and index + 3 < len(lines),
            "P75A215_AUTHORITY_TAG",
            "malformed or legacy authority tag",
        )
        group = lines[index:index + 4]
        require(
            group[3] == AUTHORITY_TAG_CLOSER
            and group[1].startswith(AUTHORITY_TAG_ENTRY_PREFIX)
            and group[2].startswith(AUTHORITY_TAG_PAYLOAD_PREFIX),
            "P75A215_AUTHORITY_TAG",
            "authority tag framing",
        )
        entry_raw = group[1][len(AUTHORITY_TAG_ENTRY_PREFIX):-1]
        digest_raw = group[2][len(AUTHORITY_TAG_PAYLOAD_PREFIX):-1]
        require(
            group[1]
            == AUTHORITY_TAG_ENTRY_PREFIX + entry_raw + b"\n"
            and group[2]
            == AUTHORITY_TAG_PAYLOAD_PREFIX + digest_raw + b"\n",
            "P75A215_AUTHORITY_TAG",
            "authority tag field encoding",
        )
        try:
            entry_id = entry_raw.decode("ascii")
            digest = digest_raw.decode("ascii")
        except UnicodeDecodeError as error:
            raise ValidationError(
                "P75A215_AUTHORITY_TAG",
                "non-ASCII authority tag",
            ) from error
        require(
            HEX64.fullmatch(entry_id) is not None
            and HEX64.fullmatch(digest) is not None
            and entry_id in expected_ids
            and entry_id not in seen,
            "P75A215_AUTHORITY_TAG",
            "authority tag identity or duplicate",
        )
        seen.add(entry_id)
        index += 4
    require(
        seen == expected_ids,
        "P75A215_AUTHORITY_TAG",
        "authority tag inventory mismatch",
    )


def authority_tag_anchor(
    raw: bytes,
    block: dict[str, Any],
    entry: dict[str, Any],
) -> int:
    if entry["authority_class"] != "SECURITY_GRAPH_PROJECTION":
        return block["closer_end"]
    marker = entry["verification"]["envelope_marker"]
    begin = (
        "<!-- BEGIN " + marker + " -->\n```text\n"
    ).encode("ascii")
    end = ("<!-- END " + marker + " -->\n").encode("ascii")
    require(
        raw.count(begin) == 1
        and raw.count(end) == 1
        and raw[block["closer_end"]:].startswith(end),
        "P75A216_AUTHORITY_INTERSECTION",
        "security envelope framing",
    )
    start = raw.index(begin) + len(begin)
    require(
        raw[start:start + len(block["payload"])] == block["payload"]
        and start + len(block["payload"]) + 4 == block["closer_end"],
        "P75A216_AUTHORITY_INTERSECTION",
        "security envelope payload",
    )
    return block["closer_end"] + len(end)


def scan_authority_document(
    path_value: str,
    raw: bytes,
    entries: list[dict[str, Any]],
) -> tuple[list[tuple[str, str]], dict[str, bytes]]:
    require(
        len(raw) <= MAX_SOURCE_BYTES
        and not raw.startswith(b"\xef\xbb\xbf")
        and b"\r" not in raw
        and raw.endswith(b"\n"),
        "P75A215_AUTHORITY_TAG",
        f"authority document encoding {path_value}",
    )
    blocks = parse_authority_fences(raw)
    counts: defaultdict[str, int] = defaultdict(int)
    rows: list[tuple[str, str]] = []
    payloads: dict[str, bytes] = {}
    for block in blocks:
        first_line = block["payload"].split(b"\n", 1)[0]
        if AUTHORITY_FIRST_LINE.fullmatch(first_line) is None:
            continue
        matches = [
            entry
            for entry in entries
            if block["payload"].startswith(
                ("\n".join(entry["selector_lines"]) + "\n").encode(
                    "ascii"
                )
            )
        ]
        require(
            len(matches) == 1,
            "P75A215_AUTHORITY_TAG",
            f"undeclared or ambiguous authority {path_value}",
        )
        entry = matches[0]
        require(
            block["info"] == b"text"
            and entry["lifecycle"] == "LIVE_REQUIRED",
            "P75A215_AUTHORITY_TAG",
            f"prohibited authority {path_value}",
        )
        entry_id = entry["entry_id_sha256"]
        counts[entry_id] += 1
        digest = sha256(block["payload"])
        anchor = authority_tag_anchor(raw, block, entry)
        tag = render_authority_tag(entry_id, digest)
        require(
            raw[anchor:anchor + len(tag)] == tag,
            "P75A215_AUTHORITY_TAG",
            f"missing, nonadjacent, or mismatched tag {path_value}",
        )
        rows.append((entry_id, digest))
        payloads[entry_id] = block["payload"]
    for entry in entries:
        wanted = 1 if entry["lifecycle"] == "LIVE_REQUIRED" else 0
        require(
            counts[entry["entry_id_sha256"]] == wanted,
            "P75A215_AUTHORITY_TAG",
            f"authority selector count {path_value}",
        )
    validate_authority_tag_inventory(
        raw,
        {
            entry["entry_id_sha256"]
            for entry in entries
            if entry["lifecycle"] == "LIVE_REQUIRED"
        },
    )
    return rows, payloads


def scan_authority_registry(
    registry: dict[str, Any],
    raws: dict[str, bytes],
) -> tuple[bytes, dict[str, str], dict[str, bytes]]:
    digest_by_id: dict[str, str] = {}
    payload_by_id: dict[str, bytes] = {}
    for document in registry["documents"]:
        path_value = document["path"]
        entries = [
            entry
            for entry in registry["entries"]
            if entry["path"] == path_value
        ]
        rows, payloads = scan_authority_document(
            path_value,
            raws[path_value],
            entries,
        )
        for entry_id, digest in rows:
            require(
                entry_id not in digest_by_id,
                "P75A215_AUTHORITY_TAG",
                "duplicate global authority entry",
            )
            digest_by_id[entry_id] = digest
        payload_by_id.update(payloads)
    manifest = bytearray()
    for entry in registry["entries"]:
        if entry["lifecycle"] != "LIVE_REQUIRED":
            continue
        entry_id = entry["entry_id_sha256"]
        require(
            entry_id in digest_by_id,
            "P75A215_AUTHORITY_TAG",
            "missing ordered manifest row",
        )
        manifest += (entry_id + "|" + digest_by_id[entry_id] + "\n").encode(
            "ascii"
        )
    require(
        len(digest_by_id) == AUTHORITY_LIVE_COUNT
        and len(manifest) == AUTHORITY_MANIFEST_BYTES,
        "P75A215_AUTHORITY_TAG",
        "authority manifest cardinality",
    )
    return bytes(manifest), digest_by_id, payload_by_id


def normalized_relative(
    value: str,
    code: str = "P75A204_UNSAFE_PATH",
) -> str:
    require(
        isinstance(value, str)
        and 0 < len(value.encode("utf-8")) <= MAX_PATH_BYTES,
        code,
        "path length",
    )
    require(
        value.isascii()
        and not value.startswith("/")
        and "\x00" not in value
        and "\\" not in value
        and "//" not in value,
        code,
        f"unsafe path {value!r}",
    )
    parts = value.split("/")
    require(
        all(part not in {"", ".", ".."} for part in parts),
        code,
        f"unsafe component in {value!r}",
    )
    require(
        "/".join(parts) == value,
        code,
        f"nonnormal path {value!r}",
    )
    return value


def openat2_component(
    directory_fd: int,
    component: str,
    flags: int,
) -> int:
    encoded = os.fsencode(component)
    how = OpenHow(
        flags=flags,
        mode=0,
        resolve=RESOLVE_FLAGS,
    )
    result = _LIBC.syscall(
        ctypes.c_long(SYS_OPENAT2_X86_64),
        ctypes.c_int(directory_fd),
        ctypes.c_char_p(encoded),
        ctypes.byref(how),
        ctypes.c_size_t(ctypes.sizeof(how)),
    )
    if result < 0:
        number = ctypes.get_errno()
        raise OSError(number, os.strerror(number), component)
    return int(result)


def rename_noreplace(
    old_directory_fd: int,
    old_name: str,
    new_directory_fd: int,
    new_name: str,
) -> None:
    result = _LIBC.syscall(
        ctypes.c_long(SYS_RENAMEAT2_X86_64),
        ctypes.c_int(old_directory_fd),
        ctypes.c_char_p(os.fsencode(old_name)),
        ctypes.c_int(new_directory_fd),
        ctypes.c_char_p(os.fsencode(new_name)),
        ctypes.c_uint(RENAME_NOREPLACE),
    )
    if result < 0:
        number = ctypes.get_errno()
        raise OSError(number, os.strerror(number), new_name)


def open_root(root: Path) -> int:
    require(
        os.uname().sysname == "Linux"
        and os.uname().machine in {"x86_64", "amd64"},
        "P75A204_UNSAFE_PATH",
        "validator requires Linux x86-64 openat2",
    )
    flags = O_PATH | os.O_DIRECTORY | os.O_CLOEXEC | os.O_NOFOLLOW
    try:
        return os.open(root, flags)
    except OSError as error:
        raise ValidationError(
            "P75A204_UNSAFE_PATH",
            f"cannot open repository root: errno {error.errno}",
        ) from error


def validate_root_identity(
    root: Path,
    root_fd: int,
    expected: dict[str, int] | None = None,
) -> dict[str, int]:
    try:
        opened = os.fstat(root_fd)
        visible = os.stat(root, follow_symlinks=False)
    except OSError as error:
        raise ValidationError(
            "P75A205_SOURCE_DRIFT",
            "repository root identity unavailable",
        ) from error
    identity = stat_identity(opened)
    require(
        stat.S_ISDIR(opened.st_mode)
        and stat.S_ISDIR(visible.st_mode)
        and identity == stat_identity(visible)
        and (expected is None or identity == expected),
        "P75A205_SOURCE_DRIFT",
        "repository root identity drift",
    )
    return identity


def open_parent(
    root_fd: int,
    relative: str,
) -> tuple[int, str]:
    relative = normalized_relative(relative)
    parts = relative.split("/")
    parent_fd = os.dup(root_fd)
    try:
        for component in parts[:-1]:
            flags = O_PATH | os.O_DIRECTORY | os.O_CLOEXEC
            next_fd = openat2_component(
                parent_fd,
                component,
                flags,
            )
            os.close(parent_fd)
            parent_fd = next_fd
        return parent_fd, parts[-1]
    except OSError as error:
        os.close(parent_fd)
        raise ValidationError(
            "P75A204_UNSAFE_PATH",
            f"unsafe traversal {relative}: errno {error.errno}",
        ) from error


def stat_identity(info: os.stat_result) -> dict[str, int]:
    return {
        "ctime_ns": info.st_ctime_ns,
        "device": info.st_dev,
        "inode": info.st_ino,
        "mode": info.st_mode,
        "mtime_ns": info.st_mtime_ns,
        "nlink": info.st_nlink,
        "size": info.st_size,
    }


def capture_one(
    root_fd: int,
    relative: str,
    byte_cap: int,
    require_terminal_lf: bool = True,
) -> tuple[bytes, dict[str, Any]]:
    parent_fd, name = open_parent(root_fd, relative)
    descriptor = -1
    try:
        flags = (
            os.O_RDONLY
            | os.O_CLOEXEC
            | os.O_NOFOLLOW
            | os.O_NONBLOCK
        )
        try:
            descriptor = openat2_component(parent_fd, name, flags)
        except OSError as error:
            raise ValidationError(
                "P75A204_UNSAFE_PATH",
                f"unsafe file {relative}: errno {error.errno}",
            ) from error

        before = os.fstat(descriptor)
        try:
            visible_before = os.stat(
                name,
                dir_fd=parent_fd,
                follow_symlinks=False,
            )
        except OSError as error:
            raise ValidationError(
                "P75A205_SOURCE_DRIFT",
                f"visible identity unavailable: {relative}",
            ) from error
        require(
            stat.S_ISREG(before.st_mode)
            and stat.S_ISREG(visible_before.st_mode),
            "P75A204_UNSAFE_PATH",
            f"not a regular file: {relative}",
        )
        require(
            before.st_nlink == 1
            and visible_before.st_nlink == 1,
            "P75A204_UNSAFE_PATH",
            f"link count is not one: {relative}",
        )
        require(
            before.st_size <= byte_cap,
            "P75A204_UNSAFE_PATH",
            f"file cap exceeded: {relative}",
        )
        identity = stat_identity(before)
        require(
            identity == stat_identity(visible_before),
            "P75A205_SOURCE_DRIFT",
            f"visible/open identity mismatch: {relative}",
        )

        chunks: list[bytes] = []
        total = 0
        while True:
            try:
                chunk = os.read(descriptor, 1024 * 1024)
            except OSError as error:
                raise ValidationError(
                    "P75A205_SOURCE_DRIFT",
                    f"read failed during capture: {relative}",
                ) from error
            if not chunk:
                break
            total += len(chunk)
            require(
                total <= byte_cap,
                "P75A204_UNSAFE_PATH",
                f"read cap exceeded: {relative}",
            )
            chunks.append(chunk)
        raw = b"".join(chunks)

        after = os.fstat(descriptor)
        try:
            visible_after = os.stat(
                name,
                dir_fd=parent_fd,
                follow_symlinks=False,
            )
        except OSError as error:
            raise ValidationError(
                "P75A205_SOURCE_DRIFT",
                f"visible identity drifted: {relative}",
            ) from error
        require(
            identity
            == stat_identity(after)
            == stat_identity(visible_after),
            "P75A205_SOURCE_DRIFT",
            f"identity drift during read: {relative}",
        )
        require(
            len(raw) == before.st_size,
            "P75A205_SOURCE_DRIFT",
            f"short or extended read: {relative}",
        )
        require(
            not raw.startswith(b"\xef\xbb\xbf")
            and b"\r" not in raw
            and (
                raw.endswith(b"\n")
                if require_terminal_lf
                else not raw.endswith(b"\n")
            ),
            "P75A204_UNSAFE_PATH",
            f"noncanonical source bytes: {relative}",
        )
        row = {
            "path": relative,
            "sha256": sha256(raw),
            **identity,
        }
        return raw, row
    finally:
        if descriptor >= 0:
            os.close(descriptor)
        os.close(parent_fd)


def capture_once(
    root_fd: int,
    caps: dict[str, int],
    no_terminal_lf: frozenset[str] = frozenset(),
) -> tuple[dict[str, bytes], list[dict[str, Any]]]:
    raws: dict[str, bytes] = {}
    rows: list[dict[str, Any]] = []
    for relative in sorted(caps):
        raw, row = capture_one(
            root_fd,
            relative,
            caps[relative],
            relative not in no_terminal_lf,
        )
        raws[relative] = raw
        rows.append(row)
    return raws, rows


def stable_capture_manifest(
    rows: list[dict[str, Any]],
    excludes: set[str],
) -> bytes:
    return canonical_json([
        {
            "path": row["path"],
            "sha256": row["sha256"],
            "size": row["size"],
        }
        for row in rows
        if row["path"] not in excludes
    ])


def capture_twice(
    root_fd: int,
    caps: dict[str, int],
    digest_excludes: set[str],
    no_terminal_lf: frozenset[str] = frozenset(),
) -> tuple[
    dict[str, bytes],
    list[dict[str, Any]],
    str,
    str,
]:
    first_raws, first_rows = capture_once(
        root_fd,
        caps,
        no_terminal_lf,
    )
    second_raws, second_rows = capture_once(
        root_fd,
        caps,
        no_terminal_lf,
    )
    first_manifest = stable_capture_manifest(
        first_rows,
        digest_excludes,
    )
    second_manifest = stable_capture_manifest(
        second_rows,
        digest_excludes,
    )
    capture_a = domain_hash(
        b"TETRA_SECURITY_SOURCE_CAPTURE_V1\x00",
        first_manifest,
    )
    capture_b = domain_hash(
        b"TETRA_SECURITY_SOURCE_CAPTURE_V1\x00",
        second_manifest,
    )
    require(
        first_raws == second_raws
        and first_rows == second_rows
        and capture_a == capture_b,
        "P75A205_SOURCE_DRIFT",
        "two ordered captures differ",
    )
    return first_raws, first_rows, capture_a, capture_b


def validate_graph_shape(graph: Any) -> None:
    require(
        isinstance(graph, dict) and set(graph) == ROOT_KEYS,
        "P75A203_INVENTORY_MISMATCH",
        "graph root members",
    )
    require(
        graph["schema"] == GRAPH_SCHEMA_VALUE
        and graph["architecture_state"] == "DECIDED"
        and graph["claim_scope"] == "ARCHITECTURE_ONLY",
        "P75A203_INVENTORY_MISMATCH",
        "graph identity",
    )
    nodes = graph["nodes"]
    edges = graph["edges"]
    require(
        isinstance(nodes, list)
        and len(nodes) == NODE_COUNT
        and isinstance(edges, list)
        and len(edges) == EDGE_COUNT,
        "P75A203_INVENTORY_MISMATCH",
        "graph cardinality",
    )

    node_ids: list[str] = []
    owner_ordinals: list[tuple[str, int]] = []
    for node in nodes:
        require(
            isinstance(node, dict) and set(node) == NODE_KEYS,
            "P75A203_INVENTORY_MISMATCH",
            "node members",
        )
        node_id = node["id"]
        owner = node["implementation_owner_task"]
        ordinal = node["owner_output_ordinal"]
        marker = node["marker"]
        projection_bytes = node["projection_bytes"]
        projection_digest = node["projection_sha256"]
        require(
            isinstance(node_id, str)
            and TOKEN.fullmatch(node_id) is not None,
            "P75A203_INVENTORY_MISMATCH",
            "node id",
        )
        normalized_relative(node["path"])
        require(
            isinstance(marker, str)
            and marker.isascii()
            and 0 < len(marker.encode("ascii")) <= MAX_MARKER_BYTES
            and TOKEN.fullmatch(marker) is not None,
            "P75A203_INVENTORY_MISMATCH",
            f"marker {node_id}",
        )
        require(
            isinstance(node["decision_id"], str)
            and 0 < len(node["decision_id"]) <= 128,
            "P75A203_INVENTORY_MISMATCH",
            f"decision {node_id}",
        )
        require(
            isinstance(owner, str)
            and OWNER_TASK.fullmatch(owner) is not None,
            "P75A203_INVENTORY_MISMATCH",
            f"owner {node_id}",
        )
        require(
            isinstance(ordinal, int)
            and not isinstance(ordinal, bool)
            and 1 <= ordinal <= 8,
            "P75A208_OWNER_ORDER",
            f"owner ordinal {node_id}",
        )
        require(
            isinstance(projection_bytes, int)
            and not isinstance(projection_bytes, bool)
            and 1 <= projection_bytes <= MAX_SOURCE_BYTES,
            "P75A203_INVENTORY_MISMATCH",
            f"projection bytes {node_id}",
        )
        require(
            isinstance(projection_digest, str)
            and HEX64.fullmatch(projection_digest) is not None,
            "P75A203_INVENTORY_MISMATCH",
            f"projection digest {node_id}",
        )
        node_ids.append(node_id)
        owner_ordinals.append((owner, ordinal))

    require(
        node_ids == sorted(node_ids)
        and len(node_ids) == len(set(node_ids)),
        "P75A203_INVENTORY_MISMATCH",
        "node order or uniqueness",
    )
    require(
        len(owner_ordinals) == len(set(owner_ordinals)),
        "P75A208_OWNER_ORDER",
        "duplicate same-task output ordinal",
    )

    edge_rows: list[tuple[str, str, str]] = []
    node_set = set(node_ids)
    for edge in edges:
        require(
            isinstance(edge, dict) and set(edge) == EDGE_KEYS,
            "P75A203_INVENTORY_MISMATCH",
            "edge members",
        )
        producer = edge["producer"]
        consumer = edge["consumer"]
        purpose = edge["purpose"]
        require(
            isinstance(producer, str)
            and isinstance(consumer, str)
            and isinstance(purpose, str)
            and producer in node_set
            and consumer in node_set
            and producer != consumer
            and TOKEN.fullmatch(purpose) is not None,
            "P75A203_INVENTORY_MISMATCH",
            "edge endpoint or purpose",
        )
        edge_rows.append((producer, consumer, purpose))
    require(
        edge_rows == sorted(edge_rows)
        and len(edge_rows) == len(set(edge_rows)),
        "P75A203_INVENTORY_MISMATCH",
        "edge order or uniqueness",
    )
    require_acyclic(
        node_ids,
        [(producer, consumer) for producer, consumer, _ in edge_rows],
        "P75A210_CYCLE",
        "authority graph cycle",
    )


def require_acyclic(
    nodes: list[str],
    edges: list[tuple[str, str]],
    code: str,
    detail: str,
) -> None:
    indegree = {node: 0 for node in nodes}
    outgoing: dict[str, list[str]] = defaultdict(list)
    for producer, consumer in edges:
        require(
            producer in indegree and consumer in indegree,
            code,
            detail,
        )
        indegree[consumer] += 1
        outgoing[producer].append(consumer)
    ready = deque(sorted(
        node for node, count in indegree.items() if count == 0
    ))
    visited: list[str] = []
    while ready:
        node = ready.popleft()
        visited.append(node)
        for consumer in sorted(outgoing[node]):
            indegree[consumer] -= 1
            if indegree[consumer] == 0:
                ready.append(consumer)
    require(len(visited) == len(nodes), code, detail)


def validate_graph_schema(
    schema: Any,
    graph: dict[str, Any],
) -> None:
    try:
        properties = schema["properties"]
        node_array = properties["nodes"]
        edge_array = properties["edges"]
        require(
            schema["$schema"]
            == "https://json-schema.org/draft/2020-12/schema"
            and schema["additionalProperties"] is False,
            "P75A202_SCHEMA_MISMATCH",
            "graph schema identity",
        )
        require(
            node_array["minItems"] == NODE_COUNT
            and node_array["maxItems"] == NODE_COUNT
            and node_array["items"] is False,
            "P75A202_SCHEMA_MISMATCH",
            "node schema cardinality",
        )
        require(
            edge_array["minItems"] == EDGE_COUNT
            and edge_array["maxItems"] == EDGE_COUNT
            and edge_array["items"] is False,
            "P75A202_SCHEMA_MISMATCH",
            "edge schema cardinality",
        )
        node_refs = [
            item["$ref"].split("node_", 1)[1]
            for item in node_array["prefixItems"]
        ]
        require(
            node_refs == [node["id"] for node in graph["nodes"]],
            "P75A202_SCHEMA_MISMATCH",
            "node schema inventory",
        )
        schema_edges: list[tuple[str, str, str]] = []
        for item in edge_array["prefixItems"]:
            row = item["allOf"][1]["properties"]
            schema_edges.append((
                row["producer"]["const"],
                row["consumer"]["const"],
                row["purpose"]["const"],
            ))
        graph_edges = [
            (edge["producer"], edge["consumer"], edge["purpose"])
            for edge in graph["edges"]
        ]
        require(
            schema_edges == graph_edges,
            "P75A202_SCHEMA_MISMATCH",
            "edge schema inventory",
        )
        definitions = schema["$defs"]
        for node in graph["nodes"]:
            row = definitions[
                "node_" + node["id"]
            ]["allOf"][1]["properties"]
            expected = {
                "decision_id": node["decision_id"],
                "id": node["id"],
                "implementation_owner_task":
                    node["implementation_owner_task"],
                "marker": node["marker"],
                "owner_output_ordinal":
                    node["owner_output_ordinal"],
                "path": node["path"],
            }
            actual = {
                key: row[key]["const"]
                for key in expected
            }
            require(
                actual == expected,
                "P75A202_SCHEMA_MISMATCH",
                f"node schema binding {node['id']}",
            )
    except (KeyError, TypeError, IndexError) as error:
        raise ValidationError(
            "P75A202_SCHEMA_MISMATCH",
            "malformed exact graph schema",
        ) from error


def validate_report_schema(schema: Any) -> None:
    try:
        properties = schema["properties"]
        require(
            schema["$schema"]
            == "https://json-schema.org/draft/2020-12/schema"
            and schema["additionalProperties"] is False
            and set(properties) == SUCCESS_KEYS
            and set(schema["required"]) == SUCCESS_KEYS,
            "P75A202_SCHEMA_MISMATCH",
            "report member set",
        )
        constants = {
            "schema": REPORT_SCHEMA,
            "status": "PLAN_CONSISTENT",
            "code": "P75A200_PLAN_CONSISTENT",
            "claim_scope": "ARCHITECTURE_ONLY",
            "implementation_evidence": "NOT_EVALUATED",
            "runtime_evidence": "NOT_EVALUATED",
            "authority_count": NODE_COUNT,
            "authority_edge_count": EDGE_COUNT,
            "detail":
                "ALL_18_AUTHORITIES_AND_37_EDGES_CONSISTENT",
        }
        for key, value in constants.items():
            require(
                properties[key]["const"] == value,
                "P75A202_SCHEMA_MISMATCH",
                f"report constant {key}",
            )
    except (KeyError, TypeError) as error:
        raise ValidationError(
            "P75A202_SCHEMA_MISMATCH",
            "malformed exact report schema",
        ) from error


def extract_marker_projection(
    source: bytes,
    marker_value: str,
    label: str,
) -> bytes:
    marker = marker_value.encode("ascii")
    begin = (
        b"<!-- BEGIN "
        + marker
        + b" -->\n"
        + b"\x60\x60\x60text\n"
    )
    end = (
        b"\x60\x60\x60\n"
        + b"<!-- END "
        + marker
        + b" -->"
    )
    require(
        source.count(begin) == 1 and source.count(end) == 1,
        "P75A206_PROJECTION_MISMATCH",
        f"marker framing {label}",
    )
    start = source.index(begin) + len(begin)
    finish = source.index(end, start)
    projection = source[start:finish]
    require(
        projection.endswith(b"\n")
        and b"\r" not in projection
        and not projection.startswith(b"\xef\xbb\xbf"),
        "P75A206_PROJECTION_MISMATCH",
        f"projection framing {label}",
    )
    try:
        projection.decode("utf-8")
    except UnicodeDecodeError as error:
        raise ValidationError(
            "P75A206_PROJECTION_MISMATCH",
            f"projection UTF-8 {label}",
        ) from error
    return projection


def extract_projections(
    graph: dict[str, Any],
    raws: dict[str, bytes],
) -> dict[str, bytes]:
    return {
        node["id"]: extract_marker_projection(
            raws[node["path"]],
            node["marker"],
            node["id"],
        )
        for node in graph["nodes"]
    }


def validate_graph_contract_projection(source: bytes) -> None:
    projection = extract_marker_projection(
        source,
        "SECURITY_AUTHORITY_GRAPH_V2",
        "SECURITY_AUTHORITY_GRAPH_V2",
    )
    require(
        len(projection) == GRAPH_CONTRACT_PROJECTION_BYTES
        and sha256(projection)
        == EXPECTED_GRAPH_CONTRACT_PROJECTION_SHA256,
        "P75A212_HASH_MISMATCH",
        "security graph contract projection",
    )
    rows = parse_binding_rows(
        projection,
        "schema=tetra.security.authority-graph-contract.v2",
    )
    require(
        rows.get("graph_sha256") == EXPECTED_GRAPH_SHA256
        and rows.get("authority_sha256") == EXPECTED_AUTHORITY_SHA256
        and rows.get("graph_value_sha256")
        == EXPECTED_GRAPH_VALUE_SHA256,
        "P75A212_HASH_MISMATCH",
        "security graph contract digest rows",
    )


def validate_parent_rows(
    graph: dict[str, Any],
    projections: dict[str, bytes],
) -> None:
    digests = {
        node["id"]: node["projection_sha256"]
        for node in graph["nodes"]
    }
    incoming: dict[str, dict[str, str]] = {
        node["id"]: {} for node in graph["nodes"]
    }
    for edge in graph["edges"]:
        incoming[edge["consumer"]][edge["producer"]] = (
            digests[edge["producer"]]
        )
    for node in graph["nodes"]:
        text = projections[node["id"]].decode("utf-8")
        rows: list[tuple[str, str]] = []
        for line in text.splitlines():
            match = PARENT_ROW.fullmatch(line)
            if match is not None:
                rows.append((match.group(1), match.group(2)))
        require(
            len(rows) == len(dict(rows))
            and dict(rows) == incoming[node["id"]],
            "P75A207_PARENT_MISMATCH",
            f"parent set {node['id']}",
        )


def validate_projection_digests(
    graph: dict[str, Any],
    projections: dict[str, bytes],
) -> None:
    for node in graph["nodes"]:
        projection = projections[node["id"]]
        require(
            len(projection) == node["projection_bytes"]
            and sha256(projection) == node["projection_sha256"],
            "P75A206_PROJECTION_MISMATCH",
            f"projection digest {node['id']}",
        )


def find_authority_payload(raw: bytes, selector: str) -> bytes:
    prefix = (selector + "\n").encode("ascii")
    matches = [
        block["payload"]
        for block in parse_authority_fences(raw)
        if block["info"] == b"text"
        and block["payload"].startswith(prefix)
    ]
    require(
        len(matches) == 1,
        "P75A216_AUTHORITY_INTERSECTION",
        f"authority payload lookup {selector}",
    )
    return matches[0]


def validate_authority_graph_intersection(
    graph: dict[str, Any],
    registry: dict[str, Any],
    digest_by_id: dict[str, str],
    payload_by_id: dict[str, bytes],
) -> None:
    nodes = {node["id"]: node for node in graph["nodes"]}
    graph_entries = [
        entry
        for entry in registry["entries"]
        if entry["authority_class"] == "SECURITY_GRAPH_PROJECTION"
    ]
    require(
        len(graph_entries) == AUTHORITY_GRAPH_INTERSECTION_COUNT,
        "P75A216_AUTHORITY_INTERSECTION",
        "security graph intersection cardinality",
    )
    seen_nodes: set[str] = set()
    for entry in graph_entries:
        verification = entry["verification"]
        node_id = verification["graph_node_id"]
        node = nodes.get(node_id)
        entry_id = entry["entry_id_sha256"]
        payload = payload_by_id.get(entry_id)
        require(
            node is not None
            and node_id not in seen_nodes
            and verification["graph_path"] == GRAPH_PATH
            and node["path"] == entry["path"]
            and node["marker"] == verification["envelope_marker"]
            and payload is not None
            and node["projection_bytes"] == len(payload)
            and node["projection_sha256"] == digest_by_id[entry_id]
            and sha256(payload) == node["projection_sha256"],
            "P75A216_AUTHORITY_INTERSECTION",
            f"security graph intersection {node_id}",
        )
        seen_nodes.add(node_id)


def parse_binding_rows(
    payload: bytes,
    selector: str,
) -> dict[str, str]:
    try:
        lines = payload.decode("ascii").removesuffix("\n").split("\n")
    except UnicodeDecodeError as error:
        raise ValidationError(
            "P75A217_AUTHORITY_BINDING",
            "non-ASCII security binding",
        ) from error
    require(
        lines and lines[0] == selector,
        "P75A217_AUTHORITY_BINDING",
        "security binding selector",
    )
    result: dict[str, str] = {}
    for line in lines:
        require(
            "=" in line,
            "P75A217_AUTHORITY_BINDING",
            "security binding row grammar",
        )
        key, value = line.split("=", 1)
        require(
            key and value and key not in result,
            "P75A217_AUTHORITY_BINDING",
            "security binding duplicate or empty row",
        )
        result[key] = value
    return result


def validate_authority_bindings(
    graph: dict[str, Any],
    graph_raw: bytes,
    registry: dict[str, Any],
    raws: dict[str, bytes],
    digest_by_id: dict[str, str],
    payload_by_id: dict[str, bytes],
) -> None:
    nodes = {node["id"]: node for node in graph["nodes"]}
    binding_entries = [
        entry
        for entry in registry["entries"]
        if entry["authority_class"] == "SECURITY_DEPENDENCY_BINDING"
    ]
    require(
        len(binding_entries) == AUTHORITY_BINDING_COUNT,
        "P75A217_AUTHORITY_BINDING",
        "security binding cardinality",
    )
    profile_entry = next(
        (
            entry
            for entry in registry["entries"]
            if entry["path"]
            == "docs/architecture/trust_bootstrap_v1.md"
            and entry["selector_lines"]
            == ["schema=tetra.actor.node-tls-credential-profile.v1"]
            and entry["lifecycle"] == "LIVE_REQUIRED"
        ),
        None,
    )
    require(
        profile_entry is not None,
        "P75A217_AUTHORITY_BINDING",
        "credential profile authority",
    )
    profile_digest = digest_by_id[profile_entry["entry_id_sha256"]]
    worker_payload = find_authority_payload(
        raws[WORKER_GEOMETRY_PATH],
        "schema=tetra.broker.worker-stack-geometry.v1",
    )
    base = {
        "broker_arena_allocator_digest":
            nodes["BROKER_ALLOCATOR"]["projection_sha256"],
        "broker_worker_stack_geometry_decision":
            "P92-BROKER-WORKER-STACK-GEOMETRY-V1",
        "broker_worker_stack_geometry_digest": sha256(worker_payload),
        "claim_scope": "ARCHITECTURE_ONLY",
        "seccomp_compiler_projection_sha256":
            nodes["SECCOMP_COMPILER"]["projection_sha256"],
    }
    expected_by_selector = {
        "schema=tetra.security.actor-distribution-binding.v3": {
            **base,
            "actor_credential_runtime_projection_sha256":
                nodes["ACTOR_CREDENTIAL_RUNTIME"]["projection_sha256"],
            "architecture_graph": GRAPH_PATH,
            "consumer": "actor_distribution_v1",
            "credential_profile_sha256": profile_digest,
            "kernel_memrt_combined_projection_sha256":
                nodes["KERNEL_MEMRT_COMBINED"]["projection_sha256"],
            "schema": "tetra.security.actor-distribution-binding.v3",
            "security_privacy_projection_sha256":
                nodes["SECURITY_PRIVACY"]["projection_sha256"],
        },
        "schema=tetra.security.execution-kernel-binding.v3": {
            **base,
            "consumer": "execution_kernel_v1",
            "schema": "tetra.security.execution-kernel-binding.v3",
            "security_authority_graph_json_sha256": sha256(graph_raw),
            "trace_isolation_bundle_sha256":
                nodes["TRACE_ISOLATION_BUNDLE"]["projection_sha256"],
        },
        "schema=tetra.security.trust-bootstrap-binding.v3": {
            **base,
            "architecture_graph": GRAPH_PATH,
            "consumer": "trust_bootstrap_v1",
            "credential_profile_sha256": profile_digest,
            "schema": "tetra.security.trust-bootstrap-binding.v3",
            "security_privacy_projection_sha256":
                nodes["SECURITY_PRIVACY"]["projection_sha256"],
            "trace_isolation_bundle_sha256":
                nodes["TRACE_ISOLATION_BUNDLE"]["projection_sha256"],
        },
    }
    seen: set[str] = set()
    for entry in binding_entries:
        selector = entry["selector_lines"][0]
        expected = expected_by_selector.get(selector)
        payload = payload_by_id.get(entry["entry_id_sha256"])
        require(
            expected is not None and payload is not None and selector not in seen,
            "P75A217_AUTHORITY_BINDING",
            "unregistered security binding selector",
        )
        require(
            parse_binding_rows(payload, selector) == expected,
            "P75A217_AUTHORITY_BINDING",
            f"security binding equality {selector}",
        )
        seen.add(selector)
    require(
        seen == set(expected_by_selector),
        "P75A217_AUTHORITY_BINDING",
        "security binding selector set",
    )


def validate_seccomp_v2_projection(
    graph: dict[str, Any],
    projections: dict[str, bytes],
) -> None:
    node = next(
        item for item in graph["nodes"]
        if item["id"] == "SECCOMP_COMPILER"
    )
    require(
        node["path"]
        == "docs/architecture/seccomp_policy_compiler_v2.md"
        and node["marker"] == "SECCOMP_POLICY_COMPILER_V2"
        and node["decision_id"] == "ADR-SECCOMP-COMPILER-V2",
        "P75A203_INVENTORY_MISMATCH",
        "seccomp v2 authority identity",
    )
    rows = frozenset(
        projections["SECCOMP_COMPILER"].decode("utf-8").splitlines()
    )
    require(
        SECCOMP_V2_REQUIRED_ROWS <= rows,
        "P75A206_PROJECTION_MISMATCH",
        "seccomp v2 closed semantics",
    )


def authority_closure(graph: dict[str, Any]) -> tuple[bytes, str]:
    preimage = bytearray(
        b"TETRA_SECURITY_AUTHORITY_CLOSURE_V2\x00"
    )
    preimage += frame("schema", graph["schema"])
    preimage += frame(
        "architecture_state",
        graph["architecture_state"],
    )
    preimage += frame("claim_scope", graph["claim_scope"])
    preimage += len(graph["nodes"]).to_bytes(4, "big")
    for node in graph["nodes"]:
        for key in (
            "id",
            "path",
            "marker",
            "decision_id",
            "implementation_owner_task",
        ):
            preimage += frame(key, node[key])
        preimage += frame(
            "owner_output_ordinal",
            node["owner_output_ordinal"].to_bytes(4, "big"),
        )
        preimage += frame(
            "projection_bytes",
            node["projection_bytes"].to_bytes(8, "big"),
        )
        preimage += frame(
            "projection_sha256",
            bytes.fromhex(node["projection_sha256"]),
        )
    preimage += len(graph["edges"]).to_bytes(4, "big")
    for edge in graph["edges"]:
        for key in ("producer", "consumer", "purpose"):
            preimage += frame(key, edge[key])
    digest = sha256(bytes(preimage))
    require(
        len(preimage) == 10378
        and digest == EXPECTED_AUTHORITY_SHA256,
        "P75A212_HASH_MISMATCH",
        "authority closure",
    )
    return bytes(preimage), digest


def validate_owner_graph(
    graph: dict[str, Any],
    task_graph: Any,
) -> bytes:
    require(
        isinstance(task_graph, dict)
        and task_graph.get("schema")
        in {
            "tetra.v1.roadmap.task-graph.v1",
            "tetra.v1.roadmap.task-graph.v2",
        }
        and isinstance(task_graph.get("task_count"), int)
        and not isinstance(task_graph.get("task_count"), bool)
        and isinstance(task_graph.get("tasks"), list)
        and task_graph["task_count"] == len(task_graph["tasks"]),
        "P75A209_OWNER_FORWARD",
        "task graph identity or cardinality",
    )
    predecessors: dict[str, list[str]] = {}
    for item in task_graph["tasks"]:
        require(
            isinstance(item, dict)
            and isinstance(item.get("id"), str)
            and isinstance(item.get("hard_predecessors"), list)
            and all(
                isinstance(value, str)
                for value in item["hard_predecessors"]
            ),
            "P75A209_OWNER_FORWARD",
            "task graph row",
        )
        task_id = item["id"]
        require(
            task_id not in predecessors,
            "P75A209_OWNER_FORWARD",
            f"duplicate task {task_id}",
        )
        predecessors[task_id] = list(item["hard_predecessors"])
    for task_id, parents in predecessors.items():
        require(
            len(parents) == len(set(parents))
            and all(parent in predecessors for parent in parents),
            "P75A209_OWNER_FORWARD",
            f"task predecessor set {task_id}",
        )
    require_acyclic(
        sorted(predecessors),
        [
            (parent, task_id)
            for task_id, parents in predecessors.items()
            for parent in parents
        ],
        "P75A210_CYCLE",
        "roadmap task graph cycle",
    )

    node_by_id = {
        node["id"]: node for node in graph["nodes"]
    }
    owner_tasks = {
        node["implementation_owner_task"] for node in graph["nodes"]
    }
    for node in graph["nodes"]:
        require(
            node["implementation_owner_task"] in predecessors,
            "P75A209_OWNER_FORWARD",
            f"missing owner task {node['id']}",
        )

    task_outgoing: dict[str, list[str]] = defaultdict(list)
    for consumer, parents in predecessors.items():
        for producer in parents:
            task_outgoing[producer].append(consumer)
    for consumers in task_outgoing.values():
        consumers.sort()

    ancestor_cache: dict[str, set[str]] = {}
    descendant_cache: dict[str, set[str]] = {}

    def ancestors(task: str) -> set[str]:
        if task in ancestor_cache:
            return ancestor_cache[task]
        stack = list(predecessors[task])
        visited: set[str] = set()
        while stack:
            current = stack.pop()
            if current not in visited:
                visited.add(current)
                stack.extend(predecessors[current])
        ancestor_cache[task] = visited
        return visited

    def descendants(task: str) -> set[str]:
        if task in descendant_cache:
            return descendant_cache[task]
        stack = list(task_outgoing[task])
        visited: set[str] = set()
        while stack:
            current = stack.pop()
            if current not in visited:
                visited.add(current)
                stack.extend(task_outgoing[current])
        descendant_cache[task] = visited
        return visited

    relations: list[dict[str, Any]] = []
    ancestry_tasks = set(owner_tasks)
    ancestry_edges: set[tuple[str, str]] = set()
    for edge in graph["edges"]:
        producer = node_by_id[edge["producer"]]
        consumer = node_by_id[edge["consumer"]]
        producer_owner = producer["implementation_owner_task"]
        consumer_owner = consumer["implementation_owner_task"]
        if producer_owner == consumer_owner:
            require(
                producer["owner_output_ordinal"]
                < consumer["owner_output_ordinal"],
                "P75A208_OWNER_ORDER",
                (
                    f"same-task order {edge['producer']}"
                    f" -> {edge['consumer']}"
                ),
            )
            relation = "SAME_TASK_ORDINAL"
        else:
            require(
                producer_owner in ancestors(consumer_owner),
                "P75A209_OWNER_FORWARD",
                (
                    f"owner forward {edge['producer']}"
                    f" -> {edge['consumer']}"
                ),
            )
            relation = "ANCESTOR"
            path_tasks = (
                {producer_owner} | descendants(producer_owner)
            ) & ({consumer_owner} | ancestors(consumer_owner))
            ancestry_tasks.update(path_tasks)
            ancestry_edges.update(
                (producer_task, consumer_task)
                for consumer_task in path_tasks
                for producer_task in predecessors[consumer_task]
                if producer_task in path_tasks
            )
        relations.append({
            "consumer": edge["consumer"],
            "consumer_owner": consumer_owner,
            "producer": edge["producer"],
            "producer_owner": producer_owner,
            "relation": relation,
        })

    projection = {
        "ancestry_edges": [
            {
                "consumer": consumer,
                "producer": producer,
            }
            for producer, consumer in sorted(ancestry_edges)
        ],
        "ancestry_tasks": sorted(ancestry_tasks),
        "nodes": [
            {
                "id": node["id"],
                "ordinal": node["owner_output_ordinal"],
                "owner": node["implementation_owner_task"],
            }
            for node in graph["nodes"]
        ],
        "relations": relations,
        "schema":
            "tetra.security.owner-ancestry-projection.v1",
    }
    return canonical_json(projection)


def validate_self_identity(
    root: Path,
    rows: list[dict[str, Any]],
) -> None:
    row = next(
        (item for item in rows if item["path"] == VALIDATOR_PATH),
        None,
    )
    require(
        row is not None,
        "P75A205_SOURCE_DRIFT",
        "validator source missing from capture",
    )
    try:
        require(
            _EXECUTED_SOURCE_FD >= 0
            and _EXECUTED_SOURCE_STAT is not None
            and _EXECUTED_SOURCE_ERRNO is None,
            "P75A205_SOURCE_DRIFT",
            "loaded validator source was not pinned",
        )
        executed = os.fstat(_EXECUTED_SOURCE_FD)
    except OSError as error:
        raise ValidationError(
            "P75A205_SOURCE_DRIFT",
            "cannot stat pinned loaded validator",
        ) from error
    loaded_identity = stat_identity(_EXECUTED_SOURCE_STAT)
    require(
        stat.S_ISREG(_EXECUTED_SOURCE_STAT.st_mode)
        and _EXECUTED_SOURCE_STAT.st_nlink == 1
        and loaded_identity == stat_identity(executed)
        and all(row[key] == value for key, value in loaded_identity.items())
        and Path(os.path.abspath(__file__))
        == root / VALIDATOR_PATH,
        "P75A205_SOURCE_DRIFT",
        "captured validator is not executed validator",
    )


def architecture_input_digest(
    raws: dict[str, bytes],
    owner_projection: bytes,
    capture_rows: list[dict[str, Any]],
    graph_path: str,
    graph_schema_path: str,
    report_schema_path: str,
    task_graph_path: str,
) -> str:
    preimage = bytearray(b"TETRA_SECURITY_ARCH_INPUT_V2\x00")
    for label, path in (
        ("graph_file", graph_path),
        ("graph_schema", graph_schema_path),
        ("report_schema", report_schema_path),
        ("validator_source", VALIDATOR_PATH),
        ("independent_test_source", TEST_PATH),
    ):
        preimage += frame(label, raws[path])
    preimage += frame("owner_projection", owner_projection)
    preimage += frame(
        "capture_manifest",
        stable_capture_manifest(
            capture_rows,
            {task_graph_path},
        ),
    )
    return sha256(bytes(preimage))


def validate_success_report(report: dict[str, Any]) -> None:
    require(
        set(report) == SUCCESS_KEYS
        and report["schema"] == REPORT_SCHEMA
        and report["status"] == "PLAN_CONSISTENT"
        and report["code"] == "P75A200_PLAN_CONSISTENT"
        and report["claim_scope"] == "ARCHITECTURE_ONLY"
        and report["implementation_evidence"] == "NOT_EVALUATED"
        and report["runtime_evidence"] == "NOT_EVALUATED"
        and report["authority_count"] == NODE_COUNT
        and report["authority_edge_count"] == EDGE_COUNT
        and report["detail"]
        == "ALL_18_AUTHORITIES_AND_37_EDGES_CONSISTENT",
        "P75A202_SCHEMA_MISMATCH",
        "success report schema",
    )
    for key in (
        "architecture_graph_sha256",
        "architecture_authority_sha256",
        "capture_a_sha256",
        "capture_b_sha256",
        "input_sha256",
    ):
        require(
            isinstance(report[key], str)
            and HEX64.fullmatch(report[key]) is not None,
            "P75A202_SCHEMA_MISMATCH",
            f"success digest {key}",
        )
    require(
        report["capture_a_sha256"]
        == report["capture_b_sha256"],
        "P75A211_CAPTURE_REPLAY",
        "capture report digests differ",
    )


def publish_create_only(
    root_fd: int,
    relative: str,
    raw: bytes,
) -> None:
    parent_fd = -1
    stage_fd = -1
    descriptor = -1
    name = ""
    stage_name = ""
    stage_file = "report.json"
    published = False
    try:
        parent_fd, name = open_parent(root_fd, relative)
        entropy = os.getrandom(16)
        require(
            len(entropy) == 16,
            "P75A213_REPORT_PUBLICATION",
            "short staging entropy",
        )
        stage_name = ".p75-stage-" + entropy.hex()
        os.mkdir(stage_name, 0o700, dir_fd=parent_fd)
        stage_fd = openat2_component(
            parent_fd,
            stage_name,
            O_PATH | os.O_DIRECTORY | os.O_CLOEXEC,
        )
        flags = (
            os.O_WRONLY
            | os.O_CREAT
            | os.O_EXCL
            | os.O_CLOEXEC
            | os.O_NOFOLLOW
        )
        descriptor = os.open(
            stage_file,
            flags,
            0o600,
            dir_fd=stage_fd,
        )
        before = os.fstat(descriptor)
        require(
            stat.S_ISREG(before.st_mode)
            and before.st_nlink == 1
            and before.st_size == 0,
            "P75A213_REPORT_PUBLICATION",
            "invalid private staging file",
        )
        cursor = 0
        while cursor < len(raw):
            written = os.write(descriptor, raw[cursor:])
            require(
                written > 0,
                "P75A213_REPORT_PUBLICATION",
                "zero-byte report write",
            )
            cursor += written
        os.fsync(descriptor)
        after = os.fstat(descriptor)
        require(
            stat.S_ISREG(after.st_mode)
            and after.st_nlink == 1
            and after.st_size == len(raw),
            "P75A213_REPORT_PUBLICATION",
            "invalid staged report identity",
        )
        rename_noreplace(stage_fd, stage_file, parent_fd, name)
        published = True
    except OSError as error:
        raise ValidationError(
            "P75A213_REPORT_PUBLICATION",
            f"atomic publication failed: errno {error.errno}",
        ) from error
    finally:
        if descriptor >= 0:
            try:
                os.close(descriptor)
            except OSError:
                pass
        if not published and stage_fd >= 0:
            try:
                os.unlink(stage_file, dir_fd=stage_fd)
            except OSError:
                pass
        if stage_fd >= 0:
            try:
                os.close(stage_fd)
            except OSError:
                pass
        if stage_name and parent_fd >= 0:
            try:
                os.rmdir(stage_name, dir_fd=parent_fd)
            except OSError:
                pass
        if parent_fd >= 0:
            try:
                os.close(parent_fd)
            except OSError:
                pass


def acquire_authority_publication_lock(
    root_fd: int,
) -> tuple[int, dict[str, int]]:
    parent_fd = -1
    descriptor = -1
    try:
        parent_fd, name = open_parent(root_fd, AUTHORITY_PUBLICATION_LOCK_PATH)
        descriptor = openat2_component(
            parent_fd,
            name,
            os.O_RDONLY | os.O_CLOEXEC | os.O_NOFOLLOW | os.O_NONBLOCK,
        )
        root_status = os.fstat(root_fd)
        before = os.fstat(descriptor)
        require(
            stat.S_ISREG(before.st_mode)
            and before.st_dev == root_status.st_dev
            and before.st_nlink == 1
            and before.st_size == len(AUTHORITY_PUBLICATION_LOCK_BYTES)
            and not os.listxattr(descriptor),
            "P75A214_AUTHORITY_REGISTRY",
            "unsafe authority publication lock identity",
        )
        try:
            fcntl.flock(descriptor, fcntl.LOCK_SH | fcntl.LOCK_NB)
        except BlockingIOError as error:
            raise ValidationError(
                "P75A214_AUTHORITY_REGISTRY", "AUTHORITY_BUSY",
            ) from error
        os.lseek(descriptor, 0, os.SEEK_SET)
        require(
            os.read(descriptor, len(AUTHORITY_PUBLICATION_LOCK_BYTES) + 1)
            == AUTHORITY_PUBLICATION_LOCK_BYTES,
            "P75A214_AUTHORITY_REGISTRY",
            "authority publication lock bytes differ",
        )
        after = os.fstat(descriptor)
        identity = stat_identity(after)
        require(
            identity == stat_identity(before),
            "P75A214_AUTHORITY_REGISTRY",
            "authority publication lock identity drift",
        )
        return descriptor, identity
    finally:
        if parent_fd >= 0:
            os.close(parent_fd)
        if descriptor >= 0 and 'identity' not in locals():
            os.close(descriptor)


def verify_authority_publication_lock(
    root_fd: int,
    descriptor: int,
    identity: dict[str, int],
) -> None:
    os.lseek(descriptor, 0, os.SEEK_SET)
    require(
        os.read(descriptor, len(AUTHORITY_PUBLICATION_LOCK_BYTES) + 1)
        == AUTHORITY_PUBLICATION_LOCK_BYTES
        and stat_identity(os.fstat(descriptor)) == identity,
        "P75A214_AUTHORITY_REGISTRY",
        "authority publication lock changed while held",
    )
    parent_fd = -1
    visible_fd = -1
    try:
        parent_fd, name = open_parent(root_fd, AUTHORITY_PUBLICATION_LOCK_PATH)
        visible_fd = openat2_component(
            parent_fd,
            name,
            os.O_RDONLY | os.O_CLOEXEC | os.O_NOFOLLOW | os.O_NONBLOCK,
        )
        os.lseek(visible_fd, 0, os.SEEK_SET)
        require(
            stat_identity(os.fstat(visible_fd)) == identity
            and os.read(
                visible_fd, len(AUTHORITY_PUBLICATION_LOCK_BYTES) + 1,
            ) == AUTHORITY_PUBLICATION_LOCK_BYTES,
            "P75A214_AUTHORITY_REGISTRY",
            "authority publication lock path identity changed",
        )
    finally:
        if visible_fd >= 0:
            os.close(visible_fd)
        if parent_fd >= 0:
            os.close(parent_fd)


def validate(
    root: Path,
    root_fd: int,
    graph_path: str,
    graph_schema_path: str,
    report_schema_path: str,
    task_graph_path: str,
) -> dict[str, Any]:
    no_terminal_lf = frozenset({
        AUTHORITY_REGISTRY_ARCHIVE_PATH,
        AUTHORITY_REGISTRY_PATH,
        AUTHORITY_REGISTRY_SCHEMA_PATH,
    })
    bootstrap_caps = {
        graph_path: MAX_GRAPH_BYTES,
        AUTHORITY_REGISTRY_ARCHIVE_PATH: MAX_SCHEMA_BYTES,
        AUTHORITY_REGISTRY_PATH: MAX_SCHEMA_BYTES,
        AUTHORITY_REGISTRY_SCHEMA_PATH: MAX_SCHEMA_BYTES,
    }
    bootstrap_raws, _bootstrap_rows = capture_once(
        root_fd,
        bootstrap_caps,
        no_terminal_lf,
    )
    graph_raw = bootstrap_raws[graph_path]
    graph = parse_json(
        graph_raw,
        "P75A201_JSON_INVALID",
        graph_path,
        forbid_null=True,
    )
    validate_graph_shape(graph)
    require(
        sha256(graph_raw) == EXPECTED_GRAPH_SHA256,
        "P75A203_INVENTORY_MISMATCH",
        "exact graph instance digest",
    )
    graph_value = canonical_json(graph)
    require(
        len(graph_value) == GRAPH_VALUE_BYTES
        and domain_hash(
            b"TETRA_SECURITY_AUTHORITY_GRAPH_VALUE_V2\x00",
            graph_value,
        )
        == EXPECTED_GRAPH_VALUE_SHA256,
        "P75A212_HASH_MISMATCH",
        "semantic graph value",
    )
    _authority_preimage, authority_digest = authority_closure(graph)
    registry = validate_authority_registry(
        bootstrap_raws[AUTHORITY_REGISTRY_PATH],
        bootstrap_raws[AUTHORITY_REGISTRY_SCHEMA_PATH],
    )

    caps = {
        graph_path: MAX_GRAPH_BYTES,
        graph_schema_path: MAX_SCHEMA_BYTES,
        GRAPH_CONTRACT_PATH: MAX_SOURCE_BYTES,
        report_schema_path: MAX_SCHEMA_BYTES,
        task_graph_path: MAX_SOURCE_BYTES,
        AUTHORITY_REGISTRY_PATH: MAX_SCHEMA_BYTES,
        AUTHORITY_REGISTRY_SCHEMA_PATH: MAX_SCHEMA_BYTES,
        AUTHORITY_REGISTRY_ARCHIVE_PATH: MAX_SCHEMA_BYTES,
        WORKER_GEOMETRY_PATH: MAX_SOURCE_BYTES,
        VALIDATOR_PATH: MAX_SOURCE_BYTES,
        TEST_PATH: MAX_SOURCE_BYTES,
    }
    for node in graph["nodes"]:
        caps[node["path"]] = MAX_SOURCE_BYTES
    for document in registry["documents"]:
        caps[document["path"]] = MAX_SOURCE_BYTES

    raws, rows, capture_a, capture_b = capture_twice(
        root_fd,
        caps,
        {task_graph_path},
        no_terminal_lf,
    )
    require(
        raws[graph_path] == graph_raw,
        "P75A205_SOURCE_DRIFT",
        "graph changed after bootstrap",
    )
    require(
        raws[AUTHORITY_REGISTRY_PATH]
        == bootstrap_raws[AUTHORITY_REGISTRY_PATH]
        and raws[AUTHORITY_REGISTRY_SCHEMA_PATH]
        == bootstrap_raws[AUTHORITY_REGISTRY_SCHEMA_PATH],
        "P75A205_SOURCE_DRIFT",
        "authority registry changed after bootstrap",
    )
    require(
        sha256(raws[AUTHORITY_REGISTRY_ARCHIVE_PATH])
        == AUTHORITY_REGISTRY_ARCHIVE_SHA256
        and len(raws[AUTHORITY_REGISTRY_ARCHIVE_PATH])
        == AUTHORITY_REGISTRY_ARCHIVE_BYTES,
        "P75A214_AUTHORITY_REGISTRY",
        "authority registry predecessor archive digest",
    )
    validate_self_identity(root, rows)

    graph_schema_raw = raws[graph_schema_path]
    report_schema_raw = raws[report_schema_path]
    require(
        sha256(graph_schema_raw)
        == EXPECTED_GRAPH_SCHEMA_SHA256
        and sha256(report_schema_raw)
        == EXPECTED_REPORT_SCHEMA_SHA256,
        "P75A202_SCHEMA_MISMATCH",
        "exact schema digest",
    )
    graph_schema = parse_json(
        graph_schema_raw,
        "P75A202_SCHEMA_MISMATCH",
        graph_schema_path,
        forbid_null=True,
    )
    report_schema = parse_json(
        report_schema_raw,
        "P75A202_SCHEMA_MISMATCH",
        report_schema_path,
        forbid_null=True,
    )
    validate_graph_schema(graph_schema, graph)
    validate_report_schema(report_schema)

    projections = extract_projections(graph, raws)
    validate_graph_contract_projection(raws[GRAPH_CONTRACT_PATH])
    validate_parent_rows(graph, projections)
    validate_projection_digests(graph, projections)
    validate_seccomp_v2_projection(graph, projections)
    authority_manifest, digest_by_id, payload_by_id = (
        scan_authority_registry(registry, raws)
    )
    validate_authority_graph_intersection(
        graph,
        registry,
        digest_by_id,
        payload_by_id,
    )
    validate_authority_bindings(
        graph,
        graph_raw,
        registry,
        raws,
        digest_by_id,
        payload_by_id,
    )
    task_graph = parse_json(
        raws[task_graph_path],
        "P75A209_OWNER_FORWARD",
        task_graph_path,
        forbid_null=False,
    )
    owner_projection = validate_owner_graph(graph, task_graph)
    input_digest = architecture_input_digest(
        raws,
        owner_projection,
        rows,
        graph_path,
        graph_schema_path,
        report_schema_path,
        task_graph_path,
    )
    report = {
        "architecture_authority_sha256": authority_digest,
        "architecture_graph_sha256": sha256(graph_raw),
        "authority_count": NODE_COUNT,
        "authority_edge_count": EDGE_COUNT,
        "capture_a_sha256": capture_a,
        "capture_b_sha256": capture_b,
        "claim_scope": "ARCHITECTURE_ONLY",
        "code": "P75A200_PLAN_CONSISTENT",
        "detail":
            "ALL_18_AUTHORITIES_AND_37_EDGES_CONSISTENT",
        "implementation_evidence": "NOT_EVALUATED",
        "input_sha256": input_digest,
        "runtime_evidence": "NOT_EVALUATED",
        "schema": REPORT_SCHEMA,
        "status": "PLAN_CONSISTENT",
    }
    validate_success_report(report)
    return report


def failure_report(error: ValidationError) -> dict[str, str]:
    return {
        "code": error.code,
        "detail": error.detail,
        "schema": FAILURE_SCHEMA,
        "status": "FAIL",
    }


def main() -> int:
    parser = FailClosedArgumentParser(allow_abbrev=False)
    parser.add_argument(
        "--root",
        "--repo",
        dest="root",
        default=str(Path(__file__).resolve().parents[3]),
    )
    parser.add_argument("--json", action="store_true")
    parser.add_argument("--graph", default=GRAPH_PATH)
    parser.add_argument(
        "--graph-schema",
        default=GRAPH_SCHEMA_PATH,
    )
    parser.add_argument(
        "--report-schema",
        default=REPORT_SCHEMA_PATH,
    )
    parser.add_argument(
        "--task-graph",
        default=TASK_GRAPH_PATH,
    )
    parser.add_argument("--out")
    root_fd = -1
    authority_lock_fd = -1
    authority_lock_identity = None
    try:
        args = parser.parse_args()
        root = Path(os.path.abspath(args.root))
        graph_path = normalized_relative(args.graph)
        graph_schema_path = normalized_relative(args.graph_schema)
        report_schema_path = normalized_relative(
            args.report_schema
        )
        task_graph_path = normalized_relative(args.task_graph)
        output_path = (
            normalized_relative(args.out)
            if args.out is not None
            else None
        )
        root_fd = open_root(root)
        root_identity = validate_root_identity(root, root_fd)
        authority_lock_fd, authority_lock_identity = (
            acquire_authority_publication_lock(root_fd)
        )
        report = validate(
            root,
            root_fd,
            graph_path,
            graph_schema_path,
            report_schema_path,
            task_graph_path,
        )
        validate_root_identity(root, root_fd, root_identity)
        verify_authority_publication_lock(
            root_fd, authority_lock_fd, authority_lock_identity
        )
        raw = canonical_json(report) + b"\n"
        if output_path is not None:
            publish_create_only(root_fd, output_path, raw)
        sys.stdout.buffer.write(raw)
        return 0
    except ValidationError as error:
        raw = canonical_json(failure_report(error)) + b"\n"
        sys.stdout.buffer.write(raw)
        return 1
    except Exception:
        error = ValidationError(
            "P75A299_INTERNAL",
            "unexpected validator failure",
        )
        raw = canonical_json(failure_report(error)) + b"\n"
        sys.stdout.buffer.write(raw)
        return 1
    finally:
        if authority_lock_fd >= 0:
            try:
                fcntl.flock(authority_lock_fd, fcntl.LOCK_UN)
            finally:
                os.close(authority_lock_fd)
        if root_fd >= 0:
            try:
                os.close(root_fd)
            except OSError:
                pass


if __name__ == "__main__":
    raise SystemExit(main())
