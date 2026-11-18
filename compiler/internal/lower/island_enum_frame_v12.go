package lower

import (
	"tetra_language/compiler/internal/frontend"
	"tetra_language/compiler/internal/plir"
	"tetra_language/compiler/internal/releasecontract"
	"tetra_language/compiler/internal/semantics"
)

func (l *lowerer) guardedConsumedNamedNestedSourceV12(
	call *frontend.CallExpr,
	rootName string,
	rootType string,
) bool {
	if l == nil || l.canonicalRelease == nil ||
		l.canonicalRelease.sourceCheckedProgramV1 == nil {
		return false
	}
	f := l.canonicalRelease
	var checked semantics.CheckedFunc
	matches := 0
	for _, candidate := range f.sourceCheckedProgramV1.Funcs {
		if candidate.Name == f.name {
			checked, matches = candidate, matches+1
		}
	}
	return matches == 1 && semantics.IslandEnumNamedNestedConsumedSourceV12(
		checked, call, rootName, rootType, l.types,
	)
}

func canonicalNamedNestedIslandParamEntryV12(
	checked semantics.CheckedFunc,
	fn plir.Function,
	binding releasecontract.ReleaseBindingV1,
	rootName string,
	rootType string,
	rootDescriptor string,
	leaf semantics.OwnedGuardedReleaseLeafV2,
	types map[string]*semantics.TypeInfo,
	descriptors map[string]releasecontract.ReleaseDescriptorV1,
) bool {
	if checked.ExplicitMemoryRuntimeV2 || fn.ExplicitMemoryRuntimeV2 ||
		!semantics.IslandEnumNestedConsumedParamV12(
			checked, rootName, rootType, types,
		) || len(fn.ReleaseBindings) != 1 || fn.ReleaseBindings[0].ID != binding.ID ||
		len(binding.Tokens) != 0 || len(binding.DropFlags) != 0 ||
		binding.TypeName != "island" || len(leaf.Guards) != 2 ||
		leaf.Guards[0].Kind != releasecontract.ReleaseGuardEnumTagEq ||
		leaf.Guards[1].Kind != releasecontract.ReleaseGuardEnumTagEq {
		return false
	}
	root, found := descriptors[rootDescriptor]
	return found && root.Layout.Kind == releasecontract.ReleaseLayoutEnum &&
		root.Action.Kind == releasecontract.ReleaseActionChildren
}
