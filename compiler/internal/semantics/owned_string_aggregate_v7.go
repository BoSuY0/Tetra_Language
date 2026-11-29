package semantics

import (
	"strconv"
	"strings"

	"tetra_language/compiler/internal/frontend"
	"tetra_language/compiler/internal/releasecontract"
	"tetra_language/compiler/internal/releasederive"
)

// This fact belongs to one checked program. It does not change the source type
// or its two value slots. A release binding, never the type, proves ownership.
func installOwnedStringAggregateV7(types map[string]*TypeInfo, opt CheckOptions) error {
	if opt.CanonicalAggregateReleaseV1 && opt.ExplicitMemoryRuntimeV2 {
		types["str"].OwnedStringAggregateV7 = true
		layout, _, err := ownedStringCollectionLayoutV7("str", types)
		if err != nil {
			return err
		}
		types["str"].CollectionValue = layout
	}
	return nil
}

func ownedStringLeafV7(name string, types map[string]*TypeInfo) bool {
	return name == "str" && types[name] != nil && types[name].OwnedStringAggregateV7
}

func checkedProgramStringLeavesV7(checked *CheckedProgram) bool {
	for _, fn := range checked.Funcs {
		if !fn.ExplicitMemoryRuntimeV2 {
			continue
		}
		if stringAggregateContainsV7(fn.ReturnType, checked.Types) {
			return true
		}
		for _, local := range fn.Locals {
			if stringAggregateContainsV7(local.TypeName, checked.Types) {
				return true
			}
		}
	}
	return false
}

func stringAggregateContainsV7(name string, types map[string]*TypeInfo) bool {
	if !ownedStringLeafV7("str", types) {
		return false
	}
	seen := map[string]bool{}
	var walk func(string) bool
	walk = func(name string) bool {
		if name == "str" {
			return true
		}
		info := types[name]
		if info == nil || seen[name] {
			return false
		}
		seen[name] = true
		switch info.Kind {
		case TypeStruct:
			for _, field := range info.Fields {
				if walk(field.TypeName) {
					return true
				}
			}
		case TypeEnum:
			for _, variant := range info.EnumCases {
				for _, payload := range variant.PayloadTypes {
					if walk(payload) {
						return true
					}
				}
			}
		case TypeOptional, TypeArray, TypeSlice:
			return walk(info.ElemType)
		}
		return false
	}
	return walk(name)
}

func ownedStringOwnershipTreeV7(
	name string, types map[string]*TypeInfo,
) (releasederive.OwnershipTree, bool) {
	if !ownedStringLeafV7(name, types) {
		return releasederive.OwnershipTree{}, false
	}
	return releasederive.OwnershipTree{
		Kind: releasederive.NodeOwnedAllocation, ShapeKey: "core.OwnedAllocationSlice.str.v1",
		EarlyReleaseSafe: true,
	}, true
}

// Layout enumeration does not mint authority. The constructor and call proofs
// must supply each live leaf's token. Sums retain their exact discriminants.
func ownedStringGuardedLeavesV7(
	name string, types map[string]*TypeInfo,
) ([]OwnedGuardedReleaseLeafV2, bool) {
	var leaves []OwnedGuardedReleaseLeafV2
	active := map[string]bool{}
	var walk func(string, string, string, int, []OwnedReleaseGuardV2) bool
	walk = func(name, path, resource string, offset int, guards []OwnedReleaseGuardV2) bool {
		if name == "str" || name == "island" || ownedAllocationSliceType(name) {
			leaves = append(leaves, OwnedGuardedReleaseLeafV2{
				OwnedAllocationLeafV1: OwnedAllocationLeafV1{Path: path, TypeName: name, Offset: offset},
				ResourcePath:          resource, Guards: append([]OwnedReleaseGuardV2(nil), guards...),
			})
			return true
		}
		info := types[name]
		if info == nil || info.RuntimeOwned || isMemoryRawReleaseType(name) || active[name] {
			return false
		}
		active[name] = true
		defer delete(active, name)
		switch info.Kind {
		case TypeStruct:
			for _, field := range info.Fields {
				if field.Offset < 0 || !walk(field.TypeName, joinResourcePath(path, field.Name),
					resourceFieldPath(resource, field.Name), offset+field.Offset, guards) {
					return false
				}
			}
		case TypeOptional:
			if info.SlotCount < 2 {
				return false
			}
			guard := OwnedReleaseGuardV2{
				Kind: releasecontract.ReleaseGuardOptionalPresent, Path: path,
				Offset: offset + info.SlotCount - 1,
			}
			nested := append(append([]OwnedReleaseGuardV2(nil), guards...), guard)
			return walk(info.ElemType, joinResourcePath(path, "value"),
				resourceElementPath(resource), offset, nested)
		case TypeEnum:
			for _, variant := range info.EnumCases {
				if variant.Ordinal < 0 || len(variant.PayloadSlots) != len(variant.PayloadTypes) {
					return false
				}
				guard := OwnedReleaseGuardV2{
					Kind: releasecontract.ReleaseGuardEnumTagEq, Path: path,
					Offset: offset, ExpectedOrdinal: variant.Ordinal,
				}
				nested := append(append([]OwnedReleaseGuardV2(nil), guards...), guard)
				payloadOffset := offset + 1
				for i, payload := range variant.PayloadTypes {
					child := variant.Name + "." + strconv.Itoa(i)
					if variant.PayloadSlots[i] < 0 || !walk(payload, joinResourcePath(path, child),
						resourceEnumPayloadPath(resource, variant.Ordinal, i), payloadOffset, nested) {
						return false
					}
					payloadOffset += variant.PayloadSlots[i]
				}
			}
		case TypeArray, TypeSlice:
			return false
		default:
			return !typeContainsOwnedAllocationSlice(name, types, nil) &&
				!typeContainsIslandReleaseV2(name, types, nil)
		}
		return true
	}
	if !walk(name, "", "", 0, nil) {
		return nil, false
	}
	return leaves, true
}

func ownedStringUnguardedLeavesV7(
	name string, types map[string]*TypeInfo,
) ([]OwnedAllocationLeafV1, bool) {
	guarded, supported := ownedStringGuardedLeavesV7(name, types)
	var leaves []OwnedAllocationLeafV1
	for _, leaf := range guarded {
		if len(leaf.Guards) != 0 {
			return nil, false
		}
		leaves = append(leaves, leaf.OwnedAllocationLeafV1)
	}
	return leaves, supported
}

func ownedStringAggregateConstructionV7(expr frontend.Expr, state *regionState) bool {
	if state == nil || !state.explicitMemoryRuntimeV2 {
		return false
	}
	switch value := expr.(type) {
	case *frontend.StructLitExpr:
		return !ownedStringNestedControlFlowV7(value)
	case *frontend.CatchExpr:
		if !throwingOwnedStringCatchMarkerV12(value.ResultLocal) ||
			value.ResultType != "str" || len(value.Cases) == 0 {
			return false
		}
		for _, arm := range value.Cases {
			if arm.Guard != nil || !throwingOwnedStringCatchArmSyntaxV12(arm.Value) {
				return false
			}
		}
		return true
	case *frontend.CallExpr:
		short := value.ResolvedType
		if dot := strings.LastIndex(short, "."); dot >= 0 {
			short = short[dot+1:]
		}
		parts := strings.Split(value.Name, ".")
		return short != "" && len(parts) >= 2 && parts[len(parts)-2] == short &&
			len(value.Args) != 0 &&
			!ownedStringNestedControlFlowV7(value)
	}
	return false
}

func checkOwnedStringLeafV7(
	expr frontend.Expr, valueType string, state *regionState,
) (bool, error) {
	if state == nil || !state.explicitMemoryRuntimeV2 || valueType != "str" {
		return false, nil
	}
	if ownedStringNestedControlFlowV7(expr) {
		return true, ownershipDiagnosticf(expr.Pos(),
			"owned String aggregate leaf requires a nonthrowing direct birth or a named owner")
	}
	return true, nil
}

func ownedStringSumLeavesV7(
	name string, types map[string]*TypeInfo,
) ([]OwnedAllocationSumLeafV1, bool) {
	info := types[name]
	if info == nil || info.Kind != TypeOptional && info.Kind != TypeEnum {
		return nil, false
	}
	guarded, supported := ownedStringGuardedLeavesV7(name, types)
	var leaves []OwnedAllocationSumLeafV1
	for _, leaf := range guarded {
		if len(leaf.Guards) != 1 || leaf.Guards[0].Path != "" {
			return nil, false
		}
		caseName := "some"
		if info.Kind == TypeEnum {
			caseName, _, _ = strings.Cut(leaf.Path, ".")
		}
		leaves = append(leaves, OwnedAllocationSumLeafV1{
			OwnedAllocationLeafV1: leaf.OwnedAllocationLeafV1, Case: caseName,
		})
	}
	return leaves, supported && len(leaves) != 0
}

// String aggregate construction moves a named owner. A borrowed String stays
// a view and has no release binding. Explicit .copy() makes a distinct owner.
func bindOwnedStringAggregateV7(
	target, typeName, valueType string, expr frontend.Expr, funcs map[string]FuncSig,
	types map[string]*TypeInfo, module string, imports map[string]string, state *regionState,
) bool {
	if state == nil || !state.explicitMemoryRuntimeV2 || typeName == "str" ||
		!stringAggregateContainsV7(typeName, types) {
		return false
	}
	info := types[typeName]
	if info == nil || info.Kind != TypeStruct && info.Kind != TypeOptional && info.Kind != TypeEnum {
		return false
	}
	if source, direct := resourcePathForExpr(expr); direct && valueType == typeName {
		if source == target {
			return true
		}
		leaves, supported := ownedStringGuardedLeavesV7(typeName, types)
		if !supported {
			return false
		}
		clearOwnedAllocationSliceFieldsV1(target, state)
		moved := false
		for _, leaf := range leaves {
			from := joinResourcePath(source, leaf.Path)
			if state.ownedAllocationSlices[from] {
				state.ownedAllocationSlices[joinResourcePath(target, leaf.Path)] = true
				delete(state.ownedAllocationSlices, from)
				moved = true
			}
		}
		if moved {
			state.markConsumed(source, expr.Pos())
		}
		return true
	}
	if call, direct := expr.(*frontend.CallExpr); direct {
		if sig, found := ownedAllocationSliceCallSig(call, funcs); found && sig.ReturnType == typeName {
			clearOwnedAllocationSliceFieldsV1(target, state)
			delete(state.ownedAllocationSlices, target)
			if sig.ReturnOwnership != "borrow" && sig.ReturnReleaseDescriptor != nil {
				if info.Kind == TypeOptional || info.Kind == TypeEnum {
					state.ownedAllocationSlices[target] = true
					return true
				}
				leaves, supported := ownedStringGuardedLeavesV7(typeName, types)
				if supported {
					for _, leaf := range leaves {
						state.ownedAllocationSlices[joinResourcePath(target, leaf.Path)] = true
					}
				}
			}
			return true
		}
	}
	var payloads []ownedSumPayloadV1
	if info.Kind == TypeStruct {
		literal, direct := expr.(*frontend.StructLitExpr)
		if !direct {
			return false
		}
		for _, init := range literal.Fields {
			field, found := info.FieldMap[init.Name]
			if !found {
				return false
			}
			payloads = append(payloads, ownedSumPayloadV1{
				path: init.Name, typeName: field.TypeName, value: init.Value,
			})
		}
	} else {
		var known bool
		payloads, known = ownedAllocationSumPayloadsV1(typeName, valueType, expr, types)
		if !known {
			return false
		}
	}
	clearOwnedAllocationSliceFieldsV1(target, state)
	delete(state.ownedAllocationSlices, target)
	for _, payload := range payloads {
		path := joinResourcePath(target, payload.path)
		if payload.typeName != "str" {
			bindOwnedAllocationSliceFromExpr(path, payload.typeName, payload.typeName,
				payload.value, funcs, types, module, imports, state)
			continue
		}
		if !ownedAllocationSliceExprHasAuthority(payload.value, funcs, module, imports, state) {
			continue
		}
		state.ownedAllocationSlices[path] = true
		if source, direct := resourcePathForExpr(payload.value); direct && source != path {
			state.markConsumed(source, payload.value.Pos())
			delete(state.ownedAllocationSlices, source)
		}
	}
	return true
}

func ownedStringNestedControlFlowV7(expr frontend.Expr) bool {
	switch value := expr.(type) {
	case *frontend.TryExpr, *frontend.AwaitExpr, *frontend.CatchExpr, *frontend.MatchExpr:
		return true
	case *frontend.StructLitExpr:
		for _, field := range value.Fields {
			if ownedStringNestedControlFlowV7(field.Value) {
				return true
			}
		}
	case *frontend.CallExpr:
		for _, arg := range value.Args {
			if ownedStringNestedControlFlowV7(arg) {
				return true
			}
		}
	}
	return false
}
