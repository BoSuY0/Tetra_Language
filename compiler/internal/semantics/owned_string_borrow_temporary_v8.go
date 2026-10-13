package semantics

import (
	"fmt"

	"tetra_language/compiler/internal/frontend"
)

func ownedStringPlainReadV8(expr frontend.Expr) bool {
	if _, literal := expr.(*frontend.StringLitExpr); literal {
		return true // Image bytes have no birth, effect, or release authority.
	}
	return OwnedSliceBranchPlainReadV2(expr)
}

func ownedStringArgumentsReadV8(call *frontend.CallExpr) bool {
	for _, arg := range call.Args {
		if !ownedStringPlainReadV8(arg) {
			return false
		}
	}
	return true
}

func borrowStringProducerV8(
	expr frontend.Expr, name string, funcs map[string]FuncSig, types map[string]*TypeInfo,
	module string, imports map[string]string,
) bool {
	if !ownedStringLeafV7(name, types) {
		return false
	}
	throwing := false
	if tried, ok := expr.(*frontend.TryExpr); ok {
		expr, throwing = tried.X, true
	}
	call, direct := expr.(*frontend.CallExpr)
	if !direct || !ownedStringArgumentsReadV8(call) {
		return false
	}
	if canonicalOwnedStringBirthV1(call.Name) {
		return !throwing
	}
	resolved, err := resolveCheckedCallName(call.Name, funcs, module, imports, call.At)
	sig, found := funcs[resolved]
	if err != nil || !found || sig.ReturnType != "str" || sig.ReturnOwnership == "borrow" ||
		sig.ReturnReleaseDescriptor == nil || sig.Async || sig.Generic || !sig.ReleaseContractLocal ||
		sig.ReleaseLifecycleUnsupported != "" || (sig.ThrowsType != "") != throwing ||
		semanticTypeNeedsReleaseLifecycleV1(sig.ThrowsType, types) {
		return false
	}
	for _, mode := range sig.ParamOwnership {
		if mode == "consume" || mode == "inout" {
			return false
		}
	}
	return true
}

func borrowArgProducerOrStringV8(
	expr frontend.Expr, name string, funcs map[string]FuncSig, types map[string]*TypeInfo,
	module string, imports map[string]string,
) bool {
	return borrowArgProducerV2(expr, name, funcs, types, module, imports) ||
		borrowStringProducerV8(expr, name, funcs, types, module, imports)
}

func borrowArgSiblingReadV8(expr frontend.Expr, ownerType string, types map[string]*TypeInfo) bool {
	if ownedStringLeafV7(ownerType, types) {
		return ownedStringPlainReadV8(expr)
	}
	return OwnedSliceBranchPlainReadV2(expr)
}

func recordBorrowStringTemporaryV8(
	call *frontend.CallExpr, index int, arg frontend.Expr, name, mode string,
	sig FuncSig, funcs map[string]FuncSig, types map[string]*TypeInfo,
	module string, imports map[string]string, state *regionState,
) (bool, error) {
	if state == nil || !state.explicitMemoryRuntimeV2 || mode != "borrow" || name != "str" ||
		!canonicalOwnedStringRvalueV1(arg, funcs, module, imports, state) {
		return false, nil
	}
	refuse := func(reason string) (bool, error) {
		return true, ownershipDiagnosticf(arg.Pos(), "owned String borrow temporary %s", reason)
	}
	if state.async || state.borrowArgFactsV2 == nil {
		return refuse("requires a synchronous direct scalar statement")
	}
	context, placed := state.borrowArgFactsV2.contexts[arg]
	if !placed || context.call != call {
		return refuse("requires a direct scalar statement")
	}
	if !borrowArgScalarCalleeV2(sig, types) {
		return refuse("requires a scalar borrow callee")
	}
	if !borrowStringProducerV8(arg, name, funcs, types, module, imports) {
		return refuse("requires a checked fresh String producer")
	}
	for other, value := range call.Args {
		if other != index && !ownedStringPlainReadV8(value) {
			return refuse("requires one owner and read-only sibling arguments")
		}
	}
	if previous, found := state.borrowArgFactsV2.owners[arg]; found {
		if previous.Call != call || previous.ArgIndex != index {
			return refuse("has inconsistent argument placement")
		}
		return true, nil
	}
	state.borrowArgFactsV2.owners[arg] = BorrowArgTemporaryV2{
		Name:     fmt.Sprintf("$borrow_arg_v2_%d_%d_%d", arg.Pos().Line, arg.Pos().Col, index),
		TypeName: name, Call: call, ArgIndex: index, Statement: context.stmt,
	}
	return true, nil
}

func ownedStringBorrowCallV8(expr frontend.Expr, state *regionState) bool {
	if state == nil || !state.explicitMemoryRuntimeV2 || state.borrowArgFactsV2 == nil {
		return false
	}
	if tried, ok := expr.(*frontend.TryExpr); ok {
		expr = tried.X
	}
	call, direct := expr.(*frontend.CallExpr)
	if !direct {
		return false
	}
	for _, arg := range call.Args {
		if fact, found := state.borrowArgFactsV2.owners[arg]; found && fact.Call == call &&
			fact.TypeName == "str" {
			return true
		}
	}
	return false
}
