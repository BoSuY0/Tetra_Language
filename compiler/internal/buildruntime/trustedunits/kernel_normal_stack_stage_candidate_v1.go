package trustedunits

import (
	"bytes"
	"encoding/binary"
	"fmt"

	"tetra_language/compiler/internal/backend/x64"
	"tetra_language/compiler/internal/format/tobj"
	"tetra_language/compiler/internal/runtimeabi"
)

// BuildKernelNormalStackStageCandidateV1 supplies a closed call order for one
// reactor normal stack. It is not selected by the current trusted plan. The
// caller's process pair becomes authoritative only when a future linker binds
// this exact entry call to the coordinator's retained init result.
func BuildKernelNormalStackStageCandidateV1() (*tobj.Object, error) {
	profile, err := tobj.NewObjectRequirementProfileV1(
		"linux-x64",
		tobj.ObjectRequirementKernelMemrtV1,
	)
	if err != nil {
		return nil, err
	}
	e := &x64.Emitter{}
	obj := &tobj.Object{
		Target: "linux-x64", Module: "__kernel_normal_stack_stage_candidate_v1",
		CompilerVersion:    "tetra-kernel-normal-stack-stage-candidate-v1",
		RequirementProfile: &profile,
	}
	obj.Symbols = append(obj.Symbols, tobj.Symbol{
		Name:    runtimeabi.KernelNormalStackCandidateStageCreateSymbolV1,
		Section: tobj.SymbolSectionCodeV1, HasSignature: true, ParamSlots: 3, ReturnSlots: 2,
	})
	// create(process_domain, process_authority, full_activation_generation)
	// returns status in RAX and, only on OK, the private output address in RDX.
	e.PushRbp()
	e.MovRbpRsp()
	e.SubRspImm32(48)
	e.MovMem64RbpDispRdi(-8)
	e.MovMem64RbpDispRsi(-16)
	e.MovMem64RbpDispRdx(-24)
	e.MovEdiImm32(uint32(runtimeabi.KernelNormalStackCandidateReactorRowV1))
	appendKernelNormalStageLoadRBPV1(e, 0xb5, -24) // rsi
	appendKernelNormalStageCallV1(
		e,
		&obj.Relocs,
		runtimeabi.KernelNormalStackCandidateGovernorReserveSymbolV1,
	)
	e.TestEaxEax()
	reserved := e.JzRel32()
	e.MovEaxImm32(15) // Memory BUSY: no Kernel reservation was acquired
	e.XorEdxEdx()
	e.Leave()
	e.Ret()
	if err := x64.PatchRel32(e.Buf, reserved, len(e.Buf)); err != nil {
		return nil, err
	}
	e.MovRdiFromRbpDisp(-8)
	appendKernelNormalStageLoadRBPV1(e, 0xb5, -16) // rsi
	e.MovEdxImm32(uint32(runtimeabi.KernelNormalStackCandidateReactorRowV1))
	appendKernelNormalStageLoadRBPV1(e, 0x8d, -24)     // rcx
	appendKernelNormalStageOutputLEAV1(e, &obj.Relocs) // r8 = fixed private out64
	appendKernelNormalStageCallV1(e, &obj.Relocs, runtimeabi.KernelNormalStackCandidateCreateSymbolV1)
	e.TestEaxEax()
	created := e.JzRel32()
	e.MovMem64RbpDispRax(-32)
	e.MovRdiFromRbpDisp(-24)
	appendKernelNormalStageCallV1(
		e,
		&obj.Relocs,
		runtimeabi.KernelNormalStackCandidateGovernorReleaseSymbolV1,
	)
	e.TestEaxEax()
	rollback := e.JzRel32()
	e.Emit(0x0f, 0x0b) // impossible partial rollback is process-fatal
	if err := x64.PatchRel32(e.Buf, rollback, len(e.Buf)); err != nil {
		return nil, err
	}
	e.MovRaxFromRbpDisp(-32)
	e.XorEdxEdx()
	e.Leave()
	e.Ret()
	if err := x64.PatchRel32(e.Buf, created, len(e.Buf)); err != nil {
		return nil, err
	}
	appendKernelNormalStageOutputRDXV1(e, &obj.Relocs)
	e.XorEaxEax()
	e.Leave()
	e.Ret()

	obj.Symbols = append(obj.Symbols, tobj.Symbol{
		Name:    runtimeabi.KernelNormalStackCandidateStageAbortSymbolV1,
		Section: tobj.SymbolSectionCodeV1, Offset: uint32(len(e.Buf)),
		HasSignature: true, ParamSlots: 1, ReturnSlots: 1,
	})
	// abort(token) is pre-clone only. Memory unmaps and debits first; only its
	// OK result permits release of the fixed Kernel governor reservation.
	e.PushRbp()
	e.MovRbpRsp()
	e.SubRspImm32(16)
	e.MovMem64RbpDispRdi(-8)
	appendKernelNormalStageCallV1(e, &obj.Relocs, runtimeabi.KernelNormalStackCandidateAbortSymbolV1)
	e.TestEaxEax()
	aborted := e.JzRel32()
	e.Leave()
	e.Ret()
	if err := x64.PatchRel32(e.Buf, aborted, len(e.Buf)); err != nil {
		return nil, err
	}
	e.MovRdiFromRbpDisp(-8)
	appendKernelNormalStageCallV1(
		e,
		&obj.Relocs,
		runtimeabi.KernelNormalStackCandidateGovernorReleaseSymbolV1,
	)
	e.TestEaxEax()
	released := e.JzRel32()
	e.Emit(0x0f, 0x0b) // Memory already debited; governor mismatch is fatal
	if err := x64.PatchRel32(e.Buf, released, len(e.Buf)); err != nil {
		return nil, err
	}
	e.XorEaxEax()
	e.Leave()
	e.Ret()
	obj.Code = e.Buf
	if _, err := tobj.MarshalObject(obj); err != nil {
		return nil, fmt.Errorf("kernel normal-stack stage candidate: %w", err)
	}
	return obj, nil
}

func appendKernelNormalStageCallV1(e *x64.Emitter, relocs *[]tobj.Reloc, name string) {
	at := e.CallRel32()
	*relocs = append(*relocs, tobj.Reloc{Kind: tobj.RelocCallRel32, At: uint32(at), Name: name})
}

func appendKernelNormalStageLoadRBPV1(e *x64.Emitter, modRM byte, disp int32) {
	e.Emit(0x48, 0x8b, modRM)
	var encoded [4]byte
	binary.LittleEndian.PutUint32(encoded[:], uint32(disp))
	e.Emit(encoded[:]...)
}

func appendKernelNormalStageOutputLEAV1(e *x64.Emitter, relocs *[]tobj.Reloc) {
	e.Emit(0x4c, 0x8d, 0x05, 0, 0, 0, 0) // lea r8,[rip+private output]
	*relocs = append(*relocs, tobj.Reloc{Kind: tobj.RelocDataDisp32,
		At: uint32(len(e.Buf) - 4), Name: runtimeabi.KernelNormalStackCandidateOutputSymbolV1})
}

func appendKernelNormalStageOutputRDXV1(e *x64.Emitter, relocs *[]tobj.Reloc) {
	e.Emit(0x48, 0x8d, 0x15, 0, 0, 0, 0) // lea rdx,[rip+private output]
	*relocs = append(*relocs, tobj.Reloc{Kind: tobj.RelocDataDisp32,
		At: uint32(len(e.Buf) - 4), Name: runtimeabi.KernelNormalStackCandidateOutputSymbolV1})
}

func ValidateKernelNormalStackStageCandidateV1(candidate *tobj.Object) error {
	if candidate == nil {
		return fmt.Errorf("kernel normal-stack stage is absent")
	}
	want, err := BuildKernelNormalStackStageCandidateV1()
	if err != nil {
		return err
	}
	gotWire, err := tobj.MarshalObject(candidate)
	if err != nil {
		return err
	}
	wantWire, err := tobj.MarshalObject(want)
	if err != nil {
		return err
	}
	if !bytes.Equal(gotWire, wantWire) {
		return fmt.Errorf("kernel normal-stack stage differs from closed constructor")
	}
	return nil
}
