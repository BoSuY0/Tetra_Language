package postv04_production

import (
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func containsNormalizedRepresentation(text, want string) bool {
	normalize := func(value string) string {
		value = strings.ReplaceAll(value, "\\\n", " ")
		value = strings.ReplaceAll(value, ">", " > ")
		return strings.Join(strings.Fields(value), " ")
	}
	return strings.Contains(normalize(text), normalize(want))
}

func repoRoot(t *testing.T) string {
	t.Helper()
	_, file, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("runtime.Caller failed")
	}
	return filepath.Clean(filepath.Join(filepath.Dir(file), "..", "..", "..", ".."))
}
