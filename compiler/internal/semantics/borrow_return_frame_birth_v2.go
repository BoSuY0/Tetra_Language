package semantics

import "tetra_language/compiler/internal/frontend"

// A borrow result does not transfer the frame's release authority. The
// caller must already own its storage through a borrow or inout parameter.
func rejectFrameBornBorrowReturnV2(pos frontend.Position) error {
	return lifetimeDiagnosticf(pos,
		"borrow result requires caller storage from a borrow or inout parameter; "+
			"frame-born or unproven owners cannot leave the frame")
}

func borrowedReturnOwnerIsCallerDerivedV2(
	owner string, borrowedParams map[string]struct{}, state *regionState,
) bool {
	if borrowedReturnOwnerIsParameterDerived(owner, borrowedParams) {
		return true
	}
	if owner == "" || state == nil {
		return false
	}
	for _, param := range state.inoutReleaseParams {
		// The existing caller-storage model gives unannotated parameters
		// borrow authority. Consume still transfers authority to this frame.
		mode := scopeEscapeParamOwnershipV1(param.Name, state)
		if (mode == "borrow" || mode == "inout") &&
			(owner == param.Name || ownershipPathPrefix(param.Name, owner)) {
			return true
		}
	}
	return false
}

func checkBorrowReturnParameterSourceV2(
	expr frontend.Expr, returnType, owner string, borrowed bool,
	borrowedParams map[string]struct{}, locals map[string]LocalInfo,
	globals map[string]GlobalInfo, funcs map[string]FuncSig, types map[string]*TypeInfo,
	module string, imports map[string]string, state *regionState, pos frontend.Position,
) error {
	if err := checkBorrowReturnInoutGenerationV2(expr, returnType, locals, globals,
		funcs, types, module, imports, state, pos); err != nil {
		return err
	}
	if path, ok := resourcePathForExpr(expr); ok &&
		borrowedReturnOwnerIsCallerDerivedV2(path, borrowedParams, state) {
		return nil
	}
	// Retain the existing, more specific diagnostic for a local borrowed
	// source. It already refuses that source below this proof hook.
	if borrowed && !borrowedReturnOwnerIsCallerDerivedV2(owner, borrowedParams, state) {
		return nil
	}
	leaves := ownedRegionSliceLeafPaths(returnType, types, "", map[string]bool{})
	if len(leaves) <= 1 && borrowed &&
		borrowedReturnOwnerIsCallerDerivedV2(owner, borrowedParams, state) {
		return nil
	}
	if len(leaves) != 0 && state != nil {
		leaves, err := borrowReturnActiveEnumSliceLeavesV2(
			expr, returnType, leaves, types, module, imports,
		)
		if err != nil {
			return err
		}
		summary, err := returnOwnerSummaryForExpr(expr, returnType, locals, globals,
			funcs, types, module, imports, state)
		if err != nil {
			return err
		}
		proven := len(leaves) != 0
		for _, leaf := range leaves {
			sources := summary[leaf]
			if len(sources) == 0 {
				proven = false
			}
			for _, source := range sources {
				if source.ParamIndex < 0 || source.ParamIndex >= len(state.paramNames) ||
					!borrowedReturnOwnerIsCallerDerivedV2(
						state.paramNames[source.ParamIndex], borrowedParams, state,
					) {
					proven = false
				}
			}
		}
		if proven {
			return nil
		}
	}
	return rejectFrameBornBorrowReturnV2(pos)
}

// An exact enum constructor occupies only its selected case. Inactive
// payloads need no owner, while every occupied slice still needs its proof.
func borrowReturnActiveEnumSliceLeavesV2(
	expr frontend.Expr, returnType string, all []string, types map[string]*TypeInfo,
	module string, imports map[string]string,
) ([]string, error) {
	call, ok := expr.(*frontend.CallExpr)
	if !ok {
		return all, nil
	}
	enumType, variant, found, err := resolveEnumCaseConstructorCall(call, types, module, imports)
	if err != nil {
		return nil, err
	}
	if !found || enumType != returnType {
		return all, nil
	}
	var active []string
	for index, payloadType := range variant.PayloadTypes {
		active = append(active, ownedRegionSliceLeafPaths(payloadType, types,
			resourceEnumPayloadPath("", variant.Ordinal, index), map[string]bool{})...)
	}
	return active, nil
}

// The parameter path is caller storage only while its incoming owner remains
// live. A replacement can retire that owner and leave saved views behind.
func checkBorrowReturnInoutGenerationV2(
	expr frontend.Expr, returnType string, locals map[string]LocalInfo,
	globals map[string]GlobalInfo, funcs map[string]FuncSig, types map[string]*TypeInfo,
	module string, imports map[string]string, state *regionState, pos frontend.Position,
) error {
	if state == nil || len(state.inoutReleaseWrites) == 0 {
		return nil
	}
	replaced := func(index int, path string) bool {
		for leaf, writes := range state.inoutReleaseWrites[index] {
			if leaf != path && !ownershipPathPrefix(leaf, path) && !ownershipPathPrefix(path, leaf) {
				continue
			}
			for _, source := range writes {
				if source.ParamIndex != index || source.ParamPath != leaf {
					return true
				}
			}
		}
		return false
	}
	refuse := func() error {
		return lifetimeDiagnosticf(pos,
			"borrow result from replaced inout storage requires a live incoming owner generation; "+
				"replacement ownership cannot leave through borrow")
	}
	if path, ok := resourcePathForExpr(expr); ok {
		for index, param := range state.inoutReleaseParams {
			if param.Ownership != "inout" ||
				path != param.Name && !ownershipPathPrefix(param.Name, path) {
				continue
			}
			for _, leaf := range ownedRegionSliceLeafPaths(returnType, types, "", map[string]bool{}) {
				full := joinResourcePath(path, leaf)
				for written := range state.inoutReleaseWrites[index] {
					if full == joinResourcePath(param.Name, written) && replaced(index, written) {
						return refuse()
					}
				}
			}
		}
	}
	summary, err := returnOwnerSummaryForExpr(expr, returnType, locals, globals,
		funcs, types, module, imports, state)
	if err != nil {
		return err
	}
	for _, sources := range summary {
		for _, source := range sources {
			if replaced(source.ParamIndex, source.ParamPath) {
				return refuse()
			}
		}
	}
	return nil
}
