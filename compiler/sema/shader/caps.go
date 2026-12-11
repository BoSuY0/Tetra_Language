package shader

import (
	frontend "tetra_language/compiler/frontend/syntax"
	ir "tetra_language/compiler/ir/renderir"
)

func capabilityExpr(expr frontend.Expr, caps ir.TargetCaps) (bool, error) {
	value, err := capabilityValue(expr, caps)
	if err != nil {
		return false, err
	}
	if b, ok := value.(bool); ok {
		return b, nil
	}
	return false, errorAt(expr.Pos(), "comptime shader condition must be bool")
}

func capabilityValue(expr frontend.Expr, caps ir.TargetCaps) (any, error) {
	switch e := expr.(type) {
	case *frontend.BoolLitExpr:
		return e.Value, nil
	case *frontend.StringLitExpr:
		return string(e.Value), nil
	case *frontend.NumberExpr:
		if e.Literal.MagnitudeU64 <= 1<<32-1 &&
			(e.Literal.Suffix == frontend.IntegerLiteralSuffixNone ||
				e.Literal.Suffix == frontend.IntegerLiteralSuffixU32) {
			return uint32(e.Literal.MagnitudeU64), nil
		}
	case *frontend.FieldAccessExpr:
		if id, ok := e.Base.(*frontend.IdentExpr); ok && id.Name == "TargetCaps" {
			switch e.Field {
			case "has_gpu":
				return caps.HasGPU, nil
			case "has_compute":
				return caps.HasCompute, nil
			case "has_simd":
				return caps.HasSIMD, nil
			case "pixel_format":
				return string(caps.PixelFormat), nil
			case "memory_limit":
				return caps.MemoryLimit, nil
			}
			return nil, errorAt(e.At, "unknown TargetCaps field %q", e.Field)
		}
	case *frontend.UnaryExpr:
		if e.Op == frontend.TokenBang {
			b, err := capabilityExpr(e.X, caps)
			return !b, err
		}
	case *frontend.BinaryExpr:
		return capabilityBinary(e, caps)
	}
	return nil, errorAt(expr.Pos(), "comptime accepts only constants and TargetCaps fields")
}

func capabilityBinary(e *frontend.BinaryExpr, caps ir.TargetCaps) (bool, error) {
	a, err := capabilityValue(e.Left, caps)
	if err != nil {
		return false, err
	}
	b, err := capabilityValue(e.Right, caps)
	if err != nil {
		return false, err
	}
	switch x := a.(type) {
	case bool:
		if y, ok := b.(bool); ok {
			switch e.Op {
			case frontend.TokenAmpAmp:
				return x && y, nil
			case frontend.TokenPipePipe:
				return x || y, nil
			case frontend.TokenEqEq:
				return x == y, nil
			case frontend.TokenBangEq:
				return x != y, nil
			}
		}
	case uint32:
		if y, ok := b.(uint32); ok {
			switch e.Op {
			case frontend.TokenEqEq:
				return x == y, nil
			case frontend.TokenBangEq:
				return x != y, nil
			case frontend.TokenLess:
				return x < y, nil
			case frontend.TokenLessEq:
				return x <= y, nil
			case frontend.TokenGreater:
				return x > y, nil
			case frontend.TokenGreaterEq:
				return x >= y, nil
			}
		}
	case string:
		if y, ok := b.(string); ok {
			switch e.Op {
			case frontend.TokenEqEq:
				return x == y, nil
			case frontend.TokenBangEq:
				return x != y, nil
			}
		}
	}
	return false, errorAt(e.At, "incompatible operands in comptime shader condition")
}
