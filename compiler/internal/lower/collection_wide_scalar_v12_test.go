package lower

import (
	"testing"

	"tetra_language/compiler/internal/ir"
)

func TestCollectionWideScalarIRV12(t *testing.T) {
	for _, element := range []string{"u32", "i64"} {
		t.Run(element, func(t *testing.T) {
			source := `func main() -> Int uses alloc, mem:
    let values: []` + element + ` = core.collection_new<` + element + `>(4)
    return values.len - 4
`
			proof, fn := collectionOptionalSourceTextIRV4(t, source)
			if err := proof.validateIR(fn); err != nil {
				t.Fatal(err)
			}
			makeIndex := -1
			for index := range fn.Instrs {
				instr := fn.Instrs[index]
				if instr.Kind == ir.IRCollectionMakeV1 {
					if makeIndex >= 0 {
						t.Fatal("more than one wide scalar collection allocation")
					}
					makeIndex = index
					if instr.CollectionStride != 8 || len(instr.CollectionLiveOffsets) != 0 {
						t.Fatalf("collection layout = %#v", instr)
					}
				}
			}
			if makeIndex < 0 {
				t.Fatal("wide scalar collection allocation is missing")
			}
			mutated := fn
			mutated.Instrs = append([]ir.IRInstr(nil), fn.Instrs...)
			mutated.Instrs[makeIndex].CollectionStride = 4
			if err := VerifyFunc(mutated); err == nil {
				t.Fatal("invalid wide scalar stride was accepted")
			}
		})
	}
}
