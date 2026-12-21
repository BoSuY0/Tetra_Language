#!/usr/bin/env bash
set -euo pipefail

script_dir="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
repo_root="$(cd "$script_dir/../.." && pwd)"
cd "$repo_root"

mode="full"
report_dir=""
keep_going=false
json_only=false
report_format="json"

usage() {
  cat <<'USAGE'
Usage: bash scripts/ci/test-all.sh [--quick|--full|--stabilization]
       [--keep-going] [--json-only] [--report-dir DIR]
       [--report-format json|toon|both]

Modes:
  --quick          Run the fast stabilization gate for local iteration.
  --full           Run the full selected-release stabilization gate with logs and summaries.
  --stabilization  Run --full plus v0.3/v1.0-pre focused stabilization gates.

Output:
  --keep-going  Run remaining steps after a failure and exit 1 at the end.
  --json-only   Suppress progress logs and print summary JSON to stdout.
  --report-format FORMAT
                Write structured summary artifacts as json, toon, or both.
                summary.json remains the canonical machine report.

Artifacts:
  The script writes per-step logs plus summary.md and summary.json to DIR.
  With --report-format toon|both it also writes summary.toon to DIR.
  summary.json records each step name, status, duration_seconds, exit_code, and log.
  It also includes top-level step_count and failed_count fields.
  release_artifact defaults to tetra.release.<version-slug>.test-all-summary.v1.
  If DIR is omitted, reports/test-all-<UTC timestamp> is used.

Exit codes:
  0  All selected checks passed.
  1  One or more checks failed.
  2  Usage/configuration error.
USAGE
}

while [[ $# -gt 0 ]]; do
  case "$1" in
    --quick)
      mode="quick"
      shift
      ;;
    --full)
      mode="full"
      shift
      ;;
    --stabilization)
      mode="stabilization"
      shift
      ;;
    --report-dir)
      if [[ $# -lt 2 ]]; then
        echo "--report-dir requires a directory" >&2
        exit 2
      fi
      report_dir="$2"
      shift 2
      ;;
    --keep-going)
      keep_going=true
      shift
      ;;
    --json-only)
      json_only=true
      shift
      ;;
    --report-format)
      if [[ $# -lt 2 ]]; then
        echo "--report-format requires json, toon, or both" >&2
        exit 2
      fi
      report_format="$2"
      shift 2
      ;;
    --report-format=*)
      report_format="${1#--report-format=}"
      shift
      ;;
    -h | --help)
      usage
      exit 0
      ;;
    *)
      echo "unknown option: $1" >&2
      usage >&2
      exit 2
      ;;
  esac
done

case "$report_format" in
  json | toon | both)
    ;;
  *)
    echo "--report-format must be json, toon, or both" >&2
    exit 2
    ;;
esac

release_version="${TETRA_TEST_ALL_RELEASE_VERSION:-}"
if [[ -z "$release_version" ]]; then
  release_version="$(./tetra version)"
fi
release_slug="${release_version#v}"
release_slug="${release_slug//./_}"
release_artifact="$(
  printf '%s' \
    "${TETRA_TEST_ALL_RELEASE_ARTIFACT:-tetra.release.v${release_slug}.test-all-summary.v1}"
)"

timestamp="$(date -u +%Y%m%d-%H%M%S)"
if [[ -z "$report_dir" ]]; then
  report_dir="reports/test-all-$timestamp"
fi

# shellcheck source=scripts/ci/test-all/helpers.sh
source "$script_dir/test-all/helpers.sh"

check_report_dir_fresh

logs_dir="$report_dir/logs"
summary_md="$report_dir/summary.md"
summary_json="$report_dir/summary.json"
summary_toon="$report_dir/summary.toon"
mkdir -p -- "$repo_root/.cache/ci-bin"
tmp_dir="$(mktemp -d "$repo_root/.cache/test-all-XXXXXXXX")"
tool_dir=""
go_results_index="$tmp_dir/go-results.json"
started_at="$(date -u +%Y-%m-%dT%H:%M:%SZ)"
step_count=0
failed_count=0

mkdir -p -- "$logs_dir"
: >"$tmp_dir/steps.md"
: >"$tmp_dir/steps.jsonl"

cleanup() {
  if [[ -n "$tool_dir" ]]; then
    rm -rf -- "$tool_dir"
  fi
  rm -rf -- "$tmp_dir"
}
trap cleanup EXIT
tool_dir="$(mktemp -d "$repo_root/.cache/ci-bin/test-all-XXXXXXXX")"
export GOCACHE="${GOCACHE:-"$repo_root/.cache/ci-go-build"}"
export GOTMPDIR="${GOTMPDIR:-"$tmp_dir/go-tmp"}"
mkdir -p -- "$GOCACHE" "$GOTMPDIR"
start_shadow_capture

run_cross_target_smoke() {
  local continue_after_group="$keep_going"
  local prior_failures="$failed_count"
  local keep_going=true
  run_step "cross-target build smoke linux-x64" check_linux_x64_cross_target_smoke
  run_step "cross-target build smoke macos-x64" \
    run_tetra_smoke_target "macos-x64" "false" "$report_dir/macos-smoke.json"
  run_step "cross-target build smoke windows-x64" \
    run_tetra_smoke_target "windows-x64" "false" "$report_dir/windows-smoke.json"
  run_step "cross-target build smoke wasm32-wasi" \
    run_tetra_smoke_target "wasm32-wasi" "false" "$report_dir/wasm32-wasi-artifact-smoke.json"
  run_step "cross-target build smoke wasm32-web" \
    run_tetra_smoke_target "wasm32-web" "false" "$report_dir/wasm32-web-artifact-smoke.json"
  if [[ "$continue_after_group" != true && "$failed_count" -gt "$prior_failures" ]]; then
    exit_failed_step
  fi
}

if [[ "$json_only" != true ]]; then
  printf 'Tetra %s test wrapper\n' "$release_version"
  printf 'mode: %s\n' "$mode"
  printf 'report_dir: %s\n\n' "$report_dir"
fi

if [[ "$mode" == "quick" ]]; then
  if [[ "${TETRA_GO_SHARDS:-0}" != "1" ]]; then
    run_step "go test all packages" env -u TETRA_TEST_ALL_RELEASE_VERSION -u \
      TETRA_TEST_ALL_RELEASE_ARTIFACT -u TETRA_SECURITY_REVIEW_SIGNOFF \
      GOTOOLCHAIN=go1.26.5 GOEXPERIMENT=nodwarf5 CGO_ENABLED=0 GOAMD64=v1 \
      go test -json ./... ./compiler/... ./cli/... ./tools/... -p=4 -count=1 -timeout=45m
  else
    run_step "go test all packages" env -u TETRA_TEST_ALL_RELEASE_VERSION -u \
      TETRA_TEST_ALL_RELEASE_ARTIFACT -u TETRA_SECURITY_REVIEW_SIGNOFF \
      GOTOOLCHAIN=go1.26.5 GOEXPERIMENT=nodwarf5 CGO_ENABLED=0 GOAMD64=v1 \
      go run ./tools/cmd/go-shard --out "$report_dir/go-shard" \
      ./... ./compiler/... ./cli/... ./tools/...
  fi
else
  run_step "repo test script" env -u TETRA_TEST_ALL_RELEASE_VERSION -u \
    TETRA_TEST_ALL_RELEASE_ARTIFACT -u TETRA_SECURITY_REVIEW_SIGNOFF bash scripts/ci/test.sh
fi
go_stage_passed=false
if [[ "$failed_count" -eq 0 ]]; then
  go_stage_passed=true
fi
readonly go_stage_passed go_stage_log
# This is the first stage. A later safety report can reuse its complete Go
# coverage only if this invocation passed the canonical suite.
canonical_go_suite_passed=false
if [[ "$mode" != "quick" && "$failed_count" -eq 0 ]]; then
  canonical_go_suite_passed=true
fi
readonly canonical_go_suite_passed
run_step "unsafe promotion blocker suite" check_unsafe_promotion_blockers
run_step "bounds proof blocker suite" check_bounds_proof_blockers
run_step "memory fuzz oracle artifact gate" check_memory_fuzz_oracle_gate
run_step "RAM contract fuzz oracle artifact gate" check_ram_contract_fuzz_oracle_gate
run_step "host leak blocker suite" check_host_leak_blockers

run_step "bootstrap" check_bootstrap
run_step "version preflight" check_release_version
run_step "short alias version" check_short_alias_version
run_step "formatter check examples lib runtime" ./tetra fmt --check examples lib runtime/selfhost
run_step "flow-only source scan" go run ./tools/cmd/repo validate-flow-only examples lib \
  runtime/selfhost
run_step "targets json report" check_targets_report
run_step "doctor json report" check_doctor_report
run_step "tetra check flow hello" ./tetra check examples/cli/flow/flow_hello.tetra
run_step "json diagnostic shape" check_json_diagnostic
run_step "smoke list json report" check_smoke_list
run_step "tetra test sources" run_source_tests

if [[ "$mode" == "full" || "$mode" == "stabilization" ]]; then
  run_step "tetra test json report" check_test_json
fi

run_step "host smoke linux-x64" check_host_smoke

if [[ "$mode" == "full" || "$mode" == "stabilization" ]]; then
  run_step "docs manifest diff" check_docs_manifest
  run_step "docs verification" \
    go run ./tools/cmd/repo verify-docs --manifest docs/generated/manifest.json
  run_step "safety readiness evidence" check_safety_readiness
  if [[ -n "$shadow_capture_audit" ]]; then
    run_step "ownership production audit" run_captured_audit
  else
    run_step "ownership production audit" go run ./tools/cmd/repo validate-ownership-audit --audit \
      docs/release/production/ownership_production_audit.md --expected-status achieved
  fi
  run_step "performance report schema" check_performance_report
  run_step "techempower report schemas" check_techempower_reports
  run_step "lsp stdio smoke" check_lsp_smoke
  run_step "lsp json-rpc stdio" check_lsp_stdio
  run_step "tetra doc examples" check_tetra_doc
  run_step "generated api docs" check_generated_api_docs
  run_step "eco dependency bundle vault" check_eco_suite
  run_cross_target_smoke
  run_step "wasm32-wasi smoke schema" \
    check_wasm_smoke_schema "wasm32-wasi"
  run_step "wasm32-web smoke schema" \
    check_wasm_smoke_schema "wasm32-web"
fi

if [[ "$mode" == "stabilization" ]]; then
  run_step "Memory functional and Surface 2 truth gate" check_memory_surface2_stability_gate

  compiler_pipeline_pattern='Pipeline|Build|Target|Backend|Cache|Object'
  compiler_pipeline_pattern+='|Link|Stats|Runtime|ABI'
  run_step "compiler pipeline focused gate" \
    require_go_results require-scope "$compiler_pipeline_pattern" ./compiler/...

  frontend_callable_pattern='Diagnostic|Parser|Frontend|Flow|Lexer'
  frontend_callable_pattern+='|FunctionTyped|Callable|Closure|Type'
  frontend_callable_pattern+='|Inference|Enum|Optional|Protocol|Extension|Module'
  run_step "frontend callable focused gate" \
    require_go_results require-scope "$frontend_callable_pattern" ./compiler/...

  safety_runtime_pattern='Ownership|Borrow|Lifetime|Island|Actor|Task|Unsafe'
  safety_runtime_pattern+='|Capability|Effect|Privacy|Consent|Budget|MMIO|Mem'
  safety_runtime_pattern+='|Async|Await|TypedError|Stress|SelfHost|Builtin'
  run_step "safety runtime focused gate" \
    require_go_results require-scope "$safety_runtime_pattern" ./compiler/...

  lowering_ir_pattern='Lower|IR|Verify|Unsupported|Loop|Task|Actor|UI'
  lowering_ir_pattern+='|Unsafe|Runtime|Island|Budget'
  run_step "lowering ir focused gate" \
    require_go_results require-scope "$lowering_ir_pattern" ./compiler/ir/lower ./compiler/driver

  run_step "wasm ui focused gate" \
    require_go_results require-scope \
    'UI|View|State|Style|Accessibility|NativeShell|WASM|Web' ./compiler/...

  eco_dx_pattern='Eco|Project|Workspace|Permission|Capsule|Trust|Lock'
  eco_dx_pattern+='|Vault|Publish|Unpack|Materialize|Download|TetraHub'
  run_step "eco dx focused gate" \
    require_go_results require-scope "$eco_dx_pattern" ./cli/... ./tools/...

  run_step "lsp docs validators focused gate" \
    require_go_results require-scope '.*' \
    ./tools/internal/repocmd/validate-lsp-stdio/... \
    ./tools/internal/repocmd/validate-lsp-smoke/... \
    ./tools/internal/repocmd/validate-diagnostic/... \
    ./tools/internal/repocmd/validate-api-docs/... \
    ./tools/internal/repocmd/validate-wasi-smoke-report/... \
    ./tools/internal/repocmd/verify-docs/...
  run_step "wasi runner smoke" \
    bash scripts/release/wasi-smoke.sh \
    --report "$report_dir/wasi-smoke.json"
  run_step "web runtime browser smoke" \
    bash scripts/release/web-smoke.sh \
    --report "$report_dir/web-ui-smoke.json"
  # Stabilization produces the review artifact but cannot approve a compatibility
  # baseline update. The future v1 release gate keeps --enforce no-change.
  run_step "api diff review artifact" \
    bash scripts/release/api-diff.sh \
    --report-dir "$report_dir/api-diff" \
    --baseline docs/baselines/api-diff-baseline.v1alpha1.json \
    --enforce none
  run_step "working tree whitespace audit" check_working_tree_whitespace
fi

if [[ "$mode" == "full" || "$mode" == "stabilization" ]]; then
  run_step "tooling summary aggregation" write_tooling_summary
fi

if [[ "$failed_count" -gt 0 ]]; then
  write_summary "fail"
  validate_summary_best_effort
  if [[ "$json_only" == true ]]; then
    cat -- "$summary_json"
  else
    printf '\n%s %s check(s) failed.\n' "$failed_count" "$mode" >&2
    printf 'Summary: %s\n' "$summary_md" >&2
    printf 'JSON: %s\n' "$summary_json" >&2
  fi
  exit 1
fi

write_summary "pass"
validate_summary
if [[ "$json_only" == true ]]; then
  cat -- "$summary_json"
else
  printf '\nAll %s checks passed.\n' "$mode"
  printf 'Summary: %s\n' "$summary_md"
  printf 'JSON: %s\n' "$summary_json"
fi
