package lower

import (
	"testing"

	"tetra_language/compiler/internal/ir"
)

func TestReturnTryIslandProofRejectsChangedResultV2(t *testing.T) {
	for _, mutation := range []string{
		"none", "result", "status", "result-slot", "status-slot", "binding", "role",
		"missing-plan", "failed-status", "forced-success", "cyclic-cleanup", "escaped-capability",
		"conditional-replacement", "conditional-capability-copy", "duplicated-capability",
	} {
		t.Run(mutation, func(t *testing.T) {
			fn, binding, result := returnTryIslandProofFixtureV2()
			switch mutation {
			case "result":
				fn.Instrs[13] = ir.IRInstr{Kind: ir.IRConstI32}
			case "status":
				fn.Instrs[15].Imm = 1
			case "duplicated-capability":
				fn.Instrs[14] = ir.IRInstr{Kind: ir.IRLoadLocal, Local: 0}
			case "result-slot":
				fn.Instrs[16].IslandResultPlansV2[0].Slot = 1
			case "status-slot":
				fn.Instrs[16].IslandResultPlansV2[0].StatusSlot = 1
			case "binding":
				fn.Instrs[16].IslandResultPlansV2[0].Plan.BindingID = "different-owner"
			case "role":
				fn.Instrs[16].IslandResultPlansV2[0].Plan.Role = "produce"
			case "missing-plan":
				fn.Instrs[16].IslandResultPlansV2 = nil
			case "failed-status":
				fn.Instrs[8].Imm = 0
			case "forced-success":
				fn.Instrs[4] = ir.IRInstr{Kind: ir.IRConstI32}
			case "cyclic-cleanup":
				fn.Instrs[12] = ir.IRInstr{Kind: ir.IRJmp, Label: 1}
			case "escaped-capability":
				fn.Instrs[11] = ir.IRInstr{Kind: ir.IRLocalAddr, Local: 0}
			case "conditional-replacement", "conditional-capability-copy":
				value, local := ir.IRInstr{Kind: ir.IRConstI32}, 0
				if mutation == "conditional-capability-copy" {
					value, local = ir.IRInstr{Kind: ir.IRLoadLocal, Local: 0}, 3
				}
				branch := []ir.IRInstr{
					{Kind: ir.IRLoadLocal, Local: 3},
					{Kind: ir.IRJmpIfZero, Label: 2},
					value, {Kind: ir.IRStoreLocal, Local: local},
					{Kind: ir.IRLabel, Label: 2},
				}
				fn.Instrs = append(append(fn.Instrs[:11:11], branch...), fn.Instrs[13:]...)
			}
			got := canonicalThrowingIslandResultStoredV2(fn, 0, binding, result)
			if got != (mutation == "none") {
				t.Fatalf("return result proof accepted=%t", got)
			}
		})
	}
}

func TestReturnTryIslandProofJoinsCleanupBranchesV2(t *testing.T) {
	fn, binding, result := returnTryIslandProofFixtureV2()
	var branches []ir.IRInstr
	for i := 0; i < 48; i++ {
		branches = append(branches,
			ir.IRInstr{Kind: ir.IRLoadLocal, Local: 3},
			ir.IRInstr{Kind: ir.IRJmpIfZero, Label: i + 2},
			ir.IRInstr{Kind: ir.IRConstI32, Imm: 1},
			ir.IRInstr{Kind: ir.IRStoreLocal, Local: i + 4},
			ir.IRInstr{Kind: ir.IRLabel, Label: i + 2})
	}
	fn.LocalSlots += 48
	fn.Instrs = append(append(fn.Instrs[:11:11], branches...), fn.Instrs[13:]...)
	if !canonicalThrowingIslandResultStoredV2(fn, 0, binding, result) {
		t.Fatal("unrelated cleanup branches changed the returned capability")
	}
}

func returnTryIslandProofFixtureV2() (
	ir.IRFunc, canonicalReleaseBinding, ir.IRIslandResultPlanV2,
) {
	binding := canonicalReleaseBinding{local: -1, localName: "$return.owner", slots: 1}
	binding.binding.ID = "result-owner"
	result := ir.IRIslandResultPlanV2{Slot: 0, StatusSlot: 2,
		Plan: ir.IRReleasePlanRefV1{BindingID: binding.binding.ID, Role: "produce"}}
	returned := result
	returned.Plan.Role = "transfer"
	fn := ir.IRFunc{LocalSlots: 4, ReturnSlots: 3, Instrs: []ir.IRInstr{
		{Kind: ir.IRCall, RetSlots: 3},
		{Kind: ir.IRStoreLocal, Local: 2},
		{Kind: ir.IRStoreLocal, Local: 1},
		{Kind: ir.IRStoreLocal, Local: 0},
		{Kind: ir.IRLoadLocal, Local: 2},
		{Kind: ir.IRJmpIfZero, Label: 1},
		{Kind: ir.IRConstI32},
		{Kind: ir.IRLoadLocal, Local: 1},
		{Kind: ir.IRConstI32, Imm: 1},
		{Kind: ir.IRReturn},
		{Kind: ir.IRLabel, Label: 1},
		{Kind: ir.IRLoadLocal, Local: 3},
		{Kind: ir.IRStoreLocal, Local: 3},
		{Kind: ir.IRLoadLocal, Local: 0},
		{Kind: ir.IRConstI32},
		{Kind: ir.IRConstI32},
		{Kind: ir.IRReturn, IslandResultPlansV2: []ir.IRIslandResultPlanV2{returned}},
	}}
	return fn, binding, result
}
