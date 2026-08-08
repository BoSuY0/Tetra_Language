package testallharness

import (
	"os"
	"path/filepath"
	"testing"
)

func writeReleaseFixtureScripts(t *testing.T, root string) {
	t.Helper()
	if err := os.WriteFile(
		filepath.Join(root, "scripts", "release", "v1_0", "wasi-smoke.sh"),
		shellScript(
			"#!/usr/bin/env bash",
			"set -euo pipefail",
			`report=""`,
			`while [[ $# -gt 0 ]]; do`,
			`  case "$1" in`,
			`    --report) report="$2"; shift 2 ;;`,
			`    *) shift ;;`,
			`  esac`,
			`done`,
			`mkdir -p "$(dirname "$report")"`,
			`printf '{"status":"pass","cases":[]}
' >"$report"`,
		),
		0o755,
	); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(
		filepath.Join(root, "scripts", "release", "v1_0", "web-smoke.sh"),
		shellScript(
			"#!/usr/bin/env bash",
			"set -euo pipefail",
			`report=""`,
			`while [[ $# -gt 0 ]]; do`,
			`  case "$1" in`,
			`    --report) report="$2"; shift 2 ;;`,
			`    *) shift ;;`,
			`  esac`,
			`done`,
			`if [[ "${TETRA_FAKE_SKIP_WEB_UI_SMOKE_REPORT:-}" == "1" ]]; then`,
			`  exit 0`,
			`fi`,
			`mkdir -p "$(dirname "$report")"`,
			`printf '{"status":"pass","ui_schema":"tetra.ui.bundle.v1","cases":[]}
' >"$report"`,
		),
		0o755,
	); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(
		filepath.Join(root, "scripts", "release", "v1_0", "api-diff.sh"),
		shellScript(
			"#!/usr/bin/env bash",
			"set -euo pipefail",
			`report_dir=""`,
			`while [[ $# -gt 0 ]]; do`,
			`  case "$1" in`,
			`    --report-dir) report_dir="$2"; shift 2 ;;`,
			`    *) shift ;;`,
			`  esac`,
			`done`,
			`mkdir -p "$report_dir"`,
			`cat >"$report_dir/api-diff.json" <<'JSON'`,
			`{"review":{"status":"clean"},"diff":{"added":[],"removed":[],"changed":[]}}`,
			`JSON`,
		),
		0o755,
	); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(
		filepath.Join(root, "scripts", "release", "post_v0_4", "memory-100-prod-stable-gate.sh"),
		shellScript(
			"#!/usr/bin/env bash",
			"set -euo pipefail",
			`report_dir=""`,
			`while [[ $# -gt 0 ]]; do`,
			`  case "$1" in`,
			`    --report-dir) report_dir="$2"; shift 2 ;;`,
			`    *) shift ;;`,
			`  esac`,
			`done`,
			`mkdir -p -- "$report_dir"`,
			`cat >"$report_dir/memory-100-prod-stable-manifest.json" <<'JSON'`,
			`{"schema":"tetra.memory-100.prod-stable.v1","status":"pass"}`,
			`JSON`,
			`cat >"$report_dir/artifact-hashes.json" <<'JSON'`,
			`{"schema":"tetra.artifact-hashes.v1","artifacts":[]}`,
			`JSON`,
		),
		0o755,
	); err != nil {
		t.Fatal(err)
	}
}
