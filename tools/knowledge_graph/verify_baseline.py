#!/usr/bin/env python3
"""Run the versioned 12-query knowledge-graph acceptance corpus."""

from __future__ import annotations

import argparse
import json
from pathlib import Path
import shutil
import subprocess
import sys


DEFAULT_BASELINE = Path("docs/contracts/knowledge_graph_baseline.v1.json")
DEFAULT_GRAPH = Path("graphify-out/graph.json")
LOCAL_CODEGRAPH = Path(".codegraph-tool/node_modules/.bin/codegraph")


def executable(value: str | None, local: Path, fallback: str) -> str:
    if value:
        return value
    if local.is_file():
        return str(local)
    found = shutil.which(fallback)
    if found:
        return found
    raise FileNotFoundError(f"cannot find {fallback}; expected {local}")


def main() -> int:
    parser = argparse.ArgumentParser()
    parser.add_argument("--baseline", type=Path, default=DEFAULT_BASELINE)
    parser.add_argument("--graph", type=Path, default=DEFAULT_GRAPH)
    parser.add_argument("--codegraph")
    parser.add_argument("--graphify")
    args = parser.parse_args()

    try:
        payload = json.loads(args.baseline.read_text(encoding="utf-8"))
        queries = payload["queries"]
        codegraph = executable(args.codegraph, LOCAL_CODEGRAPH, "codegraph")
        graphify = executable(args.graphify, Path("graphify"), "graphify")
    except (OSError, KeyError, json.JSONDecodeError, FileNotFoundError) as exc:
        print(f"knowledge graph baseline: {exc}", file=sys.stderr)
        return 2

    failures: list[str] = []
    for query in queries:
        tool = query["tool"]
        command = [codegraph if tool == "codegraph" else graphify, *query["argv"]]
        if tool == "graphify":
            command.extend(["--graph", str(args.graph)])
        result = subprocess.run(command, text=True, stdout=subprocess.PIPE,
                                stderr=subprocess.STDOUT, check=False)
        missing = [anchor for anchor in query["expected_anchors"] if anchor not in result.stdout]
        if result.returncode != 0 or missing:
            failures.append(
                f"{query['id']}: exit={result.returncode}, missing={missing}, "
                f"command={' '.join(command)}"
            )
        else:
            print(f"PASS {query['id']}")

    if failures:
        for failure in failures:
            print(f"FAIL {failure}", file=sys.stderr)
        print(f"{len(queries) - len(failures)}/{len(queries)} passed", file=sys.stderr)
        return 1
    print(f"{len(queries)}/{len(queries)} passed")
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
