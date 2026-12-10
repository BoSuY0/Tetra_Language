package x64core

import (
	"encoding/binary"

	"tetra_language/compiler/codegen/backend/x64"
	"tetra_language/compiler/ir/model"
)

func emitVectorBinary(
	e *x64.Emitter, opt x64.CodegenOptions, instr *ir.IRInstr,
	pop func(int) error, push func(int), trap emitScalarTrapV1Func,
) error {
	vector, err := ir.DecodeVectorBinary(instr)
	if err != nil {
		return err
	}
	if err := pop(2 * vector.Lanes); err != nil {
		return err
	}
	var sse41 bool
	packed := !opt.DisableMachinePaths && !opt.KernelCodeModel && !opt.Freestanding
	if packed {
		sse41, err = opt.AllowsIntelSSE41Codegen()
		if err != nil {
			return err
		}
	}
	// Each operand occupies consecutive stack slots in reverse lane order.
	// Write into the left slots and drop the right slots after all loads.
	bits := vector.Kind.Bits()
	lane := 0
	if packed && bits == 32 && vector.Kind.Integer() && vector.Lanes >= 8 {
		lane, err = emitWideVectorPrefix(e, opt, vector)
		if err != nil {
			return err
		}
	}
	for lane < vector.Lanes {
		right := int32(lane * 8)
		left := right + int32(vector.Lanes*8)
		remaining := vector.Lanes - lane
		switch {
		case remaining < 2 || !packed:
			e.MovRaxFromRspDisp(left)
			e.Emit(0x48, 0x8b, 0x8c, 0x24) // mov rcx, [rsp + disp32]
			e.Buf = binary.LittleEndian.AppendUint32(e.Buf, uint32(right))
			op := ir.ScalarInstructionInfo{Op: vector.Op, Kind: vector.Kind, Operands: 2}
			if vector.Kind.Float() {
				emitFloatOperation(e, op)
			} else if err := emitIntegerOperation(e, op, trap); err != nil {
				return err
			}
			e.MovMem64RspDispRax(left)
			lane++
		case bits == 64:
			vectorStackXMM(e, 0, left, false)
			vectorStackXMM(e, 1, right, false)
			emitPackedVectorOp(e, vector, sse41)
			vectorStackXMM(e, 0, left, true)
			lane += 2
		default:
			count := 2
			if remaining >= 4 {
				count = 4
			}
			gatherVectorDWords(e, 0, left, count)
			gatherVectorDWords(e, 1, right, count)
			emitPackedVectorOp(e, vector, sse41)
			scatterVectorDWords(e, left, count)
			lane += count
		}
	}
	e.AddRspImm32(int32(vector.Lanes * 8))
	push(vector.Lanes)
	return nil
}

func emitWideVectorPrefix(
	e *x64.Emitter, opt x64.CodegenOptions, v ir.VectorBinaryInfo,
) (int, error) {
	avx2, err := opt.AllowsIntelAVX2Codegen()
	if err != nil || !avx2 {
		return 0, err
	}
	avx512, err := opt.AllowsIntelAVX512FCodegen()
	if err != nil {
		return 0, err
	}
	op := vectorIntegerOpcode(v.Op)
	lane := 0
	if avx512 {
		for v.Lanes-lane >= 16 {
			e.AVX512FPackedI32Stack(op, int32((lane+v.Lanes)*8), int32(lane*8))
			lane += 16
		}
	}
	for v.Lanes-lane >= 8 {
		e.AVX2PackedI32Stack(op, int32((lane+v.Lanes)*8), int32(lane*8))
		lane += 8
	}
	e.Vzeroupper()
	return lane, nil
}

func vectorStackXMM(e *x64.Emitter, reg byte, disp int32, store bool) {
	opcode := byte(0x6f)
	if store {
		opcode = 0x7f
	}
	e.Emit(0xf3, 0x0f, opcode, 0x84|reg<<3, 0x24) // movdqu xmm, [rsp + disp32]
	e.Buf = binary.LittleEndian.AppendUint32(e.Buf, uint32(disp))
}

func gatherVectorDWords(e *x64.Emitter, reg byte, offset int32, count int) {
	vectorStackXMM(e, reg, offset, false)
	if count == 4 {
		vectorStackXMM(e, 2, offset+16, false)
		e.Emit(0x0f, 0xc6, 0xc2|reg<<3, 0x88) // shufps: low dword of each slot
	} else {
		e.Emit(0x66, 0x0f, 0x70, 0xc0|reg<<3|reg, 0x88) // pshufd
	}
}

func scatterVectorDWords(e *x64.Emitter, offset int32, count int) {
	e.Emit(0x66, 0x0f, 0xef, 0xc9) // pxor xmm1, xmm1
	if count == 4 {
		e.Emit(0x66, 0x0f, 0x6f, 0xd0) // movdqa xmm2, xmm0
		e.SSE2PackedI32Binary(0x6a, 2, 2, 1)
		vectorStackXMM(e, 2, offset+16, true)
	}
	e.SSE2PackedI32Binary(0x62, 0, 0, 1)
	vectorStackXMM(e, 0, offset, true)
}

func emitPackedVectorOp(e *x64.Emitter, v ir.VectorBinaryInfo, sse41 bool) {
	bits := v.Kind.Bits()
	if v.Kind.Float() {
		opcode := [...]byte{ir.ScalarAdd: 0x58, ir.ScalarSub: 0x5c,
			ir.ScalarMul: 0x59, ir.ScalarDiv: 0x5e}
		if bits == 64 {
			e.Emit(0x66)
		}
		e.Emit(0x0f, opcode[v.Op], 0xc1)
		return
	}
	switch v.Op {
	case ir.ScalarMul:
		if sse41 {
			e.SSE41PackedI32Mullo(0, 0, 1)
		} else {
			e.SSE2PackedI32Mullo(0, 0, 1, 3, 4)
		}
	default:
		op := vectorIntegerOpcode(v.Op)
		if bits == 64 {
			switch v.Op {
			case ir.ScalarAdd:
				op = 0xd4 // paddq
			case ir.ScalarSub:
				op = 0xfb // psubq
			}
		}
		e.SSE2PackedI32Binary(op, 0, 0, 1)
	}
	if bits < 32 {
		shift := byte(32 - bits)
		e.Emit(0x66, 0x0f, 0x72, 0xf0, shift) // pslld
		right := byte(0xd0)                   // psrld
		if v.Kind.Signed() {
			right = 0xe0 // psrad
		}
		e.Emit(0x66, 0x0f, 0x72, right, shift)
	}
}

func vectorIntegerOpcode(op ir.ScalarOp) x64.PackedI32Op {
	ops := [...]x64.PackedI32Op{
		ir.ScalarAdd: x64.PackedI32Add, ir.ScalarSub: x64.PackedI32Sub,
		ir.ScalarMul: x64.PackedI32Mul, ir.ScalarAnd: x64.PackedI32And,
		ir.ScalarOr: x64.PackedI32Or, ir.ScalarXor: x64.PackedI32Xor,
	}
	return ops[op]
}
