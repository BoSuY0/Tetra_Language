package memory_test

import (
	"testing"

	"tetra_language/compiler/internal/runtimeabi"
)

func TestRequestOwnerLifecycleAuthenticatesParentSequenceAndPair(t *testing.T) {
	t.Parallel()
	runtime, root := newInitializedAllocatorV2ForTest(t)
	arena := bindOwnerArenaV2ForTest(
		t, runtime, runtimeabi.MemoryTypedOwnerResolverRequestV2,
	)
	processOwner := runtimeabi.MemoryDomainOwnerIdentityV1{
		Kind: runtimeabi.MemoryDomainOwnerProcessV2, Handle: 1, Generation: 1,
	}
	owner := runtimeabi.MemoryDomainOwnerIdentityV1{
		Kind: runtimeabi.MemoryDomainOwnerRequestV2, Handle: 1, Generation: 1,
	}
	if status := arena.BeginOwnerV2(runtimeabi.MemoryTypedOwnerBeginV2{
		Owner: owner, Parent: processOwner, RequestSequence: 0,
	}); status != runtimeabi.MemoryRuntimeV2StatusInvalidArgument {
		t.Fatalf("zero request sequence status = %v", status)
	}
	beginOwnerV2ForTest(t, arena, owner, processOwner, 41, 0)

	wrongParent := root
	wrongParent.AllocatorAuthority++
	if binding, status := runtime.DomainOpenV2(runtimeabi.MemoryDomainOpenRequestV2{
		Parent: wrongParent,
		Kind:   runtimeabi.MemoryDomainRequestV2,
		Owner:  owner,
		Budget: runtimeabi.MemoryRequestBudgetBytesV2,
	}); status != runtimeabi.MemoryRuntimeV2StatusDomainMismatch ||
		binding != (runtimeabi.MemoryDomainBindingV1{}) {
		t.Fatalf("parent substitution = %#v, %v", binding, status)
	}
	if binding, status := runtime.DomainOpenV2(runtimeabi.MemoryDomainOpenRequestV2{
		Parent: root,
		Kind:   runtimeabi.MemoryDomainRequestV2,
		Owner:  owner,
		Budget: runtimeabi.MemoryRequestBudgetBytesV2 + 1,
	}); status != runtimeabi.MemoryRuntimeV2StatusBudgetExceeded ||
		binding != (runtimeabi.MemoryDomainBindingV1{}) {
		t.Fatalf("caller-selected request budget = %#v, %v", binding, status)
	}
	binding := openOwnedDomainV2ForTest(
		t, runtime, arena, root, runtimeabi.MemoryDomainRequestV2, owner,
		runtimeabi.MemoryRequestBudgetBytesV2,
	)
	row, ok := arena.OwnerSnapshotV2(owner)
	if !ok || row.State != runtimeabi.MemoryTypedOwnerActiveV2 ||
		row.RequestSequence != 41 || row.Parent != processOwner ||
		row.Binding != binding {
		t.Fatalf("request owner row = %#v, %v", row, ok)
	}
	closeOwnedDomainV2ForTest(t, runtime, arena, owner, binding)
	if row, ok = arena.OwnerSnapshotV2(owner); !ok ||
		row.State != runtimeabi.MemoryTypedOwnerFreeV2 ||
		row.Binding != (runtimeabi.MemoryDomainBindingV1{}) {
		t.Fatalf("closed request owner row = %#v, %v", row, ok)
	}

	owner.Generation++
	beginOwnerV2ForTest(t, arena, owner, processOwner, 42, 0)
	reissued := openOwnedDomainV2ForTest(
		t, runtime, arena, root, runtimeabi.MemoryDomainRequestV2, owner,
		runtimeabi.MemoryRequestBudgetBytesV2,
	)
	if reissued == binding {
		t.Fatalf("request owner reused stale domain pair %#v", binding)
	}
	closeOwnedDomainV2ForTest(t, runtime, arena, owner, reissued)
}

func TestRequestOwnerRuntimeParentRequiresExactActiveRuntimeRow(t *testing.T) {
	t.Parallel()
	runtime, root := newInitializedAllocatorV2ForTest(t)
	requestArena := bindOwnerArenaV2ForTest(
		t, runtime, runtimeabi.MemoryTypedOwnerResolverRequestV2,
	)
	runtimeArena := bindOwnerArenaV2ForTest(
		t, runtime, runtimeabi.MemoryTypedOwnerResolverRuntimeV2,
	)
	processOwner := runtimeabi.MemoryDomainOwnerIdentityV1{
		Kind: runtimeabi.MemoryDomainOwnerProcessV2, Handle: 1, Generation: 1,
	}
	runtimeOwner := runtimeabi.MemoryDomainOwnerIdentityV1{
		Kind: runtimeabi.MemoryDomainOwnerRuntimeV2, Handle: 1, Generation: 1,
	}
	requestOwner := runtimeabi.MemoryDomainOwnerIdentityV1{
		Kind: runtimeabi.MemoryDomainOwnerRequestV2, Handle: 1, Generation: 1,
	}
	beginOwnerV2ForTest(t, requestArena, requestOwner, runtimeOwner, 1, 0)
	if binding, status := runtime.DomainOpenV2(runtimeabi.MemoryDomainOpenRequestV2{
		Parent: root,
		Kind:   runtimeabi.MemoryDomainRequestV2,
		Owner:  requestOwner,
		Budget: runtimeabi.MemoryRequestBudgetBytesV2,
	}); status != runtimeabi.MemoryRuntimeV2StatusStaleHandle ||
		binding != (runtimeabi.MemoryDomainBindingV1{}) {
		t.Fatalf("request with unavailable runtime parent = %#v, %v", binding, status)
	}

	beginOwnerV2ForTest(t, runtimeArena, runtimeOwner, processOwner, 0, 0)
	runtimeBinding := openOwnedDomainV2ForTest(
		t, runtime, runtimeArena, root, runtimeabi.MemoryDomainExternalV2,
		runtimeOwner, runtimeabi.MemoryRuntimeKernelBudgetBytesV2,
	)
	requestBinding := openOwnedDomainV2ForTest(
		t, runtime, requestArena, root, runtimeabi.MemoryDomainRequestV2,
		requestOwner, runtimeabi.MemoryRequestBudgetBytesV2,
	)
	closeOwnedDomainV2ForTest(
		t, runtime, requestArena, requestOwner, requestBinding,
	)
	closeOwnedDomainV2ForTest(
		t, runtime, runtimeArena, runtimeOwner, runtimeBinding,
	)
}

func TestRequestOwnerProcessParentRejectsIdentitySubstitution(t *testing.T) {
	t.Parallel()
	runtime, root := newInitializedAllocatorV2ForTest(t)
	arena := bindOwnerArenaV2ForTest(
		t, runtime, runtimeabi.MemoryTypedOwnerResolverRequestV2,
	)
	owner := runtimeabi.MemoryDomainOwnerIdentityV1{
		Kind: runtimeabi.MemoryDomainOwnerRequestV2, Handle: 1, Generation: 1,
	}
	beginOwnerV2ForTest(t, arena, owner, runtimeabi.MemoryDomainOwnerIdentityV1{
		Kind: runtimeabi.MemoryDomainOwnerProcessV2, Handle: 2, Generation: 1,
	}, 1, 0)
	if binding, status := runtime.DomainOpenV2(runtimeabi.MemoryDomainOpenRequestV2{
		Parent: root,
		Kind:   runtimeabi.MemoryDomainRequestV2,
		Owner:  owner,
		Budget: runtimeabi.MemoryRequestBudgetBytesV2,
	}); status != runtimeabi.MemoryRuntimeV2StatusDomainMismatch ||
		binding != (runtimeabi.MemoryDomainBindingV1{}) {
		t.Fatalf("request process-parent substitution = %#v, %v", binding, status)
	}
}
