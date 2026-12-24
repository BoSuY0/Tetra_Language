#!/usr/bin/env python3
"""Independent generator for the seven Memory contract projections.

This is the second of two independent generators required by the Memory
contract projection design. It parses the two architecture documents on its
own, verifies every in-scope authority leaf, checks the full-provider
composition, and derives the exact RFC 8785 (JCS) bytes plus one LF for each
of the seven closed artifacts. It never invokes another generator and never
reads generated product JSON to derive an artifact.

The script writes only into a new, explicitly named staging directory. It
never writes the declared product paths, authority records, evidence
envelopes or release metadata.
"""

from __future__ import annotations

import argparse
import hashlib
import os
import re as _re
import sys
from pathlib import Path

PROJECTION_SCHEMA = "tetra.memory.contract-projection.v1"
PROJECTION_TARGET = "linux-x64"
MEMORY_LANGUAGE_PATH = "docs/architecture/memory_language_api_v1.md"
EXECUTION_KERNEL_PATH = "docs/architecture/execution_kernel_memrt_binding_v1.md"
AUTHORITY_MARKER = "<!-- TETRA-AUTHORITY-DIGEST-V1"

MAX_DOCUMENT_BYTES = 512 * 1024
MAX_AUTHORITY_BLOCKS = 64
MAX_ARTIFACT_BYTES = 1 << 20
MAX_SOURCE_LINES = 8192
MAX_SOURCE_LINE_CHARS = 16384
MAX_ARTIFACT_FILES = 8

FULL_PROVIDER_SYMBOLS = (
    "__tetra_memory_reserve_v1",
    "__tetra_memory_commit_v1",
    "__tetra_memory_decommit_v1",
    "__tetra_memory_release_v1",
    "__tetra_memory_trim_v1",
    "__tetra_memory_footprint_v1",
    "__tetra_memory_init_v2",
    "__tetra_memory_shutdown_v2",
    "__tetra_memory_worker_attach_v2",
    "__tetra_memory_worker_detach_v2",
    "__tetra_memory_allocate_v2",
    "__tetra_memory_drop_begin_v2",
    "__tetra_memory_drop_finish_v2",
    "__tetra_memory_domain_open_v2",
    "__tetra_memory_domain_move_v2",
    "__tetra_memory_domain_close_v2",
    "__tetra_memory_trim_v2",
    "__tetra_memory_telemetry_snapshot_v2",
)

# In-scope authority leaves, in their required document order.
MEMORY_LEAF_SPECS = (
    (
        "tetra.memory.language.source-api.v1",
        "fdb9b839b6449de15b53353833d98da54138217a7230a8e3b89e5b7002c6321d",
    ),
    (
        "tetra.memory.language.physical-abi.v1",
        "976647e0018aa05b3277340805e0229ac367b24784b667ab14fa258fe68d5fd7",
    ),
    (
        "tetra.call-abi.linux-x64.v3",
        "150a19de7317180a266b3f0c41871b489e024172763e4c6474a3d9e7b1f71ee2",
    ),
)

EXECUTION_LEAF_SPECS = (
    (
        "tetra.memrt.status-abi.v2",
        "e4cc860934fc05cd465cf7a36f73fb2e423359f45eb302ef2f988cd3a9fbb290",
    ),
    (
        "tetra.memrt.lifecycle-binding.v1",
        "9b00e7d1c0820c371eb136864a841786e29e2f09fb68eeef72d01090fcaefd18",
    ),
    (
        "tetra.runtime.memory.v4",
        "a395d27df563709ddf8716c14f630b89cdb9b9a044139e4c7e40ac8bfc867a53",
    ),
    (
        "tetra.memory-report.v2",
        "f93f47c597851851fdfccb7249e1284133a8c1d3e4046981adb6073c12626171",
    ),
    (
        "tetra.memrt.ordered-provider-symbol-registry.v1",
        "27355aaf7addf7df46d4d55c05dda6efad6ab0c6d409910140de0e15108547e2",
    ),
    (
        "tetra.memrt.full-provider-contract.v3",
        "1745fbbf1bc58535a23b411ebbedc85e6e0a9ffe39ce7b80ce9108acea5fa948",
    ),
    (
        "tetra.memory.domain-binding.v1",
        "8aa2eb2a6adb0c5c13bf456b0d14f73c5660bff7aeb09f8809ef0ae6da23584f",
    ),
    (
        "tetra.memrt.worker-tls-control.v1",
        "fa2e08774597ffc1d2b3af7697b2a6158d3c1a5314ed96f35edce2bb60ad4b48",
    ),
    (
        "tetra.memrt.remote-route-layout.v1",
        "f8007ed848859d809e00cb31128388aace7dafed22b1e3edababe1448eff8fcc",
    ),
    (
        "tetra.memrt.typed-owner-directory-layout.v2",
        "894f2c4674965d3f28e485dd9bbb7071b49e9f1e5754c33d94ca1fc1eea02b70",
    ),
    (
        "tetra.memory.domain-owner-layout.v1",
        "bb4d8db5b0e4bb1293c857178eb0a29e72fbea5fbbbfb5291113f247b153946d",
    ),
    (
        "tetra.memrt.allocator-authority-layout.v1",
        "a87d35b021f24087ce6513ba667a78df2cb96d89a3baf48bd2a443713df358b9",
    ),
    (
        "tetra.memrt.process-root-layout.v2",
        "6b4c7e075ec09d5a1e66be086587ae7562c14684b9aa6f8a94636b95f87f3189",
    ),
    (
        "tetra.memrt.kernel-extension.symbol-contract.v1",
        "9125bb1af816ae793f5c087d89d911372167171e597c0c7ec56b249b81cde0cd",
    ),
    (
        "tetra.memrt.typed-owner-bind.symbol-contract.v1",
        "47e30abea7dbe4a74a7d959cef9c1af1fbfdc2faaf57c99000ec24665b974891",
    ),
    (
        "tetra.memrt.kernel-extension.provider-contract.v1",
        "647bb1e86eb40a8d16b0f887283adb415adc2ab08874fb303161b8bb5639f599",
    ),
    (
        "tetra.memrt.kernel-extension.physical-abi.v1",
        "0113135c911dc3c4f9e6d5ee781b8480bea1896a23c580c68714c06354f51fa5",
    ),
    (
        "tetra.memrt.typed-owner-bind.physical-abi.v1",
        "3630160b68bdc8f971601edaad85d18d829aee40b14309d1391945e70168d094",
    ),
)

# Security projections in the execution document that stay outside the Memory
# inventory. Their authority records are checked structurally and by entry id.
IGNORED_EXECUTION_LEAF_SPECS = (
    (
        "tetra.security.memrt-binding.v1",
        "945d56811a2ae752e121d7ce91fea480fa23e0e3c0f8dfe96a348dadb07c9a63",
    ),
    (
        "tetra.security.kernel-memrt-combined.v1",
        "41fe5c7d3758e8d305583c05d63dcf01cae998decf28ebbd96ee262ebc4a4ecf",
    ),
    (
        "tetra.security.control-seal-evidence.v1",
        "9ab435a554bf04aa3bd6f0b160e28c9facc54fa360f13345e4b71d72990cfbd0",
    ),
)

TASK_DOMAIN_PREFIX = "urn:tetra:task-domain-json:v1:V1-023A:"

# Frozen five-way tuples: filename, contract schema, task-domain digest,
# authority entry id, expected leaf payload digest. Output order is fixed.
ARTIFACT_SPECS = (
    (
        "memory-runtime-v2-full-provider.v1.json",
        "tetra.memrt.full-provider-contract.v3",
        "520702f00eb361b0aa1f4505836c7e6c7c4708e62f5f900f6132800754d70cea",
        "1745fbbf1bc58535a23b411ebbedc85e6e0a9ffe39ce7b80ce9108acea5fa948",
        "7388830e6fa9f9604bf27fcd935db87bb25f2e93cbc1f536717709b7d8a05c61",
    ),
    (
        "memrt-allocator-authority-layout.v1.json",
        "tetra.memrt.allocator-authority-layout.v1",
        "7cd08e5e06549b135873572e6931a0dcee2b0b8217d7f90f4be099002a329a0e",
        "a87d35b021f24087ce6513ba667a78df2cb96d89a3baf48bd2a443713df358b9",
        "c0f3f64bee3187b08918adfec21ffc12f3c069e8dbfcb96850a06fff6f53b273",
    ),
    (
        "memory-domain-binding-layout.v1.json",
        "tetra.memory.domain-binding.v1",
        "59f6ebe19dac57e9fff060514069cbee45b58e25b8cc608a78fbcfd779e77669",
        "8aa2eb2a6adb0c5c13bf456b0d14f73c5660bff7aeb09f8809ef0ae6da23584f",
        "6d939bb4dc0bd3e41fd4c0c9b8c28c21fa6d564f93f9c0f427c7d78750a9d3df",
    ),
    (
        "memory-domain-owner-layout.v1.json",
        "tetra.memory.domain-owner-layout.v1",
        "27396249c17a01a0af3d41f2d283936990f38147096c80c465479a4b987ddcd2",
        "bb4d8db5b0e4bb1293c857178eb0a29e72fbea5fbbbfb5291113f247b153946d",
        "c5551d50ec52a00dc65061a69325e450d9b17918bd66bd817996b3818919396d",
    ),
    (
        "memrt-typed-owner-directory-layout.v2.json",
        "tetra.memrt.typed-owner-directory-layout.v2",
        "38a8e5146409f4578ae6169db0eb1b3952a6d4e3dc9b0d350e49b1844454cb35",
        "894f2c4674965d3f28e485dd9bbb7071b49e9f1e5754c33d94ca1fc1eea02b70",
        "91baf082ea2cf652bf8bb26c8254469ea360f6afdddbe0498a1bfec2f1ff6ab0",
    ),
    (
        "memrt-process-root-layout.v2.json",
        "tetra.memrt.process-root-layout.v2",
        "fe95a3be2a5e8a9565e343e0cdd2f49f1043b4a37c35baeae144dddb46e9f69b",
        "6b4c7e075ec09d5a1e66be086587ae7562c14684b9aa6f8a94636b95f87f3189",
        "c0af2b45eb58f91707dfda21e31ccaa0f128fad658b0a2e3e3b585d0dfb6aa33",
    ),
    (
        "memrt-lifecycle-binding.v1.json",
        "tetra.memrt.lifecycle-binding.v1",
        "6106def6bae82ac234fb8f1f7b577c570a485d4134b1c11ab69b9489d3e022d6",
        "9b00e7d1c0820c371eb136864a841786e29e2f09fb68eeef72d01090fcaefd18",
        "8732b91f5bdbbeb2bb5ed82ae86d5355139fc76729b5d0713bcd7dde0b834b4a",
    ),
)

ARTIFACT_LOCATOR_DIR = "docs/contracts/memory/"


class ContractError(Exception):
    """A document, leaf or artifact violates the frozen contract."""


# --- bounded input -----------------------------------------------------------


def read_bounded_document(path: Path) -> bytes:
    info = os.lstat(path)
    if not os.path.isfile(path) or os.path.islink(path):
        raise ContractError(f"{path}: non-regular file is not allowed")
    if info.st_size > MAX_DOCUMENT_BYTES:
        raise ContractError(f"{path}: document exceeds {MAX_DOCUMENT_BYTES}-byte bound")
    with open(path, "rb") as handle:
        raw = handle.read(MAX_DOCUMENT_BYTES + 1)
    if len(raw) > MAX_DOCUMENT_BYTES:
        raise ContractError(f"{path}: document exceeds {MAX_DOCUMENT_BYTES}-byte bound")
    return raw


def sha256_hex(raw: bytes) -> str:
    return hashlib.sha256(raw).hexdigest()


def is_digest(value: str) -> bool:
    if len(value) != 64:
        return False
    return all(char in "0123456789abcdef" for char in value)


def require_digest(value: str, label: str) -> None:
    if not is_digest(value):
        raise ContractError(f"{label} must be lowercase 64-hex")


# --- document parsing --------------------------------------------------------


class Leaf:
    __slots__ = ("document", "identity", "entry_id", "payload_sha256", "body", "line")

    def __init__(self, document, identity, entry_id, payload_sha256, body, line):
        self.document = document
        self.identity = identity
        self.entry_id = entry_id
        self.payload_sha256 = payload_sha256
        self.body = body
        self.line = line


def split_lines(raw: bytes) -> list[tuple[int, int, bytes]]:
    """Return (start, end_exclusive_including_lf, content) per line."""
    if not raw.endswith(b"\n"):
        raise ContractError("final LF is required")
    lines = []
    start = 0
    while start < len(raw):
        rel = raw.find(b"\n", start)
        if rel < 0:
            raise ContractError("unterminated line")
        lines.append((start, rel + 1, raw[start:rel]))
        start = rel + 1
    return lines


def collect_text_fences(lines) -> dict[int, int]:
    """Map the index of each closing fence to its opening ```text index."""
    fences: dict[int, int] = {}
    open_index = -1
    for index, (_, _, content) in enumerate(lines):
        if content == b"```text":
            if open_index >= 0:
                raise ContractError(f"nested text fence at line {index + 1}")
            open_index = index
        elif content == b"```" and open_index >= 0:
            fences[index] = open_index
            open_index = -1
    if open_index >= 0:
        raise ContractError(f"unterminated text fence at line {open_index + 1}")
    return fences


def identity_for_body(body: bytes) -> str:
    if not body or not body.endswith(b"\n"):
        raise ContractError("fenced preimage must end with LF")
    line_end = body.find(b"\n")
    if line_end <= 0:
        raise ContractError("fenced preimage has no identity line")
    first = body[:line_end].decode("utf-8")
    if first.startswith("schema="):
        identity = first[len("schema="):]
        if identity == "" or any(char in identity for char in "\t\r\n "):
            raise ContractError(f"invalid schema identity {identity!r}")
        return identity
    if first == "" or any(char in first for char in "\t\r\n"):
        raise ContractError(f"invalid preimage identity {first!r}")
    return first


def parse_authority_record(label, raw, lines, fences, marker) -> Leaf:
    if marker + 3 >= len(lines) or not lines[marker + 1][2].startswith(b"entry_id="):
        raise ContractError(f"{label}:{marker + 1}: malformed authority header")
    entry_id = lines[marker + 1][2][len(b"entry_id="):].decode("utf-8")
    require_digest(entry_id, f"{label}:{marker + 2}: entry_id")
    payload_line = lines[marker + 2][2]
    if not payload_line.startswith(b"payload_sha256="):
        raise ContractError(f"{label}:{marker + 3}: malformed payload digest line")
    payload_sha256 = payload_line[len(b"payload_sha256="):].decode("utf-8")
    require_digest(payload_sha256, f"{label}:{marker + 3}: payload_sha256")
    if lines[marker + 3][2] != b"-->":
        raise ContractError(f"{label}:{marker + 4}: malformed authority terminator")
    close_index = marker - 1
    if close_index >= 0:
        content = lines[close_index][2]
        if content.startswith(b"<!-- END ") and content.endswith(b" -->"):
            close_index -= 1
    if close_index not in fences:
        raise ContractError(
            f"{label}:{marker + 1}: authority digest is not adjacent to a text fence"
        )
    open_index = fences[close_index]
    body = raw[lines[open_index][1]:lines[close_index][0]]
    identity = identity_for_body(body)
    if sha256_hex(body) != payload_sha256:
        raise ContractError(f"{label}:{marker + 1}: stale payload_sha256 for {identity!r}")
    return Leaf(label, identity, entry_id, payload_sha256, body, marker + 1)


def verify_document(label: str, raw: bytes, specs, ignored) -> list[Leaf]:
    if not raw:
        raise ContractError(f"{label}: empty document")
    if len(raw) > MAX_DOCUMENT_BYTES:
        raise ContractError(f"{label}: document exceeds {MAX_DOCUMENT_BYTES}-byte bound")
    try:
        raw.decode("utf-8")
    except UnicodeDecodeError as error:
        raise ContractError(f"{label}: document is not valid UTF-8") from error
    if b"\r" in raw:
        raise ContractError(f"{label}: CR byte is forbidden")
    try:
        lines = split_lines(raw)
        fences = collect_text_fences(lines)
    except ContractError as error:
        raise ContractError(f"{label}: {error}") from error
    expected = {}
    for identity, entry_id in specs:
        if identity in expected:
            raise ContractError(f"{label}: verifier inventory duplicates {identity!r}")
        require_digest(entry_id, f"{label}: inventory entry_id")
        expected[identity] = entry_id
    ignored_by_identity = dict(ignored)
    seen: set[str] = set()
    records: list[Leaf] = []
    in_scope_ordinal = 0
    authority_count = 0
    for index, (_, _, content) in enumerate(lines):
        if content != AUTHORITY_MARKER.encode("utf-8"):
            continue
        authority_count += 1
        if authority_count > MAX_AUTHORITY_BLOCKS:
            raise ContractError(f"{label}:{index + 1}: authority block limit exceeded")
        record = parse_authority_record(label, raw, lines, fences, index)
        if record.identity in seen:
            raise ContractError(
                f"{label}:{index + 1}: duplicate authority identity {record.identity!r}"
            )
        seen.add(record.identity)
        if record.identity in ignored_by_identity:
            if record.entry_id != ignored_by_identity[record.identity]:
                raise ContractError(
                    f"{label}:{index + 1}: stale entry_id for ignored identity "
                    f"{record.identity!r}"
                )
            continue
        if record.identity not in expected:
            raise ContractError(
                f"{label}:{index + 1}: unexpected authority identity {record.identity!r}"
            )
        if in_scope_ordinal >= len(specs) or specs[in_scope_ordinal][0] != record.identity:
            raise ContractError(
                f"{label}:{index + 1}: authority identity order differs at "
                f"{record.identity!r}"
            )
        if record.entry_id != expected[record.identity]:
            raise ContractError(
                f"{label}:{index + 1}: stale entry_id for {record.identity!r}"
            )
        in_scope_ordinal += 1
        records.append(record)
    if authority_count == 0:
        raise ContractError(f"{label}: no authority blocks found")
    if in_scope_ordinal != len(specs):
        raise ContractError(
            f"{label}: missing authority identity {specs[in_scope_ordinal][0]!r}"
        )
    for identity in ignored_by_identity:
        if identity not in seen:
            raise ContractError(f"{label}: missing ignored authority identity {identity!r}")
    return records


# --- full-provider composition -----------------------------------------------


def body_lines(body: bytes) -> list[str]:
    return body.decode("utf-8").split("\n")


def required_field(body: bytes, key: str, separator: str) -> str:
    prefix = key + separator
    found = [line[len(prefix):] for line in body_lines(body) if line.startswith(prefix)]
    if len(found) != 1:
        raise ContractError(f"field {key!r} must occur exactly once")
    require_digest(found[0], key)
    return found[0]


def parse_non_negative_decimal(value: str) -> int:
    if value == "" or (len(value) > 1 and value[0] == "0"):
        raise ContractError("non-canonical decimal")
    if not all("0" <= char <= "9" for char in value):
        raise ContractError("non-decimal value")
    return int(value)


def require_decimal_field(body: bytes, key: str, want: int) -> None:
    prefix = key + "="
    found = [line[len(prefix):] for line in body_lines(body) if line.startswith(prefix)]
    if len(found) != 1:
        raise ContractError(f"field {key!r} must occur exactly once")
    try:
        parsed = parse_non_negative_decimal(found[0])
    except ContractError as error:
        raise ContractError(f"field {key!r} must equal {want}") from error
    if parsed != want:
        raise ContractError(f"field {key!r} must equal {want}")


def symbol_contract_digest(schema, target, module, name, param_slots, return_slots, semantics):
    canonical = "\n".join(
        [
            "schema=" + schema,
            "target=" + target,
            "module=" + module,
            "name=" + name,
            "param_slots=" + str(param_slots),
            "return_slots=" + str(return_slots),
            "semantics=" + semantics,
            "",
        ]
    )
    return sha256_hex(canonical.encode("utf-8"))


def parse_full_provider_symbols(body: bytes) -> list[tuple[str, str]]:
    symbols = []
    seen = set()
    for line in body_lines(body):
        if not line.startswith("symbol="):
            continue
        value = line[len("symbol="):]
        marker = value.rfind("|sha256:")
        if marker <= 0:
            raise ContractError("malformed full-provider symbol line")
        name = value[:marker]
        digest = value[marker + len("|sha256:"):]
        if name in seen:
            raise ContractError(f"duplicate full-provider symbol {name!r}")
        require_digest(digest, "provider symbol digest")
        seen.add(name)
        symbols.append((name, digest))
    return symbols


def parse_registry_symbols(body: bytes, lifecycle_digest: str) -> list[tuple[str, str]]:
    symbols = []
    seen = set()
    for line in body_lines(body):
        if not line.startswith("symbol|"):
            continue
        fields = line.split("|", 5)
        if len(fields) != 6 or fields[0] != "symbol" or fields[4] == "":
            raise ContractError("malformed ordered-registry symbol line")
        expected_schema = "tetra.memrt.symbol-contract.v1"
        if len(symbols) >= 6:
            expected_schema = "tetra.memrt.symbol-contract.v2"
        if fields[1] != expected_schema or fields[2] != "linux-x64" or fields[3] != "__memrt":
            raise ContractError(
                f"ordered-registry symbol {fields[4]!r} has unexpected fixed leading fields"
            )
        name = fields[4]
        value = fields[5]
        marker = value.rfind("|sha256:")
        if marker <= 0:
            raise ContractError(f"ordered-registry symbol {name!r} has no trailing digest")
        contract_fields = value[:marker].split("|", 2)
        if len(contract_fields) != 3:
            raise ContractError(f"ordered-registry symbol {name!r} has malformed contract fields")
        try:
            param_slots = parse_non_negative_decimal(contract_fields[0])
        except ContractError as error:
            raise ContractError(
                f"ordered-registry symbol {name!r} has invalid parameter slots"
            ) from error
        try:
            return_slots = parse_non_negative_decimal(contract_fields[1])
        except ContractError as error:
            raise ContractError(
                f"ordered-registry symbol {name!r} has invalid return slots"
            ) from error
        semantics = contract_fields[2]
        if semantics == "":
            raise ContractError(f"ordered-registry symbol {name!r} has empty semantics")
        if fields[1] == "tetra.memrt.symbol-contract.v2":
            lifecycle_prefix = "lifecycle=sha256:"
            if not semantics.startswith(lifecycle_prefix):
                raise ContractError(
                    f"ordered-registry v2 symbol {name!r} has no lifecycle digest"
                )
            lifecycle_value = semantics[len(lifecycle_prefix):].split(";", 1)[0]
            require_digest(lifecycle_value, "lifecycle digest")
            if lifecycle_value != lifecycle_digest:
                raise ContractError(
                    f"ordered-registry v2 symbol {name!r} has stale lifecycle digest"
                )
        digest = value[marker + len("|sha256:"):]
        if name in seen:
            raise ContractError(f"duplicate ordered-registry symbol {name!r}")
        require_digest(digest, "provider symbol digest")
        expected_digest = symbol_contract_digest(
            fields[1], fields[2], fields[3], name, param_slots, return_slots, semantics
        )
        if digest != expected_digest:
            raise ContractError(f"ordered-registry symbol {name!r} has stale contract digest")
        seen.add(name)
        symbols.append((name, digest))
    return symbols


def verify_full_provider_composition(records: list[Leaf]) -> int:
    by_identity = {record.identity: record for record in records}

    def need(identity: str, what: str) -> Leaf:
        if identity not in by_identity:
            raise ContractError(f"full-provider composition: {what} leaf is missing")
        return by_identity[identity]

    full = need("tetra.memrt.full-provider-contract.v3", "full-provider")
    registry = need("tetra.memrt.ordered-provider-symbol-registry.v1", "symbol registry")
    status = need("tetra.memrt.status-abi.v2", "status")
    lifecycle = need("tetra.memrt.lifecycle-binding.v1", "lifecycle")
    allocator = need("tetra.memrt.allocator-authority-layout.v1", "allocator-authority")
    try:
        if required_field(full.body, "status_abi_sha256", "=") != status.payload_sha256:
            raise ContractError("status_abi_sha256 does not match status leaf")
        lifecycle_field = required_field(full.body, "lifecycle_binding_sha256", "=")
        if lifecycle_field != lifecycle.payload_sha256:
            raise ContractError("lifecycle_binding_sha256 does not match lifecycle leaf")
        allocator_field = required_field(
            allocator.body, "memory_runtime_full_provider_sha256", "|"
        )
        if allocator_field != full.payload_sha256:
            raise ContractError("allocator-authority full-provider reference does not match")
        full_symbols = parse_full_provider_symbols(full.body)
        require_decimal_field(full.body, "symbol_count", 18)
        registry_symbols = parse_registry_symbols(registry.body, lifecycle.payload_sha256)
    except ContractError as error:
        raise ContractError(f"full-provider composition: {error}") from error
    if len(full_symbols) != 18 or len(registry_symbols) != 18:
        raise ContractError(
            "full-provider composition: expected 18 symbols, got "
            f"full={len(full_symbols)} registry={len(registry_symbols)}"
        )
    for index, expected_name in enumerate(FULL_PROVIDER_SYMBOLS):
        if full_symbols[index][0] != expected_name or registry_symbols[index][0] != expected_name:
            raise ContractError(
                f"full-provider composition: symbol {index + 1} is not the fixed provider "
                f"symbol {expected_name!r}"
            )
        if full_symbols[index] != registry_symbols[index]:
            raise ContractError(
                f"full-provider composition: symbol {index + 1} differs from ordered registry"
            )
    return len(full_symbols)


def verify_documents(memory_language: bytes, execution_kernel: bytes) -> list[Leaf]:
    records = verify_document(MEMORY_LANGUAGE_PATH, memory_language, MEMORY_LEAF_SPECS, ())
    records += verify_document(
        EXECUTION_KERNEL_PATH,
        execution_kernel,
        EXECUTION_LEAF_SPECS,
        IGNORED_EXECUTION_LEAF_SPECS,
    )
    verify_full_provider_composition(records)
    return records


# --- canonical JSON (RFC 8785) -------------------------------------------------


def utf16_key(value: str) -> tuple[int, ...]:
    units = []
    for char in value:
        code = ord(char)
        if code >= 0x10000:
            code -= 0x10000
            units.append(0xD800 + (code >> 10))
            units.append(0xDC00 + (code & 0x3FF))
        else:
            units.append(code)
    return tuple(units)


def jcs_string(value: str) -> str:
    out = ['"']
    for char in value:
        code = ord(char)
        if char == '"':
            out.append('\\"')
        elif char == "\\":
            out.append("\\\\")
        elif char == "\b":
            out.append("\\b")
        elif char == "\t":
            out.append("\\t")
        elif char == "\n":
            out.append("\\n")
        elif char == "\f":
            out.append("\\f")
        elif char == "\r":
            out.append("\\r")
        elif code < 0x20:
            out.append("\\u%04x" % code)
        else:
            out.append(char)
    out.append('"')
    return "".join(out)


def jcs(value) -> str:
    if value is None:
        return "null"
    if value is True:
        return "true"
    if value is False:
        return "false"
    if isinstance(value, str):
        return jcs_string(value)
    if isinstance(value, int):
        return str(value)
    if isinstance(value, list):
        return "[" + ",".join(jcs(item) for item in value) + "]"
    if isinstance(value, dict):
        keys = sorted(value.keys(), key=utf16_key)
        return "{" + ",".join(jcs_string(key) + ":" + jcs(value[key]) for key in keys) + "}"
    raise ContractError(f"canonical JSON cannot encode {type(value).__name__}")


# --- projection derivation -----------------------------------------------------


def source_lines(body: bytes) -> list[str]:
    if not body or not body.endswith(b"\n"):
        raise ContractError("preimage must end with LF")
    parts = body.decode("utf-8").split("\n")
    lines = parts[:-1]
    if len(lines) < 1 or len(lines) > MAX_SOURCE_LINES:
        raise ContractError(f"source_lines must contain 1..{MAX_SOURCE_LINES} lines")
    for index, line in enumerate(lines):
        if "\r" in line or "\n" in line:
            raise ContractError(f"source_lines[{index}] contains CR or LF")
        if len(line) > MAX_SOURCE_LINE_CHARS:
            raise ContractError(
                f"source_lines[{index}] exceeds {MAX_SOURCE_LINE_CHARS} Unicode characters"
            )
    return lines


def reconstruct(lines: list[str]) -> bytes:
    return "".join(line + "\n" for line in lines).encode("utf-8")


def generate(memory_language: bytes, execution_kernel: bytes) -> list[tuple[str, bytes]]:
    records = verify_documents(memory_language, execution_kernel)
    by_schema = {record.identity: record for record in records}
    artifacts = []
    for filename, schema, domain_digest, entry_id, payload_sha256 in ARTIFACT_SPECS:
        if schema not in by_schema:
            raise ContractError(f"missing verified source leaf {schema!r}")
        leaf = by_schema[schema]
        if leaf.document != EXECUTION_KERNEL_PATH:
            raise ContractError(f"source leaf {schema!r} is not in the execution document")
        if leaf.entry_id != entry_id:
            raise ContractError(f"source leaf {schema!r} authority entry changed")
        if leaf.payload_sha256 != payload_sha256:
            raise ContractError(f"source leaf {schema!r} payload digest changed")
        lines = source_lines(leaf.body)
        if sha256_hex(reconstruct(lines)) != payload_sha256:
            raise ContractError(f"source leaf {schema!r} digest changed during extraction")
        value = {
            "schema": PROJECTION_SCHEMA,
            "schema_version": 1,
            "artifact": ARTIFACT_LOCATOR_DIR + filename,
            "task_domain_schema_id": TASK_DOMAIN_PREFIX + domain_digest,
            "target": PROJECTION_TARGET,
            "authority": {
                "document": EXECUTION_KERNEL_PATH,
                "entry_id_sha256": entry_id,
                "selector": "schema=" + schema,
            },
            "canonical_leaf": {
                "schema": schema,
                "sha256": payload_sha256,
                "source_lines": lines,
            },
        }
        raw = jcs(value).encode("utf-8") + b"\n"
        if len(raw) > MAX_ARTIFACT_BYTES:
            raise ContractError(f"artifact {filename!r} exceeds {MAX_ARTIFACT_BYTES} bytes")
        artifacts.append((filename, raw))
    return artifacts


# --- staging and checking --------------------------------------------------------


def stage(output_dir: Path, artifacts) -> None:
    if output_dir.exists() or output_dir.is_symlink():
        raise ContractError(f"output directory {str(output_dir)!r} already exists")
    os.mkdir(output_dir, 0o755)
    created = []
    try:
        for filename, raw in artifacts:
            path = output_dir / filename
            descriptor = os.open(path, os.O_WRONLY | os.O_CREAT | os.O_EXCL, 0o600)
            created.append(path)
            with os.fdopen(descriptor, "wb") as handle:
                handle.write(raw)
    except OSError as error:
        for path in created:
            try:
                os.remove(path)
            except OSError:
                pass
        try:
            os.rmdir(output_dir)
        except OSError:
            pass
        raise ContractError(f"stage {str(output_dir)!r}: {error}") from error


def read_bounded_artifact(path: Path) -> bytes:
    if path.is_symlink() or not path.is_file():
        raise ContractError(f"artifact {path.name!r} is not a regular file")
    if path.stat().st_size > MAX_ARTIFACT_BYTES:
        raise ContractError(f"artifact {path.name!r} exceeds {MAX_ARTIFACT_BYTES} bytes")
    with open(path, "rb") as handle:
        raw = handle.read(MAX_ARTIFACT_BYTES + 1)
    if len(raw) > MAX_ARTIFACT_BYTES:
        raise ContractError(f"artifact {path.name!r} exceeds {MAX_ARTIFACT_BYTES} bytes")
    return raw


def check_directory(check_dir: Path, artifacts) -> None:
    if check_dir.is_symlink() or not check_dir.is_dir():
        raise ContractError(f"artifact path {str(check_dir)!r} is not a directory")
    names = []
    with os.scandir(check_dir) as entries:
        for entry in entries:
            names.append(entry.name)
            if len(names) > MAX_ARTIFACT_FILES:
                break
    expected = {filename: raw for filename, raw in artifacts}
    for name in sorted(names):
        if name not in expected:
            raise ContractError(f"unknown artifact {name!r}")
    if len(names) > len(expected):
        raise ContractError(f"artifact directory has more than {len(expected)} entries")
    for filename, raw in artifacts:
        path = check_dir / filename
        if not path.exists() and not path.is_symlink():
            raise ContractError(f"missing artifact {filename!r}")
        if read_bounded_artifact(path) != raw:
            raise ContractError(f"artifact {filename!r} does not match source-derived bytes")
    if len(names) != len(expected):
        raise ContractError(
            f"artifact directory has {len(names)} files, want {len(expected)}"
        )


def main(argv=None) -> int:
    parser = argparse.ArgumentParser(
        prog="gen_memory_contract_projections_v1",
        description="Independently derive the seven Memory contract projections.",
    )
    parser.add_argument("--memory", default=MEMORY_LANGUAGE_PATH)
    parser.add_argument("--execution", default=EXECUTION_KERNEL_PATH)
    parser.add_argument(
        "--output-dir", default="", help="new directory for exclusive staging"
    )
    parser.add_argument(
        "--check-dir", default="", help="existing directory to validate without writing"
    )
    args = parser.parse_args(argv)
    if args.output_dir and args.check_dir:
        print("--output-dir and --check-dir cannot be used together", file=sys.stderr)
        return 2
    try:
        memory = read_bounded_document(Path(args.memory))
        execution = read_bounded_document(Path(args.execution))
        artifacts = generate(memory, execution)
        if args.check_dir:
            check_directory(Path(args.check_dir), artifacts)
            print(f"validated {len(artifacts)} Memory contract projections; no files written")
            return 0
        if args.output_dir:
            stage(Path(args.output_dir), artifacts)
            check_directory(Path(args.output_dir), artifacts)
            print(
                f"staged {len(artifacts)} Memory contract projections in {args.output_dir}"
            )
            return 0
        print(
            f"validated {len(artifacts)} Memory contract projections; "
            "read-only, no files written"
        )
        return 0
    except (ContractError, OSError, UnicodeDecodeError) as error:
        print(f"memory contract projection generation failed: {error}", file=sys.stderr)
        return 2


if __name__ == "__main__":
    sys.exit(main())
