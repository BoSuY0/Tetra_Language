package main

import (
	"path/filepath"
	"strings"
	"testing"
)

func TestScanCountsActiveFilesAndIgnoresGenerated(t *testing.T) {
	dir := t.TempDir()
	for i := 0; i < 7; i++ {
		writeFile(
			t,
			dir,
			filepath.Join("compiler", "internal", "semantics", fileName(i, ".go")),
			"package semantics\n",
		)
		writeFile(t, dir, filepath.Join("docs", "audits", fileName(i, ".md")), "# audit\n")
		writeFile(t, dir, filepath.Join("docs", "generated", fileName(i, ".md")), "# generated\n")
	}
	writeFile(t, dir, filepath.Join("compiler", "internal", "semantics", "README.md"), "# nav\n")
	writeFile(t, dir, filepath.Join("examples", ".tetra_cache", "cached.tetra"), "cached\n")

	counts, err := scanDirectories(dir, testConfig([]string{"compiler", "docs", "examples"}))
	if err != nil {
		t.Fatalf("scanDirectories: %v", err)
	}

	byDir := mapCounts(counts)
	if got := byDir["compiler/internal/semantics"].Count; got != 7 {
		t.Fatalf("compiler/internal/semantics count = %d, want 7", got)
	}
	if got := byDir["docs/audits"].Count; got != 7 {
		t.Fatalf("docs/audits count = %d, want 7", got)
	}
	if _, ok := byDir["docs/generated"]; ok {
		t.Fatalf("docs/generated should be excluded")
	}
	if _, ok := byDir["examples/.tetra_cache"]; ok {
		t.Fatalf(".tetra_cache should be excluded")
	}
}

func TestScanIgnoresOptInCustomBuildTags(t *testing.T) {
	dir := t.TempDir()
	for i := 0; i < 6; i++ {
		writeFile(
			t,
			dir,
			filepath.Join("tools", "cmd", "surface-runtime-smoke", fileName(i, ".go")),
			"package main\n",
		)
	}
	writeFile(
		t,
		dir,
		filepath.Join("tools", "cmd", "surface-runtime-smoke", "linux.go"),
		"//go:build linux\n\npackage main\n",
	)
	writeFile(
		t,
		dir,
		filepath.Join("tools", "cmd", "surface-runtime-smoke", "guest.go"),
		"//go:build linux && guestviewer\n\npackage main\n",
	)

	counts, err := scanDirectories(dir, testConfig([]string{"tools"}))
	if err != nil {
		t.Fatalf("scanDirectories: %v", err)
	}

	byDir := mapCounts(counts)
	if got := byDir["tools/cmd/surface-runtime-smoke"].Count; got != 7 {
		t.Fatalf("surface-runtime-smoke count = %d, want 7 active default/platform files", got)
	}
	if strings.Contains(
		strings.Join(byDir["tools/cmd/surface-runtime-smoke"].Files, "\n"),
		"guest.go",
	) {
		t.Fatalf("custom guestviewer build-tagged file should not be counted")
	}
}
