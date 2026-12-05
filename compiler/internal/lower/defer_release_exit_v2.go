package lower

import (
	"tetra_language/compiler/internal/frontend"
	"tetra_language/compiler/internal/ir"
	"tetra_language/compiler/internal/plir"
	"tetra_language/compiler/internal/semantics"
)

func (l *lowerer) deferredReleaseReplayV2() bool {
	return l != nil && l.canonicalRelease != nil && l.canonicalRelease.deferredReleaseReplayV2
}

func (l *lowerer) emitDeferredFallthroughV2(
	frame int, stmts []frontend.Stmt, pos frontend.Position,
) error {
	explicitDrop := len(l.deferFrames[frame].releases.Drops) != 0
	if (l.deferredReleaseReplayV2() || explicitDrop) && !l.blockMayFallthrough(stmts) {
		return nil
	}
	return l.emitDeferredFrame(frame, pos)
}

func canonicalDeferredReleaseReplayV2(checked semantics.CheckedFunc, fn plir.Function) bool {
	if !semantics.CheckedDeferredReleaseReplayV2(checked) {
		return false
	}
	for _, op := range fn.Ops {
		if op.DeferredReleaseReplayV2 {
			return true
		}
	}
	return false
}

// Return, throw and loop transfer end this execution path. Restore only the
// compiler's lookup entries for sibling paths; do not emit a token store or
// undo a consume in the generated program.
func (l *lowerer) preserveDeferredExitTokensV2() func() {
	if !l.deferredReleaseReplayV2() {
		return func() {}
	}
	tokens := map[string]int{}
	for path, local := range l.islandSliceOwnerTokens {
		if l.canonicalRelease.ownsTokenLocal(local) {
			tokens[path] = local
		}
	}
	return func() {
		for path, local := range tokens {
			l.islandSliceOwnerTokens[path] = local
		}
	}
}

// Distinct exit-edge copies of one checked deferred drop retire the same
// binding. Consume their source-order plans one at a time. Different bindings,
// unmarked operations and ordinary repeated drops retain the ambiguity guard.
func (f *canonicalReleaseFunction) takeDeferredExplicitDropV2(
	owner string, pos frontend.Position,
) (ir.IRReleasePlanRefV1, bool, error) {
	if f == nil || !f.deferredReleaseReplayV2 || owner == "" {
		return ir.IRReleasePlanRefV1{}, false, nil
	}
	source := releaseSource(pos)
	releases := f.dropBySource[source]
	match, count := -1, 0
	bindingID := ""
	for index, release := range releases {
		binding := f.bindings[release.BindingID]
		if owner != binding.localName && f.aliases[owner] != binding.localName {
			continue
		}
		op, found := f.operations[release.ActionID]
		if !found || op.Kind != plir.OpRelease || !op.DeferredReleaseReplayV2 ||
			op.Source != source || op.Block == "" || release.Role != plir.ReleaseUseDrop ||
			bindingID != "" && bindingID != release.BindingID {
			return ir.IRReleasePlanRefV1{}, false, nil
		}
		if match < 0 {
			match, bindingID = index, release.BindingID
		}
		count++
	}
	if count < 2 {
		return ir.IRReleasePlanRefV1{}, false, nil
	}
	release := releases[match]
	f.dropBySource[source] = append(releases[:match], releases[match+1:]...)
	return releasePlanIRRef(release), true, nil
}
