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

func TestIslandCapabilityV2ProductionBuild(t *testing.T) {
	t.Parallel()
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}
	for _, source := range []struct{ name, text string }{
		{"alias-scope-cleanup", `
func main() -> Int
uses alloc, islands, mem:
    unsafe:
        let owner: island = core.island_new(64)
        let alias: island = owner
        let bytes: []u8 = core.island_make_u8(alias, 1)
        return bytes[0]
`},
		{"alias-return", `
func forward(owner: consume island) -> island:
    let alias: island = owner
    return alias

func main() -> Int
uses alloc, islands, mem:
    unsafe:
        let original: island = core.island_new(64)
        let next: island = forward(original)
        let bytes: []u8 = core.island_make_u8(next, 1)
        let result: Int = bytes[0]
        drop(next)
        return result
`},
		{"local-alias", `
func main() -> Int
uses alloc, islands, mem:
    unsafe:
        let owner: island = core.island_new(64)
        let alias: island = owner
        let bytes: []u8 = core.island_make_u8(alias, 1)
        let result: Int = bytes[0]
        drop(alias)
        return result
`},
		{"alias-chain-drop-original", `
func main() -> Int
uses alloc, islands, mem:
    unsafe:
        let owner: island = core.island_new(64)
        let first: island = owner
        let second: island = first
        let bytes: []u8 = core.island_make_u8(second, 1)
        let result: Int = bytes[0]
        drop(owner)
        return result
`},
		{"alias-consume", `
func dispose(owner: consume island) -> Int:
    drop(owner)
    return 0

func main() -> Int
uses alloc, islands, mem:
    unsafe:
        let owner: island = core.island_new(64)
        let alias: island = owner
        return dispose(alias)
`},
		{"alias-reset", `
func main() -> Int
uses alloc, islands, mem:
    unsafe:
        let owner: island = core.island_new(64)
        let alias: island = owner
        let next: island = core.island_reset(alias)
        let bytes: []u8 = core.island_make_u8(next, 1)
        let result: Int = bytes[0]
        drop(next)
        return result
`},
		{"field-alias", `
struct OwnerBox:
    owner: island

func main() -> Int
uses alloc, islands, mem:
    unsafe:
        let owner: island = core.island_new(64)
        let box: OwnerBox = OwnerBox(owner: owner)
        let bytes: []u8 = core.island_make_u8(box.owner, 1)
        let result: Int = bytes[0]
        drop(box.owner)
        return result
`},
		{"nested-field-alias", `
struct OwnerBox:
    owner: island

struct Outer:
    inner: OwnerBox

func main() -> Int
uses alloc, islands, mem:
    unsafe:
        let owner: island = core.island_new(64)
        let box: Outer = Outer(inner: OwnerBox(owner: owner))
        var words: []i32 = core.island_make_i32(box.inner.owner, 2)
        words[1] = 19
        let result: Int = words[1] - 19
        drop(box.inner.owner)
        return result
`},
		{"copied-field-alias", `
struct OwnerBox:
    owner: island

func main() -> Int
uses alloc, islands, mem:
    unsafe:
        let owner: island = core.island_new(64)
        let box: OwnerBox = OwnerBox(owner: owner)
        let alias: OwnerBox = box
        let bytes: []u8 = core.island_make_u8(alias.owner, 1)
        let result: Int = bytes[0]
        drop(alias.owner)
        return result
`},
		{"inline-field-owner", `
struct OwnerBox:
    owner: island

func main() -> Int
uses alloc, islands, mem:
    unsafe:
        let box: OwnerBox = OwnerBox(owner: core.island_new(64))
        let bytes: []u8 = core.island_make_u8(box.owner, 1)
        let result: Int = bytes[0]
        drop(box.owner)
        return result
`},
		{"budget-and-aggregate", `
struct Pair:
    first: []u8
    second: []i32

func pack() -> Pair
uses alloc, mem:
    return Pair(first: core.make_u8(4), second: core.make_i32(4))

func main() -> Int
uses alloc, islands, mem, budget
budget(4096):
    unsafe:
        let owner: island = core.island_new(64)
        let words: []i32 = core.island_make_i32(owner, 2)
        let pair: Pair = pack()
        let result: Int = words[0] + pair.second[0]
        drop(pair)
        drop(owner)
        return result
`},
		{"loop-cleanup", `
func main() -> Int
uses alloc, islands, mem:
    var total: Int = 0
    for index in 0..<5:
        unsafe:
            let owner: island = core.island_new(64)
            if index == 1:
                continue
            if index == 3:
                break
            let words: []i32 = core.island_make_i32(owner, 1)
            total = total + words[0] + 1
    return total - 2
`},
		{"reset-after-borrow", `
func main() -> Int
uses alloc, islands, mem:
    unsafe:
        let owner: island = core.island_new(64)
        var result: Int = 0
        if true:
            var first: []u8 = core.island_make_u8(owner, 1)
            first[0] = 7
            result = first[0]
        let next: island = core.island_reset(owner)
        let second: []u8 = core.island_make_u8(next, 1)
        let zero: Int = second[0]
        drop(next)
        return zero + result - 7
`},
		{"pure-consume", `
func dispose(owner: consume island) -> Int:
    drop(owner)
    return 0

func main() -> Int
uses alloc, islands, mem:
    unsafe:
        let owner: island = core.island_new(64)
        let words: []u16 = core.island_make_u16(owner, 2)
        let result: Int = words[0]
        return dispose(owner) + result
`},
		{"fresh-and-pure-pass", `
func create() -> island
uses alloc, islands, mem, budget
budget(1024):
    unsafe:
        let unused: island = core.island_new(32)
        return core.island_new(64)

func pass(owner: consume island) -> island:
    return owner

func main() -> Int
uses alloc, islands, mem, budget
budget(4096):
    unsafe:
        let owner: island = create()
        let same: island = pass(owner)
        let words: []i32 = core.island_make_i32(same, 2)
        let result: Int = words[0]
        drop(same)
        return result
`},
		{"affine-return", `
func advance(owner: consume island, flag: bool) -> island
uses islands, mem, budget
budget(1024):
    if flag:
        unsafe:
            return core.island_reset(owner)
    return owner

func main() -> Int
uses alloc, islands, mem, budget
budget(4096):
    unsafe:
        let owner: island = core.island_new(64)
        let next: island = advance(owner, true)
        let same: island = advance(next, false)
        var words: []i32 = core.island_make_i32(same, 2)
        words[1] = 42
        let result: Int = words[0] + words[1] - 42
        drop(same)
        return result
`},
		{"scoped-borrow", `
func make_flags(owner: island) -> borrow []bool
uses alloc, islands, mem:
    return core.island_make_bool(owner, 2)

func main() -> Int
uses alloc, islands, mem:
    var result: Int = 0
    for index in 0..<3:
        island(64) as owner:
            var flags: []bool = make_flags(owner)
            flags[1] = true
            if flags[1]:
                result = result + 1
    return result - 3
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
						t.Fatalf("native Island source: %v, output=%q", err, result)
					}
				})
			}
		}
	}
}

func TestIslandCapabilityV2ImportedBuild(t *testing.T) {
	t.Parallel()
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}
	dir := t.TempDir()
	input := filepath.Join(dir, "main.tetra")
	library := filepath.Join(dir, "lib", "pool.tetra")
	if err := os.MkdirAll(filepath.Dir(library), 0o700); err != nil {
		t.Fatal(err)
	}
	for path, source := range map[string]string{
		input: `module main
import lib.pool as pool

func main() -> Int
uses alloc, islands, mem:
    let owner: island = pool.create()
    let next: island = pool.advance(owner)
    let bytes: []u8 = pool.make_bytes(next)
    let result: Int = bytes[0]
    return pool.dispose(next) + result
`,
		library: `module lib.pool

func create() -> island
uses alloc, islands, mem:
    unsafe:
        return core.island_new(64)

func advance(owner: consume island) -> island
uses islands, mem:
    unsafe:
        return core.island_reset(owner)

func make_bytes(owner: island) -> borrow []u8
uses alloc, islands, mem:
    return core.island_make_u8(owner, 2)

func dispose(owner: consume island) -> Int:
    drop(owner)
    return 0
`,
	} {
		if err := os.WriteFile(path, []byte(source), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	for _, optimized := range []bool{false, true} {
		t.Run(fmt.Sprintf("optimized-%t", optimized), func(t *testing.T) {
			output := filepath.Join(t.TempDir(), "app")
			options := compiler.BuildOptions{Jobs: 1, MemoryRuntimeV2: true, ReleaseOptimize: optimized}
			_, err := compiler.BuildFileWithStatsOpt(input, output, "linux-x64", options)
			if err != nil {
				t.Fatal(err)
			}
			ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
			defer cancel()
			if result, err := testkit.NativeCombinedOutputContext(ctx, output); err != nil ||
				len(result) != 0 {
				t.Fatalf("imported native Island source: %v, output=%q", err, result)
			}
		})
	}
}
