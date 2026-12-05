package memory_test

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"tetra_language/compiler"
	"tetra_language/compiler/internal/testkit"
)

func loopInoutTransferNativeSourceV12(iterations int) string {
	return fmt.Sprintf(`struct Box:
    data: []u8
func mutate(value: inout Box, mark: Int) -> Int:
    value.data[0] = mark
    return value.data[0] - mark
func work() -> Int uses alloc, mem:
    var box: Box = Box(data: core.make_u8(32))
    var j: Int = 0
    var result: Int = 0
    while j < 3:
        let delta: Int = mutate(box, j + 1)
        result = result + delta
        j = j + 1
    return result
func main() -> Int uses alloc, mem:
    var i: Int = 0
    while i < %d:
        let result: Int = work()
        if result != 0:
            return result
        i = i + 1
    return 0
`, iterations)
}

func runtimeCallbackTransferNativeSourceV12(iterations int) string {
	return fmt.Sprintf(`struct Box:
    data: []u8
func consume_box(box: consume Box) -> Int:
    return box.data.len
func invoke(callback: fn(consume Box) -> Int, box: consume Box) -> Int:
    return callback(box)
func main() -> Int uses alloc, mem:
    var i: Int = 0
    while i < %d:
        let box: Box = Box(data: core.make_u8(64))
        let result: Int = invoke(consume_box, box) - 64
        if result != 0:
            return result
        i = i + 1
    return 0
`, iterations)
}

func TestLoopAndCallbackTransferV12NativeRelease(t *testing.T) {
	t.Parallel()
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("native transfer evidence requires linux-x64")
	}
	const iterations = 12
	for _, row := range []struct {
		name   string
		source string
	}{
		{name: "loop-inout", source: loopInoutTransferNativeSourceV12(iterations)},
		{name: "runtime-callback", source: runtimeCallbackTransferNativeSourceV12(iterations)},
	} {
		t.Run(row.name, func(t *testing.T) {
			directory := t.TempDir()
			input := filepath.Join(directory, "main.tetra")
			binary := filepath.Join(directory, "program")
			if err := os.WriteFile(input, []byte(row.source), 0o644); err != nil {
				t.Fatal(err)
			}
			stats, err := compiler.BuildFileWithStatsOpt(
				input,
				binary,
				"linux-x64",
				compiler.BuildOptions{
					Jobs: 1, MemoryRuntimeV2: true, EmitMemoryReport: true,
				},
			)
			if err != nil {
				t.Fatal(err)
			}
			if stats.MemoryRuntimeSelection == nil ||
				stats.MemoryRuntimeSelection.SelectedRoute != "v2" {
				t.Fatalf("selected another route: %+v", stats.MemoryRuntimeSelection)
			}
			testkit.RequireGlobalOwnedNativeReleaseV7(
				t,
				binary,
				0,
				uint64(iterations),
			)
		})
	}
}
