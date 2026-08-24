package surfaceplan

import (
	"crypto/sha256"
	"fmt"
	"math"
	"reflect"
	"sync"
	"sync/atomic"

	"tetra_language/compiler/internal/runtimeabi"
)

const (
	SurfacePersistentGuardBytesPerLaneV1 = 2 * SurfacePageBytesV1
	SurfacePersistentRuntimeBaseBytesV1  = 128
	SurfacePersistentRuntimeLaneBytesV1  = 32
)

type SurfaceGeneratedTileEntryV1 interface {
	ExecuteSurfaceSliceV1(*SurfaceSliceViewV1) (uint32, error)
}

type SurfaceHostAcquireRequestV1 struct {
	Generation              uint64
	RequiredBytes           uint64
	PlanDigest              [32]byte
	PrivacyDescriptorDigest [32]byte
}

type SurfaceHostFrameLeaseV1 struct {
	Handle                  uint64
	Generation              uint64
	PrivacyDescriptorDigest [32]byte
	Mapping                 []byte
	Cancel                  func() error
}

type SurfaceCoordinatorCommitV1 struct {
	Kind     CommitKindV1
	CacheRef uint32
	Counter  uint32
	Value    int64
	Payload  []byte
}

type SurfacePersistentRenderRequestV1 struct {
	Plan                    *PreparedRasterPlanV1
	CacheSnapshot           *PreparedCacheSnapshotV1
	PrivacyDescriptorDigest [32]byte
	Entry                   SurfaceGeneratedTileEntryV1
	AcquireHostFrame        func(SurfaceHostAcquireRequestV1) (SurfaceHostFrameLeaseV1, error)
	ApplyCoordinatorCommits func([]SurfaceCoordinatorCommitV1) error
}

type SurfacePersistentRenderResultV1 struct {
	Generation       uint64
	FrameLeaseHandle uint64
	PlanDigest       [32]byte
	PixelDigest      [32]byte
	CopiedBytes      uint64
	CompletedBatches uint32
}

type SurfacePersistentWorkerSnapshotV1 struct {
	WorkerCount        uint32
	WorkerStarts       uint64
	UsableScratchBytes uint64
	GuardBytes         uint64
	CompletedFrames    uint64
	CompletedBatches   uint64
	LaneDispatches     uint64
	Closed             bool
}

type surfacePersistentWorkerCommandKindV1 uint8

const (
	surfacePersistentLaneCommandV1 surfacePersistentWorkerCommandKindV1 = iota + 1
	surfacePersistentCoordinatorCommandV1
	surfacePersistentStopCommandV1
)

type surfacePersistentWorkerCommandV1 struct {
	kind        surfacePersistentWorkerCommandKindV1
	lane        *surfacePersistentLaneDispatchV1
	coordinator *surfacePersistentCoordinatorDispatchV1
}

type surfacePersistentLaneV1 struct {
	laneID   uint32
	workerID uint32
	arena    surfaceGuardedLaneArenaV1
	commands chan surfacePersistentWorkerCommandV1
}

type surfacePersistentLaneDispatchV1 struct {
	epoch     uint64
	batchID   uint32
	workerID  uint32
	lifecycle *SurfaceBatchLifecycleV1
	execution *surfacePersistentLaneExecutionV1
}

type surfacePersistentLaneCompletionV1 struct {
	epoch   uint64
	batchID uint32
	laneID  uint32
	err     error
}

type surfacePersistentCoordinatorDispatchV1 struct {
	epoch          uint64
	batchID        uint32
	lifecycle      *SurfaceBatchLifecycleV1
	prepared       *surfacePersistentPreparedFrameV1
	batch          *surfacePersistentPreparedBatchV1
	destination    []byte
	firstLaneError error
	applyCommits   func([]SurfaceCoordinatorCommitV1) error
}

type surfacePersistentCoordinatorCompletionV1 struct {
	epoch       uint64
	batchID     uint32
	copiedBytes uint64
	err         error
}

type surfacePersistentLaneExecutionV1 struct {
	laneID        uint32
	workerID      uint32
	batchID       uint32
	terminalPass  uint32
	nodeIndices   []uint32
	input         *RasterPlanInputV1
	planBytes     []byte
	cacheBytes    []byte
	privacy       [32]byte
	entry         SurfaceGeneratedTileEntryV1
	output        []byte
	scratch       []byte
	outputBytes   uint64
	scratchBytes  uint64
	completedSpan map[uint32]bool
	currentNode   NodeInputV1
	writePrefix   uint64
}

type SurfaceSliceViewV1 struct {
	execution   *surfacePersistentLaneExecutionV1
	node        NodeInputV1
	pixelOffset uint32
	pixelCount  uint32
}

func (view *SurfaceSliceViewV1) NodeV1() NodeInputV1 {
	if view == nil {
		return NodeInputV1{}
	}
	return view.node
}

func (view *SurfaceSliceViewV1) LaneIDV1() uint32 {
	if view == nil || view.execution == nil {
		return NoneIDV1
	}
	return view.execution.laneID
}

func (view *SurfaceSliceViewV1) WorkerIDV1() uint32 {
	if view == nil || view.execution == nil {
		return 0
	}
	return view.execution.workerID
}

func (view *SurfaceSliceViewV1) PixelOffsetV1() uint32 {
	if view == nil {
		return 0
	}
	return view.pixelOffset
}

func (view *SurfaceSliceViewV1) PixelCountV1() uint32 {
	if view == nil {
		return 0
	}
	return view.pixelCount
}

func (view *SurfaceSliceViewV1) PrivacyDescriptorDigestV1() [32]byte {
	if view == nil || view.execution == nil {
		return [32]byte{}
	}
	return view.execution.privacy
}

func (view *SurfaceSliceViewV1) PlanByteV1(offset uint64) (byte, bool) {
	if view == nil || view.execution == nil || offset >= uint64(len(view.execution.planBytes)) {
		return 0, false
	}
	return view.execution.planBytes[offset], true
}

func (view *SurfaceSliceViewV1) CacheByteV1(offset uint64) (byte, bool) {
	if view == nil || view.execution == nil || offset >= uint64(len(view.execution.cacheBytes)) {
		return 0, false
	}
	return view.execution.cacheBytes[offset], true
}

func (view *SurfaceSliceViewV1) WriteOutputV1(relativeOffset uint64, payload []byte) error {
	if view == nil || view.execution == nil || len(payload) == 0 {
		return fmt.Errorf("SURFACEWORKER1006 missing output write")
	}
	execution := view.execution
	if view.node.OutputSpan >= uint32(len(execution.input.Spans)) {
		return fmt.Errorf("SURFACEWORKER1007 node output span is absent")
	}
	span := execution.input.Spans[view.node.OutputSpan]
	if span.Space != SpanLaneOutputV1 || span.OwnerLane != execution.laneID ||
		relativeOffset != execution.writePrefix ||
		relativeOffset > span.Bytes ||
		uint64(len(payload)) > span.Bytes-relativeOffset {
		return fmt.Errorf("SURFACEWORKER1008 output write is outside the exact node span")
	}
	start, err := checkedAddV1(span.Offset, relativeOffset)
	if err != nil {
		return fmt.Errorf("SURFACEWORKER1009 output write exceeds guarded lane memory")
	}
	end, err := checkedAddV1(start, uint64(len(payload)))
	if err != nil || end > uint64(len(execution.output)) {
		return fmt.Errorf("SURFACEWORKER1009 output write exceeds guarded lane memory")
	}
	copy(execution.output[start:end], payload)
	execution.writePrefix += uint64(len(payload))
	return nil
}

func (view *SurfaceSliceViewV1) WriteScratchV1(relativeOffset uint64, payload []byte) error {
	if view == nil || view.execution == nil || len(payload) == 0 {
		return fmt.Errorf("SURFACEWORKER1010 missing scratch write")
	}
	execution := view.execution
	if view.node.ScratchSpan >= uint32(len(execution.input.Spans)) {
		return fmt.Errorf("SURFACEWORKER1011 node scratch span is absent")
	}
	span := execution.input.Spans[view.node.ScratchSpan]
	if span.Space != SpanLaneScratchV1 || span.OwnerLane != execution.laneID ||
		relativeOffset > span.Bytes || uint64(len(payload)) > span.Bytes-relativeOffset {
		return fmt.Errorf("SURFACEWORKER1012 scratch write is outside the exact node span")
	}
	start := span.Offset + relativeOffset
	end := start + uint64(len(payload))
	if end > uint64(len(execution.scratch)) {
		return fmt.Errorf("SURFACEWORKER1013 scratch write exceeds guarded lane memory")
	}
	copy(execution.scratch[start:end], payload)
	return nil
}

type surfacePersistentPreparedLaneV1 struct {
	nodeIndices    []uint32
	outputBytes    uint64
	scratchBytes   uint64
	outputRounded  uint64
	scratchRounded uint64
	execution      surfacePersistentLaneExecutionV1
}

type surfacePersistentPreparedBatchV1 struct {
	batchID uint32
	lanes   []surfacePersistentPreparedLaneV1
}

type surfacePersistentCacheBindingV1 struct {
	commitIndex uint32
	outputIndex int
}

type surfacePersistentPreparedFrameV1 struct {
	input              RasterPlanInputV1
	plan               *PreparedRasterPlanV1
	cache              *PreparedCacheSnapshotV1
	planBytes          []byte
	cacheBytes         []byte
	cacheGeneration    uint64
	batches            []surfacePersistentPreparedBatchV1
	requiredBytes      uint64
	destinationSpans   []uint32
	coordinatorCommits []SurfaceCoordinatorCommitV1
	cacheBindings      []surfacePersistentCacheBindingV1
}

type SurfacePersistentWorkersV1 struct {
	kernel       *SurfaceKernelDomainV1
	domainHandle uint64
	privacy      [32]byte
	pLive        uint32
	laneCount    uint32
	laneBytes    uint64
	lanes        []surfacePersistentLaneV1

	renderMu  sync.Mutex
	closed    bool
	nextEpoch uint64
	workers   sync.WaitGroup
	ready     chan uint32
	laneDone  chan surfacePersistentLaneCompletionV1
	coordDone chan surfacePersistentCoordinatorCompletionV1

	workerStarts     atomic.Uint64
	completedFrames  atomic.Uint64
	completedBatches atomic.Uint64
	laneDispatches   atomic.Uint64
}

func (mapping *SurfaceExecDomainMapArenaV1) OpenPersistentWorkersV1(
	kernel *SurfaceKernelDomainV1,
	ordinal uint32,
	privacy [32]byte,
) (*SurfacePersistentWorkersV1, error) {
	if mapping == nil || kernel == nil || ordinal >= SurfaceExecDomainMapCountV1 ||
		privacy == ([32]byte{}) {
		return nil, fmt.Errorf("SURFACEWORKER1014 invalid persistent worker selector")
	}
	mapping.mu.Lock()
	row := mapping.rows[ordinal]
	shutdown := mapping.shutdown
	mapping.mu.Unlock()
	if shutdown || SurfaceExecDomainMapStateV1(row.State) != SurfaceExecDomainMapActiveV1 ||
		row.ExecDomainHandle == 0 || row.PrivacyDescriptorDigest != privacy {
		return nil, fmt.Errorf(
			"SURFACEWORKER1015 Surface execution map is not authenticated ACTIVE",
		)
	}
	return kernel.openPersistentWorkersV1(row.ExecDomainHandle, privacy)
}

func (kernel *SurfaceKernelDomainV1) openPersistentWorkersV1(
	handle uint64,
	privacy [32]byte,
) (*SurfacePersistentWorkersV1, error) {
	if kernel == nil || privacy == ([32]byte{}) {
		return nil, fmt.Errorf("SURFACEWORKER1016 missing Kernel worker authority")
	}
	_, slot, ok := runtimeabi.DecodeKernelHandleV1(handle)
	if !ok || slot == 0 || slot > SurfaceExecDomainMapCountV1 {
		return nil, fmt.Errorf("SURFACEWORKER1017 stale Surface ExecDomain handle")
	}
	kernel.mu.Lock()
	defer kernel.mu.Unlock()
	domain := kernel.domains[slot-1]
	if domain.Handle != handle || domain.State != SurfaceKernelDomainOpenV1 ||
		domain.LiveTickets != 0 || kernel.persistentWorkers[slot-1] != nil {
		return nil, fmt.Errorf("SURFACEWORKER1018 persistent worker ownership is unavailable")
	}
	pool, err := newSurfacePersistentWorkersV1(kernel, handle, privacy)
	if err != nil {
		return nil, err
	}
	kernel.persistentWorkers[slot-1] = pool
	return pool, nil
}

func newSurfacePersistentWorkersV1(
	kernel *SurfaceKernelDomainV1,
	handle uint64,
	privacy [32]byte,
) (*SurfacePersistentWorkersV1, error) {
	laneCount := kernel.pLive
	if laneCount > SurfaceMaximumLanesV1 {
		laneCount = SurfaceMaximumLanesV1
	}
	laneBytes := SurfaceScratchMaximumV1 / uint64(laneCount)
	pool := &SurfacePersistentWorkersV1{
		kernel: kernel, domainHandle: handle, privacy: privacy,
		pLive: kernel.pLive, laneCount: laneCount, laneBytes: laneBytes,
		lanes:     make([]surfacePersistentLaneV1, laneCount),
		ready:     make(chan uint32, laneCount),
		laneDone:  make(chan surfacePersistentLaneCompletionV1, laneCount),
		coordDone: make(chan surfacePersistentCoordinatorCompletionV1, 1),
	}
	for index := uint32(0); index < laneCount; index++ {
		arena, err := newSurfaceGuardedLaneArenaV1(laneBytes)
		if err != nil {
			for prior := uint32(0); prior < index; prior++ {
				_ = pool.lanes[prior].arena.closeV1()
			}
			return nil, err
		}
		pool.lanes[index] = surfacePersistentLaneV1{
			laneID: index, workerID: index + 1, arena: arena,
			commands: make(chan surfacePersistentWorkerCommandV1, 1),
		}
	}
	for index := range pool.lanes {
		pool.workers.Add(1)
		go pool.workerLoopV1(index)
	}
	for range pool.lanes {
		<-pool.ready
	}
	return pool, nil
}

func (pool *SurfacePersistentWorkersV1) workerLoopV1(index int) {
	defer pool.workers.Done()
	lane := &pool.lanes[index]
	pool.workerStarts.Add(1)
	pool.ready <- lane.workerID
	for {
		command := <-lane.commands
		switch command.kind {
		case surfacePersistentLaneCommandV1:
			pool.executeLaneV1(command.lane)
		case surfacePersistentCoordinatorCommandV1:
			pool.executeCoordinatorV1(command.coordinator)
		case surfacePersistentStopCommandV1:
			return
		default:
			panic("Surface persistent worker received an unknown command")
		}
	}
}

func (pool *SurfacePersistentWorkersV1) SnapshotV1() SurfacePersistentWorkerSnapshotV1 {
	if pool == nil {
		return SurfacePersistentWorkerSnapshotV1{}
	}
	pool.renderMu.Lock()
	closed := pool.closed
	pool.renderMu.Unlock()
	return SurfacePersistentWorkerSnapshotV1{
		WorkerCount:        pool.laneCount,
		WorkerStarts:       pool.workerStarts.Load(),
		UsableScratchBytes: uint64(pool.laneCount) * pool.laneBytes,
		GuardBytes:         uint64(pool.laneCount) * SurfacePersistentGuardBytesPerLaneV1,
		CompletedFrames:    pool.completedFrames.Load(),
		CompletedBatches:   pool.completedBatches.Load(),
		LaneDispatches:     pool.laneDispatches.Load(),
		Closed:             closed,
	}
}

func (pool *SurfacePersistentWorkersV1) RenderV1(
	request SurfacePersistentRenderRequestV1,
) (SurfacePersistentRenderResultV1, error) {
	if pool == nil {
		return SurfacePersistentRenderResultV1{}, fmt.Errorf(
			"SURFACEWORKER1019 missing persistent workers",
		)
	}
	pool.renderMu.Lock()
	defer pool.renderMu.Unlock()
	if pool.closed {
		return SurfacePersistentRenderResultV1{}, fmt.Errorf(
			"SURFACEWORKER1020 persistent workers are closed",
		)
	}
	prepared, err := pool.prepareFrameV1(request)
	if err != nil {
		return SurfacePersistentRenderResultV1{}, err
	}
	lease, err := request.AcquireHostFrame(SurfaceHostAcquireRequestV1{
		Generation:              prepared.input.Generation,
		RequiredBytes:           prepared.requiredBytes,
		PlanDigest:              prepared.plan.Digest(),
		PrivacyDescriptorDigest: pool.privacy,
	})
	if err != nil {
		return SurfacePersistentRenderResultV1{}, fmt.Errorf(
			"SURFACEWORKER1021 Host acquire: %w",
			err,
		)
	}
	if lease.Handle == 0 || lease.Generation != prepared.input.Generation ||
		lease.PrivacyDescriptorDigest != pool.privacy ||
		uint64(len(lease.Mapping)) < prepared.requiredBytes {
		cancelErr := cancelSurfaceHostLeaseV1(&lease, prepared)
		return SurfacePersistentRenderResultV1{}, fmt.Errorf(
			"SURFACEWORKER1022 invalid Host frame lease: %v",
			cancelErr,
		)
	}
	var copied uint64
	for batchIndex := range prepared.batches {
		batch := &prepared.batches[batchIndex]
		batchCopied, batchErr := pool.executeBatchV1(
			prepared,
			batch,
			lease,
			request.ApplyCoordinatorCommits,
		)
		if batchErr != nil {
			cancelErr := cancelSurfaceHostLeaseV1(&lease, prepared)
			if cancelErr != nil {
				return SurfacePersistentRenderResultV1{}, fmt.Errorf(
					"%w; Host cancellation failed: %v",
					batchErr,
					cancelErr,
				)
			}
			return SurfacePersistentRenderResultV1{}, batchErr
		}
		copied += batchCopied
		pool.completedBatches.Add(1)
	}
	pixelDigest := sha256.Sum256(lease.Mapping[:prepared.requiredBytes])
	pool.completedFrames.Add(1)
	return SurfacePersistentRenderResultV1{
		Generation:       prepared.input.Generation,
		FrameLeaseHandle: lease.Handle,
		PlanDigest:       prepared.plan.Digest(),
		PixelDigest:      pixelDigest,
		CopiedBytes:      copied,
		CompletedBatches: uint32(len(prepared.batches)),
	}, nil
}

func (pool *SurfacePersistentWorkersV1) prepareFrameV1(
	request SurfacePersistentRenderRequestV1,
) (*surfacePersistentPreparedFrameV1, error) {
	if request.Plan == nil || request.CacheSnapshot == nil ||
		request.Entry == nil || isNilSurfaceEntryV1(request.Entry) ||
		request.AcquireHostFrame == nil {
		return nil, fmt.Errorf("SURFACEWORKER1023 incomplete render request")
	}
	if request.PrivacyDescriptorDigest != pool.privacy {
		return nil, fmt.Errorf("SURFACEWORKER1024 privacy descriptor substitution")
	}
	planBytes := request.Plan.Bytes()
	plan, err := ValidatePreparedRasterPlanV1(planBytes)
	if err != nil {
		return nil, fmt.Errorf("SURFACEWORKER1025 invalid prepared plan: %w", err)
	}
	layout, err := readRasterSectionsV1(plan.raw)
	if err != nil {
		return nil, err
	}
	input, err := decodeRasterPlanV1(plan.raw, layout)
	if err != nil {
		return nil, err
	}
	if input.PrivacyDescriptorDigest != pool.privacy || input.PLive != pool.pLive ||
		input.LaneCount != pool.laneCount ||
		input.TopologyGeneration != pool.kernel.TopologyGenerationV1() {
		return nil, fmt.Errorf("SURFACEWORKER1026 plan topology, lanes or privacy is stale")
	}
	preparedPrivacy := request.CacheSnapshot.PrivacyDescriptorDigest()
	if preparedPrivacy != ([32]byte{}) && preparedPrivacy != pool.privacy {
		return nil, fmt.Errorf("SURFACEWORKER1027 cache privacy descriptor substitution")
	}
	cacheBytes := request.CacheSnapshot.Bytes()
	cache, err := ValidateCacheSnapshotV1(cacheBytes)
	if err != nil {
		return nil, fmt.Errorf("SURFACEWORKER1028 invalid cache snapshot: %w", err)
	}
	cacheGeneration := getU64V1(cache.raw, 16)
	if err := validatePersistentCacheBindingV1(&input, cache.raw, pool.privacy); err != nil {
		return nil, err
	}
	frameBytes, err := checkedMulV1(uint64(input.DeviceWidth), uint64(input.DeviceHeight))
	if err == nil {
		frameBytes, err = checkedMulV1(frameBytes, 4)
	}
	if err != nil || frameBytes == 0 {
		return nil, fmt.Errorf("SURFACEWORKER1029 frame byte count overflow")
	}
	prepared := &surfacePersistentPreparedFrameV1{
		input: input, plan: plan, cache: cache,
		planBytes: plan.raw, cacheBytes: cache.raw,
		cacheGeneration: cacheGeneration, requiredBytes: frameBytes,
		batches: make([]surfacePersistentPreparedBatchV1, len(input.Batches)),
	}
	for spanIndex, span := range input.Spans {
		if span.Space != SpanFrameDestinationV1 {
			continue
		}
		end, addErr := checkedAddV1(span.Offset, span.Bytes)
		if addErr != nil || end > frameBytes {
			return nil, fmt.Errorf(
				"SURFACEWORKER1030 destination span %d exceeds the frame",
				spanIndex,
			)
		}
		prepared.destinationSpans = append(prepared.destinationSpans, uint32(spanIndex))
	}
	for batchIndex := range input.Batches {
		batch := input.Batches[batchIndex]
		if batch.LaneCount != input.LaneCount {
			return nil, fmt.Errorf("SURFACEWORKER1031 batch lane reduction after admission")
		}
		preparedBatch := &prepared.batches[batchIndex]
		preparedBatch.batchID = uint32(batchIndex)
		preparedBatch.lanes = make([]surfacePersistentPreparedLaneV1, batch.LaneCount)
		var batchCharge uint64
		for laneID := uint32(0); laneID < batch.LaneCount; laneID++ {
			lane := &preparedBatch.lanes[laneID]
			for nodeIndex := batch.FirstNode; nodeIndex < batch.FirstNode+batch.NodeCount; nodeIndex++ {
				node := input.Nodes[nodeIndex]
				if node.LaneID != laneID {
					continue
				}
				lane.nodeIndices = append(lane.nodeIndices, nodeIndex)
				output := input.Spans[node.OutputSpan]
				scratch := input.Spans[node.ScratchSpan]
				outputEnd := output.Offset + output.Bytes
				scratchEnd := scratch.Offset + scratch.Bytes
				if outputEnd > lane.outputBytes {
					lane.outputBytes = outputEnd
				}
				if scratchEnd > lane.scratchBytes {
					lane.scratchBytes = scratchEnd
				}
			}
			if len(lane.nodeIndices) == 0 || lane.outputBytes == 0 || lane.scratchBytes == 0 ||
				lane.outputBytes > batch.OutputBytes || lane.scratchBytes > batch.ScratchBytes {
				return nil, fmt.Errorf(
					"SURFACEWORKER1032 lane %d has an invalid output/scratch envelope",
					laneID,
				)
			}
			lane.outputRounded, err = alignSurfacePersistentV1(lane.outputBytes, SurfacePageBytesV1)
			if err == nil {
				lane.scratchRounded, err = alignSurfacePersistentV1(
					lane.scratchBytes,
					SurfacePageBytesV1,
				)
			}
			laneCharge, addErr := checkedAddV1(lane.outputRounded, lane.scratchRounded)
			if err != nil || addErr != nil || laneCharge > pool.laneBytes {
				return nil, fmt.Errorf("SURFACEWORKER1033 lane %d scratch cap exceeded", laneID)
			}
			batchCharge, err = checkedAddV1(batchCharge, laneCharge)
			if err != nil {
				return nil, fmt.Errorf("SURFACEWORKER1034 batch scratch charge overflow")
			}
			lane.execution = surfacePersistentLaneExecutionV1{
				laneID: laneID, workerID: laneID + 1,
				batchID: uint32(batchIndex), terminalPass: batch.TerminalPassID,
				nodeIndices: lane.nodeIndices, input: &prepared.input,
				planBytes: prepared.planBytes, cacheBytes: prepared.cacheBytes,
				privacy: pool.privacy, entry: request.Entry,
				outputBytes: lane.outputBytes, scratchBytes: lane.scratchBytes,
				completedSpan: make(map[uint32]bool, len(lane.nodeIndices)),
			}
		}
		runtimeBytes, alignErr := alignSurfacePersistentV1(
			SurfacePersistentRuntimeBaseBytesV1+
				uint64(batch.LaneCount)*SurfacePersistentRuntimeLaneBytesV1,
			64,
		)
		if alignErr != nil || batchCharge > SurfaceScratchMaximumV1-runtimeBytes {
			return nil, fmt.Errorf("SURFACEWORKER1035 aggregate scratch cap exceeded")
		}
	}
	for commitIndex, commit := range input.Commits {
		if commit.Kind == CommitCopyRowsV1 {
			continue
		}
		if request.ApplyCoordinatorCommits == nil {
			return nil, fmt.Errorf(
				"SURFACEWORKER1036 coordinator cache/counter commit callback is missing",
			)
		}
		output := SurfaceCoordinatorCommitV1{
			Kind: commit.Kind, CacheRef: commit.CacheRef,
			Counter: commit.CounterID, Value: commit.Value,
		}
		if commit.Kind == CommitCacheInsertV1 {
			entryBytes := input.CacheRefs[commit.CacheRef].EntryBytes
			output.Payload = make([]byte, entryBytes)
		}
		prepared.cacheBindings = append(prepared.cacheBindings, surfacePersistentCacheBindingV1{
			commitIndex: uint32(commitIndex), outputIndex: len(prepared.coordinatorCommits),
		})
		prepared.coordinatorCommits = append(prepared.coordinatorCommits, output)
	}
	return prepared, nil
}

func validatePersistentCacheBindingV1(
	input *RasterPlanInputV1,
	raw []byte,
	privacy [32]byte,
) error {
	generation := getU64V1(raw, 16)
	entryCount := getU32V1(raw, 24)
	if entryCount > 0 {
		var snapshotPrivacy [32]byte
		copy(snapshotPrivacy[:], raw[CacheSnapshotHeaderBytesV1+128:CacheSnapshotHeaderBytesV1+160])
		if snapshotPrivacy != privacy {
			return fmt.Errorf("SURFACEWORKER1037 cache snapshot privacy mismatch")
		}
	}
	for refIndex, ref := range input.CacheRefs {
		if ref.SnapshotGeneration != generation || ref.PrivacyDescriptorDigest != privacy {
			return fmt.Errorf(
				"SURFACEWORKER1038 cache reference %d generation/privacy mismatch",
				refIndex,
			)
		}
		if ref.ActionFlags&(CacheActionReadV1|CacheActionTouchV1) == 0 {
			continue
		}
		wantKey := cacheKeyDigestV1(ref.Class, ref.ContentDigest, privacy)
		found := false
		for entryIndex := uint32(0); entryIndex < entryCount; entryIndex++ {
			at := CacheSnapshotHeaderBytesV1 + int(entryIndex)*CacheSnapshotEntryBytesV1
			if getU32V1(raw, at) != ref.SlotPlusOne ||
				CacheClassV1(getU32V1(raw, at+4)) != ref.Class {
				continue
			}
			var key [32]byte
			copy(key[:], raw[at+64:at+96])
			if key == wantKey {
				found = true
				break
			}
		}
		if !found {
			return fmt.Errorf(
				"SURFACEWORKER1039 cache reference %d is absent from immutable snapshot",
				refIndex,
			)
		}
	}
	return nil
}

func (pool *SurfacePersistentWorkersV1) executeBatchV1(
	prepared *surfacePersistentPreparedFrameV1,
	batch *surfacePersistentPreparedBatchV1,
	lease SurfaceHostFrameLeaseV1,
	applyCommits func([]SurfaceCoordinatorCommitV1) error,
) (uint64, error) {
	if pool.nextEpoch == surfaceContinuationMaximumEpochV1 {
		return 0, fmt.Errorf("SURFACEWORKER1040 continuation epoch exhausted")
	}
	pool.nextEpoch++
	epoch := pool.nextEpoch
	if err := pool.kernel.acquireTicketV1(pool.domainHandle); err != nil {
		return 0, err
	}
	releaseNeeded := true
	defer func() {
		if releaseNeeded {
			_ = pool.kernel.releaseTicketV1(pool.domainHandle)
		}
	}()
	workers, err := SurfaceLaneWorkerAssignmentsV1(pool.pLive, uint32(len(batch.lanes)))
	if err != nil {
		return 0, err
	}
	lifecycle, err := NewSurfaceBatchLifecycleV1(SurfaceBatchLifecycleConfigV1{
		Generation:       prepared.input.Generation,
		Epoch:            epoch,
		DomainHandle:     pool.domainHandle,
		TicketHandle:     epoch,
		BatchID:          batch.batchID,
		TerminalPassID:   prepared.input.Batches[batch.batchID].TerminalPassID,
		PlanDigest:       prepared.plan.Digest(),
		FrameLeaseHandle: lease.Handle,
		LaneWorkers:      workers,
	})
	if err != nil {
		return 0, err
	}
	for laneIndex := range batch.lanes {
		preparedLane := &batch.lanes[laneIndex]
		physicalLane := &pool.lanes[laneIndex]
		used := preparedLane.outputRounded + preparedLane.scratchRounded
		scrubSurfaceBytesV1(physicalLane.arena.usable[:used])
		preparedLane.execution.output = physicalLane.arena.usable[:preparedLane.outputRounded]
		preparedLane.execution.scratch = physicalLane.arena.usable[preparedLane.outputRounded:used]
		dispatch := &surfacePersistentLaneDispatchV1{
			epoch: epoch, batchID: batch.batchID, workerID: physicalLane.workerID,
			lifecycle: lifecycle, execution: &preparedLane.execution,
		}
		physicalLane.commands <- surfacePersistentWorkerCommandV1{
			kind: surfacePersistentLaneCommandV1, lane: dispatch,
		}
		pool.laneDispatches.Add(1)
	}
	var firstLaneError error
	for range batch.lanes {
		completion := <-pool.laneDone
		if completion.epoch != epoch || completion.batchID != batch.batchID ||
			completion.laneID >= uint32(len(batch.lanes)) {
			return 0, &SurfaceFatalCorruptionV1{Detail: "stale persistent lane completion"}
		}
		if firstLaneError == nil && completion.err != nil {
			firstLaneError = completion.err
		}
	}
	coordinator := &surfacePersistentCoordinatorDispatchV1{
		epoch: epoch, batchID: batch.batchID, lifecycle: lifecycle,
		prepared: prepared, batch: batch, destination: lease.Mapping,
		firstLaneError: firstLaneError,
	}
	if int(batch.batchID) == len(prepared.batches)-1 {
		coordinator.applyCommits = applyCommits
	}
	pool.lanes[0].commands <- surfacePersistentWorkerCommandV1{
		kind: surfacePersistentCoordinatorCommandV1, coordinator: coordinator,
	}
	completion := <-pool.coordDone
	if completion.epoch != epoch || completion.batchID != batch.batchID {
		return 0, &SurfaceFatalCorruptionV1{Detail: "stale persistent coordinator completion"}
	}
	releaseErr := pool.kernel.releaseTicketV1(pool.domainHandle)
	releaseNeeded = false
	if completion.err != nil {
		return 0, completion.err
	}
	if releaseErr != nil {
		return 0, releaseErr
	}
	return completion.copiedBytes, nil
}

func (pool *SurfacePersistentWorkersV1) executeLaneV1(dispatch *surfacePersistentLaneDispatchV1) {
	execution := dispatch.execution
	err := dispatch.lifecycle.StartLaneV1(execution.laneID, dispatch.workerID, dispatch.epoch)
	completedNodes := uint32(0)
	var writtenBytes uint64
	if err == nil {
		for _, nodeIndex := range execution.nodeIndices {
			node := execution.input.Nodes[nodeIndex]
			execution.currentNode = node
			execution.writePrefix = 0
			pixels64, multiplyErr := checkedMulV1(uint64(node.TileWidth), uint64(node.TileHeight))
			if multiplyErr != nil || pixels64 == 0 || pixels64 > math.MaxUint32 {
				err = fmt.Errorf("SURFACEWORKER1041 tile pixel count overflow")
				break
			}
			pixels := uint32(pixels64)
			for offset := uint32(0); offset < pixels; {
				count := pixels - offset
				if count > SurfaceSliceMaximumPixelsV1 {
					count = SurfaceSliceMaximumPixelsV1
				}
				view := SurfaceSliceViewV1{
					execution: execution, node: node,
					pixelOffset: offset, pixelCount: count,
				}
				instructions, executeErr := execution.entry.ExecuteSurfaceSliceV1(&view)
				if executeErr != nil {
					err = executeErr
					break
				}
				if instructions == 0 || instructions > SurfaceSliceMaximumIRV1 {
					err = fmt.Errorf("SURFACEWORKER1042 generated slice instruction cap exceeded")
					break
				}
				offset += count
			}
			if err != nil {
				break
			}
			span := execution.input.Spans[node.OutputSpan]
			if execution.writePrefix != span.Bytes {
				err = fmt.Errorf(
					"SURFACEWORKER1043 generated node wrote %d of %d bytes",
					execution.writePrefix,
					span.Bytes,
				)
				break
			}
			execution.completedSpan[node.OutputSpan] = true
			writtenBytes += execution.writePrefix
			completedNodes++
		}
	}
	result := SurfaceLaneResultV1{
		Status:         SurfaceStatusInvalidV1,
		WrittenBytes:   writtenBytes,
		CompletedNodes: completedNodes,
	}
	if err == nil {
		result.Status = SurfaceStatusOKV1
		result.OutputDigest = sha256.Sum256(execution.output[:execution.outputBytes])
	}
	completeErr := dispatch.lifecycle.CompleteLaneV1(
		execution.laneID,
		dispatch.workerID,
		dispatch.epoch,
		result,
	)
	if err == nil {
		err = completeErr
	} else if completeErr != nil {
		err = fmt.Errorf("%v; completion: %w", err, completeErr)
	}
	pool.laneDone <- surfacePersistentLaneCompletionV1{
		epoch: dispatch.epoch, batchID: dispatch.batchID,
		laneID: execution.laneID, err: err,
	}
}

func (pool *SurfacePersistentWorkersV1) executeCoordinatorV1(
	dispatch *surfacePersistentCoordinatorDispatchV1,
) {
	completion := surfacePersistentCoordinatorCompletionV1{
		epoch: dispatch.epoch, batchID: dispatch.batchID,
	}
	if err := dispatch.lifecycle.JoinV1(SurfaceCoordinatorWorkerV1, dispatch.epoch); err != nil {
		completion.err = err
		pool.coordDone <- completion
		return
	}
	if dispatch.firstLaneError == nil {
		batchInput := dispatch.prepared.input.Batches[dispatch.batchID]
		coordinator := NewSurfaceCoordinatorV1()
		for commitIndex := batchInput.FirstCommit; commitIndex < batchInput.FirstCommit+batchInput.CommitCount; commitIndex++ {
			commit := dispatch.prepared.input.Commits[commitIndex]
			if commit.Kind != CommitCopyRowsV1 {
				continue
			}
			lane := &dispatch.batch.lanes[commit.LaneID].execution
			if !lane.completedSpan[commit.SourceSpan] {
				completion.err = fmt.Errorf(
					"SURFACEWORKER1044 coordinator observed an incomplete output span",
				)
				break
			}
			sourceSpan := dispatch.prepared.input.Spans[commit.SourceSpan]
			destinationSpan := dispatch.prepared.input.Spans[commit.DestinationSpan]
			source := lane.output[sourceSpan.Offset : sourceSpan.Offset+sourceSpan.Bytes]
			destination := dispatch.destination[destinationSpan.Offset : destinationSpan.Offset+destinationSpan.Bytes]
			if err := coordinator.CopyRowsV1(
				SurfaceCoordinatorWorkerV1,
				source,
				destination,
				uint64(sourceSpan.RowBytes),
				uint64(sourceSpan.RowStride),
				uint64(sourceSpan.RowCount),
			); err != nil {
				completion.err = err
				break
			}
			completion.copiedBytes += commit.ByteCount
		}
	} else {
		completion.err = dispatch.firstLaneError
	}
	if completion.err == nil && int(dispatch.batchID) == len(dispatch.prepared.batches)-1 {
		completion.err = fillAndApplySurfaceCoordinatorCommitsV1(
			dispatch.prepared,
			dispatch.batch,
			dispatch.applyCommits,
		)
	}
	recycleErr := dispatch.lifecycle.RecycleV1(SurfaceCoordinatorWorkerV1, dispatch.epoch)
	if completion.err == nil {
		completion.err = recycleErr
	} else if recycleErr != nil {
		completion.err = fmt.Errorf("%v; recycle: %w", completion.err, recycleErr)
	}
	pool.coordDone <- completion
}

func fillAndApplySurfaceCoordinatorCommitsV1(
	prepared *surfacePersistentPreparedFrameV1,
	batch *surfacePersistentPreparedBatchV1,
	apply func([]SurfaceCoordinatorCommitV1) error,
) error {
	if len(prepared.coordinatorCommits) == 0 {
		return nil
	}
	if apply == nil {
		return fmt.Errorf("SURFACEWORKER1045 coordinator commit callback disappeared")
	}
	for _, binding := range prepared.cacheBindings {
		commit := prepared.input.Commits[binding.commitIndex]
		if commit.Kind != CommitCacheInsertV1 {
			continue
		}
		lane := &batch.lanes[commit.LaneID].execution
		span := prepared.input.Spans[commit.SourceSpan]
		payload := prepared.coordinatorCommits[binding.outputIndex].Payload
		start := span.Offset + commit.SourceRelativeOffset
		end := start + uint64(len(payload))
		if end > uint64(len(lane.output)) {
			return fmt.Errorf("SURFACEWORKER1046 cache insert source exceeds lane output")
		}
		copy(payload, lane.output[start:end])
	}
	return apply(prepared.coordinatorCommits)
}

func cancelSurfaceHostLeaseV1(
	lease *SurfaceHostFrameLeaseV1,
	prepared *surfacePersistentPreparedFrameV1,
) error {
	if lease == nil || prepared == nil {
		return fmt.Errorf("SURFACEWORKER1047 missing Host cancellation state")
	}
	for _, spanIndex := range prepared.destinationSpans {
		span := prepared.input.Spans[spanIndex]
		end := span.Offset + span.Bytes
		if end <= uint64(len(lease.Mapping)) {
			scrubSurfaceBytesV1(lease.Mapping[span.Offset:end])
		}
	}
	if lease.Cancel != nil {
		return lease.Cancel()
	}
	return nil
}

func (pool *SurfacePersistentWorkersV1) CloseV1() error {
	if pool == nil {
		return fmt.Errorf("SURFACEWORKER1048 missing persistent workers")
	}
	pool.renderMu.Lock()
	defer pool.renderMu.Unlock()
	if pool.closed {
		return fmt.Errorf("SURFACEWORKER1049 persistent workers already closed")
	}
	for index := range pool.lanes {
		pool.lanes[index].commands <- surfacePersistentWorkerCommandV1{kind: surfacePersistentStopCommandV1}
	}
	pool.workers.Wait()
	for index := range pool.lanes {
		if err := pool.lanes[index].arena.closeV1(); err != nil {
			return err
		}
	}
	if err := pool.kernel.detachPersistentWorkersV1(pool.domainHandle, pool); err != nil {
		return err
	}
	pool.closed = true
	return nil
}

func (kernel *SurfaceKernelDomainV1) detachPersistentWorkersV1(
	handle uint64,
	pool *SurfacePersistentWorkersV1,
) error {
	_, slot, ok := runtimeabi.DecodeKernelHandleV1(handle)
	if kernel == nil || !ok || slot == 0 || slot > SurfaceExecDomainMapCountV1 {
		return fmt.Errorf("SURFACEWORKER1050 invalid persistent worker detach")
	}
	kernel.mu.Lock()
	defer kernel.mu.Unlock()
	if kernel.persistentWorkers[slot-1] != pool || kernel.domains[slot-1].LiveTickets != 0 {
		return fmt.Errorf("SURFACEWORKER1051 persistent worker detach identity mismatch")
	}
	kernel.persistentWorkers[slot-1] = nil
	return nil
}

func alignSurfacePersistentV1(value, alignment uint64) (uint64, error) {
	if alignment == 0 || alignment&(alignment-1) != 0 || value > math.MaxUint64-(alignment-1) {
		return 0, fmt.Errorf("invalid Surface persistent alignment")
	}
	return (value + alignment - 1) &^ (alignment - 1), nil
}

func isNilSurfaceEntryV1(entry SurfaceGeneratedTileEntryV1) bool {
	value := reflect.ValueOf(entry)
	if !value.IsValid() {
		return true
	}
	switch value.Kind() {
	case reflect.Chan, reflect.Func, reflect.Interface, reflect.Map, reflect.Pointer, reflect.Slice:
		return value.IsNil()
	default:
		return false
	}
}

func scrubSurfaceBytesV1(buffer []byte) {
	for index := range buffer {
		buffer[index] = 0
	}
}
