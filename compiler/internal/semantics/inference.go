package semantics

import (
	"math"
	"strconv"

	"tetra_language/compiler/internal/frontend"
	"tetra_language/compiler/internal/scalar"
)

func isContextualNumericLiteral(expr frontend.Expr) bool {
	switch e := expr.(type) {
	case *frontend.NumberExpr:
		return e.Literal.Suffix == frontend.IntegerLiteralSuffixNone
	case *frontend.FloatExpr:
		return !e.F32 && !e.Explicit
	case *frontend.UnaryExpr:
		return e.Op != frontend.TokenBang && isContextualNumericLiteral(e.X)
	case *frontend.BinaryExpr:
		return inferredValueOperator(e.Op) &&
			isContextualNumericLiteral(e.Left) && isContextualNumericLiteral(e.Right)
	default:
		return false
	}
}

func inferredValueOperator(op frontend.TokenType) bool {
	switch op {
	case frontend.TokenPlus, frontend.TokenMinus, frontend.TokenStar, frontend.TokenSlash,
		frontend.TokenPercent, frontend.TokenAmp, frontend.TokenPipe, frontend.TokenCaret,
		frontend.TokenShiftLeft, frontend.TokenShiftRight:
		return true
	default:
		return false
	}
}

func applyTypeExpectation(expr frontend.Expr, expected string) {
	if expected == "" {
		return
	}
	switch e := expr.(type) {
	case *frontend.NumberExpr:
		if e.Literal.Suffix != frontend.IntegerLiteralSuffixNone || expected == scalar.I32.String() {
			return
		}
		last := frontend.IntegerLiteralSuffixUSize
		for suffix := frontend.IntegerLiteralSuffixI64; suffix <= last; suffix++ {
			if suffix.String() == expected {
				e.Literal.Suffix = suffix
				return
			}
		}
	case *frontend.FloatExpr:
		if e.F32 || e.Explicit || expected != "f32" {
			return
		}
		value := math.Float64frombits(e.Bits)
		if e.Spelling != "" {
			rounded, err := strconv.ParseFloat(e.Spelling, 32)
			if err != nil {
				return
			}
			value = rounded
		}
		e.Bits, e.F32 = uint64(math.Float32bits(float32(value))), true
	case *frontend.UnaryExpr:
		if e.Op != frontend.TokenBang {
			applyTypeExpectation(e.X, expected)
		}
	case *frontend.BinaryExpr:
		if inferredValueOperator(e.Op) {
			applyTypeExpectation(e.Left, expected)
			if e.Op != frontend.TokenShiftLeft && e.Op != frontend.TokenShiftRight {
				applyTypeExpectation(e.Right, expected)
			}
		}
	case *frontend.CallExpr:
		switch e.Name {
		case frontend.ArrayLiteralCall:
			if _, elem, ok := literalArrayElem(expected); ok {
				e.ResolvedType = expected
				for _, item := range e.Args {
					applyTypeExpectation(item, elem)
				}
			}
		case frontend.TupleLiteralCall:
			if items, ok := tupleElements(expected); ok {
				e.ResolvedType = expected
				if len(items) == len(e.Args) {
					for index, elem := range items {
						applyTypeExpectation(e.Args[index], elem)
					}
				}
			}
		}
	case *frontend.MatchExpr:
		for _, arm := range e.Cases {
			applyTypeExpectation(arm.Value, expected)
		}
	case *frontend.CatchExpr:
		for _, arm := range e.Cases {
			applyTypeExpectation(arm.Value, expected)
		}
	}
}

func hintBinaryOperands(e *frontend.BinaryExpr, infer func(frontend.Expr) (string, error)) {
	switch e.Op {
	case frontend.TokenAmpAmp, frontend.TokenPipePipe:
		return
	case frontend.TokenShiftLeft, frontend.TokenShiftRight:
		return // The shift count has an independent integer type.
	}
	left, right := isContextualNumericLiteral(e.Left), isContextualNumericLiteral(e.Right)
	if left == right {
		return
	}
	literal, typed := e.Left, e.Right
	if right {
		literal, typed = e.Right, e.Left
	}
	if name, err := infer(typed); err == nil {
		applyTypeExpectation(literal, name)
	}
}

func inferredArithmeticType(left, right string) string {
	if distinctSourceScalarWidthV1(left) || distinctSourceScalarWidthV1(right) {
		if left == right {
			return left
		}
		return ""
	}
	if isInt32Like(left) && isInt32Like(right) {
		return scalar.I32.String()
	}
	return ""
}
