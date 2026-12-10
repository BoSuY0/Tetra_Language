package lower

import (
	"slices"

	"tetra_language/compiler/frontend/syntax"
	"tetra_language/compiler/ir/model"
)

// The prefix can expose a literal bound by discarding an arm. Unroll only
// when the straight-line entry assigns that literal and the body is total.
func (l *lowerer) unrollConstantPrefixLoop(header int, at frontend.Position) bool {
	if l.stackHeight != 0 || header < 2 {
		return false
	}
	loop := l.instrs[header:]
	if len(loop) < 11 || loop[0].Kind != ir.IRLabel || loop[1].Kind != ir.IRLoadLocal ||
		loop[2].Kind != ir.IRLoadLocal || loop[3].Kind != ir.IRCmpLtI32 ||
		loop[4].Kind != ir.IRJmpIfZero {
		return false
	}
	index, bound := loop[1].Local, loop[2].Local
	init := l.instrs[header-2 : header]
	latch := loop[len(loop)-5:]
	if index == bound || init[0].Kind != ir.IRConstI32 || init[0].Imm != 0 ||
		init[1].Kind != ir.IRStoreLocal || init[1].Local != index ||
		latch[0].Kind != ir.IRLoadLocal || latch[0].Local != index ||
		latch[1].Kind != ir.IRConstI32 || latch[1].Imm != 1 ||
		latch[2].Kind != ir.IRAddI32 || latch[3].Kind != ir.IRStoreLocal ||
		latch[3].Local != index || latch[4].Kind != ir.IRJmp || latch[4].Label != loop[0].Label {
		return false
	}
	trips := constantPrefixLoopTrips(l.instrs[:header-2], bound)
	body := loop[5 : len(loop)-5]
	const maxCopiedInstructions = 128
	if trips < 1 || trips > 4 || len(body)*int(trips) > maxCopiedInstructions {
		return false
	}
	for i := range body {
		in := &body[i]
		if !mayUnrollPrefixInstruction(in, index, bound) {
			return false
		}
	}
	body = slices.Clone(body)
	l.instrs = l.instrs[:header]
	for i := range trips {
		for _, in := range body {
			if in.Kind == ir.IRLoadLocal && in.Local == index {
				in = ir.IRInstr{Kind: ir.IRConstI32, Imm: i, Pos: in.Pos}
			}
			l.emit(in)
		}
	}
	l.emit(ir.IRInstr{Kind: ir.IRConstI32, Imm: trips, Pos: at})
	l.emit(ir.IRInstr{Kind: ir.IRStoreLocal, Local: index, Pos: at})
	return true
}

func mayUnrollPrefixInstruction(in *ir.IRInstr, index, bound int) bool {
	if in.Volatile || in.HasReleaseAuthorityV1() || in.ProofID != "" {
		return false
	}
	switch in.Kind {
	case ir.IRStoreLocal:
		return in.Local != index && in.Local != bound
	case ir.IRLoadLocal, ir.IRConstI32, ir.IRConstU32, ir.IRConstI64:
		return true
	default:
		return totalIntegerArithmetic(in)
	}
}

func constantPrefixLoopTrips(prefix []ir.IRInstr, bound int) int32 {
	for i := len(prefix) - 1; i > 0; i-- {
		in := &prefix[i]
		switch in.Kind {
		case ir.IRLabel, ir.IRJmp, ir.IRJmpIfZero, ir.IRCall, ir.IRLocalAddr:
			return 0
		case ir.IRStoreLocal:
			if in.Local == bound {
				if literal := &prefix[i-1]; literal.Kind == ir.IRConstI32 {
					return literal.Imm
				}
				return 0
			}
		}
	}
	return 0
}
