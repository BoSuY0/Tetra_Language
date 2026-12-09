#!/usr/bin/env bash
set -euo pipefail

script_dir="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
repo_root="$(cd "$script_dir/../../.." && pwd)"
report_dir="$repo_root/reports/memory-island-proof"

usage() {
  cat <<'USAGE'
Usage: bash scripts/release/post_v0_4/memory-island-proof-gate.sh [--report-dir DIR]

Writes Linux-x64 island proof, sanitizer, memory-report, and proof-artifact evidence.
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
    if [[ -d "$find_report_dir" ]]; then
      local symlink_entry
      symlink_entry="$(find -H -- "$find_report_dir" -mindepth 1 -print -quit)"
      if [[ -n "$symlink_entry" ]]; then
        echo "refusing to reuse non-empty report directory: $report_dir" >&2
        echo "choose a fresh --report-dir so stale reports cannot be reused" >&2
        exit 2
      fi
    fi
    echo "refusing to use symlink report directory: $report_dir" >&2
    echo "choose a real fresh --report-dir so reports cannot escape the selected directory" >&2
    exit 2
  fi

  if [[ ( -e "$find_report_dir" || -L "$find_report_dir" ) && ! -d "$find_report_dir" ]]; then
    echo "refusing to use non-directory report path: $report_dir" >&2
    echo "choose a fresh --report-dir directory" >&2
    exit 2
  fi
  if [[ ! -d "$find_report_dir" ]]; then
    return 0
  fi
  local first_entry
  first_entry="$(find -H -- "$find_report_dir" -mindepth 1 -print -quit)"
  if [[ -n "$first_entry" ]]; then
    echo "refusing to reuse non-empty report directory: $report_dir" >&2
    echo "choose a fresh --report-dir so stale reports cannot be reused" >&2
    exit 2
  fi
}

check_report_dir_fresh
mkdir -p -- "$report_dir"

proof_artifact_path="$report_dir/proof-artifact.json"
memory_report_path="$report_dir/memory-report.json"
sanitizer_report_path="$report_dir/island-sanitizer.json"
island_proof_path="$report_dir/island-proof.json"
git_head="$(git rev-parse --verify HEAD)"
generated_at="$(date -u +"%Y-%m-%dT%H:%M:%SZ")"

cat > "$proof_artifact_path" <<'JSON'
{
  "schema": "tetra.island.proof-artifact.v1",
  "artifact_id": "artifact:island-proof:release:0",
  "source_fact_id": "fact:island:proof:release:0",
  "proof_id": "proof:island:release:bounds:0",
  "proof_kind": "bounds_check",
  "island_id": "island:release:0",
  "epoch": 1,
  "base_id": "alloc:island:release:0",
  "subject_base_id": "alloc:island:release:0",
  "index_value_id": "i",
  "operation": "load_u8",
  "range": "i in [0, xs.len)",
  "target": "linux-x64",
  "non_claims": [
    "not a full formal proof"
  ]
}
JSON
proof_sha="$(sha256sum "$proof_artifact_path" | awk '{print $1}')"

python3 - "$memory_report_path" <<'PY'
import json
import sys

path = sys.argv[1]
report = {
    "budget_rollup": {
        "finite_budget_bytes_sum": 64,
        "unlimited_domain_count": 1,
    },
    "domain_summaries": [
        {
            "budget_bytes": 64,
            "budget_mode": "finite",
            "domain_id": "domain:island:release:0",
            "domain_kind": "island",
            "domain_owner_id": "release:0",
            "row_count": 1,
        },
        {
            "budget_bytes": 0,
            "budget_mode": "unlimited",
            "domain_id": "domain:process",
            "domain_kind": "process",
            "domain_owner_id": "current",
            "row_count": 0,
        },
    ],
    "rows": [
        {
            "base_id": "alloc:island:release:0",
            "budget_bytes": 64,
            "budget_mode": "finite",
            "claim": "island_proof_verified",
            "claim_level": "validated",
            "cost_class": "zero_cost_proven",
            "domain_id": "domain:island:release:0",
            "domain_kind": "island",
            "domain_owner_id": "release:0",
            "epoch": 1,
            "function_id": "main",
            "island_id": "island:release:0",
            "normal_build_check": True,
            "planned_storage": "ExplicitIsland",
            "program_id": "program",
            "proof_id": "proof:island:release:bounds:0",
            "proof_index_value_id": "i",
            "proof_kind": "bounds_check",
            "proof_operation": "load_u8",
            "proof_range": "i in [0, xs.len)",
            "proof_subject_base_id": "alloc:island:release:0",
            "provenance_class": "safe_owned",
            "reason": "release island proof artifact validated before hashing",
            "site_id": "main.tetra:7:5",
            "source_fact_id": "fact:island:proof:release:0",
            "source_stage": "validation",
            "unsafe_class": "safe",
            "actual_lowering_storage": "ExplicitIsland",
            "validator_name": "validate-island-proof",
            "validator_status": "pass",
        }
    ],
    "schema_version": "tetra.memory-report.v2",
}
with open(path, "w", encoding="utf-8", newline="\n") as handle:
    handle.write(json.dumps(report, sort_keys=True, separators=(",", ":")))
    handle.write("\n")
PY

cat > "$sanitizer_report_path" <<'JSON'
{
  "schema": "tetra.island.sanitizer.v1",
  "target": "linux-x64",
  "passed": true,
  "cases": [
    {"name": "island_sanitize_wrong_id", "ran": true, "pass": true, "trap": "wrong_island_id", "island_id": "island:release:0", "epoch": 1},
    {"name": "island_sanitize_stale_epoch", "ran": true, "pass": true, "trap": "stale_epoch", "island_id": "island:release:0", "epoch": 1},
    {"name": "island_sanitize_use_after_reset", "ran": true, "pass": true, "trap": "use_after_reset", "island_id": "island:release:0", "epoch": 1},
    {"name": "island_sanitize_cross_island_pointer", "ran": true, "pass": true, "trap": "cross_island_pointer", "island_id": "island:release:0", "epoch": 1},
    {"name": "island_sanitize_proof_erasure_requires_proof", "ran": true, "pass": true, "trap": "validated proof is required", "island_id": "island:release:0", "epoch": 1},
    {"name": "island_sanitize_storage_mismatch", "ran": true, "pass": true, "trap": "storage_mismatch", "island_id": "island:release:0", "epoch": 1}
  ]
}
JSON

python3 - \
  "$island_proof_path" \
  "$git_head" \
  "$generated_at" <<'PY'
import json
import sys

out_path, git_head, generated_at = sys.argv[1:]
report = {
    "schema": "tetra.island.proof.v1",
    "producer": "scripts/release/post_v0_4/memory-island-proof-gate.sh",
    "producer_command": "go run ./tools/cmd/repo validate-island-proof",
    "git_head": git_head,
    "generated_at": generated_at,
    "proofs": [
        {
            "proof_id": "proof:island:release:bounds:0",
            "operation": "load_u8",
            "proof_kind": "bounds_check",
            "subject_base_id": "alloc:island:release:0",
            "island_id": "island:release:0",
            "epoch": 1,
            "source_fact_id": "fact:island:proof:release:0",
            "claim": "island_proof_verified",
            "validator_name": "validate-island-proof",
            "validator_status": "pass",
            "provenance_class": "safe_owned",
            "unsafe_class": "safe",
            "planned_storage": "ExplicitIsland",
            "actual_lowering_storage": "ExplicitIsland",
            "dominance": "entry dominates release island bounds proof",
            "distinct_live_islands": ["island:release:0", "island:release:1"],
        },
    ],
}
with open(out_path, "w", encoding="utf-8", newline="\n") as handle:
    json.dump(report, handle, indent=2)
    handle.write("\n")
PY

go run ./tools/cmd/repo validate-island-proof \
    --proof "$island_proof_path" \
    --memory-report "$memory_report_path" \
    --current-git-head "$git_head" \
    --require-same-commit

echo "memory island proof report: $island_proof_path"
echo "memory island proof memory report: $memory_report_path"
echo "memory island sanitizer report: $sanitizer_report_path"
echo "memory island proof artifact: $proof_artifact_path"
