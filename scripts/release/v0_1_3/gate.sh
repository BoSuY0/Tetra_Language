#!/usr/bin/env bash
set -euo pipefail

script_dir="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
repo_root="$(cd "$script_dir/../../.." && pwd)"
cd "$repo_root"

report_dir=""
release_version="${TETRA_RELEASE_GATE_VERSION:-v0.1.3}"
release_slug="${release_version//./_}"
release_artifact="${TETRA_RELEASE_GATE_ARTIFACT:-tetra.release.v0_1_3.gate-report.v1}"
release_gate_command="${TETRA_RELEASE_GATE_COMMAND:-bash scripts/release/v0_1_3/gate.sh}"
actor_diagnostic_contains="${TETRA_RELEASE_GATE_ACTOR_DIAGNOSTIC_CONTAINS:-planned feature 'actor'}"

usage() {
  cat << 'USAGE'
Usage: bash scripts/release/v0_1_3/gate.sh [--report-dir DIR]
Artifact mapping: tetra.release.v0_1_3.gate-report.v1
USAGE
}

check_report_dir_fresh() {
  if [[ (-e "$report_dir" || -L "$report_dir") && ! -d "$report_dir" ]]; then
    echo "release_v0_1_3_gate: refusing to use non-directory report path: $report_dir" >&2
    echo "release_v0_1_3_gate: choose a fresh --report-dir directory" >&2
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
    echo "release_v0_1_3_gate: refusing to reuse non-empty report directory: $report_dir" >&2
    echo "release_v0_1_3_gate: choose a fresh --report-dir so stale reports cannot be reused" >&2
    exit 2
  fi
}

while [[ $# -gt 0 ]]; do
  case "$1" in
    --report-dir)
      if [[ $# -lt 2 || -z "${2:-}" ]]; then
        echo "release_v0_1_3_gate: --report-dir requires a directory" >&2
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
      echo "release_v0_1_3_gate: unknown option $1" >&2
      usage >&2
      exit 2
      ;;
  esac
done

if [[ -z "$report_dir" ]]; then
  state_home="${XDG_STATE_HOME:-${HOME:?HOME must be set}/.local/state}"
  report_dir="$state_home/tetra-language/release-${release_slug}-gate-$(date -u +%Y%m%d-%H%M%S)"
fi
if [[ "$report_dir" == -* ]]; then
  report_dir="./$report_dir"
fi

check_report_dir_fresh

logs_dir="$report_dir/logs"
summary_md="$report_dir/summary.md"
summary_json="$report_dir/summary.json"
artifacts_dir="$report_dir/artifacts"

mkdir -p "$logs_dir" "$artifacts_dir"

tmp_dir="$(mktemp -d)"
generated_state_before="$tmp_dir/generated-artifacts.before"
trap 'rm -rf "$tmp_dir"' EXIT

source "$(dirname "${BASH_SOURCE[0]}")/helpers.sh"

step_count=0
failed_count=0
started_at="$(date -u +%Y-%m-%dT%H:%M:%SZ)"
: > "$tmp_dir/steps.md"
: > "$tmp_dir/steps.jsonl"

check_release_version() {
  local version
  version="$(./tetra version 2> /dev/null || true)"
  if [[ "$version" != "$release_version" ]]; then
    echo "expected $release_version version, got '${version:-<missing>}'" >&2
    return 1
  fi
}

check_short_alias_version() {
  local version
  local short_version
  version="$(./tetra version 2> /dev/null || true)"
  short_version="$(./t version 2> /dev/null || true)"
  if [[ "$short_version" != "$version" ]]; then
    echo "expected ./t version to match ./tetra version ($version)," \
      "got '${short_version:-<missing>}'" \
      >&2
    return 1
  fi
}

check_docs_manifest() {
  go run ./tools/cmd/repo validate-manifest --manifest docs/generated/manifest.json
  go run ./tools/cmd/repo gen-manifest -o "$artifacts_dir/manifest.json"
  go run ./tools/cmd/repo validate-manifest --manifest "$artifacts_dir/manifest.json"
  diff -u docs/generated/manifest.json "$artifacts_dir/manifest.json"
}

check_api_diff() {
  bash scripts/release/api-diff.sh \
    --report-dir "$artifacts_dir/api-diff" \
    --baseline docs/baselines/api-diff-baseline.v1alpha1.json \
    --enforce no-change
}

check_performance_regression_artifact() {
  local src="docs/generated/v1_0/performance-regression.json"
  local dst="$artifacts_dir/performance-regression.json"
  if [[ ! -f "$src" ]]; then
    echo "missing performance artifact $src" >&2
    return 1
  fi
  cp "$src" "$dst"
  go run ./tools/cmd/repo validate-performance-report --report "$dst"
}

check_repro_build() {
  bash scripts/release/reproducible-build.sh --report "$artifacts_dir/reproducible-build.json"
}

check_binary_size_thresholds() {
  bash scripts/release/binary-size.sh --report "$artifacts_dir/binary-size-thresholds.json"
}

check_security_review_signoff() {
  local signoff_path="${TETRA_SECURITY_REVIEW_SIGNOFF:-$artifacts_dir/security-review.md}"
  bash scripts/release/security-review.sh --signoff "$signoff_path"
  cp "$signoff_path" "$artifacts_dir/security-review.md"
}

capture_generated_artifact_state() {
  local out="$1"
  {
    echo "## git status"
    git status --porcelain --untracked-files=no -- docs/generated docs/baselines
    echo "## git diff"
    git diff --binary -- docs/generated docs/baselines
  } > "$out"
}

check_generated_artifact_churn() {
  local after="$tmp_dir/generated-artifacts.after"
  capture_generated_artifact_state "$after"
  diff -u "$generated_state_before" "$after"
}

check_release_state() {
  go run ./tools/cmd/repo validate-release-state \
    --expected-version "$release_version" \
    --format=json \
    --report-dir "$report_dir" \
    > "$artifacts_dir/release-state.json"
  go run ./tools/cmd/repo validate-release-state \
    --expected-version "$release_version" \
    --format=text \
    --report-dir "$report_dir" \
    > "$artifacts_dir/release-state.txt"
}

write_known_issues_artifact() {
  local gate_result="pass"
  local version
  local branch
  if [[ "$failed_count" -gt 0 ]]; then
    gate_result="blocked"
  fi
  version="$(./tetra version 2> /dev/null || echo '<unknown>')"
  branch="$(git branch --show-current 2> /dev/null || echo '<unknown>')"
  cat > "$artifacts_dir/known_issues.md" << KNOWN_ISSUES
# Tetra $release_version Known Issues

Generated by \`$release_gate_command\`.

## Release

- Version: \`$version\`
- Candidate or patch branch: \`$branch\`
- Artifact archive: \`$report_dir\`
- Last release gate command: \`$release_gate_command --report-dir $report_dir\`
- Last release gate result: \`$gate_result\`

## Issues

| ID | Title | Component | User impact | Workaround | Release blocker? | Owner | Evidence |
| --- | --- | --- | --- | --- | --- | --- | --- |

No known issues were emitted automatically by the release gate. Add reviewed rows
before release if blockers or accepted non-blockers are discovered.
KNOWN_ISSUES
}

check_artifact_hash_manifest() {
  go run ./tools/cmd/repo validate-artifact-hashes \
    --write \
    --root "$artifacts_dir" \
    --out "$artifacts_dir/artifact-hashes.json"
  go run ./tools/cmd/repo validate-artifact-hashes --manifest "$artifacts_dir/artifact-hashes.json"
}

check_tetra_doc_output() {
  # Keep the canonical command text for script parity tests: ./tetra doc examples
  mapfile -t tracked_examples < <(git ls-files 'examples/*.tetra')
  if [[ "${#tracked_examples[@]}" -eq 0 ]]; then
    echo "no tracked examples found under examples/" >&2
    return 1
  fi
  ./tetra doc "${tracked_examples[@]}" > "$artifacts_dir/tetra-docs.md"
  go run ./tools/cmd/repo validate-api-docs --docs "$artifacts_dir/tetra-docs.md"
}

check_json_diagnostic_case() {
  local name="$1"
  local contains="$2"
  local source="$tmp_dir/$name.tetra"
  local stdout="$tmp_dir/$name.out"
  local diagnostic="$artifacts_dir/$name.json"
  shift 2
  cat > "$source"
  if ./tetra check --diagnostics=json "$source" > "$stdout" 2> "$diagnostic"; then
    echo "expected tetra check --diagnostics=json to fail for $name" >&2
    return 1
  fi
  test ! -s "$stdout"
  go run ./tools/cmd/repo validate-diagnostic \
    --diagnostic "$diagnostic" \
    --severity error \
    --contains "$contains" \
    --require-position
}

check_json_diagnostic() {
  check_json_diagnostic_case "invalid-diagnostic" "unknown function" << 'TETRA'
func main() -> Int:
    return missing_call()
TETRA
  check_json_diagnostic_case "missing-effect-diagnostic" "uses effect 'io'" << 'TETRA'
func main() -> Int:
    print("missing uses\n")
    return 0
TETRA
  check_json_diagnostic_case "tabs-diagnostic" "tabs are not supported" << 'TETRA'
func main() -> Int:
	return 0
TETRA
  check_json_diagnostic_case "planned-actor-diagnostic" "$actor_diagnostic_contains" << 'TETRA'
actor Worker:
    return 0
TETRA
}

check_wasi_runner_smoke() {
  bash scripts/release/wasi-smoke.sh --report "$artifacts_dir/wasi-smoke.json"
}

check_web_ui_smoke() {
  bash scripts/release/web-smoke.sh --report "$artifacts_dir/web-ui-smoke.json"
  go run ./tools/cmd/repo validate-web-ui-smoke --report "$artifacts_dir/web-ui-smoke.json"
}

echo "== $release_version preflight =="
echo "report_dir: $report_dir"

run_step "bootstrap tetra binaries" bash scripts/dev/bootstrap.sh
run_step "version preflight ($release_version required)" check_release_version
if [[ "$failed_count" -gt 0 ]]; then
  write_summary "blocked"
  echo
  echo "$release_version release gate blocked at version preflight:" \
    "expected $release_version before mandatory release checks" \
    >&2
  echo "summary: $summary_md" >&2
  echo "json: $summary_json" >&2
  exit 1
fi
run_step "short alias version parity" check_short_alias_version
capture_generated_artifact_state "$generated_state_before"
run_step "go test packages" env TETRA_MEMORY_SOAK_TIER=full \
  go test ./compiler/... ./cli/... ./tools/... -count=1
run_step "full stabilization wrapper" env TETRA_MEMORY_SOAK_TIER=full \
  bash scripts/ci/test-all.sh --full \
  --keep-going \
  --report-dir "$artifacts_dir/test-all"
run_step "flow-only source scan" \
  go run ./tools/cmd/repo validate-flow-only \
  examples lib runtime/selfhost
run_step "targets report validation" sh -c '
  ./tetra targets --format=json > "$1"
  go run ./tools/cmd/repo validate-targets --report "$1"
' sh "$artifacts_dir/targets.json"
run_step "doctor report validation" sh -c '
  ./tetra doctor --format=json > "$1"
  go run ./tools/cmd/repo validate-doctor --report "$1"
' sh "$artifacts_dir/doctor.json"
run_step "tetra check flow hello" ./tetra check examples/cli/flow/flow_hello.tetra
run_step "formatter check" ./tetra fmt --check examples lib runtime/selfhost
run_step "tetra test examples json" sh -c '
  ./tetra test --report=json examples > "$1"
  go run ./tools/cmd/repo validate-test-report --report "$1"
' sh "$artifacts_dir/tetra-test-report.json"
run_step "docs manifest regenerate+validate" check_docs_manifest
run_step "docs verification and doctests" \
  go run ./tools/cmd/repo verify-docs \
  --manifest docs/generated/manifest.json
run_step "tetra doc output validation" check_tetra_doc_output
run_step "json diagnostic shape" check_json_diagnostic
run_step "smoke list validation" sh -c '
  ./tetra smoke --list --format=json > "$1"
  go run ./tools/cmd/repo validate-smoke-list --report "$1" --examples-root examples
' sh "$artifacts_dir/smoke-list.json"
run_step "native host smoke linux-x64" sh -c '
  ./tetra smoke --target linux-x64 --run=true --report "$1"
  go run ./tools/cmd/repo smoke-report-to-checklist --validate-only --report "$1"
' sh "$artifacts_dir/host-smoke.json"

run_step "build-only smoke linux-x64" sh -c '
  ./tetra smoke --target linux-x64 --run=false --report "$1"
  go run ./tools/cmd/repo smoke-report-to-checklist --validate-only --report "$1"
' sh "$artifacts_dir/linux-smoke.json"
run_step "build-only smoke macos-x64" sh -c '
  ./tetra smoke --target macos-x64 --run=false --report "$1"
  go run ./tools/cmd/repo smoke-report-to-checklist --validate-only --report "$1"
' sh "$artifacts_dir/macos-smoke.json"
run_step "build-only smoke windows-x64" sh -c '
  ./tetra smoke --target windows-x64 --run=false --report "$1"
  go run ./tools/cmd/repo smoke-report-to-checklist --validate-only --report "$1"
' sh "$artifacts_dir/windows-smoke.json"
run_step "build-only smoke wasm32-wasi" sh -c '
  ./tetra smoke --target wasm32-wasi --run=false --report "$1"
  go run ./tools/cmd/repo smoke-report-to-checklist --validate-only --report "$1"
' sh "$artifacts_dir/wasm32-wasi-smoke.json"
run_step "build-only smoke wasm32-web" sh -c '
  ./tetra smoke --target wasm32-web --run=false --report "$1"
  go run ./tools/cmd/repo smoke-report-to-checklist --validate-only --report "$1"
' sh "$artifacts_dir/wasm32-web-smoke.json"

run_step "WASI runner smoke" check_wasi_runner_smoke
run_step "Web UI browser smoke" check_web_ui_smoke
run_step "security review signoff" check_security_review_signoff
run_step "API diff gate" check_api_diff
run_step "performance regression evidence" check_performance_regression_artifact
run_step "binary size thresholds" check_binary_size_thresholds
run_step "reproducible build proof" check_repro_build
run_step "eco verify command surface" sh -c '
  test -x ./tetra
  ./tetra eco verify --help > /dev/null
'
run_step "known issues artifact" write_known_issues_artifact
run_step "artifact hash manifest" check_artifact_hash_manifest
run_step "generated artifact churn check" check_generated_artifact_churn

if [[ "$failed_count" -eq 0 ]]; then
  write_summary "pass"
else
  write_summary "blocked"
fi
run_step "release state audit" check_release_state
run_step "artifact hash manifest refresh" check_artifact_hash_manifest

if [[ "$failed_count" -gt 0 ]]; then
  write_summary "blocked"
  echo
  echo "$release_version release gate blocked: $failed_count step(s) failed" >&2
  echo "summary: $summary_md" >&2
  echo "json: $summary_json" >&2
  exit 1
fi

write_summary "pass"
echo
echo "$release_version release gate passed"
echo "summary: $summary_md"
echo "json: $summary_json"
