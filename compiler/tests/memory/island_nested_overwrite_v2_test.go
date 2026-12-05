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

func TestIslandNestedNoneOverwriteV2ProductionBuild(t *testing.T) {
	t.Parallel()
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}
	const source = `enum Inner:
    case empty
    case held(island)
func active() -> Int
uses alloc, islands, mem:
    unsafe:
        var value: Inner? = Inner.held(core.island_new(64))
        value = none
        value = none
        if let inner = value:
            return 10
        return 0
func inactive() -> Int
uses alloc, islands, mem:
    unsafe:
        var value: Inner? = Inner.empty
        value = none
        if let inner = value:
            return 11
        return 0
func main() -> Int
uses alloc, islands, mem:
    var index: Int = 0
    while index < __ITERATIONS__:
        if active() != 0:
            return 1
        if inactive() != 0:
            return 2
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
				iterations := "4100"
				shards := 1
				if debug {
					// Debug drops retain mappings. Four fresh processes run all
					// 4,100 iterations below the fixed 4,096-per-process cap.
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
						t.Fatalf("native nested none overwrite shard %d: %v\n%s", shard, err, got)
					}
				}
			})
		}
	}
}
