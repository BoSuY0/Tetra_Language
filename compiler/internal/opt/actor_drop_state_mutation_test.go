package opt

import (
	"reflect"
	"strings"
	"testing"

	"tetra_language/compiler/internal/ir"
)

func TestActorDropStateClearSurvivesRegisteredPasses(t *testing.T) {
	prog := &ir.IRProgram{MainName: "main", Funcs: []ir.IRFunc{{Name: "main", ReturnSlots: 1,
		Instrs: []ir.IRInstr{{Kind: ir.IRConstU64, ImmU64: ^uint64(0)},
			{Kind: ir.IRClearBitI64, Imm: 63}, {Kind: ir.IRReturn}},
	}}}
	before := cloneProgram(prog)
	if _, err := NewManager().Run(prog, RegisteredPasses()...); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(before, prog) || !strings.Contains(FormatProgram(prog), "clear_bit_u64 63") {
		t.Fatal("optimizer changed or omitted the exact drop-state bit mutation")
	}
}
