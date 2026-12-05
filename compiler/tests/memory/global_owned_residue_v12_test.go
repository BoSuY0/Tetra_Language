package memory_test

import (
	"fmt"
	"runtime"
	"strconv"
	"strings"
	"testing"

	"tetra_language/compiler/internal/testkit"
)

func globalOwnedResidueLoopV12(kind string, iterations, exit int) (string, uint64) {
	header := "var storage: []u8 = fill()\n"
	producer := `func fill() -> []u8 uses alloc, mem:
    var bytes: []u8 = core.make_u8(65536)
    bytes[0] = 7
    bytes[65535] = 11
    return bytes
`
	replace := `func replace() -> Int uses alloc, mem:
    let next: []u8 = fill()
    storage = next
    return storage[0] - 7 + storage[65535] - 11
`
	births := uint64(iterations + 1)
	switch kind {
	case "empty_string", "named_string":
		payload := strconv.Quote(strings.Repeat("x", 65536))
		header = `var storage: String = "initial".copy()
`
		if kind == "empty_string" {
			header = "var storage: String\n"
			births--
		}
		producer = fmt.Sprintf(`func fill() -> String uses alloc, mem:
    return %s.copy()
`, payload)
		replace = `func replace() -> Int uses alloc, mem:
    let next: String = fill()
    storage = next
    return storage.len - 65536
`
	case "single_field":
		header = `struct Box:
    data: []u8
var storage: Box = Box(data: fill())
`
		replace = `func replace() -> Int uses alloc, mem:
    let next: []u8 = fill()
    storage.data = next
    return storage.data[0] - 7 + storage.data[65535] - 11
`
	}
	source := header + producer + replace + fmt.Sprintf(`func main() -> Int uses alloc, mem:
    var index: Int = 0
    var bad: Int = 0
    while index < %d:
        bad = bad + replace()
        index = index + 1
    return bad + %d
`, iterations, exit)
	return source, births
}

func TestGlobalOwnedResidueV12NativeRelease(t *testing.T) {
	t.Parallel()
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}
	for _, kind := range []string{"empty_string", "named_string", "named_slice", "single_field"} {
		for _, optimize := range []bool{false, true} {
			t.Run(fmt.Sprintf("%s/opt-%t", kind, optimize), func(t *testing.T) {
				source, births := globalOwnedResidueLoopV12(kind, 1000, 0)
				path := buildGlobalRootsNativeV7(t, source, optimize)
				testkit.RequireGlobalOwnedNativeReleaseV7(t, path, 0, births)
			})
		}
	}
}

func TestGlobalOwnedResidueV12ExitRelease(t *testing.T) {
	t.Parallel()
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}
	source, births := globalOwnedResidueLoopV12("single_field", 1000, 13)
	path := buildGlobalRootsNativeV7(t, source, false)
	testkit.RequireGlobalOwnedNativeReleaseV7(t, path, 13, births)
}

func TestGlobalOwnedResidueV12RSS(t *testing.T) {
	t.Parallel()
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}
	for _, kind := range []string{"empty_string", "named_string", "named_slice", "single_field"} {
		t.Run(kind, func(t *testing.T) {
			var peaks [2]int64
			for index, iterations := range []int{1000, 2000} {
				source, births := globalOwnedResidueLoopV12(kind, iterations, 0)
				path := buildGlobalRootsNativeV7(t, source, false)
				peaks[index] = testkit.RequireGlobalOwnedNativePeakRSSV8(t, path, births)
			}
			t.Logf("%s post-exec peaks at 1000/2000 iterations: %v KiB", kind, peaks)
			if peaks[1] > peaks[0]+512 {
				t.Fatalf("%s RSS grows from 1000 to 2000 iterations: %v KiB", kind, peaks)
			}
		})
	}
}
