package memrt

import (
	"tetra_language/compiler/internal/format/tobj"
	"tetra_language/compiler/internal/runtimeabi"
)

// linuxX64MemorySealCoordinatorSymbol is the hidden standalone post-root
// coordinator of tetra.memrt.lifecycle-binding.v1 (`post_root`): called
// exactly once by the retained main thread after `__tetra_memory_shutdown_v2`
// returned OK at ROOT_GONE_COORDINATOR1. SysV, no arguments, rax = packed
// MemrtStatusV2. It drives ROOT_GONE -> EXTERNAL_TEARDOWN -> EVIDENCE ->
// SEALED and seals the control page; the standalone profile has an explicit
// DISABLED control-seal sink, so no receipt is written anywhere.
const linuxX64MemorySealCoordinatorSymbol = "__tetra_memrt_seal_coordinator_v1"

// Evidence sequence after the COMPLETE progress snapshot (seqlock 2 -> 3 -> 4).
const linuxX64MemoryEvidenceSequenceComplete = 4

// Seal frame: three digest slots, then the 96-byte progress record.
const (
	sealFrameBytes    = 200
	sealFrameDigestA  = 0
	sealFrameDigestB  = 32
	sealFrameDigestC  = 64
	sealFrameProgress = 96
)

// emitSealCallSha256Rdi hashes n bytes at rdi into [rsp+digestDisp8].
func emitSealCallSha256Rdi(ctx memoryRuntimeLifecycleEmitter, n int, digestDisp8 int) {
	e := ctx.e
	e.MovEsiImm32(uint32(n))
	e.Emit(0x48, 0x8d, 0x54, 0x24, byte(digestDisp8)) // lea rdx, [rsp+digest]
	at := e.CallRel32()
	emitMemoryRuntimeCallReloc(ctx.relocs, at, linuxX64MemorySha256Symbol)
}

// emitSealProgressRecord builds the MemrtExternalProgressV1 record in the
// frame from the authority scalars, with the given state and future even
// sequence, and hashes it into [rsp+digestDisp8].
func emitSealProgressRecord(
	ctx memoryRuntimeLifecycleEmitter, state uint32, sequence uint64, digestDisp8 int,
) {
	e := ctx.e
	emitFreezeZero(e, freezeRegRsp, sealFrameProgress, linuxX64MemoryExternalProgressBytes)
	emitFreezeStoreDwordImm(
		e, freezeRegRsp, sealFrameProgress+linuxX64MemoryExternalProgressABIOffset, 1,
	)
	emitFreezeStoreDwordImm(
		e, freezeRegRsp, sealFrameProgress+linuxX64MemoryExternalProgressBytesOffset,
		linuxX64MemoryExternalProgressBytes,
	)
	emitFreezeStoreQword(
		e, freezeRegRsp, sealFrameProgress+linuxX64MemoryExternalProgressLifecycleOffset,
		linuxX64MemoryLifecycleAuthorityGenerationInitial,
	)
	emitFreezeCopy(
		e, freezeRegRsp, sealFrameProgress+linuxX64MemoryExternalProgressPlanDigestOffset,
		freezeRegAuthority, linuxX64MemoryLifecycleAuthorityExternalPlanOffset, 32,
	)
	emitFreezeStoreDwordImm(
		e, freezeRegRsp, sealFrameProgress+linuxX64MemoryExternalProgressStateOffset, state,
	)
	emitFreezeStoreQword(
		e, freezeRegRsp, sealFrameProgress+linuxX64MemoryExternalProgressSequenceOffset, sequence,
	)
	emitFreezeLoadEax(e, freezeRegAuthority, linuxX64MemoryLifecycleAuthorityMainTIDOffset)
	emitFreezeStoreRax(
		e, freezeRegRsp, sealFrameProgress+linuxX64MemoryExternalProgressMainTIDOffset,
	)
	emitFreezeMovReg64(e, freezeRegRdi, freezeRegRsp)
	e.AddRdiImm32(sealFrameProgress)
	emitSealCallSha256Rdi(ctx, linuxX64MemoryExternalProgressBytes, digestDisp8)
}

// emitMemoryRuntimeSealCoordinatorV1 implements the standalone `post_root`
// row: claim EXTERNAL_TEARDOWN before any syscall, authenticate the retained
// main thread and the terminal memrt state, publish the COMPLETE progress
// snapshot for the empty external plan, move to EVIDENCE, verify two
// identical evidence and plan snapshots, release SEALED_NONE1, mprotect the
// whole control page PROT_READ once and rehash all three extents.
func emitMemoryRuntimeSealCoordinatorV1(ctx memoryRuntimeLifecycleEmitter) {
	e := ctx.e
	var fatal []int
	e.PushRbx()
	e.PushRbp()
	e.PushR12()
	e.PushR13()
	e.PushR14()
	e.PushR15()
	e.SubRspImm32(sealFrameBytes)
	emitMemoryRuntimeLifecycleAuthorityToRax(e, ctx.relocs)
	emitFreezeMovReg64(e, freezeRegAuthority, 0)
	emitMemoryRuntimeBSSReloc(ctx.relocs, e.LeaRaxRipDisp(), linuxX64MemoryLifecycleEvidenceOffset)
	emitFreezeMovReg64(e, freezeRegEvidence, 0)
	emitMemoryRuntimeBSSReloc(ctx.relocs, e.LeaRaxRipDisp(), linuxX64MemoryLifecyclePlanOffset)
	emitFreezeMovReg64(e, freezeRegPlan, 0)
	emitMemoryRuntimeBSSReloc(ctx.relocs, e.LeaRaxRipDisp(), linuxX64MemoryLifecycleMutableOffset)
	emitFreezeMovReg64(e, freezeRegMutable, 0)
	// ROOT_GONE_COORDINATOR1 -> EXTERNAL_TEARDOWN_COORDINATOR1 first.
	emitFreezeMovReg64(e, freezeRegRsi, freezeRegAuthority)
	emitTeardownTransition(
		e, linuxX64MemoryLifecycleControlRootGone,
		linuxX64MemoryLifecycleControlExternalTeardown, &fatal,
	)
	// Same retained main thread, standalone profile, generation 1.
	e.MovEaxImm32(linuxSysGettid)
	e.Syscall()
	emitFreezeMem(e, false, 0x3b, 0, freezeRegAuthority, linuxX64MemoryLifecycleAuthorityMainTIDOffset)
	fatal = append(fatal, e.JnzRel32())
	emitFreezeRequireDword(
		e, freezeRegAuthority, linuxX64MemoryLifecycleAuthorityProfileOffset,
		linuxX64MemoryLifecycleProfileStandalone, &fatal,
	)
	emitFreezeRequireQword(
		e, freezeRegAuthority, linuxX64MemoryLifecycleAuthorityRootGenerationOffset,
		linuxX64MemoryLifecycleAuthorityRootGenerationInitial, &fatal,
	)
	emitFreezeRequireDword(
		e, freezeRegAuthority, linuxX64MemoryLifecycleAuthorityLastStatusOffset, 0, &fatal,
	)
	// Terminal manifest published by the memrt half.
	emitFreezeRequireDword(
		e, freezeRegMutable, linuxX64MemoryManifestStageOffset, linuxX64MemoryTeardownStageRoot,
		&fatal,
	)
	emitFreezeRequireQword(
		e, freezeRegMutable, linuxX64MemoryManifestStageBitmapOffset,
		linuxX64MemoryManifestStageBitmapTerminal, &fatal,
	)
	emitFreezeRequireZero(e, freezeRegMutable, linuxX64MemoryManifestCursorOffset, 8, &fatal)
	emitFreezeRequireDword(e, freezeRegMutable, linuxX64MemoryManifestLastErrnoOffset, 0, &fatal)
	emitFreezeRequireDword(e, freezeRegMutable, linuxX64MemoryManifestCursorKindOffset, 0, &fatal)
	emitFreezeLoadRax(e, freezeRegMutable, linuxX64MemoryManifestUnmapCountOffset)
	e.Emit(0x8b, 0x8b) // mov ecx, [rbx+entry_count]
	emitMemoryRuntimeUint32(e, linuxX64MemoryManifestEntryCountOffset)
	e.Emit(0x48, 0x39, 0xc8) // cmp rax, rcx
	fatal = append(fatal, e.JnzRel32())
	emitLifecycleCallSha256(ctx, freezeRegMutable, linuxX64MemoryManifestBytes, sealFrameDigestA)
	emitFreezeRequireMemEqual(
		e, freezeRegRsp, sealFrameDigestA,
		freezeRegMutable, linuxX64MemoryManifestDigestMutableOffset, &fatal,
	)
	emitFreezeRequireMemEqual(
		e, freezeRegRsp, sealFrameDigestA,
		freezeRegAuthority, linuxX64MemoryLifecycleAuthorityManifestDigestOffset, &fatal,
	)
	// Immutable plan and evidence: receipt, freeze set, external plan digests.
	emitLifecycleCallSha256(ctx, freezeRegPlan, linuxX64MemoryLifecyclePlanBytes, sealFrameDigestA)
	emitFreezeRequireMemEqual(
		e, freezeRegRsp, sealFrameDigestA,
		freezeRegEvidence, linuxX64MemoryFreezeReceiptPlanDigestOffset, &fatal,
	)
	emitFreezeRequireMemEqual(
		e, freezeRegRsp, sealFrameDigestA,
		freezeRegMutable, linuxX64MemoryManifestPlanDigestOffset, &fatal,
	)
	emitFreezeMovReg64(e, freezeRegRdi, freezeRegEvidence)
	e.AddRdiImm32(linuxX64MemoryFreezeSetOffset)
	emitSealCallSha256Rdi(ctx, linuxX64MemoryFreezeSetBytes, sealFrameDigestA)
	emitFreezeRequireMemEqual(
		e, freezeRegRsp, sealFrameDigestA,
		freezeRegAuthority, linuxX64MemoryLifecycleAuthorityFreezeSetDigestOffset, &fatal,
	)
	emitFreezeMovReg64(e, freezeRegRdi, freezeRegEvidence)
	e.AddRdiImm32(linuxX64MemoryExternalPlanOffset)
	emitSealCallSha256Rdi(ctx, linuxX64MemoryExternalPlanBytes, sealFrameDigestA)
	emitFreezeRequireMemEqual(
		e, freezeRegRsp, sealFrameDigestA,
		freezeRegAuthority, linuxX64MemoryLifecycleAuthorityExternalPlanOffset, &fatal,
	)
	emitFreezeRequireDword(
		e, freezeRegEvidence,
		linuxX64MemoryExternalPlanOffset+linuxX64MemoryExternalPlanEntryCountOffset, 0, &fatal,
	)
	// Stable FROZEN progress snapshot (sequence 2, digest recomputed).
	emitFreezeRequireQword(
		e, freezeRegAuthority, linuxX64MemoryLifecycleAuthorityEvidenceSequenceOffset,
		linuxX64MemoryEvidenceSequenceFrozen, &fatal,
	)
	emitFreezeRequireDword(
		e, freezeRegAuthority, linuxX64MemoryLifecycleAuthorityExternalCursorOffset, 0, &fatal,
	)
	emitFreezeRequireDword(
		e, freezeRegAuthority, linuxX64MemoryLifecycleAuthorityExternalStateOffset,
		linuxX64MemoryExternalStateFrozen, &fatal,
	)
	emitFreezeRequireDword(
		e, freezeRegAuthority, linuxX64MemoryLifecycleAuthorityExternalErrnoOffset, 0, &fatal,
	)
	emitFreezeRequireDword(
		e, freezeRegAuthority, linuxX64MemoryLifecycleAuthorityExternalUnmapOffset, 0, &fatal,
	)
	emitSealProgressRecord(
		ctx, linuxX64MemoryExternalStateFrozen, linuxX64MemoryEvidenceSequenceFrozen,
		sealFrameDigestA,
	)
	emitFreezeRequireMemEqual(
		e, freezeRegRsp, sealFrameDigestA,
		freezeRegAuthority, linuxX64MemoryLifecycleAuthorityExternalProgressOffset, &fatal,
	)
	// External teardown of zero entries: FROZEN -> COMPLETE under the
	// even/odd/even seqlock (2 -> 3 -> 4), exact counts, errno 0.
	emitFreezeStoreQword(
		e, freezeRegAuthority, linuxX64MemoryLifecycleAuthorityEvidenceSequenceOffset,
		linuxX64MemoryEvidenceSequenceFrozen+1,
	)
	emitFreezeStoreDwordImm(
		e, freezeRegAuthority, linuxX64MemoryLifecycleAuthorityExternalStateOffset,
		linuxX64MemoryExternalStateComplete,
	)
	emitSealProgressRecord(
		ctx, linuxX64MemoryExternalStateComplete, linuxX64MemoryEvidenceSequenceComplete,
		sealFrameDigestA,
	)
	emitFreezeCopy(
		e, freezeRegAuthority, linuxX64MemoryLifecycleAuthorityExternalProgressOffset,
		freezeRegRsp, sealFrameDigestA, 32,
	)
	emitFreezeStoreQword(
		e, freezeRegAuthority, linuxX64MemoryLifecycleAuthorityEvidenceSequenceOffset,
		linuxX64MemoryEvidenceSequenceComplete,
	)
	// EXTERNAL_TEARDOWN_COORDINATOR1 -> EVIDENCE_EVIDENCE1 (same thread in
	// the evidence role).
	emitFreezeMovReg64(e, freezeRegRsi, freezeRegAuthority)
	emitTeardownTransition(
		e, linuxX64MemoryLifecycleControlExternalTeardown,
		linuxX64MemoryLifecycleControlEvidence, &fatal,
	)
	// Two identical snapshots of the sealed evidence and plan extents.
	emitLifecycleCallSha256(
		ctx, freezeRegEvidence, linuxX64MemoryLifecycleEvidencePageBytes, sealFrameDigestA,
	)
	emitLifecycleCallSha256(
		ctx, freezeRegPlan, linuxX64MemoryLifecyclePlanPageBytes, sealFrameDigestB,
	)
	emitLifecycleCallSha256(
		ctx, freezeRegEvidence, linuxX64MemoryLifecycleEvidencePageBytes, sealFrameDigestC,
	)
	emitFreezeRequireMemEqual(
		e, freezeRegRsp, sealFrameDigestA, freezeRegRsp, sealFrameDigestC, &fatal,
	)
	emitLifecycleCallSha256(
		ctx, freezeRegPlan, linuxX64MemoryLifecyclePlanPageBytes, sealFrameDigestC,
	)
	emitFreezeRequireMemEqual(
		e, freezeRegRsp, sealFrameDigestB, freezeRegRsp, sealFrameDigestC, &fatal,
	)
	// EVIDENCE_EVIDENCE1 -> SEALED_NONE1, then the control page becomes R_NX
	// once; the expected control digest is taken after the final write.
	emitFreezeMovReg64(e, freezeRegRsi, freezeRegAuthority)
	emitTeardownTransition(
		e, linuxX64MemoryLifecycleControlEvidence, linuxX64MemoryLifecycleControlSealed, &fatal,
	)
	emitLifecycleCallSha256(
		ctx, freezeRegAuthority, linuxX64MemoryLifecycleControlPageBytes, sealFrameDigestC,
	)
	emitFreezeMovReg64(e, freezeRegRdi, freezeRegAuthority)
	e.MovEsiImm32(linuxX64MemoryLifecycleControlPageBytes)
	e.MovEdxImm32(linuxProtRead)
	e.MovEaxImm32(linuxSysMprotect)
	e.Syscall()
	e.TestRaxRax()
	fatal = append(fatal, e.JnzRel32())
	// Rehash control, evidence and plan extents against the expected digests.
	emitLifecycleCallSha256(
		ctx, freezeRegAuthority, linuxX64MemoryLifecycleControlPageBytes, sealFrameProgress,
	)
	emitFreezeRequireMemEqual(
		e, freezeRegRsp, sealFrameDigestC, freezeRegRsp, sealFrameProgress, &fatal,
	)
	emitLifecycleCallSha256(
		ctx, freezeRegEvidence, linuxX64MemoryLifecycleEvidencePageBytes, sealFrameProgress,
	)
	emitFreezeRequireMemEqual(
		e, freezeRegRsp, sealFrameDigestA, freezeRegRsp, sealFrameProgress, &fatal,
	)
	emitLifecycleCallSha256(
		ctx, freezeRegPlan, linuxX64MemoryLifecyclePlanPageBytes, sealFrameProgress,
	)
	emitFreezeRequireMemEqual(
		e, freezeRegRsp, sealFrameDigestB, freezeRegRsp, sealFrameProgress, &fatal,
	)
	e.XorEaxEax()
	e.AddRspImm32(sealFrameBytes)
	e.PopR15()
	e.PopR14()
	e.PopR13()
	e.PopR12()
	e.PopRbp()
	e.PopRbx()
	e.Ret()

	fatalAt := len(e.Buf)
	for _, at := range fatal {
		patchMemoryRuntimeJump(e, at, fatalAt)
	}
	emitWorkerFatalDiagnostic(
		e,
		runtimeabi.MemoryRuntimeV2LifecycleSealFatalDiagnosticCode,
		runtimeabi.MemoryRuntimeV2LifecycleFatalMessage,
	)
}

// emitMemoryRuntimeCallReloc records a rel32 call to a hidden memrt symbol.
func emitMemoryRuntimeCallReloc(relocs *[]tobj.Reloc, at int, name string) {
	*relocs = append(*relocs, tobj.Reloc{
		Kind: tobj.RelocCallRel32, At: uint32(at), Name: name,
	})
}
