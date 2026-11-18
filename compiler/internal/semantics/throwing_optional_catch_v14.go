package semantics

import "tetra_language/compiler/internal/frontend"

// throwingOptionalCatchLetV14 returns the one top-level binding of an
// explicit-v2 frame that catches a direct call returning an owned optional
// and maps every payload-free error case to `none`:
//
//	let value: []u8? = catch make(flag):
//	case Failure.stopped:
//	    none
//
// The error edge births nothing, and the success edge binds the callee's
// optional result unchanged, so the binding owns exactly what the call
// returned on the success edge and holds the empty case on the error edge.
func throwingOptionalCatchLetV14(
	fn *frontend.FuncDecl,
	funcs map[string]FuncSig,
	types map[string]*TypeInfo,
	module string,
	imports map[string]string,
) (int, *frontend.CatchExpr, bool) {
	if fn == nil || len(fn.TypeParams) != 0 {
		return 0, nil, false
	}
	found, at := (*frontend.CatchExpr)(nil), -1
	for index, stmt := range fn.Body {
		let, binding := stmt.(*frontend.LetStmt)
		if !binding || let == nil {
			continue
		}
		expr, caught := let.Value.(*frontend.CatchExpr)
		if !caught || expr == nil {
			continue
		}
		typeName, err := resolveTypeName(&let.Type, module, imports)
		if found != nil || err != nil || typeName != expr.ResultType ||
			!unprovedLegacyOptionalOwnerCatchV12(expr, funcs, types, module, imports) {
			return 0, nil, false
		}
		found, at = expr, index
	}
	return at, found, found != nil
}

// throwingOptionalCatchTransferV14 proves the canonical release dataflow of
// a frame whose only catch is the optional `none` binding above. The proof
// reads the frame with that binding taking the call's result directly: the
// two have the same owner set, because the error edge contributes only the
// empty case, whose guarded leaf the release never reads. Every other
// statement, a nested catch included, must pass the ordinary dataflow scan
// unchanged; that scan refuses a nested optional catch binding.
func throwingOptionalCatchTransferV14(
	fn *frontend.FuncDecl,
	sig FuncSig,
	funcs map[string]FuncSig,
	types map[string]*TypeInfo,
	module string,
	imports map[string]string,
) bool {
	if fn == nil || sig.Async || sig.Generic || sig.ThrowsType != "" {
		return false
	}
	index, expr, found := throwingOptionalCatchLetV14(fn, funcs, types, module, imports)
	if !found {
		return false
	}
	let := *fn.Body[index].(*frontend.LetStmt)
	let.Value = expr.Call
	body := append([]frontend.Stmt{}, fn.Body...)
	body[index] = &let
	view := *fn
	view.Body = body
	return functionCanUseReleaseDataflowV1(
		&view, sig, funcs, types, module, imports, true, true,
	)
}

// ThrowingOptionalCatchTransferV14 is the checked-frame form for PLIR and
// lowering: it holds only for explicit-v2 canonical frames.
func ThrowingOptionalCatchTransferV14(
	fn CheckedFunc, funcs map[string]FuncSig, types map[string]*TypeInfo,
) (*frontend.CatchExpr, bool) {
	if !fn.ExplicitMemoryRuntimeV2 || !fn.CanonicalAggregateReleaseV1 ||
		!throwingOptionalCatchTransferV14(
			fn.Decl, funcs[fn.Name], funcs, types, fn.Module, fn.Imports,
		) {
		return nil, false
	}
	_, expr, found := throwingOptionalCatchLetV14(
		fn.Decl, funcs, types, fn.Module, fn.Imports,
	)
	return expr, found
}
