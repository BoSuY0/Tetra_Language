package slot

import (
	"context"
	"os"
	"path/filepath"
	"testing"
)

func TestHashTracksInputsButNotScratch(t *testing.T) {
	dir := t.TempDir()
	if err := os.Mkdir(filepath.Join(dir, ".cache"), 0o700); err != nil {
		t.Fatal(err)
	}
	input := filepath.Join(dir, "input")
	scratch := filepath.Join(dir, ".cache", "output")
	if err := os.WriteFile(input, []byte("one"), 0o600); err != nil {
		t.Fatal(err)
	}
	first, err := Hash(context.Background(), dir, []string{".cache"})
	if err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(scratch, []byte("scratch"), 0o600); err != nil {
		t.Fatal(err)
	}
	second, err := Hash(context.Background(), dir, []string{".cache"})
	if err != nil || first != second {
		t.Fatalf("scratch changed identity: %v", err)
	}
	if err = os.WriteFile(input, []byte("two"), 0o600); err != nil {
		t.Fatal(err)
	}
	third, err := Hash(context.Background(), dir, []string{".cache"})
	if err != nil || first == third {
		t.Fatalf("input did not change identity: %v", err)
	}
}

func TestSafeManifestPaths(t *testing.T) {
	for path, want := range map[string]bool{".cache": true, "a/b": true, "../x": false,
		"/tmp/x": false, "a/../b": false, ".": false, "": false} {
		if got := safe(path); got != want {
			t.Errorf("safe(%q) = %v", path, got)
		}
	}
}

func TestCloneRejectsEscapingSymlink(t *testing.T) {
	root := t.TempDir()
	dest := t.TempDir()
	if err := os.Symlink("../outside", filepath.Join(root, "link")); err != nil {
		t.Fatal(err)
	}
	if err := clone(root, dest, "link"); err == nil {
		t.Fatal("escaping symlink was accepted")
	}
}
