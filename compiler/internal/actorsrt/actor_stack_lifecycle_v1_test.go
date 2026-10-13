package actorsrt

import (
	"encoding/binary"
	"fmt"
	"math"
	"reflect"
	"testing"
	"unsafe"

	buildactors "tetra_language/compiler/internal/buildruntime/actors"
	"tetra_language/compiler/internal/format/tobj"
	"tetra_language/compiler/internal/ir"
	"tetra_language/compiler/internal/runtimeabi"
)

type schedulerActorFixtureV2 struct {
	owner       *ActorRuntimeOwnerV1
	scheduler   *ActorSchedulerV2
	queue       *SchedulerQueueV1
	workers     []*runtimeabi.WorkerLocalV1
	ordinal     uint32
	generation  uint64
	slot        *ActorSlotV1
	shadowBase  uint64
	publication SchedulerQueuePublicationV1
}

func newSchedulerActorFixtureV2(t *testing.T, workerCount uint32) schedulerActorFixtureV2 {
	t.Helper()
	fixture := newUnpublishedSchedulerActorFixtureV2(t, workerCount)
	publication, err := fixture.scheduler.PublishActorReadyV2(fixture.ordinal, fixture.generation)
	if err != nil {
		t.Fatal(err)
	}
	fixture.publication = publication
	return fixture
}

// newUnpublishedSchedulerActorFixtureV2 admits the Actor stack and leaves its
// activation ticket DORMANT before the INITIAL_READY publication.
func newUnpublishedSchedulerActorFixtureV2(
	t *testing.T, workerCount uint32,
) schedulerActorFixtureV2 {
	t.Helper()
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
			EntryID:   0x1400,
			RowDigest: [32]byte{0x64},
			Kind:      ActorSlotKindActorV1,
			Operation: 1,
		},
	); err != nil {
		t.Fatal(err)
	}
	record, err := owner.RegistryV1().RecordV1(foundation.Ordinal)
	if err != nil {
		t.Fatal(err)
	}
	queue, err := NewSchedulerQueueV1(workerCount)
	if err != nil {
		t.Fatal(err)
	}
	workers := make([]*runtimeabi.WorkerLocalV1, workerCount)
	for index := range workers {
		worker := runtimeabi.NewWorkerLocalV1(uint64(index + 1))
		worker.Self = uint64(uintptr(unsafe.Pointer(worker)))
		worker.SchedulerRSP = 0x0000_6000_0000_0000 + uint64(index)*0x20_000
		worker.ShadowContextPtr = 0x0000_7000_0000_0000 + uint64(index)*64
		worker.ShadowContextGeneration = 1
		workers[index] = worker
	}
	scheduler, err := NewActorSchedulerV2(owner, queue, workers)
	if err != nil {
		t.Fatal(err)
	}
	normalReservationBase := uint64(0x0000_2000_0000_0000) +
		uint64(foundation.Ordinal)*ActorNormalStackReservationBytesV2
	descriptor, err := scheduler.PrepareActorStackV2(ActorStackAdmissionV2{
		Ordinal:               foundation.Ordinal,
		ActorGeneration:       foundation.Generation,
		OwnerWorkerID:         1,
		NormalReservationBase: normalReservationBase,
	})
	if err != nil {
		t.Fatal(err)
	}
	shadowBase := uint64(0x0000_3000_0000_0000) +
		uint64(foundation.Ordinal)*ActorShadowStackExtentBytesV1
	if err := scheduler.CompleteActorStackAdmissionV2(
		descriptor,
		ActorShadowMapResultV2{
			DescriptorGeneration: descriptor.DescriptorGeneration,
			ShadowBase:           shadowBase,
			ShadowExtent:         ActorShadowStackExtentBytesV1,
			SavedSSP:             shadowBase + ActorShadowStackExtentBytesV1,
			RestoreTokenWord:     shadowBase + ActorShadowStackExtentBytesV1 | 1,
			VMShadowStack:        true,
		},
	); err != nil {
		t.Fatal(err)
	}
	return schedulerActorFixtureV2{
		owner: owner, scheduler: scheduler, queue: queue, workers: workers,
		ordinal: foundation.Ordinal, generation: foundation.Generation,
		slot: &record.Slot, shadowBase: shadowBase,
	}
}

func actorHandoffForTestV2(
	fixture schedulerActorFixtureV2,
	action ActorHandoffActionV2,
	resumeRIP uint64,
) ActorHandoffV2 {
	stackBase := fixture.slot.StackBase
	savedRSP := stackBase + ActorNormalStackBytesV2/2
	savedSSP := fixture.shadowBase + ActorShadowStackExtentBytesV1 - 16
	return ActorHandoffV2{
		Action:           action,
		SavedRSP:         savedRSP,
		SavedSSP:         savedSSP,
		RestoreTokenWord: savedSSP | 1,
		Frame: ActorContextFrameV2{
			R14: 14, R13: 13, R12: 12, RBP: 5, RBX: 3, ResumeRIP: resumeRIP,
		},
	}
}

func TestSchedulerV2UsesSoleKernelActivationTicket(t *testing.T) {
	fixture := newSchedulerActorFixtureV2(t, 1)
	ticket := fixture.owner.tickets[fixture.ordinal]
	state, ticketGeneration, err := fixture.owner.ActivationTicketStateV1(fixture.ordinal)
	if err != nil {
		t.Fatal(err)
	}
	if state != runtimeabi.ActivationTicketPublishedV1 {
		t.Fatalf("Kernel activation ticket state = %d, want PUBLISHED", state)
	}
	if fixture.publication.NonExecutable || fixture.publication.PromotionEligible {
		t.Fatalf("V2 publication promoted non-executable queue output: %#v", fixture.publication)
	}
	descriptor := ticket.Slot.DescriptorStorage
	if binary.LittleEndian.Uint32(descriptor[0:4]) != 1 ||
		binary.LittleEndian.Uint32(descriptor[4:8]) != 64 ||
		binary.LittleEndian.Uint64(descriptor[8:16]) !=
			uint64(uintptr(unsafe.Pointer(fixture.slot))) ||
		binary.LittleEndian.Uint64(descriptor[16:24]) != fixture.generation ||
		binary.LittleEndian.Uint64(descriptor[24:32]) == 0 ||
		binary.LittleEndian.Uint64(descriptor[32:40]) != fixture.slot.ReadyTicket ||
		binary.LittleEndian.Uint64(descriptor[40:48]) != 0 ||
		binary.LittleEndian.Uint32(descriptor[48:52]) != 1 ||
		binary.LittleEndian.Uint32(descriptor[52:56]) != fixture.slot.ProgramEntryID ||
		binary.LittleEndian.Uint64(descriptor[56:64]) != uint64(ticketGeneration) {
		t.Fatalf("Kernel Actor activation descriptor = %#x", descriptor[:64])
	}
	for _, value := range descriptor[64:] {
		if value != 0 {
			t.Fatal("Kernel Actor activation descriptor tail is nonzero")
		}
	}
	if _, err := fixture.queue.ClaimNextV1(1); err == nil {
		t.Fatal("V1-064Q claim API consumed executable V2 publication")
	}

	turn, err := fixture.scheduler.ClaimActorTurnV2(1)
	if err != nil {
		t.Fatal(err)
	}
	if turn.claim.NonExecutable || turn.claim.PromotionEligible {
		t.Fatalf("executable turn promoted a V1-064Q claim: %#v", turn.claim)
	}
	state, nextGeneration, err := fixture.owner.ActivationTicketStateV1(fixture.ordinal)
	if err != nil {
		t.Fatal(err)
	}
	if state != runtimeabi.ActivationTicketDormantV1 || nextGeneration != ticketGeneration+1 ||
		ticket.Slot.DescriptorStorage != ([96]byte{}) {
		t.Fatalf("claimed Kernel ticket did not recycle exactly: %d/%d", state, nextGeneration)
	}

	if err := fixture.scheduler.HandoffActorV2(
		turn,
		actorHandoffForTestV2(fixture, ActorHandoffTerminateV2, 0x4000_0800),
	); err != nil {
		t.Fatal(err)
	}
	cleanup, err := fixture.scheduler.ClaimActorTurnV2(1)
	if err != nil {
		t.Fatal(err)
	}
	unmap, err := fixture.scheduler.BeginActorCleanupV2(cleanup)
	if err != nil {
		t.Fatal(err)
	}
	if err := fixture.scheduler.CompleteActorCleanupV2(
		unmap,
		ActorShadowUnmapResultV2{
			DescriptorGeneration: unmap.DescriptorGeneration,
			ShadowBase:           fixture.shadowBase,
			ShadowExtent:         ActorShadowStackExtentBytesV1,
		},
	); err != nil {
		t.Fatal(err)
	}
	state, _, err = fixture.owner.ActivationTicketStateV1(fixture.ordinal)
	if err != nil {
		t.Fatal(err)
	}
	if state != runtimeabi.ActivationTicketUnboundV1 || fixture.slot.ReadyTicket != 0 {
		t.Fatalf("closed Actor retained its activation ticket: %d/%#x", state, fixture.slot.ReadyTicket)
	}
}

func TestSchedulerV2RejectsKernelDescriptorSubstitutionBeforeClaim(t *testing.T) {
	fixture := newSchedulerActorFixtureV2(t, 1)
	ticket := fixture.owner.tickets[fixture.ordinal]
	beforeLifecycle := fixture.slot.LifecycleWord.Load()
	beforeControl := ticket.Slot.Control.Load()
	beforeQueueKind := fixture.slot.ReadyQueueKind.Load()
	ticket.Slot.DescriptorStorage[52] ^= 0x01
	if _, err := fixture.scheduler.ClaimActorTurnV2(1); err == nil {
		t.Fatal("substituted Kernel Actor descriptor was claimed")
	}
	if fixture.slot.LifecycleWord.Load() != beforeLifecycle ||
		ticket.Slot.Control.Load() != beforeControl ||
		fixture.slot.ReadyQueueKind.Load() != beforeQueueKind {
		t.Fatal("substituted Kernel Actor descriptor mutated lifecycle, ticket, or queue kind")
	}
}

func TestSchedulerV2RejectsNonExecutableQueuePromotion(t *testing.T) {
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
			EntryID: 0x1401, RowDigest: [32]byte{0x65},
			Kind: ActorSlotKindActorV1, Operation: 1,
		},
	); err != nil {
		t.Fatal(err)
	}
	record, err := owner.RegistryV1().RecordV1(foundation.Ordinal)
	if err != nil {
		t.Fatal(err)
	}
	queue, err := NewSchedulerQueueV1(1)
	if err != nil {
		t.Fatal(err)
	}
	if err := queue.AttachPreboundTicketV1(&record.Slot); err != nil {
		t.Fatal(err)
	}
	if _, err := queue.PublishV1(
		&record.Slot,
		foundation.Generation,
		SchedulerQueueInitialReadyV1,
		0,
	); err != nil {
		t.Fatal(err)
	}
	worker := runtimeabi.NewWorkerLocalV1(1)
	worker.Self = uint64(uintptr(unsafe.Pointer(worker)))
	worker.SchedulerRSP = 0x6000_0000_0000
	worker.ShadowContextPtr = 0x7000_0000_0000
	worker.ShadowContextGeneration = 1
	if _, err := NewActorSchedulerV2(
		owner,
		queue,
		[]*runtimeabi.WorkerLocalV1{worker},
	); err == nil {
		t.Fatal("executable scheduler promoted pre-existing V1-064Q state")
	}
}

func TestSchedulerV2FreshRescheduleMigrationAndCleanup(t *testing.T) {
	fixture := newSchedulerActorFixtureV2(t, 2)
	first, err := fixture.scheduler.ClaimActorTurnV2(1)
	if err != nil {
		t.Fatal(err)
	}
	if first.Kind != ActorTurnNormalV2 || !first.Fresh || first.WorkerID != 1 ||
		fixture.workers[0].CurrentActor == 0 {
		t.Fatalf("fresh turn = %#v, worker = %#v", first, fixture.workers[0])
	}
	if _, err := fixture.scheduler.ClaimActorTurnV2(2); err == nil {
		t.Fatal("one Actor was claimed by two workers")
	}
	if err := fixture.scheduler.HandoffActorV2(
		first,
		actorHandoffForTestV2(fixture, ActorHandoffRescheduleV2, 0x4000_1000),
	); err != nil {
		t.Fatal(err)
	}
	second, err := fixture.scheduler.ClaimActorTurnV2(2)
	if err != nil {
		t.Fatal(err)
	}
	if second.Kind != ActorTurnNormalV2 || second.Fresh || second.WorkerID != 2 ||
		second.ContextGeneration != 1 || fixture.workers[0].CurrentActor != 0 ||
		fixture.workers[1].CurrentActor == 0 {
		t.Fatalf("migrated turn = %#v", second)
	}
	if err := fixture.scheduler.RequestActorTerminationV2(
		fixture.ordinal,
		fixture.generation,
		ActorTerminalCanceledV2,
	); err != nil {
		t.Fatal(err)
	}
	if err := fixture.scheduler.HandoffActorV2(
		second,
		actorHandoffForTestV2(fixture, ActorHandoffTerminateV2, 0x4000_2000),
	); err != nil {
		t.Fatal(err)
	}
	cleanup, err := fixture.scheduler.ClaimActorTurnV2(1)
	if err != nil {
		t.Fatal(err)
	}
	if cleanup.Kind != ActorTurnCleanupV2 || fixture.workers[0].CurrentActor != 0 {
		t.Fatalf("cleanup turn resumed an Actor frame: %#v", cleanup)
	}
	unmap, err := fixture.scheduler.BeginActorCleanupV2(cleanup)
	if err != nil {
		t.Fatal(err)
	}
	if err := fixture.scheduler.CompleteActorCleanupV2(
		unmap,
		ActorShadowUnmapResultV2{
			DescriptorGeneration: unmap.DescriptorGeneration,
			ShadowBase:           fixture.shadowBase,
			ShadowExtent:         ActorShadowStackExtentBytesV1,
		},
	); err != nil {
		t.Fatal(err)
	}
	state, _, _, ok := DecodeActorLifecycleWordV1(fixture.slot.LifecycleWord.Load())
	if !ok || state != ActorLifecycleClosedV1 || fixture.slot.StackBase != 0 ||
		fixture.slot.ContextRSP != 0 || fixture.slot.ContextGeneration != 0 {
		t.Fatalf("terminal slot = state %d, slot %#v", state, fixture.slot)
	}
	if err := fixture.scheduler.ValidateV2(); err != nil {
		t.Fatal(err)
	}
}

func TestSchedulerV2WaitRecheckPreventsLostWake(t *testing.T) {
	fixture := newSchedulerActorFixtureV2(t, 2)
	turn, err := fixture.scheduler.ClaimActorTurnV2(1)
	if err != nil {
		t.Fatal(err)
	}
	arming, err := fixture.slot.ArmActorWaitV1(ActorWaitMailboxV1, ActorWaitTargetV1{})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := fixture.scheduler.PublishActorWakeV2(
		fixture.ordinal,
		fixture.generation,
		SchedulerQueueExternalWakeV1,
	); err != nil {
		t.Fatal(err)
	}
	handoff := actorHandoffForTestV2(fixture, ActorHandoffWaitV2, 0x4000_3000)
	handoff.WaiterWord = arming
	if err := fixture.scheduler.HandoffActorV2(turn, handoff); err != nil {
		t.Fatal(err)
	}
	state, _, _, ok := DecodeActorLifecycleWordV1(fixture.slot.LifecycleWord.Load())
	if !ok || state != ActorLifecycleScheduledV1 {
		t.Fatalf("lost-wake handoff parked: state %d", state)
	}
	waitState, waitKind, waitGeneration, ok := DecodeActorWaiterWordV1(
		fixture.slot.WaiterWord.Load(),
	)
	if !ok || waitState != ActorWaitNotifiedV1 || waitKind != ActorWaitMailboxV1 {
		t.Fatalf("lost-wake waiter = %d/%d/%d/%v", waitState, waitKind, waitGeneration, ok)
	}
	notified := fixture.slot.WaiterWord.Load()
	if err := fixture.slot.ClearActorWaitV1(notified, ActorWaitTargetV1{}); err != nil {
		t.Fatal(err)
	}
	turn, err = fixture.scheduler.ClaimActorTurnV2(2)
	if err != nil {
		t.Fatal(err)
	}
	arming, err = fixture.slot.ArmActorWaitV1(ActorWaitMailboxV1, ActorWaitTargetV1{})
	if err != nil {
		t.Fatal(err)
	}
	handoff = actorHandoffForTestV2(fixture, ActorHandoffWaitV2, 0x4000_4000)
	handoff.WaiterWord = arming
	if err := fixture.scheduler.HandoffActorV2(turn, handoff); err != nil {
		t.Fatal(err)
	}
	parked, _ := EncodeActorWaiterWordV1(ActorWaitParkedV1, ActorWaitMailboxV1, waitGeneration+1)
	if fixture.slot.WaiterWord.Load() != parked {
		t.Fatalf("parked waiter = %#x, want %#x", fixture.slot.WaiterWord.Load(), parked)
	}
	if err := fixture.slot.NotifyActorWaitV1(parked, ActorWaitTargetV1{}); err != nil {
		t.Fatal(err)
	}
	if _, err := fixture.scheduler.PublishActorWakeV2(
		fixture.ordinal,
		fixture.generation,
		SchedulerQueueExternalWakeV1,
	); err != nil {
		t.Fatal(err)
	}
	if _, err := fixture.scheduler.ClaimActorTurnV2(1); err != nil {
		t.Fatal(err)
	}
}

func TestSchedulerV2WaitingTerminationRequiresCurrentWaiter(t *testing.T) {
	fixture := newSchedulerActorFixtureV2(t, 1)
	turn, err := fixture.scheduler.ClaimActorTurnV2(1)
	if err != nil {
		t.Fatal(err)
	}
	arming, err := fixture.slot.ArmActorWaitV1(ActorWaitMailboxV1, ActorWaitTargetV1{})
	if err != nil {
		t.Fatal(err)
	}
	handoff := actorHandoffForTestV2(fixture, ActorHandoffWaitV2, 0x4000_4200)
	handoff.WaiterWord = arming
	if err := fixture.scheduler.HandoffActorV2(turn, handoff); err != nil {
		t.Fatal(err)
	}
	state, flags, generation, ok := DecodeActorLifecycleWordV1(
		fixture.slot.LifecycleWord.Load(),
	)
	if !ok || state != ActorLifecycleWaitingV1 || flags != 0 {
		t.Fatalf("parked lifecycle = %d/%#x/%d/%v", state, flags, generation, ok)
	}

	_, _, waiterGeneration, ok := DecodeActorWaiterWordV1(fixture.slot.WaiterWord.Load())
	if !ok {
		t.Fatal("parked waiter is invalid")
	}
	idle, err := EncodeActorWaiterWordV1(
		ActorWaitIdleV1,
		ActorWaitNoneV1,
		waiterGeneration,
	)
	if err != nil {
		t.Fatal(err)
	}
	fixture.slot.WaiterWord.Store(idle)
	beforeLifecycle := fixture.slot.LifecycleWord.Load()
	beforeQueue := fixture.scheduler.SnapshotV2().Queue
	if err := fixture.scheduler.RequestActorTerminationV2(
		fixture.ordinal,
		fixture.generation,
		ActorTerminalCanceledV2,
	); err == nil {
		t.Fatal("WAITING Actor with an IDLE waiter accepted terminal publication")
	}
	if fixture.slot.LifecycleWord.Load() != beforeLifecycle ||
		fixture.slot.TerminalReason != 0 || fixture.slot.CleanupPending.Load() != 0 ||
		!reflect.DeepEqual(fixture.scheduler.SnapshotV2().Queue, beforeQueue) {
		t.Fatal("invalid WAITING waiter mutated lifecycle, reason, cleanup, or queue state")
	}
}

func TestSchedulerV2WaitingTerminationHonorsTerminalActivationBound(t *testing.T) {
	fixture := newSchedulerActorFixtureV2(t, 1)
	turn, err := fixture.scheduler.ClaimActorTurnV2(1)
	if err != nil {
		t.Fatal(err)
	}
	arming, err := fixture.slot.ArmActorWaitV1(ActorWaitMailboxV1, ActorWaitTargetV1{})
	if err != nil {
		t.Fatal(err)
	}
	handoff := actorHandoffForTestV2(fixture, ActorHandoffWaitV2, 0x4000_4300)
	handoff.WaiterWord = arming
	if err := fixture.scheduler.HandoffActorV2(turn, handoff); err != nil {
		t.Fatal(err)
	}
	fixture.scheduler.stacks[fixture.ordinal].terminalActivations =
		ActorMaximumTerminalActivationsV2
	beforeLifecycle := fixture.slot.LifecycleWord.Load()
	beforeWaiter := fixture.slot.WaiterWord.Load()
	beforeTicket := fixture.owner.tickets[fixture.ordinal].Slot.Control.Load()
	if err := fixture.scheduler.RequestActorTerminationV2(
		fixture.ordinal,
		fixture.generation,
		ActorTerminalResourceLimitV2,
	); err == nil {
		t.Fatal("WAITING terminal publication exceeded the activation proof bound")
	}
	if fixture.slot.LifecycleWord.Load() != beforeLifecycle ||
		fixture.slot.WaiterWord.Load() != beforeWaiter ||
		fixture.owner.tickets[fixture.ordinal].Slot.Control.Load() != beforeTicket ||
		fixture.slot.TerminalReason != 0 || fixture.slot.CleanupPending.Load() != 0 {
		t.Fatal("terminal-bound rejection mutated Actor or Kernel ticket state")
	}
}

func TestSchedulerV2ScheduledTerminalRedirectNeverReadsFrame(t *testing.T) {
	fixture := newSchedulerActorFixtureV2(t, 2)
	if err := fixture.scheduler.RequestActorTerminationV2(
		fixture.ordinal,
		fixture.generation,
		ActorTerminalShutdownV2,
	); err != nil {
		t.Fatal(err)
	}
	state, flags, _, ok := DecodeActorLifecycleWordV1(fixture.slot.LifecycleWord.Load())
	wantFlags := uint16(actorLifecycleQueuedMaskV1 | actorLifecycleCancelMaskV1 |
		actorLifecycleTerminalMaskV1)
	if !ok || state != ActorLifecycleScheduledV1 || flags != wantFlags {
		t.Fatalf("terminal queued lifecycle = %d/%#x/%v", state, flags, ok)
	}
	if err := fixture.scheduler.ValidateV2(); err != nil {
		t.Fatalf("V2 queue conservation rejected terminal intent: %v", err)
	}
	if err := fixture.queue.ValidateV1(); err == nil {
		t.Fatal("legacy queue validator accepted V2 terminal intent")
	}
	turn, err := fixture.scheduler.ClaimActorTurnV2(2)
	if err != nil {
		t.Fatal(err)
	}
	if turn.Kind != ActorTurnCleanupV2 || turn.Fresh || turn.Frame != (ActorContextFrameV2{}) ||
		fixture.slot.DispatchCount != 0 || fixture.workers[1].CurrentActor != 0 {
		t.Fatalf("terminal redirect resumed an Actor frame: %#v", turn)
	}
	if err := fixture.scheduler.ValidateV2(); err != nil {
		t.Fatalf("terminal redirect broke queue conservation: %v", err)
	}
}

func TestSchedulerV2NaturalTerminationAndClosedReasonEnum(t *testing.T) {
	fixture := newSchedulerActorFixtureV2(t, 1)
	turn, err := fixture.scheduler.ClaimActorTurnV2(1)
	if err != nil {
		t.Fatal(err)
	}
	if err := fixture.scheduler.HandoffActorV2(
		turn,
		actorHandoffForTestV2(fixture, ActorHandoffTerminateV2, 0x4000_4400),
	); err != nil {
		t.Fatal(err)
	}
	if fixture.slot.TerminalReason != ActorTerminalNormalV2 {
		t.Fatalf("natural terminal reason = %d", fixture.slot.TerminalReason)
	}

	invalid := newSchedulerActorFixtureV2(t, 1)
	before := invalid.slot.LifecycleWord.Load()
	if err := invalid.scheduler.RequestActorTerminationV2(
		invalid.ordinal,
		invalid.generation,
		ActorTerminalResourceLimitV2+1,
	); err == nil {
		t.Fatal("terminal reason outside the closed enum was accepted")
	}
	if invalid.slot.TerminalReason != 0 || invalid.slot.CleanupPending.Load() != 0 ||
		invalid.slot.LifecycleWord.Load() != before {
		t.Fatal("invalid terminal reason mutated Actor state")
	}
}

func TestSchedulerV2PostCommitPublicationFailureIsNotRecoverable(t *testing.T) {
	fixture := newSchedulerActorFixtureV2(t, 1)
	turn, err := fixture.scheduler.ClaimActorTurnV2(1)
	if err != nil {
		t.Fatal(err)
	}
	fixture.queue.mu.Lock()
	localLimit := fixture.queue.localLimit
	globalLimit := fixture.queue.globalLimit
	fixture.queue.localLimit = 0
	fixture.queue.globalLimit = 0
	fixture.queue.mu.Unlock()
	if err := fixture.scheduler.HandoffActorV2(
		turn,
		actorHandoffForTestV2(fixture, ActorHandoffRescheduleV2, 0x4000_4600),
	); err == nil {
		t.Fatal("post-commit publication fault did not fail-stop the handoff")
	}
	fixture.queue.mu.Lock()
	fixture.queue.localLimit = localLimit
	fixture.queue.globalLimit = globalLimit
	fixture.queue.mu.Unlock()
	beforeLifecycle := fixture.slot.LifecycleWord.Load()
	beforeTicket := fixture.owner.tickets[fixture.ordinal].Slot.Control.Load()
	if err := fixture.scheduler.RetryActorHandoffV2(turn); err == nil {
		t.Fatal("post-commit scheduler handoff was recoverable")
	}
	if fixture.slot.LifecycleWord.Load() != beforeLifecycle ||
		fixture.owner.tickets[fixture.ordinal].Slot.Control.Load() != beforeTicket {
		t.Fatal("rejected post-commit retry mutated lifecycle or Kernel ticket")
	}
}

func TestSchedulerV2SafePointTurnBoundAndTerminalReserve(t *testing.T) {
	fixture := newSchedulerActorFixtureV2(t, 1)
	turn, err := fixture.scheduler.ClaimActorTurnV2(1)
	if err != nil {
		t.Fatal(err)
	}
	for count := 1; count < ActorTurnSafePointLimitV2; count++ {
		yield, err := fixture.scheduler.PollActorSafePointV2(turn)
		if err != nil {
			t.Fatal(err)
		}
		if yield {
			t.Fatalf("safe point %d yielded before the frozen turn bound", count)
		}
	}
	yield, err := fixture.scheduler.PollActorSafePointV2(turn)
	if err != nil || !yield {
		t.Fatalf("safe point turn bound = %v/%v", yield, err)
	}

	fixture.queue.mu.Lock()
	ticket := &fixture.queue.tickets[fixture.slot.ActorSlot-1]
	ticket.handle = runtimeabi.EncodeKernelHandleV1(
		runtimeabi.ActivationTerminalFirstV1,
		fixture.slot.ActorSlot,
	)
	ticket.kernelTicket.Slot.Control.Store(schedulerTicketControlWordV1(
		SchedulerTicketDormantV1,
		runtimeabi.ActivationTerminalFirstV1,
	))
	ticket.kernelTicket.Slot.CancelWord.Store(
		uint64(runtimeabi.ActivationTerminalFirstV1) << 32,
	)
	fixture.slot.ReadyTicket = ticket.handle
	fixture.queue.mu.Unlock()

	if err := fixture.scheduler.HandoffActorV2(
		turn,
		actorHandoffForTestV2(fixture, ActorHandoffRescheduleV2, 0x4000_4800),
	); err != nil {
		t.Fatal(err)
	}
	state, _, _, ok := DecodeActorLifecycleWordV1(fixture.slot.LifecycleWord.Load())
	if !ok || state != ActorLifecycleCleanupScheduledV1 ||
		fixture.slot.TerminalReason != ActorTerminalResourceLimitV2 {
		t.Fatalf("terminal-reserve redirect = %d/%d/%v", state, fixture.slot.TerminalReason, ok)
	}
	cleanup, err := fixture.scheduler.ClaimActorTurnV2(1)
	if err != nil || cleanup.Kind != ActorTurnCleanupV2 {
		t.Fatalf("terminal-reserve cleanup = %#v/%v", cleanup, err)
	}
}

func TestSchedulerV2AdmissionRollbackAndGenerationClosure(t *testing.T) {
	owner := openActorRuntimeOwnerForTestV1(t)
	queue, err := NewSchedulerQueueV1(1)
	if err != nil {
		t.Fatal(err)
	}
	worker := runtimeabi.NewWorkerLocalV1(1)
	worker.Self = uint64(uintptr(unsafe.Pointer(worker)))
	worker.SchedulerRSP = 0x6000_0000_0000
	worker.ShadowContextPtr = 0x7000_0000_0000
	worker.ShadowContextGeneration = 1
	scheduler, err := NewActorSchedulerV2(owner, queue, []*runtimeabi.WorkerLocalV1{worker})
	if err != nil {
		t.Fatal(err)
	}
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
		ActorProgramBindingV1{EntryID: 0x1007, RowDigest: [32]byte{7}, Kind: ActorSlotKindActorV1, Operation: 1},
	); err != nil {
		t.Fatal(err)
	}
	descriptor, err := scheduler.PrepareActorStackV2(ActorStackAdmissionV2{
		Ordinal: foundation.Ordinal, ActorGeneration: foundation.Generation,
		OwnerWorkerID: 1, NormalReservationBase: 0x2000_0000_0000,
	})
	if err != nil {
		t.Fatal(err)
	}
	bad := ActorShadowMapResultV2{
		DescriptorGeneration: descriptor.DescriptorGeneration,
		ShadowBase:           0x3000_0000_0000,
		ShadowExtent:         ActorShadowStackExtentBytesV1,
		SavedSSP:             0x3000_0000_0000 + ActorShadowStackExtentBytesV1,
		RestoreTokenWord:     3,
		VMShadowStack:        true,
	}
	if err := scheduler.CompleteActorStackAdmissionV2(descriptor, bad); err == nil {
		t.Fatal("split shadow token was accepted")
	}
	if err := scheduler.AbortActorStackAdmissionV2(descriptor); err != nil {
		t.Fatal(err)
	}
	if err := scheduler.BeginShutdownV2(); err != nil {
		t.Fatal(err)
	}
	if err := scheduler.ValidateShutdownV2(); err != nil {
		t.Fatal(err)
	}

	fixture := newSchedulerActorFixtureV2(t, 1)
	turn, err := fixture.scheduler.ClaimActorTurnV2(1)
	if err != nil {
		t.Fatal(err)
	}
	fixture.slot.ContextGeneration = math.MaxUint64
	shadow, err := fixture.owner.shadow.LookupV1(
		fixture.ordinal,
		fixture.generation,
		fixture.owner.mappingGeneration,
		0,
	)
	if err != nil {
		t.Fatal(err)
	}
	shadow.ContextGeneration = math.MaxUint64
	if err := fixture.scheduler.HandoffActorV2(
		turn,
		actorHandoffForTestV2(fixture, ActorHandoffRescheduleV2, 0x4000_5000),
	); err == nil {
		t.Fatal("context generation wrap was accepted")
	}
}

func TestSchedulerV2ShutdownWorkerBounds(t *testing.T) {
	for _, workerCount := range []uint32{1, 2, 64} {
		t.Run(string(rune(workerCount)), func(t *testing.T) {
			owner := openActorRuntimeOwnerForTestV1(t)
			queue, err := NewSchedulerQueueV1(workerCount)
			if err != nil {
				t.Fatal(err)
			}
			workers := make([]*runtimeabi.WorkerLocalV1, workerCount)
			for index := range workers {
				worker := runtimeabi.NewWorkerLocalV1(uint64(index + 1))
				worker.Self = uint64(uintptr(unsafe.Pointer(worker)))
				worker.SchedulerRSP = 0x6000_0000_0000 + uint64(index)*0x20_000
				worker.ShadowContextPtr = 0x7000_0000_0000 + uint64(index)*64
				worker.ShadowContextGeneration = 1
				workers[index] = worker
			}
			scheduler, err := NewActorSchedulerV2(owner, queue, workers)
			if err != nil {
				t.Fatal(err)
			}
			if err := scheduler.BeginShutdownV2(); err != nil {
				t.Fatal(err)
			}
			if err := scheduler.ValidateShutdownV2(); err != nil {
				t.Fatal(err)
			}
		})
	}
}

func TestSchedulerStressV2MigrationTicketConservation(t *testing.T) {
	const turns = 24_576
	for _, workerCount := range []uint32{1, 2, 64} {
		t.Run(fmt.Sprintf("P%d", workerCount), func(t *testing.T) {
			fixture := newSchedulerActorFixtureV2(t, workerCount)
			visited := make([]uint32, workerCount)
			for index := 0; index < turns; index++ {
				workerID := uint32(index%int(workerCount)) + 1
				turn, err := fixture.scheduler.ClaimActorTurnV2(workerID)
				if err != nil {
					t.Fatalf("turn %d claim on worker %d: %v", index, workerID, err)
				}
				if turn.Kind != ActorTurnNormalV2 || turn.WorkerID != workerID {
					t.Fatalf("turn %d identity = %#v", index, turn)
				}
				visited[workerID-1]++
				yield, err := fixture.scheduler.PollActorSafePointV2(turn)
				if err != nil || yield {
					t.Fatalf("turn %d first safe point = %t/%v", index, yield, err)
				}
				if err := fixture.scheduler.HandoffActorV2(
					turn,
					actorHandoffForTestV2(
						fixture,
						ActorHandoffRescheduleV2,
						0x4001_0000+uint64(index+1)*16,
					),
				); err != nil {
					t.Fatalf("turn %d handoff: %v", index, err)
				}
				if (index+1)%1_024 == 0 {
					if err := fixture.scheduler.ValidateV2(); err != nil {
						t.Fatalf("turn %d conservation: %v", index, err)
					}
				}
			}
			for workerIndex, count := range visited {
				if count != turns/workerCount {
					t.Fatalf("worker %d turns = %d, want %d", workerIndex+1, count, turns/workerCount)
				}
			}
			if err := fixture.scheduler.RequestActorTerminationV2(
				fixture.ordinal,
				fixture.generation,
				ActorTerminalShutdownV2,
			); err != nil {
				t.Fatal(err)
			}
			cleanup, err := fixture.scheduler.ClaimActorTurnV2(1)
			if err != nil || cleanup.Kind != ActorTurnCleanupV2 {
				t.Fatalf("stress cleanup claim = %#v/%v", cleanup, err)
			}
			unmap, err := fixture.scheduler.BeginActorCleanupV2(cleanup)
			if err != nil {
				t.Fatal(err)
			}
			if err := fixture.scheduler.CompleteActorCleanupV2(
				unmap,
				ActorShadowUnmapResultV2{
					DescriptorGeneration: unmap.DescriptorGeneration,
					ShadowBase:           fixture.shadowBase,
					ShadowExtent:         ActorShadowStackExtentBytesV1,
				},
			); err != nil {
				t.Fatal(err)
			}
			if err := fixture.scheduler.BeginShutdownV2(); err != nil {
				t.Fatal(err)
			}
			if err := fixture.scheduler.ValidateShutdownV2(); err != nil {
				t.Fatal(err)
			}
			state, generation, err := fixture.owner.ActivationTicketStateV1(fixture.ordinal)
			if err != nil || state != runtimeabi.ActivationTicketUnboundV1 ||
				generation != turns+3 {
				t.Fatalf("stress terminal ticket = %d/%d/%v", state, generation, err)
			}
		})
	}
}

func TestActorContextV2ExactNativeFrame(t *testing.T) {
	if unsafe.Sizeof(ActorContextFrameV2{}) != ActorContextFrameBytesV2 ||
		unsafe.Offsetof(ActorContextFrameV2{}.R14) != 0 ||
		unsafe.Offsetof(ActorContextFrameV2{}.R13) != 8 ||
		unsafe.Offsetof(ActorContextFrameV2{}.R12) != 16 ||
		unsafe.Offsetof(ActorContextFrameV2{}.RBP) != 24 ||
		unsafe.Offsetof(ActorContextFrameV2{}.RBX) != 32 ||
		unsafe.Offsetof(ActorContextFrameV2{}.ResumeRIP) != 40 {
		t.Fatalf("Actor context frame layout changed: %#v", ActorContextFrameV2{})
	}
	object, err := buildactors.BuildActorSwitchV2LinuxX64()
	if err != nil {
		t.Fatal(err)
	}
	profile, err := buildactors.ValidateActorSwitchV2LinuxX64(object)
	if err != nil {
		t.Fatal(err)
	}
	if profile.ContextFrameBytes != ActorContextFrameBytesV2 || profile.SavesR15 ||
		profile.RSTORSSPSAVEPREVSSPPairs != 1 || !profile.TLSR15Authenticated {
		t.Fatalf("native context profile = %#v", profile)
	}
	tampered := *object
	tampered.Code = append([]byte(nil), object.Code...)
	for index := range tampered.Code {
		if tampered.Code[index] == 0xf3 {
			tampered.Code[index] = 0x90
			break
		}
	}
	if _, err := buildactors.ValidateActorSwitchV2LinuxX64(&tampered); err == nil {
		t.Fatal("native context validator accepted a broken shadow-stack pivot")
	}
	tampered = *object
	tampered.Symbols = append([]tobj.Symbol(nil), object.Symbols...)
	tampered.Symbols[0].ParamSlots++
	if _, err := buildactors.ValidateActorSwitchV2LinuxX64(&tampered); err == nil {
		t.Fatal("native context validator accepted a substituted switch signature")
	}
	runtimeObject := &tobj.Object{Target: "linux-x64", Code: []byte{0xc3}}
	if err := buildactors.AppendActorSwitchV2LinuxX64(runtimeObject); err != nil {
		t.Fatal(err)
	}
	if runtimeObject.RequirementProfile == nil ||
		!runtimeObject.RequirementProfile.HasRequirement(
			tobj.ObjectRequirementActorRuntimeIntegratedV1,
		) {
		t.Fatal("appended context switch lost its typed runtime requirement")
	}
}

func TestActorCompilerSafepointPlanV2(t *testing.T) {
	fn := ir.IRFunc{
		Name: "actor_loop",
		Instrs: []ir.IRInstr{
			{Kind: ir.IRLabel, Label: 1},
			{Kind: ir.IRConstI32, Imm: 1},
			{Kind: ir.IRCall, Name: "worker", ArgSlots: 0, RetSlots: 1},
			{Kind: ir.IRJmp, Label: 1},
		},
	}
	sites, err := buildactors.PlanActorSafepointsV2(fn)
	if err != nil {
		t.Fatal(err)
	}
	if len(sites) != 2 || sites[0].InstructionIndex != 2 ||
		sites[0].Reason != buildactors.ActorSafepointCallV2 ||
		sites[1].InstructionIndex != 3 ||
		sites[1].Reason != buildactors.ActorSafepointBackedgeV2 {
		t.Fatalf("safe-point sites = %#v", sites)
	}
	instrumented, err := buildactors.InstrumentActorSafepointsV2(fn)
	if err != nil {
		t.Fatal(err)
	}
	count := 0
	for _, instruction := range instrumented.Instrs {
		if instruction.Kind == ir.IRCall &&
			instruction.Name == buildactors.ActorSafepointSymbolV2 {
			if instruction.RequirementUses&
				ir.IRRequirementUseV1(tobj.ObjectRequirementActorRuntimeIntegratedV1) == 0 {
				t.Fatal("safe point lacks its typed Actor runtime requirement")
			}
			count++
		}
	}
	if count != len(sites) {
		t.Fatalf("instrumented safe-point count = %d, want %d", count, len(sites))
	}
	long := ir.IRFunc{Name: "actor_long", Instrs: make([]ir.IRInstr, 4_097)}
	for index := range long.Instrs {
		long.Instrs[index] = ir.IRInstr{Kind: ir.IRConstI32, Imm: int32(index)}
	}
	sites, err = buildactors.PlanActorSafepointsV2(long)
	if err != nil {
		t.Fatal(err)
	}
	if len(sites) != 1 || sites[0].InstructionIndex != 4_096 ||
		sites[0].Reason != buildactors.ActorSafepointIntervalV2 {
		t.Fatalf("bounded safe-point sites = %#v", sites)
	}
	long.Instrs = append(long.Instrs, make([]ir.IRInstr, 4_097)...)
	for index := 4_097; index < len(long.Instrs); index++ {
		long.Instrs[index] = ir.IRInstr{Kind: ir.IRConstI32, Imm: int32(index)}
	}
	sites, err = buildactors.PlanActorSafepointsV2(long)
	if err != nil {
		t.Fatal(err)
	}
	if len(sites) != 2 || sites[0].InstructionIndex != 4_096 ||
		sites[1].InstructionIndex != 8_192 {
		t.Fatalf("repeated bounded safe-point sites = %#v", sites)
	}
	dispatch, err := buildactors.BuildActorDispatchFuncV2([]string{"main"}, nil)
	if err != nil {
		t.Fatal(err)
	}
	dispatchSafePoints := 0
	for _, instruction := range dispatch.Instrs {
		if instruction.Kind == ir.IRCall &&
			instruction.Name == buildactors.ActorSafepointSymbolV2 {
			dispatchSafePoints++
		}
	}
	if dispatchSafePoints == 0 {
		t.Fatal("V2 Actor dispatch contains no migration safe point")
	}
}
