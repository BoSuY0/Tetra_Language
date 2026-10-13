package lower

import (
	"strings"
	"testing"

	"tetra_language/compiler/internal/ir"
	"tetra_language/compiler/internal/plir"
	corerangeproof "tetra_language/compiler/internal/rangeproof"
)

const nestedIslandActiveOverwriteSourceV2 = `enum Inner:
    case empty
    case held(island)
func main() -> Int
uses alloc, islands, mem:
    unsafe:
        var value: Inner? = Inner.held(core.island_new(64))
        value = Inner.held(core.island_new(128))
        if let inner = value:
            return 1
        return 0
`

func TestNestedIslandDirectActiveOverwriteLoweringV2(t *testing.T) {
	checked, state := aggregateDataflowCheckedStateV1(t, nestedIslandActiveOverwriteSourceV2, true)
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
}

func nestedIslandActiveEarlyExitGuardFixtureV2(t *testing.T) (
	ir.IRFunc, *canonicalReleaseFunction, int, canonicalReleaseBinding,
) {
	t.Helper()
	const source = `enum Inner:
    case empty
    case held(island)
func choose(early: bool) -> Int
uses alloc, islands, mem:
    unsafe:
        var value: Inner? = Inner.held(core.island_new(64))
        if early:
            return 7
        value = Inner.held(core.island_new(128))
        if let inner = value:
            return 0
        return 1
func main() -> Int
uses alloc, islands, mem:
    return choose(false)
`
	checked, state := aggregateDataflowCheckedStateV1(t, source, true)
	schedule := canonicalReleaseScheduleForTest(t, checked, state)
	for _, function := range checked.Funcs {
		if function.Name != "choose" {
			continue
		}
		proof := schedule.function(function.Name)
		fn, err := lowerCheckedFuncWithOptions(
			function, checked.Types, checked.ReleaseDescriptors,
			checked.FuncSigs, checked.GlobalsByModule[function.Module],
			typedTaskStagedTarget{}, nil, nil, nil, nil,
			memoryRuntimeV2LowerOptions(), proof,
			allocationPlanByFunction(state.Plan)[function.Name],
			corerangeproof.CallBoundaryLenProof{},
			corerangeproof.HelperSummaryProof{},
			corerangeproof.HelperOffsetProof{},
		)
		if err != nil {
			t.Fatal(err)
		}
		for index, instr := range fn.Instrs {
			if instr.Kind == ir.IRDropOwned &&
				strings.HasPrefix(instr.ReleasePlan.ActionID, "cleanup:") {
				binding := proof.bindings[instr.ReleasePlan.BindingID]
				if _, found, err := proof.nestedIslandActiveFutureDropV2(binding); err != nil || !found {
					t.Fatalf("missing checked future drop: found=%t err=%v", found, err)
				}
				return fn, proof, index, binding
			}
		}
		t.Fatal("missing old early cleanup")
	}
	t.Fatal("missing choose function")
	return ir.IRFunc{}, nil, -1, canonicalReleaseBinding{}
}

func TestNestedIslandActiveEarlyExitGuardProofV2(t *testing.T) {
	fn, proof, drop, old := nestedIslandActiveEarlyExitGuardFixtureV2(t)
	if !canonicalReleaseLeafGuardedAtV1(fn, drop, canonicalReleaseLeaf{guards: old.islandGuards}) ||
		!proof.nestedIslandActiveEarlyCleanupStoredV2(fn, drop, old) {
		t.Fatal("early old cleanup lacks exact physical guard and origin")
	}
	if err := proof.validateIR(fn); err != nil {
		t.Fatal(err)
	}
}

func TestNestedIslandActiveEarlyExitGuardMutationsV2(t *testing.T) {
	fn, proof, drop, old := nestedIslandActiveEarlyExitGuardFixtureV2(t)
	oldTag, oldCap, oldPresent := old.local-1, old.local, old.local+1
	stores := map[int]int{}
	for index, instr := range fn.Instrs[:drop] {
		if instr.Kind == ir.IRStoreLocal &&
			(instr.Local == oldTag || instr.Local == oldCap || instr.Local == oldPresent) {
			stores[instr.Local] = index
		}
	}
	if len(stores) != 3 {
		t.Fatalf("old physical stores: %v", stores)
	}
	mutate := func(name string, change func(*ir.IRFunc) int) {
		t.Run(name, func(t *testing.T) {
			bad := fn
			bad.Instrs = append([]ir.IRInstr(nil), fn.Instrs...)
			index := change(&bad)
			if proof.nestedIslandActiveEarlyCleanupStoredV2(bad, index, old) {
				t.Fatal("forged physical early cleanup accepted")
			}
		})
	}
	insert := func(bad *ir.IRFunc, at int, instrs ...ir.IRInstr) int {
		bad.Instrs = append(bad.Instrs[:at], append(instrs, bad.Instrs[at:]...)...)
		return drop + len(instrs)
	}
	mutate("cap-clobber", func(bad *ir.IRFunc) int {
		return insert(bad, drop-7, ir.IRInstr{Kind: ir.IRConstI32, Imm: 0},
			ir.IRInstr{Kind: ir.IRStoreLocal, Local: oldCap})
	})
	mutate("tag-clobber", func(bad *ir.IRFunc) int {
		return insert(bad, drop-7, ir.IRInstr{Kind: ir.IRConstI32, Imm: 0},
			ir.IRInstr{Kind: ir.IRStoreLocal, Local: oldTag})
	})
	mutate("present-clobber", func(bad *ir.IRFunc) int {
		return insert(bad, drop-7, ir.IRInstr{Kind: ir.IRConstI32, Imm: 0},
			ir.IRInstr{Kind: ir.IRStoreLocal, Local: oldPresent})
	})
	mutate("prebirth-cap-address", func(bad *ir.IRFunc) int {
		return insert(bad, 0, ir.IRInstr{Kind: ir.IRLocalAddr, Local: oldCap})
	})
	mutate("wrong-guard-store", func(bad *ir.IRFunc) int {
		bad.Instrs[stores[oldTag]].Local = fn.LocalSlots - 1
		return drop
	})
	mutate("wrong-tag-constant", func(bad *ir.IRFunc) int {
		for index := stores[oldTag] - 1; index >= 0; index-- {
			if bad.Instrs[index].Kind == ir.IRConstI32 {
				bad.Instrs[index].Imm = 0
				return drop
			}
		}
		t.Fatal("missing old tag constant")
		return drop
	})
	mutate("early-branch-rejoins", func(bad *ir.IRFunc) int {
		for index := drop + 2; index < len(bad.Instrs); index++ {
			if bad.Instrs[index].Kind == ir.IRReturn {
				bad.Instrs[index].Kind = ir.IRJmp
				bad.Instrs[index].Label = bad.Instrs[index+1].Label
				return drop
			}
		}
		t.Fatal("missing early return")
		return drop
	})
	for _, test := range []struct {
		name   string
		change func(*canonicalReleaseFunction)
	}{
		{"wrong-root-marker", func(copy *canonicalReleaseFunction) {
			for id, op := range copy.operations {
				if op.Note == nestedIslandActiveRootRebindNoteLowerV2 {
					op.Outputs = []string{"anotherRoot"}
					copy.operations[id] = op
				}
			}
		}},
		{"duplicate-marker", func(copy *canonicalReleaseFunction) {
			for _, op := range copy.operations {
				if op.Note == nestedIslandActiveRootRebindNoteLowerV2 {
					copy.operations["duplicate-active-marker"] = op
					return
				}
			}
		}},
	} {
		t.Run(test.name, func(t *testing.T) {
			copy := *proof
			copy.operations = make(map[string]plir.Operation, len(proof.operations)+1)
			for key, op := range proof.operations {
				copy.operations[key] = op
			}
			test.change(&copy)
			if copy.nestedIslandActiveEarlyCleanupStoredV2(fn, drop, old) {
				t.Fatal("forged future root marker accepted")
			}
		})
	}
}
