package actorprogramrt

import (
	"encoding/binary"

	"tetra_language/compiler/internal/runtimeabi"
)

const workerRegisterV2 = 15
const workerCheckFrameBytesV2 = 64
const workerActualFSV2 = 0
const workerPhysicalIDV2 = 8
const workerRuntimeGlobalV2 = 16
const workerBindingPointerV2 = 24

// BuildWorkerIdentityCheckV2 emits an owned P68 helper with R15 as its only
// input. EAX zero means the current published Kernel CPU identity is consistent.
// Kernel's authenticated producer must own FS and the immutable identity rows;
// this check alone cannot establish that producer's provenance.
//
// The only syscall is read-only ARCH_GET_FS. It never changes FS, reads private
// Memory TLS fields, resolves an Actor mapping, or returns a Memory capability.
// No TOBJ symbol, import, relocation or new Kernel role is introduced.
func BuildWorkerIdentityCheckV2() ([]byte, error) {
	e := &nativeEmitterV2{}
	e.emit(0x55)
	e.arithmetic(5, regSP, workerCheckFrameBytesV2)
	e.mov(regBP, regSP)
	e.mov(regAX, workerRegisterV2)
	emitWorkerPointerV2(e, regAX, 64, runtimeabi.WorkerLocalBytesV1)
	e.imm32(regAX, 0)
	e.store(regBP, workerActualFSV2, regAX)
	e.imm32(regAX, 158)
	e.imm32(regDI, 0x1003) // ARCH_GET_FS, never ARCH_SET_FS
	e.lea(regSI, regBP, workerActualFSV2)
	e.emit(0x0f, 0x05)
	emitLocatorEqualLiteralV2(e, regAX, 0)
	e.load(regAX, regBP, workerActualFSV2)
	emitWorkerPointerV2(e, regAX, 512, 64)
	emitWorkerFSLoadV2(e, regAX, 32)
	emitWorkerEqualV2(e, regAX, workerRegisterV2)
	e.load(regAX, workerRegisterV2, 0)
	emitWorkerEqualV2(e, regAX, workerRegisterV2)
	e.load(regAX, workerRegisterV2, 24)
	emitLocatorNonzeroV2(e, regAX)
	e.arithmetic(7, regAX, runtimeabi.MaximumCPUWorkersV1)
	e.branch("invalid", 0x0f, 0x87)
	e.store(regBP, workerPhysicalIDV2, regAX)

	// Reconstruct the two rows from the fixed Kernel arena geometry. The
	// binding pointer is compared as an integer before it can be dereferenced.
	e.arithmetic(5, regAX, 1)
	e.emit(0x48, 0x69, 0xc0) // imul rax,rax,192; physical ID is bounded
	e.u32(runtimeabi.WorkerLocalBytesV1)
	e.arithmetic(0, regAX, runtimeabi.KernelRuntimeGlobalWorkerLocalArenaOffsetV1)
	e.mov(regDX, workerRegisterV2)
	e.register(0x29, true, regDX, regAX)
	e.branch("invalid", 0x0f, 0x82)
	e.store(regBP, workerRuntimeGlobalV2, regDX)
	e.load(regAX, workerRegisterV2, 8)
	emitWorkerEqualV2(e, regAX, regDX)
	emitWorkerPointerV2(e, regAX, 64, runtimeabi.KernelRuntimeGlobalBytesV1)
	e.mov(regAX, workerRegisterV2)
	e.arithmetic(5, regAX, runtimeabi.KernelRuntimeGlobalWorkerBindingArenaBytesV1)
	e.branch("invalid", 0x0f, 0x82)
	e.store(regBP, workerBindingPointerV2, regAX)
	e.load(regDX, workerRegisterV2, 16)
	emitWorkerEqualV2(e, regAX, regDX)

	emitWorkerGlobalV2(e)
	emitWorkerLocalV2(e)
	emitWorkerBindingV2(e)
	emitWorkerTLSV2(e)
	// READY and the reciprocal identities must still hold at the return edge.
	e.load(regR8, regBP, workerBindingPointerV2)
	e.memory(0x8b, false, regAX, regR8, 8)
	emitLocatorEqualLiteralV2(e, regAX, uint64(runtimeabi.WorkerBindingReadyV1))
	e.load(regAX, workerRegisterV2, 16)
	emitWorkerEqualV2(e, regAX, regR8)
	e.load(regAX, workerRegisterV2, 0)
	emitWorkerEqualV2(e, regAX, workerRegisterV2)
	emitWorkerFSLoadV2(e, regAX, 32)
	emitWorkerEqualV2(e, regAX, workerRegisterV2)
	e.imm32(regAX, 0)
	e.branch("return", 0xe9)
	e.label("invalid")
	e.imm32(regAX, 1)
	e.label("return")
	e.arithmetic(0, regSP, workerCheckFrameBytesV2)
	e.emit(0x5d, 0xc3)
	return e.finish()
}

func emitWorkerGlobalV2(e *nativeEmitterV2) {
	e.load(regR8, regBP, workerRuntimeGlobalV2)
	e.memory(0x8b, false, regAX, regR8, 0)
	emitLocatorEqualLiteralV2(e, regAX, 2) // native Kernel READY
	e.memory(0x8b, false, regAX, regR8, 8)
	emitLocatorNonzeroV2(e, regAX)
	e.arithmetic(7, regAX, runtimeabi.MaximumCPUWorkersV1)
	e.branch("invalid", 0x0f, 0x87)
	e.load(regDX, regBP, workerPhysicalIDV2)
	e.cmp(regAX, regDX)
	e.branch("invalid", 0x0f, 0x82)
}

func emitWorkerLocalV2(e *nativeEmitterV2) {
	for _, field := range []struct {
		offset int
		value  uint64
	}{
		{80, runtimeabi.WorkerLocalBytesV1}, // includes reserved-zero at84
		{88, runtimeabi.MemoryProcessRootDomainHandleV2},
	} {
		e.load(regAX, workerRegisterV2, field.offset)
		emitLocatorEqualLiteralV2(e, regAX, field.value)
	}
	for _, field := range []struct {
		offset int
		value  uint64
	}{{76, 1}, {132, 0}} {
		e.memory(0x8b, false, regAX, workerRegisterV2, field.offset)
		emitLocatorEqualLiteralV2(e, regAX, field.value)
	}
	e.memory(0x8b, false, regAX, workerRegisterV2, 72)
	e.arithmetic(4, regAX, ^int32(runtimeabi.WorkerLocalMaintenanceDueV1))
	emitLocatorEqualLiteralV2(e, regAX, 0) // no parking, shutdown or unknown flags
	e.load(regAX, workerRegisterV2, 64)
	emitLocatorNonzeroV2(e, regAX)
	e.arithmetic(7, regAX, -1)
	e.branch("invalid", 0x0f, 0x84)
}

func emitWorkerBindingV2(e *nativeEmitterV2) {
	e.load(regR8, regBP, workerBindingPointerV2)
	for _, field := range []struct {
		offset int
		value  uint64
	}{
		{0, uint64(runtimeabi.WorkerBindingBytesV1)<<32 | 1},
		{16, 0},
		{64, runtimeabi.MemoryProcessRootDomainHandleV2},
		{72, 1},
		{184, 0},
	} {
		e.load(regAX, regR8, field.offset)
		emitLocatorEqualLiteralV2(e, regAX, field.value)
	}
	e.memory(0x8b, false, regAX, regR8, 8)
	emitLocatorEqualLiteralV2(e, regAX, uint64(runtimeabi.WorkerBindingReadyV1))
	e.load(regAX, regBP, workerPhysicalIDV2)
	e.arithmetic(7, regAX, 1)
	e.branch("helper_kind", 0x0f, 0x85)
	e.memory(0x8b, false, regAX, regR8, 12)
	emitLocatorEqualLiteralV2(e, regAX, uint64(runtimeabi.WorkerKindMainCPUV1))
	e.branch("kind_done", 0xe9)
	e.label("helper_kind")
	e.memory(0x8b, false, regAX, regR8, 12)
	emitLocatorEqualLiteralV2(e, regAX, uint64(runtimeabi.WorkerKindHelperCPUV1))
	e.label("kind_done")
	// The current native Kernel constructors use the never-reused physical ID
	// as the complete worker handle. No ticket/domain handle decoding applies.
	for _, offset := range []int{24, 32} {
		e.load(regAX, regR8, offset)
		e.load(regDX, regBP, workerPhysicalIDV2)
		emitWorkerEqualV2(e, regAX, regDX)
	}
	e.load(regAX, regR8, 56)
	emitWorkerEqualV2(e, regAX, workerRegisterV2)
	e.load(regAX, regR8, 176)
	emitLocatorNonzeroV2(e, regAX)
	for _, field := range []struct {
		offset int
		digest [32]byte
	}{
		{80, runtimeabi.MemoryRuntimeV2FullProviderDigest()},
		{112, runtimeabi.MemoryRuntimeMaintenanceProviderDigestV1()},
		{144, runtimeabi.ExecutionKernelCombinedDigestBytesV1()},
	} {
		for word := 0; word < 4; word++ {
			e.load(regAX, regR8, field.offset+word*8)
			emitLocatorEqualLiteralV2(e, regAX,
				binary.LittleEndian.Uint64(field.digest[word*8:word*8+8]))
		}
	}
}

func emitWorkerTLSV2(e *nativeEmitterV2) {
	emitWorkerFSLoadV2(e, regAX, 0)
	e.load(regDX, regBP, workerActualFSV2)
	emitWorkerEqualV2(e, regAX, regDX)
	e.load(regAX, regR8, 40)
	emitWorkerEqualV2(e, regAX, regDX)
	emitWorkerFSLoadV2(e, regAX, 16)
	e.load(regDX, regBP, workerPhysicalIDV2)
	emitWorkerEqualV2(e, regAX, regDX)
	emitWorkerFSLoadV2(e, regAX, 8)
	emitLocatorNonzeroV2(e, regAX)
	e.load(regDX, regR8, 48)
	emitWorkerEqualV2(e, regAX, regDX)
	e.load(regDX, workerRegisterV2, 56)
	emitWorkerEqualV2(e, regAX, regDX)
}

func emitWorkerFSLoadV2(e *nativeEmitterV2, dst int, offset uint32) {
	e.emit(0x64)
	e.rex(true, dst, 0)
	e.emit(0x8b, byte((dst&7)<<3|4), 0x25)
	e.u32(offset)
}

func emitWorkerEqualV2(e *nativeEmitterV2, left, right int) {
	e.cmp(left, right)
	e.branch("invalid", 0x0f, 0x85)
}

func emitWorkerPointerV2(e *nativeEmitterV2, reg int, align, bytes int32) {
	emitLocatorNonzeroV2(e, reg)
	e.mov(regSI, reg)
	e.arithmetic(4, regSI, align-1)
	emitLocatorEqualLiteralV2(e, regSI, 0)
	e.mov(regSI, reg)
	e.arithmetic(0, regSI, bytes)
	e.branch("invalid", 0x0f, 0x82)
}
