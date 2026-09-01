package actorsrt

import (
	"errors"
	"math"
	"sync"
	"sync/atomic"
	"testing"
	"unsafe"
)

func TestActorTerminalABILayoutV1(t *testing.T) {
	if actorTerminalTaskJoinAlignV1 != 64 {
		t.Fatalf("TaskJoin alignment = %d, want 64", actorTerminalTaskJoinAlignV1)
	}
	tests := []struct {
		name string
		got  uintptr
		want uintptr
	}{
		{"inventory", unsafe.Sizeof(ActorTerminalInventoryEntryV1{}), 128},
		{"census", unsafe.Sizeof(ActorTerminalCensusRecordV1{}), 128},
		{"unmap receipt", unsafe.Sizeof(ActorTerminalUnmapReceiptV1{}), 128},
		{"group receipt", unsafe.Sizeof(ActorTerminalGroupReceiptV1{}), 128},
		{"runtime receipt", unsafe.Sizeof(ActorTerminalRuntimeHandleReceiptV1{}), 128},
		{"proof", unsafe.Sizeof(ActorTerminalProofV1{}), 192},
		{"raw receipt", unsafe.Sizeof(ActorTerminalRawReceiptV1{}), 128},
		{"sidecar control", unsafe.Sizeof(ActorSidecarTeardownControlV1{}), 64},
		{"proof scratch", unsafe.Sizeof(ActorTerminalProofScratchV1{}), 16_384},
	}
	for _, test := range tests {
		if test.got != test.want {
			t.Errorf("%s bytes = %d, want %d", test.name, test.got, test.want)
		}
	}
	if got := unsafe.Offsetof(ActorTerminalProofScratchV1{}.SidecarControl); got != 13_504 {
		t.Fatalf("sidecar control offset = %d, want 13504", got)
	}
	if got := unsafe.Offsetof(ActorTerminalProofScratchV1{}.RequiredZeroTail); got != 13_568 {
		t.Fatalf("zero tail offset = %d, want 13568", got)
	}
}

func TestActorTerminalCompletionRejectsEpochWrapV1(t *testing.T) {
	if _, err := EncodeActorTerminalCompletionWordV1(
		ActorTerminalResultReadyV1,
		ActorTerminalWaitNotifiedV1,
		math.MaxUint64,
	); err == nil {
		t.Fatal("completion epoch wrap was accepted")
	}
}

func TestActorTerminalJoinHasOneClearingWinnerV1(t *testing.T) {
	fixture := actorTerminalJoinFixtureV1(t, ActorTerminalResultReadyV1)
	lease, err := ClaimActorTerminalTaskJoinV1(
		&fixture.join, &fixture.completion, &fixture.target, fixture.identity,
	)
	if err != nil {
		t.Fatalf("claim cleanup: %v", err)
	}
	if _, err := ClaimActorTerminalTaskJoinV1(
		&fixture.join, &fixture.completion, &fixture.target, fixture.identity,
	); err == nil {
		t.Fatal("second clearer acquired the cleanup lease")
	}
	if err := FinishActorTerminalTaskJoinV1(
		&fixture.join, &fixture.completion, &fixture.target, &lease,
	); err != nil {
		t.Fatalf("finish cleanup: %v", err)
	}
	result, wait, epoch, ok := DecodeActorTerminalCompletionWordV1(fixture.completion.Load())
	if !ok || result != ActorTerminalResultReadyV1 || wait != ActorTerminalWaitIdleV1 ||
		epoch != fixture.identity.CompletionEpoch {
		t.Fatalf("terminal completion = (%d,%d,%d,%t)", result, wait, epoch, ok)
	}
	if fixture.target != 0 || !ActorTerminalTaskJoinPayloadZeroV1(&fixture.join) {
		t.Fatal("cleanup did not clear target and bytes 8..127")
	}
	if got := fixture.join.JoinGeneration.Load(); got != fixture.identity.JoinGeneration {
		t.Fatalf("join generation changed: got %d want %d", got, fixture.identity.JoinGeneration)
	}
	if err := FinishActorTerminalTaskJoinV1(
		&fixture.join, &fixture.completion, &fixture.target, &lease,
	); err == nil {
		t.Fatal("cleanup lease was reusable")
	}
	if _, err := ClaimActorTerminalTaskJoinV1(
		&fixture.join, &fixture.completion, &fixture.target, fixture.identity,
	); err == nil {
		t.Fatal("completed TaskJoin generation was reused")
	}
}

func TestActorTerminalJoinConcurrentClearersHaveOneWinnerV1(t *testing.T) {
	fixture := actorTerminalJoinFixtureV1(t, ActorTerminalResultReadyV1)
	start := make(chan struct{})
	results := make(chan error, 2)
	var workers sync.WaitGroup
	workers.Add(2)
	for worker := 0; worker < 2; worker++ {
		go func() {
			defer workers.Done()
			<-start
			_, err := ClaimActorTerminalTaskJoinV1(
				&fixture.join,
				&fixture.completion,
				&fixture.target,
				fixture.identity,
			)
			results <- err
		}()
	}
	close(start)
	workers.Wait()
	close(results)
	winners := 0
	for err := range results {
		if err == nil {
			winners++
		}
	}
	if winners != 1 {
		t.Fatalf("CLEARING winners = %d, want 1", winners)
	}
	if wait := actorTerminalWaitStateForTestV1(
		t,
		fixture.completion.Load(),
	); wait != ActorTerminalWaitClearingV1 {
		t.Fatalf("owner-death state = %d, want CLEARING", wait)
	}
	if ActorTerminalTaskJoinPayloadZeroV1(&fixture.join) {
		t.Fatal("a losing helper cleared the TaskJoin payload")
	}
	if _, err := ClaimActorTerminalTaskJoinV1(
		&fixture.join, &fixture.completion, &fixture.target, fixture.identity,
	); err == nil {
		t.Fatal("helper recovery from owner death in CLEARING was accepted")
	}
}

func TestActorTerminalJoinPreservesFinalNonwrappingGenerationV1(t *testing.T) {
	fixture := actorTerminalJoinFixtureV1(t, ActorTerminalResultReadyV1)
	fixture.join.JoinGeneration.Store(math.MaxUint64)
	fixture.identity.JoinGeneration = math.MaxUint64
	lease, err := ClaimActorTerminalTaskJoinV1(
		&fixture.join, &fixture.completion, &fixture.target, fixture.identity,
	)
	if err != nil {
		t.Fatalf("claim final generation: %v", err)
	}
	if err := FinishActorTerminalTaskJoinV1(
		&fixture.join, &fixture.completion, &fixture.target, &lease,
	); err != nil {
		t.Fatalf("finish final generation: %v", err)
	}
	if fixture.join.JoinGeneration.Load() != math.MaxUint64 {
		t.Fatal("final TaskJoin generation wrapped or changed")
	}
}

func TestActorTerminalJoinPermitsOnlyTwoResultRacesV1(t *testing.T) {
	fixture := actorTerminalJoinFixtureV1(t, ActorTerminalResultEmptyV1)
	lease, err := ClaimActorTerminalTaskJoinV1(
		&fixture.join, &fixture.completion, &fixture.target, fixture.identity,
	)
	if err != nil {
		t.Fatal(err)
	}
	hookCalls := 0
	hook := func(attempt uint32, word *atomic.Uint64) {
		hookCalls++
		current := word.Load()
		result, wait, epoch, ok := DecodeActorTerminalCompletionWordV1(current)
		if !ok || wait != ActorTerminalWaitClearingV1 {
			t.Fatalf("hook saw invalid CLEARING word %#x", current)
		}
		var next ActorTerminalResultStateV1
		switch attempt {
		case 1:
			if result != ActorTerminalResultEmptyV1 {
				t.Fatalf("attempt 1 result = %d", result)
			}
			next = ActorTerminalResultBuildingV1
		case 2:
			if result != ActorTerminalResultBuildingV1 {
				t.Fatalf("attempt 2 result = %d", result)
			}
			next = ActorTerminalResultReadyV1
		default:
			return
		}
		advanced, encodeErr := EncodeActorTerminalCompletionWordV1(next, wait, epoch)
		if encodeErr != nil || !word.CompareAndSwap(current, advanced) {
			t.Fatalf("inject compatible result transition: %v", encodeErr)
		}
	}
	if err := finishActorTerminalTaskJoinWithHookV1(
		&fixture.join, &fixture.completion, &fixture.target, &lease, hook,
	); err != nil {
		t.Fatalf("finish with two compatible losses: %v", err)
	}
	if hookCalls != 3 {
		t.Fatalf("cleanup attempts = %d, want 3", hookCalls)
	}
	result, wait, _, ok := DecodeActorTerminalCompletionWordV1(fixture.completion.Load())
	if !ok || result != ActorTerminalResultReadyV1 || wait != ActorTerminalWaitIdleV1 {
		t.Fatalf("completion after races = (%d,%d,%t)", result, wait, ok)
	}
}

func TestActorTerminalJoinPermitsEachResultRaceAloneV1(t *testing.T) {
	tests := []struct {
		name  string
		start ActorTerminalResultStateV1
		next  ActorTerminalResultStateV1
	}{
		{"empty to building", ActorTerminalResultEmptyV1, ActorTerminalResultBuildingV1},
		{"building to ready", ActorTerminalResultBuildingV1, ActorTerminalResultReadyV1},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			fixture := actorTerminalJoinFixtureV1(t, test.start)
			lease, err := ClaimActorTerminalTaskJoinV1(
				&fixture.join,
				&fixture.completion,
				&fixture.target,
				fixture.identity,
			)
			if err != nil {
				t.Fatal(err)
			}
			hook := func(attempt uint32, word *atomic.Uint64) {
				if attempt != 1 {
					return
				}
				current := word.Load()
				_, wait, epoch, _ := DecodeActorTerminalCompletionWordV1(current)
				advanced, _ := EncodeActorTerminalCompletionWordV1(test.next, wait, epoch)
				if !word.CompareAndSwap(current, advanced) {
					t.Fatal("compatible result transition CAS lost")
				}
			}
			if err := finishActorTerminalTaskJoinWithHookV1(
				&fixture.join,
				&fixture.completion,
				&fixture.target,
				&lease,
				hook,
			); err != nil {
				t.Fatalf("finish compatible result race: %v", err)
			}
			result, wait, _, ok := DecodeActorTerminalCompletionWordV1(
				fixture.completion.Load(),
			)
			if !ok || result != test.next || wait != ActorTerminalWaitIdleV1 {
				t.Fatalf("completion = (%d,%d,%t)", result, wait, ok)
			}
		})
	}
}

func TestActorTerminalJoinRejectsThirdLossWithoutFourthAttemptV1(t *testing.T) {
	fixture := actorTerminalJoinFixtureV1(t, ActorTerminalResultEmptyV1)
	lease, err := ClaimActorTerminalTaskJoinV1(
		&fixture.join, &fixture.completion, &fixture.target, fixture.identity,
	)
	if err != nil {
		t.Fatal(err)
	}
	attempts := uint32(0)
	hook := func(attempt uint32, word *atomic.Uint64) {
		attempts = attempt
		current := word.Load()
		result, wait, epoch, _ := DecodeActorTerminalCompletionWordV1(current)
		switch attempt {
		case 1:
			result = ActorTerminalResultBuildingV1
		case 2:
			result = ActorTerminalResultReadyV1
		case 3:
			epoch++
		default:
			t.Fatal("a fourth cleanup attempt occurred")
		}
		next, _ := EncodeActorTerminalCompletionWordV1(result, wait, epoch)
		word.CompareAndSwap(current, next)
	}
	if err := finishActorTerminalTaskJoinWithHookV1(
		&fixture.join, &fixture.completion, &fixture.target, &lease, hook,
	); err == nil {
		t.Fatal("third CAS loss was accepted")
	}
	if attempts != 3 {
		t.Fatalf("attempts = %d, want 3", attempts)
	}
	if wait := actorTerminalWaitStateForTestV1(
		t,
		fixture.completion.Load(),
	); wait == ActorTerminalWaitIdleV1 {
		t.Fatal("failed cleanup rolled back to IDLE")
	}
}

func TestActorTerminalJoinRejectsIdentityAndStateDriftV1(t *testing.T) {
	tests := []struct {
		name   string
		mutate actorTerminalJoinMutationV1
	}{
		{"zero generation", actorTerminalMutateZeroGenerationV1},
		{"generation drift", actorTerminalMutateGenerationDriftV1},
		{"task generation", actorTerminalMutateTaskGenerationV1},
		{"epoch", actorTerminalMutateEpochV1},
		{"wait state", actorTerminalMutateWaitStateV1},
		{"direct idle", actorTerminalMutateDirectIdleV1},
		{"reserved", actorTerminalMutateReservedV1},
		{"result pointer", actorTerminalMutateResultPointerV1},
		{"target", actorTerminalMutateTargetV1},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			fixture := actorTerminalJoinFixtureV1(t, ActorTerminalResultReadyV1)
			test.mutate(
				&fixture.join,
				&fixture.completion,
				&fixture.target,
				&fixture.identity,
			)
			before := fixture.completion.Load()
			if _, err := ClaimActorTerminalTaskJoinV1(
				&fixture.join,
				&fixture.completion,
				&fixture.target,
				fixture.identity,
			); err == nil {
				t.Fatal("invalid cleanup identity was accepted")
			}
			if fixture.completion.Load() != before {
				t.Fatal("failed claim mutated the completion word")
			}
		})
	}
}

func TestActorTerminalJoinRejectsDriftAfterClearingWithoutRollbackV1(t *testing.T) {
	fixture := actorTerminalJoinFixtureV1(t, ActorTerminalResultReadyV1)
	lease, err := ClaimActorTerminalTaskJoinV1(
		&fixture.join, &fixture.completion, &fixture.target, fixture.identity,
	)
	if err != nil {
		t.Fatal(err)
	}
	fixture.join.ReservedZero[0] = 1
	before := fixture.completion.Load()
	if err := FinishActorTerminalTaskJoinV1(
		&fixture.join, &fixture.completion, &fixture.target, &lease,
	); err == nil {
		t.Fatal("reserved drift in CLEARING was accepted")
	}
	if fixture.completion.Load() != before || fixture.target == 0 {
		t.Fatal("failed CLEARING validation rolled back or cleared the target")
	}
	if wait := actorTerminalWaitStateForTestV1(
		t,
		fixture.completion.Load(),
	); wait != ActorTerminalWaitClearingV1 {
		t.Fatal("failed CLEARING validation did not remain terminal")
	}
}

func TestActorTerminalJoinLeaseCannotRetargetV1(t *testing.T) {
	fixture := actorTerminalJoinFixtureV1(t, ActorTerminalResultReadyV1)
	lease, err := ClaimActorTerminalTaskJoinV1(
		&fixture.join, &fixture.completion, &fixture.target, fixture.identity,
	)
	if err != nil {
		t.Fatal(err)
	}
	otherTarget := fixture.target
	before := fixture.completion.Load()
	if err := FinishActorTerminalTaskJoinV1(
		&fixture.join,
		&fixture.completion,
		&otherTarget,
		&lease,
	); err == nil {
		t.Fatal("cleanup lease was redirected to another target")
	}
	if fixture.completion.Load() != before || otherTarget != fixture.target ||
		ActorTerminalTaskJoinPayloadZeroV1(&fixture.join) {
		t.Fatal("retargeted cleanup mutated terminal state")
	}
}

func TestActorSidecarTeardownIsSingleOwnerAndSingleUseV1(t *testing.T) {
	var control ActorSidecarTeardownControlV1
	digest := [32]byte{1, 2, 3}
	const base = uint64(0x400000)
	if err := PrepareActorSidecarTeardownV1(&control, 1, base, 9, digest); err != nil {
		t.Fatalf("prepare sidecar: %v", err)
	}
	if err := PrepareActorSidecarTeardownV1(&control, 1, base, 9, digest); err == nil {
		t.Fatal("sidecar scratch was prepared twice")
	}
	unmapCalls := 0
	if err := UnmapActorSidecarV1(&control, 1, func(gotBase, gotExtent uint64) error {
		unmapCalls++
		if gotBase != base || gotExtent != ActorTerminalSidecarExtentV1 {
			t.Fatalf("unmap tuple = (%#x,%d)", gotBase, gotExtent)
		}
		return nil
	}); err != nil {
		t.Fatalf("unmap sidecar: %v", err)
	}
	if ActorTerminalSidecarReadableV1(&control) {
		t.Fatal("post-unmap access was permitted")
	}
	if err := UnmapActorSidecarV1(&control, 1, func(uint64, uint64) error {
		unmapCalls++
		return nil
	}); err == nil {
		t.Fatal("double unmap was accepted")
	}
	if unmapCalls != 1 {
		t.Fatalf("raw munmap calls = %d, want 1", unmapCalls)
	}
	if err := FinalizeActorSidecarReceiptV1(&control, 1, true); err != nil {
		t.Fatalf("finalize receipt: %v", err)
	}
	if err := ReleaseActorSidecarChargeV1(&control, 1); err != nil {
		t.Fatalf("release charge: %v", err)
	}
	if !ActorTerminalSidecarGroupPublishableV1(&control) {
		t.Fatal("group did not become publishable after exact charge release")
	}
	if err := ReleaseActorSidecarChargeV1(&control, 1); err == nil {
		t.Fatal("sidecar charge was released twice")
	}
}

func TestActorSidecarUnmapFailureCannotRetryOrLeakChargeV1(t *testing.T) {
	var control ActorSidecarTeardownControlV1
	digest := [32]byte{1}
	if err := PrepareActorSidecarTeardownV1(&control, 1, 0x800000, 7, digest); err != nil {
		t.Fatal(err)
	}
	calls := 0
	failed := errors.New("munmap failed")
	if err := UnmapActorSidecarV1(&control, 1, func(uint64, uint64) error {
		calls++
		return failed
	}); !errors.Is(err, failed) {
		t.Fatalf("unmap error = %v, want %v", err, failed)
	}
	if err := UnmapActorSidecarV1(&control, 1, func(uint64, uint64) error {
		calls++
		return nil
	}); err == nil {
		t.Fatal("failed raw munmap was retried")
	}
	if calls != 1 {
		t.Fatalf("raw munmap calls = %d, want 1", calls)
	}
	if err := FinalizeActorSidecarReceiptV1(&control, 1, true); err == nil {
		t.Fatal("receipt finalized after raw munmap failure")
	}
	if ActorTerminalSidecarGroupPublishableV1(&control) {
		t.Fatal("group became publishable after raw munmap failure")
	}
}

func TestActorTerminalArithmeticCapsGovernorAndEvidenceV1(t *testing.T) {
	profile := CanonicalActorTerminalResourceProfileV1()
	if err := ValidateActorTerminalResourceProfileV1(profile); err != nil {
		t.Fatalf("canonical resource profile: %v", err)
	}
	for _, bytes := range []uint64{
		ActorTerminalPromotionBinaryPayloadMaxV1 - 1,
		ActorTerminalPromotionBinaryPayloadMaxV1,
	} {
		if err := ValidateActorTerminalPayloadBytesV1(bytes); err != nil {
			t.Fatalf("payload %d: %v", bytes, err)
		}
	}
	if err := ValidateActorTerminalPayloadBytesV1(
		ActorTerminalPromotionBinaryPayloadMaxV1 + 1,
	); err == nil {
		t.Fatal("cap-plus-one payload was accepted")
	}
	if err := ValidateActorTerminalDevelopmentEvidenceV1(0x15, 0x1f, false); err != nil {
		t.Fatalf("development evidence: %v", err)
	}
	for _, invalid := range []struct {
		actual    uint32
		synthetic uint32
		promotion bool
	}{
		{0x1f, 0x1f, false},
		{0x15, 0x1f, true},
		{0x15, 0x15, false},
	} {
		if err := ValidateActorTerminalDevelopmentEvidenceV1(
			invalid.actual,
			invalid.synthetic,
			invalid.promotion,
		); err == nil {
			t.Fatalf("invalid evidence boundary accepted: %#v", invalid)
		}
	}
}

func TestActorTerminalArithmeticRejectsOffsettingComponentDriftV1(t *testing.T) {
	tests := []struct {
		name   string
		mutate func(*ActorTerminalResourceProfileV1)
	}{
		{"raw frozen", func(p *ActorTerminalResourceProfileV1) {
			p.RawFrozenBytes++
			p.SupplementalBytes--
		}},
		{"census", func(p *ActorTerminalResourceProfileV1) {
			p.CensusBytes -= 128
			p.SupplementalBytes += 128
		}},
		{"inventory rows", func(p *ActorTerminalResourceProfileV1) {
			p.InventoryEntries--
			p.RuntimeReceipts++
		}},
		{"governor", func(p *ActorTerminalResourceProfileV1) {
			p.ActorRuntimeRootBytes++
			p.StateTaskChargeBytes--
		}},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			profile := CanonicalActorTerminalResourceProfileV1()
			test.mutate(&profile)
			if err := ValidateActorTerminalResourceProfileV1(profile); err == nil {
				t.Fatal("offsetting resource drift was accepted")
			}
		})
	}
}

type actorTerminalJoinMutationV1 func(
	*ActorTerminalTaskJoinV1,
	*atomic.Uint64,
	*uint64,
	*ActorTerminalTaskJoinIdentityV1,
)

func actorTerminalMutateZeroGenerationV1(
	join *ActorTerminalTaskJoinV1,
	_ *atomic.Uint64,
	_ *uint64,
	_ *ActorTerminalTaskJoinIdentityV1,
) {
	join.JoinGeneration.Store(0)
}

func actorTerminalMutateGenerationDriftV1(
	join *ActorTerminalTaskJoinV1,
	_ *atomic.Uint64,
	_ *uint64,
	identity *ActorTerminalTaskJoinIdentityV1,
) {
	join.JoinGeneration.Store(math.MaxUint64)
	identity.JoinGeneration = math.MaxUint64 - 1
}

func actorTerminalMutateTaskGenerationV1(
	_ *ActorTerminalTaskJoinV1,
	_ *atomic.Uint64,
	_ *uint64,
	identity *ActorTerminalTaskJoinIdentityV1,
) {
	identity.TaskGeneration++
}

func actorTerminalMutateEpochV1(
	_ *ActorTerminalTaskJoinV1,
	completion *atomic.Uint64,
	_ *uint64,
	identity *ActorTerminalTaskJoinIdentityV1,
) {
	word, _ := EncodeActorTerminalCompletionWordV1(
		ActorTerminalResultReadyV1,
		ActorTerminalWaitNotifiedV1,
		identity.CompletionEpoch+1,
	)
	completion.Store(word)
}

func actorTerminalMutateWaitStateV1(
	_ *ActorTerminalTaskJoinV1,
	completion *atomic.Uint64,
	_ *uint64,
	identity *ActorTerminalTaskJoinIdentityV1,
) {
	word, _ := EncodeActorTerminalCompletionWordV1(
		ActorTerminalResultReadyV1,
		ActorTerminalWaitParkedV1,
		identity.CompletionEpoch,
	)
	completion.Store(word)
}

func actorTerminalMutateDirectIdleV1(
	_ *ActorTerminalTaskJoinV1,
	completion *atomic.Uint64,
	_ *uint64,
	identity *ActorTerminalTaskJoinIdentityV1,
) {
	word, _ := EncodeActorTerminalCompletionWordV1(
		ActorTerminalResultReadyV1,
		ActorTerminalWaitIdleV1,
		identity.CompletionEpoch,
	)
	completion.Store(word)
}

func actorTerminalMutateReservedV1(
	join *ActorTerminalTaskJoinV1,
	_ *atomic.Uint64,
	_ *uint64,
	_ *ActorTerminalTaskJoinIdentityV1,
) {
	join.ReservedZero[0] = 1
}

func actorTerminalMutateResultPointerV1(
	join *ActorTerminalTaskJoinV1,
	_ *atomic.Uint64,
	_ *uint64,
	_ *ActorTerminalTaskJoinIdentityV1,
) {
	join.ResultPtr++
}

func actorTerminalMutateTargetV1(
	_ *ActorTerminalTaskJoinV1,
	_ *atomic.Uint64,
	target *uint64,
	_ *ActorTerminalTaskJoinIdentityV1,
) {
	*target = 0
}

type actorTerminalJoinFixtureStateV1 struct {
	join       ActorTerminalTaskJoinV1
	completion atomic.Uint64
	target     uint64
	identity   ActorTerminalTaskJoinIdentityV1
}

func actorTerminalJoinFixtureV1(
	t *testing.T,
	result ActorTerminalResultStateV1,
) *actorTerminalJoinFixtureStateV1 {
	t.Helper()
	fixture := &actorTerminalJoinFixtureStateV1{}
	fixture.join.TaskSlotPtr = 0x1000
	fixture.join.TaskGeneration = 11
	fixture.join.CompletionEpoch = 17
	fixture.join.DeadlineNS = 23
	fixture.join.OwnerActorSlotPtr = 0x2000
	fixture.join.OwnerActorGeneration = 29
	fixture.join.OwnerWorkerHandle = 31
	fixture.join.ResultPtr = 0x3000
	fixture.join.ResultBytes = 37
	fixture.join.JoinGeneration.Store(5)
	word, err := EncodeActorTerminalCompletionWordV1(result, ActorTerminalWaitNotifiedV1, 17)
	if err != nil {
		t.Fatal(err)
	}
	fixture.completion.Store(word)
	fixture.target = 41
	fixture.identity = ActorTerminalTaskJoinIdentityV1{
		JoinGeneration:       5,
		TaskSlotPtr:          0x1000,
		TaskGeneration:       11,
		CompletionEpoch:      17,
		DeadlineNS:           23,
		OwnerActorSlotPtr:    0x2000,
		OwnerActorGeneration: 29,
		OwnerWorkerHandle:    31,
		ResultPtr:            0x3000,
		ResultBytes:          37,
		TargetValue:          41,
	}
	return fixture
}

func actorTerminalWaitStateForTestV1(t *testing.T, word uint64) ActorTerminalWaitStateV1 {
	t.Helper()
	_, wait, _, ok := DecodeActorTerminalCompletionWordV1(word)
	if !ok {
		t.Fatalf("invalid completion word %#x", word)
	}
	return wait
}
