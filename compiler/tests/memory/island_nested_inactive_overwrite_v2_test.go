package memory_test

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"tetra_language/compiler"
	"tetra_language/compiler/internal/testkit"
)

func TestIslandNestedInactiveOverwriteV2ProductionBuild(t *testing.T) {
	t.Parallel()
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}
	const source = `enum Zero:
    case empty
    case held(island)
enum One:
    case held(island)
    case empty
func activeZero() -> Int
uses alloc, islands, mem:
    unsafe:
        var value: Zero? = Zero.held(core.island_new(64))
        value = Zero.empty
        value = Zero.empty
        if let inner = value:
            return 0
        return 10
func inactiveZero() -> Int
uses alloc, islands, mem:
    unsafe:
        var value: Zero? = Zero.empty
        value = Zero.empty
        if let inner = value:
            return 0
        return 11
func activeOne() -> Int
uses alloc, islands, mem:
    unsafe:
        var value: One? = One.held(core.island_new(64))
        value = One.empty
        if let inner = value:
            return 0
        return 12
func main() -> Int
uses alloc, islands, mem:
    var index: Int = 0
    while index < __ITERATIONS__:
        if activeZero() != 0:
            return 1
        if inactiveZero() != 0:
            return 2
        if activeOne() != 0:
            return 3
        index = index + 1
    return 0
`
	for _, debug := range []bool{false, true} {
		for _, optimize := range []bool{false, true} {
			t.Run(fmt.Sprintf("debug_%t/optimize_%t", debug, optimize), func(t *testing.T) {
				if testing.Short() && (debug || optimize) {
					t.Skip("one production mode in short tests")
				}
				dir := t.TempDir()
				input, output := filepath.Join(dir, "main.tetra"), filepath.Join(dir, "main")
				iterations, shards := "4100", 1
				if debug {
					// Each debug process retains 2,050 maps, below its 4,096 cap.
					iterations, shards = "1025", 4
				}
				program := strings.ReplaceAll(source, "__ITERATIONS__", iterations)
				if err := os.WriteFile(input, []byte(program), 0o600); err != nil {
					t.Fatal(err)
				}
				_, err := compiler.BuildFileWithStatsOpt(input, output, "linux-x64", compiler.BuildOptions{
					Jobs: 1, MemoryRuntimeV2: true, IslandsDebug: debug, ReleaseOptimize: optimize,
				})
				if err != nil {
					t.Fatal(err)
				}
				for shard := 0; shard < shards; shard++ {
					ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
					got, err := testkit.NativeCombinedOutputContext(ctx, output)
					cancel()
					if err != nil || len(got) != 0 {
						t.Fatalf("native inactive overwrite shard %d: %v\n%s", shard, err, got)
					}
				}
			})
		}
	}
}
