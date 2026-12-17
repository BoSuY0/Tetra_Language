#!/usr/bin/env bash
set -euo pipefail

script_dir="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
repo_root="$(cd "$script_dir/../../.." && pwd)"
report_dir="$repo_root/reports/post-v0.4"

usage() {
  cat << 'USAGE'
Usage: bash scripts/release/post_v0_4/memory-production-linux-x64-smoke.sh [--report-dir DIR]

Runs executable Linux-x64 Memory Production Core smoke and writes
tetra.memory.production.v1 evidence.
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
export GOTOOLCHAIN=go1.26.5 GOEXPERIMENT=nodwarf5 CGO_ENABLED=0 GOAMD64=v1
source "$script_dir/memory-production-linux-x64-smoke/helpers.sh"
if [[ -z "${GOCACHE:-}" ]]; then
  export GOCACHE="$repo_root/.cache/go-build-memory-production-release"
fi
if [[ -z "${GOTMPDIR:-}" ]]; then
  export GOTMPDIR="$repo_root/.cache/go-tmp-memory-production-release"
fi
mkdir -p "$GOCACHE" "$GOTMPDIR"

memory_production_check_report_dir_fresh "$report_dir"
mkdir -p -- "$report_dir"
report_path="$report_dir/memory-production-linux-x64.json"
ram_measurement_path="$report_dir/ram-measurement.json"
targets_path="$report_dir/targets.json"
memory_fuzz_dir="$report_dir/memory-fuzz-tier1"
ram_contract_dir="$report_dir/ram-contract"
island_proof_path="$report_dir/island-proof-verifier.json"
island_proof_memory_report_path="$report_dir/island-proof-memory-report.json"
memory_leak_dir="$report_dir/memory-leak-soak"
memory_latency_dir="$report_dir/memory-runtime-latency"
memory_release_manifest_path="$report_dir/memory-release-manifest.json"
git_head="$(git rev-parse --verify HEAD)"

go run ./tools/cmd/repo memory-production-smoke \
  --report "$report_path" \
  --ram-measurement-report "$ram_measurement_path" \
  --git-head "$git_head"
go run ./tools/cmd/repo validate-memory-production --report "$report_path"
go run ./cli/cmd/tetra targets --format=json > "$targets_path"
go run ./tools/cmd/repo validate-targets --report "$targets_path"
go run ./tools/cmd/repo memory-fuzz-short --tier 1 --report-dir "$memory_fuzz_dir" --git-head \
  "$git_head"
go run ./tools/cmd/repo validate-memory-fuzz-oracle \
  --report "$memory_fuzz_dir/memory-fuzz-oracle.json" \
  --artifact-dir "$memory_fuzz_dir" \
  --current-git-head "$git_head"
bash "$script_dir/ram-contract-linux-x64-smoke.sh" --report-dir "$ram_contract_dir"
generated_at="$(date -u +"%Y-%m-%dT%H:%M:%SZ")"
memory_production_write_island_proof_fixtures \
  "$island_proof_memory_report_path" \
  "$island_proof_path" \
  "$git_head" \
  "$generated_at"
go run ./tools/cmd/repo validate-island-proof \
  --proof "$island_proof_path" \
  --memory-report "$island_proof_memory_report_path" \
  --current-git-head "$git_head" \
  --require-same-commit
bash scripts/release/post_v0_4/memory-leak-soak-gate.sh --report-dir "$memory_leak_dir"
go run ./tools/cmd/repo validate-memory-gates \
  --kind leak \
  --report "$memory_leak_dir/memory-leak-soak.json" \
  --report-dir "$memory_leak_dir"
bash scripts/release/post_v0_4/memory-runtime-latency-gate.sh --report-dir "$memory_latency_dir"
go run ./tools/cmd/repo validate-memory-gates \
  --kind bench \
  --report "$memory_latency_dir/memory-runtime-latency.json" \
  --report-dir "$memory_latency_dir"

memory_production_command="$(
  memory_production_join_command \
    go run ./tools/cmd/repo memory-production-smoke \
    --report "$report_path" \
    --ram-measurement-report "$ram_measurement_path" \
    --git-head "$git_head"
)"
target_report_command="$(
  memory_production_join_command \
    go run ./cli/cmd/tetra targets \
    --format=json \
    '>' "$targets_path"
)"
validate_targets_command="$(
  memory_production_join_command \
    go run ./tools/cmd/repo validate-targets \
    --report "$targets_path"
)"
memory_fuzz_command="$(
  memory_production_join_command \
    go run ./tools/cmd/repo memory-fuzz-short \
    --tier 1 \
    --report-dir "$memory_fuzz_dir" \
    --git-head "$git_head"
)"
validate_memory_fuzz_command="$(
  memory_production_join_command \
    go run ./tools/cmd/repo validate-memory-fuzz-oracle \
    --report "$memory_fuzz_dir/memory-fuzz-oracle.json" \
    --artifact-dir "$memory_fuzz_dir" \
    --current-git-head "$git_head"
)"
ram_contract_command="$(
  memory_production_join_command \
    bash scripts/release/post_v0_4/ram-contract-linux-x64-smoke.sh \
    --report-dir "$ram_contract_dir"
)"
island_proof_command="$(
  memory_production_join_command \
    go run ./tools/cmd/repo validate-island-proof \
    --proof "$island_proof_path" \
    --memory-report "$island_proof_memory_report_path" \
    --current-git-head "$git_head" \
    --require-same-commit
)"
memory_leak_command="$(
  memory_production_join_command \
    bash scripts/release/post_v0_4/memory-leak-soak-gate.sh \
    --report-dir "$memory_leak_dir"
)"
validate_memory_leak_command="$(
  memory_production_join_command \
    go run ./tools/cmd/repo validate-memory-gates \
    --kind leak \
    --report "$memory_leak_dir/memory-leak-soak.json" \
    --report-dir "$memory_leak_dir"
)"
memory_latency_command="$(
  memory_production_join_command \
    bash scripts/release/post_v0_4/memory-runtime-latency-gate.sh \
    --report-dir "$memory_latency_dir"
)"
validate_memory_latency_command="$(
  memory_production_join_command \
    go run ./tools/cmd/repo validate-memory-gates \
    --kind bench \
    --report "$memory_latency_dir/memory-runtime-latency.json" \
    --report-dir "$memory_latency_dir"
)"
artifact_hashes_write_command="$(
  memory_production_join_command \
    go run ./tools/cmd/repo validate-artifact-hashes \
    --write \
    --root "$report_dir" \
    --out "$report_dir/artifact-hashes.json"
)"
artifact_hashes_validate_command="$(
  memory_production_join_command \
    go run ./tools/cmd/repo validate-artifact-hashes \
    --manifest "$report_dir/artifact-hashes.json"
)"
validate_memory_release_command="$(
  memory_production_join_command \
    go run ./tools/cmd/repo validate-memory-production \
    --report "$report_path" \
    --manifest "$memory_release_manifest_path" \
    --report-dir "$report_dir" \
    --current-git-head "$git_head"
)"

cat > "$memory_release_manifest_path" << MANIFEST
{
  "schema": "tetra.memory.release-manifest.v1",
  "target": "linux-x64",
  "git_head": "$git_head",
  "generated_at": "$generated_at",
  "report_dir": ".",
  "hash_manifest": "artifact-hashes.json",
  "commands": [
    {
      "name": "memory-production-smoke",
      "command": $(memory_production_json_string "$memory_production_command")
    },
    {
      "name": "target-report",
      "command": $(memory_production_json_string "$target_report_command")
    },
    {
      "name": "validate-targets",
      "command": $(memory_production_json_string "$validate_targets_command")
    },
    {
      "name": "memory-fuzz-short",
      "command": $(memory_production_json_string "$memory_fuzz_command")
    },
    {
      "name": "validate-memory-fuzz-oracle",
      "command": $(memory_production_json_string "$validate_memory_fuzz_command")
    },
    {
      "name": "ram-contract-gate",
      "command": $(memory_production_json_string "$ram_contract_command")
    },
    {
      "name": "island-proof-verifier",
      "command": $(memory_production_json_string "$island_proof_command")
    },
    {
      "name": "memory-leak-soak",
      "command": $(memory_production_json_string "$memory_leak_command")
    },
    {
      "name": "validate-memory-leak-soak",
      "command": $(memory_production_json_string "$validate_memory_leak_command")
    },
    {
      "name": "memory-runtime-latency",
      "command": $(memory_production_json_string "$memory_latency_command")
    },
    {
      "name": "validate-memory-runtime-latency",
      "command": $(memory_production_json_string "$validate_memory_latency_command")
    },
    {
      "name": "artifact-hashes-write",
      "command": $(memory_production_json_string "$artifact_hashes_write_command")
    },
    {
      "name": "artifact-hashes-validate",
      "command": $(memory_production_json_string "$artifact_hashes_validate_command")
    }
  ],
  "artifacts": [
    {
      "path": "memory-production-linux-x64.json",
      "kind": "memory_production_report",
      "schema": "tetra.memory.production.v1",
      "target": "linux-x64",
      "command": $(memory_production_json_string "$memory_production_command")
    },
    {
      "path": "ram-measurement.json",
      "kind": "ram_measurement_report",
      "schema": "tetra.memory.ram-measurement.v1",
      "target": "linux-x64",
      "command": $(memory_production_json_string "$memory_production_command")
    },
    {
      "path": "targets.json",
      "kind": "target_report",
      "target": "linux-x64",
      "command": $(memory_production_json_string "$target_report_command")
    },
    {
      "path": "memory-fuzz-tier1/memory-fuzz-oracle.json",
      "kind": "memory_fuzz_oracle_report",
      "schema": "tetra.memory-fuzz.oracle.v1",
      "target": "linux-x64",
      "command": $(memory_production_json_string "$memory_fuzz_command")
    },
    {
      "path": "memory-fuzz-tier1/summary.json",
      "kind": "memory_fuzz_summary",
      "schema": "tetra.memory-fuzz-short.summary.v1",
      "target": "linux-x64",
      "command": $(memory_production_json_string "$memory_fuzz_command")
    },
    {
      "path": "memory-fuzz-tier1/island-proof-fuzz-summary.json",
      "kind": "memory_fuzz_island_proof_summary",
      "schema": "tetra.island-proof-fuzz-summary.v1",
      "target": "linux-x64",
      "command": $(memory_production_json_string "$memory_fuzz_command")
    },
    {
      "path": "ram-contract/ram-contract-release-manifest.json",
      "kind": "ram_contract_release_manifest",
      "schema": "tetra.ram-contract.release-manifest.v1",
      "target": "linux-x64",
      "command": $(memory_production_json_string "$ram_contract_command")
    },
    {
      "path": "ram-contract/ram-contract-report.json",
      "kind": "ram_contract_report",
      "schema": "tetra.ram-contract-report.v1",
      "target": "linux-x64",
      "command": $(memory_production_json_string "$ram_contract_command")
    },
    {
      "path": "ram-contract/memory-grade-report.json",
      "kind": "ram_memory_grade_report",
      "schema": "tetra.memory-grade-report.v1",
      "target": "linux-x64",
      "command": $(memory_production_json_string "$ram_contract_command")
    },
    {
      "path": "ram-contract/proof-store-summary.json",
      "kind": "ram_proof_store_summary",
      "schema": "tetra.proof-store-summary.v1",
      "target": "linux-x64",
      "command": $(memory_production_json_string "$ram_contract_command")
    },
    {
      "path": "ram-contract/validation-pipeline-coverage.json",
      "kind": "ram_validation_pipeline_coverage",
      "schema": "tetra.validation-pipeline-coverage.v1",
      "target": "linux-x64",
      "command": $(memory_production_json_string "$ram_contract_command")
    },
    {
      "path": "ram-contract/heap-blockers.json",
      "kind": "ram_heap_blockers",
      "schema": "tetra.ram-blockers.v1",
      "target": "linux-x64",
      "command": $(memory_production_json_string "$ram_contract_command")
    },
    {
      "path": "ram-contract/copy-blockers.json",
      "kind": "ram_copy_blockers",
      "schema": "tetra.ram-blockers.v1",
      "target": "linux-x64",
      "command": $(memory_production_json_string "$ram_contract_command")
    },
    {
      "path": "ram-contract/fuzz/ram-contract-fuzz-oracle.json",
      "kind": "ram_contract_fuzz_oracle",
      "schema": "tetra.ram-contract-fuzz-oracle.v1",
      "target": "linux-x64",
      "command": $(memory_production_json_string "$ram_contract_command")
    },
    {
      "path": "ram-contract/artifact-hashes.json",
      "kind": "ram_contract_hash_manifest",
      "schema": "tetra.release-artifact-hashes.v1alpha1",
      "target": "linux-x64",
      "command": $(memory_production_json_string "$ram_contract_command")
    },
    {
      "path": "island-proof-verifier.json",
      "kind": "island_proof_verifier_report",
      "schema": "tetra.island.proof.v1",
      "target": "linux-x64",
      "command": $(memory_production_json_string "$island_proof_command")
    },
    {
      "path": "island-proof-memory-report.json",
      "kind": "island_proof_memory_report",
      "schema": "tetra.memory-report.v2",
      "target": "linux-x64",
      "command": $(memory_production_json_string "$island_proof_command")
    },
    {
      "path": "memory-leak-soak/memory-leak-soak.json",
      "kind": "memory_leak_soak_report",
      "schema": "tetra.memory.leak-soak.v1",
      "target": "linux-x64",
      "command": $(memory_production_json_string "$memory_leak_command")
    },
    {
      "path": "memory-leak-soak/pprof/goroutine-pprof.txt",
      "kind": "memory_leak_pprof_report",
      "target": "linux-x64",
      "command": $(memory_production_json_string "$memory_leak_command")
    },
    {
      "path": "memory-leak-soak/fd-summary.json",
      "kind": "memory_leak_fd_summary",
      "target": "linux-x64",
      "command": $(memory_production_json_string "$memory_leak_command")
    },
    {
      "path": "memory-leak-soak/rss-summary.json",
      "kind": "memory_leak_rss_summary",
      "target": "linux-x64",
      "command": $(memory_production_json_string "$memory_leak_command")
    },
    {
      "path": "memory-runtime-latency/memory-runtime-latency.json",
      "kind": "memory_runtime_latency_report",
      "schema": "tetra.memory.runtime-latency.v1",
      "target": "linux-x64",
      "command": $(memory_production_json_string "$memory_latency_command")
    },
    {
      "path": "memory-runtime-latency/bench-summary.json",
      "kind": "memory_runtime_latency_summary",
      "target": "linux-x64",
      "command": $(memory_production_json_string "$memory_latency_command")
    },
    {
      "path": "artifact-hashes.json",
      "kind": "artifact_hash_manifest",
      "schema": "tetra.release-artifact-hashes.v1alpha1",
      "target": "linux-x64",
      "command": $(memory_production_json_string "$artifact_hashes_write_command")
    }
  ]
}
MANIFEST
go run ./tools/cmd/repo validate-artifact-hashes \
  --write \
  --root "$report_dir" \
  --out "$report_dir/artifact-hashes.json"
go run ./tools/cmd/repo validate-artifact-hashes --manifest "$report_dir/artifact-hashes.json"
go run ./tools/cmd/repo validate-memory-production \
  --report "$report_path" \
  --manifest "$memory_release_manifest_path" \
  --report-dir "$report_dir" \
  --current-git-head "$git_head"

echo "memory production linux-x64 smoke report: $report_path"
echo "memory production RAM measurement report: $ram_measurement_path"
echo "memory production target capability report: $targets_path"
echo "memory production Tier 1 fuzz oracle report: $memory_fuzz_dir/memory-fuzz-oracle.json"
echo "memory production Tier 1 fuzz oracle summary: $memory_fuzz_dir/summary.json"
echo "memory production RAM contract report: $ram_contract_dir/ram-contract-report.json"
echo "memory production island proof fuzz summary: $memory_fuzz_dir/island-proof-fuzz-summary.json"
echo "memory production island proof verifier: $island_proof_path"
echo "memory production island proof memory report: $island_proof_memory_report_path"
echo "memory production leak-soak report: $memory_leak_dir/memory-leak-soak.json"
echo \
  "memory production runtime latency canary report: $memory_latency_dir/memory-runtime-latency.json"
echo "memory production release manifest: $memory_release_manifest_path"
echo "memory production linux-x64 artifact hashes: $report_dir/artifact-hashes.json"
