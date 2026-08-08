#!/usr/bin/env bash
set -euo pipefail

script_dir="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
repo_root="$(cd "$script_dir/../../.." && pwd)"
cd "$repo_root"

report_dir=""
release_version="v1.0.0"
release_artifact="tetra.release.v1_0.gate-report.v1"
release_gate_command="bash scripts/release/v1_0/gate.sh"
actor_diagnostic_contains="actor declarations currently support state fields and func methods only"

usage() {
  cat << 'USAGE'
Usage: bash scripts/release/v1_0/gate.sh [--report-dir DIR]

Notes:
- This gate is for the future v1.0.0 release line.
- It requires ./tetra version == v1.0.0 before mandatory release checks run.
- Artifact mapping: tetra.release.v1_0.gate-report.v1
- It runs dedicated v1 release evidence steps: WASI runner smoke, Web UI
  browser smoke, wasm/native target checks, docs/API diff, binary-size,
  reproducibility, security signoff, and release-state evidence.
USAGE
}

while [[ $# -gt 0 ]]; do
  case "$1" in
    --report-dir)
      if [[ $# -lt 2 || -z "${2:-}" ]]; then
        echo "release/v1_0/gate: --report-dir requires a directory" >&2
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
      echo "release/v1_0/gate: unknown option $1" >&2
      usage >&2
      exit 2
      ;;
  esac
done

if [[ -z "$report_dir" ]]; then
  report_dir="reports/release-v1.0.0-gate-$(date -u +%Y%m%d-%H%M%S)"
fi

source "$script_dir/gate/helpers.sh"

report_dir="$(normalize_relative_dash_leading_path "$report_dir")"
check_report_dir_fresh

logs_dir="$report_dir/logs"
summary_md="$report_dir/summary.md"
summary_json="$report_dir/summary.json"
artifacts_dir="$report_dir/artifacts"
tmp_dir="$(mktemp -d)"
generated_state_before="$tmp_dir/generated-artifacts.before"
trap cleanup_gate_tmp EXIT

mkdir -p -- "$logs_dir" "$artifacts_dir"
: > "$tmp_dir/steps.md"
: > "$tmp_dir/steps.jsonl"

started_at="$(date -u +%Y-%m-%dT%H:%M:%SZ)"
step_count=0
failed_count=0

echo "release/v1_0/gate: bootstrapping local binaries before v1 version preflight" >&2
run_step "bootstrap tetra binaries" bash scripts/dev/bootstrap.sh
if [[ "$failed_count" -gt 0 ]]; then
  write_summary "blocked"
  exit 1
fi

version="$(./tetra version 2> /dev/null || true)"
if [[ "$version" != "$release_version" ]]; then
  printf "release/v1_0/gate: blocked: expected ./tetra version to be %s, got '%s'\n" \
    "$release_version" \
    "${version:-<missing>}" >&2
  echo "release/v1_0/gate: keep the repository on the current release line" \
    "until v1 scope evidence is complete." >&2
  echo "release/v1_0/gate: do not promote version metadata until" \
    "docs/spec/flow/v1_scope.md and docs/checklists/v1_0_release_gate.md" \
    "are satisfied." >&2
  write_summary "blocked"
  exit 1
fi

echo "release/v1_0/gate: running dedicated v1.0.0 workflow" >&2
echo "release/v1_0/gate: artifact mapping $release_artifact" >&2
echo "== $release_version preflight =="
echo "report_dir: $report_dir"

run_step "version preflight ($release_version required)" check_release_version
run_step "short alias version parity" check_short_alias_version
capture_generated_artifact_state "$generated_state_before"
run_step "go test packages" env \
  -u TETRA_SECURITY_REVIEW_SIGNOFF \
  -u TETRA_TEST_ALL_RELEASE_VERSION \
  -u TETRA_TEST_ALL_RELEASE_ARTIFACT \
  go test ./compiler/... ./cli/... ./tools/... -count=1
run_step "full stabilization wrapper" env \
  -u TETRA_SECURITY_REVIEW_SIGNOFF \
  TETRA_TEST_ALL_RELEASE_VERSION="$release_version" \
  TETRA_TEST_ALL_RELEASE_ARTIFACT="tetra.release.v1_0_0.test-all-summary.v1" \
  bash scripts/ci/test-all.sh \
    --full \
    --keep-going \
    --report-dir "$artifacts_dir/test-all"
run_step "flow-only source scan" go run ./tools/cmd/validate-flow-only \
  examples \
  lib \
  __rt \
  compiler/selfhostrt
run_step "targets report validation" check_targets_report
run_step "doctor report validation" check_doctor_report
run_step "tetra check flow hello" ./tetra check examples/flow/flow_hello.tetra
run_step "formatter check" ./tetra fmt --check examples lib __rt compiler/selfhostrt
run_step "tetra test examples json" check_tetra_test_report
run_step "docs manifest regenerate+validate" check_docs_manifest
run_step "docs verification and doctests" go run ./tools/cmd/verify-docs \
  --manifest docs/generated/manifest.json
run_step "tetra doc output validation" check_tetra_doc_output
run_step "json diagnostic shape" check_json_diagnostic
run_step "smoke list validation" check_smoke_list_report
run_step "native host smoke linux-x64" check_native_host_smoke

run_step "build-only smoke linux-x64" check_build_only_smoke \
  linux-x64 \
  "$artifacts_dir/linux-smoke.json"
run_step "build-only smoke macos-x64" check_build_only_smoke \
  macos-x64 \
  "$artifacts_dir/macos-smoke.json"
run_step "build-only smoke windows-x64" check_build_only_smoke \
  windows-x64 \
  "$artifacts_dir/windows-smoke.json"
run_step "WASI artifact/import smoke" check_wasm_artifact_smoke \
  wasm32-wasi \
  "$artifacts_dir/wasm32-wasi-artifact-smoke.json"
run_step "Web artifact/import smoke" check_wasm_artifact_smoke \
  wasm32-web \
  "$artifacts_dir/wasm32-web-artifact-smoke.json"

run_step "WASI runner smoke" check_wasi_runner_smoke
run_step "Web runtime browser smoke" check_web_runtime_smoke
run_step "backend summary artifact" check_backend_summary
run_step "security review signoff" check_security_review_signoff
run_step "security review detached hash" write_security_review_detached_hash
run_step "handoff signoff lint" check_handoff_signoff_lint
run_step "API diff gate" check_api_diff
run_step "performance regression evidence" check_performance_regression_artifact
run_step "binary size thresholds" check_binary_size_thresholds
run_step "reproducible build proof" check_repro_build
run_step "known issues artifact" write_known_issues_artifact
run_step "generated artifact churn check" check_generated_artifact_churn
run_step "artifact hash manifest" check_artifact_hash_manifest
run_step "release state audit" check_release_state

if [[ "$failed_count" -gt 0 ]]; then
  write_summary "blocked"
  check_artifact_hash_manifest || true
  check_release_state || true
  check_artifact_hash_manifest || true
  echo >&2
  echo "release/v1_0/gate: blocked: $failed_count step(s) failed" >&2
  echo "summary: $summary_md" >&2
  echo "json: $summary_json" >&2
  exit 1
fi

write_summary "pass"
if ! check_artifact_hash_manifest; then
  rc="$?"
  failed_count=$((failed_count + 1))
  write_summary "blocked"
  echo "release/v1_0/gate: blocked: final pre-release-state artifact hash" \
    "refresh failed with exit $rc" >&2
  echo "summary: $summary_md" >&2
  echo "json: $summary_json" >&2
  exit 1
fi
if ! check_release_state; then
  rc="$?"
  failed_count=$((failed_count + 1))
  write_summary "blocked"
  check_artifact_hash_manifest || true
  check_release_state || true
  echo "release/v1_0/gate: blocked: final release-state refresh failed with exit $rc" >&2
  echo "summary: $summary_md" >&2
  echo "json: $summary_json" >&2
  exit 1
fi
if ! check_artifact_hash_manifest; then
  rc="$?"
  failed_count=$((failed_count + 1))
  write_summary "blocked"
  check_release_state || true
  echo "release/v1_0/gate: blocked: final artifact hash refresh failed with exit $rc" >&2
  echo "summary: $summary_md" >&2
  echo "json: $summary_json" >&2
  exit 1
fi
echo
echo "release/v1_0/gate: passed"
echo "summary: $summary_md"
echo "json: $summary_json"
