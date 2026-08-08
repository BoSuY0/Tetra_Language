#!/usr/bin/env bash
set -euo pipefail

report_path=""
source_override=""
browser_override="${TETRA_WEB_SMOKE_BROWSER:-}"
browser_runner=""
browser_flags=(
  --headless
  --no-sandbox
  --disable-gpu
  --disable-dev-shm-usage
  --disable-crash-reporter
  --disable-breakpad
)
automation="browser-discovery ${browser_flags[*]} --dump-dom"
browser_candidates=("chromium" "chromium-browser" "google-chrome" "chrome")

if [[ -z "${GOCACHE:-}" ]]; then
  cache_home="${XDG_CACHE_HOME:-${HOME:?HOME must be set}/.cache}"
  GOCACHE="$cache_home/tetra-language/go-build"
fi
mkdir -p "$GOCACHE"
export GOCACHE

source "$(dirname "${BASH_SOURCE[0]}")/web-smoke/helpers.sh"

usage() {
  cat << 'USAGE'
Usage: bash scripts/release/v1_0/web-smoke.sh [--report PATH]
       [--source examples/file.tetra] [--browser PATH_OR_NAME]

Runs wasm32-web smoke in a discovered headless Chromium-compatible browser.
Host/browser limits write a validated blocked report and fail the script. If no
UI-specific smoke source exists, the script runs a fallback wasm web smoke for
evidence and marks the report as blocked.
Pass reports also include runtime_trace evidence for stdout, nonzero exits,
failure propagation, repeated instantiation, and the web UI command-dispatch
boundary.
Browser discovery order: TETRA_WEB_SMOKE_BROWSER/--browser, chromium,
chromium-browser, google-chrome, chrome.
Default report: docs/generated/v1_0/web-ui-smoke.json
USAGE
}

require_flag_value() {
  local flag="$1"
  local value="${2:-}"
  if [[ -z "$value" ]]; then
    echo "release/v1_0/web-smoke: ${flag} requires a path" >&2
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
    echo "release/v1_0/web-smoke: refusing to use directory report path: $report_path" >&2
    exit 2
  fi
  local parent_dir
  parent_dir="$(dirname "$report_path")"
  mkdir -p -- "$parent_dir"
}

while [[ $# -gt 0 ]]; do
  case "$1" in
    --report)
      require_flag_value "$1" "${2:-}"
      report_path="$2"
      shift 2
      ;;
    --source)
      require_flag_value "$1" "${2:-}"
      source_override="$2"
      shift 2
      ;;
    --browser)
      require_flag_value "$1" "${2:-}"
      browser_override="$2"
      shift 2
      ;;
    -h | --help)
      usage
      exit 0
      ;;
    *)
      echo "release/v1_0/web-smoke: unknown option $1" >&2
      usage >&2
      exit 2
      ;;
  esac
done

if [[ -z "$report_path" ]]; then
  report_path="docs/generated/v1_0/web-ui-smoke.json"
fi
report_path="$(normalize_relative_dash_path "$report_path")"
if [[ -n "$source_override" ]]; then
  source_override="$(normalize_relative_dash_path "$source_override")"
fi
prepare_output_file_path

status="blocked"
blocker=""
result=""
runtime_trace=""
scope_active="false"
source_path=""
used_fallback="false"
ui_schema=""
ui_bundle_path=""
ui_module_path=""
ui_bundle_artifact_path=""
ui_module_artifact_path=""
dom_path="${report_path%.json}.dom.html"
chromium_err_path="${report_path%.json}.chromium.err"

if ! command -v node > /dev/null 2>&1; then
  source_path="${source_override:-examples/flow/flow_hello.tetra}"
  blocker="runtime prerequisite unavailable: node"
  write_web_smoke_report
  go run ./tools/cmd/validate-web-ui-smoke --report "$report_path"
  echo "release/v1_0/web-smoke: $blocker" >&2
  exit 1
fi

tmp_dir="$(mktemp -d)"
server_pid=""

trap cleanup_web_smoke EXIT

smoke_list="$tmp_dir/wasm32-web-smoke-list.json"
./tetra smoke --list --target wasm32-web --format=json > "$smoke_list"
go run ./tools/cmd/validate-smoke-list --report "$smoke_list"

if [[ -n "$source_override" ]]; then
  source_path="$source_override"
  scope_active="true"
else
  ui_candidate="$(smoke_source_for_case "$smoke_list" "dogfood_web_ui" || true)"
  if [[ -z "$ui_candidate" ]]; then
    ui_candidate="$(smoke_source_for_case "$smoke_list" "ui_web_smoke" || true)"
  fi
  if [[ -n "$ui_candidate" && -f "$ui_candidate" ]]; then
    source_path="$ui_candidate"
    scope_active="true"
  else
    source_path="$(smoke_source_for_case "$smoke_list" "legacy_hello" || true)"
    if [[ -z "$source_path" ]]; then
      source_path="examples/flow/flow_hello.tetra"
    fi
    scope_active="false"
    used_fallback="true"
  fi
fi

if ! discover_browser; then
  status="blocked"
else
  build_out="$tmp_dir/web_smoke"
  if ./tetra build \
    --target wasm32-web \
    -o "$build_out" \
    "$source_path" \
    > "$tmp_dir/build.out" \
    2> "$tmp_dir/build.err"; then
    if ! go run ./tools/cmd/validate-wasm-imports --target wasm32-web "$build_out"; then
      status="fail"
      blocker="wasm32-web import validation failed for ${source_path}"
    fi
    main_probe_src="$tmp_dir/web_main_probe.tetra"
    main_probe_out="$tmp_dir/web_main_probe"
    runtime_probe_src="$tmp_dir/web_runtime_probe.tetra"
    runtime_probe_out="$tmp_dir/web_runtime_probe"
    cat > "$main_probe_src" << 'TETRA'
func main() -> Int:
    return 0
TETRA
    cat > "$runtime_probe_src" << 'TETRA'
func main() -> Int
uses io:
    print("web runtime smoke stdout\n")
    return 7
TETRA
    if [[ "$status" != "fail" ]]; then
      if ./tetra build \
        --target wasm32-web \
        -o "$main_probe_out" \
        "$main_probe_src" \
        > "$tmp_dir/main-probe.build.out" \
        2> "$tmp_dir/main-probe.build.err" &&
        ./tetra build \
          --target wasm32-web \
          -o "$runtime_probe_out" \
          "$runtime_probe_src" \
          > "$tmp_dir/runtime-probe.build.out" \
          2> "$tmp_dir/runtime-probe.build.err"; then
        if ! go run ./tools/cmd/validate-wasm-imports --target wasm32-web "$main_probe_out"; then
          status="fail"
          blocker="wasm32-web import validation failed for main probe"
        elif ! go run ./tools/cmd/validate-wasm-imports \
          --target wasm32-web \
          "$runtime_probe_out"; then
          status="fail"
          blocker="wasm32-web import validation failed for runtime probe"
        fi
      else
        status="fail"
        blocker="wasm32-web runtime probes build failed"
      fi
    fi
    if [[ "$scope_active" == "true" ]]; then
      ui_bundle_path="$build_out.ui.json"
      ui_module_path="$build_out.ui.web.mjs"
      if [[ ! -f "$ui_bundle_path" || ! -f "$ui_module_path" ]]; then
        status="fail"
        blocker="missing UI metadata sidecars for ${source_path}"
      else
        if ! ui_schema="$(
          node - "$ui_bundle_path" << 'JS'
const fs = require('fs');
const raw = JSON.parse(fs.readFileSync(process.argv[2], 'utf8'));
process.stdout.write(String(raw.schema || ''));
JS
        )"; then
          status="fail"
          blocker="unable to parse UI metadata schema for ${source_path}"
        fi
      fi
    fi
    if [[ "$status" == "fail" ]]; then
      :
    elif [[ "$scope_active" == "true" ]]; then
      write_web_smoke_ui_index_html
    else
      write_web_smoke_runtime_index_html
    fi

    if [[ "$status" != "fail" ]]; then
      port="0"
      if ! command -v python3 > /dev/null 2>&1; then
        blocker="runtime prerequisite unavailable: python3 -m http.server"
        status="blocked"
      else
        python3 -u -m http.server "$port" \
          --bind 127.0.0.1 \
          --directory "$tmp_dir" \
          >"$tmp_dir/server.log" 2>&1 &
        server_pid=$!
        if ! wait_for_server_port "$tmp_dir/server.log"; then
          blocker="unable to allocate local HTTP port"
          status="blocked"
        else
          status="running"
        fi
        dom_out="$tmp_dir/dom.html"
        chromium_err="$tmp_dir/chromium.err"
        if [[ "$status" != "blocked" ]] &&
          "$browser_runner" "${browser_flags[@]}" \
            --virtual-time-budget=12000 \
            --dump-dom "http://127.0.0.1:${port}/index.html" \
            > "$dom_out" \
            2> "$chromium_err"; then
          result="$(sed -n 's/.*id="result">\([^<]*\)<.*/\1/p' "$dom_out" | head -n 1)"
          runtime_trace="$(
            sed -n 's/.*id="runtime-trace">\([^<]*\)<.*/\1/p' "$dom_out" |
              head -n 1
          )"
          if [[ "$result" == ok:* ]]; then
            required_runtime_markers=(
              window-mount:ok
              root-mount:ok
              layout:ok
              text:ok
              button:ok
              input:ok
              list:ok
              panel:ok
              focus:ok
              input-event:ok
              change:ok
              select:ok
              click:ok
              timer:ok
              async-command:ok
              redraw-update:ok
              error-recovery:ok
              main-exit:ok
              stdout:ok
              nonzero-exit:ok
              failure-propagation:ok
              repeated-instantiation:ok
              ui-event-dispatch:web-command-dispatch
            )
            for marker in "${required_runtime_markers[@]}"; do
              if [[ "$runtime_trace" != *"$marker"* ]]; then
                status="fail"
                blocker="browser runtime trace missing ${marker}"
                break
              fi
            done
            if [[ "$scope_active" == "true" ]]; then
              if [[ "$status" == "fail" ]]; then
                :
              elif ! is_supported_ui_schema "$ui_schema"; then
                status="fail"
                blocker="unexpected UI schema '${ui_schema}'"
              elif [[ "$result" != ok:*:ui=* ]]; then
                status="fail"
                blocker="UI smoke result missing ui=* metadata marker"
              else
                status="pass"
              fi
            else
              status="blocked"
              blocker="no UI-specific smoke source found in examples/; "
              blocker+="fallback wasm web smoke ran successfully"
            fi
          else
            status="fail"
            blocker="browser automation did not produce ok:* result"
          fi
        else
          if [[ "$status" != "blocked" ]]; then
            status="blocked"
            blocker="headless browser command failed: ${browser_runner}"
          fi
        fi
        stop_web_smoke_server
      fi
    fi
  else
    status="fail"
    blocker="wasm32-web build failed for ${source_path}"
  fi
fi

ui_bundle_artifact_path="${report_path%.json}.ui.json"
ui_module_artifact_path="${report_path%.json}.ui.web.mjs"
if [[ -f "$tmp_dir/dom.html" ]]; then
  cp -- "$tmp_dir/dom.html" "$dom_path"
fi
if [[ -f "$tmp_dir/chromium.err" ]]; then
  cp -- "$tmp_dir/chromium.err" "$chromium_err_path"
fi
if [[ -f "$ui_bundle_path" ]]; then
  cp -- "$ui_bundle_path" "$ui_bundle_artifact_path"
  ui_bundle_path="$ui_bundle_artifact_path"
fi
if [[ -f "$ui_module_path" ]]; then
  cp -- "$ui_module_path" "$ui_module_artifact_path"
  ui_module_path="$ui_module_artifact_path"
fi

write_web_smoke_report
go run ./tools/cmd/validate-web-ui-smoke --report "$report_path"

if [[ "$status" != "pass" ]]; then
  echo "release/v1_0/web-smoke: $blocker" >&2
  exit 1
fi

echo "web ui smoke report: $report_path"
