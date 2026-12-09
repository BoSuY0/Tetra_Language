#!/usr/bin/env bash
set -euo pipefail

script_dir="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
repo_root="$(cd "$script_dir/../../.." && pwd)"
report_dir="$repo_root/reports/surface"

usage() {
  cat <<'USAGE'
Usage: bash scripts/release/surface/surface-linux-x64-release-toolkit-smoke.sh [--report-dir DIR]

Runs the linux-x64 real Linux window Tetra Surface production toolkit smoke.
The gate builds examples/apps/surface/release/surface_release_form.tetra, opens a real Linux window
with native input evidence, and validates tetra.surface.toolkit.v1
production-widgets-v1 without platform widgets, DOM UI, or user JS.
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
    -h | --help)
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
mkdir -p "$report_dir"
report_dir="$(cd "$report_dir" && pwd)"
report_path="$report_dir/surface-linux-x64-release-toolkit.json"

bash "$script_dir/runtime-evidence-unavailable.sh" \
  --mode linux-x64-release-toolkit \
  --source examples/apps/surface/release/surface_release_form.tetra \
  --report "$report_path"
go run ./tools/cmd/repo validate-surface-runtime --report "$report_path" --release surface-v1
go run ./tools/cmd/repo validate-artifact-hashes \
  --write \
  --root "$report_dir" \
  --out "$report_dir/artifact-hashes.json"
go run ./tools/cmd/repo validate-artifact-hashes --manifest "$report_dir/artifact-hashes.json"

echo "Surface linux-x64 real-window release toolkit runtime smoke report: $report_path"
echo \
  "Surface linux-x64 real-window release toolkit artifact hashes: $report_dir/artifact-hashes.json"
