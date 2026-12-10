package lower

import (
	"tetra_language/compiler/frontend/syntax"
	"tetra_language/compiler/ir/model"
	"tetra_language/compiler/ir/scalar"
	"tetra_language/compiler/sema/semantics"
)

// Keys sort in unsigned order, including for signed source values.
type branchInterval struct {
	local                    *frontend.IdentExpr
	kind                     scalar.Kind
	low, high, mask, signBit uint64
	ignoredBit               uint64
}

func (l *lowerer) foldBranchInterval(pair *frontend.BinaryExpr) (branchInterval, bool) {
	if pair.Op != frontend.TokenAmpAmp && pair.Op != frontend.TokenPipePipe {
		return branchInterval{}, false
	}
	left, ok := l.branchInterval(pair.Left)
	if !ok {
		return branchInterval{}, false
	}
	right, ok := l.branchInterval(pair.Right)
	if !ok || left.local.Name != right.local.Name || left.kind != right.kind {
		return branchInterval{}, false
	}
	if pair.Op == frontend.TokenAmpAmp {
		left.low, left.high = max(left.low, right.low), min(left.high, right.high)
		return left, left.low <= left.high
	}
	if left.low > right.high && left.low-right.high > 1 ||
		right.low > left.high && right.low-left.high > 1 {
		// If two exact values differ by one bit, ignoring that bit
		// accepts both values and no others.
		bit := left.low ^ right.low
		if left.low == left.high && right.low == right.high && bit&(bit-1) == 0 {
			left.ignoredBit = bit
			return left, true
		}
		return branchInterval{}, false
	}
	left.low, left.high = min(left.low, right.low), max(left.high, right.high)
	return left, true
}

func (l *lowerer) branchInterval(expr frontend.Expr) (branchInterval, bool) {
	binary, ok := expr.(*frontend.BinaryExpr)
	if !ok {
		return branchInterval{}, false
	}
	variable, bound, op := binary.Left, binary.Right, binary.Op
	id, local := variable.(*frontend.IdentExpr)
	if !local {
		id, local = bound.(*frontend.IdentExpr)
		bound = variable
		op = reverseBranchRelation(op)
	}
	if !local {
		return branchInterval{}, false
	}
	info, found := l.locals[id.Name]
	kind := semantics.ScalarKind(info.TypeName, l.types)
	if !found || info.ActorField || info.SlotCount != 1 || !kind.Integer() {
		return branchInterval{}, false
	}
	key, ok := l.branchIntervalKey(bound, kind)
	if !ok {
		return branchInterval{}, false
	}
	mask := uint64(1)<<kind.Bits() - 1
	sign := kind.MinSignedMagnitude()
	interval := branchInterval{local: id, kind: kind, high: mask, mask: mask, signBit: sign}
	switch op {
	case frontend.TokenEqEq:
		interval.low, interval.high = key, key
	case frontend.TokenGreaterEq:
		interval.low = key
	case frontend.TokenLessEq:
		interval.high = key
	case frontend.TokenGreater:
		if key == mask {
			return branchInterval{}, false
		}
		interval.low = key + 1
	case frontend.TokenLess:
		if key == 0 {
			return branchInterval{}, false
		}
		interval.high = key - 1
	default:
		return branchInterval{}, false
	}
	return interval, true
}

func reverseBranchRelation(op frontend.TokenType) frontend.TokenType {
	switch op {
	case frontend.TokenLess:
		return frontend.TokenGreater
	case frontend.TokenLessEq:
		return frontend.TokenGreaterEq
	case frontend.TokenGreater:
		return frontend.TokenLess
	case frontend.TokenGreaterEq:
		return frontend.TokenLessEq
	default:
		return op
	}
}

func (l *lowerer) branchIntervalKey(expr frontend.Expr, kind scalar.Kind) (uint64, bool) {
	name, err := l.inferExprType(expr)
	if err != nil || semantics.ScalarKind(name, l.types) != kind {
		return 0, false
	}
	negative := false
	if unary, ok := expr.(*frontend.UnaryExpr); ok && unary.Op == frontend.TokenMinus {
		negative, expr = true, unary.X
	}
	number, ok := expr.(*frontend.NumberExpr)
	if !ok {
		return 0, false
	}
	value := number.Literal.MagnitudeU64
	if negative {
		if !kind.Signed() || value > kind.MinSignedMagnitude() {
			return 0, false
		}
		value = 0 - value
	}
	mask := uint64(1)<<kind.Bits() - 1
	return value&mask ^ kind.MinSignedMagnitude(), true
}

func (l *lowerer) lowerBranchInterval(
	interval branchInterval, fail int, at frontend.Position,
) error {
	if _, err := l.lowerExpr(interval.local); err != nil {
		return err
	}
	kind, compare, bound := interval.kind, ir.ScalarLe, interval.high^interval.signBit
	switch {
	case interval.ignoredBit != 0:
		l.emitScalarLiteral(kind.String(), interval.mask&^interval.ignoredBit, at)
		l.emit(ir.ScalarInstruction(ir.ScalarAnd, kind, scalar.Invalid, at))
		compare, bound = ir.ScalarEq, bound&^interval.ignoredBit
	case interval.low == interval.high:
		compare = ir.ScalarEq
	case interval.low == 0:
	case interval.high == interval.mask:
		compare, bound = ir.ScalarGe, interval.low^interval.signBit
	default:
		// In unsigned arithmetic, values below the lower bound wrap above
		// the span. Values above the upper bound also exceed the span.
		if kind.Signed() {
			kind += scalar.U8 - scalar.I8
		}
		l.emitScalarLiteral(kind.String(), interval.low^interval.signBit, at)
		l.emit(ir.ScalarInstruction(ir.ScalarSub, kind, scalar.Invalid, at))
		bound = interval.high - interval.low
	}
	l.emitScalarLiteral(kind.String(), bound, at)
	l.emit(ir.ScalarInstruction(compare, kind, scalar.Invalid, at))
	l.emit(ir.IRInstr{Kind: ir.IRJmpIfZero, Label: fail, Pos: at})
	return nil
}
