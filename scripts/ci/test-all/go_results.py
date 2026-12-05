#!/usr/bin/env python3
"""Check named gates against test events from the first Go stage."""

import json
import re
import sys


RUN, PASS, SKIP, FAIL = 1, 2, 4, 8
ACTIONS = {"run": RUN, "pass": PASS, "skip": SKIP, "fail": FAIL}


def collect(path):
    packages = {}
    with open(path, "rb") as events:
        for line in events:
            if not line.startswith(b"{"):
                continue
            try:
                event = json.loads(line)
            except (ValueError, UnicodeError):
                continue
            package = event.get("Package")
            action = ACTIONS.get(event.get("Action"), 0)
            name = event.get("Test", "")
            if not isinstance(package, str) or (
                package != "tetra_language" and not package.startswith("tetra_language/")
            ):
                continue
            if not isinstance(name, str) or (name and ("/" in name or not name.startswith("Test"))):
                continue
            if action:
                status = packages.setdefault(package, {})
                status[name] = status.get(name, 0) | action
    if not any(any(tests.values()) for tests in packages.values()):
        raise ValueError("the first Go stage emitted no test results")
    return packages


def package_path(pattern):
    if pattern == ".":
        return "tetra_language"
    if not pattern.startswith("./"):
        raise ValueError(f"unsupported Go package selector: {pattern}")
    return "tetra_language/" + pattern.removeprefix("./")


def require_names(packages, label, path, pattern, *names):
    tests = packages.get(package_path(path), {})
    for name in names:
        if not re.search(pattern, name) or tests.get(name) != RUN | PASS:
            raise ValueError(f"missing required {label} test pass: {path} {name}")


def require_scope(packages, pattern, *paths):
    passed = 0
    for path in paths:
        prefix = package_path(path.removesuffix("/..."))
        group = [
            tests for name, tests in packages.items()
            if name == prefix or (path.endswith("/...") and name.startswith(prefix + "/"))
        ]
        if not group:
            raise ValueError(f"the first Go stage omitted {path}")
        for tests in group:
            for name, action in tests.items():
                if not name or not re.search(pattern, name):
                    continue
                # The canonical gate independently checks whether skips are allowed.
                if action not in (RUN | PASS, RUN | SKIP):
                    raise ValueError(f"no passing or skipped result for {path} {name}")
                passed += action == RUN | PASS
    if not passed:
        raise ValueError(f"no tests passed in {', '.join(paths)} for {pattern}")
    print(f"Verified {passed} test passes from the first Go stage.")


def main():
    operation, path, *args = sys.argv[1:]
    if operation == "collect":
        json.dump(collect(path), sys.stdout, separators=(",", ":"))
        return
    with open(path, encoding="utf-8") as index:
        packages = json.load(index)
    if operation == "require-names":
        require_names(packages, *args)
    elif operation == "require-scope":
        require_scope(packages, *args)
    else:
        raise ValueError(f"unknown Go results operation: {operation}")


if __name__ == "__main__":
    try:
        main()
    except (OSError, ValueError) as error:
        sys.exit(str(error))
