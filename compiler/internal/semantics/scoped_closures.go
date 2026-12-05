package semantics

import (
	"tetra_language/compiler/internal/frontend"
)

func writesCapturedLocal(
	closure *frontend.ClosureExpr, captures map[string]frontend.Position,
) bool {
	var writes func([]frontend.Stmt) bool
	writes = func(stmts []frontend.Stmt) bool {
		for _, stmt := range stmts {
			switch s := stmt.(type) {
			case *frontend.AssignStmt:
				path, ok := canonicalOwnershipAccessPath(s.Target)
				if ok {
					for name := range captures {
						if path == name || ownershipPathPrefix(name, path) {
							return true
						}
					}
				}
			case *frontend.IfStmt:
				if writes(s.Then) || writes(s.Else) {
					return true
				}
			case *frontend.IfLetStmt:
				if writes(s.Then) || writes(s.Else) {
					return true
				}
			case *frontend.WhileStmt:
				if writes(s.Body) {
					return true
				}
			case *frontend.ForRangeStmt:
				if writes(s.Body) {
					return true
				}
			case *frontend.MatchStmt:
				for _, arm := range s.Cases {
					if writes(arm.Body) {
						return true
					}
				}
			case *frontend.DeferStmt:
				if writes(s.Body) {
					return true
				}
			case *frontend.UnsafeStmt:
				if writes(s.Body) {
					return true
				}
			}
		}
		return false
	}
	return writes(closure.Decl.Body)
}

func hasScopedClosureCaptures(closure *frontend.ClosureExpr) bool {
	if closure == nil || len(closure.Captures) == 0 {
		return false
	}
	start := len(closure.Decl.Params) - len(closure.Captures)
	for _, param := range closure.Decl.Params[start:] {
		if param.Ownership == "inout" {
			return true
		}
	}
	return false
}

func rewriteScopedClosureCall(
	call *frontend.CallExpr, locals map[string]LocalInfo, funcs map[string]FuncSig, state *regionState,
) error {
	info, ok := locals[call.Name]
	if !ok || !info.ScopedClosure {
		return nil
	}
	if err := checkLocalScope(call.Name, state, call.At); err != nil {
		return err
	}
	if err := state.checkAwaitInvalidatedPath(call.Name, call.Name, call.At, true); err != nil {
		return err
	}
	sig := funcs[info.FunctionValue]
	if len(call.Args)+len(info.FunctionCaptures) != len(sig.ParamTypes) {
		return lifetimeDiagnosticf(call.At, "wrong argument count for scoped closure '%s'", call.Name)
	}
	call.Name = info.FunctionValue
	for _, capture := range info.FunctionCaptures {
		call.Args = append(call.Args, &frontend.IdentExpr{At: call.At, Name: capture.Name})
		if len(call.ArgLabels) != 0 {
			call.ArgLabels = append(call.ArgLabels, capture.Name)
		}
	}
	return nil
}

func scopedClosureEscape(at frontend.Position, name string) error {
	return lifetimeDiagnosticf(at, "scoped mutable closure '%s' can only be called directly", name)
}
