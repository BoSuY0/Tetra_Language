package ssa

import (
	"slices"

	"tetra_language/compiler/internal/ir"
	"tetra_language/compiler/internal/ssair"
)

func hoistLoopInvariants(fn *ssair.NativeFunction) {
	private, ok := localBlocks(fn)
	if !ok {
		return
	}
	hasLoop := false
	for i, b := range fn.Blocks {
		for _, edge := range b.Edges {
			hasLoop = hasLoop || edge.To <= i
		}
	}
	if !hasLoop {
		return
	}
	flow := ssair.AnalyzeNativeFlow(fn)
	latches := make([][]int, len(fn.Blocks))
	for _, i := range flow.Order {
		for _, edge := range fn.Blocks[i].Edges {
			if flow.Dominates(edge.To, i) {
				latches[edge.To] = append(latches[edge.To], i)
			}
		}
	}
	defBlock := make([]int, len(fn.Types))
	for i, b := range fn.Blocks {
		for _, p := range b.Inputs {
			defBlock[p] = i
		}
		for _, op := range b.Instructions {
			for _, v := range op.Defs {
				defBlock[v] = i
			}
		}
	}
	// Visit innermost loops first so an invariant can move through an outer
	// loop as well. Keep a small pressure budget for each preheader.
	for j := len(flow.Order) - 1; j >= 0; j-- {
		header := flow.Order[j]
		if len(latches[header]) == 0 {
			continue
		}
		members, preheader := naturalLoop(flow, header, latches[header])
		if preheader < 0 || len(fn.Blocks[preheader].Edges) != 1 {
			continue
		}
		writes := make(map[int]bool)
		for i, b := range fn.Blocks {
			if !members[i] {
				continue
			}
			for k := range b.Instructions {
				in := fn.Encoding(&b.Instructions[k])
				if in.Kind == ir.IRStoreLocal {
					writes[in.Local] = true
				}
			}
		}
		var lifted []ssair.NativeInstruction
		for _, i := range flow.Order {
			if !members[i] {
				continue
			}
			b := &fn.Blocks[i]
			out := b.Instructions[:0]
			for _, op := range b.Instructions {
				in := fn.Encoding(&op)
				canMove := len(lifted) < 4 && len(op.Defs) == 1 && op.Effect == ssair.EffectNone
				switch {
				case in.Kind == ir.IRLoadLocal:
					canMove = canMove && private[in.Local] != -2 && !writes[in.Local]
				case in.Kind == ir.IRScalar:
					sc, ok := scalarOperation(in)
					canMove = canMove && ok && !sc.Kind.Float() && !sc.Other.Float() && pureValue(in)
				default:
					canMove = canMove && pureValue(in)
				}
				for _, v := range op.Uses {
					// Operands must already be available in the preheader.
					canMove = canMove && !members[defBlock[v]] && flow.Dominates(defBlock[v], preheader)
				}
				if canMove {
					defBlock[op.Defs[0]] = preheader
					lifted = append(lifted, op)
				} else {
					out = append(out, op)
				}
			}
			b.Instructions = out
		}
		if len(lifted) != 0 {
			b := &fn.Blocks[preheader]
			at := len(b.Instructions)
			if at > 0 {
				last := &b.Instructions[at-1]
				kind := fn.Encoding(last).Kind
				if kind == ir.IRJmp || kind == ir.IRJmpIfZero || last.Fallthrough {
					at--
				}
			}
			b.Instructions = slices.Insert(b.Instructions, at, lifted...)
			fn.Changed = true
		}
	}
}

func naturalLoop(flow ssair.NativeFlow, header int, latches []int) ([]bool, int) {
	member := make([]bool, len(flow.Immediate))
	member[header] = true
	work := slices.Clone(latches)
	for len(work) != 0 {
		i := work[len(work)-1]
		work = work[:len(work)-1]
		if member[i] || !flow.Dominates(header, i) {
			continue
		}
		member[i] = true
		work = append(work, flow.Predecessors[i]...)
	}
	preheader := -1
	for _, p := range flow.Predecessors[header] {
		if member[p] {
			continue
		}
		if preheader != -1 {
			return member, -1
		}
		preheader = p
	}
	return member, preheader
}
