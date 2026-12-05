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

func TestThrowingIslandResultV2ProductionBuild(t *testing.T) {
	t.Parallel()
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}
	for _, shape := range []struct{ name, fields, init, read string }{
		{"compact", "    owner: island", "owner: core.island_new(64)", "0"},
		{"bare", "    owner: island", "owner: core.island_new(64)", "0"},
		{"budgeted", "    owner: island", "owner: core.island_new(64)", "0"},
		{"prior-result", "    owner: island", "owner: core.island_new(64)", "0"},
		{"inline", "    owner: island", "owner: core.island_new(64)", "0"},
		{"relay", "    owner: island", "owner: core.island_new(64)", "0"},
		{"always-fails", "    owner: island", "owner: core.island_new(64)", "0"},
		{"always-fails-bare", "    owner: island", "owner: core.island_new(64)", "0"},
		{"always-fails-budget", "    owner: island", "owner: core.island_new(64)", "0"},
		{"always-fails-cleanup", "    owner: island", "owner: core.island_new(64)", "0"},
		{"always-fails-mixed", "    prefix: Int\n    owner: island\n    bytes: []u8\n    second: island",
			"prefix: 7, owner: core.island_new(64), bytes: core.make_u8(3), second: core.island_new(64)",
			"box.prefix + box.bytes.len - 10"},
		{"mixed-sret", "    prefix: Int\n    owner: island\n    bytes: []u8\n    second: island",
			"prefix: 7, owner: core.island_new(64), bytes: core.make_u8(3), second: core.island_new(64)",
			"box.prefix + box.bytes.len - 10"},
	} {
		for _, debug := range []bool{false, true} {
			for _, optimize := range []bool{false, true} {
				t.Run(fmt.Sprintf("%s/debug_%t/optimize_%t", shape.name, debug, optimize), func(t *testing.T) {
					source := fmt.Sprintf(`enum Failure:
    case failed
struct Box:
%s
func make(fail: Bool) -> Box throws Failure
uses alloc, islands, mem:
    unsafe:
        let box: Box = Box(%s)
        if fail:
            throw Failure.failed
        return box
func inspect(fail: Bool) -> Int throws Failure
uses alloc, islands, mem:
    unsafe:
        let guard: island = core.island_new(64)
        let box: Box = try make(fail)
        let bytes: []u8 = core.island_make_u8(box.owner, 1)
        return bytes[0] + %s
func main() -> Int
uses alloc, islands, mem:
    var index: Int = 0
    while index < 256:
        let success: Int = catch inspect(false):
        case Failure.failed:
            7
        let failure: Int = catch inspect(true):
        case Failure.failed:
            7
        if success != 0:
            return 1
        if failure != 7:
            return 2
        index = index + 1
    return 0
`, shape.fields, shape.init, shape.read)
					if shape.name == "bare" {
						source = strings.NewReplacer("-> Box", "-> island", "box: Box", "box: island",
							"Box(owner: core.island_new(64))", "core.island_new(64)", "box.owner", "box").Replace(source)
					}
					if shape.name == "budgeted" || shape.name == "always-fails-budget" {
						source = strings.ReplaceAll(source, "uses alloc, islands, mem:",
							"uses alloc, islands, mem, budget\nbudget(65536):")
					}
					if shape.name == "prior-result" {
						source = strings.Replace(source, "        let box: Box = try make(fail)",
							"        let earlier: Box = try make(false)\n        let box: Box = try make(fail)", 1)
					}
					if shape.name == "inline" {
						source = strings.Replace(source,
							"        let box: Box = Box(owner: core.island_new(64))\n", "", 1)
						source = strings.Replace(source, "        return box",
							"        return Box(owner: core.island_new(64))", 1)
					}
					if shape.name == "relay" {
						source = strings.Replace(source, "try make(fail)", "try relay(fail)", 1)
						source += `
func relay(fail: Bool) -> Box throws Failure
uses alloc, islands, mem:
    let box: Box = try make(fail)
    return box
`
					}
					if shape.name == "always-fails" || shape.name == "always-fails-bare" ||
						shape.name == "always-fails-budget" {
						source = strings.Replace(source,
							"        let box: Box = Box(owner: core.island_new(64))\n"+
								"        if fail:\n            throw Failure.failed\n        return box",
							"        throw Failure.failed", 1)
						source = strings.Replace(source, "if success != 0:", "if success != 7:", 1)
						if shape.name == "always-fails-bare" {
							source = strings.NewReplacer("-> Box", "-> island", "box: Box", "box: island",
								"box.owner", "box").Replace(source)
						}
					}
					if shape.name == "always-fails-cleanup" || shape.name == "always-fails-mixed" {
						source = strings.Replace(source,
							"        if fail:\n            throw Failure.failed\n        return box",
							"        throw Failure.failed", 1)
						source = strings.Replace(source, "if success != 0:", "if success != 7:", 1)
					}
					dir := t.TempDir()
					input, output := filepath.Join(dir, "main.tetra"), filepath.Join(dir, "main")
					if err := os.WriteFile(input, []byte(source), 0o644); err != nil {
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
						t.Fatalf("native result: %v\n%s", err, got)
					}
				})
			}
		}
	}
}
