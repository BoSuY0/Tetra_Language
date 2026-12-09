package postv04

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestReleasePostV04UIProductionRuntimeSmokeScriptRunsExecutableValidator(
	t *testing.T,
) {
	root := repoRoot(t)
	path := filepath.Join(
		root,
		"scripts",
		"release",
		"post_v0_4",
		"ui-production-runtime-linux-x64-smoke.sh",
	)
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read UI production runtime smoke script: %v", err)
	}
	text := string(raw)
	for _, want := range []string{
		("Usage: bash scripts/release/post_v0_4/ui-production-runtime-" +
			"linux-x64-smoke.sh [--report-dir DIR]"),
		`ui-production-runtime-linux-x64.json`,
		`go run ./tools/cmd/repo ui-production-runtime-smoke`,
		`go run ./tools/cmd/repo validate-ui-production-runtime`,
		("go run ./tools/cmd/repo validate-artifact-hashes --write --root \"$" +
			"report_dir\" --out \"$report_dir/artifact-hashes.json\""),
		`go run ./tools/cmd/repo validate-artifact-hashes --manifest "$report_dir/artifact-hashes.json"`,
		`tetra.ui.desktop-runtime.v1`,
	} {
		if !containsNormalizedRepresentation(text, want) {
			t.Fatalf("UI production runtime smoke script missing %q", want)
		}
	}
}

func TestReleasePostV04ScopeDocsAdvertiseUIProductionRuntimeSmokeScript(t *testing.T) {
	root := repoRoot(t)
	path := filepath.Join(
		root,
		"docs",
		"release",
		"production",
		"post_v0_4_linux_x64_memory_parallel_ui_scope.md",
	)
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read post-v0.4 scope docs: %v", err)
	}
	text := string(raw)
	for _, want := range []string{
		`bash scripts/release/post_v0_4/ui-production-runtime-linux-x64-smoke.sh --report-dir <dir>`,
		`go run ./tools/cmd/repo ui-production-runtime-smoke --report <path>`,
		`go run ./tools/cmd/repo validate-ui-production-runtime --report <path>`,
		`go run ./tools/cmd/repo validate-artifact-hashes --manifest <dir>/artifact-hashes.json`,
	} {
		if !strings.Contains(text, want) {
			t.Fatalf("post-v0.4 scope docs missing %q", want)
		}
	}
}
