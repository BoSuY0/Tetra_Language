package lower

import (
	"strings"

	"tetra_language/compiler/internal/frontend"
	"tetra_language/compiler/internal/ir"
)

type savedThrowOperands struct {
	success int
	failure int
	active  bool
}

// WASM labels cannot carry operands. Store the payload before branching on
// success; each edge reloads only the payload it uses.
func (l *lowerer) saveThrowOperands(
	ret, throws string, successSlots, errorSlots int, compact bool, at frontend.Position,
) savedThrowOperands {
	if !strings.HasPrefix(l.target, "wasm32-") {
		return savedThrowOperands{}
	}
	status := l.saveStorageValue("i32", 1, at)
	out := savedThrowOperands{active: true}
	if compact {
		out.success = l.saveStorageValue(ret, successSlots, at)
		out.failure = out.success
	} else {
		out.failure = l.saveStorageValue(throws, errorSlots, at)
		out.success = l.saveStorageValue(ret, successSlots, at)
	}
	l.loadStoredSlots(status, 1, at)
	return out
}

func (l *lowerer) loadStoredSlots(base, slots int, at frontend.Position) {
	for slot := 0; slot < slots; slot++ {
		l.emit(ir.IRInstr{Kind: ir.IRLoadLocal, Local: base + slot, Pos: at})
	}
}
