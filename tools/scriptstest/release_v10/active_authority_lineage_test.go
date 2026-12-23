package release_v10

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"testing"

	"tetra_language/tools/internal/releasefixture"
)

var activeAuthorityManifestPattern = regexp.MustCompile(
	`^v1-authority-manifest\.v([1-9][0-9]*)\.json$`,
)

type activeAuthorityPathRow struct {
	Path string `json:"path"`
}

func assertPathsOutsideActiveAuthority(t *testing.T, paths ...string) {
	t.Helper()
	root := releasefixture.Root(t, "lineage")
	releaseRoot := filepath.Join(root, "docs", "contracts", "release")
	entries, err := os.ReadDir(releaseRoot)
	if err != nil {
		t.Fatalf("read authority directory: %v", err)
	}
	highest := 0
	for _, entry := range entries {
		match := activeAuthorityManifestPattern.FindStringSubmatch(entry.Name())
		if entry.IsDir() || len(match) != 2 {
			continue
		}
		version, parseErr := strconv.Atoi(match[1])
		if parseErr != nil {
			t.Fatalf("parse authority version: %v", parseErr)
		}
		if version > highest {
			highest = version
		}
	}
	if highest == 0 {
		t.Fatal("active authority manifest is absent")
	}
	activeAuthorityManifestPath := filepath.Join(
		releaseRoot,
		fmt.Sprintf("v1-authority-manifest.v%d.json", highest),
	)
	raw, err := os.ReadFile(activeAuthorityManifestPath)
	if err != nil {
		t.Fatalf("read active authority manifest: %v", err)
	}
	var manifest struct {
		Schema          string                   `json:"schema"`
		Active          bool                     `json:"active"`
		ContentRowCount int                      `json:"content_row_count"`
		ContentRows     []activeAuthorityPathRow `json:"content_rows"`
		SourceRowCount  int                      `json:"source_row_count"`
		SourceRows      []activeAuthorityPathRow `json:"source_rows"`
	}
	if err := json.Unmarshal(raw, &manifest); err != nil {
		t.Fatalf("decode active authority manifest: %v", err)
	}
	expectedSchema := fmt.Sprintf("tetra.v1.authority-manifest.v%d", highest)
	if manifest.Schema != expectedSchema || !manifest.Active ||
		manifest.ContentRowCount != len(manifest.ContentRows) ||
		manifest.SourceRowCount != len(manifest.SourceRows) {
		t.Fatalf("active authority manifest identity or row counts differ")
	}
	activePaths := make(map[string]struct{}, len(manifest.ContentRows)+len(manifest.SourceRows))
	for _, row := range append(manifest.ContentRows, manifest.SourceRows...) {
		activePaths[row.Path] = struct{}{}
	}
	for _, path := range paths {
		if _, active := activePaths[path]; active {
			t.Errorf("retired path remains in active authority: %s", path)
		}
	}
}
