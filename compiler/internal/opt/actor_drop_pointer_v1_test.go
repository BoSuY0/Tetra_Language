package opt

import (
	"reflect"
	"testing"

	"tetra_language/compiler/internal/ir"
)

func TestActorDropPointerLocalSurvivesScalarPasses(t *testing.T) {
	for _, pass := range RegisteredPasses() {
		t.Run(pass.Name, func(t *testing.T) {
			ref := ir.IRReleasePlanRefV1{PlanID: "drop", Role: "drop", BindingID: "slice"}
			program := &ir.IRProgram{MainName: "drop", Funcs: []ir.IRFunc{{
				Name: "drop", ParamSlots: 2, LocalSlots: 3, ReturnSlots: 1,
				Instrs: []ir.IRInstr{
					{Kind: ir.IRLoadLocal, Local: 0}, {Kind: ir.IRStoreLocal, Local: 2},
					{Kind: ir.IRLoadLocal, Local: 2},
					{Kind: ir.IRDropOwned, ReleasePlan: ref, HasOwnerToken: true, OwnerTokenLocal: 1},
					{Kind: ir.IRReleaseAllocation, ReleasePlan: ref,
						HasOwnerToken: true, OwnerTokenLocal: 1},
					{Kind: ir.IRConstI32}, {Kind: ir.IRReturn},
				},
			}}}
			before := append([]ir.IRInstr(nil), program.Funcs[0].Instrs...)
			if _, err := NewManager().Run(program, pass); err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(program.Funcs[0].Instrs, before) {
				t.Fatal("scalar pass rewrote the source-bound drop pointer local")
			}
		})
	}
}
