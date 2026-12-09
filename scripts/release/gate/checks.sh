#!/usr/bin/env bash
set -euo pipefail

# Usage: source scripts/release/gate/checks.sh

check_release_version() {
  local version
  version="$(./tetra version 2> /dev/null || true)"
  if [[ "$version" != "$release_version" ]]; then
    echo "expected ./tetra version to be $release_version, got '${version:-<missing>}'" >&2
    return 1
  fi
}

check_short_alias_version() {
  local version
  local short_version
  version="$(./tetra version 2> /dev/null || true)"
  short_version="$(./t version 2> /dev/null || true)"
  if [[ "$short_version" != "$version" ]]; then
    printf "expected ./t version to match ./tetra version (%s), got '%s'\n" \
      "$version" \
      "${short_version:-<missing>}" >&2
    return 1
  fi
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

check_docs_manifest() {
  go run ./tools/cmd/repo validate-manifest --manifest docs/generated/manifest.json
  go run ./tools/cmd/repo gen-manifest -o "$artifacts_dir/manifest.json"
  go run ./tools/cmd/repo validate-manifest --manifest "$artifacts_dir/manifest.json"
  diff -u docs/generated/manifest.json "$artifacts_dir/manifest.json"
}

check_tetra_doc_output() {
  mapfile -t tracked_examples < <(git ls-files 'examples/*.tetra')
  if [[ "${#tracked_examples[@]}" -eq 0 ]]; then
    echo "release/v1_0/gate: no tracked examples found under examples/" >&2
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

check_web_runtime_smoke() {
  bash scripts/release/web-smoke.sh --report "$artifacts_dir/web-ui-smoke.json"
  go run ./tools/cmd/repo validate-web-ui-smoke --report "$artifacts_dir/web-ui-smoke.json"
}

check_backend_summary() {
  local summary="$artifacts_dir/backend-summary.md"
  local commit
  local version
  commit="$(git rev-parse HEAD)"
  version="$(./tetra version)"
  cat > "$summary" << SUMMARY
# Tetra $release_version Backend Summary

- commit: \`$commit\`
- version: \`$version\`
- report_dir: \`$report_dir\`
- native target reports:
  - \`artifacts/host-smoke.json\`
  - \`artifacts/linux-smoke.json\`
  - \`artifacts/macos-smoke.json\`
  - \`artifacts/windows-smoke.json\`
- WASM artifact/import reports:
  - \`artifacts/wasm32-wasi-artifact-smoke.json\`
  - \`artifacts/wasm32-web-artifact-smoke.json\`
- WASI runtime report: \`artifacts/wasi-smoke.json\`
- Web UI runtime report: \`artifacts/web-ui-smoke.json\`
- UI/native boundary:
  Linux-x64 desktop GUI production evidence is covered by the post-v0.4
  WASM/UI/GUI gate; v1 target-matrix evidence does not claim cross-platform
  native widget runtime.
- residual backend risks:
  None recorded by the gate; update \`artifacts/known_issues.md\` before
  release if review finds an accepted backend risk.
SUMMARY
  test -s "$summary"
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
  local current_head
  if [[ ! -f "$src" ]]; then
    echo "release/v1_0/gate: missing performance artifact $src" >&2
    return 1
  fi
  cp -- "$src" "$dst"
  current_head="$(git rev-parse --short HEAD)"
  go run ./tools/cmd/repo validate-performance-report \
    --report "$dst" \
    --stamp-git-head "$current_head"
}

check_binary_size_thresholds() {
  bash scripts/release/binary-size.sh \
    --report "$artifacts_dir/binary-size-thresholds.json"
}

check_repro_build() {
  bash scripts/release/reproducible-build.sh \
    --report "$artifacts_dir/reproducible-build.json"
}

check_security_review_signoff() {
  local signoff_path="${TETRA_SECURITY_REVIEW_SIGNOFF:-}"
  if [[ -z "$signoff_path" ]]; then
    cat > "$artifacts_dir/security-review.md" << EOF
# $release_version Security Review Signoff

Decision: blocked
Reason: missing TETRA_SECURITY_REVIEW_SIGNOFF for the exact $release_version candidate.
Report directory: $report_dir
Generated at: $(date -u +%Y-%m-%dT%H:%M:%SZ)

Create a signoff with:

\`\`\`sh
bash scripts/release/security-review.sh --write-template <security-review.md>
\`\`\`

This artifact is a blocked placeholder so the release archive can preserve the
missing-signoff evidence. It is not release approval.
EOF
    printf '%s\n' \
      "release/v1_0/gate: missing TETRA_SECURITY_REVIEW_SIGNOFF=<security-review.md>" >&2
    return 1
  fi
  signoff_path="$(normalize_relative_dash_leading_path "$signoff_path")"
  bash scripts/release/security-review.sh --signoff "$signoff_path"
  cp -- "$signoff_path" "$artifacts_dir/security-review.md"
}

write_security_review_detached_hash() {
  local review_path="$artifacts_dir/security-review.md"
  local detached_hash_path="$artifacts_dir/security-review.md.sha256"
  local review_hash
  if [[ ! -f "$review_path" ]]; then
    echo "release/v1_0/gate: cannot hash missing security review: $review_path" >&2
    return 1
  fi
  if command -v sha256sum > /dev/null 2>&1; then
    review_hash="$(sha256sum "$review_path" | awk '{print $1}')"
  else
    review_hash="$(shasum -a 256 "$review_path" | awk '{print $1}')"
  fi
  printf '%s  artifacts/security-review.md\n' "$review_hash" > "$detached_hash_path"
}

check_handoff_signoff_lint() {
  local review_path="$artifacts_dir/security-review.md"
  local lint_output
  local lint_status
  local lint_pattern='TODO|TBD|<[-A-Za-z0-9_ ./:]+>'
  local handoff_path="docs/release/v1_0/v1_0_final_handoff.md"
  if [[ ! -f "$review_path" ]]; then
    echo "release/v1_0/gate: missing security review for handoff/signoff lint: $review_path" >&2
    return 1
  fi
  if command -v rg > /dev/null 2>&1; then
    if lint_output="$(rg -n "$lint_pattern" "$handoff_path" "$review_path" 2>&1)"; then
      lint_status=0
    else
      lint_status="$?"
    fi
  else
    if lint_output="$(grep -En "$lint_pattern" "$handoff_path" "$review_path" 2>&1)"; then
      lint_status=0
    else
      lint_status="$?"
    fi
  fi
  if [[ "$lint_status" -eq 0 ]]; then
    printf '%s\n' "$lint_output" >&2
    echo "release/v1_0/gate: handoff/signoff lint found unresolved placeholders" >&2
    return 1
  fi
  if [[ "$lint_status" -eq 1 ]]; then
    return 0
  fi
  printf '%s\n' "$lint_output" >&2
  return "$lint_status"
}

check_release_state() {
  if [[ "$failed_count" -gt 0 ]]; then
    write_summary "blocked"
  else
    write_summary "pass"
  fi
  go run ./tools/cmd/repo validate-release-state \
    --expected-version "$release_version" \
    --format=json \
    --report-dir "$report_dir" > "$artifacts_dir/release-state.json"
  go run ./tools/cmd/repo validate-release-state \
    --expected-version "$release_version" \
    --format=text \
    --report-dir "$report_dir" > "$artifacts_dir/release-state.txt"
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
  {
    cat << KNOWN_ISSUES
# Tetra $release_version Known Issues

Generated by \`$release_gate_command\`.

## Release

- Version: \`$version\`
- Candidate or patch branch: \`$branch\`
- Artifact archive: \`$report_dir\`
- Last release gate command: \`$release_gate_command --report-dir $report_dir\`
- Last release gate result: \`$gate_result\`

## Issues

KNOWN_ISSUES
    printf '%s' '| ID | Title | Component | User impact | Workaround | '
    printf '%s\n' 'Release blocker? | Owner | Evidence |'
    printf '%s' '| --- | --- | --- | --- | --- | '
    printf '%s\n' '--- | --- | --- |'
    cat << KNOWN_ISSUES
No known issues were emitted automatically by the release gate. Add reviewed rows
before release if blockers or accepted non-blockers are discovered.
KNOWN_ISSUES
  } > "$artifacts_dir/known_issues.md"
}

check_artifact_hash_manifest() {
  go run ./tools/cmd/repo validate-artifact-hashes \
    --write \
    --root "$artifacts_dir" \
    --out "$artifacts_dir/artifact-hashes.json"
  go run ./tools/cmd/repo validate-artifact-hashes \
    --manifest "$artifacts_dir/artifact-hashes.json"
}

check_targets_report() {
  local report="$artifacts_dir/targets.json"
  ./tetra targets --format=json > "$report"
  go run ./tools/cmd/repo validate-targets --report "$report"
}

check_doctor_report() {
  local report="$artifacts_dir/doctor.json"
  ./tetra doctor --format=json > "$report"
  go run ./tools/cmd/repo validate-doctor --report "$report"
}

check_tetra_test_report() {
  local report="$artifacts_dir/tetra-test-report.json"
  ./tetra test --report=json examples > "$report"
  go run ./tools/cmd/repo validate-test-report --report "$report"
}

check_smoke_list_report() {
  local report="$artifacts_dir/smoke-list.json"
  ./tetra smoke --list --format=json > "$report"
  go run ./tools/cmd/repo validate-smoke-list \
    --report "$report" \
    --examples-root examples
}

check_smoke_checklist_report() {
  local report="$1"
  go run ./tools/cmd/repo smoke-report-to-checklist \
    --validate-only \
    --report "$report"
}

check_native_host_smoke() {
  local report="$artifacts_dir/host-smoke.json"
  ./tetra smoke --target linux-x64 --run=true --report "$report"
  check_smoke_checklist_report "$report"
}

check_build_only_smoke() {
  local target="$1"
  local report="$2"
  ./tetra smoke --target "$target" --run=false --report "$report"
  check_smoke_checklist_report "$report"
}

check_wasm_artifact_smoke() {
  local target="$1"
  local report="$2"
  ./tetra smoke --target "$target" --run=false --report "$report"
  check_smoke_checklist_report "$report"
  if [[ "$target" == "wasm32-wasi" ]]; then
    go run ./tools/cmd/repo validate-wasi-smoke-report \
      --mode artifact \
      --report "$report"
  fi
  go run ./tools/cmd/repo validate-wasm-imports \
    --target "$target" \
    --report "$report"
}
