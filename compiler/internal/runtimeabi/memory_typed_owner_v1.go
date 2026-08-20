package runtimeabi

import (
	"encoding/binary"
	"fmt"
	"math"
	"sync"
	"sync/atomic"
)

const (
	MemoryTypedOwnerDirectoryABIVersionV2 = 2

	MemoryTypedOwnerDirectoryBytesV2       = 704
	MemoryTypedOwnerDirectoryEntryBytesV2  = 96
	MemoryTypedOwnerDirectoryEntryCountV2  = 6
	MemoryTypedOwnerDirectoryRootOffsetV2  = 12_288
	MemoryTypedOwnerDirectoryHeaderBytesV2 = 128

	MemoryTypedOwnerRequestMappingBytesV2 = 4_198_400
	MemoryTypedOwnerIslandMappingBytesV2  = 8_392_704
	MemoryTypedOwnerRuntimeMappingBytesV2 = 4_096
)

const (
	memoryTypedOwnerDirectoryStateMaskV2      uint64 = 0x0000_0000_0000_0003
	memoryTypedOwnerDirectoryOperationMaskV2  uint64 = 0x0000_0000_0000_03fc
	memoryTypedOwnerDirectoryReservedMaskV2   uint64 = 0x0000_0000_ffff_fc00
	memoryTypedOwnerDirectoryGenerationMaskV2 uint64 = 0xffff_ffff_0000_0000

	memoryTypedOwnerDirectoryOperationShiftV2  = 2
	memoryTypedOwnerDirectoryGenerationShiftV2 = 32

	memoryTypedOwnerDirectoryEntryStateMaskV2      uint64 = 0x0000_0000_0000_0007
	memoryTypedOwnerDirectoryEntryReservedMaskV2   uint64 = 0x0000_0000_ffff_fff8
	memoryTypedOwnerDirectoryEntryGenerationMaskV2 uint64 = 0xffff_ffff_0000_0000
)

type MemoryTypedOwnerDirectoryStateV2 uint8

const (
	MemoryTypedOwnerDirectoryInitializingV2 MemoryTypedOwnerDirectoryStateV2 = iota
	MemoryTypedOwnerDirectoryActiveV2
	MemoryTypedOwnerDirectoryQuiescingV2
)

type MemoryTypedOwnerDirectoryEntryStateV2 uint8

const (
	MemoryTypedOwnerDirectoryEntryEmptyV2 MemoryTypedOwnerDirectoryEntryStateV2 = iota
	MemoryTypedOwnerDirectoryEntryBindingV2
	MemoryTypedOwnerDirectoryEntryActiveV2
	MemoryTypedOwnerDirectoryEntryRetiredV2
)

type MemoryTypedOwnerBindDescriptorV2 struct {
	ABIVersion       uint32
	DescriptorBytes  uint32
	ResolverClass    MemoryTypedOwnerResolverClassV2
	OwnerKindMask    uint32
	ArenaBase        uint64
	ArenaGeneration  uint64
	ArenaBytes       uint32
	RowBytes         uint32
	RowCount         uint32
	StateOffset      uint32
	GenerationOffset uint32
	DomainOffset     uint32
	AuthorityOffset  uint32
	ResolverProfile  uint32
	LayoutDigest     [32]byte
}

type MemoryTypedOwnerDirectoryEntrySnapshotV2 struct {
	State      MemoryTypedOwnerDirectoryEntryStateV2
	Generation uint32
	Descriptor MemoryTypedOwnerBindDescriptorV2
}

type memoryTypedOwnerDirectoryEntryV2 struct {
	control atomic.Uint64

	mu         sync.RWMutex
	descriptor MemoryTypedOwnerBindDescriptorV2
}

type MemoryTypedOwnerDirectoryV2 struct {
	control   atomic.Uint64
	boundMask atomic.Uint64
	entries   [MemoryTypedOwnerDirectoryEntryCountV2]memoryTypedOwnerDirectoryEntryV2
}

type MemoryTypedOwnerDirectoryOperationV2 struct {
	directory *MemoryTypedOwnerDirectoryV2
	released  atomic.Bool
}

func EncodeMemoryTypedOwnerDirectoryControlV2(
	state MemoryTypedOwnerDirectoryStateV2,
	operationCount uint32,
	generation uint32,
) (uint64, bool) {
	if state > MemoryTypedOwnerDirectoryQuiescingV2 || operationCount > 255 ||
		generation == 0 {
		return 0, false
	}
	return uint64(state) |
		uint64(operationCount)<<memoryTypedOwnerDirectoryOperationShiftV2 |
		uint64(generation)<<memoryTypedOwnerDirectoryGenerationShiftV2, true
}

func DecodeMemoryTypedOwnerDirectoryControlV2(
	word uint64,
) (MemoryTypedOwnerDirectoryStateV2, uint32, uint32, bool) {
	if word&memoryTypedOwnerDirectoryReservedMaskV2 != 0 {
		return 0, 0, 0, false
	}
	state := MemoryTypedOwnerDirectoryStateV2(word & memoryTypedOwnerDirectoryStateMaskV2)
	operations := uint32(
		(word & memoryTypedOwnerDirectoryOperationMaskV2) >>
			memoryTypedOwnerDirectoryOperationShiftV2,
	)
	generation := uint32(
		(word & memoryTypedOwnerDirectoryGenerationMaskV2) >>
			memoryTypedOwnerDirectoryGenerationShiftV2,
	)
	if state > MemoryTypedOwnerDirectoryQuiescingV2 || generation == 0 {
		return 0, 0, 0, false
	}
	return state, operations, generation, true
}

func encodeMemoryTypedOwnerDirectoryEntryControlV2(
	state MemoryTypedOwnerDirectoryEntryStateV2,
	generation uint32,
) (uint64, bool) {
	if state > MemoryTypedOwnerDirectoryEntryRetiredV2 || generation == 0 {
		return 0, false
	}
	return uint64(state) | uint64(generation)<<32, true
}

func decodeMemoryTypedOwnerDirectoryEntryControlV2(
	word uint64,
) (MemoryTypedOwnerDirectoryEntryStateV2, uint32, bool) {
	if word&memoryTypedOwnerDirectoryEntryReservedMaskV2 != 0 {
		return 0, 0, false
	}
	state := MemoryTypedOwnerDirectoryEntryStateV2(
		word & memoryTypedOwnerDirectoryEntryStateMaskV2,
	)
	generation := uint32(
		(word & memoryTypedOwnerDirectoryEntryGenerationMaskV2) >> 32,
	)
	if state > MemoryTypedOwnerDirectoryEntryRetiredV2 || generation == 0 {
		return 0, 0, false
	}
	return state, generation, true
}

func NewMemoryTypedOwnerDirectoryV2(
	generation uint32,
) (*MemoryTypedOwnerDirectoryV2, error) {
	control, ok := EncodeMemoryTypedOwnerDirectoryControlV2(
		MemoryTypedOwnerDirectoryActiveV2,
		0,
		generation,
	)
	if !ok {
		return nil, fmt.Errorf("memory typed-owner directory generation is invalid")
	}
	empty, _ := encodeMemoryTypedOwnerDirectoryEntryControlV2(
		MemoryTypedOwnerDirectoryEntryEmptyV2,
		1,
	)
	directory := &MemoryTypedOwnerDirectoryV2{}
	for index := range directory.entries {
		directory.entries[index].control.Store(empty)
	}
	directory.control.Store(control)
	return directory, nil
}

func NewMemoryTypedOwnerBindDescriptorV2(
	class MemoryTypedOwnerResolverClassV2,
	arenaBase uint64,
	arenaGeneration uint64,
) (MemoryTypedOwnerBindDescriptorV2, error) {
	shape, ok := memoryTypedOwnerDescriptorV2(class, arenaGeneration)
	if !ok {
		return MemoryTypedOwnerBindDescriptorV2{}, fmt.Errorf(
			"memory typed-owner resolver class %d is invalid",
			class,
		)
	}
	descriptor := MemoryTypedOwnerBindDescriptorV2{
		ABIVersion:       MemoryTypedOwnerDirectoryABIVersionV2,
		DescriptorBytes:  MemoryTypedOwnerDirectoryEntryBytesV2,
		ResolverClass:    shape.ResolverClass,
		OwnerKindMask:    shape.OwnerKindMask,
		ArenaBase:        arenaBase,
		ArenaGeneration:  shape.ArenaGeneration,
		ArenaBytes:       shape.ArenaBytes,
		RowBytes:         shape.RowBytes,
		RowCount:         shape.RowCount,
		StateOffset:      shape.StateOffset,
		GenerationOffset: shape.GenerationOffset,
		DomainOffset:     shape.DomainOffset,
		AuthorityOffset:  shape.AuthorityOffset,
		ResolverProfile:  shape.ResolverProfile,
		LayoutDigest:     shape.LayoutDigest,
	}
	if err := validateMemoryTypedOwnerBindDescriptorV2(descriptor); err != nil {
		return MemoryTypedOwnerBindDescriptorV2{}, err
	}
	return descriptor, nil
}

func validateMemoryTypedOwnerBindDescriptorV2(
	descriptor MemoryTypedOwnerBindDescriptorV2,
) error {
	if descriptor.ABIVersion != MemoryTypedOwnerDirectoryABIVersionV2 ||
		descriptor.DescriptorBytes != MemoryTypedOwnerDirectoryEntryBytesV2 {
		return fmt.Errorf("memory typed-owner bind descriptor ABI is invalid")
	}
	if descriptor.ArenaBase == 0 || descriptor.ArenaBase%64 != 0 ||
		descriptor.ArenaGeneration == 0 {
		return fmt.Errorf("memory typed-owner bind descriptor arena identity is invalid")
	}
	want, ok := memoryTypedOwnerDescriptorV2(
		descriptor.ResolverClass,
		descriptor.ArenaGeneration,
	)
	if !ok || descriptor.OwnerKindMask != want.OwnerKindMask ||
		descriptor.ArenaBytes != want.ArenaBytes || descriptor.RowBytes != want.RowBytes ||
		descriptor.RowCount != want.RowCount || descriptor.StateOffset != want.StateOffset ||
		descriptor.GenerationOffset != want.GenerationOffset ||
		descriptor.DomainOffset != want.DomainOffset ||
		descriptor.AuthorityOffset != want.AuthorityOffset ||
		descriptor.ResolverProfile != want.ResolverProfile ||
		descriptor.LayoutDigest != want.LayoutDigest {
		return fmt.Errorf("memory typed-owner bind descriptor shape is not canonical")
	}
	extent := uint64(descriptor.RowBytes) * uint64(descriptor.RowCount)
	if extent > math.MaxUint32 || uint32(extent) != descriptor.ArenaBytes ||
		descriptor.LayoutDigest == ([32]byte{}) {
		return fmt.Errorf("memory typed-owner bind descriptor extent is invalid")
	}
	return nil
}

func (directory *MemoryTypedOwnerDirectoryV2) AcquireOperationV2() (
	*MemoryTypedOwnerDirectoryOperationV2,
	MemoryRuntimeV2StatusCode,
) {
	if directory == nil {
		return nil, MemoryRuntimeV2StatusInvalidArgument
	}
	for {
		before := directory.control.Load()
		state, operations, generation, ok := DecodeMemoryTypedOwnerDirectoryControlV2(before)
		if !ok {
			return nil, MemoryRuntimeV2StatusInvalidArgument
		}
		if state != MemoryTypedOwnerDirectoryActiveV2 {
			return nil, MemoryRuntimeV2StatusShutDown
		}
		if operations == 255 {
			return nil, MemoryRuntimeV2StatusBusy
		}
		after, _ := EncodeMemoryTypedOwnerDirectoryControlV2(
			state,
			operations+1,
			generation,
		)
		if directory.control.CompareAndSwap(before, after) {
			return &MemoryTypedOwnerDirectoryOperationV2{directory: directory},
				MemoryRuntimeV2StatusOK
		}
	}
}

func (operation *MemoryTypedOwnerDirectoryOperationV2) ReleaseV2() MemoryRuntimeV2StatusCode {
	if operation == nil || operation.directory == nil {
		return MemoryRuntimeV2StatusInvalidArgument
	}
	if !operation.released.CompareAndSwap(false, true) {
		return MemoryRuntimeV2StatusStaleHandle
	}
	for {
		before := operation.directory.control.Load()
		state, operations, generation, ok := DecodeMemoryTypedOwnerDirectoryControlV2(before)
		if !ok || state != MemoryTypedOwnerDirectoryActiveV2 || operations == 0 {
			return MemoryRuntimeV2StatusInvalidArgument
		}
		after, _ := EncodeMemoryTypedOwnerDirectoryControlV2(
			state,
			operations-1,
			generation,
		)
		if operation.directory.control.CompareAndSwap(before, after) {
			return MemoryRuntimeV2StatusOK
		}
	}
}

func (directory *MemoryTypedOwnerDirectoryV2) QuiesceV2() MemoryRuntimeV2StatusCode {
	if directory == nil {
		return MemoryRuntimeV2StatusInvalidArgument
	}
	for {
		before := directory.control.Load()
		state, operations, generation, ok := DecodeMemoryTypedOwnerDirectoryControlV2(before)
		if !ok {
			return MemoryRuntimeV2StatusInvalidArgument
		}
		if state != MemoryTypedOwnerDirectoryActiveV2 {
			return MemoryRuntimeV2StatusShutDown
		}
		if operations != 0 {
			return MemoryRuntimeV2StatusBusy
		}
		after, _ := EncodeMemoryTypedOwnerDirectoryControlV2(
			MemoryTypedOwnerDirectoryQuiescingV2,
			0,
			generation,
		)
		if directory.control.CompareAndSwap(before, after) {
			return MemoryRuntimeV2StatusOK
		}
	}
}

func (directory *MemoryTypedOwnerDirectoryV2) BindV2(
	descriptor MemoryTypedOwnerBindDescriptorV2,
	entryGeneration uint32,
) MemoryRuntimeV2StatusCode {
	if directory == nil || entryGeneration != 1 {
		return MemoryRuntimeV2StatusInvalidArgument
	}
	if err := validateMemoryTypedOwnerBindDescriptorV2(descriptor); err != nil {
		return MemoryRuntimeV2StatusInvalidArgument
	}
	operation, status := directory.AcquireOperationV2()
	if status != MemoryRuntimeV2StatusOK {
		return status
	}
	defer operation.ReleaseV2()
	_, _, directoryGeneration, controlOK := DecodeMemoryTypedOwnerDirectoryControlV2(
		directory.control.Load(),
	)
	if !controlOK || descriptor.ArenaGeneration != uint64(directoryGeneration) {
		return MemoryRuntimeV2StatusInvalidArgument
	}

	ordinal, ok := memoryTypedOwnerDirectoryOrdinalV2(descriptor.ResolverClass)
	if !ok {
		return MemoryRuntimeV2StatusInvalidArgument
	}
	entry := &directory.entries[ordinal]
	before := entry.control.Load()
	state, generation, valid := decodeMemoryTypedOwnerDirectoryEntryControlV2(before)
	if !valid || generation != entryGeneration {
		return MemoryRuntimeV2StatusInvalidArgument
	}
	if state == MemoryTypedOwnerDirectoryEntryBindingV2 {
		return MemoryRuntimeV2StatusBusy
	}
	if state != MemoryTypedOwnerDirectoryEntryEmptyV2 {
		return MemoryRuntimeV2StatusStaleHandle
	}
	binding, _ := encodeMemoryTypedOwnerDirectoryEntryControlV2(
		MemoryTypedOwnerDirectoryEntryBindingV2,
		generation,
	)
	if !entry.control.CompareAndSwap(before, binding) {
		return MemoryRuntimeV2StatusBusy
	}
	entry.mu.Lock()
	entry.descriptor = descriptor
	entry.mu.Unlock()
	active, _ := encodeMemoryTypedOwnerDirectoryEntryControlV2(
		MemoryTypedOwnerDirectoryEntryActiveV2,
		generation,
	)
	entry.control.Store(active)
	directory.setBoundBitV2(uint64(1) << ordinal)
	return MemoryRuntimeV2StatusOK
}

func (directory *MemoryTypedOwnerDirectoryV2) setBoundBitV2(bit uint64) {
	for {
		before := directory.boundMask.Load()
		if directory.boundMask.CompareAndSwap(before, before|bit) {
			return
		}
	}
}

func (directory *MemoryTypedOwnerDirectoryV2) EntrySnapshotV2(
	class MemoryTypedOwnerResolverClassV2,
) (MemoryTypedOwnerDirectoryEntrySnapshotV2, bool) {
	if directory == nil {
		return MemoryTypedOwnerDirectoryEntrySnapshotV2{}, false
	}
	ordinal, ok := memoryTypedOwnerDirectoryOrdinalV2(class)
	if !ok {
		return MemoryTypedOwnerDirectoryEntrySnapshotV2{}, false
	}
	entry := &directory.entries[ordinal]
	for {
		control := entry.control.Load()
		state, generation, valid := decodeMemoryTypedOwnerDirectoryEntryControlV2(control)
		if !valid {
			return MemoryTypedOwnerDirectoryEntrySnapshotV2{}, false
		}
		entry.mu.RLock()
		descriptor := entry.descriptor
		entry.mu.RUnlock()
		if entry.control.Load() == control {
			return MemoryTypedOwnerDirectoryEntrySnapshotV2{
				State: state, Generation: generation, Descriptor: descriptor,
			}, true
		}
	}
}

func (directory *MemoryTypedOwnerDirectoryV2) SnapshotV2() MemoryTypedOwnerDirectorySnapshotV2 {
	if directory == nil {
		return MemoryTypedOwnerDirectorySnapshotV2{}
	}
	state, operations, generation, ok := DecodeMemoryTypedOwnerDirectoryControlV2(
		directory.control.Load(),
	)
	if !ok {
		return MemoryTypedOwnerDirectorySnapshotV2{}
	}
	return MemoryTypedOwnerDirectorySnapshotV2{
		Active:         state == MemoryTypedOwnerDirectoryActiveV2,
		Quiescing:      state == MemoryTypedOwnerDirectoryQuiescingV2,
		Generation:     generation,
		OperationCount: operations,
		EntryCount:     MemoryTypedOwnerDirectoryEntryCountV2,
		BoundMask:      directory.boundMask.Load(),
	}
}

func (directory *MemoryTypedOwnerDirectoryV2) MarshalBinary() ([]byte, error) {
	if directory == nil {
		return nil, fmt.Errorf("memory typed-owner directory is nil")
	}
	for attempt := 0; attempt < 16; attempt++ {
		control := directory.control.Load()
		if _, _, _, ok := DecodeMemoryTypedOwnerDirectoryControlV2(control); !ok {
			return nil, fmt.Errorf("memory typed-owner directory control is invalid")
		}
		boundMask := directory.boundMask.Load()
		if boundMask>>MemoryTypedOwnerDirectoryEntryCountV2 != 0 {
			return nil, fmt.Errorf("memory typed-owner directory bound mask is invalid")
		}
		wire := make([]byte, MemoryTypedOwnerDirectoryBytesV2)
		binary.LittleEndian.PutUint32(wire[0:4], MemoryTypedOwnerDirectoryABIVersionV2)
		binary.LittleEndian.PutUint32(wire[4:8], MemoryTypedOwnerDirectoryBytesV2)
		binary.LittleEndian.PutUint64(wire[8:16], control)
		binary.LittleEndian.PutUint32(wire[16:20], MemoryTypedOwnerDirectoryEntryCountV2)
		binary.LittleEndian.PutUint32(wire[20:24], MemoryTypedOwnerDirectoryEntryBytesV2)
		binary.LittleEndian.PutUint64(wire[24:32], boundMask)
		stable := true
		for index := range directory.entries {
			entry := &directory.entries[index]
			entryControl := entry.control.Load()
			state, _, ok := decodeMemoryTypedOwnerDirectoryEntryControlV2(entryControl)
			if !ok || state == MemoryTypedOwnerDirectoryEntryBindingV2 {
				stable = false
				break
			}
			entry.mu.RLock()
			descriptor := entry.descriptor
			entry.mu.RUnlock()
			if entry.control.Load() != entryControl {
				stable = false
				break
			}
			offset := MemoryTypedOwnerDirectoryHeaderBytesV2 +
				index*MemoryTypedOwnerDirectoryEntryBytesV2
			binary.LittleEndian.PutUint64(wire[offset:offset+8], entryControl)
			if state == MemoryTypedOwnerDirectoryEntryActiveV2 {
				marshalMemoryTypedOwnerDescriptorPayloadV2(
					wire[offset+8:offset+MemoryTypedOwnerDirectoryEntryBytesV2],
					descriptor,
				)
			}
		}
		if stable && directory.control.Load() == control &&
			directory.boundMask.Load() == boundMask {
			return wire, nil
		}
	}
	return nil, fmt.Errorf("memory typed-owner directory changed during serialization")
}

func ValidateMemoryTypedOwnerDirectoryV2(wire []byte) error {
	if len(wire) != MemoryTypedOwnerDirectoryBytesV2 ||
		binary.LittleEndian.Uint32(wire[0:4]) != MemoryTypedOwnerDirectoryABIVersionV2 ||
		binary.LittleEndian.Uint32(wire[4:8]) != MemoryTypedOwnerDirectoryBytesV2 ||
		binary.LittleEndian.Uint32(wire[16:20]) != MemoryTypedOwnerDirectoryEntryCountV2 ||
		binary.LittleEndian.Uint32(wire[20:24]) != MemoryTypedOwnerDirectoryEntryBytesV2 {
		return fmt.Errorf("memory typed-owner directory header is invalid")
	}
	if !allZeroV3(wire[32:MemoryTypedOwnerDirectoryHeaderBytesV2]) {
		return fmt.Errorf("memory typed-owner directory header reserved bytes are nonzero")
	}
	if _, _, _, ok := DecodeMemoryTypedOwnerDirectoryControlV2(
		binary.LittleEndian.Uint64(wire[8:16]),
	); !ok {
		return fmt.Errorf("memory typed-owner directory control is invalid")
	}
	boundMask := binary.LittleEndian.Uint64(wire[24:32])
	if boundMask>>MemoryTypedOwnerDirectoryEntryCountV2 != 0 {
		return fmt.Errorf("memory typed-owner directory bound mask is invalid")
	}
	var activeMask uint64
	for index := 0; index < MemoryTypedOwnerDirectoryEntryCountV2; index++ {
		offset := MemoryTypedOwnerDirectoryHeaderBytesV2 +
			index*MemoryTypedOwnerDirectoryEntryBytesV2
		entryWire := wire[offset : offset+MemoryTypedOwnerDirectoryEntryBytesV2]
		state, generation, ok := decodeMemoryTypedOwnerDirectoryEntryControlV2(
			binary.LittleEndian.Uint64(entryWire[0:8]),
		)
		if !ok || generation != 1 {
			return fmt.Errorf("memory typed-owner directory entry %d control is invalid", index)
		}
		switch state {
		case MemoryTypedOwnerDirectoryEntryEmptyV2:
			if !allZeroV3(entryWire[8:]) || boundMask&(uint64(1)<<index) != 0 {
				return fmt.Errorf(
					"memory typed-owner directory entry %d empty state is invalid",
					index,
				)
			}
		case MemoryTypedOwnerDirectoryEntryActiveV2:
			descriptor := unmarshalMemoryTypedOwnerDescriptorPayloadV2(entryWire[8:])
			wantClass := MemoryTypedOwnerResolverClassV2(index + 1)
			if descriptor.ResolverClass != wantClass {
				return fmt.Errorf("memory typed-owner directory entry %d class is invalid", index)
			}
			if err := validateMemoryTypedOwnerBindDescriptorV2(descriptor); err != nil {
				return fmt.Errorf("memory typed-owner directory entry %d: %w", index, err)
			}
			activeMask |= uint64(1) << index
		default:
			return fmt.Errorf("memory typed-owner directory entry %d is not stable", index)
		}
	}
	if activeMask != boundMask {
		return fmt.Errorf("memory typed-owner directory bound mask disagrees with entries")
	}
	return nil
}

func marshalMemoryTypedOwnerDescriptorPayloadV2(
	wire []byte,
	descriptor MemoryTypedOwnerBindDescriptorV2,
) {
	binary.LittleEndian.PutUint32(wire[0:4], uint32(descriptor.ResolverClass))
	binary.LittleEndian.PutUint32(wire[4:8], descriptor.OwnerKindMask)
	binary.LittleEndian.PutUint64(wire[8:16], descriptor.ArenaBase)
	binary.LittleEndian.PutUint64(wire[16:24], descriptor.ArenaGeneration)
	binary.LittleEndian.PutUint32(wire[24:28], descriptor.ArenaBytes)
	binary.LittleEndian.PutUint32(wire[28:32], descriptor.RowBytes)
	binary.LittleEndian.PutUint32(wire[32:36], descriptor.RowCount)
	binary.LittleEndian.PutUint32(wire[36:40], descriptor.StateOffset)
	binary.LittleEndian.PutUint32(wire[40:44], descriptor.GenerationOffset)
	binary.LittleEndian.PutUint32(wire[44:48], descriptor.DomainOffset)
	binary.LittleEndian.PutUint32(wire[48:52], descriptor.AuthorityOffset)
	binary.LittleEndian.PutUint32(wire[52:56], descriptor.ResolverProfile)
	copy(wire[56:88], descriptor.LayoutDigest[:])
}

func unmarshalMemoryTypedOwnerDescriptorPayloadV2(
	wire []byte,
) MemoryTypedOwnerBindDescriptorV2 {
	descriptor := MemoryTypedOwnerBindDescriptorV2{
		ABIVersion:       MemoryTypedOwnerDirectoryABIVersionV2,
		DescriptorBytes:  MemoryTypedOwnerDirectoryEntryBytesV2,
		ResolverClass:    MemoryTypedOwnerResolverClassV2(binary.LittleEndian.Uint32(wire[0:4])),
		OwnerKindMask:    binary.LittleEndian.Uint32(wire[4:8]),
		ArenaBase:        binary.LittleEndian.Uint64(wire[8:16]),
		ArenaGeneration:  binary.LittleEndian.Uint64(wire[16:24]),
		ArenaBytes:       binary.LittleEndian.Uint32(wire[24:28]),
		RowBytes:         binary.LittleEndian.Uint32(wire[28:32]),
		RowCount:         binary.LittleEndian.Uint32(wire[32:36]),
		StateOffset:      binary.LittleEndian.Uint32(wire[36:40]),
		GenerationOffset: binary.LittleEndian.Uint32(wire[40:44]),
		DomainOffset:     binary.LittleEndian.Uint32(wire[44:48]),
		AuthorityOffset:  binary.LittleEndian.Uint32(wire[48:52]),
		ResolverProfile:  binary.LittleEndian.Uint32(wire[52:56]),
	}
	copy(descriptor.LayoutDigest[:], wire[56:88])
	return descriptor
}

func memoryTypedOwnerDirectoryOrdinalV2(
	class MemoryTypedOwnerResolverClassV2,
) (int, bool) {
	if class < MemoryTypedOwnerResolverActorTaskV2 ||
		class > MemoryTypedOwnerResolverSurfaceTextV2 {
		return 0, false
	}
	return int(class - 1), true
}

func memoryTypedOwnerArenaBaseV2(class MemoryTypedOwnerResolverClassV2) uint64 {
	return 0x0000_1000_0000_0000 + uint64(class)*0x0000_0010_0000_0000
}
