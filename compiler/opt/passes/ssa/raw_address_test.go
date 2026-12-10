package ssa

import (
	"math"
	"slices"
	"testing"

	"tetra_language/compiler/ir/model"
	"tetra_language/compiler/ir/ssair"
	"tetra_language/compiler/opt/optlevel"
)

func TestRawLeafInlinePreservesAliasingAndDisplacement(t *testing.T) {
	read := ir.IRFunc{Name: "read", ParamSlots: 1, LocalSlots: 1, ReturnSlots: 1,
		Instrs: []ir.IRInstr{
			{Kind: ir.IRLoadLocal}, {Kind: ir.IRConstI64, Imm64: 12}, {Kind: ir.IRAddI64},
			{Kind: ir.IRRawLoad, Imm: 4, Imm64: 4}, {Kind: ir.IRReturn},
		}}
	store := ir.IRFunc{Name: "store", ParamSlots: 2, LocalSlots: 2,
		Instrs: []ir.IRInstr{
			{Kind: ir.IRLoadLocal}, {Kind: ir.IRLoadLocal, Local: 1},
			{Kind: ir.IRRawStore, Imm: 4, Imm64: 16}, {Kind: ir.IRReturn},
		}}
	caller := ir.IRFunc{Name: "replace", ParamSlots: 2, LocalSlots: 3, ReturnSlots: 1,
		Instrs: []ir.IRInstr{
			{Kind: ir.IRLoadLocal}, {Kind: ir.IRCall, Name: "read", ArgSlots: 1, RetSlots: 1},
			{Kind: ir.IRStoreLocal, Local: 2},
			{Kind: ir.IRLoadLocal}, {Kind: ir.IRLoadLocal, Local: 1},
			{Kind: ir.IRCall, Name: "store", ArgSlots: 2},
			{Kind: ir.IRLoadLocal}, {Kind: ir.IRCall, Name: "read", ArgSlots: 1, RetSlots: 1},
			{Kind: ir.IRLoadLocal, Local: 2}, {Kind: ir.IRSubI32}, {Kind: ir.IRReturn},
		}}
	resolve := func(name string) (ir.IRFunc, bool) {
		if name == "read" {
			return read, true
		}
		return store, name == "store"
	}
	out := optimizeForTest(t, caller, Options{Level: optlevel.O3, Resolve: resolve})
	var kinds []ir.IRInstrKind
	var base ssair.NativeValue
	for _, op := range out.Blocks[0].Instructions {
		raw := out.Encoding(&op)
		switch raw.Kind {
		case ir.IRCall, ir.IRAddI64:
			t.Fatalf("redundant instruction left in caller: %v", raw.Kind)
		case ir.IRRawLoad, ir.IRRawStore:
			kinds = append(kinds, raw.Kind)
			if base == 0 {
				base = op.Uses[0]
			}
			if raw.Imm64 != 16 || op.Uses[0] != base || op.Effect != ssair.EffectMemory {
				t.Fatalf("memory operand or effect changed: %+v %+v", raw, op)
			}
		}
	}
	want := []ir.IRInstrKind{ir.IRRawLoad, ir.IRRawStore, ir.IRRawLoad}
	if !slices.Equal(kinds, want) {
		t.Fatalf("memory effects = %v; want %v", kinds, want)
	}
}

func TestRawLeafInlineRetainsVolatileAccessBoundary(t *testing.T) {
	callee := ir.IRFunc{Name: "read", ParamSlots: 1, LocalSlots: 1, ReturnSlots: 1,
		Instrs: []ir.IRInstr{
			{Kind: ir.IRLoadLocal}, {Kind: ir.IRRawLoad, Volatile: true, Imm: 4},
			{Kind: ir.IRReturn},
		}}
	caller := ir.IRFunc{Name: "caller", ParamSlots: 1, LocalSlots: 1, ReturnSlots: 1,
		Instrs: []ir.IRInstr{
			{Kind: ir.IRLoadLocal}, {Kind: ir.IRCall, Name: "read", ArgSlots: 1, RetSlots: 1},
			{Kind: ir.IRReturn},
		}}
	out := optimizeForTest(t, caller, Options{
		Level:   optlevel.O3,
		Resolve: func(name string) (ir.IRFunc, bool) { return callee, name == "read" },
	})
	for _, op := range out.Blocks[0].Instructions {
		if out.Encoding(&op).Kind == ir.IRCall {
			return
		}
	}
	t.Fatal("inlined a volatile access")
}

func TestRawDisplacementDoesNotTruncateLargeAddressOffset(t *testing.T) {
	fn := ir.IRFunc{Name: "far", ParamSlots: 1, LocalSlots: 1, ReturnSlots: 1,
		Instrs: []ir.IRInstr{
			{Kind: ir.IRLoadLocal}, {Kind: ir.IRConstI64, Imm64: uint64(math.MaxInt32)},
			{Kind: ir.IRAddI64}, {Kind: ir.IRRawLoad, Imm: 4, Imm64: 8}, {Kind: ir.IRReturn},
		}}
	out := optimizeForTest(t, fn, Options{Level: optlevel.O3})
	for _, op := range out.Blocks[0].Instructions {
		if out.Encoding(&op).Kind == ir.IRAddI64 {
			return
		}
	}
	t.Fatal("folded an offset that does not fit")
}
