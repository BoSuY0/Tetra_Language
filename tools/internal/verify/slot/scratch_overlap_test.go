package slot

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestScratchRejectsInputOverlap(t *testing.T) {
	for _, tc := range []struct {
		name, path, scratch string
	}{
		{"compiler cache", "compiler/.cache/source.go", "compiler/.cache"},
		{"report directory", "reports/surface-ui-production-audit/required.json",
			"reports/surface-ui-production-audit"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			root, bin := t.TempDir(), t.TempDir()
			git := "#!/bin/sh\nprintf '%s\\0' '" + tc.path + "'\n"
			if err := os.WriteFile(filepath.Join(bin, "git"), []byte(git), 0o700); err != nil {
				t.Fatal(err)
			}
			t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
			_, err := files(root, nil, []string{tc.scratch}, nil)
			if err == nil || !strings.Contains(err.Error(), "overlaps writable scratch") {
				t.Fatalf("overlapping input accepted: %v", err)
			}
		})
	}
}
