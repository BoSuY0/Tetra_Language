package lower

import (
	"tetra_language/compiler/frontend/syntax"
	"tetra_language/compiler/ir/model"
)

func (l *lowerer) capturePortableBufferResult(call *frontend.CallExpr, owner, slots int) bool {
	sig := l.funcs[call.Name]
	if sig.Extern != "" || sig.ThrowsType != "" || sig.ReturnOwnership == "borrow" ||
		sig.ReturnSlots != 2 || slots < 2 {
		return false
	}
	switch sig.ReturnType {
	case "[]u8", "[]u16", "[]i32":
	default:
		return false
	}
	// The first lane identifies the bounded owner. TSIR replaces both lanes
	// with an owner and a count, and checks every move before code generation.
	saved := l.allocScratchSlots(slots - 1)
	for i := slots - 2; i >= 0; i-- {
		l.emit(ir.IRInstr{Kind: ir.IRStoreLocal, Local: saved + i, Pos: call.At})
	}
	l.emit(ir.IRInstr{Kind: ir.IRStoreLocal, Local: owner, Pos: call.At})
	l.emit(ir.IRInstr{Kind: ir.IRLoadLocal, Local: owner, Pos: call.At})
	for i := 0; i < slots-1; i++ {
		l.emit(ir.IRInstr{Kind: ir.IRLoadLocal, Local: saved + i, Pos: call.At})
	}
	l.callResultOwnerTokens[call] = owner
	return true
}
