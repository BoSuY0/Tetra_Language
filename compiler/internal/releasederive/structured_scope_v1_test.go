package releasederive

import "testing"

func TestStructuredScopeCleanupCoversEveryRequiredExit(t *testing.T) {
	paths := []StructuredScopeExitPathV1{
		StructuredScopeExitNormalV1,
		StructuredScopeExitParentV1,
		StructuredScopeExitUnwindV1,
		StructuredScopeExitCancelV1,
		StructuredScopeExitRuntimeShutdownV1,
		StructuredScopeExitHandleDropV1,
	}
	for _, path := range paths {
		plan, err := DeriveStructuredScopeCleanupV1(path)
		if err != nil {
			t.Fatalf("DeriveStructuredScopeCleanupV1(%s): %v", path, err)
		}
		if err := ValidateStructuredScopeCleanupV1(plan); err != nil {
			t.Fatalf("ValidateStructuredScopeCleanupV1(%s): %v", path, err)
		}
		if plan.Actions[len(plan.Actions)-1] != StructuredScopeCleanupInvalidateV1 {
			t.Fatalf("%s does not invalidate hidden lifetime last: %#v", path, plan)
		}
	}
}

func TestStructuredScopeCleanupRejectsMissingDrainAndEarlyInvalidation(t *testing.T) {
	plan, err := DeriveStructuredScopeCleanupV1(StructuredScopeExitUnwindV1)
	if err != nil {
		t.Fatal(err)
	}
	plan.Actions[1], plan.Actions[4] = plan.Actions[4], plan.Actions[1]
	if err := ValidateStructuredScopeCleanupV1(plan); err == nil {
		t.Fatalf("early lifetime invalidation was accepted")
	}
}
