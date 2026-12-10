package machine

import (
	"testing"

	"tetra_language/compiler/ir/model"
	"tetra_language/compiler/ir/ssair"
)

func TestNativeEntryZeroSlotsRequireAWriteOnEveryPath(t *testing.T) {
	program := NativeFunction{
		Body: ir.IRFunc{ParamSlots: 1, LocalSlots: 5},
		Blocks: []NativeBlock{
			{End: 1, Edges: []ssair.NativeEdge{{To: 1}, {To: 2}}},
			{Start: 1, End: 4, Edges: []ssair.NativeEdge{{To: 3}}},
			{Start: 4, End: 6, Edges: []ssair.NativeEdge{{To: 3}}},
			{Start: 6, End: 9},
		},
		Ops: []NativeInstruction{
			{Encoding: &ir.IRInstr{Kind: ir.IRJmpIfZero}},
			{Encoding: &ir.IRInstr{Kind: ir.IRStoreLocal, Local: 1}},
			{Encoding: &ir.IRInstr{Kind: ir.IRStoreLocal, Local: 2}},
			{Encoding: &ir.IRInstr{Kind: ir.IRJmp}},
			{Encoding: &ir.IRInstr{Kind: ir.IRStoreLocal, Local: 1}},
			{Encoding: &ir.IRInstr{Kind: ir.IRLoadLocal, Local: 3}},
			{Encoding: &ir.IRInstr{Kind: ir.IRLoadLocal, Local: 1}},
			{Encoding: &ir.IRInstr{Kind: ir.IRLoadLocal, Local: 2}},
			{Encoding: &ir.IRInstr{Kind: ir.IRReturn}},
		},
	}
	if bits := EntryZeroSlots(&program); len(bits) != 1 || bits[0] != 1<<2|1<<3 {
		t.Fatalf("only slots 2 and 3 can observe a default zero, got %b", bits)
	}
	program.Ops[6].Encoding.Kind = ir.IRLocalAddr
	if bits := EntryZeroSlots(&program); bits != nil {
		t.Fatalf("an addressed frame must keep all zero stores, got %b", bits)
	}
}
