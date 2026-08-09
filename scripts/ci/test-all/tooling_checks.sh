#!/usr/bin/env bash
set -euo pipefail

# Usage: sourced by scripts/ci/test-all.sh; do not execute directly.

check_eco_suite() {
  mkdir -p "$tmp_dir/project/src"
  cat > "$tmp_dir/project/Tetra.capsule" << 'CAPSULE'
manifest "tetra.capsule.v1"
capsule App:
  id "tetra://app"
  version "0.1.0"
  target "linux-x64"
  permission "io"
  dependency "tetra://core" "0.1.0"
CAPSULE
  cat > "$tmp_dir/Core.capsule" << 'CAPSULE'
manifest "tetra.capsule.v1"
capsule Core:
  id "tetra://core"
  version "0.1.0"
  target "linux-x64"
  permission "io"
CAPSULE
  cat > "$tmp_dir/project/src/main.tetra" << 'TETRA'
func main() -> Int:
    return 0
TETRA

  ./tetra eco verify \
    --target linux-x64 \
    --lock "$tmp_dir/tetra.lock.json" \
    "$tmp_dir/project/Tetra.capsule" \
    "$tmp_dir/Core.capsule"
  go run ./tools/cmd/validate-eco-lock --lock "$tmp_dir/tetra.lock.json"
  ./tetra eco seed export \
    --out "$tmp_dir/tetra.seed.json" \
    "$tmp_dir/project/Tetra.capsule" \
    "$tmp_dir/Core.capsule"
  go run ./tools/cmd/validate-eco-seed --seed "$tmp_dir/tetra.seed.json"
  ./tetra eco seed import \
    --seed "$tmp_dir/tetra.seed.json" \
    --lock "$tmp_dir/tetra.seed.lock.json" \
    --capsules-dir "$tmp_dir/seed-capsules"
  go run ./tools/cmd/validate-eco-lock --lock "$tmp_dir/tetra.seed.lock.json"
  ./tetra eco needmap --lock "$tmp_dir/tetra.lock.json" -o "$tmp_dir/tetra.needmap.json"
  go run ./tools/cmd/validate-eco-needmap --needmap "$tmp_dir/tetra.needmap.json"
  ./tetra eco pack "$tmp_dir/project/Tetra.capsule" -o "$tmp_dir/single.todex"
  ./tetra eco pack --project "$tmp_dir/project/Tetra.capsule" -o "$tmp_dir/project.todex"
  ./tetra eco unpack "$tmp_dir/project.todex" -C "$tmp_dir/unpacked"
  go run ./tools/cmd/validate-eco-unpack --dir "$tmp_dir/unpacked"
  test -f "$tmp_dir/unpacked/src/main.tetra"
  ./tetra eco vault add --store "$tmp_dir/vault" --kind source examples/flow/flow_hello.tetra
  ./tetra eco vault list --store "$tmp_dir/vault"
  ./tetra eco vault verify --store "$tmp_dir/vault"
  go run ./tools/cmd/validate-eco-vault --store "$tmp_dir/vault"
  ./tetra eco trust snapshot \
    --lock "$tmp_dir/tetra.lock.json" \
    --store "$tmp_dir/vault" \
    -o "$tmp_dir/tetra.trust-snapshot.json"
  go run ./tools/cmd/validate-eco-trust --trust "$tmp_dir/tetra.trust-snapshot.json"
  ./tetra eco materialize "$tmp_dir/project.todex" \
    --target linux-x64 \
    --trust "$tmp_dir/tetra.trust-snapshot.json" \
    -C "$tmp_dir/materialized"
  test -f "$tmp_dir/materialized/tetra.materialization.json"
  go run ./tools/cmd/validate-eco-materialization \
    --materialization "$tmp_dir/materialized/tetra.materialization.json"
  ./tetra eco publish \
    --package "$tmp_dir/project.todex" \
    --registry "$tmp_dir/registry" \
    --target linux-x64 \
    --trust "$tmp_dir/tetra.trust-snapshot.json"
  go run ./tools/cmd/validate-eco-publish \
    --registry "$tmp_dir/registry" \
    --id tetra://app \
    --version 0.1.0 \
    --target linux-x64
  ./tetra eco download \
    --id tetra://app \
    --version 0.1.0 \
    --target linux-x64 \
    --registry "$tmp_dir/registry" \
    -o "$tmp_dir/downloaded.todex"
  test -f "$tmp_dir/downloaded.todex"
  ./tetra eco tetrahub publish \
    --package "$tmp_dir/project.todex" \
    --store "$tmp_dir/tetrahub-beta" \
    --target linux-x64 \
    --trust "$tmp_dir/tetra.trust-snapshot.json"
  ./tetra eco tetrahub download \
    --id tetra://app \
    --version 0.1.0 \
    --target linux-x64 \
    --store "$tmp_dir/tetrahub-beta" \
    -o "$tmp_dir/hub-downloaded.todex"
  test -f "$tmp_dir/hub-downloaded.todex"
}

check_cross_target_smoke() {
  run_tetra_smoke_target "linux-x64" "false" "$tmp_dir/linux-smoke.json"
  run_tetra_smoke_target "macos-x64" "false" "$tmp_dir/macos-smoke.json"
  run_tetra_smoke_target "windows-x64" "false" "$tmp_dir/windows-smoke.json"
  run_tetra_smoke_target "wasm32-wasi" "false" "$report_dir/wasm32-wasi-artifact-smoke.json"
  run_tetra_smoke_target "wasm32-web" "false" "$report_dir/wasm32-web-artifact-smoke.json"
}

check_wasm_smoke_schema() {
  local target="$1"
  local report="$report_dir/$target-artifact-smoke.json"
  test -s "$report" || return 1
  go run ./tools/cmd/smoke-report-to-checklist --validate-only --report "$report" || return 1
  if [[ "$target" == "wasm32-wasi" ]]; then
    go run ./tools/cmd/validate-wasi-smoke-report --mode artifact --report "$report" || return 1
  fi
}

write_tooling_summary() {
  local summary="$report_dir/tooling-summary.json"
  local summary_md="$report_dir/tooling-summary.md"
  local artifacts=(
    "targets.json"
    "doctor.json"
    "smoke-list.json"
    "tetra-test-report.json"
    "host-smoke.json"
    "safety-readiness.json"
    "lsp-smoke.json"
    "tetra-docs.md"
    "api-docs.md"
    "wasm32-wasi-artifact-smoke.json"
    "wasm32-web-artifact-smoke.json"
  )
  if [[ "$mode" == "stabilization" ]]; then
    artifacts+=(
      "wasi-smoke.json"
      "web-ui-smoke.json"
      "api-diff/api-diff.json"
    )
  fi
  local rel
  local failures=0

  {
    echo "{"
    echo '  "schema": "tetra.tooling-summary.v1alpha1",'
    printf '  "mode": "%s",\n' "$(json_escape "$mode")"
    printf '  "release_version": "%s",\n' "$(json_escape "$release_version")"
    printf '  "report_dir": "%s",\n' "$(json_escape "$report_dir")"
    echo '  "artifacts": ['
    local first=true
    local bytes
    for rel in "${artifacts[@]}"; do
      if [[ -f "$report_dir/$rel" ]]; then
        bytes="$(wc -c < "$report_dir/$rel" | tr -d ' ')"
      else
        bytes=0
      fi
      if [[ "$first" == true ]]; then
        first=false
      else
        echo ","
      fi
      if [[ -f "$report_dir/$rel" ]]; then
        printf \
          '    {"path":"%s","required":true,"exists":true,"bytes":%s,"size_bytes":%s}' \
          "$(json_escape "$rel")" "$bytes" "$bytes"
      else
        printf \
          '    {"path":"%s","required":true,"exists":false,"bytes":0,"size_bytes":0}' \
          "$(json_escape "$rel")"
      fi
    done
    echo
    echo '  ]'
    echo "}"
  } > "$summary"

  {
    echo "# Tooling Summary"
    echo
    echo "- schema: \`tetra.tooling-summary.v1alpha1\`"
    echo "- mode: \`$mode\`"
    echo "- release_version: \`$release_version\`"
    echo
    echo "## Artifacts"
    echo
    for rel in "${artifacts[@]}"; do
      if [[ -f "$report_dir/$rel" ]]; then
        bytes="$(wc -c < "$report_dir/$rel" | tr -d ' ')"
        echo "- \`$rel\`: required, exists:true, bytes:$bytes"
      else
        echo "- \`$rel\`: required, exists:false, bytes:0"
      fi
    done
  } > "$summary_md"

  for rel in "${artifacts[@]}"; do
    if [[ ! -f "$report_dir/$rel" ]]; then
      printf 'required artifact missing: %s\n' "$rel" >&2
      failures=$((failures + 1))
    elif [[ ! -s "$report_dir/$rel" ]]; then
      printf 'required artifact is zero-byte: %s\n' "$rel" >&2
      failures=$((failures + 1))
    fi
  done

  if [[ "$failures" -gt 0 ]]; then
    return 1
  fi
}
