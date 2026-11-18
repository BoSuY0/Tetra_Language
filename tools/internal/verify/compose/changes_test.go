package compose

import (
	"context"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"tetra_language/tools/internal/verify/slot"
)

func TestChangedFilesExcludesScratchAndGitMetadata(t *testing.T) {
	old, now := t.TempDir(), t.TempDir()
	write := func(root, path, value string) {
		t.Helper()
		full := filepath.Join(root, path)
		if err := os.MkdirAll(filepath.Dir(full), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte(value), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	for _, root := range []string{old, now} {
		write(root, "same.go", "same")
	}
	write(old, "changed.go", "before")
	write(now, "changed.go", "after")
	write(old, "removed.go", "old")
	write(now, "new.go", "new")
	write(old, ".cache/temporary", "old")
	write(now, ".cache/temporary", "new")
	write(old, ".git/index", "old")
	write(now, ".git/index", "new")
	m := slot.Manifest{Scratch: []string{".cache"}}
	got, err := ChangedFiles(context.Background(), old, now, m)
	want := []string{"changed.go", "new.go", "removed.go"}
	if err != nil || !reflect.DeepEqual(got, want) {
		t.Fatalf("changed=%v error=%v", got, err)
	}
}
