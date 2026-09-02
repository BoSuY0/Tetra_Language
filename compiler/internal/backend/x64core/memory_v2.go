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

const rawMemoryCapabilityV1 uint32 = 0xC11

func emitMemoryRawAllocateV1(
	e *x64.Emitter,
	instr ir.IRInstr,
	stackDepth *int,
	abi x64abi.ABI,
	callPatches *[]x64obj.CallPatch,
	importPatches *[]x64obj.ImportPatch,
) error {
	if stackDepth == nil || callPatches == nil {
		return fmt.Errorf("x64 backend: missing raw Memory allocation state")
	}
	if instr.ReleaseProducePlan.PlanID == "" ||
		instr.ReleaseProducePlan.Role != "produce" ||
		instr.ReleaseConsumePlan.PlanID != "" || instr.ReleasePlan.PlanID != "" {
		return fmt.Errorf("x64 backend: raw Memory allocation lacks exact release plan")
	}
	if *stackDepth < 5 {
		return fmt.Errorf("x64 backend: stack underflow in raw Memory allocation")
	}
	baseDepth := *stackDepth - 5

	// Source evaluation leaves bytes, alignment, domain, authority, and cap.mem
	// on the stack.  Reject malformed layouts before the provider can mutate
	// its sole-writer out40 buffer.
	e.MovRaxFromRspDisp(0)
	e.CmpRaxImm32(int32(rawMemoryCapabilityV1))
	capFatalAt := e.JnzRel32()
	e.MovRaxFromRspDisp(32)
	e.TestRaxRax()
	invalidLayoutPatches := []int{e.JleRel32()}
	e.MovRaxFromRspDisp(24)
	validAlignmentPatches := make([]int, 0, 5)
	for _, alignment := range []int32{1, 2, 4, 8, 16} {
		e.CmpRaxImm32(alignment)
		validAlignmentPatches = append(validAlignmentPatches, e.JzRel32())
	}
	invalidLayoutPatches = append(invalidLayoutPatches, e.JmpRel32())
	validAlignmentOff := len(e.Buf)
	for _, at := range validAlignmentPatches {
		if err := x64.PatchRel32(e.Buf, at, validAlignmentOff); err != nil {
			return err
		}
	}

	const outBytes int32 = 40
	needAlign := (*stackDepth+int(outBytes/8))%2 != 0
	alignBytes := int32(0)
	e.SubRspImm32(outBytes)
	if needAlign {
		e.SubRspImm32(8)
		alignBytes = 8
	}
	e.XorEaxEax()
	for offset := int32(0); offset < outBytes; offset += 8 {
		e.MovMem64RspDispRax(alignBytes + offset)
	}
	original := alignBytes + outBytes
	e.MovRaxFromRspDisp(original + 32)
	e.MovRdiRax()
	e.MovRsiFromRspDisp(original + 24)
	e.MovRdxFromRspDisp(original + 16)
	e.MovRcxFromRspDisp(original + 8)
	e.LeaR8RspDisp(alignBytes)
	callAt := e.CallRel32()
	*callPatches = append(*callPatches, x64obj.CallPatch{
		At: callAt, Name: runtimeabi.MemoryRuntimeAllocateV2Symbol,
	})

	e.CmpEaxImm32(int32(runtimeabi.MemoryRuntimeV2StatusOK))
	statusOKAt := e.JzRel32()
	providerInvalidPatches := make([]int, 0, 3)
	for _, status := range []runtimeabi.MemoryRuntimeV2StatusCode{
		runtimeabi.MemoryRuntimeV2StatusInvalidArgument,
		runtimeabi.MemoryRuntimeV2StatusSizeOverflow,
		runtimeabi.MemoryRuntimeV2StatusUnsupportedAlignment,
	} {
		e.CmpEaxImm32(int32(status))
		providerInvalidPatches = append(providerInvalidPatches, e.JzRel32())
	}
	resourcePatches := make([]int, 0, 2)
	for _, status := range []runtimeabi.MemoryRuntimeV2StatusCode{
		runtimeabi.MemoryRuntimeV2StatusResourceExhausted,
		runtimeabi.MemoryRuntimeV2StatusBudgetExceeded,
	} {
		e.CmpEaxImm32(int32(status))
		resourcePatches = append(resourcePatches, e.JzRel32())
	}
	e.CmpEaxImm32(int32(runtimeabi.MemoryRuntimeV2StatusOSError))
	osErrorAt := e.JzRel32()
	providerFatalOff := len(e.Buf)
	if err := abi.EmitExit(
		e,
		int32(runtimeabi.MemoryRuntimeV2FatalExitCode),
		*stackDepth,
		importPatches,
	); err != nil {
		return err
	}

	statusOKOff := len(e.Buf)
	for slot := int32(0); slot < 5; slot++ {
		e.MovRaxFromRspDisp(alignBytes + slot*8)
		// The stack grows down: allocation slot zero occupies the deepest
		// original argument slot, while slot four is nearest RSP.
		e.MovMem64RspDispRax(original + (4-slot)*8)
	}
	e.AddRspImm32(outBytes + alignBytes)
	e.XorEaxEax()
	e.PushRax()
	e.PushRax()
	e.PushRax()
	providerSuccessDoneAt := e.JmpRel32()

	providerInvalidOff := len(e.Buf)
	e.AddRspImm32(outBytes + alignBytes)
	emitRawAllocateErrorResult(e, 0, 0)
	providerInvalidDoneAt := e.JmpRel32()

	resourceOff := len(e.Buf)
	e.AddRspImm32(outBytes + alignBytes)
	emitRawAllocateErrorResult(e, 1, 0)
	resourceDoneAt := e.JmpRel32()

	osErrorOff := len(e.Buf)
	e.ShrRaxImm8(32)
	e.TestRaxRax()
	osDetailFatalZeroAt := e.JzRel32()
	e.CmpRaxImm32(1<<31 - 1)
	osDetailFatalRangeAt := e.JaRel32()
	e.MovRcxRax()
	e.AddRspImm32(outBytes + alignBytes)
	emitRawAllocateErrorResultFromRcx(e, 2)
	osErrorDoneAt := e.JmpRel32()

	preProviderInvalidOff := len(e.Buf)
	emitRawAllocateErrorResult(e, 0, 0)
	preProviderInvalidDoneAt := e.JmpRel32()

	preProviderFatalOff := len(e.Buf)
	if err := abi.EmitExit(
		e,
		int32(runtimeabi.MemoryRuntimeV2FatalExitCode),
		*stackDepth,
		importPatches,
	); err != nil {
		return err
	}
	doneOff := len(e.Buf)

	patches := []struct {
		at  int
		off int
	}{
		{statusOKAt, statusOKOff},
		{osErrorAt, osErrorOff},
		{capFatalAt, preProviderFatalOff},
		{osDetailFatalZeroAt, providerFatalOff},
		{osDetailFatalRangeAt, providerFatalOff},
		{providerSuccessDoneAt, doneOff},
		{providerInvalidDoneAt, doneOff},
		{resourceDoneAt, doneOff},
		{osErrorDoneAt, doneOff},
		{preProviderInvalidDoneAt, doneOff},
	}
	for _, at := range invalidLayoutPatches {
		patches = append(patches, struct {
			at  int
			off int
		}{at, preProviderInvalidOff})
	}
	for _, at := range providerInvalidPatches {
		patches = append(patches, struct {
			at  int
			off int
		}{at, providerInvalidOff})
	}
	for _, at := range resourcePatches {
		patches = append(patches, struct {
			at  int
			off int
		}{at, resourceOff})
	}
	for _, patch := range patches {
		if err := x64.PatchRel32(e.Buf, patch.at, patch.off); err != nil {
			return err
		}
	}
	*stackDepth = baseDepth + 8
	return nil
}

func emitRawAllocateErrorResult(e *x64.Emitter, tag, payload int32) {
	e.XorEaxEax()
	for offset := int32(0); offset < 40; offset += 8 {
		e.MovMem64RspDispRax(offset)
	}
	e.MovEaxImm32(uint32(tag))
	e.PushRax()
	e.MovEaxImm32(uint32(payload))
	e.PushRax()
	e.MovEaxImm32(1)
	e.PushRax()
}

func emitRawAllocateErrorResultFromRcx(e *x64.Emitter, tag int32) {
	e.XorEaxEax()
	for offset := int32(0); offset < 40; offset += 8 {
		e.MovMem64RspDispRax(offset)
	}
	e.MovEaxImm32(uint32(tag))
	e.PushRax()
	e.PushRcx()
	e.MovEaxImm32(1)
	e.PushRax()
}

func emitMemoryRawBorrowV1(
	e *x64.Emitter,
	instr ir.IRInstr,
	stackDepth *int,
	abi x64abi.ABI,
	importPatches *[]x64obj.ImportPatch,
) error {
	if stackDepth == nil {
		return fmt.Errorf("x64 backend: missing raw Memory borrow stack")
	}
	if *stackDepth < 5 {
		return fmt.Errorf("x64 backend: stack underflow in raw Memory borrow")
	}
	if !instr.HasMemoryRawBounds || instr.MemoryRawBaseLocal < 0 ||
		instr.MemoryRawUsableLocal < 0 ||
		instr.MemoryRawBaseLocal == instr.MemoryRawUsableLocal ||
		instr.RequirementUses&ir.IRRequirementUsesMemoryV1 == 0 {
		return fmt.Errorf("x64 backend: raw Memory borrow lacks exact bounds authority")
	}
	baseDepth := *stackDepth - 5
	fatalPatches := emitRawAllocationNonZeroChecks(e, 0)
	// A five-qword allocation is ordered as base, token, usable, domain,
	// authority. The stack grows down, so authority is nearest RSP and base is
	// deepest.
	e.MovRaxFromRspDisp(32)
	e.MovMem64RbpDispRax(-int32((instr.MemoryRawBaseLocal + 1) * 8))
	e.MovRaxFromRspDisp(16)
	e.MovMem64RbpDispRax(-int32((instr.MemoryRawUsableLocal + 1) * 8))
	// Discard authority, domain, usable bytes and token. The exact payload base
	// remains as the sole lexical pointer result.
	e.AddRspImm32(32)
	doneAt := e.JmpRel32()
	fatalOff := len(e.Buf)
	if err := abi.EmitExit(
		e,
		int32(runtimeabi.MemoryRuntimeV2FatalExitCode),
		*stackDepth,
		importPatches,
	); err != nil {
		return err
	}
	doneOff := len(e.Buf)
	for _, at := range fatalPatches {
		if err := x64.PatchRel32(e.Buf, at, fatalOff); err != nil {
			return err
		}
	}
	if err := x64.PatchRel32(e.Buf, doneAt, doneOff); err != nil {
		return err
	}
	*stackDepth = baseDepth + 1
	return nil
}

func emitMemorySliceU8BorrowV1(
	e *x64.Emitter,
	instr ir.IRInstr,
	stackDepth *int,
	abi x64abi.ABI,
	importPatches *[]x64obj.ImportPatch,
) error {
	if stackDepth == nil {
		return fmt.Errorf("x64 backend: missing []u8 Memory borrow stack")
	}
	if *stackDepth < 2 {
		return fmt.Errorf("x64 backend: stack underflow in []u8 Memory borrow")
	}
	if !instr.HasMemoryRawBounds || instr.MemoryRawBaseLocal < 0 ||
		instr.MemoryRawUsableLocal < 0 ||
		instr.MemoryRawBaseLocal == instr.MemoryRawUsableLocal ||
		instr.RequirementUses&ir.IRRequirementUsesMemoryV1 == 0 {
		return fmt.Errorf("x64 backend: []u8 Memory borrow lacks exact bounds authority")
	}
	fatalPatches := make([]int, 0, 3)
	// A slice is ordered as pointer, length. The length is nearest RSP.
	e.MovRaxFromRspDisp(8)
	e.TestRaxRax()
	fatalPatches = append(fatalPatches, e.JzRel32())
	e.MovRcxFromRspDisp(0)
	e.CmpRcxImm32(0)
	fatalPatches = append(fatalPatches, e.JleRel32())
	e.MovMem64RbpDispRax(-int32((instr.MemoryRawBaseLocal + 1) * 8))
	e.MovMem64RbpDispRcx(-int32((instr.MemoryRawUsableLocal + 1) * 8))
	// Discard the length. The exact slice pointer remains on the stack.
	e.AddRspImm32(8)
	doneAt := e.JmpRel32()
	fatalOff := len(e.Buf)
	if err := abi.EmitExit(
		e,
		memoryV2AllocationTrapExitCode,
		*stackDepth,
		importPatches,
	); err != nil {
		return err
	}
	doneOff := len(e.Buf)
	for _, at := range fatalPatches {
		if err := x64.PatchRel32(e.Buf, at, fatalOff); err != nil {
			return err
		}
	}
	if err := x64.PatchRel32(e.Buf, doneAt, doneOff); err != nil {
		return err
	}
	*stackDepth--
	return nil
}

func emitMemoryRawFreeV1(
	e *x64.Emitter,
	instr ir.IRInstr,
	stackDepth *int,
	abi x64abi.ABI,
	callPatches *[]x64obj.CallPatch,
	importPatches *[]x64obj.ImportPatch,
) error {
	if stackDepth == nil || callPatches == nil {
		return fmt.Errorf("x64 backend: missing raw Memory free state")
	}
	if *stackDepth < 6 {
		return fmt.Errorf("x64 backend: stack underflow in raw Memory free")
	}
	if instr.ReleaseConsumePlan.PlanID == "" ||
		instr.ReleaseConsumePlan.Role != "consume" ||
		instr.ReleaseProducePlan.PlanID == "" ||
		instr.ReleaseProducePlan.Role != "produce" || instr.ReleasePlan.PlanID != "" {
		return fmt.Errorf("x64 backend: raw Memory free lacks exact owner-return plans")
	}
	e.MovRaxFromRspDisp(0)
	e.CmpRaxImm32(int32(rawMemoryCapabilityV1))
	rejectedAt := e.JnzRel32()
	fatalPatches := emitRawAllocationNonZeroChecks(e, 8)
	if err := emitRawDropProviderCall(
		e, stackDepth, callPatches, runtimeabi.MemoryRuntimeDropBeginV2Symbol, 8,
	); err != nil {
		return err
	}
	e.TestRaxRax()
	fatalPatches = append(fatalPatches, e.JnzRel32())
	if err := emitRawAllocationScrub(e, 8); err != nil {
		return err
	}
	if err := emitRawDropProviderCall(
		e, stackDepth, callPatches, runtimeabi.MemoryRuntimeDropFinishV2Symbol, 8,
	); err != nil {
		return err
	}
	e.TestRaxRax()
	fatalPatches = append(fatalPatches, e.JnzRel32())
	e.XorEaxEax()
	for offset := int32(0); offset < 48; offset += 8 {
		e.MovMem64RspDispRax(offset)
	}
	acceptedDoneAt := e.JmpRel32()

	rejectedOff := len(e.Buf)
	// Shift the five owner qwords toward RSP before replacing the deepest
	// slot with the packed REJECTED/CAPABILITY_DENIED header.
	for source := int32(8); source <= 40; source += 8 {
		e.MovRaxFromRspDisp(source)
		e.MovMem64RspDispRax(source - 8)
	}
	e.MovRaxImm64(0x0000000100000001)
	e.MovMem64RspDispRax(40)
	rejectedDoneAt := e.JmpRel32()

	fatalOff := len(e.Buf)
	if err := abi.EmitExit(
		e,
		int32(runtimeabi.MemoryRuntimeV2FatalExitCode),
		*stackDepth,
		importPatches,
	); err != nil {
		return err
	}
	doneOff := len(e.Buf)
	if err := x64.PatchRel32(e.Buf, rejectedAt, rejectedOff); err != nil {
		return err
	}
	for _, at := range fatalPatches {
		if err := x64.PatchRel32(e.Buf, at, fatalOff); err != nil {
			return err
		}
	}
	for _, at := range []int{acceptedDoneAt, rejectedDoneAt} {
		if err := x64.PatchRel32(e.Buf, at, doneOff); err != nil {
			return err
		}
	}
	return nil
}

func emitMemoryRawDropV1(
	e *x64.Emitter,
	instr ir.IRInstr,
	stackDepth *int,
	abi x64abi.ABI,
	callPatches *[]x64obj.CallPatch,
	importPatches *[]x64obj.ImportPatch,
) error {
	if stackDepth == nil || callPatches == nil {
		return fmt.Errorf("x64 backend: missing raw Memory drop state")
	}
	if *stackDepth < 5 {
		return fmt.Errorf("x64 backend: stack underflow in raw Memory drop")
	}
	if instr.ReleasePlan.PlanID == "" || instr.ReleasePlan.Role != "drop" ||
		instr.ReleaseConsumePlan.PlanID != "" || instr.ReleaseProducePlan.PlanID != "" {
		return fmt.Errorf("x64 backend: raw Memory drop lacks exact release plan")
	}
	fatalPatches := emitRawAllocationNonZeroChecks(e, 0)
	if err := emitRawDropProviderCall(
		e, stackDepth, callPatches, runtimeabi.MemoryRuntimeDropBeginV2Symbol, 0,
	); err != nil {
		return err
	}
	e.TestRaxRax()
	fatalPatches = append(fatalPatches, e.JnzRel32())
	if err := emitRawAllocationScrub(e, 0); err != nil {
		return err
	}
	if err := emitRawDropProviderCall(
		e, stackDepth, callPatches, runtimeabi.MemoryRuntimeDropFinishV2Symbol, 0,
	); err != nil {
		return err
	}
	e.TestRaxRax()
	fatalPatches = append(fatalPatches, e.JnzRel32())
	e.AddRspImm32(40)
	doneAt := e.JmpRel32()
	fatalOff := len(e.Buf)
	if err := abi.EmitExit(
		e,
		int32(runtimeabi.MemoryRuntimeV2FatalExitCode),
		*stackDepth,
		importPatches,
	); err != nil {
		return err
	}
	doneOff := len(e.Buf)
	for _, at := range fatalPatches {
		if err := x64.PatchRel32(e.Buf, at, fatalOff); err != nil {
			return err
		}
	}
	if err := x64.PatchRel32(e.Buf, doneAt, doneOff); err != nil {
		return err
	}
	*stackDepth -= 5
	return nil
}

func emitRawAllocationNonZeroChecks(e *x64.Emitter, topOffset int32) []int {
	patches := make([]int, 0, 5)
	for slot := int32(0); slot < 5; slot++ {
		e.MovRaxFromRspDisp(topOffset + slot*8)
		e.TestRaxRax()
		patches = append(patches, e.JzRel32())
	}
	return patches
}

func emitRawDropProviderCall(
	e *x64.Emitter,
	stackDepth *int,
	callPatches *[]x64obj.CallPatch,
	symbol string,
	allocationTopOffset int32,
) error {
	if stackDepth == nil || callPatches == nil {
		return fmt.Errorf("x64 backend: missing raw Memory provider call state")
	}
	e.MovRaxFromRspDisp(allocationTopOffset + 32)
	e.MovRdiRax()
	e.MovRsiFromRspDisp(allocationTopOffset + 24)
	e.MovRdxFromRspDisp(allocationTopOffset + 8)
	e.MovRcxFromRspDisp(allocationTopOffset)
	needAlign := *stackDepth%2 != 0
	if needAlign {
		e.SubRspImm32(8)
	}
	callAt := e.CallRel32()
	*callPatches = append(*callPatches, x64obj.CallPatch{At: callAt, Name: symbol})
	if needAlign {
		e.AddRspImm32(8)
	}
	return nil
}

func emitRawAllocationScrub(e *x64.Emitter, allocationTopOffset int32) error {
	e.MovRaxFromRspDisp(allocationTopOffset + 32)
	e.MovRdiRax()
	e.MovRaxFromRspDisp(allocationTopOffset + 16)
	e.XorEcxEcx()
	e.XorEdxEdx()
	loopOff := len(e.Buf)
	e.CmpRaxRcx()
	doneAt := e.JleRel32()
	e.MovMem8RdiRcxDl()
	e.AddEcxImm8(1)
	loopAt := e.JmpRel32()
	doneOff := len(e.Buf)
	if err := x64.PatchRel32(e.Buf, loopAt, loopOff); err != nil {
		return err
	}
	return x64.PatchRel32(e.Buf, doneAt, doneOff)
}

func emitMemoryV2MakeSlice(
	e *x64.Emitter,
	instr ir.IRInstr,
	stackDepth *int,
	abi x64abi.ABI,
	callPatches *[]x64obj.CallPatch,
	importPatches *[]x64obj.ImportPatch,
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
	if !instr.RequiresMemDomain || instr.MemoryDomainLocal < 0 ||
		instr.AllocatorAuthorityLocal < 0 {
		return fmt.Errorf("x64 backend: memory v2 allocation lacks hidden binding")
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
	if instr.Kind == ir.IRMakeSliceU16 {
		e.ShlRaxImm8(1)
	} else if instr.Kind == ir.IRMakeSliceI32 {
		e.ShlRaxImm8(2)
	}
	e.MovRdiRax()
	e.MovEsiImm32(16)
	e.MovRaxFromRbpDisp(-int32((instr.MemoryDomainLocal + 1) * 8))
	e.MovRdxRax()
	e.MovRaxFromRbpDisp(-int32((instr.AllocatorAuthorityLocal + 1) * 8))
	e.MovRcxRax()
	const outBytes int32 = 40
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
	if !instr.RequiresMemDomain || instr.MemoryDomainLocal < 0 ||
		instr.AllocatorAuthorityLocal < 0 {
		return fmt.Errorf("x64 backend: memory v2 drop lacks hidden binding")
	}
	e.PopRdi()
	e.PushRdi()
	e.MovRaxFromRbpDisp(-int32((instr.OwnerTokenLocal + 1) * 8))
	e.MovRsiRax()
	e.MovRaxFromRbpDisp(-int32((instr.MemoryDomainLocal + 1) * 8))
	e.MovRdxRax()
	e.MovRaxFromRbpDisp(-int32((instr.AllocatorAuthorityLocal + 1) * 8))
	e.MovRcxRax()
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

func validateAnnotatedAllocationRelease(instr ir.IRInstr, role string) error {
	ref := instr.ReleasePlan
	if ref.PlanID == "" || ref.PlanDigest == "" || ref.ActionID == "" ||
		ref.ActionSource == "" || ref.BindingID == "" ||
		ref.BindingDigest == "" || ref.DescriptorID == "" {
		return fmt.Errorf(
			"x64 backend: annotated allocation release has incomplete plan ref",
		)
	}
	if ref.Role != role || ref.DescriptorAction != "release_allocation" {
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
