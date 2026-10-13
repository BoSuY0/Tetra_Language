package memrt

import "tetra_language/compiler/internal/runtimeabi"

func emitIslandBackingOwnerV1(c islandBackingEmitterV1) {
	e := c.e
	var class domainOwnerClass
	for _, candidate := range domainOwnerClasses {
		if candidate.island {
			class = candidate
			break
		}
	}
	if !class.island {
		panic("missing Island typed-owner resolver")
	}
	emitDomainResolveOwnerEntry(e, class, domainOwnerLocals{
		root: domainCloseLocalRoot, ownerHandle: domainCloseLocalOwnerHandle,
		row: c.ownerRow, failAt: c.failAt,
	})
	e.MovRdiFromRbpDisp(c.ownerRow)
	state := int32(1) // OPENING with an already issued complete domain pair
	if c.closing {
		state = 4 // exact CLOSING; RESETTING and OPENING rollback do not qualify
	}
	emitDomainCmpDwordAtRdi(e, 0, state)
	islandBackingRequireV1(c, e.JzRel32(), runtimeabi.MemoryRuntimeV2StatusStaleHandle)
	islandBackingEqualLocalV1(c, 8, domainCloseLocalOwnerGeneration)
	e.MovEaxFromRdiDisp(4)
	emitDomainMovRdxFromRbp(e, domainCloseLocalOwnerHandle)
	e.AddRdxImm32(-1)
	e.Emit(0x48, 0x39, 0xd0)
	islandBackingRequireV1(c, e.JzRel32(), runtimeabi.MemoryRuntimeV2StatusStaleHandle)
	e.MovRaxFromRdiDisp(16)
	e.TestRaxRax()
	islandBackingRequireV1(c, e.JnzRel32(), runtimeabi.MemoryRuntimeV2StatusStaleHandle)
	e.MovRcxRax()
	e.Emit(0x48, 0xc1, 0xe9, 0x30)
	islandBackingRequireV1(c, e.JzRel32(), runtimeabi.MemoryRuntimeV2StatusStaleHandle)
	e.ShlRaxImm8(16)
	e.Emit(0x48, 0x09, 0xd0) // epoch << 16 | ordinal
	emitDomainMovRdxFromRbp(e, islandLocalCapability)
	e.Emit(0x48, 0x39, 0xd0)
	islandBackingRequireV1(c, e.JzRel32(), runtimeabi.MemoryRuntimeV2StatusStaleHandle)
	for _, field := range []struct{ offset, local int32 }{
		{32, domainCloseLocalDomain}, {40, domainCloseLocalAuthority},
	} {
		islandBackingEqualLocalV1(c, field.offset, field.local)
	}
	for _, offset := range []int32{96, 104} {
		emitDomainCmpQwordZeroAtRdi(e, offset)
		islandBackingRequireV1(c, e.JzRel32(), runtimeabi.MemoryRuntimeV2StatusStaleHandle)
	}
	e.MovRaxFromRdiDisp(80)
	wantGate := uint64(0)
	if c.closing {
		wantGate = uint64(1) << 63
	}
	emitDomainMovRdxImm64(e, wantGate)
	e.Emit(0x48, 0x39, 0xd0)
	islandBackingRequireV1(c, e.JzRel32(), runtimeabi.MemoryRuntimeV2StatusStaleHandle)
	e.MovRaxFromRdiDisp(120)
	e.TestRaxRax()
	neverScrubbedAt := e.JzRel32()
	e.AddRaxImm32(1)
	e.MovRdxFromRdiDisp(16)
	e.Emit(0x48, 0x39, 0xd0)
	islandBackingRequireV1(c, e.JzRel32(), runtimeabi.MemoryRuntimeV2StatusStaleHandle)
	patchMemoryRuntimeJump(e, neverScrubbedAt, len(e.Buf))
	if c.closing {
		islandBackingEqualLocalV1(c, 48, islandLocalBase)
		islandBackingEqualLocalV1(c, 64, islandLocalAllocationToken)
		for _, field := range []struct{ offset, local int32 }{
			{24, islandLocalCapacity}, {56, islandLocalRowLogical},
			{72, islandLocalUsed}, {112, islandLocalRowMapped},
		} {
			e.MovRaxFromRdiDisp(field.offset)
			e.MovMem64RbpDispRax(field.local)
		}
		e.MovEaxFromRdiDisp(88)
		e.MovMem64RbpDispRax(islandLocalHeader)
	} else {
		islandBackingEqualLocalV1(c, 24, islandLocalCapacity)
		for _, offset := range []int32{48, 56, 64, 72, 112} {
			emitDomainCmpQwordZeroAtRdi(e, offset)
			islandBackingRequireV1(c, e.JzRel32(), runtimeabi.MemoryRuntimeV2StatusStaleHandle)
		}
	}
	for _, field := range []struct{ offset, local int32 }{
		{88, islandLocalHeader}, {92, islandLocalFlags},
	} {
		e.MovEaxFromRdiDisp(field.offset)
		emitDomainMovRdxFromRbp(e, field.local)
		e.Emit(0x48, 0x39, 0xd0)
		islandBackingRequireV1(c, e.JzRel32(), runtimeabi.MemoryRuntimeV2StatusStaleHandle)
	}
	if c.closing {
		emitIslandBackingGeometryV1(e, c.mapping())
		for _, field := range []struct{ derived, recorded int32 }{
			{islandLocalLogical, islandLocalRowLogical}, {islandLocalMapped, islandLocalRowMapped},
		} {
			e.MovRaxFromRbpDisp(field.derived)
			emitDomainMovRdxFromRbp(e, field.recorded)
			e.Emit(0x48, 0x39, 0xd0)
			islandBackingRequireV1(c, e.JzRel32(), runtimeabi.MemoryRuntimeV2StatusStaleHandle)
		}
	}
}

func emitIslandBackingDomainV1(c islandBackingEmitterV1) {
	e := c.e
	emitDomainResolveOpenHandle(e, domainHandleLocals{
		handle: domainCloseLocalDomain, root: domainCloseLocalRoot,
		arena: domainCloseLocalArena, slot: domainCloseLocalSlot,
		ordinal: domainCloseLocalOrdinal, failAt: c.failAt, allowClosing: c.closing,
	})
	emitDomainCloseAuthenticate(e, c.failAt)
	e.MovRdiFromRbpDisp(domainCloseLocalSlot)
	state := int32(linuxX64MemoryDomainStateOpen)
	if c.closing {
		state = int32(linuxX64MemoryDomainStateClosing)
	}
	e.MovEaxFromRdiDisp(linuxX64MemoryDomainControlOffset)
	e.CmpEaxImm32(state)
	islandBackingRequireV1(c, e.JzRel32(), runtimeabi.MemoryRuntimeV2StatusStaleHandle)
	e.MovRaxFromRdiDisp(linuxX64MemoryDomainKindOwnerOffset)
	emitDomainMovRdxImm64(e, uint64(runtimeabi.MemoryDomainOwnerIslandV2)<<32|
		uint64(runtimeabi.MemoryDomainIslandV2))
	e.Emit(0x48, 0x39, 0xd0)
	islandBackingRequireV1(c, e.JzRel32(), runtimeabi.MemoryRuntimeV2StatusStaleHandle)
	islandBackingEqualLocalV1(c, linuxX64MemoryDomainBudgetOffset, islandLocalCapacity)
	for _, offset := range []int32{linuxX64MemoryDomainOperationPinsOffset,
		linuxX64MemoryDomainRemotePendingOffset, linuxX64MemoryDomainChildCountOffset} {
		emitDomainCmpQwordZeroAtRdi(e, offset)
		islandBackingRequireV1(c, e.JzRel32(), runtimeabi.MemoryRuntimeV2StatusBusy)
	}
	for _, offset := range []int32{linuxX64MemoryDomainLiveBlocksOffset,
		linuxX64MemoryDomainLiveBytesOffset, linuxX64MemoryDomainRequestedBytesOffset,
		linuxX64MemoryDomainUsableBytesOffset, linuxX64MemoryDomainPeakLiveBytesOffset} {
		if c.closing && offset != linuxX64MemoryDomainLiveBlocksOffset {
			islandBackingEqualLocalV1(c, offset, islandLocalCapacity)
		} else {
			want := uint64(0)
			if c.closing {
				want = 1
			}
			e.MovRaxFromRdiDisp(offset)
			emitDomainMovRdxImm64(e, want)
			e.Emit(0x48, 0x39, 0xd0)
			islandBackingRequireV1(c, e.JzRel32(), runtimeabi.MemoryRuntimeV2StatusStaleHandle)
		}
	}
}
