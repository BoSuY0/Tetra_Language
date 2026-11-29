package semantics

import "tetra_language/compiler/internal/frontend"

// throwingOwnedErrorLeafTypeV13 widens the V12 owned error payload from a
// direct owned slice to a direct canonical owned String leaf. Both have one
// allocation owner at the payload's first slot.
func throwingOwnedErrorLeafTypeV13(name string, types map[string]*TypeInfo) bool {
	return ownedAllocationSliceType(name) || ownedStringLeafV7(name, types)
}

// throwingOwnedErrorFreshStringV13 admits only a direct fresh String birth as a
// thrown payload: a String copy builtin or a checked owned String producer whose
// arguments are read-only.
func throwingOwnedErrorFreshStringV13(
	expr frontend.Expr,
	funcs map[string]FuncSig,
	types map[string]*TypeInfo,
	module string,
	imports map[string]string,
) bool {
	call, direct := expr.(*frontend.CallExpr)
	if !direct || call == nil || !ownedStringArgumentsReadV8(call) {
		return false
	}
	if throwingOwnedStringCatchBirthSyntaxV12(call) {
		return true
	}
	return borrowStringProducerV8(expr, "str", funcs, types, module, imports)
}

// throwingOwnedErrorScalarSlotsV13 reports whether a checked type has no
// release, region or pointer authority, so a frame of such locals owns nothing.
func throwingOwnedErrorScalarSlotsV13(name string, types map[string]*TypeInfo) bool {
	info := types[name]
	return info != nil && info.SlotCount > 0 &&
		!semanticTypeNeedsReleaseLifecycleV1(name, types) &&
		!typeMayContainRegion(name, types) && !typeMayContainPtr(name, types)
}

// checkedThrowingOwnedErrorRelayV13 authenticates one propagation-only frame:
// a private scalar function whose only owner flow is one direct `try` of an
// already proved scalar frame or relay with the same checked error contract.
// The error edge moves that callee's error value and owner token unchanged and
// the frame holds no other owner local to drop.
func checkedThrowingOwnedErrorRelayV13(
	fn CheckedFunc,
	sig FuncSig,
	funcs map[string]FuncSig,
	calleeNames map[string]bool,
	types map[string]*TypeInfo,
	allowAggregateQuarantine bool,
) (string, bool) {
	_, supported := throwingOwnedErrorShapeForV12(sig.ThrowsType, types)
	if !supported || fn.Decl == nil || !fn.ExplicitMemoryRuntimeV2 ||
		!fn.CanonicalAggregateReleaseV1 || fn.Decl.Async || fn.Decl.Closure ||
		fn.Decl.Public || fn.Decl.ExportName != "" || len(fn.Decl.TypeParams) != 0 ||
		fn.Decl.ExtensionOf != "" || sig.Async || sig.Generic ||
		!sig.ReleaseContractLocal || sig.ReturnReleaseDescriptor != nil ||
		!throwingOwnedErrorScalarSlotsV13(sig.ReturnType, types) ||
		sig.ThrowReleaseDescriptor == nil ||
		!canonicalNestedThrowingResultDescriptorV2(
			sig.ThrowsType, sig.ThrowReleaseDescriptor, types,
		) {
		return "", false
	}
	if sig.ReleaseLifecycleUnsupported != "" &&
		(!allowAggregateQuarantine || sig.ReleaseLifecycleUnsupported !=
			ReleaseLifecycleUnsupportedAggregateTransferV1) {
		return "", false
	}
	for index, paramType := range sig.ParamTypes {
		if !throwingOwnedErrorScalarSlotsV13(paramType, types) ||
			semanticStringAt(sig.ParamOwnership, index) == "consume" ||
			semanticStringAt(sig.ParamOwnership, index) == "inout" ||
			index < len(sig.ParamReleaseDescriptors) &&
				sig.ParamReleaseDescriptors[index] != nil {
			return "", false
		}
	}
	for _, local := range fn.Locals {
		if !throwingOwnedErrorScalarSlotsV13(local.TypeName, types) {
			return "", false
		}
	}
	tryCount, throwCount, catchCount := 0, 0, 0
	callee := ""
	valid := true
	_, _ = rewriteGlobalNodesV7(fn.Decl.Body, func(raw any) (any, error) {
		switch value := raw.(type) {
		case *frontend.ThrowStmt:
			throwCount++
		case *frontend.CatchExpr:
			catchCount++
		case *frontend.TryExpr:
			tryCount++
			call, direct := value.X.(*frontend.CallExpr)
			if !direct || call == nil || !OwnedSliceBranchArmArgsPlainV2(call) {
				valid = false
				break
			}
			name, err := resolveCheckedCallName(
				call.Name, funcs, fn.Module, fn.Imports, call.At,
			)
			target, found := funcs[name]
			if err != nil || !found || !calleeNames[name] || name == fn.Name ||
				target.ThrowsType != sig.ThrowsType ||
				!throwingOwnedErrorScalarSlotsV13(target.ReturnType, types) ||
				target.ThrowReleaseDescriptor == nil ||
				target.ThrowReleaseDescriptor.DescriptorID !=
					sig.ThrowReleaseDescriptor.DescriptorID {
				valid = false
				break
			}
			callee = name
		}
		return raw, nil
	})
	if !valid || tryCount != 1 || throwCount != 0 || catchCount != 0 {
		return "", false
	}
	return callee, true
}

// throwingOwnedErrorRelaysV13 grows the proved scalar frame set by relays in
// dependency order. A relay is admitted only after its callee is admitted, so
// recursion or a cycle never enters the set.
func throwingOwnedErrorRelaysV13(
	program *CheckedProgram,
	declarations map[string]CheckedFunc,
	frames map[string]bool,
	allowAggregateQuarantine bool,
) map[string]bool {
	admitted := map[string]bool{}
	callees := make(map[string]bool, len(frames))
	for name := range frames {
		callees[name] = true
	}
	for changed := true; changed; {
		changed = false
		for name, sig := range program.FuncSigs {
			fn, found := declarations[name]
			if !found || callees[name] {
				continue
			}
			if _, relay := checkedThrowingOwnedErrorRelayV13(
				fn, sig, program.FuncSigs, callees, program.Types,
				allowAggregateQuarantine,
			); relay {
				admitted[name], callees[name] = true, true
				changed = true
			}
		}
	}
	return admitted
}

// CheckedThrowingOwnedErrorRelayV13 authenticates a relay frame against the
// set of already authenticated scalar frames and relays.
func CheckedThrowingOwnedErrorRelayV13(
	fn CheckedFunc,
	funcs map[string]FuncSig,
	types map[string]*TypeInfo,
	calleeNames map[string]bool,
) bool {
	sig, found := funcs[fn.Name]
	if !found {
		return false
	}
	_, relay := checkedThrowingOwnedErrorRelayV13(
		fn, sig, funcs, calleeNames, types, false,
	)
	return relay
}

// throwingOwnedErrorScalarFrameSigsV13 names the scalar functions whose checked
// signature already carries a cleared owned error lifecycle. Only semantic
// refinement clears that marker for a frame or relay of this error shape.
func throwingOwnedErrorScalarFrameSigsV13(
	self string, funcs map[string]FuncSig, types map[string]*TypeInfo,
) map[string]bool {
	names := map[string]bool{}
	for name, sig := range funcs {
		_, supported := throwingOwnedErrorShapeForV12(sig.ThrowsType, types)
		if supported && name != self && sig.ReleaseLifecycleUnsupported == "" &&
			sig.ReturnReleaseDescriptor == nil &&
			throwingOwnedErrorScalarSlotsV13(sig.ReturnType, types) &&
			canonicalNestedThrowingResultDescriptorV2(
				sig.ThrowsType, sig.ThrowReleaseDescriptor, types,
			) {
			names[name] = true
		}
	}
	return names
}
