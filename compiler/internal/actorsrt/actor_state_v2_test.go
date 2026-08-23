package actorsrt

import (
	"crypto/sha256"
	"errors"
	"slices"
	"testing"

	"tetra_language/compiler/internal/releasecontract"
	"tetra_language/compiler/internal/releasederive"
	"tetra_language/compiler/internal/runtimeabi"
)

func TestActorStateV2OwnsOneRootAndDropsExactlyOnceOnEveryTerminalPath(t *testing.T) {
	tests := []struct {
		name   string
		reason ActorStateTerminalReasonV2
		fault  ActorStateDropFaultV2
	}{
		{name: "normal", reason: ActorStateTerminalNormalV2},
		{name: "error", reason: ActorStateTerminalErrorV2, fault: ActorStateDropFaultAfterFirstFieldV2},
		{name: "cancel", reason: ActorStateTerminalCanceledV2},
		{name: "restart", reason: ActorStateTerminalRestartV2},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			owner := openActorRuntimeOwnerForTestV1(t)
			foundation, err := owner.ReserveActorTaskSlotFoundationV1(ActorSlotKindActorV1)
			if err != nil {
				t.Fatal(err)
			}
			descriptor := actorStateRuntimeDescriptorForTestV2(t)
			initial := []byte{1, 0, 0, 0, 0, 0, 0, 0, 2, 0, 0, 0, 0, 0, 0, 0}
			handle, err := owner.InitializeActorStateV2(
				foundation,
				descriptor,
				initial,
				ActorStateInitFaultNoneV2,
			)
			if err != nil {
				t.Fatal(err)
			}
			if handle.MoveCount != 1 || handle.StateRoot == 0 || handle.AllocationToken == 0 {
				t.Fatalf("state handle = %#v", handle)
			}
			descriptor.DropFields[0].Path = "replaced"
			descriptor.StateContract.Fields[0].Name = "replaced"
			descriptor.Registry.Types[0].TypeName = "replaced"
			borrowed, err := owner.BorrowActorStateV2(handle)
			if err != nil || !slices.Equal(borrowed, initial) {
				t.Fatalf("borrowed state = %v, %v", borrowed, err)
			}
			if err := owner.InoutActorStateV2(handle, 8, []byte{9}); err != nil {
				t.Fatal(err)
			}
			borrowed, err = owner.BorrowActorStateV2(handle)
			if err != nil || borrowed[8] != 9 || handle.StateRoot == 0 {
				t.Fatalf("inout state = %v, %v", borrowed, err)
			}
			if err := owner.BindActivationTicketV1(
				foundation.Ordinal,
				foundation.Binding.DomainHandle,
				foundation.Generation,
			); err != nil {
				t.Fatal(err)
			}
			if err := owner.PublishActorSlotReadyV1(
				foundation.Ordinal,
				foundation.Generation,
				ActorProgramBindingV1{
					EntryID: 0x1000, RowDigest: sha256.Sum256([]byte("Worker.run")),
					Kind: ActorSlotKindActorV1, Operation: 1,
				},
			); err != nil {
				t.Fatal(err)
			}
			claimActorCleanupForStateTestV2(t, owner, foundation.Ordinal)
			receipt, dropErr := owner.DropActorStateV2(handle, test.reason, test.fault)
			if test.fault == ActorStateDropFaultNoneV2 && dropErr != nil {
				t.Fatal(dropErr)
			}
			var injected *ActorStateInjectedFaultErrorV2
			if test.fault != ActorStateDropFaultNoneV2 &&
				(!errors.As(dropErr, &injected) || !receipt.Completed) {
				t.Fatalf("drop fault = %#v, receipt = %#v", dropErr, receipt)
			}
			if !receipt.Completed || receipt.DropCount != 1 || receipt.MoveCount != 1 ||
				receipt.PendingCleanup != 0 || receipt.LiveStateBytes != 0 ||
				!slices.Equal(receipt.DropOrder, []string{"second", "first"}) {
				t.Fatalf("drop receipt = %#v", receipt)
			}
			record, err := owner.RegistryV1().RecordV1(foundation.Ordinal)
			if err != nil {
				t.Fatal(err)
			}
			ownedState, _, ok := DecodeActorTaskOwnedControlV1(record.OwnedRegion.Control.Load())
			if !ok || ownedState != ActorTaskOwnedDomainCloseRequestedV1 ||
				record.Slot.TypedStateRoot != 0 || record.Slot.StateTypeDigest != ([32]byte{}) {
				t.Fatalf("terminal Actor state = %d/%v slot=%#v", ownedState, ok, &record.Slot)
			}
			domain, ok := owner.allocator.DomainSnapshotV2(foundation.Binding)
			if !ok || domain.LiveBlocks != 0 || domain.LiveLogicalBytes != 0 ||
				domain.RemotePending != 0 {
				t.Fatalf("terminal Actor domain = %#v/%v", domain, ok)
			}
			if snapshot := owner.StateTaskLedgerSnapshotV2(); snapshot.ActorStateBytes != 0 ||
				snapshot.DynamicUsedBytes != 0 {
				t.Fatalf("terminal STATE_TASK ledger = %#v", snapshot)
			}
			if _, err := owner.DropActorStateV2(
				handle,
				test.reason,
				ActorStateDropFaultNoneV2,
			); err == nil {
				t.Fatal("a second Actor state drop succeeded")
			}
		})
	}
}

func TestActorStateV2RejectsSecondRootTaskZeroAndMutatedOwnerBeforeAllocation(t *testing.T) {
	owner := openActorRuntimeOwnerForTestV1(t)
	foundation, err := owner.ReserveActorTaskSlotFoundationV1(ActorSlotKindActorV1)
	if err != nil {
		t.Fatal(err)
	}
	descriptor := actorStateRuntimeDescriptorForTestV2(t)
	initial := make([]byte, descriptor.StateBytes)
	handle, err := owner.InitializeActorStateV2(
		foundation,
		descriptor,
		initial,
		ActorStateInitFaultNoneV2,
	)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := owner.InitializeActorStateV2(
		foundation,
		descriptor,
		initial,
		ActorStateInitFaultNoneV2,
	); err == nil {
		t.Fatal("a second Actor state object was accepted")
	}
	mutated := handle
	mutated.StateRoot += 8
	if _, err := owner.BorrowActorStateV2(mutated); err == nil {
		t.Fatal("a replaced Actor state root was accepted")
	}
	if _, err := owner.BorrowActorStateV2(handle); err != nil {
		t.Fatalf("the original Actor state root stopped authenticating: %v", err)
	}
	record, err := owner.RegistryV1().RecordV1(foundation.Ordinal)
	if err != nil {
		t.Fatal(err)
	}
	createdSequence := record.Slot.CreatedSequence
	record.Slot.CreatedSequence = 0
	if _, err := owner.BorrowActorStateV2(handle); err == nil {
		t.Fatal("mutated Actor state publication freshness was accepted")
	}
	record.Slot.CreatedSequence = createdSequence

	taskFoundation, err := owner.ReserveActorTaskSlotFoundationV1(ActorSlotKindTaskV1)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := owner.InitializeActorStateV2(
		taskFoundation,
		descriptor,
		initial,
		ActorStateInitFaultNoneV2,
	); err == nil {
		t.Fatal("Task-zero was accepted as Actor state")
	}
	badBinding := taskFoundation
	badBinding.Kind = ActorSlotKindActorV1
	badBinding.Binding.AllocatorAuthority ^= uint64(1) << 32
	if _, err := owner.InitializeActorStateV2(
		badBinding,
		descriptor,
		initial,
		ActorStateInitFaultNoneV2,
	); err == nil {
		t.Fatal("a substituted Actor state owner pair was accepted")
	}
	snapshot := owner.StateTaskLedgerSnapshotV2()
	if snapshot.ActorStateBytes != descriptor.StateBytes {
		t.Fatalf("rejected roots changed the Actor state ledger: %#v", snapshot)
	}
}

func TestActorStateV2ConstructionFailureRollsBackAllocationDomainAndLedger(t *testing.T) {
	tests := []struct {
		name  string
		fault ActorStateInitFaultV2
	}{
		{name: "before allocation", fault: ActorStateInitFaultBeforeAllocationV2},
		{name: "after allocation", fault: ActorStateInitFaultAfterAllocationV2},
		{name: "after initialization", fault: ActorStateInitFaultAfterInitializationV2},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			owner := openActorRuntimeOwnerForTestV1(t)
			foundation, err := owner.ReserveActorTaskSlotFoundationV1(ActorSlotKindActorV1)
			if err != nil {
				t.Fatal(err)
			}
			descriptor := actorStateRuntimeDescriptorForTestV2(t)
			if _, err := owner.InitializeActorStateV2(
				foundation,
				descriptor,
				make([]byte, descriptor.StateBytes),
				test.fault,
			); err == nil {
				t.Fatal("Actor state injected fault did not fail construction")
			}
			assertActorStateConstructionRolledBackV2(t, owner, foundation, 0, 0)
		})
	}
}

func TestActorStateV2LedgerCapacityFailureRollsBackUnpublishedFoundation(t *testing.T) {
	owner := openActorRuntimeOwnerForTestV1(t)
	if err := owner.ledger.ReserveDynamicV1(
		StateTaskDynamicTaskPayloadV1,
		StateTaskDynamicCapBytesV1,
	); err != nil {
		t.Fatal(err)
	}
	foundation, err := owner.ReserveActorTaskSlotFoundationV1(ActorSlotKindActorV1)
	if err != nil {
		t.Fatal(err)
	}
	descriptor := actorStateRuntimeDescriptorForTestV2(t)
	if _, err := owner.InitializeActorStateV2(
		foundation,
		descriptor,
		make([]byte, descriptor.StateBytes),
		ActorStateInitFaultNoneV2,
	); err == nil {
		t.Fatal("Actor state ledger capacity failure did not fail construction")
	}
	assertActorStateConstructionRolledBackV2(
		t,
		owner,
		foundation,
		StateTaskDynamicCapBytesV1,
		StateTaskDynamicCapBytesV1,
	)
	if err := owner.ledger.ReleaseDynamicV1(
		StateTaskDynamicTaskPayloadV1,
		StateTaskDynamicCapBytesV1,
	); err != nil {
		t.Fatal(err)
	}
}

func TestActorStateV2AllocationCapacityFailureRollsBackUnpublishedFoundation(t *testing.T) {
	owner := openActorRuntimeOwnerForTestV1(t)
	foundation, err := owner.ReserveActorTaskSlotFoundationV1(ActorSlotKindActorV1)
	if err != nil {
		t.Fatal(err)
	}
	descriptor := actorStateRuntimeDescriptorForTestV2(t)
	if _, err := owner.InitializeActorStateV2(
		foundation,
		descriptor,
		make([]byte, descriptor.StateBytes),
		ActorStateInitFaultAllocationCapacityV2,
	); err == nil {
		t.Fatal("Actor state allocation capacity failure did not fail construction")
	}
	assertActorStateConstructionRolledBackV2(t, owner, foundation, 0, 0)
}

func assertActorStateConstructionRolledBackV2(
	t *testing.T,
	owner *ActorRuntimeOwnerV1,
	foundation ActorTaskSlotFoundationV1,
	wantDynamicUsed uint64,
	wantTaskPayload uint64,
) {
	t.Helper()
	record, err := owner.RegistryV1().RecordV1(foundation.Ordinal)
	if err != nil {
		t.Fatal(err)
	}
	state, _, _, ok := DecodeActorLifecycleWordV1(record.Slot.LifecycleWord.Load())
	ownedState, _, ownedOK := DecodeActorTaskOwnedControlV1(record.OwnedRegion.Control.Load())
	if !ok || state != ActorLifecycleFreeV1 || !ownedOK || ownedState != ActorTaskOwnedEmptyV1 ||
		!ActorTaskOwnedPayloadZeroV1(&record.OwnedRegion) ||
		record.Slot.MemoryDomainHandle != 0 || record.Slot.AllocatorAuthority != 0 {
		t.Fatalf(
			"failed construction retained ownership: lifecycle=%d owned=%d slot=%#v",
			state,
			ownedState,
			&record.Slot,
		)
	}
	if snapshot, ok := owner.allocator.DomainSnapshotV2(foundation.Binding); ok &&
		(snapshot.State != runtimeabi.MemoryDomainClosedStateV2 &&
			snapshot.State != runtimeabi.MemoryDomainRetiredStateV2 ||
			snapshot.LiveBlocks != 0 || snapshot.LiveLogicalBytes != 0 ||
			snapshot.RemotePending != 0 || snapshot.ChildCount != 0) {
		t.Fatalf("failed construction retained an open Actor Memory domain: %#v", snapshot)
	}
	if snapshot := owner.StateTaskLedgerSnapshotV2(); snapshot.ActorStateBytes != 0 ||
		snapshot.DynamicUsedBytes != wantDynamicUsed ||
		snapshot.TaskPayloadBytes != wantTaskPayload {
		t.Fatalf("failed construction retained STATE_TASK credit: %#v", snapshot)
	}
	if owner.openSlots != 0 || len(owner.actorStates) != 0 {
		t.Fatalf("failed construction retained owner rows: slots=%d states=%d",
			owner.openSlots, len(owner.actorStates))
	}
}

func TestActorStateV2ZeroSizedStateOwnsOneAllocatedByteUntilTerminalDrop(t *testing.T) {
	stateContract, registry, pool := actorStateBoundContractForTestV2(
		t,
		"Empty",
		nil,
		nil,
	)
	descriptor, err := NewActorStateRuntimeDescriptorV2(ActorStateRuntimeDescriptorInputV2{
		StateContract: stateContract,
		Registry:      registry,
		ReleasePool:   pool,
	})
	if err != nil {
		t.Fatal(err)
	}
	owner := openActorRuntimeOwnerForTestV1(t)
	foundation, err := owner.ReserveActorTaskSlotFoundationV1(ActorSlotKindActorV1)
	if err != nil {
		t.Fatal(err)
	}
	handle, err := owner.InitializeActorStateV2(
		foundation,
		descriptor,
		nil,
		ActorStateInitFaultNoneV2,
	)
	if err != nil {
		t.Fatal(err)
	}
	record, err := owner.RegistryV1().RecordV1(foundation.Ordinal)
	if err != nil {
		t.Fatal(err)
	}
	metadata := readActorStateMetadataV2(&record.OwnedRegion)
	if handle.StateBytes != 0 || handle.StateRoot == 0 ||
		metadata.Allocation.PayloadPtr != handle.StateRoot ||
		metadata.Allocation.UsableBytes < 1 {
		t.Fatalf("zero-sized Actor state = %#v, metadata=%#v", handle, metadata)
	}
	if snapshot := owner.StateTaskLedgerSnapshotV2(); snapshot.ActorStateBytes != 1 {
		t.Fatalf("zero-sized Actor state charge = %#v", snapshot)
	}
	if err := owner.BindActivationTicketV1(
		foundation.Ordinal,
		foundation.Binding.DomainHandle,
		foundation.Generation,
	); err != nil {
		t.Fatal(err)
	}
	if err := owner.PublishActorSlotReadyV1(
		foundation.Ordinal,
		foundation.Generation,
		ActorProgramBindingV1{
			EntryID:   0x1001,
			RowDigest: sha256.Sum256([]byte("Empty.run")),
			Kind:      ActorSlotKindActorV1,
			Operation: 1,
		},
	); err != nil {
		t.Fatal(err)
	}
	claimActorCleanupForStateTestV2(t, owner, foundation.Ordinal)
	receipt, err := owner.DropActorStateV2(
		handle,
		ActorStateTerminalNormalV2,
		ActorStateDropFaultNoneV2,
	)
	if err != nil || !receipt.Completed || len(receipt.DropOrder) != 0 ||
		receipt.LiveStateBytes != 0 || receipt.PendingCleanup != 0 {
		t.Fatalf("zero-sized Actor state drop = %#v, %v", receipt, err)
	}
	if snapshot := owner.StateTaskLedgerSnapshotV2(); snapshot.ActorStateBytes != 0 ||
		snapshot.DynamicUsedBytes != 0 {
		t.Fatalf("zero-sized Actor state retained charge = %#v", snapshot)
	}
}

func TestActorStateRuntimeDescriptorV2RejectsStaleCompilerBindings(t *testing.T) {
	descriptor := actorStateRuntimeDescriptorForTestV2(t)
	stale := descriptor.StateContract
	stale.SendableRegistryDigest = actorStateDigestIdentityForTestV2("stale-registry")
	stale.Digest = ""
	var err error
	stale.Digest, err = runtimeabi.ActorStateDescriptorDigestV1(stale)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := NewActorStateRuntimeDescriptorV2(
		ActorStateRuntimeDescriptorInputV2{
			StateContract: stale,
			Registry:      descriptor.Registry,
			ReleasePool:   descriptor.ReleasePool,
		},
	); err == nil {
		t.Fatal("a stale compiler/runtime Sendable registry binding was accepted")
	}

	unbound, err := runtimeabi.NewActorStateDescriptorV1(
		"Worker",
		descriptor.StateContract.Fields,
	)
	if err != nil {
		t.Fatal(err)
	}
	wrongRelease, err := releasederive.DeriveReleaseDescriptorV1(
		releasederive.OwnershipTree{
			Kind:            releasederive.NodeOwnedRuntime,
			ShapeKey:        "actor.state." + unbound.Digest,
			RuntimeActionID: "actor.state.not-direct-drop.v1",
		},
	)
	if err != nil || wrongRelease.Root == nil {
		t.Fatalf("derive wrong Actor state release root: %#v, %v", wrongRelease.Root, err)
	}
	wrongRegistry, err := runtimeabi.FinalizeActorSendableRegistryV1(
		descriptor.Registry.Types,
		wrongRelease.Pool.Digest,
	)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := runtimeabi.BindActorStateDescriptorV1(
		unbound,
		wrongRelease.Root.DescriptorID,
		wrongRelease.Pool.Digest,
		wrongRegistry.Digest,
	); err == nil {
		t.Fatal("a nonterminal Actor state release root was accepted")
	}

	otherState, err := runtimeabi.NewActorStateDescriptorV1(
		"OtherWorker",
		descriptor.StateContract.Fields,
	)
	if err != nil {
		t.Fatal(err)
	}
	substituteRelease, err := releasederive.DeriveReleaseDescriptorV1(
		releasederive.OwnershipTree{
			Kind:            releasederive.NodeOwnedRuntime,
			ShapeKey:        "actor.state." + otherState.Digest,
			RuntimeActionID: "actor.state.direct-drop.v1",
		},
	)
	if err != nil || substituteRelease.Root == nil {
		t.Fatalf("derive substituted Actor state release root: %#v, %v",
			substituteRelease.Root, err)
	}
	substituteRegistry, err := runtimeabi.FinalizeActorSendableRegistryV1(
		descriptor.Registry.Types,
		substituteRelease.Pool.Digest,
	)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := runtimeabi.BindActorStateDescriptorV1(
		unbound,
		substituteRelease.Root.DescriptorID,
		substituteRelease.Pool.Digest,
		substituteRegistry.Digest,
	); err == nil {
		t.Fatal("another Actor state's canonical release root was accepted")
	}
}

func actorStateRuntimeDescriptorForTestV2(t *testing.T) ActorStateRuntimeDescriptorV2 {
	t.Helper()
	left, err := runtimeabi.FinalizeActorSendableTypeDescriptorV1(
		runtimeabi.ActorSendableTypeDescriptorV1{
			TypeName: "i32", TypeDigest: actorStateDigestIdentityForTestV2("i32"),
			Kind: runtimeabi.ActorSendableKindScalarV1, Slots: 1,
			LocalTransfer: runtimeabi.ActorSendableTransferCopyV1,
			WireCopy:      true, RemoteCopySafe: true,
		},
	)
	if err != nil {
		t.Fatal(err)
	}
	pair, err := runtimeabi.FinalizeActorSendableTypeDescriptorV1(
		runtimeabi.ActorSendableTypeDescriptorV1{
			TypeName: "Pair", TypeDigest: actorStateDigestIdentityForTestV2("Pair"),
			Kind: runtimeabi.ActorSendableKindStructV1, Slots: 2,
			LocalTransfer: runtimeabi.ActorSendableTransferCopyV1,
			WireCopy:      true, RemoteCopySafe: true,
			Fields: []runtimeabi.ActorSendableFieldV1{
				{Name: "first", TypeDigest: left.TypeDigest, OffsetSlots: 0, Slots: 1},
				{Name: "second", TypeDigest: left.TypeDigest, OffsetSlots: 1, Slots: 1},
			},
		},
	)
	if err != nil {
		t.Fatal(err)
	}
	stateContract, registry, pool := actorStateBoundContractForTestV2(
		t,
		"Worker",
		[]runtimeabi.ActorStateDescriptorFieldV1{
			{
				Name: "first", TypeName: "i32", TypeDigest: left.TypeDigest,
				Slot: 0, Slots: 1, Mutable: true,
			},
			{
				Name: "second", TypeName: "i32", TypeDigest: left.TypeDigest,
				Slot: 1, Slots: 1, Mutable: true,
			},
		},
		[]runtimeabi.ActorSendableTypeDescriptorV1{left, pair},
	)
	descriptor, err := NewActorStateRuntimeDescriptorV2(ActorStateRuntimeDescriptorInputV2{
		StateContract: stateContract,
		Registry:      registry,
		ReleasePool:   pool,
	})
	if err != nil {
		t.Fatal(err)
	}
	return descriptor
}

func actorStateBoundContractForTestV2(
	t *testing.T,
	actor string,
	fields []runtimeabi.ActorStateDescriptorFieldV1,
	rows []runtimeabi.ActorSendableTypeDescriptorV1,
) (
	runtimeabi.ActorStateDescriptorV1,
	runtimeabi.ActorSendableRegistryV1,
	releasecontract.ReleaseDescriptorPoolV1,
) {
	t.Helper()
	stateContract, err := runtimeabi.NewActorStateDescriptorV1(actor, fields)
	if err != nil {
		t.Fatal(err)
	}
	derived, err := releasederive.DeriveReleaseDescriptorV1(
		releasederive.OwnershipTree{
			Kind:            releasederive.NodeOwnedRuntime,
			ShapeKey:        "actor.state." + stateContract.Digest,
			RuntimeActionID: "actor.state.direct-drop.v1",
		},
	)
	if err != nil || derived.Root == nil {
		t.Fatalf("derive Actor state release root: %#v, %v", derived.Root, err)
	}
	registry, err := runtimeabi.FinalizeActorSendableRegistryV1(
		rows,
		derived.Pool.Digest,
	)
	if err != nil {
		t.Fatal(err)
	}
	stateContract, err = runtimeabi.BindActorStateDescriptorV1(
		stateContract,
		derived.Root.DescriptorID,
		derived.Pool.Digest,
		registry.Digest,
	)
	if err != nil {
		t.Fatal(err)
	}
	return stateContract, registry, derived.Pool
}

func actorStateDigestIdentityForTestV2(value string) string {
	digest := sha256.Sum256([]byte(value))
	return runtimeabi.FormatActorSendableDigestV1(digest)
}

func claimActorCleanupForStateTestV2(t *testing.T, owner *ActorRuntimeOwnerV1, ordinal uint32) {
	t.Helper()
	record, err := owner.RegistryV1().RecordV1(ordinal)
	if err != nil {
		t.Fatal(err)
	}
	ready := record.Slot.LifecycleWord.Load()
	state, _, generation, ok := DecodeActorLifecycleWordV1(ready)
	if !ok || state != ActorLifecycleReadyV1 {
		t.Fatalf("lifecycle before cleanup = %d/%v", state, ok)
	}
	scheduled, err := EncodeActorLifecycleWordV1(
		ActorLifecycleScheduledV1,
		uint16(actorLifecycleQueuedMaskV1),
		generation,
	)
	if err != nil || record.Slot.CompareAndSwapLifecycleV1(ready, scheduled) != nil {
		t.Fatalf("schedule cleanup: %v", err)
	}
	terminalScheduled, err := EncodeActorLifecycleWordV1(
		ActorLifecycleScheduledV1,
		uint16(actorLifecycleQueuedMaskV1|actorLifecycleCancelMaskV1|actorLifecycleTerminalMaskV1),
		generation,
	)
	if err != nil || record.Slot.CompareAndSwapLifecycleV1(scheduled, terminalScheduled) != nil {
		t.Fatalf("mark terminal cleanup: %v", err)
	}
	cleanupRunning, err := EncodeActorLifecycleWordV1(
		ActorLifecycleCleanupRunningV1,
		uint16(actorLifecycleCancelMaskV1|actorLifecycleTerminalMaskV1|
			actorLifecycleCleanupMaskV1|(uint64(1)<<9)),
		generation+1,
	)
	if err != nil || record.Slot.CompareAndSwapLifecycleV1(terminalScheduled, cleanupRunning) != nil {
		t.Fatalf("claim cleanup: %v", err)
	}
}
