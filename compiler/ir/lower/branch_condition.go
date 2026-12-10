package lower

import (
	"fmt"

	"tetra_language/compiler/frontend/syntax"
	"tetra_language/compiler/ir/model"
)

// lowerCondition branches on the value without creating an intermediate Bool
// when the only consumer is control flow. Keep left-to-right evaluation and
// execute the right operand only if the left operand did not decide the test.
func (l *lowerer) lowerCondition(expr frontend.Expr, fail int, at frontend.Position) error {
	if pair, ok := expr.(*frontend.BinaryExpr); ok && l.directBranchLowering {
		if interval, ok := l.foldBranchInterval(pair); ok {
			return l.lowerBranchInterval(interval, fail, at)
		}
		switch pair.Op {
		case frontend.TokenAmpAmp:
			if err := l.lowerCondition(pair.Left, fail, pair.At); err != nil {
				return err
			}
			return l.lowerCondition(pair.Right, fail, at)
		case frontend.TokenPipePipe:
			right, pass := l.newLabel(), l.newLabel()
			if err := l.lowerCondition(pair.Left, right, pair.At); err != nil {
				return err
			}
			l.emit(ir.IRInstr{Kind: ir.IRJmp, Label: pass, Pos: pair.At})
			l.emit(ir.IRInstr{Kind: ir.IRLabel, Label: right, Pos: pair.At})
			if err := l.lowerCondition(pair.Right, fail, at); err != nil {
				return err
			}
			l.emit(ir.IRInstr{Kind: ir.IRLabel, Label: pass, Pos: pair.At})
			return nil
		}
	}
	slots, err := l.lowerExpr(expr)
	if err != nil {
		return err
	}
	if slots != 1 {
		return fmt.Errorf("%s: condition must be i32", frontend.FormatPos(at))
	}
	l.emit(ir.IRInstr{Kind: ir.IRJmpIfZero, Label: fail, Pos: at})
	return nil
}

// Exact release routes retain their original branch identity and IR shape.
func canLowerDirectBranches(release *canonicalReleaseFunction) bool {
	return release == nil || len(release.bindings) == 0 && len(release.expected) == 0 &&
		release.guardedView == nil && release.guardedViewV3 == nil &&
		release.loopCurrentOwnerV1 == nil && len(release.asyncFramesBySource) == 0
}
