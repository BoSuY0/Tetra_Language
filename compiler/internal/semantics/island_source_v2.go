package semantics

import (
	"fmt"

	"tetra_language/compiler/internal/frontend"
	"tetra_language/compiler/internal/runtimeabi"
)

func validateIslandPrivateDeclarationV2(fn *frontend.FuncDecl) error {
	for _, name := range []string{fn.Name, fn.ExportName} {
		if runtimeabi.IsIslandPrivateSymbolV2(name) {
			return fmt.Errorf("%s: compiler-private Island symbol %q cannot be declared in source",
				frontend.FormatPos(fn.Pos), name)
		}
	}
	return nil
}

func islandOwnedReturnResourceSummaryV2(
	summary ReturnResourceSummary, sig FuncSig, types map[string]*TypeInfo,
) ReturnResourceSummary {
	leaves, supported := OwnedReleaseGuardedLeavesV2(sig.ReturnType, types)
	if !supported {
		return summary
	}
	islands := map[string]bool{}
	for _, leaf := range leaves {
		if leaf.TypeName == "island" {
			islands[leaf.ResourcePath] = true
		}
	}
	var result ReturnResourceSummary
	for path, provenances := range summary {
		for _, provenance := range provenances {
			index := provenance.ParamIndex
			if islands[path] && index >= 0 && index < len(sig.ParamOwnership) &&
				sig.ParamOwnership[index] == "consume" {
				// An explicit consume retires the caller's old owner. Its
				// returned capability starts a new affine lifetime, even when
				// different consumed parameters reach different return paths.
				continue
			}
			// Default/non-consuming parameters still expose aliases. Keep
			// their provenance so releasing either alias invalidates both.
			if result == nil {
				result = ReturnResourceSummary{}
			}
			result[path] = append(result[path], provenance)
		}
	}
	return result
}

// Scope and borrowed-owner checks must run before removing these region leaves.
// An owned capability transfers a lifetime; heap slices and other borrowed
// fields still retain their exact region identities.
func removeOwnedIslandResultRegionsV2(
	tree map[string]int, name string, types map[string]*TypeInfo,
) {
	leaves, supported := OwnedReleaseGuardedLeavesV2(name, types)
	if !supported {
		return
	}
	for _, leaf := range leaves {
		if leaf.TypeName == "island" {
			delete(tree, leaf.ResourcePath)
		}
	}
}

// An already checked owned call with only fresh Island region leaves must not
// run its consumed arguments through expression checking for a second time.
// Other region and pointer results retain the aggregate escape checks.
func freshIslandOnlyCallResultV2(
	expr frontend.Expr, name string, funcs map[string]FuncSig, types map[string]*TypeInfo,
	module string, imports map[string]string, state *regionState,
) bool {
	call, ok := expr.(*frontend.CallExpr)
	if !ok || !stateCanonicalReleaseV1(state) || len(ptrLeafPaths(name, types, "")) != 0 {
		return false
	}
	resolved, err := resolveCheckedCallName(call.Name, funcs, module, imports, call.At)
	sig, found := funcs[resolved]
	if err != nil || !found || sig.ReturnType != name || !sig.ReleaseContractLocal ||
		sig.ReturnOwnership == "borrow" || sig.ReturnResourceParam != regionNone ||
		len(sig.ReturnResourceSummary) != 0 {
		return false
	}
	leaves, supported := OwnedReleaseGuardedLeavesV2(name, types)
	if !supported || len(leaves) == 0 {
		return false
	}
	islands := map[string]bool{}
	for _, leaf := range leaves {
		if leaf.TypeName != "island" {
			return false
		}
		islands[leaf.ResourcePath] = true
	}
	for _, path := range regionLeafPaths(name, types, "") {
		if !islands[path] {
			return false
		}
	}
	return true
}
