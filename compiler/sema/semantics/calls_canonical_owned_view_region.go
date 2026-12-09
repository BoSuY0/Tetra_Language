package semantics

import (
	"fmt"
	"sort"
	"strings"
	"tetra_language/compiler/frontend/syntax"
	semanticsflow "tetra_language/compiler/sema/semantics/flow"
)

// canonicalOwnedViewRegionV1 gives a borrowed call result the borrow region of
// the owned allocation it was lent from. Without it the view carries no
// region, so releasing the owner does not end the view.
func canonicalOwnedViewRegionV1(sig FuncSig, arg frontend.Expr, state *regionState) int {
	if !stateCanonicalReleaseV1(state) ||
		semanticNormalizeOwnership(sig.ReturnOwnership) != "borrow" {
		return regionNone
	}
	path, ok := resourcePathForExpr(arg)
	if !ok || !state.ownedAllocationSlices[path] {
		return regionNone
	}
	if regionID, borrowed := state.borrowedParamRegionForPath(path); borrowed {
		return regionID
	}
	return state.bindExplicitBorrow(path)
}

func functionTypedBorrowReturnRegion(
	returnOwnership string,
	paramOwnership []string,
	argRegions []int,
	state *regionState,
) int {
	if returnOwnership != "borrow" {
		return regionNone
	}
	regionID := regionNone
	seen := false
	for i, ownership := range paramOwnership {
		if ownership != "borrow" || i >= len(argRegions) {
			continue
		}
		argRegion := argRegions[i]
		if argRegion == regionNone {
			continue
		}
		if argRegion == regionUnknown {
			return state.bindExplicitBorrow("<borrow>")
		}
		if argRegion < regionNone {
			if _, borrowed := borrowedOwnerForRegion(argRegion, state); !borrowed {
				continue
			}
		}
		if !seen {
			regionID = argRegion
			seen = true
			continue
		}
		if regionID != argRegion {
			return state.bindExplicitBorrow("<borrow>")
		}
	}
	return regionID
}

func applyInoutSliceOwnerSummary(
	call *frontend.CallExpr,
	sig FuncSig,
	locals map[string]LocalInfo,
	globals map[string]GlobalInfo,
	funcs map[string]FuncSig,
	types map[string]*TypeInfo,
	module string,
	imports map[string]string,
	state *regionState,
) error {
	if call == nil || state == nil || len(sig.InoutSliceOwnerSummary) == 0 {
		return nil
	}
	type sourceKey struct {
		param int
		path  string
	}
	sources := map[sourceKey]string{}
	allocationSources := map[sourceKey]string{}
	for _, summary := range sig.InoutSliceOwnerSummary {
		for _, provenances := range summary {
			for _, provenance := range provenances {
				if provenance.ParamIndex < 0 || provenance.ParamIndex >= len(call.Args) {
					continue
				}
				key := sourceKey{param: provenance.ParamIndex, path: provenance.ParamPath}
				if _, exists := sources[key]; exists {
					continue
				}
				arg := call.Args[provenance.ParamIndex]
				if path, ok := canonicalOwnershipAccessPath(arg); ok {
					path = joinResourcePath(path, provenance.ParamPath)
					if state.ownedAllocationSlices[path] {
						allocationSources[key] = canonicalOwnedAllocationSliceOwnerV1(path, state)
					}
				}
				owner := ""
				if provenance.ParamPath != "" {
					if path, ok := resourcePathForExpr(arg); ok {
						owner, _ = state.ownedRegionSliceOwner(
							joinResourcePath(path, provenance.ParamPath),
						)
					}
				} else {
					owner = ownedRegionSliceOwnerForExprWithCalls(
						arg,
						state,
						locals,
						globals,
						funcs,
						types,
						module,
						imports,
					)
				}
				sources[key] = owner
			}
		}
	}
	destinations := make([]int, 0, len(sig.InoutSliceOwnerSummary))
	for paramIndex := range sig.InoutSliceOwnerSummary {
		destinations = append(destinations, paramIndex)
	}
	sort.Ints(destinations)
	for _, paramIndex := range destinations {
		if paramIndex < 0 || paramIndex >= len(call.Args) {
			continue
		}
		dst, ok := canonicalOwnershipAccessPath(call.Args[paramIndex])
		if !ok || dst == "" {
			return ownershipDiagnosticf(
				call.Args[paramIndex].Pos(),
				"inout slice owner writeback requires a local ownership path",
			)
		}
		state.clearOwnedRegionSliceOwnerTree(dst)
		summary := sig.InoutSliceOwnerSummary[paramIndex]
		leaves := make([]string, 0, len(summary))
		for leaf := range summary {
			leaves = append(leaves, leaf)
		}
		sort.Strings(leaves)
		for _, leaf := range leaves {
			provenances := summary[leaf]
			if len(provenances) == 1 {
				provenance := provenances[0]
				key := sourceKey{param: provenance.ParamIndex, path: provenance.ParamPath}
				target := joinResourcePath(dst, leaf)
				if source := allocationSources[key]; source != "" && source != target {
					state.bindOwnershipAlias(target, source)
					state.clearConsumed(target)
					state.ownedAllocationSlices[target] = true
				}
			}
			owners := []string{}
			unknown := false
			for _, provenance := range provenances {
				switch provenance.ParamIndex {
				case regionNone:
					continue
				case regionUnknown:
					unknown = true
					continue
				}
				owner := sources[sourceKey{
					param: provenance.ParamIndex,
					path:  provenance.ParamPath,
				}]
				if owner == "" {
					continue
				}
				duplicate := false
				for _, existing := range owners {
					if state.resourcePathsAlias(existing, owner) {
						duplicate = true
						break
					}
				}
				if !duplicate {
					owners = append(owners, owner)
				}
			}
			owner := ""
			if unknown || len(owners) > 1 {
				owner = semanticsflow.AmbiguousOwnedRegionSliceOwner
			} else if len(owners) == 1 {
				owner = owners[0]
			}
			if owner != "" {
				state.bindOwnedRegionSliceOwner(joinResourcePath(dst, leaf), owner)
			}
		}
		state.recordInoutReleaseWriteV1(dst, types)
		state.recordForwardedInoutReleaseV1(dst, sig, paramIndex)
	}
	return nil
}

func isExplicitBorrowBuiltin(name string) bool {
	if target, ok := ResolveBuiltinAlias(name); ok {
		name = target
	}
	if name == "core.string_borrow" || name == "core.string_view_u8_unchecked" ||
		name == "core.borrow_raw" {
		return true
	}
	return strings.HasPrefix(name, "core.slice_borrow_")
}

func isExplicitCopyBuiltin(name string) bool {
	if target, ok := ResolveBuiltinAlias(name); ok {
		name = target
	}
	if name == "core.string_copy" {
		return true
	}
	return strings.HasPrefix(name, "core.slice_copy_") &&
		!strings.HasPrefix(name, "core.slice_copy_into_")
}

func borrowOwnerNameFromExpr(expr frontend.Expr) string {
	if expr == nil {
		return "<borrow>"
	}
	if path, ok := resourcePathForExpr(expr); ok && path != "" {
		return path
	}
	switch e := expr.(type) {
	case *frontend.IdentExpr:
		return e.Name
	case *frontend.FieldAccessExpr:
		return borrowOwnerNameFromExpr(e.Base)
	case *frontend.IndexExpr:
		return borrowOwnerNameFromExpr(e.Base)
	case *frontend.CallExpr:
		name := e.Name
		if target, ok := ResolveBuiltinAlias(name); ok {
			name = target
		}
		if isExplicitBorrowBuiltin(name) || isExplicitCopyBuiltin(name) {
			if len(e.Args) > 0 {
				return borrowOwnerNameFromExpr(e.Args[0])
			}
		}
		if _, _, ok := sliceViewElemFromBuiltin(name); ok && len(e.Args) > 0 {
			return borrowOwnerNameFromExpr(e.Args[0])
		}
	}
	return "<borrow>"
}

func validateFunctionTypedValueCallLabels(
	e *frontend.CallExpr,
	kind, name string,
) error {
	if len(e.ArgLabels) == 0 {
		return nil
	}
	if len(e.ArgLabels) != len(e.Args) {
		return fmt.Errorf(
			"%s: internal error: call argument labels are inconsistent",
			frontend.FormatPos(e.At),
		)
	}
	for i, label := range e.ArgLabels {
		if label == "" {
			return fmt.Errorf(
				"%s: cannot mix labeled and unlabeled arguments in %s '%s'",
				frontend.FormatPos(e.Args[i].Pos()),
				kind,
				name,
			)
		}
	}
	return nil
}
