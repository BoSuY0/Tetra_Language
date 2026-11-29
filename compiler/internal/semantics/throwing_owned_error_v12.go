package semantics

import (
	"strings"

	"tetra_language/compiler/internal/frontend"
	"tetra_language/compiler/internal/releasecontract"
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
