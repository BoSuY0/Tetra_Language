#!/usr/bin/env python3
"""Replay the frozen V1-011 Surface snapshot into an integration worktree."""

from __future__ import annotations

import argparse
import copy
import hashlib
import importlib.util
import json
import os
from pathlib import Path, PurePosixPath
import shutil
import stat
import subprocess
import tempfile
from typing import Any


class ReplayFailure(RuntimeError):
    """The frozen source or destination cannot be replayed exactly."""


ROOT = Path(__file__).resolve().parents[3]
CAPTURE_MODULE = ROOT / "scripts/release/v1_0/capture-v1-011-surface-authority.py"
POLICY_SCHEMA = "tetra.v1.surface-input-policy.v1"
MANIFEST_SCHEMA = "tetra.v1.surface-input-manifest.v1"


def _json_bytes(value: Any) -> bytes:
    return (
        json.dumps(value, ensure_ascii=False, indent=2, sort_keys=True)
        + "\n"
    ).encode("utf-8")


def _sha256(value: bytes) -> str:
    return hashlib.sha256(value).hexdigest()


def _relative(path: str) -> PurePosixPath:
    result = PurePosixPath(path)
    if (
        not path
        or result.is_absolute()
        or ".." in result.parts
        or "." in result.parts
        or result.as_posix() != path
    ):
        raise ReplayFailure(f"unsafe replay path: {path!r}")
    return result


def _target(root: Path, relative: str) -> Path:
    parts = _relative(relative).parts
    current = root
    for part in parts[:-1]:
        current = current / part
        if current.is_symlink():
            raise ReplayFailure(f"symlinked replay ancestor: {relative}")
    target = root.joinpath(*parts)
    if target.is_symlink():
        raise ReplayFailure(f"symlink replay target: {relative}")
    return target


def _validate_authority(authority: dict[str, Any]) -> list[dict[str, Any]]:
    if authority.get("schema") != "tetra.v1.surface-import-authority.v1":
        raise ReplayFailure("Surface authority schema mismatch")
    rows = authority.get("rows")
    if not isinstance(rows, list) or not rows:
        raise ReplayFailure("Surface authority rows are empty")
    paths = [row.get("path") for row in rows]
    if (
        any(not isinstance(path, str) for path in paths)
        or len(paths) != len(set(paths))
        or paths != sorted(paths, key=lambda path: path.encode("utf-8"))
    ):
        raise ReplayFailure("Surface authority paths are invalid or unsorted")
    included = [row for row in rows if row.get("included") is True]
    excluded = [row for row in rows if row.get("included") is False]
    if (
        authority.get("row_count") != len(rows)
        or authority.get("included_count") != len(included)
        or authority.get("excluded_count") != len(excluded)
        or authority.get("upsert_count")
        != sum(row.get("operation") == "UPSERT" for row in included)
        or authority.get("delete_count")
        != sum(row.get("operation") == "DELETE" for row in included)
        or [row.get("path") for row in excluded] != ["GOAL.md"]
    ):
        raise ReplayFailure("Surface authority counts/exclusion mismatch")
    for row in rows:
        _relative(row["path"])
        if row.get("operation") == "UPSERT":
            if not (
                isinstance(row.get("bytes_u64"), str)
                and row["bytes_u64"].isdigit()
                and isinstance(row.get("sha256"), str)
                and len(row["sha256"]) == 64
            ):
                raise ReplayFailure(f"invalid upsert row: {row['path']}")
        elif (
            row.get("operation") != "DELETE"
            or row.get("terminal_state") != "must_be_absent_after_replay"
        ):
            raise ReplayFailure(f"invalid delete row: {row['path']}")
    return rows


def _verify_regular_file(path: Path, row: dict[str, Any], label: str) -> None:
    try:
        info = path.lstat()
    except FileNotFoundError as error:
        raise ReplayFailure(f"{label} upsert is absent: {row['path']}") from error
    if stat.S_ISLNK(info.st_mode) or not stat.S_ISREG(info.st_mode):
        raise ReplayFailure(f"{label} upsert is not a regular file: {row['path']}")
    data = path.read_bytes()
    mode = "100755" if info.st_mode & 0o111 else "100644"
    if (
        str(len(data)) != row["bytes_u64"]
        or _sha256(data) != row["sha256"]
        or mode != row["mode_octal"]
    ):
        raise ReplayFailure(f"{label} upsert binding mismatch: {row['path']}")


def _verify_source(source: Path, rows: list[dict[str, Any]]) -> None:
    for row in rows:
        path = _target(source, row["path"])
        if row["operation"] == "DELETE":
            if path.exists() or path.is_symlink():
                raise ReplayFailure(f"source deletion still exists: {row['path']}")
        else:
            _verify_regular_file(path, row, "source")


def render_policy(authority: dict[str, Any]) -> dict[str, Any]:
    rows = _validate_authority(authority)
    return {
        "schema": POLICY_SCHEMA,
        "authority_content_sha256": _sha256(_json_bytes(authority)),
        "classification_policy": copy.deepcopy(
            authority["classification_policy"]
        ),
        "included_classes": ["SOURCE", "TEST", "VERSIONED_DOC"],
        "excluded_classes": ["WORKFLOW_STATE"],
        "protected_paths": ["GOAL.md"],
        "fail_closed_rules": [
            "REJECT_UNCLASSIFIED_PATH",
            "REJECT_SYMLINK_OR_SYMLINKED_ANCESTOR",
            "REJECT_SOURCE_IDENTITY_DRIFT",
            "REJECT_UPSERT_DIGEST_OR_MODE_DRIFT",
            "REJECT_DELETE_TERMINAL_STATE_DRIFT",
            "REJECT_PROTECTED_PATH_REPLAY",
        ],
        "classified_row_count": len(rows),
    }


def render_manifest(authority: dict[str, Any]) -> dict[str, Any]:
    rows = _validate_authority(authority)
    projected = []
    for row in rows:
        item = copy.deepcopy(row)
        item["replayed"] = row["included"]
        item["result"] = (
            "EXCLUDED_PROTECTED"
            if not row["included"]
            else (
                "VERIFIED_BYTES"
                if row["operation"] == "UPSERT"
                else "VERIFIED_ABSENT"
            )
        )
        projected.append(item)
    return {
        "schema": MANIFEST_SCHEMA,
        "authority_content_sha256": _sha256(_json_bytes(authority)),
        "source": copy.deepcopy(authority["source"]),
        "rows": projected,
        "row_count": len(projected),
        "replayed_count": sum(row["included"] for row in rows),
        "excluded_count": sum(not row["included"] for row in rows),
        "upsert_count": sum(
            row["included"] and row["operation"] == "UPSERT" for row in rows
        ),
        "delete_count": sum(
            row["included"] and row["operation"] == "DELETE" for row in rows
        ),
        "result": "EXACT_REPLAY_VERIFIED",
        "nonclaims": [
            "NO_EXTERNAL_CAPABILITY_RECEIPT",
            "NO_EVIDENCE_PHASE_ACCEPTANCE",
            "NO_REVIEW_OR_PUBLICATION",
        ],
    }


def _stage_file(source: Path, destination: Path, mode_octal: str) -> None:
    destination.parent.mkdir(parents=True, exist_ok=True)
    data = source.read_bytes()
    destination.write_bytes(data)
    destination.chmod(0o755 if mode_octal == "100755" else 0o644)


def _stage_bytes(data: bytes, destination: Path, mode: int = 0o644) -> None:
    destination.parent.mkdir(parents=True, exist_ok=True)
    destination.write_bytes(data)
    destination.chmod(mode)


def _install_file(source: Path, destination: Path, mode_octal: str) -> None:
    destination.parent.mkdir(parents=True, exist_ok=True)
    os.replace(source, destination)
    destination.chmod(0o755 if mode_octal == "100755" else 0o644)


def _backup_file(source: Path, destination: Path) -> str | None:
    if not source.exists():
        return None
    if source.is_symlink() or not source.is_file():
        raise ReplayFailure(f"destination target is not a regular file: {source}")
    info = source.stat()
    mode = "100755" if info.st_mode & 0o111 else "100644"
    _stage_file(source, destination, mode)
    return mode


def _verify_destination(destination: Path, rows: list[dict[str, Any]]) -> None:
    for row in rows:
        if not row["included"]:
            continue
        path = _target(destination, row["path"])
        if row["operation"] == "DELETE":
            if path.exists() or path.is_symlink():
                raise ReplayFailure(
                    f"destination deletion was not applied: {row['path']}"
                )
        else:
            _verify_regular_file(path, row, "destination")


def _output_path(destination: Path, path: Path) -> Path:
    result = path if path.is_absolute() else destination / path
    try:
        result.resolve(strict=False).relative_to(destination.resolve(strict=True))
    except ValueError as error:
        raise ReplayFailure("replay output is outside destination") from error
    return result


def replay(
    source: Path,
    destination: Path,
    authority: dict[str, Any],
    policy_path: Path,
    manifest_path: Path,
) -> dict[str, Any]:
    source = source.resolve(strict=True)
    destination = destination.resolve(strict=True)
    if source == destination:
        raise ReplayFailure("source and destination must differ")
    rows = _validate_authority(authority)
    _verify_source(source, rows)
    policy_path = _output_path(destination, policy_path)
    manifest_path = _output_path(destination, manifest_path)
    protected = {row["path"] for row in rows if not row["included"]}
    output_relatives = {
        policy_path.relative_to(destination).as_posix(),
        manifest_path.relative_to(destination).as_posix(),
    }
    if protected & output_relatives:
        raise ReplayFailure("replay output collides with a protected path")
    included = [row for row in rows if row["included"]]
    target_relatives = {row["path"] for row in included}
    if target_relatives & output_relatives:
        raise ReplayFailure("replay output collides with an imported path")

    stage = Path(tempfile.mkdtemp(
        prefix=".v1-011-surface-replay-", dir=destination.parent
    ))
    staged = stage / "staged"
    backups = stage / "backups"
    backup_modes: dict[str, str | None] = {}
    applied: list[str] = []
    operations = {
        row["path"]: row for row in included
    }
    operations.update({
        policy_path.relative_to(destination).as_posix(): {
            "path": policy_path.relative_to(destination).as_posix(),
            "operation": "UPSERT",
            "mode_octal": "100644",
        },
        manifest_path.relative_to(destination).as_posix(): {
            "path": manifest_path.relative_to(destination).as_posix(),
            "operation": "UPSERT",
            "mode_octal": "100644",
        },
    })
    try:
        for row in included:
            if row["operation"] == "UPSERT":
                _stage_file(
                    _target(source, row["path"]),
                    _target(staged, row["path"]),
                    row["mode_octal"],
                )
        _stage_bytes(
            _json_bytes(render_policy(authority)),
            _target(staged, policy_path.relative_to(destination).as_posix()),
        )
        _stage_bytes(
            _json_bytes(render_manifest(authority)),
            _target(staged, manifest_path.relative_to(destination).as_posix()),
        )
        for relative in operations:
            backup_modes[relative] = _backup_file(
                _target(destination, relative),
                _target(backups, relative),
            )
        for relative, row in operations.items():
            target = _target(destination, relative)
            if row["operation"] == "DELETE":
                if target.exists():
                    target.unlink()
            else:
                _install_file(
                    _target(staged, relative),
                    target,
                    row["mode_octal"],
                )
            applied.append(relative)
        _verify_destination(destination, rows)
        if (
            policy_path.read_bytes() != _json_bytes(render_policy(authority))
            or manifest_path.read_bytes() != _json_bytes(render_manifest(authority))
        ):
            raise ReplayFailure("replay policy/manifest publication mismatch")
    except BaseException:
        for relative in reversed(applied):
            target = _target(destination, relative)
            backup_mode = backup_modes[relative]
            backup = _target(backups, relative)
            if backup_mode is None:
                if target.exists():
                    target.unlink()
            else:
                _install_file(backup, target, backup_mode)
        raise
    finally:
        shutil.rmtree(stage, ignore_errors=True)
    return {
        "status": "PASS",
        "replayed_count": len(included),
        "policy_sha256": _sha256(policy_path.read_bytes()),
        "manifest_sha256": _sha256(manifest_path.read_bytes()),
    }


def check_replay(
    source: Path,
    destination: Path,
    authority: dict[str, Any],
    policy_path: Path,
    manifest_path: Path,
) -> dict[str, Any]:
    source = source.resolve(strict=True)
    destination = destination.resolve(strict=True)
    rows = _validate_authority(authority)
    _verify_source(source, rows)
    _verify_destination(destination, rows)
    policy_path = _output_path(destination, policy_path)
    manifest_path = _output_path(destination, manifest_path)
    if (
        not policy_path.is_file()
        or policy_path.read_bytes() != _json_bytes(render_policy(authority))
    ):
        raise ReplayFailure("published Surface policy is stale")
    if (
        not manifest_path.is_file()
        or manifest_path.read_bytes() != _json_bytes(render_manifest(authority))
    ):
        raise ReplayFailure("published Surface manifest is stale")
    return {
        "status": "PASS",
        "replayed_count": sum(row["included"] for row in rows),
        "policy_sha256": _sha256(policy_path.read_bytes()),
        "manifest_sha256": _sha256(manifest_path.read_bytes()),
    }


def _verify_exact_source(source: Path, authority: dict[str, Any]) -> None:
    spec = importlib.util.spec_from_file_location(
        "capture_v1_011_surface_for_replay", CAPTURE_MODULE
    )
    if spec is None or spec.loader is None:
        raise ReplayFailure("Surface capture module is unavailable")
    module = importlib.util.module_from_spec(spec)
    spec.loader.exec_module(module)
    try:
        captured = module.capture_authority(source)
    except module.AuthorityFailure as error:
        raise ReplayFailure(str(error)) from error
    if captured != authority:
        raise ReplayFailure("live Surface snapshot differs from frozen authority")


def _verify_exact_destination_base(
    destination: Path, authority: dict[str, Any]
) -> None:
    result = subprocess.run(
        ["git", "-C", str(destination), "rev-parse", "HEAD"],
        check=False,
        stdout=subprocess.PIPE,
        stderr=subprocess.PIPE,
        text=True,
    )
    if result.returncode != 0:
        raise ReplayFailure(
            "destination is not a Git worktree: " + result.stderr.strip()
        )
    expected = authority["source"]["commit"]
    if result.stdout.strip() != expected:
        raise ReplayFailure(
            "direct replay requires the exact frozen Surface base; "
            "integrate its task commit into descendants with a three-way merge"
        )


def main() -> int:
    parser = argparse.ArgumentParser()
    parser.add_argument("--source-root", type=Path, required=True)
    parser.add_argument("--destination-root", type=Path, required=True)
    parser.add_argument("--authority", type=Path, required=True)
    parser.add_argument("--policy-out", type=Path, required=True)
    parser.add_argument("--manifest-out", type=Path, required=True)
    modes = parser.add_mutually_exclusive_group(required=True)
    modes.add_argument("--write", action="store_true")
    modes.add_argument("--check", action="store_true")
    args = parser.parse_args()
    try:
        authority = json.loads(args.authority.read_text(encoding="utf-8"))
        _verify_exact_source(args.source_root, authority)
        _verify_exact_destination_base(args.destination_root, authority)
        if args.write:
            result = replay(
                args.source_root,
                args.destination_root,
                authority,
                args.policy_out,
                args.manifest_out,
            )
        else:
            result = check_replay(
                args.source_root,
                args.destination_root,
                authority,
                args.policy_out,
                args.manifest_out,
            )
    except (
        ReplayFailure,
        OSError,
        json.JSONDecodeError,
        KeyError,
        TypeError,
        ValueError,
    ) as error:
        print(f"v1-011-surface-replay: {error}", file=os.sys.stderr)
        return 1
    print(json.dumps(result, sort_keys=True))
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
