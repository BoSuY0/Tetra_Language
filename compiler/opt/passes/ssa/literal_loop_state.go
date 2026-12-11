package ssa

import (
	"tetra_language/compiler/ir/model"
	"tetra_language/compiler/ir/plir"
	"tetra_language/compiler/ir/ssair"
)

type literalState struct {
	value int32
	known bool
}

type stateVersion struct {
	block int
	state literalState
	save  bool
}

type stateBlock struct {
	code    []ir.IRInstr
	branch  *ir.IRInstr
	targets []int
}

// A loop that only writes literal values to a private local can carry that
// value in its control flow. A copied block still executes its original reads,
// writes, and checks. Unknown entry values retain their original tests.
func specializeLiteralLoopState(fn *ssair.NativeFunction) error {
	p := &fn.Source
	body := p.Body
	if len(p.Blocks) < 4 || len(p.Blocks) > 96 || len(body.Instrs) > 512 ||
		body.Policy.HasBudget || body.Policy.HasConsent || body.RequiresPrivacyContext ||
		len(body.OwnedParams) != 0 || body.ExportABI != nil ||
		body.Driver.Naked || body.Driver.Interrupt {
		return nil
	}
	for i := range body.Instrs {
		in := &body.Instrs[i]
		if !ir.UsesOnlyExplicitLocals(in, &body) || in.Volatile ||
			in.RequirementUses != 0 || in.Kind == ir.IRCall {
			return nil
		}
	}
	for _, b := range p.Blocks {
		if b.StackIn != 0 {
			return nil
		}
	}
	member, local := chooseLiteralLoopState(fn)
	if member == nil {
		return nil
	}
	versions, ok := buildStateBlocks(p, member, local)
	if !ok {
		return nil
	}
	body.Instrs = layoutStateBlocks(versions)
	if len(body.Instrs) > 9*len(p.Body.Instrs)/4 {
		return nil
	}
	rebuilt, err := plir.NativeFromLegalized(body)
	if err != nil {
		return err
	}
	*fn = ssair.NativeFromPLIR(rebuilt)
	fn.Changed = true
	return nil
}

func chooseLiteralLoopState(fn *ssair.NativeFunction) ([]bool, int) {
	flow := ssair.AnalyzeNativeFlow(fn)
	back := make([][]int, len(fn.Blocks))
	for _, i := range flow.Order {
		for _, edge := range fn.Blocks[i].Edges {
			if flow.Dominates(edge.To, i) {
				back[edge.To] = append(back[edge.To], i)
			}
		}
	}
	var best []bool
	bestSlot, bestReads := -1, 2
	for _, header := range flow.Order {
		if len(back[header]) == 0 {
			continue
		}
		member, preheader := naturalLoop(flow, header, back[header])
		if preheader == -1 {
			continue
		}
		if slot, reads := loopStateCandidate(&fn.Source, member, bestReads); slot >= 0 {
			best, bestSlot, bestReads = member, slot, reads
		}
	}
	return best, bestSlot
}

func loopStateCandidate(p *plir.NativeFunction, member []bool, best int) (int, int) {
	type candidate struct {
		reads    int
		values   map[int32]bool
		rejected bool
	}
	slots := make([]candidate, p.Body.LocalSlots)
	for i, b := range p.Blocks {
		if !member[i] {
			continue
		}
		for j := b.Start; j < b.End; j++ {
			in := &p.Body.Instrs[j]
			if in.Local < p.Body.ParamSlots || in.Local >= len(slots) {
				continue
			}
			fact := &slots[in.Local]
			switch in.Kind {
			case ir.IRLoadLocal:
				fact.reads++
			case ir.IRStoreLocal:
				if j == b.Start || p.Body.Instrs[j-1].Kind != ir.IRConstI32 {
					fact.rejected = true
					continue
				}
				if fact.values == nil {
					fact.values = make(map[int32]bool)
				}
				fact.values[p.Body.Instrs[j-1].Imm] = true
			}
		}
	}
	chosen := -1
	for i, fact := range slots {
		if fact.rejected || fact.reads <= best || len(fact.values) < 2 || len(fact.values) > 8 {
			continue
		}
		chosen, best = i, fact.reads
	}
	return chosen, best
}

func buildStateBlocks(p *plir.NativeFunction, member []bool, local int) ([]stateBlock, bool) {
	live := stateLocalLiveness(p, local)
	var order []stateVersion
	ids := make(map[stateVersion]int)
	add := func(v stateVersion) int {
		if !live[v.block] || !member[v.block] && !v.save {
			v.state = literalState{}
			v.save = false
		}
		if id, ok := ids[v]; ok {
			return id
		}
		id := len(order)
		ids[v] = id
		order = append(order, v)
		return id
	}
	add(stateVersion{block: 0})
	var out []stateBlock
	var folded int
	for i := 0; i < len(order); i++ {
		if i >= 192 {
			return nil, false
		}
		v := order[i]
		raw := p.Blocks[v.block]
		code := p.Body.Instrs[raw.Start:raw.End]
		if v.save {
			// Materialize the state only if a path outside the loop reads it.
			out = append(out, stateBlock{
				code: []ir.IRInstr{
					{Kind: ir.IRConstI32, Imm: v.state.value, Pos: code[0].Pos},
					{Kind: ir.IRStoreLocal, Local: local, Pos: code[0].Pos},
				},
				targets: []int{add(stateVersion{block: v.block})},
			})
			continue
		}
		specialized, state, exits, branch := specializeStateBlock(
			code, raw.Successors, v.state, local, member[v.block],
		)
		if len(exits) < len(raw.Successors) {
			folded++
		}
		next := stateBlock{code: specialized, branch: branch}
		for _, to := range exits {
			next.targets = append(next.targets, add(stateVersion{
				block: to, state: state, save: member[v.block] && !member[to] && state.known,
			}))
		}
		out = append(out, next)
	}
	return out, folded >= 3
}

func stateLocalLiveness(p *plir.NativeFunction, local int) []bool {
	live, write := make([]bool, len(p.Blocks)), make([]bool, len(p.Blocks))
	for i, b := range p.Blocks {
		for _, in := range p.Body.Instrs[b.Start:b.End] {
			if in.Local != local {
				continue
			}
			if in.Kind == ir.IRLoadLocal && !write[i] {
				live[i] = true
			}
			if in.Kind == ir.IRStoreLocal {
				write[i] = true
			}
		}
	}
	for change := true; change; {
		change = false
		for i, b := range p.Blocks {
			if live[i] || write[i] {
				continue
			}
			for _, to := range b.Successors {
				if live[to] {
					live[i], change = true, true
					break
				}
			}
		}
	}
	return live
}
