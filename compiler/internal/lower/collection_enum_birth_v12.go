package lower

import (
	"fmt"
	"slices"

	"tetra_language/compiler/internal/frontend"
	"tetra_language/compiler/internal/plir"
	"tetra_language/compiler/internal/semantics"
)

func (f *canonicalReleaseFunction) collectionEnumActiveLeavesV12(
	stmt *frontend.LetStmt,
	info *semantics.TypeInfo,
	op plir.Operation,
) (map[string]bool, bool, error) {
	if op.CollectionEnumBirthV8 == nil || op.CollectionEnumBirthV8.ActiveLeavesV12 == nil {
		return nil, false, nil
	}
	var checked *semantics.CheckedFunc
	if f.sourceCheckedProgramV1 != nil {
		for i := range f.sourceCheckedProgramV1.Funcs {
			candidate := &f.sourceCheckedProgramV1.Funcs[i]
			if candidate.Name == f.name {
				checked = candidate
				break
			}
		}
	}
	if checked == nil || checked.Decl == nil || info == nil {
		return nil, true, canonicalReleaseUnsupported(
			f.name, "nested enum local source function",
		)
	}
	paths, exact := semantics.HeapEnumActiveLeafPathsV12(
		checked.Decl, info.Name, stmt.Value, f.types, checked.Module, checked.Imports,
	)
	want := *op.CollectionEnumBirthV8.ActiveLeavesV12
	if !exact || !slices.Equal(paths, want) {
		return nil, true, canonicalReleaseUnsupported(
			f.name, "nested enum local active leaves",
		)
	}
	active := make(map[string]bool, len(paths))
	for _, path := range paths {
		if active[path] {
			return nil, true, fmt.Errorf("duplicate nested enum active leaf %s", path)
		}
		active[path] = true
	}
	return active, true, nil
}
