package actorsrt

import (
	"encoding/binary"
	"encoding/hex"
	"fmt"
	"math"
	"sync"
	"sync/atomic"
	"unsafe"

	"tetra_language/compiler/internal/format/tobj"
	"tetra_language/compiler/internal/runtimeabi"
)

const (
	ActorTaskRecordBytesV1             = 896
	ActorTaskRecordAlignV1             = 64
	ActorTaskRecordCountV1             = 4_096
	ActorTaskArenaBytesV1              = 3_670_016
	ActorRuntimeOwnerHandleV1   uint64 = 3
	ActorRuntimeOwnerOrdinalV1  uint32 = 2
	ActorTaskArenaLogicalBaseV1 uint64 = 0x0000_1010_0000_0000

	ActorRuntimeIntegratedDigestHexV1 = "38ea284a797e1d724fdf0979aeef7248" +
		"d69eee5df0d8c2b1a7c5de5a88b93510"
)

var (
	ActorTaskCompositeLayoutDigestV1 = mustActorRuntimeDigestV1(ActorTaskCompositeLayoutDigestHexV1)
	ActorRuntimeIntegratedDigestV1   = mustActorRuntimeDigestV1(ActorRuntimeIntegratedDigestHexV1)
)

// ActorTaskSlotRecordV1 is an address projection only. Callers must operate on
// one component and must not copy, compare, CAS, zero, or scrub this full row.
type ActorTaskSlotRecordV1 struct {
	Slot        ActorSlotV1
	JoinWaiter  TaskJoinWaiterV1
	OwnedRegion ActorTaskOwnedRegionV1
}

var (
	_ [ActorTaskRecordBytesV1 - int(unsafe.Sizeof(ActorTaskSlotRecordV1{}))]byte
	_ [int(unsafe.Sizeof(ActorTaskSlotRecordV1{})) - ActorTaskRecordBytesV1]byte
	_ [TaskJoinWaiterOffsetV1 - int(unsafe.Offsetof(ActorTaskSlotRecordV1{}.JoinWaiter))]byte
	_ [int(unsafe.Offsetof(ActorTaskSlotRecordV1{}.JoinWaiter)) - TaskJoinWaiterOffsetV1]byte
	_ [ActorTaskOwnedRegionOffsetV1 - int(unsafe.Offsetof(ActorTaskSlotRecordV1{}.OwnedRegion))]byte
	_ [int(unsafe.Offsetof(ActorTaskSlotRecordV1{}.OwnedRegion)) - ActorTaskOwnedRegionOffsetV1]byte
)

type ActorTaskRegistryV1 struct {
	mu                sync.Mutex
	backing           []byte
	records           []byte
	mappingGeneration uint64
	nextOrdinal       uint32
}

type ActorTaskSlotFoundationV1 struct {
	Ordinal    uint32
	Generation uint64
	Kind       ActorSlotKindV1
	Binding    runtimeabi.MemoryDomainBindingV1
}

type ActorProgramBindingV1 struct {
	EntryID   uint32
	RowDigest [32]byte
	Kind      ActorSlotKindV1
	Operation uint32
}

func NewActorTaskRegistryV1(mappingGeneration uint64) (*ActorTaskRegistryV1, error) {
	if mappingGeneration == 0 {
		return nil, fmt.Errorf("ACTOR_TASK mapping generation is zero")
	}
	backing, records, err := alignedBytesV1(ActorTaskArenaBytesV1, ActorTaskRecordAlignV1)
	if err != nil {
		return nil, err
	}
	registry := &ActorTaskRegistryV1{
		backing:           backing,
		records:           records,
		mappingGeneration: mappingGeneration,
	}
	free, _ := EncodeActorLifecycleWordV1(ActorLifecycleFreeV1, 0, 1)
	idle, _ := EncodeActorWaiterWordV1(ActorWaitIdleV1, ActorWaitNoneV1, 1)
	completion, _ := EncodeTaskCompletionWordV1(TaskResultEmptyV1, TaskWaitIdleV1, 1)
	for ordinal := uint32(0); ordinal < ActorTaskRecordCountV1; ordinal++ {
		record := registry.recordUncheckedV1(ordinal)
		record.Slot.Generation = 1
		record.Slot.LifecycleWord.Store(free)
		record.Slot.WaiterWord.Store(idle)
		record.Slot.CompletionWord.Store(completion)
		if err := InitializeTaskJoinWaiterV1(&record.JoinWaiter); err != nil {
			return nil, fmt.Errorf("initialize TaskJoinWaiter %d: %w", ordinal, err)
		}
	}
	return registry, nil
}

// BaseV1 returns the Memory typed-owner logical base. StorageBaseV1 returns
// the local backing address used by this Go implementation.
func (registry *ActorTaskRegistryV1) BaseV1() uint64 {
	if registry == nil {
		return 0
	}
	return ActorTaskArenaLogicalBaseV1
}

func (registry *ActorTaskRegistryV1) StorageBaseV1() uintptr {
	if registry == nil || len(registry.records) == 0 {
		return 0
	}
	return uintptr(unsafe.Pointer(&registry.records[0]))
}

func (registry *ActorTaskRegistryV1) BytesV1() int {
	if registry == nil {
		return 0
	}
	return len(registry.records)
}

func (registry *ActorTaskRegistryV1) RecordV1(ordinal uint32) (*ActorTaskSlotRecordV1, error) {
	if registry == nil || ordinal >= ActorTaskRecordCountV1 {
		return nil, fmt.Errorf("ACTOR_TASK ordinal %d is out of range", ordinal)
	}
	return registry.recordUncheckedV1(ordinal), nil
}

func (registry *ActorTaskRegistryV1) recordUncheckedV1(ordinal uint32) *ActorTaskSlotRecordV1 {
	offset := int(ordinal) * ActorTaskRecordBytesV1
	return (*ActorTaskSlotRecordV1)(unsafe.Pointer(&registry.records[offset]))
}

// ReserveSlotV1 selects one Actor or Task from the same 4,096-row registry.
// It rejects exhaustion before any allocation, Memory pair, or ticket bind.
func (registry *ActorTaskRegistryV1) ReserveSlotV1(kind ActorSlotKindV1) (uint32, uint64, error) {
	if registry == nil || (kind != ActorSlotKindActorV1 && kind != ActorSlotKindTaskV1) {
		return 0, 0, fmt.Errorf("ACTOR_TASK slot kind is invalid")
	}
	registry.mu.Lock()
	defer registry.mu.Unlock()
	for scanned := uint32(0); scanned < ActorTaskRecordCountV1; scanned++ {
		ordinal := (registry.nextOrdinal + scanned) % ActorTaskRecordCountV1
		record := registry.recordUncheckedV1(ordinal)
		old := record.Slot.LifecycleWord.Load()
		state, _, _, ok := DecodeActorLifecycleWordV1(old)
		if !ok || state != ActorLifecycleFreeV1 || record.Slot.Generation == 0 {
			continue
		}
		if err := validateFreeActorTaskRecordV1(record); err != nil {
			return 0, 0, err
		}
		record.Slot.SlotFlags = uint64(kind)
		_, _, activationGeneration, _ := DecodeActorLifecycleWordV1(old)
		initializing, _ := EncodeActorLifecycleWordV1(
			ActorLifecycleInitializingV1,
			0,
			activationGeneration,
		)
		if !record.Slot.LifecycleWord.CompareAndSwap(old, initializing) {
			record.Slot.SlotFlags = 0
			continue
		}
		registry.nextOrdinal = (ordinal + 1) % ActorTaskRecordCountV1
		return ordinal, record.Slot.Generation, nil
	}
	return 0, 0, fmt.Errorf("ACTOR_TASK shared slot capacity is exhausted")
}

func validateFreeActorTaskRecordV1(record *ActorTaskSlotRecordV1) error {
	if record == nil || record.Slot.Generation == 0 {
		return fmt.Errorf("ACTOR_TASK FREE row is not canonical")
	}
	state, _, _, lifecycleOK := DecodeActorLifecycleWordV1(record.Slot.LifecycleWord.Load())
	if !lifecycleOK || state != ActorLifecycleFreeV1 {
		return fmt.Errorf("ACTOR_TASK lifecycle is not FREE")
	}
	return validateReusableActorTaskRecordV1(record)
}

func validateReusableActorTaskRecordV1(record *ActorTaskSlotRecordV1) error {
	if record == nil || record.Slot.Generation == 0 ||
		record.JoinWaiter.JoinGeneration.Load() == 0 ||
		!TaskJoinWaiterPayloadZeroV1(&record.JoinWaiter) {
		return fmt.Errorf("ACTOR_TASK reusable row identity is not canonical")
	}
	waitState, waitKind, _, waiterOK := DecodeActorWaiterWordV1(record.Slot.WaiterWord.Load())
	resultState, completionState, _, completionOK := DecodeTaskCompletionWordV1(
		record.Slot.CompletionWord.Load(),
	)
	if !waiterOK || waitState != ActorWaitIdleV1 || waitKind != ActorWaitNoneV1 ||
		!completionOK || resultState != TaskResultEmptyV1 || completionState != TaskWaitIdleV1 ||
		!actorSlotReusablePayloadZeroV1(&record.Slot) {
		return fmt.Errorf("ACTOR_TASK reusable ActorSlot payload is not canonical")
	}
	ownedState, _, ok := DecodeActorTaskOwnedControlV1(record.OwnedRegion.Control.Load())
	if !ok || ownedState != ActorTaskOwnedEmptyV1 ||
		!ActorTaskOwnedPayloadZeroV1(&record.OwnedRegion) {
		return fmt.Errorf("ACTOR_TASK FREE owned-region component is not EMPTY")
	}
	return ValidateActorSlotReservedZeroV1(&record.Slot)
}

type actorSlotFoundationPayloadV1 struct {
	ReadyTicket        uint64
	TypedStateRoot     uint64
	StateTypeDigest    [32]byte
	ActorSlot          uint32
	ProgramEntryID     uint32
	SlotFlags          uint64
	ActorTypeDigest    [32]byte
	CreatedSequence    uint64
	MemoryDomainHandle uint64
	AllocatorAuthority uint64
}

func actorSlotReusablePayloadZeroV1(slot *ActorSlotV1) bool {
	return actorSlotFoundationPayloadMatchesV1(slot, actorSlotFoundationPayloadV1{})
}

func actorSlotFoundationPayloadMatchesV1(
	slot *ActorSlotV1,
	want actorSlotFoundationPayloadV1,
) bool {
	if slot == nil || slot.ContextRSP != 0 || slot.StackBase != 0 || slot.StackBytes != 0 ||
		slot.TypedStateRoot != want.TypedStateRoot || slot.StateTypeDigest != want.StateTypeDigest ||
		slot.UserMailbox != 0 || slot.SystemMailbox != 0 || slot.ScopeOwnerRoot != 0 ||
		slot.SupervisionRoot != 0 || slot.LinksRoot != 0 || slot.MonitorsRoot != 0 ||
		slot.WatchesRoot != 0 || slot.ReactorOpsRoot != 0 || slot.OwnedRegionsReservedZero != 0 ||
		slot.CommittedCharge != 0 || slot.ReservedVirtualCharge != 0 ||
		slot.ReadyTicket != want.ReadyTicket ||
		slot.RegistryNameHandle != 0 || slot.DeadlineOwnerNode != 0 || slot.RouteIndex != 0 ||
		slot.ActorSlot != want.ActorSlot || slot.TerminalReason != 0 || slot.RestartCount != 0 ||
		slot.ProgramEntryID != want.ProgramEntryID || slot.MailboxCountReservedZero != ([12]byte{}) ||
		slot.LinkCount != 0 || slot.MonitorCount != 0 || slot.WatchCount != 0 ||
		slot.StructuredChildCountReservedZero != 0 || slot.ReactorCount != 0 ||
		slot.BlockingCount != 0 || slot.SafePointCount != 0 || slot.DispatchCount != 0 ||
		slot.LastRunSequence != 0 || slot.SlotFlags != want.SlotFlags ||
		slot.ResourceClassCharges != ([8]uint64{}) || slot.CleanupPending.Load() != 0 ||
		slot.NodeEpoch != 0 || slot.CreatedSequence != want.CreatedSequence ||
		slot.TraceID != ([16]byte{}) ||
		slot.ActorTypeDigest != want.ActorTypeDigest || slot.ReadySequence != 0 ||
		slot.ReadyAge.Load() != 0 || slot.ReadyQueueKind.Load() != 0 ||
		slot.ContextGeneration != 0 || slot.CleanupEpoch != 0 ||
		slot.MemoryDomainHandle != want.MemoryDomainHandle ||
		slot.AllocatorAuthority != want.AllocatorAuthority ||
		slot.WaitTarget != (ActorWaitTargetV1{}) {
		return false
	}
	return true
}

func (registry *ActorTaskRegistryV1) rollbackInitialSlotReservationV1(
	ordinal uint32,
	generation uint64,
	kind ActorSlotKindV1,
) error {
	if registry == nil || ordinal >= ActorTaskRecordCountV1 || generation == 0 {
		return fmt.Errorf("ACTOR_TASK initial rollback identity is invalid")
	}
	registry.mu.Lock()
	defer registry.mu.Unlock()
	record := registry.recordUncheckedV1(ordinal)
	old := record.Slot.LifecycleWord.Load()
	state, flags, activationGeneration, ok := DecodeActorLifecycleWordV1(old)
	if !ok || state != ActorLifecycleInitializingV1 || flags != 0 ||
		record.Slot.Generation != generation || record.Slot.SlotFlags != uint64(kind) ||
		record.Slot.MemoryDomainHandle != 0 || record.Slot.AllocatorAuthority != 0 {
		return fmt.Errorf("ACTOR_TASK initial rollback authority mismatch")
	}
	record.Slot.SlotFlags = 0
	free, _ := EncodeActorLifecycleWordV1(ActorLifecycleFreeV1, 0, activationGeneration)
	if !record.Slot.LifecycleWord.CompareAndSwap(old, free) {
		return fmt.Errorf("ACTOR_TASK initial rollback lifecycle CAS lost")
	}
	return nil
}

func (registry *ActorTaskRegistryV1) retireInitialSlotReservationV1(
	ordinal uint32,
	generation uint64,
	kind ActorSlotKindV1,
) error {
	if registry == nil || ordinal >= ActorTaskRecordCountV1 || generation == 0 {
		return fmt.Errorf("ACTOR_TASK initial retirement identity is invalid")
	}
	registry.mu.Lock()
	defer registry.mu.Unlock()
	record := registry.recordUncheckedV1(ordinal)
	old := record.Slot.LifecycleWord.Load()
	state, flags, activationGeneration, ok := DecodeActorLifecycleWordV1(old)
	if !ok || state != ActorLifecycleInitializingV1 || flags != 0 ||
		record.Slot.Generation != generation || record.Slot.SlotFlags != uint64(kind) {
		return fmt.Errorf("ACTOR_TASK initial retirement authority mismatch")
	}
	record.Slot.SlotFlags = 0
	retired, _ := EncodeActorLifecycleWordV1(ActorLifecycleRetiredV1, 0, activationGeneration)
	if !record.Slot.LifecycleWord.CompareAndSwap(old, retired) {
		return fmt.Errorf("ACTOR_TASK initial retirement lifecycle CAS lost")
	}
	return nil
}

func (registry *ActorTaskRegistryV1) recycleClosedSlotV1(
	ordinal uint32,
	generation uint64,
) error {
	if registry == nil || ordinal >= ActorTaskRecordCountV1 || generation == 0 {
		return fmt.Errorf("ACTOR_TASK recycle identity is invalid")
	}
	registry.mu.Lock()
	defer registry.mu.Unlock()
	record := registry.recordUncheckedV1(ordinal)
	old := record.Slot.LifecycleWord.Load()
	state, flags, activationGeneration, ok := DecodeActorLifecycleWordV1(old)
	if !ok || state != ActorLifecycleClosedV1 || flags != 0 ||
		record.Slot.Generation != generation {
		return fmt.Errorf("ACTOR_TASK closed-slot authority mismatch")
	}
	if err := validateReusableActorTaskRecordV1(record); err != nil {
		return err
	}
	if generation == math.MaxUint64 || activationGeneration == actorLifecycleGenerationMaxV1 {
		retired, _ := EncodeActorLifecycleWordV1(
			ActorLifecycleRetiredV1,
			0,
			activationGeneration,
		)
		if !record.Slot.LifecycleWord.CompareAndSwap(old, retired) {
			return fmt.Errorf("ACTOR_TASK closed-slot retirement CAS lost")
		}
		return nil
	}
	record.Slot.Generation = generation + 1
	free, _ := EncodeActorLifecycleWordV1(
		ActorLifecycleFreeV1,
		0,
		activationGeneration+1,
	)
	if !record.Slot.LifecycleWord.CompareAndSwap(old, free) {
		return fmt.Errorf("ACTOR_TASK closed-slot recycle CAS lost")
	}
	return nil
}

type ActorRuntimeOwnerConfigV1 struct {
	ObjectContractUnion tobj.ObjectRequirementProfileV1
	RuntimeOwnerMapping []byte
	MappingGeneration   uint64
}

type ActorRuntimeOwnerSnapshotV1 struct {
	State                     runtimeabi.RuntimeDomainOwnerStateV1
	Ordinal                   uint32
	Generation                uint64
	DomainHandle              uint64
	AllocatorAuthority        uint64
	SubsystemContractDigest   [32]byte
	ActorTaskTypedOwnerActive bool
	ActorTaskDescriptor       runtimeabi.MemoryTypedOwnerArenaDescriptorV2
	ActorAdmissionReady       bool
}

type ActorRuntimeOwnerV1 struct {
	mu sync.Mutex

	runtimeOwnerMapping []byte
	mappingGeneration   uint64
	allocator           *runtimeabi.MemoryAllocatorV2
	processRoot         runtimeabi.MemoryDomainBindingV1
	runtimeArena        *runtimeabi.MemoryTypedOwnerArenaV2
	runtimeIdentity     runtimeabi.MemoryDomainOwnerIdentityV1
	runtimePair         runtimeabi.MemoryDomainBindingV1
	actorTaskArena      *runtimeabi.MemoryTypedOwnerArenaV2
	registry            *ActorTaskRegistryV1
	shadow              *ActorShadowContextArenaV1
	locator             *P68RuntimeLocatorStorageV1
	ledger              *StateTaskLedgerV1
	actorStates         map[actorStateIdentityV2]ActorStateRuntimeDescriptorV2
	tickets             [ActorTaskRecordCountV1]*runtimeabi.KernelTicketV1
	openSlots           uint32
	admissionReady      bool
}

func NewCanonicalRuntimeOwnerMappingV1() ([]byte, error) {
	_, mapping, err := alignedBytesV1(
		runtimeabi.MemoryTypedOwnerRuntimeMappingBytesV2,
		runtimeabi.RuntimeDomainOwnerSlotBytesV1,
	)
	if err != nil {
		return nil, err
	}
	if err := runtimeabi.InitializeRuntimeDomainOwnerFreeRowsV1(mapping); err != nil {
		return nil, err
	}
	return mapping, nil
}

func OpenActorRuntimeOwnerV1(config ActorRuntimeOwnerConfigV1) (*ActorRuntimeOwnerV1, error) {
	if err := validateActorRuntimeObjectUnionV1(config.ObjectContractUnion); err != nil {
		return nil, err
	}
	wantMappingBytes := runtimeabi.MemoryTypedOwnerRuntimeMappingBytesV2
	if len(config.RuntimeOwnerMapping) != wantMappingBytes || config.MappingGeneration != 1 ||
		uintptr(unsafe.Pointer(&config.RuntimeOwnerMapping[0]))%
			runtimeabi.RuntimeDomainOwnerSlotBytesV1 != 0 {
		return nil, fmt.Errorf("Actor Runtime owner mapping identity is invalid")
	}
	for ordinal := uint32(0); ordinal < runtimeabi.RuntimeDomainOwnerSlotCountV1; ordinal++ {
		start := int(ordinal) * runtimeabi.RuntimeDomainOwnerSlotBytesV1
		if err := runtimeabi.ValidateRuntimeDomainOwnerFreeRowV1(
			config.RuntimeOwnerMapping[start:start+runtimeabi.RuntimeDomainOwnerSlotBytesV1], ordinal,
		); err != nil {
			return nil, err
		}
	}
	runtimeRowOffset := ActorRuntimeOwnerOrdinalV1 * 64
	row := config.RuntimeOwnerMapping[runtimeRowOffset : runtimeRowOffset+64]
	state := (*atomic.Uint32)(unsafe.Pointer(&row[0]))
	if !state.CompareAndSwap(
		uint32(runtimeabi.RuntimeDomainOwnerFreeV1),
		uint32(runtimeabi.RuntimeDomainOwnerInitializingV1),
	) {
		return nil, fmt.Errorf("Actor Runtime owner FREE-to-INITIALIZING CAS lost")
	}
	owner := &ActorRuntimeOwnerV1{
		runtimeOwnerMapping: config.RuntimeOwnerMapping,
		mappingGeneration:   config.MappingGeneration,
	}
	if err := owner.bootstrapAfterRuntimeClaimV1(row, state); err != nil {
		owner.retireFailedRuntimeOwnerV1(row, state)
		return nil, err
	}
	return owner, nil
}

func (owner *ActorRuntimeOwnerV1) bootstrapAfterRuntimeClaimV1(
	row []byte,
	state *atomic.Uint32,
) error {
	owner.allocator = runtimeabi.NewMemoryAllocatorV2()
	processRoot, status := owner.allocator.InitV2()
	if status != runtimeabi.MemoryRuntimeV2StatusOK {
		return actorRuntimeMemoryStatusV1("initialize Memory v2", status)
	}
	owner.processRoot = processRoot
	runtimeArena, err := runtimeabi.NewMemoryTypedOwnerArenaV2(
		runtimeabi.MemoryTypedOwnerResolverRuntimeV2,
		owner.mappingGeneration,
	)
	if err != nil {
		return fmt.Errorf("create Runtime typed-owner arena: %w", err)
	}
	if status = owner.allocator.BindTypedOwnerArenaV2(runtimeArena); status !=
		runtimeabi.MemoryRuntimeV2StatusOK {
		return actorRuntimeMemoryStatusV1("bind Runtime typed-owner arena", status)
	}
	owner.runtimeArena = runtimeArena
	owner.runtimeIdentity = runtimeabi.MemoryDomainOwnerIdentityV1{
		Kind:       runtimeabi.MemoryDomainOwnerRuntimeV2,
		Handle:     ActorRuntimeOwnerHandleV1,
		Generation: owner.mappingGeneration,
	}
	contractDigest, ok := runtimeabi.MemoryRuntimeOwnerContractDigestV2(ActorRuntimeOwnerHandleV1)
	if !ok || contractDigest != ActorRuntimeIntegratedDigestV1 {
		return fmt.Errorf("Actor Runtime integrated digest is unavailable")
	}
	if status = runtimeArena.BeginOwnerV2(runtimeabi.MemoryTypedOwnerBeginV2{
		Owner: owner.runtimeIdentity,
		Parent: runtimeabi.MemoryDomainOwnerIdentityV1{
			Kind: runtimeabi.MemoryDomainOwnerProcessV2, Handle: 1, Generation: 1,
		},
		ContractDigest: contractDigest,
	}); status != runtimeabi.MemoryRuntimeV2StatusOK {
		return actorRuntimeMemoryStatusV1("begin Runtime owner handle 3", status)
	}
	pair, status := owner.allocator.DomainOpenV2(runtimeabi.MemoryDomainOpenRequestV2{
		Parent: owner.processRoot,
		Kind:   runtimeabi.MemoryDomainExternalV2,
		Owner:  owner.runtimeIdentity,
		Budget: runtimeabi.MemoryRuntimeActorBudgetBytesV2,
	})
	if status != runtimeabi.MemoryRuntimeV2StatusOK || pair == (runtimeabi.MemoryDomainBindingV1{}) {
		return actorRuntimeMemoryStatusV1("open Runtime owner handle 3", status)
	}
	if status = runtimeArena.ActivateOwnerV2(owner.runtimeIdentity, pair); status !=
		runtimeabi.MemoryRuntimeV2StatusOK {
		return actorRuntimeMemoryStatusV1("activate Runtime owner handle 3", status)
	}
	owner.runtimePair = pair
	binary.LittleEndian.PutUint64(row[8:16], owner.mappingGeneration)
	binary.LittleEndian.PutUint64(row[16:24], pair.DomainHandle)
	binary.LittleEndian.PutUint64(row[24:32], pair.AllocatorAuthority)
	copy(row[32:64], contractDigest[:])
	state.Store(uint32(runtimeabi.RuntimeDomainOwnerActiveV1))

	registry, err := NewActorTaskRegistryV1(owner.mappingGeneration)
	if err != nil {
		return err
	}
	owner.registry = registry
	shadow, err := NewActorShadowContextArenaV1(owner.mappingGeneration)
	if err != nil {
		return err
	}
	owner.shadow = shadow
	locator, err := NewP68RuntimeLocatorStorageV1()
	if err != nil {
		return err
	}
	owner.locator = locator
	ledger, err := NewStateTaskLedgerV1()
	if err != nil {
		return err
	}
	owner.ledger = ledger
	for index := uint32(0); index < ActorTaskRecordCountV1; index++ {
		ticket, ticketErr := runtimeabi.NewKernelTicketV1(index)
		if ticketErr != nil {
			return ticketErr
		}
		owner.tickets[index] = ticket
	}
	actorTaskArena, err := runtimeabi.NewMemoryTypedOwnerArenaV2(
		runtimeabi.MemoryTypedOwnerResolverActorTaskV2,
		owner.mappingGeneration,
	)
	if err != nil {
		return fmt.Errorf("create ACTOR_TASK typed-owner arena: %w", err)
	}
	if status = owner.allocator.BindTypedOwnerArenaV2(actorTaskArena); status !=
		runtimeabi.MemoryRuntimeV2StatusOK {
		return actorRuntimeMemoryStatusV1("bind ACTOR_TASK typed-owner arena", status)
	}
	owner.actorTaskArena = actorTaskArena
	// V1-068 owns the complete integrated readiness proof. This foundation must
	// keep external Actor admission closed.
	owner.admissionReady = false
	return nil
}

func (owner *ActorRuntimeOwnerV1) retireFailedRuntimeOwnerV1(row []byte, state *atomic.Uint32) {
	if len(row) != runtimeabi.RuntimeDomainOwnerSlotBytesV1 || state == nil {
		return
	}
	current := runtimeabi.RuntimeDomainOwnerStateV1(state.Load())
	if current == runtimeabi.RuntimeDomainOwnerActiveV1 && owner.runtimeArena != nil &&
		owner.runtimePair != (runtimeabi.MemoryDomainBindingV1{}) {
		_ = owner.runtimeArena.BeginOwnerCloseV2(owner.runtimeIdentity)
		_, _ = owner.allocator.DomainCloseV2(runtimeabi.MemoryDomainCloseRequestV2{
			Binding: owner.runtimePair, Owner: owner.runtimeIdentity,
		})
		_ = owner.runtimeArena.FinishOwnerCloseV2(owner.runtimeIdentity)
	}
	for index := 8; index < 64; index++ {
		row[index] = 0
	}
	state.Store(uint32(runtimeabi.RuntimeDomainOwnerRetiredV1))
}

func validateActorRuntimeObjectUnionV1(profile tobj.ObjectRequirementProfileV1) error {
	if err := tobj.ValidateObjectRequirementProfileV1(profile); err != nil {
		return fmt.Errorf("Actor Runtime final object-contract union: %w", err)
	}
	if profile.Target != "linux-x64" ||
		!profile.HasRequirement(tobj.ObjectRequirementRuntimeHandle3V1) {
		return fmt.Errorf("Actor Runtime final union lacks Runtime handle 3")
	}
	wantSchema := mustActorRuntimeDigestV1(tobj.ObjectContractRegistrySchemaDigestV1)
	foundSchema := false
	foundIntegrated := false
	for _, row := range profile.Rows {
		switch row.Kind {
		case tobj.ObjectContractRegistrySchemaV1:
			foundSchema = row.Digest == wantSchema
		case tobj.ObjectContractActorRuntimeIntegratedV1:
			foundIntegrated = row.Digest == ActorRuntimeIntegratedDigestV1
		}
	}
	if !foundSchema || !foundIntegrated {
		return fmt.Errorf("Actor Runtime final union schema or kind-32 digest mismatch")
	}
	return nil
}

func (owner *ActorRuntimeOwnerV1) SnapshotV1() ActorRuntimeOwnerSnapshotV1 {
	if owner == nil || len(owner.runtimeOwnerMapping) == 0 {
		return ActorRuntimeOwnerSnapshotV1{}
	}
	owner.mu.Lock()
	defer owner.mu.Unlock()
	row := owner.runtimeOwnerMapping[ActorRuntimeOwnerOrdinalV1*64 : (ActorRuntimeOwnerOrdinalV1+1)*64]
	var digest [32]byte
	copy(digest[:], row[32:64])
	directory := owner.allocator.TypedOwnerDirectorySnapshotV2()
	descriptor := runtimeabi.MemoryTypedOwnerArenaDescriptorV2{}
	if owner.actorTaskArena != nil {
		descriptor = owner.actorTaskArena.DescriptorV2()
	}
	return ActorRuntimeOwnerSnapshotV1{
		State: runtimeabi.RuntimeDomainOwnerStateV1(
			(*atomic.Uint32)(unsafe.Pointer(&row[0])).Load(),
		),
		Ordinal:                   binary.LittleEndian.Uint32(row[4:8]),
		Generation:                binary.LittleEndian.Uint64(row[8:16]),
		DomainHandle:              binary.LittleEndian.Uint64(row[16:24]),
		AllocatorAuthority:        binary.LittleEndian.Uint64(row[24:32]),
		SubsystemContractDigest:   digest,
		ActorTaskTypedOwnerActive: directory.Active && directory.BoundMask&1 != 0,
		ActorTaskDescriptor:       descriptor,
		ActorAdmissionReady:       owner.admissionReady,
	}
}

func (owner *ActorRuntimeOwnerV1) RegistryV1() *ActorTaskRegistryV1 {
	if owner == nil {
		return nil
	}
	return owner.registry
}

func (owner *ActorRuntimeOwnerV1) ReserveActorTaskSlotFoundationV1(
	kind ActorSlotKindV1,
) (ActorTaskSlotFoundationV1, error) {
	if owner == nil || (kind != ActorSlotKindActorV1 && kind != ActorSlotKindTaskV1) {
		return ActorTaskSlotFoundationV1{}, fmt.Errorf("Actor/Task foundation kind is invalid")
	}
	owner.mu.Lock()
	defer owner.mu.Unlock()
	if err := owner.validateActorTaskTypedOwnerBindLockedV1(); err != nil {
		return ActorTaskSlotFoundationV1{}, err
	}
	if owner.openSlots >= ActorTaskRecordCountV1 {
		return ActorTaskSlotFoundationV1{}, fmt.Errorf("Actor/Task foundation capacity is exhausted")
	}
	ordinal, generation, err := owner.registry.ReserveSlotV1(kind)
	if err != nil {
		return ActorTaskSlotFoundationV1{}, err
	}
	record := owner.registry.recordUncheckedV1(ordinal)
	if kind == ActorSlotKindActorV1 {
		err = record.OwnedRegion.ReserveActorOwnedRegionV1(generation)
	} else {
		err = record.OwnedRegion.ReserveTaskOwnedRegionV1(generation)
	}
	if err != nil {
		ownedState, _, ownedOK := DecodeActorTaskOwnedControlV1(
			record.OwnedRegion.Control.Load(),
		)
		if ownedOK && ownedState == ActorTaskOwnedRetiredV1 {
			if retireErr := owner.registry.retireInitialSlotReservationV1(
				ordinal,
				generation,
				kind,
			); retireErr != nil {
				return ActorTaskSlotFoundationV1{}, fmt.Errorf("%v; retire slot: %w", err, retireErr)
			}
			return ActorTaskSlotFoundationV1{}, err
		}
		if rollbackErr := owner.registry.rollbackInitialSlotReservationV1(
			ordinal,
			generation,
			kind,
		); rollbackErr != nil {
			return ActorTaskSlotFoundationV1{}, fmt.Errorf("%v; rollback slot: %w", err, rollbackErr)
		}
		return ActorTaskSlotFoundationV1{}, err
	}
	identity, domainKind, budget := actorTaskMemoryIdentityV1(ordinal, generation, kind)
	if status := owner.actorTaskArena.BeginOwnerV2(runtimeabi.MemoryTypedOwnerBeginV2{
		Owner: identity,
		Parent: runtimeabi.MemoryDomainOwnerIdentityV1{
			Kind:       runtimeabi.MemoryDomainOwnerProcessV2,
			Handle:     1,
			Generation: 1,
		},
	}); status != runtimeabi.MemoryRuntimeV2StatusOK {
		beginErr := actorRuntimeMemoryStatusV1(
			"begin Actor/Task typed owner",
			status,
		)
		if rollbackErr := record.OwnedRegion.RollbackReservedOwnedRegionV1(kind); rollbackErr != nil {
			return ActorTaskSlotFoundationV1{}, fmt.Errorf(
				"%v; rollback owned region: %w",
				beginErr,
				rollbackErr,
			)
		}
		if rollbackErr := owner.registry.rollbackInitialSlotReservationV1(
			ordinal,
			generation,
			kind,
		); rollbackErr != nil {
			return ActorTaskSlotFoundationV1{}, fmt.Errorf("%v; rollback slot: %w", beginErr, rollbackErr)
		}
		return ActorTaskSlotFoundationV1{}, beginErr
	}
	binding, status := owner.allocator.DomainOpenV2(runtimeabi.MemoryDomainOpenRequestV2{
		Parent: owner.processRoot,
		Kind:   domainKind,
		Owner:  identity,
		Budget: budget,
	})
	if status != runtimeabi.MemoryRuntimeV2StatusOK ||
		binding == (runtimeabi.MemoryDomainBindingV1{}) {
		return ActorTaskSlotFoundationV1{}, actorRuntimeMemoryStatusV1(
			"open Actor/Task slot domain",
			status,
		)
	}
	if status = owner.actorTaskArena.ActivateOwnerV2(identity, binding); status !=
		runtimeabi.MemoryRuntimeV2StatusOK {
		return ActorTaskSlotFoundationV1{}, actorRuntimeMemoryStatusV1(
			"activate Actor/Task typed owner",
			status,
		)
	}
	record.Slot.MemoryDomainHandle = binding.DomainHandle
	record.Slot.AllocatorAuthority = binding.AllocatorAuthority
	owner.openSlots++
	return ActorTaskSlotFoundationV1{
		Ordinal: ordinal, Generation: generation, Kind: kind, Binding: binding,
	}, nil
}

func actorTaskMemoryIdentityV1(
	ordinal uint32,
	generation uint64,
	kind ActorSlotKindV1,
) (runtimeabi.MemoryDomainOwnerIdentityV1, runtimeabi.MemoryDomainKindV2, uint64) {
	ownerKind := runtimeabi.MemoryDomainOwnerActorV2
	domainKind := runtimeabi.MemoryDomainActorV2
	budget := runtimeabi.MemoryActorBudgetBytesV2
	if kind == ActorSlotKindTaskV1 {
		ownerKind = runtimeabi.MemoryDomainOwnerTaskV2
		domainKind = runtimeabi.MemoryDomainTaskV2
		budget = runtimeabi.MemoryTaskBudgetBytesV2
	}
	return runtimeabi.MemoryDomainOwnerIdentityV1{
		Kind: ownerKind, Handle: uint64(ordinal) + 1, Generation: generation,
	}, domainKind, budget
}

func (owner *ActorRuntimeOwnerV1) validateActorTaskDomainLockedV1(
	ordinal uint32,
	generation uint64,
	kind ActorSlotKindV1,
	binding runtimeabi.MemoryDomainBindingV1,
) error {
	if owner == nil || owner.allocator == nil || ordinal >= ActorTaskRecordCountV1 ||
		generation == 0 || (kind != ActorSlotKindActorV1 && kind != ActorSlotKindTaskV1) ||
		binding == (runtimeabi.MemoryDomainBindingV1{}) {
		return fmt.Errorf("Actor/Task Memory domain identity is invalid")
	}
	identity, domainKind, budget := actorTaskMemoryIdentityV1(ordinal, generation, kind)
	domainSnapshot, domainOK := owner.allocator.DomainSnapshotV2(binding)
	if !domainOK || domainSnapshot.State != runtimeabi.MemoryDomainOpenStateV2 ||
		domainSnapshot.Kind != domainKind || domainSnapshot.Owner != identity ||
		domainSnapshot.BudgetBytes != budget || domainSnapshot.Parent != owner.processRoot {
		return fmt.Errorf("Actor/Task Memory domain is not ACTIVE and exact")
	}
	return nil
}

func (owner *ActorRuntimeOwnerV1) validateActorShadowFoundationLockedV1(
	ordinal uint32,
	generation uint64,
) error {
	if owner == nil || owner.shadow == nil || ordinal >= ActorTaskRecordCountV1 || generation == 0 {
		return fmt.Errorf("Actor shadow foundation identity is invalid")
	}
	row, err := owner.shadow.LookupV1(ordinal, generation, generation, 0)
	if err != nil {
		return err
	}
	if row.StateFlags.Load() != uint64(ActorShadowFreeV1) || !actorShadowPayloadZeroV1(row) {
		return fmt.Errorf("Actor shadow foundation row is not canonical FREE")
	}
	return nil
}

func (owner *ActorRuntimeOwnerV1) validateActorTaskTypedOwnerBindLockedV1() error {
	if owner == nil || owner.allocator == nil || owner.registry == nil ||
		owner.actorTaskArena == nil || owner.mappingGeneration == 0 ||
		len(owner.runtimeOwnerMapping) != runtimeabi.MemoryTypedOwnerRuntimeMappingBytesV2 {
		return fmt.Errorf("Actor Runtime foundation is incomplete")
	}
	runtimeRowOffset := ActorRuntimeOwnerOrdinalV1 * runtimeabi.RuntimeDomainOwnerSlotBytesV1
	runtimeRowEnd := runtimeRowOffset + runtimeabi.RuntimeDomainOwnerSlotBytesV1
	row := owner.runtimeOwnerMapping[runtimeRowOffset:runtimeRowEnd]
	if runtimeabi.RuntimeDomainOwnerStateV1(
		(*atomic.Uint32)(unsafe.Pointer(&row[0])).Load(),
	) != runtimeabi.RuntimeDomainOwnerActiveV1 ||
		binary.LittleEndian.Uint64(row[8:16]) != owner.mappingGeneration ||
		binary.LittleEndian.Uint64(row[16:24]) != owner.runtimePair.DomainHandle ||
		binary.LittleEndian.Uint64(row[24:32]) != owner.runtimePair.AllocatorAuthority ||
		!bytesEqualDigestV1(row[32:64], ActorRuntimeIntegratedDigestV1) {
		return fmt.Errorf("Actor Runtime owner handle 3 is not ACTIVE and authenticated")
	}
	runtimeSnapshot, runtimeOK := owner.allocator.DomainSnapshotV2(owner.runtimePair)
	if !runtimeOK || runtimeSnapshot.State != runtimeabi.MemoryDomainOpenStateV2 ||
		runtimeSnapshot.Kind != runtimeabi.MemoryDomainExternalV2 ||
		runtimeSnapshot.Owner != owner.runtimeIdentity {
		return fmt.Errorf("Actor Runtime Memory owner pair is not ACTIVE")
	}
	directory := owner.allocator.TypedOwnerDirectorySnapshotV2()
	descriptor := owner.actorTaskArena.DescriptorV2()
	if !directory.Active || directory.Quiescing || directory.BoundMask&1 == 0 ||
		descriptor.ResolverClass != runtimeabi.MemoryTypedOwnerResolverActorTaskV2 ||
		descriptor.OwnerKindMask != 0x00000006 ||
		descriptor.ArenaGeneration != owner.mappingGeneration ||
		descriptor.ArenaBytes != ActorTaskArenaBytesV1 ||
		descriptor.RowBytes != ActorTaskRecordBytesV1 ||
		descriptor.RowCount != ActorTaskRecordCountV1 || descriptor.StateOffset != 8 ||
		descriptor.GenerationOffset != 0 || descriptor.DomainOffset != 464 ||
		descriptor.AuthorityOffset != 472 ||
		descriptor.LayoutDigest != ActorTaskCompositeLayoutDigestV1 ||
		owner.registry.BaseV1() != ActorTaskArenaLogicalBaseV1 {
		return fmt.Errorf("ACTOR_TASK typed-owner bind is not ACTIVE or exact")
	}
	return nil
}

func bytesEqualDigestV1(raw []byte, digest [32]byte) bool {
	return len(raw) == len(digest) && string(raw) == string(digest[:])
}

func (owner *ActorRuntimeOwnerV1) BindActivationTicketV1(
	ordinal uint32,
	domainHandle uint64,
	ownerGeneration uint64,
) error {
	if owner == nil || ordinal >= ActorTaskRecordCountV1 || ownerGeneration == 0 ||
		owner.allocator == nil || owner.registry == nil || owner.tickets[ordinal] == nil {
		return fmt.Errorf("Actor activation-ticket binding identity is invalid")
	}
	owner.mu.Lock()
	defer owner.mu.Unlock()
	record := owner.registry.recordUncheckedV1(ordinal)
	state, _, _, lifecycleOK := DecodeActorLifecycleWordV1(record.Slot.LifecycleWord.Load())
	kind := ActorSlotKindV1(record.Slot.SlotFlags)
	ownedState, _, ownedOK := DecodeActorTaskOwnedControlV1(record.OwnedRegion.Control.Load())
	wantOwnedState := ActorTaskOwnedActorReservedV1
	if kind == ActorSlotKindTaskV1 {
		wantOwnedState = ActorTaskOwnedTaskReservedV1
	} else if ownedState == ActorTaskOwnedActorOwnedV1 {
		wantOwnedState = ActorTaskOwnedActorOwnedV1
	}
	if !lifecycleOK || state != ActorLifecycleInitializingV1 ||
		record.Slot.Generation != ownerGeneration || record.Slot.MemoryDomainHandle == 0 ||
		record.Slot.AllocatorAuthority == 0 || domainHandle != record.Slot.MemoryDomainHandle ||
		(kind != ActorSlotKindActorV1 && kind != ActorSlotKindTaskV1) ||
		!ownedOK || ownedState != wantOwnedState ||
		record.OwnedRegion.OwnerGenerationV1() != ownerGeneration {
		return fmt.Errorf("Actor activation-ticket slot generation mismatch")
	}
	if err := owner.validateActorTaskDomainLockedV1(
		ordinal,
		ownerGeneration,
		kind,
		runtimeabi.MemoryDomainBindingV1{
			DomainHandle:       record.Slot.MemoryDomainHandle,
			AllocatorAuthority: record.Slot.AllocatorAuthority,
		},
	); err != nil {
		return err
	}
	if kind == ActorSlotKindActorV1 && wantOwnedState == ActorTaskOwnedActorOwnedV1 {
		if err := owner.validateActorStatePublicationLockedV2(
			ordinal,
			ownerGeneration,
		); err != nil {
			return err
		}
	}
	return owner.tickets[ordinal].BindActivationV1(
		domainHandle,
		ownerGeneration,
		runtimeabi.ActivationDescriptorDigestBytesV1(),
	)
}

func (owner *ActorRuntimeOwnerV1) PublishActorSlotReadyV1(
	ordinal uint32,
	generation uint64,
	binding ActorProgramBindingV1,
) error {
	if owner == nil || ordinal >= ActorTaskRecordCountV1 || generation == 0 ||
		owner.allocator == nil || owner.registry == nil || owner.tickets[ordinal] == nil ||
		!validActorProgramBindingV1(binding) {
		return fmt.Errorf("Actor/Task READY publication input is invalid")
	}
	owner.mu.Lock()
	defer owner.mu.Unlock()
	record := owner.registry.recordUncheckedV1(ordinal)
	old := record.Slot.LifecycleWord.Load()
	state, flags, activationGeneration, lifecycleOK := DecodeActorLifecycleWordV1(old)
	ownedState, _, ownedOK := DecodeActorTaskOwnedControlV1(record.OwnedRegion.Control.Load())
	wantOwnedState := ActorTaskOwnedActorReservedV1
	if binding.Kind == ActorSlotKindTaskV1 {
		wantOwnedState = ActorTaskOwnedTaskReservedV1
	} else if ownedState == ActorTaskOwnedActorOwnedV1 {
		wantOwnedState = ActorTaskOwnedActorOwnedV1
	}
	waitState, waitKind, _, waiterOK := DecodeActorWaiterWordV1(record.Slot.WaiterWord.Load())
	resultState, completionState, _, completionOK := DecodeTaskCompletionWordV1(
		record.Slot.CompletionWord.Load(),
	)
	wantPayload := actorSlotFoundationPayloadV1{
		SlotFlags:          uint64(binding.Kind),
		MemoryDomainHandle: record.Slot.MemoryDomainHandle,
		AllocatorAuthority: record.Slot.AllocatorAuthority,
	}
	if wantOwnedState == ActorTaskOwnedActorOwnedV1 {
		wantPayload.TypedStateRoot = record.Slot.TypedStateRoot
		wantPayload.StateTypeDigest = record.Slot.StateTypeDigest
		wantPayload.CreatedSequence = record.Slot.CreatedSequence
	}
	if !lifecycleOK || state != ActorLifecycleInitializingV1 || flags != 0 ||
		record.Slot.Generation != generation ||
		record.Slot.MemoryDomainHandle == 0 || record.Slot.AllocatorAuthority == 0 ||
		!ownedOK || ownedState != wantOwnedState ||
		record.OwnedRegion.OwnerGenerationV1() != generation ||
		record.JoinWaiter.JoinGeneration.Load() == 0 ||
		!TaskJoinWaiterPayloadZeroV1(&record.JoinWaiter) ||
		!waiterOK || waitState != ActorWaitIdleV1 || waitKind != ActorWaitNoneV1 ||
		!completionOK || resultState != TaskResultEmptyV1 || completionState != TaskWaitIdleV1 ||
		!actorSlotFoundationPayloadMatchesV1(&record.Slot, wantPayload) {
		return fmt.Errorf("Actor/Task slot is not private INITIALIZING")
	}
	if err := owner.validateActorTaskDomainLockedV1(
		ordinal,
		generation,
		binding.Kind,
		runtimeabi.MemoryDomainBindingV1{
			DomainHandle:       record.Slot.MemoryDomainHandle,
			AllocatorAuthority: record.Slot.AllocatorAuthority,
		},
	); err != nil {
		return err
	}
	if binding.Kind == ActorSlotKindActorV1 &&
		wantOwnedState == ActorTaskOwnedActorOwnedV1 {
		if err := owner.validateActorStatePublicationLockedV2(
			ordinal,
			generation,
		); err != nil {
			return err
		}
	}
	if err := owner.validateActorShadowFoundationLockedV1(ordinal, generation); err != nil {
		return err
	}
	ticket := owner.tickets[ordinal]
	ticketKind, ticketState, ticketGeneration, ticketOK :=
		runtimeabi.UnpackKernelTicketControlV1(ticket.Slot.Control.Load())
	if !ticketOK || ticketKind != runtimeabi.TicketKindActivationV1 ||
		runtimeabi.ActivationTicketStateV1(ticketState) != runtimeabi.ActivationTicketDormantV1 ||
		ticket.Slot.DomainHandle != record.Slot.MemoryDomainHandle ||
		ticket.Slot.OwnerGeneration != generation ||
		ticket.Slot.DescriptorContractDigest != runtimeabi.ActivationDescriptorDigestBytesV1() {
		return fmt.Errorf("Actor/Task activation ticket is not bound DORMANT")
	}
	readyTicket := runtimeabi.EncodeKernelHandleV1(ticketGeneration, ordinal+1)
	record.Slot.ProgramEntryID = binding.EntryID
	record.Slot.ActorTypeDigest = binding.RowDigest
	record.Slot.ActorSlot = ordinal + 1
	record.Slot.ReadyTicket = readyTicket
	ready, _ := EncodeActorLifecycleWordV1(ActorLifecycleReadyV1, 0, activationGeneration)
	if !record.Slot.LifecycleWord.CompareAndSwap(old, ready) {
		record.Slot.ProgramEntryID = 0
		record.Slot.ActorTypeDigest = [32]byte{}
		record.Slot.ActorSlot = 0
		record.Slot.ReadyTicket = 0
		return fmt.Errorf("Actor/Task INITIALIZING-to-READY CAS lost")
	}
	return nil
}

func validActorProgramBindingV1(binding ActorProgramBindingV1) bool {
	if binding.EntryID < 0x1000 || binding.EntryID > 0x1fff ||
		binding.RowDigest == ([32]byte{}) {
		return false
	}
	switch binding.Kind {
	case ActorSlotKindActorV1:
		return binding.Operation == 1
	case ActorSlotKindTaskV1:
		return binding.Operation == 14
	default:
		return false
	}
}

func (owner *ActorRuntimeOwnerV1) RollbackActorSlotFoundationV1(
	ordinal uint32,
	generation uint64,
	kind ActorSlotKindV1,
) error {
	if owner == nil || ordinal >= ActorTaskRecordCountV1 || generation == 0 ||
		(kind != ActorSlotKindActorV1 && kind != ActorSlotKindTaskV1) ||
		owner.registry == nil || owner.actorTaskArena == nil || owner.allocator == nil ||
		owner.tickets[ordinal] == nil {
		return fmt.Errorf("Actor/Task foundation rollback identity is invalid")
	}
	owner.mu.Lock()
	defer owner.mu.Unlock()
	if owner.openSlots == 0 || owner.shadow == nil {
		return fmt.Errorf("Actor/Task foundation rollback accounting is invalid")
	}
	record := owner.registry.recordUncheckedV1(ordinal)
	oldLifecycle := record.Slot.LifecycleWord.Load()
	state, flags, activationGeneration, lifecycleOK := DecodeActorLifecycleWordV1(oldLifecycle)
	ownedState, _, ownedOK := DecodeActorTaskOwnedControlV1(record.OwnedRegion.Control.Load())
	wantOwnedState := ActorTaskOwnedActorReservedV1
	if kind == ActorSlotKindTaskV1 {
		wantOwnedState = ActorTaskOwnedTaskReservedV1
	}
	ticket := owner.tickets[ordinal]
	ticketKind, ticketState, ticketGeneration, ticketOK :=
		runtimeabi.UnpackKernelTicketControlV1(ticket.Slot.Control.Load())
	readyGeneration, readySlotPlusOne, readyOK := runtimeabi.DecodeKernelHandleV1(
		record.Slot.ReadyTicket,
	)
	waitState, waitKind, _, waiterOK := DecodeActorWaiterWordV1(record.Slot.WaiterWord.Load())
	resultState, completionState, _, completionOK := DecodeTaskCompletionWordV1(
		record.Slot.CompletionWord.Load(),
	)
	wantPayload := actorSlotFoundationPayloadV1{
		ReadyTicket:        record.Slot.ReadyTicket,
		ActorSlot:          ordinal + 1,
		ProgramEntryID:     record.Slot.ProgramEntryID,
		SlotFlags:          uint64(kind),
		ActorTypeDigest:    record.Slot.ActorTypeDigest,
		MemoryDomainHandle: record.Slot.MemoryDomainHandle,
		AllocatorAuthority: record.Slot.AllocatorAuthority,
	}
	if !lifecycleOK || state != ActorLifecycleReadyV1 || flags != 0 ||
		record.Slot.Generation != generation || record.Slot.SlotFlags != uint64(kind) ||
		record.Slot.MemoryDomainHandle == 0 || record.Slot.AllocatorAuthority == 0 ||
		!ownedOK || ownedState != wantOwnedState ||
		record.OwnedRegion.OwnerGenerationV1() != generation ||
		record.JoinWaiter.JoinGeneration.Load() == 0 ||
		!TaskJoinWaiterPayloadZeroV1(&record.JoinWaiter) ||
		!waiterOK || waitState != ActorWaitIdleV1 || waitKind != ActorWaitNoneV1 ||
		!completionOK || resultState != TaskResultEmptyV1 || completionState != TaskWaitIdleV1 ||
		record.Slot.ProgramEntryID < 0x1000 || record.Slot.ProgramEntryID > 0x1fff ||
		record.Slot.ActorTypeDigest == ([32]byte{}) ||
		!actorSlotFoundationPayloadMatchesV1(&record.Slot, wantPayload) ||
		!ticketOK || ticketKind != runtimeabi.TicketKindActivationV1 ||
		runtimeabi.ActivationTicketStateV1(ticketState) != runtimeabi.ActivationTicketDormantV1 ||
		ticket.Slot.DomainHandle != record.Slot.MemoryDomainHandle ||
		ticket.Slot.OwnerGeneration != generation ||
		ticket.Slot.DescriptorContractDigest != runtimeabi.ActivationDescriptorDigestBytesV1() ||
		!readyOK ||
		readyGeneration != ticketGeneration || readySlotPlusOne != ordinal+1 {
		return fmt.Errorf("Actor/Task foundation rollback authority mismatch")
	}
	identity, _, _ := actorTaskMemoryIdentityV1(ordinal, generation, kind)
	binding := runtimeabi.MemoryDomainBindingV1{
		DomainHandle:       record.Slot.MemoryDomainHandle,
		AllocatorAuthority: record.Slot.AllocatorAuthority,
	}
	if err := owner.validateActorTaskDomainLockedV1(ordinal, generation, kind, binding); err != nil {
		return err
	}
	if err := owner.validateActorShadowFoundationLockedV1(ordinal, generation); err != nil {
		return err
	}
	if status := owner.actorTaskArena.BeginOwnerCloseV2(identity); status !=
		runtimeabi.MemoryRuntimeV2StatusOK {
		return actorRuntimeMemoryStatusV1("begin Actor/Task foundation close", status)
	}
	status, closeErr := owner.allocator.DomainCloseV2(runtimeabi.MemoryDomainCloseRequestV2{
		Binding: binding,
		Owner:   identity,
	})
	if closeErr != nil {
		return fmt.Errorf("Actor Runtime close Actor/Task foundation: %w", closeErr)
	}
	if status != runtimeabi.MemoryRuntimeV2StatusOK {
		return actorRuntimeMemoryStatusV1("close Actor/Task foundation domain", status)
	}
	if status = owner.actorTaskArena.FinishOwnerCloseV2(identity); status !=
		runtimeabi.MemoryRuntimeV2StatusOK {
		return actorRuntimeMemoryStatusV1("finish Actor/Task foundation close", status)
	}
	record.Slot.AllocatorAuthority = 0
	record.Slot.MemoryDomainHandle = 0
	if err := owner.tickets[ordinal].UnbindActivationV1(); err != nil {
		return fmt.Errorf("unbind Actor/Task activation ticket: %w", err)
	}
	record.Slot.ReadyTicket = 0
	record.Slot.ProgramEntryID = 0
	record.Slot.ActorTypeDigest = [32]byte{}
	record.Slot.ActorSlot = 0
	record.Slot.SlotFlags = 0
	if err := record.OwnedRegion.RollbackReservedOwnedRegionV1(kind); err != nil {
		return err
	}
	closed, _ := EncodeActorLifecycleWordV1(ActorLifecycleClosedV1, 0, activationGeneration)
	if !record.Slot.LifecycleWord.CompareAndSwap(oldLifecycle, closed) {
		return fmt.Errorf("Actor/Task foundation READY-to-CLOSED CAS lost")
	}
	if generation != math.MaxUint64 &&
		activationGeneration != actorLifecycleGenerationMaxV1 {
		if err := owner.shadow.advanceFreeRowGenerationV1(
			ordinal,
			generation,
			generation+1,
		); err != nil {
			return err
		}
	}
	if err := owner.registry.recycleClosedSlotV1(ordinal, generation); err != nil {
		return err
	}
	owner.openSlots--
	return nil
}

func (owner *ActorRuntimeOwnerV1) ActivationTicketStateV1(
	ordinal uint32,
) (runtimeabi.ActivationTicketStateV1, uint32, error) {
	if owner == nil || ordinal >= ActorTaskRecordCountV1 || owner.tickets[ordinal] == nil {
		return 0, 0, fmt.Errorf("Actor activation-ticket ordinal is invalid")
	}
	kind, state, generation, ok := runtimeabi.UnpackKernelTicketControlV1(
		owner.tickets[ordinal].Slot.Control.Load(),
	)
	if !ok || kind != runtimeabi.TicketKindActivationV1 {
		return 0, 0, fmt.Errorf("Actor activation-ticket control is corrupt")
	}
	return runtimeabi.ActivationTicketStateV1(state), generation, nil
}

func (owner *ActorRuntimeOwnerV1) schedulerActivationTicketV2(
	ordinal uint32,
	actorGeneration uint64,
) (*runtimeabi.KernelTicketV1, error) {
	if owner == nil || ordinal >= ActorTaskRecordCountV1 || actorGeneration == 0 ||
		owner.registry == nil || owner.tickets[ordinal] == nil {
		return nil, fmt.Errorf("Actor scheduler activation-ticket identity is invalid")
	}
	owner.mu.Lock()
	defer owner.mu.Unlock()
	record := owner.registry.recordUncheckedV1(ordinal)
	state, flags, _, lifecycleOK := DecodeActorLifecycleWordV1(
		record.Slot.LifecycleWord.Load(),
	)
	ticket := owner.tickets[ordinal]
	kind, ticketState, ticketGeneration, ticketOK :=
		runtimeabi.UnpackKernelTicketControlV1(ticket.Slot.Control.Load())
	handleGeneration, slotPlusOne, handleOK := runtimeabi.DecodeKernelHandleV1(
		record.Slot.ReadyTicket,
	)
	if !lifecycleOK || state != ActorLifecycleReadyV1 || flags != 0 ||
		record.Slot.Generation != actorGeneration || record.Slot.ActorSlot != ordinal+1 ||
		record.Slot.MemoryDomainHandle == 0 || record.Slot.AllocatorAuthority == 0 ||
		!ticketOK || kind != runtimeabi.TicketKindActivationV1 ||
		runtimeabi.ActivationTicketStateV1(ticketState) !=
			runtimeabi.ActivationTicketDormantV1 ||
		!handleOK || handleGeneration != ticketGeneration || slotPlusOne != ordinal+1 ||
		ticket.Slot.DomainHandle != record.Slot.MemoryDomainHandle ||
		ticket.Slot.OwnerGeneration != actorGeneration ||
		ticket.Slot.DescriptorContractDigest !=
			runtimeabi.ActivationDescriptorDigestBytesV1() ||
		ticket.Slot.DescriptorStorage != ([96]byte{}) ||
		ticket.Slot.Flags.Load() != 0 || ticket.Slot.ResultEpoch.Load() != 0 ||
		ticket.Slot.CancelWord.Load() != uint64(ticketGeneration)<<32 {
		return nil, fmt.Errorf("Actor scheduler activation ticket is not exact DORMANT")
	}
	if err := owner.validateActorTaskDomainLockedV1(
		ordinal,
		actorGeneration,
		ActorSlotKindActorV1,
		runtimeabi.MemoryDomainBindingV1{
			DomainHandle:       record.Slot.MemoryDomainHandle,
			AllocatorAuthority: record.Slot.AllocatorAuthority,
		},
	); err != nil {
		return nil, err
	}
	return ticket, nil
}

func actorRuntimeMemoryStatusV1(
	operation string,
	status runtimeabi.MemoryRuntimeV2StatusCode,
) error {
	return fmt.Errorf("Actor Runtime %s failed with Memory status %d", operation, status)
}

func mustActorRuntimeDigestV1(value string) [32]byte {
	raw, err := hex.DecodeString(value)
	if err != nil || len(raw) != 32 {
		panic("actorsrt: invalid architecture digest " + value)
	}
	var digest [32]byte
	copy(digest[:], raw)
	return digest
}
