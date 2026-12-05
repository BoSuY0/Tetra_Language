package compiler

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"

	"tetra_language/compiler/internal/allocplan"
	"tetra_language/compiler/internal/frontend"
	"tetra_language/compiler/internal/ir"
	"tetra_language/compiler/internal/lower"
	"tetra_language/compiler/internal/memoryfacts"
	"tetra_language/compiler/internal/memoryfacts/fromoptimizer"
	"tetra_language/compiler/internal/memorypipeline"
	"tetra_language/compiler/internal/module"
	optimizer "tetra_language/compiler/internal/opt"
	"tetra_language/compiler/internal/semantics"
)

const guardedViewOptimizerCheckedSourceV3 = `enum Inner:
    case empty
    case held(island, []u8)
enum Failure:
    case bad
func take(value: consume Inner?, fail: bool) -> Int throws Failure
uses alloc, islands, mem:
    unsafe:
        if let inner = value:
            match inner:
            case Inner.held(owner, heap):
                var first: []u8 = core.island_make_u8(owner, 1)
                var second: []u8 = core.island_make_u8(owner, 1)
                first[0] = 3
                second[0] = 4
                if fail:
                    throw Failure.bad
                return second[0]
            case Inner.empty:
                return 0
        return 0
func small() -> Int:
    return 2
func main() -> Int:
    return small() + 1
`

func checkedGuardedViewOptimizerFixtureV3(
	t *testing.T,
) (*memorypipeline.State, *lower.ProgramResult) {
	return checkedGuardedViewOptimizerFixtureWithPreviousV3(t, nil)
}

func checkedGuardedViewOptimizerFixtureWithPreviousV3(
	t *testing.T, previous *memorypipeline.State,
) (*memorypipeline.State, *lower.ProgramResult) {
	t.Helper()
	file, err := frontend.ParseFile(
		[]byte(guardedViewOptimizerCheckedSourceV3),
		"guarded-view-opt.tetra",
	)
	if err != nil {
		t.Fatal(err)
	}
	world := &module.World{
		EntryModule: file.Module,
		Files:       []*frontend.FileAST{file},
		ByModule:    map[string]*frontend.FileAST{file.Module: file},
	}
	checked, err := semantics.CheckWorldOpt(world, semantics.CheckOptions{
		RequireMain: true, CanonicalAggregateReleaseV1: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	options := memorypipeline.Options{Target: "linux-x64"}
	var state *memorypipeline.State
	if previous == nil {
		state, err = memorypipeline.Build(checked, options)
	} else {
		state, err = memorypipeline.BuildIncremental(checked, options, previous, map[string]bool{})
	}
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
	if len(result.Evidence.GuardedConsumeViewPhysicalV3) != 1 {
		t.Fatalf(
			"canonical V3 physical evidence rows = %d, want one",
			len(result.Evidence.GuardedConsumeViewPhysicalV3),
		)
	}
	if err := state.ApplyLowering(result.Program, result.Evidence); err != nil {
		t.Fatalf("checked V3 ApplyLowering: %v", err)
	}
	if ticket, err := state.GuardedConsumeViewOptimizerTicketV3(); err != nil || ticket == nil {
		t.Fatalf("genuine V3 optimizer ticket = %v, error = %v", ticket, err)
	}
	return state, result
}

func guardedViewFunctionWireV3(t *testing.T, program *ir.IRProgram, name string) []byte {
	t.Helper()
	for _, fn := range program.Funcs {
		if fn.Name != name {
			continue
		}
		wire, err := json.Marshal(fn)
		if err != nil {
			t.Fatal(err)
		}
		return wire
	}
	t.Fatalf("missing function %q", name)
	return nil
}

func TestGuardedConsumeViewV3GenuineSixPassPreservation(t *testing.T) {
	t.Parallel()
	state, result := checkedGuardedViewOptimizerFixtureV3(t)
	ticket, err := state.GuardedConsumeViewOptimizerTicketV3()
	if err != nil {
		t.Fatal(err)
	}
	protectedBefore := guardedViewFunctionWireV3(t, result.Program, "take")
	ordinaryBefore := guardedViewFunctionWireV3(t, result.Program, "main")
	snapshot, err := state.Snapshot()
	if err != nil {
		t.Fatal(err)
	}
	passes := optimizer.RegisteredPasses()
	report, err := optimizer.NewManager().RunWithOptions(result.Program, optimizer.Options{
		MemoryFacts: snapshot, OmitDumps: true, GuardedConsumeViewV3: ticket,
	}, passes...)
	if err != nil {
		t.Fatalf("genuine V3 six-pass optimization: %v", err)
	}
	if len(report.Passes) != 6 {
		t.Fatalf("ran %d optimizer passes, want six", len(report.Passes))
	}
	for _, pass := range report.Passes {
		if !pass.VerifiedInput || !pass.VerifiedOutput || !pass.VerifiedProofs {
			t.Fatalf("pass %s did not verify input, output, and proofs", pass.Name)
		}
	}
	var protectedCallerExcluded, ordinaryCallInlined bool
	for _, pass := range report.Passes {
		if pass.Name != "inline-small-pure" {
			continue
		}
		for _, decision := range pass.Decisions {
			if decision.Caller == "take" && decision.Reason == "guarded_consume_view_v3" {
				protectedCallerExcluded = true
			}
			if decision.Caller == "main" && decision.Callee == "small" &&
				decision.Action == "inlined" {
				ordinaryCallInlined = true
			}
		}
	}
	if !protectedCallerExcluded || !ordinaryCallInlined {
		t.Fatalf("inline policy: protected caller excluded=%t, ordinary call inlined=%t",
			protectedCallerExcluded, ordinaryCallInlined)
	}
	if !bytes.Equal(guardedViewFunctionWireV3(t, result.Program, "take"), protectedBefore) {
		t.Fatal("genuine protected function changed during six optimizer passes")
	}
	if bytes.Equal(guardedViewFunctionWireV3(t, result.Program, "main"), ordinaryBefore) {
		t.Fatal("ordinary main was not optimized in the mixed program")
	}
	delta, err := fromoptimizer.Delta(report)
	if err != nil {
		t.Fatal(err)
	}
	if err := state.ApplyOptimizationWithGuardedConsumeViewTicketV3(
		ticket,
		result.Program,
		delta,
	); err != nil {
		t.Fatalf("checked V3 optimizer commit: %v", err)
	}
	if state.Phase != memorypipeline.PhaseOptimized ||
		state.VerifyOptimizedGuardedConsumeViewProgramV3(result.Program) != nil {
		t.Fatal("committed V3 optimized program did not verify")
	}
	if err := ticket.VerifyProgram(result.Program); err == nil {
		t.Fatal("one-shot V3 optimizer ticket replayed after commit")
	}
}

func TestGuardedConsumeViewV3GenuineFacadeOptimization(t *testing.T) {
	t.Parallel()
	state, result := checkedGuardedViewOptimizerFixtureV3(t)
	protectedBefore := guardedViewFunctionWireV3(t, result.Program, "take")
	ordinaryBefore := guardedViewFunctionWireV3(t, result.Program, "main")
	if err := optimizeMemoryStateForBuild(
		state,
		result,
		BuildOptions{ReleaseOptimize: true},
	); err != nil {
		t.Fatalf("genuine V3 facade optimization: %v", err)
	}
	if state.Phase != memorypipeline.PhaseOptimized {
		t.Fatalf("optimized State phase = %s", state.Phase)
	}
	if !bytes.Equal(guardedViewFunctionWireV3(t, result.Program, "take"), protectedBefore) {
		t.Fatal("facade optimization changed protected function")
	}
	if bytes.Equal(guardedViewFunctionWireV3(t, result.Program, "main"), ordinaryBefore) {
		t.Fatal("facade optimization did not change ordinary main")
	}
	if err := optimizeMemoryStateForBuild(
		state,
		result,
		BuildOptions{ReleaseOptimize: true},
	); err != nil {
		t.Fatalf("repeated optimized facade verification: %v", err)
	}
	if err := state.VerifyOptimizedGuardedConsumeViewProgramV3(result.Program); err != nil {
		t.Fatalf("facade optimized program verification: %v", err)
	}
}

func TestGuardedConsumeViewV3GenuineSkipAndRepeat(t *testing.T) {
	t.Parallel()
	state, result := checkedGuardedViewOptimizerFixtureV3(t)
	protectedBefore := guardedViewFunctionWireV3(t, result.Program, "take")
	if err := state.SkipOptimization(); err == nil {
		t.Fatal("legacy skip accepted genuine V3 source")
	}
	if err := state.ApplyOptimization(
		memoryfacts.Delta{Stage: memoryfacts.StageOptimization},
	); err == nil {
		t.Fatal("legacy optimization accepted genuine V3 source")
	}
	if err := state.ApplyOptimizationWithGuardedConsumeViewTicketV3(nil, result.Program,
		memoryfacts.Delta{Stage: memoryfacts.StageOptimization}); err == nil {
		t.Fatal("checked optimization accepted a missing ticket")
	}
	if err := optimizeMemoryStateForBuild(state, result, BuildOptions{}); err != nil {
		t.Fatalf("genuine V3 checked skip: %v", err)
	}
	if state.Phase != memorypipeline.PhaseOptimized ||
		!bytes.Equal(guardedViewFunctionWireV3(t, result.Program, "take"), protectedBefore) {
		t.Fatal("checked skip changed phase incorrectly or mutated protected body")
	}
	if err := optimizeMemoryStateForBuild(state, result, BuildOptions{}); err != nil {
		t.Fatalf("repeated optimized V3 verification: %v", err)
	}
	if err := state.VerifyOptimizedGuardedConsumeViewProgramV3(result.Program); err != nil {
		t.Fatalf("committed skip verification: %v", err)
	}
}

func TestGuardedConsumeViewV3GenuineEntrySelectorMutation(t *testing.T) {
	t.Parallel()
	swapEntry := func(t *testing.T, program *ir.IRProgram) {
		t.Helper()
		for index := range program.Funcs {
			if program.Funcs[index].Name == "small" {
				if program.MainIndex == index && program.MainName == "small" {
					t.Fatal("fixture already selects the alternative entry")
				}
				program.MainIndex = index
				program.MainName = "small"
				return
			}
		}
		t.Fatal("missing alternative entry function")
	}
	for _, afterPass := range []bool{false, true} {
		name := "before-pass"
		if afterPass {
			name = "after-pass"
		}
		t.Run(name, func(t *testing.T) {
			state, result := checkedGuardedViewOptimizerFixtureV3(t)
			ticket, err := state.GuardedConsumeViewOptimizerTicketV3()
			if err != nil || ticket == nil {
				t.Fatalf("genuine V3 ticket = %v, error = %v", ticket, err)
			}
			pass := optimizer.RegisteredPasses()[0]
			ran := false
			pass.Run = func(ctx *optimizer.PassContext) error {
				ran = true
				if afterPass {
					swapEntry(t, ctx.Program)
				}
				return nil
			}
			if !afterPass {
				swapEntry(t, result.Program)
			}
			_, err = optimizer.NewManager().RunWithOptions(result.Program,
				optimizer.Options{GuardedConsumeViewV3: ticket, OmitDumps: true}, pass)
			if err == nil {
				t.Fatal("coherent entry-selector mutation survived optimizer ticket verification")
			}
			if ran != afterPass {
				t.Fatalf("optimizer pass ran=%t, want %t", ran, afterPass)
			}
			if state.Phase != memorypipeline.PhaseLowered {
				t.Fatalf("rejected selector change changed State phase to %s", state.Phase)
			}
		})
	}
}

func TestGuardedConsumeViewV3GenuinePassRejectsProtectedMutation(t *testing.T) {
	t.Parallel()
	state, result := checkedGuardedViewOptimizerFixtureV3(t)
	ticket, err := state.GuardedConsumeViewOptimizerTicketV3()
	if err != nil || ticket == nil {
		t.Fatalf("genuine V3 ticket = %v, error = %v", ticket, err)
	}
	pass := optimizer.RegisteredPasses()[0]
	pass.Run = func(ctx *optimizer.PassContext) error {
		for index := range ctx.Program.Funcs {
			if ctx.Program.Funcs[index].Name == "take" {
				ctx.Program.Funcs[index].LocalSlots++
				return nil
			}
		}
		t.Fatal("missing protected function")
		return nil
	}
	_, err = optimizer.NewManager().RunWithOptions(result.Program,
		optimizer.Options{GuardedConsumeViewV3: ticket, OmitDumps: true}, pass)
	if err == nil || !strings.Contains(err.Error(), "preservation") {
		t.Fatalf("protected function mutation crossed the pass boundary: %v", err)
	}
	if state.Phase != memorypipeline.PhaseLowered {
		t.Fatalf("rejected pass changed State phase to %s", state.Phase)
	}
}

func TestGuardedConsumeViewV3GenuineTicketRejectsMutations(t *testing.T) {
	t.Parallel()
	for _, test := range []struct {
		name   string
		change func(*memorypipeline.State, *lower.ProgramResult)
	}{
		{"checked-source", func(state *memorypipeline.State, _ *lower.ProgramResult) {
			for index := range state.PLIR.Funcs {
				if state.PLIR.Funcs[index].Name == "take" {
					state.PLIR.Funcs[index].GuardedViewPatternAliasesV3[0].OwnerDefinitionV3 = "forged"
					return
				}
			}
		}},
		{"plan", func(state *memorypipeline.State, _ *lower.ProgramResult) {
			state.Plan.GuardedConsumeViewCFGV3[0].Source.Function = "forged"
		}},
		{"graph-replacement", func(state *memorypipeline.State, _ *lower.ProgramResult) {
			state.Graph = state.Graph.Clone()
		}},
		{"graph-stage", func(state *memorypipeline.State, _ *lower.ProgramResult) {
			if err := state.Graph.AdvanceTo(memoryfacts.StageOptimization); err != nil {
				panic(err)
			}
		}},
		{"protected-ir", func(_ *memorypipeline.State, result *lower.ProgramResult) {
			for index := range result.Program.Funcs {
				if result.Program.Funcs[index].Name == "take" {
					result.Program.Funcs[index].LocalSlots++
					return
				}
			}
		}},
	} {
		t.Run(test.name, func(t *testing.T) {
			state, result := checkedGuardedViewOptimizerFixtureV3(t)
			ticket, err := state.GuardedConsumeViewOptimizerTicketV3()
			if err != nil {
				t.Fatal(err)
			}
			test.change(state, result)
			if err := ticket.VerifyProgram(result.Program); err == nil {
				t.Fatal("changed genuine V3 source or protected body retained its ticket")
			}
			if state.Phase != memorypipeline.PhaseLowered {
				t.Fatal("ticket refusal changed the lowering phase")
			}
		})
	}
	state, result := checkedGuardedViewOptimizerFixtureV3(t)
	state.Phase = memorypipeline.PhaseOptimized
	if err := state.VerifyOptimizedGuardedConsumeViewProgramV3(result.Program); err == nil {
		t.Fatal("forged optimized phase bypassed genuine checked commit")
	}
}

func TestGuardedConsumeViewV3IncrementalSourceRemintsTicket(t *testing.T) {
	t.Parallel()
	first, _ := checkedGuardedViewOptimizerFixtureV3(t)
	firstTicket, err := first.GuardedConsumeViewOptimizerTicketV3()
	if err != nil {
		t.Fatal(err)
	}
	second, result := checkedGuardedViewOptimizerFixtureWithPreviousV3(t, first)
	if second == first || second.Plan == first.Plan || second.Graph == first.Graph {
		t.Fatal("incremental checked source reused mutable V3 State authority")
	}
	secondTicket, err := second.GuardedConsumeViewOptimizerTicketV3()
	if err != nil || secondTicket == nil {
		t.Fatalf("incremental checked-source ticket = %v, error = %v", secondTicket, err)
	}
	if err := secondTicket.VerifyProgram(result.Program); err != nil {
		t.Fatalf("fresh incremental V3 ticket: %v", err)
	}
	if err := second.SkipOptimizationWithGuardedConsumeViewTicketV3(
		firstTicket,
		result.Program,
	); err == nil {
		t.Fatal("prior State ticket authorized incremental State")
	}
	if err := second.SkipOptimizationWithGuardedConsumeViewTicketV3(
		secondTicket,
		result.Program,
	); err != nil {
		t.Fatalf("fresh incremental V3 ticket commit: %v", err)
	}
	if err := second.VerifyOptimizedGuardedConsumeViewProgramV3(result.Program); err != nil {
		t.Fatalf("incremental V3 committed verification: %v", err)
	}
}

func TestGuardedConsumeViewV3UnsealedOptimizerRefuses(t *testing.T) {
	t.Parallel()
	for _, phase := range []memorypipeline.Phase{
		memorypipeline.PhaseLowered,
		memorypipeline.PhaseOptimized,
	} {
		for _, releaseOptimize := range []bool{false, true} {
			state := &memorypipeline.State{
				Phase: phase,
				Plan:  &allocplan.Plan{GuardedConsumeViewCFGV3: []allocplan.GuardedConsumeViewCFGV3{{}}},
			}
			result := &lower.ProgramResult{Program: &ir.IRProgram{}}
			err := optimizeMemoryStateForBuild(state, result,
				BuildOptions{ReleaseOptimize: releaseOptimize})
			if err == nil || !strings.Contains(err.Error(), "V3") {
				t.Fatalf("phase=%s optimize=%t: unsealed V3 source admitted: %v",
					phase, releaseOptimize, err)
			}
			if state.Phase != phase {
				t.Fatalf("phase=%s optimize=%t: refusal changed phase to %s",
					phase, releaseOptimize, state.Phase)
			}
		}
	}
}
