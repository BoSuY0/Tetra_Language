package opt

import (
	"testing"

	"tetra_language/compiler/internal/ir"
)

func TestInlineAllocationHeaderSurvivesScalarPasses(t *testing.T) {
	for _, pass := range RegisteredPasses() {
		t.Run(pass.Name, func(t *testing.T) {
			ref := ir.IRReleasePlanRefV1{PlanID: "birth", Role: "produce", BindingID: "slice"}
			program := &ir.IRProgram{MainName: "main", Funcs: []ir.IRFunc{{
				Name: "main", LocalSlots: 5, ReturnSlots: 1,
				Instrs: []ir.IRInstr{
					{Kind: ir.IRConstI32, Imm: 19},
					{Kind: ir.IRMakeSliceU8, ReleasePlan: ref, HasOwnerToken: true, OwnerTokenLocal: 4},
					{Kind: ir.IRStoreLocal, Local: 1}, {Kind: ir.IRStoreLocal, Local: 0},
					{Kind: ir.IRLoadLocal, Local: 0}, {Kind: ir.IRLoadLocal, Local: 1},
					{Kind: ir.IRStoreLocal, Local: 3}, {Kind: ir.IRStoreLocal, Local: 2},
					{Kind: ir.IRLoadLocal, Local: 3}, {Kind: ir.IRReturn},
				},
			}}}
			if _, err := NewManager().Run(program, pass); err != nil {
				t.Fatal(err)
			}
			found := false
			instrs := program.Funcs[0].Instrs
			for i, instr := range instrs {
				if instr.ReleasePlan != ref {
					continue
				}
				found = i+2 < len(instrs) &&
					instrs[i+1].Kind == ir.IRStoreLocal && instrs[i+1].Local == 1 &&
					instrs[i+2].Kind == ir.IRStoreLocal && instrs[i+2].Local == 0
			}
			if !found {
				t.Fatal("scalar pass removed or rebound the authenticated allocation header")
			}
		})
	}
}
