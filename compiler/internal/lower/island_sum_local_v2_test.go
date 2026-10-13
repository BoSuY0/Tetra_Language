package lower

import (
	"strings"
	"testing"

	"tetra_language/compiler/internal/ir"
)

func TestIslandSumLocalV2(t *testing.T) {
	for _, test := range []struct{ name, types, body string }{
		{"enum", "enum Owner:\n    case held(island)\n    case empty\n",
			"let value: Owner = Owner.held(core.island_new(64))"},
		{"optional", "", "let value: island? = core.island_new(64)"},
		{"mixed", "struct Box:\n    owner: island\n    bytes: []u8\n" +
			"enum Owner:\n    case held(Box)\n    case empty\n",
			"let value: Owner = Owner.held(Box(owner: core.island_new(64), bytes: core.make_u8(3)))"},
	} {
		for _, action := range []string{"scope", "drop", "move"} {
			t.Run(test.name+"/"+action, func(t *testing.T) {
				body := test.body
				switch action {
				case "drop":
					body += "\n        drop(value)"
				case "move":
					_, rest, _ := strings.Cut(body, "value: ")
					typeName, _, _ := strings.Cut(rest, " = ")
					body += "\n        let moved: " + typeName + " = value"
				}
				source := test.types + `func main() -> Int
uses alloc, islands, mem:
    unsafe:
        ` + body + `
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
			})
		}
	}
}

func TestIslandSumPhysicalAuthorityV2(t *testing.T) {
	for _, mutation := range []string{"none", "birth-slot", "drop-slot", "drop-plan"} {
		t.Run(mutation, func(t *testing.T) {
			checked, state := aggregateDataflowCheckedStateV1(t, `enum Owner:
    case empty
    case held(island, island)
func main() -> Int
uses alloc, islands, mem:
    unsafe:
        let value: Owner = Owner.held(core.island_new(64), core.island_new(128))
        drop(value)
        return 0
`, true)
			schedule := canonicalReleaseScheduleForTest(t, checked, state)
			result, err := lowerWithVerifiedPlan(checked, state.Plan,
				memoryRuntimeV2LowerOptions(), schedule)
			if err != nil {
				t.Fatal(err)
			}
			fn := findIRFuncByName(t, result.Program.Funcs, "main")
			proof := schedule.function("main")
			if err := proof.validateIR(fn); err != nil {
				t.Fatal(err)
			}
			changed := mutation == "none"
			ownerLocals := map[int]bool{}
			for _, binding := range proof.bindings {
				if binding.storage == canonicalReleaseStorageIsland {
					ownerLocals[binding.local] = true
				}
			}
			for i := range fn.Instrs {
				instr := &fn.Instrs[i]
				if mutation == "birth-slot" && instr.Kind == ir.IRStoreLocal && ownerLocals[instr.Local] {
					instr.Local++
					changed = true
					break
				}
				if instr.Kind != ir.IRDropOwned || instr.OwnershipDomain != ir.IROwnershipDomainIsland {
					continue
				}
				switch mutation {
				case "drop-slot":
					if i == 0 || fn.Instrs[i-1].Kind != ir.IRLoadLocal {
						t.Fatal("drop has no physical owner load")
					}
					fn.Instrs[i-1].Local++
					changed = true
				case "drop-plan":
					instr.ReleasePlan = ir.IRReleasePlanRefV1{}
					changed = true
				}
				break
			}
			if !changed {
				t.Fatal("mutation did not find its target")
			}
			err = proof.validateIR(fn)
			if mutation == "none" && err != nil || mutation != "none" && err == nil {
				t.Fatalf("physical sum proof = %v", err)
			}
		})
	}
}
