package actorsrt

import (
	"encoding/json"
	"os"
	"path/filepath"
	"sync"
	"testing"

	"tetra_language/compiler/internal/runtimeabi"
)

func TestSchedulerQueueFrozenBoundsAndNonExecutableSnapshotV1(t *testing.T) {
	queue, err := NewSchedulerQueueV1(2)
	if err != nil {
		t.Fatal(err)
	}
	snapshot := queue.SnapshotV1()
	if snapshot.WorkerCount != 2 ||
		snapshot.LocalCapacityPerWorker != SchedulerLocalQueueCapacityV1 ||
		snapshot.GlobalCapacity != SchedulerGlobalQueueCapacityV1 ||
		SchedulerLocalQueueCapacityV1 != runtimeabi.ActorDequeCapacityV1 ||
		SchedulerGlobalQueueCapacityV1 != runtimeabi.ActorInjectionCapacityV1 ||
		SchedulerMaximumWorkersV1 != runtimeabi.MaximumCPUWorkersV1 {
		t.Fatalf("scheduler queue bounds = %#v", snapshot)
	}
	if !snapshot.NonExecutable || snapshot.PromotionEligible ||
		snapshot.ExecutedActorInstructions != 0 || snapshot.MappedStackCount != 0 ||
		snapshot.CreatedWorkerCount != 0 || snapshot.CreatedThreadCount != 0 ||
		snapshot.CreatedReactorCount != 0 {
		t.Fatalf("scheduler queue executable capability leaked: %#v", snapshot)
	}
}

func TestSchedulerQueueAdmissionAndTicketLifecycleV1(t *testing.T) {
	queue := mustSchedulerQueueForTestV1(t, 2)
	slot := schedulerSlotForTestV1(t, 1, 7, ActorLifecycleReadyV1, 0)
	if err := queue.AttachPreboundTicketV1(slot); err != nil {
		t.Fatal(err)
	}
	publication, err := queue.PublishV1(
		slot,
		7,
		SchedulerQueueInitialReadyV1,
		0,
	)
	if err != nil {
		t.Fatal(err)
	}
	if publication.TicketHandle != slot.ReadyTicket ||
		publication.QueueKind != SchedulerQueueGlobalV1 ||
		publication.PendingOnly || !publication.NonExecutable ||
		publication.PromotionEligible {
		t.Fatalf("initial publication = %#v", publication)
	}
	state, flags, generation, ok := DecodeActorLifecycleWordV1(slot.LifecycleWord.Load())
	if !ok || state != ActorLifecycleScheduledV1 ||
		flags != uint16(actorLifecycleQueuedMaskV1) || generation != 7 ||
		SchedulerQueueKindV1(slot.ReadyQueueKind.Load()) != SchedulerQueueGlobalV1 {
		t.Fatalf("published lifecycle = %d/%#x/%d/%t", state, flags, generation, ok)
	}
	ticketState, ticketGeneration, err := queue.TicketStateV1(slot.ActorSlot)
	if err != nil || ticketState != SchedulerTicketPublishedV1 || ticketGeneration != 1 {
		t.Fatalf("published ticket = %d/%d/%v", ticketState, ticketGeneration, err)
	}
	claim, err := queue.ClaimNextV1(1)
	if err != nil {
		t.Fatal(err)
	}
	if claim.TicketHandle != publication.TicketHandle ||
		claim.ActorSlot != slot.ActorSlot || claim.ActorGeneration != 7 ||
		claim.PreclaimActivationGeneration != 7 ||
		claim.QueueKind != SchedulerQueueGlobalV1 || !claim.NonExecutable ||
		claim.PromotionEligible || claim.ExecutedActorInstructions != 0 {
		t.Fatalf("queue claim = %#v", claim)
	}
	state, _, generation, ok = DecodeActorLifecycleWordV1(slot.LifecycleWord.Load())
	if !ok || state != ActorLifecycleScheduledV1 || generation != 7 ||
		slot.ReadyQueueKind.Load() != uint32(SchedulerQueueNoneV1) {
		t.Fatal("non-executable claim changed the runnable lifecycle")
	}
	advanceSchedulerClaimLifecycleForTestV1(t, slot, claim)
	nextHandle, retired, err := queue.CompleteClaimV1(claim)
	if err != nil {
		t.Fatal(err)
	}
	nextGeneration, nextSlot, validHandle := runtimeabi.DecodeKernelHandleV1(nextHandle)
	if retired || !validHandle || nextGeneration != 2 || nextSlot != slot.ActorSlot ||
		slot.ReadyTicket != nextHandle {
		t.Fatalf("ticket completion = %#x/%t", nextHandle, retired)
	}
	if _, _, err := queue.CompleteClaimV1(claim); err == nil {
		t.Fatal("duplicate ticket completion succeeded")
	}
	republished, err := queue.PublishV1(
		slot,
		7,
		SchedulerQueueCurrentWorkerRescheduleV1,
		1,
	)
	if err != nil || republished.QueueKind != SchedulerQueueLocalV1 {
		t.Fatalf("next activation generation publication = %#v/%v", republished, err)
	}
	if err := queue.ValidateV1(); err != nil {
		t.Fatal(err)
	}
}

func TestSchedulerQueueWakeDuringRunningSetsPendingWithoutTicketV1(t *testing.T) {
	queue := mustSchedulerQueueForTestV1(t, 1)
	slot := schedulerSlotForTestV1(t, 1, 9, ActorLifecycleRunningV1, 1)
	if err := queue.AttachPreboundTicketV1(slot); err != nil {
		t.Fatal(err)
	}
	publication, err := queue.PublishV1(
		slot,
		9,
		SchedulerQueueExternalWakeV1,
		0,
	)
	if err != nil {
		t.Fatal(err)
	}
	state, flags, generation, ok := DecodeActorLifecycleWordV1(slot.LifecycleWord.Load())
	if !publication.PendingOnly || publication.TicketHandle != 0 ||
		publication.QueueKind != SchedulerQueueNoneV1 || !publication.NonExecutable ||
		publication.PromotionEligible || !ok || state != ActorLifecycleRunningV1 ||
		flags&uint16(actorLifecyclePendingMaskV1) == 0 || generation != 9 ||
		slot.ReadyQueueKind.Load() != uint32(SchedulerQueueNoneV1) {
		t.Fatalf("RUNNING wake = %#v, lifecycle=%d/%#x/%d", publication, state, flags, generation)
	}
	ticketState, ticketGeneration, err := queue.TicketStateV1(slot.ActorSlot)
	if err != nil || ticketState != SchedulerTicketDormantV1 || ticketGeneration != 1 {
		t.Fatalf("RUNNING wake ticket = %d/%d/%v", ticketState, ticketGeneration, err)
	}
	second, err := queue.PublishV1(slot, 9, SchedulerQueueReactorWakeV1, 0)
	if err != nil || !second.PendingOnly {
		t.Fatalf("coalesced RUNNING wake = %#v/%v", second, err)
	}
}

func TestSchedulerQueueLocalFallbackAndCapPlusOneBeforeLifecycleMutationV1(t *testing.T) {
	queue, err := newSchedulerQueueWithLimitsV1(1, 2, 2)
	if err != nil {
		t.Fatal(err)
	}
	for slotPlusOne := uint32(1); slotPlusOne <= 3; slotPlusOne++ {
		slot := schedulerSlotForTestV1(
			t,
			slotPlusOne,
			uint64(slotPlusOne),
			ActorLifecycleRunningV1,
			1,
		)
		if err := queue.AttachPreboundTicketV1(slot); err != nil {
			t.Fatal(err)
		}
		publication, err := queue.PublishV1(
			slot,
			uint64(slotPlusOne),
			SchedulerQueueCurrentWorkerRescheduleV1,
			1,
		)
		if err != nil {
			t.Fatal(err)
		}
		want := SchedulerQueueLocalV1
		if slotPlusOne == 3 {
			want = SchedulerQueueGlobalV1
		}
		if publication.QueueKind != want {
			t.Fatalf("publication %d used queue %d, want %d", slotPlusOne, publication.QueueKind, want)
		}
	}
	fourth := schedulerSlotForTestV1(t, 4, 4, ActorLifecycleReadyV1, 0)
	if err := queue.AttachPreboundTicketV1(fourth); err != nil {
		t.Fatal(err)
	}
	if publication, err := queue.PublishV1(
		fourth,
		4,
		SchedulerQueueInitialReadyV1,
		0,
	); err != nil || publication.QueueKind != SchedulerQueueGlobalV1 {
		t.Fatalf("last GLOBAL credit = %#v/%v", publication, err)
	}
	fifth := schedulerSlotForTestV1(t, 5, 5, ActorLifecycleReadyV1, 0)
	if err := queue.AttachPreboundTicketV1(fifth); err != nil {
		t.Fatal(err)
	}
	before := fifth.LifecycleWord.Load()
	if _, err := queue.PublishV1(
		fifth,
		5,
		SchedulerQueueInitialReadyV1,
		0,
	); err == nil {
		t.Fatal("GLOBAL cap-plus-one publication succeeded")
	}
	if fifth.LifecycleWord.Load() != before ||
		fifth.ReadyQueueKind.Load() != uint32(SchedulerQueueNoneV1) {
		t.Fatal("capacity rejection mutated Actor lifecycle or queue kind")
	}
	ticketState, _, err := queue.TicketStateV1(fifth.ActorSlot)
	if err != nil || ticketState != SchedulerTicketDormantV1 {
		t.Fatal("capacity rejection consumed a ticket")
	}
	if err := queue.ValidateV1(); err != nil {
		t.Fatal(err)
	}
}

func TestTicketDuplicateStaleThirdQueueAndTerminalBoundaryV1(t *testing.T) {
	queue := mustSchedulerQueueForTestV1(t, 1)
	slot := schedulerSlotForTestV1(t, 1, 11, ActorLifecycleReadyV1, 0)
	if err := queue.AttachPreboundTicketV1(slot); err != nil {
		t.Fatal(err)
	}
	if err := queue.AttachPreboundTicketV1(slot); err == nil {
		t.Fatal("duplicate prebound ticket attachment succeeded")
	}
	duplicate := schedulerSlotForTestV1(t, 1, 11, ActorLifecycleReadyV1, 0)
	if err := queue.AttachPreboundTicketV1(duplicate); err == nil {
		t.Fatal("duplicate ticket handle attached to a second slot")
	}
	before := slot.LifecycleWord.Load()
	if _, err := queue.PublishV1(slot, 12, SchedulerQueueInitialReadyV1, 0); err == nil {
		t.Fatal("stale Actor generation succeeded")
	}
	if slot.LifecycleWord.Load() != before {
		t.Fatal("stale Actor generation mutated lifecycle")
	}
	if _, err := queue.PublishV1(slot, 11, SchedulerQueueSourceV1(255), 0); err == nil {
		t.Fatal("third queue source succeeded")
	}
	if slot.LifecycleWord.Load() != before ||
		slot.ReadyQueueKind.Load() != uint32(SchedulerQueueNoneV1) {
		t.Fatal("third queue rejection mutated lifecycle or queue kind")
	}
	stale := slot.ReadyTicket
	slot.ReadyTicket = runtimeabi.EncodeKernelHandleV1(2, slot.ActorSlot)
	if _, err := queue.PublishV1(slot, 11, SchedulerQueueInitialReadyV1, 0); err == nil {
		t.Fatal("substituted ticket generation succeeded")
	}
	if slot.LifecycleWord.Load() != before {
		t.Fatal("substituted ticket generation mutated lifecycle")
	}
	slot.ReadyTicket = stale

	rollbackQueue := mustSchedulerQueueForTestV1(t, 1)
	rollback := schedulerSlotForTestV1(t, 1, 12, ActorLifecycleReadyV1, 0)
	if err := rollbackQueue.AttachPreboundTicketV1(rollback); err != nil {
		t.Fatal(err)
	}
	observed := rollback.LifecycleWord.Load()
	waiting, err := EncodeActorLifecycleWordV1(
		ActorLifecycleWaitingV1,
		0,
		12,
	)
	if err != nil {
		t.Fatal(err)
	}
	rollback.LifecycleWord.Store(waiting)
	if _, err := rollbackQueue.PublishObservedV1(
		rollback,
		12,
		observed,
		SchedulerQueueInitialReadyV1,
		0,
	); err == nil {
		t.Fatal("stale observed lifecycle publication succeeded")
	}
	rolledState, rolledGeneration, err := rollbackQueue.TicketStateV1(
		rollback.ActorSlot,
	)
	if err != nil || rolledState != SchedulerTicketDormantV1 || rolledGeneration != 2 {
		t.Fatalf("rolled-back ticket = %d/%d/%v", rolledState, rolledGeneration, err)
	}
	if rollback.LifecycleWord.Load() != waiting ||
		rollback.ReadyQueueKind.Load() != uint32(SchedulerQueueNoneV1) {
		t.Fatal("lifecycle-CAS rollback changed lifecycle or retained queue kind")
	}
	rolledHandleGeneration, _, valid := runtimeabi.DecodeKernelHandleV1(
		rollback.ReadyTicket,
	)
	if !valid || rolledHandleGeneration != 2 {
		t.Fatalf("rolled-back handle = %#x", rollback.ReadyTicket)
	}
	rolledSnapshot := rollbackQueue.SnapshotV1()
	if rolledSnapshot.GlobalPublished != 0 || rolledSnapshot.GlobalReserved != 0 ||
		rolledSnapshot.LocalPublished[0] != 0 || rolledSnapshot.LocalReserved[0] != 0 {
		t.Fatalf("rollback leaked queue credit or cell: %#v", rolledSnapshot)
	}
	if err := rollbackQueue.ValidateV1(); err != nil {
		t.Fatal(err)
	}

	terminalQueue := mustSchedulerQueueForTestV1(t, 1)
	terminal := schedulerSlotForTestV1(t, 1, 13, ActorLifecycleReadyV1, 0)
	terminal.ReadyTicket = runtimeabi.EncodeKernelHandleV1(
		runtimeabi.ActivationTerminalFirstV1-1,
		terminal.ActorSlot,
	)
	if err := terminalQueue.AttachPreboundTicketV1(terminal); err != nil {
		t.Fatal(err)
	}
	publication, err := terminalQueue.PublishV1(
		terminal,
		13,
		SchedulerQueueInitialReadyV1,
		0,
	)
	if err != nil {
		t.Fatal(err)
	}
	claim, err := terminalQueue.ClaimNextV1(1)
	if err != nil {
		t.Fatal(err)
	}
	advanceSchedulerClaimLifecycleForTestV1(t, terminal, claim)
	handle, retired, err := terminalQueue.CompleteClaimV1(claim)
	nextTicketGeneration, nextTicketSlot, valid := runtimeabi.DecodeKernelHandleV1(handle)
	if err != nil || retired || !valid ||
		nextTicketGeneration != runtimeabi.ActivationTerminalFirstV1 ||
		nextTicketSlot != terminal.ActorSlot || handle == publication.TicketHandle {
		t.Fatalf("terminal-reserve boundary = %#x/%t/%v", handle, retired, err)
	}
	ticketState, generation, err := terminalQueue.TicketStateV1(terminal.ActorSlot)
	if err != nil || ticketState != SchedulerTicketDormantV1 ||
		generation != runtimeabi.ActivationTerminalFirstV1 {
		t.Fatalf("terminal-reserve ticket = %d/%d/%v", ticketState, generation, err)
	}

	ordinaryQueue := mustSchedulerQueueForTestV1(t, 1)
	ordinary := schedulerSlotForTestV1(t, 1, 14, ActorLifecycleReadyV1, 0)
	ordinary.ReadyTicket = runtimeabi.EncodeKernelHandleV1(
		runtimeabi.ActivationTerminalFirstV1,
		ordinary.ActorSlot,
	)
	if err := ordinaryQueue.AttachPreboundTicketV1(ordinary); err != nil {
		t.Fatal(err)
	}
	beforeOrdinary := ordinary.LifecycleWord.Load()
	if _, err := ordinaryQueue.PublishV1(
		ordinary,
		14,
		SchedulerQueueInitialReadyV1,
		0,
	); err == nil {
		t.Fatal("terminal reserve accepted ordinary work")
	}
	if ordinary.LifecycleWord.Load() != beforeOrdinary ||
		ordinary.ReadyQueueKind.Load() != uint32(SchedulerQueueNoneV1) {
		t.Fatal("terminal ordinary rejection mutated lifecycle or queue kind")
	}

	cleanupQueue := mustSchedulerQueueForTestV1(t, 1)
	cleanup := schedulerSlotForTestV1(t, 1, 15, ActorLifecycleReadyV1, 0)
	cleanup.ReadyTicket = runtimeabi.EncodeKernelHandleV1(
		runtimeabi.ActivationTerminalFirstV1,
		cleanup.ActorSlot,
	)
	if err := cleanupQueue.AttachPreboundTicketV1(cleanup); err != nil {
		t.Fatal(err)
	}
	setSchedulerCleanupWaitingForTestV1(t, cleanup, 15)
	if _, err := cleanupQueue.PublishV1(
		cleanup,
		15,
		SchedulerQueueNonRunningCleanupV1,
		0,
	); err != nil {
		t.Fatal(err)
	}
	cleanupClaim, err := cleanupQueue.ClaimNextV1(1)
	if err != nil {
		t.Fatal(err)
	}
	advanceSchedulerClaimLifecycleForTestV1(t, cleanup, cleanupClaim)
	handle, retired, err = cleanupQueue.CompleteClaimV1(cleanupClaim)
	nextTicketGeneration, _, valid = runtimeabi.DecodeKernelHandleV1(handle)
	if err != nil || retired || !valid ||
		nextTicketGeneration != runtimeabi.ActivationTerminalFirstV1+1 {
		t.Fatalf("terminal cleanup recycle = %#x/%t/%v", handle, retired, err)
	}

	lastQueue := mustSchedulerQueueForTestV1(t, 1)
	last := schedulerSlotForTestV1(t, 1, 16, ActorLifecycleReadyV1, 0)
	last.ReadyTicket = runtimeabi.EncodeKernelHandleV1(^uint32(0)-1, last.ActorSlot)
	if err := lastQueue.AttachPreboundTicketV1(last); err != nil {
		t.Fatal(err)
	}
	setSchedulerCleanupWaitingForTestV1(t, last, 16)
	if _, err := lastQueue.PublishV1(
		last,
		16,
		SchedulerQueueNonRunningCleanupV1,
		0,
	); err != nil {
		t.Fatal(err)
	}
	lastClaim, err := lastQueue.ClaimNextV1(1)
	if err != nil {
		t.Fatal(err)
	}
	advanceSchedulerClaimLifecycleForTestV1(t, last, lastClaim)
	handle, retired, err = lastQueue.CompleteClaimV1(lastClaim)
	lastGeneration, _, valid := runtimeabi.DecodeKernelHandleV1(handle)
	if err != nil || retired || !valid || lastGeneration != ^uint32(0) {
		t.Fatalf("last ticket recycle = %#x/%t/%v", handle, retired, err)
	}
	setSchedulerCleanupWaitingForTestV1(t, last, 17)
	lastBefore := last.LifecycleWord.Load()
	if _, err := lastQueue.PublishV1(
		last,
		16,
		SchedulerQueueNonRunningCleanupV1,
		0,
	); err == nil {
		t.Fatal("last ticket generation was claimed")
	}
	if last.LifecycleWord.Load() != lastBefore ||
		last.ReadyQueueKind.Load() != uint32(SchedulerQueueNoneV1) {
		t.Fatal("last-generation rejection mutated lifecycle or queue kind")
	}
	ticketState, generation, err = lastQueue.TicketStateV1(last.ActorSlot)
	if err != nil || ticketState != SchedulerTicketDormantV1 ||
		generation != ^uint32(0) {
		t.Fatalf("last dormant ticket = %d/%d/%v", ticketState, generation, err)
	}
}

func TestSchedulerQueueFairnessAgeAndDirectStealV1(t *testing.T) {
	queue, err := newSchedulerQueueWithLimitsV1(2, 16, 16)
	if err != nil {
		t.Fatal(err)
	}
	for slotPlusOne := uint32(1); slotPlusOne <= 9; slotPlusOne++ {
		slot := schedulerSlotForTestV1(
			t,
			slotPlusOne,
			uint64(slotPlusOne),
			ActorLifecycleReadyV1,
			0,
		)
		if err := queue.AttachPreboundTicketV1(slot); err != nil {
			t.Fatal(err)
		}
		if _, err := queue.PublishV1(
			slot,
			uint64(slotPlusOne),
			SchedulerQueueInitialReadyV1,
			0,
		); err != nil {
			t.Fatal(err)
		}
	}
	local := schedulerSlotForTestV1(t, 10, 10, ActorLifecycleRunningV1, 1)
	if err := queue.AttachPreboundTicketV1(local); err != nil {
		t.Fatal(err)
	}
	if _, err := queue.PublishV1(
		local,
		10,
		SchedulerQueueCurrentWorkerRescheduleV1,
		1,
	); err != nil {
		t.Fatal(err)
	}
	for selected := 0; selected < SchedulerMaximumConsecutiveGlobalV1; selected++ {
		claim, err := queue.ClaimNextV1(1)
		if err != nil {
			t.Fatal(err)
		}
		if claim.QueueKind != SchedulerQueueGlobalV1 {
			t.Fatalf("selection %d = queue %d", selected, claim.QueueKind)
		}
	}
	claim, err := queue.ClaimNextV1(1)
	if err != nil {
		t.Fatal(err)
	}
	if claim.QueueKind != SchedulerQueueLocalV1 || claim.ActorSlot != local.ActorSlot {
		t.Fatalf("8:1 fairness claim = %#v", claim)
	}
	if err := queue.ValidateV1(); err != nil {
		t.Fatal(err)
	}

	agedQueue, err := newSchedulerQueueWithLimitsV1(2, 4, 4)
	if err != nil {
		t.Fatal(err)
	}
	global := schedulerSlotForTestV1(t, 1, 21, ActorLifecycleReadyV1, 0)
	agedLocal := schedulerSlotForTestV1(t, 2, 22, ActorLifecycleRunningV1, 1)
	for _, attached := range []*ActorSlotV1{global, agedLocal} {
		if err := agedQueue.AttachPreboundTicketV1(attached); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := agedQueue.PublishV1(global, 21, SchedulerQueueInitialReadyV1, 0); err != nil {
		t.Fatal(err)
	}
	if _, err := agedQueue.PublishV1(
		agedLocal,
		22,
		SchedulerQueueCurrentWorkerRescheduleV1,
		1,
	); err != nil {
		t.Fatal(err)
	}
	agedLocal.ReadyAge.Store(SchedulerReadyAgeSaturationV1)
	claim, err = agedQueue.ClaimNextV1(1)
	if err != nil || claim.ActorSlot != agedLocal.ActorSlot {
		t.Fatalf("saturated-age claim = %#v/%v", claim, err)
	}

	stealQueue, err := newSchedulerQueueWithLimitsV1(2, 4, 4)
	if err != nil {
		t.Fatal(err)
	}
	victim := schedulerSlotForTestV1(t, 1, 31, ActorLifecycleRunningV1, 2)
	if err := stealQueue.AttachPreboundTicketV1(victim); err != nil {
		t.Fatal(err)
	}
	if _, err := stealQueue.PublishV1(
		victim,
		31,
		SchedulerQueueCurrentWorkerRescheduleV1,
		2,
	); err != nil {
		t.Fatal(err)
	}
	claim, err = stealQueue.ClaimNextV1(1)
	if err != nil || claim.ActorSlot != victim.ActorSlot ||
		claim.QueueKind != SchedulerQueueLocalV1 || claim.OwnerWorkerID != 2 {
		t.Fatalf("direct steal = %#v/%v", claim, err)
	}
}

func TestLostWakeupSchedulerQueueParkingProtocolV1(t *testing.T) {
	queue := mustSchedulerQueueForTestV1(t, 2)
	slot := schedulerSlotForTestV1(t, 1, 41, ActorLifecycleReadyV1, 0)
	if err := queue.AttachPreboundTicketV1(slot); err != nil {
		t.Fatal(err)
	}
	park, err := queue.PrepareParkV1(1)
	if err != nil {
		t.Fatal(err)
	}
	publication, err := queue.PublishV1(slot, 41, SchedulerQueueInitialReadyV1, 0)
	if err != nil {
		t.Fatal(err)
	}
	if len(publication.WokenWorkers) != 1 || publication.WokenWorkers[0] != 1 {
		t.Fatalf("GLOBAL publication wake order = %v", publication.WokenWorkers)
	}
	parked, err := queue.CommitParkV1(park)
	if err != nil || parked {
		t.Fatalf("publication/park race lost a wake: parked=%t err=%v", parked, err)
	}
	if _, err := queue.ClaimNextV1(1); err != nil {
		t.Fatal(err)
	}
	park, err = queue.PrepareParkV1(1)
	if err != nil {
		t.Fatal(err)
	}
	wake, err := queue.WakeWorkerV1(1)
	if err != nil || len(wake.WokenWorkers) != 1 || wake.WokenWorkers[0] != 1 {
		t.Fatalf("targeted wake = %#v/%v", wake, err)
	}
	parked, err = queue.CommitParkV1(park)
	if err != nil || parked {
		t.Fatalf("targeted wake/park race lost a wake: parked=%t err=%v", parked, err)
	}
	parkTwo, err := queue.PrepareParkV1(2)
	if err != nil {
		t.Fatal(err)
	}
	parkOne, err := queue.PrepareParkV1(1)
	if err != nil {
		t.Fatal(err)
	}
	wake = queue.WakeAllV1()
	if len(wake.WokenWorkers) != 2 || wake.WokenWorkers[0] != 1 || wake.WokenWorkers[1] != 2 {
		t.Fatalf("GLOBAL wake order = %v", wake.WokenWorkers)
	}
	for _, token := range []SchedulerParkTokenV1{parkOne, parkTwo} {
		parked, err = queue.CommitParkV1(token)
		if err != nil || parked {
			t.Fatalf("GLOBAL wake/park race lost a wake: parked=%t err=%v", parked, err)
		}
	}
}

func TestSchedulerQueueConcurrentTicketAdmissionV1(t *testing.T) {
	queue, err := newSchedulerQueueWithLimitsV1(4, 64, 128)
	if err != nil {
		t.Fatal(err)
	}
	const count = 64
	slots := make([]*ActorSlotV1, count)
	for index := range slots {
		slots[index] = schedulerSlotForTestV1(
			t,
			uint32(index+1),
			uint64(index+1),
			ActorLifecycleReadyV1,
			0,
		)
		if err := queue.AttachPreboundTicketV1(slots[index]); err != nil {
			t.Fatal(err)
		}
	}
	errors := make(chan error, count)
	var group sync.WaitGroup
	for index, slot := range slots {
		group.Add(1)
		go func(index int, slot *ActorSlotV1) {
			defer group.Done()
			_, err := queue.PublishV1(
				slot,
				uint64(index+1),
				SchedulerQueueInitialReadyV1,
				0,
			)
			errors <- err
		}(index, slot)
	}
	group.Wait()
	close(errors)
	for err := range errors {
		if err != nil {
			t.Fatal(err)
		}
	}
	if err := queue.ValidateV1(); err != nil {
		t.Fatal(err)
	}
	if snapshot := queue.SnapshotV1(); snapshot.GlobalPublished != count {
		t.Fatalf("concurrent GLOBAL count = %d", snapshot.GlobalPublished)
	}
}

func TestSchedulerQueueContractV1(t *testing.T) {
	contract := readSchedulerQueueContractForTestV1(t)
	if contract.Schema != "tetra.actor.scheduler-queue.v1" ||
		!contract.NonExecutable || contract.PromotionEligible ||
		contract.CellPayload != "kernel_activation_ticket_handle_only" ||
		contract.Local.Algorithm != "chase_lev" ||
		contract.Local.Capacity != SchedulerLocalQueueCapacityV1 ||
		contract.Global.Algorithm != "sequence_ring" ||
		contract.Global.Capacity != SchedulerGlobalQueueCapacityV1 ||
		contract.Fairness.MaximumConsecutiveGlobal != SchedulerMaximumConsecutiveGlobalV1 ||
		contract.Fairness.ReadyAgeSaturation != SchedulerReadyAgeSaturationV1 ||
		contract.Fairness.ContinuousReadyDispatchBound != SchedulerContinuousReadyDispatchBoundV1 {
		t.Fatalf("scheduler queue contract = %#v", contract)
	}
	if len(contract.QueueKinds) != 3 || contract.QueueKinds[0] != "NONE" ||
		contract.QueueKinds[1] != "LOCAL" || contract.QueueKinds[2] != "GLOBAL" {
		t.Fatalf("scheduler queue kinds = %v", contract.QueueKinds)
	}
}

func TestQueueConservationV1(t *testing.T) {
	queue, err := newSchedulerQueueWithLimitsV1(2, 8, 8)
	if err != nil {
		t.Fatal(err)
	}
	for index := uint32(1); index <= 8; index++ {
		slot := schedulerSlotForTestV1(t, index, uint64(index), ActorLifecycleReadyV1, 0)
		if err := queue.AttachPreboundTicketV1(slot); err != nil {
			t.Fatal(err)
		}
		if _, err := queue.PublishV1(
			slot,
			uint64(index),
			SchedulerQueueExternalWakeV1,
			0,
		); err != nil {
			t.Fatal(err)
		}
	}
	for index := 0; index < 4; index++ {
		if _, err := queue.ClaimNextV1(1); err != nil {
			t.Fatal(err)
		}
	}
	if err := queue.ValidateV1(); err != nil {
		t.Fatal(err)
	}
}

func TestQueueNonExecutableV1(t *testing.T) {
	contract := readSchedulerQueueContractForTestV1(t)
	if !contract.NonExecutable || contract.PromotionEligible ||
		len(contract.ForbiddenCapabilities) != 6 {
		t.Fatalf("non-executable contract = %#v", contract)
	}
}

type schedulerQueueContractForTestV1 struct {
	Schema                string   `json:"schema"`
	NonExecutable         bool     `json:"non_executable"`
	PromotionEligible     bool     `json:"promotion_eligible"`
	CellPayload           string   `json:"cell_payload"`
	QueueKinds            []string `json:"queue_kinds"`
	ForbiddenCapabilities []string `json:"forbidden_capabilities"`
	Local                 struct {
		Algorithm string `json:"algorithm"`
		Capacity  uint32 `json:"capacity"`
	} `json:"local"`
	Global struct {
		Algorithm string `json:"algorithm"`
		Capacity  uint32 `json:"capacity"`
	} `json:"global"`
	Fairness struct {
		MaximumConsecutiveGlobal     int    `json:"maximum_consecutive_global"`
		ReadyAgeSaturation           uint32 `json:"ready_age_saturation"`
		ContinuousReadyDispatchBound uint64 `json:"continuous_ready_dispatch_bound"`
	} `json:"fairness"`
}

func readSchedulerQueueContractForTestV1(t *testing.T) schedulerQueueContractForTestV1 {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join(
		"..",
		"..",
		"..",
		"docs",
		"contracts",
		"actors",
		"actor-scheduler-queue.v1.json",
	))
	if err != nil {
		t.Fatal(err)
	}
	var contract schedulerQueueContractForTestV1
	if err := json.Unmarshal(raw, &contract); err != nil {
		t.Fatal(err)
	}
	return contract
}

func mustSchedulerQueueForTestV1(t *testing.T, workers uint32) *SchedulerQueueV1 {
	t.Helper()
	queue, err := NewSchedulerQueueV1(workers)
	if err != nil {
		t.Fatal(err)
	}
	return queue
}

func schedulerSlotForTestV1(
	t *testing.T,
	slotPlusOne uint32,
	actorGeneration uint64,
	state ActorLifecycleStateV1,
	workerID uint32,
) *ActorSlotV1 {
	t.Helper()
	flags := uint16(0)
	if state == ActorLifecycleRunningV1 {
		flags = uint16(workerID << 9)
	}
	word, err := EncodeActorLifecycleWordV1(state, flags, actorGeneration)
	if err != nil {
		t.Fatal(err)
	}
	slot := &ActorSlotV1{
		Generation:  actorGeneration,
		ReadyTicket: runtimeabi.EncodeKernelHandleV1(1, slotPlusOne),
		ActorSlot:   slotPlusOne,
	}
	slot.LifecycleWord.Store(word)
	slot.ReadyQueueKind.Store(uint32(SchedulerQueueNoneV1))
	return slot
}

func setSchedulerCleanupWaitingForTestV1(
	t *testing.T,
	slot *ActorSlotV1,
	activationGeneration uint64,
) {
	t.Helper()
	flags := uint16(actorLifecycleCancelMaskV1 | actorLifecycleTerminalMaskV1)
	word, err := EncodeActorLifecycleWordV1(
		ActorLifecycleWaitingV1,
		flags,
		activationGeneration,
	)
	if err != nil {
		t.Fatal(err)
	}
	slot.LifecycleWord.Store(word)
}

func advanceSchedulerClaimLifecycleForTestV1(
	t *testing.T,
	slot *ActorSlotV1,
	claim SchedulerQueueClaimV1,
) {
	t.Helper()
	state := ActorLifecycleRunningV1
	flags := uint16(1 << 9)
	if claim.Source == SchedulerQueueNonRunningCleanupV1 {
		state = ActorLifecycleCleanupRunningV1
		flags = uint16(
			actorLifecycleCancelMaskV1 |
				actorLifecycleTerminalMaskV1 |
				actorLifecycleCleanupMaskV1 |
				1<<9,
		)
	}
	next, err := EncodeActorLifecycleWordV1(
		state,
		flags,
		claim.PreclaimActivationGeneration+1,
	)
	if err != nil {
		t.Fatal(err)
	}
	if err := slot.CompareAndSwapLifecycleV1(slot.LifecycleWord.Load(), next); err != nil {
		t.Fatal(err)
	}
}
