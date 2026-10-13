package execkernel

import (
	"bytes"
	"fmt"

	"tetra_language/compiler/internal/backend/x64"
	"tetra_language/compiler/internal/format/tobj"
	"tetra_language/compiler/internal/runtimeabi"
)

// This private, unselected object reserves only the mandatory reactor row.
// The fixed KernelStackResourceV1 maxima still govern all future stack rows.
// This object does not create a reactor thread or publish Kernel READY.
func BuildKernelNormalStackGovernorCandidateV1() (*tobj.Object, error) {
	if runtimeabi.KernelNormalStackCandidateReactorRowV1 != 64 ||
		runtimeabi.KernelNormalStackCandidateUsableBytesV1 != 262144 ||
		runtimeabi.KernelNormalStackCandidateGuardBytesV1 != 8192 ||
		runtimeabi.KernelNormalStackCandidateGovernorBytesV1 != 64 {
		return nil, fmt.Errorf("kernel normal-stack governor geometry changed")
	}
	profile, err := tobj.NewObjectRequirementProfileV1(
		"linux-x64",
		tobj.ObjectRequirementKernelMemrtV1,
	)
	if err != nil {
		return nil, err
	}
	e := &x64.Emitter{}
	obj := &tobj.Object{
		Target: "linux-x64", Module: "__kernel_normal_stack_governor_candidate_v1",
		CompilerVersion:    "tetra-kernel-normal-stack-governor-candidate-v1",
		RequirementProfile: &profile,
		Data:               make([]byte, runtimeabi.KernelNormalStackCandidateGovernorBytesV1),
	}
	obj.Symbols = append(obj.Symbols, tobj.Symbol{
		Name:    runtimeabi.KernelNormalStackCandidateGovernorReserveSymbolV1,
		Section: tobj.SymbolSectionCodeV1, HasSignature: true, ParamSlots: 2, ReturnSlots: 1,
	})
	// reserve(row_index, activation_generation): 0 on success. The row is
	// fixed, so no caller can add a second class or exceed the closed cap.
	e.Emit(0x48, 0x83, 0xff, byte(runtimeabi.KernelNormalStackCandidateReactorRowV1)) // cmp rdi,64
	badRow := e.JnzRel32()
	e.Emit(0x48, 0x85, 0xf6) // test rsi,rsi
	badGeneration := e.JzRel32()
	appendKernelNormalGovernorLEAV1(e, &obj.Relocs)
	e.XorEaxEax()
	e.MovEcxImm32(1)
	e.Emit(0xf0, 0x49, 0x0f, 0xb1, 0x0a) // lock cmpxchg qword [r10],rcx: EMPTY -> RESERVING
	busy := e.JnzRel32()
	var dirtyReservation []int
	for offset := byte(8); offset < byte(
		runtimeabi.KernelNormalStackCandidateGovernorBytesV1,
	); offset += 8 {
		e.Emit(0x49, 0x8b, 0x42, offset) // mov rax,[r10+offset]
		e.TestRaxRax()
		dirtyReservation = append(dirtyReservation, e.JnzRel32())
	}
	e.Emit(0x49, 0x89, 0x72, 0x08) // mov [r10+8],rsi: full activation generation
	e.MovRaxImm64(runtimeabi.KernelNormalStackCandidateUsableBytesV1)
	e.Emit(0x49, 0x89, 0x42, 0x10) // mov [r10+16],rax: normal charge
	e.MovRaxImm64(runtimeabi.KernelNormalStackCandidateGuardBytesV1)
	e.Emit(0x49, 0x89, 0x42, 0x18) // mov [r10+24],rax: guard charge
	e.Emit(0x49, 0x89, 0x72, 0x20) // mov [r10+32],rsi: one-shot token lookup
	e.MovEaxImm32(2)
	e.Emit(0x49, 0x87, 0x02) // xchg qword [r10],rax: publish LIVE
	e.CmpEaxImm32(1)
	corrupt := e.JnzRel32()
	e.XorEaxEax()
	e.Ret()
	reserveFailure := len(e.Buf)
	e.MovEaxImm32(1)
	e.Ret()
	reserveTrap := len(e.Buf)
	e.Emit(0x0f, 0x0b)
	for _, at := range []int{badRow, badGeneration, busy} {
		if err := x64.PatchRel32(e.Buf, at, reserveFailure); err != nil {
			return nil, err
		}
	}
	for _, at := range append(dirtyReservation, corrupt) {
		if err := x64.PatchRel32(e.Buf, at, reserveTrap); err != nil {
			return nil, err
		}
	}

	obj.Symbols = append(obj.Symbols, tobj.Symbol{
		Name:    runtimeabi.KernelNormalStackCandidateGovernorReleaseSymbolV1,
		Section: tobj.SymbolSectionCodeV1, Offset: uint32(len(e.Buf)),
		HasSignature: true, ParamSlots: 1, ReturnSlots: 1,
	})
	// release(full generation/token) is valid once, after the Memory VMA
	// service has performed its one successful munmap and charge debit.
	e.Emit(0x48, 0x85, 0xff) // test rdi,rdi
	zeroToken := e.JzRel32()
	appendKernelNormalGovernorLEAV1(e, &obj.Relocs)
	e.Emit(0x49, 0x8b, 0x02) // mov rax,[r10+0]: full state word
	e.CmpRaxImm32(2)
	wrongFullState := e.JnzRel32()
	e.Emit(0x49, 0x8b, 0x42, 0x08) // mov rax,[r10+8]
	e.Emit(0x48, 0x39, 0xf8)       // cmp rax,rdi
	wrongGeneration := e.JnzRel32()
	e.Emit(0x49, 0x8b, 0x42, 0x20) // mov rax,[r10+32]
	e.Emit(0x48, 0x39, 0xf8)       // cmp rax,rdi
	wrongToken := e.JnzRel32()
	e.MovEaxImm32(2)
	e.MovEcxImm32(3)
	e.Emit(0xf0, 0x49, 0x0f, 0xb1, 0x0a) // lock cmpxchg qword [r10],rcx: LIVE -> RELEASING
	wrongState := e.JnzRel32()
	var dirtyRelease []int
	for _, charge := range []struct {
		offset byte
		value  uint64
	}{
		{16, runtimeabi.KernelNormalStackCandidateUsableBytesV1},
		{24, runtimeabi.KernelNormalStackCandidateGuardBytesV1},
	} {
		e.Emit(0x49, 0x8b, 0x42, charge.offset)
		e.MovRdxImm64(charge.value)
		e.CmpRaxRdx()
		dirtyRelease = append(dirtyRelease, e.JnzRel32())
	}
	for offset := byte(40); offset < byte(
		runtimeabi.KernelNormalStackCandidateGovernorBytesV1,
	); offset += 8 {
		e.Emit(0x49, 0x8b, 0x42, offset)
		e.TestRaxRax()
		dirtyRelease = append(dirtyRelease, e.JnzRel32())
	}
	e.Emit(0x49, 0xc7, 0x42, 0x10, 0, 0, 0, 0) // clear normal charge
	e.Emit(0x49, 0xc7, 0x42, 0x18, 0, 0, 0, 0) // clear guard charge
	e.MovEaxImm32(4)
	e.Emit(0x49, 0x87, 0x02) // xchg qword [r10],rax: retired, no reuse
	e.CmpEaxImm32(3)
	badRelease := e.JnzRel32()
	e.XorEaxEax()
	e.Ret()
	releaseFailure := len(e.Buf)
	e.MovEaxImm32(1)
	e.Ret()
	releaseTrap := len(e.Buf)
	e.Emit(0x0f, 0x0b)
	for _, at := range []int{zeroToken, wrongFullState, wrongGeneration, wrongToken, wrongState} {
		if err := x64.PatchRel32(e.Buf, at, releaseFailure); err != nil {
			return nil, err
		}
	}
	for _, at := range append(dirtyRelease, badRelease) {
		if err := x64.PatchRel32(e.Buf, at, releaseTrap); err != nil {
			return nil, err
		}
	}
	obj.Code = e.Buf
	if _, err := tobj.MarshalObject(obj); err != nil {
		return nil, fmt.Errorf("kernel normal-stack governor object: %w", err)
	}
	return obj, nil
}

func appendKernelNormalGovernorLEAV1(e *x64.Emitter, relocs *[]tobj.Reloc) {
	e.Emit(0x4c, 0x8d, 0x15, 0, 0, 0, 0) // lea r10,[rip+own Data]
	*relocs = append(*relocs, tobj.Reloc{Kind: tobj.RelocDataDisp32, At: uint32(len(e.Buf) - 4)})
}

func ValidateKernelNormalStackGovernorCandidateV1(candidate *tobj.Object) error {
	if candidate == nil {
		return fmt.Errorf("kernel normal-stack governor object is absent")
	}
	want, err := BuildKernelNormalStackGovernorCandidateV1()
	if err != nil {
		return err
	}
	wantWire, err := tobj.MarshalObject(want)
	if err != nil {
		return err
	}
	gotWire, err := tobj.MarshalObject(candidate)
	if err != nil {
		return err
	}
	if !bytes.Equal(gotWire, wantWire) {
		return fmt.Errorf("kernel normal-stack governor object differs from closed constructor")
	}
	return nil
}
