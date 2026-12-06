package linux_x86

import (
	"fmt"

	"tetra_language/compiler/internal/ir"
)

func emitTypedRawAccess(e *emitter, instr ir.IRInstr) error {
	width, offset, signed, err := ir.DecodeRawAccess(instr)
	if err != nil {
		return err
	}
	if width == 8 {
		return fmt.Errorf("64-bit raw access requires a target with a 64-bit integer register")
	}
	if instr.Kind == ir.IRRawLoad {
		e.popEax()
		switch width {
		case 1, 2:
			op := byte(0xb6) + byte(width-1) // movzx, byte or word
			if signed {
				op += 8 // movsx
			}
			e.emit(0x0f, op, 0x80) // eax, [eax+disp32]
		case 4:
			e.emit(0x8b, 0x80)
		}
		e.imm32(uint32(offset))
		e.pushEax()
		return nil
	}
	e.popEcx()
	e.popEax()
	switch width {
	case 1:
		e.emit(0x88, 0x88) // [eax+disp32], cl
	case 2:
		e.emit(0x66, 0x89, 0x88) // [eax+disp32], cx
	case 4:
		e.emit(0x89, 0x88)
	}
	e.imm32(uint32(offset))
	return nil
}
