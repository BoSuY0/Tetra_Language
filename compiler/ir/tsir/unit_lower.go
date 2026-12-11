package tsir

import (
	"fmt"
	"slices"

	f "tetra_language/compiler/frontend/syntax"
)

// Lower operands before their consumer. Regions retain the control dependence
// of short-circuit expressions, loop tests and match alternatives.
func (u *Unit) lower(node any) (Ref, error) {
	var v Definition
	var err error
	add := func(operands ...any) {
		for _, operand := range operands {
			if err != nil {
				return
			}
			var r Ref
			if body, ok := operand.([]f.Stmt); ok {
				r, err = u.region(body)
			} else {
				r, err = u.lower(operand)
			}
			v.Args = append(v.Args, r)
		}
	}
	switch x := node.(type) {
	case nil:
		return 0, nil
	case *f.LetStmt:
		v.Op, v.Name = "local", x.Name
		v.Type, err = unitType(x.Type)
		v.Bits = bit(x.Mutable) | bit(x.Const)<<1
		add(x.Value)
	case *f.AssignStmt:
		v.Op = "store"
		add(x.Target, x.Value)
	case *f.PrintStmt:
		v.Op = "print"
		add(x.Value)
	case *f.ReturnStmt:
		v.Op = "return"
		add(x.Value)
	case *f.ExprStmt:
		v.Op = "eval"
		add(x.Expr)
	case *f.IfStmt:
		if x.Comptime {
			return 0, fmt.Errorf("compile-time branch requires specialization")
		}
		v.Op = "if"
		add(x.Cond, x.Then, x.Else)
	case *f.IfLetStmt:
		if x.Pattern != nil {
			return 0, fmt.Errorf("unsupported binding pattern")
		}
		v.Op, v.Name, v.Bits = "bind", x.Name, bit(x.IsGuard())
		add(x.Value, x.Then, x.Else)
	case *f.ForRangeStmt:
		if x.Iterable != nil {
			return 0, fmt.Errorf("expected numeric range")
		}
		v.Op, v.Name = "range", x.Name
		add(x.Start, x.End, x.Body)
	case *f.WhileStmt:
		v.Op = "loop"
		add(x.Cond, x.Body)
	case *f.BreakStmt:
		v.Op = "break"
	case *f.ContinueStmt:
		v.Op = "continue"
	case *f.NumberExpr:
		v.Op, v.Bits = "integer", x.Literal.MagnitudeU64
		v.Type = x.Literal.Suffix.String()
	case *f.FloatExpr:
		v.Op, v.Bits = "float", x.Bits
		if x.F32 {
			v.Type = "f32"
		} else if x.Explicit {
			v.Type = "f64"
		}
	case *f.StringLitExpr:
		v.Op, v.Name = "bytes", string(x.Value)
	case *f.BoolLitExpr:
		v.Op, v.Bits = "bool", bit(x.Value)
	case *f.UnitExpr:
		v.Op = "void"
	case *f.IdentExpr:
		v.Op, v.Name = "load", x.Name
	case *f.FieldAccessExpr:
		v.Op, v.Name = "member", x.Field
		add(x.Base)
	case *f.IndexExpr:
		v.Op = "index"
		add(x.Base, x.Index)
	case *f.BinaryExpr:
		v.Op, v.Name = "binary", f.TokenName(x.Op)
		add(x.Left, x.Right)
	case *f.UnaryExpr:
		v.Op, v.Name = "unary", f.TokenName(x.Op)
		add(x.X)
	case *f.CallExpr:
		v.Op, v.Name, v.Labels = "invoke", x.Name, slices.Clone(x.ArgLabels)
		if len(x.TypeArgs) > 0 {
			if x.Name != f.CastCall || len(x.TypeArgs) != 1 {
				return 0, fmt.Errorf("unsupported generic call %q", x.Name)
			}
			v.Type, err = unitType(x.TypeArgs[0])
		}
		for _, arg := range x.Args {
			add(arg)
		}
	case *f.StructLitExpr:
		v.Op = "construct"
		v.Type, err = unitType(x.Type)
		for _, field := range x.Fields {
			v.Labels = append(v.Labels, field.Name)
			add(field.Value)
		}
	case *f.MatchExpr:
		v.Op = "select"
		add(x.Value)
		for _, arm := range x.Cases {
			if arm.Guard != nil || arm.RequiresPayload {
				return 0, fmt.Errorf("unsupported match case")
			}
			if arm.Default {
				add(nil, arm.Value)
			} else {
				add(arm.Pattern, arm.Value)
			}
		}
	default:
		return 0, fmt.Errorf("unsupported portable operation %T", node)
	}
	if err != nil {
		return 0, err
	}
	return u.define(v), nil
}
