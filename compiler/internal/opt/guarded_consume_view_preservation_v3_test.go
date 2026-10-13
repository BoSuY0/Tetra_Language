package opt

import (
	"testing"

	"tetra_language/compiler/internal/frontend"
	"tetra_language/compiler/internal/ir"
	"tetra_language/compiler/internal/lower"
	"tetra_language/compiler/internal/memorypipeline"
	"tetra_language/compiler/internal/module"
	"tetra_language/compiler/internal/semantics"
)

const guardedViewInlineCheckedSourceV3 = `enum Inner:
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
func main() -> Int:
    return 0
`

func TestGuardedConsumeViewV3ZeroTicketCannotRunPass(t *testing.T) {
	program := &ir.IRProgram{}
	called := false
	pass := Pass{Run: func(*PassContext) error {
		called = true
		return nil
	}}
	zeroTicket := &memorypipeline.GuardedConsumeViewOptimizerTicketV3{}
	if _, err := NewManager().RunWithOptions(program,
		Options{GuardedConsumeViewV3: zeroTicket}, pass); err == nil {
		t.Fatal("zero ticket admitted an optimizer pass")
	}
	if called {
		t.Fatal("optimizer pass ran before ticket verification")
	}
	if _, err := NewManager().RunWithOptions(program,
		Options{GuardedConsumeViewV3: zeroTicket}); err == nil {
		t.Fatal("zero ticket admitted a no-pass optimizer run")
	}
}

func TestGuardedConsumeViewV3GenuineTicketExcludesProtectedInlineCallee(t *testing.T) {
	file, err := frontend.ParseFile(
		[]byte(guardedViewInlineCheckedSourceV3),
		"guarded-view-inline.tetra",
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
	ticket, err := state.GuardedConsumeViewOptimizerTicketV3()
	if err != nil || ticket == nil {
		t.Fatalf("genuine checked-source ticket = %v, error = %v", ticket, err)
	}
	// This test changes only unprotected main after canonical lowering. It
	// isolates the inliner's callee policy; the changed program has no output
	// authority and is not used as an optimizer admission fixture.
	var caller *ir.IRFunc
	var callee ir.IRFunc
	for index := range result.Program.Funcs {
		fn := &result.Program.Funcs[index]
		switch fn.Name {
		case "take":
			callee = *fn
		case "main":
			caller = fn
		}
	}
	if caller == nil || callee.Name == "" {
		t.Fatal("canonical protected callee or ordinary caller is missing")
	}
	caller.Instrs = []ir.IRInstr{
		{Kind: ir.IRCall, Name: callee.Name, ArgSlots: callee.ParamSlots, RetSlots: callee.ReturnSlots},
		{Kind: ir.IRReturn},
	}
	if err := ticket.VerifyProgram(result.Program); err != nil {
		t.Fatalf("unprotected caller mutation changed protected source: %v", err)
	}
	pass := InlineSmallPurePass()
	ctx := &PassContext{Program: result.Program, guardedConsumeViewV3: ticket}
	if err := pass.Run(ctx); err != nil {
		t.Fatal(err)
	}
	var excluded bool
	for _, decision := range pass.Decisions() {
		if decision.Action == "not_inlined" && decision.Caller == "main" &&
			decision.Callee == "take" && decision.Reason == "guarded_consume_view_v3" {
			excluded = true
		}
	}
	if !excluded || len(caller.Instrs) != 2 || caller.Instrs[0].Kind != ir.IRCall {
		t.Fatal("protected V3 callee was not excluded from inline candidate selection")
	}
	if err := ticket.VerifyProgram(result.Program); err != nil {
		t.Fatalf("protected callee changed after inline pass: %v", err)
	}
}
