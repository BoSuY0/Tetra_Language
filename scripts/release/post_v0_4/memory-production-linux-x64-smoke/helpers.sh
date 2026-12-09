#!/usr/bin/env bash
set -euo pipefail

# Usage: source scripts/release/post_v0_4/memory-production-linux-x64-smoke/helpers.sh

memory_production_check_report_dir_fresh() {
  local report_dir="$1"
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

  if [[ (-e "$find_report_dir" || -L "$find_report_dir") && ! -d "$find_report_dir" ]]; then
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

memory_production_json_string() {
  local value="$1"
  value=${value//\\/\\\\}
  value=${value//\"/\\\"}
  value=${value//$'\n'/\\n}
  printf '"%s"' "$value"
}

memory_production_join_command() {
  local IFS=' '
  printf '%s' "$*"
}

memory_production_write_island_proof_fixtures() {
  local island_proof_memory_report_path="$1"
  local island_proof_path="$2"
  local git_head="$3"
  local generated_at="$4"

  python3 - "$island_proof_memory_report_path" << 'PY'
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
        }
    ],
    "rows": [
        {
            "actual_lowering_storage": "ExplicitIsland",
            "alias_state": "unique",
            "base_id": "alloc:release:island:0",
            "budget_bytes": 64,
            "budget_mode": "finite",
            "claim": "island_proof_verified",
            "claim_level": "validated",
            "cost_class": "instrumentation_only",
            "domain_id": "domain:island:release:0",
            "domain_kind": "island",
            "domain_owner_id": "release:0",
            "epoch": 1,
            "function_id": "island-proof-verifier-fixture",
            "island_id": "island:release:0",
            "planned_storage": "ExplicitIsland",
            "program_id": "release-memory-production",
            "proof_id": "proof:release:island:borrow:1",
            "proof_kind": "island_epoch",
            "proof_operation": "island_borrow",
            "proof_subject_base_id": "alloc:release:island:0",
            "provenance_class": "safe_known",
            "reason": "release fixture proving independent island verifier gate",
            "site_id": "island:release:borrow:1",
            "source_fact_id": "fact:release:island-proof:1",
            "source_stage": "validation",
            "unsafe_class": "safe",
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
  cat > "$island_proof_path" << ISLAND_PROOF
{
  "schema": "tetra.island.proof.v1",
  "producer": "tools/validators/islandproof/release-fixture",
  "producer_command": "go run ./tools/cmd/repo validate-island-proof",
  "git_head": "$git_head",
  "generated_at": "$generated_at",
  "proofs": [
    {
      "proof_id": "proof:release:island:borrow:1",
      "operation": "island_borrow",
      "proof_kind": "island_epoch",
      "subject_base_id": "alloc:release:island:0",
      "island_id": "island:release:0",
      "epoch": 1,
      "source_fact_id": "fact:release:island-proof:1",
      "claim": "island_proof_verified",
      "provenance_class": "safe_known",
      "unsafe_class": "safe",
      "validator_name": "validate-island-proof",
      "validator_status": "pass",
      "planned_storage": "ExplicitIsland",
      "actual_lowering_storage": "ExplicitIsland",
      "dominance": "entry dominates release island borrow",
      "distinct_live_islands": ["island:release:0", "island:release:1"]
    }
  ]
}
ISLAND_PROOF
}
