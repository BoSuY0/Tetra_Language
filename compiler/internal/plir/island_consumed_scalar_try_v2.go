package plir

import (
	"strings"

	"tetra_language/compiler/internal/frontend"
	"tetra_language/compiler/internal/releasecontract"
	"tetra_language/compiler/internal/semantics"
)

func verifiedScalarThrowConsumedGeneralV2(
	fn Function, call Operation, descriptors map[string]releasecontract.ReleaseDescriptorV1,
) bool {
	if !fn.ExplicitMemoryRuntimeV2 || !call.GuardedCallExplicitV2 || fn.Summary == nil ||
		fn.ReleaseUnsupported != nil || fn.Summary.ReturnType != "i32" || fn.Summary.ThrowsType == "" ||
		call.CallDispatch != CallDispatchDirect || call.CallNoUnwind || call.CallTarget == "" ||
		call.Source == "" || len(call.CallArgDirectLocalsV2) != 2 || len(call.Outputs) != 1 ||
		len(call.ReleaseUses) == 0 {
		return false
	}
	root := call.CallArgDirectLocalsV2[0]
	if root ==
		"" || !containsString(call.Inputs, root) || call.Outputs[0] == valueID(ValueLocal, root) {
		return false
	}
	values := map[string]Value{}
	for _, value := range fn.Values {
		if values[value.ID].ID != "" {
			return false
		}
		values[value.ID] = value
	}
	rootValue, result := values[valueID(ValueLocal, root)], values[call.Outputs[0]]
	if rootValue.Kind != ValueLocal || rootValue.Mutable || rootValue.Source == "" ||
		result.Kind != ValueLocal || result.Type != "i32" {
		return false
	}
	bindings := map[string]ReleaseBindingV1{}
	for _, binding := range fn.ReleaseBindings {
		if binding.ID == "" || bindings[binding.ID].ID != "" || binding.TypeName != "island" ||
			binding.FunctionID != fn.Name || !strings.HasPrefix(binding.ValueID, "local:"+root+".") {
			return false
		}
		bindings[binding.ID] = binding
	}
	if len(bindings) != len(call.ReleaseUses) {
		return false
	}
	used := map[string]bool{}
	paths := map[string]string{}
	for _, use := range call.ReleaseUses {
		binding, found := bindings[use.BindingID]
		path := strings.TrimPrefix(binding.ValueID, "local:"+root+".")
		if !found || used[use.BindingID] || use.Role != ReleaseUseConsume ||
			use.DescriptorID != binding.DescriptorID || path == "" || paths[path] != "" ||
			!containsString(call.Inputs, binding.ValueID) {
			return false
		}
		used[use.BindingID], paths[path] = true, binding.DescriptorID
	}
	rootMatches := 0
	for rootID := range descriptors {
		leaves, supported := nestedConsumedParamDescriptorLeavesV2(rootID, descriptors)
		if !supported || len(leaves) < len(paths) {
			continue
		}
		matched := true
		for path, id := range paths {
			leaf, found := leaves[path]
			if !found || leaf.typeName != "island" || leaf.descriptorID != id {
				matched = false
			}
		}
		if matched {
			rootMatches++
		}
	}
	return rootMatches == 1
}

// The general explicit-v2 try source keeps the same closed scalar caller:
// one immutable sum literal, one direct try call, and its scalar return.
// Owned error payloads and heap payloads need separate transport proofs.
func (b *builder) nestedConsumedGeneralScalarTrySourceV2(
	root *frontend.LetStmt, sig semantics.FuncSig,
) bool {
	if b == nil || !b.fn.ExplicitMemoryRuntimeV2 || root == nil ||
		len(sig.ParamTypes) != 2 || root.Type.Name != sig.ParamTypes[0] {
		return false
	}
	leaves, supported := semantics.OwnedReleaseGuardedLeavesV2(root.Type.Name, b.types)
	if !supported || len(leaves) == 0 ||
		!islandConsumedGeneralLiteralV2(root.Value, root.Type.Name, b.types) {
		return false
	}
	for _, leaf := range leaves {
		if leaf.
			TypeName != "island" || !semantics.IslandConsumedGuardChainV2(root.Type.Name, leaf, b.types) {
			return false
		}
	}
	errorType := b.types[sig.ThrowsType]
	if errorType == nil || errorType.Kind != semantics.TypeEnum {
		return false
	}
	for _, variant := range errorType.EnumCases {
		if len(variant.PayloadTypes) != 0 {
			return false
		}
	}
	return true
}

func (b *builder) nestedConsumedGeneralTryOwnerCountV2(
	root *frontend.LetStmt, sig semantics.FuncSig,
) (int, bool) {
	if !b.nestedConsumedGeneralScalarTrySourceV2(root, sig) {
		return 0, false
	}
	leaves, _ := semantics.OwnedReleaseGuardedLeavesV2(root.Type.Name, b.types)
	count := 0
	for _, leaf := range leaves {
		if !semantics.IslandConsumedLeafInactiveV2(root.Value, root.Type.Name, leaf.Path, b.types) {
			count++
		}
	}
	return count, true
}

func islandConsumedGeneralLiteralV2(
	expr frontend.Expr, typeName string, types map[string]*semantics.TypeInfo,
) bool {
	if !semantics.IslandConsumedDirectConstructionV2(expr, typeName, types) {
		return false
	}
	info := types[typeName]
	if info.Kind == semantics.TypeOptional {
		if _, none := expr.(*frontend.NoneLitExpr); none {
			return true
		}
		return islandConsumedGeneralLiteralV2(expr, info.ElemType, types)
	}
	if info.Kind == semantics.TypeEnum {
		if _, empty := expr.(*frontend.FieldAccessExpr); empty {
			return true
		}
		call := expr.(*frontend.CallExpr)
		for _, variant := range info.EnumCases {
			if call.Name != typeName+"."+variant.Name {
				continue
			}
			for index, payload := range variant.PayloadTypes {
				if !islandConsumedGeneralLiteralV2(call.Args[index], payload, types) {
					return false
				}
			}
			return true
		}
		return false
	}
	call, ok := expr.(*frontend.CallExpr)
	if !ok || typeName != "island" || call.Name != "core.island_new" || len(call.Args) != 1 {
		return false
	}
	size, ok := call.Args[0].(*frontend.NumberExpr)
	if !ok {
		return false
	}
	count, valid := size.Int32Value()
	return valid && count > 0
}
