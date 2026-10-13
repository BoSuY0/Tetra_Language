package opt

import (
	"strings"
	"testing"

	"tetra_language/compiler/internal/ir"
)

func TestManagerRejectsIslandResultMetadataMutationV2(t *testing.T) {
	for _, mutation := range []string{"plan", "guard"} {
		t.Run(mutation, func(t *testing.T) {
			program := validTinyProgram()
			program.Funcs = append(program.Funcs, ir.IRFunc{
				Name: "guarded", ReturnSlots: 2,
				Instrs: []ir.IRInstr{
					{Kind: ir.IRConstI32, Imm: 42},
					{Kind: ir.IRConstI32, Imm: 1},
					{Kind: ir.IRReturn, IslandResultPlansV2: []ir.IRIslandResultPlanV2{{
						Slot: 0, Plan: ir.IRReleasePlanRefV1{PlanID: "owner", Role: "transfer",
							DescriptorAction: "release_island"},
						Guards: []ir.IRIslandResultGuardV2{{Slot: 1,
							Kind: ir.IRIslandResultEnumTagEqV2, ExpectedOrdinal: 1}},
					}}},
				},
			})
			if _, err := NewManager().Run(program, p17ContractTestPass("unchanged-result")); err != nil {
				t.Fatal(err)
			}
			pass := p17ContractTestPass("mutated-result")
			pass.Run = func(ctx *PassContext) error {
				for f := range ctx.Program.Funcs {
					for i := range ctx.Program.Funcs[f].Instrs {
						plans := ctx.Program.Funcs[f].Instrs[i].IslandResultPlansV2
						if len(plans) == 0 {
							continue
						}
						if mutation == "plan" {
							plans[0].Plan.PlanID = "different-owner"
						} else {
							plans[0].Guards[0].ExpectedOrdinal = 0
						}
					}
				}
				return nil
			}
			_, err := NewManager().Run(program, pass)
			if err == nil || !strings.Contains(err.Error(), "release authority changed") {
				t.Fatalf("authority mutation escaped the snapshot: %v", err)
			}
		})
	}
}

func TestOptimizerSnapshotOwnsIslandEntryMetadataV2(t *testing.T) {
	before := &ir.IRProgram{Funcs: []ir.IRFunc{{OwnedParams: []ir.IROwnedParam{{Local: 1}}}}}
	after := cloneProgram(before)
	after.Funcs[0].OwnedParams[0].Local = 2
	if before.Funcs[0].OwnedParams[0].Local != 1 {
		t.Fatal("optimizer mutated the entry authority in its input snapshot")
	}
}
