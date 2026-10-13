package memrt

import (
	"encoding/binary"

	"tetra_language/compiler/internal/backend/x64"
	"tetra_language/compiler/internal/runtimeabi"
)

// emitDomainIslandEntryChecks validates the class-2 directory geometry before
// any row or dynamic-header access. rdi names the entry, rdx its row base, and
// rcx its arena generation. These registers remain intact for row resolution.
func emitDomainIslandEntryChecks(e *x64.Emitter, locals domainOwnerLocals) []int {
	var stale []int
	e.MovRaxImm64(uint64(1)<<32 | linuxX64MemoryTypedOwnerEntryStateActive)
	e.MovR8Rax()
	e.MovRaxFromRdiDisp(linuxX64MemoryTypedOwnerEntryControlOffset)
	e.CmpRaxR8()
	stale = append(stale, e.JnzRel32())
	emitDomainCmpDwordAtRdi(
		e, linuxX64MemoryTypedOwnerEntryRowCountOffset, linuxX64MemoryIslandRowCapacity,
	)
	stale = append(stale, e.JnzRel32())
	e.MovRaxRdx()
	e.Emit(0x48, 0xa9, 0xff, 0x0f, 0x00, 0x00) // test rax, 4095
	stale = append(stale, e.JnzRel32())
	e.CmpRaxImm32(linuxX64MemoryDynamicOwnerHeaderBytes)
	stale = append(stale, emitAllocateJbeRel32(e))
	e.AddRaxImm32(linuxX64MemoryIslandRowCapacity * linuxX64MemoryIslandRowBytes)
	stale = append(stale, emitWorkerJbRel32(e))
	// The binder ties the arena incarnation to the directory generation. Check
	// it again before trusting the header at row_base - 4096.
	e.MovRaxFromRbpDisp(locals.root)
	e.MovR8Rax()
	e.Emit(0x49, 0x8b, 0x80) // mov rax, [r8+directory control]
	emitDomainUint32(e, linuxX64MemoryRootTypedOwnerDirectoryOffset+
		linuxX64MemoryTypedOwnerDirectoryControlOffset)
	e.Emit(0x48, 0xc1, 0xe8, 0x20) // shr rax, 32
	e.CmpRaxRcx()
	stale = append(stale, e.JnzRel32())
	shape, ok := runtimeabi.MemoryTypedOwnerArenaDescriptorForClassV2(
		runtimeabi.MemoryTypedOwnerResolverIslandV2, 1,
	)
	if !ok {
		panic("missing Island typed-owner descriptor")
	}
	digest := shape.LayoutDigest
	for word := 0; word < 4; word++ {
		e.MovRaxImm64(binary.LittleEndian.Uint64(digest[word*8 : (word+1)*8]))
		e.MovR8Rax()
		e.MovRaxFromRdiDisp(linuxX64MemoryTypedOwnerEntryLayoutDigestOffset + int32(word*8))
		e.CmpRaxR8()
		stale = append(stale, e.JnzRel32())
	}
	return stale
}

// emitDomainIslandRowChecks authenticates the identity fields specific to
// IslandOwnerSlotV2. The backing provider validates mapping and token fields;
// domain_open/close never derive identity from an in-band backing header.
func emitDomainIslandRowChecks(e *x64.Emitter, locals domainOwnerLocals) {
	var stale []int
	e.MovEaxFromRdiDisp(linuxX64MemoryIslandRowOrdinalOffset)
	emitDomainMovRdxFromRbp(e, locals.ownerHandle)
	e.Emit(0x48, 0x83, 0xea, 0x01) // sub rdx, 1
	e.Emit(0x48, 0x39, 0xd0)       // cmp rax, rdx
	stale = append(stale, e.JnzRel32())
	e.MovRaxFromRdiDisp(linuxX64MemoryIslandRowHandleOffset)
	e.TestRaxRax()
	stale = append(stale, e.JzRel32())
	e.Emit(0x48, 0xc1, 0xe8, 0x30) // shr rax, 48
	stale = append(stale, e.JnzRel32())
	e.MovRaxFromRdiDisp(linuxX64MemoryIslandRowLogicalBytesOffset)
	e.CmpRaxImm32(int32(runtimeabi.MemoryIslandCapacityMaxBytesV2))
	stale = append(stale, e.JaRel32())
	if !locals.closing {
		emitDomainMovRdxFromRbp(e, domainOpenLocalBudget)
		e.Emit(0x48, 0x39, 0xd0) // cmp capacity, budget
		budgetAt := e.JzRel32()
		emitDomainFail(e, locals.failAt, runtimeabi.MemoryRuntimeV2StatusInvalidArgument)
		patchMemoryRuntimeJump(e, budgetAt, len(e.Buf))
	}
	// Neither OPENING nor CLOSING may be on the free list or retained. In
	// CLOSING the owner must hold exclusive, closed admission with zero pins.
	for _, offset := range []int32{96, 104} {
		emitDomainCmpQwordZeroAtRdi(e, offset)
		stale = append(stale, e.JnzRel32())
	}
	e.MovRaxFromRdiDisp(linuxX64MemoryIslandRowFlagsOffset)
	if locals.closing {
		e.MovEdxFromRdiDisp(domainOwnerRowStateOffset)
		e.Emit(0x83, 0xfa, domainOwnerRowStateOpening) // cmp edx, OPENING
		openingAt := e.JzRel32()
		emitDomainMovRdxImm64(e, uint64(1)<<63)
		e.Emit(0x48, 0x39, 0xd0) // cmp gate, ADMISSION_CLOSED
		stale = append(stale, e.JnzRel32())
		gateDoneAt := e.JmpRel32()
		patchMemoryRuntimeJump(e, openingAt, len(e.Buf))
		e.TestRaxRax()
		stale = append(stale, e.JnzRel32())
		patchMemoryRuntimeJump(e, gateDoneAt, len(e.Buf))
	} else {
		e.TestRaxRax()
		stale = append(stale, e.JnzRel32())
	}
	validAt := e.JmpRel32()
	for _, at := range stale {
		patchMemoryRuntimeJump(e, at, len(e.Buf))
	}
	emitDomainFail(e, locals.failAt, runtimeabi.MemoryRuntimeV2StatusStaleHandle)
	patchMemoryRuntimeJump(e, validAt, len(e.Buf))
}
