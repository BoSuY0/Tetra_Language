package semantics

import (
	"tetra_language/compiler/internal/frontend"
	"tetra_language/compiler/internal/releasecontract"
)

// CheckedIslandMixedConsumedFrameV2 repeats an exact immutable source frame.
// It grants no release binding. Lowering and the physical caller proof must
// independently authenticate each live capability or inactive guard chain.
func CheckedIslandMixedConsumedFrameV2(fn CheckedFunc, call *frontend.CallExpr, rootName, rootType,
	rootDescriptor string,
	types map[string]*TypeInfo, funcs map[string]FuncSig) (*frontend.LetStmt, bool) {
	if !fn.ExplicitMemoryRuntimeV2 || !fn.CanonicalAggregateReleaseV1 || fn.Decl == nil ||
		fn.Async || fn.ThrowsType != "" || fn.ReturnType != "i32" || len(fn.Decl.Params) != 0 ||
		len(fn.Decl.Body) != 1 || call == nil || rootName == "" || rootDescriptor == "" {
		return nil, false
	}
	leaves, supported := OwnedReleaseGuardedLeavesV2(rootType, types)
	if !supported ||
		len(leaves) != 1 || leaves[0].TypeName != "island" || len(leaves[0].Guards) != 4 ||
		!IslandConsumedGuardChainV2(rootType, leaves[0], types) {
		return nil, false
	}
	unsafe, ok := fn.Decl.Body[0].(*frontend.UnsafeStmt)
	if !ok || len(unsafe.Body) != 9 {
		return nil, false
	}
	results := [4]string{}
	seen := map[string]bool{}
	active, inactive := 0, 0
	var selected *frontend.LetStmt
	for i := range results {
		root, rootOK := unsafe.Body[i].(*frontend.LetStmt)
		result, resultOK := unsafe.Body[i+4].(*frontend.LetStmt)
		if !rootOK || !resultOK || root.Name == "" || result.Name == "" || root.Mutable || root.Const ||
			result.Mutable || result.Const || root.Type.Name != rootType || result.Type.Name != "i32" ||
			seen[root.Name] || root.Name == result.Name || seen[result.Name] ||
			!IslandConsumedDirectConstructionV2(root.Value, rootType, types) {
			return nil, false
		}
		seen[root.Name], seen[result.Name] = true, true
		results[i] = result.Name
		direct, directOK := result.Value.(*frontend.CallExpr)
		if !directOK || direct == nil || len(direct.Args) != 1 {
			return nil, false
		}
		argument, argumentOK := direct.Args[0].(*frontend.IdentExpr)
		sig, found := funcs[direct.Name]
		if !argumentOK || argument.Name != root.Name || !found || sig.Async || sig.ThrowsType != "" ||
			sig.ReturnType != "i32" || sig.ReturnReleaseDescriptor != nil || !sig.ReleaseContractLocal ||
			sig.ReleaseLifecycleUnsupported !=
				"" || len(sig.ParamTypes) != 1 || sig.ParamTypes[0] != rootType ||
			len(sig.ParamOwnership) !=
				1 || sig.ParamOwnership[0] != "consume" || len(sig.ParamReleaseDescriptors) != 1 ||
			sig.ParamReleaseDescriptors[0] ==
				nil || sig.ParamReleaseDescriptors[0].Kind != releasecontract.DescriptorRefConcrete ||
			sig.ParamReleaseDescriptors[0].DescriptorID != rootDescriptor {
			return nil, false
		}
		if IslandConsumedLeafInactiveV2(root.Value, rootType, leaves[0].Path, types) {
			inactive++
		} else {
			active++
		}
		if direct == call && root.Name == rootName {
			selected = root
		}
	}
	ret, ok := unsafe.Body[8].(*frontend.ReturnStmt)
	if !ok || active !=
		1 || inactive != 3 || selected == nil || !islandMixedConsumedReturnV2(ret.Value, results[:]) {
		return nil, false
	}
	return selected, true
}

func islandMixedConsumedReturnV2(expr frontend.Expr, names []string) bool {
	if len(names) == 1 {
		name, ok := expr.(*frontend.IdentExpr)
		return ok && name.Name == names[0]
	}
	if len(names) == 0 {
		return false
	}
	plus, ok := expr.(*frontend.BinaryExpr)
	if !ok || plus.Op != frontend.TokenPlus {
		return false
	}
	last, ok := plus.Right.(*frontend.IdentExpr)
	return ok &&
		last.Name == names[len(names)-1] && islandMixedConsumedReturnV2(plus.Left, names[:len(names)-1])
}
