package lower

import (
	"slices"
	"strings"

	"tetra_language/compiler/internal/callabi"
	"tetra_language/compiler/internal/frontend"
	"tetra_language/compiler/internal/ir"
	"tetra_language/compiler/internal/plir"
	"tetra_language/compiler/internal/semantics"
)

// A catch birth is attached to the physical call, but exists only on its
// success edge. Prove both value slots and its exact token lane. Failure must
// reach an independently planned catch fill before writing the result field.
func (f *canonicalReleaseFunction) throwingHeapStructCatchStoredV4(
	fn ir.IRFunc, index int, binding canonicalReleaseBinding,
) (bool, bool) {
	if f == nil || index < 0 || index >= len(fn.Instrs) ||
		fn.Instrs[index].Kind != ir.IRCall || f.sourceCheckedProgramV1 == nil {
		return false, false
	}
	instr := fn.Instrs[index]
	var expr *frontend.CatchExpr
	matches := 0
	visitHeapStructCatchLetsV4(f.sourceBody, func(candidate *frontend.CatchExpr) {
		call, direct := candidate.Call.(*frontend.CallExpr)
		if direct && releaseSource(call.At) == releaseSource(instr.Pos) &&
			strings.HasPrefix(binding.localName, candidate.ResultLocal+".") {
			expr = candidate
			matches++
		}
	})
	if matches == 0 {
		return false, false
	}
	if matches != 1 || binding.composite || binding.entry || binding.slots != 2 || binding.local < 0 {
		return true, false
	}
	var checked semantics.CheckedFunc
	for _, source := range f.sourceCheckedProgramV1.Funcs {
		if source.Name == f.name {
			checked = source
		}
	}
	sig, leaf, supported := semantics.ThrowingHeapStructCatchV4(expr,
		f.sourceCheckedProgramV1.FuncSigs, f.types, checked.Module, checked.Imports)
	caller, found := f.sourceCheckedProgramV1.FuncSigs[checked.Name]
	callerABI, err := deriveLinuxX64OwnerTokenLoweringABI(checked.Name, caller, f.types,
		f.sourceCheckedProgramV1.ReleaseDescriptors, "linux-x64", true)
	if !found || err != nil || callerABI == nil {
		return true, false
	}
	// Replay the existing local shift without shifting the live release table.
	checked = shiftCheckedFuncLocalsForCallABIV3(checked, callerABI, nil)
	result, local := checked.Locals[expr.ResultLocal]
	if !checked.ExplicitMemoryRuntimeV2 || !supported || !local ||
		binding.localName != expr.ResultLocal+"."+leaf.Path ||
		binding.local != result.Base+leaf.Offset || binding.binding.TypeName != leaf.TypeName {
		return true, false
	}
	root := f.descriptors[sig.ReturnReleaseDescriptor.DescriptorID]
	exact := false
	for _, child := range root.Children {
		exact = exact || child.Path == leaf.Path && child.DescriptorID == binding.binding.DescriptorID
	}
	if !exact {
		return true, false
	}
	abi, err := deriveLinuxX64OwnerTokenLoweringABI(instr.Name, sig, f.types,
		f.sourceCheckedProgramV1.ReleaseDescriptors, "linux-x64", true)
	if err != nil || abi == nil || !abi.contract.Throws || abi.contract.InoutValueSlots != 0 ||
		abi.contract.ErrorValueSlots != 1 || abi.contract.ResultValueSlots != result.SlotCount ||
		abi.contract.StatusSlot != abi.contract.ResultSlotCount-1 ||
		instr.RetSlots != abi.contract.ResultSlotCount ||
		instr.ArgSlots != physicalParamSlots(sig.ParamSlots, abi) ||
		instr.CallABIDigest != abi.contract.Digest ||
		instr.LogicalCallABIDigest != abi.contract.LogicalDigest {
		return true, false
	}
	fallback := func(other ir.IRInstr) bool {
		ref := other.ReleaseProducePlan
		if ref.PlanID == "" {
			ref = other.ReleasePlan
		}
		plan, found := f.expected[ref.PlanID]
		born := f.bindings[plan.BindingID]
		if !found || ref != releasePlanIRRef(plan) || plan.Role != plir.ReleaseUseProduce ||
			born.binding.ValueID != binding.binding.ValueID ||
			born.binding.DescriptorID != binding.binding.DescriptorID ||
			born.binding.ID == binding.binding.ID {
			return false
		}
		for _, arm := range expr.Cases {
			literal := arm.Value.(*frontend.StructLitExpr)
			for _, init := range literal.Fields {
				if init.Name == leaf.Path && releaseSource(init.Value.Pos()) == releaseSource(other.Pos) {
					return other.Kind == ir.IRCall || other.Kind == ir.IRMakeSliceU8 ||
						other.Kind == ir.IRMakeSliceU16 || other.Kind == ir.IRMakeSliceI32 ||
						other.Kind == ir.IRCollectionMakeV1
				}
			}
		}
		return false
	}
	values, tokens, offset := 0, 0, 0
	for _, slot := range abi.contract.ResultSlots {
		destination, token := -1, false
		switch slot.Kind {
		case callabi.LinuxX64SlotResultValueV2:
			if offset >= leaf.Offset && offset < leaf.Offset+2 {
				destination = binding.local + offset - leaf.Offset
				values++
			}
			offset++
		case callabi.LinuxX64SlotResultTokenV2:
			if slot.Token == nil || slot.Token.Site != callabi.OwnerTokenLaneSiteResultV1 ||
				slot.Token.Kind != callabi.OwnerTokenLaneAuthorityV1 ||
				strings.ReplaceAll(slot.Token.LeafPath, "/", ".") != leaf.Path {
				return true, false
			}
			var found bool
			destination, found = f.tokenLocals[binding.tokenValueID]
			if !found {
				return true, false
			}
			token = true
			tokens++
		case callabi.LinuxX64SlotErrorValueV2, callabi.LinuxX64SlotStatusV2:
			continue
		default:
			return true, false
		}
		if destination >= 0 {
			for _, variant := range f.types[sig.ThrowsType].EnumCases {
				if !heapStructCatchSlotStoredV4(fn, index, slot.Slot,
					abi.contract.StatusSlot, destination, token, int(variant.Ordinal), fallback) {
					return true, false
				}
			}
		}
	}
	return true, values == 2 && tokens == 1
}

func visitHeapStructCatchLetsV4(body []frontend.Stmt, visit func(*frontend.CatchExpr)) {
	for _, stmt := range body {
		switch value := stmt.(type) {
		case *frontend.LetStmt:
			if expr, direct := value.Value.(*frontend.CatchExpr); direct {
				visit(expr)
			}
		case *frontend.IfStmt:
			visitHeapStructCatchLetsV4(value.Then, visit)
			visitHeapStructCatchLetsV4(value.Else, visit)
		case *frontend.IfLetStmt:
			visitHeapStructCatchLetsV4(value.Then, visit)
			visitHeapStructCatchLetsV4(value.Else, visit)
		case *frontend.MatchStmt:
			for _, arm := range value.Cases {
				visitHeapStructCatchLetsV4(arm.Body, visit)
			}
		case *frontend.WhileStmt:
			visitHeapStructCatchLetsV4(value.Body, visit)
		case *frontend.ForRangeStmt:
			visitHeapStructCatchLetsV4(value.Body, visit)
		case *frontend.UnsafeStmt:
			visitHeapStructCatchLetsV4(value.Body, visit)
		}
	}
}

// Track one physical result slot without erasing its identity at a join.
// Values 2 and 3 represent known status zero and one; 1 is the selected slot.
// Token normalization can store zero on failure, but cannot publish a value
// field there. Only the independently authenticated fill ends that path.
func heapStructCatchSlotStoredV4(
	fn ir.IRFunc, call, slot, status, destination int, token bool, errorOrdinal int,
	fallback func(ir.IRInstr) bool,
) bool {
	if call < 0 || call >= len(fn.Instrs) || slot < 0 || slot >= status ||
		status != fn.Instrs[call].RetSlots-1 || destination < 0 || destination >= fn.LocalSlots {
		return false
	}
	labels := map[int]int{}
	for index, instr := range fn.Instrs {
		if instr.Kind == ir.IRLabel {
			if _, duplicate := labels[instr.Label]; duplicate {
				return false
			}
			labels[instr.Label] = index
		}
	}
	for outcome := 0; outcome <= 1; outcome++ {
		type state struct{ stack, locals []int }
		stack := make([]int, fn.Instrs[call].RetSlots)
		if outcome == 0 {
			stack[slot] = 1
		} else {
			// The checked payload-free error enum has exactly these valid tags.
			// Explore each tag; an unmatched fabricated error is not a caller edge.
			stack[status-1] = 2 + errorOrdinal
		}
		stack[status] = 2 + outcome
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
			stack, locals := slices.Clone(current.stack), slices.Clone(current.locals)
			instr := fn.Instrs[index]
			if fallback(instr) {
				if outcome != 1 || slices.Contains(stack, 1) {
					return false
				}
				complete = true
				continue
			}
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
				return false
			case ir.IRStoreLocal:
				if instr.Local < 0 || instr.Local >= len(locals) {
					return false
				}
				if instr.Local == destination {
					if outcome == 0 {
						if value != 1 {
							return false
						}
						terminal = true
					} else if !token || value != 0 && value != 2 {
						return false
					}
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
				if instr.Imm >= 0 && instr.Imm <= 2147483647 {
					value = 2 + int(instr.Imm)
				}
				stack = append(stack, value)
			case ir.IRCmpEqI32:
				if len(stack) < 2 || slices.Contains(stack[len(stack)-2:], 1) {
					return false
				}
				left, right := stack[len(stack)-2], stack[len(stack)-1]
				value = 0
				if left >= 2 && right >= 2 {
					value = 2
					if left == right {
						value = 3
					}
				}
				stack = append(stack[:len(stack)-2], value)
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
				if instr.Kind == ir.IRLocalAddr && instr.Local >= 0 &&
					instr.Local < len(locals) && locals[instr.Local] != 0 {
					return false
				}
				if slices.Contains(stack[len(stack)-pop:], 1) {
					return false
				}
				stack = append(stack[:len(stack)-pop], make([]int, push)...)
			}
			if terminal {
				complete = true
				continue
			}
			for _, next := range successors {
				previous, found := states[next]
				incoming := state{slices.Clone(stack), slices.Clone(locals)}
				changed := !found
				if found {
					if len(previous.stack) != len(stack) {
						return false
					}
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
