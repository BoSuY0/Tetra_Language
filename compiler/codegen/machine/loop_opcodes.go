package machine

import ir "tetra_language/compiler/ir/model"

// stackLoopMatch consumes the operations and operands of a loop template.
// A template may replace the function only if it accounts for every operation.
type stackLoopMatch struct {
	rest []ir.IRInstr
	bad  bool
}

func (m *stackLoopMatch) take(op ir.IRInstrKind) ir.IRInstr {
	if len(m.rest) == 0 || m.rest[0].Kind != op {
		m.bad = true
		return ir.IRInstr{}
	}
	in := m.rest[0]
	m.rest = m.rest[1:]
	return in
}

func (m *stackLoopMatch) load(locals ...int) {
	for _, local := range locals {
		m.bad = m.take(ir.IRLoadLocal).Local != local || m.bad
	}
}

func (m *stackLoopMatch) store(local int) {
	m.bad = m.take(ir.IRStoreLocal).Local != local || m.bad
}

func (m *stackLoopMatch) constant(value int32) {
	m.bad = m.take(ir.IRConstI32).Imm != value || m.bad
}

func (m *stackLoopMatch) initialize(value int32) int {
	m.constant(value)
	return m.take(ir.IRStoreLocal).Local
}

func (m *stackLoopMatch) indexedHeader(index, length int) (start, end int) {
	start = m.take(ir.IRLabel).Label
	m.load(index, length)
	m.take(ir.IRCmpLtI32)
	end = m.take(ir.IRJmpIfZero).Label
	return start, end
}

func (m *stackLoopMatch) update(local int, arithmetic ir.IRInstrKind) int32 {
	m.load(local)
	step := m.take(ir.IRConstI32).Imm
	m.take(arithmetic)
	m.store(local)
	return step
}

func (m *stackLoopMatch) close(start, end int) {
	m.bad = start < 0 || end < 0 || start == end || m.bad
	m.bad = m.take(ir.IRJmp).Label != start || m.bad
	m.bad = m.take(ir.IRLabel).Label != end || m.bad
}

func (m *stackLoopMatch) returns() bool {
	m.take(ir.IRReturn)
	return !m.bad && len(m.rest) == 0
}
