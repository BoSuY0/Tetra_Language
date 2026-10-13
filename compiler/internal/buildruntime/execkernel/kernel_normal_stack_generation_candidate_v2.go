package execkernel

import (
	"bytes"
	"encoding/binary"
	"fmt"

	"tetra_language/compiler/internal/backend/x64"
	"tetra_language/compiler/internal/format/tobj"
	"tetra_language/compiler/internal/runtimeabi"
)

// BuildKernelNormalStackGenerationCandidateV2 owns a one-use, full-width
// generation row. It accepts no caller generation and requires the real Kernel
// RuntimeGlobal to be READY. This separate object is not in the selected
// Kernel provider or a generated trust identity.
func BuildKernelNormalStackGenerationCandidateV2() (*tobj.Object, error) {
	profile, err := tobj.NewObjectRequirementProfileV1(
		"linux-x64",
		tobj.ObjectRequirementKernelMemrtV1,
	)
	if err != nil {
		return nil, err
	}
	data := make([]byte, runtimeabi.KernelNormalStackOriginGenerationBytesV2)
	binary.LittleEndian.PutUint64(data[8:16], runtimeabi.KernelNormalStackOriginGenerationSeedV2)
	e := &x64.Emitter{}
	object := &tobj.Object{
		Target: "linux-x64", Module: "__kernel_normal_stack_generation_candidate_v2",
		CompilerVersion:    "tetra-kernel-normal-stack-generation-candidate-v2",
		RequirementProfile: &profile, Data: data,
		Symbols: []tobj.Symbol{
			{Name: runtimeabi.KernelNormalStackOriginGenerationSymbolV2,
				Section: tobj.SymbolSectionCodeV1, HasSignature: true, ParamSlots: 0, ReturnSlots: 2},
			{Name: runtimeabi.KernelNormalStackOriginGenerationDataV2,
				Section: tobj.SymbolSectionDataV1},
		},
	}
	// The Kernel's own RuntimeGlobal READY state is a necessary precondition.
	e.Emit(0x4c, 0x8d, 0x15, 0, 0, 0, 0) // lea r10,[rip+Kernel RuntimeGlobal]
	object.Relocs = append(object.Relocs, tobj.Reloc{
		Kind: tobj.RelocDataDisp32, At: uint32(len(e.Buf) - 4),
		Name: executionKernelRuntimeGlobalSymbolV1,
	})
	e.Emit(0x41, 0x83, 0x3a, 0x02) // cmp dword [r10],READY
	notReady := e.JnzRel32()
	e.Emit(0x4c, 0x8d, 0x15, 0, 0, 0, 0) // lea r10,[rip+own Data]
	object.Relocs = append(object.Relocs, tobj.Reloc{
		Kind: tobj.RelocDataDisp32, At: uint32(len(e.Buf) - 4),
	})
	// No altered high state word or dirty tail can be converted into success.
	e.Emit(0x49, 0x8b, 0x02) // mov rax,[r10]
	e.TestRaxRax()
	used := e.JnzRel32()
	e.Emit(0x49, 0x8b, 0x42, 0x08) // mov rax,[r10+8]
	e.MovRdxImm64(runtimeabi.KernelNormalStackOriginGenerationSeedV2)
	e.CmpRaxRdx()
	corrupt := []int{e.JnzRel32()}
	for offset := byte(16); offset < runtimeabi.KernelNormalStackOriginGenerationBytesV2; offset += 8 {
		e.Emit(0x49, 0x8b, 0x42, offset)
		e.TestRaxRax()
		corrupt = append(corrupt, e.JnzRel32())
	}
	e.XorEaxEax()
	e.MovEcxImm32(1)
	e.Emit(0xf0, 0x49, 0x0f, 0xb1, 0x0a) // lock cmpxchg qword [r10],rcx
	contended := e.JnzRel32()
	e.MovRdxImm64(runtimeabi.KernelNormalStackOriginGenerationSeedV2 + 1)
	e.Emit(0x49, 0x89, 0x52, 0x08) // store full 64-bit generation
	e.MovEaxImm32(2)
	e.Emit(0x49, 0x87, 0x02) // xchg qword [r10],rax: publish CLAIMED
	e.CmpEaxImm32(1)
	badPublish := e.JnzRel32()
	e.XorEaxEax()
	e.Ret()
	failureAt := len(e.Buf)
	e.MovEaxImm32(uint32(runtimeabi.ExecStatusInvalidStateV1))
	e.XorEdxEdx()
	e.Ret()
	corruptAt := len(e.Buf)
	e.Emit(0x0f, 0x0b) // protected-state corruption is process-fatal
	for _, at := range []int{notReady, used, contended} {
		if err := x64.PatchRel32(e.Buf, at, failureAt); err != nil {
			return nil, err
		}
	}
	for _, at := range append(corrupt, badPublish) {
		if err := x64.PatchRel32(e.Buf, at, corruptAt); err != nil {
			return nil, err
		}
	}
	object.Code = e.Buf
	if _, err := tobj.MarshalObject(object); err != nil {
		return nil, fmt.Errorf("normal-stack generation candidate: %w", err)
	}
	return object, nil
}

func ValidateKernelNormalStackGenerationCandidateV2(candidate *tobj.Object) error {
	if candidate == nil {
		return fmt.Errorf("normal-stack generation candidate is absent")
	}
	want, err := BuildKernelNormalStackGenerationCandidateV2()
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
		return fmt.Errorf("normal-stack generation candidate differs from closed constructor")
	}
	return nil
}
