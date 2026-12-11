package semantics

import (
	"fmt"
	"slices"

	frontend "tetra_language/compiler/frontend/syntax"
	"tetra_language/compiler/ir/rangeproof/refinement"
	"tetra_language/compiler/ir/scalar"
)

func whereDomain(
	at frontend.Position, name string, bounds []frontend.IntegerBound, types map[string]*TypeInfo,
) (refinement.Interval, error) {
	r, err := refinement.Domain(ScalarKind(name, types), bounds)
	if err != nil {
		return r, fmt.Errorf("%s: %w", frontend.FormatPos(at), err)
	}
	return r, nil
}

func bindWhere(fn *frontend.FuncDecl, sig *FuncSig, types map[string]*TypeInfo) error {
	for i, p := range fn.Params {
		bounds := p.Type.Where
		if len(bounds) == 0 {
			continue
		}
		if p.Ownership == "inout" || fn.ExportName != "" || p.Default != nil {
			return fmt.Errorf("%s: where requires a checked value parameter", frontend.FormatPos(p.At))
		}
		if _, err := whereDomain(p.At, sig.ParamTypes[i], bounds, types); err != nil {
			return err
		}
		if sig.ParamWhere == nil {
			sig.ParamWhere = make([][]frontend.IntegerBound, len(fn.Params))
		}
		sig.ParamWhere[i] = bounds
	}
	if len(fn.ReturnType.Where) > 0 {
		if fn.Extern != "" {
			return fmt.Errorf("%s: cannot prove an extern result", frontend.FormatPos(fn.Pos))
		}
		if _, err := whereDomain(fn.Pos, sig.ReturnType, fn.ReturnType.Where, types); err != nil {
			return err
		}
		sig.ReturnWhere = fn.ReturnType.Where
	}
	return nil
}

// RefineBranch intersects a local's bounds with a dominating comparison.
// Mutable values can change across a call, so they never acquire a branch fact.
func RefineBranch(cond frontend.Expr, then bool, locals map[string]LocalInfo) func() {
	noChange := func() {}
	test, ok := cond.(*frontend.BinaryExpr)
	if !ok {
		return noChange
	}
	if test.Op == frontend.TokenAmpAmp && then || test.Op == frontend.TokenPipePipe && !then {
		a := RefineBranch(test.Left, then, locals)
		b := RefineBranch(test.Right, then, locals)
		return func() { b(); a() }
	}
	id, ok := test.Left.(*frontend.IdentExpr)
	if !ok {
		return noChange
	}
	prior, ok := locals[id.Name]
	if !ok || prior.Mutable || prior.ActorField {
		return noChange
	}
	v, ok := test.Right.(*frontend.NumberExpr)
	if !ok {
		return noChange
	}
	var yes, no string
	switch test.Op {
	case frontend.TokenGreater:
		yes, no = ">", "<="
	case frontend.TokenGreaterEq:
		yes, no = ">=", "<"
	case frontend.TokenLess:
		yes, no = "<", ">="
	case frontend.TokenLessEq:
		yes, no = "<=", ">"
	case frontend.TokenEqEq:
		yes, no = "==", "!="
	case frontend.TokenBangEq:
		yes, no = "!=", "=="
	default:
		return noChange
	}
	op := yes
	if !then {
		op = no
	}
	if op == "!=" {
		k := scalar.Lookup(prior.TypeName)
		if !k.Integer() || k.Signed() || v.Literal.MagnitudeU64 != 0 {
			return noChange
		}
		op = ">"
	}
	updated := prior
	bound := frontend.IntegerBound{Op: op, Magnitude: v.Literal.MagnitudeU64}
	updated.Where = append(slices.Clip(prior.Where), bound)
	locals[id.Name] = updated
	return func() {
		v := locals[id.Name]
		v.Where = prior.Where
		locals[id.Name] = v
	}
}

// ProveWhere is shared by the regular checker and the closed module proof.
func ProveWhere(
	x frontend.Expr, subject, typ string, bounds []frontend.IntegerBound,
	locals map[string]LocalInfo, funcs map[string]FuncSig, types map[string]*TypeInfo,
) error {
	want, err := whereDomain(x.Pos(), typ, bounds, types)
	if err != nil {
		return err
	}
	got := ExpressionRange(x, ScalarKind(typ, types), locals, funcs, types)
	if !want.Contains(got) {
		return fmt.Errorf("%s: where contract for %s requires %s; inferred %s",
			frontend.FormatPos(x.Pos()), subject, want, got)
	}
	return nil
}

// ExpressionRange returns unknown if an operand lacks a sound integer bound.
func ExpressionRange(
	x frontend.Expr, kind scalar.Kind, locals map[string]LocalInfo,
	funcs map[string]FuncSig, types map[string]*TypeInfo,
) refinement.Interval {
	switch e := x.(type) {
	case *frontend.NumberExpr:
		return refinement.Literal(e.Literal.MagnitudeU64, false)
	case *frontend.UnaryExpr:
		if n, ok := e.X.(*frontend.NumberExpr); ok && e.Op == frontend.TokenMinus {
			return refinement.Literal(n.Literal.MagnitudeU64, true)
		}
	case *frontend.IdentExpr:
		if v, ok := locals[e.Name]; ok {
			r, _ := refinement.Domain(ScalarKind(v.TypeName, types), v.Where)
			return r
		}
	case *frontend.CallExpr:
		if e.Name == frontend.CastCall && len(e.Args) == 1 {
			dst, _ := refinement.Domain(ScalarKind(e.ResolvedType, types), nil)
			switch e.Args[0].(type) {
			case *frontend.NumberExpr, *frontend.IdentExpr:
				r := ExpressionRange(e.Args[0], kind, locals, funcs, types)
				if dst.Contains(r) {
					return r
				}
			}
			return dst
		}
		if sig, ok := funcs[e.Name]; ok {
			r, _ := refinement.Domain(ScalarKind(sig.ReturnType, types), sig.ReturnWhere)
			return r
		}
	case *frontend.BinaryExpr:
		a := ExpressionRange(e.Left, kind, locals, funcs, types)
		b := ExpressionRange(e.Right, kind, locals, funcs, types)
		return refinement.Arithmetic(kind, e.Op, a, b)
	}
	return refinement.Interval{}
}
