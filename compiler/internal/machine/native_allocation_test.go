package machine

import (
	"testing"

	"tetra_language/compiler/internal/ir"
	"tetra_language/compiler/internal/ssair"
)

func TestNativeAllocationSeparatesBanksAndPreservesLiveValuesAtCalls(t *testing.T) {
	call := ir.IRInstr{Kind: ir.IRCall}
	plain := ir.IRInstr{}
	program := NativeFunction{
		Types:  []ssair.Type{ssair.TypeVoid, ssair.TypeI64, ssair.TypeF64, ssair.TypeF64, ssair.TypeI64},
		Blocks: []NativeBlock{{End: 5}},
		Ops: []NativeInstruction{
			{Encoding: &plain, Defs: []ssair.NativeValue{1, 2}},
			{Encoding: &call},
			{Encoding: &plain, Uses: []ssair.NativeValue{2}, Defs: []ssair.NativeValue{3}},
			{Encoding: &plain, Uses: []ssair.NativeValue{1}, Defs: []ssair.NativeValue{4}},
			{Encoding: &plain, Uses: []ssair.NativeValue{3, 4}},
		},
	}
	allocation, err := AllocateNative(&program, NativeRegisterSet{
		GPR: []PhysReg{"r10", "r12"}, XMM: []PhysReg{"xmm3"}, Volatile: []PhysReg{"r10", "xmm3"},
	}, func(op *NativeInstruction) bool { return op.Encoding.Kind == ir.IRCall }, nil)
	if err != nil {
		t.Fatal(err)
	}
	if homes := allocation.Homes; homes[1].Register != "r12" || homes[2].Register != "" ||
		homes[2].Spill < 0 || homes[3].Register != "xmm3" || homes[4].Register != homes[1].Register {
		t.Fatalf("incorrect native homes: %+v", homes)
	}
	if allocation.SpillSlots != 1 || len(allocation.Saved) != 1 || allocation.Saved[0] != "r12" {
		t.Fatalf("incorrect native frame: %+v", allocation)
	}
}

func TestLinearScanReusesSpillSlotsOnlyAfterTheirLastUse(t *testing.T) {
	intervals := []Interval{
		{Reg: "first", Start: 0, End: 3, Avoid: []PhysReg{"r10"}},
		{Reg: "overlap", Start: 3, End: 5, Avoid: []PhysReg{"r10"}},
		{Reg: "later", Start: 4, End: 6, Avoid: []PhysReg{"r10"}},
	}
	allocation, err := LinearScan(intervals, []PhysReg{"r10"})
	if err != nil {
		t.Fatal(err)
	}
	if len(allocation.Spills) != 3 || allocation.Spills["first"] != allocation.Spills["later"] ||
		allocation.Spills["overlap"] == allocation.Spills["first"] {
		t.Fatalf("incorrect spill reuse: %+v", allocation.Spills)
	}
}
