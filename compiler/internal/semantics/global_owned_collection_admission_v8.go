package semantics

import "tetra_language/compiler/internal/frontend"

func globalCollectionLayoutV8(info *TypeInfo) bool {
	return info != nil && info.Kind == TypeSlice && info.CollectionElement != nil &&
		len(info.CollectionElement.OwnedLeaves) != 0 && info.CollectionValue != nil
}

func emptyGlobalCollectionValueV8(root globalProcessRootV7,
	types map[string]*TypeInfo,
) frontend.Expr {
	info := types[root.typeName]
	if !globalCollectionLayoutV8(info) {
		return nil
	}
	at := root.decl.At
	return &frontend.CallExpr{At: at, Name: "core.collection_new",
		TypeArgs: []frontend.TypeRef{{At: at, Name: info.ElemType}},
		Args:     []frontend.Expr{frontend.NewDecimalNumberExpr(at, 0)}}
}

// Callee replacements still pass the checked fresh-producer, no-alias and
// physical inout token-writeback validators. Whole allocation-only roots use
// the exact private source facts in global_owned_writeback_v10.go.
func globalCalleeReplacementV8(fn *frontend.FuncDecl, target frontend.Expr,
	typeName string, required map[string]map[int]bool,
	roots []globalProcessRootV7, names map[string]int, types map[string]*TypeInfo,
) bool {
	if globalCalleeLeafReplacementV12(fn, target, typeName, required, roots, names, types) {
		return true
	}
	if index, indexed := target.(*frontend.IndexExpr); indexed {
		name, _, rooted := globalRootExprTypeV7(index.Base, roots, names, types)
		// Element tokens remain in the backing record. The existing collection
		// source and release validators prove the exact put, including old cleanup.
		return rooted && globalCollectionLayoutV8(types[name])
	}
	_, bare := target.(*frontend.IdentExpr)
	return bare && globalOwnedWritebackTypeV10(typeName, types)
}

func globalCollectionPutSourceV8(assign *frontend.AssignStmt,
	roots []globalProcessRootV7, names map[string]int, types map[string]*TypeInfo,
) error {
	index, indexed := assign.Target.(*frontend.IndexExpr)
	if !indexed {
		return nil
	}
	name, _, rooted := globalRootExprTypeV7(index.Base, roots, names, types)
	if !rooted || !globalCollectionLayoutV8(types[name]) {
		return nil
	}
	if _, named := assign.Value.(*frontend.IdentExpr); !named {
		return globalRootErrorV7(assign.At,
			"collection put requires a named owned element with checked transfer authority")
	}
	return nil
}
