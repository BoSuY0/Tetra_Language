package plir

import (
	"fmt"

	"tetra_language/compiler/internal/ir"
)

// NativeFunction is the executable projection of the checked program after
// memory and ABI legalization. The operation records retain the exact layout,
// ownership and call information needed to expand target-specific operations.
// The older Program view describes source facts and has no executable operands.
type NativeFunction struct {
	Body   ir.IRFunc
	Blocks []NativeBlock
}

type NativeBlock struct {
	Start, End int
	StackIn    int
	Reachable  bool
	Successors []int
}

// NativeFromLegalized builds the CFG without copying the operation records.
func NativeFromLegalized(fn ir.IRFunc) (NativeFunction, error) {
	out := NativeFunction{Body: fn}
	labels := make(map[int]int)
	start := 0
	flush := func(end int) {
		if start != end {
			out.Blocks = append(out.Blocks, NativeBlock{Start: start, End: end})
			start = end
		}
	}
	for i := range fn.Instrs {
		instr := &fn.Instrs[i]
		switch instr.Kind {
		case ir.IRLabel:
			flush(i)
			if instr.Label < 0 {
				return NativeFunction{}, fmt.Errorf("negative label %d in function '%s'", instr.Label, fn.Name)
			}
			if _, exists := labels[instr.Label]; exists {
				return NativeFunction{}, fmt.Errorf("duplicate label %d in function '%s'", instr.Label, fn.Name)
			}
			labels[instr.Label] = len(out.Blocks)
		case ir.IRReturn, ir.IRTrap, ir.IRJmp, ir.IRJmpIfZero:
			flush(i + 1)
		}
	}
	flush(len(fn.Instrs))
	if len(out.Blocks) == 0 {
		out.Blocks = append(out.Blocks, NativeBlock{Reachable: true})
		return out, nil
	}

	for i := range out.Blocks {
		block := &out.Blocks[i]
		switch last := &fn.Instrs[block.End-1]; last.Kind {
		case ir.IRJmp, ir.IRJmpIfZero:
			if last.Label < 0 {
				return NativeFunction{}, fmt.Errorf("negative label %d in function '%s'", last.Label, fn.Name)
			}
			to, ok := labels[last.Label]
			if !ok {
				return NativeFunction{}, fmt.Errorf("unknown label %d", last.Label)
			}
			block.Successors = append(block.Successors, to)
			if last.Kind == ir.IRJmp {
				continue
			}
			if i+1 < len(out.Blocks) {
				block.Successors = append(block.Successors, i+1)
			}
		case ir.IRReturn, ir.IRTrap:
		default:
			if i+1 < len(out.Blocks) {
				block.Successors = append(block.Successors, i+1)
			}
		}
	}
	out.Blocks[0].Reachable = true
	work := []int{0}
	ends := make([]int, len(out.Blocks))
	for len(work) > 0 {
		i := work[len(work)-1]
		work = work[:len(work)-1]
		block := &out.Blocks[i]
		height, err := nativeStackOut(fn, block)
		if err != nil {
			return NativeFunction{}, err
		}
		ends[i] = height
		for _, to := range block.Successors {
			succ := &out.Blocks[to]
			if succ.Reachable && height != succ.StackIn {
				return NativeFunction{}, fmt.Errorf("%s: inconsistent stack on edge %d -> %d", fn.Name, i, to)
			}
			if !succ.Reachable {
				succ.StackIn = height
				succ.Reachable = true
				work = append(work, to)
			}
		}
	}
	// Give dead regions a lexical seed. They keep their bytes and relocations
	// during the migration from the stack emitter.
	for i := 1; i < len(out.Blocks); i++ {
		if block := &out.Blocks[i]; !block.Reachable {
			block.StackIn = ends[i-1]
			height, err := nativeStackOut(fn, block)
			if err != nil {
				return NativeFunction{}, err
			}
			ends[i] = height
		}
	}
	return out, nil
}

func nativeStackOut(fn ir.IRFunc, block *NativeBlock) (int, error) {
	height := block.StackIn
	for j := block.Start; j < block.End; j++ {
		instr := &fn.Instrs[j]
		pop, push, ok := ir.StackEffect(instr)
		if !ok || pop < 0 || push < 0 || pop > height {
			return 0, fmt.Errorf("%s: invalid stack effect at instruction %d", fn.Name, j)
		}
		height = height - pop + push
		switch instr.Kind {
		case ir.IRReturn:
			if height < fn.ReturnSlots || (block.Reachable && height != fn.ReturnSlots) {
				return 0, fmt.Errorf("%s: invalid return operands", fn.Name)
			}
			height = 0
		case ir.IRTrap:
			height = 0
		}
	}
	return height, nil
}
