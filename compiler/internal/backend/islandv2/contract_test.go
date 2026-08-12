package islandv2

import (
	"strings"
	"testing"

	"tetra_language/compiler/internal/ir"
)

func TestValidateCodegenTargetRejectsEveryIslandInstruction(t *testing.T) {
	tests := []struct {
		name string
		kind ir.IRInstrKind
	}{
		{name: "new", kind: ir.IRIslandNew},
		{name: "make_u8", kind: ir.IRIslandMakeSliceU8},
		{name: "make_u16", kind: ir.IRIslandMakeSliceU16},
		{name: "make_i32", kind: ir.IRIslandMakeSliceI32},
		{name: "drop", kind: ir.IRIslandFree},
		{name: "reset", kind: ir.IRIslandReset},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			err := ValidateCodegenTarget("test-target", []ir.IRFunc{{
				Name:   "main",
				Instrs: []ir.IRInstr{{Kind: test.kind}},
			}})
			if err == nil || !strings.Contains(err.Error(), UnavailableDiagnosticV1) ||
				!strings.Contains(err.Error(), IslandInstructionName(test.kind)) {
				t.Fatalf(
					"ValidateCodegenTarget(%s) error = %v, want %s and instruction name",
					test.name,
					err,
					UnavailableDiagnosticV1,
				)
			}
		})
	}
}

func TestValidateCodegenTargetAcceptsNonIslandInstructions(t *testing.T) {
	err := ValidateCodegenTarget("test-target", []ir.IRFunc{{
		Name: "main",
		Instrs: []ir.IRInstr{
			{Kind: ir.IRConstI32, Imm: 0},
			{Kind: ir.IRReturn},
		},
	}})
	if err != nil {
		t.Fatalf("ValidateCodegenTarget(non-Island) error = %v", err)
	}
}
