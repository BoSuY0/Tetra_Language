package x64core

import (
	"fmt"

	"tetra_language/compiler/internal/backend/x64"
	"tetra_language/compiler/internal/backend/x64obj"
	"tetra_language/compiler/internal/ir"
	"tetra_language/compiler/internal/runtimeabi"
)

// emitSurfaceTextCallV1 adapts the language stack to the closed native
// Surface Text adapter. The adapter receives source arguments and writes the
// complete flattened source result into a caller-owned qword block. It is the
// only native path allowed for a certified Surface Text intrinsic.
func emitSurfaceTextCallV1(
	e *x64.Emitter,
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
	e.LeaRdiRspDisp(frameBytes)
	e.MovEsiImm32(uint32(instr.ArgSlots))
	e.LeaRdxRspDisp(0)
	e.MovEcxImm32(uint32(instr.RetSlots))
	contextOffset := -int32((instr.PrivacyContextBaseLocal + 1) * 8)
	e.LeaR8RbpDisp(contextOffset)
	callIdentity := uint64(instr.PrivacyTemplateOrdinal)<<32 |
		uint64(instr.SurfaceTextIntrinsicV1.CallKind)
	e.MovR9Imm64(callIdentity)
	at := e.CallRel32()
	*callPatches = append(*callPatches, x64obj.CallPatch{
		At:   at,
		Name: runtimeabi.SurfaceTextProviderAdapterSymbolV1,
	})

	// Replace the source arguments with the adapter's reversed result block.
	// destinationSlots is nonnegative for every closed intrinsic shape.
	destinationSlots := frameSlots + instr.ArgSlots - instr.RetSlots
	if destinationSlots < 0 {
		return true, fmt.Errorf("x64 backend: Surface Text result frame underflow")
	}
	for slot := 0; slot < instr.RetSlots; slot++ {
		e.MovRaxFromRspDisp(int32(slot * 8))
		e.MovMem64RspDispRax(int32((destinationSlots + slot) * 8))
	}
	e.AddRspImm32(int32(destinationSlots * 8))
	*stackDepth = stackBefore - instr.ArgSlots + instr.RetSlots
	return true, nil
}
