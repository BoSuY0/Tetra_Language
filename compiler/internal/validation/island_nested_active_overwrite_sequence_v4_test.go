package validation

import (
	"reflect"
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

const nestedIslandActiveSequenceSourceV4 = `enum Inner:
    case empty
    case held(island)
func main() -> Int
uses alloc, islands, mem:
    unsafe:
        var value: Inner? = Inner.held(core.island_new(64))
        value = Inner.held(core.island_new(128))
        value = Inner.held(core.island_new(256))
        value = Inner.held(core.island_new(512))
        return 0
`

func nestedIslandActiveSequenceFixtureV4(
	t *testing.T,
	sites int,
	heldFirst bool,
) (*allocplan.Plan, *ir.IRProgram, int) {
	t.Helper()
	source := nestedIslandActiveSequenceSourceV4
	if sites == 5 {
		source = strings.Replace(source, "        return 0\n",
			"        value = Inner.held(core.island_new(1024))\n"+
				"        value = Inner.held(core.island_new(2048))\n        return 0\n", 1)
	}
	if heldFirst {
		source = strings.Replace(source,
			"    case empty\n    case held(island)",
			"    case held(island)\n    case empty", 1)
	}
	plan, program := islandCallLifetimeProgramV2(t, source)
	for index, function := range program.Funcs {
		if function.Name == "main" {
			return plan, program, index
		}
	}
	t.Fatal("missing genuine checked finite Island function")
	return nil, nil, -1
}

func TestNestedIslandActiveSequenceV4GenuinePublicAdmission(t *testing.T) {
	for _, test := range []struct {
		name      string
		sites     int
		heldFirst bool
	}{
		{"three-held-last", 3, false}, {"three-held-first", 3, true},
		{"five-held-last", 5, false}, {"five-held-first", 5, true},
	} {
		t.Run(test.name, func(t *testing.T) {
			plan, program, index := nestedIslandActiveSequenceFixtureV4(t, test.sites, test.heldFirst)
			calls := newIslandCallLifetimesV2(plan, program)
			sequence, err := calls.nestedIslandActiveSequenceV4(program.Funcs[index])
			if err != nil {
				t.Fatal(err)
			}
			if len(sequence.sites) != test.sites ||
				nestedIslandActivePlanSignalV4(calls.plans["main"]) != test.sites ||
				nestedIslandActivePhysicalMoveCountV4(program.Funcs[index]) != test.sites {
				t.Fatalf("incomplete genuine finite sequence: %+v", sequence)
			}
			if err := ValidateAllocationLowering(plan, program); err != nil {
				t.Fatalf("public final validation refused checked sequence: %v", err)
			}
		})
	}
}

func TestNestedIslandActiveSequenceV4MatchesFrozenTwoSiteV3(t *testing.T) {
	for _, test := range []struct {
		name      string
		heldFirst bool
	}{
		{"held-last", false}, {"held-first", true},
	} {
		t.Run(test.name, func(t *testing.T) {
			plan, program, index := nestedIslandActiveChainFixtureV3(t, test.heldFirst)
			calls := newIslandCallLifetimesV2(plan, program)
			fixed, found, err := calls.nestedIslandActiveChainV3(program.Funcs[index])
			if err != nil || !found {
				t.Fatalf("missing frozen V3 witness: %+v, %v", fixed, err)
			}
			sequence, err := calls.nestedIslandActiveSequenceV4(program.Funcs[index])
			if err != nil {
				t.Fatalf("generic sequence rejected accepted V3 body: %v", err)
			}
			if nestedIslandActivePlanSignalV4(calls.plans["main"]) != 2 ||
				nestedIslandActivePhysicalMoveCountV4(program.Funcs[index]) != 2 {
				t.Fatal("V4 did not recognize both exact plan and physical transitions")
			}
			if len(sequence.sites) != 2 || sequence.oldBirth != fixed.oldBirth ||
				sequence.rootLocal != fixed.rootLocal || sequence.heldOrdinal != fixed.heldOrdinal ||
				sequence.sites[0].store != fixed.firstStore ||
				sequence.sites[1].store != fixed.secondStore ||
				sequence.sites[0].targetBinding != fixed.firstTarget ||
				sequence.sites[1].oldBinding != fixed.secondOld ||
				sequence.sites[1].targetBinding != fixed.secondTarget {
				t.Fatalf("V4/V3 chain disagreement: %+v / %+v", sequence, fixed)
			}
		})
	}
}

func TestNestedIslandActiveSequenceV4PublicPhysicalMutations(t *testing.T) {
	plan, program, index := nestedIslandActiveSequenceFixtureV4(t, 3, false)
	sequence, err := newIslandCallLifetimesV2(
		plan,
		program,
	).nestedIslandActiveSequenceV4(program.Funcs[index])
	if err != nil {
		t.Fatal(err)
	}
	for _, test := range []struct {
		name   string
		change func(*ir.IRFunc)
	}{
		{"first-birth-case", func(fn *ir.IRFunc) {
			fn.Instrs[sequence.oldBirth-4].Imm = 1 - sequence.heldOrdinal
		}},
		{"middle-reuses-g0-drop", func(fn *ir.IRFunc) {
			first, middle := sequence.sites[0], sequence.sites[1]
			fn.Instrs[middle.store-4].ReleasePlan = fn.Instrs[first.store-4].ReleasePlan
			fn.Instrs[middle.store-3].ReleasePlan = fn.Instrs[first.store-3].ReleasePlan
		}},
		{"middle-wrong-root", func(fn *ir.IRFunc) {
			fn.Instrs[sequence.sites[1].store].Local = sequence.rootLocal + 1
		}},
		{"last-source-uninitialized", func(fn *ir.IRFunc) {
			fn.Instrs[sequence.sites[2].sourceBirth+1].Imm = 0
		}},
		{"last-scratch-not-erased", func(fn *ir.IRFunc) {
			fn.Instrs[sequence.sites[2].store+5].Imm = 1
		}},
		{"post-last-root-tag-clobber", func(fn *ir.IRFunc) {
			at := sequence.sites[2].store + 11
			fn.Instrs = append(fn.Instrs[:at], append([]ir.IRInstr{
				{Kind: ir.IRConstI32, Imm: 1 - sequence.heldOrdinal},
				{Kind: ir.IRStoreLocal, Local: sequence.rootLocal - 1},
			}, fn.Instrs[at:]...)...)
		}},
	} {
		t.Run(test.name, func(t *testing.T) {
			bad := cloneNestedIslandActiveChainProgramV3(program, index)
			test.change(&bad.Funcs[index])
			if err := lower.VerifyProgram(bad); err != nil {
				t.Fatalf("mutation stopped at structural IR: %v", err)
			}
			if err := ValidateAllocationLowering(plan, bad); err == nil {
				t.Fatal("public final validation accepted changed finite sequence")
			}
		})
	}
}

func TestNestedIslandActiveSequenceV4AnnotationAndSummaryRefusals(t *testing.T) {
	plan, program, index := nestedIslandActiveSequenceFixtureV4(t, 3, false)
	sequence, err := newIslandCallLifetimesV2(
		plan,
		program,
	).nestedIslandActiveSequenceV4(program.Funcs[index])
	if err != nil {
		t.Fatal(err)
	}
	t.Run("deleted-last-marker-no-downgrade", func(t *testing.T) {
		bad := cloneNestedIslandActiveChainProgramV3(program, index)
		bad.Funcs[index].Instrs[sequence.sites[2].store].ReleaseProducePlan = ir.IRReleasePlanRefV1{}
		if err := lower.VerifyProgram(bad); err != nil {
			t.Fatalf("structural IR: %v", err)
		}
		if err := ValidateAllocationLowering(plan, bad); err == nil ||
			!strings.Contains(err.Error(), "finite chain plan/IR count differs") {
			t.Fatalf("deleted final marker downgraded source plan: %v", err)
		}
	})
	t.Run("duplicate-middle-marker", func(t *testing.T) {
		bad := cloneNestedIslandActiveChainProgramV3(program, index)
		middle := sequence.sites[1]
		bad.Funcs[index].Instrs[middle.store+2].ReleaseProducePlan =
			bad.Funcs[index].Instrs[middle.store].ReleaseProducePlan
		if err := lower.VerifyProgram(bad); err != nil {
			t.Fatalf("structural IR: %v", err)
		}
		if err := ValidateAllocationLowering(plan, bad); err == nil {
			t.Fatal("duplicate physical marker was accepted")
		}
	})
	t.Run("unreachable-extra-marker", func(t *testing.T) {
		bad := cloneNestedIslandActiveChainProgramV3(program, index)
		fn := &bad.Funcs[index]
		local := fn.LocalSlots
		fn.LocalSlots++
		fn.Instrs = append(fn.Instrs,
			ir.IRInstr{Kind: ir.IRConstI32, Imm: 0},
			ir.IRInstr{Kind: ir.IRStoreLocal, Local: local,
				ReleaseProducePlan: fn.Instrs[sequence.sites[2].store].ReleaseProducePlan})
		if err := lower.VerifyProgram(bad); err != nil {
			t.Fatalf("structural IR: %v", err)
		}
		if err := ValidateAllocationLowering(plan, bad); err == nil {
			t.Fatal("unreachable extra produce marker escaped finite-chain count")
		}
	})
	t.Run("changed-summary-middle-size", func(t *testing.T) {
		summary := cloneNestedIslandActiveChainProgramV3(program, index)
		summary.Funcs[index].Instrs[sequence.sites[1].sourceBirth-3].Imm++
		if err := lower.VerifyProgram(summary); err != nil {
			t.Fatalf("structural IR: %v", err)
		}
		if err := ValidateAllocationLoweringWithSummaryProgram(plan, program, summary); err == nil ||
			!strings.Contains(err.Error(), "finite Island summary differs") {
			t.Fatalf("changed summary source size retained authority: %v", err)
		}
	})
	t.Run("missing-summary-final-cleanup", func(t *testing.T) {
		summary := cloneNestedIslandActiveChainProgramV3(program, index)
		fn := &summary.Funcs[index]
		for at, instr := range fn.Instrs {
			if instr.Kind != ir.IRIslandFree ||
				instr.ReleasePlan.BindingID != sequence.sites[2].targetBinding {
				continue
			}
			local := fn.LocalSlots
			fn.LocalSlots++
			fn.Instrs[at] = ir.IRInstr{Kind: ir.IRStoreLocal, Local: local}
			if err := lower.VerifyProgram(summary); err != nil {
				t.Fatalf("structural summary IR: %v", err)
			}
			if err := ValidateAllocationLoweringWithSummaryProgram(plan, program, summary); err == nil {
				t.Fatal("summary without final-generation cleanup retained authority")
			}
			return
		}
		t.Fatal("missing genuine final-generation cleanup")
	})
}

func TestNestedIslandActiveSequenceV4MainlessFunctionIdentity(t *testing.T) {
	plan, program, _ := nestedIslandActiveSequenceFixtureV4(t, 3, false)
	library := *program
	library.MainName = ""
	if err := ValidateAllocationLowering(plan, &library); err != nil {
		t.Fatalf("valid mainless checked function refused: %v", err)
	}
	cache := BuildAllocationSummaryCache(&library, nil, nil)
	if err := ValidateAllocationLoweringWithSummaryCache(plan, &library, cache); err != nil {
		t.Fatalf("valid mainless incremental summary refused: %v", err)
	}
	duplicate := library
	duplicate.Funcs = append(append([]ir.IRFunc(nil), library.Funcs...), library.Funcs[0])
	if err := ValidateAllocationLowering(plan, &duplicate); err == nil ||
		!strings.Contains(err.Error(), "duplicate or empty actual chain IR function") {
		t.Fatalf("duplicate mainless actual function retained authority: %v", err)
	}
	summary := library
	summary.Funcs = append(append([]ir.IRFunc(nil), library.Funcs...), library.Funcs[0])
	if err := ValidateAllocationLoweringWithSummaryProgram(plan, &library, &summary); err == nil ||
		!strings.Contains(err.Error(), "duplicate or empty summary chain IR function") {
		t.Fatalf("duplicate mainless summary function retained authority: %v", err)
	}
	duplicatePlan := *plan
	duplicatePlan.Functions = append(
		append([]allocplan.FunctionPlan(nil), plan.Functions...),
		plan.Functions[0],
	)
	if err := uniqueNestedIslandActiveFunctionsV4(&duplicatePlan, &library, &library); err == nil {
		t.Fatal("duplicate chain plan function bypassed identity preflight")
	}
}

func TestNestedIslandActiveSequenceV4IncrementalRebuildAndSummary(t *testing.T) {
	options := lower.Options{Target: "linux-x64", CanonicalReleaseLowering: true,
		PhysicalOwnerTokenABI: true}
	sourceFor := func(sites int) string {
		source := nestedIslandActiveSequenceSourceV4
		if sites == 5 {
			source = strings.Replace(source, "        return 0\n",
				"        value = Inner.held(core.island_new(1024))\n"+
					"        value = Inner.held(core.island_new(2048))\n        return 0\n", 1)
		}
		source = strings.Replace(source, "func main() -> Int", "func step() -> Int", 1)
		return strings.Replace(source, "func step() -> Int",
			"func main() -> Int\nuses alloc, islands, mem:\n    return step()\n\nfunc step() -> Int", 1)
	}
	build := func(source string) (
		*semantics.CheckedProgram,
		*memorypipeline.State,
		*lower.ProgramResult,
		string,
	) {
		t.Helper()
		file, err := frontend.ParseFile([]byte(source), "island.tetra")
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
		result, err := lower.LowerPlannedProgram(checked, state.Plan, options)
		if err != nil {
			t.Fatal(err)
		}
		return checked, state, result, file.Module
	}
	_, previousState, previous, _ := build(sourceFor(3))
	if err := previousState.ApplyLowering(previous.Program, previous.Evidence); err != nil {
		t.Fatal(err)
	}
	checked, state, full, moduleName := build(sourceFor(5))
	changedFunctions := map[string]bool{"step": true}
	incremental, err := lower.LowerPlannedProgramIncrementalFunctions(
		checked, state.Plan, options, previous,
		map[string]bool{moduleName: true}, changedFunctions,
	)
	if err != nil {
		t.Fatal(err)
	}
	if err := state.ApplyLowering(incremental.Program, incremental.Evidence); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(incremental.Program.Funcs, full.Program.Funcs) {
		t.Fatal("incremental finite-chain IR differs from a fresh canonical rebuild")
	}
	find := func(program *ir.IRProgram, name string) (ir.IRFunc, int) {
		t.Helper()
		for index, fn := range program.Funcs {
			if fn.Name == name {
				return fn, index
			}
		}
		t.Fatalf("missing %s function", name)
		return ir.IRFunc{}, -1
	}
	oldStep, _ := find(previous.Program, "step")
	newStep, stepIndex := find(incremental.Program, "step")
	oldMain, _ := find(previous.Program, "main")
	newMain, _ := find(incremental.Program, "main")
	oldBirths, newBirths := 0, 0
	for _, instr := range oldStep.Instrs {
		if instr.Kind == ir.IRIslandNew {
			oldBirths++
		}
	}
	for _, instr := range newStep.Instrs {
		if instr.Kind == ir.IRIslandNew {
			newBirths++
		}
	}
	if oldBirths != 4 || newBirths != 6 || reflect.DeepEqual(oldStep, newStep) ||
		!reflect.DeepEqual(oldMain, newMain) {
		t.Fatalf("incremental rebuild/reuse: old births=%d new births=%d, unchanged main=%v",
			oldBirths, newBirths, reflect.DeepEqual(oldMain, newMain))
	}
	sequence, err := newIslandCallLifetimesV2(state.Plan, incremental.Program).
		nestedIslandActiveSequenceV4(newStep)
	if err != nil || len(sequence.sites) != 5 {
		t.Fatalf("incrementally rebuilt function lost five checked transitions: %d, %v",
			len(sequence.sites), err)
	}
	previousCache := BuildAllocationSummaryCache(previous.Program, nil, nil)
	cache := BuildAllocationSummaryCache(incremental.Program, previousCache, changedFunctions)
	fullCache := BuildAllocationSummaryCache(incremental.Program, nil, nil)
	for _, name := range []string{"step", "main"} {
		got, gotOK := cache.stack[name]
		want, wantOK := fullCache.stack[name]
		if !gotOK || gotOK != wantOK || !stackCallSummaryEqual(got, want) {
			t.Fatalf("incremental summary %s differs from full rebuild: %v/%v vs %v/%v",
				name, got, gotOK, want, wantOK)
		}
	}
	if err := ValidateAllocationLoweringWithSummaryCache(
		state.Plan,
		incremental.Program,
		cache,
	); err != nil {
		t.Fatalf("genuine incrementally rebuilt V4 program refused: %v", err)
	}
	bad := cloneNestedIslandActiveChainProgramV3(incremental.Program, stepIndex)
	bad.Funcs[stepIndex].Instrs[sequence.sites[4].store].ReleaseProducePlan = ir.IRReleasePlanRefV1{}
	if err := lower.VerifyProgram(bad); err != nil {
		t.Fatalf("bad summary fixture is not structural IR: %v", err)
	}
	if err := ValidateAllocationLoweringWithSummaryCache(state.Plan, bad, cache); err == nil {
		t.Fatal("cached stack summaries masked a deleted final V4 transition")
	}
}

func TestNestedIslandActiveSequenceV4RedigestedPlanSource(t *testing.T) {
	plan, program, index := nestedIslandActiveSequenceFixtureV4(t, 3, false)
	sequence, err := newIslandCallLifetimesV2(
		plan,
		program,
	).nestedIslandActiveSequenceV4(program.Funcs[index])
	if err != nil {
		t.Fatal(err)
	}
	for _, position := range []int{0, 1, 2} {
		t.Run([]string{"first", "middle", "last"}[position], func(t *testing.T) {
			bad := allocplan.ClonePlan(plan)
			function := &bad.Functions[0]
			source := sequence.sites[position].actionSource
			for releaseIndex, release := range function.Releases {
				if release.ActionSource != source {
					continue
				}
				release.ActionSource = "aggregate.tetra:99:9"
				changed, err := allocplan.FinalizeReleasePlanV1(release)
				if err != nil {
					t.Fatal(err)
				}
				function.Releases[releaseIndex] = changed
			}
			if err := ValidateAllocationPlan(bad); err != nil {
				t.Fatalf("re-digested plan failed independent plan validation: %v", err)
			}
			if err := ValidateAllocationLowering(bad, program); err == nil {
				t.Fatal("source-substituted but re-digested chain was admitted")
			}
		})
	}
}

func TestNestedIslandActiveSequenceV4PlannedOnlyCannotAdmitPhysicalChain(t *testing.T) {
	plan, program, _ := nestedIslandActiveSequenceViewFixtureV4(t, 3, false)
	pending := allocplan.ClonePlan(plan)
	for function := range pending.Functions {
		for index := range pending.Functions[function].Allocations {
			allocation := &pending.Functions[function].Allocations[index]
			allocation.ActualLoweringStorage = allocplan.StorageUnknownConservative
			allocation.LoweringStatus = "pending"
		}
	}
	if !allocationPlanIsPlannedOnly(pending) {
		t.Fatal("fixture is not planned-only")
	}
	if err := ValidateAllocationPlan(pending); err != nil {
		t.Fatalf("genuine plan shape cannot exercise planned-only final gate: %v", err)
	}
	if err := ValidateAllocationLowering(pending, program); err == nil ||
		!strings.Contains(err.Error(), "finite Island sequence requires finalized plan") {
		t.Fatalf("planned-only state admitted physical finite chain: %v", err)
	}
}

func TestNestedIslandActiveSequenceV4ProtectedAddressAndCFG(t *testing.T) {
	plan, program, index := nestedIslandActiveSequenceFixtureV4(t, 3, false)
	sequence, err := newIslandCallLifetimesV2(
		plan,
		program,
	).nestedIslandActiveSequenceV4(program.Funcs[index])
	if err != nil {
		t.Fatal(err)
	}
	t.Run("prebirth-final-scratch-address", func(t *testing.T) {
		bad := cloneNestedIslandActiveChainProgramV3(program, index)
		fn := &bad.Funcs[index]
		addressLocal := fn.LocalSlots
		fn.LocalSlots++
		fn.Instrs = append([]ir.IRInstr{
			{Kind: ir.IRLocalAddr, Local: sequence.sites[2].scratchLocal},
			{Kind: ir.IRStoreLocal, Local: addressLocal},
		}, fn.Instrs...)
		if err := lower.VerifyProgram(bad); err != nil {
			t.Fatalf("structural IR: %v", err)
		}
		if err := ValidateAllocationLowering(plan, bad); err == nil ||
			!strings.Contains(err.Error(), "protected chain address") {
			t.Fatalf("prebirth protected-address mutation escaped independent final proof: %v", err)
		}
	})
	for _, test := range []struct {
		name     string
		from, to int
	}{
		{"first-side-entry", sequence.oldBirth - 4, sequence.sites[0].store - 2},
		{"middle-backedge", sequence.sites[1].store + 10, sequence.sites[0].store - 2},
		{"last-backedge", sequence.sites[2].store + 10, sequence.sites[1].store - 2},
	} {
		t.Run(test.name, func(t *testing.T) {
			bad := program.Funcs[index]
			bad.Instrs = append([]ir.IRInstr(nil), bad.Instrs...)
			bad.Instrs[test.from] = ir.IRInstr{Kind: ir.IRJmp,
				Label: bad.Instrs[test.to].Label}
			if nestedIslandActiveSequenceCFGV4(bad, sequence) {
				t.Fatal("independent final CFG accepted bypass or backedge")
			}
		})
	}
}

func TestNestedIslandActiveSequenceV4OneReturnCleanup(t *testing.T) {
	source := strings.Replace(nestedIslandActiveSequenceSourceV4,
		"        return 0\n", "        if flag:\n            return 1\n        return 0\n", 1)
	source = strings.Replace(source, "func main() -> Int", "func step(flag: Bool) -> Int", 1)
	source += "func main() -> Int\nuses alloc, islands, mem:\n    return step(true)\n"
	plan, program := islandCallLifetimeProgramV2(t, source)
	index := -1
	for at, function := range program.Funcs {
		if function.Name == "step" {
			index = at
		}
	}
	if index < 0 {
		t.Fatal("missing checked step")
	}
	if err := ValidateAllocationLowering(plan, program); err != nil {
		t.Fatalf("genuine two-return source: %v", err)
	}
	sequence, err := newIslandCallLifetimesV2(
		plan,
		program,
	).nestedIslandActiveSequenceV4(program.Funcs[index])
	if err != nil {
		t.Fatal(err)
	}
	cleanup := -1
	for at, instr := range program.Funcs[index].Instrs {
		if instr.Kind == ir.IRIslandFree &&
			instr.ReleasePlan.BindingID == sequence.sites[len(sequence.sites)-1].targetBinding {
			cleanup = at
			break
		}
	}
	if cleanup < 0 {
		t.Fatal("missing first terminal cleanup")
	}
	bad := cloneNestedIslandActiveChainProgramV3(program, index)
	fn := &bad.Funcs[index]
	local := fn.LocalSlots
	fn.LocalSlots++
	fn.Instrs[cleanup] = ir.IRInstr{Kind: ir.IRStoreLocal, Local: local}
	if err := lower.VerifyProgram(bad); err != nil {
		t.Fatalf("structural IR: %v", err)
	}
	if err := ValidateAllocationLowering(plan, bad); err == nil ||
		!strings.Contains(err.Error(), "unproved finite Island final-owner use") {
		t.Fatalf("one-return cleanup omission escaped final proof: %v", err)
	}
}

func nestedIslandActiveSequenceViewFixtureV4(
	t *testing.T,
	sites int,
	heldFirst bool,
) (*allocplan.Plan, *ir.IRProgram, int) {
	t.Helper()
	source := strings.Replace(nestedIslandActiveSequenceSourceV4,
		"        return 0\n", `        if let inner = value:
            match inner:
            case Inner.held(owner):
                var bytes: []u8 = core.island_make_u8(owner, 192)
                bytes[7] = 7
                return bytes[7]
            case Inner.empty:
                return 1
        return 2
`, 1)
	if sites == 6 {
		source = strings.Replace(source,
			"        if let inner = value:\n",
			"        value = Inner.held(core.island_new(768))\n"+
				"        value = Inner.held(core.island_new(1024))\n"+
				"        value = Inner.held(core.island_new(1536))\n"+
				"        if let inner = value:\n", 1)
	}
	if heldFirst {
		source = strings.Replace(source,
			"    case empty\n    case held(island)",
			"    case held(island)\n    case empty", 1)
	}
	plan, program := islandCallLifetimeProgramV2(t, source)
	for index, function := range program.Funcs {
		if function.Name == "main" {
			return plan, program, index
		}
	}
	t.Fatal("missing checked view function")
	return nil, nil, -1
}

func TestNestedIslandActiveSequenceV4CurrentOwnerView(t *testing.T) {
	for _, test := range []struct {
		name      string
		heldFirst bool
	}{
		{"three-held-last", false}, {"three-held-first", true},
		{"six-held-last", false}, {"six-held-first", true},
	} {
		t.Run(test.name, func(t *testing.T) {
			sites := 3
			if strings.HasPrefix(test.name, "six") {
				sites = 6
			}
			plan, program, index := nestedIslandActiveSequenceViewFixtureV4(t, sites, test.heldFirst)
			if err := ValidateAllocationLowering(plan, program); err != nil {
				t.Fatalf("current owner view after finite chain: %v", err)
			}
			summary := cloneNestedIslandActiveChainProgramV3(program, index)
			if err := ValidateAllocationLoweringWithSummaryProgram(plan, program, summary); err != nil {
				t.Fatalf("valid but independent finite-chain summary: %v", err)
			}
		})
	}
}

func TestNestedIslandActiveSequenceV4UnusedGuardedOwner(t *testing.T) {
	source := strings.Replace(nestedIslandActiveSequenceSourceV4,
		"        return 0\n", `        if let inner = value:
            match inner:
            case Inner.held(owner):
                return 7
            case Inner.empty:
                return 1
        return 2
`, 1)
	plan, program := islandCallLifetimeProgramV2(t, source)
	if err := ValidateAllocationLowering(plan, program); err != nil {
		t.Fatalf("guarded final owner without a view was refused: %v", err)
	}
}

func TestNestedIslandActiveSequenceV4CurrentOwnerBorrowMutations(t *testing.T) {
	plan, program, functionIndex := nestedIslandActiveSequenceViewFixtureV4(t, 3, false)
	sequence, err := newIslandCallLifetimesV2(
		plan,
		program,
	).nestedIslandActiveSequenceV4(program.Funcs[functionIndex])
	if err != nil {
		t.Fatal(err)
	}
	if len(sequence.borrowCopies) != 5 || len(sequence.viewMakes) != 1 {
		t.Fatalf("missing checked borrow lineage: %+v", sequence)
	}
	view := sequence.viewMakes[0]
	for _, test := range []struct {
		name   string
		change func(*ir.IRFunc)
	}{
		{"arbitrary-root-alias", func(fn *ir.IRFunc) {
			at := sequence.sites[len(sequence.sites)-1].store + 11
			local := fn.LocalSlots
			fn.LocalSlots++
			fn.Instrs = append(fn.Instrs[:at], append([]ir.IRInstr{
				{Kind: ir.IRLoadLocal, Local: sequence.rootLocal},
				{Kind: ir.IRStoreLocal, Local: local},
			}, fn.Instrs[at:]...)...)
		}},
		{"wrong-optional-guard", func(fn *ir.IRFunc) {
			fn.Instrs[sequence.borrowCopies[0].index+2].Local = sequence.rootLocal
		}},
		{"wrong-enum-case", func(fn *ir.IRFunc) {
			fn.Instrs[sequence.borrowCopies[2].index+3].Imm = 1 - sequence.heldOrdinal
		}},
		{"stale-scratch-view-owner", func(fn *ir.IRFunc) {
			fn.Instrs[view-2].Local = sequence.sites[len(sequence.sites)-1].scratchLocal
		}},
		{"view-owner-compare-substitution", func(fn *ir.IRFunc) {
			for at := sequence.borrowCopies[4].index + 1; at < len(fn.Instrs); at++ {
				if fn.Instrs[at].Kind == ir.IRLoadLocal &&
					fn.Instrs[at].Local == sequence.borrowCopies[4].target {
					fn.Instrs[at].Local = sequence.borrowCopies[3].target
					return
				}
			}
		}},
	} {
		t.Run(test.name, func(t *testing.T) {
			bad := cloneNestedIslandActiveChainProgramV3(program, functionIndex)
			test.change(&bad.Funcs[functionIndex])
			if err := lower.VerifyProgram(bad); err != nil {
				t.Fatalf("structural IR: %v", err)
			}
			if err := ValidateAllocationLowering(plan, bad); err == nil {
				t.Fatal("public final validation accepted unproved final borrow")
			}
		})
	}
	t.Run("summary-borrow-local-substitution", func(t *testing.T) {
		summary := cloneNestedIslandActiveChainProgramV3(program, functionIndex)
		fn := &summary.Funcs[functionIndex]
		copy := sequence.borrowCopies[3]
		local := fn.LocalSlots
		fn.LocalSlots++
		fn.Instrs[copy.index].Local = local
		fn.Instrs[copy.index+1].Local = local
		fn.Instrs[view+3].Local = local
		if err := lower.VerifyProgram(summary); err != nil {
			t.Fatalf("structural summary IR: %v", err)
		}
		if err := ValidateAllocationLoweringWithSummaryProgram(plan, program, summary); err == nil ||
			!strings.Contains(err.Error(), "finite Island summary differs") {
			t.Fatalf("valid but distinct physical borrow summary retained authority: %v", err)
		}
	})
}

func TestNestedIslandActiveSequenceV4BorrowedAddressMutation(t *testing.T) {
	plan, program, functionIndex := nestedIslandActiveSequenceViewFixtureV4(t, 3, false)
	sequence, err := newIslandCallLifetimesV2(
		plan,
		program,
	).nestedIslandActiveSequenceV4(program.Funcs[functionIndex])
	if err != nil {
		t.Fatal(err)
	}
	if len(sequence.viewMakes) != 1 {
		t.Fatal("missing checked final-owner view")
	}
	if len(sequence.borrowCopies) == 0 || sequence.borrowCopies[0].kind != 3 {
		t.Fatal("missing checked final-owner optional copy")
	}
	optional := sequence.borrowCopies[0]
	afterGuard := -1
	for _, guard := range sequence.borrowGuards {
		if guard.kind == 1 {
			afterGuard = guard.index + 1
			break
		}
	}
	if afterGuard <= sequence.borrowCopies[0].index ||
		afterGuard >= sequence.viewMakes[0] {
		t.Fatal("missing checked gap after optional guard and before owner view")
	}
	for _, test := range []struct {
		name     string
		borrowed int
		preCopy  bool
	}{
		{"cap-before-copy", optional.target, true},
		{"cap-after-copy", optional.target, false},
		{"tag-before-copy", optional.tagTarget, true},
		{"tag-after-copy", optional.tagTarget, false},
		{"present-before-copy", optional.presentTarget, true},
		{"present-after-copy", optional.presentTarget, false},
	} {
		t.Run(test.name, func(t *testing.T) {
			bad := cloneNestedIslandActiveChainProgramV3(program, functionIndex)
			fn := &bad.Funcs[functionIndex]
			at := afterGuard
			pointerLocal := fn.LocalSlots
			fn.LocalSlots += 2
			address := []ir.IRInstr{
				{Kind: ir.IRLocalAddr, Local: test.borrowed},
				{Kind: ir.IRStoreLocal, Local: pointerLocal},
			}
			write := []ir.IRInstr{
				{Kind: ir.IRCapMem},
				{Kind: ir.IRLoadLocal, Local: pointerLocal},
				{Kind: ir.IRConstI32, Imm: 0},
				{Kind: ir.IRMemWritePtr},
				{Kind: ir.IRStoreLocal, Local: pointerLocal + 1},
			}
			if test.preCopy {
				fn.Instrs = append(address, fn.Instrs...)
				at += len(address)
			}
			if test.preCopy {
				fn.Instrs = append(fn.Instrs[:at], append(write, fn.Instrs[at:]...)...)
			} else {
				injected := append(address, write...)
				fn.Instrs = append(fn.Instrs[:at], append(injected, fn.Instrs[at:]...)...)
			}
			if err := lower.VerifyProgram(bad); err != nil {
				t.Fatalf("balanced address mutation stopped by structural IR: %v", err)
			}
			if _, err := newIslandCallLifetimesV2(
				plan,
				bad,
			).nestedIslandActiveSequenceV4(bad.Funcs[functionIndex]); err == nil ||
				!strings.Contains(err.Error(), "protected finite Island borrow address") {
				t.Fatalf("V4 helper accepted address of a borrowed slot: %v", err)
			}
			if err := ValidateAllocationLowering(plan, bad); err == nil ||
				!strings.Contains(err.Error(), "protected finite Island borrow address") {
				t.Fatalf("public borrowed-address refusal was bypassed: %v", err)
			}
		})
	}
	t.Run("unrelated-local-address-stays-unsupported", func(t *testing.T) {
		bad := cloneNestedIslandActiveChainProgramV3(program, functionIndex)
		fn := &bad.Funcs[functionIndex]
		unrelated := fn.LocalSlots
		fn.LocalSlots += 2
		fn.Instrs = append([]ir.IRInstr{
			{Kind: ir.IRLocalAddr, Local: unrelated},
			{Kind: ir.IRStoreLocal, Local: unrelated + 1},
		}, fn.Instrs...)
		if err := lower.VerifyProgram(bad); err != nil {
			t.Fatalf("unrelated address is not structurally valid: %v", err)
		}
		if _, err := newIslandCallLifetimesV2(
			plan,
			bad,
		).nestedIslandActiveSequenceV4(bad.Funcs[functionIndex]); err != nil {
			t.Fatalf("V4 helper banned an unrelated address: %v", err)
		}
		if err := ValidateAllocationLowering(plan, bad); err == nil ||
			!strings.Contains(err.Error(), "unknown IR kind") {
			t.Fatalf("public unsupported-IRLocalAddr rule changed: %v", err)
		}
	})
	t.Run("view-owner-address-before-copy", func(t *testing.T) {
		ownerLocal := -1
		for _, copy := range sequence.borrowCopies {
			if copy.kind == 4 {
				ownerLocal = copy.target
				break
			}
		}
		if ownerLocal < 0 {
			t.Fatal("missing checked view-owner copy")
		}
		bad := cloneNestedIslandActiveChainProgramV3(program, functionIndex)
		fn := &bad.Funcs[functionIndex]
		pointerLocal := fn.LocalSlots
		fn.LocalSlots++
		fn.Instrs = append([]ir.IRInstr{
			{Kind: ir.IRLocalAddr, Local: ownerLocal},
			{Kind: ir.IRStoreLocal, Local: pointerLocal},
		}, fn.Instrs...)
		if err := lower.VerifyProgram(bad); err != nil {
			t.Fatalf("view-owner address is not structurally valid: %v", err)
		}
		if _, err := newIslandCallLifetimesV2(
			plan,
			bad,
		).nestedIslandActiveSequenceV4(bad.Funcs[functionIndex]); err == nil ||
			!strings.Contains(err.Error(), "protected finite Island borrow address") {
			t.Fatalf("view-owner address bypassed V4 helper: %v", err)
		}
	})
	t.Run("unused-owner-address-before-copy", func(t *testing.T) {
		source := strings.Replace(nestedIslandActiveSequenceSourceV4,
			"        return 0\n", `        if let inner = value:
            match inner:
            case Inner.held(owner):
                return 7
            case Inner.empty:
                return 1
        return 2
`, 1)
		unusedPlan, unusedProgram := islandCallLifetimeProgramV2(t, source)
		unusedFunction := -1
		for index, function := range unusedProgram.Funcs {
			if function.Name == "main" {
				unusedFunction = index
				break
			}
		}
		if unusedFunction < 0 {
			t.Fatal("missing checked unused-owner function")
		}
		unusedSequence, err := newIslandCallLifetimesV2(
			unusedPlan,
			unusedProgram,
		).nestedIslandActiveSequenceV4(unusedProgram.Funcs[unusedFunction])
		if err != nil {
			t.Fatal(err)
		}
		ownerLocal := -1
		for _, copy := range unusedSequence.borrowCopies {
			if copy.kind == 5 {
				ownerLocal = copy.target
				break
			}
		}
		if ownerLocal < 0 {
			t.Fatal("missing checked unused-owner copy")
		}
		bad := cloneNestedIslandActiveChainProgramV3(unusedProgram, unusedFunction)
		fn := &bad.Funcs[unusedFunction]
		pointerLocal := fn.LocalSlots
		fn.LocalSlots++
		fn.Instrs = append([]ir.IRInstr{
			{Kind: ir.IRLocalAddr, Local: ownerLocal},
			{Kind: ir.IRStoreLocal, Local: pointerLocal},
		}, fn.Instrs...)
		if err := lower.VerifyProgram(bad); err != nil {
			t.Fatalf("unused-owner address is not structurally valid: %v", err)
		}
		if _, err := newIslandCallLifetimesV2(
			unusedPlan,
			bad,
		).nestedIslandActiveSequenceV4(bad.Funcs[unusedFunction]); err == nil ||
			!strings.Contains(err.Error(), "protected finite Island borrow address") {
			t.Fatalf("unused-owner address bypassed V4 helper: %v", err)
		}
	})
}
