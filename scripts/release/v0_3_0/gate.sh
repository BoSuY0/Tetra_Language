#!/usr/bin/env bash
set -euo pipefail

script_dir="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
repo_root="$(cd "$script_dir/../../.." && pwd)"
cd "$repo_root"

report_dir=""
require_clean=0
release_version="v0.3.0"
release_artifact="tetra.release.v0_3_0.gate-report.v1"
release_gate_command="bash scripts/release/v0_3_0/gate.sh"

usage() {
  cat << 'USAGE'
Usage: bash scripts/release/v0_3_0/gate.sh [--report-dir DIR] [--require-clean]

Notes:
- This gate is for the future v0.3.0 release line.
- It requires ./tetra version == v0.3.0 and ./t version parity.
- Artifact mapping: tetra.release.v0_3_0.gate-report.v1
- It runs the v0.3.0 stabilization, short fuzz, docs, security signoff, and
  whitespace envelope.
- Use --require-clean for tag-ready promotion so dirty tracked or untracked
  files block the gate before report artifacts are created.
- macOS/Windows runtime execution evidence is host-gated. Provide
  TETRA_MACOS_RUNTIME_SMOKE_REPORT and TETRA_WINDOWS_RUNTIME_SMOKE_REPORT,
  each produced by `tetra smoke --target <target> --run=true --report <path>`
  on its matching native host or downloaded from the matching CI smoke artifact.
USAGE
}

while [[ $# -gt 0 ]]; do
  case "$1" in
    --report-dir)
      if [[ $# -lt 2 || -z "${2:-}" ]]; then
        echo "release_v0_3_0_gate: --report-dir requires a directory" >&2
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
      echo "release_v0_3_0_gate: unknown option $1" >&2
      usage >&2
      exit 2
      ;;
  esac
done

if [[ -z "$report_dir" ]]; then
  report_dir="reports/release-v0.3.0-gate-$(date -u +%Y%m%d-%H%M%S)"
fi

source "$script_dir/gate/helpers.sh"

check_report_dir_fresh

if [[ "$require_clean" -eq 1 ]]; then
  check_tag_ready_clean_worktree
fi

logs_dir="$report_dir/logs"
summary_md="$report_dir/summary.md"
summary_json="$report_dir/summary.json"
artifacts_dir="$report_dir/artifacts"
residual_risks_json="$artifacts_dir/residual-risks.json"
tmp_dir="$(mktemp -d)"
trap cleanup_gate_tmp EXIT
staged_security_review_signoff=""
ci_missing_security_signoff=0

mkdir -p "$logs_dir" "$artifacts_dir"
: > "$tmp_dir/steps.md"
: > "$tmp_dir/steps.jsonl"

started_at="$(date -u +%Y-%m-%dT%H:%M:%SZ)"
step_count=0
failed_count=0

echo "release_v0_3_0_gate: bootstrapping local binaries before version preflight" >&2
bash scripts/dev/bootstrap.sh >&2

version="$(./tetra version 2> /dev/null || true)"
if [[ "$version" != "$release_version" ]]; then
  echo "release_v0_3_0_gate: blocked: expected ./tetra version to be" \
    "$release_version, got '${version:-<missing>}'" >&2
  echo "release_v0_3_0_gate: keep the repository on the current release line" \
    "until v0.3.0 evidence is complete." >&2
  write_summary "blocked"
  validate_summary
  exit 1
fi

echo "release_v0_3_0_gate: artifact mapping $release_artifact" >&2
run_step "version preflight ($release_version required)" check_release_version
run_step "short alias version parity" check_short_alias_version
run_step "go test packages" check_go_test_packages
run_step "stabilization wrapper" \
  env TETRA_TEST_ALL_RELEASE_VERSION="$release_version" \
  bash scripts/ci/test-all.sh \
  --stabilization \
  --keep-going \
  --report-dir "$artifacts_dir/test-all"
run_step "short fuzz smoke" \
  bash scripts/dev/fuzz-nightly.sh \
  --short \
  --out-dir "$artifacts_dir/fuzz-short"
run_step "fuzz artifact validation" check_short_fuzz_summary
run_step "unstable seed triage" check_unstable_seed_triage
run_step "docs verification" go run ./tools/cmd/verify-docs --manifest docs/generated/manifest.json
run_step "manifest validation" \
  go run ./tools/cmd/validate-manifest \
  --manifest docs/generated/manifest.json
run_step "security review signoff" check_security_review_signoff
run_step "residual risk validation" check_residual_risks
run_step "macOS and Windows runtime execution evidence" check_runtime_execution_evidence
run_step "working tree whitespace audit" git diff --check
if [[ "$failed_count" -eq 0 && "$ci_missing_security_signoff" -eq 0 ]]; then
  write_summary "pass"
else
  write_summary "blocked"
fi
validate_summary
if [[ "$failed_count" -eq 0 && "$ci_missing_security_signoff" -eq 1 ]]; then
  if write_security_review_detached_hash; then
    :
  else
    rc="$?"
    record_failed_step \
      "CI missing-signoff detached security review hash" \
      "write_security_review_detached_hash" \
      "$rc" \
      "CI missing-security-signoff detached security review hash generation failed"
    write_summary "blocked"
    validate_summary
    check_release_state || true
    echo "release_v0_3_0_gate: blocked: CI missing-security-signoff detached" \
      "security review hash generation failed" >&2
    echo "summary: $summary_md" >&2
    echo "json: $summary_json" >&2
    exit 1
  fi
  run_step "artifact hash manifest" check_artifact_hash_manifest
  if [[ "$failed_count" -gt 0 ]]; then
    write_summary "blocked"
    validate_summary
    echo "release_v0_3_0_gate: blocked: $failed_count step(s) failed" >&2
    echo "summary: $summary_md" >&2
    echo "json: $summary_json" >&2
    exit 1
  fi
  write_summary "blocked"
  validate_summary
  if check_release_state; then
    :
  else
    rc="$?"
    record_failed_step \
      "CI missing-signoff release-state artifact refresh" \
      "check_release_state" \
      "$rc" \
      "CI missing-security-signoff release-state artifact generation failed"
    write_summary "blocked"
    validate_summary
    echo "release_v0_3_0_gate: blocked: release-state artifact generation failed" >&2
    echo "summary: $summary_md" >&2
    echo "json: $summary_json" >&2
    exit 1
  fi
  if check_artifact_hash_manifest; then
    :
  else
    rc="$?"
    record_failed_step \
      "CI missing-signoff artifact hash refresh" \
      "check_artifact_hash_manifest" \
      "$rc" \
      "CI missing-security-signoff artifact hash refresh failed"
    write_summary "blocked"
    validate_summary
    check_release_state || true
    echo "release_v0_3_0_gate: blocked: CI missing-security-signoff" \
      "artifact hash refresh failed" >&2
    echo "summary: $summary_md" >&2
    echo "json: $summary_json" >&2
    exit 1
  fi
  echo "release_v0_3_0_gate: CI missing security signoff recorded;" \
    "not a full release evidence pass"
  echo "summary: $summary_md"
  echo "json: $summary_json"
  exit 0
fi
run_step "release state audit" check_release_state
run_step "artifact hash manifest" check_artifact_hash_manifest

if [[ "$failed_count" -gt 0 ]]; then
  write_summary "blocked"
  validate_summary
  check_release_state || true
  echo "release_v0_3_0_gate: blocked: $failed_count step(s) failed" >&2
  echo "summary: $summary_md" >&2
  echo "json: $summary_json" >&2
  exit 1
fi

write_summary "pass"
validate_summary
if check_release_state; then
  :
else
  rc="$?"
  record_failed_step \
    "final release-state artifact refresh" \
    "check_release_state" \
    "$rc" \
    "final release-state artifact generation failed"
  write_summary "blocked"
  validate_summary
  echo "release_v0_3_0_gate: blocked: final release-state artifact generation failed" >&2
  echo "summary: $summary_md" >&2
  echo "json: $summary_json" >&2
  exit 1
fi
if check_artifact_hash_manifest; then
  :
else
  rc="$?"
  record_failed_step \
    "final artifact hash manifest refresh" \
    "check_artifact_hash_manifest" \
    "$rc" \
    "final release artifact hash validation failed"
  write_summary "blocked"
  validate_summary
  check_release_state || true
  echo "release_v0_3_0_gate: blocked: final release artifact hash validation failed" >&2
  echo "summary: $summary_md" >&2
  echo "json: $summary_json" >&2
  exit 1
fi
if write_final_security_review_signoff; then
  :
else
  rc="$?"
  record_failed_step \
    "final security signoff validation" \
    "write_final_security_review_signoff" \
    "$rc" \
    "final security signoff validation failed"
  write_summary "blocked"
  validate_summary
  check_release_state || true
  echo "release_v0_3_0_gate: blocked: final security signoff validation failed" >&2
  echo "summary: $summary_md" >&2
  echo "json: $summary_json" >&2
  exit 1
fi
if write_security_review_detached_hash; then
  :
else
  rc="$?"
  record_failed_step \
    "detached security review hash generation" \
    "write_security_review_detached_hash" \
    "$rc" \
    "detached security review hash generation failed"
  write_summary "blocked"
  validate_summary
  check_release_state || true
  echo "release_v0_3_0_gate: blocked: detached security review hash generation failed" >&2
  echo "summary: $summary_md" >&2
  echo "json: $summary_json" >&2
  exit 1
fi
if check_artifact_hash_manifest; then
  :
else
  rc="$?"
  record_failed_step \
    "final artifact hash manifest validation" \
    "check_artifact_hash_manifest" \
    "$rc" \
    "final release artifact hash validation failed"
  write_summary "blocked"
  validate_summary
  check_release_state || true
  echo "release_v0_3_0_gate: blocked: final release artifact hash validation failed" >&2
  echo "summary: $summary_md" >&2
  echo "json: $summary_json" >&2
  exit 1
fi
echo "release_v0_3_0_gate: passed"
echo "summary: $summary_md"
echo "json: $summary_json"
