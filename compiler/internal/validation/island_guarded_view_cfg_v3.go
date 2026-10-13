package validation

import (
	"fmt"
	"reflect"

	"tetra_language/compiler/internal/allocplan"
	"tetra_language/compiler/internal/ir"
	"tetra_language/compiler/internal/plir"
)

// guardedConsumeViewFinalV3 is deliberately before the planned-only return in
// allocation lowering validation. A checked V3 source without lower-produced
// physical evidence cannot become a native function.
func guardedConsumeViewFinalV3(plan *allocplan.Plan, actual, summary *ir.IRProgram) error {
	if plan == nil || actual == nil || summary == nil {
		return fmt.Errorf("allocation lowering validation: missing guarded view final input")
	}
	if len(plan.GuardedConsumeViewCFGV3) == 0 && len(plan.GuardedConsumeViewPhysicalV3) == 0 {
		for _, fn := range actual.Funcs {
			if guardedConsumeViewUnrecordedV3(fn) {
				return fmt.Errorf(
					"allocation lowering validation: guarded view function %q has no checked V3 row",
					fn.Name,
				)
			}
		}
		return nil
	}
	if err := allocplan.VerifyGuardedConsumeViewPhysicalIRV3(plan, actual); err != nil {
		return fmt.Errorf("allocation lowering validation: %w", err)
	}
	if summary != actual {
		if err := allocplan.VerifyGuardedConsumeViewPhysicalIRV3(plan, summary); err != nil {
			return fmt.Errorf("allocation lowering validation: summary: %w", err)
		}
	}
	byActual := make(map[string]ir.IRFunc, len(actual.Funcs))
	for _, fn := range actual.Funcs {
		if _, duplicate := byActual[fn.Name]; duplicate {
			return fmt.Errorf("allocation lowering validation: duplicate guarded view function %q", fn.Name)
		}
		byActual[fn.Name] = fn
	}
	bySummary := make(map[string]ir.IRFunc, len(summary.Funcs))
	for _, fn := range summary.Funcs {
		if _, duplicate := bySummary[fn.Name]; duplicate {
			return fmt.Errorf("allocation lowering validation: duplicate summary function %q", fn.Name)
		}
		bySummary[fn.Name] = fn
	}
	selected := make(map[string]bool, len(plan.GuardedConsumeViewPhysicalV3))
	for index, row := range plan.GuardedConsumeViewPhysicalV3 {
		if selected[row.Function] {
			return fmt.Errorf(
				"allocation lowering validation: duplicate guarded view physical function %q",
				row.Function,
			)
		}
		selected[row.Function] = true
		fn, found := byActual[row.Function]
		if !found {
			return fmt.Errorf(
				"allocation lowering validation: guarded view %q is absent from actual IR",
				row.Function,
			)
		}
		fromSummary, found := bySummary[row.Function]
		if !found || !reflect.DeepEqual(fn, fromSummary) {
			return fmt.Errorf(
				"allocation lowering validation: guarded view %q differs from summary IR",
				row.Function,
			)
		}
		if err := guardedConsumeViewFinalFuncV3(
			plan.GuardedConsumeViewCFGV3[index],
			row,
			fn,
		); err != nil {
			return fmt.Errorf("allocation lowering validation: guarded view %q: %w", row.Function, err)
		}
	}
	for _, fn := range actual.Funcs {
		if !selected[fn.Name] && guardedConsumeViewUnrecordedV3(fn) {
			return fmt.Errorf(
				"allocation lowering validation: guarded view function %q has no physical V3 row",
				fn.Name,
			)
		}
	}
	// Admit source-bound V3 rows only after the actual and summary IR pass all
	// final checks above. This does not establish native execution or runtime trust.
	return nil
}

func guardedConsumeViewUnrecordedV3(fn ir.IRFunc) bool {
	guarded := false
	for _, owner := range fn.OwnedParams {
		guarded = guarded || owner.GuardedRootDescriptor != ""
	}
	if !guarded {
		return false
	}
	makes := 0
	for _, instr := range fn.Instrs {
		if instr.Kind == ir.IRIslandMakeSliceU8 {
			makes++
		}
	}
	return makes >= 2
}

// The V2 caller and release transport still run for a V3 callee. Only the
// exact entry copy and view births are additional protected payload reads.
// Terminal owner loads remain subject to the V2 checked-release test.
func (c islandCallLifetimesV2) guardedViewPhysicalReadsV3(
	fn ir.IRFunc, group *guardedNestedParamGroupV2,
) (map[int]bool, error) {
	checked, hasSource := c.guardedViewSourcesV3[fn.Name]
	row, hasPhysical := c.guardedViewPhysicalV3[fn.Name]
	if !hasSource || !hasPhysical || group == nil {
		return nil, fmt.Errorf("allocation lowering validation: %s lacks checked V3 view origin", fn.Name)
	}
	candidate := &allocplan.Plan{
		GuardedConsumeViewCFGV3:      []allocplan.GuardedConsumeViewCFGV3{checked},
		GuardedConsumeViewPhysicalV3: []allocplan.GuardedConsumeViewPhysicalV3{row},
	}
	if err := allocplan.VerifyGuardedConsumeViewPhysicalIRV3(candidate,
		&ir.IRProgram{Funcs: []ir.IRFunc{fn}}); err != nil {
		return nil, fmt.Errorf("allocation lowering validation: %s: %w", fn.Name, err)
	}
	if err := guardedConsumeViewFinalFuncV3(checked, row, fn); err != nil {
		return nil, fmt.Errorf("allocation lowering validation: %s: %w", fn.Name, err)
	}
	allowed := map[int]bool{row.Entry.OwnerLoadIndex: true}
	for _, view := range row.Views {
		allowed[view.MakeIndex+3] = true
	}
	islandLocal, heapLocal := -1, -1
	for _, owner := range group.owners {
		switch owner.OwnershipDomain {
		case ir.IROwnershipDomainIsland:
			if islandLocal >= 0 || owner.Local != row.IslandCapabilityLocal {
				return nil, fmt.Errorf(
					"allocation lowering validation: %s changed checked Island owner",
					fn.Name,
				)
			}
			islandLocal = owner.Local
		case ir.IROwnershipDomainHeap:
			if heapLocal >= 0 || !row.HasHeapLeaf || owner.Local != row.HeapPointerLocal ||
				owner.OwnerTokenLocal != row.HeapTokenLocal {
				return nil, fmt.Errorf("allocation lowering validation: %s changed checked heap owner", fn.Name)
			}
			heapLocal = owner.Local
		default:
			return nil, fmt.Errorf("allocation lowering validation: %s has unknown checked owner", fn.Name)
		}
	}
	if islandLocal < 0 || row.HasHeapLeaf != (heapLocal >= 0) {
		return nil, fmt.Errorf("allocation lowering validation: %s lost checked terminal owners", fn.Name)
	}
	for _, terminal := range row.Terminals {
		if terminal.IslandDropIndex <= 0 || terminal.IslandDropIndex >= len(fn.Instrs) ||
			fn.Instrs[terminal.IslandDropIndex-1].Kind != ir.IRLoadLocal ||
			fn.Instrs[terminal.IslandDropIndex-1].Local != islandLocal ||
			!c.exactReleaseRef(fn.Name, fn.Instrs[terminal.IslandDropIndex].ReleasePlan) {
			return nil, fmt.Errorf(
				"allocation lowering validation: %s lost checked Island terminal release",
				fn.Name,
			)
		}
		allowed[terminal.IslandDropIndex-1] = true
		if row.HasHeapLeaf {
			if terminal.HeapDropIndex <= 0 || terminal.HeapDropIndex >= len(fn.Instrs) ||
				fn.Instrs[terminal.HeapDropIndex-1].Kind != ir.IRLoadLocal ||
				fn.Instrs[terminal.HeapDropIndex-1].Local != heapLocal ||
				!c.exactReleaseRef(fn.Name, fn.Instrs[terminal.HeapDropIndex].ReleasePlan) {
				return nil, fmt.Errorf(
					"allocation lowering validation: %s lost checked heap terminal release",
					fn.Name,
				)
			}
			allowed[terminal.HeapDropIndex-1] = true
		}
	}
	return allowed, nil
}

type guardedViewScenarioV3 uint8

const (
	guardedViewHeldV3 guardedViewScenarioV3 = iota
	guardedViewOtherV3
	guardedViewNoneV3
)

type guardedViewPathV3 struct {
	pc                     int
	scenario               guardedViewScenarioV3
	defs                   []int
	makes                  [2]bool
	ordinalSite            int
	statusSite             int
	islandDrop, islandFree int
	heapDrop, heapRelease  int
}

// guardedConsumeViewFinalFuncV3 reads the final instructions, builds its own
// forward CFG, and follows each possible root arm. It does not use the row
// digest as a substitute for reaching definitions or terminal liveness.
func guardedConsumeViewFinalFuncV3(
	checked allocplan.GuardedConsumeViewCFGV3,
	row allocplan.GuardedConsumeViewPhysicalV3,
	fn ir.IRFunc,
) error {
	if len(row.Views) != 2 || len(row.Terminals) != 4 ||
		len(checked.Source.Terminals) != len(row.Terminals) ||
		fn.ParamSlots < 0 || fn.LocalSlots < fn.ParamSlots || fn.LocalSlots > 4096 ||
		len(fn.Instrs) == 0 || len(fn.Instrs) > 4096 ||
		row.RootBase < 0 || row.RootSlots < 3 || row.RootSlots > fn.ParamSlots ||
		row.RootBase > fn.ParamSlots-row.RootSlots ||
		row.PatternOwnerLocal < 0 || row.PatternOwnerLocal >= fn.LocalSlots ||
		row.HasHeapLeaf && (row.HeapTokenLocal < 0 || row.HeapTokenLocal >= fn.LocalSlots) ||
		row.RequiresMemDomain && (row.MemoryDomainLocal < 0 || row.MemoryDomainLocal >= fn.LocalSlots ||
			row.AllocatorAuthorityLocal < 0 || row.AllocatorAuthorityLocal >= fn.LocalSlots) {
		return fmt.Errorf("unsupported final view or instruction extent")
	}
	for _, view := range row.Views {
		if view.ViewBase < 0 || view.ViewBase >= fn.LocalSlots-1 ||
			view.TokenLocal < 0 || view.TokenLocal >= fn.LocalSlots {
			return fmt.Errorf("final view local is outside function")
		}
	}
	for _, terminal := range row.Terminals {
		if len(terminal.ViewClearStores) != len(row.Views) {
			return fmt.Errorf("final terminal view clears are incomplete")
		}
	}
	labels := make(map[int]int)
	for index, instr := range fn.Instrs {
		if instr.Kind != ir.IRLabel {
			continue
		}
		if _, duplicate := labels[instr.Label]; duplicate {
			return fmt.Errorf("duplicate final CFG label")
		}
		labels[instr.Label] = index
	}
	other, otherOK := labels[row.Entry.OtherLabel]
	none, noneOK := labels[row.Entry.NoneLabel]
	if !otherOK || !noneOK || other <= row.Entry.OwnerStoreIndex || none <= other {
		return fmt.Errorf("final root arms changed")
	}
	for index, instr := range fn.Instrs {
		if instr.Kind == ir.IRReturn {
			continue
		}
		if instr.Kind == ir.IRJmp || instr.Kind == ir.IRJmpIfZero {
			target, found := labels[instr.Label]
			if !found || target <= index {
				return fmt.Errorf("final CFG has a missing or backward edge at %d", index)
			}
		}
		if instr.Kind != ir.IRJmp && index+1 == len(fn.Instrs) {
			return fmt.Errorf("final CFG falls through its end")
		}
	}
	terminalAt := make(map[int]int, len(row.Terminals))
	makeAt := make(map[int]int, len(row.Views))
	heapBinding := ""
	for _, owned := range row.OwnedParams {
		if owned.OwnershipDomain == ir.IROwnershipDomainHeap {
			if heapBinding != "" {
				return fmt.Errorf("final heap owner is not unique")
			}
			heapBinding = owned.ReleaseBinding.BindingID
		}
	}
	if row.HasHeapLeaf && heapBinding == "" || !row.HasHeapLeaf && heapBinding != "" {
		return fmt.Errorf("final heap owner inventory changed")
	}
	protected := make(map[int]bool)
	for local := row.RootBase; local < row.RootBase+row.RootSlots; local++ {
		protected[local] = true
	}
	protected[row.PatternOwnerLocal] = true
	if row.HasHeapLeaf {
		protected[row.HeapTokenLocal] = true
	}
	if row.RequiresMemDomain {
		protected[row.MemoryDomainLocal] = true
		protected[row.AllocatorAuthorityLocal] = true
	}
	for index, view := range row.Views {
		if _, duplicate := makeAt[view.MakeIndex]; duplicate {
			return fmt.Errorf("duplicate final view birth")
		}
		makeAt[view.MakeIndex] = index
		protected[view.ViewBase] = true
		protected[view.ViewBase+1] = true
		protected[view.TokenLocal] = true
	}
	for index, terminal := range row.Terminals {
		if _, duplicate := terminalAt[terminal.ReturnIndex]; duplicate {
			return fmt.Errorf("duplicate final terminal")
		}
		terminalAt[terminal.ReturnIndex] = index
	}
	for index, instr := range fn.Instrs {
		if instr.Kind == ir.IRLocalAddr && protected[instr.Local] {
			return fmt.Errorf("protected final local address escapes at %d", index)
		}
	}
	seenPC := make([]bool, len(fn.Instrs))
	seenTerminal := make([]bool, len(row.Terminals))
	for _, scenario := range []guardedViewScenarioV3{
		guardedViewHeldV3, guardedViewOtherV3, guardedViewNoneV3,
	} {
		defs := make([]int, fn.LocalSlots)
		for local := range defs {
			defs[local] = -2 // No definition.
		}
		for local := 0; local < fn.ParamSlots; local++ {
			defs[local] = -1 // The checked incoming parameter.
		}
		work := []guardedViewPathV3{
			{pc: 0, scenario: scenario, defs: defs, ordinalSite: -1, statusSite: -1},
		}
		steps := 0
		for len(work) != 0 {
			last := len(work) - 1
			state := work[last]
			work = work[:last]
			steps++
			if steps > 20000 || state.pc < 0 || state.pc >= len(fn.Instrs) {
				return fmt.Errorf("final CFG path is unbounded")
			}
			index := state.pc
			instr := fn.Instrs[index]
			seenPC[index] = true
			for _, terminal := range row.Terminals {
				statusStart := terminal.IslandDropIndex - 7 - 6*len(row.Views)
				if row.HasHeapLeaf {
					statusStart = terminal.HeapDropIndex - 7
				}
				if index == statusStart-2 {
					state.ordinalSite = index
				}
				if index == statusStart-1 {
					state.statusSite = index
				}
			}
			if instr.Kind == ir.IRLoadLocal && protected[instr.Local] {
				if instr.Local < 0 || instr.Local >= len(state.defs) ||
					!guardedViewLoadHasOriginV3(row, state, instr.Local) {
					return fmt.Errorf("protected local %d has wrong reaching definition at %d", instr.Local, index)
				}
			}
			if instr.Kind == ir.IRStoreLocal {
				if instr.Local < 0 || instr.Local >= len(state.defs) {
					return fmt.Errorf("final store has invalid local")
				}
				if protected[instr.Local] && !guardedViewStoreHasOriginV3(row, fn, index, instr.Local) {
					return fmt.Errorf("protected local %d has unproved store at %d", instr.Local, index)
				}
				state.defs[instr.Local] = index
			}
			if view, found := makeAt[index]; found {
				if instr.Kind != ir.IRIslandMakeSliceU8 ||
					instr.Name != row.Views[view].AllocationID ||
					state.scenario != guardedViewHeldV3 || state.makes[view] {
					return fmt.Errorf("view birth outside held arm or repeated")
				}
				state.makes[view] = true
			}
			for _, terminal := range row.Terminals {
				if index == terminal.IslandDropIndex {
					if instr.Kind != ir.IRDropOwned ||
						instr.ReleasePlan.BindingID != checked.Source.IslandBindingID ||
						instr.OwnershipDomain != ir.IROwnershipDomainIsland ||
						instr.HasOwnerToken {
						return fmt.Errorf("final Island drop site changed")
					}
					state.islandDrop++
				}
				if index == terminal.IslandFreeIndex {
					if instr.Kind != ir.IRIslandFree ||
						instr.ReleasePlan.BindingID != checked.Source.IslandBindingID ||
						instr.OwnershipDomain != ir.IROwnershipDomainIsland {
						return fmt.Errorf("final Island free site changed")
					}
					state.islandFree++
				}
				if row.HasHeapLeaf && index == terminal.HeapDropIndex {
					if instr.Kind != ir.IRDropOwned ||
						instr.ReleasePlan.BindingID != heapBinding ||
						instr.OwnershipDomain != ir.IROwnershipDomainHeap ||
						!instr.HasOwnerToken || instr.OwnerTokenLocal != row.HeapTokenLocal ||
						instr.RequiresMemDomain != row.RequiresMemDomain ||
						instr.MemoryDomainLocal != row.MemoryDomainLocal ||
						instr.AllocatorAuthorityLocal != row.AllocatorAuthorityLocal {
						return fmt.Errorf("final heap drop site changed")
					}
					state.heapDrop++
				}
				if row.HasHeapLeaf && index == terminal.HeapReleaseIndex {
					if instr.Kind != ir.IRReleaseAllocation ||
						instr.ReleasePlan.BindingID != heapBinding ||
						!instr.HasOwnerToken || instr.OwnerTokenLocal != row.HeapTokenLocal ||
						instr.RequiresMemDomain != row.RequiresMemDomain ||
						instr.MemoryDomainLocal != row.MemoryDomainLocal ||
						instr.AllocatorAuthorityLocal != row.AllocatorAuthorityLocal {
						return fmt.Errorf("final heap release site changed")
					}
					state.heapRelease++
				}
			}
			if instr.Kind == ir.IRReturn {
				terminalIndex, found := terminalAt[index]
				if !found || !guardedViewTerminalStateV3(checked, row, fn, labels, state, terminalIndex) {
					return fmt.Errorf("final return %d has wrong owner, view, or status state", index)
				}
				seenTerminal[terminalIndex] = true
				continue
			}
			switch instr.Kind {
			case ir.IRJmp:
				state.pc = labels[instr.Label]
				work = append(work, state)
			case ir.IRJmpIfZero:
				zero, known := guardedViewBranchZeroV3(
					fn,
					index,
					row,
					checked.Source.PatternAlias.CaseOrdinal,
					state.scenario,
				)
				if !known || zero {
					branch := state
					branch.pc = labels[instr.Label]
					if !known {
						branch.defs = append([]int(nil), state.defs...)
					}
					work = append(work, branch)
				}
				if !known || !zero {
					state.pc = index + 1
					work = append(work, state)
				}
			default:
				state.pc = index + 1
				work = append(work, state)
			}
		}
	}
	allowedDead := make([]bool, len(fn.Instrs))
	for _, terminal := range row.Terminals {
		if len(terminal.LiveViewSets) != 1 || len(terminal.LiveViewSets[0]) != 0 {
			continue
		}
		if row.HasHeapLeaf {
			for index := terminal.HeapDropIndex - 5; index <= terminal.HeapReleaseIndex; index++ {
				if index >= 0 && index < len(allowedDead) {
					allowedDead[index] = true
				}
			}
		}
		start := terminal.IslandDropIndex - 7 - 6*len(row.Views) + 2
		for index := start; index <= terminal.IslandFreeIndex; index++ {
			if index >= 0 && index < len(allowedDead) {
				allowedDead[index] = true
			}
		}
	}
	for index, reached := range seenPC {
		if !reached && !allowedDead[index] {
			return fmt.Errorf("final CFG has unproved dead instruction or side entry %d", index)
		}
	}
	for index, reached := range seenTerminal {
		if !reached {
			return fmt.Errorf("final terminal %d is unreachable", index)
		}
	}
	return nil
}

func guardedViewLoadHasOriginV3(
	row allocplan.GuardedConsumeViewPhysicalV3,
	state guardedViewPathV3,
	local int,
) bool {
	if local >= row.RootBase && local < row.RootBase+row.RootSlots ||
		row.HasHeapLeaf && local == row.HeapTokenLocal ||
		row.RequiresMemDomain &&
			(local == row.MemoryDomainLocal || local == row.AllocatorAuthorityLocal) {
		return state.defs[local] == -1
	}
	if local == row.PatternOwnerLocal {
		return state.scenario == guardedViewHeldV3 && state.defs[local] == row.Entry.OwnerStoreIndex
	}
	for index, view := range row.Views {
		if local == view.ViewBase || local == view.ViewBase+1 || local == view.TokenLocal {
			if !state.makes[index] {
				return false
			}
			want := view.PointerStoreIndex
			if local == view.ViewBase+1 {
				want = view.LengthStoreIndex
			} else if local == view.TokenLocal {
				want = view.TokenStoreIndex
			}
			return state.defs[local] == want
		}
	}
	return false
}

func guardedViewStoreHasOriginV3(
	row allocplan.GuardedConsumeViewPhysicalV3,
	fn ir.IRFunc,
	site, local int,
) bool {
	if site == row.Entry.OwnerStoreIndex && local == row.PatternOwnerLocal &&
		site > 0 && fn.Instrs[site-1].Kind == ir.IRLoadLocal &&
		fn.Instrs[site-1].Local == row.IslandCapabilityLocal {
		return true
	}
	for _, view := range row.Views {
		if site == view.LengthStoreIndex && local == view.ViewBase+1 ||
			site == view.PointerStoreIndex && local == view.ViewBase ||
			site == view.TokenStoreIndex && local == view.TokenLocal {
			return true
		}
		if local == view.TokenLocal && site > 0 && site < row.Entry.PresentLoadIndex &&
			fn.Instrs[site-1].Kind == ir.IRConstI32 && fn.Instrs[site-1].Imm == 0 {
			return true
		}
	}
	for _, terminal := range row.Terminals {
		for viewIndex, stores := range terminal.ViewClearStores {
			locals := [3]int{
				row.Views[viewIndex].TokenLocal,
				row.Views[viewIndex].ViewBase,
				row.Views[viewIndex].ViewBase + 1,
			}
			for part, at := range stores {
				if site == at && local == locals[part] && site > 0 &&
					fn.Instrs[site-1].Kind == ir.IRConstI32 && fn.Instrs[site-1].Imm == 0 {
					return true
				}
			}
		}
	}
	return false
}

func guardedViewBranchZeroV3(
	fn ir.IRFunc,
	index int,
	row allocplan.GuardedConsumeViewPhysicalV3,
	ordinal int32,
	scenario guardedViewScenarioV3,
) (bool, bool) {
	if index >= 1 && fn.Instrs[index-1].Kind == ir.IRLoadLocal &&
		fn.Instrs[index-1].Local == row.RootBase+row.RootSlots-1 {
		return scenario == guardedViewNoneV3, true
	}
	if index >= 3 && fn.Instrs[index-1].Kind == ir.IRCmpEqI32 &&
		fn.Instrs[index-2].Kind == ir.IRConstI32 && fn.Instrs[index-2].Imm == ordinal &&
		fn.Instrs[index-3].Kind == ir.IRLoadLocal && fn.Instrs[index-3].Local == row.RootBase {
		return scenario != guardedViewHeldV3, true
	}
	return false, false
}

func guardedViewTerminalStateV3(
	checked allocplan.GuardedConsumeViewCFGV3,
	row allocplan.GuardedConsumeViewPhysicalV3,
	fn ir.IRFunc,
	labels map[int]int,
	state guardedViewPathV3,
	terminalIndex int,
) bool {
	terminal := row.Terminals[terminalIndex]
	sourceTerminal := checked.Source.Terminals[terminalIndex]
	if terminal.Kind != sourceTerminal.Kind || terminal.SourceOperation != sourceTerminal.Operation ||
		terminal.Source != sourceTerminal.Source || terminal.SourceBlock != sourceTerminal.Block {
		return false
	}
	other, none := labels[row.Entry.OtherLabel], labels[row.Entry.NoneLabel]
	held := state.scenario == guardedViewHeldV3
	if held && terminal.ReturnIndex >= other ||
		state.scenario == guardedViewOtherV3 &&
			(terminal.ReturnIndex < other || terminal.ReturnIndex >= none) ||
		state.scenario == guardedViewNoneV3 && terminal.ReturnIndex < none {
		return false
	}
	if state.islandDrop != boolIntGuardedViewFinalV3(held) ||
		state.islandFree != boolIntGuardedViewFinalV3(held) ||
		state.heapDrop != boolIntGuardedViewFinalV3(held && row.HasHeapLeaf) ||
		state.heapRelease != boolIntGuardedViewFinalV3(held && row.HasHeapLeaf) {
		return false
	}
	if len(terminal.LiveViewSets) != 1 ||
		len(terminal.LiveViewSets[0]) != 2*boolIntGuardedViewFinalV3(held) {
		return false
	}
	for index, view := range row.Views {
		if state.makes[index] != held {
			return false
		}
		if held {
			stores := terminal.ViewClearStores[index]
			if state.defs[view.TokenLocal] != stores[0] ||
				state.defs[view.ViewBase] != stores[1] ||
				state.defs[view.ViewBase+1] != stores[2] {
				return false
			}
		} else if state.defs[view.ViewBase] != -2 || state.defs[view.ViewBase+1] != -2 {
			return false
		}
	}
	statusStart := terminal.IslandDropIndex - 7 - 6*len(row.Views)
	if row.HasHeapLeaf {
		statusStart = terminal.HeapDropIndex - 7
	}
	if statusStart < 2 || statusStart >= len(fn.Instrs) ||
		state.ordinalSite != statusStart-2 ||
		state.statusSite != statusStart-1 ||
		fn.Instrs[statusStart-2].Kind != ir.IRConstI32 ||
		fn.Instrs[statusStart-1].Kind != ir.IRConstI32 {
		return false
	}
	if terminal.Kind == plir.OpThrow {
		throwCase := sourceTerminal.ThrowCase
		return throwCase != nil &&
			throwCase.Type != "" &&
			throwCase.Case != "" &&
			throwCase.Ordinal >= 0 &&
			fn.Instrs[statusStart-2].Imm == throwCase.Ordinal && fn.Instrs[statusStart-1].Imm == 1
	}
	return terminal.Kind == plir.OpReturn && sourceTerminal.ThrowCase == nil &&
		fn.Instrs[statusStart-2].Imm == 0 && fn.Instrs[statusStart-1].Imm == 0
}

func boolIntGuardedViewFinalV3(value bool) int {
	if value {
		return 1
	}
	return 0
}
