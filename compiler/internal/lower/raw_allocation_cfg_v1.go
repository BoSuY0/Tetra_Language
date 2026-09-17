package lower

import (
	"fmt"
	"reflect"

	"tetra_language/compiler/internal/ir"
)

// Verify the emitted CFG as well as the local instruction groups. Release
// counts cannot detect a cleanup moved after return or an inactive owner read.
func (f *canonicalReleaseFunction) verifyRawOwnerIRCFGV1(fn ir.IRFunc) error {
	fail := func(reason string) error {
		return fmt.Errorf("lower: %s raw owner IR CFG: %s", fn.Name, reason)
	}
	loanCovered, err := f.verifyRawLoanGroupsV1(fn)
	if err != nil {
		return err
	}
	loanLocals := map[int]string{}
	loanBirths, loanClears := map[int]string{}, map[int]string{}
	for id, loan := range f.rawLoansV1 {
		loanLocals[loan.local] = id
	}
	for index, instr := range fn.Instrs {
		if instr.RawLoanGroupV1 == "" || index+1 < len(fn.Instrs) &&
			fn.Instrs[index+1].RawLoanGroupV1 == instr.RawLoanGroupV1 {
			continue
		}
		group := f.rawLoanGroupsV1[instr.RawLoanGroupV1]
		loanBirths[index], loanClears[index] = group.birth, group.clear
	}
	owners := map[int]string{}
	entryOwners := map[string]bool{}
	for id, binding := range f.bindings {
		if binding.storage != canonicalReleaseStorageRawAllocator &&
			binding.storage != canonicalReleaseStorageRawAllocation &&
			binding.storage != canonicalReleaseStorageRawFreeResult {
			return fail("unsupported owner storage")
		}
		if binding.local < 0 || fn.UsesInheritedMemoryBindingV3 && binding.local < 2 {
			return fail("unsupported owner storage")
		}
		if binding.entry {
			if !fn.UsesInheritedMemoryBindingV3 || binding.local+binding.slots > fn.ParamSlots ||
				(binding.storage != canonicalReleaseStorageRawAllocator &&
					binding.storage != canonicalReleaseStorageRawAllocation) {
				return fail("unsupported raw entry storage")
			}
			entryOwners[id] = true
		}
		for offset := 0; offset < binding.slots; offset++ {
			local := binding.local + offset
			if owners[local] != "" {
				return fail("overlapping owner locals")
			}
			owners[local] = id
		}
	}
	births, drops := map[int]string{}, map[int]string{}
	callDrops := map[int][]string{}
	stores, labels := map[int]bool{}, map[int]int{}
	for index, instr := range fn.Instrs {
		if instr.Kind == ir.IRCall {
			refs := instr.ReleaseConsumePlans
			if instr.ReleaseConsumePlan.PlanID != "" {
				refs = []ir.IRReleasePlanRefV1{instr.ReleaseConsumePlan}
			}
			if len(refs) > 0 {
				group, ok := f.rawCallGroupsV3[refs[0].PlanID]
				if !ok || !f.canonicalRawCallGroupValidV3(fn, index, refs[0].PlanID) {
					return fail("unproved raw owner call transport")
				}
				callDrops[index] = group.consumed
				for i := index + 1 - len(group.instrs); i < index; i++ {
					if fn.Instrs[i].Kind == ir.IRStoreLocal {
						stores[i] = true
					}
				}
			}
		}
		if instr.Kind == ir.IRLabel {
			if _, exists := labels[instr.Label]; exists {
				return fail("duplicate label")
			}
			labels[instr.Label] = index
		}
		for _, ref := range []ir.IRReleasePlanRefV1{instr.ReleaseConsumePlan, instr.ReleaseProducePlan} {
			group, matched := f.rawMatchGroupsV1[ref.PlanID]
			if !matched {
				continue
			}
			if !f.canonicalRawMatchGroupValidV1(fn, index, ref) {
				return fail("invalid conditional match dispatch")
			}
			if ref == instr.ReleaseConsumePlan {
				drops[index] = group.consumed
				start := index - group.consumeOffset
				for i := start; i < start+len(group.instrs); i++ {
					if fn.Instrs[i].Kind == ir.IRStoreLocal {
						stores[i] = true
					}
				}
			} else {
				births[index] = group.produced
			}
		}
		ref := instr.ReleasePlan
		if ref.PlanID == "" {
			continue
		}
		release, ok := f.expected[ref.PlanID]
		if !ok || ref != releasePlanIRRef(release) {
			return fail("unknown release plan")
		}
		binding := f.bindings[release.BindingID]
		switch instr.Kind {
		case ir.IRStoreLocal:
			if !f.canonicalRawFreedCleanupValidV1(fn, index) {
				return fail("invalid inactive wrapper cleanup")
			}
			drops[index] = release.BindingID
			for i := index - 12; i <= index; i += 2 {
				stores[i] = true
			}
		case ir.IRConstU64:
			if !canonicalRawFreedBirthValidV1(fn, index, binding, ref) {
				return fail("invalid inactive wrapper publication")
			}
			births[index+7] = release.BindingID
			for i := 1; i <= 7; i++ {
				stores[index+i] = true
			}
		case ir.IRRawAllocatorV1:
			if !canonicalRawAllocatorBirthValidV1(fn, index, binding, ref) {
				return fail("invalid allocator birth")
			}
			births[index+2] = release.BindingID
			stores[index+1], stores[index+2] = true, true
		case ir.IRRawAllocateV1:
			if !f.canonicalRawAllocationBirthValidV1(fn, index, binding, ref) {
				return fail("invalid allocation outcome group")
			}
			start := index + len(f.rawTryGroupsV1[ref.PlanID])
			births[start+4] = release.BindingID
			for i := 0; i < 5; i++ {
				stores[start+i] = true
			}
		case ir.IRRawFreeV1:
			if !f.canonicalRawFreeGroupValidV1(fn, index) {
				return fail("invalid free consume/result group")
			}
			group := f.rawFreeGroupsV1[ref.PlanID]
			start := index - group.nativeOffset
			end := start + len(group.instrs)
			drops[index] = group.consumed
			births[end+6] = release.BindingID
			for i := index + 1; i < end+7; i++ {
				if fn.Instrs[i].Kind == ir.IRStoreLocal {
					stores[i] = true
				}
			}
		case ir.IRRawAllocatorDropV1, ir.IRRawDropV1:
			if binding.storage == canonicalReleaseStorageRawFreeResult {
				_, end, ok := f.rawFreeResultCleanupBoundsV1(fn, index)
				if !ok {
					return fail("invalid conditional wrapper cleanup")
				}
				// Both the freed and rejected branches retire the wrapper only
				// after their common seven-word local clearing sequence.
				drops[end-1] = release.BindingID
				for i := end - 13; i < end; i += 2 {
					stores[i] = true
				}
				continue
			}
			if !f.validCompositeCleanupGroupV1(fn, index, ref.PlanID) {
				return fail("invalid cleanup group")
			}
			drops[index] = release.BindingID
			for i := 0; i < binding.slots; i++ {
				stores[index+2+i*2] = true
			}
		default:
			return fail("unexpected release instruction")
		}
	}
	type point struct {
		index int
		live  map[string]bool
		loans map[string]bool
	}
	queue := []point{{index: 0, live: entryOwners, loans: map[string]bool{}}}
	visited := map[int]point{}
	for len(queue) != 0 {
		current := queue[len(queue)-1]
		queue = queue[:len(queue)-1]
		index := current.index
		if index < 0 || index >= len(fn.Instrs) {
			return fail("unterminated path")
		}
		if previous, exists := visited[index]; exists {
			if !reflect.DeepEqual(previous, current) {
				return fail("incompatible owner or loan states at merge")
			}
			continue
		}
		visited[index] = current
		live := map[string]bool{}
		for id := range current.live {
			live[id] = true
		}
		loans := map[string]bool{}
		for id := range current.loans {
			loans[id] = true
		}
		instr := fn.Instrs[index]
		if id := loanLocals[instr.Local]; id != "" {
			if instr.Kind == ir.IRLoadLocal && (!loanCovered[index] || !loans[id] ||
				!live[f.rawLoansV1[id].owner]) {
				return fail("pointer read outside its live loan and owner")
			}
			if instr.Kind == ir.IRStoreLocal && !loanCovered[index] {
				return fail("unproved pointer local write")
			}
		}
		if id := loanBirths[index]; id != "" {
			if loans[id] || !live[f.rawLoansV1[id].owner] {
				return fail("pointer publication outside its live owner")
			}
			loans[id] = true
		}
		if id := loanClears[index]; id != "" {
			delete(loans, id) // Failure paths may clear a loan not yet published.
		}
		if owner := owners[instr.Local]; owner != "" {
			if instr.Kind == ir.IRLoadLocal && !live[owner] {
				return fail("read before owner publication or after cleanup")
			}
			if instr.Kind == ir.IRStoreLocal && !stores[index] {
				return fail("unproved owner local write")
			}
		}
		if owner := births[index]; owner != "" {
			if live[owner] {
				return fail("duplicate live owner publication")
			}
			live[owner] = true
		}
		if owner := drops[index]; owner != "" {
			if !live[owner] {
				return fail("cleanup of an absent owner")
			}
			for id := range loans {
				if f.rawLoansV1[id].owner == owner {
					return fail("owner cleanup precedes loan clearing")
				}
			}
			delete(live, owner)
		}
		for _, owner := range callDrops[index] {
			if !live[owner] {
				return fail("call consumes an absent owner")
			}
			for id := range loans {
				if f.rawLoansV1[id].owner == owner {
					return fail("owner call precedes loan clearing")
				}
			}
			delete(live, owner)
		}
		if instr.Kind == ir.IRReturn {
			if len(live) != 0 {
				return fail("live owner reaches return")
			}
			if len(loans) != 0 {
				return fail("live loan reaches return")
			}
			continue
		}
		if instr.Kind == ir.IRJmp || instr.Kind == ir.IRJmpIfZero {
			target, exists := labels[instr.Label]
			if !exists || target <= index {
				return fail("unknown branch or unproved backedge")
			}
			queue = append(queue, point{index: target, live: live, loans: loans})
			if instr.Kind == ir.IRJmp {
				continue
			}
		}
		queue = append(queue, point{index: index + 1, live: live, loans: loans})
	}
	for index, instr := range fn.Instrs {
		if instr.ReleasePlan.PlanID != "" || instr.ReleaseConsumePlan.PlanID != "" ||
			instr.ReleaseProducePlan.PlanID != "" || len(instr.ReleaseConsumePlans) != 0 ||
			instr.RawLoanGroupV1 != "" {
			if _, reachable := visited[index]; !reachable {
				return fail("unreachable ownership action")
			}
		}
	}
	return nil
}
