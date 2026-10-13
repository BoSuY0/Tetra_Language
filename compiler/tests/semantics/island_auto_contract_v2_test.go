package compiler_test

import (
	"os"
	"path/filepath"
	"testing"

	"tetra_language/compiler"
	"tetra_language/compiler/internal/testkit"
)

func requireIslandAutoNativeV2(t *testing.T, source string, wantExit int, wantStderr string) {
	t.Helper()
	output := buildIslandAutoForTestV2(t, source)
	testkit.RequireIslandNativeReleaseV2(t, output, wantExit, wantStderr)
}

func requireIslandAutoFatalV2(t *testing.T, source string) {
	t.Helper()
	output := buildIslandAutoForTestV2(t, source)
	testkit.RequireIslandNativeFatalV2(t, output)
}

func buildIslandAutoForTestV2(t *testing.T, source string) string {
	t.Helper()
	dir := t.TempDir()
	input, output := filepath.Join(dir, "main.tetra"), filepath.Join(dir, "program")
	if err := os.WriteFile(input, []byte(source), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := compiler.BuildFileWithStatsOpt(input, output, "linux-x64",
		compiler.BuildOptions{Jobs: 1}); err != nil {
		t.Fatalf("closed Auto Island build: %v", err)
	}
	return output
}
