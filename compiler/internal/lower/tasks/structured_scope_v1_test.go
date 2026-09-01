package tasks

import (
	"strings"
	"testing"

	"tetra_language/compiler/internal/ir"
	"tetra_language/compiler/internal/physicalabi"
	"tetra_language/compiler/internal/releasederive"
	"tetra_language/compiler/internal/semantics"
)

func TestStructuredScopeLoweringEmitsRequirement14AndExactABI(t *testing.T) {
	plan, err := LowerStructuredScopeV1(StructuredScopeLowerRequestV1{
		Operation:     semantics.StructuredScopeJoinUntilV1,
		ExitPath:      releasederive.StructuredScopeExitNormalV1,
		ArgumentSlots: 5, ReturnSlots: 1,
	})
	if err != nil {
		t.Fatalf("LowerStructuredScopeV1: %v", err)
	}
	if plan.RuntimeSymbol != "__tetra_task_join_until_scoped_v1" ||
		plan.Instruction.RequirementUses&ir.IRRequirementStructuredScopeV1 == 0 ||
		plan.Instruction.RequirementUses&ir.IRRequirementTaskResultV1 == 0 ||
		plan.SourceAPIDigest != semantics.StructuredScopeSourceAPIDigestV1 ||
		plan.PhysicalDigest != physicalabi.StructuredScopeObjectContractDigestV1 {
		t.Fatalf("structured lowering plan = %#v", plan)
	}
}

func TestStructuredScopeLoweringUsesExplicitParentNotTLS(t *testing.T) {
	parent := StructuredScopeRefV1{RowPlusOne: 4, FullGeneration: 99}
	plan, err := LowerStructuredScopeV1(StructuredScopeLowerRequestV1{
		Operation: semantics.StructuredScopeOpenChildV1,
		Parent:    parent, HasParent: true,
		ExitPath: releasederive.StructuredScopeExitUnwindV1,
	})
	if err != nil || plan.Parent != parent {
		t.Fatalf("child lowering = %#v, %v", plan, err)
	}
	_, err = LowerStructuredScopeV1(StructuredScopeLowerRequestV1{
		Operation:      semantics.StructuredScopeOpenChildV1,
		UsesCurrentTLS: true,
		ExitPath:       releasederive.StructuredScopeExitUnwindV1,
	})
	if err == nil || !strings.Contains(err.Error(), "TLS") {
		t.Fatalf("TLS error = %v", err)
	}
}

func TestP24OwnerReturnRejectsReplacementTask(t *testing.T) {
	input := physicalabi.StructuredScopeTaskHandleV1{TaskSlot: 2, FullGeneration: 5}
	replacement := input
	replacement.FullGeneration++
	err := ValidateStructuredScopeP24OwnerReturnV1(
		physicalabi.StructuredScopeAcquireHeaderV1{
			Outcome: physicalabi.StructuredScopeAcquirePendingV1,
			Flags:   physicalabi.StructuredScopeAcquireHasTaskV1,
			Task:    replacement,
		},
		input,
	)
	if err == nil || !strings.Contains(err.Error(), "same Task") {
		t.Fatalf("P24 replacement error = %v", err)
	}
}
