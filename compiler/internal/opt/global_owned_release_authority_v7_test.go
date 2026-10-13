package opt

import (
	"testing"

	"tetra_language/compiler/internal/ir"
)

func TestGlobalOwnedReleaseAuthorityOpaqueV7(t *testing.T) {
	for _, row := range []struct {
		name, kind string
		explicit   bool
		want       bool
	}{
		{"default_release", "release", false, false},
		{"explicit_scalar", "scalar", true, false},
		{"explicit_release", "release", true, true},
	} {
		t.Run(row.name, func(t *testing.T) {
			instr := ir.IRInstr{Kind: ir.IRConstI32, Imm: 1}
			if row.kind == "release" {
				instr = ir.IRInstr{Kind: ir.IRDropOwned}
			}
			fn := ir.IRFunc{ExplicitMemoryRuntimeV2: row.explicit,
				Instrs: []ir.IRInstr{instr, {Kind: ir.IRReturn}}}
			if got := globalOwnedReleaseAuthorityOpaqueV7(fn); got != row.want {
				t.Fatalf("opaque=%t, want %t", got, row.want)
			}
			if got := basicScalarFuncEligible(fn); got == row.want {
				t.Fatalf("scalar eligibility=%t, want %t", got, !row.want)
			}
		})
	}
}
