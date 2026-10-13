package x64core

import (
	"fmt"

	"tetra_language/compiler/internal/backend/x64"
	"tetra_language/compiler/internal/backend/x64abi"
	"tetra_language/compiler/internal/backend/x64obj"
	"tetra_language/compiler/internal/ir"
)

// These emitters implement physical transport only. Source admission also
// needs a checked guarded release binding and its verified transfer plan.
// A fresh record is an unfilled slot. A stored none has filled=1 and tag=0.
// A take clears filled, so reading a hole cannot manufacture an absent value.

func emitCollectionOptionalStateV4(
	e *x64.Emitter,
	layout *ir.CollectionOptionalElementV4,
	allowHole bool,
	fail *[]int,
) error {
	e.MovRaxFromRdiDisp(int32(layout.FilledOffset))
	e.TestRaxRax()
	holeAt := e.JzRel32()
	e.CmpRaxImm32(1)
	*fail = append(*fail, e.JnzRel32())
	e.MovRaxFromRdiDisp(int32(layout.TagOffset))
	e.TestRaxRax()
	absentAt := e.JzRel32()
	e.CmpRaxImm32(layout.PresentValue)
	*fail = append(*fail, e.JnzRel32())
	for _, leaf := range layout.Leaves {
		e.MovRaxFromRdiDisp(int32(leaf.LiveOffset))
		e.CmpRaxImm32(1)
		*fail = append(*fail, e.JnzRel32())
	}
	presentDone := e.JmpRel32()
	absentOff := len(e.Buf)
	for _, leaf := range layout.Leaves {
		for _, offset := range []uint32{leaf.TokenOffset, leaf.LiveOffset} {
			e.MovRaxFromRdiDisp(int32(offset))
			e.TestRaxRax()
			*fail = append(*fail, e.JnzRel32())
		}
	}
	absentDone := e.JmpRel32()
	holeOff := len(e.Buf)
	if !allowHole {
		*fail = append(*fail, e.JmpRel32())
	} else {
		e.MovRaxFromRdiDisp(int32(layout.TagOffset))
		e.TestRaxRax()
		*fail = append(*fail, e.JnzRel32())
		for _, leaf := range layout.Leaves {
			for _, offset := range []uint32{leaf.TokenOffset, leaf.LiveOffset} {
				e.MovRaxFromRdiDisp(int32(offset))
				e.TestRaxRax()
				*fail = append(*fail, e.JnzRel32())
			}
		}
	}
	doneOff := len(e.Buf)
	for _, patch := range []struct{ at, target int }{
		{holeAt, holeOff}, {absentAt, absentOff},
		{presentDone, doneOff}, {absentDone, doneOff},
	} {
		if err := x64.PatchRel32(e.Buf, patch.at, patch.target); err != nil {
			return err
		}
	}
	return nil
}

func emitCollectionOptionalClearV4(e *x64.Emitter, instr ir.IRInstr) {
	e.XorEaxEax()
	for offset := uint32(0); offset < instr.CollectionStride; offset += 8 {
		e.MovMem64RdiDispRax(int32(offset))
	}
}

func emitCollectionOptionalTrapV4(
	e *x64.Emitter,
	fail []int,
	depth int,
	abi x64abi.ABI,
	imports *[]x64obj.ImportPatch,
) error {
	doneAt := e.JmpRel32()
	failOff := len(e.Buf)
	if err := abi.EmitExit(e, 1, depth, imports); err != nil {
		return err
	}
	for _, patch := range fail {
		if err := x64.PatchRel32(e.Buf, patch, failOff); err != nil {
			return err
		}
	}
	return x64.PatchRel32(e.Buf, doneAt, len(e.Buf))
}

func emitCollectionOptionalLoadV4(
	e *x64.Emitter,
	instr ir.IRInstr,
	depth *int,
	abi x64abi.ABI,
	imports *[]x64obj.ImportPatch,
	take bool,
) error {
	if depth == nil || *depth < 3 {
		return fmt.Errorf("x64 backend: stack underflow in guarded collection load")
	}
	if err := ir.ValidateCollectionOptionalInstructionV4(instr); err != nil {
		return err
	}
	layout := instr.CollectionOptionalV4
	if take {
		if len(instr.CollectionTokenLocals) != len(layout.Leaves) {
			return fmt.Errorf("x64 backend: guarded collection take token count")
		}
		for _, local := range instr.CollectionTokenLocals {
			if local < 0 {
				return fmt.Errorf("x64 backend: guarded collection take token local")
			}
		}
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
	if err := emitCollectionOptionalStateV4(e, layout, false, &fail); err != nil {
		return err
	}
	e.MovRaxFromRdiDisp(int32(layout.TagOffset))
	e.TestRaxRax()
	absentAt := e.JzRel32()
	if take {
		for index, leaf := range layout.Leaves {
			e.MovRaxFromRdiDisp(int32(leaf.TokenOffset))
			e.MovMem64RbpDispRax(-int32((instr.CollectionTokenLocals[index] + 1) * 8))
		}
	}
	for _, offset := range instr.CollectionSlotOffsets {
		e.MovRaxFromRdiDisp(int32(offset))
		e.PushRax()
	}
	presentDone := e.JmpRel32()
	absentOff := len(e.Buf)
	// Do not read the inactive payload. Construct canonical zero value slots.
	e.XorEaxEax()
	for slot := 0; slot < instr.ArgSlots; slot++ {
		e.PushRax()
	}
	if take {
		for _, local := range instr.CollectionTokenLocals {
			e.MovMem64RbpDispImm(-int32((local+1)*8), 0)
		}
	}
	if err := x64.PatchRel32(e.Buf, absentAt, absentOff); err != nil {
		return err
	}
	if err := x64.PatchRel32(e.Buf, presentDone, len(e.Buf)); err != nil {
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

func emitCollectionOptionalPutV4(
	e *x64.Emitter,
	instr ir.IRInstr,
	depth *int,
	abi x64abi.ABI,
	calls *[]x64obj.CallPatch,
	imports *[]x64obj.ImportPatch,
) error {
	if depth == nil || *depth < 3 || calls == nil {
		return fmt.Errorf("x64 backend: missing guarded collection put state")
	}
	if err := ir.ValidateCollectionOptionalInstructionV4(instr); err != nil {
		return err
	}
	layout := instr.CollectionOptionalV4
	if len(instr.CollectionValueLocals) != instr.ArgSlots ||
		len(instr.CollectionTokenLocals) != len(layout.Leaves) ||
		instr.CollectionAddressLocal < 0 ||
		(!instr.CollectionPutEmptyOnly && (!instr.RequiresMemDomain ||
			instr.MemoryDomainLocal < 0 || instr.AllocatorAuthorityLocal < 0)) {
		return fmt.Errorf("x64 backend: invalid guarded collection put authority")
	}
	used := map[int]bool{instr.CollectionAddressLocal: true}
	for _, local := range append(append([]int(nil), instr.CollectionValueLocals...),
		instr.CollectionTokenLocals...) {
		if local < 0 || used[local] {
			return fmt.Errorf("x64 backend: overlapping guarded collection put locals")
		}
		used[local] = true
	}
	baseDepth := *depth - 3
	e.PopRdx()
	e.PopRcx()
	e.PopRax()
	e.CmpEdxEcx()
	fail := []int{e.JaeRel32()}
	e.ImulRdxImm32(instr.CollectionStride)
	e.AddRaxRdx()
	e.MovMem64RbpDispRax(-int32((instr.CollectionAddressLocal + 1) * 8))
	e.MovRdiRax()
	// Validate both discriminants before retiring any old payload.
	newTag := instr.CollectionValueLocals[instr.ArgSlots-1]
	e.MovRaxFromRbpDisp(-int32((newTag + 1) * 8))
	e.CmpRaxImm32(1)
	fail = append(fail, e.JaRel32())
	if err := emitCollectionOptionalStateV4(e, layout, true, &fail); err != nil {
		return err
	}
	e.MovRaxFromRdiDisp(int32(layout.TagOffset))
	e.TestRaxRax()
	oldAbsent := e.JzRel32()
	if instr.CollectionPutEmptyOnly {
		fail = append(fail, e.JmpRel32())
	} else {
		for _, leaf := range layout.Leaves {
			if err := emitCollectionLeafRuntimeDropV1(e, instr, leaf.ValueOffset,
				leaf.TokenOffset, baseDepth, abi, calls, imports); err != nil {
				return err
			}
		}
	}
	if err := x64.PatchRel32(e.Buf, oldAbsent, len(e.Buf)); err != nil {
		return err
	}
	e.MovRdiFromRbpDisp(-int32((instr.CollectionAddressLocal + 1) * 8))
	e.MovRaxFromRbpDisp(-int32((newTag + 1) * 8))
	e.TestRaxRax()
	newAbsent := e.JzRel32()
	for slot, offset := range instr.CollectionSlotOffsets {
		e.MovRaxFromRbpDisp(-int32((instr.CollectionValueLocals[slot] + 1) * 8))
		e.MovMem64RdiDispRax(int32(offset))
	}
	for index, leaf := range layout.Leaves {
		local := instr.CollectionTokenLocals[index]
		e.MovRaxFromRbpDisp(-int32((local + 1) * 8))
		e.MovMem64RdiDispRax(int32(leaf.TokenOffset))
		e.MovMem64RbpDispImm(-int32((local+1)*8), 0)
		e.MovRaxImm64(1)
		e.MovMem64RdiDispRax(int32(leaf.LiveOffset))
	}
	presentDone := e.JmpRel32()
	absentOff := len(e.Buf)
	emitCollectionOptionalClearV4(e, instr)
	for _, local := range instr.CollectionTokenLocals {
		e.MovMem64RbpDispImm(-int32((local+1)*8), 0)
	}
	if err := x64.PatchRel32(e.Buf, newAbsent, absentOff); err != nil {
		return err
	}
	if err := x64.PatchRel32(e.Buf, presentDone, len(e.Buf)); err != nil {
		return err
	}
	e.MovRaxImm64(1)
	e.MovMem64RdiDispRax(int32(layout.FilledOffset))
	if err := emitCollectionOptionalTrapV4(e, fail, baseDepth, abi, imports); err != nil {
		return err
	}
	*depth = baseDepth
	return nil
}

func emitCollectionOptionalDropContentsV4(
	e *x64.Emitter,
	instr ir.IRInstr,
	depth int,
	abi x64abi.ABI,
	calls *[]x64obj.CallPatch,
	imports *[]x64obj.ImportPatch,
) error {
	if err := ir.ValidateCollectionOptionalInstructionV4(instr); err != nil {
		return err
	}
	if instr.CollectionLengthLocal < 0 || instr.CollectionBaseLocal < 0 ||
		instr.CollectionIndexLocal < 0 || instr.CollectionAddressLocal < 0 ||
		!instr.RequiresMemDomain || instr.MemoryDomainLocal < 0 ||
		instr.AllocatorAuthorityLocal < 0 {
		return fmt.Errorf("x64 backend: invalid guarded collection drop authority")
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
	e.MovRdiRax()
	fail := []int{}
	if err := emitCollectionOptionalStateV4(e, instr.CollectionOptionalV4, true, &fail); err != nil {
		return err
	}
	e.MovRaxFromRdiDisp(int32(instr.CollectionOptionalV4.TagOffset))
	e.TestRaxRax()
	absentAt := e.JzRel32()
	for index := len(instr.CollectionOptionalV4.Leaves) - 1; index >= 0; index-- {
		leaf := instr.CollectionOptionalV4.Leaves[index]
		if err := emitCollectionLeafRuntimeDropV1(e, instr, leaf.ValueOffset,
			leaf.TokenOffset, depth, abi, calls, imports); err != nil {
			return err
		}
	}
	if err := x64.PatchRel32(e.Buf, absentAt, len(e.Buf)); err != nil {
		return err
	}
	e.MovRdiFromRbpDisp(-int32((instr.CollectionAddressLocal + 1) * 8))
	emitCollectionOptionalClearV4(e, instr)
	e.MovRaxFromRbpDisp(-int32((instr.CollectionIndexLocal + 1) * 8))
	e.TestRaxRax()
	lastAt := e.JzRel32()
	e.SubRaxImm32(1)
	e.MovMem64RbpDispRax(-int32((instr.CollectionIndexLocal + 1) * 8))
	loopAt := e.JmpRel32()
	if err := x64.PatchRel32(e.Buf, loopAt, loopOff); err != nil {
		return err
	}
	doneOff := len(e.Buf)
	if err := x64.PatchRel32(e.Buf, doneAt, doneOff); err != nil {
		return err
	}
	if err := x64.PatchRel32(e.Buf, lastAt, doneOff); err != nil {
		return err
	}
	return emitCollectionOptionalTrapV4(e, fail, depth, abi, imports)
}
