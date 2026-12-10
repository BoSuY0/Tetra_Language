package x64core

import (
	"encoding/binary"
	"fmt"
	"tetra_language/compiler/codegen/backend/x64"
	"tetra_language/compiler/codegen/machine"
	"tetra_language/compiler/ir/model"
)

func emitRawCopy(e *x64.Emitter, size int32, packed bool) error {
	if size <= 0 {
		return fmt.Errorf("raw copy requires a positive size")
	}
	e.PopRdx() // Source.
	e.PopRax() // Destination.
	if packed && size <= 6*16 && size%16 == 0 {
		emitPackedRawCopy(e, byte(size/16))
		return nil
	}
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

func emitPackedRawCopy(e *x64.Emitter, count byte) {
	// All loads precede all stores, so the same code handles overlap in
	// either direction. The SysV XMM registers used here are volatile.
	for index := range count {
		e.Emit(0xf3, 0x0f, 0x6f, 0x42|index<<3, index*16) // movdqu xmm, [rdx+off]
	}
	for index := range count {
		e.Emit(0xf3, 0x0f, 0x7f, 0x40|index<<3, index*16) // movdqu [rax+off], xmm
	}
}

func emitRawMemory(e *x64.Emitter, instr ir.IRInstr) error {
	reg := nativeRAX
	if instr.Kind == ir.IRRawStore {
		reg = nativeRCX
		e.PopRcx()
	}
	e.PopRax()
	if err := emitRawAccess(e, instr, nativeRAX, reg, false); err != nil {
		return err
	}
	if instr.Kind == ir.IRRawLoad {
		e.PushRax()
	}
	return nil
}

func emitRawAccess(e *x64.Emitter, instr ir.IRInstr, base, reg byte, compact bool) error {
	width, offset, signed, err := ir.DecodeRawAccess(instr)
	if err != nil {
		return err
	}
	load := instr.Kind == ir.IRRawLoad
	if !load && width == 2 {
		e.Emit(0x66)
	}
	if !load && width == 1 && reg&7 >= 4 && reg < 8 && base < 8 {
		e.Emit(0x40) // Address the low byte of the register.
	} else {
		emitRegPrefix(e, reg, base, width == 8)
	}
	if load && width <= 2 {
		opcode := byte(0xb6) + byte(width-1)
		if signed {
			opcode += 8
		}
		e.Emit(0x0f, opcode)
	} else if load {
		e.Emit(0x8b)
	} else if width == 1 {
		e.Emit(0x88)
	} else {
		e.Emit(0x89)
	}
	mode := byte(0x80)
	if compact && offset <= 127 {
		mode = 0x40
		if offset == 0 && base&7 != 5 {
			mode = 0
		}
	}
	e.Emit(mode | (reg&7)<<3 | base&7)
	if base&7 == 4 {
		e.Emit(0x24) // No index in the SIB byte.
	}
	switch mode {
	case 0x40:
		e.Emit(byte(offset))
	case 0x80:
		e.Buf = binary.LittleEndian.AppendUint32(e.Buf, uint32(offset))
	}
	return nil
}

func (f *nativeFrame) emitRawRegisterAccess(op *machine.NativeInstruction) error {
	base := f.getGPR(op.Uses[0], nativeRAX)
	if op.Encoding.Kind == ir.IRRawLoad {
		dst := f.gprHome(op.Defs[0])
		if err := emitRawAccess(f.e, *op.Encoding, base, dst, true); err != nil {
			return err
		}
		f.write(op.Defs[0], dst)
		return nil
	}
	value := f.getGPR(op.Uses[1], nativeRCX)
	return emitRawAccess(f.e, *op.Encoding, base, value, true)
}
