package validation

import (
	"testing"

	"tetra_language/compiler/internal/ir"
)

func TestActorDropStateMutationTranslationBindsBitIndex(t *testing.T) {
	makeProgram := func(bit int32) *ir.IRProgram {
		return &ir.IRProgram{MainName: "main", Funcs: []ir.IRFunc{{Name: "main", ReturnSlots: 1,
			Instrs: []ir.IRInstr{{Kind: ir.IRConstU64, ImmU64: ^uint64(0)},
				{Kind: ir.IRClearBitI64, Imm: bit}, {Kind: ir.IRReturn}},
		}}}
	}
	before := makeProgram(63)
	if _, err := ValidateTranslation(before, makeProgram(63)); err != nil {
		t.Fatal(err)
	}
	if _, err := ValidateTranslation(before, makeProgram(31)); err == nil {
		t.Fatal("translation accepted clearing a different live-state bit")
	}
	if stableIRHash(before) == stableIRHash(makeProgram(31)) {
		t.Fatal("different live-state mutations have the same evidence hash")
	}
}
