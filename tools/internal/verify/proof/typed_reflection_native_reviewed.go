package proof

import (
	"go/ast"
	"go/token"
	"go/types"
)

const (
	nativePackage = "tetra_language/compiler/driver"
	nativeClone   = "cloneLoopCurrentOwnerNativeValueV1"
	nativePrepare = "prepareLoopCurrentOwnerNativeSourceIRPermitV1"
	nativeVerify  = "loopCurrentOwnerNativeSourceIRPermitV1.verifySourceIRV1"
	nativeRoot    = "tetra_language/compiler/driver.loopCurrentOwnerNativeSourcesV1"
)

type reviewedNativeSource struct {
	clone, prepare, verify          *ast.FuncDecl
	call                            *ast.CallExpr
	copyCall, sourceEqual, keyEqual *ast.CallExpr
	sourcesWrite, sourcesRead       *ast.SelectorExpr
	keysAddress, keysRead           *ast.SelectorExpr
	origin, copyValue               *types.Var
	originType                      types.Type
}

func nativeReviewFunction(pkg *typedPackage, fn *ast.FuncDecl) bool {
	if plainImport(pkg.meta.ImportPath) != nativePackage {
		return false
	}
	object, ok := pkg.info.Defs[fn.Name].(*types.Func)
	if !ok {
		return false
	}
	switch typedFunctionKey(object) {
	case nativeClone, nativePrepare, nativeVerify:
		return true
	}
	return false
}

func (r *reviewedNativeSource) boundReflection(call *ast.CallExpr) bool {
	return call == r.copyCall || call == r.sourceEqual || call == r.keyEqual
}

func (r *reviewedNativeSource) cloneCall(
	node ast.Node, id *ast.Ident, parents map[ast.Node]ast.Node,
	pkg *typedPackage, callee *ast.FuncDecl, group string,
) bool {
	if pkg.meta.ImportPath == "" || callee != r.clone {
		return false
	}
	call := reviewedDirectCall(id, parents)
	return call != nil && (node == r.prepare && call == r.call ||
		node == r.clone && group == nativeReflectionGroup)
}

// All compiled variants matter: the package-under-test variant contains its test files.
func (s *TypedProcessClassifier) reviewedNativeSource(pkg *typedPackage) *reviewedNativeSource {
	if s.nativeReviews == nil {
		s.nativeReviews = map[*typedPackage]*reviewedNativeSource{}
	}
	if review, ok := s.nativeReviews[pkg]; ok {
		return review
	}
	s.nativeReviews[pkg] = nil
	review := s.nativeSourceInPackage(pkg)
	if review == nil {
		return nil
	}
	for _, meta := range s.packages {
		if meta.Dir != pkg.meta.Dir || plainImport(meta.ImportPath) != nativePackage ||
			meta.ImportPath == pkg.meta.ImportPath {
			continue
		}
		other, err := s.check(meta)
		if err != nil || s.nativeSourceInPackage(other) == nil {
			return nil
		}
	}
	s.nativeReviews[pkg] = review
	return review
}

func (s *TypedProcessClassifier) nativeSourceInPackage(pkg *typedPackage) *reviewedNativeSource {
	if pkg == nil || plainImport(pkg.meta.ImportPath) != nativePackage ||
		len(pkg.files) == 0 || len(pkg.meta.CgoFiles) != 0 {
		return nil
	}
	r := &reviewedNativeSource{clone: pkg.functions[nativeClone],
		prepare: pkg.functions[nativePrepare], verify: pkg.functions[nativeVerify]}
	if r.clone == nil || r.prepare == nil || r.verify == nil ||
		r.prepare.Body == nil || r.verify.Body == nil ||
		sourceNodeDigest(pkg, r.clone) != nativeSourceDigests.clone {
		return nil
	}
	var cloneStmt, sourceStmt *ast.AssignStmt
	var compare *ast.UnaryExpr
	var keysLoop *ast.RangeStmt
	var cloneCount, sourceCount, compareCount, keysCount int
	ast.Inspect(r.prepare.Body, func(node ast.Node) bool {
		if stmt, ok := node.(*ast.AssignStmt); ok {
			switch sourceNodeDigest(pkg, stmt) {
			case nativeSourceDigests.call:
				cloneStmt, cloneCount = stmt, cloneCount+1
			case nativeSourceDigests.assign:
				sourceStmt, sourceCount = stmt, sourceCount+1
			}
		}
		return true
	})
	ast.Inspect(r.verify.Body, func(node ast.Node) bool {
		switch node := node.(type) {
		case *ast.UnaryExpr:
			if sourceNodeDigest(pkg, node) == nativeSourceDigests.compare {
				compare, compareCount = node, compareCount+1
			}
		case *ast.RangeStmt:
			if sourceNodeDigest(pkg, node) == nativeSourceDigests.keys {
				keysLoop, keysCount = node, keysCount+1
			}
		}
		return true
	})
	if cloneCount != 1 || sourceCount != 1 || compareCount != 1 || keysCount != 1 ||
		len(cloneStmt.Lhs) != 2 || len(cloneStmt.Rhs) != 1 || cloneStmt.Tok != token.DEFINE ||
		len(sourceStmt.Lhs) != 1 || len(sourceStmt.Rhs) != 1 || sourceStmt.Tok != token.ASSIGN {
		return nil
	}
	copyID, ok := cloneStmt.Lhs[0].(*ast.Ident)
	if !ok {
		return nil
	}
	r.copyValue, ok = pkg.info.Defs[copyID].(*types.Var)
	if !ok {
		return nil
	}
	r.call, ok = cloneStmt.Rhs[0].(*ast.CallExpr)
	if !ok || len(r.call.Args) != 3 || r.call.Ellipsis.IsValid() {
		return nil
	}
	cloneID, ok := r.call.Fun.(*ast.Ident)
	if !ok || pkg.info.Uses[cloneID] != pkg.info.Defs[r.clone.Name] {
		return nil
	}
	rootCall, ok := r.call.Args[0].(*ast.CallExpr)
	if !ok || !nativeReflectFunction(pkg, rootCall, "ValueOf") || len(rootCall.Args) != 1 {
		return nil
	}
	root := pkg.info.TypeOf(rootCall.Args[0])
	if root == nil ||
		types.TypeString(root, func(p *types.Package) string { return p.Path() }) != nativeRoot {
		return nil
	}
	reads, known := s.reflectionType(root)
	if !known || reads {
		return nil
	}
	makeCall, ok := r.call.Args[1].(*ast.CallExpr)
	if !ok || len(makeCall.Args) != 1 || makeCall.Ellipsis.IsValid() {
		return nil
	}
	makeID, ok := makeCall.Fun.(*ast.Ident)
	builtin, builtinOK := pkg.info.Uses[makeID].(*types.Builtin)
	if !ok || !builtinOK || builtin.Name() != "make" {
		return nil
	}
	signature, ok := pkg.info.Defs[r.clone.Name].Type().(*types.Signature)
	if !ok || signature.Params().Len() != 3 ||
		!types.Identical(pkg.info.TypeOf(makeCall), signature.Params().At(1).Type()) {
		return nil
	}
	if _, ok := types.Unalias(pkg.info.TypeOf(makeCall)).Underlying().(*types.Map); !ok {
		return nil
	}
	address, ok := r.call.Args[2].(*ast.UnaryExpr)
	if !ok || address.Op != token.AND {
		return nil
	}
	r.keysAddress, ok = address.X.(*ast.SelectorExpr)
	if !ok {
		return nil
	}
	originID, ok := r.keysAddress.X.(*ast.Ident)
	if !ok {
		return nil
	}
	r.origin, ok = pkg.info.Uses[originID].(*types.Var)
	if !ok || !nativeOriginInitialization(pkg, r.prepare, r.origin, r.call.Pos()) {
		return nil
	}
	pointer, ok := types.Unalias(r.origin.Type()).(*types.Pointer)
	if !ok {
		return nil
	}
	r.originType = types.Unalias(pointer.Elem())
	named, ok := r.originType.(*types.Named)
	if !ok || named.Obj().Pkg() == nil || named.Obj().Pkg().Path() != nativePackage ||
		named.Obj().Name() != "loopCurrentOwnerNativeSourceIROriginV1" {
		return nil
	}
	structure, ok := named.Underlying().(*types.Struct)
	if !ok {
		return nil
	}
	sources, keys := nativeOriginFields(structure)
	if sources == nil || keys == nil || !nativeField(pkg, r.keysAddress, keys) {
		return nil
	}
	r.sourcesWrite, ok = sourceStmt.Lhs[0].(*ast.SelectorExpr)
	if !ok || !nativeField(pkg, r.sourcesWrite, sources) ||
		!nativeIdentUse(pkg, r.sourcesWrite.X, r.origin) {
		return nil
	}
	r.copyCall, ok = sourceStmt.Rhs[0].(*ast.CallExpr)
	if !ok || len(r.copyCall.Args) != 0 || !nativeReflectMethod(pkg, r.copyCall, "Interface") {
		return nil
	}
	copySelector := r.copyCall.Fun.(*ast.SelectorExpr)
	if !nativeIdentUse(pkg, copySelector.X, r.copyValue) {
		return nil
	}
	r.sourceEqual, ok = compare.X.(*ast.CallExpr)
	if compare.Op != token.NOT || !ok || !nativeReflectFunction(pkg, r.sourceEqual, "DeepEqual") ||
		len(r.sourceEqual.Args) != 2 || !types.Identical(pkg.info.TypeOf(r.sourceEqual.Args[0]), root) {
		return nil
	}
	r.sourcesRead, ok = r.sourceEqual.Args[1].(*ast.SelectorExpr)
	if !ok || !nativeField(pkg, r.sourcesRead, sources) {
		return nil
	}
	r.keysRead, ok = keysLoop.X.(*ast.SelectorExpr)
	if !ok || !nativeField(pkg, r.keysRead, keys) {
		return nil
	}
	var equalCount int
	ast.Inspect(keysLoop.Body, func(node ast.Node) bool {
		if call, ok := node.(*ast.CallExpr); ok && nativeReflectFunction(pkg, call, "DeepEqual") {
			r.keyEqual, equalCount = call, equalCount+1
		}
		return true
	})
	if equalCount != 1 || len(r.keyEqual.Args) != 2 ||
		!nativePackageUsesSafe(pkg, r, sources, keys, copySelector.X) {
		return nil
	}
	return r
}

func nativeReflectFunction(pkg *typedPackage, call *ast.CallExpr, name string) bool {
	selector, ok := call.Fun.(*ast.SelectorExpr)
	if !ok || pkg.info.Selections[selector] != nil {
		return false
	}
	fn, ok := pkg.info.Uses[selector.Sel].(*types.Func)
	return ok && fn.Pkg() != nil && fn.Pkg().Path() == "reflect" && fn.Name() == name
}

func nativeReflectMethod(pkg *typedPackage, call *ast.CallExpr, name string) bool {
	selector, ok := call.Fun.(*ast.SelectorExpr)
	if !ok || pkg.info.Selections[selector] == nil {
		return false
	}
	fn, ok := pkg.info.Uses[selector.Sel].(*types.Func)
	return ok && fn.Pkg() != nil && fn.Pkg().Path() == "reflect" && fn.Name() == name
}

func nativeIdentUse(pkg *typedPackage, expr ast.Expr, variable *types.Var) bool {
	id, ok := expr.(*ast.Ident)
	return ok && pkg.info.Uses[id] == variable
}

func nativeField(pkg *typedPackage, selector *ast.SelectorExpr, field *types.Var) bool {
	selection := pkg.info.Selections[selector]
	return selection != nil && selection.Kind() == types.FieldVal && selection.Obj() == field
}

func nativeOriginFields(structure *types.Struct) (*types.Var, *types.Var) {
	var sources, keys *types.Var
	for i := 0; i < structure.NumFields(); i++ {
		field := structure.Field(i)
		switch field.Name() {
		case "sources":
			sources = field
		case "mapKeys":
			keys = field
		}
	}
	return sources, keys
}

func nativeOriginInitialization(
	pkg *typedPackage, fn *ast.FuncDecl, variable *types.Var, before token.Pos,
) bool {
	valid, count := false, 0
	ast.Inspect(fn.Body, func(node ast.Node) bool {
		stmt, ok := node.(*ast.AssignStmt)
		if !ok {
			return true
		}
		for _, lhs := range stmt.Lhs {
			id, ok := lhs.(*ast.Ident)
			if !ok || pkg.info.Defs[id] != variable {
				continue
			}
			count++
			if stmt.Tok != token.DEFINE || len(stmt.Lhs) != 1 || len(stmt.Rhs) != 1 ||
				stmt.End() >= before {
				continue
			}
			address, ok := stmt.Rhs[0].(*ast.UnaryExpr)
			if !ok || address.Op != token.AND {
				continue
			}
			_, valid = address.X.(*ast.CompositeLit)
		}
		return true
	})
	return count == 1 && valid
}

// Reject other uses, including escapes of the key slice and whole-origin writes.
func nativePackageUsesSafe(
	pkg *typedPackage, r *reviewedNativeSource, sources, keys *types.Var, copyUse ast.Expr,
) bool {
	clone := pkg.info.Defs[r.clone.Name]
	externalCalls, safe := 0, true
	for _, file := range pkg.files {
		parents := nodeParents(file)
		ast.Inspect(file, func(node ast.Node) bool {
			if !safe {
				return false
			}
			switch node := node.(type) {
			case *ast.Ident:
				object := pkg.info.Uses[node]
				if object == clone {
					call := reviewedDirectCall(node, parents)
					if call == nil {
						safe = false
					} else if r.clone.Pos() <= call.Pos() && call.End() <= r.clone.End() {
						// The exact clone body is separately bound.
					} else if call == r.call {
						externalCalls++
					} else {
						safe = false
					}
				}
				if object == r.copyValue && node != copyUse {
					safe = false
				}
				if object == r.origin {
					switch parent := parents[node].(type) {
					case *ast.AssignStmt:
						for _, lhs := range parent.Lhs {
							if lhs == node {
								safe = false
							}
						}
					case *ast.UnaryExpr:
						if parent.Op == token.AND {
							safe = false
						}
					}
				}
			case *ast.SelectorExpr:
				selection := pkg.info.Selections[node]
				if selection != nil && selection.Kind() == types.FieldVal {
					switch selection.Obj() {
					case sources:
						safe = node == r.sourcesWrite || node == r.sourcesRead
					case keys:
						safe = node == r.keysAddress || node == r.keysRead
					}
				}
			case *ast.CompositeLit:
				if typ := pkg.info.TypeOf(node); typ != nil && types.Identical(typ, r.originType) {
					for _, element := range node.Elts {
						item, ok := element.(*ast.KeyValueExpr)
						if !ok {
							safe = false
							break
						}
						key, ok := item.Key.(*ast.Ident)
						if !ok || pkg.info.Uses[key] == sources || pkg.info.Uses[key] == keys {
							safe = false
						}
					}
				}
			case *ast.AssignStmt:
				for _, lhs := range node.Lhs {
					if typ := pkg.info.TypeOf(lhs); typ != nil && types.Identical(typ, r.originType) {
						safe = false
					}
				}
			}
			return safe
		})
		if !safe {
			return false
		}
	}
	return externalCalls == 1
}
