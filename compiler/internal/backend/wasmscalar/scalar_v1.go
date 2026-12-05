package wasmscalar

import (
	"bytes"
	"encoding/binary"
	"fmt"

	"tetra_language/compiler/internal/ir"
	"tetra_language/compiler/internal/runtimeabi"
)

const (
	I32ValueType = byte(0x7f)
	I64ValueType = byte(0x7e)

	NoTrapImport = ^uint32(0)
)

type Temps struct {
	I32A  uint32
	I32B  uint32
	I32OK uint32
	I64A  uint32
	I64B  uint32
}

func ValueType(kind ir.IRScalarKindV1) byte {
	if kind == ir.IRScalarI64V1 {
		return I64ValueType
	}
	return I32ValueType
}

func Types(kinds []ir.IRScalarKindV1, slots int) []byte {
	out := make([]byte, slots)
	for slot := 0; slot < slots; slot++ {
		kind := ir.IRScalarI32V1
		if slot < len(kinds) {
			kind = kinds[slot]
		}
		out[slot] = ValueType(kind)
	}
	return out
}

func HasDivisionTrap(instrs []ir.IRInstr) bool {
	for _, instr := range instrs {
		switch instr.Kind {
		case ir.IRScalar:
			info, _ := ir.DecodeScalar(&instr)
			if info.CanTrap() {
				return true
			}
		case ir.IRDivI32, ir.IRModI32, ir.IRDivI64, ir.IRModI64,
			ir.IRDivU32, ir.IRModU32:
			return true
		}
	}
	return false
}

func NeedsI64Temps(instrs []ir.IRInstr) bool {
	for _, instr := range instrs {
		switch instr.Kind {
		case ir.IRScalar:
			info, _ := ir.DecodeScalar(&instr)
			if info.Kind.Bits() == 64 {
				return true
			}
		case ir.IRDivI64, ir.IRModI64, ir.IRI32FromI64Optional,
			ir.IRU32FromI64Optional:
			return true
		}
	}
	return false
}

func StackEffect(instr ir.IRInstr) (int, int, bool) {
	switch instr.Kind {
	case ir.IRRawLoad:
		return 1, 1, true
	case ir.IRRawStore, ir.IRRawCopy:
		return 2, 0, true
	case ir.IRScalar:
		info, err := ir.DecodeScalar(&instr)
		return info.Operands, 1, err == nil
	case ir.IRConstI64, ir.IRConstU32:
		return 0, 1, true
	case ir.IRAddI64, ir.IRSubI64, ir.IRMulI64, ir.IRDivI64, ir.IRModI64,
		ir.IRCmpEqI64, ir.IRCmpLtI64, ir.IRCmpGtI64, ir.IRCmpGeI64,
		ir.IRCmpLeI64, ir.IRCmpNeI64,
		ir.IRAddU32, ir.IRSubU32, ir.IRMulU32, ir.IRDivU32, ir.IRModU32,
		ir.IRCmpEqU32, ir.IRCmpLtU32, ir.IRCmpGtU32, ir.IRCmpGeU32,
		ir.IRCmpLeU32, ir.IRCmpNeU32:
		return 2, 1, true
	case ir.IRNegI64, ir.IRTestBitI64, ir.IRI64FromI32, ir.IRI64FromU32:
		return 1, 1, true
	case ir.IRI32FromI64Optional, ir.IRI32FromU32Optional,
		ir.IRU32FromI32Optional, ir.IRU32FromI64Optional:
		return 1, 2, true
	}
	return 0, 0, false
}

func Emit(
	body *bytes.Buffer,
	instr ir.IRInstr,
	trapImport uint32,
	temps Temps,
	pop func(int, string) error,
	push func(int),
) (bool, error) {
	if body == nil {
		return false, fmt.Errorf("wasm scalar v1: missing body")
	}
	switch instr.Kind {
	case ir.IRRawCopy:
		if instr.Imm <= 0 {
			return true, fmt.Errorf("raw copy requires a positive size")
		}
		if err := pop(2, "raw copy"); err != nil {
			return true, err
		}
		writeI32Const(body, instr.Imm)
		body.Write([]byte{0xfc, 0x0a, 0, 0}) // memory.copy
	case ir.IRRawLoad, ir.IRRawStore:
		pops, pushes, _ := StackEffect(instr)
		if err := pop(pops, "raw memory access"); err != nil {
			return true, err
		}
		if err := emitRawMemory(body, instr); err != nil {
			return true, err
		}
		push(pushes)
	case ir.IRScalar:
		info, err := ir.DecodeScalar(&instr)
		if err != nil {
			return true, err
		}
		if err := pop(info.Operands, "scalar"); err != nil {
			return true, err
		}
		if err := emitScalar(body, info, trapImport, temps); err != nil {
			return true, err
		}
		push(1)
	case ir.IRConstI64:
		WriteI64Const(body, int64(instr.Imm64))
		push(1)
	case ir.IRConstU32:
		writeI32Const(body, int32(uint32(instr.Imm64)))
		push(1)
	case ir.IRAddI64, ir.IRSubI64, ir.IRMulI64:
		if err := pop(2, "scalar_i64_binary"); err != nil {
			return true, err
		}
		op := map[ir.IRInstrKind]byte{
			ir.IRAddI64: 0x7c,
			ir.IRSubI64: 0x7d,
			ir.IRMulI64: 0x7e,
		}[instr.Kind]
		body.WriteByte(op)
		push(1)
	case ir.IRNegI64:
		if err := pop(1, "neg_i64"); err != nil {
			return true, err
		}
		WriteI64Const(body, -1)
		body.WriteByte(0x7e) // i64.mul
		push(1)
	case ir.IRDivI32, ir.IRModI32:
		if err := pop(2, "signed_i32_divrem"); err != nil {
			return true, err
		}
		if err := emitSignedI32DivRem(body, instr.Kind == ir.IRModI32, trapImport, temps); err != nil {
			return true, err
		}
		push(1)
	case ir.IRDivI64, ir.IRModI64:
		if err := pop(2, "signed_i64_divrem"); err != nil {
			return true, err
		}
		if err := emitSignedI64DivRem(body, instr.Kind == ir.IRModI64, trapImport, temps); err != nil {
			return true, err
		}
		push(1)
	case ir.IRAddU32, ir.IRSubU32, ir.IRMulU32:
		if err := pop(2, "scalar_u32_binary"); err != nil {
			return true, err
		}
		op := map[ir.IRInstrKind]byte{
			ir.IRAddU32: 0x6a,
			ir.IRSubU32: 0x6b,
			ir.IRMulU32: 0x6c,
		}[instr.Kind]
		body.WriteByte(op)
		push(1)
	case ir.IRDivU32, ir.IRModU32:
		if err := pop(2, "unsigned_i32_divrem"); err != nil {
			return true, err
		}
		if err := emitUnsignedI32DivRem(body, instr.Kind == ir.IRModU32, trapImport, temps); err != nil {
			return true, err
		}
		push(1)
	case ir.IRCmpEqI64, ir.IRCmpLtI64, ir.IRCmpGtI64,
		ir.IRCmpGeI64, ir.IRCmpLeI64, ir.IRCmpNeI64:
		if err := pop(2, "compare_i64"); err != nil {
			return true, err
		}
		op := map[ir.IRInstrKind]byte{
			ir.IRCmpEqI64: 0x51,
			ir.IRCmpNeI64: 0x52,
			ir.IRCmpLtI64: 0x53,
			ir.IRCmpGtI64: 0x55,
			ir.IRCmpLeI64: 0x57,
			ir.IRCmpGeI64: 0x59,
		}[instr.Kind]
		body.WriteByte(op)
		push(1)
	case ir.IRCmpEqU32, ir.IRCmpLtU32, ir.IRCmpGtU32,
		ir.IRCmpGeU32, ir.IRCmpLeU32, ir.IRCmpNeU32:
		if err := pop(2, "compare_u32"); err != nil {
			return true, err
		}
		op := map[ir.IRInstrKind]byte{
			ir.IRCmpEqU32: 0x46,
			ir.IRCmpNeU32: 0x47,
			ir.IRCmpLtU32: 0x49,
			ir.IRCmpGtU32: 0x4b,
			ir.IRCmpLeU32: 0x4d,
			ir.IRCmpGeU32: 0x4f,
		}[instr.Kind]
		body.WriteByte(op)
		push(1)
	case ir.IRTestBitI64:
		if instr.Imm < 0 || instr.Imm > 63 {
			return true, fmt.Errorf("wasm scalar v1: bit index %d out of range", instr.Imm)
		}
		if err := pop(1, "test_bit_i64"); err != nil {
			return true, err
		}
		WriteI64Const(body, int64(uint64(1)<<uint(instr.Imm)))
		body.WriteByte(0x83) // i64.and
		body.WriteByte(0x50) // i64.eqz
		body.WriteByte(0x45) // i32.eqz
		push(1)
	case ir.IRI64FromI32:
		if err := pop(1, "i64_from_i32"); err != nil {
			return true, err
		}
		body.WriteByte(0xac) // i64.extend_i32_s
		push(1)
	case ir.IRI64FromU32:
		if err := pop(1, "i64_from_u32"); err != nil {
			return true, err
		}
		body.WriteByte(0xad) // i64.extend_i32_u
		push(1)
	case ir.IRI32FromI64Optional, ir.IRI32FromU32Optional,
		ir.IRU32FromI32Optional, ir.IRU32FromI64Optional:
		if err := pop(1, "optional_scalar_conversion"); err != nil {
			return true, err
		}
		emitOptionalConversion(body, instr.Kind, temps)
		push(2)
	default:
		return false, nil
	}
	return true, nil
}

func emitTrap(body *bytes.Buffer, trapImport uint32) error {
	if trapImport == NoTrapImport {
		return fmt.Errorf(
			"wasm scalar v1: division site is missing tetra.runtime.scalar_trap_v1 import",
		)
	}
	writeI32Const(body, int32(runtimeabi.ScalarTrapIntegerDivideByZeroV1))
	body.WriteByte(0x10) // call
	writeULEB(body, trapImport)
	body.WriteByte(0x00) // unreachable post-call guard
	return nil
}

func emitZeroGuard(body *bytes.Buffer, local uint32, isI64 bool, trapImport uint32) error {
	localGet(body, local)
	if isI64 {
		body.WriteByte(0x50) // i64.eqz
	} else {
		body.WriteByte(0x45) // i32.eqz
	}
	body.WriteByte(0x04) // if
	body.WriteByte(0x40) // empty block type
	if err := emitTrap(body, trapImport); err != nil {
		return err
	}
	body.WriteByte(0x0b)
	return nil
}

func emitSignedI32DivRem(body *bytes.Buffer, remainder bool, trapImport uint32, temps Temps) error {
	localSet(body, temps.I32B)
	localSet(body, temps.I32A)
	if err := emitZeroGuard(body, temps.I32B, false, trapImport); err != nil {
		return err
	}
	localGet(body, temps.I32A)
	writeI32Const(body, -1<<31)
	body.WriteByte(0x46)
	localGet(body, temps.I32B)
	writeI32Const(body, -1)
	body.WriteByte(0x46)
	body.WriteByte(0x71) // i32.and
	body.WriteByte(0x04) // if (result i32)
	body.WriteByte(I32ValueType)
	if remainder {
		writeI32Const(body, 0)
	} else {
		writeI32Const(body, -1<<31)
	}
	body.WriteByte(0x05) // else
	localGet(body, temps.I32A)
	localGet(body, temps.I32B)
	if remainder {
		body.WriteByte(0x6f) // i32.rem_s
	} else {
		body.WriteByte(0x6d) // i32.div_s
	}
	body.WriteByte(0x0b)
	return nil
}

func emitUnsignedI32DivRem(
	body *bytes.Buffer,
	remainder bool,
	trapImport uint32,
	temps Temps,
) error {
	localSet(body, temps.I32B)
	localSet(body, temps.I32A)
	if err := emitZeroGuard(body, temps.I32B, false, trapImport); err != nil {
		return err
	}
	localGet(body, temps.I32A)
	localGet(body, temps.I32B)
	if remainder {
		body.WriteByte(0x70) // i32.rem_u
	} else {
		body.WriteByte(0x6e) // i32.div_u
	}
	return nil
}

func emitSignedI64DivRem(body *bytes.Buffer, remainder bool, trapImport uint32, temps Temps) error {
	localSet(body, temps.I64B)
	localSet(body, temps.I64A)
	if err := emitZeroGuard(body, temps.I64B, true, trapImport); err != nil {
		return err
	}
	localGet(body, temps.I64A)
	WriteI64Const(body, -1<<63)
	body.WriteByte(0x51) // i64.eq
	localGet(body, temps.I64B)
	WriteI64Const(body, -1)
	body.WriteByte(0x51)
	body.WriteByte(0x71) // i32.and
	body.WriteByte(0x04) // if (result i64)
	body.WriteByte(I64ValueType)
	if remainder {
		WriteI64Const(body, 0)
	} else {
		WriteI64Const(body, -1<<63)
	}
	body.WriteByte(0x05) // else
	localGet(body, temps.I64A)
	localGet(body, temps.I64B)
	if remainder {
		body.WriteByte(0x81) // i64.rem_s
	} else {
		body.WriteByte(0x7f) // i64.div_s
	}
	body.WriteByte(0x0b)
	return nil
}

func emitOptionalConversion(body *bytes.Buffer, kind ir.IRInstrKind, temps Temps) {
	inputI64 := kind == ir.IRI32FromI64Optional || kind == ir.IRU32FromI64Optional
	inputLocal := temps.I32A
	if inputI64 {
		inputLocal = temps.I64A
	}
	localSet(body, inputLocal)

	switch kind {
	case ir.IRI32FromI64Optional:
		localGet(body, inputLocal)
		WriteI64Const(body, -1<<31)
		body.WriteByte(0x59) // i64.ge_s
		localGet(body, inputLocal)
		WriteI64Const(body, 1<<31-1)
		body.WriteByte(0x57) // i64.le_s
		body.WriteByte(0x71)
	case ir.IRI32FromU32Optional:
		localGet(body, inputLocal)
		writeI32Const(body, 1<<31-1)
		body.WriteByte(0x4d) // i32.le_u
	case ir.IRU32FromI32Optional:
		localGet(body, inputLocal)
		writeI32Const(body, 0)
		body.WriteByte(0x4e) // i32.ge_s
	case ir.IRU32FromI64Optional:
		localGet(body, inputLocal)
		WriteI64Const(body, 0)
		body.WriteByte(0x59) // i64.ge_s
		localGet(body, inputLocal)
		WriteI64Const(body, int64(^uint32(0)))
		body.WriteByte(0x57) // i64.le_s
		body.WriteByte(0x71)
	}
	localSet(body, temps.I32OK)

	localGet(body, inputLocal)
	if inputI64 {
		body.WriteByte(0xa7) // i32.wrap_i64
	}
	writeI32Const(body, 0)
	localGet(body, temps.I32OK)
	body.WriteByte(0x1b) // select candidate or canonical zero
	localGet(body, temps.I32OK)
}

func WriteI64Const(dst *bytes.Buffer, value int64) {
	dst.WriteByte(0x42)
	writeSLEB64(dst, value)
}

func writeI32Const(dst *bytes.Buffer, value int32) {
	dst.WriteByte(0x41)
	writeSLEB64(dst, int64(value))
}

func localGet(dst *bytes.Buffer, index uint32) {
	dst.WriteByte(0x20)
	writeULEB(dst, index)
}

func localSet(dst *bytes.Buffer, index uint32) {
	dst.WriteByte(0x21)
	writeULEB(dst, index)
}

func writeULEB(dst *bytes.Buffer, value uint32) {
	var encoded [binary.MaxVarintLen32]byte
	n := binary.PutUvarint(encoded[:], uint64(value))
	dst.Write(encoded[:n])
}

func writeSLEB64(dst *bytes.Buffer, value int64) {
	for {
		b := byte(value & 0x7f)
		value >>= 7
		signSet := (b & 0x40) != 0
		done := (value == 0 && !signSet) || (value == -1 && signSet)
		if !done {
			b |= 0x80
		}
		dst.WriteByte(b)
		if done {
			return
		}
	}
}
