#!/usr/bin/env python3
"""Independent stdlib-only SeccompProgramObjectV2 decoder and interpreter."""

from __future__ import annotations

import argparse
import hashlib
import json
import os
from pathlib import Path
import stat
import struct
import sys
import tempfile
from typing import Any


MAGIC = b"TSCBPF2\0"
ABI = 2
HEADER_BYTES = 256
OBJECT_LIMIT = 65_536
CALLSITE_BASE = 0x8000
AUDIT_ARCH_X86_64 = 0xC000003E
X32_BIT = 0x40000000
ALLOW = 0x7FFF0000
KILL = 0x80000000
EPERM = 0x00050001
LD = 0x20
JEQ = 0x15
JGT = 0x25
JGE = 0x35
JA = 0x05
RET = 0x06
CAPS = {0: 3072, 1: 3072, 2: 2048, 3: 3072, 4: 4096, 5: 4096, 6: 4096, 7: 4096}
KINDS = {0: "B0", 1: "C1", 2: "W2", 3: "R2", 4: "H0", 5: "H1", 6: "H2", 7: "H3"}
PROGRAM_NAMES = [
    *[f"C{variant}_{kind}" for variant in range(1, 8) for kind in ("B0", "C1", "W2", "R2")],
    "H0", "H1", "H2", "H3",
]
MANDATORY_U64 = (
    0,
    1,
    0xFFFFFFFF,
    0x100000000,
    0x7FFFFFFFFFFFFFFF,
    0x8000000000000000,
    0xFFFFFFFFFFFFFFFE,
    0xFFFFFFFFFFFFFFFF,
)


class ContractError(RuntimeError):
    pass


def reject_float(text: str) -> None:
    raise ContractError(f"floating JSON number is forbidden: {text}")


def pairs_object(pairs: list[tuple[str, Any]]) -> dict[str, Any]:
    result: dict[str, Any] = {}
    for key, value in pairs:
        if key in result:
            raise ContractError(f"duplicate JSON key: {key}")
        result[key] = value
    return result


def read_regular(path: Path, maximum: int) -> bytes:
    if maximum < 1:
        raise ContractError("regular-file byte bound must be positive")
    descriptor = os.open(path, os.O_RDONLY | os.O_CLOEXEC | os.O_NOFOLLOW)
    try:
        return read_regular_descriptor(descriptor, maximum, str(path))
    finally:
        os.close(descriptor)


def read_regular_at(directory_descriptor: int, name: str, maximum: int, label: str) -> bytes:
    if "/" in name or name in ("", ".", ".."):
        raise ContractError(f"invalid directory entry name: {name}")
    descriptor = os.open(
        name,
        os.O_RDONLY | os.O_CLOEXEC | os.O_NOFOLLOW,
        dir_fd=directory_descriptor,
    )
    try:
        return read_regular_descriptor(descriptor, maximum, label)
    finally:
        os.close(descriptor)


def read_regular_descriptor(descriptor: int, maximum: int, label: str) -> bytes:
    before = os.fstat(descriptor)
    if not stat.S_ISREG(before.st_mode) or before.st_size < 1 or before.st_size > maximum:
        raise ContractError(f"not a bounded regular file: {label}")
    raw = bytearray()
    while True:
        chunk = os.read(descriptor, min(1 << 20, maximum + 1 - len(raw)))
        if not chunk:
            break
        raw.extend(chunk)
        if len(raw) > maximum:
            raise ContractError(f"file exceeds byte bound: {label}")
    after = os.fstat(descriptor)
    if (
        (before.st_dev, before.st_ino, before.st_size)
        != (after.st_dev, after.st_ino, after.st_size)
        or len(raw) != before.st_size
    ):
        raise ContractError(f"file changed during read: {label}")
    return bytes(raw)


def canonical_json(raw: bytes, maximum: int) -> tuple[Any, bytes]:
    if not raw or len(raw) > maximum or raw.startswith(b"\xef\xbb\xbf") or b"\r" in raw or raw.endswith(b"\n"):
        raise ContractError("JSON byte/BOM/line-ending bound violated")
    try:
        value = json.loads(
            raw,
            object_pairs_hook=pairs_object,
            parse_float=reject_float,
            parse_int=lambda text: parse_json_integer(text),
            parse_constant=reject_float,
        )
    except (UnicodeDecodeError, json.JSONDecodeError, ValueError) as error:
        raise ContractError(f"invalid JSON: {error}") from error
    reject_null(value)
    encoded = canonical_encode(value)
    if encoded != raw:
        raise ContractError("JSON is not exact RFC 8785 JCS")
    return value, encoded


def canonical_encode(value: Any) -> bytes:
    if value is True:
        return b"true"
    if value is False:
        return b"false"
    if isinstance(value, int) and not isinstance(value, bool):
        if not 0 <= value <= (1 << 53) - 1:
            raise ContractError("canonical integer is outside u53")
        return str(value).encode("ascii")
    if isinstance(value, str):
        return json.dumps(value, ensure_ascii=False, separators=(",", ":")).encode("utf-8")
    if isinstance(value, list):
        return b"[" + b",".join(canonical_encode(item) for item in value) + b"]"
    if isinstance(value, dict):
        if not all(isinstance(key, str) for key in value):
            raise ContractError("canonical object key is not a string")
        keys = sorted(value, key=lambda key: key.encode("utf-16-be", "surrogatepass"))
        return b"{" + b",".join(
            canonical_encode(key) + b":" + canonical_encode(value[key]) for key in keys
        ) + b"}"
    raise ContractError(f"unsupported canonical JSON value: {type(value).__name__}")


def parse_json_integer(text: str) -> int:
    if text.startswith("+") or text.startswith("-") or (len(text) > 1 and text.startswith("0")):
        raise ContractError(f"noncanonical JSON integer: {text}")
    value = int(text, 10)
    if value > (1 << 53) - 1 or str(value) != text:
        raise ContractError(f"JSON integer outside canonical u53: {text}")
    return value


def reject_null(value: Any) -> None:
    if value is None:
        raise ContractError("JSON null is forbidden")
    if isinstance(value, list):
        for item in value:
            reject_null(item)
    elif isinstance(value, dict):
        for item in value.values():
            reject_null(item)


def exact_keys(value: Any, keys: tuple[str, ...], where: str) -> dict[str, Any]:
    if not isinstance(value, dict) or set(value) != set(keys):
        raise ContractError(f"{where} closed keys mismatch")
    return value


def fixed_hex(value: Any, digits: int, where: str) -> int:
    if not isinstance(value, str) or len(value) != digits or value.lower() != value:
        raise ContractError(f"{where} is not {digits}-digit lowercase hex")
    try:
        parsed = int(value, 16)
    except ValueError as error:
        raise ContractError(f"{where} is not hexadecimal") from error
    if f"{parsed:0{digits}x}" != value:
        raise ContractError(f"{where} is not canonical hexadecimal")
    return parsed


def identifier(value: Any, where: str) -> str:
    if not isinstance(value, str) or not 1 <= len(value) <= 64:
        raise ContractError(f"{where} is not a bounded identifier")
    try:
        raw = value.encode("ascii")
    except UnicodeEncodeError as error:
        raise ContractError(f"{where} is not ASCII") from error
    if not 0x41 <= raw[0] <= 0x5A or any(
        not (0x41 <= byte <= 0x5A or 0x30 <= byte <= 0x39 or byte == 0x5F)
        for byte in raw[1:]
    ):
        raise ContractError(f"{where} does not match [A-Z][A-Z0-9_]{{0,63}}")
    return value


def bounded_ascii(value: Any, minimum: int, maximum: int, where: str) -> str:
    if not isinstance(value, str) or not minimum <= len(value) <= maximum:
        raise ContractError(f"{where} is not a bounded string")
    try:
        raw = value.encode("ascii")
    except UnicodeEncodeError as error:
        raise ContractError(f"{where} is not ASCII") from error
    if any(byte < 0x21 or byte > 0x7E for byte in raw):
        raise ContractError(f"{where} is not printable non-space ASCII")
    return value


def array_value(value: Any, minimum: int, maximum: int, where: str) -> list[Any]:
    if not isinstance(value, list) or not minimum <= len(value) <= maximum:
        raise ContractError(f"{where} array bound mismatch")
    return value


def validate_scalar(
    value: Any,
    sources: dict[str, dict[str, Any]],
    variants: list[int],
    role: str,
    where: str,
) -> int | None:
    if not isinstance(value, dict):
        raise ContractError(f"{where} is not a scalar object")
    kind = value.get("kind")
    if kind == "LITERAL":
        exact_keys(value, ("kind", "value"), where)
        return fixed_hex(value["value"], 16, where + ".value")
    if kind != "SOURCE":
        raise ContractError(f"{where} has an unknown scalar kind")
    exact_keys(value, ("kind", "source_id", "row_ordinal", "field_ordinal"), where)
    source_id = identifier(value["source_id"], where + ".source_id")
    source = sources.get(source_id)
    row = value["row_ordinal"]
    field = value["field_ordinal"]
    if (
        source is None
        or source["role"] != role
        or not isinstance(row, int)
        or not isinstance(field, int)
        or row < 0
        or field < 0
        or field >= len(source["fields"])
        or any(row >= source["cardinality_by_variant"][variant] for variant in variants)
    ):
        raise ContractError(f"{where} source role/ordinal mismatch")
    return None


def validate_domain(
    value: Any,
    sources: dict[str, dict[str, Any]],
    variants: list[int],
    role: str,
    where: str,
) -> None:
    if not isinstance(value, dict):
        raise ContractError(f"{where} is not a domain object")
    kind = value.get("kind")
    if kind == "EXACT":
        exact_keys(value, ("kind", "value"), where)
        validate_scalar(value["value"], sources, variants, role, where + ".value")
        return
    if kind == "UNSIGNED_RANGE":
        exact_keys(value, ("kind", "lo", "hi"), where)
        lo = validate_scalar(value["lo"], sources, variants, role, where + ".lo")
        hi = validate_scalar(value["hi"], sources, variants, role, where + ".hi")
        if lo is not None and hi is not None and lo > hi:
            raise ContractError(f"{where} unsigned range is reversed")
        return
    if kind == "UNSIGNED_SET":
        exact_keys(value, ("kind", "values"), where)
        values = array_value(value["values"], 1, 64, where + ".values")
        decoded: list[int] = []
        for index, scalar in enumerate(values):
            current = validate_scalar(
                scalar, sources, variants, role, f"{where}.values[{index}]"
            )
            if current is None:
                raise ContractError(f"{where} set member is not a literal")
            decoded.append(current)
        if any(right <= left for left, right in zip(decoded, decoded[1:])):
            raise ContractError(f"{where} set is not strictly increasing")
        return
    raise ContractError(f"{where} has an unknown domain kind")


def validate_template(value: dict[str, Any]) -> None:
    fixed_hex(value["linux_uapi_sha256"], 64, "linux_uapi_sha256")
    callsites_raw = array_value(value["callsites"], 1, 272, "callsites")
    sources_raw = array_value(value["sources"], 1, 256, "sources")
    rules_raw = array_value(value["rules"], 1, 512, "rules")
    programs_raw = array_value(value["programs"], 32, 32, "programs")

    callsites: dict[str, dict[str, Any]] = {}
    for index, row in enumerate(callsites_raw):
        exact_keys(row, ("id", "role", "symbol", "section", "syscall_nr", "syscall_offset", "expected_opcode", "post_ip_delta"), f"callsites[{index}]")
        row_id = identifier(row["id"], f"callsites[{index}].id")
        identifier(row["role"], f"callsites[{index}].role")
        bounded_ascii(row["symbol"], 1, 255, f"callsites[{index}].symbol")
        bounded_ascii(row["section"], 1, 127, f"callsites[{index}].section")
        fixed_hex(row["syscall_nr"], 8, f"callsites[{index}].syscall_nr")
        fixed_hex(row["syscall_offset"], 8, f"callsites[{index}].syscall_offset")
        if row["expected_opcode"] != "0f05" or row["post_ip_delta"] != 2 or row_id in callsites:
            raise ContractError(f"callsites[{index}] frozen identity/duplicate mismatch")
        callsites[row_id] = row

    sources: dict[str, dict[str, Any]] = {}
    for index, row in enumerate(sources_raw):
        exact_keys(row, ("id", "producer", "fields", "role", "cardinality_by_variant"), f"sources[{index}]")
        source_id = identifier(row["id"], f"sources[{index}].id")
        identifier(row["producer"], f"sources[{index}].producer")
        identifier(row["role"], f"sources[{index}].role")
        fields = array_value(row["fields"], 1, 64, f"sources[{index}].fields")
        field_ids: set[str] = set()
        for field_index, field in enumerate(fields):
            exact_keys(field, ("id", "width"), f"sources[{index}].fields[{field_index}]")
            field_id = identifier(field["id"], f"sources[{index}].fields[{field_index}].id")
            if field["width"] not in (32, 64) or field_id in field_ids:
                raise ContractError(f"sources[{index}] field mismatch")
            field_ids.add(field_id)
        cardinalities = array_value(row["cardinality_by_variant"], 8, 8, f"sources[{index}].cardinality_by_variant")
        if any(not isinstance(count, int) or not 0 <= count <= 2048 for count in cardinalities) or source_id in sources:
            raise ContractError(f"sources[{index}] cardinality/duplicate mismatch")
        sources[source_id] = row

    required_sources: dict[str, tuple[str, int, int | None]] = {
        "C5_TERMINAL_MSG_TUPLES": ("CANDIDATE", 5, 10),
        "C5_ADOPTION_TUPLES": ("CANDIDATE", 5, 9),
        "C5_RECEIPT_TUPLES": ("CANDIDATE", 5, 7),
        "C5_PROC_OPEN_TUPLES": ("CANDIDATE", 5, 33),
        "C5_CLOSE_PROOF_TUPLES": ("CANDIDATE", 5, 16),
        "C5_SELF_STOP_TUPLES": ("CANDIDATE", 5, 3),
        "C5_POST_CONT_TUPLES": ("CANDIDATE", 5, 5),
        "C6_TERMINAL_MSG_TUPLES": ("WORKER", 6, 9),
        "C6_BOOTSTRAP_FD_AUDIT_TUPLES": ("WORKER", 6, 24),
        "C6_PROC_ADOPTION_AUDIT_TUPLES": ("WORKER", 6, 28),
        "C6_RECEIPT_READ_TUPLES": ("WORKER", 6, 2),
        "C6_PROC_METADATA_READ_TUPLES": ("WORKER", 6, 5),
        "C6_PROC_MEM_PREAD_TUPLES": ("WORKER", 6, 22),
        "C6_RESULT_WRITE_SEAL_TUPLES": ("WORKER", 6, 10),
        "C6_CLOSE_EXIT_TUPLES": ("WORKER", 6, 29),
        "C7_TERMINAL_MSG_TUPLES": ("CONTROLLER", 7, 12),
        "C7_CHILD_LAUNCH_TUPLES": ("CONTROLLER", 7, 18),
        "C7_TRACE_DEADLINE_TUPLES": ("CONTROLLER", 7, 5),
        "C7_POST_READY_OBJECT_TUPLES": ("CONTROLLER", 7, 39),
        "C7_RECEIPT_READBACK_FSTAT_TUPLES": ("CONTROLLER", 7, 2),
        "C7_RECEIPT_READBACK_PREAD64_TUPLES": ("CONTROLLER", 7, 1),
        "C7_RECEIPT_READBACK_FCNTL_TUPLES": ("CONTROLLER", 7, 3),
        "C7_STOP_CONT_REAP_TUPLES": ("CONTROLLER", 7, 11),
        "C7_RESULT_VERIFY_CLOSE_TUPLES": ("CONTROLLER", 7, 35),
    }
    for source_id, (role, variant, count) in required_sources.items():
        source = sources.get(source_id)
        active_count = 0 if source is None else source["cardinality_by_variant"][variant]
        if source is None or source["role"] != role or (active_count != count if count is not None else active_count < 1) or any(
            current and index != variant
            for index, current in enumerate(source["cardinality_by_variant"])
        ):
            raise ContractError(f"frozen source mismatch: {source_id}")
    allowed_control_sources = {
        variant: {source_id for source_id, (_, current, _) in required_sources.items() if current == variant}
        for variant in (5, 6, 7)
    }
    for source_id, source in sources.items():
        for variant in (5, 6, 7):
            if source["cardinality_by_variant"][variant] and source_id not in allowed_control_sources[variant]:
                raise ContractError(f"variant {variant} activates undeclared control source {source_id}")
    message_fields = [{"id": "FD", "width": 32}, {"id": "MSGHDR", "width": 64}, {"id": "FLAGS", "width": 32}]
    for variant in (5, 6, 7):
        if sources[f"C{variant}_TERMINAL_MSG_TUPLES"]["fields"] != message_fields:
            raise ContractError(f"C{variant} message source field ABI mismatch")
    if sources["C6_PROC_MEM_PREAD_TUPLES"]["fields"] != [
        {"id": "FD", "width": 32},
        {"id": "BUFFER", "width": 64},
        {"id": "LENGTH", "width": 64},
        {"id": "OFFSET", "width": 64},
    ]:
        raise ContractError("C6 pread source field ABI mismatch")
    if any(source_id in sources for source_id in ("R_SENDMSG", "R_RECVMSG", "CONTROL_TERMINAL_UNION")):
        raise ContractError("forbidden generic control source is present")

    rules: dict[str, dict[str, Any]] = {}
    global_tuple_ids: set[str] = set()
    tuple_count = 0
    set_value_count = 0
    for index, row in enumerate(rules_raw):
        exact_keys(row, ("id", "role", "syscall_nr", "callsite_id", "tuples", "relations"), f"rules[{index}]")
        rule_id = identifier(row["id"], f"rules[{index}].id")
        role = identifier(row["role"], f"rules[{index}].role")
        number = fixed_hex(row["syscall_nr"], 8, f"rules[{index}].syscall_nr")
        callsite_id = identifier(row["callsite_id"], f"rules[{index}].callsite_id")
        callsite = callsites.get(callsite_id)
        if callsite is None or callsite["role"] != role or fixed_hex(callsite["syscall_nr"], 8, "callsite syscall") != number or rule_id in rules:
            raise ContractError(f"rules[{index}] callsite/duplicate mismatch")
        tuples = array_value(row["tuples"], 1, 2048, f"rules[{index}].tuples")
        tuple_ids: set[str] = set()
        rule_variants: set[int] = set()
        for tuple_index, item in enumerate(tuples):
            exact_keys(item, ("id", "variants", "args"), f"rules[{index}].tuples[{tuple_index}]")
            tuple_id = identifier(item["id"], f"rules[{index}].tuples[{tuple_index}].id")
            variants = array_value(item["variants"], 1, 8, f"rules[{index}].tuples[{tuple_index}].variants")
            if (
                any(not isinstance(variant, int) or not 0 <= variant <= 7 for variant in variants)
                or variants != sorted(set(variants))
                or tuple_id in tuple_ids
                or tuple_id in global_tuple_ids
            ):
                raise ContractError(f"rules[{index}] tuple variant/duplicate mismatch")
            for variant in variants:
                want_role = {0: "HOST", 5: "CANDIDATE", 6: "WORKER", 7: "CONTROLLER"}.get(variant)
                if want_role is not None and role != want_role:
                    raise ContractError(f"rules[{index}] variant/role mismatch")
            tuple_ids.add(tuple_id)
            global_tuple_ids.add(tuple_id)
            rule_variants.update(variants)
            args = array_value(item["args"], 6, 6, f"rules[{index}].tuples[{tuple_index}].args")
            for argument, domain in enumerate(args):
                validate_domain(domain, sources, variants, role, f"rules[{index}].tuples[{tuple_index}].args[{argument}]")
                if domain["kind"] == "UNSIGNED_SET":
                    set_value_count += len(domain["values"])
            tuple_count += 1
        relations = array_value(row["relations"], 0, 64, f"rules[{index}].relations")
        for relation_index, relation in enumerate(relations):
            where = f"rules[{index}].relations[{relation_index}]"
            exact_keys(relation, ("kind", "ptr_arg", "len_arg", "base", "length"), where)
            if relation["kind"] != "PTR_PLUS_LEN_WITHIN" or relation["ptr_arg"] not in range(6) or relation["len_arg"] not in range(6) or relation["ptr_arg"] == relation["len_arg"]:
                raise ContractError(f"{where} shape mismatch")
            variants = sorted(rule_variants)
            validate_scalar(relation["base"], sources, variants, role, where + ".base")
            validate_scalar(relation["length"], sources, variants, role, where + ".length")
        rules[rule_id] = row
    if tuple_count > 2048 or set_value_count > 8192:
        raise ContractError("template tuple/set aggregate bound mismatch")

    expected_names = PROGRAM_NAMES
    program_by_name: dict[str, dict[str, Any]] = {}
    for index, row in enumerate(programs_raw):
        exact_keys(row, ("variant", "kind", "profile", "members"), f"programs[{index}]")
        name = program_id(row["variant"], row["kind"])
        if name != expected_names[index] or row["profile"] != expected_profile(name):
            raise ContractError(f"programs[{index}] identity/profile mismatch")
        members = array_value(row["members"], 0, 512, f"programs[{index}].members")
        if expected_profile(name) == "UNUSED_KILL_ONLY" and members:
            raise ContractError(f"{name} unused leaf has members")
        if expected_profile(name) != "UNUSED_KILL_ONLY" and not members:
            raise ContractError(f"{name} has no members")
        prior = ""
        for member_index, member in enumerate(members):
            exact_keys(member, ("rule_id", "action"), f"programs[{index}].members[{member_index}]")
            rule_id = identifier(member["rule_id"], f"programs[{index}].members[{member_index}].rule_id")
            rule = rules.get(rule_id)
            if rule is None or not any(row["variant"] in item["variants"] for item in rule["tuples"]) or rule_id <= prior:
                raise ContractError(f"{name} member reference/order mismatch")
            if member["action"] not in ("ALLOW", "DENY_EPERM") or (member["action"] == "DENY_EPERM" and name != "H3"):
                raise ContractError(f"{name} member action mismatch")
            if row["variant"] >= 5 and rule["role"] != {5: "CANDIDATE", 6: "WORKER", 7: "CONTROLLER"}[row["variant"]]:
                raise ContractError(f"{name} cross-role member")
            prior = rule_id
        program_by_name[name] = row

    member_rule_ids = {
        member["rule_id"]
        for program in program_by_name.values()
        for member in program["members"]
    }
    if member_rule_ids != set(rules):
        raise ContractError("template contains a rule outside every program")
    if {rule["callsite_id"] for rule in rules.values()} != set(callsites):
        raise ContractError("template contains a callsite outside every rule")
    used_sources: set[str] = set()

    def record_source(scalar: dict[str, Any]) -> None:
        if scalar["kind"] == "SOURCE":
            used_sources.add(scalar["source_id"])

    for rule in rules.values():
        for tuple_row in rule["tuples"]:
            for domain in tuple_row["args"]:
                if domain["kind"] == "EXACT":
                    record_source(domain["value"])
                elif domain["kind"] == "UNSIGNED_RANGE":
                    record_source(domain["lo"])
                    record_source(domain["hi"])
                else:
                    for scalar in domain["values"]:
                        record_source(scalar)
    for source_id, source in sources.items():
        if not any(source["cardinality_by_variant"]) or source_id not in used_sources:
            raise ContractError(f"template source is not active in tuple arguments: {source_id}")

    for variant in range(1, 8):
        b0 = {row["rule_id"]: row["action"] for row in program_by_name[f"C{variant}_B0"]["members"]}
        c1 = {row["rule_id"]: row["action"] for row in program_by_name[f"C{variant}_C1"]["members"]}
        if len(c1) >= len(b0) or any(b0.get(rule_id) != action for rule_id, action in c1.items()):
            raise ContractError(f"C{variant} C1 is not a strict subset of B0")
        for kind in ("W2", "R2"):
            child = {row["rule_id"]: row["action"] for row in program_by_name[f"C{variant}_{kind}"]["members"]}
            if any(c1.get(rule_id) != action for rule_id, action in child.items()):
                raise ContractError(f"C{variant}_{kind} widens C1")
    denied = {
        row["rule_id"]
        for row in program_by_name["H3"]["members"]
        if row["action"] == "DENY_EPERM"
    }
    if denied != {f"HOST_CLONE_{index:02d}" for index in range(8)}:
        raise ContractError("H3 active clone deny set mismatch")

    message_numbers = {
        5: (46, 47, 47, 46, 47, 46, 47, 46, 46, 47),
        6: (47, 46, 47, 47, 47, 46, 47, 46, 47),
        7: (47, 46, 46, 47, 46, 47, 46, 46, 47, 46, 47, 46),
    }
    for variant, numbers in message_numbers.items():
        role = {5: "CANDIDATE", 6: "WORKER", 7: "CONTROLLER"}[variant]
        for index, number in enumerate(numbers):
            rule_id = f"C{variant}M{index:02d}"
            rule = rules.get(rule_id)
            callsite = callsites.get(rule_id)
            if (
                rule is None
                or callsite is None
                or rule["role"] != role
                or fixed_hex(rule["syscall_nr"], 8, rule_id + " syscall") != number
                or rule["callsite_id"] != rule_id
                or len(rule["tuples"]) != 1
                or rule["tuples"][0]["variants"] != [variant]
                or callsite["symbol"] != f"tetra_c{variant}_{rule_id.lower()}_v1"
            ):
                raise ContractError(f"frozen message row mismatch: {rule_id}")
            tuple_row = rule["tuples"][0]
            source_id = f"C{variant}_TERMINAL_MSG_TUPLES"
            if any(
                not exact_source_domain(tuple_row["args"][argument], source_id, index, argument)
                for argument in range(3)
            ) or any(not exact_literal_domain(tuple_row["args"][argument], 0) for argument in range(3, 6)):
                raise ContractError(f"frozen message argument row mismatch: {rule_id}")

    allowed_control_syscalls = {
        5: {3, 5, 17, 18, 39, 46, 47, 72, 157, 158, 186, 231, 234, 292, 437},
        6: {0, 3, 5, 17, 18, 46, 47, 72, 231},
        7: {0, 3, 5, 17, 46, 47, 53, 54, 55, 72, 231, 247, 283, 286, 292, 319, 322, 424, 435, 437},
    }
    message_rule_ids = {
        f"C{variant}M{index:02d}"
        for variant, count in ((5, 10), (6, 9), (7, 12))
        for index in range(count)
    }
    for rule_id, rule in rules.items():
        number = fixed_hex(rule["syscall_nr"], 8, rule_id + " syscall")
        for variant in (5, 6, 7):
            if not any(variant in tuple_row["variants"] for tuple_row in rule["tuples"]):
                continue
            if number not in allowed_control_syscalls[variant]:
                raise ContractError(
                    f"control rule {rule_id} admits forbidden C{variant} syscall {number}"
                )
            if number in (46, 47) and rule_id not in message_rule_ids:
                raise ContractError(
                    f"control rule {rule_id} adds a generic sendmsg/recvmsg row"
                )

    validate_control_source_closure(sources, rules, program_by_name)


def exact_source_domain(domain: dict[str, Any], source_id: str, row: int, field: int) -> bool:
    return domain == {
        "kind": "EXACT",
        "value": {
            "kind": "SOURCE",
            "source_id": source_id,
            "row_ordinal": row,
            "field_ordinal": field,
        },
    }


def exact_literal_domain(domain: dict[str, Any], value: int) -> bool:
    return domain == {"kind": "EXACT", "value": {"kind": "LITERAL", "value": f"{value:016x}"}}


def control_rows_in_tuple(tuple_row: dict[str, Any], allowed: set[str]) -> set[tuple[str, int]]:
    rows: set[tuple[str, int]] = set()

    def add_scalar(scalar: dict[str, Any]) -> None:
        if scalar.get("kind") == "SOURCE" and scalar.get("source_id") in allowed:
            rows.add((scalar["source_id"], scalar["row_ordinal"]))

    for domain in tuple_row["args"]:
        if domain["kind"] == "EXACT":
            add_scalar(domain["value"])
        elif domain["kind"] == "UNSIGNED_RANGE":
            add_scalar(domain["lo"])
            add_scalar(domain["hi"])
        elif domain["kind"] == "UNSIGNED_SET":
            for scalar in domain["values"]:
                add_scalar(scalar)
    return rows


def repeat_control_syscall(number: int, count: int) -> list[int]:
    return [number] * count


def repeat_control_pattern(pattern: list[int], count: int) -> list[int]:
    return pattern * count


def frozen_control_syscall_sequences(variant: int) -> dict[str, list[int]]:
    if variant == 5:
        return {
            "C5_ADOPTION_TUPLES": [72, 292, 3, 72, 3, 72, 292, 3, 72],
            "C5_RECEIPT_TUPLES": [18, 72, 72, 17, 5, 72, 72],
            "C5_PROC_OPEN_TUPLES": (
                repeat_control_syscall(72, 6)
                + repeat_control_syscall(437, 6)
                + repeat_control_pattern([5, 72, 72], 7)
            ),
            "C5_CLOSE_PROOF_TUPLES": repeat_control_pattern([3, 72], 8),
            "C5_SELF_STOP_TUPLES": [39, 186, 234],
            "C5_POST_CONT_TUPLES": [157, 158, 3, 72, 231],
        }
    if variant == 6:
        return {
            "C6_BOOTSTRAP_FD_AUDIT_TUPLES": (
                repeat_control_syscall(72, 6)
                + repeat_control_pattern([5, 72, 72], 6)
            ),
            "C6_PROC_ADOPTION_AUDIT_TUPLES": (
                repeat_control_syscall(72, 7)
                + repeat_control_pattern([5, 72, 72], 7)
            ),
            "C6_RECEIPT_READ_TUPLES": [18, 17],
            "C6_PROC_METADATA_READ_TUPLES": repeat_control_syscall(0, 5),
            "C6_PROC_MEM_PREAD_TUPLES": repeat_control_syscall(17, 22),
            "C6_RESULT_WRITE_SEAL_TUPLES": repeat_control_pattern(
                [18, 72, 72, 5, 17], 2
            ),
            "C6_CLOSE_EXIT_TUPLES": repeat_control_pattern([3, 72], 14) + [231],
        }
    return {}


def validate_control_source_closure(
    sources: dict[str, dict[str, Any]],
    rules: dict[str, dict[str, Any]],
    programs: dict[str, dict[str, Any]],
) -> None:
    selections = {5: "C5_R2", 6: "C6_W2", 7: "C7_R2"}
    for variant, program_name in selections.items():
        allowed = {
            source_id
            for source_id, source in sources.items()
            if source["cardinality_by_variant"][variant] > 0
        }
        used: dict[tuple[str, int], int] = {}
        syscall_by_row: dict[tuple[str, int], int] = {}
        member_ids: set[str] = set()
        for member in programs[program_name]["members"]:
            if member["action"] != "ALLOW":
                raise ContractError(f"selected control program {program_name} contains non-ALLOW")
            member_ids.add(member["rule_id"])
            rule = rules[member["rule_id"]]
            active = [row for row in rule["tuples"] if variant in row["variants"]]
            if not active:
                raise ContractError(f"selected control member {member['rule_id']} has no active tuple")
            for tuple_row in active:
                rows = control_rows_in_tuple(tuple_row, allowed)
                if len(rows) != 1:
                    raise ContractError(f"selected control tuple {tuple_row['id']} does not map one source row")
                row = next(iter(rows))
                used[row] = used.get(row, 0) + 1
                syscall_by_row[row] = fixed_hex(
                    rule["syscall_nr"], 8, f"control source {row[0]} row {row[1]} syscall"
                )
        for source_id in allowed:
            for row in range(sources[source_id]["cardinality_by_variant"][variant]):
                if used.get((source_id, row), 0) != 1:
                    raise ContractError(f"selected control program {program_name} source row use mismatch")
        for source_id, wanted in frozen_control_syscall_sequences(variant).items():
            if sources[source_id]["cardinality_by_variant"][variant] != len(wanted):
                raise ContractError(f"control source {source_id} syscall cardinality mismatch")
            for row, number in enumerate(wanted):
                if syscall_by_row.get((source_id, row)) != number:
                    raise ContractError(
                        f"control source {source_id} row {row} syscall mismatch"
                    )
        for index in range({5: 10, 6: 9, 7: 12}[variant]):
            if f"C{variant}M{index:02d}" not in member_ids:
                raise ContractError(f"selected control program {program_name} misses a message row")

        if variant == 5:
            candidate_sources = {
                "C5_ADOPTION_TUPLES", "C5_RECEIPT_TUPLES", "C5_PROC_OPEN_TUPLES",
                "C5_CLOSE_PROOF_TUPLES", "C5_SELF_STOP_TUPLES", "C5_POST_CONT_TUPLES",
            }
            callsites: dict[str, str] = {}
            for member in programs[program_name]["members"]:
                rule = rules[member["rule_id"]]
                for tuple_row in rule["tuples"]:
                    if variant not in tuple_row["variants"]:
                        continue
                    rows = control_rows_in_tuple(tuple_row, candidate_sources)
                    if not rows:
                        continue
                    if len(rule["tuples"]) != 1 or rule["callsite_id"] in callsites:
                        raise ContractError("candidate non-message operation reuses a callsite")
                    callsites[rule["callsite_id"]] = rule["id"]
            if len(callsites) != 73:
                raise ContractError("candidate non-message callsite inventory is not exact 73")

    pread_rows: set[int] = set()
    pread_callsites: set[str] = set()
    pread_lengths = (
        4096, 4096, 65536, 65536, 65536, 65536,
        65536, 65536, 65536, 65536, 4096,
    )
    pread_offsets = (
        0x10000000, 0x10002000,
        0x20000000, 0x20010000, 0x20020000,
        0x20030000, 0x20040000, 0x20050000,
        0x20060000, 0x20070000, 0x20080000,
    )
    for member in programs["C6_W2"]["members"]:
        rule = rules[member["rule_id"]]
        for tuple_row in rule["tuples"]:
            if 6 not in tuple_row["variants"]:
                continue
            rows = control_rows_in_tuple(tuple_row, {"C6_PROC_MEM_PREAD_TUPLES"})
            if not rows:
                continue
            if len(rows) != 1:
                raise ContractError("worker pread tuple spans multiple source rows")
            _, row = next(iter(rows))
            if (
                fixed_hex(rule["syscall_nr"], 8, "worker pread syscall") != 17
                or len(rule["tuples"]) != 1
                or row in pread_rows
                or rule["callsite_id"] in pread_callsites
                or not exact_literal_domain(tuple_row["args"][0], 201)
                or not exact_source_domain(
                    tuple_row["args"][1], "C6_PROC_MEM_PREAD_TUPLES", row, 1
                )
                or not exact_literal_domain(
                    tuple_row["args"][2], pread_lengths[row % 11]
                )
                or not exact_literal_domain(
                    tuple_row["args"][3], pread_offsets[row % 11]
                )
                or not exact_literal_domain(tuple_row["args"][4], 0)
                or not exact_literal_domain(tuple_row["args"][5], 0)
            ):
                raise ContractError(f"worker pread row {row} topology mismatch")
            pread_rows.add(row)
            pread_callsites.add(rule["callsite_id"])
    if pread_rows != set(range(22)) or len(pread_callsites) != 22:
        raise ContractError("worker pread inventory is not exact 22 unique rows/callsites")


def expected_identity(name: str) -> tuple[int, int, int, int]:
    if name.startswith("C"):
        variant = int(name[1])
        kind_name = name.split("_", 1)[1]
        kind = ("B0", "C1", "W2", "R2").index(kind_name)
    else:
        variant = 0
        kind_name = name
        kind = ("H0", "H1", "H2", "H3").index(kind_name) + 4
    terminals = 3 if name == "H3" else 2
    if name in ("C5_W2", "C6_R2", "C7_W2"):
        terminals = 1
    return variant, kind, CAPS[kind], terminals


def parse_object(name: str, raw: bytes) -> dict[str, Any]:
    if len(raw) < HEADER_BYTES or len(raw) > OBJECT_LIMIT or raw[:8] != MAGIC:
        raise ContractError(f"{name}: magic or object bound mismatch")
    abi, = struct.unpack_from("<H", raw, 8)
    kind = raw[10]
    variant = raw[11]
    header_bytes, total, count, tests, reloc_count, insn_offset, reloc_offset, cap, terminals = struct.unpack_from("<9I", raw, 12)
    want_variant, want_kind, want_cap, want_terminals = expected_identity(name)
    if (
        abi != ABI
        or kind != want_kind
        or variant != want_variant
        or header_bytes != HEADER_BYTES
        or total != len(raw)
        or insn_offset != HEADER_BYTES
        or reloc_offset != HEADER_BYTES + count * 8
        or total != reloc_offset + reloc_count * 32
        or cap != want_cap
        or count > cap
        or terminals != want_terminals
        or count != tests * 4 + terminals
        or reloc_count > tests
        or any(raw[240:256])
    ):
        raise ContractError(f"{name}: header arithmetic/identity mismatch")
    instruction_raw = raw[insn_offset:reloc_offset]
    relocation_raw = raw[reloc_offset:]
    if hashlib.sha256(instruction_raw).digest() != raw[176:208] or hashlib.sha256(relocation_raw).digest() != raw[208:240]:
        raise ContractError(f"{name}: table digest mismatch")
    instructions = [struct.unpack_from("<HBBI", instruction_raw, offset) for offset in range(0, len(instruction_raw), 8)]
    relocations: list[tuple[int, int, int, int, int, int, int]] = []
    targets: set[int] = set()
    prior_instruction_index = -1
    for index in range(reloc_count):
        offset = index * 32
        instruction_index, source, row, field, part, width, placeholder = struct.unpack_from("<IHHHBBI", relocation_raw, offset)
        if (
            any(relocation_raw[offset + 16 : offset + 32])
            or instruction_index >= tests * 4
            or instruction_index % 4 != 1
            or width != 4
            or part not in (0, 1, 2)
            or placeholder != (0xD3ADB33F ^ instruction_index)
            or instructions[instruction_index][3] != placeholder
            or instructions[instruction_index][0] not in (JEQ, JGT, JGE)
            or instruction_index in targets
            or instruction_index <= prior_instruction_index
        ):
            raise ContractError(f"{name}: relocation {index} mismatch")
        prior_instruction_index = instruction_index
        targets.add(instruction_index)
        relocations.append((instruction_index, source, row, field, part, width, placeholder))
    validate_topology(name, instructions, tests, terminals)
    return {
        "name": name,
        "raw": raw,
        "sha256": hashlib.sha256(raw).hexdigest(),
        "kind": kind,
        "variant": variant,
        "count": count,
        "tests": tests,
        "terminals": terminals,
        "schema_sha256": raw[48:80].hex(),
        "template_sha256": raw[80:112].hex(),
        "uapi_sha256": raw[112:144].hex(),
        "semantic_sha256": raw[144:176].hex(),
        "relocation_sha256": raw[208:240].hex(),
        "instructions": instructions,
        "relocations": relocations,
    }


def validate_topology(name: str, instructions: list[tuple[int, int, int, int]], tests: int, terminals: int) -> None:
    if terminals == 1:
        if tests != 0 or instructions != [(RET, 0, 0, KILL)]:
            raise ContractError(f"{name}: unused leaf is not one KILL")
        return
    terminal_start = tests * 4
    for node in range(tests):
        pc = node * 4
        load, compare, true_jump, false_jump = instructions[pc : pc + 4]
        if (
            load[0] != LD
            or load[1:3] != (0, 0)
            or not valid_load_offset(load[3])
            or compare[0] not in (JEQ, JGT, JGE)
            or compare[1:3] != (0, 1)
            or true_jump[:3] != (JA, 0, 0)
            or false_jump[:3] != (JA, 0, 0)
        ):
            raise ContractError(f"{name}: forbidden node shape at {node}")
        true_target = pc + 3 + true_jump[3]
        false_target = pc + 4 + false_jump[3]
        if not valid_target(true_target, pc, terminal_start, len(instructions)) or not valid_target(false_target, pc, terminal_start, len(instructions)):
            raise ContractError(f"{name}: invalid jump target at node {node}")
    wanted = [ALLOW, KILL] + ([EPERM] if terminals == 3 else [])
    for index, action in enumerate(wanted):
        if instructions[terminal_start + index] != (RET, 0, 0, action):
            raise ContractError(f"{name}: terminal order mismatch")
    reachable: set[int] = set()
    pending = [0]
    while pending:
        pc = pending.pop()
        if pc in reachable:
            continue
        reachable.add(pc)
        if pc < terminal_start:
            pending.append(pc + 3 + instructions[pc + 2][3])
            pending.append(pc + 4 + instructions[pc + 3][3])
    for node in range(tests):
        if node * 4 not in reachable:
            raise ContractError(f"{name}: unreachable node {node}")
    for index in range(terminals):
        if terminal_start + index not in reachable:
            raise ContractError(f"{name}: unreachable terminal {index}")


def valid_load_offset(offset: int) -> bool:
    return offset in (0, 4, 8, 12) or (16 <= offset <= 60 and offset % 4 == 0)


def valid_target(target: int, pc: int, terminal_start: int, count: int) -> bool:
    return pc + 3 < target < count and ((target < terminal_start and target % 4 == 0) or target >= terminal_start)


def load_objects(directory: Path) -> dict[str, dict[str, Any]]:
    descriptor = os.open(directory, os.O_RDONLY | os.O_CLOEXEC | os.O_NOFOLLOW | os.O_DIRECTORY)
    try:
        info = os.fstat(descriptor)
        if not stat.S_ISDIR(info.st_mode):
            raise ContractError("object-dir is not a real directory")
        entries = os.listdir(descriptor)
        wanted = {f"{name}.tscbpf2" for name in PROGRAM_NAMES}
        if len(entries) != 32 or set(entries) != wanted:
            raise ContractError("object-dir is not the exact 32-object inventory")
        objects: dict[str, dict[str, Any]] = {}
        for name in PROGRAM_NAMES:
            filename = f"{name}.tscbpf2"
            raw = read_regular_at(descriptor, filename, OBJECT_LIMIT, str(directory / filename))
            objects[name] = parse_object(name, raw)
        if set(os.listdir(descriptor)) != wanted:
            raise ContractError("object-dir changed during immutable snapshot")
    finally:
        os.close(descriptor)
    schema = {row["schema_sha256"] for row in objects.values()}
    template = {row["template_sha256"] for row in objects.values()}
    uapi = {row["uapi_sha256"] for row in objects.values()}
    if len(schema) != 1 or len(template) != 1 or len(uapi) != 1:
        raise ContractError("32-object schema/template/UAPI identity diverges")
    validate_path_cap(objects)
    return objects


def validate_path_cap(objects: dict[str, dict[str, Any]]) -> None:
    for variant in range(1, 8):
        counts = {kind: objects[f"C{variant}_{kind}"]["count"] for kind in ("B0", "C1", "W2", "R2")}
        if counts["B0"] + counts["C1"] + max(counts["W2"], counts["R2"]) + 8 > 32768:
            raise ContractError(f"C{variant} stacked path exceeds 32768")
    if sum(objects[kind]["count"] for kind in ("H0", "H1", "H2", "H3")) + 12 > 32768:
        raise ContractError("Host stacked path exceeds 32768")


def load_template(path: Path) -> tuple[dict[str, Any], bytes]:
    raw = read_regular(path, 524_288)
    value, canonical = canonical_json(raw, 524_288)
    exact_keys(
        value,
        ("schema", "abi", "target", "linux_uapi_sha256", "encoder", "default_action", "variants", "callsites", "sources", "rules", "programs"),
        "template",
    )
    if (
        value["schema"] != "tetra.seccomp.policy-template.v3"
        or value["abi"] != 3
        or value["target"] != "linux-x64"
        or value["encoder"] != "tetra.seccomp.symbolic-cbpf.v2"
        or value["default_action"] != "KILL_PROCESS"
        or value["variants"] != list(range(8))
    ):
        raise ContractError("template frozen root mismatch")
    validate_template(value)
    return value, canonical


def load_resolved(path: Path) -> dict[int, tuple[dict[str, Any], bytes]]:
    policies: dict[int, tuple[dict[str, Any], bytes]] = {}
    directory_descriptor: int | None = None
    try:
        directory_descriptor = os.open(
            path,
            os.O_RDONLY | os.O_CLOEXEC | os.O_NOFOLLOW | os.O_DIRECTORY,
        )
    except NotADirectoryError:
        directory_descriptor = None
    try:
        if directory_descriptor is not None:
            expected = {f"variant-{variant}.json" for variant in range(8)}
            if set(os.listdir(directory_descriptor)) != expected:
                raise ContractError("resolved directory is not exact variant-0..7 inventory")
            inputs = [
                (f"variant-{variant}.json", path / f"variant-{variant}.json")
                for variant in range(8)
            ]
        else:
            inputs = [(None, path)]
        for filename, current in inputs:
            raw = (
                read_regular_at(directory_descriptor, filename, 2_097_152, str(current))
                if directory_descriptor is not None and filename is not None
                else read_regular(current, 2_097_152)
            )
            value, canonical = canonical_json(raw, 2_097_152)
            exact_keys(value, ("schema", "abi", "target", "template_sha256", "variant", "role", "elf_set_sha256", "callsites", "sources", "programs"), "resolved policy")
            variant = value["variant"]
            if (
                value["schema"] != "tetra.seccomp.resolved-policy.v3"
                or value["abi"] != 3
                or value["target"] != "linux-x64"
                or not isinstance(variant, int)
                or not 0 <= variant <= 7
                or variant in policies
            ):
                raise ContractError("resolved policy frozen root/variant mismatch")
            fixed_hex(value["template_sha256"], 64, "resolved template_sha256")
            fixed_hex(value["elf_set_sha256"], 64, "resolved elf_set_sha256")
            policies[variant] = (value, canonical)
        if directory_descriptor is not None and set(os.listdir(directory_descriptor)) != expected:
            raise ContractError("resolved directory changed during immutable snapshot")
    finally:
        if directory_descriptor is not None:
            os.close(directory_descriptor)
    return policies


def validate_resolved_bindings(
    objects: dict[str, dict[str, Any]],
    policies: dict[int, tuple[dict[str, Any], bytes]],
) -> None:
    template_sha = next(iter(objects.values()))["template_sha256"]
    for variant, (policy, _) in policies.items():
        if policy["template_sha256"] != template_sha or len(policy["programs"]) != 4:
            raise ContractError(f"resolved variant {variant} template/program count mismatch")
        names = [f"C{variant}_{kind}" for kind in ("B0", "C1", "W2", "R2")] if variant else ["H0", "H1", "H2", "H3"]
        for name, program in zip(names, policy["programs"], strict=True):
            exact_keys(program, ("kind", "profile", "semantic_ir_sha256", "object_sha256"), f"{name} resolved program")
            if (
                program["kind"] != objects[name]["name"].split("_", 1)[-1]
                or program["profile"] != expected_profile(name)
                or program["semantic_ir_sha256"] != objects[name]["semantic_sha256"]
                or program["object_sha256"] != objects[name]["sha256"]
            ):
                raise ContractError(f"resolved program binding mismatch: {name}")
    control_elf_sets = {
        policies[variant][0]["elf_set_sha256"] for variant in (5, 6, 7) if variant in policies
    }
    if len(control_elf_sets) > 1:
        raise ContractError("resolved control roles do not share one final ELF set")


def expected_profile(name: str) -> str:
    if name == "H3":
        return "HOST_H3_THREE_TERMINAL"
    if name in ("C5_W2", "C6_R2", "C7_W2"):
        return "UNUSED_KILL_ONLY"
    return "NORMAL_TWO_TERMINAL"


def template_ordinals(template: dict[str, Any], policy: dict[str, Any]) -> tuple[list[int], list[list[list[int]]]]:
    variant = policy["variant"]
    programs = [row for row in template["programs"] if row["variant"] == variant]
    member_ids = {member["rule_id"] for program in programs for member in program["members"]}
    rules = {row["id"]: row for row in template["rules"]}
    selected_rules = [rules[rule_id] for rule_id in member_ids]
    roles = {row["role"] for row in selected_rules}
    if len(roles) != 1 or policy["role"] != next(iter(roles)):
        raise ContractError(f"resolved variant {variant} role mismatch")
    identifier(policy["role"], "resolved role")
    required_callsites = {row["callsite_id"] for row in selected_rules}
    source_definitions = {row["id"]: row for row in template["sources"]}
    required_sources = {
        source_id
        for source_id, row in source_definitions.items()
        if row["role"] == policy["role"] and row["cardinality_by_variant"][variant] > 0
    }
    callsite_map: dict[str, int] = {}
    post_ips: set[int] = set()
    elf_digests: set[str] = set()
    load_biases: set[str] = set()
    prior = ""
    for row in policy["callsites"]:
        exact_keys(row, ("id", "elf_sha256", "load_bias", "post_ip", "opcode"), "resolved callsite")
        row_id = identifier(row["id"], "resolved callsite id")
        post_ip = fixed_hex(row["post_ip"], 16, "callsite post_ip")
        if row_id in callsite_map or row_id <= prior or row["opcode"] != "0f05" or post_ip in post_ips:
            raise ContractError("resolved callsite duplicate/opcode mismatch")
        definition = next((current for current in template["callsites"] if current["id"] == row_id), None)
        if definition is None or definition["role"] != policy["role"]:
            raise ContractError("resolved callsite is absent or cross-role")
        fixed_hex(row["elf_sha256"], 64, "callsite elf_sha256")
        fixed_hex(row["load_bias"], 16, "callsite load_bias")
        elf_digests.add(row["elf_sha256"])
        load_biases.add(row["load_bias"])
        callsite_map[row_id] = post_ip
        post_ips.add(post_ip)
        prior = row_id
    if set(callsite_map) != required_callsites:
        raise ContractError("resolved callsite inventory is not exact")
    if len(elf_digests) != 1 or len(load_biases) != 1:
        raise ContractError("resolved callsites do not bind one exact ELF owner")
    callsites = [callsite_map.get(row["id"], 0) for row in template["callsites"]]
    source_map: dict[str, list[list[int]]] = {}
    prior = ""
    for source in policy["sources"]:
        exact_keys(source, ("id", "rows"), "resolved source")
        source_id = identifier(source["id"], "resolved source id")
        definition = source_definitions.get(source_id)
        if source_id in source_map or source_id <= prior or definition is None or definition["role"] != policy["role"]:
            raise ContractError("duplicate resolved source")
        if len(source["rows"]) != definition["cardinality_by_variant"][variant]:
            raise ContractError(f"resolved source cardinality mismatch: {source_id}")
        rows: list[list[int]] = []
        for row_index, row in enumerate(source["rows"]):
            if not isinstance(row, list) or len(row) != len(definition["fields"]):
                raise ContractError(f"resolved source field count mismatch: {source_id}[{row_index}]")
            decoded = [fixed_hex(value, 16, "resolved source value") for value in row]
            if any(
                field["width"] == 32 and decoded[field_index] > 0xFFFFFFFF
                for field_index, field in enumerate(definition["fields"])
            ):
                raise ContractError(f"resolved source u32 overflow: {source_id}[{row_index}]")
            rows.append(decoded)
        source_map[source_id] = rows
        prior = source_id
    if set(source_map) != required_sources:
        raise ContractError("resolved source inventory is not exact")
    validate_resolved_control_values(variant, source_map)
    sources = [source_map.get(row["id"], []) for row in template["sources"]]
    return callsites, sources


def validate_resolved_control_values(
    variant: int, sources: dict[str, list[list[int]]]
) -> None:
    if variant not in (5, 6, 7):
        return
    message_rows = sources[f"C{variant}_TERMINAL_MSG_TUPLES"]
    wanted_count = {5: 10, 6: 9, 7: 12}[variant]
    if len(message_rows) != wanted_count or any(len(row) != 3 for row in message_rows):
        raise ContractError(f"resolved C{variant} message inventory mismatch")
    wanted_fds = {
        5: (3, 3, 3, 3, 3, 3, 3, 196, 196, 196),
        6: (3, 3, 3, 199, 199, 199, 199, 3, 3),
    }
    wanted_flags = {
        5: (0, 0, 0x40000000, 0, 0, 0, 0, 0, 0, 0),
        6: (0x40000000, 0, 0, 0x40000000, 0, 0, 0, 0, 0),
        7: (0x40000000, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0),
    }[variant]
    message_pointer = message_rows[0][1]
    for index, row in enumerate(message_rows):
        if variant != 7 and row[0] != wanted_fds[variant][index]:
            raise ContractError(f"resolved C{variant} message fd mismatch at row {index}")
        if row[1] != message_pointer or row[2] != wanted_flags[index]:
            raise ContractError(f"resolved C{variant} message pointer/flag mismatch at row {index}")
    if (
        message_pointer < 2320
        or (message_pointer - 2320) % 4096
        or message_pointer > 0xFFFFFFFFFFFFFFFF - 56
    ):
        raise ContractError(f"resolved C{variant} terminal msghdr is not base+2320")
    if variant == 7:
        candidate_fd = message_rows[0][0]
        worker_fd = message_rows[4][0]
        if candidate_fd == worker_fd:
            raise ContractError("resolved C7 peer descriptors alias")
        if any(message_rows[index][0] != candidate_fd for index in (1, 2, 3, 7, 8, 9)):
            raise ContractError("resolved C7 candidate message fd topology mismatch")
        if any(message_rows[index][0] != worker_fd for index in (5, 6, 10, 11)):
            raise ContractError("resolved C7 worker message fd topology mismatch")
    if variant == 6:
        validate_resolved_worker_preads(sources["C6_PROC_MEM_PREAD_TUPLES"])


def validate_resolved_worker_preads(rows: list[list[int]]) -> None:
    wanted_lengths = (4096, 4096, 65536, 65536, 65536, 65536, 65536, 65536, 65536, 65536, 4096)
    if len(rows) != 22:
        raise ContractError("resolved worker pread inventory is not 22 rows")
    intervals: list[tuple[int, int]] = []
    total = 0
    for index, row in enumerate(rows):
        length = wanted_lengths[index % 11]
        if len(row) != 4 or row[0] != 201 or row[2] != length:
            raise ContractError(f"resolved worker pread fd/length mismatch at row {index}")
        if row[1] > 0xFFFFFFFFFFFFFFFF - length:
            raise ContractError(f"resolved worker pread buffer overflow at row {index}")
        intervals.append((row[1], row[1] + length))
        total += length
    if total != 1_073_152:
        raise ContractError("resolved worker pread byte total mismatch")
    for pass_index in range(2):
        base = pass_index * 11
        plan_base = rows[base + 2][3]
        if any(
            rows[base + 2 + chunk][3] != plan_base + chunk * 65536
            for chunk in range(8)
        ) or rows[base + 10][3] != plan_base + 524288:
            raise ContractError(f"resolved worker pread PlanV5 offsets mismatch in pass {pass_index}")
    if any(rows[index][3] != rows[index + 11][3] for index in range(11)):
        raise ContractError("resolved worker pread pass offsets diverge")
    intervals.sort()
    if any(right[0] < left[1] for left, right in zip(intervals, intervals[1:])):
        raise ContractError("resolved worker pread destination buffers overlap")


def materialize(obj: dict[str, Any], callsites: list[int], sources: list[list[list[int]]]) -> bytes:
    instructions = [list(row) for row in obj["instructions"]]
    for instruction_index, source, row, field, part, width, placeholder in obj["relocations"]:
        if source >= CALLSITE_BASE:
            index = source - CALLSITE_BASE
            if index >= len(callsites) or row != 0 or field != 0:
                raise ContractError(f"{obj['name']}: callsite relocation ordinal mismatch")
            value = callsites[index]
        else:
            if source >= len(sources) or row >= len(sources[source]) or field >= len(sources[source][row]):
                raise ContractError(f"{obj['name']}: source relocation ordinal mismatch")
            value = sources[source][row][field]
        if instructions[instruction_index][3] != placeholder:
            raise ContractError(f"{obj['name']}: changed placeholder")
        if part == 0:
            immediate = value & 0xFFFFFFFF
        elif part == 1:
            immediate = (value >> 32) & 0xFFFFFFFF
        elif part == 2:
            if value > 0xFFFFFFFF:
                raise ContractError(f"{obj['name']}: FULL32 value overflow")
            immediate = value
        else:
            raise ContractError("unknown relocation part")
        instructions[instruction_index][3] = immediate
    raw = b"".join(struct.pack("<HBBI", *row) for row in instructions)
    validate_topology(obj["name"], [tuple(row) for row in instructions], obj["tests"], obj["terminals"])
    return raw


def seccomp_word(data: tuple[int, int, int, tuple[int, ...]], offset: int) -> int:
    nr, arch, ip, args = data
    if offset == 0:
        return nr & 0xFFFFFFFF
    if offset == 4:
        return arch & 0xFFFFFFFF
    if offset == 8:
        return ip & 0xFFFFFFFF
    if offset == 12:
        return (ip >> 32) & 0xFFFFFFFF
    if 16 <= offset <= 60 and offset % 4 == 0:
        argument = (offset - 16) // 8
        value = args[argument]
        return (value >> 32) & 0xFFFFFFFF if (offset - 16) % 8 else value & 0xFFFFFFFF
    raise ContractError(f"invalid seccomp_data offset {offset}")


def interpret(program: bytes, data: tuple[int, int, int, tuple[int, ...]]) -> int:
    instructions = [struct.unpack_from("<HBBI", program, offset) for offset in range(0, len(program), 8)]
    return interpret_instructions(instructions, data)


def make_interpreter(program: bytes):
    instructions = [struct.unpack_from("<HBBI", program, offset) for offset in range(0, len(program), 8)]
    return lambda data: interpret_instructions(instructions, data)


def interpret_instructions(
    instructions: list[tuple[int, int, int, int]],
    data: tuple[int, int, int, tuple[int, ...]],
) -> int:
    pc = 0
    accumulator = 0
    for _ in range(len(instructions) + 1):
        code, jt, jf, immediate = instructions[pc]
        if code == LD:
            accumulator = seccomp_word(data, immediate)
            pc += 1
        elif code in (JEQ, JGT, JGE):
            matched = accumulator == immediate if code == JEQ else accumulator > immediate if code == JGT else accumulator >= immediate
            pc += (jt if matched else jf) + 1
        elif code == JA:
            pc += immediate + 1
        elif code == RET:
            return immediate
        else:
            raise ContractError(f"forbidden opcode {code:#x}")
        if not 0 <= pc < len(instructions):
            raise ContractError("interpreter escaped program")
    raise ContractError("interpreter did not terminate")


def scalar_value(scalar: dict[str, Any], source_values: dict[str, list[list[int]]]) -> int:
    if scalar["kind"] == "LITERAL":
        return fixed_hex(scalar["value"], 16, "literal")
    if scalar["kind"] == "SOURCE":
        try:
            return source_values[scalar["source_id"]][scalar["row_ordinal"]][scalar["field_ordinal"]]
        except (KeyError, IndexError, TypeError) as error:
            raise ContractError("source scalar ordinal mismatch") from error
    raise ContractError("unknown scalar kind")


def domain_matches(domain: dict[str, Any], value: int, sources: dict[str, list[list[int]]]) -> bool:
    if domain["kind"] == "EXACT":
        return value == scalar_value(domain["value"], sources)
    if domain["kind"] == "UNSIGNED_RANGE":
        return scalar_value(domain["lo"], sources) <= value <= scalar_value(domain["hi"], sources)
    if domain["kind"] == "UNSIGNED_SET":
        return value in [scalar_value(item, sources) for item in domain["values"]]
    raise ContractError("unknown domain kind")


def policy_evaluate(
    template: dict[str, Any],
    policy: dict[str, Any],
    program_name: str,
    data: tuple[int, int, int, tuple[int, ...]],
) -> int:
    return make_policy_evaluator(template, policy, program_name)(data)


def make_policy_evaluator(
    template: dict[str, Any], policy: dict[str, Any], program_name: str
):
    callsites = {row["id"]: fixed_hex(row["post_ip"], 16, "post_ip") for row in policy["callsites"]}
    sources = {
        row["id"]: [[fixed_hex(value, 16, "source") for value in fields] for fields in row["rows"]]
        for row in policy["sources"]
    }
    programs = {program_id(row["variant"], row["kind"]): row for row in template["programs"]}
    members = {row["rule_id"]: row["action"] for row in programs[program_name]["members"]}
    rules = []
    for rule in sorted((row for row in template["rules"] if row["id"] in members), key=lambda row: row["id"]):
        tuples = [
            row
            for row in sorted(rule["tuples"], key=canonical_encode)
            if policy["variant"] in row["variants"]
        ]
        rules.append((fixed_hex(rule["syscall_nr"], 8, "syscall_nr"), callsites.get(rule["callsite_id"]), tuples, members[rule["id"]]))

    def evaluate(data: tuple[int, int, int, tuple[int, ...]]) -> int:
        nr, arch, ip, args = data
        if arch != AUDIT_ARCH_X86_64 or nr >= X32_BIT:
            return KILL
        for rule_number, rule_ip, tuples, action in rules:
            if rule_number != nr or rule_ip != ip:
                continue
            for row in tuples:
                if all(domain_matches(domain, argument, sources) for domain, argument in zip(row["args"], args, strict=True)):
                    return EPERM if action == "DENY_EPERM" else ALLOW
        return KILL

    return evaluate


def policy_evaluate_slow_reference(
    template: dict[str, Any],
    policy: dict[str, Any],
    program_name: str,
    data: tuple[int, int, int, tuple[int, ...]],
) -> int:
    nr, arch, ip, args = data
    if arch != AUDIT_ARCH_X86_64 or nr >= X32_BIT:
        return KILL
    callsites = {row["id"]: fixed_hex(row["post_ip"], 16, "post_ip") for row in policy["callsites"]}
    sources = {
        row["id"]: [[fixed_hex(value, 16, "source") for value in fields] for fields in row["rows"]]
        for row in policy["sources"]
    }
    programs = {program_id(row["variant"], row["kind"]): row for row in template["programs"]}
    members = {row["rule_id"]: row["action"] for row in programs[program_name]["members"]}
    rules = sorted((row for row in template["rules"] if row["id"] in members), key=lambda row: row["id"])
    for rule in rules:
        if fixed_hex(rule["syscall_nr"], 8, "syscall_nr") != nr or callsites.get(rule["callsite_id"]) != ip:
            continue
        tuples = sorted(rule["tuples"], key=canonical_encode)
        for row in tuples:
            if policy["variant"] not in row["variants"]:
                continue
            if all(domain_matches(domain, argument, sources) for domain, argument in zip(row["args"], args, strict=True)):
                return EPERM if members[rule["id"]] == "DENY_EPERM" else ALLOW
    return KILL


def program_id(variant: int, kind: str) -> str:
    return kind if variant == 0 else f"C{variant}_{kind}"


def semantic_campaign(
    objects: dict[str, dict[str, Any]],
    policies: dict[int, tuple[dict[str, Any], bytes]],
    template: dict[str, Any],
    records_per_program: int,
) -> dict[str, Any]:
    materialized: dict[str, bytes] = {}
    roots: list[bytes] = []
    slot_roots: list[bytes] = []
    projected_roots: list[bytes] = []
    differential_roots: list[bytes] = []
    for variant, (policy, policy_raw) in policies.items():
        callsites, sources = template_ordinals(template, policy)
        names = [f"C{variant}_{kind}" for kind in ("B0", "C1", "W2", "R2")] if variant else ["H0", "H1", "H2", "H3"]
        for name in names:
            program = materialize(objects[name], callsites, sources)
            materialized[name] = program
            roots.append(hashlib.sha256(program).digest())
            slot_roots.append(hashlib.sha256(program + bytes(65_536 - len(program))).digest())
            decoded = make_interpreter(program)
            expected = make_policy_evaluator(template, policy, name)
            every_declared_tuple(template, policy, name, decoded, expected)
            projected_roots.append(projected_exhaustive(name, decoded, expected))
            differential_roots.append(
                deterministic_differential(
                    name, decoded, expected, policy_raw, records_per_program
                )
            )
    return {
        "materialized_program_count": len(materialized),
        "materialized_root": hashlib.sha256(b"tetra.seccomp.oracle.materialized.v2\0" + b"".join(roots)).hexdigest(),
        "slot_tail_root": hashlib.sha256(b"tetra.seccomp.oracle.slot-tail.v2\0" + b"".join(slot_roots)).hexdigest(),
        "exhaustive_projected_rows_per_program": 65_536,
        "exhaustive_projected_root": hashlib.sha256(b"tetra.seccomp.oracle.projected.v2\0" + b"".join(projected_roots)).hexdigest(),
        "differential_records_per_program": records_per_program,
        "differential_root": hashlib.sha256(b"tetra.seccomp.oracle.differential.v2\0" + b"".join(differential_roots)).hexdigest(),
    }


def every_declared_tuple(template: dict[str, Any], policy: dict[str, Any], name: str, decoded, expected) -> None:
    program_row = next(row for row in template["programs"] if program_id(row["variant"], row["kind"]) == name)
    members = {row["rule_id"] for row in program_row["members"]}
    callsites = {row["id"]: fixed_hex(row["post_ip"], 16, "post_ip") for row in policy["callsites"]}
    sources = {
        row["id"]: [[fixed_hex(value, 16, "source") for value in fields] for fields in row["rows"]]
        for row in policy["sources"]
    }
    for rule in template["rules"]:
        if rule["id"] not in members or rule["callsite_id"] not in callsites:
            continue
        nr = fixed_hex(rule["syscall_nr"], 8, "syscall_nr")
        for row in rule["tuples"]:
            if policy["variant"] not in row["variants"]:
                continue
            args: list[int] = []
            for domain in row["args"]:
                if domain["kind"] == "EXACT":
                    args.append(scalar_value(domain["value"], sources))
                elif domain["kind"] == "UNSIGNED_RANGE":
                    args.append(scalar_value(domain["lo"], sources))
                else:
                    args.append(scalar_value(domain["values"][0], sources))
            data = (nr, AUDIT_ARCH_X86_64, callsites[rule["callsite_id"]], tuple(args))
            actual_result = decoded(data)
            expected_result = expected(data)
            if actual_result != expected_result:
                raise ContractError(f"{name}: declared tuple semantic mismatch")
            mutations = [
                (nr ^ 1, AUDIT_ARCH_X86_64, data[2], data[3]),
                (nr, 0, data[2], data[3]),
                (nr, AUDIT_ARCH_X86_64, data[2] ^ 1, data[3]),
                (nr, AUDIT_ARCH_X86_64, data[2] ^ (1 << 32), data[3]),
            ]
            for argument in range(6):
                domain = row["args"][argument]
                for value in domain_representatives(domain, sources):
                    changed = list(args)
                    changed[argument] = value
                    mutations.append((nr, AUDIT_ARCH_X86_64, data[2], tuple(changed)))
                    if value > 0:
                        adjacent = list(changed)
                        adjacent[argument] = value - 1
                        mutations.append((nr, AUDIT_ARCH_X86_64, data[2], tuple(adjacent)))
                    if value < 0xFFFFFFFFFFFFFFFF:
                        adjacent = list(changed)
                        adjacent[argument] = value + 1
                        mutations.append((nr, AUDIT_ARCH_X86_64, data[2], tuple(adjacent)))
            for mutation in mutations:
                if decoded(mutation) != expected(mutation):
                    raise ContractError(f"{name}: tuple mutation semantic mismatch")


def domain_representatives(domain: dict[str, Any], sources: dict[str, list[list[int]]]) -> list[int]:
    if domain["kind"] == "EXACT":
        return [scalar_value(domain["value"], sources)]
    if domain["kind"] == "UNSIGNED_RANGE":
        lo = scalar_value(domain["lo"], sources)
        hi = scalar_value(domain["hi"], sources)
        return [lo] if lo == hi else [lo, hi]
    if domain["kind"] == "UNSIGNED_SET":
        return [scalar_value(value, sources) for value in domain["values"]]
    raise ContractError("unknown domain kind")


def projected_exhaustive(name: str, decoded, expected) -> bytes:
    digest = hashlib.sha256()
    digest.update(b"tetra.seccomp.projected-model.v2\0")
    digest.update(name.encode("ascii"))
    for value in range(65_536):
        args = (
            value,
            (value << 32) | value,
            value ^ 0xFFFF,
            value << 16,
            (value * 0x9E37) & 0xFFFFFFFFFFFFFFFF,
            (~value) & 0xFFFFFFFFFFFFFFFF,
        )
        data = (
            value,
            AUDIT_ARCH_X86_64 if value & 1 else 0,
            (value << 48) | (value << 16) | value,
            args,
        )
        actual = decoded(data)
        wanted = expected(data)
        if actual != wanted:
            raise ContractError(f"{name}: projected exhaustive mismatch at {value}")
        digest.update(struct.pack(">II", actual, wanted))
    return digest.digest()


def deterministic_differential(
    name: str,
    decoded,
    expected,
    policy_raw: bytes,
    records: int,
) -> bytes:
    policy_sha = hashlib.sha256(policy_raw).digest()
    seed = int.from_bytes(hashlib.sha256(b"tetra.seccomp.diff.v2\0" + policy_sha).digest()[:8], "big")
    state = seed or 1
    digest = hashlib.sha256()
    digest.update(b"tetra.seccomp.differential-program.v2\0")
    digest.update(name.encode("ascii"))
    digest.update(policy_sha)
    digest.update(struct.pack(">I", records))

    def next_u64() -> int:
        nonlocal state
        state ^= (state << 13) & 0xFFFFFFFFFFFFFFFF
        state ^= state >> 7
        state ^= (state << 17) & 0xFFFFFFFFFFFFFFFF
        state &= 0xFFFFFFFFFFFFFFFF
        return state

    for index in range(records):
        nr = next_u64() & 0xFFFFFFFF
        arch = AUDIT_ARCH_X86_64 if index & 1 else next_u64() & 0xFFFFFFFF
        ip = next_u64()
        args = tuple(next_u64() for _ in range(6))
        if index < len(MANDATORY_U64) * 6:
            argument = index // len(MANDATORY_U64)
            vector = index % len(MANDATORY_U64)
            mutable = list(args)
            mutable[argument] = MANDATORY_U64[vector]
            args = tuple(mutable)
        data = (nr, arch, ip, args)
        actual = decoded(data)
        wanted = expected(data)
        if actual != wanted:
            raise ContractError(f"{name}: deterministic differential mismatch at {index}")
        digest.update(struct.pack(">II", actual, wanted))
    return digest.digest()


def structural_root(objects: dict[str, dict[str, Any]]) -> str:
    digest = hashlib.sha256()
    digest.update(b"tetra.seccomp.oracle.structural.v2\0")
    for name in PROGRAM_NAMES:
        row = objects[name]
        digest.update(bytes((row["variant"], row["kind"], row["terminals"], 0)))
        digest.update(struct.pack(">I", row["count"]))
        digest.update(bytes.fromhex(row["semantic_sha256"]))
        digest.update(bytes.fromhex(row["relocation_sha256"]))
        digest.update(bytes.fromhex(row["sha256"]))
    return digest.hexdigest()


def write_atomic(path: Path, raw: bytes) -> None:
    if path.exists() or path.is_symlink():
        raise ContractError(f"output already exists: {path}")
    path.parent.mkdir(parents=True, exist_ok=True)
    descriptor, temporary = tempfile.mkstemp(prefix=".seccomp-final-stage-", dir=path.parent)
    try:
        with os.fdopen(descriptor, "wb", closefd=True) as output:
            output.write(raw)
            output.flush()
            os.fsync(output.fileno())
        try:
            os.link(temporary, path, follow_symlinks=False)
        except FileExistsError as error:
            raise ContractError(f"output already exists: {path}") from error
        os.unlink(temporary)
        directory = os.open(path.parent, os.O_RDONLY | os.O_CLOEXEC | os.O_DIRECTORY | os.O_NOFOLLOW)
        try:
            os.fsync(directory)
        finally:
            os.close(directory)
    finally:
        try:
            os.unlink(temporary)
        except FileNotFoundError:
            pass


def sha256_text(value: Any, where: str) -> str:
    fixed_hex(value, 64, where)
    return value


def validate_production_receipt(receipt: dict[str, Any]) -> dict[str, dict[str, Any]]:
    exact_keys(
        receipt,
        (
            "schema", "abi", "decision", "target", "git_head", "git_tree_state",
            "git_status_sha256", "schema_sha256", "policy_template_sha256",
            "linux_uapi_sha256", "compiler_source_sha256", "compiler_executable_sha256",
            "oracle_source_sha256", "oracle_executable_sha256", "compiler_projection_sha256",
            "object_inventory_sha256", "semantic_ir_inventory_sha256", "control_source_sha256",
            "subset_proof_sha256", "role_disjointness_proof_sha256", "program_count", "programs",
            "selected_programs", "evidence_mode", "residual_nonclaims", "status",
            "resolved_policy_sha256", "program_bundle_sha256", "independent_oracle_sha256",
            "structural_proof_sha256", "semantic_proof_sha256", "slot_tail_proof_sha256",
            "exhaustive_projected_proof_sha256", "differential_proof_sha256",
            "mutation_proof_sha256", "mutation_count", "exhaustive_projected_rows_per_program",
            "differential_records_per_program", "callsite_manifest_sha256", "final_elf_set_sha256",
            "installed_program_sha256", "kernel_receipt_sha256", "negative_campaign_sha256",
            "kernel_installation_count",
        ),
        "production compiler receipt",
    )
    if (
        receipt["schema"] != "tetra.seccomp.compiler-contract.v2"
        or receipt["abi"] != 2
        or receipt["decision"] != "ADR-SECCOMP-COMPILER-V2"
        or receipt["target"] != "linux-x64"
        or receipt["status"] != "PASS"
        or receipt["evidence_mode"] != "REAL_PINNED_KERNEL"
        or receipt["git_tree_state"] != "CLEAN"
        or receipt["program_count"] != 32
        or receipt["kernel_installation_count"] != 32
        or receipt["exhaustive_projected_rows_per_program"] != 65_536
        or receipt["differential_records_per_program"] != 1_048_576
        or not isinstance(receipt["mutation_count"], int)
        or receipt["mutation_count"] < 1
    ):
        raise ContractError("production compiler receipt status/campaign mismatch")
    if (
        not isinstance(receipt["git_head"], str)
        or len(receipt["git_head"]) != 40
        or receipt["git_head"].lower() != receipt["git_head"]
    ):
        raise ContractError("production compiler receipt Git HEAD mismatch")
    try:
        bytes.fromhex(receipt["git_head"])
    except ValueError as error:
        raise ContractError("production compiler receipt Git HEAD is not hexadecimal") from error
    digest_fields = (
        "git_status_sha256", "schema_sha256", "policy_template_sha256", "linux_uapi_sha256",
        "compiler_source_sha256", "compiler_executable_sha256", "oracle_source_sha256",
        "oracle_executable_sha256", "compiler_projection_sha256", "object_inventory_sha256",
        "semantic_ir_inventory_sha256", "subset_proof_sha256", "role_disjointness_proof_sha256",
        "program_bundle_sha256", "independent_oracle_sha256", "structural_proof_sha256",
        "semantic_proof_sha256", "slot_tail_proof_sha256", "exhaustive_projected_proof_sha256",
        "differential_proof_sha256", "mutation_proof_sha256", "callsite_manifest_sha256",
        "final_elf_set_sha256", "kernel_receipt_sha256", "negative_campaign_sha256",
    )
    for field in digest_fields:
        sha256_text(receipt[field], "production receipt " + field)
    exact_keys(receipt["control_source_sha256"], ("C5", "C6", "C7"), "control source roots")
    for role, value in receipt["control_source_sha256"].items():
        sha256_text(value, f"control source root {role}")
    nonclaims = array_value(receipt["residual_nonclaims"], 1, 32, "residual_nonclaims")
    for index, nonclaim in enumerate(nonclaims):
        identifier(nonclaim, f"residual_nonclaims[{index}]")
    if nonclaims != ["NO_PRODUCT_IMAGE_CLAIM"]:
        raise ContractError("production receipt retains an unresolved proof nonclaim")
    if receipt["selected_programs"] != ["C5_R2", "C6_W2", "C7_R2"]:
        raise ContractError("production receipt selected program inventory mismatch")
    resolved_roots = array_value(receipt["resolved_policy_sha256"], 3, 3, "resolved_policy_sha256")
    installed_roots = array_value(receipt["installed_program_sha256"], 3, 3, "installed_program_sha256")
    for index, value in enumerate(resolved_roots):
        sha256_text(value, f"resolved_policy_sha256[{index}]")
    for index, value in enumerate(installed_roots):
        sha256_text(value, f"installed_program_sha256[{index}]")

    programs_raw = array_value(receipt["programs"], 32, 32, "receipt programs")
    programs: dict[str, dict[str, Any]] = {}
    bundle = hashlib.sha256()
    bundle.update(b"tetra.seccomp.program-bundle.v2\0")
    for field in (
        "schema_sha256", "policy_template_sha256", "compiler_executable_sha256",
        "oracle_executable_sha256", "linux_uapi_sha256",
    ):
        bundle.update(bytes.fromhex(receipt[field]))
    bundle.update(struct.pack(">I", 32))
    profile_codes = {
        "NORMAL_TWO_TERMINAL": 0,
        "HOST_H3_THREE_TERMINAL": 1,
        "UNUSED_KILL_ONLY": 2,
    }
    for index, row in enumerate(programs_raw):
        exact_keys(
            row,
            (
                "name", "variant", "kind", "profile", "terminal_count", "instruction_count",
                "relocation_count", "semantic_ir_sha256", "relocation_table_sha256",
                "object_sha256", "final_program_sha256",
            ),
            f"receipt programs[{index}]",
        )
        name = PROGRAM_NAMES[index]
        want_variant, want_kind, want_cap, want_terminals = expected_identity(name)
        kind = KINDS[want_kind]
        if (
            row["name"] != name
            or row["variant"] != want_variant
            or row["kind"] != kind
            or row["profile"] != expected_profile(name)
            or row["terminal_count"] != want_terminals
            or not isinstance(row["instruction_count"], int)
            or not want_terminals <= row["instruction_count"] <= want_cap
            or not isinstance(row["relocation_count"], int)
            or not 0 <= row["relocation_count"] <= (
                row["instruction_count"] - row["terminal_count"]
            ) // 4
        ):
            raise ContractError(f"production receipt program identity mismatch: {name}")
        for field in (
            "semantic_ir_sha256", "relocation_table_sha256", "object_sha256", "final_program_sha256"
        ):
            sha256_text(row[field], f"{name} {field}")
        programs[name] = row
        bundle.update(bytes((want_kind, want_variant, profile_codes[row["profile"]], want_terminals)))
        bundle.update(struct.pack(">I", row["instruction_count"]))
        bundle.update(bytes.fromhex(row["semantic_ir_sha256"]))
        bundle.update(bytes.fromhex(row["relocation_table_sha256"]))
        bundle.update(bytes.fromhex(row["final_program_sha256"]))
    if bundle.hexdigest() != receipt["program_bundle_sha256"]:
        raise ContractError("production receipt program-bundle root mismatch")
    selected_final = [programs[name]["final_program_sha256"] for name in receipt["selected_programs"]]
    if installed_roots != selected_final:
        raise ContractError("installed program roots do not match selected final bytes")
    return programs


def validate_production_policy(
    policy: dict[str, Any],
    expected_role: str,
    expected_variant: int,
    receipt: dict[str, Any],
    receipt_programs: dict[str, dict[str, Any]],
) -> None:
    exact_keys(
        policy,
        ("schema", "abi", "target", "template_sha256", "variant", "role", "elf_set_sha256", "callsites", "sources", "programs"),
        "production resolved policy",
    )
    if (
        policy["schema"] != "tetra.seccomp.resolved-policy.v3"
        or policy["abi"] != 3
        or policy["target"] != "linux-x64"
        or policy["role"] != expected_role
        or policy["variant"] != expected_variant
        or policy["template_sha256"] != receipt["policy_template_sha256"]
        or policy["elf_set_sha256"] != receipt["final_elf_set_sha256"]
    ):
        raise ContractError("production resolved role/root binding mismatch")

    callsites = array_value(policy["callsites"], 1, 272, "production callsites")
    callsite_ids: set[str] = set()
    post_ips: set[int] = set()
    elf_digests: set[str] = set()
    load_biases: set[str] = set()
    prior = ""
    for index, row in enumerate(callsites):
        exact_keys(row, ("id", "elf_sha256", "load_bias", "post_ip", "opcode"), f"production callsites[{index}]")
        row_id = identifier(row["id"], f"production callsites[{index}].id")
        post_ip = fixed_hex(row["post_ip"], 16, f"production callsites[{index}].post_ip")
        sha256_text(row["elf_sha256"], f"production callsites[{index}].elf_sha256")
        fixed_hex(row["load_bias"], 16, f"production callsites[{index}].load_bias")
        if row_id <= prior or row_id in callsite_ids or post_ip in post_ips or row["opcode"] != "0f05":
            raise ContractError("production callsite order/identity mismatch")
        prior = row_id
        callsite_ids.add(row_id)
        post_ips.add(post_ip)
        elf_digests.add(row["elf_sha256"])
        load_biases.add(row["load_bias"])
    if len(elf_digests) != 1 or len(load_biases) != 1:
        raise ContractError("production policy callsites do not bind one ELF owner")
    required_message_callsites = {
        f"C{expected_variant}M{index:02d}"
        for index in range({5: 10, 6: 9, 7: 12}[expected_variant])
    }
    if not required_message_callsites.issubset(callsite_ids):
        raise ContractError("production policy misses a frozen message callsite")

    required_sources = {
        5: {
            "C5_TERMINAL_MSG_TUPLES": 10, "C5_ADOPTION_TUPLES": 9,
            "C5_RECEIPT_TUPLES": 7, "C5_PROC_OPEN_TUPLES": 33,
            "C5_CLOSE_PROOF_TUPLES": 16, "C5_SELF_STOP_TUPLES": 3,
            "C5_POST_CONT_TUPLES": 5,
        },
        6: {
            "C6_TERMINAL_MSG_TUPLES": 9, "C6_BOOTSTRAP_FD_AUDIT_TUPLES": 24,
            "C6_PROC_ADOPTION_AUDIT_TUPLES": 28, "C6_RECEIPT_READ_TUPLES": 2,
            "C6_PROC_METADATA_READ_TUPLES": 5, "C6_PROC_MEM_PREAD_TUPLES": 22,
            "C6_RESULT_WRITE_SEAL_TUPLES": 10, "C6_CLOSE_EXIT_TUPLES": 29,
        },
        7: {
            "C7_TERMINAL_MSG_TUPLES": 12, "C7_CHILD_LAUNCH_TUPLES": 18,
            "C7_TRACE_DEADLINE_TUPLES": 5, "C7_POST_READY_OBJECT_TUPLES": 39,
            "C7_RECEIPT_READBACK_FSTAT_TUPLES": 2,
            "C7_RECEIPT_READBACK_PREAD64_TUPLES": 1,
            "C7_RECEIPT_READBACK_FCNTL_TUPLES": 3,
            "C7_STOP_CONT_REAP_TUPLES": 11,
            "C7_RESULT_VERIFY_CLOSE_TUPLES": 35,
        },
    }[expected_variant]
    source_rows: dict[str, list[list[int]]] = {}
    prior = ""
    for index, source in enumerate(array_value(policy["sources"], len(required_sources), len(required_sources), "production sources")):
        exact_keys(source, ("id", "rows"), f"production sources[{index}]")
        source_id = identifier(source["id"], f"production sources[{index}].id")
        if source_id <= prior or source_id in source_rows or source_id not in required_sources:
            raise ContractError("production source order/identity mismatch")
        prior = source_id
        rows = array_value(source["rows"], 1, 2048, f"production source {source_id}")
        expected_count = required_sources[source_id]
        if expected_count is not None and len(rows) != expected_count:
            raise ContractError(f"production source {source_id} cardinality mismatch")
        decoded_rows: list[list[int]] = []
        for row_index, row in enumerate(rows):
            fields = array_value(row, 1, 64, f"production source {source_id}[{row_index}]")
            decoded_rows.append([
                fixed_hex(value, 16, f"production source {source_id}[{row_index}][{field_index}]")
                for field_index, value in enumerate(fields)
            ])
        source_rows[source_id] = decoded_rows
    if set(source_rows) != set(required_sources):
        raise ContractError("production source inventory mismatch")
    validate_resolved_control_values(expected_variant, source_rows)

    kinds = ("B0", "C1", "W2", "R2")
    programs = array_value(policy["programs"], 4, 4, "production resolved programs")
    for index, (kind, row) in enumerate(zip(kinds, programs, strict=True)):
        exact_keys(row, ("kind", "profile", "semantic_ir_sha256", "object_sha256"), f"production resolved programs[{index}]")
        name = f"C{expected_variant}_{kind}"
        receipt_row = receipt_programs[name]
        if (
            row["kind"] != kind
            or row["profile"] != receipt_row["profile"]
            or row["semantic_ir_sha256"] != receipt_row["semantic_ir_sha256"]
            or row["object_sha256"] != receipt_row["object_sha256"]
        ):
            raise ContractError(f"production resolved program binding mismatch: {name}")


def production_final(options: argparse.Namespace) -> dict[str, Any]:
    receipt_raw = read_regular(options.compiler_receipt, 2_097_152)
    receipt, _ = canonical_json(receipt_raw, 2_097_152)
    receipt_programs = validate_production_receipt(receipt)
    policies = []
    roots = []
    for expected_role, expected_variant, current in (
        ("CANDIDATE", 5, options.candidate),
        ("WORKER", 6, options.worker),
        ("CONTROLLER", 7, options.controller),
    ):
        raw = read_regular(current, 2_097_152)
        policy, _ = canonical_json(raw, 2_097_152)
        validate_production_policy(policy, expected_role, expected_variant, receipt, receipt_programs)
        policies.append(policy)
        roots.append(hashlib.sha256(raw).hexdigest())
    if roots != receipt["resolved_policy_sha256"]:
        raise ContractError("production resolved-policy roots do not match the compiler receipt")
    if len({policy["elf_set_sha256"] for policy in policies}) != 1:
        raise ContractError("production resolved policies do not share one final ELF set")
    callsite_ids = [
        {row["id"] for row in policy["callsites"]}
        for policy in policies
    ]
    source_ids = [
        {row["id"] for row in policy["sources"]}
        for policy in policies
    ]
    if any(callsite_ids[left] & callsite_ids[right] for left in range(3) for right in range(left + 1, 3)):
        raise ContractError("production control roles reuse callsite IDs")
    if any(source_ids[left] & source_ids[right] for left in range(3) for right in range(left + 1, 3)):
        raise ContractError("production control roles reuse source IDs")
    result = {
        "schema": "tetra.control-seal.seccomp-final.v1",
        "abi": 1,
        "compiler_projection_sha256": receipt["compiler_projection_sha256"],
        "compiler_receipt_sha256": hashlib.sha256(receipt_raw).hexdigest(),
        "policy_template_sha256": receipt["policy_template_sha256"],
        "callsite_manifest_sha256": receipt["callsite_manifest_sha256"],
        "final_elf_set_sha256": receipt["final_elf_set_sha256"],
        "candidate_resolved_policy_sha256": roots[0],
        "worker_resolved_policy_sha256": roots[1],
        "controller_resolved_policy_sha256": roots[2],
        "selected_programs": ["C5_R2", "C6_W2", "C7_R2"],
        "installed_program_sha256": receipt["installed_program_sha256"],
        "independent_oracle_sha256": receipt["independent_oracle_sha256"],
        "kernel_receipt_sha256": receipt["kernel_receipt_sha256"],
        "negative_campaign_sha256": receipt["negative_campaign_sha256"],
        "status": "PASS",
    }
    raw = canonical_encode(result)
    write_atomic(options.output, raw)
    return result


def run(arguments: list[str] | None = None) -> dict[str, Any]:
    parser = argparse.ArgumentParser()
    parser.add_argument("--object-dir", type=Path)
    parser.add_argument("--resolved", type=Path)
    parser.add_argument("--template", type=Path)
    parser.add_argument("--structural", action="store_true")
    parser.add_argument("--semantic", action="store_true")
    parser.add_argument("--differential-records", type=int, default=1_048_576)
    parser.add_argument("--compiler-receipt", type=Path)
    parser.add_argument("--candidate", type=Path)
    parser.add_argument("--worker", type=Path)
    parser.add_argument("--controller", type=Path)
    parser.add_argument("--output", type=Path)
    options = parser.parse_args(arguments)
    production = all((options.compiler_receipt, options.candidate, options.worker, options.controller, options.output))
    if production:
        return production_final(options)
    if any((options.compiler_receipt, options.candidate, options.worker, options.controller, options.output)):
        raise ContractError("production verifier arguments must be complete")
    if options.object_dir is None or options.resolved is None or options.template is None or not options.structural or not options.semantic:
        raise ContractError("verification requires --object-dir, --resolved, --template, --structural, and --semantic")
    if not 1 <= options.differential_records <= 1_048_576:
        raise ContractError("differential record count is outside 1..1048576")
    objects = load_objects(options.object_dir)
    policies = load_resolved(options.resolved)
    validate_resolved_bindings(objects, policies)
    result: dict[str, Any] = {
        "schema": "tetra.seccomp.independent-oracle.v2",
        "object_count": len(objects),
        "structural_root": structural_root(objects),
        "resolved_policy_count": len(policies),
    }
    template, template_raw = load_template(options.template)
    if hashlib.sha256(template_raw).hexdigest() != next(iter(objects.values()))["template_sha256"]:
        raise ContractError("template digest does not match object bundle")
    result.update(semantic_campaign(objects, policies, template, options.differential_records))
    result["status"] = "PASS"
    return result


def main() -> int:
    try:
        result = run()
    except (ContractError, OSError, KeyError, IndexError, TypeError, ValueError, struct.error) as error:
        print(f"verify-seccomp-program-v2: {error}", file=sys.stderr)
        return 1
    print(json.dumps(result, sort_keys=True, separators=(",", ":")))
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
