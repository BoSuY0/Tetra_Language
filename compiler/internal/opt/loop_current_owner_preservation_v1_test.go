package opt

import (
	"strings"
	"testing"

	"tetra_language/compiler/internal/frontend"
	"tetra_language/compiler/internal/ir"
	"tetra_language/compiler/internal/lower"
	"tetra_language/compiler/internal/memorypipeline"
	"tetra_language/compiler/internal/module"
	"tetra_language/compiler/internal/semantics"
)

const loopCurrentOwnerOptimizerCheckedSourceV1 = `enum Inner:
    case empty
    case held(island)
func step(limit: Int) -> Int
uses alloc, islands, mem:
    unsafe:
        var value: Inner? = Inner.held(core.island_new(64))
        var index: Int = 0
        while index < limit:
            value = Inner.held(core.island_new(128))
            index = index + 1
        return index
func main() -> Int
uses alloc, islands, mem:
    return step(0)
`

func loopCurrentOwnerGenuineOptimizerV1(t *testing.T) (
	*memorypipeline.State, *lower.ProgramResult, *memorypipeline.LoopCurrentOwnerOptimizerTicketV1,
) {
	t.Helper()
	file, err := frontend.ParseFile([]byte(loopCurrentOwnerOptimizerCheckedSourceV1),
		"loop-current-owner-opt.tetra")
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
	if result == nil || result.Program == nil ||
		len(result.Evidence.LoopCurrentOwnerPhysicalV1) != 1 {
		t.Fatal("normal checked-source lower did not produce one physical loop row")
	}
	if err := state.ApplyLoopCurrentOwnerCandidateLoweringV1(
		result.Program, result.Evidence,
	); err != nil {
		t.Fatal(err)
	}
	ticket, err := state.LoopCurrentOwnerOptimizerTicketV1()
	if err != nil || ticket == nil {
		t.Fatalf("genuine loop optimizer ticket = %v, error = %v", ticket, err)
	}
	if err := ticket.VerifyProgram(result.Program); err != nil {
		t.Fatal(err)
	}
	return state, result, ticket
}

func TestLoopCurrentOwnerV1ZeroTicketStopsEveryPass(t *testing.T) {
	program := &ir.IRProgram{}
	called := false
	pass := Pass{Run: func(*PassContext) error {
		called = true
		return nil
	}}
	zero := &memorypipeline.LoopCurrentOwnerOptimizerTicketV1{}
	if _, err := NewManager().RunWithOptions(program,
		Options{LoopCurrentOwnerV1: zero}, pass); err == nil {
		t.Fatal("zero loop ticket admitted an optimizer pass")
	}
	if called {
		t.Fatal("optimizer pass ran before loop ticket verification")
	}
	if _, err := NewManager().RunWithOptions(program,
		Options{LoopCurrentOwnerV1: zero}); err == nil {
		t.Fatal("zero loop ticket admitted a no-pass optimizer run")
	}
}

func TestLoopCurrentOwnerV1GenuineTicketRetainsEveryPass(t *testing.T) {
	state, result, ticket := loopCurrentOwnerGenuineOptimizerV1(t)
	passes := []Pass{
		InlineSmallPurePass(),
		LICMPureInvariantPass(),
		LoopCanonicalizationPass(),
		Mem2RegPass(),
		BasicScalarPass(),
		SCCPPass(),
	}
	report, err := NewManager().RunWithOptions(result.Program,
		Options{LoopCurrentOwnerV1: ticket}, passes...)
	if err != nil {
		t.Fatalf("six genuine-ticket passes: %v", err)
	}
	if len(report.Passes) != len(passes) {
		t.Fatalf("completed passes = %d, want %d", len(report.Passes), len(passes))
	}
	for index, row := range report.Passes {
		if row.Name != passes[index].Name || !row.VerifiedInput || !row.VerifiedOutput {
			t.Fatalf("pass %d did not verify the retained program: %+v", index, row)
		}
	}
	if err := ticket.VerifyProgram(result.Program); err != nil {
		t.Fatalf("six passes changed the protected loop body: %v", err)
	}
	if err := state.ApplyOptimizationWithLoopCurrentOwnerTicketV1(
		ticket, result.Program, report.MemoryDelta,
	); err != nil {
		t.Fatalf("one-shot six-pass candidate commit: %v", err)
	}
	if err := state.VerifyOptimizedLoopCurrentOwnerProgramV1(result.Program); err != nil {
		t.Fatalf("post-optimization physical retention: %v", err)
	}
	if err := ticket.VerifyProgram(result.Program); err == nil {
		t.Fatal("six-pass lowered ticket replayed after commit")
	}
}

func TestLoopCurrentOwnerV1GenuineTicketExcludesProtectedInlineCallee(t *testing.T) {
	_, result, ticket := loopCurrentOwnerGenuineOptimizerV1(t)
	var main *ir.IRFunc
	for index := range result.Program.Funcs {
		if result.Program.Funcs[index].Name == "main" {
			main = &result.Program.Funcs[index]
		}
	}
	if main == nil {
		t.Fatal("checked source has no ordinary main")
	}
	callCount := 0
	for _, instr := range main.Instrs {
		if instr.Kind == ir.IRCall && instr.Name == "step" {
			callCount++
		}
	}
	if callCount != 1 {
		t.Fatalf("ordinary main calls protected step %d times, want one", callCount)
	}
	pass := InlineSmallPurePass()
	ctx := &PassContext{Program: result.Program, loopCurrentOwnerV1: ticket}
	if err := pass.Run(ctx); err != nil {
		t.Fatal(err)
	}
	excluded := false
	for _, decision := range pass.Decisions() {
		if decision.Action == "not_inlined" && decision.Caller == "main" &&
			decision.Callee == "step" && decision.Reason == "loop_current_owner_v1" {
			excluded = true
		}
	}
	if !excluded {
		t.Fatalf("protected loop callee lacks exact inline exclusion: %+v", pass.Decisions())
	}
	callCount = 0
	for _, instr := range main.Instrs {
		if instr.Kind == ir.IRCall && instr.Name == "step" {
			callCount++
		}
	}
	if callCount != 1 {
		t.Fatal("protected loop callee was inlined into ordinary main")
	}
	if err := ticket.VerifyProgram(result.Program); err != nil {
		t.Fatal(err)
	}
}

func TestLoopCurrentOwnerV1TicketAllowsOrdinaryCallerOptimization(t *testing.T) {
	_, result, ticket := loopCurrentOwnerGenuineOptimizerV1(t)
	var main *ir.IRFunc
	for index := range result.Program.Funcs {
		if result.Program.Funcs[index].Name == "main" {
			main = &result.Program.Funcs[index]
		}
	}
	if main == nil {
		t.Fatal("checked source has no ordinary main")
	}
	// Only the unprotected caller changes in this pass-policy test. The result
	// is not a source-bound output candidate.
	main.Instrs = []ir.IRInstr{
		{Kind: ir.IRConstI32, Imm: 1},
		{Kind: ir.IRConstI32, Imm: 2},
		{Kind: ir.IRAddI32},
		{Kind: ir.IRReturn},
	}
	if err := ticket.VerifyProgram(result.Program); err != nil {
		t.Fatalf("ordinary caller change affected protected loop: %v", err)
	}
	if _, err := NewManager().RunWithOptions(result.Program,
		Options{LoopCurrentOwnerV1: ticket}, BasicScalarPass()); err != nil {
		t.Fatalf("ordinary caller under loop ticket: %v", err)
	}
	if len(main.Instrs) != 2 || main.Instrs[0].Kind != ir.IRConstI32 ||
		main.Instrs[0].Imm != 3 {
		t.Fatalf("unprotected caller was not eligible for scalar pass: %+v", main.Instrs)
	}
	if err := ticket.VerifyProgram(result.Program); err != nil {
		t.Fatalf("ordinary caller optimization changed the protected loop: %v", err)
	}
}

func TestLoopCurrentOwnerV1ManagerRejectsChangedProtectedBodyBeforePass(t *testing.T) {
	_, result, ticket := loopCurrentOwnerGenuineOptimizerV1(t)
	for index := range result.Program.Funcs {
		if result.Program.Funcs[index].Name == "step" {
			result.Program.Funcs[index].Instrs[0].Imm++
		}
	}
	called := false
	pass := Pass{Run: func(*PassContext) error { called = true; return nil }}
	if _, err := NewManager().RunWithOptions(result.Program,
		Options{LoopCurrentOwnerV1: ticket}, pass); err == nil ||
		!strings.Contains(err.Error(), "loop current owner optimizer input") {
		t.Fatalf("changed protected input error = %v", err)
	}
	if called {
		t.Fatal("optimizer pass ran after protected loop mutation")
	}
}

func TestLoopCurrentOwnerV1NoTicketKeepsOrdinaryScalarEligibility(t *testing.T) {
	program := &ir.IRProgram{Funcs: []ir.IRFunc{{
		Name: "main", ReturnSlots: 1,
		Instrs: []ir.IRInstr{
			{Kind: ir.IRConstI32, Imm: 1},
			{Kind: ir.IRConstI32, Imm: 2},
			{Kind: ir.IRAddI32},
			{Kind: ir.IRReturn},
		},
	}}, MainIndex: 0, MainName: "main"}
	if _, err := NewManager().RunWithOptions(program, Options{}, BasicScalarPass()); err != nil {
		t.Fatalf("ordinary no-ticket scalar pass: %v", err)
	}
	if len(program.Funcs[0].Instrs) != 2 || program.Funcs[0].Instrs[0].Kind != ir.IRConstI32 ||
		program.Funcs[0].Instrs[0].Imm != 3 {
		t.Fatalf("ordinary scalar body did not fold: %+v", program.Funcs[0].Instrs)
	}
}
