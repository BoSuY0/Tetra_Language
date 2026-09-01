package runtimeabi

import (
	"fmt"
	"math"
	"sort"
	"sync"
	"unsafe"
)

const (
	MemoryProcessLiveCapBytesV2      uint64 = 4 * 1024 * 1024 * 1024
	MemoryTaskBudgetBytesV2          uint64 = 16 * 1024 * 1024
	MemoryActorBudgetBytesV2         uint64 = 8_650_752
	MemoryRequestBudgetBytesV2       uint64 = 1024 * 1024
	MemoryIslandCapacityMaxBytesV2   uint64 = 2_147_483_631
	MemorySurfaceRenderBudgetBytesV2 uint64 = 176_160_768
	MemorySurfaceTextBudgetBytesV2   uint64 = 100_663_296

	MemoryRuntimeKernelBudgetBytesV2            uint64 = 64 * 1024 * 1024
	MemoryRuntimeSurfaceBudgetBytesV2           uint64 = 256 * 1024 * 1024
	MemoryRuntimeActorBudgetBytesV2             uint64 = 512 * 1024 * 1024
	MemoryRuntimeActorNetworkBudgetBytesV2      uint64 = 256 * 1024 * 1024
	MemoryRuntimeSupervisorFactoryBudgetBytesV2 uint64 = 512 * 1024 * 1024

	MemoryActorTaskCompositeLayoutDigestV1Hex = "ff1955e100fcdfecafe53c6154d6aa0c" +
		"ddadf400c2cc32ab6056c5d2beea4927"
	MemoryTypedOwnerExternalLayoutDigestV1Hex = "2dc4ba34e8a91e8ee9bd3776a72e085" +
		"77696ee5cee88ed25447a65a57ec044d8"
	MemoryRuntimeKernelOwnerContractDigestV1Hex = "605110d7ae26d41787b439bdd8df62e4" +
		"1d66cc9df482970a61139d20758fecfa"
	MemoryRuntimeSurfaceOwnerContractDigestV1Hex = "5fc432fe6125a0068cf51f89c11c95f1" +
		"8f6c4dbf462e963bc37eb6b0db6ad1ad"
	MemoryRuntimeActorOwnerContractDigestV1Hex = "38ea284a797e1d724fdf0979aeef7248" +
		"d69eee5df0d8c2b1a7c5de5a88b93510"
	MemoryRuntimeActorNetworkOwnerContractDigestV1Hex = "3a7ea397d275e438246d26bcae7a5708" +
		"971213bf97334b80c478ccc8a53b921b"
	MemoryRuntimeSupervisorOwnerContractDigestV1Hex = "9dccbce10806628db20111380ab7e425e" +
		"67cdfa80c9df67c9b357195cbafbe06"
)

const memoryAllocatorV2DomainSlotCount uint32 = 65_536

func MemoryRuntimeOwnerContractDigestV2(handle uint64) ([32]byte, bool) {
	var digestHex string
	switch handle {
	case 1:
		digestHex = MemoryRuntimeKernelOwnerContractDigestV1Hex
	case 2:
		digestHex = MemoryRuntimeSurfaceOwnerContractDigestV1Hex
	case 3:
		digestHex = MemoryRuntimeActorOwnerContractDigestV1Hex
	case 4:
		digestHex = MemoryRuntimeActorNetworkOwnerContractDigestV1Hex
	case 5:
		digestHex = MemoryRuntimeSupervisorOwnerContractDigestV1Hex
	default:
		return [32]byte{}, false
	}
	return mustMemoryRuntimeV2DigestHex(digestHex), true
}

type MemoryAllocatorAuthorityStateV1 uint32

const (
	MemoryAllocatorAuthorityEmptyV1 MemoryAllocatorAuthorityStateV1 = iota
	MemoryAllocatorAuthorityIssuingV1
	MemoryAllocatorAuthorityActiveV1
	MemoryAllocatorAuthorityRevokingV1
	MemoryAllocatorAuthorityRevokedV1
	MemoryAllocatorAuthorityRetiredV1
)

type MemoryDomainStateV2 uint32

const (
	MemoryDomainUnusedStateV2 MemoryDomainStateV2 = iota
	MemoryDomainOpeningStateV2
	MemoryDomainOpenStateV2
	MemoryDomainClosingStateV2
	MemoryDomainClosedStateV2
	MemoryDomainRetiredStateV2
)

type MemoryTypedOwnerResolverClassV2 uint32

const (
	MemoryTypedOwnerResolverInvalidV2 MemoryTypedOwnerResolverClassV2 = iota
	MemoryTypedOwnerResolverActorTaskV2
	MemoryTypedOwnerResolverRequestV2
	MemoryTypedOwnerResolverIslandV2
	MemoryTypedOwnerResolverRuntimeV2
	MemoryTypedOwnerResolverSurfaceRenderV2
	MemoryTypedOwnerResolverSurfaceTextV2
)

type MemoryTypedOwnerStateV2 uint32

const (
	MemoryTypedOwnerFreeV2 MemoryTypedOwnerStateV2 = iota
	MemoryTypedOwnerOpeningV2
	MemoryTypedOwnerActiveV2
	MemoryTypedOwnerClosingV2
	MemoryTypedOwnerRetiredV2
)

type MemoryDomainOwnerIdentityV1 struct {
	Kind       MemoryDomainOwnerKindV2
	Handle     uint64
	Generation uint64
}

type MemoryTypedOwnerBeginV2 struct {
	Owner           MemoryDomainOwnerIdentityV1
	Parent          MemoryDomainOwnerIdentityV1
	RequestSequence uint64
	IslandCapacity  uint64
	ContractDigest  [32]byte
}

type MemoryTypedOwnerSnapshotV2 struct {
	State           MemoryTypedOwnerStateV2
	Owner           MemoryDomainOwnerIdentityV1
	Parent          MemoryDomainOwnerIdentityV1
	RequestSequence uint64
	IslandCapacity  uint64
	ContractDigest  [32]byte
	Binding         MemoryDomainBindingV1
}

type MemoryTypedOwnerArenaDescriptorV2 struct {
	ResolverClass    MemoryTypedOwnerResolverClassV2
	OwnerKindMask    uint32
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

type memoryTypedOwnerKeyV2 struct {
	kind   MemoryDomainOwnerKindV2
	handle uint64
}

type MemoryTypedOwnerArenaV2 struct {
	descriptor MemoryTypedOwnerArenaDescriptorV2
	arenaBase  uint64
	backing    *memoryTypedOwnerArenaBackingV2
}

type memoryTypedOwnerArenaBackingV2 struct {
	mu   sync.RWMutex
	rows map[memoryTypedOwnerKeyV2]MemoryTypedOwnerSnapshotV2
}

func NewMemoryTypedOwnerArenaV2(
	class MemoryTypedOwnerResolverClassV2,
	arenaGeneration uint64,
) (*MemoryTypedOwnerArenaV2, error) {
	if arenaGeneration == 0 {
		return nil, fmt.Errorf("memory typed-owner arena generation is zero")
	}
	if class == MemoryTypedOwnerResolverSurfaceRenderV2 ||
		class == MemoryTypedOwnerResolverSurfaceTextV2 {
		return nil, fmt.Errorf("surface owner classes require one shared arena")
	}
	descriptor, ok := memoryTypedOwnerDescriptorV2(class, arenaGeneration)
	if !ok {
		return nil, fmt.Errorf("memory typed-owner resolver class %d is invalid", class)
	}
	return &MemoryTypedOwnerArenaV2{
		descriptor: descriptor,
		arenaBase:  memoryTypedOwnerArenaBaseV2(class),
		backing: &memoryTypedOwnerArenaBackingV2{
			rows: make(map[memoryTypedOwnerKeyV2]MemoryTypedOwnerSnapshotV2),
		},
	}, nil
}

func NewMemorySurfaceTypedOwnerArenasV2(
	arenaGeneration uint64,
) (*MemoryTypedOwnerArenaV2, *MemoryTypedOwnerArenaV2, error) {
	if arenaGeneration == 0 {
		return nil, nil, fmt.Errorf("memory typed-owner arena generation is zero")
	}
	renderDescriptor, renderOK := memoryTypedOwnerDescriptorV2(
		MemoryTypedOwnerResolverSurfaceRenderV2, arenaGeneration,
	)
	textDescriptor, textOK := memoryTypedOwnerDescriptorV2(
		MemoryTypedOwnerResolverSurfaceTextV2, arenaGeneration,
	)
	if !renderOK || !textOK {
		return nil, nil, fmt.Errorf("surface owner descriptors are unavailable")
	}
	backing := &memoryTypedOwnerArenaBackingV2{
		rows: make(map[memoryTypedOwnerKeyV2]MemoryTypedOwnerSnapshotV2),
	}
	return &MemoryTypedOwnerArenaV2{
			descriptor: renderDescriptor,
			arenaBase:  memoryTypedOwnerArenaBaseV2(MemoryTypedOwnerResolverSurfaceRenderV2),
			backing:    backing,
		}, &MemoryTypedOwnerArenaV2{
			descriptor: textDescriptor,
			arenaBase:  memoryTypedOwnerArenaBaseV2(MemoryTypedOwnerResolverSurfaceRenderV2),
			backing:    backing,
		}, nil
}

func (arena *MemoryTypedOwnerArenaV2) DescriptorV2() MemoryTypedOwnerArenaDescriptorV2 {
	if arena == nil {
		return MemoryTypedOwnerArenaDescriptorV2{}
	}
	arena.backing.mu.RLock()
	defer arena.backing.mu.RUnlock()
	return arena.descriptor
}

func (arena *MemoryTypedOwnerArenaV2) BeginOwnerV2(
	begin MemoryTypedOwnerBeginV2,
) MemoryRuntimeV2StatusCode {
	if arena == nil {
		return MemoryRuntimeV2StatusInvalidArgument
	}
	arena.backing.mu.Lock()
	defer arena.backing.mu.Unlock()
	if !memoryTypedOwnerIdentityValidForDescriptor(begin.Owner, arena.descriptor) ||
		!memoryOwnerIdentityNonzero(begin.Parent) {
		return MemoryRuntimeV2StatusInvalidArgument
	}
	if begin.Owner.Kind == MemoryDomainOwnerRequestV2 {
		if begin.RequestSequence == 0 || begin.IslandCapacity != 0 ||
			begin.ContractDigest != ([32]byte{}) {
			return MemoryRuntimeV2StatusInvalidArgument
		}
	} else if begin.Owner.Kind == MemoryDomainOwnerIslandV2 {
		if begin.IslandCapacity > MemoryIslandCapacityMaxBytesV2 ||
			begin.RequestSequence != 0 || begin.ContractDigest != ([32]byte{}) {
			return MemoryRuntimeV2StatusInvalidArgument
		}
	} else if begin.Owner.Kind == MemoryDomainOwnerRuntimeV2 {
		expected, ok := MemoryRuntimeOwnerContractDigestV2(begin.Owner.Handle)
		if !ok || begin.RequestSequence != 0 || begin.IslandCapacity != 0 ||
			begin.ContractDigest != expected {
			return MemoryRuntimeV2StatusInvalidArgument
		}
	} else if begin.RequestSequence != 0 || begin.IslandCapacity != 0 ||
		begin.ContractDigest != ([32]byte{}) {
		return MemoryRuntimeV2StatusInvalidArgument
	}
	key := memoryTypedOwnerKeyV2{kind: begin.Owner.Kind, handle: begin.Owner.Handle}
	previous, exists := arena.backing.rows[key]
	if exists {
		if previous.State != MemoryTypedOwnerFreeV2 ||
			previous.Owner.Generation == math.MaxUint64 ||
			begin.Owner.Generation != previous.Owner.Generation+1 {
			return MemoryRuntimeV2StatusStaleHandle
		}
	} else if begin.Owner.Generation != 1 {
		return MemoryRuntimeV2StatusStaleHandle
	}
	if begin.Owner.Kind == MemoryDomainOwnerSurfaceTextV2 {
		render, ok := arena.backing.rows[memoryTypedOwnerKeyV2{
			kind: MemoryDomainOwnerSurfaceRenderV2, handle: begin.Owner.Handle,
		}]
		if !ok || render.State != MemoryTypedOwnerActiveV2 ||
			render.Owner.Generation != begin.Owner.Generation ||
			!memoryDomainBindingNonzero(render.Binding) {
			return MemoryRuntimeV2StatusStaleHandle
		}
	}
	arena.backing.rows[key] = MemoryTypedOwnerSnapshotV2{
		State:           MemoryTypedOwnerOpeningV2,
		Owner:           begin.Owner,
		Parent:          begin.Parent,
		RequestSequence: begin.RequestSequence,
		IslandCapacity:  begin.IslandCapacity,
		ContractDigest:  begin.ContractDigest,
	}
	return MemoryRuntimeV2StatusOK
}

func (arena *MemoryTypedOwnerArenaV2) ActivateOwnerV2(
	owner MemoryDomainOwnerIdentityV1,
	binding MemoryDomainBindingV1,
) MemoryRuntimeV2StatusCode {
	if arena == nil || !memoryDomainBindingNonzero(binding) {
		return MemoryRuntimeV2StatusInvalidArgument
	}
	arena.backing.mu.Lock()
	defer arena.backing.mu.Unlock()
	key := memoryTypedOwnerKeyV2{kind: owner.Kind, handle: owner.Handle}
	row, ok := arena.backing.rows[key]
	if !ok || row.Owner != owner || row.State != MemoryTypedOwnerOpeningV2 ||
		row.Binding != (MemoryDomainBindingV1{}) {
		return MemoryRuntimeV2StatusStaleHandle
	}
	row.Binding = binding
	row.State = MemoryTypedOwnerActiveV2
	arena.backing.rows[key] = row
	return MemoryRuntimeV2StatusOK
}

func (arena *MemoryTypedOwnerArenaV2) BeginOwnerCloseV2(
	owner MemoryDomainOwnerIdentityV1,
) MemoryRuntimeV2StatusCode {
	if arena == nil {
		return MemoryRuntimeV2StatusInvalidArgument
	}
	arena.backing.mu.Lock()
	defer arena.backing.mu.Unlock()
	key := memoryTypedOwnerKeyV2{kind: owner.Kind, handle: owner.Handle}
	row, ok := arena.backing.rows[key]
	if !ok || row.Owner != owner || row.State != MemoryTypedOwnerActiveV2 ||
		!memoryDomainBindingNonzero(row.Binding) {
		return MemoryRuntimeV2StatusStaleHandle
	}
	if owner.Kind == MemoryDomainOwnerSurfaceRenderV2 {
		text, exists := arena.backing.rows[memoryTypedOwnerKeyV2{
			kind: MemoryDomainOwnerSurfaceTextV2, handle: owner.Handle,
		}]
		if exists && text.State != MemoryTypedOwnerRetiredV2 {
			return MemoryRuntimeV2StatusBusy
		}
	}
	row.State = MemoryTypedOwnerClosingV2
	arena.backing.rows[key] = row
	return MemoryRuntimeV2StatusOK
}

func (arena *MemoryTypedOwnerArenaV2) FinishOwnerCloseV2(
	owner MemoryDomainOwnerIdentityV1,
) MemoryRuntimeV2StatusCode {
	if arena == nil {
		return MemoryRuntimeV2StatusInvalidArgument
	}
	arena.backing.mu.Lock()
	defer arena.backing.mu.Unlock()
	key := memoryTypedOwnerKeyV2{kind: owner.Kind, handle: owner.Handle}
	row, ok := arena.backing.rows[key]
	if !ok || row.Owner != owner || row.State != MemoryTypedOwnerClosingV2 ||
		!memoryDomainBindingNonzero(row.Binding) {
		return MemoryRuntimeV2StatusStaleHandle
	}
	row.State = MemoryTypedOwnerFreeV2
	if owner.Kind == MemoryDomainOwnerRuntimeV2 ||
		owner.Kind == MemoryDomainOwnerSurfaceRenderV2 ||
		owner.Kind == MemoryDomainOwnerSurfaceTextV2 {
		row.State = MemoryTypedOwnerRetiredV2
	}
	row.Binding = MemoryDomainBindingV1{}
	arena.backing.rows[key] = row
	return MemoryRuntimeV2StatusOK
}

func (arena *MemoryTypedOwnerArenaV2) OwnerSnapshotV2(
	owner MemoryDomainOwnerIdentityV1,
) (MemoryTypedOwnerSnapshotV2, bool) {
	if arena == nil {
		return MemoryTypedOwnerSnapshotV2{}, false
	}
	arena.backing.mu.RLock()
	defer arena.backing.mu.RUnlock()
	row, ok := arena.backing.rows[memoryTypedOwnerKeyV2{kind: owner.Kind, handle: owner.Handle}]
	if !ok || row.Owner != owner {
		return MemoryTypedOwnerSnapshotV2{}, false
	}
	return row, true
}

func (arena *MemoryTypedOwnerArenaV2) sharesBackingV2(
	other *MemoryTypedOwnerArenaV2,
) bool {
	return arena != nil && other != nil && arena.backing == other.backing
}

func memoryTypedOwnerDescriptorV2(
	class MemoryTypedOwnerResolverClassV2,
	generation uint64,
) (MemoryTypedOwnerArenaDescriptorV2, bool) {
	descriptor := MemoryTypedOwnerArenaDescriptorV2{
		ResolverClass:   class,
		ArenaGeneration: generation,
		ResolverProfile: uint32(class),
	}
	layoutDigestHex := MemoryTypedOwnerExternalLayoutDigestV1Hex
	switch class {
	case MemoryTypedOwnerResolverActorTaskV2:
		descriptor.OwnerKindMask = 0x00000006
		descriptor.ArenaBytes = 3_670_016
		descriptor.RowBytes = 896
		descriptor.RowCount = 4096
		descriptor.StateOffset = 8
		descriptor.GenerationOffset = 0
		descriptor.DomainOffset = 464
		descriptor.AuthorityOffset = 472
		layoutDigestHex = MemoryActorTaskCompositeLayoutDigestV1Hex
	case MemoryTypedOwnerResolverRequestV2:
		descriptor.OwnerKindMask = 0x00000008
		descriptor.ArenaBytes = 4_194_304
		descriptor.RowBytes = 64
		descriptor.RowCount = 65_536
		descriptor.StateOffset = 0
		descriptor.GenerationOffset = 8
		descriptor.DomainOffset = 48
		descriptor.AuthorityOffset = 56
	case MemoryTypedOwnerResolverIslandV2:
		descriptor.OwnerKindMask = 0x00000010
		descriptor.ArenaBytes = 8_388_608
		descriptor.RowBytes = 128
		descriptor.RowCount = 65_536
		descriptor.StateOffset = 0
		descriptor.GenerationOffset = 8
		descriptor.DomainOffset = 32
		descriptor.AuthorityOffset = 40
	case MemoryTypedOwnerResolverRuntimeV2:
		descriptor.OwnerKindMask = 0x00000020
		descriptor.ArenaBytes = 320
		descriptor.RowBytes = 64
		descriptor.RowCount = 5
		descriptor.StateOffset = 0
		descriptor.GenerationOffset = 8
		descriptor.DomainOffset = 16
		descriptor.AuthorityOffset = 24
	case MemoryTypedOwnerResolverSurfaceRenderV2:
		descriptor.OwnerKindMask = 0x00000040
		descriptor.ArenaBytes = 896
		descriptor.RowBytes = 64
		descriptor.RowCount = 14
		descriptor.StateOffset = 0
		descriptor.GenerationOffset = 8
		descriptor.DomainOffset = 16
		descriptor.AuthorityOffset = 24
	case MemoryTypedOwnerResolverSurfaceTextV2:
		descriptor.OwnerKindMask = 0x00000080
		descriptor.ArenaBytes = 896
		descriptor.RowBytes = 64
		descriptor.RowCount = 14
		descriptor.StateOffset = 0
		descriptor.GenerationOffset = 8
		descriptor.DomainOffset = 32
		descriptor.AuthorityOffset = 40
	default:
		return MemoryTypedOwnerArenaDescriptorV2{}, false
	}
	descriptor.LayoutDigest = mustMemoryRuntimeV2DigestHex(layoutDigestHex)
	return descriptor, true
}

// MemoryTypedOwnerArenaDescriptorForClassV2 returns the architecture-fixed
// descriptor for one typed-owner resolver class. Native providers use this
// projection while emitting the same closed directory checks as the semantic
// runtime; callers cannot supply or mutate any descriptor field.
func MemoryTypedOwnerArenaDescriptorForClassV2(
	class MemoryTypedOwnerResolverClassV2,
	generation uint64,
) (MemoryTypedOwnerArenaDescriptorV2, bool) {
	return memoryTypedOwnerDescriptorV2(class, generation)
}

func memoryTypedOwnerIdentityValidForDescriptor(
	owner MemoryDomainOwnerIdentityV1,
	descriptor MemoryTypedOwnerArenaDescriptorV2,
) bool {
	if !memoryOwnerIdentityNonzero(owner) || owner.Handle > uint64(descriptor.RowCount) {
		return false
	}
	bit := uint32(1) << (uint32(owner.Kind) - 1)
	return descriptor.OwnerKindMask == bit ||
		(descriptor.ResolverClass == MemoryTypedOwnerResolverActorTaskV2 &&
			descriptor.OwnerKindMask&bit != 0)
}

func memoryOwnerIdentityNonzero(owner MemoryDomainOwnerIdentityV1) bool {
	return owner.Kind >= MemoryDomainOwnerProcessV2 &&
		owner.Kind <= MemoryDomainOwnerSurfaceTextV2 &&
		owner.Handle != 0 && owner.Generation != 0
}

type MemoryDomainOpenRequestV2 struct {
	Parent MemoryDomainBindingV1
	Kind   MemoryDomainKindV2
	Owner  MemoryDomainOwnerIdentityV1
	Budget uint64
}

type MemoryDomainCloseRequestV2 struct {
	Binding MemoryDomainBindingV1
	Owner   MemoryDomainOwnerIdentityV1
}

type MemoryDomainSnapshotV2 struct {
	State                MemoryDomainStateV2
	Binding              MemoryDomainBindingV1
	Parent               MemoryDomainBindingV1
	Kind                 MemoryDomainKindV2
	Owner                MemoryDomainOwnerIdentityV1
	BudgetBytes          uint64
	OperationPins        uint64
	TransferLocked       bool
	LiveBlocks           uint64
	LiveLogicalBytes     uint64
	RemotePending        uint64
	ChildCount           uint64
	RequestedBytes       uint64
	UsableBytes          uint64
	PeakLiveLogicalBytes uint64
}

type MemoryAllocatorAuthoritySnapshotV1 struct {
	State              MemoryAllocatorAuthorityStateV1
	Handle             uint64
	DomainHandle       uint64
	ProviderID         uint32
	ABIMajor           uint16
	Flags              uint16
	IssuerEpoch        uint64
	FullProviderDigest [32]byte
}

type MemoryTypedOwnerDirectorySnapshotV2 struct {
	Active         bool
	Quiescing      bool
	Generation     uint32
	OperationCount uint32
	EntryCount     uint32
	BoundMask      uint64
}

type MemoryRuntimeV2FatalError struct {
	Code string
}

func (err *MemoryRuntimeV2FatalError) Error() string {
	if err == nil {
		return ""
	}
	message, ok := MemoryRuntimeV2FatalMessage(err.Code)
	if !ok {
		return "tetra: fatal memory unknown\n"
	}
	return message
}

// MemoryDomainTransferGuardV2 is the internal runtime admission token used by
// domain_move. Its fields are intentionally private: callers can hold or
// release a guard, but cannot fabricate a locked domain set or alter the
// ascending ordinal order selected by memrt.
type MemoryDomainTransferGuardV2 struct {
	runtime  *MemoryAllocatorV2
	ordinals []uint32
	released bool
}

type memoryAllocatorV2Lifecycle uint32

const (
	memoryAllocatorV2Unclaimed memoryAllocatorV2Lifecycle = iota
	memoryAllocatorV2Active
	memoryAllocatorV2Quiescing
	memoryAllocatorV2ShutDown
)

type memoryAllocatorAuthoritySlotV1 struct {
	state        MemoryAllocatorAuthorityStateV1
	generation   uint32
	domainHandle uint64
	issuerEpoch  uint64
}

type memoryDomainSlotRuntimeV2 struct {
	state                MemoryDomainStateV2
	ordinal              uint32
	generation           uint32
	binding              MemoryDomainBindingV1
	parent               MemoryDomainBindingV1
	kind                 MemoryDomainKindV2
	owner                MemoryDomainOwnerIdentityV1
	budget               uint64
	operationPins        uint64
	transferLocked       bool
	liveBlocks           uint64
	liveLogical          uint64
	remotePending        uint64
	childCount           uint64
	requestedBytes       uint64
	usableBytes          uint64
	peakLiveLogicalBytes uint64
}

type memoryAllocationStateV2 uint8

const (
	memoryAllocationLiveV2 memoryAllocationStateV2 = iota + 1
	memoryAllocationDroppingV2
)

type memoryAllocationRuntimeV2 struct {
	record    MemoryRawAllocationV1
	requested uint64
	storage   []byte
	state     memoryAllocationStateV2
}

type memoryAllocationIdentityV2 struct {
	pointer uint64
	token   uint64
}

type MemoryAllocatorV2 struct {
	mu sync.Mutex

	lifecycle           memoryAllocatorV2Lifecycle
	typedOwnerDirectory *MemoryTypedOwnerDirectoryV2
	ownerArenas         map[MemoryTypedOwnerResolverClassV2]*MemoryTypedOwnerArenaV2

	domains        map[uint32]*memoryDomainSlotRuntimeV2
	authorities    map[uint32]*memoryAllocatorAuthoritySlotV1
	freeOrdinals   []uint32
	virginCursor   uint32
	nonprocessLive uint64
	issuerEpoch    uint64

	allocations         map[memoryAllocationIdentityV2]*memoryAllocationRuntimeV2
	nextAllocationEpoch uint32
}

func NewMemoryAllocatorV2() *MemoryAllocatorV2 {
	return &MemoryAllocatorV2{
		ownerArenas:         make(map[MemoryTypedOwnerResolverClassV2]*MemoryTypedOwnerArenaV2),
		domains:             make(map[uint32]*memoryDomainSlotRuntimeV2),
		authorities:         make(map[uint32]*memoryAllocatorAuthoritySlotV1),
		allocations:         make(map[memoryAllocationIdentityV2]*memoryAllocationRuntimeV2),
		nextAllocationEpoch: 1,
	}
}

func (runtime *MemoryAllocatorV2) InitV2() (
	MemoryDomainBindingV1,
	MemoryRuntimeV2StatusCode,
) {
	if runtime == nil {
		return MemoryDomainBindingV1{}, MemoryRuntimeV2StatusInvalidArgument
	}
	runtime.mu.Lock()
	defer runtime.mu.Unlock()
	if runtime.lifecycle == memoryAllocatorV2Active {
		return MemoryDomainBindingV1{
			DomainHandle:       MemoryProcessRootDomainHandleV2,
			AllocatorAuthority: MemoryProcessRootAllocatorAuthorityV1,
		}, MemoryRuntimeV2StatusOK
	}
	if runtime.lifecycle != memoryAllocatorV2Unclaimed {
		return MemoryDomainBindingV1{}, MemoryRuntimeV2StatusShutDown
	}
	root := MemoryDomainBindingV1{
		DomainHandle:       MemoryProcessRootDomainHandleV2,
		AllocatorAuthority: MemoryProcessRootAllocatorAuthorityV1,
	}
	directory, err := NewMemoryTypedOwnerDirectoryV2(1)
	if err != nil {
		return MemoryDomainBindingV1{}, MemoryRuntimeV2StatusResourceExhausted
	}
	runtime.typedOwnerDirectory = directory
	runtime.domains[0] = &memoryDomainSlotRuntimeV2{
		state:      MemoryDomainOpenStateV2,
		ordinal:    0,
		generation: 1,
		binding:    root,
		kind:       MemoryDomainProcessV2,
		owner: MemoryDomainOwnerIdentityV1{
			Kind: MemoryDomainOwnerProcessV2, Handle: 1, Generation: 1,
		},
		budget: MemoryDomainUnlimitedBudgetV2,
	}
	runtime.authorities[0] = &memoryAllocatorAuthoritySlotV1{
		state:        MemoryAllocatorAuthorityActiveV1,
		generation:   1,
		domainHandle: root.DomainHandle,
		issuerEpoch:  1,
	}
	runtime.virginCursor = 1
	runtime.issuerEpoch = 1
	runtime.lifecycle = memoryAllocatorV2Active
	return root, MemoryRuntimeV2StatusOK
}

func (runtime *MemoryAllocatorV2) BindTypedOwnerArenaV2(
	arena *MemoryTypedOwnerArenaV2,
) MemoryRuntimeV2StatusCode {
	if runtime == nil || arena == nil || arena.backing == nil {
		return MemoryRuntimeV2StatusInvalidArgument
	}
	descriptor := arena.DescriptorV2()
	expected, ok := memoryTypedOwnerDescriptorV2(
		descriptor.ResolverClass,
		descriptor.ArenaGeneration,
	)
	if !ok || descriptor != expected {
		return MemoryRuntimeV2StatusInvalidArgument
	}
	runtime.mu.Lock()
	defer runtime.mu.Unlock()
	if runtime.lifecycle != memoryAllocatorV2Active || runtime.typedOwnerDirectory == nil {
		return runtime.lifecycleStatusLocked()
	}
	if descriptor.ResolverClass == MemoryTypedOwnerResolverSurfaceTextV2 {
		render := runtime.ownerArenas[MemoryTypedOwnerResolverSurfaceRenderV2]
		if render == nil || !arena.sharesBackingV2(render) ||
			render.descriptor.ArenaGeneration != descriptor.ArenaGeneration {
			return MemoryRuntimeV2StatusStaleHandle
		}
	}
	if descriptor.ResolverClass == MemoryTypedOwnerResolverSurfaceRenderV2 &&
		runtime.ownerArenas[MemoryTypedOwnerResolverSurfaceTextV2] != nil {
		return MemoryRuntimeV2StatusStaleHandle
	}
	if _, exists := runtime.ownerArenas[descriptor.ResolverClass]; exists {
		return MemoryRuntimeV2StatusStaleHandle
	}
	bindDescriptor, err := NewMemoryTypedOwnerBindDescriptorV2(
		descriptor.ResolverClass,
		arena.arenaBase,
		descriptor.ArenaGeneration,
	)
	if err != nil {
		return MemoryRuntimeV2StatusInvalidArgument
	}
	bindStatus := runtime.typedOwnerDirectory.BindV2(bindDescriptor, 1)
	if bindStatus != MemoryRuntimeV2StatusOK {
		return bindStatus
	}
	runtime.ownerArenas[descriptor.ResolverClass] = arena
	return MemoryRuntimeV2StatusOK
}

func (runtime *MemoryAllocatorV2) TypedOwnerDirectorySnapshotV2() MemoryTypedOwnerDirectorySnapshotV2 {
	if runtime == nil {
		return MemoryTypedOwnerDirectorySnapshotV2{}
	}
	runtime.mu.Lock()
	defer runtime.mu.Unlock()
	if runtime.typedOwnerDirectory == nil {
		return MemoryTypedOwnerDirectorySnapshotV2{}
	}
	return runtime.typedOwnerDirectory.SnapshotV2()
}

func (runtime *MemoryAllocatorV2) QuiesceTypedOwnerDirectoryV2() MemoryRuntimeV2StatusCode {
	if runtime == nil {
		return MemoryRuntimeV2StatusInvalidArgument
	}
	runtime.mu.Lock()
	defer runtime.mu.Unlock()
	if status := runtime.lifecycleStatusLocked(); status != MemoryRuntimeV2StatusOK {
		return status
	}
	if runtime.typedOwnerDirectory == nil {
		return MemoryRuntimeV2StatusNotInitialized
	}
	return runtime.typedOwnerDirectory.QuiesceV2()
}

func (runtime *MemoryAllocatorV2) DomainOpenV2(
	request MemoryDomainOpenRequestV2,
) (MemoryDomainBindingV1, MemoryRuntimeV2StatusCode) {
	if runtime == nil {
		return MemoryDomainBindingV1{}, MemoryRuntimeV2StatusInvalidArgument
	}
	runtime.mu.Lock()
	defer runtime.mu.Unlock()
	if status := runtime.lifecycleStatusLocked(); status != MemoryRuntimeV2StatusOK {
		return MemoryDomainBindingV1{}, status
	}
	if runtime.typedOwnerDirectory == nil {
		return MemoryDomainBindingV1{}, MemoryRuntimeV2StatusNotInitialized
	}
	directoryOperation, status := runtime.typedOwnerDirectory.AcquireOperationV2()
	if status != MemoryRuntimeV2StatusOK {
		return MemoryDomainBindingV1{}, status
	}
	defer directoryOperation.ReleaseV2()
	parent, status := runtime.resolveActiveBindingLocked(request.Parent)
	if status != MemoryRuntimeV2StatusOK {
		return MemoryDomainBindingV1{}, status
	}
	if status = runtime.acquireDomainOperationLocked(parent); status != MemoryRuntimeV2StatusOK {
		return MemoryDomainBindingV1{}, status
	}
	defer runtime.releaseDomainOperationLocked(parent)
	class, ok := memoryTypedOwnerClassForKind(request.Owner.Kind)
	if !ok || !memoryDomainKindOwnerPairV2(request.Kind, request.Owner.Kind) {
		return MemoryDomainBindingV1{}, MemoryRuntimeV2StatusInvalidArgument
	}
	arena, bound := runtime.ownerArenas[class]
	directoryEntry, entryOK := runtime.typedOwnerDirectory.EntrySnapshotV2(class)
	if !bound || !entryOK || directoryEntry.State != MemoryTypedOwnerDirectoryEntryActiveV2 ||
		directoryEntry.Descriptor.ArenaBase != arena.arenaBase ||
		directoryEntry.Descriptor.ArenaGeneration != arena.descriptor.ArenaGeneration {
		return MemoryDomainBindingV1{}, MemoryRuntimeV2StatusStaleHandle
	}
	owner, ok := arena.OwnerSnapshotV2(request.Owner)
	if !ok || owner.State != MemoryTypedOwnerOpeningV2 ||
		owner.Binding != (MemoryDomainBindingV1{}) {
		return MemoryDomainBindingV1{}, MemoryRuntimeV2StatusStaleHandle
	}
	if request.Owner.Kind == MemoryDomainOwnerSurfaceTextV2 {
		render, renderOK := arena.OwnerSnapshotV2(MemoryDomainOwnerIdentityV1{
			Kind:       MemoryDomainOwnerSurfaceRenderV2,
			Handle:     request.Owner.Handle,
			Generation: request.Owner.Generation,
		})
		if !renderOK || render.State != MemoryTypedOwnerActiveV2 ||
			!memoryDomainBindingNonzero(render.Binding) {
			return MemoryDomainBindingV1{}, MemoryRuntimeV2StatusStaleHandle
		}
		renderDomain, renderStatus := runtime.resolveActiveBindingLocked(render.Binding)
		if renderStatus != MemoryRuntimeV2StatusOK ||
			renderDomain.kind != MemoryDomainSurfaceRenderV2 ||
			renderDomain.owner != render.Owner {
			return MemoryDomainBindingV1{}, MemoryRuntimeV2StatusDomainMismatch
		}
	}
	if status := runtime.validateOwnerParentLocked(parent, owner); status != MemoryRuntimeV2StatusOK {
		return MemoryDomainBindingV1{}, status
	}
	expectedBudget, ok := memoryExpectedOwnerBudgetV2(request.Kind, owner)
	if !ok {
		return MemoryDomainBindingV1{}, MemoryRuntimeV2StatusInvalidArgument
	}
	if request.Budget != expectedBudget {
		return MemoryDomainBindingV1{}, MemoryRuntimeV2StatusBudgetExceeded
	}
	if parent.childCount == math.MaxUint64 || runtime.nonprocessLive == math.MaxUint64 {
		return MemoryDomainBindingV1{}, MemoryRuntimeV2StatusResourceExhausted
	}
	if runtime.issuerEpoch == math.MaxUint64 {
		return MemoryDomainBindingV1{}, MemoryRuntimeV2StatusResourceExhausted
	}

	ordinal, domainGeneration, authorityGeneration, status := runtime.reserveDomainPairLocked()
	if status != MemoryRuntimeV2StatusOK {
		return MemoryDomainBindingV1{}, status
	}
	domainHandle, _ := PackMemoryDomainHandleV2(domainGeneration, ordinal+1)
	authorityHandle, _ := PackMemoryDomainHandleV2(authorityGeneration, ordinal+1)
	binding := MemoryDomainBindingV1{
		DomainHandle:       domainHandle,
		AllocatorAuthority: authorityHandle,
	}
	domain := runtime.domains[ordinal]
	domain.state = MemoryDomainOpeningStateV2
	domain.ordinal = ordinal
	domain.generation = domainGeneration
	domain.binding = binding
	domain.parent = request.Parent
	domain.kind = request.Kind
	domain.owner = request.Owner
	domain.budget = request.Budget
	domain.operationPins = 0
	domain.transferLocked = false
	domain.liveBlocks = 0
	domain.liveLogical = 0
	domain.remotePending = 0
	domain.childCount = 0
	domain.requestedBytes = 0
	domain.usableBytes = 0
	domain.peakLiveLogicalBytes = 0
	authority := runtime.authorities[ordinal]
	authority.state = MemoryAllocatorAuthorityIssuingV1
	authority.generation = authorityGeneration
	authority.domainHandle = domainHandle
	runtime.issuerEpoch++
	authority.issuerEpoch = runtime.issuerEpoch
	parent.childCount++
	runtime.nonprocessLive++
	authority.state = MemoryAllocatorAuthorityActiveV1
	domain.state = MemoryDomainOpenStateV2
	currentEntry, currentOK := runtime.typedOwnerDirectory.EntrySnapshotV2(class)
	if !currentOK || currentEntry != directoryEntry {
		panic("memory allocator v2 typed-owner entry changed during domain publication")
	}
	return binding, MemoryRuntimeV2StatusOK
}

func (runtime *MemoryAllocatorV2) reserveDomainPairLocked() (
	uint32,
	uint32,
	uint32,
	MemoryRuntimeV2StatusCode,
) {
	for {
		var ordinal uint32
		if count := len(runtime.freeOrdinals); count != 0 {
			ordinal = runtime.freeOrdinals[count-1]
			runtime.freeOrdinals = runtime.freeOrdinals[:count-1]
		} else {
			if runtime.virginCursor >= memoryAllocatorV2DomainSlotCount {
				return 0, 0, 0, MemoryRuntimeV2StatusResourceExhausted
			}
			ordinal = runtime.virginCursor
			runtime.virginCursor++
		}
		domain := runtime.domains[ordinal]
		authority := runtime.authorities[ordinal]
		if domain == nil {
			domain = &memoryDomainSlotRuntimeV2{}
			runtime.domains[ordinal] = domain
		}
		if authority == nil {
			authority = &memoryAllocatorAuthoritySlotV1{}
			runtime.authorities[ordinal] = authority
		}
		domainGeneration := uint32(1)
		if domain.generation != 0 {
			var next bool
			domainGeneration, next = NextMemoryDomainEpochV2(domain.generation)
			if !next {
				domain.state = MemoryDomainRetiredStateV2
				authority.state = MemoryAllocatorAuthorityRetiredV1
				continue
			}
		}
		authorityGeneration := uint32(1)
		if authority.generation != 0 {
			var next bool
			authorityGeneration, next = NextMemoryAllocatorAuthorityGenerationV1(
				authority.generation,
			)
			if !next {
				domain.state = MemoryDomainRetiredStateV2
				authority.state = MemoryAllocatorAuthorityRetiredV1
				continue
			}
		}
		return ordinal, domainGeneration, authorityGeneration, MemoryRuntimeV2StatusOK
	}
}

func NextMemoryAllocatorAuthorityGenerationV1(current uint32) (uint32, bool) {
	return nextMemoryRuntimeV2Epoch(current)
}

func (runtime *MemoryAllocatorV2) AllocateV2(
	requested uint64,
	alignment uint64,
	binding MemoryDomainBindingV1,
) (MemoryRawAllocationV1, MemoryRuntimeV2StatusCode) {
	if runtime == nil {
		return MemoryRawAllocationV1{}, MemoryRuntimeV2StatusInvalidArgument
	}
	runtime.mu.Lock()
	defer runtime.mu.Unlock()
	if status := runtime.lifecycleStatusLocked(); status != MemoryRuntimeV2StatusOK {
		return MemoryRawAllocationV1{}, status
	}
	class, status := ValidateMemoryAllocationRequestV2(requested, alignment)
	if status != MemoryRuntimeV2StatusOK {
		return MemoryRawAllocationV1{}, status
	}
	domain, status := runtime.resolveActiveBindingLocked(binding)
	if status != MemoryRuntimeV2StatusOK {
		return MemoryRawAllocationV1{}, status
	}
	if status = runtime.acquireDomainOperationLocked(domain); status != MemoryRuntimeV2StatusOK {
		return MemoryRawAllocationV1{}, status
	}
	defer runtime.releaseDomainOperationLocked(domain)
	if requested == 0 {
		return MemoryRawAllocationV1{}, MemoryRuntimeV2StatusOK
	}
	if requested > math.MaxUint64-domain.liveLogical ||
		requested > math.MaxUint64-domain.requestedBytes ||
		class.UsableBytes > math.MaxUint64-domain.usableBytes ||
		domain.liveBlocks == math.MaxUint64 {
		return MemoryRawAllocationV1{}, MemoryRuntimeV2StatusResourceExhausted
	}
	newLogical := domain.liveLogical + requested
	capBytes := domain.budget
	if domain.kind == MemoryDomainProcessV2 {
		capBytes = MemoryProcessLiveCapBytesV2
	}
	if newLogical > capBytes {
		return MemoryRawAllocationV1{}, MemoryRuntimeV2StatusBudgetExceeded
	}
	if runtime.nextAllocationEpoch == 0 {
		return MemoryRawAllocationV1{}, MemoryRuntimeV2StatusResourceExhausted
	}
	token, _ := PackMemoryAllocationTokenV2(runtime.nextAllocationEpoch, 1)
	storageBytes := class.UsableBytes + WorkerSpanHeapV2Alignment - 1
	if storageBytes > uint64(int(^uint(0)>>1)) {
		return MemoryRawAllocationV1{}, MemoryRuntimeV2StatusResourceExhausted
	}
	storage := make([]byte, int(storageBytes))
	base := uint64(uintptr(unsafe.Pointer(&storage[0])))
	pointer := (base + alignment - 1) & ^(alignment - 1)
	record := MemoryRawAllocationV1{
		PayloadPtr:         pointer,
		Token:              token,
		UsableBytes:        class.UsableBytes,
		DomainHandle:       binding.DomainHandle,
		AllocatorAuthority: binding.AllocatorAuthority,
	}
	identity := memoryAllocationIdentityV2{pointer: pointer, token: token}
	if _, duplicate := runtime.allocations[identity]; duplicate {
		return MemoryRawAllocationV1{}, MemoryRuntimeV2StatusResourceExhausted
	}
	if runtime.nextAllocationEpoch == math.MaxUint32 {
		runtime.nextAllocationEpoch = 0
	} else {
		runtime.nextAllocationEpoch++
	}
	runtime.allocations[identity] = &memoryAllocationRuntimeV2{
		record: record, requested: requested, storage: storage, state: memoryAllocationLiveV2,
	}
	domain.liveBlocks++
	domain.liveLogical = newLogical
	domain.requestedBytes += requested
	domain.usableBytes += class.UsableBytes
	if newLogical > domain.peakLiveLogicalBytes {
		domain.peakLiveLogicalBytes = newLogical
	}
	return record, MemoryRuntimeV2StatusOK
}

func (runtime *MemoryAllocatorV2) DropBeginV2(
	pointer uint64,
	token uint64,
	expectedDomain uint64,
	expectedAuthority uint64,
) (MemoryRuntimeV2StatusCode, error) {
	if runtime == nil {
		return MemoryRuntimeV2StatusInvalidArgument, nil
	}
	runtime.mu.Lock()
	defer runtime.mu.Unlock()
	if status := runtime.lifecycleStatusLocked(); status != MemoryRuntimeV2StatusOK {
		return status, nil
	}
	if pointer == 0 && token == 0 {
		return MemoryRuntimeV2StatusOK, nil
	}
	domain, status := runtime.resolveDropBindingLocked(MemoryDomainBindingV1{
		DomainHandle:       expectedDomain,
		AllocatorAuthority: expectedAuthority,
	})
	if status != MemoryRuntimeV2StatusOK {
		return status, &MemoryRuntimeV2FatalError{Code: "MEMRT2007"}
	}
	if status = runtime.acquireDomainOperationLocked(domain); status != MemoryRuntimeV2StatusOK {
		return status, nil
	}
	defer runtime.releaseDomainOperationLocked(domain)
	allocation, status, err := runtime.resolveAllocationForDropLocked(
		pointer, token, expectedDomain, expectedAuthority,
	)
	if err != nil || status != MemoryRuntimeV2StatusOK {
		return status, err
	}
	if allocation.state != memoryAllocationLiveV2 {
		return MemoryRuntimeV2StatusDomainMismatch,
			&MemoryRuntimeV2FatalError{Code: "MEMRT2006"}
	}
	allocation.state = memoryAllocationDroppingV2
	return MemoryRuntimeV2StatusOK, nil
}

func (runtime *MemoryAllocatorV2) DropFinishV2(
	pointer uint64,
	token uint64,
	expectedDomain uint64,
	expectedAuthority uint64,
) (MemoryRuntimeV2StatusCode, error) {
	if runtime == nil {
		return MemoryRuntimeV2StatusInvalidArgument, nil
	}
	runtime.mu.Lock()
	defer runtime.mu.Unlock()
	if status := runtime.lifecycleStatusLocked(); status != MemoryRuntimeV2StatusOK {
		return status, nil
	}
	if pointer == 0 && token == 0 {
		return MemoryRuntimeV2StatusOK, nil
	}
	domain, status := runtime.resolveDropBindingLocked(MemoryDomainBindingV1{
		DomainHandle:       expectedDomain,
		AllocatorAuthority: expectedAuthority,
	})
	if status != MemoryRuntimeV2StatusOK {
		return status, &MemoryRuntimeV2FatalError{Code: "MEMRT2007"}
	}
	if status = runtime.acquireDomainOperationLocked(domain); status != MemoryRuntimeV2StatusOK {
		return status, nil
	}
	defer runtime.releaseDomainOperationLocked(domain)
	allocation, status, err := runtime.resolveAllocationForDropLocked(
		pointer, token, expectedDomain, expectedAuthority,
	)
	if err != nil || status != MemoryRuntimeV2StatusOK {
		return status, err
	}
	if allocation.state != memoryAllocationDroppingV2 {
		return MemoryRuntimeV2StatusDomainMismatch,
			&MemoryRuntimeV2FatalError{Code: "MEMRT2006"}
	}
	if domain.liveBlocks == 0 || domain.liveLogical < allocation.requested ||
		domain.requestedBytes < allocation.requested ||
		domain.usableBytes < allocation.record.UsableBytes {
		return MemoryRuntimeV2StatusDomainMismatch,
			&MemoryRuntimeV2FatalError{Code: "MEMRT2008"}
	}
	domain.liveBlocks--
	domain.liveLogical -= allocation.requested
	domain.requestedBytes -= allocation.requested
	domain.usableBytes -= allocation.record.UsableBytes
	delete(runtime.allocations, memoryAllocationIdentityV2{pointer: pointer, token: token})
	return MemoryRuntimeV2StatusOK, nil
}

func (runtime *MemoryAllocatorV2) resolveAllocationForDropLocked(
	pointer uint64,
	token uint64,
	expectedDomain uint64,
	expectedAuthority uint64,
) (*memoryAllocationRuntimeV2, MemoryRuntimeV2StatusCode, error) {
	if err := ValidateMemoryAllocationIdentityV2(pointer, token); err != nil {
		return nil, MemoryRuntimeV2StatusInvalidArgument,
			&MemoryRuntimeV2FatalError{Code: "MEMRT2003"}
	}
	allocation, ok := runtime.allocations[memoryAllocationIdentityV2{
		pointer: pointer, token: token,
	}]
	if !ok {
		return nil, MemoryRuntimeV2StatusStaleHandle,
			&MemoryRuntimeV2FatalError{Code: "MEMRT2001"}
	}
	if allocation.record.DomainHandle != expectedDomain ||
		allocation.record.AllocatorAuthority != expectedAuthority {
		return nil, MemoryRuntimeV2StatusDomainMismatch,
			&MemoryRuntimeV2FatalError{Code: "MEMRT2007"}
	}
	return allocation, MemoryRuntimeV2StatusOK, nil
}

// AcquireDomainTransferGuardV2 pins each unique ACTIVE binding once and then
// locks the domains in ascending ordinal order. The returned guard is useful
// to runtime components that must compose domain_move with a larger atomic
// publication. A held operation pin or transfer lock returns BUSY without
// retaining any pin or lock from this attempt.
func (runtime *MemoryAllocatorV2) AcquireDomainTransferGuardV2(
	bindings []MemoryDomainBindingV1,
) (*MemoryDomainTransferGuardV2, MemoryRuntimeV2StatusCode) {
	if runtime == nil || len(bindings) == 0 || len(bindings) > 257 {
		return nil, MemoryRuntimeV2StatusInvalidArgument
	}
	runtime.mu.Lock()
	defer runtime.mu.Unlock()
	if status := runtime.lifecycleStatusLocked(); status != MemoryRuntimeV2StatusOK {
		return nil, status
	}
	return runtime.acquireDomainTransferGuardLocked(bindings)
}

func (guard *MemoryDomainTransferGuardV2) ReleaseV2() MemoryRuntimeV2StatusCode {
	if guard == nil || guard.runtime == nil {
		return MemoryRuntimeV2StatusInvalidArgument
	}
	guard.runtime.mu.Lock()
	defer guard.runtime.mu.Unlock()
	if guard.released {
		return MemoryRuntimeV2StatusStaleHandle
	}
	guard.runtime.releaseDomainTransferGuardLocked(guard)
	return MemoryRuntimeV2StatusOK
}

func (runtime *MemoryAllocatorV2) DomainMoveV2(
	entries []MemoryMoveEntryV2,
	destination MemoryDomainBindingV1,
	transferKind MemoryTransferKindV2,
	logicalBytes uint64,
	flags uint64,
) (MemoryRuntimeV2StatusCode, error) {
	if runtime == nil {
		return MemoryRuntimeV2StatusInvalidArgument, nil
	}
	runtime.mu.Lock()
	defer runtime.mu.Unlock()
	if status := runtime.lifecycleStatusLocked(); status != MemoryRuntimeV2StatusOK {
		return status, nil
	}
	if flags != 0 || len(entries) > 256 ||
		transferKind < MemoryTransferActorMessageV2 ||
		transferKind > MemoryTransferTaskResultV2 {
		return MemoryRuntimeV2StatusInvalidArgument, nil
	}
	if len(entries) == 0 {
		if logicalBytes != 0 {
			return MemoryRuntimeV2StatusInvalidArgument, nil
		}
		if _, status := runtime.resolveActiveBindingLocked(destination); status != MemoryRuntimeV2StatusOK {
			return status, nil
		}
		return MemoryRuntimeV2StatusOK, nil
	}
	destinationDomain, status := runtime.resolveActiveBindingLocked(destination)
	if status != MemoryRuntimeV2StatusOK {
		return status, nil
	}

	bindings := make([]MemoryDomainBindingV1, 0, len(entries)+1)
	bindings = append(bindings, destination)
	for _, entry := range entries {
		sourceBinding := MemoryDomainBindingV1{
			DomainHandle:       entry.SourceDomain,
			AllocatorAuthority: entry.SourceAuthority,
		}
		_, sourceStatus := runtime.resolveActiveBindingLocked(sourceBinding)
		if sourceStatus != MemoryRuntimeV2StatusOK {
			return sourceStatus, nil
		}
		bindings = append(bindings, sourceBinding)
	}
	guard, status := runtime.acquireDomainTransferGuardLocked(bindings)
	if status != MemoryRuntimeV2StatusOK {
		return status, nil
	}
	defer runtime.releaseDomainTransferGuardLocked(guard)

	seenPointers := make(map[uint64]struct{}, len(entries))
	seenTokens := make(map[uint64]struct{}, len(entries))
	allocations := make([]*memoryAllocationRuntimeV2, 0, len(entries))
	var requestedSum uint64
	var usableSum uint64
	for _, entry := range entries {
		if err := ValidateMemoryAllocationIdentityV2(entry.Pointer, entry.Token); err != nil {
			return MemoryRuntimeV2StatusInvalidArgument,
				&MemoryRuntimeV2FatalError{Code: "MEMRT2003"}
		}
		if _, duplicate := seenPointers[entry.Pointer]; duplicate {
			return MemoryRuntimeV2StatusInvalidArgument, nil
		}
		if _, duplicate := seenTokens[entry.Token]; duplicate {
			return MemoryRuntimeV2StatusInvalidArgument, nil
		}
		seenPointers[entry.Pointer] = struct{}{}
		seenTokens[entry.Token] = struct{}{}
		identity := memoryAllocationIdentityV2{pointer: entry.Pointer, token: entry.Token}
		allocation, ok := runtime.allocations[identity]
		if !ok {
			return MemoryRuntimeV2StatusStaleHandle,
				&MemoryRuntimeV2FatalError{Code: "MEMRT2001"}
		}
		if allocation.state != memoryAllocationLiveV2 {
			return MemoryRuntimeV2StatusDomainMismatch,
				&MemoryRuntimeV2FatalError{Code: "MEMRT2006"}
		}
		if allocation.record.DomainHandle != entry.SourceDomain ||
			allocation.record.AllocatorAuthority != entry.SourceAuthority {
			return MemoryRuntimeV2StatusDomainMismatch, nil
		}
		if allocation.requested > math.MaxUint64-requestedSum ||
			allocation.record.UsableBytes > math.MaxUint64-usableSum {
			return MemoryRuntimeV2StatusSizeOverflow, nil
		}
		requestedSum += allocation.requested
		usableSum += allocation.record.UsableBytes
		allocations = append(allocations, allocation)
	}
	if requestedSum != logicalBytes {
		return MemoryRuntimeV2StatusInvalidArgument, nil
	}
	var incomingRequested uint64
	var incomingUsable uint64
	var incomingCount uint64
	type sourceMoveTotals struct {
		requested uint64
		usable    uint64
		count     uint64
	}
	sourceTotals := make(map[uint32]sourceMoveTotals, len(guard.ordinals))
	sourceOrdinals := make([]uint32, 0, len(guard.ordinals))
	for _, allocation := range allocations {
		if allocation.record.DomainHandle == destination.DomainHandle &&
			allocation.record.AllocatorAuthority == destination.AllocatorAuthority {
			continue
		}
		incomingRequested += allocation.requested
		incomingUsable += allocation.record.UsableBytes
		incomingCount++
		source, sourceStatus := runtime.resolveActiveBindingLocked(MemoryDomainBindingV1{
			DomainHandle:       allocation.record.DomainHandle,
			AllocatorAuthority: allocation.record.AllocatorAuthority,
		})
		if sourceStatus != MemoryRuntimeV2StatusOK {
			panic("memory allocator v2 pinned source binding changed")
		}
		totals, exists := sourceTotals[source.ordinal]
		if !exists {
			sourceOrdinals = append(sourceOrdinals, source.ordinal)
		}
		totals.requested += allocation.requested
		totals.usable += allocation.record.UsableBytes
		totals.count++
		sourceTotals[source.ordinal] = totals
	}
	if incomingRequested > math.MaxUint64-destinationDomain.liveLogical ||
		incomingRequested > math.MaxUint64-destinationDomain.requestedBytes ||
		incomingUsable > math.MaxUint64-destinationDomain.usableBytes {
		return MemoryRuntimeV2StatusResourceExhausted, nil
	}
	if incomingCount > math.MaxUint64-destinationDomain.liveBlocks {
		return MemoryRuntimeV2StatusResourceExhausted, nil
	}
	newDestinationLogical := destinationDomain.liveLogical + incomingRequested
	destinationCap := destinationDomain.budget
	if destinationDomain.kind == MemoryDomainProcessV2 {
		destinationCap = MemoryProcessLiveCapBytesV2
	}
	if newDestinationLogical > destinationCap {
		return MemoryRuntimeV2StatusBudgetExceeded, nil
	}
	sort.Slice(sourceOrdinals, func(i, j int) bool {
		return sourceOrdinals[i] < sourceOrdinals[j]
	})
	for _, ordinal := range sourceOrdinals {
		source := runtime.domains[ordinal]
		totals := sourceTotals[ordinal]
		if source == nil || source.liveBlocks < totals.count ||
			source.liveLogical < totals.requested ||
			source.requestedBytes < totals.requested ||
			source.usableBytes < totals.usable {
			panic("memory allocator v2 precommit counter corruption")
		}
	}

	for _, allocation := range allocations {
		if allocation.record.DomainHandle == destination.DomainHandle &&
			allocation.record.AllocatorAuthority == destination.AllocatorAuthority {
			continue
		}
		source, _ := runtime.resolveActiveBindingLocked(MemoryDomainBindingV1{
			DomainHandle:       allocation.record.DomainHandle,
			AllocatorAuthority: allocation.record.AllocatorAuthority,
		})
		source.liveBlocks--
		source.liveLogical -= allocation.requested
		source.requestedBytes -= allocation.requested
		source.usableBytes -= allocation.record.UsableBytes
		destinationDomain.liveBlocks++
		destinationDomain.liveLogical += allocation.requested
		destinationDomain.requestedBytes += allocation.requested
		destinationDomain.usableBytes += allocation.record.UsableBytes
		if destinationDomain.liveLogical > destinationDomain.peakLiveLogicalBytes {
			destinationDomain.peakLiveLogicalBytes = destinationDomain.liveLogical
		}
		allocation.record.DomainHandle = destination.DomainHandle
		allocation.record.AllocatorAuthority = destination.AllocatorAuthority
	}
	return MemoryRuntimeV2StatusOK, nil
}

func (runtime *MemoryAllocatorV2) acquireDomainTransferGuardLocked(
	bindings []MemoryDomainBindingV1,
) (*MemoryDomainTransferGuardV2, MemoryRuntimeV2StatusCode) {
	unique := make(map[uint32]*memoryDomainSlotRuntimeV2, len(bindings))
	for _, binding := range bindings {
		domain, status := runtime.resolveActiveBindingLocked(binding)
		if status != MemoryRuntimeV2StatusOK {
			return nil, status
		}
		unique[domain.ordinal] = domain
	}
	ordinals := make([]uint32, 0, len(unique))
	for ordinal := range unique {
		ordinals = append(ordinals, ordinal)
	}
	sort.Slice(ordinals, func(i, j int) bool { return ordinals[i] < ordinals[j] })

	pinned := make([]uint32, 0, len(ordinals))
	for _, ordinal := range ordinals {
		domain := unique[ordinal]
		if domain.transferLocked || domain.operationPins >= math.MaxInt64 {
			runtime.releaseDomainPinsLocked(pinned)
			return nil, MemoryRuntimeV2StatusBusy
		}
		domain.operationPins++
		pinned = append(pinned, ordinal)
	}
	locked := make([]uint32, 0, len(ordinals))
	for _, ordinal := range ordinals {
		domain := unique[ordinal]
		if domain.transferLocked || domain.operationPins != 1 {
			for index := len(locked) - 1; index >= 0; index-- {
				runtime.domains[locked[index]].transferLocked = false
			}
			runtime.releaseDomainPinsLocked(pinned)
			return nil, MemoryRuntimeV2StatusBusy
		}
		domain.transferLocked = true
		locked = append(locked, ordinal)
	}
	return &MemoryDomainTransferGuardV2{
		runtime: runtime, ordinals: ordinals,
	}, MemoryRuntimeV2StatusOK
}

func (runtime *MemoryAllocatorV2) releaseDomainTransferGuardLocked(
	guard *MemoryDomainTransferGuardV2,
) {
	if guard == nil || guard.runtime != runtime || guard.released {
		panic("memory allocator v2 invalid transfer guard release")
	}
	for index := len(guard.ordinals) - 1; index >= 0; index-- {
		domain := runtime.domains[guard.ordinals[index]]
		if domain == nil || !domain.transferLocked || domain.operationPins == 0 {
			panic("memory allocator v2 transfer guard corruption")
		}
		domain.transferLocked = false
		domain.operationPins--
	}
	guard.released = true
}

func (runtime *MemoryAllocatorV2) releaseDomainPinsLocked(ordinals []uint32) {
	for index := len(ordinals) - 1; index >= 0; index-- {
		domain := runtime.domains[ordinals[index]]
		if domain == nil || domain.operationPins == 0 {
			panic("memory allocator v2 domain pin corruption")
		}
		domain.operationPins--
	}
}

func (runtime *MemoryAllocatorV2) acquireDomainOperationLocked(
	domain *memoryDomainSlotRuntimeV2,
) MemoryRuntimeV2StatusCode {
	if domain == nil || domain.transferLocked || domain.operationPins >= math.MaxInt64 {
		return MemoryRuntimeV2StatusBusy
	}
	domain.operationPins++
	return MemoryRuntimeV2StatusOK
}

func (runtime *MemoryAllocatorV2) releaseDomainOperationLocked(
	domain *memoryDomainSlotRuntimeV2,
) {
	if domain == nil || domain.operationPins == 0 {
		panic("memory allocator v2 domain operation corruption")
	}
	domain.operationPins--
}

func (runtime *MemoryAllocatorV2) DomainCloseV2(
	request MemoryDomainCloseRequestV2,
) (MemoryRuntimeV2StatusCode, error) {
	if runtime == nil {
		return MemoryRuntimeV2StatusInvalidArgument, nil
	}
	runtime.mu.Lock()
	defer runtime.mu.Unlock()
	if status := runtime.lifecycleStatusLocked(); status != MemoryRuntimeV2StatusOK {
		return status, nil
	}
	if request.Binding.DomainHandle == MemoryProcessRootDomainHandleV2 {
		return MemoryRuntimeV2StatusInvalidArgument, nil
	}
	domain, status := runtime.resolveCloseBindingLocked(request.Binding)
	if status != MemoryRuntimeV2StatusOK {
		return status, nil
	}
	if domain.owner != request.Owner {
		return MemoryRuntimeV2StatusDomainMismatch,
			&MemoryRuntimeV2FatalError{Code: "MEMRT2007"}
	}
	class, ok := memoryTypedOwnerClassForKind(request.Owner.Kind)
	if !ok {
		return MemoryRuntimeV2StatusInvalidArgument, nil
	}
	arena := runtime.ownerArenas[class]
	owner, ok := arena.OwnerSnapshotV2(request.Owner)
	if !ok || (owner.State != MemoryTypedOwnerClosingV2 &&
		owner.State != MemoryTypedOwnerOpeningV2) || owner.Binding != request.Binding {
		return MemoryRuntimeV2StatusDomainMismatch,
			&MemoryRuntimeV2FatalError{Code: "MEMRT2007"}
	}
	if domain.state == MemoryDomainOpenStateV2 {
		domain.state = MemoryDomainClosingStateV2
	}
	if domain.transferLocked || domain.operationPins != 0 {
		return MemoryRuntimeV2StatusBusy, nil
	}
	if domain.liveBlocks != 0 || domain.liveLogical != 0 ||
		domain.remotePending != 0 || domain.childCount != 0 {
		return MemoryRuntimeV2StatusDomainNotEmpty, nil
	}
	authority := runtime.authorities[domain.ordinal]
	if authority == nil || authority.state != MemoryAllocatorAuthorityActiveV1 ||
		authority.domainHandle != domain.binding.DomainHandle ||
		authority.generation != uint32(domain.binding.AllocatorAuthority>>32) {
		return MemoryRuntimeV2StatusDomainMismatch,
			&MemoryRuntimeV2FatalError{Code: "MEMRT2008"}
	}
	parent, parentStatus := runtime.resolveParentForChildCloseLocked(domain.parent)
	if parentStatus != MemoryRuntimeV2StatusOK || parent.childCount == 0 ||
		runtime.nonprocessLive == 0 {
		return MemoryRuntimeV2StatusDomainMismatch,
			&MemoryRuntimeV2FatalError{Code: "MEMRT2008"}
	}
	authority.state = MemoryAllocatorAuthorityRevokingV1
	authority.state = MemoryAllocatorAuthorityRevokedV1
	domain.state = MemoryDomainClosedStateV2
	parent.childCount--
	runtime.nonprocessLive--
	if domain.generation == math.MaxUint32 || authority.generation == math.MaxUint32 {
		domain.state = MemoryDomainRetiredStateV2
		authority.state = MemoryAllocatorAuthorityRetiredV1
	} else {
		runtime.freeOrdinals = append(runtime.freeOrdinals, domain.ordinal)
	}
	return MemoryRuntimeV2StatusOK, nil
}

func (runtime *MemoryAllocatorV2) DomainSnapshotV2(
	binding MemoryDomainBindingV1,
) (MemoryDomainSnapshotV2, bool) {
	if runtime == nil {
		return MemoryDomainSnapshotV2{}, false
	}
	runtime.mu.Lock()
	defer runtime.mu.Unlock()
	domain, status := runtime.resolveAnyBindingLocked(binding)
	if status != MemoryRuntimeV2StatusOK {
		return MemoryDomainSnapshotV2{}, false
	}
	return memoryDomainSnapshotV2(domain), true
}

func (runtime *MemoryAllocatorV2) AllocatorAuthoritySnapshotV1(
	handle uint64,
) (MemoryAllocatorAuthoritySnapshotV1, bool) {
	if runtime == nil {
		return MemoryAllocatorAuthoritySnapshotV1{}, false
	}
	runtime.mu.Lock()
	defer runtime.mu.Unlock()
	generation, index, err := UnpackMemoryDomainHandleV2(handle)
	if err != nil || index == 0 {
		return MemoryAllocatorAuthoritySnapshotV1{}, false
	}
	authority := runtime.authorities[index-1]
	if authority == nil || authority.generation != generation {
		return MemoryAllocatorAuthoritySnapshotV1{}, false
	}
	return MemoryAllocatorAuthoritySnapshotV1{
		State:              authority.state,
		Handle:             handle,
		DomainHandle:       authority.domainHandle,
		ProviderID:         2,
		ABIMajor:           2,
		IssuerEpoch:        authority.issuerEpoch,
		FullProviderDigest: MemoryRuntimeV2FullProviderDigest(),
	}, true
}

func (runtime *MemoryAllocatorV2) AllocationSnapshotV2(
	pointer uint64,
	token uint64,
) (MemoryRawAllocationV1, bool) {
	if runtime == nil {
		return MemoryRawAllocationV1{}, false
	}
	runtime.mu.Lock()
	defer runtime.mu.Unlock()
	allocation, ok := runtime.allocations[memoryAllocationIdentityV2{
		pointer: pointer, token: token,
	}]
	if !ok {
		return MemoryRawAllocationV1{}, false
	}
	return allocation.record, true
}

// WithAllocationBytesV2 gives one checked, synchronous view of a live raw
// allocation. The callback runs while the allocator record is pinned by the
// runtime lock. Callers must not retain the slice or call MemoryAllocatorV2
// again from the callback.
func (runtime *MemoryAllocatorV2) WithAllocationBytesV2(
	pointer uint64,
	token uint64,
	expectedDomain uint64,
	expectedAuthority uint64,
	requested uint64,
	use func([]byte) error,
) (MemoryRuntimeV2StatusCode, error) {
	if runtime == nil || use == nil || requested == 0 {
		return MemoryRuntimeV2StatusInvalidArgument, nil
	}
	runtime.mu.Lock()
	defer runtime.mu.Unlock()
	if status := runtime.lifecycleStatusLocked(); status != MemoryRuntimeV2StatusOK {
		return status, nil
	}
	domain, status := runtime.resolveActiveBindingLocked(MemoryDomainBindingV1{
		DomainHandle:       expectedDomain,
		AllocatorAuthority: expectedAuthority,
	})
	if status != MemoryRuntimeV2StatusOK {
		return status, &MemoryRuntimeV2FatalError{Code: "MEMRT2007"}
	}
	if status = runtime.acquireDomainOperationLocked(domain); status != MemoryRuntimeV2StatusOK {
		return status, nil
	}
	defer runtime.releaseDomainOperationLocked(domain)
	allocation, status, err := runtime.resolveAllocationForDropLocked(
		pointer, token, expectedDomain, expectedAuthority,
	)
	if err != nil || status != MemoryRuntimeV2StatusOK {
		return status, err
	}
	if allocation.state != memoryAllocationLiveV2 || allocation.requested != requested ||
		len(allocation.storage) == 0 {
		return MemoryRuntimeV2StatusDomainMismatch,
			&MemoryRuntimeV2FatalError{Code: "MEMRT2006"}
	}
	base := uint64(uintptr(unsafe.Pointer(&allocation.storage[0])))
	if pointer < base || pointer-base > uint64(len(allocation.storage)) ||
		requested > uint64(len(allocation.storage))-(pointer-base) {
		return MemoryRuntimeV2StatusDomainMismatch,
			&MemoryRuntimeV2FatalError{Code: "MEMRT2008"}
	}
	offset := int(pointer - base)
	if err := use(allocation.storage[offset : offset+int(requested)]); err != nil {
		return MemoryRuntimeV2StatusInvalidArgument, err
	}
	return MemoryRuntimeV2StatusOK, nil
}

func (runtime *MemoryAllocatorV2) resolveAnyBindingLocked(
	binding MemoryDomainBindingV1,
) (*memoryDomainSlotRuntimeV2, MemoryRuntimeV2StatusCode) {
	if !memoryDomainBindingNonzero(binding) {
		return nil, MemoryRuntimeV2StatusInvalidArgument
	}
	domainGeneration, domainIndex, err := UnpackMemoryDomainHandleV2(binding.DomainHandle)
	if err != nil {
		return nil, MemoryRuntimeV2StatusInvalidArgument
	}
	authorityGeneration, authorityIndex, err := UnpackMemoryDomainHandleV2(
		binding.AllocatorAuthority,
	)
	if err != nil {
		return nil, MemoryRuntimeV2StatusInvalidArgument
	}
	if domainIndex != authorityIndex {
		return nil, MemoryRuntimeV2StatusDomainMismatch
	}
	domain := runtime.domains[domainIndex-1]
	authority := runtime.authorities[authorityIndex-1]
	if domain == nil || authority == nil {
		return nil, MemoryRuntimeV2StatusStaleHandle
	}
	domainMatches := domain.generation == domainGeneration &&
		domain.binding.DomainHandle == binding.DomainHandle
	authorityMatches := authority.generation == authorityGeneration
	if domainMatches != authorityMatches {
		return nil, MemoryRuntimeV2StatusDomainMismatch
	}
	if !domainMatches {
		return nil, MemoryRuntimeV2StatusStaleHandle
	}
	if authority.domainHandle != binding.DomainHandle ||
		domain.binding.AllocatorAuthority != binding.AllocatorAuthority {
		return nil, MemoryRuntimeV2StatusDomainMismatch
	}
	return domain, MemoryRuntimeV2StatusOK
}

func (runtime *MemoryAllocatorV2) resolveActiveBindingLocked(
	binding MemoryDomainBindingV1,
) (*memoryDomainSlotRuntimeV2, MemoryRuntimeV2StatusCode) {
	domain, status := runtime.resolveAnyBindingLocked(binding)
	if status != MemoryRuntimeV2StatusOK {
		return nil, status
	}
	authority := runtime.authorities[domain.ordinal]
	if domain.state == MemoryDomainClosedStateV2 ||
		domain.state == MemoryDomainRetiredStateV2 {
		return nil, MemoryRuntimeV2StatusDomainClosed
	}
	if domain.state != MemoryDomainOpenStateV2 ||
		authority.state != MemoryAllocatorAuthorityActiveV1 {
		return nil, MemoryRuntimeV2StatusBusy
	}
	return domain, MemoryRuntimeV2StatusOK
}

func (runtime *MemoryAllocatorV2) resolveDropBindingLocked(
	binding MemoryDomainBindingV1,
) (*memoryDomainSlotRuntimeV2, MemoryRuntimeV2StatusCode) {
	domain, status := runtime.resolveAnyBindingLocked(binding)
	if status != MemoryRuntimeV2StatusOK {
		return nil, status
	}
	authority := runtime.authorities[domain.ordinal]
	if (domain.state != MemoryDomainOpenStateV2 &&
		domain.state != MemoryDomainClosingStateV2) ||
		authority.state != MemoryAllocatorAuthorityActiveV1 {
		return nil, MemoryRuntimeV2StatusDomainClosed
	}
	return domain, MemoryRuntimeV2StatusOK
}

func (runtime *MemoryAllocatorV2) resolveCloseBindingLocked(
	binding MemoryDomainBindingV1,
) (*memoryDomainSlotRuntimeV2, MemoryRuntimeV2StatusCode) {
	domain, status := runtime.resolveAnyBindingLocked(binding)
	if status != MemoryRuntimeV2StatusOK {
		return nil, status
	}
	if domain.state != MemoryDomainOpenStateV2 &&
		domain.state != MemoryDomainClosingStateV2 {
		return nil, MemoryRuntimeV2StatusDomainClosed
	}
	return domain, MemoryRuntimeV2StatusOK
}

func (runtime *MemoryAllocatorV2) resolveParentForChildCloseLocked(
	binding MemoryDomainBindingV1,
) (*memoryDomainSlotRuntimeV2, MemoryRuntimeV2StatusCode) {
	domain, status := runtime.resolveAnyBindingLocked(binding)
	if status != MemoryRuntimeV2StatusOK {
		return nil, status
	}
	authority := runtime.authorities[domain.ordinal]
	if (domain.state != MemoryDomainOpenStateV2 &&
		domain.state != MemoryDomainClosingStateV2) ||
		authority.state != MemoryAllocatorAuthorityActiveV1 {
		return nil, MemoryRuntimeV2StatusDomainClosed
	}
	return domain, MemoryRuntimeV2StatusOK
}

func (runtime *MemoryAllocatorV2) validateOwnerParentLocked(
	parent *memoryDomainSlotRuntimeV2,
	owner MemoryTypedOwnerSnapshotV2,
) MemoryRuntimeV2StatusCode {
	if parent == nil || parent.state != MemoryDomainOpenStateV2 {
		return MemoryRuntimeV2StatusDomainClosed
	}
	if owner.Owner.Kind == MemoryDomainOwnerRequestV2 {
		switch owner.Parent.Kind {
		case MemoryDomainOwnerProcessV2:
			if owner.Parent != (MemoryDomainOwnerIdentityV1{
				Kind: MemoryDomainOwnerProcessV2, Handle: 1, Generation: 1,
			}) || parent.kind != MemoryDomainProcessV2 ||
				parent.binding != (MemoryDomainBindingV1{
					DomainHandle:       MemoryProcessRootDomainHandleV2,
					AllocatorAuthority: MemoryProcessRootAllocatorAuthorityV1,
				}) {
				return MemoryRuntimeV2StatusDomainMismatch
			}
		case MemoryDomainOwnerRuntimeV2:
			if parent.kind != MemoryDomainProcessV2 ||
				parent.binding != (MemoryDomainBindingV1{
					DomainHandle:       MemoryProcessRootDomainHandleV2,
					AllocatorAuthority: MemoryProcessRootAllocatorAuthorityV1,
				}) {
				return MemoryRuntimeV2StatusDomainMismatch
			}
			arena, bound := runtime.ownerArenas[MemoryTypedOwnerResolverRuntimeV2]
			entry, entryOK := runtime.typedOwnerDirectory.EntrySnapshotV2(
				MemoryTypedOwnerResolverRuntimeV2,
			)
			if !bound || !entryOK ||
				entry.State != MemoryTypedOwnerDirectoryEntryActiveV2 ||
				entry.Descriptor.ArenaBase != arena.arenaBase ||
				entry.Descriptor.ArenaGeneration != arena.descriptor.ArenaGeneration {
				return MemoryRuntimeV2StatusStaleHandle
			}
			runtimeOwner, ok := arena.OwnerSnapshotV2(owner.Parent)
			if !ok || runtimeOwner.State != MemoryTypedOwnerActiveV2 ||
				!memoryDomainBindingNonzero(runtimeOwner.Binding) {
				return MemoryRuntimeV2StatusStaleHandle
			}
			runtimeDomain, status := runtime.resolveActiveBindingLocked(
				runtimeOwner.Binding,
			)
			if status != MemoryRuntimeV2StatusOK ||
				runtimeDomain.kind != MemoryDomainExternalV2 ||
				runtimeDomain.owner != owner.Parent {
				return MemoryRuntimeV2StatusDomainMismatch
			}
		case MemoryDomainOwnerTaskV2, MemoryDomainOwnerActorV2:
			if parent.owner != owner.Parent {
				return MemoryRuntimeV2StatusDomainMismatch
			}
		default:
			return MemoryRuntimeV2StatusInvalidArgument
		}
		return MemoryRuntimeV2StatusOK
	}
	if owner.Parent.Kind != MemoryDomainOwnerProcessV2 ||
		owner.Parent.Handle != 1 || owner.Parent.Generation != 1 ||
		parent.binding.DomainHandle != MemoryProcessRootDomainHandleV2 ||
		parent.binding.AllocatorAuthority != MemoryProcessRootAllocatorAuthorityV1 {
		return MemoryRuntimeV2StatusDomainMismatch
	}
	return MemoryRuntimeV2StatusOK
}

func (runtime *MemoryAllocatorV2) lifecycleStatusLocked() MemoryRuntimeV2StatusCode {
	switch runtime.lifecycle {
	case memoryAllocatorV2Unclaimed:
		return MemoryRuntimeV2StatusNotInitialized
	case memoryAllocatorV2Active:
		return MemoryRuntimeV2StatusOK
	default:
		return MemoryRuntimeV2StatusShutDown
	}
}

func memoryDomainSnapshotV2(domain *memoryDomainSlotRuntimeV2) MemoryDomainSnapshotV2 {
	return MemoryDomainSnapshotV2{
		State:                domain.state,
		Binding:              domain.binding,
		Parent:               domain.parent,
		Kind:                 domain.kind,
		Owner:                domain.owner,
		BudgetBytes:          domain.budget,
		OperationPins:        domain.operationPins,
		TransferLocked:       domain.transferLocked,
		LiveBlocks:           domain.liveBlocks,
		LiveLogicalBytes:     domain.liveLogical,
		RemotePending:        domain.remotePending,
		ChildCount:           domain.childCount,
		RequestedBytes:       domain.requestedBytes,
		UsableBytes:          domain.usableBytes,
		PeakLiveLogicalBytes: domain.peakLiveLogicalBytes,
	}
}

func memoryDomainBindingNonzero(binding MemoryDomainBindingV1) bool {
	return binding.DomainHandle != 0 && binding.AllocatorAuthority != 0
}

func memoryTypedOwnerClassForKind(
	kind MemoryDomainOwnerKindV2,
) (MemoryTypedOwnerResolverClassV2, bool) {
	switch kind {
	case MemoryDomainOwnerTaskV2, MemoryDomainOwnerActorV2:
		return MemoryTypedOwnerResolverActorTaskV2, true
	case MemoryDomainOwnerRequestV2:
		return MemoryTypedOwnerResolverRequestV2, true
	case MemoryDomainOwnerIslandV2:
		return MemoryTypedOwnerResolverIslandV2, true
	case MemoryDomainOwnerRuntimeV2:
		return MemoryTypedOwnerResolverRuntimeV2, true
	case MemoryDomainOwnerSurfaceRenderV2:
		return MemoryTypedOwnerResolverSurfaceRenderV2, true
	case MemoryDomainOwnerSurfaceTextV2:
		return MemoryTypedOwnerResolverSurfaceTextV2, true
	default:
		return MemoryTypedOwnerResolverInvalidV2, false
	}
}

func memoryDomainKindOwnerPairV2(
	kind MemoryDomainKindV2,
	ownerKind MemoryDomainOwnerKindV2,
) bool {
	switch kind {
	case MemoryDomainTaskV2:
		return ownerKind == MemoryDomainOwnerTaskV2
	case MemoryDomainActorV2:
		return ownerKind == MemoryDomainOwnerActorV2
	case MemoryDomainIslandV2:
		return ownerKind == MemoryDomainOwnerIslandV2
	case MemoryDomainRequestV2:
		return ownerKind == MemoryDomainOwnerRequestV2
	case MemoryDomainExternalV2:
		return ownerKind == MemoryDomainOwnerRuntimeV2
	case MemoryDomainSurfaceRenderV2:
		return ownerKind == MemoryDomainOwnerSurfaceRenderV2
	case MemoryDomainSurfaceTextV2:
		return ownerKind == MemoryDomainOwnerSurfaceTextV2
	default:
		return false
	}
}

func memoryExpectedOwnerBudgetV2(
	kind MemoryDomainKindV2,
	owner MemoryTypedOwnerSnapshotV2,
) (uint64, bool) {
	switch kind {
	case MemoryDomainTaskV2:
		return MemoryTaskBudgetBytesV2, true
	case MemoryDomainActorV2:
		return MemoryActorBudgetBytesV2, true
	case MemoryDomainRequestV2:
		return MemoryRequestBudgetBytesV2, true
	case MemoryDomainIslandV2:
		return owner.IslandCapacity,
			owner.IslandCapacity <= MemoryIslandCapacityMaxBytesV2
	case MemoryDomainSurfaceRenderV2:
		return MemorySurfaceRenderBudgetBytesV2, true
	case MemoryDomainSurfaceTextV2:
		return MemorySurfaceTextBudgetBytesV2, true
	case MemoryDomainExternalV2:
		switch owner.Owner.Handle {
		case 1:
			return MemoryRuntimeKernelBudgetBytesV2, true
		case 2:
			return MemoryRuntimeSurfaceBudgetBytesV2, true
		case 3:
			return MemoryRuntimeActorBudgetBytesV2, true
		case 4:
			return MemoryRuntimeActorNetworkBudgetBytesV2, true
		case 5:
			return MemoryRuntimeSupervisorFactoryBudgetBytesV2, true
		}
	}
	return 0, false
}
