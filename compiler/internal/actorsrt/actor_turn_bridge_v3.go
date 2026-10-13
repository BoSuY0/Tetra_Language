package actorsrt

import "fmt"

// actorTurnSelectionV3 is a scheduler operating mode. It is not a startup
// capability or evidence that native P68 Code has been selected.
type actorTurnSelectionV3 uint8

const (
	actorTurnLegacyV3 actorTurnSelectionV3 = iota + 1
	actorTurnP68NativeV3
)

type p68TurnRouteV3 uint8

const (
	p68TurnFreshEntryV3 p68TurnRouteV3 = iota + 1
	p68TurnSavedResumeV3
	p68TurnCleanupV3
	p68TurnRedirectedV3
)

// p68TurnClaimV3 records a route selected from an actual scheduler claim.
// A fresh route must enter the authenticated P68 trampoline with dispatch
// count zero. A resume route must restore its checked saved frame and must
// never call the trampoline again. The linker must prove the native entry and
// declared resume safe-point targets before this bridge can be selected.
type p68TurnClaimV3 struct {
	turn      ActorTurnV2
	route     p68TurnRouteV3
	resumeRIP uint64
}

// claimActorTurnP68V3 is deliberately package-private. A later native
// coordinator may select it only after startup and linker admission close.
// This method does not run a validator or publish dispatch count itself.
func (scheduler *ActorSchedulerV2) claimActorTurnP68V3(
	workerID uint32,
) (p68TurnClaimV3, error) {
	turn, err := scheduler.claimActorTurnWithSelectionV3(workerID, actorTurnP68NativeV3)
	if err != nil {
		return p68TurnClaimV3{}, err
	}
	claim := p68TurnClaimV3{turn: turn}
	switch turn.Kind {
	case ActorTurnCleanupV2:
		claim.route = p68TurnCleanupV3
	case ActorTurnRedirectedV2:
		claim.route = p68TurnRedirectedV3
	case ActorTurnNormalV2:
		if turn.Fresh {
			claim.route = p68TurnFreshEntryV3
		} else {
			claim.route = p68TurnSavedResumeV3
			claim.resumeRIP = turn.Frame.ResumeRIP
		}
	default:
		return p68TurnClaimV3{}, fmt.Errorf("ACTORSCHED2079 P68 turn kind is invalid")
	}
	return claim, nil
}

// claimNextP68V3Locked checks every sampled published candidate while its
// ticket and queue cell are still intact. The scheduler lock is outermost;
// this callback runs under queue.mu and reads only scheduler-owned stack and
// owner records. It never reenters queue code.
func (scheduler *ActorSchedulerV2) claimNextP68V3Locked(
	workerID uint32,
) (SchedulerQueueClaimV1, error) {
	return scheduler.queue.claimNextWithLifecycleV1(workerID,
		func(ticket *schedulerTicketRecordV1) bool {
			if !validSchedulerPublishedLifecycleV2(ticket) || ticket == nil ||
				ticket.slot == nil || ticket.descriptor.actorSlot == 0 ||
				ticket.descriptor.actorSlot > ActorTaskRecordCountV1 {
				return false
			}
			_, stack, err := scheduler.stackRecordLockedV2(
				ticket.descriptor.actorSlot-1, ticket.descriptor.actorGeneration,
			)
			if err != nil || stack.slot != ticket.slot ||
				stack.state != ActorStackTokenReadyV2 {
				return false
			}
			_, flags, generation, ok := DecodeActorLifecycleWordV1(
				ticket.slot.LifecycleWord.Load(),
			)
			if !ok || generation >= actorLifecycleGenerationMaxV1 {
				return false
			}
			if ticket.descriptor.source == SchedulerQueueNonRunningCleanupV1 ||
				flags&uint16(actorLifecycleTerminalMaskV1) != 0 {
				return validateActorShadowTokenReadyV2(stack) == nil
			}
			_, err = scheduler.validateP68TurnContextLockedV3(stack, generation+1)
			return err == nil
		}, true)
}

// A fresh P68 ticket remains CLAIMED while native validation executes. Its
// RUNNING lifecycle can gain a mailbox PENDING bit or a terminal request
// before the first handoff. This successor is narrower than the generic V2
// predicate: it only accepts the same worker and generation, and only those
// two documented intent transitions.
func validP68HeldClaimSuccessorLifecycleV3(
	workerID uint32,
	expectedTerminalReason uint32,
) schedulerTicketLifecycleValidatorV1 {
	return func(ticket *schedulerTicketRecordV1) bool {
		if ticket == nil || ticket.slot == nil || workerID == 0 ||
			workerID > SchedulerMaximumWorkersV1 ||
			ticket.descriptor.source == SchedulerQueueNonRunningCleanupV1 ||
			ticket.descriptor.preclaimActivationGeneration >= actorLifecycleGenerationMaxV1 {
			return false
		}
		state, flags, generation, ok := DecodeActorLifecycleWordV1(
			ticket.slot.LifecycleWord.Load(),
		)
		if !ok || state != ActorLifecycleRunningV1 ||
			generation != ticket.descriptor.preclaimActivationGeneration+1 {
			return false
		}
		workerFlags := uint16(uint64(workerID) << 9)
		pending := uint16(actorLifecyclePendingMaskV1)
		terminal := pending | uint16(actorLifecycleCancelMaskV1|actorLifecycleTerminalMaskV1)
		switch flags {
		case workerFlags, workerFlags | pending:
			return expectedTerminalReason == 0
		case workerFlags | terminal:
			return expectedTerminalReason >= ActorTerminalNormalV2 &&
				expectedTerminalReason <= ActorTerminalResourceLimitV2 &&
				ticket.slot.CleanupPending.Load() == 1 &&
				ticket.slot.TerminalReason == expectedTerminalReason
		default:
			return false
		}
	}
}

// validateP68TurnContextLockedV3 uses the native P68 0/1 dispatch state.
// RestartCount is a supervision diagnostic. It never arms an entry or resume.
// The caller has already claimed a RUNNING activation and holds scheduler.mu.
func (scheduler *ActorSchedulerV2) validateP68TurnContextLockedV3(
	stack *actorStackRecordV2,
	runningGeneration uint64,
) (bool, error) {
	if stack == nil || stack.slot == nil || stack.shadow == nil ||
		stack.p68PendingClaimV3.TicketHandle != 0 ||
		runningGeneration == 0 || runningGeneration > actorLifecycleGenerationMaxV1 ||
		stack.runningWorker != 0 || stack.slot.StackBytes != ActorNormalStackBytesV2 ||
		stack.slot.StackBase != stack.normalReservationBase+ActorNormalStackGuardBytesV2 ||
		stack.shadow.StateFlags.Load() != uint64(ActorShadowTokenReadyV1) ||
		stack.shadow.SlotGeneration != stack.actorGeneration ||
		stack.shadow.MapInstanceGeneration == 0 ||
		stack.shadow.ContextGeneration != stack.slot.ContextGeneration {
		return false, fmt.Errorf("ACTORSCHED2085 P68 normal/shadow context identity is split")
	}
	if err := validateActorShadowTokenReadyV2(stack); err != nil {
		return false, err
	}
	if stack.slot.ContextRSP == 0 && stack.slot.ContextGeneration == 0 {
		if stack.frameValid || stack.slot.DispatchCount != 0 {
			return false, fmt.Errorf("ACTORSCHED2086 P68 fresh entry is not unpublished")
		}
		return true, nil
	}
	if stack.slot.ContextRSP == 0 || stack.slot.ContextGeneration == 0 ||
		stack.slot.ContextGeneration >= actorLifecycleGenerationMaxV1 ||
		stack.slot.ContextGeneration+1 != runningGeneration ||
		stack.slot.DispatchCount != 1 || !stack.frameValid ||
		stack.frame.ResumeRIP == 0 ||
		!validActorNormalRSPV2(stack.slot, stack.slot.ContextRSP) {
		return false, fmt.Errorf("ACTORSCHED2087 P68 saved resume identity is invalid")
	}
	return false, nil
}
