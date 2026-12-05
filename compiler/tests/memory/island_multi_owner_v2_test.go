package memory_test

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"time"

	compiler "tetra_language/compiler"

	"tetra_language/compiler/internal/testkit"
)

func TestIslandMultipleOwnersV2ProductionBuild(t *testing.T) {
	t.Parallel()
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}
	for _, source := range []struct{ name, text string }{
		{"consume-two", `
func dispose(first: consume island, second: consume island) -> Int:
    drop(second)
    drop(first)
    return 0

func main() -> Int
uses alloc, islands, mem:
    unsafe:
        let first: island = core.island_new(64)
        let second: island = core.island_new(64)
        let bytes: []u8 = core.island_make_u8(first, 2)
        let words: []i32 = core.island_make_i32(second, 2)
        let result: Int = bytes[0] + words[0]
        return dispose(first, second) + result
`},
		{"choose-owner", `
func choose(first: consume island, second: consume island, flag: bool) -> island:
    if flag:
        drop(second)
        return first
    drop(first)
    return second

func run(flag: bool, length: Int) -> Int
uses alloc, islands, mem:
    unsafe:
        let first: island = core.island_new(32)
        let second: island = core.island_new(64)
        let chosen: island = choose(first, second, flag)
        var bytes: []u8 = core.island_make_u8(chosen, length)
        bytes[length - 1] = 17
        let result: Int = bytes[0] + bytes[length - 1] - 17
        drop(chosen)
        return result

func main() -> Int
uses alloc, islands, mem:
    return run(true, 32) + run(false, 64)
`},
		{"heap-and-island", `
func dispose(bytes: consume []u8, owner: consume island) -> Int:
    let result: Int = bytes[0]
    drop(bytes)
    drop(owner)
    return result

func main() -> Int
uses alloc, islands, mem:
    unsafe:
        let owner: island = core.island_new(64)
        let words: []i32 = core.island_make_i32(owner, 2)
        let result: Int = words[0]
        let heap: []u8 = core.make_u8(4)
        return dispose(heap, owner) + result
`},
		{"island-and-heap", `
func dispose(owner: consume island, bytes: consume []u8) -> Int:
    let result: Int = bytes[0]
    drop(owner)
    drop(bytes)
    return result

func main() -> Int
uses alloc, islands, mem:
    unsafe:
        let owner: island = core.island_new(64)
        let heap: []u8 = core.make_u8(4)
        return dispose(owner, heap)
`},
		{"heap-and-island-return", `
func retain(bytes: consume []u8, owner: consume island) -> island:
    drop(bytes)
    return owner

func main() -> Int
uses alloc, islands, mem:
    unsafe:
        let owner: island = core.island_new(64)
        let heap: []u8 = core.make_u8(4)
        let next: island = retain(heap, owner)
        let bytes: []u8 = core.island_make_u8(next, 64)
        let result: Int = bytes[63]
        drop(next)
        return result
`},
		{"forward-two", `
func dispose(first: consume island, second: consume island) -> Int:
    drop(second)
    drop(first)
    return 0

func forward(first: consume island, second: consume island) -> Int:
    return dispose(first, second)

func main() -> Int
uses alloc, islands, mem:
    unsafe:
        let first: island = core.island_new(64)
        let second: island = core.island_new(64)
        return forward(first, second)
`},
	} {
		for _, debug := range []bool{false, true} {
			for _, optimized := range []bool{false, true} {
				name := fmt.Sprintf("%s-debug-%t-opt-%t", source.name, debug, optimized)
				t.Run(name, func(t *testing.T) {
					dir := t.TempDir()
					input, output := filepath.Join(dir, "main.tetra"), filepath.Join(dir, "app")
					if err := os.WriteFile(input, []byte(source.text), 0o600); err != nil {
						t.Fatal(err)
					}
					options := compiler.BuildOptions{Jobs: 1, MemoryRuntimeV2: true,
						IslandsDebug: debug, ReleaseOptimize: optimized}
					_, err := compiler.BuildFileWithStatsOpt(input, output, "linux-x64", options)
					if err != nil {
						t.Fatal(err)
					}
					ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
					defer cancel()
					result, err := testkit.NativeCombinedOutputContext(ctx, output)
					if err != nil || len(result) != 0 {
						t.Fatalf("multiple native Island owners: %v, output=%q", err, result)
					}
				})
			}
		}
	}
}
