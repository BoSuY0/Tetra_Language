package ssair

import (
	"testing"

	"tetra_language/compiler/internal/ir"
	"tetra_language/compiler/internal/plir"
)

func TestNativeSSAPhiOperandsUseControlFlowStackHeights(t *testing.T) {
	program, err := plir.NativeFromLegalized(ir.IRFunc{
		Name: "branch_value", ParamSlots: 1, LocalSlots: 1, ReturnSlots: 1,
		Instrs: []ir.IRInstr{
			{Kind: ir.IRLoadLocal},
			{Kind: ir.IRJmpIfZero, Label: 1},
			{Kind: ir.IRConstI32, Imm: 12},
			{Kind: ir.IRJmp, Label: 2},
			{Kind: ir.IRLabel, Label: 1},
			{Kind: ir.IRConstI32, Imm: 34},
			{Kind: ir.IRLabel, Label: 2},
			{Kind: ir.IRReturn},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	fn := NativeFromPLIR(program)
	if err := VerifyNative(&fn); err != nil {
		t.Fatal(err)
	}
	left, right, join := fn.Blocks[1], fn.Blocks[2], fn.Blocks[3]
	phi := join.Inputs[0]
	if join.Instructions[1].Uses[0] != phi ||
		left.Edges[0].Args[0] == right.Edges[0].Args[0] ||
		left.Edges[0].To != right.Edges[0].To {
		t.Fatal("return must consume a phi with a distinct value from each predecessor")
	}
}

func TestNativeSSAKeepsVolatileAtomicAndBarrierInOrder(t *testing.T) {
	program, err := plir.NativeFromLegalized(ir.IRFunc{
		Name: "observations",
		Instrs: []ir.IRInstr{
			{Kind: ir.IRConstI64}, {Kind: ir.IRCapIO}, {Kind: ir.IRMmioReadI32},
			{Kind: ir.IRStoreGlobal}, {Kind: ir.IRAtomicFenceAcquire},
			{Kind: ir.IRConstI64}, {Kind: ir.IRCapMem}, {Kind: ir.IRAtomicLoadI64},
			{Kind: ir.IRStoreGlobal}, {Kind: ir.IRReturn},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	fn := NativeFromPLIR(program)
	b := &fn.Blocks[0]
	read, store := b.Instructions[2], b.Instructions[3]
	fence, load := b.Instructions[4], b.Instructions[7]
	if read.Effect != EffectVolatile || fence.Effect != EffectBarrier || load.Effect != EffectAtomic ||
		read.MemoryIn != b.Memory || store.MemoryIn != read.MemoryOut ||
		fence.MemoryIn != store.MemoryOut || load.MemoryIn != fence.MemoryOut {
		t.Fatal("ordered operations lost their dependency")
	}
	if err := VerifyNative(&fn); err != nil {
		t.Fatal(err)
	}
	b.Instructions[7].MemoryIn = read.MemoryOut
	if err := VerifyNative(&fn); err == nil {
		t.Fatal("verifier accepted an atomic load moved before a barrier")
	}
}

func TestNativeSSARawVolatileUsesCompilerFence(t *testing.T) {
	program, err := plir.NativeFromLegalized(ir.IRFunc{
		Name: "device", LocalSlots: 1,
		Instrs: []ir.IRInstr{
			{Kind: ir.IRDeviceOperation, Imm64: uint64(ir.DeviceFenceCompiler)},
			{Kind: ir.IRConstI64, Imm64: 0x1000},
			{Kind: ir.IRRawLoad, Imm: 8, Volatile: true},
			{Kind: ir.IRStoreLocal}, {Kind: ir.IRReturn},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	fn := NativeFromPLIR(program)
	fence, read := fn.Blocks[0].Instructions[0], fn.Blocks[0].Instructions[2]
	if fence.Effect != EffectBarrier || read.Effect != EffectVolatile ||
		read.MemoryIn != fence.MemoryOut {
		t.Fatal("volatile read must consume the compiler fence memory token")
	}
}

func TestPLIRTypePreservesSourceAggregates(t *testing.T) {
	types := []string{"i8", "u64", "f32", "f64", "char", "pkg.Record", "[]u16", "[8]u8", "?f64"}
	for _, name := range types {
		if got := typeFromProgramIR(name); got != Type(name) {
			t.Errorf("type %s mapped to %s", name, got)
		}
	}
}
