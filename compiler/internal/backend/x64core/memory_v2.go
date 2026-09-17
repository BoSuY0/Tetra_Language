package x64core

import (
	"fmt"

	"tetra_language/compiler/internal/backend/x64"
	"tetra_language/compiler/internal/backend/x64abi"
	"tetra_language/compiler/internal/backend/x64obj"
	"tetra_language/compiler/internal/ir"
	"tetra_language/compiler/internal/runtimeabi"
)

const memoryV2AllocationTrapExitCode int32 = 2

func emitMemoryV2MakeSlice(
	e *x64.Emitter,
	instr ir.IRInstr,
	stackDepth *int,
	abi x64abi.ABI,
	callPatches *[]x64obj.CallPatch,
	importPatches *[]x64obj.ImportPatch,
	usesInheritedBindingV3 bool,
) error {
	if stackDepth == nil || callPatches == nil {
		return fmt.Errorf("x64 backend: missing memory v2 make-slice state")
	}
	if *stackDepth < 1 {
		return fmt.Errorf("x64 backend: stack underflow in memory v2 make_slice")
	}
	if err := validateAnnotatedAllocationRelease(instr, "produce"); err != nil {
		return err
	}
	baseDepth := *stackDepth - 1
	e.PopRax()
	e.TestRaxRax()
	negativeAt := e.JlRel32()
	emptyAt := e.JzRel32()
	overflowAt := -1
	maxElements := int32(1<<31 - 1)
	switch instr.Kind {
	case ir.IRMakeSliceU16:
		maxElements /= 2
	case ir.IRMakeSliceI32:
		maxElements /= 4
	case ir.IRMakeSliceU8:
	default:
		return fmt.Errorf("x64 backend: unsupported memory v2 slice kind")
	}
	if maxElements != int32(1<<31-1) {
		e.CmpRaxImm32(maxElements)
		overflowAt = e.JgRel32()
	}
	e.PushRax()
	*stackDepth = baseDepth + 1
	if err := emitMemoryV2Binding(
		e, stackDepth, abi, callPatches, usesInheritedBindingV3,
	); err != nil {
		return err
	}
	e.MovRaxFromRspDisp(0)
	if instr.Kind == ir.IRMakeSliceU16 {
		e.ShlRaxImm8(1)
	} else if instr.Kind == ir.IRMakeSliceI32 {
		e.ShlRaxImm8(2)
	}
	e.MovRdiRax()
	e.MovEsiImm32(16)
	const outBytes int32 = runtimeabi.MemoryAllocationRecordV2Size
	needAlign := (baseDepth+1+int(outBytes/8))%2 != 0
	alignBytes := int32(0)
	e.SubRspImm32(outBytes)
	if needAlign {
		e.SubRspImm32(8)
		alignBytes = 8
	}
	e.LeaR8RspDisp(alignBytes)
	callAt := e.CallRel32()
	*callPatches = append(*callPatches, x64obj.CallPatch{
		At:   callAt,
		Name: runtimeabi.MemoryRuntimeAllocateV2Symbol,
	})
	e.TestRaxRax()
	statusOKAt := e.JzRel32()
	if err := abi.EmitExit(
		e,
		memoryV2AllocationTrapExitCode,
		baseDepth+1,
		importPatches,
	); err != nil {
		return err
	}
	if err := x64.PatchRel32(e.Buf, statusOKAt, len(e.Buf)); err != nil {
		return err
	}
	e.MovRaxFromRspDisp(alignBytes)
	e.MovRdxFromRspDisp(alignBytes + 8)
	e.MovMem64RbpDispRdx(-int32((instr.OwnerTokenLocal + 1) * 8))
	e.AddRspImm32(outBytes + alignBytes)
	e.PopRcx()
	e.PushRax()
	e.PushRcx()
	doneAt := e.JmpRel32()

	failOff := len(e.Buf)
	if err := abi.EmitExit(
		e,
		memoryV2AllocationTrapExitCode,
		baseDepth,
		importPatches,
	); err != nil {
		return err
	}
	emptyOff := len(e.Buf)
	e.MovMem64RbpDispImm(-int32((instr.OwnerTokenLocal+1)*8), 0)
	e.PushRax()
	e.PushRax()
	doneOff := len(e.Buf)
	if err := x64.PatchRel32(e.Buf, negativeAt, failOff); err != nil {
		return err
	}
	if overflowAt >= 0 {
		if err := x64.PatchRel32(e.Buf, overflowAt, failOff); err != nil {
			return err
		}
	}
	if err := x64.PatchRel32(e.Buf, emptyAt, emptyOff); err != nil {
		return err
	}
	if err := x64.PatchRel32(e.Buf, doneAt, doneOff); err != nil {
		return err
	}
	*stackDepth = baseDepth + 2
	return nil
}

func emitMemoryV2Drop(
	e *x64.Emitter,
	instr ir.IRInstr,
	stackDepth *int,
	abi x64abi.ABI,
	callPatches *[]x64obj.CallPatch,
	importPatches *[]x64obj.ImportPatch,
	finish bool,
	usesInheritedBindingV3 bool,
) error {
	if stackDepth == nil || callPatches == nil {
		return fmt.Errorf("x64 backend: missing memory v2 drop state")
	}
	if *stackDepth < 1 {
		return fmt.Errorf("x64 backend: stack underflow in memory v2 drop")
	}
	if err := validateAnnotatedAllocationRelease(instr, "drop"); err != nil {
		return err
	}
	if err := emitMemoryV2Binding(
		e, stackDepth, abi, callPatches, usesInheritedBindingV3,
	); err != nil {
		return err
	}
	e.MovRaxFromRspDisp(0)
	e.MovRdiRax()
	e.MovRaxFromRbpDisp(-int32((instr.OwnerTokenLocal + 1) * 8))
	e.MovRsiRax()
	needAlign := *stackDepth%2 != 0
	if needAlign {
		e.SubRspImm32(8)
	}
	symbol := runtimeabi.MemoryRuntimeDropBeginV2Symbol
	if finish {
		symbol = runtimeabi.MemoryRuntimeDropFinishV2Symbol
	}
	callAt := e.CallRel32()
	*callPatches = append(*callPatches, x64obj.CallPatch{At: callAt, Name: symbol})
	if needAlign {
		e.AddRspImm32(8)
	}
	e.TestRaxRax()
	statusOKAt := e.JzRel32()
	if err := abi.EmitExit(
		e,
		memoryV2AllocationTrapExitCode,
		*stackDepth,
		importPatches,
	); err != nil {
		return err
	}
	if err := x64.PatchRel32(e.Buf, statusOKAt, len(e.Buf)); err != nil {
		return err
	}
	if finish {
		e.PopRax()
		*stackDepth--
	}
	return nil
}

// emitMemoryV2Binding places the provider binding in rdx and rcx. V2 loads it
// from the object-private accessor. A marked V3 IR function already received
// it in hidden locals zero and one, so it must not consult that accessor.
func emitMemoryV2Binding(
	e *x64.Emitter,
	stackDepth *int,
	abi x64abi.ABI,
	callPatches *[]x64obj.CallPatch,
	usesInheritedBindingV3 bool,
) error {
	if usesInheritedBindingV3 {
		e.MovRaxFromRbpDisp(-8)
		e.MovRdxRax()
		e.MovRaxFromRbpDisp(-16)
		e.MovRcxRax()
		return nil
	}
	return emitMemoryV2ProcessBindingCall(e, stackDepth, abi, callPatches)
}

// emitMemoryV2ProcessBindingCall loads the process (domain, authority) pair
// published by the memory runtime v2 entry object into rdx and rcx, the
// allocate and drop provider argument registers. The accessor is a generated
// function, so the stack depth stays exact across the call.
func emitMemoryV2ProcessBindingCall(
	e *x64.Emitter,
	stackDepth *int,
	abi x64abi.ABI,
	callPatches *[]x64obj.CallPatch,
) error {
	if err := abi.EmitCall(e, ir.IRInstr{
		Kind:     ir.IRCall,
		Name:     runtimeabi.MemoryRuntimeV2ProcessBindingSymbol,
		ArgSlots: 0,
		RetSlots: 2,
	}, stackDepth, callPatches); err != nil {
		return err
	}
	e.PopRcx()
	e.PopRdx()
	*stackDepth -= 2
	return nil
}

func validateAnnotatedAllocationRelease(instr ir.IRInstr, role string) error {
	ref := instr.ReleasePlan
	if ref.PlanID == "" || ref.PlanDigest == "" || ref.ActionID == "" ||
		ref.ActionSource == "" || ref.BindingID == "" ||
		ref.BindingDigest == "" || ref.DescriptorID == "" {
		return fmt.Errorf(
			"x64 backend: annotated allocation release has incomplete plan ref",
		)
	}
	// A composite cleanup keeps the authenticated parent plan reference. The
	// lower verifier proves membership and order of each projected leaf; codegen
	// must not replace that parent reference with a fabricated allocation plan.
	leafProjection := role == "drop" && ref.DescriptorAction == "children" &&
		instr.ReleaseLeafPath != "" && instr.ReleaseLeafDescriptor != "" &&
		(ref.LeafPath == "" || ref.LeafPath == instr.ReleaseLeafPath) &&
		instr.ReleaseLeafDescriptor != ref.DescriptorID
	rootAllocation := ref.DescriptorAction == "release_allocation" &&
		instr.ReleaseLeafPath == "" && instr.ReleaseLeafDescriptor == ""
	if ref.Role != role || !rootAllocation && !leafProjection {
		return fmt.Errorf(
			"x64 backend: annotated allocation release has role %q and action %q",
			ref.Role,
			ref.DescriptorAction,
		)
	}
	if !ref.EarlyReleaseSafe || !instr.HasOwnerToken || instr.OwnerTokenLocal < 0 ||
		instr.LayoutID != "layout:owned-allocation:v2" ||
		instr.OwnershipDomain != ir.IROwnershipDomainHeap ||
		instr.ReleaseKind != ir.IRReleaseKindWorkerSpanHeapV2 {
		return fmt.Errorf(
			"x64 backend: annotated allocation release has invalid typed metadata",
		)
	}
	return nil
}
