#!/usr/bin/env python3
"""Report test2json failures without treating missing results as a pass."""

import argparse
import html
import json
from pathlib import Path


def read_results(path):
    failures = set()
    running = set()
    try:
        stream = path.open(encoding="utf-8", errors="replace")
    except FileNotFoundError:
        return failures, running
    with stream:
        for line in stream:
            try:
                event = json.loads(line)
            except json.JSONDecodeError:
                continue
            if not isinstance(event, dict):
                continue
            package, test = event.get("Package"), event.get("Test")
            if not isinstance(package, str) or not isinstance(test, str) or not test:
                continue
            key = (package, test)
            action = event.get("Action")
            if action == "run":
                running.add(key)
            elif action in ("pass", "skip", "fail"):
                running.discard(key)
                if action == "fail":
                    failures.add(key)
    return failures, running


def render(commit, failures, running):
    lines = ["## Deep memory check failed", "", f"Commit: `{html.escape(commit)}`", ""]
    if failures:
        lines.extend(["Failed tests:", ""])
        lines.extend(
            f"- `{html.escape(pkg)} :: {html.escape(test)}`" for pkg, test in sorted(failures)
        )
    else:
        lines.append("No individual test failure was recorded. Check the build and test log.")
    if running:
        lines.extend(["", "Tests still running when the log ended:", ""])
        lines.extend(
            f"- `{html.escape(pkg)} :: {html.escape(test)}`" for pkg, test in sorted(running)
        )
    return "\n".join(lines) + "\n"


def main():
    parser = argparse.ArgumentParser()
    parser.add_argument("--commit", required=True)
    parser.add_argument("--log", type=Path, required=True)
    parser.add_argument("--summary", type=Path, required=True)
    args = parser.parse_args()
    failures, running = read_results(args.log)
    report = render(args.commit, failures, running)
    print(report, end="")
    with args.summary.open("a", encoding="utf-8") as summary:
        summary.write(report)


if __name__ == "__main__":
    main()
