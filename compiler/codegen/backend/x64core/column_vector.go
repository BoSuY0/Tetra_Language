package x64core

import (
	"tetra_language/compiler/codegen/backend/x64"
	"tetra_language/compiler/codegen/machine"
	"tetra_language/compiler/ir/model"
)

type columnVectorOps struct {
	lanes  int32
	column func(reg byte, offset int32, store bool)
	extend func(reg, width byte, offset int32, signed bool)
	splat  func(reg byte)
	binary func(op x64.PackedI32Op, dst, left, right byte)
}

func emitColumnVectorPrefix(
	e *x64.Emitter, opt x64.CodegenOptions, loop *ir.ColumnVectorLoop,
) error {
	e.PopRdx()
	e.PopR9()
	e.XorEcxEcx()
	scalar := func() error {
		e.PushRcx()
		return nil
	}
	if err := loop.Validate(); err != nil {
		return err
	}
	if opt.DisableMachinePaths || opt.KernelCodeModel || e.Win64Frame {
		return scalar()
	}
	sse41, err := opt.AllowsIntelSSE41Codegen()
	if err != nil {
		return err
	}
	ops := columnVectorOps{
		lanes: 4, column: e.SSE2PackedI32Column, splat: e.SSE2PackedI32Splat,
		extend: e.SSE2ExtendI32Column,
		binary: func(op x64.PackedI32Op, dst, left, right byte) {
			switch {
			case op == x64.PackedI32Mul && sse41:
				e.SSE41PackedI32Mullo(dst, left, right)
			case op == x64.PackedI32Mul:
				e.SSE2PackedI32Mullo(dst, left, right, 6, 7)
			default:
				e.SSE2PackedI32Binary(op, dst, left, right)
			}
		},
	}
	if sse41 {
		ops.extend = e.SSE41ExtendI32Column
	}
	avx512, err := opt.AllowsIntelAVX512FCodegen()
	if err != nil {
		return err
	}
	avx2, err := opt.AllowsIntelAVX2Codegen()
	if err != nil {
		return err
	}
	switch {
	case avx512 && loop.Rows >= 16:
		ops = columnVectorOps{16, e.AVX512FPackedI32Column, e.AVX512FExtendI32Column,
			e.AVX512FPackedI32Splat,
			e.AVX512FPackedI32Binary}
	case avx2 && loop.Rows >= 8:
		ops = columnVectorOps{8, e.AVX2PackedI32Column, e.AVX2ExtendI32Column, e.AVX2PackedI32Splat,
			e.AVX2PackedI32Binary}
	}
	limit := loop.Rows - loop.Rows%ops.lanes
	if limit == 0 {
		return scalar()
	}
	scratch := 0
	if ops.lanes == 4 && !sse41 {
		scratch = 2
	}
	schedule, ok := machine.ScheduleColumnVector(loop, 8, scratch)
	if !ok {
		return scalar()
	}

	// A different length, null pointer, or unsupported machine path leaves
	// the original scalar loop untouched.
	e.CmpRdxImm32(loop.Rows)
	wrongLength := e.JnzRel32()
	e.MovRaxR9()
	e.TestRaxRax()
	nullBase := e.JzRel32()
	for _, constant := range schedule.Constants {
		e.MovEaxImm32(uint32(constant.Value.Imm))
		ops.splat(constant.Dst)
	}
	head := len(e.Buf)
	for _, step := range schedule.Steps {
		switch step.Value.Op {
		case ir.ColumnVectorLoad:
			col := loop.Columns[step.Value.Column]
			if col.Width == 4 {
				ops.column(step.Dst, col.Offset, false)
			} else {
				ops.extend(step.Dst, col.Width, col.Offset, col.Signed)
			}
		case ir.ColumnVectorConstant:
			e.MovEaxImm32(uint32(step.Value.Imm))
			ops.splat(step.Dst)
		default:
			ops.binary(columnVectorOpcode(step.Value.Op), step.Dst, step.Left, step.Right)
		}
	}
	for _, store := range loop.Stores {
		ops.column(schedule.Registers[store.Value], loop.Columns[store.Column].Offset, true)
	}
	e.AddEcxImm8(byte(ops.lanes))
	e.CmpEcxImm32(limit)
	back := e.JnzRel32()
	if err := x64.PatchRel32(e.Buf, back, head); err != nil {
		return err
	}
	if ops.lanes > 4 {
		e.Vzeroupper()
	}
	tail := len(e.Buf)
	if err := x64.PatchRel32(e.Buf, wrongLength, tail); err != nil {
		return err
	}
	if err := x64.PatchRel32(e.Buf, nullBase, tail); err != nil {
		return err
	}
	e.PushRcx()
	return nil
}

func columnVectorOpcode(op ir.ColumnVectorOp) x64.PackedI32Op {
	switch op {
	case ir.ColumnVectorAdd:
		return x64.PackedI32Add
	case ir.ColumnVectorSub:
		return x64.PackedI32Sub
	case ir.ColumnVectorMul:
		return x64.PackedI32Mul
	case ir.ColumnVectorAnd:
		return x64.PackedI32And
	case ir.ColumnVectorOr:
		return x64.PackedI32Or
	case ir.ColumnVectorXor:
		return x64.PackedI32Xor
	}
	return 0
}
