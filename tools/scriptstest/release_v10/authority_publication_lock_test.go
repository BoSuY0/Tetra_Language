package release_v10

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"
)

const testAuthorityPublicationLockPath = ".workflow/" +
	"tetra-v1-roadmap-ultra-rearchitecture/.authority-publication.v1.lock"

var testAuthorityPublicationLockBytes = []byte("tetra.authority-publication-lock.v1\n")

func ensureTestAuthorityPublicationLock(t *testing.T, root string) {
	t.Helper()
	path := filepath.Join(root, filepath.FromSlash(testAuthorityPublicationLockPath))
	raw, err := os.ReadFile(path)
	if err == nil {
		if !bytes.Equal(raw, testAuthorityPublicationLockBytes) {
			t.Fatalf("authority publication lock bytes differ")
		}
		return
	}
	if !os.IsNotExist(err) {
		t.Fatalf("read authority publication lock: %v", err)
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatalf("create authority publication lock directory: %v", err)
	}
	if err := os.WriteFile(path, testAuthorityPublicationLockBytes, 0o600); err != nil {
		t.Fatalf("create authority publication lock: %v", err)
	}
	t.Cleanup(func() {
		_ = os.Remove(path)
		_ = os.Remove(filepath.Dir(path))
		_ = os.Remove(filepath.Dir(filepath.Dir(path)))
	})
}
