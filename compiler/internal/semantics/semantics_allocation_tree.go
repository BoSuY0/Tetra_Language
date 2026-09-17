package semantics

import (
	"fmt"
	"strings"

	"tetra_language/compiler/internal/frontend"
)

// Aggregate allocation authority comes from individual owned leaves, never
// from a struct/enum's name. Source constructors can also contain borrowed views.
// Keep alias provenance until the ownership checker consumes the allocation.
func bindOwnedAllocationTreeFromExpr(
	target, typeName string, expr frontend.Expr,
	funcs map[string]FuncSig, types map[string]*TypeInfo,
	module string, imports map[string]string, state *regionState,
) {
	if state == nil || target == "" || ownedAllocationSliceType(typeName) {
		return
	}
	leaves := ownedAllocationTreeFromExpr(expr, typeName, funcs, types, module, imports, state)
	for path := range state.ownedAllocationSlices {
		if path == target || ownershipPathPrefix(target, path) {
			delete(state.ownedAllocationSlices, path)
			state.bindOwnershipAlias(path, "")
		}
	}
	for leaf, source := range leaves {
		path := joinResourcePath(target, leaf)
		state.ownedAllocationSlices[path] = true
		state.bindOwnershipAlias(path, source)
	}
}

// Empty source means a fresh owned result of an authenticated consuming call.
// A nonempty source is an alias to an existing allocation, including projections.
func ownedAllocationTreeFromExpr(
	expr frontend.Expr, typeName string,
	funcs map[string]FuncSig, types map[string]*TypeInfo,
	module string, imports map[string]string, state *regionState,
) map[string]string {
	out := map[string]string{}
	if expr == nil || state == nil {
		return out
	}
	info := types[typeName]
	// A known inactive variant has no live allocation. Retain that guarded
	// fact through local bindings so a later consume does not require its owner.
	if info != nil && info.Kind == TypeEnum {
		if ordinal, known := actorResultConstructorOrdinalV1(
			expr, typeName, types, module, imports,
		); known {
			active := fmt.Sprintf("$case%d.", ordinal)
			for _, leaf := range allocationLeafPaths(typeName, types, "", map[string]bool{}) {
				if !strings.HasPrefix(leaf, active) {
					out[leaf] = ""
				}
			}
		}
	}
	if _, absent := expr.(*frontend.NoneLitExpr); absent &&
		info != nil && info.Kind == TypeOptional {
		for _, leaf := range allocationLeafPaths(typeName, types, "", map[string]bool{}) {
			out[leaf] = "" // No live payload behind the optional-present guard.
		}
		return out
	}
	if path, ok := resourcePathForExpr(expr); ok {
		if info != nil && info.Kind == TypeOptional && ownedAllocationSliceType(info.ElemType) &&
			ownedAllocationPathHasAuthority(path, state) {
			out[resourceElementPath("")] = path
			return out
		}
		for _, leaf := range allocationLeafPaths(typeName, types, "", map[string]bool{}) {
			source := joinResourcePath(path, leaf)
			if ownedAllocationPathHasAuthority(source, state) {
				out[leaf] = source
			}
		}
		return out
	}
	merge := func(prefix, childType string, child frontend.Expr) {
		for leaf, source := range ownedAllocationTreeFromExpr(
			child, childType, funcs, types, module, imports, state,
		) {
			out[joinResourcePath(prefix, leaf)] = source
		}
	}
	if ownedAllocationSliceType(typeName) {
		if ownedAllocationSliceExprHasAuthority(expr, funcs, module, imports, state) {
			out[""] = ""
		}
		return out
	}
	if info == nil {
		return out
	}
	switch value := expr.(type) {
	case *frontend.TryExpr:
		merge("", typeName, value.X)
	case *frontend.AwaitExpr:
		merge("", typeName, value.X)
	case *frontend.StructLitExpr:
		if info.Kind == TypeStruct {
			for _, field := range info.Fields {
				for _, supplied := range value.Fields {
					if supplied.Name == field.Name {
						merge(field.Name, field.TypeName, supplied.Value)
					}
				}
			}
		}
	case *frontend.CallExpr:
		sig, known := funcs[value.Name]
		if value.ActorOperationV1 == 5 && strings.HasPrefix(value.Name, actorSendSymbolPrefixV1) &&
			known && len(sig.ParamTypes) == 2 && len(value.Args) == 2 &&
			sig.ReturnType == typeName && info.ActorResultName == "SendResult" {
			message := ownedAllocationTreeFromExpr(
				value.Args[1], sig.ParamTypes[1], funcs, types, module, imports, state,
			)
			for _, returned := range []struct {
				name string
				arg  int
			}{{"not_sent", 2}, {"delivery_indeterminate", 0}} {
				ordinal := info.CaseMap[returned.name].Ordinal
				prefix := resourceEnumPayloadPath("", ordinal, returned.arg)
				for leaf := range message {
					out[joinResourcePath(prefix, leaf)] = ""
				}
			}
			return out
		}
		if known && sig.ReturnType == typeName &&
			state.checkedActorResultCalls[value] == value.Name &&
			allocationResultHasReleaseContractV1(sig, types) {
			for _, leaf := range allocationLeafPaths(typeName, types, "", map[string]bool{}) {
				out[leaf] = ""
			}
			return out
		}
		enumType, row, found, err := resolveEnumCaseConstructorCall(value, types, module, imports)
		if err == nil && found && enumType == typeName {
			for i, arg := range value.Args {
				if i < len(row.PayloadTypes) {
					merge(resourceEnumPayloadPath("", row.Ordinal, i), row.PayloadTypes[i], arg)
				}
			}
		}
	}
	return out
}

func ownedAllocationPathHasAuthority(path string, state *regionState) bool {
	if state == nil {
		return false
	}
	seen := map[string]bool{}
	for path != "" && !seen[path] {
		seen[path] = true
		if state.ownedAllocationSlices[path] {
			return true
		}
		next, ok := state.ownershipAliasSource(path)
		if !ok {
			break
		}
		path = next
	}
	return false
}

// An explicit local binding transfers the aggregate's owned allocations.
// Synthetic match temporaries only observe the existing ownership paths.
func moveOwnedAllocationTreeFromPath(
	target, typeName string, expr frontend.Expr, types map[string]*TypeInfo, state *regionState,
) {
	source, ok := resourcePathForExpr(expr)
	if !ok || source == target {
		return
	}
	if info := types[typeName]; info != nil && info.Kind == TypeOptional &&
		ownedAllocationPathHasAuthority(source, state) {
		return // Optional construction retains the source alias until transfer.
	}
	for _, leaf := range allocationLeafPaths(typeName, types, "", map[string]bool{}) {
		destination := joinResourcePath(target, leaf)
		if !state.ownedAllocationSlices[destination] {
			continue
		}
		origin := joinResourcePath(source, leaf)
		if alias, ok := state.ownershipAliasSource(destination); ok {
			origin = alias
		}
		state.bindOwnershipAlias(destination, "")
		state.markConsumed(origin, expr.Pos())
		delete(state.ownedAllocationSlices, origin)
	}
}

func allocationLeafPaths(
	typeName string, types map[string]*TypeInfo, prefix string, visiting map[string]bool,
) []string {
	if ownedAllocationSliceType(typeName) {
		return []string{prefix}
	}
	info := types[typeName]
	if info == nil || visiting[typeName] {
		return nil
	}
	visiting[typeName] = true
	defer delete(visiting, typeName)
	var out []string
	add := func(child, path string) {
		out = append(out, allocationLeafPaths(child, types, path, visiting)...)
	}
	switch info.Kind {
	case TypeStruct:
		for _, field := range info.Fields {
			add(field.TypeName, resourceFieldPath(prefix, field.Name))
		}
	case TypeEnum:
		for _, row := range info.EnumCases {
			for i, child := range row.PayloadTypes {
				add(child, resourceEnumPayloadPath(prefix, row.Ordinal, i))
			}
		}
	case TypeArray, TypeOptional:
		add(info.ElemType, resourceElementPath(prefix))
	}
	return out
}
