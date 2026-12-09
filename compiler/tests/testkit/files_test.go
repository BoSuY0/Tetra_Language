package testkit

import (
	"os"
	"path/filepath"
	"testing"
)

func TestWriteFilesSharedDirectories(t *testing.T) {
	root := filepath.Join(t.TempDir(), "workspace")
	files := map[string]string{
		"main.tetra":       "entry",
		"test.tetra":       "",
		"lib/a.tetra":      "first",
		"lib/b.tetra":      "second",
		"lib/sub/c.tetra":  "third",
		"lib/sub2/d.tetra": "fourth",
	}
	WriteFiles(t, root, files)
	for path, want := range files {
		got, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(path)))
		if err != nil || string(got) != want {
			t.Fatalf("%s: got %q, %v; want %q", path, got, err, want)
		}
	}
	if err := os.RemoveAll(filepath.Join(root, "lib")); err != nil {
		t.Fatal(err)
	}
	WriteFiles(t, root, map[string]string{"lib/a.tetra": "rewritten"})
	got, err := os.ReadFile(filepath.Join(root, "lib", "a.tetra"))
	if err != nil || string(got) != "rewritten" {
		t.Fatalf("second fixture write: got %q, %v", got, err)
	}
}
