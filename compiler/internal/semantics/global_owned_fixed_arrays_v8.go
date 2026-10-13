package semantics

import (
	"fmt"

	"tetra_language/compiler/internal/frontend"
	"tetra_language/compiler/internal/module"
)

// Fixed arrays keep their source length and element type. The private checked
// construction uses the existing collection record, including token/live words.
// This source proof runs before that construction changes any type reference.
type globalFixedArrayV8 struct {
	ref  frontend.TypeRef
	elem string
}

func (a globalFixedArrayV8) backing() frontend.TypeRef {
	ref := a.ref
	ref.Kind, ref.Len = frontend.TypeRefSlice, 0
	return ref
}

func fixedArrayErrorV8(at frontend.Position, text string) error {
	return ownershipDiagnosticf(at, "fixed owned array V8: %s", text)
}

func prepareGlobalFixedArraysV8(world *module.World, types map[string]*TypeInfo,
	opt *CheckOptions, build func(string) (*TypeInfo, error),
) (*module.World, error) {
	entry := world.ByModule[world.EntryModule]
	if entry == nil || !opt.ExplicitMemoryRuntimeV2 || !opt.CanonicalAggregateReleaseV1 {
		return world, nil
	}
	imports, err := collectImportAliases(entry)
	if err != nil {
		return nil, err
	}
	array := func(ref frontend.TypeRef) (globalFixedArrayV8, bool, error) {
		if ref.Kind != frontend.TypeRefArray || ref.Elem == nil {
			return globalFixedArrayV8{}, false, nil
		}
		name, err := resolveTypeName(ref.Elem, entry.Module, imports)
		if err != nil {
			return globalFixedArrayV8{}, false, err
		}
		if _, err := build(name); err != nil {
			return globalFixedArrayV8{}, false, err
		}
		return globalFixedArrayV8{ref, name}, globalTypeNeedsReleaseV7(name, types), nil
	}
	globals := map[string]globalFixedArrayV8{}
	functions := map[string]*frontend.FuncDecl{}
	frames := map[string]map[string]globalFixedArrayV8{}
	for _, fn := range entry.Funcs {
		functions[fn.Name] = fn
		frames[fn.Name] = map[string]globalFixedArrayV8{}
	}
	for _, g := range entry.Globals {
		a, owned, err := array(g.Type)
		if err != nil {
			return nil, err
		}
		if !owned {
			continue
		}
		// Preserve the already admitted immutable image-backed zero reads.
		// Only an initializer or an element mutation selects runtime storage.
		selected := g.Init != nil
		for _, fn := range entry.Funcs {
			_, err := rewriteGlobalNodesV7(fn.Body, func(node any) (any, error) {
				switch n := node.(type) {
				case *frontend.AssignStmt:
					selected = selected || rootIdentForGlobalArrayV7(n.Target) == g.Name
				case *frontend.CallExpr:
					callee := functions[globalLocalCalleeV7(n.Name, entry.Module)]
					for i, arg := range n.Args {
						p := fixedArrayParamIndexV8(n, callee, i)
						if p >= 0 && callee.Params[p].Ownership == "inout" {
							selected = selected || rootIdentForGlobalArrayV7(arg) == g.Name
						}
					}
				}
				return node, nil
			})
			if err != nil {
				return nil, err
			}
		}
		if selected {
			globals[g.Name] = a
		}
	}
	for _, fn := range entry.Funcs {
		_, err := rewriteGlobalNodesV7(fn.Body, func(node any) (any, error) {
			if n, ok := node.(*frontend.LetStmt); ok {
				a, owned, err := array(n.Type)
				if err != nil {
					return nil, err
				}
				if owned {
					if _, duplicate := frames[fn.Name][n.Name]; duplicate || globals[n.Name].elem != "" {
						return nil, fixedArrayErrorV8(n.At, "shadowed array storage is unsupported")
					}
					frames[fn.Name][n.Name] = a
				}
			}
			return node, nil
		})
		if err != nil {
			return nil, err
		}
	}
	lookup := func(fn, name string) (globalFixedArrayV8, bool) {
		a, ok := frames[fn][name]
		if !ok {
			a, ok = globals[name]
		}
		return a, ok
	}
	// A converted borrow parameter must have exact fixed-length callers. Never
	// interpret an image backing or an arbitrary slice as an owned record.
	for changed := true; changed; {
		changed = false
		for _, fn := range entry.Funcs {
			_, err := rewriteGlobalNodesV7(fn.Body, func(node any) (any, error) {
				call, ok := node.(*frontend.CallExpr)
				if !ok {
					return node, nil
				}
				callee := functions[globalLocalCalleeV7(call.Name, entry.Module)]
				for i, arg := range call.Args {
					id, named := arg.(*frontend.IdentExpr)
					if !named {
						continue
					}
					a, backed := lookup(fn.Name, id.Name)
					if !backed {
						continue
					}
					p := fixedArrayParamIndexV8(call, callee, i)
					if p < 0 {
						return nil, fixedArrayErrorV8(arg.Pos(), "array transport needs a local borrow")
					}
					param := callee.Params[p]
					b, owned, err := array(param.Type)
					if err != nil {
						return nil, err
					}
					if !owned || b.elem != a.elem || b.ref.Len != a.ref.Len ||
						(param.Ownership != "borrow" && param.Ownership != "inout") {
						return nil, fixedArrayErrorV8(arg.Pos(), "borrow requires the exact fixed array type")
					}
					if _, seen := frames[callee.Name][param.Name]; !seen {
						frames[callee.Name][param.Name] = b
						changed = true
					}
				}
				return node, nil
			})
			if err != nil {
				return nil, err
			}
		}
	}
	count := len(globals)
	for _, values := range frames {
		count += len(values)
	}
	if count == 0 {
		return world, nil
	}
	for _, fn := range entry.Funcs {
		_, err := rewriteGlobalNodesV7(fn.Body, func(node any) (any, error) {
			if id, ok := node.(*frontend.IdentExpr); ok &&
				len(frames[globalLocalCalleeV7(id.Name, entry.Module)]) != 0 {
				return nil, fixedArrayErrorV8(id.At, "array callbacks need a fixed-length release ABI")
			}
			return node, nil
		})
		if err != nil {
			return nil, err
		}
	}
	boundary := func(body any) error {
		_, err := rewriteGlobalNodesV7(body, func(node any) (any, error) {
			name := ""
			switch n := node.(type) {
			case *frontend.IdentExpr:
				name = n.Name
			case *frontend.CallExpr:
				name = n.Name
			}
			if len(frames[globalLocalCalleeV7(name, entry.Module)]) != 0 {
				return nil, fixedArrayErrorV8(functions[globalLocalCalleeV7(name, entry.Module)].Pos,
					"array callback, actor or test transport needs a separate release proof")
			}
			return node, nil
		})
		return err
	}
	for _, global := range entry.Globals {
		if global.Type.Kind == frontend.TypeRefFunction {
			if err := boundary(global.Init); err != nil {
				return nil, err
			}
		}
	}
	for _, actor := range entry.Actors {
		for _, method := range actor.Methods {
			if err := boundary(method.Body); err != nil {
				return nil, err
			}
		}
	}
	for _, test := range entry.Tests {
		if err := boundary(test.Body); err != nil {
			return nil, err
		}
	}
	copy := *entry
	copy.Globals = append([]*frontend.GlobalDecl(nil), entry.Globals...)
	for i, g := range entry.Globals {
		if a, selected := globals[g.Name]; selected {
			value, err := fixedArrayBirthV8(a, g.Init, g.At, entry.Module, imports)
			if err != nil {
				return nil, err
			}
			clone := *g
			clone.Type, clone.Init = a.backing(), value
			copy.Globals[i] = &clone
		}
	}
	copy.Funcs = nil
	for _, fn := range entry.Funcs {
		if len(frames[fn.Name]) != 0 && (fn.Async || fn.Closure || fn.Public ||
			fn.ExportName != "" || fn.ExtensionOf != "" || len(fn.TypeParams) != 0) {
			return nil, fixedArrayErrorV8(fn.Pos, "array frames require private synchronous functions")
		}
		clone := *fn
		clone.Params = append([]frontend.ParamDecl(nil), fn.Params...)
		for i, p := range fn.Params {
			if a, selected := frames[fn.Name][p.Name]; selected {
				clone.Params[i].Type = a.backing()
			}
		}
		body, err := rewriteGlobalNodesV7(fn.Body, func(node any) (any, error) {
			root := func(e frontend.Expr) bool {
				id, named := e.(*frontend.IdentExpr)
				if !named {
					return false
				}
				_, backed := lookup(fn.Name, id.Name)
				return backed
			}
			switch n := node.(type) {
			case *frontend.LetStmt:
				if root(n.Value) {
					return nil, fixedArrayErrorV8(n.At, "array header aliases or moves are unsupported")
				}
				if a, selected := frames[fn.Name][n.Name]; selected {
					if n.Value == nil {
						return nil, fixedArrayErrorV8(n.At, "local arrays need an exact initializer")
					}
					value, err := fixedArrayBirthV8(a, n.Value, n.At, entry.Module, imports)
					if err != nil {
						return nil, err
					}
					n.Type, n.Value = a.backing(), value
				}
			case *frontend.AssignStmt:
				if index, indexed := n.Target.(*frontend.IndexExpr); indexed && root(index.Base) {
					if _, named := n.Value.(*frontend.IdentExpr); !named {
						return nil, fixedArrayErrorV8(n.At,
							"collection put requires a named owned element with transfer authority")
					}
				}
				if root(n.Target) || root(n.Value) {
					return nil, fixedArrayErrorV8(n.At, "fixed array headers cannot be replaced or moved")
				}
				if field, ok := n.Target.(*frontend.FieldAccessExpr); ok && root(field.Base) {
					return nil, fixedArrayErrorV8(n.At, "fixed array headers are immutable")
				}
			case *frontend.ReturnStmt:
				if root(n.Value) {
					return nil, fixedArrayErrorV8(n.At, "array return needs a fixed-length release ABI")
				}
			case *frontend.DropStmt:
				if root(n.Value) {
					return nil, fixedArrayErrorV8(n.At, "explicit array drop is unsupported")
				}
			case *frontend.StructLitExpr:
				for _, field := range n.Fields {
					if root(field.Value) {
						return nil, fixedArrayErrorV8(field.At, "array aggregate transport is unsupported")
					}
				}
			case *frontend.ClosureExpr:
				if n.Decl == nil {
					return nil, fixedArrayErrorV8(n.At, "closure declaration is unavailable")
				}
				_, err := rewriteGlobalNodesV7(n.Decl.Body, func(child any) (any, error) {
					if id, ok := child.(*frontend.IdentExpr); ok && root(id) {
						return nil, fixedArrayErrorV8(n.At,
							"array closure capture needs a frame release proof")
					}
					return child, nil
				})
				if err != nil {
					return nil, err
				}
			case *frontend.CallExpr:
				callee := functions[globalLocalCalleeV7(n.Name, entry.Module)]
				if callee == nil {
					break // Root arguments were refused in the propagation pass.
				}
				for i, arg := range n.Args {
					p := fixedArrayParamIndexV8(n, callee, i)
					if p < 0 {
						continue
					}
					if _, converted := frames[callee.Name][callee.Params[p].Name]; converted && !root(arg) {
						return nil, fixedArrayErrorV8(arg.Pos(),
							"borrow cannot mix image storage and owned array records")
					}
				}
			}
			return node, nil
		})
		if err != nil {
			return nil, err
		}
		clone.Body = body.([]frontend.Stmt)
		copy.Funcs = append(copy.Funcs, &clone)
	}
	result := *world
	result.Files = append([]*frontend.FileAST(nil), world.Files...)
	result.ByModule = make(map[string]*frontend.FileAST, len(world.ByModule))
	for name, file := range world.ByModule {
		result.ByModule[name] = file
	}
	for i, file := range result.Files {
		if file == entry {
			result.Files[i] = &copy
		}
	}
	result.ByModule[entry.Module] = &copy
	opt.fixedArrayFramesV8 = map[string]bool{}
	for name, values := range frames {
		if len(values) != 0 {
			fullName := name
			if entry.Module != "" {
				fullName = entry.Module + "." + name
			}
			opt.fixedArrayFramesV8[fullName] = true
		}
	}
	opt.CachedFunctions, opt.CachedFuncSigs = nil, nil
	return &result, nil
}

func validateFixedArrayContractsV8(program *CheckedProgram, frames map[string]bool) error {
	for _, fn := range program.Funcs {
		if !frames[fn.Name] || !fn.ExplicitMemoryRuntimeV2 || !fn.CanonicalAggregateReleaseV1 {
			continue
		}
		if reason := program.FuncSigs[fn.Name].ReleaseLifecycleUnsupported; reason != "" {
			return fixedArrayErrorV8(fn.Decl.Pos,
				fmt.Sprintf("function '%s' backing release proof is unavailable: %s", fn.Name, reason))
		}
	}
	return nil
}

func fixedArrayParamIndexV8(call *frontend.CallExpr, callee *frontend.FuncDecl, i int) int {
	if callee == nil || i >= len(callee.Params) {
		return -1
	}
	if i < len(call.ArgLabels) && call.ArgLabels[i] != "" {
		for p, param := range callee.Params {
			if param.Name == call.ArgLabels[i] {
				return p
			}
		}
		return -1
	}
	return i
}

func fixedArrayBirthV8(a globalFixedArrayV8, value frontend.Expr, at frontend.Position,
	module string, imports map[string]string,
) (frontend.Expr, error) {
	if a.ref.Len <= 0 {
		return nil, fixedArrayErrorV8(at, "array length must be a positive constant")
	}
	if value == nil {
		return &frontend.CallExpr{At: at, Name: "core.collection_new",
			TypeArgs: []frontend.TypeRef{*a.ref.Elem},
			Args:     []frontend.Expr{frontend.NewDecimalNumberExpr(at, uint64(a.ref.Len))}}, nil
	}
	call, direct := value.(*frontend.CallExpr)
	if direct && collectionNewBuiltinV1(call.Name) && len(call.Args) == 1 &&
		len(call.TypeArgs) == 1 && len(call.ArgLabels) == 0 {
		elem, err := resolveTypeName(&call.TypeArgs[0], module, imports)
		length, constant := call.Args[0].(*frontend.NumberExpr)
		if err == nil && elem == a.elem && constant &&
			length.Literal.MagnitudeU64 == uint64(a.ref.Len) {
			return value, nil
		}
	}
	return nil, fixedArrayErrorV8(at,
		fmt.Sprintf("initializer requires collection_new<%s>(%d) with the exact length",
			a.elem, a.ref.Len))
}
