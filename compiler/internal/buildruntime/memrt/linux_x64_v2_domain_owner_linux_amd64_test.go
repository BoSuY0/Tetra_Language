//go:build linux && amd64

package memrt

import (
	"tetra_language/compiler/internal/backend/x64"
	"tetra_language/compiler/internal/format/tobj"
	"tetra_language/compiler/internal/runtimeabi"
)

// Test-side typed-owner harness for the successor domain contracts.
//
// The standalone provider binds no typed-owner entries, so tests that open
// child domains bind a REQUEST owner arena themselves: a private anonymous
// mapping with the MemoryDynamicOwnerArenaHeaderV1 page followed by 65536
// RequestOwnerSlotV1 rows in phase OPENING with generation 1. Every helper
// below keeps the register conventions the older tests relied on: open
// leaves the status in rax and the domain handle (or zero) in rdx, close
// takes the handle in rdi and derives the owner identity from the domain
// slot, and move keeps the entry batch at [rsp+24].

const (
	domainOwnerTestMmapFailureExit = 199
	linuxMmapSyscallForOwnerTest   = 9
	// Forged parent identity used by nested-domain tests: the standalone
	// provider cannot open TASK-owned domains, so tests that need a child
	// of a child rewrite the parent slot's owner kind to TASK and point the
	// child's REQUEST row at that owner.
	domainOwnerTestForgedParentKind = runtimeabi.MemoryDomainOwnerTaskV2
)

func domainOwnerTestClass(index int) domainOwnerClass {
	return domainOwnerClasses[index]
}

func domainOwnerTestEntryOffset(class domainOwnerClass) int32 {
	return linuxX64MemoryRootTypedOwnerDirectoryOffset +
		linuxX64MemoryTypedOwnerDirectoryEntriesOffset +
		class.ordinal*linuxX64MemoryTypedOwnerDirectoryEntryBytes
}

const domainOwnerTestBoundMaskOffset = linuxX64MemoryRootTypedOwnerDirectoryOffset +
	linuxX64MemoryTypedOwnerDirectoryBoundMaskOffset

// Register codes for the raw mov encodings below.
const (
	testRegRax = 0
	testRegRcx = 1
	testRegRdx = 2
	testRegRsi = 6
	testRegRdi = 7
	testRegR8  = 8
	testRegR9  = 9
	testRegR10 = 10
)

// emitTestMovRegMem emits mov reg, [base+disp32]; base must not be rsp/r12.
func emitTestMovRegMem(e *x64.Emitter, reg, base byte, disp int32) {
	e.Emit(0x48|(reg>>3)<<2|(base>>3), 0x8b, 0x80|(reg&7)<<3|(base&7))
	emitDomainUint32(e, uint32(disp))
}

// emitTestMovMemReg emits mov [base+disp32], reg; base must not be rsp/r12.
func emitTestMovMemReg(e *x64.Emitter, base, reg byte, disp int32) {
	e.Emit(0x48|(reg>>3)<<2|(base>>3), 0x89, 0x80|(reg&7)<<3|(base&7))
	emitDomainUint32(e, uint32(disp))
}

// emitTestMovMemImm32 emits mov qword [base+disp32], simm32.
func emitTestMovMemImm32(e *x64.Emitter, base byte, disp int32, value int32) {
	e.Emit(0x48|(base>>3), 0xc7, 0x80|(base&7))
	emitDomainUint32(e, uint32(disp))
	emitDomainUint32(e, uint32(value))
}

// emitTestMovRegImm64 emits movabs reg, imm64.
func emitTestMovRegImm64(e *x64.Emitter, reg byte, value uint64) {
	e.Emit(0x48|(reg>>3), 0xb8|(reg&7))
	emitWorkerUint64ForTest(e, value)
}

// emitTestMovRegRsp emits mov reg, [rsp+disp8].
func emitTestMovRegRsp(e *x64.Emitter, reg byte, disp byte) {
	e.Emit(0x48|(reg>>3)<<2, 0x8b, 0x44|(reg&7)<<3, 0x24, disp)
}

// emitTestMovRspReg emits mov [rsp+disp8], reg.
func emitTestMovRspReg(e *x64.Emitter, disp byte, reg byte) {
	e.Emit(0x48|(reg>>3)<<2, 0x89, 0x44|(reg&7)<<3, 0x24, disp)
}

// emitTestRootAddressToRdi loads the aligned process root into rdi through
// the candidate's root probe symbol (main test objects own no data section,
// so they cannot carry a data relocation). Clobbers rax and r11.
// emitTestRootAddressToRdi loads the runtime root. A binary linked against the
// maintenance surface has no candidate probe symbol, so such a caller passes
// the exact root probe and the address is derived from init_v2 instead.
func emitTestRootAddressToRdi(
	e *x64.Emitter,
	relocs *[]tobj.Reloc,
	rootProbe ...maintenanceRootProbeForTest,
) {
	if len(rootProbe) != 0 {
		emitMaintenanceLoadExactRootForTest(e, relocs, rootProbe[0])
		e.MovRdiRax()
		return
	}
	emitRuntimeCallForTest(e, relocs, lifecycleRootProbeSymbolForTest)
	e.MovRdiRax()
}

// emitDomainBindRequestOwnerForTest binds the REQUEST typed-owner entry
// (ordinal 1) when it is not bound yet.
func emitDomainBindRequestOwnerForTest(e *x64.Emitter, relocs *[]tobj.Reloc) {
	emitDomainBindOwnerClassForTest(e, relocs, domainOwnerTestClass(0))
}

// emitDomainUnbindForgedOwnersForTest reverses every test-side owner
// binding before the exit coordinator runs: the standalone freeze
// coordinator requires an empty typed-owner bound mask, so each forged
// arena is unmapped and its directory entry zeroed. Idempotent per class;
// preserves rdx.
func emitDomainUnbindForgedOwnersForTest(
	e *x64.Emitter,
	relocs *[]tobj.Reloc,
	rootProbe ...maintenanceRootProbeForTest,
) {
	for _, class := range domainOwnerClasses {
		emitDomainUnbindOwnerClassForTest(e, relocs, class, rootProbe...)
	}
}

// emitDomainUnbindOwnerClassForTest clears one forged typed-owner class
// when its directory bit is set: clears the bit, unmaps the arena and
// zeroes the 128-byte directory entry. Exits with 198 when munmap fails.
func emitDomainUnbindOwnerClassForTest(
	e *x64.Emitter,
	relocs *[]tobj.Reloc,
	class domainOwnerClass,
	rootProbe ...maintenanceRootProbeForTest,
) {
	arenaBytes := class.rowCountMax * domainOwnerRowBytes
	headerBytes := int32(0)
	if class.dynamic {
		headerBytes = linuxX64MemoryDynamicOwnerHeaderBytes
	}
	e.PushRdx()
	emitTestRootAddressToRdi(e, relocs, rootProbe...)
	emitTestMovRegMem(e, testRegRax, testRegRdi, domainOwnerTestBoundMaskOffset)
	e.Emit(0x48, 0xc1, 0xe8, byte(class.ordinal)) // shr rax, ordinal
	e.Emit(0xa8, 0x01)                            // test al, 1
	unboundAt := e.JzRel32()
	e.Emit(0xf0, 0x48, 0x83, 0xa7) // lock and qword [rdi+disp32], imm8
	emitDomainUint32(e, domainOwnerTestBoundMaskOffset)
	e.Emit(byte(^(1 << byte(class.ordinal))))
	e.Emit(0x4c, 0x8d, 0x87) // lea r8, [rdi+disp32]
	emitDomainUint32(e, uint32(domainOwnerTestEntryOffset(class)))
	// The arena base was published after the optional header page.
	emitTestMovRegMem(e, testRegRdi, testRegR8, linuxX64MemoryTypedOwnerEntryArenaBaseOffset)
	e.Emit(0x48, 0x81, 0xef) // sub rdi, header bytes
	emitDomainUint32(e, uint32(headerBytes))
	for word := int32(0); word < linuxX64MemoryTypedOwnerDirectoryEntryBytes/8; word++ {
		emitTestMovMemImm32(e, testRegR8, word*8, 0)
	}
	e.MovEsiImm32(uint32(headerBytes + arenaBytes))
	e.MovEaxImm32(linuxSysMunmap)
	e.Syscall()
	e.TestRaxRax()
	unmappedAt := e.JzRel32()
	emitWorkerChildExitForTest(e, domainOwnerTestMmapFailureExit-1)
	patchRuntimeJumpForTest(e, unmappedAt)
	patchRuntimeJumpForTest(e, unboundAt)
	e.PopRdx()
}

// emitDomainBindOwnerClassForTest binds one typed-owner class when its
// directory bit is clear: a private anonymous mapping holding the dynamic
// header page (dynamic classes only) and rowCountMax rows in phase OPENING
// with generation 1. The helper is idempotent so it can follow every init,
// preserves rdx, and exits with 199 when mmap fails.
func emitDomainBindOwnerClassForTest(
	e *x64.Emitter,
	relocs *[]tobj.Reloc,
	class domainOwnerClass,
) {
	arenaBytes := class.rowCountMax * domainOwnerRowBytes
	headerBytes := int32(0)
	if class.dynamic {
		headerBytes = linuxX64MemoryDynamicOwnerHeaderBytes
	}
	e.PushRdx()
	emitTestRootAddressToRdi(e, relocs)
	emitTestMovRegMem(e, testRegRax, testRegRdi, domainOwnerTestBoundMaskOffset)
	e.Emit(0x48, 0xc1, 0xe8, byte(class.ordinal)) // shr rax, ordinal
	e.Emit(0xa8, 0x01)                            // test al, 1
	boundAt := e.JnzRel32()

	// mmap(NULL, bytes, PROT_READ|PROT_WRITE, MAP_PRIVATE|MAP_ANONYMOUS, -1, 0)
	e.Emit(0x31, 0xff) // xor edi, edi
	e.MovEsiImm32(uint32(headerBytes + arenaBytes))
	e.MovEdxImm32(0x3)
	e.MovR10dImm32(0x22)
	e.Emit(0x49, 0xc7, 0xc0, 0xff, 0xff, 0xff, 0xff) // mov r8, -1
	e.Emit(0x45, 0x31, 0xc9)                         // xor r9d, r9d
	e.MovEaxImm32(linuxMmapSyscallForOwnerTest)
	e.Syscall()
	e.Emit(0x48, 0xc7, 0xc1, 0x00, 0xf0, 0xff, 0xff) // mov rcx, -4096
	e.CmpRaxRcx()
	e.Emit(0x0f, 0x82, 0, 0, 0, 0) // jb mapped (unsigned: rax < -4096)
	mappedAt := len(e.Buf) - 4
	emitWorkerChildExitForTest(e, domainOwnerTestMmapFailureExit)
	patchRuntimeJumpForTest(e, mappedAt)

	// rsi = mapping, rdi = rows.
	e.MovRsiRax()
	if class.dynamic {
		emitTestMovMemImm32(
			e, testRegRsi, linuxX64MemoryDynamicOwnerHeaderArenaGenerationOffset, 1,
		)
	}
	e.Emit(0x48, 0x8d, 0xbe) // lea rdi, [rsi+disp32]
	emitDomainUint32(e, uint32(headerBytes))
	e.PushRdi()
	e.MovEcxImm32(uint32(class.rowCountMax))
	rowLoopAt := len(e.Buf)
	emitTestMovMemImm32(e, testRegRdi, domainOwnerRowStateOffset, domainOwnerRowStateOpening)
	emitTestMovMemImm32(e, testRegRdi, domainOwnerRowGenerationOffset, 1)
	if class.parentFields {
		// RequestOwnerSlotV1 parent identity: PROCESS with nonzero handle
		// and generation, as the owner-layout contract requires.
		emitTestMovMemImm32(
			e, testRegRdi, domainOwnerRequestParentKindOffset,
			int32(runtimeabi.MemoryDomainOwnerProcessV2),
		)
		emitTestMovMemImm32(e, testRegRdi, domainOwnerRequestParentHandleOffset, 1)
		emitTestMovMemImm32(e, testRegRdi, domainOwnerRequestParentGenerationOffset, 1)
	}
	e.AddRdiImm32(domainOwnerRowBytes)
	e.DecEcx()
	rowLoopJumpAt := e.JnzRel32()
	patchMemoryRuntimeJump(e, rowLoopJumpAt, rowLoopAt)
	e.PopRsi() // rsi = rows

	// Publish the directory entry, then the bound bit.
	emitTestRootAddressToRdi(e, relocs)
	e.Emit(0x4c, 0x8d, 0x87) // lea r8, [rdi+disp32]
	emitDomainUint32(e, uint32(domainOwnerTestEntryOffset(class)))
	emitTestMovRegImm64(
		e, testRegRax,
		uint64(class.ordinal+1)|uint64(class.ownerKindMask())<<32,
	)
	emitTestMovMemReg(e, testRegR8, testRegRax, linuxX64MemoryTypedOwnerEntryResolverClassOffset)
	emitTestMovMemReg(e, testRegR8, testRegRsi, linuxX64MemoryTypedOwnerEntryArenaBaseOffset)
	emitTestMovMemImm32(e, testRegR8, linuxX64MemoryTypedOwnerEntryArenaGenerationOffset, 1)
	emitTestMovRegImm64(
		e, testRegRax, uint64(arenaBytes)|uint64(domainOwnerRowBytes)<<32,
	)
	emitTestMovMemReg(e, testRegR8, testRegRax, linuxX64MemoryTypedOwnerEntryArenaBytesOffset)
	emitTestMovRegImm64(
		e, testRegRax,
		uint64(class.rowCountMax)|uint64(domainOwnerRowStateOffset)<<32,
	)
	emitTestMovMemReg(e, testRegR8, testRegRax, linuxX64MemoryTypedOwnerEntryRowCountOffset)
	emitTestMovRegImm64(
		e, testRegRax,
		uint64(domainOwnerRowGenerationOffset)|uint64(class.domainOffset)<<32,
	)
	emitTestMovMemReg(
		e, testRegR8, testRegRax, linuxX64MemoryTypedOwnerEntryGenerationOffsetOffset,
	)
	emitTestMovRegImm64(
		e, testRegRax, uint64(class.authorityOffset)|uint64(class.ordinal+1)<<32,
	)
	emitTestMovMemReg(
		e, testRegR8, testRegRax, linuxX64MemoryTypedOwnerEntryAuthorityOffsetOffset,
	)
	for word := int32(0); word < 4; word++ {
		emitTestMovRegImm64(e, testRegRax, 0x5245515545535431+uint64(word))
		emitTestMovMemReg(
			e, testRegR8, testRegRax,
			linuxX64MemoryTypedOwnerEntryLayoutDigestOffset+word*8,
		)
	}
	emitTestMovRegImm64(
		e, testRegRax, uint64(1)<<32|linuxX64MemoryTypedOwnerEntryStateActive,
	)
	emitTestMovMemReg(e, testRegR8, testRegRax, linuxX64MemoryTypedOwnerEntryControlOffset)
	e.Emit(0xf0, 0x48, 0x83, 0x8f) // lock or qword [rdi+disp32], imm8
	emitDomainUint32(e, domainOwnerTestBoundMaskOffset)
	e.Emit(1 << byte(class.ordinal))
	patchRuntimeJumpForTest(e, boundAt)
	e.PopRdx()
}

// emitDomainSlotAddressToR10ForTest loads the domain slot named by the
// handle in rsi into r10 without validation (the caller knows it exists).
// Clobbers rax, rdi, r9, r10 and r11.
func emitDomainSlotAddressToR10ForTest(e *x64.Emitter, relocs *[]tobj.Reloc) {
	emitTestRootAddressToRdi(e, relocs)
	emitTestMovRegMem(e, testRegR9, testRegRdi, linuxX64MemoryRootDomainArenaOffset)
	e.Emit(0x41, 0x89, 0xf2)       // mov r10d, esi
	e.Emit(0x41, 0x83, 0xea, 0x01) // sub r10d, 1
	e.Emit(0x49, 0xc1, 0xe2, linuxX64MemoryDomainSlotShift)
	e.Emit(0x4d, 0x01, 0xca) // add r10, r9
	e.Emit(0x49, 0x81, 0xc2) // add r10, imm32
	emitDomainUint32(e, linuxX64MemoryDomainHeaderBytes)
}

// emitDomainForgeSlotOwnerKindForTest rewrites the owner kind recorded in
// the domain slot named by the handle register (13 or 15) so nested tests
// can present the domain as a TASK-owned parent and restore it afterwards.
func emitDomainForgeSlotOwnerKindForTest(
	e *x64.Emitter,
	relocs *[]tobj.Reloc,
	register int,
	ownerKind runtimeabi.MemoryDomainOwnerKindV2,
) {
	switch register {
	case 13:
		e.Emit(0x4c, 0x89, 0xee) // mov rsi, r13
	case 15:
		e.Emit(0x4c, 0x89, 0xfe) // mov rsi, r15
	default:
		panic("unsupported domain handle register")
	}
	emitDomainSlotAddressToR10ForTest(e, relocs)
	e.Emit(0x41, 0x8b, 0x82) // mov eax, [r10+disp32] (zero-extends the kind)
	emitDomainUint32(e, linuxX64MemoryDomainKindOwnerOffset)
	emitTestMovRegImm64(e, testRegRcx, uint64(ownerKind)<<32)
	e.Emit(0x48, 0x09, 0xc8) // or rax, rcx
	emitTestMovMemReg(e, testRegR10, testRegRax, linuxX64MemoryDomainKindOwnerOffset)
}

// emitDomainSetRequestRowParentForTest rewrites the parent identity of one
// REQUEST owner row: PROCESS rows carry handle 1 generation 1, forged TASK
// rows point at the REQUEST owner handle of the parent domain.
func emitDomainSetRequestRowParentForTest(
	e *x64.Emitter,
	relocs *[]tobj.Reloc,
	rowOwnerID uint64,
	parentKind runtimeabi.MemoryDomainOwnerKindV2,
	parentOwnerID uint64,
) {
	class := domainOwnerTestClass(0)
	emitTestRootAddressToRdi(e, relocs)
	emitTestMovRegMem(
		e, testRegR10, testRegRdi,
		domainOwnerTestEntryOffset(class)+linuxX64MemoryTypedOwnerEntryArenaBaseOffset,
	)
	e.Emit(0x49, 0x81, 0xc2) // add r10, imm32
	emitDomainUint32(e, uint32((rowOwnerID-1)*domainOwnerRowBytes))
	emitTestMovMemImm32(e, testRegR10, domainOwnerRequestParentKindOffset, int32(parentKind))
	emitTestMovRegImm64(e, testRegRax, parentOwnerID)
	emitTestMovMemReg(e, testRegR10, testRegRax, domainOwnerRequestParentHandleOffset)
	emitTestMovMemImm32(e, testRegR10, domainOwnerRequestParentGenerationOffset, 1)
}

// emitDomainForgeNestedParentForTest prepares the domain in the handle
// register as a forged TASK parent for the REQUEST row rowOwnerID.
func emitDomainForgeNestedParentForTest(
	e *x64.Emitter,
	relocs *[]tobj.Reloc,
	register int,
	parentOwnerID uint64,
	rowOwnerID uint64,
) {
	emitDomainForgeSlotOwnerKindForTest(e, relocs, register, domainOwnerTestForgedParentKind)
	emitDomainSetRequestRowParentForTest(
		e, relocs, rowOwnerID, domainOwnerTestForgedParentKind, parentOwnerID,
	)
}

// emitDomainRestoreNestedParentForTest undoes emitDomainForgeNestedParentForTest
// on the parent slot so the REQUEST owner can close it.
func emitDomainRestoreNestedParentForTest(
	e *x64.Emitter,
	relocs *[]tobj.Reloc,
	register int,
) {
	emitDomainForgeSlotOwnerKindForTest(
		e, relocs, register, runtimeabi.MemoryDomainOwnerRequestV2,
	)
}

// emitDomainOpenStackTailForTest completes a domain_open call whose register
// arguments (rdi..r9) are already loaded: the budget and a zeroed out16
// travel on the stack, and on return rdx/rcx carry the out16 pair.
func emitDomainOpenStackTailForTest(e *x64.Emitter, relocs *[]tobj.Reloc, budget uint64) {
	e.SubRspImm32(16)
	e.Emit(0x48, 0xc7, 0x04, 0x24, 0, 0, 0, 0)       // mov qword [rsp], 0
	e.Emit(0x48, 0xc7, 0x44, 0x24, 0x08, 0, 0, 0, 0) // mov qword [rsp+8], 0
	e.Emit(0x48, 0x89, 0xe0)                         // mov rax, rsp
	e.Emit(0x50)                                     // push rax (out16)
	emitTestMovRegImm64(e, testRegRax, budget)
	e.Emit(0x50) // push rax (budget)
	emitRuntimeCallForTest(e, relocs, runtimeabi.MemoryRuntimeDomainOpenV2Symbol)
	e.AddRspImm32(16)
	emitTestMovRegRsp(e, testRegRdx, 0)
	emitTestMovRegRsp(e, testRegRcx, 8)
	e.AddRspImm32(16)
}

// emitDomainOpenTailForTest calls domain_open with the parent handle already
// in rdi. The parent authority is the numerically equal handle value, the
// owner generation is 1 (the harness arena generation), and the budget and
// out16 pointer travel on the stack. On return rax holds the status, rdx the
// domain handle and rcx the domain authority; failures leave rdx and rcx zero.
func emitDomainOpenTailForTest(
	e *x64.Emitter,
	relocs *[]tobj.Reloc,
	kind runtimeabi.MemoryDomainKindV2,
	ownerKind runtimeabi.MemoryDomainOwnerKindV2,
	ownerID uint64,
	budget uint64,
) {
	e.MovRsiRdi()
	emitTestMovRegImm64(e, testRegRdx, uint64(kind))
	emitTestMovRegImm64(e, testRegRcx, uint64(ownerKind))
	emitTestMovRegImm64(e, testRegR8, ownerID)
	e.MovR9dImm32(1)
	emitDomainOpenStackTailForTest(e, relocs, budget)
}

// emitDomainCloseTailForTest calls domain_close with the domain handle in
// rdi. The authority is the numerically equal handle value; the owner
// identity is read from the live domain slot when the handle names it and
// otherwise defaults to REQUEST owner 1 generation 1.
func emitDomainCloseTailForTest(e *x64.Emitter, relocs *[]tobj.Reloc) {
	e.MovRsiRdi()
	emitTestRootAddressToRdi(e, relocs)
	emitTestMovRegMem(e, testRegR9, testRegRdi, linuxX64MemoryRootDomainArenaOffset)
	e.MovRdiRsi()
	e.MovEdxImm32(uint32(runtimeabi.MemoryDomainOwnerRequestV2))
	e.MovEcxImm32(1)
	e.MovR8dImm32(1)
	e.Emit(0x4d, 0x85, 0xc9) // test r9, r9
	noArenaAt := e.JzRel32()
	e.Emit(0x41, 0x89, 0xf2) // mov r10d, esi
	e.Emit(0x45, 0x85, 0xd2) // test r10d, r10d
	zeroAt := e.JzRel32()
	e.Emit(0x41, 0x83, 0xea, 0x01) // sub r10d, 1
	e.Emit(0x41, 0x81, 0xfa)       // cmp r10d, imm32
	emitDomainUint32(e, linuxX64MemoryDomainSlotCount)
	rangeAt := e.JaeRel32()
	e.Emit(0x49, 0xc1, 0xe2, linuxX64MemoryDomainSlotShift) // shl r10, 7
	e.Emit(0x4d, 0x01, 0xca)                                // add r10, r9
	e.Emit(0x49, 0x81, 0xc2)                                // add r10, imm32
	emitDomainUint32(e, linuxX64MemoryDomainHeaderBytes)
	e.Emit(0x49, 0x3b, 0xb2) // cmp rsi, [r10+disp32]
	emitDomainUint32(e, linuxX64MemoryDomainHandleOffset)
	mismatchAt := e.JnzRel32()
	emitTestMovRegMem(e, testRegRdx, testRegR10, linuxX64MemoryDomainKindOwnerOffset)
	e.Emit(0x48, 0xc1, 0xea, 0x20) // shr rdx, 32
	emitTestMovRegMem(e, testRegRcx, testRegR10, linuxX64MemoryDomainOwnerHandleOffset)
	emitTestMovRegMem(e, testRegR8, testRegR10, linuxX64MemoryDomainOwnerGenerationOffset)
	for _, at := range []int{noArenaAt, zeroAt, rangeAt, mismatchAt} {
		patchRuntimeJumpForTest(e, at)
	}
	emitRuntimeCallForTest(e, relocs, runtimeabi.MemoryRuntimeDomainCloseV2Symbol)
}

// emitDomainMoveCallForTest moves the single 32-byte entry at [rsp+24] to
// the destination handle stored at [rsp+destinationStackOffset] (or to the
// process domain when the offset is negative). The entry source authority
// is derived from the entry source domain, the destination authority from
// the destination handle, and the flags word is zero.
func emitDomainMoveCallForTest(
	e *x64.Emitter,
	relocs *[]tobj.Reloc,
	destinationStackOffset int,
	logicalBytes uint32,
) {
	emitTestMovRegRsp(e, testRegRax, 0x18+runtimeabi.MemoryMoveEntryV2SourceDomainOffset)
	emitTestMovRspReg(e, 0x18+runtimeabi.MemoryMoveEntryV2SourceAuthorityOffset, testRegRax)
	if destinationStackOffset >= 0 {
		emitTestMovRegRsp(e, testRegRdx, byte(destinationStackOffset))
	} else {
		emitDomainMovRdxImm64(e, runtimeabi.MemoryProcessRootDomainHandleV2)
	}
	e.SubRspImm32(16)
	e.Emit(0x48, 0xc7, 0x04, 0x24, 0, 0, 0, 0) // mov qword [rsp], 0 (flags)
	e.Emit(0x48, 0x8d, 0x7c, 0x24, 0x28)       // lea rdi, [rsp+40]
	e.MovEsiImm32(1)
	e.Emit(0x48, 0x89, 0xd1) // mov rcx, rdx
	e.MovR8dImm32(uint32(runtimeabi.MemoryTransferTaskPayloadV2))
	e.MovR9dImm32(logicalBytes)
	emitRuntimeCallForTest(e, relocs, runtimeabi.MemoryRuntimeDomainMoveV2Symbol)
	e.AddRspImm32(16)
}

// emitDomainMoveImmediateForTest calls domain_move with immediate arguments.
// The destination authority is the numerically equal destination value.
func emitDomainMoveImmediateForTest(
	e *x64.Emitter,
	relocs *[]tobj.Reloc,
	entries uint64,
	count uint32,
	destination uint64,
	transferKind runtimeabi.MemoryTransferKindV2,
	logicalBytes uint32,
	flags uint32,
) {
	emitDomainMovRdiImm64ForTest(e, entries)
	e.MovEsiImm32(count)
	emitDomainMovRdxImm64(e, destination)
	e.Emit(0x48, 0x89, 0xd1) // mov rcx, rdx
	e.MovR8dImm32(uint32(transferKind))
	e.MovR9dImm32(logicalBytes)
	e.SubRspImm32(16)
	e.Emit(0x48, 0xc7, 0x04, 0x24) // mov qword [rsp], imm32
	emitDomainUint32(e, flags)
	emitRuntimeCallForTest(e, relocs, runtimeabi.MemoryRuntimeDomainMoveV2Symbol)
	e.AddRspImm32(16)
}

// emitDomainMoveStackCallForTest calls domain_move for a batch that lives at
// [rsp+entriesOffset] with the destination in rdx, mirroring the register
// setup the batch tests used before the authority arguments existed.
func emitDomainMoveStackCallForTest(
	e *x64.Emitter,
	relocs *[]tobj.Reloc,
	entriesOffset byte,
	count uint32,
	transferKind runtimeabi.MemoryTransferKindV2,
	logicalBytes uint32,
) {
	e.SubRspImm32(16)
	e.Emit(0x48, 0xc7, 0x04, 0x24, 0, 0, 0, 0) // mov qword [rsp], 0 (flags)
	e.Emit(0x48, 0x8d, 0x7c, 0x24, entriesOffset+16)
	e.MovEsiImm32(count)
	e.Emit(0x48, 0x89, 0xd1) // mov rcx, rdx
	e.MovR8dImm32(uint32(transferKind))
	e.MovR9dImm32(logicalBytes)
	emitRuntimeCallForTest(e, relocs, runtimeabi.MemoryRuntimeDomainMoveV2Symbol)
	e.AddRspImm32(16)
}

// emitDomainMoveEmptyBatchToRdxForTest calls domain_move with an empty
// batch, the destination already in rdx and the matching authority value.
func emitDomainMoveEmptyBatchToRdxForTest(e *x64.Emitter, relocs *[]tobj.Reloc) {
	e.SubRspImm32(16)
	e.Emit(0x48, 0xc7, 0x04, 0x24, 0, 0, 0, 0) // mov qword [rsp], 0 (flags)
	e.Emit(0x31, 0xff)                         // xor edi, edi
	e.Emit(0x31, 0xf6)                         // xor esi, esi
	e.Emit(0x48, 0x89, 0xd1)                   // mov rcx, rdx
	e.MovR8dImm32(uint32(runtimeabi.MemoryTransferActorMessageV2))
	e.Emit(0x45, 0x31, 0xc9) // xor r9d, r9d
	emitRuntimeCallForTest(e, relocs, runtimeabi.MemoryRuntimeDomainMoveV2Symbol)
	e.AddRspImm32(16)
}
