package ssa

import (
	"testing"

	"tetra_language/compiler/ir/model"
	"tetra_language/compiler/ir/plir"
	"tetra_language/compiler/ir/ssair"
	"tetra_language/compiler/opt/optlevel"
)

func TestAcrossBlockPromotionRequiresAStoreOnEveryPath(t *testing.T) {
	fn := ir.IRFunc{
		Name: "join", ParamSlots: 1, LocalSlots: 3, ReturnSlots: 1,
		Instrs: []ir.IRInstr{
			{Kind: ir.IRLoadLocal, Local: 0}, {Kind: ir.IRConstI32, Imm: 3},
			{Kind: ir.IRAddI32}, {Kind: ir.IRStoreLocal, Local: 1},
			{Kind: ir.IRLoadLocal, Local: 0}, {Kind: ir.IRJmpIfZero, Label: 1},
			{Kind: ir.IRConstI32, Imm: 41}, {Kind: ir.IRStoreLocal, Local: 2},
			{Kind: ir.IRLoadLocal, Local: 1}, {Kind: ir.IRJmp, Label: 2},
			{Kind: ir.IRLabel, Label: 1}, {Kind: ir.IRLoadLocal, Local: 1},
			{Kind: ir.IRConstI32, Imm: 7}, {Kind: ir.IRAddI32},
			{Kind: ir.IRLabel, Label: 2}, {Kind: ir.IRLoadLocal, Local: 2},
			{Kind: ir.IRAddI32}, {Kind: ir.IRReturn},
		},
	}
	loads, stores := nativeLocalAccesses(optimizeForTest(t, fn, Options{Level: optlevel.O3}))
	if loads[1] != 0 || stores[1] != 0 || loads[2] != 1 || stores[2] != 1 {
		t.Errorf("loads %v, stores %v; only slot 1 can use a register across the join", loads, stores)
	}
}

func TestAcrossBlockPromotionKeepsHiddenAuthoritySlots(t *testing.T) {
	fn := ir.IRFunc{
		Name: "bound", ParamSlots: 3, LocalSlots: 4, ReturnSlots: 1,
		RequiresMemDomain: true, SourceValueBaseLocal: 2, AllocatorAuthorityLocal: 1,
		Instrs: []ir.IRInstr{
			{Kind: ir.IRLoadLocal, Local: 0}, {Kind: ir.IRStoreLocal, Local: 0},
			{Kind: ir.IRLoadLocal, Local: 1}, {Kind: ir.IRStoreLocal, Local: 1},
			{Kind: ir.IRLoadLocal, Local: 2}, {Kind: ir.IRStoreLocal, Local: 3},
			{Kind: ir.IRLoadLocal, Local: 2}, {Kind: ir.IRJmpIfZero, Label: 1},
			{Kind: ir.IRLoadLocal, Local: 3}, {Kind: ir.IRReturn},
			{Kind: ir.IRLabel, Label: 1},
			{Kind: ir.IRLoadLocal, Local: 3}, {Kind: ir.IRReturn},
		},
	}
	loads, stores := nativeLocalAccesses(optimizeForTest(t, fn, Options{Level: optlevel.O3}))
	if loads[3] != 0 || stores[3] != 0 ||
		loads[0] != 1 || stores[0] != 1 || loads[1] != 1 || stores[1] != 1 {
		t.Errorf("loads %v, stores %v; replace only the source slot", loads, stores)
	}
}

func nativeLocalAccesses(program ssair.NativeFunction) (loads, stores []int) {
	loads = make([]int, program.Source.Body.LocalSlots)
	stores = make([]int, len(loads))
	for _, block := range program.Blocks {
		for _, op := range block.Instructions {
			in := program.Encoding(&op)
			switch in.Kind {
			case ir.IRLoadLocal:
				loads[in.Local]++
			case ir.IRStoreLocal:
				stores[in.Local]++
			}
		}
	}
	return loads, stores
}

func TestPrivateFrameClassifierDistinguishesSelfCallFromOpaqueCall(t *testing.T) {
	fn := ir.IRFunc{
		Name: "visit", ParamSlots: 3, LocalSlots: 3, ReturnSlots: 1,
		RequiresMemDomain: true, SourceValueBaseLocal: 2, AllocatorAuthorityLocal: 1,
		Instrs: []ir.IRInstr{
			{Kind: ir.IRLoadLocal}, {Kind: ir.IRLoadLocal, Local: 1},
			{Kind: ir.IRLoadLocal, Local: 2},
			{Kind: ir.IRCall, Name: "visit", ArgSlots: 3, RetSlots: 1},
			{Kind: ir.IRReturn},
		},
	}
	classify := func() (map[int]int, bool) {
		t.Helper()
		body, err := plir.NativeFromLegalized(fn)
		if err != nil {
			t.Fatal(err)
		}
		program := ssair.NativeFromPLIR(body)
		return localBlocks(&program)
	}
	if slots, ok := classify(); !ok || slots[0] != -2 || slots[1] != -2 || slots[2] != 0 {
		t.Fatalf("self-call did not preserve private source and protected authority slots: %v", slots)
	}
	fn.Instrs[3].Name = "opaque"
	if _, ok := classify(); ok {
		t.Fatal("an opaque call was treated as frame-private")
	}
}
