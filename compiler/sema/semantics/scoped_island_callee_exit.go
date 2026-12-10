package semantics

import "tetra_language/compiler/frontend/syntax"

// scopedIslandCallBoundary accepts only value and read-only borrow parameters.
// The callee keeps its marker. Lowering must still prove that its body has a
// scoped Island, transfers no owner, and has no heap or raw-memory lifecycle.
func scopedIslandCallBoundary(sig FuncSig, call *frontend.CallExpr) bool {
	if call == nil || len(call.Args) != len(sig.ParamTypes) ||
		len(sig.ParamOwnership) != len(sig.ParamTypes) ||
		len(sig.ParamReleaseDescriptors) > len(sig.ParamTypes) ||
		semanticReleaseRefsPresent(sig.ParamReleaseDescriptors) ||
		sig.Generic || sig.Async || sig.Extern != "" || sig.Variadic ||
		sig.HasBudget || sig.TouchesMutableGlobals ||
		!sig.ReleaseContractLocal || !sig.HasScopedIsland ||
		sig.ReleaseLifecycleUnsupported != ReleaseLifecycleUnsupportedControlFlowV1 ||
		sig.ReturnType != "i32" || sig.ReturnSlots != 1 || sig.ReturnFunctionType ||
		sig.ReturnReleaseDescriptor != nil || sig.ThrowsType != "" ||
		sig.ThrowReleaseDescriptor != nil {
		return false
	}
	slots := 0
	for i, name := range sig.ParamTypes {
		ownership := sig.ParamOwnership[i]
		switch name {
		case "i32", "u32", "i64", "u64", "bool":
			if ownership != "" {
				return false
			}
			slots++
		case "[]u8", "[]u16", "[]i32", "[]bool":
			if ownership != "borrow" {
				return false
			}
			slots += 2
		default:
			return false
		}
	}
	if slots != sig.ParamSlots {
		return false
	}
	islands := false
	for _, effect := range sig.Effects {
		switch effect {
		case "alloc", "mem", "io", "surface":
		case "islands":
			islands = true
		default:
			return false
		}
	}
	return islands
}

// StmtsContainScopedIsland detects lexical Island scopes in a function body.
// A raw Island constructor or a scope inside a closure does not qualify.
func StmtsContainScopedIsland(stmts []frontend.Stmt) bool {
	for _, stmt := range stmts {
		switch s := stmt.(type) {
		case *frontend.IslandStmt:
			return true
		case *frontend.IfStmt:
			if StmtsContainScopedIsland(s.Then) || StmtsContainScopedIsland(s.Else) {
				return true
			}
		case *frontend.IfLetStmt:
			if StmtsContainScopedIsland(s.Then) || StmtsContainScopedIsland(s.Else) {
				return true
			}
		case *frontend.WhileStmt:
			if StmtsContainScopedIsland(s.Body) {
				return true
			}
		case *frontend.ForRangeStmt:
			if StmtsContainScopedIsland(s.Body) {
				return true
			}
		case *frontend.MatchStmt:
			for _, arm := range s.Cases {
				if StmtsContainScopedIsland(arm.Body) {
					return true
				}
			}
		case *frontend.UnsafeStmt:
			if StmtsContainScopedIsland(s.Body) {
				return true
			}
		case *frontend.DeferStmt:
			if StmtsContainScopedIsland(s.Body) {
				return true
			}
		}
	}
	return false
}
