package wasmcore

import (
	"bytes"

	"tetra_language/compiler/codegen/machine"
	"tetra_language/compiler/ir/model"
)

const columnVectorLocals = 8

func emitColumnVectorPrefix(
	body *bytes.Buffer, data *DataLayout, loop *ir.ColumnVectorLoop,
	base, count, index, address, vectors uint32,
) error {
	if err := loop.Validate(); err != nil {
		return err
	}
	const lanes = 4
	limit := loop.Rows - loop.Rows%lanes
	schedule, ok := machine.ScheduleColumnVector(loop, columnVectorLocals, 0)
	if limit == 0 || !ok || int(loop.Bytes) > len(data.mutable) {
		body.Write([]byte{0x1a, 0x1a}) // drop count and base
		WriteI32Const(body, 0)
		return nil
	}
	local := func(op byte, slot uint32) {
		body.WriteByte(op)
		WriteULEB(body, slot)
	}
	simd := func(opcode uint32) {
		body.WriteByte(0xfd)
		WriteULEB(body, opcode)
	}
	const get, set, tee = 0x20, 0x21, 0x22
	local(set, count)
	local(set, base)
	WriteI32Const(body, 0)
	local(set, index)

	// The vector accesses must stay in the static writable data region.
	// Bound the complete footprint before any vector store.
	local(get, count)
	WriteI32Const(body, loop.Rows)
	body.WriteByte(0x46) // i32.eq
	local(get, base)
	WriteI32Const(body, int32(data.mutableBase()))
	body.Write([]byte{0x4f, 0x71}) // i32.ge_u, i32.and
	local(get, base)
	WriteI32Const(body, int32(data.End()-uint32(loop.Bytes)))
	body.Write([]byte{0x4d, 0x71, 0x04, 0x40}) // i32.le_u, i32.and, if void

	splat := func(step machine.ColumnVectorStep) {
		WriteI32Const(body, step.Value.Imm)
		simd(0x11) // i32x4.splat
		local(set, vectors+uint32(step.Dst))
	}
	for _, constant := range schedule.Constants {
		splat(constant)
	}
	body.Write([]byte{0x03, 0x40}) // loop void
	local(get, base)
	local(get, index)
	WriteI32Const(body, 2)
	body.Write([]byte{0x74, 0x6a}) // i32.shl, i32.add
	local(set, address)
	memarg := func(offset int32) {
		WriteULEB(body, 0) // No alignment guarantee for a static data segment.
		WriteULEB(body, uint32(offset))
	}
	load := func(col ir.ColumnVectorColumn) {
		if col.Width == 4 {
			local(get, address)
			simd(0) // v128.load
			memarg(col.Offset)
			return
		}
		local(get, base)
		local(get, index)
		if col.Width == 2 {
			WriteI32Const(body, 1)
			body.WriteByte(0x74) // i32.shl
		}
		body.WriteByte(0x6a) // i32.add
		if col.Width == 2 {
			if col.Signed {
				simd(0x03) // v128.load16x4_s
			} else {
				simd(0x04) // v128.load16x4_u
			}
			memarg(col.Offset)
			return
		}
		// Read four bytes so the last vector group cannot cross a column.
		simd(0x5c) // v128.load32_zero
		memarg(col.Offset)
		if col.Signed {
			simd(0x87) // i16x8.extend_low_i8x16_s
			simd(0xa7) // i32x4.extend_low_i16x8_s
		} else {
			simd(0x89) // i16x8.extend_low_i8x16_u
			simd(0xa9) // i32x4.extend_low_i16x8_u
		}
	}
	for _, step := range schedule.Steps {
		switch step.Value.Op {
		case ir.ColumnVectorLoad:
			load(loop.Columns[step.Value.Column])
			local(set, vectors+uint32(step.Dst))
		case ir.ColumnVectorConstant:
			splat(step)
		default:
			local(get, vectors+uint32(step.Left))
			local(get, vectors+uint32(step.Right))
			simd(wasmColumnVectorOp(step.Value.Op))
			local(set, vectors+uint32(step.Dst))
		}
	}
	for _, store := range loop.Stores {
		local(get, address)
		local(get, vectors+uint32(schedule.Registers[store.Value]))
		simd(0x0b) // v128.store
		memarg(loop.Columns[store.Column].Offset)
	}
	local(get, index)
	WriteI32Const(body, lanes)
	body.WriteByte(0x6a) // i32.add
	local(tee, index)
	WriteI32Const(body, limit)
	body.Write([]byte{0x47, 0x0d, 0, 0x0b, 0x0b}) // i32.ne, br_if 0, end loop, end if
	local(get, index)
	return nil
}

func wasmColumnVectorOp(op ir.ColumnVectorOp) uint32 {
	switch op {
	case ir.ColumnVectorAdd:
		return 0xae // i32x4.add
	case ir.ColumnVectorSub:
		return 0xb1 // i32x4.sub
	case ir.ColumnVectorMul:
		return 0xb5 // i32x4.mul
	case ir.ColumnVectorAnd:
		return 0x4e // v128.and
	case ir.ColumnVectorOr:
		return 0x50 // v128.or
	case ir.ColumnVectorXor:
		return 0x51 // v128.xor
	}
	panic("invalid WASM column operation")
}
