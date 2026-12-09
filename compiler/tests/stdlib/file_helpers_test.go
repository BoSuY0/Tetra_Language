package stdlib_test

import (
	"bytes"
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"tetra_language/compiler"
	"tetra_language/compiler/tests/testkit"
)

func TestNativeBufferedIO(t *testing.T) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("the file fixture uses the Linux x86-64 ABI")
	}
	path := buildOwnedIOFixture(t, "buffered_io.tetra")
	runFrom(t, t.TempDir(), path, 0, "")
}

func TestNativeFileHelpers(t *testing.T) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("the file fixture uses the Linux x86-64 ABI")
	}
	path := buildOwnedIOFixture(t, "file_helpers.tetra")
	dir := t.TempDir()
	data := make([]byte, 131077)
	for i := range data {
		data[i] = byte(i * 29)
	}
	for name, contents := range map[string][]byte{
		"src": data, "dst": make([]byte, len(data)+32), "sentinel": []byte("keep"),
		"text": []byte("☀\n"), "bad": {0xf0, 0x9f},
	} {
		if err := os.WriteFile(filepath.Join(dir, name), contents, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Link(filepath.Join(dir, "src"), filepath.Join(dir, "hard")); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("sentinel", filepath.Join(dir, "link")); err != nil {
		t.Fatal(err)
	}
	runFrom(t, dir, path, 0, "")
	for _, name := range []string{"src", "dst", "hard"} {
		content, err := os.ReadFile(filepath.Join(dir, name))
		if err != nil || !bytes.Equal(content, data) {
			t.Fatalf("%s data was changed or truncated: %v", name, err)
		}
	}
	sentinel, err := os.ReadFile(filepath.Join(dir, "sentinel"))
	if err != nil || string(sentinel) != "keep" {
		t.Fatalf("the symlink target was changed: %v", err)
	}
}

func buildOwnedIOFixture(t *testing.T, name string) string {
	t.Helper()
	entry := testkit.RepoPath(t, "examples", "cli", "stdlib", name)
	out := filepath.Join(t.TempDir(), "fixture")
	options := compiler.BuildOptions{Jobs: 1, MemoryRuntimeV2: true}
	if _, err := compiler.BuildFileWithStatsOpt(entry, out, "linux-x64", options); err != nil {
		t.Fatal(err)
	}
	return out
}
