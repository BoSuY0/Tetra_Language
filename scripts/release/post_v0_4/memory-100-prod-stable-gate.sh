#!/usr/bin/env bash
set -euo pipefail

script_dir="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
repo_root="$(cd "$script_dir/../../.." && pwd)"
report_dir_arg="reports/memory-100/final/aggregate"

usage() {
  cat << 'USAGE'
Usage: bash scripts/release/post_v0_4/memory-100-prod-stable-gate.sh [--report-dir DIR]

Runs the scoped Memory100 aggregate evidence gate. The gate requires a fresh
report directory, Memory production evidence, RAM Contract release evidence,
integrated Memory/Islands/Surface evidence, scoped raw/allocation/proof/fuzz/
proof-transition/runtime-memory/semantic-safety/leak-resource aggregate artifacts,
docs claim policy evidence, artifact hashes, same-commit metadata, and the
validate-memory-100-prod-stable validator.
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
gate_contract="scripts/release/post_v0_4/contracts/memory-100-prod-stable-linux-x64.json"
source "$repo_root/scripts/release/surface/report-dir-guard.sh"
source "$script_dir/memory-100-prod-stable-gate/helpers.sh"
if [[ -z "${GOCACHE:-}" ]]; then
  export GOCACHE="$repo_root/.cache/go-build-memory-100-prod-stable-gate"
fi
if [[ -z "${GOTMPDIR:-}" ]]; then
  export GOTMPDIR="$repo_root/.cache/go-tmp-memory-100-prod-stable-gate"
fi
mkdir -p "$GOCACHE" "$GOTMPDIR"

go run ./tools/cmd/repo run-gate \
  --contract "$gate_contract" \
  --report-dir "$report_dir_arg" \
  --dry-run > /dev/null

report_dir="$(
  surface_release_require_fresh_report_dir \
    "$report_dir_arg" \
    "$repo_root" \
    "memory100_prod_stable_gate:"
)"
memory_production_dir="$report_dir_arg/memory-production"
ram_contract_dir="$report_dir_arg/ram-contract"
integrated_dir="$report_dir_arg/integrated"
raw_memory_dir="$report_dir/raw-memory-contract"
allocation_dir="$report_dir/allocation-lowering"
proof_store_dir="$report_dir/proof-store"
proof_transition_dir="$report_dir/proof-transition"
runtime_memory_dir="$report_dir/runtime-memory"
memory_fuzz_dir="$report_dir/memory-fuzz"
semantic_safety_dir="$report_dir/semantic-safety"
leak_resource_dir="$report_dir/leak-resource"
docs_manifest_dir="$report_dir/docs-manifest"
aggregate_manifest_path="$report_dir/memory-100-prod-stable-manifest.json"

bash "$script_dir/memory-production-linux-x64-smoke.sh" --report-dir "$memory_production_dir"
bash "$script_dir/ram-contract-linux-x64-smoke.sh" --report-dir "$ram_contract_dir"
bash "$script_dir/memory-islands-surface-production-gate.sh" --report-dir "$integrated_dir"

git_head="$(git rev-parse --verify HEAD)"
generated_at="$(date -u +"%Y-%m-%dT%H:%M:%SZ")"
git_dirty=false
if ! git diff --quiet 2> /dev/null ||
  ! git diff --cached --quiet 2> /dev/null ||
  [[ -n "$(git ls-files --others --exclude-standard 2> /dev/null)" ]]; then
  git_dirty=true
fi
memory100_verdict="MEMORY100_SCOPED_READY_LOCAL"
if [[ "$git_dirty" == true ]]; then
  memory100_verdict="MEMORY100_SCOPED_READY_DIRTY"
fi
git_status_json="$(
  git status --short --branch |
    python3 -c 'import json, sys; print(json.dumps([line.rstrip("\\n") for line in sys.stdin]))'
)"

mkdir -p \
  "$raw_memory_dir" \
  "$allocation_dir" \
  "$proof_store_dir" \
  "$proof_transition_dir" \
  "$runtime_memory_dir" \
  "$memory_fuzz_dir" \
  "$semantic_safety_dir" \
  "$leak_resource_dir" \
  "$docs_manifest_dir"

memory100_write_raw_memory_contract
memory100_write_allocation_lowering_report
memory100_copy_proof_store_summary
memory100_write_proof_transition_report
memory100_write_runtime_memory_contract
memory100_run_fuzz_reports
memory100_prepare_commands
memory100_write_semantic_safety_matrix
memory100_write_leak_resource_report
memory100_write_claim_policy
memory100_write_manifest

go run ./tools/cmd/repo validate-artifact-hashes \
  --write \
  --root "$report_dir" \
  --out "$report_dir/artifact-hashes.json"
go run ./tools/cmd/repo validate-artifact-hashes --manifest "$report_dir/artifact-hashes.json"
go run ./tools/cmd/repo validate-memory-100-prod-stable \
  --report-dir "$report_dir" \
  --current-git-head "$git_head"

echo "Memory100 aggregate manifest: $aggregate_manifest_path"
echo "Memory100 artifact hashes: $report_dir/artifact-hashes.json"
