package semantics

import "tetra_language/compiler/internal/frontend"

// A flat carrier of newly allocated Island views transfers no heap owner.
// Its complete field-to-parameter map must agree with the checked regions.
func islandViewAggregateReturnOwnersV10(
	fn *frontend.FuncDecl, sig FuncSig, types map[string]*TypeInfo,
	state *regionState,
) (ReturnResourceSummary, bool) {
	if state == nil || !state.explicitMemoryRuntimeV2 || !state.canonicalAggregateReleaseV1 ||
		fn == nil || fn.Async || fn.HasThrows || fn.Closure || fn.ExportName != "" ||
		sig.Async || sig.ThrowsType != "" || !sig.ReleaseContractLocal ||
		(sig.ReturnOwnership != "" && sig.ReturnOwnership != "borrow") || len(fn.Body) < 2 {
		return nil, false
	}
	info := types[sig.ReturnType]
	if info == nil || info.Kind != TypeStruct || info.SlotCount > 4 {
		return nil, false
	}
	params := map[string]int{}
	for index, param := range fn.Params {
		if index >= len(sig.ParamTypes) || sig.ParamTypes[index] != "island" ||
			index >= len(sig.ParamOwnership) ||
			(sig.ParamOwnership[index] != "" && sig.ParamOwnership[index] != "borrow") {
			return nil, false
		}
		params[param.Name] = index
	}
	if len(params) == 0 {
		return nil, false
	}
	type view struct {
		param    int
		typeName string
	}
	views := map[string]view{}
	for _, stmt := range fn.Body[:len(fn.Body)-1] {
		local, ok := stmt.(*frontend.LetStmt)
		if !ok || local.Mutable {
			return nil, false
		}
		call, ok := local.Value.(*frontend.CallExpr)
		if !ok || len(call.Args) != 2 || state.ownedAllocationSlices[local.Name] {
			return nil, false
		}
		owner, ok := call.Args[0].(*frontend.IdentExpr)
		param, found := 0, false
		if ok {
			param, found = params[owner.Name]
		}
		if !found {
			return nil, false
		}
		result := ""
		switch call.Name {
		case "core.island_make_u8":
			result = "[]u8"
		case "core.island_make_u16":
			result = "[]u16"
		case "core.island_make_i32":
			result = "[]i32"
		case "core.island_make_bool":
			result = "[]bool"
		default:
			return nil, false
		}
		if _, duplicate := views[local.Name]; duplicate {
			return nil, false
		}
		views[local.Name] = view{param: param, typeName: result}
	}
	exit, ok := fn.Body[len(fn.Body)-1].(*frontend.ReturnStmt)
	if !ok {
		return nil, false
	}
	literal, ok := exit.Value.(*frontend.StructLitExpr)
	if !ok || literal.Type.Name != sig.ReturnType || len(literal.Fields) != len(info.Fields) {
		return nil, false
	}
	owners, seen, used := ReturnResourceSummary{}, map[string]bool{}, map[string]bool{}
	for _, init := range literal.Fields {
		field, found := info.FieldMap[init.Name]
		if !found || seen[init.Name] {
			return nil, false
		}
		seen[init.Name] = true
		local, ok := init.Value.(*frontend.IdentExpr)
		if !ok {
			return nil, false
		}
		view, found := views[local.Name]
		regionParam, regionFound := state.returnRegionSummary[init.Name]
		if !found || used[local.Name] || field.TypeName != view.typeName ||
			!regionFound || regionParam != view.param {
			return nil, false
		}
		used[local.Name] = true
		owners[init.Name] = []ResourceProvenance{{ParamIndex: view.param}}
	}
	return owners, len(owners) != 0 && len(used) == len(views) &&
		len(state.returnRegionSummary) == len(owners)
}

func projectIslandViewAggregateReturnV10(
	fn *frontend.FuncDecl, sig FuncSig, types map[string]*TypeInfo, state *regionState,
) FuncSig {
	if _, proved := islandViewAggregateReturnOwnersV10(fn, sig, types, state); proved {
		sig.ReturnOwnership = "borrow"
		sig.ReturnReleaseDescriptor = nil
	}
	return sig
}

func projectIslandViewAggregateOwnerSummaryV10(
	fn *frontend.FuncDecl, sig FuncSig, summary ReturnResourceSummary,
	types map[string]*TypeInfo, state *regionState,
) ReturnResourceSummary {
	if owners, proved := islandViewAggregateReturnOwnersV10(fn, sig, types, state); proved {
		return owners
	}
	return summary
}
