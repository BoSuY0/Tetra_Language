package lower

import "tetra_language/compiler/internal/semantics"

// Surface Text intrinsics are sealed declarations. Their registry descriptors
// are not source bodies that can become physical functions.
func surfaceTextIntrinsicDeclarationV1(fn semantics.CheckedFunc) bool {
	return fn.Decl != nil && fn.Decl.SurfaceTextIntrinsic != ""
}

func physicalMainIndexWithoutSurfaceTextDeclarationsV1(
	checked *semantics.CheckedProgram,
) int {
	if checked == nil || checked.MainIndex < 0 {
		return -1
	}
	index := checked.MainIndex
	for checkedIndex, fn := range checked.Funcs {
		if checkedIndex >= checked.MainIndex {
			break
		}
		if surfaceTextIntrinsicDeclarationV1(fn) {
			index--
		}
	}
	return index
}
