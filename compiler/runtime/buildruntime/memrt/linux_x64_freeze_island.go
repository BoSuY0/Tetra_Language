package memrt

import (
	"tetra_language/compiler/codegen/backend/x64"
)

// Stage-zero rows of MemoryTeardownPlanV5.
//
// tetra.memrt.lifecycle-binding.v1 reserves the first 4096 plan slots for the
// retained typed-owner Island mappings and gives each row the exact owner
// ordinal (execution_kernel_memrt_binding_v1.md line 272). The freeze
// transaction therefore walks the Island dynamic-owner arena once, classifies
// every row, and publishes one entry per retained owner before the fixed
// arenas. A cached span or a directly derived extent is categorically
// forbidden, so every field comes from the owner row the directory points at.
const (
	// Island owner class ordinal inside the typed-owner directory.
	linuxX64MemoryIslandOwnerClassOrdinal = 2
	linuxX64MemoryIslandOwnerClassBit     = 1 << linuxX64MemoryIslandOwnerClassOrdinal

	linuxX64MemoryRootIslandDirectoryBoundMaskOffset = linuxX64MemoryRootTypedOwnerDirectoryOffset +
		linuxX64MemoryTypedOwnerDirectoryBoundMaskOffset
	linuxX64MemoryRootIslandDirectoryEntryOffset = linuxX64MemoryRootTypedOwnerDirectoryOffset +
		linuxX64MemoryTypedOwnerDirectoryEntriesOffset +
		linuxX64MemoryIslandOwnerClassOrdinal*linuxX64MemoryTypedOwnerDirectoryEntryBytes

	// Island dynamic-owner arena geometry (tetra.memrt.typed-owner-island.v2).
	linuxX64MemoryIslandHeaderBytes       = 4096
	linuxX64MemoryIslandRowBytes          = 128
	linuxX64MemoryIslandRowCapacity       = 65_536
	linuxX64MemoryIslandRetainedCapacity  = 4096
	linuxX64MemoryIslandLogicalBytesLimit = 2_147_483_631

	// Island dynamic-owner header fields.
	linuxX64MemoryIslandHeaderVirginCursorOffset  = 20
	linuxX64MemoryIslandHeaderClaimedCountOffset  = 24
	linuxX64MemoryIslandHeaderFreeCountOffset     = 28
	linuxX64MemoryIslandHeaderRetiredCountOffset  = 32
	linuxX64MemoryIslandHeaderRetainedCountOffset = 40
	linuxX64MemoryIslandHeaderGenerationOffset    = 56
	linuxX64MemoryIslandHeaderLayoutDigestOffset  = 72
	linuxX64MemoryIslandHeaderTailOffset          = 104

	// Island owner row fields.
	linuxX64MemoryIslandRowStateOffset        = 0
	linuxX64MemoryIslandRowOrdinalOffset      = 4
	linuxX64MemoryIslandRowGenerationOffset   = 8
	linuxX64MemoryIslandRowHandleOffset       = 16
	linuxX64MemoryIslandRowLogicalBytesOffset = 24
	linuxX64MemoryIslandRowBaseOffset         = 48
	linuxX64MemoryIslandRowExtentOffset       = 56
	linuxX64MemoryIslandRowOwnerOffset        = 64
	linuxX64MemoryIslandRowScrubbedOffset     = 72
	linuxX64MemoryIslandRowFlagsOffset        = 80
	linuxX64MemoryIslandRowRouteOffset        = 88
	linuxX64MemoryIslandRowReservedOffset     = 96
	linuxX64MemoryIslandRowFreeLinkOffset     = 100
	linuxX64MemoryIslandRowSequenceOffset     = 104
	linuxX64MemoryIslandRowMappingOffset      = 112
	linuxX64MemoryIslandRowScrubEpochOffset   = 120

	// Island owner row states.
	linuxX64MemoryIslandRowStateFree     = 0
	linuxX64MemoryIslandRowStateRetained = 5
	linuxX64MemoryIslandRowStateRetired  = 6

	linuxX64MemoryIslandRowRetainedFlags = uint64(1) << 63
	linuxX64MemoryIslandRowRetainedRoute = uint64(3)<<32 | 4096

	// MemrtTeardownConfigurationV3 caps memrt reads through the privileged
	// record site instead of imaging them.
	linuxX64MemoryConfigurationIslandLayoutOffset   = 272
	linuxX64MemoryConfigurationIslandProviderOffset = 304
)

// Island scan register roles: r10 the current owner row, r9 the dynamic-owner
// header (and later the plan entry limit), r8 the plan row being written.
const (
	freezeRegIslandRow    sha256Reg = 10
	freezeRegIslandHeader sha256Reg = 9
	freezeRegIslandTarget sha256Reg = 8
	freezeRegRdx          sha256Reg = 2
	freezeRegRcx          sha256Reg = 1
	freezeRegRax          sha256Reg = 0
)

func emitFreezeLoadReg(e *x64.Emitter, dst, base sha256Reg, disp int) {
	emitFreezeMem(e, true, 0x8b, byte(dst), base, disp)
}

func emitFreezeStoreReg(e *x64.Emitter, base sha256Reg, disp int, src sha256Reg) {
	emitFreezeMem(e, true, 0x89, byte(src), base, disp)
}

func emitFreezeLoadRegDword(e *x64.Emitter, dst, base sha256Reg, disp int) {
	emitFreezeMem(e, false, 0x8b, byte(dst), base, disp)
}

func emitFreezeLeaReg(e *x64.Emitter, dst, base sha256Reg, disp int) {
	emitFreezeMem(e, true, 0x8d, byte(dst), base, disp)
}

// emitFreezeGroupRegImm32 emits a REX.W 0x81 /digit form on a register.
func emitFreezeGroupRegImm32(e *x64.Emitter, digit byte, reg sha256Reg, value uint32) {
	rex := byte(0x48)
	if reg >= 8 {
		rex |= 0x01
	}
	e.Emit(rex, 0x81, 0xc0|digit<<3|byte(reg&7))
	emitMemoryRuntimeUint32(e, value)
}

func emitFreezeAddRegImm32(e *x64.Emitter, reg sha256Reg, value uint32) {
	emitFreezeGroupRegImm32(e, 0, reg, value)
}

func emitFreezeAndRegImm32(e *x64.Emitter, reg sha256Reg, value uint32) {
	emitFreezeGroupRegImm32(e, 4, reg, value)
}

func emitFreezeSubRegImm32(e *x64.Emitter, reg sha256Reg, value uint32) {
	emitFreezeGroupRegImm32(e, 5, reg, value)
}

func emitFreezeCmpRegImm32(e *x64.Emitter, reg sha256Reg, value uint32) {
	emitFreezeGroupRegImm32(e, 7, reg, value)
}

// emitFreezeShiftRegImm8 emits a REX.W 0xc1 /digit shift by an immediate.
func emitFreezeShiftRegImm8(e *x64.Emitter, digit byte, reg sha256Reg, count byte) {
	rex := byte(0x48)
	if reg >= 8 {
		rex |= 0x01
	}
	e.Emit(rex, 0xc1, 0xc0|digit<<3|byte(reg&7), count)
}

func emitFreezeShlRegImm8(e *x64.Emitter, reg sha256Reg, count byte) {
	emitFreezeShiftRegImm8(e, 4, reg, count)
}

func emitFreezeShrRegImm8(e *x64.Emitter, reg sha256Reg, count byte) {
	emitFreezeShiftRegImm8(e, 5, reg, count)
}

func emitFreezeTestReg(e *x64.Emitter, reg sha256Reg) {
	emitSha256RRWide(e, 0x85, reg, reg)
}

func emitFreezeRequireRegNonzero(e *x64.Emitter, reg sha256Reg, fatal *[]int) {
	emitFreezeTestReg(e, reg)
	*fatal = append(*fatal, e.JzRel32())
}

func emitFreezeRequireRegZero(e *x64.Emitter, reg sha256Reg, fatal *[]int) {
	emitFreezeTestReg(e, reg)
	*fatal = append(*fatal, e.JnzRel32())
}

func emitFreezeRequireRegPageAligned(e *x64.Emitter, reg sha256Reg, fatal *[]int) {
	rex := byte(0x48)
	if reg >= 8 {
		rex |= 0x01
	}
	e.Emit(rex, 0xf7, 0xc0|byte(reg&7)) // test reg, imm32
	emitMemoryRuntimeUint32(e, 4095)
	*fatal = append(*fatal, e.JnzRel32())
}

// emitFreezeRequireRegAbove appends a fatal jump unless reg > value.
func emitFreezeRequireRegAbove(e *x64.Emitter, reg sha256Reg, value uint32, fatal *[]int) {
	emitFreezeCmpRegImm32(e, reg, value)
	aboveAt := e.JaRel32()
	*fatal = append(*fatal, e.JmpRel32())
	patchMemoryRuntimeJump(e, aboveAt, len(e.Buf))
}

// emitFreezeRequireRegAtMost appends a fatal jump unless reg <= value.
func emitFreezeRequireRegAtMost(e *x64.Emitter, reg sha256Reg, value uint32, fatal *[]int) {
	emitFreezeCmpRegImm32(e, reg, value)
	*fatal = append(*fatal, e.JaRel32())
}

// emitFreezeRequireDigestNonzero rejects an all-zero 32-byte digest.
func emitFreezeRequireDigestNonzero(
	e *x64.Emitter, base sha256Reg, disp int, fatal *[]int,
) {
	emitFreezeLoadRax(e, base, disp)
	for offset := 8; offset < 32; offset += 8 {
		emitFreezeMem(e, true, 0x0b, 0, base, disp+offset) // or rax, [base+disp]
	}
	emitFreezeRequireRegNonzero(e, freezeRegRax, fatal)
}

// emitFreezeRequireRangeZero rejects any nonzero qword in [base+off, base+off+n)
// with a runtime loop. It clobbers rax, rcx and rdi.
func emitFreezeRequireRangeZero(
	e *x64.Emitter, base sha256Reg, off, n int, fatal *[]int,
) {
	emitFreezeLeaReg(e, freezeRegRdi, base, off)
	e.Emit(0xb9) // mov ecx, imm32
	emitMemoryRuntimeUint32(e, uint32(n/8))
	loopAt := len(e.Buf)
	emitFreezeLoadRax(e, freezeRegRdi, 0)
	emitFreezeRequireRegZero(e, freezeRegRax, fatal)
	emitFreezeAddRegImm32(e, freezeRegRdi, 8)
	e.Emit(0x48, 0x83, 0xe9, 0x01) // sub rcx, 1
	patchMemoryRuntimeJump(e, e.JnzRel32(), loopAt)
}

// emitFreezeIncrementIslandCounter adds one to a frame counter without wrap.
func emitFreezeIncrementIslandCounter(e *x64.Emitter, offset int, fatal *[]int) {
	emitFreezeLoadRax(e, freezeRegRsp, offset)
	emitFreezeAddRegImm32(e, freezeRegRax, 1)
	*fatal = append(*fatal, emitFreezeJbRel32(e))
	emitFreezeStoreRax(e, freezeRegRsp, offset)
}

// emitFreezeRequireIslandClaimedOrdinal rejects a claimed state on a row the
// virgin cursor has never handed out.
func emitFreezeRequireIslandClaimedOrdinal(e *x64.Emitter, fatal *[]int) {
	emitFreezeLoadRax(e, freezeRegRsp, freezeFrameIslandOwnerOrdinal)
	emitFreezeLoadReg(e, freezeRegRdx, freezeRegRsp, freezeFrameIslandVirginCursor)
	emitSha256RRWide(e, 0x39, freezeRegRax, freezeRegRdx) // cmp rax, rdx
	validAt := e.JbRel32()
	*fatal = append(*fatal, e.JmpRel32())
	patchMemoryRuntimeJump(e, validAt, len(e.Buf))
}

// emitFreezeRequireIslandRowIdentity checks the self-describing identity every
// claimed row carries: its own ordinal, a nonzero generation and a handle
// whose top 16 bits are clear.
func emitFreezeRequireIslandRowIdentity(e *x64.Emitter, fatal *[]int) {
	emitFreezeLoadRegDword(e, freezeRegRax, freezeRegIslandRow, linuxX64MemoryIslandRowOrdinalOffset)
	emitFreezeLoadReg(e, freezeRegRdx, freezeRegRsp, freezeFrameIslandOwnerOrdinal)
	emitSha256RRWide(e, 0x39, freezeRegRax, freezeRegRdx) // cmp rax, rdx
	*fatal = append(*fatal, e.JnzRel32())
	emitFreezeLoadRax(e, freezeRegIslandRow, linuxX64MemoryIslandRowGenerationOffset)
	emitFreezeRequireRegNonzero(e, freezeRegRax, fatal)
	emitFreezeLoadRax(e, freezeRegIslandRow, linuxX64MemoryIslandRowHandleOffset)
	emitFreezeRequireRegNonzero(e, freezeRegRax, fatal)
	emitFreezeMovReg64(e, freezeRegRdx, freezeRegRax)
	emitFreezeShrRegImm8(e, freezeRegRdx, 48)
	emitFreezeRequireRegZero(e, freezeRegRdx, fatal)
}

// emitFreezeRetainedIslandEntries publishes the PlanV5 stage-zero rows and
// leaves the plan entry cursor (rbp) and the frame entry count positioned for
// the fixed arenas.
//
// The Island owner class may be unbound; the absent path then proves every
// root Island counter is zero and the plan starts at its first fixed row.
func emitFreezeRetainedIslandEntries(ctx memoryRuntimeLifecycleEmitter, fatal *[]int) {
	e := ctx.e
	emitFreezeZero(e, freezeRegRsp, freezeFrameIslandRetainedCount, freezeFrameIslandCounterBytes)
	emitFreezeRequireQword(
		e, freezeRegRoot, linuxX64MemoryRootIslandDebugVirtualCapOffset,
		linuxX64MemoryRootIslandDebugVirtualCap, fatal,
	)
	emitFreezeRequireQword(
		e, freezeRegRoot, linuxX64MemoryRootIslandDebugMappingCapOffset,
		linuxX64MemoryRootIslandDebugMappingCap, fatal,
	)
	// The bound mask names owner classes only; a bit above the directory
	// capacity is a forged directory.
	emitFreezeLoadRax(e, freezeRegRoot, linuxX64MemoryRootIslandDirectoryBoundMaskOffset)
	if ctx.hostedIsland {
		emitFreezeCmpRegImm32(e, freezeRegRax, linuxX64MemoryIslandOwnerClassBit)
		*fatal = append(*fatal, e.JnzRel32())
	} else {
		emitFreezeMovReg64(e, freezeRegRdx, freezeRegRax)
		emitFreezeShrRegImm8(e, freezeRegRdx, linuxX64MemoryTypedOwnerDirectoryEntryCount)
		emitFreezeRequireRegZero(e, freezeRegRdx, fatal)
	}
	e.Emit(0x48, 0xa9) // test rax, imm32
	emitMemoryRuntimeUint32(e, linuxX64MemoryIslandOwnerClassBit)
	absentAt := e.JzRel32()

	emitFreezeRequireIslandDirectoryEntry(e, fatal)
	if ctx.hostedIsland {
		emitMemoryRuntimeLifecycleRegionToRax(e, ctx.relocs, linuxX64MemoryLifecycleBSSBytes)
		e.AddRaxImm32(linuxX64MemoryIslandHeaderBytes)
		emitSha256RRWide(e, 0x39, freezeRegRax, freezeRegIslandRow)
		*fatal = append(*fatal, e.JnzRel32())
	}
	emitFreezeRequireIslandHeader(e, fatal)
	emitFreezeScanIslandRows(ctx, fatal)
	emitFreezeRequireIslandCounters(ctx, fatal)
	cursorAt := e.JmpRel32()

	patchMemoryRuntimeJump(e, absentAt, len(e.Buf))
	for _, offset := range []int{
		linuxX64MemoryRootIslandDebugReservedVirtualBytesOffset,
		linuxX64MemoryRootIslandDebugReservedMappingCountOffset,
		linuxX64MemoryRootIslandDebugRetainedVirtualBytesOffset,
		linuxX64MemoryRootIslandDebugRetainedMappingCountOffset,
		linuxX64MemoryRootIslandDebugRetentionSequenceOffset,
	} {
		emitFreezeRequireZero(e, freezeRegRoot, offset, 8, fatal)
	}

	patchMemoryRuntimeJump(e, cursorAt, len(e.Buf))
	emitFreezeOpenIslandPlanCursor(e, fatal)
}

// emitFreezeRequireIslandDirectoryEntry authenticates the typed-owner
// directory entry of the Island class and loads its first owner row into r10.
func emitFreezeRequireIslandDirectoryEntry(e *x64.Emitter, fatal *[]int) {
	const entry = linuxX64MemoryRootIslandDirectoryEntryOffset
	for _, field := range []struct {
		offset int
		value  uint32
	}{
		{8, 3}, {12, 0x10}, {32, 8_388_608}, {36, 128}, {40, 65_536},
		{44, 0}, {48, 8}, {52, 32}, {56, 40}, {60, 3},
	} {
		emitFreezeRequireDword(e, freezeRegRoot, entry+field.offset, field.value, fatal)
	}
	emitFreezeRequireQword(e, freezeRegRoot, entry, uint64(1)<<32|2, fatal)
	emitFreezeRequireQword(e, freezeRegRoot, entry+24, 1, fatal)
	emitFreezeRequireDigestNonzero(e, freezeRegRoot, entry+64, fatal)
	emitFreezeLoadReg(e, freezeRegIslandRow, freezeRegRoot, entry+16)
	emitFreezeRequireRegNonzero(e, freezeRegIslandRow, fatal)
	emitFreezeRequireRegPageAligned(e, freezeRegIslandRow, fatal)
	// The header sits one page below the first row, so the row base cannot be
	// the first page of the address space.
	emitFreezeRequireRegAbove(e, freezeRegIslandRow, linuxX64MemoryIslandHeaderBytes, fatal)
}

// emitFreezeRequireIslandHeader authenticates the dynamic-owner header at
// r10-4096, records it in the frame and publishes the virgin cursor.
func emitFreezeRequireIslandHeader(e *x64.Emitter, fatal *[]int) {
	emitFreezeMovReg64(e, freezeRegIslandHeader, freezeRegIslandRow)
	emitFreezeSubRegImm32(e, freezeRegIslandHeader, linuxX64MemoryIslandHeaderBytes)
	emitFreezeStoreReg(e, freezeRegRsp, freezeFrameIslandHeader, freezeRegIslandHeader)
	for _, field := range []struct {
		offset int
		value  uint32
	}{
		{0, 1}, {4, 4096}, {8, 3}, {12, 128}, {16, 65_536},
		{36, 0}, {44, 0}, {64, 96}, {68, 0},
	} {
		emitFreezeRequireDword(e, freezeRegIslandHeader, field.offset, field.value, fatal)
	}
	emitFreezeRequireQword(
		e, freezeRegIslandHeader, linuxX64MemoryIslandHeaderGenerationOffset, 1, fatal,
	)
	emitFreezeRequireMemEqual(
		e, freezeRegIslandHeader, linuxX64MemoryIslandHeaderLayoutDigestOffset,
		freezeRegRoot, linuxX64MemoryRootIslandLayoutDigestOffset, fatal,
	)
	emitFreezeLoadRegDword(
		e, freezeRegRax, freezeRegIslandHeader, linuxX64MemoryIslandHeaderVirginCursorOffset,
	)
	emitFreezeRequireRegAtMost(e, freezeRegRax, linuxX64MemoryIslandRowCapacity, fatal)
	emitFreezeStoreRax(e, freezeRegRsp, freezeFrameIslandVirginCursor)
	emitFreezeLoadRegDword(
		e, freezeRegRax, freezeRegIslandHeader, linuxX64MemoryIslandHeaderClaimedCountOffset,
	)
	emitFreezeRequireRegAtMost(e, freezeRegRax, linuxX64MemoryIslandRowCapacity, fatal)
	emitFreezeRequireRangeZero(
		e, freezeRegIslandHeader, linuxX64MemoryIslandHeaderTailOffset,
		linuxX64MemoryIslandHeaderBytes-linuxX64MemoryIslandHeaderTailOffset, fatal,
	)
}

// emitFreezeScanIslandRows walks every owner row once. A row is free or
// unclaimed, retired, or retained; a retained row publishes its plan entry at
// the slot its retention sequence names.
func emitFreezeScanIslandRows(ctx memoryRuntimeLifecycleEmitter, fatal *[]int) {
	e := ctx.e
	scanAt := len(e.Buf)
	emitFreezeLoadRax(e, freezeRegRsp, freezeFrameIslandOwnerOrdinal)
	emitFreezeCmpRegImm32(e, freezeRegRax, linuxX64MemoryIslandRowCapacity)
	scanDoneAt := e.JzRel32()
	emitFreezeLoadRegDword(
		e, freezeRegRax, freezeRegIslandRow, linuxX64MemoryIslandRowStateOffset,
	)
	emitFreezeTestReg(e, freezeRegRax)
	freeOrUnclaimedAt := e.JzRel32()
	emitFreezeCmpRegImm32(e, freezeRegRax, linuxX64MemoryIslandRowStateRetained)
	retainedAt := e.JzRel32()
	emitFreezeCmpRegImm32(e, freezeRegRax, linuxX64MemoryIslandRowStateRetired)
	retiredAt := e.JzRel32()
	*fatal = append(*fatal, e.JmpRel32())

	// Free or never claimed: below the virgin cursor a row is a free-list
	// member with a checked shape, above it the row must still be pristine.
	patchMemoryRuntimeJump(e, freeOrUnclaimedAt, len(e.Buf))
	emitFreezeLoadRax(e, freezeRegRsp, freezeFrameIslandOwnerOrdinal)
	emitFreezeLoadReg(e, freezeRegRdx, freezeRegRsp, freezeFrameIslandVirginCursor)
	emitSha256RRWide(e, 0x39, freezeRegRax, freezeRegRdx) // cmp rax, rdx
	freeRowAt := e.JbRel32()
	emitFreezeRequireRangeZero(e, freezeRegIslandRow, 0, linuxX64MemoryIslandRowBytes, fatal)
	unclaimedDoneAt := e.JmpRel32()

	patchMemoryRuntimeJump(e, freeRowAt, len(e.Buf))
	emitFreezeRequireIslandRowIdentity(e, fatal)
	for _, offset := range []int{24, 32, 40, 48, 56, 64, 72, 80, 88, 104, 112, 120} {
		emitFreezeRequireZero(e, freezeRegIslandRow, offset, 8, fatal)
	}
	emitFreezeRequireDword(
		e, freezeRegIslandRow, linuxX64MemoryIslandRowFreeLinkOffset, 0, fatal,
	)
	emitFreezeLoadRegDword(
		e, freezeRegRax, freezeRegIslandRow, linuxX64MemoryIslandRowReservedOffset,
	)
	emitFreezeRequireRegAtMost(e, freezeRegRax, linuxX64MemoryIslandRowCapacity, fatal)
	emitFreezeIncrementIslandCounter(e, freezeFrameIslandFreeCount, fatal)
	freeDoneAt := e.JmpRel32()

	// Retired: the mapping is already gone, only the retirement flag remains.
	patchMemoryRuntimeJump(e, retiredAt, len(e.Buf))
	emitFreezeRequireIslandClaimedOrdinal(e, fatal)
	emitFreezeRequireIslandRowIdentity(e, fatal)
	for _, offset := range []int{24, 32, 40, 48, 56, 64, 72, 88, 96, 104, 112, 120} {
		emitFreezeRequireZero(e, freezeRegIslandRow, offset, 8, fatal)
	}
	emitFreezeRequireQword(
		e, freezeRegIslandRow, linuxX64MemoryIslandRowFlagsOffset,
		linuxX64MemoryIslandRowRetainedFlags, fatal,
	)
	emitFreezeIncrementIslandCounter(e, freezeFrameIslandRetiredCount, fatal)
	retiredDoneAt := e.JmpRel32()

	patchMemoryRuntimeJump(e, retainedAt, len(e.Buf))
	emitFreezeRetainedIslandRow(ctx, fatal)

	nextAt := len(e.Buf)
	for _, at := range []int{unclaimedDoneAt, freeDoneAt, retiredDoneAt} {
		patchMemoryRuntimeJump(e, at, nextAt)
	}
	emitFreezeAddRegImm32(e, freezeRegIslandRow, linuxX64MemoryIslandRowBytes)
	emitFreezeLoadRax(e, freezeRegRsp, freezeFrameIslandOwnerOrdinal)
	emitFreezeAddRegImm32(e, freezeRegRax, 1)
	emitFreezeStoreRax(e, freezeRegRsp, freezeFrameIslandOwnerOrdinal)
	patchMemoryRuntimeJump(e, e.JmpRel32(), scanAt)
	patchMemoryRuntimeJump(e, scanDoneAt, len(e.Buf))
}

// emitFreezeRetainedIslandRow authenticates one retained owner row and writes
// its MemrtTeardownEntryIdentityV1 at the slot its retention sequence names.
func emitFreezeRetainedIslandRow(ctx memoryRuntimeLifecycleEmitter, fatal *[]int) {
	e := ctx.e
	emitFreezeRequireIslandClaimedOrdinal(e, fatal)
	emitFreezeRequireIslandRowIdentity(e, fatal)
	// Logical bytes stay inside the signed extent arithmetic the plan uses,
	// and the scrubbed prefix never runs past them.
	emitFreezeLoadRax(e, freezeRegIslandRow, linuxX64MemoryIslandRowLogicalBytesOffset)
	emitFreezeRequireRegAtMost(e, freezeRegRax, linuxX64MemoryIslandLogicalBytesLimit, fatal)
	emitFreezeLoadReg(e, freezeRegRdx, freezeRegIslandRow, linuxX64MemoryIslandRowScrubbedOffset)
	emitSha256RRWide(e, 0x39, freezeRegRdx, freezeRegRax) // cmp rdx, rax
	*fatal = append(*fatal, e.JaRel32())
	emitFreezeRequireZero(e, freezeRegIslandRow, 32, 8, fatal)
	emitFreezeRequireZero(e, freezeRegIslandRow, 40, 8, fatal)
	emitFreezeLoadRax(e, freezeRegIslandRow, linuxX64MemoryIslandRowBaseOffset)
	emitFreezeRequireRegNonzero(e, freezeRegRax, fatal)
	emitFreezeRequireRegPageAligned(e, freezeRegRax, fatal)
	// The extent is the logical size plus the mandatory guard page.
	emitFreezeLoadRax(e, freezeRegIslandRow, linuxX64MemoryIslandRowLogicalBytesOffset)
	emitFreezeAddRegImm32(e, freezeRegRax, 4096)
	emitFreezeMem(e, true, 0x3b, 0, freezeRegIslandRow, linuxX64MemoryIslandRowExtentOffset)
	*fatal = append(*fatal, e.JnzRel32())
	// The owner word pairs a nonzero owner kind with a nonzero owner handle.
	emitFreezeLoadRax(e, freezeRegIslandRow, linuxX64MemoryIslandRowOwnerOffset)
	emitFreezeMovReg64(e, freezeRegRdx, freezeRegRax)
	e.Emit(0x89, 0xd2) // mov edx, edx
	emitFreezeRequireRegNonzero(e, freezeRegRdx, fatal)
	emitFreezeMovReg64(e, freezeRegRdx, freezeRegRax)
	emitFreezeShrRegImm8(e, freezeRegRdx, 32)
	emitFreezeRequireRegNonzero(e, freezeRegRdx, fatal)
	emitFreezeRequireQword(
		e, freezeRegIslandRow, linuxX64MemoryIslandRowFlagsOffset,
		linuxX64MemoryIslandRowRetainedFlags, fatal,
	)
	emitFreezeRequireQword(
		e, freezeRegIslandRow, linuxX64MemoryIslandRowRouteOffset,
		linuxX64MemoryIslandRowRetainedRoute, fatal,
	)
	emitFreezeRequireZero(e, freezeRegIslandRow, linuxX64MemoryIslandRowReservedOffset, 8, fatal)
	// The mapping is the page-rounded extent and never wraps the address space.
	emitFreezeLoadRax(e, freezeRegIslandRow, linuxX64MemoryIslandRowExtentOffset)
	emitFreezeAddRegImm32(e, freezeRegRax, 4095)
	*fatal = append(*fatal, emitFreezeJbRel32(e))
	emitFreezeAndRegImm32(e, freezeRegRax, 0xfffff000)
	emitFreezeLoadReg(e, freezeRegRdx, freezeRegIslandRow, linuxX64MemoryIslandRowMappingOffset)
	emitSha256RRWide(e, 0x39, freezeRegRax, freezeRegRdx) // cmp rax, rdx
	*fatal = append(*fatal, e.JnzRel32())
	emitFreezeRequireRegNonzero(e, freezeRegRdx, fatal)
	emitFreezeLoadRax(e, freezeRegIslandRow, linuxX64MemoryIslandRowBaseOffset)
	emitSha256RRWide(e, 0x01, freezeRegRax, freezeRegRdx) // add rax, rdx
	*fatal = append(*fatal, emitFreezeJbRel32(e))
	// A scrub epoch, when present, belongs to the previous generation.
	emitFreezeLoadRax(e, freezeRegIslandRow, linuxX64MemoryIslandRowScrubEpochOffset)
	emitFreezeTestReg(e, freezeRegRax)
	scrubDoneAt := e.JzRel32()
	emitFreezeLoadReg(e, freezeRegRdx, freezeRegIslandRow, linuxX64MemoryIslandRowHandleOffset)
	e.Emit(0x48, 0x83, 0xea, 0x01)                        // sub rdx, 1
	emitSha256RRWide(e, 0x39, freezeRegRax, freezeRegRdx) // cmp rax, rdx
	*fatal = append(*fatal, e.JnzRel32())
	patchMemoryRuntimeJump(e, scrubDoneAt, len(e.Buf))

	emitFreezeWriteIslandPlanEntry(ctx, fatal)
	emitFreezeIncrementIslandCounter(e, freezeFrameIslandRetainedCount, fatal)
	emitFreezeLoadRax(e, freezeRegRsp, freezeFrameIslandRetainedBytes)
	emitFreezeLoadReg(e, freezeRegRdx, freezeRegIslandRow, linuxX64MemoryIslandRowMappingOffset)
	emitSha256RRWide(e, 0x01, freezeRegRax, freezeRegRdx) // add rax, rdx
	*fatal = append(*fatal, emitFreezeJbRel32(e))
	emitFreezeStoreRax(e, freezeRegRsp, freezeFrameIslandRetainedBytes)
}

// emitFreezeWriteIslandPlanEntry writes one stage-zero row at the plan slot
// the retention sequence names. The plan was proved zero before the
// transaction, so a repeated sequence is a forged arena, not an overwrite.
func emitFreezeWriteIslandPlanEntry(ctx memoryRuntimeLifecycleEmitter, fatal *[]int) {
	e := ctx.e
	emitFreezeLoadRax(e, freezeRegIslandRow, linuxX64MemoryIslandRowSequenceOffset)
	emitFreezeRequireRegNonzero(e, freezeRegRax, fatal)
	emitFreezeRequireRegAtMost(e, freezeRegRax, linuxX64MemoryIslandRetainedCapacity, fatal)
	emitFreezeMovReg64(e, freezeRegRdx, freezeRegRax)
	e.Emit(0x48, 0x83, 0xea, 0x01) // sub rdx, 1
	emitFreezeShlRegImm8(e, freezeRegRdx, 7)
	emitFreezeLeaReg(e, freezeRegIslandTarget, freezeRegPlan, linuxX64MemoryPlanHeaderBytes)
	emitSha256RRWide(e, 0x01, freezeRegIslandTarget, freezeRegRdx) // add r8, rdx
	emitFreezeRequireZero(e, freezeRegIslandTarget, 0, 8, fatal)

	emitFreezeStoreDwordImm(
		e, freezeRegIslandTarget, linuxX64MemoryPlanEntryABIOffset,
		linuxX64MemoryPlanEntryABIVersion,
	)
	emitFreezeStoreDwordImm(
		e, freezeRegIslandTarget, linuxX64MemoryPlanEntryBytesOffset,
		linuxX64MemoryPlanEntryBytes,
	)
	emitFreezeStoreDwordImm(
		e, freezeRegIslandTarget, linuxX64MemoryPlanEntryStageOffset,
		linuxX64MemoryTeardownStageRetainedIsland,
	)
	emitFreezeLoadRax(e, freezeRegRsp, freezeFrameIslandOwnerOrdinal)
	emitFreezeStoreEax(e, freezeRegIslandTarget, linuxX64MemoryPlanEntryOrdinalOffset)
	for _, field := range []struct {
		destination int
		source      int
	}{
		{linuxX64MemoryPlanEntryBaseOffset, linuxX64MemoryIslandRowBaseOffset},
		{linuxX64MemoryPlanEntryLengthOffset, linuxX64MemoryIslandRowMappingOffset},
		{linuxX64MemoryPlanEntryGenerationOffset, linuxX64MemoryIslandRowGenerationOffset},
	} {
		emitFreezeLoadRax(e, freezeRegIslandRow, field.source)
		emitFreezeStoreRax(e, freezeRegIslandTarget, field.destination)
	}
	emitFreezeStoreDwordImm(
		e, freezeRegIslandTarget, linuxX64MemoryPlanEntrySourceKindOffset,
		linuxX64MemoryTeardownStageRetainedIsland+linuxX64MemoryPlanEntrySourceKindStageDelta,
	)
	emitFreezeStoreDwordImm(e, freezeRegIslandTarget, linuxX64MemoryPlanEntryReservedOffset, 0)
	emitFreezeCopy(
		e, freezeRegIslandTarget, linuxX64MemoryPlanEntryConfigDigestOffset,
		freezeRegRoot, linuxX64MemoryRootConfigurationDigestOffset, 32,
	)
	emitFreezeCopy(
		e, freezeRegIslandTarget, linuxX64MemoryPlanEntrySourceDigestOffset,
		freezeRegRoot, linuxX64MemoryRootIslandLayoutDigestOffset, 32,
	)
	emitFreezeLoadRax(e, freezeRegIslandRow, linuxX64MemoryIslandRowSequenceOffset)
	emitFreezeStoreRax(e, freezeRegIslandTarget, linuxX64MemoryPlanEntryIdentity0Offset)
	// identity1 pairs the owner handle with the exact owner ordinal.
	emitFreezeLoadRax(e, freezeRegIslandRow, linuxX64MemoryIslandRowHandleOffset)
	emitFreezeShlRegImm8(e, freezeRegRax, 16)
	emitFreezeLoadRegDword(e, freezeRegRdx, freezeRegRsp, freezeFrameIslandOwnerOrdinal)
	emitSha256RRWide(e, 0x09, freezeRegRax, freezeRegRdx) // or rax, rdx
	emitFreezeStoreRax(e, freezeRegIslandTarget, linuxX64MemoryPlanEntryIdentity1Offset)
}

// emitFreezeRequireIslandCounters cross-checks the scan against the header and
// the root Island mirrors, then against the link-time teardown configuration.
func emitFreezeRequireIslandCounters(ctx memoryRuntimeLifecycleEmitter, fatal *[]int) {
	e := ctx.e
	emitFreezeLoadReg(e, freezeRegIslandHeader, freezeRegRsp, freezeFrameIslandHeader)
	for _, field := range []struct {
		headerOffset int
		frameOffset  int
	}{
		{linuxX64MemoryIslandHeaderFreeCountOffset, freezeFrameIslandFreeCount},
		{linuxX64MemoryIslandHeaderRetiredCountOffset, freezeFrameIslandRetiredCount},
		{linuxX64MemoryIslandHeaderRetainedCountOffset, freezeFrameIslandRetainedCount},
	} {
		emitFreezeLoadRegDword(e, freezeRegRax, freezeRegIslandHeader, field.headerOffset)
		emitFreezeLoadReg(e, freezeRegRdx, freezeRegRsp, field.frameOffset)
		emitSha256RRWide(e, 0x39, freezeRegRax, freezeRegRdx) // cmp rax, rdx
		*fatal = append(*fatal, e.JnzRel32())
	}
	// Every claimed ordinal is accounted for exactly once.
	emitFreezeLoadRax(e, freezeRegRsp, freezeFrameIslandFreeCount)
	for _, offset := range []int{freezeFrameIslandRetiredCount, freezeFrameIslandRetainedCount} {
		emitFreezeLoadReg(e, freezeRegRdx, freezeRegRsp, offset)
		emitSha256RRWide(e, 0x01, freezeRegRax, freezeRegRdx) // add rax, rdx
		*fatal = append(*fatal, emitFreezeJbRel32(e))
	}
	emitFreezeLoadReg(e, freezeRegRdx, freezeRegRsp, freezeFrameIslandVirginCursor)
	emitSha256RRWide(e, 0x39, freezeRegRax, freezeRegRdx) // cmp rax, rdx
	*fatal = append(*fatal, e.JnzRel32())

	emitFreezeLoadRax(e, freezeRegRsp, freezeFrameIslandRetainedCount)
	emitFreezeRequireRegAtMost(e, freezeRegRax, linuxX64MemoryIslandRetainedCapacity, fatal)
	for _, offset := range []int{
		linuxX64MemoryRootIslandDebugReservedMappingCountOffset,
		linuxX64MemoryRootIslandDebugRetainedMappingCountOffset,
		linuxX64MemoryRootIslandDebugRetentionSequenceOffset,
	} {
		emitFreezeMem(e, true, 0x3b, 0, freezeRegRoot, offset) // cmp rax, [r12+off]
		*fatal = append(*fatal, e.JnzRel32())
	}
	emitFreezeLoadRax(e, freezeRegRsp, freezeFrameIslandRetainedBytes)
	for _, offset := range []int{
		linuxX64MemoryRootIslandDebugReservedVirtualBytesOffset,
		linuxX64MemoryRootIslandDebugRetainedVirtualBytesOffset,
	} {
		emitFreezeMem(e, true, 0x3b, 0, freezeRegRoot, offset) // cmp rax, [r12+off]
		*fatal = append(*fatal, e.JnzRel32())
	}
	emitFreezeLoadRax(e, freezeRegRsp, freezeFrameIslandRetainedCount)
	emitFreezeTestReg(e, freezeRegRax)
	emptyAt := e.JzRel32()
	// A retained Island binds the process to the Island layout and backing
	// provider the linker published in the teardown configuration record.
	emitMemoryRuntimeLifecycleRecordToR11(e, ctx.relocs, linuxX64MemoryLifecycleConfigurationOffset)
	for _, offset := range []int{
		linuxX64MemoryConfigurationIslandLayoutOffset,
		linuxX64MemoryConfigurationIslandProviderOffset,
	} {
		emitFreezeRequireDigestNonzero(e, memoryRuntimeLifecycleRecordReg, offset, fatal)
	}
	emitFreezeRequireMemEqual(
		e, freezeRegRoot, linuxX64MemoryRootIslandLayoutDigestOffset,
		memoryRuntimeLifecycleRecordReg, linuxX64MemoryConfigurationIslandLayoutOffset, fatal,
	)
	emitFreezeRequireMemEqual(
		e, freezeRegRoot, linuxX64MemoryRootIslandBackingProviderDigestOffset,
		memoryRuntimeLifecycleRecordReg, linuxX64MemoryConfigurationIslandProviderOffset, fatal,
	)
	emitFreezeLoadReg(e, freezeRegIslandHeader, freezeRegRsp, freezeFrameIslandHeader)
	emitFreezeRequireMemEqual(
		e, freezeRegRoot, linuxX64MemoryRootIslandLayoutDigestOffset,
		freezeRegIslandHeader, linuxX64MemoryIslandHeaderLayoutDigestOffset, fatal,
	)
	patchMemoryRuntimeJump(e, emptyAt, len(e.Buf))
}

// emitFreezeOpenIslandPlanCursor publishes the stage-zero entry count, then
// replays teardown_plan_entry_extent over the rows it just wrote so the fixed
// arenas start from an authenticated, pairwise disjoint prefix.
func emitFreezeOpenIslandPlanCursor(e *x64.Emitter, fatal *[]int) {
	emitFreezeLoadRax(e, freezeRegRsp, freezeFrameIslandRetainedCount)
	emitFreezeStoreEax(e, freezeRegRsp, freezeFrameEntryCount)
	emitFreezeShlRegImm8(e, freezeRegRax, 7)
	emitFreezeLeaReg(e, freezeRegIslandHeader, freezeRegPlan, linuxX64MemoryPlanHeaderBytes)
	emitSha256RRWide(e, 0x01, freezeRegIslandHeader, freezeRegRax) // add r9, rax
	emitFreezeLeaReg(e, freezeRegEntry, freezeRegPlan, linuxX64MemoryPlanHeaderBytes)
	walkAt := len(e.Buf)
	emitSha256RRWide(e, 0x39, freezeRegEntry, freezeRegIslandHeader) // cmp rbp, r9
	walkDoneAt := e.JzRel32()
	emitFreezeLoadRax(e, freezeRegEntry, linuxX64MemoryPlanEntryBaseOffset)
	emitFreezeRequireRegNonzero(e, freezeRegRax, fatal)
	emitFreezeMovReg64(e, freezeRegRcx, freezeRegRax)
	// add rcx, [rbp+length]
	emitFreezeMem(e, true, 0x03, 1, freezeRegEntry, linuxX64MemoryPlanEntryLengthOffset)
	*fatal = append(*fatal, emitFreezeJbRel32(e))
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
	emitFreezeAddRegImm32(e, freezeRegEntry, linuxX64MemoryPlanEntryBytes)
	patchMemoryRuntimeJump(e, e.JmpRel32(), walkAt)
	patchMemoryRuntimeJump(e, walkDoneAt, len(e.Buf))
}
