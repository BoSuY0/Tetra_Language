package x64core

import (
	"math"

	"tetra_language/compiler/ir/model"
)

// outlineLoopExits moves simple terminating arms after the function's hot
// path. Invert the integer comparison so continuing the loop falls through.
func outlineLoopExits(fn ir.IRFunc) ir.IRFunc {
	ins := fn.Instrs
	if len(ins) == 0 || fn.RequiresPrivacyContext || fn.Policy.HasBudget || fn.Policy.HasConsent ||
		len(fn.OwnedParams) != 0 || fn.CExportTarget != "" {
		return fn
	}
	switch ins[len(ins)-1].Kind {
	case ir.IRReturn, ir.IRTrap, ir.IRJmp:
	default:
		return fn
	}
	labels := make(map[int]int)
	lastLabel := 0
	for i := range ins {
		in := &ins[i]
		if in.HasReleaseAuthorityV1() || in.HasGuardedConsumeTransportV2 || in.HasAsyncSuspendPoint ||
			in.HasMemoryRawBounds || in.Assembly != nil || in.SurfaceTextIntrinsicV1 != nil {
			return fn
		}
		if in.Kind == ir.IRLabel {
			labels[in.Label] = i
			lastLabel = max(lastLabel, in.Label)
		}
	}
	if lastLabel > math.MaxInt-len(ins) {
		return fn
	}
	var depthChanges []int
	for i, in := range ins {
		if in.Kind != ir.IRJmp && in.Kind != ir.IRJmpIfZero {
			continue
		}
		if to, ok := labels[in.Label]; ok && to < i {
			if depthChanges == nil {
				depthChanges = make([]int, len(ins)+1)
			}
			depthChanges[to]++
			depthChanges[i+1]--
		}
	}
	if depthChanges == nil {
		return fn
	}
	var out, exits []ir.IRInstr
	start, depth := 0, 0
	for i, in := range ins {
		depth += depthChanges[i]
		if depth == 0 || i <= start || in.Kind != ir.IRJmpIfZero {
			continue
		}
		next := labels[in.Label]
		if next <= i+1 || !simpleLoopExit(ins[i+1:next], fn.ReturnSlots) {
			continue
		}
		flip, ok := invertedIntegerTest(&ins[i-1])
		if !ok {
			continue
		}
		if out == nil {
			out = make([]ir.IRInstr, 0, len(ins))
		}
		lastLabel++
		in.Label = lastLabel
		out = append(out, ins[start:i-1]...)
		out = append(out, flip, in)
		exits = append(exits, ir.IRInstr{Kind: ir.IRLabel, Label: lastLabel, Pos: ins[i+1].Pos})
		exits = append(exits, ins[i+1:next]...)
		start = next
	}
	if out != nil {
		out = append(out, ins[start:]...)
		fn.Instrs = append(out, exits...)
	}
	return fn
}

func simpleLoopExit(arm []ir.IRInstr, resultSlots int) bool {
	end := len(arm) - 1
	if arm[end].Kind == ir.IRTrap {
		return end == 0
	}
	if arm[end].Kind != ir.IRReturn || resultSlots == 0 {
		return false
	}
	var staged map[int]bool
	stack := 0
	for _, in := range arm[:end] {
		switch in.Kind {
		case ir.IRConstI32, ir.IRConstU32, ir.IRConstI64:
			stack++
		case ir.IRStoreLocal:
			if stack == 0 {
				return false
			}
			if staged == nil {
				staged = make(map[int]bool)
			}
			staged[in.Local] = true
			stack--
		case ir.IRLoadLocal:
			if !staged[in.Local] {
				return false
			}
			stack++
		default:
			return false
		}
	}
	return stack == resultSlots
}

func invertedIntegerTest(in *ir.IRInstr) (ir.IRInstr, bool) {
	info, ok := ir.LegacyIntegerOperation(in.Kind)
	if in.Kind == ir.IRScalar {
		var err error
		info, err = ir.DecodeScalar(in)
		ok = err == nil
	}
	if !ok || !info.Kind.Integer() || !info.Op.Comparison() {
		return ir.IRInstr{}, false
	}
	inverted := [...]ir.ScalarOp{
		ir.ScalarEq: ir.ScalarNe, ir.ScalarNe: ir.ScalarEq, ir.ScalarLt: ir.ScalarGe,
		ir.ScalarLe: ir.ScalarGt, ir.ScalarGt: ir.ScalarLe, ir.ScalarGe: ir.ScalarLt,
	}
	return ir.ScalarInstruction(inverted[info.Op], info.Kind, info.Other, in.Pos), true
}
