#!/usr/bin/env bash
set -euo pipefail

script_dir="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
repo_root="$(cd "$script_dir/../../.." && pwd)"
report_dir="$repo_root/reports/memory-runtime-latency"

usage() {
  cat <<'USAGE'
Usage: bash scripts/release/post_v0_4/memory-runtime-latency-gate.sh [--report-dir DIR]

Runs the memory runtime latency/cost canary and writes tetra.memory.runtime-latency.v1 evidence.
USAGE
}

while [[ $# -gt 0 ]]; do
  case "$1" in
    --report-dir)
      if [[ $# -lt 2 ]]; then
        echo "error: --report-dir requires a value" >&2
        usage >&2
        exit 2
      fi
      report_dir="$2"
      shift 2
      ;;
    -h|--help)
      usage
      exit 0
      ;;
    *)
      echo "error: unknown argument: $1" >&2
      usage >&2
      exit 2
      ;;
  esac
done

cd "$repo_root"

check_report_dir_fresh() {
  local find_report_dir="$report_dir"
  if [[ "$find_report_dir" == -* ]]; then
    find_report_dir="./$find_report_dir"
  fi
  if [[ -L "$find_report_dir" ]]; then
    echo "refusing to use symlink report directory: $report_dir" >&2
    exit 2
  fi
  if [[ ( -e "$find_report_dir" || -L "$find_report_dir" ) && ! -d "$find_report_dir" ]]; then
    echo "refusing to use non-directory report path: $report_dir" >&2
    exit 2
  fi
  if [[ ! -d "$find_report_dir" ]]; then
    return 0
  fi
  local first_entry
  first_entry="$(find -H -- "$find_report_dir" -mindepth 1 -print -quit)"
  if [[ -n "$first_entry" ]]; then
    echo "refusing to reuse non-empty report directory: $report_dir" >&2
    echo "choose a fresh --report-dir so stale latency evidence cannot be reused" >&2
    exit 2
  fi
}

json_escape() {
  local value="$1"
  value=${value//\\/\\\\}
  value=${value//\"/\\\"}
  value=${value//$'\n'/\\n}
  printf '%s' "$value"
}

check_report_dir_fresh
mkdir -p -- "$report_dir/logs"

bench_command="go test ./tools/internal/repocmd/memory-production-smoke -run 'Benchmark|RequiredPassingBenchmarks' -count=1"
bench_log="$report_dir/logs/memory-runtime-latency.log"
go test ./tools/internal/repocmd/memory-production-smoke -run \
  'Benchmark|RequiredPassingBenchmarks' -count=1 >"$bench_log" 2>&1

cat >"$report_dir/bench-summary.json" <<SUMMARY
{"latency_canary":"pass","schema":"tetra.memory.runtime-latency-summary.v1","command":"$bench_command","non_claims":["latency-only report is not leak proof","not an official performance claim"]}
SUMMARY

report_path="$report_dir/memory-runtime-latency.json"
cat >"$report_path" <<REPORT
{
  "schema": "tetra.memory.runtime-latency.v1",
  "target": "linux-x64",
  "status": "pass",
  "gate_type": "latency_cost_canary",
  "blocks_release": false,
  "commands": [
    "$bench_command",
    "go run ./tools/cmd/repo validate-memory-gates --kind bench --report $(json_escape "$report_path") --report-dir $(json_escape "$report_dir")"
  ],
  "artifacts": {
    "bench_summary": "bench-summary.json"
  },
  "non_claims": [
    "latency-only report is not leak proof",
    "not an official performance claim"
  ]
}
REPORT

go run ./tools/cmd/repo validate-memory-gates --kind bench --report "$report_path" --report-dir \
  "$report_dir"
echo "memory runtime latency canary report: $report_path"
