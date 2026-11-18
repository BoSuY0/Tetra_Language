package lower

import (
	"testing"

	"tetra_language/compiler/internal/ir"
)

func TestClosureDirectRecordObservationV12(t *testing.T) {
	const source = `struct Holder:
    cb: fn() -> Int
func main() -> Int uses alloc, mem:
    let data: []u8 = core.make_u8(4)
    let callback: fn() -> Int = fn() -> Int:
        return data.len
    let holder: Holder = Holder(cb: callback)
    var values: []Holder = core.collection_new<Holder>(1)
    values[0] = holder
    return values[0].cb()
`
	proof, fn := collectionOptionalSourceTextIRV4(t, source)
	seenTake := false
	for index := range fn.Instrs {
		if fn.Instrs[index].Kind == ir.IRCollectionTakeV1 &&
			fn.Instrs[index].CollectionEnumV7 != nil {
			seenTake = true
		}
	}
	if !seenTake {
		t.Fatal("direct closure-field observation did not materialize one guarded collection take")
	}
	if err := proof.validateIR(fn); err != nil {
		t.Fatal(err)
	}
}
