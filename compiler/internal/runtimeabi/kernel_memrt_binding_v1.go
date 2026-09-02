package runtimeabi

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"fmt"
	"math"
	"sort"
	"sync"
)

const (
	KernelMemrtLifecycleControlGenerationShiftV1 = 16
	KernelMemrtLifecycleControlStateMaskV1       = uint64(0x00ff)
	KernelMemrtLifecycleControlWriterMaskV1      = uint64(0x0300)
	KernelMemrtLifecycleControlReservedMaskV1    = uint64(0xfc00)
	KernelMemrtLifecycleControlGenerationMaskV1  = uint64(0xffff_ffff_ffff_0000)

	MemoryTeardownPlanBytesV5           = 525_376
	MemoryTeardownPlanPageExtentBytesV5 = 528_384
	MemoryTeardownPlanHeaderBytesV5     = 64
	MemoryTeardownPlanEntryBytesV5      = 128
	MemoryTeardownPlanCapacityEntriesV5 = 4_104

	MemrtExternalOwnerTerminalProofBytesV1 = 192
	MemrtTerminalChildReceiptBytesV1       = 128
	RuntimeDomainOwnerSlotBytesV1          = 64
	RuntimeDomainOwnerSlotCountV1          = 5
	KernelCombinedTerminalProofBytesV1     = 192

	KernelMemrtTeardownDeadlineNSV1      = uint64(30_000_000_000)
	KernelMemrtTeardownFailureBudgetV1   = uint32(64)
	KernelMemrtTeardownBatchSuccessMaxV1 = uint32(256)
	KernelMemrtTeardownProductiveMaxV1   = uint32(17)
	MemrtTerminalProofReadOnlySealedV1   = uint32(1)
)

type RuntimeDomainOwnerStateV1 uint32

const (
	RuntimeDomainOwnerFreeV1 RuntimeDomainOwnerStateV1 = iota
	RuntimeDomainOwnerInitializingV1
	RuntimeDomainOwnerActiveV1
	RuntimeDomainOwnerQuiescingV1
	RuntimeDomainOwnerRetiredV1
)

// InitializeRuntimeDomainOwnerFreeRowsV1 establishes the exact five-row
// canonical FREE image in a new zero-filled Runtime owner mapping.
func InitializeRuntimeDomainOwnerFreeRowsV1(arena []byte) error {
	if len(arena) != MemoryTypedOwnerRuntimeMappingBytesV2 || !allZeroV3(arena) {
		return fmt.Errorf("Runtime owner mapping is not a new zero-filled extent")
	}
	for ordinal := uint32(0); ordinal < RuntimeDomainOwnerSlotCountV1; ordinal++ {
		offset := int(ordinal) * RuntimeDomainOwnerSlotBytesV1
		binary.LittleEndian.PutUint32(arena[offset+4:offset+8], ordinal)
	}
	return nil
}

// ValidateRuntimeDomainOwnerFreeRowV1 rejects every noncanonical field in an
// unselected Runtime owner row. FREE rows carry identity only in the ordinal.
func ValidateRuntimeDomainOwnerFreeRowV1(row []byte, ordinal uint32) error {
	if len(row) != RuntimeDomainOwnerSlotBytesV1 ||
		ordinal >= RuntimeDomainOwnerSlotCountV1 ||
		RuntimeDomainOwnerStateV1(binary.LittleEndian.Uint32(row[0:4])) !=
			RuntimeDomainOwnerFreeV1 ||
		binary.LittleEndian.Uint32(row[4:8]) != ordinal ||
		!allZeroV3(row[8:]) {
		return fmt.Errorf("Runtime owner FREE row %d is not canonical", ordinal)
	}
	return nil
}

// KernelCombinedTerminalProofV1 is the exact post-Kernel-shutdown handoff.
// Mapping extents and generations are fixed by the V1 Runtime owner contract.
type KernelCombinedTerminalProofV1 struct {
	RequestBase         uint64
	IslandBase          uint64
	RuntimeBase         uint64
	RequestLayoutDigest [32]byte
	IslandLayoutDigest  [32]byte
	RuntimeLayoutDigest [32]byte
}

func (proof KernelCombinedTerminalProofV1) MarshalBinary() ([]byte, error) {
	type extent struct {
		base  uint64
		bytes uint64
	}
	extents := []extent{
		{proof.RequestBase, MemoryTypedOwnerRequestMappingBytesV2},
		{proof.IslandBase, MemoryTypedOwnerIslandMappingBytesV2},
		{proof.RuntimeBase, MemoryTypedOwnerRuntimeMappingBytesV2},
	}
	if proof.RequestLayoutDigest == ([32]byte{}) ||
		proof.IslandLayoutDigest == ([32]byte{}) ||
		proof.RuntimeLayoutDigest == ([32]byte{}) {
		return nil, fmt.Errorf("Kernel combined terminal proof layout digest is zero")
	}
	for _, item := range extents {
		if item.base == 0 || item.base%4096 != 0 ||
			item.base > math.MaxUint64-item.bytes {
			return nil, fmt.Errorf("Kernel combined terminal proof extent is invalid")
		}
	}
	sort.Slice(extents, func(i, j int) bool { return extents[i].base < extents[j].base })
	for index := 1; index < len(extents); index++ {
		if extents[index-1].base+extents[index-1].bytes > extents[index].base {
			return nil, fmt.Errorf("Kernel combined terminal proof extents overlap")
		}
	}

	wire := make([]byte, KernelCombinedTerminalProofBytesV1)
	binary.LittleEndian.PutUint32(wire[0:4], 1)
	binary.LittleEndian.PutUint32(wire[4:8], KernelCombinedTerminalProofBytesV1)
	binary.LittleEndian.PutUint64(wire[8:16], 0x0e)
	binary.LittleEndian.PutUint64(wire[16:24], 0x1c)
	for _, item := range []struct {
		offset int
		base   uint64
		bytes  uint64
	}{
		{24, proof.RequestBase, MemoryTypedOwnerRequestMappingBytesV2},
		{48, proof.IslandBase, MemoryTypedOwnerIslandMappingBytesV2},
		{72, proof.RuntimeBase, MemoryTypedOwnerRuntimeMappingBytesV2},
	} {
		binary.LittleEndian.PutUint64(wire[item.offset:item.offset+8], item.base)
		binary.LittleEndian.PutUint64(wire[item.offset+8:item.offset+16], item.bytes)
		binary.LittleEndian.PutUint64(wire[item.offset+16:item.offset+24], 1)
	}
	copy(wire[96:128], proof.RequestLayoutDigest[:])
	copy(wire[128:160], proof.IslandLayoutDigest[:])
	copy(wire[160:192], proof.RuntimeLayoutDigest[:])
	return wire, nil
}

func (proof KernelCombinedTerminalProofV1) DigestV1() ([32]byte, error) {
	wire, err := proof.MarshalBinary()
	if err != nil {
		return [32]byte{}, err
	}
	return sha256.Sum256(wire), nil
}

func ValidateKernelCombinedTerminalProofV1(
	wire []byte,
	proof KernelCombinedTerminalProofV1,
) error {
	if len(wire) != KernelCombinedTerminalProofBytesV1 {
		return fmt.Errorf("Kernel combined terminal proof has %d bytes", len(wire))
	}
	canonical, err := proof.MarshalBinary()
	if err != nil {
		return err
	}
	if !bytes.Equal(wire, canonical) {
		return fmt.Errorf("Kernel combined terminal proof is not canonical")
	}
	return nil
}

type KernelMemrtLifecycleProfileV1 uint8

const (
	KernelMemrtLifecycleStandaloneV1 KernelMemrtLifecycleProfileV1 = iota + 1
	KernelMemrtLifecycleKernelCombinedV1
)

type KernelMemrtLifecycleStateV1 uint8

const (
	KernelMemrtLifecycleUnclaimedV1 KernelMemrtLifecycleStateV1 = iota
	KernelMemrtLifecycleClaimingV1
	KernelMemrtLifecycleMemrtInitializingV1
	KernelMemrtLifecycleActiveV1
	KernelMemrtLifecycleQuiescingV1
	KernelMemrtLifecycleFreezingV1
	KernelMemrtLifecycleFrozenV1
	KernelMemrtLifecycleMemrtTeardownV1
	KernelMemrtLifecycleRootCommitV1
	KernelMemrtLifecycleRootGoneV1
	KernelMemrtLifecycleExternalTeardownV1
	KernelMemrtLifecycleEvidenceV1
	KernelMemrtLifecycleSealedV1
	KernelMemrtLifecycleInitAbortedV1
)

type KernelMemrtLifecycleWriterV1 uint8

const (
	KernelMemrtLifecycleNoWriterV1 KernelMemrtLifecycleWriterV1 = iota
	KernelMemrtLifecycleCoordinatorWriterV1
	KernelMemrtLifecycleMemrtWriterV1
	KernelMemrtLifecycleEvidenceWriterV1
)

type KernelMemrtLifecycleSnapshotV1 struct {
	Profile          KernelMemrtLifecycleProfileV1
	State            KernelMemrtLifecycleStateV1
	Writer           KernelMemrtLifecycleWriterV1
	Generation       uint64
	RootGeneration   uint64
	MainTID          uint32
	KernelMainHandle uint64
	LastStatus       MemoryRuntimeV2StatusCode
}

type KernelMemrtLifecycleCapsuleV1 struct {
	mu sync.Mutex

	profile          KernelMemrtLifecycleProfileV1
	state            KernelMemrtLifecycleStateV1
	writer           KernelMemrtLifecycleWriterV1
	generation       uint64
	rootGeneration   uint64
	mainTID          uint32
	kernelMainHandle uint64
	lastStatus       MemoryRuntimeV2StatusCode
}

type KernelMemrtWorkerBindingV1 struct {
	PhysicalID     uint64
	PriorFS        uint64
	TLSBase        uint64
	WorkerLocal    uint64
	TLSWorkerLocal uint64
	R15            uint64
	WorkerSelf     uint64
	MemrtAttached  bool
	Auxiliary      bool
}

func CaptureKernelMemrtMainFSV1(
	archGetFS func() (uint64, error),
) (uint64, error) {
	if archGetFS == nil {
		return 0, fmt.Errorf("ARCH_GET_FS capture function is nil")
	}
	value, err := archGetFS()
	if err != nil {
		return 0, fmt.Errorf("ARCH_GET_FS: %w", err)
	}
	return value, nil
}

func ValidateKernelMemrtWorkerBindingV1(binding KernelMemrtWorkerBindingV1) error {
	if binding.Auxiliary {
		if binding.PhysicalID != 0 || binding.PriorFS != 0 || binding.TLSBase != 0 ||
			binding.WorkerLocal != 0 || binding.TLSWorkerLocal != 0 || binding.R15 != 0 ||
			binding.WorkerSelf != 0 || binding.MemrtAttached {
			return fmt.Errorf("auxiliary thread has a memrt or WorkerLocal identity")
		}
		return nil
	}
	if binding.PhysicalID == 0 || binding.TLSBase == 0 ||
		binding.TLSBase%512 != 0 || binding.WorkerLocal == 0 ||
		binding.WorkerLocal%64 != 0 || !binding.MemrtAttached {
		return fmt.Errorf("CPU worker binding identity is incomplete")
	}
	if binding.TLSWorkerLocal != binding.WorkerLocal ||
		binding.R15 != binding.WorkerLocal || binding.WorkerSelf != binding.WorkerLocal {
		return fmt.Errorf("CPU worker does not satisfy fs:32 == r15 == WorkerLocal.self")
	}
	return nil
}

func ValidKernelMemrtLifecycleTupleV1(
	state KernelMemrtLifecycleStateV1,
	writer KernelMemrtLifecycleWriterV1,
	generation uint64,
) bool {
	if state > KernelMemrtLifecycleInitAbortedV1 ||
		writer > KernelMemrtLifecycleEvidenceWriterV1 {
		return false
	}
	if state == KernelMemrtLifecycleUnclaimedV1 {
		return writer == KernelMemrtLifecycleNoWriterV1 && generation == 0
	}
	if generation != 1 {
		return false
	}
	want := [...]KernelMemrtLifecycleWriterV1{
		KernelMemrtLifecycleNoWriterV1,
		KernelMemrtLifecycleCoordinatorWriterV1,
		KernelMemrtLifecycleMemrtWriterV1,
		KernelMemrtLifecycleNoWriterV1,
		KernelMemrtLifecycleCoordinatorWriterV1,
		KernelMemrtLifecycleCoordinatorWriterV1,
		KernelMemrtLifecycleCoordinatorWriterV1,
		KernelMemrtLifecycleMemrtWriterV1,
		KernelMemrtLifecycleMemrtWriterV1,
		KernelMemrtLifecycleCoordinatorWriterV1,
		KernelMemrtLifecycleCoordinatorWriterV1,
		KernelMemrtLifecycleEvidenceWriterV1,
		KernelMemrtLifecycleNoWriterV1,
		KernelMemrtLifecycleNoWriterV1,
	}
	return writer == want[state]
}

func EncodeKernelMemrtLifecycleControlV1(
	state KernelMemrtLifecycleStateV1,
	writer KernelMemrtLifecycleWriterV1,
	generation uint64,
) (uint64, bool) {
	if !ValidKernelMemrtLifecycleTupleV1(state, writer, generation) ||
		generation > math.MaxUint64>>KernelMemrtLifecycleControlGenerationShiftV1 {
		return 0, false
	}
	return uint64(state) | uint64(writer)<<8 |
		generation<<KernelMemrtLifecycleControlGenerationShiftV1, true
}

func DecodeKernelMemrtLifecycleControlV1(
	word uint64,
) (KernelMemrtLifecycleStateV1, KernelMemrtLifecycleWriterV1, uint64, bool) {
	if word&KernelMemrtLifecycleControlReservedMaskV1 != 0 {
		return 0, 0, 0, false
	}
	state := KernelMemrtLifecycleStateV1(word & KernelMemrtLifecycleControlStateMaskV1)
	writer := KernelMemrtLifecycleWriterV1(
		(word & KernelMemrtLifecycleControlWriterMaskV1) >> 8,
	)
	generation := (word & KernelMemrtLifecycleControlGenerationMaskV1) >>
		KernelMemrtLifecycleControlGenerationShiftV1
	if !ValidKernelMemrtLifecycleTupleV1(state, writer, generation) {
		return 0, 0, 0, false
	}
	return state, writer, generation, true
}

func NewKernelMemrtLifecycleCapsuleV1(
	profile KernelMemrtLifecycleProfileV1,
	mainTID uint32,
	kernelMainHandle uint64,
) (*KernelMemrtLifecycleCapsuleV1, error) {
	if mainTID == 0 || (profile != KernelMemrtLifecycleStandaloneV1 &&
		profile != KernelMemrtLifecycleKernelCombinedV1) {
		return nil, fmt.Errorf("kernel memrt lifecycle identity is invalid")
	}
	if (profile == KernelMemrtLifecycleStandaloneV1 && kernelMainHandle != 0) ||
		(profile == KernelMemrtLifecycleKernelCombinedV1 && kernelMainHandle == 0) {
		return nil, fmt.Errorf("kernel memrt lifecycle profile identity is inconsistent")
	}
	return &KernelMemrtLifecycleCapsuleV1{
		profile: profile, state: KernelMemrtLifecycleUnclaimedV1,
		writer: KernelMemrtLifecycleNoWriterV1, mainTID: mainTID,
		kernelMainHandle: kernelMainHandle,
	}, nil
}

func (capsule *KernelMemrtLifecycleCapsuleV1) BeginStandaloneInitV1() error {
	if capsule == nil {
		return fmt.Errorf("kernel memrt lifecycle capsule is nil")
	}
	capsule.mu.Lock()
	defer capsule.mu.Unlock()
	if capsule.profile != KernelMemrtLifecycleStandaloneV1 {
		return fmt.Errorf("combined lifecycle cannot use standalone claim")
	}
	return capsule.claimLockedV1()
}

func (capsule *KernelMemrtLifecycleCapsuleV1) BeginCombinedInitV1() error {
	if capsule == nil {
		return fmt.Errorf("kernel memrt lifecycle capsule is nil")
	}
	capsule.mu.Lock()
	defer capsule.mu.Unlock()
	if capsule.profile != KernelMemrtLifecycleKernelCombinedV1 {
		return fmt.Errorf("standalone lifecycle cannot use combined claim")
	}
	return capsule.claimLockedV1()
}

func (capsule *KernelMemrtLifecycleCapsuleV1) claimLockedV1() error {
	if capsule.state != KernelMemrtLifecycleUnclaimedV1 || capsule.generation != 0 ||
		capsule.rootGeneration != 0 {
		return fmt.Errorf("kernel memrt lifecycle claim is not unique")
	}
	capsule.state = KernelMemrtLifecycleClaimingV1
	capsule.writer = KernelMemrtLifecycleCoordinatorWriterV1
	capsule.generation = 1
	capsule.rootGeneration = 1
	return nil
}

func (capsule *KernelMemrtLifecycleCapsuleV1) HandoffInitToMemrtV1() error {
	return capsule.transitionV1(
		KernelMemrtLifecycleClaimingV1,
		KernelMemrtLifecycleCoordinatorWriterV1,
		KernelMemrtLifecycleMemrtInitializingV1,
		KernelMemrtLifecycleMemrtWriterV1,
	)
}

func (capsule *KernelMemrtLifecycleCapsuleV1) CompleteInitV1() error {
	return capsule.transitionV1(
		KernelMemrtLifecycleMemrtInitializingV1,
		KernelMemrtLifecycleMemrtWriterV1,
		KernelMemrtLifecycleActiveV1,
		KernelMemrtLifecycleNoWriterV1,
	)
}

func (capsule *KernelMemrtLifecycleCapsuleV1) ReturnInitFailureV1(
	status MemoryRuntimeV2StatusCode,
) error {
	if capsule == nil || status == MemoryRuntimeV2StatusOK {
		return fmt.Errorf("kernel memrt init failure status is invalid")
	}
	capsule.mu.Lock()
	defer capsule.mu.Unlock()
	if capsule.state != KernelMemrtLifecycleMemrtInitializingV1 ||
		capsule.writer != KernelMemrtLifecycleMemrtWriterV1 {
		return fmt.Errorf("kernel memrt init failure handback is out of order")
	}
	capsule.state = KernelMemrtLifecycleClaimingV1
	capsule.writer = KernelMemrtLifecycleCoordinatorWriterV1
	capsule.lastStatus = status
	return nil
}

func (capsule *KernelMemrtLifecycleCapsuleV1) PublishInitAbortedV1(
	status MemoryRuntimeV2StatusCode,
) error {
	if capsule == nil || status == MemoryRuntimeV2StatusOK {
		return fmt.Errorf("kernel memrt INIT_ABORTED status is invalid")
	}
	capsule.mu.Lock()
	defer capsule.mu.Unlock()
	if capsule.state != KernelMemrtLifecycleClaimingV1 ||
		capsule.writer != KernelMemrtLifecycleCoordinatorWriterV1 ||
		capsule.lastStatus != status {
		return fmt.Errorf("kernel memrt INIT_ABORTED publication is out of order")
	}
	capsule.state = KernelMemrtLifecycleInitAbortedV1
	capsule.writer = KernelMemrtLifecycleNoWriterV1
	return nil
}

func (capsule *KernelMemrtLifecycleCapsuleV1) BeginQuiesceV1() error {
	return capsule.transitionV1(
		KernelMemrtLifecycleActiveV1, KernelMemrtLifecycleNoWriterV1,
		KernelMemrtLifecycleQuiescingV1, KernelMemrtLifecycleCoordinatorWriterV1,
	)
}

func (capsule *KernelMemrtLifecycleCapsuleV1) BeginFreezeV1() error {
	return capsule.transitionV1(
		KernelMemrtLifecycleQuiescingV1, KernelMemrtLifecycleCoordinatorWriterV1,
		KernelMemrtLifecycleFreezingV1, KernelMemrtLifecycleCoordinatorWriterV1,
	)
}

func (capsule *KernelMemrtLifecycleCapsuleV1) PublishFrozenV1() error {
	return capsule.transitionV1(
		KernelMemrtLifecycleFreezingV1, KernelMemrtLifecycleCoordinatorWriterV1,
		KernelMemrtLifecycleFrozenV1, KernelMemrtLifecycleCoordinatorWriterV1,
	)
}

func (capsule *KernelMemrtLifecycleCapsuleV1) BeginMemrtTeardownV1() error {
	return capsule.transitionV1(
		KernelMemrtLifecycleFrozenV1, KernelMemrtLifecycleCoordinatorWriterV1,
		KernelMemrtLifecycleMemrtTeardownV1, KernelMemrtLifecycleMemrtWriterV1,
	)
}

func (capsule *KernelMemrtLifecycleCapsuleV1) PublishRootCommitV1() error {
	return capsule.transitionV1(
		KernelMemrtLifecycleMemrtTeardownV1, KernelMemrtLifecycleMemrtWriterV1,
		KernelMemrtLifecycleRootCommitV1, KernelMemrtLifecycleMemrtWriterV1,
	)
}

func (capsule *KernelMemrtLifecycleCapsuleV1) PublishRootGoneV1() error {
	return capsule.transitionV1(
		KernelMemrtLifecycleRootCommitV1, KernelMemrtLifecycleMemrtWriterV1,
		KernelMemrtLifecycleRootGoneV1, KernelMemrtLifecycleCoordinatorWriterV1,
	)
}

func (capsule *KernelMemrtLifecycleCapsuleV1) BeginExternalTeardownV1() error {
	return capsule.transitionV1(
		KernelMemrtLifecycleRootGoneV1, KernelMemrtLifecycleCoordinatorWriterV1,
		KernelMemrtLifecycleExternalTeardownV1, KernelMemrtLifecycleCoordinatorWriterV1,
	)
}

func (capsule *KernelMemrtLifecycleCapsuleV1) BeginEvidenceV1() error {
	return capsule.transitionV1(
		KernelMemrtLifecycleExternalTeardownV1, KernelMemrtLifecycleCoordinatorWriterV1,
		KernelMemrtLifecycleEvidenceV1, KernelMemrtLifecycleEvidenceWriterV1,
	)
}

func (capsule *KernelMemrtLifecycleCapsuleV1) SealV1() error {
	return capsule.transitionV1(
		KernelMemrtLifecycleEvidenceV1, KernelMemrtLifecycleEvidenceWriterV1,
		KernelMemrtLifecycleSealedV1, KernelMemrtLifecycleNoWriterV1,
	)
}

func (capsule *KernelMemrtLifecycleCapsuleV1) transitionV1(
	fromState KernelMemrtLifecycleStateV1,
	fromWriter KernelMemrtLifecycleWriterV1,
	toState KernelMemrtLifecycleStateV1,
	toWriter KernelMemrtLifecycleWriterV1,
) error {
	if capsule == nil {
		return fmt.Errorf("kernel memrt lifecycle capsule is nil")
	}
	capsule.mu.Lock()
	defer capsule.mu.Unlock()
	if capsule.state != fromState || capsule.writer != fromWriter ||
		capsule.generation != 1 || capsule.rootGeneration != 1 ||
		!ValidKernelMemrtLifecycleTupleV1(toState, toWriter, 1) {
		return fmt.Errorf("kernel memrt lifecycle transition %d/%d -> %d/%d is invalid",
			capsule.state, capsule.writer, toState, toWriter)
	}
	capsule.state = toState
	capsule.writer = toWriter
	return nil
}

func (capsule *KernelMemrtLifecycleCapsuleV1) SnapshotV1() KernelMemrtLifecycleSnapshotV1 {
	if capsule == nil {
		return KernelMemrtLifecycleSnapshotV1{}
	}
	capsule.mu.Lock()
	defer capsule.mu.Unlock()
	return KernelMemrtLifecycleSnapshotV1{
		Profile: capsule.profile, State: capsule.state, Writer: capsule.writer,
		Generation: capsule.generation, RootGeneration: capsule.rootGeneration,
		MainTID: capsule.mainTID, KernelMainHandle: capsule.kernelMainHandle,
		LastStatus: capsule.lastStatus,
	}
}

type MemrtTeardownStageV1 uint32

const (
	MemrtTeardownStageRetainedIslandV1 MemrtTeardownStageV1 = iota
	MemrtTeardownStageAllocatorAuthorityV1
	MemrtTeardownStageRemoteArenaV1
	MemrtTeardownStageWorkerArenaV1
	MemrtTeardownStageDomainArenaV1
	MemrtTeardownStagePageMapArenaV1
	MemrtTeardownStageDirectMetadataV1
	MemrtTeardownStageSpanBlockV1
	MemrtTeardownStageRootV1
)

type MemrtTeardownSourceKindV1 uint32

const (
	MemrtTeardownSourceRetainedIslandV1 MemrtTeardownSourceKindV1 = iota + 1
	MemrtTeardownSourceAllocatorAuthorityV1
	MemrtTeardownSourceRemoteArenaV1
	MemrtTeardownSourceWorkerArenaV1
	MemrtTeardownSourceDomainArenaV1
	MemrtTeardownSourcePageMapArenaV1
	MemrtTeardownSourceDirectMetadataV1
	MemrtTeardownSourceSpanBlockV1
	MemrtTeardownSourceRootV1
)

type MemrtTeardownEntryIdentityV1 struct {
	Stage                MemrtTeardownStageV1
	Ordinal              uint32
	Base                 uint64
	Length               uint64
	Generation           uint64
	SourceKind           MemrtTeardownSourceKindV1
	ConfigurationDigest  [32]byte
	SourceContractDigest [32]byte
	SourceIdentity0      uint64
	SourceIdentity1      uint64
}

type MemoryTeardownPlanV5 struct {
	rootGeneration      uint64
	lifecycleGeneration uint64
	configuration       [32]byte
	serializedBytes     uint32
	entries             []MemrtTeardownEntryIdentityV1
	wire                []byte
}

func BuildMemoryTeardownPlanV5(
	rootGeneration uint64,
	lifecycleGeneration uint64,
	configuration [32]byte,
	entries []MemrtTeardownEntryIdentityV1,
) (*MemoryTeardownPlanV5, error) {
	if err := validateMemoryTeardownPlanEntriesV5(
		rootGeneration,
		lifecycleGeneration,
		configuration,
		entries,
	); err != nil {
		return nil, err
	}
	serialized := MemoryTeardownPlanHeaderBytesV5 +
		len(entries)*MemoryTeardownPlanEntryBytesV5
	wire := make([]byte, MemoryTeardownPlanBytesV5)
	binary.LittleEndian.PutUint32(wire[0:4], 5)
	binary.LittleEndian.PutUint32(wire[4:8], MemoryTeardownPlanBytesV5)
	binary.LittleEndian.PutUint32(wire[8:12], uint32(len(entries)))
	binary.LittleEndian.PutUint32(wire[12:16], uint32(serialized))
	binary.LittleEndian.PutUint64(wire[16:24], rootGeneration)
	binary.LittleEndian.PutUint64(wire[24:32], lifecycleGeneration)
	copy(wire[32:64], configuration[:])
	for index, entry := range entries {
		offset := MemoryTeardownPlanHeaderBytesV5 + index*MemoryTeardownPlanEntryBytesV5
		marshalMemrtTeardownEntryIdentityV1(
			wire[offset:offset+MemoryTeardownPlanEntryBytesV5],
			entry,
		)
	}
	return &MemoryTeardownPlanV5{
		rootGeneration: rootGeneration, lifecycleGeneration: lifecycleGeneration,
		configuration: configuration, serializedBytes: uint32(serialized),
		entries: append([]MemrtTeardownEntryIdentityV1(nil), entries...), wire: wire,
	}, nil
}

func (plan *MemoryTeardownPlanV5) BytesV1() []byte {
	if plan == nil {
		return nil
	}
	return append([]byte(nil), plan.wire...)
}

func (plan *MemoryTeardownPlanV5) EntriesV1() []MemrtTeardownEntryIdentityV1 {
	if plan == nil {
		return nil
	}
	return append([]MemrtTeardownEntryIdentityV1(nil), plan.entries...)
}

func (plan *MemoryTeardownPlanV5) EntryCountV1() int {
	if plan == nil {
		return 0
	}
	return len(plan.entries)
}

func (plan *MemoryTeardownPlanV5) SerializedBytesV1() int {
	if plan == nil {
		return 0
	}
	return int(plan.serializedBytes)
}

func (plan *MemoryTeardownPlanV5) DigestV1() [32]byte {
	if plan == nil {
		return [32]byte{}
	}
	return sha256.Sum256(plan.wire)
}

func ValidateMemoryTeardownPlanV5(wire []byte, configuration [32]byte) error {
	if len(wire) != MemoryTeardownPlanBytesV5 ||
		binary.LittleEndian.Uint32(wire[0:4]) != 5 ||
		binary.LittleEndian.Uint32(wire[4:8]) != MemoryTeardownPlanBytesV5 {
		return fmt.Errorf("MemoryTeardownPlanV5 header is invalid")
	}
	entryCount := binary.LittleEndian.Uint32(wire[8:12])
	if entryCount < 2 || entryCount > MemoryTeardownPlanCapacityEntriesV5 {
		return fmt.Errorf("MemoryTeardownPlanV5 entry count is invalid")
	}
	serialized := MemoryTeardownPlanHeaderBytesV5 +
		int(entryCount)*MemoryTeardownPlanEntryBytesV5
	if binary.LittleEndian.Uint32(wire[12:16]) != uint32(serialized) ||
		!bytes.Equal(wire[32:64], configuration[:]) || !allZeroV3(wire[serialized:]) {
		return fmt.Errorf("MemoryTeardownPlanV5 serialized extent is invalid")
	}
	entries := make([]MemrtTeardownEntryIdentityV1, entryCount)
	for index := range entries {
		offset := MemoryTeardownPlanHeaderBytesV5 + index*MemoryTeardownPlanEntryBytesV5
		entry, err := unmarshalMemrtTeardownEntryIdentityV1(
			wire[offset : offset+MemoryTeardownPlanEntryBytesV5],
		)
		if err != nil {
			return fmt.Errorf("MemoryTeardownPlanV5 entry %d: %w", index, err)
		}
		entries[index] = entry
	}
	rebuilt, err := BuildMemoryTeardownPlanV5(
		binary.LittleEndian.Uint64(wire[16:24]),
		binary.LittleEndian.Uint64(wire[24:32]),
		configuration,
		entries,
	)
	if err != nil {
		return err
	}
	if !bytes.Equal(wire, rebuilt.wire) {
		return fmt.Errorf("MemoryTeardownPlanV5 is not canonical")
	}
	return nil
}

func validateMemoryTeardownPlanEntriesV5(
	rootGeneration uint64,
	lifecycleGeneration uint64,
	configuration [32]byte,
	entries []MemrtTeardownEntryIdentityV1,
) error {
	if rootGeneration == 0 || lifecycleGeneration == 0 || configuration == ([32]byte{}) ||
		len(entries) < 2 || len(entries) > MemoryTeardownPlanCapacityEntriesV5 {
		return fmt.Errorf("MemoryTeardownPlanV5 identity or capacity is invalid")
	}
	mandatoryAllocator := 0
	mandatoryRoot := 0
	optional := make(map[MemrtTeardownStageV1]bool)
	retainedIdentity := make(map[uint64]struct{})
	previousStage := MemrtTeardownStageRetainedIslandV1
	var previousRetention uint64
	var previousOrdinal uint32
	for index, entry := range entries {
		generationMayBeZero := entry.SourceKind == MemrtTeardownSourceDirectMetadataV1
		if entry.Stage > MemrtTeardownStageRootV1 ||
			entry.SourceKind != MemrtTeardownSourceKindV1(entry.Stage+1) ||
			entry.Base == 0 || entry.Base%4096 != 0 || entry.Length == 0 ||
			entry.Length%4096 != 0 || entry.Base > math.MaxUint64-entry.Length ||
			(entry.Generation == 0 && !generationMayBeZero) ||
			entry.ConfigurationDigest != configuration ||
			entry.SourceContractDigest == ([32]byte{}) {
			return fmt.Errorf("MemoryTeardownPlanV5 entry %d identity is invalid", index)
		}
		if index != 0 && entry.Stage < previousStage {
			return fmt.Errorf("MemoryTeardownPlanV5 stages are out of order")
		}
		if entry.Stage == MemrtTeardownStageRetainedIslandV1 {
			if entry.SourceIdentity0 == 0 {
				return fmt.Errorf("MemoryTeardownPlanV5 retained identity is zero")
			}
			if _, duplicate := retainedIdentity[entry.SourceIdentity0]; duplicate {
				return fmt.Errorf("MemoryTeardownPlanV5 retained identity is duplicated")
			}
			retainedIdentity[entry.SourceIdentity0] = struct{}{}
			if index != 0 && previousStage == MemrtTeardownStageRetainedIslandV1 &&
				(entry.SourceIdentity0 < previousRetention ||
					(entry.SourceIdentity0 == previousRetention && entry.Ordinal <= previousOrdinal)) {
				return fmt.Errorf("MemoryTeardownPlanV5 retained rows are out of order")
			}
			previousRetention = entry.SourceIdentity0
			previousOrdinal = entry.Ordinal
		} else {
			if entry.Ordinal != 0 {
				return fmt.Errorf("MemoryTeardownPlanV5 fixed entry ordinal is nonzero")
			}
			wantLength := memrtTeardownFixedLengthV1(entry.SourceKind)
			if wantLength == 0 || entry.Length != wantLength {
				return fmt.Errorf("MemoryTeardownPlanV5 fixed entry extent is invalid")
			}
			switch entry.Stage {
			case MemrtTeardownStageAllocatorAuthorityV1:
				mandatoryAllocator++
			case MemrtTeardownStageRootV1:
				mandatoryRoot++
			default:
				if optional[entry.Stage] {
					return fmt.Errorf("MemoryTeardownPlanV5 optional stage is duplicated")
				}
				optional[entry.Stage] = true
			}
		}
		previousStage = entry.Stage
	}
	if mandatoryAllocator != 1 || mandatoryRoot != 1 ||
		entries[len(entries)-1].Stage != MemrtTeardownStageRootV1 {
		return fmt.Errorf("MemoryTeardownPlanV5 mandatory root-last stages are invalid")
	}
	extents := append([]MemrtTeardownEntryIdentityV1(nil), entries...)
	sort.Slice(extents, func(i, j int) bool { return extents[i].Base < extents[j].Base })
	for index := 1; index < len(extents); index++ {
		if extents[index-1].Base+extents[index-1].Length > extents[index].Base {
			return fmt.Errorf("MemoryTeardownPlanV5 mapping extents overlap")
		}
	}
	return nil
}

func memrtTeardownFixedLengthV1(kind MemrtTeardownSourceKindV1) uint64 {
	switch kind {
	case MemrtTeardownSourceAllocatorAuthorityV1:
		return 4_194_304
	case MemrtTeardownSourceRemoteArenaV1:
		return 17_825_792
	case MemrtTeardownSourceWorkerArenaV1:
		return 8_388_608
	case MemrtTeardownSourceDomainArenaV1:
		return 8_392_704
	case MemrtTeardownSourcePageMapArenaV1:
		return 536_870_912
	case MemrtTeardownSourceDirectMetadataV1:
		return 4_194_304
	case MemrtTeardownSourceSpanBlockV1:
		return 536_870_912
	case MemrtTeardownSourceRootV1:
		return 16_384
	default:
		return 0
	}
}

func marshalMemrtTeardownEntryIdentityV1(
	wire []byte,
	entry MemrtTeardownEntryIdentityV1,
) {
	binary.LittleEndian.PutUint32(wire[0:4], 1)
	binary.LittleEndian.PutUint32(wire[4:8], MemoryTeardownPlanEntryBytesV5)
	binary.LittleEndian.PutUint32(wire[8:12], uint32(entry.Stage))
	binary.LittleEndian.PutUint32(wire[12:16], entry.Ordinal)
	binary.LittleEndian.PutUint64(wire[16:24], entry.Base)
	binary.LittleEndian.PutUint64(wire[24:32], entry.Length)
	binary.LittleEndian.PutUint64(wire[32:40], entry.Generation)
	binary.LittleEndian.PutUint32(wire[40:44], uint32(entry.SourceKind))
	copy(wire[48:80], entry.ConfigurationDigest[:])
	copy(wire[80:112], entry.SourceContractDigest[:])
	binary.LittleEndian.PutUint64(wire[112:120], entry.SourceIdentity0)
	binary.LittleEndian.PutUint64(wire[120:128], entry.SourceIdentity1)
}

func unmarshalMemrtTeardownEntryIdentityV1(
	wire []byte,
) (MemrtTeardownEntryIdentityV1, error) {
	if len(wire) != MemoryTeardownPlanEntryBytesV5 ||
		binary.LittleEndian.Uint32(wire[0:4]) != 1 ||
		binary.LittleEndian.Uint32(wire[4:8]) != MemoryTeardownPlanEntryBytesV5 ||
		binary.LittleEndian.Uint32(wire[44:48]) != 0 {
		return MemrtTeardownEntryIdentityV1{}, fmt.Errorf("entry ABI is invalid")
	}
	entry := MemrtTeardownEntryIdentityV1{
		Stage:           MemrtTeardownStageV1(binary.LittleEndian.Uint32(wire[8:12])),
		Ordinal:         binary.LittleEndian.Uint32(wire[12:16]),
		Base:            binary.LittleEndian.Uint64(wire[16:24]),
		Length:          binary.LittleEndian.Uint64(wire[24:32]),
		Generation:      binary.LittleEndian.Uint64(wire[32:40]),
		SourceKind:      MemrtTeardownSourceKindV1(binary.LittleEndian.Uint32(wire[40:44])),
		SourceIdentity0: binary.LittleEndian.Uint64(wire[112:120]),
		SourceIdentity1: binary.LittleEndian.Uint64(wire[120:128]),
	}
	copy(entry.ConfigurationDigest[:], wire[48:80])
	copy(entry.SourceContractDigest[:], wire[80:112])
	return entry, nil
}

type MemrtExternalOwnerClassV1 uint32

const (
	MemrtExternalOwnerSurfaceV1 MemrtExternalOwnerClassV1 = iota + 1
	MemrtExternalOwnerActorTaskV1
	MemrtExternalOwnerRuntimeV1
	MemrtExternalOwnerIslandV1
	MemrtExternalOwnerRequestV1
)

type MemrtTerminalChildReceiptV1 struct {
	Rank  uint32
	Bytes [MemrtTerminalChildReceiptBytesV1]byte
}

// BuildRuntimeHandleTerminalReceiptV1 serializes one exact terminal Runtime
// owner row. The row is the authority for its ordinal, generation, cleared
// Memory pair and final-link subsystem contract digest.
func BuildRuntimeHandleTerminalReceiptV1(
	handleOrdinal uint32,
	objectKind uint32,
	lifecycleGeneration uint64,
	runtimeMappingGeneration uint64,
	runtimeOwnerSlot []byte,
	terminalProofDigest [32]byte,
) (MemrtTerminalChildReceiptV1, error) {
	var receipt MemrtTerminalChildReceiptV1
	expectedObjectKind, ok := runtimeHandleObjectKindV1(handleOrdinal)
	if !ok || objectKind != expectedObjectKind || lifecycleGeneration != 1 ||
		runtimeMappingGeneration == 0 || len(runtimeOwnerSlot) != RuntimeDomainOwnerSlotBytesV1 ||
		terminalProofDigest == ([32]byte{}) {
		return receipt, fmt.Errorf("runtime terminal receipt identity is invalid")
	}
	state := RuntimeDomainOwnerStateV1(binary.LittleEndian.Uint32(runtimeOwnerSlot[0:4]))
	ordinal := binary.LittleEndian.Uint32(runtimeOwnerSlot[4:8])
	slotGeneration := binary.LittleEndian.Uint64(runtimeOwnerSlot[8:16])
	domainHandle := binary.LittleEndian.Uint64(runtimeOwnerSlot[16:24])
	allocatorAuthority := binary.LittleEndian.Uint64(runtimeOwnerSlot[24:32])
	var subsystemContractDigest [32]byte
	copy(subsystemContractDigest[:], runtimeOwnerSlot[32:64])
	wantContractDigest, ok := MemoryRuntimeOwnerContractDigestV2(uint64(handleOrdinal))
	if !ok || state != RuntimeDomainOwnerQuiescingV1 || ordinal != handleOrdinal-1 ||
		slotGeneration == 0 || domainHandle != 0 || allocatorAuthority != 0 ||
		subsystemContractDigest != wantContractDigest {
		return receipt, fmt.Errorf("runtime terminal owner row is invalid")
	}

	receipt.Rank = handleOrdinal
	binary.LittleEndian.PutUint32(receipt.Bytes[0:4], 1)
	binary.LittleEndian.PutUint32(
		receipt.Bytes[4:8],
		MemrtTerminalChildReceiptBytesV1,
	)
	binary.LittleEndian.PutUint32(receipt.Bytes[8:12], handleOrdinal)
	binary.LittleEndian.PutUint32(receipt.Bytes[12:16], objectKind)
	binary.LittleEndian.PutUint64(receipt.Bytes[16:24], lifecycleGeneration)
	binary.LittleEndian.PutUint64(receipt.Bytes[24:32], runtimeMappingGeneration)
	binary.LittleEndian.PutUint64(receipt.Bytes[32:40], slotGeneration)
	binary.LittleEndian.PutUint32(receipt.Bytes[40:44], uint32(state))
	copy(receipt.Bytes[64:96], subsystemContractDigest[:])
	copy(receipt.Bytes[96:128], terminalProofDigest[:])
	return receipt, nil
}

func ValidateRuntimeHandleTerminalReceiptV1(
	receipt MemrtTerminalChildReceiptV1,
	handleOrdinal uint32,
	objectKind uint32,
	lifecycleGeneration uint64,
	runtimeMappingGeneration uint64,
	runtimeOwnerSlot []byte,
	terminalProofDigest [32]byte,
) error {
	want, err := BuildRuntimeHandleTerminalReceiptV1(
		handleOrdinal,
		objectKind,
		lifecycleGeneration,
		runtimeMappingGeneration,
		runtimeOwnerSlot,
		terminalProofDigest,
	)
	if err != nil {
		return err
	}
	if receipt != want {
		return fmt.Errorf("runtime terminal receipt is not canonical")
	}
	return nil
}

func runtimeHandleObjectKindV1(handleOrdinal uint32) (uint32, bool) {
	switch handleOrdinal {
	case 1:
		return 22, true // KERNEL_COMBINED
	case 2:
		return 23, true // SURFACE_EXECUTION
	case 3:
		return 32, true // ACTOR_RUNTIME_INTEGRATED
	case 4:
		return 24, true // ACTOR_DISTRIBUTION
	case 5:
		return 25, true // SUPERVISOR_FACTORY
	default:
		return 0, false
	}
}

type MemrtExternalOwnerTerminalProofV1 struct {
	Class                  MemrtExternalOwnerClassV1
	Flags                  uint32
	LifecycleGeneration    uint64
	MappingGeneration      uint64
	MappingBase            uint64
	MappingBytes           uint64
	LayoutDigest           [32]byte
	MappingContentDigest   [32]byte
	ChildReceiptMerkleRoot [32]byte
	SemanticContractDigest [32]byte
	LiveCount              uint32
	PendingCount           uint32
	NonzeroPairCount       uint32
	ChildReceiptCount      uint32
}

func MemrtTerminalChildMerkleRootV1(
	class MemrtExternalOwnerClassV1,
	receipts []MemrtTerminalChildReceiptV1,
) ([32]byte, error) {
	if err := validateMemrtTerminalChildOrderV1(class, receipts); err != nil {
		return [32]byte{}, err
	}
	if len(receipts) == 0 {
		return [32]byte{}, nil
	}
	level := make([][32]byte, len(receipts))
	for index, receipt := range receipts {
		receiptDigest := sha256.Sum256(receipt.Bytes[:])
		preimage := make([]byte, 0, len("tetra.memrt.child.v1\x00")+12+32)
		preimage = append(preimage, []byte("tetra.memrt.child.v1\x00")...)
		var scalar [12]byte
		binary.LittleEndian.PutUint32(scalar[0:4], uint32(class))
		binary.LittleEndian.PutUint32(scalar[4:8], receipt.Rank)
		binary.LittleEndian.PutUint32(scalar[8:12], MemrtTerminalChildReceiptBytesV1)
		preimage = append(preimage, scalar[:]...)
		preimage = append(preimage, receiptDigest[:]...)
		level[index] = sha256.Sum256(preimage)
	}
	for len(level) > 1 {
		next := make([][32]byte, 0, (len(level)+1)/2)
		for index := 0; index < len(level); index += 2 {
			if index+1 == len(level) {
				next = append(next, level[index])
				continue
			}
			preimage := make([]byte, 0, len("tetra.memrt.node.v1\x00")+64)
			preimage = append(preimage, []byte("tetra.memrt.node.v1\x00")...)
			preimage = append(preimage, level[index][:]...)
			preimage = append(preimage, level[index+1][:]...)
			next = append(next, sha256.Sum256(preimage))
		}
		level = next
	}
	return level[0], nil
}

func validateMemrtTerminalChildOrderV1(
	class MemrtExternalOwnerClassV1,
	receipts []MemrtTerminalChildReceiptV1,
) error {
	if class < MemrtExternalOwnerSurfaceV1 || class > MemrtExternalOwnerRequestV1 {
		return fmt.Errorf("memrt terminal owner class is invalid")
	}
	wantExact := -1
	switch class {
	case MemrtExternalOwnerSurfaceV1:
		wantExact = 4
	case MemrtExternalOwnerActorTaskV1:
		wantExact = 6
	case MemrtExternalOwnerRuntimeV1:
		if len(receipts) == 0 || len(receipts) > 5 {
			return fmt.Errorf("runtime terminal receipt count is invalid")
		}
	case MemrtExternalOwnerIslandV1:
		if len(receipts) > 4_096 {
			return fmt.Errorf("Island terminal receipt count is invalid")
		}
	case MemrtExternalOwnerRequestV1:
		wantExact = 0
	}
	if wantExact >= 0 && len(receipts) != wantExact {
		return fmt.Errorf("terminal receipt count is invalid for class %d", class)
	}
	var previous uint32
	for index, receipt := range receipts {
		if receipt.Rank == 0 || (index != 0 && receipt.Rank <= previous) {
			return fmt.Errorf("terminal child receipts are not in canonical rank order")
		}
		if class == MemrtExternalOwnerRuntimeV1 && receipt.Rank > 5 {
			return fmt.Errorf("runtime terminal receipt rank is invalid")
		}
		if (class == MemrtExternalOwnerSurfaceV1 ||
			class == MemrtExternalOwnerActorTaskV1) && receipt.Rank != uint32(index+1) {
			return fmt.Errorf("terminal child receipt rank is missing")
		}
		previous = receipt.Rank
	}
	return nil
}

func (proof MemrtExternalOwnerTerminalProofV1) MarshalBinary() ([]byte, error) {
	if proof.Class < MemrtExternalOwnerSurfaceV1 || proof.Class > MemrtExternalOwnerRequestV1 ||
		proof.Flags != MemrtTerminalProofReadOnlySealedV1 || proof.LifecycleGeneration != 1 ||
		proof.MappingGeneration == 0 || proof.MappingBase == 0 || proof.MappingBase%4096 != 0 ||
		proof.MappingBytes == 0 || proof.MappingBytes%4096 != 0 ||
		proof.MappingBase > math.MaxUint64-proof.MappingBytes ||
		proof.LayoutDigest == ([32]byte{}) || proof.MappingContentDigest == ([32]byte{}) ||
		proof.SemanticContractDigest == ([32]byte{}) || proof.LiveCount != 0 ||
		proof.PendingCount != 0 || proof.NonzeroPairCount != 0 {
		return nil, fmt.Errorf("memrt terminal proof identity is invalid")
	}
	if proof.ChildReceiptCount == 0 && proof.ChildReceiptMerkleRoot != ([32]byte{}) {
		return nil, fmt.Errorf("empty terminal proof has a child Merkle root")
	}
	if proof.ChildReceiptCount != 0 && proof.ChildReceiptMerkleRoot == ([32]byte{}) {
		return nil, fmt.Errorf("nonempty terminal proof has no child Merkle root")
	}
	wire := make([]byte, MemrtExternalOwnerTerminalProofBytesV1)
	binary.LittleEndian.PutUint32(wire[0:4], 1)
	binary.LittleEndian.PutUint32(wire[4:8], MemrtExternalOwnerTerminalProofBytesV1)
	binary.LittleEndian.PutUint32(wire[8:12], uint32(proof.Class))
	binary.LittleEndian.PutUint32(wire[12:16], proof.Flags)
	binary.LittleEndian.PutUint64(wire[16:24], proof.LifecycleGeneration)
	binary.LittleEndian.PutUint64(wire[24:32], proof.MappingGeneration)
	binary.LittleEndian.PutUint64(wire[32:40], proof.MappingBase)
	binary.LittleEndian.PutUint64(wire[40:48], proof.MappingBytes)
	copy(wire[48:80], proof.LayoutDigest[:])
	copy(wire[80:112], proof.MappingContentDigest[:])
	copy(wire[112:144], proof.ChildReceiptMerkleRoot[:])
	copy(wire[144:176], proof.SemanticContractDigest[:])
	binary.LittleEndian.PutUint32(wire[176:180], proof.LiveCount)
	binary.LittleEndian.PutUint32(wire[180:184], proof.PendingCount)
	binary.LittleEndian.PutUint32(wire[184:188], proof.NonzeroPairCount)
	binary.LittleEndian.PutUint32(wire[188:192], proof.ChildReceiptCount)
	return wire, nil
}

func ValidateMemrtExternalOwnerTerminalProofV1(
	wire []byte,
	proof MemrtExternalOwnerTerminalProofV1,
	receipts []MemrtTerminalChildReceiptV1,
) error {
	if len(wire) != MemrtExternalOwnerTerminalProofBytesV1 {
		return fmt.Errorf("memrt terminal proof has %d bytes", len(wire))
	}
	root, err := MemrtTerminalChildMerkleRootV1(proof.Class, receipts)
	if err != nil {
		return err
	}
	if proof.ChildReceiptCount != uint32(len(receipts)) ||
		proof.ChildReceiptMerkleRoot != root {
		return fmt.Errorf("memrt terminal proof child receipts disagree")
	}
	canonical, err := proof.MarshalBinary()
	if err != nil {
		return err
	}
	if !bytes.Equal(wire, canonical) {
		return fmt.Errorf("memrt terminal proof is not canonical")
	}
	return nil
}

type KernelMemrtTeardownBatchResultV1 struct {
	SuccessfulUnmaps uint32
	More             bool
	RootGone         bool
}

type KernelMemrtTeardownRetrySnapshotV1 struct {
	Cursor            uint32
	UnmapCount        uint32
	FailureCount      uint32
	ProductiveBatches uint32
	LastErrno         uint32
	LastClockNS       uint64
	DeadlineNS        uint64
	RootGone          bool
}

type KernelMemrtTeardownRetryV1 struct {
	mu sync.Mutex

	plan              *MemoryTeardownPlanV5
	deadlineNS        uint64
	lastClockNS       uint64
	cursor            uint32
	unmapCount        uint32
	failureCount      uint32
	productiveBatches uint32
	lastErrno         uint32
	rootGone          bool
}

func NewKernelMemrtTeardownRetryV1(
	plan *MemoryTeardownPlanV5,
	deadlineNS uint64,
) (*KernelMemrtTeardownRetryV1, error) {
	if plan == nil || deadlineNS != KernelMemrtTeardownDeadlineNSV1 ||
		len(plan.entries) < 2 || len(plan.wire) != MemoryTeardownPlanBytesV5 {
		return nil, fmt.Errorf("kernel memrt teardown retry configuration is invalid")
	}
	if err := ValidateMemoryTeardownPlanV5(plan.wire, plan.configuration); err != nil {
		return nil, err
	}
	return &KernelMemrtTeardownRetryV1{plan: plan, deadlineNS: deadlineNS}, nil
}

func (controller *KernelMemrtTeardownRetryV1) RunBatchV1(
	nowNS uint64,
	unmap func(MemrtTeardownEntryIdentityV1) uint32,
) (KernelMemrtTeardownBatchResultV1, error) {
	if controller == nil || unmap == nil {
		return KernelMemrtTeardownBatchResultV1{}, fmt.Errorf(
			"kernel memrt teardown callback is invalid",
		)
	}
	controller.mu.Lock()
	defer controller.mu.Unlock()
	if controller.rootGone || controller.plan == nil {
		return KernelMemrtTeardownBatchResultV1{}, fmt.Errorf(
			"kernel memrt teardown root is already gone",
		)
	}
	if nowNS < controller.lastClockNS || nowNS >= controller.deadlineNS {
		return KernelMemrtTeardownBatchResultV1{}, fmt.Errorf(
			"kernel memrt teardown deadline is invalid or expired",
		)
	}
	controller.lastClockNS = nowNS
	var successful uint32
	for successful < KernelMemrtTeardownBatchSuccessMaxV1 &&
		int(controller.cursor) < len(controller.plan.entries) {
		entry := controller.plan.entries[controller.cursor]
		errno := unmap(entry)
		if errno != 0 {
			controller.lastErrno = errno
			if controller.failureCount == KernelMemrtTeardownFailureBudgetV1 {
				return KernelMemrtTeardownBatchResultV1{}, fmt.Errorf(
					"kernel memrt teardown failure budget is exhausted",
				)
			}
			controller.failureCount++
			return KernelMemrtTeardownBatchResultV1{More: true}, nil
		}
		controller.lastErrno = 0
		controller.cursor++
		controller.unmapCount++
		successful++
		if entry.Stage == MemrtTeardownStageRootV1 {
			if int(controller.cursor) != len(controller.plan.entries) {
				return KernelMemrtTeardownBatchResultV1{}, fmt.Errorf(
					"kernel memrt teardown root was not last",
				)
			}
			controller.rootGone = true
			controller.plan = nil
			break
		}
	}
	if successful != 0 {
		if controller.productiveBatches == KernelMemrtTeardownProductiveMaxV1 {
			return KernelMemrtTeardownBatchResultV1{}, fmt.Errorf(
				"kernel memrt teardown productive batch limit is exceeded",
			)
		}
		controller.productiveBatches++
	}
	return KernelMemrtTeardownBatchResultV1{
		SuccessfulUnmaps: successful,
		More:             !controller.rootGone,
		RootGone:         controller.rootGone,
	}, nil
}

func (controller *KernelMemrtTeardownRetryV1) SnapshotV1() KernelMemrtTeardownRetrySnapshotV1 {
	if controller == nil {
		return KernelMemrtTeardownRetrySnapshotV1{}
	}
	controller.mu.Lock()
	defer controller.mu.Unlock()
	return KernelMemrtTeardownRetrySnapshotV1{
		Cursor: controller.cursor, UnmapCount: controller.unmapCount,
		FailureCount: controller.failureCount, ProductiveBatches: controller.productiveBatches,
		LastErrno: controller.lastErrno, LastClockNS: controller.lastClockNS,
		DeadlineNS: controller.deadlineNS, RootGone: controller.rootGone,
	}
}
