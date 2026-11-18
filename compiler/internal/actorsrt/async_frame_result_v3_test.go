package actorsrt

import (
	"encoding/binary"
	"math"
	"sync"
	"sync/atomic"
	"testing"

	"tetra_language/compiler/internal/runtimeabi"
)

const asyncFrameResultModelRaceRoundsV3 = 2000

func TestAsyncFrameResultV3ModelResumeCarriesInt(t *testing.T) {
	for _, value := range []int64{0, 1, -1, 42, math.MinInt64, math.MaxInt64} {
		claim, identity, pair := asyncFrameClaimFixtureV3(t, 2)
		verify := asyncFrameClaimVerifierV3(identity, pair)
		lease, got, status := claim.ResumeResultV3(identity.FrameGeneration, value, pair, verify)
		if status != runtimeabi.AsyncFrameNativeOKV3 || lease == nil || got != value {
			t.Fatalf("resume %d = %#v/%d/%d", value, lease, got, status)
		}
		snapshot := claim.SnapshotV3()
		if snapshot.State != runtimeabi.AsyncFrameNativeRunningV3 || snapshot.Readers != 1 ||
			snapshot.ResultValue != value || !snapshot.ResultCommitted ||
			snapshot.LastStatus != runtimeabi.AsyncFrameNativeOKV3 {
			t.Fatalf("resume %d snapshot = %#v", value, snapshot)
		}
		gotValue, gotCommit := asyncFrameResultCellV3(t, claim)
		if gotValue != uint64(value) || gotCommit != runtimeabi.AsyncFrameResultCommittedV3 {
			t.Fatalf("resume %d cell = %#x/%d", value, gotValue, gotCommit)
		}
		cleanup, release := asyncFrameResultCallbacksV3(t, claim, value, true, nil)
		if status := claim.DestroyV3(lease, pair, verify, cleanup, release); status !=
			runtimeabi.AsyncFrameNativeOKV3 {
			t.Fatalf("destroy %d = %d", value, status)
		}
		asyncFrameResultExpectReleasedV3(t, claim)
	}
}

func TestAsyncFrameResultV3ModelNonOKResumeReadsNoValue(t *testing.T) {
	claim, identity, pair := asyncFrameClaimFixtureV3(t, 2)
	verify := asyncFrameClaimVerifierV3(identity, pair)
	const value = int64(0x7777000000000077)
	stale, got, status := claim.ResumeResultV3(identity.FrameGeneration+1, value, pair, verify)
	if stale != nil || got != 0 || status != runtimeabi.AsyncFrameNativeStaleLeaseV3 {
		t.Fatalf("stale resume = %#v/%d/%d", stale, got, status)
	}
	wrong := pair
	wrong.DomainHandle = 0x999
	mismatch, got, status := claim.ResumeResultV3(identity.FrameGeneration, value, wrong, verify)
	if mismatch != nil || got != 0 || status != runtimeabi.AsyncFrameNativeIdentityMismatchV3 {
		t.Fatalf("wrong-domain resume = %#v/%d/%d", mismatch, got, status)
	}
	snapshot := claim.SnapshotV3()
	if snapshot.State != runtimeabi.AsyncFrameNativeSuspendedV3 || snapshot.ResultValue != 0 ||
		snapshot.ResultCommitted {
		t.Fatalf("refused resume snapshot = %#v", snapshot)
	}
	if cell, commit := asyncFrameResultCellV3(t, claim); cell != 0 || commit != 0 {
		t.Fatalf("refused resume cell = %#x/%d", cell, commit)
	}
	lease, got, status := claim.ResumeResultV3(identity.FrameGeneration, value, pair, verify)
	if lease == nil || got != value || status != runtimeabi.AsyncFrameNativeOKV3 {
		t.Fatalf("resume = %#v/%d/%d", lease, got, status)
	}
	second, got, status := claim.ResumeResultV3(identity.FrameGeneration, value+1, pair, verify)
	if second != nil || got != 0 || status != runtimeabi.AsyncFrameNativeInvalidStateV3 {
		t.Fatalf("double resume = %#v/%d/%d", second, got, status)
	}
	if cell, commit := asyncFrameResultCellV3(t, claim); cell != uint64(value) ||
		commit != runtimeabi.AsyncFrameResultCommittedV3 {
		t.Fatalf("double resume changed cell = %#x/%d", cell, commit)
	}
	cleanup, release := asyncFrameResultCallbacksV3(t, claim, value, true, nil)
	if status := claim.DestroyV3(lease, pair, verify, cleanup, release); status !=
		runtimeabi.AsyncFrameNativeOKV3 {
		t.Fatalf("destroy = %d", status)
	}
	after, got, status := claim.ResumeResultV3(identity.FrameGeneration, value, pair, verify)
	if after != nil || got != 0 || status != runtimeabi.AsyncFrameNativeInvalidStateV3 {
		t.Fatalf("resume after release = %#v/%d/%d", after, got, status)
	}
	if status := claim.CancelV3(identity.FrameGeneration, pair, verify, cleanup, release); status !=
		runtimeabi.AsyncFrameNativeInvalidStateV3 {
		t.Fatalf("cancel after release = %d", status)
	}
	asyncFrameResultExpectReleasedV3(t, claim)
}

func TestAsyncFrameResultV3ModelCancelDestroyScrubBeforeRelease(t *testing.T) {
	const value = int64(-0x1234)
	for _, path := range []string{"cancel", "resume_destroy", "resume_fail"} {
		t.Run(path, func(t *testing.T) {
			claim, identity, pair := asyncFrameClaimFixtureV3(t, 3)
			verify := asyncFrameClaimVerifierV3(identity, pair)
			var releases atomic.Int32
			if path == "cancel" {
				cleanup, release := asyncFrameResultCallbacksV3(t, claim, 0, false, &releases)
				status := claim.CancelV3(identity.FrameGeneration, pair, verify, cleanup, release)
				if status != runtimeabi.AsyncFrameNativeOKV3 {
					t.Fatalf("cancel = %d", status)
				}
			} else {
				lease, got, status := claim.ResumeResultV3(
					identity.FrameGeneration, value, pair, verify,
				)
				if lease == nil || got != value || status != runtimeabi.AsyncFrameNativeOKV3 {
					t.Fatalf("resume = %#v/%d/%d", lease, got, status)
				}
				cleanup, release := asyncFrameResultCallbacksV3(t, claim, value, true, &releases)
				finish := claim.DestroyV3
				if path == "resume_fail" {
					finish = claim.FailV3
				}
				if status := finish(lease, pair, verify, cleanup, release); status !=
					runtimeabi.AsyncFrameNativeOKV3 {
					t.Fatalf("%s = %d", path, status)
				}
			}
			if releases.Load() != 1 {
				t.Fatalf("%s releases = %d", path, releases.Load())
			}
			asyncFrameResultExpectReleasedV3(t, claim)
		})
	}
}

func TestAsyncFrameResultV3ModelResumeCancelRace(t *testing.T) {
	const workers = 4
	resumeWins, cancelWins := 0, 0
	for round := 0; round < asyncFrameResultModelRaceRoundsV3; round++ {
		claim, identity, pair := asyncFrameClaimFixtureV3(t, 2)
		verify := asyncFrameClaimVerifierV3(identity, pair)
		value := int64(uint64(round) * 0x9e3779b97f4a7c15)
		var releases atomic.Int32
		cleanup, release := asyncFrameResultRaceCallbacksV3(claim, &releases)
		type outcome struct {
			resume bool
			lease  *AsyncFrameResumeLeaseV3
			value  int64
			status runtimeabi.AsyncFrameNativeStatusV3
		}
		outcomes := make([]outcome, workers)
		start := make(chan struct{})
		var wait sync.WaitGroup
		for index := 0; index < workers; index++ {
			wait.Add(1)
			go func(index int) {
				defer wait.Done()
				<-start
				if index < 2 {
					lease, got, status := claim.ResumeResultV3(
						identity.FrameGeneration, value, pair, verify,
					)
					outcomes[index] = outcome{true, lease, got, status}
					return
				}
				status := claim.CancelV3(identity.FrameGeneration, pair, verify, cleanup, release)
				outcomes[index] = outcome{status: status}
			}(index)
		}
		close(start)
		wait.Wait()
		var winner *outcome
		for index := range outcomes {
			got := &outcomes[index]
			if got.status == runtimeabi.AsyncFrameNativeOKV3 {
				if winner != nil {
					t.Fatalf("round %d: two winners %#v", round, outcomes)
				}
				winner = got
				continue
			}
			if got.status != runtimeabi.AsyncFrameNativeInvalidStateV3 || got.lease != nil ||
				got.value != 0 {
				t.Fatalf("round %d: loser %d = %#v", round, index, *got)
			}
		}
		if winner == nil {
			t.Fatalf("round %d: no winner %#v", round, outcomes)
		}
		if winner.resume {
			resumeWins++
			if winner.lease == nil || winner.value != value {
				t.Fatalf("round %d: resume winner = %#v", round, *winner)
			}
			snapshot := claim.SnapshotV3()
			if snapshot.State != runtimeabi.AsyncFrameNativeRunningV3 ||
				snapshot.ResultValue != value || !snapshot.ResultCommitted {
				t.Fatalf("round %d: resume winner snapshot = %#v", round, snapshot)
			}
			status := claim.DestroyV3(winner.lease, pair, verify, cleanup, release)
			if status != runtimeabi.AsyncFrameNativeOKV3 {
				t.Fatalf("round %d: destroy = %d", round, status)
			}
		} else {
			cancelWins++
		}
		if releases.Load() != 1 {
			t.Fatalf("round %d: releases = %d", round, releases.Load())
		}
		asyncFrameResultExpectReleasedV3(t, claim)
	}
	// The scheduler decides the mix; both branches also have deterministic
	// tests above, so a one-sided run is logged rather than failed.
	t.Logf(
		"model resume/cancel race: %d goroutines, %d rounds, resume wins %d, cancel wins %d",
		workers, asyncFrameResultModelRaceRoundsV3, resumeWins, cancelWins,
	)
}

// asyncFrameResultCallbacksV3 checks that each cleanup still sees the
// committed cell and that release sees it scrubbed.
func asyncFrameResultCallbacksV3(
	t *testing.T,
	claim *AsyncFrameClaimV3,
	value int64,
	committed bool,
	releases *atomic.Int32,
) (AsyncFrameCleanupEntryV3, AsyncFrameReleaseV3) {
	t.Helper()
	wantCommit := uint64(0)
	if committed {
		wantCommit = runtimeabi.AsyncFrameResultCommittedV3
	}
	cleanup := func(
		index uint32,
		_ runtimeabi.AsyncFrameNativeOperationV3,
	) runtimeabi.AsyncFrameNativeStatusV3 {
		snapshot := claim.SnapshotV3()
		if snapshot.ResultValue != value || snapshot.ResultCommitted != committed {
			t.Errorf("cleanup %d saw result %d/%v", index, snapshot.ResultValue,
				snapshot.ResultCommitted)
			return runtimeabi.AsyncFrameNativeCorruptV3
		}
		if cell, commit := asyncFrameResultCellV3(t, claim); cell != uint64(value) ||
			commit != wantCommit {
			t.Errorf("cleanup %d saw cell %#x/%d", index, cell, commit)
			return runtimeabi.AsyncFrameNativeCorruptV3
		}
		return runtimeabi.AsyncFrameNativeOKV3
	}
	release := func(
		AsyncFrameClaimIdentityV3,
		runtimeabi.MemoryDomainBindingV1,
	) runtimeabi.AsyncFrameNativeStatusV3 {
		if releases != nil {
			releases.Add(1)
		}
		snapshot := claim.SnapshotV3()
		if snapshot.State != runtimeabi.AsyncFrameNativeFinalizingV3 ||
			snapshot.ResultValue != 0 || snapshot.ResultCommitted {
			t.Errorf("release saw unscrubbed result %#v", snapshot)
			return runtimeabi.AsyncFrameNativeCorruptV3
		}
		for index, entry := range snapshot.Entries {
			if entry != (AsyncFrameClaimEntryV3{}) {
				t.Errorf("release saw live entry %d %#v", index, entry)
				return runtimeabi.AsyncFrameNativeCorruptV3
			}
		}
		return runtimeabi.AsyncFrameNativeOKV3
	}
	return cleanup, release
}

// asyncFrameResultRaceCallbacksV3 avoids testing.T inside racing goroutines:
// release fails closed when the cell is not scrubbed.
func asyncFrameResultRaceCallbacksV3(
	claim *AsyncFrameClaimV3,
	releases *atomic.Int32,
) (AsyncFrameCleanupEntryV3, AsyncFrameReleaseV3) {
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
		releases.Add(1)
		snapshot := claim.SnapshotV3()
		if snapshot.ResultValue != 0 || snapshot.ResultCommitted {
			return runtimeabi.AsyncFrameNativeCorruptV3
		}
		return runtimeabi.AsyncFrameNativeOKV3
	}
	return cleanup, release
}

func asyncFrameResultCellV3(t *testing.T, claim *AsyncFrameClaimV3) (uint64, uint64) {
	t.Helper()
	image := claim.FrameImageV3()
	cell := int(claim.contract.ResultCellOffsetV3())
	if len(image) < cell+16 {
		t.Fatalf("frame image %d bytes, cell at %d", len(image), cell)
	}
	value := binary.LittleEndian.Uint64(image[cell+runtimeabi.AsyncFrameResultValueOffsetV3:])
	commit := binary.LittleEndian.Uint64(image[cell+runtimeabi.AsyncFrameResultCommitOffsetV3:])
	return value, commit
}

func asyncFrameResultExpectReleasedV3(t *testing.T, claim *AsyncFrameClaimV3) {
	t.Helper()
	snapshot := claim.SnapshotV3()
	if snapshot.State != runtimeabi.AsyncFrameNativeReleasedV3 || snapshot.ResultValue != 0 ||
		snapshot.ResultCommitted || snapshot.LastStatus != runtimeabi.AsyncFrameNativeOKV3 {
		t.Fatalf("released snapshot = %#v", snapshot)
	}
	for index, entry := range snapshot.Entries {
		if entry != (AsyncFrameClaimEntryV3{}) {
			t.Fatalf("released entry %d = %#v", index, entry)
		}
	}
	for index, word := range claim.FrameImageV3() {
		if word != 0 {
			t.Fatalf("released frame byte %d = %#x", index, word)
		}
	}
	image := claim.ClaimImageV3()
	for _, offset := range []int{
		runtimeabi.AsyncFrameClaimFramePointerOffsetV3,
		runtimeabi.AsyncFrameClaimAllocationTokenOffsetV3,
		runtimeabi.AsyncFrameClaimUsableBytesOffsetV3,
		runtimeabi.AsyncFrameClaimLastStatusOffsetV3,
	} {
		if word := binary.LittleEndian.Uint64(image[offset:]); word != 0 {
			t.Fatalf("released claim word at %d = %#x", offset, word)
		}
	}
}
