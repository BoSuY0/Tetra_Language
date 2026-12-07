package x64core

import (
	"fmt"

	"tetra_language/compiler/internal/backend/x64"
	"tetra_language/compiler/internal/backend/x64abi"
	"tetra_language/compiler/internal/backend/x64obj"
	"tetra_language/compiler/internal/faultabi"
	"tetra_language/compiler/internal/ir"
	"tetra_language/compiler/internal/runtimeabi"
)

const memoryV2AllocationTrapExitCode int32 = 2

const rawMemoryCapabilityV1 uint32 = 0xC11

func emitMemoryV2AllocFailure(
	e *x64.Emitter, abi x64abi.ABI, stackDepth int, importPatches *[]x64obj.ImportPatch,
) error {
	if !e.NativeFaultDiagnostics {
		return abi.EmitExit(e, memoryV2AllocationTrapExitCode, stackDepth, importPatches)
	}
	e.CmpEaxImm32(int32(runtimeabi.MemoryRuntimeV2StatusResourceExhausted))
	exhausted := e.JzRel32()
	e.CmpEaxImm32(int32(runtimeabi.MemoryRuntimeV2StatusBudgetExceeded))
	budget := e.JzRel32()
	e.CmpEaxImm32(int32(runtimeabi.MemoryRuntimeV2StatusOSError))
	other := e.JnzRel32()
	e.Emit(0x48, 0xc1, 0xe8, 0x20) // shr rax, 32: inspect the packed Linux errno
	e.CmpEaxImm32(12)              // ENOMEM
	errno := e.JzRel32()
	if err := x64.PatchRel32(e.Buf, other, len(e.Buf)); err != nil {
		return err
	}
	e.EmitFaultCall(faultabi.AllocError)
	for _, at := range []int{exhausted, budget, errno} {
		if err := x64.PatchRel32(e.Buf, at, len(e.Buf)); err != nil {
			return err
		}
	}
	e.EmitFaultCall(faultabi.Alloc)
	return nil
}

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
	case ir.IRCollectionMakeV1:
		if instr.CollectionStride < 8 || instr.CollectionStride%8 != 0 ||
			instr.CollectionStride > uint32(1<<31-1) {
			return fmt.Errorf("x64 backend: invalid collection allocation stride")
		}
		maxElements /= int32(instr.CollectionStride)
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
	} else if instr.Kind == ir.IRCollectionMakeV1 {
		e.ImulRaxImm32(instr.CollectionStride)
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
	if err := emitMemoryV2AllocFailure(e, abi, baseDepth+1, importPatches); err != nil {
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
	if instr.Kind == ir.IRCollectionMakeV1 {
		e.MovR8Rax()
		e.MovRdxRcx()
		e.MovRdiR8()
		e.ImulRcxImm32(instr.CollectionStride / 8)
		e.XorEaxEax()
		e.RepStosq()
		e.PushR8()
		e.PushRdx()
	} else {
		e.PushRax()
		e.PushRcx()
	}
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

func validateCollectionElementLayoutV1(instr ir.IRInstr) error {
	leaves := len(instr.CollectionLiveOffsets)
	if instr.CollectionStride < 8 || instr.CollectionStride%8 != 0 ||
		instr.ArgSlots <= 0 || len(instr.CollectionSlotOffsets) != instr.ArgSlots ||
		leaves == 0 && !collectionLeaflessEnumV15(instr) ||
		len(instr.CollectionValueOffsets) != leaves ||
		len(instr.CollectionTokenOffsets) != leaves {
		return fmt.Errorf("x64 backend: invalid owned collection element layout")
	}
	if len(instr.CollectionIslandLeavesV12) != 0 {
		if len(instr.CollectionIslandLeavesV12) != leaves ||
			instr.CollectionOptionalV4 != nil || instr.CollectionEnumV7 != nil ||
			instr.CollectionNestedV7 != nil {
			return fmt.Errorf("x64 backend: invalid Island collection authority layout")
		}
		islands := 0
		for _, island := range instr.CollectionIslandLeavesV12 {
			if island {
				islands++
			}
		}
		if islands != 1 || instr.Kind == ir.IRCollectionLoadV1 ||
			instr.Kind == ir.IRCollectionPutV1 && !instr.CollectionPutEmptyOnly {
			return fmt.Errorf("x64 backend: invalid Island collection transport")
		}
	}
	for _, offset := range instr.CollectionSlotOffsets {
		if offset > instr.CollectionStride-8 || offset%8 != 0 {
			return fmt.Errorf("x64 backend: collection slot offset out of range")
		}
	}
	for index := 0; index < leaves; index++ {
		valueOffset := instr.CollectionValueOffsets[index]
		tokenOffset := instr.CollectionTokenOffsets[index]
		liveOffset := instr.CollectionLiveOffsets[index]
		if valueOffset > instr.CollectionStride-16 || valueOffset%8 != 0 ||
			tokenOffset > instr.CollectionStride-8 || tokenOffset%8 != 0 ||
			liveOffset > instr.CollectionStride-8 || liveOffset%8 != 0 {
			return fmt.Errorf("x64 backend: collection ownership offset out of range")
		}
	}
	return nil
}

func emitCollectionElementAddressV1(e *x64.Emitter, instr ir.IRInstr) {
	e.MovRdxFromRbpDisp(-int32((instr.CollectionIndexLocal + 1) * 8))
	e.ImulRdxImm32(instr.CollectionStride)
	e.MovRaxFromRbpDisp(-int32((instr.CollectionBaseLocal + 1) * 8))
	e.AddRaxRdx()
	e.MovMem64RbpDispRax(-int32((instr.CollectionAddressLocal + 1) * 8))
}

func emitCollectionLeafRuntimeDropV1(
	e *x64.Emitter,
	instr ir.IRInstr,
	valueOffset uint32,
	tokenOffset uint32,
	stackDepth int,
	abi x64abi.ABI,
	callPatches *[]x64obj.CallPatch,
	importPatches *[]x64obj.ImportPatch,
) error {
	if child := collectionNestedChildV7(instr, valueOffset, tokenOffset); child != nil {
		return emitCollectionNestedLeafDropV7(e, instr, valueOffset, tokenOffset,
			child, stackDepth, abi, callPatches, importPatches)
	}
	for _, symbol := range []string{
		runtimeabi.MemoryRuntimeDropBeginV2Symbol,
		runtimeabi.MemoryRuntimeDropFinishV2Symbol,
	} {
		e.MovRdiFromRbpDisp(-int32((instr.CollectionAddressLocal + 1) * 8))
		e.MovRaxFromRdiDisp(int32(tokenOffset))
		e.MovRsiRax()
		e.MovRaxFromRdiDisp(int32(valueOffset))
		e.MovRdiRax()
		e.MovRaxFromRbpDisp(-int32((instr.MemoryDomainLocal + 1) * 8))
		e.MovRdxRax()
		e.MovRaxFromRbpDisp(-int32((instr.AllocatorAuthorityLocal + 1) * 8))
		e.MovRcxRax()
		needAlign := stackDepth%2 != 0
		if needAlign {
			e.SubRspImm32(8)
		}
		callAt := e.CallRel32()
		*callPatches = append(*callPatches, x64obj.CallPatch{At: callAt, Name: symbol})
		if needAlign {
			e.AddRspImm32(8)
		}
		e.TestRaxRax()
		statusOKAt := e.JzRel32()
		if err := emitMemoryV2AllocFailure(e, abi, stackDepth, importPatches); err != nil {
			return err
		}
		if err := x64.PatchRel32(e.Buf, statusOKAt, len(e.Buf)); err != nil {
			return err
		}
	}
	return nil
}

func emitCollectionTakeV1(
	e *x64.Emitter,
	instr ir.IRInstr,
	stackDepth *int,
	abi x64abi.ABI,
	importPatches *[]x64obj.ImportPatch,
) error {
	if stackDepth == nil || *stackDepth < 3 {
		return fmt.Errorf("x64 backend: stack underflow in collection take")
	}
	if err := validateCollectionElementLayoutV1(instr); err != nil {
		return err
	}
	if instr.CollectionOptionalV4 != nil {
		return emitCollectionOptionalLoadV4(e, instr, stackDepth, abi, importPatches, true)
	}
	if instr.CollectionEnumV7 != nil {
		return emitCollectionEnumLoadV8(e, instr, stackDepth, abi, importPatches, true)
	}
	if len(instr.CollectionTokenLocals) != len(instr.CollectionLiveOffsets) {
		return fmt.Errorf("x64 backend: collection take token-local mismatch")
	}
	baseDepth := *stackDepth - 3
	e.PopRdx()
	e.PopRcx()
	e.PopRax()
	e.CmpEdxEcx()
	failPatches := []int{e.JaeRel32()}
	e.ImulRdxImm32(instr.CollectionStride)
	e.AddRaxRdx()
	e.MovRdiRax()
	for _, offset := range instr.CollectionLiveOffsets {
		e.MovRaxFromRdiDisp(int32(offset))
		e.TestRaxRax()
		failPatches = append(failPatches, e.JzRel32())
	}
	for index, offset := range instr.CollectionTokenOffsets {
		local := instr.CollectionTokenLocals[index]
		if local < 0 {
			return fmt.Errorf("x64 backend: invalid collection take token local")
		}
		e.MovRaxFromRdiDisp(int32(offset))
		e.MovMem64RbpDispRax(-int32((local + 1) * 8))
	}
	for _, offset := range instr.CollectionSlotOffsets {
		e.MovRaxFromRdiDisp(int32(offset))
		e.PushRax()
	}
	e.XorEaxEax()
	for _, offset := range instr.CollectionSlotOffsets {
		e.MovMem64RdiDispRax(int32(offset))
	}
	for _, offset := range instr.CollectionTokenOffsets {
		e.MovMem64RdiDispRax(int32(offset))
	}
	for _, offset := range instr.CollectionLiveOffsets {
		e.MovMem64RdiDispRax(int32(offset))
	}
	doneAt := e.JmpRel32()
	failOff := len(e.Buf)
	if err := abi.EmitExit(e, 1, baseDepth, importPatches); err != nil {
		return err
	}
	doneOff := len(e.Buf)
	for _, patch := range failPatches {
		if err := x64.PatchRel32(e.Buf, patch, failOff); err != nil {
			return err
		}
	}
	if err := x64.PatchRel32(e.Buf, doneAt, doneOff); err != nil {
		return err
	}
	*stackDepth = baseDepth + instr.ArgSlots
	return nil
}

func emitCollectionPutV1(
	e *x64.Emitter,
	instr ir.IRInstr,
	stackDepth *int,
	abi x64abi.ABI,
	callPatches *[]x64obj.CallPatch,
	importPatches *[]x64obj.ImportPatch,
) error {
	if stackDepth == nil || callPatches == nil || *stackDepth < 3 {
		return fmt.Errorf("x64 backend: missing collection put state")
	}
	if err := validateCollectionElementLayoutV1(instr); err != nil {
		return err
	}
	if instr.CollectionOptionalV4 != nil {
		return emitCollectionOptionalPutV4(e, instr, stackDepth, abi, callPatches, importPatches)
	}
	if instr.CollectionEnumV7 != nil {
		return emitCollectionEnumPutV7(e, instr, stackDepth, abi, callPatches, importPatches)
	}
	if len(instr.CollectionValueLocals) != instr.ArgSlots ||
		len(instr.CollectionTokenLocals) != len(instr.CollectionLiveOffsets) ||
		instr.CollectionAddressLocal < 0 ||
		(!instr.CollectionPutEmptyOnly && (!instr.RequiresMemDomain ||
			instr.MemoryDomainLocal < 0 || instr.AllocatorAuthorityLocal < 0)) {
		return fmt.Errorf("x64 backend: invalid collection put authority")
	}
	baseDepth := *stackDepth - 3
	*stackDepth = baseDepth
	e.PopRdx()
	e.PopRcx()
	e.PopRax()
	e.CmpEdxEcx()
	failPatches := []int{e.JaeRel32()}
	e.ImulRdxImm32(instr.CollectionStride)
	e.AddRaxRdx()
	e.MovMem64RbpDispRax(-int32((instr.CollectionAddressLocal + 1) * 8))
	for ordinal := range instr.CollectionLiveOffsets {
		index := collectionDropLeafOrdinalV7(instr, ordinal)
		liveOffset := instr.CollectionLiveOffsets[index]
		e.MovRdiFromRbpDisp(-int32((instr.CollectionAddressLocal + 1) * 8))
		e.MovRaxFromRdiDisp(int32(liveOffset))
		e.TestRaxRax()
		if instr.CollectionPutEmptyOnly {
			failPatches = append(failPatches, e.JnzRel32())
			continue
		}
		emptyAt := e.JzRel32()
		if err := emitCollectionLeafRuntimeDropV1(
			e,
			instr,
			instr.CollectionValueOffsets[index],
			instr.CollectionTokenOffsets[index],
			baseDepth,
			abi,
			callPatches,
			importPatches,
		); err != nil {
			return err
		}
		if err := x64.PatchRel32(e.Buf, emptyAt, len(e.Buf)); err != nil {
			return err
		}
	}
	e.MovRdiFromRbpDisp(-int32((instr.CollectionAddressLocal + 1) * 8))
	for index, offset := range instr.CollectionSlotOffsets {
		local := instr.CollectionValueLocals[index]
		if local < 0 {
			return fmt.Errorf("x64 backend: invalid collection put value local")
		}
		e.MovRaxFromRbpDisp(-int32((local + 1) * 8))
		e.MovMem64RdiDispRax(int32(offset))
	}
	for index, offset := range instr.CollectionTokenOffsets {
		local := instr.CollectionTokenLocals[index]
		if local < 0 {
			return fmt.Errorf("x64 backend: invalid collection put token local")
		}
		e.MovRaxFromRbpDisp(-int32((local + 1) * 8))
		e.MovMem64RdiDispRax(int32(offset))
		e.MovMem64RbpDispImm(-int32((local+1)*8), 0)
	}
	for leaf, island := range instr.CollectionIslandLeavesV12 {
		if !island {
			continue
		}
		matched := false
		for slot, offset := range instr.CollectionSlotOffsets {
			if offset != instr.CollectionValueOffsets[leaf] {
				continue
			}
			local := instr.CollectionValueLocals[slot]
			e.MovMem64RbpDispImm(-int32((local+1)*8), 0)
			matched = true
			break
		}
		if !matched {
			return fmt.Errorf("x64 backend: Island collection value local is missing")
		}
	}
	e.MovRaxImm64(1)
	for _, offset := range instr.CollectionLiveOffsets {
		e.MovMem64RdiDispRax(int32(offset))
	}
	doneAt := e.JmpRel32()
	failOff := len(e.Buf)
	if err := abi.EmitExit(e, 1, baseDepth, importPatches); err != nil {
		return err
	}
	doneOff := len(e.Buf)
	for _, patch := range failPatches {
		if err := x64.PatchRel32(e.Buf, patch, failOff); err != nil {
			return err
		}
	}
	return x64.PatchRel32(e.Buf, doneAt, doneOff)
}

func emitCollectionDropContentsV1(
	e *x64.Emitter,
	instr ir.IRInstr,
	stackDepth int,
	abi x64abi.ABI,
	callPatches *[]x64obj.CallPatch,
	importPatches *[]x64obj.ImportPatch,
) error {
	if instr.CollectionStride == 0 {
		return nil
	}
	if err := validateCollectionElementLayoutV1(instr); err != nil {
		return err
	}
	if instr.CollectionOptionalV4 != nil {
		return emitCollectionOptionalDropContentsV4(
			e, instr, stackDepth, abi, callPatches, importPatches,
		)
	}
	if instr.CollectionEnumV7 != nil {
		return emitCollectionEnumDropContentsV7(e, instr, stackDepth, abi, callPatches, importPatches)
	}
	if instr.CollectionLengthLocal < 0 || instr.CollectionBaseLocal < 0 ||
		instr.CollectionIndexLocal < 0 || instr.CollectionAddressLocal < 0 ||
		!instr.RequiresMemDomain || instr.MemoryDomainLocal < 0 ||
		instr.AllocatorAuthorityLocal < 0 {
		return fmt.Errorf("x64 backend: invalid collection drop authority")
	}
	e.MovRaxFromRspDisp(0)
	e.MovMem64RbpDispRax(-int32((instr.CollectionBaseLocal + 1) * 8))
	e.MovRaxFromRbpDisp(-int32((instr.CollectionLengthLocal + 1) * 8))
	e.TestRaxRax()
	doneAt := e.JleRel32()
	e.SubRaxImm32(1)
	e.MovMem64RbpDispRax(-int32((instr.CollectionIndexLocal + 1) * 8))
	loopOff := len(e.Buf)
	emitCollectionElementAddressV1(e, instr)
	clearRecords := instr.Kind == ir.IRCollectionDropPrefix
	for index := len(instr.CollectionLiveOffsets) - 1; index >= 0; index-- {
		e.MovRdiFromRbpDisp(-int32((instr.CollectionAddressLocal + 1) * 8))
		e.MovRaxFromRdiDisp(int32(instr.CollectionLiveOffsets[index]))
		e.TestRaxRax()
		emptyAt := e.JzRel32()
		if len(instr.CollectionIslandLeavesV12) != 0 &&
			instr.CollectionIslandLeavesV12[index] {
			// Checked Island transports empty every slot before collection
			// cleanup. A live marker here is corrupted authority. Trap rather
			// than pass an Island capability to the heap-release ABI.
			if err := abi.EmitExit(e, 1, stackDepth, importPatches); err != nil {
				return err
			}
		} else {
			if err := emitCollectionLeafRuntimeDropV1(
				e,
				instr,
				instr.CollectionValueOffsets[index],
				instr.CollectionTokenOffsets[index],
				stackDepth,
				abi,
				callPatches,
				importPatches,
			); err != nil {
				return err
			}
		}
		if !clearRecords {
			e.MovRdiFromRbpDisp(-int32((instr.CollectionAddressLocal + 1) * 8))
			e.XorEaxEax()
			e.MovMem64RdiDispRax(int32(instr.CollectionTokenOffsets[index]))
			e.MovMem64RdiDispRax(int32(instr.CollectionLiveOffsets[index]))
		}
		if err := x64.PatchRel32(e.Buf, emptyAt, len(e.Buf)); err != nil {
			return err
		}
	}
	if clearRecords {
		e.MovRdiFromRbpDisp(-int32((instr.CollectionAddressLocal + 1) * 8))
		e.XorEaxEax()
		if instr.CollectionStride <= 64 {
			for off := uint32(0); off < instr.CollectionStride; off += 8 {
				e.MovMem64RdiDispRax(int32(off))
			}
		} else {
			e.MovEcxImm32(instr.CollectionStride / 8)
			e.ClearDirectionFlag()
			e.RepStosq()
		}
	}
	e.MovRaxFromRbpDisp(-int32((instr.CollectionIndexLocal + 1) * 8))
	e.TestRaxRax()
	lastAt := e.JzRel32()
	e.SubRaxImm32(1)
	e.MovMem64RbpDispRax(-int32((instr.CollectionIndexLocal + 1) * 8))
	loopAt := e.JmpRel32()
	doneOff := len(e.Buf)
	if err := x64.PatchRel32(e.Buf, doneAt, doneOff); err != nil {
		return err
	}
	if err := x64.PatchRel32(e.Buf, lastAt, doneOff); err != nil {
		return err
	}
	return x64.PatchRel32(e.Buf, loopAt, loopOff)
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
	if !finish {
		if err := emitCollectionDropContentsV1(
			e,
			instr,
			*stackDepth,
			abi,
			callPatches,
			importPatches,
		); err != nil {
			return err
		}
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
	if err := emitMemoryV2AllocFailure(e, abi, *stackDepth, importPatches); err != nil {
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
	leafOfComposite := ref.DescriptorAction == "children" &&
		instr.ReleaseLeafPath != "" && instr.ReleaseLeafDescriptor != ""
	if ref.Role != role ||
		(ref.DescriptorAction != "release_allocation" && !leafOfComposite) {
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
