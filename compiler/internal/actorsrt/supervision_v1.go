package actorsrt

import (
	"bytes"
	"errors"
	"fmt"
	"math"
	"sort"
	"sync"

	"tetra_language/compiler/internal/runtimeabi"
)

var (
	ErrSupervisorRestartIntensityV1 = errors.New("actor supervisor restart intensity exceeded")
	ErrSupervisorResourceLimitV1    = errors.New("actor supervisor resource limit reached")
	ErrSupervisorRegistryFullV1     = errors.New("actor supervisor registry is full")
	ErrSupervisorRegistryStaleV1    = errors.New("actor supervisor registry handle is stale")
)

// SupervisorStateV1 models the state owned by one sealed supervisor turn.
// Callers must not copy a live value.
type SupervisorStateV1 struct {
	Header   runtimeabi.SupervisorSpecHeaderV1
	Children []runtimeabi.SupervisorChildSpecV1
	Runtime  runtimeabi.SupervisorRuntimeV1
	Slots    [runtimeabi.SupervisorMaxChildrenV1]runtimeabi.SupervisorChildRuntimeSlotV1
}

func NewSupervisorStateV1(
	header runtimeabi.SupervisorSpecHeaderV1,
	children []runtimeabi.SupervisorChildSpecV1,
	supervisor runtimeabi.ActorRefV1,
	parent runtimeabi.ActorRefV1,
) (*SupervisorStateV1, error) {
	if err := runtimeabi.ValidateSupervisorSpecV1(header, children); err != nil {
		return nil, err
	}
	if !validSupervisorActorRefV1(supervisor) ||
		parent != (runtimeabi.ActorRefV1{}) && !validSupervisorActorRefV1(parent) {
		return nil, fmt.Errorf("actor supervisor identity is invalid")
	}
	state := &SupervisorStateV1{
		Header:   header,
		Children: append([]runtimeabi.SupervisorChildSpecV1(nil), children...),
		Runtime: runtimeabi.SupervisorRuntimeV1{
			Lifecycle:     uint64(runtimeabi.SupervisorLifecycleStartingV1),
			SupervisorRef: supervisor,
			ParentRef:     parent,
			SpecDigest:    header.SpecDigest,
			Strategy:      header.Strategy,
			ChildCount:    header.ChildCount,
			Generation:    1,
		},
	}
	if err := state.ValidateV1(); err != nil {
		return nil, err
	}
	return state, nil
}

func (state *SupervisorStateV1) PublishChildV1(
	ordinal uint32,
	ref runtimeabi.ActorRefV1,
	monitor runtimeabi.RelationHandleV1,
	incarnation uint64,
) error {
	if err := state.validateOrdinalV1(ordinal); err != nil {
		return err
	}
	_, kind, _, ok := runtimeabi.DecodeRelationHandleV1(monitor)
	bit := uint64(1) << ordinal
	if !validSupervisorActorRefV1(ref) || !ok ||
		kind != runtimeabi.RelationKindMonitorV1 || incarnation == 0 ||
		state.Slots[ordinal] != (runtimeabi.SupervisorChildRuntimeSlotV1{}) ||
		state.Runtime.ChildLiveBitmap&bit != 0 || state.Runtime.ChildRetiredBitmap&bit != 0 {
		return fmt.Errorf("actor supervisor child publication is invalid")
	}
	state.Slots[ordinal] = runtimeabi.SupervisorChildRuntimeSlotV1{
		ChildRef: ref, MonitorHandle: monitor, Incarnation: incarnation,
	}
	state.Runtime.ChildLiveBitmap |= bit
	return state.ValidateV1()
}

// HandleChildDownV1 consumes only the exact current ActorRef, monitor and
// immutable incarnation triple. A stale event is diagnosed by false and does
// not mutate state.
func (state *SupervisorStateV1) HandleChildDownV1(
	ordinal uint32,
	ref runtimeabi.ActorRefV1,
	monitor runtimeabi.RelationHandleV1,
	incarnation uint64,
	normal bool,
) (bool, error) {
	if err := state.validateOrdinalV1(ordinal); err != nil {
		return false, err
	}
	bit := uint64(1) << ordinal
	slot := state.Slots[ordinal]
	if state.Runtime.ChildLiveBitmap&bit == 0 || slot.ChildRef != ref ||
		slot.MonitorHandle != monitor || slot.Incarnation != incarnation {
		return false, nil
	}
	_, kind, _, ok := runtimeabi.DecodeRelationHandleV1(monitor)
	if !ok || kind != runtimeabi.RelationKindMonitorV1 {
		return false, nil
	}
	state.Slots[ordinal] = runtimeabi.SupervisorChildRuntimeSlotV1{}
	state.Runtime.ChildLiveBitmap &^= bit
	state.Runtime.StableSinceNS = 0
	policy := runtimeabi.SupervisorRestartPolicyV1(state.Children[ordinal].RestartPolicy)
	restart := policy == runtimeabi.SupervisorRestartPermanentV1 ||
		policy == runtimeabi.SupervisorRestartTransientV1 && !normal
	if restart {
		state.Runtime.PendingFailureBitmap |= bit
	} else {
		state.Runtime.ChildRetiredBitmap |= bit
	}
	return true, state.ValidateV1()
}

func (state *SupervisorStateV1) MergePendingFailuresV1() error {
	if state == nil {
		return fmt.Errorf("nil actor supervisor")
	}
	mask := state.validBitmapMaskV1()
	pending := state.Runtime.PendingFailureBitmap & mask &^ state.Runtime.ChildRetiredBitmap
	if pending == 0 {
		return nil
	}
	union := pending | state.Runtime.ChildRestartBitmap
	switch runtimeabi.SupervisorStrategyV1(state.Runtime.Strategy) {
	case runtimeabi.SupervisorStrategyOneForOneV1:
		state.Runtime.ChildRestartBitmap = union
	case runtimeabi.SupervisorStrategyRestForOneV1:
		first := lowestSupervisorBitV1(union)
		suffix := mask &^ (uint64(1)<<first - 1)
		state.Runtime.ChildRestartBitmap = suffix &^ state.Runtime.ChildRetiredBitmap
	default:
		return fmt.Errorf("actor supervisor strategy is invalid")
	}
	state.Runtime.PendingFailureBitmap = 0
	if state.Runtime.BatchEpoch == math.MaxUint64 {
		state.Runtime.Lifecycle = uint64(runtimeabi.SupervisorLifecycleEscalatingV1)
		state.Runtime.DiagnosticState = 4
		return ErrSupervisorResourceLimitV1
	}
	state.Runtime.BatchEpoch++
	state.Runtime.Lifecycle = uint64(runtimeabi.SupervisorLifecycleStoppingChildrenV1)
	state.Runtime.DiagnosticState = 2
	return state.ValidateV1()
}

func (state *SupervisorStateV1) StopOrderV1() []uint32 {
	if state == nil {
		return nil
	}
	bits := state.Runtime.ChildRestartBitmap & state.Runtime.ChildLiveBitmap &
		state.validBitmapMaskV1()
	result := make([]uint32, 0, state.Runtime.ChildCount)
	for ordinal := int(state.Runtime.ChildCount) - 1; ordinal >= 0; ordinal-- {
		if bits&(uint64(1)<<uint32(ordinal)) != 0 {
			result = append(result, uint32(ordinal))
		}
	}
	return result
}

func (state *SupervisorStateV1) RestartOrderV1() []uint32 {
	if state == nil {
		return nil
	}
	bits := state.Runtime.ChildRestartBitmap &^ state.Runtime.ChildRetiredBitmap &
		state.validBitmapMaskV1()
	result := make([]uint32, 0, state.Runtime.ChildCount)
	for ordinal := uint32(0); ordinal < state.Runtime.ChildCount; ordinal++ {
		if bits&(uint64(1)<<ordinal) != 0 {
			result = append(result, ordinal)
		}
	}
	return result
}

func (state *SupervisorStateV1) RecordReplacementStartV1(nowNS uint64) error {
	if state == nil {
		return fmt.Errorf("nil actor supervisor")
	}
	sequence := state.Runtime.RestartSequence
	index := sequence % uint64(len(state.Runtime.RestartTimestampsNS))
	if state.Runtime.RestartCount < uint32(len(state.Runtime.RestartTimestampsNS)) {
		state.Runtime.RestartTimestampsNS[index] = nowNS
		state.Runtime.RestartCount++
	} else {
		oldest := state.Runtime.RestartTimestampsNS[index]
		if nowNS < oldest {
			state.Runtime.Lifecycle = uint64(runtimeabi.SupervisorLifecycleEscalatingV1)
			state.Runtime.DiagnosticState = 4
			return fmt.Errorf("actor supervisor monotonic clock moved backwards")
		}
		if nowNS-oldest < 10_000_000_000 {
			state.Runtime.Lifecycle = uint64(runtimeabi.SupervisorLifecycleEscalatingV1)
			state.Runtime.DiagnosticState = 4
			return ErrSupervisorRestartIntensityV1
		}
		state.Runtime.RestartTimestampsNS[index] = nowNS
	}
	if sequence == math.MaxUint64 {
		state.Runtime.Lifecycle = uint64(runtimeabi.SupervisorLifecycleEscalatingV1)
		state.Runtime.DiagnosticState = 4
		return ErrSupervisorResourceLimitV1
	}
	state.Runtime.RestartSequence++
	state.Runtime.StableSinceNS = 0
	return nil
}

func (state *SupervisorStateV1) MarkRequiredChildrenRunningV1(nowNS uint64) bool {
	if state == nil ||
		state.requiredChildMaskV1()&state.Runtime.ChildLiveBitmap != state.requiredChildMaskV1() {
		return false
	}
	if state.Runtime.StableSinceNS == 0 {
		state.Runtime.StableSinceNS = nowNS
		return false
	}
	if nowNS < state.Runtime.StableSinceNS || nowNS-state.Runtime.StableSinceNS < 60_000_000_000 {
		return false
	}
	state.Runtime.RestartCount = 0
	state.Runtime.RestartSequence = 0
	for index := range state.Runtime.RestartTimestampsNS {
		state.Runtime.RestartTimestampsNS[index] = 0
	}
	return true
}

func (state *SupervisorStateV1) NextFactoryCallSequenceV1(nestedSupervisor bool) (uint64, error) {
	if state == nil {
		return 0, fmt.Errorf("nil actor supervisor")
	}
	if nestedSupervisor {
		return 0, nil
	}
	if state.Runtime.FactoryCallSequence == math.MaxUint64 {
		state.Runtime.Lifecycle = uint64(runtimeabi.SupervisorLifecycleEscalatingV1)
		state.Runtime.DiagnosticState = 4
		return 0, ErrSupervisorResourceLimitV1
	}
	state.Runtime.FactoryCallSequence++
	return state.Runtime.FactoryCallSequence, nil
}

func (state *SupervisorStateV1) ChildDeadlineV1(
	ordinal uint32,
	deadlineNS uint64,
	observedNS uint64,
	actorRuntimePhysicalABIDigest [32]byte,
) (runtimeabi.SupervisorFailStopDiagnosticV1, error) {
	if err := state.validateOrdinalV1(ordinal); err != nil {
		return runtimeabi.SupervisorFailStopDiagnosticV1{}, err
	}
	bit := uint64(1) << ordinal
	if deadlineNS == 0 || observedNS < deadlineNS || actorRuntimePhysicalABIDigest == ([32]byte{}) ||
		state.Runtime.ChildLiveBitmap&bit == 0 {
		return runtimeabi.SupervisorFailStopDiagnosticV1{}, fmt.Errorf(
			"actor supervisor child deadline is invalid",
		)
	}
	state.Runtime.Lifecycle = uint64(runtimeabi.SupervisorLifecycleEscalatingV1)
	state.Runtime.DiagnosticState = 4
	return runtimeabi.SupervisorFailStopDiagnosticV1{
		Magic: runtimeabi.SupervisorFailStopMagicV1, Version: 1,
		Reason: runtimeabi.SupervisorFailStopChildTimeoutV1, AffectedOrdinal: ordinal,
		SupervisorRef: state.Runtime.SupervisorRef, ChildRef: state.Slots[ordinal].ChildRef,
		DeadlineNS: deadlineNS, ObservedNS: observedNS, SpecDigest: state.Runtime.SpecDigest,
		ActorRuntimePhysicalABIDigest: actorRuntimePhysicalABIDigest,
	}, nil
}

func (state *SupervisorStateV1) ValidateV1() error {
	if state == nil || len(state.Children) != int(state.Runtime.ChildCount) ||
		state.Runtime.ChildCount == 0 || state.Runtime.ChildCount > runtimeabi.SupervisorMaxChildrenV1 ||
		state.Runtime.SpecDigest != state.Header.SpecDigest ||
		state.Runtime.Strategy != state.Header.Strategy ||
		!validSupervisorActorRefV1(state.Runtime.SupervisorRef) {
		return fmt.Errorf("actor supervisor runtime identity is invalid")
	}
	mask := state.validBitmapMaskV1()
	for _, bits := range []uint64{
		state.Runtime.ChildLiveBitmap, state.Runtime.ChildRestartBitmap,
		state.Runtime.PendingFailureBitmap, state.Runtime.StoppingBitmap,
		state.Runtime.WaitingBitmap, state.Runtime.RestartedBitmap,
		state.Runtime.ChildRetiredBitmap,
	} {
		if bits&^mask != 0 {
			return fmt.Errorf("actor supervisor bitmap exceeds child count")
		}
	}
	if state.Runtime.ChildLiveBitmap&state.Runtime.ChildRetiredBitmap != 0 {
		return fmt.Errorf("actor supervisor child is both live and retired")
	}
	for ordinal := uint32(0); ordinal < state.Runtime.ChildCount; ordinal++ {
		bit := uint64(1) << ordinal
		slot := state.Slots[ordinal]
		if state.Runtime.ChildLiveBitmap&bit == 0 {
			if slot != (runtimeabi.SupervisorChildRuntimeSlotV1{}) {
				return fmt.Errorf("actor supervisor empty child row is not zero")
			}
			continue
		}
		_, kind, _, ok := runtimeabi.DecodeRelationHandleV1(slot.MonitorHandle)
		if !validSupervisorActorRefV1(slot.ChildRef) || !ok ||
			kind != runtimeabi.RelationKindMonitorV1 || slot.Incarnation == 0 {
			return fmt.Errorf("actor supervisor live child row is incomplete")
		}
	}
	return nil
}

func (state *SupervisorStateV1) validateOrdinalV1(ordinal uint32) error {
	if state == nil || ordinal >= state.Runtime.ChildCount {
		return fmt.Errorf("actor supervisor child ordinal is invalid")
	}
	return nil
}

func (state *SupervisorStateV1) validBitmapMaskV1() uint64 {
	if state.Runtime.ChildCount == 64 {
		return math.MaxUint64
	}
	return uint64(1)<<state.Runtime.ChildCount - 1
}

func (state *SupervisorStateV1) requiredChildMaskV1() uint64 {
	return state.validBitmapMaskV1() &^ state.Runtime.ChildRetiredBitmap
}

func lowestSupervisorBitV1(bits uint64) uint32 {
	var ordinal uint32
	for bits&1 == 0 {
		bits >>= 1
		ordinal++
	}
	return ordinal
}

func validSupervisorActorRefV1(ref runtimeabi.ActorRefV1) bool {
	return ref.ActorSlot != 0 && ref.RouteIndex == 0 && ref.Generation != 0
}

type SupervisorRegistryLookupStatusV1 uint8

const (
	SupervisorRegistryAbsentV1 SupervisorRegistryLookupStatusV1 = iota
	SupervisorRegistryBoundV1
)

type supervisorRegistryRecordV1 struct {
	name              string
	digest            [32]byte
	slot              uint32
	recordGeneration  uint32
	bindingGeneration uint64
	actor             runtimeabi.ActorRefV1
	owner             runtimeabi.ActorRefV1
	bound             bool
}

// SupervisorNameRegistryV1 is a bounded, generation-safe local registry.
type SupervisorNameRegistryV1 struct {
	mu      sync.RWMutex
	records []supervisorRegistryRecordV1
	byName  map[string]uint32
}

func NewSupervisorNameRegistryV1(names []string) (*SupervisorNameRegistryV1, error) {
	if len(names) > runtimeabi.SupervisorMaxRegistryNamesV1 {
		return nil, ErrSupervisorRegistryFullV1
	}
	unique := append([]string(nil), names...)
	sort.Slice(unique, func(i, j int) bool {
		return bytes.Compare([]byte(unique[i]), []byte(unique[j])) < 0
	})
	records := make([]supervisorRegistryRecordV1, 0, len(unique))
	byName := make(map[string]uint32, len(unique))
	for _, name := range unique {
		digest, err := runtimeabi.SupervisorRegistryNameDigestV1(name)
		if err != nil {
			return nil, err
		}
		if _, exists := byName[name]; exists {
			continue
		}
		if len(records) == runtimeabi.SupervisorMaxRegistryNamesV1 {
			return nil, ErrSupervisorRegistryFullV1
		}
		slot := uint32(len(records))
		byName[name] = slot
		records = append(records, supervisorRegistryRecordV1{
			name: name, digest: digest, slot: slot, recordGeneration: 1,
		})
	}
	return &SupervisorNameRegistryV1{records: records, byName: byName}, nil
}

func (registry *SupervisorNameRegistryV1) BindV1(
	name string,
	actor runtimeabi.ActorRefV1,
	owner runtimeabi.ActorRefV1,
) (runtimeabi.RegistryNameV1, error) {
	if registry == nil || !validSupervisorActorRefV1(actor) || !validSupervisorActorRefV1(owner) {
		return 0, fmt.Errorf("actor supervisor registry binding is invalid")
	}
	registry.mu.Lock()
	defer registry.mu.Unlock()
	slot, ok := registry.byName[name]
	if !ok {
		return 0, fmt.Errorf("actor supervisor registry name is absent")
	}
	record := &registry.records[slot]
	if record.bound {
		return 0, fmt.Errorf("actor supervisor registry name is already bound")
	}
	if record.bindingGeneration == math.MaxUint64 {
		return 0, ErrSupervisorResourceLimitV1
	}
	record.bindingGeneration++
	record.actor = actor
	record.owner = owner
	record.bound = true
	return encodeSupervisorRegistryHandleV1(record.slot, record.recordGeneration), nil
}

func (registry *SupervisorNameRegistryV1) UnbindV1(
	handle runtimeabi.RegistryNameV1,
	actor runtimeabi.ActorRefV1,
	owner runtimeabi.ActorRefV1,
) error {
	if registry == nil {
		return fmt.Errorf("nil actor supervisor registry")
	}
	registry.mu.Lock()
	defer registry.mu.Unlock()
	slot, generation, ok := decodeSupervisorRegistryHandleV1(handle)
	if !ok || slot >= uint32(len(registry.records)) {
		return ErrSupervisorRegistryStaleV1
	}
	record := &registry.records[slot]
	if !record.bound || record.recordGeneration != generation ||
		record.actor != actor || record.owner != owner {
		return ErrSupervisorRegistryStaleV1
	}
	record.actor = runtimeabi.ActorRefV1{}
	record.owner = runtimeabi.ActorRefV1{}
	record.bound = false
	return nil
}

func (registry *SupervisorNameRegistryV1) LookupV1(
	name string,
) (runtimeabi.ActorRefV1, SupervisorRegistryLookupStatusV1) {
	if registry == nil {
		return runtimeabi.ActorRefV1{}, SupervisorRegistryAbsentV1
	}
	registry.mu.RLock()
	defer registry.mu.RUnlock()
	slot, ok := registry.byName[name]
	if !ok || !registry.records[slot].bound {
		return runtimeabi.ActorRefV1{}, SupervisorRegistryAbsentV1
	}
	return registry.records[slot].actor, SupervisorRegistryBoundV1
}

func encodeSupervisorRegistryHandleV1(slot uint32, generation uint32) runtimeabi.RegistryNameV1 {
	return runtimeabi.RegistryNameV1(uint64(generation)<<32 | uint64(slot+1))
}

func decodeSupervisorRegistryHandleV1(handle runtimeabi.RegistryNameV1) (uint32, uint32, bool) {
	word := uint64(handle)
	slotPlusOne := uint32(word)
	generation := uint32(word >> 32)
	if slotPlusOne == 0 || generation == 0 {
		return 0, 0, false
	}
	return slotPlusOne - 1, generation, true
}
