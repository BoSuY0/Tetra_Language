package semantics

import (
	"tetra_language/compiler/internal/frontend"
	"tetra_language/compiler/internal/releasecontract"
)

// heapEnumLeafGuardsV12 accepts the root enum discriminator and each checked
// enum or optional discriminator below it. The guarded-layout walker produced
// these offsets from the same type table; this gate keeps their root and kind
// boundaries explicit for the heap-frame construction.
func heapEnumLeafGuardsV12(
	root *TypeInfo,
	leaf OwnedGuardedReleaseLeafV2,
) (bool, bool) {
	if root == nil || root.Kind != TypeEnum || len(leaf.Guards) == 0 {
		return false, false
	}
	extended := false
	for index, guard := range leaf.Guards {
		if index == 0 {
			if guard.Kind != releasecontract.ReleaseGuardEnumTagEq ||
				guard.Path != "" || guard.Offset != 0 ||
				guard.ExpectedOrdinal < 0 ||
				int(guard.ExpectedOrdinal) >= len(root.EnumCases) {
				return false, false
			}
			continue
		}
		if guard.Path == "" || guard.Offset <= 0 || guard.Offset >= root.SlotCount {
			return false, false
		}
		switch guard.Kind {
		case releasecontract.ReleaseGuardEnumTagEq:
			if guard.ExpectedOrdinal < 0 {
				return false, false
			}
		case releasecontract.ReleaseGuardOptionalPresent:
			if guard.ExpectedOrdinal != 0 {
				return false, false
			}
		default:
			return false, false
		}
		extended = true
	}
	return extended, true
}

// guardedHeapConsumedSumV12 extends whole-value consumed-sum transport only
// to heap-backed leaves whose complete enum/optional ancestry is replayable.
// Island leaves retain their separate capability and physical-source proof.
func guardedHeapConsumedSumV12(name string, types map[string]*TypeInfo) bool {
	info := types[name]
	if info == nil || info.Kind != TypeEnum && info.Kind != TypeOptional {
		return false
	}
	leaves, supported := OwnedReleaseGuardedLeavesV2(name, types)
	if !supported || len(leaves) == 0 {
		return false
	}
	for _, leaf := range leaves {
		if leaf.TypeName == "island" ||
			!(ownedAllocationSliceType(leaf.TypeName) ||
				ownedStringLeafV7(leaf.TypeName, types) ||
				ownedCollectionReleaseV7(leaf.TypeName, types)) ||
			len(leaf.Guards) == 0 ||
			!IslandConsumedGuardChainV2(name, leaf, types) {
			return false
		}
	}
	return true
}

// guardedHeapOptionalStructLocalV12 is a materialization boundary for a
// direct struct birth that mixes an optional heap leaf with another heap
// leaf. The ordinary ownership checker still proves each live leaf claim.
func guardedHeapOptionalStructLocalV12(
	fn *frontend.FuncDecl,
	name string,
	expr frontend.Expr,
	types map[string]*TypeInfo,
	module string,
	imports map[string]string,
) bool {
	info := types[name]
	if fn == nil || fn.Async || fn.HasThrows || fn.Closure ||
		info == nil || info.Kind != TypeStruct {
		return false
	}
	leaves, supported := OwnedReleaseGuardedLeavesV2(name, types)
	if !supported || len(leaves) == 0 {
		return false
	}
	hasOptional, hasBareHeap := false, false
	for _, leaf := range leaves {
		if leaf.TypeName == "island" ||
			!(ownedAllocationSliceType(leaf.TypeName) ||
				ownedStringLeafV7(leaf.TypeName, types)) {
			return false
		}
		if len(leaf.Guards) == 0 {
			hasBareHeap = hasBareHeap || ownedAllocationSliceType(leaf.TypeName)
			continue
		}
		for _, guard := range leaf.Guards {
			if guard.Kind != releasecontract.ReleaseGuardOptionalPresent {
				return false
			}
			hasOptional = true
		}
	}
	if !hasOptional || !hasBareHeap {
		return false
	}
	proof, exact := HeapEnumConstructorProofForV12(
		fn, name, expr, types, module, imports,
	)
	return exact && len(proof.Leaves) != 0
}

// HeapEnumLocalConstructorLeafV12 binds one physical token lookup to an exact
// immutable constructor root and one active leaf in that root. PLIR provenance
// must still connect the leaf to an existing release binding.
func HeapEnumLocalConstructorLeafV12(
	fn *frontend.FuncDecl,
	root string,
	path string,
	types map[string]*TypeInfo,
	module string,
	imports map[string]string,
) bool {
	if fn == nil || root == "" || path == "" {
		return false
	}
	index := heapEnumBirthIndexForV12(fn)
	decl := index.declarations[root]
	if decl == nil || decl.Mutable || index.invalid[root] {
		return false
	}
	name, err := resolveTypeName(&decl.Type, module, imports)
	if err != nil || !heapEnumGuardedPayloadTypeV12(name, types) {
		return false
	}
	proof, exact := HeapEnumConstructorProofForV12(
		fn, name, decl.Value, types, module, imports,
	)
	if !exact {
		return false
	}
	for _, leaf := range proof.Leaves {
		if leaf.Path == path {
			return true
		}
	}
	return false
}

// bindGuardedHeapSumForwardReturnV12 proves one unchanged consumed heap sum
// crosses the existing whole-root result ABI. It adds no constructor, branch,
// projection, unwind, or new owner authority.
func bindGuardedHeapSumForwardReturnV12(
	fn *frontend.FuncDecl,
	sig *FuncSig,
	types map[string]*TypeInfo,
) bool {
	if fn == nil || sig == nil || fn.Async || fn.HasThrows || fn.Closure ||
		sig.Async || sig.Generic || sig.ThrowsType != "" || !sig.ReleaseContractLocal ||
		sig.ReturnOwnership == "borrow" || len(fn.Params) != 1 || len(fn.Body) != 1 ||
		len(sig.ParamTypes) != 1 || len(sig.ParamOwnership) != 1 ||
		len(sig.ParamReleaseDescriptors) != 1 || sig.ParamOwnership[0] != "consume" ||
		sig.ParamTypes[0] != sig.ReturnType ||
		!guardedHeapConsumedSumV12(sig.ReturnType, types) {
		return false
	}
	param := fn.Params[0]
	ret, returned := fn.Body[0].(*frontend.ReturnStmt)
	if !returned {
		return false
	}
	value, direct := ret.Value.(*frontend.IdentExpr)
	incoming := sig.ParamReleaseDescriptors[0]
	if !direct || param.Name == "" || param.Ownership != "consume" ||
		value.Name != param.Name || incoming == nil ||
		incoming.Kind != releasecontract.DescriptorRefConcrete ||
		incoming.DescriptorID == "" {
		return false
	}
	sig.ReturnOwnership = "owned"
	sig.ReturnReleaseDescriptor = cloneSemanticReleaseRef(incoming)
	if ownedStringCarrierV7(sig.ReturnType, types) {
		sig.OwnedStringAggregateResultV7 = true
	}
	return true
}

func bindGuardedHeapSumForwardContractV12(
	checked *CheckedProgram,
	name string,
	sig *FuncSig,
) bool {
	if checked == nil || sig == nil {
		return false
	}
	matches := 0
	var decl *frontend.FuncDecl
	for index := range checked.Funcs {
		fn := &checked.Funcs[index]
		if fn.Name != name {
			continue
		}
		matches++
		if fn.ExplicitMemoryRuntimeV2 {
			decl = fn.Decl
		}
	}
	return matches == 1 && decl != nil &&
		bindGuardedHeapSumForwardReturnV12(decl, sig, checked.Types)
}

func guardedHeapSumForwardCallV12(
	checked *CheckedProgram,
	caller CheckedFunc,
	call *frontend.CallExpr,
) bool {
	if checked == nil || call == nil {
		return false
	}
	name, err := resolveCheckedCallName(
		call.Name, checked.FuncSigs, caller.Module, caller.Imports, call.At,
	)
	sig, found := checked.FuncSigs[name]
	if err != nil || !found || sig.ReturnReleaseDescriptor == nil {
		return false
	}
	copy := sig
	if !bindGuardedHeapSumForwardContractV12(checked, name, &copy) ||
		copy.ReturnReleaseDescriptor == nil ||
		copy.ReturnReleaseDescriptor.DescriptorID != sig.ReturnReleaseDescriptor.DescriptorID {
		return false
	}
	return true
}

// refineGuardedHeapSumForwardCallersV12 reruns only callers that name the
// exact forwarder above. Release descriptors are populated after the first
// body scan, so the second scan can authenticate the returned whole sum.
func refineGuardedHeapSumForwardCallersV12(checked *CheckedProgram) {
	if checked == nil {
		return
	}
	for _, caller := range checked.Funcs {
		sig, found := checked.FuncSigs[caller.Name]
		if !found || !caller.ExplicitMemoryRuntimeV2 || caller.Decl == nil ||
			caller.Async || caller.ThrowsType != "" || caller.Decl.Closure ||
			sig.ReleaseLifecycleUnsupported !=
				ReleaseLifecycleUnsupportedAggregateTransferV1 {
			continue
		}
		hasForward := false
		_, _ = rewriteGlobalNodesV7(caller.Decl.Body, func(raw any) (any, error) {
			if call, ok := raw.(*frontend.CallExpr); ok &&
				guardedHeapSumForwardCallV12(checked, caller, call) {
				hasForward = true
			}
			return raw, nil
		})
		if !hasForward || !functionCanUseReleaseDataflowV1(
			caller.Decl, sig, checked.FuncSigs, checked.Types,
			caller.Module, caller.Imports, true, true,
		) {
			continue
		}
		sig.ReleaseLifecycleUnsupported = ""
		checked.FuncSigs[caller.Name] = sig
	}
}
