package allocplan

import (
	"testing"

	"tetra_language/compiler/internal/plir"
)

func TestPartialLeafDropPlanBindsExactSourceScope(t *testing.T) {
	prog, binding := releaseProgramForAllocPlanTest(t)
	fn := &prog.Funcs[0]
	fn.Ops[1].Inputs = []string{binding.ValueID + ".right"}
	fn.Ops[1].ReleaseUses[0].LeafPath = "right"
	fn.CleanupPlan = []plir.CleanupAction{{
		Kind: "release_owned", OwnerPath: binding.ValueID,
		Order: 0, Source: "return", ReleaseBindingID: binding.ID,
		ReleaseDescriptorID: binding.DescriptorID, GuardIDs: []string{"right.guard"},
	}}
	var err error
	fn.CleanupDigest, err = plir.CleanupPlanDigest(fn.CleanupPlan)
	if err != nil {
		t.Fatal(err)
	}
	plan := buildReleasePlanForTest(t, prog)
	if err := VerifyReleasePlanForProgram(plan, prog); err != nil {
		t.Fatal(err)
	}
	index := -1
	for i, release := range plan.Functions[0].Releases {
		if release.LeafPath == "right" {
			index = i
		}
	}
	if index < 0 {
		t.Fatal("PLIR/facts/allocation plan lost the leaf scope")
	}
	original := plan.Functions[0].Releases[index]
	changed := original
	changed.LeafPath = ""
	changed, err = FinalizeReleasePlanV1(changed)
	if err != nil {
		t.Fatal(err)
	}
	if original.Digest == changed.Digest {
		t.Fatal("plan digest does not bind the leaf scope")
	}
	plan.Functions[0].Releases[index] = changed
	if err := VerifyReleasePlanForProgram(plan, prog); err == nil {
		t.Fatal("self-valid plan expanded a leaf drop into a whole-value drop")
	}
}
