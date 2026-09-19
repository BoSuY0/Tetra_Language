package memrt

// Maintenance and remote-route lane support.
//
// These helpers are used by maintenance_v1*.go, linux_x64_v2_remote*.go and
// linux_x64_v2_cache_governor.go. The successor lane reorganised the files they
// used to live in, so they are collected here rather than scattered back into
// files whose successor contents own a different concern.

import (
	"encoding/binary"

	"tetra_language/compiler/internal/backend/x64"
	"tetra_language/compiler/internal/runtimeabi"
)

type domainOwnerShape struct {
	ownerKind  runtimeabi.MemoryDomainOwnerKindV2
	class      runtimeabi.MemoryTypedOwnerResolverClassV2
	ordinal    uint32
	descriptor runtimeabi.MemoryTypedOwnerArenaDescriptorV2
}

func domainOwnerShapes() []domainOwnerShape {
	rows := []struct {
		kind    runtimeabi.MemoryDomainOwnerKindV2
		class   runtimeabi.MemoryTypedOwnerResolverClassV2
		ordinal uint32
	}{
		{runtimeabi.MemoryDomainOwnerTaskV2, runtimeabi.MemoryTypedOwnerResolverActorTaskV2, 0},
		{runtimeabi.MemoryDomainOwnerActorV2, runtimeabi.MemoryTypedOwnerResolverActorTaskV2, 0},
		{runtimeabi.MemoryDomainOwnerRequestV2, runtimeabi.MemoryTypedOwnerResolverRequestV2, 1},
		{runtimeabi.MemoryDomainOwnerIslandV2, runtimeabi.MemoryTypedOwnerResolverIslandV2, 2},
		{runtimeabi.MemoryDomainOwnerRuntimeV2, runtimeabi.MemoryTypedOwnerResolverRuntimeV2, 3},
		{
			runtimeabi.MemoryDomainOwnerSurfaceRenderV2,
			runtimeabi.MemoryTypedOwnerResolverSurfaceRenderV2,
			4,
		},
		{
			runtimeabi.MemoryDomainOwnerSurfaceTextV2,
			runtimeabi.MemoryTypedOwnerResolverSurfaceTextV2,
			5,
		},
	}
	result := make([]domainOwnerShape, 0, len(rows))
	for _, row := range rows {
		descriptor, ok := runtimeabi.MemoryTypedOwnerArenaDescriptorForClassV2(row.class, 1)
		if !ok {
			panic("memory runtime typed-owner descriptor is unavailable")
		}
		result = append(result, domainOwnerShape{
			ownerKind:  row.kind,
			class:      row.class,
			ordinal:    row.ordinal,
			descriptor: descriptor,
		})
	}
	return result
}

func emitMemoryRuntimeShutdownReleaseWorkerLock(e *x64.Emitter) {
	e.Emit(0x4c, 0x89, 0xe7) // mov rdi, r12
	e.AddRdiImm32(linuxX64MemoryRootWorkerRegistryLockOffset)
	e.Emit(0x45, 0x31, 0xc0) // xor r8d, r8d
	e.XchgMem32RdiPtrR8d()
}

func emitMemoryRuntimeShutdownOSError(e *x64.Emitter) {
	e.MovEaxR13d()
	e.MovEcxEax()
	e.MovRaxRcx()
	e.ShlRaxImm8(32)
	e.MovEcxImm32(uint32(runtimeabi.MemoryRuntimeV2StatusOSError))
	e.Emit(0x48, 0x09, 0xc8) // or rax, rcx
	e.PopR13()
	e.PopR12()
	e.Ret()
}

func emitMemoryRuntimeDigestAtRdi(
	e *x64.Emitter,
	digest [32]byte,
	offset int,
) {
	for word := 0; word < len(digest)/8; word++ {
		e.Emit(0x48, 0xb8) // movabs rax, provider digest word
		var raw [8]byte
		binary.LittleEndian.PutUint64(
			raw[:],
			binary.LittleEndian.Uint64(digest[word*8:]),
		)
		e.Emit(raw[:]...)
		e.MovMem64RdiDispRax(
			int32(offset + word*8),
		)
	}
}

func emitDropReleaseDomainOperation(ctx memoryRuntimeDropEmitter) {
	e := ctx.e
	e.MovRaxFromRbpDisp(dropLocalDomainOperationAcquired)
	e.TestRaxRax()
	doneAt := e.JzRel32()
	e.MovR9Rax()
	e.XorEaxEax()
	e.MovMem64RbpDispRax(dropLocalDomainOperationAcquired)
	e.MovRaxFromRbpDisp(dropLocalDomainSlot)
	e.MovRdiRax()
	e.AddRdiImm32(linuxX64MemoryDomainOperationPinsOffset)
	retryAt := len(e.Buf)
	e.MovRaxFromRdiDisp(0)
	e.Emit(0x4c, 0x39, 0xc8) // cmp rax, release count
	enoughAt := e.JaeRel32()
	emitDropFatal(ctx, "MEMRT2008")
	patchMemoryRuntimeJump(e, enoughAt, len(e.Buf))
	e.MovR8Rax()
	e.Emit(0x4d, 0x29, 0xc8) // sub r8, r9
	e.LockCmpxchgMem64RdiPtrR8()
	releasedAt := e.JzRel32()
	e.Emit(0xf3, 0x90)
	retryJumpAt := e.JmpRel32()
	patchMemoryRuntimeJump(e, retryJumpAt, retryAt)
	patchMemoryRuntimeJump(e, releasedAt, len(e.Buf))
	patchMemoryRuntimeJump(e, doneAt, len(e.Buf))
}

func emitTelemetryRemoteDrainAt(
	e *x64.Emitter,
	span bool,
	rootLocal int32,
	workerLocal int32,
	requestedLocal int32,
	usableLocal int32,
	classLocal int32,
) {
	for scope := 0; scope < 3; scope++ {
		switch scope {
		case 0:
			emitTelemetryLoadProcessBase(e, rootLocal)
		case 1:
			emitTelemetryLoadWorkerBase(e, workerLocal)
		case 2:
			if span {
				emitTelemetryLoadClassBase(
					e,
					rootLocal,
					classLocal,
					0,
				)
			} else {
				emitTelemetryLoadClassBase(
					e,
					rootLocal,
					0,
					int(runtimeabi.MemoryTelemetryV4DirectClassID),
				)
			}
		}
		emitTelemetryAddLocalCounter(
			e,
			runtimeabi.MemoryTelemetryV4CounterRequestedBytes,
			requestedLocal,
			0,
			true,
		)
		for _, counter := range []runtimeabi.MemoryTelemetryV4CounterID{
			runtimeabi.MemoryTelemetryV4CounterUsableBytes,
			runtimeabi.MemoryTelemetryV4CounterLiveBytes,
		} {
			emitTelemetryAddLocalCounter(
				e, counter, usableLocal, 0, true,
			)
		}
		for _, counter := range []runtimeabi.MemoryTelemetryV4CounterID{
			runtimeabi.MemoryTelemetryV4CounterLiveAllocations,
			runtimeabi.MemoryTelemetryV4CounterRemotePending,
			runtimeabi.MemoryTelemetryV4CounterQueueDepth,
		} {
			emitTelemetryAddLocalCounter(e, counter, 0, 1, true)
		}
		for _, counter := range []runtimeabi.MemoryTelemetryV4CounterID{
			runtimeabi.MemoryTelemetryV4CounterFreeComplete,
			runtimeabi.MemoryTelemetryV4CounterRemoteDrain,
		} {
			emitTelemetryAddLocalCounter(e, counter, 0, 1, false)
		}
	}
}

func emitTelemetryRemoteMappingTransitionAt(
	e *x64.Emitter,
	span bool,
	cached bool,
	rootLocal int32,
	workerLocal int32,
	mappingLocal int32,
	classLocal int32,
) {
	for scope := 0; scope < 3; scope++ {
		switch scope {
		case 0:
			emitTelemetryLoadProcessBase(e, rootLocal)
		case 1:
			emitTelemetryLoadWorkerBase(e, workerLocal)
		case 2:
			if span {
				emitTelemetryLoadClassBase(
					e,
					rootLocal,
					classLocal,
					0,
				)
			} else {
				emitTelemetryLoadClassBase(
					e,
					rootLocal,
					0,
					int(runtimeabi.MemoryTelemetryV4DirectClassID),
				)
			}
		}
		emitTelemetryAddLocalCounter(
			e,
			runtimeabi.MemoryTelemetryV4CounterCommittedBytes,
			mappingLocal,
			0,
			true,
		)
		if cached {
			for _, counter := range []runtimeabi.MemoryTelemetryV4CounterID{
				runtimeabi.MemoryTelemetryV4CounterDecommittedBytes,
				runtimeabi.MemoryTelemetryV4CounterDecommittedCacheBytes,
			} {
				emitTelemetryAddLocalCounter(
					e,
					counter,
					mappingLocal,
					0,
					false,
				)
			}
			continue
		}
		emitTelemetryAddLocalCounter(
			e,
			runtimeabi.MemoryTelemetryV4CounterReservedBytes,
			mappingLocal,
			0,
			true,
		)
		emitTelemetryAddLocalCounter(
			e,
			runtimeabi.MemoryTelemetryV4CounterReleasedBytes,
			mappingLocal,
			0,
			false,
		)
	}
}
