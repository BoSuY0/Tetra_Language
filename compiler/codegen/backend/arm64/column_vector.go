package arm64

import (
	"tetra_language/compiler/codegen/machine"
	"tetra_language/compiler/ir/model"
)

func (f *frame) columnVectorPrefix(op *machine.NativeInstruction) error {
	loop := op.Encoding.ColumnVector
	if err := loop.Validate(); err != nil {
		return err
	}
	const lanes = 4
	limit := loop.Rows - loop.Rows%lanes
	schedule, ok := machine.ScheduleColumnVector(loop, 8, 0)
	if limit == 0 || !ok || f.p.config.Target == "aarch64-freestanding" {
		f.put(op.Defs[0], xzr)
		return nil
	}

	// Use v0-v7. The function's scalar register allocator does not use them.
	p := f.p
	f.read(op.Uses[0], t0) // Base.
	f.read(op.Uses[1], t1) // Logical length.
	p.constant(t2, 0)      // First row not processed.
	p.constant(t4, uint64(loop.Rows))
	p.compare(t1, t4, 1<<31)
	wrongLength := p.branch(1)          // b.ne
	nullBase := p.emit(0xb4000000 | t0) // cbz x9
	p.constant(t1, uint64(limit))
	splat := func(step machine.ColumnVectorStep) {
		p.constant(t4, uint64(uint32(step.Value.Imm)))
		p.emit(0x4e040c00 | t4<<5 | uint32(step.Dst)) // dup vD.4s, w13
	}
	for _, constant := range schedule.Constants {
		splat(constant)
	}
	head := len(p.text)
	p.emit(0x8b000800 | t2<<16 | t0<<5 | t3) // add x12, x9, x11, lsl #2
	for _, step := range schedule.Steps {
		switch step.Value.Op {
		case ir.ColumnVectorLoad:
			col := loop.Columns[step.Value.Column]
			if col.Width == 4 {
				p.columnVectorAccess(true, step.Dst, col.Offset)
			} else {
				p.extendColumnVector(step.Dst, col)
			}
		case ir.ColumnVectorConstant:
			splat(step)
		default:
			p.emit(neonColumnVectorOp(step.Value.Op) | uint32(step.Right)<<16 |
				uint32(step.Left)<<5 | uint32(step.Dst))
		}
	}
	for _, store := range loop.Stores {
		p.columnVectorAccess(false, schedule.Registers[store.Value], loop.Columns[store.Column].Offset)
	}
	p.addImmediate(t2, t2, lanes)
	p.compare(t2, t1, 1<<31)
	if err := p.patchBranch(p.branch(1), head); err != nil {
		return err
	}
	tail := len(p.text)
	if err := p.patchBranch(wrongLength, tail); err != nil {
		return err
	}
	if err := p.patchBranch(nullBase, tail); err != nil {
		return err
	}
	f.put(op.Defs[0], t2)
	return nil
}

func (a *assembler) extendColumnVector(reg byte, col ir.ColumnVectorColumn) {
	r := uint32(reg)
	a.constant(t4, uint64(col.Offset))
	shift := uint32(col.Width - 1)
	a.emit(0x8b000000 | t2<<16 | shift<<10 | t4<<5 | t4) // Offset plus scaled row.
	widen := uint32(0x0f00a400) | r<<5 | r               // sshll, shift zero.
	if !col.Signed {
		widen |= 1 << 29 // ushll
	}
	if col.Width == 1 {
		a.emit(0xbc606800 | t4<<16 | t0<<5 | r) // ldr sD, [x9, x13]
		a.emit(widen | 8<<16)                   // i8 to i16
	} else {
		a.emit(0xfc606800 | t4<<16 | t0<<5 | r) // ldr dD, [x9, x13]
	}
	a.emit(widen | 16<<16) // i16 to i32
}

func (a *assembler) columnVectorAccess(load bool, reg byte, offset int32) {
	if offset%16 == 0 && offset/16 < 4096 {
		op := uint32(0x3d800000) // str qD, [x12, #offset]
		if load {
			op = 0x3dc00000 // ldr qD, [x12, #offset]
		}
		a.emit(op | uint32(offset/16)<<10 | t3<<5 | uint32(reg))
		return
	}
	a.constant(t4, uint64(offset))
	op := uint32(0x3ca06800) // str qD, [x12, x13]
	if load {
		op = 0x3ce06800 // ldr qD, [x12, x13]
	}
	a.emit(op | t4<<16 | t3<<5 | uint32(reg))
}

func neonColumnVectorOp(op ir.ColumnVectorOp) uint32 {
	switch op {
	case ir.ColumnVectorAdd:
		return 0x4ea08400
	case ir.ColumnVectorSub:
		return 0x6ea08400
	case ir.ColumnVectorMul:
		return 0x4ea09c00
	case ir.ColumnVectorAnd:
		return 0x4e201c00
	case ir.ColumnVectorOr:
		return 0x4ea01c00
	case ir.ColumnVectorXor:
		return 0x6e201c00
	}
	panic("invalid NEON column operation")
}
