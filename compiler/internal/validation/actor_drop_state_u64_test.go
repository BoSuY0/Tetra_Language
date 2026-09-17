package validation

import (
	"testing"

	"tetra_language/compiler/internal/ir"
)

func TestActorDropStateEvidenceIncludesAllConstantBits(t *testing.T) {
	program := func(value uint64) *ir.IRProgram {
		return &ir.IRProgram{MainName: "main", Funcs: []ir.IRFunc{{
			Name: "main", ReturnSlots: 1,
			Instrs: []ir.IRInstr{{Kind: ir.IRConstU64, ImmU64: value}, {Kind: ir.IRReturn}},
		}}}
	}
	before, after := program(1<<32), program(1<<63)
	if stableIRHash(before) == stableIRHash(after) {
		t.Fatal("different full-width state words shared an evidence hash")
	}
	if _, err := ValidateTranslation(before, after); err == nil {
		t.Fatal("translation validation accepted changed upper bits")
	}
	report, err := ValidateTranslation(before, program(1<<32))
	if err != nil || report.SemanticLocalChecks != 1 {
		t.Fatalf("unchanged u64 word lacks semantic proof: report=%+v error=%v", report, err)
	}
}
