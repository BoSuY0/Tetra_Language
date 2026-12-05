package ssa

import (
	"tetra_language/compiler/internal/ir"
	"tetra_language/compiler/internal/ssair"
)

type knowledge uint8

const (
	unknown knowledge = iota
	constant
	varying
)

type lattice struct {
	state knowledge
	value uint64
}

func merge(into *lattice, other lattice) bool {
	next := *into
	switch {
	case into.state == unknown:
		next = other
	case other.state == varying, other.state == constant && into.value != other.value:
		next = lattice{state: varying}
	}
	if next == *into {
		return false
	}
	*into = next
	return true
}

// sparseConstants propagates constants only along executable CFG edges.
// A phi's value can change from unknown to constant to varying.
func sparseConstants(fn *ssair.NativeFunction, simplify bool) {
	if fn.Source.Body.Policy.HasBudget || fn.Source.Body.Policy.HasConsent {
		simplify = false
	}
	values := make([]lattice, len(fn.Types))
	reachable := make([]bool, len(fn.Blocks))
	if len(reachable) == 0 {
		return
	}
	reachable[0] = true
	changed := true
	// Limit solver work on very large graphs. Use no incomplete solution to
	// rewrite instructions or remove a branch.
	for iteration := 0; changed && iteration < 64; iteration++ {
		changed = false
		for i, b := range fn.Blocks {
			if !reachable[i] {
				continue
			}
			for j := range b.Instructions {
				op := &b.Instructions[j]
				if len(op.Defs) == 0 {
					continue
				}
				next := evaluate(fn.Encoding(op), op.Uses, values)
				if len(op.Defs) != 1 {
					next = lattice{state: varying}
				}
				for _, value := range op.Defs {
					changed = merge(&values[value], next) || changed
				}
			}
			for e, edge := range b.Edges {
				arm := chosenArm(fn, &b, values)
				if simplify && (arm == armUnknown || (arm >= 0 && e != arm)) {
					continue
				}
				if !reachable[edge.To] {
					reachable[edge.To], changed = true, true
				}
				for j, v := range edge.Args {
					phi := fn.Blocks[edge.To].Inputs[j]
					changed = merge(&values[phi], values[v]) || changed
				}
			}
		}
	}
	if changed {
		return
	}
	if simplify {
		for i, b := range fn.Blocks {
			if reachable[i] && chosenArm(fn, &b, values) == armUnknown {
				return
			}
		}
	}
	for i := range fn.Blocks {
		b := &fn.Blocks[i]
		if simplify && !reachable[i] {
			// Preserve regions which were already unreachable before the pass.
			// They can carry diagnostics and source metadata.
			if fn.Source.Blocks[i].Reachable {
				b.Instructions, b.Inputs, b.Edges = nil, nil, nil
				fn.Changed = true
			}
			continue
		}
		var arm int
		if simplify {
			arm = chosenArm(fn, b, values)
			if arm >= 0 {
				top := len(b.Instructions) - 1
				if arm == 0 {
					op := &b.Instructions[top]
					in := fn.Encoding(op)
					op.Replacement = &ir.IRInstr{Kind: ir.IRJmp, Label: in.Label, Pos: in.Pos}
					op.Uses = nil
				} else {
					op := &b.Instructions[top]
					op.Fallthrough, op.Uses = true, nil
				}
				b.Edges = b.Edges[arm : arm+1]
				fn.Changed = true
			}
		}
		for j := range b.Instructions {
			op := &b.Instructions[j]
			if len(op.Defs) != 1 || values[op.Defs[0]].state != constant {
				continue
			}
			in := fn.Encoding(op)
			if _, already := literal(in); already {
				continue
			}
			*op = constantAt(op.Source, in, op.Defs[0], values[op.Defs[0]].value)
			fn.Changed = true
		}
	}
}

const (
	bothArms   = -1
	armUnknown = -2
)

func chosenArm(fn *ssair.NativeFunction, block *ssair.NativeBlock, values []lattice) int {
	if len(block.Edges) != 2 || len(block.Instructions) == 0 {
		return bothArms
	}
	br := &block.Instructions[len(block.Instructions)-1]
	if fn.Encoding(br).Kind != ir.IRJmpIfZero {
		return bothArms
	}
	switch v := values[br.Uses[0]]; v.state {
	case unknown:
		return armUnknown
	case constant:
		if uint32(v.value) == 0 {
			return 0
		}
		return 1
	default:
		return bothArms
	}
}

func evaluate(in *ir.IRInstr, operands []ssair.NativeValue, values []lattice) lattice {
	if val, ok := literal(in); ok {
		return lattice{state: constant, value: val}
	}
	if len(operands) == 0 || len(operands) > 2 {
		return lattice{state: varying}
	}
	known := [2]uint64{}
	for i, operand := range operands {
		v := values[operand]
		if v.state != constant {
			return lattice{state: v.state}
		}
		known[i] = v.value
	}
	if v, ok := evaluateInteger(in, known[0], known[1]); ok {
		return lattice{state: constant, value: v}
	}
	return lattice{state: varying}
}

func removeDeadValues(fn *ssair.NativeFunction) {
	defs := make([]*ssair.NativeInstruction, len(fn.Types))
	seen := make([]bool, len(defs))
	var work []ssair.NativeValue
	for i := range fn.Blocks {
		b := &fn.Blocks[i]
		for j := range b.Instructions {
			op := &b.Instructions[j]
			if op.Effect != ssair.EffectNone || len(op.Defs) == 0 {
				work = append(work, op.Uses...)
			}
			for _, v := range op.Defs {
				defs[v] = op
			}
		}
		for _, e := range b.Edges {
			work = append(work, e.Args...)
		}
	}
	for len(work) > 0 {
		v := work[len(work)-1]
		work = work[:len(work)-1]
		if seen[v] {
			continue
		}
		seen[v] = true
		if def := defs[v]; def != nil {
			work = append(work, def.Uses...)
		}
	}
	for i := range fn.Blocks {
		b := &fn.Blocks[i]
		out := b.Instructions[:0]
		for _, op := range b.Instructions {
			keep := op.Effect != ssair.EffectNone || len(op.Defs) == 0
			for _, v := range op.Defs {
				keep = keep || seen[v]
			}
			if keep {
				out = append(out, op)
			} else {
				fn.Changed = true
			}
		}
		b.Instructions = out
	}
}

func rethreadMemory(fn *ssair.NativeFunction) {
	for i := range fn.Blocks {
		b := &fn.Blocks[i]
		mem := b.Memory
		for j := range b.Instructions {
			op := &b.Instructions[j]
			if op.Effect != ssair.EffectNone {
				op.MemoryIn = mem
				mem = op.MemoryOut
			}
		}
		for j := range b.Edges {
			b.Edges[j].Memory = mem
		}
	}
}
