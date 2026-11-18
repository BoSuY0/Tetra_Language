package semantics

import (
	"strings"

	"tetra_language/compiler/internal/frontend"
)

// ThrowingClosureFrameProducerV12 proves the bounded producer used by a
// propagated try: a local synchronous function returns one closure-bearing
// aggregate, has a scalar error channel, and receives no owner authority.
func ThrowingClosureFrameProducerV12(
	sig FuncSig,
	types map[string]*TypeInfo,
) bool {
	if sig.ReleaseLifecycleUnsupported != "" || !sig.ReleaseContractLocal ||
		sig.Async || sig.Generic || sig.ThrowsType == "" ||
		semanticNormalizeOwnership(sig.ReturnOwnership) == "borrow" ||
		sig.ThrowReleaseDescriptor != nil ||
		!canonicalNestedThrowingResultDescriptorV2(
			sig.ReturnType,
			sig.ReturnReleaseDescriptor,
			types,
		) || len(sig.ParamReleaseDescriptors) != 0 &&
		len(sig.ParamReleaseDescriptors) != len(sig.ParamTypes) {
		return false
	}
	errorType := types[sig.ThrowsType]
	if errorType == nil || errorType.Kind != TypeEnum ||
		errorType.RuntimeOwned || errorType.SlotCount != 1 {
		return false
	}
	for _, variant := range errorType.EnumCases {
		if len(variant.PayloadTypes) != 0 {
			return false
		}
	}
	leaves, supported := ClosureAggregateLeavesV10(sig.ReturnType, types)
	return supported && len(leaves) != 0 &&
		throwingClosureFrameProducerParamsV12(sig, types, leaves)
}

// ThrowingClosureFrameCallerV12 proves the small propagated-try frame that
// can adopt a throwing closure aggregate. The result exists only after the
// call's success edge. The caller either observes the closure and releases
// the aggregate at return, or drops the aggregate before returning.
func ThrowingClosureFrameCallerV12(
	caller CheckedFunc,
	checked *CheckedProgram,
) bool {
	if checked == nil || caller.Decl == nil || caller.Decl.Closure ||
		!caller.ExplicitMemoryRuntimeV2 || !caller.CanonicalAggregateReleaseV1 ||
		caller.Async || caller.ThrowsType == "" || len(caller.Decl.TypeParams) != 0 {
		return false
	}
	sig, found := checked.FuncSigs[caller.Name]
	if !found || sig.Async || sig.Generic || !sig.ReleaseContractLocal ||
		sig.ThrowsType == "" || sig.ThrowsType != caller.ThrowsType ||
		semanticTypeNeedsReleaseLifecycleV1(sig.ReturnType, checked.Types) ||
		sig.ReturnReleaseDescriptor != nil ||
		(sig.ReleaseLifecycleUnsupported != "" &&
			sig.ReleaseLifecycleUnsupported != ReleaseLifecycleUnsupportedAggregateTransferV1) {
		return false
	}
	for index, typeName := range sig.ParamTypes {
		ownership := semanticStringAt(sig.ParamOwnership, index)
		if semanticTypeNeedsReleaseLifecycleV1(typeName, checked.Types) ||
			ownership == "consume" || ownership == "inout" {
			return false
		}
	}
	for _, ref := range sig.ParamReleaseDescriptors {
		if ref != nil {
			return false
		}
	}
	body := caller.Decl.Body
	if len(body) < 2 || len(body) > 6 {
		return false
	}
	bindingIndex := 0
	var prelude *frontend.LetStmt
	binding, ok := body[bindingIndex].(*frontend.LetStmt)
	if !ok || binding == nil || binding.Name == "" {
		return false
	}
	tryExpr, ok := binding.Value.(*frontend.TryExpr)
	if !ok || tryExpr == nil {
		prelude = binding
		bindingIndex++
		if bindingIndex >= len(body)-1 {
			return false
		}
		binding, ok = body[bindingIndex].(*frontend.LetStmt)
		if !ok || binding == nil || binding.Name == "" {
			return false
		}
		tryExpr, ok = binding.Value.(*frontend.TryExpr)
		if !ok || tryExpr == nil {
			return false
		}
	}
	call, ok := tryExpr.X.(*frontend.CallExpr)
	if !ok || call == nil || len(call.TypeArgs) != 0 {
		return false
	}
	target, err := resolveCheckedCallName(
		call.Name,
		checked.FuncSigs,
		caller.Module,
		caller.Imports,
		call.At,
	)
	producer, found := checked.FuncSigs[target]
	if err != nil || !found || producer.ThrowsType != sig.ThrowsType ||
		len(call.Args) != len(producer.ParamTypes) ||
		!ThrowingClosureFrameProducerV12(producer, checked.Types) {
		return false
	}
	bindingType, err := resolveTypeName(
		&binding.Type,
		caller.Module,
		caller.Imports,
	)
	if err != nil || bindingType != producer.ReturnType {
		return false
	}
	if !throwingClosureFrameOwnerInputPreludeV12(
		prelude,
		call,
		producer,
		caller,
		checked,
	) {
		return false
	}

	index := bindingIndex + 1
	observations := 0
	for index < len(body)-1 && observations < 2 {
		if result, scalar := body[index].(*frontend.LetStmt); scalar {
			resultType, typeErr := resolveTypeName(
				&result.Type,
				caller.Module,
				caller.Imports,
			)
			if typeErr != nil || semanticTypeNeedsReleaseLifecycleV1(
				resultType,
				checked.Types,
			) {
				return false
			}
			calls, valid := throwingClosureFrameObservationV12(
				result.Value,
				binding.Name,
				producer.ReturnType,
				caller,
				checked,
			)
			if !valid || calls == 0 {
				return false
			}
			observations++
			index++
			continue
		}
		break
	}
	if index < len(body)-1 {
		if _, thirdObservation := body[index].(*frontend.LetStmt); thirdObservation {
			return false
		}
	}
	dropped := false
	if index < len(body)-1 {
		drop, ok := body[index].(*frontend.DropStmt)
		if !ok || drop == nil {
			return false
		}
		root, direct := drop.Value.(*frontend.IdentExpr)
		if !direct || root == nil || root.Name != binding.Name {
			return false
		}
		dropped = true
		index++
	}
	if index != len(body)-1 {
		return false
	}
	ret, ok := body[index].(*frontend.ReturnStmt)
	if !ok || ret == nil {
		return false
	}
	calls, valid := throwingClosureFrameObservationV12(
		ret.Value,
		binding.Name,
		producer.ReturnType,
		caller,
		checked,
	)
	if !valid || (dropped && calls != 0) ||
		(!dropped && observations == 0 && calls == 0) {
		return false
	}
	return true
}

func throwingClosureFrameObservationV12(
	expr frontend.Expr,
	root string,
	typeName string,
	caller CheckedFunc,
	checked *CheckedProgram,
) (int, bool) {
	if checked == nil {
		return 0, false
	}
	typ := checked.Types[typeName]
	if expr == nil || root == "" || typ == nil || typ.Kind != TypeStruct {
		return 0, false
	}
	calls := 0
	valid := true
	_, err := rewriteGlobalNodesV7(expr, func(raw any) (any, error) {
		node, ok := raw.(*frontend.CallExpr)
		if !ok || node == nil || len(node.Args) == 0 {
			return raw, nil
		}
		fieldExpr, ok := node.Args[0].(*frontend.FieldAccessExpr)
		if !ok || fieldExpr == nil {
			return raw, nil
		}
		ident, named := fieldExpr.Base.(*frontend.IdentExpr)
		if !named || ident == nil ||
			ident.Name != root {
			return raw, nil
		}
		fieldName := fieldExpr.Field
		field, found := typ.FieldMap[fieldName]
		dispatchName, resolveErr := resolveCheckedCallName(
			node.Name,
			checked.FuncSigs,
			caller.Module,
			caller.Imports,
			node.At,
		)
		dispatch, dispatchFound := checked.FuncSigs[dispatchName]
		callerSig := checked.FuncSigs[caller.Name]
		if !found || strings.Contains(fieldName, ".") ||
			!strings.Contains(field.TypeName, "__v7_closure_erased_") ||
			resolveErr != nil || !dispatchFound || dispatch.Async || dispatch.Generic ||
			dispatch.ThrowsType != "" || dispatch.ReturnType != callerSig.ReturnType ||
			semanticTypeNeedsReleaseLifecycleV1(dispatch.ReturnType, checked.Types) ||
			len(dispatch.ParamTypes) != len(node.Args) || len(dispatch.ParamTypes) == 0 ||
			dispatch.ParamTypes[0] != field.TypeName ||
			semanticStringAt(dispatch.ParamOwnership, 0) != "borrow" ||
			!strings.Contains(dispatchName, "__v7_closure_erased_") ||
			!strings.HasSuffix(dispatchName, "_dispatch") {
			valid = false
			return raw, nil
		}
		for index, paramType := range dispatch.ParamTypes[1:] {
			ownership := semanticStringAt(dispatch.ParamOwnership, index+1)
			if semanticTypeNeedsReleaseLifecycleV1(paramType, checked.Types) ||
				ownership == "consume" || ownership == "inout" {
				valid = false
			}
		}
		calls++
		return raw, nil
	})
	if err != nil || !valid {
		return calls, false
	}
	rootUses := 0
	_, err = rewriteGlobalNodesV7(expr, func(raw any) (any, error) {
		switch node := raw.(type) {
		case *frontend.IdentExpr:
			if node != nil && node.Name == root {
				rootUses++
			}
		case *frontend.CallExpr:
			if node != nil && strings.HasPrefix(node.Name, root+".") {
				valid = false
			}
		case *frontend.TryExpr, *frontend.CatchExpr, *frontend.AwaitExpr,
			*frontend.ClosureExpr:
			valid = false
		}
		return raw, nil
	})
	return calls, err == nil && valid && rootUses == calls
}

func refineThrowingClosureFrameCallersV12(checked *CheckedProgram) {
	if checked == nil {
		return
	}
	for _, caller := range checked.Funcs {
		sig, found := checked.FuncSigs[caller.Name]
		if !found || sig.ReleaseLifecycleUnsupported !=
			ReleaseLifecycleUnsupportedAggregateTransferV1 ||
			!ThrowingClosureFrameCallerV12(caller, checked) {
			continue
		}
		sig.ReleaseLifecycleUnsupported = ""
		checked.FuncSigs[caller.Name] = sig
	}
}
