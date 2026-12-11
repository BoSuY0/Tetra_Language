package lower

import (
	"slices"

	"tetra_language/compiler/frontend/syntax"
	"tetra_language/compiler/ir/model"
	"tetra_language/compiler/ir/rangeproof"
	"tetra_language/compiler/sema/semantics"
)

// Loops with continue edges already need a shared latch. Test the next
// iteration there and keep the original check for the first iteration.
func (l *lowerer) rotatedCollectionBody(s *frontend.ForRangeStmt, proved bool) int {
	if !l.directBranchLowering || !proved {
		return -1
	}
	var found bool
	rangeproof.WalkClosedSourceWithLoops(s.Body, func([]frontend.Stmt, bool) {},
		func(stmt frontend.Stmt, nested bool) bool {
			_, cont := stmt.(*frontend.ContinueStmt)
			found = cont && !nested
			return !found
		}, func(frontend.Expr, bool) bool { return true })
	if !found {
		return -1
	}
	return l.newLabel()
}

func (l *lowerer) emitCollectionLoopGuard(
	index, end, label int, compare ir.IRInstrKind, at frontend.Position,
) {
	l.emit(ir.IRInstr{Kind: ir.IRLoadLocal, Local: index, Pos: at})
	l.emit(ir.IRInstr{Kind: ir.IRLoadLocal, Local: end, Pos: at})
	l.emit(ir.IRInstr{Kind: compare, Pos: at})
	l.emit(ir.IRInstr{Kind: ir.IRJmpIfZero, Label: label, Pos: at})
}

func (l *lowerer) advanceCollectionIndex(index int, at frontend.Position) {
	l.emit(ir.IRInstr{Kind: ir.IRLoadLocal, Local: index, Pos: at})
	l.emit(ir.IRInstr{Kind: ir.IRConstI32, Imm: 1, Pos: at})
	l.emit(ir.IRInstr{Kind: ir.IRAddI32, Pos: at})
	l.emit(ir.IRInstr{Kind: ir.IRStoreLocal, Local: index, Pos: at})
}

type collectionContinueThread struct {
	guard, inner                     *frontend.IfStmt
	cont                             *frontend.ContinueStmt
	stateLocal, indexLocal, endLocal int
	fetch, endLabel, fastLatch       int
	innerExit                        int
	prefix, repeat                   []ir.IRInstr
	at                               frontend.Position
}

// If the first arm keeps a scalar equality true through a continue, its
// next iteration can return to the arm after fetching the next element.
func (l *lowerer) planCollectionContinueThread(
	loop *frontend.ForRangeStmt, fetch, index, end, exit int,
) *collectionContinueThread {
	guard := l.firstCollectionGuard(loop.Body)
	if guard == nil || len(guard.Then) == 0 {
		return nil
	}
	cond, ok := guard.Cond.(*frontend.BinaryExpr)
	if !ok || cond.Op != frontend.TokenEqEq {
		return nil
	}
	state, ok := cond.Left.(*frontend.IdentExpr)
	if !ok || state.Name == loop.Name {
		return nil
	}
	if _, ok := cond.Right.(*frontend.NumberExpr); !ok {
		return nil
	}
	info := l.locals[state.Name]
	if info.TypeName != "i32" || info.SlotCount != 1 || info.ActorField {
		return nil
	}
	for i := range l.instrs {
		in := &l.instrs[i]
		if in.Kind == ir.IRLocalAddr && in.Local == info.Base {
			return nil
		}
	}
	stableRegion := guard.Then
	cont := lastCollectionContinue(stableRegion)
	var inner *frontend.IfStmt
	if arm, ok := guard.Then[0].(*frontend.IfStmt); cont == nil && ok {
		cont = lastCollectionContinue(arm.Then)
		stableRegion = guard.Then[:1]
		if l.loopPrefixSpecialization && len(arm.Else) == 0 {
			_, simple := l.branchInterval(arm.Cond)
			_, proved := l.ifRangeProof(arm)
			if simple && !proved {
				inner = arm
			}
		}
	}
	if cont == nil || !l.stableCollectionStatements(stableRegion, state.Name) {
		return nil
	}
	return &collectionContinueThread{
		guard: guard, inner: inner, cont: cont, stateLocal: info.Base, indexLocal: index, endLocal: end,
		fetch: fetch, endLabel: exit, fastLatch: -1, at: loop.At,
	}
}

func (l *lowerer) firstCollectionGuard(body []frontend.Stmt) *frontend.IfStmt {
	for _, stmt := range body {
		if bind, ok := stmt.(*frontend.LetStmt); ok {
			if !l.integerScalarLocal(bind.Name) {
				return nil
			}
			continue
		}
		guard, _ := stmt.(*frontend.IfStmt)
		return guard
	}
	return nil
}

func lastCollectionContinue(body []frontend.Stmt) *frontend.ContinueStmt {
	if len(body) == 0 {
		return nil
	}
	cont, _ := body[len(body)-1].(*frontend.ContinueStmt)
	return cont
}

func (l *lowerer) integerScalarLocal(name string) bool {
	info := l.locals[name]
	return !info.ActorField && info.SlotCount == 1 &&
		semantics.ScalarKind(info.TypeName, l.types).Integer()
}

func (l *lowerer) stableCollectionStatements(body []frontend.Stmt, state string) bool {
	return rangeproof.WalkClosedSource(body, func(stmt frontend.Stmt) bool {
		switch s := stmt.(type) {
		case *frontend.IfStmt, *frontend.ReturnStmt, *frontend.ContinueStmt:
			return true
		case *frontend.LetStmt:
			return s.Name != state && l.integerScalarLocal(s.Name)
		case *frontend.AssignStmt:
			id, ok := s.Target.(*frontend.IdentExpr)
			return ok && id.Name != state && l.integerScalarLocal(id.Name)
		default:
			return false
		}
	}, func(expr frontend.Expr) bool {
		switch e := expr.(type) {
		case *frontend.IdentExpr, *frontend.NumberExpr, *frontend.BoolLitExpr:
			return true
		case *frontend.CallExpr:
			return e.Name == frontend.CastCall || e.Name == frontend.TupleLiteralCall
		case *frontend.BinaryExpr:
			return true
		case *frontend.UnaryExpr:
			return e.Op == frontend.TokenMinus || e.Op == frontend.TokenBang
		default:
			return false
		}
	})
}

func (l *lowerer) emitCollectionContinueThread(
	guard *frontend.IfStmt, start, fail int, proved bool,
) {
	t := l.collectionContinue
	if t == nil || l.stackHeight != 0 {
		return
	}
	if guard == t.inner && len(t.prefix) != 0 {
		if repeat := replayIntegerCondition(l.instrs[start:], false); !proved && repeat != nil {
			body := l.newLabel()
			repeat[len(repeat)-1].Label = body
			t.repeat, t.innerExit = repeat, fail
			l.emit(ir.IRInstr{Kind: ir.IRLabel, Label: body, Pos: t.at})
		}
		return
	}
	if t.guard != guard {
		return
	}
	test := l.instrs[start:]
	if len(test) != 4 || test[0].Kind != ir.IRLoadLocal || test[0].Local != t.stateLocal ||
		test[1].Kind != ir.IRConstI32 || test[2].Kind != ir.IRCmpEqI32 ||
		test[3].Kind != ir.IRJmpIfZero {
		return
	}
	prefix := l.instrs[t.fetch:start]
	// The replay must stay small. It runs the original fetch, then the
	// same arithmetic and scalar local stores as the normal entry.
	const maxReplayInstructions = 16
	if len(prefix) < 5 || len(prefix) > maxReplayInstructions {
		return
	}
	for i, instr := range prefix {
		if instr.Volatile || instr.HasReleaseAuthorityV1() ||
			!collectionThreadPrefixInstr(instr, i, t.stateLocal) {
			return
		}
	}
	prefix = slices.Clone(prefix)
	if t.inner != nil {
		t.prefix = prefix
		return
	}
	enter := l.newLabel()
	t.fastLatch = l.newLabel()
	l.emit(ir.IRInstr{Kind: ir.IRJmp, Label: enter, Pos: t.at})
	l.emit(ir.IRInstr{Kind: ir.IRLabel, Label: t.fastLatch, Pos: t.at})
	l.advanceCollectionIndex(t.indexLocal, t.at)
	l.emitCollectionLoopGuard(t.indexLocal, t.endLocal, t.endLabel, ir.IRCmpLtI32, t.at)
	for _, instr := range prefix {
		l.emit(instr)
	}
	l.emit(ir.IRInstr{Kind: ir.IRLabel, Label: enter, Pos: t.at})
}

func (l *lowerer) emitRotatedCollectionLatch(t *collectionContinueThread) {
	// The previous iteration kept the outer guard true. Test the end
	// before loading the next element, then repeat the inner guard.
	l.emitBoundedRecurrencePrefix(t)
	l.advanceCollectionIndex(t.indexLocal, t.at)
	l.emitCollectionLoopGuard(t.indexLocal, t.endLocal, t.endLabel, ir.IRCmpLtI32, t.at)
	for _, instr := range t.prefix {
		l.emit(instr)
	}
	for _, instr := range t.repeat {
		l.emit(instr)
	}
	l.emit(ir.IRInstr{Kind: ir.IRJmp, Label: t.innerExit, Pos: t.at})
}

func collectionThreadPrefixInstr(instr ir.IRInstr, index, state int) bool {
	switch instr.Kind {
	case ir.IRLoadLocal, ir.IRConstI32, ir.IRConstI64, ir.IRConstU32:
		return true
	case ir.IRStoreLocal:
		return instr.Local != state
	case ir.IRIndexLoadI32Unchecked, ir.IRIndexLoadU8Unchecked, ir.IRIndexLoadU16Unchecked:
		// Only the original for-loop fetch may use an index proof on this edge.
		return index == 3 && instr.ProofID != ""
	default:
		return totalIntegerArithmetic(&instr)
	}
}

func totalIntegerArithmetic(instr *ir.IRInstr) bool {
	if instr.Kind == ir.IRScalar {
		s, err := ir.DecodeScalar(instr)
		return err == nil && s.Kind.Integer() && !s.CanTrap() &&
			(s.Op != ir.ScalarCast || s.Other.Integer())
	}
	s, ok := ir.LegacyIntegerOperation(instr.Kind)
	return ok && !s.CanTrap()
}
