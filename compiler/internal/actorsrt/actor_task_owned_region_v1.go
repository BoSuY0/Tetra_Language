package actorsrt

import (
	"crypto/sha256"
	"encoding/binary"
	"fmt"
	"sync"
	"sync/atomic"
	"unsafe"

	"tetra_language/compiler/internal/runtimeabi"
)

const (
	ActorTaskOwnedRegionBytesV1  = 256
	ActorTaskOwnedRegionAlignV1  = 64
	ActorTaskOwnedRegionOffsetV1 = 640

	StateTaskClassCapBytesV1    uint64 = 536_870_912
	StateTaskRelationBytesV1    uint64 = 67_108_864
	StateTaskCompositeBytesV1   uint64 = 1_048_576
	StateTaskStructuredBytesV1  uint64 = 46_153_728
	StateTaskFixedBytesV1       uint64 = 114_311_168
	StateTaskDynamicCapBytesV1  uint64 = 422_559_744
	ActorTaskObjectDynamicMaxV1 uint64 = 8_388_608
	actorTaskOwnedEpochMaxV1           = uint64(1<<56) - 1
)

const actorTaskOwnedRegionLayoutJSONV1 = `{
  "align_bytes": 64,
  "component_offset": 640,
  "control": {"epoch_bits":"8..63","state_bits":"0..7","wrap_forbidden":true},
  "fixed_state_task_ledger": {
    "class_cap_bytes": 536870912,
    "composite_bytes": 1048576,
    "dynamic_cap_bytes": 422559744,
    "fixed_bytes": 114311168,
    "relation_bytes": 67108864,
    "structured_bytes": 46153728
  },
  "schema": "tetra.actor.actor-task-owned-region-layout.v1",
  "size_bytes": 256,
  "states": [
    "EMPTY",
    "ACTOR_RESERVED",
    "ACTOR_ALLOCATED",
    "ACTOR_INITIALIZING",
    "ACTOR_INITIALIZED",
    "ACTOR_OWNED",
    "TASK_RESERVED",
    "TASK_BOTH_ALLOCATED",
    "TASK_OWNED",
    "TASK_FINALIZING",
    "TASK_RESULT_OWNED",
    "DROPPING",
    "ROLLING_BACK",
    "DOMAIN_CLOSE_REQUESTED",
    "DOMAIN_CLOSE_CLAIMED",
    "RETIRED"
  ],
  "target": "linux-x64",
  "variants": {
    "actor": {
      "allocation_offset": 56,
      "generation_offset": 8,
      "owner_digest_offset": 192,
      "reserved_zero_offset": 224
    },
    "task": {
      "generation_offset": 8,
      "owner_digest_offset": 224,
      "payload_allocation_offset": 48,
      "result_allocation_offset": 88
    }
  },
  "version": 1
}
`

func ActorTaskOwnedRegionLayoutJSONV1() []byte {
	return []byte(actorTaskOwnedRegionLayoutJSONV1)
}

type ActorTaskOwnedStateV1 uint8

const (
	ActorTaskOwnedEmptyV1 ActorTaskOwnedStateV1 = iota
	ActorTaskOwnedActorReservedV1
	ActorTaskOwnedActorAllocatedV1
	ActorTaskOwnedActorInitializingV1
	ActorTaskOwnedActorInitializedV1
	ActorTaskOwnedActorOwnedV1
	ActorTaskOwnedTaskReservedV1
	ActorTaskOwnedTaskBothAllocatedV1
	ActorTaskOwnedTaskOwnedV1
	ActorTaskOwnedTaskFinalizingV1
	ActorTaskOwnedTaskResultOwnedV1
	ActorTaskOwnedDroppingV1
	ActorTaskOwnedRollingBackV1
	ActorTaskOwnedDomainCloseRequestedV1
	ActorTaskOwnedDomainCloseClaimedV1
	ActorTaskOwnedRetiredV1
)

// ActorTaskOwnedRegionV1 stores one of the exact Actor or Task physical
// variants. Payload is addressed only after Control authenticates its variant.
type ActorTaskOwnedRegionV1 struct {
	Control atomic.Uint64
	Payload [248]byte
}

var (
	_ [ActorTaskOwnedRegionBytesV1 - int(unsafe.Sizeof(ActorTaskOwnedRegionV1{}))]byte
	_ [int(unsafe.Sizeof(ActorTaskOwnedRegionV1{})) - ActorTaskOwnedRegionBytesV1]byte
	_ [8 - int(unsafe.Offsetof(ActorTaskOwnedRegionV1{}.Payload))]byte
	_ [int(unsafe.Offsetof(ActorTaskOwnedRegionV1{}.Payload)) - 8]byte
)

func EncodeActorTaskOwnedControlV1(state ActorTaskOwnedStateV1, epoch uint64) (uint64, error) {
	if state > ActorTaskOwnedRetiredV1 || epoch > actorTaskOwnedEpochMaxV1 ||
		(state != ActorTaskOwnedEmptyV1 && epoch == 0) {
		return 0, fmt.Errorf("ActorTaskOwnedRegion control is invalid")
	}
	return epoch<<8 | uint64(state), nil
}

func DecodeActorTaskOwnedControlV1(word uint64) (ActorTaskOwnedStateV1, uint64, bool) {
	state := ActorTaskOwnedStateV1(word & 0xff)
	epoch := word >> 8
	if state > ActorTaskOwnedRetiredV1 || epoch > actorTaskOwnedEpochMaxV1 ||
		(state != ActorTaskOwnedEmptyV1 && epoch == 0) {
		return 0, 0, false
	}
	return state, epoch, true
}

func (region *ActorTaskOwnedRegionV1) ReserveActorOwnedRegionV1(generation uint64) error {
	return region.reserveOwnedRegionV1(ActorTaskOwnedActorReservedV1, generation)
}

func (region *ActorTaskOwnedRegionV1) ReserveTaskOwnedRegionV1(generation uint64) error {
	return region.reserveOwnedRegionV1(ActorTaskOwnedTaskReservedV1, generation)
}

func (region *ActorTaskOwnedRegionV1) reserveOwnedRegionV1(
	reserved ActorTaskOwnedStateV1,
	generation uint64,
) error {
	if region == nil || generation == 0 || !ActorTaskOwnedPayloadZeroV1(region) ||
		(reserved != ActorTaskOwnedActorReservedV1 && reserved != ActorTaskOwnedTaskReservedV1) {
		return fmt.Errorf("ActorTaskOwnedRegion reservation input is invalid")
	}
	old := region.Control.Load()
	state, epoch, ok := DecodeActorTaskOwnedControlV1(old)
	if !ok || state != ActorTaskOwnedEmptyV1 {
		return fmt.Errorf("ActorTaskOwnedRegion is not EMPTY")
	}
	if epoch == actorTaskOwnedEpochMaxV1 {
		retired, _ := EncodeActorTaskOwnedControlV1(ActorTaskOwnedRetiredV1, epoch)
		if !region.Control.CompareAndSwap(old, retired) {
			return fmt.Errorf("ActorTaskOwnedRegion retirement CAS lost")
		}
		return fmt.Errorf("ActorTaskOwnedRegion epoch is exhausted")
	}
	next, _ := EncodeActorTaskOwnedControlV1(reserved, epoch+1)
	if !region.Control.CompareAndSwap(old, next) {
		return fmt.Errorf("ActorTaskOwnedRegion reserve CAS lost")
	}
	binary.LittleEndian.PutUint64(region.Payload[0:8], generation)
	return nil
}

func (region *ActorTaskOwnedRegionV1) OwnerGenerationV1() uint64 {
	if region == nil {
		return 0
	}
	return binary.LittleEndian.Uint64(region.Payload[0:8])
}

func (region *ActorTaskOwnedRegionV1) RollbackReservedOwnedRegionV1(kind ActorSlotKindV1) error {
	if region == nil || (kind != ActorSlotKindActorV1 && kind != ActorSlotKindTaskV1) {
		return fmt.Errorf("ActorTaskOwnedRegion rollback kind is invalid")
	}
	old := region.Control.Load()
	state, epoch, ok := DecodeActorTaskOwnedControlV1(old)
	want := ActorTaskOwnedActorReservedV1
	if kind == ActorSlotKindTaskV1 {
		want = ActorTaskOwnedTaskReservedV1
	}
	if !ok || state != want {
		return fmt.Errorf("ActorTaskOwnedRegion reserved variant mismatch")
	}
	region.Payload = [248]byte{}
	empty, _ := EncodeActorTaskOwnedControlV1(ActorTaskOwnedEmptyV1, epoch)
	if !region.Control.CompareAndSwap(old, empty) {
		return fmt.Errorf("ActorTaskOwnedRegion rollback CAS lost")
	}
	return nil
}

func ActorTaskOwnedPayloadZeroV1(region *ActorTaskOwnedRegionV1) bool {
	if region == nil {
		return false
	}
	for _, value := range region.Payload {
		if value != 0 {
			return false
		}
	}
	return true
}

func (region *ActorTaskOwnedRegionV1) CompareAndSwapOwnedStateV1(
	from ActorTaskOwnedStateV1,
	to ActorTaskOwnedStateV1,
	epoch uint64,
) error {
	if region == nil || to == ActorTaskOwnedEmptyV1 ||
		!validActorTaskOwnedTransitionV1(from, to) {
		return fmt.Errorf("ActorTaskOwnedRegion state transition is invalid")
	}
	old, err := EncodeActorTaskOwnedControlV1(from, epoch)
	if err != nil {
		return err
	}
	next, err := EncodeActorTaskOwnedControlV1(to, epoch)
	if err != nil {
		return err
	}
	if !region.Control.CompareAndSwap(old, next) {
		return fmt.Errorf("ActorTaskOwnedRegion full-control CAS lost")
	}
	return nil
}

func validActorTaskOwnedTransitionV1(from, to ActorTaskOwnedStateV1) bool {
	switch from {
	case ActorTaskOwnedActorReservedV1:
		return to == ActorTaskOwnedActorAllocatedV1 || to == ActorTaskOwnedEmptyV1
	case ActorTaskOwnedActorAllocatedV1:
		return to == ActorTaskOwnedActorInitializingV1 || to == ActorTaskOwnedRollingBackV1
	case ActorTaskOwnedActorInitializingV1:
		return to == ActorTaskOwnedActorInitializedV1 || to == ActorTaskOwnedRollingBackV1
	case ActorTaskOwnedActorInitializedV1:
		return to == ActorTaskOwnedActorOwnedV1 || to == ActorTaskOwnedRollingBackV1
	case ActorTaskOwnedActorOwnedV1, ActorTaskOwnedTaskResultOwnedV1:
		return to == ActorTaskOwnedDroppingV1
	case ActorTaskOwnedTaskReservedV1:
		return to == ActorTaskOwnedTaskBothAllocatedV1 || to == ActorTaskOwnedEmptyV1
	case ActorTaskOwnedTaskBothAllocatedV1:
		return to == ActorTaskOwnedTaskOwnedV1 || to == ActorTaskOwnedRollingBackV1
	case ActorTaskOwnedTaskOwnedV1:
		return to == ActorTaskOwnedTaskFinalizingV1
	case ActorTaskOwnedTaskFinalizingV1:
		return to == ActorTaskOwnedTaskResultOwnedV1 || to == ActorTaskOwnedDroppingV1
	case ActorTaskOwnedDroppingV1, ActorTaskOwnedRollingBackV1:
		return to == ActorTaskOwnedDomainCloseRequestedV1
	case ActorTaskOwnedDomainCloseRequestedV1:
		return to == ActorTaskOwnedDomainCloseClaimedV1
	case ActorTaskOwnedDomainCloseClaimedV1:
		return to == ActorTaskOwnedEmptyV1
	default:
		return false
	}
}

func (region *ActorTaskOwnedRegionV1) SetActorAllocationV1(
	generation uint64,
	allocation runtimeabi.MemoryRawAllocationV1,
) error {
	if region == nil || generation == 0 || region.OwnerGenerationV1() != generation ||
		allocation == (runtimeabi.MemoryRawAllocationV1{}) {
		return fmt.Errorf("Actor owned allocation identity is invalid")
	}
	state, _, ok := DecodeActorTaskOwnedControlV1(region.Control.Load())
	if !ok || state != ActorTaskOwnedActorReservedV1 {
		return fmt.Errorf("Actor owned region is not ACTOR_RESERVED")
	}
	encodeMemoryRawAllocationV1(region.Payload[48:88], allocation)
	return nil
}

func (region *ActorTaskOwnedRegionV1) SetTaskAllocationsV1(
	generation uint64,
	payload runtimeabi.MemoryRawAllocationV1,
	result runtimeabi.MemoryRawAllocationV1,
) error {
	if region == nil || generation == 0 || region.OwnerGenerationV1() != generation ||
		payload == (runtimeabi.MemoryRawAllocationV1{}) ||
		result == (runtimeabi.MemoryRawAllocationV1{}) {
		return fmt.Errorf("Task owned allocation identity is invalid")
	}
	state, _, ok := DecodeActorTaskOwnedControlV1(region.Control.Load())
	if !ok || state != ActorTaskOwnedTaskReservedV1 {
		return fmt.Errorf("Task owned region is not TASK_RESERVED")
	}
	encodeMemoryRawAllocationV1(region.Payload[40:80], payload)
	encodeMemoryRawAllocationV1(region.Payload[80:120], result)
	return nil
}

func encodeMemoryRawAllocationV1(out []byte, allocation runtimeabi.MemoryRawAllocationV1) {
	binary.LittleEndian.PutUint64(out[0:8], allocation.PayloadPtr)
	binary.LittleEndian.PutUint64(out[8:16], allocation.Token)
	binary.LittleEndian.PutUint64(out[16:24], allocation.UsableBytes)
	binary.LittleEndian.PutUint64(out[24:32], allocation.DomainHandle)
	binary.LittleEndian.PutUint64(out[32:40], allocation.AllocatorAuthority)
}

func ActorTaskOwnedDigestV1(
	region *ActorTaskOwnedRegionV1,
	kind ActorSlotKindV1,
) ([32]byte, error) {
	if region == nil || (kind != ActorSlotKindActorV1 && kind != ActorSlotKindTaskV1) {
		return [32]byte{}, fmt.Errorf("ActorTaskOwnedRegion digest kind is invalid")
	}
	row := make([]byte, ActorTaskOwnedRegionBytesV1)
	copy(row[8:], region.Payload[:])
	domain := "tetra.actor.actor-owned-region.v1\x00"
	ownerOffset := 192
	if kind == ActorSlotKindTaskV1 {
		domain = "tetra.actor.task-owned-region.v1\x00"
		ownerOffset = 224
	}
	for index := ownerOffset; index < ownerOffset+32; index++ {
		row[index] = 0
	}
	return sha256.Sum256(append([]byte(domain), row...)), nil
}

type StateTaskDynamicClassV1 uint8

const (
	StateTaskDynamicActorStateV1 StateTaskDynamicClassV1 = iota + 1
	StateTaskDynamicTaskPayloadV1
	StateTaskDynamicTaskResultV1
)

type StateTaskFixedClassV1 uint8

const (
	StateTaskFixedRelationV1 StateTaskFixedClassV1 = iota + 1
	StateTaskFixedCompositeV1
	StateTaskFixedStructuredV1
)

type StateTaskLedgerSnapshotV1 struct {
	ClassCapBytes    uint64
	RelationBytes    uint64
	CompositeBytes   uint64
	StructuredBytes  uint64
	FixedBytes       uint64
	DynamicCapBytes  uint64
	DynamicUsedBytes uint64
	ActorStateBytes  uint64
	TaskPayloadBytes uint64
	TaskResultBytes  uint64
	FixedSealed      bool
}

type StateTaskLedgerV1 struct {
	mu          sync.Mutex
	fixed       [4]uint64
	dynamic     [4]uint64
	used        uint64
	fixedSealed bool
}

func NewStateTaskLedgerV1() (*StateTaskLedgerV1, error) {
	ledger, err := newStateTaskLedgerV1(stateTaskLedgerBuildConfigV1{})
	if err != nil {
		return nil, err
	}
	return ledger, nil
}

type stateTaskLedgerBuildConfigV1 struct {
	failBefore StateTaskFixedClassV1
	onRollback func(StateTaskFixedClassV1)
}

func newStateTaskLedgerV1(
	config stateTaskLedgerBuildConfigV1,
) (*StateTaskLedgerV1, error) {
	if StateTaskRelationBytesV1+StateTaskCompositeBytesV1+StateTaskStructuredBytesV1 !=
		StateTaskFixedBytesV1 || StateTaskFixedBytesV1+StateTaskDynamicCapBytesV1 !=
		StateTaskClassCapBytesV1 {
		return nil, fmt.Errorf("STATE_TASK fixed ledger does not conserve its class cap")
	}
	if config.failBefore > StateTaskFixedStructuredV1 {
		return nil, fmt.Errorf("STATE_TASK fixed fault point is invalid")
	}
	ledger := &StateTaskLedgerV1{}
	order := [...]StateTaskFixedClassV1{
		StateTaskFixedRelationV1,
		StateTaskFixedCompositeV1,
		StateTaskFixedStructuredV1,
	}
	for _, class := range order {
		if config.failBefore == class {
			ledger.rollbackFixedReservationsV1(order[:], config.onRollback)
			return ledger, fmt.Errorf("STATE_TASK fixed subledger %d reservation failed", class)
		}
		ledger.fixed[class] = stateTaskFixedClassBytesV1(class)
	}
	ledger.fixedSealed = true
	return ledger, nil
}

func stateTaskFixedClassBytesV1(class StateTaskFixedClassV1) uint64 {
	switch class {
	case StateTaskFixedRelationV1:
		return StateTaskRelationBytesV1
	case StateTaskFixedCompositeV1:
		return StateTaskCompositeBytesV1
	case StateTaskFixedStructuredV1:
		return StateTaskStructuredBytesV1
	default:
		return 0
	}
}

func (ledger *StateTaskLedgerV1) rollbackFixedReservationsV1(
	order []StateTaskFixedClassV1,
	onRollback func(StateTaskFixedClassV1),
) {
	for index := len(order) - 1; index >= 0; index-- {
		class := order[index]
		if ledger.fixed[class] == 0 {
			continue
		}
		ledger.fixed[class] = 0
		if onRollback != nil {
			onRollback(class)
		}
	}
}

func (ledger *StateTaskLedgerV1) ReserveDynamicV1(
	class StateTaskDynamicClassV1,
	bytes uint64,
) error {
	if ledger == nil || class < StateTaskDynamicActorStateV1 || class > StateTaskDynamicTaskResultV1 ||
		bytes == 0 {
		return fmt.Errorf("STATE_TASK dynamic reservation is invalid")
	}
	ledger.mu.Lock()
	defer ledger.mu.Unlock()
	if !ledger.fixedSealed {
		return fmt.Errorf("STATE_TASK fixed subledgers are not sealed")
	}
	if bytes > StateTaskDynamicCapBytesV1-ledger.used {
		return fmt.Errorf("STATE_TASK dynamic class cap exceeded")
	}
	ledger.dynamic[class] += bytes
	ledger.used += bytes
	return nil
}

func (ledger *StateTaskLedgerV1) ReleaseDynamicV1(
	class StateTaskDynamicClassV1,
	bytes uint64,
) error {
	if ledger == nil || class < StateTaskDynamicActorStateV1 || class > StateTaskDynamicTaskResultV1 ||
		bytes == 0 {
		return fmt.Errorf("STATE_TASK dynamic release is invalid")
	}
	ledger.mu.Lock()
	defer ledger.mu.Unlock()
	if !ledger.fixedSealed {
		return fmt.Errorf("STATE_TASK fixed subledgers are not sealed")
	}
	if ledger.dynamic[class] < bytes || ledger.used < bytes {
		return fmt.Errorf("STATE_TASK dynamic release underflow")
	}
	ledger.dynamic[class] -= bytes
	ledger.used -= bytes
	return nil
}

func (ledger *StateTaskLedgerV1) SnapshotV1() StateTaskLedgerSnapshotV1 {
	if ledger == nil {
		return StateTaskLedgerSnapshotV1{}
	}
	ledger.mu.Lock()
	defer ledger.mu.Unlock()
	fixedBytes := ledger.fixed[StateTaskFixedRelationV1] +
		ledger.fixed[StateTaskFixedCompositeV1] +
		ledger.fixed[StateTaskFixedStructuredV1]
	dynamicCapBytes := uint64(0)
	if ledger.fixedSealed {
		dynamicCapBytes = StateTaskDynamicCapBytesV1
	}
	return StateTaskLedgerSnapshotV1{
		ClassCapBytes:    StateTaskClassCapBytesV1,
		RelationBytes:    ledger.fixed[StateTaskFixedRelationV1],
		CompositeBytes:   ledger.fixed[StateTaskFixedCompositeV1],
		StructuredBytes:  ledger.fixed[StateTaskFixedStructuredV1],
		FixedBytes:       fixedBytes,
		DynamicCapBytes:  dynamicCapBytes,
		DynamicUsedBytes: ledger.used,
		ActorStateBytes:  ledger.dynamic[StateTaskDynamicActorStateV1],
		TaskPayloadBytes: ledger.dynamic[StateTaskDynamicTaskPayloadV1],
		TaskResultBytes:  ledger.dynamic[StateTaskDynamicTaskResultV1],
		FixedSealed:      ledger.fixedSealed,
	}
}
