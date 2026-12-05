package memory_test

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"testing"

	compiler "tetra_language/compiler"
	"tetra_language/compiler/internal/testkit"
)

const heapEnumConstructorReturnDirectV12 = `struct Bundle:
    marks: []i32
    data: []u8
enum Packet:
    case bundle(Bundle)
    case empty
func make_packet() -> Packet uses alloc, mem:
    let bundle: Bundle = Bundle(
        marks: core.make_i32(4),
        data: core.make_u8(32)
    )
    return Packet.bundle(bundle)
func measure(value: consume Packet) -> Int:
    match value:
    case Packet.bundle(bundle):
        return bundle.marks.len + bundle.data.len
    case Packet.empty:
        return 0
func step(i: Int) -> Int uses alloc, mem:
    let value: Packet = make_packet()
    return measure(value) - 36
func main() -> Int uses alloc, mem:
    var i: Int = 0
    while i < ITERATIONS:
        let result: Int = step(i)
        if result != 0:
            return 1
        i = i + 1
    return 0
`

const heapEnumConstructorReturnBranchedV12 = `struct Bundle:
    marks: []i32
    data: []u8
enum Packet:
    case bundle(Bundle)
    case empty
func choose(flag: Bool) -> Packet uses alloc, mem:
    let bundle: Bundle = Bundle(
        marks: core.make_i32(4),
        data: core.make_u8(32)
    )
    if flag:
        return Packet.bundle(bundle)
    return Packet.bundle(bundle)
func step(i: Int) -> Int uses alloc, mem:
    let value: Packet = choose(i % 2 == 0)
    match value:
    case Packet.bundle(bundle):
        return bundle.marks.len + bundle.data.len - 36
    case Packet.empty:
        return 1
func main() -> Int uses alloc, mem:
    var i: Int = 0
    while i < ITERATIONS:
        let result: Int = step(i)
        if result != 0:
            return 1
        i = i + 1
    return 0
`

func TestHeapEnumConstructorReturnNativeV12(t *testing.T) {
	t.Parallel()
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("native heap enum return evidence requires linux-x64")
	}
	for _, row := range []struct {
		name   string
		source string
	}{
		{"direct", heapEnumConstructorReturnDirectV12},
		{"branched", heapEnumConstructorReturnBranchedV12},
	} {
		t.Run(row.name, func(t *testing.T) {
			build := func(iterations int, explicit bool) int64 {
				t.Helper()
				dir := t.TempDir()
				input := filepath.Join(dir, "main.tetra")
				binary := filepath.Join(dir, "program")
				source := strings.ReplaceAll(
					row.source,
					"ITERATIONS",
					strconv.Itoa(iterations),
				)
				if err := os.WriteFile(input, []byte(source), 0o644); err != nil {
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
					t.Fatalf("build iterations=%d explicit=%t: %v", iterations, explicit, err)
				}
				if explicit && (stats.MemoryRuntimeSelection == nil ||
					stats.MemoryRuntimeSelection.SelectedRoute != "v2") {
					t.Fatalf("selected another route: %+v", stats.MemoryRuntimeSelection)
				}
				if !explicit {
					output, runErr := testkit.NativeCombinedOutput(binary)
					if runErr != nil || len(output) != 0 {
						t.Fatalf("default result: error=%v output=%q", runErr, output)
					}
					return 0
				}
				return testkit.RequireGlobalOwnedNativePeakRSSV8(
					t,
					binary,
					uint64(2*iterations),
				)
			}
			_ = build(1000, false)
			var peaks [2]int64
			for index, iterations := range []int{1000, 2000} {
				t.Run(fmt.Sprintf("explicit-v2-%d", iterations), func(t *testing.T) {
					peaks[index] = build(iterations, true)
				})
			}
			if peaks[1] > peaks[0]+512 {
				t.Fatalf("heap enum return RSS grows with iterations: %v KiB", peaks)
			}
		})
	}
}
