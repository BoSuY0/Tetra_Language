package lower

import (
	"math"

	"tetra_language/compiler/frontend/syntax"
	"tetra_language/compiler/ir/model"
	"tetra_language/compiler/ir/rangeproof"
)

type whilePrefix struct {
	index, bound  string
	padding, step int32
	guard         *frontend.IfStmt
	guardIndex    int
	scalarWrites  map[string]bool
}

// The inner test is always true on the prefix. When it becomes false, the
// original loop resumes from the current index and runs any remaining tail.
func (l *lowerer) emitSpecializedWhilePrefix(loop *frontend.WhileStmt) error {
	if !l.loopPrefixSpecialization || l.inWhilePrefix || !l.directBranchLowering ||
		l.stackHeight != 0 {
		return nil
	}
	plan, ok := l.planWhilePrefix(loop)
	if !ok {
		return nil
	}
	body := make([]frontend.Stmt, 0, len(loop.Body)-1+len(plan.guard.Then))
	body = append(body, loop.Body[:plan.guardIndex]...)
	body = append(body, plan.guard.Then...)
	body = append(body, loop.Body[plan.guardIndex+1:]...)

	start, original := l.newLabel(), l.newLabel()
	at := loop.At
	l.emit(ir.IRInstr{Kind: ir.IRLoadLocal, Local: l.locals[plan.index].Base, Pos: at})
	l.emit(ir.IRInstr{Kind: ir.IRConstI32, Imm: 0, Pos: at})
	l.emit(ir.IRInstr{Kind: ir.IRCmpEqI32, Pos: at})
	l.emit(ir.IRInstr{Kind: ir.IRJmpIfZero, Label: original, Pos: at})
	l.emit(ir.IRInstr{Kind: ir.IRLoadLocal, Local: l.locals[plan.bound].Base, Pos: at})
	l.emit(ir.IRInstr{Kind: ir.IRConstI32, Imm: math.MaxInt32 - plan.padding - plan.step, Pos: at})
	l.emit(ir.IRInstr{Kind: ir.IRCmpLeI32, Pos: at})
	l.emit(ir.IRInstr{Kind: ir.IRJmpIfZero, Label: original, Pos: at})

	l.emit(ir.IRInstr{Kind: ir.IRLabel, Label: start, Pos: at})
	if err := l.lowerCondition(plan.guard.Cond, original, at); err != nil {
		return err
	}
	saved := l.snapshotRangeMetadata()
	l.forgetWhilePrefixWrites(plan.scalarWrites)
	l.pushLoop(start, original)
	l.inWhilePrefix = true
	err := l.lowerBlock(body, at)
	l.inWhilePrefix = false
	l.popLoop()
	if err != nil {
		return err
	}
	l.emit(ir.IRInstr{Kind: ir.IRJmp, Label: start, Pos: at})
	l.emit(ir.IRInstr{Kind: ir.IRLabel, Label: original, Pos: at})
	l.restoreRangeMetadata(saved)
	l.forgetWhilePrefixWrites(plan.scalarWrites)
	return nil
}

func (l *lowerer) forgetWhilePrefixWrites(writes map[string]bool) {
	for name := range writes {
		l.invalidateWhileRangeProofForLocal(name)
		l.zeroLocals[name] = false
		delete(l.constIntLocals, name)
		delete(l.lenBoundLocals, name)
	}
}

func (l *lowerer) planWhilePrefix(loop *frontend.WhileStmt) (whilePrefix, bool) {
	test, ok := loop.Cond.(*frontend.BinaryExpr)
	if !ok || test.Op != frontend.TokenLessEq && test.Op != frontend.TokenLess {
		return whilePrefix{}, false
	}
	index := simpleExprPath(test.Left)
	bound, padding, ok := loopPrefixPositiveOffset(test.Right)
	idx, upper := l.locals[index], l.locals[bound]
	if !ok || index == bound || !l.zeroLocals[index] ||
		idx.TypeName != "i32" || upper.TypeName != "i32" || idx.ActorField || upper.ActorField ||
		len(loop.Body) < 2 {
		return whilePrefix{}, false
	}
	update, ok := loop.Body[len(loop.Body)-1].(*frontend.AssignStmt)
	if !ok || simpleExprPath(update.Target) != index {
		return whilePrefix{}, false
	}
	counter, step, ok := loopPrefixPositiveOffset(update.Value)
	if !ok || counter != index {
		return whilePrefix{}, false
	}
	for i, stmt := range loop.Body {
		branch, ok := stmt.(*frontend.IfStmt)
		if !ok || len(branch.Then) == 0 {
			continue
		}
		left, right, ok := callBoundaryLoopCondition(branch.Cond)
		if !ok || left != index || right != bound {
			continue
		}
		writes, ok := l.scanWhilePrefixBody(loop.Body, index, bound, update)
		return whilePrefix{index, bound, padding, step, branch, i, writes}, ok
	}
	return whilePrefix{}, false
}

func loopPrefixPositiveOffset(expr frontend.Expr) (string, int32, bool) {
	sum, ok := expr.(*frontend.BinaryExpr)
	if !ok || sum.Op != frontend.TokenPlus {
		return "", 0, false
	}
	local, localOK := sum.Left.(*frontend.IdentExpr)
	n, numberOK := sum.Right.(*frontend.NumberExpr)
	offset, fits := n.Int32Value()
	if !localOK || !numberOK || !fits || offset <= 0 || offset > 64 {
		return "", 0, false
	}
	return local.Name, offset, true
}

func (l *lowerer) scanWhilePrefixBody(
	body []frontend.Stmt, index, bound string, update *frontend.AssignStmt,
) (map[string]bool, bool) {
	writes := make(map[string]bool)
	nodes := 0
	const maxNodes = 240
	ok := rangeproof.WalkClosedSource(body, func(stmt frontend.Stmt) bool {
		nodes++
		var name string
		switch s := stmt.(type) {
		case *frontend.IfStmt, *frontend.WhileStmt:
			return nodes <= maxNodes
		case *frontend.LetStmt:
			name = s.Name
		case *frontend.AssignStmt:
			name = simpleExprPath(s.Target)
		default:
			return false
		}
		writes[name] = true
		return nodes <= maxNodes && l.integerScalarLocal(name) &&
			name != bound && (name != index || stmt == update)
	}, func(expr frontend.Expr) bool {
		nodes++
		return nodes <= maxNodes && whilePrefixExpression(expr)
	})
	return writes, ok
}

func whilePrefixExpression(expr frontend.Expr) bool {
	switch e := expr.(type) {
	case *frontend.IdentExpr, *frontend.NumberExpr, *frontend.BoolLitExpr,
		*frontend.BinaryExpr, *frontend.IndexExpr:
		return true
	case *frontend.CallExpr:
		_, pure := scalarIntrinsicOp(e.Name)
		return pure || e.Name == frontend.CastCall
	case *frontend.UnaryExpr:
		return e.Op == frontend.TokenMinus || e.Op == frontend.TokenBang
	default:
		return false
	}
}
