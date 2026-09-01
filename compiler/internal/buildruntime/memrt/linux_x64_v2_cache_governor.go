package memrt

import "tetra_language/compiler/internal/backend/x64"

const (
	linuxX64MemoryProcessCacheVirtualPerWorker = 40 * 1024 * 1024
	linuxX64MemoryProcessCacheMappingPerWorker = 106
	linuxX64MemoryProcessCacheVirtualMax       = 512 * 1024 * 1024
	linuxX64MemoryProcessCacheMappingMax       = 8192
)

// emitMemoryCacheTryAdmit reserves both process-wide cache counters without
// letting either counter pass its immutable cap. The returned jumps have not
// changed process current counters and must be patched to the caller's
// deterministic rejection path.
func emitMemoryCacheTryAdmit(
	e *x64.Emitter,
	rootLocal int32,
	mappingBytesLocal int32,
	newBytesLocal int32,
	newMappingsLocal int32,
	fatal func(),
) []int {
	rejected := emitMemoryCacheTryReserve(
		e,
		rootLocal,
		mappingBytesLocal,
		newBytesLocal,
		newMappingsLocal,
		fatal,
	)
	emitMemoryCachePublishReservationPeaks(
		e, rootLocal, newBytesLocal, newMappingsLocal,
	)
	return rejected
}

// emitMemoryCacheTryReserve changes only the two reversible current counters.
// A caller that can still fail must either remove the reservation or publish
// its peaks after the last failing operation succeeds.
func emitMemoryCacheTryReserve(
	e *x64.Emitter,
	rootLocal int32,
	mappingBytesLocal int32,
	newBytesLocal int32,
	newMappingsLocal int32,
	fatal func(),
) []int {
	for _, capOffset := range []int32{
		linuxX64MemoryRootCachedVirtualCapOffset,
		linuxX64MemoryRootCachedMappingCapOffset,
	} {
		emitWorkerLoadRootToRdi(e, rootLocal)
		e.MovRaxFromRdiDisp(capOffset)
		e.TestRaxRax()
		validAt := e.JnzRel32()
		fatal()
		patchMemoryRuntimeJump(e, validAt, len(e.Buf))
	}
	rejected := emitMemoryCacheTryAtomicAddCapped(
		e,
		rootLocal,
		linuxX64MemoryRootCachedVirtualBytesOffset,
		linuxX64MemoryRootCachedVirtualCapOffset,
		mappingBytesLocal,
		newBytesLocal,
		false,
		fatal,
	)
	mappingRejected := emitMemoryCacheTryAtomicAddCapped(
		e,
		rootLocal,
		linuxX64MemoryRootCachedMappingCountOffset,
		linuxX64MemoryRootCachedMappingCapOffset,
		0,
		newMappingsLocal,
		true,
		fatal,
	)
	successAt := e.JmpRel32()

	mappingRejectedAt := len(e.Buf)
	for _, at := range mappingRejected {
		patchMemoryRuntimeJump(e, at, mappingRejectedAt)
	}
	emitMemoryCacheAtomicSub(
		e,
		rootLocal,
		linuxX64MemoryRootCachedVirtualBytesOffset,
		mappingBytesLocal,
		false,
		fatal,
	)
	rejected = append(rejected, e.JmpRel32())
	patchMemoryRuntimeJump(e, successAt, len(e.Buf))
	return rejected
}

func emitMemoryCachePublishReservationPeaks(
	e *x64.Emitter,
	rootLocal int32,
	newBytesLocal int32,
	newMappingsLocal int32,
) {
	emitMemoryCacheAtomicMax(
		e, rootLocal, linuxX64MemoryRootCachedVirtualPeakOffset, newBytesLocal,
	)
	emitMemoryCacheAtomicMax(
		e, rootLocal, linuxX64MemoryRootCachedMappingPeakOffset, newMappingsLocal,
	)
}

func emitMemoryCacheTryAtomicAddCapped(
	e *x64.Emitter,
	rootLocal int32,
	currentOffset int32,
	capOffset int32,
	amountLocal int32,
	newValueLocal int32,
	addOne bool,
	fatal func(),
) []int {
	emitWorkerLoadRootToRdi(e, rootLocal)
	// mov r9, [rdi+capOffset]
	e.Emit(0x4c, 0x8b, 0x8f)
	emitWorkerUint32(e, int(capOffset))
	e.Emit(0x4d, 0x85, 0xc9) // test r9, r9
	capAt := e.JnzRel32()
	fatal()
	patchMemoryRuntimeJump(e, capAt, len(e.Buf))
	e.AddRdiImm32(currentOffset)

	retryAt := len(e.Buf)
	e.MovRaxFromRdiDisp(0)
	e.MovR8Rax()
	if addOne {
		e.AddR8Imm32(1)
	} else {
		emitWorkerMovRdxFromRbpDisp(e, amountLocal)
		e.Emit(0x49, 0x01, 0xd0) // add r8, rdx
	}
	rejected := []int{e.JbRel32()}
	e.Emit(0x4d, 0x39, 0xc8) // cmp r8, r9
	rejected = append(rejected, e.JaRel32())
	e.LockCmpxchgMem64RdiPtrR8()
	admittedAt := e.JzRel32()
	e.Emit(0xf3, 0x90) // pause after a process-counter CAS loss
	retryJumpAt := e.JmpRel32()
	patchMemoryRuntimeJump(e, retryJumpAt, retryAt)
	patchMemoryRuntimeJump(e, admittedAt, len(e.Buf))
	e.MovMem64RbpDispR8(newValueLocal)
	return rejected
}

func emitMemoryCacheAtomicMax(
	e *x64.Emitter,
	rootLocal int32,
	peakOffset int32,
	valueLocal int32,
) {
	emitWorkerLoadRootToRdi(e, rootLocal)
	e.AddRdiImm32(peakOffset)
	retryAt := len(e.Buf)
	e.MovRaxFromRdiDisp(0)
	emitWorkerMovRdxFromRbpDisp(e, valueLocal)
	e.MovR8Rdx()
	e.Emit(0x4c, 0x39, 0xc0) // cmp rax, r8
	alreadyAt := e.JaeRel32()
	e.LockCmpxchgMem64RdiPtrR8()
	updatedAt := e.JzRel32()
	e.Emit(0xf3, 0x90)
	retryJumpAt := e.JmpRel32()
	patchMemoryRuntimeJump(e, retryJumpAt, retryAt)
	doneAt := len(e.Buf)
	patchMemoryRuntimeJump(e, alreadyAt, doneAt)
	patchMemoryRuntimeJump(e, updatedAt, doneAt)
}

func emitMemoryCacheRemoveMapping(
	e *x64.Emitter,
	rootLocal int32,
	mappingBytesLocal int32,
	fatal func(),
) {
	// Reverse the admission order so a partially removed pair cannot grant a
	// byte reservation while its mapping reservation is still live.
	emitMemoryCacheAtomicSub(
		e,
		rootLocal,
		linuxX64MemoryRootCachedMappingCountOffset,
		0,
		true,
		fatal,
	)
	emitMemoryCacheAtomicSub(
		e,
		rootLocal,
		linuxX64MemoryRootCachedVirtualBytesOffset,
		mappingBytesLocal,
		false,
		fatal,
	)
}

func emitMemoryCacheAtomicSub(
	e *x64.Emitter,
	rootLocal int32,
	currentOffset int32,
	amountLocal int32,
	subOne bool,
	fatal func(),
) {
	emitWorkerLoadRootToRdi(e, rootLocal)
	e.AddRdiImm32(currentOffset)
	retryAt := len(e.Buf)
	e.MovRaxFromRdiDisp(0)
	if subOne {
		e.MovEdxImm32(1)
	} else {
		emitWorkerMovRdxFromRbpDisp(e, amountLocal)
	}
	e.Emit(0x48, 0x39, 0xd0) // cmp rax, rdx
	enoughAt := e.JaeRel32()
	fatal()
	patchMemoryRuntimeJump(e, enoughAt, len(e.Buf))
	e.MovR8Rax()
	e.Emit(0x49, 0x29, 0xd0) // sub r8, rdx
	e.LockCmpxchgMem64RdiPtrR8()
	removedAt := e.JzRel32()
	e.Emit(0xf3, 0x90)
	retryJumpAt := e.JmpRel32()
	patchMemoryRuntimeJump(e, retryJumpAt, retryAt)
	patchMemoryRuntimeJump(e, removedAt, len(e.Buf))
}

func emitMemoryCacheRecordRejection(e *x64.Emitter, rootLocal int32) {
	emitMemoryCacheIncrementCounter(
		e, rootLocal, linuxX64MemoryRootCacheRejectionCountOffset,
	)
}

func emitMemoryCacheRecordEviction(e *x64.Emitter, rootLocal int32) {
	emitMemoryCacheIncrementCounter(
		e, rootLocal, linuxX64MemoryRootCacheEvictionCountOffset,
	)
}

func emitMemoryCacheIncrementCounter(
	e *x64.Emitter,
	rootLocal int32,
	offset int32,
) {
	emitWorkerLoadRootToRdi(e, rootLocal)
	e.AddRdiImm32(offset)
	emitRemoteAtomicAddOneOrFatal(e)
}
