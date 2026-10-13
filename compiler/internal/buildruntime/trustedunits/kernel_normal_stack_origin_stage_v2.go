package trustedunits

import (
	"bytes"
	"fmt"

	"tetra_language/compiler/internal/backend/x64"
	"tetra_language/compiler/internal/format/tobj"
	"tetra_language/compiler/internal/runtimeabi"
)

// BuildKernelNormalStackOriginStageCandidateV2 is an unselected retained-entry
// transaction probe. Its sole argument is the authenticated entry's retained
// frame, not a caller-supplied Memory pair or generation. It consumes the
// protected Kernel generation, creates one real normal stack, and aborts it
// before any clone. It never returns a live lease or permits user main.
func BuildKernelNormalStackOriginStageCandidateV2() (*tobj.Object, error) {
	profile, err := tobj.NewObjectRequirementProfileV1(
		"linux-x64",
		tobj.ObjectRequirementKernelMemrtV1,
	)
	if err != nil {
		return nil, err
	}
	e := &x64.Emitter{}
	object := &tobj.Object{
		Target: "linux-x64", Module: "__kernel_normal_stack_origin_stage_candidate_v2",
		CompilerVersion:    "tetra-kernel-normal-stack-origin-stage-candidate-v2",
		RequirementProfile: &profile,
		Symbols: []tobj.Symbol{{
			Name:    runtimeabi.KernelNormalStackOriginStageSymbolV2,
			Section: tobj.SymbolSectionCodeV1, HasSignature: true, ParamSlots: 1, ReturnSlots: 1,
		}},
	}
	e.PushRbp()
	e.MovRbpRsp()
	e.SubRspImm32(48)
	e.MovMem64RbpDispRdi(-8) // retained frame
	e.TestRdiRdi()
	badFrame := []int{e.JzRel32()}
	e.Emit(0x48, 0xf7, 0xc7, 0x3f, 0, 0, 0) // test rdi,63
	badFrame = append(badFrame, e.JnzRel32())
	// The frame carries Memory init's actual root pair. Neither source field
	// can be substituted by the caller of the private Memory service.
	e.MovRaxFromRdiDisp(0)
	e.MovRdxImm64(runtimeabi.MemoryProcessRootDomainHandleV2)
	e.CmpRaxRdx()
	badFrame = append(badFrame, e.JnzRel32())
	e.MovMem64RbpDispRax(-16)
	e.MovRdiFromRbpDisp(-8)
	e.MovRaxFromRdiDisp(8)
	e.MovRdxImm64(runtimeabi.MemoryProcessRootAllocatorAuthorityV1)
	e.CmpRaxRdx()
	badFrame = append(badFrame, e.JnzRel32())
	e.MovMem64RbpDispRax(-24)
	// The retained frame's RuntimeGlobal is established before worker attach.
	// The Memory service independently authenticates active main FS and root.
	e.MovRdiFromRbpDisp(-8)
	e.MovRaxFromRdiDisp(568)
	e.TestRaxRax()
	badFrame = append(badFrame, e.JzRel32())
	e.Emit(0x4d, 0x85, 0xff) // test r15,r15: attached main WorkerLocal
	badFrame = append(badFrame, e.JzRel32())
	appendKernelNormalOriginCallV2(
		e,
		&object.Relocs,
		runtimeabi.KernelNormalStackOriginGenerationSymbolV2,
	)
	e.TestEaxEax()
	genFailed := e.JnzRel32()
	e.TestRdxRdx()
	badGeneration := e.JzRel32()
	e.MovMem64RbpDispRdx(-32)
	e.MovRdiFromRbpDisp(-16)
	appendKernelNormalStageLoadRBPV1(e, 0xb5, -24) // rsi: authority
	appendKernelNormalStageLoadRBPV1(e, 0x95, -32) // rdx: generation
	appendKernelNormalOriginCallV2(
		e,
		&object.Relocs,
		runtimeabi.KernelNormalStackCandidateStageCreateSymbolV1,
	)
	e.TestEaxEax()
	createFailed := e.JnzRel32()
	e.TestRdxRdx()
	noOutput := e.JzRel32()
	e.Emit(0x48, 0x8b, 0x7a, 0x30) // mov rdi,[rdx+48]: private lease token
	e.TestRdiRdi()
	noToken := e.JzRel32()
	appendKernelNormalOriginCallV2(
		e,
		&object.Relocs,
		runtimeabi.KernelNormalStackCandidateStageAbortSymbolV1,
	)
	e.TestEaxEax()
	abortFailed := e.JnzRel32()
	e.XorEaxEax()
	e.Leave()
	e.Ret()
	badAt := len(e.Buf)
	e.MovEaxImm32(uint32(runtimeabi.MemoryRuntimeV2StatusStaleHandle))
	e.Leave()
	e.Ret()
	fatalAt := len(e.Buf)
	e.Emit(0x0f, 0x0b) // a live lease after an unpaired abort is fatal
	for _, at := range badFrame {
		if err := x64.PatchRel32(e.Buf, at, badAt); err != nil {
			return nil, err
		}
	}
	for _, at := range []int{genFailed, createFailed} {
		if err := x64.PatchRel32(e.Buf, at, len(e.Buf)); err != nil {
			return nil, err
		}
	}
	// The prior two failure branches return their original status.
	e.Leave()
	e.Ret()
	for _, at := range []int{badGeneration, noOutput, noToken, abortFailed} {
		if err := x64.PatchRel32(e.Buf, at, fatalAt); err != nil {
			return nil, err
		}
	}
	object.Code = e.Buf
	if _, err := tobj.MarshalObject(object); err != nil {
		return nil, fmt.Errorf("normal-stack origin stage candidate: %w", err)
	}
	return object, nil
}

func appendKernelNormalOriginCallV2(e *x64.Emitter, relocs *[]tobj.Reloc, target string) {
	at := e.CallRel32()
	*relocs = append(*relocs, tobj.Reloc{Kind: tobj.RelocCallRel32, At: uint32(at), Name: target})
}

func ValidateKernelNormalStackOriginStageCandidateV2(candidate *tobj.Object) error {
	if candidate == nil {
		return fmt.Errorf("normal-stack origin stage is absent")
	}
	want, err := BuildKernelNormalStackOriginStageCandidateV2()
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
		return fmt.Errorf("normal-stack origin stage differs from closed constructor")
	}
	return nil
}
