package semantics

import (
	"tetra_language/compiler/frontend/syntax"
)

// checkAssignTargetNotConsumedV16 checks the whole-local target of an
// assignment. docs/spec/runtime/ownership_v1.md lets a mutable consumed owner be
// reinitialized: `let t = a; a = b` moves a out and then gives a a new owner.
// On the explicit V2 successor this admits only a mutable String or []u8
// local that is definitely consumed as a whole, owns no alias and is not a
// parameter, and only when the new value is another owned local of the same
// type. The assignment then installs that owner without releasing the moved
// one, and the later whole-target clear makes the local live again. A
// maybe-consumed join, a consumed alias, a borrowed or aliased source and any
// other target keep the ordinary consumed-use refusal.
func (s *regionState) checkAssignTargetNotConsumedV16(
	name string, value frontend.Expr, pos frontend.Position, locals map[string]LocalInfo,
) error {
	if s.reinitConsumedLocalV16(name, locals) && s.reinitOwnedSourceV16(name, value, locals) {
		return nil
	}
	return s.checkNotConsumed(name, pos)
}

// reinitOwnedSourceV16 reports whether value names another owned local of the
// target's type that is not a parameter and not an alias of another owner.
func (s *regionState) reinitOwnedSourceV16(
	target string, value frontend.Expr, locals map[string]LocalInfo,
) bool {
	source, ok := value.(*frontend.IdentExpr)
	if !ok || source.Name == "" || source.Name == target {
		return false
	}
	local, ok := locals[source.Name]
	if !ok || local.Const || local.ActorField || local.TypeName != locals[target].TypeName ||
		!s.ownedAllocationSlices[source.Name] {
		return false
	}
	for _, param := range s.paramNames {
		if param == source.Name {
			return false
		}
	}
	if _, alias := s.ownershipAliasSource(source.Name); alias {
		return false
	}
	_, _, param := s.resourceParamOwnershipForPath(source.Name)
	return !param
}

func (s *regionState) reinitConsumedLocalV16(name string, locals map[string]LocalInfo) bool {
	if s == nil || name == "" || !s.explicitMemoryRuntimeV2 || !s.canonicalAggregateReleaseV1 {
		return false
	}
	local, ok := locals[name]
	if !ok || !local.Mutable || local.Const || local.ActorField ||
		!reinitAfterMoveLeafTypeV16(local.TypeName) {
		return false
	}
	for _, param := range s.paramNames {
		if param == name {
			return false
		}
	}
	if _, alias := s.ownershipAliasSource(name); alias {
		return false
	}
	if _, _, param := s.resourceParamOwnershipForPath(name); param {
		return false
	}
	if _, finalized := s.resourceFinalization(name); finalized {
		return false
	}
	consumedName, _, _, maybe, consumed := s.consumedPath(name)
	if !consumed || maybe || consumedName != name {
		return false
	}
	if _, joined := s.maybeConsumedVars[name]; joined {
		return false
	}
	return true
}

// reinitAfterMoveLeafTypeV16 lists the owned leaves whose reinit after a whole
// move has native release rows. Other owned leaves stay refused until they
// have their own rows.
func reinitAfterMoveLeafTypeV16(typeName string) bool {
	return typeName == "str" || typeName == "[]u8"
}

// reinitAfterMoveSourceV16 reports whether an assignment to an owned String
// or []u8 local moves another local of the same type into it. This is only a
// materialization boundary: the checker decides whether the target may be
// written, and the PLIR dataflow verifier proves the release of the old owner.
func (s *releaseDataflowBoundaryV1) reinitAfterMoveSourceV16(
	target string, value frontend.Expr,
) bool {
	source, ok := value.(*frontend.IdentExpr)
	if !ok || s == nil || !s.explicitDeferredReleaseV2 || source.Name == target ||
		!s.locals[source.Name] {
		return false
	}
	typeName := s.localTypes[target]
	return reinitAfterMoveLeafTypeV16(typeName) && s.localTypes[source.Name] == typeName
}
