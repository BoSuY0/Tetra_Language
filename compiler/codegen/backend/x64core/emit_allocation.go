package x64core

import (
	"fmt"
	"tetra_language/compiler/codegen/backend/x64"
	"tetra_language/compiler/codegen/backend/x64abi"
	"tetra_language/compiler/codegen/backend/x64obj"
	ir "tetra_language/compiler/ir/model"
)

func emitAllocationInstruction(
	abi x64abi.ABI,
	callPatches *[]x64obj.CallPatch,
	e *x64.Emitter,
	ensureRuntimeHeapTelemetryState func() (*runtimeHeapTelemetryState, error),
	ensureSmallHeapState func() int,
	fn ir.IRFunc,
	functionTempRegionBaseOffset int32,
	functionTempRegionSizeOffset int32,
	functionTempRegionSlots int,
	importPatches *[]x64obj.ImportPatch,
	instr ir.IRInstr,
	leaPatches *[]x64obj.LeaPatch,
	localSlotOffset func(slot int) (int32, error),
	opt x64.CodegenOptions,
	pointerWidthBytes int32,
	pop func(n int) error,
	push func(n int),
	smallHeapCalls *[]int,
	stackDepth *int,
) error {
	switch instr.Kind {
	case ir.IRAllocBytes:
		if err := abi.EmitAllocBytes(e, stackDepth, opt, importPatches); err != nil {
			return err
		}
		if opt.EmitRuntimeHeapTelemetry && opt.RuntimeHeapTelemetryV2 {
			telemetry, err := ensureRuntimeHeapTelemetryState()
			if err != nil {
				return err
			}
			if err := emitRuntimeHeapTelemetryRecordAllocBytesAllocation(
				e,
				leaPatches,
				telemetry,
			); err != nil {
				return err
			}
		}
	case ir.IRDropOwned:
		if instr.ReleaseKind == ir.IRReleaseKindWorkerSpanHeapV2 {
			if err := emitMemoryV2Drop(
				e,
				instr,
				stackDepth,
				abi,
				callPatches,
				importPatches,
				false,
			); err != nil {
				return err
			}
			return nil
		}
		if err := validateAnnotatedIslandRelease(instr); err != nil {
			return err
		}
		// Typed lifecycle marker: release lowering consumes the token next.
	case ir.IRReleaseAllocation:
		if instr.ReleaseKind == ir.IRReleaseKindWorkerSpanHeapV2 {
			if err := emitMemoryV2Drop(
				e,
				instr,
				stackDepth,
				abi,
				callPatches,
				importPatches,
				true,
			); err != nil {
				return err
			}
			return nil
		}
		if instr.LayoutID == "" || instr.OwnershipDomain == "" ||
			instr.ReleaseKind == "" {
			return fmt.Errorf(
				"x64 backend: release_allocation is missing typed metadata",
			)
		}
		if instr.OwnershipDomain != ir.IROwnershipDomainHeap ||
			instr.ReleaseKind != ir.IRReleaseKindLinuxMmap {
			return fmt.Errorf(
				"x64 backend: unsupported release kind %q for ownership domain %q",
				instr.ReleaseKind,
				instr.OwnershipDomain,
			)
		}
		var telemetry *runtimeHeapTelemetryState
		if opt.EmitRuntimeHeapTelemetry && opt.RuntimeHeapTelemetryV2 {
			var err error
			telemetry, err = ensureRuntimeHeapTelemetryState()
			if err != nil {
				return err
			}
			if err := emitRuntimeHeapTelemetryRecordReleaseAttempt(
				e,
				leaPatches,
				telemetry,
			); err != nil {
				return err
			}
		}
		if err := abi.EmitReleaseAllocation(e, stackDepth, opt, importPatches); err != nil {
			return err
		}
		if opt.EmitRuntimeHeapTelemetry && opt.RuntimeHeapTelemetryV2 {
			if err := emitRuntimeHeapTelemetryRecordReleaseSuccess(
				e,
				leaPatches,
				telemetry,
			); err != nil {
				return err
			}
		}
	case ir.IRMakeSliceU8, ir.IRMakeSliceU16, ir.IRMakeSliceI32,
		ir.IRCollectionMakeV1:
		if instr.ReleaseKind == ir.IRReleaseKindWorkerSpanHeapV2 {
			if err := emitMemoryV2MakeSlice(
				e,
				instr,
				stackDepth,
				abi,
				callPatches,
				importPatches,
			); err != nil {
				return err
			}
			return nil
		}
		if emitSmallHeapMakeSliceEnabled(abi, opt, pointerWidthBytes) {
			stateIndex := ensureSmallHeapState()
			var telemetry *runtimeHeapTelemetryState
			if opt.EmitRuntimeHeapTelemetry {
				var err error
				telemetry, err = ensureRuntimeHeapTelemetryState()
				if err != nil {
					return err
				}
			}
			if err := emitSmallHeapMakeSlice(
				e,
				instr.Kind,
				stackDepth,
				abi,
				importPatches,
				smallHeapCalls,
				stateIndex,
				telemetry,
				leaPatches,
			); err != nil {
				return err
			}
			return nil
		}
		if err := abi.EmitMakeSlice(e, instr.Kind, stackDepth, opt, importPatches); err != nil {
			return err
		}
	case ir.IRRegionEnter:
		if functionTempRegionSlots == 0 {
			return fmt.Errorf("function-temp region enter without frame state")
		}
		e.MovMem64RbpDispImm(functionTempRegionBaseOffset, 0)
		e.MovMem64RbpDispImm(functionTempRegionSizeOffset, 0)
	case ir.IRRegionMakeSliceU8,
		ir.IRRegionMakeSliceU16,
		ir.IRRegionMakeSliceI32:
		if functionTempRegionSlots == 0 {
			return fmt.Errorf(
				"function-temp region make_slice without frame state",
			)
		}
		if err := emitFunctionTempRegionMakeSlice(
			e,
			abi,
			instr.Kind,
			stackDepth,
			functionTempRegionBaseOffset,
			functionTempRegionSizeOffset,
			importPatches,
		); err != nil {
			return err
		}
	case ir.IRRegionReset:
		if functionTempRegionSlots == 0 {
			return fmt.Errorf("function-temp region reset without frame state")
		}
		if err := emitFunctionTempRegionReset(
			e,
			abi,
			stackDepth,
			functionTempRegionBaseOffset,
			functionTempRegionSizeOffset,
			importPatches,
		); err != nil {
			return err
		}
	case ir.IRStackSliceU8, ir.IRStackSliceU16, ir.IRStackSliceI32:
		if err := pop(1); err != nil {
			return err
		}
		e.PopRax()
		stackAfterPop := (*stackDepth)
		e.TestRaxRax()
		negativeAt := e.JlRel32()
		emptyAt := e.JzRel32()
		overflowAt := -1
		if max := stackSliceMaxElements(instr.Kind); max != stackSliceMaxElements(
			ir.IRStackSliceU8,
		) {
			e.CmpRaxImm32(max)
			overflowAt = e.JgRel32()
		}
		e.MovRcxRax()
		if instr.ArgSlots == 0 {
			e.MovEaxImm32(0)
		} else {
			off, err := localSlotOffset(instr.Local + instr.ArgSlots - 1)
			if err != nil {
				return err
			}
			e.LeaRaxRbpDisp(off)
		}
		e.PushRax()
		push(1)
		e.PushRcx()
		push(1)
		doneAt := e.JmpRel32()
		lengthFailOff := len(e.Buf)
		if err := abi.EmitExit(e, 2, stackAfterPop, importPatches); err != nil {
			return err
		}
		emptyOff := len(e.Buf)
		e.MovEaxImm32(0)
		e.PushRax()
		e.PushRax()
		doneOff := len(e.Buf)
		if err := x64.PatchRel32(e.Buf, negativeAt, lengthFailOff); err != nil {
			return err
		}
		if overflowAt >= 0 {
			if err := x64.PatchRel32(e.Buf, overflowAt, lengthFailOff); err != nil {
				return err
			}
		}
		if err := x64.PatchRel32(e.Buf, emptyAt, emptyOff); err != nil {
			return err
		}
		if err := x64.PatchRel32(e.Buf, doneAt, doneOff); err != nil {
			return err
		}
	case ir.IRRawSliceFromParts:
		if err := pop(instr.RawSliceInputSlots()); err != nil {
			return err
		}
		if instr.RawSliceInputSlots() == 3 {
			e.PopRdx()
		}
		e.PopRcx()
		e.PopRax()
		stackBeforePush := (*stackDepth)
		e.TestEcxEcx()
		negativeAt := e.JlRel32()
		overflowAt := -1
		if max := rawSliceMaxElements(instr.Imm); max != rawSliceMaxElements(
			0,
		) {
			e.CmpRcxImm32(max)
			overflowAt = e.JgRel32()
		}
		boundsPatches := make([]int, 0, 4)
		if instr.HasMemoryRawBounds {
			// A view over a borrowed raw allocation must end inside
			// it: (usable - (ptr - base)) >> shift >= length.
			baseOff, err := localSlotOffset(instr.MemoryRawBaseLocal)
			if err != nil {
				return err
			}
			usableOff, err := localSlotOffset(instr.MemoryRawUsableLocal)
			if err != nil {
				return err
			}
			e.MovR9Rax()
			e.MovRdiFromRbpDisp(baseOff)
			e.TestRdiRdi()
			boundsPatches = append(boundsPatches, e.JzRel32())
			e.CmpRaxRdi()
			boundsPatches = append(boundsPatches, e.JbRel32())
			e.SubRaxRdi()
			e.MovRdiRax()
			e.MovRaxFromRbpDisp(usableOff)
			e.CmpRaxRdi()
			boundsPatches = append(boundsPatches, e.JbRel32())
			e.SubRaxRdi()
			if instr.Imm > 0 {
				e.ShrRaxImm8(byte(instr.Imm))
			}
			e.CmpRaxRcx()
			boundsPatches = append(boundsPatches, e.JbRel32())
			e.MovRaxR9()
		}
		e.PushRax()
		e.PushRcx()
		push(2)
		doneAt := e.JmpRel32()
		lengthFailOff := len(e.Buf)
		if err := abi.EmitExit(e, 2, stackBeforePush, importPatches); err != nil {
			return err
		}
		boundsFailOff := len(e.Buf)
		if len(boundsPatches) > 0 {
			if err := abi.EmitExit(
				e,
				memoryV2AllocationTrapExitCode,
				stackBeforePush,
				importPatches,
			); err != nil {
				return err
			}
		}
		for _, at := range boundsPatches {
			if err := x64.PatchRel32(e.Buf, at, boundsFailOff); err != nil {
				return err
			}
		}
		doneOff := len(e.Buf)
		if err := x64.PatchRel32(e.Buf, negativeAt, lengthFailOff); err != nil {
			return err
		}
		if overflowAt >= 0 {
			if err := x64.PatchRel32(e.Buf, overflowAt, lengthFailOff); err != nil {
				return err
			}
		}
		if err := x64.PatchRel32(e.Buf, doneAt, doneOff); err != nil {
			return err
		}
	case ir.IRSliceWindow, ir.IRSlicePrefix, ir.IRSliceSuffix:
		if err := emitSliceView(
			e,
			instr,
			pop,
			push,
			stackDepth,
			abi,
			importPatches,
		); err != nil {
			return err
		}
	case ir.IRIndexLoadI32, ir.IRIndexLoadU8, ir.IRIndexLoadU16,
		ir.IRIndexLoadI32Unchecked, ir.IRIndexLoadU8Unchecked, ir.IRIndexLoadU16Unchecked:
		if err := pop(3); err != nil {
			return err
		}
		e.PopRdx()
		e.PopRcx()
		e.PopRax()
		checked := instr.Kind == ir.IRIndexLoadI32 ||
			instr.Kind == ir.IRIndexLoadU8 ||
			instr.Kind == ir.IRIndexLoadU16
		failAt := 0
		if checked {
			e.CmpEdxEcx()
			failAt = e.JaeRel32()
		}
		if instr.Kind == ir.IRIndexLoadI32 ||
			instr.Kind == ir.IRIndexLoadI32Unchecked {
			e.ShlRdxImm8(2)
		} else if instr.Kind == ir.IRIndexLoadU16 || instr.Kind == ir.IRIndexLoadU16Unchecked {
			e.ShlRdxImm8(1)
		}
		e.AddRaxRdx()
		if instr.Kind == ir.IRIndexLoadI32 ||
			instr.Kind == ir.IRIndexLoadI32Unchecked {
			e.MovEaxFromRaxPtr()
		} else if instr.Kind == ir.IRIndexLoadU16 || instr.Kind == ir.IRIndexLoadU16Unchecked {
			e.MovzxEaxWordPtrRax()
		} else {
			e.MovzxEaxBytePtrRax()
		}
		stackBeforePush := (*stackDepth)
		e.PushRax()
		push(1)
		if checked {
			doneAt := e.JmpRel32()
			failOff := len(e.Buf)
			if err := abi.EmitExit(e, 1, stackBeforePush, importPatches); err != nil {
				return err
			}
			doneOff := len(e.Buf)
			if err := x64.PatchRel32(e.Buf, failAt, failOff); err != nil {
				return err
			}
			if err := x64.PatchRel32(e.Buf, doneAt, doneOff); err != nil {
				return err
			}
		}
	case ir.IRCollectionLoadV1:
		if instr.CollectionEnumV7 != nil {
			if err := emitCollectionEnumLoadV8(
				e, instr, stackDepth, abi, importPatches, false,
			); err != nil {
				return err
			}
			return nil
		}
		if instr.CollectionOptionalV4 != nil {
			if err := emitCollectionOptionalLoadV4(
				e, instr, stackDepth, abi, importPatches, false,
			); err != nil {
				return err
			}
			return nil
		}
		if instr.ArgSlots <= 0 ||
			len(instr.CollectionSlotOffsets) != instr.ArgSlots ||
			instr.CollectionStride < 8 {
			return fmt.Errorf("x64 backend: invalid collection load layout")
		}
		if err := pop(3); err != nil {
			return err
		}
		e.PopRdx()
		e.PopRcx()
		e.PopRax()
		e.CmpEdxEcx()
		failPatches := []int{e.JaeRel32()}
		e.ImulRdxImm32(instr.CollectionStride)
		e.AddRaxRdx()
		e.MovRdiRax()
		for _, offset := range instr.CollectionLiveOffsets {
			if offset > instr.CollectionStride-8 {
				return fmt.Errorf("x64 backend: collection live offset out of range")
			}
			e.MovRaxFromRdiDisp(int32(offset))
			e.TestRaxRax()
			failPatches = append(failPatches, e.JzRel32())
		}
		for _, offset := range instr.CollectionSlotOffsets {
			if offset > instr.CollectionStride-8 {
				return fmt.Errorf("x64 backend: collection slot offset out of range")
			}
			e.MovRaxFromRdiDisp(int32(offset))
			e.PushRax()
			push(1)
		}
		doneAt := e.JmpRel32()
		failOff := len(e.Buf)
		if err := abi.EmitExit(
			e,
			1,
			(*stackDepth)-instr.ArgSlots,
			importPatches,
		); err != nil {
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
	case ir.IRCollectionSwap, ir.IRCollectionTransfer, ir.IRCollectionSlotLive:
		if !instr.RequiresMemDomain || !fn.RequiresMemDomain ||
			instr.MemoryDomainLocal != fn.MemoryDomainLocal ||
			instr.AllocatorAuthorityLocal != fn.AllocatorAuthorityLocal {
			return fmt.Errorf("x64 backend: collection access lacks its memory binding")
		}
		popped, pushed, _ := ir.StackEffect(&instr)
		if err := pop(popped); err != nil {
			return err
		}
		emit := emitCollectionSwap
		switch instr.Kind {
		case ir.IRCollectionTransfer:
			emit = emitCollectionTransfer
		case ir.IRCollectionSlotLive:
			emit = emitCollectionSlotLive
		}
		if err := emit(e, instr, (*stackDepth), abi, importPatches); err != nil {
			return err
		}
		push(pushed)
	case ir.IRCollectionDropPrefix:
		if !instr.RequiresMemDomain || !fn.RequiresMemDomain ||
			instr.MemoryDomainLocal != fn.MemoryDomainLocal ||
			instr.AllocatorAuthorityLocal != fn.AllocatorAuthorityLocal {
			return fmt.Errorf("x64 backend: collection prefix drop lacks its memory binding")
		}
		if err := validateFlatHeapCollectionLayout(instr); err != nil {
			return err
		}
		if err := pop(1); err != nil {
			return err
		}
		if err := emitCollectionDropContentsV1(
			e, instr, (*stackDepth)+1, abi, callPatches, importPatches,
		); err != nil {
			return err
		}
		e.PopRax()
	case ir.IRCollectionTakeV1:
		if err := emitCollectionTakeV1(
			e,
			instr,
			stackDepth,
			abi,
			importPatches,
		); err != nil {
			return err
		}
	case ir.IRCollectionPutV1:
		if err := emitCollectionPutV1(
			e,
			instr,
			stackDepth,
			abi,
			callPatches,
			importPatches,
		); err != nil {
			return err
		}
	case ir.IRIndexStoreI32, ir.IRIndexStoreU8, ir.IRIndexStoreU16:
		if err := pop(4); err != nil {
			return err
		}
		e.PopR8()
		e.PopRdx()
		e.PopRcx()
		e.PopRax()
		failAt := -1
		if !instr.BoundsProven {
			e.CmpEdxEcx()
			failAt = e.JaeRel32()
		} else if instr.ProofID == "" {
			return fmt.Errorf("x64 backend: unchecked index store missing proof id")
		}
		if instr.Kind == ir.IRIndexStoreI32 {
			e.ShlRdxImm8(2)
		} else if instr.Kind == ir.IRIndexStoreU16 {
			e.ShlRdxImm8(1)
		}
		e.AddRaxRdx()
		if instr.Kind == ir.IRIndexStoreI32 {
			e.MovMem32RaxPtrR8d()
		} else if instr.Kind == ir.IRIndexStoreU16 {
			e.MovMem16RaxPtrR8w()
		} else {
			e.MovMem8RaxPtrR8b()
		}
		if failAt < 0 {
			return nil
		}
		doneAt := e.JmpRel32()
		failOff := len(e.Buf)
		if err := abi.EmitExit(e, 1, (*stackDepth), importPatches); err != nil {
			return err
		}
		doneOff := len(e.Buf)
		if err := x64.PatchRel32(e.Buf, failAt, failOff); err != nil {
			return err
		}
		if err := x64.PatchRel32(e.Buf, doneAt, doneOff); err != nil {
			return err
		}
	case ir.IRIslandNew:
		if err := abi.EmitIslandNew(e, stackDepth, opt, importPatches); err != nil {
			return err
		}
	case ir.IRIslandMakeSliceU8,
		ir.IRIslandMakeSliceU16,
		ir.IRIslandMakeSliceI32:
		if err := abi.EmitIslandMakeSlice(e, instr.Kind, stackDepth, opt, importPatches); err != nil {
			return err
		}
	case ir.IRIslandFree:
		if err := validateAnnotatedIslandRelease(instr); err != nil {
			return err
		}
		if err := abi.EmitIslandFree(e, stackDepth, opt, importPatches); err != nil {
			return err
		}
	case ir.IRIslandReset:
		if err := abi.EmitIslandReset(e, stackDepth, opt, importPatches); err != nil {
			return err
		}
	}
	return nil
}
