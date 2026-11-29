package actorsrt

import (
	"crypto/sha256"
	"encoding/binary"
	"errors"
	"fmt"
	"sync"

	"tetra_language/compiler/internal/runtimeabi"
)

const TaskCandidateReserveBytesV3 = 136

var (
	ErrTaskCandidateFinalizeIdentityV3 = errors.New(
		"Task candidate finalizer identity is invalid",
	)
	ErrTaskCandidateFinalizeStateV3 = errors.New(
		"Task candidate finalizer state is invalid",
	)
	ErrTaskCandidateFinalizeLeaseV3 = errors.New(
		"Task candidate finalizer lease is invalid",
	)
	ErrTaskCandidateFinalizePublishV3 = errors.New(
		"Task candidate publication failed",
	)
)

type TaskCandidateFinalizeStateV3 uint8

const (
	TaskCandidateFinalizeEmptyV3 TaskCandidateFinalizeStateV3 = iota
	TaskCandidateFinalizeCandidateReadyV3
	TaskCandidateFinalizeCauseFrozenV3
	TaskCandidateFinalizeClaimedV3
	TaskCandidateFinalizePublishedV3
	TaskCandidateFinalizeFailedV3
)

type TaskCandidateResultStateV3 uint8

const (
	TaskCandidateResultAbsentV3 TaskCandidateResultStateV3 = iota
	TaskCandidateResultUnobservedV3
	TaskCandidateResultClaimedV3
	TaskCandidateResultMovedV3
	TaskCandidateResultDroppedV3
)

type TaskCandidateCauseKindV3 uint32

const (
	TaskCandidateCauseNoneV3 TaskCandidateCauseKindV3 = iota
	TaskCandidateCauseCancelledV3
)

// TaskCandidateFinalizeIdentityV3 binds the complete scheduler-owner context.
// A later native constructor must create it from its retained opaque authority.
type TaskCandidateFinalizeIdentityV3 struct {
	OwnerHandle            uint64
	TaskGeneration         uint64
	ScopeGeneration        uint64
	WorkerGeneration       uint64
	MappingGeneration      uint64
	LifecycleGeneration    uint64
	ResultDescriptorDigest [32]byte
	TransferPlanDigest     [32]byte
}

// TaskCandidateFrozenCauseV3 is the scope owner's closed first cause.
type TaskCandidateFrozenCauseV3 struct {
	Kind            TaskCandidateCauseKindV3
	ScopeGeneration uint64
	Sequence        uint64
	Detail          uint64
}

type TaskCandidateOwnedValueV3 struct {
	Pointer         uint64
	LogicalBytes    uint64
	AllocationToken uint64
}

type TaskCandidatePublicationV3 struct {
	Outcome                uint32
	OwnerHandle            uint64
	TaskGeneration         uint64
	ResultDescriptorDigest [32]byte
	TransferPlanDigest     [32]byte
	Value                  TaskCandidateOwnedValueV3
	Detail                 uint64
}

type TaskCandidateFinalizeSnapshotV3 struct {
	State           TaskCandidateFinalizeStateV3
	ResultState     TaskCandidateResultStateV3
	CandidateReady  bool
	CauseFrozen     bool
	Outcome         uint32
	OwnedBirths     uint64
	ReleaseAttempts uint64
	OwnedReleases   uint64
	OwnedMoves      uint64
}

type TaskCandidateFinalizerV3 struct {
	mu sync.Mutex

	identity        TaskCandidateFinalizeIdentityV3
	identityDigest  [32]byte
	state           TaskCandidateFinalizeStateV3
	resultState     TaskCandidateResultStateV3
	candidate       [TaskCandidateReserveBytesV3]byte
	cause           TaskCandidateFrozenCauseV3
	publication     TaskCandidatePublicationV3
	nextLease       uint64
	activeLease     uint64
	resultLease     uint64
	ownedBirths     uint64
	releaseAttempts uint64
	ownedReleases   uint64
	ownedMoves      uint64
}

type TaskCandidateFinalizeLeaseV3 struct {
	owner    *TaskCandidateFinalizerV3
	nonce    uint64
	identity [32]byte
	used     bool
}

type TaskCandidateResultLeaseV3 struct {
	owner    *TaskCandidateFinalizerV3
	nonce    uint64
	identity [32]byte
	used     bool
}

type TaskCandidateReleaseV3 func(value TaskCandidateOwnedValueV3) error

type TaskCandidatePublishV3 func(publication TaskCandidatePublicationV3) error

func NewTaskCandidateFinalizerV3(
	identity TaskCandidateFinalizeIdentityV3,
) (*TaskCandidateFinalizerV3, error) {
	if !taskCandidateFinalizeIdentityValidV3(identity) {
		return nil, ErrTaskCandidateFinalizeIdentityV3
	}
	return &TaskCandidateFinalizerV3{
		identity:       identity,
		identityDigest: taskCandidateFinalizeIdentityDigestV3(identity),
		state:          TaskCandidateFinalizeEmptyV3,
		resultState:    TaskCandidateResultAbsentV3,
		nextLease:      1,
	}, nil
}

func taskCandidateFinalizeIdentityValidV3(identity TaskCandidateFinalizeIdentityV3) bool {
	return identity.OwnerHandle >= 1 && identity.OwnerHandle <= 4_096 &&
		identity.TaskGeneration != 0 && identity.ScopeGeneration != 0 &&
		identity.WorkerGeneration != 0 && identity.MappingGeneration != 0 &&
		identity.LifecycleGeneration != 0 &&
		identity.ResultDescriptorDigest != ([32]byte{}) &&
		identity.TransferPlanDigest != ([32]byte{})
}

func taskCandidateFinalizeIdentityDigestV3(
	identity TaskCandidateFinalizeIdentityV3,
) [32]byte {
	var scalar [48]byte
	binary.LittleEndian.PutUint64(scalar[0:8], identity.OwnerHandle)
	binary.LittleEndian.PutUint64(scalar[8:16], identity.TaskGeneration)
	binary.LittleEndian.PutUint64(scalar[16:24], identity.ScopeGeneration)
	binary.LittleEndian.PutUint64(scalar[24:32], identity.WorkerGeneration)
	binary.LittleEndian.PutUint64(scalar[32:40], identity.MappingGeneration)
	binary.LittleEndian.PutUint64(scalar[40:48], identity.LifecycleGeneration)
	h := sha256.New()
	h.Write([]byte("tetra.task-candidate.finalize-identity.v3\x00"))
	h.Write(scalar[:])
	h.Write(identity.ResultDescriptorDigest[:])
	h.Write(identity.TransferPlanDigest[:])
	var result [32]byte
	copy(result[:], h.Sum(nil))
	return result
}

// CommitCandidateV3 authenticates and copies the immutable 136-byte reserve.
// The source outcome word must already be the final outcome-last commit.
func (finalizer *TaskCandidateFinalizerV3) CommitCandidateV3(
	reserve [TaskCandidateReserveBytesV3]byte,
) error {
	if finalizer == nil {
		return ErrTaskCandidateFinalizeIdentityV3
	}
	finalizer.mu.Lock()
	defer finalizer.mu.Unlock()
	if finalizer.state != TaskCandidateFinalizeEmptyV3 ||
		!taskCandidateReserveValidV3(reserve, finalizer.identity) {
		return ErrTaskCandidateFinalizeStateV3
	}
	finalizer.candidate = reserve
	finalizer.state = TaskCandidateFinalizeCandidateReadyV3
	if binary.LittleEndian.Uint32(reserve[8:12]) ==
		runtimeabi.TaskSourceCandidateSuccessV3 {
		finalizer.ownedBirths = 1
		finalizer.resultState = TaskCandidateResultUnobservedV3
	}
	return nil
}

func taskCandidateReserveValidV3(
	reserve [TaskCandidateReserveBytesV3]byte,
	identity TaskCandidateFinalizeIdentityV3,
) bool {
	if binary.LittleEndian.Uint32(reserve[0:4]) !=
		runtimeabi.TaskSourceCandidateVersionV3 ||
		binary.LittleEndian.Uint32(reserve[4:8]) !=
			runtimeabi.TaskSourceCandidateBytesV3 ||
		binary.LittleEndian.Uint32(reserve[12:16]) != 0 ||
		binary.LittleEndian.Uint64(reserve[16:24]) != identity.OwnerHandle ||
		binary.LittleEndian.Uint64(reserve[24:32]) != identity.TaskGeneration ||
		!taskCandidateBytesEqualV3(reserve[32:64], identity.ResultDescriptorDigest[:]) ||
		!taskCandidateBytesEqualV3(reserve[64:96], identity.TransferPlanDigest[:]) ||
		!taskCandidateBytesZeroV3(reserve[128:136]) {
		return false
	}
	outcome := binary.LittleEndian.Uint32(reserve[8:12])
	pointer := binary.LittleEndian.Uint64(reserve[96:104])
	logical := binary.LittleEndian.Uint64(reserve[104:112])
	token := binary.LittleEndian.Uint64(reserve[112:120])
	detail := binary.LittleEndian.Uint64(reserve[120:128])
	switch outcome {
	case runtimeabi.TaskSourceCandidateSuccessV3:
		return pointer != 0 && logical != 0 && token != 0 && detail == 0
	case runtimeabi.TaskSourceCandidateSourceFailedV3:
		return pointer == 0 && logical == 0 && token == 0 && detail != 0
	case runtimeabi.TaskSourceCandidateBuildFailedV3:
		return pointer == 0 && logical == 0 && token == 0 &&
			runtimeabi.ValidateTaskSourceBuildFailureV3(detail) == nil
	case runtimeabi.TaskSourceCandidateCancelledV3:
		return pointer == 0 && logical == 0 && token == 0 && detail != 0
	default:
		return false
	}
}

// FreezeCauseV3 closes the scope's first-cause arbitration after candidate
// commit. A cancellation cause must carry one exact nonzero detail.
func (finalizer *TaskCandidateFinalizerV3) FreezeCauseV3(
	cause TaskCandidateFrozenCauseV3,
) error {
	if finalizer == nil {
		return ErrTaskCandidateFinalizeIdentityV3
	}
	finalizer.mu.Lock()
	defer finalizer.mu.Unlock()
	if finalizer.state != TaskCandidateFinalizeCandidateReadyV3 ||
		cause.ScopeGeneration != finalizer.identity.ScopeGeneration ||
		cause.Sequence == 0 || !taskCandidateCauseValidV3(cause) {
		return ErrTaskCandidateFinalizeStateV3
	}
	finalizer.cause = cause
	finalizer.state = TaskCandidateFinalizeCauseFrozenV3
	return nil
}

func taskCandidateCauseValidV3(cause TaskCandidateFrozenCauseV3) bool {
	switch cause.Kind {
	case TaskCandidateCauseNoneV3:
		return cause.Detail == 0
	case TaskCandidateCauseCancelledV3:
		return cause.Detail != 0
	default:
		return false
	}
}

// ClaimFinalizeV3 is the sole scope-owner claim. It succeeds only after the
// immutable candidate and first cause are both closed.
func (finalizer *TaskCandidateFinalizerV3) ClaimFinalizeV3() (TaskCandidateFinalizeLeaseV3, error) {
	if finalizer == nil {
		return TaskCandidateFinalizeLeaseV3{}, ErrTaskCandidateFinalizeIdentityV3
	}
	finalizer.mu.Lock()
	defer finalizer.mu.Unlock()
	if finalizer.state != TaskCandidateFinalizeCauseFrozenV3 ||
		finalizer.activeLease != 0 || finalizer.nextLease == 0 {
		return TaskCandidateFinalizeLeaseV3{}, ErrTaskCandidateFinalizeStateV3
	}
	nonce := finalizer.nextLease
	finalizer.nextLease++
	if finalizer.nextLease == 0 {
		finalizer.state = TaskCandidateFinalizeFailedV3
		return TaskCandidateFinalizeLeaseV3{}, ErrTaskCandidateFinalizeStateV3
	}
	finalizer.activeLease = nonce
	finalizer.state = TaskCandidateFinalizeClaimedV3
	return TaskCandidateFinalizeLeaseV3{
		owner:    finalizer,
		nonce:    nonce,
		identity: finalizer.identityDigest,
	}, nil
}

// PublishFinalCandidateV3 chooses the frozen outcome. It releases an
// unselected success before it publishes cancellation or another failure.
func (finalizer *TaskCandidateFinalizerV3) PublishFinalCandidateV3(
	lease *TaskCandidateFinalizeLeaseV3,
	release TaskCandidateReleaseV3,
	publish TaskCandidatePublishV3,
) error {
	if finalizer == nil || lease == nil || release == nil || publish == nil {
		return ErrTaskCandidateFinalizeLeaseV3
	}
	finalizer.mu.Lock()
	defer finalizer.mu.Unlock()
	if !finalizer.finalizeLeaseValidLockedV3(lease) {
		return ErrTaskCandidateFinalizeLeaseV3
	}
	publication := finalizer.publicationLockedV3()
	sourceValue, sourceSuccess := finalizer.sourceValueLockedV3()
	selectedSuccess := publication.Outcome == runtimeabi.TaskSourceCandidateSuccessV3
	if sourceSuccess && !selectedSuccess {
		finalizer.releaseAttempts++
		if err := release(sourceValue); err != nil {
			finalizer.finishFailedLockedV3(lease)
			return fmt.Errorf("%w: release unselected success: %v", ErrTaskCandidateFinalizePublishV3, err)
		}
		finalizer.ownedReleases++
	}
	if err := publish(publication); err != nil {
		if sourceSuccess && selectedSuccess {
			finalizer.releaseAttempts++
			releaseErr := release(sourceValue)
			if releaseErr == nil {
				finalizer.ownedReleases++
				finalizer.resultState = TaskCandidateResultDroppedV3
			}
			finalizer.finishFailedLockedV3(lease)
			if releaseErr != nil {
				return errors.Join(
					fmt.Errorf("%w: %v", ErrTaskCandidateFinalizePublishV3, err),
					fmt.Errorf("release after publication refusal: %w", releaseErr),
				)
			}
			return fmt.Errorf("%w: %v", ErrTaskCandidateFinalizePublishV3, err)
		}
		finalizer.finishFailedLockedV3(lease)
		return fmt.Errorf("%w: %v", ErrTaskCandidateFinalizePublishV3, err)
	}
	lease.used = true
	finalizer.activeLease = 0
	finalizer.publication = publication
	finalizer.state = TaskCandidateFinalizePublishedV3
	if selectedSuccess {
		finalizer.resultState = TaskCandidateResultUnobservedV3
	} else if sourceSuccess {
		finalizer.resultState = TaskCandidateResultDroppedV3
	} else {
		finalizer.resultState = TaskCandidateResultAbsentV3
	}
	return nil
}

func (finalizer *TaskCandidateFinalizerV3) finalizeLeaseValidLockedV3(
	lease *TaskCandidateFinalizeLeaseV3,
) bool {
	return finalizer.state == TaskCandidateFinalizeClaimedV3 && !lease.used &&
		lease.owner == finalizer && lease.nonce != 0 &&
		lease.nonce == finalizer.activeLease && lease.identity == finalizer.identityDigest
}

func (finalizer *TaskCandidateFinalizerV3) finishFailedLockedV3(
	lease *TaskCandidateFinalizeLeaseV3,
) {
	lease.used = true
	finalizer.activeLease = 0
	finalizer.state = TaskCandidateFinalizeFailedV3
	if finalizer.ownedBirths == finalizer.ownedReleases {
		finalizer.resultState = TaskCandidateResultDroppedV3
	}
}

func (finalizer *TaskCandidateFinalizerV3) publicationLockedV3() TaskCandidatePublicationV3 {
	outcome := binary.LittleEndian.Uint32(finalizer.candidate[8:12])
	detail := binary.LittleEndian.Uint64(finalizer.candidate[120:128])
	value, success := finalizer.sourceValueLockedV3()
	if finalizer.cause.Kind == TaskCandidateCauseCancelledV3 {
		outcome = runtimeabi.TaskSourceCandidateCancelledV3
		detail = finalizer.cause.Detail
		value = TaskCandidateOwnedValueV3{}
	} else if !success {
		value = TaskCandidateOwnedValueV3{}
	}
	return TaskCandidatePublicationV3{
		Outcome:                outcome,
		OwnerHandle:            finalizer.identity.OwnerHandle,
		TaskGeneration:         finalizer.identity.TaskGeneration,
		ResultDescriptorDigest: finalizer.identity.ResultDescriptorDigest,
		TransferPlanDigest:     finalizer.identity.TransferPlanDigest,
		Value:                  value,
		Detail:                 detail,
	}
}

func (finalizer *TaskCandidateFinalizerV3) sourceValueLockedV3() (TaskCandidateOwnedValueV3, bool) {
	if binary.LittleEndian.Uint32(finalizer.candidate[8:12]) !=
		runtimeabi.TaskSourceCandidateSuccessV3 {
		return TaskCandidateOwnedValueV3{}, false
	}
	return TaskCandidateOwnedValueV3{
		Pointer:         binary.LittleEndian.Uint64(finalizer.candidate[96:104]),
		LogicalBytes:    binary.LittleEndian.Uint64(finalizer.candidate[104:112]),
		AllocationToken: binary.LittleEndian.Uint64(finalizer.candidate[112:120]),
	}, true
}

// ClaimResultV3 starts a single-use caller move only after external
// capacity, budget and destination checks have passed.
func (finalizer *TaskCandidateFinalizerV3) ClaimResultV3() (TaskCandidateResultLeaseV3, error) {
	if finalizer == nil {
		return TaskCandidateResultLeaseV3{}, ErrTaskCandidateFinalizeIdentityV3
	}
	finalizer.mu.Lock()
	defer finalizer.mu.Unlock()
	if finalizer.state != TaskCandidateFinalizePublishedV3 ||
		finalizer.resultState != TaskCandidateResultUnobservedV3 ||
		finalizer.resultLease != 0 || finalizer.nextLease == 0 {
		return TaskCandidateResultLeaseV3{}, ErrTaskCandidateFinalizeStateV3
	}
	nonce := finalizer.nextLease
	finalizer.nextLease++
	if finalizer.nextLease == 0 {
		finalizer.state = TaskCandidateFinalizeFailedV3
		return TaskCandidateResultLeaseV3{}, ErrTaskCandidateFinalizeStateV3
	}
	finalizer.resultLease = nonce
	finalizer.resultState = TaskCandidateResultClaimedV3
	return TaskCandidateResultLeaseV3{
		owner:    finalizer,
		nonce:    nonce,
		identity: finalizer.identityDigest,
	}, nil
}

// AbortPublishedResultClaimV3 preserves the same Task result after BUSY or
// another precommit refusal. No ownership moved.
func (finalizer *TaskCandidateFinalizerV3) AbortPublishedResultClaimV3(
	lease *TaskCandidateResultLeaseV3,
) error {
	if finalizer == nil || lease == nil {
		return ErrTaskCandidateFinalizeLeaseV3
	}
	finalizer.mu.Lock()
	defer finalizer.mu.Unlock()
	if !finalizer.resultLeaseValidLockedV3(lease) {
		return ErrTaskCandidateFinalizeLeaseV3
	}
	lease.used = true
	finalizer.resultLease = 0
	finalizer.resultState = TaskCandidateResultUnobservedV3
	return nil
}

// CommitPublishedResultMoveV3 transfers the exact physical token once.
func (finalizer *TaskCandidateFinalizerV3) CommitPublishedResultMoveV3(
	lease *TaskCandidateResultLeaseV3,
) (TaskCandidateOwnedValueV3, error) {
	if finalizer == nil || lease == nil {
		return TaskCandidateOwnedValueV3{}, ErrTaskCandidateFinalizeLeaseV3
	}
	finalizer.mu.Lock()
	defer finalizer.mu.Unlock()
	if !finalizer.resultLeaseValidLockedV3(lease) {
		return TaskCandidateOwnedValueV3{}, ErrTaskCandidateFinalizeLeaseV3
	}
	value := finalizer.publication.Value
	if value.Pointer == 0 || value.LogicalBytes == 0 || value.AllocationToken == 0 {
		return TaskCandidateOwnedValueV3{}, ErrTaskCandidateFinalizeStateV3
	}
	lease.used = true
	finalizer.resultLease = 0
	finalizer.resultState = TaskCandidateResultMovedV3
	finalizer.ownedMoves++
	return value, nil
}

func (finalizer *TaskCandidateFinalizerV3) resultLeaseValidLockedV3(
	lease *TaskCandidateResultLeaseV3,
) bool {
	return finalizer.state == TaskCandidateFinalizePublishedV3 &&
		finalizer.resultState == TaskCandidateResultClaimedV3 && !lease.used &&
		lease.owner == finalizer && lease.nonce != 0 &&
		lease.nonce == finalizer.resultLease && lease.identity == finalizer.identityDigest
}

// DropUnobservedResultV3 releases only a result that never moved to a caller.
func (finalizer *TaskCandidateFinalizerV3) DropUnobservedResultV3(
	release TaskCandidateReleaseV3,
) error {
	if finalizer == nil || release == nil {
		return ErrTaskCandidateFinalizeIdentityV3
	}
	finalizer.mu.Lock()
	defer finalizer.mu.Unlock()
	if finalizer.state != TaskCandidateFinalizePublishedV3 ||
		finalizer.resultState != TaskCandidateResultUnobservedV3 ||
		finalizer.resultLease != 0 {
		return ErrTaskCandidateFinalizeStateV3
	}
	if err := release(finalizer.publication.Value); err != nil {
		finalizer.releaseAttempts++
		finalizer.state = TaskCandidateFinalizeFailedV3
		return err
	}
	finalizer.releaseAttempts++
	finalizer.ownedReleases++
	finalizer.resultState = TaskCandidateResultDroppedV3
	return nil
}

func (finalizer *TaskCandidateFinalizerV3) SnapshotV3() TaskCandidateFinalizeSnapshotV3 {
	if finalizer == nil {
		return TaskCandidateFinalizeSnapshotV3{}
	}
	finalizer.mu.Lock()
	defer finalizer.mu.Unlock()
	return TaskCandidateFinalizeSnapshotV3{
		State:           finalizer.state,
		ResultState:     finalizer.resultState,
		CandidateReady:  finalizer.state >= TaskCandidateFinalizeCandidateReadyV3,
		CauseFrozen:     finalizer.state >= TaskCandidateFinalizeCauseFrozenV3,
		Outcome:         finalizer.publication.Outcome,
		OwnedBirths:     finalizer.ownedBirths,
		ReleaseAttempts: finalizer.releaseAttempts,
		OwnedReleases:   finalizer.ownedReleases,
		OwnedMoves:      finalizer.ownedMoves,
	}
}

func taskCandidateBytesEqualV3(left, right []byte) bool {
	if len(left) != len(right) {
		return false
	}
	var different byte
	for index := range left {
		different |= left[index] ^ right[index]
	}
	return different == 0
}

func taskCandidateBytesZeroV3(values []byte) bool {
	for _, value := range values {
		if value != 0 {
			return false
		}
	}
	return true
}
