package actorsrt

import (
	"crypto/sha256"
	"reflect"
	"sync"
	"testing"
	"tetra_language/compiler/runtime/runtimeabi"
	"time"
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

func TestAsyncFrameClaimV3StaleAndDoubleClaimFailClosed(t *testing.T) {
	claim, identity, pair := asyncFrameClaimFixtureV3(t, 2)
	verify := asyncFrameClaimVerifierV3(identity, pair)
	staleLease, staleStatus := claim.ResumeV3(identity.FrameGeneration+1, pair, verify)
	if staleLease != nil || staleStatus != runtimeabi.AsyncFrameNativeStaleLeaseV3 {
		t.Fatalf("stale resume = %#v/%d", staleLease, staleStatus)
	}
	lease, status := claim.ResumeV3(identity.FrameGeneration, pair, verify)
	if status != runtimeabi.AsyncFrameNativeOKV3 || lease == nil {
		t.Fatalf("first resume = %#v/%d", lease, status)
	}
	second, secondStatus := claim.ResumeV3(identity.FrameGeneration, pair, verify)
	if second != nil || secondStatus != runtimeabi.AsyncFrameNativeInvalidStateV3 {
		t.Fatalf("double resume = %#v/%d", second, secondStatus)
	}
	snapshot := claim.SnapshotV3()
	if snapshot.State != runtimeabi.AsyncFrameNativeRunningV3 || snapshot.Readers != 1 {
		t.Fatalf("running snapshot = %#v", snapshot)
	}
}

func TestAsyncFrameClaimV3ResumeCancelRaceHasOneWinner(t *testing.T) {
	claim, identity, pair := asyncFrameClaimFixtureV3(t, 1)
	verify := asyncFrameClaimVerifierV3(identity, pair)
	start := make(chan struct{})
	var wait sync.WaitGroup
	wait.Add(2)
	statuses := make(chan runtimeabi.AsyncFrameNativeStatusV3, 2)
	var lease *AsyncFrameResumeLeaseV3
	var leaseMu sync.Mutex
	go func() {
		defer wait.Done()
		<-start
		got, status := claim.ResumeV3(identity.FrameGeneration, pair, verify)
		leaseMu.Lock()
		lease = got
		leaseMu.Unlock()
		statuses <- status
	}()
	go func() {
		defer wait.Done()
		<-start
		cleanup := func(
			uint32,
			runtimeabi.AsyncFrameNativeOperationV3,
		) runtimeabi.AsyncFrameNativeStatusV3 {
			return runtimeabi.AsyncFrameNativeOKV3
		}
		release := func(
			AsyncFrameClaimIdentityV3,
			runtimeabi.MemoryDomainBindingV1,
		) runtimeabi.AsyncFrameNativeStatusV3 {
			return runtimeabi.AsyncFrameNativeOKV3
		}
		statuses <- claim.CancelV3(
			identity.FrameGeneration,
			pair,
			verify,
			cleanup,
			release,
		)
	}()
	close(start)
	wait.Wait()
	close(statuses)
	ok, refused := 0, 0
	for status := range statuses {
		if status == runtimeabi.AsyncFrameNativeOKV3 {
			ok++
		} else if status == runtimeabi.AsyncFrameNativeInvalidStateV3 {
			refused++
		}
	}
	if ok != 1 || refused != 1 {
		t.Fatalf("race statuses: success=%d refused=%d", ok, refused)
	}
	leaseMu.Lock()
	gotLease := lease
	leaseMu.Unlock()
	snapshot := claim.SnapshotV3()
	if gotLease == nil && snapshot.State != runtimeabi.AsyncFrameNativeReleasedV3 {
		t.Fatalf("cancellation winner left state %#v", snapshot)
	}
	if gotLease != nil && (snapshot.State != runtimeabi.AsyncFrameNativeRunningV3 ||
		snapshot.Readers != 1) {
		t.Fatalf("resume winner left state %#v", snapshot)
	}
}

func TestAsyncFrameClaimV3AuthorityFailureRollsBack(t *testing.T) {
	claim, identity, pair := asyncFrameClaimFixtureV3(t, 1)
	refuse := func(
		AsyncFrameClaimIdentityV3,
		runtimeabi.MemoryDomainBindingV1,
	) runtimeabi.AsyncFrameNativeStatusV3 {
		return runtimeabi.AsyncFrameNativeIdentityMismatchV3
	}
	refusedLease, refusedStatus := claim.ResumeV3(identity.FrameGeneration, pair, refuse)
	if refusedLease != nil || refusedStatus != runtimeabi.AsyncFrameNativeIdentityMismatchV3 {
		t.Fatalf("refused resume = %#v/%d", refusedLease, refusedStatus)
	}
	snapshot := claim.SnapshotV3()
	if snapshot.State != runtimeabi.AsyncFrameNativeSuspendedV3 || snapshot.Readers != 0 {
		t.Fatalf("resume rollback = %#v", snapshot)
	}
	if lease, status := claim.ResumeV3(
		identity.FrameGeneration,
		pair,
		asyncFrameClaimVerifierV3(identity, pair),
	); lease == nil || status != runtimeabi.AsyncFrameNativeOKV3 {
		t.Fatalf("resume after rollback = %#v/%d", lease, status)
	}
}

func TestAsyncFrameClaimV3SuspendAuthorityFailureLeavesVirgin(t *testing.T) {
	template, identity, pair := asyncFrameClaimFixtureV3(t, 1)
	claim, err := NewAsyncFrameClaimV3(template.contract)
	if err != nil {
		t.Fatal(err)
	}
	entries := template.SnapshotV3().Entries
	refuse := func(
		AsyncFrameClaimIdentityV3,
		runtimeabi.MemoryDomainBindingV1,
	) runtimeabi.AsyncFrameNativeStatusV3 {
		return runtimeabi.AsyncFrameNativeIdentityMismatchV3
	}
	status := claim.SuspendV3(identity, entries, pair, refuse)
	if status != runtimeabi.AsyncFrameNativeIdentityMismatchV3 {
		t.Fatalf("suspend authority status = %d", status)
	}
	snapshot := claim.SnapshotV3()
	if snapshot.State != runtimeabi.AsyncFrameNativeVirginV3 ||
		snapshot.Identity != (AsyncFrameClaimIdentityV3{}) || len(snapshot.Entries) != 0 {
		t.Fatalf("suspend authority failure changed claim = %#v", snapshot)
	}
	status = claim.SuspendV3(
		identity,
		entries,
		pair,
		asyncFrameClaimVerifierV3(identity, pair),
	)
	if status != runtimeabi.AsyncFrameNativeOKV3 {
		t.Fatalf("suspend after authority rollback = %d", status)
	}
}

func TestAsyncFrameClaimV3SuspendVerifierCanReenter(t *testing.T) {
	template, identity, pair := asyncFrameClaimFixtureV3(t, 1)
	claim, err := NewAsyncFrameClaimV3(template.contract)
	if err != nil {
		t.Fatal(err)
	}
	entries := template.SnapshotV3().Entries
	status := make(chan runtimeabi.AsyncFrameNativeStatusV3, 1)
	go func() {
		status <- claim.SuspendV3(
			identity,
			entries,
			pair,
			func(
				AsyncFrameClaimIdentityV3,
				runtimeabi.MemoryDomainBindingV1,
			) runtimeabi.AsyncFrameNativeStatusV3 {
				inner := claim.SuspendV3(
					identity,
					entries,
					pair,
					asyncFrameClaimVerifierV3(identity, pair),
				)
				if inner != runtimeabi.AsyncFrameNativeInvalidStateV3 {
					return runtimeabi.AsyncFrameNativeCorruptV3
				}
				return runtimeabi.AsyncFrameNativeOKV3
			},
		)
	}()
	select {
	case got := <-status:
		if got != runtimeabi.AsyncFrameNativeOKV3 {
			t.Fatalf("reentrant suspend verifier status = %d", got)
		}
	case <-time.After(time.Second):
		t.Fatal("reentrant suspend verifier deadlocked")
	}
}

func TestAsyncFrameClaimV3RejectsDeadEntryResidue(t *testing.T) {
	template, identity, pair := asyncFrameClaimFixtureV3(t, 1)
	claim, err := NewAsyncFrameClaimV3(template.contract)
	if err != nil {
		t.Fatal(err)
	}
	status := claim.SuspendV3(
		identity,
		[]AsyncFrameClaimEntryV3{{Value: 1}},
		pair,
		asyncFrameClaimVerifierV3(identity, pair),
	)
	if status != runtimeabi.AsyncFrameNativeInvalidArgumentV3 {
		t.Fatalf("dead entry residue status = %d", status)
	}
	snapshot := claim.SnapshotV3()
	if snapshot.State != runtimeabi.AsyncFrameNativeVirginV3 {
		t.Fatalf("dead entry residue changed claim = %#v", snapshot)
	}
}

func TestAsyncFrameClaimV3CleansReverseAndReleasesFrameLast(t *testing.T) {
	claim, identity, pair := asyncFrameClaimFixtureV3(t, 3)
	lease, status := claim.ResumeV3(
		identity.FrameGeneration,
		pair,
		asyncFrameClaimVerifierV3(identity, pair),
	)
	if status != runtimeabi.AsyncFrameNativeOKV3 {
		t.Fatal(status)
	}
	var order []string
	cleanup := func(
		index uint32,
		operation runtimeabi.AsyncFrameNativeOperationV3,
	) runtimeabi.AsyncFrameNativeStatusV3 {
		if operation != runtimeabi.AsyncFrameNativeOperationDestroyV3 {
			t.Fatal("cleanup operation changed")
		}
		snapshot := claim.SnapshotV3()
		if snapshot.State != runtimeabi.AsyncFrameNativeFinalizingV3 ||
			snapshot.Readers != 0 {
			t.Fatalf("cleanup reader exclusion = %#v", snapshot)
		}
		order = append(order, string(rune('0'+index)))
		return runtimeabi.AsyncFrameNativeOKV3
	}
	release := func(
		got AsyncFrameClaimIdentityV3,
		gotPair runtimeabi.MemoryDomainBindingV1,
	) runtimeabi.AsyncFrameNativeStatusV3 {
		if got != identity || gotPair != pair {
			t.Fatal("frame release identity changed")
		}
		snapshot := claim.SnapshotV3()
		if snapshot.State != runtimeabi.AsyncFrameNativeFinalizingV3 {
			t.Fatalf("frame released before callback = %#v", snapshot)
		}
		order = append(order, "frame")
		return runtimeabi.AsyncFrameNativeOKV3
	}
	status = claim.DestroyV3(
		lease,
		pair,
		asyncFrameClaimVerifierV3(identity, pair),
		cleanup,
		release,
	)
	if status != runtimeabi.AsyncFrameNativeOKV3 ||
		!reflect.DeepEqual(order, []string{"2", "1", "0", "frame"}) {
		t.Fatalf("terminal order = %v, status=%d", order, status)
	}
	snapshot := claim.SnapshotV3()
	if snapshot.State != runtimeabi.AsyncFrameNativeReleasedV3 || snapshot.Readers != 0 {
		t.Fatalf("released snapshot = %#v", snapshot)
	}
	for index, entry := range snapshot.Entries {
		if entry != (AsyncFrameClaimEntryV3{}) {
			t.Fatalf("released entry %d retained identity = %#v", index, entry)
		}
	}
	if status := claim.DestroyV3(
		lease,
		pair,
		asyncFrameClaimVerifierV3(identity, pair),
		nil,
		nil,
	); status == runtimeabi.AsyncFrameNativeOKV3 {
		t.Fatal("consumed terminal lease was reused")
	}
}

func TestAsyncFrameClaimV3CleanupFailureDoesNotReleaseFrame(t *testing.T) {
	claim, identity, pair := asyncFrameClaimFixtureV3(t, 2)
	lease, status := claim.ResumeV3(
		identity.FrameGeneration,
		pair,
		asyncFrameClaimVerifierV3(identity, pair),
	)
	if status != runtimeabi.AsyncFrameNativeOKV3 {
		t.Fatal(status)
	}
	releases := 0
	release := func(
		AsyncFrameClaimIdentityV3,
		runtimeabi.MemoryDomainBindingV1,
	) runtimeabi.AsyncFrameNativeStatusV3 {
		releases++
		return runtimeabi.AsyncFrameNativeOKV3
	}
	status = claim.FailV3(
		lease,
		pair,
		asyncFrameClaimVerifierV3(identity, pair),
		func(uint32, runtimeabi.AsyncFrameNativeOperationV3) runtimeabi.AsyncFrameNativeStatusV3 {
			return runtimeabi.AsyncFrameNativeCorruptV3
		},
		release,
	)
	if status != runtimeabi.AsyncFrameNativeCorruptV3 || releases != 0 {
		t.Fatalf("cleanup failure status=%d releases=%d", status, releases)
	}
	snapshot := claim.SnapshotV3()
	if snapshot.State != runtimeabi.AsyncFrameNativePoisonedV3 {
		t.Fatalf("cleanup failure snapshot = %#v", snapshot)
	}
}

func asyncFrameClaimFixtureV3(
	t *testing.T,
	entryCount uint32,
) (*AsyncFrameClaimV3, AsyncFrameClaimIdentityV3, runtimeabi.MemoryDomainBindingV1) {
	t.Helper()
	digest := func(value string) [32]byte { return sha256.Sum256([]byte(value)) }
	contract, err := runtimeabi.BuildAsyncFrameNativeContractV3(
		runtimeabi.AsyncFrameNativeProofV3{
			Schema:                     runtimeabi.AsyncFrameNativeProofSchemaV3,
			FunctionID:                 "actors.fixture.async.v3",
			LifecycleCertificateDigest: digest("lifecycle"),
			FrameLayoutDigest:          digest("layout"),
			CleanupDigest:              digest("cleanup"),
			LogicalCallABIDigest:       digest("logical"),
			PhysicalCallABIDigest:      digest("physical"),
			ContinuationDigest:         digest("continuation"),
			EntryCount:                 entryCount,
			TerminalClaimants:          1,
			ExcludesFrameReaders:       true,
			ReleasesFrameLast:          true,
		},
	)
	if err != nil {
		t.Fatal(err)
	}
	claim, err := NewAsyncFrameClaimV3(contract)
	if err != nil {
		t.Fatal(err)
	}
	identity := AsyncFrameClaimIdentityV3{
		FrameGeneration:   7,
		FramePointer:      0x400000,
		AllocationToken:   11,
		UsableBytes:       uint64(contract.AllocationBytesV3()),
		OwnerHandle:       1,
		OwnerGeneration:   2,
		TaskRow:           0x500000,
		MappingGeneration: 1,
	}
	entries := make([]AsyncFrameClaimEntryV3, entryCount)
	for index := range entries {
		entries[index] = AsyncFrameClaimEntryV3{
			Live: true, Value: uint64(0x600000 + index*16),
			AllocationToken: uint64(index + 21), DescriptorTag: uint64(index + 31),
		}
	}
	pair := runtimeabi.MemoryDomainBindingV1{
		DomainHandle: 41, AllocatorAuthority: 43,
	}
	if status := claim.SuspendV3(
		identity,
		entries,
		pair,
		asyncFrameClaimVerifierV3(identity, pair),
	); status != runtimeabi.AsyncFrameNativeOKV3 {
		t.Fatal(status)
	}
	return claim, identity, pair
}

func asyncFrameClaimVerifierV3(
	wantIdentity AsyncFrameClaimIdentityV3,
	wantPair runtimeabi.MemoryDomainBindingV1,
) AsyncFrameTaskPairVerifierV3 {
	return func(
		gotIdentity AsyncFrameClaimIdentityV3,
		gotPair runtimeabi.MemoryDomainBindingV1,
	) runtimeabi.AsyncFrameNativeStatusV3 {
		if gotIdentity != wantIdentity || gotPair != wantPair {
			return runtimeabi.AsyncFrameNativeIdentityMismatchV3
		}
		return runtimeabi.AsyncFrameNativeOKV3
	}
}
