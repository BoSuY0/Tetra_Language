package lower

import (
	"fmt"

	"tetra_language/compiler/internal/frontend"
	"tetra_language/compiler/internal/ir"
)

const ownedStringConcatBuiltinV12 = "string_concat_v12"

func (l *lowerer) checkedOwnedStringConcatV12(expr *frontend.BinaryExpr) bool {
	if l == nil || l.canonicalRelease == nil ||
		l.canonicalRelease.sourceCheckedProgramV1 == nil || expr == nil {
		return false
	}
	for _, checked := range l.canonicalRelease.sourceCheckedProgramV1.Funcs {
		if checked.Name == l.canonicalRelease.name {
			return checked.ExplicitMemoryRuntimeV2 && checked.StringConcatExprsV12[expr]
		}
	}
	return false
}

// lowerOwnedStringConcatV12 copies two checked String owners into one fresh
// allocation. Both source headers stay unchanged and keep their own tokens.
func (l *lowerer) lowerOwnedStringConcatV12(
	expr *frontend.BinaryExpr,
) (int, bool, error) {
	if !l.checkedOwnedStringConcatV12(expr) {
		return 0, false, nil
	}
	leftSlots, err := l.lowerExpr(expr.Left)
	if err != nil {
		return 0, true, err
	}
	if leftSlots != 2 {
		return 0, true, fmt.Errorf(
			"%s: String concatenation left operand has %d slots, want 2",
			frontend.FormatPos(expr.At),
			leftSlots,
		)
	}
	leftLen := l.allocScratchSlots(1)
	leftPtr := l.allocScratchSlots(1)
	l.emit(ir.IRInstr{Kind: ir.IRStoreLocal, Local: leftLen, Pos: expr.At})
	l.emit(ir.IRInstr{Kind: ir.IRStoreLocal, Local: leftPtr, Pos: expr.At})

	rightSlots, err := l.lowerExpr(expr.Right)
	if err != nil {
		return 0, true, err
	}
	if rightSlots != 2 {
		return 0, true, fmt.Errorf(
			"%s: String concatenation right operand has %d slots, want 2",
			frontend.FormatPos(expr.At),
			rightSlots,
		)
	}
	rightLen := l.allocScratchSlots(1)
	rightPtr := l.allocScratchSlots(1)
	l.emit(ir.IRInstr{Kind: ir.IRStoreLocal, Local: rightLen, Pos: expr.At})
	l.emit(ir.IRInstr{Kind: ir.IRStoreLocal, Local: rightPtr, Pos: expr.At})

	l.emit(ir.IRInstr{Kind: ir.IRLoadLocal, Local: leftLen, Pos: expr.At})
	l.emit(ir.IRInstr{Kind: ir.IRLoadLocal, Local: rightLen, Pos: expr.At})
	l.emit(ir.IRInstr{Kind: ir.IRAddI32, Pos: expr.At})
	allocName := l.allocationNameForAnyBuiltinCall(ownedStringConcatBuiltinV12, expr.At)
	makeInstr, err := l.canonicalAllocationBirthInstr(ir.IRMakeSliceU8, allocName, expr.At)
	if err != nil {
		return 0, true, err
	}
	l.emit(makeInstr)
	dstLen := l.allocScratchSlots(1)
	dstPtr := l.allocScratchSlots(1)
	l.emit(ir.IRInstr{Kind: ir.IRStoreLocal, Local: dstLen, Pos: expr.At})
	l.emit(ir.IRInstr{Kind: ir.IRStoreLocal, Local: dstPtr, Pos: expr.At})

	l.emitCopyLoop(
		leftPtr,
		leftLen,
		dstPtr,
		dstLen,
		ir.IRIndexLoadU8,
		ir.IRIndexStoreU8,
		"",
		expr.At,
	)
	l.emit(ir.IRInstr{Kind: ir.IRLoadLocal, Local: dstPtr, Pos: expr.At})
	l.emit(ir.IRInstr{Kind: ir.IRLoadLocal, Local: dstLen, Pos: expr.At})
	l.emit(ir.IRInstr{Kind: ir.IRLoadLocal, Local: leftLen, Pos: expr.At})
	l.emit(ir.IRInstr{Kind: ir.IRLoadLocal, Local: rightLen, Pos: expr.At})
	l.emit(ir.IRInstr{Kind: ir.IRSliceWindow, Pos: expr.At})
	rightDstLen := l.allocScratchSlots(1)
	rightDstPtr := l.allocScratchSlots(1)
	l.emit(ir.IRInstr{Kind: ir.IRStoreLocal, Local: rightDstLen, Pos: expr.At})
	l.emit(ir.IRInstr{Kind: ir.IRStoreLocal, Local: rightDstPtr, Pos: expr.At})
	l.emitCopyLoop(
		rightPtr,
		rightLen,
		rightDstPtr,
		rightDstLen,
		ir.IRIndexLoadU8,
		ir.IRIndexStoreU8,
		"",
		expr.At,
	)
	l.emit(ir.IRInstr{Kind: ir.IRLoadLocal, Local: dstPtr, Pos: expr.At})
	l.emit(ir.IRInstr{Kind: ir.IRLoadLocal, Local: dstLen, Pos: expr.At})
	return 2, true, nil
}
