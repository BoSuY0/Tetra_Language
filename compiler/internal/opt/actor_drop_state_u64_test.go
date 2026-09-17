package opt

import (
	"fmt"
	"strings"
	"testing"

	"tetra_language/compiler/internal/ir"
)

func TestActorDropStateU64SurvivesRegisteredOptimizationPasses(t *testing.T) {
	for _, value := range []uint64{1 << 32, 1 << 63, ^uint64(0)} {
		t.Run(fmt.Sprintf("%016x", value), func(t *testing.T) {
			prog := &ir.IRProgram{MainName: "main", Funcs: []ir.IRFunc{{
				Name: "main", ReturnSlots: 1,
				Instrs: []ir.IRInstr{{Kind: ir.IRConstU64, ImmU64: value}, {Kind: ir.IRReturn}},
			}}}
			if _, err := NewManager().Run(prog, RegisteredPasses()...); err != nil {
				t.Fatal(err)
			}
			if len(prog.Funcs[0].Instrs) != 2 || prog.Funcs[0].Instrs[0].Kind != ir.IRConstU64 ||
				prog.Funcs[0].Instrs[0].ImmU64 != value {
				t.Fatal("optimization changed a full-width actor drop-state constant")
			}
			if !strings.Contains(FormatProgram(prog), fmt.Sprintf("const_u64 %d", value)) {
				t.Fatal("optimizer evidence omitted full-width constant bits")
			}
		})
	}
}
