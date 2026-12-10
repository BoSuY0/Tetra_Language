package ssa

import (
	"strings"
	"testing"

	"tetra_language/compiler/ir/model"
	"tetra_language/compiler/ir/ssair"
	"tetra_language/compiler/opt/optlevel"
)

func TestRepeatedIndexCheckUsesOnlyTheOriginalOperands(t *testing.T) {
	for _, tc := range []struct {
		name   string
		locals [3]int
		opt    Options
		reuse  bool
	}{
		{"same operands", [3]int{0, 1, 2}, Options{Level: optlevel.O3}, true},
		{"different base", [3]int{4, 1, 2}, Options{Level: optlevel.O3}, false},
		{"different length", [3]int{0, 4, 2}, Options{Level: optlevel.O3}, false},
		{"different index", [3]int{0, 1, 4}, Options{Level: optlevel.O3}, false},
		{"unoptimized", [3]int{0, 1, 2}, Options{Level: optlevel.O0}, false},
		{"debug", [3]int{0, 1, 2}, Options{Level: optlevel.O3, Debug: true}, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			fn := ir.IRFunc{
				Name: "replace", ParamSlots: 5, LocalSlots: 6, ReturnSlots: 1,
				Instrs: []ir.IRInstr{
					{Kind: ir.IRLoadLocal}, {Kind: ir.IRLoadLocal, Local: 1},
					{Kind: ir.IRLoadLocal, Local: 2}, {Kind: ir.IRIndexLoadI32},
					{Kind: ir.IRStoreLocal, Local: 5},
					{Kind: ir.IRLoadLocal, Local: tc.locals[0]},
					{Kind: ir.IRLoadLocal, Local: tc.locals[1]},
					{Kind: ir.IRLoadLocal, Local: tc.locals[2]},
					{Kind: ir.IRLoadLocal, Local: 3}, {Kind: ir.IRIndexStoreI32},
					{Kind: ir.IRLoadLocal, Local: 5}, {Kind: ir.IRReturn},
				},
			}
			out := optimizeForTest(t, fn, tc.opt)
			for _, block := range out.Blocks {
				for i := range block.Instructions {
					op := &block.Instructions[i]
					if out.Encoding(op).Kind != ir.IRIndexStoreI32 {
						continue
					}
					if (op.IndexCheckedBy != 0) != tc.reuse {
						t.Fatalf("reused = %v, want %v", op.IndexCheckedBy != 0, tc.reuse)
					}
					// A forged witness cannot authorize an unchecked store.
					op.IndexCheckedBy = i + 1
					err := ssair.VerifyNative(&out)
					if err == nil || !strings.Contains(err.Error(), "invalid SSA bounds witness") {
						t.Fatalf("self-referencing witness error: %v", err)
					}
					return
				}
			}
			t.Fatal("the store was removed")
		})
	}
}
