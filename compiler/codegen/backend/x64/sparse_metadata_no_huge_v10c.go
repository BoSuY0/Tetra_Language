package x64

// SparseMetadataNoHugePagesV10c consumes mmap's result in rax and its exact
// length in rsi. It leaves either that address or a negative errno in rax.
// Call only for provider metadata, before any write or pointer publication.
// The original mmap error is untouched. rdi, rdx, r8, rcx and r11 are scratch.
func (e *Emitter) SparseMetadataNoHugePagesV10c() {
	e.TestRaxRax()
	mapFailed := e.JlRel32()
	e.MovRdiRax()
	e.MovEdxImm32(15) // MADV_NOHUGEPAGE
	e.MovEaxImm32(28) // SYS_madvise
	e.Syscall()
	e.TestRaxRax()
	advised := e.JzRel32()
	negative := e.JlRel32()
	e.Emit(0x0f, 0x0b) // a successful advice returns exactly zero
	patchSparseMetadataJumpV10c(e, negative)
	e.MovR8Rax()      // preserve the advice errno across cleanup
	e.MovEaxImm32(11) // SYS_munmap, same address and length
	e.Syscall()
	e.TestRaxRax()
	unmapped := e.JzRel32()
	e.Emit(0x0f, 0x0b) // fatal: an unpublished mapping must not be forgotten
	patchSparseMetadataJumpV10c(e, unmapped)
	e.Emit(0x4c, 0x89, 0xc0) // mov rax,r8: original negative advice errno
	failed := e.JmpRel32()
	patchSparseMetadataJumpV10c(e, advised)
	e.MovRaxRdi()
	patchSparseMetadataJumpV10c(e, mapFailed)
	patchSparseMetadataJumpV10c(e, failed)
}

func patchSparseMetadataJumpV10c(e *Emitter, at int) {
	if err := PatchRel32(e.Buf, at, len(e.Buf)); err != nil {
		panic(err)
	}
}
