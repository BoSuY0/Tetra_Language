package semantics

// directNamedOwnedFunctionValueV12 identifies an immutable local whose exact
// target is a named function. The checker can authenticate this call by
// resolving it to that function before release planning. Mutable callbacks,
// callback parameters, closures, enum payloads, and callable handles keep the
// indirect function-type boundary.
func directNamedOwnedFunctionValueV12(
	info LocalInfo,
	types map[string]*TypeInfo,
) bool {
	if !info.FunctionTypeValue || info.FunctionValue == "" || info.Mutable ||
		info.FunctionParamName != "" || info.GenericFunctionValue ||
		info.FunctionHandleValue || info.FunctionEnumPayload ||
		len(info.FunctionCaptures) != 0 {
		return false
	}
	if ownedAllocationValueTypeV1(info.FunctionReturnType, true) &&
		semanticNormalizeOwnership(info.FunctionReturnOwnership) != "borrow" {
		return true
	}
	for index, typeName := range info.FunctionParamTypes {
		if ownershipAt(info.FunctionParamOwnership, index) == "consume" &&
			(ownedAllocationValueTypeV1(typeName, true) ||
				typeContainsOwnedAllocationSlice(typeName, types, nil)) {
			return true
		}
	}
	return false
}
