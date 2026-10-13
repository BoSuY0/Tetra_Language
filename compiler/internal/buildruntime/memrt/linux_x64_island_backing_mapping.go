package memrt

import (
	"tetra_language/compiler/internal/backend/x64"
	"tetra_language/compiler/internal/runtimeabi"
)

const islandBackingHeaderMagicV2 uint64 = 0x00324c5349544554 // TETISL2\0

// These are private building blocks for the sealed Island backing provider.
// They do not export an allocator or grant authority to a source object. The
// caller must authenticate and pin the owner, worker, domain and direct record,
// and reserve all accounting before Map. Close requires exclusive admission
// and complete accounting preflight before it changes the mapping. Its caller
// must perform only the no-fail accounting/publication suffix after success.
//
// All fields are disjoint qword locals in the caller's rbp frame. Geometry
// derives logical/mapped; it does not read sizes from the in-band header.
// Errors jump to failAt with a packed MemoryRuntimeV2 status in rax. The caller
// owns rollback and lock/pin release. No helper changes owner or domain state.
type islandBackingMappingLocalsV1 struct {
	capacity   int32
	header     int32
	flags      int32
	capability int32
	generation int32
	base       int32
	logical    int32
	mapped     int32
	used       int32
	failAt     int
}

func emitIslandBackingGeometryV1(e *x64.Emitter, l islandBackingMappingLocalsV1) {
	var invalid []int
	e.MovRaxFromRbpDisp(l.flags)
	e.CmpRaxImm32(1)
	invalid = append(invalid, e.JaRel32())
	e.TestRaxRax()
	debugAt := e.JnzRel32()
	e.MovRaxFromRbpDisp(l.header)
	e.CmpRaxImm32(32)
	invalid = append(invalid, e.JnzRel32())
	normalAt := e.JmpRel32()
	patchMemoryRuntimeJump(e, debugAt, len(e.Buf))
	e.MovRaxFromRbpDisp(l.header)
	e.CmpRaxImm32(4096)
	invalid = append(invalid, e.JnzRel32())
	patchMemoryRuntimeJump(e, normalAt, len(e.Buf))
	e.MovRaxFromRbpDisp(l.capacity)
	e.CmpRaxImm32(int32(runtimeabi.MemoryIslandCapacityMaxBytesV2))
	invalid = append(invalid, e.JaRel32())
	emitDomainMovRdxFromRbp(e, l.header)
	e.Emit(0x48, 0x01, 0xd0) // add rax, rdx: unsigned capacity + header
	invalid = append(invalid, emitWorkerJbRel32(e))
	e.MovMem64RbpDispRax(l.logical)
	e.AddRaxImm32(4095)
	invalid = append(invalid, emitWorkerJbRel32(e))
	e.Emit(0x48, 0x25, 0x00, 0xf0, 0xff, 0xff) // and rax, -4096
	e.MovMem64RbpDispRax(l.mapped)
	validAt := e.JmpRel32()
	for _, at := range invalid {
		patchMemoryRuntimeJump(e, at, len(e.Buf))
	}
	emitDomainFail(e, l.failAt, runtimeabi.MemoryRuntimeV2StatusInvalidArgument)
	patchMemoryRuntimeJump(e, validAt, len(e.Buf))
}

// Map makes one dedicated private anonymous RW mapping, even at capacity zero.
// The fresh mapping supplies the zero debug-header tail. Nothing after a
// successful mmap can return a recoverable failure.
func emitIslandBackingMapV1(e *x64.Emitter, l islandBackingMappingLocalsV1) {
	e.Emit(0x31, 0xff) // xor edi, edi
	e.MovRaxFromRbpDisp(l.mapped)
	e.MovRsiRax()
	e.MovEdxImm32(3)   // PROT_READ | PROT_WRITE
	e.MovR10dImm32(34) // MAP_PRIVATE | MAP_ANONYMOUS
	e.MovRaxImm64(^uint64(0))
	e.MovR8Rax()
	e.Emit(0x45, 0x31, 0xc9) // xor r9d, r9d
	e.MovEaxImm32(linuxSysMmap)
	e.Syscall()
	emitIslandBackingSyscallResultV1(e, l.failAt)
	e.MovMem64RbpDispRax(l.base)
	e.MovRdiRax()
	e.MovRaxImm64(islandBackingHeaderMagicV2)
	e.MovMem64RdiDispRax(0)
	for _, field := range []struct{ local, offset int32 }{
		{l.capability, 8}, {l.generation, 16},
	} {
		e.MovRaxFromRbpDisp(field.local)
		e.MovMem64RdiDispRax(field.offset)
	}
	e.MovRaxFromRbpDisp(l.header)
	e.MovMem32RdiDispEax(24)
	e.MovRaxFromRbpDisp(l.flags)
	e.MovMem32RdiDispEax(28)
}

// ValidateMapping must run only after external owner/direct-record identity
// authentication. The header is an integrity canary, never an identity source.
// In particular, this helper must never receive a RETAINED mapping.
func emitIslandBackingValidateMappingV1(e *x64.Emitter, l islandBackingMappingLocalsV1) {
	var stale []int
	e.MovRaxFromRbpDisp(l.base)
	e.TestRaxRax()
	stale = append(stale, e.JzRel32())
	e.Emit(0x48, 0xa9, 0xff, 0x0f, 0x00, 0x00) // test rax, 4095
	stale = append(stale, e.JnzRel32())
	emitDomainMovRdxFromRbp(e, l.mapped)
	e.Emit(0x48, 0x01, 0xd0) // add rax, mapped
	stale = append(stale, emitWorkerJbRel32(e))
	e.MovRaxFromRbpDisp(l.used)
	emitDomainMovRdxFromRbp(e, l.capacity)
	e.Emit(0x48, 0x39, 0xd0) // cmp used, capacity
	stale = append(stale, e.JaRel32())
	e.MovRaxFromRbpDisp(l.base)
	e.MovRdiRax()
	e.MovRaxImm64(islandBackingHeaderMagicV2)
	e.MovRdxRax()
	e.MovRaxFromRdiDisp(0)
	e.Emit(0x48, 0x39, 0xd0)
	stale = append(stale, e.JnzRel32())
	for _, field := range []struct{ local, offset int32 }{
		{l.capability, 8}, {l.generation, 16},
	} {
		e.MovRaxFromRdiDisp(field.offset)
		emitDomainMovRdxFromRbp(e, field.local)
		e.Emit(0x48, 0x39, 0xd0)
		stale = append(stale, e.JnzRel32())
	}
	for _, field := range []struct{ local, offset int32 }{
		{l.header, 24}, {l.flags, 28},
	} {
		e.MovEaxFromRdiDisp(field.offset)
		emitDomainMovRdxFromRbp(e, field.local)
		e.Emit(0x48, 0x39, 0xd0)
		stale = append(stale, e.JnzRel32())
	}
	e.MovRaxFromRbpDisp(l.flags)
	e.TestRaxRax()
	normalAt := e.JzRel32()
	e.AddRdiImm32(32)
	e.MovEcxImm32((4096 - 32) / 8)
	tailAt := len(e.Buf)
	e.MovRaxFromRdiDisp(0)
	e.TestRaxRax()
	stale = append(stale, e.JnzRel32())
	e.AddRdiImm32(8)
	e.Emit(0x83, 0xe9, 0x01) // sub ecx, 1
	patchMemoryRuntimeJump(e, e.JnzRel32(), tailAt)
	patchMemoryRuntimeJump(e, normalAt, len(e.Buf))
	validAt := e.JmpRel32()
	for _, at := range stale {
		patchMemoryRuntimeJump(e, at, len(e.Buf))
	}
	emitDomainFail(e, l.failAt, runtimeabi.MemoryRuntimeV2StatusStaleHandle)
	patchMemoryRuntimeJump(e, validAt, len(e.Buf))
}

// Scrub implements the frozen no-call primitive. It clears precisely the used
// high-water range, not the header, unused capacity or page-rounding tail.
// Native bytes prevent the compiler from deleting or widening the stores.
func emitIslandBackingScrubV1(e *x64.Emitter, l islandBackingMappingLocalsV1) {
	e.MovRaxFromRbpDisp(l.base)
	e.MovRdiRax()
	e.MovRaxFromRbpDisp(l.header)
	e.Emit(0x48, 0x01, 0xc7) // add rdi, rax
	e.MovRaxFromRbpDisp(l.used)
	e.MovRcxRax()
	e.Emit(0x48, 0xc1, 0xe9, 0x03) // shr rcx, 3
	e.Emit(0xfc)                   // cld
	e.XorEaxEax()
	e.Emit(0xf3, 0x48, 0xab) // rep stosq
	e.MovRaxFromRbpDisp(l.used)
	e.MovRcxRax()
	e.Emit(0x83, 0xe1, 0x07) // and ecx, 7
	e.XorEaxEax()
	e.Emit(0xf3, 0xaa) // rep stosb
}

// Close stops at the first OS error. No accounting, identity, or governor
// fields change here, including on a failed debug close after payload scrub.
// A successful debug close never reads its now inaccessible mapping again.
func emitIslandBackingCloseMappingV1(e *x64.Emitter, l islandBackingMappingLocalsV1) {
	e.MovRaxFromRbpDisp(l.flags)
	e.TestRaxRax()
	debugAt := e.JnzRel32()
	e.MovRaxFromRbpDisp(l.base)
	e.MovRdiRax()
	e.MovRaxFromRbpDisp(l.mapped)
	e.MovRsiRax()
	e.MovEaxImm32(linuxSysMunmap)
	e.Syscall()
	emitIslandBackingSyscallResultV1(e, l.failAt)
	closedAt := e.JmpRel32()
	patchMemoryRuntimeJump(e, debugAt, len(e.Buf))
	emitIslandBackingScrubV1(e, l)
	e.MovRaxFromRbpDisp(l.mapped)
	e.AddRaxImm32(-4096)
	e.TestRaxRax()
	emptyAt := e.JzRel32()
	e.MovRsiRax()
	e.MovRaxFromRbpDisp(l.base)
	e.AddRaxImm32(4096)
	e.MovRdiRax()
	e.MovEdxImm32(4) // MADV_DONTNEED
	e.MovEaxImm32(linuxSysMadvise)
	e.Syscall()
	emitIslandBackingSyscallResultV1(e, l.failAt)
	patchMemoryRuntimeJump(e, emptyAt, len(e.Buf))
	e.MovRaxFromRbpDisp(l.base)
	e.MovRdiRax()
	e.MovRaxFromRbpDisp(l.mapped)
	e.MovRsiRax()
	e.XorEdxEdx() // PROT_NONE
	e.MovEaxImm32(linuxSysMprotect)
	e.Syscall()
	emitIslandBackingSyscallResultV1(e, l.failAt)
	patchMemoryRuntimeJump(e, closedAt, len(e.Buf))
}

func emitIslandBackingSyscallResultV1(e *x64.Emitter, failAt int) {
	e.TestRaxRax()
	okAt := e.JgeRel32()
	e.Emit(0x48, 0xf7, 0xd8)       // neg rax: errno
	e.Emit(0x48, 0xc1, 0xe0, 0x20) // shl rax, 32: detail
	e.Emit(0x48, 0x83, 0xc8, byte(runtimeabi.MemoryRuntimeV2StatusOSError))
	patchMemoryRuntimeJump(e, e.JmpRel32(), failAt)
	patchMemoryRuntimeJump(e, okAt, len(e.Buf))
}
