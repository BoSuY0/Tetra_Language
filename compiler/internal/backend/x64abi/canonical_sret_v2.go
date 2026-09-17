package x64abi

import (
	"fmt"

	"tetra_language/compiler/internal/backend/x64"
	"tetra_language/compiler/internal/backend/x64obj"
	"tetra_language/compiler/internal/callabi"
	"tetra_language/compiler/internal/ir"
)

func ValidateCanonicalSRetV2(params, results int) error {
	if params < 0 || results <= callabi.LinuxX64RegisterReturnSlotLimitV2 ||
		results > callabi.LinuxX64PhysicalResultSlotLimitV2 ||
		params >= callabi.LinuxX64TotalPhysicalSlotLimitV2-results {
		return fmt.Errorf("x64: canonical SRet v2 has invalid slot counts %d -> %d", params, results)
	}
	return nil
}

func emitCanonicalSRetCallV2(
	e *x64.Emitter, instr ir.IRInstr, depth *int, patches *[]x64obj.CallPatch,
) error {
	if err := ValidateCanonicalSRetV2(instr.ArgSlots, instr.RetSlots); err != nil {
		return err
	}
	extra := 0
	if instr.ArgSlots > 5 {
		extra = instr.ArgSlots - 5
	}
	// The call stack and the frame start are both 16-byte aligned. The frame
	// follows outgoing stack arguments and never overlaps the input operands.
	frameOffset := (extra*8 + 15) &^ 15
	frameBytes := (instr.RetSlots*8 + 15) &^ 15
	reserve := frameOffset + frameBytes + (*depth%2)*8
	e.SubRspImm32(int32(reserve))
	for index := 0; index < instr.ArgSlots; index++ {
		source := int32(reserve + 8*(instr.ArgSlots-1-index))
		switch index {
		case 0:
			e.MovRsiFromRspDisp(source)
		case 1:
			e.MovRdxFromRspDisp(source)
		case 2:
			e.MovRcxFromRspDisp(source)
		case 3:
			e.MovR8FromRspDisp(source)
		case 4:
			e.MovR9FromRspDisp(source)
		default:
			e.MovRaxFromRspDisp(source)
			e.MovMem64RspDispRax(int32(8 * (index - 5)))
		}
	}
	e.LeaRdiRspDisp(int32(frameOffset))
	at := e.CallRel32()
	*patches = append(*patches, x64obj.CallPatch{At: at, Name: instr.Name})
	// Materialize ordinary stack-IR results below the frame first. Reading an
	// ascending frame while pushing directly over it can overwrite unread slots.
	for index := 0; index < instr.RetSlots; index++ {
		e.MovRaxFromRspDisp(int32(frameOffset + 16*index))
		e.PushRax()
	}
	// Move the temporary stack results upward in reverse address order, then
	// retire the call frame and argument operands without losing parent values.
	shift := reserve + instr.ArgSlots*8
	for index := instr.RetSlots - 1; index >= 0; index-- {
		e.MovRaxFromRspDisp(int32(index * 8))
		e.MovMem64RspDispRax(int32(shift + index*8))
	}
	e.AddRspImm32(int32(shift))
	*depth += instr.RetSlots - instr.ArgSlots
	return nil
}
