package memrt

import (
	"tetra_language/compiler/internal/backend/x64"
	"tetra_language/compiler/internal/format/tobj"
	"tetra_language/compiler/internal/runtimeabi"
)

// linuxX64MemoryFreezeTeardownPlanSymbol is the hidden private freeze
// transaction of tetra.memrt.lifecycle-binding.v1: SysV, no arguments,
// rax = packed MemrtStatusV2. The generated coordinator calls it exactly once
// after the final trim while the authority is QUIESCING_COORDINATOR1.
const linuxX64MemoryFreezeTeardownPlanSymbol = runtimeabi.MemoryRuntimeFreezeTeardownPlanV5Symbol

// MemoryTeardownPlanV5 header and MemrtTeardownEntryIdentityV1 layout.
const (
	linuxX64MemoryPlanABIVersion             = 5
	linuxX64MemoryPlanHeaderBytes            = 64
	linuxX64MemoryPlanHeaderABIOffset        = 0
	linuxX64MemoryPlanHeaderBytesOffset      = 4
	linuxX64MemoryPlanHeaderEntryCountOffset = 8
	linuxX64MemoryPlanHeaderSerializedOffset = 12
	linuxX64MemoryPlanHeaderRootGenOffset    = 16
	linuxX64MemoryPlanHeaderLifecycleOffset  = 24
	linuxX64MemoryPlanHeaderConfigOffset     = 32

	linuxX64MemoryPlanEntryBytes                = 128
	linuxX64MemoryPlanEntryABIVersion           = 1
	linuxX64MemoryPlanEntryABIOffset            = 0
	linuxX64MemoryPlanEntryBytesOffset          = 4
	linuxX64MemoryPlanEntryStageOffset          = 8
	linuxX64MemoryPlanEntryOrdinalOffset        = 12
	linuxX64MemoryPlanEntryBaseOffset           = 16
	linuxX64MemoryPlanEntryLengthOffset         = 24
	linuxX64MemoryPlanEntryGenerationOffset     = 32
	linuxX64MemoryPlanEntrySourceKindOffset     = 40
	linuxX64MemoryPlanEntryReservedOffset       = 44
	linuxX64MemoryPlanEntryConfigDigestOffset   = 48
	linuxX64MemoryPlanEntrySourceDigestOffset   = 80
	linuxX64MemoryPlanEntryIdentity0Offset      = 112
	linuxX64MemoryPlanEntryIdentity1Offset      = 120
	linuxX64MemoryPlanEntrySourceKindStageDelta = 1
	linuxX64MemoryPlanMandatoryEntryCount       = 2
)

// Teardown stages (source kind = stage + 1).
const (
	linuxX64MemoryTeardownStageRetainedIsland     = 0
	linuxX64MemoryTeardownStageAllocatorAuthority = 1
	linuxX64MemoryTeardownStageRemoteArena        = 2
	linuxX64MemoryTeardownStageWorkerArena        = 3
	linuxX64MemoryTeardownStageDomainArena        = 4
	linuxX64MemoryTeardownStagePageMapArena       = 5
	linuxX64MemoryTeardownStageDirectMetadata     = 6
	linuxX64MemoryTeardownStageSpanBlockArena     = 7
	linuxX64MemoryTeardownStageRoot               = 8
)

// MemoryTeardownManifestV5 (160 bytes at mutable offset 0, digest at 160).
const (
	linuxX64MemoryManifestABIVersion          = 5
	linuxX64MemoryManifestBytes               = 160
	linuxX64MemoryManifestABIOffset           = 0
	linuxX64MemoryManifestBytesOffset         = 4
	linuxX64MemoryManifestLifecycleGenOffset  = 8
	linuxX64MemoryManifestGenerationOffset    = 16
	linuxX64MemoryManifestMainTIDOffset       = 24
	linuxX64MemoryManifestProfileOffset       = 28
	linuxX64MemoryManifestKernelHandleOffset  = 32
	linuxX64MemoryManifestRootGenOffset       = 40
	linuxX64MemoryManifestPlanDigestOffset    = 48
	linuxX64MemoryManifestStageBitmapOffset   = 80
	linuxX64MemoryManifestCursorOffset        = 88
	linuxX64MemoryManifestUnmapCountOffset    = 96
	linuxX64MemoryManifestLastErrnoOffset     = 104
	linuxX64MemoryManifestStageOffset         = 108
	linuxX64MemoryManifestCursorKindOffset    = 112
	linuxX64MemoryManifestEntryCountOffset    = 116
	linuxX64MemoryManifestRouteDigestOffset   = 120
	linuxX64MemoryManifestReservedOffset      = 152
	linuxX64MemoryManifestDigestMutableOffset = 160
	linuxX64MemoryManifestGenerationInitial   = 1
)

// MemrtFreezePlanReceiptV1 (128 bytes at evidence offset 0).
const (
	linuxX64MemoryFreezeReceiptBytes            = 128
	linuxX64MemoryFreezeReceiptABIVersion       = 1
	linuxX64MemoryFreezeReceiptABIOffset        = 0
	linuxX64MemoryFreezeReceiptBytesOffset      = 4
	linuxX64MemoryFreezeReceiptLifecycleOffset  = 8
	linuxX64MemoryFreezeReceiptRootGenOffset    = 16
	linuxX64MemoryFreezeReceiptEntryCountOffset = 24
	linuxX64MemoryFreezeReceiptSerializedOffset = 28
	linuxX64MemoryFreezeReceiptPlanDigestOffset = 32
	linuxX64MemoryFreezeReceiptConfigOffset     = 64
	linuxX64MemoryFreezeReceiptPlanBaseOffset   = 96
	linuxX64MemoryFreezeReceiptLogicalOffset    = 104
	linuxX64MemoryFreezeReceiptExtentOffset     = 112
	linuxX64MemoryFreezeReceiptFlagsOffset      = 120
	linuxX64MemoryFreezeReceiptReservedOffset   = 124
	linuxX64MemoryFreezeReceiptFlagReadOnly     = 1
)

const (
	linuxX64MemoryLifecycleRetryMax            = 64
	linuxX64MemoryLifecycleDeadlineNanoseconds = 30_000_000_000
	linuxSysClockGettime                       = 228
	linuxClockMonotonic                        = 1
	linuxProtRead                              = 1
)

// Freeze frame: 64 live bytes for the timespec, entry count and digest
// scratch, then the seven retained-Island scan counters, plus 8 bytes of ABI
// padding. Six callee-saved pushes preserve the entry alignment, so the
// 136-byte allocation aligns rsp before SHA-256 calls exactly as the 72-byte
// one did (both are 8 modulo 16).
const (
	freezeFrameBytes      = 136
	freezeFrameTimespec   = 0
	freezeFrameEntryCount = 16
	freezeFrameDigest     = 32

	freezeFrameIslandRetainedCount = 64
	freezeFrameIslandRetainedBytes = 72
	freezeFrameIslandFreeCount     = 80
	freezeFrameIslandRetiredCount  = 88
	freezeFrameIslandOwnerOrdinal  = 96
	freezeFrameIslandVirginCursor  = 104
	freezeFrameIslandHeader        = 112
	freezeFrameIslandCounterBytes  = 56
)

// Freeze register roles: r12 root, r13 authority, r14 plan, r15 evidence,
// rbx mutable, rbp plan entry cursor.
const (
	freezeRegRoot      sha256Reg = 12
	freezeRegAuthority sha256Reg = 13
	freezeRegPlan      sha256Reg = 14
	freezeRegEvidence  sha256Reg = 15
	freezeRegMutable   sha256Reg = 3
	freezeRegEntry     sha256Reg = 5
	freezeRegRsp       sha256Reg = 4
	freezeRegRsi       sha256Reg = 6
	freezeRegRdi       sha256Reg = 7
)

// emitFreezeMem emits "op reg, [base+disp32]" for a register or a /digit
// group opcode. wide selects REX.W.
func emitFreezeMem(e *x64.Emitter, wide bool, op byte, reg byte, base sha256Reg, disp int) {
	rex := byte(0)
	if wide {
		rex |= 0x48
	}
	if reg >= 8 {
		rex |= 0x44
	}
	if base >= 8 {
		rex |= 0x41
	}
	if rex != 0 {
		e.Emit(rex)
	}
	e.Emit(op, 0x80|(reg&7)<<3|byte(base&7))
	if base&7 == 4 {
		e.Emit(0x24)
	}
	emitSha256Disp32(e, disp)
}

func emitFreezeLoadRax(e *x64.Emitter, base sha256Reg, disp int) {
	emitFreezeMem(e, true, 0x8b, 0, base, disp) // mov rax, [base+disp]
}

func emitFreezeStoreRax(e *x64.Emitter, base sha256Reg, disp int) {
	emitFreezeMem(e, true, 0x89, 0, base, disp) // mov [base+disp], rax
}

func emitFreezeLoadEax(e *x64.Emitter, base sha256Reg, disp int) {
	emitFreezeMem(e, false, 0x8b, 0, base, disp) // mov eax, [base+disp]
}

func emitFreezeStoreEax(e *x64.Emitter, base sha256Reg, disp int) {
	emitFreezeMem(e, false, 0x89, 0, base, disp) // mov [base+disp], eax
}

func emitFreezeStoreDwordImm(e *x64.Emitter, base sha256Reg, disp int, value uint32) {
	emitFreezeMem(e, false, 0xc7, 0, base, disp) // mov dword [base+disp], imm32
	emitMemoryRuntimeUint32(e, value)
}

// emitFreezeStoreQword stores an arbitrary 64-bit immediate through rax.
func emitFreezeStoreQword(e *x64.Emitter, base sha256Reg, disp int, value uint64) {
	emitMemoryRuntimeMovabsRax(e, value)
	emitFreezeStoreRax(e, base, disp)
}

// emitFreezeCopy copies bytes (a multiple of 8) between two bases via rax.
func emitFreezeCopy(e *x64.Emitter, dst sha256Reg, dstOff int, src sha256Reg, srcOff, n int) {
	for i := 0; i < n; i += 8 {
		emitFreezeLoadRax(e, src, srcOff+i)
		emitFreezeStoreRax(e, dst, dstOff+i)
	}
}

func emitFreezeZero(e *x64.Emitter, base sha256Reg, off, n int) {
	e.XorEaxEax()
	for i := 0; i < n; i += 8 {
		emitFreezeStoreRax(e, base, off+i)
	}
}

// emitFreezeRequireQword appends a fatal jump unless [base+disp] == value.
func emitFreezeRequireQword(
	e *x64.Emitter, base sha256Reg, disp int, value uint64, fatal *[]int,
) {
	emitMemoryRuntimeMovabsRax(e, value)
	emitFreezeMem(e, true, 0x39, 0, base, disp) // cmp [base+disp], rax
	*fatal = append(*fatal, e.JnzRel32())
}

// emitFreezeRequireDword appends a fatal jump unless dword [base+disp] == value.
func emitFreezeRequireDword(
	e *x64.Emitter, base sha256Reg, disp int, value uint32, fatal *[]int,
) {
	emitFreezeMem(e, false, 0x81, 7, base, disp) // cmp dword [base+disp], imm32
	emitMemoryRuntimeUint32(e, value)
	*fatal = append(*fatal, e.JnzRel32())
}

func emitFreezeRequireZero(e *x64.Emitter, base sha256Reg, off, n int, fatal *[]int) {
	for i := 0; i < n; i += 8 {
		emitFreezeMem(e, true, 0x83, 7, base, off+i) // cmp qword [base+off], 0
		e.Emit(0x00)
		*fatal = append(*fatal, e.JnzRel32())
	}
}

func emitFreezeRequireDigest(
	e *x64.Emitter, base sha256Reg, disp int, digest [32]byte, fatal *[]int,
) {
	for word := 0; word < 4; word++ {
		var value uint64
		for i := 0; i < 8; i++ {
			value |= uint64(digest[word*8+i]) << (8 * i)
		}
		emitFreezeRequireQword(e, base, disp+word*8, value, fatal)
	}
}

// emitFreezeRequireMemEqual appends a fatal jump unless the two 32-byte
// regions are identical.
func emitFreezeRequireMemEqual(
	e *x64.Emitter, a sha256Reg, aOff int, b sha256Reg, bOff int, fatal *[]int,
) {
	for i := 0; i < 32; i += 8 {
		emitFreezeLoadRax(e, a, aOff+i)
		emitFreezeMem(e, true, 0x3b, 0, b, bOff+i) // cmp rax, [b+off]
		*fatal = append(*fatal, e.JnzRel32())
	}
}

// emitFreezeRequireRootPredicate checks the read-only final-trim predicate
// projected onto the live provider: the root state, every root counter and
// the typed-owner directory control.
func emitFreezeRequireRootPredicate(e *x64.Emitter, rootState uint32, fatal *[]int) {
	emitFreezeRequireDword(e, freezeRegRoot, linuxX64MemoryRootStateOffset, rootState, fatal)
	for _, offset := range []int{
		linuxX64MemoryRootWorkerCountOffset,
		linuxX64MemoryRootLiveCountOffset,
		linuxX64MemoryRootLiveLogicalBytesOffset,
		linuxX64MemoryRootRemoteCountOffset,
		linuxX64MemoryRootRemoteLogicalBytesOffset,
		linuxX64MemoryRootNonprocessCountOffset,
	} {
		emitFreezeRequireZero(e, freezeRegRoot, offset, 8, fatal)
	}
}

func emitFreezeRequireDirectory(e *x64.Emitter, control uint64, fatal *[]int) {
	emitFreezeRequireQword(
		e,
		freezeRegRoot,
		linuxX64MemoryRootTypedOwnerDirectoryOffset+linuxX64MemoryTypedOwnerDirectoryControlOffset,
		control,
		fatal,
	)
}

// emitFreezeCallSha256 hashes n bytes at base into the frame digest slot.
func emitFreezeCallSha256(ctx memoryRuntimeLifecycleEmitter, base sha256Reg, n int) {
	emitLifecycleCallSha256(ctx, base, n, freezeFrameDigest)
}

// emitLifecycleCallSha256 hashes n bytes at base into [rsp+digestDisp8].
func emitLifecycleCallSha256(
	ctx memoryRuntimeLifecycleEmitter, base sha256Reg, n int, digestDisp8 int,
) {
	e := ctx.e
	emitFreezeMovReg64(e, freezeRegRdi, base)
	e.MovEsiImm32(uint32(n))
	e.Emit(0x48, 0x8d, 0x54, 0x24, byte(digestDisp8)) // lea rdx, [rsp+digest]
	at := e.CallRel32()
	*ctx.relocs = append(*ctx.relocs, tobj.Reloc{
		Kind: tobj.RelocCallRel32, At: uint32(at), Name: linuxX64MemorySha256Symbol,
	})
}

// emitFreezeMovReg64 emits mov dst, src for 64-bit registers.
func emitFreezeMovReg64(e *x64.Emitter, dst, src sha256Reg) {
	rex := byte(0x48)
	if src >= 8 {
		rex |= 0x04
	}
	if dst >= 8 {
		rex |= 0x01
	}
	e.Emit(rex, 0x89, 0xc0|byte(src&7)<<3|byte(dst&7))
}

func emitFreezeJbRel32(e *x64.Emitter) int {
	e.Emit(0x0f, 0x82, 0x00, 0x00, 0x00, 0x00)
	return len(e.Buf) - 4
}

// emitFreezeRequireCandidateDisjointFromExtent rejects a candidate extent in
// rax with its checked exclusive end in rcx when it overlaps one fixed live
// extent. Adjacent extents are permitted. It clobbers rdi.
func emitFreezeRequireCandidateDisjointFromExtent(
	e *x64.Emitter, extentBase sha256Reg, extentLength int32, fatal *[]int,
) {
	emitFreezeMovReg64(e, freezeRegRdi, extentBase)
	e.AddRdiImm32(extentLength)
	*fatal = append(*fatal, emitFreezeJbRel32(e))
	// [candidate, candidateEnd) and [extent, extentEnd) are disjoint exactly
	// when candidate >= extentEnd or extent >= candidateEnd.
	emitSha256RRWide(e, 0x39, 0, freezeRegRdi) // cmp rax, rdi
	candidateAfter := e.JaeRel32()
	emitSha256RRWide(e, 0x39, extentBase, 1) // cmp extentBase, rcx
	extentAfter := e.JaeRel32()
	*fatal = append(*fatal, e.JmpRel32())
	noOverlapAt := len(e.Buf)
	patchMemoryRuntimeJump(e, candidateAfter, noOverlapAt)
	patchMemoryRuntimeJump(e, extentAfter, noOverlapAt)
}

// emitFreezeRequireCandidateDisjointFromPlan rejects a candidate extent in
// rax with its checked exclusive end in rcx when it overlaps any row already
// emitted in the plan. It also treats a malformed prior row as fatal. It
// clobbers rdx, rsi and rdi.
func emitFreezeRequireCandidateDisjointFromPlan(e *x64.Emitter, fatal *[]int) {
	emitFreezeMovReg64(e, 2, freezeRegPlan) // mov rdx, r14
	e.AddRdxImm32(linuxX64MemoryPlanHeaderBytes)
	scanAt := len(e.Buf)
	emitSha256RRWide(e, 0x39, 2, freezeRegEntry) // cmp rdx, rbp
	doneAt := e.JzRel32()
	emitFreezeMem(e, true, 0x8b, 6, 2, linuxX64MemoryPlanEntryBaseOffset) // mov rsi, [rdx+base]
	emitFreezeMovReg64(e, freezeRegRdi, freezeRegRsi)
	emitFreezeMem(e, true, 0x03, 7, 2, linuxX64MemoryPlanEntryLengthOffset) // add rdi, [rdx+length]
	*fatal = append(*fatal, emitFreezeJbRel32(e))
	emitSha256RRWide(e, 0x39, 0, freezeRegRdi) // cmp rax, rdi
	candidateAfter := e.JaeRel32()
	emitSha256RRWide(e, 0x39, freezeRegRsi, 1) // cmp rsi, rcx
	priorAfter := e.JaeRel32()
	*fatal = append(*fatal, e.JmpRel32())
	noOverlapAt := len(e.Buf)
	patchMemoryRuntimeJump(e, candidateAfter, noOverlapAt)
	patchMemoryRuntimeJump(e, priorAfter, noOverlapAt)
	e.AddRdxImm32(linuxX64MemoryPlanEntryBytes)
	loopAt := e.JmpRel32()
	patchMemoryRuntimeJump(e, loopAt, scanAt)
	patchMemoryRuntimeJump(e, doneAt, len(e.Buf))
}

// emitFreezeRequirePlanExtent validates `teardown_plan_entry_extent` for the
// candidate base in rax before its row is written. All currently supported
// profiles have no external VMA at this point; the authenticated profile gate
// rejects every other profile before this routine runs.
func emitFreezeRequirePlanExtent(
	e *x64.Emitter, length uint64, fatal *[]int,
) {
	// candidateEnd uses add r64, imm32. The immediate is sign-extended, so a
	// zero or value above MaxInt32 would generate a different interval check.
	if length == 0 || length > 1<<31-1 {
		panic("MEMRT2011 freeze plan extent length is not a positive imm32")
	}
	e.TestRaxRax()
	*fatal = append(*fatal, e.JzRel32())
	emitFreezeMovReg64(e, 1, 0) // mov rcx, rax
	e.Emit(0x48, 0x81, 0xc1)    // add rcx, imm32
	emitMemoryRuntimeUint32(e, uint32(length))
	*fatal = append(*fatal, emitFreezeJbRel32(e))
	// The lifecycle control, evidence and plan pages remain live through
	// process exit. Every teardown row must be disjoint from all three.
	emitFreezeRequireCandidateDisjointFromExtent(
		e, freezeRegAuthority, linuxX64MemoryLifecycleControlPageBytes, fatal,
	)
	emitFreezeRequireCandidateDisjointFromExtent(
		e, freezeRegEvidence, linuxX64MemoryLifecycleEvidencePageBytes, fatal,
	)
	emitFreezeRequireCandidateDisjointFromExtent(
		e, freezeRegPlan, linuxX64MemoryLifecyclePlanPageBytes, fatal,
	)
	emitFreezeRequireCandidateDisjointFromPlan(e, fatal)
}

// freezePlanEntrySource describes one fixed teardown stage.
type freezePlanEntrySource struct {
	stage         int
	mandatory     bool
	pointerOffset int // root offset of the mapping pointer; -1 = root itself
	length        uint64
	generation    int // root offset of the generation; -1 = root generation
	digest        func(memoryRootLeafDigests, memoryRuntimeLifecycleRegions) [32]byte
	// digestFromRoot takes the source digest from the root's configuration
	// mirror instead of a build-time value, because the teardown
	// configuration is a link-time record memrt never images itself.
	digestFromRoot bool
	identity0      int // root offset of a u64 identity; -1 = immediate
	identity0Imm   uint64
	// freeze_optional_membership: absent pointers require these root
	// qwords to be zero; present pointers require these to be nonzero.
	absentZero     []int
	presentNonzero []int
}

func freezePlanEntrySources() []freezePlanEntrySource {
	return []freezePlanEntrySource{
		{
			stage:         linuxX64MemoryTeardownStageAllocatorAuthority,
			mandatory:     true,
			pointerOffset: linuxX64MemoryRootAllocatorAuthorityArenaOffset,
			length:        linuxX64MemoryRootAllocatorAuthorityArenaSize,
			generation:    linuxX64MemoryRootAllocatorAuthorityArenaGenerationOffset,
			digest: func(d memoryRootLeafDigests, _ memoryRuntimeLifecycleRegions) [32]byte {
				return d.allocatorAuthority
			},
			identity0:    -1,
			identity0Imm: 65536,
		},
		{
			stage:         linuxX64MemoryTeardownStageRemoteArena,
			pointerOffset: linuxX64MemoryRootRemoteArenaOffset,
			length:        linuxX64MemoryRemoteArenaBytes,
			generation:    -1,
			digest: func(memoryRootLeafDigests, memoryRuntimeLifecycleRegions) [32]byte {
				return runtimeabi.MemoryRuntimeRemoteRouteLayoutDigestV1()
			},
			identity0:    -1,
			identity0Imm: linuxX64MemoryRemoteArenaBytes,
			absentZero: []int{
				linuxX64MemoryRootRemoteCountOffset, linuxX64MemoryRootRemoteLogicalBytesOffset,
			},
		},
		{
			stage:          linuxX64MemoryTeardownStageWorkerArena,
			pointerOffset:  linuxX64MemoryRootWorkerArenaOffset,
			length:         linuxX64MemoryWorkerArenaBytes,
			generation:     linuxX64MemoryRootWorkerGenerationOffset,
			digestFromRoot: true,
			identity0:      linuxX64MemoryRootWorkerCountOffset,
			absentZero: []int{
				linuxX64MemoryRootWorkerGenerationOffset, linuxX64MemoryRootWorkerCountOffset,
			},
			presentNonzero: []int{linuxX64MemoryRootWorkerGenerationOffset},
		},
		{
			stage:         linuxX64MemoryTeardownStageDomainArena,
			pointerOffset: linuxX64MemoryRootDomainArenaOffset,
			length:        linuxX64MemoryDomainArenaBytes,
			generation:    linuxX64MemoryRootDomainArenaGenerationOffset,
			digest: func(d memoryRootLeafDigests, _ memoryRuntimeLifecycleRegions) [32]byte {
				return d.domainOwner
			},
			identity0:    -1,
			identity0Imm: 65536,
			absentZero: []int{
				linuxX64MemoryRootDomainArenaGenerationOffset,
				linuxX64MemoryRootNonprocessCountOffset,
			},
			presentNonzero: []int{linuxX64MemoryRootDomainArenaGenerationOffset},
		},
		{
			stage:          linuxX64MemoryTeardownStagePageMapArena,
			pointerOffset:  linuxX64MemoryRootPageMapArenaOffset,
			length:         linuxX64MemoryPageMapArenaBytes,
			generation:     -1,
			digestFromRoot: true,
			identity0:      linuxX64MemoryRootPageMapNodeCountOffset,
			absentZero:     []int{linuxX64MemoryRootPageMapNodeCountOffset},
			presentNonzero: []int{linuxX64MemoryRootPageMapNodeCountOffset},
		},
		{
			stage:          linuxX64MemoryTeardownStageDirectMetadata,
			pointerOffset:  linuxX64MemoryRootDirectMetadataOffset,
			length:         linuxX64MemoryDirectMetadataArenaBytes,
			generation:     linuxX64MemoryRootDirectEpochOffset,
			digestFromRoot: true,
			identity0:      linuxX64MemoryRootDirectIssuedOffset,
			absentZero: []int{
				linuxX64MemoryRootDirectIssuedOffset, linuxX64MemoryRootDirectEpochOffset,
			},
		},
		{
			stage:          linuxX64MemoryTeardownStageSpanBlockArena,
			pointerOffset:  linuxX64MemoryRootSpanBlockArenaOffset,
			length:         linuxX64MemorySpanBlockArenaBytes,
			generation:     -1,
			digestFromRoot: true,
			identity0:      linuxX64MemoryRootSpanIssuedOffset,
			absentZero:     []int{linuxX64MemoryRootSpanIssuedOffset},
		},
		{
			stage:         linuxX64MemoryTeardownStageRoot,
			mandatory:     true,
			pointerOffset: -1,
			length:        linuxX64MemoryRootBytes,
			generation:    -1,
			digest: func(d memoryRootLeafDigests, _ memoryRuntimeLifecycleRegions) [32]byte {
				return d.processRoot
			},
			identity0: linuxX64MemoryRootLifecycleGenerationOffset,
		},
	}
}

// emitFreezePlanEntry appends one MemrtTeardownEntryIdentityV1 row at rbp
// when its mapping is present; rax holds the base on entry to the store.
func emitFreezePlanEntry(
	ctx memoryRuntimeLifecycleEmitter, source freezePlanEntrySource, fatal *[]int,
) {
	e := ctx.e
	var skipAt int
	if source.pointerOffset < 0 {
		emitFreezeMovReg64(e, 0, freezeRegRoot) // mov rax, r12
	} else {
		emitFreezeLoadRax(e, freezeRegRoot, source.pointerOffset)
		e.TestRaxRax()
		if source.mandatory {
			*fatal = append(*fatal, e.JzRel32())
		} else {
			presentAt := e.JnzRel32()
			for _, offset := range source.absentZero {
				emitFreezeRequireZero(e, freezeRegRoot, offset, 8, fatal)
			}
			skipAt = e.JmpRel32()
			patchMemoryRuntimeJump(e, presentAt, len(e.Buf))
			for _, offset := range source.presentNonzero {
				emitFreezeMem(e, true, 0x83, 7, freezeRegRoot, offset) // cmp qword, 0
				e.Emit(0x00)
				*fatal = append(*fatal, e.JzRel32())
			}
			emitFreezeLoadRax(e, freezeRegRoot, source.pointerOffset)
		}
	}
	e.Emit(0x48, 0xa9, 0xff, 0x0f, 0x00, 0x00) // test rax, 4095
	*fatal = append(*fatal, e.JnzRel32())
	emitFreezeRequirePlanExtent(e, source.length, fatal)
	emitFreezeStoreRax(e, freezeRegEntry, linuxX64MemoryPlanEntryBaseOffset)
	emitFreezeStoreDwordImm(
		e, freezeRegEntry, linuxX64MemoryPlanEntryABIOffset, linuxX64MemoryPlanEntryABIVersion,
	)
	emitFreezeStoreDwordImm(
		e, freezeRegEntry, linuxX64MemoryPlanEntryBytesOffset, linuxX64MemoryPlanEntryBytes,
	)
	emitFreezeStoreDwordImm(
		e, freezeRegEntry, linuxX64MemoryPlanEntryStageOffset, uint32(source.stage),
	)
	emitFreezeStoreDwordImm(e, freezeRegEntry, linuxX64MemoryPlanEntryOrdinalOffset, 0)
	emitFreezeStoreQword(e, freezeRegEntry, linuxX64MemoryPlanEntryLengthOffset, source.length)
	if source.generation < 0 {
		emitFreezeLoadRax(e, freezeRegRoot, linuxX64MemoryRootGenerationOffset)
	} else {
		emitFreezeLoadRax(e, freezeRegRoot, source.generation)
	}
	emitFreezeStoreRax(e, freezeRegEntry, linuxX64MemoryPlanEntryGenerationOffset)
	emitFreezeStoreDwordImm(
		e,
		freezeRegEntry,
		linuxX64MemoryPlanEntrySourceKindOffset,
		uint32(source.stage+linuxX64MemoryPlanEntrySourceKindStageDelta),
	)
	emitFreezeStoreDwordImm(e, freezeRegEntry, linuxX64MemoryPlanEntryReservedOffset, 0)
	emitFreezeCopy(
		e,
		freezeRegEntry, linuxX64MemoryPlanEntryConfigDigestOffset,
		freezeRegRoot, linuxX64MemoryRootConfigurationDigestOffset, 32,
	)
	if source.digestFromRoot {
		emitFreezeCopy(
			e,
			freezeRegEntry, linuxX64MemoryPlanEntrySourceDigestOffset,
			freezeRegRoot, linuxX64MemoryRootConfigurationDigestOffset, 32,
		)
	} else {
		digest := source.digest(ctx.digests, ctx.regions)
		for word := 0; word < 4; word++ {
			var value uint64
			for i := 0; i < 8; i++ {
				value |= uint64(digest[word*8+i]) << (8 * i)
			}
			emitFreezeStoreQword(
				e, freezeRegEntry, linuxX64MemoryPlanEntrySourceDigestOffset+word*8, value,
			)
		}
	}
	if source.identity0 < 0 {
		emitFreezeStoreQword(
			e, freezeRegEntry, linuxX64MemoryPlanEntryIdentity0Offset, source.identity0Imm,
		)
	} else {
		emitFreezeLoadRax(e, freezeRegRoot, source.identity0)
		emitFreezeStoreRax(e, freezeRegEntry, linuxX64MemoryPlanEntryIdentity0Offset)
	}
	emitFreezeStoreQword(e, freezeRegEntry, linuxX64MemoryPlanEntryIdentity1Offset, 0)
	e.Emit(0x48, 0x81, 0xc5) // add rbp, imm32
	emitMemoryRuntimeUint32(e, linuxX64MemoryPlanEntryBytes)
	e.Emit(0xff, 0x44, 0x24, byte(freezeFrameEntryCount)) // inc dword [rsp+count]
	if source.pointerOffset >= 0 && !source.mandatory {
		patchMemoryRuntimeJump(e, skipAt, len(e.Buf))
	}
}

// emitMemoryRuntimeFreezeTeardownPlanV5 emits the freeze transaction.
//
// Order (tetra.memrt.lifecycle-binding.v1 freeze_transaction_order):
// authenticate the authority tuple, main_tid, profile, root mirrors and the
// zero plan; read-only preflight of the final-trim predicate; full-word CAS
// of the typed-owner directory ACTIVE -> QUIESCING and of the root state
// ACTIVE2 -> QUIESCING3; acquire revalidation; one CLOCK_MONOTONIC sample
// with the 30 s deadline written identically to both deadline fields;
// release CAS QUIESCING -> FREEZING; MemoryTeardownPlanV5 population with
// the root plan mirrors; sha256 of the exact 525376 bytes; mprotect of the
// dedicated plan page extent; digest recomputation; the fixed evidence
// receipt; OK. Every mismatch is fatal70 (MEMRT2011) without rollback.
func emitMemoryRuntimeFreezeTeardownPlanV5(ctx memoryRuntimeLifecycleEmitter) {
	e := ctx.e
	var fatal []int
	e.PushRbx()
	e.PushRbp()
	e.PushR12()
	e.PushR13()
	e.PushR14()
	e.PushR15()
	e.SubRspImm32(freezeFrameBytes)

	emitMemoryRuntimeRootReloc(ctx.relocs, emitLinuxX64MemoryRootAddress(e))
	emitFreezeMovReg64(e, freezeRegRoot, freezeRegRdi)
	emitMemoryRuntimeLifecycleAuthorityToRax(e, ctx.relocs)
	emitFreezeMovReg64(e, freezeRegAuthority, 0)
	emitMemoryRuntimeLifecycleRegionToRax(e, ctx.relocs, linuxX64MemoryLifecyclePlanOffset)
	emitFreezeMovReg64(e, freezeRegPlan, 0)
	emitMemoryRuntimeLifecycleRegionToRax(e, ctx.relocs, linuxX64MemoryLifecycleEvidenceOffset)
	emitFreezeMovReg64(e, freezeRegEvidence, 0)
	emitMemoryRuntimeLifecycleRegionToRax(e, ctx.relocs, linuxX64MemoryLifecycleMutableOffset)
	emitFreezeMovReg64(e, freezeRegMutable, 0)

	// Authenticate: exact QUIESCING_COORDINATOR1, same main thread, profile.
	emitFreezeRequireQword(
		e, freezeRegAuthority, linuxX64MemoryLifecycleAuthorityControlOffset,
		linuxX64MemoryLifecycleControlQuiescing, &fatal,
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
	// Root mirrors and digests.
	emitFreezeLoadRax(e, freezeRegRoot, linuxX64MemoryRootLifecycleAuthorityPtrOffset)
	emitSha256RRWide(e, 0x39, 0, freezeRegAuthority) // cmp rax, r13
	fatal = append(fatal, e.JnzRel32())
	emitFreezeLoadRax(e, freezeRegRoot, linuxX64MemoryRootTeardownPlanPtrOffset)
	emitSha256RRWide(e, 0x39, 0, freezeRegPlan) // cmp rax, r14
	fatal = append(fatal, e.JnzRel32())
	emitFreezeRequireQword(
		e, freezeRegRoot, linuxX64MemoryRootLifecycleGenerationOffset,
		linuxX64MemoryLifecycleAuthorityGenerationInitial, &fatal,
	)
	emitFreezeRequireQword(
		e, freezeRegRoot, linuxX64MemoryRootGenerationOffset,
		linuxX64MemoryLifecycleAuthorityRootGenerationInitial, &fatal,
	)
	emitMemoryRuntimeRequireRecordDigest(
		ctx, linuxX64MemoryRootConfigurationDigestOffset,
		linuxX64MemoryLifecycleConfigurationOffset,
		linuxX64MemoryLifecycleConfigurationBytes, freezeFrameDigest, &fatal,
	)
	emitMemoryRuntimeRequireRecordDigest(
		ctx, linuxX64MemoryRootLifecycleProfileDigestOffset,
		linuxX64MemoryLifecycleProfileOffset,
		linuxX64MemoryLifecycleProfileBytes, freezeFrameDigest, &fatal,
	)
	// Zero plan, zero receipt slot, zero mutable manifest, zero progress.
	emitFreezeMovReg64(e, freezeRegRsi, freezeRegPlan)
	e.MovEcxImm32(linuxX64MemoryLifecyclePlanBytes / 8)
	zeroLoopAt := len(e.Buf)
	e.Emit(0x48, 0x83, 0x3e, 0x00) // cmp qword [rsi], 0
	fatal = append(fatal, e.JnzRel32())
	e.AddRsiImm32(8)
	e.DecEcx()
	patchMemoryRuntimeJump(e, e.JnzRel32(), zeroLoopAt)
	emitFreezeRequireZero(e, freezeRegEvidence, 0, linuxX64MemoryFreezeReceiptBytes, &fatal)
	emitFreezeRequireZero(e, freezeRegMutable, 0, linuxX64MemoryLifecycleMutableBytes, &fatal)
	emitFreezeRequireZero(
		e, freezeRegAuthority, linuxX64MemoryLifecycleAuthorityManifestDigestOffset, 128, &fatal,
	)
	emitFreezeRequireZero(
		e, freezeRegAuthority, linuxX64MemoryLifecycleAuthorityExternalCursorOffset, 16, &fatal,
	)
	emitFreezeRequireZero(
		e, freezeRegAuthority, linuxX64MemoryLifecycleAuthorityEvidenceSequenceOffset, 56, &fatal,
	)
	emitFreezeRequireZero(
		e, freezeRegRoot, linuxX64MemoryRootTeardownStageBitmapOffset, 32, &fatal,
	)
	// Read-only preflight.
	emitFreezeRequireRootPredicate(e, linuxX64MemoryLifecycleActive, &fatal)
	emitFreezeRequireDirectory(e, linuxX64MemoryTypedOwnerDirectoryActiveControl, &fatal)
	// Full-word CAS directory ACTIVE -> QUIESCING (same generation, 0 ops).
	emitMemoryRuntimeMovabsRax(e, linuxX64MemoryTypedOwnerDirectoryActiveControl)
	e.Emit(0x48, 0xb9) // movabs rcx, quiescing control
	emitWorkerUint64(e, linuxX64MemoryTypedOwnerDirectoryQuiescingControl)
	e.Emit(0xf0, 0x49, 0x0f, 0xb1, 0x8c, 0x24) // lock cmpxchg [r12+disp32], rcx
	emitMemoryRuntimeUint32(e, uint32(linuxX64MemoryRootTypedOwnerDirectoryOffset+
		linuxX64MemoryTypedOwnerDirectoryControlOffset))
	fatal = append(fatal, e.JnzRel32())
	// Full-word CAS root state ACTIVE2 -> QUIESCING3.
	e.MovEaxImm32(linuxX64MemoryLifecycleActive)
	e.MovR8dImm32(linuxX64MemoryLifecycleShuttingDown)
	e.Emit(0xf0, 0x45, 0x0f, 0xb1, 0x44, 0x24, linuxX64MemoryRootStateOffset)
	fatal = append(fatal, e.JnzRel32())
	// Acquire revalidation.
	emitFreezeRequireRootPredicate(e, linuxX64MemoryLifecycleShuttingDown, &fatal)
	emitFreezeRequireDirectory(e, linuxX64MemoryTypedOwnerDirectoryQuiescingControl, &fatal)
	// One CLOCK_MONOTONIC sample: deadline = now + 30 s.
	e.MovEdiImm32(linuxClockMonotonic)
	e.Emit(0x48, 0x8d, 0x74, 0x24, byte(freezeFrameTimespec)) // lea rsi, [rsp+timespec]
	e.MovEaxImm32(linuxSysClockGettime)
	e.Syscall()
	e.TestRaxRax()
	fatal = append(fatal, e.JnzRel32())
	e.MovRaxFromRspDisp(freezeFrameTimespec)
	e.Emit(0x48, 0x69, 0xc0) // imul rax, rax, 1e9
	emitMemoryRuntimeUint32(e, 1_000_000_000)
	e.Emit(0x48, 0x03, 0x44, 0x24, byte(freezeFrameTimespec+8)) // add rax, [rsp+nsec]
	e.Emit(0x48, 0xb9)                                          // movabs rcx, 30 s
	emitWorkerUint64(e, linuxX64MemoryLifecycleDeadlineNanoseconds)
	e.Emit(0x48, 0x01, 0xc1)       // add rcx, rax
	e.Emit(0x0f, 0x82, 0, 0, 0, 0) // jb fatal: deadline wrapped
	fatal = append(fatal, len(e.Buf)-4)
	emitFreezeStoreRax(e, freezeRegAuthority, linuxX64MemoryLifecycleAuthorityLastClockOffset)
	for _, offset := range []int{
		linuxX64MemoryLifecycleAuthorityPreDeadlineOffset,
		linuxX64MemoryLifecycleAuthorityPostDeadlineOffset,
	} {
		emitFreezeMem(e, true, 0x89, 1, freezeRegAuthority, offset) // mov [r13+off], rcx
	}
	emitFreezeStoreDwordImm(
		e, freezeRegAuthority, linuxX64MemoryLifecycleAuthorityPreRetryMaxOffset,
		linuxX64MemoryLifecycleRetryMax,
	)
	emitFreezeStoreDwordImm(
		e, freezeRegAuthority, linuxX64MemoryLifecycleAuthorityPostRetryMaxOffset,
		linuxX64MemoryLifecycleRetryMax,
	)
	// Release CAS QUIESCING_COORDINATOR1 -> FREEZING_COORDINATOR1.
	emitFreezeMovReg64(e, freezeRegRsi, freezeRegAuthority)
	emitMemoryRuntimeLifecycleTransition(
		e, linuxX64MemoryLifecycleControlQuiescing, linuxX64MemoryLifecycleControlFreezing,
	)
	// MemoryTeardownPlanV5.
	emitFreezeStoreDwordImm(
		e, freezeRegPlan, linuxX64MemoryPlanHeaderABIOffset, linuxX64MemoryPlanABIVersion,
	)
	emitFreezeStoreDwordImm(
		e, freezeRegPlan, linuxX64MemoryPlanHeaderBytesOffset, linuxX64MemoryLifecyclePlanBytes,
	)
	emitFreezeCopy(
		e, freezeRegPlan, linuxX64MemoryPlanHeaderRootGenOffset,
		freezeRegRoot, linuxX64MemoryRootGenerationOffset, 8,
	)
	emitFreezeCopy(
		e, freezeRegPlan, linuxX64MemoryPlanHeaderLifecycleOffset,
		freezeRegRoot, linuxX64MemoryRootLifecycleGenerationOffset, 8,
	)
	emitFreezeCopy(
		e, freezeRegPlan, linuxX64MemoryPlanHeaderConfigOffset,
		freezeRegRoot, linuxX64MemoryRootConfigurationDigestOffset, 32,
	)
	e.Emit(0xc7, 0x44, 0x24, byte(freezeFrameEntryCount)) // mov dword [rsp+count], 0
	emitMemoryRuntimeUint32(e, 0)
	// Stage zero owns the plan prefix: it publishes the retained Island rows
	// and leaves rbp and the frame entry count at the first fixed arena row.
	emitFreezeRetainedIslandEntries(ctx, &fatal)
	for _, source := range freezePlanEntrySources() {
		emitFreezePlanEntry(ctx, source, &fatal)
	}
	e.Emit(0x8b, 0x44, 0x24, byte(freezeFrameEntryCount)) // mov eax, [rsp+count]
	emitFreezeStoreEax(e, freezeRegPlan, linuxX64MemoryPlanHeaderEntryCountOffset)
	emitFreezeStoreEax(e, freezeRegRoot, linuxX64MemoryRootTeardownPlanEntryCountOffset)
	e.Emit(0xc1, 0xe0, 0x07) // shl eax, 7
	e.AddEaxImm32(linuxX64MemoryPlanHeaderBytes)
	emitFreezeStoreEax(e, freezeRegPlan, linuxX64MemoryPlanHeaderSerializedOffset)
	emitFreezeStoreEax(e, freezeRegRoot, linuxX64MemoryRootTeardownPlanSerializedBytesOffset)
	emitFreezeStoreQword(
		e, freezeRegRoot, linuxX64MemoryRootTeardownPlanBytesOffset,
		linuxX64MemoryLifecyclePlanBytes,
	)
	emitFreezeStoreQword(
		e, freezeRegRoot, linuxX64MemoryRootTeardownManifestGenerationOffset,
		linuxX64MemoryManifestGenerationInitial,
	)
	e.Emit(0xf0, 0x41, 0x83, 0x4c, 0x24, linuxX64MemoryRootFlagsOffset,
		linuxX64MemoryRootFlagTeardownManifestFrozen) // lock or dword [r12+flags], 16
	// Plan digest.
	emitFreezeCallSha256(ctx, freezeRegPlan, linuxX64MemoryLifecyclePlanBytes)
	emitFreezeCopy(
		e, freezeRegRoot, linuxX64MemoryRootTeardownPlanDigestOffset,
		freezeRegRsp, freezeFrameDigest, 32,
	)
	// MemoryTeardownManifestV5 in the mutable storage.
	emitFreezeStoreDwordImm(
		e, freezeRegMutable, linuxX64MemoryManifestABIOffset, linuxX64MemoryManifestABIVersion,
	)
	emitFreezeStoreDwordImm(
		e, freezeRegMutable, linuxX64MemoryManifestBytesOffset, linuxX64MemoryManifestBytes,
	)
	emitFreezeCopy(
		e, freezeRegMutable, linuxX64MemoryManifestLifecycleGenOffset,
		freezeRegRoot, linuxX64MemoryRootLifecycleGenerationOffset, 8,
	)
	emitFreezeStoreQword(
		e, freezeRegMutable, linuxX64MemoryManifestGenerationOffset,
		linuxX64MemoryManifestGenerationInitial,
	)
	emitFreezeLoadEax(e, freezeRegAuthority, linuxX64MemoryLifecycleAuthorityMainTIDOffset)
	emitFreezeStoreEax(e, freezeRegMutable, linuxX64MemoryManifestMainTIDOffset)
	emitMemoryRuntimeLifecycleProfileKindToEax(e, ctx.relocs)
	emitFreezeStoreEax(e, freezeRegMutable, linuxX64MemoryManifestProfileOffset)
	emitFreezeCopy(
		e, freezeRegMutable, linuxX64MemoryManifestKernelHandleOffset,
		freezeRegAuthority, linuxX64MemoryLifecycleAuthorityKernelHandleOffset, 8,
	)
	emitFreezeCopy(
		e, freezeRegMutable, linuxX64MemoryManifestRootGenOffset,
		freezeRegRoot, linuxX64MemoryRootGenerationOffset, 8,
	)
	emitFreezeCopy(
		e, freezeRegMutable, linuxX64MemoryManifestPlanDigestOffset,
		freezeRegRsp, freezeFrameDigest, 32,
	)
	emitFreezeZero(e, freezeRegMutable, linuxX64MemoryManifestStageBitmapOffset, 24)
	emitFreezeStoreDwordImm(e, freezeRegMutable, linuxX64MemoryManifestLastErrnoOffset, 0)
	emitFreezeStoreDwordImm(e, freezeRegMutable, linuxX64MemoryManifestStageOffset, 0)
	emitFreezeStoreDwordImm(e, freezeRegMutable, linuxX64MemoryManifestCursorKindOffset, 0)
	e.Emit(0x8b, 0x44, 0x24, byte(freezeFrameEntryCount)) // mov eax, [rsp+count]
	emitFreezeStoreEax(e, freezeRegMutable, linuxX64MemoryManifestEntryCountOffset)
	emitFreezeCopy(
		e, freezeRegMutable, linuxX64MemoryManifestRouteDigestOffset,
		freezeRegRoot, linuxX64MemoryRootRemoteRouteLayoutDigestOffset, 32,
	)
	emitFreezeZero(e, freezeRegMutable, linuxX64MemoryManifestReservedOffset, 8)
	emitFreezeCallSha256(ctx, freezeRegMutable, linuxX64MemoryManifestBytes)
	emitFreezeCopy(
		e, freezeRegMutable, linuxX64MemoryManifestDigestMutableOffset,
		freezeRegRsp, freezeFrameDigest, 32,
	)
	emitFreezeCopy(
		e, freezeRegAuthority, linuxX64MemoryLifecycleAuthorityManifestDigestOffset,
		freezeRegRsp, freezeFrameDigest, 32,
	)
	emitFreezeCopy(
		e, freezeRegRoot, linuxX64MemoryRootTeardownManifestDigestOffset,
		freezeRegRsp, freezeFrameDigest, 32,
	)
	// mprotect the exact dedicated plan page extent, then recompute.
	emitMemoryRuntimeLifecyclePlanSeal(e, ctx.relocs)
	e.TestRaxRax()
	fatal = append(fatal, e.JnzRel32())
	emitFreezeCallSha256(ctx, freezeRegPlan, linuxX64MemoryLifecyclePlanBytes)
	emitFreezeRequireMemEqual(
		e, freezeRegRsp, freezeFrameDigest,
		freezeRegRoot, linuxX64MemoryRootTeardownPlanDigestOffset, &fatal,
	)
	// MemrtFreezePlanReceiptV1 at evidence offset 0.
	emitFreezeStoreDwordImm(
		e, freezeRegEvidence, linuxX64MemoryFreezeReceiptABIOffset,
		linuxX64MemoryFreezeReceiptABIVersion,
	)
	emitFreezeStoreDwordImm(
		e, freezeRegEvidence, linuxX64MemoryFreezeReceiptBytesOffset,
		linuxX64MemoryFreezeReceiptBytes,
	)
	emitFreezeCopy(
		e, freezeRegEvidence, linuxX64MemoryFreezeReceiptLifecycleOffset,
		freezeRegRoot, linuxX64MemoryRootLifecycleGenerationOffset, 8,
	)
	emitFreezeCopy(
		e, freezeRegEvidence, linuxX64MemoryFreezeReceiptRootGenOffset,
		freezeRegRoot, linuxX64MemoryRootGenerationOffset, 8,
	)
	emitFreezeCopy(
		e, freezeRegEvidence, linuxX64MemoryFreezeReceiptEntryCountOffset,
		freezeRegRoot, linuxX64MemoryRootTeardownPlanEntryCountOffset, 8,
	)
	emitFreezeCopy(
		e, freezeRegEvidence, linuxX64MemoryFreezeReceiptPlanDigestOffset,
		freezeRegRoot, linuxX64MemoryRootTeardownPlanDigestOffset, 32,
	)
	emitFreezeCopy(
		e, freezeRegEvidence, linuxX64MemoryFreezeReceiptConfigOffset,
		freezeRegRoot, linuxX64MemoryRootConfigurationDigestOffset, 32,
	)
	emitFreezeMovReg64(e, 0, freezeRegPlan)
	emitFreezeStoreRax(e, freezeRegEvidence, linuxX64MemoryFreezeReceiptPlanBaseOffset)
	emitFreezeStoreQword(
		e, freezeRegEvidence, linuxX64MemoryFreezeReceiptLogicalOffset,
		linuxX64MemoryLifecyclePlanBytes,
	)
	emitFreezeStoreQword(
		e, freezeRegEvidence, linuxX64MemoryFreezeReceiptExtentOffset,
		linuxX64MemoryLifecyclePlanPageBytes,
	)
	emitFreezeStoreDwordImm(
		e, freezeRegEvidence, linuxX64MemoryFreezeReceiptFlagsOffset,
		linuxX64MemoryFreezeReceiptFlagReadOnly,
	)
	emitFreezeStoreDwordImm(e, freezeRegEvidence, linuxX64MemoryFreezeReceiptReservedOffset, 0)
	e.XorEaxEax()
	e.AddRspImm32(freezeFrameBytes)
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
		runtimeabi.MemoryRuntimeV2LifecycleFreezeFatalDiagnosticCode,
		runtimeabi.MemoryRuntimeV2LifecycleFatalMessage,
	)
}

// emitSha256RRWide emits a 64-bit "r/m, r" ALU form: op dst, src.
func emitSha256RRWide(e *x64.Emitter, op byte, dst, src sha256Reg) {
	rex := byte(0x48)
	if src >= 8 {
		rex |= 0x04
	}
	if dst >= 8 {
		rex |= 0x01
	}
	e.Emit(rex, op, 0xc0|byte(src&7)<<3|byte(dst&7))
}
