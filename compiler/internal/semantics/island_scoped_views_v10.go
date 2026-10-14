package semantics

import (
	"strings"

	"tetra_language/compiler/internal/frontend"
)

// Scope syntax keeps its established lexical Island finalizer. This branch
// adds only a checked view-carrying frame with no heap birth or owner transfer.
func (s *releaseDataflowBoundaryV1) islandScopedViewsStatementV10(
	stmt frontend.Stmt,
) (bool, bool) {
	block, scoped := stmt.(*frontend.IslandStmt)
	if !scoped || !s.canonicalAggregates || !s.explicitDeferredReleaseV2 {
		return false, false
	}
	if !s.islandViewOnlyStmtsV10(block.Body) || !s.expression(block.Size) {
		return true, false
	}
	oldLocal, oldType, oldOwner := s.locals[block.Name], s.localTypes[block.Name], s.owners[block.Name]
	s.locals[block.Name], s.localTypes[block.Name], s.owners[block.Name] = true, "island", false
	supported := s.statements(block.Body)
	s.locals[block.Name], s.localTypes[block.Name], s.owners[block.Name] = oldLocal, oldType, oldOwner
	return true, supported
}

func (s *releaseDataflowBoundaryV1) islandViewOnlyStmtsV10(stmts []frontend.Stmt) bool {
	for _, stmt := range stmts {
		switch value := stmt.(type) {
		case *frontend.IslandStmt:
			if !s.islandViewOnlyExprV10(value.Size) || !s.islandViewOnlyStmtsV10(value.Body) {
				return false
			}
		case *frontend.LetStmt:
			if !s.islandViewOnlyExprV10(value.Value) {
				return false
			}
		case *frontend.AssignStmt:
			if !s.islandViewOnlyExprV10(value.Target) || !s.islandViewOnlyExprV10(value.Value) ||
				!s.islandViewOnlyExprV10(value.CompoundValue) {
				return false
			}
		case *frontend.ReturnStmt:
			if !s.islandViewOnlyExprV10(value.Value) {
				return false
			}
		case *frontend.IfStmt:
			if !s.islandViewOnlyExprV10(value.Cond) || !s.islandViewOnlyStmtsV10(value.Then) ||
				!s.islandViewOnlyStmtsV10(value.Else) {
				return false
			}
		default:
			return false
		}
	}
	return true
}

func (s *releaseDataflowBoundaryV1) islandViewOnlyExprV10(expr frontend.Expr) bool {
	switch value := expr.(type) {
	case nil, *frontend.IdentExpr, *frontend.NumberExpr, *frontend.BoolLitExpr:
		return true
	case *frontend.FieldAccessExpr:
		return s.islandViewOnlyExprV10(value.Base)
	case *frontend.IndexExpr:
		return s.islandViewOnlyExprV10(value.Base) && s.islandViewOnlyExprV10(value.Index)
	case *frontend.BinaryExpr:
		return s.islandViewOnlyExprV10(value.Left) && s.islandViewOnlyExprV10(value.Right)
	case *frontend.UnaryExpr:
		return s.islandViewOnlyExprV10(value.X)
	case *frontend.CallExpr:
		name, err := resolveCheckedCallName(value.Name, s.funcs, s.module, s.imports, value.At)
		sig, found := s.funcs[name]
		if err != nil || !found || sig.Async || sig.ThrowsType != "" ||
			strings.HasPrefix(name, "core.island_") ||
			(sig.ReturnOwnership != "borrow" &&
				semanticTypeNeedsReleaseLifecycleV1(sig.ReturnType, s.types)) {
			return false
		}
		for _, ownership := range sig.ParamOwnership {
			if ownership == "consume" || ownership == "inout" {
				return false
			}
		}
		for _, arg := range value.Args {
			if !s.islandViewOnlyExprV10(arg) {
				return false
			}
		}
		return true
	default:
		return false
	}
}
