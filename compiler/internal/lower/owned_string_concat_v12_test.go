package lower

import (
	"testing"

	"tetra_language/compiler/internal/ir"
)

func TestOwnedStringConcatIRV12(t *testing.T) {
	proof, fn := collectionOptionalSourceTextIRV4(t, `func main() -> Int uses alloc, mem:
    let first: String = "abc".copy()
    let second: String = "def".copy()
    let joined: String = first + second
    return joined.len - 6
`)
	if err := proof.validateIR(fn); err != nil {
		t.Fatal(err)
	}
	concatMake := -1
	loads, stores := 0, 0
	for index, instr := range fn.Instrs {
		if instr.Pos.Line != 4 {
			continue
		}
		switch instr.Kind {
		case ir.IRMakeSliceU8:
			if concatMake >= 0 {
				t.Fatal("String concatenation emitted more than one allocation")
			}
			concatMake = index
			if instr.ReleasePlan.PlanID == "" || !instr.HasOwnerToken {
				t.Fatalf("String concatenation allocation has no release birth: %#v", instr)
			}
		case ir.IRIndexLoadU8, ir.IRIndexLoadU8Unchecked:
			loads++
		case ir.IRIndexStoreU8:
			stores++
		}
	}
	if concatMake < 0 || loads != 2 || stores != 2 {
		t.Fatalf("String concatenation IR make=%d loads=%d stores=%d", concatMake, loads, stores)
	}
	mutated := fn
	mutated.Instrs = append([]ir.IRInstr(nil), fn.Instrs...)
	mutated.Instrs[concatMake].ReleasePlan = ir.IRReleasePlanRefV1{}
	if err := proof.validateIR(mutated); err == nil {
		t.Fatal("String concatenation allocation without release birth was accepted")
	}
}
