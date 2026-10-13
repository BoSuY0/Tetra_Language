package x64core

import (
	"fmt"

	"tetra_language/compiler/internal/backend/x64"
	"tetra_language/compiler/internal/backend/x64abi"
	"tetra_language/compiler/internal/backend/x64obj"
	"tetra_language/compiler/internal/ir"
	"tetra_language/compiler/internal/runtimeabi"
)

func collectionDropLeafOrdinalV7(instr ir.IRInstr, ordinal int) int {
	if instr.CollectionNestedV7 != nil {
		return len(instr.CollectionLiveOffsets) - 1 - ordinal
	}
	return ordinal
}

func collectionNestedChildV7(
	instr ir.IRInstr, value, token uint32,
) *ir.CollectionNestedRecordV7 {
	if instr.CollectionNestedV7 == nil {
		return nil
	}
	for i, offset := range instr.CollectionTokenOffsets {
		if offset == token && i < len(instr.CollectionValueOffsets) &&
			instr.CollectionValueOffsets[i] == value && i < len(instr.CollectionNestedV7.Children) {
			return instr.CollectionNestedV7.Children[i]
		}
	}
	return nil
}

// A child backing owner enters release before its descendants, but finishes
// only after their reverse-order walk. The parent record stays accessible
// throughout that walk. No allocation or alternate release authority is made.
func emitCollectionNestedLeafDropV7(
	e *x64.Emitter, instr ir.IRInstr, value, token uint32,
	child *ir.CollectionNestedRecordV7, depth int, abi x64abi.ABI,
	calls *[]x64obj.CallPatch, imports *[]x64obj.ImportPatch,
) error {
	if child == nil || child.FrameLocal < 0 || instr.CollectionAddressLocal < 0 ||
		!instr.RequiresMemDomain || instr.MemoryDomainLocal < 0 || instr.AllocatorAuthorityLocal < 0 {
		return fmt.Errorf("x64 backend: nested owner lacks a checked drop frame")
	}
	for phase, symbol := range []string{
		runtimeabi.MemoryRuntimeDropBeginV2Symbol,
		runtimeabi.MemoryRuntimeDropFinishV2Symbol,
	} {
		e.MovRdiFromRbpDisp(-int32((instr.CollectionAddressLocal + 1) * 8))
		e.MovRaxFromRdiDisp(int32(token))
		e.MovRsiRax()
		e.MovRaxFromRdiDisp(int32(value))
		e.MovRdiRax()
		e.MovRaxFromRbpDisp(-int32((instr.MemoryDomainLocal + 1) * 8))
		e.MovRdxRax()
		e.MovRaxFromRbpDisp(-int32((instr.AllocatorAuthorityLocal + 1) * 8))
		e.MovRcxRax()
		if depth%2 != 0 {
			e.SubRspImm32(8)
		}
		at := e.CallRel32()
		*calls = append(*calls, x64obj.CallPatch{At: at, Name: symbol})
		if depth%2 != 0 {
			e.AddRspImm32(8)
		}
		e.TestRaxRax()
		ok := e.JzRel32()
		if err := abi.EmitExit(e, memoryV2AllocationTrapExitCode, depth, imports); err != nil {
			return err
		}
		if err := x64.PatchRel32(e.Buf, ok, len(e.Buf)); err != nil {
			return err
		}
		if phase != 0 {
			continue
		}
		e.MovRdiFromRbpDisp(-int32((instr.CollectionAddressLocal + 1) * 8))
		e.MovRaxFromRdiDisp(int32(value))
		e.MovMem64RbpDispRax(-int32((child.FrameLocal + 1) * 8))
		e.MovRaxFromRdiDisp(int32(value + 8))
		e.MovMem64RbpDispRax(-int32((child.FrameLocal + 2) * 8))
		nested := ir.IRInstr{
			Kind: ir.IRDropOwned, ArgSlots: len(child.SlotOffsets),
			CollectionStride: child.Stride, CollectionSlotOffsets: child.SlotOffsets,
			CollectionValueOffsets: child.ValueOffsets, CollectionTokenOffsets: child.TokenOffsets,
			CollectionLiveOffsets: child.LiveOffsets, CollectionOptionalV4: child.OptionalV4,
			CollectionEnumV7:    child.EnumV7,
			CollectionNestedV7:  child.NestedV7,
			CollectionBaseLocal: child.FrameLocal, CollectionLengthLocal: child.FrameLocal + 1,
			CollectionIndexLocal: child.FrameLocal + 2, CollectionAddressLocal: child.FrameLocal + 3,
			RequiresMemDomain: true, MemoryDomainLocal: instr.MemoryDomainLocal,
			AllocatorAuthorityLocal: instr.AllocatorAuthorityLocal,
		}
		if err := emitCollectionNestedContentsV7(e, nested, depth, abi, calls, imports); err != nil {
			return err
		}
	}
	return nil
}

// Base and length are already saved in this record's four-word frame. Those
// words are separate from every ancestor and sibling frame.
func emitCollectionNestedContentsV7(
	e *x64.Emitter, instr ir.IRInstr, depth int, abi x64abi.ABI,
	calls *[]x64obj.CallPatch, imports *[]x64obj.ImportPatch,
) error {
	if err := validateCollectionElementLayoutV1(instr); err != nil {
		return err
	}
	if instr.CollectionEnumV7 != nil {
		return emitCollectionNestedEnumContentsV8(e, instr, depth, abi, calls, imports)
	}
	e.MovRaxFromRbpDisp(-int32((instr.CollectionLengthLocal + 1) * 8))
	e.TestRaxRax()
	empty := e.JleRel32()
	e.SubRaxImm32(1)
	e.MovMem64RbpDispRax(-int32((instr.CollectionIndexLocal + 1) * 8))
	loop := len(e.Buf)
	emitCollectionElementAddressV1(e, instr)
	fail := []int{}
	absent := -1
	if instr.CollectionOptionalV4 != nil {
		if err := ir.ValidateCollectionOptionalInstructionV4(instr); err != nil {
			return err
		}
		e.MovRdiRax()
		if err := emitCollectionOptionalStateV4(e, instr.CollectionOptionalV4, true, &fail); err != nil {
			return err
		}
		e.MovRaxFromRdiDisp(int32(instr.CollectionOptionalV4.TagOffset))
		e.TestRaxRax()
		absent = e.JzRel32()
	}
	for i := len(instr.CollectionLiveOffsets) - 1; i >= 0; i-- {
		e.MovRdiFromRbpDisp(-int32((instr.CollectionAddressLocal + 1) * 8))
		e.MovRaxFromRdiDisp(int32(instr.CollectionLiveOffsets[i]))
		e.TestRaxRax()
		hole := e.JzRel32()
		e.CmpRaxImm32(1)
		fail = append(fail, e.JnzRel32())
		if err := emitCollectionLeafRuntimeDropV1(e, instr, instr.CollectionValueOffsets[i],
			instr.CollectionTokenOffsets[i], depth, abi, calls, imports); err != nil {
			return err
		}
		e.MovRdiFromRbpDisp(-int32((instr.CollectionAddressLocal + 1) * 8))
		e.XorEaxEax()
		e.MovMem64RdiDispRax(int32(instr.CollectionTokenOffsets[i]))
		e.MovMem64RdiDispRax(int32(instr.CollectionLiveOffsets[i]))
		if err := x64.PatchRel32(e.Buf, hole, len(e.Buf)); err != nil {
			return err
		}
	}
	if absent >= 0 {
		if err := x64.PatchRel32(e.Buf, absent, len(e.Buf)); err != nil {
			return err
		}
		e.MovRdiFromRbpDisp(-int32((instr.CollectionAddressLocal + 1) * 8))
		emitCollectionOptionalClearV4(e, instr)
	}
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
