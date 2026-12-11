package lower

import (
	"fmt"
	"tetra_language/compiler/frontend/syntax"
	"tetra_language/compiler/ir/model"
	"tetra_language/compiler/sema/semantics"
)

func (l *lowerer) lowerRangeValueLoop(
	s *frontend.ForRangeStmt, state, counter, end semantics.LocalInfo,
) error {
	at := s.At
	slots, err := l.lowerExpr(s.Iterable)
	if err != nil {
		return err
	}
	if slots != 3 || state.SlotCount != 3 || counter.SlotCount != 1 || end.SlotCount != 1 {
		return fmt.Errorf("%s: IntRange loop slot mismatch", frontend.FormatPos(at))
	}
	inclusive := state.Base + 2
	l.emit(ir.IRInstr{Kind: ir.IRStoreLocal, Local: inclusive, Pos: at})
	l.emit(ir.IRInstr{Kind: ir.IRStoreLocal, Local: end.Base, Pos: at})
	l.emit(ir.IRInstr{Kind: ir.IRStoreLocal, Local: counter.Base, Pos: at})

	start, exclusive, body := l.newLabel(), l.newLabel(), l.newLabel()
	latch, exit := l.newLabel(), l.newLabel()
	l.emit(ir.IRInstr{Kind: ir.IRLabel, Label: start, Pos: at})
	l.emit(ir.IRInstr{Kind: ir.IRLoadLocal, Local: inclusive, Pos: at})
	l.emit(ir.IRInstr{Kind: ir.IRJmpIfZero, Label: exclusive, Pos: at})
	l.emitCollectionLoopGuard(counter.Base, end.Base, exit, ir.IRCmpLeI32, at)
	l.emit(ir.IRInstr{Kind: ir.IRJmp, Label: body, Pos: at})
	l.emit(ir.IRInstr{Kind: ir.IRLabel, Label: exclusive, Pos: at})
	l.emitCollectionLoopGuard(counter.Base, end.Base, exit, ir.IRCmpLtI32, at)
	l.emit(ir.IRInstr{Kind: ir.IRLabel, Label: body, Pos: at})
	l.pushLoop(latch, exit)
	err = l.lowerBlock(s.Body, at)
	l.popLoop()
	if err != nil {
		return err
	}
	l.emit(ir.IRInstr{Kind: ir.IRLabel, Label: latch, Pos: at})
	// A closed range can end at MaxInt32. Exit before incrementing that value.
	l.emitCollectionLoopGuard(counter.Base, end.Base, exit, ir.IRCmpLtI32, at)
	l.advanceCollectionIndex(counter.Base, at)
	l.emit(ir.IRInstr{Kind: ir.IRJmp, Label: start, Pos: at})
	l.emit(ir.IRInstr{Kind: ir.IRLabel, Label: exit, Pos: at})
	return l.emitCanonicalReleaseCleanup("for_exit", at)
}
