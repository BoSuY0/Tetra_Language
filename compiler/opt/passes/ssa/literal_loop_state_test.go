package ssa

import (
	"testing"

	"tetra_language/compiler/ir/model"
	"tetra_language/compiler/opt/optlevel"
)

func TestLiteralLoopStateFoldsBranchesAndKeepsUnknownEntry(t *testing.T) {
	load := func(slot int) ir.IRInstr { return ir.IRInstr{Kind: ir.IRLoadLocal, Local: slot} }
	store := func(slot int) ir.IRInstr { return ir.IRInstr{Kind: ir.IRStoreLocal, Local: slot} }
	literal := func(value int32) ir.IRInstr { return ir.IRInstr{Kind: ir.IRConstI32, Imm: value} }
	label := func(id int) ir.IRInstr { return ir.IRInstr{Kind: ir.IRLabel, Label: id} }
	branch := func(id int) ir.IRInstr { return ir.IRInstr{Kind: ir.IRJmpIfZero, Label: id} }
	jump := func(id int) ir.IRInstr { return ir.IRInstr{Kind: ir.IRJmp, Label: id} }
	const mode = 2
	fn := ir.IRFunc{
		Name: "cycle", ParamSlots: 2, LocalSlots: 3, ReturnSlots: 1,
		Instrs: []ir.IRInstr{
			load(1), store(mode),
			label(1), load(0), literal(0), {Kind: ir.IRCmpGtI32}, branch(6),
			load(mode), literal(0), {Kind: ir.IRCmpEqI32}, branch(2),
			literal(1), store(mode), jump(5),
			label(2), load(mode), literal(1), {Kind: ir.IRCmpEqI32}, branch(3),
			literal(2), store(mode), jump(5),
			label(3), load(mode), literal(2), {Kind: ir.IRCmpEqI32}, branch(4),
			literal(0), store(mode), jump(5),
			label(4), literal(0), store(mode),
			label(5), load(0), literal(1), {Kind: ir.IRSubI32}, store(0), jump(1),
			label(6), load(mode), {Kind: ir.IRReturn},
		},
	}
	out := optimizeForTest(t, fn, Options{Level: optlevel.O3})
	if len(out.Source.Body.Instrs) == len(fn.Instrs) {
		t.Fatal("the bounded state loop was not specialized")
	}
	got := out.Source.Body.Instrs
	var loadCount, saveCount int
	for i, in := range got {
		if in.Local != mode {
			continue
		}
		if in.Kind == ir.IRLoadLocal {
			loadCount++
		}
		if in.Kind == ir.IRStoreLocal && i > 0 && got[i-1].Kind == ir.IRConstI32 {
			saveCount++
		}
	}
	if loadCount != 4 || saveCount != 3 {
		t.Fatalf("got %d loads and %d literal exits; want 4 loads and 3 exits", loadCount, saveCount)
	}
}
