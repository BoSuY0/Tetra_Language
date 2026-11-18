package validation

import (
	"fmt"
	"reflect"

	"tetra_language/compiler/internal/ir"
)

// validateReleaseAuthorityV1 checks that a translation left the function's
// release lifecycle alone: the same authority-carrying instructions, in the
// same order, and the same owned entry parameters.
//
// It is additional to scalar equivalence, not a proof of cleanup coverage or of
// CFG equivalence. A pass that deliberately rewrites the lifecycle needs an
// explicit canonical plan delta, not a relaxation of this check.
func validateReleaseAuthorityV1(before, after ir.IRFunc) error {
	if before.NativeIslandCapabilityV2 != after.NativeIslandCapabilityV2 {
		return fmt.Errorf("translation validation: %s Island capability lane changed", before.Name)
	}
	if err := validateIslandExplicitSelectionV2(before, after); err != nil {
		return err
	}
	if !reflect.DeepEqual(before.OwnedParams, after.OwnedParams) {
		return fmt.Errorf(
			"translation validation: %s entry release authority changed",
			before.Name,
		)
	}
	if err := validateReleaseGuardPredicatesV1(before, after); err != nil {
		return err
	}
	beforeEvents := releaseAuthorityEventsV1(before)
	afterEvents := releaseAuthorityEventsV1(after)
	if len(beforeEvents) != len(afterEvents) {
		return fmt.Errorf(
			("translation validation: %s release authority event count " +
				"changed from %d to %d"),
			before.Name,
			len(beforeEvents),
			len(afterEvents),
		)
	}
	for index := range beforeEvents {
		if !reflect.DeepEqual(beforeEvents[index], afterEvents[index]) {
			return fmt.Errorf(
				"translation validation: %s release authority changed at event %d",
				before.Name,
				index,
			)
		}
	}
	return nil
}

// releaseAuthorityEventV1 is the part of an authority-carrying instruction that
// a translation must not rewrite. Slot numbers are left out: a pass may
// renumber locals, and validateSemanticLocalEquivalence already answers for
// what those slots hold.
type releaseAuthorityEventV1 struct {
	kind            ir.IRInstrKind
	releaseKind     ir.IRReleaseKind
	leafPath        string
	leafDescriptor  string
	plan            ir.IRReleasePlanRefV1
	producePlan     ir.IRReleasePlanRefV1
	transferPlan    ir.IRReleasePlanRefV1
	consumePlan     ir.IRReleasePlanRefV1
	islandResults   []ir.IRIslandResultPlanV2
	ownerToken      bool
	consumeToken    bool
	ownershipDomain ir.IROwnershipDomain
}

func releaseAuthorityEventsV1(fn ir.IRFunc) []releaseAuthorityEventV1 {
	var events []releaseAuthorityEventV1
	for index := range fn.Instrs {
		instr := &fn.Instrs[index]
		if !instr.HasReleaseAuthorityV1() {
			continue
		}
		events = append(events, releaseAuthorityEventV1{
			kind:            instr.Kind,
			releaseKind:     instr.ReleaseKind,
			leafPath:        instr.ReleaseLeafPath,
			leafDescriptor:  instr.ReleaseLeafDescriptor,
			plan:            instr.ReleasePlan,
			producePlan:     instr.ReleaseProducePlan,
			transferPlan:    instr.ReleaseTransferPlan,
			consumePlan:     instr.ReleaseConsumePlan,
			islandResults:   instr.IslandResultPlansV2,
			ownerToken:      instr.HasOwnerToken,
			consumeToken:    instr.HasConsumeOwnerToken,
			ownershipDomain: instr.OwnershipDomain,
		})
	}
	return events
}
