#!/usr/bin/env bash
set -euo pipefail

script_dir="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
repo_root="$(cd "$script_dir/../../.." && pwd)"
cd "$repo_root"

report_dir=""
require_clean=0
release_version="v0.4.0"
release_artifact="tetra.release.v0_4_0.gate-report.v1"
release_gate_command="bash scripts/release/v0_4_0/gate.sh"
started_at="$(date -u +%Y-%m-%dT%H:%M:%SZ)"

usage() {
  cat << 'USAGE'
Usage: bash scripts/release/v0_4_0/gate.sh [--report-dir DIR] [--require-clean]

Notes:
- This gate validates the scoped Linux-x64 v0.4.0 production objective.
- EcoNet, non-Linux target runtimes, WASM target runtimes, and full v1.0
  language guarantees are outside this production claim.
- It requires ./tetra version == v0.4.0 and ./t version parity before expensive
  release evidence can run.
- Artifact mapping: tetra.release.v0_4_0.gate-report.v1
- The first implemented step is a readiness preflight over manifest, feature
  registry, target runtime status, and v0.4.0 scope decisions.
USAGE
}

while [[ $# -gt 0 ]]; do
  case "$1" in
    --report-dir)
      if [[ $# -lt 2 || -z "${2:-}" ]]; then
        echo "release_v0_4_0_gate: --report-dir requires a directory" >&2
        usage >&2
        exit 2
      fi
      report_dir="$2"
      shift 2
      ;;
    --require-clean)
      require_clean=1
      shift
      ;;
    -h | --help)
      usage
      exit 0
      ;;
    *)
      echo "release_v0_4_0_gate: unknown option $1" >&2
      usage >&2
      exit 2
      ;;
  esac
done

if [[ -z "$report_dir" ]]; then
  report_dir="reports/release-v0.4.0-gate-$(date -u +%Y%m%d-%H%M%S)"
fi

check_report_dir_fresh() {
  if [[ (-e "$report_dir" || -L "$report_dir") && ! -d "$report_dir" ]]; then
    echo "release_v0_4_0_gate: refusing to use non-directory report path: $report_dir" >&2
    echo "release_v0_4_0_gate: choose a fresh --report-dir directory" >&2
    exit 2
  fi
  if [[ ! -d "$report_dir" ]]; then
    return 0
  fi
  local first_entry
  local find_report_dir="$report_dir"
  if [[ "$find_report_dir" == -* ]]; then
    find_report_dir="./$find_report_dir"
  fi
  first_entry="$(find -H "$find_report_dir" -mindepth 1 -print -quit)"
  if [[ -n "$first_entry" ]]; then
    echo "release_v0_4_0_gate: refusing to reuse non-empty report directory: $report_dir" >&2
    echo "release_v0_4_0_gate: choose a fresh --report-dir so stale reports cannot be reused" >&2
    exit 2
  fi
}

check_report_dir_fresh

source "$(dirname "${BASH_SOURCE[0]}")/helpers.sh"

check_tag_ready_clean_worktree() {
  local status
  if ! status="$(git status --porcelain --untracked-files=all 2>&1)"; then
    echo "release_v0_4_0_gate: tag-ready clean worktree check failed" >&2
    printf '%s\n' "$status" >&2
    return 1
  fi
  if [[ -n "$status" ]]; then
    echo "release_v0_4_0_gate: blocked: tag-ready clean worktree required (--require-clean)" >&2
    echo "release_v0_4_0_gate: git status --porcelain --untracked-files=all" \
      "reported dirty state:" >&2
    printf '%s\n' "$status" >&2
    return 1
  fi
}

tmp_dir="$(mktemp -d)"
trap 'rm -rf "$tmp_dir"' EXIT
steps_md="$tmp_dir/steps.md"
steps_jsonl="$tmp_dir/steps.jsonl"
: > "$steps_md"
: > "$steps_jsonl"
step_count=0
failed_count=0

check_versions() {
  local tetra_version
  local short_version
  tetra_version="$(./tetra version 2> /dev/null || true)"
  short_version="$(./t version 2> /dev/null || true)"
  if [[ "$tetra_version" != "$release_version" ]]; then
    echo "expected ./tetra version $release_version, got ${tetra_version:-<missing>}" >&2
    return 1
  fi
  if [[ "$short_version" != "$release_version" ]]; then
    echo "expected ./t version $release_version, got ${short_version:-<missing>}" >&2
    return 1
  fi
}

check_go_test_packages() {
  env \
    -u TETRA_SECURITY_REVIEW_SIGNOFF \
    -u TETRA_RELEASE_GATE_CI_ALLOW_MISSING_SECURITY_SIGNOFF \
    -u TETRA_MACOS_RUNTIME_SMOKE_REPORT \
    -u TETRA_WINDOWS_RUNTIME_SMOKE_REPORT \
    go test ./compiler/... ./cli/... ./tools/... -count=1
}

check_techempower_reports() {
  local report
  local reports=(
    "docs/benchmarks/techempower_local_smoke_skip_db_report.json"
    "docs/benchmarks/techempower_scram_single_query_local_report.json"
    "docs/benchmarks/techempower_scram_single_query_matrix_local_report.json"
    "docs/benchmarks/techempower_scram_endpoint_matrix_local_report.json"
  )
  for report in "${reports[@]}"; do
    if [[ "$report" == "docs/benchmarks/techempower_local_smoke_skip_db_report.json" ]]; then
      go run ./tools/cmd/validate-techempower-report --report "$report" --allow-skip-db
    else
      go run ./tools/cmd/validate-techempower-report --report "$report"
    fi
  done
}

run_linux_host_smoke() {
  go run ./cli/cmd/tetra smoke \
    --target linux-x64 \
    --run=true \
    --report "$report_dir/artifacts/linux-host-smoke.json"
}

run_distributed_actor_smoke() {
  bash scripts/release/v0_4_0/distributed-actors-linux-x64-smoke.sh \
    --report-dir "$report_dir/artifacts"
}

run_native_ui_smoke() {
  bash scripts/release/v0_4_0/native-ui-linux-x64-smoke.sh --report-dir "$report_dir/artifacts"
}

run_memory_production_smoke() {
  local memory_report_dir="$tmp_dir/memory-production"
  bash scripts/release/post_v0_4/memory-production-linux-x64-smoke.sh \
    --report-dir "$memory_report_dir"
  cp -- \
    "$memory_report_dir/memory-production-linux-x64.json" \
    "$report_dir/artifacts/memory-production-linux-x64.json"
}

run_parallel_production_smoke() {
  local parallel_report_dir="$tmp_dir/parallel-production"
  bash scripts/release/post_v0_4/parallel-production-linux-x64-smoke.sh \
    --report-dir "$parallel_report_dir"
  cp -- \
    "$parallel_report_dir/parallel-production-linux-x64.json" \
    "$report_dir/artifacts/parallel-production-linux-x64.json"
}

run_compiler_production_smoke() {
  local compiler_report_dir="$tmp_dir/compiler-production"
  bash scripts/release/post_v0_4/compiler-production-linux-x64-smoke.sh \
    --report-dir "$compiler_report_dir"
  cp -- \
    "$compiler_report_dir/compiler-production-linux-x64.json" \
    "$report_dir/artifacts/compiler-production-linux-x64.json"
}

check_readiness_final() {
  go run ./tools/cmd/validate-v0-4-readiness \
    --expected-version "$release_version" \
    --features "$report_dir/artifacts/features.json" \
    --targets "$report_dir/artifacts/targets.json" \
    --manifest docs/generated/manifest.json \
    --scope-decisions docs/release/v0_4/data/v0_4_0_scope_decisions.json
}

check_release_state() {
  go run ./tools/cmd/validate-v0-4-release-state \
    --expected-version "$release_version" \
    --format=json \
    --report-dir "$report_dir" > "$report_dir/artifacts/release-state.json"
  go run ./tools/cmd/validate-v0-4-release-state \
    --expected-version "$release_version" \
    --format=text \
    --report-dir "$report_dir" > "$report_dir/artifacts/release-state.txt"
}

check_security_review_signoff() {
  local signoff_path="${TETRA_SECURITY_REVIEW_SIGNOFF:-}"
  if [[ -z "$signoff_path" ]]; then
    cat > "$report_dir/artifacts/security-review.md" << EOF
# v0.4.0 Security Review Signoff

Decision: blocked
Reason: missing TETRA_SECURITY_REVIEW_SIGNOFF for the exact release candidate.

Create a signoff with:

\`\`\`sh
bash scripts/release/v0_4_0/security-review.sh --write-template <security-review.md>
\`\`\`
EOF
    echo "release_v0_4_0_gate: missing TETRA_SECURITY_REVIEW_SIGNOFF=<security-review.md>" >&2
    return 1
  fi
  if [[ ! -f "$signoff_path" ]]; then
    echo "release_v0_4_0_gate: missing security review signoff artifact: $signoff_path" >&2
    return 1
  fi
  cp -- "$signoff_path" "$report_dir/artifacts/security-review.md"
  bash scripts/release/v0_4_0/security-review.sh \
    --signoff "$report_dir/artifacts/security-review.md"
}

if [[ "$require_clean" -eq 1 ]]; then
  check_tag_ready_clean_worktree
fi

mkdir -p "$report_dir/artifacts" "$report_dir/logs"
features_json="$report_dir/artifacts/features.json"
targets_json="$report_dir/artifacts/targets.json"
readiness_runtime_report_args=()

go run ./cli/cmd/tetra features --format=json > "$features_json"
go run ./cli/cmd/tetra targets --format=json > "$targets_json"

if [[ -n "${TETRA_MACOS_RUNTIME_SMOKE_REPORT:-}" ]]; then
  readiness_runtime_report_args+=(
    --runtime-report
    "macos-x64=$TETRA_MACOS_RUNTIME_SMOKE_REPORT"
  )
fi
if [[ -n "${TETRA_WINDOWS_RUNTIME_SMOKE_REPORT:-}" ]]; then
  readiness_runtime_report_args+=(
    --runtime-report
    "windows-x64=$TETRA_WINDOWS_RUNTIME_SMOKE_REPORT"
  )
fi

readiness_command="go run ./tools/cmd/validate-v0-4-readiness"
readiness_command+=" --expected-version $release_version"
readiness_command+=" --features $features_json"
readiness_command+=" --targets $targets_json"
readiness_command+=" --manifest docs/generated/manifest.json"
readiness_command+=" --scope-decisions docs/release/v0_4/data/v0_4_0_scope_decisions.json"
if [[ -n "${TETRA_MACOS_RUNTIME_SMOKE_REPORT:-}" ]]; then
  readiness_command+=" --runtime-report macos-x64=$TETRA_MACOS_RUNTIME_SMOKE_REPORT"
fi
if [[ -n "${TETRA_WINDOWS_RUNTIME_SMOKE_REPORT:-}" ]]; then
  readiness_command+=" --runtime-report windows-x64=$TETRA_WINDOWS_RUNTIME_SMOKE_REPORT"
fi
readiness_log_rel="logs/01-readiness-preflight.log"
readiness_log_path="$report_dir/$readiness_log_rel"
readiness_start_s="$(date +%s)"

if go run ./tools/cmd/validate-v0-4-readiness \
  --expected-version "$release_version" \
  --features "$features_json" \
  --targets "$targets_json" \
  --manifest docs/generated/manifest.json \
  --scope-decisions docs/release/v0_4/data/v0_4_0_scope_decisions.json \
  "${readiness_runtime_report_args[@]}" > "$readiness_log_path" 2>&1; then
  readiness_rc=0
else
  readiness_rc=$?
fi
readiness_end_s="$(date +%s)"
readiness_duration="$((readiness_end_s - readiness_start_s))"

if [[ "$readiness_rc" -ne 0 ]]; then
  write_blocked_summary \
    "readiness preflight" \
    "$readiness_command" \
    "v0.4.0 readiness preflight failed" \
    "$readiness_duration" \
    "$readiness_rc" \
    "$readiness_log_rel"
  validate_blocked_summary
  write_blocked_release_state
  write_blocked_readiness_blockers "$readiness_log_rel"
  write_blocked_residual_risks "$readiness_log_rel"
  write_blocked_artifact_hashes
  cat "$readiness_log_path" >&2 || true
  echo "release_v0_4_0_gate: v0.4.0 readiness preflight failed" >&2
  echo "release_v0_4_0_gate: $release_artifact remains blocked" >&2
  echo "release_v0_4_0_gate: command: $release_gate_command" >&2
  exit 1
fi

record_known_step \
  "readiness preflight" \
  "pass" \
  "$readiness_duration" \
  0 \
  "$readiness_log_rel" \
  "$readiness_command"

run_step "version parity" check_versions
run_step "readiness validator tests" \
  go test \
    ./tools/cmd/validate-v0-4-readiness \
    ./tools/cmd/validate-v0-4-completion-audit \
    -count=1
run_step "docs verification" go run ./tools/cmd/verify-docs --manifest docs/generated/manifest.json
run_step "techempower report schemas" check_techempower_reports
run_step "compiler cli tools baseline" check_go_test_packages
run_step "memory production linux x64 smoke" run_memory_production_smoke
run_step "validate memory production" \
  go run ./tools/cmd/validate-memory-production \
    --report "$report_dir/artifacts/memory-production-linux-x64.json"
run_step "parallel production linux x64 smoke" run_parallel_production_smoke
run_step "validate parallel production" \
  go run ./tools/cmd/validate-parallel-production \
    --report "$report_dir/artifacts/parallel-production-linux-x64.json"
run_step "compiler production linux x64 smoke" run_compiler_production_smoke
run_step "validate compiler production" \
  go run ./tools/cmd/validate-compiler-production \
    --report "$report_dir/artifacts/compiler-production-linux-x64.json"
run_step "linux host smoke" run_linux_host_smoke
run_step "distributed actors linux x64 smoke" run_distributed_actor_smoke
run_step "validate distributed actor runtime" \
  go run ./tools/cmd/validate-distributed-actor-runtime \
    --report "$report_dir/artifacts/distributed-actors-linux-x64.json"
run_step "native ui linux x64 smoke" run_native_ui_smoke
run_step "validate native ui runtime" \
  go run ./tools/cmd/validate-native-ui-runtime \
    --report "$report_dir/artifacts/native-ui-linux-x64.json"
run_step "readiness final" check_readiness_final
run_step "completion audit validation" \
  go run ./tools/cmd/validate-v0-4-completion-audit \
    --audit docs/release/v0_4/v0_4_0_completion_audit.md \
    --expected-status achieved
run_step "release state" check_release_state
run_step "security review signoff" check_security_review_signoff
run_step "security review detached hash" write_security_review_hash
run_step "diff check" git diff --check

if [[ "$failed_count" -eq 0 ]]; then
  write_final_summary "pass"
  write_artifact_hashes
  validate_final_summary
  echo "release_v0_4_0_gate: $release_artifact passed for $release_version"
  exit 0
fi

write_final_summary "blocked"
write_artifact_hashes || true
validate_final_summary || true
echo "release_v0_4_0_gate: $release_artifact blocked with $failed_count failing step(s)" >&2
exit 1
