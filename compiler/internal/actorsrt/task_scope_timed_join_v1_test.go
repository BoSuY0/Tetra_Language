package actorsrt

import (
	"runtime"
	"sync"
	"sync/atomic"
	"testing"
)

// TimedJoin V1 (V1-066C) tests over the TaskJoinWaiterV1 model.
//
// The model has no PARKED/TIMED_OUT/NOTIFIED arbitration of its own: TIMED_OUT
// is only an accepted cleanup source of ClaimTaskJoinCleanupV1. These tests
// simulate the Kernel park, notify and deadline timer with full-word CAS on
// the Task completion word and prove the model's arm and cleanup rules around
// them. Named gap: the timed transition itself (a KernelDeadlineServiceV1 fire
// that moves PARKED to TIMED_OUT only for the armed join generation) has no
// model or native entry; V1-066D owns that Code.

const (
	tsadTimedJoinEpochV1    = 41
	tsadTimedJoinDeadlineV1 = 5_000_000
)

type tsadTimedJoinV1 struct {
	waiter TaskJoinWaiterV1
	slot   ActorSlotV1
}

func newTsadTimedJoinV1(t *testing.T) *tsadTimedJoinV1 {
	t.Helper()
	fixture := &tsadTimedJoinV1{}
	if err := InitializeTaskJoinWaiterV1(&fixture.waiter); err != nil {
		t.Fatal(err)
	}
	fixture.slot.CompletionWord.Store(
		tsadCompletionWordV1(t, TaskResultEmptyV1, TaskWaitIdleV1, tsadTimedJoinEpochV1),
	)
	return fixture
}

func tsadCompletionWordV1(
	t *testing.T, result TaskResultStateV1, wait TaskWaitStateV1, epoch uint64,
) uint64 {
	t.Helper()
	word, err := EncodeTaskCompletionWordV1(result, wait, epoch)
	if err != nil {
		t.Fatal(err)
	}
	return word
}

func tsadTimedArmV1(epoch uint64) TaskJoinArmV1 {
	arm := validTaskJoinArmForTestV1()
	arm.CompletionEpoch = epoch
	arm.DeadlineNS = tsadTimedJoinDeadlineV1
	arm.Recoverable = true
	return arm
}

// arm returns the join generation and the ARMING completion word.
func (fixture *tsadTimedJoinV1) arm(t *testing.T) (uint64, uint64) {
	t.Helper()
	generation, err := fixture.waiter.ArmTaskJoinWaiterV1(
		&fixture.slot.CompletionWord, tsadTimedArmV1(tsadTimedJoinEpochV1),
	)
	if err != nil {
		t.Fatal(err)
	}
	if fixture.waiter.DeadlineNS != tsadTimedJoinDeadlineV1 {
		t.Fatalf("armed deadline = %d", fixture.waiter.DeadlineNS)
	}
	return generation, fixture.slot.CompletionWord.Load()
}

// tsadKernelStepV1 simulates one Kernel wait-axis step: a full-word CAS from
// expected (wait state from) to the same result and epoch with wait state to.
func tsadKernelStepV1(
	completion *atomic.Uint64, expected uint64, from, to TaskWaitStateV1,
) (uint64, bool) {
	result, wait, epoch, ok := DecodeTaskCompletionWordV1(expected)
	if !ok || wait != from {
		return 0, false
	}
	next, err := EncodeTaskCompletionWordV1(result, to, epoch)
	if err != nil || !completion.CompareAndSwap(expected, next) {
		return 0, false
	}
	return next, true
}

// tsadTimerV1 is the simulated deadline fire: it captures the join generation
// and the PARKED word at arm time and fires only while both still hold.
type tsadTimerV1 struct {
	generation uint64
	parked     uint64
}

func (timer tsadTimerV1) fire(fixture *tsadTimedJoinV1) (uint64, bool) {
	if fixture.waiter.JoinGeneration.Load() != timer.generation {
		return 0, false
	}
	return tsadKernelStepV1(
		&fixture.slot.CompletionWord, timer.parked, TaskWaitParkedV1, TaskWaitTimedOutV1,
	)
}

func (fixture *tsadTimedJoinV1) park(t *testing.T, arming uint64) uint64 {
	t.Helper()
	parked, ok := tsadKernelStepV1(
		&fixture.slot.CompletionWord, arming, TaskWaitArmingV1, TaskWaitParkedV1,
	)
	if !ok {
		t.Fatal("simulated park ARMING -> PARKED lost")
	}
	return parked
}

// cleanup claims CLEARING from expected, finishes it and checks the idle image.
func (fixture *tsadTimedJoinV1) cleanup(
	t *testing.T, expected uint64, generation uint64, result TaskResultStateV1,
) {
	t.Helper()
	clearing, err := fixture.waiter.ClaimTaskJoinCleanupV1(&fixture.slot.CompletionWord, expected)
	if err != nil {
		t.Fatal(err)
	}
	if err := fixture.waiter.FinishTaskJoinCleanupV1(
		&fixture.slot.CompletionWord, clearing,
	); err != nil {
		t.Fatal(err)
	}
	gotResult, wait, epoch, ok := DecodeTaskCompletionWordV1(fixture.slot.CompletionWord.Load())
	if !ok || gotResult != result || wait != TaskWaitIdleV1 || epoch != tsadTimedJoinEpochV1 ||
		fixture.waiter.JoinGeneration.Load() != generation ||
		!TaskJoinWaiterPayloadZeroV1(&fixture.waiter) {
		t.Fatalf("after cleanup: result %d wait %d epoch %d ok %v join %d zero %v",
			gotResult, wait, epoch, ok, fixture.waiter.JoinGeneration.Load(),
			TaskJoinWaiterPayloadZeroV1(&fixture.waiter))
	}
}

func TestTimedJoinV1DeadlineBeforeNotify(t *testing.T) {
	fixture := newTsadTimedJoinV1(t)
	generation, arming := fixture.arm(t)
	if generation != 2 {
		t.Fatalf("first timed arm generation = %d", generation)
	}
	parked := fixture.park(t, arming)
	timedOut, fired := tsadTimerV1{generation, parked}.fire(fixture)
	if !fired {
		t.Fatal("deadline fire on the armed PARKED word lost")
	}
	// A late notify that still expects PARKED loses and changes nothing.
	if _, ok := tsadKernelStepV1(
		&fixture.slot.CompletionWord, parked, TaskWaitParkedV1, TaskWaitNotifiedV1,
	); ok || fixture.slot.CompletionWord.Load() != timedOut {
		t.Fatal("notify after the deadline won over TIMED_OUT")
	}
	// The result may still advance on its own axis; TIMED_OUT is kept.
	building := tsadCompletionWordV1(t, TaskResultBuildingV1, TaskWaitTimedOutV1,
		tsadTimedJoinEpochV1)
	if !fixture.slot.CompletionWord.CompareAndSwap(timedOut, building) {
		t.Fatal("result BUILDING advance lost")
	}
	if _, err := fixture.waiter.ClaimTaskJoinCleanupV1(
		&fixture.slot.CompletionWord, timedOut,
	); err == nil || fixture.slot.CompletionWord.Load() != building {
		t.Fatal("cleanup claimed a stale TIMED_OUT word")
	}
	fixture.cleanup(t, building, generation, TaskResultBuildingV1)
}

func TestTimedJoinV1DeadlineAfterNotify(t *testing.T) {
	fixture := newTsadTimedJoinV1(t)
	generation, arming := fixture.arm(t)
	parked := fixture.park(t, arming)
	timer := tsadTimerV1{generation, parked}
	notified, ok := tsadKernelStepV1(
		&fixture.slot.CompletionWord, parked, TaskWaitParkedV1, TaskWaitNotifiedV1,
	)
	if !ok {
		t.Fatal("notify of the PARKED waiter lost")
	}
	if _, fired := timer.fire(fixture); fired || fixture.slot.CompletionWord.Load() != notified {
		t.Fatal("deadline after notify replaced NOTIFIED")
	}
	// A timer that reloads the word still finds no PARKED state to time out.
	if _, fired := (tsadTimerV1{generation, notified}).fire(fixture); fired {
		t.Fatal("deadline timed out a NOTIFIED waiter")
	}
	fixture.cleanup(t, notified, generation, TaskResultEmptyV1)
	// After cleanup the old timer finds an IDLE word and still cannot fire.
	if _, fired := timer.fire(fixture); fired {
		t.Fatal("deadline fired after cleanup")
	}
}

// TestTimedJoinV1TimeoutVersusClearingClaim races one deadline fire against
// many cleanup claimers per round: PARKED never enters CLEARING, and exactly
// one claimer wins once the word reaches TIMED_OUT.
func TestTimedJoinV1TimeoutVersusClearingClaim(t *testing.T) {
	const (
		rounds   = 2000
		claimers = 6
	)
	for round := 0; round < rounds; round++ {
		fixture := newTsadTimedJoinV1(t)
		generation, arming := fixture.arm(t)
		parked := fixture.park(t, arming)
		var (
			start   sync.WaitGroup
			done    sync.WaitGroup
			winners atomic.Int32
			fromBad atomic.Int32
			clears  [claimers]uint64
		)
		start.Add(1)
		for claimer := 0; claimer < claimers; claimer++ {
			done.Add(1)
			go func(index int) {
				defer done.Done()
				start.Wait()
				for {
					observed := fixture.slot.CompletionWord.Load()
					clearing, err := fixture.waiter.ClaimTaskJoinCleanupV1(
						&fixture.slot.CompletionWord, observed,
					)
					if err != nil {
						_, wait, _, _ := DecodeTaskCompletionWordV1(observed)
						if wait == TaskWaitClearingV1 {
							return
						}
						runtime.Gosched()
						continue
					}
					if observed == parked {
						fromBad.Add(1)
					}
					clears[index] = clearing
					winners.Add(1)
					return
				}
			}(claimer)
		}
		done.Add(1)
		go func() {
			defer done.Done()
			start.Wait()
			if _, fired := (tsadTimerV1{generation, parked}).fire(fixture); !fired {
				t.Error("deadline fire on PARKED lost")
			}
		}()
		start.Done()
		done.Wait()
		if t.Failed() {
			t.FailNow()
		}
		if winners.Load() != 1 || fromBad.Load() != 0 {
			t.Fatalf("round %d: %d CLEARING winners, %d from PARKED", round,
				winners.Load(), fromBad.Load())
		}
		var clearing uint64
		for _, value := range clears {
			clearing |= value
		}
		if err := fixture.waiter.FinishTaskJoinCleanupV1(
			&fixture.slot.CompletionWord, clearing,
		); err != nil {
			t.Fatalf("round %d: %v", round, err)
		}
		if err := fixture.waiter.FinishTaskJoinCleanupV1(
			&fixture.slot.CompletionWord, clearing,
		); err == nil {
			t.Fatalf("round %d: CLEARING finished twice", round)
		}
		_, wait, _, ok := DecodeTaskCompletionWordV1(fixture.slot.CompletionWord.Load())
		if !ok || wait != TaskWaitIdleV1 || !TaskJoinWaiterPayloadZeroV1(&fixture.waiter) ||
			fixture.waiter.JoinGeneration.Load() != generation {
			t.Fatalf("round %d: cleanup left wait %d or a payload", round, wait)
		}
	}
	t.Logf("%d rounds x %d claimers: one CLEARING winner each, none from PARKED",
		rounds, claimers)
}

// TestTimedJoinV1StaleGenerationRefusesBeforeMutation shows that the
// completion word alone cannot reject a stale timer: after cleanup and a
// re-arm the PARKED word repeats byte for byte. The join generation does.
func TestTimedJoinV1StaleGenerationRefusesBeforeMutation(t *testing.T) {
	fixture := newTsadTimedJoinV1(t)
	firstGeneration, arming := fixture.arm(t)
	firstParked := fixture.park(t, arming)
	stale := tsadTimerV1{firstGeneration, firstParked}
	timedOut, fired := stale.fire(fixture)
	if !fired {
		t.Fatal("first deadline fire lost")
	}
	fixture.cleanup(t, timedOut, firstGeneration, TaskResultEmptyV1)
	secondGeneration, secondArming := fixture.arm(t)
	if secondGeneration != firstGeneration+1 {
		t.Fatalf("re-arm generation = %d, want %d", secondGeneration, firstGeneration+1)
	}
	secondParked := fixture.park(t, secondArming)
	if secondParked != firstParked {
		t.Fatal("the PARKED word no longer repeats; update this ABA proof")
	}
	if _, fired := stale.fire(fixture); fired ||
		fixture.slot.CompletionWord.Load() != secondParked {
		t.Fatal("stale join generation timed out the re-armed waiter")
	}
	// A stale cleanup claim for the old TIMED_OUT word refuses before mutation.
	deadline, task := fixture.waiter.DeadlineNS, fixture.waiter.TaskGeneration
	if _, err := fixture.waiter.ClaimTaskJoinCleanupV1(
		&fixture.slot.CompletionWord, timedOut,
	); err == nil || fixture.slot.CompletionWord.Load() != secondParked ||
		fixture.waiter.JoinGeneration.Load() != secondGeneration ||
		fixture.waiter.DeadlineNS != deadline || fixture.waiter.TaskGeneration != task {
		t.Fatal("stale cleanup claim changed the re-armed waiter")
	}
	// A stale epoch (Task slot reuse) refuses the arm before mutation.
	other := newTsadTimedJoinV1(t)
	staleArm := tsadTimedArmV1(tsadTimedJoinEpochV1 - 1)
	idle := other.slot.CompletionWord.Load()
	if _, err := other.waiter.ArmTaskJoinWaiterV1(&other.slot.CompletionWord, staleArm); err == nil ||
		other.slot.CompletionWord.Load() != idle || other.waiter.JoinGeneration.Load() != 1 ||
		!TaskJoinWaiterPayloadZeroV1(&other.waiter) {
		t.Fatal("stale-epoch timed arm mutated the waiter")
	}
	timedOut2, fired := (tsadTimerV1{secondGeneration, secondParked}).fire(fixture)
	if !fired {
		t.Fatal("current-generation deadline fire lost")
	}
	fixture.cleanup(t, timedOut2, secondGeneration, TaskResultEmptyV1)
}

// TestTimedJoinV1ArmRequiresDeadlineShape pins the arm rules a timed join
// depends on: a recoverable wait needs a deadline, and a terminal blocking
// wait refuses one. Each refusal leaves the completion and waiter unchanged.
func TestTimedJoinV1ArmRequiresDeadlineShape(t *testing.T) {
	for _, item := range []struct {
		name     string
		mutate   func(*TaskJoinArmV1)
		accepted bool
	}{
		{"recoverable-with-deadline", func(*TaskJoinArmV1) {}, true},
		{"recoverable-without-deadline", func(arm *TaskJoinArmV1) { arm.DeadlineNS = 0 }, false},
		{"terminal-with-deadline", func(arm *TaskJoinArmV1) {
			arm.Recoverable = false
			arm.TerminalBlocking = true
		}, false},
		{"terminal-recoverable", func(arm *TaskJoinArmV1) { arm.TerminalBlocking = true }, false},
	} {
		fixture := newTsadTimedJoinV1(t)
		arm := tsadTimedArmV1(tsadTimedJoinEpochV1)
		item.mutate(&arm)
		idle := fixture.slot.CompletionWord.Load()
		generation, err := fixture.waiter.ArmTaskJoinWaiterV1(&fixture.slot.CompletionWord, arm)
		if item.accepted {
			if err != nil || generation != 2 || fixture.waiter.DeadlineNS != arm.DeadlineNS {
				t.Fatalf("%s: generation %d err %v", item.name, generation, err)
			}
			continue
		}
		if err == nil || fixture.slot.CompletionWord.Load() != idle ||
			fixture.waiter.JoinGeneration.Load() != 1 ||
			!TaskJoinWaiterPayloadZeroV1(&fixture.waiter) {
			t.Fatalf("%s: refusal mutated the waiter (err %v)", item.name, err)
		}
	}
}
