package lower

import (
	"math/bits"

	"tetra_language/compiler/frontend/syntax"
	"tetra_language/compiler/ir/model"
	"tetra_language/compiler/runtime/runtimeabi"
	"tetra_language/compiler/sema/semantics"
)

const compactYieldSymbol = "__tetra_actor_yield_now"

// A poll and one leaf run on a scheduler stack, not an Actor stack.
const compactMaxNativeSlots = 512

type compactCallees struct {
	functions  map[string]ir.IRFunc
	signatures map[string]semantics.FuncSig
	modules    map[string]string
}

type compactSuspension struct {
	label  int
	depth  int
	locals []int
}

type compactFutureFlow struct {
	edges   [][2]int
	depths  []int
	labels  map[int]int
	largest int
}

// lowerCompactFuture keeps live locals and operands across each cooperative
// suspension. Code that can block, use an Actor identity, or keep ownership on
// a native stack still uses the ordinary Actor-backed entry.
func lowerCompactFuture(
	target ir.IRFunc, sig semantics.FuncSig, callees compactCallees,
) (ir.IRFunc, int, bool) {
	maxWords := runtimeabi.CompactFuturePayloadWords
	words := max(target.ParamSlots, target.ReturnSlots)
	if !compactFutureEligible(target, sig, callees) || words > maxWords {
		return ir.IRFunc{}, 0, false
	}
	flow, ok := analyzeCompactFutureFlow(target)
	if !ok {
		return ir.IRFunc{}, 0, false
	}
	states := make([]compactSuspension, 0)
	scratch := target.ReturnSlots
	var liveness compactFutureLiveness
	for i, ins := range target.Instrs {
		if flow.depths[i] < 0 || !isCompactSuspension(ins) {
			continue
		}
		if i+1 == len(target.Instrs) {
			return ir.IRFunc{}, 0, false
		}
		if len(states) == 0 {
			liveness, ok = computeCompactFutureLiveness(target, flow)
			if !ok {
				return ir.IRFunc{}, 0, false
			}
		}
		state := compactSuspension{
			label: flow.largest + len(states) + 1,
			depth: flow.depths[i], locals: liveness.liveSlots(i + 1),
		}
		words = max(words, len(state.locals)+state.depth)
		if words > maxWords {
			return ir.IRFunc{}, 0, false
		}
		scratch = max(scratch, state.depth)
		states = append(states, state)
	}
	body := emitCompactFuture(target, flow, states)
	localKinds := make([]ir.IRScalarKindV1, 1+target.LocalSlots+scratch)
	localKinds[0] = ir.IRScalarI64V1
	copy(localKinds[1:1+target.LocalSlots], target.LocalScalarKinds)
	for i := 1 + target.LocalSlots; i < len(localKinds); i++ {
		localKinds[i] = ir.IRScalarI64V1
	}
	return ir.IRFunc{
		Name: futureEntryPrefix + target.Name, ParamSlots: 1, ReturnSlots: 1,
		LocalSlots: len(localKinds), ParamScalarKinds: localKinds[:1],
		LocalScalarKinds: localKinds, Instrs: body,
	}, words, true
}

func compactFutureEligible(
	target ir.IRFunc, sig semantics.FuncSig, callees compactCallees,
) bool {
	if !sig.Async || target.RequiresMemDomain || target.RequiresPrivacyContext ||
		target.ExportName != "" || target.Driver != (frontend.DriverAttributes{}) ||
		target.Policy.HasBudget || target.Policy.HasConsent || sig.TouchesMutableGlobals ||
		len(target.OwnedParams) != 0 || len(target.Instrs) == 0 ||
		target.LocalSlots > compactMaxNativeSlots {
		return false
	}
	for _, effect := range sig.Effects {
		if effect != "runtime" && effect != "actors" {
			return false
		}
	}
	for _, ins := range target.Instrs {
		if ins.Kind == ir.IRCall {
			if ins.CABI != nil || ins.RequiresMemDomain || ins.RequiresPrivacyContext ||
				ins.ReleasePlan.PlanID != "" || ins.HasGuardedConsumeTransportV2 {
				return false
			}
			if !isCompactYield(ins) && !callees.plainLeaf(target.Name, ins.Name) {
				return false
			}
		} else if !isCompactScalarInstruction(ins.Kind) {
			return false
		}
	}
	return true
}

func isCompactScalarInstruction(kind ir.IRInstrKind) bool {
	switch kind {
	case ir.IRLabel, ir.IRJmp, ir.IRJmpIfZero, ir.IRReturn, ir.IRTrap,
		ir.IRLoadLocal, ir.IRStoreLocal, ir.IRConstI32, ir.IRConstU32, ir.IRConstI64,
		ir.IRAddI32, ir.IRSubI32, ir.IRNegI32, ir.IRMulI32, ir.IRDivI32, ir.IRModI32,
		ir.IRCmpEqI32, ir.IRCmpLtI32, ir.IRCmpGtI32, ir.IRCmpGeI32, ir.IRCmpLeI32,
		ir.IRCmpNeI32, ir.IRAddU32, ir.IRSubU32, ir.IRMulU32, ir.IRDivU32, ir.IRModU32,
		ir.IRCmpEqU32, ir.IRCmpLtU32, ir.IRCmpGtU32, ir.IRCmpGeU32, ir.IRCmpLeU32,
		ir.IRCmpNeU32, ir.IRAddI64, ir.IRSubI64, ir.IRNegI64, ir.IRMulI64, ir.IRDivI64,
		ir.IRModI64, ir.IRCmpEqI64, ir.IRCmpLtI64, ir.IRCmpGtI64, ir.IRCmpGeI64,
		ir.IRCmpLeI64, ir.IRCmpNeI64, ir.IRI64FromI32, ir.IRI64FromU32, ir.IRScalar:
		return true
	default:
		return false
	}
}

func isCompactYield(ins ir.IRInstr) bool {
	return ins.Kind == ir.IRCall && ins.Name == compactYieldSymbol &&
		ins.ArgSlots == 0 && ins.RetSlots == 1
}

func isCompactSuspension(ins ir.IRInstr) bool {
	return ins.Kind == ir.IRCall && (isCompactYield(ins) || ins.HasAsyncSuspendPoint)
}

// A pure signature alone does not prove that an async callee cannot await.
// Check the leaf body in the same module, which owns the cached resume code.
func (c compactCallees) plainLeaf(caller, name string) bool {
	sig := c.signatures[name]
	fn, found := c.functions[name]
	if !found || c.modules[caller] != c.modules[name] || !sig.ReleaseContractLocal ||
		sig.Extern != "" || sig.TouchesMutableGlobals || sig.HasBudget || len(sig.Effects) != 0 ||
		sig.ThrowsType != "" || fn.RequiresMemDomain || fn.RequiresPrivacyContext ||
		fn.Driver != (frontend.DriverAttributes{}) || fn.Policy.HasBudget || fn.Policy.HasConsent ||
		len(fn.OwnedParams) != 0 || len(fn.Instrs) == 0 || fn.LocalSlots > compactMaxNativeSlots {
		return false
	}
	for _, ins := range fn.Instrs {
		if !isCompactScalarInstruction(ins.Kind) {
			return false
		}
	}
	_, ok := analyzeCompactFutureFlow(fn)
	return ok
}

func analyzeCompactFutureFlow(target ir.IRFunc) (compactFutureFlow, bool) {
	f := compactFutureFlow{
		edges:  make([][2]int, len(target.Instrs)),
		depths: make([]int, len(target.Instrs)),
		labels: make(map[int]int),
	}
	for i, ins := range target.Instrs {
		f.depths[i] = -1
		if ins.Kind == ir.IRLabel {
			f.labels[ins.Label] = i
			f.largest = max(f.largest, ins.Label)
		}
	}
	for i, ins := range target.Instrs {
		next := i + 1
		if next == len(target.Instrs) {
			next = -1
		}
		switch ins.Kind {
		case ir.IRJmp:
			f.edges[i] = [2]int{f.labels[ins.Label], -1}
		case ir.IRJmpIfZero:
			f.edges[i] = [2]int{f.labels[ins.Label], next}
		case ir.IRReturn, ir.IRTrap:
			f.edges[i] = [2]int{-1, -1}
		default:
			f.edges[i] = [2]int{next, -1}
		}
	}
	f.depths[0] = 0
	todo := []int{0}
	for len(todo) > 0 {
		i := todo[len(todo)-1]
		todo = todo[:len(todo)-1]
		pop, push, ok := ir.StackEffect(&target.Instrs[i])
		if !ok || pop > f.depths[i] {
			return compactFutureFlow{}, false
		}
		depth := f.depths[i] - pop + push
		if depth > compactMaxNativeSlots {
			return compactFutureFlow{}, false
		}
		for _, next := range f.edges[i] {
			if next < 0 || f.depths[next] == depth {
				continue
			}
			if f.depths[next] >= 0 {
				return compactFutureFlow{}, false
			}
			f.depths[next] = depth
			todo = append(todo, next)
		}
	}
	return f, true
}

type compactFutureLiveness struct {
	words int
	in    []uint64
}

func (l compactFutureLiveness) liveSlots(i int) []int {
	var slots []int
	for word, mask := range l.in[i*l.words : (i+1)*l.words] {
		for mask != 0 {
			bit := bits.TrailingZeros64(mask)
			slots = append(slots, word*64+bit)
			mask &= mask - 1
		}
	}
	return slots
}

func computeCompactFutureLiveness(
	target ir.IRFunc, flow compactFutureFlow,
) (compactFutureLiveness, bool) {
	words := (target.LocalSlots + 63) / 64
	if words == 0 {
		return compactFutureLiveness{}, true
	}
	// Bound the compiler's temporary analysis space independently of the
	// runtime frame size. Large functions can still use the ordinary entry.
	const analysisWordBudget = 1 << 20
	if len(target.Instrs) > analysisWordBudget/words {
		return compactFutureLiveness{}, false
	}
	liveness := compactFutureLiveness{words: words, in: make([]uint64, len(target.Instrs)*words)}
	predecessors := make([][]int, len(target.Instrs))
	queued := make([]bool, len(target.Instrs))
	todo := make([]int, 0, len(target.Instrs))
	for i, depth := range flow.depths {
		if depth < 0 {
			continue
		}
		for _, next := range flow.edges[i] {
			if next >= 0 {
				predecessors[next] = append(predecessors[next], i)
			}
		}
		todo = append(todo, i)
		queued[i] = true
	}
	for len(todo) > 0 {
		i := todo[len(todo)-1]
		todo = todo[:len(todo)-1]
		queued[i] = false
		ins := target.Instrs[i]
		changed := false
		for word := range words {
			var nextMask uint64
			for _, next := range flow.edges[i] {
				if next >= 0 {
					nextMask |= liveness.in[next*words+word]
				}
			}
			if ins.Local/64 == word {
				mask := uint64(1) << (ins.Local % 64)
				if ins.Kind == ir.IRLoadLocal {
					nextMask |= mask
				} else if ins.Kind == ir.IRStoreLocal {
					nextMask &^= mask
				}
			}
			cell := &liveness.in[i*words+word]
			changed = changed || *cell != nextMask
			*cell = nextMask
		}
		if changed {
			for _, prev := range predecessors[i] {
				if !queued[prev] {
					todo = append(todo, prev)
					queued[prev] = true
				}
			}
		}
	}
	return liveness, true
}

func emitCompactFuture(
	target ir.IRFunc, flow compactFutureFlow, states []compactSuspension,
) []ir.IRInstr {
	var body []ir.IRInstr
	load := func(width int32, offset int) {
		body = append(body, ir.IRInstr{Kind: ir.IRLoadLocal, Local: 0},
			ir.IRInstr{Kind: ir.IRRawLoad, Imm: width, Imm64: uint64(offset)})
	}
	constant := func(value int32) ir.IRInstr { return ir.IRInstr{Kind: ir.IRConstI32, Imm: value} }
	payload := func(word int) int { return runtimeabi.CompactFutureDataOffset + word*8 }
	writeSlot := func(slot, word int) {
		body = append(body, ir.IRInstr{Kind: ir.IRLoadLocal, Local: 0},
			ir.IRInstr{Kind: ir.IRLoadLocal, Local: slot},
			ir.IRInstr{Kind: ir.IRRawStore, Imm: 8, Imm64: uint64(payload(word))})
	}
	returnStatus := func(status int32) {
		body = append(body, constant(status), ir.IRInstr{Kind: ir.IRReturn})
	}
	nextLabel := flow.largest + len(states) + 1
	scratch := 1 + target.LocalSlots
	for i, state := range states {
		load(4, runtimeabi.CompactFutureStateOffset)
		body = append(body, constant(int32(i+1)), ir.IRInstr{Kind: ir.IRCmpEqI32},
			ir.IRInstr{Kind: ir.IRJmpIfZero, Label: nextLabel})
		for word, local := range state.locals {
			load(8, payload(word))
			body = append(body, ir.IRInstr{Kind: ir.IRStoreLocal, Local: local + 1})
		}
		for operand := range state.depth {
			load(8, payload(len(state.locals)+operand))
			body = append(body, ir.IRInstr{Kind: ir.IRStoreLocal, Local: scratch + operand})
		}
		body = append(body, ir.IRInstr{Kind: ir.IRJmp, Label: state.label},
			ir.IRInstr{Kind: ir.IRLabel, Label: nextLabel})
		nextLabel++
	}
	load(4, runtimeabi.CompactFutureStateOffset)
	body = append(body, ir.IRInstr{Kind: ir.IRJmpIfZero, Label: nextLabel},
		ir.IRInstr{Kind: ir.IRTrap}, ir.IRInstr{Kind: ir.IRLabel, Label: nextLabel})
	for param := range target.ParamSlots {
		load(8, payload(param))
		body = append(body, ir.IRInstr{Kind: ir.IRStoreLocal, Local: param + 1})
	}
	stateIndex := 0
	for i, ins := range target.Instrs {
		if isCompactSuspension(ins) && flow.depths[i] >= 0 {
			state := states[stateIndex]
			stateIndex++
			for operand := state.depth - 1; operand >= 0; operand-- {
				body = append(body, ir.IRInstr{Kind: ir.IRStoreLocal, Local: scratch + operand})
			}
			for word, local := range state.locals {
				writeSlot(local+1, word)
			}
			for operand := range state.depth {
				writeSlot(scratch+operand, len(state.locals)+operand)
			}
			body = append(body, ir.IRInstr{Kind: ir.IRLoadLocal, Local: 0},
				constant(int32(stateIndex)), ir.IRInstr{Kind: ir.IRRawStore, Imm: 4,
					Imm64: runtimeabi.CompactFutureStateOffset})
			returnStatus(runtimeabi.CompactFuturePending)
			body = append(body, ir.IRInstr{Kind: ir.IRLabel, Label: state.label, Pos: ins.Pos})
			for operand := range state.depth {
				body = append(body, ir.IRInstr{Kind: ir.IRLoadLocal, Local: scratch + operand})
			}
		}
		if isCompactYield(ins) {
			body = append(body, constant(0))
			continue
		}
		switch ins.Kind {
		case ir.IRLoadLocal, ir.IRStoreLocal:
			ins.Local++
		case ir.IRCall:
			ins.HasAsyncSuspendPoint = false
			ins.AsyncSuspendPoint = ir.IRAsyncSuspendPointV1{}
			ins.RequirementUses &^= ir.IRRequirementTaskResultV1
		case ir.IRReturn:
			for slot := target.ReturnSlots - 1; slot >= 0; slot-- {
				body = append(body, ir.IRInstr{Kind: ir.IRStoreLocal, Local: scratch + slot})
			}
			for slot := range target.ReturnSlots {
				writeSlot(scratch+slot, slot)
			}
			returnStatus(runtimeabi.CompactFutureReady)
			continue
		}
		body = append(body, ins)
	}
	return body
}
