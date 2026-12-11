package lower

import (
	"math"
	"slices"

	"tetra_language/compiler/frontend/syntax"
	"tetra_language/compiler/ir/model"
	"tetra_language/compiler/ir/scalar"
)

// A bounded recurrence can run several steps after one check of the
// accumulator and the remaining length. Each step still tests the term.
func (l *lowerer) emitBoundedRecurrencePrefix(t *collectionContinueThread) {
	const updateSize = 7
	const maxSteps = 4
	if len(t.inner.Then) != 3 || len(l.instrs) < updateSize || len(t.prefix) < 5 ||
		t.prefix[0].Kind != ir.IRLoadLocal || t.prefix[1].Kind != ir.IRLoadLocal ||
		t.prefix[2].Kind != ir.IRLoadLocal || t.prefix[2].Local != t.indexLocal {
		return
	}
	switch t.prefix[3].Kind {
	case ir.IRIndexLoadI32Unchecked, ir.IRIndexLoadU8Unchecked, ir.IRIndexLoadU16Unchecked:
		if t.prefix[3].ProofID == "" {
			return
		}
	default:
		return
	}
	guard, ok := t.inner.Then[0].(*frontend.IfStmt)
	if !ok || len(guard.Else) != 0 || len(guard.Then) != 1 {
		return
	}
	if _, returns := guard.Then[0].(*frontend.ReturnStmt); !returns {
		return
	}
	if _, assigns := t.inner.Then[1].(*frontend.AssignStmt); !assigns {
		return
	}
	limit, ok := l.branchInterval(guard.Cond)
	if !ok || limit.kind != scalar.I32 || limit.high != limit.mask || limit.low <= limit.signBit {
		return
	}
	term, ok := l.branchInterval(t.inner.Cond)
	if !ok || term.kind.Signed() || term.low != 0 || term.high > math.MaxInt32 {
		return
	}
	acc := l.locals[limit.local.Name].Base
	arg := l.locals[term.local.Name].Base
	base, length := t.prefix[0].Local, t.prefix[1].Local
	if acc == arg || acc == t.stateLocal || acc == t.indexLocal || acc == t.endLocal ||
		acc == base || acc == length {
		return
	}
	update := l.instrs[len(l.instrs)-updateSize:]
	if update[0].Kind != ir.IRLoadLocal || update[0].Local != acc ||
		update[1].Kind != ir.IRConstI32 || update[1].Imm < 2 || update[2].Kind != ir.IRMulI32 ||
		update[3].Kind != ir.IRLoadLocal || update[3].Local != arg ||
		update[5].Kind != ir.IRAddI32 || update[6].Kind != ir.IRStoreLocal || update[6].Local != acc {
		return
	}
	cast, err := ir.DecodeScalar(&update[4])
	if err != nil || cast.Op != ir.ScalarCast || cast.Kind != term.kind || cast.Other != scalar.I32 {
		return
	}
	for i := range update {
		in := &update[i]
		if in.Volatile || in.HasReleaseAuthorityV1() || in.HasMemoryRawBounds || in.ProofID != "" ||
			in.BoundsProven || in.HasGuardedConsumeTransportV2 || in.RequirementUses != 0 {
			return
		}
	}
	for _, in := range t.prefix {
		if in.Kind == ir.IRStoreLocal && (in.Local == acc || in.Local == t.indexLocal ||
			in.Local == t.endLocal || in.Local == base || in.Local == length) {
			return
		}
	}
	factor, largestTerm := int64(update[1].Imm), int64(term.high)
	safe := int64(limit.low^limit.signBit) - 1
	if safe*factor+largestTerm > math.MaxInt32 {
		return
	}
	// The original overflow guard accepts 0 <= acc <= safe. Solve
	// safe >= acc * factor + largestTerm for each earlier step.
	steps := 1
	for steps < maxSteps && safe >= largestTerm+factor {
		safe = (safe - largestTerm) / factor
		steps++
	}
	if steps < 3 {
		return
	}
	stop := replayIntegerCondition(t.repeat, false)
	if stop == nil {
		return
	}
	stop[len(stop)-1].Label = t.innerExit
	update = slices.Clone(update)
	fallback := l.newLabel()
	// The unsigned comparison also rejects negative accumulators.
	l.emit(ir.IRInstr{Kind: ir.IRLoadLocal, Local: acc, Pos: t.at})
	l.emit(ir.IRInstr{Kind: ir.IRConstU32, Imm64: uint64(safe), Pos: t.at})
	l.emit(ir.IRInstr{Kind: ir.IRCmpLeU32, Pos: t.at})
	l.emit(ir.IRInstr{Kind: ir.IRJmpIfZero, Label: fallback, Pos: t.at})
	// The current index is in [0, end). Thus end - index cannot overflow.
	// If it exceeds steps, every index in the prefix is still below end.
	l.emit(ir.IRInstr{Kind: ir.IRLoadLocal, Local: t.endLocal, Pos: t.at})
	l.emit(ir.IRInstr{Kind: ir.IRLoadLocal, Local: t.indexLocal, Pos: t.at})
	l.emit(ir.IRInstr{Kind: ir.IRSubI32, Pos: t.at})
	l.emit(ir.IRInstr{Kind: ir.IRConstI32, Imm: int32(steps), Pos: t.at})
	l.emit(ir.IRInstr{Kind: ir.IRCmpGtI32, Pos: t.at})
	l.emit(ir.IRInstr{Kind: ir.IRJmpIfZero, Label: fallback, Pos: t.at})
	for range steps {
		l.advanceCollectionIndex(t.indexLocal, t.at)
		for _, in := range t.prefix {
			l.emit(in)
		}
		for _, in := range stop {
			l.emit(in)
		}
		for _, in := range update {
			l.emit(in)
		}
	}
	l.emit(ir.IRInstr{Kind: ir.IRLabel, Label: fallback, Pos: t.at})
}
