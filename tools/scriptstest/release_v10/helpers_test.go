package release_v10

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func shellSingleQuote(s string) string {
	return "'" + strings.ReplaceAll(s, "'", "'\\''") + "'"
}

func copyFile(src, dst string, mode os.FileMode) error {
	raw, err := os.ReadFile(src)
	if err != nil {
		return err
	}
	return os.WriteFile(dst, raw, mode)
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

func assertOutputAvoidsRawPathUtilityErrors(t *testing.T, out []byte) {
	t.Helper()
	for _, forbidden := range []string{
		"unbound variable",
		"mkdir:",
		"dirname:",
		"find:",
		"cp:",
		"cat:",
		"sed:",
	} {
		if strings.Contains(string(out), forbidden) {
			t.Fatalf(
				"output should use controlled path hygiene errors, not raw shell utility failures:\n%s",
				out,
			)
		}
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

func readReleaseV10WebSmokeBundle(t *testing.T) string {
	t.Helper()
	root := repoRoot(t)
	paths := []string{
		filepath.Join(root, "scripts", "release", "v1_0", "web-smoke.sh"),
	}
	helperPaths, err := filepath.Glob(
		filepath.Join(root, "scripts", "release", "v1_0", "web-smoke", "*.sh"),
	)
	if err != nil {
		t.Fatalf("glob v1.0 web smoke helpers: %v", err)
	}
	paths = append(paths, helperPaths...)

	var parts []string
	for _, path := range paths {
		raw, err := os.ReadFile(path)
		if err != nil {
			t.Fatalf("read v1.0 web smoke bundle file %s: %v", path, err)
		}
		parts = append(parts, string(raw))
	}
	return strings.Join(parts, "\n")
}

func readReleaseV10GateBundle(t *testing.T) string {
	t.Helper()
	root := repoRoot(t)
	paths := []string{
		filepath.Join(root, "scripts", "release", "v1_0", "gate.sh"),
	}
	helperPaths, err := filepath.Glob(
		filepath.Join(root, "scripts", "release", "v1_0", "gate", "*.sh"),
	)
	if err != nil {
		t.Fatalf("glob v1.0 gate helpers: %v", err)
	}
	paths = append(paths, helperPaths...)

	var parts []string
	for _, path := range paths {
		raw, err := os.ReadFile(path)
		if err != nil {
			t.Fatalf("read v1.0 gate bundle file %s: %v", path, err)
		}
		parts = append(parts, string(raw))
	}
	return strings.Join(parts, "\n")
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
