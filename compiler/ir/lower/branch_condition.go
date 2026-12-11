package lower

import (
	"fmt"
	"slices"

	"tetra_language/compiler/frontend/syntax"
	"tetra_language/compiler/ir/model"
	"tetra_language/compiler/ir/scalar"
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

// replayIntegerCondition copies and inverts a small integer test. The caller
// sets its branch target. A checked read keeps its check and source position.
func replayIntegerCondition(code []ir.IRInstr, requireCheckedRead bool) []ir.IRInstr {
	if len(code) < 4 || len(code) > 12 || code[len(code)-1].Kind != ir.IRJmpIfZero {
		return nil
	}
	checked := false
	for i := range code {
		if code[i].Volatile || code[i].HasReleaseAuthorityV1() || code[i].HasMemoryRawBounds ||
			code[i].ProofID != "" || code[i].BoundsProven || code[i].HasGuardedConsumeTransportV2 {
			return nil
		}
	}
	for i := range code[:len(code)-2] {
		instr := &code[i]
		switch instr.Kind {
		case ir.IRLoadLocal, ir.IRConstI32, ir.IRConstI64, ir.IRConstU32:
		case ir.IRIndexLoadI32, ir.IRIndexLoadU8, ir.IRIndexLoadU16:
			checked = true
		default:
			if !totalIntegerArithmetic(instr) {
				return nil
			}
		}
	}
	if requireCheckedRead && !checked {
		return nil
	}
	cmp := &code[len(code)-2]
	info, ok := ir.LegacyIntegerOperation(cmp.Kind)
	if !ok && cmp.Kind == ir.IRScalar {
		var err error
		info, err = ir.DecodeScalar(cmp)
		ok = err == nil
	}
	if !ok || !info.Kind.Integer() || !info.Op.Comparison() {
		return nil
	}
	// Each pair contains a relation and its inverse for integer operands.
	inverse := [...]ir.ScalarOp{
		ir.ScalarEq: ir.ScalarNe, ir.ScalarNe: ir.ScalarEq,
		ir.ScalarLt: ir.ScalarGe, ir.ScalarLe: ir.ScalarGt,
		ir.ScalarGt: ir.ScalarLe, ir.ScalarGe: ir.ScalarLt,
	}
	replay := slices.Clone(code)
	replay[len(code)-2] = ir.ScalarInstruction(inverse[info.Op], info.Kind, scalar.Invalid, cmp.Pos)
	return replay
}

// A false guard at the end of the body does not need to run the same test at
// the start of the next iteration. The empty arm must lead straight to the
// loop latch, with no cleanup or other observable work.
func threadRepeatedLoopGuard(code []ir.IRInstr, exit int) {
	const guardSize = 4
	if len(code) <= guardSize || code[0].Kind != ir.IRLoadLocal ||
		code[1].Kind != ir.IRLoadLocal || code[3].Kind != ir.IRJmpIfZero ||
		code[3].Label != exit {
		return
	}
	end := &code[len(code)-1]
	if end.Kind != ir.IRLabel {
		return
	}
	for at := guardSize; at+guardSize < len(code); at++ {
		jump := &code[at+guardSize-1]
		if jump.Kind != ir.IRJmpIfZero || jump.Label != end.Label {
			continue
		}
		match := true
		for i := 0; i < guardSize-1; i++ {
			a, b := &code[i], &code[at+i]
			match = match && a.Kind == b.Kind && a.Local == b.Local &&
				a.Imm == b.Imm && a.Imm64 == b.Imm64 && !a.Volatile && !b.Volatile &&
				!a.HasReleaseAuthorityV1() && !b.HasReleaseAuthorityV1()
		}
		if match {
			jump.Label = exit
		}
	}
}

// Only repeat a guard whose relation can be evaluated from private scalar
// locals. The emitted tests are also compared before bypassing the latch.
func (l *lowerer) repeatsTailLoopGuard(loop *frontend.WhileStmt) bool {
	if len(loop.Body) == 0 {
		return false
	}
	tail, ok := loop.Body[len(loop.Body)-1].(*frontend.IfStmt)
	if !ok || len(tail.Else) != 0 {
		return false
	}
	outer, outerOK := loop.Cond.(*frontend.BinaryExpr)
	inner, innerOK := tail.Cond.(*frontend.BinaryExpr)
	if !outerOK || !innerOK || outer.Op != inner.Op {
		return false
	}
	lhs, rhs := simpleExprPath(outer.Left), simpleExprPath(outer.Right)
	return lhs != "" && rhs != "" && lhs == simpleExprPath(inner.Left) &&
		rhs == simpleExprPath(inner.Right) && l.integerScalarLocal(lhs) && l.integerScalarLocal(rhs)
}
