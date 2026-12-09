package plir

import (
	"fmt"
	"reflect"
	"tetra_language/compiler/frontend/syntax"
	"tetra_language/compiler/ir/releasecontract"
	"tetra_language/compiler/sema/semantics"
)

func (w *conditionalDeferredSourceWalkV1) callExitInput(
	group conditionalDeferredCleanupGroupV1,
	terminal Operation,
	call *frontend.CallExpr,
	written string,
) string {
	name := "$return"
	if terminal.Kind == OpThrow {
		name = "$throw"
	}
	resolved := call.Name
	if builtin, found := semantics.ResolveBuiltinAlias(resolved); found {
		resolved = builtin
	}
	sourceBuilder := &builder{fn: w.checked, funcs: w.funcs}
	sig, _ := sourceBuilder.funcSigForReleaseCall(call, resolved)
	ref := sig.ReturnReleaseDescriptor
	if ref != nil {
		if ref.Kind != releasecontract.DescriptorRefConcrete || ref.DescriptorID == "" {
			w.fail("owned exit result has no concrete checked descriptor")
			return written
		}
		var result ReleaseBindingV1
		for _, producer := range w.fn.Ops {
			if producer.Source != sourceString(call.At) ||
				!conditionalDeferredBlockDominatesV1(w.blocks, producer.Block, group.root) {
				continue
			}
			for ordinal, output := range producer.Outputs {
				if !releaseOperationValueMatches(output, name) {
					continue
				}
				for _, binding := range w.fn.ReleaseBindings {
					if binding.FunctionID != w.fn.Name || binding.ValueID != output ||
						binding.DescriptorID != ref.DescriptorID ||
						binding.BirthID != fmt.Sprintf("%s:output:%d", producer.ID, ordinal) {
						continue
					}
					produced := 0
					for _, use := range producer.ReleaseUses {
						if use.Role == ReleaseUseProduce && use.BindingID == binding.ID &&
							use.DescriptorID == binding.DescriptorID {
							produced++
						}
					}
					if produced != 1 || result.ID != "" {
						w.fail("owned exit result has no exact checked producer/binding")
						return written
					}
					result = binding
				}
			}
		}
		if result.ID == "" {
			w.fail("owned exit result has no exact checked producer/binding")
			return written
		}
		transfers := 0
		for _, use := range terminal.ReleaseUses {
			if use.Role == ReleaseUseTransfer && use.BindingID == result.ID &&
				use.DescriptorID == result.DescriptorID {
				transfers++
			}
		}
		if transfers != 1 {
			w.fail("owned exit result has no exact checked transfer")
		}
		return result.ValueID
	}
	// The ordinary builder retains a nonempty written path for an unbound
	// result. Only its empty-path fallback uses local:$return/$throw.
	if written == "" {
		result := valueID(ValueLocal, name)
		producers := 0
		for _, producer := range w.fn.Ops {
			if producer.Source == sourceString(call.At) && containsString(producer.Outputs, result) &&
				conditionalDeferredBlockDominatesV1(w.blocks, producer.Block, group.root) {
				producers++
			}
		}
		if producers != 1 {
			w.fail("exit result has no exact checked producer")
		}
		return result
	}
	return written
}

func (w *conditionalDeferredSourceWalkV1) terminal(
	kind OperationKind,
	pos frontend.Position,
) Operation {
	var terminal Operation
	for _, op := range w.fn.Ops {
		if op.Kind != kind || op.Source != sourceString(pos) {
			continue
		}
		if terminal.ID != "" {
			w.fail("has an ambiguous checked terminal")
			return Operation{}
		}
		terminal = op
	}
	if terminal.ID == "" {
		w.fail("has no checked terminal")
	}
	return terminal
}

func (w *conditionalDeferredSourceWalkV1) block(
	body []frontend.Stmt, pos frontend.Position, point releaseCleanupPointV1,
	active []conditionalDeferredCheckedActionV1, loop *conditionalDeferredCheckedLoopV1,
) (releaseCleanupPointV1, bool) {
	start := len(active)
	active = append([]conditionalDeferredCheckedActionV1(nil), active...)
	stopped := false
	for _, stmt := range body {
		if w.err != nil || stopped {
			break
		}
		point, active, stopped = w.statement(stmt, point, active, loop)
	}
	if !stopped && w.err == nil {
		if len(body) != 0 {
			pos = body[0].Pos()
		}
		point = w.site("block", pos, point, active[start:], nil, "", "")
	}
	return point, stopped
}

func (w *conditionalDeferredSourceWalkV1) branches(
	kind string, pos frontend.Position, then, otherwise []frontend.Stmt,
	point releaseCleanupPointV1, active []conditionalDeferredCheckedActionV1,
	loop *conditionalDeferredCheckedLoopV1,
) (releaseCleanupPointV1, bool) {
	point = w.advance(point, pos)
	thenID := w.namedBlock(kind+"_then", pos)
	join := w.namedBlock(kind+"_join", pos)
	w.edge(point.block, thenID)
	thenEnd, thenStopped := w.block(then, pos, releaseCleanupPointV1{block: thenID}, active, loop)
	if !thenStopped {
		w.edge(thenEnd.block, join)
	}
	elseStopped := false
	hasElse := len(otherwise) != 0 || kind == "if" && w.ownsInoutRelease()
	if hasElse {
		elseID := w.namedBlock(kind+"_else", pos)
		w.edge(point.block, elseID)
		elseEnd, stopped := w.block(otherwise, pos, releaseCleanupPointV1{block: elseID}, active, loop)
		elseStopped = stopped
		if !stopped {
			w.edge(elseEnd.block, join)
		}
	} else {
		w.edge(point.block, join)
	}
	return releaseCleanupPointV1{block: join}, hasElse && thenStopped && elseStopped
}

func (w *conditionalDeferredSourceWalkV1) statement(
	stmt frontend.Stmt, point releaseCleanupPointV1, active []conditionalDeferredCheckedActionV1,
	loop *conditionalDeferredCheckedLoopV1,
) (releaseCleanupPointV1, []conditionalDeferredCheckedActionV1, bool) {
	switch value := stmt.(type) {
	case *frontend.DeferStmt:
		return point, w.register(value, active), false
	case *frontend.ReturnStmt:
		point = w.expression(value.Value, point, active)
		terminal := w.terminal(OpReturn, value.At)
		_, conditional := conditionalDeferredCheckedOrderV1(active)
		if !conditional && terminal.Block != point.block {
			w.fail("return is outside its checked scope/branch occurrence")
		}
		point = w.site("return", value.At, point, active, value.Value, terminal.ID, "")
		return point, active, true
	case *frontend.ThrowStmt:
		point = w.expression(value.Value, point, active)
		terminal := w.terminal(OpThrow, value.At)
		_, conditional := conditionalDeferredCheckedOrderV1(active)
		if !conditional && terminal.Block != point.block {
			w.fail("throw is outside its checked scope/branch occurrence")
		}
		point = w.site("throw", value.At, point, active, value.Value, terminal.ID, "")
		return point, active, true
	case *frontend.LetStmt:
		point = w.expression(value.Value, point, active)
	case *frontend.AssignStmt:
		point = w.expression(value.Value, point, active)
	case *frontend.ExprStmt:
		point = w.expression(value.Expr, point, active)
	case *frontend.PrintStmt:
		point = w.expression(value.Value, point, active)
	case *frontend.FreeStmt:
		point = w.expression(value.Value, point, active)
	case *frontend.DropStmt:
		point = w.expression(value.Value, point, active)
	case *frontend.IfStmt:
		point = w.expression(value.Cond, point, active)
		end, stopped := w.branches("if", value.At, value.Then, value.Else, point, active, loop)
		return end, active, stopped
	case *frontend.IfLetStmt:
		point = w.expression(value.Value, point, active)
		end, stopped := w.branches("if_let", value.At, value.Then, value.Else, point, active, loop)
		return end, active, stopped
	case *frontend.MatchStmt:
		point = w.expression(value.Value, point, active)
		join := w.namedBlock("match_join", value.At)
		closed := semantics.MatchStatementIsClosedV1(value, w.types, w.checked.Module, w.checked.Imports)
		allStopped := closed && len(value.Cases) != 0
		for index, arm := range value.Cases {
			if index != 0 {
				point = releaseCleanupPointV1{block: w.namedBlock("match_test", arm.At)}
			}
			point = w.expression(arm.Guard, point, active)
			body := w.namedBlock("match_case", arm.At)
			w.edge(point.block, body)
			end, stopped := w.block(arm.Body, arm.At, releaseCleanupPointV1{block: body}, active, loop)
			allStopped = allStopped && stopped
			if !stopped {
				w.edge(end.block, join)
			}
			if index+1 < len(value.Cases) {
				w.edge(point.block, w.namedBlock("match_test", value.Cases[index+1].At))
			} else if !closed && w.ownsInoutRelease() {
				fall := w.namedBlock("match_else", value.At)
				w.edge(point.block, fall)
				w.edge(fall, join)
			} else if !closed {
				w.edge(point.block, join)
			}
		}
		if len(value.Cases) == 0 {
			w.edge(point.block, join)
		}
		return releaseCleanupPointV1{block: join}, active, allStopped
	case *frontend.WhileStmt:
		header := w.namedBlock("while_header", value.At)
		body := w.namedBlock("while_body", value.At)
		after := w.namedBlock("while_after", value.At)
		w.edge(point.block, header)
		test := w.expression(value.Cond, releaseCleanupPointV1{block: header}, active)
		w.edge(test.block, body)
		w.edge(test.block, after)
		bodyEnd, stopped := w.block(value.Body, value.At, releaseCleanupPointV1{block: body}, active,
			&conditionalDeferredCheckedLoopV1{deferStart: len(active), header: header, after: after})
		if !stopped {
			w.edge(bodyEnd.block, header)
		}
		return releaseCleanupPointV1{block: after}, active, false
	case *frontend.ForRangeStmt:
		point = w.expression(value.Start, point, active)
		point = w.expression(value.End, point, active)
		point = w.expression(value.Iterable, point, active)
		header := w.namedBlock("for_header", value.At)
		body := w.namedBlock("for_body", value.At)
		after := w.namedBlock("for_after", value.At)
		w.edge(point.block, header)
		w.edge(header, body)
		w.edge(header, after)
		bodyEnd, stopped := w.block(value.Body, value.At, releaseCleanupPointV1{block: body}, active,
			&conditionalDeferredCheckedLoopV1{deferStart: len(active), header: header, after: after})
		if !stopped {
			w.edge(bodyEnd.block, header)
		}
		return releaseCleanupPointV1{block: after}, active, false
	case *frontend.BreakStmt:
		if loop != nil {
			end := w.site("break", value.At, point, active[loop.deferStart:], nil, "", loop.after)
			w.edge(end.block, loop.after)
			return end, active, true
		}
	case *frontend.ContinueStmt:
		if loop != nil {
			end := w.site("continue", value.At, point, active[loop.deferStart:], nil, "", loop.header)
			w.edge(end.block, loop.header)
			return end, active, true
		}
	case *frontend.UnsafeStmt:
		point = w.advance(point, value.At)
		end, stopped := w.block(value.Body, value.At, point, active, loop)
		return end, active, stopped
	case *frontend.IslandStmt:
		point = w.expression(value.Size, point, active)
		end, stopped := w.block(value.Body, value.At, point, active, loop)
		return end, active, stopped
	}
	return w.advance(point, stmt.Pos()), active, false
}

func (w *conditionalDeferredSourceWalkV1) expression(
	expression frontend.Expr, point releaseCleanupPointV1, active []conditionalDeferredCheckedActionV1,
) releaseCleanupPointV1 {
	if expression == nil || w.err != nil {
		return point
	}
	switch value := expression.(type) {
	case *frontend.CallExpr:
		for _, arg := range value.Args {
			point = w.expression(arg, point, active)
		}
	case *frontend.BinaryExpr:
		point = w.expression(value.Left, point, active)
		if value.Op == frontend.TokenAmpAmp || value.Op == frontend.TokenPipePipe {
			kind := "and"
			if value.Op == frontend.TokenPipePipe {
				kind = "or"
			}
			rhs := w.namedBlock(kind+"_rhs", value.At)
			join := w.namedBlock(kind+"_join", value.At)
			w.edge(point.block, rhs)
			w.edge(point.block, join)
			end := w.expression(value.Right, releaseCleanupPointV1{block: rhs}, active)
			w.edge(end.block, join)
			return releaseCleanupPointV1{block: join}
		}
		point = w.expression(value.Right, point, active)
	case *frontend.UnaryExpr:
		point = w.expression(value.X, point, active)
	case *frontend.TryExpr:
		point = w.expression(value.X, point, active)
		return w.tryOutcome(value, point, active)
	case *frontend.AwaitExpr:
		point = w.expression(value.X, point, active)
	case *frontend.IndexExpr:
		point = w.expression(value.Base, point, active)
		point = w.expression(value.Index, point, active)
	case *frontend.FieldAccessExpr:
		point = w.expression(value.Base, point, active)
	case *frontend.StructLitExpr:
		for _, field := range value.Fields {
			point = w.expression(field.Value, point, active)
		}
	case *frontend.MatchExpr:
		// Each arm can end at a nested expression join. Mirror the
		// canonical builder's real endpoints and its checked closedness.
		point = w.expression(value.Value, point, active)
		join := w.namedBlock("match_join", value.At)
		closed := semantics.MatchExpressionIsClosedV1(value, w.types, w.checked.Module, w.checked.Imports)
		for index, arm := range value.Cases {
			if index != 0 {
				point = releaseCleanupPointV1{block: w.namedBlock("match_test", arm.At)}
			}
			point = w.expression(arm.Guard, point, active)
			body := w.namedBlock("match_case", arm.At)
			w.edge(point.block, body)
			if index+1 < len(value.Cases) {
				w.edge(point.block, w.namedBlock("match_test", value.Cases[index+1].At))
			} else if !closed {
				w.edge(point.block, join)
			}
			end := w.expression(arm.Value, releaseCleanupPointV1{block: body}, active)
			w.edge(end.block, join)
		}
		if len(value.Cases) == 0 {
			w.edge(point.block, join)
		}
		return releaseCleanupPointV1{block: join}
	case *frontend.CatchExpr:
		point = w.expression(value.Call, point, active)
		join := w.namedBlock("catch_join", value.At)
		closed := semantics.CatchExpressionIsClosedV1(value, w.types, w.checked.Module, w.checked.Imports)
		// A returning callee reaches the join without entering an error arm.
		// The error path still begins at the first genuine catch test.
		w.edge(point.block, join)
		test := w.namedBlock("catch_test", value.At)
		w.edge(point.block, test)
		point = releaseCleanupPointV1{block: test}
		for index, arm := range value.Cases {
			if index != 0 {
				point = releaseCleanupPointV1{block: w.namedBlock("catch_test", arm.At)}
			}
			point = w.expression(arm.Guard, point, active)
			body := w.namedBlock("catch_case", arm.At)
			w.edge(point.block, body)
			if index+1 < len(value.Cases) {
				w.edge(point.block, w.namedBlock("catch_test", value.Cases[index+1].At))
			} else if !closed {
				w.edge(point.block, join)
			}
			end := w.expression(arm.Value, releaseCleanupPointV1{block: body}, active)
			w.edge(end.block, join)
		}
		if len(value.Cases) == 0 {
			w.edge(point.block, join)
		}
		return releaseCleanupPointV1{block: join}
	}
	return w.advance(point, expression.Pos())
}

// The actual checked TryExpr selects a fresh replay occurrence. Candidate
// block presence, source labels and self-declared call summaries grant no
// authority. Authenticate the complete direct call and both original edges.
func (w *conditionalDeferredSourceWalkV1) tryOutcome(
	expression *frontend.TryExpr, point releaseCleanupPointV1,
	active []conditionalDeferredCheckedActionV1,
) releaseCleanupPointV1 {
	if w.err != nil {
		return point
	}
	source := sourceString(expression.At)
	var expectedError BasicBlock
	for _, block := range w.reference.Blocks {
		if block.Kind == "try_error" && block.Source == source {
			if expectedError.ID != "" {
				w.fail("has an ambiguous checked try occurrence")
				return point
			}
			expectedError = block
		}
	}
	if expectedError.ID == "" {
		// Preserve the existing raw/unsupported lane. It cannot manufacture
		// aggregate outcome blocks or an authenticated conditional exit.
		for _, block := range w.fn.Blocks {
			if (block.Kind == "try_error" || block.Kind == "try_success") && block.Source == source {
				w.fail("has no genuine checked try occurrence")
				return point
			}
		}
		w.site("try_error", expression.At, point, active, nil, "", "")
		return point
	}
	call, direct := expression.X.(*frontend.CallExpr)
	if !direct || call == nil || len(expectedError.Preds) != 1 || w.tryOccurrences[source] {
		w.fail("has no unique direct checked try occurrence")
		return point
	}
	sourceBuilder := &builder{fn: w.checked, funcs: w.funcs}
	sig, found := sourceBuilder.funcSigForReleaseCall(call, call.Name)
	if !found || sig.ThrowsType == "" {
		w.fail("has no genuine checked throwing signature")
		return point
	}
	var expectedParent BasicBlock
	for _, block := range w.reference.Blocks {
		if block.ID == expectedError.Preds[0] {
			expectedParent = block
		}
	}
	if len(expectedParent.Ops) == 0 {
		w.fail("has no genuine checked try call")
		return point
	}
	var expectedCall Operation
	for _, op := range w.reference.Ops {
		if op.ID == expectedParent.Ops[len(expectedParent.Ops)-1] {
			expectedCall = op
		}
	}
	if expectedCall.Kind != OpCall || expectedCall.Source != sourceString(call.At) ||
		expectedCall.CallDispatch != CallDispatchDirect || expectedCall.CallNoUnwind ||
		expectedCall.CallTarget == "" ||
		point.block != expectedCall.Block ||
		point.after != expectedCall.ID ||
		!reflect.DeepEqual(w.ops[expectedCall.ID], expectedCall) {
		w.fail("try call does not match its genuine checked occurrence/signature")
		return point
	}
	// Replay includes finalized result descriptors, leaves, births and value
	// lifetimes. Keep those identities; error labels cannot move a birth.
	for _, use := range expectedCall.ReleaseUses {
		if use.Role != ReleaseUseProduce {
			continue
		}
		var expected, actual []ReleaseBindingV1
		for _, binding := range w.reference.ReleaseBindings {
			if binding.ID == use.BindingID {
				expected = append(expected, binding)
			}
		}
		for _, binding := range w.fn.ReleaseBindings {
			if binding.ID == use.BindingID {
				actual = append(actual, binding)
			}
		}
		if len(expected) != 1 || !reflect.DeepEqual(actual, expected) {
			w.fail("try result binding does not match its checked success birth")
			return point
		}
	}
	for _, output := range expectedCall.Outputs {
		var expected, actual []Value
		for _, value := range w.reference.Values {
			if value.ID == output {
				expected = append(expected, value)
			}
		}
		for _, value := range w.fn.Values {
			if value.ID == output {
				actual = append(actual, value)
			}
		}
		if !reflect.DeepEqual(actual, expected) {
			w.fail("try result value does not match its checked success birth")
			return point
		}
	}
	errorBlock := w.namedBlock("try_error", expression.At)
	success := w.namedBlock("try_success", expression.At)
	if errorBlock != expectedError.ID || errorBlock == "" || success == "" ||
		!equalStrings(w.blocks[errorBlock].Preds, []string{point.block}) ||
		!equalStrings(w.blocks[success].Preds, []string{point.block}) ||
		len(w.blocks[point.block].Succs) != 2 {
		w.fail("try outcomes do not match their checked source edges")
		return point
	}
	var expectedSuccess string
	for _, block := range w.reference.Blocks {
		if block.Kind == "try_success" && block.Source == source {
			expectedSuccess = block.ID
		}
	}
	if success != expectedSuccess {
		w.fail("try success does not match its checked source occurrence")
		return point
	}
	w.edge(point.block, errorBlock)
	w.edge(point.block, success)
	w.tryAnchors[point.block], w.tryAnchors[errorBlock], w.tryAnchors[success] = true, true, true
	end := w.site(
		"try_error",
		expression.At,
		releaseCleanupPointV1{block: errorBlock},
		active,
		nil,
		"",
		"",
	)
	if w.err != nil {
		return point
	}
	terminalBlock := w.blocks[end.block]
	if len(terminalBlock.Ops) != 1 || len(terminalBlock.Succs) != 0 ||
		!conditionalDeferredTryThrowV1(w.ops[terminalBlock.Ops[0]], source) {
		w.fail("try propagation is outside its exact checked error terminal")
		return point
	}
	// The pure corridor gate already forbids inserted operations. Also bind
	// the original throw ID to the genuine source replay occurrence.
	var expectedThrow Operation
	for _, op := range w.reference.Ops {
		if op.Kind == OpThrow && op.Source == source && conditionalDeferredTryThrowV1(op, source) {
			if expectedThrow.ID != "" {
				w.fail("has an ambiguous checked try terminal")
				return point
			}
			expectedThrow = op
		}
	}
	if expectedThrow.ID == "" || !reflect.DeepEqual(w.ops[terminalBlock.Ops[0]], expectedThrow) {
		w.fail("try propagation does not match its checked terminal occurrence")
		return point
	}
	w.tryOccurrences[source] = true
	return releaseCleanupPointV1{block: success}
}

// The source planner visits every nested arm expression for try_error sites.
// This traversal deliberately does not assert that an unsplit error edge can
// serve as a conditional cleanup corridor.
func (w *conditionalDeferredSourceWalkV1) expressionTrySites(
	expression frontend.Expr, active []conditionalDeferredCheckedActionV1,
) {
	if expression == nil {
		return
	}
	switch value := expression.(type) {
	case *frontend.TryExpr:
		w.expressionTrySites(value.X, active)
		_, conditional := conditionalDeferredCheckedOrderV1(active)
		if conditional {
			w.fail("has an unfinished source-bound try_error exit")
		}
	case *frontend.CallExpr:
		for _, arg := range value.Args {
			w.expressionTrySites(arg, active)
		}
	case *frontend.BinaryExpr:
		w.expressionTrySites(value.Left, active)
		w.expressionTrySites(value.Right, active)
	case *frontend.UnaryExpr:
		w.expressionTrySites(value.X, active)
	case *frontend.AwaitExpr:
		w.expressionTrySites(value.X, active)
	case *frontend.IndexExpr:
		w.expressionTrySites(value.Base, active)
		w.expressionTrySites(value.Index, active)
	case *frontend.FieldAccessExpr:
		w.expressionTrySites(value.Base, active)
	case *frontend.StructLitExpr:
		for _, field := range value.Fields {
			w.expressionTrySites(field.Value, active)
		}
	case *frontend.MatchExpr:
		w.expressionTrySites(value.Value, active)
		for _, arm := range value.Cases {
			w.expressionTrySites(arm.Guard, active)
			w.expressionTrySites(arm.Value, active)
		}
	case *frontend.CatchExpr:
		w.expressionTrySites(value.Call, active)
		for _, arm := range value.Cases {
			w.expressionTrySites(arm.Guard, active)
			w.expressionTrySites(arm.Value, active)
		}
	}
}
