package machine

import "tetra_language/compiler/ir/ssair"

// A value crosses a clobber only when its old contents are live after the
// instruction. Linear intervals also span unrelated blocks in layout order;
// a call or return in one of those blocks does not constrain the value.
func liveThroughClobbers(
	fn *NativeFunction, names []VReg, liveOut crossBlockValues,
	clobbers func(*NativeInstruction) bool,
) []bool {
	crosses := make([]bool, len(names))
	live := make(map[ssair.NativeValue]bool)
	add := func(v ssair.NativeValue) {
		if names[v] != "" && !crosses[v] {
			live[v] = true
		}
	}
	for b, block := range fn.Blocks {
		first := block.Start
		for first < block.End && !clobbers(&fn.Ops[first]) {
			first++
		}
		if first == block.End {
			continue
		}
		clear(live)
		if liveOut != nil {
			for v := range liveOut[b] {
				add(v)
			}
		}
		for _, edge := range block.Edges {
			for _, v := range edge.Args {
				add(v)
			}
		}
		for i := block.End - 1; i >= first; i-- {
			op := &fn.Ops[i]
			for _, v := range op.Defs {
				delete(live, v)
			}
			if i == first || clobbers(op) {
				for v := range live {
					crosses[v] = true
				}
				clear(live)
			}
			for _, v := range op.Uses {
				add(v)
			}
		}
	}
	return crosses
}
