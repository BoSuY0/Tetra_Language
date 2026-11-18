package lower

import (
	"strings"
	"testing"

	"tetra_language/compiler/internal/frontend"
	"tetra_language/compiler/internal/ir"
	"tetra_language/compiler/internal/memorypipeline"
	"tetra_language/compiler/internal/module"
	"tetra_language/compiler/internal/plir"
	"tetra_language/compiler/internal/semantics"
)

const runtimeCallbackTransferLowerSourceV12 = `
struct Box:
    data: []u8

func consume_box(box: consume Box) -> Int:
    return box.data.len - 32

func invoke(callback: fn(consume Box) -> Int, box: consume Box) -> Int:
    return callback(box)

func main() -> Int uses alloc, mem:
    let box: Box = Box(data: core.make_u8(32))
    return invoke(consume_box, box)
`

func runtimeCallbackTransferLowerIRV12(
	t *testing.T,
) (*canonicalReleaseFunction, ir.IRFunc, *plir.RuntimeCallbackTransferProofV12) {
	t.Helper()
	file, err := frontend.ParseFile(
		[]byte(runtimeCallbackTransferLowerSourceV12),
		"runtime-callback-transfer-v12.tetra",
	)
	if err != nil {
		t.Fatal(err)
	}
	checked, err := semantics.CheckWorldOpt(&module.World{
		EntryModule: file.Module,
		Files:       []*frontend.FileAST{file},
		ByModule:    map[string]*frontend.FileAST{file.Module: file},
	}, semantics.CheckOptions{
		RequireMain:                 true,
		CanonicalAggregateReleaseV1: true,
		ExplicitMemoryRuntimeV2:     true,
	})
	if err != nil {
		t.Fatal(err)
	}
	state, err := memorypipeline.Build(
		checked,
		memorypipeline.Options{Target: "linux-x64"},
	)
	if err != nil {
		t.Fatal(err)
	}
	schedule, err := buildCanonicalReleaseProgram(checked, state.PLIR, state.Plan)
	if err != nil {
		t.Fatal(err)
	}
	result, err := lowerWithVerifiedPlan(checked, state.Plan, Options{
		Target:                   "linux-x64",
		CanonicalReleaseLowering: true,
		PhysicalOwnerTokenABI:    true,
	}, schedule)
	if err != nil {
		t.Fatal(err)
	}
	var proof *plir.RuntimeCallbackTransferProofV12
	for _, fn := range state.PLIR.Funcs {
		if fn.Name != "invoke" {
			continue
		}
		for _, op := range fn.Ops {
			if op.RuntimeCallbackTransferV12 != nil {
				proof = op.RuntimeCallbackTransferV12
			}
		}
	}
	if proof == nil {
		t.Fatal("invoke has no runtime callback transfer proof")
	}
	for _, fn := range result.Program.Funcs {
		if fn.Name == "invoke" {
			return schedule.functions[fn.Name], fn, proof
		}
	}
	t.Fatal("invoke was not lowered")
	return nil, ir.IRFunc{}, nil
}

func TestRuntimeCallbackTransferV12Lowering(t *testing.T) {
	schedule, fn, proof := runtimeCallbackTransferLowerIRV12(t)
	if schedule == nil {
		t.Fatal("invoke has no canonical release schedule")
	}
	if err := schedule.validateIR(fn); err != nil {
		t.Fatal(err)
	}
	for _, instruction := range fn.Instrs {
		if instruction.Kind != ir.IRCall || instruction.Name != "consume_box" {
			continue
		}
		if instruction.ReleaseConsumePlan.PlanID == "" ||
			instruction.ReleaseConsumePlan.BindingID != proof.BindingID ||
			instruction.ReleaseConsumePlan.BindingDigest != proof.BindingDigest ||
			instruction.ReleaseConsumePlan.DescriptorID != proof.LeafDescriptorID ||
			!instruction.HasConsumeOwnerToken || instruction.ConsumeOwnerTokenLocal < 0 {
			t.Fatalf("runtime callback call = %+v", instruction)
		}
		return
	}
	t.Fatal("invoke has no authenticated callback call")
}

func TestRuntimeCallbackTransferV12RejectsAmbiguousTargetSet(t *testing.T) {
	source := `
struct Box:
    data: []u8

func consume_box(box: consume Box) -> Int:
    return box.data.len

func consume_box_alt(box: consume Box) -> Int:
    return box.data.len

func invoke(callback: fn(consume Box) -> Int, box: consume Box) -> Int:
    return callback(box)

func main() -> Int uses alloc, mem:
    let first: Box = Box(data: core.make_u8(32))
    let left: Int = invoke(consume_box, first)
    let second: Box = Box(data: core.make_u8(32))
    return left + invoke(consume_box_alt, second) - 64
`
	file, err := frontend.ParseFile(
		[]byte(source),
		"runtime-callback-transfer-target-set-v12.tetra",
	)
	if err != nil {
		t.Fatal(err)
	}
	checked, err := semantics.CheckWorldOpt(&module.World{
		EntryModule: file.Module,
		Files:       []*frontend.FileAST{file},
		ByModule:    map[string]*frontend.FileAST{file.Module: file},
	}, semantics.CheckOptions{
		RequireMain:                 true,
		CanonicalAggregateReleaseV1: true,
		ExplicitMemoryRuntimeV2:     true,
	})
	if err != nil {
		t.Fatal(err)
	}
	state, err := memorypipeline.Build(
		checked,
		memorypipeline.Options{Target: "linux-x64"},
	)
	if err != nil {
		t.Fatal(err)
	}
	schedule, err := buildCanonicalReleaseProgram(checked, state.PLIR, state.Plan)
	if err != nil {
		t.Fatal(err)
	}
	_, err = lowerWithVerifiedPlan(checked, state.Plan, Options{
		Target:                   "linux-x64",
		CanonicalReleaseLowering: true,
		PhysicalOwnerTokenABI:    true,
	}, schedule)
	if err == nil || !strings.Contains(
		err.Error(),
		"requires one authenticated unowned target; target set has 2 entries",
	) {
		t.Fatalf("lowering error = %v, want exact target-set refusal", err)
	}
}
