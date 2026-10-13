package memrt

import (
	"tetra_language/compiler/internal/backend/x64"
	"tetra_language/compiler/internal/format/tobj"
	"tetra_language/compiler/internal/runtimeabi"
)

const (
	typedOwnerBindActorRow          int32 = -152
	typedOwnerBindActorDomain             = -160
	typedOwnerBindActorAuthority          = -168
	typedOwnerBindActorArena              = -176
	typedOwnerBindActorSlot               = -184
	typedOwnerBindActorOrdinal            = -192
	typedOwnerBindActorRuntimeEntry       = -200
	typedOwnerBindActorFrameBytes         = 208
)

// The registry lock stays held through directory publication. The descriptor's
// generation is the complete Runtime handle-3 generation, never a process epoch
// or a truncated ActorSlot generation. No composite row is read while binding.
func emitMemoryTypedOwnerBindValidateActorRuntime(ctx maintenanceRuntimeEmitterV1) {
	e := ctx.e
	e.MovEaxFromRbpDisp(typedOwnerBindCopyBase + 8)
	e.CmpEaxImm32(int32(runtimeabi.MemoryTypedOwnerResolverActorTaskV2))
	done := e.JnzRel32()
	start := e.JmpRel32()
	failAt := len(e.Buf)
	emitWorkerReleaseRegistryLock(e, typedOwnerBindLocalRoot)
	emitMemoryTypedOwnerBindFailure(e, runtimeabi.MemoryRuntimeV2StatusStaleHandle)
	patchMemoryRuntimeJump(e, start, len(e.Buf))
	emitActorRuntimeAuthentication(e, actorRuntimeAuthLocals{
		root: typedOwnerBindLocalRoot, directory: typedOwnerBindLocalDirectory,
		generation: typedOwnerBindCopyBase + 24,
		entry:      typedOwnerBindActorRuntimeEntry, row: typedOwnerBindActorRow,
		domain: typedOwnerBindActorDomain, authority: typedOwnerBindActorAuthority,
		arena: typedOwnerBindActorArena, slot: typedOwnerBindActorSlot,
		ordinal: typedOwnerBindActorOrdinal, failAt: failAt,
	}, func(kind tobj.ObjectContractKindV1, offset int32, invalid *[]int) {
		emitMemoryTypedOwnerBindDigestAddressV1(ctx, kind, typedOwnerBindLocalHeaderDigest)
		emitMemoryTypedOwnerBindActorDigest(e, offset, typedOwnerBindLocalHeaderDigest, invalid)
	})
	patchMemoryRuntimeJump(e, done, len(e.Buf))
}

func emitMemoryTypedOwnerBindActorDigest(
	e *x64.Emitter, offset, local int32, invalid *[]int,
) {
	for word := 0; word < 4; word++ {
		e.MovRaxFromRdiDisp(offset + int32(word*8))
		emitMemoryTypedOwnerBindLoadDigestWordV1(e, local, word)
		e.Emit(0x48, 0x39, 0xd0)
		*invalid = append(*invalid, e.JnzRel32())
	}
}
