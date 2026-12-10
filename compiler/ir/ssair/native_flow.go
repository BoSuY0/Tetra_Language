package ssair

// NativeFlow records reachable blocks and their immediate dominators. An
// unreachable block has an immediate dominator of -1.
type NativeFlow struct {
	Predecessors [][]int
	Immediate    []int
	Order        []int
}

func AnalyzeNativeFlow(fn *NativeFunction) NativeFlow {
	return AnalyzeNativeEdges(len(fn.Blocks), func(b int) []NativeEdge {
		return fn.Blocks[b].Edges
	})
}

// AnalyzeNativeEdges also accepts the same CFG after instruction selection.
func AnalyzeNativeEdges(n int, edges func(int) []NativeEdge) NativeFlow {
	flow := NativeFlow{Predecessors: make([][]int, n), Immediate: make([]int, n)}
	if n == 0 {
		return flow
	}
	for i := range flow.Immediate {
		flow.Immediate[i] = -1
		for _, e := range edges(i) {
			flow.Predecessors[e.To] = append(flow.Predecessors[e.To], i)
		}
	}
	seen := make([]bool, n)
	var postorder []int
	var visit func(int)
	visit = func(b int) {
		seen[b] = true
		for _, e := range edges(b) {
			if !seen[e.To] {
				visit(e.To)
			}
		}
		postorder = append(postorder, b)
	}
	visit(0)
	ranks := make([]int, n)
	flow.Order = make([]int, len(postorder))
	for i, b := range postorder {
		rank := len(postorder) - 1 - i
		flow.Order[rank], ranks[b] = b, rank
	}
	flow.Immediate[0] = 0
	intersect := func(a, b int) int {
		for a != b {
			if ranks[a] > ranks[b] {
				a = flow.Immediate[a]
			} else {
				b = flow.Immediate[b]
			}
		}
		return a
	}
	for changed := true; changed; {
		changed = false
		for _, b := range flow.Order[1:] {
			dom := -1
			for _, p := range flow.Predecessors[b] {
				if flow.Immediate[p] != -1 {
					if dom == -1 {
						dom = p
					} else {
						dom = intersect(dom, p)
					}
				}
			}
			if dom != flow.Immediate[b] {
				flow.Immediate[b], changed = dom, true
			}
		}
	}
	return flow
}

func (flow NativeFlow) Dominates(def, use int) bool {
	for use >= 0 {
		if use == def {
			return true
		}
		next := flow.Immediate[use]
		if next == use {
			break
		}
		use = next
	}
	return false
}
