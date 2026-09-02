package surfaceplan

import (
	"errors"
	"fmt"
	"math"
	"sync"

	"tetra_language/compiler/internal/runtimeabi"
)

const (
	SurfaceExecutionABIVersionV1 = 1

	SurfaceBatchJobBytesV1                = 256
	SurfaceBatchJobAlignV1                = 64
	SurfaceLaneViewBytesV1                = 128
	SurfaceLaneViewAlignV1                = 64
	SurfaceCompletionBytesV1              = 128
	SurfaceCompletionAlignV1              = 64
	SurfaceCoordinatorContinuationBytesV1 = 128
	SurfaceCoordinatorContinuationAlignV1 = 64
	SurfaceFrameLeaseBytesV1              = 128
	SurfaceFrameLeaseAlignV1              = 64

	SurfaceMaximumLanesV1       uint32 = 4
	SurfaceMaximumWorkersV1     uint32 = 64
	SurfaceCoordinatorWorkerV1  uint32 = 1
	SurfaceSliceMaximumPixelsV1 uint32 = 1024
	SurfaceSliceMaximumIRV1     uint32 = 4096
	SurfaceScratchMaximumV1     uint64 = 8_388_608
	SurfacePageBytesV1          uint64 = 4096
)

type SurfaceCompletionStateV1 uint32

const (
	SurfaceCompletionInitV1 SurfaceCompletionStateV1 = iota
	SurfaceCompletionRunningV1
	SurfaceCompletionPartialV1
	SurfaceCompletionDoneV1
	SurfaceCompletionFailedV1
	SurfaceCompletionCanceledV1
)

const SurfaceCompletionOutputDigestValidV1 uint32 = 1

type SurfaceContinuationStateV1 uint8

const (
	SurfaceContinuationIdleV1 SurfaceContinuationStateV1 = iota
	SurfaceContinuationParkedV1
	SurfaceContinuationReadyV1
	SurfaceContinuationResumingV1
	SurfaceContinuationCancelingV1
	SurfaceContinuationClosedV1
	SurfaceContinuationRetiredV1
)

const surfaceContinuationMaximumEpochV1 = (uint64(1) << 48) - 1

type SurfaceFrameLeaseStateV1 uint16

const (
	SurfaceFrameLeaseFreeV1 SurfaceFrameLeaseStateV1 = iota
	SurfaceFrameLeaseBuildingV1
	SurfaceFrameLeaseSealingV1
	SurfaceFrameLeaseSealedV1
	SurfaceFrameLeaseInFlightV1
	SurfaceFrameLeaseAckedV1
	SurfaceFrameLeaseCanceledV1
	SurfaceFrameLeaseDeadV1
)

type SurfaceFrameLeaseFlagV1 uint16

const (
	SurfaceFrameLeaseWriteMappingOwnedV1 SurfaceFrameLeaseFlagV1 = 1 << iota
	SurfaceFrameLeaseScrubRequiredV1
	SurfaceFrameLeaseTransferClaimedV1
	SurfaceFrameLeaseRemoteOwnedV1
	SurfaceFrameLeaseRetiredV1
)

type SurfaceCancelStateV1 uint32

const (
	SurfaceCancelRunningV1 SurfaceCancelStateV1 = iota
	SurfaceCancelUserV1
	SurfaceCancelDomainCloseV1
	SurfaceCancelShutdownV1
	SurfaceCancelDeadlineV1
)

type SurfaceStatusV1 int32

const (
	SurfaceStatusOKV1 SurfaceStatusV1 = iota
	SurfaceStatusLayerDepthV1
	SurfaceStatusScratchLimitV1
	SurfaceStatusProcessLimitV1
	SurfaceStatusGPULimitV1
	SurfaceStatusHostDeadV1
	SurfaceStatusDeviceLostV1
	SurfaceStatusEventOverflowV1
	SurfaceStatusPrivacyDeniedV1
	SurfaceStatusABIMismatchV1
	SurfaceStatusStaleGenerationV1
	SurfaceStatusCanceledV1
	SurfaceStatusDeadlineV1
	SurfaceStatusUnsupportedV1
	SurfaceStatusCorruptV1
	SurfaceStatusInvalidV1
	SurfaceStatusOSErrorV1
)

func SurfaceStatusToExecStatusV1(status SurfaceStatusV1) (runtimeabi.ExecStatusV1, error) {
	switch status {
	case SurfaceStatusOKV1:
		return runtimeabi.ExecStatusOKV1, nil
	case SurfaceStatusLayerDepthV1, SurfaceStatusInvalidV1:
		return runtimeabi.ExecStatusInvalidArgumentV1, nil
	case SurfaceStatusScratchLimitV1, SurfaceStatusProcessLimitV1,
		SurfaceStatusGPULimitV1, SurfaceStatusEventOverflowV1:
		return runtimeabi.ExecStatusResourceExhaustedV1, nil
	case SurfaceStatusHostDeadV1, SurfaceStatusDeviceLostV1:
		return runtimeabi.ExecStatusWorkerFailedV1, nil
	case SurfaceStatusPrivacyDeniedV1:
		return runtimeabi.ExecStatusDomainClosedV1, nil
	case SurfaceStatusABIMismatchV1:
		return runtimeabi.ExecStatusABIMismatchV1, nil
	case SurfaceStatusStaleGenerationV1:
		return runtimeabi.ExecStatusStaleHandleV1, nil
	case SurfaceStatusCanceledV1:
		return runtimeabi.ExecStatusCanceledV1, nil
	case SurfaceStatusDeadlineV1:
		return runtimeabi.ExecStatusDeadlineExceededV1, nil
	case SurfaceStatusUnsupportedV1:
		return runtimeabi.ExecStatusUnsupportedV1, nil
	case SurfaceStatusCorruptV1:
		return runtimeabi.ExecStatusCorruptV1, nil
	case SurfaceStatusOSErrorV1:
		return runtimeabi.ExecStatusOSErrorV1, nil
	default:
		return runtimeabi.ExecStatusInvalidArgumentV1,
			fmt.Errorf("SURFACEKERNEL1000 unknown Surface status %d", status)
	}
}

type SurfaceBatchJobV1 struct {
	ABIVersion               uint32
	StructBytes              uint32
	Generation               uint64
	DescriptorContractDigest [32]byte
	PlanDigest               [32]byte
	TopologyGeneration       uint64
	DomainHandle             uint64
	BatchID                  uint32
	TerminalPassID           uint32
	EntryID                  uint32
	LaneCount                uint32
	PlanPtr                  uint64
	PlanBytes                uint64
	LaneViewsPtr             uint64
	LaneViewsBytes           uint64
	CompletionsPtr           uint64
	CompletionsBytes         uint64
	CancelStatePtr           uint64
	CancelGeneration         uint64
	CacheSnapshotGeneration  uint64
	Flags                    uint32
	ReservedZero             uint32
	ImmutableInputDigest     [32]byte
	NestedInputsDigest       [32]byte
}

type SurfaceLaneViewV1 struct {
	ABIVersion          uint32
	StructBytes         uint32
	Generation          uint64
	BatchID             uint32
	LaneID              uint32
	FirstNode           uint32
	NodeCount           uint32
	PlanPtr             uint64
	PlanBytes           uint64
	ImmutableInputPtr   uint64
	ImmutableInputBytes uint64
	CacheSnapshotPtr    uint64
	CacheSnapshotBytes  uint64
	ScratchPtr          uint64
	ScratchBytes        uint64
	OutputPtr           uint64
	OutputBytes         uint64
	CompletionPtr       uint64
	RequiredWorkerID    uint32
	ReservedZero        uint32
}

type SurfaceCompletionV1 struct {
	ABIVersion         uint32
	StructBytes        uint32
	Generation         uint64
	BatchID            uint32
	LaneID             uint32
	State              uint32
	Status             int32
	Detail             uint32
	Flags              uint32
	CompletedNodeCount uint32
	CursorNodeOffset   uint32
	CursorPixelOffset  uint32
	SliceCount         uint32
	WrittenBytes       uint64
	OutputDigest       [32]byte
	DiagnosticID       uint32
	ExecutingWorkerID  uint32
	ContinuationEpoch  uint64
	ReservedZero       [16]byte
}

type SurfaceCoordinatorContinuationV1 struct {
	ABIVersion        uint32
	StructBytes       uint32
	Generation        uint64
	Control           uint64
	ExpectedLanes     uint32
	TerminalLanes     uint32
	JoinOwnerWorkerID uint32
	ReservedZero0     uint32
	DomainHandle      uint64
	TicketHandle      uint64
	BatchID           uint32
	TerminalPassID    uint32
	PlanDigest        [32]byte
	FrameLeaseHandle  uint64
	ResultStatus      int32
	ResultDetail      uint32
	ReservedZero1     [16]byte
}

type SurfaceFrameLeaseV1 struct {
	ABIVersion                 uint32
	StructBytes                uint32
	Control                    uint64
	WindowHandle               uint64
	FrameGeneration            uint64
	TransientDataFDLeaseHandle uint64
	MappingPtr                 uint64
	MappingBytes               uint64
	PixelBytes                 uint64
	ContentDigest              [32]byte
	PrivacyDescriptorDigest    [32]byte
}

func PackSurfaceContinuationControlV1(
	state SurfaceContinuationStateV1,
	epoch uint64,
) (uint64, bool) {
	if state > SurfaceContinuationRetiredV1 || epoch == 0 ||
		epoch > surfaceContinuationMaximumEpochV1 {
		return 0, false
	}
	return epoch<<16 | uint64(state), true
}

func UnpackSurfaceContinuationControlV1(word uint64) (
	SurfaceContinuationStateV1,
	uint64,
	bool,
) {
	state := SurfaceContinuationStateV1(word & 0xff)
	epoch := word >> 16
	if word&0xff00 != 0 || state > SurfaceContinuationRetiredV1 ||
		epoch == 0 || epoch > surfaceContinuationMaximumEpochV1 {
		return 0, 0, false
	}
	return state, epoch, true
}

func RecycleSurfaceContinuationControlV1(control uint64) (uint64, bool) {
	state, epoch, ok := UnpackSurfaceContinuationControlV1(control)
	if !ok || state != SurfaceContinuationClosedV1 {
		return 0, false
	}
	if epoch == surfaceContinuationMaximumEpochV1 {
		return PackSurfaceContinuationControlV1(SurfaceContinuationRetiredV1, epoch)
	}
	return PackSurfaceContinuationControlV1(SurfaceContinuationIdleV1, epoch+1)
}

func PackSurfaceFrameLeaseControlV1(
	state SurfaceFrameLeaseStateV1,
	flags SurfaceFrameLeaseFlagV1,
	generation uint32,
) (uint64, bool) {
	if generation == 0 || !surfaceFrameLeaseFlagsValidV1(state, flags) {
		return 0, false
	}
	return uint64(generation)<<32 | uint64(flags)<<16 | uint64(state), true
}

func UnpackSurfaceFrameLeaseControlV1(word uint64) (
	SurfaceFrameLeaseStateV1,
	SurfaceFrameLeaseFlagV1,
	uint32,
	bool,
) {
	state := SurfaceFrameLeaseStateV1(word & 0xffff)
	flags := SurfaceFrameLeaseFlagV1((word >> 16) & 0xffff)
	generation := uint32(word >> 32)
	if generation == 0 || !surfaceFrameLeaseFlagsValidV1(state, flags) {
		return 0, 0, 0, false
	}
	return state, flags, generation, true
}

func surfaceFrameLeaseFlagsValidV1(
	state SurfaceFrameLeaseStateV1,
	flags SurfaceFrameLeaseFlagV1,
) bool {
	writeScrub := SurfaceFrameLeaseWriteMappingOwnedV1 | SurfaceFrameLeaseScrubRequiredV1
	switch state {
	case SurfaceFrameLeaseFreeV1, SurfaceFrameLeaseSealedV1, SurfaceFrameLeaseAckedV1:
		return flags == 0
	case SurfaceFrameLeaseBuildingV1:
		return flags == writeScrub
	case SurfaceFrameLeaseSealingV1, SurfaceFrameLeaseCanceledV1:
		return flags == writeScrub || flags == 0
	case SurfaceFrameLeaseInFlightV1:
		return flags == SurfaceFrameLeaseTransferClaimedV1 || flags == SurfaceFrameLeaseRemoteOwnedV1
	case SurfaceFrameLeaseDeadV1:
		return flags == 0 || flags == SurfaceFrameLeaseRetiredV1
	default:
		return false
	}
}

func ValidSurfaceFrameLeaseTransitionV1(from, to uint64) bool {
	fromState, fromFlags, fromGeneration, fromOK := UnpackSurfaceFrameLeaseControlV1(from)
	toState, toFlags, toGeneration, toOK := UnpackSurfaceFrameLeaseControlV1(to)
	if !fromOK || !toOK {
		return false
	}
	same := fromGeneration == toGeneration
	next := fromGeneration != math.MaxUint32 && toGeneration == fromGeneration+1
	writeScrub := SurfaceFrameLeaseWriteMappingOwnedV1 | SurfaceFrameLeaseScrubRequiredV1
	switch fromState {
	case SurfaceFrameLeaseFreeV1:
		return same && fromFlags == 0 && toState == SurfaceFrameLeaseBuildingV1 && toFlags == writeScrub
	case SurfaceFrameLeaseBuildingV1:
		return same && fromFlags == writeScrub &&
			((toState == SurfaceFrameLeaseSealingV1 && toFlags == writeScrub) ||
				(toState == SurfaceFrameLeaseCanceledV1 && toFlags == writeScrub))
	case SurfaceFrameLeaseSealingV1:
		return same && ((fromFlags == writeScrub &&
			toState == SurfaceFrameLeaseSealingV1 && toFlags == 0) ||
			(fromFlags == 0 && ((toState == SurfaceFrameLeaseSealedV1 && toFlags == 0) ||
				(toState == SurfaceFrameLeaseCanceledV1 && toFlags == 0))))
	case SurfaceFrameLeaseSealedV1:
		return same && fromFlags == 0 && toState == SurfaceFrameLeaseInFlightV1 &&
			toFlags == SurfaceFrameLeaseTransferClaimedV1
	case SurfaceFrameLeaseInFlightV1:
		if !same {
			return false
		}
		if fromFlags == SurfaceFrameLeaseTransferClaimedV1 {
			return (toState == SurfaceFrameLeaseCanceledV1 && toFlags == 0) ||
				(toState == SurfaceFrameLeaseInFlightV1 && toFlags == SurfaceFrameLeaseRemoteOwnedV1)
		}
		return fromFlags == SurfaceFrameLeaseRemoteOwnedV1 &&
			((toState == SurfaceFrameLeaseAckedV1 || toState == SurfaceFrameLeaseDeadV1) && toFlags == 0)
	case SurfaceFrameLeaseCanceledV1:
		if fromFlags == writeScrub {
			return same && toState == SurfaceFrameLeaseCanceledV1 && toFlags == 0
		}
		return fromFlags == 0 && ((next && toState == SurfaceFrameLeaseFreeV1 && toFlags == 0) ||
			(fromGeneration == math.MaxUint32 && same && toState == SurfaceFrameLeaseDeadV1 &&
				toFlags == SurfaceFrameLeaseRetiredV1))
	case SurfaceFrameLeaseAckedV1:
		return fromFlags == 0 && ((next && toState == SurfaceFrameLeaseFreeV1 && toFlags == 0) ||
			(fromGeneration == math.MaxUint32 && same && toState == SurfaceFrameLeaseDeadV1 &&
				toFlags == SurfaceFrameLeaseRetiredV1))
	default:
		return false
	}
}

func SurfaceLaneWorkerAssignmentsV1(pLive, laneCount uint32) ([]uint32, error) {
	if pLive == 0 || pLive > SurfaceMaximumWorkersV1 || laneCount == 0 ||
		laneCount > SurfaceMaximumLanesV1 || laneCount > pLive {
		return nil, fmt.Errorf("SURFACEKERNEL1001 invalid P_live/lane_count %d/%d", pLive, laneCount)
	}
	workers := make([]uint32, laneCount)
	for lane := range workers {
		workers[lane] = uint32(lane) + 1
	}
	return workers, nil
}

type SurfaceFatalCorruptionV1 struct {
	Detail string
}

func (err *SurfaceFatalCorruptionV1) Error() string {
	return fmt.Sprintf("SURFACEKERNEL1070 authenticated corruption (exit_group 70): %s", err.Detail)
}

func IsSurfaceFatalCorruptionV1(err error) bool {
	var fatal *SurfaceFatalCorruptionV1
	return errors.As(err, &fatal)
}

type SurfaceBatchLifecycleConfigV1 struct {
	Generation       uint64
	Epoch            uint64
	DomainHandle     uint64
	TicketHandle     uint64
	BatchID          uint32
	TerminalPassID   uint32
	PlanDigest       [32]byte
	FrameLeaseHandle uint64
	LaneWorkers      []uint32
}

type SurfaceLaneResultV1 struct {
	Status         SurfaceStatusV1
	Detail         uint32
	WrittenBytes   uint64
	CompletedNodes uint32
	OutputDigest   [32]byte
}

type surfaceLaneLifecycleV1 struct {
	state    SurfaceCompletionStateV1
	worker   uint32
	epoch    uint64
	terminal bool
	result   SurfaceLaneResultV1
}

type SurfaceBatchLifecycleSnapshotV1 struct {
	Control       uint64
	TerminalLanes uint32
	ExpectedLanes uint32
	WakeCount     uint32
	CancelState   uint32
	Joined        bool
}

type SurfaceBatchLifecycleV1 struct {
	mu sync.Mutex

	config       SurfaceBatchLifecycleConfigV1
	continuation SurfaceCoordinatorContinuationV1
	lanes        []surfaceLaneLifecycleV1
	cancelState  SurfaceCancelStateV1
	wakeCount    uint32
	joined       bool
}

func NewSurfaceBatchLifecycleV1(
	config SurfaceBatchLifecycleConfigV1,
) (*SurfaceBatchLifecycleV1, error) {
	if config.Generation == 0 || config.DomainHandle == 0 || config.TicketHandle == 0 ||
		config.Epoch == 0 || config.Epoch > surfaceContinuationMaximumEpochV1 ||
		len(config.LaneWorkers) == 0 || len(config.LaneWorkers) > int(SurfaceMaximumLanesV1) {
		return nil, fmt.Errorf("SURFACEKERNEL1002 invalid batch lifecycle identity")
	}
	for lane, worker := range config.LaneWorkers {
		if worker != uint32(lane)+1 {
			return nil, fmt.Errorf("SURFACEKERNEL1003 noncanonical lane assignment")
		}
	}
	control, _ := PackSurfaceContinuationControlV1(SurfaceContinuationParkedV1, config.Epoch)
	lifecycle := &SurfaceBatchLifecycleV1{
		config:      config,
		lanes:       make([]surfaceLaneLifecycleV1, len(config.LaneWorkers)),
		cancelState: SurfaceCancelRunningV1,
		continuation: SurfaceCoordinatorContinuationV1{
			ABIVersion:        SurfaceExecutionABIVersionV1,
			StructBytes:       SurfaceCoordinatorContinuationBytesV1,
			Generation:        config.Generation,
			Control:           control,
			ExpectedLanes:     uint32(len(config.LaneWorkers)),
			JoinOwnerWorkerID: SurfaceCoordinatorWorkerV1,
			DomainHandle:      config.DomainHandle,
			TicketHandle:      config.TicketHandle,
			BatchID:           config.BatchID,
			TerminalPassID:    config.TerminalPassID,
			PlanDigest:        config.PlanDigest,
			FrameLeaseHandle:  config.FrameLeaseHandle,
		},
	}
	return lifecycle, nil
}

func (lifecycle *SurfaceBatchLifecycleV1) validateEpochLockedV1(epoch uint64) error {
	state, activeEpoch, ok := UnpackSurfaceContinuationControlV1(lifecycle.continuation.Control)
	if !ok || state == SurfaceContinuationRetiredV1 || activeEpoch != epoch {
		return fmt.Errorf("SURFACEKERNEL1004 stale continuation epoch")
	}
	return nil
}

func (lifecycle *SurfaceBatchLifecycleV1) StartLaneV1(lane, worker uint32, epoch uint64) error {
	if lifecycle == nil {
		return fmt.Errorf("SURFACEKERNEL1005 missing batch lifecycle")
	}
	lifecycle.mu.Lock()
	defer lifecycle.mu.Unlock()
	if err := lifecycle.validateEpochLockedV1(epoch); err != nil {
		return err
	}
	if lane >= uint32(len(lifecycle.lanes)) {
		return fmt.Errorf("SURFACEKERNEL1006 lane is outside the batch")
	}
	if worker != lifecycle.config.LaneWorkers[lane] {
		return &SurfaceFatalCorruptionV1{Detail: "physical worker substituted for assigned lane"}
	}
	entry := &lifecycle.lanes[lane]
	if entry.state != SurfaceCompletionInitV1 || entry.terminal {
		return &SurfaceFatalCorruptionV1{Detail: "lane executed twice"}
	}
	if lifecycle.cancelState != SurfaceCancelRunningV1 {
		return fmt.Errorf("SURFACEKERNEL1007 canceled lane cannot start")
	}
	entry.state = SurfaceCompletionRunningV1
	entry.worker = worker
	entry.epoch = epoch
	return nil
}

func (lifecycle *SurfaceBatchLifecycleV1) CompleteLaneV1(
	lane, worker uint32,
	epoch uint64,
	result SurfaceLaneResultV1,
) error {
	if lifecycle == nil {
		return fmt.Errorf("SURFACEKERNEL1008 missing batch lifecycle")
	}
	lifecycle.mu.Lock()
	defer lifecycle.mu.Unlock()
	if err := lifecycle.validateEpochLockedV1(epoch); err != nil {
		return err
	}
	if lane >= uint32(len(lifecycle.lanes)) {
		return fmt.Errorf("SURFACEKERNEL1009 lane is outside the batch")
	}
	entry := &lifecycle.lanes[lane]
	if entry.worker != worker || entry.epoch != epoch || worker != lifecycle.config.LaneWorkers[lane] {
		return &SurfaceFatalCorruptionV1{Detail: "lane completion worker or epoch substituted"}
	}
	if entry.state != SurfaceCompletionRunningV1 || entry.terminal {
		return &SurfaceFatalCorruptionV1{Detail: "lane published more than one terminal completion"}
	}
	switch result.Status {
	case SurfaceStatusOKV1:
		if result.WrittenBytes == 0 || result.CompletedNodes == 0 || result.OutputDigest == ([32]byte{}) {
			return fmt.Errorf("SURFACEKERNEL1010 successful lane result is incomplete")
		}
		entry.state = SurfaceCompletionDoneV1
	case SurfaceStatusCanceledV1:
		if lifecycle.cancelState == SurfaceCancelRunningV1 {
			return fmt.Errorf("SURFACEKERNEL1011 lane claimed cancellation without a cancel state")
		}
		entry.state = SurfaceCompletionCanceledV1
	default:
		if result.Status < SurfaceStatusLayerDepthV1 || result.Status > SurfaceStatusOSErrorV1 {
			return fmt.Errorf("SURFACEKERNEL1012 unknown lane status")
		}
		entry.state = SurfaceCompletionFailedV1
	}
	entry.result = result
	return lifecycle.terminalLaneLockedV1(entry)
}

func (lifecycle *SurfaceBatchLifecycleV1) terminalLaneLockedV1(
	entry *surfaceLaneLifecycleV1,
) error {
	if entry.terminal {
		return &SurfaceFatalCorruptionV1{Detail: "terminal lane count incremented twice"}
	}
	entry.terminal = true
	if lifecycle.continuation.TerminalLanes == math.MaxUint32 {
		return &SurfaceFatalCorruptionV1{Detail: "terminal lane count overflow"}
	}
	lifecycle.continuation.TerminalLanes++
	if lifecycle.continuation.TerminalLanes != lifecycle.continuation.ExpectedLanes {
		return nil
	}
	state, epoch, ok := UnpackSurfaceContinuationControlV1(lifecycle.continuation.Control)
	if !ok || (state != SurfaceContinuationParkedV1 && state != SurfaceContinuationCancelingV1) {
		return &SurfaceFatalCorruptionV1{Detail: "last lane observed an invalid continuation state"}
	}
	ready, _ := PackSurfaceContinuationControlV1(SurfaceContinuationReadyV1, epoch)
	lifecycle.continuation.Control = ready
	lifecycle.wakeCount++
	if lifecycle.wakeCount != 1 {
		return &SurfaceFatalCorruptionV1{Detail: "coordinator wake was published more than once"}
	}
	return nil
}

func (lifecycle *SurfaceBatchLifecycleV1) CancelV1(
	generation, epoch uint64,
	reason SurfaceCancelStateV1,
) error {
	if lifecycle == nil {
		return fmt.Errorf("SURFACEKERNEL1013 missing batch lifecycle")
	}
	lifecycle.mu.Lock()
	defer lifecycle.mu.Unlock()
	if generation != lifecycle.config.Generation {
		return fmt.Errorf("SURFACEKERNEL1014 stale cancel generation")
	}
	if err := lifecycle.validateEpochLockedV1(epoch); err != nil {
		return err
	}
	if reason < SurfaceCancelUserV1 || reason > SurfaceCancelDeadlineV1 ||
		lifecycle.cancelState != SurfaceCancelRunningV1 {
		return fmt.Errorf("SURFACEKERNEL1015 invalid or duplicate cancellation")
	}
	state, activeEpoch, _ := UnpackSurfaceContinuationControlV1(lifecycle.continuation.Control)
	if state == SurfaceContinuationParkedV1 {
		canceling, _ := PackSurfaceContinuationControlV1(SurfaceContinuationCancelingV1, activeEpoch)
		lifecycle.continuation.Control = canceling
	} else if state != SurfaceContinuationReadyV1 && state != SurfaceContinuationResumingV1 {
		return fmt.Errorf("SURFACEKERNEL1016 continuation cannot accept cancellation")
	}
	lifecycle.cancelState = reason
	for index := range lifecycle.lanes {
		entry := &lifecycle.lanes[index]
		if entry.state != SurfaceCompletionInitV1 || entry.terminal {
			continue
		}
		entry.state = SurfaceCompletionCanceledV1
		entry.worker = lifecycle.config.LaneWorkers[index]
		entry.epoch = epoch
		entry.result.Status = SurfaceStatusCanceledV1
		if err := lifecycle.terminalLaneLockedV1(entry); err != nil {
			return err
		}
	}
	return nil
}

func (lifecycle *SurfaceBatchLifecycleV1) JoinV1(worker uint32, epoch uint64) error {
	if lifecycle == nil {
		return fmt.Errorf("SURFACEKERNEL1017 missing batch lifecycle")
	}
	lifecycle.mu.Lock()
	defer lifecycle.mu.Unlock()
	if worker != SurfaceCoordinatorWorkerV1 {
		return fmt.Errorf("SURFACEKERNEL1018 only worker 1 can join a Surface ticket")
	}
	if lifecycle.joined {
		return fmt.Errorf("SURFACEKERNEL1019 Surface ticket already joined")
	}
	state, activeEpoch, ok := UnpackSurfaceContinuationControlV1(lifecycle.continuation.Control)
	if !ok || activeEpoch != epoch || state != SurfaceContinuationReadyV1 ||
		lifecycle.continuation.TerminalLanes != lifecycle.continuation.ExpectedLanes {
		return fmt.Errorf("SURFACEKERNEL1020 Surface join is not ready")
	}
	resuming, _ := PackSurfaceContinuationControlV1(SurfaceContinuationResumingV1, epoch)
	lifecycle.continuation.Control = resuming
	resultStatus := SurfaceStatusOKV1
	for index := range lifecycle.lanes {
		entry := lifecycle.lanes[index]
		if !entry.terminal || (entry.state != SurfaceCompletionDoneV1 &&
			entry.state != SurfaceCompletionFailedV1 && entry.state != SurfaceCompletionCanceledV1) {
			return &SurfaceFatalCorruptionV1{Detail: "join observed a nonterminal lane"}
		}
		if entry.state == SurfaceCompletionCanceledV1 {
			resultStatus = SurfaceStatusCanceledV1
		} else if entry.state == SurfaceCompletionFailedV1 && resultStatus == SurfaceStatusOKV1 {
			resultStatus = entry.result.Status
		}
	}
	lifecycle.continuation.ResultStatus = int32(resultStatus)
	closed, _ := PackSurfaceContinuationControlV1(SurfaceContinuationClosedV1, epoch)
	lifecycle.continuation.Control = closed
	lifecycle.joined = true
	return nil
}

func (lifecycle *SurfaceBatchLifecycleV1) RecycleV1(worker uint32, epoch uint64) error {
	if lifecycle == nil {
		return fmt.Errorf("SURFACEKERNEL1021 missing batch lifecycle")
	}
	lifecycle.mu.Lock()
	defer lifecycle.mu.Unlock()
	if worker != SurfaceCoordinatorWorkerV1 || !lifecycle.joined {
		return fmt.Errorf("SURFACEKERNEL1022 only the join owner can recycle a joined continuation")
	}
	state, activeEpoch, ok := UnpackSurfaceContinuationControlV1(lifecycle.continuation.Control)
	if !ok || state != SurfaceContinuationClosedV1 || activeEpoch != epoch {
		return fmt.Errorf("SURFACEKERNEL1023 continuation is not CLOSED at the requested epoch")
	}
	next, _ := RecycleSurfaceContinuationControlV1(lifecycle.continuation.Control)
	lifecycle.continuation = SurfaceCoordinatorContinuationV1{
		ABIVersion:        SurfaceExecutionABIVersionV1,
		StructBytes:       SurfaceCoordinatorContinuationBytesV1,
		Control:           next,
		JoinOwnerWorkerID: SurfaceCoordinatorWorkerV1,
	}
	lifecycle.lanes = nil
	lifecycle.cancelState = SurfaceCancelRunningV1
	return nil
}

func (lifecycle *SurfaceBatchLifecycleV1) SnapshotV1() SurfaceBatchLifecycleSnapshotV1 {
	if lifecycle == nil {
		return SurfaceBatchLifecycleSnapshotV1{}
	}
	lifecycle.mu.Lock()
	defer lifecycle.mu.Unlock()
	return SurfaceBatchLifecycleSnapshotV1{
		Control:       lifecycle.continuation.Control,
		TerminalLanes: lifecycle.continuation.TerminalLanes,
		ExpectedLanes: lifecycle.continuation.ExpectedLanes,
		WakeCount:     lifecycle.wakeCount,
		CancelState:   uint32(lifecycle.cancelState),
		Joined:        lifecycle.joined,
	}
}

type SurfaceNestedRangeKindV1 uint32

const (
	SurfaceRangePlanV1 SurfaceNestedRangeKindV1 = iota + 1
	SurfaceRangeImmutableInputV1
	SurfaceRangeCacheSnapshotV1
	SurfaceRangeLaneScratchV1
	SurfaceRangeLaneOutputV1
	SurfaceRangeCompletionV1
	SurfaceRangeCancelStateV1
)

type SurfaceNestedRangeV1 struct {
	Address   uint64
	Bytes     uint64
	Kind      SurfaceNestedRangeKindV1
	OwnerLane uint32
	ReadOnly  bool
	Guarded   bool
}

func ValidateSurfaceNestedRangesV1(ranges []SurfaceNestedRangeV1, laneCount uint32) error {
	if laneCount == 0 || laneCount > SurfaceMaximumLanesV1 || len(ranges) == 0 {
		return fmt.Errorf("SURFACEKERNEL1024 invalid nested-range set")
	}
	var committed uint64
	for index, candidate := range ranges {
		if candidate.Address == 0 || candidate.Bytes == 0 ||
			candidate.Address > math.MaxUint64-candidate.Bytes {
			return fmt.Errorf("SURFACEKERNEL1025 nested range %d overflows", index)
		}
		switch candidate.Kind {
		case SurfaceRangePlanV1, SurfaceRangeImmutableInputV1, SurfaceRangeCacheSnapshotV1:
			if !candidate.ReadOnly || candidate.OwnerLane != NoneIDV1 || candidate.Guarded {
				return fmt.Errorf("SURFACEKERNEL1026 immutable range %d has mutable authority", index)
			}
		case SurfaceRangeLaneScratchV1, SurfaceRangeLaneOutputV1:
			if candidate.ReadOnly || !candidate.Guarded || candidate.OwnerLane >= laneCount ||
				candidate.Address%SurfacePageBytesV1 != 0 || candidate.Bytes%SurfacePageBytesV1 != 0 {
				return fmt.Errorf("SURFACEKERNEL1027 lane range %d lacks exact guarded ownership", index)
			}
			if candidate.Bytes > SurfaceScratchMaximumV1 ||
				committed > SurfaceScratchMaximumV1-candidate.Bytes {
				return fmt.Errorf("SURFACEKERNEL1028 Surface scratch accounting exceeds the cap")
			}
			committed += candidate.Bytes
		case SurfaceRangeCompletionV1:
			if candidate.ReadOnly || candidate.Guarded || candidate.OwnerLane >= laneCount {
				return fmt.Errorf("SURFACEKERNEL1029 completion range %d has invalid ownership", index)
			}
		case SurfaceRangeCancelStateV1:
			if candidate.ReadOnly || candidate.Guarded || candidate.OwnerLane != NoneIDV1 {
				return fmt.Errorf("SURFACEKERNEL1030 cancel range has invalid ownership")
			}
		default:
			return fmt.Errorf("SURFACEKERNEL1031 unknown nested range kind")
		}
		candidateEnd := candidate.Address + candidate.Bytes
		for priorIndex := 0; priorIndex < index; priorIndex++ {
			prior := ranges[priorIndex]
			priorEnd := prior.Address + prior.Bytes
			overlaps := candidate.Address < priorEnd && prior.Address < candidateEnd
			identicalReadOnly := candidate.ReadOnly && prior.ReadOnly &&
				candidate.Address == prior.Address && candidate.Bytes == prior.Bytes
			if overlaps && !identicalReadOnly {
				return fmt.Errorf("SURFACEKERNEL1032 nested ranges %d and %d overlap", priorIndex, index)
			}
		}
	}
	return nil
}

type SurfaceCoordinatorV1 struct{}

func NewSurfaceCoordinatorV1() *SurfaceCoordinatorV1 { return &SurfaceCoordinatorV1{} }

func (coordinator *SurfaceCoordinatorV1) CopyRowsV1(
	worker uint32,
	source, destination []byte,
	rowBytes, rowStride, rowCount uint64,
) error {
	if coordinator == nil || worker != SurfaceCoordinatorWorkerV1 {
		return fmt.Errorf("SURFACEKERNEL1033 only worker 1 can copy a frame destination")
	}
	if rowBytes == 0 || rowStride < rowBytes || rowCount == 0 ||
		rowCount-1 > (math.MaxUint64-rowBytes)/rowStride {
		return fmt.Errorf("SURFACEKERNEL1034 invalid copy row envelope")
	}
	required := (rowCount-1)*rowStride + rowBytes
	if required > uint64(len(source)) || required > uint64(len(destination)) {
		return fmt.Errorf("SURFACEKERNEL1035 copy row envelope is outside its span")
	}
	for row := uint64(0); row < rowCount; row++ {
		start := row * rowStride
		copy(destination[start:start+rowBytes], source[start:start+rowBytes])
	}
	return nil
}
