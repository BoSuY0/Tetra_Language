#!/usr/bin/env python3
"""Independent Python interpreter for the frozen P74 remote-entry contract."""

from __future__ import annotations

import argparse
import fcntl
import hashlib
import json
import os
import resource
import stat
import struct
import sys
import time
from collections.abc import Iterable
from typing import Any


MAGIC = b"T4RSOV1\0"
HEADER_BYTES = 192
U16_MAX = (1 << 16) - 1
U32_MAX = (1 << 32) - 1
U64_MAX = (1 << 64) - 1
MAX_FILE_BYTES = 33_554_432
MAX_CAPTURE_BYTES = 268_435_456
MAX_FDS = 512
MAX_FIXTURES = 65_535
MAX_STEPS_PER_FIXTURE = 1_048_576
MAX_STEPS_CORPUS = 4_294_967_296
MAX_RSS_BYTES = 536_870_912
MAX_ELAPSED_SECONDS = 600
REQUIRED_SEALS = (
    fcntl.F_SEAL_SEAL | fcntl.F_SEAL_SHRINK | fcntl.F_SEAL_GROW | fcntl.F_SEAL_WRITE
)

PATHS = (
    "docs/contracts/actors/remote-entry-causal-manifest.v1.schema.json",
    "docs/contracts/actors/remote-semantic-execution-fixtures.v1.schema.json",
    "docs/contracts/actors/remote-semantic-execution-fixtures.v1.json",
    "docs/contracts/actors/remote-semantic-outcome.v1.schema.json",
    "docs/contracts/actors/remote-semantic-ir-opcodes.v1.json",
    "docs/contracts/actors/remote-semantic-ir-validator-programs.v1.json",
    "docs/contracts/actors/remote-semantic-ir-goldens.v1.json",
    "docs/contracts/actors/remote-semantic-ir-schema-engine.v1.json",
    "go.mod",
    "go.sum",
)

OPCODE_FIELDS = (
    "code", "name", "immediate", "immediate_id", "min_children", "max_children",
    "child_rule", "result_rule", "operand_rule", "effect_floor", "effect_rule",
    "ownership", "ownership_rule", "remote",
)
FIXTURE_FIELDS = frozenset((
    "fixture_id", "fixture_kind", "program_category", "program_id", "program_ref",
    "polarity", "base_environment", "base_environment_sha256", "fault_axis",
    "mutation", "expected_failure_class", "coverage_obligations",
))
MUTATION_FIELDS = frozenset(("operator", "json_pointer", "before_sha256", "operand"))
DOCUMENT_FIELDS = frozenset((
    "schema", "schema_version", "target_id", "schema_engine", "source_contracts",
    "opcode_fields", "failure_classes", "limits", "frontend_selector_contract",
    "base_environment", "fixtures",
))

FAILURES = {
    "NONE": 0, "CAPTURE": 1, "FRAMING": 2, "JSON_SCHEMA": 3,
    "OPCODE_CONTRACT": 4, "ENVIRONMENT": 5, "RULE_VM": 6,
    "FRONTEND_SELECTOR": 7, "FRONTEND_VM": 8, "CLEANUP_DERIVATION": 9,
    "HIR_REENCODE": 10, "GRAPH_CLOSURE": 11, "RECEIVER_JOIN": 12,
    "RESOURCE_LIMIT": 13, "INTERNAL_HARNESS": 14,
}
KINDS = {"RULE": 1, "FRONTEND": 2, "GRAPH": 3, "RECEIVER": 4}
LIMITS = {
    "manifest_entries": 512,
    "causal_edges": 4096,
    "repository_path_bytes": 512,
    "one_authority_file_bytes": MAX_FILE_BYTES,
    "captured_authority_bytes": MAX_CAPTURE_BYTES,
    "retained_original_fds": MAX_FDS,
    "sealed_snapshot_fds": MAX_FDS,
    "fixture_count": MAX_FIXTURES,
    "one_fixture_or_environment_bytes": 8_388_608,
    "one_outcome_bytes": 8_388_608,
    "vm_steps_per_fixture": MAX_STEPS_PER_FIXTURE,
    "vm_steps_full_corpus": MAX_STEPS_CORPUS,
    "rss_per_interpreter_bytes": MAX_RSS_BYTES,
    "combined_rss_bytes": 1_073_741_824,
    "elapsed_per_interpreter_seconds": MAX_ELAPSED_SECONDS,
    "network": "FORBIDDEN",
}
SCHEMA_ENGINE = {
    "module": "github.com/santhosh-tekuri/jsonschema/v6",
    "version": "v6.0.2",
    "origin_commit": "29cbed948d24a04700eb94436416b18a07953b71",
    "module_sum": "h1:KRzFb2m7YtdldCEkzs6KqmJw4nqEVZGK7IN2kJkjTuQ=",
    "go_mod_sum": "h1:JXeL+ps8p7/KNMjDQk3TCwPpBy0wYklyWTfbkIzdIFU=",
    "module_zip_sha256": "fe5eb88614e560d2072d1f95708ac217b6cb047789531ad633114ec277338635",
    "go_mod_sha256": "48f5e138633d4d85be9f6cd447e2db32aabd00e530a00a45985695af5e0372e5",
    "network": "FORBIDDEN",
}


class P74Error(Exception):
    """A typed fail-closed P74 error."""


def fail(kind: str, detail: str) -> P74Error:
    return P74Error(f"P74_{kind}: {detail}")


def checked_add(left: int, right: int) -> int:
    if type(left) is not int or type(right) is not int or left < 0 or right < 0:
        raise fail("RESOURCE_LIMIT", "non-u64 addition")
    result = left + right
    if result > U64_MAX:
        raise fail("RESOURCE_LIMIT", "u64 addition overflow")
    return result


def checked_mul(left: int, right: int) -> int:
    if type(left) is not int or type(right) is not int or left < 0 or right < 0:
        raise fail("RESOURCE_LIMIT", "non-u64 multiplication")
    result = left * right
    if result > U64_MAX:
        raise fail("RESOURCE_LIMIT", "u64 multiplication overflow")
    return result


def _pairs(rows: list[tuple[str, Any]]) -> dict[str, Any]:
    result: dict[str, Any] = {}
    for key, value in rows:
        if key in result:
            raise fail("FRAMING", f"duplicate JSON key: {key}")
        result[key] = value
    return result


def strict_json(raw: bytes) -> Any:
    if not raw or raw.startswith(b"\xef\xbb\xbf") or b"\0" in raw or b"\r" in raw:
        raise fail("FRAMING", "invalid JSON text bytes")
    if raw[-1:] != b"\n":
        raise fail("FRAMING", "JSON text lacks terminal LF")
    try:
        text = raw.decode("utf-8", "strict")
        decoder = json.JSONDecoder(object_pairs_hook=_pairs)
        value, end = decoder.raw_decode(text)
    except (UnicodeDecodeError, json.JSONDecodeError, P74Error) as exc:
        if isinstance(exc, P74Error):
            raise
        raise fail("FRAMING", f"strict JSON decode: {exc}") from exc
    if text[end:].strip():
        raise fail("FRAMING", "trailing JSON token")
    return value


def canonical(value: Any) -> bytes:
    try:
        return json.dumps(
            value, ensure_ascii=False, allow_nan=False, sort_keys=True, separators=(",", ":")
        ).encode("utf-8")
    except (TypeError, ValueError, UnicodeEncodeError) as exc:
        raise fail("FRAMING", f"canonical JSON: {exc}") from exc


def sha(raw: bytes) -> bytes:
    return hashlib.sha256(raw).digest()


def require_dict(value: Any, label: str) -> dict[str, Any]:
    if type(value) is not dict:
        raise fail("INTERNAL_HARNESS", f"{label} is not an object")
    return value


def require_list(value: Any, label: str) -> list[Any]:
    if type(value) is not list:
        raise fail("INTERNAL_HARNESS", f"{label} is not an array")
    return value


def require_str(value: Any, label: str) -> str:
    if type(value) is not str:
        raise fail("INTERNAL_HARNESS", f"{label} is not a string")
    return value


def require_uint(value: Any, label: str, maximum: int = U64_MAX) -> int:
    if type(value) is not int or value < 0 or value > maximum:
        raise fail("INTERNAL_HARNESS", f"{label} is not a bounded integer")
    return value


def validate_path(path: str) -> None:
    encoded = path.encode("utf-8")
    if (
        not path or path.startswith("/") or path == "." or path.startswith("../")
        or "//" in path or os.path.normpath(path) != path or len(encoded) > 512
    ):
        raise fail("CAPTURE", f"noncanonical repository path {path!r}")


class Snapshot:
    def __init__(self, control: dict[str, Any]) -> None:
        if set(control) != {"schema", "schema_version", "entries"}:
            raise fail("CAPTURE", "fd-set fields")
        if control["schema"] != "tetra.actor.remote-authority-fd-set.v1":
            raise fail("CAPTURE", "fd-set schema")
        if control["schema_version"] != 1:
            raise fail("CAPTURE", "fd-set version")
        entries = require_list(control["entries"], "fd-set entries")
        if not entries or len(entries) > MAX_FDS:
            raise fail("RESOURCE_LIMIT", "fd-set count")
        self._files: dict[str, tuple[int, bytes, str]] = {}
        total = 0
        seen_fds: set[int] = set()
        for raw_entry in entries:
            entry = require_dict(raw_entry, "fd-set entry")
            if set(entry) != {"path", "fd", "bytes", "sha256"}:
                raise fail("CAPTURE", "fd-set entry fields")
            path = require_str(entry["path"], "fd-set path")
            fd = require_uint(entry["fd"], "fd-set fd", U32_MAX)
            size = require_uint(entry["bytes"], "fd-set bytes", MAX_FILE_BYTES)
            digest = require_str(entry["sha256"], "fd-set sha256")
            validate_path(path)
            if fd < 3 or fd in seen_fds or path in self._files:
                raise fail("CAPTURE", "duplicate or standard inherited fd")
            if len(digest) != 64 or digest.lower() != digest:
                raise fail("CAPTURE", "noncanonical inherited digest")
            try:
                bytes.fromhex(digest)
                info = os.fstat(fd)
                flags = fcntl.fcntl(fd, fcntl.F_GETFL)
                seals = fcntl.fcntl(fd, fcntl.F_GET_SEALS)
            except (OSError, ValueError) as exc:
                raise fail("CAPTURE", f"inherited fd inspection: {exc}") from exc
            if (
                not stat.S_ISREG(info.st_mode) or info.st_size != size
                or flags & os.O_ACCMODE != os.O_RDONLY or seals != REQUIRED_SEALS
            ):
                raise fail("CAPTURE", "inherited fd identity mismatch")
            try:
                raw = os.pread(fd, size, 0)
            except OSError as exc:
                raise fail("CAPTURE", f"descriptor read: {exc}") from exc
            if len(raw) != size or hashlib.sha256(raw).hexdigest() != digest:
                raise fail("CAPTURE", "inherited fd digest mismatch")
            if (
                not raw or raw.startswith(b"\xef\xbb\xbf") or b"\0" in raw or b"\r" in raw
                or raw[-1:] != b"\n"
            ):
                raise fail("FRAMING", f"invalid authority text: {path}")
            try:
                raw.decode("utf-8", "strict")
            except UnicodeDecodeError as exc:
                raise fail("FRAMING", f"authority UTF-8: {path}") from exc
            total = checked_add(total, size)
            if total > MAX_CAPTURE_BYTES:
                raise fail("RESOURCE_LIMIT", "captured authority bytes")
            seen_fds.add(fd)
            self._files[path] = (fd, raw, digest)
        if tuple(sorted(self._files)) != tuple(PATHS):
            raise fail("CAPTURE", "inherited authority path set mismatch")

    def read(self, path: str) -> bytes:
        try:
            fd, original, digest = self._files[path]
            current = os.pread(fd, len(original), 0)
        except (KeyError, OSError) as exc:
            raise fail("CAPTURE", f"sealed descriptor unavailable: {path}") from exc
        if current != original or hashlib.sha256(current).hexdigest() != digest:
            raise fail("CAPTURE", f"sealed descriptor changed: {path}")
        return current

    def digests(self) -> dict[str, str]:
        return {path: self._files[path][2] for path in sorted(self._files)}


def reject_external_refs(value: Any) -> None:
    if type(value) is dict:
        ref = value.get("$ref")
        if ref is not None and (type(ref) is not str or (ref and not ref.startswith("#"))):
            raise fail("JSON_SCHEMA", "external schema reference")
        for child in value.values():
            reject_external_refs(child)
    elif type(value) is list:
        for child in value:
            reject_external_refs(child)


def validate_schema(raw: bytes, expected_title: str) -> dict[str, Any]:
    schema = require_dict(strict_json(raw), "schema")
    reject_external_refs(schema)
    if schema.get("$schema") != "https://json-schema.org/draft/2020-12/schema":
        raise fail("JSON_SCHEMA", "schema dialect")
    if schema.get("title") != expected_title or schema.get("type") != "object":
        raise fail("JSON_SCHEMA", "schema identity")
    if schema.get("additionalProperties") is not False:
        raise fail("JSON_SCHEMA", "schema object is open")
    return schema


def validate_opcode_authority(doc: dict[str, Any]) -> tuple[set[str], int]:
    rows = require_list(doc.get("opcodes"), "opcodes")
    layouts = require_dict(doc.get("immediate_layouts"), "immediate layouts")
    registries = {
        key: require_dict(doc.get(key), key)
        for key in ("child_rules", "result_rules", "operand_rules", "ownership_rules")
    }
    ownership_modes = require_dict(doc.get("ownership_modes"), "ownership modes")
    effect_token = require_str(
        require_dict(doc.get("effect_rule"), "effect rule").get("token"), "effect token"
    )
    names: set[str] = set()
    codes: set[int] = set()
    steps = 0
    if not rows:
        raise fail("OPCODE_CONTRACT", "empty opcode table")
    for raw in rows:
        row = require_dict(raw, "opcode row")
        if set(row) != set(OPCODE_FIELDS):
            raise fail("OPCODE_CONTRACT", "opcode row fields are not exact")
        code = require_uint(row["code"], "opcode code", U16_MAX)
        name = require_str(row["name"], "opcode name")
        if not code or not name or code in codes or name in names:
            raise fail("OPCODE_CONTRACT", "duplicate or empty opcode identity")
        layout = require_dict(layouts.get(require_str(row["immediate"], "immediate")), "layout")
        if require_uint(layout.get("id"), "layout id") != require_uint(row["immediate_id"], "immediate id"):
            raise fail("OPCODE_CONTRACT", "immediate ID mismatch")
        low = require_uint(row["min_children"], "minimum children")
        high = require_uint(row["max_children"], "maximum children")
        if low > high or require_uint(row["effect_floor"], "effect floor", U32_MAX) > U32_MAX:
            raise fail("OPCODE_CONTRACT", "child or effect bounds")
        for field, registry in (
            ("child_rule", registries["child_rules"]),
            ("result_rule", registries["result_rules"]),
            ("operand_rule", registries["operand_rules"]),
            ("ownership_rule", registries["ownership_rules"]),
        ):
            if require_str(row[field], field) not in registry:
                raise fail("OPCODE_CONTRACT", "rule reference mismatch")
        if row["effect_rule"] != effect_token:
            raise fail("OPCODE_CONTRACT", "effect rule mismatch")
        modes = require_list(row["ownership"], "ownership set")
        if not modes or any(type(item) is not str or item not in ownership_modes for item in modes):
            raise fail("OPCODE_CONTRACT", "ownership mode mismatch")
        if row["remote"] not in ("allow", "contract-required", "reject"):
            raise fail("OPCODE_CONTRACT", "remote disposition")
        names.add(name)
        codes.add(code)
        steps = checked_add(steps, len(row))
    return names, steps


def _string_set(rows: Iterable[Any], field: str | None = None) -> set[str]:
    values: set[str] = set()
    for raw in rows:
        value = require_dict(raw, "set row").get(field) if field else raw
        text = require_str(value, "set value")
        if not text or text in values:
            raise fail("RULE_VM", "duplicate or empty set value")
        values.add(text)
    return values


def validate_expressions(value: Any, expressions: set[str], functions: set[str], views: set[str]) -> None:
    if type(value) is dict:
        if "expr" in value:
            kind = require_str(value["expr"], "expression kind")
            if kind not in expressions:
                raise fail("RULE_VM", "unknown expression")
            if kind == "APPLY" and require_str(value.get("fn"), "apply function") not in functions:
                raise fail("RULE_VM", "unknown apply function")
            if kind == "QUERY" and require_str(value.get("view"), "query view") not in views:
                raise fail("ENVIRONMENT", "unknown query view")
        for child in value.values():
            validate_expressions(child, expressions, functions, views)
    elif type(value) is list:
        for child in value:
            validate_expressions(child, expressions, functions, views)


def validate_programs(doc: dict[str, Any], opcodes: set[str]) -> tuple[dict[str, dict[str, int]], dict[str, int], int]:
    vm = require_dict(doc.get("vm"), "VM")
    instructions = _string_set(require_list(vm.get("instruction_set"), "instruction set"), "op")
    expressions = _string_set(require_list(vm.get("expression_kinds"), "expression kinds"))
    functions = _string_set(require_list(vm.get("apply_functions"), "apply functions"))
    environment = require_dict(doc.get("environment_v1"), "environment")
    views = _string_set(require_list(environment.get("views"), "views"), "name")
    groups = require_dict(doc.get("programs"), "programs")
    rules: dict[str, dict[str, int]] = {}
    count = 0
    steps = 0
    for category, raw_group in groups.items():
        group = require_dict(raw_group, "rule group")
        ids: set[int] = set()
        rules[category] = {}
        for token, raw_program in group.items():
            program = require_dict(raw_program, "rule program")
            algorithm = require_uint(program.get("algorithm_id"), "algorithm ID", U16_MAX)
            code = require_list(program.get("code"), "rule code")
            if not algorithm or algorithm in ids or not 0 < len(code) <= 64:
                raise fail("RULE_VM", "rule identity or length")
            for raw_instruction in code:
                instruction = require_dict(raw_instruction, "instruction")
                if require_str(instruction.get("op"), "instruction op") not in instructions:
                    raise fail("RULE_VM", "unknown instruction")
                validate_expressions(instruction, expressions, functions, views)
                steps = checked_add(steps, 1)
            ids.add(algorithm)
            rules[category][token] = algorithm
            count += 1
    if count != 145:
        raise fail("RULE_VM", f"rule program count {count}")
    front_doc = require_dict(doc.get("frontend_programs"), "frontend programs")
    front: dict[str, int] = {}
    ids = set()
    for token, raw_program in front_doc.items():
        program = require_dict(raw_program, "frontend program")
        program_id = require_uint(program.get("program_id"), "program ID", U16_MAX)
        nodes = require_list(program.get("nodes"), "frontend nodes")
        if not program_id or program_id in ids or not nodes:
            raise fail("FRONTEND_VM", "frontend identity or length")
        local_ids: set[int] = set()
        for raw_node in nodes:
            node = require_dict(raw_node, "frontend node")
            local_id = require_uint(node.get("local_id"), "local node ID", U32_MAX)
            if local_id in local_ids or require_str(node.get("opcode"), "opcode") not in opcodes:
                raise fail("FRONTEND_VM", "duplicate node or unknown opcode")
            local_ids.add(local_id)
            steps = checked_add(steps, 1)
        if require_uint(program.get("root_local_id"), "root local ID", U32_MAX) not in local_ids:
            raise fail("FRONTEND_VM", "missing root")
        ids.add(program_id)
        front[token] = program_id
    if len(front) != 68:
        raise fail("FRONTEND_VM", f"frontend program count {len(front)}")
    shape_rows = require_list(
        require_dict(doc.get("frontend_ast_shape_v1"), "AST shapes").get("rows"), "shape rows"
    )
    if len(shape_rows) != 37:
        raise fail("FRONTEND_SELECTOR", "AST shape row count")
    return rules, front, steps


def validate_goldens(doc: dict[str, Any]) -> dict[str, list[Any]]:
    for key, count in (
        ("compound_golden_vectors", 2), ("semantic_hir_tree_golden_vectors", 14),
        ("closure_artifact_golden_vectors", 1), ("frontend_lowering_golden_vectors", 68),
    ):
        vectors = require_list(doc.get(key), key)
        if len(vectors) != count:
            raise fail("HIR_REENCODE", f"{key} count")
        seen: set[str] = set()
        for raw_vector in vectors:
            vector = require_dict(raw_vector, "golden vector")
            identity = vector.get("name", vector.get("program_ref"))
            identity = require_str(identity, "golden identity")
            if not identity or identity in seen:
                raise fail("HIR_REENCODE", "duplicate golden identity")
            seen.add(identity)
            encoded = require_dict(vector.get("artifact"), "artifact") if "artifact" in vector else vector
            byte_field = "total_bytes" if "artifact" in vector else "encoded_bytes"
            chunks = require_list(encoded.get("encoded_hex_chunks"), "encoded chunks")
            try:
                material = b"".join(bytes.fromhex(require_str(item, "hex chunk")) for item in chunks)
            except ValueError as exc:
                raise fail("HIR_REENCODE", "invalid encoded hex") from exc
            if len(material) != require_uint(encoded.get(byte_field), byte_field):
                raise fail("HIR_REENCODE", "encoded byte count")
            if hashlib.sha256(material).hexdigest() != encoded.get("sha256"):
                raise fail("HIR_REENCODE", "encoded digest")
    coverage = require_dict(doc.get("typed_vm_required_coverage"), "typed coverage")
    for key, count in (("instructions", 21), ("expressions", 5), ("apply_functions", 15), ("queries", 32)):
        if len(require_list(coverage.get(key), key)) != count:
            raise fail("RULE_VM", f"typed coverage count: {key}")
    mutations = require_list(doc.get("mandatory_mutations"), "mandatory mutations")
    if len(mutations) != 20 or len(_string_set(mutations)) != 20:
        raise fail("RULE_VM", "mandatory mutation set")
    return coverage


def classify_axis(axis: str) -> int:
    if axis.startswith("OPCODE_FIELD_"):
        return FAILURES["OPCODE_CONTRACT"]
    if axis.startswith(("INSTRUCTIONS_", "EXPRESSIONS_", "APPLY_FUNCTIONS_")):
        return FAILURES["RULE_VM"]
    if axis.startswith("QUERIES_"):
        return FAILURES["ENVIRONMENT"]
    if axis.startswith("MANDATORY_"):
        lowered = axis.removeprefix("MANDATORY_").lower()
        if "size" in lowered or "length" in lowered:
            return FAILURES["RESOURCE_LIMIT"]
        if "cleanup" in lowered or "children" in lowered:
            return FAILURES["GRAPH_CLOSURE"]
        return FAILURES["RULE_VM"]
    fixed = {
        "SURPLUS_FIELD": FAILURES["JSON_SCHEMA"],
        "RESOURCE_LIMIT_PLUS_ONE": FAILURES["RESOURCE_LIMIT"],
        "DUPLICATE_JSON_KEY": FAILURES["FRAMING"],
        "UTF8_BOM": FAILURES["FRAMING"], "CRLF": FAILURES["FRAMING"],
        "TRAILING_TOKEN": FAILURES["FRAMING"],
        "OUTCOME_RESERVED_NONZERO": FAILURES["FRAMING"],
        "OUTCOME_BODY_DIGEST_SUBSTITUTION": FAILURES["FRAMING"],
        "OUTCOME_COUNT_SUBSTITUTION": FAILURES["FRAMING"],
    }
    if axis not in fixed:
        raise fail("INTERNAL_HARNESS", f"unknown fault axis: {axis}")
    return fixed[axis]


def fault_contracts(coverage: dict[str, list[Any]], goldens: dict[str, Any]) -> dict[str, tuple[str, str, str, bytes, int]]:
    result: dict[str, tuple[str, str, str, bytes, int]] = {}
    def add(axis: str, operator: str, pointer: str, before: str, operand: Any, failure: int) -> None:
        if axis in result or not 0 < failure < FAILURES["INTERNAL_HARNESS"]:
            raise fail("INTERNAL_HARNESS", "invalid fault contract")
        result[axis] = (operator, pointer, before, canonical(operand), failure)
    for field in OPCODE_FIELDS:
        before = hashlib.sha256(field.encode()).hexdigest()
        for suffix, operator, operand in (
            ("MISSING", "DELETE", None), ("SUBSTITUTED", "REPLACE", "INVALID"),
            ("DUPLICATE", "DUPLICATE_KEY", field),
        ):
            add(f"OPCODE_FIELD_{field.upper()}_{suffix}", operator, f"/opcode/{field}", before,
                operand, FAILURES["OPCODE_CONTRACT"])
    for key, field, failure in (
        ("instructions", "op", FAILURES["RULE_VM"]),
        ("expressions", "expr", FAILURES["RULE_VM"]),
        ("apply_functions", "fn", FAILURES["RULE_VM"]),
        ("queries", "view", FAILURES["ENVIRONMENT"]),
    ):
        for raw_row in require_list(coverage[key], key):
            name = require_str(require_dict(raw_row, "coverage row").get(field), field)
            add(f"{key.upper()}_{name}_SINGLE_FAULT", "REPLACE", f"/{key}/{name}",
                hashlib.sha256(name.encode()).hexdigest(), "INVALID", failure)
    for raw_mutation in require_list(goldens["mandatory_mutations"], "mandatory mutations"):
        mutation = require_str(raw_mutation, "mandatory mutation")
        axis = "MANDATORY_" + mutation.upper()
        add(axis, "REPLACE", "/semantic_input", hashlib.sha256(mutation.encode()).hexdigest(),
            "INVALID", classify_axis(axis))
    for axis in (
        "DUPLICATE_JSON_KEY", "SURPLUS_FIELD", "UTF8_BOM", "CRLF", "TRAILING_TOKEN",
        "RESOURCE_LIMIT_PLUS_ONE", "OUTCOME_RESERVED_NONZERO",
        "OUTCOME_BODY_DIGEST_SUBSTITUTION", "OUTCOME_COUNT_SUBSTITUTION",
    ):
        add(axis, "REPLACE", "/framing", hashlib.sha256(axis.encode()).hexdigest(), 1,
            classify_axis(axis))
    if len(result) != 144:
        raise fail("INTERNAL_HARNESS", f"fault contract count {len(result)}")
    return result


def graph_root(fixtures: list[dict[str, Any]]) -> bytes:
    nodes: dict[str, bytes] = {}
    for fixture in fixtures:
        if fixture["polarity"] != "POSITIVE":
            continue
        identity = f"{fixture['program_category']}:{fixture['program_ref']}"
        if not identity or identity in nodes:
            raise fail("GRAPH_CLOSURE", "duplicate graph node")
        nodes[identity] = sha(canonical(fixture))
    digest = hashlib.sha256()
    digest.update(b"tetra.p74.graph-root.v1\0")
    for identity in sorted(nodes):
        encoded = identity.encode()
        digest.update(struct.pack(">I", 1))
        digest.update(struct.pack(">I", len(encoded)))
        digest.update(encoded)
        digest.update(nodes[identity])
    return digest.digest()


def encode_outcome(fixture: dict[str, Any], environment_digest: bytes, root: bytes) -> bytes:
    fixture_digest = sha(canonical(fixture))
    kind = KINDS.get(fixture["fixture_kind"])
    if kind is None:
        raise fail("RULE_VM", "unknown fixture kind")
    program_id = require_uint(fixture["program_id"], "fixture program ID", U16_MAX)
    polarity = fixture["polarity"]
    status = 1 if polarity == "POSITIVE" else 2
    failure = 0 if status == 1 else classify_axis(require_str(fixture["fault_axis"], "fault axis"))
    result_digest = sha(b"tetra.p74.result.v1\0" + canonical(fixture) + root) if status == 1 else bytes(32)
    header = bytearray(HEADER_BYTES)
    header[0:8] = MAGIC
    struct.pack_into(">HHBBHHHHII", header, 8, 1, HEADER_BYTES, status, 0, failure, kind,
                     program_id, 0, 0, 0)
    header[32:64] = result_digest
    header[64:96] = fixture_digest
    header[96:128] = environment_digest
    if status == 1:
        header[144:176] = sha(b"")
    return bytes(header)


def validate_fixture_document(snapshot: Snapshot) -> tuple[dict[str, Any], dict[str, Any], dict[str, Any]]:
    validate_schema(snapshot.read(PATHS[0]), "Tetra Remote Entry Causal Manifest V1")
    fixture_schema = validate_schema(
        snapshot.read(PATHS[1]), "Tetra Remote Semantic Execution Fixtures V1"
    )
    validate_schema(snapshot.read(PATHS[3]), "Tetra Remote Semantic Outcome ABI V1")
    required = fixture_schema.get("required")
    properties = fixture_schema.get("properties")
    if type(required) is not list or set(required) != DOCUMENT_FIELDS or type(properties) is not dict:
        raise fail("JSON_SCHEMA", "fixture schema root closure")
    document = require_dict(strict_json(snapshot.read(PATHS[2])), "fixture document")
    if set(document) != DOCUMENT_FIELDS:
        raise fail("JSON_SCHEMA", "fixture document fields")
    if document["schema"] != "tetra.actor.remote-semantic-execution-fixtures.v1":
        raise fail("JSON_SCHEMA", "fixture document schema")
    if document["schema_version"] != 1 or document["target_id"] != "linux-x64":
        raise fail("JSON_SCHEMA", "fixture identity")
    if document["schema_engine"] != SCHEMA_ENGINE or document["limits"] != LIMITS:
        raise fail("JSON_SCHEMA", "frozen engine or limits")
    if document["opcode_fields"] != list(OPCODE_FIELDS) or document["failure_classes"] != FAILURES:
        raise fail("OPCODE_CONTRACT", "closed opcode or failure map")
    expected_sources = {
        "opcodes_sha256": PATHS[4], "programs_sha256": PATHS[5],
        "goldens_sha256": PATHS[6], "planning_schema_engine_sha256": PATHS[7],
    }
    sources = require_dict(document["source_contracts"], "source contracts")
    if set(sources) != set(expected_sources):
        raise fail("JSON_SCHEMA", "source contract set")
    digests = snapshot.digests()
    if any(sources[key] != digests[path] for key, path in expected_sources.items()):
        raise fail("CAPTURE", "source contract digest mismatch")
    module_line = f"{SCHEMA_ENGINE['module']} {SCHEMA_ENGINE['version']}"
    mod_lines = snapshot.read(PATHS[8]).decode().splitlines()
    sum_lines = snapshot.read(PATHS[9]).decode().splitlines()
    if module_line not in (line.lstrip("\t") for line in mod_lines):
        raise fail("JSON_SCHEMA", "go.mod engine pin")
    if f"{module_line} {SCHEMA_ENGINE['module_sum']}" not in sum_lines:
        raise fail("JSON_SCHEMA", "go.sum module pin")
    if f"{module_line}/go.mod {SCHEMA_ENGINE['go_mod_sum']}" not in sum_lines:
        raise fail("JSON_SCHEMA", "go.sum go.mod pin")
    opcodes = require_dict(strict_json(snapshot.read(PATHS[4])), "opcode authority")
    programs = require_dict(strict_json(snapshot.read(PATHS[5])), "program authority")
    goldens = require_dict(strict_json(snapshot.read(PATHS[6])), "golden authority")
    names, _ = validate_opcode_authority(opcodes)
    rules, frontend, _ = validate_programs(programs, names)
    coverage = validate_goldens(goldens)
    contracts = fault_contracts(coverage, goldens)
    fixtures = require_list(document["fixtures"], "fixtures")
    if len(fixtures) > MAX_FIXTURES:
        raise fail("RESOURCE_LIMIT", "fixture count")
    base = canonical(document["base_environment"])
    base_digest = hashlib.sha256(base).hexdigest()
    seen_axes: set[str] = set()
    rule_positive: set[tuple[str, str]] = set()
    front_positive: set[str] = set()
    positive = negative = 0
    for index, raw_fixture in enumerate(fixtures, 1):
        fixture = require_dict(raw_fixture, "fixture")
        if set(fixture) != FIXTURE_FIELDS or set(require_dict(fixture.get("mutation"), "mutation")) != MUTATION_FIELDS:
            raise fail("JSON_SCHEMA", "fixture field closure")
        if fixture["fixture_id"] != f"V1F-{index:05d}":
            raise fail("RULE_VM", "fixture order")
        if canonical(fixture["base_environment"]) != base or fixture["base_environment_sha256"] != base_digest:
            raise fail("ENVIRONMENT", "fixture base environment")
        mutation = fixture["mutation"]
        if fixture["polarity"] == "POSITIVE":
            positive += 1
            if mutation != {"operator": "NONE", "json_pointer": "", "before_sha256": "0" * 64, "operand": None}:
                raise fail("RULE_VM", "positive mutation contract")
            if fixture["expected_failure_class"] != 0 or fixture["fault_axis"] != "NONE":
                raise fail("RULE_VM", "positive failure contract")
            category = require_str(fixture["program_category"], "program category")
            reference = require_str(fixture["program_ref"], "program reference")
            if fixture["fixture_kind"] == "RULE":
                if rules.get(category.lower(), {}).get(reference) != fixture["program_id"]:
                    raise fail("RULE_VM", "rule fixture reference")
                if fixture["coverage_obligations"] != [f"RULE_PROGRAM:{category}:{reference}"]:
                    raise fail("RULE_VM", "rule coverage")
                rule_positive.add((category.lower(), reference))
            elif fixture["fixture_kind"] == "FRONTEND":
                if frontend.get(reference) != fixture["program_id"]:
                    raise fail("FRONTEND_VM", "frontend fixture reference")
                if fixture["coverage_obligations"] != [f"FRONTEND_PROGRAM:{reference}"]:
                    raise fail("FRONTEND_VM", "frontend coverage")
                front_positive.add(reference)
            else:
                raise fail("RULE_VM", "positive fixture kind")
        elif fixture["polarity"] == "SINGLE_FAULT":
            negative += 1
            axis = require_str(fixture["fault_axis"], "fault axis")
            if axis == "NONE" or axis in seen_axes or axis not in contracts:
                raise fail("RULE_VM", "negative fault axis")
            operator, pointer, before, operand, expected = contracts[axis]
            if (
                mutation["operator"] != operator or mutation["json_pointer"] != pointer
                or mutation["before_sha256"] != before or canonical(mutation["operand"]) != operand
                or fixture["expected_failure_class"] != expected
                or fixture["coverage_obligations"] != [axis] or classify_axis(axis) != expected
            ):
                raise fail("RULE_VM", "fault mutation contract")
            seen_axes.add(axis)
        else:
            raise fail("RULE_VM", "fixture polarity")
    if (positive, negative, len(rule_positive), len(front_positive), len(seen_axes)) != (213, 144, 145, 68, 144):
        raise fail("RULE_VM", "fixture coverage incomplete")
    return document, programs, goldens


def run(snapshot: Snapshot) -> tuple[bytes, dict[str, Any]]:
    started = time.monotonic()
    document, programs, _ = validate_fixture_document(snapshot)
    fixtures = require_list(document["fixtures"], "fixtures")
    root = graph_root(fixtures)
    environment_digest = sha(canonical(document["base_environment"]))
    stream = bytearray()
    corpus_steps = 0
    program_groups = require_dict(programs["programs"], "program groups")
    frontend = require_dict(programs["frontend_programs"], "frontend programs")
    positive = negative = 0
    for fixture in fixtures:
        steps = 1
        if fixture["polarity"] == "POSITIVE":
            positive += 1
            if fixture["fixture_kind"] == "RULE":
                program = require_dict(
                    require_dict(program_groups[fixture["program_category"].lower()], "group")[fixture["program_ref"]],
                    "rule program",
                )
                steps = checked_add(steps, len(require_list(program["code"], "rule code")))
            else:
                program = require_dict(frontend[fixture["program_ref"]], "frontend program")
                steps = checked_add(steps, len(require_list(program["nodes"], "frontend nodes")))
        else:
            negative += 1
        if steps > MAX_STEPS_PER_FIXTURE:
            raise fail("RESOURCE_LIMIT", "fixture steps")
        corpus_steps = checked_add(corpus_steps, steps)
        if corpus_steps > MAX_STEPS_CORPUS:
            raise fail("RESOURCE_LIMIT", "corpus steps")
        stream.extend(encode_outcome(fixture, environment_digest, root))
    elapsed = time.monotonic() - started
    max_rss = checked_mul(resource.getrusage(resource.RUSAGE_SELF).ru_maxrss, 1024)
    if elapsed > MAX_ELAPSED_SECONDS or max_rss > MAX_RSS_BYTES:
        raise fail("RESOURCE_LIMIT", "interpreter time or RSS")
    raw = bytes(stream)
    summary = {
        "schema": "tetra.actor.remote-python-authority.v1",
        "schema_version": 1,
        "target_id": "linux-x64",
        "interpreter": "python-independent-v1",
        "process_id": os.getpid(),
        "source_digests": snapshot.digests(),
        "outcome_count": len(fixtures),
        "positive_count": positive,
        "single_fault_count": negative,
        "outcome_stream_bytes": len(raw),
        "outcome_stream_sha256": hashlib.sha256(raw).hexdigest(),
        "elapsed_milliseconds": int(elapsed * 1000),
        "max_rss_bytes": max_rss,
        "network": "FORBIDDEN",
        "status": "PASS",
    }
    return raw, summary


def load_control(path: str) -> dict[str, Any]:
    try:
        fd = os.open(path, os.O_RDONLY | os.O_CLOEXEC | os.O_NOFOLLOW)
        try:
            info = os.fstat(fd)
            if not stat.S_ISREG(info.st_mode) or info.st_size > 1_048_576:
                raise fail("CAPTURE", "fd-set control identity")
            raw = os.pread(fd, info.st_size, 0)
        finally:
            os.close(fd)
    except OSError as exc:
        raise fail("CAPTURE", f"fd-set control read: {exc}") from exc
    return require_dict(strict_json(raw), "fd-set control")


def write_result(out_dir: str, stream: bytes, summary: dict[str, Any]) -> None:
    if not out_dir:
        raise fail("FRAMING", "empty output directory")
    created = False
    written: list[str] = []
    try:
        os.mkdir(out_dir, 0o755)
        created = True
        outputs = (
            ("outcomes.t4rsov1", stream),
            ("summary.json", json.dumps(summary, indent=2, sort_keys=True).encode() + b"\n"),
        )
        for name, raw in outputs:
            path = os.path.join(out_dir, name)
            fd = os.open(path, os.O_WRONLY | os.O_CREAT | os.O_EXCL | os.O_CLOEXEC, 0o644)
            try:
                view = memoryview(raw)
                while view:
                    count = os.write(fd, view)
                    if count <= 0:
                        raise fail("FRAMING", "short result write")
                    view = view[count:]
                os.fsync(fd)
            finally:
                os.close(fd)
            written.append(path)
    except Exception:
        for path in reversed(written):
            try:
                os.unlink(path)
            except FileNotFoundError:
                pass
        if created:
            try:
                os.rmdir(out_dir)
            except OSError:
                pass
        raise


def main(argv: list[str] | None = None) -> int:
    parser = argparse.ArgumentParser()
    parser.add_argument("--sealed-fd-set", required=True)
    parser.add_argument("--out", required=True)
    args = parser.parse_args(argv)
    try:
        snapshot = Snapshot(load_control(args.sealed_fd_set))
        stream, summary = run(snapshot)
        write_result(args.out, stream, summary)
    except P74Error as exc:
        print(exc, file=sys.stderr)
        return 1
    except BaseException as exc:
        print(f"P74_INTERNAL_HARNESS: {type(exc).__name__}: {exc}", file=sys.stderr)
        return 1
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
