package validation

import (
	"strconv"
	"strings"
	"testing"

	"tetra_language/compiler/internal/allocplan"
	"tetra_language/compiler/internal/frontend"
	"tetra_language/compiler/internal/ir"
	"tetra_language/compiler/internal/lower"
	"tetra_language/compiler/internal/memorypipeline"
	"tetra_language/compiler/internal/module"
	"tetra_language/compiler/internal/semantics"
)

func TestNestedConsumedParamRealLoweringV2(t *testing.T) {
	for _, tc := range []struct{ name, cases, value string }{
		{"held-empty-first", "    case empty\n    case held(island, []u8)\n",
			"Inner.held(core.island_new(64), core.make_u8(3))"},
		{"held-first", "    case held(island, []u8)\n    case empty\n",
			"Inner.held(core.island_new(64), core.make_u8(3))"},
		{"none", "    case empty\n    case held(island, []u8)\n", "none"},
		{"empty", "    case empty\n    case held(island, []u8)\n", "Inner.empty"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			source := "enum Inner:\n" + tc.cases +
				"func take(value: consume Inner?) -> Int:\n    return 0\n" +
				"func main() -> Int\nuses alloc, islands, mem:\n    unsafe:\n" +
				"        let value: Inner? = " + tc.value + "\n" +
				"        return take(value)\n"
			file, err := frontend.ParseFile([]byte(source), tc.name+".tetra")
			if err != nil {
				t.Fatal(err)
			}
			world := &module.World{EntryModule: file.Module, Files: []*frontend.FileAST{file},
				ByModule: map[string]*frontend.FileAST{file.Module: file}}
			checked, err := semantics.CheckWorldOpt(world, semantics.CheckOptions{
				RequireMain: true, CanonicalAggregateReleaseV1: true,
			})
			if err != nil {
				t.Fatal(err)
			}
			state, err := memorypipeline.Build(checked, memorypipeline.Options{Target: "linux-x64"})
			if err != nil {
				t.Fatal(err)
			}
			result, err := lower.LowerPlannedProgram(checked, state.Plan, lower.Options{
				Target: "linux-x64", CanonicalReleaseLowering: true,
				PhysicalOwnerTokenABI: true,
			})
			if err != nil {
				t.Fatal(err)
			}
			if err := state.ApplyLowering(result.Program, result.Evidence); err != nil {
				t.Fatal(err)
			}
			if err := ValidateAllocationLowering(state.Plan, result.Program); err != nil {
				t.Fatal(err)
			}
		})
	}
}

func TestNestedConsumedParamRealThrowingLoweringV2(t *testing.T) {
	const source = `enum Inner:
    case empty
    case held(island)
enum Failure:
    case bad
func take(value: consume Inner?, fail: Bool) -> Int throws Failure:
    if fail:
        throw Failure.bad
    return 7
func run(fail: Bool) -> Int throws Failure
uses alloc, islands, mem:
    unsafe:
        let value: Inner? = Inner.held(core.island_new(64))
        let result: Int = try take(value, fail)
        return result
func main() -> Int
uses alloc, islands, mem:
    let result: Int = catch run(false):
        case Failure.bad:
            0
    return result
`
	file, err := frontend.ParseFile([]byte(source), "nested-consume-throw.tetra")
	if err != nil {
		t.Fatal(err)
	}
	world := &module.World{EntryModule: file.Module, Files: []*frontend.FileAST{file},
		ByModule: map[string]*frontend.FileAST{file.Module: file}}
	checked, err := semantics.CheckWorldOpt(world, semantics.CheckOptions{
		RequireMain: true, CanonicalAggregateReleaseV1: true,
		ExplicitMemoryRuntimeV2: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	state, err := memorypipeline.Build(checked, memorypipeline.Options{Target: "linux-x64"})
	if err != nil {
		t.Fatal(err)
	}
	result, err := lower.LowerPlannedProgram(checked, state.Plan, lower.Options{
		Target: "linux-x64", CanonicalReleaseLowering: true,
		PhysicalOwnerTokenABI: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := state.ApplyLowering(result.Program, result.Evidence); err != nil {
		t.Fatal(err)
	}
	if err := ValidateAllocationLowering(state.Plan, result.Program); err != nil {
		t.Fatal(err)
	}
}

func TestNestedConsumedParamDistinctSummaryPhysicalV2(t *testing.T) {
	const source = `enum Inner:
    case empty
    case held(island, []u8)
func take(value: consume Inner?) -> Int:
    return 0
func absent() -> Int
uses alloc, islands, mem:
    unsafe:
        let value: Inner? = none
        return take(value)
func main() -> Int uses alloc, islands, mem:
    return absent()
`
	file, err := frontend.ParseFile([]byte(source), "distinct-summary.tetra")
	if err != nil {
		t.Fatal(err)
	}
	world := &module.World{EntryModule: file.Module, Files: []*frontend.FileAST{file},
		ByModule: map[string]*frontend.FileAST{file.Module: file}}
	checked, err := semantics.CheckWorldOpt(world, semantics.CheckOptions{
		RequireMain: true, CanonicalAggregateReleaseV1: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	state, err := memorypipeline.Build(checked, memorypipeline.Options{Target: "linux-x64"})
	if err != nil {
		t.Fatal(err)
	}
	result, err := lower.LowerPlannedProgram(checked, state.Plan, lower.Options{
		Target: "linux-x64", CanonicalReleaseLowering: true,
		PhysicalOwnerTokenABI: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := state.ApplyLowering(result.Program, result.Evidence); err != nil {
		t.Fatal(err)
	}
	clone := func() *ir.IRProgram {
		out := *result.Program
		out.Funcs = append([]ir.IRFunc(nil), result.Program.Funcs...)
		for index := range out.Funcs {
			out.Funcs[index].Instrs = append([]ir.IRInstr(nil), out.Funcs[index].Instrs...)
			out.Funcs[index].LocalScalarKinds = append(
				[]ir.IRScalarKindV1(nil), out.Funcs[index].LocalScalarKinds...)
			for call := range out.Funcs[index].Instrs {
				out.Funcs[index].Instrs[call].GuardedConsumeTransportV2.Tokens = append(
					[]ir.IRGuardedConsumeTokenV2(nil),
					out.Funcs[index].Instrs[call].GuardedConsumeTransportV2.Tokens...,
				)
			}
		}
		return &out
	}
	actual := clone()
	if err := ValidateAllocationLoweringWithSummaryProgram(
		state.Plan, actual, result.Program,
	); err != nil {
		t.Fatalf("valid distinct summary rejected: %v", err)
	}
	changed := false
	for fnIndex := range actual.Funcs {
		fn := &actual.Funcs[fnIndex]
		if fn.Name != "absent" {
			continue
		}
		for callIndex := range fn.Instrs {
			call := &fn.Instrs[callIndex]
			if call.Kind != ir.IRCall || call.Name != "take" {
				continue
			}
			witness := &call.GuardedConsumeTransportV2
			oldBase, newBase := witness.SourceRootLocal, fn.LocalSlots
			fn.LocalScalarKinds = append(fn.LocalScalarKinds,
				fn.LocalScalarKinds[oldBase:oldBase+witness.RootSlots]...)
			fn.LocalSlots += witness.RootSlots
			for index := 0; index < witness.SourceLoadIndex; index++ {
				store := &fn.Instrs[index]
				if store.Kind == ir.IRStoreLocal && store.Local >= oldBase &&
					store.Local < oldBase+witness.RootSlots {
					store.Local += newBase - oldBase
				}
			}
			for slot := 0; slot < witness.RootSlots; slot++ {
				fn.Instrs[witness.SourceLoadIndex+slot].Local = newBase + slot
			}
			witness.SourceRootLocal = newBase
			if !ir.VerifyGuardedConsumeTransportV2(*fn, callIndex, *witness) {
				t.Fatal("changed emitted caller has no coherent local transport")
			}
			changed = true
		}
	}
	if !changed {
		t.Fatal("missing guarded emitted call")
	}
	if err := lower.VerifyProgram(actual); err != nil {
		t.Fatalf("coherent actual caller failed general IR shape: %v", err)
	}
	if err := ValidateAllocationLoweringWithSummaryProgram(
		state.Plan, actual, result.Program,
	); err == nil {
		t.Fatal("intact summary hid changed emitted guarded caller")
	}
}

func guardedNestedParamFixtureV2(t *testing.T, cases string, mainSource ...string) (
	*allocplan.Plan, ir.IRFunc,
) {
	t.Helper()
	main := "func main() -> Int:\n    return 0\n"
	if len(mainSource) != 0 {
		main = mainSource[0]
	}
	source := "enum Inner:\n" + cases +
		"func take(value: consume Inner?) -> Int:\n    return 0\n" +
		main
	file, err := frontend.ParseFile([]byte(source), "guarded-param.tetra")
	if err != nil {
		t.Fatal(err)
	}
	world := &module.World{EntryModule: file.Module, Files: []*frontend.FileAST{file},
		ByModule: map[string]*frontend.FileAST{file.Module: file}}
	checked, err := semantics.CheckWorldOpt(world, semantics.CheckOptions{
		RequireMain: true, CanonicalAggregateReleaseV1: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	state, err := memorypipeline.Build(checked, memorypipeline.Options{})
	if err != nil {
		t.Fatal(err)
	}
	var take semantics.CheckedFunc
	for _, fn := range checked.Funcs {
		if fn.Name == "take" {
			take = fn
		}
	}
	if take.Decl == nil {
		t.Fatal("missing checked consume function")
	}
	root := take.Locals["value"]
	leaves, supported := semantics.OwnedReleaseGuardedLeavesV2("Inner?", checked.Types)
	if !supported {
		t.Fatal("missing checked guarded layout")
	}
	ref := checked.FuncSigs["take"].ParamReleaseDescriptors[0]
	if ref == nil {
		t.Fatal("missing release root")
	}
	fn := ir.IRFunc{Name: "take", ParamSlots: root.SlotCount + 1,
		LocalSlots: root.SlotCount + 1, SourceValueBaseLocal: root.Base,
		NativeIslandCapabilityV2: true}
	for _, binding := range state.Plan.Functions {
		if binding.Name != "take" {
			continue
		}
		for _, entry := range binding.ReleaseBindings {
			for _, leaf := range leaves {
				if entry.ValueID != "param:value."+leaf.Path {
					continue
				}
				param := ir.IROwnedParam{Local: root.Base + leaf.Offset,
					GuardedRootLocal: root.Base, GuardedRootDescriptor: ref.DescriptorID,
					GuardedParamIndex: 0, ReleaseBinding: ir.IRReleaseBindingRefV1{
						BindingID: entry.ID, BindingDigest: entry.Digest,
						DescriptorID: entry.DescriptorID,
					},
				}
				for _, guard := range leaf.Guards {
					param.Guards = append(param.Guards, ir.IRIslandResultGuardV2{
						Slot: guard.Offset, Kind: ir.IRIslandResultGuardKindV2(guard.Kind),
						ExpectedOrdinal: guard.ExpectedOrdinal,
					})
				}
				if leaf.TypeName == "island" {
					param.LayoutID = "layout:island:v1"
					param.OwnershipDomain = ir.IROwnershipDomainIsland
					param.ReleaseKind = ir.IRReleaseKindIslandMappingV1
				} else {
					param.LayoutID = "layout:owned-allocation:v2"
					param.OwnershipDomain = ir.IROwnershipDomainHeap
					param.ReleaseKind = ir.IRReleaseKindWorkerSpanHeapV2
					param.OwnerTokenLocal = root.SlotCount
					param.HasOwnerToken = true
				}
				fn.OwnedParams = append(fn.OwnedParams, param)
			}
		}
	}
	if len(fn.OwnedParams) != len(leaves) {
		t.Fatalf("IR entries=%d, checked leaves=%d", len(fn.OwnedParams), len(leaves))
	}
	return state.Plan, fn
}

func guardedNestedReleaseRefV2(release allocplan.ReleasePlanV1) ir.IRReleasePlanRefV1 {
	return ir.IRReleasePlanRefV1{
		PlanID: release.ID, PlanDigest: release.Digest,
		ActionID: release.ActionID, ActionSource: release.ActionSource,
		Role: string(release.Role), BindingID: release.BindingID,
		BindingDigest: release.BindingDigest, DescriptorID: release.DescriptorID,
		DescriptorAction: string(release.DescriptorAction.Kind),
		EarlyReleaseSafe: release.EarlyReleaseSafe,
	}
}

func guardedNestedSourcePosV2(t *testing.T, source string) frontend.Position {
	t.Helper()
	parts := strings.Split(source, ":")
	if len(parts) != 3 {
		t.Fatalf("invalid plan source %q", source)
	}
	line, lineErr := strconv.Atoi(parts[1])
	col, colErr := strconv.Atoi(parts[2])
	if lineErr != nil || colErr != nil {
		t.Fatalf("invalid plan source %q", source)
	}
	return frontend.Position{File: parts[0], Line: line, Col: col}
}

func TestNestedConsumedParamGuardedEntryStatesV2(t *testing.T) {
	for _, tc := range []struct{ name, cases string }{
		{"empty-first", "    case empty\n    case held(island, []u8)\n"},
		{"held-first", "    case held(island, []u8)\n    case empty\n"},
		{"shared-slot", "    case left(island)\n    case right(island)\n"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			plan, fn := guardedNestedParamFixtureV2(t, tc.cases)
			program := &ir.IRProgram{Funcs: []ir.IRFunc{fn}}
			calls := newIslandCallLifetimesV2(plan, program)
			group, err := calls.guardedNestedParamGroupV2(fn)
			if err != nil || group == nil {
				t.Fatalf("entry=%+v err=%v", group, err)
			}
			states := group.initialStatesV2(make([]string, fn.LocalSlots))
			if len(states) != 3 {
				t.Fatalf("entry states=%d", len(states))
			}
			if err := group.terminalV2(fn, states[0]); err != nil {
				t.Fatalf("inactive none needs a release: %v", err)
			}
			for i := 1; i < 3; i++ {
				state := states[i]
				ordinal := int32(i - 1)
				active := 0
				for _, param := range group.owners {
					if param.OwnershipDomain != ir.IROwnershipDomainIsland ||
						param.Guards[1].ExpectedOrdinal != ordinal {
						continue
					}
					active++
					tag := guardedIslandParamTagV2(param.Local, param.ReleaseBinding.BindingID)
					if state.locals[param.Local] != tag || group.terminalV2(fn, state) == nil {
						t.Fatal("active Island lacks unique unreleased entry identity")
					}
					state.freed[tag] = true
				}
				if active == 0 && group.terminalV2(fn, state) != nil {
					t.Fatal("inactive enum arm needed a release")
				}
				if active > 0 && group.terminalV2(fn, state) != nil {
					t.Fatal("released active arm remained live")
				}
			}
			wrong := fn
			wrong.OwnedParams = append([]ir.IROwnedParam(nil), fn.OwnedParams...)
			wrong.OwnedParams[0].Guards = append(
				[]ir.IRIslandResultGuardV2(nil),
				fn.OwnedParams[0].Guards...)
			wrong.OwnedParams[0].Guards[1].ExpectedOrdinal = 3
			if _, err := calls.guardedNestedParamGroupV2(wrong); err == nil {
				t.Fatal("wrong enum arm acquired entry authority")
			}
			wrong = fn
			wrong.OwnedParams = append([]ir.IROwnedParam(nil), fn.OwnedParams...)
			wrong.OwnedParams[0].GuardedRootDescriptor = "forged:root"
			if _, err := calls.guardedNestedParamGroupV2(wrong); err == nil {
				t.Fatal("wrong root acquired entry authority")
			}
		})
	}
}

func TestNestedConsumedParamPhysicalCallArmV2(t *testing.T) {
	const cases = "    case empty\n    case held(island, []u8)\n"
	for _, tc := range []struct {
		name, value string
		active      bool
	}{
		{"held", "Inner.held(core.island_new(64), core.make_u8(3))", true},
		{"none", "none", false},
		{"empty", "Inner.empty", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			main := "func main() -> Int\nuses alloc, islands, mem:\n    unsafe:\n" +
				"        let value: Inner? = " + tc.value + "\n" +
				"        return take(value)\n"
			plan, callee := guardedNestedParamFixtureV2(t, cases, main)
			caller := ir.IRFunc{Name: "main", LocalSlots: 32,
				NativeIslandCapabilityV2: true}
			var consume ir.IRReleasePlanRefV1
			heapConsumeID := ""
			for _, fn := range plan.Functions {
				if fn.Name != "main" {
					continue
				}
				for _, release := range fn.Releases {
					if string(release.Role) == "produce" &&
						release.DescriptorAction.Kind == "release_island" {
						ref := guardedNestedReleaseRefV2(release)
						caller.Instrs = append(caller.Instrs, ir.IRInstr{
							Kind: ir.IRIslandNew, ReleasePlan: ref,
							Pos: guardedNestedSourcePosV2(t, ref.ActionSource),
						})
					}
					if string(release.Role) == "consume" &&
						release.DescriptorAction.Kind == "release_island" {
						consume = guardedNestedReleaseRefV2(release)
					}
					if string(release.Role) == "consume" &&
						release.DescriptorAction.Kind == "release_allocation" {
						heapConsumeID = release.BindingID
					}
				}
			}
			if tc.active && (len(caller.Instrs) != 1 || consume.PlanID == "") {
				t.Fatalf("active source lacks producer or consume plan: %+v, %+v", caller.Instrs, consume)
			}
			if !tc.active && consume.PlanID != "" {
				t.Fatal("inactive source received consume plan")
			}
			program := &ir.IRProgram{Funcs: []ir.IRFunc{callee, caller}}
			if len(callee.OwnedParams) == 0 {
				t.Fatal("missing checked guarded entry")
			}
			entry := callee.OwnedParams[0]
			rootSlots := entry.Guards[0].Slot + 1
			rootValues := make([]int32, rootSlots)
			islandSlot := -1
			if tc.name != "none" {
				rootValues[entry.Guards[0].Slot] = 1
			}
			for _, owner := range callee.OwnedParams {
				if owner.OwnershipDomain != ir.IROwnershipDomainIsland {
					continue
				}
				islandSlot = owner.Local - entry.GuardedRootLocal
				if tc.active {
					rootValues[owner.Guards[1].Slot] = owner.Guards[1].ExpectedOrdinal
				} else if tc.name == "empty" {
					rootValues[owner.Guards[1].Slot] = 1 - owner.Guards[1].ExpectedOrdinal
				}
			}
			if islandSlot < 0 || islandSlot >= rootSlots {
				t.Fatal("missing checked Island slot")
			}
			for slot := 0; slot < rootSlots; slot++ {
				caller.Instrs = append(caller.Instrs,
					ir.IRInstr{Kind: ir.IRConstI32, Imm: rootValues[slot]})
			}
			for slot := rootSlots - 1; slot >= 0; slot-- {
				caller.Instrs = append(caller.Instrs,
					ir.IRInstr{Kind: ir.IRStoreLocal, Local: 10 + slot})
			}
			if tc.active {
				caller.Instrs = append(caller.Instrs,
					ir.IRInstr{Kind: ir.IRStoreLocal, Local: 10 + islandSlot})
			}
			witness := ir.IRGuardedConsumeTransportV2{
				ParamIndex: 0, SourceRootName: "value", SourceRootType: "Inner?",
				SourceRootLocal: 10, SourceLoadIndex: len(caller.Instrs),
				RootSlots: rootSlots, ArgRootSlot: entry.GuardedRootLocal,
				RootDescriptor: entry.GuardedRootDescriptor,
			}
			for slot := 0; slot < rootSlots; slot++ {
				caller.Instrs = append(caller.Instrs,
					ir.IRInstr{Kind: ir.IRLoadLocal, Local: 10 + slot})
			}
			for _, owner := range callee.OwnedParams {
				if owner.OwnershipDomain != ir.IROwnershipDomainHeap {
					continue
				}
				token := ir.IRGuardedConsumeTokenV2{Slot: owner.OwnerTokenLocal}
				if tc.active {
					token.SourceLocal, token.BindingID = 20, heapConsumeID
					caller.Instrs = append(caller.Instrs,
						ir.IRInstr{Kind: ir.IRLoadLocal, Local: 20})
				} else {
					token.Zero = true
					caller.Instrs = append(caller.Instrs,
						ir.IRInstr{Kind: ir.IRConstI32, Imm: 0})
				}
				witness.Tokens = append(witness.Tokens, token)
			}
			witness.CallIndex = len(caller.Instrs)
			call := ir.IRInstr{Kind: ir.IRCall, Name: "take", ArgSlots: callee.ParamSlots,
				ReleaseConsumePlan: consume, HasGuardedConsumeTransportV2: true,
				GuardedConsumeTransportV2: witness}
			callSources := 0
			for _, row := range plan.GuardedConsumeSourcesV2 {
				if row.Caller != caller.Name || row.CallTarget != callee.Name || row.ParamIndex != 0 {
					continue
				}
				call.Pos = guardedNestedSourcePosV2(t, row.CallSource)
				callee.ContractDigest = row.CalleeContractDigest
				callSources++
			}
			if callSources != 1 {
				t.Fatalf("checked call sources=%d, want 1", callSources)
			}
			caller.Instrs = append(caller.Instrs, call)
			program.Funcs[0] = callee
			program.Funcs[1] = caller
			calls := newIslandCallLifetimesV2(plan, program)
			group, err := calls.guardedNestedParamGroupV2(callee)
			if err != nil {
				t.Fatal(err)
			}
			calls.guardedParams[callee.Name] = group
			popped := make([]string, callee.ParamSlots)
			present := int32(0)
			if tc.name != "none" {
				present = 1
			}
			popped[len(popped)-1-group.optionalSlot] = islandI32ConstTag(present)
			ordinal := int32(0)
			for _, owner := range group.owners {
				if owner.OwnershipDomain != ir.IROwnershipDomainIsland {
					continue
				}
				if tc.active {
					ordinal = owner.Guards[1].ExpectedOrdinal
				} else {
					ordinal = 1 - owner.Guards[1].ExpectedOrdinal
				}
			}
			if present == 1 {
				popped[len(popped)-1-group.enumSlot] = islandI32ConstTag(ordinal)
			}
			if tc.active {
				for _, owner := range group.owners {
					if owner.OwnershipDomain == ir.IROwnershipDomainIsland {
						popped[len(popped)-1-owner.Local] = explicitIslandHandleTag(caller.Name, 0)
					}
				}
			}
			freed := map[string]bool{}
			if reason := calls.consumeIslandCallArgumentsV2(caller, callee, call,
				popped, nil, nil, freed); reason != "" {
				consumes, valid := calls.consumedBindings(caller, call)
				t.Fatalf("valid physical call was refused: %s (consumes=%v valid=%t ref=%+v)",
					reason, consumes, valid, consume)
			}
			if tc.active && !freed[explicitIslandHandleTag(caller.Name, 0)] {
				t.Fatal("caller active owner was not retired")
			}
			if tc.active {
				wrong := append([]string(nil), popped...)
				wrong[len(wrong)-1-group.enumSlot] = islandI32ConstTag(1 - ordinal)
				if reason := calls.consumeIslandCallArgumentsV2(caller, callee, call,
					wrong, nil, nil, map[string]bool{}); reason == "" {
					t.Fatal("changed physical arm retained consume authority")
				}
			}
		})
	}
}

func TestNestedConsumedParamGuardedCleanupV2(t *testing.T) {
	plan, fn := guardedNestedParamFixtureV2(t,
		"    case empty\n    case held(island)\n")
	var drop ir.IRReleasePlanRefV1
	for _, row := range plan.Functions {
		if row.Name != "take" {
			continue
		}
		for _, release := range row.Releases {
			if string(release.Role) == "drop" &&
				release.DescriptorAction.Kind == "release_island" {
				drop = guardedNestedReleaseRefV2(release)
			}
		}
	}
	if drop.PlanID == "" {
		t.Fatal("missing checked guarded entry cleanup")
	}
	_, source, found := strings.Cut(drop.ActionSource, "@")
	if !found {
		t.Fatalf("cleanup source=%q", drop.ActionSource)
	}
	pos := guardedNestedSourcePosV2(t, source)
	program := &ir.IRProgram{Funcs: []ir.IRFunc{fn}}
	calls := newIslandCallLifetimesV2(plan, program)
	group, err := calls.guardedNestedParamGroupV2(fn)
	if err != nil {
		t.Fatal(err)
	}
	var owner ir.IROwnedParam
	for _, param := range group.owners {
		if param.OwnershipDomain == ir.IROwnershipDomainIsland {
			owner = param
		}
	}
	if owner.ReleaseBinding.BindingID == "" {
		t.Fatal("missing Island entry")
	}
	fn.ReturnSlots = 1
	fn.Instrs = []ir.IRInstr{
		{Kind: ir.IRLoadLocal, Local: group.optionalSlot},
		{Kind: ir.IRJmpIfZero, Label: 7},
		{Kind: ir.IRLoadLocal, Local: group.enumSlot},
		{Kind: ir.IRConstI32, Imm: owner.Guards[1].ExpectedOrdinal},
		{Kind: ir.IRCmpEqI32},
		{Kind: ir.IRJmpIfZero, Label: 7},
		{Kind: ir.IRLoadLocal, Local: owner.Local},
		{Kind: ir.IRDropOwned, ReleasePlan: drop, Pos: pos},
		{Kind: ir.IRIslandFree, ReleasePlan: drop, Pos: pos},
		{Kind: ir.IRLabel, Label: 7},
		{Kind: ir.IRConstI32, Imm: 0},
		{Kind: ir.IRReturn},
	}
	program.Funcs[0] = fn
	if err := validateExplicitIslandLifetimes(plan, program, program, nil); err != nil {
		t.Fatalf("guarded active/inactive cleanup failed: %v", err)
	}
	for _, tc := range []struct {
		name   string
		mutate func(*ir.IRFunc)
	}{
		{"wrong-ordinal", func(fn *ir.IRFunc) { fn.Instrs[3].Imm = 1 - owner.Guards[1].ExpectedOrdinal }},
		{"wrong-guard-slot", func(fn *ir.IRFunc) { fn.Instrs[0].Local = group.enumSlot }},
		{"wrong-drop-binding", func(fn *ir.IRFunc) { fn.Instrs[7].ReleasePlan.BindingID = "other" }},
		{"payload-before-guard", func(fn *ir.IRFunc) {
			fn.Instrs = append([]ir.IRInstr{{Kind: ir.IRLoadLocal, Local: owner.Local}}, fn.Instrs...)
		}},
		{"payload-copy", func(fn *ir.IRFunc) {
			fn.Instrs = append([]ir.IRInstr{
				{Kind: ir.IRLoadLocal, Local: owner.Local},
				{Kind: ir.IRStoreLocal, Local: fn.ParamSlots},
			}, fn.Instrs...)
			fn.LocalSlots++
		}},
		{"missing-free", func(fn *ir.IRFunc) { fn.Instrs[8].Kind = ir.IRConstI32 }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			bad := fn
			bad.Instrs = append([]ir.IRInstr(nil), fn.Instrs...)
			tc.mutate(&bad)
			badProgram := &ir.IRProgram{Funcs: []ir.IRFunc{bad}}
			if err := validateExplicitIslandLifetimes(plan, badProgram, badProgram, nil); err == nil {
				t.Fatal("mutated guarded cleanup was accepted")
			}
		})
	}
}
