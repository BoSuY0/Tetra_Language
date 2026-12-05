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

func TestIslandSumLocalV2ProductionBuild(t *testing.T) {
	t.Parallel()
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}
	for _, test := range []struct{ name, body string }{
		{"enum-scope", "let value: Owner = Owner.held(core.island_new(64))"},
		{"enum-drop", `let value: Owner = Owner.held(core.island_new(64))
        drop(value)`},
		{"enum-empty", "let value: Owner = Owner.empty\n        drop(value)"},
		{"enum-empty-move", `let value: Owner = Owner.empty
        let moved: Owner = value
        drop(moved)`},
		{"enum-move", `let value: Owner = Owner.held(core.island_new(64))
        let moved: Owner = value
        drop(moved)`},
		{"enum-read", `let value: Owner = Owner.held(core.island_new(64))
        match value:
        case Owner.held(owner):
            let bytes: []u8 = core.island_make_u8(owner, 1)
            return bytes[0]
        case Owner.empty:
            return 1`},
		{"optional-drop", "let value: island? = core.island_new(64)\n        drop(value)"},
		{"optional-none", "let value: island? = none\n        drop(value)"},
		{"optional-none-move", `let value: island? = none
        let moved: island? = value
        drop(moved)`},
		{"enum-alternative-move", `let value: Choice = Choice.second(core.island_new(64))
        let moved: Choice = value
        drop(moved)`},
		{"optional-read", `let value: island? = core.island_new(64)
        if let owner = value:
            let bytes: []u8 = core.island_make_u8(owner, 1)
            return bytes[0]
        return 1`},
		{"mixed-enum", `let value: Mixed = Mixed.pair(17, Box(owner: core.island_new(64),
            bytes: core.make_u8(3)), core.island_new(64))
        drop(value)`},
		{"mixed-optional", `let value: Box? = Box(owner: core.island_new(64), bytes: core.make_u8(3))
        drop(value)`},
	} {
		for _, debug := range []bool{false, true} {
			for _, optimize := range []bool{false, true} {
				t.Run(fmt.Sprintf("%s/debug_%t/optimize_%t", test.name, debug, optimize), func(t *testing.T) {
					source := `enum Owner:
    case empty
    case held(island)
struct Box:
    owner: island
    bytes: []u8
enum Mixed:
    case empty
    case pair(Int, Box, island)
enum Choice:
    case first(island)
    case second(island)
func step() -> Int
uses alloc, islands, mem:
    unsafe:
        ` + test.body + `
        return 0
func main() -> Int
uses alloc, islands, mem:
    var index: Int = 0
    var result: Int = 0
    while index < 256:
        result = result + step()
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
						t.Fatal(err)
					}
					ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
					defer cancel()
					if got, err := testkit.NativeCombinedOutputContext(ctx, output); err != nil || len(got) != 0 {
						t.Fatalf("native sum: %v\n%s", err, got)
					}
				})
			}
		}
	}
}
