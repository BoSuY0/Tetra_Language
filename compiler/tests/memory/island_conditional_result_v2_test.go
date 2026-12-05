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

func TestIslandConditionalResultV2ProductionBuild(t *testing.T) {
	t.Parallel()
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}
	for _, test := range []struct{ name, types, result, create, body string }{
		{"optional", "", "island?", `if flag:
            return core.island_new(64)
        return none`, `let value: island? = relay(flag)
        if let owner = value:
            let bytes: []u8 = core.island_make_u8(owner, 1)
            return bytes[0]
        return 0`},
		{"enum", "enum Owner:\n    case empty\n    case held(island)\n", "Owner",
			`if flag:
            return Owner.held(core.island_new(64))
        return Owner.empty`, `let value: Owner = relay(flag)
        match value:
        case Owner.held(owner):
            let bytes: []u8 = core.island_make_u8(owner, 1)
            return bytes[0]
        case Owner.empty:
            return 0`},
		{"shared-slot", "enum Choice:\n    case first(island)\n    case second(island)\n", "Choice",
			`if flag:
            return Choice.first(core.island_new(64))
        return Choice.second(core.island_new(128))`, `let value: Choice = relay(flag)
        drop(value)
        return 0`},
		{"local-return", "enum Owner:\n    case empty\n    case held(island)\n", "Owner",
			`if flag:
            let value: Owner = Owner.held(core.island_new(64))
            return value
        let empty: Owner = Owner.empty
        return empty`, `let value: Owner = relay(flag)
        let moved: Owner = value
        drop(moved)
        return 0`},
		{"optional-empty", "", "island?", `return none`, `let value: island? = relay(flag)
        drop(value)
        return 0`},
		{"budgeted-optional", "", "island?", `if flag:
            return core.island_new(64)
        return none`, `let value: island? = relay(flag)
        drop(value)
        return 0`},
		{"enum-empty", "enum Owner:\n    case empty\n    case held(island)\n", "Owner",
			`return Owner.empty`, `let value: Owner = relay(flag)
        drop(value)
        return 0`},
		{"struct-payload", `struct Pair:
    first: island
    marker: Int
    second: island
enum Owner:
    case empty
    case held(Pair)
`, "Owner", `if flag:
            return Owner.held(Pair(first: core.island_new(64), marker: 19,
                second: core.island_new(64)))
        return Owner.empty`, `let value: Owner = relay(flag)
        drop(value)
        return 0`},
		{"consumed-owner", `func wrap(owner: consume island, flag: Bool) -> island?
uses islands, mem:
    unsafe:
        if flag:
            return owner
        drop(owner)
        return none
`, "island?", `let owner: island = core.island_new(64)
        return wrap(owner, flag)`, `let value: island? = relay(flag)
        drop(value)
        return 0`},
		{"mixed-optional", "struct Owner:\n    arena: island\n    bytes: []u8\n", "Owner?",
			`if flag:
            return Owner(arena: core.island_new(64), bytes: make_u8(8))
        return none`, `let value: Owner? = relay(flag)
        if let owner = value:
            let bytes: []u8 = core.island_make_u8(owner.arena, 1)
            return bytes[0] + owner.bytes.len - 8
        return 0`},
		{"mixed-enum", "enum Owner:\n    case empty\n    case held(island, []u8)\n", "Owner",
			`if flag:
            return Owner.held(core.island_new(64), make_u8(8))
        return Owner.empty`, `let value: Owner = relay(flag)
        let moved: Owner = value
        drop(moved)
        return 0`},
		{"mixed-alternating", "enum Owner:\n    case bytes([]u8)\n    case arena(island)\n", "Owner",
			`if flag:
            return Owner.arena(core.island_new(64))
        return Owner.bytes(make_u8(8))`, `let value: Owner = relay(flag)
        drop(value)
        return 0`},
		{"mixed-struct-payload", `struct Pair:
    arena: island
    bytes: []u8
enum Owner:
    case empty
    case held(Pair)
`, "Owner", `if flag:
            return Owner.held(Pair(arena: core.island_new(64), bytes: make_u8(8)))
        return Owner.empty`, `let value: Owner = relay(flag)
        match value:
        case Owner.held(pair):
            return pair.bytes.len - 8
        case Owner.empty:
            return 0`},
		{"mixed-empty-only", "enum Owner:\n    case empty\n    case held(island, []u8)\n", "Owner",
			`return Owner.empty`, `let value: Owner = relay(flag)
        drop(value)
        return 0`},
		{"budgeted-mixed-optional", "struct Owner:\n    arena: island\n    bytes: []u8\n", "Owner?",
			`if flag:
            return Owner(arena: core.island_new(64), bytes: make_u8(8))
        return none`, `let value: Owner? = relay(flag)
        drop(value)
        return 0`},
	} {
		for _, debug := range []bool{false, true} {
			for _, optimize := range []bool{false, true} {
				t.Run(fmt.Sprintf("%s/debug_%t/optimize_%t", test.name, debug, optimize), func(t *testing.T) {
					source := test.types + `func create(flag: Bool) -> ` + test.result + `
uses alloc, islands, mem:
    unsafe:
        ` + test.create + `
func relay(flag: Bool) -> ` + test.result + `
uses alloc, islands, mem:
    return create(flag)
func step(flag: Bool) -> Int
uses alloc, islands, mem:
    unsafe:
        ` + test.body + `
func main() -> Int
uses alloc, islands, mem:
    var index: Int = 0
    var result: Int = 0
    while index < 256:
        result = result + step(index % 2 == 0)
        index = index + 1
    return result
`
					if strings.HasPrefix(test.name, "budgeted-") {
						source = strings.ReplaceAll(source, "uses alloc, islands, mem:",
							"uses alloc, islands, mem, budget\nbudget(1048576):")
					}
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
					ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
					defer cancel()
					if got, err := testkit.NativeCombinedOutputContext(ctx, output); err != nil || len(got) != 0 {
						t.Fatalf("native conditional result: %v\n%s", err, got)
					}
				})
			}
		}
	}
}
