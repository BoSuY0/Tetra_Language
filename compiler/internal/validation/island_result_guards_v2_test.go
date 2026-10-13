package validation

import (
	"testing"

	"tetra_language/compiler/internal/ir"
	"tetra_language/compiler/internal/lower"
)

func TestIslandConditionalResultRequiresLifetimeProofV2(t *testing.T) {
	for _, site := range []string{"call", "return"} {
		t.Run(site, func(t *testing.T) {
			plan, program := islandCallLifetimeProgramV2(t, islandAggregateReturnSourceV2)
			if err := ValidateAllocationLowering(plan, program); err != nil {
				t.Fatal(err)
			}
			changed := false
			for f := range program.Funcs {
				fn := &program.Funcs[f]
				for i := range fn.Instrs {
					instr := &fn.Instrs[i]
					if !(site == "call" && instr.Kind == ir.IRCall && instr.Name == "forward" ||
						site == "return" && fn.Name == "forward" && instr.Kind == ir.IRReturn) {
						continue
					}
					instr.IslandResultPlansV2[0].Guards = []ir.IRIslandResultGuardV2{{
						Slot: 1, Kind: ir.IRIslandResultEnumTagEqV2, ExpectedOrdinal: 19,
					}}
					changed = true
				}
			}
			if !changed {
				t.Fatal("missing result site")
			}
			if err := lower.VerifyProgram(program); err != nil {
				t.Fatalf("mutation must be structurally valid: %v", err)
			}
			if err := ValidateAllocationLowering(plan, program); err == nil {
				t.Fatal("guard syntax replaced the missing conditional lifetime proof")
			}
		})
	}
}
