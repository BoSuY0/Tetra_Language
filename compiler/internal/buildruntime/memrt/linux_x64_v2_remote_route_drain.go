package memrt

import (
	"encoding/binary"

	"tetra_language/compiler/internal/backend/x64"
	"tetra_language/compiler/internal/format/tobj"
	"tetra_language/compiler/internal/runtimeabi"
)

// linuxX64MemoryRemoteRouteDrainSymbol names the hidden route-addressed drain.
//
// `__tetra_memory_trim_v2` quiesces the workers and drains remote work before
// it releases the caches, and it is the owner of none of those routes. The
// worker companion authenticates the caller's own FS, self pointer and control
// word, so it cannot serve that sweep. This entry authenticates the same
// process root, route record and shard, but it is addressed by route ordinal
// and runs the identical reclamation body.
const linuxX64MemoryRemoteRouteDrainSymbol = "__tetra_memrt_route_drain_v1"

// emitMemoryRuntimeRouteDrainV1 emits the route-addressed drain entry.
//
// rdi is the route ordinal, one to the frozen route count, and rsi the item
// budget, one to sixty-four. It returns the status in eax and the drained item
// count in the low half of rdx, exactly like the worker companion. A route
// that is not exactly OPEN with a live shard reports WORKER_NOT_ATTACHED and
// drains nothing: only an OPEN route has an attached owner whose slot the
// sweep is allowed to touch.
func emitMemoryRuntimeRouteDrainV1(ctx maintenanceRuntimeEmitterV1) int {
	e := ctx.e
	e.Emit(0xfc) // cld
	e.PushRbp()
	e.MovRbpRsp()
	e.SubRspImm32(workerMaintenanceFrameBytes)
	e.MovMem64RbpDispRsi(workerMaintenanceLocalMaxItems)
	e.MovMem64RbpDispRdi(workerMaintenanceLocalCurrentFS) // route ordinal
	invalidPatches := make([]int, 0, 8)
	e.CmpRsiImm32(1)
	invalidPatches = append(invalidPatches, e.JlRel32())
	e.CmpRsiImm32(64)
	invalidPatches = append(invalidPatches, e.JgRel32())
	e.MovRaxRdi()
	e.TestRaxRax()
	invalidPatches = append(invalidPatches, e.JzRel32())
	e.CmpRaxImm32(linuxX64MemoryRemoteRouteCount)
	invalidPatches = append(invalidPatches, emitAllocateJaRel32(e))

	notAttachedPatches := make([]int, 0, 24)
	rootRelocAt := emitLinuxX64MemoryRootAddress(e)
	e.MovRaxRdi()
	e.MovMem64RbpDispRax(workerMaintenanceLocalRoot)
	for _, check := range []struct {
		offset int32
		value  int32
	}{
		{linuxX64MemoryRootABIVersionOffset, 2},
		{linuxX64MemoryRootBytesOffset, linuxX64MemoryRootBytes},
		{linuxX64MemoryRootStateOffset, int32(linuxX64MemoryLifecycleActive)},
	} {
		e.MovEaxFromRdiDisp(check.offset)
		e.CmpEaxImm32(check.value)
		notAttachedPatches = append(notAttachedPatches, e.JnzRel32())
	}
	e.MovRaxFromRdiDisp(linuxX64MemoryRootRemoteArenaOffset)
	e.TestRaxRax()
	notAttachedPatches = append(notAttachedPatches, e.JzRel32())
	e.MovRaxFromRdiDisp(linuxX64MemoryRootRemoteArenaBytesOffset)
	e.CmpRaxImm32(linuxX64MemoryRemoteArenaBytes)
	notAttachedPatches = append(notAttachedPatches, e.JnzRel32())
	digest := runtimeabi.MemoryRuntimeRemoteRouteLayoutDigestV1()
	for word := 0; word < 4; word++ {
		e.MovRaxFromRdiDisp(
			linuxX64MemoryRootRemoteRouteLayoutDigestOffset + int32(word*8),
		)
		emitDomainMovRdxImm64(
			e,
			binary.LittleEndian.Uint64(digest[word*8:(word+1)*8]),
		)
		e.Emit(0x48, 0x39, 0xd0)
		notAttachedPatches = append(notAttachedPatches, e.JnzRel32())
	}

	e.MovRaxFromRbpDisp(workerMaintenanceLocalCurrentFS)
	e.AddRaxImm32(-1)
	e.ShlRaxImm8(linuxX64MemoryRemoteRouteShift)
	e.MovR8Rax()
	e.MovRaxFromRbpDisp(workerMaintenanceLocalRoot)
	e.MovRdiRax()
	e.MovRdxFromRdiDisp(linuxX64MemoryRootRemoteArenaOffset)
	e.Emit(0x4c, 0x89, 0xc0) // mov rax, route byte offset
	e.AddRaxRdx()
	e.MovMem64RbpDispRax(workerMaintenanceLocalRoute)

	e.MovRdiRax()
	e.MovRaxFromRdiDisp(linuxX64MemoryRemoteRouteWordOffset)
	emitDomainMovRdxImm64(e, linuxX64MemoryRemoteRouteReservedMask)
	e.Emit(0x48, 0x85, 0xd0) // test rax, rdx
	notAttachedPatches = append(notAttachedPatches, e.JnzRel32())
	e.MovEdxEax()
	e.Emit(0x81, 0xe2)
	emitWorkerUint32(e, int(linuxX64MemoryRemoteRoutePublisherMask))
	e.CmpEdxImm32(63 << 2)
	publishersAt := emitAllocateJbeRel32(e)
	emitWorkerRemoteFatal(e)
	patchMemoryRuntimeJump(e, publishersAt, len(e.Buf))
	e.MovEdxEax()
	e.Emit(0x83, 0xe2, 0x03) // and edx, state mask
	e.CmpEdxImm32(int32(linuxX64MemoryRemoteRouteStateOpen))
	notAttachedPatches = append(notAttachedPatches, e.JnzRel32())
	e.MovRdxRax()
	e.Emit(0x48, 0xc1, 0xea, 0x20) // shr rdx, 32 (route generation)
	e.Emit(0x48, 0x85, 0xd2)       // test rdx, rdx
	notAttachedPatches = append(notAttachedPatches, e.JzRel32())
	e.MovMem64RbpDispRdx(workerMaintenanceLocalFlags)

	e.MovRaxFromRbpDisp(workerMaintenanceLocalRoute)
	e.MovRdiRax()
	e.MovRaxFromRdiDisp(linuxX64MemoryRemoteRouteShardOffset)
	e.TestRaxRax()
	notAttachedPatches = append(notAttachedPatches, e.JzRel32())
	e.MovMem64RbpDispRax(workerMaintenanceLocalShard)
	e.MovRaxFromRbpDisp(workerMaintenanceLocalRoute)
	e.MovRdiRax()
	e.MovRaxFromRdiDisp(linuxX64MemoryRemoteRoutePhysicalIDOffset)
	e.MovR8Rax()
	e.MovRaxFromRbpDisp(workerMaintenanceLocalShard)
	e.MovRdiRax()
	e.MovRaxFromRdiDisp(linuxX64MemoryRemoteShardPhysicalIDOffset)
	e.Emit(0x4c, 0x39, 0xc0) // cmp rax, r8
	notAttachedPatches = append(notAttachedPatches, e.JnzRel32())
	e.MovRaxFromRdiDisp(linuxX64MemoryRemoteShardRouteHandleOffset)
	e.MovMem64RbpDispRax(workerMaintenanceLocalHandle)
	e.MovEaxFromRdiDisp(linuxX64MemoryRemoteShardRouteHandleOffset)
	emitWorkerMovRdxFromRbpDisp(e, workerMaintenanceLocalCurrentFS)
	e.Emit(0x48, 0x39, 0xd0) // handle ordinal against the requested ordinal
	notAttachedPatches = append(notAttachedPatches, e.JnzRel32())
	e.MovRaxFromRbpDisp(workerMaintenanceLocalHandle)
	e.Emit(0x48, 0xc1, 0xe8, 0x20) // shr rax, 32 (handle generation)
	emitWorkerMovRdxFromRbpDisp(e, workerMaintenanceLocalFlags)
	e.Emit(0x48, 0x39, 0xd0)
	notAttachedPatches = append(notAttachedPatches, e.JnzRel32())
	for word := 0; word < 4; word++ {
		e.MovRaxFromRbpDisp(workerMaintenanceLocalShard)
		e.MovRdiRax()
		e.MovRaxFromRdiDisp(
			linuxX64MemoryRemoteShardDigestOffset + int32(word*8),
		)
		emitDomainMovRdxImm64(
			e,
			binary.LittleEndian.Uint64(digest[word*8:(word+1)*8]),
		)
		e.Emit(0x48, 0x39, 0xd0)
		notAttachedPatches = append(notAttachedPatches, e.JnzRel32())
	}

	// An OPEN route always names its attached owner, so the slot the drain
	// parks against is live. The base is still validated before use.
	e.MovRaxFromRbpDisp(workerMaintenanceLocalRoute)
	e.MovRdiRax()
	e.MovRaxFromRdiDisp(linuxX64MemoryRemoteRouteOwnerTLSOffset)
	e.TestRaxRax()
	notAttachedPatches = append(notAttachedPatches, e.JzRel32())
	e.MovMem64RbpDispRax(workerMaintenanceLocalTLS)
	e.MovRdiRax()
	e.Emit(0x48, 0xf7, 0xc7, 0xff, 0x01, 0x00, 0x00) // test rdi, 511
	notAttachedPatches = append(notAttachedPatches, e.JnzRel32())
	e.MovRaxFromRdiDisp(linuxX64MemoryWorkerSelfOffset)
	emitWorkerMovRdxFromRbpDisp(e, workerMaintenanceLocalTLS)
	e.Emit(0x48, 0x39, 0xd0)
	notAttachedPatches = append(notAttachedPatches, e.JnzRel32())
	e.MovRaxFromRdiDisp(linuxX64MemoryWorkerOwnerRouteHandleOffset)
	emitWorkerMovRdxFromRbpDisp(e, workerMaintenanceLocalHandle)
	e.Emit(0x48, 0x39, 0xd0)
	notAttachedPatches = append(notAttachedPatches, e.JnzRel32())

	emitMemoryRuntimeWorkerMaintenanceDrainV1(ctx)

	notAttachedOff := len(e.Buf)
	emitMemoryWorkerMaintenanceReturn(
		e,
		runtimeabi.MemoryRuntimeV2StatusWorkerNotAttached,
		0,
	)
	invalidOff := len(e.Buf)
	emitMemoryWorkerMaintenanceReturn(
		e,
		runtimeabi.MemoryRuntimeV2StatusInvalidArgument,
		0,
	)
	for _, at := range invalidPatches {
		patchMemoryRuntimeJump(e, at, invalidOff)
	}
	for _, at := range notAttachedPatches {
		patchMemoryRuntimeJump(e, at, notAttachedOff)
	}
	return rootRelocAt
}

// emitTrimDrainRouteLocked calls the private route drain for the ordinal held
// in the local slot. The status is discarded: a route that is not exactly OPEN
// has nothing to reclaim, and the caller re-reads the process remote counter
// after the sweep instead of trusting any per-route result.
func emitTrimDrainRouteLocked(
	e *x64.Emitter,
	relocs *[]tobj.Reloc,
	ordinalLocal int32,
) {
	e.MovRaxFromRbpDisp(ordinalLocal)
	e.MovRdiRax()
	e.MovEsiImm32(linuxX64MemoryRemoteDrainMaxItems)
	at := e.CallRel32()
	*relocs = append(*relocs, tobj.Reloc{
		Kind: tobj.RelocCallRel32,
		At:   uint32(at),
		Name: linuxX64MemoryRemoteRouteDrainSymbol,
	})
}
