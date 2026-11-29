package x64core

import (
	"fmt"

	"tetra_language/compiler/internal/backend/x64"
	"tetra_language/compiler/internal/backend/x64abi"
	"tetra_language/compiler/internal/backend/x64obj"
	"tetra_language/compiler/internal/ir"
)

// Only the tag, filled bit, tokens and live flags are inspected here. No
// inactive payload word is loaded. Case zero is distinct from an empty slot.
func emitCollectionEnumStateV7(
	e *x64.Emitter, layout *ir.CollectionEnumElementV7, fail *[]int,
) error {
	e.MovRaxFromRdiDisp(int32(layout.FilledOffset))
	e.TestRaxRax()
	hole := e.JzRel32()
	e.CmpRaxImm32(1)
	*fail = append(*fail, e.JnzRel32())
	if len(layout.Cases) != 0 {
		e.MovRaxFromRdiDisp(0)
		e.CmpRaxImm32(int32(len(layout.Cases) - 1))
		*fail = append(*fail, e.JaRel32())
	}
	if err := emitCollectionSumTagsV10(e, layout, nil, fail); err != nil {
		return err
	}
	for _, leaf := range layout.Leaves {
		inactive := emitCollectionGuardChainV10(e, ir.CollectionLeafGuardsV10(leaf), nil)
		e.MovRaxFromRdiDisp(int32(leaf.LiveOffset))
		e.CmpRaxImm32(1)
		*fail = append(*fail, e.JnzRel32())
		done := e.JmpRel32()
		if err := patchCollectionGuardsV10(e, inactive); err != nil {
			return err
		}
		for _, offset := range []uint32{leaf.TokenOffset, leaf.LiveOffset} {
			e.MovRaxFromRdiDisp(int32(offset))
			e.TestRaxRax()
			*fail = append(*fail, e.JnzRel32())
		}
		if err := x64.PatchRel32(e.Buf, done, len(e.Buf)); err != nil {
			return err
		}
	}
	filledDone := e.JmpRel32()
	if err := x64.PatchRel32(e.Buf, hole, len(e.Buf)); err != nil {
		return err
	}
	valueBytes := uint32(8)
	if len(layout.Cases) == 0 {
		valueBytes = layout.ValueBytes
	}
	for offset := uint32(0); offset < valueBytes; offset += 8 {
		e.MovRaxFromRdiDisp(int32(offset))
		e.TestRaxRax()
		*fail = append(*fail, e.JnzRel32())
	}
	for _, leaf := range layout.Leaves {
		for _, offset := range []uint32{leaf.TokenOffset, leaf.LiveOffset} {
			e.MovRaxFromRdiDisp(int32(offset))
			e.TestRaxRax()
			*fail = append(*fail, e.JnzRel32())
		}
	}
	return x64.PatchRel32(e.Buf, filledDone, len(e.Buf))
}

func emitCollectionEnumDropLeavesV7(
	e *x64.Emitter, instr ir.IRInstr, depth int, fail *[]int,
	abi x64abi.ABI, calls *[]x64obj.CallPatch, imports *[]x64obj.ImportPatch,
) error {
	layout := instr.CollectionEnumV7
	e.MovRdiFromRbpDisp(-int32((instr.CollectionAddressLocal + 1) * 8))
	if err := emitCollectionEnumStateV7(e, layout, fail); err != nil {
		return err
	}
	e.MovRaxFromRdiDisp(int32(layout.FilledOffset))
	e.TestRaxRax()
	hole := e.JzRel32()
	for index := len(layout.Leaves) - 1; index >= 0; index-- {
		leaf := layout.Leaves[index]
		e.MovRdiFromRbpDisp(-int32((instr.CollectionAddressLocal + 1) * 8))
		inactive := emitCollectionGuardChainV10(e, ir.CollectionLeafGuardsV10(leaf), nil)
		if instr.CollectionPutEmptyOnly {
			*fail = append(*fail, e.JmpRel32())
		} else if err := emitCollectionLeafRuntimeDropV1(e, instr, leaf.ValueOffset,
			leaf.TokenOffset, depth, abi, calls, imports); err != nil {
			return err
		}
		if err := patchCollectionGuardsV10(e, inactive); err != nil {
			return err
		}
	}
	return x64.PatchRel32(e.Buf, hole, len(e.Buf))
}

func emitCollectionEnumPutV7(
	e *x64.Emitter, instr ir.IRInstr, depth *int, abi x64abi.ABI,
	calls *[]x64obj.CallPatch, imports *[]x64obj.ImportPatch,
) error {
	if depth == nil || *depth < 3 || calls == nil {
		return fmt.Errorf("enum put lacks stack state")
	}
	if err := ir.ValidateCollectionEnumInstructionV7(instr); err != nil {
		return err
	}
	layout := instr.CollectionEnumV7
	if len(instr.CollectionValueLocals) != instr.ArgSlots ||
		len(instr.CollectionTokenLocals) != len(layout.Leaves) || instr.CollectionAddressLocal < 0 ||
		(!instr.CollectionPutEmptyOnly && (!instr.RequiresMemDomain ||
			instr.MemoryDomainLocal < 0 || instr.AllocatorAuthorityLocal < 0)) {
		return fmt.Errorf("enum put lacks checked authority")
	}
	used := map[int]bool{instr.CollectionAddressLocal: true}
	for _, local := range append(append([]int(nil), instr.CollectionValueLocals...),
		instr.CollectionTokenLocals...) {
		if local < 0 || used[local] {
			return fmt.Errorf("enum put aliases guarded transport locals")
		}
		used[local] = true
	}
	baseDepth := *depth - 3
	*depth = baseDepth
	e.PopRdx()
	e.PopRcx()
	e.PopRax()
	e.CmpEdxEcx()
	fail := []int{e.JaeRel32()}
	e.ImulRdxImm32(instr.CollectionStride)
	e.AddRaxRdx()
	e.MovMem64RbpDispRax(-int32((instr.CollectionAddressLocal + 1) * 8))
	tagLocal := instr.CollectionValueLocals[0]
	if len(layout.Cases) != 0 {
		e.MovRaxFromRbpDisp(-int32((tagLocal + 1) * 8))
		e.CmpRaxImm32(int32(len(layout.Cases) - 1))
		fail = append(fail, e.JaRel32())
	}
	if err := emitCollectionSumTagsV10(e, layout, instr.CollectionValueLocals, &fail); err != nil {
		return err
	}
	// A non-active source token must be zero before any old owner is retired.
	for i, leaf := range layout.Leaves {
		inactive := emitCollectionGuardChainV10(e, ir.CollectionLeafGuardsV10(leaf),
			instr.CollectionValueLocals)
		active := e.JmpRel32()
		if err := patchCollectionGuardsV10(e, inactive); err != nil {
			return err
		}
		e.MovRaxFromRbpDisp(-int32((instr.CollectionTokenLocals[i] + 1) * 8))
		e.TestRaxRax()
		fail = append(fail, e.JnzRel32())
		if err := x64.PatchRel32(e.Buf, active, len(e.Buf)); err != nil {
			return err
		}
	}
	if err := emitCollectionEnumDropLeavesV7(
		e, instr, baseDepth, &fail, abi, calls, imports,
	); err != nil {
		return err
	}
	e.MovRdiFromRbpDisp(-int32((instr.CollectionAddressLocal + 1) * 8))
	emitCollectionOptionalClearV4(e, instr)
	e.MovRaxFromRbpDisp(-int32((tagLocal + 1) * 8))
	e.MovMem64RdiDispRax(0)
	if len(layout.ValuesV10) != 0 {
		if err := emitCollectionSumPutValuesV10(e, instr); err != nil {
			return err
		}
	} else {
		for _, variant := range layout.Cases {
			e.MovRaxFromRbpDisp(-int32((tagLocal + 1) * 8))
			e.CmpRaxImm32(variant.Ordinal)
			other := e.JnzRel32()
			for _, offset := range variant.ValueOffsets {
				local := instr.CollectionValueLocals[offset/8]
				e.MovRaxFromRbpDisp(-int32((local + 1) * 8))
				e.MovMem64RdiDispRax(int32(offset))
			}
			for i, leaf := range layout.Leaves {
				if leaf.Ordinal != variant.Ordinal {
					continue
				}
				e.MovRaxFromRbpDisp(-int32((instr.CollectionTokenLocals[i] + 1) * 8))
				e.MovMem64RdiDispRax(int32(leaf.TokenOffset))
				e.MovRaxImm64(1)
				e.MovMem64RdiDispRax(int32(leaf.LiveOffset))
			}
			if err := x64.PatchRel32(e.Buf, other, len(e.Buf)); err != nil {
				return err
			}
		}
	}
	for _, local := range instr.CollectionTokenLocals {
		e.MovMem64RbpDispImm(-int32((local+1)*8), 0)
	}
	e.MovRaxImm64(1)
	e.MovMem64RdiDispRax(int32(layout.FilledOffset))
	return emitCollectionOptionalTrapV4(e, fail, baseDepth, abi, imports)
}

func emitCollectionEnumDropContentsV7(
	e *x64.Emitter, instr ir.IRInstr, depth int, abi x64abi.ABI,
	calls *[]x64obj.CallPatch, imports *[]x64obj.ImportPatch,
) error {
	if err := ir.ValidateCollectionEnumInstructionV7(instr); err != nil {
		return err
	}
	if instr.CollectionLengthLocal < 0 || instr.CollectionBaseLocal < 0 ||
		instr.CollectionIndexLocal < 0 || instr.CollectionAddressLocal < 0 ||
		!instr.RequiresMemDomain || instr.MemoryDomainLocal < 0 || instr.AllocatorAuthorityLocal < 0 {
		return fmt.Errorf("enum collection drop lacks checked authority")
	}
	if collectionLeaflessEnumV15(instr) {
		// No element owns a leaf: the backing release is a flat free.
		return nil
	}
	e.MovRaxFromRspDisp(0)
	e.MovMem64RbpDispRax(-int32((instr.CollectionBaseLocal + 1) * 8))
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
