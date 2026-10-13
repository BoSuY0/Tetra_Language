package lower

import (
	"strings"
	"testing"

	"tetra_language/compiler/internal/ir"
	corerangeproof "tetra_language/compiler/internal/rangeproof"
)

const nestedIslandActiveOverwriteChainSourceV3 = `enum Inner:
    case empty
    case held(island)
func main() -> Int
uses alloc, islands, mem:
    unsafe:
        var value: Inner? = Inner.held(core.island_new(64))
        value = Inner.held(core.island_new(128))
        value = Inner.held(core.island_new(256))
        if let inner = value:
            return 1
        return 0
`

func TestNestedIslandDirectActiveOverwriteChainLoweringV3(t *testing.T) {
	for _, test := range []struct{ name, source string }{
		{"held-last", nestedIslandActiveOverwriteChainSourceV3},
		{"held-first", strings.Replace(nestedIslandActiveOverwriteChainSourceV3,
			"    case empty\n    case held(island)",
			"    case held(island)\n    case empty", 1)},
	} {
		t.Run(test.name, func(t *testing.T) {
			checked, state := aggregateDataflowCheckedStateV1(t, test.source, true)
			schedule := canonicalReleaseScheduleForTest(t, checked, state)
			result, err := lowerWithVerifiedPlan(
				checked, state.Plan, memoryRuntimeV2LowerOptions(), schedule,
			)
			if err != nil {
				t.Fatal(err)
			}
			if err := VerifyProgram(result.Program); err != nil {
				t.Fatal(err)
			}
			if err := state.ApplyLowering(result.Program, result.Evidence); err != nil {
				t.Fatal(err)
			}
		})
	}
}

func nestedIslandActiveChainRawFixtureV3(t *testing.T) (
	ir.IRFunc, *canonicalReleaseFunction, int, canonicalReleaseBinding,
) {
	t.Helper()
	checked, state := aggregateDataflowCheckedStateV1(
		t, nestedIslandActiveOverwriteChainSourceV3, true,
	)
	schedule := canonicalReleaseScheduleForTest(t, checked, state)
	for _, function := range checked.Funcs {
		if function.Name != "main" {
			continue
		}
		proof := schedule.function(function.Name)
		fn, err := lowerCheckedFuncWithOptions(function, checked.Types,
			checked.ReleaseDescriptors, checked.FuncSigs,
			checked.GlobalsByModule[function.Module], typedTaskStagedTarget{},
			nil, nil, nil, nil, memoryRuntimeV2LowerOptions(), proof,
			allocationPlanByFunction(state.Plan)[function.Name],
			corerangeproof.CallBoundaryLenProof{}, corerangeproof.HelperSummaryProof{},
			corerangeproof.HelperOffsetProof{})
		if err != nil {
			t.Fatal(err)
		}
		if err := proof.validateIR(fn); err != nil {
			t.Fatal(err)
		}
		seen := 0
		for index, instr := range fn.Instrs {
			if instr.Kind != ir.IRDropOwned {
				continue
			}
			op, found := proof.operations[instr.ReleasePlan.ActionID]
			if !found || op.Note != "owned overwrite drops previous value after RHS evaluation" {
				continue
			}
			seen++
			if seen != 2 {
				continue
			}
			old := proof.bindings[instr.ReleasePlan.BindingID]
			if old.binding.ID == "" ||
				!proof.nestedIslandActiveOverwriteStoredChainV3(
					fn, index, old, proof.operations[strings.TrimSuffix(old.binding.BirthID, ":output:0")],
				) {
				t.Fatal("second checked physical generation missing")
			}
			return fn, proof, index, old
		}
		t.Fatalf("expected two overwrite drops, saw %d", seen)
	}
	t.Fatal("missing main")
	return ir.IRFunc{}, nil, -1, canonicalReleaseBinding{}
}

func TestNestedIslandActiveOverwriteChainPhysicalMutationsV3(t *testing.T) {
	fn, proof, drop, old := nestedIslandActiveChainRawFixtureV3(t)
	if drop < 15 {
		t.Fatal("missing second site")
	}
	birth := proof.operations[strings.TrimSuffix(old.binding.BirthID, ":output:0")]
	mutations := []struct {
		name   string
		change func(*ir.IRFunc)
	}{
		{"prior-target-cap-local", func(v *ir.IRFunc) { v.Instrs[29].Local = old.local + 2 }},
		{"prior-target-tag-source", func(v *ir.IRFunc) { v.Instrs[30].Local = 15 }},
		{"prior-target-present-store", func(v *ir.IRFunc) { v.Instrs[33].Local = old.local + 2 }},
		{"second-staged-held-ordinal", func(v *ir.IRFunc) { v.Instrs[40].Imm = 0 }},
		{"second-staged-cap-local", func(v *ir.IRFunc) { v.Instrs[47].Local = 18 }},
		{
			"second-staged-birth-plan",
			func(v *ir.IRFunc) { v.Instrs[44].ReleasePlan.BindingID = old.binding.ID },
		},
		{"old-cap-extra-read", func(v *ir.IRFunc) { v.Instrs[43].Local = old.local }},
		{"old-cap-clobber", func(v *ir.IRFunc) { v.Instrs[42].Local = old.local }},
		{"second-transfer-source", func(v *ir.IRFunc) { v.Instrs[59].Local = 12 }},
		{"second-produce-target", func(v *ir.IRFunc) { v.Instrs[60].Local = 12 }},
		{"second-scratch-not-scrubbed", func(v *ir.IRFunc) { v.Instrs[66].Local = old.local }},
	}
	for _, mutation := range mutations {
		t.Run(mutation.name, func(t *testing.T) {
			changed := fn
			changed.Instrs = append([]ir.IRInstr(nil), fn.Instrs...)
			mutation.change(&changed)
			if proof.nestedIslandActiveOverwriteStoredChainV3(changed, drop, old, birth) {
				t.Fatal("changed chain passed exact physical proof")
			}
			if err := proof.validateIR(changed); err == nil {
				t.Fatal("changed chain passed final lower validation")
			}
		})
	}
}

func TestNestedIslandActiveOverwriteChainPrebirthScratchAddressV3(t *testing.T) {
	checked, state := aggregateDataflowCheckedStateV1(
		t, nestedIslandActiveOverwriteChainSourceV3, true,
	)
	schedule := canonicalReleaseScheduleForTest(t, checked, state)
	result, err := lowerWithVerifiedPlan(
		checked, state.Plan, memoryRuntimeV2LowerOptions(), schedule,
	)
	if err != nil {
		t.Fatal(err)
	}
	index := -1
	for at, candidate := range result.Program.Funcs {
		if candidate.Name == "main" {
			index = at
		}
	}
	if index < 0 {
		t.Fatal("missing checked main")
	}
	fn := result.Program.Funcs[index]
	proof := schedule.function("main")
	secondDrop := -1
	for at, instr := range fn.Instrs {
		if instr.Kind != ir.IRDropOwned {
			continue
		}
		op, found := proof.operations[instr.ReleasePlan.ActionID]
		if found && op.Note == "owned overwrite drops previous value after RHS evaluation" {
			secondDrop = at
		}
	}
	if secondDrop < 0 {
		t.Fatal("missing second overwrite drop")
	}
	old := proof.bindings[fn.Instrs[secondDrop].ReleasePlan.BindingID]
	birth := proof.operations[strings.TrimSuffix(old.binding.BirthID, ":output:0")]
	secondScratch := proof.bindings[fn.Instrs[secondDrop+3].ReleaseTransferPlan.BindingID].local
	if secondScratch < 1 {
		t.Fatal("missing second scratch capability")
	}
	secondBirth := -1
	for at, instr := range fn.Instrs[:secondDrop] {
		if instr.Kind == ir.IRIslandNew &&
			instr.ReleasePlan.BindingID == fn.Instrs[secondDrop+3].ReleaseTransferPlan.BindingID {
			secondBirth = at
		}
	}
	if secondBirth < 4 {
		t.Fatal("missing second staged birth")
	}
	mutated := fn
	mutated.LocalSlots += 2
	mutated.Instrs = append([]ir.IRInstr{
		{Kind: ir.IRLocalAddr, Local: secondScratch},
		{Kind: ir.IRStoreLocal, Local: fn.LocalSlots},
	}, fn.Instrs...)
	insertAt := secondBirth - 4 + 2
	write := []ir.IRInstr{
		{Kind: ir.IRCapMem},
		{Kind: ir.IRLoadLocal, Local: fn.LocalSlots},
		{Kind: ir.IRConstI32, Imm: 0},
		{Kind: ir.IRMemWritePtr},
		{Kind: ir.IRStoreLocal, Local: fn.LocalSlots + 1},
	}
	mutated.Instrs = append(append([]ir.IRInstr(nil), mutated.Instrs[:insertAt]...),
		append(write, mutated.Instrs[insertAt:]...)...)
	secondDrop += 2 + len(write)
	if err := VerifyFunc(mutated); err != nil {
		t.Fatalf("ordinary prebirth address mutation is not structural IR: %v", err)
	}
	physical := proof.nestedIslandActiveOverwriteStoredChainV3(mutated, secondDrop, old, birth)
	lowerErr := proof.validateIR(mutated)
	result.Program.Funcs[index] = mutated
	applyErr := state.ApplyLowering(result.Program, result.Evidence)
	t.Logf(
		"prebirth scratch alias: physical=%t lower=%v ApplyLowering=%v",
		physical,
		lowerErr,
		applyErr,
	)
	if physical {
		t.Fatal("prebirth address and indirect write passed chain physical proof")
	}
	if lowerErr == nil {
		t.Fatal("prebirth address and indirect write passed lower release validation")
	}
	// ApplyLowering stages the result of a trusted canonical lower call. It
	// does not independently re-run this lower-only physical predicate on an
	// externally changed IRProgram; final allocation validation is separate.
}
