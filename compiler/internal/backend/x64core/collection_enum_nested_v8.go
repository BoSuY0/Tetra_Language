package x64core

import (
	"tetra_language/compiler/internal/backend/x64"
	"tetra_language/compiler/internal/backend/x64abi"
	"tetra_language/compiler/internal/backend/x64obj"
	"tetra_language/compiler/internal/ir"
)

// A nested backing drop has already saved its header in this private frame.
// The guarded element walk neither loads a parent stack value nor allocates.
func emitCollectionNestedEnumContentsV8(
	e *x64.Emitter, instr ir.IRInstr, depth int, abi x64abi.ABI,
	calls *[]x64obj.CallPatch, imports *[]x64obj.ImportPatch,
) error {
	if err := ir.ValidateCollectionEnumInstructionV7(instr); err != nil {
		return err
	}
	e.MovRaxFromRbpDisp(-int32((instr.CollectionLengthLocal + 1) * 8))
	e.TestRaxRax()
	empty := e.JleRel32()
	e.SubRaxImm32(1)
	e.MovMem64RbpDispRax(-int32((instr.CollectionIndexLocal + 1) * 8))
	loop := len(e.Buf)
	emitCollectionElementAddressV1(e, instr)
	fail := []int{}
	if err := emitCollectionEnumDropLeavesV7(e, instr, depth, &fail, abi, calls, imports); err != nil {
		return err
	}
	e.MovRdiFromRbpDisp(-int32((instr.CollectionAddressLocal + 1) * 8))
	emitCollectionOptionalClearV4(e, instr)
	e.MovRaxFromRbpDisp(-int32((instr.CollectionIndexLocal + 1) * 8))
	e.TestRaxRax()
	last := e.JzRel32()
	e.SubRaxImm32(1)
	e.MovMem64RbpDispRax(-int32((instr.CollectionIndexLocal + 1) * 8))
	back := e.JmpRel32()
	if err := x64.PatchRel32(e.Buf, back, loop); err != nil {
		return err
	}
	for _, patch := range []int{empty, last} {
		if err := x64.PatchRel32(e.Buf, patch, len(e.Buf)); err != nil {
			return err
		}
	}
	return emitCollectionOptionalTrapV4(e, fail, depth, abi, imports)
}
