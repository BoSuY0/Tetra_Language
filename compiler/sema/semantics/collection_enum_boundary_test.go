package semantics_test

import (
	"strings"
	"testing"
)

// A consume parameter and a local bound to a whole call result are boundary
// roots: their slots are filled unless this function emptied them, a whole
// root moves on to another consume parameter or to the caller, and a put is
// admitted only into a slot this function emptied.
func TestCollectionEnumBoundaryRootsV18(t *testing.T) {
	holder := closureCollectionTransportHolderV16
	step := closureCollectionTransportHolderStepV16
	main := closureCollectionTransportMainV16
	for _, row := range []struct{ name, source, want string }{
		{"consume-forward", holder + `func inner(values: consume []Holder) -> Int:
    return values[0].cb()
func run(values: consume []Holder) -> Int:
    return inner(values)
` + step + "    return run(values) - 3\n" + main, ""},
		{"consume-return", holder + `func pass(values: consume []Holder) -> []Holder:
    return values
` + step + `    let back: []Holder = pass(values)
    return back[0].cb() - 3
` + main, ""},
		{"consume-read-twice", holder + `func run(values: consume []Holder) -> Int:
    let a: Int = values[0].cb()
    return values[0].cb() + a
` + step + "    return run(values) - 6\n" + main,
			"enum collection take requires a locally initialized stable slot"},
		{"result-put-filled", holder + `func make() -> []Holder uses alloc, mem:
    let text: String = "abc".copy()
    let callback: fn() -> Int = fn() -> Int:
        return text.len
    var values: []Holder = core.collection_new<Holder>(1)
    values[0] = Holder(cb: callback)
    return values
func step(i: Int) -> Int uses alloc, mem:
    let text: String = "abcd".copy()
    let callback: fn() -> Int = fn() -> Int:
        return text.len
    var values: []Holder = make()
    values[0] = Holder(cb: callback)
    return values[0].cb() - 4
` + main, "enum collection put into a boundary root requires a slot emptied by a local take"},
		{"borrow-move", holder + `func sink(values: consume []Holder) -> Int:
    return values.len
func run(values: borrow []Holder) -> Int:
    return sink(values)
` + step + "    return run(values) - 1\n" + main, "-"},
	} {
		t.Run(row.name, func(t *testing.T) {
			err := closureCollectionTransportCheckV16(t, row.source)
			switch {
			case row.want == "" && err != nil:
				t.Fatal(err)
			case row.want == "-" && err == nil:
				t.Fatal("a borrowed root moved to a consume parameter was admitted")
			case row.want != "" && row.want != "-" &&
				(err == nil || !strings.Contains(err.Error(), row.want)):
				t.Fatalf("want %q, got %v", row.want, err)
			}
		})
	}
}
