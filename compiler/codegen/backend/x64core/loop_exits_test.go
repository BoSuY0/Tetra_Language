package x64core

import (
	"reflect"
	"testing"

	"tetra_language/compiler/ir/model"
	"tetra_language/compiler/ir/plir"
)

func TestOutlineLoopExitsKeepsTheContinuingPathAsFallthrough(t *testing.T) {
	fn := ir.IRFunc{
		Name: "drain", ParamSlots: 1, LocalSlots: 1, ReturnSlots: 1,
		RequiresContractDigest: true, ContractDigest: "logical-contract",
		Instrs: []ir.IRInstr{
			{Kind: ir.IRLabel, Label: 1}, {Kind: ir.IRLoadLocal}, {Kind: ir.IRConstI32},
			{Kind: ir.IRCmpLtI32}, {Kind: ir.IRJmpIfZero, Label: 2},
			{Kind: ir.IRConstI32, Imm: 71}, {Kind: ir.IRReturn},
			{Kind: ir.IRLabel, Label: 2}, {Kind: ir.IRLoadLocal},
			{Kind: ir.IRConstI32, Imm: 1}, {Kind: ir.IRSubI32}, {Kind: ir.IRStoreLocal},
			{Kind: ir.IRJmp, Label: 1},
		},
	}
	got := outlineLoopExits(fn)
	if got.ContractDigest != fn.ContractDigest || !got.RequiresContractDigest {
		t.Fatal("moved code changed the function contract")
	}
	if _, err := plir.NativeFromLegalized(got); err != nil {
		t.Fatal(err)
	}
	cmp, err := ir.DecodeScalar(&got.Instrs[3])
	if err != nil || cmp.Op != ir.ScalarGe {
		t.Fatalf("expected an inverted signed comparison, got %+v, %v", cmp, err)
	}
	target := got.Instrs[4].Label
	if got.Instrs[5].Kind != ir.IRLabel || got.Instrs[5].Label != 2 ||
		got.Instrs[len(got.Instrs)-3].Label != target ||
		got.Instrs[len(got.Instrs)-2].Imm != 71 {
		t.Fatal("continuing path no longer falls through, or cold exit changed")
	}
	// An exit with a call must keep all of its original instructions in place.
	fn.Instrs[5] = ir.IRInstr{Kind: ir.IRCall, Name: "notify", RetSlots: 1}
	if got := outlineLoopExits(fn); !reflect.DeepEqual(got.Instrs, fn.Instrs) {
		t.Fatal("outlined an effectful exit")
	}
}

func TestSimpleLoopExitAllowsStagedConstantsOnly(t *testing.T) {
	arm := []ir.IRInstr{
		{Kind: ir.IRConstI32}, {Kind: ir.IRStoreLocal, Local: 1},
		{Kind: ir.IRConstI64}, {Kind: ir.IRStoreLocal, Local: 2},
		{Kind: ir.IRLoadLocal, Local: 1}, {Kind: ir.IRLoadLocal, Local: 2},
		{Kind: ir.IRReturn},
	}
	if !simpleLoopExit(arm, 2) {
		t.Fatal("return of staged constants was not recognized")
	}
	arm[4].Local = 3
	if simpleLoopExit(arm, 2) {
		t.Fatal("outlined a return that reads an incoming value")
	}
}
