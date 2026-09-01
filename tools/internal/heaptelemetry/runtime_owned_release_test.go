package heaptelemetry

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	compiler "tetra_language/compiler"
)

func TestLegacyOwnedAllocDropTelemetryRejectsRetiredRawAllocation(t *testing.T) {
	dir := t.TempDir()
	srcPath := filepath.Join(dir, "main.tetra")
	outPath := filepath.Join(dir, "owned-release")
	telemetryDir := filepath.Join(dir, "heap-telemetry")
	src := `
func main() -> Int
uses alloc, capability, mem:
    unsafe:
        let p: ptr = core.alloc_bytes(16)
    return 0
`
	if err := os.WriteFile(srcPath, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	_, err := compiler.BuildFileWithStatsOpt(
		srcPath,
		outPath,
		"linux-x64",
		compiler.BuildOptions{
			Jobs:                     1,
			EmitRuntimeHeapTelemetry: true,
			RuntimeHeapTelemetryDir:  telemetryDir,
			OwnedAllocDropLowering:   true,
		},
	)
	if err == nil || !strings.Contains(err.Error(), "unknown function 'core.alloc_bytes'") {
		t.Fatalf("retired raw allocation rejection = %v", err)
	}
	for _, path := range []string{outPath, telemetryDir} {
		if _, statErr := os.Stat(path); !os.IsNotExist(statErr) {
			t.Fatalf("rejected legacy telemetry build emitted %s: %v", path, statErr)
		}
	}
}
