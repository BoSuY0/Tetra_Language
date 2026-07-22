#!/usr/bin/env python3
"""Source-disjoint verifier for the exact Rust 1.97.1 extracted-tree manifest."""

from __future__ import annotations

import argparse
import hashlib
import json
import lzma
import os
from pathlib import Path
import stat
import struct
import sys
import unicodedata
from typing import BinaryIO, Any


DECISION_ID = "TD-010F-A8-PRODUCT-CAPSULE-V10"
COMMAND_ROW_ID = "ec1b7716b465da4c4f2638008b57371fce9ca287b61275253bdcee4f08892411"
EXPECTED_SOURCE_ID = "SL-RUST-1_97_1"
EXPECTED_ROOT = "rustc-1.97.1-src"
ARGV_PROFILE = "LARGE_SOURCE_V1"
ACTIVE_PROFILE = "RUST_1_97_1_SOURCE_V2"
ARCHIVE_BYTES = 242_787_896
ARCHIVE_SHA256 = "0ed06fdaffd4722a7702e0b4eebfafc897ab8f513e8e1b247cdd7e5c6df6ded2"
ENTRY_COUNT = 323_914
DIRECTORY_COUNT = 42_427
REGULAR_COUNT = 281_339
SYMLINK_COUNT = 148
EXPANDED_BYTES = 3_487_143_731
STAGE0_PATH = "src/stage0"
STAGE0_BYTES = 54_643
STAGE0_SHA256 = "be7f5a93b78128cb5d81e258261c3103eac251b912c1d59e77425045074d2a49"
PATH_BYTES_MAX = 240
TARGET_BYTES_MAX = 240
DEPTH_MAX = 32
ONE_FILE_BYTES_MAX = 2_147_483_648
EXPANDED_BYTES_MAX = 34_359_738_368
SOURCE_BYTES_MAX = 16 << 20
MANIFEST_BYTES_MAX = 256 << 20
REPORT_BYTES_MAX = 16 << 20
DIAGNOSTIC_BYTES_MAX = 65_536
TREE_SCHEMA = "https://tetra-lang.org/schemas/release/rust-extracted-tree.v1.schema.json"
REPORT_SCHEMA = "https://tetra-lang.org/schemas/release/validation-report.v1.schema.json"
FAILURE_SCHEMA = "https://tetra-lang.org/schemas/release/failure-receipt.v1.schema.json"
OBJECT_BINDING_SCHEMA = "https://tetra-lang.org/schemas/release/object-binding.v1.schema.json"
LIMIT_SCHEMA = "https://tetra-lang.org/schemas/release/limit-profile.v1.schema.json"
NONCLAIM_SCHEMA = "https://tetra-lang.org/schemas/release/nonclaim-set.v1.schema.json"

EXACT_CASE_PAIRS = (
    ("src/tools/rustfmt/tests/source/reorder_modules/ABCD",
     "src/tools/rustfmt/tests/source/reorder_modules/abcd"),
    ("src/tools/rustfmt/tests/source/reorder_modules/ZYXW",
     "src/tools/rustfmt/tests/source/reorder_modules/zyxw"),
    ("src/tools/rustfmt/tests/target/reorder_modules/ABCD",
     "src/tools/rustfmt/tests/target/reorder_modules/abcd"),
    ("src/tools/rustfmt/tests/target/reorder_modules/ZYXW",
     "src/tools/rustfmt/tests/target/reorder_modules/zyxw"),
    ("vendor/windows-sys-0.61.0/README.md", "vendor/windows-sys-0.61.0/readme.md"),
    ("vendor/windows-link-0.2.0/README.md", "vendor/windows-link-0.2.0/readme.md"),
    ("src/tools/rustfmt/tests/source/reorder_modules/ABCD/mod.rs",
     "src/tools/rustfmt/tests/source/reorder_modules/abcd/mod.rs"),
    ("src/tools/rustfmt/tests/target/reorder_modules/ABCD/mod.rs",
     "src/tools/rustfmt/tests/target/reorder_modules/abcd/mod.rs"),
    ("src/tools/rustfmt/tests/source/reorder_modules/ZYXW/mod.rs",
     "src/tools/rustfmt/tests/source/reorder_modules/zyxw/mod.rs"),
    ("src/tools/rustfmt/tests/target/reorder_modules/ZYXW/mod.rs",
     "src/tools/rustfmt/tests/target/reorder_modules/zyxw/mod.rs"),
)


class VerificationError(RuntimeError):
    failure_class = "RUST_TREE_INVALID"


class IndependenceMismatch(VerificationError):
    failure_class = "RUST_TREE_INDEPENDENCE_MISMATCH"


class Member:
    __slots__ = ("path", "kind", "mode", "size", "digest", "link_target", "resolved_target")

    def __init__(self, path: str, kind: str, mode: int, size: int = 0,
                 digest: str | None = None, link_target: str | None = None) -> None:
        self.path = path
        self.kind = kind
        self.mode = mode
        self.size = size
        self.digest = digest
        self.link_target = link_target
        self.resolved_target: str | None = None


def _reject_float(value: str) -> None:
    raise VerificationError(f"non-integer JSON number: {value}")


def _parse_int(value: str) -> int:
    result = int(value, 10)
    if abs(result) > 9_007_199_254_740_991:
        raise VerificationError("JSON integer exceeds U53")
    return result


def _reject_constant(value: str) -> None:
    raise VerificationError(f"non-finite JSON number: {value}")


def _pairs(pairs: list[tuple[str, Any]]) -> dict[str, Any]:
    result: dict[str, Any] = {}
    for key, value in pairs:
        if key in result:
            raise VerificationError(f"duplicate JSON key: {key}")
        result[key] = value
    return result


def strict_json(raw: bytes, limit: int) -> Any:
    if len(raw) > limit:
        raise VerificationError("JSON byte limit exceeded")
    try:
        text = raw.decode("utf-8", "strict")
        return json.loads(text, object_pairs_hook=_pairs, parse_int=_parse_int,
                          parse_float=_reject_float, parse_constant=_reject_constant)
    except (UnicodeDecodeError, json.JSONDecodeError) as error:
        raise VerificationError(f"invalid strict JSON: {error}") from error


def jcs(value: Any) -> bytes:
    return json.dumps(value, ensure_ascii=False, sort_keys=True,
                      separators=(",", ":"), allow_nan=False).encode("utf-8")


def framed_hash(domain: str, payload: bytes) -> str:
    digest = hashlib.sha256()
    digest.update(domain.encode("utf-8"))
    digest.update(b"\0")
    digest.update(struct.pack(">Q", len(payload)))
    digest.update(payload)
    return digest.hexdigest()


def object_id(domain: str, value: dict[str, Any], id_key: str) -> str:
    body = {key: item for key, item in value.items() if key != id_key}
    return framed_hash(domain, jcs(body))


def ordered_digest(domain: str, rows: list[Any]) -> str:
    return framed_hash(domain, jcs(rows))


def _exact_keys(value: dict[str, Any], keys: tuple[str, ...], label: str) -> None:
    if not isinstance(value, dict) or tuple(value.keys()) != keys:
        # Input order is not semantic, so compare sets after cardinality.
        if not isinstance(value, dict) or len(value) != len(keys) or set(value) != set(keys):
            raise VerificationError(f"{label} key set mismatch")


def _sha(value: Any) -> bool:
    return (
        isinstance(value, str)
        and len(value) == 64
        and all(c in "0123456789abcdef" for c in value)
    )


SOURCE_KEYS = tuple(
    "ordinal source_id kind project version filename initial_origin initial_path "
    "redirect_count redirects terminal_host terminal_path expected_size sha256 "
    "authentication_mode authentication_object_count authentication_objects "
    "index_origin index_path selected_row_size selected_row_sha256 vcs_repository "
    "vcs_ref tag_object peeled_commit tree verification_level direct_consumer_count "
    "direct_consumers invalidation_descendant_count invalidation_descendants row_id".split()
)
AUTH_KEYS = tuple(
    "ordinal object_id kind origin path bytes sha256 authority_role "
    "signer_fingerprint verification_profile row_id".split()
)


def verify_source(raw: bytes) -> tuple[dict[str, Any], bytes, dict[str, Any]]:
    value = strict_json(raw, SOURCE_BYTES_MAX)
    if not isinstance(value, dict):
        raise VerificationError("source row is not an object")
    _exact_keys(value, SOURCE_KEYS, "source row")
    expected = {
        "source_id": EXPECTED_SOURCE_ID, "kind": "ARCHIVE", "project": "rust", "version": "1.97.1",
        "filename": "rustc-1.97.1-src.tar.xz", "initial_origin": "https://static.rust-lang.org",
        "initial_path": "/dist/2026-07-16/rustc-1.97.1-src.tar.xz", "redirect_count": 0,
        "terminal_host": "static.rust-lang.org",
        "terminal_path": "/dist/2026-07-16/rustc-1.97.1-src.tar.xz",
        "expected_size": ARCHIVE_BYTES, "sha256": ARCHIVE_SHA256,
        "authentication_mode": "OPENPGP_SIGNED_CHANNEL_MANIFEST_PLUS_SOURCE_SHA256_V1",
        "authentication_object_count": 5, "index_origin": "https://static.rust-lang.org",
        "index_path": "/dist/channel-rust-1.97.1.toml", "selected_row_size": ARCHIVE_BYTES,
        "selected_row_sha256": ARCHIVE_SHA256,
        "vcs_repository": "https://github.com/rust-lang/rust",
        "vcs_ref": "refs/tags/1.97.1", "tag_object": "bd3cd8fdf9945e13d317642df03363bfa1b4c30e",
        "peeled_commit": "8bab26f4f68e0e26f0bb7960be334d5b520ea452",
        "tree": "80301eeea621f74e1f9eedb2aea738a3c9ffa590",
        "verification_level": "V1_000A_AUTHENTICATED",
        "direct_consumer_count": 2,
    }
    if any(value.get(key) != item for key, item in expected.items()):
        raise VerificationError("frozen source identity mismatch")
    if value["redirects"] != [] or value["direct_consumers"] != ["V1-000B", "V1-000"]:
        raise VerificationError("source dependency closure mismatch")
    descendants = value["invalidation_descendants"]
    if (
        not isinstance(descendants, list)
        or value["invalidation_descendant_count"] != len(descendants)
    ):
        raise VerificationError("source invalidation closure mismatch")
    if value["row_id"] != object_id(
        "tetra.release.native-bootstrap-source-row.v2", value, "row_id"
    ):
        raise VerificationError("source row identity mismatch")
    ids = (
        "AUTH-RUST-1971-MANIFEST",
        "AUTH-RUST-1971-SIGNATURE",
        "AUTH-RUST-RELEASE-KEY",
        EXPECTED_SOURCE_ID,
        "AUTH-RUST-1971-SIDECAR",
    )
    kinds = ("MANIFEST", "SIGNATURE", "KEY", "SOURCE_ARCHIVE", "SIDECAR")
    paths = (
        "/dist/channel-rust-1.97.1.toml",
        "/dist/channel-rust-1.97.1.toml.asc",
        "/rust-key.gpg.ascii",
        "/dist/2026-07-16/rustc-1.97.1-src.tar.xz",
        "/dist/2026-07-16/rustc-1.97.1-src.tar.xz.sha256",
    )
    sizes = (845_916, 801, 5_326, ARCHIVE_BYTES, 90)
    digests = (
        "03569b1886ceb5c05276b50c8431ab111de944cd6140fe1fa7d821dd8e0f29cf",
        "14553bf89b963f1d1f0a92413b91510ed43f8d50c68fe665763747d815022017",
        "e54b09a439647e006b4831eec9785cbaaf3e07ab371c3a6ee6a68e1bdb9fbc6b",
        ARCHIVE_SHA256,
        "42bbd1473d90ff4c54f831ece8e0dae15b7d83c0a5f918a3e274fc780040b503",
    )
    objects = value["authentication_objects"]
    if not isinstance(objects, list) or len(objects) != 5:
        raise VerificationError("authentication closure mismatch")
    for index, row in enumerate(objects):
        _exact_keys(row, AUTH_KEYS, "authentication row")
        actual = tuple(row[key] for key in (
            "ordinal", "object_id", "kind", "origin", "path", "bytes", "sha256",
            "authority_role", "signer_fingerprint", "verification_profile",
        ))
        expected_row = (
            index, ids[index], kinds[index], "https://static.rust-lang.org",
            paths[index], sizes[index], digests[index], "RUST_RELEASE_AUTHORITY",
            "108F66205EAEB0AAA8DD5E1C85AB96E6FA1BE5FE", "OPENPGP_V1",
        )
        if actual != expected_row:
            raise VerificationError("authentication row mismatch")
        if row["row_id"] != object_id("tetra.release.authentication-object.v1", row, "row_id"):
            raise VerificationError("authentication row identity mismatch")
    canonical = jcs(value)
    if raw != canonical:
        raise VerificationError("source row is not canonical JSON")
    return value, canonical, objects[1]


def verify_archive(file: BinaryIO) -> str:
    if not stat.S_ISREG(os.fstat(file.fileno()).st_mode):
        raise VerificationError("archive descriptor is not a regular file")
    file.seek(0)
    digest = hashlib.sha256()
    total = 0
    while True:
        chunk = file.read(1 << 20)
        if not chunk:
            break
        total += len(chunk)
        if total > ARCHIVE_BYTES:
            raise VerificationError("archive byte cap exceeded")
        digest.update(chunk)
    result = digest.hexdigest()
    if total != ARCHIVE_BYTES or result != ARCHIVE_SHA256:
        raise VerificationError("archive identity mismatch")
    file.seek(0)
    return result


def _tar_number(field: bytes) -> int:
    if not field:
        raise VerificationError("empty tar number")
    if field[0] & 0x80:
        if field[0] & 0x40:
            raise VerificationError("negative tar number")
        value = field[0] & 0x3F
        for byte in field[1:]:
            value = value * 256 + byte
            if value > 9_007_199_254_740_991:
                raise VerificationError("tar number overflow")
        return value
    text = field.strip(b" \0")
    if not text:
        return 0
    if any(byte not in b"01234567" for byte in text):
        raise VerificationError("invalid octal tar number")
    return int(text, 8)


def _tar_string(field: bytes) -> bytes:
    index = field.find(b"\0")
    if index < 0:
        return field
    if any(field[index + 1:]):
        raise VerificationError("nonzero tar string padding")
    return field[:index]


def _read_exact(reader: BinaryIO, size: int) -> bytes:
    chunks: list[bytes] = []
    remaining = size
    while remaining:
        chunk = reader.read(remaining)
        if not chunk:
            raise VerificationError("truncated tar stream")
        chunks.append(chunk)
        remaining -= len(chunk)
    return b"".join(chunks)


def _skip_padding(reader: BinaryIO, size: int) -> None:
    padding = (-size) & 511
    if padding and any(_read_exact(reader, padding)):
        raise VerificationError("nonzero tar member padding")


def _pax(data: bytes) -> dict[str, str]:
    result: dict[str, str] = {}
    while data:
        space = data.find(b" ")
        if space <= 0:
            raise VerificationError("malformed PAX record")
        try:
            length = int(data[:space], 10)
        except ValueError as error:
            raise VerificationError("malformed PAX length") from error
        if length <= space + 3 or length > len(data) or data[length - 1] != 10:
            raise VerificationError("malformed PAX length")
        record = data[space + 1:length - 1]
        equal = record.find(b"=")
        if equal <= 0:
            raise VerificationError("malformed PAX key")
        key = record[:equal].decode("ascii", "strict")
        if key not in ("path", "linkpath") or key in result:
            raise VerificationError("unrecognized or duplicate PAX key")
        result[key] = record[equal + 1:].decode("utf-8", "strict")
        data = data[length:]
    return result


def normalize_path(name: str) -> str:
    if "\0" in name or name.startswith("/") or unicodedata.normalize("NFC", name) != name:
        raise VerificationError("member path encoding mismatch")
    if name == EXPECTED_ROOT:
        return "."
    prefix = EXPECTED_ROOT + "/"
    if not name.startswith(prefix):
        raise VerificationError("member top-level root mismatch")
    path = name[len(prefix):]
    encoded = path.encode("utf-8", "strict")
    parts = path.split("/")
    if (
        not path
        or len(encoded) > PATH_BYTES_MAX
        or len(parts) > DEPTH_MAX
        or any(part in ("", ".", "..") for part in parts)
    ):
        raise VerificationError("member path bound or traversal mismatch")
    return path


def raw_link(target: str) -> None:
    if (
        not target
        or len(target.encode("utf-8", "strict")) > TARGET_BYTES_MAX
        or target.startswith("/")
        or "\0" in target
        or unicodedata.normalize("NFC", target) != target
    ):
        raise VerificationError("symlink target encoding mismatch")


def resolve_link(path: str, target: str) -> str:
    raw_link(target)
    stack = path.split("/")[:-1]
    for part in target.split("/"):
        if part in ("", "."):
            continue
        if part == "..":
            if not stack:
                raise VerificationError("symlink target escapes root")
            stack.pop()
        else:
            stack.append(part)
    if not stack:
        raise VerificationError("symlink resolves to reserved root")
    return "/".join(stack)


def parse_tar(reader: BinaryIO, cap: int = ENTRY_COUNT) -> list[Member]:
    result: list[Member] = []
    long_name: str | None = None
    long_link: str | None = None
    pax: dict[str, str] | None = None
    zero_blocks = 0
    while True:
        header = _read_exact(reader, 512)
        if header == b"\0" * 512:
            zero_blocks += 1
            if zero_blocks == 2:
                if any(reader.read()):
                    raise VerificationError("nonzero tar trailer")
                if long_name is not None or long_link is not None or pax is not None:
                    raise VerificationError("dangling tar extension")
                return result
            continue
        zero_blocks = 0
        expected = _tar_number(header[148:156])
        actual = sum(header[:148]) + 8 * 32 + sum(header[156:])
        if expected != actual:
            raise VerificationError("tar checksum mismatch")
        if header[257:263] not in (b"ustar\0", b"ustar "):
            raise VerificationError("unsupported tar format")
        uid, gid = _tar_number(header[108:116]), _tar_number(header[116:124])
        size, mode = _tar_number(header[124:136]), _tar_number(header[100:108])
        _tar_number(header[136:148])
        dev_major, dev_minor = _tar_number(header[329:337]), _tar_number(header[337:345])
        if (
            uid or gid or dev_major or dev_minor
            or _tar_string(header[265:297])
            or _tar_string(header[297:329])
        ):
            raise VerificationError("tar ownership metadata mismatch")
        if size > ONE_FILE_BYTES_MAX or mode & ~0o777:
            raise VerificationError("tar size or mode invalid")
        typeflag = header[156] or ord("0")
        name_raw = _tar_string(header[0:100])
        prefix = _tar_string(header[345:500])
        if prefix:
            name_raw = prefix + b"/" + name_raw
        link_raw = _tar_string(header[157:257])
        if typeflag in (ord("L"), ord("K"), ord("x")):
            if long_name is not None or long_link is not None or pax is not None or size > 4096:
                raise VerificationError("stacked or oversized tar extension")
            data = _read_exact(reader, size)
            _skip_padding(reader, size)
            if typeflag == ord("L"):
                long_name = data.removesuffix(b"\0").decode("utf-8", "strict")
            elif typeflag == ord("K"):
                long_link = data.removesuffix(b"\0").decode("utf-8", "strict")
            else:
                pax = _pax(data)
            continue
        if typeflag == ord("g"):
            raise VerificationError("global PAX header forbidden")
        name = (long_name if long_name is not None else name_raw.decode("utf-8", "strict"))
        link = (long_link if long_link is not None else link_raw.decode("utf-8", "strict"))
        long_name = long_link = None
        if pax is not None:
            name = pax.get("path", name)
            link = pax.get("linkpath", link)
            pax = None
        path = normalize_path(name)
        if typeflag == ord("0"):
            if mode not in (0o644, 0o755):
                raise VerificationError("regular mode invalid")
            digest = hashlib.sha256()
            remaining = size
            while remaining:
                chunk = reader.read(min(1 << 20, remaining))
                if not chunk:
                    raise VerificationError("truncated regular member")
                digest.update(chunk)
                remaining -= len(chunk)
            _skip_padding(reader, size)
            current = Member(path, "REGULAR", mode, size, digest.hexdigest())
        elif typeflag == ord("5"):
            if size or mode != 0o755 or link:
                raise VerificationError("directory header invalid")
            current = Member(path, "DIRECTORY", mode)
        elif typeflag == ord("2"):
            if size or mode != 0o755:
                raise VerificationError("symlink header invalid")
            raw_link(link)
            current = Member(path, "SYMLINK", mode, link_target=link)
        elif typeflag == ord("1"):
            raise VerificationError("hardlink forbidden for exact source")
        else:
            raise VerificationError(f"forbidden tar member type {typeflag!r}")
        result.append(current)
        if len(result) > cap:
            raise VerificationError("archive entry cap exceeded")


def scan_archive(file: BinaryIO) -> list[Member]:
    file.seek(0)
    try:
        with lzma.LZMAFile(file, "rb") as decoded:
            return parse_tar(decoded)
    except lzma.LZMAError as error:
        raise VerificationError(f"invalid XZ stream: {error}") from error


def _pair(left: str, right: str) -> tuple[str, str]:
    return (left, right) if left < right else (right, left)


def validate_exact_collisions(paths: list[str]) -> None:
    folds: dict[str, str] = {}
    collisions: set[tuple[str, str]] = set()
    for path in paths:
        folded = path.casefold()
        prior = folds.get(folded)
        if prior is not None and prior != path:
            collisions.add(_pair(prior, path))
        else:
            folds[folded] = path
    if collisions != {_pair(*pair) for pair in EXACT_CASE_PAIRS}:
        raise VerificationError("case-fold collision allowlist mismatch")


def validate_members(members: list[Member]) -> tuple[list[dict[str, Any]], int]:
    if len(members) != ENTRY_COUNT:
        raise VerificationError("exact entry count mismatch")
    by_path: dict[str, Member] = {}
    directories = regular = symlinks = expanded = 0
    for member in members:
        if member.path in by_path:
            raise VerificationError("duplicate raw path")
        by_path[member.path] = member
        if member.kind == "DIRECTORY":
            directories += 1
        elif member.kind == "REGULAR":
            regular += 1
            expanded += member.size
            if expanded > EXPANDED_BYTES_MAX:
                raise VerificationError("expanded byte cap exceeded")
        elif member.kind == "SYMLINK":
            symlinks += 1
    if (directories, regular, symlinks, expanded) != (
        DIRECTORY_COUNT, REGULAR_COUNT, SYMLINK_COUNT, EXPANDED_BYTES,
    ):
        raise VerificationError("exact member inventory mismatch")
    root = by_path.get(".")
    if root is None or root.kind != "DIRECTORY" or root.mode != 0o755:
        raise VerificationError("reserved root row mismatch")
    validate_exact_collisions(list(by_path))
    for member in members:
        if member.kind != "SYMLINK":
            continue
        resolved = resolve_link(member.path, member.link_target or "")
        target = by_path.get(resolved)
        if target is None or target.kind not in ("DIRECTORY", "REGULAR"):
            raise VerificationError("symlink target is absent or nonterminal")
        member.resolved_target = resolved
    stage = by_path.get(STAGE0_PATH)
    if (
        stage is None
        or stage.kind != "REGULAR"
        or stage.size != STAGE0_BYTES
        or stage.digest != STAGE0_SHA256
    ):
        raise VerificationError("stage0 identity mismatch")
    rows: list[dict[str, Any]] = []
    for ordinal, member in enumerate(sorted(members, key=lambda item: item.path.encode("utf-8"))):
        row: dict[str, Any] = {
            "ordinal": ordinal, "path": member.path, "type": member.kind, "mode": member.mode,
            "bytes": member.size, "sha256": member.digest if member.kind == "REGULAR" else None,
            "link_target": member.link_target if member.kind == "SYMLINK" else None,
            "hardlink_group": None,
        }
        row["row_id"] = object_id("tetra.release.rust-tree-entry-row.v1", row, "row_id")
        rows.append(row)
    return rows, expanded


def _limits() -> dict[str, Any]:
    value = {"schema": LIMIT_SCHEMA, "profile_kind": "RUST_TREE_REPLAY_V1", "cpu_max": 1,
             "wall_seconds": 7200, "rss_bytes": 2_147_483_648, "fd_max": 9, "pids_max": 1,
             "output_bytes": REPORT_BYTES_MAX, "log_bytes": DIAGNOSTIC_BYTES_MAX,
             "instruction_cap": 0, "jobs": 1, "swap_bytes": 0}
    value["limits_id"] = object_id("tetra.release.limit-profile.v1", value, "limits_id")
    return value


def _nonclaims(claims: list[str]) -> dict[str, Any]:
    claims = sorted(claims)
    value = {
        "schema": NONCLAIM_SCHEMA,
        "claim_count": len(claims),
        "claims": claims,
        "ordered_claims_sha256": ordered_digest(
            "tetra.release.nonclaim-set.v1.ordered-rows", claims
        ),
    }
    value["nonclaim_set_id"] = object_id("tetra.release.nonclaim-set.v1", value, "nonclaim_set_id")
    return value


ARTIFACT_KEYS = tuple(
    "kind path bytes sha256 producer producer_sha256 input_set_id rust_signature "
    "binding_id".split()
)


def _leading_object_member(raw: bytes, key: str) -> bytes:
    prefix = b'{"' + key.encode("ascii") + b'":'
    if not raw.startswith(prefix) or len(raw) == len(prefix) or raw[len(prefix)] != ord("{"):
        raise VerificationError(f"candidate {key} is not the leading canonical member")
    start = len(prefix)
    depth = 0
    quoted = escaped = False
    for index in range(start, len(raw)):
        byte = raw[index]
        if quoted:
            if escaped:
                escaped = False
            elif byte == ord("\\"):
                escaped = True
            elif byte == ord('"'):
                quoted = False
            continue
        if byte == ord('"'):
            quoted = True
        elif byte == ord("{"):
            depth += 1
        elif byte == ord("}"):
            depth -= 1
            if depth == 0:
                return raw[start:index + 1]
            if depth < 0:
                break
    raise VerificationError(f"candidate {key} object is truncated")


def reconstruct_manifest(candidate_raw: bytes, source: dict[str, Any], source_raw: bytes,
                         signature: dict[str, Any], archive_digest: str,
                         rows: list[dict[str, Any]], expanded: int) -> tuple[dict[str, Any], bytes]:
    artifact_raw = _leading_object_member(candidate_raw, "archive_binding")
    artifact = strict_json(artifact_raw, SOURCE_BYTES_MAX)
    _exact_keys(artifact, ARTIFACT_KEYS, "archive binding")
    if artifact_raw != jcs(artifact):
        raise VerificationError("candidate archive binding is not canonical JSON")
    source_input = hashlib.sha256(
        struct.pack(">Q", len(source_raw))
        + source_raw
        + struct.pack(">Q", len(archive_digest))
        + archive_digest.encode()
    ).hexdigest()
    actual_binding = tuple(artifact[key] for key in (
        "kind", "path", "bytes", "sha256", "producer", "input_set_id",
        "rust_signature",
    ))
    expected_binding = (
        "SOURCE_ARCHIVE", "rustc-1.97.1-src.tar.xz", ARCHIVE_BYTES,
        archive_digest, "derive-rust-source-tree", source_input, signature,
    )
    if actual_binding != expected_binding:
        raise VerificationError("candidate archive binding mismatch")
    if (
        not _sha(artifact["producer_sha256"])
        or artifact["binding_id"] != object_id(
            "tetra.release.artifact-binding.v1", artifact, "binding_id"
        )
    ):
        raise VerificationError("candidate archive binding identity mismatch")
    expected = {
        "schema": TREE_SCHEMA, "source_row": source, "archive_binding": artifact,
        "root_name": EXPECTED_ROOT, "archive_profile": ACTIVE_PROFILE,
        "entry_count": ENTRY_COUNT, "directory_count": DIRECTORY_COUNT,
        "regular_count": REGULAR_COUNT,
        "symlink_count": SYMLINK_COUNT, "hardlink_group_count": 0, "expanded_bytes": expanded,
        "rows": rows,
        "ordered_rows_sha256": ordered_digest(
            "tetra.release.rust-extracted-tree.v1.ordered-rows", rows
        ),
        "limits": _go_extractor_limits(), "nonclaims": _go_extractor_nonclaims(),
    }
    stage = next(row for row in rows if row["path"] == STAGE0_PATH)
    expected["stage0_row"] = stage
    expected["source_tree_id"] = object_id(
        "tetra.release.rust-extracted-tree.v1", expected, "source_tree_id"
    )
    expected_raw = jcs(expected)
    if candidate_raw != expected_raw:
        raise IndependenceMismatch("independent full manifest reconstruction differs")
    return expected, expected_raw


def _go_extractor_limits() -> dict[str, Any]:
    value = {
        "schema": LIMIT_SCHEMA, "profile_kind": ACTIVE_PROFILE, "cpu_max": 1,
        "wall_seconds": 7200, "rss_bytes": 2_147_483_648, "fd_max": 8,
        "pids_max": 1, "output_bytes": MANIFEST_BYTES_MAX,
        "log_bytes": DIAGNOSTIC_BYTES_MAX, "instruction_cap": 0, "jobs": 1,
        "swap_bytes": 0,
    }
    value["limits_id"] = object_id("tetra.release.limit-profile.v1", value, "limits_id")
    return value


def _go_extractor_nonclaims() -> dict[str, Any]:
    return _nonclaims(["NO_COMPILER_BUILD", "NO_EXTERNAL_PUBLICATION", "NO_G0_BINDING"])


def _verifier_bytes() -> bytes:
    try:
        stat = os.fstat(4)
        if stat.st_size:
            return os.pread(4, stat.st_size, 0)
    except OSError:
        pass
    return Path(__file__).read_bytes()


def _input_set(source_raw: bytes, archive_digest: str, candidate_raw: bytes) -> str:
    digest = hashlib.sha256()
    for value in (source_raw, archive_digest.encode(), candidate_raw):
        digest.update(struct.pack(">Q", len(value)))
        digest.update(value)
    return digest.hexdigest()


def _binding(path: str, raw: bytes, tree_id: str, signature: dict[str, Any]) -> dict[str, Any]:
    value = {"object_kind": "RUST_EXTRACTED_TREE", "schema": OBJECT_BINDING_SCHEMA,
             "object_id": tree_id, "path": path, "bytes": len(raw),
             "sha256": hashlib.sha256(raw).hexdigest(),
             "rust_signature": signature}
    value["binding_id"] = object_id("tetra.release.object-binding.v1", value, "binding_id")
    return value


def build_success_report(source_raw: bytes, archive_digest: str, candidate_raw: bytes,
                         manifest: dict[str, Any], expected_raw: bytes,
                         signature: dict[str, Any]) -> bytes:
    verifier_sha = hashlib.sha256(_verifier_bytes()).hexdigest()
    left = _binding(
        "rust-extracted-tree.v1.json", candidate_raw,
        manifest["source_tree_id"], signature,
    )
    right = _binding(
        "independent-rust-extracted-tree.v1.json", expected_raw,
        manifest["source_tree_id"], signature,
    )
    checks: list[dict[str, Any]] = []
    values = (
        ("SOURCE_ROW_EQUAL", manifest["source_row"]["row_id"], manifest["source_row"]["row_id"]),
        (
            "ARCHIVE_BINDING_EQUAL",
            manifest["archive_binding"]["binding_id"],
            manifest["archive_binding"]["binding_id"],
        ),
        ("ROW_SET_EQUAL", manifest["ordered_rows_sha256"], manifest["ordered_rows_sha256"]),
        ("COUNTERS_EQUAL", "323914/42427/281339/148/0/3487143731",
         "/".join(str(manifest[key]) for key in (
             "entry_count", "directory_count", "regular_count", "symlink_count",
             "hardlink_group_count", "expanded_bytes",
         ))),
        ("ORDERED_DIGEST_EQUAL", manifest["ordered_rows_sha256"], manifest["ordered_rows_sha256"]),
        ("SOURCE_TREE_ID_EQUAL", manifest["source_tree_id"], manifest["source_tree_id"]),
    )
    for ordinal, (kind, expected, actual) in enumerate(values):
        row = {"ordinal": ordinal, "check_kind": kind, "left_binding": left, "right_binding": right,
               "expected": expected, "actual": actual, "result": "PASS"}
        row["row_id"] = object_id("tetra.release.validation-check-row.v1", row, "row_id")
        checks.append(row)
    report = {
        "schema": REPORT_SCHEMA, "validator": "verify-rust-source-tree-v1.py",
        "validator_sha256": verifier_sha, "subject": "rust-extracted-tree.v1",
        "subject_id": manifest["source_tree_id"],
        "input_set_id": _input_set(source_raw, archive_digest, candidate_raw),
        "check_count": len(checks), "checks": checks, "mismatch_count": 0,
        "result": "PASS", "failure": None, "limits": _limits(),
        "nonclaims": _nonclaims([
            "NO_ACCEPTING_ARTIFACT", "NO_EXTERNAL_PUBLICATION",
        ]),
    }
    report["report_id"] = object_id("tetra.release.validation-report.v1", report, "report_id")
    return jcs(report)


def build_failure_report(source_raw: bytes, archive_digest: str, candidate_raw: bytes,
                         error: VerificationError) -> bytes:
    verifier_sha = hashlib.sha256(_verifier_bytes()).hexdigest()
    diagnostic = jcs({"failure": error.failure_class, "message": str(error)})
    if len(diagnostic) > DIAGNOSTIC_BYTES_MAX:
        diagnostic = jcs({"failure": error.failure_class, "message": "diagnostic truncated"})
    diagnostic_sha = hashlib.sha256(diagnostic).hexdigest()
    input_id = _input_set(source_raw, archive_digest, candidate_raw)
    failure = {"schema": FAILURE_SCHEMA, "decision_id": DECISION_ID,
               "producer": "verify-rust-source-tree-v1.py", "producer_sha256": verifier_sha,
               "command_row_id": COMMAND_ROW_ID, "attempt_id": diagnostic_sha,
               "failure_class": error.failure_class, "exit_status": 1, "input_set_id": input_id,
               "diagnostic_bytes": len(diagnostic), "diagnostic_sha256": diagnostic_sha,
               "publication_state": "NO_PUBLICATION", "limits": _limits(),
               "nonclaims": _nonclaims(["NO_ACCEPTING_ARTIFACT", "NO_EXTERNAL_PUBLICATION"])}
    failure["receipt_id"] = object_id("tetra.release.failure-receipt.v1", failure, "receipt_id")
    report = {
        "schema": REPORT_SCHEMA, "validator": "verify-rust-source-tree-v1.py",
        "validator_sha256": verifier_sha, "subject": "rust-extracted-tree.v1",
        "subject_id": hashlib.sha256(candidate_raw).hexdigest(),
        "input_set_id": input_id, "check_count": 0, "checks": [],
        "mismatch_count": 1, "result": "FAIL", "failure": failure,
        "limits": _limits(),
        "nonclaims": _nonclaims([
            "NO_ACCEPTING_ARTIFACT", "NO_EXTERNAL_PUBLICATION",
        ]),
    }
    report["report_id"] = object_id("tetra.release.validation-report.v1", report, "report_id")
    return jcs(report)


def _read_fd(fd: int, limit: int) -> bytes:
    if not stat.S_ISREG(os.fstat(fd).st_mode):
        raise VerificationError("input descriptor is not a regular file")
    duplicate = os.dup(fd)
    try:
        os.lseek(duplicate, 0, os.SEEK_SET)
        result = bytearray()
        while len(result) <= limit:
            chunk = os.read(duplicate, min(1 << 20, limit + 1 - len(result)))
            if not chunk:
                return bytes(result)
            result.extend(chunk)
        raise VerificationError("descriptor byte limit exceeded")
    finally:
        os.close(duplicate)


def _write_new(fd: int, raw: bytes) -> None:
    if len(raw) > REPORT_BYTES_MAX:
        raise VerificationError("report byte cap exceeded")
    status = os.fstat(fd)
    if not stat.S_ISREG(status.st_mode) or status.st_size != 0:
        raise VerificationError("report descriptor is not a new regular file")
    duplicate = os.dup(fd)
    try:
        os.lseek(duplicate, 0, os.SEEK_SET)
        view = memoryview(raw)
        while view:
            count = os.write(duplicate, view)
            if count <= 0:
                raise VerificationError("short report write")
            view = view[count:]
        os.fsync(duplicate)
    finally:
        os.close(duplicate)


def execute(source_fd: int, archive_fd: int, candidate_fd: int, report_fd: int) -> bool:
    source_raw = candidate_raw = b""
    archive_digest = ""
    try:
        if os.fstat(report_fd).st_size != 0:
            raise VerificationError("report descriptor is not new")
        source_raw = _read_fd(source_fd, SOURCE_BYTES_MAX)
        candidate_raw = _read_fd(candidate_fd, MANIFEST_BYTES_MAX)
        source, source_canonical, signature = verify_source(source_raw)
        archive_duplicate = os.dup(archive_fd)
        try:
            archive = os.fdopen(archive_duplicate, "rb", closefd=True)
        except BaseException:
            os.close(archive_duplicate)
            raise
        with archive:
            archive_digest = verify_archive(archive)
            members = scan_archive(archive)
        rows, expanded = validate_members(members)
        del members
        manifest, expected_raw = reconstruct_manifest(candidate_raw, source, source_canonical,
                                                       signature, archive_digest, rows, expanded)
        report = build_success_report(source_canonical, archive_digest, candidate_raw,
                                      manifest, expected_raw, signature)
        if len(report) > REPORT_BYTES_MAX:
            raise VerificationError("validation report byte cap exceeded")
        _write_new(report_fd, report)
        return True
    except VerificationError as error:
        report = build_failure_report(source_raw, archive_digest, candidate_raw, error)
        _write_new(report_fd, report)
        return False
    except (OSError, UnicodeError, ValueError, KeyError, TypeError, StopIteration) as error:
        wrapped = VerificationError(str(error))
        report = build_failure_report(source_raw, archive_digest, candidate_raw, wrapped)
        _write_new(report_fd, report)
        return False


def parse_arguments(arguments: list[str]) -> argparse.Namespace:
    parser = argparse.ArgumentParser(add_help=False)
    parser.add_argument("--source-row-fd", type=int, required=True)
    parser.add_argument("--archive-fd", type=int, required=True)
    parser.add_argument("--candidate-manifest-fd", type=int, required=True)
    parser.add_argument("--report-fd", type=int, required=True)
    parser.add_argument("--expected-source-id", required=True)
    parser.add_argument("--expected-root", required=True)
    parser.add_argument("--archive-profile", required=True)
    options = parser.parse_args(arguments)
    if (
        options.source_row_fd, options.archive_fd,
        options.candidate_manifest_fd, options.report_fd,
    ) != (5, 6, 7, 8):
        raise VerificationError("descriptor profile mismatch")
    if (
        options.expected_source_id, options.expected_root, options.archive_profile,
    ) != (EXPECTED_SOURCE_ID, EXPECTED_ROOT, ARGV_PROFILE):
        raise VerificationError("argument authority mismatch")
    return options


def main(arguments: list[str] | None = None) -> int:
    try:
        options = parse_arguments(sys.argv[1:] if arguments is None else arguments)
    except VerificationError as error:
        print(f"{error.failure_class}: {error}", file=sys.stderr)
        return 1
    success = execute(options.source_row_fd, options.archive_fd,
                      options.candidate_manifest_fd, options.report_fd)
    return 0 if success else 1


if __name__ == "__main__":
    raise SystemExit(main())
