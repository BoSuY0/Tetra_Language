#!/usr/bin/env python3
"""Check and refresh Tetra's Graphify and CodeGraph indexes safely."""

from __future__ import annotations

import argparse
import atexit
import base64
import hashlib
import importlib.util
import importlib.metadata
import json
import mmap
import os
import platform
import re
import shlex
import shutil
import stat
import subprocess
import sys
import tempfile
from concurrent.futures import ThreadPoolExecutor
from contextlib import contextmanager
from dataclasses import asdict, dataclass, replace
from pathlib import Path
from typing import Any, Iterable, Iterator


ROOT = Path(__file__).absolute().parents[2]
SEMANTIC_TYPES = frozenset({"document", "paper", "image"})
COVERAGE_ONLY_TYPES = frozenset({"video"})
MAX_DISPLAY_PATHS = 12
GRAPH_WARNING_BYTES = 112 * 1024 * 1024
GRAPH_HARD_LIMIT_BYTES = 128 * 1024 * 1024
GRAPH_STREAM_THRESHOLD_BYTES = GRAPH_WARNING_BYTES
GRAPH_COMPACTION_INPUT_LIMIT_BYTES = 256 * 1024 * 1024
RAW_TOKEN_PREFILTER_LIMIT = 64
SOURCE_INDEX_NAME = ".tetra-source-index.json"
CHECK_RECEIPT_NAME = ".tetra-check-receipt.json"
REPOSITORY_LINK_MANIFEST = "docs/contracts/knowledge_graph_links.v1.json"
REPOSITORY_LINK_ORIGIN = "repository-link"
CHECK_RECEIPT_SCHEMA = 5
SOURCE_INDEX_SCHEMA = 3
GRAPHIFY_VERSION = "0.9.33"
CODEGRAPH_VERSION = "1.5.0"
REMOTE_SOURCE = re.compile(r"^[A-Za-z][A-Za-z0-9+.\-]+://?")
HISTORICAL_RELEASE_JSON = re.compile(
    r"^(docs/contracts/release/.+)\.v([1-9][0-9]*)(\.schema)?\.json$"
)

_graphify_scan_temp: tempfile.TemporaryDirectory[str] | None = None


@dataclass(frozen=True)
class GraphSourceState:
    sources: frozenset[str]
    semantic_sources: frozenset[str]


@dataclass(frozen=True)
class GraphifyState:
    index_present: bool
    graph_bytes: int
    graph_limit_exceeded: bool
    local_stale: tuple[str, ...]
    semantic_stale: tuple[str, ...]
    semantic_uncovered: tuple[str, ...]
    deleted: tuple[str, ...]
    renamed: tuple[str, ...]
    stale_graph_sources: tuple[str, ...]
    excluded: tuple[str, ...]
    ignored: tuple[str, ...]
    pruned_noise_dirs: tuple[str, ...]
    uncovered: tuple[str, ...]
    walk_errors: tuple[str, ...]
    index_errors: tuple[str, ...]

    @property
    def stale(self) -> bool:
        return not self.index_present or self.graph_limit_exceeded or bool(
            self.local_stale
            or self.semantic_stale
            or self.deleted
            or self.stale_graph_sources
            or self.walk_errors
            or self.index_errors
        )

    @property
    def local_refresh_required(self) -> bool:
        return not self.index_present or bool(
            self.local_stale
            or self.semantic_stale
            or self.deleted
            or self.stale_graph_sources
            or self.index_errors
        )


@dataclass(frozen=True)
class CodeGraphState:
    available: bool
    stale: bool
    detail: str
    uninitialized: bool = False


@dataclass(frozen=True)
class CodeGraphRuntime:
    command: tuple[str, ...]
    version: str


@dataclass(frozen=True)
class RefreshResult:
    graphify: GraphifyState
    codegraph: CodeGraphState


@dataclass(frozen=True)
class GraphifyScanPolicy:
    skip_files: frozenset[str]
    is_noise_dir: Any
    is_sensitive: Any
    is_ignored: Any
    load_dir_ignore: Any
    load_ignore: Any
    parse_ignore_line: Any


def _normalise_entry(raw: Any) -> dict[str, Any]:
    if isinstance(raw, (int, float)):
        return {"mtime": raw, "ast_hash": "", "semantic_hash": ""}
    if not isinstance(raw, dict):
        return {"mtime": 0, "ast_hash": "", "semantic_hash": ""}
    if "hash" in raw and "ast_hash" not in raw:
        return {
            "mtime": raw.get("mtime", 0),
            "ast_hash": raw.get("hash", ""),
            "semantic_hash": "",
        }
    return {
        "mtime": raw.get("mtime", 0),
        "ast_hash": raw.get("ast_hash", ""),
        "semantic_hash": raw.get("semantic_hash", ""),
    }


def _lexical_absolute(path: Path | str, root: Path | None = None) -> Path:
    candidate = Path(path)
    if not candidate.is_absolute():
        candidate = (root or Path.cwd()) / candidate
    return Path(os.path.abspath(os.path.normpath(os.fspath(candidate))))


def load_manifest(root: Path) -> dict[Path, dict[str, Any]]:
    manifest_path = root / "graphify-out" / "manifest.json"
    try:
        raw = json.loads(manifest_path.read_text(encoding="utf-8"))
    except (OSError, json.JSONDecodeError):
        return {}
    if not isinstance(raw, dict):
        return {}
    result: dict[Path, dict[str, Any]] = {}
    for name, entry in raw.items():
        result[_lexical_absolute(name, root)] = _normalise_entry(entry)
    return result


def _md5(path: Path) -> str:
    digest = hashlib.md5(usedforsecurity=False)
    with path.open("rb") as source:
        for chunk in iter(lambda: source.read(1024 * 1024), b""):
            digest.update(chunk)
    return digest.hexdigest()


def _sha256(path: Path) -> str:
    digest = hashlib.sha256()
    with path.open("rb") as source:
        for chunk in iter(lambda: source.read(1024 * 1024), b""):
            digest.update(chunk)
    return digest.hexdigest()


def _hash_files(paths: Iterable[Path]) -> dict[Path, str]:
    unique = sorted(set(paths))

    def hash_one(path: Path) -> tuple[Path, str]:
        try:
            return path, _md5(path)
        except OSError:
            return path, ""

    with ThreadPoolExecutor() as pool:
        return dict(pool.map(hash_one, unique))


def _display_path(path: Path | str, root: Path) -> str:
    candidate = _lexical_absolute(path, root)
    try:
        return candidate.relative_to(_lexical_absolute(root)).as_posix()
    except ValueError:
        return os.fspath(candidate)


def _mtime_matches(path: Path, entry: dict[str, Any]) -> bool:
    stored = entry.get("mtime")
    if isinstance(stored, dict):
        stored = stored.get("mtime")
    if not isinstance(stored, (int, float)):
        return False
    try:
        return path.stat().st_mtime == stored
    except OSError:
        return False


def _graph_stat(path: Path) -> tuple[int, int]:
    stat = path.stat()
    return stat.st_size, stat.st_mtime_ns


def _git_output(root: Path, *arguments: str) -> bytes:
    environment = dict(os.environ)
    environment["GIT_OPTIONAL_LOCKS"] = "0"
    result = subprocess.run(
        ["git", *arguments],
        cwd=root,
        env=environment,
        stdin=subprocess.DEVNULL,
        stdout=subprocess.PIPE,
        stderr=subprocess.PIPE,
        check=False,
    )
    if result.returncode != 0:
        detail = result.stderr.decode("utf-8", errors="replace").strip()
        raise RuntimeError(f"git {' '.join(arguments)} failed: {detail}")
    return result.stdout


def _null_paths(value: bytes) -> tuple[str, ...]:
    return tuple(
        item.decode("utf-8", errors="surrogateescape")
        for item in value.split(b"\0")
        if item
    )


def _git_standard_ignored_paths(
    root: Path, relative_paths: Iterable[str]
) -> frozenset[str]:
    encoded = tuple(
        path.encode("utf-8", errors="surrogateescape") for path in relative_paths
    )
    if not encoded:
        return frozenset()
    environment = dict(os.environ)
    environment["GIT_OPTIONAL_LOCKS"] = "0"
    result = subprocess.run(
        ["git", "check-ignore", "--no-index", "-z", "--stdin"],
        cwd=root,
        env=environment,
        input=b"\0".join(encoded) + b"\0",
        stdout=subprocess.PIPE,
        stderr=subprocess.PIPE,
        check=False,
    )
    if result.returncode not in (0, 1):
        detail = result.stderr.decode("utf-8", errors="replace").strip()
        raise RuntimeError(f"git check-ignore failed: {detail}")
    return frozenset(_null_paths(result.stdout))


def _worktree_changed_paths(root: Path) -> tuple[str, ...]:
    changed = set(
        _null_paths(_git_output(root, "diff", "--name-only", "-z", "HEAD", "--", "."))
    )
    changed.update(
        _null_paths(
            _git_output(root, "ls-files", "--others", "--exclude-standard", "-z")
        )
    )
    return tuple(sorted(changed))


def _fingerprint_entry(root: Path, relative: str) -> bytes:
    path = root / relative
    try:
        metadata = path.lstat()
    except FileNotFoundError:
        return b"deleted\0"
    mode = metadata.st_mode & 0o777
    if stat.S_ISLNK(metadata.st_mode):
        return b"symlink\0" + os.readlink(path).encode(
            "utf-8", errors="surrogateescape"
        )
    if stat.S_ISREG(metadata.st_mode):
        return b"file\0" + str(mode).encode("ascii") + b"\0" + bytes.fromhex(
            _sha256(path)
        )
    return b"unsupported\0" + str(metadata.st_mode).encode("ascii")


def _worktree_fingerprint(root: Path) -> str:
    digest = hashlib.sha256()
    digest.update(_git_output(root, "rev-parse", "--verify", "HEAD").strip())
    changed = set(_worktree_changed_paths(root))
    special: set[str] = set()
    build_config = root / "graphify-out" / ".graphify_build.json"
    if build_config.exists() or build_config.is_symlink():
        special.add("graphify-out/.graphify_build.json")
    memory = root / "graphify-out" / "memory"
    if memory.is_dir() and not memory.is_symlink():
        special.update(
            path.relative_to(root).as_posix()
            for path in memory.rglob("*")
            if path.is_file() or path.is_symlink()
        )
    for relative in sorted(changed | special):
        digest.update(relative.encode("utf-8", errors="surrogateescape"))
        digest.update(b"\0")
        digest.update(_fingerprint_entry(root, relative))
        digest.update(b"\0")
    return digest.hexdigest()


def _graph_artifact_binding(root: Path) -> dict[str, object]:
    graph = root / "graphify-out" / "graph.json"
    manifest = root / "graphify-out" / "manifest.json"
    if graph.is_symlink() or manifest.is_symlink():
        raise RuntimeError("Graphify graph and manifest must not be symbolic links")
    return {
        "graphSha256": _sha256(graph),
        "manifestSha256": _sha256(manifest),
    }


def _state_from_json(value: object) -> GraphifyState | None:
    if not isinstance(value, dict):
        return None
    expected = set(GraphifyState.__dataclass_fields__)
    if set(value) != expected:
        return None
    if not isinstance(value.get("index_present"), bool):
        return None
    if not isinstance(value.get("graph_bytes"), int):
        return None
    if not isinstance(value.get("graph_limit_exceeded"), bool):
        return None
    converted: dict[str, object] = dict(value)
    for field in expected - {
        "index_present",
        "graph_bytes",
        "graph_limit_exceeded",
    }:
        items = value.get(field)
        if not isinstance(items, list) or not all(
            isinstance(item, str) for item in items
        ):
            return None
        converted[field] = tuple(items)
    try:
        return GraphifyState(**converted)
    except TypeError:
        return None


def _tetra_command(root: Path) -> str:
    configured = os.environ.get("GRAPHIFY_TETRA_BIN", "").strip()
    if configured:
        return configured
    local = root / "tetra"
    if not local.is_symlink() and local.is_file() and os.access(local, os.X_OK):
        return shlex.quote(os.fspath(local.absolute()))
    executable = shutil.which("tetra")
    return shlex.quote(executable) if executable else ""


def _compiler_binding(root: Path) -> dict[str, str | None]:
    command = _tetra_command(root)
    if not command:
        return {"command": "go run ./cli/cmd/tetra"}
    program = shlex.split(command)[0]
    path = root / program if "/" in program else Path(shutil.which(program) or program)
    return {"command": command, "sha256": _optional_sha256(path.resolve())}


def _load_check_receipt(root: Path) -> GraphifyState | None:
    path = root / "graphify-out" / CHECK_RECEIPT_NAME
    try:
        if path.is_symlink() or not path.is_file():
            return None
        payload = json.loads(path.read_text(encoding="utf-8"))
        if not isinstance(payload, dict) or payload.get("schemaVersion") != CHECK_RECEIPT_SCHEMA:
            return None
        if payload.get("tetraCompiler") != _compiler_binding(root):
            return None
        if payload.get("worktreeSha256") != _worktree_fingerprint(root):
            return None
        if payload.get("artifacts") != _graph_artifact_binding(root):
            return None
        return _state_from_json(payload.get("graphify"))
    except (OSError, RuntimeError, ValueError, json.JSONDecodeError):
        return None


def _write_check_receipt(root: Path, state: GraphifyState) -> bool:
    path = root / "graphify-out" / CHECK_RECEIPT_NAME
    temporary_name: str | None = None
    try:
        payload = {
            "schemaVersion": CHECK_RECEIPT_SCHEMA,
            "tetraCompiler": _compiler_binding(root),
            "worktreeSha256": _worktree_fingerprint(root),
            "artifacts": _graph_artifact_binding(root),
            "graphify": asdict(state),
        }
        with tempfile.NamedTemporaryFile(
            mode="w",
            encoding="utf-8",
            dir=path.parent,
            prefix=f".{path.name}.",
            suffix=".tmp",
            delete=False,
        ) as temporary:
            json.dump(payload, temporary, indent=2, sort_keys=True)
            temporary.write("\n")
            temporary.flush()
            os.fsync(temporary.fileno())
            temporary_name = temporary.name
        Path(temporary_name).replace(path)
        return True
    except (OSError, RuntimeError, ValueError):
        return False
    finally:
        if temporary_name:
            Path(temporary_name).unlink(missing_ok=True)


def _normalise_graph_source(raw: str, root: Path) -> str | None:
    if not raw or REMOTE_SOURCE.match(raw):
        return None
    base = os.path.abspath(os.fspath(root))
    candidate = os.path.normpath(raw)
    if not os.path.isabs(candidate):
        if candidate != ".." and not candidate.startswith(f"..{os.sep}"):
            return candidate.replace(os.sep, "/")
        candidate = os.path.abspath(os.path.join(base, candidate))
    else:
        candidate = os.path.abspath(candidate)
    prefix = f"{base}{os.sep}"
    if candidate == base:
        return "."
    if candidate.startswith(prefix):
        return candidate[len(prefix):].replace(os.sep, "/")
    return candidate


def _load_source_index(index_path: Path, graph_path: Path) -> GraphSourceState | None:
    try:
        if index_path.is_symlink() or not index_path.is_file():
            return None
        payload = json.loads(index_path.read_text(encoding="utf-8"))
        graph_bytes, graph_mtime_ns = _graph_stat(graph_path)
        if (
            not isinstance(payload, dict)
            or payload.get("schemaVersion") != SOURCE_INDEX_SCHEMA
            or payload.get("graphBytes") != graph_bytes
            or payload.get("graphMtimeNs") != graph_mtime_ns
            or payload.get("graphSha256") != _sha256(graph_path)
        ):
            return None
        sources = payload.get("sources")
        semantic_sources = payload.get("semanticSources")
        if (
            not isinstance(sources, list)
            or not all(isinstance(item, str) for item in sources)
            or not isinstance(semantic_sources, list)
            or not all(isinstance(item, str) for item in semantic_sources)
        ):
            return None
        return GraphSourceState(frozenset(sources), frozenset(semantic_sources))
    except (OSError, ValueError, json.JSONDecodeError):
        return None


def _write_source_index(
    index_path: Path,
    graph_path: Path,
    state: GraphSourceState,
) -> None:
    graph_bytes, graph_mtime_ns = _graph_stat(graph_path)
    payload = {
        "schemaVersion": SOURCE_INDEX_SCHEMA,
        "graphBytes": graph_bytes,
        "graphMtimeNs": graph_mtime_ns,
        "graphSha256": _sha256(graph_path),
        "sources": sorted(state.sources),
        "semanticSources": sorted(state.semantic_sources),
    }
    index_path.parent.mkdir(parents=True, exist_ok=True)
    temporary_name: str | None = None
    try:
        with tempfile.NamedTemporaryFile(
            mode="w",
            encoding="utf-8",
            dir=index_path.parent,
            prefix=f".{index_path.name}.",
            suffix=".tmp",
            delete=False,
        ) as temporary:
            json.dump(payload, temporary, indent=2, sort_keys=True)
            temporary.write("\n")
            temporary.flush()
            os.fsync(temporary.fileno())
            temporary_name = temporary.name
        Path(temporary_name).replace(index_path)
    finally:
        if temporary_name:
            Path(temporary_name).unlink(missing_ok=True)


def load_graph_sources(root: Path, *, persist: bool = False) -> GraphSourceState:
    graph_path = root / "graphify-out" / "graph.json"
    index_path = graph_path.parent / SOURCE_INDEX_NAME
    if graph_path.is_symlink():
        raise RuntimeError("Graphify graph must not be a symbolic link")
    cached = _load_source_index(index_path, graph_path)
    if cached is not None:
        return cached
    try:
        payload = json.loads(graph_path.read_text(encoding="utf-8"))
    except (OSError, json.JSONDecodeError) as error:
        raise RuntimeError(f"cannot read Graphify graph sources: {error}") from error
    if not isinstance(payload, dict):
        raise RuntimeError("Graphify graph root must be an object")
    _validate_graph_payload(payload)

    sources: set[str] = set()
    semantic_sources: set[str] = set()
    for bucket in ("nodes", "links", "edges", "hyperedges"):
        items = payload.get(bucket, [])
        if not isinstance(items, list):
            continue
        for item in items:
            if not isinstance(item, dict):
                continue
            raw = item.get("source_file")
            if not isinstance(raw, str):
                continue
            source = _normalise_graph_source(raw, root)
            if source is None:
                continue
            sources.add(source)
            if not _is_ast_item(item):
                semantic_sources.add(source)
    state = GraphSourceState(frozenset(sources), frozenset(semantic_sources))
    if persist:
        _write_source_index(index_path, graph_path, state)
    return state


def analyse_detection(
    root: Path,
    detection: dict[str, Any],
    manifest: dict[Path, dict[str, Any]],
    graph_sources: GraphSourceState | None = None,
    force_hash_paths: frozenset[Path] = frozenset(),
) -> GraphifyState:
    graph_sources = graph_sources or GraphSourceState(frozenset(), frozenset())
    files_by_type = detection.get("files", {})
    typed_paths: dict[Path, str] = {}
    for file_type, names in files_by_type.items():
        for name in names:
            typed_paths[_lexical_absolute(name, root)] = file_type

    hash_candidates = {
        path
        for path in typed_paths
        if path in force_hash_paths
        or path not in manifest
        or not _mtime_matches(path, manifest[path])
    }
    hashes = _hash_files(hash_candidates)
    local_stale: list[str] = []
    semantic_stale: list[str] = []
    semantic_uncovered: list[str] = []
    changed_hashes: dict[str, list[str]] = {}
    for path, file_type in typed_paths.items():
        display = _display_path(path, root)
        entry = manifest.get(path, {})
        current_hash = hashes.get(path)
        if current_hash:
            changed_hashes.setdefault(current_hash, []).append(display)

        ast_hash = entry.get("ast_hash", "")
        ast_hash_current = bool(ast_hash) and (
            current_hash == ast_hash
            if current_hash is not None
            else _mtime_matches(path, entry)
        )
        if (
            file_type not in SEMANTIC_TYPES
            and file_type not in COVERAGE_ONLY_TYPES
            and not ast_hash_current
        ):
            local_stale.append(display)

        semantic_hash = entry.get("semantic_hash", "")
        has_semantic_nodes = display in graph_sources.semantic_sources
        content_changed = (
            path not in manifest
            or (
                current_hash is not None
                and (
                    not current_hash
                    or current_hash not in {ast_hash, semantic_hash}
                )
            )
            or (current_hash is None and not _mtime_matches(path, entry))
        )
        semantic_hash_current = bool(semantic_hash) and (
            current_hash == semantic_hash
            if current_hash is not None
            else _mtime_matches(path, entry)
        )
        if has_semantic_nodes:
            if not semantic_hash_current:
                semantic_stale.append(display)
        elif file_type in SEMANTIC_TYPES:
            if semantic_hash or content_changed:
                semantic_stale.append(display)
            else:
                semantic_uncovered.append(display)

    current_paths = set(typed_paths)
    deleted_paths = sorted(
        path for path in manifest if path not in current_paths and not path.exists()
    )
    excluded_paths = sorted(
        path for path in manifest if path not in current_paths and path.exists()
    )

    deleted: list[str] = []
    renamed: list[str] = []
    for path in deleted_paths:
        display = _display_path(path, root)
        deleted.append(display)
        entry = manifest[path]
        old_hashes = {
            value
            for value in (entry.get("ast_hash", ""), entry.get("semantic_hash", ""))
            if value
        }
        matches = sorted(
            candidate
            for old_hash in old_hashes
            for candidate in changed_hashes.get(old_hash, [])
        )
        if matches:
            renamed.append(f"{display} -> {matches[0]}")

    unclassified = {
        _display_path(item, root) for item in detection.get("unclassified", [])
    }
    coverage_only = {
        _display_path(path, root)
        for path, file_type in typed_paths.items()
        if file_type in COVERAGE_ONLY_TYPES
    }
    skipped_sensitive = {
        _display_path(str(item).split(" [", 1)[0], root)
        for item in detection.get("skipped_sensitive", [])
    }
    current_source_names = {
        _display_path(path, root) for path in current_paths
    } | unclassified
    stale_graph_sources = sorted(
        source
        for source in graph_sources.sources
        if Path(source).is_absolute() or source not in current_source_names
    )

    graph_path = root / "graphify-out" / "graph.json"
    try:
        graph_bytes = graph_path.stat().st_size
    except OSError:
        graph_bytes = 0
    return GraphifyState(
        index_present=graph_path.is_file() and bool(manifest),
        graph_bytes=graph_bytes,
        graph_limit_exceeded=graph_bytes > GRAPH_HARD_LIMIT_BYTES,
        local_stale=tuple(sorted(set(local_stale))),
        semantic_stale=tuple(sorted(set(semantic_stale))),
        semantic_uncovered=tuple(sorted(set(semantic_uncovered))),
        deleted=tuple(deleted),
        renamed=tuple(renamed),
        stale_graph_sources=tuple(stale_graph_sources),
        excluded=tuple(_display_path(path, root) for path in excluded_paths),
        ignored=tuple(
            sorted(
                {
                    _display_path(str(item).rstrip(os.sep), root)
                    for item in detection.get("ignored", [])
                }
            )
        ),
        pruned_noise_dirs=tuple(
            sorted(
                {
                    _display_path(str(item).rstrip(os.sep), root)
                    for item in detection.get("pruned_noise_dirs", [])
                }
            )
        ),
        uncovered=tuple(sorted(unclassified | skipped_sensitive | coverage_only)),
        walk_errors=tuple(sorted(str(item) for item in detection.get("walk_errors", []))),
        index_errors=(),
    )


def _graphify_binary() -> Path:
    configured = os.environ.get("GRAPHIFY_BIN")
    found = configured or shutil.which("graphify")
    if not found:
        raise RuntimeError("graphify is not installed or not on PATH")
    return Path(found).resolve()


def _verify_graphify_runtime() -> None:
    try:
        installed = importlib.metadata.version("graphifyy")
    except importlib.metadata.PackageNotFoundError as error:
        raise RuntimeError("Graphify distribution metadata is unavailable") from error
    if installed != GRAPHIFY_VERSION:
        raise RuntimeError(
            f"Graphify version mismatch: expected {GRAPHIFY_VERSION}, got {installed}"
        )


def _graphify_command() -> tuple[str, ...]:
    _verify_graphify_runtime()
    return (sys.executable, "-m", "graphify")


def _ensure_graphify_runtime() -> None:
    if importlib.util.find_spec("graphify") is not None:
        _verify_graphify_runtime()
        return
    binary = _graphify_binary()
    try:
        first_line = binary.read_text(encoding="utf-8").splitlines()[0]
    except (OSError, UnicodeDecodeError, IndexError) as error:
        raise RuntimeError(f"cannot locate Graphify Python runtime: {error}") from error
    if not first_line.startswith("#!"):
        raise RuntimeError("Graphify launcher has no Python shebang")
    interpreter = first_line[2:].strip().split()[0]
    if not Path(interpreter).is_file():
        raise RuntimeError(f"Graphify Python runtime does not exist: {interpreter}")
    environment = dict(os.environ)
    environment["TETRA_GRAPHIFY_RUNTIME"] = "1"
    command = [interpreter, str(Path(__file__).absolute()), *sys.argv[1:]]
    os.execve(interpreter, command, environment)


def _graphify_scan_runtime(root: Path):
    global _graphify_scan_temp
    if _graphify_scan_temp is None:
        _graphify_scan_temp = tempfile.TemporaryDirectory(prefix="tetra-graph-check-")
        atexit.register(_graphify_scan_temp.cleanup)
        isolated_out = Path(_graphify_scan_temp.name) / "graphify-out"
        cache_source = root / "graphify-out" / "cache" / "stat-index.json"
        cache_target = isolated_out / "cache" / "stat-index.json"
        if cache_source.is_file() and not cache_source.is_symlink():
            cache_target.parent.mkdir(parents=True, exist_ok=True)
            shutil.copy2(cache_source, cache_target)
        previous = os.environ.get("GRAPHIFY_OUT")
        os.environ["GRAPHIFY_OUT"] = os.fspath(isolated_out)
        try:
            from graphify.detect import (
                _SKIP_FILES,
                _is_ignored,
                _is_noise_dir,
                _is_sensitive,
                _load_dir_own_ignore,
                _load_graphifyignore,
                _parse_gitignore_line,
                classify_file,
                detect,
            )
            from graphify.watch import _read_build_excludes, _read_build_gitignore
        finally:
            if previous is None:
                os.environ.pop("GRAPHIFY_OUT", None)
            else:
                os.environ["GRAPHIFY_OUT"] = previous
        policy = GraphifyScanPolicy(
            skip_files=frozenset(_SKIP_FILES),
            is_noise_dir=_is_noise_dir,
            is_sensitive=_is_sensitive,
            is_ignored=_is_ignored,
            load_dir_ignore=_load_dir_own_ignore,
            load_ignore=_load_graphifyignore,
            parse_ignore_line=_parse_gitignore_line,
        )
        return (
            detect,
            classify_file,
            _read_build_excludes,
            _read_build_gitignore,
            isolated_out,
            policy,
        )

    from graphify.detect import (
        _SKIP_FILES,
        _is_ignored,
        _is_noise_dir,
        _is_sensitive,
        _load_dir_own_ignore,
        _load_graphifyignore,
        _parse_gitignore_line,
        classify_file,
        detect,
    )
    from graphify.watch import _read_build_excludes, _read_build_gitignore

    policy = GraphifyScanPolicy(
        skip_files=frozenset(_SKIP_FILES),
        is_noise_dir=_is_noise_dir,
        is_sensitive=_is_sensitive,
        is_ignored=_is_ignored,
        load_dir_ignore=_load_dir_own_ignore,
        load_ignore=_load_graphifyignore,
        parse_ignore_line=_parse_gitignore_line,
    )
    return (
        detect,
        classify_file,
        _read_build_excludes,
        _read_build_gitignore,
        Path(_graphify_scan_temp.name) / "graphify-out",
        policy,
    )


def _git_visible_graphify_detection(
    root: Path,
    *,
    classify_file,
    extra_excludes: Iterable[str] = (),
    policy: GraphifyScanPolicy | None = None,
) -> dict[str, Any]:
    """Enumerate current repository files without Graphify's quadratic ignore walk."""

    if policy is None:
        *_, policy = _graphify_scan_runtime(root)

    tracked = set(
        _null_paths(_git_output(root, "ls-files", "--cached", "-z", "--", "."))
    )
    untracked = set(
        _null_paths(
            _git_output(
                root,
                "ls-files",
                "--others",
                "--exclude-standard",
                "-z",
                "--",
                ".",
            )
        )
    )
    candidates = tracked | untracked
    ignored = set(_git_standard_ignored_paths(root, candidates))
    graphify_patterns = list(policy.load_ignore(root, gitignore=False))
    nested_ignore_dirs = sorted(
        {
            (root / relative).parent
            for relative in candidates
            if Path(relative).name == ".graphifyignore"
            and (root / relative).parent != root
        },
        key=lambda path: (len(path.relative_to(root).parts), path.as_posix()),
    )
    for directory in nested_ignore_dirs:
        graphify_patterns.extend(policy.load_dir_ignore(directory, gitignore=False))
    for raw in extra_excludes:
        pattern = policy.parse_ignore_line(raw)
        if pattern:
            graphify_patterns.append((root, pattern))
    ignore_cache: dict[Path, bool] = {}
    if graphify_patterns:
        ignored.update(
            relative
            for relative in candidates - ignored
            if policy.is_ignored(
                root / relative,
                root,
                graphify_patterns,
                _cache=ignore_cache,
            )
        )
    ignored.update(_historical_release_json_snapshots(candidates - ignored))
    relative_paths = tuple(sorted(candidates - ignored))

    files: dict[str, list[str]] = {}
    pruned_noise: set[str] = set()
    skipped_sensitive: list[str] = []
    unclassified: list[str] = []
    noise_cache: dict[Path, bool] = {}

    def noise_parent(path: Path) -> Path | None:
        candidates: list[Path] = []
        current = path.parent
        while current != root:
            candidates.append(current)
            current = current.parent
        for directory in reversed(candidates):
            is_noise = noise_cache.get(directory)
            if is_noise is None:
                is_noise = bool(policy.is_noise_dir(directory.name, directory.parent))
                noise_cache[directory] = is_noise
            if is_noise:
                return directory
        return None

    for relative in relative_paths:
        path = _lexical_absolute(relative, root)
        if path.name in policy.skip_files:
            continue
        try:
            path.relative_to(root)
        except ValueError as error:
            raise RuntimeError(f"Git returned an out-of-repository path: {relative}") from error
        try:
            metadata = path.lstat()
        except FileNotFoundError:
            continue
        if stat.S_ISLNK(metadata.st_mode):
            try:
                path.resolve(strict=True).relative_to(root)
            except (OSError, RuntimeError, ValueError):
                skipped_sensitive.append(
                    os.fspath(path) + " [symlink target outside scan root]"
                )
                continue
        elif not stat.S_ISREG(metadata.st_mode):
            continue
        noise = noise_parent(path)
        if noise is not None and not (
            relative in tracked and path.suffix in {".tetra", ".t4"}
        ):
            pruned_noise.add(os.fspath(noise) + os.sep)
            continue
        if policy.is_sensitive(path):
            skipped_sensitive.append(os.fspath(path))
            continue
        file_type = classify_file(path)
        if file_type is None:
            unclassified.append(os.fspath(path))
            continue
        files.setdefault(file_type.value, []).append(os.fspath(path))

    for names in files.values():
        names.sort()
    return {
        "files": files,
        "skipped_sensitive": sorted(skipped_sensitive),
        "unclassified": sorted(unclassified),
        "walk_errors": [],
        "ignored": sorted(os.fspath(root / relative) for relative in ignored),
        "pruned_noise_dirs": sorted(pruned_noise),
        "graphifyignore_patterns": len(graphify_patterns),
        "scan_root": os.fspath(root),
    }


def _historical_release_json_snapshots(paths: Iterable[str]) -> set[str]:
    """Return superseded numeric release-contract JSON snapshots.

    The filesystem remains the exhaustive authority. The local navigation graph
    keeps only the highest numeric version for each release-contract stem and
    schema role. This removes redundant property-level AST nodes without hiding
    the current contract or changing repository content.
    """

    grouped: dict[tuple[str, str], list[tuple[int, str]]] = {}
    for path in paths:
        match = HISTORICAL_RELEASE_JSON.fullmatch(path)
        if match is None:
            continue
        key = (match.group(1), match.group(3) or "")
        grouped.setdefault(key, []).append((int(match.group(2)), path))

    historical: set[str] = set()
    for versions in grouped.values():
        if len(versions) < 2:
            continue
        current = max(version for version, _ in versions)
        historical.update(path for version, path in versions if version < current)
    return historical


def _scan_graphify_state(
    root: Path,
    *,
    persist_source_index: bool = False,
) -> GraphifyState:
    _, classify_file, read_excludes, _, _, policy = (
        _graphify_scan_runtime(root)
    )
    graphify_out = root / "graphify-out"
    detection = _git_visible_graphify_detection(
        root,
        classify_file=classify_file,
        extra_excludes=read_excludes(graphify_out),
        policy=policy,
    )
    memory_dir = graphify_out / "memory"
    if memory_dir.is_dir() and not memory_dir.is_symlink():
        for path in sorted(memory_dir.rglob("*")):
            if path.is_symlink() or not path.is_file():
                continue
            file_type = classify_file(path)
            if file_type is not None:
                detection.setdefault("files", {}).setdefault(file_type.value, []).append(
                    os.fspath(path)
                )
    index_errors: list[str] = []
    manifest_path = graphify_out / "manifest.json"
    if manifest_path.is_symlink():
        index_errors.append("Graphify manifest must not be a symbolic link")
    elif manifest_path.is_file():
        try:
            manifest_payload = json.loads(manifest_path.read_text(encoding="utf-8"))
            if not isinstance(manifest_payload, dict):
                index_errors.append("Graphify manifest root must be an object")
            else:
                _validate_manifest_payload(manifest_payload)
        except (OSError, RuntimeError, json.JSONDecodeError) as error:
            index_errors.append(f"cannot read Graphify manifest: {error}")
    try:
        graph_sources = load_graph_sources(root, persist=persist_source_index)
    except RuntimeError as error:
        graph_sources = GraphSourceState(frozenset(), frozenset())
        index_errors.append(str(error))
    try:
        force_hash_paths = frozenset(
            _lexical_absolute(path, root) for path in _worktree_changed_paths(root)
        )
    except RuntimeError:
        force_hash_paths = frozenset()
    state = analyse_detection(
        root,
        detection,
        load_manifest(root),
        graph_sources,
        force_hash_paths,
    )
    if index_errors:
        return replace(
            state,
            index_present=False,
            index_errors=tuple(sorted(set(index_errors))),
        )
    return state


def collect_graphify_state(
    root: Path,
    *,
    persist_source_index: bool = False,
) -> GraphifyState:
    if not persist_source_index:
        receipt = _load_check_receipt(root)
        if receipt is not None:
            return receipt
    try:
        before = _worktree_fingerprint(root)
    except RuntimeError:
        return _scan_graphify_state(root, persist_source_index=persist_source_index)
    state = _scan_graphify_state(root, persist_source_index=persist_source_index)
    if _worktree_fingerprint(root) != before:
        raise RuntimeError("repository state changed during the knowledge-graph scan")
    return state


def _read_json_object(path: Path, label: str) -> dict[str, Any]:
    try:
        payload = json.loads(path.read_text(encoding="utf-8"))
    except (OSError, json.JSONDecodeError) as error:
        raise RuntimeError(f"cannot read {label}: {error}") from error
    if not isinstance(payload, dict):
        raise RuntimeError(f"{label} root must be an object")
    return payload


def _validate_graph_payload(payload: dict[str, Any]) -> None:
    for bucket in ("nodes", "links", "edges", "hyperedges"):
        if bucket not in payload:
            continue
        items = payload[bucket]
        if not isinstance(items, list):
            raise RuntimeError(f"Graphify graph bucket {bucket!r} must be a list")
        if not all(isinstance(item, dict) for item in items):
            raise RuntimeError(
                f"Graphify graph bucket {bucket!r} must contain only objects"
            )


def _validate_manifest_payload(payload: dict[str, Any]) -> None:
    for path, entry in payload.items():
        if not isinstance(path, str):
            raise RuntimeError("Graphify manifest paths must be strings")
        if isinstance(entry, (int, float)):
            continue
        if not isinstance(entry, dict):
            raise RuntimeError(f"Graphify manifest entry must be an object: {path}")
        for field in ("ast_hash", "semantic_hash"):
            value = entry.get(field, "")
            if not isinstance(value, str):
                raise RuntimeError(
                    f"Graphify manifest {field} must be a string: {path}"
                )


def _codegraph_target() -> str | None:
    systems = {
        "linux": "linux",
        "darwin": "darwin",
        "win32": "win32",
    }
    machines = {
        "aarch64": "arm64",
        "arm64": "arm64",
        "amd64": "x64",
        "x86_64": "x64",
    }
    system = systems.get(sys.platform)
    machine = machines.get(platform.machine().lower())
    if system is None or machine is None:
        return None
    return f"{system}-{machine}"


def _require_repo_file(root: Path, path: Path, label: str) -> Path:
    try:
        resolved = path.resolve(strict=True)
        resolved.relative_to(root.resolve())
    except (OSError, RuntimeError, ValueError) as error:
        raise RuntimeError(f"{label} is not a repository-local file: {path}") from error
    if path.is_symlink() or not path.is_file():
        raise RuntimeError(f"{label} must be a regular repository-local file: {path}")
    return resolved


def _codegraph_runtime(root: Path) -> CodeGraphRuntime | None:
    target = _codegraph_target()
    if target is None:
        return None
    modules = root / ".codegraph-tool" / "node_modules"
    main_package = modules / "@colbymchenry" / "codegraph" / "package.json"
    platform_dir = modules / "@colbymchenry" / f"codegraph-{target}"
    platform_package = platform_dir / "package.json"
    if not main_package.exists() and not platform_package.exists():
        return None
    main = _read_json_object(
        _require_repo_file(root, main_package, "CodeGraph package metadata"),
        "CodeGraph package metadata",
    )
    bundle = _read_json_object(
        _require_repo_file(root, platform_package, "CodeGraph bundle metadata"),
        "CodeGraph bundle metadata",
    )
    expected_names = {
        "package": "@colbymchenry/codegraph",
        "platform bundle": f"@colbymchenry/codegraph-{target}",
    }
    for label, payload in (("package", main), ("platform bundle", bundle)):
        if payload.get("name") != expected_names[label]:
            raise RuntimeError(
                f"CodeGraph {label} identity mismatch: expected "
                f"{expected_names[label]}, got {payload.get('name', '<missing>')}"
            )
        if payload.get("version") != CODEGRAPH_VERSION:
            raise RuntimeError(
                f"CodeGraph {label} version mismatch: expected {CODEGRAPH_VERSION}, "
                f"got {payload.get('version', '<missing>')}"
            )
    if sys.platform == "win32":
        node = _require_repo_file(root, platform_dir / "node.exe", "CodeGraph runtime")
        entry = _require_repo_file(
            root,
            platform_dir / "lib" / "dist" / "bin" / "codegraph.js",
            "CodeGraph entry point",
        )
        command = (
            os.fspath(node),
            "--liftoff-only",
            "--disable-warning=ExperimentalWarning",
            os.fspath(entry),
        )
    else:
        launcher = _require_repo_file(
            root,
            platform_dir / "bin" / "codegraph",
            "CodeGraph launcher",
        )
        if not os.access(launcher, os.X_OK):
            raise RuntimeError(f"CodeGraph launcher is not executable: {launcher}")
        command = (os.fspath(launcher),)
    return CodeGraphRuntime(command, CODEGRAPH_VERSION)


def _codegraph_environment(root: Path) -> dict[str, str]:
    environment = dict(os.environ)
    environment.pop("CODEGRAPH_BIN", None)
    environment.pop("CODEGRAPH_INSTALL_DIR", None)
    environment.update(
        {
            "CODEGRAPH_NO_DOWNLOAD": "1",
            "CODEGRAPH_NO_UPDATE_CHECK": "1",
            "CODEGRAPH_TELEMETRY": "0",
            "DO_NOT_TRACK": "1",
            "NODE_DISABLE_COMPILE_CACHE": "1",
            "NO_COLOR": "1",
        }
    )
    return environment


def collect_codegraph_state(root: Path) -> CodeGraphState:
    try:
        runtime = _codegraph_runtime(root)
    except RuntimeError as error:
        return CodeGraphState(False, True, str(error))
    if runtime is None:
        return CodeGraphState(
            False,
            False,
            "repository-local CodeGraph is not installed",
        )
    result = subprocess.run(
        [*runtime.command, "status", "--json", "."],
        cwd=root,
        env=_codegraph_environment(root),
        text=True,
        capture_output=True,
        check=False,
    )
    if result.returncode != 0:
        detail = result.stderr.strip() or result.stdout.strip() or f"exit {result.returncode}"
        return CodeGraphState(False, True, detail)
    try:
        status = json.loads(result.stdout)
    except json.JSONDecodeError as error:
        return CodeGraphState(False, True, f"invalid status JSON: {error}")
    if not isinstance(status, dict):
        return CodeGraphState(False, True, "invalid status JSON: expected an object")
    pending = status.get("pendingChanges") or {}
    index = status.get("index") or {}
    if not isinstance(pending, dict) or not isinstance(index, dict):
        return CodeGraphState(False, True, "invalid status JSON: expected index and pending objects")
    pending_count = sum(value for value in pending.values() if isinstance(value, int))
    stale = bool(
        not status.get("initialized")
        or pending_count
        or status.get("worktreeMismatch")
        or index.get("state") != "complete"
        or index.get("reindexRecommended")
    )
    detail = f"pending={pending_count}, state={index.get('state', 'unknown')}"
    uninitialized = (
        status.get("initialized") is False
        and status.get("projectPath") == os.fspath(root.resolve())
        and status.get("indexPath") == os.fspath(root.resolve() / ".codegraph")
    )
    return CodeGraphState(True, stale, detail, uninitialized)


def _print_paths(label: str, paths: tuple[str, ...]) -> None:
    print(f"  {label}: {len(paths)}")
    for path in paths[:MAX_DISPLAY_PATHS]:
        print(f"    - {path}")
    if len(paths) > MAX_DISPLAY_PATHS:
        print(f"    - ... {len(paths) - MAX_DISPLAY_PATHS} more")


def _bounded_state(state: GraphifyState) -> dict[str, Any]:
    result = asdict(state)
    for key, value in tuple(result.items()):
        if isinstance(value, tuple):
            result[key] = {
                "count": len(value),
                "sample": list(value[:MAX_DISPLAY_PATHS]),
                "truncated": len(value) > MAX_DISPLAY_PATHS,
            }
    return result


def print_report(
    graphify: GraphifyState,
    codegraph: CodeGraphState,
    as_json: bool,
    *,
    full_details: bool = False,
) -> None:
    if as_json:
        print(
            json.dumps(
                {
                    "graphify": (
                        asdict(graphify) if full_details else _bounded_state(graphify)
                    ),
                    "codegraph": {
                        "available": codegraph.available,
                        "stale": codegraph.stale,
                        "detail": codegraph.detail,
                    },
                },
                indent=2,
            )
        )
        return
    print("knowledge_graph: freshness")
    print(f"  graphify-index: {'present' if graphify.index_present else 'missing'}")
    graph_size_mib = graphify.graph_bytes / (1024 * 1024)
    graph_size_state = (
        "hard-limit-exceeded"
        if graphify.graph_limit_exceeded
        else "warning"
        if graphify.graph_bytes > GRAPH_WARNING_BYTES
        else "ok"
    )
    print(f"  graph-size: {graph_size_mib:.1f} MiB ({graph_size_state})")
    _print_paths("local-stale", graphify.local_stale)
    _print_paths("semantic-stale", graphify.semantic_stale)
    _print_paths("deleted", graphify.deleted)
    _print_paths("renamed", graphify.renamed)
    _print_paths("stale-graph-sources", graphify.stale_graph_sources)
    codegraph_status = (
        "unavailable"
        if not codegraph.available
        else "stale"
        if codegraph.stale
        else "fresh"
    )
    print(f"  codegraph: {codegraph_status} ({codegraph.detail})")
    print("knowledge_graph: coverage")
    _print_paths("semantic-uncovered", graphify.semantic_uncovered)
    _print_paths("excluded", graphify.excluded)
    _print_paths("ignored", graphify.ignored)
    _print_paths("pruned-noise-dirs", graphify.pruned_noise_dirs)
    _print_paths("uncovered", graphify.uncovered)
    _print_paths("walk-errors", graphify.walk_errors)
    _print_paths("index-errors", graphify.index_errors)


def _run(
    command: list[str],
    root: Path,
    *,
    environment: dict[str, str] | None = None,
    route_output_to_stderr: bool = False,
    noninteractive: bool = False,
) -> None:
    result = subprocess.run(
        command,
        cwd=root,
        env=environment,
        stdin=subprocess.DEVNULL if noninteractive else None,
        stdout=sys.stderr if route_output_to_stderr else None,
        check=False,
    )
    if result.returncode != 0:
        raise RuntimeError(f"command failed with exit {result.returncode}: {' '.join(command)}")


def _refresh_codegraph(root: Path, *, machine_output: bool) -> None:
    current = collect_codegraph_state(root)
    try:
        runtime = _codegraph_runtime(root)
    except RuntimeError:
        return
    if runtime is None or not current.stale:
        return

    environment = _codegraph_environment(root)
    if current.uninitialized:
        index = root / ".codegraph"
        try:
            mode = index.lstat().st_mode
        except FileNotFoundError:
            pass
        else:
            if not stat.S_ISDIR(mode) or any(index.iterdir()):
                raise RuntimeError(f"refusing to initialize CodeGraph: {index} is not empty")
        # The pinned CLI offers Git hooks only when it considers the watcher disabled.
        # Init itself starts no watcher. Do not change the watch policy for sync.
        init_environment = {**environment, "CODEGRAPH_FORCE_WATCH": "1"}
        init_environment.pop("CODEGRAPH_NO_WATCH", None)
        _run(
            [*runtime.command, "init", "."],
            root,
            environment=init_environment,
            route_output_to_stderr=machine_output,
            noninteractive=True,
        )
    _run(
        [*runtime.command, "sync", "."],
        root,
        environment=environment,
        route_output_to_stderr=machine_output,
    )


def _optional_sha256(path: Path) -> str | None:
    if path.is_symlink() or not path.is_file():
        return None
    return _sha256(path)


def _local_graphify_update(
    root: Path,
    changed_paths: tuple[str, ...],
    *,
    full: bool,
    machine_output: bool,
) -> bool:
    graph_path = root / "graphify-out" / "graph.json"
    before = _optional_sha256(graph_path)
    command = [
        sys.executable,
        os.fspath(Path(__file__).absolute()),
        "__local-update",
        "--root",
        os.fspath(root),
    ]
    if full:
        command.append("--full")
    for path in changed_paths:
        command.extend(("--changed-path", path))
    environment = dict(os.environ)
    environment.pop("GRAPHIFY_OUT", None)
    environment["GRAPHIFY_NO_TIPS"] = "1"
    if compiler := _tetra_command(root):
        environment["GRAPHIFY_TETRA_BIN"] = compiler
    _run(
        command,
        root,
        environment=environment,
        route_output_to_stderr=machine_output,
    )
    return before != _optional_sha256(graph_path)


HEX_ID = re.compile(r"g_([0-9a-f]{20})")


def _short_id(key: str) -> str:
    # Graphify lowercases IDs, so use the densest encoding without letter case.
    # An ID that an earlier version wrote in hex keeps the same digest.
    old = HEX_ID.fullmatch(key)
    digest = (
        bytes.fromhex(old[1]) if old
        else hashlib.blake2b(key.encode(), digest_size=10).digest()
    )
    return "g_" + base64.b32encode(digest).decode().lower()


def _tetra_id(prefix: str, identity: str) -> str:
    # Keep public file and built-in anchors. The converter maps both ends of every
    # edge through this function and rejects any repeated ID before returning.
    if identity.startswith(("file::", "builtin::")):
        from graphify.ids import make_id

        return make_id(prefix, identity)
    return _short_id(prefix + ":" + identity)


def _configure_tetra_extractor() -> dict[str, Any]:
    # These bindings live only in the pinned local-update subprocess.
    from graphify import extract
    from graphify.extractors import tetra

    batch: dict[str, Any] = {}

    def capture(paths: list[Path], root: Path, *, cache_root: Path) -> dict[str, Any]:
        # Never reuse a file-only fallback or a batch from a different compiler.
        tetra._corpus_paths = lambda _: paths
        result = tetra.extract_tetra_batch(paths, root, cache_root=None)
        stats = result["tetra"]
        if stats["failed"] or result.get("error"):
            raise RuntimeError(f"Tetra extraction failed: {result.get('error', stats)}")
        # Graphify rewires effect references to similarly named non-Tetra nodes
        # in place. Keep the compiler's endpoints separate from that pass.
        for key in ("nodes", "edges"):
            batch[key] = [dict(item) for item in result[key]]
        print(f"Tetra: {stats['indexed']} indexed, {stats['failed']} fallback", file=sys.stderr)
        return result

    tetra.make_id = _tetra_id
    extract.extract_tetra_batch = capture
    return batch


def _pack_graph(payload: dict[str, Any], batch: dict[str, Any]) -> None:
    nodes = payload["nodes"]
    links = payload["links"]
    if batch:
        # Graphify coalesces parallel references and drops some fileless effect
        # nodes. Keep every compiler location and its exact endpoints instead.
        ids = {node["id"] for node in nodes if node.get("language") == "tetra"}
        ids.update(node["id"] for node in batch["nodes"])
        nodes[:] = [node for node in nodes if node.get("language") != "tetra"]
        links[:] = [
            edge for edge in links
            if edge["source"] not in ids or edge.get("_origin") == REPOSITORY_LINK_ORIGIN
        ]
        nodes.extend(dict(node, _origin="ast") for node in batch["nodes"])
        links.extend(dict(edge, _origin="ast") for edge in batch["edges"])

    # Long path-derived IDs repeat on each reference. Use the same deterministic
    # encoding in isolated patches, even for references defined in other files.
    def compact(key: str) -> str:
        if key.startswith(("tetra_file_", "tetra_builtin_")) or (
            len(key) <= 48 and not HEX_ID.fullmatch(key)
        ):
            return key
        return _short_id(key)

    seen: set[str] = set()
    for node in nodes:
        key = compact(node["id"])
        if key in seen:
            raise RuntimeError(f"duplicate graph ID: {key}")
        seen.add(key)
        node["id"] = key
    for edge in links:
        for field in ("source", "target", "_src", "_tgt"):
            if field in edge:
                edge[field] = compact(edge[field])
        if edge.get("weight") == 1:
            del edge["weight"]
        if edge.get("confidence") == "EXTRACTED" and edge.get("confidence_score") == 1:
            del edge["confidence_score"]
    for item in payload.get("hyperedges", []):
        for field in ("nodes", "members", "node_ids"):
            if isinstance(item.get(field), list):
                item[field] = [compact(key) for key in item[field]]
    for items in (nodes, links):
        for item in items:
            # Graphify infers AST origin from a line number when the stamp is absent.
            location = item.get("source_location") or ""
            if item.get("_origin") == "ast" and re.match(r"^L\d", location):
                del item["_origin"]


def _pack_import(root: Path, batch: dict[str, Any], *, whole: bool = False) -> None:
    graph = _require_repo_file(root, root / "graphify-out/graph.json", "Graphify graph")
    if graph.stat().st_size > GRAPH_COMPACTION_INPUT_LIMIT_BYTES:
        raise RuntimeError("Graphify graph is too large for bounded local compaction")
    payload = _read_json_object(graph, "Graphify graph")
    _validate_graph_payload(payload)
    _pack_graph(payload, batch)
    if whole:
        # Imports of external packages point at nodes that no source defines. A
        # patch must keep such links because their nodes can be in the full graph.
        ids = {node["id"] for node in payload["nodes"]}
        payload["links"] = [
            edge for edge in payload["links"]
            if edge["source"] in ids and edge["target"] in ids
        ]
    _write_json_atomic(graph, payload, compact=True)


def _internal_local_update(arguments: list[str]) -> int:
    parser = argparse.ArgumentParser(add_help=False)
    parser.add_argument("--root", type=Path, required=True)
    parser.add_argument("--full", action="store_true")
    parser.add_argument("--changed-path", action="append", default=[])
    args = parser.parse_args(arguments)
    root = args.root.resolve()
    if not (root / ".git").exists():
        raise RuntimeError(f"not a repository root: {root}")
    if args.full and args.changed_path:
        raise RuntimeError("full local update cannot also name changed paths")
    if not args.full and not args.changed_path:
        raise RuntimeError("targeted local update requires at least one changed path")
    targets: list[Path] | None = None
    if not args.full:
        targets = []
        for raw in args.changed_path:
            path = _lexical_absolute(raw, root)
            try:
                path.relative_to(root)
            except ValueError as error:
                raise RuntimeError(f"changed path is outside the repository: {raw}") from error
            targets.append(path)
    _verify_graphify_runtime()
    batch = _configure_tetra_extractor()
    if targets is not None:
        updated = _targeted_streaming_update(root, tuple(args.changed_path))
    else:
        try:
            from graphify.watch import _rebuild_code
        except ImportError as error:
            raise RuntimeError(f"Graphify local update support is unavailable: {error}") from error
        updated = _rebuild_code(
            root,
            changed_paths=targets,
            no_cluster=True,
            block_on_lock=True,
        )
        if updated:
            _pack_import(root, batch, whole=True)
            _stamp_local_coverage(root, tuple(
                node["source_file"] for node in batch.get("nodes", [])
                if node.get("type") == "file" and node.get("source_file")
            ))
    if not updated:
        raise RuntimeError("Graphify local AST update failed")
    return 0


def _write_json_atomic(path: Path, payload: object, *, compact: bool = False) -> None:
    temporary_name: str | None = None
    try:
        with tempfile.NamedTemporaryFile(
            mode="w",
            encoding="utf-8",
            dir=path.parent,
            prefix=f".{path.name}.",
            suffix=".tmp",
            delete=False,
        ) as temporary:
            if compact:
                json.dump(
                    payload,
                    temporary,
                    ensure_ascii=False,
                    separators=(",", ":"),
                )
            else:
                json.dump(payload, temporary, indent=2, ensure_ascii=False)
            temporary.write("\n")
            temporary.flush()
            os.fsync(temporary.fileno())
            temporary_name = temporary.name
        Path(temporary_name).replace(path)
    finally:
        if temporary_name:
            Path(temporary_name).unlink(missing_ok=True)


def _compact_graph_json(root: Path) -> None:
    graph_path = root / "graphify-out" / "graph.json"
    if graph_path.is_symlink():
        raise RuntimeError("Graphify graph must not be a symbolic link")
    if graph_path.stat().st_size > GRAPH_COMPACTION_INPUT_LIMIT_BYTES:
        raise RuntimeError("Graphify graph is too large for bounded local compaction")
    payload = _read_json_object(graph_path, "Graphify graph")
    _validate_graph_payload(payload)
    _write_json_atomic(graph_path, payload, compact=True)


def _is_ast_item(item: dict[str, Any]) -> bool:
    if item.get("_origin") == REPOSITORY_LINK_ORIGIN:
        return True
    try:
        from graphify.build import _is_ast_tier

        return bool(_is_ast_tier(item))
    except ImportError:
        return item.get("_origin") == "ast"


def _skip_json_space(data: mmap.mmap, index: int) -> int:
    while index < len(data) and chr(data[index]).isspace():
        index += 1
    return index


def _json_string_end(data: mmap.mmap, start: int) -> int:
    if start >= len(data) or data[start] != ord('"'):
        raise RuntimeError("invalid Graphify JSON string")
    index = start + 1
    escaped = False
    while index < len(data):
        value = data[index]
        if value == ord('"') and not escaped:
            return index + 1
        if value == ord("\\") and not escaped:
            escaped = True
        else:
            escaped = False
        index += 1
    raise RuntimeError("unterminated Graphify JSON string")


def _json_value_end(data: mmap.mmap, start: int) -> int:
    start = _skip_json_space(data, start)
    if start >= len(data):
        raise RuntimeError("missing Graphify JSON value")
    if data[start] == ord('"'):
        return _json_string_end(data, start)
    if data[start] not in (ord("{"), ord("[")):
        index = start
        while index < len(data) and data[index] not in (ord(","), ord("}")):
            index += 1
        return index
    stack = [data[start]]
    index = start + 1
    in_string = False
    escaped = False
    while index < len(data):
        value = data[index]
        if in_string:
            if value == ord('"') and not escaped:
                in_string = False
            if value == ord("\\") and not escaped:
                escaped = True
            else:
                escaped = False
        elif value == ord('"'):
            in_string = True
        elif value in (ord("{"), ord("[")):
            stack.append(value)
        elif value in (ord("}"), ord("]")):
            opening = stack.pop()
            if (opening, value) not in (
                (ord("{"), ord("}")),
                (ord("["), ord("]")),
            ):
                raise RuntimeError("mismatched Graphify JSON container")
            if not stack:
                return index + 1
        index += 1
    raise RuntimeError("unterminated Graphify JSON value")


def _top_level_values(data: mmap.mmap) -> Iterator[tuple[str, int, int]]:
    index = _skip_json_space(data, 0)
    if index >= len(data) or data[index] != ord("{"):
        raise RuntimeError("Graphify graph root is not an object")
    index = _skip_json_space(data, index + 1)
    while index < len(data) and data[index] != ord("}"):
        key_end = _json_string_end(data, index)
        try:
            candidate = json.loads(bytes(data[index:key_end]))
        except json.JSONDecodeError as error:
            raise RuntimeError(f"invalid Graphify top-level key: {error}") from error
        index = _skip_json_space(data, key_end)
        if index >= len(data) or data[index] != ord(":"):
            raise RuntimeError("invalid Graphify top-level object")
        value_start = _skip_json_space(data, index + 1)
        value_end = _json_value_end(data, value_start)
        # A lookup may stop here. It checks the separator only if it continues.
        yield candidate, value_start, value_end
        index = _skip_json_space(data, value_end)
        if index < len(data) and data[index] == ord(","):
            index = _skip_json_space(data, index + 1)
        elif index < len(data) and data[index] != ord("}"):
            raise RuntimeError("invalid Graphify top-level separator")


def _iter_mmap_objects(data: mmap.mmap, start: int) -> Iterator[dict[str, Any]]:
    index = start
    size = len(data)
    while index < size:
        while index < size and (chr(data[index]).isspace() or data[index] == ord(",")):
            index += 1
        if index >= size or data[index] == ord("]"):
            return
        if data[index] != ord("{"):
            raise RuntimeError("Graphify array item is not an object")
        item_start = index
        depth = 0
        in_string = False
        escaped = False
        while index < size:
            current = data[index]
            if in_string:
                if current == ord('"') and not escaped:
                    in_string = False
                if current == ord("\\") and not escaped:
                    escaped = True
                else:
                    escaped = False
            else:
                if current == ord('"'):
                    in_string = True
                elif current in (ord("{"), ord("[")):
                    depth += 1
                elif current in (ord("}"), ord("]")):
                    depth -= 1
                    if depth == 0:
                        index += 1
                        break
            index += 1
        try:
            item = json.loads(bytes(data[item_start:index]))
        except json.JSONDecodeError as error:
            raise RuntimeError(f"invalid Graphify array item: {error}") from error
        if isinstance(item, dict):
            yield item


def _iter_mmap_object_bytes(data: mmap.mmap, start: int) -> Iterator[bytes]:
    index = start
    size = len(data)
    while index < size:
        while index < size and (chr(data[index]).isspace() or data[index] == ord(",")):
            index += 1
        if index >= size or data[index] == ord("]"):
            return
        if data[index] != ord("{"):
            raise RuntimeError("Graphify array item is not an object")
        item_start = index
        item_end = _json_value_end(data, item_start)
        yield bytes(data[item_start:item_end])
        index = item_end


def _graph_array(path: Path, key: str) -> Iterator[dict[str, Any]]:
    with path.open("rb") as source:
        with mmap.mmap(source.fileno(), 0, access=mmap.ACCESS_READ) as data:
            yield from _GraphSnapshot(data).objects(key)


def _graph_array_bytes(path: Path, key: str) -> Iterator[bytes]:
    with path.open("rb") as source:
        with mmap.mmap(source.fileno(), 0, access=mmap.ACCESS_READ) as data:
            yield from _GraphSnapshot(data).raw_objects(key)


def _top_level_scalar(path: Path, key: str, default: Any) -> Any:
    with path.open("rb") as source:
        with mmap.mmap(source.fileno(), 0, access=mmap.ACCESS_READ) as data:
            return _GraphSnapshot(data).scalar(key, default)


class _GraphSnapshot:
    """Reuse a single on-demand scan of the root fields of an open graph."""

    def __init__(self, data: mmap.mmap) -> None:
        self.data = data
        self._bounds: dict[str, tuple[int, int]] = {}
        self._fields = _top_level_values(data)

    def bounds(self, key: str) -> tuple[int, int]:
        if key in self._bounds:
            return self._bounds[key]
        for candidate, start, end in self._fields:
            # As with a separate lookup, a duplicate key keeps its first value.
            self._bounds.setdefault(candidate, (start, end))
            if candidate == key:
                return self._bounds[key]
        raise KeyError(key)

    def _array_start(self, key: str) -> int:
        start, _ = self.bounds(key)
        if self.data[start] != ord("["):
            raise RuntimeError(f"Graphify {key} is not an array")
        return start + 1

    def objects(self, key: str) -> Iterator[dict[str, Any]]:
        try:
            start = self._array_start(key)
        except KeyError:
            return
        yield from _iter_mmap_objects(self.data, start)

    def raw_objects(self, key: str) -> Iterator[bytes]:
        try:
            start = self._array_start(key)
        except KeyError:
            return
        yield from _iter_mmap_object_bytes(self.data, start)

    def scalar(self, key: str, default: Any) -> Any:
        try:
            start, end = self.bounds(key)
        except KeyError:
            return default
        try:
            return json.loads(bytes(self.data[start:end]))
        except (UnicodeDecodeError, json.JSONDecodeError):
            return default


def _selected_graph_item(
    item: dict[str, Any],
    root: Path,
    targets: set[str],
    *,
    semantic_only: bool,
) -> bool:
    raw = item.get("source_file")
    if not isinstance(raw, str):
        return False
    source = _normalise_graph_source(raw, root)
    return source in targets and (not semantic_only or not _is_ast_item(item))


def _write_graph_array(
    output: Any,
    original: Iterable[dict[str, Any]],
    additions: Iterable[dict[str, Any]],
    keep: Any,
) -> int:
    first = True
    removed = 0
    for item in original:
        if not keep(item):
            removed += 1
            continue
        if not first:
            output.write(b",")
        output.write(json.dumps(item, ensure_ascii=False, separators=(",", ":")).encode("utf-8"))
        first = False
    for item in additions:
        if not first:
            output.write(b",")
        output.write(json.dumps(item, ensure_ascii=False, separators=(",", ":")).encode("utf-8"))
        first = False
    return removed


def _raw_match_tokens(root: Path, values: Iterable[object]) -> tuple[bytes, ...]:
    tokens: set[bytes] = set()
    for raw in values:
        if not isinstance(raw, (str, int)):
            continue
        value = str(raw)
        candidates = {value}
        if isinstance(raw, str) and not Path(raw).is_absolute():
            candidates.add(os.fspath(root / raw))
        for candidate in candidates:
            tokens.add(candidate.encode("utf-8", errors="surrogateescape"))
            tokens.add(
                json.dumps(candidate, ensure_ascii=True)[1:-1].encode("ascii")
            )
            tokens.add(
                json.dumps(candidate, ensure_ascii=False)[1:-1].encode("utf-8")
            )
    return tuple(sorted((token for token in tokens if token), key=len, reverse=True))


def _write_graph_array_bytes(
    output: Any,
    original: Iterable[bytes],
    additions: Iterable[dict[str, Any]],
    candidate_tokens: tuple[bytes, ...],
    remove: Any,
    *,
    force_parse: bool = False,
) -> int:
    first = True
    removed = 0
    parse_all = force_parse or len(candidate_tokens) > RAW_TOKEN_PREFILTER_LIMIT
    for raw in original:
        should_remove = False
        if parse_all or any(token in raw for token in candidate_tokens):
            try:
                item = json.loads(raw)
            except json.JSONDecodeError as error:
                raise RuntimeError(f"invalid Graphify array item: {error}") from error
            if not isinstance(item, dict):
                raise RuntimeError("Graphify array item is not an object")
            should_remove = bool(remove(item))
        if should_remove:
            removed += 1
            continue
        if not first:
            output.write(b",")
        output.write(raw)
        first = False
    for item in additions:
        if not first:
            output.write(b",")
        output.write(
            json.dumps(item, ensure_ascii=False, separators=(",", ":")).encode("utf-8")
        )
        first = False
    return removed


def _repository_link_specs(root: Path) -> list[dict[str, Any]]:
    manifest_path = _require_repo_file(
        root,
        root / REPOSITORY_LINK_MANIFEST,
        "knowledge-graph link manifest",
    )
    payload = _read_json_object(manifest_path, "knowledge-graph link manifest")
    if payload.get("schema") != "tetra.knowledge-graph-links.v1":
        raise RuntimeError("unsupported knowledge-graph link manifest schema")
    raw_links = payload.get("links")
    if not isinstance(raw_links, list) or not raw_links:
        raise RuntimeError("knowledge-graph link manifest links must be non-empty")

    links: list[dict[str, Any]] = []
    for index, raw in enumerate(raw_links):
        if not isinstance(raw, dict):
            raise RuntimeError(f"knowledge-graph link {index} must be an object")
        if set(raw) != {"source", "target", "relation", "rationale"}:
            raise RuntimeError(f"knowledge-graph link {index} has invalid fields")
        relation = raw["relation"]
        rationale = raw["rationale"]
        if not isinstance(relation, str) or not re.fullmatch(
            r"[a-z][a-z0-9_]*", relation
        ):
            raise RuntimeError(f"knowledge-graph link {index} has invalid relation")
        if not isinstance(rationale, str) or not rationale.strip():
            raise RuntimeError(f"knowledge-graph link {index} has invalid rationale")
        link: dict[str, Any] = {"relation": relation}
        for role in ("source", "target"):
            endpoint = raw[role]
            if not isinstance(endpoint, dict) or set(endpoint) not in (
                {"path"},
                {"path", "symbol"},
            ):
                raise RuntimeError(
                    f"knowledge-graph link {index} has invalid {role} endpoint"
                )
            path = endpoint.get("path")
            symbol = endpoint.get("symbol")
            if (
                not isinstance(path, str)
                or not path
                or Path(path).is_absolute()
                or Path(path).as_posix() != path
                or any(part in ("", ".", "..") for part in Path(path).parts)
            ):
                raise RuntimeError(
                    f"knowledge-graph link {index} has invalid {role} path"
                )
            _require_repo_file(root, root / path, f"knowledge-graph {role} endpoint")
            if symbol is not None and (not isinstance(symbol, str) or not symbol):
                raise RuntimeError(
                    f"knowledge-graph link {index} has invalid {role} symbol"
                )
            link[role] = {"path": path, "symbol": symbol}
        links.append(link)
    return links


def _repository_link_endpoint_node(
    endpoint: dict[str, Any],
    nodes: dict[str, list[dict[str, Any]]],
) -> str:
    path = endpoint["path"]
    symbol = endpoint["symbol"]
    candidates = nodes.get(path, [])
    if symbol is not None:
        candidates = [item for item in candidates if item.get("label") == symbol]
    else:
        # Graphify labels a file node with its basename, and prefixes as many
        # parent directories as a duplicated basename needs to stay unique, so
        # the label is some trailing run of the path components.
        parts = Path(path).as_posix().split("/")
        labels = {"/".join(parts[index:]) for index in range(len(parts))}
        candidates = [
            item
            for item in candidates
            if item.get("type") == "file"
            or (
                item.get("label") in labels
                and item.get("source_location") in ("L1", "L1:C1")
            )
        ]
    identities = [item.get("id") for item in candidates]
    if len(identities) != 1 or not isinstance(identities[0], str):
        descriptor = f"{path}:{symbol}" if symbol is not None else path
        raise RuntimeError(
            "knowledge-graph link endpoint must resolve to exactly one node: "
            f"{descriptor} resolved to {len(identities)}"
        )
    return identities[0]


def _desired_repository_links(
    root: Path, specs: list[dict[str, Any]], graph: _GraphSnapshot,
) -> list[dict[str, Any]]:
    required_paths = {
        endpoint["path"]
        for spec in specs
        for endpoint in (spec["source"], spec["target"])
    }
    nodes: dict[str, list[dict[str, Any]]] = {
        path: [] for path in required_paths
    }
    for node in graph.objects("nodes"):
        raw_source = node.get("source_file")
        if not isinstance(raw_source, str):
            continue
        source = _normalise_graph_source(raw_source, root)
        if source in nodes:
            nodes[source].append(node)

    links: list[dict[str, Any]] = []
    for index, spec in enumerate(specs):
        links.append(
            {
                "source": _repository_link_endpoint_node(spec["source"], nodes),
                "target": _repository_link_endpoint_node(spec["target"], nodes),
                "relation": spec["relation"],
                "confidence": "DECLARED",
                "confidence_score": 1.0,
                "weight": 1.0,
                "source_file": REPOSITORY_LINK_MANIFEST,
                "source_location": f"links[{index}]",
                "_origin": REPOSITORY_LINK_ORIGIN,
            }
        )
    return links


def _refresh_repository_links(root: Path) -> bool:
    graph_path = _require_repo_file(
        root,
        root / "graphify-out/graph.json",
        "Graphify graph",
    )
    specs = _repository_link_specs(root)
    temporary_name: str | None = None
    try:
        with graph_path.open("rb") as source:
            with mmap.mmap(source.fileno(), 0, access=mmap.ACCESS_READ) as data:
                graph = _GraphSnapshot(data)
                desired = _desired_repository_links(root, specs, graph)
                current = [
                    item for item in graph.objects("links")
                    if item.get("_origin") == REPOSITORY_LINK_ORIGIN
                ]
                if current == desired:
                    return False
                with tempfile.NamedTemporaryFile(
                    mode="wb", dir=graph_path.parent, prefix=".graph.json.",
                    suffix=".tmp", delete=False,
                ) as output:
                    temporary_name = output.name
                    _write_repository_link_graph(output, graph, desired)
                    output.flush()
                    os.fsync(output.fileno())
        os.replace(temporary_name, graph_path)
        temporary_name = None
    finally:
        if temporary_name:
            Path(temporary_name).unlink(missing_ok=True)
    return True


def _write_repository_link_graph(
    output: Any, graph: _GraphSnapshot, desired: list[dict[str, Any]],
) -> None:
    output.write(b'{"hyperedges":[')
    _write_graph_array_bytes(output, graph.raw_objects("hyperedges"), (), (), lambda _: False)
    output.write(b'],"input_tokens":')
    output.write(json.dumps(graph.scalar("input_tokens", 0)).encode("ascii"))
    output.write(b',"output_tokens":')
    output.write(json.dumps(graph.scalar("output_tokens", 0)).encode("ascii"))
    output.write(b',"nodes":[')
    _write_graph_array_bytes(output, graph.raw_objects("nodes"), (), (), lambda _: False)
    output.write(b'],"links":[')
    _write_graph_array_bytes(
        output, graph.raw_objects("links"), desired, (),
        lambda item: item.get("_origin") == REPOSITORY_LINK_ORIGIN,
        force_parse=True,
    )
    output.write(b'],"directed":')
    output.write(b"true" if bool(graph.scalar("directed", False)) else b"false")
    output.write(b"}\n")


def _graph_item_members(item: dict[str, Any]) -> tuple[Any, ...]:
    for key in ("nodes", "members", "node_ids"):
        value = item.get(key)
        if isinstance(value, list):
            return tuple(value)
    return ()


def _stream_rewrite_graph(
    root: Path,
    sources: tuple[str, ...],
    *,
    semantic_only: bool,
    patch_graph: Path | None = None,
) -> int:
    if not sources:
        return 0
    graph_path = root / "graphify-out/graph.json"
    if graph_path.is_symlink() or not graph_path.is_file():
        raise RuntimeError("Graphify graph must be a regular file")
    targets = set(sources)
    additions = {
        key: list(_graph_array(patch_graph, key)) if patch_graph is not None else []
        for key in ("hyperedges", "nodes", "links")
    }
    source_tokens = _raw_match_tokens(root, targets)
    removed_ids: set[object] = set()
    for raw in _graph_array_bytes(graph_path, "nodes"):
        if not any(token in raw for token in source_tokens):
            continue
        try:
            item = json.loads(raw)
        except json.JSONDecodeError as error:
            raise RuntimeError(f"invalid Graphify array item: {error}") from error
        if (
            isinstance(item, dict)
            and _selected_graph_item(item, root, targets, semantic_only=semantic_only)
            and item.get("id") is not None
        ):
            removed_ids.add(item["id"])
    reference_tokens = _raw_match_tokens(root, (*targets, *removed_ids))
    temporary_name: str | None = None
    removed = 0
    try:
        with tempfile.NamedTemporaryFile(
            mode="wb", dir=graph_path.parent, prefix=".graph.json.", suffix=".tmp", delete=False
        ) as output:
            temporary_name = output.name
            output.write(b'{"hyperedges":[')
            removed += _write_graph_array_bytes(
                output,
                _graph_array_bytes(graph_path, "hyperedges"),
                additions["hyperedges"],
                reference_tokens,
                lambda item: _selected_graph_item(
                    item, root, targets, semantic_only=semantic_only
                ) or any(member in removed_ids for member in _graph_item_members(item)),
            )
            output.write(b'],"input_tokens":')
            output.write(json.dumps(_top_level_scalar(graph_path, "input_tokens", 0)).encode("ascii"))
            output.write(b',"output_tokens":')
            output.write(json.dumps(_top_level_scalar(graph_path, "output_tokens", 0)).encode("ascii"))
            output.write(b',"nodes":[')
            removed += _write_graph_array_bytes(
                output,
                _graph_array_bytes(graph_path, "nodes"),
                additions["nodes"],
                source_tokens,
                lambda item: _selected_graph_item(
                    item, root, targets, semantic_only=semantic_only
                ),
            )
            output.write(b'],"links":[')
            removed += _write_graph_array_bytes(
                output,
                _graph_array_bytes(graph_path, "links"),
                additions["links"],
                reference_tokens,
                lambda item: _selected_graph_item(
                    item, root, targets, semantic_only=semantic_only
                )
                or item.get("source") in removed_ids
                or item.get("target") in removed_ids,
            )
            output.write(b'],"directed":')
            output.write(
                b"true" if bool(_top_level_scalar(graph_path, "directed", False)) else b"false"
            )
            output.write(b"}\n")
            output.flush()
            os.fsync(output.fileno())
        if removed or any(additions.values()):
            os.replace(temporary_name, graph_path)
            temporary_name = None
    finally:
        if temporary_name:
            Path(temporary_name).unlink(missing_ok=True)
    return removed


def _in_memory_rewrite_graph(
    root: Path,
    sources: tuple[str, ...],
    *,
    semantic_only: bool,
    patch_graph: Path | None = None,
) -> int:
    if not sources:
        return 0
    graph_path = root / "graphify-out/graph.json"
    payload = _read_json_object(graph_path, "Graphify graph")
    _validate_graph_payload(payload)
    additions = {
        key: list(_graph_array(patch_graph, key)) if patch_graph is not None else []
        for key in ("hyperedges", "nodes", "links")
    }
    targets = set(sources)
    removed_ids = {
        item.get("id")
        for item in payload.get("nodes", [])
        if isinstance(item, dict)
        and _selected_graph_item(item, root, targets, semantic_only=semantic_only)
        and item.get("id") is not None
    }
    removed = 0

    def retained(items: object, remove: Any) -> list[dict[str, Any]]:
        nonlocal removed
        result: list[dict[str, Any]] = []
        for item in items if isinstance(items, list) else []:
            if not isinstance(item, dict):
                raise RuntimeError("Graphify array item is not an object")
            if remove(item):
                removed += 1
            else:
                result.append(item)
        return result

    hyperedges = retained(
        payload.get("hyperedges", []),
        lambda item: _selected_graph_item(
            item, root, targets, semantic_only=semantic_only
        )
        or any(member in removed_ids for member in _graph_item_members(item)),
    )
    nodes = retained(
        payload.get("nodes", []),
        lambda item: _selected_graph_item(
            item, root, targets, semantic_only=semantic_only
        ),
    )
    links = retained(
        payload.get("links", []),
        lambda item: _selected_graph_item(
            item, root, targets, semantic_only=semantic_only
        )
        or item.get("source") in removed_ids
        or item.get("target") in removed_ids,
    )
    if removed or any(additions.values()):
        updated = {
            "hyperedges": [*hyperedges, *additions["hyperedges"]],
            "input_tokens": payload.get("input_tokens", 0),
            "output_tokens": payload.get("output_tokens", 0),
            "nodes": [*nodes, *additions["nodes"]],
            "links": [*links, *additions["links"]],
            "directed": bool(payload.get("directed", False)),
        }
        _write_json_atomic(graph_path, updated, compact=True)
    return removed


def _rewrite_graph(
    root: Path,
    sources: tuple[str, ...],
    *,
    semantic_only: bool,
    patch_graph: Path | None = None,
) -> int:
    graph_path = root / "graphify-out/graph.json"
    rewrite = (
        _in_memory_rewrite_graph
        if graph_path.stat().st_size <= GRAPH_STREAM_THRESHOLD_BYTES
        else _stream_rewrite_graph
    )
    return rewrite(
        root,
        sources,
        semantic_only=semantic_only,
        patch_graph=patch_graph,
    )


def _merge_targeted_manifest(
    root: Path,
    sources: tuple[str, ...],
    patch_manifest: Path | None,
) -> None:
    manifest_path = root / "graphify-out/manifest.json"
    payload = _read_json_object(manifest_path, "Graphify manifest")
    targets = set(sources)
    for raw in tuple(payload):
        if _display_path(raw, root) in targets:
            payload.pop(raw, None)
    if patch_manifest is not None and patch_manifest.is_file():
        patch = _read_json_object(patch_manifest, "targeted Graphify manifest")
        payload.update(patch)
    _validate_manifest_payload(payload)
    _write_json_atomic(manifest_path, payload)


def _targeted_streaming_update(root: Path, sources: tuple[str, ...]) -> bool:
    _verify_graphify_runtime()
    previous_sources = load_graph_sources(root)
    with tempfile.TemporaryDirectory(prefix="tetra-graphify-patch-") as directory:
        patch_root = Path(directory)
        copied = 0
        for raw in sources:
            source = _lexical_absolute(raw, root)
            if source.is_symlink() or not source.is_file() or raw == ".graphifyignore":
                continue
            destination = patch_root / raw
            destination.parent.mkdir(parents=True, exist_ok=True)
            shutil.copy2(source, destination)
            copied += 1
        patch_graph: Path | None = None
        patch_manifest: Path | None = None
        patch_sources = GraphSourceState(frozenset(), frozenset())
        if copied:
            previous = os.environ.get("GRAPHIFY_OUT")
            os.environ["GRAPHIFY_OUT"] = os.fspath(patch_root / "graphify-out")
            os.environ["GRAPHIFY_NO_TIPS"] = "1"
            try:
                from graphify.watch import _rebuild_code

                updated = _rebuild_code(
                    patch_root,
                    changed_paths=None,
                    force=True,
                    no_cluster=True,
                    block_on_lock=True,
                )
            finally:
                if previous is None:
                    os.environ.pop("GRAPHIFY_OUT", None)
                else:
                    os.environ["GRAPHIFY_OUT"] = previous
            if not updated:
                raise RuntimeError("targeted Graphify AST rebuild failed")
            _pack_import(patch_root, {})
            patch_graph = patch_root / "graphify-out/graph.json"
            patch_manifest = patch_root / "graphify-out/manifest.json"
            patch_sources = load_graph_sources(patch_root)
        removed = _rewrite_graph(
            root,
            sources,
            semantic_only=False,
            patch_graph=patch_graph,
        )
        _merge_targeted_manifest(root, sources, patch_manifest)
        if removed or copied:
            targets = frozenset(sources)
            updated_sources = GraphSourceState(
                (previous_sources.sources - targets) | patch_sources.sources,
                (previous_sources.semantic_sources - targets)
                | patch_sources.semantic_sources,
            )
            graph_path = root / "graphify-out/graph.json"
            _write_source_index(
                graph_path.parent / SOURCE_INDEX_NAME,
                graph_path,
                updated_sources,
            )
        return bool(removed or copied)


def _prune_graph_sources(
    root: Path,
    sources: tuple[str, ...],
    *,
    semantic_only: bool,
) -> int:
    if not sources:
        return 0
    previous = load_graph_sources(root)
    removed = _rewrite_graph(
        root,
        sources,
        semantic_only=semantic_only,
    )
    if removed:
        targets = frozenset(sources)
        updated = GraphSourceState(
            previous.sources if semantic_only else previous.sources - targets,
            previous.semantic_sources - targets,
        )
        graph_path = root / "graphify-out/graph.json"
        _write_source_index(
            graph_path.parent / SOURCE_INDEX_NAME,
            graph_path,
            updated,
        )
    return removed


def _clear_semantic_hashes(root: Path, sources: tuple[str, ...]) -> int:
    if not sources:
        return 0
    manifest_path = root / "graphify-out" / "manifest.json"
    if manifest_path.is_symlink():
        raise RuntimeError("Graphify manifest must not be a symbolic link")
    payload = _read_json_object(manifest_path, "Graphify manifest")
    targets = set(sources)
    changed = 0
    for raw_path, raw_entry in payload.items():
        if not isinstance(raw_path, str) or not isinstance(raw_entry, dict):
            continue
        source = _display_path(raw_path, root)
        if source in targets and raw_entry.get("semantic_hash"):
            raw_entry["semantic_hash"] = ""
            changed += 1
    if changed:
        _write_json_atomic(manifest_path, payload)
    return changed


def _stamp_local_coverage(root: Path, sources: tuple[str, ...]) -> int:
    if not sources:
        return 0
    manifest_path = root / "graphify-out" / "manifest.json"
    if manifest_path.is_symlink():
        raise RuntimeError("Graphify manifest must not be a symbolic link")
    payload = _read_json_object(manifest_path, "Graphify manifest")
    _validate_manifest_payload(payload)
    keys_by_source = {
        _display_path(raw_path, root): raw_path
        for raw_path in payload
        if isinstance(raw_path, str)
    }
    stamped = 0
    for source in sources:
        path = _lexical_absolute(source, root)
        try:
            resolved = path.resolve(strict=True)
            resolved.relative_to(root.resolve())
        except (OSError, RuntimeError, ValueError) as error:
            raise RuntimeError(f"cannot stamp local graph coverage for {source}") from error
        if path.is_symlink() or not path.is_file():
            raise RuntimeError(f"cannot stamp non-regular graph source: {source}")
        raw_key = keys_by_source.get(source, source)
        payload[raw_key] = {
            "mtime": path.stat().st_mtime,
            "ast_hash": _md5(path),
            "semantic_hash": "",
        }
        stamped += 1
    if stamped:
        _write_json_atomic(manifest_path, payload)
    return stamped


def _quarantine_invalid_artifacts(root: Path) -> tuple[str, ...]:
    repair_root = root / ".cache" / "knowledge-graph-repair"
    moved: list[str] = []
    for name in ("graph.json", "manifest.json"):
        path = root / "graphify-out" / name
        if path.is_symlink():
            raise RuntimeError(f"refusing to repair symbolic-link artifact: {path}")
        if not path.is_file():
            continue
        try:
            payload = json.loads(path.read_text(encoding="utf-8"))
            if not isinstance(payload, dict):
                raise ValueError("artifact root is not an object")
            if name == "graph.json":
                _validate_graph_payload(payload)
            else:
                _validate_manifest_payload(payload)
            continue
        except (OSError, RuntimeError, ValueError, json.JSONDecodeError):
            pass
        repair_root.mkdir(parents=True, exist_ok=True)
        digest = _sha256(path)[:16]
        destination = repair_root / f"{name}.{digest}.corrupt"
        suffix = 1
        while destination.exists() or destination.is_symlink():
            destination = repair_root / f"{name}.{digest}.{suffix}.corrupt"
            suffix += 1
        path.replace(destination)
        moved.append(destination.relative_to(root).as_posix())
    for name in (SOURCE_INDEX_NAME, CHECK_RECEIPT_NAME):
        path = root / "graphify-out" / name
        if path.is_symlink():
            raise RuntimeError(f"refusing to remove symbolic-link artifact: {path}")
        if path.is_file():
            path.unlink()
    return tuple(moved)


def _knowledge_graph_lock_path(root: Path) -> Path:
    digest = hashlib.sha256(os.fsencode(root.resolve())).hexdigest()
    return Path(tempfile.gettempdir()) / f"tetra-knowledge-graph-{digest}.lock"


@contextmanager
def _exclusive_lock(path: Path) -> Iterator[None]:
    flags = os.O_RDWR | os.O_CREAT
    flags |= getattr(os, "O_NOFOLLOW", 0)
    descriptor = os.open(path, flags, 0o600)
    with os.fdopen(descriptor, "r+b") as lock:
        metadata = os.fstat(lock.fileno())
        if not stat.S_ISREG(metadata.st_mode):
            raise RuntimeError(f"knowledge-graph lock is not a regular file: {path}")
        if hasattr(os, "getuid") and metadata.st_uid != os.getuid():
            raise RuntimeError(f"knowledge-graph lock has a different owner: {path}")
        if metadata.st_size == 0:
            lock.write(b"0")
            lock.flush()
        if os.name == "nt":
            import msvcrt

            lock.seek(0)
            msvcrt.locking(lock.fileno(), msvcrt.LK_LOCK, 1)
            try:
                yield
            finally:
                lock.seek(0)
                msvcrt.locking(lock.fileno(), msvcrt.LK_UNLCK, 1)
        else:
            import fcntl

            fcntl.flock(lock.fileno(), fcntl.LOCK_EX)
            try:
                yield
            finally:
                fcntl.flock(lock.fileno(), fcntl.LOCK_UN)


def _needs_id_migration(root: Path) -> bool:
    receipt = root / "graphify-out" / CHECK_RECEIPT_NAME
    if receipt.is_file() and not receipt.is_symlink():
        try:
            previous = _read_json_object(receipt, "Graphify receipt")
            if (
                previous.get("schemaVersion") == CHECK_RECEIPT_SCHEMA
                and previous.get("tetraCompiler") == _compiler_binding(root)
            ):
                return False
        except RuntimeError:
            pass
    return any(path.suffix in {".tetra", ".t4"} for path in load_manifest(root))


def refresh(
    root: Path,
    machine_output: bool = False,
) -> RefreshResult:
    with _exclusive_lock(_knowledge_graph_lock_path(root)):
        current = collect_graphify_state(root, persist_source_index=True)
        if current.index_errors:
            _quarantine_invalid_artifacts(root)
            current = collect_graphify_state(root, persist_source_index=True)
        graph_changed = False
        graph_compact = False
        # A Tetra change can affect references in every other compilation unit.
        full_rebuild = (
            not current.index_present or current.graph_limit_exceeded
            or _needs_id_migration(root)
            or any(
                path.endswith((".tetra", ".t4"))
                for path in (*current.local_stale, *current.deleted)
            )
        )
        if full_rebuild:
            graph_changed = _local_graphify_update(
                root,
                (),
                full=True,
                machine_output=machine_output,
            )
            current = collect_graphify_state(root)

        obsolete_sources = tuple(
            sorted(
                set(current.stale_graph_sources)
                | set(current.deleted)
                | set(current.excluded)
            )
        )
        if current.walk_errors and (obsolete_sources or current.semantic_stale):
            raise RuntimeError(
                "cannot prune graph sources after an incomplete filesystem scan"
            )
        if obsolete_sources:
            if _prune_graph_sources(
                root,
                obsolete_sources,
                semantic_only=False,
            ):
                graph_changed = True
                graph_compact = True
            _merge_targeted_manifest(root, obsolete_sources, None)
        semantic_only = tuple(
            sorted(set(current.semantic_stale) - set(current.local_stale))
        )
        if semantic_only:
            if _prune_graph_sources(
                root,
                semantic_only,
                semantic_only=True,
            ):
                graph_changed = True
                graph_compact = True
            _clear_semantic_hashes(root, semantic_only)
            _stamp_local_coverage(root, semantic_only)
        changed_paths = tuple(sorted(set(current.local_stale)))
        if changed_paths:
            graph_changed = _local_graphify_update(
                root,
                changed_paths,
                full=False,
                machine_output=machine_output,
            ) or graph_changed
            graph_compact = True
        if (graph_changed and not graph_compact) or (
            not graph_changed and current.graph_bytes > GRAPH_WARNING_BYTES
        ):
            _compact_graph_json(root)
        if _refresh_repository_links(root):
            graph_changed = True

        _refresh_codegraph(root, machine_output=machine_output)

        after = collect_graphify_state(root, persist_source_index=True)
        if after.semantic_stale:
            raise RuntimeError(
                "local semantic isolation did not converge; stale semantic nodes remain"
            )
        _write_check_receipt(root, after)
        return RefreshResult(after, collect_codegraph_state(root))


def parse_args() -> argparse.Namespace:
    parser = argparse.ArgumentParser(
        description="Check or refresh Tetra's repository knowledge indexes."
    )
    parser.add_argument("mode", choices=("check", "refresh"))
    parser.add_argument("--root", type=Path, default=ROOT)
    parser.add_argument("--json", action="store_true")
    parser.add_argument(
        "--full-details",
        action="store_true",
        help="include every path in JSON output instead of bounded samples",
    )
    return parser.parse_args()


def main() -> int:
    if len(sys.argv) > 1 and sys.argv[1] == "__local-update":
        try:
            return _internal_local_update(sys.argv[2:])
        except (OSError, RuntimeError) as error:
            print(f"knowledge_graph: local update error: {error}", file=sys.stderr)
            return 2
    args = parse_args()
    root = args.root.resolve()
    if not (root / ".git").exists():
        print(f"knowledge_graph: not a repository root: {root}", file=sys.stderr)
        return 2
    try:
        _ensure_graphify_runtime()
        if args.mode == "check":
            with _exclusive_lock(_knowledge_graph_lock_path(root)):
                graphify = collect_graphify_state(root)
                codegraph = collect_codegraph_state(root)
            print_report(
                graphify,
                codegraph,
                args.json,
                full_details=args.full_details,
            )
            return 1 if graphify.stale or codegraph.stale else 0
        result = refresh(root, args.json)
    except (OSError, RuntimeError) as error:
        print(f"knowledge_graph: error: {error}", file=sys.stderr)
        return 2

    print_report(
        result.graphify,
        result.codegraph,
        args.json,
        full_details=args.full_details,
    )
    return 1 if result.graphify.stale or result.codegraph.stale else 0


if __name__ == "__main__":
    raise SystemExit(main())
