package lower

import (
	"strings"

	"tetra_language/compiler/frontend/syntax"
	"tetra_language/compiler/ir/model"
	"tetra_language/compiler/ir/scalar"
	"tetra_language/compiler/sema/semantics"
)

func (l *lowerer) lowerVectorBinary(e *frontend.BinaryExpr, info *semantics.TypeInfo) (int, error) {
	op, ok := scalarIROperator(e.Op)
	if !ok {
		return 0, lowerUnsupportedError(e.At, "unknown vector operator")
	}
	left, err := l.saveVectorOperand(e.Left, info)
	if err != nil {
		return 0, err
	}
	right, err := l.saveVectorOperand(e.Right, info)
	if err != nil {
		return 0, err
	}
	kind, lanes := semantics.ScalarKind(info.ElemType, l.types), info.SlotCount
	if lanes > 1 && ir.PackedVectorOperator(op, kind) && acceptsPackedVector(l.target) &&
		!l.budgetEnabled && l.privacyFailLabel < 0 {
		l.loadStoredSlots(left, lanes, e.At)
		l.loadStoredSlots(right, lanes, e.At)
		l.emit(ir.VectorBinaryInstruction(op, kind, lanes, e.At))
		return lanes, nil
	}
	other := scalar.Invalid
	if op.Shift() {
		other = kind
	}
	for i := 0; i < lanes; i++ {
		l.loadStoredSlots(left+i, 1, e.At)
		l.loadStoredSlots(right+i, 1, e.At)
		l.emit(ir.ScalarInstruction(op, kind, other, e.At))
	}
	return lanes, nil
}

func acceptsPackedVector(target string) bool {
	return strings.HasSuffix(target, "-x64") || strings.HasSuffix(target, "-arm64") ||
		target == "wasm32-web" || target == "wasm32-wasi" || target == "aarch64-freestanding"
}

func (l *lowerer) saveVectorOperand(expr frontend.Expr, info *semantics.TypeInfo) (int, error) {
	slots, err := l.lowerExprAs(expr, info.Name)
	if err != nil {
		return 0, err
	}
	if slots != info.SlotCount {
		return 0, lowerUnsupportedError(expr.Pos(), "vector lane count differs from its checked type")
	}
	return l.saveStorageValue(info.Name, slots, expr.Pos()), nil
}

func (l *lowerer) lowerVectorIndex(e *frontend.IndexExpr, info *semantics.TypeInfo) (int, error) {
	base, err := l.saveVectorOperand(e.Base, info)
	if err != nil {
		return 0, err
	}
	if lane, constant := constantVectorLane(e.Index, info.SlotCount); constant {
		l.loadStoredSlots(base+lane, 1, e.At)
		return 1, nil
	}
	index, err := l.saveVectorIndex(e.Index)
	if err != nil {
		return 0, err
	}
	result := l.storageScratch(info.ElemType, 1)
	l.selectVectorLane(index, info.SlotCount, e.At, func(lane int) {
		l.loadStoredSlots(base+lane, 1, e.At)
		l.emit(ir.IRInstr{Kind: ir.IRStoreLocal, Local: result, Pos: e.At})
	})
	l.loadStoredSlots(result, 1, e.At)
	return 1, nil
}

func (l *lowerer) lowerVectorIndexStore(
	idx *frontend.IndexExpr, value frontend.Expr, info *semantics.TypeInfo,
) error {
	target, _, err := semantics.ResolveFieldAccessType(idx.Base, l.locals, l.globals, l.types)
	if err != nil {
		return err
	}
	lane, constant := constantVectorLane(idx.Index, info.SlotCount)
	index := 0
	if !constant {
		index, err = l.saveVectorIndex(idx.Index)
		if err != nil {
			return err
		}
	}
	slots, err := l.lowerExprAs(value, info.ElemType)
	if err != nil {
		return err
	}
	if slots != 1 {
		return lowerUnsupportedError(idx.At, "vector lane store must use one scalar slot")
	}
	storeKind := ir.IRStoreLocal
	if target.Global {
		storeKind = ir.IRStoreGlobal
	}
	store := func(lane int) {
		l.emit(ir.IRInstr{Kind: storeKind, Local: target.Offset + lane, Pos: idx.At})
	}
	if constant {
		store(lane)
		return nil
	}
	saved := l.saveStorageValue(info.ElemType, 1, idx.At)
	l.selectVectorLane(index, info.SlotCount, idx.At, func(lane int) {
		l.loadStoredSlots(saved, 1, idx.At)
		store(lane)
	})
	return nil
}

func constantVectorLane(expr frontend.Expr, lanes int) (int, bool) {
	if number, ok := expr.(*frontend.NumberExpr); ok && number.Literal.MagnitudeU64 < uint64(lanes) {
		return int(number.Literal.MagnitudeU64), true
	}
	return 0, false
}

func (l *lowerer) saveVectorIndex(expr frontend.Expr) (int, error) {
	slots, err := l.lowerExpr(expr)
	if err != nil {
		return 0, err
	}
	if slots != 1 {
		return 0, lowerUnsupportedError(expr.Pos(), "vector index must use one scalar slot")
	}
	return l.saveStorageValue("i32", 1, expr.Pos()), nil
}

func (l *lowerer) selectVectorLane(index, count int, at frontend.Position, use func(int)) {
	trap, done := l.newLabel(), l.newLabel()
	l.vectorLaneTest(index, count, trap, at)
	var descend func(first, count int)
	descend = func(first, count int) {
		if count == 1 {
			use(first)
			l.emit(ir.IRInstr{Kind: ir.IRJmp, Label: done, Pos: at})
			return
		}
		left := count / 2
		right := l.newLabel()
		l.vectorLaneTest(index, first+left, right, at)
		descend(first, left)
		l.emit(ir.IRInstr{Kind: ir.IRLabel, Label: right, Pos: at})
		descend(first+left, count-left)
	}
	descend(0, count)
	l.emit(ir.IRInstr{Kind: ir.IRLabel, Label: trap, Pos: at})
	l.emit(ir.IRInstr{Kind: ir.IRTrap, Pos: at})
	l.emit(ir.IRInstr{Kind: ir.IRLabel, Label: done, Pos: at})
}

func (l *lowerer) vectorLaneTest(index, limit, target int, at frontend.Position) {
	l.loadStoredSlots(index, 1, at)
	l.emit(ir.IRInstr{Kind: ir.IRConstU32, Imm64: uint64(limit), Pos: at})
	l.emit(ir.IRInstr{Kind: ir.IRCmpLtU32, Pos: at})
	l.emit(ir.IRInstr{Kind: ir.IRJmpIfZero, Label: target, Pos: at})
}
