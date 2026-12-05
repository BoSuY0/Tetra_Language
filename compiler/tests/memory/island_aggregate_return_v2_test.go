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

func TestIslandAggregateReturnV2ProductionBuild(t *testing.T) {
	t.Parallel()
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}
	for _, source := range []struct{ name, text string }{
		{"fresh-field", `
struct Box:
    owner: island
func create() -> Box
uses alloc, islands, mem:
    unsafe:
        let box: Box = Box(owner: core.island_new(64))
        return box
func main() -> Int
uses alloc, islands, mem:
    unsafe:
        let box: Box = create()
        let bytes: []u8 = core.island_make_u8(box.owner, 1)
        let result: Int = bytes[0]
        drop(box)
        return result
`},
		{"consumed-pair", `
struct Pair:
    first: island
    marker: Int
    second: island
func forward(pair: consume Pair) -> Pair:
    return pair
func main() -> Int
uses alloc, islands, mem:
    unsafe:
        let input: Pair = Pair(first: core.island_new(32), marker: 19,
            second: core.island_new(64))
        let pair: Pair = forward(input)
        let first: []u8 = core.island_make_u8(pair.first, 1)
        let second: []i32 = core.island_make_i32(pair.second, 1)
        let result: Int = first[0] + second[0] + pair.marker - 19
        drop(pair)
        return result
`},
		{"mixed-result", `
struct Bundle:
    bytes: []u8
    owner: island
func create() -> Bundle
uses alloc, islands, mem:
    unsafe:
        let result: Bundle = Bundle(bytes: core.make_u8(3), owner: core.island_new(64))
        return result
func main() -> Int
uses alloc, islands, mem:
    unsafe:
        let bundle: Bundle = create()
        let bytes: []u8 = core.island_make_u8(bundle.owner, 1)
        let result: Int = bundle.bytes[0] + bytes[0]
        drop(bundle)
        return result
`},
		{"nested-sret", `
struct Inner:
    first: island
    marker: Int
    second: island
struct Outer:
    prefix: Int
    inner: Inner
    suffix: Int
func create() -> Outer
uses alloc, islands, mem:
    unsafe:
        let value: Outer = Outer(prefix: 7,
            inner: Inner(first: core.island_new(64), marker: 11,
                second: core.island_new(64)), suffix: 13)
        return value
func relay() -> Outer
uses alloc, islands, mem:
    return create()
func forward(value: consume Outer) -> Outer:
    return value
func main() -> Int
uses alloc, islands, mem:
    unsafe:
        let initial: Outer = relay()
        let value: Outer = forward(initial)
        let first: []u8 = core.island_make_u8(value.inner.first, 1)
        let second: []i32 = core.island_make_i32(value.inner.second, 1)
        let result: Int = first[0] + second[0] + value.prefix + value.inner.marker +
            value.suffix - 31
        drop(value)
        return result
`},
		{"inline-literal", `
struct Box:
    owner: island
func create() -> Box
uses alloc, islands, mem:
    unsafe:
        return Box(owner: core.island_new(64))
func main() -> Int
uses alloc, islands, mem:
    unsafe:
        let box: Box = create()
        let bytes: []u8 = core.island_make_u8(box.owner, 1)
        return bytes[0]
`},
		{"fresh-branches", `
struct Box:
    owner: island
func create(flag: bool) -> Box
uses alloc, islands, mem:
    unsafe:
        if flag:
            let first: Box = Box(owner: core.island_new(32))
            return first
        let second: Box = Box(owner: core.island_new(64))
        return second
func main() -> Int
uses alloc, islands, mem:
    unsafe:
        let first: Box = create(true)
        let second: Box = create(false)
        let a: []u8 = core.island_make_u8(first.owner, 1)
        let b: []u8 = core.island_make_u8(second.owner, 1)
        let result: Int = a[0] + b[0]
        drop(first)
        drop(second)
        return result
`},
		{"budgeted-mixed", `
struct Bundle:
    first: island
    bytes: []u8
    second: island
func create() -> Bundle
uses alloc, islands, mem, budget
budget(4096):
    unsafe:
        let value: Bundle = Bundle(first: core.island_new(64), bytes: core.make_u8(2),
            second: core.island_new(64))
        return value
func main() -> Int
uses alloc, islands, mem, budget
budget(4096):
    unsafe:
        let value: Bundle = create()
        let a: []u8 = core.island_make_u8(value.first, 1)
        let b: []u8 = core.island_make_u8(value.second, 1)
        return value.bytes[0] + a[0] + b[0]
`},
		{"consumed-branches", `
struct Box:
    owner: island
func choose(first: consume Box, second: consume Box, flag: bool) -> Box:
    if flag:
        return first
    return second
func main() -> Int
uses alloc, islands, mem:
    unsafe:
        let a: Box = Box(owner: core.island_new(32))
        let b: Box = Box(owner: core.island_new(64))
        let c: Box = choose(a, b, true)
        let d: Box = Box(owner: core.island_new(64))
        let result: Box = choose(c, d, false)
        let bytes: []u8 = core.island_make_u8(result.owner, 1)
        return bytes[0]
`},
		{"returned-projection", `
struct Box:
    owner: island
struct Outer:
    unused: island
    value: Box
func take(value: consume Outer) -> Box:
    return value.value
func main() -> Int
uses alloc, islands, mem:
    unsafe:
        let input: Outer = Outer(unused: core.island_new(32),
            value: Box(owner: core.island_new(64)))
        let box: Box = take(input)
        let bytes: []u8 = core.island_make_u8(box.owner, 1)
        let result: Int = bytes[0]
        drop(box)
        return result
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
							t.Fatalf("native Island aggregate return: %v, output=%q", err, out)
						}
					})
			}
		}
	}
}
