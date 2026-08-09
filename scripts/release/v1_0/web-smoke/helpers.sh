#!/usr/bin/env bash
set -euo pipefail

# Usage: source scripts/release/v1_0/web-smoke/helpers.sh

source "$(dirname "${BASH_SOURCE[0]}")/html.sh"

json_string() {
  local value="${1:-}"
  value="${value//\\/\\\\}"
  value="${value//\"/\\\"}"
  value="${value//$'\n'/\\n}"
  value="${value//$'\r'/\\r}"
  value="${value//$'\t'/\\t}"
  printf '"%s"' "$value"
}

json_bool() {
  if [[ "${1:-}" == "true" ]]; then
    printf 'true'
  else
    printf 'false'
  fi
}

is_supported_ui_schema() {
  case "${1:-}" in
    tetra.ui.v1|tetra.ui.v0.4.0)
      return 0
      ;;
    *)
      return 1
      ;;
  esac
}

write_web_smoke_report() {
  local generated_at
  if command -v date > /dev/null 2>&1; then
    generated_at="$(date -u +%Y-%m-%dT%H:%M:%SZ)" || generated_at="1970-01-01T00:00:00Z"
  else
    generated_at="1970-01-01T00:00:00Z"
  fi
  {
    printf '{\n'
    printf '  "schema": '
    json_string 'tetra.web-ui-smoke.v1alpha1'
    printf ',\n'
    printf '  "generated_at": '
    json_string "$generated_at"
    printf ',\n'
    printf '  "target": '
    json_string 'wasm32-web'
    printf ',\n'
    printf '  "ui_scope_active": '
    json_bool "$scope_active"
    printf ',\n'
    printf '  "source": '
    json_string "$source_path"
    printf ',\n'
    printf '  "used_fallback_source": '
    json_bool "$used_fallback"
    printf ',\n'
    printf '  "automation": '
    json_string "$automation"
    printf ',\n'
    printf '  "status": '
    json_string "$status"
    printf ',\n'
    printf '  "result": '
    json_string "$result"
    printf ',\n'
    printf '  "runtime_trace": '
    json_string "$runtime_trace"
    printf ',\n'
    printf '  "blocker": '
    json_string "$blocker"
    printf ',\n'
    printf '  "dom_snapshot": '
    json_string "$dom_path"
    printf ',\n'
    printf '  "chromium_stderr": '
    json_string "$chromium_err_path"
    printf ',\n'
    printf '  "ui_schema": '
    json_string "$ui_schema"
    printf ',\n'
    printf '  "ui_bundle_path": '
    json_string "$ui_bundle_path"
    printf ',\n'
    printf '  "ui_module_path": '
    json_string "$ui_module_path"
    printf '\n'
    printf '}\n'
  } > "$report_path"
}

probe_browser_runner() {
  local runner="$1"
  local probe_out="$tmp_dir/browser-probe.dom"
  local probe_err="$tmp_dir/browser-probe.err"
  "$runner" "${browser_flags[@]}" --dump-dom about:blank > "$probe_out" 2> "$probe_err"
}

discover_browser() {
  if [[ -n "$browser_override" ]]; then
    browser_runner="$browser_override"
    automation="${browser_runner} ${browser_flags[*]} --dump-dom"
    if command -v "$browser_runner" > /dev/null 2>&1 &&
      probe_browser_runner "$browser_runner"; then
      return 0
    fi
    blocker="browser runner unavailable: ${browser_runner} failed headless probe"
    return 1
  fi

  local candidate
  local probe_failure=""
  for candidate in "${browser_candidates[@]}"; do
    if command -v "$candidate" > /dev/null 2>&1; then
      browser_runner="$candidate"
      automation="${browser_runner} ${browser_flags[*]} --dump-dom"
      if probe_browser_runner "$browser_runner"; then
        return 0
      fi
      probe_failure="${browser_runner} failed headless probe"
    fi
  done

  if [[ -n "$probe_failure" ]]; then
    blocker="browser runner unavailable: ${probe_failure}"
    return 1
  fi
  blocker="browser runner unavailable; searched: ${browser_candidates[*]}"
  return 1
}

stop_web_smoke_server() {
  if [[ -n "${server_pid:-}" ]]; then
    kill "$server_pid" > /dev/null 2>&1 || true
    wait "$server_pid" > /dev/null 2>&1 || true
    server_pid=""
  fi
}

cleanup_web_smoke() {
  stop_web_smoke_server
  rm -rf "$tmp_dir"
}

smoke_source_for_case() {
  local list_path="$1"
  local case_name="$2"
  node - "$list_path" "$case_name" << 'JS'
const fs = require('fs');
const listPath = process.argv[2];
const caseName = process.argv[3];
const report = JSON.parse(fs.readFileSync(listPath, 'utf8'));
const found = (report.cases || []).find((item) => item.name === caseName);
if (!found || !found.src_path) {
  process.exit(1);
}
process.stdout.write(found.src_path);
JS
}

wait_for_server_port() {
  local log_path="$1"
  local observed
  for _ in {1..50}; do
    observed="$(
      sed -n 's/.* port \([0-9][0-9]*\) .*/\1/p' "$log_path" |
        head -n 1
    )"
    if [[ -n "$observed" ]]; then
      port="$observed"
      return 0
    fi
    if ! kill -0 "$server_pid" > /dev/null 2>&1; then
      return 1
    fi
    sleep 0.1
  done
  return 1
}
