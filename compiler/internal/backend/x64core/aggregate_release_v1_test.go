package x64core

import (
	"testing"

	"tetra_language/compiler/internal/ir"
)

func TestAggregateAllocationReleaseKeepsParentPlanAndLeafProjection(t *testing.T) {
	ref := testAllocationReleasePlanRef("drop", "cleanup")
	ref.DescriptorAction = "children"
	instr := annotatedMemoryV2Instr(ir.IRDropOwned, ref, 2)
	instr.ReleaseLeafPath, instr.ReleaseLeafDescriptor = "payload/buffer", "release:leaf"
	if err := validateAnnotatedAllocationRelease(instr, "drop"); err != nil {
		t.Fatal(err)
	}
	for _, bad := range []string{"path", "leaf", "same_descriptor", "role", "root_action"} {
		t.Run(bad, func(t *testing.T) {
			changed := instr
			switch bad {
			case "path":
				changed.ReleaseLeafPath = ""
			case "leaf":
				changed.ReleaseLeafDescriptor = ""
			case "same_descriptor":
				changed.ReleaseLeafDescriptor = changed.ReleasePlan.DescriptorID
			case "role":
				changed.ReleasePlan.Role = "produce"
			case "root_action":
				changed.ReleasePlan.DescriptorAction = "release_allocation"
			}
			if err := validateAnnotatedAllocationRelease(changed, "drop"); err == nil {
				t.Fatal("incomplete or inconsistent leaf projection accepted")
			}
		})
	}
	if err := validateAnnotatedAllocationRelease(instr, "produce"); err == nil {
		t.Fatal("composite cleanup accepted as an allocation birth")
	}
}
