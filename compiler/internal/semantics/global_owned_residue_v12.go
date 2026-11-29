package semantics

import "tetra_language/compiler/internal/frontend"

// An omitted mutable String root starts with the same inactive image value as
// an explicit empty literal. The image-root proof gives it a zero owner token,
// so the provider never receives that pointer.
func emptyGlobalImageStringValueV12(root globalProcessRootV7) frontend.Expr {
	if root.decl == nil || root.decl.Init != nil || !root.decl.Mutable ||
		root.typeName != "str" {
		return nil
	}
	return &frontend.StringLitExpr{At: root.decl.At}
}

// globalOwnedReplacementTargetTypeV12 admits either the complete root or its
// only allocation leaf. A field admission cannot hide a sibling owner.
func globalOwnedReplacementTargetTypeV12(target frontend.Expr, root, rootType string,
	types map[string]*TypeInfo,
) (string, bool) {
	path, named := resourcePathForExpr(target)
	if !named || !globalOwnedWritebackTypeV10(rootType, types) {
		return "", false
	}
	if path == root {
		return rootType, true
	}
	relative, belowRoot := resourcePathRelativeTo(path, root)
	leaves, supported := OwnedAllocationLeavesV1(rootType, types)
	if !belowRoot || !supported || len(leaves) != 1 ||
		leaves[0].Path != relative ||
		leaves[0].TypeName != "str" && !ownedAllocationSliceType(leaves[0].TypeName) {
		return "", false
	}
	return leaves[0].TypeName, true
}

func globalOwnedReplacementRootIndexV12(target frontend.Expr,
	roots []globalProcessRootV7, names map[string]int, types map[string]*TypeInfo,
) (int, bool) {
	_, index, rooted := globalRootExprTypeV7(target, roots, names, types)
	return index, rooted
}

func globalOwnedWholeRootTargetV12(target frontend.Expr, root string) bool {
	path, named := resourcePathForExpr(target)
	return named && path == root
}

// A direct field replacement is safe only for the sole allocation leaf of an
// allocation-only process root. Later source, descriptor, PLIR, and physical
// token checks still authenticate the producer and writeback.
func globalCalleeLeafReplacementV12(fn *frontend.FuncDecl, target frontend.Expr,
	typeName string, required map[string]map[int]bool, roots []globalProcessRootV7,
	names map[string]int, types map[string]*TypeInfo,
) bool {
	if _, field := target.(*frontend.FieldAccessExpr); !field {
		return false
	}
	targetType, index, rooted := globalRootExprTypeV7(target, roots, names, types)
	if !rooted || index >= len(roots) || !required[fn.Name][index] {
		return false
	}
	replacementType, supported := globalOwnedReplacementTargetTypeV12(
		target, roots[index].decl.Name, roots[index].typeName, types,
	)
	return supported && replacementType == typeName && targetType == typeName
}

func globalOwnedRootWrittenV12(body []frontend.Stmt, root, rootType string,
	types map[string]*TypeInfo,
) bool {
	written := false
	_, _ = rewriteGlobalNodesV7(body, func(node any) (any, error) {
		if assign, ok := node.(*frontend.AssignStmt); ok && !written {
			_, written = globalOwnedReplacementTargetTypeV12(
				assign.Target, root, rootType, types,
			)
		}
		return node, nil
	})
	return written
}

func globalOwnedAssignmentTargetV12(target frontend.Expr, roots map[string]bool,
	inoutTypes, localTypes map[string]string, types map[string]*TypeInfo,
) (string, string, bool) {
	root := rootIdentForGlobalArrayV7(target)
	if root == "" || !roots[root] {
		return "", "", false
	}
	rootType := inoutTypes[root]
	if rootType == "" {
		rootType = localTypes[root]
	}
	replacementType, supported := globalOwnedReplacementTargetTypeV12(
		target, root, rootType, types,
	)
	return root, replacementType, supported
}

// Collapse only an immutable, immediately consumed, single-use owner local.
// Moving its direct call into the next assignment preserves evaluation order
// and lets the existing fresh-producer and release validators see the source.
func inlineGlobalFreshTransfersV12(fn *frontend.FuncDecl, body []frontend.Stmt,
	roots []globalProcessRootV7, names map[string]int, types map[string]*TypeInfo,
	moduleName string, imports map[string]string,
) ([]frontend.Stmt, bool) {
	if fn == nil || len(body) < 2 {
		return body, false
	}
	out := make([]frontend.Stmt, 0, len(body))
	changed := false
	for index := 0; index < len(body); index++ {
		if index+1 >= len(body) {
			out = append(out, body[index])
			continue
		}
		decl, declared := body[index].(*frontend.LetStmt)
		assign, assigned := body[index+1].(*frontend.AssignStmt)
		if !declared || !assigned {
			out = append(out, body[index])
			continue
		}
		call, called := decl.Value.(*frontend.CallExpr)
		id, named := assign.Value.(*frontend.IdentExpr)
		if !called || !named || decl.Mutable || decl.Const ||
			assign.CompoundValue != nil {
			out = append(out, body[index])
			continue
		}
		rootIndex, rooted := globalOwnedReplacementRootIndexV12(
			assign.Target, roots, names, types,
		)
		if id.Name != decl.Name || !rooted || rootIndex >= len(roots) ||
			!globalOwnedFreshTransferSingleUseV12(fn, decl.Name) {
			out = append(out, body[index])
			continue
		}
		declType, err := resolveTypeName(&decl.Type, moduleName, imports)
		if err != nil {
			out = append(out, body[index])
			continue
		}
		replacementType, supported := globalOwnedReplacementTargetTypeV12(
			assign.Target, roots[rootIndex].decl.Name, roots[rootIndex].typeName, types,
		)
		if !supported || declType != replacementType {
			out = append(out, body[index])
			continue
		}
		copy := *assign
		copy.Value = call
		out = append(out, &copy)
		index++
		changed = true
	}
	return out, changed
}

func globalOwnedFreshTransferSingleUseV12(fn *frontend.FuncDecl, name string) bool {
	bindings := 0
	uses := 0
	for _, param := range fn.Params {
		if param.Name == name {
			bindings++
		}
	}
	_, _ = rewriteGlobalNodesV7(fn.Body, func(node any) (any, error) {
		switch value := node.(type) {
		case *frontend.LetStmt:
			if value.Name == name {
				bindings++
			}
		case *frontend.IfLetStmt:
			if value.Name == name || value.ValueLocal == name {
				bindings++
			}
		case *frontend.ForRangeStmt:
			if value.Name == name {
				bindings++
			}
		case *frontend.IdentExpr:
			if value.Name == name {
				uses++
			}
		}
		return node, nil
	})
	return bindings == 1 && uses == 1
}
