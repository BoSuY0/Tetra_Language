package lower

import (
	"testing"

	"tetra_language/compiler/internal/ir"
)

func TestIslandNestedConditionalSourceV2(t *testing.T) {
	for _, test := range []struct {
		name, types, result, held, empty string
		guards                           int
	}{
		{
			name:   "optional-enum",
			types:  "enum Inner:\n    case empty\n    case held(island)\n",
			result: "Inner?",
			held:   "Inner.held(core.island_new(64))",
			empty:  "none",
			guards: 2,
		},
		{
			name:   "enum-optional",
			types:  "enum Outer:\n    case empty\n    case held(island?)\n",
			result: "Outer",
			held:   "Outer.held(core.island_new(64))",
			empty:  "Outer.empty",
			guards: 2,
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			source := test.types + `func create(flag: Bool) -> ` + test.result + `
uses alloc, islands, mem:
    unsafe:
        if flag:
            return ` + test.held + `
        return ` + test.empty + `
func main() -> Int
uses alloc, islands, mem:
    unsafe:
        let held: ` + test.result + ` = create(true)
        let empty: ` + test.result + ` = create(false)
        drop(held)
        drop(empty)
        return 0
`
			checked, state := aggregateDataflowCheckedStateV1(t, source, true)
			result, err := LowerPlannedProgram(checked, state.Plan, memoryRuntimeV2LowerOptions())
			if err != nil {
				t.Fatal(err)
			}
			if err := VerifyProgram(result.Program); err != nil {
				t.Fatal(err)
			}
			if err := state.ApplyLowering(result.Program, result.Evidence); err != nil {
				t.Fatal(err)
			}
			calls, returns := 0, 0
			for _, fn := range result.Program.Funcs {
				for _, instr := range fn.Instrs {
					for _, leaf := range instr.IslandResultPlansV2 {
						if len(leaf.Guards) != test.guards {
							t.Fatalf("nested result guards = %+v", leaf.Guards)
						}
						if instr.Kind == ir.IRCall {
							calls++
						} else if instr.Kind == ir.IRReturn {
							returns++
						}
					}
				}
			}
			if calls != 2 || returns != 1 {
				t.Fatalf("nested result authority: calls=%d, returns=%d", calls, returns)
			}
		})
	}
}

const nestedConditionalProofSourceV2 = `enum Inner:
    case empty
    case held(island)
func create(flag: Bool) -> Inner?
uses alloc, islands, mem:
    unsafe:
        if flag:
            return Inner.held(core.island_new(64))
        return none
func main() -> Int
uses alloc, islands, mem:
    unsafe:
        let value: Inner? = create(true)
        drop(value)
        return 0
`

func TestIslandNestedConditionalPhysicalProofV2(t *testing.T) {
	for _, mutation := range []string{
		"none", "outer-metadata", "inner-metadata", "inner-store",
		"drop-outer-local", "drop-inner-ordinal", "drop-inner-target",
	} {
		t.Run(mutation, func(t *testing.T) {
			checked, state := aggregateDataflowCheckedStateV1(t, nestedConditionalProofSourceV2, true)
			schedule := canonicalReleaseScheduleForTest(t, checked, state)
			result, err := lowerWithVerifiedPlan(
				checked, state.Plan, memoryRuntimeV2LowerOptions(), schedule)
			if err != nil {
				t.Fatal(err)
			}
			fn := findIRFuncByName(t, result.Program.Funcs, "main")
			proof := schedule.function("main")
			if err := proof.validateIR(fn); err != nil {
				t.Fatal(err)
			}
			changed := mutation == "none"
			for index, instr := range fn.Instrs {
				if changed {
					break
				}
				if instr.Kind == ir.IRCall && len(instr.IslandResultPlansV2) == 1 {
					plans := instr.IslandResultPlansV2
					if len(plans[0].Guards) != 2 {
						t.Fatalf("nested call guards = %+v", plans[0].Guards)
					}
					switch mutation {
					case "outer-metadata":
						fn.Instrs[index].IslandResultPlansV2[0].Guards[0].Slot++
						changed = true
					case "inner-metadata":
						fn.Instrs[index].IslandResultPlansV2[0].Guards[1].ExpectedOrdinal = 0
						changed = true
					case "inner-store":
						local := proof.leafPlanSites[index].islandResultRootLocal + plans[0].Guards[1].Slot
						for next := index + 1; next < len(fn.Instrs); next++ {
							if fn.Instrs[next].Kind == ir.IRStoreLocal && fn.Instrs[next].Local == local {
								fn.Instrs[next].Local++
								changed = true
								break
							}
						}
					}
				}
				if instr.Kind != ir.IRDropOwned || instr.OwnershipDomain != ir.IROwnershipDomainIsland {
					continue
				}
				binding := proof.bindings[instr.ReleasePlan.BindingID]
				if len(binding.islandGuards) != 2 ||
					!canonicalReleaseLeafGuardedAtV1(fn, index,
						canonicalReleaseLeaf{guards: binding.islandGuards}) {
					t.Fatal("nested drop lacks its two checked physical guards")
				}
				switch mutation {
				case "drop-outer-local":
					fn.Instrs[index-7].Local++
					changed = true
				case "drop-inner-ordinal":
					fn.Instrs[index-4].Imm = 0
					changed = true
				case "drop-inner-target":
					fn.Instrs[index-2].Label++
					changed = true
				}
			}
			if !changed {
				t.Fatal("mutation did not reach nested authority")
			}
			err = proof.validateIR(fn)
			if mutation == "none" && err != nil || mutation != "none" && err == nil {
				t.Fatalf("nested physical proof = %v", err)
			}
		})
	}
}

func TestIslandNestedSharedSlotPredicatesStayDistinctV2(t *testing.T) {
	const source = `enum Inner:
    case first(island)
    case second(island)
    case number(Int)
func create(which: Int) -> Inner?
uses alloc, islands, mem:
    unsafe:
        if which == 0:
            return Inner.first(core.island_new(64))
        if which == 1:
            return Inner.second(core.island_new(64))
        return Inner.number(123456)
func main() -> Int
uses alloc, islands, mem:
    unsafe:
        let value: Inner? = create(0)
        drop(value)
        return 0
`
	checked, state := aggregateDataflowCheckedStateV1(t, source, true)
	schedule := canonicalReleaseScheduleForTest(t, checked, state)
	result, err := lowerWithVerifiedPlan(
		checked, state.Plan, memoryRuntimeV2LowerOptions(), schedule)
	if err != nil {
		t.Fatal(err)
	}
	fn := findIRFuncByName(t, result.Program.Funcs, "main")
	proof := schedule.function("main")
	if err := proof.validateIR(fn); err != nil {
		t.Fatal(err)
	}
	for index, instr := range fn.Instrs {
		if instr.Kind != ir.IRCall || len(instr.IslandResultPlansV2) != 2 {
			continue
		}
		first, second := instr.IslandResultPlansV2[0], instr.IslandResultPlansV2[1]
		if first.Slot != second.Slot || len(first.Guards) != 2 || len(second.Guards) != 2 ||
			first.Guards[0] != second.Guards[0] ||
			first.Guards[1].ExpectedOrdinal == second.Guards[1].ExpectedOrdinal ||
			first.Plan.BindingID == second.Plan.BindingID ||
			!ir.IslandResultGuardsDisjointV2(first.Guards, second.Guards) {
			t.Fatalf("nested shared-slot plans = %+v", instr.IslandResultPlansV2)
		}
		fn.Instrs[index].IslandResultPlansV2[1].Guards[1].ExpectedOrdinal =
			first.Guards[1].ExpectedOrdinal
		if err := proof.validateIR(fn); err == nil {
			t.Fatal("overlapping nested result predicates were accepted")
		}
		return
	}
	t.Fatal("no nested shared-slot call result")
}
