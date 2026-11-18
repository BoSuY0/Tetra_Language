package plir

import (
	"tetra_language/compiler/internal/frontend"
	"tetra_language/compiler/internal/releasecontract"
	"tetra_language/compiler/internal/semantics"
)

// guardedStructMatchConsumeV15 reports the match form of a proved v13
// guarded struct consume callee. Its control flow is one closed match whose
// arms each return; the checker proved that every arm keeps the consumed
// struct whole, so the release dataflow verifier decides its lifecycle.
func (b *builder) guardedStructMatchConsumeV15() bool {
	if b == nil || b.fn.Decl == nil || len(b.fn.Decl.Body) != 1 {
		return false
	}
	if _, matched := b.fn.Decl.Body[0].(*frontend.MatchStmt); !matched {
		return false
	}
	_, proved := semantics.GuardedStructConsumeCalleeV13(b.fn, b.funcs[b.fn.Name], b.types)
	return proved
}

// guardedStructSumDescriptorV15 admits a struct root to the guarded release
// group rule when its guards come only from direct sum children. The struct
// drop runs each child's own descriptor, and a sum child's discriminant, not
// the static path, decides which of its payload leaves runs, exactly as for
// a whole enum root. The struct itself carries no guard.
func guardedStructSumDescriptorV15(
	descriptor releasecontract.ReleaseDescriptorV1,
	descriptors map[string]releasecontract.ReleaseDescriptorV1,
) bool {
	if descriptor.Action.Kind != releasecontract.ReleaseActionChildren ||
		descriptor.Layout.Kind != releasecontract.ReleaseLayoutStruct ||
		len(descriptor.Guards) != 0 {
		return false
	}
	sums := 0
	for _, child := range descriptor.Children {
		if len(child.Guards) != 0 || child.Repeat != nil || child.TypeParamIndex != nil {
			return false
		}
		nested, found := descriptors[child.DescriptorID]
		if !found {
			return false
		}
		switch nested.Layout.Kind {
		case releasecontract.ReleaseLayoutEnum:
			if nested.Action.Kind != releasecontract.ReleaseActionChildren {
				return false
			}
			sums++
		default:
			if len(descriptorScopedReleaseGuardIDs(child.DescriptorID, descriptors)) != 0 {
				return false
			}
		}
	}
	return sums != 0
}
