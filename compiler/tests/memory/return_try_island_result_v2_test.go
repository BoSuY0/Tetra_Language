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

func TestReturnTryIslandResultV2ProductionBuild(t *testing.T) {
	t.Parallel()
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}
	for _, shape := range []string{
		"compact", "bare", "mixed", "heap", "branch", "budget", "failure-only",
		"mixed-branch", "mixed-failure-only", "mixed-first-heap", "multi-heap",
	} {
		for _, debug := range []bool{false, true} {
			for _, optimize := range []bool{false, true} {
				t.Run(fmt.Sprintf("%s/debug_%t/optimize_%t", shape, debug, optimize), func(t *testing.T) {
					source := returnTryIslandNativeSourceV2(shape)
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

func returnTryIslandNativeSourceV2(shape string) string {
	source := `enum Failure:
    case failed
struct Box:
    owner: island
func make(fail: Bool) -> Box throws Failure
uses alloc, islands, mem:
    unsafe:
        let box: Box = Box(owner: core.island_new(64))
        if fail:
            throw Failure.failed
        return box
func relay(fail: Bool) -> Box throws Failure
uses alloc, islands, mem:
    unsafe:
        let guard: island = core.island_new(64)
        let heap: []u8 = core.make_u8(3)
        return try make(fail)
func inspect(fail: Bool) -> Int throws Failure
uses alloc, islands, mem:
    unsafe:
        let guard: island = core.island_new(64)
        let box: Box = try relay(fail)
        let bytes: []u8 = core.island_make_u8(box.owner, 1)
        return bytes[0]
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
`
	switch shape {
	case "bare":
		source = strings.NewReplacer("-> Box", "-> island", "box: Box", "box: island",
			"Box(owner: core.island_new(64))", "core.island_new(64)", "box.owner", "box").Replace(source)
	case "mixed", "mixed-branch", "mixed-failure-only", "mixed-first-heap":
		source = strings.Replace(source, "    owner: island",
			"    owner: island\n    bytes: []u8\n    second: island", 1)
		source = strings.Replace(source, "Box(owner: core.island_new(64))",
			"Box(owner: core.island_new(64), bytes: core.make_u8(3), second: core.island_new(64))", 1)
		source = strings.Replace(source, "return bytes[0]", "return bytes[0] + box.bytes.len - 3", 1)
		if shape == "mixed-first-heap" {
			source = strings.Replace(source, "    owner: island\n    bytes: []u8",
				"    bytes: []u8\n    owner: island", 1)
		}
	case "heap", "multi-heap":
		source = strings.NewReplacer("owner: island", "owner: []u8", "core.island_new(64)",
			"core.make_u8(3)", "guard: island", "guard: []u8",
			"core.island_make_u8(box.owner, 1)", "box.owner").Replace(source)
		if shape == "multi-heap" {
			source = strings.Replace(source, "    owner: []u8", "    owner: []u8\n    more: []i32", 1)
			source = strings.Replace(source, "Box(owner: core.make_u8(3))",
				"Box(owner: core.make_u8(3), more: core.make_i32(4))", 1)
			source = strings.Replace(source, "return bytes[0]", "return bytes[0] + box.more.len - 4", 1)
		}
	}
	switch shape {
	case "branch", "mixed-branch":
		source = strings.Replace(source, "        return try make(fail)",
			"        if branch:\n            return try make(fail)\n        return try make(fail)", 1)
		source = strings.NewReplacer(
			"func relay(fail: Bool)", "func relay(fail: Bool, branch: Bool)",
			"func inspect(fail: Bool)", "func inspect(fail: Bool, branch: Bool)",
			"try relay(fail)", "try relay(fail, branch)",
			"inspect(false)", "inspect(false, index % 2 == 0)",
			"inspect(true)", "inspect(true, index % 2 == 0)",
		).Replace(source)
	case "budget":
		source = strings.ReplaceAll(source, "uses alloc, islands, mem:",
			"uses alloc, islands, mem, budget\nbudget(65536):")
	case "failure-only", "mixed-failure-only":
		source = strings.Replace(source, "        return box", "        throw Failure.failed", 1)
		source = strings.Replace(source, "if success != 0:", "if success != 7:", 1)
	}
	return source
}
