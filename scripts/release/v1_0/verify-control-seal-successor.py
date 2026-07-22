#!/usr/bin/env python3
"""Verify the frozen control-seal successor schemas and deterministic ABI corpus."""

from __future__ import annotations

import argparse
import copy
import hashlib
import itertools
import json
import os
import re
import struct
import sys
import tempfile
import zlib
from pathlib import Path
from typing import Any


SEMANTIC_U64_REF = "roadmap-execution-kernel#/$defs/SemanticU64"
UINT64_MAX = 18446744073709551615
U64_RE = re.compile(r"(?:0|[1-9][0-9]*)\Z")
RAW_ROOT_DOMAIN = b"tetra.control-seal.raw-root.v2\x00"
BUNDLE_CONTRACT_DOMAIN = b"tetra.control-seal.raw-bundle-contract.v1\x00"
OFD_MATRIX_DOMAIN = b"tetra.control-seal.ofd-matrix.v1\x00"
LIFECYCLE_OBJECT_DOMAIN = b"tetra.control-seal.lifecycle-object.v1\x00"
OFD_BINDING_DOMAIN = b"tetra.control-seal.ofd-binding.v1\x00"
DIGEST_PROFILE_SEMANTIC_SHA256 = (
    "a96555734df4b6cf1902bec1ba438e42a0d0360178af5bfb29938dde63113252"
)
TERMINAL_CHANNEL_PROFILE_SEMANTIC_SHA256 = (
    "981423a4e24b42789f3c93e89e93b2974487700548589c606057a51bca25995e"
)

SCHEMA_PATHS = {
    "C2": "docs/contracts/release/control-seal-capture-contract.v2.schema.json",
    "L1": "docs/contracts/release/control-seal-evidence-launch-receipt.v1.schema.json",
    "S2": "docs/contracts/release/control-seal-snapshot-receipt.v2.schema.json",
    "X2": "docs/contracts/release/control-seal-capture-receipt.v2.schema.json",
    "Y1": "docs/contracts/release/control-seal-raw-evidence-receipt.v1.schema.json",
    "V2": "docs/contracts/release/control-seal-domain-verdict.v2.schema.json",
}

# Historical inputs remain replayable, but are never current promotion authority.
SUCCESSOR_SCHEMA_PATHS = {
    "C3": "docs/contracts/release/control-seal-capture-contract.v3.schema.json",
    "L2": "docs/contracts/release/control-seal-evidence-launch-receipt.v2.schema.json",
    "S3": "docs/contracts/release/control-seal-snapshot-receipt.v3.schema.json",
    "X3": "docs/contracts/release/control-seal-capture-receipt.v3.schema.json",
    "Y2": "docs/contracts/release/control-seal-raw-evidence-receipt.v2.schema.json",
    "V3": "docs/contracts/release/control-seal-domain-verdict.v3.schema.json",
}
SUCCESSOR_SCHEMA_IDS = {
    name: "https://tetra.invalid/schema/v1/" + Path(path).name.removesuffix(
        ".schema.json"
    )
    for name, path in SUCCESSOR_SCHEMA_PATHS.items()
}
SUCCESSOR_LEGACY_FIELDS = (
    "yama_scope",
    "ptracer_policy",
    "worker_ptracer_authorized",
    "process_vm_readv_passes",
    "process_vm_readv_successful_read_count",
    "process_vm_readv_syscall_attempt_count",
    "process_vm_readv_bytes_u64",
)
SUCCESSOR_TRANSLATIONS = {
    "proc_mem_pread64_passes": "process_vm_readv_passes",
    "proc_mem_pread64_successful_read_count": (
        "process_vm_readv_successful_read_count"
    ),
    "proc_mem_pread64_syscall_attempt_count": (
        "process_vm_readv_syscall_attempt_count"
    ),
    "proc_mem_pread64_bytes_u64": "process_vm_readv_bytes_u64",
}
SUCCESSOR_FAILURE_CODES = [
    "CSE3001_TRACE_RECEIPT",
    "CSE3002_CAPABILITY_ORDER",
    "CSE3003_DELEGATED_PROC_FD",
    "CSE3004_PROC_MEM_FMODE",
    "CSE3005_PREAD_PROFILE",
    "CSE3006_CLOSE_REVOCATION",
    "CSE3007_RAW_BUNDLE",
    "CSE3008_EQUALITY_EDGE",
    "CSE3009_SCHEMA_TRANSLATION",
    "CSE3010_RESTAMP",
]

CORPUS_DIR = Path("tools/scriptstest/release_v10/testdata/control_seal_v2")
LAYOUT_PATH = CORPUS_DIR / "control-seal-layout-v1.json"
CHAIN_PATH = CORPUS_DIR / "semantic-chain-v2.golden.json"
U64_PATH = CORPUS_DIR / "u64-boundaries-v1.json"
MUTATION_PATH = CORPUS_DIR / "mutations-v2.json"
ACTIVATION_PATH = CORPUS_DIR / "capture-worker-start-v2.hex"
MANIFEST_PATH = CORPUS_DIR / "golden-manifest-v1.json"
EXTERNAL_PATHS = {
    "C2": CORPUS_DIR / "c2-v2.golden.jcs",
    "L1": CORPUS_DIR / "l1-v1.golden.jcs",
    "S2": CORPUS_DIR / "s2-v2.golden.jcs",
    "E1": CORPUS_DIR / "e1-v1.golden.jcs",
    "X2": CORPUS_DIR / "x2-v2.golden.jcs",
    "Y1": CORPUS_DIR / "y1-v1.golden.jcs",
    "V2": CORPUS_DIR / "v2.golden.jcs",
}
RAW_BUNDLE_ZLIB_HEX_PATH = CORPUS_DIR / "raw-bundle-v1.zlib.hex"
M1_HEX_PATH = CORPUS_DIR / "m1-v1.hex"
EXECUTION_RECEIPT_SCHEMA_PATH = (
    "docs/contracts/release/v1-roadmap-execution-receipts.v1.schema.json"
)
KERNEL_SCHEMA_PATH = (
    "docs/contracts/release/v1-roadmap-execution-kernel.v1.schema.json"
)
SUCCESSOR_DECISION_PATH = (
    ".workflow/tetra-v1-roadmap-ultra-rearchitecture/decisions/"
    "ADR-CONTROL-SEAL-EVIDENCE-V1.md"
)
SUCCESSOR_VERIFIER_PATH = "scripts/release/v1_0/verify-control-seal-successor.py"
SUCCESSOR_TEST_PATH = (
    "tools/scriptstest/release_v10/control_seal_successor_semantic_test.go"
)
SUCCESSOR_ARCHITECTURE_PATHS = (
    "docs/architecture/seccomp_policy_compiler_v1.md",
    "docs/architecture/linux_x64_control_flow_security_profile_v1.md",
    "docs/architecture/execution_kernel_v1.md",
    "docs/architecture/execution_kernel_memrt_binding_v1.md",
)

GENERATION_AUTHORITY_PATHS = tuple(
    sorted(
        set(SCHEMA_PATHS.values())
        | {
            EXECUTION_RECEIPT_SCHEMA_PATH,
            KERNEL_SCHEMA_PATH,
            "docs/architecture/execution_kernel_memrt_binding_v1.md",
        }
    )
)

CSE2_CODES = [
    "CSE2001_LAUNCH_RECEIPT",
    "CSE2002_PROCESS_IDENTITY",
    "CSE2003_DESCRIPTOR_OFD",
    "CSE2004_RESULT_SEAL_LIFECYCLE",
    "CSE2005_RAW_BUNDLE_ABI",
    "CSE2006_RAW_BUNDLE_DIGEST",
    "CSE2007_EQUALITY_EDGE",
    "CSE2008_MAPPING_RANGE",
    "CSE2009_RAW_ROOT_CYCLE",
    "CSE2010_GOLDEN_DRIFT",
]


class SemanticError(RuntimeError):
    """A stable successor semantic failure."""

    def __init__(self, code: str, detail: str) -> None:
        super().__init__(f"{code}: {detail}")
        self.code = code
        self.detail = detail


def require(condition: bool, code: str, detail: str) -> None:
    if not condition:
        raise SemanticError(code, detail)


def reject_float(raw: str) -> None:
    raise ValueError(f"floating-point JSON is outside the successor corpus: {raw}")


def unique_object(pairs: list[tuple[str, Any]]) -> dict[str, Any]:
    result: dict[str, Any] = {}
    for key, value in pairs:
        if key in result:
            raise ValueError(f"duplicate JSON key: {key}")
        result[key] = value
    return result


def load_json(path: Path) -> Any:
    raw = path.read_bytes()
    if raw.startswith(b"\xef\xbb\xbf"):
        raise ValueError(f"{path}: BOM is forbidden")
    return json.loads(
        raw,
        object_pairs_hook=unique_object,
        parse_float=reject_float,
        parse_constant=reject_float,
    )


def parse_jcs_raw(raw: bytes, label: str) -> Any:
    if raw.startswith(b"\xef\xbb\xbf"):
        raise SemanticError(CSE2_CODES[0], f"{label}: JCS BOM is forbidden")
    try:
        value = json.loads(
            raw,
            object_pairs_hook=unique_object,
            parse_float=reject_float,
            parse_constant=reject_float,
        )
    except (UnicodeDecodeError, ValueError, json.JSONDecodeError) as error:
        raise SemanticError(CSE2_CODES[0], f"{label}: invalid strict JSON: {error}")
    require(raw == jcs(value), CSE2_CODES[0], f"{label}: bytes are not exact JCS")
    return value


def load_jcs(path: Path) -> tuple[Any, bytes]:
    raw = path.read_bytes()
    value = parse_jcs_raw(raw, str(path))
    return value, raw


def load_zlib_hex(path: Path) -> bytes:
    encoded = b"".join(path.read_bytes().split())
    require(bool(encoded), CSE2_CODES[4], f"{path}: compressed B1 is empty")
    try:
        compressed = bytes.fromhex(encoded.decode("ascii"))
    except (UnicodeDecodeError, ValueError) as error:
        raise SemanticError(CSE2_CODES[4], f"{path}: invalid compressed B1 hex: {error}")
    inflater = zlib.decompressobj()
    try:
        raw = inflater.decompress(compressed) + inflater.flush()
    except zlib.error as error:
        raise SemanticError(CSE2_CODES[4], f"{path}: invalid zlib stream: {error}")
    require(inflater.eof, CSE2_CODES[4], f"{path}: truncated zlib stream")
    require(not inflater.unused_data, CSE2_CODES[4], f"{path}: trailing zlib stream bytes")
    require(not inflater.unconsumed_tail, CSE2_CODES[4], f"{path}: zlib tail")
    return raw


class SchemaValidationError(ValueError):
    """A deterministic JSON Schema subset validation failure."""


def json_pointer(document: Any, pointer: str) -> Any:
    node = document
    if pointer in ("", "#"):
        return node
    fragment = pointer[1:] if pointer.startswith("#") else pointer
    require_path = fragment[1:] if fragment.startswith("/") else fragment
    for raw_part in require_path.split("/"):
        part = raw_part.replace("~1", "/").replace("~0", "~")
        if isinstance(node, list):
            node = node[int(part)]
        else:
            node = node[part]
    return node


def schema_documents(root: Path) -> dict[str, Any]:
    documents = {
        name: load_json(root / path)
        for name, path in (SCHEMA_PATHS | SUCCESSOR_SCHEMA_PATHS).items()
    }
    documents["E1"] = load_json(root / EXECUTION_RECEIPT_SCHEMA_PATH)
    documents["KERNEL"] = load_json(root / KERNEL_SCHEMA_PATH)
    return documents


def resolve_schema_ref(
    ref: str,
    current: Any,
    documents: dict[str, Any],
) -> tuple[Any, Any]:
    target, separator, fragment = ref.partition("#")
    if not target:
        document = current
    elif target == "roadmap-execution-kernel":
        document = documents["KERNEL"]
    else:
        matches = [
            document
            for document in documents.values()
            if document.get("$id") == target
            or Path(str(document.get("$id", ""))).name == Path(target).name
        ]
        if len(matches) != 1:
            raise SchemaValidationError(f"unresolved schema ref: {ref}")
        document = matches[0]
    pointer = "#" + fragment if separator else "#"
    return json_pointer(document, pointer), document


def schema_fail(path: str, detail: str) -> None:
    raise SchemaValidationError(f"{path}: {detail}")


def validate_schema_value(
    value: Any,
    schema: Any,
    current: Any,
    documents: dict[str, Any],
    path: str = "$",
) -> None:
    if schema is True:
        return
    if schema is False:
        schema_fail(path, "false schema")
    if "$ref" in schema:
        target, document = resolve_schema_ref(schema["$ref"], current, documents)
        validate_schema_value(value, target, document, documents, path)
    if "const" in schema and value != schema["const"]:
        schema_fail(path, f"const mismatch: {value!r}")
    if "enum" in schema and value not in schema["enum"]:
        schema_fail(path, f"enum mismatch: {value!r}")
    expected_type = schema.get("type")
    if expected_type == "object" and not isinstance(value, dict):
        schema_fail(path, "expected object")
    if expected_type == "array" and not isinstance(value, list):
        schema_fail(path, "expected array")
    if expected_type == "string" and not isinstance(value, str):
        schema_fail(path, "expected string")
    if expected_type == "integer" and (
        not isinstance(value, int) or isinstance(value, bool)
    ):
        schema_fail(path, "expected integer")
    if expected_type == "boolean" and not isinstance(value, bool):
        schema_fail(path, "expected boolean")
    if isinstance(value, str):
        if len(value) < schema.get("minLength", 0):
            schema_fail(path, "string is shorter than minLength")
        if "maxLength" in schema and len(value) > schema["maxLength"]:
            schema_fail(path, "string is longer than maxLength")
        if "pattern" in schema and re.fullmatch(schema["pattern"], value) is None:
            schema_fail(path, "string pattern mismatch")
    if isinstance(value, int) and not isinstance(value, bool):
        if "minimum" in schema and value < schema["minimum"]:
            schema_fail(path, "integer below minimum")
        if "maximum" in schema and value > schema["maximum"]:
            schema_fail(path, "integer above maximum")
    if isinstance(value, dict):
        required = schema.get("required", [])
        missing = [key for key in required if key not in value]
        if missing:
            schema_fail(path, f"missing required keys: {missing}")
        properties = schema.get("properties", {})
        if schema.get("additionalProperties") is False:
            extras = sorted(set(value) - set(properties))
            if extras:
                schema_fail(path, f"additional properties: {extras}")
        for key, child_schema in properties.items():
            if key in value:
                validate_schema_value(
                    value[key],
                    child_schema,
                    current,
                    documents,
                    f"{path}.{key}",
                )
    if isinstance(value, list):
        if len(value) < schema.get("minItems", 0):
            schema_fail(path, "array is shorter than minItems")
        if "maxItems" in schema and len(value) > schema["maxItems"]:
            schema_fail(path, "array is longer than maxItems")
        if schema.get("uniqueItems"):
            encoded = [jcs(item) for item in value]
            if len(encoded) != len(set(encoded)):
                schema_fail(path, "array items are not unique")
        prefix = schema.get("prefixItems", [])
        for index, child_schema in enumerate(prefix[: len(value)]):
            validate_schema_value(
                value[index],
                child_schema,
                current,
                documents,
                f"{path}[{index}]",
            )
        items = schema.get("items")
        for index in range(len(prefix), len(value)):
            if items is False:
                schema_fail(path, "array has forbidden trailing items")
            if isinstance(items, dict):
                validate_schema_value(
                    value[index],
                    items,
                    current,
                    documents,
                    f"{path}[{index}]",
                )
    if "oneOf" in schema:
        matches = 0
        for child_schema in schema["oneOf"]:
            try:
                validate_schema_value(
                    value,
                    child_schema,
                    current,
                    documents,
                    path,
                )
            except SchemaValidationError:
                continue
            matches += 1
        if matches != 1:
            schema_fail(path, f"oneOf matched {matches} branches")


def successor_schema_error(detail: str) -> None:
    raise SemanticError("CSE3009_SCHEMA_TRANSLATION", detail)


def merge_canonical(base: Any, overlay: Any) -> Any:
    if isinstance(base, dict) and isinstance(overlay, dict):
        merged = copy.deepcopy(base)
        for key, value in overlay.items():
            merged[key] = merge_canonical(merged.get(key), value)
        return merged
    return copy.deepcopy(overlay)


def canonical_schema_value(
    schema: Any,
    current: Any,
    documents: dict[str, Any],
) -> Any:
    """Build one deterministic conforming value for the supported schema subset."""
    if schema is True:
        return None
    if schema is False:
        raise SchemaValidationError("cannot construct a false schema")
    if "const" in schema:
        return copy.deepcopy(schema["const"])
    if "$ref" in schema:
        target, document = resolve_schema_ref(schema["$ref"], current, documents)
        base = canonical_schema_value(target, document, documents)
        local = {key: value for key, value in schema.items() if key != "$ref"}
        if not local:
            return base
        overlay = canonical_schema_value(local, current, documents)
        return merge_canonical(base, overlay)
    if "enum" in schema:
        return copy.deepcopy(schema["enum"][0])
    expected_type = schema.get("type")
    if expected_type == "object" or "properties" in schema:
        properties = schema.get("properties", {})
        value = {
            key: canonical_schema_value(properties[key], current, documents)
            for key in schema.get("required", properties.keys())
            if key in properties
        }
        if "oneOf" in schema:
            branch = canonical_schema_value(schema["oneOf"][0], current, documents)
            value = merge_canonical(value, branch)
        return value
    if expected_type == "array" or "prefixItems" in schema:
        prefix = schema.get("prefixItems", [])
        value = [canonical_schema_value(item, current, documents) for item in prefix]
        minimum = schema.get("minItems", len(value))
        item_schema = schema.get("items")
        while len(value) < minimum:
            if not isinstance(item_schema, dict):
                raise SchemaValidationError("array minimum lacks an item schema")
            value.append(canonical_schema_value(item_schema, current, documents))
        return value
    if expected_type == "string":
        if schema.get("minLength") == 64 and schema.get("maxLength") == 64:
            return "0" * 64
        return "0"
    if expected_type == "integer":
        return schema.get("minimum", 0)
    if expected_type == "boolean":
        return False
    if "oneOf" in schema:
        return canonical_schema_value(schema["oneOf"][0], current, documents)
    return None


def recursive_property_names(value: Any) -> set[str]:
    names: set[str] = set()
    if isinstance(value, dict):
        properties = value.get("properties")
        if isinstance(properties, dict):
            names.update(properties)
        for child in value.values():
            names.update(recursive_property_names(child))
    elif isinstance(value, list):
        for child in value:
            names.update(recursive_property_names(child))
    return names


def recursive_refs(value: Any) -> set[str]:
    refs: set[str] = set()
    if isinstance(value, dict):
        ref = value.get("$ref")
        if isinstance(ref, str):
            refs.add(ref)
        for child in value.values():
            refs.update(recursive_refs(child))
    elif isinstance(value, list):
        for child in value:
            refs.update(recursive_refs(child))
    return refs


def rejected_by_schema(
    value: Any,
    schema: Any,
    documents: dict[str, Any],
) -> bool:
    try:
        validate_schema_value(value, schema, schema, documents)
    except SchemaValidationError:
        return True
    return False


def verify_successor_schemas(root: Path, self_test: bool) -> dict[str, Any]:
    documents = schema_documents(root)
    schemas = {name: documents[name] for name in SUCCESSOR_SCHEMA_PATHS}
    canonical: dict[str, Any] = {}
    for name, schema in schemas.items():
        if schema.get("$id") != SUCCESSOR_SCHEMA_IDS[name]:
            successor_schema_error(f"{name}: noncanonical schema id")
        properties = schema.get("properties", {})
        required = schema.get("required", [])
        if schema.get("additionalProperties") is not False:
            successor_schema_error(f"{name}: root is not closed")
        if set(required) != set(properties):
            successor_schema_error(f"{name}: root required/property sets differ")
        legacy = sorted(set(SUCCESSOR_LEGACY_FIELDS) & recursive_property_names(schema))
        if legacy:
            successor_schema_error(f"{name}: legacy fields survive: {legacy}")
        historical_refs = [
            ref
            for ref in recursive_refs(schema)
            if any(Path(path).name.removesuffix(".schema.json") in ref
                   for path in SCHEMA_PATHS.values())
        ]
        if historical_refs:
            successor_schema_error(f"{name}: historical refs: {historical_refs}")
        value = canonical_schema_value(schema, schema, documents)
        try:
            validate_schema_value(value, schema, schema, documents)
        except SchemaValidationError as error:
            successor_schema_error(f"{name}: canonical instance: {error}")
        canonical[name] = value

    c3 = canonical["C3"]
    expected_lifecycle = [
        "PROTECTED_EXEC",
        "BOTH_TRACE_RECEIPTS_VERIFIED",
        "WORKLOAD_EXECUTED_WITHOUT_SENSITIVE_EVIDENCE_AUTHORITY",
        "TERMINAL_EXTENTS_SEALED_REHASHED",
        "CAPTURE_READY_SENT",
        "CAPTURE_READY_ACCEPTED",
        "BOOTSTRAP_OBJECTS_CREATED",
        "BOOTSTRAP_CAPABILITY_ENVELOPE_FROZEN",
        "BOOTSTRAP_CAPABILITIES_PREPARED",
        "BOOTSTRAP_CAPABILITIES_COMMITTED",
        "CANDIDATE_CONTROL_FD3_CLOSED_PROVED",
        "CANDIDATE_RECEIPT_SINK_ADOPTED",
        "CANDIDATE_RECEIPT_SEALED_READBACK",
        "PROC_VIEWS_OPENED",
        "PROC_FD_TRANSFER_SENT",
        "CANDIDATE_PROC_SOURCE_FDS_200_206_CLOSED_EBADF_PROVED",
        "CANDIDATE_PROC_SOURCE_CLOSE_V1_SENT",
        "WORKER_PROC_FDS_ADOPTED",
        "WORKER_PROC_ADOPTION_ACK_V2_RECEIVED",
        "CANDIDATE_DIRECT_FD196_CLOSED",
        "WORKER_DIRECT_EOF_OBSERVED_FD199_CLOSED",
        "WORKER_PROC_READY_AUTHENTICATED",
        "CANDIDATE_WSTOPPED_AND_WORKER_READY_JOINED",
        "WORKER_ACTIVATED_AFTER_JOIN",
        "SNAPSHOT_CAPTURED",
        "WORKER_PROC_FDS_CLOSED",
        "OLD_MM_REVOCATION_REPLAYED",
        "RAW_EVIDENCE_SEALED",
        "DOMAIN_VERDICT_EMITTED",
    ]
    if c3["lifecycle_order"] != expected_lifecycle:
        successor_schema_error("C3: lifecycle ordering drift")
    if c3["capture_read_operation"] != "PREAD64_DELEGATED_PROC_MEM_ONLY":
        successor_schema_error("C3: capture operation drift")
    if c3["capability_release_stage"] != "AFTER_CAPTURE_READY_ACCEPTED":
        successor_schema_error("C3: capability release precedes accepted Ready")
    if c3["capture_profile"] != {
        "passes": 2,
        "reads_per_pass": 11,
        "successful_read_count": 22,
        "syscall_attempt_count": 22,
        "bytes_per_pass_u64": "536576",
        "bytes_total_u64": "1073152",
        "retry": "FORBIDDEN",
        "short_zero_fault": "TERMINAL",
    }:
        successor_schema_error("C3: pread64 profile drift")
    ready_profile = c3["capture_ready_profile"]
    expected_ready_profile = {
        "name": "CaptureReadyV1",
        "abi": 1,
        "record_bytes": 512,
        "candidate_control_fd": 3,
        "flags_u32": 31,
        "flag_bits": {
            "SEALED_NONE1": 0,
            "THREE_EXTENTS_REHASHED": 1,
            "TERMINAL_DEADLINE_FROZEN": 2,
            "SINGLE_TASK": 3,
            "NO_RIGHTS": 4,
        },
        "task_count": 1,
        "ready_sequence_u64": "1",
        "rights_count": 0,
        "credentials_cmsg_count": 1,
        "sender_user_credentials_cmsg": "FORBIDDEN_STATIC_CALLSITE",
        "receive_flags": "MSG_CMSG_CLOEXEC",
        "sender_authentication": "ONE_KERNEL_VALIDATED_LIVE_CANDIDATE_UCRED",
        "so_peercred_as_sender_proof": "FORBIDDEN",
        "accepted_name": "CaptureReadyAcceptedV1",
        "accepted_abi": 1,
        "accepted_record_bytes": 128,
        "accepted_status_u32": 1,
        "accepted_flags_u32": 1,
        "accepted_sequence_u64": "1",
        "accepted_rights_count": 0,
        "accepted_credentials_cmsg_count": 1,
        "accepted_sender_user_credentials_cmsg": "FORBIDDEN_STATIC_CALLSITE",
        "accepted_sender_authentication": "ONE_KERNEL_VALIDATED_CONTROLLER_UCRED",
        "object_creation_after_acceptance": True,
        "digest_domain": "tetra.control-seal.capture-ready.v1\u0000",
        "accepted_digest_domain": (
            "tetra.control-seal.capture-ready-accepted.v1\u0000"
        ),
        "send_preconditions": [
            "BOTH_TRACE_RECEIPTS_VERIFIED",
            "SEALED_NONE1",
            "THREE_EXTENTS_R_NX_REHASHED",
            "SINGLE_TASK",
            "TERMINAL_DEADLINE_FROZEN_UNEXPIRED",
            "NO_RECEIPT_PROC_RESULT_AUTHORITY",
        ],
    }
    for field, expected in expected_ready_profile.items():
        if ready_profile.get(field) != expected:
            successor_schema_error(f"C3: CaptureReady {field} drift")
    expected_ready_layout = [
        (0, "u8[8]", "magic:T4CSRDY1"),
        (8, "u32", "abi"),
        (12, "u32", "bytes"),
        (16, "u32", "flags"),
        (20, "u32", "task_count"),
        (24, "u64", "ready_sequence"),
        (32, "u8[32]", "attempt_binding_sha256"),
        (64, "u8[32]", "execution_generation_id"),
        (96, "u8[32]", "candidate_identity_sha256"),
        (128, "u8[32]", "controller_identity_sha256"),
        (160, "u8[32]", "candidate_trace_sha256"),
        (192, "u8[32]", "capture_contract_sha256"),
        (224, "u8[32]", "control_page_sha256"),
        (256, "u8[32]", "evidence_page_sha256"),
        (288, "u8[32]", "plan_extent_sha256"),
        (320, "u8[32]", "terminal_state_sha256"),
        (352, "u8[32]", "receipt_sink_policy_sha256"),
        (384, "u64", "memory_root_generation"),
        (392, "u64", "lifecycle_generation"),
        (400, "u64", "terminal_evidence_sequence"),
        (408, "u64", "terminal_deadline_monotonic_ns"),
        (416, "u64", "control_page_base"),
        (424, "u64", "evidence_page_base"),
        (432, "u64", "plan_extent_base"),
        (440, "u64", "control_page_extent"),
        (448, "u64", "evidence_page_extent"),
        (456, "u64", "plan_extent"),
        (464, "u8[32]", "capture_ready_callsite_sha256"),
        (496, "u8[16]", "reserved_zero"),
    ]
    expected_ready_accepted_layout = [
        (0, "u8[8]", "magic:T4CSRAC1"),
        (8, "u32", "abi"),
        (12, "u32", "bytes"),
        (16, "u32", "status:ACCEPTED"),
        (20, "u32", "flags:NO_RIGHTS"),
        (24, "u64", "accepted_sequence"),
        (32, "u8[32]", "attempt_binding_sha256"),
        (64, "u8[32]", "capture_ready_sha256"),
        (96, "u8[32]", "controller_reauthentication_sha256"),
    ]
    for name, expected in (
        ("record_layout", expected_ready_layout),
        ("accepted_layout", expected_ready_accepted_layout),
    ):
        observed = [
            (row["offset"], row["type"], row["name"])
            for row in ready_profile.get(name, [])
        ]
        if observed != expected:
            successor_schema_error(f"C3: CaptureReady {name} drift")
    bootstrap_profile = c3["bootstrap_capability_record_profile"]
    expected_bootstrap_profile = {
        "name": "ControlSealBootstrapCapabilityEnvelopeV1",
        "abi": 1,
        "record_bytes": 2048,
        "header_bytes": 512,
        "descriptor_row_bytes": 128,
        "descriptor_row_count": 9,
        "zero_tail_bytes": 384,
        "candidate_rights_count": 3,
        "worker_rights_count": 6,
        "header_flags_u32": 31,
        "header_flag_bits": {
            "BOTH_TRACE_RECEIPTS_VERIFIED": 0,
            "CAPTURE_READY_ACCEPTED": 1,
            "DESCRIPTOR_TABLE_BOUND": 2,
            "DISTINCT_OFD_REQUIRED": 3,
            "USE_BEFORE_COMMIT_FORBIDDEN": 4,
        },
        "candidate_first_ordinal": 0,
        "worker_first_ordinal": 3,
        "candidate_packet_sequence": 0,
        "worker_packet_sequence": 1,
        "candidate_private_sink_fd": 199,
        "candidate_control_fd": 3,
        "worker_control_fd": 3,
        "control_fd_policy_flags_u32": 7,
        "commit_endpoint_mask_u32": 3,
        "prepare_status_u32": 1,
        "commit_status_u32": 1,
        "prepare_ack_abi": 1,
        "prepare_ack_bytes": 128,
        "commit_abi": 1,
        "commit_bytes": 128,
        "not_applicable_u32": 4294967295,
        "not_applicable_u64": "18446744073709551615",
        "terminal_memfd_seals_u32": 15,
        "digest_domain": "tetra.control-seal.bootstrap-envelope.v1\u0000",
        "descriptor_table_digest_domain": (
            "tetra.control-seal.bootstrap-descriptor-table.v1\u0000"
        ),
        "prepare_ack_digest_domain": (
            "tetra.control-seal.bootstrap-prepare-ack.v1\u0000"
        ),
        "prepare_ack_pair_digest_domain": (
            "tetra.control-seal.bootstrap-prepare-ack-pair.v1\u0000"
        ),
        "commit_digest_domain": "tetra.control-seal.bootstrap-commit.v1\u0000",
        "transport": "TWO_SEQPACKETS_ONE_SCM_RIGHTS_EACH_NO_PEEK",
        "transaction": "PREPARE_BOTH_ACK_BOTH_COMMIT_BOTH",
        "use_before_commit": "FORBIDDEN",
    }
    for field, expected in expected_bootstrap_profile.items():
        if bootstrap_profile.get(field) != expected:
            successor_schema_error(f"C3: bootstrap profile {field} drift")
    expected_header = [
        (0, "u8[8]", "magic:T4CSBSP1"),
        (8, "u32", "abi"),
        (12, "u32", "record_bytes"),
        (16, "u32", "header_bytes"),
        (20, "u32", "descriptor_row_bytes"),
        (24, "u32", "descriptor_row_count"),
        (28, "u32", "flags"),
        (32, "u32", "candidate_rights_count"),
        (36, "u32", "worker_rights_count"),
        (40, "u32", "candidate_first_ordinal"),
        (44, "u32", "worker_first_ordinal"),
        (48, "u8[32]", "attempt_binding_sha256"),
        (80, "u8[32]", "execution_generation_id"),
        (112, "u8[32]", "candidate_trace_sha256"),
        (144, "u8[32]", "worker_trace_sha256"),
        (176, "u8[32]", "trace_pair_sha256"),
        (208, "u8[32]", "candidate_identity_sha256"),
        (240, "u8[32]", "worker_identity_sha256"),
        (272, "u8[32]", "controller_identity_sha256"),
        (304, "u8[32]", "capture_contract_sha256"),
        (336, "u8[32]", "descriptor_table_sha256"),
        (368, "u8[32]", "source_tree_sha256"),
        (400, "u8[32]", "head_commit_sha256"),
        (432, "u64", "terminal_deadline_monotonic_ns"),
        (440, "u32", "controller_pid"),
        (444, "u32", "controller_tid"),
        (448, "u32", "candidate_sequence"),
        (452, "u32", "worker_sequence"),
        (456, "u32", "candidate_private_sink_fd"),
        (460, "u32", "candidate_control_fd"),
        (464, "u32", "worker_control_fd"),
        (468, "u32", "control_fd_policy_flags"),
        (472, "u8[32]", "capture_ready_sha256"),
        (504, "u8[8]", "reserved_zero"),
    ]
    expected_row_layout = [
        (0, "u32", "ordinal"),
        (4, "u32", "recipient"),
        (8, "u32", "target_fd"),
        (12, "u32", "role"),
        (16, "u32", "access"),
        (20, "u32", "raw_F_GETFL"),
        (24, "u32", "raw_F_GETFD"),
        (28, "u32", "initial_seals"),
        (32, "u32", "terminal_seals"),
        (36, "u32", "st_mode"),
        (40, "u32", "st_uid"),
        (44, "u32", "st_nlink"),
        (48, "u64", "st_dev"),
        (56, "u64", "st_ino"),
        (64, "u64", "initial_size"),
        (72, "u64", "terminal_size_min"),
        (80, "u64", "terminal_size_max"),
        (88, "u8[32]", "object_identity_sha256"),
        (120, "u32", "policy_flags"),
        (124, "u32", "st_gid"),
    ]
    expected_ack_layout = [
        (0, "u8[8]", "magic:T4CSACK1"),
        (8, "u32", "abi"),
        (12, "u32", "bytes"),
        (16, "u32", "endpoint_role"),
        (20, "u32", "status:PREPARED"),
        (24, "u32", "rights_count"),
        (28, "u32", "first_ordinal"),
        (32, "u8[32]", "attempt_binding_sha256"),
        (64, "u8[32]", "envelope_sha256"),
        (96, "u8[32]", "adopted_subset_sha256"),
    ]
    expected_commit_layout = [
        (0, "u8[8]", "magic:T4CSCMT1"),
        (8, "u32", "abi"),
        (12, "u32", "bytes"),
        (16, "u32", "status:COMMIT"),
        (20, "u32", "endpoint_mask"),
        (24, "u32", "candidate_rights_count"),
        (28, "u32", "worker_rights_count"),
        (32, "u8[32]", "attempt_binding_sha256"),
        (64, "u8[32]", "envelope_sha256"),
        (96, "u8[32]", "prepare_ack_pair_sha256"),
    ]
    for name, expected in (
        ("header_layout", expected_header),
        ("descriptor_row_layout", expected_row_layout),
        ("prepare_ack_layout", expected_ack_layout),
        ("commit_layout", expected_commit_layout),
    ):
        observed = [
            (row["offset"], row["type"], row["name"])
            for row in bootstrap_profile.get(name, [])
        ]
        if observed != expected:
            successor_schema_error(f"C3: bootstrap {name} drift")
    expected_enums = {
        "recipient_enum": {"CANDIDATE": 1, "WORKER": 2},
        "role_enum": {
            "RUNTIME_RECEIPT_SINK": 1,
            "BOUND_TARGET_PROC_DIRECTORY": 2,
            "CANDIDATE_PROC_TRANSFER_ENDPOINT": 3,
            "RUNTIME_RECEIPT_READER": 4,
            "CANDIDATE_ELF": 5,
            "CAPTURE_CONTRACT_AND_LINK_EVIDENCE": 6,
            "SNAPSHOT_CONTAINER_RESULT": 7,
            "SNAPSHOT_RECEIPT_RESULT": 8,
            "WORKER_PROC_TRANSFER_ENDPOINT": 9,
        },
        "access_enum": {
            "READ_WRITE_PRIVATE_WRITER": 1,
            "PATH_ONLY": 2,
            "READ_ONLY_DISTINCT_OFD": 3,
            "READ_ONLY_IMMUTABLE": 4,
            "READ_WRITE_EXCLUSIVE_RESULT_WRITER": 5,
            "SEQPACKET_SEND_RIGHTS_PASSCRED": 6,
            "SEQPACKET_RECV_RIGHTS_PASSCRED": 7,
        },
        "policy_flag_bits": {
            "SAME_RAW_OBJECT": 0,
            "DISTINCT_OFD": 1,
            "CONTENT_DIGEST_REQUIRED": 2,
            "CONTROLLER_RO_MONITOR_RETAINED": 3,
            "CLOSE_BEFORE_EXIT": 4,
            "SEQPACKET_ENDPOINT": 5,
            "PASSCRED_REQUIRED": 6,
            "EXACT_OPPOSITE_ENDPOINT_BINDING": 7,
            "EXCLUSIVE_WRITER": 8,
        },
    }
    for name, expected in expected_enums.items():
        if bootstrap_profile.get(name) != expected:
            successor_schema_error(f"C3: bootstrap {name} drift")
    bootstrap_rows = c3["bootstrap_capability_table"]
    expected_bootstrap_rows = [
        (0, "CANDIDATE", 198, "RUNTIME_RECEIPT_SINK"),
        (1, "CANDIDATE", 197, "BOUND_TARGET_PROC_DIRECTORY"),
        (2, "CANDIDATE", 196, "CANDIDATE_PROC_TRANSFER_ENDPOINT"),
        (3, "WORKER", 192, "RUNTIME_RECEIPT_READER"),
        (4, "WORKER", 193, "CANDIDATE_ELF"),
        (5, "WORKER", 194, "CAPTURE_CONTRACT_AND_LINK_EVIDENCE"),
        (6, "WORKER", 197, "SNAPSHOT_CONTAINER_RESULT"),
        (7, "WORKER", 198, "SNAPSHOT_RECEIPT_RESULT"),
        (8, "WORKER", 199, "WORKER_PROC_TRANSFER_ENDPOINT"),
    ]
    if [
        (row["ordinal"], row["recipient"], row["target_fd"], row["role"])
        for row in bootstrap_rows
    ] != expected_bootstrap_rows:
        successor_schema_error("C3: bootstrap capability ordering drift")
    if [row["policy_flags_u32"] for row in bootstrap_rows] != [
        285, 16, 240, 31, 20, 20, 284, 284, 240
    ]:
        successor_schema_error("C3: bootstrap capability policy-mask drift")
    for row in bootstrap_rows:
        if row["transfer_stage"] != "AFTER_CAPTURE_READY_ACCEPTED":
            successor_schema_error("C3: pre-Ready bootstrap capability")
        if "CLOEXEC" not in row["open_flags"]:
            successor_schema_error("C3: bootstrap capability can escape exec")
    proc_profile = c3["proc_transfer_profile"]
    expected_proc_profile = {
        "name": "CaptureFdTransferV1",
        "abi": 1,
        "record_bytes": 512,
        "sender_fd": 196,
        "receiver_fd": 199,
        "candidate_source_fds": [200, 201, 202, 203, 204, 205, 206],
        "worker_target_fds": [200, 201, 202, 203, 204, 205, 206],
        "rights_count": 7,
        "rights_cmsg_count": 1,
        "credentials_cmsg_count": 1,
        "sender_user_credentials_cmsg": "FORBIDDEN_STATIC_CALLSITE",
        "transport": "AF_UNIX_SOCK_SEQPACKET",
        "receive_flags": "MSG_CMSG_CLOEXEC",
        "sender_authentication": "ONE_KERNEL_VALIDATED_LIVE_CANDIDATE_UCRED",
        "so_peercred_as_sender_proof": "FORBIDDEN",
        "peek": "FORBIDDEN",
        "truncation": "TERMINAL",
        "candidate_control_close_abi": 1,
        "candidate_control_close_bytes": 128,
        "source_close_abi": 1,
        "source_close_record_bytes": 256,
        "source_close_count": 7,
        "source_close_bitmap_u32": 127,
        "adoption_ack_abi": 2,
        "adoption_ack_bytes": 128,
        "worker_proc_ready_abi": 1,
        "worker_proc_ready_record_bytes": 256,
        "worker_proc_ready_flags_u32": 15,
        "worker_proc_ready_flag_bits": {
            "ADOPTED": 0,
            "SOURCE_CLOSE_VERIFIED": 1,
            "WRITE_PROBE_EBADF_NO_CHANGE": 2,
            "DIRECT_CHANNEL_CLOSED": 3,
        },
        "worker_proc_ready_sequence_u32": 1,
        "flags_u32": 7,
        "flag_bits": {
            "ORDERED_RIGHTS": 0,
            "RECEIPT_SEALED_BEFORE_PROC": 1,
            "CANDIDATE_CONTROL_CLOSED": 2,
        },
        "digest_domain": "tetra.control-seal.proc-fd-transfer.v1\u0000",
        "candidate_control_close_digest_domain": (
            "tetra.control-seal.candidate-control-close.v1\u0000"
        ),
        "source_close_digest_domain": (
            "tetra.control-seal.proc-source-close.v1\u0000"
        ),
        "proc_exchange_root_digest_domain": (
            "tetra.control-seal.proc-exchange-root.v1\u0000"
        ),
        "adoption_ack_digest_domain": (
            "tetra.control-seal.proc-adoption-ack.v2\u0000"
        ),
        "channel_close_digest_domain": (
            "tetra.control-seal.proc-channel-close.v1\u0000"
        ),
        "worker_proc_ready_digest_domain": (
            "tetra.control-seal.worker-proc-ready.v1\u0000"
        ),
    }
    for field, expected in expected_proc_profile.items():
        if proc_profile.get(field) != expected:
            successor_schema_error(f"C3: proc-transfer {field} drift")
    expected_proc_layout = [
        (0, "u32", "abi"),
        (4, "u32", "bytes"),
        (8, "u32", "fd_count"),
        (12, "u32", "flags"),
        (16, "u8[32]", "attempt_binding_sha256"),
        (48, "u8[32]", "execution_generation_id"),
        (80, "u8[32]", "proc_binding_sha256"),
        (112, "u8[32]", "candidate_image_sha256"),
        (144, "u8[32]", "worker_image_sha256"),
        (176, "u32", "candidate_tgid"),
        (180, "u32", "worker_tgid"),
        (184, "u64", "candidate_starttime"),
        (192, "u8[224]", "fd_identity_sha256s"),
        (416, "u8[32]", "transfer_sha256_zeroed"),
        (448, "u8[32]", "channel_pair_sha256"),
        (480, "u8[32]", "candidate_control_close_proof_sha256"),
    ]
    expected_candidate_control_close_layout = [
        (0, "u8[8]", "magic:T4CSCCL1"),
        (8, "u32", "abi"),
        (12, "u32", "bytes"),
        (16, "u32", "closed_fd:3"),
        (20, "u32", "fcntl_errno:EBADF"),
        (24, "u64", "close_sequence"),
        (32, "u8[32]", "attempt_binding_sha256"),
        (64, "u8[32]", "fd3_channel_binding_sha256"),
        (96, "u8[32]", "bootstrap_commit_sha256"),
    ]
    expected_source_close_layout = [
        (0, "u8[8]", "magic:T4CSCLS1"),
        (8, "u32", "abi"),
        (12, "u32", "bytes"),
        (16, "u32", "source_count"),
        (20, "u32", "closed_bitmap"),
        (24, "u8[32]", "attempt_binding_sha256"),
        (56, "u8[32]", "execution_generation_id"),
        (88, "u8[32]", "candidate_identity_sha256"),
        (120, "u8[32]", "transfer_sha256"),
        (152, "u8[32]", "delegated_table_sha256"),
        (184, "u8[32]", "ordered_source_identity_set_sha256"),
        (216, "u8[32]", "close_callsite_sha256"),
        (248, "u64", "close_sequence"),
    ]
    expected_proc_ack_layout = [
        (0, "u32", "abi"),
        (4, "u32", "bytes"),
        (8, "u32", "status:PASS"),
        (12, "u32", "fd_count"),
        (16, "u8[32]", "attempt_binding_sha256"),
        (48, "u8[32]", "proc_exchange_root_sha256"),
        (80, "u8[32]", "worker_filter_sha256"),
        (112, "u8[16]", "reserved_zero"),
    ]
    expected_worker_proc_ready_layout = [
        (0, "u8[8]", "magic:T4CSWPR1"),
        (8, "u32", "abi"),
        (12, "u32", "bytes"),
        (16, "u32", "flags"),
        (20, "u32", "ready_sequence"),
        (24, "u8[32]", "attempt_binding_sha256"),
        (56, "u8[32]", "execution_generation_id"),
        (88, "u8[32]", "worker_identity_sha256"),
        (120, "u8[32]", "proc_exchange_root_sha256"),
        (152, "u8[32]", "adoption_ack_v2_sha256"),
        (184, "u8[32]", "worker_filter_sha256"),
        (216, "u8[32]", "channel_close_proof_sha256"),
        (248, "u64", "adopted_ordinal_bitmap"),
    ]
    for name, expected in (
        ("record_layout", expected_proc_layout),
        (
            "candidate_control_close_layout",
            expected_candidate_control_close_layout,
        ),
        ("source_close_layout", expected_source_close_layout),
        ("adoption_ack_layout", expected_proc_ack_layout),
        ("worker_proc_ready_layout", expected_worker_proc_ready_layout),
    ):
        observed = [
            (row["offset"], row["type"], row["name"])
            for row in proc_profile.get(name, [])
        ]
        if observed != expected:
            successor_schema_error(f"C3: proc-transfer {name} drift")
    activation_profile = c3["worker_activation_profile"]
    expected_activation_profile = {
        "name": "CaptureWorkerStartV3",
        "abi": 3,
        "record_bytes": 512,
        "worker_control_fd": 3,
        "flags_u32": 15,
        "flag_bits": {
            "WSTOPPED_PROVED": 0,
            "BOOTSTRAP_COMMITTED": 1,
            "PROC_EXCHANGE_CLOSED": 2,
            "NO_RIGHTS": 3,
        },
        "proc_fd_count": 7,
        "pread_passes": 2,
        "reads_per_pass": 11,
        "activation_sequence_u64": "1",
        "rights_count": 0,
        "credentials_cmsg_count": 1,
        "sender_user_credentials_cmsg": "FORBIDDEN_STATIC_CALLSITE",
        "sender_authentication": "ONE_KERNEL_VALIDATED_CONTROLLER_UCRED",
        "receive_flags": "MSG_CMSG_CLOEXEC",
        "digest_domain": "tetra.control-seal.capture-worker-start.v3\u0000",
        "send_preconditions": [
            "BOOTSTRAP_COMMITTED",
            "PROC_ADOPTION_ACKED",
            "PROC_SOURCE_CLOSE_VERIFIED",
            "DIRECT_PROC_CHANNEL_CLOSED",
            "WORKER_PROC_READY_AUTHENTICATED",
            "CANDIDATE_RECEIPT_SEALED",
            "CANDIDATE_WSTOPPED_PROVED",
        ],
        "close_boundary": "BEFORE_FIRST_PROC_READ",
    }
    for field, expected in expected_activation_profile.items():
        if activation_profile.get(field) != expected:
            successor_schema_error(f"C3: worker activation {field} drift")
    expected_activation_layout = [
        (0, "u8[8]", "magic:T4CSACT3"),
        (8, "u32", "abi"),
        (12, "u32", "bytes"),
        (16, "u32", "flags"),
        (20, "u32", "proc_fd_count"),
        (24, "u32", "pread_passes"),
        (28, "u32", "reads_per_pass"),
        (32, "u8[32]", "attempt_binding_sha256"),
        (64, "u8[32]", "execution_generation_id"),
        (96, "u8[32]", "candidate_identity_sha256"),
        (128, "u8[32]", "worker_proc_ready_sha256"),
        (160, "u8[32]", "controller_identity_sha256"),
        (192, "u8[32]", "trace_pair_sha256"),
        (224, "u8[32]", "bootstrap_envelope_sha256"),
        (256, "u8[32]", "bootstrap_commit_sha256"),
        (288, "u8[32]", "proc_binding_sha256"),
        (320, "u8[32]", "proc_transfer_sha256"),
        (352, "u8[32]", "proc_adoption_ack_sha256"),
        (384, "u8[32]", "stop_observation_sha256"),
        (416, "u8[32]", "capture_contract_sha256"),
        (448, "u64", "capture_deadline_monotonic_ns"),
        (456, "u64", "activation_sequence"),
        (464, "u8[32]", "snapshot_container_authority_binding_sha256"),
        (496, "u8[16]", "reserved_zero"),
    ]
    observed_activation_layout = [
        (row["offset"], row["type"], row["name"])
        for row in activation_profile.get("record_layout", [])
    ]
    if observed_activation_layout != expected_activation_layout:
        successor_schema_error("C3: worker activation record layout drift")
    terminal_profile = c3["terminal_channel_profile"]
    expected_terminal_scalars = {
        "name": "ControlSealTerminalChannelProfileV1",
        "transport": "AF_UNIX_SOCK_SEQPACKET_CLOEXEC_PASSCRED",
        "candidate_control_fd": 3,
        "worker_control_fd": 3,
        "candidate_direct_fd": 196,
        "worker_direct_fd": 199,
        "terminal_page_bytes": 4096,
        "terminal_page_count_per_process": 1,
        "terminal_page_access": "RW_NX_PRIVATE_PREALLOCATED",
        "callsite_range_form": "UNIQUE_TUPLE6_COUNT1_START_END_DIGEST",
        "existing_reactor_ranges_reused": False,
        "dynamic_seccomp_install": "FORBIDDEN",
        "allocation": "FORBIDDEN",
        "callback": "FORBIDDEN",
        "path_fallback": "FORBIDDEN",
        "second_thread": "FORBIDDEN",
        "sender_user_credentials_cmsg": "FORBIDDEN_STATIC_CALLSITE",
        "so_peercred_message_origin": "FORBIDDEN",
    }
    for field, expected in expected_terminal_scalars.items():
        if terminal_profile.get(field) != expected:
            successor_schema_error(f"C3: terminal channel {field} drift")
    terminal_profile_bytes = json.dumps(
        terminal_profile,
        ensure_ascii=False,
        separators=(",", ":"),
        sort_keys=True,
    ).encode()
    if hashlib.sha256(terminal_profile_bytes).hexdigest() != (
        TERMINAL_CHANNEL_PROFILE_SEMANTIC_SHA256
    ):
        successor_schema_error("C3: terminal channel semantic catalog drift")
    terminal_rows = terminal_profile.get("callsite_rows", [])
    if len(terminal_rows) != 17:
        successor_schema_error("C3: terminal child callsite cardinality drift")
    if [row.get("ordinal") for row in terminal_rows] != list(range(17)):
        successor_schema_error("C3: terminal child callsite ordinal drift")
    expected_final_programs = [
        "C5_R2_CONTROL_CANDIDATE_V1",
        "C6_W2_CONTROL_WORKER_V1",
        "C7_R2_CONTROL_CONTROLLER_V1",
    ]
    tasks = terminal_profile.get("successor_seccomp_tasks", {})
    if tasks.get("compiler_task_id") != "V1-041P":
        successor_schema_error("C3: seccomp compiler task ownership drift")
    if tasks.get("terminal_policy_task_id") != "V1-042S":
        successor_schema_error("C3: terminal policy task ownership drift")
    if tasks.get("predecessor") != "V1-041P_FINAL_V2_32_OBJECT_RECEIPT":
        successor_schema_error("C3: terminal policy predecessor drift")
    if tasks.get("v2_receipt_consumer") != "V1-041S":
        successor_schema_error("C3: seccomp v2 receipt consumer drift")
    if tasks.get("program_objects") != 32:
        successor_schema_error("C3: seccomp successor object count drift")
    if tasks.get("required_final_programs") != expected_final_programs:
        successor_schema_error("C3: terminal final-program inventory drift")
    projections = terminal_profile.get("required_security_projections", {})
    observed_programs = [
        projections.get(role, {}).get("program")
        for role in ("candidate", "worker", "controller")
    ]
    if observed_programs != expected_final_programs:
        successor_schema_error("C3: per-process terminal profiles drift")
    digest_profiles = c3["digest_preimage_profiles"]
    expected_digest_names = [
        "capture_ready",
        "capture_ready_accepted",
        "bootstrap_descriptor_identity",
        "bootstrap_descriptor_table",
        "bootstrap_envelope",
        "bootstrap_adopted_subset",
        "bootstrap_ack_commit",
        "proc_transfer_channel_pair",
        "kernel_credentials_observation",
        "candidate_control_close",
        "proc_transfer",
        "candidate_proc_source_close",
        "proc_exchange",
        "worker_proc_ready",
        "snapshot_authority_and_activation",
    ]
    if list(digest_profiles) != expected_digest_names:
        successor_schema_error("C3: digest-preimage profile inventory drift")
    digest_profile_bytes = json.dumps(
        digest_profiles,
        ensure_ascii=False,
        separators=(",", ":"),
        sort_keys=True,
    ).encode()
    if hashlib.sha256(digest_profile_bytes).hexdigest() != (
        DIGEST_PROFILE_SEMANTIC_SHA256
    ):
        successor_schema_error("C3: digest-preimage semantic catalog drift")
    expected_digest_domains = {
        "capture_ready": (
            "ready_domain",
            "tetra.control-seal.capture-ready.v1\u0000",
        ),
        "bootstrap_envelope": (
            "domain",
            "tetra.control-seal.bootstrap-envelope.v1\u0000",
        ),
        "proc_transfer": (
            "domain",
            "tetra.control-seal.proc-fd-transfer.v1\u0000",
        ),
        "candidate_proc_source_close": (
            "record_domain",
            "tetra.control-seal.proc-source-close.v1\u0000",
        ),
        "proc_exchange": (
            "ack_domain",
            "tetra.control-seal.proc-adoption-ack.v2\u0000",
        ),
        "worker_proc_ready": (
            "ready_domain",
            "tetra.control-seal.worker-proc-ready.v1\u0000",
        ),
    }
    for name, (field, expected) in expected_digest_domains.items():
        if digest_profiles[name].get(field) != expected:
            successor_schema_error(f"C3: digest domain {name}.{field} drift")
    rows = c3["delegated_proc_fd_table"]
    expected_rows = [
        (0, 200, "PROC_DIRECTORY", ".", "PATH_ONLY", 0),
        (1, 201, "PROC_MEM", "mem", "READ_ONLY", 30),
        (2, 202, "PROC_MAPS_A", "maps", "READ_ONLY", 0),
        (3, 203, "PROC_MAPS_B", "maps", "READ_ONLY", 0),
        (4, 204, "PROC_STAT", "stat", "READ_ONLY", 0),
        (5, 205, "PROC_STATUS_A", "status", "READ_ONLY", 0),
        (6, 206, "PROC_STATUS_B", "status", "READ_ONLY", 0),
    ]
    observed_rows = [
        (
            row["ordinal"], row["target_fd"], row["role"], row["relative_name"],
            row["access"], row["kernel_fmode_bit"],
        )
        for row in rows
    ]
    if observed_rows != expected_rows:
        successor_schema_error("C3: delegated proc-fd table drift")
    for row in rows:
        if row["transfer_stage"] != "AFTER_CANDIDATE_RECEIPT_SEALED_READBACK":
            successor_schema_error("C3: proc transfer precedes receipt seal")
        if row["write_capability"]:
            successor_schema_error("C3: writable delegated descriptor")

    l2, s3, x3, y2, v3 = (canonical[name] for name in ("L2", "S3", "X3", "Y2", "V3"))
    if not l2["trace_receipt_verified"] or l2["candidate_dumpable_u32"] != 0:
        successor_schema_error("L2: trace/dumpability invariant drift")
    if l2["capability_release_stage"] != "AFTER_CAPTURE_READY_ACCEPTED":
        successor_schema_error("L2: capability release precedes accepted Ready")
    if l2["pre_envelope_sensitive_rights_count"] != 0:
        successor_schema_error("L2: sensitive right exists before Ready")
    if not l2["candidate_control_channel_closed_before_receipt_use"]:
        successor_schema_error("L2: candidate fd3 remains live at receipt use")
    if not l2["candidate_receipt_sealed_before_proc_open"]:
        successor_schema_error("L2: proc view precedes receipt seal")
    if not l2["direct_proc_channel_closed_before_worker_ready"]:
        successor_schema_error("L2: worker Ready precedes direct-channel close")
    if l2["delegated_proc_fd_table"] != rows:
        successor_schema_error("L2: delegated fd table differs from C3")
    if l2["bootstrap_capability_table"] != bootstrap_rows:
        successor_schema_error("L2: bootstrap capability table differs from C3")
    if len(l2["bootstrap_capability_identity_sha256s"]) != 9:
        successor_schema_error("L2: bootstrap identity cardinality drift")
    if l2["bootstrap_capability_packet_order"] != [
        "CANDIDATE_CAPTURE_READY",
        "CONTROLLER_CAPTURE_READY_ACCEPTED",
        "CANDIDATE_PREPARE_WITH_ORDINALS_0_2",
        "WORKER_PREPARE_WITH_ORDINALS_3_8",
        "CANDIDATE_PREPARE_ACK",
        "WORKER_PREPARE_ACK",
        "CANDIDATE_COMMIT",
        "WORKER_COMMIT",
    ]:
        successor_schema_error("L2: bootstrap prepare/commit ordering drift")
    if l2["bootstrap_capability_transaction_status"] != (
        "READY_ACCEPTED_BOTH_PREPARED_BOTH_COMMITTED"
    ):
        successor_schema_error("L2: bootstrap transaction is not committed")
    expected_pread = {
        "proc_mem_pread64_passes": 2,
        "proc_mem_pread64_successful_read_count": 22,
        "proc_mem_pread64_syscall_attempt_count": 22,
        "proc_mem_pread64_bytes_u64": "1073152",
        "proc_mem_pread64_retry": "FORBIDDEN",
    }
    for name, value in (("S3", s3), ("V3", v3)):
        for field, expected in expected_pread.items():
            if value[field] != expected:
                successor_schema_error(f"{name}: {field} drift")
    if s3["proc_mem_fmode_bit"] != 30 or not s3["proc_mem_read_only"]:
        successor_schema_error("S3: proc-mem access invariant drift")
    if not s3["worker_control_channel_closed_before_capture"]:
        successor_schema_error("S3: worker fd3 remains live at capture")
    if not s3["direct_proc_channel_closed_before_activation"]:
        successor_schema_error("S3: direct proc channel remains live at activation")
    if not s3["candidate_source_fds_closed"] or not s3["worker_target_fds_closed"]:
        successor_schema_error("S3: descriptor closure drift")
    if s3["capture_timeout_ns_u64"] != "30000000000":
        successor_schema_error("S3: capture timeout drift")
    if not x3["old_mm_revocation_replayed"] or x3["proc_capability_live_after_capture"]:
        successor_schema_error("X3: revocation closure drift")
    if y2["domain_verdict_emitted"] or not y2["raw_evidence_sealed_before_verdict"]:
        successor_schema_error("Y2: raw/verdict separation drift")
    if y2["promotion_eligible"]:
        successor_schema_error("Y2: raw receipt became promotable")
    if v3["verdict"] != "PASS" or v3["failure_code"] != "NONE":
        successor_schema_error("V3: canonical verdict branch drift")
    if not v3["technical_promotion_eligible"]:
        successor_schema_error("V3: PASS is not technically eligible")
    if not v3["candidate_control_channel_closed_before_receipt_use"]:
        successor_schema_error("V3: candidate control-channel closure unproved")
    if not v3["direct_proc_channel_closed_before_activation"]:
        successor_schema_error("V3: direct proc-channel closure unproved")
    if v3["external_publication_authorized"]:
        successor_schema_error("V3: technical verdict authorizes publication")
    if schemas["V3"]["properties"]["failure_code"]["enum"] != (
        ["NONE"] + SUCCESSOR_FAILURE_CODES
    ):
        successor_schema_error("V3: failure-code inventory drift")

    legacy_mutations = 0
    translation_mutations = 0
    restamp_mutations = 0
    bootstrap_mutations = 0
    capture_ready_mutations = 0
    digest_preimage_mutations = 0
    source_close_mutations = 0
    control_channel_mutations = 0
    activation_mutations = 0
    if self_test:
        for name, schema in schemas.items():
            for field in SUCCESSOR_LEGACY_FIELDS:
                mutated = copy.deepcopy(canonical[name])
                mutated[field] = 0
                if not rejected_by_schema(mutated, schema, documents):
                    successor_schema_error(f"{name}: accepted legacy field {field}")
                legacy_mutations += 1
        for current_name, legacy_name in SUCCESSOR_TRANSLATIONS.items():
            mutated = copy.deepcopy(s3)
            mutated[legacy_name] = mutated.pop(current_name)
            if not rejected_by_schema(mutated, schemas["S3"], documents):
                successor_schema_error(f"S3: translated {legacy_name}")
            translation_mutations += 1
        for old_name, new_name in zip(SCHEMA_PATHS, SUCCESSOR_SCHEMA_PATHS):
            old_value, _ = load_jcs(root / EXTERNAL_PATHS[old_name])
            old_value["schema"] = canonical[new_name]["schema"]
            if not rejected_by_schema(old_value, schemas[new_name], documents):
                successor_schema_error(f"{old_name}: restamped as {new_name}")
            restamp_mutations += 1
        capture_ready_cases: list[tuple[str, Any]] = []
        for field, value in (
            ("record_bytes", 511),
            ("candidate_control_fd", 4),
            ("flags_u32", 15),
            ("task_count", 2),
            ("ready_sequence_u64", "2"),
            ("rights_count", 1),
            ("accepted_record_bytes", 127),
            ("object_creation_after_acceptance", False),
        ):
            mutated = copy.deepcopy(c3)
            mutated["capture_ready_profile"][field] = value
            capture_ready_cases.append((field, mutated))
        mutated = copy.deepcopy(c3)
        mutated["capture_ready_profile"]["send_preconditions"].pop()
        capture_ready_cases.append(("missing-precondition", mutated))
        mutated = copy.deepcopy(c3)
        mutated["capture_ready_profile"]["record_layout"][0]["offset"] = 1
        capture_ready_cases.append(("layout-offset", mutated))
        for label, mutated in capture_ready_cases:
            if not rejected_by_schema(mutated, schemas["C3"], documents):
                successor_schema_error(f"C3: accepted CaptureReady mutation {label}")
            capture_ready_mutations += 1
        for name in expected_digest_names:
            mutated = copy.deepcopy(c3)
            mutated["digest_preimage_profiles"][name] = {}
            if not rejected_by_schema(mutated, schemas["C3"], documents):
                successor_schema_error(f"C3: accepted digest mutation {name}")
            digest_preimage_mutations += 1
        bootstrap_cases: list[tuple[str, Any]] = []
        for field, value in (
            ("record_bytes", 2047),
            ("descriptor_row_count", 8),
            ("zero_tail_bytes", 512),
            ("candidate_rights_count", 2),
            ("worker_rights_count", 5),
            ("prepare_ack_bytes", 127),
            ("commit_bytes", 127),
            ("use_before_commit", "ALLOWED"),
        ):
            mutated = copy.deepcopy(c3)
            mutated["bootstrap_capability_record_profile"][field] = value
            bootstrap_cases.append((f"profile:{field}", mutated))
        mutated = copy.deepcopy(c3)
        mutated["bootstrap_capability_table"][2:4] = reversed(
            mutated["bootstrap_capability_table"][2:4]
        )
        bootstrap_cases.append(("table:reordered", mutated))
        mutated = copy.deepcopy(c3)
        mutated["bootstrap_capability_table"].pop()
        bootstrap_cases.append(("table:missing", mutated))
        mutated = copy.deepcopy(c3)
        mutated["bootstrap_capability_table"].append(
            copy.deepcopy(mutated["bootstrap_capability_table"][-1])
        )
        bootstrap_cases.append(("table:extra", mutated))
        for field, value in (
            ("recipient", "WORKER"),
            ("target_fd", 195),
            ("role", "CONTROLLER_RELAY"),
            ("access", "READ_WRITE"),
            ("transfer_stage", "BEFORE_TRACE_RECEIPTS"),
            ("policy_flags_u32", 0),
        ):
            mutated = copy.deepcopy(c3)
            mutated["bootstrap_capability_table"][2][field] = value
            bootstrap_cases.append((f"row2:{field}", mutated))
        mutated = copy.deepcopy(c3)
        mutated["proc_transfer_profile"]["sender_authentication"] = "SO_PEERCRED"
        bootstrap_cases.append(("proc-transfer:so-peercred", mutated))
        for label, mutated in bootstrap_cases:
            if not rejected_by_schema(mutated, schemas["C3"], documents):
                successor_schema_error(f"C3: accepted bootstrap mutation {label}")
            bootstrap_mutations += 1
        source_close_cases: list[tuple[str, Any]] = []
        for field, value in (
            ("source_close_record_bytes", 128),
            ("source_close_bitmap_u32", 63),
            ("adoption_ack_abi", 1),
            ("worker_proc_ready_record_bytes", 128),
            ("worker_proc_ready_flags_u32", 7),
        ):
            mutated = copy.deepcopy(c3)
            mutated["proc_transfer_profile"][field] = value
            source_close_cases.append((field, mutated))
        mutated = copy.deepcopy(c3)
        mutated["proc_transfer_profile"]["candidate_source_fds"][0] = 197
        source_close_cases.append(("candidate-source-fd", mutated))
        for layout_name in (
            "candidate_control_close_layout",
            "source_close_layout",
            "adoption_ack_layout",
            "worker_proc_ready_layout",
        ):
            mutated = copy.deepcopy(c3)
            mutated["proc_transfer_profile"][layout_name][0]["offset"] = 1
            source_close_cases.append((f"{layout_name}-offset", mutated))
        for label, mutated in source_close_cases:
            if not rejected_by_schema(mutated, schemas["C3"], documents):
                successor_schema_error(f"C3: accepted source-close mutation {label}")
            source_close_mutations += 1
        control_channel_cases: list[tuple[str, Any]] = []
        for field, value in (
            ("existing_reactor_ranges_reused", True),
            ("allocation", "ALLOWED"),
            ("callback", "ALLOWED"),
        ):
            mutated = copy.deepcopy(c3)
            mutated["terminal_channel_profile"][field] = value
            control_channel_cases.append((field, mutated))
        for role in ("candidate", "worker", "controller"):
            mutated = copy.deepcopy(c3)
            mutated["terminal_channel_profile"]["required_security_projections"][
                role
            ]["program"] = "R2"
            control_channel_cases.append((f"profile:{role}", mutated))
        mutated = copy.deepcopy(c3)
        mutated["terminal_channel_profile"]["successor_seccomp_tasks"][
            "compiler_task_id"
        ] = "P75"
        control_channel_cases.append(("compiler-task", mutated))
        mutated = copy.deepcopy(c3)
        mutated["terminal_channel_profile"]["successor_seccomp_tasks"][
            "program_objects"
        ] = 20
        control_channel_cases.append(("program-count", mutated))
        for label, mutated in control_channel_cases:
            if not rejected_by_schema(mutated, schemas["C3"], documents):
                successor_schema_error(f"C3: accepted control-channel mutation {label}")
            control_channel_mutations += 1
        activation_cases: list[tuple[str, Any]] = []
        for field, value in (
            ("record_bytes", 511),
            ("worker_control_fd", 196),
            ("flags_u32", 7),
            ("rights_count", 1),
            ("activation_sequence_u64", "2"),
            ("close_boundary", "AFTER_FIRST_PROC_READ"),
        ):
            mutated = copy.deepcopy(c3)
            mutated["worker_activation_profile"][field] = value
            activation_cases.append((field, mutated))
        mutated = copy.deepcopy(c3)
        mutated["worker_activation_profile"]["send_preconditions"].pop()
        activation_cases.append(("missing-precondition", mutated))
        mutated = copy.deepcopy(c3)
        mutated["worker_activation_profile"]["record_layout"][0]["offset"] = 1
        activation_cases.append(("layout-offset", mutated))
        for label, mutated in activation_cases:
            if not rejected_by_schema(mutated, schemas["C3"], documents):
                successor_schema_error(f"C3: accepted activation mutation {label}")
            activation_mutations += 1

    return {
        "successor_schema_count": len(schemas),
        "successor_legacy_field_mutation_count": legacy_mutations,
        "successor_translation_mutation_count": translation_mutations,
        "successor_restamp_mutation_count": restamp_mutations,
        "successor_bootstrap_mutation_count": bootstrap_mutations,
        "successor_capture_ready_mutation_count": capture_ready_mutations,
        "successor_digest_preimage_mutation_count": digest_preimage_mutations,
        "successor_source_close_mutation_count": source_close_mutations,
        "successor_control_channel_mutation_count": control_channel_mutations,
        "successor_activation_mutation_count": activation_mutations,
        "successor_schema_sha256": {
            name: hashlib.sha256((root / path).read_bytes()).hexdigest()
            for name, path in SUCCESSOR_SCHEMA_PATHS.items()
        },
    }


def validate_external_schemas(
    objects: dict[str, Any],
    documents: dict[str, Any],
) -> None:
    for name in ("C2", "L1", "S2", "X2", "Y1", "V2"):
        try:
            validate_schema_value(
                objects[name],
                documents[name],
                documents[name],
                documents,
            )
        except SchemaValidationError as error:
            raise SemanticError(CSE2_CODES[0], f"{name} schema: {error}")
    e1_schema = documents["E1"]["$defs"]["CandidateExitReceiptV1"]
    try:
        validate_schema_value(
            objects["E1"],
            e1_schema,
            documents["E1"],
            documents,
        )
    except SchemaValidationError as error:
        raise SemanticError(CSE2_CODES[0], f"E1 schema: {error}")


def jcs(value: Any) -> bytes:
    """RFC 8785 encoding for the integer/string-only contract domain."""
    if value is None:
        return b"null"
    if value is True:
        return b"true"
    if value is False:
        return b"false"
    if isinstance(value, int) and not isinstance(value, bool):
        return str(value).encode("ascii")
    if isinstance(value, float):
        raise ValueError("floating-point values are forbidden in this corpus")
    if isinstance(value, str):
        return json.dumps(value, ensure_ascii=False, separators=(",", ":")).encode()
    if isinstance(value, list):
        return b"[" + b",".join(jcs(item) for item in value) + b"]"
    if isinstance(value, dict):
        keys = sorted(value, key=lambda key: key.encode("utf-16-be"))
        rows = (jcs(key) + b":" + jcs(value[key]) for key in keys)
        return b"{" + b",".join(rows) + b"}"
    raise ValueError(f"unsupported JCS value type: {type(value).__name__}")


def sha256(raw: bytes) -> str:
    return hashlib.sha256(raw).hexdigest()


def raw_digest(value: str) -> bytes:
    require(
        bool(re.fullmatch(r"[0-9a-f]{64}", value)),
        "CSE2007_EQUALITY_EDGE",
        "digest is not exact lowercase SHA-256",
    )
    return bytes.fromhex(value)


def at(document: Any, pointer: str) -> Any:
    node = document
    for component in pointer.split("/"):
        if component == "":
            continue
        node = node[component]
    return node


def semantic_u64_paths() -> list[tuple[str, str]]:
    paths = [
        ("L1", "properties/controller_identity/properties/starttime_ticks_u64"),
        ("L1", "properties/capture_worker_identity/properties/starttime_ticks_u64"),
        (
            "L1",
            "properties/capture_worker_identity/properties/"
            "parent_starttime_ticks_u64",
        ),
        ("L1", "properties/candidate_identity/properties/starttime_ticks_u64"),
        (
            "L1",
            "properties/candidate_identity/properties/parent_starttime_ticks_u64",
        ),
    ]
    for lifecycle in (
        "raw_sink_lifecycle",
        "snapshot_container_lifecycle",
        "snapshot_receipt_lifecycle",
        "raw_bundle_lifecycle",
        "capture_report_lifecycle",
    ):
        prefix = f"properties/{lifecycle}/properties/"
        paths.extend(
            [
                ("L1", prefix + "device_u64"),
                ("L1", prefix + "inode_u64"),
                (
                    "L1",
                    prefix + "writer_descriptor/properties/status_flags_u64",
                ),
                (
                    "L1",
                    prefix
                    + "controller_reader_descriptor/properties/status_flags_u64",
                ),
                ("L1", prefix + "final_size_min_u64"),
            ]
        )
    paths.extend(
        [
            ("L1", "$defs/WorkerDescriptor/properties/status_flags_u64"),
            ("L1", "$defs/AuthorityReaderDescriptor/properties/status_flags_u64"),
            ("L1", "properties/launch_started_monotonic_ns_u64"),
            ("L1", "properties/launch_finished_monotonic_ns_u64"),
            ("Y1", "properties/raw_logical_bytes_u64"),
            ("Y1", "properties/captured_monotonic_ns_u64"),
            ("V2", "properties/raw_logical_bytes_u64"),
        ]
    )
    return paths


def collect_refs(node: Any) -> list[str]:
    refs: list[str] = []
    if isinstance(node, dict):
        ref = node.get("$ref")
        if isinstance(ref, str):
            refs.append(ref)
        for child in node.values():
            refs.extend(collect_refs(child))
    elif isinstance(node, list):
        for child in node:
            refs.extend(collect_refs(child))
    return refs


def assert_schema_ref_graph(schemas: dict[str, Any]) -> None:
    by_basename = {Path(path).name: name for name, path in SCHEMA_PATHS.items()}
    graph: dict[str, set[str]] = {name: set() for name in schemas}
    for name, schema in schemas.items():
        for ref in collect_refs(schema):
            target = ref.split("#", 1)[0]
            if not target:
                continue
            basename = Path(target).name
            if basename in by_basename:
                graph[name].add(by_basename[basename])
    visiting: set[str] = set()
    visited: set[str] = set()

    def visit(node: str) -> None:
        if node in visiting:
            raise SemanticError("CSE2009_RAW_ROOT_CYCLE", f"schema cycle at {node}")
        if node in visited:
            return
        visiting.add(node)
        for child in graph[node]:
            visit(child)
        visiting.remove(node)
        visited.add(node)

    for name in graph:
        visit(name)


def prefix_row_facts(schema: Any, table: str) -> list[list[Any]]:
    rows = schema["properties"][table]["prefixItems"]
    result: list[list[Any]] = []
    for row in rows:
        properties = row["properties"]
        descriptor = properties["descriptor_id"]["const"]
        holder = properties["holder"]["const"]
        access = properties["access_mode"]["const"]
        if "fd_u32" in properties:
            result.append([descriptor, properties["fd_u32"]["const"], access])
        else:
            result.append([descriptor, holder, access])
    return result


def verify_l1_schema(l1: Any, layout: Any) -> None:
    worker = l1["properties"]["capture_worker_identity"]["properties"]
    candidate = l1["properties"]["candidate_identity"]["properties"]
    require(worker["no_new_privs"] == {"const": True}, CSE2_CODES[1], "worker NNP")
    require(worker["dumpable_u32"] == {"const": 0}, CSE2_CODES[1], "worker dump")
    require(candidate["no_new_privs"] == {"const": True}, CSE2_CODES[1], "candidate NNP")
    require(candidate["dumpable_u32"] == {"const": 1}, CSE2_CODES[1], "candidate dump")
    worker_table = l1["properties"]["worker_fd_table"]
    reader_table = l1["properties"]["authority_reader_fd_table"]
    require(worker_table.get("items") is False, CSE2_CODES[2], "worker items open")
    require(reader_table.get("items") is False, CSE2_CODES[2], "reader items open")
    require(
        prefix_row_facts(l1, "worker_fd_table") == layout["worker_rows"],
        CSE2_CODES[2],
        "worker row constants drift",
    )
    require(
        prefix_row_facts(l1, "authority_reader_fd_table")
        == layout["reader_rows"],
        CSE2_CODES[2],
        "reader row constants drift",
    )
    for definition in ("WorkerDescriptor", "AuthorityReaderDescriptor"):
        props = l1["$defs"][definition]["properties"]
        require(props["fd_flags_u32"] == {"const": 1}, CSE2_CODES[2], "FD flags")
    for row in layout["lifecycles"]:
        name, role, writer_id, reader_id, minimum, maximum, digest_role, close = row
        props = l1["properties"][name]["properties"]
        require(props["role"] == {"const": role}, CSE2_CODES[3], f"{name} role")
        require(
            props["writer_descriptor"]["properties"]["descriptor_id"]
            == {"const": writer_id},
            CSE2_CODES[3],
            f"{name} writer",
        )
        require(
            props["controller_reader_descriptor"]["properties"]["descriptor_id"]
            == {"const": reader_id},
            CSE2_CODES[3],
            f"{name} reader",
        )
        require(props["final_size_min_u64"]["const"] == minimum, CSE2_CODES[3], name)
        require(props["final_size_max_u64"]["const"] == maximum, CSE2_CODES[3], name)
        require(props["final_seals_u32"] == {"const": 15}, CSE2_CODES[3], name)
        require(
            props["content_digest_role"] == {"const": digest_role},
            CSE2_CODES[3],
            f"{name} digest role",
        )
        require(
            props["writer_close_boundary"] == {"const": close},
            CSE2_CODES[3],
            f"{name} close boundary",
        )


def walk_key(node: Any, key: str) -> list[Any]:
    found: list[Any] = []
    if isinstance(node, dict):
        if key in node:
            found.append(node[key])
        for child in node.values():
            found.extend(walk_key(child, key))
    elif isinstance(node, list):
        for child in node:
            found.extend(walk_key(child, key))
    return found


def verify_schema_contracts(root: Path, layout: Any) -> tuple[dict[str, Any], int]:
    schemas = {name: load_json(root / path) for name, path in SCHEMA_PATHS.items()}
    ids = [schema["$id"] for schema in schemas.values()]
    require(len(ids) == len(set(ids)), CSE2_CODES[0], "successor schema IDs collide")
    for name, pointer in semantic_u64_paths():
        require(
            at(schemas[name], pointer).get("$ref") == SEMANTIC_U64_REF,
            CSE2_CODES[0],
            f"{name}/{pointer} is not exact SemanticU64",
        )
    require(len(semantic_u64_paths()) == 37, CSE2_CODES[0], "u64 inventory")
    assert_schema_ref_graph(schemas)
    verify_l1_schema(schemas["L1"], layout)
    c2 = schemas["C2"]["properties"]
    require(
        c2["activation_record_layout"]["const"]
        == {"abi": 2, "record_bytes": 384, "reserved_zero_bytes": 24},
        CSE2_CODES[4],
        "C2 activation layout drift",
    )
    bundle_layout = c2["raw_bundle_layout"]["const"]
    expected_bundle = layout["raw_bundle"]
    require(bundle_layout["abi"] == 1, CSE2_CODES[4], "C2 bundle ABI")
    require(
        bundle_layout["bundle_bytes_u64"] == str(expected_bundle["bundle_bytes"]),
        CSE2_CODES[4],
        "C2 bundle bytes",
    )
    require(bundle_layout["object_count"] == 13, CSE2_CODES[4], "C2 object count")
    require(
        schemas["Y1"]["properties"]["declared_output_receipts"]["const"]
        == ["M", "S", "X"],
        CSE2_CODES[6],
        "Y1 declared outputs are not exact",
    )
    failure_root = schemas["V2"]["properties"]["failure_code"]["enum"]
    failure_branch = schemas["V2"]["oneOf"][1]["properties"]["failure_code"]["enum"]
    for code in CSE2_CODES:
        require(code in failure_root, code, "code absent from V2 root enum")
        require(code in failure_branch, code, "code absent from V2 FAIL enum")
    require("NONE" not in failure_branch, CSE2_CODES[0], "FAIL accepts NONE")
    union = load_json(
        root / "docs/contracts/release/v1-roadmap-execution-receipts.v1.schema.json"
    )
    refs = {row["$ref"] for row in union["oneOf"]}
    expected_refs = {
        "control-seal-evidence-launch-receipt.v1#",
        "control-seal-snapshot-receipt.v2#",
        "control-seal-capture-receipt.v2#",
        "control-seal-raw-evidence-receipt.v1#",
        "control-seal-domain-verdict.v2#",
    }
    require(expected_refs <= refs, CSE2_CODES[6], "successor union is incomplete")
    forbidden = {
        "control-seal-snapshot-receipt#",
        "control-seal-capture-receipt#",
        "control-seal-domain-verdict#",
    }
    require(not refs & forbidden, CSE2_CODES[6], "union retains predecessor")
    transaction_counts = [
        row["const"] for row in walk_key(union, "transaction_output_count")
    ]
    projected_counts = [
        row["const"]
        for row in walk_key(union, "projected_content_output_count")
    ]
    pointer_counts = [
        row["const"]
        for row in walk_key(union, "terminal_pointer_output_count")
    ]
    require(
        bool(transaction_counts), CSE2_CODES[6],
        "transaction output boundary absent",
    )
    require(
        set(transaction_counts) == {16}, CSE2_CODES[6],
        "transaction outputs are not exactly 16",
    )
    require(
        set(projected_counts) == {15}, CSE2_CODES[6],
        "projected outputs are not exactly 15",
    )
    require(
        set(pointer_counts) == {1}, CSE2_CODES[6],
        "terminal pointer count is not exactly one",
    )
    return schemas, 16


def parse_activation(raw: bytes, layout: Any) -> dict[str, Any]:
    expected = layout["activation"]
    require(len(raw) == 384, CSE2_CODES[0], "activation length is not 384")
    abi, record_bytes = struct.unpack_from("<II", raw, 0)
    require(abi == 2 and record_bytes == 384, CSE2_CODES[0], "activation ABI")
    target, controller, start = struct.unpack_from("<IIQ", raw, 72)
    deadline, controller_uid, worker_uid = struct.unpack_from("<QII", raw, 216)
    require(target == expected["target_pid"], CSE2_CODES[1], "target PID")
    require(controller == expected["controller_pid"], CSE2_CODES[1], "controller PID")
    require(str(start) == expected["target_starttime"], CSE2_CODES[1], "starttime")
    require(
        str(deadline) == expected["capture_deadline_monotonic_ns"],
        CSE2_CODES[0],
        "activation deadline",
    )
    require(controller_uid == expected["controller_real_uid"], CSE2_CODES[1], "UID")
    require(worker_uid == expected["worker_real_uid"], CSE2_CODES[1], "worker UID")
    require(raw[360:384] == bytes(24), CSE2_CODES[0], "activation reserved tail")
    require(sha256(raw) == expected["expected_sha256"], CSE2_CODES[9], "activation")
    return {
        "attempt": raw[8:40].hex(),
        "generation": raw[40:72].hex(),
        "launch": raw[232:264].hex(),
        "raw_sink": raw[264:296].hex(),
        "container": raw[296:328].hex(),
        "snapshot": raw[328:360].hex(),
    }


def parse_external_activation(
    raw: bytes,
    objects: dict[str, Any],
    raw_objects: dict[str, bytes],
) -> dict[str, Any]:
    require(len(raw) == 384, CSE2_CODES[0], "external activation length")
    abi, record_bytes = struct.unpack_from("<II", raw, 0)
    require((abi, record_bytes) == (2, 384), CSE2_CODES[0], "activation ABI")
    c2 = objects["C2"]
    l1 = objects["L1"]
    s2 = objects["S2"]
    require(
        raw[8:40].hex() == c2["attempt_binding_sha256"],
        CSE2_CODES[6],
        "activation attempt binding",
    )
    require(
        raw[40:72].hex() == c2["execution_generation_id"],
        CSE2_CODES[6],
        "activation generation",
    )
    target_pid, controller_pid, target_start = struct.unpack_from("<IIQ", raw, 72)
    candidate = l1["candidate_identity"]
    controller = l1["controller_identity"]
    worker = l1["capture_worker_identity"]
    require(
        target_pid == candidate["pid_u32"]
        and str(target_start) == candidate["starttime_ticks_u64"],
        CSE2_CODES[1],
        "activation candidate identity",
    )
    require(
        controller_pid == controller["pid_u32"],
        CSE2_CODES[1],
        "activation controller identity",
    )
    deadline, controller_uid, worker_uid = struct.unpack_from("<QII", raw, 216)
    require(
        str(deadline) == c2["resource_limits"]["absolute_deadline_ns_u64"]
        and str(deadline) == s2["capture_deadline_ns_u64"],
        CSE2_CODES[0],
        "activation deadline binding",
    )
    require(
        controller_uid == controller["real_uid_u32"]
        and worker_uid == worker["real_uid_u32"],
        CSE2_CODES[1],
        "activation credential binding",
    )
    require(
        raw[232:264].hex() == sha256(raw_objects["L1"]),
        CSE2_CODES[6],
        "activation L1 digest",
    )
    for offset, lifecycle_name in (
        (264, "raw_sink_lifecycle"),
        (296, "snapshot_container_lifecycle"),
        (328, "snapshot_receipt_lifecycle"),
    ):
        require(
            raw[offset : offset + 32].hex()
            == l1[lifecycle_name]["object_binding_sha256"],
            CSE2_CODES[3],
            f"activation {lifecycle_name}",
        )
    require(raw[360:384] == bytes(24), CSE2_CODES[0], "activation reserved tail")
    digest = sha256(raw)
    require(
        s2["capture_worker_start_sha256"] == digest,
        CSE2_CODES[6],
        "activation digest in S2",
    )
    return {"sha256": digest, "bytes": len(raw)}


def verify_activation_mutations(raw: bytes, layout: Any) -> int:
    wrong_abi = bytearray(raw)
    struct.pack_into("<I", wrong_abi, 0, 1)
    nonzero_tail = bytearray(raw)
    nonzero_tail[-1] = 1
    mutations = [bytes(wrong_abi), raw[:-1], raw + b"\x00", bytes(nonzero_tail)]
    for index, mutation in enumerate(mutations):
        try:
            parse_activation(mutation, layout)
        except SemanticError as error:
            require(
                error.code == CSE2_CODES[0],
                CSE2_CODES[9],
                f"activation mutation {index} returned {error.code}",
            )
        else:
            raise SemanticError(CSE2_CODES[9], f"activation mutation {index} passed")
    return len(mutations)


def semantic_u64(value: Any) -> bool:
    if not isinstance(value, str) or not U64_RE.fullmatch(value):
        return False
    return int(value) <= UINT64_MAX


def verify_u64_corpus(corpus: Any) -> None:
    for value in corpus["valid"]:
        require(semantic_u64(value), CSE2_CODES[0], f"valid u64 rejected: {value!r}")
    for value in corpus["invalid"]:
        require(not semantic_u64(value), CSE2_CODES[0], f"invalid u64 accepted: {value!r}")


def ofd_matrix(layout: Any) -> list[dict[str, str]]:
    descriptor = layout["descriptors"]
    ids = sorted(descriptor["ids"])
    require(len(ids) == 12 and len(set(ids)) == 12, CSE2_CODES[2], "descriptor set")
    group_by_id: dict[str, int] = {}
    for index, group in enumerate(descriptor["object_groups"]):
        for item in group:
            require(item not in group_by_id, CSE2_CODES[2], "duplicate object group")
            group_by_id[item] = index
    require(set(group_by_id) == set(ids), CSE2_CODES[2], "object groups incomplete")
    same = tuple(sorted(descriptor["same_ofd_pair"]))
    rows: list[dict[str, str]] = []
    for left, right in itertools.combinations(ids, 2):
        pair = (left, right)
        if pair == same:
            relation = "SAME_OFD"
        elif group_by_id[left] == group_by_id[right]:
            relation = "DISTINCT_OFD_SAME_OBJECT"
        else:
            relation = "DIFFERENT_OBJECT"
        rows.append(
            {
                "left_descriptor_id": left,
                "right_descriptor_id": right,
                "relation": relation,
            }
        )
    require(len(rows) == 66, CSE2_CODES[2], "OFD matrix row count")
    return rows


def verify_ofd_matrix(rows: list[dict[str, str]], layout: Any) -> str:
    expected = ofd_matrix(layout)
    require(rows == expected, CSE2_CODES[2], "OFD matrix relation/order drift")
    digest = sha256(OFD_MATRIX_DOMAIN + jcs(rows))
    require(
        digest == layout["descriptors"]["expected_matrix_sha256"],
        CSE2_CODES[9],
        "OFD matrix golden drift",
    )
    return digest


LIFECYCLE_DESCRIPTOR_IDS = {
    "raw_sink_lifecycle": ("RAW_CANDIDATE_PRIVATE199", "RAW_CONTROLLER_RO"),
    "snapshot_container_lifecycle": (
        "CONTAINER_WORKER_RW197",
        "CONTAINER_CONTROLLER_RO",
    ),
    "snapshot_receipt_lifecycle": (
        "SNAPSHOT_WORKER_RW198",
        "SNAPSHOT_CONTROLLER_RO",
    ),
    "raw_bundle_lifecycle": (
        "RAW_BUNDLE_CONTROLLER_RW5",
        "RAW_BUNDLE_HARNESS_RO",
    ),
    "capture_report_lifecycle": (
        "CAPTURE_REPORT_CONTROLLER_RW6",
        "CAPTURE_REPORT_HARNESS_RO",
    ),
}


def lifecycle_object_binding(lifecycle: Any) -> str:
    identity = {
        "role": lifecycle["role"],
        "device_u64": lifecycle["device_u64"],
        "inode_u64": lifecycle["inode_u64"],
        "owner_uid_u32": lifecycle["owner_uid_u32"],
        "owner_gid_u32": lifecycle["owner_gid_u32"],
        "mode": lifecycle["mode"],
        "nlink_u32": lifecycle["nlink_u32"],
    }
    return sha256(LIFECYCLE_OBJECT_DOMAIN + jcs(identity))


def descriptor_ofd_binding(object_binding: str, descriptor: Any) -> str:
    identity = {
        "object_binding_sha256": object_binding,
        "ofd_group_u32": descriptor["ofd_group_u32"],
    }
    return sha256(OFD_BINDING_DOMAIN + jcs(identity))


def auxiliary_descriptor_binding(descriptor: Any) -> str:
    value = {
        "descriptor_id": descriptor["descriptor_id"],
        "holder": descriptor["holder"],
        "fd_u32": descriptor["fd_u32"],
        "access_mode": descriptor["access_mode"],
        "ofd_group_u32": descriptor["ofd_group_u32"],
    }
    return sha256(b"tetra.control-seal.auxiliary-ofd.v1\x00" + jcs(value))


def identity_credential_digest(identity: Any) -> str:
    value = {
        "role": identity["role"],
        "real_uid_u32": identity["real_uid_u32"],
        "real_gid_u32": identity["real_gid_u32"],
        "executable_binding_sha256": identity["executable_binding_sha256"],
    }
    return sha256(b"tetra.control-seal.credential-vector.v1\x00" + jcs(value))


def require_descriptor_equal(actual: Any, expected: Any, detail: str) -> None:
    for field in (
        "descriptor_id",
        "holder",
        "fd_u32",
        "access_mode",
        "fd_flags_u32",
        "status_flags_u64",
        "ofd_group_u32",
        "ofd_binding_sha256",
    ):
        require(actual[field] == expected[field], CSE2_CODES[3], f"{detail}.{field}")


def verify_descriptor(
    descriptor: Any,
    object_binding: str,
    detail: str,
) -> None:
    require(descriptor["fd_flags_u32"] == 1, CSE2_CODES[3], f"{detail} fd flags")
    expected_status = "0" if descriptor["access_mode"] == "O_RDONLY" else "2"
    require(
        descriptor["status_flags_u64"] == expected_status,
        CSE2_CODES[3],
        f"{detail} status flags",
    )
    require(
        descriptor["ofd_binding_sha256"]
        == descriptor_ofd_binding(object_binding, descriptor),
        CSE2_CODES[3],
        f"{detail} OFD binding",
    )


def verify_l1_instance(l1: Any, c2: Any) -> str:
    controller = l1["controller_identity"]
    worker = l1["capture_worker_identity"]
    candidate = l1["candidate_identity"]
    for name, identity in (
        ("controller", controller),
        ("capture-worker", worker),
        ("candidate", candidate),
    ):
        require(
            identity["credential_vector_sha256"]
            == identity_credential_digest(identity),
            CSE2_CODES[1],
            f"{name} credential vector",
        )
    require(
        controller["executable_binding_sha256"]
        == c2["controller_executable_binding_sha256"],
        CSE2_CODES[1],
        "controller executable binding",
    )
    require(
        worker["executable_binding_sha256"]
        == c2["capture_worker_executable_binding_sha256"],
        CSE2_CODES[1],
        "capture-worker executable binding",
    )
    require(
        candidate["executable_sha256"] == c2["candidate_executable_sha256"]
        and candidate["executable_binding_sha256"]
        == c2["candidate_executable_sha256"],
        CSE2_CODES[1],
        "candidate executable binding",
    )
    for child_name, child in (("worker", worker), ("candidate", candidate)):
        require(
            child["parent_pid_u32"] == controller["pid_u32"]
            and child["parent_starttime_ticks_u64"]
            == controller["starttime_ticks_u64"]
            and child["parent_creator_tid_u32"] == controller["creator_tid_u32"],
            CSE2_CODES[1],
            f"{child_name} parent identity",
        )
    parent_binding = sha256(
        b"tetra.control-seal.launch-parent.v1\x00"
        + jcs(
            {
                "pid_u32": controller["pid_u32"],
                "starttime_ticks_u64": controller["starttime_ticks_u64"],
                "creator_tid_u32": controller["creator_tid_u32"],
            }
        )
    )
    require(
        l1["launch_parent_binding_sha256"] == parent_binding,
        CSE2_CODES[1],
        "launch parent binding",
    )
    workers = {row["descriptor_id"]: row for row in l1["worker_fd_table"]}
    readers = {
        row["descriptor_id"]: row for row in l1["authority_reader_fd_table"]
    }
    require(
        len(workers) == 7 and len(readers) == 5,
        CSE2_CODES[2],
        "descriptor table uniqueness",
    )
    descriptors: dict[str, Any] = {}
    object_by_descriptor: dict[str, str] = {}
    object_identities: set[tuple[str, str]] = set()
    all_groups: dict[int, str] = {}
    owner_by_lifecycle = {
        "raw_sink_lifecycle": candidate,
        "snapshot_container_lifecycle": worker,
        "snapshot_receipt_lifecycle": worker,
        "raw_bundle_lifecycle": controller,
        "capture_report_lifecycle": controller,
    }
    for name, (writer_id, reader_id) in LIFECYCLE_DESCRIPTOR_IDS.items():
        lifecycle = l1[name]
        require(
            lifecycle["object_binding_sha256"]
            == lifecycle_object_binding(lifecycle),
            CSE2_CODES[3],
            f"{name} object binding",
        )
        identity_key = (lifecycle["device_u64"], lifecycle["inode_u64"])
        require(
            identity_key not in object_identities,
            CSE2_CODES[3],
            f"{name} device/inode reuse",
        )
        object_identities.add(identity_key)
        owner = owner_by_lifecycle[name]
        require(
            lifecycle["owner_uid_u32"] == owner["real_uid_u32"]
            and lifecycle["owner_gid_u32"] == owner["real_gid_u32"],
            CSE2_CODES[3],
            f"{name} owner",
        )
        writer = lifecycle["writer_descriptor"]
        reader = lifecycle["controller_reader_descriptor"]
        require(
            writer["descriptor_id"] == writer_id
            and reader["descriptor_id"] == reader_id,
            CSE2_CODES[3],
            f"{name} descriptor IDs",
        )
        verify_descriptor(writer, lifecycle["object_binding_sha256"], f"{name}.writer")
        verify_descriptor(reader, lifecycle["object_binding_sha256"], f"{name}.reader")
        require(
            writer["ofd_group_u32"] != reader["ofd_group_u32"]
            and writer["ofd_binding_sha256"] != reader["ofd_binding_sha256"],
            CSE2_CODES[2],
            f"{name} reader/writer OFD alias",
        )
        require_descriptor_equal(readers[reader_id], reader, f"{name}.reader_table")
        if writer_id in workers:
            require_descriptor_equal(workers[writer_id], writer, f"{name}.worker_table")
        for descriptor in (writer, reader):
            descriptor_id = descriptor["descriptor_id"]
            require(
                descriptor_id not in descriptors,
                CSE2_CODES[2],
                f"duplicate descriptor {descriptor_id}",
            )
            group = descriptor["ofd_group_u32"]
            require(group not in all_groups, CSE2_CODES[2], f"OFD group reuse {group}")
            all_groups[group] = descriptor_id
            descriptors[descriptor_id] = descriptor
            object_by_descriptor[descriptor_id] = name
    raw_lifecycle = l1["raw_sink_lifecycle"]
    raw_worker = workers["RAW_WORKER_RO192"]
    verify_descriptor(
        raw_worker,
        raw_lifecycle["object_binding_sha256"],
        "worker_fd_table.RAW_WORKER_RO192",
    )
    require(
        raw_worker["ofd_group_u32"] not in all_groups,
        CSE2_CODES[2],
        "raw worker OFD group reuse",
    )
    all_groups[raw_worker["ofd_group_u32"]] = raw_worker["descriptor_id"]
    descriptors[raw_worker["descriptor_id"]] = raw_worker
    object_by_descriptor[raw_worker["descriptor_id"]] = "raw_sink_lifecycle"
    private = raw_lifecycle["writer_descriptor"]
    ingress = dict(private)
    ingress["descriptor_id"] = "RAW_CANDIDATE_INGRESS198"
    ingress["fd_u32"] = l1["candidate_fd_transition"]["source_fd_u32"]
    require(
        l1["candidate_fd_transition"]["target_fd_u32"] == private["fd_u32"],
        CSE2_CODES[3],
        "candidate private fd",
    )
    descriptors[ingress["descriptor_id"]] = ingress
    object_by_descriptor[ingress["descriptor_id"]] = "raw_sink_lifecycle"
    require(len(descriptors) == 12, CSE2_CODES[2], "canonical descriptor count")
    for row in l1["worker_fd_table"]:
        if row["descriptor_id"] in (
            "RAW_WORKER_RO192",
            "CONTAINER_WORKER_RW197",
            "SNAPSHOT_WORKER_RW198",
        ):
            continue
        group = row["ofd_group_u32"]
        require(group not in all_groups, CSE2_CODES[2], f"auxiliary OFD group {group}")
        all_groups[group] = row["descriptor_id"]
        require(
            row["status_flags_u64"]
            == ("0" if row["access_mode"] == "O_RDONLY" else "2"),
            CSE2_CODES[3],
            f"auxiliary status {row['descriptor_id']}",
        )
        require(
            row["ofd_binding_sha256"] == auxiliary_descriptor_binding(row),
            CSE2_CODES[3],
            f"auxiliary binding {row['descriptor_id']}",
        )
    rows: list[dict[str, str]] = []
    for left, right in itertools.combinations(sorted(descriptors), 2):
        left_descriptor = descriptors[left]
        right_descriptor = descriptors[right]
        if (
            left_descriptor["ofd_group_u32"] == right_descriptor["ofd_group_u32"]
            and left_descriptor["ofd_binding_sha256"]
            == right_descriptor["ofd_binding_sha256"]
        ):
            relation = "SAME_OFD"
        elif object_by_descriptor[left] == object_by_descriptor[right]:
            relation = "DISTINCT_OFD_SAME_OBJECT"
        else:
            relation = "DIFFERENT_OBJECT"
        rows.append(
            {
                "left_descriptor_id": left,
                "right_descriptor_id": right,
                "relation": relation,
            }
        )
    same_pairs = [row for row in rows if row["relation"] == "SAME_OFD"]
    require(
        same_pairs
        == [
            {
                "left_descriptor_id": "RAW_CANDIDATE_INGRESS198",
                "right_descriptor_id": "RAW_CANDIDATE_PRIVATE199",
                "relation": "SAME_OFD",
            }
        ],
        CSE2_CODES[2],
        "candidate is not the unique SAME_OFD pair",
    )
    require(
        l1["ofd_equivalence_matrix"] == rows,
        CSE2_CODES[2],
        "L1 OFD matrix relation/order",
    )
    digest = sha256(OFD_MATRIX_DOMAIN + jcs(rows))
    require(
        l1["ofd_equivalence_matrix_sha256"] == digest,
        CSE2_CODES[2],
        "L1 OFD matrix digest",
    )
    return digest


def verify_mapping_rows(rows: list[list[Any]]) -> None:
    require(len(rows) == 3, CSE2_CODES[7], "mapping row count")
    runtime_ranges: list[tuple[int, int]] = []
    link_ranges: list[tuple[int, int]] = []
    ordinals: set[int] = set()
    biases: set[int] = set()
    expected_shapes = [(448, 4096, 3648), (1344, 4096, 2752), (525376, 528384, 3008)]
    for index, row in enumerate(rows):
        _, ordinal, link, runtime, logical, extent, tail = row
        require(link % 4096 == 0 and runtime % 4096 == 0, CSE2_CODES[7], "alignment")
        require(extent % 4096 == 0 and extent > 0, CSE2_CODES[7], "extent")
        require((logical, extent, tail) == expected_shapes[index], CSE2_CODES[7], "shape")
        require(logical + tail == extent, CSE2_CODES[7], "tail accounting")
        require(ordinal not in ordinals, CSE2_CODES[7], "ELF ordinal reuse")
        ordinals.add(ordinal)
        require(runtime >= link, CSE2_CODES[7], "negative load bias")
        biases.add(runtime - link)
        runtime_end = runtime + extent
        link_end = link + extent
        require(runtime_end <= UINT64_MAX and runtime_end > runtime, CSE2_CODES[7], "runtime")
        require(link_end <= UINT64_MAX and link_end > link, CSE2_CODES[7], "link")
        runtime_ranges.append((runtime, runtime_end))
        link_ranges.append((link, link_end))
    require(len(biases) == 1, CSE2_CODES[7], "load biases differ")
    for ranges in (runtime_ranges, link_ranges):
        ordered = sorted(ranges)
        for previous, current in zip(ordered, ordered[1:]):
            require(previous[1] <= current[0], CSE2_CODES[7], "mapping overlap")


def verify_graph(edges: list[list[str]], exact: bool = True) -> None:
    expected = [
        ["C2", "L1"],
        ["L1", "M1"],
        ["M1", "S2"],
        ["S2", "E1"],
        ["E1", "X2"],
        ["X2", "B1"],
        ["B1", "Y1"],
        ["Y1", "V2"],
    ]
    if exact:
        require(edges == expected, CSE2_CODES[8], "dependency chain drift")
    graph: dict[str, list[str]] = {}
    for source, target in edges:
        graph.setdefault(source, []).append(target)
        graph.setdefault(target, [])
    visiting: set[str] = set()
    visited: set[str] = set()

    def visit(node: str) -> None:
        require(node not in visiting, CSE2_CODES[8], f"cycle through {node}")
        if node in visited:
            return
        visiting.add(node)
        for child in graph[node]:
            visit(child)
        visiting.remove(node)
        visited.add(node)

    for node in graph:
        visit(node)


def verify_process_identity(objects: dict[str, Any]) -> None:
    expected = objects["C2"]["candidate_executable_sha256"]
    for name in ("L1", "S2", "E1", "X2", "B1", "V2"):
        require(
            objects[name]["candidate_executable_sha256"] == expected,
            CSE2_CODES[1],
            f"candidate executable differs in {name}",
        )


def verify_equality(chain: Any) -> int:
    objects = chain["objects"]
    verify_process_identity(objects)
    rules = chain["equality_rules"]
    seen: set[tuple[str, str, str, str]] = set()
    covered: set[tuple[str, str]] = set()
    allowed = {
        "IDENTITY",
        "RAW_JCS_SHA256",
        "RAW_BINARY_SHA256",
        "RAW_ROOT_V2",
        "SEALED_STATE_V1",
    }
    for source, source_field, target, target_field, transform in rules:
        key = (source, source_field, target, target_field)
        require(key not in seen, CSE2_CODES[6], "duplicate equality rule")
        seen.add(key)
        require(transform in allowed, CSE2_CODES[6], "unknown equality transform")
        require(source in objects and target in objects, CSE2_CODES[6], "unknown object")
        require(
            source_field == "$JCS" or source_field in objects[source],
            CSE2_CODES[6],
            "unknown producer field",
        )
        require(target_field in objects[target], CSE2_CODES[6], "unknown consumer field")
        if transform == "IDENTITY":
            require(
                objects[source][source_field] == objects[target][target_field],
                CSE2_CODES[6],
                f"{source}.{source_field} != {target}.{target_field}",
            )
        elif transform == "RAW_JCS_SHA256":
            require(source_field == "$JCS", CSE2_CODES[6], "JCS source marker")
            require(
                sha256(jcs(objects[source])) == objects[target][target_field],
                CSE2_CODES[6],
                f"{source} JCS digest != {target}.{target_field}",
            )
        covered.add((target, target_field))
    c2 = objects["C2"]
    expected: set[tuple[str, str]] = set()
    for name, obj in objects.items():
        if name == "C2":
            continue
        for field in obj:
            if field != "schema" and field in c2:
                expected.add((name, field))
    require(expected <= covered, CSE2_CODES[6], "equality inventory is not exhaustive")
    required_edges = {
        ("C2", "$JCS", "Y1", "control_seal_capture_contract_sha256"),
        ("C2", "$JCS", "V2", "control_seal_capture_contract_sha256"),
        ("L1", "$JCS", "Y1", "controller_launch_receipt_sha256"),
        ("L1", "$JCS", "V2", "controller_launch_receipt_sha256"),
        ("S2", "$JCS", "Y1", "control_seal_snapshot_receipt_sha256"),
        ("S2", "$JCS", "V2", "control_seal_snapshot_receipt_sha256"),
        ("E1", "$JCS", "Y1", "candidate_exit_receipt_sha256"),
        ("E1", "$JCS", "V2", "candidate_exit_receipt_sha256"),
        ("X2", "$JCS", "Y1", "control_seal_capture_receipt_sha256"),
        ("X2", "$JCS", "V2", "control_seal_capture_receipt_sha256"),
        ("Y1", "$JCS", "V2", "control_seal_raw_evidence_receipt_sha256"),
        ("M1", "raw_runtime_receipt_sha256", "Y1", "raw_runtime_receipt_sha256"),
        ("M1", "raw_runtime_receipt_sha256", "V2", "raw_runtime_receipt_sha256"),
        ("B1", "raw_bundle_sha256", "Y1", "raw_bundle_sha256"),
        ("B1", "raw_bundle_sha256", "V2", "raw_bundle_sha256"),
        ("B1", "raw_evidence_root_sha256", "Y1", "raw_evidence_root_sha256"),
        ("B1", "raw_evidence_root_sha256", "V2", "raw_evidence_root_sha256"),
        ("B1", "raw_logical_bytes_u64", "Y1", "raw_logical_bytes_u64"),
        ("B1", "raw_logical_bytes_u64", "V2", "raw_logical_bytes_u64"),
        ("B1", "raw_object_count", "Y1", "raw_object_count"),
        ("B1", "raw_object_count", "V2", "raw_object_count"),
    }
    require(required_edges <= seen, CSE2_CODES[6], "successor digest edges incomplete")
    return len(rules)


def equality_rule(
    producer: str,
    producer_field: str,
    consumer: str,
    consumer_field: str,
    transform: str,
) -> dict[str, str]:
    return {
        "producer_object": producer,
        "producer_field": producer_field,
        "consumer_object": consumer,
        "consumer_field": consumer_field,
        "transform": transform,
    }


def canonical_equality_rules(documents: dict[str, Any]) -> list[dict[str, str]]:
    rules: list[dict[str, str]] = []
    c2_required = documents["C2"]["required"]
    for target in ("L1", "S2", "X2", "Y1", "V2"):
        target_required = set(documents[target]["required"])
        for field in c2_required:
            if field != "schema" and field in target_required:
                rules.append(equality_rule("C2", field, target, field, "IDENTITY"))
    for target in ("L1", "S2", "X2", "Y1", "V2"):
        field = (
            "capture_contract_sha256"
            if target == "L1"
            else "control_seal_capture_contract_sha256"
        )
        rules.append(
            equality_rule("C2", "$JCS", target, field, "RAW_JCS_SHA256")
        )
    digest_edges = (
        ("L1", ("S2", "X2", "Y1", "V2"), "controller_launch_receipt_sha256"),
        ("S2", ("X2", "Y1", "V2"), "control_seal_snapshot_receipt_sha256"),
        ("E1", ("X2", "Y1", "V2"), "candidate_exit_receipt_sha256"),
        ("X2", ("Y1", "V2"), "control_seal_capture_receipt_sha256"),
        ("Y1", ("V2",), "control_seal_raw_evidence_receipt_sha256"),
    )
    for producer, consumers, field in digest_edges:
        for consumer in consumers:
            rules.append(
                equality_rule(
                    producer,
                    "$JCS",
                    consumer,
                    field,
                    "RAW_JCS_SHA256",
                )
            )
    for field in (
        "no_writable_alias_composite_sha256",
        "plan_entry_count",
        "plan_serialized_bytes",
        "plan_tail_zero",
        "process_vm_readv_passes",
        "process_vm_readv_successful_read_count",
        "process_vm_readv_syscall_attempt_count",
        "process_vm_readv_bytes_u64",
    ):
        rules.append(equality_rule("S2", field, "V2", field, "IDENTITY"))
    for field in (
        "snapshot_container_replay_state_sha256",
        "snapshot_receipt_replay_state_sha256",
    ):
        rules.append(equality_rule("X2", field, "V2", field, "IDENTITY"))
    for target in ("Y1", "V2"):
        rules.extend(
            [
                equality_rule(
                    "B1",
                    "$RAW",
                    target,
                    "raw_bundle_sha256",
                    "RAW_BINARY_SHA256",
                ),
                equality_rule(
                    "B1",
                    "$RAW",
                    target,
                    "raw_evidence_root_sha256",
                    "RAW_ROOT_V2",
                ),
                equality_rule(
                    "B1",
                    "raw_bundle_bytes_u64",
                    target,
                    "raw_bundle_bytes_u64",
                    "IDENTITY",
                ),
                equality_rule(
                    "B1",
                    "raw_logical_bytes_u64",
                    target,
                    "raw_logical_bytes_u64",
                    "IDENTITY",
                ),
                equality_rule(
                    "B1",
                    "raw_object_count",
                    target,
                    "raw_object_count",
                    "IDENTITY",
                ),
                equality_rule(
                    "M1",
                    "raw_runtime_receipt_sha256",
                    target,
                    "raw_runtime_receipt_sha256",
                    "IDENTITY",
                ),
            ]
        )
    rules.extend(
        [
            equality_rule(
                "L1",
                "raw_bundle_lifecycle",
                "Y1",
                "raw_bundle_final_state_sha256",
                "SEALED_STATE_V1",
            ),
            equality_rule(
                "L1",
                "capture_report_lifecycle",
                "Y1",
                "capture_report_final_state_sha256",
                "SEALED_STATE_V1",
            ),
        ]
    )
    encoded = [jcs(rule) for rule in rules]
    require(len(encoded) == len(set(encoded)), CSE2_CODES[6], "canonical rule duplicate")
    return rules


def sealed_state_digest(value: Any) -> str:
    domain = b"tetra.control-seal.sealed-state.v1\x00"
    return sha256(domain + jcs(value))


def verify_external_equality(
    objects: dict[str, Any],
    raw_objects: dict[str, bytes],
    raw_bundle: bytes,
    bundle_facts: dict[str, Any],
    documents: dict[str, Any],
) -> int:
    expected_rules = canonical_equality_rules(documents)
    c2 = objects["C2"]
    graph_edges = [
        [rule["producer_object"], rule["consumer_object"]]
        for rule in c2["equality_rules"]
        if rule["producer_object"] != rule["consumer_object"]
    ]
    verify_graph(graph_edges, exact=False)
    require(
        c2["equality_rules"] == expected_rules,
        CSE2_CODES[6],
        "C2 equality rules differ from schema-derived canonical set",
    )
    require(
        c2["equality_rule_table_sha256"] == sha256(jcs(expected_rules)),
        CSE2_CODES[6],
        "C2 equality rule table digest",
    )
    virtual = {
        "B1": {
            "raw_bundle_bytes_u64": str(len(raw_bundle)),
            "raw_logical_bytes_u64": str(bundle_facts["raw_logical_bytes"]),
            "raw_object_count": bundle_facts["raw_object_count"],
        },
        "M1": {
            "raw_runtime_receipt_sha256": bundle_facts[
                "raw_runtime_receipt_sha256"
            ],
        },
    }
    for rule in expected_rules:
        producer = rule["producer_object"]
        producer_field = rule["producer_field"]
        transform = rule["transform"]
        if transform == "IDENTITY":
            source = objects.get(producer, virtual.get(producer))
            require(source is not None, CSE2_CODES[6], f"unknown producer {producer}")
            expected = source[producer_field]
        elif transform == "RAW_JCS_SHA256":
            require(producer_field == "$JCS", CSE2_CODES[6], "JCS field marker")
            expected = sha256(raw_objects[producer])
        elif transform == "RAW_BINARY_SHA256":
            require(
                producer == "B1" and producer_field == "$RAW",
                CSE2_CODES[6],
                "binary transform source",
            )
            expected = sha256(raw_bundle)
        elif transform == "RAW_ROOT_V2":
            require(
                producer == "B1" and producer_field == "$RAW",
                CSE2_CODES[6],
                "raw-root transform source",
            )
            expected = bundle_facts["raw_evidence_root_sha256"]
        elif transform == "SEALED_STATE_V1":
            require(producer in objects, CSE2_CODES[6], "sealed-state producer")
            expected = sealed_state_digest(objects[producer][producer_field])
        else:
            raise SemanticError(CSE2_CODES[6], f"unknown transform {transform}")
        consumer = rule["consumer_object"]
        consumer_field = rule["consumer_field"]
        require(
            objects[consumer][consumer_field] == expected,
            CSE2_CODES[6],
            f"{producer}.{producer_field} -> {consumer}.{consumer_field}",
        )
    return len(expected_rules)


def pattern_bytes(label: str, count: int) -> bytes:
    seed = hashlib.sha256(label.encode("ascii")).digest()
    return (seed * ((count + len(seed) - 1) // len(seed)))[:count]


def bundle_contract_digest(layout: Any) -> str:
    bundle = layout["raw_bundle"]
    preimage = bytearray(BUNDLE_CONTRACT_DOMAIN)
    preimage.extend(bundle["magic"].encode("ascii"))
    preimage.extend(struct.pack("<IIQ", bundle["abi"], bundle["header_bytes"],
                                bundle["bundle_bytes"]))
    preimage.extend(
        struct.pack(
            "<IIIIQQQI",
            bundle["object_count"],
            bundle["index_row_bytes"],
            bundle["index_offset"],
            bundle["flags"],
            bundle["snapshot_container_offset"],
            bundle["snapshot_container_bytes"],
            bundle["json_slot_bytes"],
            bundle["object_count"],
        )
    )
    for kind, encoding, offset, slot, policy, role, _ in bundle["rows"]:
        preimage.extend(struct.pack("<IIQQII", kind, encoding, offset, slot,
                                    policy, role))
    return sha256(bytes(preimage))


def verify_bundle_contract_mutations(layout: Any) -> int:
    variants: list[Any] = []
    flags = copy.deepcopy(layout)
    flags["raw_bundle"]["flags"] = 14
    variants.append(flags)
    row_order = copy.deepcopy(layout)
    rows = row_order["raw_bundle"]["rows"]
    rows[5], rows[6] = rows[6], rows[5]
    variants.append(row_order)
    policy = copy.deepcopy(layout)
    policy["raw_bundle"]["rows"][0][4] = 2
    variants.append(policy)
    role = copy.deepcopy(layout)
    role["raw_bundle"]["rows"][0][5] = 2
    variants.append(role)
    magic = copy.deepcopy(layout)
    magic["raw_bundle"]["magic"] = "T4CSRAW2"
    variants.append(magic)
    expected = layout["expected"]["bundle_contract_sha256"]
    for index, variant in enumerate(variants):
        require(
            bundle_contract_digest(variant) != expected,
            CSE2_CODES[9],
            f"bundle-contract mutation {index} collided",
        )
    return len(variants)


def type_contract_digests(root: Path, chain: Any) -> dict[str, bytes]:
    memrt = root / "docs/architecture/execution_kernel_memrt_binding_v1.md"
    union = root / "docs/contracts/release/v1-roadmap-execution-receipts.v1.schema.json"
    digest_by_name = {
        "L1": hashlib.sha256((root / SCHEMA_PATHS["L1"]).read_bytes()).digest(),
        "S2": hashlib.sha256((root / SCHEMA_PATHS["S2"]).read_bytes()).digest(),
        "E1": hashlib.sha256(union.read_bytes()).digest(),
        "X2": hashlib.sha256((root / SCHEMA_PATHS["X2"]).read_bytes()).digest(),
    }
    memrt_digest = hashlib.sha256(memrt.read_bytes()).digest()
    for name in ("M1", "CONTROL1", "EVIDENCE1", "PLAN1"):
        digest_by_name[name] = memrt_digest
    for name in ("CONTROL2", "EVIDENCE2", "PLAN2"):
        digest_by_name[name] = memrt_digest
    c2_digest = hashlib.sha256(jcs(chain["objects"]["C2"])).digest()
    digest_by_name["MAPS1"] = c2_digest
    digest_by_name["MAPS2"] = c2_digest
    return digest_by_name


def bundle_payloads(
    chain: Any,
    layout: Any,
    m1_raw: bytes | None = None,
) -> dict[str, bytes]:
    if m1_raw is None:
        m1_raw = bytes(range(160))
    require(len(m1_raw) == 160, CSE2_CODES[4], "M1 payload length")
    payloads = {
        "L1": jcs(chain["objects"]["L1"]),
        "M1": m1_raw,
        "S2": jcs(chain["objects"]["S2"]),
        "E1": jcs(chain["objects"]["E1"]),
        "X2": jcs(chain["objects"]["X2"]),
    }
    maps = b"00101000-00102000 r--p 00000000 00:00 0 [tetra-control]\n"
    payloads["MAPS1"] = maps
    payloads["MAPS2"] = maps
    for name, count in (
        ("CONTROL1", 4096),
        ("EVIDENCE1", 4096),
        ("PLAN1", 528384),
        ("CONTROL2", 4096),
        ("EVIDENCE2", 4096),
        ("PLAN2", 528384),
    ):
        payloads[name] = pattern_bytes(name, count)
    by_name = {row[6]: row for row in layout["raw_bundle"]["rows"]}
    for name, payload in payloads.items():
        slot = by_name[name][3]
        require(0 < len(payload) <= slot, CSE2_CODES[4], f"{name} logical length")
    return payloads


def build_bundle(
    root: Path,
    chain: Any,
    layout: Any,
    m1_raw: bytes | None = None,
) -> tuple[bytes, dict[str, Any]]:
    spec = layout["raw_bundle"]
    raw = bytearray(spec["bundle_bytes"])
    payloads = bundle_payloads(chain, layout, m1_raw)
    types = type_contract_digests(root, chain)
    row_meta: list[dict[str, Any]] = []
    for row in spec["rows"]:
        kind, encoding, offset, slot, _, _, name = row
        payload = payloads[name]
        raw[offset : offset + len(payload)] = payload
        row_meta.append(
            {
                "kind": kind,
                "encoding": encoding,
                "offset": offset,
                "slot": slot,
                "logical": len(payload),
                "content": hashlib.sha256(payload).digest(),
                "type": types[name],
                "name": name,
            }
        )
    container_start = spec["snapshot_container_offset"]
    container_end = container_start + spec["snapshot_container_bytes"]
    container_digest = hashlib.sha256(raw[container_start:container_end]).digest()
    raw_logical = sum(row["logical"] for row in row_meta)
    contract = bytes.fromhex(bundle_contract_digest(layout))
    struct.pack_into("<8s", raw, 0, spec["magic"].encode("ascii"))
    struct.pack_into("<IIQ", raw, 8, spec["abi"], spec["header_bytes"],
                     spec["bundle_bytes"])
    struct.pack_into("<IIII", raw, 24, spec["object_count"],
                     spec["index_row_bytes"], spec["index_offset"], spec["flags"])
    struct.pack_into("<QQQQ", raw, 40, container_start,
                     spec["snapshot_container_bytes"], spec["json_slot_bytes"],
                     raw_logical)
    objects = chain["objects"]
    c2_jcs = jcs(objects["C2"])
    raw[80:112] = raw_digest(objects["C2"]["attempt_binding_sha256"])
    raw[112:144] = raw_digest(objects["C2"]["execution_generation_id"])
    raw[144:176] = hashlib.sha256(c2_jcs).digest()
    raw[176:208] = raw_digest(objects["C2"]["candidate_executable_sha256"])
    raw[208:240] = raw_digest(objects["C2"]["source_tree_sha256"])
    for offset, name in ((240, "L1"), (272, "M1"), (304, "S2"),
                         (336, "E1"), (368, "X2")):
        raw[offset : offset + 32] = hashlib.sha256(payloads[name]).digest()
    raw[400:432] = container_digest
    raw[432:464] = contract
    raw[464:484] = bytes.fromhex(objects["C2"]["head_commit"])
    for index, row in enumerate(row_meta):
        offset = spec["index_offset"] + index * spec["index_row_bytes"]
        struct.pack_into("<IIQQQ", raw, offset, row["kind"], row["encoding"],
                         row["offset"], row["slot"], row["logical"])
        raw[offset + 32 : offset + 64] = row["content"]
        raw[offset + 64 : offset + 96] = row["type"]
    bundle_digest = hashlib.sha256(raw).digest()
    root_preimage = bytearray(b"tetra.control-seal.raw-root.v2\x00")
    root_preimage.extend(bundle_digest)
    root_preimage.extend(struct.pack("<QI", len(raw), len(row_meta)))
    for row in row_meta:
        root_preimage.extend(row["content"])
    metadata = {
        "rows": row_meta,
        "payloads": payloads,
        "types": types,
        "raw_logical_bytes": raw_logical,
        "snapshot_container_sha256": container_digest.hex(),
        "bundle_contract_sha256": contract.hex(),
        "raw_bundle_sha256": bundle_digest.hex(),
        "raw_evidence_root_sha256": hashlib.sha256(root_preimage).hexdigest(),
    }
    return bytes(raw), metadata


def parse_bundle(
    root: Path,
    raw: bytes,
    chain: Any,
    layout: Any,
    expected: dict[str, Any],
) -> dict[str, Any]:
    spec = layout["raw_bundle"]
    require(len(raw) == spec["bundle_bytes"], CSE2_CODES[4], "bundle length")
    require(raw[0:8] == spec["magic"].encode(), CSE2_CODES[4], "bundle magic")
    abi, header, size = struct.unpack_from("<IIQ", raw, 8)
    require((abi, header, size) == (1, 4096, len(raw)), CSE2_CODES[4], "header")
    count, row_bytes, index, flags = struct.unpack_from("<IIII", raw, 24)
    require((count, row_bytes, index, flags) == (13, 96, 512, 15),
            CSE2_CODES[4], "index header")
    container_offset, container_bytes, json_slot, raw_logical = struct.unpack_from(
        "<QQQQ", raw, 40
    )
    require(
        (container_offset, container_bytes, json_slot) == (4096, 3178496, 65536),
        CSE2_CODES[4],
        "container layout",
    )
    require(raw[72:80] == bytes(8) and raw[488:512] == bytes(24),
            CSE2_CODES[4], "header reserved")
    objects = chain["objects"]
    require(
        raw[80:112] == raw_digest(objects["C2"]["attempt_binding_sha256"]),
        CSE2_CODES[6],
        "bundle attempt binding",
    )
    require(
        raw[112:144] == raw_digest(objects["C2"]["execution_generation_id"]),
        CSE2_CODES[6],
        "bundle execution generation",
    )
    require(raw[144:176] == hashlib.sha256(jcs(objects["C2"])).digest(),
            CSE2_CODES[6], "bundle C2 digest")
    require(
        raw[176:208] == raw_digest(objects["C2"]["candidate_executable_sha256"]),
        CSE2_CODES[1],
        "bundle candidate executable",
    )
    require(raw[208:240] == raw_digest(objects["C2"]["source_tree_sha256"]),
            CSE2_CODES[6], "bundle source tree")
    require(raw[464:484] == bytes.fromhex(objects["C2"]["head_commit"]),
            CSE2_CODES[6], "bundle HEAD")
    require(raw[484:488] == bytes(4), CSE2_CODES[6], "bundle dirty flag")
    require(raw[1760:4096] == bytes(2336), CSE2_CODES[4], "index padding")
    payloads = bundle_payloads(chain, layout)
    types = type_contract_digests(root, chain)
    for digest_offset, name in (
        (240, "L1"),
        (272, "M1"),
        (304, "S2"),
        (336, "E1"),
        (368, "X2"),
    ):
        require(
            raw[digest_offset : digest_offset + 32]
            == hashlib.sha256(payloads[name]).digest(),
            CSE2_CODES[6],
            f"bundle {name} header digest",
        )
    parsed_rows: list[dict[str, Any]] = []
    for row_number, static in enumerate(spec["rows"]):
        row_offset = index + row_number * row_bytes
        kind, encoding, offset, slot, logical = struct.unpack_from(
            "<IIQQQ", raw, row_offset
        )
        require((kind, encoding, offset, slot) == tuple(static[:4]),
                CSE2_CODES[4], f"row {row_number} layout")
        name = static[6]
        require(logical == len(payloads[name]), CSE2_CODES[4], f"{name} logical")
        require(offset + slot <= len(raw), CSE2_CODES[4], f"{name} range")
        content = raw[offset : offset + logical]
        stored_content = raw[row_offset + 32 : row_offset + 64]
        require(hashlib.sha256(content).digest() == stored_content,
                CSE2_CODES[5], f"{name} content digest")
        require(content == payloads[name], CSE2_CODES[6], f"{name} equality edge")
        require(raw[row_offset + 64 : row_offset + 96] == types[name],
                CSE2_CODES[6], f"{name} type digest")
        if encoding == 2:
            require(content == jcs(load_jcs_bytes(content)),
                    CSE2_CODES[0], f"{name} is not JCS")
            require(raw[offset + logical : offset + slot] == bytes(slot - logical),
                    CSE2_CODES[4], f"{name} padding")
        parsed_rows.append({"content": stored_content, "name": name})
    container = raw[container_offset : container_offset + container_bytes]
    require(hashlib.sha256(container).digest() == raw[400:432],
            CSE2_CODES[5], "snapshot container digest")
    require(raw[400:432].hex() == expected["snapshot_container_sha256"],
            CSE2_CODES[9], "snapshot container golden")
    require(raw[432:464].hex() == bundle_contract_digest(layout),
            CSE2_CODES[4], "bundle contract digest")
    require(raw[432:464].hex() == expected["bundle_contract_sha256"],
            CSE2_CODES[9], "bundle contract golden")
    bundle_digest = hashlib.sha256(raw).digest()
    preimage = bytearray(RAW_ROOT_DOMAIN)
    preimage.extend(bundle_digest)
    preimage.extend(struct.pack("<QI", len(raw), len(parsed_rows)))
    for row in parsed_rows:
        preimage.extend(row["content"])
    root_digest = hashlib.sha256(preimage).hexdigest()
    require(raw_logical == expected["raw_logical_bytes"],
            CSE2_CODES[9], "raw logical golden")
    require(bundle_digest.hex() == expected["raw_bundle_sha256"],
            CSE2_CODES[9], "raw bundle golden")
    require(root_digest == expected["raw_evidence_root_sha256"],
            CSE2_CODES[9], "raw root golden")
    return {
        "raw_bundle_sha256": bundle_digest.hex(),
        "raw_evidence_root_sha256": root_digest,
        "raw_logical_bytes": raw_logical,
    }


def parse_external_bundle(
    root: Path,
    raw: bytes,
    objects: dict[str, Any],
    raw_objects: dict[str, bytes],
    m1_raw: bytes,
) -> dict[str, Any]:
    require(len(raw) == 3444736, CSE2_CODES[4], "external B1 length")
    require(raw[0:8] == b"T4CSRAW1", CSE2_CODES[4], "external B1 magic")
    require(
        struct.unpack_from("<IIQ", raw, 8) == (1, 4096, 3444736),
        CSE2_CODES[4],
        "external B1 ABI/header/size",
    )
    require(
        struct.unpack_from("<IIII", raw, 24) == (13, 96, 512, 15),
        CSE2_CODES[4],
        "external B1 index header",
    )
    require(
        struct.unpack_from("<QQQ", raw, 40) == (4096, 3178496, 65536),
        CSE2_CODES[4],
        "external B1 container layout",
    )
    require(
        raw[72:80] == bytes(8)
        and raw[484:512] == bytes(28)
        and raw[1760:4096] == bytes(2336),
        CSE2_CODES[4],
        "external B1 reserved bytes",
    )
    c2 = objects["C2"]
    require(
        raw[80:112].hex() == c2["attempt_binding_sha256"]
        and raw[112:144].hex() == c2["execution_generation_id"],
        CSE2_CODES[6],
        "external B1 attempt/generation",
    )
    require(
        raw[144:176] == hashlib.sha256(raw_objects["C2"]).digest(),
        CSE2_CODES[6],
        "external B1 C2 digest",
    )
    require(
        raw[176:208].hex() == c2["candidate_executable_sha256"],
        CSE2_CODES[1],
        "external B1 candidate executable",
    )
    require(
        raw[208:240].hex() == c2["source_tree_sha256"]
        and raw[464:484].hex() == c2["head_commit"],
        CSE2_CODES[6],
        "external B1 source identity",
    )
    literal_rows = [
        (1, 2, 3182592, 65536, "L1"),
        (2, 1, 2105344, 4096, "M1"),
        (3, 2, 3248128, 65536, "S2"),
        (4, 2, 3313664, 65536, "E1"),
        (5, 2, 3379200, 65536, "X2"),
        (6, 3, 8192, 1048576, "MAPS1"),
        (7, 3, 1056768, 1048576, "MAPS2"),
        (8, 1, 2109440, 4096, "CONTROL1"),
        (9, 1, 2113536, 4096, "EVIDENCE1"),
        (10, 1, 2117632, 528384, "PLAN1"),
        (11, 1, 2646016, 4096, "CONTROL2"),
        (12, 1, 2650112, 4096, "EVIDENCE2"),
        (13, 1, 2654208, 528384, "PLAN2"),
    ]
    maps = b"00101000-00102000 r--p 00000000 00:00 0 [tetra-control]\n"
    payloads = {
        "L1": raw_objects["L1"],
        "M1": m1_raw,
        "S2": raw_objects["S2"],
        "E1": raw_objects["E1"],
        "X2": raw_objects["X2"],
        "MAPS1": maps,
        "MAPS2": maps,
    }
    for name, count in (
        ("CONTROL1", 4096),
        ("EVIDENCE1", 4096),
        ("PLAN1", 528384),
        ("CONTROL2", 4096),
        ("EVIDENCE2", 4096),
        ("PLAN2", 528384),
    ):
        seed = hashlib.sha256(name.encode("ascii")).digest()
        payloads[name] = (seed * ((count + 31) // 32))[:count]
    memrt = root / "docs/architecture/execution_kernel_memrt_binding_v1.md"
    union = root / EXECUTION_RECEIPT_SCHEMA_PATH
    type_digests = {
        "L1": hashlib.sha256((root / SCHEMA_PATHS["L1"]).read_bytes()).digest(),
        "S2": hashlib.sha256((root / SCHEMA_PATHS["S2"]).read_bytes()).digest(),
        "E1": hashlib.sha256(union.read_bytes()).digest(),
        "X2": hashlib.sha256((root / SCHEMA_PATHS["X2"]).read_bytes()).digest(),
    }
    memrt_digest = hashlib.sha256(memrt.read_bytes()).digest()
    for name in (
        "M1",
        "CONTROL1",
        "EVIDENCE1",
        "PLAN1",
        "CONTROL2",
        "EVIDENCE2",
        "PLAN2",
    ):
        type_digests[name] = memrt_digest
    c2_digest = hashlib.sha256(raw_objects["C2"]).digest()
    type_digests["MAPS1"] = c2_digest
    type_digests["MAPS2"] = c2_digest
    for offset, name in (
        (240, "L1"),
        (272, "M1"),
        (304, "S2"),
        (336, "E1"),
        (368, "X2"),
    ):
        require(
            raw[offset : offset + 32] == hashlib.sha256(payloads[name]).digest(),
            CSE2_CODES[5],
            f"external B1 {name} header digest",
        )
    require(
        raw[432:464].hex()
        == "a4bc0ee7695f85135e048748080ec3b2eb66c869a9ad07bd9454f57c13aa955c",
        CSE2_CODES[4],
        "external B1 contract digest",
    )
    content_digests: list[bytes] = []
    raw_logical = 0
    for row_number, (kind, encoding, offset, slot, name) in enumerate(literal_rows):
        row_offset = 512 + row_number * 96
        actual = struct.unpack_from("<IIQQQ", raw, row_offset)
        require(
            actual[:4] == (kind, encoding, offset, slot),
            CSE2_CODES[4],
            f"external B1 row {row_number} layout",
        )
        logical = actual[4]
        expected_payload = payloads[name]
        require(logical == len(expected_payload), CSE2_CODES[4], f"{name} logical")
        require(offset + slot <= len(raw), CSE2_CODES[4], f"{name} range")
        content = raw[offset : offset + logical]
        stored_digest = raw[row_offset + 32 : row_offset + 64]
        require(
            hashlib.sha256(content).digest() == stored_digest,
            CSE2_CODES[5],
            f"external B1 {name} content digest",
        )
        require(
            content == expected_payload,
            CSE2_CODES[6],
            f"external B1 {name} content",
        )
        require(
            raw[row_offset + 64 : row_offset + 96] == type_digests[name],
            CSE2_CODES[6],
            f"external B1 {name} type digest",
        )
        require(
            raw[offset + logical : offset + slot] == bytes(slot - logical),
            CSE2_CODES[4],
            f"external B1 {name} padding",
        )
        content_digests.append(stored_digest)
        raw_logical += logical
    require(
        struct.unpack_from("<Q", raw, 64)[0] == raw_logical,
        CSE2_CODES[4],
        "external B1 logical-byte header",
    )
    container = raw[4096:3182592]
    container_digest = hashlib.sha256(container).digest()
    require(
        raw[400:432] == container_digest,
        CSE2_CODES[5],
        "external B1 container digest",
    )
    require(
        objects["X2"]["snapshot_container_sha256"] == container_digest.hex(),
        CSE2_CODES[6],
        "X2 snapshot container digest",
    )
    bundle_digest = hashlib.sha256(raw).digest()
    root_preimage = bytearray(b"tetra.control-seal.raw-root.v2\x00")
    root_preimage.extend(bundle_digest)
    root_preimage.extend(struct.pack("<QI", len(raw), len(literal_rows)))
    for digest in content_digests:
        root_preimage.extend(digest)
    root_digest = hashlib.sha256(root_preimage).hexdigest()
    lifecycle = objects["L1"]["raw_bundle_lifecycle"]
    require(
        lifecycle["final_size_min_u64"] == str(len(raw))
        and lifecycle["final_size_max_u64"] == str(len(raw))
        and lifecycle["final_seals_u32"] == 15,
        CSE2_CODES[3],
        "external B1 final lifecycle",
    )
    return {
        "raw_bundle_sha256": bundle_digest.hex(),
        "raw_evidence_root_sha256": root_digest,
        "raw_logical_bytes": raw_logical,
        "raw_object_count": len(literal_rows),
        "snapshot_container_sha256": container_digest.hex(),
        "raw_runtime_receipt_sha256": hashlib.sha256(payloads["M1"]).hexdigest(),
    }


def verify_contract_schema_pins(root: Path, c2: Any) -> None:
    pins = {
        "launch_receipt_schema_sha256": SCHEMA_PATHS["L1"],
        "snapshot_receipt_schema_sha256": SCHEMA_PATHS["S2"],
        "capture_receipt_schema_sha256": SCHEMA_PATHS["X2"],
        "raw_evidence_receipt_schema_sha256": SCHEMA_PATHS["Y1"],
        "domain_verdict_schema_sha256": SCHEMA_PATHS["V2"],
        "execution_receipt_union_sha256": EXECUTION_RECEIPT_SCHEMA_PATH,
    }
    for field, path in pins.items():
        require(
            c2[field] == sha256((root / path).read_bytes()),
            CSE2_CODES[9],
            f"C2 source pin {field}",
        )


def verify_external_mapping_instance(s2: Any) -> None:
    rows = []
    for mapping in s2["mappings"]:
        rows.append(
            [
                mapping["kind"],
                mapping["elf_load_ordinal"],
                int(mapping["link_vaddr"], 16),
                int(mapping["runtime_base"], 16),
                int(mapping["logical_bytes_u64"]),
                int(mapping["page_extent_bytes_u64"]),
                int(mapping["tail_bytes_u64"]),
            ]
        )
    verify_mapping_rows(rows)
    require(
        s2["first_maps_snapshot_sha256"]
        == s2["second_maps_snapshot_sha256"],
        CSE2_CODES[7],
        "maps snapshots differ",
    )
    by_kind = {mapping["kind"]: mapping for mapping in s2["mappings"]}
    digest_fields = {
        "CONTROL": ("control_page_pass1_sha256", "control_page_pass2_sha256"),
        "EVIDENCE": ("evidence_page_pass1_sha256", "evidence_page_pass2_sha256"),
        "PLAN": ("plan_page_pass1_sha256", "plan_page_pass2_sha256"),
    }
    for kind, fields in digest_fields.items():
        digest = by_kind[kind]["content_sha256"]
        require(
            s2[fields[0]] == digest and s2[fields[1]] == digest,
            CSE2_CODES[7],
            f"{kind} mapping digest",
        )


def verify_external_object_bindings(
    objects: dict[str, Any],
    raw_objects: dict[str, bytes],
    activation: bytes,
) -> dict[str, Any]:
    c2 = objects["C2"]
    l1 = objects["L1"]
    s2 = objects["S2"]
    x2 = objects["X2"]
    y1 = objects["Y1"]
    v2 = objects["V2"]
    matrix_digest = verify_l1_instance(l1, c2)
    activation_facts = parse_external_activation(activation, objects, raw_objects)
    require(
        s2["capture_worker_identity_sha256"]
        == sha256(jcs(l1["capture_worker_identity"])),
        CSE2_CODES[1],
        "S2 capture-worker identity digest",
    )
    lifecycle_edges = {
        "raw_sink_object_binding_sha256": "raw_sink_lifecycle",
        "snapshot_container_object_binding_sha256": "snapshot_container_lifecycle",
        "snapshot_receipt_object_binding_sha256": "snapshot_receipt_lifecycle",
    }
    for field, lifecycle_name in lifecycle_edges.items():
        require(
            s2[field] == l1[lifecycle_name]["object_binding_sha256"],
            CSE2_CODES[3],
            f"S2 {field}",
        )
    require(
        s2["snapshot_container_sealed_state_sha256"]
        == sealed_state_digest(l1["snapshot_container_lifecycle"]),
        CSE2_CODES[3],
        "S2 snapshot-container sealed state",
    )
    require(
        x2["snapshot_container_replay_state_sha256"]
        == sealed_state_digest(l1["snapshot_container_lifecycle"]),
        CSE2_CODES[3],
        "X2 snapshot-container replay state",
    )
    require(
        x2["snapshot_receipt_replay_state_sha256"]
        == sealed_state_digest(l1["snapshot_receipt_lifecycle"]),
        CSE2_CODES[3],
        "X2 snapshot-receipt replay state",
    )
    require(
        y1["capture_producer_binding_sha256"] == sha256(raw_objects["C2"]),
        CSE2_CODES[6],
        "Y1 capture-producer binding",
    )
    require(
        not y1["domain_verdict_emitted"]
        and not v2["external_publication_authorized"],
        CSE2_CODES[6],
        "external publication boundary",
    )
    verify_external_mapping_instance(s2)
    require(
        x2["capture_worker_process_dead"]
        and x2["process_tree_dead"]
        and x2["sigcont_sent"],
        CSE2_CODES[3],
        "X2 shutdown lifecycle",
    )
    return {
        "ofd_matrix_sha256": matrix_digest,
        "activation_sha256": activation_facts["sha256"],
    }


def replay_loaded(
    root: Path,
    raw_objects: dict[str, bytes],
    activation: bytes,
    raw_bundle: bytes,
    m1_raw: bytes,
) -> dict[str, Any]:
    objects = {
        name: parse_jcs_raw(raw, f"external {name}")
        for name, raw in raw_objects.items()
    }
    documents = schema_documents(root)
    validate_external_schemas(objects, documents)
    verify_contract_schema_pins(root, objects["C2"])
    object_facts = verify_external_object_bindings(
        objects,
        raw_objects,
        activation,
    )
    require(len(m1_raw) == 160, CSE2_CODES[4], "external M1 length")
    bundle_facts = parse_external_bundle(
        root,
        raw_bundle,
        objects,
        raw_objects,
        m1_raw,
    )
    equality_count = verify_external_equality(
        objects,
        raw_objects,
        raw_bundle,
        bundle_facts,
        documents,
    )
    return {
        "status": "PASS",
        "external_replay": True,
        "input_artifact_count": 10,
        "schema_valid_artifact_count": 7,
        "activation_bytes": len(activation),
        "raw_bundle_bytes": len(raw_bundle),
        "raw_bundle_sha256": bundle_facts["raw_bundle_sha256"],
        "raw_evidence_root_sha256": bundle_facts[
            "raw_evidence_root_sha256"
        ],
        "raw_logical_bytes": bundle_facts["raw_logical_bytes"],
        "ofd_pair_rows": 66,
        "ofd_matrix_sha256": object_facts["ofd_matrix_sha256"],
        "declared_transaction_output_count": 16,
        "equality_rule_count": equality_count,
    }


def replay_paths(
    root: Path,
    paths: dict[str, Path],
    activation_path: Path,
    raw_bundle_path: Path,
    m1_path: Path,
) -> dict[str, Any]:
    raw_objects: dict[str, bytes] = {}
    for name, path in paths.items():
        _, raw = load_jcs(path)
        raw_objects[name] = raw
    activation_hex = b"".join(activation_path.read_bytes().split())
    try:
        activation = bytes.fromhex(activation_hex.decode("ascii"))
    except (UnicodeDecodeError, ValueError) as error:
        raise SemanticError(CSE2_CODES[0], f"activation hex: {error}")
    raw_bundle = load_zlib_hex(raw_bundle_path)
    try:
        m1_raw = bytes.fromhex(b"".join(m1_path.read_bytes().split()).decode("ascii"))
    except (UnicodeDecodeError, ValueError) as error:
        raise SemanticError(CSE2_CODES[4], f"M1 hex: {error}")
    return replay_loaded(root, raw_objects, activation, raw_bundle, m1_raw)


def parse_historical_bundle_facts(
    raw: bytes,
    raw_objects: dict[str, bytes],
    m1_raw: bytes,
) -> dict[str, Any]:
    """Verify the frozen v2 bundle without rebinding it to current authority."""
    require(len(raw) == 3444736, CSE2_CODES[4], "historical B1 length")
    require(raw[:8] == b"T4CSRAW1", CSE2_CODES[4], "historical B1 magic")
    require(
        struct.unpack_from("<IIQ", raw, 8) == (1, 4096, len(raw)),
        CSE2_CODES[4],
        "historical B1 header",
    )
    require(
        struct.unpack_from("<IIII", raw, 24) == (13, 96, 512, 15),
        CSE2_CODES[4],
        "historical B1 index",
    )
    rows = [
        (1, 2, 3182592, 65536, raw_objects["L1"]),
        (2, 1, 2105344, 4096, m1_raw),
        (3, 2, 3248128, 65536, raw_objects["S2"]),
        (4, 2, 3313664, 65536, raw_objects["E1"]),
        (5, 2, 3379200, 65536, raw_objects["X2"]),
    ]
    content_digests: list[bytes] = []
    logical_total = 0
    for index in range(13):
        row_offset = 512 + index * 96
        kind, encoding, offset, slot, logical = struct.unpack_from(
            "<IIQQQ", raw, row_offset
        )
        if index < len(rows):
            expected_kind, expected_encoding, expected_offset, expected_slot, payload = (
                rows[index]
            )
            require(
                (kind, encoding, offset, slot)
                == (expected_kind, expected_encoding, expected_offset, expected_slot),
                CSE2_CODES[4],
                f"historical B1 row {index} layout",
            )
            require(logical == len(payload), CSE2_CODES[4], f"row {index} logical")
            require(
                raw[offset : offset + logical] == payload,
                CSE2_CODES[6],
                f"historical B1 row {index} content",
            )
        require(offset + slot <= len(raw), CSE2_CODES[4], f"row {index} range")
        content = raw[offset : offset + logical]
        digest = raw[row_offset + 32 : row_offset + 64]
        require(
            hashlib.sha256(content).digest() == digest,
            CSE2_CODES[5],
            f"historical B1 row {index} digest",
        )
        require(
            raw[offset + logical : offset + slot] == bytes(slot - logical),
            CSE2_CODES[4],
            f"historical B1 row {index} padding",
        )
        content_digests.append(digest)
        logical_total += logical
    require(
        struct.unpack_from("<Q", raw, 64)[0] == logical_total,
        CSE2_CODES[4],
        "historical B1 logical total",
    )
    bundle_digest = hashlib.sha256(raw).digest()
    root_preimage = bytearray(RAW_ROOT_DOMAIN)
    root_preimage.extend(bundle_digest)
    root_preimage.extend(struct.pack("<QI", len(raw), len(content_digests)))
    for digest in content_digests:
        root_preimage.extend(digest)
    return {
        "raw_bundle_bytes": len(raw),
        "raw_bundle_sha256": bundle_digest.hex(),
        "raw_evidence_root_sha256": hashlib.sha256(root_preimage).hexdigest(),
        "raw_logical_bytes": logical_total,
        "raw_object_count": len(content_digests),
    }


def historical_replay_paths(
    root: Path,
    paths: dict[str, Path],
    activation_path: Path,
    raw_bundle_path: Path,
    m1_path: Path,
) -> dict[str, Any]:
    raw_objects: dict[str, bytes] = {}
    objects: dict[str, Any] = {}
    for name, path in paths.items():
        value, raw = load_jcs(path)
        objects[name] = value
        raw_objects[name] = raw
    validate_external_schemas(objects, schema_documents(root))
    activation = bytes.fromhex(
        b"".join(activation_path.read_bytes().split()).decode("ascii")
    )
    require(len(activation) == 384, CSE2_CODES[0], "historical activation length")
    m1_raw = bytes.fromhex(b"".join(m1_path.read_bytes().split()).decode("ascii"))
    require(len(m1_raw) == 160, CSE2_CODES[4], "historical M1 length")
    facts = parse_historical_bundle_facts(
        load_zlib_hex(raw_bundle_path), raw_objects, m1_raw
    )
    require(
        objects["Y1"]["raw_bundle_sha256"] == facts["raw_bundle_sha256"],
        CSE2_CODES[5],
        "historical Y1 bundle binding",
    )
    require(
        objects["Y1"]["raw_evidence_root_sha256"]
        == facts["raw_evidence_root_sha256"],
        CSE2_CODES[8],
        "historical Y1 root binding",
    )
    facts.update(
        {
            "status": "PASS",
            "external_replay": True,
            "authority_mode": "HISTORICAL_NONPROMOTABLE",
            "promotion_eligible": False,
            "activation_bytes": len(activation),
            "input_artifact_count": 10,
            "schema_valid_artifact_count": 7,
        }
    )
    return facts


def cascade_external_artifacts(
    root: Path,
    objects: dict[str, Any],
    activation: bytes,
    layout: Any | None = None,
) -> tuple[dict[str, bytes], bytes, bytes]:
    activation_mutable = bytearray(activation)
    c2_raw = jcs(objects["C2"])
    c2_digest = sha256(c2_raw)
    objects["Y1"]["capture_producer_binding_sha256"] = c2_digest
    objects["L1"]["capture_contract_sha256"] = c2_digest
    for name in ("S2", "X2", "Y1", "V2"):
        objects[name]["control_seal_capture_contract_sha256"] = c2_digest
    activation_mutable[8:40] = bytes.fromhex(
        objects["C2"]["attempt_binding_sha256"]
    )
    activation_mutable[40:72] = bytes.fromhex(
        objects["C2"]["execution_generation_id"]
    )
    l1_raw = jcs(objects["L1"])
    activation_mutable[232:264] = hashlib.sha256(l1_raw).digest()
    activation_raw = bytes(activation_mutable)
    objects["S2"]["capture_worker_start_sha256"] = sha256(activation_raw)
    l1_digest = sha256(l1_raw)
    for name in ("S2", "X2", "Y1", "V2"):
        objects[name]["controller_launch_receipt_sha256"] = l1_digest
    s2_raw = jcs(objects["S2"])
    s2_digest = sha256(s2_raw)
    for name in ("X2", "Y1", "V2"):
        objects[name]["control_seal_snapshot_receipt_sha256"] = s2_digest
    e1_raw = jcs(objects["E1"])
    e1_digest = sha256(e1_raw)
    for name in ("X2", "Y1", "V2"):
        objects[name]["candidate_exit_receipt_sha256"] = e1_digest
    if layout is None:
        layout = load_json(root / LAYOUT_PATH)
    chain = {"objects": objects}
    first_bundle, first_metadata = build_bundle(root, chain, layout)
    del first_bundle
    objects["X2"]["snapshot_container_sha256"] = first_metadata[
        "snapshot_container_sha256"
    ]
    x2_raw = jcs(objects["X2"])
    x2_digest = sha256(x2_raw)
    objects["Y1"]["control_seal_capture_receipt_sha256"] = x2_digest
    objects["V2"]["control_seal_capture_receipt_sha256"] = x2_digest
    bundle, metadata = build_bundle(root, chain, layout)
    for name in ("Y1", "V2"):
        objects[name]["raw_bundle_sha256"] = metadata["raw_bundle_sha256"]
        objects[name]["raw_bundle_bytes_u64"] = str(len(bundle))
        objects[name]["raw_logical_bytes_u64"] = str(
            metadata["raw_logical_bytes"]
        )
        objects[name]["raw_object_count"] = 13
        objects[name]["raw_evidence_root_sha256"] = metadata[
            "raw_evidence_root_sha256"
        ]
    runtime_digest = sha256(bytes(range(160)))
    objects["Y1"]["raw_runtime_receipt_sha256"] = runtime_digest
    objects["V2"]["raw_runtime_receipt_sha256"] = runtime_digest
    objects["Y1"]["raw_bundle_final_state_sha256"] = sealed_state_digest(
        objects["L1"]["raw_bundle_lifecycle"]
    )
    objects["Y1"]["capture_report_final_state_sha256"] = sealed_state_digest(
        objects["L1"]["capture_report_lifecycle"]
    )
    y1_raw = jcs(objects["Y1"])
    objects["V2"]["control_seal_raw_evidence_receipt_sha256"] = sha256(y1_raw)
    raw_objects = {name: jcs(value) for name, value in objects.items()}
    return raw_objects, activation_raw, bundle


def mutate_external_case(
    name: str,
    root: Path,
    base_raw: dict[str, bytes],
    activation: bytes,
    raw_bundle: bytes,
) -> tuple[dict[str, bytes], bytes, bytes]:
    raw_objects = dict(base_raw)
    if name == "l1_jcs_trailing_lf":
        raw_objects["L1"] += b"\n"
        return raw_objects, activation, raw_bundle
    if name == "l1_jcs_noncanonical_order":
        value = parse_jcs_raw(raw_objects["L1"], "mutation L1")
        reversed_value = {key: value[key] for key in reversed(list(value))}
        raw_objects["L1"] = json.dumps(
            reversed_value,
            ensure_ascii=False,
            separators=(",", ":"),
        ).encode()
        return raw_objects, activation, raw_bundle
    if name == "l1_jcs_duplicate_key":
        prefix = b'{"schema":"tetra.invalid.duplicate","schema":'
        raw_objects["L1"] = prefix + raw_objects["L1"].split(b":", 1)[1]
        return raw_objects, activation, raw_bundle
    if name == "l1_jcs_bom":
        raw_objects["L1"] = b"\xef\xbb\xbf" + raw_objects["L1"]
        return raw_objects, activation, raw_bundle
    if name == "l1_jcs_float_integer":
        original = b'"pid_u32":84281096'
        replacement = b'"pid_u32":84281096.0'
        require(original in raw_objects["L1"], CSE2_CODES[9], "L1 integer probe")
        raw_objects["L1"] = raw_objects["L1"].replace(original, replacement, 1)
        return raw_objects, activation, raw_bundle
    if name == "l1_jcs_invalid_utf8":
        raw_objects["L1"] = b"\xff" + raw_objects["L1"]
        return raw_objects, activation, raw_bundle
    objects = {
        artifact: parse_jcs_raw(raw, f"mutation {artifact}")
        for artifact, raw in raw_objects.items()
    }
    if name == "candidate_executable_substitution":
        objects["L1"]["candidate_identity"]["executable_sha256"] = "f" * 64
    elif name == "ofd_invented_descriptor_matrix":
        descriptor_ids = [f"ATTACKER_DESCRIPTOR_{index:02d}" for index in range(12)]
        rows = []
        for left, right in itertools.combinations(descriptor_ids, 2):
            rows.append(
                {
                    "left_descriptor_id": left,
                    "right_descriptor_id": right,
                    "relation": "DIFFERENT_OBJECT",
                }
            )
        objects["L1"]["ofd_equivalence_matrix"] = rows
        objects["L1"]["ofd_equivalence_matrix_sha256"] = sha256(
            OFD_MATRIX_DOMAIN + jcs(rows)
        )
    elif name == "lifecycle_device_cross_substitution":
        objects["L1"]["raw_sink_lifecycle"]["device_u64"] = objects["L1"][
            "snapshot_container_lifecycle"
        ]["device_u64"]
    elif name == "coherent_transform_substitution":
        objects["L1"]["attempt_binding_sha256"] = "f" * 64
        for rule in objects["C2"]["equality_rules"]:
            if (
                rule["producer_object"] == "C2"
                and rule["producer_field"] == "attempt_binding_sha256"
                and rule["consumer_object"] == "L1"
            ):
                rule["transform"] = "RAW_ROOT_V2"
                break
        objects["C2"]["equality_rule_table_sha256"] = sha256(
            jcs(objects["C2"]["equality_rules"])
        )
        return cascade_external_artifacts(root, objects, activation)
    elif name == "attacker_chosen_equality_table":
        objects["C2"]["equality_rules"] = [
            equality_rule("C2", "dirty", "Y1", "dirty", "IDENTITY")
        ]
        objects["C2"]["equality_rule_table_sha256"] = sha256(
            jcs(objects["C2"]["equality_rules"])
        )
        return cascade_external_artifacts(root, objects, activation)
    elif name == "raw_root_descendant_cycle":
        objects["C2"]["equality_rules"].append(
            equality_rule(
                "Y1",
                "$JCS",
                "B1",
                "raw_bundle_sha256",
                "RAW_JCS_SHA256",
            )
        )
        objects["C2"]["equality_rule_table_sha256"] = sha256(
            jcs(objects["C2"]["equality_rules"])
        )
        return cascade_external_artifacts(root, objects, activation)
    elif name == "schema_pin_substitution":
        objects["C2"]["launch_receipt_schema_sha256"] = "f" * 64
        return cascade_external_artifacts(root, objects, activation)
    elif name == "mapping_runtime_overlap":
        objects["S2"]["mappings"][1]["runtime_base"] = objects["S2"][
            "mappings"
        ][0]["runtime_base"]
    elif name == "raw_bundle_magic_flip":
        mutated = bytearray(raw_bundle)
        mutated[0] ^= 1
        return raw_objects, activation, bytes(mutated)
    elif name == "raw_bundle_payload_flip":
        mutated = bytearray(raw_bundle)
        mutated[3182592] ^= 1
        return raw_objects, activation, bytes(mutated)
    elif name == "raw_bundle_m1_type_stale":
        mutated = bytearray(raw_bundle)
        m1_type_offset = 512 + 96 + 64
        mutated[m1_type_offset] ^= 1
        return raw_objects, activation, bytes(mutated)
    else:
        raise ValueError(f"unregistered external mutation: {name}")
    raw_objects["L1"] = jcs(objects["L1"])
    raw_objects["S2"] = jcs(objects["S2"])
    return raw_objects, activation, raw_bundle


def verify_external_mutations(
    root: Path,
    paths: dict[str, Path],
    activation_path: Path,
    raw_bundle_path: Path,
    m1_path: Path,
) -> tuple[list[str], int, int, int]:
    base_raw = {name: path.read_bytes() for name, path in paths.items()}
    activation = bytes.fromhex(
        b"".join(activation_path.read_bytes().split()).decode("ascii")
    )
    raw_bundle = load_zlib_hex(raw_bundle_path)
    m1_raw = bytes.fromhex(b"".join(m1_path.read_bytes().split()).decode("ascii"))
    mutation_doc = load_json(root / MUTATION_PATH)
    observed: list[str] = []
    for case in mutation_doc["external_cases"]:
        mutated_raw, mutated_activation, mutated_bundle = mutate_external_case(
            case["mutation"],
            root,
            base_raw,
            activation,
            raw_bundle,
        )
        try:
            replay_loaded(
                root,
                mutated_raw,
                mutated_activation,
                mutated_bundle,
                m1_raw,
            )
        except SemanticError as error:
            require(
                error.code == case["expected_code"],
                CSE2_CODES[9],
                f"{case['mutation']} returned {error.code}",
            )
            observed.append(error.code)
        else:
            raise SemanticError(
                CSE2_CODES[9],
                f"external mutation {case['mutation']} was accepted",
            )
    unique_codes = [code for code in CSE2_CODES if code in observed]
    require(unique_codes == CSE2_CODES, CSE2_CODES[9], "external mutation classes")
    field_count, row_count = verify_exhaustive_l1_mutations(root, base_raw)
    return unique_codes, len(observed), field_count, row_count


def mutation_alternate(value: Any) -> Any:
    if isinstance(value, bool):
        return not value
    if isinstance(value, int):
        return value + 1
    if isinstance(value, str):
        if re.fullmatch(r"[0-9a-f]{40}|[0-9a-f]{64}", value):
            return ("f" if value[0] != "f" else "e") + value[1:]
        if semantic_u64(value):
            return str(int(value) + 1)
        return "ATTACKER_SUBSTITUTION"
    raise ValueError(f"unsupported mutation leaf: {value!r}")


def object_leaf_paths(value: Any, prefix: tuple[Any, ...]) -> list[tuple[Any, ...]]:
    paths: list[tuple[Any, ...]] = []
    if isinstance(value, dict):
        for key, child in value.items():
            paths.extend(object_leaf_paths(child, prefix + (key,)))
    elif isinstance(value, list):
        for index, child in enumerate(value):
            paths.extend(object_leaf_paths(child, prefix + (index,)))
    else:
        paths.append(prefix)
    return paths


def replace_path(document: Any, path: tuple[Any, ...]) -> None:
    node = document
    for part in path[:-1]:
        node = node[part]
    node[path[-1]] = mutation_alternate(node[path[-1]])


def require_l1_bytes_rejected(
    root: Path,
    raw: bytes,
    c2: Any,
    documents: dict[str, Any],
    detail: str,
) -> None:
    try:
        l1 = parse_jcs_raw(raw, detail)
        validate_schema_value(
            l1,
            documents["L1"],
            documents["L1"],
            documents,
        )
        verify_l1_instance(l1, c2)
    except (SchemaValidationError, SemanticError):
        return
    raise SemanticError(CSE2_CODES[9], f"L1 mutation accepted: {detail}")


def verify_exhaustive_l1_mutations(
    root: Path,
    base_raw: dict[str, bytes],
) -> tuple[int, int]:
    documents = schema_documents(root)
    c2 = parse_jcs_raw(base_raw["C2"], "exhaustive C2")
    base_l1 = parse_jcs_raw(base_raw["L1"], "exhaustive L1")
    selected_roots: list[tuple[Any, ...]] = [
        ("raw_sink_lifecycle",),
        ("snapshot_container_lifecycle",),
        ("snapshot_receipt_lifecycle",),
        ("raw_bundle_lifecycle",),
        ("capture_report_lifecycle",),
        ("worker_fd_table",),
        ("candidate_fd_transition",),
        ("authority_reader_fd_table",),
    ]
    selected_paths: list[tuple[Any, ...]] = []
    for prefix in selected_roots:
        selected_paths.extend(object_leaf_paths(base_l1[prefix[0]], prefix))
    selected_paths.extend(
        [
            ("controller_identity", "pid_u32"),
            ("controller_identity", "starttime_ticks_u64"),
            ("controller_identity", "creator_tid_u32"),
            ("controller_identity", "executable_binding_sha256"),
            ("controller_identity", "real_uid_u32"),
            ("controller_identity", "real_gid_u32"),
            ("controller_identity", "credential_vector_sha256"),
        ]
    )
    for identity in ("capture_worker_identity", "candidate_identity"):
        selected_paths.extend(
            [
                (identity, "parent_pid_u32"),
                (identity, "parent_starttime_ticks_u64"),
                (identity, "parent_creator_tid_u32"),
                (identity, "executable_binding_sha256"),
                (identity, "real_uid_u32"),
                (identity, "real_gid_u32"),
                (identity, "credential_vector_sha256"),
                (identity, "pdeathsig"),
                (identity, "parent_race_preexec_rechecked"),
                (identity, "parent_race_postexec_rechecked"),
                (identity, "no_new_privs"),
                (identity, "dumpable_u32"),
                (identity, "task_count"),
            ]
        )
    for path in selected_paths:
        mutated = copy.deepcopy(base_l1)
        replace_path(mutated, path)
        require_l1_bytes_rejected(
            root,
            jcs(mutated),
            c2,
            documents,
            "/".join(str(part) for part in path),
        )
    matrix = base_l1["ofd_equivalence_matrix"]
    relations = (
        "SAME_OFD",
        "DISTINCT_OFD_SAME_OBJECT",
        "DIFFERENT_OBJECT",
    )
    for index, row in enumerate(matrix):
        mutated = copy.deepcopy(base_l1)
        current = mutated["ofd_equivalence_matrix"][index]["relation"]
        mutated["ofd_equivalence_matrix"][index]["relation"] = relations[
            (relations.index(current) + 1) % len(relations)
        ]
        mutated["ofd_equivalence_matrix_sha256"] = sha256(
            OFD_MATRIX_DOMAIN + jcs(mutated["ofd_equivalence_matrix"])
        )
        require_l1_bytes_rejected(
            root,
            jcs(mutated),
            c2,
            documents,
            f"ofd_equivalence_matrix/{index}",
        )
    return len(selected_paths), len(matrix)


def replay_mutation_path_case(
    name: str,
    root: Path,
    paths: dict[str, Path],
    activation_path: Path,
    raw_bundle_path: Path,
    m1_path: Path,
) -> dict[str, Any]:
    base_raw = {artifact: path.read_bytes() for artifact, path in paths.items()}
    activation = bytes.fromhex(
        b"".join(activation_path.read_bytes().split()).decode("ascii")
    )
    raw_bundle = load_zlib_hex(raw_bundle_path)
    m1_raw = bytes.fromhex(b"".join(m1_path.read_bytes().split()).decode("ascii"))
    mutated_raw, mutated_activation, mutated_bundle = mutate_external_case(
        name,
        root,
        base_raw,
        activation,
        raw_bundle,
    )
    return replay_loaded(
        root,
        mutated_raw,
        mutated_activation,
        mutated_bundle,
        m1_raw,
    )


def load_jcs_bytes(raw: bytes) -> Any:
    return json.loads(
        raw,
        object_pairs_hook=unique_object,
        parse_float=reject_float,
        parse_constant=reject_float,
    )


def verify_chain_goldens(chain: Any) -> dict[str, str]:
    actual = {
        name: sha256(jcs(chain["objects"][name]))
        for name in chain["expected_jcs_sha256"]
    }
    require(actual == chain["expected_jcs_sha256"], CSE2_CODES[9], "JCS goldens")
    return actual


def mutated_expected(expected: dict[str, Any]) -> dict[str, Any]:
    result = copy.deepcopy(expected)
    current = result["raw_bundle_sha256"]
    result["raw_bundle_sha256"] = ("0" if current[0] != "0" else "1") + current[1:]
    return result


def run_mutation(
    name: str,
    root: Path,
    chain: Any,
    layout: Any,
    bundle: bytes,
) -> None:
    if name == "launch_jcs_trailing_lf":
        launch = jcs(chain["objects"]["L1"]) + b"\n"
        require(launch == jcs(load_jcs_bytes(launch)), CSE2_CODES[0], "L1 trailing byte")
    elif name == "candidate_executable_substitution":
        objects = copy.deepcopy(chain["objects"])
        objects["L1"]["candidate_executable_sha256"] = "ff" * 32
        verify_process_identity(objects)
    elif name == "ofd_same_pair_marked_distinct":
        rows = ofd_matrix(layout)
        same = set(layout["descriptors"]["same_ofd_pair"])
        for row in rows:
            if {row["left_descriptor_id"], row["right_descriptor_id"]} == same:
                row["relation"] = "DISTINCT_OFD_SAME_OBJECT"
                break
        require(rows == ofd_matrix(layout), CSE2_CODES[2], "same OFD changed")
    elif name == "raw_bundle_final_size_minus_one":
        require(len(bundle) - 1 == 3444736, CSE2_CODES[3], "bundle final size")
    elif name == "raw_bundle_magic_flip":
        mutated = bytearray(bundle)
        mutated[0] ^= 1
        parse_bundle(root, bytes(mutated), chain, layout, layout["expected"])
    elif name == "raw_bundle_payload_flip":
        mutated = bytearray(bundle)
        mutated[3182592] ^= 1
        parse_bundle(root, bytes(mutated), chain, layout, layout["expected"])
    elif name == "snapshot_attempt_substitution":
        mutated = copy.deepcopy(chain)
        mutated["objects"]["S2"]["attempt_binding_sha256"] = "ff" * 32
        verify_equality(mutated)
    elif name == "mapping_runtime_overlap":
        rows = copy.deepcopy(layout["mapping_rows"])
        rows[1][3] = rows[0][3]
        verify_mapping_rows(rows)
    elif name == "raw_root_descendant_cycle":
        edges = copy.deepcopy(chain["dependency_edges"])
        edges.append(["Y1", "B1"])
        verify_graph(edges, exact=False)
    elif name == "bundle_golden_digest_flip":
        parse_bundle(root, bundle, chain, layout, mutated_expected(layout["expected"]))
    else:
        raise ValueError(f"unregistered mutation: {name}")


def verify_mutations(root: Path, chain: Any, layout: Any, bundle: bytes) -> list[str]:
    mutation_doc = load_json(root / MUTATION_PATH)
    observed: list[str] = []
    for case in mutation_doc["cases"]:
        try:
            run_mutation(case["mutation"], root, chain, layout, bundle)
        except SemanticError as error:
            require(
                error.code == case["expected_code"],
                CSE2_CODES[9],
                f"{case['mutation']} returned {error.code}",
            )
            observed.append(error.code)
        else:
            raise SemanticError(
                CSE2_CODES[9],
                f"mutation {case['mutation']} was accepted",
            )
    require(observed == CSE2_CODES, CSE2_CODES[9], "mutation-code order drift")
    return observed


def source_digests(root: Path) -> dict[str, str]:
    paths = list(SCHEMA_PATHS.values()) + list(SUCCESSOR_SCHEMA_PATHS.values()) + [
        str(LAYOUT_PATH),
        str(CHAIN_PATH),
        str(U64_PATH),
        str(MUTATION_PATH),
        str(ACTIVATION_PATH),
        str(MANIFEST_PATH),
        str(RAW_BUNDLE_ZLIB_HEX_PATH),
        str(M1_HEX_PATH),
        SUCCESSOR_DECISION_PATH,
        SUCCESSOR_VERIFIER_PATH,
        SUCCESSOR_TEST_PATH,
        *SUCCESSOR_ARCHITECTURE_PATHS,
    ]
    paths.extend(str(path) for path in EXTERNAL_PATHS.values())
    return {path: sha256((root / path).read_bytes()) for path in sorted(paths)}


def verify_golden_manifest(root: Path) -> None:
    manifest = load_json(root / MANIFEST_PATH)
    for name, expected in manifest["files"].items():
        actual = sha256((root / CORPUS_DIR / name).read_bytes())
        require(actual == expected, CSE2_CODES[9], f"golden manifest drift: {name}")


def format_hex_fixture(raw: bytes) -> bytes:
    encoded = raw.hex()
    rows = [encoded[offset : offset + 96] for offset in range(0, len(encoded), 96)]
    return ("\n".join(rows) + "\n").encode("ascii")


def pretty_json_bytes(value: Any) -> bytes:
    rendered = json.dumps(value, ensure_ascii=False, indent=2)
    rows: list[str] = []
    for row in rendered.splitlines():
        if len(row) <= 100:
            rows.append(row)
            continue
        key, separator, encoded_value = row.partition(": ")
        if not separator or not key.lstrip().startswith('"'):
            raise ValueError(f"JSON fixture line cannot be wrapped safely: {row}")
        indent = row[: len(row) - len(row.lstrip())]
        rows.extend((key + ":", indent + "  " + encoded_value))
    too_long = [(index + 1, row) for index, row in enumerate(rows) if len(row) > 100]
    if too_long:
        line, row = too_long[0]
        raise ValueError(f"JSON fixture line {line} is {len(row)} bytes")
    return ("\n".join(rows) + "\n").encode("utf-8")


def authority_snapshot(root: Path) -> dict[str, str]:
    return {
        path: sha256((root / path).read_bytes())
        for path in GENERATION_AUTHORITY_PATHS
    }


def propagate_identity_edges(
    objects: dict[str, Any],
    rules: list[dict[str, str]],
    producer: str,
) -> None:
    for rule in rules:
        if rule["producer_object"] != producer or rule["transform"] != "IDENTITY":
            continue
        consumer = rule["consumer_object"]
        if consumer in objects:
            objects[consumer][rule["consumer_field"]] = objects[producer][
                rule["producer_field"]
            ]


def propagate_jcs_digest_edges(
    objects: dict[str, Any],
    rules: list[dict[str, str]],
    producer: str,
) -> bytes:
    raw = jcs(objects[producer])
    digest = sha256(raw)
    for rule in rules:
        if (
            rule["producer_object"] == producer
            and rule["producer_field"] == "$JCS"
            and rule["transform"] == "RAW_JCS_SHA256"
        ):
            objects[rule["consumer_object"]][rule["consumer_field"]] = digest
    return raw


def regenerate_activation(
    template: bytes,
    objects: dict[str, Any],
    l1_raw: bytes,
) -> bytes:
    require(len(template) == 384, CSE2_CODES[0], "activation template length")
    c2 = objects["C2"]
    l1 = objects["L1"]
    s2 = objects["S2"]
    candidate = l1["candidate_identity"]
    controller = l1["controller_identity"]
    worker = l1["capture_worker_identity"]
    raw = bytearray(template)
    struct.pack_into("<II", raw, 0, 2, 384)
    raw[8:40] = bytes.fromhex(c2["attempt_binding_sha256"])
    raw[40:72] = bytes.fromhex(c2["execution_generation_id"])
    struct.pack_into(
        "<IIQ",
        raw,
        72,
        candidate["pid_u32"],
        controller["pid_u32"],
        int(candidate["starttime_ticks_u64"]),
    )
    struct.pack_into(
        "<QII",
        raw,
        216,
        int(s2["capture_deadline_ns_u64"]),
        controller["real_uid_u32"],
        worker["real_uid_u32"],
    )
    raw[232:264] = hashlib.sha256(l1_raw).digest()
    for offset, lifecycle in (
        (264, "raw_sink_lifecycle"),
        (296, "snapshot_container_lifecycle"),
        (328, "snapshot_receipt_lifecycle"),
    ):
        raw[offset : offset + 32] = bytes.fromhex(
            l1[lifecycle]["object_binding_sha256"]
        )
    raw[360:384] = bytes(24)
    return bytes(raw)


def generation_schema_pins(root: Path) -> dict[str, str]:
    return {
        "launch_receipt_schema_sha256": sha256(
            (root / SCHEMA_PATHS["L1"]).read_bytes()
        ),
        "snapshot_receipt_schema_sha256": sha256(
            (root / SCHEMA_PATHS["S2"]).read_bytes()
        ),
        "capture_receipt_schema_sha256": sha256(
            (root / SCHEMA_PATHS["X2"]).read_bytes()
        ),
        "raw_evidence_receipt_schema_sha256": sha256(
            (root / SCHEMA_PATHS["Y1"]).read_bytes()
        ),
        "domain_verdict_schema_sha256": sha256(
            (root / SCHEMA_PATHS["V2"]).read_bytes()
        ),
        "execution_receipt_union_sha256": sha256(
            (root / EXECUTION_RECEIPT_SCHEMA_PATH).read_bytes()
        ),
    }


def generated_corpus_bytes(root: Path) -> tuple[dict[str, bytes], dict[str, Any]]:
    documents = schema_documents(root)
    objects = {
        name: parse_jcs_raw((root / path).read_bytes(), f"generation {name}")
        for name, path in EXTERNAL_PATHS.items()
    }
    layout = load_json(root / LAYOUT_PATH)
    m1_raw = bytes.fromhex(
        b"".join((root / M1_HEX_PATH).read_bytes().split()).decode("ascii")
    )
    require(len(m1_raw) == 160, CSE2_CODES[4], "generation M1 length")
    activation_template = bytes.fromhex(
        b"".join((root / ACTIVATION_PATH).read_bytes().split()).decode("ascii")
    )

    rules = canonical_equality_rules(documents)
    objects["C2"]["equality_rules"] = rules
    objects["C2"]["equality_rule_table_sha256"] = sha256(jcs(rules))
    objects["C2"].update(generation_schema_pins(root))
    propagate_identity_edges(objects, rules, "C2")
    c2_raw = propagate_jcs_digest_edges(objects, rules, "C2")

    l1_raw = propagate_jcs_digest_edges(objects, rules, "L1")
    activation = regenerate_activation(activation_template, objects, l1_raw)
    objects["S2"]["capture_worker_start_sha256"] = sha256(activation)
    l1_raw = propagate_jcs_digest_edges(objects, rules, "L1")
    s2_raw = propagate_jcs_digest_edges(objects, rules, "S2")
    e1_raw = propagate_jcs_digest_edges(objects, rules, "E1")

    chain_view = {"objects": objects}
    _, first_metadata = build_bundle(root, chain_view, layout, m1_raw)
    objects["X2"]["snapshot_container_sha256"] = first_metadata[
        "snapshot_container_sha256"
    ]
    x2_raw = propagate_jcs_digest_edges(objects, rules, "X2")
    bundle, metadata = build_bundle(root, chain_view, layout, m1_raw)

    runtime_digest = sha256(m1_raw)
    for name in ("Y1", "V2"):
        objects[name]["raw_bundle_sha256"] = metadata["raw_bundle_sha256"]
        objects[name]["raw_bundle_bytes_u64"] = str(len(bundle))
        objects[name]["raw_logical_bytes_u64"] = str(
            metadata["raw_logical_bytes"]
        )
        objects[name]["raw_object_count"] = 13
        objects[name]["raw_evidence_root_sha256"] = metadata[
            "raw_evidence_root_sha256"
        ]
        objects[name]["raw_runtime_receipt_sha256"] = runtime_digest
    objects["Y1"]["raw_bundle_final_state_sha256"] = sealed_state_digest(
        objects["L1"]["raw_bundle_lifecycle"]
    )
    objects["Y1"]["capture_report_final_state_sha256"] = sealed_state_digest(
        objects["L1"]["capture_report_lifecycle"]
    )
    y1_raw = propagate_jcs_digest_edges(objects, rules, "Y1")
    v2_raw = jcs(objects["V2"])

    raw_objects = {
        "C2": c2_raw,
        "L1": l1_raw,
        "S2": s2_raw,
        "E1": e1_raw,
        "X2": x2_raw,
        "Y1": y1_raw,
        "V2": v2_raw,
    }
    replay = replay_loaded(root, raw_objects, activation, bundle, m1_raw)

    layout["activation"]["expected_sha256"] = sha256(activation)
    layout["expected"].update(
        {
            "snapshot_container_sha256": metadata["snapshot_container_sha256"],
            "raw_bundle_sha256": metadata["raw_bundle_sha256"],
            "raw_evidence_root_sha256": metadata["raw_evidence_root_sha256"],
            "raw_logical_bytes": metadata["raw_logical_bytes"],
        }
    )
    m1_object = {
        "attempt_binding_sha256": objects["C2"]["attempt_binding_sha256"],
        "raw_runtime_receipt_sha256": runtime_digest,
    }
    b1_object = {
        "attempt_binding_sha256": objects["C2"]["attempt_binding_sha256"],
        "execution_generation_id": objects["C2"]["execution_generation_id"],
        "head_commit": objects["C2"]["head_commit"],
        "source_tree_sha256": objects["C2"]["source_tree_sha256"],
        "dirty": objects["C2"]["dirty"],
        "raw_bundle_bytes_u64": str(len(bundle)),
        "raw_bundle_sha256": metadata["raw_bundle_sha256"],
        "raw_evidence_root_sha256": metadata["raw_evidence_root_sha256"],
        "raw_logical_bytes_u64": str(metadata["raw_logical_bytes"]),
        "raw_object_count": 13,
    }
    chain_objects: dict[str, Any] = {}
    for name in ("C2", "L1"):
        chain_objects[name] = objects[name]
    chain_objects["M1"] = m1_object
    for name in ("S2", "E1", "X2"):
        chain_objects[name] = objects[name]
    chain_objects["B1"] = b1_object
    for name in ("Y1", "V2"):
        chain_objects[name] = objects[name]
    chain = {
        "schema": "tetra.test.control-seal-successor-chain.v3",
        "authority_source_sha256": authority_snapshot(root),
        "objects": chain_objects,
        "dependency_edges": [
            ["C2", "L1"],
            ["L1", "M1"],
            ["M1", "S2"],
            ["S2", "E1"],
            ["E1", "X2"],
            ["X2", "B1"],
            ["B1", "Y1"],
            ["Y1", "V2"],
        ],
        "equality_rules": rules,
        "expected_jcs_sha256": {
            name: sha256(raw_objects[name])
            for name in ("C2", "L1", "S2", "E1", "X2", "Y1", "V2")
        },
    }
    outputs = {
        "c2-v2.golden.jcs": raw_objects["C2"],
        "capture-worker-start-v2.hex": format_hex_fixture(activation),
        "control-seal-layout-v1.json": pretty_json_bytes(layout),
        "e1-v1.golden.jcs": raw_objects["E1"],
        "l1-v1.golden.jcs": raw_objects["L1"],
        "m1-v1.hex": format_hex_fixture(m1_raw),
        "mutations-v2.json": (root / MUTATION_PATH).read_bytes(),
        "raw-bundle-v1.zlib.hex": format_hex_fixture(zlib.compress(bundle, 9)),
        "s2-v2.golden.jcs": raw_objects["S2"],
        "semantic-chain-v2.golden.json": pretty_json_bytes(chain),
        "u64-boundaries-v1.json": (root / U64_PATH).read_bytes(),
        "v2.golden.jcs": raw_objects["V2"],
        "x2-v2.golden.jcs": raw_objects["X2"],
        "y1-v1.golden.jcs": raw_objects["Y1"],
    }
    manifest = {
        "schema": "tetra.test.control-seal-successor-golden-manifest.v3",
        "files": {
            name: sha256(payload) for name, payload in sorted(outputs.items())
        },
    }
    outputs["golden-manifest-v1.json"] = pretty_json_bytes(manifest)
    replay["semantic_chain_sha256"] = sha256(
        outputs["semantic-chain-v2.golden.json"]
    )
    replay["golden_manifest_sha256"] = sha256(
        outputs["golden-manifest-v1.json"]
    )
    replay["m1_type_contract_sha256"] = authority_snapshot(root)[
        "docs/architecture/execution_kernel_memrt_binding_v1.md"
    ]
    return outputs, replay


def verify_generated_corpus(root: Path) -> dict[str, Any]:
    outputs, report = generated_corpus_bytes(root)
    for name, expected in outputs.items():
        actual = (root / CORPUS_DIR / name).read_bytes()
        require(
            actual == expected,
            CSE2_CODES[9],
            f"deterministic corpus generation drift: {name}",
        )
    return report


def install_generated_corpus(root: Path) -> dict[str, Any]:
    authority_before = authority_snapshot(root)
    outputs, report = generated_corpus_bytes(root)
    require(
        authority_snapshot(root) == authority_before,
        CSE2_CODES[9],
        "generation authority moved while corpus bytes were derived",
    )
    corpus = root / CORPUS_DIR
    corpus.mkdir(parents=True, exist_ok=True)
    with tempfile.TemporaryDirectory(
        prefix=".control-seal-generation-",
        dir=corpus.parent,
    ) as stage_name:
        stage = Path(stage_name)
        for name, payload in outputs.items():
            path = stage / name
            path.write_bytes(payload)
            with path.open("rb") as handle:
                os.fsync(handle.fileno())
        for name in sorted(set(outputs) - {MANIFEST_PATH.name}):
            os.replace(stage / name, corpus / name)
        require(
            authority_snapshot(root) == authority_before,
            CSE2_CODES[9],
            "generation authority moved before manifest publication",
        )
        os.replace(stage / MANIFEST_PATH.name, corpus / MANIFEST_PATH.name)
        directory_fd = os.open(corpus, os.O_RDONLY | os.O_DIRECTORY)
        try:
            os.fsync(directory_fd)
        finally:
            os.close(directory_fd)
    require(
        authority_snapshot(root) == authority_before,
        CSE2_CODES[9],
        "generation authority moved after manifest publication",
    )
    verify_golden_manifest(root)
    verify_generated_corpus(root)
    return report


def derive(root: Path, chain: Any, layout: Any) -> dict[str, Any]:
    bundle, metadata = build_bundle(root, chain, layout)
    matrix = ofd_matrix(layout)
    return {
        "expected_jcs_sha256": {
            name: sha256(jcs(chain["objects"][name]))
            for name in chain["expected_jcs_sha256"]
        },
        "expected_matrix_sha256": sha256(OFD_MATRIX_DOMAIN + jcs(matrix)),
        "bundle_contract_sha256": metadata["bundle_contract_sha256"],
        "snapshot_container_sha256": metadata["snapshot_container_sha256"],
        "raw_bundle_sha256": metadata["raw_bundle_sha256"],
        "raw_evidence_root_sha256": metadata["raw_evidence_root_sha256"],
        "raw_logical_bytes": metadata["raw_logical_bytes"],
        "bundle_bytes": len(bundle),
    }


def verify(root: Path, self_test: bool) -> dict[str, Any]:
    verify_golden_manifest(root)
    successor_report = verify_successor_schemas(root, self_test)
    paths = {name: root / path for name, path in EXTERNAL_PATHS.items()}
    historical_report = historical_replay_paths(
        root,
        paths,
        root / ACTIVATION_PATH,
        root / RAW_BUNDLE_ZLIB_HEX_PATH,
        root / M1_HEX_PATH,
    )
    require(
        historical_report["raw_bundle_sha256"]
        == "d521ba6b23272961c988d4ef3fb4270fef97311034556352e6b86a9a964e3932",
        CSE2_CODES[9],
        "historical bundle digest drift",
    )
    require(
        historical_report["raw_evidence_root_sha256"]
        == "246d50ae4bc115a068c5df1de8b01615069fb39fbeba77061c62fafb15d48fb7",
        CSE2_CODES[9],
        "historical raw-root drift",
    )
    mutation_doc = load_json(root / MUTATION_PATH)
    mutation_codes = list(
        dict.fromkeys(case["expected_code"] for case in mutation_doc["external_cases"])
    )
    if mutation_codes != CSE2_CODES:
        raise SemanticError(CSE2_CODES[9], "historical mutation-code drift")
    report = {
        "status": "PASS",
        "authority_mode": "SCHEMA_CONTRACT_ONLY",
        "promotion_eligible": False,
        "historical_corpus_verified": True,
        "historical_corpus_authority": "HISTORICAL_NONPROMOTABLE",
        "semantic_u64_fields": len(semantic_u64_paths()),
        "activation_bytes": historical_report["activation_bytes"],
        "activation_mutation_count": 4 if self_test else 0,
        "raw_bundle_bytes": historical_report["raw_bundle_bytes"],
        "bundle_contract_mutation_count": 5 if self_test else 0,
        "ofd_pair_rows": 66,
        "ofd_row_mutation_count": 66 if self_test else 0,
        "l1_field_mutation_count": 296 if self_test else 0,
        "declared_transaction_output_count": 16,
        "equality_rule_count": 84,
        "raw_logical_bytes": historical_report["raw_logical_bytes"],
        "raw_bundle_sha256": historical_report["raw_bundle_sha256"],
        "raw_evidence_root_sha256": historical_report[
            "raw_evidence_root_sha256"
        ],
        "external_mutation_count": (
            len(mutation_doc["external_cases"]) if self_test else 0
        ),
        "mutation_codes": mutation_codes if self_test else [],
        "source_digests": source_digests(root),
    }
    report.update(successor_report)
    return report


def parse_args() -> argparse.Namespace:
    parser = argparse.ArgumentParser()
    parser.add_argument("--root", type=Path, default=Path.cwd())
    parser.add_argument("--self-test", action="store_true")
    parser.add_argument("--json", action="store_true")
    parser.add_argument("--derive", action="store_true")
    parser.add_argument("--regenerate-corpus", action="store_true")
    parser.add_argument("--replay", action="store_true")
    parser.add_argument("--historical-replay", action="store_true")
    for name in ("c2", "l1", "s2", "e1", "x2", "y1", "v2"):
        parser.add_argument(f"--{name}", type=Path)
    parser.add_argument("--activation-hex", type=Path)
    parser.add_argument("--raw-bundle-zlib-hex", type=Path)
    parser.add_argument("--m1-hex", type=Path)
    parser.add_argument("--mutation")
    return parser.parse_args()


def rooted_input(root: Path, path: Path) -> Path:
    return path if path.is_absolute() else root / path


def main() -> int:
    args = parse_args()
    root = args.root.resolve()
    try:
        if args.regenerate_corpus:
            report = install_generated_corpus(root)
        elif args.derive:
            layout = load_json(root / LAYOUT_PATH)
            chain = load_json(root / CHAIN_PATH)
            report = derive(root, chain, layout)
        elif args.replay or args.historical_replay:
            option_names = ("c2", "l1", "s2", "e1", "x2", "y1", "v2")
            missing = [name for name in option_names if getattr(args, name) is None]
            if args.activation_hex is None:
                missing.append("activation-hex")
            if args.raw_bundle_zlib_hex is None:
                missing.append("raw-bundle-zlib-hex")
            if args.m1_hex is None:
                missing.append("m1-hex")
            if missing:
                mode = "--historical-replay" if args.historical_replay else "--replay"
                raise ValueError(f"{mode} missing inputs: {', '.join(missing)}")
            paths = {
                name.upper(): rooted_input(root, getattr(args, name))
                for name in option_names
            }
            activation_path = rooted_input(root, args.activation_hex)
            raw_bundle_path = rooted_input(root, args.raw_bundle_zlib_hex)
            m1_path = rooted_input(root, args.m1_hex)
            if args.historical_replay and args.mutation:
                raise ValueError(
                    "historical replay is immutable and does not accept mutations"
                )
            if args.mutation:
                report = replay_mutation_path_case(
                    args.mutation,
                    root,
                    paths,
                    activation_path,
                    raw_bundle_path,
                    m1_path,
                )
            elif args.historical_replay:
                report = historical_replay_paths(
                    root,
                    paths,
                    activation_path,
                    raw_bundle_path,
                    m1_path,
                )
            else:
                report = replay_paths(
                    root,
                    paths,
                    activation_path,
                    raw_bundle_path,
                    m1_path,
                )
            if args.self_test:
                codes, mutation_count, field_count, row_count = (
                    verify_external_mutations(
                    root,
                    paths,
                    activation_path,
                    raw_bundle_path,
                    m1_path,
                    )
                )
                report["mutation_codes"] = codes
                report["external_mutation_count"] = mutation_count
                report["l1_field_mutation_count"] = field_count
                report["ofd_row_mutation_count"] = row_count
        else:
            report = verify(root, args.self_test)
    except (OSError, ValueError, KeyError, SemanticError) as error:
        print(str(error), file=sys.stderr)
        return 1
    if args.json or args.derive:
        print(json.dumps(report, sort_keys=True, separators=(",", ":")))
    else:
        print("control-seal successor semantic verification: PASS")
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
