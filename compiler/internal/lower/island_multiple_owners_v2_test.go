package lower

import (
	"testing"

	"tetra_language/compiler/internal/allocplan"
	"tetra_language/compiler/internal/ir"
)

func TestLowerIslandMultipleOwnersRejectsExtraAuthorityChangesV2(t *testing.T) {
	const source = `
func dispose(first: consume island, second: consume island) -> Int:
    drop(first)
    drop(second)
    return 0

func main() -> Int
uses alloc, islands, mem:
    unsafe:
        let first: island = core.island_new(64)
        let second: island = core.island_new(64)
        return dispose(first, second)
`
	for _, mutation := range []string{
		"missing-extra", "extra-digest", "extra-binding", "extra-action", "extra-role",
		"physical-abi", "logical-abi", "hidden-memory", "argument-slots", "result-slots",
	} {
		t.Run(mutation, func(t *testing.T) {
			checked, state := t06CheckedAndState(t, source, allocplan.Options{})
			schedule := canonicalReleaseScheduleForTest(t, checked, state)
			result, err := lowerWithVerifiedPlan(checked, state.Plan,
				memoryRuntimeV2LowerOptions(), schedule)
			if err != nil {
				t.Fatal(err)
			}
			fn := findIRFuncByName(t, result.Program.Funcs, "main")
			index := firstInstrKindIndex(fn, ir.IRCall)
			if index < 0 || fn.Instrs[index].Name != "dispose" {
				t.Fatal("missing multi-owner call")
			}
			proof := schedule.function("main")
			if err := proof.validateIR(fn); err != nil {
				t.Fatal(err)
			}
			site := proof.leafPlanSites[index]
			if len(site.leaves) != 1 {
				t.Fatal("missing secondary consume plan")
			}
			switch mutation {
			case "missing-extra":
				site.leaves = nil
			case "extra-digest":
				site.leaves[0].Plan.PlanDigest += "wrong"
			case "extra-binding":
				site.leaves[0].Plan.BindingID += "wrong"
			case "extra-action":
				site.leaves[0].Plan.ActionID += "wrong"
			case "extra-role":
				site.leaves[0].Plan.Role = "produce"
			case "physical-abi":
				fn.Instrs[index].CallABIDigest += "wrong"
			case "logical-abi":
				fn.Instrs[index].LogicalCallABIDigest += "wrong"
			case "hidden-memory":
				fn.Instrs[index].RequiresMemDomain = !fn.Instrs[index].RequiresMemDomain
			case "argument-slots":
				fn.Instrs[index].ArgSlots++
			case "result-slots":
				fn.Instrs[index].RetSlots++
			}
			proof.leafPlanSites[index] = site
			if err := proof.validateIR(fn); err == nil {
				t.Fatal("changed multi-owner call retained canonical authority")
			}
		})
	}
}
