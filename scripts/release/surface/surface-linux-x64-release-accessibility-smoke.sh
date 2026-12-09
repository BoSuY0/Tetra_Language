#!/usr/bin/env bash
set -euo pipefail

script_dir="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
repo_root="$(cd "$script_dir/../../.." && pwd)"
report_dir="$repo_root/reports/surface"

usage() {
  cat <<'USAGE'
Usage: bash scripts/release/surface/surface-linux-x64-release-accessibility-smoke.sh [--report-dir
  DIR]

Runs the linux-x64 real-window Tetra Surface release accessibility smoke.
The report validates platform-bridge-v1 with linux_accessibility_host_bridge_v1,
linux accessibility platform probe artifacts, focus/order/role/label/state/bounds
evidence, real-window native input, and no AT-SPI or full screen-reader support
claim without probe evidence.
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
report_path="$report_dir/surface-linux-x64-release-accessibility.json"

bash "$script_dir/runtime-evidence-unavailable.sh" \
  --mode linux-x64-release-accessibility \
  --source examples/apps/surface/release/surface_release_accessibility.tetra \
  --report "$report_path"
go run ./tools/cmd/repo validate-surface-runtime --report "$report_path" --release surface-v1
go run ./tools/cmd/repo validate-artifact-hashes \
  --write \
  --root "$report_dir" \
  --out "$report_dir/artifact-hashes.json"
go run ./tools/cmd/repo validate-artifact-hashes --manifest "$report_dir/artifact-hashes.json"

echo "Surface linux-x64 release accessibility runtime smoke report: $report_path"
echo "Surface linux-x64 release accessibility artifact hashes: $report_dir/artifact-hashes.json"
