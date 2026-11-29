package semantics

import (
	"fmt"
	"strings"

	"tetra_language/compiler/internal/frontend"
	"tetra_language/compiler/internal/module"
)

const globalCollectionPutPrefixV14 = "__tetra_global_put_v14_"

// nameGlobalCollectionPutSourcesV14 gives a fresh struct constructor stored
// into a global collection element a private immutable local. The put then
// uses the existing named-source transfer, old-element cleanup and release
// validators unchanged. A constructor field is a scalar literal, a direct
// call or a function-local owner it moves; any other literal keeps the
// existing V8 refusal. The constructor still runs before the put; only a
// pure index (see globalCollectionPutLiteralV14) moves after it.
func nameGlobalCollectionPutSourcesV14(world *module.World, roots []globalProcessRootV7,
	names map[string]int, types map[string]*TypeInfo,
) (*module.World, error) {
	entry := world.ByModule[world.EntryModule]
	if entry == nil {
		return world, nil
	}
	imports, err := collectImportAliases(entry)
	if err != nil {
		return nil, err
	}
	for _, fn := range entry.Funcs {
		if fn == nil {
			continue
		}
		reserved := strings.HasPrefix(fn.Name, globalCollectionPutPrefixV14)
		_, _ = rewriteGlobalNodesV7(fn.Body, func(node any) (any, error) {
			if decl, ok := node.(*frontend.LetStmt); ok &&
				strings.HasPrefix(decl.Name, globalCollectionPutPrefixV14) {
				reserved = true
			}
			return node, nil
		})
		if reserved {
			return nil, globalRootErrorV7(fn.Pos,
				"reserved global put name prefix '%s' in '%s'",
				globalCollectionPutPrefixV14, fn.Name)
		}
	}
	globals := map[string]bool{}
	for _, global := range entry.Globals {
		if global != nil {
			globals[global.Name] = true
		}
	}
	counter := 0
	changed := false
	funcs := make([]*frontend.FuncDecl, 0, len(entry.Funcs))
	for _, fn := range entry.Funcs {
		if fn == nil {
			funcs = append(funcs, fn)
			continue
		}
		scope := globalPutScopeV14{params: map[string]bool{}, globals: globals}
		for _, param := range fn.Params {
			scope.params[param.Name] = true
		}
		scope.bound, err = globalEntryBoundNamesV14(fn.Body)
		if err != nil {
			return nil, err
		}
		expand := func(stmts []frontend.Stmt) []frontend.Stmt {
			var out []frontend.Stmt
			for index, stmt := range stmts {
				assign, ok := stmt.(*frontend.AssignStmt)
				typeRef, named := frontend.TypeRef{}, false
				if ok {
					typeRef, named = globalCollectionPutLiteralV14(assign, scope, roots,
						names, types, entry.Module, imports)
				}
				if !named {
					if out != nil {
						out = append(out, stmt)
					}
					continue
				}
				if out == nil {
					out = append(make([]frontend.Stmt, 0, len(stmts)+1), stmts[:index]...)
				}
				local := fmt.Sprintf("%s%d", globalCollectionPutPrefixV14, counter)
				counter++
				// Release plans are keyed by statement position, so the put
				// must not share the source of the named constructor.
				copy := *assign
				copy.At.Col++
				copy.Value = &frontend.IdentExpr{At: assign.Value.Pos(), Name: local}
				out = append(out, &frontend.LetStmt{At: assign.At, Name: local,
					Type: typeRef, Value: assign.Value}, &copy)
			}
			if out == nil {
				return stmts
			}
			changed = true
			return out
		}
		body, err := rewriteGlobalNodesV7(fn.Body, func(node any) (any, error) {
			switch value := node.(type) {
			case *frontend.IfStmt:
				value.Then, value.Else = expand(value.Then), expand(value.Else)
			case *frontend.IfLetStmt:
				value.Then, value.Else = expand(value.Then), expand(value.Else)
			case *frontend.WhileStmt:
				value.Body = expand(value.Body)
			case *frontend.ForRangeStmt:
				value.Body = expand(value.Body)
			case *frontend.UnsafeStmt:
				value.Body = expand(value.Body)
			case *frontend.MatchStmt:
				for index := range value.Cases {
					value.Cases[index].Body = expand(value.Cases[index].Body)
				}
			}
			return node, nil
		})
		if err != nil {
			return nil, err
		}
		clone := *fn
		clone.Body = expand(body.([]frontend.Stmt))
		funcs = append(funcs, &clone)
	}
	if !changed {
		return world, nil
	}
	copy := *entry
	copy.Funcs = funcs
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

type globalPutScopeV14 struct {
	params  map[string]bool
	bound   map[string]bool // over-approximate local bindings of the function
	globals map[string]bool
}

// The source must be a fresh struct constructor or a direct producer call
// whose result has the exact element type. A constructor field is a scalar
// literal, a direct call with plain arguments, or a function-local owner
// that the constructor moves, as the named form `let x: T = T(f: owner)`
// does (its checked local construction supplies the transfer authority).
// Naming the source moves its evaluation before the element index, which
// native lowering evaluates first. The index therefore must be a literal,
// or a call-free trap-free expression over function locals and parameters
// that the source never names (so no inout argument can change it) while
// the source calls no function-local binding.
func globalCollectionPutLiteralV14(assign *frontend.AssignStmt, scope globalPutScopeV14,
	roots []globalProcessRootV7, names map[string]int, types map[string]*TypeInfo,
	moduleName string, imports map[string]string,
) (frontend.TypeRef, bool) {
	target, indexed := assign.Target.(*frontend.IndexExpr)
	if !indexed || assign.CompoundValue != nil {
		return frontend.TypeRef{}, false
	}
	base, direct := target.Base.(*frontend.IdentExpr)
	if !direct {
		return frontend.TypeRef{}, false
	}
	index, rooted := names[base.Name]
	if !rooted || index >= len(roots) || !globalCollectionLayoutV8(types[roots[index].typeName]) {
		return frontend.TypeRef{}, false
	}
	var typeRef frontend.TypeRef
	reads := map[string]bool{}
	var calls []string
	switch value := assign.Value.(type) {
	case *frontend.StructLitExpr:
		if len(value.Fields) == 0 {
			return frontend.TypeRef{}, false
		}
		typeRef = value.Type
		for _, field := range value.Fields {
			switch item := field.Value.(type) {
			case *frontend.NumberExpr, *frontend.BoolLitExpr:
			case *frontend.CallExpr:
				if !globalPutProducerCallV14(item, reads) {
					return frontend.TypeRef{}, false
				}
				calls = append(calls, item.Name)
			case *frontend.IdentExpr:
				if scope.globals[item.Name] || strings.Contains(item.Name, ".") {
					return frontend.TypeRef{}, false
				}
				reads[item.Name] = true
			default:
				return frontend.TypeRef{}, false
			}
		}
	case *frontend.CallExpr:
		elem := roots[index].decl.Type.Elem
		if elem == nil || !globalPutProducerCallV14(value, reads) {
			return frontend.TypeRef{}, false
		}
		typeRef = *elem
		calls = append(calls, value.Name)
	default:
		return frontend.TypeRef{}, false
	}
	resolved := typeRef
	typeName, err := resolveTypeName(&resolved, moduleName, imports)
	if err != nil || typeName != types[roots[index].typeName].ElemType {
		return frontend.TypeRef{}, false
	}
	if _, literal := target.Index.(*frontend.NumberExpr); literal {
		return typeRef, true
	}
	indexReads := map[string]bool{}
	if !globalPutIndexV14(target.Index, scope, indexReads) {
		return frontend.TypeRef{}, false
	}
	for name := range indexReads {
		if reads[name] {
			return frontend.TypeRef{}, false
		}
	}
	for _, name := range calls {
		callee, _, _ := strings.Cut(name, ".")
		if scope.bound[callee] || scope.params[callee] || indexReads[callee] {
			return frontend.TypeRef{}, false
		}
	}
	return typeRef, true
}

// globalPutProducerCallV14 accepts a direct non-generic call whose arguments
// are plain reads or string literals and records every identifier it reads.
func globalPutProducerCallV14(call *frontend.CallExpr, reads map[string]bool) bool {
	if len(call.TypeArgs) != 0 {
		return false
	}
	for _, arg := range call.Args {
		if _, literal := arg.(*frontend.StringLitExpr); literal {
			continue
		}
		if !OwnedSliceBranchPlainReadV2(arg) {
			return false
		}
		_, _ = rewriteGlobalNodesV7(arg, func(node any) (any, error) {
			if ident, ok := node.(*frontend.IdentExpr); ok {
				reads[ident.Name] = true
			}
			return node, nil
		})
	}
	return true
}

// globalPutIndexV14 accepts literals, parameters and function locals (never
// a global), and wrapping integer arithmetic over them. Division and
// remainder need a nonzero literal divisor, so the index cannot trap.
func globalPutIndexV14(expr frontend.Expr, scope globalPutScopeV14,
	reads map[string]bool,
) bool {
	switch value := expr.(type) {
	case *frontend.NumberExpr:
		return true
	case *frontend.IdentExpr:
		if scope.globals[value.Name] || strings.Contains(value.Name, ".") ||
			!scope.params[value.Name] && !scope.bound[value.Name] {
			return false
		}
		reads[value.Name] = true
		return true
	case *frontend.BinaryExpr:
		switch value.Op {
		case frontend.TokenPlus, frontend.TokenMinus, frontend.TokenStar:
		case frontend.TokenSlash, frontend.TokenPercent:
			divisor, literal := value.Right.(*frontend.NumberExpr)
			if !literal || divisor.Literal.MagnitudeU64 == 0 ||
				divisor.Literal.MagnitudeU64 > 1<<31-1 {
				return false
			}
		default:
			return false
		}
		return globalPutIndexV14(value.Left, scope, reads) &&
			globalPutIndexV14(value.Right, scope, reads)
	}
	return false
}
