package memrt

import (
	"encoding/binary"
	"fmt"

	"tetra_language/compiler/codegen/backend/x64"
	"tetra_language/compiler/ir/format/tobj"
	"tetra_language/compiler/runtime/runtimeabi"
)

const linuxSysFutex = 202

const (
	linuxX64MemoryRemoteRouteCount       = runtimeabi.MemrtRemoteRouteCountV1
	linuxX64MemoryRemoteRouteBytes       = runtimeabi.MemrtRemoteRouteBytesV1
	linuxX64MemoryRemoteRouteShift       = 6
	linuxX64MemoryRemoteOwnerRouteBytes  = runtimeabi.MemrtRemoteRouteTableBytesV1
	linuxX64MemoryRemoteLaneCount        = runtimeabi.MemrtRemoteLaneCountV1
	linuxX64MemoryRemoteLaneBytes        = runtimeabi.MemrtRemoteLaneBytesV1
	linuxX64MemoryRemoteShardHeaderBytes = 64
	linuxX64MemoryRemoteShardBytes       = runtimeabi.MemrtRemoteShardBytesV1
	linuxX64MemoryRemoteShardShift       = 10
	linuxX64MemoryRemoteArenaBytes       = runtimeabi.MemrtRemoteArenaBytesV1
)

const (
	linuxX64MemoryRemoteRouteWordOffset             int32 = 0
	linuxX64MemoryRemoteRouteOwnerTLSOffset               = 8
	linuxX64MemoryRemoteRoutePhysicalIDOffset             = 16
	linuxX64MemoryRemoteRouteShardOffset                  = 24
	linuxX64MemoryRemoteRouteOwnerLiveCountOffset         = 32
	linuxX64MemoryRemoteRouteOwnerLiveLogicalOffset       = 40
	linuxX64MemoryRemoteRoutePendingCountOffset           = 48
	linuxX64MemoryRemoteRoutePendingLogicalOffset         = 56
)

const (
	linuxX64MemoryRemoteRouteStateEmpty uint64 = iota
	linuxX64MemoryRemoteRouteStateOpen
	linuxX64MemoryRemoteRouteStateClosing
	linuxX64MemoryRemoteRouteStateRevoked
)

const (
	linuxX64MemoryRemoteRouteStateMask      uint64 = 0x0000_0000_0000_0003
	linuxX64MemoryRemoteRoutePublisherMask  uint64 = 0x0000_0000_0000_01fc
	linuxX64MemoryRemoteRouteReservedMask   uint64 = 0x0000_0000_ffff_fe00
	linuxX64MemoryRemoteRouteGenerationMask uint64 = 0xffff_ffff_0000_0000
)

const (
	linuxX64MemoryRemoteShardRouteHandleOffset int32 = 0
	linuxX64MemoryRemoteShardPhysicalIDOffset        = 8
	linuxX64MemoryRemoteShardDigestOffset            = 16
	linuxX64MemoryRemoteShardDrainCursorOffset       = 48
	linuxX64MemoryRemoteShardReservedOffset          = 52
	linuxX64MemoryRemoteShardDrainEpochOffset        = 56
	linuxX64MemoryRemoteShardLanesOffset             = 64
)

const (
	linuxX64MemoryRemoteLaneHeadOffset         int32 = 0
	linuxX64MemoryRemoteLaneTailOffset               = 8
	linuxX64MemoryRemoteLaneCountOffset              = 16
	linuxX64MemoryRemoteLaneLogicalBytesOffset       = 24
	linuxX64MemoryRemoteLaneStubOffset               = 32
	linuxX64MemoryRemoteLaneStubNextOffset           = 32
	linuxX64MemoryRemoteLaneStubReservedOffset       = 40
)

func validateLinuxX64RemoteLayout() error {
	if linuxX64MemoryRemoteRouteCount != linuxX64MemoryWorkerSlotCount ||
		linuxX64MemoryRemoteRouteBytes != 1<<linuxX64MemoryRemoteRouteShift ||
		linuxX64MemoryRemoteOwnerRouteBytes+
			linuxX64MemoryRemoteRouteCount*linuxX64MemoryRemoteShardBytes !=
			linuxX64MemoryRemoteArenaBytes {
		return fmt.Errorf("memory runtime remote arena has a noncanonical extent")
	}
	if linuxX64MemoryRemoteShardBytes != 1<<linuxX64MemoryRemoteShardShift ||
		linuxX64MemoryRemoteShardLanesOffset+
			linuxX64MemoryRemoteLaneCount*linuxX64MemoryRemoteLaneBytes != 640 ||
		linuxX64MemoryRemoteLaneStubOffset+32 != linuxX64MemoryRemoteLaneBytes {
		return fmt.Errorf("memory runtime remote shard has a noncanonical lane layout")
	}
	return nil
}

func buildLinuxX64RemoteCandidateObject() (*tobj.Object, error) {
	return (memoryProviderBuilder{}).buildRemoteCandidateObject()
}

func (b memoryProviderBuilder) buildRemoteCandidateObject() (*tobj.Object, error) {
	if err := validateLinuxX64RemoteLayout(); err != nil {
		return nil, err
	}
	obj, err := b.buildDomainCandidateObject()
	if err != nil {
		return nil, err
	}
	obj, err = b.addAllocationCandidate(obj, true, true)
	if err != nil {
		return nil, err
	}
	return b.addDropCandidate(obj, true, true)
}

// emitWorkerEnsureRemoteRoute reserves the process-wide route arena once and
// initializes the current never-reused worker slot while the worker registry
// lock is held. The route remains EMPTY until the worker becomes ACTIVE.
func emitWorkerEnsureRemoteRoute(e *x64.Emitter) {
	emitWorkerLoadRootToRdi(e, workerAttachLocalRoot)
	e.MovRaxFromRdiDisp(linuxX64MemoryRootRemoteArenaOffset)
	e.TestRaxRax()
	readyAt := e.JnzRel32()
	e.XorEaxEax()
	e.MovRdiRax()
	e.MovRaxImm64(linuxX64MemoryRemoteArenaBytes)
	e.MovRsiRax()
	e.MovEdxImm32(3)
	e.MovR10dImm32(0x22)
	e.Emit(0x49, 0xc7, 0xc0, 0xff, 0xff, 0xff, 0xff)
	e.Emit(0x45, 0x31, 0xc9)
	e.MovEaxImm32(linuxSysMmap)
	e.Syscall()
	e.SparseMetadataNoHugePagesV10c()
	e.TestRaxRax()
	mappedAt := e.JgeRel32()
	e.NegEax()
	e.MovMem32RbpDispEax(workerAttachLocalErrno)
	emitWorkerAttachLockedOSError(e)
	patchMemoryRuntimeJump(e, mappedAt, len(e.Buf))
	e.MovRdxRax()
	emitWorkerLoadRootToRdi(e, workerAttachLocalRoot)
	e.MovMem64RdiDispRdx(linuxX64MemoryRootRemoteArenaOffset)
	patchMemoryRuntimeJump(e, readyAt, len(e.Buf))
	emitWorkerLoadRootToRdi(e, workerAttachLocalRoot)
	e.MovRaxFromRdiDisp(linuxX64MemoryRootRemoteArenaOffset)
	e.MovMem64RbpDispRax(workerAttachLocalRemoteArena)

	emitWorkerLoadRootToRdi(e, workerAttachLocalRoot)
	e.MovRaxFromRdiDisp(linuxX64MemoryRootRemoteArenaBytesOffset)
	e.CmpRaxImm32(linuxX64MemoryRemoteArenaBytes)
	bytesAt := e.JzRel32()
	emitWorkerRemoteFatal(e)
	patchMemoryRuntimeJump(e, bytesAt, len(e.Buf))
	digest := runtimeabi.MemoryRuntimeRemoteRouteLayoutDigestV1()
	for word := 0; word < 4; word++ {
		e.MovRaxFromRdiDisp(linuxX64MemoryRootRemoteRouteLayoutDigestOffset + int32(word*8))
		emitDomainMovRdxImm64(
			e,
			binary.LittleEndian.Uint64(
				digest[word*8:(word+1)*8],
			),
		)
		e.Emit(0x48, 0x39, 0xd0)
		digestAt := e.JzRel32()
		emitWorkerRemoteFatal(e)
		patchMemoryRuntimeJump(e, digestAt, len(e.Buf))
	}

	// Derive the route ordinal from the authenticated TLS slot.
	emitWorkerLoadRootToRdi(e, workerAttachLocalRoot)
	e.MovRdxFromRdiDisp(linuxX64MemoryRootWorkerArenaOffset)
	e.MovRaxFromRbpDisp(workerAttachLocalSlot)
	e.Emit(0x48, 0x29, 0xd0) // sub rax, rdx
	e.Emit(0x48, 0xc1, 0xe8, byte(linuxX64MemoryWorkerSlotShift))
	e.MovR8Rax()
	e.ShlRaxImm8(linuxX64MemoryRemoteRouteShift)
	emitWorkerMovRdxFromRbpDisp(e, workerAttachLocalRemoteArena)
	e.AddRaxRdx()
	e.MovMem64RbpDispRax(workerAttachLocalRoute)
	e.Emit(0x4c, 0x89, 0xc0) // mov rax, r8
	e.ShlRaxImm8(linuxX64MemoryRemoteShardShift)
	e.AddRaxImm32(linuxX64MemoryRemoteOwnerRouteBytes)
	emitWorkerMovRdxFromRbpDisp(e, workerAttachLocalRemoteArena)
	e.AddRaxRdx()
	e.MovMem64RbpDispRax(workerAttachLocalRemoteShard)
	e.Emit(0x4c, 0x89, 0xc0) // mov rax, r8
	e.AddRaxImm32(1)
	e.MovRdxRax()
	e.ShlRaxImm8(32)
	e.Emit(0x48, 0x09, 0xd0) // or rax, rdx
	e.MovMem64RbpDispRax(workerAttachLocalRouteHandle)

	// A never-reused slot must still be all zero before its only publication.
	e.MovRaxFromRbpDisp(workerAttachLocalRoute)
	e.MovRdiRax()
	for offset := int32(0); offset < linuxX64MemoryRemoteRouteBytes; offset += 8 {
		e.MovRaxFromRdiDisp(offset)
		e.TestRaxRax()
		zeroAt := e.JzRel32()
		emitWorkerRemoteFatal(e)
		patchMemoryRuntimeJump(e, zeroAt, len(e.Buf))
	}
	e.MovRaxFromRbpDisp(workerAttachLocalRouteHandle)
	e.Emit(0x48, 0xc1, 0xe8, 0x20)
	e.ShlRaxImm8(32)
	e.MovMem64RdiDispRax(linuxX64MemoryRemoteRouteWordOffset)
	e.MovRaxFromRbpDisp(workerAttachLocalSlot)
	e.MovMem64RdiDispRax(linuxX64MemoryRemoteRouteOwnerTLSOffset)
	e.MovRaxFromRbpDisp(workerAttachLocalWorkerID)
	e.MovMem64RdiDispRax(linuxX64MemoryRemoteRoutePhysicalIDOffset)
	e.MovRaxFromRbpDisp(workerAttachLocalRemoteShard)
	e.MovMem64RdiDispRax(linuxX64MemoryRemoteRouteShardOffset)

	e.MovRaxFromRbpDisp(workerAttachLocalRemoteShard)
	e.MovRdiRax()
	e.MovRaxFromRbpDisp(workerAttachLocalRouteHandle)
	e.MovMem64RdiDispRax(linuxX64MemoryRemoteShardRouteHandleOffset)
	e.MovRaxFromRbpDisp(workerAttachLocalWorkerID)
	e.MovMem64RdiDispRax(linuxX64MemoryRemoteShardPhysicalIDOffset)
	emitMemoryRuntimeDigestAtRdi(
		e,
		runtimeabi.MemoryRuntimeRemoteRouteLayoutDigestV1(),
		linuxX64MemoryRemoteShardDigestOffset,
	)
	for lane := int32(0); lane < linuxX64MemoryRemoteLaneCount; lane++ {
		e.MovRaxFromRbpDisp(workerAttachLocalRemoteShard)
		e.AddRaxImm32(
			linuxX64MemoryRemoteShardLanesOffset +
				lane*linuxX64MemoryRemoteLaneBytes,
		)
		e.MovRdiRax()
		e.AddRaxImm32(linuxX64MemoryRemoteLaneStubOffset)
		e.MovMem64RdiDispRax(linuxX64MemoryRemoteLaneHeadOffset)
		e.MovMem64RdiDispRax(linuxX64MemoryRemoteLaneTailOffset)
	}

	e.MovRaxFromRbpDisp(workerAttachLocalSlot)
	e.MovRdiRax()
	e.MovRaxFromRbpDisp(workerAttachLocalRouteHandle)
	e.MovMem64RdiDispRax(linuxX64MemoryWorkerOwnerRouteHandleOffset)
	e.XorEaxEax()
	e.MovMem64RdiDispRax(linuxX64MemoryWorkerPublisherRouteOffset)
	e.MovMem64RdiDispRax(linuxX64MemoryWorkerParkEpochOffset)
	e.MovMem64RdiDispRax(linuxX64MemoryWorkerMaintenanceFlagsOffset)
}

func emitWorkerPublishRemoteRouteOpen(e *x64.Emitter) {
	emitWorkerLoadRemoteRouteToRdi(
		e,
		workerAttachLocalRoot,
		workerAttachLocalSlot,
	)
	e.MovRaxFromRbpDisp(workerAttachLocalSlot)
	e.MovRdxFromRdiDisp(linuxX64MemoryRemoteRouteOwnerTLSOffset)
	e.Emit(0x48, 0x39, 0xd0)
	ownerAt := e.JzRel32()
	emitWorkerRemoteFatal(e)
	patchMemoryRuntimeJump(e, ownerAt, len(e.Buf))
	e.MovRaxFromRbpDisp(workerAttachLocalSlot)
	emitRemoteMovRaxFromRaxDisp(e, linuxX64MemoryWorkerOwnerRouteHandleOffset)
	e.Emit(0x48, 0xc1, 0xe8, 0x20)
	e.ShlRaxImm8(32)
	e.MovR8Rax()
	e.AddR8Imm32(int32(linuxX64MemoryRemoteRouteStateOpen))
	e.LockCmpxchgMem64RdiPtrR8()
	publishedAt := e.JzRel32()
	emitWorkerRemoteFatal(e)
	patchMemoryRuntimeJump(e, publishedAt, len(e.Buf))
}

func emitWorkerCloseRemoteRoute(e *x64.Emitter) {
	emitWorkerLoadRemoteRouteToRdi(e, workerDetachLocalRoot, workerDetachLocalTLS)
	// Admission close proves every route counter zero. A remote publisher can
	// never mutate a CLOSING or REVOKED route, so a live allocation left behind
	// by its owner would be unfreeable: detach cannot close a route with a
	// nonzero owner-live count.
	for _, offset := range []int32{
		linuxX64MemoryRemoteRouteOwnerLiveCountOffset,
		linuxX64MemoryRemoteRouteOwnerLiveLogicalOffset,
		linuxX64MemoryRemoteRoutePendingCountOffset,
		linuxX64MemoryRemoteRoutePendingLogicalOffset,
	} {
		e.MovRaxFromRdiDisp(offset)
		e.TestRaxRax()
		zeroAt := e.JzRel32()
		emitWorkerDetachLockedReturn(e, runtimeabi.MemoryRuntimeV2StatusBusy)
		patchMemoryRuntimeJump(e, zeroAt, len(e.Buf))
	}
	e.MovRdxFromRdiDisp(linuxX64MemoryRemoteRouteShardOffset)
	for lane := int32(0); lane < linuxX64MemoryRemoteLaneCount; lane++ {
		e.MovRdiRdx()
		e.AddRdiImm32(
			linuxX64MemoryRemoteShardLanesOffset +
				lane*linuxX64MemoryRemoteLaneBytes,
		)
		e.MovRaxRdi()
		e.AddRaxImm32(linuxX64MemoryRemoteLaneStubOffset)
		e.Emit(0x49, 0x89, 0xc0) // mov r8, rax
		for _, offset := range []int32{
			linuxX64MemoryRemoteLaneHeadOffset,
			linuxX64MemoryRemoteLaneTailOffset,
		} {
			e.MovRaxFromRdiDisp(offset)
			e.Emit(0x4c, 0x39, 0xc0)
			stubAt := e.JzRel32()
			emitWorkerDetachLockedReturn(e, runtimeabi.MemoryRuntimeV2StatusBusy)
			patchMemoryRuntimeJump(e, stubAt, len(e.Buf))
		}
		for _, offset := range []int32{
			linuxX64MemoryRemoteLaneCountOffset,
			linuxX64MemoryRemoteLaneLogicalBytesOffset,
			linuxX64MemoryRemoteLaneStubNextOffset,
		} {
			e.MovRaxFromRdiDisp(offset)
			e.TestRaxRax()
			zeroAt := e.JzRel32()
			emitWorkerDetachLockedReturn(e, runtimeabi.MemoryRuntimeV2StatusBusy)
			patchMemoryRuntimeJump(e, zeroAt, len(e.Buf))
		}
	}
	emitWorkerLoadRemoteRouteToRdi(e, workerDetachLocalRoot, workerDetachLocalTLS)
	e.MovRaxFromRbpDisp(workerDetachLocalTLS)
	emitRemoteMovRaxFromRaxDisp(e, linuxX64MemoryWorkerOwnerRouteHandleOffset)
	e.Emit(0x48, 0xc1, 0xe8, 0x20)
	e.ShlRaxImm8(32)
	e.AddRaxImm32(int32(linuxX64MemoryRemoteRouteStateOpen))
	e.MovR8Rax()
	e.AddR8Imm32(1) // OPEN -> CLOSING
	e.LockCmpxchgMem64RdiPtrR8()
	closedAt := e.JzRel32()
	e.Emit(0x4c, 0x39, 0xc0) // cmp rax, r8: retained CLOSING retry
	alreadyClosedAt := e.JzRel32()
	emitWorkerDetachLockedReturn(e, runtimeabi.MemoryRuntimeV2StatusBusy)
	closedTarget := len(e.Buf)
	patchMemoryRuntimeJump(e, closedAt, closedTarget)
	patchMemoryRuntimeJump(e, alreadyClosedAt, closedTarget)
}

func emitWorkerPublishRemoteRouteRevoked(e *x64.Emitter, prepared bool) {
	emitWorkerLoadRemoteRouteToRdi(e, workerDetachLocalRoot, workerDetachLocalTLS)
	e.MovRaxFromRbpDisp(workerDetachLocalTLS)
	emitRemoteMovRaxFromRaxDisp(e, linuxX64MemoryWorkerOwnerRouteHandleOffset)
	e.Emit(0x48, 0xc1, 0xe8, 0x20)
	e.ShlRaxImm8(32)
	if !prepared {
		e.AddRaxImm32(int32(linuxX64MemoryRemoteRouteStateClosing))
	}
	e.MovR8Rax()
	if prepared {
		e.AddR8Imm32(int32(linuxX64MemoryRemoteRouteStateRevoked))
	} else {
		e.AddR8Imm32(1) // CLOSING -> REVOKED
	}
	e.LockCmpxchgMem64RdiPtrR8()
	revokedAt := e.JzRel32()
	emitWorkerRemoteFatal(e)
	patchMemoryRuntimeJump(e, revokedAt, len(e.Buf))
}

// emitWorkerLoadRemoteRouteToRdi validates the typed route handle enough to
// compute its sole process-root route record. It leaves that record in RDI.
func emitWorkerLoadRemoteRouteToRdi(
	e *x64.Emitter,
	rootLocal int32,
	tlsLocal int32,
) {
	emitWorkerLoadRootToRdi(e, rootLocal)
	e.MovRdxFromRdiDisp(linuxX64MemoryRootRemoteArenaOffset)
	e.TestRdxRdx()
	arenaAt := e.JnzRel32()
	emitWorkerRemoteFatal(e)
	patchMemoryRuntimeJump(e, arenaAt, len(e.Buf))
	e.MovRaxFromRbpDisp(tlsLocal)
	emitRemoteMovRaxFromRaxDisp(e, linuxX64MemoryWorkerOwnerRouteHandleOffset)
	e.MovEdxEax()
	e.TestEdxEdx()
	handleAt := e.JnzRel32()
	emitWorkerRemoteFatal(e)
	patchMemoryRuntimeJump(e, handleAt, len(e.Buf))
	e.CmpEdxImm32(linuxX64MemoryRemoteRouteCount)
	boundedAt := emitAllocateJbeRel32(e)
	emitWorkerRemoteFatal(e)
	patchMemoryRuntimeJump(e, boundedAt, len(e.Buf))
	e.MovEaxEdx()
	e.AddRaxImm32(-1)
	e.ShlRaxImm8(linuxX64MemoryRemoteRouteShift)
	e.MovR8Rax()
	emitWorkerLoadRootToRdi(e, rootLocal)
	e.MovRdxFromRdiDisp(linuxX64MemoryRootRemoteArenaOffset)
	e.Emit(0x4c, 0x89, 0xc0) // mov rax, r8
	e.AddRaxRdx()
	e.MovRdiRax()
}

func emitWorkerRemoteFatal(e *x64.Emitter) {
	e.MovEdiImm32(uint32(runtimeabi.MemoryRuntimeV2FatalExitCode))
	e.MovEaxImm32(linuxSysExitGroup)
	e.Syscall()
	e.Emit(0x0f, 0x0b)
}

func emitRemoteMovRaxFromRaxDisp(e *x64.Emitter, disp int32) {
	e.Emit(0x48, 0x8b, 0x80)
	emitWorkerUint32(e, int(disp))
}

func emitAllocateLoadOwnerRouteToRdi(e *x64.Emitter) {
	e.MovRaxFromRbpDisp(allocateLocalOwnerRouteHandle)
	e.MovEdxEax()
	e.TestEdxEdx()
	handleAt := e.JnzRel32()
	emitWorkerRemoteFatal(e)
	patchMemoryRuntimeJump(e, handleAt, len(e.Buf))
	e.CmpEdxImm32(linuxX64MemoryRemoteRouteCount)
	boundedAt := emitAllocateJbeRel32(e)
	emitWorkerRemoteFatal(e)
	patchMemoryRuntimeJump(e, boundedAt, len(e.Buf))
	e.MovEaxEdx()
	e.AddRaxImm32(-1)
	e.ShlRaxImm8(linuxX64MemoryRemoteRouteShift)
	e.MovR8Rax()
	emitWorkerLoadRootToRdi(e, allocateLocalRoot)
	e.MovRdxFromRdiDisp(linuxX64MemoryRootRemoteArenaOffset)
	e.TestRdxRdx()
	arenaAt := e.JnzRel32()
	emitWorkerRemoteFatal(e)
	patchMemoryRuntimeJump(e, arenaAt, len(e.Buf))
	e.Emit(0x4c, 0x89, 0xc0) // mov rax, route byte offset
	e.AddRaxRdx()
	e.MovRdiRax()
	e.MovRaxFromRdiDisp(linuxX64MemoryRemoteRouteWordOffset)
	emitDomainMovRdxImm64(e, linuxX64MemoryRemoteRouteReservedMask)
	e.Emit(0x48, 0x85, 0xd0) // test route word, reserved mask
	reservedAt := e.JzRel32()
	emitWorkerRemoteFatal(e)
	patchMemoryRuntimeJump(e, reservedAt, len(e.Buf))
	e.MovEdxEax()
	e.Emit(0x83, 0xe2, 0x03)
	e.CmpEdxImm32(int32(linuxX64MemoryRemoteRouteStateOpen))
	openAt := e.JzRel32()
	emitWorkerRemoteFatal(e)
	patchMemoryRuntimeJump(e, openAt, len(e.Buf))
	e.Emit(0x48, 0xc1, 0xe8, 0x20)
	emitWorkerMovRdxFromRbpDisp(e, allocateLocalOwnerRouteHandle)
	e.Emit(0x48, 0xc1, 0xea, 0x20)
	e.Emit(0x48, 0x39, 0xd0)
	generationAt := e.JzRel32()
	emitWorkerRemoteFatal(e)
	patchMemoryRuntimeJump(e, generationAt, len(e.Buf))
}

func emitAllocateCreditOwnerLiveLocked(e *x64.Emitter, logicalLocal int32) {
	emitWorkerLoadRootToRdi(e, allocateLocalRoot)
	e.AddRdiImm32(linuxX64MemoryRootLiveCountOffset)
	emitRemoteAtomicAddOneOrFatal(e)
	emitWorkerLoadRootToRdi(e, allocateLocalRoot)
	e.AddRdiImm32(linuxX64MemoryRootLiveLogicalBytesOffset)
	emitRemoteAtomicAddLocalOrFatal(e, logicalLocal)
	emitAllocateLoadOwnerRouteToRdi(e)
	e.AddRdiImm32(linuxX64MemoryRemoteRouteOwnerLiveCountOffset)
	emitRemoteAtomicAddOneOrFatal(e)
	emitAllocateLoadOwnerRouteToRdi(e)
	e.AddRdiImm32(linuxX64MemoryRemoteRouteOwnerLiveLogicalOffset)
	emitRemoteAtomicAddLocalOrFatal(e, logicalLocal)
}

func emitRemoteAtomicAddOneOrFatal(e *x64.Emitter) {
	e.MovR8dImm32(1)
	e.LockXaddMem64RdiPtrR8()
	noOverflowAt := e.JaeRel32()
	emitWorkerRemoteFatal(e)
	patchMemoryRuntimeJump(e, noOverflowAt, len(e.Buf))
}

func emitRemoteAtomicAddLocalOrFatal(e *x64.Emitter, valueLocal int32) {
	e.MovRaxFromRbpDisp(valueLocal)
	e.MovR8Rax()
	e.LockXaddMem64RdiPtrR8()
	noOverflowAt := e.JaeRel32()
	emitWorkerRemoteFatal(e)
	patchMemoryRuntimeJump(e, noOverflowAt, len(e.Buf))
}

func emitAllocateEnsureRemoteArenaLocked(e *x64.Emitter) {
	emitWorkerLoadRootToRdi(e, allocateLocalRoot)
	e.MovRaxFromRdiDisp(linuxX64MemoryRootRemoteArenaOffset)
	e.TestRaxRax()
	readyAt := e.JnzRel32()
	e.XorEaxEax()
	e.MovRdiRax()
	e.Emit(0xbe)
	emitWorkerUint32(e, linuxX64MemoryRemoteArenaBytes)
	e.MovEdxImm32(3)
	e.MovR10dImm32(0x22)
	e.Emit(0x49, 0xc7, 0xc0, 0xff, 0xff, 0xff, 0xff)
	e.Emit(0x45, 0x31, 0xc9)
	e.MovEaxImm32(linuxSysMmap)
	e.Syscall()
	e.SparseMetadataNoHugePagesV10c()
	e.TestRaxRax()
	mappedAt := e.JgeRel32()
	e.NegEax()
	e.MovMem32RbpDispEax(allocateLocalErrno)
	emitAllocateLockedOSError(e)
	patchMemoryRuntimeJump(e, mappedAt, len(e.Buf))
	e.MovMem64RbpDispRax(allocateLocalRemoteArena)
	e.MovRdxRax()
	emitWorkerLoadRootToRdi(e, allocateLocalRoot)
	e.MovMem64RdiDispRdx(linuxX64MemoryRootRemoteArenaOffset)
	installedAt := e.JmpRel32()
	patchMemoryRuntimeJump(e, readyAt, len(e.Buf))
	e.MovMem64RbpDispRax(allocateLocalRemoteArena)
	patchMemoryRuntimeJump(e, installedAt, len(e.Buf))
}

func emitMemoryRuntimeShutdownRemoteArena(e *x64.Emitter) {
	e.Emit(0x4c, 0x89, 0xe7)
	e.MovRaxFromRdiDisp(linuxX64MemoryRootRemoteArenaOffset)
	e.TestRaxRax()
	noArenaAt := e.JzRel32()
	e.MovRdiRax()
	e.Emit(0xbe)
	emitWorkerUint32(e, linuxX64MemoryRemoteArenaBytes)
	e.MovEaxImm32(linuxSysMunmap)
	e.Syscall()
	e.TestRaxRax()
	unmappedAt := e.JgeRel32()
	e.NegEax()
	e.Emit(0x41, 0x89, 0xc5)
	e.Emit(0x4c, 0x89, 0xe7)
	emitMemoryRuntimeAtomicState(e, linuxX64MemoryLifecycleActive)
	emitMemoryRuntimeShutdownReleaseWorkerLock(e)
	emitMemoryRuntimeShutdownOSError(e)
	patchMemoryRuntimeJump(e, unmappedAt, len(e.Buf))
	e.Emit(0x4c, 0x89, 0xe7)
	e.XorEaxEax()
	e.MovMem64RdiDispRax(linuxX64MemoryRootRemoteArenaOffset)
	patchMemoryRuntimeJump(e, noArenaAt, len(e.Buf))
}

// emitAllocateRemoteCorruptReturn leaves a remote-facing locked path that has
// observed state the owner cannot trust. MemrtRemoteLaneV1 carries no lock
// word, so there is nothing to release here: the lane is single-consumer and
// the registry lock is the only lock the caller holds.
func emitAllocateRemoteCorruptReturn(e *x64.Emitter) {
	emitAllocateLockedReturn(e, runtimeabi.MemoryRuntimeV2StatusResourceExhausted)
}

// emitAllocateRemoteLockedOSError is the same exit for a failed syscall.
func emitAllocateRemoteLockedOSError(e *x64.Emitter) {
	emitAllocateLockedOSError(e)
}

func legacyEmitDropMaybeRemote(ctx memoryRuntimeDropEmitter, span bool) {
	e := ctx.e
	emitWorkerLoadRootToRdi(e, dropLocalRoot)
	e.MovRaxFromRdiDisp(linuxX64MemoryRootRemoteArenaOffset)
	e.TestRaxRax()
	arenaAt := e.JnzRel32()
	emitDropFatal(ctx, "MEMRT2008")
	patchMemoryRuntimeJump(e, arenaAt, len(e.Buf))
	e.MovMem64RbpDispRax(dropLocalRemoteArena)
	emitWorkerLoadRootToRdi(e, dropLocalRoot)
	e.MovRdxFromRdiDisp(linuxX64MemoryRootDirectMetadataOffset)
	e.MovRaxFromRbpDisp(dropLocalMetadata)
	e.Emit(0x48, 0x29, 0xd0)
	e.Emit(0x48, 0xc1, 0xe8, byte(linuxX64MemoryDirectMetadataSlotShift))
	e.ShlRaxImm8(3)
	emitWorkerMovRdxFromRbpDisp(e, dropLocalRemoteArena)
	e.AddRaxRdx()
	e.MovRdiRax()
	e.MovRaxFromRdiDisp(0)
	e.TestRaxRax()
	ownerAt := e.JnzRel32()
	emitDropFatal(ctx, "MEMRT2008")
	patchMemoryRuntimeJump(e, ownerAt, len(e.Buf))
	e.MovMem64RbpDispRax(dropLocalOwnerRouteHandle)

	emitWorkerReadBinding(e, dropLocalRoot, dropLocalCurrentTLS, ctx.hosted)
	fsAt := e.JgeRel32()
	e.NegEax()
	e.MovMem32RbpDispEax(dropLocalErrno)
	emitDropReleaseDomainOperation(ctx)
	emitWorkerReleaseRegistryLock(e, dropLocalRoot)
	emitWorkerPackedOSError(e, dropLocalErrno, false)
	patchMemoryRuntimeJump(e, fsAt, len(e.Buf))
	e.MovRaxFromRbpDisp(dropLocalCurrentTLS)
	emitWorkerMovRdxFromRbpDisp(e, dropLocalOwnerRouteHandle)
	e.Emit(0x48, 0x39, 0xd0)
	localAt := e.JzRel32()
	e.TestRaxRax()
	currentAt := e.JnzRel32()
	emitDropFatal(ctx, "MEMRT2008")
	patchMemoryRuntimeJump(e, currentAt, len(e.Buf))
	legacyEmitDropValidateRemoteCurrent(ctx)
	legacyEmitDropValidateRemoteOwner(ctx)
	legacyEmitDropSelectRemoteLane(ctx, span)
	if span {
		emitDropSelectSpanCacheClass(ctx)
	}
	legacyEmitDropAcquireRemoteLane(ctx)
	legacyEmitDropPublishRemoteNode(ctx, span)
	legacyEmitDropReleaseRemoteLane(ctx)
	emitDropIncrementCurrentDomainPending(ctx)
	emitDropReleaseDomainOperation(ctx)
	emitWorkerReleaseRegistryLock(e, dropLocalRoot)
	emitDropReturn(e, runtimeabi.MemoryRuntimeV2StatusOK)
	patchMemoryRuntimeJump(e, localAt, len(e.Buf))
}

func legacyEmitDropValidateRemoteCurrent(ctx memoryRuntimeDropEmitter) {
	e := ctx.e
	emitWorkerLoadRootToRdi(e, dropLocalRoot)
	e.MovRdxFromRdiDisp(linuxX64MemoryRootWorkerArenaOffset)
	e.MovRaxFromRbpDisp(dropLocalCurrentTLS)
	e.Emit(0x48, 0x39, 0xd0)
	startAt := e.JaeRel32()
	emitDropFatal(ctx, "MEMRT2008")
	patchMemoryRuntimeJump(e, startAt, len(e.Buf))
	e.Emit(0x48, 0x29, 0xd0)
	e.CmpRaxImm32(linuxX64MemoryWorkerArenaBytes)
	endAt := emitWorkerJbRel32(e)
	emitDropFatal(ctx, "MEMRT2008")
	patchMemoryRuntimeJump(e, endAt, len(e.Buf))
	e.Emit(0x48, 0xf7, 0xc0)
	emitWorkerUint32(e, linuxX64MemoryWorkerSlotBytes-1)
	alignedAt := e.JzRel32()
	emitDropFatal(ctx, "MEMRT2008")
	patchMemoryRuntimeJump(e, alignedAt, len(e.Buf))
	e.MovRaxFromRbpDisp(dropLocalCurrentTLS)
	e.MovRdiRax()
	e.MovRdxFromRdiDisp(linuxX64MemoryWorkerSelfOffset)
	e.Emit(0x48, 0x39, 0xd0)
	selfAt := e.JzRel32()
	emitDropFatal(ctx, "MEMRT2008")
	patchMemoryRuntimeJump(e, selfAt, len(e.Buf))
	e.MovEaxFromRdiDisp(linuxX64MemoryWorkerControlOffset)
	e.CmpEaxImm32(int32(linuxX64MemoryWorkerStateActive))
	activeAt := e.JzRel32()
	emitDropFatal(ctx, "MEMRT2008")
	patchMemoryRuntimeJump(e, activeAt, len(e.Buf))
}

func legacyEmitDropValidateRemoteOwner(ctx memoryRuntimeDropEmitter) {
	e := ctx.e
	emitWorkerLoadRootToRdi(e, dropLocalRoot)
	e.MovRdxFromRdiDisp(linuxX64MemoryRootWorkerArenaOffset)
	e.Emit(0x48, 0x85, 0xd2)
	arenaAt := e.JnzRel32()
	emitDropFatal(ctx, "MEMRT2008")
	patchMemoryRuntimeJump(e, arenaAt, len(e.Buf))
	e.MovRaxFromRbpDisp(dropLocalOwnerRouteHandle)
	e.Emit(0x48, 0x39, 0xd0)
	startAt := e.JaeRel32()
	emitDropFatal(ctx, "MEMRT2008")
	patchMemoryRuntimeJump(e, startAt, len(e.Buf))
	e.Emit(0x48, 0x29, 0xd0)
	e.CmpRaxImm32(linuxX64MemoryWorkerArenaBytes)
	endAt := emitWorkerJbRel32(e)
	emitDropFatal(ctx, "MEMRT2008")
	patchMemoryRuntimeJump(e, endAt, len(e.Buf))
	e.Emit(0x48, 0xf7, 0xc0)
	emitWorkerUint32(e, linuxX64MemoryWorkerSlotBytes-1)
	alignedAt := e.JzRel32()
	emitDropFatal(ctx, "MEMRT2008")
	patchMemoryRuntimeJump(e, alignedAt, len(e.Buf))
	e.MovRaxFromRbpDisp(dropLocalOwnerRouteHandle)
	e.MovRdiRax()
	e.MovRdxFromRdiDisp(linuxX64MemoryWorkerSelfOffset)
	e.Emit(0x48, 0x39, 0xd0)
	selfAt := e.JzRel32()
	emitDropFatal(ctx, "MEMRT2008")
	patchMemoryRuntimeJump(e, selfAt, len(e.Buf))
	e.MovRaxFromRdiDisp(linuxX64MemoryWorkerIDOffset)
	e.Emit(0x49, 0x89, 0xc0)
	e.MovRaxFromRbpDisp(dropLocalMetadata)
	e.MovRdiRax()
	e.MovRaxFromRdiDisp(linuxX64MemoryDirectOwnerRouteHandleOffset)
	e.Emit(0x4c, 0x39, 0xc0)
	workerIDAt := e.JzRel32()
	emitDropFatal(ctx, "MEMRT2008")
	patchMemoryRuntimeJump(e, workerIDAt, len(e.Buf))
	emitWorkerLoadRootToRdi(e, dropLocalRoot)
	e.MovRdxFromRdiDisp(linuxX64MemoryRootWorkerArenaOffset)
	e.MovRaxFromRbpDisp(dropLocalOwnerRouteHandle)
	e.Emit(0x48, 0x29, 0xd0)
	e.Emit(0x48, 0xc1, 0xe8, byte(linuxX64MemoryWorkerSlotShift))
	e.AddRaxImm32(1)
	e.Emit(0x49, 0x89, 0xc0)
	e.MovRaxFromRbpDisp(dropLocalOwnerRouteHandle)
	e.MovRdiRax()
	e.MovRaxFromRdiDisp(linuxX64MemoryWorkerControlOffset)
	e.Emit(0x48, 0xc1, 0xe8, 0x20)
	e.Emit(0x4c, 0x39, 0xc0)
	generationAt := e.JzRel32()
	emitDropFatal(ctx, "MEMRT2008")
	patchMemoryRuntimeJump(e, generationAt, len(e.Buf))
}

func legacyEmitDropSelectRemoteLane(ctx memoryRuntimeDropEmitter, span bool) {
	e := ctx.e
	emitWorkerLoadRootToRdi(e, dropLocalRoot)
	e.MovRdxFromRdiDisp(linuxX64MemoryRootWorkerArenaOffset)
	e.MovRaxFromRbpDisp(dropLocalOwnerRouteHandle)
	e.Emit(0x48, 0x29, 0xd0)
	e.Emit(0x48, 0xc1, 0xe8, byte(linuxX64MemoryWorkerSlotShift))
	e.Emit(0x48, 0xc1, 0xe0, byte(linuxX64MemoryRemoteShardShift))
	e.AddRaxImm32(linuxX64MemoryRemoteOwnerRouteBytes)
	emitWorkerMovRdxFromRbpDisp(e, dropLocalRemoteArena)
	e.AddRaxRdx()
	if span {
		emitWorkerMovRdxFromRbpDisp(e, dropLocalSpanBlockSize)
		e.Emit(0x48, 0xc1, 0xea, 0x04)
		e.Emit(0x48, 0x83, 0xea, 0x01)
		e.Emit(0x48, 0x83, 0xe2, 0x07)
		e.Emit(0x48, 0xc1, 0xe2, 0x05)
		e.AddRaxRdx()
		emitWorkerMovRdxFromRbpDisp(e, dropLocalSpanBlockSize)
	} else {
		e.AddRaxImm32(8 * linuxX64MemoryRemoteLaneBytes)
		emitWorkerMovRdxFromRbpDisp(e, dropLocalMetadata)
		e.MovRdiRdx()
		e.MovRdxFromRdiDisp(linuxX64MemoryDirectUsableBytesOffset)
	}
	e.MovMem64RbpDispRax(dropLocalRemoteLane)
	e.MovMem64RbpDispRdx(dropLocalRemoteLogical)
}

func legacyEmitDropAcquireRemoteLane(ctx memoryRuntimeDropEmitter) {
	e := ctx.e
	retryAt := len(e.Buf)
	e.MovRaxFromRbpDisp(dropLocalRemoteLane)
	e.MovRdiRax()
	e.XorEaxEax()
	e.MovR8dImm32(1)
	e.LockCmpxchgMem32RdiPtrR8d()
	acquiredAt := e.JzRel32()
	e.Emit(0xbe)
	emitWorkerUint32(e, 128) // FUTEX_WAIT_PRIVATE
	e.MovEdxImm32(1)
	e.Emit(0x45, 0x31, 0xd2)
	e.Emit(0x45, 0x31, 0xc0)
	e.Emit(0x45, 0x31, 0xc9)
	e.MovEaxImm32(linuxSysFutex)
	e.Syscall()
	retryJumpAt := e.JmpRel32()
	patchMemoryRuntimeJump(e, retryJumpAt, retryAt)
	patchMemoryRuntimeJump(e, acquiredAt, len(e.Buf))
}

func legacyEmitDropPublishRemoteNode(ctx memoryRuntimeDropEmitter, span bool) {
	e := ctx.e
	e.MovRaxFromRbpDisp(dropLocalPointer)
	e.MovRdiRax()
	e.XorEaxEax()
	e.MovMem64RdiDispRax(0)
	if span {
		e.MovRaxFromRbpDisp(dropLocalSpanBlockRecord)
		e.MovRdiRax()
		e.MovRaxFromRdiDisp(0)
		e.Emit(0x48, 0xc1, 0xe8, 0x20)
		e.ShlRaxImm8(32)
		e.Emit(0x48, 0x83, 0xc8, byte(linuxX64MemoryDirectStateRemotePending))
		e.MovMem64RdiDispRax(0)
	} else {
		e.MovRaxFromRbpDisp(dropLocalMetadata)
		e.MovRdiRax()
		e.MovRaxFromRdiDisp(linuxX64MemoryDirectControlOffset)
		e.Emit(0x48, 0xc1, 0xe8, 0x20)
		e.ShlRaxImm8(32)
		e.Emit(0x48, 0x83, 0xc8, byte(linuxX64MemoryDirectStateRemotePending))
		e.MovMem64RdiDispRax(linuxX64MemoryDirectControlOffset)
	}
	e.MovRaxFromRbpDisp(dropLocalRemoteLane)
	e.MovRdiRax()
	e.MovRaxFromRdiDisp(linuxX64MemoryRemoteLaneTailOffset)
	e.TestRaxRax()
	emptyAt := e.JzRel32()
	e.MovRdiRax()
	e.MovRaxFromRbpDisp(dropLocalPointer)
	e.MovMem64RdiDispRax(0)
	linkedAt := e.JmpRel32()
	patchMemoryRuntimeJump(e, emptyAt, len(e.Buf))
	e.MovRaxFromRbpDisp(dropLocalRemoteLane)
	e.MovRdiRax()
	e.MovRaxFromRbpDisp(dropLocalPointer)
	e.MovMem64RdiDispRax(linuxX64MemoryRemoteLaneHeadOffset)
	patchMemoryRuntimeJump(e, linkedAt, len(e.Buf))
	e.MovRaxFromRbpDisp(dropLocalRemoteLane)
	e.MovRdiRax()
	e.MovRaxFromRbpDisp(dropLocalPointer)
	e.MovMem64RdiDispRax(linuxX64MemoryRemoteLaneTailOffset)
	e.MovRaxFromRdiDisp(linuxX64MemoryRemoteLaneCountOffset)
	e.AddRaxImm32(1)
	e.MovMem64RdiDispRax(linuxX64MemoryRemoteLaneCountOffset)
	e.MovRaxFromRdiDisp(linuxX64MemoryRemoteLaneLogicalBytesOffset)
	emitWorkerMovRdxFromRbpDisp(e, dropLocalRemoteLogical)
	e.AddRaxRdx()
	e.MovMem64RdiDispRax(linuxX64MemoryRemoteLaneLogicalBytesOffset)
	emitWorkerLoadRootToRdi(e, dropLocalRoot)
	e.MovRaxFromRdiDisp(linuxX64MemoryRootRemoteCountOffset)
	e.AddRaxImm32(1)
	e.MovMem64RdiDispRax(linuxX64MemoryRootRemoteCountOffset)
	emitTelemetryRemoteEnqueue(ctx, span)
}

func legacyEmitDropReleaseRemoteLane(ctx memoryRuntimeDropEmitter) {
	e := ctx.e
	e.MovRaxFromRbpDisp(dropLocalRemoteLane)
	e.MovRdiRax()
	e.XorEaxEax()
	e.Emit(0x87, 0x07) // xchg [rdi], eax
	e.Emit(0xbe)
	emitWorkerUint32(e, 129) // FUTEX_WAKE_PRIVATE
	e.MovEdxImm32(1)
	e.Emit(0x45, 0x31, 0xd2)
	e.Emit(0x45, 0x31, 0xc0)
	e.Emit(0x45, 0x31, 0xc9)
	e.MovEaxImm32(linuxSysFutex)
	e.Syscall()
}
