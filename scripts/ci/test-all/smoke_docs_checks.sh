#!/usr/bin/env bash
set -euo pipefail

# Usage: sourced by scripts/ci/test-all.sh; do not execute directly.

check_memory_surface2_stability_gate() {
  local gate_dir="$report_dir/memory-surface2-stability"
  mkdir -p "$gate_dir" || return 1
  (
    export GOTELEMETRY=off
    go run ./tools/cmd/repo validate-memory-closure-v2 \
      --phase functional >"$gate_dir/memory-functional-closure.json" || exit 1
    go run ./tools/cmd/repo validate-surface2-truth \
      --root "$repo_root" --out "$gate_dir/surface2-truth.json" || exit 1
    go run ./tools/cmd/repo validate-artifact-hashes \
      --write --root "$gate_dir" --out "$gate_dir/artifact-hashes.json" || exit 1
    go run ./tools/cmd/repo validate-artifact-hashes \
      --manifest "$gate_dir/artifact-hashes.json" || exit 1
  ) || return 1
  test -s "$gate_dir/memory-functional-closure.json" || return 1
  test -s "$gate_dir/surface2-truth.json" || return 1
  test -s "$gate_dir/artifact-hashes.json"
}

check_performance_report() {
  local report="docs/generated/v1_0/performance-regression.json"
  if [[ ! -f "$report" ]]; then
    echo "performance report not found at $report; skipping in compatibility mode"
    return 0
  fi
  go run ./tools/cmd/repo validate-performance-report --report "$report"
}

check_techempower_reports() {
  local found=false
  local report
  local reports=(
    "docs/benchmarks/techempower_local_smoke_skip_db_report.json"
    "docs/benchmarks/techempower_scram_single_query_local_report.json"
    "docs/benchmarks/techempower_scram_single_query_matrix_local_report.json"
    "docs/benchmarks/techempower_scram_endpoint_matrix_local_report.json"
  )
  for report in "${reports[@]}"; do
    if [[ ! -f "$report" ]]; then
      continue
    fi
    found=true
    if [[ "$report" == "docs/benchmarks/techempower_local_smoke_skip_db_report.json" ]]; then
      run_ci_tool ./tools/cmd/repo validate-techempower-report --report "$report" --allow-skip-db \
        || return 1
    else
      run_ci_tool ./tools/cmd/repo validate-techempower-report --report "$report" || return 1
    fi
  done
  if [[ "$found" != true ]]; then
    echo "techempower reports not found; skipping in compatibility mode"
  fi
}

compact_json() {
  tr -d '\n'
}

check_lsp_stdio() {
  local compiler=${1:-./tetra}
  local transcript=${2:-"$tmp_dir/lsp-stdio.out"}
  local lsp_init
  local lsp_open
  local lsp_symbols
  local lsp_hover
  local lsp_completion
  local lsp_definition
  local lsp_references
  local lsp_rename
  local lsp_formatting
  local lsp_change
  local lsp_code_action
  local lsp_shutdown
  local lsp_exit
  lsp_init='{"jsonrpc":"2.0","id":1,"method":"initialize","params":{}}'
  lsp_open="$(
    compact_json <<'JSON'
{"jsonrpc":"2.0","method":"textDocument/didOpen","params":{"textDocument":{
"uri":"file:///sample.tetra","languageId":"tetra","version":1,
"text":"const answer: Int = 42\n\nfunc main() -> Int:\n  return answer\n"}}}
JSON
  )"
  lsp_symbols="$(
    compact_json <<'JSON'
{"jsonrpc":"2.0","id":2,"method":"textDocument/documentSymbol",
"params":{"textDocument":{"uri":"file:///sample.tetra"}}}
JSON
  )"
  lsp_hover="$(
    compact_json <<'JSON'
{"jsonrpc":"2.0","id":3,"method":"textDocument/hover","params":{
"textDocument":{"uri":"file:///sample.tetra"},"position":{"line":0,"character":6}}}
JSON
  )"
  lsp_completion="$(
    compact_json <<'JSON'
{"jsonrpc":"2.0","id":4,"method":"textDocument/completion","params":{
"textDocument":{"uri":"file:///sample.tetra"},"position":{"line":3,"character":9}}}
JSON
  )"
  lsp_definition="$(
    compact_json <<'JSON'
{"jsonrpc":"2.0","id":5,"method":"textDocument/definition","params":{
"textDocument":{"uri":"file:///sample.tetra"},"position":{"line":3,"character":9}}}
JSON
  )"
  lsp_references="$(
    compact_json <<'JSON'
{"jsonrpc":"2.0","id":6,"method":"textDocument/references","params":{
"textDocument":{"uri":"file:///sample.tetra"},"position":{"line":3,"character":9},
"context":{"includeDeclaration":true}}}
JSON
  )"
  lsp_rename="$(
    compact_json <<'JSON'
{"jsonrpc":"2.0","id":7,"method":"textDocument/rename","params":{
"textDocument":{"uri":"file:///sample.tetra"},"position":{"line":3,"character":9},
"newName":"value"}}
JSON
  )"
  lsp_formatting="$(
    compact_json <<'JSON'
{"jsonrpc":"2.0","id":8,"method":"textDocument/formatting","params":{
"textDocument":{"uri":"file:///sample.tetra"},"options":{"tabSize":4,"insertSpaces":true}}}
JSON
  )"
  lsp_change="$(
    compact_json <<'JSON'
{"jsonrpc":"2.0","method":"textDocument/didChange","params":{
"textDocument":{"uri":"file:///sample.tetra","version":2},
"contentChanges":[{"text":"const answer: Int = 42\n\nfunc main() -> Int:\n    print(\"x\")\n
    return answer\n"}]}}
JSON
  )"
  lsp_code_action="$(
    compact_json <<'JSON'
{"jsonrpc":"2.0","id":9,"method":"textDocument/codeAction","params":{
"textDocument":{"uri":"file:///sample.tetra"},
"range":{"start":{"line":3,"character":4},"end":{"line":3,"character":9}},
"context":{"diagnostics":[{"range":{"start":{"line":3,"character":4},
"end":{"line":3,"character":9}},"severity":1,"code":"TETRA2001","source":"tetra",
"message":"function 'main' uses effect 'io' but does not declare it"}]}}}
JSON
  )"
  lsp_shutdown='{"jsonrpc":"2.0","id":10,"method":"shutdown","params":{}}'
  lsp_exit='{"jsonrpc":"2.0","method":"exit","params":{}}'

  {
    for body in \
      "$lsp_init" \
      "$lsp_open" \
      "$lsp_symbols" \
      "$lsp_hover" \
      "$lsp_completion" \
      "$lsp_definition" \
      "$lsp_references" \
      "$lsp_rename" \
      "$lsp_formatting" \
      "$lsp_change" \
      "$lsp_code_action" \
      "$lsp_shutdown" \
      "$lsp_exit"; do
      printf 'Content-Length: %s\r\n\r\n%s' "$(printf '%s' "$body" | wc -c)" "$body"
    done
  } | "$compiler" lsp --stdio >"$transcript" || return "$?"

  go run ./tools/cmd/repo validate-lsp-stdio --transcript "$transcript" || return "$?"
  grep -q '"capabilities"' "$transcript" || return "$?"
  grep -q '"textDocument/publishDiagnostics"' "$transcript"
}

check_lsp_smoke() {
  ./tetra lsp --stdio-smoke examples/cli/flow/flow_hello.tetra >"$report_dir/lsp-smoke.json"
  go run ./tools/cmd/repo validate-lsp-smoke --report "$report_dir/lsp-smoke.json"
}

run_tetra_smoke_target() {
  local target="$1"
  local run_binaries="$2"
  local report_path="$3"
  local smoke_report_format="json"
  if wants_toon_summary; then
    smoke_report_format="both"
  fi
  if ! ./tetra smoke \
    --target "$target" \
    --run="$run_binaries" \
    --report "$report_path" \
    --report-format "$smoke_report_format"; then
    return 1
  fi
  if ! run_ci_tool ./tools/cmd/repo smoke-report-to-checklist --validate-only \
    --report "$report_path" --format=json; then
    return 1
  fi
  if wants_toon_summary; then
    local toon_report_path="${report_path%.*}.toon"
    if ! run_ci_tool ./tools/cmd/repo smoke-report-to-checklist --validate-only \
      --report "$toon_report_path" --format=toon; then
      return 1
    fi
  fi
  return 0
}

check_host_smoke() {
  run_tetra_smoke_target "linux-x64" "true" "$report_dir/host-smoke.json" || return 1
  : >"$tmp_dir/host-smoke-validated"
}

check_smoke_list() {
  if ! ./tetra smoke --list --target linux-x64 --format=json >"$report_dir/smoke-list.json"; then
    return 1
  fi
  if ! go run ./tools/cmd/repo validate-smoke-list --report "$report_dir/smoke-list.json" \
    --examples-root examples --format=json; then
    return 1
  fi
  if wants_toon_summary; then
    if ! ./tetra smoke --list --target linux-x64 --format=toon >"$report_dir/smoke-list.toon"; then
      return 1
    fi
    if ! go run ./tools/cmd/repo validate-smoke-list --report "$report_dir/smoke-list.toon" \
      --examples-root examples --format=toon; then
      return 1
    fi
  fi
  return 0
}

check_generated_api_docs() {
  go run ./tools/cmd/repo gen-docs examples >"$report_dir/api-docs.md"
  go run ./tools/cmd/repo validate-api-docs --docs "$report_dir/api-docs.md"
}

check_linux_x64_cross_target_smoke() {
  if [[ -n "$shadow_capture_tool" ]]; then
    # The protected contract binds a separate build-mode report.
    run_tetra_smoke_target "linux-x64" "false" "$report_dir/linux-smoke.json"
  else
    copy_validated_host_smoke
  fi
}

copy_validated_host_smoke() {
  if [[ ! -f "$tmp_dir/host-smoke-validated" ]]; then
    echo "Linux x64 build evidence requires a passed host smoke check" >&2
    return 1
  fi
  cp -- "$report_dir/host-smoke.json" "$report_dir/linux-smoke.json" || return 1
  run_ci_tool ./tools/cmd/repo smoke-report-to-checklist --validate-only \
    --report "$report_dir/linux-smoke.json" --format=json || return 1
  if wants_toon_summary; then
    cp -- "$report_dir/host-smoke.toon" "$report_dir/linux-smoke.toon" || return 1
    run_ci_tool ./tools/cmd/repo smoke-report-to-checklist --validate-only \
      --report "$report_dir/linux-smoke.toon" --format=toon || return 1
  fi
  echo "The host smoke check built and ran the Linux x64 cases."
}
