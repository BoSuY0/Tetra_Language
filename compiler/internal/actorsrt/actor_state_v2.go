package actorsrt

import (
	"crypto/sha256"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"strings"

	"tetra_language/compiler/internal/releasecontract"
	"tetra_language/compiler/internal/runtimeabi"
)

const ActorStateRuntimeDescriptorSchemaV2 = "tetra.actor.runtime-state-descriptor.v2"

const (
	actorStateGenerationOffsetV2       = 0
	actorStateRefOffsetV2              = 8
	actorStateFactoryIDOffsetV2        = 24
	actorStateAlignmentOffsetV2        = 28
	actorStateCallSequenceOffsetV2     = 32
	actorStateBytesOffsetV2            = 40
	actorStateAllocationOffsetV2       = 48
	actorStateFactoryDigestOffsetV2    = 88
	actorStateDescriptorDigestOffsetV2 = 120
	actorStateCallABIDigestOffsetV2    = 152
	actorStateOwnerDigestOffsetV2      = 184
	actorStateReservedOffsetV2         = 216
)

var actorStateCallABIDigestV2 = sha256.Sum256(
	[]byte("tetra.actor.state-call-abi.v2\x00"),
)

type ActorStateDropFieldV2 struct {
	Path        string `json:"path"`
	TypeDigest  string `json:"type_digest"`
	OffsetBytes uint64 `json:"offset_bytes"`
	Bytes       uint64 `json:"bytes"`
}

type ActorStateRuntimeDescriptorInputV2 struct {
	StateContract runtimeabi.ActorStateDescriptorV1
	Registry      runtimeabi.ActorSendableRegistryV1
	ReleasePool   releasecontract.ReleaseDescriptorPoolV1
}

type ActorStateRuntimeDescriptorV2 struct {
	Schema                string                                  `json:"schema"`
	Actor                 string                                  `json:"actor"`
	StateContract         runtimeabi.ActorStateDescriptorV1       `json:"state_contract"`
	StateDescriptorDigest [32]byte                                `json:"state_descriptor_digest"`
	StateBytes            uint64                                  `json:"state_bytes"`
	Alignment             uint64                                  `json:"alignment"`
	Registry              runtimeabi.ActorSendableRegistryV1      `json:"registry"`
	ReleasePool           releasecontract.ReleaseDescriptorPoolV1 `json:"release_pool"`
	DropFields            []ActorStateDropFieldV2                 `json:"drop_fields"`
	Digest                [32]byte                                `json:"digest"`
}

type ActorStateInitFaultV2 uint8

const (
	ActorStateInitFaultNoneV2 ActorStateInitFaultV2 = iota
	ActorStateInitFaultBeforeAllocationV2
	ActorStateInitFaultAfterAllocationV2
	ActorStateInitFaultAfterInitializationV2
	ActorStateInitFaultAllocationCapacityV2
)

type ActorStateDropFaultV2 uint8

const (
	ActorStateDropFaultNoneV2 ActorStateDropFaultV2 = iota
	ActorStateDropFaultAfterFirstFieldV2
)

type ActorStateTerminalReasonV2 uint8

const (
	ActorStateTerminalNormalV2 ActorStateTerminalReasonV2 = iota + 1
	ActorStateTerminalErrorV2
	ActorStateTerminalCanceledV2
	ActorStateTerminalRestartV2
)

type ActorStateHandleV2 struct {
	Ordinal          uint32
	Generation       uint64
	StateRoot        uint64
	AllocationToken  uint64
	StateBytes       uint64
	DescriptorDigest [32]byte
	MoveCount        uint64
}

type ActorStateDropReceiptV2 struct {
	Ordinal        uint32
	Generation     uint64
	Reason         ActorStateTerminalReasonV2
	MoveCount      uint64
	DropCount      uint64
	DropOrder      []string
	LiveStateBytes uint64
	PendingCleanup uint64
	Completed      bool
}

type ActorStateInjectedFaultErrorV2 struct {
	Fault ActorStateDropFaultV2
}

func (err *ActorStateInjectedFaultErrorV2) Error() string {
	return fmt.Sprintf("Actor state injected drop fault %d", err.Fault)
}

type actorStateIdentityV2 struct {
	ordinal    uint32
	generation uint64
}

type actorStateMetadataV2 struct {
	Generation            uint64
	ActorRef              runtimeabi.ActorRefV1
	FactoryRegistryID     uint32
	Alignment             uint32
	CallSequence          uint64
	StateBytes            uint64
	Allocation            runtimeabi.MemoryRawAllocationV1
	FactoryDigest         [32]byte
	StateDescriptorDigest [32]byte
	CallABIDigest         [32]byte
	OwnerDigest           [32]byte
}

func NewActorStateRuntimeDescriptorV2(
	input ActorStateRuntimeDescriptorInputV2,
) (ActorStateRuntimeDescriptorV2, error) {
	if err := runtimeabi.ValidateActorStateDescriptorV1(input.StateContract); err != nil {
		return ActorStateRuntimeDescriptorV2{}, err
	}
	stateDigest, err := runtimeabi.ParseActorStateDescriptorDigestV1(
		input.StateContract.Digest,
	)
	if err != nil {
		return ActorStateRuntimeDescriptorV2{}, err
	}
	stateContract := *runtimeabi.CloneActorStateDescriptorV1(&input.StateContract)
	descriptor := ActorStateRuntimeDescriptorV2{
		Schema:                ActorStateRuntimeDescriptorSchemaV2,
		Actor:                 stateContract.Actor,
		StateContract:         stateContract,
		StateDescriptorDigest: stateDigest,
		StateBytes:            uint64(stateContract.Bytes),
		Alignment:             uint64(stateContract.Alignment),
		Registry:              runtimeabi.CloneActorSendableRegistryV1(input.Registry),
		ReleasePool: releasecontract.CanonicalReleaseDescriptorPoolV1(
			input.ReleasePool,
		),
		DropFields: actorStateDropFieldsFromContractV2(stateContract),
	}
	digest, err := actorStateRuntimeDescriptorDigestV2(descriptor)
	if err != nil {
		return ActorStateRuntimeDescriptorV2{}, err
	}
	descriptor.Digest = digest
	if err := validateActorStateRuntimeDescriptorV2(descriptor); err != nil {
		return ActorStateRuntimeDescriptorV2{}, err
	}
	return descriptor, nil
}

func actorStateDropFieldsFromContractV2(
	contract runtimeabi.ActorStateDescriptorV1,
) []ActorStateDropFieldV2 {
	fields := make([]ActorStateDropFieldV2, len(contract.Fields))
	for index, field := range contract.Fields {
		fields[index] = ActorStateDropFieldV2{
			Path:        field.Name,
			TypeDigest:  field.TypeDigest,
			OffsetBytes: uint64(field.Slot) * 8,
			Bytes:       uint64(field.Slots) * 8,
		}
	}
	return fields
}

func cloneActorStateRuntimeDescriptorV2(
	descriptor ActorStateRuntimeDescriptorV2,
) ActorStateRuntimeDescriptorV2 {
	out := descriptor
	out.StateContract = *runtimeabi.CloneActorStateDescriptorV1(
		&descriptor.StateContract,
	)
	out.Registry = runtimeabi.CloneActorSendableRegistryV1(descriptor.Registry)
	out.ReleasePool = releasecontract.CanonicalReleaseDescriptorPoolV1(
		descriptor.ReleasePool,
	)
	out.DropFields = append(
		make([]ActorStateDropFieldV2, 0, len(descriptor.DropFields)),
		descriptor.DropFields...,
	)
	return out
}

func actorStateRuntimeDescriptorDigestV2(
	descriptor ActorStateRuntimeDescriptorV2,
) ([32]byte, error) {
	payload := descriptor
	payload.Digest = [32]byte{}
	raw, err := json.Marshal(payload)
	if err != nil {
		return [32]byte{}, err
	}
	return sha256.Sum256(raw), nil
}

func validateActorStateRuntimeDescriptorV2(
	descriptor ActorStateRuntimeDescriptorV2,
) error {
	if err := runtimeabi.ValidateActorStateDescriptorV1(
		descriptor.StateContract,
	); err != nil {
		return err
	}
	stateDigest, err := runtimeabi.ParseActorStateDescriptorDigestV1(
		descriptor.StateContract.Digest,
	)
	if err != nil {
		return err
	}
	if descriptor.Schema != ActorStateRuntimeDescriptorSchemaV2 ||
		descriptor.Actor != descriptor.StateContract.Actor ||
		descriptor.StateDescriptorDigest != stateDigest ||
		descriptor.StateBytes != uint64(descriptor.StateContract.Bytes) ||
		descriptor.Alignment != uint64(descriptor.StateContract.Alignment) ||
		descriptor.StateBytes > ActorTaskObjectDynamicMaxV1 ||
		descriptor.Alignment == 0 || descriptor.Alignment > 16 ||
		descriptor.Alignment&(descriptor.Alignment-1) != 0 {
		return fmt.Errorf("Actor state runtime descriptor identity is invalid")
	}
	if descriptor.StateContract.SendableRegistryDigest != descriptor.Registry.Digest ||
		descriptor.StateContract.ReleasePoolDigest != descriptor.ReleasePool.Digest {
		return fmt.Errorf("Actor state runtime descriptor contract binding is stale")
	}
	if err := runtimeabi.ValidateActorSendableRegistryWithPoolV1(
		descriptor.Registry,
		descriptor.ReleasePool,
	); err != nil {
		return err
	}
	if err := validateActorStateReleaseRootV2(
		descriptor.StateContract.ReleaseDescriptorID,
		descriptor.ReleasePool,
	); err != nil {
		return err
	}
	wantDropFields := actorStateDropFieldsFromContractV2(descriptor.StateContract)
	if len(descriptor.DropFields) != len(wantDropFields) {
		return fmt.Errorf("Actor state runtime drop fields do not match the typed contract")
	}
	for index := range wantDropFields {
		if descriptor.DropFields[index] != wantDropFields[index] {
			return fmt.Errorf("Actor state runtime drop field %d is stale", index)
		}
	}
	if descriptor.StateBytes == 0 && len(descriptor.DropFields) != 0 {
		return fmt.Errorf("zero-sized Actor state has logical drop fields")
	}
	if descriptor.StateBytes != 0 && len(descriptor.DropFields) == 0 {
		return fmt.Errorf("nonempty Actor state has no typed drop fields")
	}
	seen := make(map[string]struct{}, len(descriptor.DropFields))
	nextOffset := uint64(0)
	for index, field := range descriptor.DropFields {
		if strings.TrimSpace(field.Path) == "" || field.TypeDigest == "" ||
			field.Bytes == 0 || field.OffsetBytes != nextOffset ||
			field.OffsetBytes > descriptor.StateBytes ||
			field.Bytes > descriptor.StateBytes-field.OffsetBytes {
			return fmt.Errorf("Actor state drop field %d is invalid", index)
		}
		if _, duplicate := seen[field.Path]; duplicate {
			return fmt.Errorf("Actor state drop field %q is duplicated", field.Path)
		}
		seen[field.Path] = struct{}{}
		encodedBytes := int(field.Bytes)
		if field.Bytes > runtimeabi.ActorSendableMaxEncodedBytesV1 {
			encodedBytes = runtimeabi.ActorSendableMaxEncodedBytesV1 + 1
		}
		proof, err := runtimeabi.ValidateActorSendableRootV1(
			descriptor.Registry,
			field.TypeDigest,
			encodedBytes,
		)
		if err != nil {
			return err
		}
		if proof.LocalTransfer != runtimeabi.ActorSendableTransferCopyV1 &&
			proof.LocalTransfer != runtimeabi.ActorSendableTransferMoveV1 {
			return fmt.Errorf("Actor state field %q has invalid local transfer", field.Path)
		}
		rowSlots := -1
		rowTypeName := ""
		for _, row := range descriptor.Registry.Types {
			if row.TypeDigest == field.TypeDigest {
				rowSlots = row.Slots
				rowTypeName = row.TypeName
				break
			}
		}
		if rowSlots < 0 || uint64(rowSlots)*8 != field.Bytes ||
			rowTypeName != descriptor.StateContract.Fields[index].TypeName {
			return fmt.Errorf(
				"Actor state field %q size does not match its Sendable descriptor",
				field.Path,
			)
		}
		nextOffset += field.Bytes
	}
	if nextOffset != descriptor.StateBytes {
		return fmt.Errorf("Actor state typed drop fields do not cover the state object")
	}
	digest, err := actorStateRuntimeDescriptorDigestV2(descriptor)
	if err != nil || digest != descriptor.Digest {
		return fmt.Errorf("Actor state runtime descriptor digest mismatch")
	}
	return nil
}

func validateActorStateReleaseRootV2(
	releaseDescriptorID string,
	pool releasecontract.ReleaseDescriptorPoolV1,
) error {
	for _, descriptor := range pool.Descriptors {
		if descriptor.ID != releaseDescriptorID {
			continue
		}
		if descriptor.OwnershipClass != releasecontract.ReleaseRuntimeOwned ||
			descriptor.Layout.Kind != releasecontract.ReleaseLayoutRuntime ||
			descriptor.Action.Kind != releasecontract.ReleaseActionRuntimeBuiltin ||
			descriptor.Action.RuntimeActionID != "actor.state.direct-drop.v1" ||
			descriptor.EarlyReleaseSafe || len(descriptor.Guards) != 0 ||
			len(descriptor.Children) != 0 {
			return fmt.Errorf("Actor state release root is not the direct terminal drop contract")
		}
		return nil
	}
	return fmt.Errorf("Actor state release root is missing from its descriptor pool")
}

func (owner *ActorRuntimeOwnerV1) validateActorStatePublicationLockedV2(
	ordinal uint32,
	generation uint64,
) error {
	if owner == nil || owner.registry == nil || ordinal >= ActorTaskRecordCountV1 ||
		generation == 0 {
		return fmt.Errorf("Actor state publication identity is invalid")
	}
	record := owner.registry.recordUncheckedV1(ordinal)
	state, _, ok := DecodeActorTaskOwnedControlV1(record.OwnedRegion.Control.Load())
	if !ok || state != ActorTaskOwnedActorOwnedV1 {
		return fmt.Errorf("Actor state publication requires ACTOR_OWNED")
	}
	metadata := readActorStateMetadataV2(&record.OwnedRegion)
	descriptor := owner.actorStates[actorStateIdentityV2{
		ordinal:    ordinal,
		generation: generation,
	}]
	requested := metadata.StateBytes
	if requested == 0 {
		requested = 1
	}
	if descriptor.Schema == "" || metadata.Generation != generation ||
		metadata.ActorRef.ActorSlot != ordinal+1 ||
		metadata.ActorRef.RouteIndex != 0 ||
		metadata.ActorRef.Generation != generation ||
		metadata.FactoryRegistryID != 0 || metadata.FactoryDigest != ([32]byte{}) ||
		metadata.Alignment == 0 || metadata.Alignment > 16 ||
		uint64(metadata.Alignment)&(uint64(metadata.Alignment)-1) != 0 ||
		metadata.StateBytes > ActorTaskObjectDynamicMaxV1 ||
		metadata.Allocation.PayloadPtr == 0 || metadata.Allocation.Token == 0 ||
		metadata.Allocation.UsableBytes < requested ||
		metadata.Allocation.DomainHandle != record.Slot.MemoryDomainHandle ||
		metadata.Allocation.AllocatorAuthority != record.Slot.AllocatorAuthority ||
		metadata.StateDescriptorDigest != descriptor.StateDescriptorDigest ||
		metadata.CallABIDigest != actorStateCallABIDigestV2 ||
		record.Slot.TypedStateRoot != metadata.Allocation.PayloadPtr ||
		record.Slot.StateTypeDigest != metadata.StateDescriptorDigest ||
		record.Slot.CreatedSequence == 0 {
		return fmt.Errorf("Actor state publication metadata is not exact")
	}
	wantDigest, err := ActorTaskOwnedDigestV1(
		&record.OwnedRegion,
		ActorSlotKindActorV1,
	)
	if err != nil || wantDigest != metadata.OwnerDigest {
		return fmt.Errorf("Actor state publication owner digest mismatch")
	}
	return nil
}

func (owner *ActorRuntimeOwnerV1) StateTaskLedgerSnapshotV2() StateTaskLedgerSnapshotV1 {
	if owner == nil || owner.ledger == nil {
		return StateTaskLedgerSnapshotV1{}
	}
	return owner.ledger.SnapshotV1()
}

func (owner *ActorRuntimeOwnerV1) InitializeActorStateV2(
	foundation ActorTaskSlotFoundationV1,
	descriptor ActorStateRuntimeDescriptorV2,
	initial []byte,
	fault ActorStateInitFaultV2,
) (ActorStateHandleV2, error) {
	if owner == nil || foundation.Kind != ActorSlotKindActorV1 ||
		foundation.Ordinal >= ActorTaskRecordCountV1 || foundation.Generation == 0 ||
		foundation.Binding == (runtimeabi.MemoryDomainBindingV1{}) ||
		fault > ActorStateInitFaultAllocationCapacityV2 {
		return ActorStateHandleV2{}, fmt.Errorf("Actor state initialization identity is invalid")
	}
	if err := validateActorStateRuntimeDescriptorV2(descriptor); err != nil {
		return ActorStateHandleV2{}, err
	}
	if uint64(len(initial)) != descriptor.StateBytes {
		return ActorStateHandleV2{}, fmt.Errorf("Actor state initializer byte count mismatch")
	}
	owner.mu.Lock()
	defer owner.mu.Unlock()
	record := owner.registry.recordUncheckedV1(foundation.Ordinal)
	oldLifecycle := record.Slot.LifecycleWord.Load()
	lifecycle, flags, _, lifecycleOK := DecodeActorLifecycleWordV1(oldLifecycle)
	ownedState, epoch, ownedOK := DecodeActorTaskOwnedControlV1(
		record.OwnedRegion.Control.Load(),
	)
	identity := actorStateIdentityV2{
		ordinal:    foundation.Ordinal,
		generation: foundation.Generation,
	}
	if !lifecycleOK || lifecycle != ActorLifecycleInitializingV1 || flags != 0 ||
		record.Slot.Generation != foundation.Generation ||
		record.Slot.SlotFlags != uint64(ActorSlotKindActorV1) ||
		record.Slot.MemoryDomainHandle != foundation.Binding.DomainHandle ||
		record.Slot.AllocatorAuthority != foundation.Binding.AllocatorAuthority ||
		!ownedOK || ownedState != ActorTaskOwnedActorReservedV1 ||
		record.OwnedRegion.OwnerGenerationV1() != foundation.Generation ||
		record.Slot.TypedStateRoot != 0 || record.Slot.StateTypeDigest != ([32]byte{}) ||
		owner.actorStates[identity].Schema != "" {
		return ActorStateHandleV2{}, fmt.Errorf("Actor state root is not private ACTOR_RESERVED")
	}
	if err := owner.validateActorTaskDomainLockedV1(
		foundation.Ordinal,
		foundation.Generation,
		ActorSlotKindActorV1,
		foundation.Binding,
	); err != nil {
		return ActorStateHandleV2{}, err
	}
	requested := descriptor.StateBytes
	if requested == 0 {
		requested = 1
	}
	if fault == ActorStateInitFaultBeforeAllocationV2 {
		initErr := fmt.Errorf("Actor state injected pre-allocation fault")
		if rollbackErr := owner.rollbackActorStateConstructionLockedV2(
			foundation,
			runtimeabi.MemoryRawAllocationV1{},
			requested,
			false,
		); rollbackErr != nil {
			return ActorStateHandleV2{}, fmt.Errorf("%v; rollback: %w", initErr, rollbackErr)
		}
		return ActorStateHandleV2{}, initErr
	}
	if err := owner.ledger.ReserveDynamicV1(
		StateTaskDynamicActorStateV1,
		requested,
	); err != nil {
		if rollbackErr := owner.rollbackActorStateConstructionLockedV2(
			foundation,
			runtimeabi.MemoryRawAllocationV1{},
			requested,
			false,
		); rollbackErr != nil {
			return ActorStateHandleV2{}, fmt.Errorf("%v; rollback: %w", err, rollbackErr)
		}
		return ActorStateHandleV2{}, err
	}
	if fault == ActorStateInitFaultAllocationCapacityV2 {
		initErr := actorRuntimeMemoryStatusV1(
			"allocate Actor state",
			runtimeabi.MemoryRuntimeV2StatusBudgetExceeded,
		)
		if rollbackErr := owner.rollbackActorStateConstructionLockedV2(
			foundation,
			runtimeabi.MemoryRawAllocationV1{},
			requested,
			true,
		); rollbackErr != nil {
			return ActorStateHandleV2{}, fmt.Errorf("%v; rollback: %w", initErr, rollbackErr)
		}
		return ActorStateHandleV2{}, initErr
	}
	allocation, status := owner.allocator.AllocateV2(
		requested,
		descriptor.Alignment,
		foundation.Binding,
	)
	if status != runtimeabi.MemoryRuntimeV2StatusOK ||
		allocation == (runtimeabi.MemoryRawAllocationV1{}) {
		initErr := actorRuntimeMemoryStatusV1(
			"allocate Actor state",
			status,
		)
		if status != runtimeabi.MemoryRuntimeV2StatusBudgetExceeded &&
			status != runtimeabi.MemoryRuntimeV2StatusResourceExhausted {
			return ActorStateHandleV2{}, initErr
		}
		if rollbackErr := owner.rollbackActorStateConstructionLockedV2(
			foundation,
			runtimeabi.MemoryRawAllocationV1{},
			requested,
			true,
		); rollbackErr != nil {
			return ActorStateHandleV2{}, fmt.Errorf("%v; rollback: %w", initErr, rollbackErr)
		}
		return ActorStateHandleV2{}, initErr
	}
	metadata := actorStateMetadataV2{
		Generation: foundation.Generation,
		ActorRef: runtimeabi.ActorRefV1{
			ActorSlot:  foundation.Ordinal + 1,
			Generation: foundation.Generation,
		},
		Alignment:             uint32(descriptor.Alignment),
		CallSequence:          1,
		StateBytes:            descriptor.StateBytes,
		Allocation:            allocation,
		StateDescriptorDigest: descriptor.StateDescriptorDigest,
		CallABIDigest:         actorStateCallABIDigestV2,
	}
	writeActorStateMetadataV2(&record.OwnedRegion, metadata)
	if err := record.OwnedRegion.CompareAndSwapOwnedStateV1(
		ActorTaskOwnedActorReservedV1,
		ActorTaskOwnedActorAllocatedV1,
		epoch,
	); err != nil {
		return ActorStateHandleV2{}, err
	}
	if fault == ActorStateInitFaultAfterAllocationV2 {
		initErr := fmt.Errorf("Actor state injected post-allocation fault")
		if rollbackErr := owner.rollbackActorStateConstructionLockedV2(
			foundation,
			allocation,
			requested,
			true,
		); rollbackErr != nil {
			return ActorStateHandleV2{}, fmt.Errorf("%v; rollback: %w", initErr, rollbackErr)
		}
		return ActorStateHandleV2{}, initErr
	}
	if err := record.OwnedRegion.CompareAndSwapOwnedStateV1(
		ActorTaskOwnedActorAllocatedV1,
		ActorTaskOwnedActorInitializingV1,
		epoch,
	); err != nil {
		return ActorStateHandleV2{}, err
	}
	if status := owner.allocator.WriteAllocationV2(
		allocation,
		0,
		initial,
	); status != runtimeabi.MemoryRuntimeV2StatusOK {
		return ActorStateHandleV2{}, actorRuntimeMemoryStatusV1(
			"initialize Actor state",
			status,
		)
	}
	if err := record.OwnedRegion.CompareAndSwapOwnedStateV1(
		ActorTaskOwnedActorInitializingV1,
		ActorTaskOwnedActorInitializedV1,
		epoch,
	); err != nil {
		return ActorStateHandleV2{}, err
	}
	if fault == ActorStateInitFaultAfterInitializationV2 {
		initErr := fmt.Errorf("Actor state injected post-initialization fault")
		if rollbackErr := owner.rollbackActorStateConstructionLockedV2(
			foundation,
			allocation,
			requested,
			true,
		); rollbackErr != nil {
			return ActorStateHandleV2{}, fmt.Errorf("%v; rollback: %w", initErr, rollbackErr)
		}
		return ActorStateHandleV2{}, initErr
	}
	record.Slot.TypedStateRoot = allocation.PayloadPtr
	record.Slot.StateTypeDigest = descriptor.StateDescriptorDigest
	record.Slot.CreatedSequence = foundation.Generation
	ownerDigest, err := ActorTaskOwnedDigestV1(
		&record.OwnedRegion,
		ActorSlotKindActorV1,
	)
	if err != nil {
		return ActorStateHandleV2{}, err
	}
	copy(record.OwnedRegion.Payload[actorStateOwnerDigestOffsetV2:actorStateOwnerDigestOffsetV2+32],
		ownerDigest[:],
	)
	if err := record.OwnedRegion.CompareAndSwapOwnedStateV1(
		ActorTaskOwnedActorInitializedV1,
		ActorTaskOwnedActorOwnedV1,
		epoch,
	); err != nil {
		return ActorStateHandleV2{}, err
	}
	if owner.actorStates == nil {
		owner.actorStates = make(map[actorStateIdentityV2]ActorStateRuntimeDescriptorV2)
	}
	owner.actorStates[identity] = cloneActorStateRuntimeDescriptorV2(descriptor)
	return ActorStateHandleV2{
		Ordinal:          foundation.Ordinal,
		Generation:       foundation.Generation,
		StateRoot:        allocation.PayloadPtr,
		AllocationToken:  allocation.Token,
		StateBytes:       descriptor.StateBytes,
		DescriptorDigest: descriptor.Digest,
		MoveCount:        1,
	}, nil
}

func (owner *ActorRuntimeOwnerV1) BorrowActorStateV2(
	handle ActorStateHandleV2,
) ([]byte, error) {
	if owner == nil {
		return nil, fmt.Errorf("Actor state borrow owner is nil")
	}
	owner.mu.Lock()
	defer owner.mu.Unlock()
	metadata, _, err := owner.validateActorStateHandleLockedV2(handle, false)
	if err != nil {
		return nil, err
	}
	value, status := owner.allocator.ReadAllocationV2(
		metadata.Allocation,
		0,
		metadata.StateBytes,
	)
	if status != runtimeabi.MemoryRuntimeV2StatusOK {
		return nil, actorRuntimeMemoryStatusV1("borrow Actor state", status)
	}
	return value, nil
}

func (owner *ActorRuntimeOwnerV1) InoutActorStateV2(
	handle ActorStateHandleV2,
	offset uint64,
	value []byte,
) error {
	if owner == nil {
		return fmt.Errorf("Actor state inout owner is nil")
	}
	owner.mu.Lock()
	defer owner.mu.Unlock()
	metadata, _, err := owner.validateActorStateHandleLockedV2(handle, false)
	if err != nil {
		return err
	}
	if offset > metadata.StateBytes || uint64(len(value)) > metadata.StateBytes-offset {
		return fmt.Errorf("Actor state inout range is out of bounds")
	}
	if status := owner.allocator.WriteAllocationV2(
		metadata.Allocation,
		offset,
		value,
	); status != runtimeabi.MemoryRuntimeV2StatusOK {
		return actorRuntimeMemoryStatusV1("mutate Actor state", status)
	}
	return nil
}

func (owner *ActorRuntimeOwnerV1) validateActorStateHandleLockedV2(
	handle ActorStateHandleV2,
	requireCleanup bool,
) (actorStateMetadataV2, ActorStateRuntimeDescriptorV2, error) {
	if owner == nil || owner.registry == nil || handle.Ordinal >= ActorTaskRecordCountV1 ||
		handle.Generation == 0 || handle.StateRoot == 0 || handle.AllocationToken == 0 ||
		handle.MoveCount != 1 {
		return actorStateMetadataV2{}, ActorStateRuntimeDescriptorV2{},
			fmt.Errorf("Actor state handle identity is invalid")
	}
	record := owner.registry.recordUncheckedV1(handle.Ordinal)
	lifecycle, _, _, lifecycleOK := DecodeActorLifecycleWordV1(
		record.Slot.LifecycleWord.Load(),
	)
	if !lifecycleOK || record.Slot.Generation != handle.Generation ||
		record.Slot.SlotFlags != uint64(ActorSlotKindActorV1) ||
		(requireCleanup && lifecycle != ActorLifecycleCleanupRunningV1) {
		return actorStateMetadataV2{}, ActorStateRuntimeDescriptorV2{},
			fmt.Errorf("Actor state slot identity is stale")
	}
	ownedState, _, ownedOK := DecodeActorTaskOwnedControlV1(
		record.OwnedRegion.Control.Load(),
	)
	if !ownedOK || ownedState != ActorTaskOwnedActorOwnedV1 {
		return actorStateMetadataV2{}, ActorStateRuntimeDescriptorV2{},
			fmt.Errorf("Actor state is not ACTOR_OWNED")
	}
	if err := owner.validateActorStatePublicationLockedV2(
		handle.Ordinal,
		handle.Generation,
	); err != nil {
		return actorStateMetadataV2{}, ActorStateRuntimeDescriptorV2{}, err
	}
	metadata := readActorStateMetadataV2(&record.OwnedRegion)
	descriptor := owner.actorStates[actorStateIdentityV2{
		ordinal:    handle.Ordinal,
		generation: handle.Generation,
	}]
	if descriptor.Schema == "" || descriptor.Digest != handle.DescriptorDigest ||
		metadata.Generation != handle.Generation ||
		metadata.Allocation.PayloadPtr != handle.StateRoot ||
		metadata.Allocation.Token != handle.AllocationToken ||
		metadata.StateBytes != handle.StateBytes ||
		record.Slot.TypedStateRoot != handle.StateRoot ||
		record.Slot.StateTypeDigest != metadata.StateDescriptorDigest ||
		metadata.Allocation.DomainHandle != record.Slot.MemoryDomainHandle ||
		metadata.Allocation.AllocatorAuthority != record.Slot.AllocatorAuthority {
		return actorStateMetadataV2{}, ActorStateRuntimeDescriptorV2{},
			fmt.Errorf("Actor state root or owner binding was replaced")
	}
	wantDigest, err := ActorTaskOwnedDigestV1(
		&record.OwnedRegion,
		ActorSlotKindActorV1,
	)
	if err != nil || wantDigest != metadata.OwnerDigest {
		return actorStateMetadataV2{}, ActorStateRuntimeDescriptorV2{},
			fmt.Errorf("Actor state owner digest mismatch")
	}
	return metadata, descriptor, nil
}

func (owner *ActorRuntimeOwnerV1) DropActorStateV2(
	handle ActorStateHandleV2,
	reason ActorStateTerminalReasonV2,
	fault ActorStateDropFaultV2,
) (ActorStateDropReceiptV2, error) {
	if owner == nil || reason < ActorStateTerminalNormalV2 ||
		reason > ActorStateTerminalRestartV2 ||
		fault > ActorStateDropFaultAfterFirstFieldV2 {
		return ActorStateDropReceiptV2{}, fmt.Errorf("Actor state drop input is invalid")
	}
	owner.mu.Lock()
	defer owner.mu.Unlock()
	metadata, descriptor, err := owner.validateActorStateHandleLockedV2(handle, true)
	if err != nil {
		return ActorStateDropReceiptV2{}, err
	}
	record := owner.registry.recordUncheckedV1(handle.Ordinal)
	_, epoch, _ := DecodeActorTaskOwnedControlV1(record.OwnedRegion.Control.Load())
	if err := record.OwnedRegion.CompareAndSwapOwnedStateV1(
		ActorTaskOwnedActorOwnedV1,
		ActorTaskOwnedDroppingV1,
		epoch,
	); err != nil {
		return ActorStateDropReceiptV2{}, err
	}
	status, providerErr := owner.allocator.DropBeginV2(
		metadata.Allocation.PayloadPtr,
		metadata.Allocation.Token,
		metadata.Allocation.DomainHandle,
		metadata.Allocation.AllocatorAuthority,
	)
	if providerErr != nil || status != runtimeabi.MemoryRuntimeV2StatusOK {
		return ActorStateDropReceiptV2{}, fmt.Errorf(
			"Actor state drop_begin: status=%d error=%v",
			status,
			providerErr,
		)
	}
	receipt := ActorStateDropReceiptV2{
		Ordinal:    handle.Ordinal,
		Generation: handle.Generation,
		Reason:     reason,
		MoveCount:  1,
		DropCount:  1,
	}
	var injected error
	for index := len(descriptor.DropFields) - 1; index >= 0; index-- {
		field := descriptor.DropFields[index]
		if status := owner.allocator.ZeroDroppingAllocationRangeV2(
			metadata.Allocation,
			field.OffsetBytes,
			field.Bytes,
		); status != runtimeabi.MemoryRuntimeV2StatusOK {
			return ActorStateDropReceiptV2{}, actorRuntimeMemoryStatusV1(
				"drop Actor state field "+field.Path,
				status,
			)
		}
		receipt.DropOrder = append(receipt.DropOrder, field.Path)
		if injected == nil && fault == ActorStateDropFaultAfterFirstFieldV2 {
			injected = &ActorStateInjectedFaultErrorV2{Fault: fault}
		}
	}
	requested := metadata.StateBytes
	if requested == 0 {
		requested = 1
	}
	if status := owner.allocator.ZeroDroppingAllocationV2(
		metadata.Allocation,
		requested,
	); status != runtimeabi.MemoryRuntimeV2StatusOK {
		return ActorStateDropReceiptV2{}, actorRuntimeMemoryStatusV1(
			"scrub Actor state",
			status,
		)
	}
	status, providerErr = owner.allocator.DropFinishV2(
		metadata.Allocation.PayloadPtr,
		metadata.Allocation.Token,
		metadata.Allocation.DomainHandle,
		metadata.Allocation.AllocatorAuthority,
	)
	if providerErr != nil || status != runtimeabi.MemoryRuntimeV2StatusOK {
		return ActorStateDropReceiptV2{}, fmt.Errorf(
			"Actor state drop_finish: status=%d error=%v",
			status,
			providerErr,
		)
	}
	zeroActorStateBytesV2(
		record.OwnedRegion.Payload[actorStateAllocationOffsetV2 : actorStateAllocationOffsetV2+40],
	)
	record.Slot.TypedStateRoot = 0
	record.Slot.StateTypeDigest = [32]byte{}
	if err := owner.ledger.ReleaseDynamicV1(
		StateTaskDynamicActorStateV1,
		requested,
	); err != nil {
		return ActorStateDropReceiptV2{}, err
	}
	ownerDigest, err := ActorTaskOwnedDigestV1(
		&record.OwnedRegion,
		ActorSlotKindActorV1,
	)
	if err != nil {
		return ActorStateDropReceiptV2{}, err
	}
	copy(record.OwnedRegion.Payload[actorStateOwnerDigestOffsetV2:actorStateOwnerDigestOffsetV2+32],
		ownerDigest[:],
	)
	if err := record.OwnedRegion.CompareAndSwapOwnedStateV1(
		ActorTaskOwnedDroppingV1,
		ActorTaskOwnedDomainCloseRequestedV1,
		epoch,
	); err != nil {
		return ActorStateDropReceiptV2{}, err
	}
	delete(owner.actorStates, actorStateIdentityV2{
		ordinal:    handle.Ordinal,
		generation: handle.Generation,
	})
	receipt.Completed = true
	receipt.LiveStateBytes = 0
	receipt.PendingCleanup = 0
	return receipt, injected
}

func (owner *ActorRuntimeOwnerV1) rollbackActorStateConstructionLockedV2(
	foundation ActorTaskSlotFoundationV1,
	allocation runtimeabi.MemoryRawAllocationV1,
	requested uint64,
	charged bool,
) error {
	record := owner.registry.recordUncheckedV1(foundation.Ordinal)
	state, epoch, ok := DecodeActorTaskOwnedControlV1(record.OwnedRegion.Control.Load())
	if !ok {
		return fmt.Errorf("Actor state rollback control is corrupt")
	}
	if allocation != (runtimeabi.MemoryRawAllocationV1{}) {
		if state != ActorTaskOwnedActorAllocatedV1 &&
			state != ActorTaskOwnedActorInitializingV1 &&
			state != ActorTaskOwnedActorInitializedV1 {
			return fmt.Errorf("Actor state rollback state %d is invalid", state)
		}
		if err := record.OwnedRegion.CompareAndSwapOwnedStateV1(
			state,
			ActorTaskOwnedRollingBackV1,
			epoch,
		); err != nil {
			return err
		}
		status, providerErr := owner.allocator.DropBeginV2(
			allocation.PayloadPtr,
			allocation.Token,
			allocation.DomainHandle,
			allocation.AllocatorAuthority,
		)
		if providerErr != nil || status != runtimeabi.MemoryRuntimeV2StatusOK {
			return fmt.Errorf(
				"Actor state rollback drop_begin: status=%d error=%v",
				status,
				providerErr,
			)
		}
		if status = owner.allocator.ZeroDroppingAllocationV2(
			allocation,
			requested,
		); status != runtimeabi.MemoryRuntimeV2StatusOK {
			return actorRuntimeMemoryStatusV1("rollback scrub Actor state", status)
		}
		status, providerErr = owner.allocator.DropFinishV2(
			allocation.PayloadPtr,
			allocation.Token,
			allocation.DomainHandle,
			allocation.AllocatorAuthority,
		)
		if providerErr != nil || status != runtimeabi.MemoryRuntimeV2StatusOK {
			return fmt.Errorf(
				"Actor state rollback drop_finish: status=%d error=%v",
				status,
				providerErr,
			)
		}
		zeroActorStateBytesV2(
			record.OwnedRegion.Payload[actorStateAllocationOffsetV2 : actorStateAllocationOffsetV2+40],
		)
	}
	if charged {
		if err := owner.ledger.ReleaseDynamicV1(
			StateTaskDynamicActorStateV1,
			requested,
		); err != nil {
			return err
		}
	}
	identity, _, _ := actorTaskMemoryIdentityV1(
		foundation.Ordinal,
		foundation.Generation,
		ActorSlotKindActorV1,
	)
	if status := owner.actorTaskArena.BeginOwnerCloseV2(identity); status !=
		runtimeabi.MemoryRuntimeV2StatusOK {
		return actorRuntimeMemoryStatusV1("begin Actor state rollback close", status)
	}
	status, closeErr := owner.allocator.DomainCloseV2(
		runtimeabi.MemoryDomainCloseRequestV2{
			Binding: foundation.Binding,
			Owner:   identity,
		},
	)
	if closeErr != nil || status != runtimeabi.MemoryRuntimeV2StatusOK {
		return fmt.Errorf(
			"Actor state rollback domain close: status=%d error=%v",
			status,
			closeErr,
		)
	}
	if status = owner.actorTaskArena.FinishOwnerCloseV2(identity); status !=
		runtimeabi.MemoryRuntimeV2StatusOK {
		return actorRuntimeMemoryStatusV1("finish Actor state rollback close", status)
	}
	record.Slot.TypedStateRoot = 0
	record.Slot.StateTypeDigest = [32]byte{}
	record.Slot.CreatedSequence = 0
	record.Slot.AllocatorAuthority = 0
	record.Slot.MemoryDomainHandle = 0
	ticketKind, ticketState, _, ticketOK := runtimeabi.UnpackKernelTicketControlV1(
		owner.tickets[foundation.Ordinal].Slot.Control.Load(),
	)
	if !ticketOK || ticketKind != runtimeabi.TicketKindActivationV1 {
		return fmt.Errorf("Actor state rollback activation ticket is corrupt")
	}
	if runtimeabi.ActivationTicketStateV1(ticketState) ==
		runtimeabi.ActivationTicketDormantV1 {
		if err := owner.tickets[foundation.Ordinal].UnbindActivationV1(); err != nil {
			return err
		}
	} else if runtimeabi.ActivationTicketStateV1(ticketState) !=
		runtimeabi.ActivationTicketUnboundV1 {
		return fmt.Errorf("Actor state rollback activation ticket is not private")
	}
	if state == ActorTaskOwnedActorReservedV1 {
		if err := record.OwnedRegion.RollbackReservedOwnedRegionV1(
			ActorSlotKindActorV1,
		); err != nil {
			return err
		}
	} else {
		old := record.OwnedRegion.Control.Load()
		current, currentEpoch, currentOK := DecodeActorTaskOwnedControlV1(old)
		if !currentOK || current != ActorTaskOwnedRollingBackV1 || currentEpoch != epoch {
			return fmt.Errorf("Actor state rollback lost its private owner")
		}
		record.OwnedRegion.Payload = [248]byte{}
		empty, _ := EncodeActorTaskOwnedControlV1(ActorTaskOwnedEmptyV1, epoch)
		if !record.OwnedRegion.Control.CompareAndSwap(old, empty) {
			return fmt.Errorf("Actor state rollback EMPTY CAS lost")
		}
	}
	if err := owner.registry.rollbackInitialSlotReservationV1(
		foundation.Ordinal,
		foundation.Generation,
		ActorSlotKindActorV1,
	); err != nil {
		return err
	}
	if owner.openSlots == 0 {
		return fmt.Errorf("Actor state rollback slot accounting underflow")
	}
	owner.openSlots--
	delete(owner.actorStates, actorStateIdentityV2{
		ordinal:    foundation.Ordinal,
		generation: foundation.Generation,
	})
	return nil
}

func writeActorStateMetadataV2(
	region *ActorTaskOwnedRegionV1,
	metadata actorStateMetadataV2,
) {
	if region == nil {
		return
	}
	binary.LittleEndian.PutUint64(
		region.Payload[actorStateGenerationOffsetV2:actorStateGenerationOffsetV2+8],
		metadata.Generation,
	)
	binary.LittleEndian.PutUint32(
		region.Payload[actorStateRefOffsetV2:actorStateRefOffsetV2+4],
		metadata.ActorRef.ActorSlot,
	)
	binary.LittleEndian.PutUint32(
		region.Payload[actorStateRefOffsetV2+4:actorStateRefOffsetV2+8],
		metadata.ActorRef.RouteIndex,
	)
	binary.LittleEndian.PutUint64(
		region.Payload[actorStateRefOffsetV2+8:actorStateRefOffsetV2+16],
		metadata.ActorRef.Generation,
	)
	binary.LittleEndian.PutUint32(
		region.Payload[actorStateFactoryIDOffsetV2:actorStateFactoryIDOffsetV2+4],
		metadata.FactoryRegistryID,
	)
	binary.LittleEndian.PutUint32(
		region.Payload[actorStateAlignmentOffsetV2:actorStateAlignmentOffsetV2+4],
		metadata.Alignment,
	)
	binary.LittleEndian.PutUint64(
		region.Payload[actorStateCallSequenceOffsetV2:actorStateCallSequenceOffsetV2+8],
		metadata.CallSequence,
	)
	binary.LittleEndian.PutUint64(
		region.Payload[actorStateBytesOffsetV2:actorStateBytesOffsetV2+8],
		metadata.StateBytes,
	)
	encodeMemoryRawAllocationV1(
		region.Payload[actorStateAllocationOffsetV2:actorStateAllocationOffsetV2+40],
		metadata.Allocation,
	)
	copy(region.Payload[actorStateFactoryDigestOffsetV2:actorStateFactoryDigestOffsetV2+32],
		metadata.FactoryDigest[:],
	)
	copy(region.Payload[actorStateDescriptorDigestOffsetV2:actorStateDescriptorDigestOffsetV2+32],
		metadata.StateDescriptorDigest[:],
	)
	copy(region.Payload[actorStateCallABIDigestOffsetV2:actorStateCallABIDigestOffsetV2+32],
		metadata.CallABIDigest[:],
	)
	copy(region.Payload[actorStateOwnerDigestOffsetV2:actorStateOwnerDigestOffsetV2+32],
		metadata.OwnerDigest[:],
	)
	zeroActorStateBytesV2(region.Payload[actorStateReservedOffsetV2:])
}

func zeroActorStateBytesV2(data []byte) {
	for index := range data {
		data[index] = 0
	}
}

func readActorStateMetadataV2(
	region *ActorTaskOwnedRegionV1,
) actorStateMetadataV2 {
	if region == nil {
		return actorStateMetadataV2{}
	}
	payload := region.Payload[:]
	metadata := actorStateMetadataV2{
		Generation: binary.LittleEndian.Uint64(
			payload[actorStateGenerationOffsetV2 : actorStateGenerationOffsetV2+8],
		),
		ActorRef: runtimeabi.ActorRefV1{
			ActorSlot: binary.LittleEndian.Uint32(
				payload[actorStateRefOffsetV2 : actorStateRefOffsetV2+4],
			),
			RouteIndex: binary.LittleEndian.Uint32(
				payload[actorStateRefOffsetV2+4 : actorStateRefOffsetV2+8],
			),
			Generation: binary.LittleEndian.Uint64(
				payload[actorStateRefOffsetV2+8 : actorStateRefOffsetV2+16],
			),
		},
		FactoryRegistryID: binary.LittleEndian.Uint32(
			payload[actorStateFactoryIDOffsetV2 : actorStateFactoryIDOffsetV2+4],
		),
		Alignment: binary.LittleEndian.Uint32(
			payload[actorStateAlignmentOffsetV2 : actorStateAlignmentOffsetV2+4],
		),
		CallSequence: binary.LittleEndian.Uint64(
			payload[actorStateCallSequenceOffsetV2 : actorStateCallSequenceOffsetV2+8],
		),
		StateBytes: binary.LittleEndian.Uint64(
			payload[actorStateBytesOffsetV2 : actorStateBytesOffsetV2+8],
		),
		Allocation: runtimeabi.MemoryRawAllocationV1{
			PayloadPtr: binary.LittleEndian.Uint64(
				payload[actorStateAllocationOffsetV2 : actorStateAllocationOffsetV2+8],
			),
			Token: binary.LittleEndian.Uint64(
				payload[actorStateAllocationOffsetV2+8 : actorStateAllocationOffsetV2+16],
			),
			UsableBytes: binary.LittleEndian.Uint64(
				payload[actorStateAllocationOffsetV2+16 : actorStateAllocationOffsetV2+24],
			),
			DomainHandle: binary.LittleEndian.Uint64(
				payload[actorStateAllocationOffsetV2+24 : actorStateAllocationOffsetV2+32],
			),
			AllocatorAuthority: binary.LittleEndian.Uint64(
				payload[actorStateAllocationOffsetV2+32 : actorStateAllocationOffsetV2+40],
			),
		},
	}
	copy(
		metadata.FactoryDigest[:],
		payload[actorStateFactoryDigestOffsetV2:actorStateFactoryDigestOffsetV2+32],
	)
	copy(
		metadata.StateDescriptorDigest[:],
		payload[actorStateDescriptorDigestOffsetV2:actorStateDescriptorDigestOffsetV2+32],
	)
	copy(
		metadata.CallABIDigest[:],
		payload[actorStateCallABIDigestOffsetV2:actorStateCallABIDigestOffsetV2+32],
	)
	copy(
		metadata.OwnerDigest[:],
		payload[actorStateOwnerDigestOffsetV2:actorStateOwnerDigestOffsetV2+32],
	)
	return metadata
}
