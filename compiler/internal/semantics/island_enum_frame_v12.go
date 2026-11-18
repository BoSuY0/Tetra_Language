package semantics

import (
	"tetra_language/compiler/internal/frontend"
	"tetra_language/compiler/internal/releasecontract"
)

// IslandEnumNamedNestedConsumedSourceV12 proves one immutable nested enum
// construction that is immediately consumed by a direct scalar-return call.
// The inner constructor is the only source of the one guarded Island leaf.
func IslandEnumNamedNestedConsumedSourceV12(
	fn CheckedFunc,
	call *frontend.CallExpr,
	rootName string,
	rootType string,
	types map[string]*TypeInfo,
) bool {
	if !fn.CanonicalAggregateReleaseV1 ||
		fn.Decl == nil || fn.Decl.Async || fn.Decl.HasThrows || fn.Decl.Closure ||
		fn.Async || fn.ThrowsType != "" || call == nil || rootName == "" ||
		rootType == "" || len(call.Args) != 1 {
		return false
	}
	rootLocal, found := fn.Locals[rootName]
	rootInfo := types[rootType]
	if !found || rootLocal.TypeName != rootType || rootLocal.Mutable ||
		rootLocal.ActorField || rootInfo == nil || rootInfo.Kind != TypeEnum {
		return false
	}
	leaves, supported := OwnedReleaseGuardedLeavesV2(rootType, types)
	if !supported || len(leaves) != 1 || leaves[0].TypeName != "island" ||
		len(leaves[0].Guards) < 2 ||
		!IslandConsumedGuardChainV2(rootType, leaves[0], types) {
		return false
	}
	stmts := fn.Decl.Body
	if len(stmts) == 1 {
		unsafe, ok := stmts[0].(*frontend.UnsafeStmt)
		if !ok {
			return false
		}
		stmts = unsafe.Body
	}
	if len(stmts) != 3 {
		return false
	}
	inner, innerOK := stmts[0].(*frontend.LetStmt)
	root, rootOK := stmts[1].(*frontend.LetStmt)
	ret, returnOK := stmts[2].(*frontend.ReturnStmt)
	if !innerOK || !rootOK || !returnOK || inner.Name == "" ||
		inner.Name == rootName || inner.Mutable || inner.Const ||
		root.Name != rootName || root.Mutable || root.Const || ret.Value != call {
		return false
	}
	argument, named := call.Args[0].(*frontend.IdentExpr)
	outer, constructed := root.Value.(*frontend.CallExpr)
	if !named || argument.Name != rootName || !constructed ||
		outer.ResolvedType != rootType || len(outer.Args) != 1 {
		return false
	}
	variantName := ""
	for _, variant := range rootInfo.EnumCases {
		if outer.Name == rootType+"."+variant.Name &&
			len(variant.PayloadTypes) == 1 && len(variant.PayloadSlots) == 1 {
			if variantName != "" {
				return false
			}
			variantName = variant.Name
		}
	}
	if variantName == "" {
		return false
	}
	variant := rootInfo.CaseMap[variantName]
	source, named := outer.Args[0].(*frontend.IdentExpr)
	innerLocal, found := fn.Locals[inner.Name]
	innerInfo := types[variant.PayloadTypes[0]]
	return named && source.Name == inner.Name && found &&
		innerLocal.TypeName == variant.PayloadTypes[0] && !innerLocal.Mutable &&
		!innerLocal.ActorField && innerInfo != nil && innerInfo.Kind == TypeEnum &&
		IslandConsumedDirectConstructionV2(
			inner.Value, variant.PayloadTypes[0], types,
		)
}

// IslandEnumNestedConsumedParamV12 proves the exact scalar sink used by a
// named nested Island source. Caller construction and physical transport need
// separate proofs before this entry can receive release authority.
func IslandEnumNestedConsumedParamV12(
	fn CheckedFunc,
	rootName string,
	rootType string,
	types map[string]*TypeInfo,
) bool {
	if !fn.CanonicalAggregateReleaseV1 || fn.Decl == nil ||
		fn.Decl.Async || fn.Decl.HasThrows || fn.Decl.Closure || fn.Async ||
		fn.ThrowsType != "" || fn.ReturnType != "i32" || fn.ReturnSlots != 1 ||
		fn.TouchesMutableGlobals || len(fn.Effects) != 0 || rootName == "" ||
		rootType == "" || len(fn.Decl.Params) != 1 || len(fn.Decl.Body) != 1 {
		return false
	}
	param := fn.Decl.Params[0]
	local, found := fn.Locals[rootName]
	info := types[rootType]
	if param.Name != rootName || param.Type.Name != rootType ||
		param.Ownership != "consume" || !found || local.TypeName != rootType ||
		local.Mutable || local.ActorField || info == nil || info.Kind != TypeEnum {
		return false
	}
	ret, ok := fn.Decl.Body[0].(*frontend.ReturnStmt)
	if !ok {
		return false
	}
	zero, ok := ret.Value.(*frontend.NumberExpr)
	value, exact := zero.Int32Value()
	if !ok || !exact || value != 0 {
		return false
	}
	leaves, supported := OwnedReleaseGuardedLeavesV2(rootType, types)
	return supported && len(leaves) == 1 && leaves[0].TypeName == "island" &&
		len(leaves[0].Guards) == 2 &&
		leaves[0].Guards[0].Kind == releasecontract.ReleaseGuardEnumTagEq &&
		leaves[0].Guards[1].Kind == releasecontract.ReleaseGuardEnumTagEq &&
		IslandConsumedGuardChainV2(rootType, leaves[0], types)
}
