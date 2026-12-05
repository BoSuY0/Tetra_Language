package x64core

import (
	"encoding/binary"
	"fmt"
	"tetra_language/compiler/internal/backend/x64"
	"tetra_language/compiler/internal/ir"
)

func emitRawCopy(e *x64.Emitter, size int32) error {
	if size <= 0 {
		return fmt.Errorf("raw copy requires a positive size")
	}
	e.PopRdx() // Source.
	e.PopRax() // Destination.
	e.PushRsi()
	e.PushRdi()
	e.MovRdiRax()
	e.Emit(0x48, 0x89, 0xd6) // mov rsi, rdx
	e.MovEcxImm32(uint32(size))
	e.CmpRaxRdx()
	forward := scalarBranch(e, 0x86)     // jbe
	e.Emit(0x48, 0x8d, 0x7c, 0x0f, 0xff) // lea rdi, [rdi + rcx - 1]
	e.Emit(0x48, 0x8d, 0x74, 0x0e, 0xff) // lea rsi, [rsi + rcx - 1]
	e.Emit(0xfd, 0xf3, 0xa4, 0xfc)       // std; rep movsb; cld
	done := e.JmpRel32()
	if err := patchScalarRel32(e, forward, len(e.Buf)); err != nil {
		return err
	}
	e.Emit(0xf3, 0xa4) // rep movsb
	if err := patchScalarRel32(e, done, len(e.Buf)); err != nil {
		return err
	}
	e.PopRdi()
	e.PopRsi()
	return nil
}

func emitRawMemory(e *x64.Emitter, instr ir.IRInstr) error {
	width, offset, signed, err := ir.DecodeRawAccess(instr)
	if err != nil {
		return err
	}
	if instr.Kind == ir.IRRawLoad {
		e.PopRax()
		switch width {
		case 1, 2:
			op := byte(0xb6) + byte(width-1) // movzx, byte or word
			if signed {
				op += 8 // movsx
			}
			e.Emit(0x0f, op, 0x80) // eax, [rax+disp32]
		case 4, 8:
			emitOperandWidth(e, width == 8, 0x8b, 0x80)
		}
	} else {
		e.PopRcx()
		e.PopRax()
		switch width {
		case 1:
			e.Emit(0x88, 0x88) // [rax+disp32], cl
		case 2:
			e.Emit(0x66, 0x89, 0x88) // [rax+disp32], cx
		case 4, 8:
			emitOperandWidth(e, width == 8, 0x89, 0x88)
		}
	}
	var displacement [4]byte
	binary.LittleEndian.PutUint32(displacement[:], uint32(offset))
	e.Emit(displacement[:]...)
	if instr.Kind == ir.IRRawLoad {
		e.PushRax()
	}
	return nil
}
