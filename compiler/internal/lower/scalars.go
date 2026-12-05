package lower

import (
	"strings"
	"tetra_language/compiler/internal/frontend"
	"tetra_language/compiler/internal/ir"
	"tetra_language/compiler/internal/scalar"
	"tetra_language/compiler/internal/semantics"
)

func (l *lowerer) emitScalarLiteral(name string, bits uint64, at frontend.Position) {
	kind := semantics.ScalarKind(name, l.types)
	if kind.Bits() == 64 {
		l.emit(ir.IRInstr{Kind: ir.IRConstI64, Imm64: bits, Pos: at})
	} else if kind == scalar.U32 {
		l.emit(ir.IRInstr{Kind: ir.IRConstU32, Imm64: bits, Pos: at})
	} else {
		l.emit(ir.IRInstr{Kind: ir.IRConstI32, Imm: int32(bits), Pos: at})
	}
}

func (l *lowerer) lowerScalarInstruction(e *frontend.BinaryExpr, leftType string) (bool, error) {
	op, ok := scalarIROperator(e.Op)
	if !ok {
		return false, nil
	}
	kind := semantics.ScalarKind(leftType, l.types)
	if kind == scalar.Invalid {
		return false, nil
	}
	// Keep specialized IR for the existing arithmetic and comparison lanes.
	if op < ir.ScalarAnd {
		switch leftType {
		case "i32", "i64", "u32", "u8", "u16":
			return false, nil
		}
	}
	other := scalar.Invalid
	if op.Shift() {
		right, err := l.inferExprType(e.Right)
		if err != nil {
			return true, err
		}
		other = semantics.ScalarKind(right, l.types)
	}
	l.emit(ir.ScalarInstruction(op, kind, other, e.At))
	return true, nil
}

func scalarIROperator(op frontend.TokenType) (ir.ScalarOp, bool) {
	switch op {
	case frontend.TokenPlus:
		return ir.ScalarAdd, true
	case frontend.TokenMinus:
		return ir.ScalarSub, true
	case frontend.TokenStar:
		return ir.ScalarMul, true
	case frontend.TokenSlash:
		return ir.ScalarDiv, true
	case frontend.TokenPercent:
		return ir.ScalarRem, true
	case frontend.TokenEqEq:
		return ir.ScalarEq, true
	case frontend.TokenBangEq:
		return ir.ScalarNe, true
	case frontend.TokenLess:
		return ir.ScalarLt, true
	case frontend.TokenLessEq:
		return ir.ScalarLe, true
	case frontend.TokenGreater:
		return ir.ScalarGt, true
	case frontend.TokenGreaterEq:
		return ir.ScalarGe, true
	case frontend.TokenAmp:
		return ir.ScalarAnd, true
	case frontend.TokenPipe:
		return ir.ScalarOr, true
	case frontend.TokenCaret:
		return ir.ScalarXor, true
	case frontend.TokenShiftLeft:
		return ir.ScalarShl, true
	case frontend.TokenShiftRight:
		return ir.ScalarShr, true
	}
	return 0, false
}

func scalarIntrinsicOp(name string) (ir.ScalarOp, bool) {
	intrinsic, ok := strings.CutPrefix(name, "core.")
	if !ok {
		return 0, false
	}
	switch intrinsic {
	case "clz":
		return ir.ScalarClz, true
	case "ctz":
		return ir.ScalarCtz, true
	case "popcnt":
		return ir.ScalarPopcnt, true
	case "bswap16", "bswap32", "bswap64":
		return ir.ScalarBswap, true
	case "rotl":
		return ir.ScalarRotl, true
	case "rotr":
		return ir.ScalarRotr, true
	}
	return 0, false
}

func (l *lowerer) lowerScalarIntrinsic(e *frontend.CallExpr, op ir.ScalarOp) (int, error) {
	arity, _, _ := semantics.ScalarIntrinsic(e.Name)
	if len(e.Args) != arity {
		return 0, lowerUnsupportedError(e.At, "invalid scalar intrinsic argument count")
	}
	var kinds [2]scalar.Kind
	for i, value := range e.Args {
		name, err := l.inferExprType(value)
		if err != nil {
			return 0, err
		}
		kinds[i] = semantics.ScalarKind(name, l.types)
		slots, err := l.lowerExpr(value)
		if err != nil {
			return 0, err
		}
		if slots != 1 {
			return 0, lowerUnsupportedError(value.Pos(), "scalar intrinsic arguments use one slot")
		}
	}
	l.emit(ir.ScalarInstruction(op, kinds[0], kinds[1], e.At))
	return 1, nil
}

func (l *lowerer) lowerScalarCast(e *frontend.CallExpr) (int, error) {
	if len(e.Args) != 1 {
		return 0, lowerUnsupportedError(e.At, "invalid cast argument count")
	}
	value := e.Args[0]
	source, err := l.inferExprType(value)
	if err != nil {
		return 0, err
	}
	if info := l.types[e.ResolvedType]; info != nil && info.Dynamic != nil {
		return l.lowerDynamicCast(e, source, info.Dynamic)
	}
	from, to := semantics.ScalarKind(source, l.types), semantics.ScalarKind(e.ResolvedType, l.types)
	if from == scalar.Invalid && l.types[source] != nil && l.types[source].Kind == semantics.TypePtr {
		from = semantics.ScalarKind("usize", l.types)
	}
	if typeInfo := l.types[e.ResolvedType]; to == scalar.Invalid &&
		typeInfo != nil && typeInfo.Kind == semantics.TypePtr {
		to = semantics.ScalarKind("usize", l.types)
	}
	if from == scalar.Invalid || to == scalar.Invalid {
		return 0, lowerUnsupportedError(e.At, "invalid cast from '%s' to '%s'", source, e.ResolvedType)
	}
	slots, err := l.lowerExpr(value)
	if err != nil {
		return 0, err
	}
	if slots != 1 {
		return 0, lowerUnsupportedError(value.Pos(), "cast operand must use one slot")
	}
	if from != to {
		l.emit(ir.ScalarInstruction(ir.ScalarCast, from, to, e.At))
	}
	return 1, nil
}
