//go:build linux

package trust

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestGeneratorRejectsUnsafeSharedCache(t *testing.T) {
	_, source, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("cannot locate generator script")
	}
	repo := filepath.Clean(filepath.Join(filepath.Dir(source), "../../../.."))
	script, err := os.ReadFile(filepath.Join(repo, "scripts/dev",
		"generate-runtime-object-trust-standalone-static-v2.sh"))
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name, cache, message string
	}{
		{"relative", "relative", "existing absolute directory"},
		{"outside", "/usr/bin", "must stay inside the repository cache"},
		{"escaping-symlink", "link", "must stay inside the repository cache"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			root := t.TempDir()
			for _, dir := range []string{"scripts/dev", ".cache"} {
				if err := os.MkdirAll(filepath.Join(root, dir), 0o700); err != nil {
					t.Fatal(err)
				}
			}
			for _, name := range []string{"go.work", "go.work.sum"} {
				if err := os.WriteFile(filepath.Join(root, name), nil, 0o600); err != nil {
					t.Fatal(err)
				}
			}
			path := filepath.Join(root, "scripts/dev/generate-runtime-object-trust-standalone-static-v2.sh")
			if err := os.WriteFile(path, script, 0o700); err != nil {
				t.Fatal(err)
			}
			cache := tc.cache
			if cache == "link" {
				cache = filepath.Join(root, ".cache", "link")
				if err := os.Symlink("/usr/bin", cache); err != nil {
					t.Fatal(err)
				}
			}
			cmd := exec.Command("/bin/bash", path, "--preflight-only")
			cmd.Env = []string{"TETRA_STANDALONE_STATIC_V2_GOCACHE=" + cache}
			out, err := cmd.CombinedOutput()
			if err == nil || !strings.Contains(string(out), tc.message) {
				t.Fatalf("unsafe cache %q: error=%v output=%s", cache, err, out)
			}
		})
	}
}
