package memory_test

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"time"

	"tetra_language/compiler"
	"tetra_language/compiler/internal/testkit"
)

func TestIslandNestedResultV2ProductionBuild(t *testing.T) {
	t.Parallel()
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}
	for _, test := range []struct {
		name, types, result, create string
	}{
		{"optional-enum", "enum Inner:\n    case empty\n    case held(island)\n",
			"Inner?", `if which == 0:
            return none
        if which == 1:
            return Inner.empty
        return Inner.held(core.island_new(64))`},
		{"enum-optional", "enum Outer:\n    case empty\n    case held(island?)\n",
			"Outer", `if which == 0:
            return Outer.empty
        if which == 1:
            return Outer.held(none)
        return Outer.held(core.island_new(64))`},
		{
			"mixed-optional-enum",
			"enum Inner:\n    case empty\n    case held(island, []u8)\n    case bytes([]u8)\n",
			"Inner?",
			`if which == 0:
            return none
        if which == 1:
            return Inner.empty
        if which == 2:
            return Inner.held(core.island_new(64), fill())
        return Inner.bytes(fill())`,
		},
		{"deep-shared-slot", `enum Inner:
    case empty
    case first(island)
    case second(island)
    case number(Int)
struct Wrap:
    marker: Int
    inner: Inner?
enum Outer:
    case empty
    case packed(Wrap, island)
`, "Outer?", `if which == 0:
            return none
        if which == 1:
            return Outer.empty
        if which == 2:
            return Outer.packed(Wrap(marker: 7, inner: none), core.island_new(64))
        if which == 3:
            return Outer.packed(Wrap(marker: 7, inner: Inner.empty), core.island_new(64))
        if which == 4:
            return Outer.packed(Wrap(marker: 7,
                inner: Inner.first(core.island_new(64))), core.island_new(64))
        if which == 5:
            return Outer.packed(Wrap(marker: 7,
                inner: Inner.second(core.island_new(64))), core.island_new(64))
        return Outer.packed(Wrap(marker: 7,
            inner: Inner.number(123456)), core.island_new(64))`},
	} {
		for _, debug := range []bool{false, true} {
			for _, optimize := range []bool{false, true} {
				t.Run(fmt.Sprintf("%s/debug_%t/optimize_%t", test.name, debug, optimize), func(t *testing.T) {
					iterations := "256"
					arms := "3"
					if test.name == "mixed-optional-enum" {
						iterations = "4095"
						arms = "4"
					}
					if test.name == "deep-shared-slot" {
						arms = "7"
					}
					source := test.types + `enum Failure:
    case failed
func fill() -> []u8 uses alloc, mem:
    var bytes: []u8 = make_u8(65536)
    var index: Int = 0
    while index < bytes.len:
        bytes[index] = 17
        index = index + 4096
    return bytes
func create(which: Int) -> ` + test.result + `
uses alloc, islands, mem:
    unsafe:
        ` + test.create + `
func relay(which: Int) -> ` + test.result + `
uses alloc, islands, mem:
    return create(which)
func step(which: Int) -> Int
uses alloc, islands, mem:
    let value: ` + test.result + ` = relay(which)
    drop(value)
    return 0
func propagate(which: Int) -> Int throws Failure
uses alloc, islands, mem:
    let value: ` + test.result + ` = relay(which)
    throw Failure.failed
func main() -> Int
uses alloc, islands, mem:
    var index: Int = 0
    var result: Int = 0
    while index < ` + iterations + `:
        result = result + step(index % ` + arms + `)
        let failed: Int = catch propagate(index % ` + arms + `):
        case Failure.failed:
            7
        result = result + failed - 7
        index = index + 1
    return result
`
					dir := t.TempDir()
					input, output := filepath.Join(dir, "main.tetra"), filepath.Join(dir, "main")
					if err := os.WriteFile(input, []byte(source), 0o600); err != nil {
						t.Fatal(err)
					}
					_, err := compiler.BuildFileWithStatsOpt(input, output, "linux-x64", compiler.BuildOptions{
						Jobs: 1, MemoryRuntimeV2: true, IslandsDebug: debug, ReleaseOptimize: optimize,
					})
					if err != nil {
						t.Logf("nested source:\n%s", source)
						t.Fatal(err)
					}
					if test.name == "mixed-optional-enum" {
						runThrowingAggregateRSSV1(t, test.name, output)
						return
					}
					ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
					defer cancel()
					if got, err := testkit.NativeCombinedOutputContext(ctx, output); err != nil || len(got) != 0 {
						t.Fatalf("native nested result: %v\n%s", err, got)
					}
				})
			}
		}
	}
}
