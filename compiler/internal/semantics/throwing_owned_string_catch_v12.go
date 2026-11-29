package semantics

import (
	"fmt"
	"strings"

	"tetra_language/compiler/internal/frontend"
)

const throwingOwnedStringCatchPrefixV12 = "$throwing_string_catch_v12_"

func throwingOwnedStringCatchMarkerV12(name string) bool {
	return strings.HasPrefix(name, throwingOwnedStringCatchPrefixV12)
}

// ownedStringCatch turns the catch result local into the compiler-owned
// anchor. The normal catch CFG then gives exactly one String birth to that
// anchor on the success edge or on one exhaustive error arm.
func (s *throwingHeapSumStageV12) ownedStringCatch(
	expr *frontend.CatchExpr,
) (frontend.Expr, bool, error) {
	if expr == nil || len(expr.Cases) == 0 ||
		!CatchExpressionIsClosedV1(expr, s.types, s.module, s.imports) {
		return expr, false, nil
	}
	call, direct := expr.Call.(*frontend.CallExpr)
	if !direct || call == nil || !ownedStringArgumentsReadV8(call) {
		return expr, false, nil
	}
	tried := &frontend.TryExpr{At: call.At, X: call}
	if !s.declaredOwnedProducer(tried, "str") {
		return expr, false, nil
	}
	for _, arm := range expr.Cases {
		call, direct := arm.Value.(*frontend.CallExpr)
		if arm.Guard != nil || !direct || call == nil ||
			!throwingOwnedStringCatchBirthSyntaxV12(call) ||
			!ownedStringArgumentsReadV8(call) {
			return nil, false, throwingHeapSumErrorV12(arm.At,
				"String catch arms require direct fresh String births with read-only arguments")
		}
	}
	s.sequence++
	clone := *expr
	clone.Cases = append([]frontend.CatchExprCase(nil), expr.Cases...)
	clone.ResultLocal = fmt.Sprintf(
		"%s%d_%d_%d", throwingOwnedStringCatchPrefixV12,
		expr.At.Line, expr.At.Col, s.sequence,
	)
	return &clone, true, nil
}

func throwingOwnedStringCatchBirthSyntaxV12(call *frontend.CallExpr) bool {
	if call == nil {
		return false
	}
	if canonicalOwnedStringBirthV1(call.Name) {
		return true
	}
	return call.Name == "__method.copy" && len(call.Args) == 1
}

func throwingOwnedStringCatchArmSyntaxV12(expr frontend.Expr) bool {
	call, direct := expr.(*frontend.CallExpr)
	return direct && throwingOwnedStringCatchBirthSyntaxV12(call) &&
		ownedStringArgumentsReadV8(call)
}

// ThrowingOwnedStringCatchV12 authenticates the marker against the completed
// producer contract and every branch birth. A source program cannot spell the
// marker because '$' is not an identifier character.
func ThrowingOwnedStringCatchV12(
	expr *frontend.CatchExpr,
	funcs map[string]FuncSig,
	types map[string]*TypeInfo,
	module string,
	imports map[string]string,
) (FuncSig, bool) {
	var absent FuncSig
	if expr == nil || !throwingOwnedStringCatchMarkerV12(expr.ResultLocal) ||
		expr.ResultType != "str" || len(expr.Cases) == 0 ||
		!CatchExpressionIsClosedV1(expr, types, module, imports) {
		return absent, false
	}
	call, direct := expr.Call.(*frontend.CallExpr)
	if !direct || call == nil || !ownedStringArgumentsReadV8(call) {
		return absent, false
	}
	name, err := resolveCheckedCallName(call.Name, funcs, module, imports, call.At)
	sig, found := funcs[name]
	if err != nil || !found || sig.ReturnType != "str" ||
		sig.ThrowsType == "" || sig.ThrowsType != expr.ErrorType ||
		sig.ReturnReleaseDescriptor == nil ||
		!heapCatchProducerSignatureV4(sig, types, true) ||
		!canonicalNestedThrowingResultDescriptorV2(
			sig.ReturnType, sig.ReturnReleaseDescriptor, types,
		) {
		return absent, false
	}
	for _, arm := range expr.Cases {
		if arm.Guard != nil || !throwingOwnedStringCatchArmSyntaxV12(arm.Value) ||
			!borrowStringProducerV8(
				arm.Value, "str", funcs, types, module, imports,
			) {
			return absent, false
		}
	}
	return sig, true
}

func (s *releaseDataflowBoundaryV1) throwingOwnedStringCatchStatementV12(
	stmt frontend.Stmt,
) bool {
	decl, direct := stmt.(*frontend.LetStmt)
	if !direct || !s.explicitDeferredReleaseV2 {
		return false
	}
	typeName, err := resolveTypeName(&decl.Type, s.module, s.imports)
	expr, catch := decl.Value.(*frontend.CatchExpr)
	if err != nil || typeName != "str" || !catch {
		return false
	}
	if _, proved := ThrowingOwnedStringCatchV12(
		expr, s.funcs, s.types, s.module, s.imports,
	); !proved {
		return false
	}
	s.locals[decl.Name] = true
	s.localTypes[decl.Name] = typeName
	s.owners[decl.Name] = true
	return true
}

func bindThrowingOwnedStringCatchV12(
	target string,
	typeName string,
	valueType string,
	expr frontend.Expr,
	funcs map[string]FuncSig,
	types map[string]*TypeInfo,
	module string,
	imports map[string]string,
	state *regionState,
) bool {
	catch, direct := expr.(*frontend.CatchExpr)
	if state == nil || !state.explicitMemoryRuntimeV2 || target == "" ||
		typeName != "str" || valueType != "str" || !direct {
		return false
	}
	if _, proved := ThrowingOwnedStringCatchV12(
		catch, funcs, types, module, imports,
	); !proved {
		return false
	}
	clearOwnedAllocationSliceFieldsV1(target, state)
	delete(state.ownedAllocationSlices, catch.ResultLocal)
	state.ownedAllocationSlices[target] = true
	return true
}
