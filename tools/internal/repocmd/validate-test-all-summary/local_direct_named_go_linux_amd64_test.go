package command

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"

	"golang.org/x/sys/unix"
)

func TestLocalRetainedLeafRequiresSingleLink(t *testing.T) {
	store := t.TempDir()
	if err := os.Chmod(store, 0o700); err != nil {
		t.Fatal(err)
	}
	want := []byte("retained stream\n")
	name := directNamedGoStdoutName
	path := filepath.Join(store, name)
	if err := os.WriteFile(path, want, 0o400); err != nil {
		t.Fatal(err)
	}
	dir, err := openLocalDirectNamedGoDir(unix.AT_FDCWD, store, true)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = unix.Close(dir) })
	if got, err := readLocalDirectNamedGoSealedLeaf(dir, name, int64(len(want))); err != nil ||
		!bytes.Equal(got, want) {
		t.Fatalf("sealed original read = %q, %v", got, err)
	}
	if err := os.Link(path, filepath.Join(store, "duplicate")); err != nil {
		t.Fatal(err)
	}
	if _, err := readLocalDirectNamedGoSealedLeaf(dir, name, int64(len(want))); err == nil {
		t.Fatal("the read accepted an original with two directory entries")
	}
}
