package semantics_test

import (
	"strings"
	"testing"
)

// Leafless closure elements (an Int capture) check on the explicit v2 lane;
// a tag-only carrier and a nested leafless backing stay refused.
func TestClosureCollectionLeaflessV15(t *testing.T) {
	for _, row := range []struct {
		name   string
		source string
		want   string
	}{
		{"record-int-capture", `func main() -> Int uses alloc, mem:
    let k: Int = 7
    let callback: fn() -> Int = fn() -> Int:
        return k
    var values: []Holder = core.collection_new<Holder>(1)
    values[0] = Holder(cb: callback)
    return values[0].cb()
`, ""},
		{"function-element-int-capture", `func main() -> Int uses alloc, mem:
    let k: Int = 7
    let callback: fn() -> Int = fn() -> Int:
        return k
    var values: []fn() -> Int = core.collection_new<fn() -> Int>(1)
    values[0] = callback
    let call: fn() -> Int = values[0]
    return call()
`, ""},
		{"read-after-take", `func main() -> Int uses alloc, mem:
    let k: Int = 7
    let callback: fn() -> Int = fn() -> Int:
        return k
    var values: []Holder = core.collection_new<Holder>(1)
    values[0] = Holder(cb: callback)
    let moved: Holder = values[0]
    let again: Holder = values[0]
    return moved.cb() + again.cb()
`, "enum collection take requires a locally initialized stable slot"},
		{"tag-only-function-element", `func main() -> Int uses alloc, mem:
    let callback: fn() -> Int = fn() -> Int:
        return 5
    var values: []fn() -> Int = core.collection_new<fn() -> Int>(1)
    values[0] = callback
    let call: fn() -> Int = values[0]
    return call()
`, "requires an owning case and a tag"},
		{"nested-leafless-backing", `func main() -> Int uses alloc, mem:
    let k: Int = 7
    let callback: fn() -> Int = fn() -> Int:
        return k
    var inner: []Holder = core.collection_new<Holder>(1)
    inner[0] = Holder(cb: callback)
    var outer: [][]Holder = core.collection_new<[]Holder>(1)
    outer[0] = inner
    return 0
`, "closure fields in collections need guarded struct-field element release"},
	} {
		t.Run(row.name, func(t *testing.T) {
			err := checkClosureCollectionV14(t, row.source)
			if row.want == "" {
				if err != nil {
					t.Fatalf("leafless closure element was refused: %v", err)
				}
				return
			}
			if err == nil || !strings.Contains(err.Error(), row.want) {
				t.Fatalf("error=%v, want %q", err, row.want)
			}
		})
	}
}
