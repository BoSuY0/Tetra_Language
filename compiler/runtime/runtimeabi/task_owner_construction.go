package runtimeabi

import (
	"crypto/sha256"
	"encoding/binary"
	"fmt"
)

const (
	TaskOwnerConstructionABIVersionV3 = 3

	TaskOwnerCompositeBytesV3       = 3_670_016
	TaskOwnerRowBytesV3             = 896
	TaskOwnerRowCountV3             = 4_096
	TaskOwnerRuntimeHandleV3        = 3
	TaskOwnerTaskOrdinalV3          = 0
	TaskOwnerTaskHandleV3           = 1
	TaskOwnerTaskGenerationV3       = 2
	TaskOwnerMappingGenerationV3    = 1
	TaskOwnerWorkerPhysicalIDV3     = 1
	TaskOwnerWorkerGenerationV3     = 1
	TaskOwnerTicketGenerationV3     = 1
	TaskOwnerActivationGenerationV3 = 2

	TaskOwnerPayloadAllocationBytesV3 = 1
	TaskOwnerCandidateBytesV3         = 128
	TaskOwnerResultReserveBytesV3     = 136
	TaskOwnerSchedulerStackBytesV3    = 65_536

	TaskOwnerNativeStateBytesV3        = 512
	TaskOwnerConstructionRecordBytesV3 = 336
	TaskOwnerCensusRecordBytesV3       = 128
	TaskOwnerProgramBindingBytesV3     = 384
	TaskOwnerLeaseTokenBytesV3         = 16
	TaskOwnerChildIdentityBytesV3      = MemoryActorChildRowBytesV1
	TaskOwnerChildCountV3              = MemoryActorChildCountV1
	TaskOwnerRequiredOperationMaskV3   = (1 << 6) - 1

	TaskOwnerValidatorProofOffsetV4      = 464
	TaskOwnerValidatorProofConstructedV4 = 1
	TaskOwnerValidatorProofPublishedV4   = 2
	TaskOwnerValidatorProofConsumedV4    = 3

	TaskOwnerSchedulerManifestOffsetV3     = 32
	TaskOwnerSchedulerManifestBytesV3      = 96
	TaskOwnerSchedulerLocatorSiteV3        = TaskOwnerSchedulerManifestOffsetV3 + 8
	TaskOwnerSchedulerOwnerCallSiteV3      = TaskOwnerSchedulerManifestOffsetV3 + 12
	TaskOwnerSchedulerOwnerReturnV3        = TaskOwnerSchedulerManifestOffsetV3 + 16
	TaskOwnerSchedulerTemplateOffsetV3     = TaskOwnerSchedulerManifestOffsetV3 + 20
	TaskOwnerSchedulerRegistryOffsetV3     = TaskOwnerSchedulerManifestOffsetV3 + 24
	TaskOwnerSchedulerSourceRegistrySiteV4 = TaskOwnerSchedulerManifestOffsetV3 + 32

	TaskOwnerKernelRuntimeGlobalSymbolV3 = "__tetra_kernel_runtime_global_v1"
	TaskOwnerRuntimeSourceSymbolV3       = "__rtm_actor_runtime_entry_source_v3"
	TaskOwnerTicketArenaSymbolV3         = "__tetra_kernel_ticket_arena_bootstrap_v2"
	TaskOwnerChildLedgerV3Symbol         = "__tetra_task_owner_child_ledger_v3"

	TaskOwnerConstructV3Symbol         = "__tetra_task_owner_construct_v3"
	TaskOwnerPrivateQueryV3Symbol      = "__tetra_task_owner_private_binding_query_v3"
	TaskOwnerActivationPublishV3Symbol = "__tetra_task_owner_activation_publish_v3"
	TaskOwnerProtectedEntryV3Symbol    = "__tetra_task_owner_protected_entry_v3"
	TaskOwnerKernelHandoffV3Symbol     = "__tetra_task_owner_kernel_handoff_v3"
	TaskOwnerCancelV3Symbol            = "__tetra_task_owner_cancel_v3"
	TaskOwnerRetainedFinalizeV3Symbol  = "__tetra_task_owner_retained_finalize_v3"
	TaskOwnerLeaseClaimV3Symbol        = "__tetra_task_owner_lease_claim_v3"
	TaskOwnerScopeDrainV3Symbol        = "__tetra_task_owner_scope_drain_v3"
	TaskOwnerWorkerJoinV3Symbol        = "__tetra_task_owner_worker_join_v3"
	TaskOwnerDomainCloseV3Symbol       = "__tetra_task_owner_domain_close_v3"
	TaskOwnerCensusGetV3Symbol         = "__tetra_task_owner_census_get_v3"
	TaskOwnerConstructionGetV3Symbol   = "__tetra_task_owner_construction_get_v3"
	TaskOwnerLeaseReleaseV3Symbol      = "__tetra_task_owner_lease_release_v3"
	TaskOwnerChildIdentityGetV3Symbol  = "__tetra_task_owner_child_identity_get_v3"
	TaskOwnerChildPrepareV3Symbol      = "__tetra_task_owner_child_prepare_v3"
	TaskOwnerChildDigestGetV3Symbol    = "__tetra_task_owner_child_digest_get_v3"
	TaskOwnerChildUnmapOnceV3Symbol    = "__tetra_task_owner_child_unmap_once_v3"
	TaskOwnerChildReleaseV3Symbol      = "__tetra_task_owner_child_release_charge_v3"
	TaskOwnerChildrenFreezeV3Symbol    = "__tetra_task_owner_children_freeze_v3"
	TaskOwnerNativeStateSymbolV3       = "__tetra_task_owner_native_state_v3"
)

const TaskOwnerSchedulerManifestMagicV3 = "TOWNS3\x00\x00"

type TaskOwnerConstructionPhaseV3 uint32

const (
	TaskOwnerPhaseVirginV3 TaskOwnerConstructionPhaseV3 = iota
	TaskOwnerPhaseConstructingV3
	TaskOwnerPhaseActivatedV3
	TaskOwnerPhaseRunningV3
	TaskOwnerPhaseHandedOffV3
	TaskOwnerPhaseCancelledV3
	TaskOwnerPhaseScopeFinalizingV3
	TaskOwnerPhaseLeaseIssuedV3
	TaskOwnerPhaseDrainedV3
	TaskOwnerPhaseWorkerJoinedV3
	TaskOwnerPhaseDomainClosedV3
	TaskOwnerPhaseFrozenV3
	TaskOwnerPhaseRolledBackV3
	TaskOwnerPhaseFailedV3
)

type TaskOwnerNativeStatusV3 uint32

const (
	TaskOwnerStatusOKV3 TaskOwnerNativeStatusV3 = iota
	TaskOwnerStatusInvalidArgumentV3
	TaskOwnerStatusInvalidStateV3
	TaskOwnerStatusStaleLeaseV3
	TaskOwnerStatusIdentityMismatchV3
	TaskOwnerStatusAllocationFailedV3
	TaskOwnerStatusRollbackFailedV3
	TaskOwnerStatusCorruptV3
)

type TaskOwnerLeaseOperationV3 uint32

const (
	TaskOwnerLeaseScopeDrainV3 TaskOwnerLeaseOperationV3 = iota + 1
	TaskOwnerLeaseWorkerJoinV3
	TaskOwnerLeaseDomainCloseV3
	TaskOwnerLeaseCensusReadV3
	TaskOwnerLeaseConstructionReadV3
	TaskOwnerLeaseChildrenTerminalV3
)

// TaskOwnerPrivateBindingKindV3 distinguishes the privileged rel32
// bindings retained for the final-image transaction. Ordinary TOBJ
// relocations cannot create either capability.
type TaskOwnerPrivateBindingKindV3 uint8

const (
	TaskOwnerPrivateLocatorV3 TaskOwnerPrivateBindingKindV3 = iota + 1
	TaskOwnerPrivateReturnGateV3
	TaskOwnerPrivateProviderBSSV3
	TaskOwnerPrivateSourceRegistryV4
)

// TaskOwnerPrivateBindingSiteV3 is immutable comparison data. SourceOffset is
// the four-byte displacement field, and TargetOffset is relative to the target
// object's section selected by the binding kind. It is not patch authority.
type TaskOwnerPrivateBindingSiteV3 struct {
	Kind               TaskOwnerPrivateBindingKindV3
	SourceRole         TaskOwnerObjectRoleV3
	SourceOffset       uint32
	TargetRole         TaskOwnerObjectRoleV3
	TargetOffset       uint32
	TargetModule       string
	SourceObjectDigest [32]byte
	TargetObjectDigest [32]byte
}

type TaskOwnerEndpointContractV3 struct {
	Name           string
	ParamSlots     uint16
	ReturnSlots    uint16
	Operation      TaskOwnerLeaseOperationV3
	ContractDigest [32]byte
	PhysicalDigest [32]byte
}

type TaskOwnerConstructionContractV3 struct {
	ABIVersion     uint32
	StateBytes     uint32
	RecordBytes    uint32
	CensusBytes    uint32
	Endpoints      [19]TaskOwnerEndpointContractV3
	LayoutDigest   [32]byte
	ContractDigest [32]byte
}

func BuildTaskOwnerConstructionContractV3() TaskOwnerConstructionContractV3 {
	definitions := [...]struct {
		name        string
		params      uint16
		returns     uint16
		operation   TaskOwnerLeaseOperationV3
		registerABI string
	}{
		{TaskOwnerConstructV3Symbol, 0, 1, 0, "return=rax:status"},
		{TaskOwnerPrivateQueryV3Symbol, 7, 1, 0,
			"params=rdi:domain,rsi:authority,rdx:owner-kind,rcx:owner-handle," +
				"r8:generation,r9:row,stack:mapping-generation;return=rax:status"},
		{TaskOwnerKernelHandoffV3Symbol, 0, 1, 0,
			"context=r15:worker-local;return=rax:status"},
		{TaskOwnerCancelV3Symbol, 1, 1, 0, "params=rdi:cause;return=rax:status"},
		{TaskOwnerRetainedFinalizeV3Symbol, 0, 1, 0, "return=rax:status"},
		{TaskOwnerLeaseClaimV3Symbol, 1, 4, 0,
			"params=rdi:operation;return=rax:status,rdx:token-low,r8:token-high,r9:epoch"},
		{TaskOwnerScopeDrainV3Symbol, 3, 1, TaskOwnerLeaseScopeDrainV3,
			"params=rdi:token-low,rsi:token-high,rdx:epoch;return=rax:status"},
		{TaskOwnerWorkerJoinV3Symbol, 3, 1, TaskOwnerLeaseWorkerJoinV3,
			"params=rdi:token-low,rsi:token-high,rdx:epoch;return=rax:status"},
		{TaskOwnerDomainCloseV3Symbol, 3, 1, TaskOwnerLeaseDomainCloseV3,
			"params=rdi:token-low,rsi:token-high,rdx:epoch;return=rax:status"},
		{TaskOwnerCensusGetV3Symbol, 4, 1, TaskOwnerLeaseCensusReadV3,
			"params=rdi:token-low,rsi:token-high,rdx:epoch,rcx:out128;return=rax:status"},
		{TaskOwnerConstructionGetV3Symbol, 4, 1, TaskOwnerLeaseConstructionReadV3,
			"params=rdi:token-low,rsi:token-high,rdx:epoch,rcx:out336;return=rax:status"},
		{TaskOwnerLeaseReleaseV3Symbol, 3, 1, 0,
			"params=rdi:token-low,rsi:token-high,rdx:epoch;return=rax:status"},
		{TaskOwnerChildIdentityGetV3Symbol, 5, 1, TaskOwnerLeaseChildrenTerminalV3,
			"params=rdi:token-low,rsi:token-high,rdx:epoch,rcx:kind,r8:out192;" +
				"return=rax:status"},
		{TaskOwnerChildPrepareV3Symbol, 4, 1, TaskOwnerLeaseChildrenTerminalV3,
			"params=rdi:token-low,rsi:token-high,rdx:epoch,rcx:kind;return=rax:status"},
		{TaskOwnerChildDigestGetV3Symbol, 5, 1, TaskOwnerLeaseChildrenTerminalV3,
			"params=rdi:token-low,rsi:token-high,rdx:epoch,rcx:kind,r8:out32;" +
				"return=rax:status"},
		{TaskOwnerChildUnmapOnceV3Symbol, 4, 1, TaskOwnerLeaseChildrenTerminalV3,
			"params=rdi:token-low,rsi:token-high,rdx:epoch,rcx:kind;return=rax:status"},
		{TaskOwnerChildReleaseV3Symbol, 6, 1, TaskOwnerLeaseChildrenTerminalV3,
			"params=rdi:token-low,rsi:token-high,rdx:epoch,rcx:kind," +
				"r8:receipt128,r9:receipt-digest32;return=rax:status"},
		{TaskOwnerChildrenFreezeV3Symbol, 3, 1, TaskOwnerLeaseChildrenTerminalV3,
			"params=rdi:token-low,rsi:token-high,rdx:epoch;return=rax:status"},
		{TaskOwnerActivationPublishV3Symbol, 6, 2, 0,
			"params=kernel-turn-publish-v2;return=rax:ticket-handle,rdx:rollback-handle"},
	}
	result := TaskOwnerConstructionContractV3{
		ABIVersion:  TaskOwnerConstructionABIVersionV3,
		StateBytes:  TaskOwnerNativeStateBytesV3,
		RecordBytes: TaskOwnerConstructionRecordBytesV3,
		CensusBytes: TaskOwnerCensusRecordBytesV3,
	}
	for index, definition := range definitions {
		logical := fmt.Sprintf(
			"schema=tetra.task-owner.endpoint.v3\ntarget=linux-x64\nname=%s\nparams=%d\n"+
				"returns=%d\noperation=%d\nstate=private-rip-relative\nready-flag=absent\n",
			definition.name,
			definition.params,
			definition.returns,
			definition.operation,
		)
		physical := logical + "sysv=" + definition.registerABI + "\n"
		result.Endpoints[index] = TaskOwnerEndpointContractV3{
			Name:           definition.name,
			ParamSlots:     definition.params,
			ReturnSlots:    definition.returns,
			Operation:      definition.operation,
			ContractDigest: sha256.Sum256([]byte(logical)),
			PhysicalDigest: sha256.Sum256([]byte(physical)),
		}
	}
	result.LayoutDigest = sha256.Sum256([]byte(taskOwnerLayoutPreimageV3))
	h := sha256.New()
	h.Write([]byte("tetra.task-owner.construction-contract.v3\x00"))
	var scalar [16]byte
	binary.LittleEndian.PutUint32(scalar[0:4], result.ABIVersion)
	binary.LittleEndian.PutUint32(scalar[4:8], result.StateBytes)
	binary.LittleEndian.PutUint32(scalar[8:12], result.RecordBytes)
	binary.LittleEndian.PutUint32(scalar[12:16], result.CensusBytes)
	h.Write(scalar[:])
	h.Write(result.LayoutDigest[:])
	for _, endpoint := range result.Endpoints {
		h.Write([]byte(endpoint.Name))
		h.Write([]byte{0})
		var signature [8]byte
		binary.LittleEndian.PutUint16(signature[0:2], endpoint.ParamSlots)
		binary.LittleEndian.PutUint16(signature[2:4], endpoint.ReturnSlots)
		binary.LittleEndian.PutUint32(signature[4:8], uint32(endpoint.Operation))
		h.Write(signature[:])
		h.Write(endpoint.ContractDigest[:])
		h.Write(endpoint.PhysicalDigest[:])
	}
	copy(result.ContractDigest[:], h.Sum(nil))
	return result
}

func ValidateTaskOwnerConstructionContractV3(contract TaskOwnerConstructionContractV3) error {
	if contract != BuildTaskOwnerConstructionContractV3() {
		return fmt.Errorf("Task owner construction v3: contract changed")
	}
	return nil
}

const taskOwnerLayoutPreimageV3 = "schema=tetra.task-owner.native-state.v3\n" +
	"state_bytes=512\nrecord_bytes=336\ncensus_bytes=128\n" +
	"owner=runtime-handle-3\ncomposite=3670016,row=896,count=4096,mapping-generation=1\n" +
	"task=ordinal-0,handle-1,generation-2,payload-allocation=1,result-reserve=136\n" +
	"worker=physical-1,generation-1,worker-local=192\n" +
	"ticket=activation-ordinal-0,generation-1,slot=192\n" +
	"scheduler-stack=65536\nlease=token128+epoch64+operation32,single-live\n" +
	"children=6,same-runtime-owner-ledger,terminal-lease-operation=6\n" +
	"handoff-revokes-reader=true\ncancel-revokes-reader=true\nready-flag=absent\n"

type TaskOwnerProgramInputV3 struct {
	EntrySymbol             string
	ProgramID               uint32
	PayloadLogicalBytes     uint64
	PayloadDescriptorDigest [32]byte
	ResultDescriptorDigest  [32]byte
	TransferPlanDigest      [32]byte
	ProgramRowDigest        [32]byte
	RegistryDigest          [32]byte
	SourceObjectDigest      [32]byte
	SourceCodeDigest        [32]byte
	SourceManifestDigest    [32]byte
	LocatorObjectDigest     [32]byte
}

// TaskOwnerProgramBindingV3 is immutable comparison data. It is not a permit,
// a construction lease, or proof that the compiler owned the source.
type TaskOwnerProgramBindingV3 struct {
	entrySymbol string
	wire        [TaskOwnerProgramBindingBytesV3]byte
	seal        [32]byte
}

func BuildTaskOwnerProgramBindingV3(
	input TaskOwnerProgramInputV3,
) (TaskOwnerProgramBindingV3, error) {
	var result TaskOwnerProgramBindingV3
	if input.EntrySymbol == "" || input.ProgramID < 0x1000 || input.ProgramID > 0x1fff ||
		input.PayloadLogicalBytes != 0 {
		return result, fmt.Errorf("Task owner construction v3: invalid program identity")
	}
	for _, digest := range [][32]byte{
		input.PayloadDescriptorDigest,
		input.ResultDescriptorDigest,
		input.TransferPlanDigest,
		input.ProgramRowDigest,
		input.RegistryDigest,
		input.SourceObjectDigest,
		input.SourceCodeDigest,
		input.SourceManifestDigest,
		input.LocatorObjectDigest,
	} {
		if digest == ([32]byte{}) {
			return TaskOwnerProgramBindingV3{}, fmt.Errorf(
				"Task owner construction v3: zero program digest",
			)
		}
	}
	binary.LittleEndian.PutUint32(result.wire[0:4], TaskOwnerConstructionABIVersionV3)
	binary.LittleEndian.PutUint32(result.wire[4:8], TaskOwnerProgramBindingBytesV3)
	binary.LittleEndian.PutUint32(result.wire[8:12], input.ProgramID)
	binary.LittleEndian.PutUint64(result.wire[16:24], input.PayloadLogicalBytes)
	binary.LittleEndian.PutUint64(result.wire[24:32], TaskOwnerPayloadAllocationBytesV3)
	binary.LittleEndian.PutUint64(result.wire[32:40], TaskOwnerResultReserveBytesV3)
	binary.LittleEndian.PutUint64(result.wire[40:48], TaskOwnerCandidateBytesV3)
	nameDigest := sha256.Sum256([]byte(input.EntrySymbol))
	copy(result.wire[48:80], nameDigest[:])
	for index, digest := range [][32]byte{
		input.SourceObjectDigest,
		input.SourceCodeDigest,
		input.SourceManifestDigest,
		input.RegistryDigest,
		input.ProgramRowDigest,
		input.PayloadDescriptorDigest,
		input.ResultDescriptorDigest,
		input.TransferPlanDigest,
		input.LocatorObjectDigest,
	} {
		start := 80 + index*32
		copy(result.wire[start:start+32], digest[:])
	}
	result.entrySymbol = input.EntrySymbol
	result.seal = taskOwnerProgramSealV3(result.entrySymbol, result.wire)
	return result, nil
}

func (binding TaskOwnerProgramBindingV3) ValidateV3() error {
	if binding.entrySymbol == "" ||
		binary.LittleEndian.Uint32(binding.wire[0:4]) != TaskOwnerConstructionABIVersionV3 ||
		binary.LittleEndian.Uint32(binding.wire[4:8]) != TaskOwnerProgramBindingBytesV3 ||
		binding.seal != taskOwnerProgramSealV3(binding.entrySymbol, binding.wire) {
		return fmt.Errorf("Task owner construction v3: program binding seal differs")
	}
	input := TaskOwnerProgramInputV3{
		EntrySymbol:             binding.entrySymbol,
		ProgramID:               binary.LittleEndian.Uint32(binding.wire[8:12]),
		PayloadLogicalBytes:     binary.LittleEndian.Uint64(binding.wire[16:24]),
		SourceObjectDigest:      taskOwnerDigestAtV3(binding.wire[:], 80),
		SourceCodeDigest:        taskOwnerDigestAtV3(binding.wire[:], 112),
		SourceManifestDigest:    taskOwnerDigestAtV3(binding.wire[:], 144),
		RegistryDigest:          taskOwnerDigestAtV3(binding.wire[:], 176),
		ProgramRowDigest:        taskOwnerDigestAtV3(binding.wire[:], 208),
		PayloadDescriptorDigest: taskOwnerDigestAtV3(binding.wire[:], 240),
		ResultDescriptorDigest:  taskOwnerDigestAtV3(binding.wire[:], 272),
		TransferPlanDigest:      taskOwnerDigestAtV3(binding.wire[:], 304),
		LocatorObjectDigest:     taskOwnerDigestAtV3(binding.wire[:], 336),
	}
	want, err := BuildTaskOwnerProgramBindingV3(input)
	if err != nil || want != binding {
		return fmt.Errorf("Task owner construction v3: program binding changed")
	}
	return nil
}

func (binding TaskOwnerProgramBindingV3) EntrySymbolV3() string {
	return binding.entrySymbol
}

func (binding TaskOwnerProgramBindingV3) ProgramIDV3() uint32 {
	return binary.LittleEndian.Uint32(binding.wire[8:12])
}

func (binding TaskOwnerProgramBindingV3) BytesV3() [TaskOwnerProgramBindingBytesV3]byte {
	return binding.wire
}

func (binding TaskOwnerProgramBindingV3) DigestV3() [32]byte {
	h := sha256.New()
	h.Write([]byte("tetra.task-owner.program-binding.v3\x00"))
	h.Write([]byte(binding.entrySymbol))
	h.Write([]byte{0})
	h.Write(binding.wire[:])
	var result [32]byte
	copy(result[:], h.Sum(nil))
	return result
}

func (binding TaskOwnerProgramBindingV3) DigestFieldV3(offset int) [32]byte {
	if offset < 80 || offset > 336 || (offset-80)%32 != 0 {
		return [32]byte{}
	}
	return taskOwnerDigestAtV3(binding.wire[:], offset)
}

func taskOwnerProgramSealV3(
	entry string,
	wire [TaskOwnerProgramBindingBytesV3]byte,
) [32]byte {
	h := sha256.New()
	h.Write([]byte("tetra.task-owner.program-seal.v3\x00"))
	h.Write([]byte(entry))
	h.Write([]byte{0})
	h.Write(wire[:])
	var result [32]byte
	copy(result[:], h.Sum(nil))
	return result
}

type TaskOwnerObjectRoleV3 uint32

const (
	TaskOwnerObjectMemoryProviderV3 TaskOwnerObjectRoleV3 = iota + 1
	TaskOwnerObjectPrivateQueryV3
	TaskOwnerObjectMemoryOwnerExtensionV3
	TaskOwnerObjectKernelCoreV3
	TaskOwnerObjectKernelNativeIOV3
	TaskOwnerObjectRuntimeOwnerV3
	TaskOwnerObjectTicketArenaV3
	TaskOwnerObjectProtectedCallerV3
	TaskOwnerObjectSourceLeafV3
	TaskOwnerObjectLocatorPageV3
	TaskOwnerObjectSchedulerV3
	TaskOwnerObjectMaintenanceV3
	TaskOwnerObjectRoleLimitV3
)

const TaskOwnerObjectRoleCountV3 = int(TaskOwnerObjectRoleLimitV3 - 1)

type TaskOwnerObjectDigestSetV3 struct {
	objects  [TaskOwnerObjectRoleCountV3][32]byte
	program  [32]byte
	identity [32]byte
	children [32]byte
	edges    [32]byte
	seal     [32]byte
}

func BuildTaskOwnerObjectDigestSetV3(
	objects [TaskOwnerObjectRoleCountV3][32]byte,
	program TaskOwnerProgramBindingV3,
	identity [32]byte,
	children [32]byte,
	edges [32]byte,
) (TaskOwnerObjectDigestSetV3, error) {
	var result TaskOwnerObjectDigestSetV3
	if err := program.ValidateV3(); err != nil || identity == ([32]byte{}) ||
		children == ([32]byte{}) || edges == ([32]byte{}) {
		return result, fmt.Errorf("Task owner construction v3: object-set identity is incomplete")
	}
	for _, digest := range objects {
		if digest == ([32]byte{}) {
			return TaskOwnerObjectDigestSetV3{}, fmt.Errorf(
				"Task owner construction v3: object role is absent",
			)
		}
	}
	result.objects = objects
	result.program = program.DigestV3()
	result.identity = identity
	result.children = children
	result.edges = edges
	result.seal = taskOwnerObjectSetSealV3(result)
	return result, nil
}

func (set TaskOwnerObjectDigestSetV3) ValidateV3() error {
	if set.program == ([32]byte{}) || set.identity == ([32]byte{}) ||
		set.children == ([32]byte{}) || set.edges == ([32]byte{}) ||
		set.seal != taskOwnerObjectSetSealV3(set) {
		return fmt.Errorf("Task owner construction v3: object-set seal differs")
	}
	for _, digest := range set.objects {
		if digest == ([32]byte{}) {
			return fmt.Errorf("Task owner construction v3: object-set role is absent")
		}
	}
	return nil
}

func (set TaskOwnerObjectDigestSetV3) ObjectDigestV3(role TaskOwnerObjectRoleV3) [32]byte {
	if role == 0 || role >= TaskOwnerObjectRoleLimitV3 {
		return [32]byte{}
	}
	return set.objects[role-1]
}

func (set TaskOwnerObjectDigestSetV3) ProgramDigestV3() [32]byte      { return set.program }
func (set TaskOwnerObjectDigestSetV3) IdentityDigestV3() [32]byte     { return set.identity }
func (set TaskOwnerObjectDigestSetV3) ChildBindingDigestV3() [32]byte { return set.children }
func (set TaskOwnerObjectDigestSetV3) EdgeDigestV3() [32]byte         { return set.edges }

func (set TaskOwnerObjectDigestSetV3) DigestV3() [32]byte { return set.seal }

func taskOwnerObjectSetSealV3(set TaskOwnerObjectDigestSetV3) [32]byte {
	h := sha256.New()
	h.Write([]byte("tetra.task-owner.object-set.v3\x00"))
	contract := BuildTaskOwnerConstructionContractV3()
	h.Write(contract.ContractDigest[:])
	for _, digest := range set.objects {
		h.Write(digest[:])
	}
	h.Write(set.program[:])
	h.Write(set.identity[:])
	h.Write(set.children[:])
	h.Write(set.edges[:])
	var result [32]byte
	copy(result[:], h.Sum(nil))
	return result
}

const (
	TaskOwnerRecordPhaseOffsetV3              = 8
	TaskOwnerRecordLeaseEpochOffsetV3         = 16
	TaskOwnerRecordRuntimeHandleOffsetV3      = 24
	TaskOwnerRecordLifecycleGenerationV3      = 32
	TaskOwnerRecordMappingBaseOffsetV3        = 40
	TaskOwnerRecordMappingBytesOffsetV3       = 48
	TaskOwnerRecordMappingGenerationOffsetV3  = 56
	TaskOwnerRecordTaskRowOffsetV3            = 64
	TaskOwnerRecordTaskOrdinalOffsetV3        = 72
	TaskOwnerRecordTaskGenerationOffsetV3     = 80
	TaskOwnerRecordDomainOffsetV3             = 88
	TaskOwnerRecordAuthorityOffsetV3          = 96
	TaskOwnerRecordWorkerLocalOffsetV3        = 104
	TaskOwnerRecordWorkerPhysicalOffsetV3     = 112
	TaskOwnerRecordWorkerGenerationOffsetV3   = 120
	TaskOwnerRecordTicketArenaOffsetV3        = 128
	TaskOwnerRecordTicketOffsetV3             = 136
	TaskOwnerRecordTicketGenerationOffsetV3   = 144
	TaskOwnerRecordActivationGenerationV3     = 152
	TaskOwnerRecordPayloadPointerOffsetV3     = 160
	TaskOwnerRecordPayloadTokenOffsetV3       = 168
	TaskOwnerRecordPayloadBytesOffsetV3       = 176
	TaskOwnerRecordResultPointerOffsetV3      = 184
	TaskOwnerRecordResultTokenOffsetV3        = 192
	TaskOwnerRecordResultBytesOffsetV3        = 200
	TaskOwnerRecordScopeGenerationOffsetV3    = 208
	TaskOwnerRecordAllocationBirthsOffsetV3   = 216
	TaskOwnerRecordAllocationReleasesOffsetV3 = 224
	TaskOwnerRecordRollbackCountOffsetV3      = 232
	TaskOwnerRecordQueryCountOffsetV3         = 240
	TaskOwnerRecordEntryCountOffsetV3         = 248
	TaskOwnerRecordHandoffCountOffsetV3       = 256
	TaskOwnerRecordCancelCountOffsetV3        = 264
	TaskOwnerRecordProgramDigestOffsetV3      = 272
	TaskOwnerRecordDigestOffsetV3             = 304

	// After scope drain, operation 6 reuses the closed payload/result window.
	// The frozen getter exposes these terminal names, never allocation aliases.
	TaskOwnerRecordChildLedgerBaseOffsetV3   = TaskOwnerRecordPayloadPointerOffsetV3
	TaskOwnerRecordChildLedgerBytesOffsetV3  = TaskOwnerRecordPayloadTokenOffsetV3
	TaskOwnerRecordChildTerminalMaskOffsetV3 = TaskOwnerRecordPayloadBytesOffsetV3
	TaskOwnerRecordChildLedgerDigestOffsetV3 = TaskOwnerRecordResultPointerOffsetV3
)

const (
	TaskOwnerCensusPhaseOffsetV3              = 8
	TaskOwnerCensusAllocationBirthsOffsetV3   = 16
	TaskOwnerCensusAllocationReleasesOffsetV3 = 24
	TaskOwnerCensusLiveAllocationsOffsetV3    = 32
	TaskOwnerCensusLiveMappingsOffsetV3       = 40
	TaskOwnerCensusLiveWorkersOffsetV3        = 48
	TaskOwnerCensusLiveDomainsOffsetV3        = 56
	TaskOwnerCensusActiveTicketsOffsetV3      = 64
	TaskOwnerCensusLeaseEpochOffsetV3         = 72
	TaskOwnerCensusExecutedMaskOffsetV3       = 80
	TaskOwnerCensusFlagsOffsetV3              = 88
	TaskOwnerCensusChildTerminalMaskOffsetV3  = TaskOwnerCensusFlagsOffsetV3
	TaskOwnerCensusDigestOffsetV3             = 96
)

func ValidateTaskOwnerConstructionRecordV3(
	record [TaskOwnerConstructionRecordBytesV3]byte,
) error {
	if binary.LittleEndian.Uint32(record[0:4]) != TaskOwnerConstructionABIVersionV3 ||
		binary.LittleEndian.Uint32(record[4:8]) != TaskOwnerConstructionRecordBytesV3 {
		return fmt.Errorf("Task owner construction v3: record header differs")
	}
	phaseWord := binary.LittleEndian.Uint64(record[TaskOwnerRecordPhaseOffsetV3:])
	phase := TaskOwnerConstructionPhaseV3(phaseWord)
	lifecycleGeneration := binary.LittleEndian.Uint64(
		record[TaskOwnerRecordLifecycleGenerationV3:],
	)
	ticketGeneration := binary.LittleEndian.Uint64(
		record[TaskOwnerRecordTicketGenerationOffsetV3:],
	)
	wantLifecycle, wantTicket := uint64(0), uint64(0)
	switch phase {
	case TaskOwnerPhaseActivatedV3, TaskOwnerPhaseRunningV3:
		wantLifecycle, wantTicket = 2, 1
	case TaskOwnerPhaseHandedOffV3, TaskOwnerPhaseCancelledV3:
		wantLifecycle, wantTicket = 3, 2
	case TaskOwnerPhaseScopeFinalizingV3, TaskOwnerPhaseLeaseIssuedV3,
		TaskOwnerPhaseDrainedV3, TaskOwnerPhaseWorkerJoinedV3,
		TaskOwnerPhaseDomainClosedV3, TaskOwnerPhaseFrozenV3:
		wantLifecycle, wantTicket = 4, 2
	}
	mappingBase := binary.LittleEndian.Uint64(record[TaskOwnerRecordMappingBaseOffsetV3:])
	taskRow := binary.LittleEndian.Uint64(record[TaskOwnerRecordTaskRowOffsetV3:])
	ticketArena := binary.LittleEndian.Uint64(record[TaskOwnerRecordTicketArenaOffsetV3:])
	if uint64(phase) != phaseWord || phase < TaskOwnerPhaseActivatedV3 ||
		phase > TaskOwnerPhaseFrozenV3 ||
		phase == TaskOwnerPhaseRolledBackV3 || phase == TaskOwnerPhaseFailedV3 ||
		binary.LittleEndian.Uint64(record[TaskOwnerRecordLeaseEpochOffsetV3:]) == 0 ||
		binary.LittleEndian.Uint64(record[TaskOwnerRecordRuntimeHandleOffsetV3:]) !=
			TaskOwnerRuntimeHandleV3 ||
		lifecycleGeneration != wantLifecycle ||
		mappingBase == 0 || mappingBase%4_096 != 0 ||
		binary.LittleEndian.Uint64(record[TaskOwnerRecordMappingBytesOffsetV3:]) !=
			TaskOwnerCompositeBytesV3 ||
		binary.LittleEndian.Uint64(record[TaskOwnerRecordMappingGenerationOffsetV3:]) !=
			TaskOwnerMappingGenerationV3 ||
		taskRow != mappingBase+TaskOwnerTaskOrdinalV3*TaskOwnerRowBytesV3 ||
		binary.LittleEndian.Uint64(record[TaskOwnerRecordTaskOrdinalOffsetV3:]) !=
			TaskOwnerTaskOrdinalV3 ||
		binary.LittleEndian.Uint64(record[TaskOwnerRecordTaskGenerationOffsetV3:]) !=
			TaskOwnerTaskGenerationV3 ||
		binary.LittleEndian.Uint64(record[TaskOwnerRecordDomainOffsetV3:]) == 0 ||
		binary.LittleEndian.Uint64(record[TaskOwnerRecordAuthorityOffsetV3:]) == 0 ||
		binary.LittleEndian.Uint64(record[TaskOwnerRecordWorkerLocalOffsetV3:]) == 0 ||
		binary.LittleEndian.Uint64(record[TaskOwnerRecordWorkerLocalOffsetV3:])%64 != 0 ||
		binary.LittleEndian.Uint64(record[TaskOwnerRecordWorkerPhysicalOffsetV3:]) !=
			TaskOwnerWorkerPhysicalIDV3 ||
		binary.LittleEndian.Uint64(record[TaskOwnerRecordWorkerGenerationOffsetV3:]) !=
			TaskOwnerWorkerGenerationV3 ||
		ticketArena == 0 || ticketArena%4_096 != 0 ||
		binary.LittleEndian.Uint64(record[TaskOwnerRecordTicketOffsetV3:]) != ticketArena ||
		ticketGeneration != wantTicket ||
		binary.LittleEndian.Uint64(record[TaskOwnerRecordActivationGenerationV3:]) !=
			TaskOwnerActivationGenerationV3 ||
		binary.LittleEndian.Uint64(record[TaskOwnerRecordRollbackCountOffsetV3:]) != 0 {
		return fmt.Errorf("Task owner construction v3: record identity differs")
	}
	births := binary.LittleEndian.Uint64(record[TaskOwnerRecordAllocationBirthsOffsetV3:])
	releases := binary.LittleEndian.Uint64(record[TaskOwnerRecordAllocationReleasesOffsetV3:])
	queries := binary.LittleEndian.Uint64(record[TaskOwnerRecordQueryCountOffsetV3:])
	entries := binary.LittleEndian.Uint64(record[TaskOwnerRecordEntryCountOffsetV3:])
	handoffs := binary.LittleEndian.Uint64(record[TaskOwnerRecordHandoffCountOffsetV3:])
	cancels := binary.LittleEndian.Uint64(record[TaskOwnerRecordCancelCountOffsetV3:])
	if births < 2 || births > 3 || releases > births || queries > 1 || entries != queries ||
		handoffs > 1 || cancels > 1 || handoffs+cancels > 1 {
		return fmt.Errorf("Task owner construction v3: record counters differ")
	}
	if phase == TaskOwnerPhaseFrozenV3 {
		ledgerBase := binary.LittleEndian.Uint64(
			record[TaskOwnerRecordChildLedgerBaseOffsetV3:],
		)
		if ledgerBase == 0 || ledgerBase%64 != 0 ||
			binary.LittleEndian.Uint64(record[TaskOwnerRecordChildLedgerBytesOffsetV3:]) !=
				uint64(MemoryActorChildLedgerBytesV1) ||
			binary.LittleEndian.Uint64(record[TaskOwnerRecordChildTerminalMaskOffsetV3:]) !=
				MemoryActorChildRequiredMaskV1 ||
			taskOwnerDigestAtV3(
				record[:],
				TaskOwnerRecordChildLedgerDigestOffsetV3,
			) == ([32]byte{}) ||
			births != releases || handoffs+cancels != 1 ||
			(handoffs == 1 && (queries != 1 || births != 3)) ||
			(cancels == 1 && (queries != 0 || births != 2)) {
			return fmt.Errorf("Task owner construction v3: frozen child identity differs")
		}
	} else if phase <= TaskOwnerPhaseScopeFinalizingV3 {
		if binary.LittleEndian.Uint64(record[TaskOwnerRecordPayloadPointerOffsetV3:]) == 0 ||
			binary.LittleEndian.Uint64(record[TaskOwnerRecordPayloadTokenOffsetV3:]) == 0 ||
			binary.LittleEndian.Uint64(record[TaskOwnerRecordPayloadBytesOffsetV3:]) !=
				TaskOwnerPayloadAllocationBytesV3 ||
			binary.LittleEndian.Uint64(record[TaskOwnerRecordResultPointerOffsetV3:]) == 0 ||
			binary.LittleEndian.Uint64(record[TaskOwnerRecordResultTokenOffsetV3:]) == 0 ||
			binary.LittleEndian.Uint64(record[TaskOwnerRecordResultBytesOffsetV3:]) !=
				TaskOwnerResultReserveBytesV3 ||
			binary.LittleEndian.Uint64(record[TaskOwnerRecordScopeGenerationOffsetV3:]) != 1 ||
			releases != 0 {
			return fmt.Errorf("Task owner construction v3: active allocation identity differs")
		}
	}
	program := taskOwnerDigestAtV3(record[:], TaskOwnerRecordProgramDigestOffsetV3)
	wantDigest := taskOwnerRecordDigestV3(record[:TaskOwnerRecordDigestOffsetV3])
	if program == ([32]byte{}) ||
		taskOwnerDigestAtV3(record[:], TaskOwnerRecordDigestOffsetV3) != wantDigest {
		return fmt.Errorf("Task owner construction v3: record digest differs")
	}
	return nil
}

func SealTaskOwnerConstructionRecordV3(
	record *[TaskOwnerConstructionRecordBytesV3]byte,
) error {
	if record == nil {
		return fmt.Errorf("Task owner construction v3: record is absent")
	}
	binary.LittleEndian.PutUint32(record[0:4], TaskOwnerConstructionABIVersionV3)
	binary.LittleEndian.PutUint32(record[4:8], TaskOwnerConstructionRecordBytesV3)
	digest := taskOwnerRecordDigestV3(record[:TaskOwnerRecordDigestOffsetV3])
	copy(record[TaskOwnerRecordDigestOffsetV3:], digest[:])
	return ValidateTaskOwnerConstructionRecordV3(*record)
}

func ValidateTaskOwnerCensusRecordV3(
	record [TaskOwnerCensusRecordBytesV3]byte,
) error {
	if binary.LittleEndian.Uint32(record[0:4]) != TaskOwnerConstructionABIVersionV3 ||
		binary.LittleEndian.Uint32(record[4:8]) != TaskOwnerCensusRecordBytesV3 {
		return fmt.Errorf("Task owner construction v3: census header differs")
	}
	phaseWord := binary.LittleEndian.Uint64(record[TaskOwnerCensusPhaseOffsetV3:])
	phase := TaskOwnerConstructionPhaseV3(phaseWord)
	if uint64(phase) != phaseWord || phase < TaskOwnerPhaseActivatedV3 ||
		phase > TaskOwnerPhaseFrozenV3 ||
		phase == TaskOwnerPhaseRolledBackV3 || phase == TaskOwnerPhaseFailedV3 ||
		binary.LittleEndian.Uint64(record[TaskOwnerCensusLeaseEpochOffsetV3:]) == 0 {
		return fmt.Errorf("Task owner construction v3: census phase differs")
	}
	births := binary.LittleEndian.Uint64(record[TaskOwnerCensusAllocationBirthsOffsetV3:])
	releases := binary.LittleEndian.Uint64(record[TaskOwnerCensusAllocationReleasesOffsetV3:])
	live := binary.LittleEndian.Uint64(record[TaskOwnerCensusLiveAllocationsOffsetV3:])
	if releases > births || live != births-releases {
		return fmt.Errorf("Task owner construction v3: census allocation conservation differs")
	}
	if phase >= TaskOwnerPhaseDomainClosedV3 {
		executed := binary.LittleEndian.Uint64(record[TaskOwnerCensusExecutedMaskOffsetV3:])
		wantExecuted := uint64(TaskOwnerRequiredOperationMaskV3)
		if phase == TaskOwnerPhaseDomainClosedV3 {
			wantExecuted &^= 1 << (uint32(TaskOwnerLeaseConstructionReadV3) - 1)
		}
		if births < 2 || births > 3 || releases != births || live != 0 ||
			binary.LittleEndian.Uint64(record[TaskOwnerCensusLiveMappingsOffsetV3:]) != 2 ||
			binary.LittleEndian.Uint64(record[TaskOwnerCensusLiveWorkersOffsetV3:]) != 0 ||
			binary.LittleEndian.Uint64(record[TaskOwnerCensusLiveDomainsOffsetV3:]) != 0 ||
			binary.LittleEndian.Uint64(record[TaskOwnerCensusActiveTicketsOffsetV3:]) != 0 ||
			executed != wantExecuted {
			return fmt.Errorf("Task owner construction v3: terminal census differs")
		}
	}
	if phase >= TaskOwnerPhaseWorkerJoinedV3 &&
		binary.LittleEndian.Uint64(
			record[TaskOwnerCensusChildTerminalMaskOffsetV3:],
		) != MemoryActorChildRequiredMaskV1 {
		return fmt.Errorf("Task owner construction v3: child census is incomplete")
	}
	want := taskOwnerCensusDigestV3(record[:TaskOwnerCensusDigestOffsetV3])
	if taskOwnerDigestAtV3(record[:], TaskOwnerCensusDigestOffsetV3) != want {
		return fmt.Errorf("Task owner construction v3: census digest differs")
	}
	return nil
}

func SealTaskOwnerCensusRecordV3(record *[TaskOwnerCensusRecordBytesV3]byte) error {
	if record == nil {
		return fmt.Errorf("Task owner construction v3: census is absent")
	}
	binary.LittleEndian.PutUint32(record[0:4], TaskOwnerConstructionABIVersionV3)
	binary.LittleEndian.PutUint32(record[4:8], TaskOwnerCensusRecordBytesV3)
	digest := taskOwnerCensusDigestV3(record[:TaskOwnerCensusDigestOffsetV3])
	copy(record[TaskOwnerCensusDigestOffsetV3:], digest[:])
	return ValidateTaskOwnerCensusRecordV3(*record)
}

// TaskOwnerConstructionRecordV3 is a copied and sealed view of the exact
// 336-byte frozen getter payload. It carries comparison data only.
type TaskOwnerConstructionRecordV3 struct {
	wire [TaskOwnerConstructionRecordBytesV3]byte
	seal [32]byte
}

// TaskOwnerCensusRecordV3 is a copied and sealed view of the exact 128-byte
// census getter payload. It carries comparison data only.
type TaskOwnerCensusRecordV3 struct {
	wire [TaskOwnerCensusRecordBytesV3]byte
	seal [32]byte
}

// TaskOwnerChildIdentityRecordV3 is one copied provider-ledger row. The row
// retains the provider's once state, native mapping identity, and digests.
type TaskOwnerChildIdentityRecordV3 struct {
	kind MemoryActorChildKindV1
	wire [TaskOwnerChildIdentityBytesV3]byte
	seal [32]byte
}

type TaskOwnerConstructionIdentityV3 struct {
	Phase                TaskOwnerConstructionPhaseV3
	LeaseEpoch           uint64
	RuntimeHandle        uint64
	LifecycleGeneration  uint64
	MappingBase          uint64
	MappingBytes         uint64
	MappingGeneration    uint64
	TaskRow              uint64
	TaskOrdinal          uint64
	TaskGeneration       uint64
	Domain               uint64
	Authority            uint64
	WorkerLocal          uint64
	WorkerPhysical       uint64
	WorkerGeneration     uint64
	TicketArena          uint64
	Ticket               uint64
	TicketGeneration     uint64
	ActivationGeneration uint64
	PayloadPointer       uint64
	PayloadToken         uint64
	PayloadBytes         uint64
	ResultPointer        uint64
	ResultToken          uint64
	ResultBytes          uint64
	ScopeGeneration      uint64
	ChildLedgerBase      uint64
	ChildLedgerBytes     uint64
	ChildTerminalMask    uint64
	ChildLedgerDigest    [32]byte
	AllocationBirths     uint64
	AllocationReleases   uint64
	RollbackCount        uint64
	QueryCount           uint64
	EntryCount           uint64
	HandoffCount         uint64
	CancelCount          uint64
	ProgramDigest        [32]byte
}

type TaskOwnerCensusIdentityV3 struct {
	Phase              TaskOwnerConstructionPhaseV3
	AllocationBirths   uint64
	AllocationReleases uint64
	LiveAllocations    uint64
	LiveMappings       uint64
	LiveWorkers        uint64
	LiveDomains        uint64
	ActiveTickets      uint64
	LeaseEpoch         uint64
	ExecutedMask       uint64
	ChildTerminalMask  uint64
}

type TaskOwnerChildIdentityV3 struct {
	State               MemoryActorChildRowStateV1
	Domain              uint64
	Authority           uint64
	OwnerGeneration     uint64
	MappingGeneration   uint64
	Base                uint64
	Extent              uint64
	Token               uint64
	Kind                MemoryActorChildKindV1
	Rank                uint32
	EntryKind           uint32
	LayoutDigest        [32]byte
	ContentDigest       [32]byte
	LifecycleGeneration uint64
	ReceiptDigest       [32]byte
}

func ParseTaskOwnerConstructionRecordV3(
	wire []byte,
) (TaskOwnerConstructionRecordV3, error) {
	var result TaskOwnerConstructionRecordV3
	if len(wire) != TaskOwnerConstructionRecordBytesV3 {
		return result, fmt.Errorf("Task owner construction v3: record size differs")
	}
	copy(result.wire[:], wire)
	if err := ValidateTaskOwnerConstructionRecordV3(result.wire); err != nil {
		return TaskOwnerConstructionRecordV3{}, err
	}
	result.seal = taskOwnerCopiedRecordSealV3("construction", result.wire[:])
	return result, nil
}

func ParseTaskOwnerCensusRecordV3(wire []byte) (TaskOwnerCensusRecordV3, error) {
	var result TaskOwnerCensusRecordV3
	if len(wire) != TaskOwnerCensusRecordBytesV3 {
		return result, fmt.Errorf("Task owner construction v3: census size differs")
	}
	copy(result.wire[:], wire)
	if err := ValidateTaskOwnerCensusRecordV3(result.wire); err != nil {
		return TaskOwnerCensusRecordV3{}, err
	}
	result.seal = taskOwnerCopiedRecordSealV3("census", result.wire[:])
	return result, nil
}

func ParseTaskOwnerChildIdentityRecordV3(
	kind MemoryActorChildKindV1,
	wire []byte,
) (TaskOwnerChildIdentityRecordV3, error) {
	var result TaskOwnerChildIdentityRecordV3
	if len(wire) != TaskOwnerChildIdentityBytesV3 {
		return result, fmt.Errorf("Task owner construction v3: child row size differs")
	}
	copy(result.wire[:], wire)
	result.kind = kind
	if err := validateTaskOwnerChildIdentityWireV3(kind, result.wire); err != nil {
		return TaskOwnerChildIdentityRecordV3{}, err
	}
	result.seal = taskOwnerCopiedRecordSealV3("child", result.wire[:])
	return result, nil
}

func (record TaskOwnerConstructionRecordV3) validV3() bool {
	parsed, err := ParseTaskOwnerConstructionRecordV3(record.wire[:])
	return err == nil && parsed.seal == record.seal
}

func (record TaskOwnerCensusRecordV3) validV3() bool {
	parsed, err := ParseTaskOwnerCensusRecordV3(record.wire[:])
	return err == nil && parsed.seal == record.seal
}

func (record TaskOwnerChildIdentityRecordV3) validV3() bool {
	parsed, err := ParseTaskOwnerChildIdentityRecordV3(record.kind, record.wire[:])
	return err == nil && parsed.seal == record.seal
}

func (record TaskOwnerConstructionRecordV3) BytesV3() [TaskOwnerConstructionRecordBytesV3]byte {
	if !record.validV3() {
		return [TaskOwnerConstructionRecordBytesV3]byte{}
	}
	return record.wire
}

func (record TaskOwnerCensusRecordV3) BytesV3() [TaskOwnerCensusRecordBytesV3]byte {
	if !record.validV3() {
		return [TaskOwnerCensusRecordBytesV3]byte{}
	}
	return record.wire
}

func (record TaskOwnerChildIdentityRecordV3) BytesV3() [TaskOwnerChildIdentityBytesV3]byte {
	if !record.validV3() {
		return [TaskOwnerChildIdentityBytesV3]byte{}
	}
	return record.wire
}

func (record TaskOwnerConstructionRecordV3) IdentityV3() TaskOwnerConstructionIdentityV3 {
	if !record.validV3() {
		return TaskOwnerConstructionIdentityV3{}
	}
	result := TaskOwnerConstructionIdentityV3{
		Phase: TaskOwnerConstructionPhaseV3(binary.LittleEndian.Uint64(
			record.wire[TaskOwnerRecordPhaseOffsetV3:],
		)),
		LeaseEpoch: binary.LittleEndian.Uint64(record.wire[TaskOwnerRecordLeaseEpochOffsetV3:]),
		RuntimeHandle: binary.LittleEndian.Uint64(
			record.wire[TaskOwnerRecordRuntimeHandleOffsetV3:],
		),
		LifecycleGeneration: binary.LittleEndian.Uint64(
			record.wire[TaskOwnerRecordLifecycleGenerationV3:],
		),
		MappingBase: binary.LittleEndian.Uint64(record.wire[TaskOwnerRecordMappingBaseOffsetV3:]),
		MappingBytes: binary.LittleEndian.Uint64(
			record.wire[TaskOwnerRecordMappingBytesOffsetV3:],
		),
		MappingGeneration: binary.LittleEndian.Uint64(
			record.wire[TaskOwnerRecordMappingGenerationOffsetV3:],
		),
		TaskRow:     binary.LittleEndian.Uint64(record.wire[TaskOwnerRecordTaskRowOffsetV3:]),
		TaskOrdinal: binary.LittleEndian.Uint64(record.wire[TaskOwnerRecordTaskOrdinalOffsetV3:]),
		TaskGeneration: binary.LittleEndian.Uint64(
			record.wire[TaskOwnerRecordTaskGenerationOffsetV3:],
		),
		Domain:      binary.LittleEndian.Uint64(record.wire[TaskOwnerRecordDomainOffsetV3:]),
		Authority:   binary.LittleEndian.Uint64(record.wire[TaskOwnerRecordAuthorityOffsetV3:]),
		WorkerLocal: binary.LittleEndian.Uint64(record.wire[TaskOwnerRecordWorkerLocalOffsetV3:]),
		WorkerPhysical: binary.LittleEndian.Uint64(
			record.wire[TaskOwnerRecordWorkerPhysicalOffsetV3:],
		),
		WorkerGeneration: binary.LittleEndian.Uint64(
			record.wire[TaskOwnerRecordWorkerGenerationOffsetV3:],
		),
		TicketArena: binary.LittleEndian.Uint64(record.wire[TaskOwnerRecordTicketArenaOffsetV3:]),
		Ticket:      binary.LittleEndian.Uint64(record.wire[TaskOwnerRecordTicketOffsetV3:]),
		TicketGeneration: binary.LittleEndian.Uint64(
			record.wire[TaskOwnerRecordTicketGenerationOffsetV3:],
		),
		ActivationGeneration: binary.LittleEndian.Uint64(
			record.wire[TaskOwnerRecordActivationGenerationV3:],
		),
		AllocationBirths: binary.LittleEndian.Uint64(
			record.wire[TaskOwnerRecordAllocationBirthsOffsetV3:],
		),
		AllocationReleases: binary.LittleEndian.Uint64(
			record.wire[TaskOwnerRecordAllocationReleasesOffsetV3:],
		),
		RollbackCount: binary.LittleEndian.Uint64(record.wire[TaskOwnerRecordRollbackCountOffsetV3:]),
		QueryCount:    binary.LittleEndian.Uint64(record.wire[TaskOwnerRecordQueryCountOffsetV3:]),
		EntryCount:    binary.LittleEndian.Uint64(record.wire[TaskOwnerRecordEntryCountOffsetV3:]),
		HandoffCount:  binary.LittleEndian.Uint64(record.wire[TaskOwnerRecordHandoffCountOffsetV3:]),
		CancelCount:   binary.LittleEndian.Uint64(record.wire[TaskOwnerRecordCancelCountOffsetV3:]),
		ProgramDigest: taskOwnerDigestAtV3(record.wire[:], TaskOwnerRecordProgramDigestOffsetV3),
	}
	if result.Phase == TaskOwnerPhaseFrozenV3 {
		result.ChildLedgerBase = binary.LittleEndian.Uint64(
			record.wire[TaskOwnerRecordChildLedgerBaseOffsetV3:],
		)
		result.ChildLedgerBytes = binary.LittleEndian.Uint64(
			record.wire[TaskOwnerRecordChildLedgerBytesOffsetV3:],
		)
		result.ChildTerminalMask = binary.LittleEndian.Uint64(
			record.wire[TaskOwnerRecordChildTerminalMaskOffsetV3:],
		)
		result.ChildLedgerDigest = taskOwnerDigestAtV3(
			record.wire[:],
			TaskOwnerRecordChildLedgerDigestOffsetV3,
		)
	} else {
		result.PayloadPointer = binary.LittleEndian.Uint64(
			record.wire[TaskOwnerRecordPayloadPointerOffsetV3:],
		)
		result.PayloadToken = binary.LittleEndian.Uint64(
			record.wire[TaskOwnerRecordPayloadTokenOffsetV3:],
		)
		result.PayloadBytes = binary.LittleEndian.Uint64(
			record.wire[TaskOwnerRecordPayloadBytesOffsetV3:],
		)
		result.ResultPointer = binary.LittleEndian.Uint64(
			record.wire[TaskOwnerRecordResultPointerOffsetV3:],
		)
		result.ResultToken = binary.LittleEndian.Uint64(
			record.wire[TaskOwnerRecordResultTokenOffsetV3:],
		)
		result.ResultBytes = binary.LittleEndian.Uint64(
			record.wire[TaskOwnerRecordResultBytesOffsetV3:],
		)
		result.ScopeGeneration = binary.LittleEndian.Uint64(
			record.wire[TaskOwnerRecordScopeGenerationOffsetV3:],
		)
	}
	return result
}

func (record TaskOwnerCensusRecordV3) IdentityV3() TaskOwnerCensusIdentityV3 {
	if !record.validV3() {
		return TaskOwnerCensusIdentityV3{}
	}
	return TaskOwnerCensusIdentityV3{
		Phase: TaskOwnerConstructionPhaseV3(binary.LittleEndian.Uint64(
			record.wire[TaskOwnerCensusPhaseOffsetV3:],
		)),
		AllocationBirths: binary.LittleEndian.Uint64(
			record.wire[TaskOwnerCensusAllocationBirthsOffsetV3:],
		),
		AllocationReleases: binary.LittleEndian.Uint64(
			record.wire[TaskOwnerCensusAllocationReleasesOffsetV3:],
		),
		LiveAllocations: binary.LittleEndian.Uint64(
			record.wire[TaskOwnerCensusLiveAllocationsOffsetV3:],
		),
		LiveMappings: binary.LittleEndian.Uint64(
			record.wire[TaskOwnerCensusLiveMappingsOffsetV3:],
		),
		LiveWorkers: binary.LittleEndian.Uint64(record.wire[TaskOwnerCensusLiveWorkersOffsetV3:]),
		LiveDomains: binary.LittleEndian.Uint64(record.wire[TaskOwnerCensusLiveDomainsOffsetV3:]),
		ActiveTickets: binary.LittleEndian.Uint64(
			record.wire[TaskOwnerCensusActiveTicketsOffsetV3:],
		),
		LeaseEpoch: binary.LittleEndian.Uint64(record.wire[TaskOwnerCensusLeaseEpochOffsetV3:]),
		ExecutedMask: binary.LittleEndian.Uint64(
			record.wire[TaskOwnerCensusExecutedMaskOffsetV3:],
		),
		ChildTerminalMask: binary.LittleEndian.Uint64(
			record.wire[TaskOwnerCensusChildTerminalMaskOffsetV3:],
		),
	}
}

func (record TaskOwnerChildIdentityRecordV3) IdentityV3() TaskOwnerChildIdentityV3 {
	if !record.validV3() {
		return TaskOwnerChildIdentityV3{}
	}
	return taskOwnerChildIdentityFromWireV3(record.wire)
}

func taskOwnerChildIdentityFromWireV3(
	wire [TaskOwnerChildIdentityBytesV3]byte,
) TaskOwnerChildIdentityV3 {
	return TaskOwnerChildIdentityV3{
		State: MemoryActorChildRowStateV1(binary.LittleEndian.Uint64(
			wire[MemoryActorChildRowStateOffsetV1:],
		)),
		Domain:    binary.LittleEndian.Uint64(wire[MemoryActorChildRowDomainOffsetV1:]),
		Authority: binary.LittleEndian.Uint64(wire[MemoryActorChildRowAuthorityOffsetV1:]),
		OwnerGeneration: binary.LittleEndian.Uint64(
			wire[MemoryActorChildRowOwnerGenerationV1:],
		),
		MappingGeneration: binary.LittleEndian.Uint64(
			wire[MemoryActorChildRowMappingGenerationV1:],
		),
		Base:   binary.LittleEndian.Uint64(wire[MemoryActorChildRowBaseOffsetV1:]),
		Extent: binary.LittleEndian.Uint64(wire[MemoryActorChildRowExtentOffsetV1:]),
		Token:  binary.LittleEndian.Uint64(wire[MemoryActorChildRowTokenOffsetV1:]),
		Kind: MemoryActorChildKindV1(binary.LittleEndian.Uint32(
			wire[MemoryActorChildRowKindOffsetV1:],
		)),
		Rank:          binary.LittleEndian.Uint32(wire[MemoryActorChildRowRankOffsetV1:]),
		EntryKind:     binary.LittleEndian.Uint32(wire[MemoryActorChildRowEntryKindOffsetV1:]),
		LayoutDigest:  taskOwnerDigestAtV3(wire[:], MemoryActorChildRowLayoutDigestOffsetV1),
		ContentDigest: taskOwnerDigestAtV3(wire[:], MemoryActorChildRowContentDigestOffsetV1),
		LifecycleGeneration: binary.LittleEndian.Uint64(
			wire[MemoryActorChildRowLifecycleGenerationV1:],
		),
		ReceiptDigest: taskOwnerDigestAtV3(wire[:], MemoryActorChildRowReceiptDigestOffsetV1),
	}
}

func validateTaskOwnerChildIdentityWireV3(
	kind MemoryActorChildKindV1,
	wire [TaskOwnerChildIdentityBytesV3]byte,
) error {
	descriptor, ok := MemoryActorChildDescriptorForKindV1(kind)
	identity := taskOwnerChildIdentityFromWireV3(wire)
	expectedGeneration := uint64(1<<32) + uint64(kind)
	if !ok || identity.Kind != kind || identity.State < MemoryActorChildRowInitializedV1 ||
		identity.State > MemoryActorChildRowChargeReleasedV1 ||
		identity.State == MemoryActorChildRowAbortInflightV1 ||
		identity.State == MemoryActorChildRowAbortedV1 ||
		identity.State == MemoryActorChildRowPreparingV1 ||
		identity.State == MemoryActorChildRowSyscallInflightV1 ||
		identity.Domain == 0 || identity.Authority == 0 || identity.OwnerGeneration != 1 ||
		identity.MappingGeneration != expectedGeneration || identity.Base == 0 ||
		identity.Base%4_096 != 0 || identity.Extent != descriptor.Extent ||
		identity.Token != identity.MappingGeneration<<3|uint64(kind) ||
		identity.Rank != descriptor.GroupRank || identity.EntryKind != descriptor.EntryKind ||
		identity.LayoutDigest != descriptor.LayoutDigest ||
		!taskOwnerZeroV3(wire[76:80]) || !taskOwnerZeroV3(wire[184:192]) {
		return fmt.Errorf("Task owner construction v3: child %d identity differs", kind)
	}
	prepared := identity.State >= MemoryActorChildRowPreparedV1
	released := identity.State == MemoryActorChildRowChargeReleasedV1
	if prepared != (identity.ContentDigest != ([32]byte{})) ||
		prepared != (identity.LifecycleGeneration == 1) ||
		released != (identity.ReceiptDigest != ([32]byte{})) {
		return fmt.Errorf("Task owner construction v3: child %d terminal fields differ", kind)
	}
	return nil
}

// ValidateTaskOwnerTerminalJoinV3 joins both A getter records to the six exact
// provider-ledger rows. It reconstructs the complete private ledger digest.
func ValidateTaskOwnerTerminalJoinV3(
	censusWire [TaskOwnerCensusRecordBytesV3]byte,
	constructionWire [TaskOwnerConstructionRecordBytesV3]byte,
	childWires [MemoryActorChildCountV1][TaskOwnerChildIdentityBytesV3]byte,
) error {
	census, err := ParseTaskOwnerCensusRecordV3(censusWire[:])
	if err != nil {
		return err
	}
	construction, err := ParseTaskOwnerConstructionRecordV3(constructionWire[:])
	if err != nil {
		return err
	}
	censusIdentity := census.IdentityV3()
	constructionIdentity := construction.IdentityV3()
	if censusIdentity.Phase != TaskOwnerPhaseDomainClosedV3 ||
		constructionIdentity.Phase != TaskOwnerPhaseFrozenV3 ||
		censusIdentity.AllocationBirths != constructionIdentity.AllocationBirths ||
		censusIdentity.AllocationReleases != constructionIdentity.AllocationReleases ||
		censusIdentity.LiveAllocations != 0 || censusIdentity.LiveMappings != 2 ||
		censusIdentity.LiveWorkers != 0 || censusIdentity.LiveDomains != 0 ||
		censusIdentity.ActiveTickets != 0 ||
		censusIdentity.ExecutedMask != TaskOwnerRequiredOperationMaskV3&^(1<<4) ||
		censusIdentity.ChildTerminalMask != MemoryActorChildRequiredMaskV1 ||
		constructionIdentity.LeaseEpoch != censusIdentity.LeaseEpoch+1 {
		return fmt.Errorf("Task owner construction v3: frozen record join differs")
	}
	ledger := make([]byte, MemoryActorChildLedgerBytesV1)
	var first TaskOwnerChildIdentityV3
	for index := range childWires {
		kind := MemoryActorChildKindV1(index + 1)
		row, parseErr := ParseTaskOwnerChildIdentityRecordV3(kind, childWires[index][:])
		if parseErr != nil {
			return parseErr
		}
		identity := row.IdentityV3()
		if identity.State != MemoryActorChildRowChargeReleasedV1 {
			return fmt.Errorf("Task owner construction v3: child %d is not released", kind)
		}
		if index == 0 {
			first = identity
		} else if identity.Domain != first.Domain || identity.Authority != first.Authority ||
			identity.OwnerGeneration != first.OwnerGeneration {
			return fmt.Errorf("Task owner construction v3: mixed child ledgers")
		}
		for prior := 0; prior < index; prior++ {
			priorIdentity := taskOwnerChildIdentityFromWireV3(childWires[prior])
			if taskOwnerRangesOverlapV3(
				identity.Base,
				identity.Extent,
				priorIdentity.Base,
				priorIdentity.Extent,
			) {
				return fmt.Errorf("Task owner construction v3: child mappings overlap")
			}
		}
		if taskOwnerRangesOverlapV3(
			identity.Base,
			identity.Extent,
			constructionIdentity.MappingBase,
			constructionIdentity.MappingBytes,
		) {
			return fmt.Errorf("Task owner construction v3: child overlaps parent")
		}
		receipt := taskOwnerChildReceiptV3(identity)
		if sha256.Sum256(receipt[:]) != identity.ReceiptDigest {
			return fmt.Errorf("Task owner construction v3: child %d receipt differs", kind)
		}
		start := MemoryActorChildHeaderBytesV1 + index*MemoryActorChildRowBytesV1
		copy(ledger[start:start+MemoryActorChildRowBytesV1], childWires[index][:])
	}
	binary.LittleEndian.PutUint64(
		ledger[MemoryActorChildHeaderStateOffsetV1:],
		uint64(MemoryActorChildLedgerCommittedV1),
	)
	binary.LittleEndian.PutUint64(ledger[MemoryActorChildHeaderDomainOffsetV1:], first.Domain)
	binary.LittleEndian.PutUint64(ledger[MemoryActorChildHeaderAuthorityOffsetV1:], first.Authority)
	binary.LittleEndian.PutUint64(ledger[MemoryActorChildHeaderOwnerGenerationV1:], 1)
	binary.LittleEndian.PutUint64(
		ledger[MemoryActorChildHeaderNextGenerationV1:],
		uint64(1<<32)+MemoryActorChildCountV1,
	)
	binary.LittleEndian.PutUint64(
		ledger[MemoryActorChildHeaderCreatedMaskOffsetV1:],
		MemoryActorChildRequiredMaskV1,
	)
	binary.LittleEndian.PutUint64(
		ledger[MemoryActorChildHeaderInitializedMaskV1:],
		MemoryActorChildRequiredMaskV1,
	)
	binary.LittleEndian.PutUint64(ledger[MemoryActorChildHeaderRootGenerationV1:], 1)
	if sha256.Sum256(ledger) != constructionIdentity.ChildLedgerDigest {
		return fmt.Errorf("Task owner construction v3: child ledger digest differs")
	}
	return nil
}

func taskOwnerChildReceiptV3(
	identity TaskOwnerChildIdentityV3,
) [MemoryActorChildReceiptBytesV1]byte {
	var receipt [MemoryActorChildReceiptBytesV1]byte
	binary.LittleEndian.PutUint32(receipt[0:4], 1)
	binary.LittleEndian.PutUint32(receipt[4:8], MemoryActorChildReceiptBytesV1)
	binary.LittleEndian.PutUint32(receipt[8:12], identity.Rank)
	binary.LittleEndian.PutUint32(receipt[12:16], identity.EntryKind)
	binary.LittleEndian.PutUint64(receipt[16:24], identity.LifecycleGeneration)
	binary.LittleEndian.PutUint64(receipt[24:32], identity.MappingGeneration)
	binary.LittleEndian.PutUint64(receipt[32:40], identity.Base)
	binary.LittleEndian.PutUint64(receipt[40:48], identity.Extent)
	copy(receipt[48:80], identity.LayoutDigest[:])
	copy(receipt[80:112], identity.ContentDigest[:])
	binary.LittleEndian.PutUint32(receipt[124:128], 2)
	return receipt
}

func taskOwnerRangesOverlapV3(left, leftBytes, right, rightBytes uint64) bool {
	leftEnd, rightEnd := left+leftBytes, right+rightBytes
	if left == 0 || right == 0 || leftEnd < left || rightEnd < right {
		return true
	}
	return left < rightEnd && right < leftEnd
}

func taskOwnerCopiedRecordSealV3(label string, wire []byte) [32]byte {
	h := sha256.New()
	h.Write([]byte("tetra.task-owner.copied-" + label + ".v3\x00"))
	h.Write(wire)
	var result [32]byte
	copy(result[:], h.Sum(nil))
	return result
}

func taskOwnerZeroV3(values []byte) bool {
	for _, value := range values {
		if value != 0 {
			return false
		}
	}
	return true
}

func taskOwnerRecordDigestV3(body []byte) [32]byte {
	h := sha256.New()
	h.Write([]byte("tetra.task-owner.construction-record.v3\x00"))
	h.Write(body)
	var result [32]byte
	copy(result[:], h.Sum(nil))
	return result
}

func taskOwnerCensusDigestV3(body []byte) [32]byte {
	h := sha256.New()
	h.Write([]byte("tetra.task-owner.census-record.v3\x00"))
	h.Write(body)
	var result [32]byte
	copy(result[:], h.Sum(nil))
	return result
}

func taskOwnerDigestAtV3(body []byte, offset int) [32]byte {
	var result [32]byte
	if offset < 0 || offset+len(result) > len(body) {
		return result
	}
	copy(result[:], body[offset:offset+len(result)])
	return result
}
