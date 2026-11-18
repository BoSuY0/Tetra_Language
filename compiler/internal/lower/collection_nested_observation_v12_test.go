package lower

import (
	"testing"

	"tetra_language/compiler/internal/ir"
)

func TestCollectionNestedObservationIRV12(t *testing.T) {
	proof, fn := collectionOptionalSourceTextIRV4(t, `func fill() -> []u8 uses alloc, mem:
    return core.make_u8(8)
func main() -> Int uses alloc, mem:
    var outer: [][][]u8 = core.collection_new<[][]u8>(2)
    var inner: [][]u8 = core.collection_new<[]u8>(2)
    let bytes: []u8 = fill()
    inner[0] = bytes
    outer[0] = inner
    return outer[0][0].len - 8
`)
	if err := proof.validateIR(fn); err != nil {
		t.Fatal(err)
	}
	loads, nestedLoads, takes := 0, 0, 0
	for _, instr := range fn.Instrs {
		if instr.Pos.Line != 9 {
			continue
		}
		switch instr.Kind {
		case ir.IRCollectionLoadV1:
			loads++
			if instr.CollectionNestedV7 != nil {
				nestedLoads++
			}
		case ir.IRCollectionTakeV1:
			takes++
		}
	}
	if loads != 2 || nestedLoads != 1 || takes != 0 {
		t.Fatalf("nested observation loads=%d nested=%d takes=%d", loads, nestedLoads, takes)
	}
}
