package semantics

import (
	"reflect"
	"sort"
	"tetra_language/compiler/internal/frontend"
	"tetra_language/compiler/internal/releasederive"
)

// ownedReturnClassV7 classifies a single return of a String-carrier aggregate
// by what live leaves it contributes. A payload-less enum case contributes no
// leaf, so it is compatible with owned returns (the caller's guarded destructor
// frees nothing for that case) and must not be mistaken for a borrowed leaf.
type ownedReturnClassV7 int

const (
	// ownedReturnBorrowedV7 marks a return whose aggregate holds a live leaf
	// that this function does not own (borrowed or literal). Mixing it with an
	// owned return is the real hazard the cross-return check refuses.
	ownedReturnBorrowedV7 ownedReturnClassV7 = iota
	// ownedReturnOwnedV7 marks a return whose every live leaf is owned here
	// (including a case that carries no releasable leaf at all).
	ownedReturnOwnedV7
	// ownedReturnNoLeafV7 marks a payload-less enum case: zero leaves, so it is
	// compatible with any other return and contributes nothing to release.
	ownedReturnNoLeafV7
)

type ownedStringReturnFactsV7 map[*frontend.ReturnStmt]ownedReturnClassV7

// payloadlessEnumCaseReturnV7 reports that expr constructs a payload-less case
// of enum name, i.e. a return that carries no owned or borrowed leaf.
func payloadlessEnumCaseReturnV7(
	expr frontend.Expr, name string, types map[string]*TypeInfo,
) bool {
	info := types[name]
	if info == nil || info.Kind != TypeEnum {
		return false
	}
	if access, ok := expr.(*frontend.FieldAccessExpr); ok {
		if access.EnumType != "" && access.EnumType != name {
			return false
		}
		variant, found := info.CaseMap[access.Field]
		return found && len(variant.PayloadTypes) == 0
	}
	if call, ok := expr.(*frontend.CallExpr); ok {
		if variant, found := enumCaseForConstructorV1(call, info); found {
			return len(variant.PayloadTypes) == 0
		}
	}
	return false
}

func ownedStringCarrierV7(name string, types map[string]*TypeInfo) bool {
	info := types[name]
	return info != nil && (info.Kind == TypeStruct || info.Kind == TypeOptional ||
		info.Kind == TypeEnum) && stringAggregateContainsV7(name, types)
}

// rejectDroppedOwnedStringAggregateResultV7 refuses a bare call statement whose
// result is an owned String-aggregate (a callee admitted via
// OwnedStringAggregateResultV7, e.g. `make(k) -> Msg`). The result is born but
// bound to no owner, so the v2 lowering emits no release site and the program
// traps (MEMRT2011/MEMRT2003). Raising the diagnostic on the canonical pass makes
// auto fall back to previous-default, which releases the temporary correctly;
// the forced v2 build refuses, matching every other unsupported v2 shape. Bare
// `str` and owned allocation slices keep their own unbound-rvalue diagnostics.
func rejectDroppedOwnedStringAggregateResultV7(
	expr frontend.Expr, funcs map[string]FuncSig, types map[string]*TypeInfo,
	module string, imports map[string]string, state *regionState,
) error {
	if !stateCanonicalReleaseV1(state) {
		return nil
	}
	call, ok := expr.(*frontend.CallExpr)
	if !ok || call == nil {
		return nil
	}
	name, err := resolveCheckedCallName(call.Name, funcs, module, imports, call.At)
	if err != nil {
		return nil
	}
	sig, found := funcs[name]
	if !found || !sig.OwnedStringAggregateResultV7 {
		return nil
	}
	return ownershipDiagnosticf(call.At,
		"owned String aggregate result requires an ownership target; "+
			"bind, return, or consume the value directly")
}

func recordOwnedStringReturnV7(
	stmt *frontend.ReturnStmt, name, actual string, funcs map[string]FuncSig,
	types map[string]*TypeInfo, module string, imports map[string]string,
	state *regionState, analysis *functionAnalysisState,
) error {
	if state == nil || !state.explicitMemoryRuntimeV2 || !ownedStringCarrierV7(name, types) {
		return nil
	}
	if payloadlessEnumCaseReturnV7(stmt.Value, name, types) {
		recordOwnedStringReturnClassV7(stmt, ownedReturnNoLeafV7, analysis)
		return nil
	}
	if result := types[name]; state.managedBackingTake != nil && result.Kind == TypeOptional &&
		result.ElemType == actual {
		name = actual
	}
	any, all := ownedStringValueAuthorityV7(stmt.Value, name, funcs, types, module, imports, state)
	if any && !all {
		return ownershipDiagnosticf(stmt.At,
			"owned String aggregate return requires owned authority for every live leaf; "+
				"copy borrowed or literal String leaves explicitly")
	}
	class := ownedReturnBorrowedV7
	if all {
		class = ownedReturnOwnedV7
	}
	recordOwnedStringReturnClassV7(stmt, class, analysis)
	return nil
}

func recordOwnedStringReturnClassV7(
	stmt *frontend.ReturnStmt, class ownedReturnClassV7, analysis *functionAnalysisState,
) {
	if analysis == nil {
		return
	}
	if analysis.ownedStringReturnsV7 == nil {
		analysis.ownedStringReturnsV7 = ownedStringReturnFactsV7{}
	}
	analysis.ownedStringReturnsV7[stmt] = class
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
		// A non-none value returned where the result type is `T?` is a `T`
		// implicitly wrapped in the optional. A direct struct literal carries
		// the owned leaves of its ElemType, so classify it by recursing into
		// ElemType (the same path the non-optional struct return already uses).
		if lit, direct := expr.(*frontend.StructLitExpr); direct {
			return ownedStringValueAuthorityV7(
				lit, info.ElemType, funcs, types, module, imports, state,
			)
		}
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
	hasOwned, hasBorrowed, hasNoLeaf := false, false, false
	var borrowed []*frontend.ReturnStmt
	var owned []*frontend.ReturnStmt
	if analysis != nil {
		for stmt, class := range analysis.ownedStringReturnsV7 {
			switch class {
			case ownedReturnOwnedV7:
				hasOwned = true
				owned = append(owned, stmt)
			case ownedReturnBorrowedV7:
				hasBorrowed = true
				borrowed = append(borrowed, stmt)
			case ownedReturnNoLeafV7:
				hasNoLeaf = true
			}
		}
	}
	if hasOwned && hasBorrowed {
		sort.Slice(borrowed, func(i, j int) bool {
			return frontend.FormatPos(borrowed[i].At) < frontend.FormatPos(borrowed[j].At)
		})
		return sig, ownershipDiagnosticf(borrowed[0].At,
			"String aggregate result mixes owned and borrowed leaves across returns; copy explicitly")
	}
	// The payload-less admission is sound for a single owned return site: the
	// caller's guarded destructor frees one token. Two or more owned sites beside
	// a payload-less case produce a malformed release token (MEMRT2003) under the
	// current v2 lowering, so keep those programs on previous-default.
	if hasNoLeaf && len(owned) > 1 {
		sort.Slice(owned, func(i, j int) bool {
			return frontend.FormatPos(owned[i].At) < frontend.FormatPos(owned[j].At)
		})
		return sig, ownershipDiagnosticf(owned[0].At,
			"String aggregate result mixes a payload-less case with multiple owned return sites; "+
				"not yet supported on the memory runtime v2 lane")
	}
	sig.OwnedStringAggregateResultV7 = hasOwned && !hasBorrowed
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
