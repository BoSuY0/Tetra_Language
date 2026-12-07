package plir

import (
	"fmt"
	"sort"
	"strconv"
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
	defer b.finishBorrowArgStatementV2(stmt)
	switch stmt.(type) {
	case *frontend.LetStmt, *frontend.AssignStmt:
		start := len(b.releaseBindings)
		defer func() {
			if b.releaseStatementBindings == nil {
				b.releaseStatementBindings = map[frontend.Stmt][]string{}
			}
			for _, binding := range b.releaseBindings[start:] {
				b.checkInoutReleaseBirthV1(stmt, binding)
				b.releaseStatementBindings[stmt] = append(
					b.releaseStatementBindings[stmt], binding.ID,
				)
			}
		}()
	}
	switch s := stmt.(type) {
	case *frontend.LetStmt:
		if b.walkCollectionEnumLocalV7(s) {
			break
		}
		if b.walkCollectionOptionalLocalV4(s) {
			break
		}
		if b.walkGlobalOwnedImageStringLetV12(s) {
			break
		}
		if b.walkOptionalEmptyRootLetV2(s) {
			break
		}
		if b.walkThrowingHeapStructCatchLetV4(s) {
			break
		}
		if b.walkThrowingOptionalCatchLetV14(s) {
			break
		}
		if b.walkOwnedSliceBranchLetV1(s) {
			break
		}
		walkTarget := s.Name
		optionalInput, optionalInjection := b.optionalCallInjectionV1(s.Value, s.Name)
		if optionalInjection {
			walkTarget = optionalInput
		}
		b.walkExpr(s.Value, walkTarget)
		index, collectionTake := s.Value.(*frontend.IndexExpr)
		if optionalInjection {
			b.addOperation(Operation{
				Kind:    OpAggregate,
				Source:  sourceString(s.At),
				Inputs:  []string{optionalInput},
				Outputs: []string{s.Name},
				Note: b.ownedStringAssemblyNoteV7(
					s.Name, []string{optionalInput}, "optional aggregate injection",
				),
			})
		} else if !exprStoresDirectlyIntoTarget(s.Value) &&
			!b.ownedStringConcatStoresTargetV16(s.Value) &&
			(!collectionTake || !b.collectionTakeExprs[index]) {
			opIndex := b.recordLocalAssignment(s.Name, s.Value, s.At)
			if !b.attachOwnedStringGuardedFrameMoveV10(opIndex, exprPath(s.Value), s.Name) {
				b.attachLocalMoveReleaseLifecycle(opIndex, exprPath(s.Value), s.Name)
			}
		}
		b.rememberLocalProofMetadata(s.Name, s.Value)
		b.rememberAliasMetadata(s.Name, s.Value)
		b.refreshOwnedStringStorageViewsV7(s.Name)
		b.defineGuardedViewLocalV3(s.Name, "let", sourceString(s.At), 0)
	case *frontend.AssignStmt:
		if b.walkClosureAggregateOverwriteV10(s) {
			return false
		}
		if b.walkGlobalOwnedImageStringReplacementV12(s) {
			return false
		}
		// checked literal loop stages its bare Island successor
		if b.walkLiteralIslandLoopAssignmentV2(s) {
			return false
		}
		if b.walkOptionalRootReplacementV2(s) {
			return false
		}
		if b.walkCollectionPutV1(s) {
			if index, ok := s.Target.(*frontend.IndexExpr); ok {
				b.recordCollectionElementStoreIfUnmarkedV4(index)
			}
			return false
		}
		if b.walkIslandOptionalReplacementV2(s) {
			return false
		}
		if b.walkIslandTryReplacementV2(s) {
			return false
		}
		if b.walkHeapEnumFrameOverwriteV10c(s) {
			return false
		}
		if b.walkAggregateReleaseOverwriteV1(s) {
			return false
		}
		if b.walkIslandFieldReplacementV2(s) {
			return false
		}
		if field, ok := s.Target.(*frontend.FieldAccessExpr); ok &&
			b.walkOwnedReleaseOverwrite(s, exprPath(field)) {
			return false
		}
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
			path := exprPath(field)
			if _, owned := b.releaseBindingForValue(exprPath(s.Value)); owned &&
				plirOwnedAllocationSliceType(b.typeNameForValuePath(path)) {
				index := b.recordLocalAssignmentPath(path, exprPath(s.Value), s.At)
				b.attachLocalMoveReleaseLifecycle(index, exprPath(s.Value), path)
			} else {
				_, call := wrappedCallExpr(s.Value)
				root, _, _ := strings.Cut(path, ".")
				if !call || b.isGlobalName(root) || b.frameIsReleaseQuarantinedV1() {
					b.recordFieldAssignment(field, s.Value, s.At)
				}
			}
		}
	case *frontend.ReturnStmt:
		if !b.walkOwnedStringReturnV16(s.Value) {
			b.walkExpr(s.Value, "$return")
		}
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
			binding := b.releaseBindingByID[use.BindingID]
			if binding.TypeName == "island" &&
				!releaseOperationValueMatches(binding.ValueID, input) {
				// Preserve the written alias and the exact owner it transfers.
				// The physical return verifier must prove the same capability.
				op.Inputs = append(op.Inputs, binding.ValueID)
			} else if b.sumPayloadReleaseAliasV1(input, binding) {
				// A payload binder is the leaf it was lent: return that
				// leaf's own owned value, as a drop through it does.
				op.Inputs = []string{binding.ValueID}
			}
			b.attachCheckedSumPayloadReturnInputV3(&op, input, binding)
		}
		escapeUses, escapePaths := b.aggregateEscapeReleaseUses(s.Value)
		op.Inputs = append(op.Inputs, escapePaths...)
		op.ReleaseUses = append(op.ReleaseUses, escapeUses...)
		inlineUses, inlinePaths := b.aggregatePathReleaseUsesV1("$return")
		op.Inputs = append(op.Inputs, inlinePaths...)
		op.ReleaseUses = append(op.ReleaseUses, inlineUses...)
		b.attachInoutReturnReleaseV1(&op)
		b.checkManagedBackingReturn(&op, input)
		b.replayDeferredReleaseExitV2(&op)
		b.addOperation(op)
		b.rememberReleaseCleanupPointV1(stmt)
		// A return leaves the function: the block that holds it has no
		// fallthrough successor, so no enclosing join or loop backedge may be
		// drawn from it.
		return true
	case *frontend.ThrowStmt:
		b.walkExpr(s.Value, "$throw")
		input := exprPath(s.Value)
		scalarThrow := b.throwingOwnedErrorScalarThrowV14(s.Value)
		if scalarThrow {
			input = throwingOwnedErrorScalarThrowInputV14(input)
		} else if _, call := wrappedCallExpr(s.Value); call {
			if binding, exists := b.releaseBindingForValue("$throw"); exists {
				input = binding.ValueID
			} else if input == "" {
				input = valueID(ValueLocal, "$throw")
			}
		}
		op := Operation{
			Kind:               OpThrow,
			Source:             sourceString(s.At),
			Inputs:             []string{input},
			GuardedThrowCaseV3: b.checkedGuardedThrowCaseV3(s.Value),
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
		escapeUses, escapePaths := b.aggregateEscapeReleaseUses(s.Value)
		op.Inputs = append(op.Inputs, escapePaths...)
		op.ReleaseUses = append(op.ReleaseUses, escapeUses...)
		// A scalar case of an owned error enum births no `$throw` leaf, so
		// the leaf binding of an owned throw on another path is not its own.
		if !scalarThrow {
			inlineUses, inlinePaths := b.aggregatePathReleaseUsesV1("$throw")
			op.Inputs = append(op.Inputs, inlinePaths...)
			op.ReleaseUses = append(op.ReleaseUses, inlineUses...)
		}
		b.replayDeferredReleaseExitV2(&op)
		b.addOperation(op)
		b.rememberReleaseCleanupPointV1(stmt)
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
		if b.walkClosureAggregateDropV10(s) {
			return false
		}
		if b.walkOwnedStringGuardedDropV10(s) {
			return false
		}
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
		if binding, bound := b.releaseBindingForValue(input); bound &&
			!releaseOperationValueMatches(binding.ValueID, input) {
			input = binding.ValueID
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
		terminated := b.walkLoopTransfer(loop, loopTransferBreak)
		b.rememberReleaseCleanupPointV1(stmt)
		return terminated
	case *frontend.ContinueStmt:
		terminated := b.walkLoopTransfer(loop, loopTransferContinue)
		b.rememberReleaseCleanupPointV1(stmt)
		return terminated
	case *frontend.IfStmt:
		return b.walkIfStmt(s, loop)
	case *frontend.IfLetStmt:
		return b.walkIfLetStmt(s, loop)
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
		return b.walkMatchStmt(s, loop)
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
		if b.registerDeferredReleaseV2(s) {
			break
		}
		if b.registerConditionalDeferredOwnedSliceV1(s) {
			break
		}
		if !b.isDirectDeferredOwnedDropBodyV1(s.Body) {
			b.walkBlock(s.Body)
		}
	}
	return false
}

func (b *builder) isDirectDeferredOwnedDropBodyV1(stmts []frontend.Stmt) bool {
	if b == nil || len(stmts) == 0 {
		return false
	}
	for _, stmt := range stmts {
		drop, ok := stmt.(*frontend.DropStmt)
		if !ok {
			return false
		}
		paths := b.deferredOwnedDropPathsV1(drop)
		if len(paths) == 0 {
			return false
		}
		for _, path := range paths {
			binding, bound := b.releaseBindingForValue(path)
			if !bound || !plirOwnedAllocationSliceType(binding.TypeName) {
				return false
			}
		}
	}
	return true
}

func (b *builder) deferredOwnedDropPathsV1(drop *frontend.DropStmt) []string {
	if b == nil || drop == nil {
		return nil
	}
	if owners := b.fn.AggregateDropOwners[drop]; len(owners) != 0 {
		return append([]string(nil), owners...)
	}
	path := drop.OwnerPath
	if path == "" {
		path = exprPath(drop.Value)
	}
	if path == "" {
		return nil
	}
	return []string{path}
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
	deferredFrameV2 := b.beginDeferredReleaseFrameV2(loop)
	previousDefinitions := b.snapshotGuardedViewDefinitionsV3()
	defer func() { b.guardedViewDefinitionsV3 = previousDefinitions }()
	terminated := false
	for _, stmt := range stmts {
		if b.walkStmtInLoop(stmt, loop) {
			terminated = true
			break
		}
	}
	b.endDeferredReleaseFrameV2(deferredFrameV2, terminated)
	if !terminated && len(stmts) != 0 {
		b.rememberReleaseCleanupPointV1(stmts[0])
	}
	return terminated
}

const (
	loopTransferBreak    = "break"
	loopTransferContinue = "continue"
)

// walkLoopTransfer materializes the CFG edge a break or continue takes.
//
// The edge is drawn wherever the statement sits inside a loop this builder gave
// targets to, which is now every while body and every for-range body, numeric
// and collection alike. Inside a catch arm loop is still nil: that construct
// keeps its own opaque OpControlFlowBoundary, so a transfer out of it is
// covered by the boundary rather than by an edge. Drawing an edge out of a
// block whose loop targets this builder never created would claim a transfer
// the IR cannot express, and reporting termination there would delete a
// fallthrough that the sibling arms still take.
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
	b.replayDeferredLoopTransferV2(loop)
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
	if len(s.Else) > 0 || b.ownsInoutReleaseV1() {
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
	branchRelease := b.snapshotReleaseBindingsV1()
	thenTerminated := b.walkBlockInLoop(s.Then, loop)
	if proof != nil {
		b.popActiveProof()
	}
	thenEnd := b.current
	thenCleanup := b.currentReleaseCleanupPointV1()
	thenState := b.snapshotLocalProofState()
	thenRelease := b.snapshotReleaseBindingsV1()
	// A branch that already returned, threw, broke or continued never reaches
	// the join, so the structural fallthrough edge would give the join an
	// incoming path the program cannot take.
	if !thenTerminated {
		b.addEdge(thenEnd, joinBlock)
	}
	elseState := branchState
	// With no else arm the condition block falls through to the join, so the
	// path that skips the then arm carries the state as it was at the branch.
	elseRelease := branchRelease
	elseTerminated := false
	elseCleanup := releaseCleanupPointV1{}
	if elseBlock != "" {
		b.restoreLocalProofState(branchState)
		// The arms are alternatives, so the else arm starts from the release
		// state at the branch and not from whatever the then arm released.
		b.restoreReleaseBindingsV1(branchRelease)
		b.current = elseBlock
		elseTerminated = b.walkBlockInLoop(s.Else, loop)
		elseEnd := b.current
		elseCleanup = b.currentReleaseCleanupPointV1()
		elseState = b.snapshotLocalProofState()
		elseRelease = b.snapshotReleaseBindingsV1()
		if !elseTerminated {
			b.addEdge(elseEnd, joinBlock)
		}
	}
	b.recordReleaseArmCleanupPointsV1(s, thenCleanup, elseCleanup)
	b.current = joinBlock
	b.mergeLocalProofState(thenState, elseState)
	reaching := []releaseBindingsAtBranchV1(nil)
	if !thenTerminated {
		reaching = append(reaching, thenRelease)
	}
	if !elseTerminated {
		reaching = append(reaching, elseRelease)
	}
	b.mergeReleaseBindingsV1(branchRelease, reaching)
	// Without an else branch the condition block already falls through to the
	// join, so the statement after the if stays reachable. With one, the if
	// only terminates the stream when both branches do.
	return elseBlock != "" && thenTerminated && elseTerminated
}

// walkIfLetStmt materializes the if-let branch CFG and reports whether the
// statement after it is still reachable through it.
//
// An if-let is a two-arm branch on whether the pattern matched: the then arm
// runs with the payload bound to a name, the else arm runs without it. That is
// the shape walkIfStmt already materializes, so the arms get the same save,
// restore and merge of the local proof state and of the release bindings, and
// loop is threaded down so that a break or continue written inside an arm
// edges to the enclosing loop rather than falling through to the join.
//
// Until now the whole statement was covered by a single opaque boundary
// operation. That was honest -- the CFG did not describe the program -- but it
// also meant every release proof refused the function on sight, which put an
// allocation released inside an if-let arm out of reach of all of them.
// Materializing the arms is what lets those proofs read the shape at all; it
// does not by itself decide that any particular shape is legal.
func (b *builder) walkIfLetStmt(s *frontend.IfLetStmt, loop *loopTargets) bool {
	b.walkExpr(s.Value, s.ValueLocal)
	b.bindAggregatePathAliasesV1(s.Name, exprPath(s.Value)+".value")
	b.bindCheckedSumPayloadArmV3(b.fn.SumPayloadIfLetMovesV3[s])
	var outputs []string
	if obs := b.nominalOptionalV4.TakenObservation; obs != nil && s == obs.Guard {
		outputs = []string{s.Name}
	}
	b.addOperation(
		Operation{
			Kind:    OpGuard,
			Source:  sourceString(s.At),
			Inputs:  []string{exprPath(s.Value)},
			Outputs: outputs,
			Note:    exprPath(s.Value),
		},
	)
	guardOperation := b.ops[len(b.ops)-1].ID
	testBlock := b.current
	thenBlock := b.newBlock("if_let_then", s.At, false)
	elseBlock := ""
	joinBlock := b.newBlock("if_let_join", s.At, false)
	b.addEdge(testBlock, thenBlock)
	if len(s.Else) > 0 {
		elseBlock = b.newBlock("if_let_else", s.At, false)
		b.addEdge(testBlock, elseBlock)
	} else {
		b.addEdge(testBlock, joinBlock)
	}
	branchState := b.snapshotLocalProofState()
	branchRelease := b.snapshotReleaseBindingsV1()
	previousGuardedIfLet := b.guardedViewIfLetV3
	b.guardedViewIfLetV3 = b.checkedGuardedViewIfLetContextV3(s, guardOperation, thenBlock)
	previousDefinitions := b.snapshotGuardedViewDefinitionsV3()
	b.defineGuardedViewLocalV3(s.Name, "if_let", sourceString(s.At), 0)
	b.bindGuardedViewPatternDefinitionsV3(s.Pattern, sourceString(s.At))
	b.current = thenBlock
	thenTerminated := b.walkBlockInLoop(s.Then, loop)
	b.guardedViewDefinitionsV3 = previousDefinitions
	b.guardedViewIfLetV3 = previousGuardedIfLet
	thenEnd := b.current
	thenState := b.snapshotLocalProofState()
	thenRelease := b.snapshotReleaseBindingsV1()
	// A branch that already returned, threw, broke or continued never reaches
	// the join, so the structural fallthrough edge would give the join an
	// incoming path the program cannot take.
	if !thenTerminated {
		b.addEdge(thenEnd, joinBlock)
	}
	elseState := branchState
	// With no else arm the test block falls through to the join, so the path
	// that skips the then arm carries the state as it was at the branch.
	elseRelease := branchRelease
	elseTerminated := false
	if elseBlock != "" {
		b.restoreLocalProofState(branchState)
		// The arms are alternatives, so the else arm starts from the release
		// state at the branch and not from whatever the then arm released.
		b.restoreReleaseBindingsV1(branchRelease)
		b.current = elseBlock
		elseTerminated = b.walkBlockInLoop(s.Else, loop)
		elseEnd := b.current
		elseState = b.snapshotLocalProofState()
		elseRelease = b.snapshotReleaseBindingsV1()
		if !elseTerminated {
			b.addEdge(elseEnd, joinBlock)
		}
	}
	b.current = joinBlock
	b.mergeLocalProofState(thenState, elseState)
	reaching := []releaseBindingsAtBranchV1(nil)
	if !thenTerminated {
		reaching = append(reaching, thenRelease)
	}
	if !elseTerminated {
		reaching = append(reaching, elseRelease)
	}
	b.mergeReleaseBindingsV1(branchRelease, reaching)
	// Without an else arm the test block already falls through to the join, so
	// the statement after the if-let stays reachable. With one, the if-let only
	// terminates the stream when both arms do.
	return elseBlock != "" && thenTerminated && elseTerminated
}

// walkMatchStmt materializes the match CFG and reports whether the statement
// after the match is still reachable through it.
//
// A match is a chain of tests sharing one join. The scrutinee is evaluated once,
// in the block the match started in. Each case then gets a test block reached
// only after every earlier pattern failed, and a body block entered when its
// own pattern -- and its guard, when it carries one -- accepted. Every body that
// runs to its end edges to the join, and the join merges what those bodies agree
// on, exactly as the two arms of an if do.
//
// The edge out of the last test is what decides whether the join is honest. A
// match that always enters an arm cannot reach it, so drawing that edge would
// hand the join a path the program never takes and make every owner released in
// the arms look as if it escaped them unreleased. A match that can fall past its
// last test does take that path, and the edge is what keeps a leak there
// visible. semantics.MatchStatementIsClosedV1 answers that question for both
// this builder and the semantic carve-outs, so the two cannot disagree.
// matchStatementIsClosedV1 is the builder's one route to the closedness
// answer, so the CFG it draws and the cleanup plan walked beside it cannot
// disagree about whether a match can fall past its last test.
func (b *builder) matchStatementIsClosedV1(s *frontend.MatchStmt) bool {
	if b == nil {
		return false
	}
	return semantics.MatchStatementIsClosedV1(
		s,
		b.types,
		b.fn.Module,
		b.fn.Imports,
	)
}

func (b *builder) walkMatchStmt(s *frontend.MatchStmt, loop *loopTargets) bool {
	b.walkExpr(s.Value, s.ScrutineeLocal)
	scrutinee := b.matchScrutineeReleasePathV18(s)
	joinBlock := b.newBlock("match_join", s.At, false)
	branchState := b.snapshotLocalProofState()
	branchRelease := b.snapshotReleaseBindingsV1()
	closed := b.matchStatementIsClosedV1(s)
	armStates := []localProofState(nil)
	reaching := []releaseBindingsAtBranchV1(nil)
	reachesJoin := false
	testBlock := b.current
	armPoints := []releaseCleanupPointV1(nil)
	fallPoint := releaseCleanupPointV1{}
	for index := range s.Cases {
		matchCase := &s.Cases[index]
		// Each test is reached only after the tests above it failed, so it
		// starts from the state at the match and not from a sibling arm.
		b.current = testBlock
		b.restoreLocalProofState(branchState)
		b.restoreReleaseBindingsV1(branchRelease)
		b.walkExpr(matchCase.Guard, "")
		// A guard operation is the branch test itself, so it belongs only where
		// control can still go two ways. The last arm of a closed match is not
		// a test: everything that reached it enters it, which is exactly why
		// its block gets no fall-through edge below. Emitting a guard there
		// would describe a choice the CFG does not have, and every proof that
		// reads guards would have to carve out the difference.
		caseTestOperation := ""
		if index+1 < len(s.Cases) || !closed {
			b.addOperation(
				Operation{
					Kind:   OpGuard,
					Source: sourceString(matchCase.At),
					Inputs: []string{scrutinee},
					Note:   scrutinee,
				},
			)
			caseTestOperation = b.ops[len(b.ops)-1].ID
		}
		// Same guard as walkWhileStmt's: a guard is an expression, and an
		// expression can now leave the walk in a different block than it
		// started in. Every edge out of the test leaves from where the test
		// finished.
		testEnd := b.current
		bodyBlock := b.newBlock("match_case", matchCase.At, false)
		b.addEdge(testEnd, bodyBlock)
		nextTest := ""
		switch {
		case index+1 < len(s.Cases):
			nextTest = b.newBlock("match_test", s.Cases[index+1].At, false)
			b.addEdge(testEnd, nextTest)
		case !closed && b.ownsInoutReleaseV1():
			// The path past the last test needs a block of its own, so an
			// inout owner moved out in an arm can be retired on it.
			fall := b.newBlock("match_else", s.At, false)
			b.addEdge(testEnd, fall)
			b.current = fall
			fallPoint = b.currentReleaseCleanupPointV1()
			b.addEdge(fall, joinBlock)
			armStates = append(armStates, branchState)
			reaching = append(reaching, branchRelease)
			reachesJoin = true
		case !closed:
			b.addEdge(testEnd, joinBlock)
			armStates = append(armStates, branchState)
			reaching = append(reaching, branchRelease)
			reachesJoin = true
		}
		b.current = bodyBlock
		b.bindSumPatternReleaseAliasesV1(
			matchCase.Pattern,
			scrutinee,
			b.typeNameForValuePath(scrutinee),
		)
		b.bindCheckedSumPayloadArmV3(b.fn.SumPayloadMatchMovesV3[matchCase])
		b.checkedGuardedViewPatternAliasesForCaseV3(s, matchCase, bodyBlock, caseTestOperation)
		previousDefinitions := b.snapshotGuardedViewDefinitionsV3()
		b.bindGuardedViewPatternDefinitionsV3(matchCase.Pattern, sourceString(matchCase.At))
		terminated := b.walkBlockInLoop(matchCase.Body, loop)
		b.guardedViewDefinitionsV3 = previousDefinitions
		armPoints = append(armPoints, b.currentReleaseCleanupPointV1())
		if !terminated {
			b.addEdge(b.current, joinBlock)
			armStates = append(armStates, b.snapshotLocalProofState())
			reaching = append(reaching, b.snapshotReleaseBindingsV1())
			reachesJoin = true
		}
		testBlock = nextTest
	}
	if len(s.Cases) == 0 {
		// A match with no arms tests nothing and falls straight through.
		b.addEdge(testBlock, joinBlock)
		armStates = append(armStates, branchState)
		reaching = append(reaching, branchRelease)
		reachesJoin = true
	}
	if len(s.Cases) != 0 && !closed {
		armPoints = append(armPoints, fallPoint)
	}
	b.recordReleaseArmCleanupPointsV1(s, armPoints...)
	b.current = joinBlock
	b.mergeLocalProofStatesV1(armStates, branchState)
	b.mergeReleaseBindingsV1(branchRelease, reaching)
	// The statement after the match is unreachable exactly when no arm and no
	// fall-through reaches the join.
	return !reachesJoin
}

func (b *builder) walkWhileStmt(s *frontend.WhileStmt) {
	loopRelease := b.snapshotReleaseBindingsV1()
	preheader := b.current
	loopCurrent, hasLoopCurrent := b.checkedLoopCurrentOwnerCandidateV1(s)
	if hasLoopCurrent {
		if err := b.beginLoopCurrentOwnerPhiV1(loopCurrent, preheader); err != nil {
			b.setReleaseError("plir: loop-current entry: %v", err)
			return
		}
	}
	header := b.newBlock("while_header", s.At, false)
	body := b.newBlock("while_body", s.At, false)
	after := b.newBlock("while_after", s.At, false)
	b.addEdge(preheader, header)
	b.current = header
	b.walkExpr(s.Cond, "")
	// Walking an expression can now move the current block: a match expression
	// is materialized rather than standing behind an opaque boundary, so it
	// leaves the walk in its own join. Today's grammar cannot put the block
	// form of one in a while condition, so this is a guard against a
	// dependency rather than a fix for a shape that exists -- but the guard
	// costs one local and the dependency would be silent, producing a header
	// whose two exits leave from a block the condition never finished in.
	// The preheader edge and the backedge still target the entry, because that
	// is where the condition starts over.
	test := b.current
	condOp := b.addOperation(
		Operation{
			Kind:   OpGuard,
			Source: sourceString(s.At),
			Inputs: []string{exprPath(s.Cond)},
			Note:   exprPath(s.Cond),
		},
	)
	if hasLoopCurrent {
		b.loopCurrentOwnerPhiV1.HeaderBlock = header
		b.loopCurrentOwnerPhiV1.GuardOpID = condOp.ID
		b.loopCurrentOwnerPhiV1.BodyBlock = body
		b.loopCurrentOwnerPhiV1.AfterBlock = after
	}
	b.addEdge(test, body)
	b.addEdge(test, after)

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
		if hasLoopCurrent {
			if err := b.finishLoopCurrentOwnerBodyV1(loopCurrent); err != nil {
				b.setReleaseError("plir: loop-current body: %v", err)
				return
			}
		}
		b.addEdge(b.current, header)
	}
	b.current = after
	b.restoreLoopEntryReleaseBindingsV1(loopRelease)
	if hasLoopCurrent {
		b.restoreLoopCurrentOwnerAfterV1()
	}
	for _, proof := range proofs {
		b.zeroLocals[proof.IndexName] = false
	}
}

// walkNumericForRangeStmt materializes `for i in start..<end` as a real loop.
//
// The two bounds are evaluated once, in the preheader, which is where the
// program evaluates them: a numeric range loop re-reads neither end. The header
// then carries the one test the loop performs and edges to the body and to the
// block after the loop, so the body sits under a guard and break and continue
// inside it have somewhere to go.
//
// What this replaces is an opaque boundary operation that stood for the whole
// construct. Under that boundary an owner born and released inside one
// iteration was indistinguishable from an owner carried across iterations, so
// the quarantine had to refuse both. With the CFG drawn, the block-local and
// branch-diamond proofs read the body the same way they read a while body.
func (b *builder) walkNumericForRangeStmt(s *frontend.ForRangeStmt) {
	loopRelease := b.snapshotReleaseBindingsV1()
	b.walkExpr(s.Start, "")
	b.walkExpr(s.End, s.EndLocal)
	indexID := b.addLoopIndex(s)
	preheader := b.current
	header := b.newBlock("for_header", s.At, false)
	body := b.newBlock("for_body", s.At, false)
	after := b.newBlock("for_after", s.At, false)
	b.addEdge(preheader, header)
	b.current = header
	b.addOperation(
		Operation{
			Kind:   OpGuard,
			Source: sourceString(s.At),
			Inputs: []string{indexID},
			Note:   numericForRangeConditionV1(s),
		},
	)
	b.addEdge(header, body)
	b.addEdge(header, after)
	b.current = body
	// The backedge is a real transfer only when the body can fall out of its
	// last statement, exactly as in a while loop.
	if !b.walkBlockInLoop(
		s.Body,
		&loopTargets{header: header, after: after},
	) {
		b.addEdge(b.current, header)
	}
	b.current = after
	b.restoreLoopEntryReleaseBindingsV1(loopRelease)
}

// numericForRangeConditionV1 spells the header test the loop performs. The
// upper bound is named by the hidden local the frontend evaluates it into when
// it has one, and by its source path otherwise.
func numericForRangeConditionV1(s *frontend.ForRangeStmt) string {
	index := s.IndexLocal
	if index == "" {
		index = s.Name
	}
	end := exprPath(s.End)
	if end == "" {
		end = s.EndLocal
	}
	if index == "" || end == "" {
		return "range: " + sourceString(s.At)
	}
	return index + " < " + end
}

func (b *builder) walkForRangeStmt(s *frontend.ForRangeStmt) {
	if s.Iterable == nil {
		b.walkNumericForRangeStmt(s)
		return
	}
	b.walkExpr(s.Iterable, s.IterableLocal)
	loopRelease := b.snapshotReleaseBindingsV1()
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
	// The collection range loop already had real header, body and after blocks;
	// what it lacked was loop targets, so a break or continue inside the body
	// drew no edge at all. It draws one now, which is what lets the release
	// proofs read this body instead of the quarantine having to refuse it.
	if !b.walkBlockInLoop(
		s.Body,
		&loopTargets{header: header, after: after},
	) {
		b.addEdge(b.current, header)
	}
	b.current = after
	b.restoreLoopEntryReleaseBindingsV1(loopRelease)
	b.rememberReleaseCleanupPointV1(s)
}

func (b *builder) walkExpr(expr frontend.Expr, targetName string) {
	if expr == nil {
		return
	}
	if b.walkSendTypedOwnedV2(expr, targetName) {
		return
	}
	if b.walkSumAggregateV1(expr, targetName) {
		return
	}
	switch e := expr.(type) {
	case *frontend.CallExpr:
		if semantics.IsFutureCombinator(e.Name) {
			for _, arg := range e.Args {
				b.walkExpr(arg, "")
			}
			target := runtimeabi.ActorFutureSelectSymbol
			if e.Name == "core.join_all" {
				target = runtimeabi.ActorFutureWaitSymbol
			}
			op := Operation{
				Kind: OpCall, Source: sourceString(e.At), CallTarget: target,
				CallDispatch: CallDispatchExternal,
			}
			if targetName != "" {
				op.Outputs = []string{targetName}
			}
			start := len(b.ops)
			b.addOperation(op)
			b.bindAsyncSuspendPointV1(start)
			break
		}
		if (e.Name == "core.start_async" || e.Name == semantics.ScopedThreadStart) && len(e.Args) == 2 {
			if call, ok := e.Args[1].(*frontend.CallExpr); ok {
				b.walkExpr(e.Args[0], "")
				for _, arg := range call.Args {
					b.walkExpr(arg, "")
				}
				target := runtimeabi.ActorFutureStartSymbol
				if e.Name == semantics.ScopedThreadStart {
					target = runtimeabi.ActorThreadStartSymbol
				}
				op := Operation{
					Kind: OpCall, Source: sourceString(e.At), CallTarget: target,
					CallDispatch: CallDispatchExternal,
				}
				if targetName != "" {
					op.Outputs = []string{targetName}
				}
				b.addOperation(op)
				break
			}
		}
		e = b.walkConsumeArgTemporariesV2(e)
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
				b.bindGuardedViewAllocationOwnerV3(opStart, name, e)
				b.attachCallReleaseLifecycle(
					b.releaseCallOperationIndex(opStart, targetName),
					e,
					targetName,
					name,
				)
				return
			}
		} else if b.recordBuiltinCall(name, e, targetName) {
			b.bindGuardedViewAllocationOwnerV3(opStart, name, e)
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
			Kind:   OpCall,
			Source: sourceString(e.At),
			Inputs: callInputs(e.Args),
			CallArgDirectLocalsV2: b.guardedConsumeCallArgDirectLocalsV2(
				callTarget, dispatch, e.Args,
			),
			GuardedCallExplicitV2: b.guardedConsumeCallExplicitV2(callTarget, dispatch, e.Args),
			NamedNestedIslandV12:  b.namedNestedIslandConsumedSourceV12(e, callTarget, dispatch),
			CallDispatch:          dispatch,
			CallTarget:            callTarget,
			Note:                  note,

			ConsumeArgTemporariesV2: b.consumeArgTemporaryNamesV2(e.Args),
		}
		if targetName != "" {
			op.Outputs = []string{b.ensureCallResultValue(targetName, name, e.At)}
		}
		opIndex := len(b.ops)
		b.addOperation(op)
		b.attachCallReleaseLifecycle(opIndex, e, targetName, name)
	case *frontend.BinaryExpr:
		if b.walkOwnedStringConcatV12(e, targetName) {
			break
		}
		if e.Op == frontend.TokenAmpAmp || e.Op == frontend.TokenPipePipe {
			b.walkShortCircuitBinaryV1(e)
			break
		}
		b.walkExpr(e.Left, "")
		b.walkExpr(e.Right, "")
	case *frontend.UnaryExpr:
		b.walkExpr(e.X, "")
	case *frontend.TryExpr:
		if b.walkBorrowedStringTryV10(e, targetName) {
			break
		}
		if b.walkBorrowArgTemporaryTryV2(e, targetName) {
			break
		}
		if b.walkConsumeArgTemporaryTryV2(e, targetName) {
			break
		}
		if b.walkThrowingOwnedSliceTryV2(e, targetName) {
			break
		}
		if b.walkThrowingHeapSumFrameTryV12(e, targetName) {
			break
		}
		if b.walkThrowingSingleHeapSumTryV3(e, targetName) {
			break
		}
		if !b.walkScalarThrowingConsumedParamTryV3(e, targetName) {
			b.walkThrowingAggregateTryV1(e, targetName)
		}
	case *frontend.AwaitExpr:
		start := len(b.ops)
		if b.fn.FutureWaitTypes[e] != "" {
			b.walkExpr(e.X, "")
			op := Operation{
				Kind: OpCall, Source: sourceString(e.At), CallTarget: runtimeabi.ActorFutureWaitSymbol,
				CallDispatch: CallDispatchExternal,
			}
			if input := exprPath(e.X); input != "" {
				op.Inputs = []string{input}
			}
			if targetName != "" {
				op.Outputs = []string{targetName}
			}
			b.addOperation(op)
		} else {
			b.walkExpr(e.X, targetName)
		}
		b.bindAsyncSuspendPointV1(start)
	case *frontend.StructLitExpr:
		fieldTargets := b.structLiteralAllocationFieldTargets(e, targetName)
		inputs := make([]string, 0, len(e.Fields))
		for _, field := range e.Fields {
			fieldTarget := b.returnFieldCopyTargetV15(field.Value, fieldTargets[field.Name])
			b.walkExpr(field.Value, fieldTarget)
			b.bindAggregateExpressionAliasesV1(targetName+"."+field.Name, field.Value)
			input := exprPath(field.Value)
			input = b.ownedStringAggregateInputV7(input, targetName+"."+field.Name)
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
					Note:    b.ownedStringAssemblyNoteV7(targetName, inputs, "struct aggregate"),
				},
			)
		}
	case *frontend.IndexExpr:
		if b.walkCollectionTakeV1(e, targetName) {
			break
		}
		b.walkExpr(e.Base, "")
		b.walkExpr(e.Index, "")
		op := b.addOperation(Operation{
			Kind:   OpIndexLoad,
			Source: sourceString(e.At),
			Inputs: []string{exprPath(e.Base), exprPath(e.Index)},

			CollectionElementReadV2: b.collectionElementReadV2(e),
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
		b.walkMatchExprV1(e)
	case *frontend.CatchExpr:
		b.walkCatchExprV1(e)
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

func (b *builder) guardedConsumeCallArgDirectLocalsV2(
	target string, dispatch CallDispatch, args []frontend.Expr,
) []string {
	if dispatch != CallDispatchDirect || b == nil {
		return nil
	}
	sig, found := b.funcs[target]
	if !found || len(sig.ParamTypes) != len(args) ||
		len(sig.ParamTypes) != len(sig.ParamOwnership) {
		return nil
	}
	guarded := false
	for index, typeName := range sig.ParamTypes {
		if sig.ParamOwnership[index] != "consume" {
			continue
		}
		leaves, supported := semantics.OwnedReleaseGuardedLeavesV2(typeName, b.types)
		if !supported {
			continue
		}
		for _, leaf := range leaves {
			if leaf.TypeName == "island" &&
				(b.fn.ExplicitMemoryRuntimeV2 &&
					semantics.IslandConsumedGuardChainV2(typeName, leaf, b.types) ||
					!b.fn.ExplicitMemoryRuntimeV2 && len(leaf.Guards) == 2) {
				guarded = true
			}
		}
	}
	if !guarded {
		return nil
	}
	direct := make([]string, len(args))
	for index, arg := range args {
		if ident, ok := arg.(*frontend.IdentExpr); ok && ident != nil {
			direct[index] = ident.Name
		}
	}
	return direct
}

// The call owns its result only on the success edge. The error block mirrors
// try's propagated return in lowering; it never reads the result outputs.
func (b *builder) walkThrowingAggregateTryV1(
	e *frontend.TryExpr, targetName string,
) {
	call, direct := e.X.(*frontend.CallExpr)
	if !direct || call == nil || b.frameIsReleaseQuarantinedV1() {
		b.walkExpr(e.X, targetName)
		return
	}
	sig, found := b.funcSigForReleaseCall(call, call.Name)
	if !found || sig.ThrowsType == "" || !b.fn.CanonicalAggregateReleaseV1 {
		b.walkExpr(e.X, targetName)
		return
	}
	leaves, supported := semantics.OwnedReleaseLeavesV2(sig.ReturnType, b.types)
	nestedIslandSum := false
	if !supported || len(leaves) == 0 {
		if _, sumSupported := semantics.OwnedReleaseSumLeavesV2(sig.ReturnType, b.types); sumSupported {
			if guarded, guardedSupported := semantics.OwnedReleaseGuardedLeavesV2(
				sig.ReturnType, b.types); guardedSupported {
				for _, leaf := range guarded {
					nestedIslandSum = nestedIslandSum ||
						leaf.TypeName == "island" && len(leaf.Guards) > 1
				}
			}
		}
	}
	if (!supported || len(leaves) == 0) && !nestedIslandSum ||
		plirOwnedAllocationSliceType(sig.ReturnType) {
		b.walkExpr(e.X, targetName)
		return
	}
	if !sig.ReleaseContractLocal || sig.ReleaseLifecycleUnsupported != "" ||
		sig.ReturnReleaseDescriptor == nil {
		b.setReleaseError("plir: throwing aggregate try lacks authenticated result descriptor")
		return
	}
	if nestedIslandSum {
		if _, supported := b.conditionalIslandResultLeavesV2(
			sig.ReturnType, sig.ReturnReleaseDescriptor.DescriptorID); !supported {
			b.setReleaseError("plir: throwing nested sum try lacks guarded result descriptor")
			return
		}
	}
	start := len(b.ops)
	b.walkExpr(call, targetName)
	if b.releaseErr != nil {
		return
	}
	if len(b.ops) <= start {
		b.setReleaseError("plir: throwing aggregate try has no call operation")
		return
	}
	op := b.ops[len(b.ops)-1]
	if op.Kind != OpCall || op.CallDispatch != CallDispatchDirect ||
		op.CallNoUnwind || op.CallTarget == "" || op.Block != b.current {
		b.setReleaseError("plir: throwing aggregate try lacks direct throwing call")
		return
	}
	callBlock := b.current
	errorBlock := b.newBlock("try_error", e.At, false)
	successBlock := b.newBlock("try_success", e.At, false)
	b.addEdge(callBlock, errorBlock)
	b.addEdge(callBlock, successBlock)
	b.current = errorBlock
	b.addOperation(Operation{
		Kind:   OpThrow,
		Source: sourceString(e.At),
		Inputs: []string{"$try_error"},
	})
	b.current = successBlock
}

// The scalar success result is not an owner. The call consumes its checked
// aggregate argument before either continuation; the propagated error path
// therefore cannot read or release a success-only result.
func (b *builder) walkScalarThrowingConsumedParamTryV3(
	e *frontend.TryExpr, targetName string,
) bool {
	if b.walkScalarThrowingHeapConsumeTryV3(e, targetName) {
		return true
	}
	if b == nil || e == nil || b.frameIsReleaseQuarantinedV1() {
		return false
	}
	call, ok := e.X.(*frontend.CallExpr)
	if !ok || call == nil {
		return false
	}
	sig, found := b.funcSigForReleaseCall(call, call.Name)
	if !found || sig.ThrowsType == "" || sig.ReturnType != "i32" ||
		len(sig.ParamOwnership) == 0 || sig.ParamOwnership[0] != "consume" {
		return false
	}
	root, direct, _, valid := b.nestedConsumedScalarTrySourceV3(e, targetName)
	if !valid || direct != call {
		b.setReleaseError(
			"plir: scalar throwing consumed-parameter try lacks exact checked direct source",
		)
		return true
	}
	start := len(b.ops)
	b.walkExpr(call, targetName)
	if b.releaseErr != nil {
		return true
	}
	if len(b.ops) != start+1 {
		b.setReleaseError("plir: scalar throwing consumed-parameter try has no unique call")
		return true
	}
	op := b.ops[start]
	if op.Kind != OpCall || op.CallDispatch != CallDispatchDirect ||
		op.CallNoUnwind || op.CallTarget != call.Name || op.Block != b.current ||
		len(op.Outputs) != 1 || op.Outputs[0] != valueID(ValueLocal, targetName) ||
		len(op.CallArgDirectLocalsV2) != 2 ||
		op.CallArgDirectLocalsV2[0] != root.Name {
		b.setReleaseError(
			"plir: scalar throwing consumed-parameter try lost direct call or result origin",
		)
		return true
	}
	wantConsumes := 0
	if _, held := root.Value.(*frontend.CallExpr); held {
		wantConsumes = 2
	}
	if count, general := b.nestedConsumedGeneralTryOwnerCountV2(root, sig); general {
		wantConsumes = count
	}
	if len(op.ReleaseUses) != wantConsumes {
		b.setReleaseError("plir: scalar throwing consumed-parameter try changed active owner count")
		return true
	}
	seen := map[string]bool{}
	for _, use := range op.ReleaseUses {
		if use.Role != ReleaseUseConsume || use.BindingID == "" ||
			use.DescriptorID == "" || seen[use.BindingID] {
			b.setReleaseError("plir: scalar throwing consumed-parameter try changed owner transfer")
			return true
		}
		seen[use.BindingID] = true
	}
	callBlock := b.current
	errorBlock := b.newBlock("try_error", e.At, false)
	successBlock := b.newBlock("try_success", e.At, false)
	b.addEdge(callBlock, errorBlock)
	b.addEdge(callBlock, successBlock)
	b.current = errorBlock
	b.addOperation(Operation{
		Kind: OpThrow, Source: sourceString(e.At), Inputs: []string{"$try_error"},
	})
	b.current = successBlock
	return true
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

func (b *builder) materializeAsyncCleanupFramesV1(cleanupDigest string) error {
	if b == nil {
		return nil
	}
	birthAt := map[string]int{}
	for _, binding := range b.releaseBindings {
		if strings.HasPrefix(binding.BirthID, "entry:param:") {
			birthAt[binding.ID] = -1
		}
	}
	for index, op := range b.ops {
		for _, use := range op.ReleaseUses {
			if use.Role == ReleaseUseProduce {
				birthAt[use.BindingID] = index
			}
		}
	}
	bindings := append([]ReleaseBindingV1(nil), b.releaseBindings...)
	sort.Slice(bindings, func(i, j int) bool { return bindings[i].ID < bindings[j].ID })
	for index := range b.ops {
		op := &b.ops[index]
		point := op.AsyncSuspendPoint
		if point == nil {
			continue
		}
		roles := map[string]string{}
		for _, use := range op.ReleaseUses {
			switch use.Role {
			case ReleaseUseProduce:
				roles[use.BindingID] = AsyncFrameBindingAdoptV1
			case ReleaseUseConsume, ReleaseUseTransfer:
				roles[use.BindingID] = AsyncFrameBindingTransferV1
			}
		}
		point.ReleaseBindings = nil
		for _, binding := range bindings {
			born, known := birthAt[binding.ID]
			role, usedAtSuspend := roles[binding.ID]
			if !known && !usedAtSuspend || known && born > index {
				continue
			}
			if role == "" {
				role = AsyncFrameBindingCaptureV1
			}
			frameBinding := AsyncFrameReleaseBindingV1{
				BindingID:    binding.ID,
				ValueID:      binding.ValueID,
				DescriptorID: binding.DescriptorID,
				Role:         role,
			}
			for _, token := range binding.Tokens {
				frameBinding.TokenValueIDs = append(
					frameBinding.TokenValueIDs,
					token.TokenValueID,
				)
			}
			for _, flag := range binding.DropFlags {
				if flag.StateValueID != "" {
					frameBinding.LiveStateValueIDs = append(
						frameBinding.LiveStateValueIDs,
						flag.StateValueID,
					)
				}
			}
			if len(frameBinding.LiveStateValueIDs) == 0 {
				frameBinding.TokenIsLiveState = true
			}
			point.ReleaseBindings = append(point.ReleaseBindings, frameBinding)
		}
		point.CleanupDigest = cleanupDigest
		point.ResumeEdgeID = op.ID + ":resume"
		point.CancelEdgeID = op.ID + ":cancel"
		point.DestroyEdgeID = op.ID + ":destroy"
		point.TerminalPolicy = AsyncFrameTerminalPolicyV1
		digest, err := AsyncFrameLayoutDigestV1(*point)
		if err != nil {
			return fmt.Errorf("plir: async frame layout %q: %w", op.ID, err)
		}
		point.FrameLayoutDigest = digest
	}
	return nil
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

// structLiteralAllocationFieldTargets names the owned allocation fields and
// canonical Island fields of a struct literal, including nested structs. Each
// birth or alias must retain the exact path of the storage it occupies.
//
// A field filled from a local inherits that local's release binding, so the
// field needs no target of its own. A field filled by a call has no local at
// all: walking the call with an empty target makes attachCallReleaseLifecycle
// return at its target guard, so the birth gets no binding and no produce use,
// and the release plan later has nothing to retire. The field path is the name
// of the storage the allocation lands in, so it is the name the binding is
// anchored on.
//
// A target alone grants no release authority. The call must still carry its
// checked descriptor, and the resulting lifecycle must pass the plan verifier.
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
		if !found {
			continue
		}
		if b.collectionFieldBirthV1(declared.TypeName, field.Value) {
			if targets == nil {
				targets = make(map[string]string, len(lit.Fields))
			}
			targets[field.Name] = targetName + "." + field.Name
			continue
		}
		leaves, supported := semantics.OwnedAllocationLeavesV1(declared.TypeName, b.types)
		sumLeaves, sumSupported := semantics.OwnedReleaseSumLeavesV2(declared.TypeName, b.types)
		if (!supported || len(leaves) == 0) &&
			(!b.fn.CanonicalAggregateReleaseV1 ||
				!b.structContainsIslandLeafV2(declared.TypeName, nil) &&
					(!sumSupported || len(sumLeaves) == 0)) {
			continue
		}
		switch field.Value.(type) {
		case *frontend.CallExpr, *frontend.StructLitExpr:
		default:
			continue
		}
		if targets == nil {
			targets = make(map[string]string, len(lit.Fields))
		}
		targets[field.Name] = targetName + "." + field.Name
	}
	return targets
}

// collectionFieldBirthV1 reports whether value is a core.collection_new call
// that fills a struct field of the checked collection type fieldType on the
// canonical lane of an explicit V2 memory runtime build. No local supplies
// such a collection, so its release binding is anchored on the field path,
// the same way an allocation builtin's result is born into a field.
func (b *builder) collectionFieldBirthV1(fieldType string, value frontend.Expr) bool {
	if b == nil || !b.fn.CanonicalAggregateReleaseV1 || !b.fn.ExplicitMemoryRuntimeV2 {
		return false
	}
	call, ok := value.(*frontend.CallExpr)
	if !ok || len(call.TypeArgs) != 1 {
		return false
	}
	name := call.Name
	if builtin, resolved := semantics.ResolveBuiltinAlias(name); resolved {
		name = builtin
	}
	if name != "core.collection_new" || "[]"+call.TypeArgs[0].Name != fieldType {
		return false
	}
	info := b.types[fieldType]
	return info != nil && info.Kind == semantics.TypeSlice &&
		info.CollectionElement != nil && len(info.CollectionElement.OwnedLeaves) != 0
}

// walkSumAggregateV1 walks a value bound into a canonical enum or optional
// local the way a struct literal is walked: each payload allocation is born
// straight into its leaf path, which is the storage the release binding is
// anchored on. An enum case constructor builds its case's payloads; any
// value other than none bound into an optional builds its value. The release
// dataflow boundary admits only these statically known births.
func (b *builder) walkSumAggregateV1(expr frontend.Expr, targetName string) bool {
	if b == nil || targetName == "" || !b.fn.CanonicalAggregateReleaseV1 ||
		b.releaseLifecycleQuarantinedV1() {
		return false
	}
	typeName := b.typeNameForValuePath(targetName)
	info, ok := b.types[typeName]
	if !ok || info == nil {
		return false
	}
	if _, supported := semantics.OwnedReleaseSumLeavesV2(typeName, b.types); !supported {
		return false
	}
	type payload struct {
		path, typeName string
		value          frontend.Expr
	}
	var payloads []payload
	var at frontend.Position
	switch info.Kind {
	case semantics.TypeEnum:
		call, isCall := expr.(*frontend.CallExpr)
		if !isCall {
			return false
		}
		enumType, caseInfo, found := plirEnumCaseConstructor(call, b.types)
		if !found || enumType != typeName || len(call.Args) != len(caseInfo.PayloadTypes) {
			return false
		}
		for index, arg := range call.Args {
			payloads = append(payloads, payload{
				fmt.Sprintf("%s.%s.%d", targetName, caseInfo.Name, index),
				caseInfo.PayloadTypes[index], arg,
			})
		}
		at = call.At
	case semantics.TypeOptional:
		switch value := expr.(type) {
		case *frontend.CallExpr:
			sig, callResolved := b.funcSigForReleaseCall(value, value.Name)
			if value.ResolvedType == typeName || callResolved && sig.ReturnType == typeName {
				return false
			}
			if value.ResolvedType != "" && value.ResolvedType != info.ElemType {
				return false
			}
		case *frontend.StructLitExpr:
		default:
			return false
		}
		payloads = append(payloads, payload{targetName + ".value", info.ElemType, expr})
		at = expr.Pos()
	default:
		return false
	}
	inputs := make([]string, 0, len(payloads))
	for _, item := range payloads {
		leaves, _ := semantics.OwnedReleaseLeavesV2(item.typeName, b.types)
		if len(leaves) == 0 {
			if nested, supported := semantics.OwnedReleaseGuardedLeavesV2(
				item.typeName,
				b.types,
			); supported {
				for _, leaf := range nested {
					leaves = append(leaves, leaf.OwnedAllocationLeafV1)
				}
			}
		}
		target := ""
		switch item.value.(type) {
		case *frontend.CallExpr, *frontend.StructLitExpr:
			if len(leaves) != 0 {
				target = item.path
			}
		}
		b.walkExpr(item.value, target)
		b.bindAggregateExpressionAliasesV1(item.path, item.value)
		input := exprPath(item.value)
		input = b.ownedStringAggregateInputV7(input, item.path)
		if target != "" {
			input = target
		}
		if input != "" {
			inputs = append(inputs, input)
		}
	}
	if len(inputs) != 0 {
		b.addOperation(Operation{
			Kind:    OpAggregate,
			Source:  sourceString(at),
			Inputs:  inputs,
			Outputs: []string{targetName},
			Note:    b.ownedStringAssemblyNoteV7(targetName, inputs, sumAggregateBirthNoteV1),
		})
	}
	return true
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
	for index := range parts {
		parts[index], _, _ = strings.Cut(parts[index], "$overwrite")
	}
	if len(parts) == 0 || parts[0] == "" {
		return ""
	}
	typeName := ""
	if local, ok := b.fn.Locals[parts[0]]; ok {
		typeName = local.TypeName
	} else if parts[0] == "$return" {
		typeName = b.fn.ReturnType
	} else if parts[0] == "$throw" {
		typeName = b.fn.ThrowsType
	} else if global, ok := b.globals[parts[0]]; ok {
		typeName = global.TypeName
	}
	for index := 1; index < len(parts); index++ {
		fieldName := parts[index]
		info, ok := b.types[typeName]
		if !ok || info == nil {
			return ""
		}
		if info.Kind == semantics.TypeOptional && fieldName == "value" {
			typeName = info.ElemType
			continue
		}
		// An enum payload leaf is named "<case>.<index>", as the release
		// descriptor names it.
		if info.Kind == semantics.TypeEnum {
			caseInfo, found := info.CaseMap[fieldName]
			if !found || index+1 >= len(parts) {
				return ""
			}
			payload, err := strconv.Atoi(parts[index+1])
			if err != nil || payload < 0 || payload >= len(caseInfo.PayloadTypes) {
				return ""
			}
			typeName = caseInfo.PayloadTypes[payload]
			index++
			continue
		}
		field, ok := info.FieldMap[fieldName]
		if !ok {
			return ""
		}
		typeName = field.TypeName
	}
	return typeName
}

// optionalCallInjectionV1 separates an allocation result from the optional
// aggregate that contains it. The two values have different representations,
// so the allocation cannot be born directly into the optional local.
func (b *builder) optionalCallInjectionV1(
	expr frontend.Expr,
	targetName string,
) (string, bool) {
	if b.fn.CanonicalAggregateReleaseV1 {
		return "", false
	}
	call, ok := wrappedCallExpr(expr)
	if !ok {
		return "", false
	}
	input := callResultPath(call)
	if input == "" {
		return "", false
	}
	targetType := b.typeNameForValuePath(targetName)
	info, ok := b.types[targetType]
	if !ok || info == nil || info.Kind != semantics.TypeOptional {
		return "", false
	}
	name := call.Name
	if builtin, resolved := semantics.ResolveBuiltinAlias(name); resolved {
		name = builtin
	}
	resultType := call.ResolvedType
	if sig, exists := b.funcs[name]; exists {
		resultType = sig.ReturnType
	}
	if resultType == "" || resultType != info.ElemType {
		return "", false
	}
	return input, true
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
	if strings.Contains(name, ".") {
		b.addAdoptedAggregateFieldValue(name, b.typeNameForValuePath(name),
			Operation{Source: sourceString(pos)})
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
	b.refreshOwnedStringStorageViewsV7(targetName)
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

// matchExpressionIsClosedV1 is the builder's one route to the closedness
// answer for a match expression, for the same reason matchStatementIsClosedV1
// is for a statement: the CFG drawn here and the semantic carve-outs read
// beside it cannot be allowed to disagree about whether a match can fall past
// its last test.
func (b *builder) matchExpressionIsClosedV1(e *frontend.MatchExpr) bool {
	if b == nil {
		return false
	}
	return semantics.MatchExpressionIsClosedV1(
		e,
		b.types,
		b.fn.Module,
		b.fn.Imports,
	)
}

// walkMatchExprV1 materializes the CFG of a match expression.
//
// The shape is the one walkMatchStmt draws: the scrutinee is evaluated once in
// the block the match started in, each arm gets a test reached only after every
// earlier pattern failed, and every arm edges to one join. Two things differ,
// and both are consequences of an arm being an expression rather than a body.
// An arm cannot return, throw, break or continue, so every arm reaches the join
// and there is no reachability answer to report. And an arm declares nothing
// and releases nothing, so what this walker buys the release proofs is not a
// new place to look for a drop -- it is the removal of the opaque boundary that
// used to stand in for the whole construct and quarantined every function
// containing one.
//
// Arm values are walked with no target name, exactly as they were under the
// boundary. Naming the result local here would create release bindings where
// the builder previously created none, which is a separate change from drawing
// the CFG and does not belong in the same step.
//
// The state save, restore and merge are not optional once the arms are real
// blocks. Walked in source order in one block, the arms would retire a release
// binding on the first arm that used it and leave the rest describing a drop
// the plan never heard of; that is the bug releaseBindingsAtBranchV1 exists to
// prevent, and a branch is a branch whether it is spelled as a statement or as
// an expression.
func (b *builder) walkMatchExprV1(e *frontend.MatchExpr) {
	b.walkExpr(e.Value, e.ScrutineeLocal)
	joinBlock := b.newBlock("match_join", e.At, false)
	branchState := b.snapshotLocalProofState()
	branchRelease := b.snapshotReleaseBindingsV1()
	closed := b.matchExpressionIsClosedV1(e)
	armStates := []localProofState(nil)
	reaching := []releaseBindingsAtBranchV1(nil)
	testBlock := b.current
	for index := range e.Cases {
		matchCase := &e.Cases[index]
		// Each test is reached only after the tests above it failed, so it
		// starts from the state at the match and not from a sibling arm.
		b.current = testBlock
		b.restoreLocalProofState(branchState)
		b.restoreReleaseBindingsV1(branchRelease)
		b.walkExpr(matchCase.Guard, "")
		// A guard operation is the branch test itself, so it belongs only
		// where control can still go two ways. The last arm of a closed match
		// is not a test: everything that reached it enters it, which is why
		// its block gets no fall-through edge below.
		if index+1 < len(e.Cases) || !closed {
			b.addOperation(
				Operation{
					Kind:   OpGuard,
					Source: sourceString(matchCase.At),
					Inputs: []string{exprPath(e.Value)},
					Note:   exprPath(e.Value),
				},
			)
		}
		bodyBlock := b.newBlock("match_case", matchCase.At, false)
		b.addEdge(b.current, bodyBlock)
		nextTest := ""
		switch {
		case index+1 < len(e.Cases):
			nextTest = b.newBlock("match_test", e.Cases[index+1].At, false)
			b.addEdge(b.current, nextTest)
		case !closed:
			b.addEdge(b.current, joinBlock)
			armStates = append(armStates, branchState)
			reaching = append(reaching, branchRelease)
		}
		b.current = bodyBlock
		b.bindSumPatternReleaseAliasesV1(
			matchCase.Pattern,
			exprPath(e.Value),
			b.typeNameForValuePath(exprPath(e.Value)),
		)
		b.walkExpr(matchCase.Value, "")
		b.recordLocalAssignmentPath(
			e.ResultLocal,
			exprPath(matchCase.Value),
			matchCase.At,
		)
		b.addEdge(b.current, joinBlock)
		armStates = append(armStates, b.snapshotLocalProofState())
		reaching = append(reaching, b.snapshotReleaseBindingsV1())
		testBlock = nextTest
	}
	if len(e.Cases) == 0 {
		// A match with no arms tests nothing and falls straight through. The
		// checker refuses such a match expression as inexhaustive long before
		// this runs; drawing the honest edge costs nothing and keeps the walker
		// total.
		b.addEdge(testBlock, joinBlock)
		armStates = append(armStates, branchState)
		reaching = append(reaching, branchRelease)
	}
	b.current = joinBlock
	b.mergeLocalProofStatesV1(armStates, branchState)
	b.mergeReleaseBindingsV1(branchRelease, reaching)
}

func (b *builder) catchExpressionIsClosedV1(e *frontend.CatchExpr) bool {
	if b == nil {
		return false
	}
	return semantics.CatchExpressionIsClosedV1(
		e,
		b.types,
		b.fn.Module,
		b.fn.Imports,
	)
}

// walkCatchExprV1 materializes the CFG of a catch expression, the last
// construct the builder used to stand in for with an opaque boundary.
//
// The shape is a match chain with one extra edge in front of it. The call is
// walked where the catch is written, and the block it ends in has two
// successors: the join, taken when the callee returns normally and no arm runs
// at all, and the first arm test, taken when it throws. From there it is
// walkMatchExprV1's shape exactly -- a test per arm reached only after the arms
// above it refused, a body block per arm, and one join.
//
// That success edge is the whole structural difference, and it is the same
// shape an `if` with no `else` already draws: a path from the branch to the
// join carrying no operations. It is drawn unconditionally, because it does not
// depend on the arms; closedness decides only whether the last arm can also
// refuse, exactly as it does for a match.
//
// Nothing here makes a throw safe that was not safe before. What it makes
// visible is that a throw out of this call is *handled*: the semantic side can
// now let a call sit between an owner's birth and its release when the call is
// written inside an exhaustive catch, because both of the edges above reach the
// statement below. A bare call still draws no edges and is still refused.
//
// An owner one arm consumes is still live on the success edge, which runs no
// arm. Before the join merges the paths, releaseConditionalConsumeAtCatchJoinV1
// splits that edge and releases the owner there, and on each arm that keeps it,
// under the explicit-v2 gate the if join uses.
//
// The call and the arm values are walked with no target name, as they were
// under the boundary, for walkMatchExprV1's reason: naming e.ResultLocal here
// would create release bindings the builder did not create before, which is a
// separate change from drawing the CFG.
func (b *builder) walkCatchExprV1(e *frontend.CatchExpr) {
	b.walkExpr(e.Call, "")
	callBlock := b.current
	joinBlock := b.newBlock("catch_join", e.At, false)
	branchState := b.snapshotLocalProofState()
	branchRelease := b.snapshotReleaseBindingsV1()
	closed := b.catchExpressionIsClosedV1(e)
	// The success path contributes the state at the call, because it runs none
	// of the arms.
	armStates := []localProofState{branchState}
	reaching := []releaseBindingsAtBranchV1{branchRelease}
	b.addEdge(callBlock, joinBlock)
	testBlock := b.newBlock("catch_test", e.At, false)
	b.addEdge(callBlock, testBlock)
	caseArms := make([]conditionalConsumeArmV1, 0, len(e.Cases))
	for index := range e.Cases {
		catchCase := &e.Cases[index]
		// Each test is reached only after the tests above it failed, so it
		// starts from the state at the call and not from a sibling arm.
		b.current = testBlock
		b.restoreLocalProofState(branchState)
		b.restoreReleaseBindingsV1(branchRelease)
		b.walkExpr(catchCase.Guard, "")
		// A guard operation is the branch test itself, so it belongs only
		// where control can still go two ways. The last arm of an exhaustive
		// catch is not a test: every error that reached it enters it.
		if index+1 < len(e.Cases) || !closed {
			b.addOperation(
				Operation{
					Kind:   OpGuard,
					Source: sourceString(catchCase.At),
					Inputs: []string{e.ErrorLocal},
					Note:   e.ErrorLocal,
				},
			)
		}
		bodyBlock := b.newBlock("catch_case", catchCase.At, false)
		b.addEdge(b.current, bodyBlock)
		nextTest := ""
		switch {
		case index+1 < len(e.Cases):
			nextTest = b.newBlock("catch_test", e.Cases[index+1].At, false)
			b.addEdge(b.current, nextTest)
		case !closed:
			b.addEdge(b.current, joinBlock)
			armStates = append(armStates, branchState)
			reaching = append(reaching, branchRelease)
		}
		b.current = bodyBlock
		bodyStart := len(b.ops)
		b.walkExpr(catchCase.Value, "")
		b.addEdge(b.current, joinBlock)
		armStates = append(armStates, b.snapshotLocalProofState())
		armRelease := b.snapshotReleaseBindingsV1()
		reaching = append(reaching, armRelease)
		caseArms = append(caseArms, conditionalConsumeArmV1{
			state: armRelease, edge: "catch_case", site: sourceString(catchCase.At),
			opStart: bodyStart, opEnd: armRelease.ops,
		})
		testBlock = nextTest
	}
	if len(e.Cases) == 0 {
		// A catch with no arms handles nothing. The checker refuses one as
		// inexhaustive long before this runs; drawing the honest edge costs
		// nothing and keeps the walker total.
		b.addEdge(testBlock, joinBlock)
		armStates = append(armStates, branchState)
		reaching = append(reaching, branchRelease)
	}
	b.current = joinBlock
	b.releaseConditionalConsumeAtCatchJoinV1(e, callBlock, closed, branchRelease, caseArms)
	b.mergeLocalProofStatesV1(armStates, branchState)
	b.mergeReleaseBindingsV1(branchRelease, reaching)
}

// walkShortCircuitBinaryV1 materializes the branch `&&` and `||` compile to.
//
// Every other construct this builder learned to draw was opaque before it was
// drawn: a boundary operation stood where the CFG had no edges, and the
// quarantine refused anything behind it. Short-circuit is the opposite
// mistake, and the last one of its kind. Both operands were walked into one
// block, in order, with no edge between them -- a claim that the right operand
// always runs. Lowering has never agreed: it emits `IRJmpIfZero` over the left
// operand and jumps past the right one, so the right operand is conditional in
// the emitted code and was unconditional in the proof.
//
// Nothing was unsound in practice, because the release quarantine counts `&&`
// and `||` as control flow and refuses every function that reaches a release
// through one. That refusal was the mitigation for this gap, and drawing the
// edges is what lets it be narrowed to the operands that really carry
// something.
//
// The shape is the one an `if` with no `else` draws, and the one
// walkCatchExprV1 draws: the block the left operand ends in gets two
// successors -- the right operand's block, and the join. Which edge is the
// short circuit differs between the operators, `&&` skipping on false and `||`
// on true, but the CFG is the same either way, because the proofs ask whether
// every path releases exactly once and not which value took which path.
func (b *builder) walkShortCircuitBinaryV1(e *frontend.BinaryExpr) {
	b.walkExpr(e.Left, "")
	kind := "and"
	if e.Op == frontend.TokenPipePipe {
		kind = "or"
	}
	b.addOperation(
		Operation{
			Kind:   OpGuard,
			Source: sourceString(e.At),
			Inputs: []string{exprPath(e.Left)},
			Note:   exprPath(e.Left),
		},
	)
	// The left operand may itself have branched, so the test is wherever the
	// walk actually ended and not the block this call started in.
	testBlock := b.current
	rhsBlock := b.newBlock(kind+"_rhs", e.At, false)
	joinBlock := b.newBlock(kind+"_join", e.At, false)
	branchState := b.snapshotLocalProofState()
	branchRelease := b.snapshotReleaseBindingsV1()
	b.addEdge(testBlock, rhsBlock)
	// The short-circuit edge, taken when the left operand already decides the
	// result. It contributes the state at the test, because on that path the
	// right operand does not run at all.
	b.addEdge(testBlock, joinBlock)
	b.current = rhsBlock
	b.walkExpr(e.Right, "")
	b.addEdge(b.current, joinBlock)
	rhsState := b.snapshotLocalProofState()
	rhsRelease := b.snapshotReleaseBindingsV1()
	b.current = joinBlock
	b.mergeLocalProofStatesV1(
		[]localProofState{branchState, rhsState},
		branchState,
	)
	b.mergeReleaseBindingsV1(
		branchRelease,
		[]releaseBindingsAtBranchV1{branchRelease, rhsRelease},
	)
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
	if name == "core.collection_new" {
		b.recordCollectionMakeV1(call, targetName)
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
	if name == "core.slice_prefix" {
		b.recordSliceViewCall(name, call.ResolvedType, "prefix", call, targetName)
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
		outputs = []string{b.ensureCallResultValue(targetName, name, call.At)}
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
		input := owner
		if binding, found := b.releaseBindingForValue(owner); found &&
			!releaseOperationValueMatches(binding.ValueID, owner) {
			input = binding.ValueID
		}
		op := Operation{
			Kind:   OpRelease,
			Source: sourceString(stmt.At),
			Inputs: []string{input},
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

// aggregateEscapeReleaseUses returns one transfer use for every live release
// binding a struct literal carries out of the frame at an exit.
//
// The single use an exit already emits is for the value the exit names, and a
// struct literal names none: `exprPath` answers with one path and a literal is
// built from several. Without these uses the binding for an allocation packed
// into the returned struct would reach the straight-line verifier produced and
// never terminated, which is the same gap the cleanup plan had on the other
// side -- there the exit freed the allocation it handed out, here the lifecycle
// simply never closed.
//
// The paths are returned beside the uses because the exit operation has to
// name them too: a transfer use is only valid on an operation that carries the
// bound value among its inputs, and until now the only input an exit had was
// the one path `exprPath` produced.
//
// A field value with no live binding contributes nothing, so a literal built
// out of scalars and borrows is unchanged. A literal nested in another is
// walked first, since it escapes with its parent.
func (b *builder) aggregateEscapeReleaseUses(
	expr frontend.Expr,
) ([]ReleaseUseV1, []string) {
	literal, isLiteral := expr.(*frontend.StructLitExpr)
	if b == nil {
		return nil, nil
	}
	if !isLiteral {
		if path := exprPath(expr); path != "" {
			return b.aggregatePathReleaseUsesV1(path)
		}
		return nil, nil
	}
	var uses []ReleaseUseV1
	var paths []string
	for _, field := range literal.Fields {
		nestedUses, nestedPaths := b.aggregateEscapeReleaseUses(field.Value)
		uses = append(uses, nestedUses...)
		paths = append(paths, nestedPaths...)
		path := exprPath(field.Value)
		if path == "" {
			continue
		}
		use, found := b.terminalReleaseUseForValue(
			path,
			ReleaseUseTransfer,
			"",
		)
		if !found {
			continue
		}
		uses = append(uses, use)
		paths = append(paths, path)
	}
	return uses, paths
}

func (b *builder) checkedGuardedThrowCaseV3(expr frontend.Expr) *GuardedThrowCaseV3 {
	value, ok := expr.(*frontend.FieldAccessExpr)
	if !ok || value.EnumType == "" || value.EnumType != b.fn.ThrowsType ||
		value.Field == "" {
		return nil
	}
	base, ok := value.Base.(*frontend.IdentExpr)
	if !ok || base.Name != value.EnumType {
		return nil
	}
	info := b.types[value.EnumType]
	if info == nil || info.Kind != semantics.TypeEnum {
		return nil
	}
	caseInfo, found := info.CaseMap[value.Field]
	if !found || caseInfo.Ordinal != value.EnumOrdinal ||
		len(caseInfo.PayloadTypes) != 0 {
		return nil
	}
	return &GuardedThrowCaseV3{
		Type: value.EnumType, Case: value.Field, Ordinal: value.EnumOrdinal,
	}
}
