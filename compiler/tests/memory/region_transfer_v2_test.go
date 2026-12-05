package memory_test

import (
	"testing"

	"tetra_language/compiler/internal/islandkernel"
	"tetra_language/compiler/internal/runtimeabi"
)

func TestRegionTransferV2UsesAtomicMemrtCommit(t *testing.T) {
	t.Parallel()
	runtime, root := newInitializedAllocatorV2ForTest(t)
	actorArena := bindOwnerArenaV2ForTest(
		t,
		runtime,
		runtimeabi.MemoryTypedOwnerResolverActorTaskV2,
	)
	sourceOwner := runtimeabi.MemoryDomainOwnerIdentityV1{
		Kind: runtimeabi.MemoryDomainOwnerActorV2, Handle: 1, Generation: 1,
	}
	destinationOwner := runtimeabi.MemoryDomainOwnerIdentityV1{
		Kind: runtimeabi.MemoryDomainOwnerActorV2, Handle: 2, Generation: 1,
	}
	source := openActorDomainForRegionTransferV2(t, runtime, actorArena, root, sourceOwner)
	destination := openActorDomainForRegionTransferV2(t, runtime, actorArena, root, destinationOwner)

	allocation, status := runtime.AllocateV2(31, 16, source)
	if status != runtimeabi.MemoryRuntimeV2StatusOK {
		t.Fatalf("AllocateV2 status = %v", status)
	}
	entry := runtimeabi.MemoryMoveEntryV2{
		Pointer: allocation.PayloadPtr, Token: allocation.Token,
		SourceDomain: source.DomainHandle, SourceAuthority: source.AllocatorAuthority,
	}
	status, err := islandkernel.TransferRegionsV2(
		runtime,
		islandkernel.RegionTransferRequestV2{
			Entries: []runtimeabi.MemoryMoveEntryV2{entry}, Destination: destination,
			TransferKind: runtimeabi.MemoryTransferActorMessageV2,
			LogicalBytes: 31, CompilerBorrowsClosed: true,
		},
	)
	if err != nil || status != runtimeabi.MemoryRuntimeV2StatusOK {
		t.Fatalf("TransferRegionsV2 = %v, %v", status, err)
	}
	snapshot, ok := runtime.AllocationSnapshotV2(allocation.PayloadPtr, allocation.Token)
	if !ok || snapshot.DomainHandle != destination.DomainHandle ||
		snapshot.AllocatorAuthority != destination.AllocatorAuthority {
		t.Fatalf("moved allocation = %+v, %v", snapshot, ok)
	}
}

func TestRegionTransferV2RejectsBoundariesWithoutPartialMutation(t *testing.T) {
	t.Parallel()
	runtime, root := newInitializedAllocatorV2ForTest(t)
	actorArena := bindOwnerArenaV2ForTest(
		t,
		runtime,
		runtimeabi.MemoryTypedOwnerResolverActorTaskV2,
	)
	owner := runtimeabi.MemoryDomainOwnerIdentityV1{
		Kind: runtimeabi.MemoryDomainOwnerActorV2, Handle: 1, Generation: 1,
	}
	source := openActorDomainForRegionTransferV2(t, runtime, actorArena, root, owner)
	allocation, status := runtime.AllocateV2(7, 8, source)
	if status != runtimeabi.MemoryRuntimeV2StatusOK {
		t.Fatalf("AllocateV2 status = %v", status)
	}
	entry := runtimeabi.MemoryMoveEntryV2{
		Pointer: allocation.PayloadPtr, Token: allocation.Token,
		SourceDomain: source.DomainHandle, SourceAuthority: source.AllocatorAuthority,
	}
	tests := []struct {
		name    string
		request islandkernel.RegionTransferRequestV2
	}{
		{"live compiler borrow", islandkernel.RegionTransferRequestV2{
			Entries: []runtimeabi.MemoryMoveEntryV2{entry}, Destination: root,
			TransferKind: runtimeabi.MemoryTransferActorMessageV2,
			LogicalBytes: 7, CompilerBorrowsClosed: false,
		}},
		{"duplicate", islandkernel.RegionTransferRequestV2{
			Entries: []runtimeabi.MemoryMoveEntryV2{entry, entry}, Destination: root,
			TransferKind: runtimeabi.MemoryTransferActorMessageV2,
			LogicalBytes: 14, CompilerBorrowsClosed: true,
		}},
		{"logical sum mismatch", islandkernel.RegionTransferRequestV2{
			Entries: []runtimeabi.MemoryMoveEntryV2{entry}, Destination: root,
			TransferKind: runtimeabi.MemoryTransferActorMessageV2,
			LogicalBytes: 8, CompilerBorrowsClosed: true,
		}},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			status, err := islandkernel.TransferRegionsV2(runtime, test.request)
			if err != nil || status == runtimeabi.MemoryRuntimeV2StatusOK {
				t.Fatalf("TransferRegionsV2 = %v, %v", status, err)
			}
			snapshot, ok := runtime.AllocationSnapshotV2(allocation.PayloadPtr, allocation.Token)
			if !ok || snapshot.DomainHandle != source.DomainHandle ||
				snapshot.AllocatorAuthority != source.AllocatorAuthority {
				t.Fatalf("rejected transfer mutated owner: %+v, %v", snapshot, ok)
			}
		})
	}
	tooMany := make([]runtimeabi.MemoryMoveEntryV2, 257)
	for index := range tooMany {
		tooMany[index] = runtimeabi.MemoryMoveEntryV2{
			Pointer: uint64(index + 1), Token: uint64(index+1)<<32 | 1,
			SourceDomain: source.DomainHandle, SourceAuthority: source.AllocatorAuthority,
		}
	}
	status, err := islandkernel.TransferRegionsV2(runtime, islandkernel.RegionTransferRequestV2{
		Entries: tooMany, Destination: root,
		TransferKind:          runtimeabi.MemoryTransferActorMessageV2,
		CompilerBorrowsClosed: true,
	})
	if err != nil || status != runtimeabi.MemoryRuntimeV2StatusResourceExhausted {
		t.Fatalf("257-entry transfer = %v, %v", status, err)
	}
	snapshot, ok := runtime.AllocationSnapshotV2(allocation.PayloadPtr, allocation.Token)
	if !ok || snapshot.DomainHandle != source.DomainHandle {
		t.Fatalf("257-entry transfer mutated owner: %+v, %v", snapshot, ok)
	}
	status, err = islandkernel.TransferRegionsV2(runtime, islandkernel.RegionTransferRequestV2{
		Entries: tooMany[:256], Destination: root,
		TransferKind:          runtimeabi.MemoryTransferActorMessageV2,
		CompilerBorrowsClosed: true,
	})
	// 256 entries pass the count check; the forged identities then fail validation.
	if status == runtimeabi.MemoryRuntimeV2StatusOK ||
		status == runtimeabi.MemoryRuntimeV2StatusResourceExhausted {
		t.Fatalf("256 forged entries = %v, %v", status, err)
	}
}

func TestRegionTransferV2SameDomainIsValidatedNoOp(t *testing.T) {
	t.Parallel()
	runtime, root := newInitializedAllocatorV2ForTest(t)
	allocation, status := runtime.AllocateV2(5, 8, root)
	if status != runtimeabi.MemoryRuntimeV2StatusOK {
		t.Fatalf("AllocateV2 status = %v", status)
	}
	entry := runtimeabi.MemoryMoveEntryV2{
		Pointer: allocation.PayloadPtr, Token: allocation.Token,
		SourceDomain: root.DomainHandle, SourceAuthority: root.AllocatorAuthority,
	}
	status, err := islandkernel.TransferRegionsV2(runtime, islandkernel.RegionTransferRequestV2{
		Entries: []runtimeabi.MemoryMoveEntryV2{entry}, Destination: root,
		TransferKind: runtimeabi.MemoryTransferTaskResultV2,
		LogicalBytes: 5, CompilerBorrowsClosed: true,
	})
	if err != nil || status != runtimeabi.MemoryRuntimeV2StatusOK {
		t.Fatalf("same-domain TransferRegionsV2 = %v, %v", status, err)
	}
	snapshot, ok := runtime.AllocationSnapshotV2(allocation.PayloadPtr, allocation.Token)
	if !ok || snapshot != allocation {
		t.Fatalf("same-domain transfer mutated allocation: %+v, %v", snapshot, ok)
	}
}

func openActorDomainForRegionTransferV2(
	t *testing.T,
	runtime *runtimeabi.MemoryAllocatorV2,
	arena *runtimeabi.MemoryTypedOwnerArenaV2,
	root runtimeabi.MemoryDomainBindingV1,
	owner runtimeabi.MemoryDomainOwnerIdentityV1,
) runtimeabi.MemoryDomainBindingV1 {
	t.Helper()
	if status := arena.BeginOwnerV2(runtimeabi.MemoryTypedOwnerBeginV2{
		Owner: owner,
		Parent: runtimeabi.MemoryDomainOwnerIdentityV1{
			Kind: runtimeabi.MemoryDomainOwnerProcessV2, Handle: 1, Generation: 1,
		},
	}); status != runtimeabi.MemoryRuntimeV2StatusOK {
		t.Fatalf("BeginOwnerV2 status = %v", status)
	}
	binding, status := runtime.DomainOpenV2(runtimeabi.MemoryDomainOpenRequestV2{
		Parent: root, Kind: runtimeabi.MemoryDomainActorV2,
		Owner: owner, Budget: runtimeabi.MemoryActorBudgetBytesV2,
	})
	if status != runtimeabi.MemoryRuntimeV2StatusOK {
		t.Fatalf("DomainOpenV2 status = %v", status)
	}
	if status = arena.ActivateOwnerV2(owner, binding); status != runtimeabi.MemoryRuntimeV2StatusOK {
		t.Fatalf("ActivateOwnerV2 status = %v", status)
	}
	return binding
}
