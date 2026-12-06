package machine

import (
	"tetra_language/compiler/internal/ir"
	"tetra_language/compiler/internal/ssair"
)

// Share the source or destination slots of a multi-slot call or return with
// its single-use SSA values. Only adjacent loads and stores qualify. They
// have no intervening operation that can observe or change a frame slot.
// This leaves only the actual argument and return areas on the stack.
func nativeTransferHomes(fn *NativeFunction, locals map[int]PhysReg) map[ssair.NativeValue]int {
	var homes map[ssair.NativeValue]int
	var uses []int
	put := func(v ssair.NativeValue, slot int) {
		if uses[v] <= 0 || slot < 0 || slot >= fn.Body.LocalSlots || locals[slot] != "" {
			return
		}
		if homes == nil {
			homes = make(map[ssair.NativeValue]int)
		}
		homes[v] = slot
	}
	for _, block := range fn.Blocks {
		for i := block.Start; i < block.End; i++ {
			op := &fn.Ops[i]
			kind := op.Encoding.Kind
			if (kind != ir.IRCall && kind != ir.IRReturn) ||
				len(op.Uses) <= 2 && len(op.Defs) <= 2 {
				continue
			}
			if uses == nil {
				uses = singleNativeUses(fn)
			}
			if len(op.Uses) > 2 {
				for j := i - 1; j >= block.Start; j-- {
					before := &fn.Ops[j]
					if before.Encoding.Kind != ir.IRLoadLocal {
						break
					}
					if v := before.Defs[0]; uses[v] == i+1 {
						put(v, before.Encoding.Local)
					}
				}
			}
			if len(op.Defs) > 2 {
				shareNativeReturnSlots(fn, op, i+1, block.End, put)
			}
		}
	}
	return homes
}

func shareNativeReturnSlots(
	fn *NativeFunction, op *NativeInstruction, start, end int,
	put func(ssair.NativeValue, int),
) {
	if start == end || fn.Ops[start].Encoding.Kind != ir.IRStoreLocal {
		return
	}
	defs := make(map[ssair.NativeValue]bool, len(op.Defs))
	for _, v := range op.Defs {
		defs[v] = true
	}
	// Moving distinct stores to the end of the call preserves their final
	// values. If two stores write the same slot, retain the original order.
	seen := make(map[int]bool, min(end-start, len(op.Defs)))
	i := start
	for ; i < end; i++ {
		store := &fn.Ops[i]
		if store.Encoding.Kind != ir.IRStoreLocal || !defs[store.Uses[0]] {
			break
		}
		slot := store.Encoding.Local
		if seen[slot] {
			return
		}
		seen[slot] = true
	}
	for j := start; j < i; j++ {
		store := &fn.Ops[j]
		put(store.Uses[0], store.Encoding.Local)
	}
}

// Zero means no use, -1 means several uses or an edge use, and a
// positive number gives the only consumer instruction's index plus one.
func singleNativeUses(fn *NativeFunction) []int {
	out := make([]int, len(fn.Types))
	for i, op := range fn.Ops {
		for _, v := range op.Uses {
			if out[v] == 0 {
				out[v] = i + 1
			} else {
				out[v] = -1
			}
		}
	}
	for _, block := range fn.Blocks {
		for _, edge := range block.Edges {
			for _, v := range edge.Args {
				out[v] = -1
			}
		}
	}
	return out
}
