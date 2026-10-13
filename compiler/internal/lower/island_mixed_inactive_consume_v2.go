package lower

import (
	"tetra_language/compiler/internal/frontend"
	"tetra_language/compiler/internal/semantics"
)

func (
	l *lowerer) guardedConsumedMixedSourceV2(call *frontend.CallExpr, rootName, rootType string) bool {
	if l == nil ||
		l.canonicalRelease == nil || l.canonicalRelease.sourceCheckedProgramV1 == nil || call == nil {
		return false
	}
	sig, found := l.funcs[call.Name]
	if !found || len(sig.ParamReleaseDescriptors) != 1 || sig.ParamReleaseDescriptors[0] == nil {
		return false
	}
	checked := l.canonicalRelease.sourceCheckedProgramV1
	matches, selected := 0, false
	for _, fn := range checked.Funcs {
		if fn.Name != l.canonicalRelease.name {
			continue
		}
		matches++
		_, selected = semantics.CheckedIslandMixedConsumedFrameV2(fn, call, rootName, rootType,
			sig.ParamReleaseDescriptors[0].DescriptorID, l.types, l.funcs)
	}
	return matches == 1 && selected
}
