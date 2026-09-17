package semantics

import (
	"strings"
	"testing"

	"tetra_language/compiler/internal/frontend"
)

func TestActorStaticABIReassignedOwnerInvalidatesOldResult(t *testing.T) {
	source := strings.Replace(actorConsumeResultSourceV1,
		"    let result = send_typed(target, value)\n    return dispose(result)",
		"    var owner = core.make_u8(1)\n"+
			"    let result = SendResult<[]u8>.delivery_indeterminate(owner)\n"+
			"    owner = core.make_u8(2)\n    return dispose(result)", 1)
	source = strings.Replace(source, "uses actors, mem:", "uses actors, alloc, mem:", 1)
	if _, err := checkActorStaticABISource(t, source); err == nil {
		t.Fatal("old result reused the replacement allocation's authority after overwrite")
	}
}

func actorRebindSourceV1(body string) string {
	source := strings.Replace(actorConsumeResultSourceV1,
		"    let result = send_typed(target, value)\n    return dispose(result)", body, 1)
	return strings.Replace(source, "uses actors, mem:", "uses actors, alloc, mem:", 1)
}

func TestActorStaticABIReassignedOwnerKeepsReplacementIndependent(t *testing.T) {
	for _, body := range []string{
		"    var owner = core.make_u8(1)\n" +
			"    let result = SendResult<[]u8>.delivery_indeterminate(owner)\n" +
			"    owner = core.make_u8(2)\n    drop(owner)\n    return 0",
		"    var owner = core.make_u8(1)\n" +
			"    let result = SendResult<[]u8>.delivery_indeterminate(owner)\n" +
			"    owner = owner\n    return dispose(result)",
	} {
		if _, err := checkActorStaticABISource(t, actorRebindSourceV1(body)); err != nil {
			t.Fatal(err)
		}
	}
}

func TestActorStaticABIReassignedOwnerStaysInvalidAcrossControlFlow(t *testing.T) {
	for _, rebind := range []string{
		"    if value.len > 0:\n        owner = core.make_u8(2)\n",
		"    while value.len > 0:\n        owner = core.make_u8(2)\n",
	} {
		source := actorRebindSourceV1("    var owner = core.make_u8(1)\n" +
			"    let result = SendResult<[]u8>.delivery_indeterminate(owner)\n" +
			rebind + "    return dispose(result)")
		if _, err := checkActorStaticABISource(t, source); err == nil {
			t.Fatal("flow join restored an alias to a possibly replaced allocation")
		}
	}
}

func TestActorStaticABIReassignedOwnerDetachesOnlyAffectedProjection(t *testing.T) {
	state := newRegionState(nil)
	state.ownedAllocationSlices["owner.first"] = true
	state.ownedAllocationSlices["owner.second"] = true
	state.bindOwnershipAlias("view", "owner")
	before := snapshotFlow(state)
	pos := frontend.Position{Line: 2, Col: 1}
	retireAllocationAliasesForOverwriteV1("owner.first", "[]u8",
		&frontend.CallExpr{Name: "core.make_u8"}, nil, state, pos)
	state.clearConsumedTree("owner.first")
	if err := state.checkNotConsumed("view.first", pos); err == nil {
		t.Fatal("clearing the replacement resurrected a projected stale alias")
	}
	if err := state.checkNotConsumed("view.second", pos); err != nil {
		t.Fatalf("unrelated projection was invalidated: %v", err)
	}
	after := snapshotFlow(state)
	restoreFlow(state, before)
	mergeFlow(state, before, after)
	if err := state.checkNotConsumed("view.first", pos); err == nil {
		t.Fatal("snapshot join resurrected a projected stale alias")
	}
	if err := state.checkNotConsumed("view.second", pos); err != nil {
		t.Fatalf("join invalidated the unrelated projection: %v", err)
	}
}
