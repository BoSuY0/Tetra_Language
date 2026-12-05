package x64core

import (
	"fmt"

	"tetra_language/compiler/internal/backend/x64"
	"tetra_language/compiler/internal/backend/x64abi"
	"tetra_language/compiler/internal/backend/x64obj"
	"tetra_language/compiler/internal/ir"
	"tetra_language/compiler/internal/runtimeabi"
)

// emitSurfaceTextCallV1 packages checked values for the private C provider.
// The certificate authorizes the provider call. The C boundary supplies the
// calling convention without exposing opaque values as user C types.
func emitSurfaceTextCallV1(
	e *x64.Emitter,
	abi x64abi.ABI,
	opt x64.CodegenOptions,
	fn ir.IRFunc,
	instr ir.IRInstr,
	stackDepth *int,
	callPatches *[]x64obj.CallPatch,
) (bool, error) {
	if instr.SurfaceTextIntrinsicV1 == nil &&
		instr.Name != runtimeabi.SurfaceTextPrivateCallSymbolV1 {
		return false, nil
	}
	if err := ir.ValidateSurfaceTextCallV1(instr); err != nil {
		return true, fmt.Errorf("x64 backend: Surface Text call: %w", err)
	}
	if stackDepth == nil || callPatches == nil {
		return true, fmt.Errorf("x64 backend: Surface Text call has no emission state")
	}
	if *stackDepth < instr.ArgSlots {
		return true, fmt.Errorf(
			"x64 backend: Surface Text call %q has stack underflow",
			instr.SurfaceTextIntrinsicV1.Function,
		)
	}
	if instr.ArgSlots == 0 || instr.RetSlots == 0 {
		return true, fmt.Errorf("x64 backend: Surface Text call has an empty source ABI")
	}
	if instr.PrivacyContextBaseLocal < 0 ||
		instr.PrivacyContextBaseLocal+runtimeabi.SurfacePrivacyCallContextSlotsV1 >
			fn.LocalSlots {
		return true, fmt.Errorf("x64 backend: Surface Text privacy context is out of bounds")
	}

	stackBefore := *stackDepth
	frameSlots := instr.RetSlots
	if (stackBefore+frameSlots)&1 != 0 {
		frameSlots++
	}
	frameBytes := int32(frameSlots * 8)
	e.SubRspImm32(frameBytes)

	// Source values are pushed in logical order, so the block at the previous
	// RSP is reversed. The native adapter uses that exact representation.
	cLEA(e, cRegAX, cRegSP, int(frameBytes))
	e.PushRax()
	e.MovEaxImm32(uint32(instr.ArgSlots))
	e.PushRax()
	cLEA(e, cRegAX, cRegSP, 16)
	e.PushRax()
	e.MovEaxImm32(uint32(instr.RetSlots))
	e.PushRax()
	contextOffset := -int32((instr.PrivacyContextBaseLocal + 1) * 8)
	e.LeaRaxRbpDisp(contextOffset)
	e.PushRax()
	callIdentity := uint64(instr.PrivacyTemplateOrdinal)<<32 |
		uint64(instr.SurfaceTextIntrinsicV1.CallKind)
	e.MovRaxImm64(callIdentity)
	e.PushRax()
	ptr := ir.CScalarValue("ptr", opt.EffectivePointerWidthBits()/8)
	count := ir.CScalarValue("u32", 4)
	call := ir.IRInstr{
		Kind: ir.IRCall, Name: runtimeabi.SurfaceTextProviderAdapterSymbolV1, ArgSlots: 6,
		CABI: &ir.CCallABI{Fixed: 6, Params: []ir.CValue{
			ptr, count, ptr, count, ptr, ir.CScalarValue("u64", 8),
		}},
	}
	depth := stackBefore + frameSlots + call.ArgSlots
	if err := emitCCallBoundary(
		e, abi, opt, call, &depth, callPatches, x64obj.PatchCallRel32,
	); err != nil {
		return true, err
	}

	// Replace the source arguments with the adapter's reversed result block.
	// destinationSlots is nonnegative for every closed intrinsic shape.
	destinationSlots := frameSlots + instr.ArgSlots - instr.RetSlots
	if destinationSlots < 0 {
		return true, fmt.Errorf("x64 backend: Surface Text result frame underflow")
	}
	for slot := instr.RetSlots - 1; slot >= 0; slot-- {
		e.MovRaxFromRspDisp(int32(slot * 8))
		e.MovMem64RspDispRax(int32((destinationSlots + slot) * 8))
	}
	e.AddRspImm32(int32(destinationSlots * 8))
	*stackDepth = stackBefore - instr.ArgSlots + instr.RetSlots
	return true, nil
}
