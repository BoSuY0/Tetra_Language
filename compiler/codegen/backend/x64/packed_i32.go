package x64

import "encoding/binary"

// PackedI32Op identifies the shared SSE, VEX, and EVEX integer opcode.
type PackedI32Op byte

const (
	PackedI32Add PackedI32Op = 0xfe
	PackedI32Sub PackedI32Op = 0xfa
	PackedI32Mul PackedI32Op = 0x40
	PackedI32And PackedI32Op = 0xdb
	PackedI32Or  PackedI32Op = 0xeb
	PackedI32Xor PackedI32Op = 0xef
)

// All packed column methods use vector registers 0 through 7 and the
// address [r9 + rcx*4 + disp32]. The allocation does not require alignment.
func (e *Emitter) SSE2PackedI32Column(reg byte, offset int32, store bool) {
	e.Emit(0xf3, 0x41, 0x0f, packedColumnOpcode(store), packedColumnModRM(reg), 0x89)
	e.emitPackedColumnDisplacement(offset)
}

func (e *Emitter) SSE2PackedI32Splat(reg byte) {
	e.Emit(0x66, 0x0f, 0x6e, packedRegisterModRM(reg, 0))
	e.pshufd(reg, reg, 0)
}

func (e *Emitter) SSE2PackedI32Binary(op PackedI32Op, dst, left, right byte) {
	if dst != left {
		e.Emit(0x66, 0x0f, 0x6f, packedRegisterModRM(dst, left))
	}
	e.Emit(0x66, 0x0f, byte(op), packedRegisterModRM(dst, right))
}

func (e *Emitter) SSE41PackedI32Mullo(dst, left, right byte) {
	if dst != left {
		e.Emit(0x66, 0x0f, 0x6f, packedRegisterModRM(dst, left))
	}
	e.requireISA(EmittedISARequirementIntelSSE41)
	e.Emit(0x66, 0x0f, 0x38, 0x40, packedRegisterModRM(dst, right))
}

// Mullo uses the low 32 bits of the unsigned products. These bits also
// match signed wrapping multiplication. Only the even lanes multiply
// directly, so move the odd lanes and interleave the two sets of results.
func (e *Emitter) SSE2PackedI32Mullo(dst, left, right, oddLeft, oddRight byte) {
	e.pshufd(oddLeft, left, 0xf5)
	e.pshufd(oddRight, right, 0xf5)
	e.SSE2PackedI32Binary(0xf4, oddLeft, oddLeft, oddRight) // pmuludq
	e.SSE2PackedI32Binary(0xf4, dst, left, right)
	e.pshufd(oddLeft, oddLeft, 0x88)
	e.pshufd(dst, dst, 0x88)
	e.SSE2PackedI32Binary(0x62, dst, dst, oddLeft) // punpckldq
}

func (e *Emitter) pshufd(dst, src, order byte) {
	e.Emit(0x66, 0x0f, 0x70, packedRegisterModRM(dst, src), order)
}

func packedColumnOpcode(store bool) byte {
	if store {
		return 0x7f
	}
	return 0x6f
}

func packedColumnModRM(reg byte) byte { return 0x84 | reg<<3 }

func packedRegisterModRM(dst, src byte) byte { return 0xc0 | dst<<3 | src }

func (e *Emitter) emitPackedColumnDisplacement(offset int32) {
	e.Buf = binary.LittleEndian.AppendUint32(e.Buf, uint32(offset))
}
