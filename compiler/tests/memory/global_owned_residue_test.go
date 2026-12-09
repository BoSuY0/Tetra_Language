package memory_test

import (
	"fmt"
	"runtime"
	"strconv"
	"strings"
	"testing"
	"tetra_language/compiler/tests/testkit"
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

func globalResidueLoopV8(kind string, iterations int) (string, uint64) {
	fresh := `func fresh() -> []u8 uses alloc, mem:
    return core.make_u8(65536)
`
	header := "var storage: [2][]u8\n"
	step := `        var bytes: []u8 = fresh()
        bytes[0] = 37
        storage[0] = bytes
        bad = bad + storage[0][0] - 37
`
	births := uint64(iterations + 1)
	switch kind {
	case "callee":
		header = `var storage: []u8 = fresh()
func replace() -> Int uses alloc, mem:
    storage = fresh()
    return storage.len - 65536
`
		step = "        bad = bad + replace()\n"
	case "callee_intrinsic":
		header = `var storage: []u8 = fresh()
func replace(size: Int) -> Int uses alloc, mem:
    storage = core.make_u8(size)
    return storage.len - size
`
		step = "        bad = bad + replace(65536 + i)\n"
	case "global_box":
		header = `struct Box:
    value: []u8
var storage: []Box = core.collection_new<Box>(2)
`
		step = `        let box: Box = Box(value: fresh())
        storage[0] = box
`
	case "global_box_named_field", "fixed_box_named_field":
		header = `struct Box:
    value: []u8
var storage: []Box = core.collection_new<Box>(2)
`
		if kind == "fixed_box_named_field" {
			header = `struct Box:
    value: []u8
var storage: [2]Box
`
		}
		step = `        var bytes: []u8 = fresh()
        bytes[0] = 37
        let box: Box = Box(value: bytes)
        storage[0] = box
        bad = bad + storage[0].value[0] - 37
`
	case "global_nested":
		header = "var storage: [][][]u8 = core.collection_new<[][]u8>(2)\n"
		step = `        var inner: [][]u8 = core.collection_new<[]u8>(2)
        let bytes: []u8 = fresh()
        inner[0] = bytes
        storage[0] = inner
`
		births = uint64(2*iterations + 1)
	case "global_guarded", "fixed_guarded":
		header = `enum Packet:
    case bytes([]u8)
    case empty
var storage: []Packet = core.collection_new<Packet>(2)
`
		if kind == "fixed_guarded" {
			header = `enum Packet:
    case bytes([]u8)
    case empty
var storage: [2]Packet
`
		}
		step = `        let first: Packet = Packet.bytes(fresh())
        storage[0] = first
        let empty: Packet = Packet.empty
        storage[0] = empty
`
	case "local_array":
		header = `func step() -> Int uses alloc, mem:
    var values: [2][]u8 = core.collection_new<[]u8>(2)
    var bytes: []u8 = fresh()
    bytes[0] = 37
    values[0] = bytes
    return values[0][0] - 37
`
		step = "        bad = bad + step()\n"
		births = uint64(2 * iterations)
	case "local_array_borrow":
		header = `func fill(values: inout [2][]u8) -> Int uses alloc, mem:
    let bytes: []u8 = fresh()
    values[0] = bytes
    return values.len - 2
func step() -> Int uses alloc, mem:
    var values: [2][]u8 = core.collection_new<[]u8>(2)
    return fill(values)
`
		step = "        bad = bad + step()\n"
		births = uint64(2 * iterations)
	case "global_array_borrow":
		header += `func fill(values: inout [2][]u8) -> Int uses alloc, mem:
    let bytes: []u8 = fresh()
    values[0] = bytes
    return values.len - 2
`
		step = "        bad = bad + fill(storage)\n"
	}
	return header + fresh + fmt.Sprintf(`func main() -> Int uses alloc, mem:
    var i: Int = 0
    var bad: Int = 0
    while i < %d:
%s        i = i + 1
    return bad
`, iterations, step), births
}

func TestGlobalOwnedResidueV8Native(t *testing.T) {
	t.Parallel()
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}
	for _, kind := range []string{"global_array", "local_array", "global_box",
		"global_nested", "callee", "callee_intrinsic", "local_array_borrow", "global_array_borrow",
		"global_box_named_field", "fixed_box_named_field", "global_guarded", "fixed_guarded"} {
		for _, optimize := range []bool{false, true} {
			t.Run(fmt.Sprintf("%s/opt-%t", kind, optimize), func(t *testing.T) {
				source, births := globalResidueLoopV8(kind, 1000)
				path := buildGlobalRootsNativeV7(t, source, optimize)
				testkit.RequireGlobalOwnedNativeReleaseV7(t, path, 0, births)
			})
		}
	}
}

func TestGlobalOwnedResidueV8RSS(t *testing.T) {
	t.Parallel()
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}
	for _, kind := range []string{"global_array", "local_array", "global_nested", "callee",
		"global_box_named_field", "global_guarded", "callee_intrinsic"} {
		t.Run(kind, func(t *testing.T) {
			var peaks [2]int64
			for i, count := range []int{1000, 2000} {
				source, births := globalResidueLoopV8(kind, count)
				path := buildGlobalRootsNativeV7(t, source, false)
				peaks[i] = testkit.RequireGlobalOwnedNativePeakRSSV8(t, path, births)
			}
			if peaks[1] > peaks[0]+512 {
				t.Fatalf("native RSS grows from 1000 to 2000 iterations: %v KiB", peaks)
			}
		})
	}
}
