package lower

import (
	"testing"

	"tetra_language/compiler/ir/model"
)

func TestThreadRepeatedLoopGuardRequiresIdenticalTestAndEmptyLatch(t *testing.T) {
	const exit, latch = 9, 7
	for _, tc := range []struct {
		name   string
		change func([]ir.IRInstr) []ir.IRInstr
		want   int
	}{
		{"identical", func(code []ir.IRInstr) []ir.IRInstr { return code }, exit},
		{"different input", func(code []ir.IRInstr) []ir.IRInstr {
			code[5].Local++
			return code
		}, latch},
		{"volatile input", func(code []ir.IRInstr) []ir.IRInstr {
			code[5].Volatile = true
			return code
		}, latch},
		{"effect after false edge", func(code []ir.IRInstr) []ir.IRInstr {
			return append(code, ir.IRInstr{Kind: ir.IRStoreLocal, Local: 2})
		}, latch},
	} {
		t.Run(tc.name, func(t *testing.T) {
			code := tc.change([]ir.IRInstr{
				{Kind: ir.IRLoadLocal, Local: 2}, {Kind: ir.IRLoadLocal, Local: 3},
				{Kind: ir.IRCmpLtI32}, {Kind: ir.IRJmpIfZero, Label: exit},
				{Kind: ir.IRLabel, Label: 5},
				{Kind: ir.IRLoadLocal, Local: 2}, {Kind: ir.IRLoadLocal, Local: 3},
				{Kind: ir.IRCmpLtI32}, {Kind: ir.IRJmpIfZero, Label: latch},
				{Kind: ir.IRLabel, Label: latch},
			})
			threadRepeatedLoopGuard(code, exit)
			if got := code[8].Label; got != tc.want {
				t.Fatalf("false edge goes to %d, want %d", got, tc.want)
			}
		})
	}
}
