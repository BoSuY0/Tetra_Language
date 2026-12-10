package pgo

import (
	"bytes"
	"encoding/binary"
	"testing"

	"tetra_language/compiler/ir/model"
	"tetra_language/compiler/ir/plir"
)

func TestPGOPlacesMeasuredHotArmInFallthrough(t *testing.T) {
	fn := ir.IRFunc{Name: "choose", ParamSlots: 1, LocalSlots: 1, ReturnSlots: 1,
		Instrs: []ir.IRInstr{
			{Kind: ir.IRLoadLocal}, {Kind: ir.IRJmpIfZero, Label: 10},
			{Kind: ir.IRConstI32, Imm: 2}, {Kind: ir.IRJmp, Label: 11},
			{Kind: ir.IRLabel, Label: 10}, {Kind: ir.IRConstI32, Imm: 9},
			{Kind: ir.IRLabel, Label: 11}, {Kind: ir.IRReturn},
		},
	}
	prog := &ir.IRProgram{MainName: fn.Name, Funcs: []ir.IRFunc{fn}}
	plan, err := BuildPlan(prog, "linux-x64", "test", "O2")
	if err != nil {
		t.Fatal(err)
	}
	gen := plan.Generate("session.pgo")
	raw := gen.InitialData()
	entry, _ := gen.EntryIndex(fn.Name)
	branch, _ := gen.BranchIndex(fn.Name, 1)
	set := func(index int, value uint64) {
		binary.LittleEndian.PutUint64(raw[HeaderBytes+8*index:], value)
	}
	set(entry, 129)
	set(branch, 1)
	set(branch+1, 128)
	profile, err := plan.Read(bytes.NewReader(raw))
	if err != nil {
		t.Fatal(err)
	}
	hot := profile.PlaceHotBranches(fn)
	if _, err := plir.NativeFromLegalized(hot); err != nil {
		t.Fatalf("placement changed the stack or control flow contract: %v", err)
	}
	if hot.Instrs[2].Kind != ir.IRCmpEqI32 || hot.Instrs[4].Imm != 9 ||
		fn.Instrs[2].Imm != 2 {
		t.Fatal("placement did not put the hot arm directly after the inverted branch")
	}
	for _, corrupted := range [][]byte{raw[:len(raw)-1], append(bytes.Clone(raw), 0)} {
		if _, err := plan.Read(bytes.NewReader(corrupted)); err == nil {
			t.Fatal("accepted a malformed counter table")
		}
	}
	set(entry, 0)
	if _, err := plan.Read(bytes.NewReader(raw)); err == nil {
		t.Fatal("accepted a profile without a main execution")
	}
}
