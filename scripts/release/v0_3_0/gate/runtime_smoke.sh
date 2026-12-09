#!/usr/bin/env bash
set -euo pipefail

# Usage: source scripts/release/v0_3_0/gate/runtime_smoke.sh

validate_runtime_smoke_report_source() {
  local target="$1"
  local source_path="$2"
  local expected_git_head="$3"

  if [[ -z "$source_path" ]]; then
    echo "release_v0_3_0_gate: missing runtime execution evidence for $target" >&2
    echo "release_v0_3_0_gate: set TETRA_MACOS_RUNTIME_SMOKE_REPORT and" \
      "TETRA_WINDOWS_RUNTIME_SMOKE_REPORT to host-gated --run=true smoke reports" >&2
    return 1
  fi
  if [[ ! -f "$source_path" ]]; then
    echo "release_v0_3_0_gate: runtime execution evidence for $target does not exist:" \
      "$source_path" >&2
    return 1
  fi

  go run ./tools/cmd/repo smoke-report-to-checklist \
    --validate-only \
    --report "$source_path" || return
  validate_runtime_smoke_report "$source_path" "$target" "$release_version" "$expected_git_head"
}
validate_runtime_smoke_report() {
  local report_path="$1"
  local expected_target="$2"
  local expected_version="$3"
  local expected_git_head="$4"
  local python_bin

  if ! python_bin="$(resolve_python)"; then
    return 1
  fi
  "$python_bin" - "$report_path" "$expected_target" "$expected_version" "$expected_git_head" << 'PY'
import json
import re
import sys
from datetime import datetime

report_path = sys.argv[1]
expected_target = sys.argv[2]
expected_version = sys.argv[3]
expected_git_head = sys.argv[4]
with open(report_path, "r", encoding="utf-8") as fh:
    report = json.load(fh)

def fail(message):
    print(f"release_v0_3_0_gate: runtime smoke evidence invalid: {message}", file=sys.stderr)
    sys.exit(1)

timestamp = report.get("timestamp")
try:
    if not isinstance(timestamp, str):
        raise ValueError("timestamp must be a string")
    timestamp_pattern = (
        r"\d{4}-\d{2}-\d{2}T\d{2}:\d{2}:\d{2}"
        r"(?:\.\d+)?(?:Z|[+-]\d{2}:\d{2})"
    )
    if not re.fullmatch(timestamp_pattern, timestamp):
        raise ValueError("timestamp must use RFC3339 separators and timezone")
    parsed_timestamp = datetime.fromisoformat(timestamp.replace("Z", "+00:00"))
    if parsed_timestamp.tzinfo is None:
        raise ValueError("timestamp must include a timezone")
except ValueError:
    fail(f"timestamp is not RFC3339: {timestamp!r}")

target = report.get("target")
if target != expected_target:
    fail(f"target is {target!r}, want {expected_target!r}")
host = report.get("host")
if host != expected_target:
    fail(f"host is {host!r}, want {expected_target!r}")
version = report.get("version")
if version != expected_version:
    fail(f"version is {version!r}, want {expected_version!r}")
git_head = report.get("git_head")
if git_head != expected_git_head:
    fail(f"git_head is {git_head!r}, want {expected_git_head!r}")
runner = report.get("runner", "")
if not isinstance(runner, str):
    fail("runner must be a string")
if runner:
    fail(f"runner is {runner!r}, want empty host-native runtime")
if not isinstance(report.get("islands_debug"), bool):
    fail("islands_debug must be a boolean")
build_only = report.get("build_only", False)
if not isinstance(build_only, bool):
    fail("build_only must be a boolean")
if build_only:
    fail(f"{expected_target} report is build_only")
cases = report.get("cases")
if not isinstance(cases, list) or not cases:
    fail("cases must be a non-empty array")
total = report.get("total")
passed = report.get("passed")
failed = report.get("failed")
if not isinstance(total, int) or isinstance(total, bool):
    fail("total must be an integer")
if not isinstance(passed, int) or isinstance(passed, bool):
    fail("passed must be an integer")
if not isinstance(failed, int) or isinstance(failed, bool):
    fail("failed must be an integer")
if total != len(cases) or passed != len(cases) or failed != 0:
    fail(
        f"counts got total={total!r} passed={passed!r} failed={failed!r}, "
        f"want total=passed={len(cases)} failed=0"
    )
required_cases = [
    "actors_pingpong",
    "actor_sleep_pingpong",
    "task_smoke",
    "time_sleep_smoke",
    "task_sleep_deadline_smoke",
    "task_join_wait_smoke",
    "deadline_aware_waits_smoke",
    "wait_composition_smoke",
]
case_by_name = {}
for case in cases:
    name = case.get("name", "<missing>")
    if not isinstance(name, str):
        fail("case name must be a string")
    if not str(name).strip():
        fail("contains a case with empty name")
    if name in case_by_name:
        fail(f"duplicate runtime case {name}")
    case_by_name[name] = case
    if case.get("unsupported", False):
        fail(f"case {name} is marked unsupported")
    if not isinstance(case.get("pass"), bool):
        fail(f"case {name} pass must be a boolean")
    if not isinstance(case.get("ran"), bool):
        fail(f"case {name} ran must be a boolean")
    if not case.get("pass", False):
        fail(f"case {name} did not pass")
    if not case.get("ran", False):
        fail(f"case {name} did not run")
    if "actual_exit" not in case:
        fail(f"case {name} is missing actual_exit")
    expected_exit = case.get("expected_exit")
    actual_exit = case.get("actual_exit")
    if not isinstance(expected_exit, int) or isinstance(expected_exit, bool):
        fail(f"case {name} expected_exit must be an integer")
    if not isinstance(actual_exit, int) or isinstance(actual_exit, bool):
        fail(f"case {name} actual_exit must be an integer")
    if actual_exit != expected_exit:
        fail(
            f"case {name} actual_exit={actual_exit!r}, "
            f"want expected_exit={expected_exit!r}"
        )
    if str(case.get("error", "")).strip():
        fail(f"case {name} has error text")
for required in required_cases:
    if required not in case_by_name:
        fail(f"missing required runtime case {required}")
PY
}
check_runtime_execution_evidence() {
  local current_git_head
  if ! current_git_head="$(git rev-parse --short HEAD 2> /dev/null)"; then
    echo "release_v0_3_0_gate: unable to determine current Git head for" \
      "runtime execution evidence" >&2
    return 1
  fi
  validate_runtime_smoke_report_source \
    "macos-x64" \
    "${TETRA_MACOS_RUNTIME_SMOKE_REPORT:-}" \
    "$current_git_head" || return
  validate_runtime_smoke_report_source \
    "windows-x64" \
    "${TETRA_WINDOWS_RUNTIME_SMOKE_REPORT:-}" \
    "$current_git_head" || return
  local runtime_tmp_dir="$tmp_dir/runtime-smoke-artifacts"
  local macos_tmp="$runtime_tmp_dir/macos-runtime-smoke.json"
  local windows_tmp="$runtime_tmp_dir/windows-runtime-smoke.json"
  local runtime_artifacts=(
    "$macos_tmp"
    "$windows_tmp"
    "$artifacts_dir/macos-runtime-smoke.json"
    "$artifacts_dir/windows-runtime-smoke.json"
  )
  mkdir -p "$runtime_tmp_dir"
  rm -f "${runtime_artifacts[@]}"
  cp -- "${TETRA_MACOS_RUNTIME_SMOKE_REPORT:-}" "$macos_tmp" || return
  cp -- "${TETRA_WINDOWS_RUNTIME_SMOKE_REPORT:-}" "$windows_tmp" || {
    rm -f "${runtime_artifacts[@]}"
    return 1
  }
  mv "$macos_tmp" "$artifacts_dir/macos-runtime-smoke.json" || return
  mv "$windows_tmp" "$artifacts_dir/windows-runtime-smoke.json" || {
    rm -f "$artifacts_dir/macos-runtime-smoke.json" "$artifacts_dir/windows-runtime-smoke.json"
    return 1
  }
}
