package lower

import (
	"tetra_language/compiler/frontend/syntax"
	"tetra_language/compiler/ir/model"
	"tetra_language/compiler/opt/layoutopt"
)

func (l *lowerer) loadRawBoolSum(
	optional bool, encoding layoutopt.BoolSumStorage, ptr, offset int, at frontend.Position,
) {
	l.loadRawLane(ptr, offset, 1, false, at)
	code := l.saveStorageValue("i32", 1, at)
	compare := func(op ir.IRInstrKind, value int32) {
		l.emit(ir.IRInstr{Kind: ir.IRLoadLocal, Local: code, Pos: at})
		l.emit(ir.IRInstr{Kind: ir.IRConstI32, Imm: value, Pos: at})
		l.emit(ir.IRInstr{Kind: op, Pos: at})
	}
	valid := l.newLabel()
	compare(ir.IRCmpGtI32, 2)
	l.emit(ir.IRInstr{Kind: ir.IRJmpIfZero, Label: valid, Pos: at})
	l.emit(ir.IRInstr{Kind: ir.IRTrap, Pos: at})
	l.emit(ir.IRInstr{Kind: ir.IRLabel, Label: valid, Pos: at})
	tagOp, tagValue, trueValue := ir.IRCmpNeI32, int32(0), int32(2)
	if encoding == layoutopt.BoolSumValueFirst {
		tagOp, tagValue, trueValue = ir.IRCmpEqI32, 2, 1
	}
	if optional {
		compare(ir.IRCmpEqI32, trueValue)
		compare(tagOp, tagValue)
	} else {
		compare(tagOp, tagValue)
		compare(ir.IRCmpEqI32, trueValue)
	}
}

func (l *lowerer) storeRawBoolSum(
	optional bool, encoding layoutopt.BoolSumStorage, ptr, offset, value int, at frontend.Position,
) {
	tag, bit := value, value+1
	if optional {
		tag, bit = bit, tag
	}
	l.emit(ir.IRInstr{Kind: ir.IRLoadLocal, Local: ptr, Pos: at})
	if encoding == layoutopt.BoolSumEmptyFirst {
		// Empty is zero. A present value stores its Bool value plus one.
		l.emit(ir.IRInstr{Kind: ir.IRLoadLocal, Local: bit, Pos: at})
		l.emit(ir.IRInstr{Kind: ir.IRConstI32, Imm: 1, Pos: at})
		l.emit(ir.IRInstr{Kind: ir.IRAddI32, Pos: at})
		l.emit(ir.IRInstr{Kind: ir.IRLoadLocal, Local: tag, Pos: at})
		l.emit(ir.IRInstr{Kind: ir.IRMulI32, Pos: at})
	} else {
		// The Bool arm keeps zero and one. The empty arm uses two.
		l.emit(ir.IRInstr{Kind: ir.IRConstI32, Imm: 1, Pos: at})
		l.emit(ir.IRInstr{Kind: ir.IRLoadLocal, Local: tag, Pos: at})
		l.emit(ir.IRInstr{Kind: ir.IRSubI32, Pos: at})
		l.emit(ir.IRInstr{Kind: ir.IRLoadLocal, Local: bit, Pos: at})
		l.emit(ir.IRInstr{Kind: ir.IRMulI32, Pos: at})
		l.emit(ir.IRInstr{Kind: ir.IRLoadLocal, Local: tag, Pos: at})
		l.emit(ir.IRInstr{Kind: ir.IRConstI32, Imm: 2, Pos: at})
		l.emit(ir.IRInstr{Kind: ir.IRMulI32, Pos: at})
		l.emit(ir.IRInstr{Kind: ir.IRAddI32, Pos: at})
	}
	l.emit(ir.IRInstr{Kind: ir.IRRawStore, Imm: 1, Imm64: uint64(offset), Pos: at})
}
