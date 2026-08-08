#!/usr/bin/env bash
set -euo pipefail

script_dir="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
repo_root="$(cd "$script_dir/../../.." && pwd)"
report_dir="reports/surface-prod/P33-example-suite-gate"
original_args=("$@")

usage() {
  cat <<'USAGE'
Usage: bash scripts/release/surface/example-suite-gate.sh [--report-dir DIR]

Builds deterministic Surface production example-suite evidence:
ten realistic app shapes, Block/Morph-only production examples, scoped
headless/linux-x64/wasm32-web target rows, ecosystem seed metadata, and
negative guards for screenshot-only, React/Electron/DOM, widget-backed, and
toy visual-only evidence.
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
  export GOCACHE="$repo_root/.cache/go-build-surface-example-suite-gate"
fi
if [[ -z "${GOTMPDIR:-}" ]]; then
  export GOTMPDIR="$repo_root/.cache/go-tmp-surface-example-suite-gate"
fi
mkdir -p "$GOCACHE" "$GOTMPDIR"

report_dir_arg="${report_dir%/}"
report_dir="$(
  surface_release_require_fresh_report_dir \
    "$report_dir_arg" \
    "$repo_root" \
    "surface_example_suite_gate:"
)"
target_dir="$report_dir/targets"
ecosystem_dir="$report_dir/ecosystem"
mkdir -p "$target_dir" "$ecosystem_dir"
report_path="$report_dir/surface-example-suite-report.json"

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

source "$script_dir/example-suite-gate/reporting.sh"

git_head="$(git rev-parse HEAD 2>/dev/null || echo 0123456789abcdef0123456789abcdef01234567)"
git_dirty=false
if ! git diff --quiet 2>/dev/null ||
  ! git diff --cached --quiet 2>/dev/null ||
  [[ -n "$(git ls-files --others --exclude-standard 2>/dev/null)" ]]; then
  git_dirty=true
fi
version="$(go list -m 2>/dev/null | sed -n '1p' || true)"
if [[ -z "$version" ]]; then
  version="tetra_language"
fi
host_os="$(go env GOOS 2>/dev/null || uname -s)"
host_arch="$(go env GOARCH 2>/dev/null || uname -m)"
generated_at_utc="$(date -u +%Y-%m-%dT%H:%M:%SZ)"
formatted_args="$(format_command "${original_args[@]}")"
command_line="bash scripts/release/surface/example-suite-gate.sh"
if [[ -n "$formatted_args" ]]; then
  command_line+=" $formatted_args"
fi

go test \
  -buildvcs=false \
  ./compiler/tests/semantics \
  ./tools/validators/surfaceexamples \
  ./tools/cmd/validate-surface-example-suite \
  -run 'Surface.*Prod|Surface.*Example|SurfaceBlockExamples' \
  -count=1

for target in headless linux-x64 wasm32-web; do
  write_example_target_report \
    "$target_dir/surface-prod-examples-${target}.json" \
    "$target" \
    "$git_head"
done

write_example_suite_package_report \
  "$ecosystem_dir/surface-prod-example-suite-package.json" \
  "$git_head"
write_template_seed_package_report \
  "$ecosystem_dir/surface-prod-template-seed-package.json" \
  "$git_head"
write_example_suite_report "$report_path" "$git_head" "$version"

go run -buildvcs=false ./tools/cmd/validate-surface-example-suite --report "$report_path"

summary_path="$report_dir/surface-example-suite-gate-summary.json"
write_example_gate_summary \
  "$summary_path" \
  "$git_head" \
  "$version" \
  "$git_dirty" \
  "$host_os" \
  "$host_arch" \
  "$generated_at_utc" \
  "$command_line"

go run \
  -buildvcs=false \
  ./tools/cmd/validate-artifact-hashes \
  --write \
  --root "$report_dir" \
  --out "$report_dir/artifact-hashes.json"
go run \
  -buildvcs=false \
  ./tools/cmd/validate-artifact-hashes \
  --manifest "$report_dir/artifact-hashes.json"

echo "Surface production example-suite reports: $report_dir"
echo "Surface production example-suite report: $report_path"
echo "Surface production example-suite artifact hashes: $report_dir/artifact-hashes.json"
