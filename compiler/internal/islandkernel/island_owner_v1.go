package islandkernel

import (
	"fmt"
	"math"
	"sync"
	"sync/atomic"
	"unsafe"

	"tetra_language/compiler/internal/runtimeabi"
)

const (
	IslandOwnerSlotBytesV2  = 128
	IslandOwnerSlotCountV2  = 65_536
	IslandOwnerArenaBytesV2 = IslandOwnerSlotBytesV2 * IslandOwnerSlotCountV2

	IslandCapabilityEpochMaxV2 = uint64(1<<48) - 1
	IslandOperationPinMaxV2    = uint64(65_535)
	IslandAdmissionClosedV2    = uint64(1) << 63

	IslandCapacityMaxBytesV2        = runtimeabi.MemoryIslandCapacityMaxBytesV2
	IslandDebugVirtualCapBytesV1    = runtimeabi.MemoryRuntimeDebugIslandVirtualCapV4
	IslandDebugMappingCapV1         = uint32(runtimeabi.MemoryRuntimeDebugIslandMappingCapV4)
	IslandNormalHeaderBytesV2       = uint32(32)
	IslandDebugHeaderBytesV2        = uint32(4096)
	IslandBackingFlagDebugV2        = uint32(1)
	IslandBackingFlagRetainedV2     = uint32(2)
	islandBackingKnownFlagsV2       = IslandBackingFlagDebugV2 | IslandBackingFlagRetainedV2
	islandOwnerArenaAlignmentV2     = uintptr(64)
	islandBackingPageBytesV2        = uint64(4096)
	islandOwnerInvalidFreeOrdinalV2 = uint32(0)
)

type IslandCapabilityV2 uint64

type IslandOwnerStateV2 uint32

const (
	IslandOwnerFreeV2 IslandOwnerStateV2 = iota
	IslandOwnerOpeningV2
	IslandOwnerActiveV2
	IslandOwnerResettingV2
	IslandOwnerClosingV2
	IslandOwnerRetainedV2
	IslandOwnerRetiredV2
)

type IslandProfileV1 uint32

const (
	IslandProfileInvalidV1 IslandProfileV1 = iota
	IslandProfileNormalV1
	IslandProfileDebugV1
)

type islandGateStatusV2 uint8

const (
	islandGateOKV2 islandGateStatusV2 = iota
	islandGateBusyV2
	islandGateResourceExhaustedV2
	islandGateCorruptV2
)

type islandOperationGateV2 struct {
	word atomic.Uint64
}

func (gate *islandOperationGateV2) acquire() islandGateStatusV2 {
	if gate == nil {
		return islandGateCorruptV2
	}
	for {
		word := gate.word.Load()
		if word&IslandAdmissionClosedV2 != 0 {
			return islandGateBusyV2
		}
		if word > IslandOperationPinMaxV2 {
			return islandGateCorruptV2
		}
		if word == IslandOperationPinMaxV2 {
			return islandGateResourceExhaustedV2
		}
		if gate.word.CompareAndSwap(word, word+1) {
			return islandGateOKV2
		}
	}
}

func (gate *islandOperationGateV2) release() islandGateStatusV2 {
	if gate == nil {
		return islandGateCorruptV2
	}
	for {
		word := gate.word.Load()
		if word&IslandAdmissionClosedV2 != 0 || word == 0 ||
			word > IslandOperationPinMaxV2 {
			return islandGateCorruptV2
		}
		if gate.word.CompareAndSwap(word, word-1) {
			return islandGateOKV2
		}
	}
}

func (gate *islandOperationGateV2) promoteExclusive() islandGateStatusV2 {
	if gate == nil {
		return islandGateCorruptV2
	}
	for {
		word := gate.word.Load()
		if word == 1 {
			if gate.word.CompareAndSwap(1, IslandAdmissionClosedV2) {
				return islandGateOKV2
			}
			continue
		}
		if word&IslandAdmissionClosedV2 != 0 || word == 0 ||
			word > IslandOperationPinMaxV2 {
			return islandGateCorruptV2
		}
		if gate.release() != islandGateOKV2 {
			return islandGateCorruptV2
		}
		return islandGateBusyV2
	}
}

// IslandOwnerSlotV2 is the exact TD-004-I owner row. It contains no pointer and
// no runtime live-borrow counter. The compiler proves lexical borrow closure.
type IslandOwnerSlotV2 struct {
	state                  atomic.Uint32
	ordinal                uint32
	lifecycleGeneration    atomic.Uint64
	capabilityEpoch        atomic.Uint64
	capacityBytes          uint64
	domainHandle           uint64
	allocatorAuthority     uint64
	backingBase            uint64
	backingBytes           uint64
	allocationToken        uint64
	bumpBytes              atomic.Uint64
	operationGate          islandOperationGateV2
	activeHeaderBytes      uint32
	backingFlags           uint32
	freeNextOrdinalPlusOne uint32
	reservedZero0          uint32
	debugRetentionSequence uint64
	mappedBytes            uint64
	lastScrubbedEpoch      uint64
}

type IslandOpenRequestV1 struct {
	Parent        runtimeabi.MemoryDomainBindingV1
	Owner         runtimeabi.MemoryDomainOwnerIdentityV1
	Capability    IslandCapabilityV2
	CapacityBytes uint64
	HeaderBytes   uint32
	Flags         uint32
}

type IslandOpenResultV1 struct {
	Binding         runtimeabi.MemoryDomainBindingV1
	BackingBase     uint64
	BackingBytes    uint64
	AllocationToken uint64
	MappedBytes     uint64
}

type IslandScrubRequestV1 struct {
	Owner               runtimeabi.MemoryDomainOwnerIdentityV1
	Capability          IslandCapabilityV2
	SuccessorCapability IslandCapabilityV2
	Binding             runtimeabi.MemoryDomainBindingV1
	PayloadBase         uint64
	UsedBytes           uint64
	PriorEpoch          uint64
	LifecycleGeneration uint64
}

type IslandCloseRequestV1 struct {
	Owner               runtimeabi.MemoryDomainOwnerIdentityV1
	Capability          IslandCapabilityV2
	Binding             runtimeabi.MemoryDomainBindingV1
	BackingBase         uint64
	BackingBytes        uint64
	AllocationToken     uint64
	MappedBytes         uint64
	UsedBytes           uint64
	HeaderBytes         uint32
	Flags               uint32
	LifecycleGeneration uint64
	OperationGate       uint64
}

type IslandRuntimeFatalErrorV1 struct {
	Code string
}

func (err *IslandRuntimeFatalErrorV1) Error() string {
	if err == nil || err.Code == "" {
		return "island runtime integrity failure"
	}
	return "island runtime integrity failure: " + err.Code
}

type IslandBackingDriverV1 interface {
	OpenIslandV1(IslandOpenRequestV1) (
		IslandOpenResultV1,
		runtimeabi.MemoryRuntimeV2StatusCode,
		error,
	)
	ScrubIslandV1(IslandScrubRequestV1) error
	CloseIslandV1(IslandCloseRequestV1) (
		runtimeabi.MemoryRuntimeV2StatusCode,
		error,
	)
}

type IslandAllocationV1 struct {
	Capability     IslandCapabilityV2
	PayloadAddress uint64
	OffsetBytes    uint64
	SizeBytes      uint64
	Alignment      uint64
}

type IslandOwnerSnapshotV1 struct {
	State                  IslandOwnerStateV2
	Ordinal                uint32
	LifecycleGeneration    uint64
	CapabilityEpoch        uint64
	CapacityBytes          uint64
	DomainHandle           uint64
	AllocatorAuthority     uint64
	BackingBase            uint64
	BackingBytes           uint64
	AllocationToken        uint64
	BumpBytes              uint64
	OperationGate          uint64
	ActiveHeaderBytes      uint32
	BackingFlags           uint32
	DebugRetentionSequence uint64
	MappedBytes            uint64
	LastScrubbedEpoch      uint64
}

type IslandOwnerConservationV1 struct {
	Total     uint64
	Free      uint64
	Opening   uint64
	Active    uint64
	Resetting uint64
	Closing   uint64
	Retained  uint64
	Retired   uint64

	ReservedVirtualBytes uint64
	RetainedVirtualBytes uint64
	ReservedMappings     uint32
	RetainedMappings     uint32
}

type IslandOwnerRuntimeV1 struct {
	mu sync.Mutex

	arenaGeneration uint64
	parent          runtimeabi.MemoryDomainBindingV1
	driver          IslandBackingDriverV1
	profile         IslandProfileV1

	arenaBacking []byte
	rows         []IslandOwnerSlotV2
	freeHead     uint32

	retentionSequence    uint64
	reservedVirtualBytes uint64
	retainedVirtualBytes uint64
	reservedMappings     uint32
	retainedMappings     uint32
}

// RegionTransferMaxEntriesV2 is the native domain_move batch limit.
const RegionTransferMaxEntriesV2 = 256

type RegionTransferRequestV2 struct {
	Entries               []runtimeabi.MemoryMoveEntryV2
	Destination           runtimeabi.MemoryDomainBindingV1
	TransferKind          runtimeabi.MemoryTransferKindV2
	LogicalBytes          uint64
	CompilerBorrowsClosed bool
}

func EncodeIslandCapabilityV2(
	ordinal uint32,
	epoch uint64,
) (IslandCapabilityV2, error) {
	if ordinal >= IslandOwnerSlotCountV2 || epoch == 0 ||
		epoch > IslandCapabilityEpochMaxV2 {
		return 0, fmt.Errorf("island capability identity is out of range")
	}
	return IslandCapabilityV2(epoch<<16 | uint64(ordinal)), nil
}

func DecodeIslandCapabilityV2(
	capability IslandCapabilityV2,
) (uint32, uint64, error) {
	word := uint64(capability)
	if word == 0 {
		return 0, 0, fmt.Errorf("island capability is zero")
	}
	ordinal := uint32(word & 0xffff)
	epoch := word >> 16
	if epoch == 0 || epoch > IslandCapabilityEpochMaxV2 ||
		ordinal >= IslandOwnerSlotCountV2 {
		return 0, 0, fmt.Errorf("island capability is malformed")
	}
	return ordinal, epoch, nil
}

func NextIslandCapabilityEpochV2(current uint64) (uint64, bool) {
	if current == 0 || current >= IslandCapabilityEpochMaxV2 {
		return 0, false
	}
	return current + 1, true
}

func NextIslandLifecycleGenerationV2(current uint64) (uint64, bool) {
	if current == 0 || current == math.MaxUint64 {
		return 0, false
	}
	return current + 1, true
}

func NewIslandOwnerRuntimeV1(
	arenaGeneration uint64,
	parent runtimeabi.MemoryDomainBindingV1,
	driver IslandBackingDriverV1,
	profile IslandProfileV1,
) (*IslandOwnerRuntimeV1, error) {
	if arenaGeneration == 0 {
		return nil, fmt.Errorf("island owner arena generation is zero")
	}
	if parent.DomainHandle != runtimeabi.MemoryProcessRootDomainHandleV2 ||
		parent.AllocatorAuthority != runtimeabi.MemoryProcessRootAllocatorAuthorityV1 {
		return nil, fmt.Errorf("island parent is not the process root binding")
	}
	if driver == nil {
		return nil, fmt.Errorf("island backing driver is nil")
	}
	if profile != IslandProfileNormalV1 && profile != IslandProfileDebugV1 {
		return nil, fmt.Errorf("island profile %d is invalid", profile)
	}

	backing := make([]byte, IslandOwnerArenaBytesV2+int(islandOwnerArenaAlignmentV2)-1)
	base := uintptr(unsafe.Pointer(&backing[0]))
	offset := (-base) & (islandOwnerArenaAlignmentV2 - 1)
	rows := unsafe.Slice(
		(*IslandOwnerSlotV2)(unsafe.Add(unsafe.Pointer(&backing[0]), offset)),
		IslandOwnerSlotCountV2,
	)
	runtime := &IslandOwnerRuntimeV1{
		arenaGeneration: arenaGeneration,
		parent:          parent,
		driver:          driver,
		profile:         profile,
		arenaBacking:    backing,
		rows:            rows,
		freeHead:        1,
	}
	for ordinal := uint32(0); ordinal < IslandOwnerSlotCountV2; ordinal++ {
		row := &runtime.rows[ordinal]
		row.ordinal = ordinal
		if ordinal+1 < IslandOwnerSlotCountV2 {
			row.freeNextOrdinalPlusOne = ordinal + 2
		}
	}
	return runtime, nil
}

func (runtime *IslandOwnerRuntimeV1) NewV1(
	capacityBytes uint64,
) (IslandCapabilityV2, runtimeabi.MemoryRuntimeV2StatusCode, error) {
	if runtime == nil {
		return 0, runtimeabi.MemoryRuntimeV2StatusInvalidArgument, nil
	}
	if capacityBytes > IslandCapacityMaxBytesV2 {
		return 0, runtimeabi.MemoryRuntimeV2StatusBudgetExceeded, nil
	}
	runtime.mu.Lock()
	defer runtime.mu.Unlock()

	headerBytes, flags := runtime.profileFieldsLocked()
	backingBytes, mappedBytes, ok := islandBackingExtentsV2(
		capacityBytes,
		uint64(headerBytes),
	)
	if !ok {
		return 0, runtimeabi.MemoryRuntimeV2StatusSizeOverflow, nil
	}
	ordinal, row, generation, epoch, ok := runtime.reserveRowLocked()
	if !ok {
		return 0, runtimeabi.MemoryRuntimeV2StatusResourceExhausted, nil
	}
	debugCreditsReserved := false
	if runtime.profile == IslandProfileDebugV1 {
		if !runtime.reserveDebugCreditsLocked(mappedBytes) {
			runtime.rollbackOpeningRowLocked(row)
			return 0, runtimeabi.MemoryRuntimeV2StatusResourceExhausted, nil
		}
		debugCreditsReserved = true
	}
	capability, err := EncodeIslandCapabilityV2(ordinal, epoch)
	if err != nil {
		panic("island owner reserved an unencodable capability")
	}
	owner := islandOwnerIdentityV2(ordinal, generation)
	row.capacityBytes = capacityBytes
	row.activeHeaderBytes = headerBytes
	row.backingFlags = flags
	row.backingBytes = backingBytes
	row.mappedBytes = mappedBytes
	row.operationGate.word.Store(0)

	result, status, openErr := runtime.driver.OpenIslandV1(IslandOpenRequestV1{
		Parent:        runtime.parent,
		Owner:         owner,
		Capability:    capability,
		CapacityBytes: capacityBytes,
		HeaderBytes:   headerBytes,
		Flags:         flags,
	})
	if status != runtimeabi.MemoryRuntimeV2StatusOK || openErr != nil {
		if result != (IslandOpenResultV1{}) {
			runtime.closeInvalidOpenLocked(
				row,
				capability,
				result,
				mappedBytes,
				debugCreditsReserved,
			)
			if openErr != nil {
				return 0, runtimeabi.MemoryRuntimeV2StatusInvalidArgument,
					fmt.Errorf("island backing failure returned a nonzero result: %w", openErr)
			}
			return 0, runtimeabi.MemoryRuntimeV2StatusInvalidArgument,
				fmt.Errorf("island backing failure returned a nonzero result")
		}
		runtime.rollbackOpeningRowLocked(row)
		if debugCreditsReserved {
			runtime.releaseDebugReservationLocked(mappedBytes)
		}
		if status == runtimeabi.MemoryRuntimeV2StatusOK {
			status = runtimeabi.MemoryRuntimeV2StatusOSError
		}
		return 0, status, openErr
	}
	if err := validateIslandOpenResultV1(result, backingBytes, mappedBytes); err != nil {
		runtime.closeInvalidOpenLocked(
			row,
			capability,
			result,
			mappedBytes,
			debugCreditsReserved,
		)
		return 0, runtimeabi.MemoryRuntimeV2StatusInvalidArgument, err
	}

	row.domainHandle = result.Binding.DomainHandle
	row.allocatorAuthority = result.Binding.AllocatorAuthority
	row.backingBase = result.BackingBase
	row.backingBytes = result.BackingBytes
	row.allocationToken = result.AllocationToken
	row.mappedBytes = result.MappedBytes
	row.state.Store(uint32(IslandOwnerActiveV2))
	return capability, runtimeabi.MemoryRuntimeV2StatusOK, nil
}

func (runtime *IslandOwnerRuntimeV1) closeInvalidOpenLocked(
	row *IslandOwnerSlotV2,
	capability IslandCapabilityV2,
	result IslandOpenResultV1,
	reservedMappedBytes uint64,
	debugCreditsReserved bool,
) {
	row.domainHandle = result.Binding.DomainHandle
	row.allocatorAuthority = result.Binding.AllocatorAuthority
	row.backingBase = result.BackingBase
	row.backingBytes = result.BackingBytes
	row.allocationToken = result.AllocationToken
	row.mappedBytes = result.MappedBytes
	row.state.Store(uint32(IslandOwnerClosingV2))
	row.operationGate.word.Store(IslandAdmissionClosedV2)
	closeStatus, closeErr := runtime.driver.CloseIslandV1(
		runtime.closeRequestLocked(row, capability),
	)
	if closeStatus != runtimeabi.MemoryRuntimeV2StatusOK || closeErr != nil {
		return
	}
	runtime.finishNormalCloseLocked(row)
	if debugCreditsReserved {
		runtime.releaseDebugReservationLocked(reservedMappedBytes)
	}
}

func (runtime *IslandOwnerRuntimeV1) MakeV1(
	capability IslandCapabilityV2,
	sizeBytes uint64,
	alignment uint64,
) (IslandAllocationV1, runtimeabi.MemoryRuntimeV2StatusCode, error) {
	if runtime == nil {
		return IslandAllocationV1{}, runtimeabi.MemoryRuntimeV2StatusInvalidArgument, nil
	}
	if status := runtimeabi.ValidateMemoryAllocationAlignmentV2(alignment); status !=
		runtimeabi.MemoryRuntimeV2StatusOK {
		return IslandAllocationV1{}, status, nil
	}
	runtime.mu.Lock()
	defer runtime.mu.Unlock()
	row, status, acquireErr := runtime.acquireActiveRowLocked(capability)
	if status != runtimeabi.MemoryRuntimeV2StatusOK {
		return IslandAllocationV1{}, status, acquireErr
	}
	defer runtime.releaseOperationPinLocked(row)

	bump := row.bumpBytes.Load()
	aligned, ok := checkedAlignUpV2(bump, alignment)
	if !ok || sizeBytes > math.MaxUint64-aligned {
		return IslandAllocationV1{}, runtimeabi.MemoryRuntimeV2StatusSizeOverflow, nil
	}
	end := aligned + sizeBytes
	if end > row.capacityBytes {
		return IslandAllocationV1{}, runtimeabi.MemoryRuntimeV2StatusBudgetExceeded, nil
	}
	payloadBase, ok := checkedAddV2(row.backingBase, uint64(row.activeHeaderBytes))
	if !ok || aligned > math.MaxUint64-payloadBase {
		return IslandAllocationV1{}, runtimeabi.MemoryRuntimeV2StatusSizeOverflow, nil
	}
	row.bumpBytes.Store(end)
	return IslandAllocationV1{
		Capability:     capability,
		PayloadAddress: payloadBase + aligned,
		OffsetBytes:    aligned,
		SizeBytes:      sizeBytes,
		Alignment:      alignment,
	}, runtimeabi.MemoryRuntimeV2StatusOK, nil
}

func (runtime *IslandOwnerRuntimeV1) ResetV1(
	capability IslandCapabilityV2,
	compilerBorrowsClosed bool,
) (IslandCapabilityV2, runtimeabi.MemoryRuntimeV2StatusCode, error) {
	if runtime == nil {
		return 0, runtimeabi.MemoryRuntimeV2StatusInvalidArgument, nil
	}
	if !compilerBorrowsClosed {
		return 0, runtimeabi.MemoryRuntimeV2StatusBusy, nil
	}
	runtime.mu.Lock()
	defer runtime.mu.Unlock()
	row, status, acquireErr := runtime.acquireActiveRowLocked(capability)
	if status != runtimeabi.MemoryRuntimeV2StatusOK {
		if acquireErr == nil && status == runtimeabi.MemoryRuntimeV2StatusResourceExhausted {
			acquireErr = &IslandRuntimeFatalErrorV1{Code: "island_reset_pin_exhausted"}
		}
		return 0, status, acquireErr
	}
	oldEpoch := row.capabilityEpoch.Load()
	newEpoch, ok := NextIslandCapabilityEpochV2(oldEpoch)
	if !ok {
		runtime.releaseOperationPinLocked(row)
		return 0, runtimeabi.MemoryRuntimeV2StatusResourceExhausted,
			&IslandRuntimeFatalErrorV1{Code: "island_reset_epoch_exhausted"}
	}
	if gateStatus := row.operationGate.promoteExclusive(); gateStatus != islandGateOKV2 {
		return 0, gateStatusToMemoryStatusV2(gateStatus),
			&IslandRuntimeFatalErrorV1{Code: "island_reset_exclusive_admission"}
	}
	if !runtime.rowMatchesCapabilityLocked(row, capability, IslandOwnerActiveV2) {
		return 0, runtimeabi.MemoryRuntimeV2StatusDomainMismatch,
			fmt.Errorf("island identity changed after exclusive admission")
	}
	successor, err := EncodeIslandCapabilityV2(row.ordinal, newEpoch)
	if err != nil {
		panic("island reset prepared an unencodable capability")
	}
	row.state.Store(uint32(IslandOwnerResettingV2))
	used := row.bumpBytes.Load()
	payloadBase, ok := checkedAddV2(row.backingBase, uint64(row.activeHeaderBytes))
	if !ok || used > row.capacityBytes {
		return 0, runtimeabi.MemoryRuntimeV2StatusOSError,
			fmt.Errorf("island reset metadata is corrupt")
	}
	err = runtime.driver.ScrubIslandV1(IslandScrubRequestV1{
		Owner:               islandOwnerIdentityV2(row.ordinal, row.lifecycleGeneration.Load()),
		Capability:          capability,
		SuccessorCapability: successor,
		Binding: runtimeabi.MemoryDomainBindingV1{
			DomainHandle:       row.domainHandle,
			AllocatorAuthority: row.allocatorAuthority,
		},
		PayloadBase:         payloadBase,
		UsedBytes:           used,
		PriorEpoch:          oldEpoch,
		LifecycleGeneration: row.lifecycleGeneration.Load(),
	})
	if err != nil {
		return 0, runtimeabi.MemoryRuntimeV2StatusOSError, err
	}
	row.lastScrubbedEpoch = oldEpoch
	row.bumpBytes.Store(0)
	row.capabilityEpoch.Store(newEpoch)
	row.state.Store(uint32(IslandOwnerActiveV2))
	row.operationGate.word.Store(0)
	return successor, runtimeabi.MemoryRuntimeV2StatusOK, nil
}

func (runtime *IslandOwnerRuntimeV1) DropV1(
	capability IslandCapabilityV2,
	compilerBorrowsClosed bool,
) (runtimeabi.MemoryRuntimeV2StatusCode, error) {
	if runtime == nil {
		return runtimeabi.MemoryRuntimeV2StatusInvalidArgument, nil
	}
	if !compilerBorrowsClosed {
		return runtimeabi.MemoryRuntimeV2StatusBusy, nil
	}
	runtime.mu.Lock()
	defer runtime.mu.Unlock()
	row, status, acquireErr := runtime.acquireActiveRowLocked(capability)
	if status != runtimeabi.MemoryRuntimeV2StatusOK {
		if acquireErr == nil && status == runtimeabi.MemoryRuntimeV2StatusResourceExhausted {
			acquireErr = &IslandRuntimeFatalErrorV1{Code: "island_drop_pin_exhausted"}
		}
		return status, acquireErr
	}
	if gateStatus := row.operationGate.promoteExclusive(); gateStatus != islandGateOKV2 {
		return gateStatusToMemoryStatusV2(gateStatus),
			&IslandRuntimeFatalErrorV1{Code: "island_drop_exclusive_admission"}
	}
	if !runtime.rowMatchesCapabilityLocked(row, capability, IslandOwnerActiveV2) {
		return runtimeabi.MemoryRuntimeV2StatusDomainMismatch,
			fmt.Errorf("island identity changed after exclusive admission")
	}
	row.state.Store(uint32(IslandOwnerClosingV2))
	return runtime.closeRowLocked(row, capability)
}

func (runtime *IslandOwnerRuntimeV1) RetryDropV1(
	capability IslandCapabilityV2,
) (runtimeabi.MemoryRuntimeV2StatusCode, error) {
	if runtime == nil {
		return runtimeabi.MemoryRuntimeV2StatusInvalidArgument, nil
	}
	runtime.mu.Lock()
	defer runtime.mu.Unlock()
	ordinal, epoch, err := DecodeIslandCapabilityV2(capability)
	if err != nil {
		return runtimeabi.MemoryRuntimeV2StatusInvalidArgument, nil
	}
	row := &runtime.rows[ordinal]
	if IslandOwnerStateV2(row.state.Load()) != IslandOwnerClosingV2 ||
		row.capabilityEpoch.Load() != epoch ||
		row.operationGate.word.Load() != IslandAdmissionClosedV2 ||
		!runtime.rowMatchesCapabilityLocked(row, capability, IslandOwnerClosingV2) {
		return runtimeabi.MemoryRuntimeV2StatusStaleHandle, nil
	}
	return runtime.closeRowLocked(row, capability)
}

func (runtime *IslandOwnerRuntimeV1) MoveV1(
	capability IslandCapabilityV2,
	compilerBorrowsClosed bool,
) (IslandCapabilityV2, runtimeabi.MemoryRuntimeV2StatusCode) {
	if runtime == nil {
		return 0, runtimeabi.MemoryRuntimeV2StatusInvalidArgument
	}
	if !compilerBorrowsClosed {
		return 0, runtimeabi.MemoryRuntimeV2StatusBusy
	}
	runtime.mu.Lock()
	defer runtime.mu.Unlock()
	row, status, _ := runtime.acquireActiveRowLocked(capability)
	if status != runtimeabi.MemoryRuntimeV2StatusOK {
		return 0, status
	}
	runtime.releaseOperationPinLocked(row)
	return capability, runtimeabi.MemoryRuntimeV2StatusOK
}

func (runtime *IslandOwnerRuntimeV1) SnapshotV1(
	capability IslandCapabilityV2,
) (IslandOwnerSnapshotV1, bool) {
	return runtime.snapshotForStateV1(capability, IslandOwnerActiveV2)
}

func (runtime *IslandOwnerRuntimeV1) ClosingSnapshotV1(
	capability IslandCapabilityV2,
) (IslandOwnerSnapshotV1, bool) {
	return runtime.snapshotForStateV1(capability, IslandOwnerClosingV2)
}

func (runtime *IslandOwnerRuntimeV1) ConservationV1() IslandOwnerConservationV1 {
	if runtime == nil {
		return IslandOwnerConservationV1{}
	}
	runtime.mu.Lock()
	defer runtime.mu.Unlock()
	result := IslandOwnerConservationV1{
		Total:                IslandOwnerSlotCountV2,
		ReservedVirtualBytes: runtime.reservedVirtualBytes,
		RetainedVirtualBytes: runtime.retainedVirtualBytes,
		ReservedMappings:     runtime.reservedMappings,
		RetainedMappings:     runtime.retainedMappings,
	}
	for index := range runtime.rows {
		switch IslandOwnerStateV2(runtime.rows[index].state.Load()) {
		case IslandOwnerFreeV2:
			result.Free++
		case IslandOwnerOpeningV2:
			result.Opening++
		case IslandOwnerActiveV2:
			result.Active++
		case IslandOwnerResettingV2:
			result.Resetting++
		case IslandOwnerClosingV2:
			result.Closing++
		case IslandOwnerRetainedV2:
			result.Retained++
		case IslandOwnerRetiredV2:
			result.Retired++
		}
	}
	return result
}

func (runtime *IslandOwnerRuntimeV1) ValidateV1() error {
	if runtime == nil {
		return fmt.Errorf("island owner runtime is nil")
	}
	runtime.mu.Lock()
	defer runtime.mu.Unlock()
	if len(runtime.rows) != IslandOwnerSlotCountV2 ||
		len(runtime.arenaBacking) < IslandOwnerArenaBytesV2 {
		return fmt.Errorf("island owner arena extent is invalid")
	}
	if uintptr(unsafe.Pointer(&runtime.rows[0]))%islandOwnerArenaAlignmentV2 != 0 {
		return fmt.Errorf("island owner arena is not 64-byte aligned")
	}
	freeSeen := make(map[uint32]struct{})
	for cursor := runtime.freeHead; cursor != islandOwnerInvalidFreeOrdinalV2; {
		ordinal := cursor - 1
		if ordinal >= IslandOwnerSlotCountV2 {
			return fmt.Errorf("island free list ordinal is out of range")
		}
		if _, duplicate := freeSeen[ordinal]; duplicate {
			return fmt.Errorf("island free list contains a cycle")
		}
		freeSeen[ordinal] = struct{}{}
		row := &runtime.rows[ordinal]
		if IslandOwnerStateV2(row.state.Load()) != IslandOwnerFreeV2 {
			return fmt.Errorf("island free list contains a non-FREE row")
		}
		cursor = row.freeNextOrdinalPlusOne
	}
	var retainedVirtual uint64
	var retainedMappings uint32
	var reservedVirtual uint64
	var reservedMappings uint32
	for ordinal := uint32(0); ordinal < IslandOwnerSlotCountV2; ordinal++ {
		row := &runtime.rows[ordinal]
		state := IslandOwnerStateV2(row.state.Load())
		if row.ordinal != ordinal || row.reservedZero0 != 0 {
			return fmt.Errorf("island owner row %d identity or reserved bytes drifted", ordinal)
		}
		epoch := row.capabilityEpoch.Load()
		if epoch > IslandCapabilityEpochMaxV2 || row.bumpBytes.Load() > row.capacityBytes ||
			row.capacityBytes > IslandCapacityMaxBytesV2 ||
			row.backingFlags&^islandBackingKnownFlagsV2 != 0 {
			return fmt.Errorf("island owner row %d bounds are invalid", ordinal)
		}
		_, listedFree := freeSeen[ordinal]
		if (state == IslandOwnerFreeV2) != listedFree {
			return fmt.Errorf("island owner row %d free-list conservation failed", ordinal)
		}
		if state != IslandOwnerFreeV2 && state != IslandOwnerRetiredV2 {
			if row.lifecycleGeneration.Load() == 0 || epoch == 0 {
				return fmt.Errorf("live island row %d has a zero identity", ordinal)
			}
			headerBytes, profileFlags := runtime.profileFieldsLocked()
			wantFlags := profileFlags
			if state == IslandOwnerRetainedV2 {
				wantFlags |= IslandBackingFlagRetainedV2
			}
			backingBytes, mappedBytes, ok := islandBackingExtentsV2(
				row.capacityBytes,
				uint64(headerBytes),
			)
			if !ok || row.activeHeaderBytes != headerBytes ||
				row.backingFlags != wantFlags || row.backingBytes != backingBytes ||
				row.mappedBytes != mappedBytes {
				return fmt.Errorf("live island row %d extent or profile drifted", ordinal)
			}
			if row.lastScrubbedEpoch != 0 &&
				(epoch <= 1 || row.lastScrubbedEpoch != epoch-1) {
				return fmt.Errorf("live island row %d scrub epoch drifted", ordinal)
			}
			if state != IslandOwnerOpeningV2 {
				if row.backingBase == 0 ||
					row.backingBase%islandBackingPageBytesV2 != 0 ||
					row.backingBase > math.MaxUint64-row.mappedBytes {
					return fmt.Errorf("live island row %d backing identity is invalid", ordinal)
				}
				if _, _, err := runtimeabi.UnpackMemoryAllocationTokenV2(
					row.allocationToken,
				); err != nil {
					return fmt.Errorf("live island row %d allocation token is invalid", ordinal)
				}
				if state != IslandOwnerRetainedV2 {
					if err := validateIslandBindingV1(runtimeabi.MemoryDomainBindingV1{
						DomainHandle:       row.domainHandle,
						AllocatorAuthority: row.allocatorAuthority,
					}); err != nil {
						return fmt.Errorf("live island row %d binding is invalid: %w", ordinal, err)
					}
				}
			}
			if row.backingFlags&IslandBackingFlagDebugV2 != 0 {
				if reservedVirtual > math.MaxUint64-row.mappedBytes {
					return fmt.Errorf("reserved island byte count overflow")
				}
				reservedVirtual += row.mappedBytes
				reservedMappings++
			}
		}
		switch state {
		case IslandOwnerFreeV2:
			if row.domainHandle != 0 || row.allocatorAuthority != 0 ||
				row.operationGate.word.Load() != 0 || row.capacityBytes != 0 ||
				row.backingBase != 0 || row.backingBytes != 0 ||
				row.allocationToken != 0 || row.bumpBytes.Load() != 0 ||
				row.activeHeaderBytes != 0 || row.backingFlags != 0 ||
				row.debugRetentionSequence != 0 || row.mappedBytes != 0 ||
				row.lastScrubbedEpoch != 0 {
				return fmt.Errorf("FREE island row %d retained live authority", ordinal)
			}
		case IslandOwnerOpeningV2, IslandOwnerActiveV2:
			if row.operationGate.word.Load() > IslandOperationPinMaxV2 ||
				row.domainHandle == 0 && state == IslandOwnerActiveV2 ||
				row.allocatorAuthority == 0 && state == IslandOwnerActiveV2 {
				return fmt.Errorf("live island row %d publication is incomplete", ordinal)
			}
		case IslandOwnerResettingV2, IslandOwnerClosingV2:
			if row.operationGate.word.Load() != IslandAdmissionClosedV2 ||
				row.domainHandle == 0 || row.allocatorAuthority == 0 {
				return fmt.Errorf("exclusive island row %d lost close identity", ordinal)
			}
		case IslandOwnerRetainedV2:
			if row.operationGate.word.Load() != IslandAdmissionClosedV2 ||
				row.domainHandle != 0 || row.allocatorAuthority != 0 ||
				row.debugRetentionSequence == 0 ||
				row.backingFlags&(IslandBackingFlagDebugV2|IslandBackingFlagRetainedV2) !=
					IslandBackingFlagDebugV2|IslandBackingFlagRetainedV2 {
				return fmt.Errorf("RETAINED island row %d is incomplete", ordinal)
			}
			if retainedVirtual > math.MaxUint64-row.mappedBytes {
				return fmt.Errorf("retained island byte count overflow")
			}
			retainedVirtual += row.mappedBytes
			retainedMappings++
		case IslandOwnerRetiredV2:
			if row.operationGate.word.Load() != IslandAdmissionClosedV2 ||
				row.domainHandle != 0 || row.allocatorAuthority != 0 ||
				row.capacityBytes != 0 || row.backingBase != 0 ||
				row.backingBytes != 0 || row.allocationToken != 0 ||
				row.bumpBytes.Load() != 0 || row.activeHeaderBytes != 0 ||
				row.backingFlags != 0 || row.debugRetentionSequence != 0 ||
				row.mappedBytes != 0 || row.lastScrubbedEpoch != 0 {
				return fmt.Errorf("RETIRED island row %d reopened admission", ordinal)
			}
		default:
			return fmt.Errorf("island owner row %d has invalid state %d", ordinal, state)
		}
	}
	if runtime.reservedVirtualBytes != reservedVirtual ||
		runtime.reservedMappings != reservedMappings ||
		runtime.retainedVirtualBytes != retainedVirtual ||
		runtime.retainedMappings != retainedMappings ||
		runtime.retainedVirtualBytes > runtime.reservedVirtualBytes ||
		runtime.retainedMappings > runtime.reservedMappings ||
		runtime.reservedVirtualBytes > IslandDebugVirtualCapBytesV1 ||
		runtime.reservedMappings > IslandDebugMappingCapV1 {
		return fmt.Errorf("island debug governor conservation failed")
	}
	return nil
}

func (runtime *IslandOwnerRuntimeV1) DescriptorV2() runtimeabi.MemoryTypedOwnerArenaDescriptorV2 {
	if runtime == nil {
		return runtimeabi.MemoryTypedOwnerArenaDescriptorV2{}
	}
	descriptor, ok := runtimeabi.MemoryTypedOwnerArenaDescriptorForClassV2(
		runtimeabi.MemoryTypedOwnerResolverIslandV2,
		runtime.arenaGeneration,
	)
	if !ok {
		panic("architecture-fixed Island typed-owner descriptor is unavailable")
	}
	return descriptor
}

func (runtime *IslandOwnerRuntimeV1) OwnerSnapshotV2(
	owner runtimeabi.MemoryDomainOwnerIdentityV1,
) (runtimeabi.MemoryTypedOwnerSnapshotV2, bool) {
	if runtime == nil || owner.Kind != runtimeabi.MemoryDomainOwnerIslandV2 ||
		owner.Handle == 0 || owner.Handle > IslandOwnerSlotCountV2 {
		return runtimeabi.MemoryTypedOwnerSnapshotV2{}, false
	}
	runtime.mu.Lock()
	defer runtime.mu.Unlock()
	row := &runtime.rows[owner.Handle-1]
	if row.lifecycleGeneration.Load() != owner.Generation {
		return runtimeabi.MemoryTypedOwnerSnapshotV2{}, false
	}
	var state runtimeabi.MemoryTypedOwnerStateV2
	switch IslandOwnerStateV2(row.state.Load()) {
	case IslandOwnerOpeningV2:
		state = runtimeabi.MemoryTypedOwnerOpeningV2
	case IslandOwnerActiveV2:
		state = runtimeabi.MemoryTypedOwnerActiveV2
	case IslandOwnerClosingV2:
		state = runtimeabi.MemoryTypedOwnerClosingV2
	case IslandOwnerFreeV2:
		state = runtimeabi.MemoryTypedOwnerFreeV2
	case IslandOwnerRetiredV2:
		state = runtimeabi.MemoryTypedOwnerRetiredV2
	default:
		return runtimeabi.MemoryTypedOwnerSnapshotV2{}, false
	}
	return runtimeabi.MemoryTypedOwnerSnapshotV2{
		State: state,
		Owner: owner,
		Parent: runtimeabi.MemoryDomainOwnerIdentityV1{
			Kind: runtimeabi.MemoryDomainOwnerProcessV2, Handle: 1, Generation: 1,
		},
		IslandCapacity: row.capacityBytes,
		Binding: runtimeabi.MemoryDomainBindingV1{
			DomainHandle: row.domainHandle, AllocatorAuthority: row.allocatorAuthority,
		},
	}, true
}

func TransferRegionsV2(
	runtime *runtimeabi.MemoryAllocatorV2,
	request RegionTransferRequestV2,
) (runtimeabi.MemoryRuntimeV2StatusCode, error) {
	if runtime == nil {
		return runtimeabi.MemoryRuntimeV2StatusInvalidArgument, nil
	}
	if len(request.Entries) > RegionTransferMaxEntriesV2 {
		// Native domain_move validates the destination authority and the
		// transfer kind before the count, then returns RESOURCE_EXHAUSTED.
		if request.Destination.AllocatorAuthority == 0 ||
			request.TransferKind < runtimeabi.MemoryTransferActorMessageV2 ||
			request.TransferKind > runtimeabi.MemoryTransferTaskResultV2 {
			return runtimeabi.MemoryRuntimeV2StatusInvalidArgument, nil
		}
		return runtimeabi.MemoryRuntimeV2StatusResourceExhausted, nil
	}
	if !request.CompilerBorrowsClosed {
		return runtimeabi.MemoryRuntimeV2StatusBusy, nil
	}
	return runtime.DomainMoveV2(
		request.Entries,
		request.Destination,
		request.TransferKind,
		request.LogicalBytes,
		0,
	)
}

func (runtime *IslandOwnerRuntimeV1) profileFieldsLocked() (uint32, uint32) {
	if runtime.profile == IslandProfileDebugV1 {
		return IslandDebugHeaderBytesV2, IslandBackingFlagDebugV2
	}
	return IslandNormalHeaderBytesV2, 0
}

func (runtime *IslandOwnerRuntimeV1) reserveRowLocked() (
	uint32,
	*IslandOwnerSlotV2,
	uint64,
	uint64,
	bool,
) {
	for runtime.freeHead != islandOwnerInvalidFreeOrdinalV2 {
		ordinal := runtime.freeHead - 1
		row := &runtime.rows[ordinal]
		runtime.freeHead = row.freeNextOrdinalPlusOne
		row.freeNextOrdinalPlusOne = 0
		if IslandOwnerStateV2(row.state.Load()) != IslandOwnerFreeV2 {
			panic("island owner free list contains a non-FREE row")
		}
		generation := row.lifecycleGeneration.Load()
		epoch := row.capabilityEpoch.Load()
		if generation == 0 && epoch == 0 {
			generation = 1
			epoch = 1
		} else if generation == 0 || epoch == 0 ||
			epoch > IslandCapabilityEpochMaxV2 {
			row.operationGate.word.Store(IslandAdmissionClosedV2)
			row.state.Store(uint32(IslandOwnerRetiredV2))
			continue
		}
		runtime.clearNonidentityLocked(row)
		row.lifecycleGeneration.Store(generation)
		row.capabilityEpoch.Store(epoch)
		row.operationGate.word.Store(0)
		row.state.Store(uint32(IslandOwnerOpeningV2))
		return ordinal, row, generation, epoch, true
	}
	return 0, nil, 0, 0, false
}

func (runtime *IslandOwnerRuntimeV1) rollbackOpeningRowLocked(row *IslandOwnerSlotV2) {
	if row == nil {
		return
	}
	runtime.publishFreeOrRetiredLocked(row)
}

func (runtime *IslandOwnerRuntimeV1) pushFreeLocked(row *IslandOwnerSlotV2) {
	row.freeNextOrdinalPlusOne = runtime.freeHead
	runtime.freeHead = row.ordinal + 1
}

func (runtime *IslandOwnerRuntimeV1) clearNonidentityLocked(row *IslandOwnerSlotV2) {
	row.capacityBytes = 0
	row.domainHandle = 0
	row.allocatorAuthority = 0
	row.backingBase = 0
	row.backingBytes = 0
	row.allocationToken = 0
	row.bumpBytes.Store(0)
	row.activeHeaderBytes = 0
	row.backingFlags = 0
	row.reservedZero0 = 0
	row.debugRetentionSequence = 0
	row.mappedBytes = 0
	row.lastScrubbedEpoch = 0
}

func (runtime *IslandOwnerRuntimeV1) reserveDebugCreditsLocked(mappedBytes uint64) bool {
	if runtime.reservedVirtualBytes > IslandDebugVirtualCapBytesV1 ||
		runtime.reservedMappings >= IslandDebugMappingCapV1 ||
		mappedBytes > IslandDebugVirtualCapBytesV1-runtime.reservedVirtualBytes {
		return false
	}
	runtime.reservedMappings++
	runtime.reservedVirtualBytes += mappedBytes
	return true
}

func (runtime *IslandOwnerRuntimeV1) releaseDebugReservationLocked(mappedBytes uint64) {
	if runtime.reservedMappings == 0 || runtime.reservedVirtualBytes < mappedBytes {
		panic("island debug reservation underflow")
	}
	runtime.reservedMappings--
	runtime.reservedVirtualBytes -= mappedBytes
}

func (runtime *IslandOwnerRuntimeV1) acquireActiveRowLocked(
	capability IslandCapabilityV2,
) (*IslandOwnerSlotV2, runtimeabi.MemoryRuntimeV2StatusCode, error) {
	ordinal, epoch, err := DecodeIslandCapabilityV2(capability)
	if err != nil {
		return nil, runtimeabi.MemoryRuntimeV2StatusInvalidArgument, nil
	}
	row := &runtime.rows[ordinal]
	if IslandOwnerStateV2(row.state.Load()) != IslandOwnerActiveV2 ||
		row.capabilityEpoch.Load() != epoch {
		return nil, runtimeabi.MemoryRuntimeV2StatusStaleHandle, nil
	}
	if gateStatus := row.operationGate.acquire(); gateStatus != islandGateOKV2 {
		status := gateStatusToMemoryStatusV2(gateStatus)
		if gateStatus == islandGateResourceExhaustedV2 {
			return nil, status, nil
		}
		return nil, status, &IslandRuntimeFatalErrorV1{Code: "island_operation_gate"}
	}
	if !runtime.rowMatchesCapabilityLocked(row, capability, IslandOwnerActiveV2) {
		runtime.releaseOperationPinLocked(row)
		return nil, runtimeabi.MemoryRuntimeV2StatusDomainMismatch,
			&IslandRuntimeFatalErrorV1{Code: "island_complete_identity"}
	}
	return row, runtimeabi.MemoryRuntimeV2StatusOK, nil
}

func (runtime *IslandOwnerRuntimeV1) rowMatchesCapabilityLocked(
	row *IslandOwnerSlotV2,
	capability IslandCapabilityV2,
	state IslandOwnerStateV2,
) bool {
	ordinal, epoch, err := DecodeIslandCapabilityV2(capability)
	if err != nil || row == nil || row.ordinal != ordinal ||
		IslandOwnerStateV2(row.state.Load()) != state ||
		row.capabilityEpoch.Load() != epoch ||
		row.lifecycleGeneration.Load() == 0 ||
		row.capacityBytes > IslandCapacityMaxBytesV2 ||
		row.backingBase == 0 || row.backingBase%islandBackingPageBytesV2 != 0 ||
		row.mappedBytes == 0 || row.backingBase > math.MaxUint64-row.mappedBytes ||
		row.bumpBytes.Load() > row.capacityBytes || row.freeNextOrdinalPlusOne != 0 ||
		row.reservedZero0 != 0 || row.debugRetentionSequence != 0 {
		return false
	}
	headerBytes, flags := runtime.profileFieldsLocked()
	backingBytes, mappedBytes, ok := islandBackingExtentsV2(
		row.capacityBytes,
		uint64(headerBytes),
	)
	if !ok || row.activeHeaderBytes != headerBytes || row.backingFlags != flags ||
		row.backingBytes != backingBytes || row.mappedBytes != mappedBytes {
		return false
	}
	if row.lastScrubbedEpoch != 0 &&
		(epoch <= 1 || row.lastScrubbedEpoch != epoch-1) {
		return false
	}
	if err := validateIslandBindingV1(runtimeabi.MemoryDomainBindingV1{
		DomainHandle:       row.domainHandle,
		AllocatorAuthority: row.allocatorAuthority,
	}); err != nil {
		return false
	}
	if _, _, err := runtimeabi.UnpackMemoryAllocationTokenV2(
		row.allocationToken,
	); err != nil {
		return false
	}
	return true
}

func (runtime *IslandOwnerRuntimeV1) releaseOperationPinLocked(row *IslandOwnerSlotV2) {
	if row == nil || row.operationGate.release() != islandGateOKV2 {
		panic("island operation gate release failed")
	}
}

func (runtime *IslandOwnerRuntimeV1) closeRowLocked(
	row *IslandOwnerSlotV2,
	capability IslandCapabilityV2,
) (runtimeabi.MemoryRuntimeV2StatusCode, error) {
	debug := row.backingFlags&IslandBackingFlagDebugV2 != 0
	if debug && runtime.retentionSequence == math.MaxUint64 {
		return runtimeabi.MemoryRuntimeV2StatusOSError,
			fmt.Errorf("island debug retention sequence is exhausted")
	}
	status, err := runtime.driver.CloseIslandV1(runtime.closeRequestLocked(row, capability))
	if status != runtimeabi.MemoryRuntimeV2StatusOK || err != nil {
		if status == runtimeabi.MemoryRuntimeV2StatusOK {
			status = runtimeabi.MemoryRuntimeV2StatusOSError
		}
		return status, err
	}
	if debug {
		runtime.retentionSequence++
		row.domainHandle = 0
		row.allocatorAuthority = 0
		row.debugRetentionSequence = runtime.retentionSequence
		row.backingFlags |= IslandBackingFlagRetainedV2
		runtime.retainedVirtualBytes += row.mappedBytes
		runtime.retainedMappings++
		row.state.Store(uint32(IslandOwnerRetainedV2))
		return runtimeabi.MemoryRuntimeV2StatusOK, nil
	}
	runtime.finishNormalCloseLocked(row)
	return runtimeabi.MemoryRuntimeV2StatusOK, nil
}

func (runtime *IslandOwnerRuntimeV1) finishNormalCloseLocked(row *IslandOwnerSlotV2) {
	row.domainHandle = 0
	row.allocatorAuthority = 0
	runtime.publishFreeOrRetiredLocked(row)
}

func (runtime *IslandOwnerRuntimeV1) publishFreeOrRetiredLocked(
	row *IslandOwnerSlotV2,
) {
	if row == nil {
		return
	}
	generation, generationOK := NextIslandLifecycleGenerationV2(
		row.lifecycleGeneration.Load(),
	)
	epoch, epochOK := NextIslandCapabilityEpochV2(row.capabilityEpoch.Load())
	runtime.clearNonidentityLocked(row)
	if !generationOK || !epochOK {
		row.operationGate.word.Store(IslandAdmissionClosedV2)
		row.state.Store(uint32(IslandOwnerRetiredV2))
		return
	}
	row.lifecycleGeneration.Store(generation)
	row.capabilityEpoch.Store(epoch)
	row.operationGate.word.Store(0)
	row.state.Store(uint32(IslandOwnerFreeV2))
	runtime.pushFreeLocked(row)
}

func (runtime *IslandOwnerRuntimeV1) closeRequestLocked(
	row *IslandOwnerSlotV2,
	capability IslandCapabilityV2,
) IslandCloseRequestV1 {
	return IslandCloseRequestV1{
		Owner:      islandOwnerIdentityV2(row.ordinal, row.lifecycleGeneration.Load()),
		Capability: capability,
		Binding: runtimeabi.MemoryDomainBindingV1{
			DomainHandle: row.domainHandle, AllocatorAuthority: row.allocatorAuthority,
		},
		BackingBase:         row.backingBase,
		BackingBytes:        row.backingBytes,
		AllocationToken:     row.allocationToken,
		MappedBytes:         row.mappedBytes,
		UsedBytes:           row.bumpBytes.Load(),
		HeaderBytes:         row.activeHeaderBytes,
		Flags:               row.backingFlags & IslandBackingFlagDebugV2,
		LifecycleGeneration: row.lifecycleGeneration.Load(),
		OperationGate:       row.operationGate.word.Load(),
	}
}

func (runtime *IslandOwnerRuntimeV1) snapshotForStateV1(
	capability IslandCapabilityV2,
	want IslandOwnerStateV2,
) (IslandOwnerSnapshotV1, bool) {
	if runtime == nil {
		return IslandOwnerSnapshotV1{}, false
	}
	ordinal, epoch, err := DecodeIslandCapabilityV2(capability)
	if err != nil {
		return IslandOwnerSnapshotV1{}, false
	}
	runtime.mu.Lock()
	defer runtime.mu.Unlock()
	row := &runtime.rows[ordinal]
	if IslandOwnerStateV2(row.state.Load()) != want ||
		row.capabilityEpoch.Load() != epoch ||
		!runtime.rowMatchesCapabilityLocked(row, capability, want) {
		return IslandOwnerSnapshotV1{}, false
	}
	return islandOwnerSnapshotV1(row), true
}

func islandOwnerSnapshotV1(row *IslandOwnerSlotV2) IslandOwnerSnapshotV1 {
	return IslandOwnerSnapshotV1{
		State:                  IslandOwnerStateV2(row.state.Load()),
		Ordinal:                row.ordinal,
		LifecycleGeneration:    row.lifecycleGeneration.Load(),
		CapabilityEpoch:        row.capabilityEpoch.Load(),
		CapacityBytes:          row.capacityBytes,
		DomainHandle:           row.domainHandle,
		AllocatorAuthority:     row.allocatorAuthority,
		BackingBase:            row.backingBase,
		BackingBytes:           row.backingBytes,
		AllocationToken:        row.allocationToken,
		BumpBytes:              row.bumpBytes.Load(),
		OperationGate:          row.operationGate.word.Load(),
		ActiveHeaderBytes:      row.activeHeaderBytes,
		BackingFlags:           row.backingFlags,
		DebugRetentionSequence: row.debugRetentionSequence,
		MappedBytes:            row.mappedBytes,
		LastScrubbedEpoch:      row.lastScrubbedEpoch,
	}
}

func islandOwnerIdentityV2(
	ordinal uint32,
	generation uint64,
) runtimeabi.MemoryDomainOwnerIdentityV1 {
	return runtimeabi.MemoryDomainOwnerIdentityV1{
		Kind:       runtimeabi.MemoryDomainOwnerIslandV2,
		Handle:     uint64(ordinal) + 1,
		Generation: generation,
	}
}

func validateIslandOpenResultV1(
	result IslandOpenResultV1,
	backingBytes uint64,
	mappedBytes uint64,
) error {
	if result.BackingBase == 0 || result.BackingBase%islandBackingPageBytesV2 != 0 ||
		result.BackingBytes != backingBytes || result.MappedBytes != mappedBytes ||
		result.MappedBytes == 0 || result.BackingBase > math.MaxUint64-result.MappedBytes {
		return fmt.Errorf("island backing open result has an invalid extent or binding")
	}
	if err := validateIslandBindingV1(result.Binding); err != nil {
		return fmt.Errorf("island backing binding is malformed: %w", err)
	}
	if _, _, err := runtimeabi.UnpackMemoryAllocationTokenV2(result.AllocationToken); err != nil {
		return fmt.Errorf("island backing allocation token is malformed: %w", err)
	}
	return nil
}

func validateIslandBindingV1(binding runtimeabi.MemoryDomainBindingV1) error {
	if binding.DomainHandle == 0 || binding.AllocatorAuthority == 0 ||
		binding.DomainHandle == runtimeabi.MemoryProcessRootDomainHandleV2 ||
		binding.AllocatorAuthority == runtimeabi.MemoryProcessRootAllocatorAuthorityV1 {
		return fmt.Errorf("island binding is zero or process-root authority")
	}
	_, domainIndex, err := runtimeabi.UnpackMemoryDomainHandleV2(binding.DomainHandle)
	if err != nil {
		return fmt.Errorf("domain handle: %w", err)
	}
	_, authorityIndex, err := runtimeabi.UnpackMemoryDomainHandleV2(
		binding.AllocatorAuthority,
	)
	if err != nil {
		return fmt.Errorf("allocator authority: %w", err)
	}
	if domainIndex <= 1 || domainIndex != authorityIndex {
		return fmt.Errorf("domain and allocator authority are not one non-root pair")
	}
	return nil
}

func islandBackingExtentsV2(capacity, header uint64) (uint64, uint64, bool) {
	backing, ok := checkedAddV2(capacity, header)
	if !ok || backing == 0 {
		return 0, 0, false
	}
	mapped, ok := checkedAlignUpV2(backing, islandBackingPageBytesV2)
	return backing, mapped, ok && mapped != 0
}

func checkedAddV2(left, right uint64) (uint64, bool) {
	if right > math.MaxUint64-left {
		return 0, false
	}
	return left + right, true
}

func checkedAlignUpV2(value, alignment uint64) (uint64, bool) {
	if alignment == 0 || alignment&(alignment-1) != 0 {
		return 0, false
	}
	mask := alignment - 1
	if value > math.MaxUint64-mask {
		return 0, false
	}
	return (value + mask) &^ mask, true
}

func gateStatusToMemoryStatusV2(
	status islandGateStatusV2,
) runtimeabi.MemoryRuntimeV2StatusCode {
	switch status {
	case islandGateBusyV2:
		return runtimeabi.MemoryRuntimeV2StatusBusy
	case islandGateResourceExhaustedV2:
		return runtimeabi.MemoryRuntimeV2StatusResourceExhausted
	default:
		return runtimeabi.MemoryRuntimeV2StatusInvalidArgument
	}
}
