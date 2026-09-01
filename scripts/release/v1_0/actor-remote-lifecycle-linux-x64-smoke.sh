#!/usr/bin/env bash
set -euo pipefail

script_dir="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
repo_root="$(cd "$script_dir/../../.." && pwd)"
report_dir_arg="reports/v1-actor-remote-lifecycle/fresh"

usage() {
  cat <<'USAGE'
Usage: bash scripts/release/v1_0/actor-remote-lifecycle-linux-x64-smoke.sh [--report-dir DIR]

Runs the Rust broker lifecycle suite, the native Go Actor lifecycle suite, and
an ordered two-process PREPARE/CLAIM/monitor smoke. It writes only below the
fresh report directory.
USAGE
}

while [[ $# -gt 0 ]]; do
  case "$1" in
    --report-dir)
      [[ $# -ge 2 ]] || { usage >&2; exit 2; }
      report_dir_arg="$2"
      shift 2
      ;;
    -h | --help)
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
source "$repo_root/scripts/release/surface/report-dir-guard.sh"
report_dir="$({
  surface_release_require_fresh_report_dir \
    "$report_dir_arg" \
    "$repo_root" \
    "actor_remote_lifecycle_gate:"
})"
log_dir="$report_dir/logs"
mkdir -p "$log_dir"

if [[ -z "${GOCACHE:-}" ]]; then
  export GOCACHE="$repo_root/.cache/go-build-actor-remote-lifecycle-smoke"
fi
if [[ -z "${GOTMPDIR:-}" ]]; then
  export GOTMPDIR="$repo_root/.cache/go-tmp-actor-remote-lifecycle-smoke"
fi
mkdir -p "$GOCACHE" "$GOTMPDIR"

cargo test \
  --manifest-path compiler/internal/actorbroker/Cargo.toml \
  --test remote_lifecycle \
  >"$log_dir/rust-broker.log" 2>&1

go test -buildvcs=false \
  ./compiler/internal/actorsrt \
  -run 'RemoteSpawn|RemoteMonitor' \
  -count=1 \
  >"$log_dir/go-runtime.log" 2>&1

request_fifo="$report_dir/remote-lifecycle-request.fifo"
response_fifo="$report_dir/remote-lifecycle-response.fifo"
mkfifo "$request_fifo" "$response_fifo"
rust_pid=""
go_pid=""

cleanup() {
  if [[ -n "$rust_pid" ]]; then
    kill "$rust_pid" 2>/dev/null || true
  fi
  if [[ -n "$go_pid" ]]; then
    kill "$go_pid" 2>/dev/null || true
  fi
  rm -f "$request_fifo" "$response_fifo"
}
trap cleanup EXIT

TETRA_REMOTE_LIFECYCLE_REQUEST_FIFO="$request_fifo" \
TETRA_REMOTE_LIFECYCLE_RESPONSE_FIFO="$response_fifo" \
  cargo test \
    --manifest-path compiler/internal/actorbroker/Cargo.toml \
    --test remote_lifecycle \
    remote_lifecycle_two_process_broker \
    -- --exact \
    >"$log_dir/two-process-broker.log" 2>&1 &
rust_pid="$!"

TETRA_REMOTE_LIFECYCLE_REQUEST_FIFO="$request_fifo" \
TETRA_REMOTE_LIFECYCLE_RESPONSE_FIFO="$response_fifo" \
  go test -buildvcs=false \
    ./compiler/internal/actorsrt \
    -run '^TestRemoteMonitorTwoProcessRuntimeV1$' \
    -count=1 \
    >"$log_dir/two-process-runtime.log" 2>&1 &
go_pid="$!"

wait "$rust_pid"
rust_pid=""
wait "$go_pid"
go_pid=""
rm -f "$request_fifo" "$response_fifo"
trap - EXIT

git_head="$(git rev-parse --verify HEAD)"
actor_source_api_sha256="fef7f0078340c658d53312ce1fbc96fe"
actor_source_api_sha256+="48bfb09e9e1fc390f6ca85d04cf41301"
actor_physical_abi_sha256="e070852f92905ade5bfc98712c18fa64"
actor_physical_abi_sha256+="1eec2ebafd4d55c34d3255726428eb24"
actor_relations_abi_sha256="2f6799bd477f351a531f97122f986914"
actor_relations_abi_sha256+="1313a87db690dd0ed9e73e201cf7aee4"
actor_wire_abi_sha256="2884fb9ef341881805f908f955fb5c71"
actor_wire_abi_sha256+="07dc6b38d1e9b50ce061591fb65cf9a9"
actor_distribution_abi_sha256="5d8e286ed8f554087e17df0961d73654"
actor_distribution_abi_sha256+="3e05126dda8d370e480b876bb00c7e0f"
cat >"$report_dir/actor-remote-lifecycle-linux-x64-smoke.json" <<REPORT
{
  "schema": "tetra.actor.remote-lifecycle-smoke.v1",
  "pass": true,
  "target": "linux-x64",
  "git_head": "$git_head",
  "authority": {
    "actor_source_api_sha256": "$actor_source_api_sha256",
    "actor_physical_abi_sha256": "$actor_physical_abi_sha256",
    "actor_relations_abi_sha256": "$actor_relations_abi_sha256",
    "actor_wire_abi_sha256": "$actor_wire_abi_sha256",
    "actor_distribution_abi_sha256": "$actor_distribution_abi_sha256"
  },
  "limits": {
    "combined_spawn_supervisors": 4096,
    "spawn_supervisors_per_owner": 32,
    "monitor_proxies": 32768,
    "renewal_frames_per_tick": 99,
    "renew_period_ns": 2000000000,
    "lease_expiry_ns": 10000000000,
    "resolution_horizon_ns": 120000000000
  },
  "two_process": {
    "ordered_prepare_claim": true,
    "ack_publication_sequence_nonzero": true,
    "monitor_ack_before_cancel": true,
    "zero_live_lifecycle_resources": true
  },
  "nonclaims": [
    "exactly-once execution after application side effects",
    "detached remote Actors",
    "distributed supervisor trees",
    "persisted lifecycle across node restart",
    "cross-region consensus"
  ]
}
REPORT

echo "Actor remote lifecycle smoke report: $report_dir/actor-remote-lifecycle-linux-x64-smoke.json"
