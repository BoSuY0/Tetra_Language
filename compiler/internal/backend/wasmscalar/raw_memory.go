package wasmscalar

import (
	"bytes"
	"tetra_language/compiler/internal/ir"
)

func emitRawMemory(body *bytes.Buffer, instr ir.IRInstr) error {
	width, offset, signed, err := ir.DecodeRawAccess(instr)
	if err != nil {
		return err
	}
	var op byte
	if instr.Kind == ir.IRRawLoad {
		switch width {
		case 1:
			op = 0x2d
		case 2:
			op = 0x2f
		case 4:
			op = 0x28
		case 8:
			op = 0x29
		}
		if signed {
			op--
		}
	} else {
		switch width {
		case 1:
			op = 0x3a
		case 2:
			op = 0x3b
		case 4:
			op = 0x36
		case 8:
			op = 0x37
		}
	}
	body.WriteByte(op)
	writeULEB(body, 0) // No alignment guarantee for a raw pointer.
	writeULEB(body, uint32(offset))
	return nil
}
