package memrt

import (
	"encoding/binary"

	"tetra_language/compiler/internal/format/tobj"
	"tetra_language/compiler/internal/runtimeabi"
)

func emitIslandBackingRouteV1(c islandBackingEmitterV1) {
	e := c.e
	e.MovRaxFromRbpDisp(islandLocalRouteHandle)
	e.MovEdxEax()
	e.TestEdxEdx()
	islandBackingRequireV1(c, e.JnzRel32(), runtimeabi.MemoryRuntimeV2StatusStaleHandle)
	e.CmpEdxImm32(linuxX64MemoryRemoteRouteCount)
	islandBackingRequireV1(c, emitAllocateJbeRel32(e), runtimeabi.MemoryRuntimeV2StatusStaleHandle)
	e.MovEaxEdx()
	e.AddRaxImm32(-1)
	e.ShlRaxImm8(linuxX64MemoryRemoteRouteShift)
	e.MovR8Rax()
	emitDomainLoadRootToRdi(e, domainCloseLocalRoot)
	e.MovRdxFromRdiDisp(linuxX64MemoryRootRemoteArenaOffset)
	e.TestRdxRdx()
	islandBackingRequireV1(c, e.JnzRel32(), runtimeabi.MemoryRuntimeV2StatusStaleHandle)
	e.Emit(0x4c, 0x89, 0xc0)
	e.AddRaxRdx()
	e.MovMem64RbpDispRax(islandLocalRoute)
	e.MovRdiRax()
	e.MovRaxFromRdiDisp(linuxX64MemoryRemoteRouteWordOffset)
	emitDomainMovRdxImm64(e, linuxX64MemoryRemoteRouteReservedMask)
	e.Emit(0x48, 0x85, 0xd0)
	islandBackingRequireV1(c, e.JzRel32(), runtimeabi.MemoryRuntimeV2StatusStaleHandle)
	e.MovEdxEax()
	e.Emit(0x81, 0xe2)
	emitDomainUint32(e, uint32(linuxX64MemoryRemoteRoutePublisherMask))
	e.CmpEdxImm32(63 << 2)
	islandBackingRequireV1(c, emitAllocateJbeRel32(e), runtimeabi.MemoryRuntimeV2StatusStaleHandle)
	e.MovEdxEax()
	e.Emit(0x83, 0xe2, 3)
	e.CmpEdxImm32(int32(linuxX64MemoryRemoteRouteStateOpen))
	islandBackingRequireV1(c, e.JzRel32(), runtimeabi.MemoryRuntimeV2StatusStaleHandle)
	e.Emit(0x48, 0xc1, 0xe8, 0x20)
	e.TestRaxRax()
	islandBackingRequireV1(c, e.JnzRel32(), runtimeabi.MemoryRuntimeV2StatusStaleHandle)
	emitDomainMovRdxFromRbp(e, islandLocalRouteHandle)
	e.Emit(0x48, 0xc1, 0xea, 0x20, 0x48, 0x39, 0xd0)
	islandBackingRequireV1(c, e.JzRel32(), runtimeabi.MemoryRuntimeV2StatusStaleHandle)
}

func islandBackingLiveCountersV1() []struct{ base, offset, value int32 } {
	return []struct{ base, offset, value int32 }{
		{domainCloseLocalRoot, linuxX64MemoryRootLiveCountOffset, 0},
		{domainCloseLocalRoot, linuxX64MemoryRootLiveLogicalBytesOffset, islandLocalLogical},
		{islandLocalRoute, linuxX64MemoryRemoteRouteOwnerLiveCountOffset, 0},
		{islandLocalRoute, linuxX64MemoryRemoteRouteOwnerLiveLogicalOffset, islandLocalLogical},
	}
}

func emitIslandBackingReserveV1(c islandBackingEmitterV1) {
	e := c.e
	emitIslandBackingRootDigestsV1(c, false)
	emitIslandBackingGovernorV1(c)
	for _, field := range islandBackingLiveCountersV1() {
		e.MovRdiFromRbpDisp(field.base)
		e.MovRaxFromRdiDisp(field.offset)
		if field.value == 0 {
			e.AddRaxImm32(1)
		} else {
			emitDomainMovRdxFromRbp(e, field.value)
			e.AddRaxRdx()
		}
		islandBackingRequireV1(c, e.JaeRel32(), runtimeabi.MemoryRuntimeV2StatusResourceExhausted)
		limit := uint64(linuxX64MemoryRootMaxLiveCount)
		if field.value != 0 {
			limit = linuxX64MemoryRootMaxLiveLogicalBytes
		}
		emitDomainMovRdxImm64(e, limit)
		e.Emit(0x48, 0x39, 0xd0)
		islandBackingRequireV1(c, emitAllocateJbeRel32(e),
			runtimeabi.MemoryRuntimeV2StatusResourceExhausted)
	}
	e.MovRaxFromRbpDisp(islandLocalFlags)
	e.TestRaxRax()
	normalAt := e.JzRel32()
	emitDomainLoadRootToRdi(e, domainCloseLocalRoot)
	e.MovRaxFromRdiDisp(linuxX64MemoryRootIslandDebugReservedVirtualBytesOffset)
	emitDomainMovRdxFromRbp(e, islandLocalMapped)
	e.AddRaxRdx()
	islandBackingRequireV1(c, e.JaeRel32(), runtimeabi.MemoryRuntimeV2StatusResourceExhausted)
	emitDomainMovRdxImm64(e, linuxX64MemoryRootIslandDebugVirtualCap)
	e.Emit(0x48, 0x39, 0xd0)
	islandBackingRequireV1(c, emitAllocateJbeRel32(e),
		runtimeabi.MemoryRuntimeV2StatusResourceExhausted)
	e.MovRaxFromRdiDisp(linuxX64MemoryRootIslandDebugReservedMappingCountOffset)
	e.CmpRaxImm32(linuxX64MemoryRootIslandDebugMappingCap)
	islandBackingRequireV1(c, emitWorkerJbRel32(e), runtimeabi.MemoryRuntimeV2StatusResourceExhausted)
	patchMemoryRuntimeJump(e, normalAt, len(e.Buf))
	// All failure branches precede reservation. Concurrent generic drops can
	// only lower live counters while this registry lock excludes allocators.
	for _, field := range islandBackingLiveCountersV1() {
		e.MovRdiFromRbpDisp(field.base)
		e.AddRdiImm32(field.offset)
		if field.value == 0 {
			e.MovR8dImm32(1)
		} else {
			e.MovRaxFromRbpDisp(field.value)
			e.MovR8Rax()
		}
		e.LockXaddMem64RdiPtrR8()
	}
	e.MovRdiFromRbpDisp(domainCloseLocalSlot)
	e.MovEaxImm32(1)
	e.MovMem64RdiDispRax(linuxX64MemoryDomainLiveBlocksOffset)
	e.MovRaxFromRbpDisp(islandLocalCapacity)
	e.MovMem64RdiDispRax(linuxX64MemoryDomainLiveBytesOffset)
	e.MovRaxFromRbpDisp(islandLocalFlags)
	e.TestRaxRax()
	noDebugAt := e.JzRel32()
	emitDomainLoadRootToRdi(e, domainCloseLocalRoot)
	emitAllocateAddChildCounterLocked(e,
		linuxX64MemoryRootIslandDebugReservedVirtualBytesOffset, islandLocalMapped)
	emitDomainAddQwordAtRdi(e, linuxX64MemoryRootIslandDebugReservedMappingCountOffset, 1)
	patchMemoryRuntimeJump(e, noDebugAt, len(e.Buf))
	emitDomainSetFlag(e, islandLocalReserved)
}

func emitIslandBackingDebitLiveV1(c islandBackingEmitterV1) {
	e := c.e
	e.MovRdiFromRbpDisp(domainCloseLocalSlot)
	e.XorEaxEax()
	e.MovMem64RdiDispRax(linuxX64MemoryDomainLiveBlocksOffset)
	e.MovMem64RdiDispRax(linuxX64MemoryDomainLiveBytesOffset)
	fields := islandBackingLiveCountersV1()
	for i := len(fields) - 1; i >= 0; i-- {
		field := fields[i]
		e.MovRdiFromRbpDisp(field.base)
		e.AddRdiImm32(field.offset)
		if field.value == 0 {
			e.MovRaxImm64(^uint64(0))
		} else {
			e.MovRaxFromRbpDisp(field.value)
			e.Emit(0x48, 0xf7, 0xd8) // neg rax
		}
		e.MovR8Rax()
		e.LockXaddMem64RdiPtrR8()
	}
}

func emitIslandBackingRollbackV1(c islandBackingEmitterV1) {
	e := c.e
	e.MovRaxFromRbpDisp(islandLocalFlags)
	e.TestRaxRax()
	normalAt := e.JzRel32()
	emitDomainLoadRootToRdi(e, domainCloseLocalRoot)
	e.MovRaxFromRdiDisp(linuxX64MemoryRootIslandDebugReservedVirtualBytesOffset)
	emitDomainMovRdxFromRbp(e, islandLocalMapped)
	e.Emit(0x48, 0x29, 0xd0)
	e.MovMem64RdiDispRax(linuxX64MemoryRootIslandDebugReservedVirtualBytesOffset)
	emitDomainAddQwordAtRdi(e, linuxX64MemoryRootIslandDebugReservedMappingCountOffset, -1)
	patchMemoryRuntimeJump(e, normalAt, len(e.Buf))
	emitIslandBackingDebitLiveV1(c)
}

func emitIslandBackingPreflightCloseV1(c islandBackingEmitterV1) {
	e := c.e
	emitIslandBackingRootDigestsV1(c, true)
	emitIslandBackingGovernorV1(c)
	emitDomainCloseCheckParent(e)
	e.MovRdiFromRbpDisp(domainCloseLocalArena)
	e.MovEaxFromRdiDisp(linuxX64MemoryDomainHeaderFreeCountOffset)
	e.CmpEaxImm32(linuxX64MemoryDomainSlotCount)
	islandBackingRequireV1(c, emitWorkerJbRel32(e), runtimeabi.MemoryRuntimeV2StatusStaleHandle)
	for _, field := range islandBackingLiveCountersV1() {
		e.MovRdiFromRbpDisp(field.base)
		e.MovRaxFromRdiDisp(field.offset)
		if field.value == 0 {
			e.CmpRaxImm32(1)
		} else {
			emitDomainMovRdxFromRbp(e, field.value)
			e.Emit(0x48, 0x39, 0xd0)
		}
		islandBackingRequireV1(c, e.JaeRel32(), runtimeabi.MemoryRuntimeV2StatusStaleHandle)
		limit := uint64(linuxX64MemoryRootMaxLiveCount)
		if field.value != 0 {
			limit = linuxX64MemoryRootMaxLiveLogicalBytes
		}
		emitDomainMovRdxImm64(e, limit)
		e.Emit(0x48, 0x39, 0xd0)
		islandBackingRequireV1(c, emitAllocateJbeRel32(e), runtimeabi.MemoryRuntimeV2StatusStaleHandle)
	}
	e.MovRaxFromRbpDisp(islandLocalFlags)
	e.TestRaxRax()
	normalAt := e.JzRel32()
	emitDomainLoadRootToRdi(e, domainCloseLocalRoot)
	for _, field := range []struct{ reserved, retained, value int32 }{
		{linuxX64MemoryRootIslandDebugReservedVirtualBytesOffset,
			linuxX64MemoryRootIslandDebugRetainedVirtualBytesOffset, islandLocalMapped},
		{linuxX64MemoryRootIslandDebugReservedMappingCountOffset,
			linuxX64MemoryRootIslandDebugRetainedMappingCountOffset, 0},
	} {
		e.MovRaxFromRdiDisp(field.reserved)
		e.MovRdxFromRdiDisp(field.retained)
		e.Emit(0x48, 0x29, 0xd0)
		if field.value == 0 {
			e.CmpRaxImm32(1)
		} else {
			emitDomainMovRdxFromRbp(e, field.value)
			e.Emit(0x48, 0x39, 0xd0)
		}
		islandBackingRequireV1(c, e.JaeRel32(), runtimeabi.MemoryRuntimeV2StatusStaleHandle)
	}
	e.MovRaxFromRdiDisp(linuxX64MemoryRootIslandDebugRetentionSequenceOffset)
	e.AddRaxImm32(1)
	islandBackingRequireV1(c, e.JaeRel32(), runtimeabi.MemoryRuntimeV2StatusResourceExhausted)
	e.MovMem64RbpDispRax(islandLocalRetentionSequence)
	patchMemoryRuntimeJump(e, normalAt, len(e.Buf))
}

func emitIslandBackingGovernorV1(c islandBackingEmitterV1) {
	e := c.e
	emitDomainLoadRootToRdi(e, domainCloseLocalRoot)
	for _, field := range []struct {
		offset int32
		value  uint64
	}{
		{linuxX64MemoryRootMaxLiveCountOffset, linuxX64MemoryRootMaxLiveCount},
		{linuxX64MemoryRootMaxLiveLogicalBytesOffset, linuxX64MemoryRootMaxLiveLogicalBytes},
		{linuxX64MemoryRootIslandDebugVirtualCapOffset, linuxX64MemoryRootIslandDebugVirtualCap},
		{linuxX64MemoryRootIslandDebugMappingCapOffset, linuxX64MemoryRootIslandDebugMappingCap},
	} {
		e.MovRaxFromRdiDisp(field.offset)
		emitDomainMovRdxImm64(e, field.value)
		e.Emit(0x48, 0x39, 0xd0)
		islandBackingRequireV1(c, e.JzRel32(), runtimeabi.MemoryRuntimeV2StatusStaleHandle)
	}
	for _, field := range []struct {
		reserved, retained int32
		limit              uint64
	}{
		{linuxX64MemoryRootIslandDebugReservedVirtualBytesOffset,
			linuxX64MemoryRootIslandDebugRetainedVirtualBytesOffset,
			linuxX64MemoryRootIslandDebugVirtualCap},
		{linuxX64MemoryRootIslandDebugReservedMappingCountOffset,
			linuxX64MemoryRootIslandDebugRetainedMappingCountOffset,
			linuxX64MemoryRootIslandDebugMappingCap},
	} {
		e.MovRaxFromRdiDisp(field.reserved)
		emitDomainMovRdxImm64(e, field.limit)
		e.Emit(0x48, 0x39, 0xd0)
		islandBackingRequireV1(c, emitAllocateJbeRel32(e), runtimeabi.MemoryRuntimeV2StatusStaleHandle)
		e.MovRdxFromRdiDisp(field.retained)
		e.Emit(0x48, 0x39, 0xd0)
		islandBackingRequireV1(c, e.JaeRel32(), runtimeabi.MemoryRuntimeV2StatusStaleHandle)
	}
	for _, field := range []struct{ bytes, count int32 }{
		{linuxX64MemoryRootIslandDebugReservedVirtualBytesOffset,
			linuxX64MemoryRootIslandDebugReservedMappingCountOffset},
		{linuxX64MemoryRootIslandDebugRetainedVirtualBytesOffset,
			linuxX64MemoryRootIslandDebugRetainedMappingCountOffset},
	} {
		e.MovRaxFromRdiDisp(field.bytes)
		e.Emit(0x48, 0xa9, 0xff, 0x0f, 0, 0)
		islandBackingRequireV1(c, e.JzRel32(), runtimeabi.MemoryRuntimeV2StatusStaleHandle)
		e.MovRdxFromRdiDisp(field.count)
		e.TestRdxRdx()
		nonzeroAt := e.JnzRel32()
		e.TestRaxRax()
		islandBackingRequireV1(c, e.JzRel32(), runtimeabi.MemoryRuntimeV2StatusStaleHandle)
		patchMemoryRuntimeJump(e, nonzeroAt, len(e.Buf))
		e.ShlRdxImm8(12)
		e.Emit(0x48, 0x39, 0xd0)
		islandBackingRequireV1(c, e.JaeRel32(), runtimeabi.MemoryRuntimeV2StatusStaleHandle)
	}
}

// The provider may bind an initially zero root only on successful publication.
// Existing nonzero identities must match the canonical requirement rows.
func emitIslandBackingRootDigestsV1(c islandBackingEmitterV1, requireBound bool) {
	e := c.e
	profile, err := tobj.NewObjectRequirementProfileV1("linux-x64",
		tobj.ObjectRequirementUsesMemoryV1|tobj.ObjectRequirementOwnerIslandV1|
			tobj.ObjectRequirementIslandBackingV1)
	if err != nil {
		panic(err)
	}
	for _, field := range []struct {
		kind   tobj.ObjectContractKindV1
		offset int32
	}{
		{tobj.ObjectContractIslandLayoutV1, linuxX64MemoryRootIslandLayoutDigestOffset},
		{tobj.ObjectContractIslandBackingProviderV1, linuxX64MemoryRootIslandBackingProviderDigestOffset},
	} {
		var digest [32]byte
		for _, row := range profile.Rows {
			if row.Kind == field.kind {
				digest = row.Digest
			}
		}
		if digest == [32]byte{} {
			panic("missing Island backing digest")
		}
		emitDomainLoadRootToRdi(e, domainCloseLocalRoot)
		zeroAt := -1
		if !requireBound {
			e.XorEaxEax()
			for word := int32(0); word < 4; word++ {
				e.MovRdxFromRdiDisp(field.offset + word*8)
				e.Emit(0x48, 0x09, 0xd0)
			}
			zeroAt = e.JzRel32()
		}
		for word := int32(0); word < 4; word++ {
			e.MovRaxFromRdiDisp(field.offset + word*8)
			emitDomainMovRdxImm64(e, binary.LittleEndian.Uint64(digest[word*8:word*8+8]))
			e.Emit(0x48, 0x39, 0xd0)
			islandBackingRequireV1(c, e.JzRel32(), runtimeabi.MemoryRuntimeV2StatusStaleHandle)
		}
		if zeroAt >= 0 {
			patchMemoryRuntimeJump(e, zeroAt, len(e.Buf))
		}
	}
}

func emitIslandBackingPublishRootDigestsV1(c islandBackingEmitterV1) {
	profile, err := tobj.NewObjectRequirementProfileV1("linux-x64",
		tobj.ObjectRequirementUsesMemoryV1|tobj.ObjectRequirementOwnerIslandV1|
			tobj.ObjectRequirementIslandBackingV1)
	if err != nil {
		panic(err)
	}
	emitDomainLoadRootToRdi(c.e, domainCloseLocalRoot)
	for _, row := range profile.Rows {
		var offset int32
		switch row.Kind {
		case tobj.ObjectContractIslandLayoutV1:
			offset = linuxX64MemoryRootIslandLayoutDigestOffset
		case tobj.ObjectContractIslandBackingProviderV1:
			offset = linuxX64MemoryRootIslandBackingProviderDigestOffset
		default:
			continue
		}
		for word := int32(0); word < 4; word++ {
			c.e.MovRaxImm64(binary.LittleEndian.Uint64(row.Digest[word*8 : word*8+8]))
			c.e.MovMem64RdiDispRax(offset + word*8)
		}
	}
}
