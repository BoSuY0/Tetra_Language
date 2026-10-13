package memrt

import (
	"tetra_language/compiler/internal/backend/x64"
	"tetra_language/compiler/internal/runtimeabi"
)

// Root states of tetra.memrt.process-root-layout.v2 used by the plan-driven
// teardown. QUIESCING3 shares its value with the transitional SHUTTING_DOWN
// state and TEARDOWN_RETRY4 with the transitional SHUT_DOWN state; both
// transitional names disappear with the contract flip.
const (
	linuxX64MemoryRootStateQuiescing     = linuxX64MemoryLifecycleShuttingDown
	linuxX64MemoryRootStateTeardownRetry = linuxX64MemoryLifecycleShutDown

	linuxX64MemoryTeardownCursorKindNone  = 0
	linuxX64MemoryTeardownCursorKindArena = 2
	linuxX64MemoryTeardownCursorKindRoot  = 3

	linuxX64MemoryManifestStageBitmapTerminal = 0x1ff

	// memory_shutdown: at most 256 successes per internal batch and at most
	// 17 productive batches, which is exactly the plan capacity (4104 retained
	// rows plus the eight fixed rows) rounded up to whole batches.
	linuxX64MemoryTeardownBatchSuccesses    = 256
	linuxX64MemoryTeardownProductiveBatches = 17
	linuxX64MemoryTeardownRootRequiredFlags = linuxX64MemoryRootFlagAuthorityReady |
		linuxX64MemoryRootFlagTeardownManifestFrozen |
		linuxX64MemoryRootFlagOwnerDirectoryReady
)

// Teardown frame: digest scratch, timespec, root pointer offset of the row
// under work. The frame keeps rsp 16-byte aligned after the six pushes.
const (
	teardownFrameBytes         = 56
	teardownFrameDigest        = 0
	teardownFrameTimespec      = 32
	teardownFramePointerOffset = 48
)

// teardownRegRow (r15) addresses the plan row under work; rbp holds the
// manifest unmap count, which is also the index of the next plan row.
const teardownRegRow sha256Reg = 15

// emitTeardownJcc emits a rel32 conditional jump and returns the patch slot.
func emitTeardownJcc(e *x64.Emitter, cc byte) int {
	e.Emit(0x0f, cc, 0, 0, 0, 0)
	return len(e.Buf) - 4
}

const (
	teardownJb  = 0x82
	teardownJae = 0x83
	teardownJe  = 0x84
	teardownJne = 0x85
	teardownJa  = 0x87
)

// emitTeardownTransition performs the full-word release CAS from -> to on
// the authority control at [rsi]; a mismatch is a teardown violation.
func emitTeardownTransition(e *x64.Emitter, from, to uint64, fatal *[]int) {
	e.MovEaxImm32(uint32(from))
	e.MovEcxImm32(uint32(to))
	emitMemoryRuntimeLifecycleLockCmpxchgRsi(e)
	*fatal = append(*fatal, e.JnzRel32())
}

// emitTeardownReseal republishes the MemoryTeardownManifestV5: checked
// generation increment, sha256 of the exact 160 bytes, digest to the mutable
// storage then to the authority, and (while the root exists) the root
// mirrors. After the root unmap only the registers and the lifecycle storage
// are touched (teardown_terminal_publication).
func emitTeardownReseal(ctx memoryRuntimeLifecycleEmitter, rootAlive bool, fatal *[]int) {
	e := ctx.e
	emitFreezeMem(e, true, 0x83, 0, freezeRegMutable, linuxX64MemoryManifestGenerationOffset)
	e.Emit(0x01) // add qword [rbx+generation], 1
	*fatal = append(*fatal, emitTeardownJcc(e, teardownJb))
	emitLifecycleCallSha256(
		ctx, freezeRegMutable, linuxX64MemoryManifestBytes, teardownFrameDigest,
	)
	emitFreezeCopy(
		e, freezeRegMutable, linuxX64MemoryManifestDigestMutableOffset,
		freezeRegRsp, teardownFrameDigest, 32,
	)
	emitFreezeCopy(
		e, freezeRegAuthority, linuxX64MemoryLifecycleAuthorityManifestDigestOffset,
		freezeRegRsp, teardownFrameDigest, 32,
	)
	if !rootAlive {
		return
	}
	emitFreezeCopy(
		e, freezeRegRoot, linuxX64MemoryRootTeardownManifestDigestOffset,
		freezeRegRsp, teardownFrameDigest, 32,
	)
	for _, mirror := range [][2]int{
		{linuxX64MemoryRootTeardownManifestGenerationOffset, linuxX64MemoryManifestGenerationOffset},
		{linuxX64MemoryRootTeardownStageBitmapOffset, linuxX64MemoryManifestStageBitmapOffset},
		{linuxX64MemoryRootTeardownCursorOffset, linuxX64MemoryManifestCursorOffset},
		{linuxX64MemoryRootTeardownUnmapCountOffset, linuxX64MemoryManifestUnmapCountOffset},
	} {
		emitFreezeCopy(e, freezeRegRoot, mirror[0], freezeRegMutable, mirror[1], 8)
	}
	for _, mirror := range [][2]int{
		{linuxX64MemoryRootTeardownLastErrnoOffset, linuxX64MemoryManifestLastErrnoOffset},
		{linuxX64MemoryRootTeardownStageOffset, linuxX64MemoryManifestStageOffset},
		{linuxX64MemoryRootTeardownCursorKindOffset, linuxX64MemoryManifestCursorKindOffset},
	} {
		emitFreezeLoadEax(e, freezeRegMutable, mirror[1])
		emitFreezeStoreEax(e, freezeRegRoot, mirror[0])
	}
}

// emitTeardownRequireRootState appends a fatal jump unless the root state is
// QUIESCING3 before the first successful unmap and TEARDOWN_RETRY4 after it.
func emitTeardownRequireRootState(e *x64.Emitter, fatal *[]int) {
	e.Emit(0x48, 0x85, 0xed) // test rbp, rbp
	laterAt := e.JnzRel32()
	emitFreezeRequireDword(
		e, freezeRegRoot, linuxX64MemoryRootStateOffset, linuxX64MemoryRootStateQuiescing, fatal,
	)
	doneAt := e.JmpRel32()
	patchMemoryRuntimeJump(e, laterAt, len(e.Buf))
	emitFreezeRequireDword(
		e, freezeRegRoot, linuxX64MemoryRootStateOffset,
		linuxX64MemoryRootStateTeardownRetry, fatal,
	)
	patchMemoryRuntimeJump(e, doneAt, len(e.Buf))
}

// emitTeardownAuthenticate verifies the frozen state before any target is
// touched: same main thread, standalone profile, root mirrors, root
// predicate, initial manifest, manifest digest chain and plan digest.
func emitTeardownAuthenticate(ctx memoryRuntimeLifecycleEmitter, fatal *[]int) {
	e := ctx.e
	e.MovEaxImm32(linuxSysGettid)
	e.Syscall()
	emitFreezeMem(e, false, 0x3b, 0, freezeRegAuthority, linuxX64MemoryLifecycleAuthorityMainTIDOffset)
	*fatal = append(*fatal, e.JnzRel32())
	emitFreezeMem(e, false, 0x3b, 0, freezeRegMutable, linuxX64MemoryManifestMainTIDOffset)
	*fatal = append(*fatal, e.JnzRel32())
	emitMemoryRuntimeRequireAuthorityProfile(e, ctx.relocs, fatal)
	emitFreezeRequireQword(
		e, freezeRegAuthority, linuxX64MemoryLifecycleAuthorityRootGenerationOffset,
		linuxX64MemoryLifecycleAuthorityRootGenerationInitial, fatal,
	)
	emitFreezeLoadRax(e, freezeRegRoot, linuxX64MemoryRootLifecycleAuthorityPtrOffset)
	emitSha256RRWide(e, 0x39, 0, freezeRegAuthority) // cmp rax, r13
	*fatal = append(*fatal, e.JnzRel32())
	emitFreezeLoadRax(e, freezeRegRoot, linuxX64MemoryRootTeardownPlanPtrOffset)
	emitSha256RRWide(e, 0x39, 0, freezeRegPlan) // cmp rax, r14
	*fatal = append(*fatal, e.JnzRel32())
	emitFreezeRequireQword(
		e, freezeRegRoot, linuxX64MemoryRootLifecycleGenerationOffset,
		linuxX64MemoryLifecycleAuthorityGenerationInitial, fatal,
	)
	emitFreezeRequireQword(
		e, freezeRegRoot, linuxX64MemoryRootGenerationOffset,
		linuxX64MemoryLifecycleAuthorityRootGenerationInitial, fatal,
	)
	emitMemoryRuntimeRequireRecordDigest(
		ctx, linuxX64MemoryRootConfigurationDigestOffset,
		linuxX64MemoryLifecycleConfigurationOffset,
		linuxX64MemoryLifecycleConfigurationBytes, teardownFrameDigest, fatal,
	)
	emitMemoryRuntimeRequireRecordDigest(
		ctx, linuxX64MemoryRootLifecycleProfileDigestOffset,
		linuxX64MemoryLifecycleProfileOffset,
		linuxX64MemoryLifecycleProfileBytes, teardownFrameDigest, fatal,
	)
	// Root predicate, flags, directory and untouched teardown mirrors.
	emitFreezeRequireRootPredicate(e, linuxX64MemoryRootStateQuiescing, fatal)
	emitFreezeLoadEax(e, freezeRegRoot, linuxX64MemoryRootFlagsOffset)
	e.Emit(0x25) // and eax, imm32
	emitMemoryRuntimeUint32(e, linuxX64MemoryTeardownRootRequiredFlags)
	e.CmpEaxImm32(linuxX64MemoryTeardownRootRequiredFlags)
	*fatal = append(*fatal, e.JnzRel32())
	emitFreezeRequireDirectory(e, linuxX64MemoryTypedOwnerDirectoryQuiescingControl, fatal)
	emitFreezeRequireDword(e, freezeRegRoot, linuxX64MemoryRootTeardownStageOffset, 0, fatal)
	emitFreezeRequireDword(e, freezeRegRoot, linuxX64MemoryRootTeardownCursorKindOffset, 0, fatal)
	emitFreezeRequireZero(e, freezeRegRoot, linuxX64MemoryRootTeardownStageBitmapOffset, 32, fatal)
	emitFreezeRequireQword(
		e, freezeRegRoot, linuxX64MemoryRootTeardownManifestGenerationOffset,
		linuxX64MemoryManifestGenerationInitial, fatal,
	)
	// Initial manifest (teardown_manifest_initial) bound to the root.
	emitFreezeRequireDword(
		e, freezeRegMutable, linuxX64MemoryManifestABIOffset, linuxX64MemoryManifestABIVersion, fatal,
	)
	emitFreezeRequireDword(
		e, freezeRegMutable, linuxX64MemoryManifestBytesOffset, linuxX64MemoryManifestBytes, fatal,
	)
	emitFreezeRequireQword(
		e, freezeRegMutable, linuxX64MemoryManifestLifecycleGenOffset,
		linuxX64MemoryLifecycleAuthorityGenerationInitial, fatal,
	)
	emitFreezeRequireQword(
		e, freezeRegMutable, linuxX64MemoryManifestGenerationOffset,
		linuxX64MemoryManifestGenerationInitial, fatal,
	)
	emitMemoryRuntimeRequireProfileKind(
		e, ctx.relocs, freezeRegMutable, linuxX64MemoryManifestProfileOffset, fatal,
	)
	emitFreezeLoadRax(e, freezeRegMutable, linuxX64MemoryManifestKernelHandleOffset)
	emitFreezeMem(
		e, true, 0x3b, 0, freezeRegAuthority,
		linuxX64MemoryLifecycleAuthorityKernelHandleOffset,
	)
	*fatal = append(*fatal, e.JnzRel32())
	emitFreezeRequireQword(
		e, freezeRegMutable, linuxX64MemoryManifestRootGenOffset,
		linuxX64MemoryLifecycleAuthorityRootGenerationInitial, fatal,
	)
	emitFreezeRequireMemEqual(
		e, freezeRegMutable, linuxX64MemoryManifestPlanDigestOffset,
		freezeRegRoot, linuxX64MemoryRootTeardownPlanDigestOffset, fatal,
	)
	emitFreezeRequireZero(e, freezeRegMutable, linuxX64MemoryManifestStageBitmapOffset, 24, fatal)
	emitFreezeRequireDword(e, freezeRegMutable, linuxX64MemoryManifestLastErrnoOffset, 0, fatal)
	emitFreezeRequireDword(e, freezeRegMutable, linuxX64MemoryManifestStageOffset, 0, fatal)
	emitFreezeRequireDword(e, freezeRegMutable, linuxX64MemoryManifestCursorKindOffset, 0, fatal)
	emitFreezeLoadEax(e, freezeRegMutable, linuxX64MemoryManifestEntryCountOffset)
	emitFreezeMem(e, false, 0x3b, 0, freezeRegRoot, linuxX64MemoryRootTeardownPlanEntryCountOffset)
	*fatal = append(*fatal, e.JnzRel32())
	emitFreezeMem(e, false, 0x3b, 0, freezeRegPlan, linuxX64MemoryPlanHeaderEntryCountOffset)
	*fatal = append(*fatal, e.JnzRel32())
	e.CmpEaxImm32(linuxX64MemoryPlanMandatoryEntryCount)
	*fatal = append(*fatal, emitTeardownJcc(e, teardownJb))
	e.CmpEaxImm32(linuxX64MemoryLifecycleConfigurationPlanCapacity)
	*fatal = append(*fatal, emitTeardownJcc(e, teardownJa))
	emitFreezeRequireMemEqual(
		e, freezeRegMutable, linuxX64MemoryManifestRouteDigestOffset,
		freezeRegRoot, linuxX64MemoryRootRemoteRouteLayoutDigestOffset, fatal,
	)
	emitFreezeRequireZero(e, freezeRegMutable, linuxX64MemoryManifestReservedOffset, 8, fatal)
	// Digest chain: mutable, authority and root all carry sha256(manifest).
	emitLifecycleCallSha256(
		ctx, freezeRegMutable, linuxX64MemoryManifestBytes, teardownFrameDigest,
	)
	for _, digest := range [][2]int{
		{int(freezeRegMutable), linuxX64MemoryManifestDigestMutableOffset},
		{int(freezeRegAuthority), linuxX64MemoryLifecycleAuthorityManifestDigestOffset},
		{int(freezeRegRoot), linuxX64MemoryRootTeardownManifestDigestOffset},
	} {
		emitFreezeRequireMemEqual(
			e, freezeRegRsp, teardownFrameDigest, sha256Reg(digest[0]), digest[1], fatal,
		)
	}
	// Plan header and digest.
	emitFreezeRequireDword(
		e, freezeRegPlan, linuxX64MemoryPlanHeaderABIOffset, linuxX64MemoryPlanABIVersion, fatal,
	)
	emitFreezeRequireDword(
		e, freezeRegPlan, linuxX64MemoryPlanHeaderBytesOffset, linuxX64MemoryLifecyclePlanBytes, fatal,
	)
	emitFreezeRequireQword(
		e, freezeRegPlan, linuxX64MemoryPlanHeaderRootGenOffset,
		linuxX64MemoryLifecycleAuthorityRootGenerationInitial, fatal,
	)
	emitFreezeRequireQword(
		e, freezeRegPlan, linuxX64MemoryPlanHeaderLifecycleOffset,
		linuxX64MemoryLifecycleAuthorityGenerationInitial, fatal,
	)
	emitFreezeRequireMemEqual(
		e, freezeRegPlan, linuxX64MemoryPlanHeaderConfigOffset,
		freezeRegRoot, linuxX64MemoryRootConfigurationDigestOffset, fatal,
	)
	emitLifecycleCallSha256(ctx, freezeRegPlan, linuxX64MemoryLifecyclePlanBytes, teardownFrameDigest)
	emitFreezeRequireMemEqual(
		e, freezeRegRsp, teardownFrameDigest,
		freezeRegRoot, linuxX64MemoryRootTeardownPlanDigestOffset, fatal,
	)
}

// emitTeardownRowCheck authenticates the row at r15 against the live root
// for one fixed stage (memory_shutdown: authenticate before each target) and
// records the root pointer offset that a success clears.
func emitTeardownRowCheck(
	ctx memoryRuntimeLifecycleEmitter, source freezePlanEntrySource, fatal *[]int,
) {
	e := ctx.e
	emitFreezeLoadRax(e, teardownRegRow, linuxX64MemoryPlanEntryBaseOffset)
	if source.pointerOffset < 0 {
		emitSha256RRWide(e, 0x39, 0, freezeRegRoot) // cmp rax, r12
	} else {
		emitFreezeMem(e, true, 0x3b, 0, freezeRegRoot, source.pointerOffset)
	}
	*fatal = append(*fatal, e.JnzRel32())
	e.Emit(0xa9) // test eax, page mask
	emitMemoryRuntimeUint32(e, linuxX64MemoryLifecycleEvidencePageBytes-1)
	*fatal = append(*fatal, e.JnzRel32())
	emitFreezeRequireQword(
		e, teardownRegRow, linuxX64MemoryPlanEntryLengthOffset, source.length, fatal,
	)
	generation := source.generation
	if generation < 0 {
		generation = linuxX64MemoryRootGenerationOffset
	}
	emitFreezeLoadRax(e, freezeRegRoot, generation)
	emitFreezeMem(e, true, 0x3b, 0, teardownRegRow, linuxX64MemoryPlanEntryGenerationOffset)
	*fatal = append(*fatal, e.JnzRel32())
	if source.identity0 < 0 {
		emitFreezeRequireQword(
			e, teardownRegRow, linuxX64MemoryPlanEntryIdentity0Offset, source.identity0Imm, fatal,
		)
	} else {
		emitFreezeLoadRax(e, freezeRegRoot, source.identity0)
		emitFreezeMem(e, true, 0x3b, 0, teardownRegRow, linuxX64MemoryPlanEntryIdentity0Offset)
		*fatal = append(*fatal, e.JnzRel32())
	}
	if source.digestFromRoot {
		emitFreezeRequireMemEqual(
			e, teardownRegRow, linuxX64MemoryPlanEntrySourceDigestOffset,
			freezeRegRoot, linuxX64MemoryRootConfigurationDigestOffset, fatal,
		)
	} else {
		emitFreezeRequireDigest(
			e, teardownRegRow, linuxX64MemoryPlanEntrySourceDigestOffset,
			source.digest(ctx.digests, ctx.regions), fatal,
		)
	}
	pointerOffset := uint32(0)
	if source.pointerOffset < 0 {
		// The root row is the last row of the plan.
		e.Emit(0x89, 0xe8) // mov eax, ebp
		e.AddEaxImm32(1)
		emitFreezeMem(e, false, 0x3b, 0, freezeRegMutable, linuxX64MemoryManifestEntryCountOffset)
		*fatal = append(*fatal, e.JnzRel32())
	} else {
		pointerOffset = uint32(source.pointerOffset)
	}
	e.Emit(0xc7, 0x44, 0x24, byte(teardownFramePointerOffset)) // mov dword [rsp+ptr], imm
	emitMemoryRuntimeUint32(e, pointerOffset)
}

// emitTeardownRevalidate re-authenticates the frozen identity after every
// failure and every completed batch while the root is still mapped: same
// main thread, standalone profile, same authority and plan pointers, the same
// TEARDOWN_MEMRT1 owner, the quiescing directory and the root flags.
func emitTeardownRevalidate(ctx memoryRuntimeLifecycleEmitter, fatal *[]int) {
	e := ctx.e
	e.MovEaxImm32(linuxSysGettid)
	e.Syscall()
	emitFreezeMem(e, false, 0x3b, 0, freezeRegAuthority, linuxX64MemoryLifecycleAuthorityMainTIDOffset)
	*fatal = append(*fatal, e.JnzRel32())
	emitFreezeMem(e, false, 0x3b, 0, freezeRegMutable, linuxX64MemoryManifestMainTIDOffset)
	*fatal = append(*fatal, e.JnzRel32())
	emitMemoryRuntimeRequireAuthorityProfile(e, ctx.relocs, fatal)
	emitFreezeRequireQword(
		e, freezeRegAuthority, linuxX64MemoryLifecycleAuthorityControlOffset,
		linuxX64MemoryLifecycleControlTeardown, fatal,
	)
	emitFreezeLoadRax(e, freezeRegRoot, linuxX64MemoryRootLifecycleAuthorityPtrOffset)
	emitSha256RRWide(e, 0x39, 0, freezeRegAuthority) // cmp rax, r13
	*fatal = append(*fatal, e.JnzRel32())
	emitFreezeLoadRax(e, freezeRegRoot, linuxX64MemoryRootTeardownPlanPtrOffset)
	emitSha256RRWide(e, 0x39, 0, freezeRegPlan) // cmp rax, r14
	*fatal = append(*fatal, e.JnzRel32())
	emitFreezeRequireDirectory(e, linuxX64MemoryTypedOwnerDirectoryQuiescingControl, fatal)
	emitFreezeLoadEax(e, freezeRegRoot, linuxX64MemoryRootFlagsOffset)
	e.Emit(0x25) // and eax, imm32
	emitMemoryRuntimeUint32(e, linuxX64MemoryTeardownRootRequiredFlags)
	e.CmpEaxImm32(linuxX64MemoryTeardownRootRequiredFlags)
	*fatal = append(*fatal, e.JnzRel32())
}

// emitTeardownRetry records an unmap failure: manifest and root errno, the
// pre-root retry budget, the single absolute CLOCK_MONOTONIC deadline
// (teardown_retry), then revalidation and reseal. rax holds the negative
// errno on entry.
func emitTeardownRetry(ctx memoryRuntimeLifecycleEmitter, fatal *[]int) {
	e := ctx.e
	e.NegEax()
	emitFreezeStoreEax(e, freezeRegMutable, linuxX64MemoryManifestLastErrnoOffset)
	emitFreezeStoreEax(e, freezeRegRoot, linuxX64MemoryRootTeardownLastErrnoOffset)
	emitFreezeMem(
		e, false, 0x83, 0, freezeRegAuthority,
		linuxX64MemoryLifecycleAuthorityPreRetryCountOffset,
	)
	e.Emit(0x01) // add dword [r13+pre_retry_count], 1
	emitFreezeLoadEax(e, freezeRegAuthority, linuxX64MemoryLifecycleAuthorityPreRetryCountOffset)
	emitFreezeMem(
		e, false, 0x3b, 0, freezeRegAuthority,
		linuxX64MemoryLifecycleAuthorityPreRetryMaxOffset,
	)
	*fatal = append(*fatal, emitTeardownJcc(e, teardownJa))
	e.MovEdiImm32(linuxClockMonotonic)
	e.Emit(0x48, 0x8d, 0x74, 0x24, byte(teardownFrameTimespec)) // lea rsi, [rsp+timespec]
	e.MovEaxImm32(linuxSysClockGettime)
	e.Syscall()
	e.TestRaxRax()
	*fatal = append(*fatal, e.JnzRel32())
	e.MovRaxFromRspDisp(teardownFrameTimespec)
	e.Emit(0x48, 0x69, 0xc0) // imul rax, rax, 1e9
	emitMemoryRuntimeUint32(e, 1_000_000_000)
	e.Emit(0x48, 0x03, 0x44, 0x24, byte(teardownFrameTimespec+8)) // add rax, [rsp+nsec]
	emitFreezeMem(
		e, true, 0x3b, 0, freezeRegAuthority,
		linuxX64MemoryLifecycleAuthorityLastClockOffset,
	)
	*fatal = append(*fatal, emitTeardownJcc(e, teardownJb)) // backward clock
	emitFreezeStoreRax(e, freezeRegAuthority, linuxX64MemoryLifecycleAuthorityLastClockOffset)
	emitFreezeMem(
		e, true, 0x3b, 0, freezeRegAuthority,
		linuxX64MemoryLifecycleAuthorityPreDeadlineOffset,
	)
	*fatal = append(*fatal, emitTeardownJcc(e, teardownJae)) // deadline reached
	emitTeardownRevalidate(ctx, fatal)
	emitTeardownReseal(ctx, true, fatal)
}

// emitTeardownAdvanceStage completes the current stage: completed bit, next
// stage, cursor 0, reseal. Callers guarantee the stage is not the root stage.
func emitTeardownAdvanceStage(ctx memoryRuntimeLifecycleEmitter, fatal *[]int) {
	e := ctx.e
	emitFreezeLoadEax(e, freezeRegMutable, linuxX64MemoryManifestStageOffset)
	e.TestEaxEax()
	notIslandAt := e.JnzRel32()
	// No retained backing may remain when its stage completes. The owner
	// mapping is sealed and stays unchanged until external-owner teardown.
	for _, offset := range []int{linuxX64MemoryRootIslandDebugReservedVirtualBytesOffset,
		linuxX64MemoryRootIslandDebugReservedMappingCountOffset,
		linuxX64MemoryRootIslandDebugRetainedVirtualBytesOffset,
		linuxX64MemoryRootIslandDebugRetainedMappingCountOffset} {
		emitFreezeRequireZero(e, freezeRegRoot, offset, 8, fatal)
	}
	patchMemoryRuntimeJump(e, notIslandAt, len(e.Buf))
	e.MovEcxEax()
	e.MovEaxImm32(1)
	e.Emit(0x48, 0xd3, 0xe0) // shl rax, cl
	emitFreezeMem(e, true, 0x09, 0, freezeRegMutable, linuxX64MemoryManifestStageBitmapOffset)
	emitFreezeMem(e, false, 0x83, 0, freezeRegMutable, linuxX64MemoryManifestStageOffset)
	e.Emit(0x01) // add dword [rbx+stage], 1
	emitFreezeStoreQword(e, freezeRegMutable, linuxX64MemoryManifestCursorOffset, 0)
	emitTeardownReseal(ctx, true, fatal)
}

// emitMemoryRuntimeShutdownFrozenPlan is the plan-driven half of
// __tetra_memory_shutdown_v2 (memory_shutdown, root_success, retry_policy):
// entered with r12 and r13 already pushed while the authority reads
// FROZEN_COORDINATOR1. It claims TEARDOWN_MEMRT1, authenticates the frozen
// state, walks the plan rows stage by stage with a resealed manifest before
// and after every munmap, unmaps the root last and publishes the terminal
// manifest from registers before ROOT_COMMIT_MEMRT1 -> ROOT_GONE_COORDINATOR1.
func emitMemoryRuntimeShutdownFrozenPlan(ctx memoryRuntimeLifecycleEmitter) {
	e := ctx.e
	var fatal []int
	e.PushRbx()
	e.PushRbp()
	e.PushR14()
	e.PushR15()
	e.SubRspImm32(teardownFrameBytes)
	emitMemoryRuntimeRootReloc(ctx.relocs, emitLinuxX64MemoryRootAddress(e))
	emitFreezeMovReg64(e, freezeRegRoot, freezeRegRdi)
	emitMemoryRuntimeLifecycleAuthorityToRax(e, ctx.relocs)
	emitFreezeMovReg64(e, freezeRegAuthority, 0)
	emitMemoryRuntimeLifecycleRegionToRax(e, ctx.relocs, linuxX64MemoryLifecyclePlanOffset)
	emitFreezeMovReg64(e, freezeRegPlan, 0)
	emitMemoryRuntimeLifecycleRegionToRax(e, ctx.relocs, linuxX64MemoryLifecycleMutableOffset)
	emitFreezeMovReg64(e, freezeRegMutable, 0)
	// Exactly one call: FROZEN_COORDINATOR1 -> TEARDOWN_MEMRT1. A duplicate
	// or reentrant call fails this CAS and dies.
	emitFreezeMovReg64(e, freezeRegRsi, freezeRegAuthority)
	emitTeardownTransition(
		e, linuxX64MemoryLifecycleControlFrozen, linuxX64MemoryLifecycleControlTeardown, &fatal,
	)
	emitTeardownAuthenticate(ctx, &fatal)
	e.Emit(0x31, 0xed) // xor ebp, ebp: unmap count

	// Stage loop: r15 = plan + header + rbp * entry bytes.
	stageLoopAt := len(e.Buf)
	emitFreezeMovReg64(e, teardownRegRow, freezeRegEntry)
	e.Emit(0x49, 0xc1, 0xe7, 0x07) // shl r15, 7
	emitSha256RRWide(e, 0x01, teardownRegRow, freezeRegPlan)
	e.Emit(0x49, 0x83, 0xc7, linuxX64MemoryPlanHeaderBytes) // add r15, header
	emitFreezeMem(e, false, 0x3b, 5, freezeRegMutable, linuxX64MemoryManifestEntryCountOffset)
	stageEmptyJumps := []int{emitTeardownJcc(e, teardownJae)}
	emitFreezeLoadEax(e, teardownRegRow, linuxX64MemoryPlanEntryStageOffset)
	emitFreezeMem(e, false, 0x3b, 0, freezeRegMutable, linuxX64MemoryManifestStageOffset)
	stageEmptyJumps = append(stageEmptyJumps, emitTeardownJcc(e, teardownJa))
	fatal = append(fatal, emitTeardownJcc(e, teardownJb))
	// Row shape shared by every stage.
	emitFreezeRequireDword(
		e, teardownRegRow, linuxX64MemoryPlanEntryABIOffset, linuxX64MemoryPlanEntryABIVersion, &fatal,
	)
	emitFreezeRequireDword(
		e, teardownRegRow, linuxX64MemoryPlanEntryBytesOffset, linuxX64MemoryPlanEntryBytes, &fatal,
	)
	emitFreezeRequireDword(e, teardownRegRow, linuxX64MemoryPlanEntryReservedOffset, 0, &fatal)
	// Only the retained-Island rows name an owner: every fixed arena and the
	// root carry a zero ordinal and a zero second identity word.
	emitFreezeLoadEax(e, teardownRegRow, linuxX64MemoryPlanEntryStageOffset)
	e.Emit(0x83, 0xf8, byte(linuxX64MemoryTeardownStageRetainedIsland)) // cmp eax, stage
	islandShapeAt := e.JzRel32()
	emitFreezeRequireDword(e, teardownRegRow, linuxX64MemoryPlanEntryOrdinalOffset, 0, &fatal)
	emitFreezeRequireZero(e, teardownRegRow, linuxX64MemoryPlanEntryIdentity1Offset, 8, &fatal)
	patchMemoryRuntimeJump(e, islandShapeAt, len(e.Buf))
	emitFreezeRequireMemEqual(
		e, teardownRegRow, linuxX64MemoryPlanEntryConfigDigestOffset,
		freezeRegRoot, linuxX64MemoryRootConfigurationDigestOffset, &fatal,
	)
	emitFreezeLoadEax(e, freezeRegMutable, linuxX64MemoryManifestStageOffset)
	e.Emit(0x8d, 0x48, linuxX64MemoryPlanEntrySourceKindStageDelta) // lea ecx, [rax+1]
	emitFreezeMem(e, false, 0x3b, 1, teardownRegRow, linuxX64MemoryPlanEntrySourceKindOffset)
	fatal = append(fatal, e.JnzRel32())
	sources := freezePlanEntrySources()
	dispatch := make([]int, len(sources))
	for i, source := range sources {
		e.Emit(0x83, 0xf8, byte(source.stage)) // cmp eax, stage
		dispatch[i] = emitTeardownJcc(e, teardownJe)
	}
	e.Emit(0x83, 0xf8, byte(linuxX64MemoryTeardownStageRetainedIsland)) // cmp eax, stage
	islandDispatchAt := emitTeardownJcc(e, teardownJe)
	fatal = append(fatal, e.JmpRel32())
	var unmapJumps []int
	for i, source := range sources {
		patchMemoryRuntimeJump(e, dispatch[i], len(e.Buf))
		emitTeardownRowCheck(ctx, source, &fatal)
		unmapJumps = append(unmapJumps, e.JmpRel32())
	}
	patchMemoryRuntimeJump(e, islandDispatchAt, len(e.Buf))
	emitTeardownIslandRowCheck(ctx, &fatal)
	unmapJumps = append(unmapJumps, e.JmpRel32())

	// Pre-syscall publication: cursor kind, root state, reseal.
	for _, at := range unmapJumps {
		patchMemoryRuntimeJump(e, at, len(e.Buf))
	}
	emitFreezeStoreDwordImm(
		e, freezeRegMutable, linuxX64MemoryManifestCursorKindOffset,
		linuxX64MemoryTeardownCursorKindArena,
	)
	emitFreezeMem(e, false, 0x81, 7, freezeRegMutable, linuxX64MemoryManifestStageOffset)
	emitMemoryRuntimeUint32(e, linuxX64MemoryTeardownStageRoot)
	notRootAt := e.JnzRel32()
	emitFreezeStoreDwordImm(
		e, freezeRegMutable, linuxX64MemoryManifestCursorKindOffset,
		linuxX64MemoryTeardownCursorKindRoot,
	)
	patchMemoryRuntimeJump(e, notRootAt, len(e.Buf))
	emitTeardownRequireRootState(e, &fatal)
	emitTeardownReseal(ctx, true, &fatal)
	emitFreezeMem(e, true, 0x8b, 7, teardownRegRow, linuxX64MemoryPlanEntryBaseOffset)
	emitFreezeMem(e, true, 0x8b, 6, teardownRegRow, linuxX64MemoryPlanEntryLengthOffset)
	e.MovEaxImm32(linuxSysMunmap)
	e.Syscall()
	e.TestRaxRax()
	successAt := e.JgeRel32()
	emitTeardownRetry(ctx, &fatal)
	patchMemoryRuntimeJump(e, e.JmpRel32(), stageLoopAt)

	// Success: first success releases QUIESCING3 -> TEARDOWN_RETRY4.
	patchMemoryRuntimeJump(e, successAt, len(e.Buf))
	emitTeardownIslandGovernorRelease(e)
	e.Emit(0x48, 0x85, 0xed) // test rbp, rbp
	notFirstAt := e.JnzRel32()
	e.MovEaxImm32(linuxX64MemoryRootStateQuiescing)
	e.MovR8dImm32(linuxX64MemoryRootStateTeardownRetry)
	e.Emit(0xf0, 0x45, 0x0f, 0xb1, 0x44, 0x24, linuxX64MemoryRootStateOffset)
	fatal = append(fatal, e.JnzRel32())
	patchMemoryRuntimeJump(e, notFirstAt, len(e.Buf))
	e.Emit(0x48, 0x83, 0xc5, 0x01) // add rbp, 1
	// Bounded internal batches: the unmap count never exceeds 17 batches of
	// 256 successes, whatever the plan claims.
	e.Emit(0x48, 0x81, 0xfd) // cmp rbp, imm32
	emitMemoryRuntimeUint32(
		e, linuxX64MemoryTeardownBatchSuccesses*linuxX64MemoryTeardownProductiveBatches,
	)
	fatal = append(fatal, emitTeardownJcc(e, teardownJa))
	emitFreezeMem(e, true, 0x89, 5, freezeRegMutable, linuxX64MemoryManifestUnmapCountOffset)
	emitFreezeMem(e, false, 0x81, 7, freezeRegMutable, linuxX64MemoryManifestStageOffset)
	emitMemoryRuntimeUint32(e, linuxX64MemoryTeardownStageRoot)
	rootGoneAt := e.JzRel32()
	// Non-root success: clear the root pointer, advance the cursor.
	e.Emit(0x8b, 0x44, 0x24, byte(teardownFramePointerOffset)) // mov eax, [rsp+ptr]
	e.Emit(0x85, 0xc0)                                         // test eax, eax
	noRootPointerAt := e.JzRel32()                             // retained-Island rows own none
	e.Emit(0x49, 0xc7, 0x04, 0x04, 0, 0, 0, 0)                 // mov qword [r12+rax], 0
	patchMemoryRuntimeJump(e, noRootPointerAt, len(e.Buf))
	emitFreezeMem(e, true, 0x83, 0, freezeRegMutable, linuxX64MemoryManifestCursorOffset)
	e.Emit(0x01) // add qword [rbx+cursor], 1
	emitFreezeStoreDwordImm(
		e, freezeRegMutable, linuxX64MemoryManifestCursorKindOffset,
		linuxX64MemoryTeardownCursorKindNone,
	)
	emitFreezeStoreDwordImm(e, freezeRegMutable, linuxX64MemoryManifestLastErrnoOffset, 0)
	// Batch boundary: revalidate the frozen identity after every 256
	// successes before the reseal that closes the batch.
	e.Emit(0xf7, 0xc5) // test ebp, imm32
	emitMemoryRuntimeUint32(e, linuxX64MemoryTeardownBatchSuccesses-1)
	notBoundaryAt := e.JnzRel32()
	emitTeardownRevalidate(ctx, &fatal)
	patchMemoryRuntimeJump(e, notBoundaryAt, len(e.Buf))
	// Last row of the stage? Same reseal sets the bit and advances.
	emitFreezeMem(e, false, 0x3b, 5, freezeRegMutable, linuxX64MemoryManifestEntryCountOffset)
	advanceJumps := []int{emitTeardownJcc(e, teardownJae)}
	e.Emit(0x49, 0x81, 0xc7) // add r15, entry bytes
	emitMemoryRuntimeUint32(e, linuxX64MemoryPlanEntryBytes)
	emitFreezeLoadEax(e, teardownRegRow, linuxX64MemoryPlanEntryStageOffset)
	emitFreezeMem(e, false, 0x3b, 0, freezeRegMutable, linuxX64MemoryManifestStageOffset)
	advanceJumps = append(advanceJumps, e.JnzRel32())
	emitTeardownReseal(ctx, true, &fatal)
	patchMemoryRuntimeJump(e, e.JmpRel32(), stageLoopAt)

	advanceAt := len(e.Buf)
	for _, at := range advanceJumps {
		patchMemoryRuntimeJump(e, at, advanceAt)
	}
	emitTeardownAdvanceStage(ctx, &fatal)
	patchMemoryRuntimeJump(e, e.JmpRel32(), stageLoopAt)

	// Empty stage: deterministic completion without a syscall; the root
	// stage is mandatory.
	for _, at := range stageEmptyJumps {
		patchMemoryRuntimeJump(e, at, len(e.Buf))
	}
	emitFreezeMem(e, false, 0x81, 7, freezeRegMutable, linuxX64MemoryManifestStageOffset)
	emitMemoryRuntimeUint32(e, linuxX64MemoryTeardownStageRoot)
	fatal = append(fatal, emitTeardownJcc(e, teardownJae))
	patchMemoryRuntimeJump(e, e.JmpRel32(), advanceAt)

	// Root gone: registers and lifecycle storage only.
	patchMemoryRuntimeJump(e, rootGoneAt, len(e.Buf))
	emitFreezeStoreQword(
		e, freezeRegMutable, linuxX64MemoryManifestStageBitmapOffset,
		linuxX64MemoryManifestStageBitmapTerminal,
	)
	emitFreezeStoreQword(e, freezeRegMutable, linuxX64MemoryManifestCursorOffset, 0)
	emitFreezeStoreDwordImm(
		e, freezeRegMutable, linuxX64MemoryManifestCursorKindOffset,
		linuxX64MemoryTeardownCursorKindNone,
	)
	emitFreezeStoreDwordImm(e, freezeRegMutable, linuxX64MemoryManifestLastErrnoOffset, 0)
	emitTeardownReseal(ctx, false, &fatal)
	emitFreezeMovReg64(e, freezeRegRsi, freezeRegAuthority)
	emitTeardownTransition(
		e, linuxX64MemoryLifecycleControlTeardown, linuxX64MemoryLifecycleControlRootCommit, &fatal,
	)
	emitTeardownTransition(
		e, linuxX64MemoryLifecycleControlRootCommit, linuxX64MemoryLifecycleControlRootGone, &fatal,
	)
	e.AddRspImm32(teardownFrameBytes)
	e.PopR15()
	e.PopR14()
	e.PopRbp()
	e.PopRbx()
	emitMemoryRuntimeShutdownReturn(e, runtimeabi.MemoryRuntimeV2StatusOK)

	fatalAt := len(e.Buf)
	for _, at := range fatal {
		patchMemoryRuntimeJump(e, at, fatalAt)
	}
	emitWorkerFatalDiagnostic(
		e,
		runtimeabi.MemoryRuntimeV2LifecycleTeardownFatalDiagnosticCode,
		runtimeabi.MemoryRuntimeV2LifecycleFatalMessage,
	)
}

// emitTeardownIslandRowCheck authenticates one retained-Island row at r15
// against the live typed-owner Island arena: the directory still names the
// arena, the owner row at the exact ordinal is still RETAINED, and every
// extent, generation and identity word in the plan is the one the owner row
// carries. The row owns no root pointer slot, so the frame records none.
func emitTeardownIslandRowCheck(ctx memoryRuntimeLifecycleEmitter, fatal *[]int) {
	e := ctx.e
	const entry = linuxX64MemoryRootIslandDirectoryEntryOffset
	emitFreezeRequireQword(e, freezeRegRoot, entry, uint64(1)<<32|2, fatal)
	emitFreezeLoadReg(e, freezeRegIslandRow, freezeRegRoot, entry+16)
	emitFreezeRequireRegNonzero(e, freezeRegIslandRow, fatal)
	emitFreezeRequireRegPageAligned(e, freezeRegIslandRow, fatal)
	emitFreezeLoadRegDword(
		e, freezeRegRax, teardownRegRow, linuxX64MemoryPlanEntryOrdinalOffset,
	)
	emitFreezeCmpRegImm32(e, freezeRegRax, linuxX64MemoryIslandRowCapacity)
	*fatal = append(*fatal, e.JaeRel32())
	emitFreezeShlRegImm8(e, freezeRegRax, 7)
	emitSha256RRWide(e, 0x01, freezeRegIslandRow, freezeRegRax) // add r10, rax
	emitFreezeRequireDword(
		e, freezeRegIslandRow, linuxX64MemoryIslandRowStateOffset,
		linuxX64MemoryIslandRowStateRetained, fatal,
	)
	emitFreezeLoadRegDword(
		e, freezeRegRax, freezeRegIslandRow, linuxX64MemoryIslandRowOrdinalOffset,
	)
	emitFreezeMem(e, false, 0x3b, 0, teardownRegRow, linuxX64MemoryPlanEntryOrdinalOffset)
	*fatal = append(*fatal, e.JnzRel32())
	for _, field := range []struct {
		rowOffset   int
		entryOffset int
	}{
		{linuxX64MemoryIslandRowBaseOffset, linuxX64MemoryPlanEntryBaseOffset},
		{linuxX64MemoryIslandRowMappingOffset, linuxX64MemoryPlanEntryLengthOffset},
		{linuxX64MemoryIslandRowGenerationOffset, linuxX64MemoryPlanEntryGenerationOffset},
		{linuxX64MemoryIslandRowSequenceOffset, linuxX64MemoryPlanEntryIdentity0Offset},
	} {
		emitFreezeLoadRax(e, freezeRegIslandRow, field.rowOffset)
		emitFreezeMem(e, true, 0x3b, 0, teardownRegRow, field.entryOffset)
		*fatal = append(*fatal, e.JnzRel32())
	}
	emitFreezeLoadRax(e, freezeRegIslandRow, linuxX64MemoryIslandRowHandleOffset)
	emitFreezeShlRegImm8(e, freezeRegRax, 16)
	emitFreezeLoadRegDword(
		e, freezeRegRdx, teardownRegRow, linuxX64MemoryPlanEntryOrdinalOffset,
	)
	emitSha256RRWide(e, 0x09, freezeRegRax, freezeRegRdx) // or rax, rdx
	emitFreezeMem(e, true, 0x3b, 0, teardownRegRow, linuxX64MemoryPlanEntryIdentity1Offset)
	*fatal = append(*fatal, e.JnzRel32())
	emitFreezeRequireMemEqual(
		e, teardownRegRow, linuxX64MemoryPlanEntrySourceDigestOffset,
		freezeRegRoot, linuxX64MemoryRootIslandLayoutDigestOffset, fatal,
	)
	emitFreezeLoadRax(e, teardownRegRow, linuxX64MemoryPlanEntryBaseOffset)
	emitFreezeRequireRegPageAligned(e, freezeRegRax, fatal)
	emitFreezeLoadRax(e, teardownRegRow, linuxX64MemoryPlanEntryLengthOffset)
	emitFreezeRequireRegNonzero(e, freezeRegRax, fatal)
	emitFreezeRequireRegPageAligned(e, freezeRegRax, fatal)
	emitTeardownIslandGovernorCheck(e, fatal)
	e.Emit(0xc7, 0x44, 0x24, byte(teardownFramePointerOffset)) // mov dword [rsp+ptr], 0
	emitMemoryRuntimeUint32(e, 0)
}

// Each retained munmap owns one mapping credit and exactly its mapped extent.
// Check the paired counters before the syscall; a failed syscall changes none.
func emitTeardownIslandGovernorCheck(e *x64.Emitter, fatal *[]int) {
	emitFreezeLoadRax(e, freezeRegRoot, linuxX64MemoryRootIslandDebugRetainedMappingCountOffset)
	emitFreezeRequireRegNonzero(e, freezeRegRax, fatal)
	emitFreezeMem(e, true, 0x3b, 0, freezeRegRoot,
		linuxX64MemoryRootIslandDebugReservedMappingCountOffset)
	*fatal = append(*fatal, e.JnzRel32())
	emitFreezeLoadRax(e, freezeRegRoot, linuxX64MemoryRootIslandDebugRetainedVirtualBytesOffset)
	emitFreezeMem(e, true, 0x3b, 0, freezeRegRoot,
		linuxX64MemoryRootIslandDebugReservedVirtualBytesOffset)
	*fatal = append(*fatal, e.JnzRel32())
	emitFreezeMem(e, true, 0x3b, 0, teardownRegRow, linuxX64MemoryPlanEntryLengthOffset)
	*fatal = append(*fatal, emitTeardownJcc(e, teardownJb))
}

// The successful syscall is the commit point. Debit once without touching the
// now-unmapped backing or the sealed owner. The frozen plan and cursor remain
// the retry authority, so later stages cannot repeat this release.
func emitTeardownIslandGovernorRelease(e *x64.Emitter) {
	emitFreezeLoadEax(e, teardownRegRow, linuxX64MemoryPlanEntryStageOffset)
	e.TestEaxEax()
	notIslandAt := e.JnzRel32()
	for _, offset := range []int{linuxX64MemoryRootIslandDebugReservedMappingCountOffset,
		linuxX64MemoryRootIslandDebugRetainedMappingCountOffset} {
		emitFreezeMem(e, true, 0x83, 5, freezeRegRoot, offset) // sub qword [root+offset],1
		e.Emit(1)
	}
	emitFreezeLoadRax(e, teardownRegRow, linuxX64MemoryPlanEntryLengthOffset)
	for _, offset := range []int{linuxX64MemoryRootIslandDebugReservedVirtualBytesOffset,
		linuxX64MemoryRootIslandDebugRetainedVirtualBytesOffset} {
		emitFreezeMem(e, true, 0x29, 0, freezeRegRoot, offset) // sub [root+offset],rax
	}
	patchMemoryRuntimeJump(e, notIslandAt, len(e.Buf))
}
