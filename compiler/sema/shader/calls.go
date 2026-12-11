package shader

import (
	frontend "tetra_language/compiler/frontend/syntax"
	ir "tetra_language/compiler/ir/renderir"
)

var builtins = map[string]ir.Op{
	"dot": ir.Dot, "length": ir.Length, "normalize": ir.Norm, "mix": ir.Mix,
	"clamp": ir.Clamp, "smoothstep": ir.Smooth, "min": ir.Min, "max": ir.Max,
	"abs": ir.Abs, "pow": ir.Pow, "sin": ir.Sin, "cos": ir.Cos, "sqrt": ir.Sqrt,
	"exp": ir.Exp, "fwidth": ir.Fwidth, "sample": ir.Sample,
}

func (c code) call(e *frontend.CallExpr, hint ir.Type) (operand, error) {
	for _, label := range e.ArgLabels {
		if label != "" {
			return operand{}, errorAt(e.At, "shader calls do not use argument labels")
		}
	}
	if e.Name == frontend.VectorLiteralCall || e.Name == frontend.CastCall {
		if len(e.TypeArgs) != 1 {
			return operand{}, errorAt(e.At, "shader constructor requires one type")
		}
		typ, err := valueType(e.TypeArgs[0])
		if err != nil {
			return operand{}, err
		}
		if e.Name == frontend.CastCall {
			return c.cast(e, typ)
		}
		return c.construct(e, typ)
	}
	if len(e.TypeArgs) != 0 {
		return operand{}, errorAt(e.At, "generic shader calls are not supported")
	}
	if _, shadowed := c.env.lookup(e.Name); shadowed {
		return operand{}, errorAt(e.At, "shader value %q is not callable", e.Name)
	}
	switch typ := ir.Type(e.Name); typ {
	case ir.Vec2, ir.Vec3, ir.Vec4, ir.Mat4:
		return c.construct(e, typ)
	case ir.F32, ir.U32, ir.I32:
		return c.cast(e, typ)
	}
	op, ok := builtins[e.Name]
	if !ok {
		return operand{}, errorAt(e.At, "call to %q is not a pure shader operation", e.Name)
	}
	args, err := c.builtinArgs(e, op, hint)
	if err != nil {
		return operand{}, err
	}
	return c.operation(e.At, op, ir.Void, args...)
}

func (c code) builtinArgs(e *frontend.CallExpr, op ir.Op, hint ir.Type) ([]operand, error) {
	if op == ir.Sample && len(e.Args) == 3 {
		want := [...]ir.Type{ir.Texture2D, ir.Sampler, ir.Vec2}
		var args []operand
		for i, expr := range e.Args {
			v, err := c.expect(expr, want[i])
			if err != nil {
				return nil, err
			}
			args = append(args, v)
		}
		return args, nil
	}
	switch op {
	case ir.Dot, ir.Length, ir.Sample:
		hint = ir.Void
	case ir.Sin, ir.Cos, ir.Sqrt, ir.Exp, ir.Pow, ir.Mix, ir.Smooth, ir.Fwidth, ir.Norm:
		hint = ir.F32
	}
	broadcast := op == ir.Clamp || op == ir.Mix || op == ir.Smooth ||
		op == ir.Min || op == ir.Max || op == ir.Pow
	return c.numericArgs(e.Args, hint, broadcast)
}

func (c code) cast(e *frontend.CallExpr, typ ir.Type) (operand, error) {
	if len(e.Args) != 1 || (typ != ir.F32 && typ != ir.I32 && typ != ir.U32) {
		return operand{}, errorAt(e.At, "expected a scalar shader cast with one operand")
	}
	hint := ir.Void
	if e.Name != frontend.CastCall {
		hint = typ
	}
	v, err := c.expr(e.Args[0], hint)
	if err != nil {
		return operand{}, err
	}
	if v.typ == typ {
		return v, nil
	}
	return c.operation(e.At, ir.Cast, typ, v)
}

func (c code) construct(e *frontend.CallExpr, typ ir.Type) (operand, error) {
	var args []operand
	for _, expr := range e.Args {
		v, err := c.expr(expr, typ.Element())
		if err != nil {
			return operand{}, err
		}
		if typ != ir.Mat4 && v.typ.Lanes() > 1 && v.typ.Element() == typ.Element() {
			for i := range v.typ.Lanes() {
				args = append(args, c.emit(ir.Extract, typ.Element(), uint32(i), v))
			}
		} else {
			args = append(args, v)
		}
	}
	if typ != ir.Mat4 && len(args) == 1 && args[0].typ == typ.Element() {
		return c.splat(e.At, typ, args[0])
	}
	return c.operation(e.At, ir.Compose, typ, args...)
}

func (c code) splat(pos frontend.Position, typ ir.Type, scalar operand) (operand, error) {
	args := make([]operand, typ.Lanes())
	for i := range args {
		args[i] = scalar
	}
	return c.operation(pos, ir.Compose, typ, args...)
}

// A bare integer literal can adopt the scalar type of a typed operand.
func flexible(expr frontend.Expr) bool {
	if unary, ok := expr.(*frontend.UnaryExpr); ok && unary.Op == frontend.TokenMinus {
		expr = unary.X
	}
	n, ok := expr.(*frontend.NumberExpr)
	return ok && n.Literal.Suffix == frontend.IntegerLiteralSuffixNone
}

func (c code) numericArgs(
	exprs []frontend.Expr, hint ir.Type, broadcast bool,
) ([]operand, error) {
	args := make([]operand, len(exprs))
	var laneType ir.Type
	for i, e := range exprs {
		if flexible(e) {
			continue
		}
		o, err := c.expr(e, hint)
		if err != nil {
			return nil, err
		}
		args[i] = o
		if o.typ.IsFloat() || o.typ.IsInt() {
			hint = o.typ.Element()
			if o.typ.Lanes() > 1 {
				laneType = o.typ
			}
		}
	}
	for i, e := range exprs {
		if args[i].id != 0 {
			continue
		}
		o, err := c.expr(e, hint)
		if err != nil {
			return nil, err
		}
		args[i] = o
	}
	if !broadcast || laneType == ir.Void {
		return args, nil
	}
	for i, arg := range args {
		if arg.typ == laneType.Element() {
			o, err := c.splat(exprs[i].Pos(), laneType, arg)
			if err != nil {
				return nil, err
			}
			args[i] = o
		}
	}
	return args, nil
}
