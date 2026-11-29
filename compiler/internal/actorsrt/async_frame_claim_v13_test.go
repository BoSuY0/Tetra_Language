package actorsrt

import (
	"testing"

	"tetra_language/compiler/internal/runtimeabi"
)

// These tests cover the claim transitions that the P2 async audit listed
// without a test. Faults are injected through package-internal verifiers: a
// verifier runs while the claim cell holds the claimed state, so it can
// observe that state and overwrite it to model a lost compare-and-swap.

type asyncFrameClaimSpyV13 struct {
	cleanups int
	releases int
}

func (spy *asyncFrameClaimSpyV13) cleanup(
	uint32,
	runtimeabi.AsyncFrameNativeOperationV3,
) runtimeabi.AsyncFrameNativeStatusV3 {
	spy.cleanups++
	return runtimeabi.AsyncFrameNativeOKV3
}

func (spy *asyncFrameClaimSpyV13) release(
	AsyncFrameClaimIdentityV3,
	runtimeabi.MemoryDomainBindingV1,
) runtimeabi.AsyncFrameNativeStatusV3 {
	spy.releases++
	return runtimeabi.AsyncFrameNativeOKV3
}

// asyncFrameFaultVerifierV13 checks that the cell holds want while authority
// runs, optionally overwrites the state with interloper, and returns status.
func asyncFrameFaultVerifierV13(
	t *testing.T,
	claim *AsyncFrameClaimV3,
	want runtimeabi.AsyncFrameNativeStateV3,
	wantReaders uint32,
	interloper *runtimeabi.AsyncFrameNativeStateV3,
	status runtimeabi.AsyncFrameNativeStatusV3,
	calls *int,
) AsyncFrameTaskPairVerifierV3 {
	t.Helper()
	return func(
		AsyncFrameClaimIdentityV3,
		runtimeabi.MemoryDomainBindingV1,
	) runtimeabi.AsyncFrameNativeStatusV3 {
		*calls++
		state, readers := runtimeabi.UnpackAsyncFrameNativeStateV3(claim.state.Load())
		if state != want || readers != wantReaders {
			t.Errorf("verifier saw state=%d readers=%d, want %d/%d",
				state, readers, want, wantReaders)
		}
		if interloper != nil {
			claim.state.Store(runtimeabi.PackAsyncFrameNativeStateV3(*interloper, 0))
		}
		return status
	}
}

func asyncFrameStatePtrV13(
	state runtimeabi.AsyncFrameNativeStateV3,
) *runtimeabi.AsyncFrameNativeStateV3 {
	return &state
}

func requireAsyncFrameSnapshotV13(
	t *testing.T,
	claim *AsyncFrameClaimV3,
	state runtimeabi.AsyncFrameNativeStateV3,
	readers uint32,
	last runtimeabi.AsyncFrameNativeStatusV3,
	liveEntries int,
) {
	t.Helper()
	snapshot := claim.SnapshotV3()
	if snapshot.State != state || snapshot.Readers != readers || snapshot.LastStatus != last {
		t.Fatalf("snapshot = state %d readers %d last %d, want %d/%d/%d",
			snapshot.State, snapshot.Readers, snapshot.LastStatus, state, readers, last)
	}
	live := 0
	for _, entry := range snapshot.Entries {
		if entry.Live {
			live++
		}
	}
	if live != liveEntries {
		t.Fatalf("live entries = %d, want %d", live, liveEntries)
	}
}

// requirePoisonedRefusesClaimsV13 tries every claim entry point on a poisoned
// cell. None may succeed, run authority, clean an entry, release the frame or
// move the cell out of Poisoned.
func requirePoisonedRefusesClaimsV13(
	t *testing.T,
	claim *AsyncFrameClaimV3,
	identity AsyncFrameClaimIdentityV3,
	pair runtimeabi.MemoryDomainBindingV1,
	lease *AsyncFrameResumeLeaseV3,
	liveEntries int,
) {
	t.Helper()
	before := claim.SnapshotV3()
	if before.State != runtimeabi.AsyncFrameNativePoisonedV3 || before.Readers != 0 {
		t.Fatalf("cell is not poisoned: %#v", before)
	}
	spy := &asyncFrameClaimSpyV13{}
	calls := 0
	verify := func(
		AsyncFrameClaimIdentityV3,
		runtimeabi.MemoryDomainBindingV1,
	) runtimeabi.AsyncFrameNativeStatusV3 {
		calls++
		return runtimeabi.AsyncFrameNativeOKV3
	}
	entries := make([]AsyncFrameClaimEntryV3, len(before.Entries))
	for index := range entries {
		entries[index] = AsyncFrameClaimEntryV3{
			Live: true, Value: uint64(0x700000 + index*16),
			AllocationToken: uint64(index + 51), DescriptorTag: uint64(index + 61),
		}
	}
	if got := claim.SuspendV3(identity, entries, pair, verify); got ==
		runtimeabi.AsyncFrameNativeOKV3 {
		t.Fatal("poisoned cell accepted suspend")
	}
	if got, status := claim.ResumeV3(identity.FrameGeneration, pair, verify); got != nil ||
		status != runtimeabi.AsyncFrameNativeInvalidStateV3 {
		t.Fatalf("poisoned resume = %#v/%d", got, status)
	}
	if status := claim.CancelV3(
		identity.FrameGeneration, pair, verify, spy.cleanup, spy.release,
	); status != runtimeabi.AsyncFrameNativeInvalidStateV3 {
		t.Fatalf("poisoned cancel = %d", status)
	}
	if lease != nil {
		if status := claim.FailV3(
			lease, pair, verify, spy.cleanup, spy.release,
		); status != runtimeabi.AsyncFrameNativeInvalidStateV3 {
			t.Fatalf("poisoned fail = %d", status)
		}
		if status := claim.DestroyV3(
			lease, pair, verify, spy.cleanup, spy.release,
		); status != runtimeabi.AsyncFrameNativeInvalidStateV3 {
			t.Fatalf("poisoned destroy = %d", status)
		}
	}
	if calls != 0 || spy.cleanups != 0 || spy.releases != 0 {
		t.Fatalf("poisoned cell ran authority=%d cleanups=%d releases=%d",
			calls, spy.cleanups, spy.releases)
	}
	requireAsyncFrameSnapshotV13(
		t, claim, runtimeabi.AsyncFrameNativePoisonedV3, 0, before.LastStatus, liveEntries,
	)
}

func TestAsyncFrameClaimV13ResumeRollbackCASFailurePoisons(t *testing.T) {
	claim, identity, pair := asyncFrameClaimFixtureV3(t, 2)
	calls := 0
	verify := asyncFrameFaultVerifierV13(
		t, claim, runtimeabi.AsyncFrameNativeResumeClaimedV3, 1,
		asyncFrameStatePtrV13(runtimeabi.AsyncFrameNativeCancelClaimedV3),
		runtimeabi.AsyncFrameNativeIdentityMismatchV3, &calls,
	)
	lease, status := claim.ResumeV3(identity.FrameGeneration, pair, verify)
	if lease != nil || status != runtimeabi.AsyncFrameNativeRollbackFailedV3 || calls != 1 {
		t.Fatalf("resume rollback fault = %#v/%d calls=%d", lease, status, calls)
	}
	requireAsyncFrameSnapshotV13(
		t, claim, runtimeabi.AsyncFrameNativePoisonedV3, 0,
		runtimeabi.AsyncFrameNativeRollbackFailedV3, 2,
	)
	requirePoisonedRefusesClaimsV13(t, claim, identity, pair, nil, 2)
}

func TestAsyncFrameClaimV13ResumeRunningCommitCASFailurePoisons(t *testing.T) {
	claim, identity, pair := asyncFrameClaimFixtureV3(t, 2)
	calls := 0
	verify := asyncFrameFaultVerifierV13(
		t, claim, runtimeabi.AsyncFrameNativeResumeClaimedV3, 1,
		asyncFrameStatePtrV13(runtimeabi.AsyncFrameNativeSuspendedV3),
		runtimeabi.AsyncFrameNativeOKV3, &calls,
	)
	lease, status := claim.ResumeV3(identity.FrameGeneration, pair, verify)
	if lease != nil || status != runtimeabi.AsyncFrameNativeRollbackFailedV3 || calls != 1 {
		t.Fatalf("resume commit fault = %#v/%d calls=%d", lease, status, calls)
	}
	requireAsyncFrameSnapshotV13(
		t, claim, runtimeabi.AsyncFrameNativePoisonedV3, 0,
		runtimeabi.AsyncFrameNativeRollbackFailedV3, 2,
	)
	requirePoisonedRefusesClaimsV13(t, claim, identity, pair, nil, 2)
}

func TestAsyncFrameClaimV13CancelAuthorityRefusalRollsBack(t *testing.T) {
	claim, identity, pair := asyncFrameClaimFixtureV3(t, 2)
	spy := &asyncFrameClaimSpyV13{}
	calls := 0
	refuse := asyncFrameFaultVerifierV13(
		t, claim, runtimeabi.AsyncFrameNativeCancelClaimedV3, 0, nil,
		runtimeabi.AsyncFrameNativeIdentityMismatchV3, &calls,
	)
	status := claim.CancelV3(identity.FrameGeneration, pair, refuse, spy.cleanup, spy.release)
	if status != runtimeabi.AsyncFrameNativeIdentityMismatchV3 || calls != 1 ||
		spy.cleanups != 0 || spy.releases != 0 {
		t.Fatalf("refused cancel = %d calls=%d cleanups=%d releases=%d",
			status, calls, spy.cleanups, spy.releases)
	}
	requireAsyncFrameSnapshotV13(
		t, claim, runtimeabi.AsyncFrameNativeSuspendedV3, 0,
		runtimeabi.AsyncFrameNativeIdentityMismatchV3, 2,
	)
	status = claim.CancelV3(
		identity.FrameGeneration, pair, asyncFrameClaimVerifierV3(identity, pair),
		spy.cleanup, spy.release,
	)
	if status != runtimeabi.AsyncFrameNativeOKV3 || spy.cleanups != 2 || spy.releases != 1 {
		t.Fatalf("cancel retry = %d cleanups=%d releases=%d",
			status, spy.cleanups, spy.releases)
	}
	requireAsyncFrameSnapshotV13(
		t, claim, runtimeabi.AsyncFrameNativeReleasedV3, 0, runtimeabi.AsyncFrameNativeOKV3, 0,
	)
	if lease, got := claim.ResumeV3(
		identity.FrameGeneration, pair, asyncFrameClaimVerifierV3(identity, pair),
	); lease != nil || got != runtimeabi.AsyncFrameNativeInvalidStateV3 {
		t.Fatalf("resume after release = %#v/%d", lease, got)
	}
}

func TestAsyncFrameClaimV13CancelRollbackCASFailurePoisons(t *testing.T) {
	claim, identity, pair := asyncFrameClaimFixtureV3(t, 2)
	spy := &asyncFrameClaimSpyV13{}
	calls := 0
	verify := asyncFrameFaultVerifierV13(
		t, claim, runtimeabi.AsyncFrameNativeCancelClaimedV3, 0,
		asyncFrameStatePtrV13(runtimeabi.AsyncFrameNativeResumeClaimedV3),
		runtimeabi.AsyncFrameNativeIdentityMismatchV3, &calls,
	)
	status := claim.CancelV3(identity.FrameGeneration, pair, verify, spy.cleanup, spy.release)
	if status != runtimeabi.AsyncFrameNativeRollbackFailedV3 || calls != 1 ||
		spy.cleanups != 0 || spy.releases != 0 {
		t.Fatalf("cancel rollback fault = %d calls=%d cleanups=%d releases=%d",
			status, calls, spy.cleanups, spy.releases)
	}
	requireAsyncFrameSnapshotV13(
		t, claim, runtimeabi.AsyncFrameNativePoisonedV3, 0,
		runtimeabi.AsyncFrameNativeRollbackFailedV3, 2,
	)
	requirePoisonedRefusesClaimsV13(t, claim, identity, pair, nil, 2)
}

type asyncFrameTerminalV13 struct {
	name    string
	claimed runtimeabi.AsyncFrameNativeStateV3
	finish  func(
		*AsyncFrameClaimV3,
		*AsyncFrameResumeLeaseV3,
		runtimeabi.MemoryDomainBindingV1,
		AsyncFrameTaskPairVerifierV3,
		AsyncFrameCleanupEntryV3,
		AsyncFrameReleaseV3,
	) runtimeabi.AsyncFrameNativeStatusV3
}

func asyncFrameTerminalsV13() []asyncFrameTerminalV13 {
	return []asyncFrameTerminalV13{
		{"fail", runtimeabi.AsyncFrameNativeFailClaimedV3, (*AsyncFrameClaimV3).FailV3},
		{"destroy", runtimeabi.AsyncFrameNativeDestroyClaimedV3, (*AsyncFrameClaimV3).DestroyV3},
	}
}

func asyncFrameRunningClaimV13(t *testing.T) (
	*AsyncFrameClaimV3,
	AsyncFrameClaimIdentityV3,
	runtimeabi.MemoryDomainBindingV1,
	*AsyncFrameResumeLeaseV3,
) {
	t.Helper()
	claim, identity, pair := asyncFrameClaimFixtureV3(t, 2)
	lease, status := claim.ResumeV3(
		identity.FrameGeneration, pair, asyncFrameClaimVerifierV3(identity, pair),
	)
	if lease == nil || status != runtimeabi.AsyncFrameNativeOKV3 {
		t.Fatalf("resume = %#v/%d", lease, status)
	}
	return claim, identity, pair, lease
}

func TestAsyncFrameClaimV13TerminalAuthorityRefusalKeepsRunning(t *testing.T) {
	for _, terminal := range asyncFrameTerminalsV13() {
		t.Run(terminal.name, func(t *testing.T) {
			claim, identity, pair, lease := asyncFrameRunningClaimV13(t)
			spy := &asyncFrameClaimSpyV13{}
			calls := 0
			refuse := asyncFrameFaultVerifierV13(
				t, claim, terminal.claimed, 0, nil,
				runtimeabi.AsyncFrameNativeIdentityMismatchV3, &calls,
			)
			status := terminal.finish(claim, lease, pair, refuse, spy.cleanup, spy.release)
			if status != runtimeabi.AsyncFrameNativeIdentityMismatchV3 || calls != 1 ||
				spy.cleanups != 0 || spy.releases != 0 || lease.consumed.Load() {
				t.Fatalf("refused %s = %d calls=%d cleanups=%d releases=%d consumed=%t",
					terminal.name, status, calls, spy.cleanups, spy.releases,
					lease.consumed.Load())
			}
			requireAsyncFrameSnapshotV13(
				t, claim, runtimeabi.AsyncFrameNativeRunningV3, 1,
				runtimeabi.AsyncFrameNativeIdentityMismatchV3, 2,
			)
			status = terminal.finish(
				claim, lease, pair, asyncFrameClaimVerifierV3(identity, pair),
				spy.cleanup, spy.release,
			)
			if status != runtimeabi.AsyncFrameNativeOKV3 || spy.cleanups != 2 ||
				spy.releases != 1 || !lease.consumed.Load() {
				t.Fatalf("%s retry = %d cleanups=%d releases=%d consumed=%t",
					terminal.name, status, spy.cleanups, spy.releases,
					lease.consumed.Load())
			}
			requireAsyncFrameSnapshotV13(
				t, claim, runtimeabi.AsyncFrameNativeReleasedV3, 0,
				runtimeabi.AsyncFrameNativeOKV3, 0,
			)
			status = terminal.finish(
				claim, lease, pair, asyncFrameClaimVerifierV3(identity, pair),
				spy.cleanup, spy.release,
			)
			if status != runtimeabi.AsyncFrameNativeInvalidArgumentV3 || spy.releases != 1 {
				t.Fatalf("%s after release = %d releases=%d",
					terminal.name, status, spy.releases)
			}
		})
	}
}

func TestAsyncFrameClaimV13TerminalRollbackCASFailurePoisons(t *testing.T) {
	for _, terminal := range asyncFrameTerminalsV13() {
		t.Run(terminal.name, func(t *testing.T) {
			claim, identity, pair, lease := asyncFrameRunningClaimV13(t)
			spy := &asyncFrameClaimSpyV13{}
			calls := 0
			verify := asyncFrameFaultVerifierV13(
				t, claim, terminal.claimed, 0,
				asyncFrameStatePtrV13(runtimeabi.AsyncFrameNativeFinalizingV3),
				runtimeabi.AsyncFrameNativeIdentityMismatchV3, &calls,
			)
			status := terminal.finish(claim, lease, pair, verify, spy.cleanup, spy.release)
			if status != runtimeabi.AsyncFrameNativeRollbackFailedV3 || calls != 1 ||
				spy.cleanups != 0 || spy.releases != 0 {
				t.Fatalf("%s rollback fault = %d calls=%d cleanups=%d releases=%d",
					terminal.name, status, calls, spy.cleanups, spy.releases)
			}
			// The lease object survives, but the poisoned cell refuses it below:
			// the reader count is zero and no Running state is left to claim.
			requireAsyncFrameSnapshotV13(
				t, claim, runtimeabi.AsyncFrameNativePoisonedV3, 0,
				runtimeabi.AsyncFrameNativeRollbackFailedV3, 2,
			)
			requirePoisonedRefusesClaimsV13(t, claim, identity, pair, lease, 2)
		})
	}
}
