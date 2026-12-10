package rangeproof

import (
	"math"

	"tetra_language/compiler/frontend/syntax"
	"tetra_language/compiler/ir/scalar"
	"tetra_language/compiler/sema/semantics"
)

// IntegerInterval bounds a successfully evaluated, checked scalar expression.
// It carries the result kind so a consumer cannot infer a lossless conversion
// from a bound on a different representation.
type IntegerInterval struct {
	Kind     scalar.Kind
	Min, Max int64
}

func CheckedIntegerInterval(
	expr frontend.Expr, types map[string]*semantics.TypeInfo,
) (IntegerInterval, bool) {
	switch e := expr.(type) {
	case *frontend.NumberExpr:
		return literalInterval(e, types)
	case *frontend.CallExpr:
		if e.Name == frontend.CastCall && len(e.Args) == 1 {
			kind := semantics.ScalarKind(e.ResolvedType, types)
			if value, ok := CheckedIntegerInterval(e.Args[0], types); ok &&
				intervalFits(value.Min, value.Max, kind) {
				return IntegerInterval{Kind: kind, Min: value.Min, Max: value.Max}, true
			}
			if kind.Integer() && kind.Bits() < 32 {
				return IntegerInterval{Kind: kind, Min: integerMinimum(kind),
					Max: int64(kind.MaxInteger())}, true
			}
		}
	case *frontend.UnaryExpr:
		if e.Op == frontend.TokenMinus {
			if n, ok := e.X.(*frontend.NumberExpr); ok {
				if name, minimum := semantics.MinimumIntegerLiteral(n, types); minimum {
					kind := semantics.ScalarKind(name, types)
					value := integerMinimum(kind)
					return IntegerInterval{Kind: kind, Min: value, Max: value}, true
				}
			}
			if v, ok := CheckedIntegerInterval(e.X, types); ok && v.Kind.Signed() &&
				v.Min > integerMinimum(v.Kind) {
				return IntegerInterval{Kind: v.Kind, Min: -v.Max, Max: -v.Min}, true
			}
		}
	case *frontend.BinaryExpr:
		return binaryInterval(e, types)
	}
	return IntegerInterval{}, false
}

func literalInterval(
	n *frontend.NumberExpr, types map[string]*semantics.TypeInfo,
) (IntegerInterval, bool) {
	name, err := semantics.IntegerLiteralType(n, types)
	if err != nil || n.Literal.MagnitudeU64 > math.MaxInt64 {
		return IntegerInterval{}, false
	}
	value := int64(n.Literal.MagnitudeU64)
	return IntegerInterval{Kind: semantics.ScalarKind(name, types), Min: value, Max: value}, true
}

func binaryInterval(
	e *frontend.BinaryExpr, types map[string]*semantics.TypeInfo,
) (IntegerInterval, bool) {
	if e.Op == frontend.TokenAmp {
		// Checked bitwise operands use the same kind. A nonnegative literal
		// clears the sign bit and bounds the result even if the other input varies.
		for _, v := range [...]frontend.Expr{e.Left, e.Right} {
			if n, ok := v.(*frontend.NumberExpr); ok {
				if mask, ok := literalInterval(n, types); ok {
					mask.Min = 0
					return mask, true
				}
			}
		}
		return IntegerInterval{}, false
	}
	if e.Op != frontend.TokenPlus && e.Op != frontend.TokenMinus && e.Op != frontend.TokenStar {
		return IntegerInterval{}, false
	}
	left, leftOK := CheckedIntegerInterval(e.Left, types)
	right, rightOK := CheckedIntegerInterval(e.Right, types)
	if !leftOK || !rightOK || left.Kind != right.Kind || left.Kind.Bits() > 32 {
		return IntegerInterval{}, false
	}
	result := IntegerInterval{Kind: left.Kind}
	switch e.Op {
	case frontend.TokenPlus:
		result.Min, result.Max = left.Min+right.Min, left.Max+right.Max
	case frontend.TokenMinus:
		result.Min, result.Max = left.Min-right.Max, left.Max-right.Min
	case frontend.TokenStar:
		if !left.Kind.Signed() && left.Max != 0 && right.Max > math.MaxInt64/left.Max {
			return IntegerInterval{}, false
		}
		a, b, c, d := left.Min*right.Min, left.Min*right.Max, left.Max*right.Min, left.Max*right.Max
		result.Min, result.Max = min(a, b, c, d), max(a, b, c, d)
	}
	return result, intervalFits(result.Min, result.Max, result.Kind)
}

func integerMinimum(k scalar.Kind) int64 {
	if k.Signed() {
		return -int64(k.MaxInteger()) - 1
	}
	return 0
}

func intervalFits(low, high int64, kind scalar.Kind) bool {
	return kind.Integer() && low >= integerMinimum(kind) &&
		(high < 0 || uint64(high) <= kind.MaxInteger())
}
