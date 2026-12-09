package memory_test

import (
	"fmt"
	"runtime"
	"testing"
	"tetra_language/compiler/tests/testkit"
)

// globalEntryLoopV14 returns a program for one admitted V14 shape and its
// exact native birth count: the root initializer (or collection backing)
// plus one fresh 4096-byte producer per replacement.
func globalEntryLoopV14(kind string, iterations, exit int) (string, uint64) {
	box := "struct Box:\n    data: []u8\n"
	fill := `func fill() -> []u8 uses alloc, mem:
    var bytes: []u8 = core.make_u8(4096)
    bytes[0] = 7
    return bytes
`
	births := uint64(iterations + 1)
	var header, loop, result string
	switch kind {
	case "struct_callee":
		header = box + "var box: Box = Box(data: core.make_u8(16))\n" + fill +
			`func step() -> Int uses alloc, mem:
    box = Box(data: fill())
    return box.data[0] - 7
`
		loop = "        bad = bad + step()\n"
		result = "box.data[0] - 7"
	case "struct_entry":
		header = box + "var box: Box = Box(data: core.make_u8(16))\n" + fill
		loop = "        box = Box(data: fill())\n"
		result = "box.data[0] - 7"
	case "u8_entry":
		header = "var storage: []u8 = core.make_u8(16)\n" + fill
		loop = "        storage = fill()\n"
		result = "storage[0] - 7"
	case "u8_entry_conditional":
		header = "var storage: []u8 = core.make_u8(16)\n" + fill
		loop = "        if i % 2 == 0:\n            storage = fill()\n"
		result = "storage[0] - 7"
		births = uint64(iterations/2 + 1)
	case "collection_callee":
		header = box + "var boxes: []Box = core.collection_new<Box>(2)\n" + fill +
			`func step(slot: Int) -> Int uses alloc, mem:
    boxes[slot] = Box(data: fill())
    return boxes[slot].data[0] - 7
`
		loop = "        bad = bad + step(0)\n"
		result = "boxes[0].data[0] - 7"
	case "collection_entry":
		header = box + "var boxes: []Box = core.collection_new<Box>(2)\n" + fill
		loop = "        boxes[1] = Box(data: fill())\n"
		result = "boxes[1].data[0] - 7"
	default:
		panic(kind)
	}
	return header + fmt.Sprintf(`func main() -> Int uses alloc, mem:
    var i: Int = 0
    var bad: Int = 0
    while i < %d:
%s        i = i + 1
    return bad + %s + %d
`, iterations, loop, result, exit), births
}

var globalEntryKindsV14 = []string{"struct_callee", "struct_entry", "u8_entry",
	"u8_entry_conditional", "collection_callee", "collection_entry"}

func TestGlobalOwnedEntryV14Native(t *testing.T) {
	t.Parallel()
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}
	for _, kind := range globalEntryKindsV14 {
		for _, optimize := range []bool{false, true} {
			t.Run(fmt.Sprintf("%s/opt-%t", kind, optimize), func(t *testing.T) {
				source, births := globalEntryLoopV14(kind, 1000, 0)
				path := buildGlobalRootsNativeV7(t, source, optimize)
				testkit.RequireGlobalOwnedNativeReleaseV7(t, path, 0, births)
			})
		}
		t.Run(kind+"/exit", func(t *testing.T) {
			source, births := globalEntryLoopV14(kind, 1000, 13)
			path := buildGlobalRootsNativeV7(t, source, false)
			testkit.RequireGlobalOwnedNativeReleaseV7(t, path, 13, births)
		})
	}
}

func TestGlobalOwnedEntryV14RSS(t *testing.T) {
	t.Parallel()
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}
	for _, kind := range globalEntryKindsV14 {
		t.Run(kind, func(t *testing.T) {
			var peaks [2]int64
			for i, count := range []int{1000, 2000} {
				source, births := globalEntryLoopV14(kind, count, 0)
				path := buildGlobalRootsNativeV7(t, source, false)
				peaks[i] = testkit.RequireGlobalOwnedNativePeakRSSV8(t, path, births)
			}
			if peaks[1] > peaks[0]+512 {
				t.Fatalf("native RSS grows from 1000 to 2000 iterations: %v KiB", peaks)
			}
		})
	}
}

// globalEntryLoopV15 returns a program for one V15 residue shape (a
// computed collection index, a constructor wrapping a named local owner, a
// direct producer put, an entry-loop replacement whose call reads entry
// locals) and its exact native birth count: the root initializer or
// collection backing plus one fresh producer per iteration.
func globalEntryLoopV15(kind string, iterations, exit int) (string, uint64) {
	box := "struct Box:\n    data: []u8\n"
	boxes := box + "var boxes: []Box = core.collection_new<Box>(2)\n"
	fill := `func fill() -> []u8 uses alloc, mem:
    var bytes: []u8 = core.make_u8(4096)
    bytes[0] = 7
    return bytes
`
	var header, loop, result string
	switch kind {
	case "computed_struct_callee":
		header = boxes + fill + `func step(i: Int) -> Int uses alloc, mem:
    boxes[(i + 1) % 2] = Box(data: fill())
    return boxes[(i + 1) % 2].data[0] - 7
`
		loop = "        bad = bad + step(i)\n"
		result = "boxes[0].data[0] - 7"
	case "computed_struct_entry":
		header = boxes + fill
		loop = "        boxes[i % 2] = Box(data: fill())\n"
		result = "boxes[1].data[0] - 7"
	case "computed_string_callee":
		header = "var names: []String = core.collection_new<String>(2)\n" +
			`func step(i: Int) -> Int uses alloc, mem:
    names[i - i + 1] = "abcd".copy()
    return names[1].len - 4
`
		loop = "        bad = bad + step(i)\n"
		result = "names[1].len - 4"
	case "computed_u8_callee":
		header = "var bufs: [][]u8 = core.collection_new<[]u8>(2)\n" + fill +
			`func step(i: Int) -> Int uses alloc, mem:
    bufs[(i * 3 + 1) % 2] = fill()
    return bufs[(i * 3 + 1) % 2][0] - 7
`
		loop = "        bad = bad + step(i)\n"
		result = "bufs[0][0] - 7"
	case "wrap_named_callee":
		header = boxes + fill + `func step() -> Int uses alloc, mem:
    var bytes: []u8 = fill()
    boxes[0] = Box(data: bytes)
    return boxes[0].data[0] - 7
`
		loop = "        bad = bad + step()\n"
		result = "boxes[0].data[0] - 7"
	case "wrap_named_entry":
		header = boxes + fill
		loop = "        let bytes: []u8 = fill()\n        boxes[i % 2] = Box(data: bytes)\n"
		result = "boxes[1].data[0] - 7"
	case "entry_local_call":
		header = "var storage: []u8 = core.make_u8(16)\n" +
			`func sized(n: Int) -> []u8 uses alloc, mem:
    var bytes: []u8 = core.make_u8(n)
    bytes[0] = 7
    return bytes
`
		loop = "        storage = sized(i % 7 + 16)\n"
		result = "storage[0] - 7"
	default:
		panic(kind)
	}
	return header + fmt.Sprintf(`func main() -> Int uses alloc, mem:
    var i: Int = 0
    var bad: Int = 0
    while i < %d:
%s        i = i + 1
    return bad + %s + %d
`, iterations, loop, result, exit), uint64(iterations + 1)
}

var globalEntryKindsV15 = []string{"computed_struct_callee", "computed_struct_entry",
	"computed_string_callee", "computed_u8_callee", "wrap_named_callee", "wrap_named_entry",
	"entry_local_call"}

func TestGlobalOwnedEntryV15Native(t *testing.T) {
	t.Parallel()
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}
	for _, kind := range globalEntryKindsV15 {
		for _, optimize := range []bool{false, true} {
			t.Run(fmt.Sprintf("%s/opt-%t", kind, optimize), func(t *testing.T) {
				source, births := globalEntryLoopV15(kind, 1000, 0)
				path := buildGlobalRootsNativeV7(t, source, optimize)
				testkit.RequireGlobalOwnedNativeReleaseV7(t, path, 0, births)
			})
		}
		t.Run(kind+"/exit", func(t *testing.T) {
			source, births := globalEntryLoopV15(kind, 1000, 13)
			path := buildGlobalRootsNativeV7(t, source, false)
			testkit.RequireGlobalOwnedNativeReleaseV7(t, path, 13, births)
		})
	}
}

func TestGlobalOwnedEntryV15RSS(t *testing.T) {
	t.Parallel()
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}
	for _, kind := range globalEntryKindsV15 {
		t.Run(kind, func(t *testing.T) {
			var peaks [2]int64
			for i, count := range []int{1000, 2000} {
				source, births := globalEntryLoopV15(kind, count, 0)
				path := buildGlobalRootsNativeV7(t, source, false)
				peaks[i] = testkit.RequireGlobalOwnedNativePeakRSSV8(t, path, births)
			}
			if peaks[1] > peaks[0]+512 {
				t.Fatalf("native RSS grows from 1000 to 2000 iterations: %v KiB", peaks)
			}
		})
	}
}
