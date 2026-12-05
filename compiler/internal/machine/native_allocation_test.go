package machine

import (
	"testing"

	"tetra_language/compiler/internal/ir"
	"tetra_language/compiler/internal/ssair"
)

func TestNativeAllocationAliasesOnlyLoadsThatPrecedeTheNextWrite(t *testing.T) {
	read := &ir.IRInstr{Kind: ir.IRLoadLocal, Local: 1}
	program := NativeFunction{
		Types: []ssair.Type{
			ssair.TypeSlot, ssair.TypeI32, ssair.TypeI32, ssair.TypeI32, ssair.TypeI32,
		},
		Blocks:    []NativeBlock{{Start: 0, End: 7, Reachable: true}},
		HotLocals: []int{1},
		Ops: []NativeInstruction{
			{Encoding: &ir.IRInstr{Kind: ir.IRConstI32, Imm: 11}, Defs: []ssair.NativeValue{1}},
			{Encoding: read, Defs: []ssair.NativeValue{2}},
			{Encoding: &ir.IRInstr{Kind: ir.IRStoreLocal, Local: 1}, Uses: []ssair.NativeValue{1}},
			{Encoding: read, Defs: []ssair.NativeValue{3}},
			{Encoding: &ir.IRInstr{Kind: ir.IRAddI32}, Uses: []ssair.NativeValue{2, 3},
				Defs: []ssair.NativeValue{4}},
			{Encoding: &ir.IRInstr{Kind: ir.IRStoreLocal, Local: 1}, Uses: []ssair.NativeValue{4}},
			{Encoding: &ir.IRInstr{Kind: ir.IRReturn}, Uses: []ssair.NativeValue{4}},
		},
	}
	a, err := AllocateNative(&program, NativeRegisterSet{
		GPR: []PhysReg{"r10", "r11", "rbx"}, Volatile: []PhysReg{"r10", "r11"},
		RematerializeConstants: true,
	}, func(*NativeInstruction) bool { return false }, new(NativeAllocationTrace))
	if err != nil {
		t.Fatal(err)
	}
	home := a.LocalHomes[1]
	if a.LocalAliases[2] != "" || a.LocalAliases[3] != home ||
		a.LocalAliases[4] != home || home == "" {
		t.Fatalf("aliases = %v, want the second load and addition in the local home", a.LocalAliases)
	}
}

func TestNativeAllocationKeepsLoadsUsedInEarlierBlocks(t *testing.T) {
	program := NativeFunction{
		Types: []ssair.Type{ssair.TypeVoid, ssair.TypeI32},
		Blocks: []NativeBlock{
			{End: 1, Edges: []ssair.NativeEdge{{To: 2}}},
			{Start: 1, End: 2},
			{Start: 2, End: 6, Edges: []ssair.NativeEdge{{To: 1}}},
		},
		Ops: []NativeInstruction{
			{Encoding: &ir.IRInstr{Kind: ir.IRJmp}},
			{Encoding: &ir.IRInstr{Kind: ir.IRReturn}, Uses: []ssair.NativeValue{1}},
			{Encoding: &ir.IRInstr{Kind: ir.IRLoadLocal, Local: 1}, Defs: []ssair.NativeValue{1}},
			{Encoding: &ir.IRInstr{Kind: ir.IRStoreLocal, Local: 2}, Uses: []ssair.NativeValue{1}},
			{Encoding: &ir.IRInstr{Kind: ir.IRStoreLocal, Local: 1}, Uses: []ssair.NativeValue{1}},
			{Encoding: &ir.IRInstr{Kind: ir.IRJmp}},
		},
	}
	if aliases := nativeLocalAliases(&program, map[int]PhysReg{1: "rbx"}); aliases[1] != "" {
		t.Fatalf("aliases = %v, a load used in another block must have its own home", aliases)
	}
}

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
