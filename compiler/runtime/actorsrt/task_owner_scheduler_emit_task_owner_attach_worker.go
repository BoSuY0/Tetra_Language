package actorsrt

import (
	"encoding/binary"
	"fmt"
	"tetra_language/compiler/runtime/actorprogram"
	"tetra_language/compiler/runtime/runtimeabi"
)

func emitTaskOwnerAttachWorkerV3(
	e *taskOwnerNativeEmitterV3,
	failure string,
) {
	e.load(townR14, townBX, townStateKernelGlobalV3)
	e.lea(
		townR13,
		townR14,
		int32(runtimeabi.KernelRuntimeGlobalWorkerBindingArenaOffsetV1),
	)
	e.lea(
		townR12,
		townR14,
		int32(runtimeabi.KernelRuntimeGlobalWorkerLocalArenaOffsetV1),
	)
	e.zero(townR13, 0, runtimeabi.WorkerBindingBytesV1)
	e.zero(townR12, 0, runtimeabi.WorkerLocalBytesV1)
	e.store(townR12, 0, townR12)
	e.store(townR12, 8, townR14)
	e.store(townR12, 16, townR13)
	e.storeImm(townR12, 24, runtimeabi.TaskOwnerWorkerPhysicalIDV3)
	e.storeImm(townR12, 40, 0)
	e.storeImm(townR12, 64, runtimeabi.TaskOwnerWorkerGenerationV3)
	e.storeImm32(townR12, 76, runtimeabi.ExecutionKernelABIVersionV1)
	e.storeImm(townR12, 80, runtimeabi.WorkerLocalBytesV1)
	e.storeImm(townR12, 88, runtimeabi.MemoryProcessRootDomainHandleV2)
	e.storeImm(townR13, 0, uint64(runtimeabi.WorkerBindingBytesV1)<<32|
		runtimeabi.ExecutionKernelABIVersionV1)
	e.storeImm(townR13, 8, uint64(runtimeabi.TaskOwnerWorkerGenerationV3)<<32|
		uint64(runtimeabi.WorkerKindMainCPUV1))
	e.storeImm(townR13, 24, runtimeabi.TaskOwnerWorkerPhysicalIDV3)
	e.storeImm(townR13, 32, runtimeabi.TaskOwnerWorkerPhysicalIDV3)
	e.store(townR13, 56, townR12)
	e.storeImm(townR13, 64, runtimeabi.MemoryProcessRootDomainHandleV2)
	e.storeImm(townR13, 72, 1)
	taskOwnerStoreDigestV3(e, townR13, 80, runtimeabi.MemoryRuntimeV2FullProviderDigest())
	taskOwnerStoreDigestV3(
		e,
		townR13,
		112,
		runtimeabi.MemoryRuntimeMaintenanceProviderDigestV1(),
	)
	taskOwnerStoreDigestV3(
		e,
		townR13,
		144,
		runtimeabi.ExecutionKernelCombinedDigestBytesV1(),
	)
	e.imm32(townDI, runtimeabi.TaskOwnerWorkerPhysicalIDV3)
	e.imm64(townSI, runtimeabi.MemoryProcessRootDomainHandleV2)
	e.mov(townDX, townR12)
	e.xor(townCX, townCX)
	e.imm32(townR8, uint32(runtimeabi.MemoryWorkerAttachCurrentMainV2))
	taskOwnerCallCheckedV3(e, runtimeabi.MemoryRuntimeWorkerAttachV2Symbol, failure)
	e.store(townBX, townStateTLSV3, townDX)
	e.store(townBX, runtimeabi.TaskOwnerRecordWorkerLocalOffsetV3, townR12)
	e.store(townBX, townStateBindingPointerV3, townR13)
	e.store(townR13, 40, townDX)
	e.load(townAX, townDX, 8)
	e.store(townR12, 56, townAX)
	e.store(townR13, 48, townAX)
	e.load(townAX, townDX, 368)
	e.store(townR13, 176, townAX)
	e.storeImm32(townR13, 8, uint32(runtimeabi.WorkerBindingReadyV1))
	e.mov(townR15, townR12)
	taskOwnerSetFlagV3(e, townFlagWorkerAttachedV3)
}

func emitTaskOwnerLocatorV3(
	e *taskOwnerNativeEmitterV3,
	failure string,
) {
	// This unrelocated LEA is one of package A's private placement sites.
	e.emit(0x48, 0x8d, 0x3d)
	e.locatorSite = uint32(len(e.code))
	e.u32(0)
	e.mov(townR13, townDI)
	e.test(townR13)
	e.branch(failure, 0x0f, 0x84)
	e.mov(townAX, townR13)
	e.opImm(townAX, 4, actorprogram.RuntimeLocatorPageBytesV2-1)
	e.branch(failure, 0x0f, 0x85)
	e.store(townBX, townStateLocatorV3, townR13)
	e.ownRData(townSI, townRDataTemplateV3)
	e.mov(townDI, townR13)
	e.imm32(townCX, actorprogram.RuntimeLocatorPageBytesV2)
	e.emit(0xf3, 0xa4)
	e.load(townAX, townBX, runtimeabi.TaskOwnerRecordMappingBaseOffsetV3)
	e.store(townR13, 16, townAX)
	e.load(townAX, townBX, runtimeabi.TaskOwnerRecordTicketArenaOffsetV3)
	e.store(townR13, 160, townAX)
	// The P61 row check returns the locator registry pointer. Bind it to the
	// exact source object's RData so the leaf's first-instruction identity and
	// the locator identity are one address, not two equal byte copies.
	e.emit(0x48, 0x8d, 0x05)
	e.sourceRegistrySite = uint32(len(e.code))
	e.u32(0)
	e.store(townR13, 288, townAX)
	for _, field := range []struct {
		locator int32
		rdata   uint32
	}{
		{336, townRDataProviderV3},
		{384, townRDataLeafV3},
		{432, townRDataProofV3},
		{480, townRDataNoteV3},
	} {
		e.ownRData(townAX, field.rdata)
		e.store(townR13, field.locator, townAX)
	}
	taskOwnerHashDomainBodyV3(
		e,
		townRDataLocatorDomain,
		len(actorprogram.RuntimeLocatorContentDomainV2),
		townR13,
		0,
		actorprogram.RuntimeLocatorBytesV2,
		townR13,
		688,
	)
	e.mov(townDI, townR13)
	e.imm32(townSI, actorprogram.RuntimeLocatorPageBytesV2)
	e.imm32(townDX, 1)
	e.imm32(townAX, townSysMprotectV3)
	e.emit(0x0f, 0x05)
	e.test(townAX)
	e.branch(failure, 0x0f, 0x85)
	taskOwnerSetFlagV3(e, townFlagLocatorSealedV3)
}

func taskOwnerCASLiteralV3(
	e *taskOwnerNativeEmitterV3,
	base int,
	offset int32,
	from, to uint64,
	failure string,
) {
	e.imm64(townAX, from)
	e.imm64(townCX, to)
	e.lockCmpxchg(base, offset, townCX)
	e.branch(failure, 0x0f, 0x85)
}

func taskOwnerRevokeLeaseV3(e *taskOwnerNativeEmitterV3) {
	e.incMem(townBX, runtimeabi.TaskOwnerRecordLeaseEpochOffsetV3)
	e.storeImm(townBX, townStateLeaseLowV3, 0)
	e.storeImm(townBX, townStateLeaseHighV3, 0)
	e.storeImm(townBX, townStateLeaseOperationV3, 0)
	e.storeImm(townBX, townStateLeaseResumeV3, 0)
	e.storeImm(townBX, townStateLeaseNextV3, 0)
}

func emitTaskOwnerHandoffV3(e *taskOwnerNativeEmitterV3) {
	const failure = "handoff_identity"
	taskOwnerBeginEndpointV3(e)
	taskOwnerRequirePhaseV3(e, runtimeabi.TaskOwnerPhaseRunningV3, failure)
	e.load(townAX, townBX, runtimeabi.TaskOwnerRecordWorkerLocalOffsetV3)
	e.cmp(townAX, townR15)
	e.branch(failure, 0x0f, 0x85)
	e.mov(townR14, townAX)
	e.load(townR12, townBX, runtimeabi.TaskOwnerRecordTaskRowOffsetV3)
	e.load(townAX, townR14, 40)
	e.cmp(townAX, townR12)
	e.branch(failure, 0x0f, 0x85)
	e.load(townAX, townR12, 0)
	e.cmpImm(townAX, runtimeabi.TaskOwnerTaskGenerationV3)
	e.branch(failure, 0x0f, 0x85)
	e.load(townAX, townR12, 264)
	e.cmpImm(townAX, 1)
	e.branch(failure, 0x0f, 0x85)
	const running = uint64(3)<<16 | uint64(1)<<9 | uint64(ActorLifecycleRunningV1)
	const releasing = uint64(3)<<16 | uint64(1)<<9 | uint64(1)<<7 |
		uint64(ActorLifecycleTaskFinalizeReleasingV1)
	e.load(townAX, townR12, 8)
	e.imm64(townCX, running)
	e.cmp(townAX, townCX)
	e.branch(failure, 0x0f, 0x85)
	e.load(townR13, townBX, runtimeabi.TaskOwnerRecordTicketOffsetV3)
	e.test(townR13)
	e.branch(failure, 0x0f, 0x84)
	claimed := uint64(runtimeabi.TaskOwnerTicketGenerationV3)<<32 |
		uint64(runtimeabi.ActivationTicketClaimedV1)<<16 |
		uint64(runtimeabi.TicketKindActivationV1)
	e.load(townAX, townR13, 0)
	e.imm64(townCX, claimed)
	e.cmp(townAX, townCX)
	e.branch(failure, 0x0f, 0x85)
	e.load(townR10, townR12, 728)
	e.test(townR10)
	e.branch(failure, 0x0f, 0x84)
	e.load(townAX, townR10, 0)
	e.imm64(townCX, uint64(runtimeabi.TaskSourceCandidateBytesV3)<<32|
		uint64(runtimeabi.TaskSourceCandidateVersionV3))
	e.cmp(townAX, townCX)
	e.branch(failure, 0x0f, 0x85)
	e.load32(townAX, townR10, 12)
	e.test(townAX)
	e.branch(failure, 0x0f, 0x85)
	e.load(townAX, townR10, 16)
	e.cmpImm(townAX, runtimeabi.TaskOwnerTaskHandleV3)
	e.branch(failure, 0x0f, 0x85)
	e.load(townAX, townR10, 24)
	e.cmpImm(townAX, runtimeabi.TaskOwnerTaskGenerationV3)
	e.branch(failure, 0x0f, 0x85)
	for _, field := range []struct {
		offset int32
		digest [32]byte
	}{
		{32, e.program.DigestFieldV3(272)},
		{64, e.program.DigestFieldV3(304)},
	} {
		for word := 0; word < 4; word++ {
			e.load(townAX, townR10, field.offset+int32(word*8))
			e.imm64(townCX, binary.LittleEndian.Uint64(field.digest[word*8:]))
			e.cmp(townAX, townCX)
			e.branch(failure, 0x0f, 0x85)
		}
	}
	e.load(townAX, townR10, 128)
	e.test(townAX)
	e.branch(failure, 0x0f, 0x85)
	e.load32(townAX, townR10, 8)
	e.cmpImm(townAX, uint32(runtimeabi.TaskSourceCandidateSuccessV3))
	e.branch("handoff_success", 0x0f, 0x84)
	for _, outcome := range []uint32{
		runtimeabi.TaskSourceCandidateSourceFailedV3,
		runtimeabi.TaskSourceCandidateBuildFailedV3,
		runtimeabi.TaskSourceCandidateCancelledV3,
	} {
		e.cmpImm(townAX, outcome)
		e.branch("handoff_failure_candidate", 0x0f, 0x84)
	}
	e.branch(failure, 0xe9)
	e.label("handoff_failure_candidate")
	for offset := int32(96); offset <= 112; offset += 8 {
		e.load(townAX, townR10, offset)
		e.test(townAX)
		e.branch(failure, 0x0f, 0x85)
	}
	e.load(townAX, townR10, 120)
	e.test(townAX)
	e.branch(failure, 0x0f, 0x84)
	e.branch("handoff_candidate_ready", 0xe9)
	e.label("handoff_success")
	e.load(townAX, townR10, 96)
	e.test(townAX)
	e.branch(failure, 0x0f, 0x84)
	e.store(townBX, townStateSourcePointerV3, townAX)
	e.load(townAX, townR10, 112)
	e.test(townAX)
	e.branch(failure, 0x0f, 0x84)
	e.store(townBX, townStateSourceTokenV3, townAX)
	e.load(townAX, townR10, 104)
	e.test(townAX)
	e.branch(failure, 0x0f, 0x84)
	e.store(townBX, townStateSourceBytesV3, townAX)
	e.load(townAX, townR10, 120)
	e.test(townAX)
	e.branch(failure, 0x0f, 0x85)
	taskOwnerSetFlagV3(e, townFlagSourceAllocationV3)
	e.incMem(townBX, runtimeabi.TaskOwnerRecordAllocationBirthsOffsetV3)
	e.label("handoff_candidate_ready")
	taskOwnerCASLiteralV3(e, townR12, 8, running, releasing, failure)
	taskOwnerCASLiteralV3(
		e,
		townR12,
		640,
		uint64(1)<<8|uint64(ActorTaskOwnedTaskOwnedV1),
		uint64(1)<<8|uint64(ActorTaskOwnedTaskFinalizingV1),
		failure,
	)
	for offset := int32(64); offset < 160; offset += 8 {
		e.storeImm(townR13, offset, 0)
	}
	e.storeImm(townR13, 168, uint64(2)<<32)
	dormant2 := uint64(2)<<32 | uint64(runtimeabi.ActivationTicketDormantV1)<<16 |
		uint64(runtimeabi.TicketKindActivationV1)
	taskOwnerCASLiteralV3(e, townR13, 0, claimed, dormant2, failure)
	e.storeImm(townR12, 176, uint64(2)<<32|1)
	e.storeImm(townR14, 40, 0)
	taskOwnerClearFlagV3(e, townFlagTicketPublishedV3)
	e.incMem(townBX, runtimeabi.TaskOwnerRecordHandoffCountOffsetV3)
	e.storeImm(townBX, runtimeabi.TaskOwnerRecordTicketGenerationOffsetV3, 2)
	e.storeImm(townBX, runtimeabi.TaskOwnerRecordLifecycleGenerationV3, 3)
	taskOwnerRevokeLeaseV3(e)
	taskOwnerSetPhaseV3(
		e,
		runtimeabi.TaskOwnerPhaseRunningV3,
		runtimeabi.TaskOwnerPhaseHandedOffV3,
		failure,
	)
	taskOwnerHashConstructionRecordV3(e)
	e.xor(townAX, townAX)
	e.epilogue()
	e.label(failure)
	e.returnStatus(runtimeabi.TaskOwnerStatusIdentityMismatchV3)
}

func emitTaskOwnerCancelV3(e *taskOwnerNativeEmitterV3) {
	const failure = "cancel_invalid"
	// Preserve the caller's cause across the endpoint prologue.
	e.mov(townR11, townDI)
	taskOwnerBeginEndpointV3(e)
	e.test(townR11)
	e.branch(failure, 0x0f, 0x84)
	taskOwnerSetPhaseV3(
		e,
		runtimeabi.TaskOwnerPhaseActivatedV3,
		runtimeabi.TaskOwnerPhaseCancelledV3,
		failure,
	)
	e.store(townBX, townStateCancelCauseV3, townR11)
	e.load(townR12, townBX, runtimeabi.TaskOwnerRecordTaskRowOffsetV3)
	e.load(townR13, townBX, runtimeabi.TaskOwnerRecordTicketOffsetV3)
	published := uint64(1)<<32 | uint64(runtimeabi.ActivationTicketPublishedV1)<<16 |
		uint64(runtimeabi.TicketKindActivationV1)
	claimed := uint64(1)<<32 | uint64(runtimeabi.ActivationTicketClaimedV1)<<16 |
		uint64(runtimeabi.TicketKindActivationV1)
	taskOwnerCASLiteralV3(e, townR13, 0, published, claimed, "cancel_corrupt")
	for offset := int32(64); offset < 160; offset += 8 {
		e.storeImm(townR13, offset, 0)
	}
	e.storeImm(townR13, 168, uint64(2)<<32)
	dormant2 := uint64(2)<<32 | uint64(runtimeabi.ActivationTicketDormantV1)<<16 |
		uint64(runtimeabi.TicketKindActivationV1)
	taskOwnerCASLiteralV3(e, townR13, 0, claimed, dormant2, "cancel_corrupt")
	e.storeImm(townR12, 176, uint64(2)<<32|1)
	taskOwnerClearFlagV3(e, townFlagTicketPublishedV3)
	const scheduled = uint64(2)<<16 | uint64(1)<<4 | uint64(ActorLifecycleScheduledV1)
	const scheduledCancel = scheduled | uint64(1)<<6 | uint64(1)<<7
	const releasingCancel = uint64(3)<<16 | uint64(1)<<9 | uint64(1)<<6 |
		uint64(1)<<7 | uint64(ActorLifecycleTaskFinalizeReleasingV1)
	taskOwnerCASLiteralV3(e, townR12, 8, scheduled, scheduledCancel, "cancel_corrupt")
	taskOwnerCASLiteralV3(
		e,
		townR12,
		8,
		scheduledCancel,
		releasingCancel,
		"cancel_corrupt",
	)
	taskOwnerCASLiteralV3(
		e,
		townR12,
		640,
		uint64(1)<<8|uint64(ActorTaskOwnedTaskOwnedV1),
		uint64(1)<<8|uint64(ActorTaskOwnedTaskFinalizingV1),
		"cancel_corrupt",
	)
	e.incMem(townBX, runtimeabi.TaskOwnerRecordCancelCountOffsetV3)
	e.storeImm(townBX, runtimeabi.TaskOwnerRecordTicketGenerationOffsetV3, 2)
	e.storeImm(townBX, runtimeabi.TaskOwnerRecordLifecycleGenerationV3, 3)
	taskOwnerRevokeLeaseV3(e)
	taskOwnerHashConstructionRecordV3(e)
	e.xor(townAX, townAX)
	e.epilogue()
	e.label("cancel_corrupt")
	e.returnStatus(runtimeabi.TaskOwnerStatusCorruptV3)
	e.label(failure)
	e.returnStatus(runtimeabi.TaskOwnerStatusInvalidStateV3)
}

func emitTaskOwnerFinalizeV3(e *taskOwnerNativeEmitterV3) {
	const failure = "finalize_invalid"
	taskOwnerBeginEndpointV3(e)
	e.load(townAX, townBX, runtimeabi.TaskOwnerRecordPhaseOffsetV3)
	e.cmpImm(townAX, uint32(runtimeabi.TaskOwnerPhaseHandedOffV3))
	e.branch("finalize_handoff", 0x0f, 0x84)
	e.cmpImm(townAX, uint32(runtimeabi.TaskOwnerPhaseCancelledV3))
	e.branch("finalize_cancel", 0x0f, 0x84)
	e.branch(failure, 0xe9)
	e.label("finalize_handoff")
	e.xor(townR11, townR11)
	taskOwnerSetPhaseV3(
		e,
		runtimeabi.TaskOwnerPhaseHandedOffV3,
		runtimeabi.TaskOwnerPhaseScopeFinalizingV3,
		failure,
	)
	e.branch("finalize_rows", 0xe9)
	e.label("finalize_cancel")
	e.imm32(townR11, 1)
	taskOwnerSetPhaseV3(
		e,
		runtimeabi.TaskOwnerPhaseCancelledV3,
		runtimeabi.TaskOwnerPhaseScopeFinalizingV3,
		failure,
	)
	e.label("finalize_rows")
	e.load(townR12, townBX, runtimeabi.TaskOwnerRecordTaskRowOffsetV3)
	e.test(townR11)
	e.branch("finalize_cancel_rows", 0x0f, 0x85)
	const release = uint64(3)<<16 | uint64(1)<<9 | uint64(1)<<7 |
		uint64(ActorLifecycleTaskFinalizeReleasingV1)
	const ready = uint64(3)<<16 | uint64(1)<<7 |
		uint64(ActorLifecycleTaskFinalizeReadyV1)
	const finalizing = uint64(4)<<16 | uint64(1)<<9 | uint64(1)<<7 |
		uint64(ActorLifecycleTaskFinalizingV1)
	taskOwnerCASLiteralV3(e, townR12, 8, release, ready, "finalize_corrupt")
	taskOwnerCASLiteralV3(e, townR12, 8, ready, finalizing, "finalize_corrupt")
	e.branch("finalize_close", 0xe9)
	e.label("finalize_cancel_rows")
	const releaseCancel = release | uint64(1)<<6
	const readyCancel = ready | uint64(1)<<6
	const finalizingCancel = finalizing | uint64(1)<<6
	taskOwnerCASLiteralV3(
		e,
		townR12,
		8,
		releaseCancel,
		readyCancel,
		"finalize_corrupt",
	)
	taskOwnerCASLiteralV3(
		e,
		townR12,
		8,
		readyCancel,
		finalizingCancel,
		"finalize_corrupt",
	)
	e.label("finalize_close")
	e.load(townAX, townR12, 8)
	e.imm64(townCX, finalizing)
	e.cmp(townAX, townCX)
	e.branch("finalize_close_cas", 0x0f, 0x84)
	e.imm64(townCX, finalizingCancel)
	e.cmp(townAX, townCX)
	e.branch("finalize_corrupt", 0x0f, 0x85)
	e.label("finalize_close_cas")
	e.imm64(townCX, uint64(4)<<16|uint64(ActorLifecycleClosedV1))
	e.lockCmpxchg(townR12, 8, townCX)
	e.branch("finalize_corrupt", 0x0f, 0x85)
	taskOwnerCASLiteralV3(
		e,
		townR12,
		640,
		uint64(1)<<8|uint64(ActorTaskOwnedTaskFinalizingV1),
		uint64(1)<<8|uint64(ActorTaskOwnedTaskResultOwnedV1),
		"finalize_corrupt",
	)
	e.storeImm(townBX, runtimeabi.TaskOwnerRecordLifecycleGenerationV3, 4)
	taskOwnerHashConstructionRecordV3(e)
	e.xor(townAX, townAX)
	e.epilogue()
	e.label("finalize_corrupt")
	e.returnStatus(runtimeabi.TaskOwnerStatusCorruptV3)
	e.label(failure)
	e.returnStatus(runtimeabi.TaskOwnerStatusInvalidStateV3)
}

func emitTaskOwnerLeaseClaimV3(e *taskOwnerNativeEmitterV3) {
	const failure = "lease_claim_invalid"
	e.mov(townR11, townDI)
	taskOwnerBeginEndpointV3(e)
	e.cmpImm(townR11, uint32(runtimeabi.TaskOwnerLeaseScopeDrainV3))
	e.branch("lease_claim_scope", 0x0f, 0x84)
	e.cmpImm(townR11, uint32(runtimeabi.TaskOwnerLeaseWorkerJoinV3))
	e.branch("lease_claim_worker", 0x0f, 0x84)
	e.cmpImm(townR11, uint32(runtimeabi.TaskOwnerLeaseDomainCloseV3))
	e.branch("lease_claim_domain", 0x0f, 0x84)
	e.cmpImm(townR11, uint32(runtimeabi.TaskOwnerLeaseCensusReadV3))
	e.branch("lease_claim_census", 0x0f, 0x84)
	e.cmpImm(townR11, uint32(runtimeabi.TaskOwnerLeaseConstructionReadV3))
	e.branch("lease_claim_construction", 0x0f, 0x84)
	e.cmpImm(townR11, uint32(runtimeabi.TaskOwnerLeaseChildrenTerminalV3))
	e.branch("lease_claim_children", 0x0f, 0x84)
	e.branch(failure, 0xe9)
	e.label("lease_claim_scope")
	e.imm32(townR12, uint32(runtimeabi.TaskOwnerPhaseScopeFinalizingV3))
	e.imm32(townR13, uint32(runtimeabi.TaskOwnerPhaseDrainedV3))
	e.branch("lease_claim_phase", 0xe9)
	e.label("lease_claim_worker")
	e.imm32(townR12, uint32(runtimeabi.TaskOwnerPhaseDrainedV3))
	e.imm32(townR13, uint32(runtimeabi.TaskOwnerPhaseWorkerJoinedV3))
	e.branch("lease_claim_phase", 0xe9)
	e.label("lease_claim_domain")
	e.imm32(townR12, uint32(runtimeabi.TaskOwnerPhaseWorkerJoinedV3))
	e.imm32(townR13, uint32(runtimeabi.TaskOwnerPhaseDomainClosedV3))
	e.branch("lease_claim_phase", 0xe9)
	e.label("lease_claim_census")
	e.imm32(townR12, uint32(runtimeabi.TaskOwnerPhaseDomainClosedV3))
	e.imm32(townR13, uint32(runtimeabi.TaskOwnerPhaseDomainClosedV3))
	e.branch("lease_claim_phase", 0xe9)
	e.label("lease_claim_construction")
	e.imm32(townR12, uint32(runtimeabi.TaskOwnerPhaseDomainClosedV3))
	e.imm32(townR13, uint32(runtimeabi.TaskOwnerPhaseFrozenV3))
	e.branch("lease_claim_phase", 0xe9)
	e.label("lease_claim_children")
	e.imm32(townR12, uint32(runtimeabi.TaskOwnerPhaseDrainedV3))
	e.imm32(townR13, uint32(runtimeabi.TaskOwnerPhaseDrainedV3))
	e.label("lease_claim_phase")
	e.load(townAX, townBX, townStateLeaseOperationV3)
	e.test(townAX)
	e.branch(failure, 0x0f, 0x85)
	e.mov(townAX, townR12)
	e.imm32(townCX, uint32(runtimeabi.TaskOwnerPhaseLeaseIssuedV3))
	e.lockCmpxchg(townBX, runtimeabi.TaskOwnerRecordPhaseOffsetV3, townCX)
	e.branch(failure, 0x0f, 0x85)
	e.store(townBX, townStateLeaseResumeV3, townR12)
	e.store(townBX, townStateLeaseNextV3, townR13)
	e.store(townBX, townStateLeaseOperationV3, townR11)
	e.lea(townDI, townBP, townLocalHashV3)
	e.imm32(townSI, runtimeabi.TaskOwnerLeaseTokenBytesV3)
	e.xor(townDX, townDX)
	e.imm32(townAX, townSysGetrandomV3)
	e.emit(0x0f, 0x05)
	e.cmpImm(townAX, runtimeabi.TaskOwnerLeaseTokenBytesV3)
	e.branch("lease_claim_random_failure", 0x0f, 0x85)
	e.load(townDX, townBP, townLocalHashV3)
	e.load(townR8, townBP, townLocalHashV3+8)
	e.mov(townAX, townDX)
	e.or(townAX, townR8)
	e.test(townAX)
	e.branch("lease_claim_random_failure", 0x0f, 0x84)
	e.store(townBX, townStateLeaseLowV3, townDX)
	e.store(townBX, townStateLeaseHighV3, townR8)
	e.load(townR9, townBX, runtimeabi.TaskOwnerRecordLeaseEpochOffsetV3)
	e.xor(townAX, townAX)
	e.epilogue()
	e.label("lease_claim_random_failure")
	e.storeImm(townBX, townStateLeaseOperationV3, 0)
	e.storeImm(townBX, townStateLeaseResumeV3, 0)
	e.storeImm(townBX, townStateLeaseNextV3, 0)
	// R12 still holds the exact resume phase and is callee-saved across syscall.
	e.mov(townCX, townR12)
	e.imm32(townAX, uint32(runtimeabi.TaskOwnerPhaseLeaseIssuedV3))
	e.lockCmpxchg(townBX, runtimeabi.TaskOwnerRecordPhaseOffsetV3, townCX)
	e.returnStatus(runtimeabi.TaskOwnerStatusAllocationFailedV3)
	e.label(failure)
	e.returnStatus(runtimeabi.TaskOwnerStatusInvalidStateV3)
}

func emitTaskOwnerDropOneV3(
	e *taskOwnerNativeEmitterV3,
	pointerOffset, tokenOffset int32,
	prefix, failure string,
) {
	e.load(townR12, townBX, pointerOffset)
	e.test(townR12)
	e.branch(prefix+"_absent", 0x0f, 0x84)
	e.load(townR13, townBX, tokenOffset)
	e.test(townR13)
	e.branch(failure, 0x0f, 0x84)
	e.mov(townDI, townR12)
	e.mov(townSI, townR13)
	e.load(townDX, townBX, runtimeabi.TaskOwnerRecordDomainOffsetV3)
	e.load(townCX, townBX, runtimeabi.TaskOwnerRecordAuthorityOffsetV3)
	taskOwnerCallCheckedV3(e, runtimeabi.MemoryRuntimeDropBeginV2Symbol, failure)
	e.mov(townDI, townR12)
	e.mov(townSI, townR13)
	e.load(townDX, townBX, runtimeabi.TaskOwnerRecordDomainOffsetV3)
	e.load(townCX, townBX, runtimeabi.TaskOwnerRecordAuthorityOffsetV3)
	taskOwnerCallCheckedV3(e, runtimeabi.MemoryRuntimeDropFinishV2Symbol, failure)
	e.storeImm(townBX, pointerOffset, 0)
	e.storeImm(townBX, tokenOffset, 0)
	e.incMem(townBX, runtimeabi.TaskOwnerRecordAllocationReleasesOffsetV3)
	e.label(prefix + "_absent")
}

func emitTaskOwnerScopeDrainV3(e *taskOwnerNativeEmitterV3) {
	const failure = "scope_drain_failure"
	taskOwnerBeginEndpointV3(e)
	taskOwnerValidateLeaseV3(e, runtimeabi.TaskOwnerLeaseScopeDrainV3, failure)
	e.load(townR15, townBX, runtimeabi.TaskOwnerRecordWorkerLocalOffsetV3)
	emitTaskOwnerDropOneV3(
		e,
		townStateSourcePointerV3,
		townStateSourceTokenV3,
		"scope_source",
		failure,
	)
	taskOwnerClearFlagV3(e, townFlagSourceAllocationV3)
	emitTaskOwnerDropOneV3(
		e,
		runtimeabi.TaskOwnerRecordPayloadPointerOffsetV3,
		runtimeabi.TaskOwnerRecordPayloadTokenOffsetV3,
		"scope_payload",
		failure,
	)
	emitTaskOwnerDropOneV3(
		e,
		runtimeabi.TaskOwnerRecordResultPointerOffsetV3,
		runtimeabi.TaskOwnerRecordResultTokenOffsetV3,
		"scope_result",
		failure,
	)
	// The drained scope no longer needs either precharge descriptor. Reuse the
	// closed 160..215 range for the child terminal mask and frozen ledger digest.
	e.zero(
		townBX,
		runtimeabi.TaskOwnerRecordPayloadPointerOffsetV3,
		runtimeabi.TaskOwnerRecordAllocationBirthsOffsetV3-
			runtimeabi.TaskOwnerRecordPayloadPointerOffsetV3,
	)
	e.load(townR12, townBX, runtimeabi.TaskOwnerRecordTaskRowOffsetV3)
	for offset := int32(688); offset < 768; offset += 8 {
		e.storeImm(townR12, offset, 0)
	}
	// The source leaf authenticates the zero-based physical slot. Terminal
	// Memory closure authenticates the public one-based Task domain handle.
	e.storeImm(townR12, 656, runtimeabi.TaskOwnerTaskHandleV3)
	e.storeImm(townR12, 360, uint64(1)<<8|uint64(TaskResultConsumedV1))
	taskOwnerCASLiteralV3(
		e,
		townR12,
		640,
		uint64(1)<<8|uint64(ActorTaskOwnedTaskResultOwnedV1),
		uint64(1)<<8|uint64(ActorTaskOwnedDroppingV1),
		failure,
	)
	taskOwnerCASLiteralV3(
		e,
		townR12,
		640,
		uint64(1)<<8|uint64(ActorTaskOwnedDroppingV1),
		uint64(1)<<8|uint64(ActorTaskOwnedDomainCloseRequestedV1),
		failure,
	)
	taskOwnerMarkOperationV3(e, runtimeabi.TaskOwnerLeaseScopeDrainV3, failure)
	taskOwnerHashConstructionRecordV3(e)
	e.xor(townAX, townAX)
	e.epilogue()
	e.label(failure)
	e.returnStatus(runtimeabi.TaskOwnerStatusInvalidStateV3)
}

func emitTaskOwnerWorkerJoinV3(e *taskOwnerNativeEmitterV3) {
	const failure = "worker_join_failure"
	taskOwnerBeginEndpointV3(e)
	taskOwnerValidateLeaseV3(e, runtimeabi.TaskOwnerLeaseWorkerJoinV3, failure)
	e.load(townAX, townBX, townStateExecutedMaskV3)
	e.andImm(townAX, 1<<(uint32(runtimeabi.TaskOwnerLeaseChildrenTerminalV3)-1))
	e.cmpImm(townAX, 1<<(uint32(runtimeabi.TaskOwnerLeaseChildrenTerminalV3)-1))
	e.branch(failure, 0x0f, 0x85)
	e.load(townR15, townBX, runtimeabi.TaskOwnerRecordWorkerLocalOffsetV3)
	e.load(townDI, townBX, townStateTLSV3)
	e.test(townDI)
	e.branch(failure, 0x0f, 0x84)
	e.imm32(townSI, uint32(runtimeabi.MemoryWorkerDetachCurrentV2))
	taskOwnerCallCheckedV3(e, runtimeabi.MemoryRuntimeWorkerDetachV2Symbol, failure)
	e.load(townR12, townBX, townStateSchedulerStackV3)
	e.test(townR12)
	e.branch(failure, 0x0f, 0x84)
	taskOwnerMunmapV3(e, townR12, runtimeabi.TaskOwnerSchedulerStackBytesV3, failure)
	e.load(townR13, townBX, runtimeabi.TaskOwnerRecordTaskRowOffsetV3)
	e.storeImm(townR13, 24, 0)
	e.storeImm(townR13, 32, 0)
	e.storeImm(townBX, townStateSchedulerStackV3, 0)
	e.storeImm(townBX, townStateTLSV3, 0)
	taskOwnerClearFlagV3(e, townFlagWorkerAttachedV3|townFlagStackMappedV3)
	taskOwnerMarkOperationV3(e, runtimeabi.TaskOwnerLeaseWorkerJoinV3, failure)
	taskOwnerHashConstructionRecordV3(e)
	e.xor(townAX, townAX)
	e.epilogue()
	e.label(failure)
	e.returnStatus(runtimeabi.TaskOwnerStatusInvalidStateV3)
}

func emitTaskOwnerDomainCloseV3(e *taskOwnerNativeEmitterV3) {
	const failure = "domain_close_failure"
	taskOwnerBeginEndpointV3(e)
	taskOwnerValidateLeaseV3(e, runtimeabi.TaskOwnerLeaseDomainCloseV3, failure)
	e.load(townR12, townBX, runtimeabi.TaskOwnerRecordTaskRowOffsetV3)
	taskOwnerCASLiteralV3(
		e,
		townR12,
		640,
		uint64(1)<<8|uint64(ActorTaskOwnedDomainCloseRequestedV1),
		uint64(1)<<8|uint64(ActorTaskOwnedDomainCloseClaimedV1),
		failure,
	)
	// Memory authenticates the domain-prefixed terminal union. Control and the
	// digest field are zero in the preimage, then the claimed control is restored.
	e.storeImm(townR12, 640, 0)
	for offset := int32(864); offset < 896; offset += 8 {
		e.storeImm(townR12, offset, 0)
	}
	taskOwnerHashDomainBodyV3(
		e,
		townRDataOwnedDomain,
		len(taskOwnerOwnedDomainV3),
		townR12,
		640,
		256,
		townR12,
		864,
	)
	e.storeImm(townR12, 640, uint64(1)<<8|uint64(ActorTaskOwnedDomainCloseClaimedV1))
	e.load(townDI, townBX, runtimeabi.TaskOwnerRecordDomainOffsetV3)
	e.load(townSI, townBX, runtimeabi.TaskOwnerRecordAuthorityOffsetV3)
	e.imm32(townDX, uint32(runtimeabi.MemoryDomainOwnerTaskV2))
	e.imm64(townCX, runtimeabi.TaskOwnerTaskHandleV3)
	e.imm64(townR8, runtimeabi.TaskOwnerTaskGenerationV3)
	taskOwnerCallCheckedV3(e, runtimeabi.MemoryRuntimeDomainCloseV2Symbol, failure)
	e.storeImm(townR12, 464, 0)
	e.storeImm(townR12, 472, 0)
	taskOwnerClearFlagV3(e, townFlagTaskDomainOpenV3)
	taskOwnerMarkOperationV3(e, runtimeabi.TaskOwnerLeaseDomainCloseV3, failure)
	taskOwnerHashConstructionRecordV3(e)
	e.xor(townAX, townAX)
	e.epilogue()
	e.label(failure)
	e.returnStatus(runtimeabi.TaskOwnerStatusInvalidStateV3)
}

func emitTaskOwnerCensusGetV3(e *taskOwnerNativeEmitterV3) {
	const failure = "census_get_failure"
	taskOwnerBeginEndpointV3(e)
	e.mov(townR12, townCX)
	taskOwnerValidateLeaseV3(e, runtimeabi.TaskOwnerLeaseCensusReadV3, failure)
	e.test(townR12)
	e.branch(failure, 0x0f, 0x84)
	e.mov(townAX, townR12)
	e.opImm(townAX, 4, 7)
	e.branch(failure, 0x0f, 0x85)
	taskOwnerMarkOperationV3(e, runtimeabi.TaskOwnerLeaseCensusReadV3, failure)
	e.zero(townR12, 0, runtimeabi.TaskOwnerCensusRecordBytesV3)
	e.storeImm(townR12, 0, uint64(runtimeabi.TaskOwnerCensusRecordBytesV3)<<32|
		uint64(runtimeabi.TaskOwnerConstructionABIVersionV3))
	e.load(townAX, townBX, townStateLeaseResumeV3)
	e.store(townR12, runtimeabi.TaskOwnerCensusPhaseOffsetV3, townAX)
	e.load(townAX, townBX, runtimeabi.TaskOwnerRecordAllocationBirthsOffsetV3)
	e.store(townR12, runtimeabi.TaskOwnerCensusAllocationBirthsOffsetV3, townAX)
	e.load(townCX, townBX, runtimeabi.TaskOwnerRecordAllocationReleasesOffsetV3)
	e.store(townR12, runtimeabi.TaskOwnerCensusAllocationReleasesOffsetV3, townCX)
	e.rr(0x29, true, townAX, townCX)
	e.store(townR12, runtimeabi.TaskOwnerCensusLiveAllocationsOffsetV3, townAX)
	e.storeImm(townR12, runtimeabi.TaskOwnerCensusLiveMappingsOffsetV3, 2)
	e.storeImm(townR12, runtimeabi.TaskOwnerCensusLiveWorkersOffsetV3, 0)
	e.storeImm(townR12, runtimeabi.TaskOwnerCensusLiveDomainsOffsetV3, 0)
	e.storeImm(townR12, runtimeabi.TaskOwnerCensusActiveTicketsOffsetV3, 0)
	e.load(townAX, townBX, runtimeabi.TaskOwnerRecordLeaseEpochOffsetV3)
	e.store(townR12, runtimeabi.TaskOwnerCensusLeaseEpochOffsetV3, townAX)
	e.load(townAX, townBX, townStateExecutedMaskV3)
	e.store(townR12, runtimeabi.TaskOwnerCensusExecutedMaskOffsetV3, townAX)
	e.load(townAX, townBX, townStateChildTerminalMaskV3)
	e.store(townR12, runtimeabi.TaskOwnerCensusChildTerminalMaskOffsetV3, townAX)
	taskOwnerHashDomainBodyV3(
		e,
		townRDataCensusDomain,
		len(taskOwnerCensusDomainV3),
		townR12,
		0,
		runtimeabi.TaskOwnerCensusDigestOffsetV3,
		townR12,
		runtimeabi.TaskOwnerCensusDigestOffsetV3,
	)
	e.xor(townAX, townAX)
	e.epilogue()
	e.label(failure)
	e.returnStatus(runtimeabi.TaskOwnerStatusInvalidArgumentV3)
}

func emitTaskOwnerConstructionGetV3(e *taskOwnerNativeEmitterV3) {
	const failure = "construction_get_failure"
	taskOwnerBeginEndpointV3(e)
	e.mov(townR12, townCX)
	taskOwnerValidateLeaseV3(e, runtimeabi.TaskOwnerLeaseConstructionReadV3, failure)
	e.test(townR12)
	e.branch(failure, 0x0f, 0x84)
	e.mov(townAX, townR12)
	e.opImm(townAX, 4, 7)
	e.branch(failure, 0x0f, 0x85)
	taskOwnerMarkOperationV3(e, runtimeabi.TaskOwnerLeaseConstructionReadV3, failure)
	e.mov(townDI, townR12)
	e.mov(townSI, townBX)
	e.imm32(townCX, runtimeabi.TaskOwnerConstructionRecordBytesV3)
	e.emit(0xf3, 0xa4)
	e.storeImm(townR12, runtimeabi.TaskOwnerRecordPhaseOffsetV3,
		uint64(runtimeabi.TaskOwnerPhaseFrozenV3))
	taskOwnerHashDomainBodyV3(
		e,
		townRDataRecordDomain,
		len(taskOwnerRecordDomainV3),
		townR12,
		0,
		runtimeabi.TaskOwnerRecordDigestOffsetV3,
		townR12,
		runtimeabi.TaskOwnerRecordDigestOffsetV3,
	)
	e.xor(townAX, townAX)
	e.epilogue()
	e.label(failure)
	e.returnStatus(runtimeabi.TaskOwnerStatusInvalidArgumentV3)
}

func taskOwnerChildRowV3(
	e *taskOwnerNativeEmitterV3,
	kind, ledger, row int,
	failure string,
) {
	e.cmpImm(kind, 1)
	e.branch(failure, 0x0f, 0x82)
	e.cmpImm(kind, uint32(runtimeabi.TaskOwnerChildCountV3))
	e.branch(failure, 0x0f, 0x87)
	e.namedData(ledger, runtimeabi.TaskOwnerChildLedgerV3Symbol)
	e.load(townAX, ledger, runtimeabi.MemoryActorChildHeaderStateOffsetV1)
	e.cmpImm(townAX, uint32(runtimeabi.MemoryActorChildLedgerCommittedV1))
	e.branch(failure, 0x0f, 0x85)
	for _, field := range []struct {
		ledger int32
		state  int32
	}{
		{runtimeabi.MemoryActorChildHeaderDomainOffsetV1, townStateRuntimePairV3},
		{runtimeabi.MemoryActorChildHeaderAuthorityOffsetV1, townStateRuntimeAuthorityV3},
	} {
		e.load(townAX, ledger, field.ledger)
		e.load(townCX, townBX, field.state)
		e.cmp(townAX, townCX)
		e.branch(failure, 0x0f, 0x85)
	}
	e.load(townAX, ledger, runtimeabi.MemoryActorChildHeaderOwnerGenerationV1)
	e.cmpImm(townAX, 1)
	e.branch(failure, 0x0f, 0x85)
	for _, offset := range []int32{
		runtimeabi.MemoryActorChildHeaderCreatedMaskOffsetV1,
		runtimeabi.MemoryActorChildHeaderInitializedMaskV1,
	} {
		e.load(townAX, ledger, offset)
		e.cmpImm(townAX, runtimeabi.MemoryActorChildRequiredMaskV1)
		e.branch(failure, 0x0f, 0x85)
	}
	e.mov(row, kind)
	e.opImm(row, 5, 1)
	e.imul(row, row, runtimeabi.MemoryActorChildRowBytesV1)
	e.opImm(row, 0, runtimeabi.MemoryActorChildHeaderBytesV1)
	e.rr(0x01, true, row, ledger)
	e.load32(townAX, row, runtimeabi.MemoryActorChildRowKindOffsetV1)
	e.cmp(townAX, kind)
	e.branch(failure, 0x0f, 0x85)
	for _, field := range []struct {
		row   int32
		state int32
	}{
		{runtimeabi.MemoryActorChildRowDomainOffsetV1, townStateRuntimePairV3},
		{runtimeabi.MemoryActorChildRowAuthorityOffsetV1, townStateRuntimeAuthorityV3},
	} {
		e.load(townAX, row, field.row)
		e.load(townCX, townBX, field.state)
		e.cmp(townAX, townCX)
		e.branch(failure, 0x0f, 0x85)
	}
	e.load(townAX, row, runtimeabi.MemoryActorChildRowOwnerGenerationV1)
	e.cmpImm(townAX, 1)
	e.branch(failure, 0x0f, 0x85)
}

func taskOwnerRequireOutputV3(
	e *taskOwnerNativeEmitterV3,
	pointer, ledger int,
	bytes uint32,
	prefix, failure string,
) {
	e.test(pointer)
	e.branch(failure, 0x0f, 0x84)
	e.mov(townR10, pointer)
	e.andImm(townR10, 7)
	e.branch(failure, 0x0f, 0x85)
	e.mov(townR11, pointer)
	e.opImm(townR11, 0, int32(bytes))
	e.branch(failure, 0x0f, 0x82)
	e.mov(townAX, townBX)
	e.opImm(townAX, 0, runtimeabi.TaskOwnerNativeStateBytesV3)
	e.cmp(pointer, townAX)
	e.branch(prefix+"_state_disjoint", 0x0f, 0x83)
	e.cmp(townR11, townBX)
	e.branch(prefix+"_state_disjoint", 0x0f, 0x86)
	e.branch(failure, 0xe9)
	e.label(prefix + "_state_disjoint")
	e.mov(townAX, ledger)
	e.opImm(townAX, 0, runtimeabi.MemoryActorChildLedgerBytesV1)
	e.cmp(pointer, townAX)
	e.branch(prefix+"_ledger_disjoint", 0x0f, 0x83)
	e.cmp(townR11, ledger)
	e.branch(prefix+"_ledger_disjoint", 0x0f, 0x86)
	e.branch(failure, 0xe9)
	e.label(prefix + "_ledger_disjoint")
	for index := int32(0); index < int32(runtimeabi.TaskOwnerChildCountV3); index++ {
		row := runtimeabi.MemoryActorChildHeaderBytesV1 +
			index*runtimeabi.MemoryActorChildRowBytesV1
		e.load(townAX, ledger, row+runtimeabi.MemoryActorChildRowBaseOffsetV1)
		e.load(townCX, ledger, row+runtimeabi.MemoryActorChildRowExtentOffsetV1)
		e.rr(0x01, true, townCX, townAX)
		label := fmt.Sprintf("%s_child_%d_disjoint", prefix, index+1)
		e.cmp(pointer, townCX)
		e.branch(label, 0x0f, 0x83)
		e.cmp(townR11, townAX)
		e.branch(label, 0x0f, 0x86)
		e.branch(failure, 0xe9)
		e.label(label)
	}
}

func emitTaskOwnerChildIdentityGetV3(e *taskOwnerNativeEmitterV3) {
	const failure = "child_identity_failure"
	taskOwnerBeginEndpointV3(e)
	e.mov(townR12, townCX)
	e.mov(townR13, townR8)
	taskOwnerValidateLeaseV3(e, runtimeabi.TaskOwnerLeaseChildrenTerminalV3, failure)
	taskOwnerChildRowV3(e, townR12, townR14, townR15, failure)
	taskOwnerRequireOutputV3(
		e,
		townR13,
		townR14,
		runtimeabi.TaskOwnerChildIdentityBytesV3,
		"child_identity",
		failure,
	)
	e.copy(townR13, 0, townR15, 0, runtimeabi.TaskOwnerChildIdentityBytesV3)
	e.xor(townAX, townAX)
	e.epilogue()
	e.label(failure)
	e.returnStatus(runtimeabi.TaskOwnerStatusInvalidArgumentV3)
}

func emitTaskOwnerChildPrepareV3(e *taskOwnerNativeEmitterV3) {
	const failure = "child_prepare_failure"
	taskOwnerBeginEndpointV3(e)
	e.mov(townR12, townCX)
	taskOwnerValidateLeaseV3(e, runtimeabi.TaskOwnerLeaseChildrenTerminalV3, failure)
	taskOwnerChildRowV3(e, townR12, townR14, townR15, failure)
	e.load(townAX, townR15, runtimeabi.MemoryActorChildRowStateOffsetV1)
	e.cmpImm(townAX, uint32(runtimeabi.MemoryActorChildRowInitializedV1))
	e.branch(failure, 0x0f, 0x85)
	e.zero(townBP, townLocalOutV3, runtimeabi.MemoryActorChildTupleBytesV1)
	for _, field := range []struct{ tuple, row int32 }{
		{runtimeabi.MemoryActorChildOutBaseOffsetV1, runtimeabi.MemoryActorChildRowBaseOffsetV1},
		{runtimeabi.MemoryActorChildOutExtentOffsetV1, runtimeabi.MemoryActorChildRowExtentOffsetV1},
		{runtimeabi.MemoryActorChildOutMappingGenerationV1,
			runtimeabi.MemoryActorChildRowMappingGenerationV1},
		{runtimeabi.MemoryActorChildOutTokenOffsetV1, runtimeabi.MemoryActorChildRowTokenOffsetV1},
		{runtimeabi.MemoryActorChildOutDomainOffsetV1, runtimeabi.MemoryActorChildRowDomainOffsetV1},
		{runtimeabi.MemoryActorChildOutAuthorityOffsetV1,
			runtimeabi.MemoryActorChildRowAuthorityOffsetV1},
	} {
		e.load(townAX, townR15, field.row)
		e.store(townBP, townLocalOutV3+field.tuple, townAX)
	}
	for _, field := range []struct{ tuple, row int32 }{
		{runtimeabi.MemoryActorChildOutKindOffsetV1, runtimeabi.MemoryActorChildRowKindOffsetV1},
		{runtimeabi.MemoryActorChildOutRankOffsetV1, runtimeabi.MemoryActorChildRowRankOffsetV1},
		{runtimeabi.MemoryActorChildOutEntryKindOffsetV1,
			runtimeabi.MemoryActorChildRowEntryKindOffsetV1},
	} {
		e.load32(townAX, townR15, field.row)
		e.store32(townBP, townLocalOutV3+field.tuple, townAX)
	}
	e.load(townDI, townR15, runtimeabi.MemoryActorChildRowBaseOffsetV1)
	e.load(townSI, townR15, runtimeabi.MemoryActorChildRowExtentOffsetV1)
	e.lea(townDX, townBP, townLocalHashV3)
	e.call("sha")
	e.load(townDI, townR15, runtimeabi.MemoryActorChildRowTokenOffsetV1)
	e.lea(townSI, townBP, townLocalOutV3)
	e.load(townDX, townR14, runtimeabi.MemoryActorChildHeaderRootGenerationV1)
	e.lea(townCX, townBP, townLocalHashV3)
	e.externalCall(runtimeabi.MemoryActorChildPrepareV1Symbol)
	e.epilogue()
	e.label(failure)
	e.returnStatus(runtimeabi.TaskOwnerStatusInvalidStateV3)
}

func emitTaskOwnerChildDigestGetV3(e *taskOwnerNativeEmitterV3) {
	const failure = "child_digest_failure"
	taskOwnerBeginEndpointV3(e)
	e.mov(townR12, townCX)
	e.mov(townR13, townR8)
	taskOwnerValidateLeaseV3(e, runtimeabi.TaskOwnerLeaseChildrenTerminalV3, failure)
	taskOwnerChildRowV3(e, townR12, townR14, townR15, failure)
	e.load(townAX, townR15, runtimeabi.MemoryActorChildRowStateOffsetV1)
	for _, state := range []runtimeabi.MemoryActorChildRowStateV1{
		runtimeabi.MemoryActorChildRowPreparedV1,
		runtimeabi.MemoryActorChildRowUnmappedChargedV1,
		runtimeabi.MemoryActorChildRowChargeReleasedV1,
	} {
		e.cmpImm(townAX, uint32(state))
		e.branch("child_digest_state_ok", 0x0f, 0x84)
	}
	e.branch(failure, 0xe9)
	e.label("child_digest_state_ok")
	taskOwnerRequireOutputV3(e, townR13, townR14, 32, "child_digest", failure)
	e.copy(
		townR13,
		0,
		townR15,
		runtimeabi.MemoryActorChildRowContentDigestOffsetV1,
		32,
	)
	e.xor(townAX, townAX)
	e.epilogue()
	e.label(failure)
	e.returnStatus(runtimeabi.TaskOwnerStatusInvalidArgumentV3)
}

func emitTaskOwnerChildUnmapOnceV3(e *taskOwnerNativeEmitterV3) {
	const failure = "child_unmap_failure"
	taskOwnerBeginEndpointV3(e)
	e.mov(townR12, townCX)
	taskOwnerValidateLeaseV3(e, runtimeabi.TaskOwnerLeaseChildrenTerminalV3, failure)
	taskOwnerChildRowV3(e, townR12, townR14, townR15, failure)
	e.load(townAX, townR15, runtimeabi.MemoryActorChildRowStateOffsetV1)
	e.cmpImm(townAX, uint32(runtimeabi.MemoryActorChildRowPreparedV1))
	e.branch(failure, 0x0f, 0x85)
	e.load(townDI, townR15, runtimeabi.MemoryActorChildRowTokenOffsetV1)
	e.externalCall(runtimeabi.MemoryActorChildUnmapOnceV1Symbol)
	e.epilogue()
	e.label(failure)
	e.returnStatus(runtimeabi.TaskOwnerStatusInvalidStateV3)
}

func emitTaskOwnerChildReleaseV3(e *taskOwnerNativeEmitterV3) {
	const failure = "child_release_failure"
	taskOwnerBeginEndpointV3(e)
	e.mov(townR12, townCX)
	e.mov(townR13, townR8)
	e.mov(townR10, townR9)
	taskOwnerValidateLeaseV3(e, runtimeabi.TaskOwnerLeaseChildrenTerminalV3, failure)
	taskOwnerChildRowV3(e, townR12, townR14, townR15, failure)
	e.load(townAX, townR15, runtimeabi.MemoryActorChildRowStateOffsetV1)
	e.cmpImm(townAX, uint32(runtimeabi.MemoryActorChildRowUnmappedChargedV1))
	e.branch(failure, 0x0f, 0x85)
	e.test(townR13)
	e.branch(failure, 0x0f, 0x84)
	e.test(townR10)
	e.branch(failure, 0x0f, 0x84)
	e.load(townDI, townR15, runtimeabi.MemoryActorChildRowTokenOffsetV1)
	e.mov(townSI, townR13)
	e.mov(townDX, townR10)
	e.externalCall(runtimeabi.MemoryActorChildReleaseChargeV1Symbol)
	e.test(townAX)
	e.branch("child_release_return", 0x0f, 0x85)
	e.imm64(townAX, 1)
	e.mov(townCX, townR12)
	e.opImm(townCX, 5, 1)
	e.emit(0x48, 0xd3, 0xe0)
	e.load(townCX, townBX, townStateChildTerminalMaskV3)
	e.or(townCX, townAX)
	e.store(townBX, townStateChildTerminalMaskV3, townCX)
	e.xor(townAX, townAX)
	e.label("child_release_return")
	e.epilogue()
	e.label(failure)
	e.returnStatus(runtimeabi.TaskOwnerStatusInvalidStateV3)
}

func emitTaskOwnerChildrenFreezeV3(e *taskOwnerNativeEmitterV3) {
	const failure = "children_freeze_failure"
	taskOwnerBeginEndpointV3(e)
	taskOwnerValidateLeaseV3(e, runtimeabi.TaskOwnerLeaseChildrenTerminalV3, failure)
	e.load(townAX, townBX, townStateChildTerminalMaskV3)
	e.cmpImm(townAX, runtimeabi.MemoryActorChildRequiredMaskV1)
	e.branch(failure, 0x0f, 0x85)
	e.namedData(townR14, runtimeabi.TaskOwnerChildLedgerV3Symbol)
	e.load(townAX, townR14, runtimeabi.MemoryActorChildHeaderStateOffsetV1)
	e.cmpImm(townAX, uint32(runtimeabi.MemoryActorChildLedgerCommittedV1))
	e.branch(failure, 0x0f, 0x85)
	for index := int32(0); index < int32(runtimeabi.TaskOwnerChildCountV3); index++ {
		row := runtimeabi.MemoryActorChildHeaderBytesV1 +
			index*runtimeabi.MemoryActorChildRowBytesV1
		e.load(townAX, townR14, row+runtimeabi.MemoryActorChildRowStateOffsetV1)
		e.cmpImm(townAX, uint32(runtimeabi.MemoryActorChildRowChargeReleasedV1))
		e.branch(failure, 0x0f, 0x85)
	}
	e.store(townBX, runtimeabi.TaskOwnerRecordChildLedgerBaseOffsetV3, townR14)
	e.storeImm(
		townBX,
		runtimeabi.TaskOwnerRecordChildLedgerBytesOffsetV3,
		runtimeabi.MemoryActorChildLedgerBytesV1,
	)
	e.mov(townDI, townR14)
	e.imm32(townSI, runtimeabi.MemoryActorChildLedgerBytesV1)
	e.lea(townDX, townBX, townStateChildLedgerDigestV3)
	e.call("sha")
	taskOwnerSetFlagV3(e, townFlagChildrenFrozenV3)
	taskOwnerMarkOperationV3(e, runtimeabi.TaskOwnerLeaseChildrenTerminalV3, failure)
	taskOwnerHashConstructionRecordV3(e)
	e.xor(townAX, townAX)
	e.epilogue()
	e.label(failure)
	e.returnStatus(runtimeabi.TaskOwnerStatusInvalidStateV3)
}

func emitTaskOwnerLeaseReleaseV3(e *taskOwnerNativeEmitterV3) {
	const failure = "lease_release_stale"
	taskOwnerBeginEndpointV3(e)
	taskOwnerRequirePhaseV3(e, runtimeabi.TaskOwnerPhaseLeaseIssuedV3, failure)
	e.load(townAX, townBX, townStateLeaseLowV3)
	e.cmp(townAX, townDI)
	e.branch(failure, 0x0f, 0x85)
	e.load(townAX, townBX, townStateLeaseHighV3)
	e.cmp(townAX, townSI)
	e.branch(failure, 0x0f, 0x85)
	e.load(townAX, townBX, runtimeabi.TaskOwnerRecordLeaseEpochOffsetV3)
	e.cmp(townAX, townDX)
	e.branch(failure, 0x0f, 0x85)
	e.load(townR11, townBX, townStateLeaseOperationV3)
	e.test(townR11)
	e.branch(failure, 0x0f, 0x84)
	e.load(townR12, townBX, townStateLeaseResumeV3)
	e.load(townR13, townBX, townStateLeaseNextV3)
	e.mov(townCX, townR11)
	e.opImm(townCX, 5, 1)
	e.imm32(townAX, 1)
	// shl rax,cl
	e.emit(0x48, 0xd3, 0xe0)
	e.load(townCX, townBX, townStateExecutedMaskV3)
	e.rr(0x21, true, townCX, townAX)
	e.test(townCX)
	e.branch("lease_release_target", 0x0f, 0x85)
	e.mov(townR13, townR12)
	e.label("lease_release_target")
	e.imm32(townAX, uint32(runtimeabi.TaskOwnerPhaseLeaseIssuedV3))
	e.mov(townCX, townR13)
	e.lockCmpxchg(townBX, runtimeabi.TaskOwnerRecordPhaseOffsetV3, townCX)
	e.branch(failure, 0x0f, 0x85)
	taskOwnerRevokeLeaseV3(e)
	taskOwnerHashConstructionRecordV3(e)
	e.xor(townAX, townAX)
	e.epilogue()
	e.label(failure)
	e.returnStatus(runtimeabi.TaskOwnerStatusStaleLeaseV3)
}
