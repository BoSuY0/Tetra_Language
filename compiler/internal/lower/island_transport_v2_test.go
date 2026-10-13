package lower

import (
	"testing"

	"tetra_language/compiler/internal/ir"
)

func TestIslandCapabilityTransportAcrossBranches(t *testing.T) {
	for _, test := range []struct {
		name   string
		mutate func(*ir.IRFunc)
		want   bool
	}{
		{name: "both-predecessors", want: true},
		{name: "one-forged-predecessor", mutate: func(fn *ir.IRFunc) {
			fn.Instrs[6] = ir.IRInstr{Kind: ir.IRConstI64, Imm64: 1 << 16}
		}},
		{name: "one-wrong-owner", mutate: func(fn *ir.IRFunc) {
			fn.Instrs[6].Local = 2
		}},
		{name: "one-uninitialized-predecessor", mutate: func(fn *ir.IRFunc) {
			fn.Instrs[7].Local = 2
		}},
		{name: "scratch-address-escapes", mutate: func(fn *ir.IRFunc) {
			fn.Instrs[0] = ir.IRInstr{Kind: ir.IRLocalAddr, Local: 1}
			fn.Instrs[3].Local = 2
		}},
		{name: "scratch-cycle", mutate: func(fn *ir.IRFunc) {
			fn.Instrs[6].Local = 1
			tail := append([]ir.IRInstr(nil), fn.Instrs[8:]...)
			fn.Instrs = append(fn.Instrs[:8],
				ir.IRInstr{Kind: ir.IRConstI32, Imm: 1},
				ir.IRInstr{Kind: ir.IRJmpIfZero, Label: 1})
			fn.Instrs = append(fn.Instrs, tail...)
		}},
	} {
		t.Run(test.name, func(t *testing.T) {
			fn := ir.IRFunc{LocalSlots: 3, Instrs: []ir.IRInstr{
				{Kind: ir.IRConstI32, Imm: 1},
				{Kind: ir.IRJmpIfZero, Label: 1},
				{Kind: ir.IRLoadLocal, Local: 0},
				{Kind: ir.IRStoreLocal, Local: 1},
				{Kind: ir.IRJmp, Label: 2},
				{Kind: ir.IRLabel, Label: 1},
				{Kind: ir.IRLoadLocal, Local: 0},
				{Kind: ir.IRStoreLocal, Local: 1},
				{Kind: ir.IRLabel, Label: 2},
				{Kind: ir.IRLoadLocal, Local: 1},
				{Kind: ir.IRIslandReset},
			}}
			if test.mutate != nil {
				test.mutate(&fn)
			}
			if got := canonicalIslandInputLocalV2(fn, len(fn.Instrs)-1, 0); got != test.want {
				t.Fatalf("exact incoming owner = %t, want %t", got, test.want)
			}
		})
	}
}
