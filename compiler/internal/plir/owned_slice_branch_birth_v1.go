package plir

import (
	"fmt"

	"tetra_language/compiler/internal/frontend"
	"tetra_language/compiler/internal/semantics"
)

// Borrow argument storage uses the same birth as a named owned slice. Its
// owner stays in the caller and closes at the statement or propagated error.
func (b *builder) finishBorrowArgStatementV2(stmt frontend.Stmt) {
	if !b.fn.ExplicitMemoryRuntimeV2 || len(b.fn.BorrowArgTemporariesV2) == 0 || len(b.ops) == 0 {
		return
	}
	last := b.ops[len(b.ops)-1]
	edge := "borrow_arg_end"
	if _, terminal := stmt.(*frontend.ReturnStmt); terminal {
		edge = "return"
	}
	for _, fact := range b.fn.BorrowArgTemporariesV2 {
		if fact.Statement != stmt {
			continue
		}
		binding, live := b.releaseBindingForValue(fact.Name)
		if !live {
			b.setReleaseError("plir: borrow argument temporary has no statement owner")
			continue
		}
		b.borrowArgCleanupsV2 = append(b.borrowArgCleanupsV2, CleanupAction{
			Kind: cleanupKindOwnedValue, OwnerPath: fact.Name,
			Source:           edge + "@" + sourceString(stmt.Pos()),
			ReleaseBindingID: binding.ID, ReleaseDescriptorID: binding.DescriptorID,
			Block: b.current, AfterOp: last.ID,
		})
		b.retireLiveReleaseBinding(binding.ID)
	}
}

func (b *builder) appendBorrowArgTemporaryCleanupV2(actions []CleanupAction) []CleanupAction {
	for _, action := range b.borrowArgCleanupsV2 {
		action.Order = len(actions)
		actions = append(actions, action)
	}
	return actions
}

func (b *builder) walkBorrowArgTemporaryTryV2(tried *frontend.TryExpr, target string) bool {
	if !b.fn.ExplicitMemoryRuntimeV2 || b.frameIsReleaseQuarantinedV1() {
		return false
	}
	call, direct := tried.X.(*frontend.CallExpr)
	if !direct {
		return false
	}
	var temporary string
	for _, arg := range call.Args {
		if fact, found := b.fn.BorrowArgTemporariesV2[arg]; found && fact.Call == call {
			temporary = fact.Name
		}
	}
	if temporary == "" {
		return false
	}
	b.walkExpr(call, target)
	if b.releaseErr != nil {
		return true
	}
	parent := b.current
	errorBlock := b.newBlock("try_error", tried.At, false)
	success := b.newBlock("try_success", tried.At, false)
	b.addEdge(parent, errorBlock)
	b.addEdge(parent, success)
	b.current = errorBlock
	terminal := b.addOperation(Operation{
		Kind: OpThrow, Source: sourceString(tried.At), Inputs: []string{"$try_error"},
	})
	binding, live := b.releaseBindingForValue(temporary)
	if !live {
		b.setReleaseError("plir: throwing borrow call has no temporary owner")
	} else {
		b.borrowArgCleanupsV2 = append(b.borrowArgCleanupsV2, CleanupAction{
			Kind: cleanupKindOwnedValue, OwnerPath: temporary,
			Source:           "try_error@" + sourceString(tried.At),
			ReleaseBindingID: binding.ID, ReleaseDescriptorID: binding.DescriptorID,
			Block: errorBlock, AfterOp: terminal.ID,
		})
	}
	b.current = success
	return true
}

const OpCatchResult OperationKind = "catch_result"

// Borrow returns cannot transfer a frame's release binding. This check also
// covers aliases and aggregate paths, independently of checker admission.
func verifyBorrowReturnReleaseBindingsV2(fn Function) error {
	if fn.Summary == nil || fn.Summary.ReturnOwnership != "borrow" {
		return nil
	}
	for _, binding := range fn.ReleaseBindings {
		aliases := releaseDataflowReadAliasesV1(fn, map[string]bool{binding.ID: true})
		for _, op := range fn.Ops {
			if op.Kind != OpReturn {
				continue
			}
			for alias := range aliases {
				if releaseDataflowInputReadsV1(alias, op.Inputs) {
					return fmt.Errorf(
						"plir verifier: %s borrow-return terminal carries live release binding %q at %s",
						fn.Name, binding.ID, op.Source)
				}
			}
		}
	}
	return nil
}

func (b *builder) ownedSliceProducerCallV2(
	typeName string, call *frontend.CallExpr, throwing bool,
) bool {
	if b == nil || call == nil || !b.fn.ExplicitMemoryRuntimeV2 || b.fn.Async ||
		!plirOwnedAllocationSliceType(typeName) || !semantics.OwnedSliceBranchArmArgsPlainV2(call) {
		return false
	}
	if _, local := b.fn.Locals[call.Name]; local {
		return false
	}
	sig, found := b.funcSigForReleaseCall(call, call.Name)
	if !found || sig.Async || sig.Generic || !sig.ReleaseContractLocal ||
		(sig.ThrowsType != "") != throwing || sig.ReturnType != typeName ||
		sig.ReturnReleaseDescriptor == nil || sig.ReturnOwnership == "borrow" ||
		sig.ReleaseLifecycleUnsupported != "" {
		return false
	}
	for _, ownership := range sig.ParamOwnership {
		if ownership == "consume" || ownership == "inout" {
			return false
		}
	}
	return true
}

func (b *builder) ownedSliceArmBirthV2(typeName string, expr frontend.Expr) bool {
	if typeName == "str" {
		return semantics.OwnedStringMatchArmBirthV16(expr)
	}
	if !semantics.OwnedSliceBranchArmArgsPlainV2(expr) {
		return false
	}
	if tried, ok := expr.(*frontend.TryExpr); ok {
		call, direct := tried.X.(*frontend.CallExpr)
		return direct && b.ownedSliceProducerCallV2(typeName, call, true)
	}
	call, direct := expr.(*frontend.CallExpr)
	if !direct {
		return false
	}
	name := call.Name
	if resolved, aliased := semantics.ResolveBuiltinAlias(name); aliased {
		name = resolved
	}
	if ownedAllocationReleaseBuiltin(name) {
		return name != "core.string_copy"
	}
	return b.ownedSliceProducerCallV2(typeName, call, false)
}

func (b *builder) walkThrowingOwnedSliceTryV2(tried *frontend.TryExpr, target string) bool {
	if b == nil || tried == nil || !b.fn.CanonicalAggregateReleaseV1 ||
		!b.fn.ExplicitMemoryRuntimeV2 || b.frameIsReleaseQuarantinedV1() {
		return false
	}
	call, direct := tried.X.(*frontend.CallExpr)
	if !direct {
		return false
	}
	sig, found := b.funcSigForReleaseCall(call, call.Name)
	if !found || !b.ownedSliceProducerCallV2(sig.ReturnType, call, true) {
		return false
	}
	b.walkExpr(call, target)
	if b.releaseErr != nil {
		return true
	}
	last := b.ops[len(b.ops)-1]
	if last.Kind != OpCall || last.CallDispatch != CallDispatchDirect || last.CallNoUnwind ||
		last.CallTarget == "" || last.Block != b.current {
		b.setReleaseError("plir: owned-slice try lacks a direct throwing call")
		return true
	}
	callBlock := b.current
	errorBlock := b.newBlock("try_error", tried.At, false)
	success := b.newBlock("try_success", tried.At, false)
	b.addEdge(callBlock, errorBlock)
	b.addEdge(callBlock, success)
	b.current = errorBlock
	b.addOperation(Operation{
		Kind: OpThrow, Source: sourceString(tried.At), Inputs: []string{"$try_error"},
	})
	b.current = success
	return true
}

func (b *builder) walkOwnedSliceBranchLetV1(stmt *frontend.LetStmt) bool {
	if b == nil || stmt == nil || !b.fn.CanonicalAggregateReleaseV1 ||
		!b.fn.ExplicitMemoryRuntimeV2 || b.frameIsReleaseQuarantinedV1() {
		return false
	}
	typeName := b.typeNameForValuePath(stmt.Name)
	if !ownedBranchLetTypeV16(typeName, stmt.Value) {
		return false
	}
	if _, live := b.releaseBindingForValue(stmt.Name); live {
		return false
	}
	switch value := stmt.Value.(type) {
	case *frontend.MatchExpr:
		if len(value.Cases) == 0 || !b.matchExpressionIsClosedV1(value) {
			return false
		}
		for _, arm := range value.Cases {
			if !semantics.OwnedSliceBranchPlainReadV2(arm.Guard) ||
				!b.ownedSliceArmBirthV2(typeName, arm.Value) {
				return false
			}
		}
		b.walkOwnedSliceMatchBirthV2(value, stmt.Name)
		return true
	case *frontend.CatchExpr:
		call, direct := value.Call.(*frontend.CallExpr)
		if !direct || len(value.Cases) == 0 || !b.catchExpressionIsClosedV1(value) ||
			!b.ownedSliceProducerCallV2(typeName, call, true) {
			return false
		}
		for _, arm := range value.Cases {
			if !semantics.OwnedSliceBranchPlainReadV2(arm.Guard) ||
				!b.ownedSliceArmBirthV2(typeName, arm.Value) {
				return false
			}
		}
		b.walkOwnedSliceCatchBirthV2(value, stmt.Name)
		return true
	}
	return false
}

func (b *builder) walkOwnedSliceMatchBirthV2(expr *frontend.MatchExpr, target string) {
	b.walkExpr(expr.Value, expr.ScrutineeLocal)
	join := b.newBlock("match_join", expr.At, false)
	proof := b.snapshotLocalProofState()
	entry := b.snapshotReleaseBindingsV1()
	var proofs []localProofState
	var reaching []releaseBindingsAtBranchV1
	test := b.current
	for index := range expr.Cases {
		arm := &expr.Cases[index]
		b.current = test
		b.restoreLocalProofState(proof)
		b.restoreReleaseBindingsV1(entry)
		b.walkExpr(arm.Guard, "")
		if index+1 < len(expr.Cases) {
			b.addOperation(Operation{
				Kind: OpGuard, Source: sourceString(arm.At), Inputs: []string{exprPath(expr.Value)},
			})
		}
		body := b.newBlock("match_case", arm.At, false)
		b.addEdge(b.current, body)
		if index+1 < len(expr.Cases) {
			test = b.newBlock("match_test", expr.Cases[index+1].At, false)
			b.addEdge(b.current, test)
		}
		b.current = body
		if !b.walkOwnedStringMatchArmV16(arm.Value, target) {
			b.walkExpr(arm.Value, target)
		}
		b.addEdge(b.current, join)
		proofs = append(proofs, b.snapshotLocalProofState())
		reaching = append(reaching, b.snapshotReleaseBindingsV1())
	}
	b.current = join
	b.mergeLocalProofStatesV1(proofs, proof)
	b.mergeReleaseBindingsV1(entry, reaching)
}

func (b *builder) walkOwnedSliceCatchBirthV2(expr *frontend.CatchExpr, target string) {
	call := expr.Call.(*frontend.CallExpr)
	b.walkExpr(call, "")
	if b.releaseErr != nil {
		return
	}
	index := len(b.ops) - 1
	if index < 0 || b.ops[index].Kind != OpCall || b.ops[index].CallDispatch != CallDispatchDirect ||
		b.ops[index].CallNoUnwind || len(b.ops[index].ReleaseUses) != 0 ||
		len(b.ops[index].Outputs) != 0 {
		b.setReleaseError("plir: owned-slice catch lacks an unowned direct throwing call")
		return
	}
	result := b.ensureCallResultValue(expr.ResultLocal, call.Name, call.At)
	b.ops[index].Outputs = []string{result}
	callBlock := b.current
	join := b.newBlock("catch_join", expr.At, false)
	proof := b.snapshotLocalProofState()
	entry := b.snapshotReleaseBindingsV1()
	success := b.newBlock("catch_success", expr.At, false)
	b.addEdge(callBlock, success)
	b.current = success
	index = len(b.ops)
	b.addOperation(Operation{
		Kind: OpCatchResult, Source: sourceString(call.At), Inputs: []string{result},
		Outputs: []string{b.ensureCallResultValue(target, call.Name, call.At)},
		Note:    "catch success adopts the call result",
	})
	b.attachCallReleaseLifecycle(index, call, target, call.Name)
	b.addEdge(success, join)
	proofs := []localProofState{b.snapshotLocalProofState()}
	reaching := []releaseBindingsAtBranchV1{b.snapshotReleaseBindingsV1()}
	test := b.newBlock("catch_test", expr.At, false)
	b.addEdge(callBlock, test)
	for index := range expr.Cases {
		arm := &expr.Cases[index]
		b.current = test
		b.restoreLocalProofState(proof)
		b.restoreReleaseBindingsV1(entry)
		b.walkExpr(arm.Guard, "")
		if index+1 < len(expr.Cases) {
			b.addOperation(Operation{
				Kind: OpGuard, Source: sourceString(arm.At), Inputs: []string{expr.ErrorLocal},
			})
		}
		body := b.newBlock("catch_case", arm.At, false)
		b.addEdge(b.current, body)
		if index+1 < len(expr.Cases) {
			test = b.newBlock("catch_test", expr.Cases[index+1].At, false)
			b.addEdge(b.current, test)
		}
		b.current = body
		b.walkExpr(arm.Value, target)
		b.addEdge(b.current, join)
		proofs = append(proofs, b.snapshotLocalProofState())
		reaching = append(reaching, b.snapshotReleaseBindingsV1())
	}
	b.current = join
	b.mergeLocalProofStatesV1(proofs, proof)
	b.mergeReleaseBindingsV1(entry, reaching)
}

func ownedSliceCatchResultCallV2(fn Function, op Operation) (Operation, error) {
	fail := func(reason string) (Operation, error) {
		return Operation{}, fmt.Errorf("plir verifier: %s catch_result %s %s", fn.Name, op.ID, reason)
	}
	if op.Kind != OpCatchResult || len(op.Inputs) != 1 || len(op.Outputs) != 1 ||
		len(op.ReleaseUses) != 1 || op.ReleaseUses[0].Role != ReleaseUseProduce ||
		op.CallTarget != "" || op.CallDispatch != "" || op.CallNoUnwind {
		return fail("lacks one exact result birth")
	}
	blocks := map[string]BasicBlock{}
	ops := map[string]Operation{}
	for _, block := range fn.Blocks {
		blocks[block.ID] = block
	}
	for _, item := range fn.Ops {
		ops[item.ID] = item
	}
	success := blocks[op.Block]
	if success.Kind != "catch_success" || len(success.Preds) != 1 || len(success.Succs) != 1 ||
		len(success.Ops) != 1 || success.Ops[0] != op.ID ||
		blocks[success.Succs[0]].Kind != "catch_join" {
		return fail("stands off the success edge")
	}
	parent := blocks[success.Preds[0]]
	if len(parent.Ops) == 0 || len(parent.Succs) != 2 || !containsString(parent.Succs, success.ID) {
		return fail("has no exact two-outcome call")
	}
	call := ops[parent.Ops[len(parent.Ops)-1]]
	if call.Kind != OpCall || call.CallDispatch != CallDispatchDirect || call.CallTarget == "" ||
		call.CallNoUnwind || call.Source != op.Source || call.Block != parent.ID ||
		len(call.ReleaseUses) != 0 || len(call.Outputs) != 1 || call.Outputs[0] != op.Inputs[0] {
		return fail("does not adopt exactly the call result")
	}
	other := parent.Succs[0]
	if other == success.ID {
		other = parent.Succs[1]
	}
	errorEdge := blocks[other]
	if errorEdge.Kind != "catch_test" || len(errorEdge.Preds) != 1 ||
		errorEdge.Preds[0] != parent.ID ||
		errorEdge.Source != success.Source {
		return fail("has no exact caught error edge")
	}
	return call, nil
}

// Lowering uses this only after the full program verifier authenticates the
// producer's release descriptor and the exact success-edge adoption.
func OwnedSliceCatchResultBirthV2(fn Function, op Operation) bool {
	_, err := ownedSliceCatchResultCallV2(fn, op)
	return err == nil
}

func verifyOwnedSliceCatchResultsV2(prog *Program, fn Function) error {
	for position := range fn.Ops {
		if fn.Ops[position].Kind != OpCatchResult {
			continue
		}
		op := fn.Ops[position]
		call, err := ownedSliceCatchResultCallV2(fn, op)
		if err != nil {
			return err
		}
		var summary *FunctionSummary
		for _, producer := range prog.Funcs {
			if producer.Name == call.CallTarget {
				summary = producer.Summary
			}
		}
		if summary == nil || summary.Async || summary.ThrowsType == "" ||
			summary.ReturnOwnership == "borrow" || summary.ReturnReleaseDescriptor == nil ||
			!ownedCatchResultTypeV12(summary.ReturnType) ||
			summary.ReleaseLifecycleUnsupported != "" ||
			summary.ReturnReleaseDescriptor.DescriptorID != op.ReleaseUses[0].DescriptorID {
			return fmt.Errorf("plir verifier: %s catch_result has no authenticated owned producer", fn.Name)
		}
		for _, ownership := range summary.ParamOwnership {
			if ownership == "consume" || ownership == "inout" {
				return fmt.Errorf(
					"plir verifier: %s catch_result producer consumes or writes an owner", fn.Name,
				)
			}
		}
	}
	return nil
}
