package semantics

import (
	"fmt"
	"sort"

	"tetra_language/compiler/internal/frontend"
	"tetra_language/compiler/internal/semantics/model"
)

type BorrowArgTemporaryV2 = model.BorrowArgTemporaryV2

type borrowArgContextV2 struct {
	call *frontend.CallExpr
	stmt frontend.Stmt
}

type borrowArgFactsV2 struct {
	contexts map[frontend.Expr]borrowArgContextV2
	owners   map[frontend.Expr]BorrowArgTemporaryV2
}

func newBorrowArgFactsV2(fn *frontend.FuncDecl, explicit bool) *borrowArgFactsV2 {
	if !explicit {
		return nil
	}
	facts := &borrowArgFactsV2{
		contexts: map[frontend.Expr]borrowArgContextV2{},
		owners:   map[frontend.Expr]BorrowArgTemporaryV2{},
	}
	var visit func([]frontend.Stmt)
	visit = func(body []frontend.Stmt) {
		for _, stmt := range body {
			var value frontend.Expr
			switch v := stmt.(type) {
			case *frontend.LetStmt:
				value = v.Value
			case *frontend.AssignStmt:
				if _, local := v.Target.(*frontend.IdentExpr); local && v.CompoundValue == nil {
					value = v.Value
				}
			case *frontend.ReturnStmt:
				value = v.Value
			case *frontend.ExprStmt:
				value = v.Expr
			case *frontend.IfStmt:
				visit(v.Then)
				visit(v.Else)
			case *frontend.WhileStmt:
				visit(v.Body)
			case *frontend.ForRangeStmt:
				visit(v.Body)
			case *frontend.MatchStmt:
				for _, arm := range v.Cases {
					visit(arm.Body)
				}
			}
			if tried, ok := value.(*frontend.TryExpr); ok {
				value = tried.X
			}
			if call, ok := value.(*frontend.CallExpr); ok {
				for _, arg := range call.Args {
					facts.contexts[arg] = borrowArgContextV2{call: call, stmt: stmt}
				}
			}
		}
	}
	visit(fn.Body)
	return facts
}

// The first successor admits one fresh slice argument in a scalar statement.
// Other argument evaluation is read-only. No borrowed result can escape it.
func recordBorrowArgTemporaryV2(
	call *frontend.CallExpr, index int, arg frontend.Expr, argType, ownership string,
	sig FuncSig, funcs map[string]FuncSig, types map[string]*TypeInfo,
	module string, imports map[string]string, state *regionState,
) error {
	if handled, err := recordBorrowStringTemporaryV8(call, index, arg, argType, ownership,
		sig, funcs, types, module, imports, state); handled {
		return err
	}
	if ownership != "borrow" || state == nil || !state.explicitMemoryRuntimeV2 ||
		!ownedAllocationSliceType(argType) ||
		firstOwnedAllocationSliceRvalue(arg, funcs, module, imports, state) == nil {
		return nil
	}
	refuse := func(reason string) error {
		return ownershipDiagnosticf(arg.Pos(), "owned borrow argument temporary %s", reason)
	}
	if state.async {
		return refuse("requires a synchronous caller frame; async remains unsupported")
	}
	if state.borrowArgFactsV2 == nil {
		return refuse("requires a direct scalar statement")
	}
	context, placed := state.borrowArgFactsV2.contexts[arg]
	if !placed || context.call != call {
		return refuse("requires a direct scalar statement")
	}
	if !borrowArgScalarCalleeV2(sig, types) ||
		!borrowArgProducerV2(arg, argType, funcs, types, module, imports) {
		return refuse("requires a checked fresh slice producer and a scalar borrow callee")
	}
	for other, value := range call.Args {
		if other != index && !OwnedSliceBranchPlainReadV2(value) {
			return refuse("requires one owner and read-only sibling arguments")
		}
	}
	if previous, found := state.borrowArgFactsV2.owners[arg]; found {
		if previous.Call != call || previous.ArgIndex != index {
			return refuse("has inconsistent argument placement")
		}
		return nil
	}
	name := fmt.Sprintf("$borrow_arg_v2_%d_%d_%d", arg.Pos().Line, arg.Pos().Col, index)
	state.borrowArgFactsV2.owners[arg] = BorrowArgTemporaryV2{
		Name: name, TypeName: argType, Call: call, ArgIndex: index, Statement: context.stmt,
	}
	return nil
}

func borrowArgScalarCalleeV2(sig FuncSig, types map[string]*TypeInfo) bool {
	if !sig.ReleaseContractLocal || sig.Async || sig.Generic ||
		sig.ReleaseLifecycleUnsupported != "" || sig.ReturnOwnership == "borrow" ||
		semanticTypeNeedsReleaseLifecycleV1(sig.ReturnType, types) ||
		typeMayContainRegion(sig.ReturnType, types) || typeMayContainPtr(sig.ReturnType, types) ||
		semanticTypeNeedsReleaseLifecycleV1(sig.ThrowsType, types) {
		return false
	}
	for _, ownership := range sig.ParamOwnership {
		if ownership == "consume" || ownership == "inout" {
			return false
		}
	}
	return true
}

func borrowArgProducerV2(expr frontend.Expr, typeName string, funcs map[string]FuncSig,
	types map[string]*TypeInfo, module string, imports map[string]string,
) bool {
	if !ownedAllocationSliceType(typeName) {
		return false
	}
	throwing := false
	if tried, ok := expr.(*frontend.TryExpr); ok {
		expr, throwing = tried.X, true
	}
	call, direct := expr.(*frontend.CallExpr)
	if !direct || !OwnedSliceBranchArmArgsPlainV2(call) {
		return false
	}
	name, err := resolveCheckedCallName(call.Name, funcs, module, imports, call.At)
	sig, found := funcs[name]
	if err != nil || !found || sig.Async || sig.Generic || !sig.ReleaseContractLocal ||
		sig.ReleaseLifecycleUnsupported != "" || sig.ReturnType != typeName ||
		sig.ReturnOwnership == "borrow" || sig.ReturnReleaseDescriptor == nil ||
		(sig.ThrowsType != "") != throwing || semanticTypeNeedsReleaseLifecycleV1(sig.ThrowsType, types) {
		return false
	}
	for _, ownership := range sig.ParamOwnership {
		if ownership == "consume" || ownership == "inout" {
			return false
		}
	}
	return true
}

func (s *releaseDataflowBoundaryV1) borrowArgCallExpressionV2(expr frontend.Expr) (bool, bool) {
	if s == nil || !s.explicitDeferredReleaseV2 {
		return false, false
	}
	throwing := false
	if tried, ok := expr.(*frontend.TryExpr); ok {
		expr, throwing = tried.X, true
	}
	call, direct := expr.(*frontend.CallExpr)
	if !direct || s.locals[call.Name] {
		return false, false
	}
	name, err := resolveCheckedCallName(call.Name, s.funcs, s.module, s.imports, call.At)
	sig, found := s.funcs[name]
	if err != nil || !found {
		return false, false
	}
	owner := -1
	for index, arg := range call.Args {
		if semanticStringAt(sig.ParamOwnership, index) == "borrow" &&
			borrowArgProducerOrStringV8(arg, semanticStringAt(sig.ParamTypes, index),
				s.funcs, s.types, s.module, s.imports) {
			if owner >= 0 {
				return true, false
			}
			owner = index
		}
	}
	if owner < 0 {
		return false, false
	}
	if !borrowArgScalarCalleeV2(sig, s.types) || (sig.ThrowsType != "") != throwing {
		return true, false
	}
	for index, arg := range call.Args {
		if index != owner && !borrowArgSiblingReadV8(
			arg, semanticStringAt(sig.ParamTypes, owner), s.types,
		) {
			return true, false
		}
	}
	return true, true
}

func registeredBorrowArgTemporaryV2(expr frontend.Expr, state *regionState) bool {
	if state == nil || !state.explicitMemoryRuntimeV2 || state.borrowArgFactsV2 == nil {
		return false
	}
	_, found := state.borrowArgFactsV2.owners[expr]
	return found
}

func materializeBorrowArgTemporaryLocalsV2(facts map[frontend.Expr]BorrowArgTemporaryV2,
	locals map[string]LocalInfo, next *int, types map[string]*TypeInfo,
) {
	ordered := make([]BorrowArgTemporaryV2, 0, len(facts))
	for _, fact := range facts {
		ordered = append(ordered, fact)
	}
	sort.Slice(ordered, func(i, j int) bool { return ordered[i].Name < ordered[j].Name })
	for _, fact := range ordered {
		info := types[fact.TypeName]
		if info == nil {
			continue
		}
		locals[fact.Name] = LocalInfo{Base: *next, SlotCount: info.SlotCount, TypeName: fact.TypeName}
		*next += info.SlotCount
	}
}

// Reuse the neutral argument-storage staging pass on a private function copy.
// Call ownership is unchanged: a borrow temporary has no consume action.
func BorrowArgTemporaryStorageV2(fn CheckedFunc) CheckedFunc {
	if !fn.ExplicitMemoryRuntimeV2 || len(fn.BorrowArgTemporariesV2) == 0 {
		return fn
	}
	storage := make(map[frontend.Expr]ConsumeArgTemporaryV2,
		len(fn.ConsumeArgTemporariesV2)+len(fn.BorrowArgTemporariesV2))
	for arg, fact := range fn.ConsumeArgTemporariesV2 {
		storage[arg] = fact
	}
	for arg, fact := range fn.BorrowArgTemporariesV2 {
		storage[arg] = ConsumeArgTemporaryV2{
			Name: fact.Name, TypeName: fact.TypeName, Call: fact.Call, ArgIndex: fact.ArgIndex,
		}
	}
	fn.ConsumeArgTemporariesV2 = storage
	return fn
}

func BorrowArgStatementCleanupV2(
	program *CheckedProgram, function string, stmt frontend.Stmt,
) bool {
	if program == nil {
		return false
	}
	// Lowering asks this once per statement, so the functions are read in
	// place: a checked function is a large record to copy for a name test.
	for i := range program.Funcs {
		fn := &program.Funcs[i]
		if fn.Name != function || !fn.ExplicitMemoryRuntimeV2 {
			continue
		}
		for _, fact := range fn.BorrowArgTemporariesV2 {
			if fact.Statement == stmt {
				_, terminal := stmt.(*frontend.ReturnStmt)
				return !terminal
			}
		}
	}
	return false
}
