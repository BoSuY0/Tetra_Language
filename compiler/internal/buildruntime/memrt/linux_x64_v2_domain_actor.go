package memrt

import (
	"encoding/binary"

	"tetra_language/compiler/internal/backend/x64"
	"tetra_language/compiler/internal/format/tobj"
	"tetra_language/compiler/internal/runtimeabi"
)

// Shared extension of the open/close frames. The old locals end at -232.
// The digest input is at most 34 domain-separator bytes plus the 256-byte union.
const (
	domainActorDirectory        int32 = -240
	domainActorRuntimeEntry           = -248
	domainActorRuntimeRow             = -256
	domainActorRuntimeDomain          = -264
	domainActorRuntimeAuthority       = -272
	domainActorRuntimeArena           = -280
	domainActorRuntimeSlot            = -288
	domainActorRuntimeOrdinal         = -296
	domainActorEntry                  = -304
	domainActorArenaGeneration        = -312
	domainActorLifecycle              = -320
	domainActorUnionControl           = -328
	domainActorDigest                 = -368
	domainActorDigestInput            = -672
	domainActorFrameBytes             = 672
	domainActorUnionOffset            = 640
)

func emitDomainResolveActorTaskOwner(
	e *x64.Emitter, class domainOwnerClass, locals domainOwnerLocals,
) {
	start := e.JmpRel32()
	failAt := len(e.Buf)
	emitDomainFail(e, locals.failAt, runtimeabi.MemoryRuntimeV2StatusStaleHandle)
	patchMemoryRuntimeJump(e, start, len(e.Buf))
	emitDomainActorEntry(e, locals, failAt)
	runtimeLocals := actorRuntimeAuthLocals{
		root: locals.root, directory: domainActorDirectory,
		generation: domainActorArenaGeneration,
		entry:      domainActorRuntimeEntry, row: domainActorRuntimeRow,
		domain: domainActorRuntimeDomain, authority: domainActorRuntimeAuthority,
		arena: domainActorRuntimeArena, slot: domainActorRuntimeSlot,
		ordinal: domainActorRuntimeOrdinal, failAt: failAt,
	}
	emitActorRuntimeAuthentication(e, runtimeLocals,
		func(kind tobj.ObjectContractKindV1, offset int32, invalid *[]int) {
			var digest [32]byte
			var ok bool
			if kind == tobj.ObjectContractRuntimeOwnerLayoutV1 {
				shape, found := runtimeabi.MemoryTypedOwnerArenaDescriptorForClassV2(
					runtimeabi.MemoryTypedOwnerResolverRuntimeV2, 1,
				)
				digest, ok = shape.LayoutDigest, found
			} else if kind == tobj.ObjectContractActorRuntimeIntegratedV1 {
				digest, ok = runtimeabi.MemoryRuntimeOwnerContractDigestV2(3)
			}
			if !ok {
				panic("missing Actor Runtime contract digest")
			}
			emitDomainActorDigestLiteral(e, offset, digest, invalid)
		})
	emitDomainActorRow(e, class, locals, failAt)
	// The directory entry is immutable, but its authoritative Runtime row has
	// a separate lifecycle. Reacquire it after the composite row was read.
	var invalid []int
	e.MovRdiFromRbpDisp(domainActorRuntimeRow)
	emitActorRuntimeRow(e, runtimeLocals, &invalid, true)
	e.MovRdiFromRbpDisp(domainActorRuntimeEntry)
	emitActorRuntimeEntryGeneration(e, runtimeLocals, &invalid)
	e.MovRdiFromRbpDisp(domainActorEntry)
	emitDomainActorEntryControl(e, &invalid)
	e.MovRaxFromRdiDisp(linuxX64MemoryTypedOwnerEntryArenaGenerationOffset)
	emitDomainMovRdxFromRbp(e, domainActorArenaGeneration)
	e.Emit(0x48, 0x39, 0xd0)
	invalid = append(invalid, e.JnzRel32())
	for _, at := range invalid {
		patchMemoryRuntimeJump(e, at, failAt)
	}
	e.MovRdiFromRbpDisp(locals.row)
	emitDomainOwnerPairAndParent(e, class, locals)
}

func emitDomainActorEntry(e *x64.Emitter, locals domainOwnerLocals, failAt int) {
	emitDomainLoadRootToRdi(e, locals.root)
	e.AddRdiImm32(linuxX64MemoryRootTypedOwnerDirectoryOffset)
	e.MovRaxRdi()
	e.MovMem64RbpDispRax(domainActorDirectory)
	e.MovRaxFromRdiDisp(linuxX64MemoryTypedOwnerDirectoryBoundMaskOffset)
	e.Emit(0xa8, 0x01)
	invalid := []int{e.JzRel32()}
	e.AddRdiImm32(linuxX64MemoryTypedOwnerDirectoryEntriesOffset)
	e.MovRaxRdi()
	e.MovMem64RbpDispRax(domainActorEntry)
	emitDomainActorEntryControl(e, &invalid)
	shape, ok := runtimeabi.MemoryTypedOwnerArenaDescriptorForClassV2(
		runtimeabi.MemoryTypedOwnerResolverActorTaskV2, 1,
	)
	if !ok {
		panic("missing Actor/Task composite descriptor")
	}
	for _, field := range []struct {
		offset int32
		value  uint32
	}{
		{8, uint32(shape.ResolverClass)}, {12, shape.OwnerKindMask},
		{32, shape.ArenaBytes}, {36, shape.RowBytes}, {40, shape.RowCount},
		{44, shape.StateOffset}, {48, shape.GenerationOffset},
		{52, shape.DomainOffset}, {56, shape.AuthorityOffset}, {60, shape.ResolverProfile},
	} {
		emitDomainCmpDwordAtRdi(e, field.offset, int32(field.value))
		invalid = append(invalid, e.JnzRel32())
	}
	emitDomainActorDigestLiteral(e, 64, shape.LayoutDigest, &invalid)
	e.MovRaxFromRdiDisp(linuxX64MemoryTypedOwnerEntryArenaBaseOffset)
	e.TestRaxRax()
	invalid = append(invalid, e.JzRel32())
	e.Emit(0x48, 0xa9, 0x3f, 0x00, 0x00, 0x00)
	invalid = append(invalid, e.JnzRel32())
	e.AddRaxImm32(int32(shape.ArenaBytes))
	invalid = append(invalid, emitWorkerJbRel32(e))
	e.MovRaxFromRdiDisp(linuxX64MemoryTypedOwnerEntryArenaGenerationOffset)
	e.TestRaxRax()
	invalid = append(invalid, e.JzRel32())
	e.MovMem64RbpDispRax(domainActorArenaGeneration)
	for _, at := range invalid {
		patchMemoryRuntimeJump(e, at, failAt)
	}
	e.MovRaxFromRbpDisp(locals.ownerHandle)
	e.SubRaxImm32(1)
	e.CmpRaxImm32(int32(shape.RowCount))
	bounded := emitWorkerJbRel32(e)
	emitDomainFail(e, locals.failAt, runtimeabi.MemoryRuntimeV2StatusInvalidArgument)
	patchMemoryRuntimeJump(e, bounded, len(e.Buf))
	e.Emit(0x48, 0x69, 0xc0) // imul rax, rax, 896 (not a power-of-two stride)
	emitDomainUint32(e, shape.RowBytes)
	e.MovRdxFromRdiDisp(linuxX64MemoryTypedOwnerEntryArenaBaseOffset)
	e.AddRaxRdx()
	e.MovMem64RbpDispRax(locals.row)
}

func emitDomainActorEntryControl(e *x64.Emitter, invalid *[]int) {
	e.MovRaxFromRdiDisp(linuxX64MemoryTypedOwnerEntryControlOffset)
	emitDomainMovRdxImm64(e, uint64(1)<<32|linuxX64MemoryTypedOwnerEntryStateActive)
	e.Emit(0x48, 0x39, 0xd0)
	*invalid = append(*invalid, e.JnzRel32())
}

func emitDomainActorDigestLiteral(
	e *x64.Emitter, offset int32, digest [32]byte, invalid *[]int,
) {
	for word := 0; word < 4; word++ {
		e.MovRaxFromRdiDisp(offset + int32(word*8))
		emitDomainMovRdxImm64(e, binary.LittleEndian.Uint64(digest[word*8:]))
		e.Emit(0x48, 0x39, 0xd0)
		*invalid = append(*invalid, e.JnzRel32())
	}
}
