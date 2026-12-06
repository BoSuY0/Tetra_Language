package x64core

import (
	"fmt"
	"math"

	"tetra_language/compiler/internal/backend/x64"
	"tetra_language/compiler/internal/backend/x64abi"
	"tetra_language/compiler/internal/backend/x64obj"
	"tetra_language/compiler/internal/ir"
)

func validateCollectionSwapLayout(instr ir.IRInstr) error {
	if instr.CollectionStride > math.MaxInt32 || instr.CollectionOptionalV4 != nil ||
		instr.CollectionEnumV7 != nil || instr.CollectionNestedV7 != nil ||
		len(instr.CollectionIslandLeavesV12) != 0 {
		return fmt.Errorf("x64 backend: collection swap requires a flat heap element")
	}
	if err := validateCollectionElementLayoutV1(instr); err != nil {
		return err
	}
	values := uint64(instr.ArgSlots) * 8
	if values+uint64(len(instr.CollectionLiveOffsets))*16 != uint64(instr.CollectionStride) {
		return fmt.Errorf("x64 backend: collection swap record size mismatch")
	}
	for i, slot := range instr.CollectionSlotOffsets {
		if slot != uint32(i)*8 {
			return fmt.Errorf("x64 backend: collection swap value slot mismatch")
		}
	}
	for i, offset := range instr.CollectionValueOffsets {
		token := uint32(values) + uint32(i)*16
		if uint64(offset)+16 > values || instr.CollectionTokenOffsets[i] != token ||
			instr.CollectionLiveOffsets[i] != token+8 {
			return fmt.Errorf("x64 backend: collection swap ownership lane mismatch")
		}
	}
	return nil
}

func emitCollectionSwap(
	e *x64.Emitter,
	instr ir.IRInstr,
	depth int,
	abi x64abi.ABI,
	imports *[]x64obj.ImportPatch,
) error {
	if err := validateCollectionSwapLayout(instr); err != nil {
		return err
	}
	e.PopRdi()
	e.PopRdx()
	e.PopRcx()
	e.PopRax()
	e.CmpEdxEcx()
	fail := []int{e.JaeRel32()}
	e.MovR8Rax()
	e.ImulRdxImm32(instr.CollectionStride)
	e.AddRaxRdx()
	e.MovRsiRax()
	e.MovRdxRdi()
	e.CmpEdxEcx()
	fail = append(fail, e.JaeRel32())
	e.ImulRdxImm32(instr.CollectionStride)
	e.MovRaxR8()
	e.AddRaxRdx()
	e.MovRdiRax()
	for _, offset := range instr.CollectionLiveOffsets {
		e.MovRaxFromRsiDisp(int32(offset))
		e.TestRaxRax()
		fail = append(fail, e.JzRel32())
		e.MovRaxFromRdiDisp(int32(offset))
		e.TestRaxRax()
		fail = append(fail, e.JzRel32())
	}
	// Both records are live. Exchange their values and release state together.
	e.MovEcxImm32(instr.CollectionStride / 8)
	loop := len(e.Buf)
	e.MovRaxFromRsiDisp(0)
	e.MovR8FromRdiDisp(0)
	e.MovMem64RsiPtrR8()
	e.MovMem64RdiDispRax(0)
	e.AddRsiImm32(8)
	e.AddRdiImm32(8)
	e.DecEcx()
	if err := x64.PatchRel32(e.Buf, e.JnzRel32(), loop); err != nil {
		return err
	}
	done := e.JmpRel32()
	for _, branch := range fail {
		if err := x64.PatchRel32(e.Buf, branch, len(e.Buf)); err != nil {
			return err
		}
	}
	if err := abi.EmitExit(e, 1, depth, imports); err != nil {
		return err
	}
	return x64.PatchRel32(e.Buf, done, len(e.Buf))
}
