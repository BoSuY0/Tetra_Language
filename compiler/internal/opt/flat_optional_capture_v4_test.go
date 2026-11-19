package opt_test

import (
	"testing"

	"tetra_language/compiler/internal/frontend"
	"tetra_language/compiler/internal/ir"
	"tetra_language/compiler/internal/lower"
	"tetra_language/compiler/internal/memoryfacts/fromoptimizer"
	"tetra_language/compiler/internal/memorypipeline"
	"tetra_language/compiler/internal/module"
	"tetra_language/compiler/internal/opt"
	"tetra_language/compiler/internal/semantics"
	"tetra_language/compiler/internal/validation"
)

func TestFlatOptionalCaptureFinalIRV4(t *testing.T) {
	const source = `func fill() -> []u8 uses alloc, mem:
    return core.make_u8(1048576)
func main() -> Int uses alloc, mem:
    var xs: []([]u8?) = core.collection_new<[]u8?>(2)
    let some: []u8? = fill()
    xs[0] = some
    let empty: []u8? = none
    xs[1] = empty
    return xs.len - 2
`
	file, err := frontend.ParseFile([]byte(source), "optional.tetra")
	if err != nil {
		t.Fatal(err)
	}
	checked, err := semantics.CheckWorldOpt(&module.World{
		EntryModule: file.Module, Files: []*frontend.FileAST{file},
		ByModule: map[string]*frontend.FileAST{file.Module: file},
	}, semantics.CheckOptions{
		RequireMain: true, CanonicalAggregateReleaseV1: true, ExplicitMemoryRuntimeV2: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	state, err := memorypipeline.Build(checked, memorypipeline.Options{Target: "linux-x64"})
	if err != nil {
		t.Fatal(err)
	}
	if !state.Plan.HasFlatOptionalCapturesV4() {
		t.Fatal("no flat V4 capture in the release plan")
	}
	result, err := lower.LowerPlannedProgram(checked, state.Plan, lower.Options{
		Target: "linux-x64", CanonicalReleaseLowering: true, PhysicalOwnerTokenABI: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := state.ApplyLowering(result.Program, result.Evidence); err != nil {
		t.Fatal(err)
	}
	if err := validation.ValidateAllocationLowering(state.Plan, result.Program); err != nil {
		t.Fatal(err)
	}
	branches := func() int {
		count := 0
		for _, fn := range result.Program.Funcs {
			if fn.Name != "main" {
				continue
			}
			for _, instr := range fn.Instrs {
				if instr.Kind == ir.IRJmpIfZero {
					count++
				}
			}
		}
		return count
	}
	if branches() != 2 {
		t.Fatal("expected both lowered tag branches before optimization")
	}
	snapshot, err := state.Snapshot()
	if err != nil {
		t.Fatal(err)
	}
	report, err := opt.NewManager().RunWithOptions(result.Program,
		opt.Options{MemoryFacts: snapshot, OmitDumps: true}, opt.RegisteredPasses()...)
	if err != nil {
		t.Fatal(err)
	}
	delta, err := fromoptimizer.Delta(report)
	if err != nil {
		t.Fatal(err)
	}
	if err := state.ApplyOptimization(delta); err != nil {
		t.Fatal(err)
	}
	if branches() != 0 {
		t.Fatal("expected the ordinary optimizer to fold both tag branches")
	}
	if err := state.CheckFlatOptionalCapturePlanV4(); err != nil {
		t.Fatal(err)
	}
	if err := validation.ValidateAllocationLowering(state.Plan, result.Program); err != nil {
		t.Fatal(err)
	}
	if _, err := validation.CheckBoundsProofsWithPLIR(result.Program, state.PLIR); err != nil {
		t.Fatal(err)
	}
}
