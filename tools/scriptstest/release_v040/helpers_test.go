package release_v040

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func copyFile(src, dst string, mode os.FileMode) error {
	raw, err := os.ReadFile(src)
	if err != nil {
		return err
	}
	return os.WriteFile(dst, raw, mode)
}

func copyReleaseV040GateScripts(t *testing.T, root string) {
	t.Helper()
	dstDir := filepath.Join(root, "scripts", "release", "v0_4_0")
	for _, name := range []string{"gate.sh", "helpers.sh"} {
		if err := copyFile(
			filepath.Join(repoRoot(t), "scripts", "release", "v0_4_0", name),
			filepath.Join(dstDir, name),
			0o755,
		); err != nil {
			t.Fatal(err)
		}
	}
}

func assertLegacyFileRemoved(t *testing.T, rel, mustUse string) {
	t.Helper()
	if _, err := os.Stat(filepath.Join(repoRoot(t), filepath.FromSlash(rel))); err == nil {
		t.Fatalf("%s must be removed; use %s", rel, mustUse)
	} else if !os.IsNotExist(err) {
		t.Fatalf("stat %s: %v", rel, err)
	}
}

func assertNoLegacyMention(t *testing.T, text, legacy, where string) {
	t.Helper()
	if strings.Contains(text, legacy) {
		t.Fatalf("%s must not advertise removed root-level wrapper %s", where, legacy)
	}
}

func repoRoot(t *testing.T) string {
	t.Helper()
	_, file, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("runtime.Caller failed")
	}
	return filepath.Clean(filepath.Join(filepath.Dir(file), "..", "..", ".."))
}

func physicalLineCount(text string) int {
	if text == "" {
		return 0
	}
	lines := strings.Count(text, "\n")
	if !strings.HasSuffix(text, "\n") {
		lines++
	}
	return lines
}
