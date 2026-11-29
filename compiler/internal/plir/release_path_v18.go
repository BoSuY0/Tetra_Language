package plir

import "tetra_language/compiler/internal/frontend"

// matchScrutineeReleasePathV18 names the value a match statement tests.
//
// A scrutinee written as a path is that path. A scrutinee written as any other
// expression -- a call, most often -- is stored in the hidden local the checker
// gave the match, and when that store is the birth of an owned release binding
// the hidden local is the owner. Naming it here lets the arm tests read the
// owner and the payload binders borrow from it, exactly as they do for
// `let t = make(); match t`. Any other scrutinee keeps the empty path it had.
func (b *builder) matchScrutineeReleasePathV18(s *frontend.MatchStmt) string {
	path := exprPath(s.Value)
	if path != "" || b.matchScrutineeOwnerV18(s) == "" {
		return path
	}
	return s.ScrutineeLocal
}

// matchScrutineeOwnerV18 reports the hidden scrutinee local of a match whose
// value is a fresh owned release birth, or "" when the match has none.
func (b *builder) matchScrutineeOwnerV18(s *frontend.MatchStmt) string {
	if b == nil || s == nil || s.ScrutineeLocal == "" ||
		!b.fn.CanonicalAggregateReleaseV1 || exprPath(s.Value) != "" {
		return ""
	}
	if _, call := wrappedCallExpr(s.Value); !call {
		return ""
	}
	if len(b.releaseBirthByOwner[s.ScrutineeLocal]) != 1 {
		return ""
	}
	binding, bound := b.releaseBindingByID[b.releaseBirthByOwner[s.ScrutineeLocal][0]]
	if !bound || !matchScrutineeValueV18(s.ScrutineeLocal, binding.ValueID) {
		return ""
	}
	return s.ScrutineeLocal
}

// matchScrutineeValueV18 reports whether a release binding's value is the
// hidden scrutinee local. The birth binding is looked up by its id, not by
// the live value map: the cleanup plan is built after the walk has retired
// the bindings of closed scopes, and the decision must not depend on that.
func matchScrutineeValueV18(local, valueID string) bool {
	if valueID == local {
		return true
	}
	for _, candidate := range valueIDsForPath(local) {
		if candidate == valueID {
			return true
		}
	}
	return false
}

// matchScrutineeOwnerItemV18 is the cleanup owner of an owned match scrutinee.
//
// The hidden local is a lexical owner of the block that holds the match, as a
// `let` of the same value would be: every return, throw, break or continue
// inside or after the match releases it on its own edge, and the end of the
// enclosing block releases it on the path that falls through. Nothing else
// can name the hidden local, so no later statement can read or move it.
func (p *cleanupPlanBuilder) matchScrutineeOwnerItemV18(
	s *frontend.MatchStmt,
) (cleanupPlanItem, bool) {
	if p == nil || p.builder == nil {
		return cleanupPlanItem{}, false
	}
	owner := p.builder.matchScrutineeOwnerV18(s)
	if owner == "" {
		return cleanupPlanItem{}, false
	}
	return p.nextReleaseOwnerItem(owner, sourceString(s.At))
}
