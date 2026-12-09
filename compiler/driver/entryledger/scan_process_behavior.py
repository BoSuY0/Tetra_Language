#!/usr/bin/env python3
"""List tests in directories that mention cache or compiler profile fields."""

import argparse
import json
import os
import pathlib
import re

ROOT = pathlib.Path(__file__).resolve().parents[3]
ALIASES = {
    "CacheHits": "CacheHits",
    "cache_hits": "CacheHits",
    "CompiledModules": "CompiledModules",
    "compiled_modules": "CompiledModules",
    "EmitCompilerPhaseReport": "EmitCompilerPhaseReport",
    "emit_compiler_phase_report": "EmitCompilerPhaseReport",
    "CompilerPhaseProfilePath": "CompilerPhaseProfilePath",
    "PhaseDurationsMS": "PhaseDurationsMS",
    "phase_durations_ms": "PhaseDurationsMS",
    ".tetra_cache": "CacheFilesystem",
    "LoadCachedObject": "CacheFilesystem",
    "LoadCachedObjectForCodegenVariant": "CacheFilesystem",
}
FIELDS = re.compile(r"\.tetra_cache|\b(?:" + "|".join(
    re.escape(name) for name in ALIASES if name != ".tetra_cache"
) + r")\b")
TEST = re.compile(r"(?m)^func\s+(Test[A-Za-z0-9_]*)\s*\(\s*\w+\s+\*testing\.T\b")
MODULES = ("compiler", "cli", "tools", "internal", "benchmarks")


def inventory():
    directories = {}
    for name in MODULES:
        for current, dirs, files in os.walk(ROOT / name):
            dirs[:] = [d for d in dirs if d not in ("testdata", "vendor", ".cache", ".tetra_cache")]
            for filename in files:
                if not filename.endswith(".go"):
                    continue
                path = pathlib.Path(current) / filename
                raw = path.read_text(encoding="utf-8")
                parent = path.parent.relative_to(ROOT).as_posix()
                item = directories.setdefault(
                    parent, {"fields": set(), "files": set(), "tests": []},
                )
                fields = [ALIASES[field] for field in FIELDS.findall(raw)]
                if fields:
                    item["fields"].update(fields)
                    item["files"].add(path.relative_to(ROOT).as_posix())
                if filename.endswith("_test.go"):
                    item["tests"].extend(TEST.findall(raw))
    entries = []
    for directory, item in sorted(directories.items()):
        if item["fields"] and item["tests"]:
            entries.append({
                "directory": directory,
                "class": "process-behavior",
                "fields": sorted(item["fields"]),
                "source_files": sorted(item["files"]),
                "tests": sorted(set(item["tests"])),
            })
    return {
        "schema": "tetra.test.process-behavior-scan.v1",
        "scope": "Go files; all tests in each matching directory are classified",
        "limitations": [
            "Cross-package helpers and reflection cannot be excluded by this scan.",
            "Tests with incomplete coverage must run; this inventory is not a skip proof.",
        ],
        "entries": entries,
    }


def main():
    parser = argparse.ArgumentParser()
    parser.add_argument("--check", action="store_true")
    args = parser.parse_args()
    output = pathlib.Path(__file__).with_name("process_behavior.json")
    expected = json.dumps(inventory(), indent=2, ensure_ascii=False) + "\n"
    if args.check:
        if not output.is_file() or output.read_text(encoding="utf-8") != expected:
            raise SystemExit("process-behavior scan is stale")
    else:
        output.write_text(expected, encoding="utf-8")


if __name__ == "__main__":
    main()
