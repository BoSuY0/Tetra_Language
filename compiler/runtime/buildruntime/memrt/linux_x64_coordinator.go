package memrt

import (
	"encoding/binary"

	"tetra_language/compiler/codegen/backend/x64"
	"tetra_language/compiler/runtime/runtimeabi"
)

// linuxX64MemoryFreezeCoordinatorSymbol is the hidden standalone freeze
// coordinator of tetra.memrt.lifecycle-binding.v1 (`freeze_order`): after
// the freeze transaction returned OK it replays the receipt, writes the
// KernelExternalOwnerFreezeSetV1 and the KernelExternalOwnerPlanV1 into the
// evidence page, seals the page, publishes the first FROZEN progress
// snapshot and releases FREEZING_COORDINATOR1 to FROZEN_COORDINATOR1.
//
// Standalone limits: no external owner class is present, so the freeze set
// carries zero receipts and the external plan carries zero entries. SysV, no
// arguments, rax = packed MemrtStatusV2.
const linuxX64MemoryFreezeCoordinatorSymbol = "__tetra_memrt_freeze_coordinator_v1"

// KernelExternalOwnerFreezeSetV1 (832 bytes at evidence offset 128).
const (
	linuxX64MemoryFreezeSetOffset                = 128
	linuxX64MemoryFreezeSetBytes                 = 832
	linuxX64MemoryFreezeSetHeaderBytes           = 192
	linuxX64MemoryFreezeSetReceiptBytes          = 128
	linuxX64MemoryFreezeSetABIOffset             = 0
	linuxX64MemoryFreezeSetBytesOffset           = 4
	linuxX64MemoryFreezeSetHeaderBytesOffset     = 8
	linuxX64MemoryFreezeSetReceiptBytesOffset    = 12
	linuxX64MemoryFreezeSetGenerationOffset      = 16
	linuxX64MemoryFreezeSetDirectoryGenOffset    = 24
	linuxX64MemoryFreezeSetRootGenerationOffset  = 32
	linuxX64MemoryFreezeSetBoundMaskOffset       = 40
	linuxX64MemoryFreezeSetPresentMaskOffset     = 48
	linuxX64MemoryFreezeSetReceiptCountOffset    = 56
	linuxX64MemoryFreezeSetProfileOffset         = 60
	linuxX64MemoryFreezeSetCapabilityUnionOffset = 64
	linuxX64MemoryFreezeSetDirectoryDigestOffset = 96
	linuxX64MemoryFreezeSetRegistryDigestOffset  = 128
	linuxX64MemoryFreezeSetPlanDigestOffset      = 160
)

// KernelExternalOwnerPlanV1 (384 bytes at evidence offset 960).
const (
	linuxX64MemoryExternalPlanOffset                = 960
	linuxX64MemoryExternalPlanBytes                 = 384
	linuxX64MemoryExternalPlanEntryBytes            = 64
	linuxX64MemoryExternalPlanABIOffset             = 0
	linuxX64MemoryExternalPlanBytesOffset           = 4
	linuxX64MemoryExternalPlanEntryCountOffset      = 8
	linuxX64MemoryExternalPlanEntryBytesOffset      = 12
	linuxX64MemoryExternalPlanLifecycleOffset       = 16
	linuxX64MemoryExternalPlanRootGenerationOffset  = 24
	linuxX64MemoryExternalPlanFreezeSetDigestOffset = 32
)

// MemrtExternalProgressV1 (96 bytes, register/stack only; its digest and
// scalars live in the authority).
const (
	linuxX64MemoryExternalProgressBytes            = 96
	linuxX64MemoryExternalProgressABIOffset        = 0
	linuxX64MemoryExternalProgressBytesOffset      = 4
	linuxX64MemoryExternalProgressLifecycleOffset  = 8
	linuxX64MemoryExternalProgressPlanDigestOffset = 16
	linuxX64MemoryExternalProgressCursorOffset     = 48
	linuxX64MemoryExternalProgressStateOffset      = 52
	linuxX64MemoryExternalProgressErrnoOffset      = 56
	linuxX64MemoryExternalProgressUnmapOffset      = 60
	linuxX64MemoryExternalProgressSequenceOffset   = 64
	linuxX64MemoryExternalProgressMainTIDOffset    = 72
	linuxX64MemoryExternalProgressReservedOffset   = 80

	linuxX64MemoryExternalStateNotBuilt  = 0
	linuxX64MemoryExternalStateFrozen    = 1
	linuxX64MemoryExternalStateUnmapping = 2
	linuxX64MemoryExternalStateRetry     = 3
	linuxX64MemoryExternalStateComplete  = 4

	linuxX64MemoryEvidenceSequenceFrozen = 2
)

// Coordinator frame: progress record then digest scratch.
const (
	coordinatorFrameBytes    = 128
	coordinatorFrameProgress = 0
	coordinatorFrameDigest   = 96
)

// Coordinator register roles: r12 root, r13 authority, r14 evidence,
// r15 plan, rbx freeze set, rbp external plan.
const (
	coordinatorRegEvidence  sha256Reg = 14
	coordinatorRegPlan      sha256Reg = 15
	coordinatorRegFreezeSet sha256Reg = 3
	coordinatorRegExternal  sha256Reg = 5
)

func emitCoordinatorStoreDigest(e *x64.Emitter, base sha256Reg, disp int, digest [32]byte) {
	for word := 0; word < 4; word++ {
		var value uint64
		for i := 0; i < 8; i++ {
			value |= uint64(digest[word*8+i]) << (8 * i)
		}
		emitFreezeStoreQword(e, base, disp+word*8, value)
	}
}

func lifecycleProfileDigestAt(regions memoryRuntimeLifecycleRegions, offset int) [32]byte {
	var out [32]byte
	copy(out[:], regions.rdata[linuxX64MemoryLifecycleProfileOffset+offset:][:32])
	return out
}

// emitMemoryRuntimeFreezeCoordinatorV1 emits the standalone coordinator.
func emitMemoryRuntimeFreezeCoordinatorV1(ctx memoryRuntimeLifecycleEmitter) {
	e := ctx.e
	var fatal []int
	if ctx.digests.typedOwnerDirectory == ([32]byte{}) {
		panic("typed-owner directory layout digest must be nonzero")
	}
	profile := ctx.regions.rdata[linuxX64MemoryLifecycleProfileOffset:]
	profile = profile[:linuxX64MemoryLifecycleProfileBytes]
	var boundMask uint32
	if ctx.hostedIsland {
		boundMask = linuxX64MemoryIslandOwnerClassBit
	}
	const boundOffset = linuxX64MemoryLifecycleProfileExpectedBoundMaskOffset
	const externalOffset = linuxX64MemoryLifecycleProfileExpectedExternalMaskOffset
	bound := binary.LittleEndian.Uint32(profile[boundOffset:])
	external := binary.LittleEndian.Uint32(profile[externalOffset:])
	if bound != boundMask || external != 0 {
		panic("standalone profile has an invalid local or external owner class")
	}
	e.PushRbx()
	e.PushRbp()
	e.PushR12()
	e.PushR13()
	e.PushR14()
	e.PushR15()
	e.SubRspImm32(coordinatorFrameBytes)

	emitMemoryRuntimeRootReloc(ctx.relocs, emitLinuxX64MemoryRootAddress(e))
	emitFreezeMovReg64(e, freezeRegRoot, freezeRegRdi)
	emitMemoryRuntimeLifecycleAuthorityToRax(e, ctx.relocs)
	emitFreezeMovReg64(e, freezeRegAuthority, 0)
	emitMemoryRuntimeLifecycleRegionToRax(e, ctx.relocs, linuxX64MemoryLifecycleEvidenceOffset)
	emitFreezeMovReg64(e, coordinatorRegEvidence, 0)
	emitMemoryRuntimeLifecycleRegionToRax(e, ctx.relocs, linuxX64MemoryLifecyclePlanOffset)
	emitFreezeMovReg64(e, coordinatorRegPlan, 0)
	emitFreezeMovReg64(e, coordinatorRegFreezeSet, coordinatorRegEvidence)
	e.Emit(0x48, 0x81, 0xc3) // add rbx, freeze set offset
	emitMemoryRuntimeUint32(e, linuxX64MemoryFreezeSetOffset)
	emitFreezeMovReg64(e, coordinatorRegExternal, coordinatorRegEvidence)
	e.Emit(0x48, 0x81, 0xc5) // add rbp, external plan offset
	emitMemoryRuntimeUint32(e, linuxX64MemoryExternalPlanOffset)

	// Authenticate: exact FREEZING_COORDINATOR1, same main thread, profile.
	emitFreezeRequireQword(
		e, freezeRegAuthority, linuxX64MemoryLifecycleAuthorityControlOffset,
		linuxX64MemoryLifecycleControlFreezing, &fatal,
	)
	e.MovEaxImm32(linuxSysGettid)
	e.Syscall()
	emitFreezeMem(e, false, 0x3b, 0, freezeRegAuthority, linuxX64MemoryLifecycleAuthorityMainTIDOffset)
	fatal = append(fatal, e.JnzRel32())
	emitMemoryRuntimeRequireAuthorityProfile(e, ctx.relocs, &fatal)
	emitFreezeRequireQword(
		e, freezeRegAuthority, linuxX64MemoryLifecycleAuthorityRootGenerationOffset,
		linuxX64MemoryLifecycleAuthorityRootGenerationInitial, &fatal,
	)
	emitFreezeLoadRax(e, freezeRegRoot, linuxX64MemoryRootLifecycleAuthorityPtrOffset)
	emitSha256RRWide(e, 0x39, 0, freezeRegAuthority) // cmp rax, r13
	fatal = append(fatal, e.JnzRel32())
	emitFreezeLoadRax(e, freezeRegRoot, linuxX64MemoryRootTeardownPlanPtrOffset)
	emitSha256RRWide(e, 0x39, 0, coordinatorRegPlan) // cmp rax, r15
	fatal = append(fatal, e.JnzRel32())
	emitMemoryRuntimeRequireRecordDigest(
		ctx, linuxX64MemoryRootConfigurationDigestOffset,
		linuxX64MemoryLifecycleConfigurationOffset,
		linuxX64MemoryLifecycleConfigurationBytes, coordinatorFrameDigest, &fatal,
	)
	// Freeze set, external plan and progress digests, scalars and the
	// evidence sequence are still zero; the retry counters are zero.
	emitFreezeRequireZero(
		e, freezeRegAuthority, linuxX64MemoryLifecycleAuthorityFreezeSetDigestOffset, 96, &fatal,
	)
	emitFreezeRequireZero(
		e, freezeRegAuthority, linuxX64MemoryLifecycleAuthorityExternalCursorOffset, 24, &fatal,
	)
	emitFreezeRequireDword(
		e, freezeRegAuthority, linuxX64MemoryLifecycleAuthorityPreRetryCountOffset, 0, &fatal,
	)
	emitFreezeRequireDword(
		e, freezeRegAuthority, linuxX64MemoryLifecycleAuthorityPostRetryCountOffset, 0, &fatal,
	)
	emitFreezeRequireDword(
		e, freezeRegAuthority, linuxX64MemoryLifecycleAuthorityLastStatusOffset, 0, &fatal,
	)
	// call_precondition projected onto the frozen root.
	emitFreezeRequireRootPredicate(e, linuxX64MemoryLifecycleShuttingDown, &fatal)
	emitFreezeRequireDirectory(e, linuxX64MemoryTypedOwnerDirectoryQuiescingControl, &fatal)
	if ctx.hostedIsland {
		emitFreezeRequireQword(e, freezeRegRoot, linuxX64MemoryRootIslandDirectoryBoundMaskOffset,
			uint64(boundMask), &fatal)
		emitFreezeRequireQword(e, freezeRegRoot, linuxX64MemoryRootExpectedDirectoryBoundMaskOffset,
			uint64(boundMask), &fatal)
		emitFreezeRequireZero(e, freezeRegRoot, linuxX64MemoryRootExpectedDirectoryBoundMaskOffset+8,
			8, &fatal)
	} else {
		emitFreezeRequireZero(e, freezeRegRoot, linuxX64MemoryRootIslandDirectoryBoundMaskOffset,
			8, &fatal)
		emitFreezeRequireZero(e, freezeRegRoot, linuxX64MemoryRootExpectedDirectoryBoundMaskOffset,
			16, &fatal)
	}
	const requiredFlags = linuxX64MemoryRootFlagAuthorityReady |
		linuxX64MemoryRootFlagTeardownManifestFrozen | linuxX64MemoryRootFlagOwnerDirectoryReady
	emitFreezeLoadEax(e, freezeRegRoot, linuxX64MemoryRootFlagsOffset)
	e.Emit(0x25) // and eax, required
	emitMemoryRuntimeUint32(e, requiredFlags)
	e.Emit(0x3d) // cmp eax, required
	emitMemoryRuntimeUint32(e, requiredFlags)
	fatal = append(fatal, e.JnzRel32())
	// Receipt replay: every fixed field, the plan digest and the
	// configuration digest against the root mirrors.
	emitFreezeRequireDword(
		e, coordinatorRegEvidence, linuxX64MemoryFreezeReceiptABIOffset,
		linuxX64MemoryFreezeReceiptABIVersion, &fatal,
	)
	emitFreezeRequireDword(
		e, coordinatorRegEvidence, linuxX64MemoryFreezeReceiptBytesOffset,
		linuxX64MemoryFreezeReceiptBytes, &fatal,
	)
	emitFreezeRequireQword(
		e, coordinatorRegEvidence, linuxX64MemoryFreezeReceiptLifecycleOffset, 1, &fatal,
	)
	emitFreezeRequireQword(
		e, coordinatorRegEvidence, linuxX64MemoryFreezeReceiptRootGenOffset, 1, &fatal,
	)
	emitFreezeLoadRax(e, freezeRegRoot, linuxX64MemoryRootTeardownPlanEntryCountOffset)
	emitFreezeMem(
		e, true, 0x3b, 0, coordinatorRegEvidence, linuxX64MemoryFreezeReceiptEntryCountOffset,
	) // cmp rax, [receipt entry_count/serialized pair]
	fatal = append(fatal, e.JnzRel32())
	emitFreezeRequireMemEqual(
		e, coordinatorRegEvidence, linuxX64MemoryFreezeReceiptPlanDigestOffset,
		freezeRegRoot, linuxX64MemoryRootTeardownPlanDigestOffset, &fatal,
	)
	emitFreezeRequireMemEqual(
		e, coordinatorRegEvidence, linuxX64MemoryFreezeReceiptConfigOffset,
		freezeRegRoot, linuxX64MemoryRootConfigurationDigestOffset, &fatal,
	)
	emitFreezeLoadRax(e, coordinatorRegEvidence, linuxX64MemoryFreezeReceiptPlanBaseOffset)
	emitSha256RRWide(e, 0x39, 0, coordinatorRegPlan) // cmp rax, r15
	fatal = append(fatal, e.JnzRel32())
	emitFreezeRequireQword(
		e, coordinatorRegEvidence, linuxX64MemoryFreezeReceiptLogicalOffset,
		linuxX64MemoryLifecyclePlanBytes, &fatal,
	)
	emitFreezeRequireQword(
		e, coordinatorRegEvidence, linuxX64MemoryFreezeReceiptExtentOffset,
		linuxX64MemoryLifecyclePlanPageBytes, &fatal,
	)
	emitFreezeRequireDword(
		e, coordinatorRegEvidence, linuxX64MemoryFreezeReceiptFlagsOffset,
		linuxX64MemoryFreezeReceiptFlagReadOnly, &fatal,
	)
	emitFreezeRequireDword(
		e, coordinatorRegEvidence, linuxX64MemoryFreezeReceiptReservedOffset, 0, &fatal,
	)
	// Evidence bytes 128..4095 are still zero (dedicated page, no alias).
	emitFreezeMovReg64(e, freezeRegRsi, coordinatorRegFreezeSet)
	e.MovEcxImm32((linuxX64MemoryLifecycleEvidencePageBytes - linuxX64MemoryFreezeSetOffset) / 8)
	zeroLoopAt := len(e.Buf)
	e.Emit(0x48, 0x83, 0x3e, 0x00) // cmp qword [rsi], 0
	fatal = append(fatal, e.JnzRel32())
	e.AddRsiImm32(8)
	e.DecEcx()
	patchMemoryRuntimeJump(e, e.JnzRel32(), zeroLoopAt)
	// Plan replay: sha256 of the read-only plan equals the receipt digest.
	emitLifecycleCallSha256(ctx, coordinatorRegPlan, linuxX64MemoryLifecyclePlanBytes,
		coordinatorFrameDigest)
	emitFreezeRequireMemEqual(
		e, freezeRegRsp, coordinatorFrameDigest,
		coordinatorRegEvidence, linuxX64MemoryFreezeReceiptPlanDigestOffset, &fatal,
	)
	// KernelExternalOwnerFreezeSetV1 header; receipts stay zero.
	emitFreezeStoreDwordImm(e, coordinatorRegFreezeSet, linuxX64MemoryFreezeSetABIOffset, 1)
	emitFreezeStoreDwordImm(
		e, coordinatorRegFreezeSet, linuxX64MemoryFreezeSetBytesOffset, linuxX64MemoryFreezeSetBytes,
	)
	emitFreezeStoreDwordImm(
		e, coordinatorRegFreezeSet, linuxX64MemoryFreezeSetHeaderBytesOffset,
		linuxX64MemoryFreezeSetHeaderBytes,
	)
	emitFreezeStoreDwordImm(
		e, coordinatorRegFreezeSet, linuxX64MemoryFreezeSetReceiptBytesOffset,
		linuxX64MemoryFreezeSetReceiptBytes,
	)
	emitFreezeStoreQword(
		e, coordinatorRegFreezeSet, linuxX64MemoryFreezeSetGenerationOffset,
		linuxX64MemoryLifecycleAuthorityGenerationInitial,
	)
	emitFreezeLoadRax(
		e, freezeRegRoot,
		linuxX64MemoryRootTypedOwnerDirectoryOffset+linuxX64MemoryTypedOwnerDirectoryControlOffset,
	)
	e.Emit(0x48, 0xc1, 0xe8, linuxX64MemoryTypedOwnerDirectoryGenerationShift) // shr rax, 32
	e.TestRaxRax()
	fatal = append(fatal, e.JzRel32())
	emitFreezeStoreRax(e, coordinatorRegFreezeSet, linuxX64MemoryFreezeSetDirectoryGenOffset)
	emitFreezeCopy(
		e, coordinatorRegFreezeSet, linuxX64MemoryFreezeSetRootGenerationOffset,
		freezeRegRoot, linuxX64MemoryRootGenerationOffset, 8,
	)
	emitFreezeCopy(
		e, coordinatorRegFreezeSet, linuxX64MemoryFreezeSetBoundMaskOffset,
		freezeRegRoot,
		linuxX64MemoryRootTypedOwnerDirectoryOffset+linuxX64MemoryTypedOwnerDirectoryBoundMaskOffset,
		8,
	)
	emitFreezeStoreQword(e, coordinatorRegFreezeSet, linuxX64MemoryFreezeSetPresentMaskOffset, 0)
	emitFreezeStoreDwordImm(e, coordinatorRegFreezeSet, linuxX64MemoryFreezeSetReceiptCountOffset, 0)
	emitMemoryRuntimeLifecycleProfileKindToEax(e, ctx.relocs)
	emitFreezeStoreEax(e, coordinatorRegFreezeSet, linuxX64MemoryFreezeSetProfileOffset)
	emitCoordinatorStoreDigest(
		e, coordinatorRegFreezeSet, linuxX64MemoryFreezeSetCapabilityUnionOffset,
		lifecycleProfileDigestAt(ctx.regions, linuxX64MemoryLifecycleProfileCapabilityUnionDigestOffset),
	)
	emitCoordinatorStoreDigest(
		e, coordinatorRegFreezeSet, linuxX64MemoryFreezeSetDirectoryDigestOffset,
		ctx.digests.typedOwnerDirectory,
	)
	emitCoordinatorStoreDigest(
		e, coordinatorRegFreezeSet, linuxX64MemoryFreezeSetRegistryDigestOffset,
		lifecycleProfileDigestAt(ctx.regions, linuxX64MemoryLifecycleProfileRegistryDigestOffset),
	)
	emitFreezeCopy(
		e, coordinatorRegFreezeSet, linuxX64MemoryFreezeSetPlanDigestOffset,
		freezeRegRsp, coordinatorFrameDigest, 32,
	)
	emitLifecycleCallSha256(ctx, coordinatorRegFreezeSet, linuxX64MemoryFreezeSetBytes,
		coordinatorFrameDigest)
	emitFreezeCopy(
		e, freezeRegAuthority, linuxX64MemoryLifecycleAuthorityFreezeSetDigestOffset,
		freezeRegRsp, coordinatorFrameDigest, 32,
	)
	// KernelExternalOwnerPlanV1 with zero entries, bound to the freeze set.
	emitFreezeStoreDwordImm(e, coordinatorRegExternal, linuxX64MemoryExternalPlanABIOffset, 1)
	emitFreezeStoreDwordImm(
		e, coordinatorRegExternal, linuxX64MemoryExternalPlanBytesOffset,
		linuxX64MemoryExternalPlanBytes,
	)
	emitFreezeStoreDwordImm(e, coordinatorRegExternal, linuxX64MemoryExternalPlanEntryCountOffset, 0)
	emitFreezeStoreDwordImm(
		e, coordinatorRegExternal, linuxX64MemoryExternalPlanEntryBytesOffset,
		linuxX64MemoryExternalPlanEntryBytes,
	)
	emitFreezeStoreQword(
		e, coordinatorRegExternal, linuxX64MemoryExternalPlanLifecycleOffset,
		linuxX64MemoryLifecycleAuthorityGenerationInitial,
	)
	emitFreezeCopy(
		e, coordinatorRegExternal, linuxX64MemoryExternalPlanRootGenerationOffset,
		freezeRegRoot, linuxX64MemoryRootGenerationOffset, 8,
	)
	emitFreezeCopy(
		e, coordinatorRegExternal, linuxX64MemoryExternalPlanFreezeSetDigestOffset,
		freezeRegRsp, coordinatorFrameDigest, 32,
	)
	emitLifecycleCallSha256(ctx, coordinatorRegExternal, linuxX64MemoryExternalPlanBytes,
		coordinatorFrameDigest)
	emitFreezeCopy(
		e, freezeRegAuthority, linuxX64MemoryLifecycleAuthorityExternalPlanOffset,
		freezeRegRsp, coordinatorFrameDigest, 32,
	)
	// Seal the evidence page once, then rehash and revalidate.
	emitFreezeMovReg64(e, freezeRegRdi, coordinatorRegEvidence)
	e.MovEsiImm32(linuxX64MemoryLifecycleEvidencePageBytes)
	e.MovEdxImm32(linuxProtRead)
	e.MovEaxImm32(linuxSysMprotect)
	e.Syscall()
	e.TestRaxRax()
	fatal = append(fatal, e.JnzRel32())
	emitLifecycleCallSha256(ctx, coordinatorRegFreezeSet, linuxX64MemoryFreezeSetBytes,
		coordinatorFrameDigest)
	emitFreezeRequireMemEqual(
		e, freezeRegRsp, coordinatorFrameDigest,
		freezeRegAuthority, linuxX64MemoryLifecycleAuthorityFreezeSetDigestOffset, &fatal,
	)
	emitLifecycleCallSha256(ctx, coordinatorRegExternal, linuxX64MemoryExternalPlanBytes,
		coordinatorFrameDigest)
	emitFreezeRequireMemEqual(
		e, freezeRegRsp, coordinatorFrameDigest,
		freezeRegAuthority, linuxX64MemoryLifecycleAuthorityExternalPlanOffset, &fatal,
	)
	emitFreezeRequireMemEqual(
		e, coordinatorRegEvidence, linuxX64MemoryFreezeReceiptPlanDigestOffset,
		freezeRegRoot, linuxX64MemoryRootTeardownPlanDigestOffset, &fatal,
	)
	// First FROZEN progress snapshot: sequence 0 -> 1 (writing) -> 2.
	emitFreezeStoreQword(
		e, freezeRegAuthority, linuxX64MemoryLifecycleAuthorityEvidenceSequenceOffset, 1,
	)
	emitFreezeStoreDwordImm(
		e, freezeRegAuthority, linuxX64MemoryLifecycleAuthorityExternalCursorOffset, 0,
	)
	emitFreezeStoreDwordImm(
		e, freezeRegAuthority, linuxX64MemoryLifecycleAuthorityExternalStateOffset,
		linuxX64MemoryExternalStateFrozen,
	)
	emitFreezeStoreDwordImm(
		e, freezeRegAuthority, linuxX64MemoryLifecycleAuthorityExternalErrnoOffset, 0,
	)
	emitFreezeStoreDwordImm(
		e, freezeRegAuthority, linuxX64MemoryLifecycleAuthorityExternalUnmapOffset, 0,
	)
	emitFreezeZero(e, freezeRegRsp, coordinatorFrameProgress, linuxX64MemoryExternalProgressBytes)
	emitFreezeStoreDwordImm(e, freezeRegRsp, linuxX64MemoryExternalProgressABIOffset, 1)
	emitFreezeStoreDwordImm(
		e, freezeRegRsp, linuxX64MemoryExternalProgressBytesOffset,
		linuxX64MemoryExternalProgressBytes,
	)
	emitFreezeStoreQword(
		e, freezeRegRsp, linuxX64MemoryExternalProgressLifecycleOffset,
		linuxX64MemoryLifecycleAuthorityGenerationInitial,
	)
	emitFreezeCopy(
		e, freezeRegRsp, linuxX64MemoryExternalProgressPlanDigestOffset,
		freezeRegAuthority, linuxX64MemoryLifecycleAuthorityExternalPlanOffset, 32,
	)
	emitFreezeStoreDwordImm(
		e, freezeRegRsp, linuxX64MemoryExternalProgressStateOffset,
		linuxX64MemoryExternalStateFrozen,
	)
	emitFreezeStoreQword(
		e, freezeRegRsp, linuxX64MemoryExternalProgressSequenceOffset,
		linuxX64MemoryEvidenceSequenceFrozen,
	)
	emitFreezeLoadEax(e, freezeRegAuthority, linuxX64MemoryLifecycleAuthorityMainTIDOffset)
	emitFreezeStoreRax(e, freezeRegRsp, linuxX64MemoryExternalProgressMainTIDOffset)
	emitLifecycleCallSha256(ctx, freezeRegRsp, linuxX64MemoryExternalProgressBytes,
		coordinatorFrameDigest)
	emitFreezeCopy(
		e, freezeRegAuthority, linuxX64MemoryLifecycleAuthorityExternalProgressOffset,
		freezeRegRsp, coordinatorFrameDigest, 32,
	)
	emitFreezeStoreQword(
		e, freezeRegAuthority, linuxX64MemoryLifecycleAuthorityEvidenceSequenceOffset,
		linuxX64MemoryEvidenceSequenceFrozen,
	)
	// Release CAS FREEZING_COORDINATOR1 -> FROZEN_COORDINATOR1.
	emitFreezeMovReg64(e, freezeRegRsi, freezeRegAuthority)
	emitMemoryRuntimeLifecycleTransition(
		e, linuxX64MemoryLifecycleControlFreezing, linuxX64MemoryLifecycleControlFrozen,
	)
	e.XorEaxEax()
	e.AddRspImm32(coordinatorFrameBytes)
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
		runtimeabi.MemoryRuntimeV2LifecycleCoordinatorFatalDiagnosticCode,
		runtimeabi.MemoryRuntimeV2LifecycleFatalMessage,
	)
}
