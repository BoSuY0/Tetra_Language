package opt

import (
	"reflect"
	"testing"

	"tetra_language/compiler/internal/ir"
)

func TestDeadStoreEliminationPreservesIslandLifetimeEndsV2(t *testing.T) {
	for _, boundary := range []ir.IRInstr{
		{Kind: ir.IRIslandFree},
		{Kind: ir.IRIslandReset},
		{Kind: ir.IRCall, ReleaseConsumePlan: ir.IRReleasePlanRefV1{PlanID: "consume"}},
		{Kind: ir.IRReturn, ReleaseTransferPlan: ir.IRReleasePlanRefV1{PlanID: "transfer"}},
	} {
		before := []ir.IRInstr{
			{Kind: ir.IRConstI32, Imm: 0},
			{Kind: ir.IRStoreLocal, Local: 2},
			boundary,
		}
		after, changed := eliminateSimpleDeadStores(before)
		if changed || !reflect.DeepEqual(before, after) {
			t.Fatalf("lifetime end removed at %#v: %#v", boundary, after)
		}
	}
	// Ordinary numeric dead stores remain removable.
	before := []ir.IRInstr{{Kind: ir.IRConstI32, Imm: 42}, {Kind: ir.IRStoreLocal, Local: 2}}
	if after, changed := eliminateSimpleDeadStores(before); !changed || len(after) != 0 {
		t.Fatalf("ordinary dead store retained: %#v", after)
	}
}

func TestInlineSmallPurePreservesReleaseAuthorityV2(t *testing.T) {
	for _, test := range []struct {
		name string
		edit func(*ir.IRProgram)
	}{
		{"caller-consume", func(p *ir.IRProgram) {
			for f := range p.Funcs {
				for i := range p.Funcs[f].Instrs {
					instr := &p.Funcs[f].Instrs[i]
					if instr.Kind == ir.IRCall {
						instr.ReleaseConsumePlan.PlanID = "consume"
					}
				}
			}
		}},
		{"callee-transfer", func(p *ir.IRProgram) {
			for f := range p.Funcs {
				fn := &p.Funcs[f]
				if fn.Name == "add" {
					fn.Instrs[len(fn.Instrs)-1].ReleaseTransferPlan.PlanID = "transfer"
				}
			}
		}},
		{"owned-entry", func(p *ir.IRProgram) {
			for f := range p.Funcs {
				if p.Funcs[f].Name == "add" {
					p.Funcs[f].OwnedParams = []ir.IROwnedParam{{
						Local: 0, LayoutID: "layout:island:v1",
						OwnershipDomain: ir.IROwnershipDomainIsland,
						ReleaseKind:     ir.IRReleaseKindIslandMappingV1,
					}}
				}
			}
		}},
	} {
		t.Run(test.name, func(t *testing.T) {
			program := inlineAddProgram()
			test.edit(program)
			report, err := NewManager().Run(program, InlineSmallPurePass())
			if err != nil {
				t.Fatal(err)
			}
			decision := requireDecision(t, report.Passes[0].Decisions, "not_inlined", "main", "add")
			if decision.Reason != "release_authority" {
				t.Fatalf("decision = %#v", decision)
			}
		})
	}
}

func TestInlineSmallPureCannotPromoteReleaseWrapperV2(t *testing.T) {
	fn := ir.IRFunc{Name: "wrapper", ParamSlots: 1, LocalSlots: 1, ReturnSlots: 1,
		Instrs: []ir.IRInstr{
			{Kind: ir.IRLoadLocal, Local: 0},
			{Kind: ir.IRCall, Name: "inner", ArgSlots: 1, RetSlots: 1},
			{Kind: ir.IRReturn, ReleaseTransferPlan: ir.IRReleasePlanRefV1{PlanID: "transfer"}},
		}}
	candidate, ok := analyzeInlineWrapperCandidate(fn, map[string]inlineCandidate{
		"inner": {ok: true, bodyInstrs: 1},
	})
	if ok || candidate.reason != "release_authority" {
		t.Fatalf("release wrapper candidate = %#v, %t", candidate, ok)
	}
}
