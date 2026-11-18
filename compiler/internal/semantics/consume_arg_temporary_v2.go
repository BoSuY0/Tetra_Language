package semantics

import (
	"fmt"
	"sort"
	"strings"

	"tetra_language/compiler/internal/frontend"
	"tetra_language/compiler/internal/releasecontract"
	"tetra_language/compiler/internal/semantics/model"
)

type ConsumeArgTemporaryV2 = model.ConsumeArgTemporaryV2

// An owned result can retain a consumed parameter's provenance. That origin
// does not select a borrowed return ABI after every return has proved ownership.
func checkedOwnedConsumeReturnContractV2(sig FuncSig, state *regionState) FuncSig {
	if state == nil || !state.explicitMemoryRuntimeV2 || sig.ReturnOwnership == "borrow" ||
		!ownedAllocationSliceType(sig.ReturnType) || !state.ownedSliceReturnSet ||
		!state.ownedSliceReturn {
		return sig
	}
	for _, index := range state.returnRegionSummary {
		if semanticStringAt(sig.ParamOwnership, index) == "consume" {
			sig.ReturnOwnership = "owned"
			return sig
		}
	}
	return sig
}

// Keep the ordinary local checks, including the function-type ABI refusal.
// Only a checked, releasable owner gets temporary storage on explicit V2.
func consumeArgumentNameV2(
	arg frontend.Expr, typeName, callee, phrase string, dynamic bool,
	funcs map[string]FuncSig, types map[string]*TypeInfo,
	module string, imports map[string]string, state *regionState,
	call *frontend.CallExpr, index int,
) (string, error) {
	if _, local := canonicalOwnershipAccessPath(arg); local || state == nil ||
		!state.explicitMemoryRuntimeV2 {
		return consumeLocalArgumentName(arg, callee, false, phrase)
	}
	refusal := func(reason string) (string, error) {
		return "", ownershipDiagnosticf(arg.Pos(),
			"consume argument temporary for '%s' %s", callee, reason)
	}
	if dynamic {
		return refusal("requires an authenticated direct function release ABI")
	}
	if typeName == "str" && !consumeStringTemporaryV15(arg, funcs, module, imports, state) {
		return refusal("cannot be an owned String; bind it to a local String first")
	}
	if typeName != "str" && !consumeTemporaryReleaseTypeV2(typeName, types, map[string]bool{}) {
		return refusal("has an unsupported release field kind")
	}
	sig, found := funcs[callee]
	if !found || sig.Async || !sig.ReleaseContractLocal {
		return refusal("requires a directly checked consume function")
	}
	if typeName != "str" &&
		!consumeTemporaryOwnedExprV2(arg, typeName, funcs, types, module, imports, state) {
		return refusal("requires a direct owned result or an owned aggregate literal")
	}
	if state.consumeArgTemporariesV2 == nil {
		state.consumeArgTemporariesV2 = map[frontend.Expr]model.ConsumeArgTemporaryV2{}
	}
	name := fmt.Sprintf("$consume_arg_v2_%d_%d_%d", arg.Pos().Line, arg.Pos().Col, index)
	if existing, ok := state.consumeArgTemporariesV2[arg]; ok {
		name = existing.Name
	}
	// Rechecking a loop evaluates a new owner generation. Clear only the
	// synthetic storage's old state; never revive a source moved into a literal.
	for path := range state.consumedVars {
		if path == name || strings.HasPrefix(path, name+".") {
			delete(state.consumedVars, path)
		}
	}
	for path := range state.maybeConsumedVars {
		if path == name || strings.HasPrefix(path, name+".") {
			delete(state.maybeConsumedVars, path)
		}
	}
	bindOwnedAllocationSliceFromExpr(
		name, typeName, typeName, arg, funcs, types, module, imports, state)
	if err := bindResourceTreeFromExpr(
		name, typeName, arg, funcs, types, module, imports, state); err != nil {
		return "", err
	}
	state.consumeArgTemporariesV2[arg] = model.ConsumeArgTemporaryV2{
		Name: name, TypeName: typeName, Call: call, ArgIndex: index,
	}
	return name, nil
}

func validateConsumeArgTemporaryContractsV2(checked *CheckedProgram) error {
	if err := refineInstantiatedOwnedReturnContractsV12(checked); err != nil {
		return err
	}
	refineThrowingClosureFrameCallersV12(checked)
	for _, fn := range checked.Funcs {
		for expr, fact := range fn.ConsumeArgTemporariesV2 {
			if !fn.ExplicitMemoryRuntimeV2 || fact.Call == nil ||
				fact.ArgIndex < 0 || fact.ArgIndex >= len(fact.Call.Args) ||
				fact.Call.Args[fact.ArgIndex] != expr {
				return ownershipDiagnosticf(expr.Pos(), "invalid consume argument temporary fact")
			}
			sig, found := checked.FuncSigs[fact.Call.Name]
			concrete := fact.ArgIndex < len(sig.ParamReleaseDescriptors) &&
				sig.ParamReleaseDescriptors[fact.ArgIndex] != nil
			if concrete {
				ref := sig.ParamReleaseDescriptors[fact.ArgIndex]
				concrete = ref.Kind == releasecontract.DescriptorRefConcrete
			}
			if !found || !sig.ReleaseContractLocal || sig.Async ||
				sig.ReleaseLifecycleUnsupported != "" ||
				semanticStringAt(sig.ParamOwnership, fact.ArgIndex) != "consume" ||
				semanticStringAt(sig.ParamTypes, fact.ArgIndex) != fact.TypeName ||
				!concrete {
				return ownershipDiagnosticf(expr.Pos(),
					"consume argument temporary requires a checked consume release descriptor")
			}
			if checked.FuncSigs[fn.Name].ReleaseLifecycleUnsupported != "" {
				return ownershipDiagnosticf(expr.Pos(),
					"consume argument temporary requires a materialized caller release lifecycle")
			}
		}
	}
	return nil
}

func validateConsumeArgTemporaryOwnersV2(call *frontend.CallExpr,
	names, typeNames []string, types map[string]*TypeInfo, state *regionState,
) error {
	if state == nil || !state.explicitMemoryRuntimeV2 {
		return nil
	}
	for index, arg := range call.Args {
		fact, temporary := state.consumeArgTemporariesV2[arg]
		if !temporary || fact.Call != call || fact.ArgIndex != index {
			continue
		}
		if err := state.checkNoConsumedDescendants(fact.Name, arg.Pos()); err != nil {
			return err
		}
		leaves, supported := OwnedReleaseGuardedLeavesV2(fact.TypeName, types)
		if !supported {
			return ownershipDiagnosticf(arg.Pos(),
				"consume argument temporary lacks release leaves")
		}
		for other, name := range names {
			if other == index || name == "" {
				continue
			}
			otherLeaves, _ := OwnedReleaseGuardedLeavesV2(typeNames[other], types)
			for _, leaf := range leaves {
				left := joinResourcePath(fact.Name, leaf.ResourcePath)
				for _, otherLeaf := range otherLeaves {
					right := joinResourcePath(name, otherLeaf.ResourcePath)
					if state.resourcePathsAlias(left, right) {
						return ownershipDiagnosticf(call.Args[other].Pos(),
							"consume argument temporary aliases another consumed argument")
					}
				}
			}
		}
	}
	return nil
}

func (s *releaseDataflowBoundaryV1) consumeArgCallSyntaxV2(call *frontend.CallExpr) bool {
	if s == nil || !s.explicitDeferredReleaseV2 || call == nil || s.locals[call.Name] {
		return false
	}
	name, err := resolveCheckedCallName(call.Name, s.funcs, s.module, s.imports, call.At)
	if err != nil {
		return false
	}
	sig := s.funcs[name]
	for index, arg := range call.Args {
		if semanticStringAt(sig.ParamOwnership, index) != "consume" {
			continue
		}
		if _, local := canonicalOwnershipAccessPath(arg); !local {
			return consumeTemporaryReleaseTypeV2(
				semanticStringAt(sig.ParamTypes, index), s.types, map[string]bool{})
		}
	}
	return false
}

func (s *releaseDataflowBoundaryV1) consumeArgCallArgumentsV2(call *frontend.CallExpr) bool {
	if s.consumeArgCallSyntaxV2(call) {
		s.consumeArgEvaluationDepthV2++
		defer func() { s.consumeArgEvaluationDepthV2-- }()
	}
	for _, arg := range call.Args {
		if !s.expression(arg) {
			return false
		}
	}
	return true
}

func (s *releaseDataflowBoundaryV1) consumeArgTryExpressionV2(expr frontend.Expr) (bool, bool) {
	tried, ok := expr.(*frontend.TryExpr)
	if !ok || !s.explicitDeferredReleaseV2 {
		return false, false
	}
	call, direct := tried.X.(*frontend.CallExpr)
	if !direct || s.consumeArgEvaluationDepthV2 == 0 && !s.consumeArgCallSyntaxV2(call) {
		return false, false
	}
	name, err := resolveCheckedCallName(call.Name, s.funcs, s.module, s.imports, call.At)
	sig, found := s.funcs[name]
	if err != nil || !found || s.locals[call.Name] || sig.Async || !sig.ReleaseContractLocal ||
		sig.ThrowsType == "" || semanticTypeNeedsReleaseLifecycleV1(sig.ThrowsType, s.types) {
		return true, false
	}
	for index, ownership := range sig.ParamOwnership {
		if ownership == "inout" {
			return true, false
		}
		if ownership == "consume" {
			if index >= len(call.Args) {
				return true, false
			}
			if _, local := canonicalOwnershipAccessPath(call.Args[index]); local {
				return true, false
			}
		}
	}
	return true, s.expression(call)
}

func (s *releaseDataflowBoundaryV1) consumeArgTemporaryStatementV2(
	stmt frontend.Stmt,
) (bool, bool) {
	value, ok := stmt.(*frontend.LetStmt)
	if !ok {
		return false, false
	}
	name, err := resolveTypeName(&value.Type, s.module, s.imports)
	if err != nil || !ownedAllocationSliceType(name) {
		return false, false
	}
	handled, supported := s.consumeArgTryExpressionV2(value.Value)
	if handled && supported {
		s.locals[value.Name] = true
		s.localTypes[value.Name] = name
		s.owners[value.Name] = true
	}
	return handled, supported
}

func consumeTemporaryReleaseTypeV2(
	name string, types map[string]*TypeInfo, active map[string]bool,
) bool {
	if ownedAllocationSliceType(name) || name == "island" {
		return true
	}
	info := types[name]
	if info == nil || active[name] || name == "str" || isMemoryRawReleaseType(name) {
		return false
	}
	active[name] = true
	defer delete(active, name)
	switch info.Kind {
	case TypeStruct:
		for _, field := range info.Fields {
			if field.FunctionTypeValue ||
				!consumeTemporaryReleaseTypeV2(field.TypeName, types, active) {
				return false
			}
		}
	case TypeEnum:
		for _, variant := range info.EnumCases {
			for index, payload := range variant.PayloadTypes {
				function := index < len(variant.PayloadFunctionTypes) &&
					variant.PayloadFunctionTypes[index]
				if function ||
					!consumeTemporaryReleaseTypeV2(payload, types, active) {
					return false
				}
			}
		}
	case TypeOptional:
		return consumeTemporaryReleaseTypeV2(info.ElemType, types, active)
	default:
		return !semanticTypeNeedsReleaseLifecycleV1(name, types) &&
			!typeMayContainRegion(name, types) && !typeMayContainPtr(name, types)
	}
	return true
}

func consumeTemporaryOwnedExprV2(expr frontend.Expr, typeName string,
	funcs map[string]FuncSig, types map[string]*TypeInfo, module string,
	imports map[string]string, state *regionState,
) bool {
	if tried, ok := expr.(*frontend.TryExpr); ok {
		call, direct := tried.X.(*frontend.CallExpr)
		if !direct {
			return false
		}
		name, err := resolveCheckedCallName(call.Name, funcs, module, imports, call.At)
		if err != nil || semanticTypeNeedsReleaseLifecycleV1(funcs[name].ThrowsType, types) {
			return false
		}
		return consumeTemporaryOwnedExprV2(call, typeName, funcs, types, module, imports, state)
	}
	if literal, ok := expr.(*frontend.StructLitExpr); ok {
		if releaseQuarantineExprContainsControlFlow(literal) {
			return false
		}
		info := types[typeName]
		if info == nil || info.Kind != TypeStruct {
			return false
		}
		owned := false
		for _, field := range literal.Fields {
			name := info.FieldMap[field.Name].TypeName
			if semanticTypeNeedsReleaseLifecycleV1(name, types) {
				if !consumeTemporaryLeafExprV2(
					field.Value, name, funcs, types, module, imports, state) {
					return false
				}
				owned = true
			}
		}
		return owned
	}
	call, direct := expr.(*frontend.CallExpr)
	if !direct {
		return false
	}
	enumType, variant, found, enumErr := resolveEnumCaseConstructorCall(
		call, types, module, imports)
	if enumErr == nil && found && enumType == typeName {
		if releaseQuarantineExprContainsControlFlow(call) {
			return false
		}
		owned := false
		for index, name := range variant.PayloadTypes {
			if semanticTypeNeedsReleaseLifecycleV1(name, types) {
				if index >= len(call.Args) || !consumeTemporaryLeafExprV2(
					call.Args[index], name, funcs, types, module, imports, state) {
					return false
				}
				owned = true
			}
		}
		return owned
	}
	if ownedAllocationSliceType(typeName) &&
		ownedAllocationSliceExprHasAuthority(call, funcs, module, imports, state) {
		return true
	}
	name, err := resolveCheckedCallName(call.Name, funcs, module, imports, call.At)
	if err != nil {
		return false
	}
	if name == "core.island_new" && typeName == "island" {
		return true
	}
	sig, found := funcs[name]
	return found && !sig.Async && !sig.Generic && sig.ReleaseContractLocal &&
		sig.ReturnType == typeName && semanticNormalizeOwnership(sig.ReturnOwnership) != "borrow" &&
		(sig.ReturnReleaseDescriptor != nil || typeName == "island")
}

func consumeTemporaryLeafExprV2(expr frontend.Expr, name string,
	funcs map[string]FuncSig, types map[string]*TypeInfo, module string,
	imports map[string]string, state *regionState,
) bool {
	if ownedAllocationSliceType(name) {
		return ownedAllocationSliceExprHasAuthority(expr, funcs, module, imports, state)
	}
	if name == "island" {
		if path, local := resourcePathForExpr(expr); local {
			source := resourceSourceForPath(path, state)
			ownership, _, parameter := state.resourceParamOwnershipForPath(source.name)
			return source.known && !source.ambiguous && !source.unknown &&
				(!parameter || ownership == "consume")
		}
	}
	return consumeTemporaryOwnedExprV2(expr, name, funcs, types, module, imports, state)
}

func materializeConsumeArgTemporaryLocalsV2(
	facts map[frontend.Expr]model.ConsumeArgTemporaryV2,
	locals map[string]LocalInfo, next *int, types map[string]*TypeInfo,
) {
	ordered := make([]model.ConsumeArgTemporaryV2, 0, len(facts))
	for _, fact := range facts {
		ordered = append(ordered, fact)
	}
	sort.Slice(ordered, func(i, j int) bool { return ordered[i].Name < ordered[j].Name })
	for _, fact := range ordered {
		info := types[fact.TypeName]
		if info == nil {
			continue
		}
		locals[fact.Name] = LocalInfo{
			Base: *next, SlotCount: info.SlotCount, TypeName: fact.TypeName,
		}
		*next += info.SlotCount
	}
}
