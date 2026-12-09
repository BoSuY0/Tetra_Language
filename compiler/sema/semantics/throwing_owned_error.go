package semantics

import (
	"strings"
	"tetra_language/compiler/frontend/syntax"
	"tetra_language/compiler/ir/releasecontract"
)

type throwingOwnedErrorShapeV12 struct {
	leaf    OwnedGuardedReleaseLeafV2
	variant EnumCaseInfo
}

func throwingOwnedErrorShapeForV12(
	name string, types map[string]*TypeInfo,
) (throwingOwnedErrorShapeV12, bool) {
	var absent throwingOwnedErrorShapeV12
	info := types[name]
	if info == nil || info.Kind != TypeEnum || info.RuntimeOwned ||
		len(info.EnumCases) == 0 {
		return absent, false
	}
	var ownedVariant EnumCaseInfo
	ownedVariants := 0
	for _, variant := range info.EnumCases {
		if len(variant.PayloadTypes) == 1 &&
			throwingOwnedErrorLeafTypeV13(variant.PayloadTypes[0], types) {
			if len(variant.PayloadSlots) != 1 || variant.PayloadSlots[0] <= 0 {
				return absent, false
			}
			ownedVariant = variant
			ownedVariants++
			continue
		}
		for _, payload := range variant.PayloadTypes {
			if semanticTypeNeedsReleaseLifecycleV1(payload, types) ||
				typeMayContainRegion(payload, types) ||
				typeMayContainPtr(payload, types) {
				return absent, false
			}
		}
	}
	if ownedVariants != 1 {
		return absent, false
	}
	leaves, supported := OwnedReleaseGuardedLeavesV2(name, types)
	if !supported || len(leaves) != 1 || len(leaves[0].Guards) != 1 ||
		leaves[0].TypeName != ownedVariant.PayloadTypes[0] ||
		leaves[0].Path != ownedVariant.Name+".0" || leaves[0].Offset != 1 {
		return absent, false
	}
	guard := leaves[0].Guards[0]
	if guard.Kind != releasecontract.ReleaseGuardEnumTagEq ||
		guard.Path != "" || guard.Offset != 0 ||
		guard.ExpectedOrdinal != ownedVariant.Ordinal {
		return absent, false
	}
	return throwingOwnedErrorShapeV12{
		leaf: leaves[0], variant: ownedVariant,
	}, true
}

func throwingOwnedErrorTypeV12(name string, types map[string]*TypeInfo) bool {
	_, supported := throwingOwnedErrorShapeForV12(name, types)
	return supported
}

// ThrowingOwnedErrorStorageSlotV12 returns the direct slice-owner slot in the
// checked flat error enum. It grants no ownership or lifecycle authority.
func ThrowingOwnedErrorStorageSlotV12(
	name string, types map[string]*TypeInfo,
) (int, bool) {
	_, _, slot, supported := ThrowingOwnedErrorLayoutV12(name, types)
	return slot, supported
}

// ThrowingOwnedErrorLayoutV12 returns the direct leaf type, case ordinal, and
// owner slot for the narrow checked error layout.
func ThrowingOwnedErrorLayoutV12(
	name string, types map[string]*TypeInfo,
) (string, int32, int, bool) {
	shape, supported := throwingOwnedErrorShapeForV12(name, types)
	if !supported {
		return "", 0, 0, false
	}
	return shape.leaf.TypeName, shape.variant.Ordinal, shape.leaf.Offset, true
}

func throwingOwnedErrorDirectThrowsV12(
	body []frontend.Stmt,
	errorType string,
	shape throwingOwnedErrorShapeV12,
	types map[string]*TypeInfo,
	module string,
	imports map[string]string,
	fresh func(frontend.Expr) bool,
) bool {
	throwCount := 0
	tryCount := 0
	catchCount := 0
	valid := true
	_, _ = rewriteGlobalNodesV7(body, func(raw any) (any, error) {
		switch value := raw.(type) {
		case *frontend.TryExpr:
			tryCount++
		case *frontend.CatchExpr:
			catchCount++
		case *frontend.ThrowStmt:
			throwCount++
			if throwingOwnedErrorScalarThrowV13(
				value.Value, errorType, shape, types, module, imports,
			) {
				break
			}
			call, direct := value.Value.(*frontend.CallExpr)
			if !direct || call == nil {
				valid = false
				break
			}
			name, variant, found, err := resolveEnumCaseConstructorCall(
				call, types, module, imports,
			)
			if err != nil || !found ||
				name != errorType || variant.Name != shape.variant.Name ||
				variant.Ordinal != shape.variant.Ordinal || len(call.Args) != 1 ||
				!fresh(call.Args[0]) {
				valid = false
			}
		}
		return raw, nil
	})
	return valid && throwCount != 0 && tryCount == 0 && catchCount == 0
}

func (s *throwingHeapSumStageV12) ownedErrorProducer(
	name string, decl *frontend.FuncDecl, sig FuncSig,
) bool {
	shape, supported := throwingOwnedErrorShapeForV12(sig.ThrowsType, s.types)
	context, hasContext := s.contexts[name]
	if !supported || !hasContext || decl == nil || decl.Async || decl.Closure ||
		decl.Public || decl.ExportName != "" || len(decl.TypeParams) != 0 ||
		decl.ExtensionOf != "" || !decl.HasThrows ||
		sig.ReturnType != shape.leaf.TypeName ||
		semanticNormalizeOwnership(sig.ReturnOwnership) == "borrow" {
		return false
	}
	for _, param := range s.parameters[name] {
		if param.ownership == "consume" || param.ownership == "inout" ||
			semanticTypeNeedsReleaseLifecycleV1(param.typeName, s.types) ||
			typeMayContainRegion(param.typeName, s.types) ||
			typeMayContainPtr(param.typeName, s.types) {
			return false
		}
	}
	return throwingOwnedErrorDirectThrowsV12(
		decl.Body,
		sig.ThrowsType,
		shape,
		s.types,
		context.module,
		context.imports,
		func(expr frontend.Expr) bool {
			return s.ownedProducer(expr, shape.leaf.TypeName)
		},
	)
}

func throwingOwnedErrorFreshSliceV12(
	expr frontend.Expr,
	typeName string,
	funcs map[string]FuncSig,
	types map[string]*TypeInfo,
	module string,
	imports map[string]string,
) bool {
	if ownedStringLeafV7(typeName, types) {
		return throwingOwnedErrorFreshStringV13(expr, funcs, types, module, imports)
	}
	call, direct := expr.(*frontend.CallExpr)
	if !direct || call == nil || !OwnedSliceBranchArmArgsPlainV2(call) {
		return false
	}
	builtin := call.Name
	if target, aliased := ResolveBuiltinAlias(builtin); aliased {
		builtin = target
	}
	if result, found := canonicalOwnedAllocationSliceBuiltinReturnType(builtin); found {
		return result == typeName
	}
	return borrowArgProducerV2(expr, typeName, funcs, types, module, imports)
}

func checkedThrowingOwnedErrorProducerV12(
	fn CheckedFunc,
	sig FuncSig,
	funcs map[string]FuncSig,
	types map[string]*TypeInfo,
	allowAggregateQuarantine bool,
) bool {
	shape, supported := throwingOwnedErrorShapeForV12(sig.ThrowsType, types)
	if !supported || fn.Decl == nil || !fn.ExplicitMemoryRuntimeV2 ||
		!fn.CanonicalAggregateReleaseV1 || fn.Decl.Async || fn.Decl.Closure ||
		fn.Decl.Public || fn.Decl.ExportName != "" || len(fn.Decl.TypeParams) != 0 ||
		fn.Decl.ExtensionOf != "" || sig.Async || sig.Generic ||
		!sig.ReleaseContractLocal || sig.ReturnType != shape.leaf.TypeName ||
		semanticNormalizeOwnership(sig.ReturnOwnership) == "borrow" ||
		!canonicalNestedThrowingResultDescriptorV2(
			sig.ReturnType, sig.ReturnReleaseDescriptor, types,
		) || !canonicalNestedThrowingResultDescriptorV2(
		sig.ThrowsType, sig.ThrowReleaseDescriptor, types,
	) {
		return false
	}
	if sig.ReleaseLifecycleUnsupported != "" &&
		(!allowAggregateQuarantine || sig.ReleaseLifecycleUnsupported !=
			ReleaseLifecycleUnsupportedAggregateTransferV1) {
		return false
	}
	for index, paramType := range sig.ParamTypes {
		if semanticTypeNeedsReleaseLifecycleV1(paramType, types) ||
			typeMayContainRegion(paramType, types) ||
			typeMayContainPtr(paramType, types) ||
			semanticStringAt(sig.ParamOwnership, index) == "consume" ||
			semanticStringAt(sig.ParamOwnership, index) == "inout" ||
			index < len(sig.ParamReleaseDescriptors) &&
				sig.ParamReleaseDescriptors[index] != nil {
			return false
		}
	}
	return throwingOwnedErrorDirectThrowsV12(
		fn.Decl.Body,
		sig.ThrowsType,
		shape,
		types,
		fn.Module,
		fn.Imports,
		func(expr frontend.Expr) bool {
			return throwingOwnedErrorFreshSliceV12(
				expr, shape.leaf.TypeName, funcs, types, fn.Module, fn.Imports,
			)
		},
	)
}

func checkedThrowingOwnedErrorFrameV12(
	fn CheckedFunc,
	sig FuncSig,
	funcs map[string]FuncSig,
	producerNames map[string]bool,
	types map[string]*TypeInfo,
	allowAggregateQuarantine bool,
) bool {
	shape, supported := throwingOwnedErrorShapeForV12(sig.ThrowsType, types)
	if !supported || fn.Decl == nil || !fn.ExplicitMemoryRuntimeV2 ||
		!fn.CanonicalAggregateReleaseV1 || fn.Decl.Async || fn.Decl.Closure ||
		fn.Decl.Public || fn.Decl.ExportName != "" || len(fn.Decl.TypeParams) != 0 ||
		fn.Decl.ExtensionOf != "" || sig.Async || sig.Generic ||
		!sig.ReleaseContractLocal || sig.ReturnReleaseDescriptor != nil ||
		semanticTypeNeedsReleaseLifecycleV1(sig.ReturnType, types) ||
		typeMayContainRegion(sig.ReturnType, types) ||
		typeMayContainPtr(sig.ReturnType, types) ||
		!canonicalNestedThrowingResultDescriptorV2(
			sig.ThrowsType, sig.ThrowReleaseDescriptor, types,
		) {
		return false
	}
	if sig.ReleaseLifecycleUnsupported != "" &&
		(!allowAggregateQuarantine || sig.ReleaseLifecycleUnsupported !=
			ReleaseLifecycleUnsupportedAggregateTransferV1) {
		return false
	}
	for index, paramType := range sig.ParamTypes {
		if semanticTypeNeedsReleaseLifecycleV1(paramType, types) ||
			typeMayContainRegion(paramType, types) ||
			typeMayContainPtr(paramType, types) ||
			semanticStringAt(sig.ParamOwnership, index) == "consume" ||
			semanticStringAt(sig.ParamOwnership, index) == "inout" ||
			index < len(sig.ParamReleaseDescriptors) &&
				sig.ParamReleaseDescriptors[index] != nil {
			return false
		}
	}
	tryCount := 0
	throwCount := 0
	catchCount := 0
	stagedCount := 0
	valid := true
	_, _ = rewriteGlobalNodesV7(fn.Decl.Body, func(raw any) (any, error) {
		switch value := raw.(type) {
		case *frontend.TryExpr:
			tryCount++
		case *frontend.ThrowStmt:
			throwCount++
		case *frontend.CatchExpr:
			catchCount++
		case *frontend.LetStmt:
			if !strings.HasPrefix(value.Name, "$throwing_sum_v12_") {
				break
			}
			tried, direct := value.Value.(*frontend.TryExpr)
			if !direct || tried == nil {
				break
			}
			stagedCount++
			call, direct := tried.X.(*frontend.CallExpr)
			if !direct || call == nil || !OwnedSliceBranchArmArgsPlainV2(call) {
				valid = false
				break
			}
			name, err := resolveCheckedCallName(
				call.Name, funcs, fn.Module, fn.Imports, call.At,
			)
			producer, found := funcs[name]
			local, hasLocal := fn.Locals[value.Name]
			if err != nil || !found || !producerNames[name] || !hasLocal ||
				local.TypeName != shape.leaf.TypeName ||
				producer.ReturnType != shape.leaf.TypeName ||
				producer.ThrowsType != sig.ThrowsType ||
				producer.ThrowReleaseDescriptor == nil ||
				sig.ThrowReleaseDescriptor == nil ||
				producer.ThrowReleaseDescriptor.DescriptorID !=
					sig.ThrowReleaseDescriptor.DescriptorID {
				valid = false
			}
		}
		return raw, nil
	})
	return valid && tryCount == 1 && stagedCount == 1 &&
		throwCount == 0 && catchCount == 0
}

// CheckedThrowingOwnedErrorProducerV12 authenticates the direct throw endpoint
// after its aggregate-transfer quarantine has been removed.
func CheckedThrowingOwnedErrorProducerV12(
	fn CheckedFunc, funcs map[string]FuncSig, types map[string]*TypeInfo,
) bool {
	sig, found := funcs[fn.Name]
	return found && checkedThrowingOwnedErrorProducerV12(
		fn, sig, funcs, types, false,
	)
}

// CheckedThrowingOwnedErrorFrameV12 authenticates one compiler-staged error
// propagation frame after semantic refinement has selected its producer.
func CheckedThrowingOwnedErrorFrameV12(
	fn CheckedFunc,
	funcs map[string]FuncSig,
	types map[string]*TypeInfo,
	producerNames map[string]bool,
) bool {
	sig, found := funcs[fn.Name]
	return found && checkedThrowingOwnedErrorFrameV12(
		fn, sig, funcs, producerNames, types, false,
	)
}

func refineThrowingOwnedErrorFramesV12(
	program *CheckedProgram, frames map[string]bool,
) {
	if program == nil || len(frames) == 0 {
		return
	}
	declarations := make(map[string]CheckedFunc, len(program.Funcs))
	for _, fn := range program.Funcs {
		declarations[fn.Name] = fn
	}
	producerNames := map[string]bool{}
	for name, sig := range program.FuncSigs {
		fn, found := declarations[name]
		if !found || !checkedThrowingOwnedErrorProducerV12(
			fn, sig, program.FuncSigs, program.Types, true,
		) {
			continue
		}
		if sig.ReleaseLifecycleUnsupported ==
			ReleaseLifecycleUnsupportedAggregateTransferV1 {
			sig.ReleaseLifecycleUnsupported = ""
			program.FuncSigs[name] = sig
		}
		producerNames[name] = true
	}
	admittedFrames := map[string]bool{}
	for name := range frames {
		fn, fnFound := declarations[name]
		sig, sigFound := program.FuncSigs[name]
		if !fnFound || !sigFound || !checkedThrowingOwnedErrorFrameV12(
			fn, sig, program.FuncSigs, producerNames, program.Types, true,
		) {
			continue
		}
		admittedFrames[name] = true
		if sig.ReleaseLifecycleUnsupported ==
			ReleaseLifecycleUnsupportedAggregateTransferV1 {
			sig.ReleaseLifecycleUnsupported = ""
			program.FuncSigs[name] = sig
		}
	}
	for name := range throwingOwnedErrorRelaysV13(
		program, declarations, admittedFrames, true,
	) {
		sig := program.FuncSigs[name]
		if sig.ReleaseLifecycleUnsupported ==
			ReleaseLifecycleUnsupportedAggregateTransferV1 {
			sig.ReleaseLifecycleUnsupported = ""
			program.FuncSigs[name] = sig
		}
	}
}

// ThrowingOwnedErrorLifecycleV12 lets PLIR distinguish this checked lifecycle
// from an unproved aggregate transfer. Semantic refinement is the only compiler
// path that clears the marker for a staged frame of this shape.
func ThrowingOwnedErrorLifecycleV12(
	fn CheckedFunc, funcs map[string]FuncSig, types map[string]*TypeInfo,
) bool {
	if CheckedThrowingOwnedErrorProducerV12(fn, funcs, types) {
		return true
	}
	producerNames := map[string]bool{}
	for name, sig := range funcs {
		shape, supported := throwingOwnedErrorShapeForV12(sig.ThrowsType, types)
		if supported && sig.ReleaseLifecycleUnsupported == "" &&
			sig.ReturnType == shape.leaf.TypeName &&
			semanticNormalizeOwnership(sig.ReturnOwnership) != "borrow" &&
			canonicalNestedThrowingResultDescriptorV2(
				sig.ReturnType, sig.ReturnReleaseDescriptor, types,
			) && canonicalNestedThrowingResultDescriptorV2(
			sig.ThrowsType, sig.ThrowReleaseDescriptor, types,
		) {
			producerNames[name] = true
		}
	}
	if CheckedThrowingOwnedErrorFrameV12(fn, funcs, types, producerNames) {
		return true
	}
	// The optional none catch frame is proved by the V14 dataflow lift; its
	// lowering keeps the token lane exact through the V14 store validator.
	if _, proved := ThrowingOptionalCatchTransferV14(fn, funcs, types); proved {
		return true
	}
	return CheckedThrowingOwnedErrorRelayV13(
		fn, funcs, types, throwingOwnedErrorScalarFrameSigsV13(fn.Name, funcs, types),
	)
}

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

// throwingOwnedErrorScalarThrowV13 admits a direct constructor throw of a
// non-owning case of a multi-variant owned error enum. Its payloads are plain
// one-slot scalars, so the error value carries no allocation owner and lowers
// a zero error token. The catch cleanup checks the exact owned tag before it
// uses that token. A payload-free case written without a call stays refused:
// the throw lowering resolves its token by call identity only.
func throwingOwnedErrorScalarThrowV13(
	expr frontend.Expr,
	errorType string,
	shape throwingOwnedErrorShapeV12,
	types map[string]*TypeInfo,
	module string,
	imports map[string]string,
) bool {
	info := types[errorType]
	if info == nil || info.Kind != TypeEnum || len(info.EnumCases) < 2 {
		return false
	}
	if field, named := expr.(*frontend.FieldAccessExpr); named {
		return throwingOwnedErrorPayloadFreeThrowV14(field, errorType, types, module, imports)
	}
	call, direct := expr.(*frontend.CallExpr)
	if !direct || call == nil {
		return false
	}
	name, variant, found, err := resolveEnumCaseConstructorCall(
		call, types, module, imports,
	)
	if err != nil || !found || name != errorType ||
		len(call.Args) != len(variant.PayloadTypes) ||
		variant.Ordinal == shape.variant.Ordinal || variant.Name == shape.variant.Name {
		return false
	}
	for index, arg := range call.Args {
		if !OwnedSliceBranchPlainReadV2(arg) ||
			!throwingOwnedErrorScalarPayloadV14(variant.PayloadTypes[index], types) {
			return false
		}
	}
	return true
}

// throwingOwnedErrorScalarPayloadV14 matches the lowering's scalar slot kinds.
func throwingOwnedErrorScalarPayloadV14(name string, types map[string]*TypeInfo) bool {
	info := types[name]
	if info == nil || info.SlotCount != 1 {
		return false
	}
	switch info.Kind {
	case TypeI32, TypeI64, TypeU8, TypeU16, TypeBool, TypeU32:
		return true
	default:
		return false
	}
}

// ThrowingOwnedErrorScalarCaseV14 reports whether caseName is a non-owning
// case of the multi-variant owned error enum errorType: not the owned case,
// and every payload a plain one-slot scalar. Such a case carries no
// allocation owner, so its throw path births and releases nothing.
func ThrowingOwnedErrorScalarCaseV14(
	errorType, caseName string, types map[string]*TypeInfo,
) bool {
	shape, supported := throwingOwnedErrorShapeForV12(errorType, types)
	info := types[errorType]
	if !supported || info == nil || info.Kind != TypeEnum || len(info.EnumCases) < 2 {
		return false
	}
	variant, found := info.CaseMap[caseName]
	if !found || variant.Name == shape.variant.Name ||
		variant.Ordinal == shape.variant.Ordinal {
		return false
	}
	for _, payload := range variant.PayloadTypes {
		if !throwingOwnedErrorScalarPayloadV14(payload, types) {
			return false
		}
	}
	return true
}

// throwingOwnedErrorPayloadFreeThrowV14 admits `throw E.case` for a
// payload-free non-owning case of the owned error enum. It reads the case
// without resolving it in place, so the staged world stays unannotated.
func throwingOwnedErrorPayloadFreeThrowV14(
	field *frontend.FieldAccessExpr,
	errorType string,
	types map[string]*TypeInfo,
	module string,
	imports map[string]string,
) bool {
	if field == nil || field.Field == "" {
		return false
	}
	base, named := field.Base.(*frontend.IdentExpr)
	if !named || base == nil || base.Name == "" {
		return false
	}
	ref := frontend.TypeRef{At: base.At, Kind: frontend.TypeRefNamed, Name: base.Name}
	typeName, err := resolveTypeName(&ref, module, imports)
	info := types[errorType]
	if err != nil || typeName != errorType || info == nil {
		return false
	}
	variant, found := info.CaseMap[field.Field]
	return found && len(variant.PayloadTypes) == 0 &&
		(field.EnumType == "" || field.EnumType == errorType &&
			field.EnumOrdinal == variant.Ordinal) &&
		ThrowingOwnedErrorScalarCaseV14(errorType, field.Field, types)
}
