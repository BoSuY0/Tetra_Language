package semantics

import (
	"tetra_language/compiler/internal/frontend"
	"tetra_language/compiler/internal/module"
)

// The inout contract requires a checked local fresh producer. Normalize the
// allocating intrinsic into that existing contract; do not bypass its guard.
func prepareGlobalCalleeProducerV8(world *module.World, roots []globalProcessRootV7,
	names map[string]int,
) (*module.World, error) {
	entry := world.ByModule[world.EntryModule]
	const producer = "__tetra_global_builtin_make_u8_v8"
	const size = "__tetra_global_builtin_size_v8"
	copy := *entry
	copy.Funcs = nil
	needed := false
	var at frontend.Position
	for _, fn := range entry.Funcs {
		clone := *fn
		body, err := rewriteGlobalNodesV7(fn.Body, func(node any) (any, error) {
			assign, assignment := node.(*frontend.AssignStmt)
			if !assignment || fn.Name == "main" {
				return node, nil
			}
			target, bare := assign.Target.(*frontend.IdentExpr)
			if !bare {
				return node, nil
			}
			index, root := names[target.Name]
			if !root || roots[index].typeName != "[]u8" {
				return node, nil
			}
			call, direct := assign.Value.(*frontend.CallExpr)
			if !direct || len(call.Args) != 1 || len(call.TypeArgs) != 0 || len(call.ArgLabels) != 0 {
				return node, nil
			}
			name := call.Name
			if resolved, alias := ResolveBuiltinAlias(name); alias {
				name = resolved
			}
			if name != "core.make_u8" {
				return node, nil
			}
			call.Name = producer
			needed, at = true, call.At
			return node, nil
		})
		if err != nil {
			return nil, err
		}
		clone.Body = body.([]frontend.Stmt)
		copy.Funcs = append(copy.Funcs, &clone)
	}
	if !needed {
		return world, nil
	}
	for _, fn := range entry.Funcs {
		if fn.Name == producer {
			return nil, globalRootErrorV7(fn.Pos, "reserved global producer name '%s'", producer)
		}
	}
	for _, global := range entry.Globals {
		if global.Name == producer || global.Name == size {
			return nil, globalRootErrorV7(global.At, "reserved global producer binding '%s'", global.Name)
		}
	}
	copy.Funcs = append(copy.Funcs, &frontend.FuncDecl{
		Pos: at, Name: producer, Uses: []string{"alloc", "mem"},
		ReturnType: frontend.TypeRef{At: at, Kind: frontend.TypeRefSlice,
			Elem: &frontend.TypeRef{At: at, Name: "u8"}},
		Params: []frontend.ParamDecl{{At: at, Name: size,
			Type: frontend.TypeRef{At: at, Name: "Int"}}},
		Body: []frontend.Stmt{&frontend.ReturnStmt{At: at,
			Value: &frontend.CallExpr{At: at, Name: "core.make_u8",
				Args: []frontend.Expr{&frontend.IdentExpr{At: at, Name: size}}}}},
	})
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
	return &result, nil
}
