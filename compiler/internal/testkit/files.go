package testkit

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

func RepoRoot(t testing.TB) string {
	t.Helper()
	_, file, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("resolve testkit caller")
	}
	return filepath.Clean(filepath.Join(filepath.Dir(file), "..", "..", ".."))
}

func RepoPath(t testing.TB, parts ...string) string {
	t.Helper()
	segments := append([]string{RepoRoot(t)}, parts...)
	return filepath.Join(segments...)
}

func WriteFiles(t testing.TB, root string, files map[string]string) {
	t.Helper()
	for rel, body := range files {
		path := filepath.Join(root, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatalf("mkdir %s: %v", filepath.Dir(path), err)
		}
		if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
			t.Fatalf("write %s: %v", path, err)
		}
	}
}

func RunBinary(t testing.TB, path string) (string, int) {
	t.Helper()
	stdout, stderr, exitCode, err := runBinaryProcess(path)
	if err != nil {
		t.Fatalf("run binary failed: %v stderr=%s", err, stderr)
	}
	return stdout, exitCode
}

func RunBinaryCombined(t testing.TB, path string) (string, int) {
	t.Helper()
	stdout, stderr, exitCode, err := runBinaryProcess(path)
	if err != nil {
		t.Fatalf("run binary failed: %v stderr=%s", err, stderr)
	}
	return stdout + stderr, exitCode
}
