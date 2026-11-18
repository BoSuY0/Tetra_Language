package plir

import (
	"fmt"
	"strings"

	"tetra_language/compiler/internal/frontend"
	"tetra_language/compiler/internal/releasecontract"
	"tetra_language/compiler/internal/semantics"
)

const OpHeapStructCatchResultV4 OperationKind = "heap_struct_catch_result_v4"

// Each predecessor creates its own birth in the same checked result field.
// Only the success predecessor adopts the throwing call's result. The join
// retains their common storage, without making an error edge own that result.
func (b *builder) walkThrowingHeapStructCatchLetV4(stmt *frontend.LetStmt) bool {
	if b.walkThrowingOwnedStringCatchLetV12(stmt) {
		return true
	}
	if b == nil || stmt == nil || !b.fn.ExplicitMemoryRuntimeV2 ||
		!b.fn.CanonicalAggregateReleaseV1 || b.frameIsReleaseQuarantinedV1() {
		return false
	}
	expr, direct := stmt.Value.(*frontend.CatchExpr)
	if !direct || expr == nil || b.typeNameForValuePath(stmt.Name) != expr.ResultType {
		return false
	}
	sig, leaf, supported := semantics.ThrowingHeapStructCatchV4(
		expr, b.funcs, b.types, b.fn.Module, b.fn.Imports)
	if !supported {
		return false
	}
	call := expr.Call.(*frontend.CallExpr)
	b.walkExpr(call, "")
	if b.releaseErr != nil {
		return true
	}
	index := len(b.ops) - 1
	if index < 0 || b.ops[index].Kind != OpCall || b.ops[index].CallNoUnwind ||
		b.ops[index].CallDispatch != CallDispatchDirect || len(b.ops[index].Outputs) != 0 ||
		len(b.ops[index].ReleaseUses) != 0 {
		b.setReleaseError("plir: heap struct catch lacks an unowned direct throwing call")
		return true
	}
	callResult := b.ensureCallResultValue(expr.ResultLocal+"$call", call.Name, call.At)
	root := b.ensureCallResultValue(expr.ResultLocal, call.Name, call.At)
	b.ops[index].Outputs = []string{callResult}
	parent := b.current
	join := b.newBlock("catch_join", expr.At, false)
	proof := b.snapshotLocalProofState()
	entry := b.snapshotReleaseBindingsV1()
	success := b.newBlock("catch_success", expr.At, false)
	b.addEdge(parent, success)
	b.current = success
	index = len(b.ops)
	b.addOperation(Operation{
		Kind: OpHeapStructCatchResultV4, Source: sourceString(call.At),
		Inputs: []string{callResult}, Outputs: []string{root},
		Note: "exact heap struct result adoption on success",
	})
	b.attachCallReleaseLifecycle(index, call, expr.ResultLocal, call.Name)
	if b.releaseErr != nil || len(b.ops[index].ReleaseUses) != 1 ||
		b.ops[index].ReleaseUses[0].Role != ReleaseUseProduce {
		b.setReleaseError("plir: heap struct catch lacks one exact result leaf birth")
		return true
	}
	use := b.ops[index].ReleaseUses[0]
	if b.releaseDescriptorLeafIDV1(sig.ReturnReleaseDescriptor.DescriptorID, leaf.Path) !=
		use.DescriptorID {
		b.setReleaseError("plir: heap struct catch leaf descriptor mismatch")
		return true
	}
	// Cleanup is registered by the declared local. Both predecessor births
	// still name the synthetic catch field, so dataflow groups their storage.
	b.appendReleaseBirth(stmt.Name+"."+leaf.Path, use.BindingID)
	b.addEdge(success, join)
	proofs := []localProofState{b.snapshotLocalProofState()}
	reaching := []releaseBindingsAtBranchV1{b.snapshotReleaseBindingsV1()}
	test := b.newBlock("catch_test", expr.At, false)
	b.addEdge(parent, test)
	for index := range expr.Cases {
		arm := &expr.Cases[index]
		b.current = test
		b.restoreLocalProofState(proof)
		b.restoreReleaseBindingsV1(entry)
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
		b.walkExpr(arm.Value, expr.ResultLocal)
		b.addEdge(b.current, join)
		proofs = append(proofs, b.snapshotLocalProofState())
		reaching = append(reaching, b.snapshotReleaseBindingsV1())
	}
	b.current = join
	b.mergeLocalProofStatesV1(proofs, proof)
	b.mergeReleaseBindingsV1(entry, reaching)
	b.bindAggregatePathAliasesV1(stmt.Name, expr.ResultLocal)
	return true
}

func heapStructCatchResultCallV4(fn Function, op Operation) (Operation, error) {
	var absent Operation
	fail := func(reason string) (Operation, error) {
		return absent, fmt.Errorf("plir verifier: %s heap struct catch %s %s", fn.Name, op.ID, reason)
	}
	if op.Kind != OpHeapStructCatchResultV4 || len(op.Inputs) != 1 || len(op.Outputs) != 2 ||
		op.Inputs[0] == op.Outputs[0] || len(op.ReleaseUses) != 1 ||
		op.ReleaseUses[0].Role != ReleaseUseProduce || op.CallTarget != "" ||
		op.CallDispatch != "" || op.CallNoUnwind {
		return fail("lacks one exact result leaf birth")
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
		errorEdge.Preds[0] != parent.ID || errorEdge.Source != success.Source {
		return fail("has no exact caught error edge")
	}
	_, root, named := strings.Cut(op.Outputs[0], ":")
	_, field, fieldNamed := strings.Cut(op.Outputs[1], ":")
	if !named || !fieldNamed || root == "" || !strings.HasPrefix(field, root+".") {
		return fail("has no exact field output")
	}
	return call, nil
}

func HeapStructCatchResultBirthV4(fn Function, op Operation) bool {
	_, err := heapStructCatchResultCallV4(fn, op)
	return err == nil
}

// A declared local aliases the one catch result field. Keep the cleanup's
// owner path canonical instead of granting an alias exemption in verify.go.
func (p *cleanupPlanBuilder) heapStructCatchCleanupOwnerV4(item cleanupPlanItem) cleanupPlanItem {
	if p == nil || p.builder == nil || !p.builder.fn.ExplicitMemoryRuntimeV2 {
		return item
	}
	b := p.builder
	binding := b.releaseBindingByID[item.releaseBindingID]
	for _, op := range b.ops {
		if op.Kind != OpHeapStructCatchResultV4 || len(op.ReleaseUses) != 1 {
			continue
		}
		birth := b.releaseBindingByID[op.ReleaseUses[0].BindingID]
		if birth.ValueID != binding.ValueID || birth.DescriptorID != binding.DescriptorID {
			continue
		}
		view := b.values[valueID(ValueView, item.ownerPath)]
		if view.Kind == ValueView && view.Lifetime.Owner == binding.ValueID &&
			view.Provenance.Root == binding.ValueID {
			_, item.ownerPath, _ = strings.Cut(binding.ValueID, ":")
		}
	}
	return item
}

// descriptors indexes prog.ReleaseDescriptorPool by ID; the release contract
// verifier builds it once per program and shares it.
func verifyHeapStructCatchResultsV4(
	prog *Program,
	fn Function,
	descriptors map[string]releasecontract.ReleaseDescriptorV1,
) error {
	for position := range fn.Ops {
		if fn.Ops[position].Kind != OpHeapStructCatchResultV4 {
			continue
		}
		op := fn.Ops[position]
		call, err := heapStructCatchResultCallV4(fn, op)
		if err != nil {
			return err
		}
		var summary *FunctionSummary
		for _, producer := range prog.Funcs {
			if producer.Name == call.CallTarget {
				summary = producer.Summary
			}
		}
		if summary == nil || summary.SemanticContract == nil || summary.Async || summary.Generic ||
			summary.ThrowsType == "" || summary.ThrowReleaseDescriptor != nil ||
			summary.ReturnOwnership == "borrow" || summary.ReturnReleaseDescriptor == nil ||
			summary.ReleaseLifecycleUnsupported != "" {
			return fmt.Errorf("plir verifier: %s heap struct catch has no owned producer", fn.Name)
		}
		for _, ownership := range summary.ParamOwnership {
			if ownership == "consume" || ownership == "inout" {
				return fmt.Errorf("plir verifier: %s heap struct catch has an owner input", fn.Name)
			}
		}
		root := descriptors[summary.ReturnReleaseDescriptor.DescriptorID]
		_, rootPath, _ := strings.Cut(op.Outputs[0], ":")
		_, fieldPath, _ := strings.Cut(op.Outputs[1], ":")
		path := strings.TrimPrefix(fieldPath, rootPath+".")
		id := ""
		for _, child := range root.Children {
			if child.Path == path {
				id = child.DescriptorID
			}
		}
		leaf := descriptors[id]
		if root.Layout.Kind != releasecontract.ReleaseLayoutStruct || len(root.Guards) != 0 ||
			len(root.Children) != 1 || id == "" || id != op.ReleaseUses[0].DescriptorID ||
			leaf.Action.Kind != releasecontract.ReleaseActionAllocation || len(leaf.Children) != 0 ||
			len(leaf.Guards) != 0 || !leaf.EarlyReleaseSafe {
			return fmt.Errorf("plir verifier: %s heap struct catch lacks exact leaf descriptor", fn.Name)
		}
	}
	return nil
}
