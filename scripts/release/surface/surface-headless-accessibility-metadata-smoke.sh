#!/usr/bin/env bash
set -euo pipefail

script_dir="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
repo_root="$(cd "$script_dir/../../.." && pwd)"
report_dir="$repo_root/reports/surface"

usage() {
  cat <<'USAGE'
Usage: bash scripts/release/surface/surface-headless-accessibility-metadata-smoke.sh [--report-dir
  DIR]

Runs deterministic headless Tetra Surface accessibility metadata smoke.
The report proves tetra.surface.accessibility-tree.v1 metadata derived from
the component tree and reusable widget toolkit without platform accessibility,
DOM/ARIA, screen-reader, user-JS, or legacy sidecar claims.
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
report_path="$report_dir/surface-headless-accessibility-metadata.json"

bash "$script_dir/runtime-evidence-unavailable.sh" \
  --mode headless-accessibility-metadata \
  --source examples/apps/surface/toolkit/surface_accessibility_settings.tetra \
  --report "$report_path"
go run ./tools/cmd/repo validate-surface-runtime --report "$report_path"
go run ./tools/cmd/repo validate-artifact-hashes \
  --write \
  --root "$report_dir" \
  --out "$report_dir/artifact-hashes.json"
go run ./tools/cmd/repo validate-artifact-hashes --manifest "$report_dir/artifact-hashes.json"

echo "Surface headless accessibility metadata runtime smoke report: $report_path"
echo "Surface headless accessibility metadata artifact hashes: $report_dir/artifact-hashes.json"
