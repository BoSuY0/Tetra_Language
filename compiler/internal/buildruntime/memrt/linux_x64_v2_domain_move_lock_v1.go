package memrt

import (
	"encoding/binary"

	"tetra_language/compiler/internal/backend/x64"
	"tetra_language/compiler/internal/runtimeabi"
)

// Transfer lock protocol of domain_move (execution_kernel_memrt_binding_v1,
// transfer_lock and transfer_commit rows). Every unique nonprocess domain of
// one call is identified by its slot key, the low 32 bits of its validated
// handle (ordinal+1). The call pins each key once in ascending order, then
// takes the bit-63 transfer lock of each key in ascending order with one
// nonblocking CAS of the exact word 1 (its own sole pin) to bit63|1. Any
// failure unlocks and then unpins in reverse order before it returns. The
// process domain owns no slot and takes no pin or lock.
const (
	domainMoveTransferLockBit  uint64 = 1 << 63
	domainMoveTransferLockWord        = domainMoveTransferLockBit | 1
	domainMovePinCountMax      uint64 = domainMoveTransferLockBit - 1
)

// emitDomainMoveValidateSourcePairs authenticates every source pair before
// any allocation metadata is read and records whether every entry already
// lives in the destination domain.
func emitDomainMoveValidateSourcePairs(ctx memoryRuntimeDropEmitter, failAt int) {
	e := ctx.e
	e.MovEaxImm32(1)
	e.MovMem64RbpDispRax(domainMoveLocalSameDomain)
	e.MovRaxFromRbpDisp(domainMoveLocalEntries)
	e.MovMem64RbpDispRax(domainMoveLocalCursor)
	e.MovRaxFromRbpDisp(domainMoveLocalCount)
	e.MovMem64RbpDispRax(domainMoveLocalRemaining)
	loopAt := len(e.Buf)
	emitDomainMoveLoadCurrentEntry(e)
	emitDomainMoveValidateSourceAuthority(ctx, failAt)
	e.MovRaxFromRbpDisp(dropLocalDomain)
	emitWorkerMovRdxFromRbpDisp(e, domainMoveLocalDestination)
	e.Emit(0x48, 0x39, 0xd0) // cmp rax, rdx
	sameAt := e.JzRel32()
	e.XorEaxEax()
	e.MovMem64RbpDispRax(domainMoveLocalSameDomain)
	patchMemoryRuntimeJump(e, sameAt, len(e.Buf))
	emitDomainMoveAdvanceLoop(e, loopAt)
}

// emitDomainMoveAcquireTransferLocks pins and then locks every unique
// nonprocess domain in ascending slot order. Contention reports BUSY through
// failAt, whose epilogue releases exactly what was acquired.
func emitDomainMoveAcquireTransferLocks(ctx memoryRuntimeDropEmitter, failAt int) {
	e := ctx.e
	e.XorEaxEax()
	e.MovMem64RbpDispRax(domainMoveLocalSlotBound)
	pinLoopAt := len(e.Buf)
	emitDomainMoveScanSlotKey(e, false)
	e.TestRaxRax()
	pinDoneAt := e.JzRel32()
	e.MovMem64RbpDispRax(domainMoveLocalSlotBound)
	emitDomainMoveSlotPinsAddressToRdi(e)
	retryAt := len(e.Buf)
	e.Emit(0x48, 0x8b, 0x07) // mov rax, [rdi]
	e.MovRcxRax()
	e.Emit(0x48, 0xc1, 0xe9, 0x3f) // shr rcx, 63
	e.TestRcxRcx()
	unlockedAt := e.JzRel32()
	emitDomainFail(e, failAt, runtimeabi.MemoryRuntimeV2StatusBusy)
	patchMemoryRuntimeJump(e, unlockedAt, len(e.Buf))
	emitDomainMoveMovRcxImm64(e, domainMovePinCountMax)
	e.Emit(0x48, 0x39, 0xc8) // cmp rax, rcx
	roomAt := e.JnzRel32()
	emitDomainFail(e, failAt, runtimeabi.MemoryRuntimeV2StatusResourceExhausted)
	patchMemoryRuntimeJump(e, roomAt, len(e.Buf))
	e.MovR8Rax()
	e.Emit(0x49, 0x83, 0xc0, 0x01) // add r8, 1
	e.LockCmpxchgMem64RdiPtrR8()
	pinnedAt := e.JzRel32()
	e.Emit(0xf3, 0x90) // pause
	patchMemoryRuntimeJump(e, e.JmpRel32(), retryAt)
	patchMemoryRuntimeJump(e, pinnedAt, len(e.Buf))
	e.MovRaxFromRbpDisp(domainMoveLocalSlotBound)
	e.MovMem64RbpDispRax(domainMoveLocalPinnedSlot)
	patchMemoryRuntimeJump(e, e.JmpRel32(), pinLoopAt)
	patchMemoryRuntimeJump(e, pinDoneAt, len(e.Buf))

	e.XorEaxEax()
	e.MovMem64RbpDispRax(domainMoveLocalSlotBound)
	lockLoopAt := len(e.Buf)
	emitDomainMoveScanSlotKey(e, false)
	e.TestRaxRax()
	lockDoneAt := e.JzRel32()
	e.MovMem64RbpDispRax(domainMoveLocalSlotBound)
	emitDomainMoveSlotPinsAddressToRdi(e)
	e.MovEaxImm32(1)
	e.Emit(0x49, 0xb8) // movabs r8, bit63|1
	emitDomainMoveUint64(e, domainMoveTransferLockWord)
	e.LockCmpxchgMem64RdiPtrR8()
	lockedAt := e.JzRel32()
	emitDomainFail(e, failAt, runtimeabi.MemoryRuntimeV2StatusBusy)
	patchMemoryRuntimeJump(e, lockedAt, len(e.Buf))
	e.MovRaxFromRbpDisp(domainMoveLocalSlotBound)
	e.MovMem64RbpDispRax(domainMoveLocalLockedSlot)
	patchMemoryRuntimeJump(e, e.JmpRel32(), lockLoopAt)
	patchMemoryRuntimeJump(e, lockDoneAt, len(e.Buf))
}

// emitDomainMoveReleaseAndReturn is the single entry epilogue after the
// registry lock is held. rax carries the status word. It drops every
// transfer lock and then every pin in descending slot order, releases the
// registry lock and returns the saved status.
func emitDomainMoveReleaseAndReturn(ctx memoryRuntimeDropEmitter) {
	e := ctx.e
	e.MovMem64RbpDispRax(domainMoveLocalStatus)
	for _, release := range []struct {
		highest int32
		op      []byte
	}{
		// lock btr qword [rdi], 63
		{domainMoveLocalLockedSlot, []byte{0xf0, 0x48, 0x0f, 0xba, 0x37, 0x3f}},
		// lock sub qword [rdi], 1
		{domainMoveLocalPinnedSlot, []byte{0xf0, 0x48, 0x83, 0x2f, 0x01}},
	} {
		e.MovRaxFromRbpDisp(release.highest)
		e.TestRaxRax()
		noneAt := e.JzRel32()
		loopAt := len(e.Buf)
		e.MovMem64RbpDispRax(domainMoveLocalSlotBound)
		emitDomainMoveSlotPinsAddressToRdi(e)
		e.Emit(release.op...)
		emitDomainMoveScanSlotKey(e, true)
		e.TestRaxRax()
		patchMemoryRuntimeJump(e, e.JnzRel32(), loopAt)
		patchMemoryRuntimeJump(e, noneAt, len(e.Buf))
	}
	emitWorkerReleaseRegistryLock(e, domainMoveLocalRoot)
	e.MovRaxFromRbpDisp(domainMoveLocalStatus)
	e.Leave()
	e.Ret()
}

// emitDomainMoveScanSlotKey leaves in rax the smallest slot key above
// SlotBound (below=false) or the largest key below it (below=true), or zero.
// Keys come from the destination when it owns a slot and from every
// nonprocess source entry. It uses rax, rcx, rdx, rsi and r8-r10 only.
func emitDomainMoveScanSlotKey(e *x64.Emitter, below bool) {
	e.Emit(0x4c, 0x8b, 0x85) // mov r8, [rbp+disp32]
	emitDomainMoveUint32(e, domainMoveLocalSlotBound)
	e.Emit(0x45, 0x31, 0xc9) // xor r9d, r9d
	e.MovRaxFromRbpDisp(domainMoveLocalDestinationSlot)
	e.TestRaxRax()
	processAt := e.JzRel32()
	e.MovRaxFromRbpDisp(domainMoveLocalDestination)
	e.Emit(0x89, 0xc1) // mov ecx, eax
	emitDomainMoveConsiderSlotKey(e, below)
	patchMemoryRuntimeJump(e, processAt, len(e.Buf))
	e.Emit(0x48, 0x8b, 0xb5) // mov rsi, [rbp+disp32]
	emitDomainMoveUint32(e, domainMoveLocalEntries)
	emitWorkerMovRdxFromRbpDisp(e, domainMoveLocalCount)
	e.Emit(0x49, 0xba) // movabs r10, process handle
	emitDomainMoveUint64(e, runtimeabi.MemoryProcessRootDomainHandleV2)
	loopAt := len(e.Buf)
	e.Emit(0x48, 0x8b, 0x46, byte(runtimeabi.MemoryMoveEntryV2SourceDomainOffset))
	e.Emit(0x4c, 0x39, 0xd0) // cmp rax, r10
	nextAt := e.JzRel32()
	e.Emit(0x89, 0xc1) // mov ecx, eax
	emitDomainMoveConsiderSlotKey(e, below)
	patchMemoryRuntimeJump(e, nextAt, len(e.Buf))
	e.Emit(0x48, 0x83, 0xc6, byte(runtimeabi.MemoryMoveEntryV2Size)) // add rsi, size
	e.Emit(0x48, 0x83, 0xea, 0x01)                                   // sub rdx, 1
	patchMemoryRuntimeJump(e, e.JnzRel32(), loopAt)
	e.Emit(0x4c, 0x89, 0xc8) // mov rax, r9
}

// emitDomainMoveConsiderSlotKey folds key rcx into the best key r9 against
// the exclusive bound r8.
func emitDomainMoveConsiderSlotKey(e *x64.Emitter, below bool) {
	e.Emit(0x4c, 0x39, 0xc1) // cmp rcx, r8
	if below {
		outsideAt := e.JaeRel32()
		e.Emit(0x4c, 0x39, 0xc9) // cmp rcx, r9
		notBetterAt := emitAllocateJbeRel32(e)
		e.Emit(0x49, 0x89, 0xc9) // mov r9, rcx
		patchMemoryRuntimeJump(e, outsideAt, len(e.Buf))
		patchMemoryRuntimeJump(e, notBetterAt, len(e.Buf))
		return
	}
	outsideAt := emitAllocateJbeRel32(e)
	e.Emit(0x4d, 0x85, 0xc9) // test r9, r9
	firstAt := e.JzRel32()
	e.Emit(0x4c, 0x39, 0xc9) // cmp rcx, r9
	notBetterAt := e.JaeRel32()
	patchMemoryRuntimeJump(e, firstAt, len(e.Buf))
	e.Emit(0x49, 0x89, 0xc9) // mov r9, rcx
	patchMemoryRuntimeJump(e, outsideAt, len(e.Buf))
	patchMemoryRuntimeJump(e, notBetterAt, len(e.Buf))
}

// emitDomainMoveSlotPinsAddressToRdi turns slot key rax into the address of
// that slot's operation pins word. The key was validated under the registry
// lock, so the domain arena is present and the slot is issued.
func emitDomainMoveSlotPinsAddressToRdi(e *x64.Emitter) {
	e.Emit(0x48, 0x83, 0xe8, 0x01) // sub rax, 1
	e.ShlRaxImm8(linuxX64MemoryDomainSlotShift)
	e.AddRaxImm32(linuxX64MemoryDomainHeaderBytes)
	emitWorkerMovRdxFromRbpDisp(e, domainMoveLocalRoot)
	e.Emit(0x48, 0x8b, 0x92) // mov rdx, [rdx+disp32]
	emitDomainMoveUint32(e, linuxX64MemoryRootDomainArenaOffset)
	e.AddRaxRdx()
	e.MovRdiRax()
	e.AddRdiImm32(linuxX64MemoryDomainOperationPinsOffset)
}

func emitDomainMoveMovRcxImm64(e *x64.Emitter, value uint64) {
	e.Emit(0x48, 0xb9)
	emitDomainMoveUint64(e, value)
}

func emitDomainMoveUint32(e *x64.Emitter, value int32) {
	var raw [4]byte
	binary.LittleEndian.PutUint32(raw[:], uint32(value))
	e.Emit(raw[:]...)
}

func emitDomainMoveUint64(e *x64.Emitter, value uint64) {
	var raw [8]byte
	binary.LittleEndian.PutUint64(raw[:], value)
	e.Emit(raw[:]...)
}

// emitDomainMoveValidateDestinationCounters proves before the no-fail
// commit that crediting the destination requested and usable counters
// cannot wrap (binding: requested/usable overflow rejects before
// mutation). The live-bytes sum keeps its frozen BUDGET_EXCEEDED answer in
// the budget check; these two counters answer SIZE_OVERFLOW. The requested
// sum is checked conservatively over the whole batch: the destination
// share is debited and credited again by the same commit.
func emitDomainMoveValidateDestinationCounters(e *x64.Emitter, failAt int) {
	e.MovRaxFromRbpDisp(domainMoveLocalDestinationSlot)
	e.TestRaxRax()
	processAt := e.JzRel32()
	e.MovRdiRax()
	e.MovRaxFromRdiDisp(linuxX64MemoryDomainRequestedBytesOffset)
	emitWorkerMovRdxFromRbpDisp(e, domainMoveLocalMovedRequested)
	e.AddRaxRdx()
	requestedAt := e.JaeRel32()
	emitDomainFail(e, failAt, runtimeabi.MemoryRuntimeV2StatusSizeOverflow)
	patchMemoryRuntimeJump(e, requestedAt, len(e.Buf))
	e.MovRaxFromRdiDisp(linuxX64MemoryDomainUsableBytesOffset)
	emitWorkerMovRdxFromRbpDisp(e, domainMoveLocalMovedBytes)
	e.Emit(0x48, 0x8b, 0x8d) // mov rcx, [rbp+disp32]
	emitDomainMoveUint32(e, domainMoveLocalDestinationMovedBytes)
	e.Emit(0x48, 0x29, 0xca) // sub rdx, rcx
	e.AddRaxRdx()
	usableAt := e.JaeRel32()
	emitDomainFail(e, failAt, runtimeabi.MemoryRuntimeV2StatusSizeOverflow)
	patchMemoryRuntimeJump(e, usableAt, len(e.Buf))
	patchMemoryRuntimeJump(e, processAt, len(e.Buf))
}
