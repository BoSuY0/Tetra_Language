package memrt

import (
	"tetra_language/compiler/internal/backend/x64"
	"tetra_language/compiler/internal/format/tobj"
	"tetra_language/compiler/internal/runtimeabi"
)

// All fields are caller-owned frame offsets. The registry lock must be held.
// Failure jumps to failAt; the caller retains all lock and operation cleanup.
type actorRuntimeAuthLocals struct {
	root, directory, generation   int32
	entry, row, domain, authority int32
	arena, slot, ordinal          int32
	failAt                        int
}
type actorRuntimeDigestEmitter func(tobj.ObjectContractKindV1, int32, *[]int)

func emitActorRuntimeAuthentication(
	e *x64.Emitter, locals actorRuntimeAuthLocals, digest actorRuntimeDigestEmitter,
) {
	var invalid []int

	emitActorRuntimeEntry(e, locals, digest, &invalid)
	e.MovRaxFromRdiDisp(linuxX64MemoryTypedOwnerEntryArenaBaseOffset)
	e.AddRaxImm32(2 * domainOwnerRowBytes) // closed Runtime handle 3
	e.MovMem64RbpDispRax(locals.row)
	e.MovRdiRax()
	emitActorRuntimeRow(e, locals, &invalid, false)
	e.MovRaxFromRdiDisp(16)
	e.MovMem64RbpDispRax(locals.domain)
	e.MovRaxFromRdiDisp(24)
	e.MovMem64RbpDispRax(locals.authority)
	digest(tobj.ObjectContractActorRuntimeIntegratedV1, 32, &invalid)

	emitDomainResolveOpenHandle(e, domainHandleLocals{
		handle: locals.domain, root: locals.root,
		arena: locals.arena, slot: locals.slot,
		ordinal: locals.ordinal, failAt: locals.failAt,
	})
	e.MovRdiFromRbpDisp(locals.slot)
	budget, ok := runtimeabi.MemoryDomainRuntimeRootBudgetV2(
		runtimeabi.MemoryRuntimeOwnerActorRuntimeRootV2,
	)
	if !ok {
		panic("missing Actor Runtime budget")
	}
	for _, field := range []struct {
		offset int32
		value  uint64
	}{
		{linuxX64MemoryDomainKindOwnerOffset, uint64(runtimeabi.MemoryDomainExternalV2) |
			uint64(runtimeabi.MemoryDomainOwnerRuntimeV2)<<32},
		{linuxX64MemoryDomainOwnerHandleOffset, runtimeabi.MemoryRuntimeOwnerActorRuntimeRootV2},
		{linuxX64MemoryDomainBudgetOffset, budget},
		{linuxX64MemoryDomainParentOffset, runtimeabi.MemoryProcessRootDomainHandleV2},
		{linuxX64MemoryDomainParentAuthorityOffset, linuxX64MemoryProcessAllocatorAuthorityHandle},
	} {
		e.MovRaxFromRdiDisp(field.offset)
		emitDomainMovRdxImm64(e, field.value)
		e.Emit(0x48, 0x39, 0xd0)
		invalid = append(invalid, e.JnzRel32())
	}
	e.MovRaxFromRdiDisp(linuxX64MemoryDomainOwnerGenerationOffset)
	emitDomainMovRdxFromRbp(e, locals.generation)
	e.Emit(0x48, 0x39, 0xd0)
	invalid = append(invalid, e.JnzRel32())
	emitDomainLoadParentAuthority(e, locals.root,
		locals.domain, locals.authority,
		locals.ordinal, 0, locals.failAt)
	e.MovRaxFromRbpDisp(locals.authority)
	e.Emit(0x48, 0x39, 0xd0) // exact ordinal as well as authority generation
	invalid = append(invalid, e.JnzRel32())

	// Reacquire the authoritative row after the domain/authority reads.
	e.MovRdiFromRbpDisp(locals.row)
	emitActorRuntimeRow(e, locals, &invalid, true)
	e.MovRdiFromRbpDisp(locals.entry)
	emitActorRuntimeEntryGeneration(e, locals, &invalid)
	for _, at := range invalid {
		patchMemoryRuntimeJump(e, at, locals.failAt)
	}
}

func emitActorRuntimeEntry(
	e *x64.Emitter, locals actorRuntimeAuthLocals, digest actorRuntimeDigestEmitter, invalid *[]int,
) {
	e.MovRdiFromRbpDisp(locals.directory)
	e.MovRaxFromRdiDisp(linuxX64MemoryTypedOwnerDirectoryBoundMaskOffset)
	e.Emit(0xa8, 0x08) // test al, Runtime bound bit
	*invalid = append(*invalid, e.JzRel32())
	e.AddRdiImm32(linuxX64MemoryTypedOwnerDirectoryEntriesOffset +
		3*linuxX64MemoryTypedOwnerDirectoryEntryBytes)
	e.MovRaxRdi()
	e.MovMem64RbpDispRax(locals.entry)
	emitActorRuntimeEntryGeneration(e, locals, invalid)
	shape, ok := runtimeabi.MemoryTypedOwnerArenaDescriptorForClassV2(
		runtimeabi.MemoryTypedOwnerResolverRuntimeV2, 1,
	)
	if !ok {
		panic("missing Runtime typed-owner descriptor")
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
		*invalid = append(*invalid, e.JnzRel32())
	}
	e.MovRaxFromRdiDisp(linuxX64MemoryTypedOwnerEntryArenaBaseOffset)
	e.TestRaxRax()
	*invalid = append(*invalid, e.JzRel32())
	e.Emit(0x48, 0xa9, 0x3f, 0x00, 0x00, 0x00) // test rax, 63
	*invalid = append(*invalid, e.JnzRel32())
	e.AddRaxImm32(int32(shape.ArenaBytes))
	*invalid = append(*invalid, emitWorkerJbRel32(e))
	digest(tobj.ObjectContractRuntimeOwnerLayoutV1, 64, invalid)
}

func emitActorRuntimeEntryGeneration(
	e *x64.Emitter, locals actorRuntimeAuthLocals, invalid *[]int,
) {
	e.MovRaxFromRdiDisp(linuxX64MemoryTypedOwnerEntryControlOffset)
	emitDomainMovRdxImm64(e, uint64(1)<<32|linuxX64MemoryTypedOwnerEntryStateActive)
	e.Emit(0x48, 0x39, 0xd0)
	*invalid = append(*invalid, e.JnzRel32())
	emitDomainMovRdxFromRbp(e, locals.root)
	e.Emit(0x48, 0x8b, 0x92) // mov rdx, [rdx+root generation]
	emitDomainUint32(e, linuxX64MemoryRootGenerationOffset)
	e.MovRaxFromRdiDisp(linuxX64MemoryTypedOwnerEntryArenaGenerationOffset)
	e.Emit(0x48, 0x39, 0xd0)
	*invalid = append(*invalid, e.JnzRel32())
}

func emitActorRuntimeRow(
	e *x64.Emitter, locals actorRuntimeAuthLocals, invalid *[]int, recheckPair bool,
) {
	e.MovRaxFromRdiDisp(0)
	emitDomainMovRdxImm64(e, uint64(2)<<32|domainOwnerRowStateActive)
	e.Emit(0x48, 0x39, 0xd0) // exact ACTIVE and ordinal 2
	*invalid = append(*invalid, e.JnzRel32())
	e.MovRaxFromRdiDisp(8)
	emitDomainMovRdxFromRbp(e, locals.generation)
	e.Emit(0x48, 0x39, 0xd0)
	*invalid = append(*invalid, e.JnzRel32())
	for _, field := range []struct{ offset, local int32 }{
		{16, locals.domain}, {24, locals.authority},
	} {
		e.MovRaxFromRdiDisp(field.offset)
		if recheckPair {
			emitDomainMovRdxFromRbp(e, field.local)
			e.Emit(0x48, 0x39, 0xd0)
			*invalid = append(*invalid, e.JnzRel32())
		} else {
			e.TestRaxRax()
			*invalid = append(*invalid, e.JzRel32())
		}
	}
}
