package ssa

import (
	"testing"

	"tetra_language/compiler/frontend/syntax"
	"tetra_language/compiler/ir/model"
	"tetra_language/compiler/ir/scalar"
	"tetra_language/compiler/opt/optlevel"
)

func TestUnsignedLoadWideningElidesOnlyPreservingCasts(t *testing.T) {
	for _, test := range []struct {
		name      string
		input     ir.IRInstrKind
		from, to  scalar.Kind
		wantCasts int
	}{
		{"byte to signed word", ir.IRIndexLoadU8, scalar.U8, scalar.I32, 0},
		{"halfword to unsigned doubleword", ir.IRIndexLoadU16, scalar.U16, scalar.U64, 0},
		{"byte to signed byte", ir.IRIndexLoadU8, scalar.U8, scalar.I8, 1},
		{"halfword to byte", ir.IRIndexLoadU16, scalar.U16, scalar.U8, 1},
	} {
		t.Run(test.name, func(t *testing.T) {
			fn := ir.IRFunc{
				Name: "read", ParamSlots: 3, LocalSlots: 3, ReturnSlots: 1,
				Instrs: []ir.IRInstr{
					{Kind: ir.IRLoadLocal}, {Kind: ir.IRLoadLocal, Local: 1},
					{Kind: ir.IRLoadLocal, Local: 2}, {Kind: test.input},
					ir.ScalarInstruction(ir.ScalarCast, test.from, test.to, frontend.Position{}),
					{Kind: ir.IRReturn},
				},
			}
			out := optimizeForTest(t, fn, Options{Level: optlevel.O3})
			casts, loads := 0, 0
			for _, block := range out.Blocks {
				for _, op := range block.Instructions {
					switch out.Encoding(&op).Kind {
					case ir.IRScalar:
						casts++
					case test.input:
						loads++
					}
				}
			}
			if casts != test.wantCasts || loads != 1 {
				t.Errorf("got %d loads and %d casts, want one load and %d casts",
					loads, casts, test.wantCasts)
			}
		})
	}
}
