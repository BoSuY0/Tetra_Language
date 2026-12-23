#!/usr/bin/env python3
"""Replay the digest-verified v1 authority allowlist into a disposable worktree."""

from __future__ import annotations

import argparse
import hashlib
import json
import os
import stat
import subprocess
import sys
from pathlib import Path, PurePosixPath


def fail(message: str) -> "NoReturn":
    raise ValueError(message)


def canonical_relative(raw: object) -> PurePosixPath:
    if not isinstance(raw, str) or not raw or raw.startswith("/") or "\\" in raw:
        fail(f"noncanonical authority path: {raw!r}")
    path = PurePosixPath(raw)
    if raw != path.as_posix() or any(part in {"", ".", ".."} for part in path.parts):
        fail(f"noncanonical authority path: {raw!r}")
    return path


def content_root(rows: list[dict[str, object]]) -> str:
    preimage = b"".join(
        row["path"].encode("utf-8")
        + b"\0"
        + row["sha256"].encode("ascii")
        + b"\0"
        + str(row["bytes"]).encode("ascii")
        + b"\n"
        for row in sorted(rows, key=lambda item: item["path"])
    )
    return hashlib.sha256(preimage).hexdigest()


def regular_bytes(root: Path, relative: PurePosixPath) -> bytes:
    current = root
    for part in relative.parts[:-1]:
        current = current / part
        info = current.lstat()
        if stat.S_ISLNK(info.st_mode) or not stat.S_ISDIR(info.st_mode):
            fail(f"authority parent is not a real directory: {relative}")
    source = root.joinpath(*relative.parts)
    info = source.lstat()
    if stat.S_ISLNK(info.st_mode) or not stat.S_ISREG(info.st_mode):
        fail(f"authority source is not a regular file: {relative}")
    return source.read_bytes()


def ensure_destination_parent(root: Path, relative: PurePosixPath) -> Path:
    current = root
    for part in relative.parts[:-1]:
        current = current / part
        if current.exists():
            info = current.lstat()
            if stat.S_ISLNK(info.st_mode) or not stat.S_ISDIR(info.st_mode):
                fail(f"destination parent is not a real directory: {relative}")
        else:
            current.mkdir(mode=0o755)
    return root.joinpath(*relative.parts)


def verify_detached_worktree(destination: Path, audit_parent: str) -> None:
    result = subprocess.run(
        ["git", "-C", str(destination), "symbolic-ref", "-q", "HEAD"],
        check=False,
        stdout=subprocess.PIPE,
        stderr=subprocess.PIPE,
        text=True,
    )
    if result.returncode == 0:
        fail("destination must be a detached disposable worktree")
    inside = subprocess.run(
        ["git", "-C", str(destination), "rev-parse", "--is-inside-work-tree"],
        check=True,
        stdout=subprocess.PIPE,
        stderr=subprocess.PIPE,
        text=True,
    ).stdout.strip()
    if inside != "true":
        fail("destination is not a Git worktree")
    head = subprocess.run(
        ["git", "-C", str(destination), "rev-parse", "HEAD"],
        check=True,
        stdout=subprocess.PIPE,
        stderr=subprocess.PIPE,
        text=True,
    ).stdout.strip()
    if head != audit_parent:
        fail("destination HEAD does not equal authority audit_parent")
    status = subprocess.run(
        [
            "git", "-C", str(destination), "status", "--porcelain=v1",
            "--untracked-files=all",
        ],
        check=True,
        stdout=subprocess.PIPE,
        stderr=subprocess.PIPE,
        text=True,
    ).stdout
    if status:
        fail("destination disposable worktree is not clean")


def main() -> int:
    parser = argparse.ArgumentParser()
    parser.add_argument("--manifest", required=True, type=Path)
    parser.add_argument("--source", required=True, type=Path)
    parser.add_argument("--destination", required=True, type=Path)
    args = parser.parse_args()

    source = args.source.resolve(strict=True)
    destination = args.destination.resolve(strict=True)
    if source == destination or source in destination.parents or destination in source.parents:
        fail("source and destination must be disjoint roots")
    manifest = json.loads(args.manifest.read_text(encoding="utf-8"))
    if manifest.get("schema") != "tetra.v1.authority-manifest.v1":
        fail("authority manifest schema mismatch")
    audit_parent = manifest.get("audit_parent")
    if not isinstance(audit_parent, str) or len(audit_parent) != 40 or any(
        character not in "0123456789abcdef" for character in audit_parent
    ):
        fail("authority audit_parent is not a lowercase SHA-1")
    verify_detached_worktree(destination, audit_parent)
    rows = manifest.get("files")
    if not isinstance(rows, list) or not rows:
        fail("authority manifest has no files")
    if content_root(rows) != manifest.get("content_root_sha256"):
        fail("authority content root mismatch")

    prepared: list[tuple[PurePosixPath, bytes, int]] = []
    seen: set[str] = set()
    for row in rows:
        if not isinstance(row, dict) or set(row) != {"path", "sha256", "bytes"}:
            fail("authority row has wrong fields")
        relative = canonical_relative(row["path"])
        if relative.as_posix() in seen:
            fail(f"duplicate authority path: {relative}")
        for prior in seen:
            prior_path = PurePosixPath(prior)
            if prior_path in relative.parents or relative in prior_path.parents:
                fail(f"overlapping authority paths: {prior_path} and {relative}")
        seen.add(relative.as_posix())
        data = regular_bytes(source, relative)
        expected_size = row["bytes"]
        expected_digest = row["sha256"]
        if not isinstance(expected_size, int) or expected_size < 0:
            fail(f"invalid authority byte count: {relative}")
        if len(data) != expected_size or hashlib.sha256(data).hexdigest() != expected_digest:
            fail(f"authority source digest mismatch: {relative}")
        mode = source.joinpath(*relative.parts).stat().st_mode & 0o777
        target = destination.joinpath(*relative.parts)
        if target.exists() or target.is_symlink():
            info = target.lstat()
            if stat.S_ISLNK(info.st_mode) or not stat.S_ISREG(info.st_mode):
                fail(f"destination target is not a regular file: {relative}")
        prepared.append((relative, data, mode))

    for relative, data, mode in prepared:
        target = ensure_destination_parent(destination, relative)
        if target.exists() and stat.S_ISLNK(target.lstat().st_mode):
            fail(f"destination target is a symlink: {relative}")
        temporary = target.with_name(target.name + ".authority-replay.tmp")
        if temporary.exists():
            fail(f"temporary replay target already exists: {relative}")
        descriptor = os.open(
            temporary,
            os.O_WRONLY | os.O_CREAT | os.O_EXCL | getattr(os, "O_NOFOLLOW", 0),
            mode,
        )
        try:
            with os.fdopen(descriptor, "wb", closefd=True) as stream:
                stream.write(data)
                stream.flush()
                os.fsync(stream.fileno())
            os.replace(temporary, target)
        finally:
            if temporary.exists():
                temporary.unlink()

    print(
        json.dumps(
            {
                "schema": "tetra.v1.authority-replay-result.v1",
                "content_root_sha256": manifest["content_root_sha256"],
                "file_count": len(prepared),
                "destination": str(destination),
            },
            sort_keys=True,
            separators=(",", ":"),
        )
    )
    return 0


if __name__ == "__main__":
    try:
        raise SystemExit(main())
    except (OSError, ValueError, subprocess.SubprocessError, json.JSONDecodeError) as exc:
        print(f"authority replay failed: {exc}", file=sys.stderr)
        raise SystemExit(1) from exc
