package plir

import (
	"testing"

	"tetra_language/compiler/internal/semantics"
)

func guardedSumJoinBuilderV17(canonical bool) *cleanupPlanBuilder {
	base := valueID(ValueLocal, "o")
	binding := func(id, typeName string) ReleaseBindingV1 {
		return ReleaseBindingV1{ID: id, ValueID: base, TypeName: typeName, DescriptorID: "d-tri"}
	}
	return &cleanupPlanBuilder{builder: &builder{
		fn: semantics.CheckedFunc{CanonicalAggregateReleaseV1: canonical},
		types: map[string]*semantics.TypeInfo{
			"Tri": {Kind: semantics.TypeEnum}, "Box": {Kind: semantics.TypeStruct},
		},
		releaseBindingByID: map[string]ReleaseBindingV1{
			"b0": binding("b0", "Tri"), "b1": binding("b1", "Tri"),
			"b2": binding("b2", "Box"), "s0": binding("s0", "Box"),
		},
	}}
}

func guardedSumJoinOwnerV17(bindingID string) cleanupPlanItem {
	return cleanupPlanItem{
		kind: "release", ownerPath: "o", releaseBindingID: bindingID,
		releaseDescriptorID: "d-tri", guardIDs: []string{"g0"},
	}
}

func guardedSumJoinArmV17(items ...cleanupPlanItem) cleanupPlanState {
	return cleanupPlanState{owners: items}
}

// A direct enum local that one arm overwrote joins with the incoming
// generation under its one guarded descriptor. A join where no arm changed
// the generation, a non-canonical function, a field owner, a struct local,
// a binding of another type, a duplicate or missing owner and a loop body
// are not this proof.
func TestAggregateResidueV17GuardedSumBranchJoin(t *testing.T) {
	incoming := guardedSumJoinOwnerV17("b0")
	overwritten := guardedSumJoinArmV17(guardedSumJoinOwnerV17("b1"))
	kept := guardedSumJoinArmV17(guardedSumJoinOwnerV17("b0"))
	if !guardedSumJoinBuilderV17(true).guardedSumBranchSuccessorV17(
		incoming, []cleanupPlanState{overwritten, kept}) {
		t.Fatal("overwritten enum local join refused")
	}
	field := incoming
	field.ownerPath = "h.msg"
	otherGuard := guardedSumJoinOwnerV17("b1")
	otherGuard.guardIDs = []string{"g1"}
	looped := guardedSumJoinBuilderV17(true)
	looped.loops = []cleanupPlanLoopScope{{}}
	for _, row := range []struct {
		name     string
		p        *cleanupPlanBuilder
		incoming cleanupPlanItem
		arms     []cleanupPlanState
	}{
		{"unchanged", guardedSumJoinBuilderV17(true), incoming,
			[]cleanupPlanState{kept, kept}},
		{"non_canonical", guardedSumJoinBuilderV17(false), incoming,
			[]cleanupPlanState{overwritten, kept}},
		{"loop", looped, incoming, []cleanupPlanState{overwritten, kept}},
		{"one_arm", guardedSumJoinBuilderV17(true), incoming,
			[]cleanupPlanState{overwritten}},
		{"field_owner", guardedSumJoinBuilderV17(true), field,
			[]cleanupPlanState{overwritten, kept}},
		{"struct_local", guardedSumJoinBuilderV17(true), guardedSumJoinOwnerV17("s0"),
			[]cleanupPlanState{guardedSumJoinArmV17(guardedSumJoinOwnerV17("b2")), kept}},
		{"other_type", guardedSumJoinBuilderV17(true), incoming,
			[]cleanupPlanState{guardedSumJoinArmV17(guardedSumJoinOwnerV17("b2")), kept}},
		{"other_guard", guardedSumJoinBuilderV17(true), incoming,
			[]cleanupPlanState{guardedSumJoinArmV17(otherGuard), kept}},
		{"duplicate_owner", guardedSumJoinBuilderV17(true), incoming,
			[]cleanupPlanState{guardedSumJoinArmV17(guardedSumJoinOwnerV17("b1"),
				guardedSumJoinOwnerV17("b0")), kept}},
		{"missing_owner", guardedSumJoinBuilderV17(true), incoming,
			[]cleanupPlanState{guardedSumJoinArmV17(), kept}},
		{"unknown_binding", guardedSumJoinBuilderV17(true), incoming,
			[]cleanupPlanState{guardedSumJoinArmV17(guardedSumJoinOwnerV17("bx")), kept}},
	} {
		t.Run(row.name, func(t *testing.T) {
			if row.p.guardedSumBranchSuccessorV17(row.incoming, row.arms) {
				t.Fatal("join accepted")
			}
		})
	}
}
