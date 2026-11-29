package validation

import "tetra_language/compiler/internal/ir"

// A typed producer can have no successful return at all. In that case there
// is no transfer plan from which to infer result ownership. Prove its actual
// return operands instead: every reachable return has status1 and zero in each
// capability slot. This establishes no successful result authority.
func islandResultFailureOnlyV2(fn ir.IRFunc, results []ir.IRIslandResultPlanV2) bool {
	if len(results) == 0 || len(fn.Instrs) == 0 || fn.ReturnSlots <= 1 || fn.LocalSlots < 0 {
		return false
	}
	status := fn.ReturnSlots - 1
	for _, result := range results {
		if result.StatusSlot != status || result.Slot < 0 || result.Slot >= status {
			return false
		}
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
	for _, instr := range fn.Instrs {
		if instr.Kind == ir.IRJmp || instr.Kind == ir.IRJmpIfZero {
			if _, found := labels[instr.Label]; !found {
				return false
			}
		}
	}
	// Use the existing stack/local constant interpreter without interprocedural
	// ownership inference. Calls provide unknown results, so recursive calls
	// cannot manufacture a failure-only proof. Normal lifetime validation still
	// checks this function's own owners separately.
	fn.NativeIslandCapabilityV2 = false
	work := []islandLifetimeState{{locals: make([]string, fn.LocalSlots), freed: map[string]bool{}}}
	states := map[int]islandLifetimeState{}
	returned := false
	for len(work) != 0 {
		cur := work[len(work)-1]
		work = work[:len(work)-1]
		if cur.idx < 0 || cur.idx >= len(fn.Instrs) {
			return false
		}
		if previous, found := states[cur.idx]; found {
			merged, changed, valid := mergeIslandFailureStateV2(previous, cur)
			if !valid {
				return false
			}
			if !changed {
				continue
			}
			cur = merged
		}
		states[cur.idx] = cloneIslandLifetimeState(cur)
		if fn.Instrs[cur.idx].Kind == ir.IRReturn {
			if len(cur.stack) != fn.ReturnSlots {
				return false
			}
			value, known := islandI32ConstValue(cur.stack[status])
			if !known || value != 1 {
				return false
			}
			for _, result := range results {
				value, known = islandI32ConstValue(cur.stack[result.Slot])
				if !known || value != 0 {
					return false
				}
			}
			returned = true
			continue
		}
		next, err := stepExplicitIslandLifetimeState(fn, cur, labels, nil, nil, islandCallLifetimesV2{})
		if err != nil {
			return false
		}
		work = append(work, next...)
	}
	return returned
}

// Different constants at a join become unknown. This finite lattice avoids
// enumerating every combination of unrelated branch-local values. A widened
// return still has to prove its exact status and zero capability operands.
func mergeIslandFailureStateV2(
	previous, incoming islandLifetimeState,
) (islandLifetimeState, bool, bool) {
	if len(previous.stack) != len(incoming.stack) || len(previous.locals) != len(incoming.locals) ||
		!equalIslandCollectionSlotsV12(
			previous.islandCollectionSlotsV12,
			incoming.islandCollectionSlotsV12,
		) {
		return islandLifetimeState{}, false, false
	}
	merged := cloneIslandLifetimeState(previous)
	changed := false
	join := func(out, values []string) {
		for index, value := range values {
			if out[index] != "" && out[index] != value {
				out[index] = ""
				changed = true
			}
		}
	}
	join(merged.stack, incoming.stack)
	join(merged.locals, incoming.locals)
	for tag, freed := range incoming.freed {
		if freed && !merged.freed[tag] {
			merged.freed[tag], changed = true, true
		}
	}
	return merged, changed, true
}
