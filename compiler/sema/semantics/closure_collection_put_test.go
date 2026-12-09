package semantics_test

import (
	"strings"
	"testing"

	"tetra_language/compiler"
)

const closureCollectionHolderV14 = `struct Holder:
    cb: fn() -> Int
`

func checkClosureCollectionV14(t *testing.T, source string) error {
	t.Helper()
	_, err := compiler.CheckWorldOpt(closureWorldV7(t, closureCollectionHolderV14+source),
		compiler.CheckOptions{
			RequireMain: true, CanonicalAggregateReleaseV1: true, ExplicitMemoryRuntimeV2: true,
		})
	return err
}

func TestClosureCollectionDirectRecordPutV14(t *testing.T) {
	for _, row := range []struct {
		name   string
		source string
	}{
		{"bytes-literal-index", `func main() -> Int uses alloc, mem:
    let data: []u8 = core.make_u8(8)
    let callback: fn() -> Int = fn() -> Int:
        return data.len
    var values: []Holder = core.collection_new<Holder>(1)
    values[0] = Holder(cb: callback)
    return values[0].cb()
`},
		{"string-local-index", `func main() -> Int uses alloc, mem:
    let text: String = "abc".copy()
    let callback: fn() -> Int = fn() -> Int:
        return text.len
    let slot: Int = 0
    var values: []Holder = core.collection_new<Holder>(1)
    values[slot] = Holder(cb: callback)
    let moved: Holder = values[slot]
    return moved.cb()
`},
	} {
		t.Run(row.name, func(t *testing.T) {
			if err := checkClosureCollectionV14(t, row.source); err != nil {
				t.Fatalf("direct closure record put refused: %v", err)
			}
		})
	}
}

func TestClosureCollectionKeptRefusalsV14(t *testing.T) {
	for _, row := range []struct {
		name   string
		source string
		want   string
	}{
		{"computed-index", `func pick(i: Int) -> Int:
    return i
func main() -> Int uses alloc, mem:
    let data: []u8 = core.make_u8(8)
    let callback: fn() -> Int = fn() -> Int:
        return data.len
    var values: []Holder = core.collection_new<Holder>(1)
    values[pick(0)] = Holder(cb: callback)
    return values[0].cb()
`, "enum collection put requires a named case local"},
		{"nested-record-literal", `struct Outer:
    inner: Holder
func main() -> Int uses alloc, mem:
    let data: []u8 = core.make_u8(8)
    let callback: fn() -> Int = fn() -> Int:
        return data.len
    var values: []Outer = core.collection_new<Outer>(1)
    values[0] = Outer(inner: Holder(cb: callback))
    return 0
`, "enum collection put requires a named case local"},
		{"aliasing-element-copy", `func main() -> Int uses alloc, mem:
    let data: []u8 = core.make_u8(8)
    let callback: fn() -> Int = fn() -> Int:
        return data.len
    let holder: Holder = Holder(cb: callback)
    var values: []Holder = core.collection_new<Holder>(1)
    values[0] = holder
    let first: Holder = values[0]
    let second: Holder = values[0]
    return first.cb() + second.cb()
`, "enum collection take requires a locally initialized stable slot"},
		{"use-after-put", `func main() -> Int uses alloc, mem:
    let data: []u8 = core.make_u8(8)
    let callback: fn() -> Int = fn() -> Int:
        return data.len
    var values: []fn() -> Int = core.collection_new<fn() -> Int>(1)
    values[0] = callback
    let again: Int = callback()
    let call: fn() -> Int = values[0]
    return call() + again
`, "managed closure 'callback' was dropped or consumed"},
		{"second-direct-put", `func main() -> Int uses alloc, mem:
    let data: []u8 = core.make_u8(8)
    let callback: fn() -> Int = fn() -> Int:
        return data.len
    var values: []Holder = core.collection_new<Holder>(2)
    values[0] = Holder(cb: callback)
    values[1] = Holder(cb: callback)
    return values[0].cb()
`, "managed closure 'callback' was dropped or consumed"},
		{"borrowed-capture", `func run(data: borrow []u8) -> Int uses alloc, mem:
    let callback: fn() -> Int = fn() -> Int:
        return data.len
    var values: []Holder = core.collection_new<Holder>(1)
    values[0] = Holder(cb: callback)
    return values[0].cb()
func main() -> Int uses alloc, mem:
    let data: []u8 = core.make_u8(8)
    return run(data)
`, "slice element type 'Holder' is not supported"},
	} {
		t.Run(row.name, func(t *testing.T) {
			err := checkClosureCollectionV14(t, row.source)
			if err == nil || !strings.Contains(err.Error(), row.want) {
				t.Fatalf("error=%v, want %q", err, row.want)
			}
		})
	}
}
