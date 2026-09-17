package opt

import (
	"testing"

	"tetra_language/compiler/internal/ir"
)

func TestCloneProgramOwnsMultipleConsumePlanStorage(t *testing.T) {
	program := &ir.IRProgram{Funcs: []ir.IRFunc{{Name: "main", Instrs: []ir.IRInstr{{
		Kind: ir.IRCall, Name: "consume_two",
		ReleaseConsumePlans: []ir.IRReleasePlanRefV1{{PlanID: "first"}, {PlanID: "second"}},
	}}}}}
	copy := cloneProgram(program)
	copy.Funcs[0].Instrs[0].ReleaseConsumePlans[1].PlanID = "changed"
	if program.Funcs[0].Instrs[0].ReleaseConsumePlans[1].PlanID != "second" {
		t.Fatal("optimizer snapshot aliases mutable consume plan storage")
	}
	if !hasReleaseAuthority(program.Funcs[0].Instrs[0]) {
		t.Fatal("multiple consume plans lack optimizer authority protection")
	}
}
