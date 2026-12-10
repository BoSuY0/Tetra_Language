package wasmcore

import (
	"bytes"

	"tetra_language/compiler/ir/model"
)

type wasmVectorLocals struct {
	column                         uint32
	lanes32, lanes64, vectorResult uint32
}

func emitVectorBinary(body *bytes.Buffer, info ir.VectorBinaryInfo, locals wasmVectorLocals) {
	bits := info.Kind.Bits()
	base := locals.lanes32
	if bits == 64 {
		base = locals.lanes64
	}
	// Keep lane types on the operand stack as integer bit patterns. Only the
	// arithmetic itself interprets the floating-point lanes.
	for i := 2*info.Lanes - 1; i >= 0; i-- {
		body.WriteByte(0x21) // local.set
		WriteULEB(body, base+uint32(i))
	}
	extract, replace := wasmVectorLaneOps(bits, info.Kind.Signed())
	width := 128 / bits
	for start := 0; start < info.Lanes; start += width {
		size := min(width, info.Lanes-start)
		for side := range 2 {
			body.Write([]byte{0xfd, 0x0c}) // v128.const
			body.Write(make([]byte, 16))
			for i := 0; i < size; i++ {
				body.WriteByte(0x20)
				WriteULEB(body, base+uint32(side*info.Lanes+start+i))
				body.Write([]byte{0xfd, replace, byte(i)})
			}
		}
		body.WriteByte(0xfd)
		WriteULEB(body, wasmVectorBinaryOp(info))
		body.WriteByte(0x21)
		WriteULEB(body, locals.vectorResult)
		for i := 0; i < size; i++ {
			body.WriteByte(0x20)
			WriteULEB(body, locals.vectorResult)
			body.Write([]byte{0xfd, extract, byte(i)})
		}
	}
}

func wasmVectorLaneOps(bits int, signed bool) (extract, replace byte) {
	switch bits {
	case 8:
		if signed {
			return 0x15, 0x17
		}
		return 0x16, 0x17
	case 16:
		if signed {
			return 0x18, 0x1a
		}
		return 0x19, 0x1a
	case 32:
		return 0x1b, 0x1c
	default:
		return 0x1d, 0x1e
	}
}

func wasmVectorBinaryOp(info ir.VectorBinaryInfo) uint32 {
	if info.Kind.Float() {
		base := uint32(0xe4) // f32x4.add
		if info.Kind.Bits() == 64 {
			base = 0xf0 // f64x2.add
		}
		return base + uint32(info.Op-ir.ScalarAdd)
	}
	switch info.Op {
	case ir.ScalarAnd:
		return 0x4e
	case ir.ScalarOr:
		return 0x50
	case ir.ScalarXor:
		return 0x51
	}
	width := uint32(info.Kind.Bits())
	// i8x16.add, i16x8.add, i32x4.add, i64x2.add.
	base := uint32(0x6e)
	for width > 8 {
		base += 0x20
		width /= 2
	}
	switch info.Op {
	case ir.ScalarSub:
		return base + 3
	case ir.ScalarMul:
		return base + 7
	default:
		return base
	}
}
