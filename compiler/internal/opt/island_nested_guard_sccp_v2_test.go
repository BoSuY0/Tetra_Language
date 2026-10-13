package opt

import (
	"strings"
	"testing"

	"tetra_language/compiler/internal/ir"
	"tetra_language/compiler/internal/lower"
	"tetra_language/compiler/internal/validation"
)

func nestedIslandGuardSCCPProgramV2() *ir.IRProgram {
	ref := ir.IRReleasePlanRefV1{
		PlanID: "old-owner", PlanDigest: "checked-old-owner",
		Role: "drop", BindingID: "old-island",
	}
	release := ir.IRInstr{
		ReleasePlan: ref, LayoutID: "layout:island:v1",
		OwnershipDomain: ir.IROwnershipDomainIsland,
		ReleaseKind:     ir.IRReleaseKindIslandMappingV1,
	}
	drop, free := release, release
	drop.Kind, free.Kind = ir.IRDropOwned, ir.IRIslandFree
	return &ir.IRProgram{
		MainIndex: 0, MainName: "main",
		Funcs: []ir.IRFunc{{
			Name: "main", LocalSlots: 3, ReturnSlots: 1,
			Instrs: []ir.IRInstr{
				{Kind: ir.IRConstI32, Imm: 0}, {Kind: ir.IRStoreLocal, Local: 0},
				{Kind: ir.IRConstI32, Imm: 1}, {Kind: ir.IRStoreLocal, Local: 1},
				{Kind: ir.IRConstI32, Imm: 1}, {Kind: ir.IRStoreLocal, Local: 2},
				{Kind: ir.IRLoadLocal, Local: 2}, {Kind: ir.IRJmpIfZero, Label: 10},
				{Kind: ir.IRLoadLocal, Local: 1}, {Kind: ir.IRConstI32, Imm: 1},
				{Kind: ir.IRCmpEqI32}, {Kind: ir.IRJmpIfZero, Label: 10},
				{Kind: ir.IRLoadLocal, Local: 0}, drop, free,
				{Kind: ir.IRLabel, Label: 10},
				{Kind: ir.IRConstI32, Imm: 0}, {Kind: ir.IRJmpIfZero, Label: 20},
				{Kind: ir.IRConstI32, Imm: 7}, {Kind: ir.IRReturn},
				{Kind: ir.IRLabel, Label: 20},
				{Kind: ir.IRConstI32, Imm: 0}, {Kind: ir.IRReturn},
			},
		}},
	}
}

func TestSCCPPreservesNestedIslandPhysicalGuardsV2(t *testing.T) {
	program := nestedIslandGuardSCCPProgramV2()
	if err := lower.VerifyProgram(program); err != nil {
		t.Fatal(err)
	}
	protected := sccpReleaseGuardBranchesV2(program.Funcs[0].Instrs)
	if !protected[7] || !protected[11] || protected[17] || len(protected) != 2 {
		t.Fatalf("guarded branch sites = %#v", protected)
	}
	report, err := NewManager().Run(program, SCCPPass())
	if err != nil {
		t.Fatal(err)
	}
	if len(report.Passes) != 1 || !report.Passes[0].TranslationValidated {
		t.Fatalf("SCCP translation validation = %#v", report.Passes)
	}
	guardJumps, unrelatedJump := 0, 0
	for _, instr := range program.Funcs[0].Instrs {
		if instr.Kind == ir.IRJmpIfZero && instr.Label == 10 {
			guardJumps++
		}
		if instr.Kind == ir.IRJmpIfZero && instr.Label == 20 {
			unrelatedJump++
		}
	}
	if guardJumps != 2 || unrelatedJump != 0 {
		t.Fatalf("SCCP branch retention = guard %d unrelated %d",
			guardJumps, unrelatedJump)
	}
}

func TestSCCPNestedIslandGuardMutationsRemainRejectedV2(t *testing.T) {
	before := nestedIslandGuardSCCPProgramV2()
	for _, mutation := range []string{"optional-local", "enum-ordinal", "skip-target"} {
		t.Run(mutation, func(t *testing.T) {
			after := cloneProgram(before)
			ops := after.Funcs[0].Instrs
			switch mutation {
			case "optional-local":
				ops[6].Local = 1
			case "enum-ordinal":
				ops[9].Imm = 0
			case "skip-target":
				ops[11].Label = 20
			}
			if err := lower.VerifyProgram(after); err != nil {
				t.Fatal(err)
			}
			if _, err := validation.ValidateTranslation(before, after); err == nil ||
				!strings.Contains(err.Error(), "release guard changed") {
				t.Fatalf("%s escaped guard validation: %v", mutation, err)
			}
		})
	}
}

func TestSCCPGuardSiteRequiresClosedReleaseEdgeV2(t *testing.T) {
	for _, mutation := range []string{"missing-plan", "different-pair", "different-skip"} {
		t.Run(mutation, func(t *testing.T) {
			program := nestedIslandGuardSCCPProgramV2()
			ops := program.Funcs[0].Instrs
			switch mutation {
			case "missing-plan":
				ops[13].ReleasePlan.PlanDigest = ""
			case "different-pair":
				ops[14].ReleasePlan.BindingID = "another-owner"
			case "different-skip":
				ops[11].Label = 20
			}
			if guarded := sccpReleaseGuardBranchesV2(ops); len(guarded) != 0 {
				t.Fatalf("%s protected unbound branch sites: %#v", mutation, guarded)
			}
		})
	}
}
