package compose

import (
	"context"
	"os"
	"path/filepath"
	"testing"
)

func write(t *testing.T, root, path, content string) {
	t.Helper()
	name := filepath.Join(root, path)
	if err := os.MkdirAll(filepath.Dir(name), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(name, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestValidateOwnedPaths(t *testing.T) {
	cases := []struct {
		paths []string
		ok    bool
	}{
		{[]string{"a.go", "dir/b.go"}, true},
		{[]string{"../outside"}, false},
		{[]string{"/absolute"}, false},
		{[]string{".git/config"}, false},
		{[]string{".cache/file"}, false},
		{[]string{"a", "a/b"}, false},
		{[]string{"a", "a"}, false},
	}
	for _, tc := range cases {
		_, err := validatePaths(tc.paths, []string{".cache"})
		if (err == nil) != tc.ok {
			t.Fatalf("%v: err %v", tc.paths, err)
		}
	}
}

func TestOverlayUsesOnlyOwnedFiles(t *testing.T) {
	green, own, dest := t.TempDir(), t.TempDir(), t.TempDir()
	for _, root := range []string{green, dest} {
		write(t, root, "keep", "green")
		write(t, root, "replace", "old")
		write(t, root, "delete", "old")
	}
	write(t, own, "replace", "new")
	write(t, own, "new/file", "added")
	write(t, own, "keep", "another agent's edit")
	paths := []string{"delete", "new/file", "replace"}
	if err := (overlay{source: own, paths: paths}).Prepare(context.Background(), dest); err != nil {
		t.Fatal(err)
	}
	if err := compareImages(context.Background(), green, own, dest, paths, nil); err != nil {
		t.Fatal(err)
	}
	if b, err := os.ReadFile(filepath.Join(dest, "keep")); err != nil || string(b) != "green" {
		t.Fatalf("unowned file changed: %q, %v", b, err)
	}
	write(t, dest, "keep", "wrong")
	if err := compareImages(context.Background(), green, own, dest, paths, nil); err == nil {
		t.Fatal("undetected unowned change")
	}
}

func TestOverlayRejectsSymlinkTraversal(t *testing.T) {
	source, dest, outside := t.TempDir(), t.TempDir(), t.TempDir()
	write(t, outside, "victim", "safe")
	if err := os.Symlink(outside, filepath.Join(dest, "link")); err != nil {
		t.Fatal(err)
	}
	write(t, source, "link/victim", "bad")
	if err := copyOwned(source, dest, "link/victim"); err == nil {
		t.Fatal("followed a destination symlink")
	}
	if b, err := os.ReadFile(filepath.Join(outside, "victim")); err != nil || string(b) != "safe" {
		t.Fatalf("outside file changed: %q, %v", b, err)
	}
	if err := os.Symlink("../../outside", filepath.Join(source, "escape")); err != nil {
		t.Fatal(err)
	}
	if err := copyOwned(source, dest, "escape"); err == nil {
		t.Fatal("accepted an escaping symlink")
	}
}
