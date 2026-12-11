package shader

import (
	"math"
	"strings"

	frontend "tetra_language/compiler/frontend/syntax"
	ir "tetra_language/compiler/ir/renderir"
)

func (c code) expect(expr frontend.Expr, want ir.Type) (operand, error) {
	got, err := c.expr(expr, want)
	if err == nil && want != ir.Void && want != got.typ {
		err = errorAt(expr.Pos(), "expected %s, got %s", want, got.typ)
	}
	return got, err
}

func (c code) expr(e frontend.Expr, hint ir.Type) (operand, error) {
	switch e := e.(type) {
	case *frontend.BoolLitExpr:
		var bits uint32
		if e.Value {
			bits = 1
		}
		return c.emit(ir.Const, ir.Bool, bits), nil
	case *frontend.FloatExpr:
		bits, err := floatBits(e)
		if err != nil {
			return operand{}, err
		}
		return c.emit(ir.Const, ir.F32, bits), nil
	case *frontend.NumberExpr:
		return c.integer(e, hint, false)
	case *frontend.IdentExpr:
		return c.identifier(e)
	case *frontend.UnaryExpr:
		return c.unary(e, hint)
	case *frontend.BinaryExpr:
		return c.binary(e, hint)
	case *frontend.CallExpr:
		return c.call(e, hint)
	case *frontend.FieldAccessExpr:
		return c.field(e)
	case *frontend.IndexExpr:
		return c.index(e)
	default:
		return operand{}, errorAt(e.Pos(), "expression %T is not allowed in a pure shader", e)
	}
}

func (c code) identifier(e *frontend.IdentExpr) (operand, error) {
	s, ok := c.env.lookup(e.Name)
	if !ok {
		return operand{}, errorAt(e.At, "unknown shader value %q", e.Name)
	}
	if s.kind == ir.Storage {
		return operand{}, errorAt(e.At, "storage binding %q requires an index", e.Name)
	}
	if s.read != "" {
		return c.emit(s.read, s.result.typ, s.slot), nil
	}
	return s.result, nil
}

func floatBits(e *frontend.FloatExpr) (uint32, error) {
	if e.F32 {
		return uint32(e.Bits), nil
	}
	if e.Explicit {
		return 0, errorAt(e.At, "shaders do not support f64")
	}
	f := float32(math.Float64frombits(e.Bits))
	if math.IsInf(float64(f), 0) {
		return 0, errorAt(e.At, "shader literal is out of range for f32")
	}
	return math.Float32bits(f), nil
}

func (c code) integer(e *frontend.NumberExpr, hint ir.Type, negative bool) (operand, error) {
	lit := e.Literal
	t := ir.I32
	switch lit.Suffix {
	case frontend.IntegerLiteralSuffixNone:
		switch hint.Element() {
		case ir.U32, ir.F32:
			t = hint.Element()
		}
	case frontend.IntegerLiteralSuffixU32:
		t = ir.U32
	case frontend.IntegerLiteralSuffixI32:
	default:
		return operand{}, errorAt(e.At, "shaders support only i32 and u32 integer suffixes")
	}
	n := lit.MagnitudeU64
	switch t {
	case ir.F32:
		f := float32(n)
		if negative {
			f = -f
		}
		return c.emit(ir.Const, t, math.Float32bits(f)), nil
	case ir.U32:
		if n <= math.MaxUint32 && !negative {
			return c.emit(ir.Const, t, uint32(n)), nil
		}
	case ir.I32:
		if !negative && n <= math.MaxInt32 {
			return c.emit(ir.Const, t, uint32(n)), nil
		}
		if negative && n <= 1<<31 {
			return c.emit(ir.Const, t, -uint32(n)), nil
		}
	}
	return operand{}, errorAt(e.At, "shader literal is out of range for %s", t)
}

func (c code) unary(e *frontend.UnaryExpr, hint ir.Type) (operand, error) {
	switch e.Op {
	case frontend.TokenMinus:
		if n, ok := e.X.(*frontend.NumberExpr); ok {
			return c.integer(n, hint, true)
		}
		x, err := c.expr(e.X, hint)
		if err != nil {
			return operand{}, err
		}
		return c.operation(e.At, ir.Neg, ir.Void, x)
	case frontend.TokenBang:
		x, err := c.expect(e.X, ir.Bool)
		if err != nil {
			return operand{}, err
		}
		return c.operation(e.At, ir.Not, ir.Void, x)
	default:
		return operand{}, errorAt(e.At, "unsupported shader unary operator")
	}
}

var binaryOps = map[frontend.TokenType]ir.Op{
	frontend.TokenPlus: ir.Add, frontend.TokenMinus: ir.Sub, frontend.TokenStar: ir.Mul,
	frontend.TokenSlash: ir.Div, frontend.TokenPercent: ir.Rem, frontend.TokenEqEq: ir.Eq,
	frontend.TokenBangEq: ir.Ne, frontend.TokenLess: ir.Lt, frontend.TokenLessEq: ir.Le,
	frontend.TokenGreater: ir.Gt, frontend.TokenGreaterEq: ir.Ge,
	frontend.TokenAmpAmp: ir.And, frontend.TokenPipePipe: ir.Or,
}

func (c code) binary(e *frontend.BinaryExpr, hint ir.Type) (operand, error) {
	op, ok := binaryOps[e.Op]
	if !ok {
		return operand{}, errorAt(e.At, "unsupported shader binary operator")
	}
	broadcast := op == ir.Add || op == ir.Sub || op == ir.Mul || op == ir.Div || op == ir.Rem
	args, err := c.numericArgs([]frontend.Expr{e.Left, e.Right}, hint, broadcast)
	if err != nil {
		return operand{}, err
	}
	return c.operation(e.At, op, ir.Void, args...)
}

func (c code) field(e *frontend.FieldAccessExpr) (operand, error) {
	base, err := c.expr(e.Base, ir.Void)
	if err != nil {
		return operand{}, err
	}
	if base.typ != ir.Vec2 && base.typ != ir.Vec3 && base.typ != ir.Vec4 && base.typ != ir.UVec3 {
		return operand{}, errorAt(e.At, "cannot take components of %s", base.typ)
	}
	if len(e.Field) == 0 || len(e.Field) > 4 {
		return operand{}, errorAt(e.At, "invalid shader component selection %q", e.Field)
	}
	lanes := "xyzw"
	if strings.ContainsRune("rgba", rune(e.Field[0])) {
		lanes = "rgba"
	}
	var args []operand
	for _, name := range []byte(e.Field) {
		lane := strings.IndexByte(lanes, name)
		if lane < 0 || lane >= base.typ.Lanes() {
			return operand{}, errorAt(e.At, "invalid shader component selection %q", e.Field)
		}
		args = append(args, c.emit(ir.Extract, base.typ.Element(), uint32(lane), base))
	}
	if len(args) == 1 {
		return args[0], nil
	}
	t := [...]ir.Type{ir.Void, ir.Void, ir.Vec2, ir.Vec3, ir.Vec4}[len(args)]
	if base.typ == ir.UVec3 {
		t = ir.UVec3
	}
	return c.operation(e.At, ir.Compose, t, args...)
}

func (c code) index(e *frontend.IndexExpr) (operand, error) {
	if buffer, ok := c.storage(e.Base); ok {
		index, err := c.expect(e.Index, ir.U32)
		if err != nil {
			return operand{}, err
		}
		return c.emit(ir.Load, buffer.result.typ, buffer.slot, index), nil
	}
	base, err := c.expr(e.Base, ir.Void)
	if err != nil {
		return operand{}, err
	}
	count := base.typ.Lanes()
	if base.typ == ir.Mat4 {
		count = 4
	}
	if i, ok := e.Index.(*frontend.NumberExpr); ok && count > 1 &&
		(i.Literal.Suffix == frontend.IntegerLiteralSuffixNone ||
			i.Literal.Suffix == frontend.IntegerLiteralSuffixU32 ||
			i.Literal.Suffix == frontend.IntegerLiteralSuffixI32) &&
		i.Literal.MagnitudeU64 < uint64(count) {
		return c.emit(ir.Extract, base.typ.Element(), uint32(i.Literal.MagnitudeU64), base), nil
	}
	return operand{}, errorAt(e.At, "expected a constant in-range vector or matrix index")
}
