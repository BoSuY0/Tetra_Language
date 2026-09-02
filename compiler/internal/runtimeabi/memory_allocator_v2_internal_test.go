package runtimeabi

import (
	"math"
	"testing"
)

func newAllocatorV2InternalDomainForTest(
	t *testing.T,
) (*MemoryAllocatorV2, *MemoryTypedOwnerArenaV2, MemoryDomainOwnerIdentityV1, MemoryDomainBindingV1) {
	t.Helper()
	runtime := NewMemoryAllocatorV2()
	root, status := runtime.InitV2()
	if status != MemoryRuntimeV2StatusOK {
		t.Fatalf("InitV2 status = %v", status)
	}
	arena, err := NewMemoryTypedOwnerArenaV2(MemoryTypedOwnerResolverActorTaskV2, 1)
	if err != nil {
		t.Fatalf("NewMemoryTypedOwnerArenaV2: %v", err)
	}
	if status = runtime.BindTypedOwnerArenaV2(arena); status != MemoryRuntimeV2StatusOK {
		t.Fatalf("BindTypedOwnerArenaV2 status = %v", status)
	}
	owner := MemoryDomainOwnerIdentityV1{
		Kind: MemoryDomainOwnerTaskV2, Handle: 1, Generation: 1,
	}
	if status = arena.BeginOwnerV2(MemoryTypedOwnerBeginV2{
		Owner: owner,
		Parent: MemoryDomainOwnerIdentityV1{
			Kind: MemoryDomainOwnerProcessV2, Handle: 1, Generation: 1,
		},
	}); status != MemoryRuntimeV2StatusOK {
		t.Fatalf("BeginOwnerV2 status = %v", status)
	}
	binding, status := runtime.DomainOpenV2(MemoryDomainOpenRequestV2{
		Parent: root,
		Kind:   MemoryDomainTaskV2,
		Owner:  owner,
		Budget: MemoryTaskBudgetBytesV2,
	})
	if status != MemoryRuntimeV2StatusOK {
		t.Fatalf("DomainOpenV2 status = %v", status)
	}
	if status = arena.ActivateOwnerV2(owner, binding); status != MemoryRuntimeV2StatusOK {
		t.Fatalf("ActivateOwnerV2 status = %v", status)
	}
	return runtime, arena, owner, binding
}

func TestAllocatorV2PrecommitCounterCorruptionIsFatalAndMutationFree(t *testing.T) {
	runtime, _, _, source := newAllocatorV2InternalDomainForTest(t)
	allocations := make([]MemoryRawAllocationV1, 2)
	for index := range allocations {
		allocation, status := runtime.AllocateV2(64, 16, source)
		if status != MemoryRuntimeV2StatusOK {
			t.Fatalf("AllocateV2[%d] status = %v", index, status)
		}
		allocations[index] = allocation
	}
	runtime.mu.Lock()
	sourceDomain, status := runtime.resolveActiveBindingLocked(source)
	if status != MemoryRuntimeV2StatusOK {
		runtime.mu.Unlock()
		t.Fatalf("resolve source status = %v", status)
	}
	sourceDomain.liveBlocks = 1
	runtime.mu.Unlock()

	defer func() {
		if recovered := recover(); recovered == nil {
			t.Fatal("DomainMoveV2 converted precommit corruption into a status")
		}
		for index, allocation := range allocations {
			snapshot, ok := runtime.AllocationSnapshotV2(
				allocation.PayloadPtr,
				allocation.Token,
			)
			if !ok || snapshot.DomainHandle != source.DomainHandle ||
				snapshot.AllocatorAuthority != source.AllocatorAuthority {
				t.Fatalf("fatal precommit changed allocation[%d] owner: %#v, %v",
					index, snapshot, ok)
			}
		}
	}()
	entries := make([]MemoryMoveEntryV2, len(allocations))
	for index, allocation := range allocations {
		entries[index] = MemoryMoveEntryV2{
			Pointer:         allocation.PayloadPtr,
			Token:           allocation.Token,
			SourceDomain:    source.DomainHandle,
			SourceAuthority: source.AllocatorAuthority,
		}
	}
	_, _ = runtime.DomainMoveV2(
		entries,
		MemoryDomainBindingV1{
			DomainHandle:       MemoryProcessRootDomainHandleV2,
			AllocatorAuthority: MemoryProcessRootAllocatorAuthorityV1,
		},
		MemoryTransferTaskResultV2,
		128,
		0,
	)
}

func TestAllocatorAuthorityExhaustionRetiresPairBeforeReuse(t *testing.T) {
	for _, exhausted := range []struct {
		name                string
		domainGeneration    uint32
		authorityGeneration uint32
	}{
		{"domain", math.MaxUint32, 9},
		{"authority", 9, math.MaxUint32},
	} {
		t.Run(exhausted.name, func(t *testing.T) {
			runtime := NewMemoryAllocatorV2()
			if _, status := runtime.InitV2(); status != MemoryRuntimeV2StatusOK {
				t.Fatalf("InitV2 status = %v", status)
			}
			runtime.mu.Lock()
			runtime.domains[1] = &memoryDomainSlotRuntimeV2{
				state: MemoryDomainClosedStateV2, ordinal: 1,
				generation: exhausted.domainGeneration,
			}
			runtime.authorities[1] = &memoryAllocatorAuthoritySlotV1{
				state:      MemoryAllocatorAuthorityRevokedV1,
				generation: exhausted.authorityGeneration,
			}
			runtime.freeOrdinals = []uint32{1}
			runtime.virginCursor = 2
			ordinal, domainGeneration, authorityGeneration, status :=
				runtime.reserveDomainPairLocked()
			if status != MemoryRuntimeV2StatusOK || ordinal != 2 ||
				domainGeneration != 1 || authorityGeneration != 1 {
				runtime.mu.Unlock()
				t.Fatalf("reserve after exhaustion = %d, %d, %d, %v",
					ordinal, domainGeneration, authorityGeneration, status)
			}
			retiredDomain := runtime.domains[1]
			retiredAuthority := runtime.authorities[1]
			runtime.mu.Unlock()
			if retiredDomain.state != MemoryDomainRetiredStateV2 ||
				retiredAuthority.state != MemoryAllocatorAuthorityRetiredV1 {
				t.Fatalf("exhausted pair states = %v, %v",
					retiredDomain.state, retiredAuthority.state)
			}
		})
	}
}

func TestAllocatorAuthorityIssuerEpochExhaustionIsMutationFree(t *testing.T) {
	runtime := NewMemoryAllocatorV2()
	root, status := runtime.InitV2()
	if status != MemoryRuntimeV2StatusOK {
		t.Fatalf("InitV2 status = %v", status)
	}
	arena, err := NewMemoryTypedOwnerArenaV2(MemoryTypedOwnerResolverActorTaskV2, 1)
	if err != nil {
		t.Fatalf("NewMemoryTypedOwnerArenaV2: %v", err)
	}
	if status = runtime.BindTypedOwnerArenaV2(arena); status != MemoryRuntimeV2StatusOK {
		t.Fatalf("BindTypedOwnerArenaV2 status = %v", status)
	}
	owner := MemoryDomainOwnerIdentityV1{
		Kind: MemoryDomainOwnerTaskV2, Handle: 1, Generation: 1,
	}
	if status = arena.BeginOwnerV2(MemoryTypedOwnerBeginV2{
		Owner: owner,
		Parent: MemoryDomainOwnerIdentityV1{
			Kind: MemoryDomainOwnerProcessV2, Handle: 1, Generation: 1,
		},
	}); status != MemoryRuntimeV2StatusOK {
		t.Fatalf("BeginOwnerV2 status = %v", status)
	}
	runtime.mu.Lock()
	runtime.issuerEpoch = math.MaxUint64
	beforeCursor := runtime.virginCursor
	beforeFree := append([]uint32(nil), runtime.freeOrdinals...)
	runtime.mu.Unlock()
	for attempt := 0; attempt < 2; attempt++ {
		binding, openStatus := runtime.DomainOpenV2(MemoryDomainOpenRequestV2{
			Parent: root,
			Kind:   MemoryDomainTaskV2,
			Owner:  owner,
			Budget: MemoryTaskBudgetBytesV2,
		})
		if openStatus != MemoryRuntimeV2StatusResourceExhausted ||
			binding != (MemoryDomainBindingV1{}) {
			t.Fatalf("exhausted issuer open[%d] = %#v, %v", attempt, binding, openStatus)
		}
	}
	runtime.mu.Lock()
	defer runtime.mu.Unlock()
	if runtime.issuerEpoch != math.MaxUint64 ||
		runtime.virginCursor != beforeCursor ||
		len(runtime.freeOrdinals) != len(beforeFree) ||
		runtime.nonprocessLive != 0 || runtime.domains[0].childCount != 0 {
		t.Fatalf(
			"issuer exhaustion mutated allocator: epoch=%d cursor=%d free=%v nonprocess=%d children=%d",
			runtime.issuerEpoch,
			runtime.virginCursor,
			runtime.freeOrdinals,
			runtime.nonprocessLive,
			runtime.domains[0].childCount,
		)
	}
}
