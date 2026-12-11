package rangeproof

import (
	"fmt"
	"maps"

	frontend "tetra_language/compiler/frontend/syntax"
	"tetra_language/compiler/ir/rangeproof/refinement"
	"tetra_language/compiler/ir/scalar"
	"tetra_language/compiler/sema/semantics"
)

// ProveModule checks the finalized call graph independently of the checker's
// work list. It also requires a nonzero divisor at every division and remainder.
func ProveModule(p *semantics.CheckedProgram, module string) (int, error) {
	resolve := sourceCallResolver(p.FuncSigs)
	count := 0
	for _, fn := range p.Funcs {
		if fn.Module != module || fn.Decl == nil {
			continue
		}
		sig := p.FuncSigs[fn.Name]
		fn.Locals = maps.Clone(fn.Locals)
		var failure error
		prove := func(x frontend.Expr, name, typ string, bounds []frontend.IntegerBound) bool {
			if len(bounds) == 0 {
				return true
			}
			if x == nil {
				failure = fmt.Errorf("%s: missing value for %s", fn.Name, name)
				return false
			}
			failure = semantics.ProveWhere(x, name, typ, bounds, fn.Locals, p.FuncSigs, p.Types)
			if failure != nil {
				return false
			}
			count++
			return true
		}
		type guard struct {
			cond frontend.Expr
			then bool
		}
		branches := map[frontend.Stmt]guard{}
		stmt := func(s frontend.Stmt) bool {
			switch s := s.(type) {
			case *frontend.IfStmt:
				if len(s.Then) > 0 {
					branches[s.Then[0]] = guard{s.Cond, true}
				}
				if len(s.Else) > 0 {
					branches[s.Else[0]] = guard{s.Cond, false}
				}
			case *frontend.ReturnStmt:
				return prove(s.Value, "result", fn.ReturnType, sig.ReturnWhere)
			case *frontend.LetStmt:
				if !prove(s.Value, s.Name, s.Type.Name, s.Type.Where) {
					return false
				}
				local := fn.Locals[s.Name]
				local.Where = s.Type.Where
				if n, ok := s.Value.(*frontend.NumberExpr); ok && !s.Mutable {
					local.Where = []frontend.IntegerBound{
						{Op: "==", Magnitude: n.Literal.MagnitudeU64},
					}
				}
				fn.Locals[s.Name] = local
			}
			return true
		}
		expr := func(x frontend.Expr) bool {
			switch e := x.(type) {
			case *frontend.CallExpr:
				callee := p.FuncSigs[resolve(fn, e.Name, e.At)]
				for i, bounds := range callee.ParamWhere {
					if i >= len(e.Args) || !prove(e.Args[i], callee.ParamNames[i],
						callee.ParamTypes[i], bounds) {
						return false
					}
				}
			case *frontend.BinaryExpr:
				if e.Op != frontend.TokenSlash && e.Op != frontend.TokenPercent {
					return true
				}
				r := semantics.ExpressionRange(e.Right, scalar.Invalid, fn.Locals, p.FuncSigs, p.Types)
				if !r.Known() || r.Contains(refinement.Literal(0, false)) {
					failure = fmt.Errorf("%s: cannot prove divisor is nonzero; inferred %s",
						frontend.FormatPos(e.Right.Pos()), r)
					return false
				}
				count++
			}
			return true
		}
		var restore []func()
		visitor := sourceVisitor{stmt: stmt, expr: expr}
		visitor.enterBlock = func(body []frontend.Stmt) {
			var undo func()
			if len(body) > 0 {
				if g, ok := branches[body[0]]; ok {
					undo = semantics.RefineBranch(g.cond, g.then, fn.Locals)
				}
			}
			restore = append(restore, undo)
		}
		visitor.leaveBlock = func() {
			i := len(restore) - 1
			if undo := restore[i]; undo != nil {
				undo()
			}
			restore = restore[:i]
		}
		if !visitor.block(fn.Decl.Body) {
			if failure != nil {
				return 0, failure
			}
			return 0, fmt.Errorf("%s: incomplete proof; unsupported expression or statement", fn.Name)
		}
	}
	if count == 0 {
		return 0, fmt.Errorf("no where or divisor obligations in the requested module")
	}
	return count, nil
}
