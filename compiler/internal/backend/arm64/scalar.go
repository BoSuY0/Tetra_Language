package arm64

import (
	"fmt"

	"tetra_language/compiler/internal/ir"
	"tetra_language/compiler/internal/machine"
	"tetra_language/compiler/internal/scalar"
)

const reg64 = uint32(1 << 31)

func (f *frame) scalar(op *machine.NativeInstruction, s ir.ScalarInstructionInfo) error {
	if s.Kind == scalar.Invalid || len(op.Uses) < 1 || len(op.Uses) > 2 {
		return fmt.Errorf("invalid ARM64 scalar operands")
	}
	a := &f.p.assembler
	f.read(op.Uses[0], t0)
	if len(op.Uses) == 2 {
		f.read(op.Uses[1], t1)
	}
	var err error
	switch {
	case s.Op == ir.ScalarCast:
		err = a.cast(s.Kind, s.Other)
	case s.Kind.Float():
		err = a.floatOp(s)
	default:
		err = a.intOp(s)
	}
	if err != nil {
		return err
	}
	f.put(op.Defs[0], t0)
	return nil
}

func (a *assembler) intOp(s ir.ScalarInstructionInfo) error {
	size := uint32(0)
	if s.Kind.Bits() == 64 {
		size = reg64
	}
	if s.Op.Comparison() {
		a.compare(t0, t1, size)
		a.setIf(t0, relation(s.Op, s.Kind.Signed()))
		return nil
	}
	flags := size | t1<<16 | t0<<5 | t0
	binary := map[ir.ScalarOp]uint32{
		ir.ScalarAdd: 0x0b000000, ir.ScalarSub: 0x4b000000, ir.ScalarMul: 0x1b007c00,
		ir.ScalarAnd: 0x0a000000, ir.ScalarOr: 0x2a000000, ir.ScalarXor: 0x4a000000,
		ir.ScalarShl: 0x1ac02000, ir.ScalarShr: 0x1ac02400, ir.ScalarRotr: 0x1ac02c00,
	}
	switch s.Op {
	case ir.ScalarDiv, ir.ScalarRem:
		a.emit(size | 0x35000000 | 2<<5 | t1) // cbnz divisor, +8
		a.emit(0xd4200000)                    // brk #0 on zero division
		div := uint32(0x1ac00800)             // udiv
		if s.Kind.Signed() {
			div = 0x1ac00c00 // sdiv. ARM64 defines the minimum / -1 result.
		}
		if s.Op == ir.ScalarDiv {
			a.emit(flags | div)
		} else {
			a.emit(div | size | t1<<16 | t0<<5 | t2)
			a.emit(0x1b008000 | size | t1<<16 | t0<<10 | t2<<5 | t0) // msub
		}
	case ir.ScalarNeg:
		a.emit(0x4b0003e0 | size | t0<<16 | t0)
	case ir.ScalarNot:
		a.emit(0x2a2003e0 | size | t0<<16 | t0) // mvn
	case ir.ScalarClz:
		a.narrow(t0, s.Kind.Bits(), false)
		a.emit(0x5ac01000 | size | t0<<5 | t0)
		if width := s.Kind.Bits(); width < 32 {
			a.emit(0x51000000 | uint32(32-width)<<10 | t0<<5 | t0)
		}
	case ir.ScalarCtz:
		a.narrow(t0, s.Kind.Bits(), false)
		a.emit(0x5ac00000 | size | t0<<5 | t0) // rbit
		a.emit(0x5ac01000 | size | t0<<5 | t0) // clz
		if width := s.Kind.Bits(); width < 32 {
			a.constant(t1, uint64(width))
			a.compare(t0, t1, 0)
			a.emit(0x1a800000 | t1<<16 | 9<<12 | t0<<5 | t0) // csel w9, w9, w10, ls
		}
	case ir.ScalarBswap:
		word := uint32(0x5ac00800) // rev w
		if size != 0 {
			word = 0xdac00c00 // rev x
		} else if s.Kind.Bits() == 16 {
			word = 0x5ac00400 // rev16 w
		}
		a.emit(word | t0<<5 | t0)
	case ir.ScalarPopcnt:
		a.narrow(t0, s.Kind.Bits(), false)
		a.fmovToFP(0, t0, s.Kind.Bits() == 64)
		a.emit(0x0e205800)      // cnt v0.8b, v0.8b
		a.emit(0x0e31b800)      // addv b0, v0.8b
		a.emit(0x0e013c00 | t0) // umov w9, v0.b[0]
	case ir.ScalarRotl, ir.ScalarRotr:
		if s.Kind.Bits() < 32 {
			a.narrowRotate(s)
		} else {
			if s.Op == ir.ScalarRotl {
				a.emit(0x4b0003e0 | size | t1<<16 | t1) // negate shift amount
			}
			a.emit(0x1ac02c00 | flags)
		}
	default:
		word, ok := binary[s.Op]
		if !ok {
			return fmt.Errorf("unsupported ARM64 scalar operation %d", s.Op)
		}
		if s.Op.Shift() && s.Kind.Bits() < 32 {
			a.constant(t2, uint64(s.Kind.Bits()-1))
			a.emit(0x0a000000 | t2<<16 | t1<<5 | t1)
		}
		if s.Op == ir.ScalarShr && s.Kind.Signed() {
			word = 0x1ac02800 // asrv
		}
		a.emit(word | flags)
	}
	a.narrow(t0, s.Kind.Bits(), s.Kind.Signed())
	return nil
}

func (a *assembler) narrowRotate(s ir.ScalarInstructionInfo) {
	width := s.Kind.Bits()
	a.narrow(t0, width, false)
	a.constant(t2, uint64(width-1))
	a.emit(0x0a000000 | t2<<16 | t1<<5 | t1) // and count, count, mask
	a.emit(0x4b0003e0 | t1<<16 | t3)         // neg inverse, count
	a.emit(0x0a000000 | t2<<16 | t3<<5 | t3)
	if s.Op == ir.ScalarRotr {
		a.emit(0x1ac02400 | t1<<16 | t0<<5 | t2) // lsrv
		a.emit(0x1ac02000 | t3<<16 | t0<<5 | t0) // lslv
	} else {
		a.emit(0x1ac02000 | t1<<16 | t0<<5 | t2)
		a.emit(0x1ac02400 | t3<<16 | t0<<5 | t0)
	}
	a.emit(0x2a000000 | t2<<16 | t0<<5 | t0)
}

func (a *assembler) floatOp(s ir.ScalarInstructionInfo) error {
	wide := s.Kind == scalar.F64
	size := uint32(0)
	if wide {
		size = 1 << 22
	}
	a.fmovToFP(0, t0, wide)
	if s.Op != ir.ScalarNeg {
		a.fmovToFP(1, t1, wide)
	}
	if s.Op.Comparison() {
		conditions := [...]uint32{
			ir.ScalarEq: 0, ir.ScalarNe: 1, ir.ScalarLt: 4, ir.ScalarLe: 9,
			ir.ScalarGt: 12, ir.ScalarGe: 10,
		}
		a.emit(0x1e212000 | size) // fcmp
		a.setIf(t0, conditions[s.Op])
		return nil
	}
	arithmetic := map[ir.ScalarOp]uint32{
		ir.ScalarNeg: 0x1e214000, ir.ScalarAdd: 0x1e212800, ir.ScalarSub: 0x1e213800,
		ir.ScalarMul: 0x1e210800, ir.ScalarDiv: 0x1e211800,
	}
	word, ok := arithmetic[s.Op]
	if !ok {
		return fmt.Errorf("unsupported ARM64 floating-point operation %d", s.Op)
	}
	a.emit(word | size)
	a.fmovFromFP(t0, 0, wide)
	return nil
}

func relation(op ir.ScalarOp, signed bool) uint32 {
	if !signed {
		conditions := [...]uint32{
			ir.ScalarEq: 0, ir.ScalarNe: 1, ir.ScalarLt: 3, ir.ScalarLe: 9,
			ir.ScalarGt: 8, ir.ScalarGe: 2,
		}
		return conditions[op]
	}
	conditions := [...]uint32{
		ir.ScalarEq: 0, ir.ScalarNe: 1, ir.ScalarLt: 11, ir.ScalarLe: 13,
		ir.ScalarGt: 12, ir.ScalarGe: 10,
	}
	return conditions[op]
}

func (a *assembler) narrow(reg uint32, width int, signed bool) {
	if width >= 32 {
		return
	}
	word := uint32(0x53000000) // ubfm, no rotation
	if signed {
		word = 0x13000000 // sbfm
	}
	a.emit(word | uint32(width-1)<<10 | reg<<5 | reg)
}

func (a *assembler) cast(from, to scalar.Kind) error {
	fromWide, toWide := from.Bits() == 64, to.Bits() == 64
	switch {
	case from == to:
		return nil
	case from.Float() && to.Float():
		a.fmovToFP(0, t0, fromWide)
		word := uint32(0x1e22c000) // fcvt d0, s0
		if fromWide {
			word = 0x1e624000 // fcvt s0, d0
		}
		a.emit(word)
		a.fmovFromFP(t0, 0, toWide)
	case from.Float():
		a.fmovToFP(0, t0, fromWide)
		word := uint32(0x1e380000) // fcvtzs w9, s0; truncates toward zero, saturates
		if fromWide {
			word |= 1 << 22
		}
		if toWide {
			word |= reg64
		}
		if !to.Signed() {
			word |= 1 << 16
		}
		a.emit(word | t0)
		if to.Bits() < 32 {
			a.constant(t1, to.MaxInteger())
			a.compare(t0, t1, 0)
			a.emit(0x1a800000 | t1<<16 | relation(ir.ScalarLe, to.Signed())<<12 | t0<<5 | t0)
			if to.Signed() {
				a.constant(t1, uint64(-to.MinSignedMagnitude()))
				a.compare(t0, t1, 0)
				a.emit(0x1a800000 | t1<<16 | 10<<12 | t0<<5 | t0)
			}
		}
	case to.Float():
		word := uint32(0x1e220000) // scvtf s0, w9
		if fromWide {
			word |= reg64
		}
		if toWide {
			word |= 1 << 22
		}
		if !from.Signed() {
			word |= 1 << 16
		}
		a.emit(word | t0<<5)
		a.fmovFromFP(t0, 0, toWide)
	case to == scalar.Char:
		// Reject out-of-range values and surrogate code points.
		size := uint32(0)
		if fromWide {
			size = reg64
		}
		a.constant(t1, 0x10ffff)
		a.compare(t0, t1, size)
		a.setIf(t2, 8)
		a.constant(t1, 0xd800)
		a.emit(0x4b000000 | size | t1<<16 | t0<<5 | t3)
		a.constant(t1, 0x7ff)
		a.compare(t3, t1, size)
		a.setIf(t3, 9)
		a.emit(0x2a000000 | t3<<16 | t2<<5 | t2)
		a.compare(t2, xzr, 0)
		a.constant(t1, 0xfffd)
		a.emit(0x1a800000 | t1<<16 | t0<<5 | t0) // csel w9, w9, w10, eq
	default:
		if toWide && !fromWide && from.Signed() {
			a.emit(0x93407c00 | t0<<5 | t0) // sxtw
		} else if to.Bits() == 32 || toWide && !fromWide {
			a.emit(0x2a0003e0 | t0<<16 | t0) // mov w9, w9
		}
		a.narrow(t0, to.Bits(), to.Signed())
	}
	return nil
}
