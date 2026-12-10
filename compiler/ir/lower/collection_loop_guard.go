package lower

import (
	"tetra_language/compiler/frontend/syntax"
	"tetra_language/compiler/ir/model"
	"tetra_language/compiler/ir/rangeproof"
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
