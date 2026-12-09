#!/usr/bin/env bash
set -euo pipefail

script_dir="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
repo_root="$(cd "$script_dir/../../.." && pwd)"
cd "$repo_root"

usage() {
  cat << 'USAGE'
Usage: bash scripts/release/v0_5/gate.sh

Runs the v0.5.0 release verification gate from the repository root.
USAGE
}

if [[ "${1:-}" == "-h" || "${1:-}" == "--help" ]]; then
  usage
  exit 0
fi

tmp_dir="$(mktemp -d)"
trap 'rm -rf "$tmp_dir"' EXIT

echo "== Go test =="
TETRA_MEMORY_SOAK_TIER=full go test ./compiler/... ./cli/... ./tools/...

echo "== Repo test script =="
TETRA_MEMORY_SOAK_TIER=full bash scripts/ci/test.sh --fresh

echo "== Bootstrap =="
bash scripts/dev/bootstrap.sh

echo "== Version =="
version="$(./tetra version)"
if [[ "$version" != "v0.5.0" ]]; then
  echo "expected v0.5.0, got $version" >&2
  exit 1
fi
echo "$version"

echo "== Formatter/test/smoke =="
./tetra fmt --check examples/cli/flow/flow_hello.tetra
./tetra test examples
./tetra test --report=json examples >"$tmp_dir/tetra-test-report.json"
go run ./tools/cmd/repo validate-test-report --report "$tmp_dir/tetra-test-report.json"
./tetra smoke --target linux-x64 --run=true --report "$tmp_dir/host-smoke.json"
go run ./tools/cmd/repo smoke-report-to-checklist --validate-only --report \
  "$tmp_dir/host-smoke.json"

echo "== Docs manifest =="
go run ./tools/cmd/repo validate-manifest --manifest docs/generated/manifest.json
go run ./tools/cmd/repo gen-manifest -o "$tmp_dir/manifest.json"
go run ./tools/cmd/repo validate-manifest --manifest "$tmp_dir/manifest.json"
diff -u docs/generated/manifest.json "$tmp_dir/manifest.json"
go run ./tools/cmd/repo verify-docs --manifest docs/generated/manifest.json

echo "== LSP and generated API docs =="
./tetra lsp --stdio-smoke examples/cli/flow/flow_hello.tetra >"$tmp_dir/lsp.json"
go run ./tools/cmd/repo validate-lsp-smoke --report "$tmp_dir/lsp.json"
go run ./tools/cmd/repo gen-docs examples >"$tmp_dir/api-docs.md"
go run ./tools/cmd/repo validate-api-docs --docs "$tmp_dir/api-docs.md"

echo "== Eco dependency lock and local Todex vault =="
cat >"$tmp_dir/Core.capsule" <<'CAPSULE'
capsule Core:
  id "tetra://core"
  version "0.1.0"
  target "linux-x64"
CAPSULE
cat >"$tmp_dir/App.capsule" <<'CAPSULE'
capsule App:
  id "tetra://app"
  version "0.1.0"
  target "linux-x64"
  dependency "tetra://core" "0.1.0"
CAPSULE
./tetra eco verify --target linux-x64 --lock "$tmp_dir/tetra.lock.json" "$tmp_dir/App.capsule" \
  "$tmp_dir/Core.capsule"
go run ./tools/cmd/repo validate-eco-lock --lock "$tmp_dir/tetra.lock.json"
./tetra eco vault add --store "$tmp_dir/vault" --kind source examples/cli/flow/flow_hello.tetra
./tetra eco vault list --store "$tmp_dir/vault"
./tetra eco vault verify --store "$tmp_dir/vault"
go run ./tools/cmd/repo validate-eco-vault --store "$tmp_dir/vault"

echo "== Cross-target build-only smoke =="
./tetra smoke --target linux-x64 --run=false --report "$tmp_dir/linux-smoke.json"
go run ./tools/cmd/repo smoke-report-to-checklist --validate-only --report \
  "$tmp_dir/linux-smoke.json"
./tetra smoke --target macos-x64 --run=false --report "$tmp_dir/macos-smoke.json"
go run ./tools/cmd/repo smoke-report-to-checklist --validate-only --report \
  "$tmp_dir/macos-smoke.json"
./tetra smoke --target windows-x64 --run=false --report "$tmp_dir/windows-smoke.json"
go run ./tools/cmd/repo smoke-report-to-checklist --validate-only --report \
  "$tmp_dir/windows-smoke.json"

echo "v0.5.0 release gate passed"
