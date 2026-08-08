#!/usr/bin/env bash
set -euo pipefail

script_dir="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
repo_root="$(cd "$script_dir/../../.." && pwd)"
report_dir="reports/surface-prod/final"
original_args=("$@")

usage() {
  cat <<'USAGE'
Usage: bash scripts/release/surface/prod-gate.sh [--report-dir DIR]

Runs the final scoped Surface production gate for
PROD_STABLE_SCOPED_LINUX_WEB_APP_UI.

The gate aggregates same-commit Surface release, Block/Morph, visual,
package, security, IPC/lifecycle, crash diagnostics, i18n, performance,
widget migration, production example-suite, API stability, Electron comparison,
and production claim governance evidence. It rejects missing release workflow wiring,
continue-on-error production jobs, skipped production targets counted as pass,
and missing artifact hash manifests.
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
    -h|--help)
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
source "$script_dir/report-dir-guard.sh"
if [[ -z "${GOCACHE:-}" ]]; then
  export GOCACHE="$repo_root/.cache/go-build-surface-prod-gate"
fi
if [[ -z "${GOTMPDIR:-}" ]]; then
  export GOTMPDIR="$repo_root/.cache/go-tmp-surface-prod-gate"
fi
mkdir -p "$GOCACHE" "$GOTMPDIR"

report_dir_arg="${report_dir%/}"
report_dir="$(
  surface_release_require_fresh_report_dir \
    "$report_dir_arg" \
    "$repo_root" \
    "surface_prod_gate:"
)"

format_command() {
  local formatted=""
  local quoted=""
  local arg
  for arg in "$@"; do
    printf -v quoted "%q" "$arg"
    if [[ -z "$formatted" ]]; then
      formatted="$quoted"
    else
      formatted+=" $quoted"
    fi
  done
  printf "%s" "$formatted"
}

json_string() {
  local value="$1"
  value="${value//\\/\\\\}"
  value="${value//\"/\\\"}"
  value="${value//$'\n'/\\n}"
  value="${value//$'\r'/\\r}"
  value="${value//$'\t'/\\t}"
  printf '"%s"' "$value"
}

source "$script_dir/prod-gate/claim-report.sh"
source "$script_dir/prod-gate/gate-report.sh"

require_file() {
  local path="$1"
  if [[ ! -s "$path" ]]; then
    echo "surface_prod_gate: required artifact missing or empty: $path" >&2
    exit 1
  fi
}

require_release_workflow_wiring() {
  local workflow=".github/workflows/release-packages.yml"
  local prod_gate_message
  local artifact_message
  prod_gate_message="surface_prod_gate: release-packages workflow must run "
  prod_gate_message+="scripts/release/surface/prod-gate.sh"
  artifact_message="surface_prod_gate: release-packages workflow must upload "
  artifact_message+="surface-production-final artifacts"

  require_file "$workflow"
  if ! grep -q 'scripts/release/surface/prod-gate.sh' "$workflow"; then
    printf '%s\n' "$prod_gate_message" >&2
    exit 1
  fi
  if ! grep -q 'surface-production-final' "$workflow"; then
    printf '%s\n' "$artifact_message" >&2
    exit 1
  fi
  if grep -n 'continue-on-error:[[:space:]]*true' "$workflow"; then
    echo "surface_prod_gate: production release workflow must not use continue-on-error: true" >&2
    exit 1
  fi
}

release_rel="$report_dir_arg/surface-release-v1"
visual_rel="$report_dir_arg/surface-visual-regression"
package_rel="$report_dir_arg/surface-package-distribution"
security_rel="$report_dir_arg/surface-security-sandbox"
ipc_rel="$report_dir_arg/surface-ipc-lifecycle"
crash_rel="$report_dir_arg/surface-crash-diagnostics"
i18n_rel="$report_dir_arg/surface-i18n-localization"
perf_rel="$report_dir_arg/surface-performance-memory"
migration_rel="$report_dir_arg/surface-widget-migration"
examples_rel="$report_dir_arg/surface-example-suite"
api_rel="$report_dir_arg/surface-api-stability-v1"
electron_rel="$report_dir_arg/surface-electron-comparison"

release_dir="$report_dir/surface-release-v1"
visual_dir="$report_dir/surface-visual-regression"
package_dir="$report_dir/surface-package-distribution"
security_dir="$report_dir/surface-security-sandbox"
ipc_dir="$report_dir/surface-ipc-lifecycle"
crash_dir="$report_dir/surface-crash-diagnostics"
i18n_dir="$report_dir/surface-i18n-localization"
perf_dir="$report_dir/surface-performance-memory"
migration_dir="$report_dir/surface-widget-migration"
examples_dir="$report_dir/surface-example-suite"
api_dir="$report_dir/surface-api-stability-v1"
electron_dir="$report_dir/surface-electron-comparison"
prod_claim_dir="$report_dir/surface-prod-claim"

require_release_workflow_wiring

go test -buildvcs=false \
  ./tools/cmd/validate-surface-release-state \
  -run 'Prod|Gate|ReleaseState' \
  -count=1
go test -buildvcs=false \
  ./tools/validators/surfaceprod \
  ./tools/cmd/validate-surface-prod-claim \
  -run 'Prod|Claim|Fake|Missing' \
  -count=1

bash scripts/release/surface/release-gate.sh --report-dir "$release_rel"
bash scripts/release/surface/visual-gate.sh --report-dir "$visual_rel"
bash scripts/release/surface/package-gate.sh --report-dir "$package_rel"
bash scripts/release/surface/security-gate.sh --report-dir "$security_rel"
bash scripts/release/surface/ipc-lifecycle-gate.sh --report-dir "$ipc_rel"
bash scripts/release/surface/crash-gate.sh --report-dir "$crash_rel"
bash scripts/release/surface/i18n-gate.sh --report-dir "$i18n_rel"
bash scripts/release/surface/perf-gate.sh --report-dir "$perf_rel"
bash scripts/release/surface/migration-gate.sh --report-dir "$migration_rel"
bash scripts/release/surface/example-suite-gate.sh --report-dir "$examples_rel"
bash scripts/release/surface/api-stability-gate.sh --report-dir "$api_rel"
bash scripts/release/surface/electron-comparison-gate.sh --report-dir "$electron_rel"

go run -buildvcs=false ./tools/cmd/validate-artifact-hashes \
  --write \
  --root "$api_dir" \
  --out "$api_dir/artifact-hashes.json"
go run -buildvcs=false ./tools/cmd/validate-artifact-hashes \
  --manifest "$api_dir/artifact-hashes.json"

mkdir -p "$prod_claim_dir"
git_head="$(git rev-parse HEAD 2>/dev/null || echo 0123456789abcdef0123456789abcdef01234567)"
write_prod_claim_report "$prod_claim_dir/surface-prod-claim.json" "$git_head"
go run -buildvcs=false ./tools/cmd/validate-surface-prod-claim \
  --report "$prod_claim_dir/surface-prod-claim.json"
cat > "$prod_claim_dir/surface-prod-claim-gate-summary.json" <<JSON
{
  "schema": "tetra.surface.prod-claim-gate.v1",
  "status": "pass",
  "claim_tier": "PROD_STABLE_SCOPED_LINUX_WEB_APP_UI",
  "scope": "surface-prod-scoped-linux-web",
  "producer": "scripts/release/surface/prod-gate.sh",
  "claim_report": "surface-prod-claim.json",
  "validator": "tools/cmd/validate-surface-prod-claim",
  "negative_fixtures": "tools/validators/surfaceprod/report_test.go",
  "release_clean_required": true,
  "git_head": $(json_string "$git_head")
}
JSON
go run -buildvcs=false ./tools/cmd/validate-artifact-hashes \
  --write \
  --root "$prod_claim_dir" \
  --out "$prod_claim_dir/artifact-hashes.json"
go run -buildvcs=false ./tools/cmd/validate-artifact-hashes \
  --manifest "$prod_claim_dir/artifact-hashes.json"

for manifest in \
  "$release_dir/artifact-hashes.json" \
  "$visual_dir/artifact-hashes.json" \
  "$package_dir/artifact-hashes.json" \
  "$security_dir/artifact-hashes.json" \
  "$ipc_dir/artifact-hashes.json" \
  "$crash_dir/artifact-hashes.json" \
  "$i18n_dir/artifact-hashes.json" \
  "$perf_dir/artifact-hashes.json" \
  "$migration_dir/artifact-hashes.json" \
  "$examples_dir/artifact-hashes.json" \
  "$api_dir/artifact-hashes.json" \
  "$electron_dir/artifact-hashes.json" \
  "$prod_claim_dir/artifact-hashes.json"; do
  go run -buildvcs=false ./tools/cmd/validate-artifact-hashes --manifest "$manifest"
done

generated_at_utc="$(date -u +%Y-%m-%dT%H:%M:%SZ)"
formatted_args="$(format_command "${original_args[@]}")"
command_line="bash scripts/release/surface/prod-gate.sh"
if [[ -n "$formatted_args" ]]; then
  command_line+=" $formatted_args"
fi

prod_report_path="$release_dir/surface-prod-gate-report.json"
write_prod_gate_report \
  "$prod_report_path" \
  "$git_head" \
  "$generated_at_utc" \
  "$command_line"

go run -buildvcs=false ./tools/cmd/validate-artifact-hashes \
  --write \
  --root "$release_dir" \
  --out "$release_dir/artifact-hashes.json"
go run -buildvcs=false ./tools/cmd/validate-artifact-hashes \
  --manifest "$release_dir/artifact-hashes.json"
go run -buildvcs=false ./tools/cmd/validate-surface-release-state \
  --report-dir "$release_dir" \
  --expected-status current \
  --scope PROD_STABLE_SCOPED_LINUX_WEB_APP_UI \
  --manifest docs/generated/manifest.json

write_prod_gate_summary \
  "$report_dir/surface-prod-gate-summary.json" \
  "$git_head" \
  "$generated_at_utc"
cp "$report_dir/surface-prod-gate-summary.json" "$report_dir/surface-prod-summary.json"

go run -buildvcs=false ./tools/cmd/validate-artifact-hashes \
  --write \
  --root "$report_dir" \
  --out "$report_dir/artifact-hashes.json"
go run -buildvcs=false ./tools/cmd/validate-artifact-hashes \
  --manifest "$report_dir/artifact-hashes.json"

echo "Surface production gate reports: $report_dir"
echo "Surface production gate summary: $report_dir/surface-prod-gate-summary.json"
echo "Surface production final summary: $report_dir/surface-prod-summary.json"
echo "Surface production gate report: $prod_report_path"
echo "Surface production artifact hashes: $report_dir/artifact-hashes.json"
