package ssa

import (
	"tetra_language/compiler/frontend/syntax"
	"tetra_language/compiler/ir/model"
)

func specializeStateBlock(
	raw []ir.IRInstr, exits []int, state literalState, local int, specialized bool,
) ([]ir.IRInstr, literalState, []int, *ir.IRInstr) {
	var code []ir.IRInstr
	for _, in := range raw {
		n := len(code)
		switch in.Kind {
		case ir.IRLabel:
			continue
		case ir.IRJmp:
			return code, state, exits, nil
		case ir.IRJmpIfZero:
			if specialized && n != 0 && len(exits) == 2 {
				if value, ok := literal(&code[n-1]); ok {
					to := 0
					if value != 0 {
						to = 1
					}
					return code[:n-1], state, exits[to : to+1], nil
				}
			}
			return code, state, exits, &in
		case ir.IRLoadLocal:
			if specialized && in.Local == local && state.known {
				in = ir.IRInstr{Kind: ir.IRConstI32, Imm: state.value, Pos: in.Pos}
			}
		case ir.IRStoreLocal:
			if in.Local == local {
				state = literalState{}
				if n != 0 && code[n-1].Kind == ir.IRConstI32 {
					state = literalState{value: code[n-1].Imm, known: true}
					if specialized {
						code = code[:n-1]
						continue
					}
				}
			}
		default:
			if specialized {
				if replacement, pop, ok := foldStateConstants(&in, code); ok {
					code, in = code[:n-pop], replacement
				}
			}
		}
		code = append(code, in)
	}
	return code, state, exits, nil
}

func foldStateConstants(in *ir.IRInstr, code []ir.IRInstr) (ir.IRInstr, int, bool) {
	op, ok := scalarOperation(in)
	pop, push, stackOK := ir.StackEffect(in)
	if !ok || !op.Kind.Integer() || op.Kind.Bits() != 32 || op.CanTrap() ||
		op.Op == ir.ScalarCast || !stackOK || pop < 1 || pop > 2 || push != 1 || len(code) < pop {
		return ir.IRInstr{}, 0, false
	}
	var values [2]uint64
	for i := range pop {
		value, ok := literal(&code[len(code)-pop+i])
		if !ok {
			return ir.IRInstr{}, 0, false
		}
		values[i] = value
	}
	value, ok := evaluateInteger(in, values[0], values[1])
	if !ok {
		return ir.IRInstr{}, 0, false
	}
	if op.Op.Comparison() || op.Kind.Signed() {
		return ir.IRInstr{Kind: ir.IRConstI32, Imm: int32(value), Pos: in.Pos}, pop, true
	}
	return ir.IRInstr{Kind: ir.IRConstU32, Imm64: value, Pos: in.Pos}, pop, true
}

func layoutStateBlocks(blocks []stateBlock) []ir.IRInstr {
	// Skip empty blocks left by folded conditions and short-circuit tests.
	for i := range blocks {
		for k, target := range blocks[i].targets {
			for n := 0; n < len(blocks); n++ {
				next := &blocks[target]
				if len(next.code) != 0 || next.branch != nil || len(next.targets) != 1 {
					break
				}
				target = next.targets[0]
			}
			blocks[i].targets[k] = target
		}
	}
	// Prefer the original fallthrough path. Defer taken targets until
	// that path reaches a return or a block that already has a position.
	var order []int
	placed := make([]bool, len(blocks))
	todo := []int{0}
	for i := 0; i < len(todo); i++ {
		for next := todo[i]; !placed[next]; {
			placed[next] = true
			order = append(order, next)
			edges := blocks[next].targets
			if len(edges) == 0 {
				break
			}
			if len(edges) == 2 && !placed[edges[0]] {
				todo = append(todo, edges[0])
			}
			next = edges[len(edges)-1]
		}
	}
	var out []ir.IRInstr
	for i, id := range order {
		b := &blocks[id]
		var at frontend.Position
		if len(b.code) > 0 {
			at = b.code[0].Pos
		} else if b.branch != nil {
			at = b.branch.Pos
		}
		out = append(out, ir.IRInstr{Kind: ir.IRLabel, Label: id, Pos: at})
		out = append(out, b.code...)
		if len(b.targets) == 0 {
			continue
		}
		if b.branch != nil {
			jump := *b.branch
			jump.Label = b.targets[0]
			out = append(out, jump)
		}
		fall := b.targets[len(b.targets)-1]
		if i+1 >= len(order) || order[i+1] != fall {
			out = append(out, ir.IRInstr{Kind: ir.IRJmp, Label: fall, Pos: at})
		}
	}
	return out
}
