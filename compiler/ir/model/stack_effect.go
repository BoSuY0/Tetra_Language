package ir

// StackEffect returns the stack slots read and written by an instruction.
// The caller supplies the number of return slots for IRReturn.
func StackEffect(instr *IRInstr) (pop int, push int, known bool) {
	switch instr.Kind {
	case IRInlineAssembly:
		return instr.ArgSlots, instr.RetSlots, instr.Assembly != nil
	case IRColumnVectorPrefix:
		return 2, 1, true
	case IRVectorBinary:
		info, err := DecodeVectorBinary(instr)
		return 2 * info.Lanes, info.Lanes, err == nil
	case IRDeviceOperation:
		return DeviceOperation(DeviceOp(instr.Imm64))
	case IRRawLoad:
		return 1, 1, true
	case IRRawStore, IRRawCopy, IRZeroize:
		return 2, 0, true
	case IRScalar:
		info, err := DecodeScalar(instr)
		return info.Operands, 1, err == nil
	case IRWrite:
		return 2, 0, true
	case IRStrLit:
		return 0, 2, true
	case IRConstI32, IRConstI64, IRConstU32, IRLoadLocal, IRLoadGlobal,
		IRLocalAddr:
		return 0, 1, true
	case IRStoreLocal, IRStoreGlobal:
		return 1, 0, true
	case IRAddI32, IRSubI32, IRCmpEqI32, IRCmpEqI64, IRCmpLtI32,
		IRMulI32, IRDivI32, IRModI32, IRCmpGtI32,
		IRCmpGeI32, IRCmpLeI32, IRCmpNeI32,
		IRAddI64, IRSubI64, IRMulI64, IRDivI64, IRModI64,
		IRCmpLtI64, IRCmpGtI64, IRCmpGeI64, IRCmpLeI64,
		IRCmpNeI64, IRAddU32, IRSubU32, IRMulU32,
		IRDivU32, IRModU32, IRCmpEqU32, IRCmpLtU32,
		IRCmpGtU32, IRCmpGeU32, IRCmpLeU32, IRCmpNeU32:
		return 2, 1, true
	case IRNegI32, IRNegI64, IRTestBitI64,
		IRI64FromI32, IRI64FromU32:
		return 1, 1, true
	case IRI32FromI64Optional, IRI32FromU32Optional,
		IRU32FromI32Optional, IRU32FromI64Optional:
		return 1, 2, true
	case IRCall:
		return instr.ArgSlots, instr.RetSlots, true
	case IRLabel, IRJmp:
		return 0, 0, true
	case IRJmpIfZero:
		return 1, 0, true
	case IRReturn, IRTrap:
		return 0, 0, true
	case IRMemoryV2Init:
		return 0, 1, true
	case IRMemoryV2ProcessBinding:
		return 0, 2, true
	case IRAllocBytes, IRIslandNew, IRScopedBufferAlloc:
		return 1, 1, true
	case IRMakeSliceU8, IRMakeSliceU16, IRMakeSliceI32,
		IRCollectionMakeV1,
		IRStackSliceU8, IRStackSliceU16, IRStackSliceI32,
		IRRegionMakeSliceU8, IRRegionMakeSliceU16, IRRegionMakeSliceI32:
		return 1, 2, true
	case IRRegionEnter, IRRegionReset:
		return 0, 0, true
	case IRRawSliceFromParts:
		return instr.RawSliceInputSlots(), 2, true
	case IRSliceWindow:
		return 4, 2, true
	case IRSlicePrefix, IRSliceSuffix:
		return 3, 2, true
	case IRIndexLoadI32, IRIndexLoadU8, IRIndexLoadU16,
		IRIndexLoadI32Unchecked, IRIndexLoadU8Unchecked, IRIndexLoadU16Unchecked:
		return 3, 1, true
	case IRCollectionLoadV1:
		return 3, instr.ArgSlots, instr.ArgSlots > 0
	case IRCollectionTakeV1:
		return 3, instr.ArgSlots, instr.ArgSlots > 0
	case IRCollectionPutV1:
		return 3, 0, true
	case IRCollectionSwap:
		return 4, 0, true
	case IRCollectionTransfer:
		return 7, 0, true
	case IRCollectionDropPrefix:
		return 1, 0, true
	case IRCollectionSlotLive:
		return 3, 1, true
	case IRIndexStoreI32, IRIndexStoreU8, IRIndexStoreU16:
		return 4, 0, true
	case IRIslandMakeSliceU8, IRIslandMakeSliceU16, IRIslandMakeSliceI32:
		return 2, 2, true
	case IRIslandReset:
		return 1, 1, true
	case IRIslandFree:
		return 1, 0, true
	case IRDropOwned:
		return 1, 1, true
	case IRReleaseAllocation, IRScopedBufferDrop:
		return 1, 0, true
	case IRCapIO, IRCapMem, IRSymAddr:
		return 0, 1, true
	case IRShadowStackToken:
		return 1, 1, true
	case IRMemReadI32, IRMemReadU8, IRMemReadPtr, IRMmioReadI32,
		IRAtomicLoadPtr, IRAtomicLoadI32, IRAtomicLoadI64,
		IRAtomicLoadI8, IRAtomicLoadI16:
		return 2, 1, true
	case IRMemWriteI32,
		IRMemWriteU8,
		IRMemWritePtr,
		IRMemWriteArchPtr,
		IRPtrAdd,
		IRMmioWriteI32,
		IRCtxSwitch,
		IRAtomicStorePtr,
		IRAtomicExchangePtr,
		IRAtomicFetchAddPtr,
		IRAtomicFetchSubPtr,
		IRAtomicFetchAndPtr,
		IRAtomicFetchOrPtr,
		IRAtomicFetchXorPtr,
		IRAtomicStoreI32,
		IRAtomicExchangeI32,
		IRAtomicFetchAddI32,
		IRAtomicFetchSubI32,
		IRAtomicFetchAndI32,
		IRAtomicFetchOrI32,
		IRAtomicFetchXorI32,
		IRAtomicStoreI64,
		IRAtomicExchangeI64,
		IRAtomicFetchAddI64,
		IRAtomicFetchSubI64,
		IRAtomicFetchAndI64,
		IRAtomicFetchOrI64,
		IRAtomicFetchXorI64,
		IRAtomicStoreI8,
		IRAtomicExchangeI8,
		IRAtomicFetchAddI8,
		IRAtomicFetchSubI8,
		IRAtomicFetchAndI8,
		IRAtomicFetchOrI8,
		IRAtomicFetchXorI8,
		IRAtomicStoreI16,
		IRAtomicExchangeI16,
		IRAtomicFetchAddI16,
		IRAtomicFetchSubI16,
		IRAtomicFetchAndI16,
		IRAtomicFetchOrI16,
		IRAtomicFetchXorI16:
		return 3, 1, true
	case IRAtomicCompareExchangePtr,
		IRAtomicCompareExchangeI32,
		IRAtomicCompareExchangeI64,
		IRAtomicCompareExchangeI8,
		IRAtomicCompareExchangeI16:
		return 4, 1, true
	case IRMemReadI32Offset, IRMemReadU8Offset, IRMemReadPtrOffset:
		return 3, 1, true
	case IRMemWriteI32Offset,
		IRMemWriteU8Offset,
		IRMemWritePtrOffset,
		IRMemWriteArchPtrOffset:
		return 4, 1, true
	case IRAtomicFenceSeqCst, IRAtomicFenceRelaxed, IRAtomicFenceAcquire,
		IRAtomicFenceRelease, IRAtomicFenceAcqRel:
		return 0, 0, true
	case IRMemoryRawAllocateV1:
		return 5, 8, true
	case IRMemoryRawBorrowV1:
		return 5, 1, true
	case IRMemorySliceU8BorrowV1:
		return 2, 1, true
	case IRMemoryRawAllocatorV1:
		return 1, 2, true
	case IRMemoryRawAllocatorDropV1:
		return 2, 0, true
	case IRMemoryRawFreeV1:
		return 6, 6, true
	case IRMemoryRawFreeErrorV1:
		return 1, 1, true
	case IRMemoryRawDropV1:
		return 5, 0, true
	default:
		return 0, 0, false
	}
}
