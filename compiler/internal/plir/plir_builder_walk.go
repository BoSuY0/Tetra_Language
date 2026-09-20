package plir

import (
	"fmt"
	"strings"

	"tetra_language/compiler/internal/callabi"
	"tetra_language/compiler/internal/frontend"
	"tetra_language/compiler/internal/rangeproof"
	"tetra_language/compiler/internal/runtimeabi"
	"tetra_language/compiler/internal/semantics"
)

type rangeProof struct {
	ID              string
	IndexName       string
	IndexValueID    string
	Base            string
	AffineLeftName  string
	AffineRightName string
	AffineStride    int64
	Condition       string
	Operation       string
	Source          string
	RangeText       string
	Lower           Bound
	Upper           Bound
	InclusiveLower  bool
	InclusiveUpper  bool
	Reason          string
	Derivation      []string
}

// loopTargets names the two CFG blocks a break or continue inside a
// materialized while body transfers control to. A nil *loopTargets means the
// statement stream being walked is not directly inside a materialized loop
// body, so break/continue must not invent an edge (see walkLoopTransfer).
type loopTargets struct {
	header string
	after  string
}

// walkStmt walks one statement with no enclosing materialized loop in scope.
// It is the entry point used by the function-level body walk and by the
// closed raw Memory match lowering; both ignore the termination result.
func (b *builder) walkStmt(stmt frontend.Stmt) {
	b.walkStmtInLoop(stmt, nil)
}

// walkStmtInLoop walks one statement and reports whether control flow left the
// statement stream, that is whether the statement ended in a return, a throw,
// or a break/continue whose CFG edge this builder materialized. A statement
// that reports true has no fallthrough: the caller must not add an edge from
// the current block to whatever syntactically follows.
func (b *builder) walkStmtInLoop(stmt frontend.Stmt, loop *loopTargets) bool {
	switch s := stmt.(type) {
	case *frontend.LetStmt:
		b.walkExpr(s.Value, s.Name)
		if !exprStoresDirectlyIntoTarget(s.Value) {
			opIndex := b.recordLocalAssignment(s.Name, s.Value, s.At)
			b.attachLocalMoveReleaseLifecycle(opIndex, exprPath(s.Value), s.Name)
		}
		b.rememberLocalProofMetadata(s.Name, s.Value)
		b.rememberAliasMetadata(s.Name, s.Value)
	case *frontend.AssignStmt:
		if id, ok := s.Target.(*frontend.IdentExpr); ok &&
			!b.isGlobalName(id.Name) && b.walkOwnedReleaseOverwrite(s, id.Name) {
			return false
		}
		assignmentWalked := false
		if id, ok := s.Target.(*frontend.IdentExpr); ok {
			if b.isGlobalName(id.Name) {
				b.walkExpr(s.Value, "")
			} else {
				b.clearRawPointerMetadata(id.Name)
				b.walkExpr(s.Value, id.Name)
			}
			assignmentWalked = true
		}
		if field, ok := s.Target.(*frontend.FieldAccessExpr); ok {
			targetPath := exprPath(field)
			b.walkExpr(s.Value, targetPath)
			assignmentWalked = true
		}
		if !assignmentWalked {
			b.walkExpr(s.Value, "")
		}
		if idx, ok := s.Target.(*frontend.IndexExpr); ok {
			b.walkExpr(idx.Base, "")
			b.walkExpr(idx.Index, "")
			op := b.addOperation(Operation{
				Kind:   OpIndexStore,
				Source: sourceString(s.At),
				Inputs: []string{exprPath(idx.Base), exprPath(idx.Index)},
			})
			if proof, ok := b.activeProofForIndex(idx); ok && proofUseAllowedForIndexStore(proof.ID) {
				b.proofUses = append(b.proofUses, ProofUse{
					ProofID: proof.ID,
					Block:   op.Block,
					OpID:    op.ID,
					UseKind: "bounds_check",
					Source:  sourceString(s.At),
				})
			}
		}
		if id, ok := s.Target.(*frontend.IdentExpr); ok {
			if b.isGlobalName(id.Name) {
				b.recordGlobalStore(id.Name, s.Value, s.At)
			} else {
				opIndex := b.recordLocalAssignment(id.Name, s.Value, s.At)
				b.attachLocalMoveReleaseLifecycle(
					opIndex,
					exprPath(s.Value),
					id.Name,
				)
				b.rememberLocalProofMetadata(id.Name, s.Value)
				b.rememberAliasMetadata(id.Name, s.Value)
				b.invalidateActiveProofForLocal(id.Name)
			}
		}
		if field, ok := s.Target.(*frontend.FieldAccessExpr); ok {
			b.recordFieldAssignment(field, s.Value, s.At)
		}
	case *frontend.ReturnStmt:
		b.walkExpr(s.Value, "$return")
		input := exprPath(s.Value)
		if _, call := wrappedCallExpr(s.Value); call {
			if binding, exists := b.releaseBindingForValue("$return"); exists {
				input = binding.ValueID
			} else if input == "" {
				input = valueID(ValueLocal, "$return")
			}
		}
		op := Operation{
			Kind:   OpReturn,
			Source: sourceString(s.At),
			Inputs: []string{input},
		}
		expectedDescriptor := ""
		if sig, ok := b.funcs[b.fn.Name]; ok && sig.ReturnReleaseDescriptor != nil {
			expectedDescriptor = sig.ReturnReleaseDescriptor.DescriptorID
		}
		if b.requiredReleaseDescriptorForValue(input) == "" {
			// A return type alone cannot turn a borrowed/default-owned source
			// into a value governed by this release lifecycle.
			expectedDescriptor = ""
		}
		if b.releaseLifecycleHasControlFlow() {
			expectedDescriptor = ""
		}
		if use, ok := b.terminalReleaseUseForValue(
			input,
			ReleaseUseTransfer,
			expectedDescriptor,
		); ok {
			op.ReleaseUses = []ReleaseUseV1{use}
		}
		b.addOperation(op)
		// A return leaves the function: the block that holds it has no
		// fallthrough successor, so no enclosing join or loop backedge may be
		// drawn from it.
		return true
	case *frontend.ThrowStmt:
		b.walkExpr(s.Value, "$throw")
		input := exprPath(s.Value)
		if _, call := wrappedCallExpr(s.Value); call {
			if binding, exists := b.releaseBindingForValue("$throw"); exists {
				input = binding.ValueID
			} else if input == "" {
				input = valueID(ValueLocal, "$throw")
			}
		}
		op := Operation{
			Kind:   OpThrow,
			Source: sourceString(s.At),
			Inputs: []string{input},
		}
		expectedDescriptor := ""
		if sig, ok := b.funcs[b.fn.Name]; ok && sig.ThrowReleaseDescriptor != nil {
			expectedDescriptor = sig.ThrowReleaseDescriptor.DescriptorID
		}
		if b.requiredReleaseDescriptorForValue(input) == "" ||
			b.releaseLifecycleHasControlFlow() {
			expectedDescriptor = ""
		}
		if use, ok := b.terminalReleaseUseForValue(
			input,
			ReleaseUseTransfer,
			expectedDescriptor,
		); ok {
			op.ReleaseUses = []ReleaseUseV1{use}
		}
		b.addOperation(op)
		// A throw leaves the function the same way a return does.
		return true
	case *frontend.PrintStmt:
		b.walkExpr(s.Value, "")
		b.addOperation(Operation{
			Kind:   OpPrint,
			Source: sourceString(s.At),
			Inputs: []string{exprPath(s.Value)},
		})
	case *frontend.DropStmt:
		input := exprPath(s.Value)
		walkTarget := ""
		if call, ok := wrappedCallExpr(s.Value); ok {
			walkTarget = b.syntheticTargetName("drop", call)
		}
		b.walkExpr(s.Value, walkTarget)
		if owners := b.fn.AggregateDropOwners[s]; len(owners) != 0 {
			b.walkWholeAggregateDrop(s, owners)
			return false
		}
		if binding, exists := b.releaseBindingForValue(walkTarget); exists {
			input = binding.ValueID
		} else if b.closedMemoryRawReleaseV1 {
			if binding, exists := b.releaseBindingForValue(input); exists &&
				binding.TypeName == "raw.FreeResult" {
				input = binding.ValueID
			}
		} else if input == "" && walkTarget != "" {
			input = valueID(ValueLocal, walkTarget)
		}
		if input == "" {
			input = s.OwnerPath
		}
		// A drop written through an aggregate field names the field, but the
		// allocation is bound to the local the field took it from. The checker
		// resolved that alias into OwnerPath, so prefer it when the written
		// path carries no binding of its own.
		if s.OwnerPath != "" && s.OwnerPath != input {
			if _, bound := b.releaseBindingForValue(input); !bound {
				if _, bound := b.releaseBindingForValue(s.OwnerPath); bound {
					input = s.OwnerPath
				}
			}
		}
		inputs := []string(nil)
		if input != "" {
			inputs = []string{input}
		}
		op := Operation{
			Kind:   OpRelease,
			Source: sourceString(s.At),
			Inputs: inputs,
			Note:   "drop:owned owner=" + s.OwnerPath,
		}
		expectedDescriptor := b.requiredReleaseDescriptorForValue(input)
		if b.releaseLifecycleHasControlFlow() {
			expectedDescriptor = ""
		}
		if use, ok := b.terminalReleaseUseForValue(
			input,
			ReleaseUseDrop,
			expectedDescriptor,
		); ok {
			op.ReleaseUses = []ReleaseUseV1{use}
		}
		b.addOperation(op)
	case *frontend.ExprStmt:
		b.walkExpr(s.Expr, "")
	case *frontend.BreakStmt:
		return b.walkLoopTransfer(loop, loopTransferBreak)
	case *frontend.ContinueStmt:
		return b.walkLoopTransfer(loop, loopTransferContinue)
	case *frontend.IfStmt:
		return b.walkIfStmt(s, loop)
	case *frontend.IfLetStmt:
		b.addControlFlowBoundary(s.At, "if-let CFG is not materialized")
		b.walkExpr(s.Value, s.ValueLocal)
		b.walkBlock(s.Then)
		b.walkBlock(s.Else)
	case *frontend.WhileStmt:
		b.walkWhileStmt(s)
		// The while_after block is always a successor of the header, so the
		// statement after a loop stays reachable even when every body path
		// transfers control.
	case *frontend.ForRangeStmt:
		b.walkForRangeStmt(s)
	case *frontend.MatchStmt:
		if b.walkClosedMemoryRawFreeResultMatchV1(s) {
			break
		}
		b.addControlFlowBoundary(s.At, "match CFG is not materialized")
		b.walkExpr(s.Value, s.ScrutineeLocal)
		for _, c := range s.Cases {
			b.walkExpr(c.Guard, "")
			b.walkBlock(c.Body)
		}
	case *frontend.IslandStmt:
		// An island body is walked inline into the current block, so an
		// enclosing loop stays directly in scope for break/continue.
		b.walkExpr(s.Size, "")
		return b.walkBlockInLoop(s.Body, loop)
	case *frontend.UnsafeStmt:
		b.addOperation(
			Operation{
				Kind:   OpUnsafe,
				Source: sourceString(s.At),
				Note:   "unsafe block requires conservative provenance/escape assumptions",
			},
		)
		// An unsafe body is also walked inline into the current block.
		return b.walkBlockInLoop(s.Body, loop)
	case *frontend.DeferStmt:
		// A deferred body does not run at this point in the stream, so it can
		// neither terminate it nor carry an enclosing loop transfer.
		b.walkBlock(s.Body)
	}
	return false
}

// walkBlock walks a statement stream with no enclosing materialized loop in
// scope.
func (b *builder) walkBlock(stmts []frontend.Stmt) {
	b.walkBlockInLoop(stmts, nil)
}

// walkBlockInLoop walks a statement stream and reports whether control flow
// left it. Statements after the transfer are still walked so that the
// operation stream keeps its existing shape; they are simply unreachable, and
// the reported termination is what suppresses the false fallthrough edge.
func (b *builder) walkBlockInLoop(stmts []frontend.Stmt, loop *loopTargets) bool {
	terminated := false
	for _, stmt := range stmts {
		if b.walkStmtInLoop(stmt, loop) {
			terminated = true
		}
	}
	return terminated
}

const (
	loopTransferBreak    = "break"
	loopTransferContinue = "continue"
)

// walkLoopTransfer materializes the CFG edge a break or continue takes.
//
// The edge is only drawn when the statement sits directly inside a
// materialized while body. Inside a construct whose CFG this builder does not
// materialize -- a for-range body, a match arm, an if-let arm or a catch arm
// -- loop is nil, and the construct's own opaque OpControlFlowBoundary keeps
// covering the transfer. Drawing an edge out of a block those constructs never
// materialized would claim a transfer the IR cannot express, and reporting
// termination there would delete a fallthrough that the sibling arms still
// take. Both are therefore left to the existing boundary.
func (b *builder) walkLoopTransfer(loop *loopTargets, kind string) bool {
	if loop == nil {
		return false
	}
	target := loop.after
	if kind == loopTransferContinue {
		target = loop.header
	}
	if target == "" {
		return false
	}
	b.addEdge(b.current, target)
	return true
}

func (b *builder) releaseLifecycleHasControlFlow() bool {
	if b == nil {
		return false
	}
	for _, op := range b.ops {
		switch op.Kind {
		case OpGuard, OpForSlice, OpControlFlowBoundary:
			return true
		}
	}
	return false
}

func stmtListContainsDrop(stmts []frontend.Stmt) bool {
	for _, stmt := range stmts {
		switch s := stmt.(type) {
		case *frontend.DropStmt:
			return true
		case *frontend.IfStmt:
			if stmtListContainsDrop(s.Then) || stmtListContainsDrop(s.Else) {
				return true
			}
		case *frontend.IfLetStmt:
			if stmtListContainsDrop(s.Then) || stmtListContainsDrop(s.Else) {
				return true
			}
		case *frontend.WhileStmt:
			if stmtListContainsDrop(s.Body) {
				return true
			}
		case *frontend.ForRangeStmt:
			if stmtListContainsDrop(s.Body) {
				return true
			}
		case *frontend.MatchStmt:
			for _, matchCase := range s.Cases {
				if stmtListContainsDrop(matchCase.Body) {
					return true
				}
			}
		case *frontend.IslandStmt:
			if stmtListContainsDrop(s.Body) {
				return true
			}
		case *frontend.UnsafeStmt:
			if stmtListContainsDrop(s.Body) {
				return true
			}
		case *frontend.DeferStmt:
			if stmtListContainsDrop(s.Body) {
				return true
			}
		}
	}
	return false
}

// walkIfStmt materializes the branch CFG and reports whether the statement
// after the if is still reachable through it. loop is the enclosing
// materialized while body, threaded down so that a break or continue written
// inside a branch edges to that loop rather than falling through to the join.
func (b *builder) walkIfStmt(s *frontend.IfStmt, loop *loopTargets) bool {
	b.walkExpr(s.Cond, "")
	condOp := b.addOperation(
		Operation{
			Kind:   OpGuard,
			Source: sourceString(s.At),
			Inputs: []string{exprPath(s.Cond)},
			Note:   exprPath(s.Cond),
		},
	)
	condBlock := b.current
	thenBlock := b.newBlock("if_then", s.At, false)
	elseBlock := ""
	joinBlock := b.newBlock("if_join", s.At, false)
	b.addEdge(condBlock, thenBlock)
	if len(s.Else) > 0 {
		elseBlock = b.newBlock("if_else", s.At, false)
		b.addEdge(condBlock, elseBlock)
	} else {
		b.addEdge(condBlock, joinBlock)
	}
	var proof *rangeProof
	if candidate, ok := b.ifRangeProof(s); ok {
		b.addRangeProof(candidate, thenBlock, condOp.ID)
		proof = &candidate
	}
	b.current = thenBlock
	if proof != nil {
		b.pushActiveProof(*proof)
	}
	branchState := b.snapshotLocalProofState()
	thenTerminated := b.walkBlockInLoop(s.Then, loop)
	if proof != nil {
		b.popActiveProof()
	}
	thenEnd := b.current
	thenState := b.snapshotLocalProofState()
	// A branch that already returned, threw, broke or continued never reaches
	// the join, so the structural fallthrough edge would give the join an
	// incoming path the program cannot take.
	if !thenTerminated {
		b.addEdge(thenEnd, joinBlock)
	}
	elseState := branchState
	elseTerminated := false
	if elseBlock != "" {
		b.restoreLocalProofState(branchState)
		b.current = elseBlock
		elseTerminated = b.walkBlockInLoop(s.Else, loop)
		elseEnd := b.current
		elseState = b.snapshotLocalProofState()
		if !elseTerminated {
			b.addEdge(elseEnd, joinBlock)
		}
	}
	b.current = joinBlock
	b.mergeLocalProofState(thenState, elseState)
	// Without an else branch the condition block already falls through to the
	// join, so the statement after the if stays reachable. With one, the if
	// only terminates the stream when both branches do.
	return elseBlock != "" && thenTerminated && elseTerminated
}

func (b *builder) walkWhileStmt(s *frontend.WhileStmt) {
	preheader := b.current
	header := b.newBlock("while_header", s.At, false)
	body := b.newBlock("while_body", s.At, false)
	after := b.newBlock("while_after", s.At, false)
	b.addEdge(preheader, header)
	b.current = header
	b.walkExpr(s.Cond, "")
	condOp := b.addOperation(
		Operation{
			Kind:   OpGuard,
			Source: sourceString(s.At),
			Inputs: []string{exprPath(s.Cond)},
			Note:   exprPath(s.Cond),
		},
	)
	b.addEdge(header, body)
	b.addEdge(header, after)

	proofs := b.whileRangeProofs(s)
	for _, proof := range proofs {
		if !isNonNegativeWhileProofBase(proof.Base) {
			b.addRangeProof(proof, body, condOp.ID)
		}
	}
	b.current = body
	for _, proof := range proofs {
		b.pushActiveProof(proof)
	}
	bodyTerminated := b.walkBlockInLoop(
		s.Body,
		&loopTargets{header: header, after: after},
	)
	for range proofs {
		b.popActiveProof()
	}
	// The backedge is a real transfer only when the body can fall out of its
	// last statement. A body whose every path returns, throws, breaks or
	// continues has already edged where it goes, so an unconditional backedge
	// would claim an iteration the program never performs.
	if !bodyTerminated {
		b.addEdge(b.current, header)
	}
	b.current = after
	for _, proof := range proofs {
		b.zeroLocals[proof.IndexName] = false
	}
}

func (b *builder) walkForRangeStmt(s *frontend.ForRangeStmt) {
	if s.Iterable == nil {
		b.addControlFlowBoundary(s.At, "range-loop CFG is not materialized")
		b.walkExpr(s.Start, "")
		b.walkExpr(s.End, s.EndLocal)
		b.walkBlock(s.Body)
		return
	}
	b.walkExpr(s.Iterable, s.IterableLocal)
	base := exprPath(s.Iterable)
	if base == "" {
		base = s.IterableLocal
	}
	iterID := b.ensureViewValue(s.IterableLocal, base, s.Iterable.Pos())
	indexID := b.addLoopIndex(s)
	preheader := b.current
	header := b.newBlock("for_header", s.At, false)
	body := b.newBlock("for_body", s.At, false)
	after := b.newBlock("for_after", s.At, false)
	b.addEdge(preheader, header)
	b.current = header
	proofID := forCollectionProofID(s)
	op := b.addOperation(Operation{
		Kind:    OpForSlice,
		Source:  sourceString(s.At),
		Inputs:  []string{iterID, indexID},
		Outputs: []string{valueID(ValueLocal, s.Name)},
		Note:    "range: 0.." + base + ".len",
	})
	b.addEdge(header, body)
	b.addEdge(header, after)
	if b.collectionIterableProofAllowed(s.Iterable) {
		latticeRange := rangeproof.LessThanLen(s.IndexLocal, base)
		b.addFact(Fact{
			Kind:    FactIndexInRange,
			ValueID: indexID,
			Range:   "0.." + base + ".len",
			ProofID: proofID,
			Source:  sourceString(s.At),
			Reason:  "for collection loop index is dominated by index < iterable.len guard",
			Uses:    []string{iterID},
		})
		b.addFact(
			Fact{
				Kind:    FactLenStable,
				ValueID: iterID,
				Reason:  "for collection iterable is copied into hidden slice header",
			},
		)
		b.proofGuards = append(b.proofGuards, ProofGuard{
			ID:        proofID,
			Kind:      "range",
			Block:     body,
			OpID:      op.ID,
			Condition: s.IndexLocal + " < " + base + ".len",
			Reason:    "for loop range proof",
		})
		b.proofUses = append(b.proofUses, ProofUse{
			ProofID: proofID,
			Block:   body,
			OpID:    op.ID,
			UseKind: "bounds_check",
			Source:  sourceString(s.At),
		})
		b.addBoundsProofTerm(rangeProof{
			ID:             proofID,
			IndexName:      s.IndexLocal,
			IndexValueID:   indexID,
			Base:           base,
			Condition:      s.IndexLocal + " < " + base + ".len",
			Source:         sourceString(s.At),
			RangeText:      "0.." + base + ".len",
			Lower:          plirBoundFromRangeBound(latticeRange.Lower),
			Upper:          plirBoundFromRangeBound(latticeRange.Upper),
			InclusiveLower: latticeRange.InclusiveLower,
			InclusiveUpper: latticeRange.InclusiveUpper,
			Reason:         "for collection loop index is dominated by index < iterable.len guard",
			Derivation:     append([]string(nil), latticeRange.Derivation...),
		})
		b.rangeFacts = append(b.rangeFacts, RangeFact{
			Value:          indexID,
			Lower:          plirBoundFromRangeBound(latticeRange.Lower),
			Upper:          plirBoundFromRangeBound(latticeRange.Upper),
			InclusiveLower: latticeRange.InclusiveLower,
			InclusiveUpper: latticeRange.InclusiveUpper,
			Source:         sourceString(s.At),
			ProofID:        proofID,
			Reason:         "for loop range proof",
			Derivation:     append([]string(nil), latticeRange.Derivation...),
		})
	}
	b.current = body
	// The for-range body keeps the opaque loop treatment: break and continue
	// inside it are still covered by the construct's own boundary rather than
	// by a materialized edge. Only the false backedge out of a body that
	// already returned or threw is withdrawn.
	if !b.walkBlockInLoop(s.Body, nil) {
		b.addEdge(b.current, header)
	}
	b.current = after
}

func (b *builder) walkExpr(expr frontend.Expr, targetName string) {
	if expr == nil {
		return
	}
	switch e := expr.(type) {
	case *frontend.CallExpr:
		for _, arg := range e.Args {
			b.walkExpr(arg, "")
		}
		name := e.Name
		if builtin, ok := semantics.ResolveBuiltinAlias(name); ok {
			name = builtin
		}
		ownership := b.callParamOwnership(name)
		b.invalidateActiveProofsForMutableCallArgs(e.Args, ownership)
		note := b.callSummaryNote(name)
		if boundary := b.callAliasBoundaryKind(
			name,
		); boundary != "" && callHasInoutArgument(
			e.Args,
			ownership,
		) {
			b.invalidateNoAliasForMutableCallArgs(e.Args, ownership, boundary)
			note = appendOperationNote(note, "alias_boundary:"+boundary)
		}
		if b.callSummaryUnknown(name) {
			b.invalidateNoAliasForCallInputs(e.Args, "unknown_external_call")
			note = appendOperationNote(note, "alias_boundary:unknown_external_call")
		}
		opStart := len(b.ops)
		if name != e.Name {
			if b.recordBuiltinCall(name, e, targetName) {
				b.attachCallReleaseLifecycle(
					b.releaseCallOperationIndex(opStart, targetName),
					e,
					targetName,
					name,
				)
				return
			}
		} else if b.recordBuiltinCall(name, e, targetName) {
			b.attachCallReleaseLifecycle(
				b.releaseCallOperationIndex(opStart, targetName),
				e,
				targetName,
				name,
			)
			return
		}
		dispatch, callTarget := b.callDispatch(e.Name, name)
		op := Operation{
			Kind:         OpCall,
			Source:       sourceString(e.At),
			Inputs:       callInputs(e.Args),
			CallDispatch: dispatch,
			CallTarget:   callTarget,
			Note:         note,
		}
		if targetName != "" {
			op.Outputs = []string{b.ensureCallResultValue(targetName, name, e.At)}
		}
		opIndex := len(b.ops)
		b.addOperation(op)
		b.attachCallReleaseLifecycle(opIndex, e, targetName, name)
	case *frontend.BinaryExpr:
		b.walkExpr(e.Left, "")
		b.walkExpr(e.Right, "")
	case *frontend.UnaryExpr:
		b.walkExpr(e.X, "")
	case *frontend.TryExpr:
		b.walkExpr(e.X, targetName)
	case *frontend.AwaitExpr:
		start := len(b.ops)
		b.walkExpr(e.X, targetName)
		b.bindAsyncSuspendPointV1(start)
	case *frontend.StructLitExpr:
		fieldTargets := b.structLiteralAllocationFieldTargets(e, targetName)
		inputs := make([]string, 0, len(e.Fields))
		for _, field := range e.Fields {
			fieldTarget := fieldTargets[field.Name]
			b.walkExpr(field.Value, fieldTarget)
			input := exprPath(field.Value)
			if fieldTarget != "" {
				// The allocation was born straight into the field's storage,
				// so the aggregate takes the field path the release binding is
				// anchored on rather than the call's synthetic result name.
				input = fieldTarget
			}
			if input != "" {
				inputs = append(inputs, input)
			}
		}
		if len(inputs) > 0 {
			var outputs []string
			if targetName != "" {
				outputs = []string{targetName}
			}
			b.addOperation(
				Operation{
					Kind:    OpAggregate,
					Source:  sourceString(e.At),
					Inputs:  inputs,
					Outputs: outputs,
					Note:    "struct aggregate",
				},
			)
		}
	case *frontend.IndexExpr:
		b.walkExpr(e.Base, "")
		b.walkExpr(e.Index, "")
		op := b.addOperation(Operation{
			Kind:   OpIndexLoad,
			Source: sourceString(e.At),
			Inputs: []string{exprPath(e.Base), exprPath(e.Index)},
		})
		if proof, ok := b.activeProofForIndex(e); ok {
			b.proofUses = append(b.proofUses, ProofUse{
				ProofID: proof.ID,
				Block:   op.Block,
				OpID:    op.ID,
				UseKind: "bounds_check",
				Source:  sourceString(e.At),
			})
		}
	case *frontend.FieldAccessExpr:
		b.walkExpr(e.Base, "")
	case *frontend.MatchExpr:
		b.addControlFlowBoundary(e.At, "match expression CFG is not materialized")
		b.walkExpr(e.Value, e.ScrutineeLocal)
		for _, c := range e.Cases {
			b.walkExpr(c.Guard, "")
			b.walkExpr(c.Value, "")
		}
	case *frontend.CatchExpr:
		b.addControlFlowBoundary(e.At, "catch expression CFG is not materialized")
		b.walkExpr(e.Call, "")
		for _, c := range e.Cases {
			b.walkExpr(c.Guard, "")
			b.walkExpr(c.Value, "")
		}
	case *frontend.ClosureExpr:
		inputs := make([]string, 0, len(e.Captures))
		for _, capture := range e.Captures {
			if capture.Name != "" {
				inputs = append(inputs, capture.Name)
			}
		}
		if len(inputs) > 0 {
			outputs := []string(nil)
			if targetName != "" {
				outputs = []string{targetName}
			}
			b.addOperation(
				Operation{
					Kind:    OpClosure,
					Source:  sourceString(e.At),
					Inputs:  inputs,
					Outputs: outputs,
					Note:    "closure captures environment",
				},
			)
		}
	}
}

func (b *builder) bindAsyncSuspendPointV1(start int) {
	if b == nil || start < 0 || start > len(b.ops) || b.callABIErr != nil {
		return
	}
	index := -1
	for candidate := len(b.ops) - 1; candidate >= start; candidate-- {
		if b.ops[candidate].Kind == OpCall {
			index = candidate
			break
		}
	}
	if index < 0 {
		b.callABIErr = fmt.Errorf("plir: async await emitted no callable suspend point")
		return
	}
	point := &AsyncSuspendPointV1{
		Schema:            AsyncSuspendPointSchemaV1,
		ResumeOwnerSource: AsyncResumeOwnerSourceV1,
	}
	caller, ok := b.funcs[b.fn.Name]
	if ok && funcSigRequiresMemoryDomain(caller) {
		contract, err := semantics.ProjectFunctionContractV1(b.fn.Name, caller)
		if err != nil {
			b.callABIErr = fmt.Errorf("plir: async caller %q semantic contract: %w", b.fn.Name, err)
			return
		}
		logical, err := callabi.DeriveLogicalCallABIDigestV3(
			callabi.LogicalCallABIRequestV3{
				FunctionContractDigest: contract.Digest,
				RequiresMemDomain:      true,
			},
		)
		if err != nil {
			b.callABIErr = fmt.Errorf("plir: async caller %q logical CallABI: %w", b.fn.Name, err)
			return
		}
		point.ResumeReacquiresMemoryBinding = true
		point.MemoryProviderDigest = runtimeabi.MemoryRuntimeV2FullProviderDigestHex
		point.CallerLogicalCallABIDigest = logical
		point.AwaitedLogicalCallABIDigest = b.ops[index].LogicalCallABIDigest
	}
	b.ops[index].AsyncSuspendPoint = point
}

func (b *builder) callDispatch(sourceName string, resolvedName string) (CallDispatch, string) {
	if local, ok := b.fn.Locals[sourceName]; ok &&
		(local.FunctionTypeValue || local.FunctionValue != "") {
		return CallDispatchIndirect, local.FunctionValue
	}
	if global, ok := b.globals[sourceName]; ok &&
		(global.FunctionTypeValue || global.FunctionValue != "") {
		return CallDispatchIndirect, global.FunctionValue
	}
	if _, ok := b.funcs[resolvedName]; ok {
		return CallDispatchDirect, resolvedName
	}
	return CallDispatchExternal, resolvedName
}

func (b *builder) ensureCallResultValue(
	targetName string,
	callName string,
	pos frontend.Position,
) string {
	id := valueID(ValueLocal, targetName)
	borrow := BorrowNone
	if local, ok := b.fn.Locals[callName]; ok &&
		local.FunctionReturnOwnership == "borrow" {
		borrow = BorrowImm
	}
	if global, ok := b.globals[callName]; ok &&
		global.FunctionReturnOwnership == "borrow" {
		borrow = BorrowImm
	}
	if existing, ok := b.values[id]; ok {
		if borrow != BorrowNone {
			existing.Borrow = borrow
			b.values[id] = existing
		}
		return id
	}
	typeName := ""
	if targetName == "$return" {
		typeName = b.fn.ReturnType
	} else if targetName == "$throw" {
		typeName = b.fn.ThrowsType
	}
	if typeName == "" {
		typeName = b.typeNameForValuePath(targetName)
	}
	if local, ok := b.fn.Locals[targetName]; ok && typeName == "" {
		typeName = local.TypeName
	}
	if local, ok := b.fn.Locals[callName]; ok && typeName == "" {
		typeName = local.FunctionReturnType
	}
	if global, ok := b.globals[callName]; ok && typeName == "" {
		typeName = global.FunctionReturnType
	}
	if sig, ok := b.funcs[callName]; ok && typeName == "" {
		typeName = sig.ReturnType
	}
	provenance := Provenance{Kind: ProvenanceUnknown, Root: targetName}
	if typeName == "island" {
		provenance = Provenance{Kind: ProvenanceIsland, Root: targetName}
	}
	b.addValue(Value{
		ID:         id,
		Kind:       ValueLocal,
		Type:       typeName,
		Source:     sourceString(pos),
		Region:     "fn:" + b.fn.Name,
		Provenance: provenance,
		Lifetime: Lifetime{
			Birth: sourceString(pos),
			Death: "release",
			Owner: targetName,
		},
		Borrow: borrow,
		Escape: EscapeNoEscape,
	})
	return id
}

// structLiteralAllocationFieldTargets names the owned allocation slice fields
// of a struct literal that an allocation builtin fills in place, mapping each
// to the path its allocation is born into.
//
// A field filled from a local inherits that local's release binding, so the
// field needs no target of its own. A field filled by a call has no local at
// all: walking the call with an empty target makes attachCallReleaseLifecycle
// return at its target guard, so the birth gets no binding and no produce use,
// and the release plan later has nothing to retire. The field path is the name
// of the storage the allocation lands in, so it is the name the binding is
// anchored on.
//
// Only the allocation builtins qualify. Any other call has a result shape the
// canonical release lowering has no plan for, and the semantic quarantine still
// covers it.
func (b *builder) structLiteralAllocationFieldTargets(
	lit *frontend.StructLitExpr,
	targetName string,
) map[string]string {
	if b == nil || lit == nil || targetName == "" ||
		b.releaseLifecycleQuarantinedV1() {
		return nil
	}
	info, ok := b.types[b.typeNameForValuePath(targetName)]
	if !ok || info == nil || info.Kind != semantics.TypeStruct {
		return nil
	}
	var targets map[string]string
	for _, field := range lit.Fields {
		declared, found := info.FieldMap[field.Name]
		if !found || !plirOwnedAllocationSliceFieldTypeV1(declared.TypeName) {
			continue
		}
		call, isCall := field.Value.(*frontend.CallExpr)
		if !isCall || !ownedAllocationReleaseBuiltin(call.Name) {
			continue
		}
		if targets == nil {
			targets = make(map[string]string, len(lit.Fields))
		}
		targets[field.Name] = targetName + "." + field.Name
	}
	return targets
}

// releaseLifecycleQuarantinedV1 reports whether the checker refused to prove
// this function's release lifecycle.
//
// A quarantined function keeps no release state at all, so anchoring a binding
// inside one would only manufacture a conflict that the quarantine then hides
// - a field overwritten after construction, for instance, would bind the same
// value twice and fail as an internal inconsistency instead of reporting the
// documented refusal. Anchoring follows the proof.
func (b *builder) releaseLifecycleQuarantinedV1() bool {
	if b == nil {
		return false
	}
	sig, ok := b.funcs[b.fn.Name]
	return ok && sig.ReleaseLifecycleUnsupported != ""
}

// plirOwnedAllocationSliceFieldTypeV1 lists the slice types the semantics
// checker treats as owned allocations. It is deliberately spelled out here
// rather than shared with the verifier's narrower list: a field type this
// builder declined while the semantic predicate admitted it would lift the
// quarantine on a program whose birth never gets a binding, which is an
// internal consistency error rather than a documented refusal.
func plirOwnedAllocationSliceFieldTypeV1(typeName string) bool {
	switch typeName {
	case "[]u8", "[]u16", "[]i32", "[]bool":
		return true
	default:
		return false
	}
}

func (b *builder) typeNameForValuePath(path string) string {
	parts := strings.Split(path, ".")
	if len(parts) == 0 || parts[0] == "" {
		return ""
	}
	typeName := ""
	if local, ok := b.fn.Locals[parts[0]]; ok {
		typeName = local.TypeName
	} else if global, ok := b.globals[parts[0]]; ok {
		typeName = global.TypeName
	}
	for _, fieldName := range parts[1:] {
		info, ok := b.types[typeName]
		if !ok || info == nil {
			return ""
		}
		field, ok := info.FieldMap[fieldName]
		if !ok {
			return ""
		}
		typeName = field.TypeName
	}
	return typeName
}

func (b *builder) recordLocalAssignment(
	name string,
	expr frontend.Expr,
	pos frontend.Position,
) int {
	return b.recordLocalAssignmentPath(name, exprPath(expr), pos)
}

func (b *builder) recordLocalAssignmentPath(
	name string,
	input string,
	pos frontend.Position,
) int {
	if name == "" {
		return -1
	}
	if input == "" || input == name {
		return -1
	}
	opIndex := len(b.ops)
	b.addOperation(
		Operation{
			Kind:    OpAssign,
			Source:  sourceString(pos),
			Inputs:  []string{input},
			Outputs: []string{name},
			Note:    "local assignment",
		},
	)
	return opIndex
}

func (b *builder) walkOwnedReleaseOverwrite(
	stmt *frontend.AssignStmt,
	targetName string,
) bool {
	if b == nil || stmt == nil || targetName == "" ||
		exprPath(stmt.Value) == targetName {
		return false
	}
	old, live := b.releaseBindingForValue(targetName)
	if !live {
		return false
	}
	b.clearRawPointerMetadata(targetName)
	temporary := fmt.Sprintf("%s$overwrite%d", targetName, b.opSeq)
	rhsOpStart := len(b.ops)
	b.walkExpr(stmt.Value, temporary)
	if b.releaseErr != nil {
		return true
	}

	sourcePath := exprPath(stmt.Value)
	_, temporaryOwnsRelease := b.releaseBindingForValue(temporary)
	if temporaryOwnsRelease {
		sourcePath = temporary
	}
	_, sourceOwnsRelease := b.releaseBindingForValue(sourcePath)
	oldAfterRHS, oldStillLive := b.releaseBindingForValue(targetName)
	if !oldStillLive {
		if !b.rhsExactlyConsumesReleaseBinding(rhsOpStart, old) {
			b.setReleaseError(
				("plir: function %s owned overwrite of %q retired previous release " +
					"binding %q without an exact RHS consume"),
				b.fn.Name,
				targetName,
				old.ID,
			)
			return true
		}
		if !sourceOwnsRelease {
			b.setReleaseError(
				("plir: function %s owned overwrite of %q consumed its previous " +
					"release binding without an owned replacement"),
				b.fn.Name,
				targetName,
			)
			return true
		}
	} else {
		if oldAfterRHS.ID != old.ID {
			b.setReleaseError(
				"plir: function %s owned overwrite of %q changed its live binding during RHS evaluation",
				b.fn.Name,
				targetName,
			)
			return true
		}
		drop, ok := b.terminalReleaseUseForValue(
			targetName,
			ReleaseUseDrop,
			old.DescriptorID,
		)
		if !ok {
			return true
		}
		b.addOperation(Operation{
			Kind:        OpRelease,
			Source:      sourceString(stmt.At),
			Inputs:      []string{old.ValueID},
			Note:        "owned overwrite drops previous value after RHS evaluation",
			ReleaseUses: []ReleaseUseV1{drop},
		})
	}

	opIndex := b.recordLocalAssignmentPath(targetName, sourcePath, stmt.At)
	if sourceOwnsRelease {
		b.attachLocalMoveReleaseLifecycle(opIndex, sourcePath, targetName)
	}
	b.rememberLocalProofMetadata(targetName, stmt.Value)
	b.rememberAliasMetadata(targetName, stmt.Value)
	b.invalidateActiveProofForLocal(targetName)
	return true
}

func (b *builder) rhsExactlyConsumesReleaseBinding(
	opStart int,
	binding ReleaseBindingV1,
) bool {
	if b == nil || opStart < 0 || opStart > len(b.ops) || binding.ID == "" ||
		binding.DescriptorID == "" {
		return false
	}
	expectedGuards := releaseDescriptorGuardIDs(
		b.releasePool,
		binding.DescriptorID,
	)
	matches := 0
	for _, op := range b.ops[opStart:] {
		for _, use := range op.ReleaseUses {
			if use.BindingID != binding.ID {
				continue
			}
			if use.Role != ReleaseUseConsume ||
				use.DescriptorID != binding.DescriptorID ||
				!equalStrings(use.GuardIDs, expectedGuards) ||
				op.Kind != OpCall ||
				!releaseOperationValuesContain(binding.ValueID, op.Inputs) {
				return false
			}
			matches++
		}
	}
	return matches == 1
}

func (b *builder) addControlFlowBoundary(pos frontend.Position, note string) {
	b.addOperation(Operation{
		Kind:   OpControlFlowBoundary,
		Source: sourceString(pos),
		Note:   note,
	})
}

func (b *builder) recordGlobalStore(
	name string,
	expr frontend.Expr,
	pos frontend.Position,
) {
	if name == "" {
		return
	}
	input := exprPath(expr)
	if input == "" {
		return
	}
	op := Operation{
		Kind:    OpGlobalStore,
		Source:  sourceString(pos),
		Inputs:  []string{input},
		Outputs: []string{name},
		Note:    "global store",
	}
	b.addOperation(op)
}

func (b *builder) recordFieldAssignment(
	target *frontend.FieldAccessExpr,
	expr frontend.Expr,
	pos frontend.Position,
) {
	targetPath := exprPath(target)
	if targetPath == "" {
		return
	}
	input := exprPath(expr)
	inputs := []string{targetPath}
	if input != "" && input != targetPath {
		inputs = append([]string{input}, inputs...)
	}
	kind := OpAggregate
	note := "aggregate field assignment"
	root := targetPath
	if dot := strings.IndexByte(root, '.'); dot >= 0 {
		root = root[:dot]
	}
	if b.isGlobalName(root) {
		kind = OpGlobalStore
		note = "global field store"
	}
	b.addOperation(Operation{
		Kind:    kind,
		Source:  sourceString(pos),
		Inputs:  inputs,
		Outputs: []string{targetPath},
		Note:    note,
	})
}

func (b *builder) isGlobalName(name string) bool {
	if name == "" || b.globals == nil {
		return false
	}
	_, ok := b.globals[name]
	return ok
}

func (b *builder) recordBuiltinCall(
	name string,
	call *frontend.CallExpr,
	targetName string,
) bool {
	if rawMemoryLanguageBuiltinV1(name) {
		b.recordRawMemoryLanguageCallV1(name, call, targetName)
		return true
	}
	if name == "core.__alloc_bytes_internal" {
		b.recordAllocBytesCall(name, call, targetName)
		return true
	}
	if name == "core.ptr_add" {
		b.recordRawPtrAddCall(name, call, targetName)
		return true
	}
	if rawMemoryAccessBuiltin(name) {
		b.recordRawMemoryAccessCall(name, call, targetName)
		return true
	}
	elem, ok := makeSliceElem(name)
	if ok {
		b.recordMakeSliceCall(name, elem, call, targetName)
		return true
	}
	elem, ok = rawSliceElem(name)
	if ok {
		b.recordRawSliceCall(name, elem, call, targetName)
		return true
	}
	elem, ok = sliceBorrowElem(name)
	if ok {
		b.recordBorrowCall(name, "[]"+elem, call, targetName)
		return true
	}
	if stringBorrowBuiltin(name) {
		b.recordBorrowCall(name, "str", call, targetName)
		return true
	}
	elem, ok = sliceCopyElem(name)
	if ok {
		b.recordCopyCall(name, "[]"+elem, elem, call, targetName)
		return true
	}
	if stringCopyBuiltin(name) {
		b.recordCopyCall(name, "str", "u8", call, targetName)
		return true
	}
	if name == "core.send_typed" {
		b.recordActorSendCall(name, call, targetName)
		return true
	}
	if name == "core.island_reset" {
		b.recordIslandResetCall(name, call, targetName)
		return true
	}
	if sliceCopyIntoBuiltin(name) || stringCopyIntoBuiltin(name) {
		b.recordCopyIntoCall(name, call)
		return true
	}
	elem, method, ok := sliceViewElem(name)
	if ok {
		b.recordSliceViewCall(name, "[]"+elem, method, call, targetName)
		return true
	}
	valueType, method, ok := stringViewBuiltin(name)
	if ok {
		b.recordSliceViewCall(name, valueType, method, call, targetName)
		return true
	}
	return false
}

func (b *builder) recordCopyIntoCall(name string, call *frontend.CallExpr) {
	source := callArgPath(call, 0)
	destination := callArgPath(call, 1)
	overlap := b.copyIntoOverlapStatus(source, destination)
	note := fmt.Sprintf(
		("%s copies into caller-owned destination without allocation " +
			"source:%s destination:%s dest_capacity_check:normal_build overlap:%s"),
		name,
		source,
		destination,
		overlap,
	)
	op := b.addOperation(
		Operation{
			Kind:   OpCall,
			Source: sourceString(call.At),
			Inputs: callInputs(call.Args),
			Note:   note,
		},
	)
	b.addCopyLoopRangeProof(name, call, op)
}

func (b *builder) recordActorSendCall(
	name string,
	call *frontend.CallExpr,
	targetName string,
) {
	op := Operation{
		Kind:   OpActorSend,
		Source: sourceString(call.At),
		Inputs: callInputs(call.Args),
		Note:   name + " typed actor ownership transfer",
	}
	if targetName != "" {
		op.Outputs = []string{targetName}
	}
	b.addOperation(op)
	if len(call.Args) < 2 {
		return
	}
	b.recordTypedActorMovedFacts(call.Args[1], call.At)
}

func (b *builder) recordIslandResetCall(
	name string,
	call *frontend.CallExpr,
	targetName string,
) {
	inputs := callInputs(call.Args)
	outputs := []string(nil)
	if targetName != "" {
		outputs = []string{valueID(ValueLocal, targetName)}
	}
	b.addOperation(Operation{
		Kind:    OpCall,
		Source:  sourceString(call.At),
		Inputs:  inputs,
		Outputs: outputs,
		Note:    name + " advances island token epoch and consumes the source token",
	})
	if len(call.Args) == 0 {
		return
	}
	source := callArgPath(call, 0)
	if source == "" || source == "?" {
		source = "island"
	}
	sourceToken := b.islandTokenForPath(source)
	nextToken := sourceToken
	nextToken.Epoch++
	if nextToken.Epoch <= 1 {
		nextToken.Epoch = 2
	}
	if targetName != "" {
		b.rememberIslandToken(targetName, nextToken)
	}
	if sourceID, ok := b.localOrParamValueIDForExpr(call.Args[0]); ok {
		b.addFact(Fact{
			Kind:    FactMoved,
			ValueID: sourceID,
			Region:  sourceToken.IslandID,
			Source:  name + " " + sourceString(call.At),
			Reason:  "island reset consumes the source token",
		})
	}
	b.addFact(Fact{
		Kind:     FactIslandEpochAdvanced,
		IslandID: sourceToken.IslandID,
		Epoch:    nextToken.Epoch,
		BaseID:   sourceToken.BaseID,
		Source:   name + " " + sourceString(call.At),
		Reason:   "island reset advances epoch and invalidates previous references",
	})
}

func (b *builder) rememberIslandToken(name string, token islandTokenState) {
	if name == "" || token.IslandID == "" {
		return
	}
	if token.Epoch <= 0 {
		token.Epoch = 1
	}
	if token.BaseID == "" {
		token.BaseID = "token:" + islandTokenRoot(token.IslandID)
	}
	b.islandTokens[name] = token
}

func (b *builder) rememberIslandTokenAlias(name string, expr frontend.Expr) {
	if name == "" {
		return
	}
	path := exprPath(expr)
	if path == "" {
		return
	}
	token, ok := b.islandTokens[path]
	if !ok {
		return
	}
	b.rememberIslandToken(name, token)
}

func (b *builder) islandTokenForPath(path string) islandTokenState {
	if token, ok := b.islandTokens[path]; ok && token.IslandID != "" {
		return token
	}
	if path == "" || path == "?" {
		path = "island"
	}
	return islandTokenState{
		IslandID: "island:" + path,
		Epoch:    1,
		BaseID:   "token:" + path,
	}
}

func islandTokenRoot(islandID string) string {
	return strings.TrimPrefix(islandID, "island:")
}

func (b *builder) recordTypedActorMovedFacts(
	expr frontend.Expr,
	pos frontend.Position,
) {
	msgCall, ok := expr.(*frontend.CallExpr)
	if !ok || msgCall == nil {
		return
	}
	_, caseInfo, ok := plirEnumCaseConstructor(msgCall, b.types)
	if !ok {
		return
	}
	ownerIDs := b.actorTransferOwnerValueIDs(msgCall, caseInfo)
	for i, payloadType := range caseInfo.PayloadTypes {
		if i >= len(msgCall.Args) {
			break
		}
		b.recordTypedActorMovedFactsForPayload(
			msgCall.Args[i],
			payloadType,
			ownerIDs,
			pos,
		)
	}
}

func (b *builder) actorTransferOwnerValueIDs(
	call *frontend.CallExpr,
	caseInfo semantics.EnumCaseInfo,
) []string {
	var owners []string
	for i, payloadType := range caseInfo.PayloadTypes {
		if i >= len(call.Args) {
			break
		}
		if plirTypeKind(payloadType, b.types) != semantics.TypeIsland {
			continue
		}
		if id, ok := b.localOrParamValueIDForExpr(call.Args[i]); ok {
			owners = append(owners, id)
		}
	}
	return owners
}

func (b *builder) recordTypedActorMovedFactsForPayload(
	expr frontend.Expr,
	typeName string,
	ownerIDs []string,
	pos frontend.Position,
) {
	switch plirTypeKind(typeName, b.types) {
	case semantics.TypeIsland:
		if id, ok := b.localOrParamValueIDForExpr(expr); ok {
			b.addTypedActorMovedFact(id, nil, pos)
		}
	case semantics.TypeSlice:
		if len(ownerIDs) == 0 || plirExprIsExplicitCopy(expr) {
			return
		}
		if id, ok := b.localOrParamValueIDForExpr(expr); ok {
			b.addTypedActorMovedFact(id, ownerIDs, pos)
		}
	case semantics.TypeStruct:
		lit, ok := expr.(*frontend.StructLitExpr)
		if !ok {
			return
		}
		info, ok := b.types[typeName]
		if !ok {
			return
		}
		byName := make(map[string]frontend.Expr, len(lit.Fields))
		for _, field := range lit.Fields {
			byName[field.Name] = field.Value
		}
		for _, field := range info.Fields {
			if value := byName[field.Name]; value != nil {
				b.recordTypedActorMovedFactsForPayload(
					value,
					field.TypeName,
					ownerIDs,
					pos,
				)
			}
		}
	case semantics.TypeEnum:
		call, ok := expr.(*frontend.CallExpr)
		if !ok || call == nil {
			return
		}
		_, caseInfo, ok := plirEnumCaseConstructor(call, b.types)
		if !ok {
			return
		}
		for i, payloadType := range caseInfo.PayloadTypes {
			if i >= len(call.Args) {
				break
			}
			b.recordTypedActorMovedFactsForPayload(
				call.Args[i],
				payloadType,
				ownerIDs,
				pos,
			)
		}
	}
}

func (b *builder) localOrParamValueIDForExpr(expr frontend.Expr) (string, bool) {
	path := exprPath(expr)
	if path == "" {
		return "", false
	}
	for _, kind := range []ValueKind{ValueLocal, ValueParam} {
		id := valueID(kind, path)
		if _, ok := b.values[id]; ok {
			return id, true
		}
	}
	return "", false
}

func (b *builder) addTypedActorMovedFact(
	valueID string,
	uses []string,
	pos frontend.Position,
) {
	if valueID == "" || b.hasFactForValue(FactMoved, valueID) {
		return
	}
	b.addFact(Fact{
		Kind:    FactMoved,
		ValueID: valueID,
		Region:  "actor_transfer",
		Source:  "core.send_typed " + sourceString(pos),
		Reason:  "typed actor ownership transfer moved payload",
		Uses:    append([]string(nil), uses...),
	})
}

func plirEnumCaseConstructor(
	call *frontend.CallExpr,
	types map[string]*semantics.TypeInfo,
) (string, semantics.EnumCaseInfo, bool) {
	if call == nil {
		return "", semantics.EnumCaseInfo{}, false
	}
	caseName := plirCallCaseName(call.Name)
	if call.ResolvedType != "" {
		if info, ok := types[call.ResolvedType]; ok && info.Kind == semantics.TypeEnum {
			if caseInfo, ok := info.CaseMap[caseName]; ok {
				return call.ResolvedType, caseInfo, true
			}
		}
	}
	for typeName, info := range types {
		if info == nil || info.Kind != semantics.TypeEnum {
			continue
		}
		if caseInfo, ok := info.CaseMap[caseName]; ok {
			return typeName, caseInfo, true
		}
	}
	return "", semantics.EnumCaseInfo{}, false
}

func plirCallCaseName(name string) string {
	if dot := strings.LastIndex(name, "."); dot >= 0 {
		return name[dot+1:]
	}
	return name
}

func plirTypeKind(
	typeName string,
	types map[string]*semantics.TypeInfo,
) semantics.TypeKind {
	if info, ok := types[typeName]; ok && info != nil {
		return info.Kind
	}
	return semantics.TypeKind(-1)
}

func plirExprIsExplicitCopy(expr frontend.Expr) bool {
	call, ok := expr.(*frontend.CallExpr)
	if !ok || call == nil {
		return false
	}
	name := call.Name
	if target, ok := semantics.ResolveBuiltinAlias(name); ok {
		name = target
	}
	return copyBuiltin(name)
}

// walkWholeAggregateDrop materializes a drop written against a whole aggregate
// as one release per allocation the aggregate still owns. The aggregate itself
// carries no release binding: its fields took their allocations from locals,
// and the checker resolved each of those to the owner named here.
func (b *builder) walkWholeAggregateDrop(
	stmt *frontend.DropStmt,
	owners []string,
) {
	for _, owner := range owners {
		op := Operation{
			Kind:   OpRelease,
			Source: sourceString(stmt.At),
			Inputs: []string{owner},
			Note:   "drop:owned owner=" + owner + " of=" + stmt.OwnerPath,
		}
		expectedDescriptor := b.requiredReleaseDescriptorForValue(owner)
		if b.releaseLifecycleHasControlFlow() {
			expectedDescriptor = ""
		}
		if use, ok := b.terminalReleaseUseForValue(
			owner,
			ReleaseUseDrop,
			expectedDescriptor,
		); ok {
			op.ReleaseUses = []ReleaseUseV1{use}
		}
		b.addOperation(op)
	}
}
