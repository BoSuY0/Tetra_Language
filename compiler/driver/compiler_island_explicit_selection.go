package driver

import (
	"tetra_language/compiler/link/linker/linkcore"
	"tetra_language/compiler/sema/semantics"
)

// Retain the checked explicit selector for diagnostic detail. Effective build
// options can select V2 on Auto, so they are not a source for this fact.
func annotateClosedIslandExplicitSelectionV2(
	origin *linkcore.ClosedIslandLinkOriginV1, checked *semantics.CheckedProgram,
) {
	if origin == nil || checked == nil || len(checked.Funcs) == 0 {
		return
	}
	for _, fn := range checked.Funcs {
		if !fn.ExplicitMemoryRuntimeV2 {
			return
		}
	}
	origin.ExplicitMemoryRuntimeV2 = true
}
