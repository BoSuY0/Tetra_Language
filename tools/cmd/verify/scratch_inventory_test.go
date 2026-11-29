package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestScratchInventoryRecordsFilesWithoutFollowingLinks(t *testing.T) {
	image, run := t.TempDir(), t.TempDir()
	scratch := filepath.Join(image, "scratch")
	if err := os.MkdirAll(filepath.Join(scratch, "nested"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(scratch, "nested", "result"),
		[]byte("test"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("/outside", filepath.Join(scratch, "link")); err != nil {
		t.Fatal(err)
	}
	if _, err := recordScratchFiles(image, run, []string{"scratch"}); err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(filepath.Join(run, "scratch-files.jsonl"))
	if err != nil || !strings.Contains(string(raw), `"path":"scratch/nested/result"`) ||
		!strings.Contains(string(raw), `"path":"scratch/link"`) ||
		strings.Contains(string(raw), "/outside") {
		t.Fatalf("inventory=%s error=%v", raw, err)
	}
}
