package machine

import (
	"tetra_language/compiler/ir/model"
	"tetra_language/compiler/ir/ssair"
)

// Approximate frequency by natural loop nesting. A return or trap outside a
// loop does not get that loop's weight, even if it lies between two loop blocks.
func nativeBlockWeights(fn *NativeFunction) []uint64 {
	if !nativeHasBackedge(fn) {
		return nil
	}
	flow := ssair.AnalyzeNativeEdges(len(fn.Blocks), func(b int) []ssair.NativeEdge {
		return fn.Blocks[b].Edges
	})
	latches := make([][]int, len(fn.Blocks))
	for _, b := range flow.Order {
		for _, edge := range fn.Blocks[b].Edges {
			if flow.Dominates(edge.To, b) {
				latches[edge.To] = append(latches[edge.To], b)
			}
		}
	}
	depth := make([]int, len(fn.Blocks))
	seen := make([]int, len(fn.Blocks))
	var work []int
	for header, tails := range latches {
		if len(tails) == 0 {
			continue
		}
		stamp := header + 1
		seen[header] = stamp
		depth[header]++
		work = append(work[:0], tails...)
		for len(work) != 0 {
			b := work[len(work)-1]
			work = work[:len(work)-1]
			if seen[b] != stamp && flow.Dominates(header, b) {
				seen[b] = stamp
				depth[b]++
				work = append(work, flow.Predecessors[b]...)
			}
		}
	}
	weights := make([]uint64, len(fn.Blocks))
	for _, b := range flow.Order {
		weights[b] = 1 << min(2*depth[b], 8)
	}
	return weights
}

func nativeHasBackedge(fn *NativeFunction) bool {
	for b, block := range fn.Blocks {
		for _, edge := range block.Edges {
			if edge.To <= b {
				return true
			}
		}
	}
	return false
}

func nativeOperandWeight(op *NativeInstruction, arg int, weight uint64) uint64 {
	// A reload on the address path delays the dependent memory operation.
	if arg == 0 {
		switch op.Encoding.Kind {
		case ir.IRIndexLoadI32, ir.IRIndexLoadI32Unchecked, ir.IRIndexStoreI32,
			ir.IRIndexLoadU8, ir.IRIndexLoadU8Unchecked, ir.IRIndexStoreU8,
			ir.IRIndexLoadU16, ir.IRIndexLoadU16Unchecked, ir.IRIndexStoreU16,
			ir.IRRawLoad, ir.IRRawStore:
			return 4 * weight
		}
	}
	return 2 * weight
}

func totalSpillCost(intervals []Interval, alloc Allocation) uint64 {
	var cost uint64
	for _, interval := range intervals {
		if _, spilled := alloc.Spills[interval.Reg]; spilled {
			cost += interval.SpillCost
		}
	}
	return cost
}
