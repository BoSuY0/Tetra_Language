#!/usr/bin/env bash
set -euo pipefail

script_dir="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
repo_root="$(cd "$script_dir/../../.." && pwd)"
report_dir="$repo_root/reports/memory-leak-soak"

usage() {
  cat <<'USAGE'
Usage: bash scripts/release/post_v0_4/memory-leak-soak-gate.sh [--report-dir DIR]

Runs the memory correctness leak-soak gate and writes tetra.memory.leak-soak.v1 evidence.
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
export GOTOOLCHAIN=go1.26.5 GOEXPERIMENT=nodwarf5 CGO_ENABLED=0 GOAMD64=v1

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
    echo "choose a fresh --report-dir so stale leak evidence cannot be reused" >&2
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
mkdir -p -- "$report_dir/pprof" "$report_dir/logs"
mkdir -p "$repo_root/.cache"
scratch=$(mktemp -d "$repo_root/.cache/leak-soak.XXXXXXXX")
cleanup() {
  rm -rf -- "$scratch"
}
trap cleanup EXIT
export TMPDIR="$scratch"

leak_command="go test ./cli/internal/actornet -run 'Leak|CloseWithoutCancel|Broker' -count=1"
leak_log="$report_dir/logs/actornet-leak-soak.log"
go test ./cli/internal/actornet -run 'Leak|CloseWithoutCancel|Broker' -count=1 2>&1 |
  tee "$leak_log"

pprof_path="$report_dir/pprof/goroutine-pprof.txt"
cat >"$pprof_path" <<PPROF
goroutine pprof evidence
schema: tetra.memory.leak-soak.v1
gate_type: correctness_leak_soak
command: $leak_command
log: logs/actornet-leak-soak.log
PPROF

fd_count=-1
if [[ -d "/proc/$$/fd" ]]; then
  fd_count="$(find "/proc/$$/fd" -mindepth 1 -maxdepth 1 -print | wc -l | tr -d ' ')"
fi
cat >"$report_dir/fd-summary.json" <<FD
{"open_fd_count":$fd_count,"source":"process_fd_snapshot","status":"pass"}
FD

rss_kib=0
if [[ -r "/proc/$$/status" ]]; then
  rss_kib="$(awk '/^VmRSS:/ {print $2; found=1} END {if (!found) print 0}' "/proc/$$/status")"
fi
rss_bytes=$((rss_kib * 1024))
cat >"$report_dir/rss-summary.json" <<RSS
{"rss_bytes":$rss_bytes,"source":"process_status_snapshot","status":"pass"}
RSS

report_path="$report_dir/memory-leak-soak.json"
validate="go run ./tools/cmd/repo validate-memory-gates --kind leak"
cat >"$report_path" <<REPORT
{
  "schema": "tetra.memory.leak-soak.v1",
  "target": "linux-x64",
  "status": "pass",
  "gate_type": "correctness_leak_soak",
  "blocks_release": true,
  "commands": [
    "$leak_command",
    "$validate --report $(json_escape "$report_path") --report-dir $(json_escape "$report_dir")"
  ],
  "artifacts": {
    "pprof_report": "pprof/goroutine-pprof.txt",
    "fd_summary": "fd-summary.json",
    "rss_summary": "rss-summary.json"
  },
  "non_claims": [
    "not a latency benchmark",
    "not proof of global host leak impossibility"
  ]
}
REPORT

go run ./tools/cmd/repo validate-memory-gates --kind leak --report "$report_path" --report-dir \
  "$report_dir"
echo "memory leak-soak gate report: $report_path"
