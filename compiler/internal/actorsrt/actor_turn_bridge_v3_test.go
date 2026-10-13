package actorsrt

import (
	"sync/atomic"
	"testing"

	"tetra_language/compiler/internal/runtimeabi"
)

func TestP68SchedulerBridgeFreshZeroNativePublicationAndSavedResumeV3(t *testing.T) {
	fixture := newSchedulerActorFixtureV2(t, 2)
	// This is a new slot and Memory owner. RestartCount is diagnostic only.
	fixture.slot.RestartCount = 7
	slotGeneration := fixture.slot.Generation
	domain := fixture.slot.MemoryDomainHandle
	authority := fixture.slot.AllocatorAuthority
	first, err := fixture.scheduler.claimActorTurnP68V3(1)
	if err != nil {
		t.Fatal(err)
	}
	if first.route != p68TurnFreshEntryV3 || !first.turn.Fresh ||
		first.resumeRIP != 0 || fixture.slot.DispatchCount != 0 ||
		fixture.slot.RestartCount != 7 || first.turn.ActorGeneration != slotGeneration ||
		first.turn.claim.ActorGeneration != slotGeneration ||
		first.turn.claim.PreclaimActivationGeneration+1 != first.turn.ActivationGeneration ||
		first.turn.claim.TicketHandle != fixture.publication.TicketHandle ||
		fixture.slot.MemoryDomainHandle != domain ||
		fixture.slot.AllocatorAuthority != authority {
		t.Fatalf("fresh P68 route changed independent slot/ticket/Memory identity: %#v", first)
	}
	state, ticketGeneration, err := fixture.owner.ActivationTicketStateV1(fixture.ordinal)
	if err != nil {
		t.Fatal(err)
	}
	if state != runtimeabi.ActivationTicketClaimedV1 ||
		fixture.owner.tickets[fixture.ordinal].Slot.DescriptorStorage == ([96]byte{}) {
		t.Fatal("fresh P68 claim recycled the ticket before native validator entry")
	}
	if _, err := fixture.scheduler.PollActorSafePointV2(first.turn); err == nil {
		t.Fatal("P68 fresh turn reached a safe point before native publication")
	}
	handoff := actorHandoffForTestV2(fixture, ActorHandoffRescheduleV2, 0x4000_1000)
	if err := fixture.scheduler.HandoffActorV2(first.turn, handoff); err == nil {
		t.Fatal("P68 fresh turn handed off before native publication")
	}
	if fixture.slot.DispatchCount != 0 || fixture.slot.ContextGeneration != 0 {
		t.Fatal("failed prepublication operation changed P68 dispatch or context")
	}
	// The actual native validator executes and owns this CAS. This fixture
	// models its single externally visible publication; it does not prove the
	// validator Code, Memory query, or startup authority.
	if !atomic.CompareAndSwapUint64(&fixture.slot.DispatchCount, 0, 1) {
		t.Fatal("native validator publication fixture did not start at zero")
	}
	state, sameTicketGeneration, err := fixture.owner.ActivationTicketStateV1(fixture.ordinal)
	if err != nil || state != runtimeabi.ActivationTicketClaimedV1 ||
		sameTicketGeneration != ticketGeneration ||
		fixture.owner.tickets[fixture.ordinal].Slot.DescriptorStorage == ([96]byte{}) {
		t.Fatal("P68 ticket did not remain CLAIMED through native validator publication")
	}
	if err := fixture.scheduler.HandoffActorV2(first.turn, handoff); err != nil {
		t.Fatal(err)
	}
	state, nextTicketGeneration, err := fixture.owner.ActivationTicketStateV1(fixture.ordinal)
	// Handoff recycles the held generation, then immediately publishes the
	// next activation. The new descriptor belongs to that later generation.
	if err != nil || state != runtimeabi.ActivationTicketPublishedV1 ||
		nextTicketGeneration != ticketGeneration+1 ||
		fixture.owner.tickets[fixture.ordinal].Slot.DescriptorStorage == ([96]byte{}) {
		t.Fatal("first P68 handoff did not complete the held ticket exactly once")
	}
	if fixture.slot.ContextGeneration != first.turn.ActivationGeneration ||
		fixture.slot.ContextRSP != handoff.SavedRSP {
		t.Fatal("P68 handoff did not publish the RUNNING generation and saved RSP")
	}
	second, err := fixture.scheduler.claimActorTurnP68V3(2)
	if err != nil {
		t.Fatal(err)
	}
	if second.route != p68TurnSavedResumeV3 || second.turn.Fresh ||
		second.resumeRIP != handoff.Frame.ResumeRIP ||
		second.turn.Frame != handoff.Frame ||
		second.turn.ActivationGeneration != first.turn.ActivationGeneration+1 ||
		second.turn.ContextGeneration != first.turn.ActivationGeneration ||
		fixture.slot.DispatchCount != 1 || fixture.slot.RestartCount != 7 ||
		second.turn.ActorGeneration != slotGeneration ||
		fixture.slot.MemoryDomainHandle != domain ||
		fixture.slot.AllocatorAuthority != authority {
		t.Fatalf("P68 resume entered a new validator or changed identity: %#v", second)
	}
	secondHandoff := actorHandoffForTestV2(fixture, ActorHandoffRescheduleV2, 0x4000_2000)
	if err := fixture.scheduler.HandoffActorV2(second.turn, secondHandoff); err != nil {
		t.Fatal(err)
	}
	if fixture.slot.ContextGeneration != second.turn.ActivationGeneration {
		t.Fatal("second real RUNNING generation was not saved")
	}
	third, err := fixture.scheduler.claimActorTurnP68V3(1)
	if err != nil {
		t.Fatal(err)
	}
	if third.route != p68TurnSavedResumeV3 || third.turn.Fresh ||
		third.resumeRIP != secondHandoff.Frame.ResumeRIP ||
		third.turn.ContextGeneration != second.turn.ActivationGeneration ||
		third.turn.ActivationGeneration != second.turn.ActivationGeneration+1 ||
		fixture.slot.DispatchCount != 1 {
		t.Fatalf("second P68 resume lost actual lifecycle generation: %#v", third)
	}
	if _, err := fixture.scheduler.ClaimActorTurnV2(1); err == nil {
		t.Fatal("legacy claim mixed into P68-selected scheduler")
	}
}

func TestP68SchedulerBridgeRejectsFreshDispatchOneV3(t *testing.T) {
	fixture := newSchedulerActorFixtureV2(t, 1)
	beforeLifecycle := fixture.slot.LifecycleWord.Load()
	beforeQueueKind := fixture.slot.ReadyQueueKind.Load()
	beforeSelection := fixture.scheduler.turnSelectionV3
	beforeTicket, beforeGeneration, err := fixture.owner.ActivationTicketStateV1(fixture.ordinal)
	if err != nil {
		t.Fatal(err)
	}
	fixture.slot.DispatchCount = 1
	if _, err := fixture.scheduler.claimActorTurnP68V3(1); err == nil {
		t.Fatal("P68 fresh entry accepted dispatch count one")
	}
	assertP68PreclaimRejectionUnchangedV3(t, fixture,
		beforeLifecycle, beforeQueueKind, beforeTicket, beforeGeneration, beforeSelection)
}

func TestP68SchedulerBridgeRejectsResumeDispatchZeroV3(t *testing.T) {
	fixture := newSchedulerActorFixtureV2(t, 1)
	first, err := fixture.scheduler.claimActorTurnP68V3(1)
	if err != nil {
		t.Fatal(err)
	}
	if !atomic.CompareAndSwapUint64(&fixture.slot.DispatchCount, 0, 1) {
		t.Fatal("native publication fixture did not start at zero")
	}
	if err := fixture.scheduler.HandoffActorV2(
		first.turn,
		actorHandoffForTestV2(fixture, ActorHandoffRescheduleV2, 0x4000_1000),
	); err != nil {
		t.Fatal(err)
	}
	fixture.slot.DispatchCount = 0
	beforeLifecycle := fixture.slot.LifecycleWord.Load()
	beforeQueueKind := fixture.slot.ReadyQueueKind.Load()
	beforeSelection := fixture.scheduler.turnSelectionV3
	beforeTicket, beforeGeneration, err := fixture.owner.ActivationTicketStateV1(fixture.ordinal)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := fixture.scheduler.claimActorTurnP68V3(1); err == nil {
		t.Fatal("P68 resume accepted dispatch count zero")
	}
	assertP68PreclaimRejectionUnchangedV3(t, fixture,
		beforeLifecycle, beforeQueueKind, beforeTicket, beforeGeneration, beforeSelection)
}

func TestP68SchedulerBridgeRejectsSkippedResumeGenerationV3(t *testing.T) {
	fixture := newSchedulerActorFixtureV2(t, 1)
	first, err := fixture.scheduler.claimActorTurnP68V3(1)
	if err != nil {
		t.Fatal(err)
	}
	if !atomic.CompareAndSwapUint64(&fixture.slot.DispatchCount, 0, 1) {
		t.Fatal("native publication fixture did not start at zero")
	}
	if err := fixture.scheduler.HandoffActorV2(
		first.turn,
		actorHandoffForTestV2(fixture, ActorHandoffRescheduleV2, 0x4000_1000),
	); err != nil {
		t.Fatal(err)
	}
	fixture.slot.ContextGeneration--
	fixture.scheduler.stacks[fixture.ordinal].shadow.ContextGeneration--
	beforeLifecycle := fixture.slot.LifecycleWord.Load()
	beforeQueueKind := fixture.slot.ReadyQueueKind.Load()
	beforeSelection := fixture.scheduler.turnSelectionV3
	beforeTicket, beforeGeneration, err := fixture.owner.ActivationTicketStateV1(fixture.ordinal)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := fixture.scheduler.claimActorTurnP68V3(1); err == nil {
		t.Fatal("P68 resume accepted a skipped activation generation")
	}
	assertP68PreclaimRejectionUnchangedV3(t, fixture,
		beforeLifecycle, beforeQueueKind, beforeTicket, beforeGeneration, beforeSelection)
}

func assertP68PreclaimRejectionUnchangedV3(
	t *testing.T,
	fixture schedulerActorFixtureV2,
	lifecycle uint64,
	queueKind uint32,
	ticketState runtimeabi.ActivationTicketStateV1,
	ticketGeneration uint32,
	selection actorTurnSelectionV3,
) {
	t.Helper()
	state, generation, err := fixture.owner.ActivationTicketStateV1(fixture.ordinal)
	if err != nil || state != ticketState || generation != ticketGeneration ||
		fixture.slot.LifecycleWord.Load() != lifecycle ||
		fixture.slot.ReadyQueueKind.Load() != queueKind ||
		fixture.workers[0].CurrentActor != 0 ||
		fixture.scheduler.p68FailStoppedV3 || fixture.scheduler.turnSelectionV3 != selection {
		t.Fatal("P68 preclaim rejection consumed queue, ticket or scheduler authority")
	}
}

func TestP68SchedulerBridgeRejectsTerminalResumeGenerationV3(t *testing.T) {
	fixture := newSchedulerActorFixtureV2(t, 1)
	stack := &fixture.scheduler.stacks[fixture.ordinal]
	stack.frameValid = true
	stack.frame.ResumeRIP = 0x4000_1000
	fixture.slot.ContextRSP = fixture.slot.StackBase + ActorNormalStackBytesV2/2
	fixture.slot.ContextGeneration = actorLifecycleGenerationMaxV1
	stack.shadow.ContextGeneration = actorLifecycleGenerationMaxV1
	fixture.slot.DispatchCount = 1
	if _, err := fixture.scheduler.validateP68TurnContextLockedV3(
		stack, actorLifecycleGenerationMaxV1,
	); err == nil {
		t.Fatal("P68 resume accepted terminal context generation or wrap")
	}
}

func TestP68SchedulerBridgeTerminalHandoffRecyclesHeldTicketV3(t *testing.T) {
	fixture := newSchedulerActorFixtureV2(t, 1)
	first, err := fixture.scheduler.claimActorTurnP68V3(1)
	if err != nil {
		t.Fatal(err)
	}
	state, generation, err := fixture.owner.ActivationTicketStateV1(fixture.ordinal)
	if err != nil || state != runtimeabi.ActivationTicketClaimedV1 {
		t.Fatalf("native entry did not retain CLAIMED ticket: %d/%d/%v", state, generation, err)
	}
	if !atomic.CompareAndSwapUint64(&fixture.slot.DispatchCount, 0, 1) {
		t.Fatal("native publication fixture did not start at zero")
	}
	if err := fixture.scheduler.HandoffActorV2(first.turn,
		actorHandoffForTestV2(fixture, ActorHandoffTerminateV2, 0x4000_1000)); err != nil {
		t.Fatal(err)
	}
	state, nextGeneration, err := fixture.owner.ActivationTicketStateV1(fixture.ordinal)
	if err != nil || state != runtimeabi.ActivationTicketPublishedV1 ||
		nextGeneration != generation+1 ||
		fixture.scheduler.stacks[fixture.ordinal].p68PendingClaimV3.TicketHandle != 0 {
		t.Fatalf("terminal handoff leaked the held ticket: %d/%d/%v", state, nextGeneration, err)
	}
	cleanup, err := fixture.scheduler.claimActorTurnP68V3(1)
	if err != nil || cleanup.route != p68TurnCleanupV3 {
		t.Fatalf("terminal handoff did not publish cleanup: %#v, %v", cleanup, err)
	}
	state, finalGeneration, err := fixture.owner.ActivationTicketStateV1(fixture.ordinal)
	if err != nil || state != runtimeabi.ActivationTicketDormantV1 ||
		finalGeneration != nextGeneration+1 {
		t.Fatalf("cleanup claim did not recycle its own ticket: %d/%d/%v", state, finalGeneration, err)
	}
}

func TestP68SchedulerBridgeFreshTerminationBeforeFirstHandoffV3(t *testing.T) {
	fixture := newSchedulerActorFixtureV2(t, 1)
	first, err := fixture.scheduler.claimActorTurnP68V3(1)
	if err != nil {
		t.Fatal(err)
	}
	if !atomic.CompareAndSwapUint64(&fixture.slot.DispatchCount, 0, 1) {
		t.Fatal("native publication fixture did not start at zero")
	}
	_, ticketGeneration, err := fixture.owner.ActivationTicketStateV1(fixture.ordinal)
	if err != nil {
		t.Fatal(err)
	}
	if err := fixture.scheduler.RequestActorTerminationV2(
		fixture.ordinal, fixture.generation, ActorTerminalNormalV2,
	); err != nil {
		t.Fatal(err)
	}
	if err := fixture.scheduler.HandoffActorV2(first.turn,
		actorHandoffForTestV2(fixture, ActorHandoffRescheduleV2, 0x4000_1000)); err != nil {
		t.Fatalf("authorized terminal intent stranded a fresh held ticket: %v", err)
	}
	state, nextGeneration, err := fixture.owner.ActivationTicketStateV1(fixture.ordinal)
	if err != nil || state != runtimeabi.ActivationTicketPublishedV1 ||
		nextGeneration != ticketGeneration+1 || fixture.scheduler.p68FailStoppedV3 ||
		fixture.scheduler.stacks[fixture.ordinal].p68PendingClaimV3.TicketHandle != 0 {
		t.Fatal("terminal intent did not recycle once and publish cleanup")
	}
	cleanup, err := fixture.scheduler.claimActorTurnP68V3(1)
	if err != nil || cleanup.route != p68TurnCleanupV3 {
		t.Fatalf("terminal intent did not reach cleanup: %#v, %v", cleanup, err)
	}
}

func TestP68SchedulerBridgePendingBeforeFirstHandoffV3(t *testing.T) {
	fixture := newSchedulerActorFixtureV2(t, 1)
	first, err := fixture.scheduler.claimActorTurnP68V3(1)
	if err != nil {
		t.Fatal(err)
	}
	if !atomic.CompareAndSwapUint64(&fixture.slot.DispatchCount, 0, 1) {
		t.Fatal("native publication fixture did not start at zero")
	}
	before := fixture.slot.LifecycleWord.Load()
	state, flags, generation, ok := DecodeActorLifecycleWordV1(before)
	if !ok || state != ActorLifecycleRunningV1 {
		t.Fatal("fixture lacks RUNNING lifecycle")
	}
	pending, err := EncodeActorLifecycleWordV1(state,
		flags|uint16(actorLifecyclePendingMaskV1), generation)
	if err != nil || fixture.slot.CompareAndSwapLifecycleV1(before, pending) != nil {
		t.Fatal("authorized mailbox PENDING transition failed")
	}
	if err := fixture.scheduler.HandoffActorV2(first.turn,
		actorHandoffForTestV2(fixture, ActorHandoffRescheduleV2, 0x4000_1000)); err != nil {
		t.Fatalf("authorized PENDING intent stranded a fresh held ticket: %v", err)
	}
	if fixture.scheduler.p68FailStoppedV3 ||
		fixture.scheduler.stacks[fixture.ordinal].p68PendingClaimV3.TicketHandle != 0 {
		t.Fatal("PENDING handoff retained a ticket or stopped admission")
	}
}

func TestP68SchedulerBridgeHeldTicketRejectsOtherWorkerGenerationAndPartialIntentV3(t *testing.T) {
	fixture := newSchedulerActorFixtureV2(t, 2)
	if _, err := fixture.scheduler.claimActorTurnP68V3(1); err != nil {
		t.Fatal(err)
	}
	original := fixture.slot.LifecycleWord.Load()
	state, flags, generation, ok := DecodeActorLifecycleWordV1(original)
	if !ok || state != ActorLifecycleRunningV1 {
		t.Fatal("fixture lacks RUNNING lifecycle")
	}
	ticket := &fixture.queue.tickets[fixture.ordinal]
	accept := validP68HeldClaimSuccessorLifecycleV3(1, 0)
	if !accept(ticket) {
		t.Fatal("exact held-ticket successor was rejected")
	}
	for _, test := range []struct {
		name       string
		flags      uint16
		generation uint64
	}{
		{"other worker", uint16(2 << 9), generation},
		{"later generation", flags, generation + 1},
		{"cancel only", flags | uint16(actorLifecycleCancelMaskV1), generation},
		{"terminal without request", flags | uint16(actorLifecyclePendingMaskV1|
			actorLifecycleCancelMaskV1|actorLifecycleTerminalMaskV1), generation},
	} {
		t.Run(test.name, func(t *testing.T) {
			word, err := EncodeActorLifecycleWordV1(state, test.flags, test.generation)
			if err != nil {
				t.Fatal(err)
			}
			fixture.slot.LifecycleWord.Store(word)
			if accept(ticket) {
				t.Fatal("changed held-ticket successor was accepted")
			}
			fixture.slot.LifecycleWord.Store(original)
		})
	}
}

func TestP68SchedulerBridgeHeldTerminalReasonSubstitutionFailsClosedV3(t *testing.T) {
	fixture := newSchedulerActorFixtureV2(t, 1)
	first, err := fixture.scheduler.claimActorTurnP68V3(1)
	if err != nil {
		t.Fatal(err)
	}
	if !atomic.CompareAndSwapUint64(&fixture.slot.DispatchCount, 0, 1) {
		t.Fatal("native publication fixture did not start at zero")
	}
	if err := fixture.scheduler.RequestActorTerminationV2(
		fixture.ordinal, fixture.generation, ActorTerminalNormalV2,
	); err != nil {
		t.Fatal(err)
	}
	if fixture.scheduler.stacks[fixture.ordinal].p68HeldReasonV3 != ActorTerminalNormalV2 {
		t.Fatal("authorized terminal reason was not retained")
	}
	fixture.slot.TerminalReason = ActorTerminalErrorV2
	if err := fixture.scheduler.HandoffActorV2(first.turn,
		actorHandoffForTestV2(fixture, ActorHandoffRescheduleV2, 0x4000_1000)); err == nil {
		t.Fatal("substituted terminal reason completed the held ticket")
	}
	state, _, err := fixture.owner.ActivationTicketStateV1(fixture.ordinal)
	if err != nil || state != runtimeabi.ActivationTicketClaimedV1 ||
		!fixture.scheduler.p68FailStoppedV3 {
		t.Fatal("terminal reason substitution did not retain ticket and fail-stop")
	}
	if _, err := fixture.scheduler.claimActorTurnP68V3(1); err == nil {
		t.Fatal("terminal reason substitution admitted a later turn")
	}
}

func TestP68SchedulerBridgePostClaimTicketFailureStopsAdmissionV3(t *testing.T) {
	fixture := newSchedulerActorFixtureV2(t, 1)
	first, err := fixture.scheduler.claimActorTurnP68V3(1)
	if err != nil {
		t.Fatal(err)
	}
	if !atomic.CompareAndSwapUint64(&fixture.slot.DispatchCount, 0, 1) {
		t.Fatal("native publication fixture did not start at zero")
	}
	state, generation, err := fixture.owner.ActivationTicketStateV1(fixture.ordinal)
	if err != nil || state != runtimeabi.ActivationTicketClaimedV1 {
		t.Fatalf("native entry did not retain CLAIMED ticket: %d/%d/%v", state, generation, err)
	}
	// The retained queue claim identity is checked again at completion.
	// Substitution after publication must fail-stop, not recycle or reuse it.
	fixture.queue.tickets[fixture.ordinal].descriptor.actorGeneration++
	if err := fixture.scheduler.HandoffActorV2(first.turn,
		actorHandoffForTestV2(fixture, ActorHandoffRescheduleV2, 0x4000_1000)); err == nil {
		t.Fatal("substituted held ticket completed the handoff")
	}
	state, sameGeneration, err := fixture.owner.ActivationTicketStateV1(fixture.ordinal)
	if err != nil || state != runtimeabi.ActivationTicketClaimedV1 ||
		sameGeneration != generation || !fixture.scheduler.p68FailStoppedV3 ||
		fixture.scheduler.stacks[fixture.ordinal].p68PendingClaimV3.TicketHandle !=
			first.turn.claim.TicketHandle ||
		fixture.slot.ReadyQueueKind.Load() != uint32(SchedulerQueueNoneV1) {
		t.Fatal("post-claim failure recycled a ticket or left an admitting scheduler")
	}
	if _, err := fixture.scheduler.claimActorTurnP68V3(1); err == nil {
		t.Fatal("fail-stopped scheduler admitted another native turn")
	}
	if _, err := fixture.scheduler.ClaimActorTurnV2(1); err == nil {
		t.Fatal("fail-stopped scheduler fell back to a legacy turn")
	}
	if _, err := fixture.scheduler.PublishActorReadyV2(
		fixture.ordinal,
		fixture.generation,
	); err == nil {
		t.Fatal("fail-stopped scheduler published a new turn")
	}
	if _, err := fixture.scheduler.PollActorSafePointV2(first.turn); err == nil {
		t.Fatal("fail-stopped scheduler ran an Actor safe point")
	}
}
