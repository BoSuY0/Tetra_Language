package actorsrt

import (
	"encoding/binary"
	"sync"
	"sync/atomic"

	"tetra_language/compiler/internal/runtimeabi"
)

type AsyncFrameClaimIdentityV3 struct {
	FrameGeneration   uint64
	FramePointer      uint64
	AllocationToken   uint64
	UsableBytes       uint64
	OwnerHandle       uint64
	OwnerGeneration   uint64
	TaskRow           uint64
	MappingGeneration uint64
}

type AsyncFrameClaimEntryV3 struct {
	Live            bool
	Value           uint64
	AllocationToken uint64
	DescriptorTag   uint64
}

type AsyncFrameResumeLeaseV3 struct {
	generation uint64
	claim      *AsyncFrameClaimV3
	consumed   atomic.Bool
}

type AsyncFrameTaskPairVerifierV3 func(
	AsyncFrameClaimIdentityV3,
	runtimeabi.MemoryDomainBindingV1,
) runtimeabi.AsyncFrameNativeStatusV3

type AsyncFrameCleanupEntryV3 func(
	uint32,
	runtimeabi.AsyncFrameNativeOperationV3,
) runtimeabi.AsyncFrameNativeStatusV3

type AsyncFrameReleaseV3 func(
	AsyncFrameClaimIdentityV3,
	runtimeabi.MemoryDomainBindingV1,
) runtimeabi.AsyncFrameNativeStatusV3

type AsyncFrameClaimSnapshotV3 struct {
	State           runtimeabi.AsyncFrameNativeStateV3
	Readers         uint32
	Identity        AsyncFrameClaimIdentityV3
	Entries         []AsyncFrameClaimEntryV3
	LastStatus      runtimeabi.AsyncFrameNativeStatusV3
	ResultValue     int64
	ResultCommitted bool
}

// AsyncFrameClaimV3 models the scheduler-retained claim cell. The cell outlives
// frame release, so losing claimants never read storage after the winner drops it.
type AsyncFrameClaimV3 struct {
	contract runtimeabi.AsyncFrameNativeContractV3

	entriesMu sync.Mutex
	identity  AsyncFrameClaimIdentityV3
	entries   []AsyncFrameClaimEntryV3
	// result models the frame's additive result cell. Only the resume
	// claimant commits it; the terminal scrub clears it before release.
	result    int64
	committed bool

	state      atomic.Uint64
	lastStatus atomic.Uint64
}

func NewAsyncFrameClaimV3(
	contract runtimeabi.AsyncFrameNativeContractV3,
) (*AsyncFrameClaimV3, error) {
	if err := runtimeabi.ValidateAsyncFrameNativeContractV3(contract); err != nil {
		return nil, err
	}
	return &AsyncFrameClaimV3{contract: contract}, nil
}

func (claim *AsyncFrameClaimV3) SuspendV3(
	identity AsyncFrameClaimIdentityV3,
	entries []AsyncFrameClaimEntryV3,
	pair runtimeabi.MemoryDomainBindingV1,
	verify AsyncFrameTaskPairVerifierV3,
) runtimeabi.AsyncFrameNativeStatusV3 {
	if claim == nil || !validAsyncFrameClaimIdentityV3(identity) ||
		identity.UsableBytes < uint64(claim.contract.AllocationBytesV3()) ||
		len(entries) != int(claim.contract.ProofV3().EntryCount) || verify == nil ||
		pair.ValidateLiveShape() != nil {
		return runtimeabi.AsyncFrameNativeInvalidArgumentV3
	}
	for _, entry := range entries {
		if entry.Live && (entry.Value == 0 || entry.AllocationToken == 0 ||
			entry.DescriptorTag == 0) {
			return runtimeabi.AsyncFrameNativeInvalidArgumentV3
		}
		if !entry.Live && (entry.Value != 0 || entry.AllocationToken != 0 ||
			entry.DescriptorTag != 0) {
			return runtimeabi.AsyncFrameNativeInvalidArgumentV3
		}
	}
	expected := runtimeabi.PackAsyncFrameNativeStateV3(
		runtimeabi.AsyncFrameNativeVirginV3,
		0,
	)
	claimed := runtimeabi.PackAsyncFrameNativeStateV3(
		runtimeabi.AsyncFrameNativeSuspendClaimedV3,
		0,
	)
	if !claim.state.CompareAndSwap(expected, claimed) {
		return runtimeabi.AsyncFrameNativeInvalidStateV3
	}
	if status := verify(identity, pair); status != runtimeabi.AsyncFrameNativeOKV3 {
		claim.state.Store(expected)
		return status
	}
	claim.entriesMu.Lock()
	claim.identity = identity
	claim.entries = append([]AsyncFrameClaimEntryV3(nil), entries...)
	claim.lastStatus.Store(uint64(runtimeabi.AsyncFrameNativeOKV3))
	claim.state.Store(runtimeabi.PackAsyncFrameNativeStateV3(
		runtimeabi.AsyncFrameNativeSuspendedV3,
		0,
	))
	claim.entriesMu.Unlock()
	return runtimeabi.AsyncFrameNativeOKV3
}

// ResumeV3 resumes with a committed zero Int.
func (claim *AsyncFrameClaimV3) ResumeV3(
	generation uint64,
	pair runtimeabi.MemoryDomainBindingV1,
	verify AsyncFrameTaskPairVerifierV3,
) (*AsyncFrameResumeLeaseV3, runtimeabi.AsyncFrameNativeStatusV3) {
	lease, _, status := claim.ResumeResultV3(generation, 0, pair, verify)
	return lease, status
}

// ResumeResultV3 mirrors the native resume: only the claimant that won the
// claim CAS and the Task-owner query commits value to the result cell, and it
// returns the value read back from the cell. A non-OK resume returns zero and
// leaves the cell unread and unwritten.
func (claim *AsyncFrameClaimV3) ResumeResultV3(
	generation uint64,
	value int64,
	pair runtimeabi.MemoryDomainBindingV1,
	verify AsyncFrameTaskPairVerifierV3,
) (*AsyncFrameResumeLeaseV3, int64, runtimeabi.AsyncFrameNativeStatusV3) {
	if claim == nil || verify == nil || pair.ValidateLiveShape() != nil {
		return nil, 0, runtimeabi.AsyncFrameNativeInvalidArgumentV3
	}
	// Native validates the claim header word before the generation and state,
	// so a claim that was never suspended (virgin, zero header) is
	// InvalidArgument, and only a non-virgin cell with a mismatched generation
	// is StaleLease.
	if st := claim.claimIdentityStatusV3(generation); st != runtimeabi.AsyncFrameNativeOKV3 {
		return nil, 0, st
	}
	expected := runtimeabi.PackAsyncFrameNativeStateV3(
		runtimeabi.AsyncFrameNativeSuspendedV3,
		0,
	)
	if claim.state.Load() != expected {
		return nil, 0, runtimeabi.AsyncFrameNativeInvalidStateV3
	}
	claimed := runtimeabi.PackAsyncFrameNativeStateV3(
		runtimeabi.AsyncFrameNativeResumeClaimedV3,
		1,
	)
	if !claim.state.CompareAndSwap(expected, claimed) {
		return nil, 0, runtimeabi.AsyncFrameNativeInvalidStateV3
	}
	status := verify(claim.identity, pair)
	if status != runtimeabi.AsyncFrameNativeOKV3 {
		claim.lastStatus.Store(uint64(status))
		if !claim.state.CompareAndSwap(claimed, expected) {
			claim.poisonV3(runtimeabi.AsyncFrameNativeRollbackFailedV3)
			return nil, 0, runtimeabi.AsyncFrameNativeRollbackFailedV3
		}
		return nil, 0, status
	}
	claim.entriesMu.Lock()
	if claim.result != 0 || claim.committed {
		claim.entriesMu.Unlock()
		claim.poisonV3(runtimeabi.AsyncFrameNativeCorruptV3)
		return nil, 0, runtimeabi.AsyncFrameNativeCorruptV3
	}
	claim.result = value
	claim.committed = true
	claim.entriesMu.Unlock()
	running := runtimeabi.PackAsyncFrameNativeStateV3(
		runtimeabi.AsyncFrameNativeRunningV3,
		1,
	)
	if !claim.state.CompareAndSwap(claimed, running) {
		claim.scrubResultV3()
		claim.poisonV3(runtimeabi.AsyncFrameNativeRollbackFailedV3)
		return nil, 0, runtimeabi.AsyncFrameNativeRollbackFailedV3
	}
	claim.lastStatus.Store(uint64(runtimeabi.AsyncFrameNativeOKV3))
	claim.entriesMu.Lock()
	result := claim.result
	claim.entriesMu.Unlock()
	return &AsyncFrameResumeLeaseV3{generation: generation, claim: claim}, result,
		runtimeabi.AsyncFrameNativeOKV3
}

func (claim *AsyncFrameClaimV3) FailV3(
	lease *AsyncFrameResumeLeaseV3,
	pair runtimeabi.MemoryDomainBindingV1,
	verify AsyncFrameTaskPairVerifierV3,
	cleanup AsyncFrameCleanupEntryV3,
	release AsyncFrameReleaseV3,
) runtimeabi.AsyncFrameNativeStatusV3 {
	return claim.finishRunningV3(
		lease,
		pair,
		verify,
		cleanup,
		release,
		runtimeabi.AsyncFrameNativeOperationFailV3,
		runtimeabi.AsyncFrameNativeFailClaimedV3,
	)
}

func (claim *AsyncFrameClaimV3) DestroyV3(
	lease *AsyncFrameResumeLeaseV3,
	pair runtimeabi.MemoryDomainBindingV1,
	verify AsyncFrameTaskPairVerifierV3,
	cleanup AsyncFrameCleanupEntryV3,
	release AsyncFrameReleaseV3,
) runtimeabi.AsyncFrameNativeStatusV3 {
	return claim.finishRunningV3(
		lease,
		pair,
		verify,
		cleanup,
		release,
		runtimeabi.AsyncFrameNativeOperationDestroyV3,
		runtimeabi.AsyncFrameNativeDestroyClaimedV3,
	)
}

func (claim *AsyncFrameClaimV3) CancelV3(
	generation uint64,
	pair runtimeabi.MemoryDomainBindingV1,
	verify AsyncFrameTaskPairVerifierV3,
	cleanup AsyncFrameCleanupEntryV3,
	release AsyncFrameReleaseV3,
) runtimeabi.AsyncFrameNativeStatusV3 {
	if claim == nil || verify == nil || cleanup == nil || release == nil ||
		pair.ValidateLiveShape() != nil {
		return runtimeabi.AsyncFrameNativeInvalidArgumentV3
	}
	if st := claim.claimIdentityStatusV3(generation); st != runtimeabi.AsyncFrameNativeOKV3 {
		return st
	}
	expected := runtimeabi.PackAsyncFrameNativeStateV3(
		runtimeabi.AsyncFrameNativeSuspendedV3,
		0,
	)
	if claim.state.Load() != expected {
		return runtimeabi.AsyncFrameNativeInvalidStateV3
	}
	claimed := runtimeabi.PackAsyncFrameNativeStateV3(
		runtimeabi.AsyncFrameNativeCancelClaimedV3,
		0,
	)
	if !claim.state.CompareAndSwap(expected, claimed) {
		return runtimeabi.AsyncFrameNativeInvalidStateV3
	}
	status := verify(claim.identity, pair)
	if status != runtimeabi.AsyncFrameNativeOKV3 {
		claim.lastStatus.Store(uint64(status))
		if !claim.state.CompareAndSwap(claimed, expected) {
			claim.poisonV3(runtimeabi.AsyncFrameNativeRollbackFailedV3)
			return runtimeabi.AsyncFrameNativeRollbackFailedV3
		}
		return status
	}
	return claim.finishClaimedV3(
		pair,
		cleanup,
		release,
		runtimeabi.AsyncFrameNativeOperationCancelV3,
	)
}

func (claim *AsyncFrameClaimV3) finishRunningV3(
	lease *AsyncFrameResumeLeaseV3,
	pair runtimeabi.MemoryDomainBindingV1,
	verify AsyncFrameTaskPairVerifierV3,
	cleanup AsyncFrameCleanupEntryV3,
	release AsyncFrameReleaseV3,
	operation runtimeabi.AsyncFrameNativeOperationV3,
	claimedState runtimeabi.AsyncFrameNativeStateV3,
) runtimeabi.AsyncFrameNativeStatusV3 {
	if claim == nil || lease == nil || lease.claim != claim || lease.consumed.Load() ||
		verify == nil ||
		cleanup == nil || release == nil || pair.ValidateLiveShape() != nil {
		return runtimeabi.AsyncFrameNativeInvalidArgumentV3
	}
	if lease.generation == 0 || lease.generation != claim.identity.FrameGeneration {
		return runtimeabi.AsyncFrameNativeStaleLeaseV3
	}
	expected := runtimeabi.PackAsyncFrameNativeStateV3(
		runtimeabi.AsyncFrameNativeRunningV3,
		1,
	)
	claimed := runtimeabi.PackAsyncFrameNativeStateV3(claimedState, 0)
	if !claim.state.CompareAndSwap(expected, claimed) {
		return runtimeabi.AsyncFrameNativeInvalidStateV3
	}
	status := verify(claim.identity, pair)
	if status != runtimeabi.AsyncFrameNativeOKV3 {
		claim.lastStatus.Store(uint64(status))
		if !claim.state.CompareAndSwap(claimed, expected) {
			claim.poisonV3(runtimeabi.AsyncFrameNativeRollbackFailedV3)
			return runtimeabi.AsyncFrameNativeRollbackFailedV3
		}
		return status
	}
	lease.consumed.Store(true)
	return claim.finishClaimedV3(pair, cleanup, release, operation)
}

func (claim *AsyncFrameClaimV3) finishClaimedV3(
	pair runtimeabi.MemoryDomainBindingV1,
	cleanup AsyncFrameCleanupEntryV3,
	release AsyncFrameReleaseV3,
	operation runtimeabi.AsyncFrameNativeOperationV3,
) runtimeabi.AsyncFrameNativeStatusV3 {
	claim.state.Store(runtimeabi.PackAsyncFrameNativeStateV3(
		runtimeabi.AsyncFrameNativeFinalizingV3,
		0,
	))
	for index := len(claim.entries) - 1; index >= 0; index-- {
		claim.entriesMu.Lock()
		live := claim.entries[index].Live
		claim.entriesMu.Unlock()
		if !live {
			continue
		}
		status := cleanup(uint32(index), operation)
		if status != runtimeabi.AsyncFrameNativeOKV3 {
			claim.poisonV3(status)
			return status
		}
		claim.entriesMu.Lock()
		claim.entries[index] = AsyncFrameClaimEntryV3{}
		claim.entriesMu.Unlock()
	}
	// The terminal scrub clears the result cell before the frame is released.
	claim.scrubResultV3()
	// The callback is the final access to frame ownership. Only the retained
	// claim cell is updated after it returns.
	status := release(claim.identity, pair)
	if status != runtimeabi.AsyncFrameNativeOKV3 {
		claim.poisonV3(status)
		return status
	}
	claim.lastStatus.Store(uint64(runtimeabi.AsyncFrameNativeOKV3))
	claim.state.Store(runtimeabi.PackAsyncFrameNativeStateV3(
		runtimeabi.AsyncFrameNativeReleasedV3,
		0,
	))
	return runtimeabi.AsyncFrameNativeOKV3
}

func (claim *AsyncFrameClaimV3) SnapshotV3() AsyncFrameClaimSnapshotV3 {
	if claim == nil {
		return AsyncFrameClaimSnapshotV3{}
	}
	for {
		before := claim.state.Load()
		claim.entriesMu.Lock()
		identity := claim.identity
		entries := append([]AsyncFrameClaimEntryV3(nil), claim.entries...)
		result, committed := claim.result, claim.committed
		lastStatus := claim.lastStatus.Load()
		after := claim.state.Load()
		claim.entriesMu.Unlock()
		if before != after {
			continue
		}
		state, readers := runtimeabi.UnpackAsyncFrameNativeStateV3(after)
		return AsyncFrameClaimSnapshotV3{
			State:           state,
			Readers:         readers,
			Identity:        identity,
			Entries:         entries,
			LastStatus:      runtimeabi.AsyncFrameNativeStatusV3(lastStatus),
			ResultValue:     result,
			ResultCommitted: committed,
		}
	}
}

// ClaimImageV3 renders the retained claim cell as the native leaf lays it out.
// A released claim keeps its identity words but no frame pointer, token,
// usable size or status, exactly as the native terminal path leaves it.
func (claim *AsyncFrameClaimV3) ClaimImageV3() [runtimeabi.AsyncFrameNativeClaimBytesV3]byte {
	var image [runtimeabi.AsyncFrameNativeClaimBytesV3]byte
	snapshot := claim.SnapshotV3()
	put := func(offset int, value uint64) {
		binary.LittleEndian.PutUint64(image[offset:offset+8], value)
	}
	put(runtimeabi.AsyncFrameClaimStateReadersOffsetV3,
		runtimeabi.PackAsyncFrameNativeStateV3(snapshot.State, snapshot.Readers))
	if snapshot.State == runtimeabi.AsyncFrameNativeVirginV3 {
		return image
	}
	identity := snapshot.Identity
	put(runtimeabi.AsyncFrameClaimHeaderOffsetV3,
		runtimeabi.AsyncFrameNativeHeaderWordV3(runtimeabi.AsyncFrameNativeClaimBytesV3))
	put(runtimeabi.AsyncFrameClaimGenerationOffsetV3, identity.FrameGeneration)
	put(runtimeabi.AsyncFrameClaimOwnerHandleOffsetV3, identity.OwnerHandle)
	put(runtimeabi.AsyncFrameClaimOwnerGenerationOffsetV3, identity.OwnerGeneration)
	put(runtimeabi.AsyncFrameClaimTaskRowOffsetV3, identity.TaskRow)
	put(runtimeabi.AsyncFrameClaimMappingGenerationOffsetV3, identity.MappingGeneration)
	if snapshot.State == runtimeabi.AsyncFrameNativeReleasedV3 {
		return image
	}
	put(runtimeabi.AsyncFrameClaimFramePointerOffsetV3, identity.FramePointer)
	put(runtimeabi.AsyncFrameClaimAllocationTokenOffsetV3, identity.AllocationToken)
	put(runtimeabi.AsyncFrameClaimUsableBytesOffsetV3, identity.UsableBytes)
	put(runtimeabi.AsyncFrameClaimLastStatusOffsetV3, uint64(snapshot.LastStatus))
	return image
}

// FrameImageV3 renders the frame allocation prefix (header, entries and the
// result cell) as the native leaf lays it out. A virgin or released frame is
// all zero: the native terminal path scrubs every usable byte before release.
func (claim *AsyncFrameClaimV3) FrameImageV3() []byte {
	if claim == nil {
		return nil
	}
	image := make([]byte, claim.contract.AllocationBytesV3())
	snapshot := claim.SnapshotV3()
	if snapshot.State == runtimeabi.AsyncFrameNativeVirginV3 ||
		snapshot.State == runtimeabi.AsyncFrameNativeReleasedV3 {
		return image
	}
	put := func(offset int, value uint64) {
		binary.LittleEndian.PutUint64(image[offset:offset+8], value)
	}
	identity := snapshot.Identity
	proof := claim.contract.ProofV3()
	put(runtimeabi.AsyncFrameHeaderOffsetV3,
		runtimeabi.AsyncFrameNativeHeaderWordV3(claim.contract.FrameBytesV3()))
	put(runtimeabi.AsyncFrameGenerationOffsetV3, identity.FrameGeneration)
	put(runtimeabi.AsyncFrameOwnerHandleOffsetV3, identity.OwnerHandle)
	put(runtimeabi.AsyncFrameOwnerGenerationOffsetV3, identity.OwnerGeneration)
	put(runtimeabi.AsyncFrameTaskRowOffsetV3, identity.TaskRow)
	put(runtimeabi.AsyncFrameMappingGenerationOffsetV3, identity.MappingGeneration)
	for _, digest := range []struct {
		offset int
		value  [32]byte
	}{
		{runtimeabi.AsyncFrameLifecycleDigestOffsetV3, proof.LifecycleCertificateDigest},
		{runtimeabi.AsyncFrameLayoutDigestOffsetV3, proof.FrameLayoutDigest},
		{runtimeabi.AsyncFrameCleanupDigestOffsetV3, proof.CleanupDigest},
		{runtimeabi.AsyncFrameLogicalABIDigestOffsetV3, proof.LogicalCallABIDigest},
		{runtimeabi.AsyncFramePhysicalABIDigestOffsetV3, proof.PhysicalCallABIDigest},
		{runtimeabi.AsyncFrameContinuationOffsetV3, proof.ContinuationDigest},
	} {
		copy(image[digest.offset:digest.offset+32], digest.value[:])
	}
	put(runtimeabi.AsyncFrameEntryCountOffsetV3, uint64(proof.EntryCount))
	for index, entry := range snapshot.Entries {
		offset, _ := runtimeabi.AsyncFrameNativeEntryOffsetV3(uint32(index))
		at := int(offset)
		if entry.Live {
			put(at+runtimeabi.AsyncFrameEntryLiveOffsetV3, 1)
		}
		put(at+runtimeabi.AsyncFrameEntryValueOffsetV3, entry.Value)
		put(at+runtimeabi.AsyncFrameEntryTokenOffsetV3, entry.AllocationToken)
		put(at+runtimeabi.AsyncFrameEntryDescriptorOffsetV3, entry.DescriptorTag)
	}
	cell := int(claim.contract.ResultCellOffsetV3())
	put(cell+runtimeabi.AsyncFrameResultValueOffsetV3, uint64(snapshot.ResultValue))
	if snapshot.ResultCommitted {
		put(cell+runtimeabi.AsyncFrameResultCommitOffsetV3, runtimeabi.AsyncFrameResultCommittedV3)
	}
	return image
}

// claimIdentityStatusV3 mirrors the native validateClaimIdentityV3 preamble for
// ResumeResultV3 and CancelV3. It reads the frame generation under entriesMu,
// because a concurrent SuspendV3 may still be publishing the identity. Native
// compares the claim header word before the generation, so a claim that was
// never suspended (virgin: zero header and zero identity generation) is
// InvalidArgument; a non-virgin cell whose generation does not match is
// StaleLease.
func (claim *AsyncFrameClaimV3) claimIdentityStatusV3(
	generation uint64,
) runtimeabi.AsyncFrameNativeStatusV3 {
	claim.entriesMu.Lock()
	current := claim.identity.FrameGeneration
	claim.entriesMu.Unlock()
	if current == 0 {
		return runtimeabi.AsyncFrameNativeInvalidArgumentV3
	}
	if generation == 0 || generation != current {
		return runtimeabi.AsyncFrameNativeStaleLeaseV3
	}
	return runtimeabi.AsyncFrameNativeOKV3
}

func (claim *AsyncFrameClaimV3) scrubResultV3() {
	claim.entriesMu.Lock()
	claim.result = 0
	claim.committed = false
	claim.entriesMu.Unlock()
}

func (claim *AsyncFrameClaimV3) poisonV3(status runtimeabi.AsyncFrameNativeStatusV3) {
	claim.lastStatus.Store(uint64(status))
	claim.state.Store(runtimeabi.PackAsyncFrameNativeStateV3(
		runtimeabi.AsyncFrameNativePoisonedV3,
		0,
	))
}

func validAsyncFrameClaimIdentityV3(identity AsyncFrameClaimIdentityV3) bool {
	return identity.FrameGeneration != 0 && identity.FramePointer != 0 &&
		identity.FramePointer&7 == 0 && identity.AllocationToken != 0 &&
		identity.UsableBytes != 0 && identity.OwnerHandle != 0 &&
		identity.OwnerGeneration != 0 && identity.TaskRow != 0 &&
		identity.TaskRow&7 == 0 && identity.MappingGeneration != 0
}
