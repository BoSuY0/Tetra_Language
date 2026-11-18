//go:build linux

package filehash

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestCacheBindsFullStatIdentityAndDetectsCorruption(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "tool")
	cachePath := filepath.Join(dir, "hashes.json")
	if err := os.WriteFile(path, []byte("first"), 0o700); err != nil {
		t.Fatal(err)
	}
	original, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	first, err := Open(cachePath)
	if err != nil {
		t.Fatal(err)
	}
	want, hit, err := first.Digest(context.Background(), path)
	if err != nil || hit {
		t.Fatalf("initial digest: hit=%t err=%v", hit, err)
	}
	if err := first.Flush(); err != nil {
		t.Fatal(err)
	}
	second, err := Open(cachePath)
	if err != nil {
		t.Fatal(err)
	}
	got, hit, err := second.Digest(context.Background(), path)
	if err != nil || !hit || got != want {
		t.Fatalf("persisted digest: hit=%t err=%v", hit, err)
	}
	if err := os.WriteFile(path, []byte("other"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Chtimes(path, time.Now(), original.ModTime()); err != nil {
		t.Fatal(err)
	}
	got, hit, err = second.Digest(context.Background(), path)
	if err != nil || hit || got == want {
		t.Fatalf("same-size edit with restored mtime: hit=%t err=%v", hit, err)
	}
	if err := os.WriteFile(cachePath, []byte(`{"schema":"invalid"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	third, err := Open(cachePath)
	if err != nil {
		t.Fatal(err)
	}
	_, hit, err = third.Digest(context.Background(), path)
	if err != nil || hit {
		t.Fatalf("corrupt cache was used: hit=%t err=%v", hit, err)
	}
}
