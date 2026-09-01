package lower

import (
	"testing"

	"tetra_language/compiler/internal/ir"
	lowertasks "tetra_language/compiler/internal/lower/tasks"
	"tetra_language/compiler/internal/releasederive"
	"tetra_language/compiler/internal/semantics"
)

func TestStructuredScopeLowerPackageEmitsRequirement14(t *testing.T) {
	plan, err := lowertasks.LowerStructuredScopeV1(
		lowertasks.StructuredScopeLowerRequestV1{
			Operation:     semantics.StructuredScopeFinishV1,
			ExitPath:      releasederive.StructuredScopeExitNormalV1,
			ArgumentSlots: 2,
			ReturnSlots:   1,
		},
	)
	if err != nil {
		t.Fatalf("LowerStructuredScopeV1: %v", err)
	}
	if plan.Instruction.RequirementUses&ir.IRRequirementStructuredScopeV1 == 0 {
		t.Fatalf("structured lowering omitted requirement bit 14: %#v", plan)
	}
}
