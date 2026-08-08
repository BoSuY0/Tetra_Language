package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"tetra_language/tools/internal/repohealth"
)

func testConfig(roots []string) scanConfig {
	return scanConfig{
		Limit: 6,
		Roots: roots,
		Extensions: repohealth.ExtensionSet(
			[]string{".go", ".tetra", ".sh", ".mjs", ".js", ".ts"},
		),
		DocsMarkdown: true,
		ExcludeDirs: repohealth.StringSet(
			[]string{".cache", ".tetra_cache", "node_modules", "generated"},
		),
		ExcludePaths: repohealth.NormalizePaths([]string{"docs/assets"}),
	}
}

func mapCounts(counts []directoryCount) map[string]directoryCount {
	out := map[string]directoryCount{}
	for _, count := range counts {
		out[count.Path] = count
	}
	return out
}

func fileName(index int, ext string) string {
	return strings.TrimSuffix(strings.Repeat("x", index+1), "") + ext
}

func testAllowance(count int) baselineAllowance {
	return baselineAllowance{
		Count:         count,
		Owner:         "test",
		Reason:        "test-fixture",
		Added:         "2026-06-20",
		ReviewAfter:   "2999-01-01",
		ExitCondition: "test fixture",
	}
}

func writeFile(t *testing.T, root, rel, content string) {
	t.Helper()
	path := filepath.Join(root, rel)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatalf("mkdir %s: %v", filepath.Dir(path), err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatalf("write %s: %v", rel, err)
	}
}

func writeJSON(t *testing.T, path string, value any) {
	t.Helper()
	raw, err := json.Marshal(value)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, raw, 0o644); err != nil {
		t.Fatal(err)
	}
}
