package memrt

import "tetra_language/compiler/internal/backend/x64"

const (
	spanFreeIndexShift = 10 // One KiB per span, separate from the published block records.
	spanFreeSummary    = 0  // One bit for each nonempty group of 64 free blocks.
	spanLiveCount      = 8
	spanIndexMetadata  = 16
	spanIndexNext      = 24
	spanIndexPrev      = 32
	spanIndexBucket    = 40
	spanFreeBits       = 64
	spanBucketShift    = 8 // Buckets per worker for the (domain, size class) key.
	spanBucketArea     = linuxX64MemorySpanBlockArenaBytes +
		(linuxX64MemorySpanCount << spanFreeIndexShift)
	spanHeapArenaBytes = spanBucketArea + (linuxX64MemoryWorkerSlotCount << (spanBucketShift + 3))
)

// emitSpanIndexAddress returns the row for a validated block table in rax.
func emitSpanIndexAddress(e *x64.Emitter, root, table int32) {
	emitWorkerLoadRootToRdi(e, root)
	e.MovRdxFromRdiDisp(linuxX64MemoryRootSpanBlockArenaOffset)
	e.MovRaxFromRbpDisp(table)
	e.Emit(0x48, 0x29, 0xd0) // sub rax, rdx
	e.ShrRaxImm8(linuxX64MemorySpanBlockSlotShift)
	e.ShlRaxImm8(spanFreeIndexShift)
	e.AddRaxRdx()
	e.AddRaxImm32(linuxX64MemorySpanBlockArenaBytes)
}

func emitInitSpanIndex(e *x64.Emitter) {
	emitSpanIndexAddress(e, allocateLocalRoot, allocateLocalSpanBlockSlot)
	e.MovRdiRax()
	e.MovMem32RdiDispImm32(spanLiveCount, 1)
	// Block zero is already live. The remaining blocks have never been issued.
	e.MovRdxFromRbpDisp(allocateLocalSpanBlockCount)
	e.MovEcxImm32(1)
	loop := len(e.Buf)
	e.Emit(0x48, 0x39, 0xd1) // cmp rcx, rdx
	done := e.JaeRel32()
	e.Emit(0x48, 0x0f, 0xab, 0x4f, spanFreeBits) // bts [rdi + spanFreeBits], rcx
	e.MovRaxRcx()
	e.ShrRaxImm8(6)
	e.Emit(0x48, 0x0f, 0xab, 0x07) // bts [rdi], rax
	e.Emit(0x48, 0xff, 0xc1)       // inc rcx
	patchMemoryRuntimeJump(e, e.JmpRel32(), loop)
	patchMemoryRuntimeJump(e, done, len(e.Buf))

	e.MovRaxFromRbpDisp(allocateLocalMetadataSlot)
	e.MovMem64RdiDispRax(spanIndexMetadata)
	emitAllocateSpanBucketAddress(e)
	e.PushRax()
	emitSpanIndexAddress(e, allocateLocalRoot, allocateLocalSpanBlockSlot)
	e.MovRdiRax()
	e.PopRax()
	e.MovMem64RdiDispRax(spanIndexBucket)
	e.MovRaxFromRdiDisp(spanFreeSummary)
	e.TestRaxRax()
	full := e.JzRel32()
	emitLinkFreeSpan(e)
	patchMemoryRuntimeJump(e, full, len(e.Buf))
}

// emitAllocateSpanBucketAddress selects a worker's bucket using the domain and
// size class. The lookup still compares the full identities after a collision.
func emitAllocateSpanBucketAddress(e *x64.Emitter) {
	emitWorkerLoadRootToRdi(e, allocateLocalRoot)
	e.MovRdxFromRdiDisp(linuxX64MemoryRootSpanBlockArenaOffset)
	e.MovRsiRdx()
	e.MovRaxFromRbpDisp(allocateLocalOwnerRouteHandle)
	e.MovEaxEax() // The low word is the one-based worker ordinal.
	e.AddRaxImm32(-1)
	e.ShlRaxImm8(spanBucketShift + 3)
	e.MovR8Rax()
	e.MovRaxFromRbpDisp(allocateLocalDomain)
	e.MovRdxRax()
	e.ShrRaxImm8(32)
	e.Emit(0x48, 0x31, 0xd0) // xor rax, rdx
	e.MovRcxFromRbpDisp(allocateLocalSpanClassIndex)
	e.Emit(0x48, 0x6b, 0xc9, 115) // imul rcx, rcx, 115
	e.Emit(0x48, 0x31, 0xc8)      // xor rax, rcx
	e.Emit(0x25, 0xff, 0, 0, 0)   // and eax, 255
	e.ShlRaxImm8(3)
	e.Emit(0x4c, 0x01, 0xc0) // add rax, r8
	e.Emit(0x48, 0x01, 0xf0) // add rax, rsi
	e.AddRaxImm32(spanBucketArea)
}

// The bucket holds only spans with free blocks. A full span leaves the list
// immediately; the first completed free adds it back. rdi is the span row.
func emitLinkFreeSpan(e *x64.Emitter) {
	e.MovRdxFromRdiDisp(spanIndexBucket)
	e.Emit(0x48, 0x8b, 0x02) // mov rax, [rdx]
	e.MovMem64RdiDispRax(spanIndexNext)
	e.TestRaxRax()
	noHead := e.JzRel32()
	e.Emit(0x48, 0x89, 0x78, spanIndexPrev) // mov [rax + spanIndexPrev], rdi
	patchMemoryRuntimeJump(e, noHead, len(e.Buf))
	e.Emit(0x48, 0x89, 0x3a) // mov [rdx], rdi
}

func emitUnlinkFullSpan(e *x64.Emitter) {
	e.MovRaxFromRdiDisp(spanIndexNext)
	e.MovRdxFromRdiDisp(spanIndexPrev)
	e.Emit(0x48, 0x85, 0xd2) // test rdx, rdx
	isHead := e.JzRel32()
	e.Emit(0x48, 0x89, 0x42, spanIndexNext) // mov [rdx + spanIndexNext], rax
	updated := e.JmpRel32()
	patchMemoryRuntimeJump(e, isHead, len(e.Buf))
	e.MovRsiRax()
	e.MovRaxFromRdiDisp(spanIndexBucket)
	e.Emit(0x48, 0x89, 0x30) // mov [rax], rsi
	e.MovRaxRsi()
	patchMemoryRuntimeJump(e, updated, len(e.Buf))
	e.TestRaxRax()
	noNext := e.JzRel32()
	e.Emit(0x48, 0x89, 0x50, spanIndexPrev) // mov [rax + spanIndexPrev], rdx
	patchMemoryRuntimeJump(e, noNext, len(e.Buf))
	e.XorEaxEax()
	e.MovMem64RdiDispRax(spanIndexNext)
	e.MovMem64RdiDispRax(spanIndexPrev)
}

// emitPickFreeSpanBlock leaves the block index in rax. No state changes until
// allocation commits; a failed recommit leaves the same block available.
func emitPickFreeSpanBlock(e *x64.Emitter) (none int) {
	emitSpanIndexAddress(e, allocateLocalRoot, allocateLocalSpanBlockSlot)
	e.MovRdiRax()
	e.MovRaxFromRdiDisp(spanFreeSummary)
	e.TestRaxRax()
	none = e.JzRel32()
	e.Emit(0x48, 0x0f, 0xbc, 0xc8)               // bsf rcx, rax
	e.Emit(0x48, 0x8b, 0x44, 0xcf, spanFreeBits) // mov rax, [rdi + rcx*8 + spanFreeBits]
	e.Emit(0x48, 0x0f, 0xbc, 0xc0)               // bsf rax, rax
	e.Emit(0x48, 0xc1, 0xe1, 6)                  // shl rcx, 6
	e.AddRaxRcx()
	return none
}

func emitClaimFreeSpanBlock(e *x64.Emitter) {
	emitSpanIndexAddress(e, allocateLocalRoot, allocateLocalSpanBlockSlot)
	e.MovRdiRax()
	e.MovRcxFromRbpDisp(allocateLocalSpanFreeIndex)
	e.Emit(0x48, 0x0f, 0xb3, 0x4f, spanFreeBits) // btr [rdi + spanFreeBits], rcx
	e.MovRaxRcx()
	e.ShrRaxImm8(6)
	e.Emit(0x48, 0x83, 0x7c, 0xc7, spanFreeBits, 0) // cmp qword [rdi + rax*8 + spanFreeBits], 0
	stillFree := e.JnzRel32()
	e.Emit(0x48, 0x0f, 0xb3, 0x07) // btr [rdi], rax
	e.MovRaxFromRdiDisp(spanFreeSummary)
	e.TestRaxRax()
	otherFree := e.JnzRel32()
	emitUnlinkFullSpan(e)
	patchMemoryRuntimeJump(e, stillFree, len(e.Buf))
	patchMemoryRuntimeJump(e, otherFree, len(e.Buf))
	e.Emit(0xff, 0x47, spanLiveCount) // inc dword [rdi + spanLiveCount]
}

// Both a dropping block and a block on a remote lane count as live until the
// reclaim operation succeeds. This keeps the last page resident on a retry.
func emitSpanOtherBlocksLive(e *x64.Emitter, root, table int32) int {
	emitSpanIndexAddress(e, root, table)
	e.MovRdiRax()
	e.MovEaxFromRdiDisp(spanLiveCount)
	e.CmpEaxImm32(1)
	return e.JnzRel32()
}

func emitReleaseSpanBlockIndex(e *x64.Emitter, root, table, record int32) {
	emitSpanIndexAddress(e, root, table)
	e.MovRdiRax()
	e.Emit(0xff, 0x4f, spanLiveCount) // dec dword [rdi + spanLiveCount]
	e.MovRaxFromRbpDisp(record)
	e.Emit(0x8b, 0x40, 4) // mov eax, [rax + 4] (generation)
	e.CmpEaxImm32(-1)
	retired := e.JzRel32()
	e.MovRaxFromRdiDisp(spanFreeSummary)
	e.TestRaxRax()
	linked := e.JnzRel32()
	emitLinkFreeSpan(e)
	patchMemoryRuntimeJump(e, linked, len(e.Buf))
	e.MovRcxFromRbpDisp(record)
	emitWorkerMovRdxFromRbpDisp(e, table)
	e.Emit(0x48, 0x29, 0xd1) // sub rcx, rdx
	e.Emit(0x48, 0xc1, 0xe9, linuxX64MemorySpanBlockRecordShift)
	e.Emit(0x48, 0x0f, 0xab, 0x4f, spanFreeBits) // bts [rdi + spanFreeBits], rcx
	e.MovRaxRcx()
	e.ShrRaxImm8(6)
	e.Emit(0x48, 0x0f, 0xab, 0x07) // bts [rdi], rax
	patchMemoryRuntimeJump(e, retired, len(e.Buf))
}
