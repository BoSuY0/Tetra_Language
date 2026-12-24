#!/usr/bin/env bash
set -euo pipefail

# Usage: sourced by scripts/ci/test-all.sh; do not execute directly.

check_working_tree_whitespace() {
  if git rev-parse --is-inside-work-tree >/dev/null 2>&1; then
    git diff --check
  else
    echo "not a git work tree; skipping whitespace audit"
  fi
}
check_release_version() {
  local version
  version="$(./tetra version)"
  if [[ "$version" != "$release_version" ]]; then
    echo "expected $release_version, got $version" >&2
    return 1
  fi
  echo "$version"
}

check_short_alias_version() {
  local version
  local short_version
  version="$(./tetra version)"
  short_version="$(./t version)"
  if [[ "$short_version" != "$version" ]]; then
    echo "expected ./t version to match ./tetra version ($version), got $short_version" >&2
    return 1
  fi
  echo "$short_version"
}

check_bootstrap() {
  if [[ -f "$tmp_dir/shared-cli-ready" && -x ./tetra && -x ./t ]]; then
    echo "Using the self-hosted CLI built by the repository test script."
    return 0
  fi
  bash scripts/dev/bootstrap.sh
}

run_source_tests() {
  # The first command fails for a test file that the core does not know.
  bash scripts/dev/verify list --check || return 1
  TETRA_VERIFY_FREE_DISK_GIB="${TETRA_VERIFY_FREE_DISK_GIB:-3}" \
    bash scripts/dev/verify run group:source --fresh --budget=600s
}

check_documentation() {
  # The rules of tools/native_docs also compile the examples of the library and the docs.
  TETRA_VERIFY_FREE_DISK_GIB="${TETRA_VERIFY_FREE_DISK_GIB:-3}" \
    bash scripts/dev/verify run documentation --fresh --budget=600s
}

check_test_json() {
  local report="$report_dir/tetra-test-report.json"
  ./tetra test --require-tests --report=json --target=linux-x64 examples lib packages \
    >"$report" || return 1
  go run ./tools/cmd/repo validate-test-report --report "$report"
}

check_tetra_doc() {
  ./tetra doc examples >"$report_dir/tetra-docs.md"
  go run ./tools/cmd/repo validate-api-docs --docs "$report_dir/tetra-docs.md"
}

check_json_diagnostic_case() {
  local name="$1"
  local contains="$2"
  local code="$3"
  local source="$tmp_dir/$name.tetra"
  local stdout="$tmp_dir/$name.out"
  local diagnostic="$report_dir/$name.json"
  cat >"$source"
  if ./tetra check --diagnostics=json "$source" >"$stdout" 2>"$diagnostic"; then
    echo "expected tetra check --diagnostics=json to fail for $name" >&2
    return 1
  fi
  test ! -s "$stdout" || return 1
  run_ci_tool ./tools/cmd/repo validate-diagnostic \
    --diagnostic "$diagnostic" \
    --code "$code" \
    --severity error \
    --contains "$contains" \
    --require-position
}

check_json_diagnostic() {
  check_json_diagnostic_case "invalid-diagnostic" "unknown function" TETRA2001 \
    <<'TETRA' || return 1
func main() -> Int:
    return missing_call()
TETRA
  check_json_diagnostic_case "missing-effect-diagnostic" "uses effect 'io'" TETRA2103 \
    <<'TETRA' || return 1
func main() -> Int:
    print("missing uses\n")
    return 0
TETRA
  check_json_diagnostic_case "tabs-diagnostic" "tabs are not supported" TETRA0001 \
    <<'TETRA' || return 1
func main() -> Int:
	return 0
TETRA
  check_json_diagnostic_case "planned-actor-diagnostic" "actor declarations" TETRA0001 \
    <<'TETRA' || return 1
actor Worker:
    return 0
TETRA

  local wasm_out="$tmp_dir/hello.wasm"
  ./tetra build --target wasm32-wasi -o "$wasm_out" examples/cli/smoke/basic/hello.tetra \
    >"$tmp_dir/wasm-target-build.out" 2>"$report_dir/wasm-target-build.err"
  test -s "$wasm_out"
  test "$(od -An -tx1 -N4 "$wasm_out" | tr -d ' \n')" = "0061736d"
}

check_targets_report() {
  ./tetra targets --format=json >"$report_dir/targets.json"
  go run ./tools/cmd/repo validate-targets --report "$report_dir/targets.json"
}

check_doctor_report() {
  ./tetra doctor --format=json >"$report_dir/doctor.json"
  go run ./tools/cmd/repo validate-doctor --report "$report_dir/doctor.json"
}

check_docs_manifest() {
  run_ci_tool ./tools/cmd/repo validate-manifest --manifest docs/generated/manifest.json || return 1
  go run ./tools/cmd/repo gen-manifest -o "$tmp_dir/manifest.json" || return 1
  run_ci_tool ./tools/cmd/repo validate-manifest --manifest "$tmp_dir/manifest.json" || return 1
  diff -u docs/generated/manifest.json "$tmp_dir/manifest.json"
}

check_safety_readiness() {
  if [[ "${canonical_go_suite_passed:-false}" != true ]]; then
    echo "safety readiness requires a passed canonical Go suite in this run" >&2
    return 1
  fi
  ./tetra features --format=json >"$report_dir/safety-features.json"
  go run ./tools/cmd/repo validate-safety-readiness \
    --features "$report_dir/safety-features.json" \
    --current-surface docs/spec/core/current_supported_surface.md \
    --ownership-spec docs/spec/runtime/ownership_v1.md \
    --effects-spec docs/spec/runtime/effects_capabilities_privacy_v1.md \
    --out "$report_dir/safety-readiness.json" || return 1
  echo "Safety Go tests passed in the canonical Go stage."
}
