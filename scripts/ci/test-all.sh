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
  cat << 'USAGE'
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
tmp_dir="$(mktemp -d)"
started_at="$(date -u +%Y-%m-%dT%H:%M:%SZ)"
step_count=0
failed_count=0

mkdir -p -- "$logs_dir"
: > "$tmp_dir/steps.md"
: > "$tmp_dir/steps.jsonl"

cleanup() {
  rm -rf "$tmp_dir"
}
trap cleanup EXIT

if [[ "$json_only" != true ]]; then
  printf 'Tetra %s test wrapper\n' "$release_version"
  printf 'mode: %s\n' "$mode"
  printf 'report_dir: %s\n\n' "$report_dir"
fi

run_step "go test all packages" env \
  -u TETRA_TEST_ALL_RELEASE_VERSION \
  -u TETRA_TEST_ALL_RELEASE_ARTIFACT \
  -u TETRA_SECURITY_REVIEW_SIGNOFF \
  go test ./compiler/... ./cli/... ./tools/... -count=1
run_step "unsafe promotion blocker suite" check_unsafe_promotion_blockers
run_step "bounds proof blocker suite" check_bounds_proof_blockers
run_step "memory fuzz oracle artifact gate" check_memory_fuzz_oracle_gate
run_step "RAM contract fuzz oracle artifact gate" check_ram_contract_fuzz_oracle_gate
run_step "host leak blocker suite" check_host_leak_blockers
run_step "Memory100 prod-stable gate" check_memory100_prod_stable_gate

if [[ "$mode" == "full" || "$mode" == "stabilization" ]]; then
  run_step "repo test script" env \
    -u TETRA_TEST_ALL_RELEASE_VERSION \
    -u TETRA_TEST_ALL_RELEASE_ARTIFACT \
    -u TETRA_SECURITY_REVIEW_SIGNOFF \
    bash scripts/ci/test.sh
fi

run_step "bootstrap" bash scripts/dev/bootstrap.sh
run_step "version preflight" check_release_version
run_step "short alias version" check_short_alias_version
run_step "formatter check examples lib runtime" \
  ./tetra fmt --check examples lib __rt compiler/selfhostrt
run_step "flow-only source scan" \
  go run ./tools/cmd/validate-flow-only examples lib __rt compiler/selfhostrt
run_step "targets json report" check_targets_report
run_step "doctor json report" check_doctor_report
run_step "tetra check flow hello" ./tetra check examples/flow/flow_hello.tetra
run_step "json diagnostic shape" check_json_diagnostic
run_step "smoke list json report" check_smoke_list
run_step "tetra test examples" ./tetra test examples

if [[ "$mode" == "full" || "$mode" == "stabilization" ]]; then
  run_step "tetra test json report" check_test_json
fi

run_step "host smoke linux-x64" check_host_smoke

if [[ "$mode" == "full" || "$mode" == "stabilization" ]]; then
  run_step "docs manifest diff" check_docs_manifest
  run_step "docs verification" \
    go run ./tools/cmd/verify-docs --manifest docs/generated/manifest.json
  run_step "safety readiness evidence" check_safety_readiness
  run_step "ownership production audit" \
    go run ./tools/cmd/validate-ownership-audit \
    --audit docs/release/production/ownership_production_audit.md \
    --expected-status achieved
  run_step "performance report schema" check_performance_report
  run_step "techempower report schemas" check_techempower_reports
  run_step "lsp stdio smoke" check_lsp_smoke
  run_step "lsp json-rpc stdio" check_lsp_stdio
  run_step "tetra doc examples" check_tetra_doc
  run_step "generated api docs" check_generated_api_docs
  run_step "eco graph bundle vault" check_eco_suite
  run_step "cross-target build smoke" check_cross_target_smoke
  run_step "wasm32-wasi smoke schema" \
    check_wasm_smoke_schema "wasm32-wasi"
  run_step "wasm32-web smoke schema" \
    check_wasm_smoke_schema "wasm32-web"
fi

if [[ "$mode" == "stabilization" ]]; then
  compiler_pipeline_pattern='Pipeline|Build|Target|Backend|Cache|Object'
  compiler_pipeline_pattern+='|Link|Stats|Runtime|ABI'
  run_step "compiler pipeline focused gate" \
    go test ./compiler/... -run "$compiler_pipeline_pattern" -count=1

  frontend_callable_pattern='Diagnostic|Parser|Frontend|Flow|Lexer'
  frontend_callable_pattern+='|FunctionTyped|Callable|Closure|Type'
  frontend_callable_pattern+='|Inference|Enum|Optional|Protocol|Extension|Module'
  run_step "frontend callable focused gate" \
    go test ./compiler/... -run "$frontend_callable_pattern" -count=1

  safety_runtime_pattern='Ownership|Borrow|Lifetime|Island|Actor|Task|Unsafe'
  safety_runtime_pattern+='|Capability|Effect|Privacy|Consent|Budget|MMIO|Mem'
  safety_runtime_pattern+='|Async|Await|TypedError|Stress|SelfHost|Builtin'
  run_step "safety runtime focused gate" \
    go test ./compiler/... -run "$safety_runtime_pattern" -count=1

  lowering_ir_pattern='Lower|IR|Verify|Unsupported|Loop|Task|Actor|UI'
  lowering_ir_pattern+='|Unsafe|Runtime|Island|Budget'
  run_step "lowering ir focused gate" \
    go test ./compiler/internal/lower ./compiler -run "$lowering_ir_pattern" -count=1

  run_step "wasm ui focused gate" \
    go test ./compiler/... -run 'UI|View|State|Style|Accessibility|NativeShell|WASM|Web' -count=1

  eco_dx_pattern='Eco|Project|Workspace|Permission|Capsule|Trust|Lock'
  eco_dx_pattern+='|Vault|Publish|Unpack|Materialize|Download|TetraHub'
  run_step "eco dx focused gate" \
    go test ./cli/... ./tools/... -run "$eco_dx_pattern" -count=1

  run_step "lsp docs validators focused gate" \
    go test \
    ./tools/cmd/validate-lsp-stdio/... \
    ./tools/cmd/validate-lsp-smoke/... \
    ./tools/cmd/validate-diagnostic/... \
    ./tools/cmd/validate-api-docs/... \
    ./tools/cmd/validate-wasi-smoke-report/... \
    ./tools/cmd/verify-docs/... \
    -count=1
  run_step "wasi runner smoke" \
    bash scripts/release/v1_0/wasi-smoke.sh \
    --report "$report_dir/wasi-smoke.json"
  run_step "web runtime browser smoke" \
    bash scripts/release/v1_0/web-smoke.sh \
    --report "$report_dir/web-ui-smoke.json"
  run_step "api diff no-change" \
    bash scripts/release/v1_0/api-diff.sh \
    --report-dir "$report_dir/api-diff" \
    --baseline docs/baselines/api-diff-baseline.v1alpha1.json \
    --enforce no-change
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
