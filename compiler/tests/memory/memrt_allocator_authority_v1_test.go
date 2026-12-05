package memory_test

import (
	"errors"
	"math"
	"sync"
	"testing"

	"tetra_language/compiler/internal/runtimeabi"
)

func newInitializedAllocatorV2ForTest(
	t *testing.T,
) (*runtimeabi.MemoryAllocatorV2, runtimeabi.MemoryDomainBindingV1) {
	t.Helper()
	runtime := runtimeabi.NewMemoryAllocatorV2()
	root, status := runtime.InitV2()
	if status != runtimeabi.MemoryRuntimeV2StatusOK {
		t.Fatalf("InitV2 status = %v", status)
	}
	if root.DomainHandle != runtimeabi.MemoryProcessRootDomainHandleV2 ||
		root.AllocatorAuthority != runtimeabi.MemoryProcessRootAllocatorAuthorityV1 {
		t.Fatalf("process binding = %#v", root)
	}
	return runtime, root
}

func bindOwnerArenaV2ForTest(
	t *testing.T,
	runtime *runtimeabi.MemoryAllocatorV2,
	class runtimeabi.MemoryTypedOwnerResolverClassV2,
) *runtimeabi.MemoryTypedOwnerArenaV2 {
	t.Helper()
	arena, err := runtimeabi.NewMemoryTypedOwnerArenaV2(class, 1)
	if err != nil {
		t.Fatalf("NewMemoryTypedOwnerArenaV2(%v): %v", class, err)
	}
	if status := runtime.BindTypedOwnerArenaV2(arena); status != runtimeabi.MemoryRuntimeV2StatusOK {
		t.Fatalf("BindTypedOwnerArenaV2(%v) status = %v", class, status)
	}
	return arena
}

func beginOwnerV2ForTest(
	t *testing.T,
	arena *runtimeabi.MemoryTypedOwnerArenaV2,
	owner runtimeabi.MemoryDomainOwnerIdentityV1,
	parent runtimeabi.MemoryDomainOwnerIdentityV1,
	sequence uint64,
	capacity uint64,
) {
	t.Helper()
	begin := runtimeabi.MemoryTypedOwnerBeginV2{
		Owner:           owner,
		Parent:          parent,
		RequestSequence: sequence,
		IslandCapacity:  capacity,
	}
	if owner.Kind == runtimeabi.MemoryDomainOwnerRuntimeV2 {
		var ok bool
		begin.ContractDigest, ok = runtimeabi.MemoryRuntimeOwnerContractDigestV2(owner.Handle)
		if !ok {
			t.Fatalf("Runtime owner handle %d has no contract digest", owner.Handle)
		}
	}
	status := arena.BeginOwnerV2(begin)
	if status != runtimeabi.MemoryRuntimeV2StatusOK {
		t.Fatalf("BeginOwnerV2(%#v) status = %v", owner, status)
	}
}

func openOwnedDomainV2ForTest(
	t *testing.T,
	runtime *runtimeabi.MemoryAllocatorV2,
	arena *runtimeabi.MemoryTypedOwnerArenaV2,
	parent runtimeabi.MemoryDomainBindingV1,
	kind runtimeabi.MemoryDomainKindV2,
	owner runtimeabi.MemoryDomainOwnerIdentityV1,
	budget uint64,
) runtimeabi.MemoryDomainBindingV1 {
	t.Helper()
	binding, status := runtime.DomainOpenV2(runtimeabi.MemoryDomainOpenRequestV2{
		Parent: parent,
		Kind:   kind,
		Owner:  owner,
		Budget: budget,
	})
	if status != runtimeabi.MemoryRuntimeV2StatusOK {
		t.Fatalf("DomainOpenV2(%#v) status = %v", owner, status)
	}
	if binding.DomainHandle == 0 || binding.AllocatorAuthority == 0 {
		t.Fatalf("DomainOpenV2 returned partial binding %#v", binding)
	}
	if status := arena.ActivateOwnerV2(owner, binding); status != runtimeabi.MemoryRuntimeV2StatusOK {
		t.Fatalf("ActivateOwnerV2(%#v) status = %v", owner, status)
	}
	return binding
}

func closeOwnedDomainV2ForTest(
	t *testing.T,
	runtime *runtimeabi.MemoryAllocatorV2,
	arena *runtimeabi.MemoryTypedOwnerArenaV2,
	owner runtimeabi.MemoryDomainOwnerIdentityV1,
	binding runtimeabi.MemoryDomainBindingV1,
) {
	t.Helper()
	if status := arena.BeginOwnerCloseV2(owner); status != runtimeabi.MemoryRuntimeV2StatusOK {
		t.Fatalf("BeginOwnerCloseV2(%#v) status = %v", owner, status)
	}
	status, err := runtime.DomainCloseV2(runtimeabi.MemoryDomainCloseRequestV2{
		Binding: binding,
		Owner:   owner,
	})
	if err != nil || status != runtimeabi.MemoryRuntimeV2StatusOK {
		t.Fatalf("DomainCloseV2(%#v) = %v, %v", owner, status, err)
	}
	if status := arena.FinishOwnerCloseV2(owner); status != runtimeabi.MemoryRuntimeV2StatusOK {
		t.Fatalf("FinishOwnerCloseV2(%#v) status = %v", owner, status)
	}
}

func TestAllocatorAuthorityLifecycleRejectsSubstitutionAndReissuesIndependently(
	t *testing.T,
) {
	t.Parallel()
	runtime, root := newInitializedAllocatorV2ForTest(t)
	arena := bindOwnerArenaV2ForTest(
		t,
		runtime,
		runtimeabi.MemoryTypedOwnerResolverActorTaskV2,
	)
	owner := runtimeabi.MemoryDomainOwnerIdentityV1{
		Kind:       runtimeabi.MemoryDomainOwnerTaskV2,
		Handle:     1,
		Generation: 1,
	}
	beginOwnerV2ForTest(t, arena, owner, runtimeabi.MemoryDomainOwnerIdentityV1{
		Kind: runtimeabi.MemoryDomainOwnerProcessV2, Handle: 1, Generation: 1,
	}, 0, 0)
	first := openOwnedDomainV2ForTest(
		t, runtime, arena, root, runtimeabi.MemoryDomainTaskV2, owner,
		runtimeabi.MemoryTaskBudgetBytesV2,
	)

	const workers = 8
	allocations := make([]runtimeabi.MemoryRawAllocationV1, workers)
	var wg sync.WaitGroup
	for index := range allocations {
		index := index
		wg.Add(1)
		go func() {
			defer wg.Done()
			allocation, status := runtime.AllocateV2(64, 16, first)
			if status != runtimeabi.MemoryRuntimeV2StatusOK {
				t.Errorf("AllocateV2[%d] status = %v", index, status)
				return
			}
			allocations[index] = allocation
		}()
	}
	wg.Wait()

	for index, allocation := range allocations {
		if allocation.DomainHandle != first.DomainHandle ||
			allocation.AllocatorAuthority != first.AllocatorAuthority {
			t.Fatalf("allocation[%d] binding = %#v, want %#v", index, allocation, first)
		}
		wrong := first
		wrong.AllocatorAuthority++
		if got, status := runtime.AllocateV2(1, 1, wrong); status != runtimeabi.MemoryRuntimeV2StatusDomainMismatch ||
			got != (runtimeabi.MemoryRawAllocationV1{}) {
			t.Fatalf("authority substitution = %#v, %v", got, status)
		}
		status, err := runtime.DropBeginV2(
			allocation.PayloadPtr,
			allocation.Token,
			allocation.DomainHandle,
			allocation.AllocatorAuthority+1,
		)
		var fatal *runtimeabi.MemoryRuntimeV2FatalError
		if status != runtimeabi.MemoryRuntimeV2StatusDomainMismatch ||
			!errors.As(err, &fatal) {
			t.Fatalf("drop authority substitution = %v, %T(%v)", status, err, err)
		}
		if status, err = runtime.DropBeginV2(
			allocation.PayloadPtr,
			allocation.Token,
			allocation.DomainHandle,
			allocation.AllocatorAuthority,
		); err != nil || status != runtimeabi.MemoryRuntimeV2StatusOK {
			t.Fatalf("DropBeginV2[%d] = %v, %v", index, status, err)
		}
		if status, err = runtime.DropFinishV2(
			allocation.PayloadPtr,
			allocation.Token,
			allocation.DomainHandle,
			allocation.AllocatorAuthority,
		); err != nil || status != runtimeabi.MemoryRuntimeV2StatusOK {
			t.Fatalf("DropFinishV2[%d] = %v, %v", index, status, err)
		}
	}

	closeOwnedDomainV2ForTest(t, runtime, arena, owner, first)
	authority, ok := runtime.AllocatorAuthoritySnapshotV1(first.AllocatorAuthority)
	if !ok || authority.State != runtimeabi.MemoryAllocatorAuthorityRevokedV1 {
		t.Fatalf("revoked authority snapshot = %#v, %v", authority, ok)
	}

	owner.Generation++
	beginOwnerV2ForTest(t, arena, owner, runtimeabi.MemoryDomainOwnerIdentityV1{
		Kind: runtimeabi.MemoryDomainOwnerProcessV2, Handle: 1, Generation: 1,
	}, 0, 0)
	second := openOwnedDomainV2ForTest(
		t, runtime, arena, root, runtimeabi.MemoryDomainTaskV2, owner,
		runtimeabi.MemoryTaskBudgetBytesV2,
	)
	if second.DomainHandle == first.DomainHandle ||
		second.AllocatorAuthority == first.AllocatorAuthority {
		t.Fatalf("reissued binding reused a generation: first=%#v second=%#v", first, second)
	}
	for _, mixed := range []runtimeabi.MemoryDomainBindingV1{
		{DomainHandle: first.DomainHandle, AllocatorAuthority: second.AllocatorAuthority},
		{DomainHandle: second.DomainHandle, AllocatorAuthority: first.AllocatorAuthority},
	} {
		if got, status := runtime.AllocateV2(1, 1, mixed); status != runtimeabi.MemoryRuntimeV2StatusDomainMismatch ||
			got != (runtimeabi.MemoryRawAllocationV1{}) {
			t.Fatalf("mixed generation pair = %#v, %v", got, status)
		}
	}
	closeOwnedDomainV2ForTest(t, runtime, arena, owner, second)
}

func TestAllocatorAuthorityGenerationExhaustionAndAllocatorInstancesAreIndependent(
	t *testing.T,
) {
	t.Parallel()
	if next, ok := runtimeabi.NextMemoryAllocatorAuthorityGenerationV1(0); ok || next != 0 {
		t.Fatalf("zero authority generation advanced to %d, %v", next, ok)
	}
	if next, ok := runtimeabi.NextMemoryAllocatorAuthorityGenerationV1(math.MaxUint32); ok ||
		next != 0 {
		t.Fatalf("exhausted authority generation advanced to %d, %v", next, ok)
	}
	if next, ok := runtimeabi.NextMemoryAllocatorAuthorityGenerationV1(41); !ok || next != 42 {
		t.Fatalf("authority generation advanced to %d, %v", next, ok)
	}

	first, root := newInitializedAllocatorV2ForTest(t)
	second, secondRoot := newInitializedAllocatorV2ForTest(t)
	if root != secondRoot {
		t.Fatalf("process bindings differ: %#v %#v", root, secondRoot)
	}
	allocation, status := first.AllocateV2(32, 16, root)
	if status != runtimeabi.MemoryRuntimeV2StatusOK {
		t.Fatalf("first allocator AllocateV2 status = %v", status)
	}
	status, err := second.DropBeginV2(
		allocation.PayloadPtr,
		allocation.Token,
		allocation.DomainHandle,
		allocation.AllocatorAuthority,
	)
	var fatal *runtimeabi.MemoryRuntimeV2FatalError
	if status != runtimeabi.MemoryRuntimeV2StatusStaleHandle || !errors.As(err, &fatal) {
		t.Fatalf("cross-instance drop = %v, %T(%v)", status, err, err)
	}
	status, err = first.DropBeginV2(
		allocation.PayloadPtr,
		allocation.Token+1,
		allocation.DomainHandle,
		allocation.AllocatorAuthority,
	)
	if status != runtimeabi.MemoryRuntimeV2StatusStaleHandle || !errors.As(err, &fatal) {
		t.Fatalf("bare-pointer drop = %v, %T(%v)", status, err, err)
	}
	if status, err = first.DropBeginV2(
		allocation.PayloadPtr,
		allocation.Token,
		allocation.DomainHandle,
		allocation.AllocatorAuthority,
	); status != runtimeabi.MemoryRuntimeV2StatusOK || err != nil {
		t.Fatalf("DropBeginV2 = %v, %v", status, err)
	}
	if status, err = first.DropFinishV2(
		allocation.PayloadPtr,
		allocation.Token,
		allocation.DomainHandle,
		allocation.AllocatorAuthority,
	); status != runtimeabi.MemoryRuntimeV2StatusOK || err != nil {
		t.Fatalf("DropFinishV2 = %v, %v", status, err)
	}
}
