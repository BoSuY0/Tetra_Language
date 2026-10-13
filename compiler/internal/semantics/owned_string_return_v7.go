package semantics

import (
	"reflect"
	"sort"
	"tetra_language/compiler/internal/frontend"
	"tetra_language/compiler/internal/releasederive"
)

type ownedStringReturnFactsV7 map[*frontend.ReturnStmt]bool

func ownedStringCarrierV7(name string, types map[string]*TypeInfo) bool {
	info := types[name]
	return info != nil && (info.Kind == TypeStruct || info.Kind == TypeOptional ||
		info.Kind == TypeEnum) && stringAggregateContainsV7(name, types)
}

func recordOwnedStringReturnV7(
	stmt *frontend.ReturnStmt, name string, funcs map[string]FuncSig,
	types map[string]*TypeInfo, module string, imports map[string]string,
	state *regionState, analysis *functionAnalysisState,
) error {
	if state == nil || !state.explicitMemoryRuntimeV2 || !ownedStringCarrierV7(name, types) {
		return nil
	}
	any, all := ownedStringValueAuthorityV7(stmt.Value, name, funcs, types, module, imports, state)
	if any && !all {
		return ownershipDiagnosticf(stmt.At,
			"owned String aggregate return requires owned authority for every live leaf; "+
				"copy borrowed or literal String leaves explicitly")
	}
	if analysis != nil {
		if analysis.ownedStringReturnsV7 == nil {
			analysis.ownedStringReturnsV7 = ownedStringReturnFactsV7{}
		}
		analysis.ownedStringReturnsV7[stmt] = all
	}
	return nil
}

func ownedStringValueAuthorityV7(
	expr frontend.Expr, name string, funcs map[string]FuncSig, types map[string]*TypeInfo,
	module string, imports map[string]string, state *regionState,
) (bool, bool) {
	if name == "str" || ownedAllocationSliceType(name) {
		owned := ownedAllocationSliceExprHasAuthority(expr, funcs, module, imports, state)
		return owned, owned
	}
	if path, direct := resourcePathForExpr(expr); direct {
		if state.ownedAllocationSlices[path] {
			return true, true
		}
		leaves, supported := ownedStringGuardedLeavesV7(name, types)
		if !supported || len(leaves) == 0 {
			return false, false
		}
		any, all := false, true
		for _, leaf := range leaves {
			owned := state.ownedAllocationSlices[joinResourcePath(path, leaf.Path)]
			any, all = any || owned, all && owned
		}
		return any, all
	}
	info := types[name]
	if info == nil {
		return false, false
	}
	if _, none := expr.(*frontend.NoneLitExpr); none && info.Kind == TypeOptional {
		return false, true
	}
	var payloads []ownedSumPayloadV1
	if info.Kind == TypeStruct {
		literal, direct := expr.(*frontend.StructLitExpr)
		if direct {
			for _, init := range literal.Fields {
				field, found := info.FieldMap[init.Name]
				if !found {
					return false, false
				}
				if stringAggregateContainsV7(field.TypeName, types) ||
					typeContainsOwnedAllocationSlice(field.TypeName, types, nil) {
					payloads = append(payloads, ownedSumPayloadV1{
						path: init.Name, typeName: field.TypeName, value: init.Value,
					})
				}
			}
			return ownedStringPayloadAuthorityV7(payloads, funcs, types, module, imports, state)
		}
	}
	if info.Kind == TypeOptional {
		if value, direct := expr.(*frontend.CallExpr); direct {
			sig, found := ownedAllocationSliceCallSig(value, funcs)
			if value.ResolvedType == info.ElemType || found && sig.ReturnType == info.ElemType {
				return ownedStringValueAuthorityV7(
					expr, info.ElemType, funcs, types, module, imports, state,
				)
			}
		}
	}
	if info.Kind == TypeEnum {
		if access, empty := expr.(*frontend.FieldAccessExpr); empty && access.EnumType == name {
			variant, found := info.CaseMap[access.Field]
			return false, found && len(variant.PayloadTypes) == 0
		}
		if call, direct := expr.(*frontend.CallExpr); direct {
			if variant, found := enumCaseForConstructorV1(call, info); found {
				for i, payload := range variant.PayloadTypes {
					if stringAggregateContainsV7(payload, types) ||
						typeContainsOwnedAllocationSlice(payload, types, nil) {
						payloads = append(payloads, ownedSumPayloadV1{
							typeName: payload, value: call.Args[i],
						})
					}
				}
				return ownedStringPayloadAuthorityV7(payloads, funcs, types, module, imports, state)
			}
		}
	}
	if call, direct := expr.(*frontend.CallExpr); direct {
		sig, found := ownedAllocationSliceCallSig(call, funcs)
		owned := found && sig.ReturnType == name && sig.ReturnOwnership != "borrow" &&
			sig.ReturnReleaseDescriptor != nil
		return owned, owned
	}
	return false, false
}

func ownedStringPayloadAuthorityV7(
	payloads []ownedSumPayloadV1, funcs map[string]FuncSig, types map[string]*TypeInfo,
	module string, imports map[string]string, state *regionState,
) (bool, bool) {
	any, all := false, true
	for _, payload := range payloads {
		childAny, childAll := ownedStringValueAuthorityV7(
			payload.value, payload.typeName, funcs, types, module, imports, state,
		)
		any, all = any || childAny, all && childAll
	}
	return any, all
}

func applyOwnedStringReturnContractV7(
	sig FuncSig, analysis *functionAnalysisState, types map[string]*TypeInfo,
) (FuncSig, error) {
	if !ownedStringCarrierV7(sig.ReturnType, types) ||
		!sig.ReleaseContractLocal || sig.ReturnOwnership == "borrow" {
		return sig, nil
	}
	sig.OwnedStringAggregateResultV7 = analysis != nil && len(analysis.ownedStringReturnsV7) != 0
	any := false
	var unowned []*frontend.ReturnStmt
	if analysis != nil {
		for stmt, owned := range analysis.ownedStringReturnsV7 {
			sig.OwnedStringAggregateResultV7 = sig.OwnedStringAggregateResultV7 && owned
			any = any || owned
			if !owned {
				unowned = append(unowned, stmt)
			}
		}
	}
	if any && len(unowned) != 0 {
		sort.Slice(unowned, func(i, j int) bool {
			return frontend.FormatPos(unowned[i].At) < frontend.FormatPos(unowned[j].At)
		})
		return sig, ownershipDiagnosticf(unowned[0].At,
			"String aggregate result mixes owned and borrowed leaves across returns; copy explicitly")
	}
	sig.ReturnReleaseDescriptor = nil
	if !sig.OwnedStringAggregateResultV7 {
		return sig, nil
	}
	tree, err := semanticAggregateOwnershipTreeV1(sig.ReturnType, types, map[string]bool{}, true)
	if err != nil {
		return sig, err
	}
	derived, err := releasederive.DeriveReleaseDescriptorV1(tree)
	if err != nil {
		return sig, err
	}
	sig.ReturnOwnership = "owned"
	sig.ReturnReleaseDescriptor = cloneSemanticReleaseRef(derived.Root)
	return sig, nil
}

func bindOwnedStringReturnContractV7(
	checked *CheckedProgram, name string, sig *FuncSig, analysis *functionAnalysisState,
	types map[string]*TypeInfo,
) error {
	updated, err := applyOwnedStringReturnContractV7(*sig, analysis, types)
	if err != nil {
		return err
	}
	if updated.OwnedStringAggregateResultV7 != sig.OwnedStringAggregateResultV7 ||
		updated.ReturnOwnership != sig.ReturnOwnership ||
		!reflect.DeepEqual(updated.ReturnReleaseDescriptor, sig.ReturnReleaseDescriptor) {
		*sig = updated
		checked.FuncSigs[name] = updated
	}
	return nil
}

func stringAggregateUnownedParameterV7(
	name, ownership string, types map[string]*TypeInfo,
) bool {
	return ownedStringCarrierV7(name, types) &&
		ownership != "consume" && ownership != "inout"
}

func keepStringAggregateReturnDescriptorV7(sig FuncSig, types map[string]*TypeInfo) bool {
	return !ownedStringCarrierV7(sig.ReturnType, types) ||
		sig.OwnedStringAggregateResultV7
}
