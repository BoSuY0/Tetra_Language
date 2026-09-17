package semantics

import (
	"fmt"
	"reflect"

	"tetra_language/compiler/internal/frontend"
	"tetra_language/compiler/internal/releasecontract"
)

// An inout descriptor transports conditional destination cleanup state and its
// replacement authority. It does not turn incoming views into owned allocations
// or establish ordinary consume-parameter cleanup at function exit.
func populateInoutAllocationReleaseV1(checked *CheckedProgram) error {
	var descriptors []releasecontract.ReleaseDescriptorV1
	for name, sig := range checked.FuncSigs {
		outgoing := map[ResourceProvenance]bool{}
		for index, summary := range sig.InoutSliceOwnerSummary {
			if index < 0 || index >= len(sig.ParamTypes) ||
				releaseOwnershipAt(sig.ParamOwnership, index) != "inout" {
				continue
			}
			typeName := sig.ParamTypes[index]
			derived, supported, err := aggregateAllocationReleaseV1(typeName, checked.Types)
			if err != nil {
				return err
			}
			if !supported || !inoutAllocationSummaryOwnsEveryLeafV1(sig, typeName, summary, checked.Types) {
				continue
			}
			for _, sources := range summary {
				if outgoing[sources[0]] {
					return fmt.Errorf("function %q duplicates outgoing inout allocation authority", name)
				}
				outgoing[sources[0]] = true
			}
			roots := cloneSemanticReleaseRefs(sig.ParamReleaseDescriptors, len(sig.ParamTypes))
			if !sig.ReleaseContractLocal && !reflect.DeepEqual(roots[index], derived.Root) {
				return fmt.Errorf("interface function %q inout parameter %d lacks an authenticated "+
					"allocation release descriptor; regenerate .t4i", name, index)
			}
			roots[index] = cloneSemanticReleaseRef(derived.Root)
			sig.ParamReleaseDescriptors = roots
			descriptors = append(descriptors, derived.Pool.Descriptors...)
		}
		checked.FuncSigs[name] = sig
	}
	return mergeSemanticReleaseDescriptors(checked, descriptors)
}

func inoutAllocationSummaryOwnsEveryLeafV1(
	sig FuncSig, typeName string, summary ReturnResourceSummary, types map[string]*TypeInfo,
) bool {
	leaves := allocationLeafTypesV1(typeName, types)
	if len(leaves) == 0 || len(summary) != len(leaves) {
		return false
	}
	seen := map[ResourceProvenance]bool{}
	for leaf, leafType := range leaves {
		provenance := summary[leaf]
		if len(provenance) != 1 {
			return false
		}
		source := provenance[0]
		if source.ParamIndex < 0 || source.ParamIndex >= len(sig.ParamTypes) ||
			releaseOwnershipAt(sig.ParamOwnership, source.ParamIndex) != "consume" || seen[source] {
			return false
		}
		seen[source] = true
		sourceLeaves := allocationLeafTypesV1(sig.ParamTypes[source.ParamIndex], types)
		if sourceLeaves[source.ParamPath] != leafType {
			return false
		}
	}
	return true
}

func allocationLeafTypesV1(typeName string, types map[string]*TypeInfo) map[string]string {
	out, visiting := map[string]string{}, map[string]bool{}
	var visit func(string, string)
	visit = func(name, path string) {
		if ownedAllocationSliceType(name) {
			out[path] = name
			return
		}
		info := types[name]
		if info == nil || visiting[name] {
			return
		}
		visiting[name] = true
		defer delete(visiting, name)
		switch info.Kind {
		case TypeStruct:
			for _, field := range info.Fields {
				visit(field.TypeName, resourceFieldPath(path, field.Name))
			}
		case TypeEnum:
			for _, row := range info.EnumCases {
				for index, child := range row.PayloadTypes {
					visit(child, resourceEnumPayloadPath(path, row.Ordinal, index))
				}
			}
		case TypeArray, TypeOptional:
			visit(info.ElemType, resourceElementPath(path))
		}
	}
	visit(typeName, "")
	return out
}

// A consume-to-inout summary returns a new owned generation. Retaining the
// destination's old borrowed aliases would make its drop consume the old view.
func applyInoutAllocationAuthorityV1(
	call *frontend.CallExpr, sig FuncSig, funcs map[string]FuncSig,
	types map[string]*TypeInfo, module string, imports map[string]string, state *regionState,
) {
	if call == nil || state == nil {
		return
	}
	type replacement struct {
		leaves   []string
		owners   []string
		typeName string
	}
	replacements := map[string]replacement{}
	for index, summary := range sig.InoutSliceOwnerSummary {
		if index < 0 || index >= len(sig.ParamTypes) || index >= len(call.Args) ||
			!inoutAllocationSummaryOwnsEveryLeafV1(sig, sig.ParamTypes[index], summary, types) {
			continue
		}
		target, named := resourcePathForExpr(call.Args[index])
		if !named {
			continue
		}
		var leaves []string
		for leaf, origins := range summary {
			origin := origins[0]
			if origin.ParamIndex >= len(call.Args) {
				continue
			}
			authority := ownedAllocationTreeFromExpr(call.Args[origin.ParamIndex],
				sig.ParamTypes[origin.ParamIndex], funcs, types, module, imports, state)
			if _, owned := authority[origin.ParamPath]; owned {
				leaves = append(leaves, leaf)
			}
		}
		if len(leaves) == len(summary) {
			next := replacement{leaves: leaves, typeName: sig.ParamTypes[index]}
			for _, leaf := range leaves {
				path := joinResourcePath(target, leaf)
				if ownedAllocationPathHasAuthority(path, state) {
					next.owners = append(next.owners, state.canonicalResourcePath(path))
				}
			}
			replacements[target] = next
		}
	}
	// Snapshot every source before changing any destination state.
	for target, next := range replacements {
		retireAllocationAliasesForOverwriteV1(target, next.typeName, call, types, state, call.At)
		for _, owner := range next.owners {
			state.markConsumedDirect(owner, call.At)
			delete(state.ownedAllocationSlices, owner)
		}
		// Keep the newly applied owner-summary provenance for callers that
		// forward this result. Only the previous region borrow has ended.
		for path := range state.regionVars {
			if path == target || ownershipPathPrefix(target, path) {
				state.bindRegion(path, regionNone)
			}
		}
		state.clearBorrowedPtrAliasTree(target)
		for alias := range state.ownershipAliases {
			if alias == target || ownershipPathPrefix(target, alias) {
				delete(state.ownershipAliases, alias)
			}
		}
		state.clearConsumedTreeDirect(target)
		for _, leaf := range next.leaves {
			state.ownedAllocationSlices[joinResourcePath(target, leaf)] = true
		}
	}
}
