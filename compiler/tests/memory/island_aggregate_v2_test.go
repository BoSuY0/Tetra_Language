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

func TestIslandAggregateV2ProductionBuild(t *testing.T) {
	t.Parallel()
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}
	for _, source := range []struct{ name, text string }{
		{"nested-forward", `
struct Pair:
    first: island
    second: island
struct Outer:
    count: Int
    pair: Pair
func dispose(pair: consume Pair) -> Int:
    drop(pair)
    return 0
func forward(outer: consume Outer) -> Int:
    return dispose(outer.pair) + outer.count - 7
func main() -> Int
uses alloc, islands, mem:
    unsafe:
        let outer: Outer = Outer(count: 7,
            pair: Pair(first: core.island_new(32), second: core.island_new(64)))
        let bytes: []u8 = core.island_make_u8(outer.pair.first, 1)
        let words: []i32 = core.island_make_i32(outer.pair.second, 1)
        let result: Int = bytes[0] + words[0]
        return forward(outer) + result
`},
		{"heap-first-consume", `
struct Bundle:
    bytes: []u8
    arena: island
func dispose(bundle: consume Bundle) -> Int:
    drop(bundle)
    return 0
func main() -> Int
uses alloc, islands, mem:
    unsafe:
        let bundle: Bundle = Bundle(bytes: core.make_u8(3), arena: core.island_new(64))
        let bytes: []u8 = core.island_make_u8(bundle.arena, 1)
        let result: Int = bytes[0]
        return dispose(bundle) + result
`},
		{"whole-drop", `
struct OwnerBox:
    owner: island
func main() -> Int
uses alloc, islands, mem:
    unsafe:
        let owner: island = core.island_new(64)
        let box: OwnerBox = OwnerBox(owner: owner)
        let bytes: []u8 = core.island_make_u8(box.owner, 1)
        let result: Int = bytes[0]
        drop(box)
        return result
`},
		{"consume-field", `
struct OwnerBox:
    owner: island
func dispose(box: consume OwnerBox) -> Int:
    drop(box.owner)
    return 0
func main() -> Int
uses alloc, islands, mem:
    unsafe:
        let owner: island = core.island_new(64)
        let box: OwnerBox = OwnerBox(owner: owner)
        return dispose(box)
`},
		{"consume-whole", `
struct Pair:
    first: island
    marker: Int
    second: island
func dispose(pair: consume Pair) -> Int:
    let result: Int = pair.marker - 29
    drop(pair)
    return result
func main() -> Int
uses alloc, islands, mem:
    unsafe:
        let pair: Pair = Pair(first: core.island_new(32), marker: 29,
                              second: core.island_new(64))
        return dispose(pair)
`},
		{"consume-cleanup", `
struct OwnerBox:
    owner: island
func dispose(box: consume OwnerBox) -> Int:
    return 0
func main() -> Int
uses alloc, islands, mem:
    unsafe:
        let box: OwnerBox = OwnerBox(owner: core.island_new(64))
        return dispose(box)
`},
		{"mixed-whole-drop", `
struct Bundle:
    arena: island
    bytes: []u8
func main() -> Int
uses alloc, islands, mem:
    unsafe:
        let owner: island = core.island_new(64)
        let heap: []u8 = core.make_u8(3)
        let bundle: Bundle = Bundle(arena: owner, bytes: heap)
        drop(bundle)
        return 0
`},
		{"mixed-consume", `
struct Bundle:
    arena: island
    bytes: []u8
func dispose(bundle: consume Bundle) -> Int:
    drop(bundle)
    return 0
func main() -> Int
uses alloc, islands, mem:
    unsafe:
        let bundle: Bundle = Bundle(arena: core.island_new(64), bytes: core.make_u8(3))
        return dispose(bundle)
`},
	} {
		for _, debug := range []bool{false, true} {
			for _, optimized := range []bool{false, true} {
				t.Run(fmt.Sprintf("%s-debug-%t-opt-%t", source.name, debug, optimized),
					func(t *testing.T) {
						dir := t.TempDir()
						input, output := filepath.Join(dir, "main.tetra"), filepath.Join(dir, "app")
						if err := os.WriteFile(input, []byte(source.text), 0o600); err != nil {
							t.Fatal(err)
						}
						_, err := compiler.BuildFileWithStatsOpt(input, output, "linux-x64",
							compiler.BuildOptions{Jobs: 1, MemoryRuntimeV2: true,
								IslandsDebug: debug, ReleaseOptimize: optimized})
						if err != nil {
							t.Fatal(err)
						}
						ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
						defer cancel()
						out, err := testkit.NativeCombinedOutputContext(ctx, output)
						if err != nil || len(out) != 0 {
							t.Fatalf("native Island aggregate: %v, output=%q", err, out)
						}
					})
			}
		}
	}
}
