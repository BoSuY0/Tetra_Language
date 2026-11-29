package semantics

import (
	"fmt"
	"reflect"
	"strings"

	"tetra_language/compiler/internal/frontend"
	"tetra_language/compiler/internal/module"
)

const globalRootPrefixV7 = "__tetra_global_root_v7_"

type globalProcessRootV7 struct {
	decl     *frontend.GlobalDecl
	typeName string
	local    string
}

// prepareGlobalOwnedProcessRootsV7 keeps the source world unchanged. Only the
// explicit selector admits the private entry-frame construction. All ordinary
// ownership, release, alias and physical checks then run on that construction.
func prepareGlobalOwnedProcessRootsV7(
	world *module.World,
	types map[string]*TypeInfo,
	opt *CheckOptions,
	buildType func(string) (*TypeInfo, error),
	builtins map[string]FuncSig,
) (*module.World, error) {
	if !opt.ExplicitMemoryRuntimeV2 || !opt.CanonicalAggregateReleaseV1 {
		return world, nil
	}
	var err error
	world, err = prepareGlobalFixedArraysV8(world, types, opt, buildType)
	if err != nil {
		return nil, err
	}
	entry := world.ByModule[world.EntryModule]
	if entry == nil {
		return world, nil
	}
	var roots []globalProcessRootV7
	byName := map[string]int{}
	imports, err := collectImportAliases(entry)
	if err != nil {
		return nil, err
	}
	functions := map[string]*frontend.FuncDecl{}
	for _, fn := range entry.Funcs {
		if fn != nil {
			functions[fn.Name] = fn
		}
	}
	seen := map[string]bool{}
	for _, global := range entry.Globals {
		if global == nil {
			continue
		}
		if seen[global.Name] || functions[global.Name] != nil {
			return nil, globalRootErrorV7(global.At,
				"global '%s' has a duplicate or conflicting declaration", global.Name)
		}
		seen[global.Name] = true
		if global.Type.Kind == frontend.TypeRefFunction || globalConstAwaitingInferenceV9(global) {
			continue
		}
		typeName, err := resolveTypeName(&global.Type, entry.Module, imports)
		if err != nil {
			return nil, err
		}
		if typeName == "" {
			continue // The ordinary global type-inference guard still applies.
		}
		info, err := buildType(typeName)
		if err != nil {
			return nil, fmt.Errorf("%s: %v", frontend.FormatPos(global.At), err)
		}
		if info.Kind == TypeArray {
			if semanticTypeNeedsReleaseLifecycleV1(typeName, types) {
				if err := refuseGlobalOwnedArrayStoresV7(entry, global.Name, typeName, types); err != nil {
					return nil, err
				}
			}
			continue
		}
		if !globalTypeNeedsReleaseV7(typeName, types) {
			continue
		}
		if info.Kind == TypeSlice && !ownedAllocationSliceType(typeName) &&
			!globalCollectionLayoutV8(info) {
			return nil, globalRootErrorV7(global.At,
				"owned global '%s' collection type '%s' requires "+
					"checked collection element authority layout", global.Name, typeName)
		}
		if typeName == "str" && !global.Mutable {
			if _, literal := global.Init.(*frontend.StringLitExpr); literal {
				continue // An immutable image literal has no runtime owner.
			}
		}
		if global.Public || entry.InterfaceHash != "" || global.Const {
			return nil, globalRootErrorV7(global.At,
				"owned global '%s' requires private non-const entry-module storage", global.Name)
		}
		if typeName == "island" || isMemoryRawReleaseType(typeName) ||
			typeContainsIslandReleaseV2(typeName, types, nil) {
			return nil, globalRootErrorV7(global.At,
				"owned global '%s' has an unsupported process-root resource type '%s'",
				global.Name, typeName)
		}
		byName[global.Name] = len(roots)
		roots = append(roots, globalProcessRootV7{
			decl: global, typeName: typeName, local: globalRootPrefixV7 + global.Name,
		})
	}
	if len(roots) == 0 {
		return world, nil
	}
	world, err = liftGlobalEntryReplacementsV14(world, roots, byName)
	if err != nil {
		return nil, err
	}
	world, err = prepareGlobalCalleeProducerV8(world, roots, byName)
	if err != nil {
		return nil, err
	}
	world, err = prepareGlobalOwnedProducersV10(world, roots, byName, types)
	if err != nil {
		return nil, err
	}
	world, err = nameGlobalCollectionPutSourcesV14(world, roots, byName, types)
	if err != nil {
		return nil, err
	}
	entry = world.ByModule[world.EntryModule]
	for _, fn := range entry.Funcs {
		functions[fn.Name] = fn
	}
	main := functions["main"]
	if !opt.RequireMain || main == nil || main.Async || main.Closure || len(main.Params) != 0 {
		return nil, globalRootErrorV7(roots[0].decl.At,
			"owned globals require a synchronous zero-parameter process entry")
	}

	// Compute the exact root set for every direct synchronous call path. A
	// callback never receives implicit process roots.
	required := map[string]map[int]bool{}
	mutated := map[string]map[int]bool{}
	for name, fn := range functions {
		required[name] = map[int]bool{}
		mutated[name] = map[int]bool{}
		_, err := rewriteGlobalNodesV7(fn.Body, func(node any) (any, error) {
			if id, ok := node.(*frontend.IdentExpr); ok {
				if index, found := byName[id.Name]; found {
					required[name][index] = true
				}
			}
			if assign, ok := node.(*frontend.AssignStmt); ok {
				if _, index, root := globalRootExprTypeV7(assign.Target, roots, byName, types); root {
					mutated[name][index] = true
				}
			}
			if call, ok := node.(*frontend.CallExpr); ok {
				callee := functions[globalLocalCalleeV7(call.Name, entry.Module)]
				for position, arg := range call.Args {
					if _, index, root := globalRootExprTypeV7(arg, roots, byName, types); root {
						// An explicit argument may be reborrowed by the callee.
						// A conservative exclusive borrow retains that authority.
						if callee != nil && position < len(callee.Params) &&
							callee.Params[position].Ownership == "inout" {
							mutated[name][index] = true
						}
					}
				}
			}
			return node, nil
		})
		if err != nil {
			return nil, err
		}
	}
	for changed := true; changed; {
		changed = false
		for name, fn := range functions {
			_, err := rewriteGlobalNodesV7(fn.Body, func(node any) (any, error) {
				if call, ok := node.(*frontend.CallExpr); ok {
					for index := range required[globalLocalCalleeV7(call.Name, entry.Module)] {
						if !required[name][index] {
							required[name][index] = true
							changed = true
						}
						if mutated[globalLocalCalleeV7(call.Name, entry.Module)][index] &&
							!mutated[name][index] {
							mutated[name][index] = true
							changed = true
						}
					}
				}
				return node, nil
			})
			if err != nil {
				return nil, err
			}
		}
	}
	for index := range roots {
		required["main"][index] = true
	}
	for _, global := range entry.Globals {
		if global != nil && global.Type.Kind == frontend.TypeRefFunction {
			body := []frontend.Stmt{&frontend.ExprStmt{At: global.At, Expr: global.Init}}
			if err := refuseGlobalRootBoundaryV7(body, byName, required, global.At,
				"global callback access to owned globals is unsupported"); err != nil {
				return nil, err
			}
		}
	}
	for name, fn := range functions {
		if len(required[name]) != 0 {
			if fn.Async || fn.Closure || fn.Public || fn.ExportName != "" ||
				len(fn.TypeParams) != 0 || fn.ExtensionOf != "" || fn.HasThrows {
				return nil, globalRootErrorV7(fn.Pos,
					"function '%s' cannot transport owned globals through an async, "+
						"closure, exported, generic, extension or throwing boundary", name)
			}
			result, err := resolveTypeName(&fn.ReturnType, entry.Module, imports)
			if err != nil {
				return nil, err
			}
			if result == "str" || typeMayContainPtr(result, types) ||
				globalTypeNeedsReleaseV7(result, types) {
				return nil, globalRootErrorV7(fn.Pos,
					"function '%s' that accesses owned globals requires a scalar result", name)
			}
		}
		if err := validateGlobalRootBodyV7(fn, roots, byName, required,
			functions, builtins, types, entry.Module, false); err != nil {
			return nil, err
		}
	}
	for _, actor := range entry.Actors {
		for _, method := range actor.Methods {
			if err := refuseGlobalRootBoundaryV7(method.Body, byName, required, method.Pos,
				"actor access to owned globals is unsupported"); err != nil {
				return nil, err
			}
		}
	}
	for _, test := range entry.Tests {
		if err := refuseGlobalRootBoundaryV7(test.Body, byName, required, test.At,
			"test-entry access to owned globals requires a separate process-root proof"); err != nil {
			return nil, err
		}
	}

	// Initializers see only completed predecessors. Transitive calls acquire
	// the same borrowed arguments, so a hidden forward read cannot escape this
	// declaration-order check.
	var initializers []frontend.Stmt
	for index, root := range roots {
		value := root.decl.Init
		if value == nil {
			value, err = emptyGlobalRootValueV7(root, types)
			if err != nil {
				return nil, err
			}
		}
		fake := &frontend.FuncDecl{Name: "main", Body: []frontend.Stmt{
			&frontend.LetStmt{At: root.decl.At, Name: root.local,
				Type: root.decl.Type, Mutable: root.decl.Mutable, Value: value},
		}}
		if err := validateGlobalRootBodyV7(fake, roots, byName, required,
			functions, builtins, types, entry.Module, true); err != nil {
			return nil, err
		}
		rewritten, err := rewriteGlobalNodesV7(value, globalRootRewriteV7(
			roots, byName, required, entry.Module, index))
		if err != nil {
			return nil, err
		}
		initializers = append(initializers, &frontend.LetStmt{
			At: root.decl.At, Name: root.local, Type: root.decl.Type,
			Mutable: root.decl.Mutable, Value: rewritten.(frontend.Expr),
		})
	}
	entryCopy := *entry
	entryCopy.Globals = nil
	for _, global := range entry.Globals {
		if global == nil {
			continue
		}
		if _, managed := byName[global.Name]; !managed {
			entryCopy.Globals = append(entryCopy.Globals, global)
		}
	}
	entryCopy.Funcs = make([]*frontend.FuncDecl, 0, len(entry.Funcs))
	for _, fn := range entry.Funcs {
		copy := *fn
		body, err := rewriteGlobalNodesV7(fn.Body, globalRootRewriteV7(
			roots, byName, required, entry.Module, len(roots)))
		if err != nil {
			return nil, err
		}
		copy.Body = body.([]frontend.Stmt)
		copy.Params = append([]frontend.ParamDecl(nil), fn.Params...)
		if fn.Name == "main" {
			copy.Body = append(initializers, copy.Body...)
			copy.Uses = append([]string(nil), fn.Uses...)
			for _, effect := range []string{"alloc", "mem"} {
				if !globalRootStringInV7(copy.Uses, effect) {
					copy.Uses = append(copy.Uses, effect)
				}
			}
		} else {
			for index, root := range roots {
				if required[fn.Name][index] {
					ownership := "borrow"
					if root.decl.Mutable && mutated[fn.Name][index] {
						ownership = "inout"
					}
					copy.Params = append(copy.Params, frontend.ParamDecl{
						At: root.decl.At, Name: root.local, Type: root.decl.Type,
						Ownership: ownership,
					})
				}
			}
		}
		recordGlobalOwnedFrameV10(opt, &copy, roots, required[fn.Name])
		entryCopy.Funcs = append(entryCopy.Funcs, &copy)
	}
	worldCopy := *world
	worldCopy.Files = append([]*frontend.FileAST(nil), world.Files...)
	for index, file := range worldCopy.Files {
		if file == entry {
			worldCopy.Files[index] = &entryCopy
		}
	}
	worldCopy.ByModule = make(map[string]*frontend.FileAST, len(world.ByModule))
	for name, file := range world.ByModule {
		worldCopy.ByModule[name] = file
	}
	worldCopy.ByModule[entry.Module] = &entryCopy
	// A cached pre-construction body has no proof for these process roots.
	opt.CachedFunctions = nil
	opt.CachedFuncSigs = nil
	return &worldCopy, nil
}

func globalRootErrorV7(at frontend.Position, format string, args ...any) error {
	return ownershipDiagnosticf(at, "global owned V7: "+format, args...)
}

// A newly constructed process root may not reach PLIR with a quarantined
// release lifecycle. Preserve the guard and report its exact missing proof
// while checking, rather than admitting a source that fails during lowering.
func validateGlobalOwnedProcessRootContractsV7(program *CheckedProgram) error {
	for _, fn := range program.Funcs {
		if !fn.ExplicitMemoryRuntimeV2 || !fn.CanonicalAggregateReleaseV1 || fn.Decl == nil {
			continue
		}
		rootFrame := false
		for name := range fn.Locals {
			rootFrame = rootFrame || strings.HasPrefix(name, globalRootPrefixV7)
		}
		if rootFrame {
			if reason := program.FuncSigs[fn.Name].ReleaseLifecycleUnsupported; reason != "" {
				return globalRootErrorV7(fn.Decl.Pos,
					"function '%s' process-root release proof is unavailable: %s", fn.Name, reason)
			}
		}
	}
	return nil
}

func globalLocalCalleeV7(name, moduleName string) string {
	if moduleName != "" {
		return strings.TrimPrefix(name, moduleName+".")
	}
	return name
}

func globalRootStringInV7(values []string, value string) bool {
	for _, candidate := range values {
		if candidate == value {
			return true
		}
	}
	return false
}

func globalRootExprTypeV7(expr frontend.Expr, roots []globalProcessRootV7,
	byName map[string]int, types map[string]*TypeInfo,
) (string, int, bool) {
	switch value := expr.(type) {
	case *frontend.IdentExpr:
		index, found := byName[value.Name]
		if found {
			return roots[index].typeName, index, true
		}
	case *frontend.FieldAccessExpr:
		base, index, found := globalRootExprTypeV7(value.Base, roots, byName, types)
		if found {
			if value.Field == "len" {
				return "i32", index, true
			}
			if info := types[base]; info != nil {
				if field, exists := info.FieldMap[value.Field]; exists {
					return field.TypeName, index, true
				}
			}
		}
	case *frontend.IndexExpr:
		base, index, found := globalRootExprTypeV7(value.Base, roots, byName, types)
		if found {
			if info := types[base]; info != nil {
				return info.ElemType, index, true
			}
		}
	}
	return "", 0, false
}

func globalRootOwnedExprV7(expr frontend.Expr, roots []globalProcessRootV7,
	byName map[string]int, types map[string]*TypeInfo,
) bool {
	name, _, found := globalRootExprTypeV7(expr, roots, byName, types)
	return found && globalTypeNeedsReleaseV7(name, types)
}

func globalTypeNeedsReleaseV7(name string, types map[string]*TypeInfo) bool {
	if name == "str" || semanticTypeNeedsReleaseLifecycleV1(name, types) {
		return true
	}
	info := types[name]
	return info != nil && info.Kind == TypeSlice && info.CollectionElement != nil &&
		len(info.CollectionElement.OwnedLeaves) != 0
}

func validateGlobalRootBodyV7(fn *frontend.FuncDecl, roots []globalProcessRootV7,
	byName map[string]int, required map[string]map[int]bool,
	functions map[string]*frontend.FuncDecl, builtins map[string]FuncSig,
	types map[string]*TypeInfo, moduleName string, generatedInitializer bool,
) error {
	checkBinding := func(name string, at frontend.Position) error {
		if _, root := byName[name]; root || strings.HasPrefix(name, globalRootPrefixV7) {
			return globalRootErrorV7(at, "local or parameter '%s' shadows process-root storage", name)
		}
		return nil
	}
	for _, param := range fn.Params {
		if err := checkBinding(param.Name, param.At); err != nil {
			return err
		}
	}
	_, err := rewriteGlobalNodesV7(fn.Body, func(node any) (any, error) {
		var escaping frontend.Expr
		switch value := node.(type) {
		case *frontend.LetStmt:
			// Initializer temporaries are compiler-created after source checks.
			if !generatedInitializer || !strings.HasPrefix(value.Name, globalRootPrefixV7) {
				if err := checkBinding(value.Name, value.At); err != nil {
					return nil, err
				}
			}
			escaping = value.Value
		case *frontend.IfLetStmt:
			if err := checkBinding(value.Name, value.At); err != nil {
				return nil, err
			}
			escaping = value.Value
		case *frontend.ForRangeStmt:
			if err := checkBinding(value.Name, value.At); err != nil {
				return nil, err
			}
		case *frontend.AssignStmt:
			if err := globalCollectionPutSourceV8(value, roots, byName, types); err != nil {
				return nil, err
			}
			if target, index, root := globalRootExprTypeV7(value.Target, roots, byName, types); root {
				if !roots[index].decl.Mutable {
					return nil, globalRootErrorV7(value.At,
						"global '%s' is immutable", roots[index].decl.Name)
				}
				if fn.Name != "main" && globalTypeNeedsReleaseV7(target, types) &&
					!globalCalleeReplacementV8(fn, value.Target, target, required,
						roots, byName, types) {
					return nil, globalRootErrorV7(value.At,
						"owned replacement of '%s' outside the entry frame "+
							"requires general borrowed token writeback", roots[index].decl.Name)
				}
			}
			escaping = value.Value
		case *frontend.ReturnStmt:
			escaping = value.Value
		case *frontend.ThrowStmt:
			escaping = value.Value
		case *frontend.DropStmt:
			escaping = value.Value
		case *frontend.FreeStmt:
			escaping = value.Value
		case *frontend.StructLitExpr:
			for _, field := range value.Fields {
				if globalRootOwnedExprV7(field.Value, roots, byName, types) {
					return nil, globalRootErrorV7(field.At,
						"a process root cannot move into an aggregate")
				}
			}
		case *frontend.ClosureExpr:
			if len(required[fn.Name]) != 0 {
				return nil, globalRootErrorV7(value.At,
					"closures in an owned-global access frame require capture lifetime proof")
			}
		case *frontend.IdentExpr:
			if len(required[globalLocalCalleeV7(value.Name, moduleName)]) != 0 {
				return nil, globalRootErrorV7(value.At,
					"Task, actor and callback access to owned globals is unsupported")
			}
		case *frontend.CallExpr:
			callee := globalLocalCalleeV7(value.Name, moduleName)
			if callee == "main" {
				return nil, globalRootErrorV7(value.At, "recursive entry calls cannot own process roots")
			}
			if globalConcurrentCallV7(value.Name) {
				for _, arg := range value.Args {
					if text, literal := arg.(*frontend.StringLitExpr); literal &&
						len(required[globalLocalCalleeV7(string(text.Value), moduleName)]) != 0 {
						return nil, globalRootErrorV7(value.At,
							"Task and actor access to owned globals is unsupported")
					}
				}
			}
			for index, arg := range value.Args {
				if !globalRootOwnedExprV7(arg, roots, byName, types) {
					continue
				}
				ownership := ""
				if decl := functions[callee]; decl != nil {
					position := index
					if index < len(value.ArgLabels) && value.ArgLabels[index] != "" {
						position = -1
						for i, param := range decl.Params {
							if param.Name == value.ArgLabels[index] {
								position = i
							}
						}
					}
					if position >= 0 && position < len(decl.Params) {
						ownership = decl.Params[position].Ownership
					}
				} else {
					name := value.Name
					if canonical, alias := ResolveBuiltinAlias(name); alias {
						name = canonical
					}
					ownership = semanticStringAt(builtins[name].ParamOwnership, index)
				}
				if ownership != "borrow" && ownership != "inout" {
					return nil, globalRootErrorV7(arg.Pos(),
						"a process-root argument requires a declared borrow or inout parameter")
				}
				_, rootIndex, _ := globalRootExprTypeV7(arg, roots, byName, types)
				if ownership == "inout" && !roots[rootIndex].decl.Mutable {
					return nil, globalRootErrorV7(arg.Pos(),
						"immutable global '%s' cannot be passed inout", roots[rootIndex].decl.Name)
				}
			}
		}
		if globalRootOwnedExprV7(escaping, roots, byName, types) {
			return nil, globalRootErrorV7(escaping.Pos(),
				"a process root cannot be moved, returned or explicitly released")
		}
		return node, nil
	})
	return err
}

func globalConcurrentCallV7(name string) bool {
	if canonical, alias := ResolveBuiltinAlias(name); alias {
		name = canonical
	}
	switch name {
	case "Task", "core.spawn", "core.spawn_remote", "core.task_spawn",
		"core.task_group_spawn", "core.task_spawn_on":
		return true
	default:
		return false
	}
}

func refuseGlobalRootBoundaryV7(body []frontend.Stmt, byName map[string]int,
	required map[string]map[int]bool, at frontend.Position, reason string,
) error {
	_, err := rewriteGlobalNodesV7(body, func(node any) (any, error) {
		name := ""
		switch value := node.(type) {
		case *frontend.IdentExpr:
			name = value.Name
		case *frontend.CallExpr:
			name = value.Name
		}
		if _, root := byName[name]; root || len(required[name]) != 0 {
			return nil, globalRootErrorV7(at, "%s", reason)
		}
		return node, nil
	})
	return err
}

func refuseGlobalOwnedArrayStoresV7(entry *frontend.FileAST, name, typeName string,
	types map[string]*TypeInfo,
) error {
	roots := []globalProcessRootV7{{typeName: typeName}}
	byName := map[string]int{name: 0}
	for _, fn := range entry.Funcs {
		_, err := rewriteGlobalNodesV7(fn.Body, func(node any) (any, error) {
			if call, ok := node.(*frontend.CallExpr); ok {
				for position, arg := range call.Args {
					argType, _, root := globalRootExprTypeV7(arg, roots, byName, types)
					if !root || !globalTypeNeedsReleaseV7(argType, types) {
						continue
					}
					readOnly := false
					for _, callee := range entry.Funcs {
						if callee.Name == globalLocalCalleeV7(call.Name, entry.Module) {
							parameter := position
							if position < len(call.ArgLabels) && call.ArgLabels[position] != "" {
								parameter = -1
								for index, param := range callee.Params {
									if param.Name == call.ArgLabels[position] {
										parameter = index
									}
								}
							}
							if parameter >= 0 && parameter < len(callee.Params) {
								readOnly = callee.Params[parameter].Ownership == "borrow"
							}
						}
					}
					if !readOnly {
						return nil, globalRootErrorV7(call.At,
							"fixed owned array '%s' can cross only a declared read-only borrow; "+
								"mutation requires checked element-token storage", name)
					}
				}
			}
			if assign, ok := node.(*frontend.AssignStmt); ok {
				if path, found := resourcePathForExpr(assign.Target); found &&
					(path == name || strings.HasPrefix(path, name+".")) {
					return nil, globalRootErrorV7(assign.At,
						"fixed array '%s' with owned elements requires "+
							"checked element-token storage and process-exit release", name)
				}
				if rootIdentForGlobalArrayV7(assign.Target) == name {
					return nil, globalRootErrorV7(assign.At,
						"fixed array '%s' with owned elements requires "+
							"checked element-token storage and process-exit release", name)
				}
			}
			return node, nil
		})
		if err != nil {
			return err
		}
	}
	return nil
}

func rootIdentForGlobalArrayV7(expr frontend.Expr) string {
	switch value := expr.(type) {
	case *frontend.IdentExpr:
		return value.Name
	case *frontend.FieldAccessExpr:
		return rootIdentForGlobalArrayV7(value.Base)
	case *frontend.IndexExpr:
		return rootIdentForGlobalArrayV7(value.Base)
	}
	return ""
}

func emptyGlobalRootValueV7(root globalProcessRootV7, types map[string]*TypeInfo,
) (frontend.Expr, error) {
	at := root.decl.At
	if value := emptyGlobalImageStringValueV12(root); value != nil {
		return value, nil
	}
	if info := types[root.typeName]; info != nil && info.Kind == TypeOptional {
		return &frontend.NoneLitExpr{At: at}, nil
	}
	if value := emptyGlobalCollectionValueV8(root, types); value != nil {
		return value, nil
	}
	name := ""
	switch root.typeName {
	case "[]u8":
		name = "core.make_u8"
	case "[]u16":
		name = "core.make_u16"
	case "[]i32":
		name = "core.make_i32"
	case "[]bool":
		name = "core.make_bool"
	}
	if name != "" {
		return &frontend.CallExpr{At: at, Name: name,
			Args: []frontend.Expr{frontend.NewDecimalNumberExpr(at, 0)}}, nil
	}
	return nil, globalRootErrorV7(at,
		"owned global '%s' type '%s' requires a complete initializer",
		root.decl.Name, root.typeName)
}

func globalRootRewriteV7(roots []globalProcessRootV7, byName map[string]int,
	required map[string]map[int]bool, moduleName string, initialized int,
) func(any) (any, error) {
	return func(node any) (any, error) {
		switch value := node.(type) {
		case *frontend.IdentExpr:
			if index, found := byName[value.Name]; found {
				if index >= initialized {
					return nil, globalRootErrorV7(value.At,
						"initializer reads global '%s' before its initialization", value.Name)
				}
				copy := *value
				copy.Name = roots[index].local
				return &copy, nil
			}
		case *frontend.CallExpr:
			needed := required[globalLocalCalleeV7(value.Name, moduleName)]
			for index, root := range roots {
				if !needed[index] {
					continue
				}
				if index >= initialized {
					return nil, globalRootErrorV7(value.At,
						"initializer call '%s' reads global '%s' before its initialization",
						value.Name, root.decl.Name)
				}
				value.Args = append(value.Args, &frontend.IdentExpr{At: value.At, Name: root.local})
				if len(value.ArgLabels) != 0 {
					value.ArgLabels = append(value.ArgLabels, root.local)
				}
			}
		}
		return node, nil
	}
}

// rewriteGlobalNodesV7 copies only statement/expression nodes and their case
// containers. Type references, source bytes and declarations are unchanged.
// It visits children before parents, including match guards and defer bodies.
// Existing semantic checks still reject every unknown source operation.
func rewriteGlobalNodesV7(input any, visit func(any) (any, error)) (any, error) {
	exprType := reflect.TypeOf((*frontend.Expr)(nil)).Elem()
	stmtType := reflect.TypeOf((*frontend.Stmt)(nil)).Elem()
	var rewrite func(reflect.Value) (reflect.Value, error)
	rewrite = func(value reflect.Value) (reflect.Value, error) {
		if !value.IsValid() {
			return value, nil
		}
		switch value.Kind() {
		case reflect.Interface:
			if value.IsNil() {
				return value, nil
			}
			child, err := rewrite(value.Elem())
			if err != nil {
				return reflect.Value{}, err
			}
			copy := reflect.New(value.Type()).Elem()
			copy.Set(child)
			return copy, nil
		case reflect.Pointer:
			if value.IsNil() || (!value.Type().Implements(exprType) &&
				!value.Type().Implements(stmtType)) {
				return value, nil
			}
			child, err := rewrite(value.Elem())
			if err != nil {
				return reflect.Value{}, err
			}
			copy := reflect.New(value.Type().Elem())
			copy.Elem().Set(child)
			node, err := visit(copy.Interface())
			if err != nil {
				return reflect.Value{}, err
			}
			return reflect.ValueOf(node), nil
		case reflect.Struct:
			copy := reflect.New(value.Type()).Elem()
			copy.Set(value)
			for index := 0; index < value.NumField(); index++ {
				if !copy.Field(index).CanSet() {
					continue
				}
				child, err := rewrite(value.Field(index))
				if err != nil {
					return reflect.Value{}, err
				}
				copy.Field(index).Set(child)
			}
			return copy, nil
		case reflect.Slice:
			if value.IsNil() {
				return value, nil
			}
			copy := reflect.MakeSlice(value.Type(), value.Len(), value.Len())
			for index := 0; index < value.Len(); index++ {
				child, err := rewrite(value.Index(index))
				if err != nil {
					return reflect.Value{}, err
				}
				copy.Index(index).Set(child)
			}
			return copy, nil
		default:
			return value, nil
		}
	}
	value, err := rewrite(reflect.ValueOf(input))
	if err != nil {
		return nil, err
	}
	if !value.IsValid() {
		return nil, nil
	}
	return value.Interface(), nil
}
