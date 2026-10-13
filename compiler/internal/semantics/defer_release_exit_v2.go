package semantics

import (
	"sort"
	"strings"

	"tetra_language/compiler/internal/frontend"
)

// This boundary only materializes already checked heap owners. The PLIR CFG
// still has to prove one terminal on every edge, including deferred consumes.
func (s *releaseDataflowBoundaryV1) deferredReleaseBodyV2(body []frontend.Stmt) bool {
	if s == nil || !s.explicitDeferredReleaseV2 || !s.canonicalAggregates || len(body) == 0 {
		return false
	}
	for _, stmt := range body {
		switch v := stmt.(type) {
		case *frontend.LetStmt:
			if !s.deferredCollectionLengthV9(v) {
				return false
			}
		case *frontend.DropStmt:
			path, ok := canonicalOwnershipAccessPath(v.Value)
			name := s.pathTypeV1(path, s.localTypes)
			leaves, supported := OwnedAllocationLeavesV1(name, s.types)
			if !ok || !supported || len(leaves) == 0 || !s.expression(v.Value) {
				return false
			}
		case *frontend.ExprStmt:
			call, ok := v.Expr.(*frontend.CallExpr)
			if !ok || !s.deferredScalarCallV2(call) {
				return false
			}
		case *frontend.PrintStmt:
			if releaseQuarantineExprContainsControlFlow(v.Value) || !s.expression(v.Value) {
				return false
			}
		default:
			return false
		}
	}
	return true
}

func (s *releaseDataflowBoundaryV1) deferredScalarCallV2(call *frontend.CallExpr) bool {
	if call == nil || s.locals[call.Name] {
		return false
	}
	name, err := resolveCheckedCallName(call.Name, s.funcs, s.module, s.imports, call.At)
	sig, found := s.funcs[name]
	if err != nil || !found || sig.Async || sig.ThrowsType != "" ||
		!deferredCallScalarResultV2(sig.ReturnType) ||
		len(call.Args) != len(sig.ParamTypes) {
		return false
	}
	for index, arg := range call.Args {
		if semanticStringAt(sig.ParamOwnership, index) == "inout" {
			return false
		}
		if semanticStringAt(sig.ParamOwnership, index) == "consume" {
			path, ok := canonicalOwnershipAccessPath(arg)
			if !ok || !ownedAllocationSliceType(sig.ParamTypes[index]) ||
				s.pathTypeV1(path, s.localTypes) != sig.ParamTypes[index] {
				return false
			}
		} else if releaseQuarantineExprContainsControlFlow(arg) {
			return false
		}
	}
	return s.expression(call)
}

func deferredCallScalarResultV2(name string) bool {
	switch name {
	case "", "void", "bool", "i8", "i16", "i32", "i64", "u8", "u16", "u32", "u64", "f32", "f64":
		return true
	default:
		return false
	}
}

// Closed conditional defers retain their separately authenticated V1 bridge.
func CheckedDeferredReleaseReplayV2(fn CheckedFunc) bool {
	return fn.ExplicitMemoryRuntimeV2 && fn.CanonicalAggregateReleaseV1 &&
		fn.Decl != nil && !fn.Async && !conditionalDeferredOwnedSliceSyntaxV1(fn.Decl.Body)
}

func CheckedDeferredReleaseBodyV2(
	fn CheckedFunc, body []frontend.Stmt, funcs map[string]FuncSig, types map[string]*TypeInfo,
) bool {
	if !CheckedDeferredReleaseReplayV2(fn) {
		return false
	}
	scan := releaseDataflowBoundaryV1{
		canonicalAggregates: true, explicitDeferredReleaseV2: true,
		funcs: funcs, types: types, module: fn.Module, imports: fn.Imports,
		locals: map[string]bool{}, localTypes: map[string]string{},
	}
	for name, local := range fn.Locals {
		scan.locals[name], scan.localTypes[name] = true, local.TypeName
	}
	return scan.deferredReleaseBodyV2(body)
}

// A deferred consume reserves its source just as a deferred drop does. Expand
// whole-aggregate drops to the checker-owned leaves without changing the AST.
func deferredReleaseFinalizersV2(
	body []frontend.Stmt, prior []deferredResourceFinalizer, funcs map[string]FuncSig,
	module string, imports map[string]string, state *regionState,
) []deferredResourceFinalizer {
	if state == nil || !state.explicitMemoryRuntimeV2 {
		return prior
	}
	out := append([]deferredResourceFinalizer(nil), prior...)
	for _, stmt := range body {
		switch v := stmt.(type) {
		case *frontend.DropStmt:
			path, ok := canonicalOwnershipAccessPath(v.Value)
			if !ok {
				continue
			}
			var leaves []string
			for leaf, owned := range state.ownedAllocationSlices {
				if owned && strings.HasPrefix(leaf, path+".") {
					leaves = append(leaves, leaf)
				}
			}
			sort.Strings(leaves)
			for _, leaf := range leaves {
				out = append(out, deferredResourceFinalizer{ownerPath: leaf, pos: v.At})
			}
		case *frontend.ExprStmt:
			call, ok := v.Expr.(*frontend.CallExpr)
			if !ok {
				continue
			}
			name, err := resolveCheckedCallName(call.Name, funcs, module, imports, call.At)
			if err != nil {
				continue
			}
			for index, arg := range call.Args {
				if semanticStringAt(funcs[name].ParamOwnership, index) != "consume" {
					continue
				}
				if path, ok := canonicalOwnershipAccessPath(arg); ok {
					out = append(out, deferredResourceFinalizer{ownerPath: path, pos: call.At})
				}
			}
		}
	}
	return out
}
