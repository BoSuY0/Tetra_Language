package x64core

import (
	"fmt"

	"tetra_language/compiler/internal/backend/x64"
	"tetra_language/compiler/internal/backend/x64abi"
	"tetra_language/compiler/internal/backend/x64obj"
	"tetra_language/compiler/internal/ir"
)

func emitCollectionEnumLoadV8(
	e *x64.Emitter, instr ir.IRInstr, depth *int, abi x64abi.ABI,
	imports *[]x64obj.ImportPatch, take bool,
) error {
	if depth == nil || *depth < 3 {
		return fmt.Errorf("enum collection load lacks stack state")
	}
	if err := ir.ValidateCollectionEnumInstructionV7(instr); err != nil {
		return err
	}
	layout := instr.CollectionEnumV7
	if take && len(instr.CollectionTokenLocals) != len(layout.Leaves) {
		return fmt.Errorf("enum collection take lacks guarded token locals")
	}
	baseDepth := *depth - 3
	e.PopRdx()
	e.PopRcx()
	e.PopRax()
	e.CmpEdxEcx()
	fail := []int{e.JaeRel32()}
	e.ImulRdxImm32(instr.CollectionStride)
	e.AddRaxRdx()
	e.MovRdiRax()
	if err := emitCollectionEnumStateV7(e, layout, &fail); err != nil {
		return err
	}
	e.MovRaxFromRdiDisp(int32(layout.FilledOffset))
	e.CmpRaxImm32(1)
	fail = append(fail, e.JnzRel32())
	if len(layout.ValuesV10) != 0 {
		if err := emitCollectionSumLoadV10(e, instr, take); err != nil {
			return err
		}
		if take {
			emitCollectionOptionalClearV4(e, instr)
		}
		if err := emitCollectionOptionalTrapV4(e, fail, baseDepth, abi, imports); err != nil {
			return err
		}
		*depth = baseDepth + instr.ArgSlots
		return nil
	}
	var done []int
	for _, variant := range layout.Cases {
		e.MovRaxFromRdiDisp(0)
		e.CmpRaxImm32(variant.Ordinal)
		other := e.JnzRel32()
		if take {
			for i, leaf := range layout.Leaves {
				if leaf.Ordinal == variant.Ordinal {
					e.MovRaxFromRdiDisp(int32(leaf.TokenOffset))
				} else {
					e.XorEaxEax()
				}
				e.MovMem64RbpDispRax(-int32((instr.CollectionTokenLocals[i] + 1) * 8))
			}
		}
		// No inactive payload word is loaded. Canonical zeros pad short cases.
		for slot := 0; slot < instr.ArgSlots; slot++ {
			if slot <= len(variant.ValueOffsets) {
				e.MovRaxFromRdiDisp(int32(slot * 8))
			} else {
				e.XorEaxEax()
			}
			e.PushRax()
		}
		done = append(done, e.JmpRel32())
		if err := x64.PatchRel32(e.Buf, other, len(e.Buf)); err != nil {
			return err
		}
	}
	fail = append(fail, e.JmpRel32())
	for _, patch := range done {
		if err := x64.PatchRel32(e.Buf, patch, len(e.Buf)); err != nil {
			return err
		}
	}
	if take {
		emitCollectionOptionalClearV4(e, instr)
	}
	if err := emitCollectionOptionalTrapV4(e, fail, baseDepth, abi, imports); err != nil {
		return err
	}
	*depth = baseDepth + instr.ArgSlots
	return nil
}
