package memory_test

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	compiler "tetra_language/compiler"
	"tetra_language/compiler/tests/testkit"
)

// Keep the corpus's raw function unchanged. This isolates its memory proof
// from the separate, unproved async declaration in the same corpus program.
func TestIslandRawAllocatorResidueV10Control(t *testing.T) {
	t.Parallel()
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}
	path := filepath.Join(
		"..",
		"..",
		"..",
		"examples",
		"cli",
		"flow",
		"flow_grammar_surface_smoke.tetra",
	)
	bytes, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	source := string(bytes)
	start, end := strings.Index(source, "func raw_roundtrip("), strings.Index(source, "func main(")
	if start < 0 || end <= start {
		t.Fatal("corpus no longer has its raw roundtrip function")
	}
	source = source[start:end] + `func main() -> Int
uses alloc, capability, mem:
    let value: Int = catch raw_roundtrip(42):
    case raw.AllocateError.invalid_layout:
        1
    case raw.AllocateError.resource_exhausted:
        2
    case raw.AllocateError.os_error(detail):
        3
    return value - 42
`
	dir := t.TempDir()
	input, output := filepath.Join(dir, "main.tetra"), filepath.Join(dir, "program")
	if err := os.WriteFile(input, []byte(source), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := compiler.BuildFileWithStatsOpt(input, output, "linux-x64",
		compiler.BuildOptions{MemoryRuntimeV2: true, Jobs: 1}); err != nil {
		t.Fatal(err)
	}
	testkit.RequireGlobalOwnedNativeReleaseV7(t, output, 0, 1)
}
