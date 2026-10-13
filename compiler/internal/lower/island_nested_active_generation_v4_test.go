package lower

import (
	"strings"
	"testing"

	"tetra_language/compiler/internal/ir"
	"tetra_language/compiler/internal/plir"
	"tetra_language/compiler/internal/releasecontract"
)

const nestedIslandActiveGenerationSourceV4 = `enum Inner:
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

func nestedIslandActiveGenerationLowerSourceV4(sites int, heldFirst bool) string {
	source := nestedIslandActiveGenerationSourceV4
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
	return source
}

func TestNestedIslandActiveGenerationLoweringV4(t *testing.T) {
	for _, test := range []struct {
		name      string
		sites     int
		heldFirst bool
	}{
		{"three-held-last", 3, false},
		{"three-held-first", 3, true},
		{"five-held-last", 5, false},
		{"five-held-first", 5, true},
	} {
		t.Run(test.name, func(t *testing.T) {
			checked, state := aggregateDataflowCheckedStateV1(t,
				nestedIslandActiveGenerationLowerSourceV4(test.sites, test.heldFirst), true)
			schedule := canonicalReleaseScheduleForTest(t, checked, state)
			result, err := lowerWithVerifiedPlan(
				checked, state.Plan, memoryRuntimeV2LowerOptions(), schedule)
			if err != nil {
				t.Fatal(err)
			}
			if err := VerifyProgram(result.Program); err != nil {
				t.Fatal(err)
			}
			if err := state.ApplyLowering(result.Program, result.Evidence); err != nil {
				t.Fatal(err)
			}
			births, moves := 0, 0
			for _, fn := range result.Program.Funcs {
				if fn.Name != "main" {
					continue
				}
				for _, instr := range fn.Instrs {
					if instr.Kind == ir.IRIslandNew {
						births++
					}
					if instr.Kind == ir.IRStoreLocal &&
						instr.ReleaseProducePlan.DescriptorAction == string(releasecontract.ReleaseActionIsland) {
						moves++
					}
				}
			}
			if births != test.sites+1 || moves != test.sites {
				t.Fatalf("births/moves=%d/%d, want %d/%d",
					births, moves, test.sites+1, test.sites)
			}
		})
	}
}

func TestNestedIslandActiveGenerationPhysicalFoldV4(t *testing.T) {
	checked, state := aggregateDataflowCheckedStateV1(t,
		nestedIslandActiveGenerationLowerSourceV4(5, false), true)
	schedule := canonicalReleaseScheduleForTest(t, checked, state)
	result, err := lowerWithVerifiedPlan(
		checked, state.Plan, memoryRuntimeV2LowerOptions(), schedule)
	if err != nil {
		t.Fatal(err)
	}
	proof := schedule.function("main")
	if proof == nil {
		t.Fatal("missing checked main proof")
	}
	var fn ir.IRFunc
	for _, function := range result.Program.Funcs {
		if function.Name == "main" {
			fn = function
			break
		}
	}
	if len(fn.Instrs) == 0 {
		t.Fatal("missing lowered main")
	}
	type site struct {
		drop int
		old  canonicalReleaseBinding
	}
	var sites []site
	for index, instr := range fn.Instrs {
		if instr.Kind != ir.IRDropOwned ||
			!strings.HasPrefix(instr.ReleasePlan.ActionID, "op") {
			continue
		}
		old := proof.bindings[instr.ReleasePlan.BindingID]
		if !proof.nestedIslandActiveOverwriteStoredV2(fn, index, old) {
			t.Fatalf("checked site %d lacks finite physical proof", len(sites))
		}
		sites = append(sites, site{index, old})
	}
	if len(sites) != 5 {
		t.Fatalf("sites=%d, want 5", len(sites))
	}
	third := sites[2]
	birthID := strings.TrimSuffix(third.old.binding.BirthID, ":output:0")
	if proof.nestedIslandActiveOverwriteStoredChainV3(
		fn, third.drop, third.old, proof.operations[birthID]) {
		t.Fatal("fixed two-site V3 entry accepted a third transition")
	}
	mutations := []struct {
		name   string
		site   int
		change func(*ir.IRFunc, site)
	}{
		{"first-tag-origin", 0, func(bad *ir.IRFunc, at site) {
			for index := at.drop - 1; index >= 0; index-- {
				if bad.Instrs[index].Kind == ir.IRStoreLocal &&
					bad.Instrs[index].Local == at.old.local-1 {
					bad.Instrs[index].Local = at.old.local + 1
					return
				}
			}
			t.Fatal("missing first tag store")
		}},
		{"middle-target-produce", 2, func(bad *ir.IRFunc, at site) {
			bad.Instrs[at.drop+4].ReleaseProducePlan.BindingID = sites[0].old.binding.ID
		}},
		{"last-scratch-zero", 4, func(bad *ir.IRFunc, at site) {
			bad.Instrs[at.drop+13].Imm = 1
		}},
		{"last-prebirth-scratch-address", 4, func(bad *ir.IRFunc, at site) {
			staged := proof.bindings[bad.Instrs[at.drop+3].ReleaseTransferPlan.BindingID]
			bad.Instrs = append([]ir.IRInstr{
				{Kind: ir.IRLocalAddr, Local: staged.local},
				{Kind: ir.IRStoreLocal, Local: 5},
			}, bad.Instrs...)
		}},
	}
	for _, mutation := range mutations {
		t.Run(mutation.name, func(t *testing.T) {
			bad := fn
			bad.Instrs = append([]ir.IRInstr(nil), fn.Instrs...)
			at := sites[mutation.site]
			mutation.change(&bad, at)
			if mutation.name == "last-prebirth-scratch-address" {
				at.drop += 2
			}
			if err := VerifyFunc(bad); err != nil {
				t.Fatalf("mutation did not reach physical fold: %v", err)
			}
			if proof.nestedIslandActiveOverwriteStoredV2(bad, at.drop, at.old) {
				t.Fatal("forged finite physical transition accepted")
			}
		})
	}
	last := sites[len(sites)-1]
	lastBirthID := strings.TrimSuffix(last.old.binding.BirthID, ":output:0")
	lastBirth := proof.operations[lastBirthID]
	prior, _, dropID, linked := proof.nestedIslandActivePriorRootV4(lastBirth)
	if !linked {
		t.Fatal("missing checked predecessor root")
	}
	t.Run("duplicate-checked-source-drop", func(t *testing.T) {
		copy := *proof
		copy.operations = make(map[string]plir.Operation, len(proof.operations)+1)
		for id, op := range proof.operations {
			copy.operations[id] = op
		}
		duplicate := copy.operations[dropID]
		duplicate.ID = "duplicate-checked-source-drop"
		copy.operations[duplicate.ID] = duplicate
		if copy.nestedIslandActiveOverwriteStoredV2(fn, last.drop, last.old) {
			t.Fatal("ambiguous checked predecessor drop accepted")
		}
	})
	t.Run("cyclic-checked-birth", func(t *testing.T) {
		copy := *proof
		copy.bindings = make(map[string]canonicalReleaseBinding, len(proof.bindings))
		for id, binding := range proof.bindings {
			copy.bindings[id] = binding
		}
		changed := prior
		changed.binding.BirthID = lastBirth.ID + ":output:0"
		copy.bindings[changed.binding.ID] = changed
		if copy.nestedIslandActiveOverwriteStoredV2(fn, last.drop, last.old) {
			t.Fatal("cyclic checked predecessor accepted")
		}
	})
}
