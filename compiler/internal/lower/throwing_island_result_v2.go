package lower

import (
	"strings"

	"tetra_language/compiler/internal/ir"
)

// Follow the exact physical result through normalization and the direct try.
// The failed outcome must reach its return without assigning the owner. The
// successful outcome must store or return this exact capability. Cleanup may
// branch on unrelated owner tokens, so prove every forward path to the exit.
func canonicalThrowingIslandResultStoredV2(
	fn ir.IRFunc, call int, binding canonicalReleaseBinding, result ir.IRIslandResultPlanV2,
) bool {
	directReturn := binding.local == -1 &&
		(binding.localName == "$return" || strings.HasPrefix(binding.localName, "$return."))
	if call < 0 || call >= len(fn.Instrs) || result.Slot < 0 || result.Slot >= result.StatusSlot ||
		binding.slots != 1 || binding.local < 0 && !directReturn || binding.local >= fn.LocalSlots ||
		fn.Instrs[call].Kind != ir.IRCall || result.StatusSlot != fn.Instrs[call].RetSlots-1 {
		return false
	}
	labels := map[int]int{}
	for index, instr := range fn.Instrs {
		if instr.Kind == ir.IRLabel {
			if _, found := labels[instr.Label]; found {
				return false
			}
			labels[instr.Label] = index
		}
	}
	// Zero means unknown, one is the capability, two/three are status 0/1.
	for outcome := 0; outcome <= 1; outcome++ {
		stack := make([]int, fn.Instrs[call].RetSlots)
		if outcome == 0 {
			stack[result.Slot] = 1
		}
		stack[result.StatusSlot] = 2 + outcome
		type state struct{ stack, locals []int }
		states := map[int]state{call + 1: {stack, make([]int, fn.LocalSlots)}}
		queue := []int{call + 1}
		complete := false
		for len(queue) != 0 {
			index := queue[0]
			queue = queue[1:]
			if index >= len(fn.Instrs) {
				return false
			}
			current := states[index]
			stack := append([]int(nil), current.stack...)
			locals := append([]int(nil), current.locals...)
			instr := fn.Instrs[index]
			pop, push, known := stackEffect(instr)
			if !known || pop < 0 || push < 0 || pop > len(stack) {
				return false
			}
			value := 0
			if pop > 0 {
				value = stack[len(stack)-1]
			}
			terminal := false
			successors := []int{index + 1}
			switch instr.Kind {
			case ir.IRReturn:
				terminal = outcome == 1 && len(stack) == fn.ReturnSlots &&
					len(stack) != 0 && stack[len(stack)-1] == 3
				if outcome == 0 && directReturn && len(stack) == fn.ReturnSlots {
					copies := 0
					for _, value := range stack {
						if value == 1 {
							copies++
						}
					}
					if copies != 1 {
						return false
					}
					for _, returned := range instr.IslandResultPlansV2 {
						if returned.Plan.BindingID == binding.binding.ID &&
							returned.Plan.Role == "transfer" && returned.StatusSlot == fn.ReturnSlots-1 &&
							returned.Slot >= 0 && returned.Slot < returned.StatusSlot &&
							stack[returned.Slot] == 1 && stack[returned.StatusSlot] == 2 {
							terminal = true
						}
					}
				}
				if !terminal {
					return false
				}
			case ir.IRStoreLocal:
				if instr.Local < 0 || instr.Local >= len(locals) {
					return false
				}
				if instr.Local == binding.local {
					if outcome != 0 || value != 1 {
						return false
					}
					terminal = true
				}
				locals[instr.Local] = value
				stack = stack[:len(stack)-1]
			case ir.IRLoadLocal:
				if instr.Local < 0 || instr.Local >= len(locals) {
					return false
				}
				stack = append(stack, locals[instr.Local])
			case ir.IRConstI32:
				value = 0
				if instr.Imm == 0 || instr.Imm == 1 {
					value = 2 + int(instr.Imm)
				}
				stack = append(stack, value)
			case ir.IRJmp, ir.IRJmpIfZero:
				target, found := labels[instr.Label]
				if !found || target <= index || instr.Kind == ir.IRJmpIfZero && value == 1 {
					return false
				}
				if instr.Kind == ir.IRJmpIfZero {
					stack = stack[:len(stack)-1]
				}
				if instr.Kind == ir.IRJmp || value == 2 {
					successors = []int{target}
				} else if value == 0 {
					successors = append(successors, target)
				}
			default:
				if instr.Kind == ir.IRLocalAddr &&
					instr.Local >= 0 && instr.Local < len(locals) && locals[instr.Local] != 0 {
					return false
				}
				for _, input := range stack[len(stack)-pop:] {
					if input == 1 {
						return false
					}
				}
				stack = append(stack[:len(stack)-pop], make([]int, push)...)
			}
			if terminal {
				complete = true
				continue
			}
			for _, next := range successors {
				previous, found := states[next]
				incoming := state{append([]int(nil), stack...), append([]int(nil), locals...)}
				changed := !found
				if found {
					if len(previous.stack) != len(stack) {
						return false
					}
					// Never erase a possible capability at a join. Ordinary
					// scalar differences may become unknown; ownership may not.
					for i, value := range previous.stack {
						if value != stack[i] {
							if value == 1 || stack[i] == 1 {
								return false
							}
							incoming.stack[i] = 0
							changed = changed || value != 0
						}
					}
					for i, value := range previous.locals {
						if value != locals[i] {
							if value == 1 || locals[i] == 1 {
								return false
							}
							incoming.locals[i] = 0
							changed = changed || value != 0
						}
					}
				}
				if changed {
					states[next] = incoming
					queue = append(queue, next)
				}
			}
		}
		if !complete {
			return false
		}
	}
	return true
}
