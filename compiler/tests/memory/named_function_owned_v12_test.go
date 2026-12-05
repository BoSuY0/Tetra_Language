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

func namedFunctionOwnedConsumeV12(iterations int) string {
	return fmt.Sprintf(`func consume_bytes(data: consume []u8) -> Int:
    return data.len
func step() -> Int uses alloc, mem:
    let callback: fn(consume []u8) -> Int = consume_bytes
    let data: []u8 = core.make_u8(64)
    return callback(data) - 64
func main() -> Int uses alloc, mem:
    var i: Int = 0
    while i < %d:
        let result: Int = step()
        if result != 0:
            return result
        i = i + 1
    return 0
`, iterations)
}

func namedFunctionOwnedReturnV12(iterations int) string {
	return fmt.Sprintf(`func make_bytes() -> []u8 uses alloc, mem:
    return core.make_u8(64)
func step() -> Int uses alloc, mem:
    let producer: fn() -> []u8 uses alloc, mem = make_bytes
    let data: []u8 = producer()
    return data.len - 64
func main() -> Int uses alloc, mem:
    var i: Int = 0
    while i < %d:
        let result: Int = step()
        if result != 0:
            return result
        i = i + 1
    return 0
`, iterations)
}

func namedFunctionOwnedAggregateV12(iterations int) string {
	return fmt.Sprintf(`struct Box:
    data: []u8
func consume_box(box: consume Box) -> Int:
    return box.data.len
func step() -> Int uses alloc, mem:
    let callback: fn(consume Box) -> Int = consume_box
    let box: Box = Box(data: core.make_u8(64))
    return callback(box) - 64
func main() -> Int uses alloc, mem:
    var i: Int = 0
    while i < %d:
        let result: Int = step()
        if result != 0:
            return result
        i = i + 1
    return 0
`, iterations)
}

func TestNamedFunctionOwnedV12NativeRelease(t *testing.T) {
	t.Parallel()
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("native named-function ownership evidence requires linux-x64")
	}
	const iterations = 12
	for _, row := range []struct {
		name   string
		source string
	}{
		{name: "consume", source: namedFunctionOwnedConsumeV12(iterations)},
		{name: "return", source: namedFunctionOwnedReturnV12(iterations)},
		{name: "aggregate-consume", source: namedFunctionOwnedAggregateV12(iterations)},
	} {
		for _, explicit := range []bool{false, true} {
			t.Run(fmt.Sprintf("%s/v2-%t", row.name, explicit), func(t *testing.T) {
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
						Jobs: 1, MemoryRuntimeV2: explicit, EmitMemoryReport: true,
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
					t, binary, 0, uint64(iterations),
				)
			})
		}
	}
}
