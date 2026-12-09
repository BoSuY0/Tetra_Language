package semantics

import (
	"strings"
	"testing"
)

const globalEntryFillV14 = `func fill() -> []u8 uses alloc, mem:
    var bytes: []u8 = core.make_u8(64)
    bytes[0] = 7
    return bytes
`

func TestGlobalOwnedEntryV14Admitted(t *testing.T) {
	box := "struct Box:\n    data: []u8\n"
	for _, row := range []struct{ name, source string }{
		{"struct_callee", box + `var box: Box = Box(data: core.make_u8(16))
` + globalEntryFillV14 + `func step() -> Int uses alloc, mem:
    box = Box(data: fill())
    return box.data[0] - 7
func main() -> Int uses alloc, mem:
    var i: Int = 0
    var bad: Int = 0
    while i < 4:
        bad = bad + step()
        i = i + 1
    return bad
`},
		{"struct_entry_loop", box + `var box: Box = Box(data: core.make_u8(16))
` + globalEntryFillV14 + `func main() -> Int uses alloc, mem:
    var i: Int = 0
    while i < 4:
        box = Box(data: fill())
        i = i + 1
    return box.data[0] - 7
`},
		{"u8_entry_loop", `var storage: []u8 = core.make_u8(16)
` + globalEntryFillV14 + `func main() -> Int uses alloc, mem:
    var i: Int = 0
    while i < 4:
        storage = fill()
        i = i + 1
    return storage[0] - 7
`},
		{"u8_entry_conditional", `var storage: []u8 = core.make_u8(16)
` + globalEntryFillV14 + `func main() -> Int uses alloc, mem:
    var i: Int = 0
    while i < 4:
        if i % 2 == 0:
            storage = fill()
        i = i + 1
    return storage[0] - 7
`},
		{"struct_collection_callee", box + `var boxes: []Box = core.collection_new<Box>(2)
` + globalEntryFillV14 + `func step(slot: Int) -> Int uses alloc, mem:
    boxes[slot] = Box(data: fill())
    return boxes[slot].data[0] - 7
func main() -> Int uses alloc, mem:
    var i: Int = 0
    var bad: Int = 0
    while i < 4:
        bad = bad + step(0)
        i = i + 1
    return bad
`},
		{"struct_collection_entry_loop", box + `var boxes: []Box = core.collection_new<Box>(2)
` + globalEntryFillV14 + `func main() -> Int uses alloc, mem:
    var i: Int = 0
    while i < 4:
        boxes[1] = Box(data: fill())
        i = i + 1
    return boxes[1].data[0] - 7
`},
	} {
		t.Run(row.name, func(t *testing.T) {
			if _, _, err := checkGlobalRootsSourceV7(t, row.source, true, true); err != nil {
				t.Fatalf("check: %v", err)
			}
		})
	}
}

// The V15 residue (global_owned_entry_v15_test.go) admits the named-owner
// literal, the computed index and the entry-local scalar argument that
// these refusals once covered.
func TestGlobalOwnedEntryV14Refusals(t *testing.T) {
	box := "struct Box:\n    data: []u8\n"
	for _, row := range []struct{ name, source, diagnostic string }{
		{"omitted_struct_root", box + `var box: Box
` + globalEntryFillV14 + `func main() -> Int uses alloc, mem:
    box = Box(data: fill())
    return box.data[0] - 7
`, "owned global 'box' type 'app.main.Box' requires a complete initializer"},
		{"reserved_put_prefix", box + `var boxes: []Box = core.collection_new<Box>(2)
func main() -> Int uses alloc, mem:
    let __tetra_global_put_v14_0: Int = 0
    return __tetra_global_put_v14_0
`, "reserved global put name prefix"},
		{"reserved_replace_prefix", `var storage: []u8 = core.make_u8(16)
func __tetra_global_replace_v14_0() -> Int:
    return 0
func main() -> Int uses alloc, mem:
    return __tetra_global_replace_v14_0()
`, "reserved global replace name prefix"},
		{"reserved_replace_global_prefix", `var storage: []u8 = core.make_u8(16)
var __tetra_global_replace_v14_0: Int = 0
func main() -> Int uses alloc, mem:
    return 0
`, "reserved global replace name prefix"},
		{"u8_entry_loop_closure_shadows_callee", `var storage: []u8 = core.make_u8(16)
func fill(n: Int) -> []u8 uses alloc, mem:
    var bytes: []u8 = core.make_u8(64)
    bytes[0] = 7
    return bytes
func other(n: Int) -> []u8 uses alloc, mem:
    var bytes: []u8 = core.make_u8(64)
    bytes[0] = 9
    return bytes
func main() -> Int uses alloc, mem:
    let fill: fn(Int) -> []u8 uses alloc, mem = other
    var i: Int = 0
    while i < 3:
        storage = fill(3)
        i = i + 1
    return storage[0]
`, "release lifecycle unsupported: control flow"},
	} {
		t.Run(row.name, func(t *testing.T) {
			_, _, err := checkGlobalRootsSourceV7(t, row.source, true, true)
			if err == nil || !strings.Contains(err.Error(), row.diagnostic) {
				t.Fatalf("check = %v, want %q", err, row.diagnostic)
			}
		})
	}
}

const globalEntryBoxV15 = "struct Box:\n    data: []u8\n"

const globalEntryBoxesV15 = globalEntryBoxV15 +
	"var boxes: []Box = core.collection_new<Box>(2)\n" + globalEntryFillV14

const globalEntrySizedV15 = `var storage: []u8 = core.make_u8(16)
func sized(size: Int) -> []u8 uses alloc, mem:
    return core.make_u8(size)
`

func TestGlobalOwnedEntryV15Admitted(t *testing.T) {
	for _, row := range []struct{ name, source string }{
		{"computed_index_entry", globalEntryBoxesV15 + `func main() -> Int uses alloc, mem:
    var i: Int = 0
    boxes[i + 1] = Box(data: fill())
    return 0
`},
		{"computed_index_entry_loop", globalEntryBoxesV15 + `func main() -> Int uses alloc, mem:
    var i: Int = 0
    while i < 4:
        boxes[i % 2] = Box(data: fill())
        i = i + 1
    return boxes[1].data[0] - 7
`},
		{"computed_index_callee", globalEntryBoxesV15 + `func step(i: Int) -> Int uses alloc, mem:
    boxes[(i + 1) % 2] = Box(data: fill())
    return 0
func main() -> Int uses alloc, mem:
    return step(3)
`},
		{"string_producer_put", `var names: []String = core.collection_new<String>(2)
func step(i: Int) -> Int uses alloc, mem:
    names[i - i + 1] = "abcd".copy()
    return names[1].len - 4
func main() -> Int uses alloc, mem:
    return step(2)
`},
		{"u8_producer_put", `var bufs: [][]u8 = core.collection_new<[]u8>(2)
` + globalEntryFillV14 + `func step(i: Int) -> Int uses alloc, mem:
    bufs[i * 3 % 2] = fill()
    return bufs[i * 3 % 2][0] - 7
func main() -> Int uses alloc, mem:
    return step(1)
`},
		{"named_owner_literal", globalEntryBoxesV15 + `func main() -> Int uses alloc, mem:
    let bytes: []u8 = fill()
    boxes[0] = Box(data: bytes)
    return 0
`},
		{"named_owner_literal_loop_index", globalEntryBoxesV15 + `func main() -> Int uses alloc, mem:
    var i: Int = 0
    while i < 4:
        let bytes: []u8 = fill()
        boxes[i % 2] = Box(data: bytes)
        i = i + 1
    return boxes[1].data[0] - 7
`},
		{"entry_loop_local_argument", globalEntrySizedV15 + `func main() -> Int uses alloc, mem:
    var i: Int = 0
    while i < 4:
        storage = sized(i + 16)
        i = i + 1
    return storage.len - 19
`},
		{"entry_loop_mixed_arguments", `var storage: []u8 = core.make_u8(16)
func sized(size: Int, extra: Int, fill: Bool) -> []u8 uses alloc, mem:
    return core.make_u8(size + extra)
func main() -> Int uses alloc, mem:
    var i: Int = 0
    while i < 4:
        let n: Int = i * 2
        if n > 2:
            storage = sized(16, n - 1, true)
        i = i + 1
    return storage.len - 21
`},
	} {
		t.Run(row.name, func(t *testing.T) {
			if _, _, err := checkGlobalRootsSourceV7(t, row.source, true, true); err != nil {
				t.Fatalf("check: %v", err)
			}
		})
	}
}

func TestGlobalOwnedEntryV15Refusals(t *testing.T) {
	const put = "collection put requires a named owned element with checked transfer authority"
	const flow = "release lifecycle unsupported: control flow"
	for _, row := range []struct{ name, source, diagnostic string }{
		{"index_call", globalEntryBoxesV15 + `func pick() -> Int:
    return 1
func main() -> Int uses alloc, mem:
    boxes[pick()] = Box(data: fill())
    return 0
`, put},
		{"index_reads_global", globalEntryBoxV15 + "var slot: Int = 1\n" +
			globalEntryBoxesV15[len(globalEntryBoxV15):] +
			`func step() -> Int uses alloc, mem:
    boxes[slot] = Box(data: fill())
    return 0
func main() -> Int uses alloc, mem:
    return step()
`, put},
		{"index_inout_argument", globalEntryBoxesV15 + `func bump(n: inout Int) -> []u8 uses alloc, mem:
    n = 0
    return fill()
func step(k: Int) -> Int uses alloc, mem:
    var j: Int = k
    boxes[j] = Box(data: bump(j))
    return 0
func main() -> Int uses alloc, mem:
    return step(1)
`, put},
		{"index_variable_divisor", globalEntryBoxesV15 +
			`func step(i: Int, j: Int) -> Int uses alloc, mem:
    boxes[i % j] = Box(data: fill())
    return 0
func main() -> Int uses alloc, mem:
    return step(3, 2)
`, put},
		{"index_with_local_closure_source", globalEntryBoxesV15 + `func main() -> Int uses alloc, mem:
    let make: fn() -> []u8 uses alloc, mem = fill
    var i: Int = 0
    boxes[i + 1] = Box(data: make())
    return 0
`, put},
		{"literal_wraps_root", globalEntryBoxV15 + "var storage: []u8 = core.make_u8(16)\n" +
			globalEntryBoxesV15[len(globalEntryBoxV15):] +
			`func main() -> Int uses alloc, mem:
    boxes[0] = Box(data: storage)
    return 0
`, "a process root cannot move into an aggregate"},
		{"entry_loop_argument_reads_root", globalEntrySizedV15 + `func main() -> Int uses alloc, mem:
    var i: Int = 0
    while i < 4:
        storage = sized(storage.len + 1)
        i = i + 1
    return storage.len - 20
`, flow},
		{"entry_loop_argument_calls", globalEntrySizedV15 + `func next(i: Int) -> Int:
    return i + 16
func main() -> Int uses alloc, mem:
    var i: Int = 0
    while i < 4:
        storage = sized(next(i))
        i = i + 1
    return storage.len - 19
`, flow},
		{"entry_loop_borrowed_slice_argument", `var storage: []u8 = core.make_u8(16)
func copied(src: []u8) -> []u8 uses alloc, mem:
    return core.make_u8(src.len)
func main() -> Int uses alloc, mem:
    let other: []u8 = core.make_u8(8)
    var i: Int = 0
    while i < 4:
        storage = copied(other)
        i = i + 1
    return storage.len - 8
`, flow},
	} {
		t.Run(row.name, func(t *testing.T) {
			_, _, err := checkGlobalRootsSourceV7(t, row.source, true, true)
			if err == nil || !strings.Contains(err.Error(), row.diagnostic) {
				t.Fatalf("check = %v, want %q", err, row.diagnostic)
			}
		})
	}
}
