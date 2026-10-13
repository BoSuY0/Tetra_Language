package lower

import (
	"testing"

	"tetra_language/compiler/internal/ir"
)

func TestIslandConditionalPhysicalProofV2(t *testing.T) {
	for _, mutation := range []string{
		"none", "metadata", "tag-store", "return-tag", "drop-local", "drop-predicate", "drop-target",
	} {
		t.Run(mutation, func(t *testing.T) {
			checked, state := aggregateDataflowCheckedStateV1(t, `enum Owner:
    case empty
    case held(island)
func create(flag: Bool) -> Owner
uses alloc, islands, mem:
    unsafe:
        if flag:
            return Owner.held(core.island_new(64))
        return Owner.empty
func main() -> Int
uses alloc, islands, mem:
    unsafe:
        let value: Owner = create(true)
        drop(value)
        return 0
`, true)
			schedule := canonicalReleaseScheduleForTest(t, checked, state)
			result, err := lowerWithVerifiedPlan(
				checked, state.Plan, memoryRuntimeV2LowerOptions(), schedule)
			if err != nil {
				t.Fatal(err)
			}
			name := "main"
			if mutation == "return-tag" {
				name = "create"
			}
			fn := findIRFuncByName(t, result.Program.Funcs, name)
			proof := schedule.function(name)
			if err := proof.validateIR(fn); err != nil {
				t.Fatal(err)
			}
			changed := mutation == "none"
			for i, instr := range fn.Instrs {
				if changed {
					break
				}
				if instr.Kind == ir.IRCall && len(instr.IslandResultPlansV2) != 0 {
					switch mutation {
					case "metadata":
						fn.Instrs[i].IslandResultPlansV2[0].Guards[0].ExpectedOrdinal = 0
						changed = true
					case "tag-store":
						local := proof.leafPlanSites[i].islandResultRootLocal
						for j := i + 1; j < len(fn.Instrs); j++ {
							if fn.Instrs[j].Kind == ir.IRStoreLocal && fn.Instrs[j].Local == local {
								fn.Instrs[j].Local++
								changed = true
								break
							}
						}
					}
				}
				if mutation == "return-tag" && instr.Kind == ir.IRConstI32 && instr.Imm == 1 {
					fn.Instrs[i].Imm = 0
					changed = true
				}
				if instr.Kind != ir.IRDropOwned || i < 5 {
					continue
				}
				switch mutation {
				case "drop-local":
					fn.Instrs[i-5].Local++
					changed = true
				case "drop-predicate":
					fn.Instrs[i-4].Imm = 0
					changed = true
				case "drop-target":
					fn.Instrs[i-2].Label++
					changed = true
				}
			}
			if !changed {
				t.Fatal("mutation did not reach conditional authority")
			}
			err = proof.validateIR(fn)
			if mutation == "none" && err != nil || mutation != "none" && err == nil {
				t.Fatalf("conditional physical proof = %v", err)
			}
		})
	}
}
