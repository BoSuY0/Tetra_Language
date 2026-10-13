package allocplan

import (
	"fmt"

	"tetra_language/compiler/internal/plir"
	"tetra_language/compiler/internal/releasecontract"
)

// VerifyReleasePlanForProgram binds a self-authenticated allocation plan to the
// exact PLIR release lifecycle from which lowering is about to consume it.
func VerifyReleasePlanForProgram(plan *Plan, prog *plir.Program) error {
	if plan == nil {
		return fmt.Errorf("allocplan release program verifier: missing plan")
	}
	if prog == nil {
		return fmt.Errorf("allocplan release program verifier: missing PLIR program")
	}
	seenPlanFunctions := make(map[string]struct{}, len(plan.Functions))
	for _, fn := range plan.Functions {
		if _, duplicate := seenPlanFunctions[fn.Name]; duplicate {
			return fmt.Errorf(
				"allocplan release program verifier: duplicate function plan %q",
				fn.Name,
			)
		}
		seenPlanFunctions[fn.Name] = struct{}{}
	}
	if err := VerifyPlanned(plan); err != nil {
		return err
	}
	if err := plir.VerifyProgram(prog); err != nil {
		return fmt.Errorf("allocplan release program verifier: invalid PLIR: %w", err)
	}
	if err := verifyGuardedConsumeSourcesForPLIRV2(plan, prog); err != nil {
		return err
	}
	if err := verifyGuardedConsumeViewCFGForPLIRV3(plan, prog); err != nil {
		return err
	}
	if err := VerifyLoopCurrentOwnerPhiForPLIRV1(plan, prog); err != nil {
		return err
	}

	programHasRelease := plir.ProgramHasReleaseMetadata(prog)
	planHasRelease := planHasReleaseContract(plan)
	if programHasRelease != planHasRelease {
		return fmt.Errorf(
			"allocplan release program verifier: release metadata presence mismatch",
		)
	}
	if !programHasRelease {
		return nil
	}
	if plan.ReleaseABI != prog.ReleaseABI {
		return fmt.Errorf(
			"allocplan release program verifier: release ABI %q mismatches PLIR %q",
			plan.ReleaseABI,
			prog.ReleaseABI,
		)
	}
	if plan.ReleaseDescriptorPool.Digest != prog.ReleaseDescriptorPool.Digest {
		return fmt.Errorf(
			"allocplan release program verifier: descriptor pool digest mismatch",
		)
	}

	plannedFunctions := make(map[string]FunctionPlan, len(plan.Functions))
	for _, fn := range plan.Functions {
		plannedFunctions[fn.Name] = fn
	}
	seenFunctions := make(map[string]struct{}, len(prog.Funcs))
	descriptors := releaseDescriptorIndex(prog.ReleaseDescriptorPool)
	for _, fn := range prog.Funcs {
		seenFunctions[fn.Name] = struct{}{}
		planned, ok := plannedFunctions[fn.Name]
		if !ok {
			if functionHasReleaseContract(fn) {
				return fmt.Errorf(
					"allocplan release program verifier: missing function plan %q",
					fn.Name,
				)
			}
			continue
		}
		if err := verifyFunctionReleasePlanForProgram(
			fn,
			planned,
			descriptors,
		); err != nil {
			return err
		}
	}
	for _, fn := range plan.Functions {
		if _, ok := seenFunctions[fn.Name]; ok {
			continue
		}
		if fn.ReleaseUnsupported != nil || len(fn.ReleaseBindings) != 0 ||
			len(fn.Releases) != 0 {
			return fmt.Errorf(
				"allocplan release program verifier: extra function plan %q",
				fn.Name,
			)
		}
	}
	return nil
}

func verifyFunctionReleasePlanForProgram(
	fn plir.Function,
	planned FunctionPlan,
	descriptors map[string]releasecontract.ReleaseDescriptorV1,
) error {
	if (fn.ReleaseUnsupported == nil) !=
		(planned.ReleaseUnsupported == nil) {
		return fmt.Errorf(
			("allocplan release program verifier: %s release lifecycle marker " +
				"presence mismatch"),
			fn.Name,
		)
	}
	if fn.ReleaseUnsupported != nil &&
		(fn.ReleaseUnsupported.Schema != planned.ReleaseUnsupported.Schema ||
			fn.ReleaseUnsupported.Reason != planned.ReleaseUnsupported.Reason ||
			fn.ReleaseUnsupported.Digest != planned.ReleaseUnsupported.Digest) {
		return fmt.Errorf(
			("allocplan release program verifier: %s release lifecycle marker " +
				"mismatch"),
			fn.Name,
		)
	}
	if len(planned.ReleaseBindings) != len(fn.ReleaseBindings) {
		return fmt.Errorf(
			"allocplan release program verifier: %s binding count %d, want %d",
			fn.Name,
			len(planned.ReleaseBindings),
			len(fn.ReleaseBindings),
		)
	}
	bindings := make(
		map[string]releasecontract.ReleaseBindingV1,
		len(fn.ReleaseBindings),
	)
	for _, binding := range fn.ReleaseBindings {
		bindings[binding.ID] = binding
	}
	for _, binding := range planned.ReleaseBindings {
		actual, ok := bindings[binding.ID]
		if !ok || actual.Digest != binding.Digest {
			return fmt.Errorf(
				"allocplan release program verifier: %s binding %q mismatch",
				fn.Name,
				binding.ID,
			)
		}
	}

	specs := releaseActionSpecs(fn)
	if len(planned.Releases) != len(specs) {
		return fmt.Errorf(
			"allocplan release program verifier: %s action count %d, want %d",
			fn.Name,
			len(planned.Releases),
			len(specs),
		)
	}
	releases := make(map[string]ReleasePlanV1, len(planned.Releases))
	for _, release := range planned.Releases {
		releases[release.ID] = release
	}
	for _, spec := range specs {
		binding, ok := bindings[spec.use.BindingID]
		if !ok {
			return fmt.Errorf(
				"allocplan release program verifier: %s action %q unknown binding %q",
				fn.Name,
				spec.id,
				spec.use.BindingID,
			)
		}
		descriptor, ok := descriptors[spec.use.DescriptorID]
		if !ok {
			return fmt.Errorf(
				"allocplan release program verifier: %s action %q unknown descriptor %q",
				fn.Name,
				spec.id,
				spec.use.DescriptorID,
			)
		}
		expectedID := releasePlanID(fn.Name, spec)
		release, ok := releases[expectedID]
		if !ok {
			return fmt.Errorf(
				"allocplan release program verifier: %s missing action %q",
				fn.Name,
				expectedID,
			)
		}
		if release.ActionID != spec.id || release.ActionSource != spec.source {
			return fmt.Errorf(
				"allocplan release program verifier: %s action source or identity mismatch for %q",
				fn.Name,
				expectedID,
			)
		}
		if release.Role != spec.use.Role ||
			release.BindingID != binding.ID ||
			release.BindingDigest != binding.Digest ||
			release.DescriptorID != descriptor.ID ||
			release.DescriptorAction != descriptor.Action ||
			release.EarlyReleaseSafe != descriptor.EarlyReleaseSafe ||
			!sameCanonicalStrings(release.GuardIDs, spec.use.GuardIDs) {
			return fmt.Errorf(
				"allocplan release program verifier: %s action contract mismatch for %q",
				fn.Name,
				expectedID,
			)
		}
	}
	return nil
}
