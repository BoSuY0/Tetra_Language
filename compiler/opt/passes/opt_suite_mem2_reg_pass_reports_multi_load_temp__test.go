package opt

import (
	"testing"
	"tetra_language/compiler/ir/model"
)

func TestMem2RegPassReportsMultiLoadTempWithoutClaimingPromotion(t *testing.T) {
	prog := &ir.IRProgram{
		MainIndex: 0,
		MainName:  "main",
		Funcs: []ir.IRFunc{{
			Name:        "main",
			LocalSlots:  1,
			ReturnSlots: 1,
			Instrs: []ir.IRInstr{
				{Kind: ir.IRConstI32, Imm: 4},
				{Kind: ir.IRStoreLocal, Local: 0},
				{Kind: ir.IRLoadLocal, Local: 0},
				{Kind: ir.IRLoadLocal, Local: 0},
				{Kind: ir.IRAddI32},
				{Kind: ir.IRReturn},
			},
		}},
	}

	before := FormatProgram(prog)
	report, err := NewManager().Run(prog, Mem2RegPass())
	if err != nil {
		t.Fatalf("Run Mem2RegPass: %v", err)
	}
	row := report.Passes[0]
	if row.AfterDump != before {
		t.Fatalf(
			"multi-load local changed unexpectedly:\nbefore:\n%s\nafter:\n%s",
			before,
			row.AfterDump,
		)
	}
	if !hasDecision(row.Decisions, "not_promoted", "local_not_single_load") {
		t.Fatalf(
			"decisions = %#v, want explicit multi-load non-promotion",
			row.Decisions,
		)
	}
}

func singleAssignmentTempProgram() *ir.IRProgram {
	return &ir.IRProgram{
		MainIndex: 0,
		MainName:  "main",
		Funcs: []ir.IRFunc{{
			Name:        "main",
			LocalSlots:  1,
			ReturnSlots: 1,
			Instrs: []ir.IRInstr{
				{Kind: ir.IRConstI32, Imm: 4},
				{Kind: ir.IRConstI32, Imm: 5},
				{Kind: ir.IRAddI32},
				{Kind: ir.IRStoreLocal, Local: 0},
				{Kind: ir.IRLoadLocal, Local: 0},
				{Kind: ir.IRConstI32, Imm: 2},
				{Kind: ir.IRMulI32},
				{Kind: ir.IRReturn},
			},
		}},
	}
}
