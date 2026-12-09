package x64core

import (
	"fmt"
	"tetra_language/compiler/ir/model"
)

func validateAnnotatedIslandRelease(instr ir.IRInstr) error {
	ref := instr.ReleasePlan
	if ref.PlanID == "" {
		return nil
	}
	if ref.PlanDigest == "" || ref.ActionID == "" || ref.ActionSource == "" ||
		ref.BindingID == "" || ref.BindingDigest == "" || ref.DescriptorID == "" {
		return fmt.Errorf("x64 backend: annotated island release has incomplete plan ref")
	}
	if ref.Role != "drop" || ref.DescriptorAction != "release_island" {
		return fmt.Errorf(
			"x64 backend: annotated island release has role %q and action %q",
			ref.Role,
			ref.DescriptorAction,
		)
	}
	if !ref.EarlyReleaseSafe {
		return fmt.Errorf(
			"x64 backend: annotated island release is not early-release safe",
		)
	}
	if instr.LayoutID != "layout:island:v1" ||
		instr.OwnershipDomain != ir.IROwnershipDomainIsland ||
		instr.ReleaseKind != ir.IRReleaseKindIslandMappingV1 {
		return fmt.Errorf(
			"x64 backend: annotated island release has invalid typed metadata",
		)
	}
	return nil
}
