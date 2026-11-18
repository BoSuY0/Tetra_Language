package lower

import (
	"sync"

	"tetra_language/compiler/internal/ir"
)

// instrScratchStart is the room a new scratch buffer has, in instructions.
const instrScratchStart = 1024

// instrScratch is the buffer the instructions of one function are lowered
// into. How many instructions a function lowers to is known only at its end,
// and one instruction is over a kilobyte and a half, so a buffer of its own
// for every function, grown as the function was lowered, cost several times
// what the function kept. A function is lowered into a buffer that the next
// function uses again, and keeps a copy of exactly its size.
type instrScratch struct {
	instrs []ir.IRInstr
}

var instrScratchPool = sync.Pool{New: func() any {
	return &instrScratch{instrs: make([]ir.IRInstr, 0, instrScratchStart)}
}}

// takeInstrScratch gives an empty buffer whose whole room holds zero
// instructions.
func takeInstrScratch() *instrScratch {
	return instrScratchPool.Get().(*instrScratch)
}

// giveBack returns the buffer for the next function. used is what the
// function emitted: the buffer it took, or the one it grew into. It is
// cleared first, so that the next function starts from zero instructions and
// the buffer keeps nothing of this one alive.
func (s *instrScratch) giveBack(used []ir.IRInstr) {
	s.reset(used)
	instrScratchPool.Put(s)
}

func (s *instrScratch) reset(used []ir.IRInstr) {
	clear(used)
	s.instrs = used[:0]
}

// loweredInstrs gives the instructions a function keeps: a list of its own,
// exactly as long as what it holds, with inserted placed before index at of
// emitted. The list is never nil.
func loweredInstrs(emitted []ir.IRInstr, at int, inserted []ir.IRInstr) []ir.IRInstr {
	out := make([]ir.IRInstr, 0, len(emitted)+len(inserted))
	out = append(out, emitted[:at]...)
	out = append(out, inserted...)
	return append(out, emitted[at:]...)
}
