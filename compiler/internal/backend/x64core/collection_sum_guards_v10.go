package x64core

import (
	"tetra_language/compiler/internal/backend/x64"
	"tetra_language/compiler/internal/ir"
)

func emitCollectionGuardChainV10(
	e *x64.Emitter, guards []ir.CollectionElementGuardV10, locals []int,
) []int {
	var inactive []int
	for _, guard := range guards {
		if locals == nil {
			e.MovRaxFromRdiDisp(int32(guard.Offset))
		} else {
			e.MovRaxFromRbpDisp(-int32((locals[guard.Offset/8] + 1) * 8))
		}
		e.CmpRaxImm32(guard.Expected)
		inactive = append(inactive, e.JnzRel32())
	}
	return inactive
}

func patchCollectionGuardsV10(e *x64.Emitter, branches []int) error {
	for _, branch := range branches {
		if err := x64.PatchRel32(e.Buf, branch, len(e.Buf)); err != nil {
			return err
		}
	}
	return nil
}

func emitCollectionSumTagsV10(
	e *x64.Emitter, layout *ir.CollectionEnumElementV7, locals []int, fail *[]int,
) error {
	for _, tag := range layout.TagsV10 {
		inactive := emitCollectionGuardChainV10(e, tag.Guards, locals)
		if locals == nil {
			e.MovRaxFromRdiDisp(int32(tag.Offset))
		} else {
			e.MovRaxFromRbpDisp(-int32((locals[tag.Offset/8] + 1) * 8))
		}
		e.CmpRaxImm32(int32(tag.CaseCount - 1))
		*fail = append(*fail, e.JaRel32())
		if err := patchCollectionGuardsV10(e, inactive); err != nil {
			return err
		}
	}
	return nil
}

func emitCollectionSumLoadV10(e *x64.Emitter, instr ir.IRInstr, take bool) error {
	layout := instr.CollectionEnumV7
	if take {
		for i, leaf := range layout.Leaves {
			inactive := emitCollectionGuardChainV10(e, ir.CollectionLeafGuardsV10(leaf), nil)
			e.MovRaxFromRdiDisp(int32(leaf.TokenOffset))
			done := e.JmpRel32()
			if err := patchCollectionGuardsV10(e, inactive); err != nil {
				return err
			}
			e.XorEaxEax()
			if err := x64.PatchRel32(e.Buf, done, len(e.Buf)); err != nil {
				return err
			}
			e.MovMem64RbpDispRax(-int32((instr.CollectionTokenLocals[i] + 1) * 8))
		}
	}
	for slot := 0; slot < instr.ArgSlots; slot++ {
		var done []int
		for _, value := range layout.ValuesV10 {
			if value.Offset != uint32(slot)*8 {
				continue
			}
			inactive := emitCollectionGuardChainV10(e, value.Guards, nil)
			e.MovRaxFromRdiDisp(int32(value.Offset))
			done = append(done, e.JmpRel32())
			if err := patchCollectionGuardsV10(e, inactive); err != nil {
				return err
			}
		}
		e.XorEaxEax()
		if err := patchCollectionGuardsV10(e, done); err != nil {
			return err
		}
		e.PushRax()
	}
	return nil
}

func emitCollectionSumPutValuesV10(e *x64.Emitter, instr ir.IRInstr) error {
	layout := instr.CollectionEnumV7
	for _, value := range layout.ValuesV10 {
		if value.Offset == 0 {
			continue
		}
		inactive := emitCollectionGuardChainV10(e, value.Guards, instr.CollectionValueLocals)
		local := instr.CollectionValueLocals[value.Offset/8]
		e.MovRaxFromRbpDisp(-int32((local + 1) * 8))
		e.MovMem64RdiDispRax(int32(value.Offset))
		if err := patchCollectionGuardsV10(e, inactive); err != nil {
			return err
		}
	}
	for i, leaf := range layout.Leaves {
		inactive := emitCollectionGuardChainV10(e, ir.CollectionLeafGuardsV10(leaf),
			instr.CollectionValueLocals)
		e.MovRaxFromRbpDisp(-int32((instr.CollectionTokenLocals[i] + 1) * 8))
		e.MovMem64RdiDispRax(int32(leaf.TokenOffset))
		e.MovRaxImm64(1)
		e.MovMem64RdiDispRax(int32(leaf.LiveOffset))
		if err := patchCollectionGuardsV10(e, inactive); err != nil {
			return err
		}
	}
	return nil
}
