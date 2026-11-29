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
