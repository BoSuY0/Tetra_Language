package semantics

import "tetra_language/compiler/internal/frontend"

// OwnedStringMatchArmBirthV16 reports whether a match arm value is one fresh
// String birth: a direct `core.string_copy` (the checked `.copy()`) whose
// arguments are only read. The copy owns new bytes and reads nothing it could
// move, so each arm gives the match target exactly one owner.
func OwnedStringMatchArmBirthV16(expr frontend.Expr) bool {
	call, direct := expr.(*frontend.CallExpr)
	return direct && call != nil && canonicalOwnedStringBirthV1(call.Name) &&
		ownedStringArgumentsReadV8(call)
}

// ownedStringMatchBirthSyntaxV16 is the checker-side shape of a String let
// initialized by a match: every arm is a fresh String birth and every guard
// is a plain read. The release dataflow boundary later proves the match
// closed and the scrutinee a plain local. The checker admits the let only in a
// function whose result ownedStringMatchLetResultV17 accepts
// (ownedStringMatchLetV16).
func ownedStringMatchBirthSyntaxV16(expr frontend.Expr, state *regionState) bool {
	match, direct := expr.(*frontend.MatchExpr)
	if !direct || match == nil || state == nil || !state.explicitMemoryRuntimeV2 ||
		!state.ownedStringMatchLetV16 || !stateCanonicalReleaseV1(state) ||
		len(match.Cases) == 0 {
		return false
	}
	if _, plain := match.Value.(*frontend.IdentExpr); !plain {
		return false
	}
	for _, arm := range match.Cases {
		if !OwnedSliceBranchPlainReadV2(arm.Guard) || !OwnedStringMatchArmBirthV16(arm.Value) {
			return false
		}
	}
	return true
}

// ownedStringMatchBranchBirthV16 is the release dataflow proof for a String
// let initialized by a match: a closed match over a plain local scrutinee
// whose arms are each one fresh String birth. The proof holds only in a
// function whose result ownedStringMatchLetResultV17 accepts: no owned
// allocation, or one plain owned String.
func (s *releaseDataflowBoundaryV1) ownedStringMatchBranchBirthV16(expr frontend.Expr) bool {
	match, direct := expr.(*frontend.MatchExpr)
	if s.ownedSliceFlowV2 == nil || !direct || match == nil || len(match.Cases) == 0 ||
		!ownedStringMatchLetResultV17(s.currentSig, s.types) {
		return false
	}
	scrutinee, plain := match.Value.(*frontend.IdentExpr)
	if !plain || !s.locals[scrutinee.Name] ||
		semanticTypeNeedsReleaseLifecycleV1(s.localTypes[scrutinee.Name], s.types) ||
		!MatchExpressionIsClosedV1(match, s.types, s.module, s.imports) {
		return false
	}
	for _, arm := range match.Cases {
		if !OwnedSliceBranchPlainReadV2(arm.Guard) || !s.expression(arm.Guard) ||
			!OwnedStringMatchArmBirthV16(arm.Value) || !s.expression(arm.Value) {
			return false
		}
	}
	return true
}
