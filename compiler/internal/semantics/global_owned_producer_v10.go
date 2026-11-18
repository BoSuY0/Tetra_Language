package semantics

import (
	"fmt"
	"strings"

	"tetra_language/compiler/internal/frontend"
	"tetra_language/compiler/internal/module"
)

const globalFactoryPrefixV10 = "__tetra_global_factory_v10_"

// A literal constructor or allocating intrinsic needs the same checked owned
// result contract as a named producer. Scalar inputs keep evaluation at the
// source call site. No borrowed or consumed input can become a fresh result.
func prepareGlobalOwnedProducersV10(world *module.World, roots []globalProcessRootV7,
	names map[string]int, types map[string]*TypeInfo,
) (*module.World, error) {
	entry := world.ByModule[world.EntryModule]
	imports, err := collectImportAliases(entry)
	if err != nil {
		return nil, err
	}
	copy := *entry
	copy.Funcs = nil
	copy.Globals = append([]*frontend.GlobalDecl(nil), entry.Globals...)
	preparedBodies := make(map[*frontend.FuncDecl][]frontend.Stmt, len(entry.Funcs))
	transferChanged := false
	for _, fn := range entry.Funcs {
		body, changed := inlineGlobalFreshTransfersV12(
			fn, fn.Body, roots, names, types, entry.Module, imports,
		)
		preparedBodies[fn] = body
		transferChanged = transferChanged || changed
	}
	replaced := map[int]bool{}
	for _, fn := range entry.Funcs {
		if fn.Name == "main" {
			continue
		}
		_, err := rewriteGlobalNodesV7(preparedBodies[fn], func(node any) (any, error) {
			if assign, ok := node.(*frontend.AssignStmt); ok {
				if index, found := globalOwnedReplacementRootIndexV12(
					assign.Target, roots, names, types,
				); found {
					replaced[index] = true
				}
			}
			return node, nil
		})
		if err != nil {
			return nil, err
		}
	}
	var factories []*frontend.FuncDecl
	wrap := func(expr frontend.Expr, typeRef frontend.TypeRef,
		params []frontend.ParamDecl,
	) (frontend.Expr, error) {
		if !globalFactoryExpressionV10(expr) {
			return expr, nil
		}
		used := map[string]bool{}
		_, err := rewriteGlobalNodesV7(expr, func(node any) (any, error) {
			if id, ident := node.(*frontend.IdentExpr); ident {
				used[id.Name] = true
			}
			return node, nil
		})
		if err != nil {
			return nil, err
		}
		at := expr.Pos()
		name := fmt.Sprintf("%s%d", globalFactoryPrefixV10, len(factories))
		fn := &frontend.FuncDecl{Pos: at, Name: name, ReturnType: typeRef,
			Uses: []string{"alloc", "mem"},
			Body: []frontend.Stmt{&frontend.ReturnStmt{At: at, Value: expr}}}
		call := &frontend.CallExpr{At: at, Name: name}
		for _, param := range params {
			if !used[param.Name] {
				continue
			}
			typeName, err := resolveTypeName(&param.Type, entry.Module, imports)
			if err != nil {
				return nil, err
			}
			if param.Ownership != "" || typeName == "str" ||
				typeMayContainRegion(typeName, types) || typeMayContainPtr(typeName, types) ||
				globalTypeNeedsReleaseV7(typeName, types) {
				return nil, globalRootErrorV7(at,
					"replacement constructor input '%s' requires a scalar parameter", param.Name)
			}
			fn.Params = append(fn.Params, param)
			call.Args = append(call.Args, &frontend.IdentExpr{At: at, Name: param.Name})
			delete(used, param.Name)
		}
		if len(used) != 0 {
			return nil, globalRootErrorV7(at,
				"replacement constructor requires literal inputs or declared scalar parameters")
		}
		factories = append(factories, fn)
		return call, nil
	}
	for index, root := range roots {
		if _, image := root.decl.Init.(*frontend.StringLitExpr); image &&
			root.typeName == "str" && root.decl.Mutable && replaced[index] &&
			!globalOwnedImageStringReplacementV12(root, replaced[index], types) {
			return nil, globalRootErrorV7(root.decl.At,
				"image String global '%s' callee replacement requires "+
					"a canonical zero-owner input binding", root.decl.Name)
		}
		if _, literal := root.decl.Init.(*frontend.StructLitExpr); !literal || !replaced[index] ||
			!globalOwnedWritebackTypeV10(root.typeName, types) {
			continue
		}
		value, err := wrap(root.decl.Init, root.decl.Type, nil)
		if err != nil {
			return nil, err
		}
		decl := *root.decl
		decl.Init = value
		roots[index].decl = &decl
		for i, global := range copy.Globals {
			if global == root.decl {
				copy.Globals[i] = &decl
			}
		}
	}
	for _, fn := range entry.Funcs {
		clone := *fn
		body, err := rewriteGlobalNodesV7(preparedBodies[fn], func(node any) (any, error) {
			assign, assignment := node.(*frontend.AssignStmt)
			if !assignment || fn.Name == "main" {
				return node, nil
			}
			index, rooted := globalOwnedReplacementRootIndexV12(
				assign.Target, roots, names, types,
			)
			if !rooted || !globalOwnedWholeRootTargetV12(
				assign.Target, roots[index].decl.Name,
			) || !globalOwnedWritebackTypeV10(roots[index].typeName, types) {
				return node, nil
			}
			value, err := wrap(assign.Value, roots[index].decl.Type, fn.Params)
			if err != nil {
				return nil, err
			}
			assign.Value = value
			return node, nil
		})
		if err != nil {
			return nil, err
		}
		clone.Body = body.([]frontend.Stmt)
		copy.Funcs = append(copy.Funcs, &clone)
	}
	if len(factories) == 0 && !transferChanged {
		return world, nil
	}
	if len(factories) != 0 {
		for _, fn := range entry.Funcs {
			if strings.HasPrefix(fn.Name, globalFactoryPrefixV10) {
				return nil, globalRootErrorV7(fn.Pos,
					"reserved global factory name '%s'", fn.Name)
			}
		}
		for _, global := range entry.Globals {
			if strings.HasPrefix(global.Name, globalFactoryPrefixV10) {
				return nil, globalRootErrorV7(global.At,
					"reserved global factory name '%s'", global.Name)
			}
		}
		copy.Funcs = append(copy.Funcs, factories...)
	}
	result := *world
	result.Files = append([]*frontend.FileAST(nil), world.Files...)
	result.ByModule = make(map[string]*frontend.FileAST, len(world.ByModule))
	for name, file := range world.ByModule {
		result.ByModule[name] = file
	}
	for index, file := range result.Files {
		if file == entry {
			result.Files[index] = &copy
		}
	}
	result.ByModule[entry.Module] = &copy
	return &result, nil
}

func globalFactoryExpressionV10(expr frontend.Expr) bool {
	if _, literal := expr.(*frontend.StructLitExpr); literal {
		return true
	}
	if explicitCopyResultExpr(expr) {
		return true
	}
	if call, direct := expr.(*frontend.CallExpr); direct {
		_, allocation := canonicalOwnedAllocationSliceBuiltinReturnType(call.Name)
		return allocation
	}
	return false
}
