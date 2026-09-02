package actorsrt

import (
	"encoding/binary"
	"testing"

	"tetra_language/compiler/internal/format/tobj"
	"tetra_language/compiler/internal/runtimeabi"
)

func TestActorRuntimeOwnerRejectsStaleUnionAndNoncanonicalFreeRowV1(t *testing.T) {
	profile := actorRuntimeObjectUnionForTestV1(t)
	mapping, err := NewCanonicalRuntimeOwnerMappingV1()
	if err != nil {
		t.Fatal(err)
	}
	bad := tobj.CloneObjectRequirementProfileV1(profile)
	for index := range bad.Rows {
		if bad.Rows[index].Kind == tobj.ObjectContractActorRuntimeIntegratedV1 {
			bad.Rows[index].Digest[0] ^= 1
		}
	}
	before := append([]byte(nil), mapping...)
	if _, err := OpenActorRuntimeOwnerV1(ActorRuntimeOwnerConfigV1{
		ObjectContractUnion: bad,
		RuntimeOwnerMapping: mapping,
		MappingGeneration:   1,
	}); err == nil {
		t.Fatal("accepted a stale final object-contract union")
	}
	if string(mapping) != string(before) {
		t.Fatal("stale union mutated Runtime owner bytes")
	}
	mapping, _ = NewCanonicalRuntimeOwnerMappingV1()
	binary.LittleEndian.PutUint64(mapping[2*64+8:2*64+16], 1)
	if _, err := OpenActorRuntimeOwnerV1(ActorRuntimeOwnerConfigV1{
		ObjectContractUnion: profile,
		RuntimeOwnerMapping: mapping,
		MappingGeneration:   1,
	}); err == nil {
		t.Fatal("accepted a prefilled Runtime owner ordinal-two row")
	}
}

func TestActorRuntimeOwnerActivatesHandleThreeThenTypedOwnerBindV1(t *testing.T) {
	mapping, err := NewCanonicalRuntimeOwnerMappingV1()
	if err != nil {
		t.Fatal(err)
	}
	owner, err := OpenActorRuntimeOwnerV1(ActorRuntimeOwnerConfigV1{
		ObjectContractUnion: actorRuntimeObjectUnionForTestV1(t),
		RuntimeOwnerMapping: mapping,
		MappingGeneration:   1,
	})
	if err != nil {
		t.Fatal(err)
	}
	snapshot := owner.SnapshotV1()
	if snapshot.State != runtimeabi.RuntimeDomainOwnerActiveV1 || snapshot.Ordinal != 2 ||
		snapshot.Generation != 1 || snapshot.DomainHandle == 0 || snapshot.AllocatorAuthority == 0 ||
		snapshot.SubsystemContractDigest != ActorRuntimeIntegratedDigestV1 ||
		!snapshot.ActorTaskTypedOwnerActive || snapshot.ActorAdmissionReady {
		t.Fatalf("Actor Runtime owner snapshot = %#v", snapshot)
	}
	descriptor := snapshot.ActorTaskDescriptor
	if descriptor.ArenaBytes != ActorTaskArenaBytesV1 ||
		descriptor.RowBytes != ActorTaskRecordBytesV1 ||
		descriptor.RowCount != ActorTaskRecordCountV1 || descriptor.StateOffset != 8 ||
		descriptor.GenerationOffset != 0 || descriptor.DomainOffset != 464 ||
		descriptor.AuthorityOffset != 472 || descriptor.LayoutDigest != ActorTaskCompositeLayoutDigestV1 {
		t.Fatalf("ACTOR_TASK descriptor = %#v", descriptor)
	}
	registry := owner.RegistryV1()
	if registry == nil || registry.BaseV1()%ActorTaskRecordAlignV1 != 0 ||
		registry.BytesV1() != ActorTaskArenaBytesV1 {
		t.Fatal("Actor/Task registry is absent or misaligned")
	}
	first, err := registry.RecordV1(0)
	if err != nil {
		t.Fatal(err)
	}
	if first.Slot.Generation != 1 || first.JoinWaiter.JoinGeneration.Load() != 1 ||
		first.OwnedRegion.Control.Load() != 0 {
		t.Fatal("Actor/Task registry bootstrap image is not canonical")
	}
}

func TestActorRuntimeOwnerActivationTicketBindsBeforeReadyV1(t *testing.T) {
	owner := openActorRuntimeOwnerForTestV1(t)
	kernelDomain := runtimeabi.EncodeKernelHandleV1(1, 1)
	if err := owner.BindActivationTicketV1(0, kernelDomain, 1); err == nil {
		t.Fatal("activation ticket bound before the slot domain existed")
	}
	state, ticketGeneration, err := owner.ActivationTicketStateV1(0)
	if err != nil || state != runtimeabi.ActivationTicketUnboundV1 || ticketGeneration != 1 {
		t.Fatalf("rejected ticket = %d/%d/%v", state, ticketGeneration, err)
	}
	foundation, err := owner.ReserveActorTaskSlotFoundationV1(ActorSlotKindActorV1)
	if err != nil {
		t.Fatal(err)
	}
	record, err := owner.registry.RecordV1(foundation.Ordinal)
	if err != nil {
		t.Fatal(err)
	}
	if err := owner.PublishActorSlotReadyV1(
		foundation.Ordinal,
		foundation.Generation,
		ActorProgramBindingV1{
			EntryID: 0x1000, RowDigest: [32]byte{1}, Kind: ActorSlotKindActorV1, Operation: 1,
		},
	); err == nil || record.Slot.ProgramEntryID != 0 || record.Slot.ReadyTicket != 0 {
		t.Fatal("first READY publication succeeded without a bound activation ticket")
	}
	if err := owner.BindActivationTicketV1(
		foundation.Ordinal,
		foundation.Binding.DomainHandle,
		foundation.Generation+1,
	); err == nil {
		t.Fatal("activation ticket accepted a substituted slot generation")
	}
	wrongDomain := runtimeabi.EncodeKernelHandleV1(7, 7)
	if err := owner.BindActivationTicketV1(
		foundation.Ordinal,
		wrongDomain,
		foundation.Generation,
	); err == nil {
		t.Fatal("activation ticket accepted a substituted Memory domain")
	}
	if err := owner.BindActivationTicketV1(
		foundation.Ordinal,
		foundation.Binding.DomainHandle,
		foundation.Generation,
	); err != nil {
		t.Fatal(err)
	}
	state, ticketGeneration, err = owner.ActivationTicketStateV1(foundation.Ordinal)
	if err != nil || state != runtimeabi.ActivationTicketDormantV1 || ticketGeneration != 1 {
		t.Fatalf("bound ticket = %d/%d/%v", state, ticketGeneration, err)
	}
	if err := owner.BindActivationTicketV1(
		foundation.Ordinal,
		foundation.Binding.DomainHandle,
		foundation.Generation,
	); err == nil {
		t.Fatal("duplicate activation-ticket bind succeeded")
	}
}

func TestActorRuntimeOwnerReadyRejectsSubstitutedMemoryPairV1(t *testing.T) {
	owner := openActorRuntimeOwnerForTestV1(t)
	foundation, err := owner.ReserveActorTaskSlotFoundationV1(ActorSlotKindActorV1)
	if err != nil {
		t.Fatal(err)
	}
	if err := owner.BindActivationTicketV1(
		foundation.Ordinal,
		foundation.Binding.DomainHandle,
		foundation.Generation,
	); err != nil {
		t.Fatal(err)
	}
	record, err := owner.registry.RecordV1(foundation.Ordinal)
	if err != nil {
		t.Fatal(err)
	}
	record.Slot.AllocatorAuthority ^= uint64(1) << 32
	if err := owner.PublishActorSlotReadyV1(
		foundation.Ordinal,
		foundation.Generation,
		ActorProgramBindingV1{
			EntryID: 0x1000, RowDigest: [32]byte{1}, Kind: ActorSlotKindActorV1, Operation: 1,
		},
	); err == nil || record.Slot.ProgramEntryID != 0 || record.Slot.ReadyTicket != 0 {
		t.Fatal("READY publication accepted a substituted Memory authority")
	}
}

func TestTypedOwnerBindRequiredBeforeActorDomainOpenV1(t *testing.T) {
	owner := openActorRuntimeOwnerForTestV1(t)
	allocator := runtimeabi.NewMemoryAllocatorV2()
	processRoot, status := allocator.InitV2()
	if status != runtimeabi.MemoryRuntimeV2StatusOK {
		t.Fatalf("InitV2 status = %d", status)
	}
	runtimeArena, err := runtimeabi.NewMemoryTypedOwnerArenaV2(
		runtimeabi.MemoryTypedOwnerResolverRuntimeV2,
		1,
	)
	if err != nil {
		t.Fatal(err)
	}
	if status = allocator.BindTypedOwnerArenaV2(runtimeArena); status !=
		runtimeabi.MemoryRuntimeV2StatusOK {
		t.Fatalf("bind Runtime arena status = %d", status)
	}
	runtimeIdentity := runtimeabi.MemoryDomainOwnerIdentityV1{
		Kind: runtimeabi.MemoryDomainOwnerRuntimeV2, Handle: 3, Generation: 1,
	}
	if status = runtimeArena.BeginOwnerV2(runtimeabi.MemoryTypedOwnerBeginV2{
		Owner: runtimeIdentity,
		Parent: runtimeabi.MemoryDomainOwnerIdentityV1{
			Kind: runtimeabi.MemoryDomainOwnerProcessV2, Handle: 1, Generation: 1,
		},
		ContractDigest: ActorRuntimeIntegratedDigestV1,
	}); status != runtimeabi.MemoryRuntimeV2StatusOK {
		t.Fatalf("begin Runtime owner status = %d", status)
	}
	runtimePair, status := allocator.DomainOpenV2(runtimeabi.MemoryDomainOpenRequestV2{
		Parent: processRoot,
		Kind:   runtimeabi.MemoryDomainExternalV2,
		Owner:  runtimeIdentity,
		Budget: runtimeabi.MemoryRuntimeActorBudgetBytesV2,
	})
	if status != runtimeabi.MemoryRuntimeV2StatusOK {
		t.Fatalf("open Runtime owner status = %d", status)
	}
	if status = runtimeArena.ActivateOwnerV2(runtimeIdentity, runtimePair); status !=
		runtimeabi.MemoryRuntimeV2StatusOK {
		t.Fatalf("activate Runtime owner status = %d", status)
	}
	unboundActorTaskArena, err := runtimeabi.NewMemoryTypedOwnerArenaV2(
		runtimeabi.MemoryTypedOwnerResolverActorTaskV2,
		1,
	)
	if err != nil {
		t.Fatal(err)
	}
	owner.allocator = allocator
	owner.processRoot = processRoot
	owner.runtimeArena = runtimeArena
	owner.runtimeIdentity = runtimeIdentity
	owner.runtimePair = runtimePair
	owner.actorTaskArena = unboundActorTaskArena
	row := owner.runtimeOwnerMapping[2*64 : 3*64]
	binary.LittleEndian.PutUint64(row[16:24], runtimePair.DomainHandle)
	binary.LittleEndian.PutUint64(row[24:32], runtimePair.AllocatorAuthority)
	if _, err := owner.ReserveActorTaskSlotFoundationV1(ActorSlotKindActorV1); err == nil {
		t.Fatal("Actor domain opened before the ACTOR_TASK typed-owner bind")
	}
	record, err := owner.registry.RecordV1(0)
	if err != nil {
		t.Fatal(err)
	}
	state, _, generation, ok := DecodeActorLifecycleWordV1(record.Slot.LifecycleWord.Load())
	ownedState, ownedEpoch, ownedOK := DecodeActorTaskOwnedControlV1(record.OwnedRegion.Control.Load())
	if !ok || state != ActorLifecycleFreeV1 || generation != 1 ||
		!ownedOK || ownedState != ActorTaskOwnedEmptyV1 || ownedEpoch != 0 ||
		record.Slot.MemoryDomainHandle != 0 || record.Slot.AllocatorAuthority != 0 ||
		owner.openSlots != 0 {
		t.Fatal("domain-open-before-bind rejection mutated slot authority")
	}
}

func TestActorSlotFoundationOpensExactActorAndTaskDomainsV1(t *testing.T) {
	owner := openActorRuntimeOwnerForTestV1(t)
	kinds := []ActorSlotKindV1{ActorSlotKindActorV1, ActorSlotKindTaskV1}
	for index, kind := range kinds {
		foundation, err := owner.ReserveActorTaskSlotFoundationV1(kind)
		if err != nil {
			t.Fatalf("reserve kind %d: %v", kind, err)
		}
		if foundation.Ordinal != uint32(index) || foundation.Generation != 1 ||
			foundation.Kind != kind || foundation.Binding == (runtimeabi.MemoryDomainBindingV1{}) {
			t.Fatalf("foundation %d = %#v", kind, foundation)
		}
		snapshot, ok := owner.allocator.DomainSnapshotV2(foundation.Binding)
		if !ok || snapshot.Parent != owner.processRoot || snapshot.Owner.Handle != uint64(index)+1 ||
			snapshot.Owner.Generation != 1 || snapshot.Binding != foundation.Binding {
			t.Fatalf("domain snapshot %d = %#v/%v", kind, snapshot, ok)
		}
		wantDomainKind := runtimeabi.MemoryDomainActorV2
		wantOwnerKind := runtimeabi.MemoryDomainOwnerActorV2
		wantBudget := runtimeabi.MemoryActorBudgetBytesV2
		wantOwnedState := ActorTaskOwnedActorReservedV1
		wantOperation := uint32(1)
		if kind == ActorSlotKindTaskV1 {
			wantDomainKind = runtimeabi.MemoryDomainTaskV2
			wantOwnerKind = runtimeabi.MemoryDomainOwnerTaskV2
			wantBudget = runtimeabi.MemoryTaskBudgetBytesV2
			wantOwnedState = ActorTaskOwnedTaskReservedV1
			wantOperation = 14
		}
		if snapshot.Kind != wantDomainKind || snapshot.Owner.Kind != wantOwnerKind ||
			snapshot.BudgetBytes != wantBudget {
			t.Fatalf("domain kind/owner/budget %d = %#v", kind, snapshot)
		}
		record, err := owner.registry.RecordV1(foundation.Ordinal)
		if err != nil {
			t.Fatal(err)
		}
		ownedState, _, ownedOK := DecodeActorTaskOwnedControlV1(record.OwnedRegion.Control.Load())
		lifecycleState, _, _, lifecycleOK := DecodeActorLifecycleWordV1(record.Slot.LifecycleWord.Load())
		if !ownedOK || ownedState != wantOwnedState ||
			!lifecycleOK || lifecycleState != ActorLifecycleInitializingV1 ||
			record.Slot.MemoryDomainHandle != foundation.Binding.DomainHandle ||
			record.Slot.AllocatorAuthority != foundation.Binding.AllocatorAuthority {
			t.Fatalf("foundation row %d is not authenticated", kind)
		}
		if err := owner.BindActivationTicketV1(
			foundation.Ordinal,
			foundation.Binding.DomainHandle,
			foundation.Generation,
		); err != nil {
			t.Fatal(err)
		}
		binding := ActorProgramBindingV1{
			EntryID:   uint32(0x1000 + index),
			RowDigest: [32]byte{byte(index + 1)},
			Kind:      kind,
			Operation: wantOperation,
		}
		wrong := binding
		wrong.Kind = ActorSlotKindV1(1 - uint64(kind))
		if err := owner.PublishActorSlotReadyV1(
			foundation.Ordinal,
			foundation.Generation,
			wrong,
		); err == nil || record.Slot.ProgramEntryID != 0 ||
			record.Slot.ActorTypeDigest != ([32]byte{}) {
			t.Fatal("wrong program kind published READY fields")
		}
		if err := owner.PublishActorSlotReadyV1(
			foundation.Ordinal,
			foundation.Generation,
			binding,
		); err != nil {
			t.Fatal(err)
		}
		lifecycleState, _, _, lifecycleOK = DecodeActorLifecycleWordV1(record.Slot.LifecycleWord.Load())
		readyGeneration, readySlotPlusOne, readyOK := runtimeabi.DecodeKernelHandleV1(
			record.Slot.ReadyTicket,
		)
		if !lifecycleOK || lifecycleState != ActorLifecycleReadyV1 ||
			record.Slot.ProgramEntryID != binding.EntryID ||
			record.Slot.ActorTypeDigest != binding.RowDigest || !readyOK ||
			readyGeneration != 1 || readySlotPlusOne != foundation.Ordinal+1 {
			t.Fatalf("READY foundation %d is incomplete", kind)
		}
	}
	if owner.openSlots != 2 {
		t.Fatalf("open Actor/Task slots = %d", owner.openSlots)
	}
}

func TestActorSlotLifecycleRollbackClosesDomainAndAdvancesIdentitiesV1(t *testing.T) {
	owner := openActorRuntimeOwnerForTestV1(t)
	foundation, err := owner.ReserveActorTaskSlotFoundationV1(ActorSlotKindActorV1)
	if err != nil {
		t.Fatal(err)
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
			EntryID: 0x1000, RowDigest: [32]byte{1}, Kind: ActorSlotKindActorV1, Operation: 1,
		},
	); err != nil {
		t.Fatal(err)
	}
	if err := owner.RollbackActorSlotFoundationV1(
		foundation.Ordinal,
		foundation.Generation,
		ActorSlotKindActorV1,
	); err != nil {
		t.Fatal(err)
	}
	record, err := owner.registry.RecordV1(foundation.Ordinal)
	if err != nil {
		t.Fatal(err)
	}
	lifecycleState, _, activationGeneration, lifecycleOK := DecodeActorLifecycleWordV1(
		record.Slot.LifecycleWord.Load(),
	)
	ownedState, ownedEpoch, ownedOK := DecodeActorTaskOwnedControlV1(
		record.OwnedRegion.Control.Load(),
	)
	ticketState, ticketGeneration, ticketErr := owner.ActivationTicketStateV1(
		foundation.Ordinal,
	)
	if !lifecycleOK || lifecycleState != ActorLifecycleFreeV1 || activationGeneration != 2 ||
		record.Slot.Generation != 2 || record.Slot.SlotFlags != 0 ||
		record.Slot.MemoryDomainHandle != 0 || record.Slot.AllocatorAuthority != 0 ||
		record.Slot.ProgramEntryID != 0 || record.Slot.ActorTypeDigest != ([32]byte{}) ||
		record.Slot.ReadyTicket != 0 || !ownedOK || ownedState != ActorTaskOwnedEmptyV1 ||
		ownedEpoch != 1 || !ActorTaskOwnedPayloadZeroV1(&record.OwnedRegion) ||
		ticketErr != nil || ticketState != runtimeabi.ActivationTicketUnboundV1 ||
		ticketGeneration != 2 || owner.openSlots != 0 {
		t.Fatalf(
			"rolled-back foundation is not canonical: "+
				"lifecycle=%d/%d owned=%d/%d ticket=%d/%d/%v open=%d",
			lifecycleState, activationGeneration, ownedState, ownedEpoch,
			ticketState, ticketGeneration, ticketErr, owner.openSlots,
		)
	}
	shadow, err := owner.shadow.LookupV1(foundation.Ordinal, 2, 2, 0)
	if err != nil {
		t.Fatal(err)
	}
	if shadow.StateFlags.Load() != uint64(ActorShadowFreeV1) || !actorShadowPayloadZeroV1(shadow) {
		t.Fatal("rolled-back Actor shadow successor is not canonical FREE")
	}
}

func TestActorSlotRollbackRejectsShadowGenerationSubstitutionBeforeMutationV1(t *testing.T) {
	owner := openActorRuntimeOwnerForTestV1(t)
	foundation, err := owner.ReserveActorTaskSlotFoundationV1(ActorSlotKindActorV1)
	if err != nil {
		t.Fatal(err)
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
			EntryID: 0x1000, RowDigest: [32]byte{1}, Kind: ActorSlotKindActorV1, Operation: 1,
		},
	); err != nil {
		t.Fatal(err)
	}
	owner.shadow.rowUncheckedV1(foundation.Ordinal).MapInstanceGeneration++
	if err := owner.RollbackActorSlotFoundationV1(
		foundation.Ordinal,
		foundation.Generation,
		ActorSlotKindActorV1,
	); err == nil {
		t.Fatal("Actor rollback accepted a substituted shadow map generation")
	}
	record, err := owner.registry.RecordV1(foundation.Ordinal)
	if err != nil {
		t.Fatal(err)
	}
	lifecycleState, _, _, lifecycleOK := DecodeActorLifecycleWordV1(
		record.Slot.LifecycleWord.Load(),
	)
	domain, domainOK := owner.allocator.DomainSnapshotV2(foundation.Binding)
	ticketState, _, ticketErr := owner.ActivationTicketStateV1(foundation.Ordinal)
	if !lifecycleOK || lifecycleState != ActorLifecycleReadyV1 ||
		record.Slot.MemoryDomainHandle != foundation.Binding.DomainHandle ||
		record.Slot.AllocatorAuthority != foundation.Binding.AllocatorAuthority ||
		!domainOK || domain.State != runtimeabi.MemoryDomainOpenStateV2 ||
		ticketErr != nil || ticketState != runtimeabi.ActivationTicketDormantV1 ||
		owner.openSlots != 1 {
		t.Fatal("shadow substitution rejection partially rolled back the foundation")
	}
}

func TestTaskSlotRollbackAdvancesSharedShadowSuccessorIdentityV1(t *testing.T) {
	owner := openActorRuntimeOwnerForTestV1(t)
	foundation, err := owner.ReserveActorTaskSlotFoundationV1(ActorSlotKindTaskV1)
	if err != nil {
		t.Fatal(err)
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
			EntryID: 0x1000, RowDigest: [32]byte{1}, Kind: ActorSlotKindTaskV1, Operation: 14,
		},
	); err != nil {
		t.Fatal(err)
	}
	if err := owner.RollbackActorSlotFoundationV1(
		foundation.Ordinal,
		foundation.Generation,
		ActorSlotKindTaskV1,
	); err != nil {
		t.Fatal(err)
	}
	shadow, err := owner.shadow.LookupV1(foundation.Ordinal, 2, 2, 0)
	if err != nil {
		t.Fatal(err)
	}
	if shadow.StateFlags.Load() != uint64(ActorShadowFreeV1) || !actorShadowPayloadZeroV1(shadow) {
		t.Fatal("Task rollback left the shared shadow successor noncanonical")
	}
}

func openActorRuntimeOwnerForTestV1(t *testing.T) *ActorRuntimeOwnerV1 {
	t.Helper()
	mapping, err := NewCanonicalRuntimeOwnerMappingV1()
	if err != nil {
		t.Fatal(err)
	}
	owner, err := OpenActorRuntimeOwnerV1(ActorRuntimeOwnerConfigV1{
		ObjectContractUnion: actorRuntimeObjectUnionForTestV1(t),
		RuntimeOwnerMapping: mapping,
		MappingGeneration:   1,
	})
	if err != nil {
		t.Fatal(err)
	}
	return owner
}

func actorRuntimeObjectUnionForTestV1(t *testing.T) tobj.ObjectRequirementProfileV1 {
	t.Helper()
	profile, err := tobj.NewObjectRequirementProfileV1(
		"linux-x64",
		tobj.ObjectRequirementRuntimeHandle3V1,
	)
	if err != nil {
		t.Fatal(err)
	}
	return profile
}
