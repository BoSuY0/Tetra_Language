package actorsrt

import (
	"crypto/sha256"
	"reflect"
	"sync"
	"testing"
	"time"

	"tetra_language/compiler/internal/runtimeabi"
)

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
