package semantics

import "tetra_language/compiler/internal/frontend"

// Resolve every named String source before any constructor field consumes it.
// Two fields cannot move one token. Borrowed fields and explicit copies do not
// carry that token and do not enter this set.
func checkOwnedStringConstructorSourcesV7(
	expr frontend.Expr, name string, types map[string]*TypeInfo, state *regionState,
) error {
	if state == nil || !state.explicitMemoryRuntimeV2 || !stringAggregateContainsV7(name, types) {
		return nil
	}
	seen := map[string]bool{}
	claim := func(path string, pos frontend.Position) error {
		owner := canonicalOwnedAllocationSliceOwnerV1(path, state)
		if seen[owner] {
			return ownershipDiagnosticf(pos,
				"owned String constructor moves source '%s' more than once; copy explicitly", owner)
		}
		seen[owner] = true
		return nil
	}
	var walk func(frontend.Expr, string) error
	walk = func(expr frontend.Expr, name string) error {
		if path, direct := resourcePathForExpr(expr); direct {
			if name == "str" && state.ownedAllocationSlices[path] {
				return claim(path, expr.Pos())
			}
			if name != "str" && stringAggregateContainsV7(name, types) {
				if state.ownedAllocationSlices[path] {
					return claim(path, expr.Pos())
				}
				leaves, supported := ownedStringGuardedLeavesV7(name, types)
				if supported {
					for _, leaf := range leaves {
						from := joinResourcePath(path, leaf.Path)
						if leaf.TypeName == "str" && state.ownedAllocationSlices[from] {
							if err := claim(from, expr.Pos()); err != nil {
								return err
							}
						}
					}
				}
			}
			return nil
		}
		info := types[name]
		if info == nil {
			return nil
		}
		switch value := expr.(type) {
		case *frontend.StructLitExpr:
			for _, init := range value.Fields {
				if field, found := info.FieldMap[init.Name]; found {
					if err := walk(init.Value, field.TypeName); err != nil {
						return err
					}
				}
			}
		case *frontend.CallExpr:
			if info.Kind == TypeEnum {
				if variant, found := enumCaseForConstructorV1(value, info); found {
					for i, payload := range variant.PayloadTypes {
						if i < len(value.Args) {
							if err := walk(value.Args[i], payload); err != nil {
								return err
							}
						}
					}
				}
			}
		}
		return nil
	}
	return walk(expr, name)
}
