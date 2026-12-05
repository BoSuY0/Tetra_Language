package memory_test

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"

	compiler "tetra_language/compiler"
	"tetra_language/compiler/internal/testkit"
)

const scopedIslandCalleeExitNativeV12 = `func exercise() -> Int
uses alloc, islands, mem:
    island(64) as isl:
        var bytes: []u8 = core.island_make_u8(isl, 1)
        bytes[0] = 7
        if bytes[0] == 7:
            return 42
    return 1

func main() -> Int
uses alloc, islands, mem:
    var iteration: Int = 0
    while iteration < 1000:
        if exercise() != 42:
            return 90
        iteration = iteration + 1
    return 0
`

func TestScopedIslandCalleeEarlyReturnNativeV12(t *testing.T) {
	t.Parallel()
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}
	for _, lane := range []struct {
		name     string
		explicit bool
		policy   string
	}{
		{name: "default", policy: "auto"},
		{name: "explicit-v2", explicit: true, policy: "v2"},
	} {
		t.Run(lane.name, func(t *testing.T) {
			dir := t.TempDir()
			input := filepath.Join(dir, "main.tetra")
			binary := filepath.Join(dir, "program")
			if err := os.WriteFile(
				input,
				[]byte(scopedIslandCalleeExitNativeV12),
				0o600,
			); err != nil {
				t.Fatal(err)
			}
			stats, err := compiler.BuildFileWithStatsOpt(
				input,
				binary,
				"linux-x64",
				compiler.BuildOptions{Jobs: 1, MemoryRuntimeV2: lane.explicit},
			)
			if err != nil {
				t.Fatal(err)
			}
			if stats == nil || stats.MemoryRuntimeSelection == nil ||
				stats.MemoryRuntimeSelection.RequestedPolicy != lane.policy ||
				stats.MemoryRuntimeSelection.SelectedRoute != "v2" {
				t.Fatalf("runtime selection = %#v", stats)
			}
			testkit.RequireIslandNativeReleaseV2(t, binary, 0, "")
		})
	}
}
