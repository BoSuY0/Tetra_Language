package validation

import (
	"fmt"
	"strings"

	"tetra_language/compiler/internal/allocplan"
	"tetra_language/compiler/internal/ir"
	"tetra_language/compiler/internal/plir"
	"tetra_language/compiler/internal/releasecontract"
)

// This witness is reconstructed separately from the checked plan and from
// each physical IR function. It is not serialized release authority.
type nestedIslandActiveSequenceV4 struct {
	function              string
	rootValue, descriptor string
	rootLocal             int
	heldOrdinal           int32
	oldBinding            string
	oldBirth              int
	oldSize               int32
	sites                 []nestedIslandActiveSequenceSiteV4
	borrowCopies          []nestedIslandActiveBorrowCopyV4
	borrowGuards          []nestedIslandActiveBorrowGuardV4
	viewMakes             []int
}

type nestedIslandActiveBorrowCopyV4 struct {
	index, source, target    int
	tagTarget, presentTarget int
	kind                     uint8
}

type nestedIslandActiveBorrowGuardV4 struct {
	index, target int
	kind          uint8
}

type nestedIslandActiveSequenceSiteV4 struct {
	actionID, actionSource                    string
	oldBinding, sourceBinding, targetBinding  string
	dropPlanID, transferPlanID, producePlanID string
	sourceBirth, store, scratchLocal          int
	size                                      int32
}

type nestedIslandActiveActionV4 struct {
	drop, transfer, produce *allocplan.ReleasePlanV1
}

func nestedIslandActivePlanSignalV4(plan allocplan.FunctionPlan) int {
	bindings := make(map[string]releasecontract.ReleaseBindingV1, len(plan.ReleaseBindings))
	for _, binding := range plan.ReleaseBindings {
		bindings[binding.ID] = binding
	}
	groups := make(map[string]uint8)
	marked := make(map[string]bool)
	for _, release := range plan.Releases {
		if release.DescriptorAction.Kind != releasecontract.ReleaseActionIsland {
			continue
		}
		if strings.Contains(bindings[release.BindingID].ValueID, "$overwrite") {
			marked[release.ActionSource] = true
		}
		switch release.Role {
		case plir.ReleaseUseDrop:
			groups[release.ActionSource] |= 1
		case plir.ReleaseUseTransfer:
			groups[release.ActionSource] |= 2
		case plir.ReleaseUseProduce:
			groups[release.ActionSource] |= 4
		}
	}
	count := 0
	for source, mask := range groups {
		if marked[source] && mask&1 != 0 && mask&6 != 0 {
			count++
		}
	}
	return count
}

// This physical signal is deliberately independent of release annotations.
// Removing or renaming a marker cannot downgrade a real third move to V3.
func nestedIslandActivePhysicalMoveCountV4(fn ir.IRFunc) int {
	count := 0
	for index := range fn.Instrs {
		instr := &fn.Instrs[index]
		if index == 0 || instr.Kind != ir.IRStoreLocal ||
			fn.Instrs[index-1].Kind != ir.IRLoadLocal {
			continue
		}
		if nestedIslandActiveMoveStoresV3(fn, index, instr.Local, fn.Instrs[index-1].Local) {
			count++
		}
	}
	return count
}

func hasNestedIslandActiveSequenceCandidateV4(plan *allocplan.Plan, program *ir.IRProgram) bool {
	if plan != nil {
		for _, function := range plan.Functions {
			if nestedIslandActivePlanSignalV4(function) >= 3 {
				return true
			}
		}
	}
	if program != nil {
		for _, function := range program.Funcs {
			if nestedIslandActivePhysicalMoveCountV4(function) >= 3 {
				return true
			}
		}
	}
	return false
}

func uniqueNestedIslandActiveFunctionsV4(
	plan *allocplan.Plan, actual, summary *ir.IRProgram,
) error {
	seenPlan := make(map[string]bool)
	for _, function := range plan.Functions {
		if function.Name == "" || seenPlan[function.Name] {
			return fmt.Errorf(
				"allocation lowering validation: duplicate or empty chain plan function %q",
				function.Name,
			)
		}
		seenPlan[function.Name] = true
	}
	for _, item := range []struct {
		name    string
		program *ir.IRProgram
	}{
		{"actual", actual}, {"summary", summary},
	} {
		seen := make(map[string]bool)
		for _, function := range item.program.Funcs {
			if function.Name == "" || seen[function.Name] {
				return fmt.Errorf(
					"allocation lowering validation: duplicate or empty %s chain IR function %q",
					item.name,
					function.Name,
				)
			}
			seen[function.Name] = true
		}
	}
	return nil
}

func (c islandCallLifetimesV2) plannedNestedIslandActiveSequenceV4(
	function string,
) (nestedIslandActiveSequenceV4, error) {
	sequence := nestedIslandActiveSequenceV4{function: function}
	plan, found := c.plans[function]
	if !found {
		return sequence, fmt.Errorf(
			"allocation lowering validation: %s missing chain function plan",
			function,
		)
	}
	bindings := make(map[string]releasecontract.ReleaseBindingV1, len(plan.ReleaseBindings))
	for _, binding := range plan.ReleaseBindings {
		if binding.ID == "" || bindings[binding.ID].ID != "" || binding.FunctionID != function {
			return sequence, fmt.Errorf(
				"allocation lowering validation: %s duplicate or rebound chain binding",
				function,
			)
		}
		bindings[binding.ID] = binding
	}
	groups := make(map[string]*nestedIslandActiveActionV4)
	planIDs := make(map[string]bool)
	for index := range plan.Releases {
		release := &plan.Releases[index]
		if release.DescriptorAction.Kind != releasecontract.ReleaseActionIsland {
			continue
		}
		if release.ID == "" || planIDs[release.ID] || release.FunctionID != function ||
			bindings[release.BindingID].ID == "" || release.ActionID == "" {
			return sequence, fmt.Errorf(
				"allocation lowering validation: %s duplicate or rebound chain release",
				function,
			)
		}
		planIDs[release.ID] = true
		group := groups[release.ActionSource]
		if group == nil {
			group = &nestedIslandActiveActionV4{}
			groups[release.ActionSource] = group
		}
		switch release.Role {
		case plir.ReleaseUseDrop:
			if group.drop != nil {
				return sequence, fmt.Errorf("allocation lowering validation: %s duplicate chain drop", function)
			}
			group.drop = release
		case plir.ReleaseUseTransfer:
			if group.transfer != nil {
				return sequence, fmt.Errorf(
					"allocation lowering validation: %s duplicate chain transfer",
					function,
				)
			}
			group.transfer = release
		case plir.ReleaseUseProduce:
			if group.produce != nil {
				return sequence, fmt.Errorf(
					"allocation lowering validation: %s duplicate chain produce",
					function,
				)
			}
			group.produce = release
		}
	}
	byOld := make(map[string]nestedIslandActiveSequenceSiteV4)
	targets := make(map[string]bool)
	sources := make(map[string]bool)
	sourceValues := make(map[string]bool)
	moveActions := make(map[string]bool)
	dropActions := make(map[string]bool)
	actionSources := make(map[string]bool)
	for sourcePos, group := range groups {
		if group.drop == nil || (group.transfer == nil && group.produce == nil) {
			continue
		}
		if group.transfer == nil || group.produce == nil {
			return sequence, fmt.Errorf(
				"allocation lowering validation: %s incomplete chain action %s",
				function,
				sourcePos,
			)
		}
		drop, transfer, produce := group.drop, group.transfer, group.produce
		actionID := transfer.ActionID
		old, source, target := bindings[drop.BindingID],
			bindings[transfer.BindingID],
			bindings[produce.BindingID]
		if old.TypeName != "island" || source.TypeName != "island" || target.TypeName != "island" ||
			old.ID == source.ID || old.ID == target.ID || source.ID == target.ID ||
			old.ValueID == "" || old.ValueID != target.ValueID ||
			!nestedIslandActiveSourceValueIDV2(source.ValueID, target.ValueID) ||
			old.DescriptorID == "" || old.DescriptorID != source.DescriptorID ||
			old.DescriptorID != target.DescriptorID ||
			target.BirthID != actionID+":output:0" ||
			drop.ActionSource == "" || drop.ActionSource != transfer.ActionSource ||
			drop.ActionSource != produce.ActionSource ||
			transfer.ActionID != produce.ActionID || drop.ActionID == transfer.ActionID ||
			moveActions[transfer.ActionID] || dropActions[drop.ActionID] ||
			actionSources[drop.ActionSource] || byOld[old.ID].oldBinding != "" ||
			targets[target.ID] || sources[source.ID] || sourceValues[source.ValueID] {
			return sequence, fmt.Errorf(
				"allocation lowering validation: %s malformed or reused chain action %s",
				function,
				actionID,
			)
		}
		actionSources[drop.ActionSource] = true
		moveActions[transfer.ActionID] = true
		dropActions[drop.ActionID] = true
		targets[target.ID] = true
		sources[source.ID] = true
		sourceValues[source.ValueID] = true
		byOld[old.ID] = nestedIslandActiveSequenceSiteV4{
			actionID: actionID, actionSource: drop.ActionSource,
			oldBinding: old.ID, sourceBinding: source.ID, targetBinding: target.ID,
			dropPlanID: drop.ID, transferPlanID: transfer.ID, producePlanID: produce.ID,
		}
		if sequence.rootValue == "" {
			sequence.rootValue, sequence.descriptor = old.ValueID, old.DescriptorID
		}
		if sequence.rootValue != old.ValueID || sequence.descriptor != old.DescriptorID {
			return sequence, fmt.Errorf(
				"allocation lowering validation: %s mixed chain roots or descriptors",
				function,
			)
		}
	}
	if len(byOld) < 2 {
		return sequence, fmt.Errorf(
			"allocation lowering validation: %s missing finite chain plan",
			function,
		)
	}
	for old := range byOld {
		if !targets[old] {
			if sequence.oldBinding != "" {
				return sequence, fmt.Errorf("allocation lowering validation: %s forked chain starts", function)
			}
			sequence.oldBinding = old
		}
	}
	if sequence.oldBinding == "" {
		return sequence, fmt.Errorf("allocation lowering validation: %s cyclic chain plan", function)
	}
	visited := make(map[string]bool)
	for next := sequence.oldBinding; next != ""; {
		site, found := byOld[next]
		if !found {
			break
		}
		if visited[next] {
			return sequence, fmt.Errorf("allocation lowering validation: %s cyclic chain plan", function)
		}
		visited[next] = true
		sequence.sites = append(sequence.sites, site)
		next = site.targetBinding
	}
	if len(sequence.sites) != len(byOld) {
		return sequence, fmt.Errorf(
			"allocation lowering validation: %s disconnected chain plan",
			function,
		)
	}
	return sequence, nil
}

func (c islandCallLifetimesV2) nestedIslandActiveSequenceV4(
	fn ir.IRFunc,
) (nestedIslandActiveSequenceV4, error) {
	sequence, err := c.plannedNestedIslandActiveSequenceV4(fn.Name)
	if err != nil {
		return sequence, err
	}
	if !fn.NativeIslandCapabilityV2 {
		return sequence, fmt.Errorf(
			"allocation lowering validation: %s finite chain lacks native Island capability",
			fn.Name,
		)
	}
	physical := make(map[string]int, len(sequence.sites))
	for _, site := range sequence.sites {
		physical[site.producePlanID] = -1
	}
	births := make(map[string]int)
	newCount, moveCount := 0, 0
	for index, instr := range fn.Instrs {
		if instr.Kind == ir.IRIslandNew {
			newCount++
			if instr.ReleasePlan.BindingID == "" || births[instr.ReleasePlan.BindingID] != 0 {
				return sequence, fmt.Errorf(
					"allocation lowering validation: %s duplicate or anonymous chain birth",
					fn.Name,
				)
			}
			births[instr.ReleasePlan.BindingID] = index + 1
		}
		if instr.Kind == ir.IRStoreLocal &&
			instr.ReleaseProducePlan.DescriptorAction == nestedIslandActiveActionV2 {
			moveCount++
			prior, known := physical[instr.ReleaseProducePlan.PlanID]
			if !known || prior >= 0 {
				return sequence, fmt.Errorf(
					"allocation lowering validation: %s extra or duplicate finite chain marker",
					fn.Name,
				)
			}
			physical[instr.ReleaseProducePlan.PlanID] = index
		}
	}
	if newCount != len(sequence.sites)+1 || moveCount != len(sequence.sites) ||
		nestedIslandActivePhysicalMoveCountV4(fn) != len(sequence.sites) {
		return sequence, fmt.Errorf(
			"allocation lowering validation: %s finite chain plan/IR count differs",
			fn.Name,
		)
	}
	sequence.oldBirth = births[sequence.oldBinding] - 1
	if sequence.oldBirth < 0 {
		return sequence, fmt.Errorf(
			"allocation lowering validation: %s missing initial chain birth",
			fn.Name,
		)
	}
	initialBinding, initialFound := c.nestedIslandActiveBindingV3(fn.Name, sequence.oldBinding)
	if !initialFound || initialBinding.BirthID !=
		fn.Instrs[sequence.oldBirth].ReleasePlan.ActionID+":output:0" {
		return sequence, fmt.Errorf(
			"allocation lowering validation: %s changed initial chain origin",
			fn.Name,
		)
	}
	held, ok := c.nestedIslandActiveHeldOrdinalV2(sequence.descriptor)
	if !ok {
		return sequence, fmt.Errorf(
			"allocation lowering validation: %s finite chain descriptor is not unique",
			fn.Name,
		)
	}
	sequence.heldOrdinal = held
	sequence.rootLocal = -1
	allowedRootStores := make(map[int]bool)
	var previousEnd int
	for position := range sequence.sites {
		site := &sequence.sites[position]
		site.store = physical[site.producePlanID]
		site.sourceBirth = births[site.sourceBinding] - 1
		sourceBinding, sourceFound := c.nestedIslandActiveBindingV3(fn.Name, site.sourceBinding)
		if !sourceFound || site.sourceBirth < 0 || sourceBinding.BirthID !=
			fn.Instrs[site.sourceBirth].ReleasePlan.ActionID+":output:0" {
			return sequence, fmt.Errorf(
				"allocation lowering validation: %s changed staged chain origin %d",
				fn.Name,
				position,
			)
		}
		if site.store < 11 || site.sourceBirth < 4 || site.store+10 >= len(fn.Instrs) ||
			site.sourceBirth+5 != site.store-11 ||
			(position == 0 && sequence.oldBirth+5 != site.sourceBirth-4) ||
			(position > 0 && previousEnd+1 != site.sourceBirth-4) {
			return sequence, fmt.Errorf(
				"allocation lowering validation: %s nonadjacent chain generation %d",
				fn.Name,
				position,
			)
		}
		store, load, old := fn.Instrs[site.store], fn.Instrs[site.store-1], fn.Instrs[site.store-4]
		if store.Kind != ir.IRStoreLocal || load.Kind != ir.IRLoadLocal ||
			fn.Instrs[site.store-5].Kind != ir.IRLoadLocal ||
			fn.Instrs[site.store-2].Kind != ir.IRLabel ||
			old.Kind != ir.IRDropOwned || fn.Instrs[site.store-3].Kind != ir.IRIslandFree ||
			old.ReleasePlan != fn.Instrs[site.store-3].ReleasePlan ||
			old.ReleasePlan.PlanID != site.dropPlanID ||
			load.ReleaseTransferPlan.PlanID != site.transferPlanID ||
			store.ReleaseProducePlan.PlanID != site.producePlanID ||
			load.Pos != store.Pos || old.Pos != store.Pos ||
			fn.Instrs[site.store-3].Pos != store.Pos ||
			!c.islandRef(fn.Name, old.ReleasePlan, string(plir.ReleaseUseDrop), old.Pos) ||
			!c.islandRef(fn.Name, load.ReleaseTransferPlan, string(plir.ReleaseUseTransfer), load.Pos) ||
			!c.islandRef(fn.Name, store.ReleaseProducePlan, string(plir.ReleaseUseProduce), store.Pos) {
			return sequence, fmt.Errorf(
				"allocation lowering validation: %s changed chain release or move %d",
				fn.Name,
				position,
			)
		}
		if sequence.rootLocal < 0 {
			sequence.rootLocal = store.Local
		}
		site.scratchLocal = load.Local
		if store.Local != sequence.rootLocal || fn.Instrs[site.store-5].Local != sequence.rootLocal ||
			site.scratchLocal == sequence.rootLocal ||
			!c.nestedIslandActiveGuardV3(fn, site.store, sequence.rootLocal, sequence.heldOrdinal) ||
			!nestedIslandActiveMoveStoresV3(fn, site.store, sequence.rootLocal, site.scratchLocal) ||
			!c.nestedIslandActiveConstructorV3(fn, site.sourceBirth, site.scratchLocal,
				site.sourceBinding, sequence.heldOrdinal) {
			return sequence, fmt.Errorf(
				"allocation lowering validation: %s changed chain stores or guard %d",
				fn.Name,
				position,
			)
		}
		if position > 0 && site.oldBinding != sequence.sites[position-1].targetBinding {
			return sequence, fmt.Errorf(
				"allocation lowering validation: %s stale chain predecessor %d",
				fn.Name,
				position,
			)
		}
		site.size = fn.Instrs[site.sourceBirth-3].Imm
		for _, index := range []int{site.store, site.store + 2, site.store + 4} {
			allowedRootStores[index] = true
		}
		previousEnd = site.store + 10
	}
	if sequence.oldBirth+4 >= len(fn.Instrs) ||
		!c.nestedIslandActiveConstructorV3(fn, sequence.oldBirth, sequence.rootLocal,
			sequence.oldBinding, sequence.heldOrdinal) {
		return sequence, fmt.Errorf(
			"allocation lowering validation: %s changed initial chain birth",
			fn.Name,
		)
	}
	sequence.oldSize = fn.Instrs[sequence.oldBirth-3].Imm
	for _, index := range []int{sequence.oldBirth + 2, sequence.oldBirth + 3, sequence.oldBirth + 4} {
		allowedRootStores[index] = true
	}
	triples := make([]int, 0, len(sequence.sites)+1)
	triples = append(triples, sequence.rootLocal)
	for _, site := range sequence.sites {
		triples = append(triples, site.scratchLocal)
	}
	for left, base := range triples {
		if base < 1 || base+1 >= fn.LocalSlots {
			return sequence, fmt.Errorf(
				"allocation lowering validation: %s chain slot outside locals",
				fn.Name,
			)
		}
		for right := left + 1; right < len(triples); right++ {
			if base-1 <= triples[right]+1 && triples[right]-1 <= base+1 {
				return sequence, fmt.Errorf("allocation lowering validation: %s aliased chain scratch", fn.Name)
			}
		}
	}
	for index, instr := range fn.Instrs {
		for _, base := range triples {
			if instr.Kind == ir.IRLocalAddr && instr.Local >= base-1 && instr.Local <= base+1 {
				return sequence, fmt.Errorf(
					"allocation lowering validation: %s protected chain address",
					fn.Name,
				)
			}
		}
		if index >= sequence.oldBirth-4 && instr.Kind == ir.IRStoreLocal &&
			instr.Local >= sequence.rootLocal-1 && instr.Local <= sequence.rootLocal+1 &&
			!allowedRootStores[index] {
			return sequence, fmt.Errorf(
				"allocation lowering validation: %s unproved chain root store",
				fn.Name,
			)
		}
		for _, site := range sequence.sites {
			if index > site.store+10 &&
				(instr.Kind == ir.IRLoadLocal || instr.Kind == ir.IRStoreLocal) &&
				instr.Local >= site.scratchLocal-1 && instr.Local <= site.scratchLocal+1 {
				return sequence, fmt.Errorf(
					"allocation lowering validation: %s stale chain scratch use",
					fn.Name,
				)
			}
		}
	}
	if !nestedIslandActiveSequenceCFGV4(fn, sequence) {
		return sequence, fmt.Errorf(
			"allocation lowering validation: %s invalid finite chain CFG",
			fn.Name,
		)
	}
	sequence.borrowCopies,
		sequence.borrowGuards,
		sequence.viewMakes,
		err = nestedIslandActiveFinalBorrowV4(
		fn,
		sequence,
	)
	if err != nil {
		return sequence, err
	}
	return sequence, nil
}

func nestedIslandActiveSequenceCFGV4(fn ir.IRFunc, sequence nestedIslandActiveSequenceV4) bool {
	labels, err := ownedLabelMap(fn)
	if err != nil || len(sequence.sites) < 2 {
		return false
	}
	guardTargets := make(map[int]int, len(sequence.sites)*2)
	events := []int{sequence.oldBirth}
	rootReady := make(map[int]bool)
	rootReady[sequence.oldBirth+4] = true
	for _, site := range sequence.sites {
		guardTargets[site.store-10] = site.store - 2
		guardTargets[site.store-6] = site.store - 2
		events = append(events, site.sourceBirth, site.store-4, site.store-3, site.store, site.store+10)
		rootReady[site.store+4] = true
	}
	start, end := sequence.oldBirth-4, sequence.sites[len(sequence.sites)-1].store+10
	for index, instr := range fn.Instrs {
		if index >= start && index <= end {
			if instr.Kind == ir.IRJmp {
				return false
			}
			if instr.Kind == ir.IRJmpIfZero {
				if _, found := guardTargets[index]; !found {
					return false
				}
			}
		}
		if instr.Kind != ir.IRJmp && instr.Kind != ir.IRJmpIfZero {
			continue
		}
		target, found := labels[instr.Label]
		if !found || target <= index {
			return false
		}
		if expected, known := guardTargets[index]; known && target != expected {
			return false
		}
		if target >= start && target <= end {
			if expected, known := guardTargets[index]; !known || expected != target {
				return false
			}
		}
	}
	type state struct {
		index, event int
		ready        bool
	}
	seen := make(map[state]bool)
	reached := make([]bool, len(events))
	work := []state{{index: 0}}
	push := func(from, to int, current state) bool {
		if to <= from || to >= len(fn.Instrs) {
			return false
		}
		current.index = to
		work = append(work, current)
		return true
	}
	for len(work) != 0 {
		current := work[len(work)-1]
		work = work[:len(work)-1]
		if seen[current] {
			continue
		}
		seen[current] = true
		index := current.index
		if index < 0 || index >= len(fn.Instrs) {
			return false
		}
		if current.event < len(events) && index == events[current.event] {
			reached[current.event] = true
			current.event++
		} else {
			for next := current.event + 1; next < len(events); next++ {
				if index == events[next] {
					return false
				}
			}
		}
		if rootReady[index] {
			current.ready = true
		}
		if fn.Instrs[index].Kind == ir.IRStoreLocal && index != sequence.oldBirth+3 {
			for _, site := range sequence.sites {
				if index == site.store {
					current.ready = false
				}
			}
		}
		instr := fn.Instrs[index]
		if instr.Kind == ir.IRReturn {
			if current.event != len(events) || !current.ready {
				return false
			}
			continue
		}
		if instr.Kind == ir.IRJmpIfZero {
			if _, guard := guardTargets[index]; guard {
				// The independently checked root stores and the absence of any
				// intervening protected root write prove this guard true.
				if !current.ready || !push(index, index+1, current) {
					return false
				}
				continue
			}
		}
		if instr.Kind == ir.IRJmp || instr.Kind == ir.IRJmpIfZero {
			target, known := labels[instr.Label]
			if !known || !push(index, target, current) {
				return false
			}
		}
		if instr.Kind != ir.IRJmp && !push(index, index+1, current) {
			return false
		}
	}
	for _, visited := range reached {
		if !visited {
			return false
		}
	}
	return true
}

func (sequence nestedIslandActiveSequenceV4) samePhysicalV4(
	other nestedIslandActiveSequenceV4,
) bool {
	if sequence.function == "" || sequence.function != other.function ||
		sequence.rootValue != other.rootValue || sequence.descriptor != other.descriptor ||
		sequence.rootLocal != other.rootLocal || sequence.heldOrdinal != other.heldOrdinal ||
		sequence.oldBinding != other.oldBinding || sequence.oldBirth != other.oldBirth ||
		sequence.oldSize != other.oldSize ||
		len(sequence.sites) != len(other.sites) {
		return false
	}
	for index, site := range sequence.sites {
		if site != other.sites[index] {
			return false
		}
	}
	if len(sequence.borrowCopies) != len(other.borrowCopies) ||
		len(sequence.borrowGuards) != len(other.borrowGuards) ||
		len(sequence.viewMakes) != len(other.viewMakes) {
		return false
	}
	for index, copy := range sequence.borrowCopies {
		if copy != other.borrowCopies[index] {
			return false
		}
	}
	for index, site := range sequence.viewMakes {
		if site != other.viewMakes[index] {
			return false
		}
	}
	for index, guard := range sequence.borrowGuards {
		if guard != other.borrowGuards[index] {
			return false
		}
	}
	return true
}

func (sequence nestedIslandActiveSequenceV4) siteAtV4(
	store int,
) (nestedIslandActiveSequenceSiteV4, bool) {
	for _, site := range sequence.sites {
		if site.store == store {
			return site, true
		}
	}
	return nestedIslandActiveSequenceSiteV4{}, false
}

func (sequence nestedIslandActiveSequenceV4) terminalV4(fn ir.IRFunc, freed map[string]bool) error {
	if !freed[explicitIslandHandleTag(fn.Name, sequence.oldBirth)] {
		return fmt.Errorf(
			"allocation lowering validation: %s initial finite Island generation reaches return live",
			fn.Name,
		)
	}
	for _, site := range sequence.sites {
		if !freed[explicitIslandHandleTag(fn.Name, site.store)] {
			return fmt.Errorf(
				"allocation lowering validation: %s finite Island generation %d reaches return live",
				fn.Name,
				site.store,
			)
		}
	}
	return nil
}

func (sequence nestedIslandActiveSequenceV4) noLocalAliasesV4(fn ir.IRFunc, locals []string) error {
	for _, index := range append([]int{sequence.oldBirth}, sequenceStoreIndicesV4(sequence.sites)...) {
		tag := explicitIslandHandleTag(fn.Name, index)
		count := 0
		for local, localTag := range locals {
			if localTag != tag {
				continue
			}
			count++
			if index == sequence.sites[len(sequence.sites)-1].store &&
				local != sequence.rootLocal && sequence.finalBorrowLocalV4(local) {
				continue
			}
			if count > 1 || local != sequence.rootLocal {
				return fmt.Errorf(
					"allocation lowering validation: %s finite Island generation %s has an unproved local alias "+
						"at %d",
					fn.Name,
					tag,
					local,
				)
			}
		}
	}
	return nil
}

func (sequence nestedIslandActiveSequenceV4) finalBorrowLocalV4(local int) bool {
	for _, copy := range sequence.borrowCopies {
		if copy.target == local {
			return true
		}
	}
	return false
}

func (sequence nestedIslandActiveSequenceV4) finalTagUseAllowedV4(
	fn ir.IRFunc, index int,
) bool {
	instr := fn.Instrs[index]
	switch instr.Kind {
	case ir.IRStoreLocal:
		for _, copy := range sequence.borrowCopies {
			if copy.index == index && copy.target == instr.Local {
				return true
			}
		}
	case ir.IRIslandMakeSliceU8, ir.IRIslandMakeSliceU16, ir.IRIslandMakeSliceI32:
		for _, at := range sequence.viewMakes {
			if at == index {
				return true
			}
		}
	case ir.IRCmpEqI64:
		if index >= 2 && index+1 < len(fn.Instrs) &&
			fn.Instrs[index-2].Kind == ir.IRLoadLocal &&
			fn.Instrs[index-1].Kind == ir.IRLoadLocal &&
			fn.Instrs[index-1].Local == sequence.rootLocal &&
			fn.Instrs[index+1].Kind == ir.IRJmpIfZero {
			for _, copy := range sequence.borrowCopies {
				if copy.kind == 4 && copy.target == fn.Instrs[index-2].Local {
					return true
				}
			}
		}
	case ir.IRDropOwned, ir.IRIslandFree:
		if instr.Kind == ir.IRDropOwned && index >= 1 && index+1 < len(fn.Instrs) &&
			fn.Instrs[index-1].Kind == ir.IRLoadLocal &&
			fn.Instrs[index-1].Local == sequence.rootLocal &&
			fn.Instrs[index+1].Kind == ir.IRIslandFree &&
			instr.ReleasePlan.BindingID == sequence.sites[len(sequence.sites)-1].targetBinding {
			return true
		}
		if instr.Kind == ir.IRIslandFree && index >= 2 &&
			fn.Instrs[index-2].Kind == ir.IRLoadLocal &&
			fn.Instrs[index-2].Local == sequence.rootLocal &&
			fn.Instrs[index-1].Kind == ir.IRDropOwned &&
			instr.ReleasePlan.BindingID == sequence.sites[len(sequence.sites)-1].targetBinding {
			return true
		}
	}
	return false
}

func sequenceStoreIndicesV4(sites []nestedIslandActiveSequenceSiteV4) []int {
	indices := make([]int, 0, len(sites))
	for _, site := range sites {
		indices = append(indices, site.store)
	}
	return indices
}

// The final owner may be read through the checked optional/enum projection.
// These are non-owning copies. They never become another release binding.
// Earlier generations and every copy outside the physical projection remain
// subject to the strict one-local rule above.
func nestedIslandActiveFinalBorrowV4(
	fn ir.IRFunc, sequence nestedIslandActiveSequenceV4,
) ([]nestedIslandActiveBorrowCopyV4, []nestedIslandActiveBorrowGuardV4, []int, error) {
	start := sequence.sites[len(sequence.sites)-1].store + 11
	if start >= len(fn.Instrs) {
		return nil, nil, nil, fmt.Errorf(
			"allocation lowering validation: %s missing finite Island suffix",
			fn.Name,
		)
	}
	capLocals := map[int]bool{sequence.rootLocal: true}
	tagLocals := map[int]bool{sequence.rootLocal - 1: true}
	presentLocals := map[int]bool{sequence.rootLocal + 1: true}
	protected := make(map[int]bool)
	for _, base := range append(
		[]int{sequence.rootLocal},
		sequenceScratchLocalsV4(sequence.sites)...,
	) {
		for local := base - 1; local <= base+1; local++ {
			protected[local] = true
		}
	}
	var copies []nestedIslandActiveBorrowCopyV4
	var makes []int
	guards := make(map[int]uint8)
	copyTarget := func(local int) bool {
		return local >= 0 && local < fn.LocalSlots && !protected[local] &&
			!capLocals[local] && !tagLocals[local] && !presentLocals[local]
	}
	for index := start; index < len(fn.Instrs); index++ {
		at := fn.Instrs[index:]
		if len(at) >= 6 && at[0].Kind == ir.IRLoadLocal && tagLocals[at[0].Local] &&
			at[1].Kind == ir.IRLoadLocal && capLocals[at[1].Local] &&
			at[2].Kind == ir.IRLoadLocal && presentLocals[at[2].Local] &&
			at[3].Kind == ir.IRStoreLocal && at[4].Kind == ir.IRStoreLocal &&
			at[5].Kind == ir.IRStoreLocal &&
			at[3].Local != at[4].Local && at[3].Local != at[5].Local &&
			at[4].Local != at[5].Local &&
			copyTarget(at[3].Local) && copyTarget(at[4].Local) && copyTarget(at[5].Local) {
			presentLocals[at[3].Local] = true
			capLocals[at[4].Local] = true
			tagLocals[at[5].Local] = true
			copies = append(copies, nestedIslandActiveBorrowCopyV4{
				index: index + 4, source: at[1].Local, target: at[4].Local,
				tagTarget: at[5].Local, presentTarget: at[3].Local, kind: 3,
			})
			index += 5
			continue
		}
		if len(at) >= 4 && at[0].Kind == ir.IRLoadLocal && tagLocals[at[0].Local] &&
			at[1].Kind == ir.IRLoadLocal && capLocals[at[1].Local] &&
			at[2].Kind == ir.IRStoreLocal && at[3].Kind == ir.IRStoreLocal &&
			at[2].Local != at[3].Local && copyTarget(at[2].Local) && copyTarget(at[3].Local) {
			capLocals[at[2].Local] = true
			tagLocals[at[3].Local] = true
			copies = append(copies, nestedIslandActiveBorrowCopyV4{
				index: index + 2, source: at[1].Local, target: at[2].Local,
				tagTarget: at[3].Local, kind: 2,
			})
			index += 3
			continue
		}
		if len(at) >= 5 && at[0].Kind == ir.IRLoadLocal && capLocals[at[0].Local] &&
			at[1].Kind == ir.IRStoreLocal && copyTarget(at[1].Local) &&
			at[2].Kind == ir.IRLoadLocal && at[2].Local == at[1].Local &&
			at[3].Kind == ir.IRConstI32 && nestedIslandActiveViewMakeV4(at[4].Kind) {
			capLocals[at[1].Local] = true
			copies = append(copies, nestedIslandActiveBorrowCopyV4{
				index: index + 1, source: at[0].Local, target: at[1].Local, kind: 1,
			})
			index++
			continue
		}
		if len(at) >= 2 && at[0].Kind == ir.IRLoadLocal &&
			capLocals[at[0].Local] && at[0].Local != sequence.rootLocal &&
			at[1].Kind == ir.IRStoreLocal && copyTarget(at[1].Local) {
			// A checked match can bind the held owner without using it.
			// The copy is non-owning and must remain dead after the binding.
			capLocals[at[1].Local] = true
			copies = append(copies, nestedIslandActiveBorrowCopyV4{
				index: index + 1, source: at[0].Local, target: at[1].Local, kind: 5,
			})
			index++
			continue
		}
		if len(at) >= 2 && at[0].Kind == ir.IRLoadLocal && presentLocals[at[0].Local] &&
			at[1].Kind == ir.IRJmpIfZero {
			guards[index+1] = 1
		}
		if len(at) >= 4 && at[0].Kind == ir.IRLoadLocal && tagLocals[at[0].Local] &&
			at[1].Kind == ir.IRConstI32 && at[1].Imm == sequence.heldOrdinal &&
			at[2].Kind == ir.IRCmpEqI32 && at[3].Kind == ir.IRJmpIfZero {
			guards[index+3] = 2
		}
		if nestedIslandActiveViewMakeV4(at[0].Kind) {
			if index < 2 || fn.Instrs[index-2].Kind != ir.IRLoadLocal ||
				!capLocals[fn.Instrs[index-2].Local] ||
				fn.Instrs[index-1].Kind != ir.IRConstI32 || len(at) < 5 ||
				at[1].Kind != ir.IRStoreLocal || at[2].Kind != ir.IRStoreLocal ||
				at[3].Kind != ir.IRLoadLocal ||
				!capLocals[at[3].Local] || at[4].Kind != ir.IRStoreLocal ||
				!copyTarget(at[4].Local) {
				return nil, nil, nil, fmt.Errorf(
					"allocation lowering validation: %s unbound finite Island view",
					fn.Name,
				)
			}
			makes = append(makes, index)
			capLocals[at[4].Local] = true
			copies = append(copies, nestedIslandActiveBorrowCopyV4{
				index: index + 4, source: at[3].Local, target: at[4].Local, kind: 4,
			})
			index += 4
			continue
		}
		if at[0].Kind == ir.IRStoreLocal {
			delete(capLocals, at[0].Local)
			delete(tagLocals, at[0].Local)
			delete(presentLocals, at[0].Local)
		}
	}
	if len(copies) != 0 && len(guards) == 0 {
		return nil, nil, nil, fmt.Errorf(
			"allocation lowering validation: %s unguarded finite Island borrow",
			fn.Name,
		)
	}
	for _, makeIndex := range makes {
		if !nestedIslandActiveBorrowGuardsV4(fn, start, makeIndex, guards) {
			return nil, nil, nil, fmt.Errorf(
				"allocation lowering validation: %s unguarded finite Island view",
				fn.Name,
			)
		}
	}
	for _, copy := range copies {
		if copy.kind == 5 {
			if !nestedIslandActiveBorrowGuardsV4(fn, start, copy.index, guards) {
				return nil, nil, nil, fmt.Errorf(
					"allocation lowering validation: %s unguarded finite Island owner binding",
					fn.Name,
				)
			}
			for index := copy.index + 1; index < len(fn.Instrs); index++ {
				if fn.Instrs[index].Kind == ir.IRLoadLocal &&
					fn.Instrs[index].Local == copy.target {
					return nil, nil, nil, fmt.Errorf(
						"allocation lowering validation: %s used finite Island dead owner binding",
						fn.Name,
					)
				}
			}
			continue
		}
		if copy.kind != 4 {
			continue
		}
		seenUse := false
		for index := copy.index + 1; index < len(fn.Instrs); index++ {
			instr := fn.Instrs[index]
			if instr.Kind == ir.IRStoreLocal && instr.Local == copy.target {
				if index == 0 || fn.Instrs[index-1].Kind != ir.IRConstI32 ||
					fn.Instrs[index-1].Imm != 0 {
					return nil, nil, nil, fmt.Errorf(
						"allocation lowering validation: %s overwritten finite Island view owner",
						fn.Name,
					)
				}
			}
			if instr.Kind != ir.IRLoadLocal || instr.Local != copy.target {
				continue
			}
			if index+3 >= len(fn.Instrs) ||
				fn.Instrs[index+1].Kind != ir.IRLoadLocal ||
				fn.Instrs[index+1].Local != sequence.rootLocal ||
				fn.Instrs[index+2].Kind != ir.IRCmpEqI64 ||
				fn.Instrs[index+3].Kind != ir.IRJmpIfZero {
				return nil, nil, nil, fmt.Errorf(
					"allocation lowering validation: %s escaped finite Island view owner",
					fn.Name,
				)
			}
			seenUse = true
		}
		if !seenUse {
			return nil, nil, nil, fmt.Errorf(
				"allocation lowering validation: %s unused finite Island view owner",
				fn.Name,
			)
		}
	}
	// A copied owner or its guard cannot carry address-based aliases. Scan
	// the complete function: an address taken before the checked copy is
	// still able to overwrite that local after the copy.
	borrowedLocals := make(map[int]bool)
	for _, copy := range copies {
		borrowedLocals[copy.target] = true
		if copy.kind == 2 || copy.kind == 3 {
			borrowedLocals[copy.tagTarget] = true
		}
		if copy.kind == 3 {
			borrowedLocals[copy.presentTarget] = true
		}
	}
	for _, instr := range fn.Instrs {
		if instr.Kind == ir.IRLocalAddr && borrowedLocals[instr.Local] {
			return nil, nil, nil, fmt.Errorf(
				"allocation lowering validation: %s protected finite Island borrow address",
				fn.Name,
			)
		}
	}
	labels, err := ownedLabelMap(fn)
	if err != nil {
		return nil, nil, nil, err
	}
	var guardSites []nestedIslandActiveBorrowGuardV4
	for index := start; index < len(fn.Instrs); index++ {
		if kind := guards[index]; kind != 0 {
			target, found := labels[fn.Instrs[index].Label]
			if !found {
				return nil, nil, nil, fmt.Errorf(
					"allocation lowering validation: %s unresolved finite Island borrow guard",
					fn.Name,
				)
			}
			guardSites = append(
				guardSites,
				nestedIslandActiveBorrowGuardV4{index: index, target: target, kind: kind},
			)
		}
	}
	return copies, guardSites, makes, nil
}

func sequenceScratchLocalsV4(sites []nestedIslandActiveSequenceSiteV4) []int {
	out := make([]int, 0, len(sites))
	for _, site := range sites {
		out = append(out, site.scratchLocal)
	}
	return out
}

func nestedIslandActiveViewMakeV4(kind ir.IRInstrKind) bool {
	return kind == ir.IRIslandMakeSliceU8 || kind == ir.IRIslandMakeSliceU16 ||
		kind == ir.IRIslandMakeSliceI32
}

func nestedIslandActiveBorrowGuardsV4(
	fn ir.IRFunc, start, makeIndex int, guards map[int]uint8,
) bool {
	labels, err := ownedLabelMap(fn)
	if err != nil {
		return false
	}
	type state struct {
		index  int
		guards uint8
	}
	seen := make(map[state]bool)
	work := []state{{index: start}}
	reached := false
	for len(work) != 0 {
		current := work[len(work)-1]
		work = work[:len(work)-1]
		if seen[current] {
			continue
		}
		seen[current] = true
		if current.index < start || current.index >= len(fn.Instrs) {
			return false
		}
		if current.index == makeIndex {
			if current.guards != 3 {
				return false
			}
			reached = true
			continue
		}
		instr := fn.Instrs[current.index]
		if instr.Kind == ir.IRReturn {
			continue
		}
		if instr.Kind == ir.IRJmp || instr.Kind == ir.IRJmpIfZero {
			target, ok := labels[instr.Label]
			if !ok || target <= current.index {
				return false
			}
			if target <= makeIndex {
				work = append(work, state{index: target, guards: current.guards})
			}
		}
		if instr.Kind != ir.IRJmp && current.index+1 <= makeIndex {
			work = append(work, state{index: current.index + 1,
				guards: current.guards | guards[current.index]})
		}
	}
	return reached
}

// A summary is not a release receipt. Walk its actual terminal paths with the
// same V2 lifetime rules before using it as the V4 physical peer.
func validateNestedIslandActiveSequenceSummaryV4(
	fn ir.IRFunc, tracked map[string]islandExpectation,
	summaries map[string]islandReturnSummary, calls islandCallLifetimesV2,
) error {
	physical, err := physicalExplicitIslandExpectations(fn, tracked)
	if err != nil {
		return err
	}
	locals, err := initialExplicitIslandLifetimeLocals(fn, physical)
	if err != nil {
		return err
	}
	for _, param := range fn.OwnedParams {
		if param.OwnershipDomain == ir.IROwnershipDomainIsland &&
			len(param.Guards) == 0 && param.Local >= 0 && param.Local < len(locals) {
			locals[param.Local] = islandParamTag(param.Local)
		}
	}
	labels := make(map[int]int)
	for index, instr := range fn.Instrs {
		if instr.Kind == ir.IRLabel {
			labels[instr.Label] = index
		}
	}
	work := calls.guardedParams[fn.Name].initialStatesV2(locals)
	seen := make(map[string]bool)
	for len(work) != 0 {
		current := work[len(work)-1]
		work = work[:len(work)-1]
		if current.idx < 0 || current.idx >= len(fn.Instrs) {
			return fmt.Errorf(
				"allocation lowering validation: %s finite Island summary escapes function",
				fn.Name,
			)
		}
		key := islandLifetimeStateKey(current)
		if seen[key] {
			continue
		}
		seen[key] = true
		next, err := stepExplicitIslandLifetimeState(fn, current, labels, physical, summaries, calls)
		if err != nil {
			return err
		}
		work = append(work, next...)
	}
	return nil
}
