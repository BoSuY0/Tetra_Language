#!/usr/bin/env bash
set -euo pipefail

# Usage: tool_label=NAME; source scripts/release/tool-common.sh
#
# What the release tools with a --report file share. Messages start with tool_label. The report
# goes to report_path.

require_flag_value() {
  local flag="$1"
  local value="${2:-}"
  if [[ -z "$value" ]]; then
    echo "${tool_label}: ${flag} requires a path" >&2
    exit 2
  fi
}

normalize_relative_dash_path() {
  local path="$1"
  if [[ "$path" == -* ]]; then
    printf './%s' "$path"
  else
    printf '%s' "$path"
  fi
}

prepare_output_file_path() {
  if [[ -d "$report_path" || -L "$report_path" ]]; then
    echo "${tool_label}: refusing to use directory report path: $report_path" >&2
    exit 2
  fi
  local parent_dir
  parent_dir="$(dirname "$report_path")"
  mkdir -p -- "$parent_dir"
}

json_escape() {
  local s="${1-}"
  s="${s//\\/\\\\}"
  s="${s//\"/\\\"}"
  s="${s//$'\n'/\\n}"
  printf '%s' "$s"
}

sha256_file() {
  local file="$1"
  if command -v sha256sum >/dev/null 2>&1; then
    sha256sum "$file" | awk '{print $1}'
    return 0
  fi
  if command -v shasum >/dev/null 2>&1; then
    shasum -a 256 "$file" | awk '{print $1}'
    return 0
  fi
  if command -v openssl >/dev/null 2>&1; then
    openssl dgst -sha256 "$file" | awk '{print $NF}'
    return 0
  fi
  echo "${tool_label}: no sha256 tool found (expected sha256sum, shasum, or openssl)" >&2
  exit 1
}

target_ext() {
  case "$1" in
    windows-x64)
      printf '.exe'
      ;;
    wasm32-wasi | wasm32-web)
      printf '.wasm'
      ;;
    *)
      printf ''
      ;;
  esac
}

smoke_source_for_case() {
  local list_path="$1"
  local case_name="$2"
  node - "$list_path" "$case_name" <<'JS'
const fs = require('fs');
const listPath = process.argv[2];
const caseName = process.argv[3];
const report = JSON.parse(fs.readFileSync(listPath, 'utf8'));
const found = (report.cases || []).find((item) => item.name === caseName);
if (!found || !found.src_path) {
  console.error(`smoke case ${caseName} not found in ${listPath}`);
  process.exit(1);
}
process.stdout.write(found.src_path);
JS
}
