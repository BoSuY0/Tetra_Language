package validation

import (
	"fmt"

	"tetra_language/compiler/internal/allocplan"
	"tetra_language/compiler/internal/ir"
	"tetra_language/compiler/internal/memorypipeline"
)

// ValidateAllocationLoweringWithLoopCurrentOwnerFinalCapabilityV1 is a
// candidate State-origin final check. It is not called by the public direct
// Plan validators or selected compiler output route.
func ValidateAllocationLoweringWithLoopCurrentOwnerFinalCapabilityV1(
	capability *memorypipeline.LoopCurrentOwnerFinalCapabilityV1,
	plan *allocplan.Plan,
	actual, summary *ir.IRProgram,
) error {
	if capability == nil {
		return fmt.Errorf("allocation lowering validation: missing loop current owner State capability")
	}
	if err := capability.VerifyFinalProgramsV1(plan, actual, summary); err != nil {
		return fmt.Errorf("allocation lowering validation: loop current owner State origin: %w", err)
	}
	if err := verifyLiteralIslandLoopFinalPolicyV2(plan, actual, summary); err != nil {
		return err
	}
	if err := verifyLoopCurrentOwnerPhysicalCandidateV1(plan, actual, summary); err != nil {
		return fmt.Errorf("allocation lowering validation: loop current owner final proof: %w", err)
	}
	return validateAllocationLoweringWithProvenLoopCurrentV1(
		plan, actual, summary, nil, plan.LoopCurrentOwnerPhysicalV1[0].Function,
	)
}
