package x64abi

import (
	"tetra_language/compiler/internal/backend/x64"
	"tetra_language/compiler/internal/backend/x64obj"
	"tetra_language/compiler/internal/callabi"
	"tetra_language/compiler/internal/ir"
)

const maxCallReturnSlots = callabi.LinuxX64RegisterReturnSlotLimitV2

func UsesCallerReturnBuffer(returnSlots int) bool {
	return returnSlots > maxCallReturnSlots
}

func CallerReturnBufferLocalOffset(fn ir.IRFunc) int32 {
	return -int32((fn.LocalSlots + 1) * 8)
}

const allocationLengthTrapExitCode int32 = 2
const maxI32AllocationBytes int32 = 1<<31 - 1

func makeSliceMaxElements(kind ir.IRInstrKind) int32 {
	switch kind {
	case ir.IRMakeSliceU16, ir.IRIslandMakeSliceU16:
		return maxI32AllocationBytes / 2
	case ir.IRMakeSliceI32, ir.IRIslandMakeSliceI32:
		return maxI32AllocationBytes / 4
	default:
		return maxI32AllocationBytes
	}
}

func makeSliceNeedsOverflowGuard(kind ir.IRInstrKind) bool {
	return makeSliceMaxElements(kind) != maxI32AllocationBytes
}

type ABI interface {
	SpillParams(e *x64.Emitter, fn ir.IRFunc)

	EmitCall(
		e *x64.Emitter,
		instr ir.IRInstr,
		stackDepth *int,
		callPatches *[]x64obj.CallPatch,
	) error
	EmitWriteStdout(
		e *x64.Emitter,
		stackDepth *int,
		importPatches *[]x64obj.ImportPatch,
	) error
	EmitWriteStderr(
		e *x64.Emitter,
		stackDepth *int,
		importPatches *[]x64obj.ImportPatch,
	) error
	EmitExit(
		e *x64.Emitter,
		code int32,
		stackSlots int,
		importPatches *[]x64obj.ImportPatch,
	) error

	EmitAllocBytes(
		e *x64.Emitter,
		stackDepth *int,
		opt x64.CodegenOptions,
		importPatches *[]x64obj.ImportPatch,
	) error
	EmitReleaseAllocation(
		e *x64.Emitter,
		stackDepth *int,
		opt x64.CodegenOptions,
		importPatches *[]x64obj.ImportPatch,
	) error
	EmitMakeSlice(
		e *x64.Emitter,
		kind ir.IRInstrKind,
		stackDepth *int,
		opt x64.CodegenOptions,
		importPatches *[]x64obj.ImportPatch,
	) error

	EmitIslandNew(
		e *x64.Emitter,
		stackDepth *int,
		opt x64.CodegenOptions,
		importPatches *[]x64obj.ImportPatch,
	) error
	EmitIslandMakeSlice(
		e *x64.Emitter,
		kind ir.IRInstrKind,
		stackDepth *int,
		opt x64.CodegenOptions,
		importPatches *[]x64obj.ImportPatch,
	) error
	EmitIslandFree(
		e *x64.Emitter,
		stackDepth *int,
		opt x64.CodegenOptions,
		importPatches *[]x64obj.ImportPatch,
	) error
	EmitIslandReset(
		e *x64.Emitter,
		stackDepth *int,
		opt x64.CodegenOptions,
		importPatches *[]x64obj.ImportPatch,
	) error
}
