package memory_test

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"tetra_language/compiler"
)

// The loop takes every arm through explicit release, cleanup and a
// whole-value move. A leaked active heap leaf touches over 85 MiB per route; the
// isolated native RSS probe caps the peak at 64 MiB. This is a leak regression,
// not calibrated performance evidence.
func TestIslandMixedConditionalReleaseSoakV2(t *testing.T) {
	t.Parallel()
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}
	const source = `enum Owner:
    case empty
    case held(island, []u8)
    case bytes([]u8)
func fill() -> []u8 uses alloc, mem:
    var bytes: []u8 = make_u8(65536)
    var index: Int = 0
    while index < bytes.len:
        bytes[index] = 17
        index = index + 4096
    return bytes
func create(which: Int) -> Owner uses alloc, islands, mem:
    unsafe:
        if which == 0:
            return Owner.empty
        if which == 1:
            return Owner.held(core.island_new(64), fill())
        return Owner.bytes(fill())
func relay(which: Int) -> Owner uses alloc, islands, mem:
    return create(which)
func explicit(which: Int) -> Int uses alloc, islands, mem:
    let value: Owner = relay(which)
    drop(value)
    return 0
func scope(which: Int) -> Int uses alloc, islands, mem:
    let value: Owner = relay(which)
    match value:
    case Owner.empty:
        return 0
    case Owner.held(arena, bytes):
        return bytes[0] - 17
    case Owner.bytes(bytes):
        return bytes[0] - 17
func copy(which: Int) -> Int uses alloc, islands, mem:
    let value: Owner = relay(which)
    let moved: Owner = value
    drop(moved)
    return 0
func main() -> Int uses alloc, islands, mem:
    var index: Int = 0
    var bad: Int = 0
    while index < 4095:
        bad = bad + explicit(index % 3)
        bad = bad + scope((index + 1) % 3)
        bad = bad + copy((index + 2) % 3)
        index = index + 1
    return bad
`
	for _, debug := range []bool{false, true} {
		for _, optimize := range []bool{false, true} {
			name := fmt.Sprintf("debug_%t/optimize_%t", debug, optimize)
			t.Run(name, func(t *testing.T) {
				dir := t.TempDir()
				input, output := filepath.Join(dir, "main.tetra"), filepath.Join(dir, "main")
				if err := os.WriteFile(input, []byte(source), 0o600); err != nil {
					t.Fatal(err)
				}
				_, err := compiler.BuildFileWithStatsOpt(input, output, "linux-x64", compiler.BuildOptions{
					Jobs: 1, MemoryRuntimeV2: true, IslandsDebug: debug, ReleaseOptimize: optimize,
				})
				if err != nil {
					t.Fatal(err)
				}
				runThrowingAggregateRSSV1(t, name, output)
			})
		}
	}
}
