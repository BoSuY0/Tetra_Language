package opt

import (
	"fmt"
	"math/rand"
	"reflect"
	"testing"

	"tetra_language/compiler/frontend/syntax"
	"tetra_language/compiler/ir/model"
)

// inlineSmallPureRunForTest inlines like the pass, and writes every round
// into a whole new body.
func inlineSmallPureRunForTest(s *inlineSmallPureState, ctx *PassContext) error {
	prog := ctxProgram(ctx)
	if prog == nil {
		return fmt.Errorf("inline-small-pure: missing IR program")
	}
	s.decisions = nil
	funcs := make(map[string]ir.IRFunc, len(prog.Funcs))
	candidates := make(map[string]inlineCandidate, len(prog.Funcs))
	for _, fn := range prog.Funcs {
		funcs[fn.Name] = fn
		candidates[fn.Name] = analyzeInlineCandidate(fn)
	}
	promoteInlineWrapperCandidates(funcs, candidates)
	for i := range prog.Funcs {
		fn := &prog.Funcs[i]
		localSlots := fn.LocalSlots
		localKinds := append([]ir.IRScalarKindV1(nil), fn.LocalScalarKinds...)
		instrs := append([]ir.IRInstr(nil), fn.Instrs...)
		for {
			next := make([]ir.IRInstr, 0, len(instrs))
			changed := false
			for site, instr := range instrs {
				replacement, ok := s.rewriteInlineCall(
					fn.Name,
					&instr,
					site,
					funcs,
					candidates,
					&localSlots,
					&localKinds,
				)
				if ok {
					next = append(next, replacement...)
					changed = true
					continue
				}
				next = append(next, instr)
			}
			instrs = next
			if !changed {
				break
			}
		}
		fn.LocalSlots = localSlots
		fn.LocalScalarKinds = localKinds
		fn.Instrs = instrs
	}
	return nil
}

var inlinePureKindsForTest = []ir.IRInstrKind{
	ir.IRConstI32, ir.IRLoadLocal, ir.IRStoreLocal, ir.IRAddI32, ir.IRSubI32,
	ir.IRMulI32, ir.IRNegI32, ir.IRCmpEqI32, ir.IRCmpLtI32, ir.IRCmpNeI32,
}

// programForInlineTest builds functions of every kind the pass rules on:
// small pure ones, wrappers around them, and ones it must leave alone. Calls
// name any function, the caller itself and functions that do not exist.
func programForInlineTest(random *rand.Rand, count int) *ir.IRProgram {
	prog := &ir.IRProgram{MainName: "f0"}
	params := make([]int, count+2)
	for f := range params {
		params[f] = random.Intn(3)
	}
	pure := func() ir.IRInstr {
		return ir.IRInstr{
			Kind:  inlinePureKindsForTest[random.Intn(len(inlinePureKindsForTest))],
			Local: random.Intn(4),
			Imm:   int32(random.Intn(9)),
			Pos:   frontend.Position{Line: random.Intn(100)},
		}
	}
	call := func() ir.IRInstr {
		// A call mostly passes what its callee takes.
		callee := random.Intn(count + 2)
		instr := ir.IRInstr{
			Kind: ir.IRCall, Name: fmt.Sprintf("f%d", callee), ArgSlots: params[callee],
			RetSlots: 1, Pos: frontend.Position{Line: random.Intn(100)},
		}
		switch random.Intn(24) {
		case 4:
			instr.ArgSlots++
		case 0:
			instr.HasAsyncSuspendPoint = true
		case 1:
			instr.ReleaseLeafPath = "leaf"
		case 2:
			instr.RetSlots = 2
		case 3:
			instr.HasOwnerToken = true
		}
		return instr
	}
	for f := 0; f < count; f++ {
		fn := ir.IRFunc{
			Name:        fmt.Sprintf("f%d", f),
			ParamSlots:  params[f],
			LocalSlots:  random.Intn(5),
			ReturnSlots: 1,
		}
		body, calls, ret := random.Intn(4), 0, true
		switch kind := random.Intn(30); {
		case kind < 12:
		case kind < 22:
			body, calls = random.Intn(3), 1+random.Intn(3)
		case kind == 22:
			body, calls = 6+random.Intn(8), random.Intn(2)
		case kind == 23:
			fn.Instrs = append(fn.Instrs, ir.IRInstr{Kind: ir.IRLabel, Label: 1})
			calls = random.Intn(3)
		case kind == 24:
			fn.Instrs = append(fn.Instrs, ir.IRInstr{Kind: ir.IRLoadLocal, ProofID: "proof"})
		case kind == 25:
			fn.Policy.HasBudget = true
			calls = random.Intn(3)
		case kind == 26:
			fn.OwnedParams = []ir.IROwnedParam{{Local: 0}}
			calls = random.Intn(3)
		case kind == 27:
			ret = false
			calls = random.Intn(3)
		case kind == 28:
			fn.ReturnSlots = 2
			calls = random.Intn(3)
		default:
			body, ret = 0, false
			if random.Intn(2) == 0 {
				fn.Instrs = []ir.IRInstr{}
			}
		}
		for ; body > 0; body-- {
			fn.Instrs = append(fn.Instrs, pure())
		}
		for ; calls > 0; calls-- {
			at := random.Intn(len(fn.Instrs) + 1)
			fn.Instrs = append(fn.Instrs, ir.IRInstr{})
			copy(fn.Instrs[at+1:], fn.Instrs[at:])
			fn.Instrs[at] = call()
		}
		if ret {
			last := ir.IRInstr{Kind: ir.IRReturn}
			if random.Intn(25) == 0 {
				last.ReleaseLeafPath = "leaf"
			}
			fn.Instrs = append(fn.Instrs, last)
		}
		prog.Funcs = append(prog.Funcs, fn)
	}
	return prog
}

func TestInlineSmallPureRoundsMatchWholeBodyRounds(t *testing.T) {
	random := rand.New(rand.NewSource(20261112))
	inlined, rounds, untouched := 0, 0, 0
	for round := 0; round < 4000; round++ {
		source := programForInlineTest(random, 1+random.Intn(9))
		got, want, given := cloneProgramForTest(source), cloneProgramForTest(source),
			cloneProgramForTest(source)
		// The pass is handed bodies with room to grow into, as the passes
		// before it may leave them.
		for f := range got.Funcs {
			if body := got.Funcs[f].Instrs; len(body) > 0 && random.Intn(2) == 0 {
				got.Funcs[f].Instrs = append(make([]ir.IRInstr, 0, len(body)+8), body...)
			}
		}
		bodies := make([][]ir.IRInstr, len(got.Funcs))
		for f := range got.Funcs {
			bodies[f] = got.Funcs[f].Instrs
		}

		var state, reference inlineSmallPureState
		if err := state.run(&PassContext{Program: got}); err != nil {
			t.Fatalf("round %d: %v", round, err)
		}
		if err := inlineSmallPureRunForTest(&reference, &PassContext{Program: want}); err != nil {
			t.Fatalf("round %d: %v", round, err)
		}
		if !reflect.DeepEqual(got, want) {
			t.Fatalf("round %d: the inlined program differs", round)
		}
		if !reflect.DeepEqual(state.decisions, reference.decisions) {
			t.Fatalf("round %d: decisions = %v, want %v",
				round, state.decisions, reference.decisions)
		}
		for f := range got.Funcs {
			body, referenceBody := got.Funcs[f].Instrs, want.Funcs[f].Instrs
			if body == nil || cap(body) != len(body) || cap(referenceBody) != len(referenceBody) {
				t.Fatalf("round %d: function %d has a body of %d with room for %d (nil: %v)",
					round, f, len(body), cap(body), body == nil)
			}
			// The pass leaves the body it was given as it was, and gives the
			// function another one.
			if !reflect.DeepEqual(bodies[f], given.Funcs[f].Instrs) {
				t.Fatalf("round %d: the body given for function %d was changed", round, f)
			}
			if len(body) > 0 && len(bodies[f]) > 0 && &body[0] == &bodies[f][0] {
				t.Fatalf("round %d: function %d kept the body it was given", round, f)
			}
			if len(body) == len(bodies[f]) {
				untouched++
			}
		}
		calls := map[string]int{}
		for _, decision := range state.decisions {
			if decision.Action == "inlined" {
				inlined++
				calls[decision.Caller]++
			}
		}
		for caller, count := range calls {
			sites := 0
			for _, instr := range given.Funcs[funcIndexForTest(given, caller)].Instrs {
				if instr.Kind == ir.IRCall {
					sites++
				}
			}
			// More inlined calls than the body had sites means a second round.
			if count > sites {
				rounds++
			}
		}
	}
	if inlined < 2000 || rounds < 50 || untouched < 2000 {
		t.Fatalf("the programs gave %d inlined calls, %d bodies of several rounds and "+
			"%d bodies of none", inlined, rounds, untouched)
	}
}

func funcIndexForTest(prog *ir.IRProgram, name string) int {
	for index := range prog.Funcs {
		if prog.Funcs[index].Name == name {
			return index
		}
	}
	return -1
}
