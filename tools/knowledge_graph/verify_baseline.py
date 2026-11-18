#!/usr/bin/env python3
"""Run the versioned 12-query knowledge-graph acceptance corpus."""

from __future__ import annotations

import argparse
from concurrent.futures import ThreadPoolExecutor, as_completed
import importlib
import json
import os
from pathlib import Path
import subprocess
import sys

ROOT = Path(__file__).resolve().parents[2]
if str(ROOT) not in sys.path:
    sys.path.insert(0, str(ROOT))

knowledge_graph = importlib.import_module("scripts.tools.knowledge_graph")


DEFAULT_BASELINE = ROOT / "docs/contracts/knowledge_graph_baseline.v1.json"
DEFAULT_GRAPH = ROOT / "graphify-out/graph.json"
DEFAULT_JOBS = 4
DEFAULT_QUERY_TIMEOUT_SECONDS = 60.0


def run_query(
    query: dict[str, object],
    codegraph: knowledge_graph.CodeGraphRuntime,
    graphify: tuple[str, ...],
    graph_path: Path,
    timeout_seconds: float,
) -> tuple[str, str | None]:
    query_id = str(query["id"])
    tool = str(query["tool"])
    command = [
        *(codegraph.command if tool == "codegraph" else graphify),
        *query["argv"],
    ]
    if tool == "graphify":
        command.extend(["--graph", os.fspath(graph_path)])
        environment = {
            **os.environ,
            "DO_NOT_TRACK": "1",
            "GRAPHIFY_NO_TIPS": "1",
        }
    else:
        environment = knowledge_graph._codegraph_environment(ROOT)
        copy_path = os.environ.get("TETRA_VERIFY_CODEGRAPH_COPY")
        if copy_path:
            try:
                copy = Path(copy_path)
                if not copy.is_absolute() or copy.is_symlink():
                    raise ValueError("copy path must be an absolute real directory")
                resolved = copy.resolve(strict=True)
                resolved.relative_to((ROOT / ".cache").resolve(strict=True))
                if resolved != copy or not resolved.is_dir():
                    raise ValueError("copy path must be inside image scratch")
            except (OSError, ValueError) as error:
                return query_id, f"{query_id}: invalid CodeGraph copy: {error}"
            command = [
                "bwrap", "--ro-bind", "/", "/", "--bind", os.fspath(copy),
                os.fspath(ROOT / ".codegraph"), "--", *command,
            ]
    try:
        result = subprocess.run(
            command,
            cwd=ROOT,
            env=environment,
            text=True,
            stdout=subprocess.PIPE,
            stderr=subprocess.STDOUT,
            check=False,
            timeout=timeout_seconds,
        )
    except subprocess.TimeoutExpired:
        return query_id, (
            f"{query_id}: timeout>{timeout_seconds:g}s, "
            f"command={' '.join(command)}"
        )
    except OSError as error:
        return query_id, f"{query_id}: execution failed: {error}"
    anchors = query["expected_anchors"]
    missing = [anchor for anchor in anchors if anchor not in result.stdout]
    if result.returncode != 0 or missing:
        return query_id, (
            f"{query_id}: exit={result.returncode}, missing={missing}, "
            f"command={' '.join(command)}"
        )
    return query_id, None


def graphify_runtime() -> tuple[str, ...]:
    launcher = knowledge_graph._graphify_binary()
    try:
        first_line = launcher.read_text(encoding="utf-8").splitlines()[0]
    except (OSError, UnicodeDecodeError, IndexError) as error:
        raise RuntimeError(f"cannot read Graphify launcher: {error}") from error
    if not first_line.startswith("#!"):
        raise RuntimeError("Graphify launcher has no Python shebang")
    interpreter = Path(first_line[2:].strip().split()[0])
    if not interpreter.is_absolute() or not interpreter.is_file():
        raise RuntimeError(f"Graphify interpreter is not a regular file: {interpreter}")
    version_check = subprocess.run(
        [
            os.fspath(interpreter),
            "-c",
            (
                "import importlib.metadata as m; "
                "print(m.version('graphifyy'), end='')"
            ),
        ],
        cwd=ROOT,
        env={**os.environ, "PYTHONDONTWRITEBYTECODE": "1"},
        text=True,
        stdout=subprocess.PIPE,
        stderr=subprocess.PIPE,
        check=False,
    )
    if (
        version_check.returncode != 0
        or version_check.stdout != knowledge_graph.GRAPHIFY_VERSION
    ):
        detail = version_check.stderr.strip() or version_check.stdout.strip()
        raise RuntimeError(
            "Graphify runtime version check failed: "
            f"expected {knowledge_graph.GRAPHIFY_VERSION}; {detail}"
        )
    return (os.fspath(interpreter), "-m", "graphify")


def main() -> int:
    parser = argparse.ArgumentParser()
    parser.add_argument("--baseline", type=Path, default=DEFAULT_BASELINE)
    parser.add_argument("--graph", type=Path, default=DEFAULT_GRAPH)
    parser.add_argument("--jobs", type=int, default=DEFAULT_JOBS)
    parser.add_argument(
        "--query-timeout-seconds",
        type=float,
        default=DEFAULT_QUERY_TIMEOUT_SECONDS,
    )
    args = parser.parse_args()

    try:
        payload = json.loads(args.baseline.read_text(encoding="utf-8"))
        if payload.get("schema") != "tetra.knowledge-graph-baseline.v1":
            raise ValueError("unsupported knowledge-graph corpus schema")
        contract = payload["contract"]
        queries = payload["queries"]
        if not isinstance(queries, list) or not queries:
            raise ValueError("queries must be a non-empty list")
        if not isinstance(contract, dict) or contract.get("query_count") != len(queries):
            raise ValueError("contract.query_count does not match queries")
        tools = contract.get("tools")
        if tools != ["codegraph", "graphify"]:
            raise ValueError("contract.tools must be ['codegraph', 'graphify']")
        if any(not isinstance(query, dict) for query in queries):
            raise ValueError("every query must be an object")
        query_ids = [query.get("id") for query in queries]
        if len(query_ids) != len(set(query_ids)) or any(not item for item in query_ids):
            raise ValueError("query IDs must be non-empty and unique")
        if any(query.get("tool") not in tools for query in queries):
            raise ValueError("query uses a tool outside contract.tools")
        if args.jobs < 1:
            raise ValueError("jobs must be positive")
        if args.query_timeout_seconds <= 0:
            raise ValueError("query timeout must be positive")
        for query in queries:
            argv = query.get("argv")
            anchors = query.get("expected_anchors")
            if not isinstance(argv, list) or not argv or not all(
                isinstance(item, str) and item for item in argv
            ):
                raise ValueError(f"query {query['id']} has invalid argv")
            if not isinstance(anchors, list) or not anchors or not all(
                isinstance(item, str) and item for item in anchors
            ):
                raise ValueError(f"query {query['id']} has invalid expected_anchors")
        graph_path = args.graph.resolve(strict=True)
        graph_path.relative_to(ROOT)
        if args.graph.is_symlink() or not graph_path.is_file():
            raise ValueError("graph must be a regular repository-local file")
        codegraph = knowledge_graph._codegraph_runtime(ROOT)
        if codegraph is None:
            raise FileNotFoundError("repository-local CodeGraph is not installed")
        graphify = graphify_runtime()
    except (
        OSError,
        KeyError,
        RuntimeError,
        TypeError,
        ValueError,
        json.JSONDecodeError,
        FileNotFoundError,
    ) as exc:
        print(f"knowledge graph baseline: {exc}", file=sys.stderr)
        return 2

    workers = min(args.jobs, len(queries))
    print(
        f"knowledge graph baseline: {len(queries)} queries, workers={workers}, "
        f"timeout={args.query_timeout_seconds:g}s",
        flush=True,
    )
    failures: list[str] = []
    with ThreadPoolExecutor(max_workers=workers) as executor:
        futures = [
            executor.submit(
                run_query,
                query,
                codegraph,
                graphify,
                graph_path,
                args.query_timeout_seconds,
            )
            for query in queries
        ]
        for future in as_completed(futures):
            query_id, failure = future.result()
            if failure is None:
                print(f"PASS {query_id}", flush=True)
            else:
                failures.append(failure)
                print(f"FAIL {failure}", file=sys.stderr, flush=True)

    if failures:
        print(f"{len(queries) - len(failures)}/{len(queries)} passed", file=sys.stderr)
        return 1
    print(f"{len(queries)}/{len(queries)} passed")
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
