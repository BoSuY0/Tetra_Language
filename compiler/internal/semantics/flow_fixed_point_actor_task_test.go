package semantics

import (
	"testing"

	"tetra_language/compiler/internal/frontend"
)

func TestFlowFixedPointActorTaskClearsScopedFinalizationSnapshot(t *testing.T) {
	vars := map[string]int{"task": 11}
	flow := flowSnapshot{
		reachable:          true,
		consumedVars:       map[string]frontend.Position{},
		maybeConsumedVars:  map[string]ownershipJoinConflict{},
		ownershipAliases:   map[string]string{},
		borrowedPtrAliases: map[string]string{},
		consumedResources: map[int]frontend.Position{
			11: {Line: 17, Col: 9},
		},
		resourceVars: map[string]int{
			"task": 11,
		},
		unknownResources: map[int]bool{
			11: true,
		},
		finalizedResources: map[int]resourceFinalization{
			11: {state: "joined", pos: frontend.Position{Line: 17, Col: 9}},
		},
	}

	clearLocalFlowSnapshotTree("task", vars, &flow)

	if len(flow.resourceVars) != 0 {
		t.Fatalf("scoped task resourceVars were not cleared: %#v", flow.resourceVars)
	}
	if len(flow.finalizedResources) != 0 {
		t.Fatalf("orphan task finalization was not cleared: %#v", flow.finalizedResources)
	}
	if len(flow.consumedResources) != 0 {
		t.Fatalf(
			"orphan task consumed resource fact was not cleared: %#v",
			flow.consumedResources,
		)
	}
	if len(flow.unknownResources) != 0 {
		t.Fatalf(
			"orphan task unknown resource fact was not cleared: %#v",
			flow.unknownResources,
		)
	}
}

func TestFlowFixedPointActorTaskKeepsSharedOuterResourceFinalization(t *testing.T) {
	vars := map[string]int{"task": 11}
	flow := flowSnapshot{
		reachable:          true,
		consumedVars:       map[string]frontend.Position{},
		maybeConsumedVars:  map[string]ownershipJoinConflict{},
		ownershipAliases:   map[string]string{},
		borrowedPtrAliases: map[string]string{},
		consumedResources: map[int]frontend.Position{
			11: {Line: 17, Col: 9},
		},
		resourceVars: map[string]int{
			"task":  11,
			"outer": 11,
		},
		unknownResources: map[int]bool{
			11: true,
		},
		finalizedResources: map[int]resourceFinalization{
			11: {state: "joined", pos: frontend.Position{Line: 17, Col: 9}},
		},
	}

	clearLocalFlowSnapshotTree("task", vars, &flow)

	if _, ok := flow.resourceVars["task"]; ok {
		t.Fatalf("scoped task resourceVar survived: %#v", flow.resourceVars)
	}
	if got := flow.resourceVars["outer"]; got != 11 {
		t.Fatalf("outer shared resource id = %d, want 11", got)
	}
	if _, ok := flow.finalizedResources[11]; !ok {
		t.Fatalf("shared outer finalization was incorrectly pruned")
	}
	if _, ok := flow.consumedResources[11]; !ok {
		t.Fatalf("shared outer consumed resource fact was incorrectly pruned")
	}
	if _, ok := flow.unknownResources[11]; !ok {
		t.Fatalf("shared outer unknown resource fact was incorrectly pruned")
	}
}

func TestFlowFixedPointActorTaskClearsScopedFinalizationState(t *testing.T) {
	state := newRegionState(nil)
	state.resourceVars["task"] = 21
	state.consumedResources[21] = frontend.Position{Line: 17, Col: 9}
	state.unknownResources[21] = true
	state.finalizedResources[21] = resourceFinalization{
		state: "joined",
		pos:   frontend.Position{Line: 17, Col: 9},
	}

	state.clearLocalFlowTree("task")

	if len(state.resourceVars) != 0 {
		t.Fatalf("scoped task resourceVars were not cleared: %#v", state.resourceVars)
	}
	if len(state.finalizedResources) != 0 {
		t.Fatalf("orphan task finalization was not cleared: %#v", state.finalizedResources)
	}
	if len(state.consumedResources) != 0 {
		t.Fatalf(
			"orphan task consumed resource fact was not cleared: %#v",
			state.consumedResources,
		)
	}
	if len(state.unknownResources) != 0 {
		t.Fatalf(
			"orphan task unknown resource fact was not cleared: %#v",
			state.unknownResources,
		)
	}
}
