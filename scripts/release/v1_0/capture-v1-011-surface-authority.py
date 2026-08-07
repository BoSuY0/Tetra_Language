#!/usr/bin/env python3
"""Capture the exact dirty Surface worktree as V1-011 import authority."""

from __future__ import annotations

import argparse
import hashlib
import json
import os
from pathlib import Path, PurePosixPath
import stat
import subprocess
import tempfile
from typing import Any


class AuthorityFailure(RuntimeError):
    """The Surface snapshot is ambiguous, unsafe, or internally inconsistent."""


SCHEMA = "tetra.v1.surface-import-authority.v1"


def _git(root: Path, *args: str) -> bytes:
    result = subprocess.run(
        ["git", "-C", str(root), *args],
        check=False,
        stdout=subprocess.PIPE,
        stderr=subprocess.PIPE,
        env={**os.environ, "LC_ALL": "C"},
    )
    if result.returncode != 0:
        raise AuthorityFailure(
            f"git {' '.join(args)} failed: "
            f"{result.stderr.decode('utf-8', 'replace').strip()}"
        )
    return result.stdout


def _sha256(value: bytes) -> str:
    return hashlib.sha256(value).hexdigest()


def classify_path(path: str) -> tuple[str, bool]:
    parts = PurePosixPath(path).parts
    if path == "GOAL.md":
        return "WORKFLOW_STATE", False
    if parts and parts[0] == "docs":
        return "VERSIONED_DOC", True
    if (
        path.endswith("_test.go")
        or "testdata" in parts
        or (parts and parts[0] == "benchmarks")
    ):
        return "TEST", True
    return "SOURCE", True


def _safe_path(path: str) -> PurePosixPath:
    value = PurePosixPath(path)
    if (
        not path
        or value.is_absolute()
        or ".." in value.parts
        or "." in value.parts
        or value.as_posix() != path
    ):
        raise AuthorityFailure(f"unsafe Surface path: {path!r}")
    return value


def _tracked_mode(root: Path, path: str) -> str:
    raw = _git(root, "ls-files", "--stage", "-z", "--", path)
    entries = [entry for entry in raw.split(b"\0") if entry]
    if len(entries) != 1:
        raise AuthorityFailure(f"tracked mode is ambiguous: {path}")
    prefix, separator, encoded_path = entries[0].partition(b"\t")
    if not separator or encoded_path.decode("utf-8") != path:
        raise AuthorityFailure(f"tracked mode path mismatch: {path}")
    mode = prefix.split(b" ", 1)[0].decode("ascii")
    if mode not in {"100644", "100755"}:
        raise AuthorityFailure(f"unsupported tracked mode {mode}: {path}")
    return mode


def _working_mode(info: os.stat_result, path: str) -> str:
    if not stat.S_ISREG(info.st_mode):
        raise AuthorityFailure(f"untracked path is not a regular file: {path}")
    return "100755" if info.st_mode & 0o111 else "100644"


def _row_for_path(root: Path, status_code: str, path: str) -> dict[str, Any]:
    relative = _safe_path(path)
    if status_code not in {" M", "M ", "MM", " D", "D ", "??"}:
        raise AuthorityFailure(f"unsupported Surface status {status_code!r}: {path}")
    origin = "untracked" if status_code == "??" else "tracked"
    operation = "DELETE" if "D" in status_code else "UPSERT"
    classification, included = classify_path(path)
    row: dict[str, Any] = {
        "path": path,
        "status": status_code,
        "origin": origin,
        "operation": operation,
        "classification": classification,
        "included": included,
    }
    target = root.joinpath(*relative.parts)
    if operation == "DELETE":
        if target.exists() or target.is_symlink():
            raise AuthorityFailure(f"deleted Surface path still exists: {path}")
        row["mode_octal"] = _tracked_mode(root, path)
        row["terminal_state"] = "must_be_absent_after_replay"
        return row
    try:
        info = target.lstat()
    except FileNotFoundError as error:
        raise AuthorityFailure(f"Surface upsert is absent: {path}") from error
    if stat.S_ISLNK(info.st_mode):
        raise AuthorityFailure(f"Surface symlink is forbidden: {path}")
    if not stat.S_ISREG(info.st_mode):
        raise AuthorityFailure(f"Surface upsert is not a regular file: {path}")
    data = target.read_bytes()
    row.update({
        "mode_octal": _working_mode(info, path),
        "bytes_u64": str(len(data)),
        "sha256": _sha256(data),
    })
    return row


def _status_entries(root: Path) -> tuple[bytes, list[tuple[str, str]]]:
    display = _git(root, "status", "--porcelain=v1", "--untracked-files=all")
    raw = _git(
        root,
        "status",
        "--porcelain=v1",
        "-z",
        "--untracked-files=all",
    )
    entries: list[tuple[str, str]] = []
    for item in raw.split(b"\0"):
        if not item:
            continue
        if len(item) < 4 or item[2:3] != b" ":
            raise AuthorityFailure(f"unsupported porcelain entry: {item!r}")
        status_code = item[:2].decode("ascii")
        path = item[3:].decode("utf-8")
        entries.append((status_code, path))
    if len(display.splitlines()) != len(entries):
        raise AuthorityFailure("porcelain display/NUL entry count mismatch")
    if len({path for _, path in entries}) != len(entries):
        raise AuthorityFailure("duplicate Surface status path")
    return display, entries


def capture_authority(root: Path) -> dict[str, Any]:
    root = root.resolve(strict=True)
    if not root.is_dir():
        raise AuthorityFailure("Surface root is not a directory")
    commit, tree = _git(root, "rev-parse", "HEAD", "HEAD^{tree}").decode().splitlines()
    display, entries = _status_entries(root)
    rows = [_row_for_path(root, status_code, path) for status_code, path in entries]
    rows.sort(key=lambda row: row["path"].encode("utf-8"))
    untracked_names = b"".join(
        path.encode("utf-8") + b"\0"
        for status_code, path in entries
        if status_code == "??"
    )
    binary_diff = _git(root, "diff", "--binary", "--no-ext-diff")
    included = [row for row in rows if row["included"]]
    excluded = [row for row in rows if not row["included"]]
    authority = {
        "schema": SCHEMA,
        "source": {
            "commit": commit,
            "tree": tree,
            "status_sha256": _sha256(display),
            "binary_diff_sha256": _sha256(binary_diff),
            "untracked_names_sha256": _sha256(untracked_names),
        },
        "classification_policy": {
            "workflow_state": ["GOAL.md"],
            "versioned_doc_prefixes": ["docs/"],
            "test_rules": [
                "suffix:_test.go",
                "component:testdata",
                "prefix:benchmarks/",
            ],
            "default": "SOURCE",
            "excluded_classes": ["WORKFLOW_STATE"],
        },
        "rows": rows,
        "row_count": len(rows),
        "included_count": len(included),
        "excluded_count": len(excluded),
        "upsert_count": sum(
            row["operation"] == "UPSERT" for row in included
        ),
        "delete_count": sum(
            row["operation"] == "DELETE" for row in included
        ),
    }
    validate_authority(authority)
    return authority


def validate_authority(authority: dict[str, Any]) -> None:
    if authority.get("schema") != SCHEMA:
        raise AuthorityFailure("Surface authority schema mismatch")
    rows = authority.get("rows")
    if not isinstance(rows, list) or not rows:
        raise AuthorityFailure("Surface authority rows are empty")
    paths = [row.get("path") for row in rows]
    if paths != sorted(paths, key=lambda value: value.encode("utf-8")):
        raise AuthorityFailure("Surface authority rows are not bytewise sorted")
    if len(paths) != len(set(paths)):
        raise AuthorityFailure("Surface authority contains duplicate paths")
    for row in rows:
        classification, included = classify_path(row["path"])
        if (
            row.get("classification") != classification
            or row.get("included") is not included
        ):
            raise AuthorityFailure(
                f"Surface classification drift: {row['path']}"
            )
        if row["operation"] == "UPSERT":
            if not (
                isinstance(row.get("bytes_u64"), str)
                and row["bytes_u64"].isdigit()
                and isinstance(row.get("sha256"), str)
                and len(row["sha256"]) == 64
            ):
                raise AuthorityFailure(f"invalid upsert binding: {row['path']}")
        elif row["operation"] == "DELETE":
            if row.get("terminal_state") != "must_be_absent_after_replay":
                raise AuthorityFailure(f"invalid delete binding: {row['path']}")
        else:
            raise AuthorityFailure(f"invalid operation: {row['path']}")
    included = [row for row in rows if row["included"]]
    excluded = [row for row in rows if not row["included"]]
    counts = {
        "row_count": len(rows),
        "included_count": len(included),
        "excluded_count": len(excluded),
        "upsert_count": sum(row["operation"] == "UPSERT" for row in included),
        "delete_count": sum(row["operation"] == "DELETE" for row in included),
    }
    for key, expected in counts.items():
        if authority.get(key) != expected:
            raise AuthorityFailure(f"Surface authority {key} mismatch")
    if [row["path"] for row in excluded] != ["GOAL.md"]:
        raise AuthorityFailure("GOAL.md must be the sole excluded path")


def _json_bytes(value: Any) -> bytes:
    return (
        json.dumps(value, ensure_ascii=False, indent=2, sort_keys=True)
        + "\n"
    ).encode("utf-8")


def _write_atomic(path: Path, data: bytes) -> None:
    path.parent.mkdir(parents=True, exist_ok=True)
    descriptor, temporary = tempfile.mkstemp(
        prefix=f".{path.name}.", dir=path.parent
    )
    try:
        with os.fdopen(descriptor, "wb") as handle:
            handle.write(data)
            handle.flush()
            os.fsync(handle.fileno())
        os.replace(temporary, path)
    finally:
        try:
            os.unlink(temporary)
        except FileNotFoundError:
            pass


def main() -> int:
    parser = argparse.ArgumentParser()
    parser.add_argument("--surface-root", type=Path, required=True)
    parser.add_argument("--out", type=Path, required=True)
    parser.add_argument("--check", action="store_true")
    args = parser.parse_args()
    expected = _json_bytes(capture_authority(args.surface_root))
    if args.check:
        if not args.out.is_file() or args.out.read_bytes() != expected:
            raise AuthorityFailure("published Surface authority is stale")
    else:
        _write_atomic(args.out, expected)
    print(json.dumps({
        "status": "PASS",
        "authority_sha256": _sha256(expected),
        "path": str(args.out),
    }, sort_keys=True))
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
